/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/types/k8sname"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	kvFinalizer                = "app.bex.co/kv-finalizer"
	annotKVBackupPurgeComplete = "app.bex.co/kv-backup-purge-complete"
	// kvPreserveBackupsTrue is the only value the cutover annotation honors.
	kvPreserveBackupsTrue        = "true"
	keyValueBackupComponent      = "keyvalue-backup"
	keyValueBackupPurgeComponent = "keyvalue-backup-purge"
	// labelKeyValueJob names the store a backup or purge Job and its pod belong
	// to, in place of labelKeyValue (keyValueBackupLabels).
	labelKeyValueJob              = "app.bex.co/keyvalue-job"
	keyValueBackupRetention       = 7
	keyValueBackupDeadlineSeconds = int64(15 * time.Minute / time.Second)
	// keyValueBackupBusyboxImage compresses the plaintext RDB (round-14 #5):
	// digest-pinned, and the build preparer's own busybox, so the mutable tag
	// cannot resolve to different bytes.
	keyValueBackupBusyboxImage = "ghcr.io/bex-co/bex-cnb-run:busybox-1.37.0-5b0da975d434@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028"
)

// keyValueBackupWorkHeadroomGiB is the slack added on top of the derived peak
// so a backup that is merely at the top of its plan does not fail (codex
// round-5 F10).
const keyValueBackupWorkHeadroomGiB = 1

// keyValueBackupWorkBudget bounds the backup Job's EmptyDir and its containers'
// ephemeral storage, derived per instance rather than as one global constant so
// a starter instance cannot claim a standard instance's ceiling.
//
// The derivation, from the pipeline in keyValueBackupCronJobSpec:
//
//	snapshot  writes /backup/dump.rdb                        => S
//	compress  gzip -9 dump.rdb (both files exist mid-run)     => S + S(worst case,
//	          because gzip on incompressible data is ~1.0x)      i.e. PEAK = 2S
//	encrypt   /backup-encrypt dump.rdb.gz dump.rdb.gz.age,
//	          then rm                                          => <= 2 * gz size <= 2S
//	upload    reads one file                                  => unchanged
//
// So the peak is 2S, at the compress step — the pipeline deletes as it goes, so
// the three representations never coexist. S is bounded by the instance's
// ALLOCATED storage rather than its memory: maxmemory is only applied when a
// MaxmemoryPolicy is chosen (see keyvalue_maxmemory_runtime.go), so memory is not a
// reliable ceiling on the dataset, while the PVC always is.
//
// Revisit this if the pipeline ever stops deleting intermediates, or if a plan
// gains a storage size far above the current 5 GiB top.
func keyValueBackupWorkBudget(kv *appv1alpha1.KeyValue, plan tiers.ValkeyTier) resource.Quantity {
	storageGB := int64(kv.Status.AllocatedStorageGB)
	if intent := int64(kv.Spec.StorageGB); intent > storageGB {
		storageGB = intent
	}
	if base := int64(plan.StorageGB); base > storageGB {
		storageGB = base
	}
	if storageGB < 1 {
		storageGB = 1
	}
	return *resource.NewQuantity((2*storageGB+keyValueBackupWorkHeadroomGiB)*(1<<30), resource.BinarySI)
}

// backupResources is guaranteedResources plus an ephemeral-storage bound. The
// EmptyDir's own SizeLimit is not sufficient on its own: an EmptyDir's usage
// counts against the POD's ephemeral-storage limit, so a container without one
// leaves the node's eviction manager as the only thing standing between a large
// tenant backup and its co-scheduled neighbours.
func backupResources(cpu, memory string, ephemeral resource.Quantity) corev1.ResourceRequirements {
	list := corev1.ResourceList{
		corev1.ResourceCPU:              resource.MustParse(cpu),
		corev1.ResourceMemory:           resource.MustParse(memory),
		corev1.ResourceEphemeralStorage: ephemeral,
	}
	return corev1.ResourceRequirements{Requests: list, Limits: list}
}

func keyValueBackupsEnabled(plan tiers.ValkeyTier, store BackupStore) bool {
	return plan.ID != tiers.Valkey.Default().ID && store.Configured()
}

func keyValueBackupName(name string) string {
	return k8sname.FitCronJob("kvbak-" + name)
}

// keyValueBackupSchedule spreads tenant snapshots across 03:20–03:39 UTC.
// The resource id makes the choice stable across reconciles and restarts.
func keyValueBackupSchedule(name string) string {
	sum := sha256.Sum256([]byte(name))
	return fmt.Sprintf("%d 3 * * *", 20+int(sum[0])%20)
}

// keyValueBackupLabels label the backup and purge Jobs and their pods. They
// never include labelKeyValue, the whole selector of <id> and <id>-backend: a
// backup pod is Ready while it uploads, and with that label it became an
// endpoint of both on ports where nothing listens, so about half of the
// store's new connections were reset during every nightly backup (w6/139).
func keyValueBackupLabels(kv *appv1alpha1.KeyValue, component string) map[string]string {
	labels := map[string]string{
		labelKeyValueJob:           kv.Name,
		execution.LabelComponent:   component,
		execution.LabelKeyValueUID: string(kv.UID),
	}
	if workspace := kv.Labels[labelWorkspace]; workspace != "" {
		labels[labelWorkspace] = workspace
	}
	// It carries the store's region, as every pod of the store does (w4/m712;
	// metadata only since w10/m1020).
	return withRegion(labels, kv)
}

// reconcileTenantBackupCredential projects the S3 credential into a KeyValue's
// own namespace — the Secret half of ADR043 D8.4, without the ObjectStore (the
// KeyValue backup path talks to S3 directly from a CronJob rather than through
// the Barman plugin). A no-op when the KeyValue already sits in the source
// namespace, so the pre-D8 topology stays byte-identical. It reports the key
// the credential holds.
func (r *KeyValueReconciler) reconcileTenantBackupCredential(ctx context.Context, kv *appv1alpha1.KeyValue) (backupKey, error) {
	src := r.BackupSourceNamespace
	if src == "" || src == kv.Namespace {
		return backupKeyShared, nil
	}
	key, err := projectBackupCredentialScope(ctx, r.secretClient(), src, kv.Namespace, r.Backup.S3Secret, r.WorkspaceBackupKeys)
	if err == nil {
		meta.SetStatusCondition(&kv.Status.Conditions, backupCredentialCondition(key, kv.Generation))
	}
	return key, err
}

// reconcileKeyValueBackup converges the backup CronJob. keyPending reports a
// store whose backups wait for its workspace's key: it serves meanwhile, and
// its CronJob is left as it is until the key exists.
func (r *KeyValueReconciler) reconcileKeyValueBackup(
	ctx context.Context,
	kv *appv1alpha1.KeyValue,
	plan tiers.ValkeyTier,
	platformSecretName string,
) (keyPending bool, err error) {
	name := keyValueBackupName(kv.Name)
	if !keyValueBackupsEnabled(plan, r.Backup) {
		cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: kv.Namespace}}
		// Existence check first, via the same primitive the deletion path uses:
		// with backups off this CronJob is absent on every pass, and a blind
		// Delete is a live API round trip that deletes nothing (w7/m84).
		if _, err := deleteAndWait(ctx, r.Client, cron); err != nil {
			return false, fmt.Errorf("delete disabled KeyValue backup CronJob: %w", err)
		}
		return false, nil
	}

	// Fail closed rather than silently shipping plaintext: with a public key
	// configured but no helper image resolved, the alternative is a CronJob
	// whose encrypt stage names "" (which the API server rejects) or — worse, if
	// the stage were skipped — a nightly unencrypted upload. Surfacing the
	// misconfiguration as a reconcile error keeps the previous CronJob in place.
	if r.Backup.AgePublicKey != "" && r.BackupHelperImage == "" {
		return false, fmt.Errorf("KeyValue backup encryption is configured but the backup helper image is unknown: " +
			"set BEX_BACKUP_HELPER_IMAGE, or give the manager Pod a POD_NAME so it can resolve its own image")
	}

	// The CronJob mounts the S3 credential by name from its own namespace, so a
	// KeyValue in a tenant namespace (ADR043 D8.4) needs it projected there
	// first. Without this the CronJob is created happily and every run fails at
	// mount time — a nightly backup that silently never produces a snapshot.
	key, err := r.reconcileTenantBackupCredential(ctx, kv)
	if err != nil || key == backupKeyPending {
		return key == backupKeyPending, err
	}

	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: kv.Namespace}}
	_, err = controllerutil.CreateOrUpdate(ctx, r.Client, cron, func() error {
		cron.Labels = keyValueBackupLabels(kv, keyValueBackupComponent)
		cron.Spec = r.keyValueBackupCronJobSpec(kv, plan, platformSecretName)
		return controllerutil.SetControllerReference(kv, cron, r.Scheme)
	})
	return false, err
}

// keyValueBackupHost is the Service the snapshot dials: the store's backend
// while the internal proxy fronts it, as it fronts every store with or without
// internal authentication (w6/m463), so a snapshot uses the server's platform
// reserve and never one of the tenant's connections (w6/m456), else the store
// itself.
func (r *KeyValueReconciler) keyValueBackupHost(kv *appv1alpha1.KeyValue) string {
	if r.InternalProxyImage != "" {
		return keyValueInternalBackendName(kv)
	}
	return kv.Name
}

func (r *KeyValueReconciler) keyValueBackupCronJobSpec(kv *appv1alpha1.KeyValue, plan tiers.ValkeyTier, platformSecretName string) batchv1.CronJobSpec {
	failedHistory := int32(3)
	successfulHistory := int32(3)
	backoff := int32(2)
	startingDeadline := int64(time.Hour / time.Second)
	timeZone := "Etc/UTC"
	labels := keyValueBackupLabels(kv, keyValueBackupComponent)
	volumeMount := corev1.VolumeMount{Name: "backup", MountPath: "/backup"}
	workBudget := keyValueBackupWorkBudget(kv, plan)

	// ADR050 Tier A: age-encrypt the RDB before upload when a public key is
	// configured. The encrypt step slots between compress and upload; the object
	// suffix follows (.rdb.gz.age when encrypted, .rdb.gz when not).
	encrypt := r.Backup.AgePublicKey != ""
	uploadSuffix := "rdb.gz"
	uploadSource := "/backup/dump.rdb.gz"
	if encrypt {
		uploadSuffix = "rdb.gz.age"
		uploadSource = "/backup/dump.rdb.gz.age"
	}

	initContainers := []corev1.Container{
		{
			Name:    "snapshot",
			Image:   valkeyImage(kv.Spec.Version),
			Command: []string{shellBinary, "-ceu"},
			Args: []string{`rm -f /backup/dump.rdb
valkey-cli -h "${VALKEY_HOST}" -p "6379" --user "${VALKEY_USER}" --rdb /backup/dump.rdb
test -s /backup/dump.rdb`},
			Env: []corev1.EnvVar{
				{Name: "VALKEY_HOST", Value: r.keyValueBackupHost(kv)},
				// --rdb replicates (SYNC), an @admin command only the platform
				// user keeps.
				{Name: "VALKEY_USER", Value: kvPlatformUser},
				kvSecretEnv("REDISCLI_AUTH", platformSecretName),
			},
			Resources:       backupResources("100m", "128Mi", workBudget),
			SecurityContext: execution.RestrictedContainerSecurityContext(),
			VolumeMounts:    []corev1.VolumeMount{volumeMount},
		},
		{
			Name:            "compress",
			Image:           keyValueBackupBusyboxImage,
			Command:         []string{"gzip", "-9", "/backup/dump.rdb"},
			Resources:       backupResources("10m", "32Mi", workBudget),
			SecurityContext: execution.RestrictedContainerSecurityContext(),
			VolumeMounts:    []corev1.VolumeMount{volumeMount},
		},
	}
	if encrypt {
		initContainers = append(initContainers, corev1.Container{
			Name: "encrypt",
			// The bex image itself (w7/m85, closing ADR067 #8 / ADR068 #9). This
			// stage reads the PLAINTEXT RDB, so it must resolve nothing at run
			// time: no package manager, and no release tarball fetched from the
			// internet either — /backup-encrypt is filippo.io/age compiled into
			// the image bex already builds, signs and digest-pins. Its output is
			// a standard age file, so scripts/ops/restore-keyvalue.sh decrypts it
			// with the stock `age` binary exactly as before.
			Image:   r.BackupHelperImage,
			Command: []string{"/backup-encrypt"},
			Args:    []string{"/backup/dump.rdb.gz", "/backup/dump.rdb.gz.age"},
			Env: []corev1.EnvVar{
				{Name: "AGE_PUBLIC_KEY", Value: r.Backup.AgePublicKey},
			},
			Resources:       backupResources("50m", "64Mi", workBudget),
			SecurityContext: execution.RestrictedContainerSecurityContext(),
			VolumeMounts:    []corev1.VolumeMount{volumeMount},
		})
	}

	spec := batchv1.CronJobSpec{
		Schedule:                   keyValueBackupSchedule(kv.Name),
		TimeZone:                   &timeZone,
		ConcurrencyPolicy:          batchv1.ForbidConcurrent,
		Suspend:                    new(kv.Spec.Suspended),
		StartingDeadlineSeconds:    &startingDeadline,
		FailedJobsHistoryLimit:     &failedHistory,
		SuccessfulJobsHistoryLimit: &successfulHistory,
		JobTemplate: batchv1.JobTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: labels},
			Spec: batchv1.JobSpec{
				BackoffLimit:          &backoff,
				ActiveDeadlineSeconds: new(keyValueBackupDeadlineSeconds),
				Template: corev1.PodTemplateSpec{
					ObjectMeta: metav1.ObjectMeta{Labels: labels},
					Spec: corev1.PodSpec{
						// No legacy Docker-link env vars (w4/m123) — a platform maintenance pod.
						EnableServiceLinks:           new(false),
						RestartPolicy:                corev1.RestartPolicyNever,
						AutomountServiceAccountToken: new(false),
						// Not charged to the services' compute quota (datastore_priority.go).
						PriorityClassName: appv1alpha1.DatastorePriorityClassName,
						InitContainers:    initContainers,
						Containers: []corev1.Container{{
							Name:    "upload",
							Image:   publish.DefaultAWSCLIImage,
							Command: []string{"/bin/bash", "-ceu"},
							Args: []string{fmt.Sprintf(`retain=%d
aws configure set default.s3.addressing_style path
timestamp="$(date -u +%%Y-%%m-%%dT%%H:%%M:%%SZ)"
prefix="${DESTINATION%%/}/${KEYVALUE}/"
aws --endpoint-url "${ENDPOINT}" s3 cp %s "${prefix}${timestamp}.%s"
aws --endpoint-url "${ENDPOINT}" s3 ls "${prefix}" \
  | awk '{print $NF}' \
  | grep -E '^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}Z[.]rdb[.]gz([.]age)?$' \
  | sort \
  | head -n "-${retain}" \
  | while IFS= read -r old; do
      aws --endpoint-url "${ENDPOINT}" s3 rm "${prefix}${old}"
    done`, keyValueBackupRetention, uploadSource, uploadSuffix)},
							Env: []corev1.EnvVar{
								{Name: "HOME", Value: "/tmp"},
								{Name: awsIMDSDisabledEnv, Value: awsIMDSDisabled},
								{Name: "DESTINATION", Value: strings.TrimRight(r.Backup.DestinationPath, "/")},
								{Name: "ENDPOINT", Value: r.Backup.EndpointURL},
								{Name: "KEYVALUE", Value: databaseArchiveBase(kv.Namespace, kv.Name)},
							},
							EnvFrom: []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{
								LocalObjectReference: corev1.LocalObjectReference{Name: r.Backup.S3Secret},
							}}},
							Resources:       backupResources("50m", "128Mi", workBudget),
							SecurityContext: execution.RestrictedContainerSecurityContext(),
							VolumeMounts:    []corev1.VolumeMount{volumeMount},
						}},
						Volumes: []corev1.Volume{{Name: "backup", VolumeSource: corev1.VolumeSource{
							EmptyDir: &corev1.EmptyDirVolumeSource{SizeLimit: &workBudget},
						}}},
					},
				},
			},
		},
	}
	// Last, always — this pod template is built from nothing every pass. See
	// server_defaults.go.
	applyPodSpecServerDefaults(&spec.JobTemplate.Spec.Template.Spec)
	return spec
}

func (r *KeyValueReconciler) handleKeyValueDeletion(ctx context.Context, kv *appv1alpha1.KeyValue) (result ctrl.Result, err error) {
	// The old paid-backup finalizer also fences deletion of a legacy instance
	// that began terminating before the independent TLS duty was adopted.
	if controllerutil.ContainsFinalizer(kv, kvTLSFinalizer) || controllerutil.ContainsFinalizer(kv, kvFinalizer) {
		done, cleanupErr := r.reconcileKeyValueTLSCleanup(ctx, kv)
		if cleanupErr != nil {
			if r.kvDeletionOverran(kv) {
				r.recordKVDeletionStalled(ctx, kv, "TLS cleanup returned errors")
			}
			return result, cleanupErr
		}
		if !done {
			return r.kvDeletionPending(ctx, kv, "waiting for TLS Certificate and Secret deletion"), nil
		}
		if controllerutil.RemoveFinalizer(kv, kvTLSFinalizer) {
			if err := r.Update(ctx, kv); err != nil {
				return result, err
			}
		}
	}
	if !controllerutil.ContainsFinalizer(kv, kvFinalizer) {
		return result, nil
	}

	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: keyValueBackupName(kv.Name), Namespace: kv.Namespace}}
	if gone, err := deleteAndWait(ctx, r.Client, cron); err != nil {
		if r.kvDeletionOverran(kv) {
			r.recordKVDeletionStalled(ctx, kv, "delete KeyValue backup CronJob returned errors")
		}
		return result, fmt.Errorf("delete KeyValue backup CronJob: %w", err)
	} else if !gone {
		return r.kvDeletionPending(ctx, kv, "waiting for backup CronJob deletion"), nil
	}

	jobsGone, err := r.deleteKeyValueBackupJobs(ctx, kv)
	if err != nil {
		if r.kvDeletionOverran(kv) {
			r.recordKVDeletionStalled(ctx, kv, "delete KeyValue backup Jobs returned errors")
		}
		return result, err
	}
	if !jobsGone {
		return r.kvDeletionPending(ctx, kv, "waiting for backup Jobs deletion"), nil
	}

	if r.Backup.Configured() && kv.Annotations[appv1alpha1.AnnotationPreserveKeyValueBackups] != kvPreserveBackupsTrue {
		done, err := reconcileCleanupJob(ctx, r.Client, kv, r.keyValueBackupPurgeJob(kv), annotKVBackupPurgeComplete)
		if err != nil {
			if r.kvDeletionOverran(kv) {
				r.recordKVDeletionStalled(ctx, kv, "RDB backup purge returned errors")
			}
			return result, err
		}
		if !done {
			return r.kvDeletionPending(ctx, kv, "waiting for RDB backup purge Job"), nil
		}
	}

	if err := r.deleteLastTenantKeyValueBackupCredential(ctx, kv); err != nil {
		return result, err
	}
	controllerutil.RemoveFinalizer(kv, kvFinalizer)
	if err := r.Update(ctx, kv); err != nil {
		return result, err
	}
	return result, nil
}

func (r *KeyValueReconciler) deleteLastTenantKeyValueBackupCredential(ctx context.Context, kv *appv1alpha1.KeyValue) error {
	if !r.Backup.Configured() || r.BackupSourceNamespace == "" || kv.Namespace == r.BackupSourceNamespace ||
		!canonicalNamespace(&kv.ObjectMeta) {
		return nil
	}
	cl := r.secretClient()
	var siblings appv1alpha1.KeyValueList
	if err := cl.List(ctx, &siblings, client.InNamespace(kv.Namespace)); err != nil {
		return err
	}
	for _, sibling := range siblings.Items {
		if sibling.UID != kv.UID {
			return nil
		}
	}
	return deleteProjectedBackupCredential(ctx, cl, kv.Namespace, r.Backup.S3Secret)
}

func (r *KeyValueReconciler) kvDeletionOverran(kv *appv1alpha1.KeyValue) bool {
	if kv.DeletionTimestamp.IsZero() {
		return false
	}
	return time.Since(kv.DeletionTimestamp.Time) >= finalizerOverrunWindow(r.FinalizerOverrunAfter)
}

func (r *KeyValueReconciler) recordKVDeletionStalled(ctx context.Context, kv *appv1alpha1.KeyValue, blockedStep string) {
	changed := meta.SetStatusCondition(&kv.Status.Conditions, metav1.Condition{
		Type:               conditionDeletionStalled,
		Status:             metav1.ConditionTrue,
		Reason:             reasonCleanupExceededDeadline,
		ObservedGeneration: kv.Generation,
		Message: fmt.Sprintf("key value finalization has not completed within %s of deletion (%s); the finalizer is retained so no backup data or TLS material is orphaned, the resource stays absent from tenant reads and keeps counting against the workspace terminating quota until cleanup succeeds",
			finalizerOverrunWindow(r.FinalizerOverrunAfter), blockedStep),
	})
	if !changed {
		return
	}
	logf.FromContext(ctx).Error(nil, "KeyValue finalization stalled past its bound; surfaced as DeletionStalled",
		"keyvalue", kv.Name, "window", finalizerOverrunWindow(r.FinalizerOverrunAfter), "step", blockedStep)
	_ = updateStatusIfChanged(ctx, r.Client, kv)
}

func (r *KeyValueReconciler) kvDeletionPending(ctx context.Context, kv *appv1alpha1.KeyValue, step string) ctrl.Result {
	if r.kvDeletionOverran(kv) {
		r.recordKVDeletionStalled(ctx, kv, step)
		return ctrl.Result{RequeueAfter: childHealthRequeue}
	}
	return ctrl.Result{RequeueAfter: settleRequeue}
}

func (r *KeyValueReconciler) deleteKeyValueBackupJobs(ctx context.Context, kv *appv1alpha1.KeyValue) (bool, error) {
	var jobs batchv1.JobList
	// By the parent-UID label, which Jobs from before w6/139 carry too.
	if err := r.List(ctx, &jobs, client.InNamespace(kv.Namespace), client.MatchingLabels{
		execution.LabelKeyValueUID: string(kv.UID),
		appv1alpha1.LabelComponent: keyValueBackupComponent,
	}); err != nil {
		return false, fmt.Errorf("list KeyValue backup Jobs: %w", err)
	}
	for idx := range jobs.Items {
		job := &jobs.Items[idx]
		if job.DeletionTimestamp.IsZero() {
			if err := r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil && !apierrors.IsNotFound(err) {
				return false, fmt.Errorf("delete KeyValue backup Job %s: %w", job.Name, err)
			}
		}
	}
	return len(jobs.Items) == 0, nil
}

func (r *KeyValueReconciler) keyValueBackupPurgeJob(kv *appv1alpha1.KeyValue) *batchv1.Job {
	backoff := int32(3)
	name := cleanupJobName(kvPurgeJobPrefix, kv.Name, kv.UID)
	labels := keyValueBackupLabels(kv, keyValueBackupPurgeComponent)
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: kv.Namespace, Labels: labels},
		Spec: batchv1.JobSpec{
			BackoffLimit:          &backoff,
			ActiveDeadlineSeconds: new(keyValueBackupDeadlineSeconds),
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					// No legacy Docker-link env vars (w4/m123) — a platform maintenance pod.
					EnableServiceLinks:           new(false),
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: new(false),
					// Not charged to the services' compute quota (datastore_priority.go).
					PriorityClassName: appv1alpha1.DatastorePriorityClassName,
					Containers: []corev1.Container{{
						Name:    "purge",
						Image:   publish.DefaultAWSCLIImage,
						Command: []string{"/bin/bash", "-ceu"},
						Args: []string{`aws configure set default.s3.addressing_style path
aws --endpoint-url "${ENDPOINT}" s3 rm "${DESTINATION%/}/${KEYVALUE}/" --recursive`},
						Env: []corev1.EnvVar{
							{Name: "HOME", Value: "/tmp"},
							{Name: awsIMDSDisabledEnv, Value: awsIMDSDisabled},
							{Name: "DESTINATION", Value: strings.TrimRight(r.Backup.DestinationPath, "/")},
							{Name: "ENDPOINT", Value: r.Backup.EndpointURL},
							{Name: "KEYVALUE", Value: databaseArchiveBase(kv.Namespace, kv.Name)},
						},
						EnvFrom: []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{
							LocalObjectReference: corev1.LocalObjectReference{Name: r.Backup.S3Secret},
						}}},
						// The purge Job only issues S3 deletes — it mounts no work
						// volume, so it needs no ephemeral-storage budget.
						Resources:       guaranteedResources("50m", "128Mi"),
						SecurityContext: execution.RestrictedContainerSecurityContext(),
					}},
				},
			},
		},
	}
}
