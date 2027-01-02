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
	"errors"
	"fmt"
	"time"

	appsv1 "k8s.io/api/apps/v1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/utils/ptr"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/disksnapshot"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/k8sname"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Nightly disk snapshots (docs/ADR082-persistent-disks.md D5).
//
// Render takes a block snapshot of every disk daily and keeps it at least seven
// days. Hetzner has no volume snapshots at any level, so bex takes the same
// cadence and the same retention at the file level: one CronJob per disk that
// streams the volume through tar → gzip → age into the platform's object store.
const (
	diskBackupComponent    = "disk-backup"
	diskBackupPrefix       = "dskbak-"
	diskPurgePrefix        = "dskpurge-"
	diskPurgeComponent     = "disk-snapshot-purge"
	annotDiskSnapshots     = "app.bex.co/disk-snapshots"
	annotDiskPurgeComplete = "app.bex.co/disk-snapshot-purge-complete"
	annotDiskPurgePending  = "app.bex.co/disk-snapshot-purge-pending"
	// diskBackupRetention is Render's documented "available for at least seven
	// days", and the same number the KeyValue backups keep.
	diskBackupRetention = 7
	// diskBackupDeadlineSeconds bounds one run. A snapshot streams at network
	// speed with no staging, but a large volume full of incompressible data can
	// still take a while; six hours is generous and still finite.
	diskBackupDeadlineSeconds = int64(appv1alpha1.DiskBackupActiveDeadline / time.Second)
	// diskSnapshotMountPath is where the Job mounts the tenant's volume. It is
	// deliberately not the App's own mountPath: what is captured is the
	// volume's contents, wherever the service happens to mount them.
	diskSnapshotMountPath = "/disk"
	// backupTimeZone pins every backup schedule to UTC so a cluster's local
	// zone cannot silently move the window.
	backupTimeZone = "Etc/UTC"
)

// DiskSnapshotStore is the object-store contract for disk snapshots. It is
// separate from BackupStore (the Postgres/KeyValue one) for a reason worth
// stating: restoring a disk needs the DECRYPT half of the key inside the
// cluster, and ADR050 deliberately keeps the platform backup key out of it. A
// dedicated keypair keeps etcd and OpenBao backups out of its reach. The
// operator alone reads that half, in its own namespace, and hands a restore Job
// the key of the one snapshot it restores (disk_restore_key.go).
type DiskSnapshotStore struct {
	// Endpoint is the S3-compatible endpoint; Bucket must be a bucket dedicated
	// to backups, never the Terraform state bucket.
	Endpoint string
	Bucket   string
	Prefix   string
	Region   string
	// S3Secret is a Secret in the App's namespace carrying AWS_ACCESS_KEY_ID
	// and AWS_SECRET_ACCESS_KEY.
	S3Secret string
	// AgePublicKey is the recipient snapshots are encrypted to (safe to inline).
	AgePublicKey string
	// AgeSecret is a Secret in AgeNamespace, the operator's own, holding the
	// matching private key under "private": one age identity a line, the
	// current one and any a rotation keeps for older snapshots. No Job reads it.
	AgeSecret    string
	AgeNamespace string
	// SourceNamespace is where the canonical S3Secret lives (the apps
	// namespace, mirroring the datastore BackupSourceNamespace). When set, the
	// reconciler projects it into each disk-bearing App's own namespace, so a
	// workspace namespace created after `disk-snapshot-secret.sh install` ran
	// still gets its backup credential — previously its first backup Job died
	// in CreateContainerConfigError until an operator re-ran the script
	// (w2/033). Empty ⇒ no projection (single-namespace/dev, byte-identical).
	SourceNamespace string
}

// configured reports whether snapshots can be taken at all. Encryption is not
// optional here, unlike the KeyValue path's opt-in Tier A: a disk snapshot is a
// full copy of a tenant's filesystem leaving the cluster for a third-party
// bucket, so without a recipient key bex takes no snapshot rather than an
// unencrypted one.
func (d DiskSnapshotStore) configured() bool {
	return d.Endpoint != "" && d.Bucket != "" && d.S3Secret != "" && d.AgePublicKey != ""
}

// restorable additionally requires the decrypt half, which only restore needs.
func (d DiskSnapshotStore) restorable() bool {
	return d.configured() && d.AgeSecret != ""
}

func diskBackupName(appName string) string {
	return k8sname.FitCronJob(appv1alpha1.DiskChildName(diskBackupPrefix, appName))
}
func diskPurgeName(app *appv1alpha1.App) string {
	return cleanupJobName(diskPurgePrefix, app.Name, app.UID)
}

// diskBackupSchedule spreads tenant snapshots across 02:00–02:59 UTC — an hour
// before the KeyValue window, so the two backup fleets do not contend for the
// same egress. The App name makes the minute stable across reconciles.
func diskBackupSchedule(appName string) string {
	sum := sha256.Sum256([]byte(appName))
	return fmt.Sprintf("%d %d * * *", int(sum[0])%60, appv1alpha1.DiskBackupHourUTC)
}

// reconcileDiskBackup converges the nightly snapshot CronJob for a disk-bearing
// App, and removes it once the disk is gone.
func (r *AppReconciler) reconcileDiskBackup(ctx context.Context, app *appv1alpha1.App) error {
	if app.Annotations[annotDiskPurgePending] != "" {
		return fmt.Errorf("disk snapshot cleanup must finish before scheduling snapshots")
	}
	name := diskBackupName(app.Name)
	if app.Spec.Disk == nil || !r.DiskSnapshots.configured() {
		// No disk, or no store to write to: the CronJob must not linger, or a
		// detached disk would keep a nightly Job pointed at a missing PVC.
		if app.Annotations[annotDiskProvisioned] == "" {
			return nil
		}
		cron := &batchv1.CronJob{}
		if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: name}, cron); err != nil {
			return client.IgnoreNotFound(err)
		}
		if !metav1.IsControlledBy(cron, app) {
			return nil
		}
		if err := r.markDiskSnapshots(ctx, app); err != nil {
			return err
		}
		return client.IgnoreNotFound(r.Delete(ctx, cron, client.Preconditions{UID: &cron.UID}))
	}
	if r.BackupHelperImage == "" {
		// The Job runs bex's own image, resolved from the operator's Pod. With
		// no image the CronJob would be rejected by the API server on every
		// pass — an error loop that says nothing about the real problem. Fail
		// closed and name it instead: the owner can see that snapshots are not
		// running, which is the one thing a silent backup must never hide.
		setDiskCondition(app, false, appv1alpha1.DiskReasonSnapshotImageUnresolved,
			"cannot schedule disk snapshots: the operator could not resolve its own image (POD_NAME/BEX_BACKUP_HELPER_IMAGE)")
		return nil
	}
	switch key, err := r.projectDiskSnapshotSecret(ctx, app); {
	case apierrors.IsNotFound(err):
		// The canonical credential is absent from the source namespace, so a
		// CronJob would only produce CreateContainerConfigError pods at 02:xx
		// — the silent-unprotected-disk failure this projection exists to end.
		// Name it and take no snapshot instead.
		setDiskCondition(app, false, appv1alpha1.DiskReasonSnapshotCredentialUnavailable,
			fmt.Sprintf("cannot schedule disk snapshots: %v (run scripts/disk-snapshot-secret.sh install)", err))
		return nil
	case errors.Is(err, errNoWorkspaceDiskKey):
		setDiskCondition(app, false, appv1alpha1.DiskReasonSnapshotCredentialUnavailable,
			fmt.Sprintf("cannot schedule disk snapshots: %v", err))
		return nil
	case err != nil:
		return err
	case key == backupKeyPending:
		// A schedule from before stays as it is; a new one starts with the key.
		setDiskCondition(app, false, appv1alpha1.DiskReasonSnapshotCredentialUnavailable,
			"disk snapshots wait for this workspace's own snapshot key")
		return nil
	}
	if err := r.markDiskSnapshots(ctx, app); err != nil {
		return err
	}
	cron := &batchv1.CronJob{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: app.Namespace}}
	_, err := controllerutil.CreateOrUpdate(ctx, r.Client, cron, func() error {
		cron.Labels = diskBackupLabels(app)
		cron.Spec = r.diskBackupCronJobSpec(app)
		return controllerutil.SetControllerReference(app, cron, r.Scheme)
	})
	return err
}

// projectDiskSnapshotSecret places the disk-snapshot S3 credential in a
// disk-bearing App's own namespace, exactly the way the Database/KeyValue
// reconcilers project their backup credential (ADR043 D8.4), and reports the
// key it holds. This is what lets a workspace namespace minted AFTER the
// provision script ran still take its nightly snapshot: the projection happens
// at reconcile time, refreshed on drift, wherever the App actually lives —
// including the bootstrap apps namespace itself, which uses the shared
// credential in place because source and destination coincide.
//
// Where workspace keys are required (DiskSnapshotKeys), the shared credential
// is copied nowhere, and the Jobs of a namespace that can hold no key of its
// own get none. Elsewhere the shared one is written over a workspace's own,
// which nothing maintains any more.
func (r *AppReconciler) projectDiskSnapshotSecret(ctx context.Context, app *appv1alpha1.App) (backupKey, error) {
	src, name := r.DiskSnapshots.SourceNamespace, r.DiskSnapshots.S3Secret
	if src == "" || src == app.Namespace {
		return backupKeyShared, nil
	}
	cl := r.uncachedSecretClient()
	if r.DiskSnapshotKeys == nil {
		return backupKeyShared, projectSharedBackupCredential(ctx, cl, src, app.Namespace, name)
	}
	if !canonicalWorkspace.MatchString(app.Namespace) {
		return backupKeyPending, fmt.Errorf("%w: %s", errNoWorkspaceDiskKey, app.Namespace)
	}
	return projectBackupCredentialScope(ctx, cl, src, app.Namespace, name, r.DiskSnapshotKeys)
}

// errNoWorkspaceDiskKey is a namespace the minter makes no key for, because its
// name is no workspace's id.
var errNoWorkspaceDiskKey = errors.New("no snapshot key can be minted for this namespace")

// diskKeyWait is when to look again at a parked App whose disk waits for its
// workspace's snapshot key: nothing else brings the App back once the key is
// there. 0 when it does not wait.
func (r *AppReconciler) diskKeyWait(app *appv1alpha1.App) time.Duration {
	if r.DiskSnapshotKeys == nil {
		return 0
	}
	disk := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady)
	if disk == nil || disk.Reason != appv1alpha1.DiskReasonSnapshotCredentialUnavailable ||
		!canonicalWorkspace.MatchString(app.Namespace) {
		return 0
	}
	return childHealthRequeue
}

// diskCleanupRequeue is when to look again at an unfinished snapshot cleanup.
func (r *AppReconciler) diskCleanupRequeue(app *appv1alpha1.App) time.Duration {
	if r.diskKeyWait(app) != 0 {
		return backupKeyRequeue
	}
	return settleRequeue
}

// releaseDiskSnapshotKey deletes a workspace's snapshot credential with its
// last disk's snapshots, so that its IAM user can go once no datastore needs
// it either. A disk attached in the old one's place keeps it. The shared
// credential stays, as it always has.
func (r *AppReconciler) releaseDiskSnapshotKey(ctx context.Context, app *appv1alpha1.App) error {
	replaced := app.Spec.Disk != nil && app.DeletionTimestamp.IsZero()
	if r.DiskSnapshotKeys == nil || replaced || !canonicalWorkspace.MatchString(app.Namespace) {
		return nil
	}
	var apps appv1alpha1.AppList
	if err := r.List(ctx, &apps, client.InNamespace(app.Namespace)); err != nil {
		return err
	}
	for i := range apps.Items {
		sibling := &apps.Items[i]
		// One that is purged and going counts for nothing: two disks deleted at
		// once would otherwise each leave the key to the other.
		purged := sibling.Annotations[annotDiskPurgeComplete] == string(sibling.UID) &&
			(sibling.Spec.Disk == nil || !sibling.DeletionTimestamp.IsZero())
		if sibling.UID != app.UID && needsDiskSnapshotKey(sibling) && !purged {
			return nil
		}
	}
	return deleteProjectedBackupCredential(ctx, r.uncachedSecretClient(), app.Namespace, r.DiskSnapshots.S3Secret)
}

func diskBackupLabels(app *appv1alpha1.App) map[string]string {
	labels := (execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID),
		Workspace: diskSnapshotWorkspace(app), Namespace: app.Namespace}).Labels(diskBackupComponent)
	labels["app.kubernetes.io/name"] = diskBackupComponent
	labels["app.kubernetes.io/instance"] = app.Name
	return labels
}

func (r *AppReconciler) diskBackupCronJobSpec(app *appv1alpha1.App) batchv1.CronJobSpec {
	timeZone := backupTimeZone
	labels := diskBackupLabels(app)
	spec := batchv1.CronJobSpec{
		Schedule:                diskBackupSchedule(app.Name),
		TimeZone:                &timeZone,
		StartingDeadlineSeconds: ptr.To(int64(appv1alpha1.DiskBackupStartingDeadline / time.Second)),
		// A second run while one is still uploading would read the volume twice
		// and race the retention sweep.
		ConcurrencyPolicy: batchv1.ForbidConcurrent,
		// The API server stores false when this is unset, and CreateOrUpdate
		// then finds a difference on every pass (w37/076). A suspended service
		// keeps its nightly snapshot: its volume is what it keeps.
		Suspend:                    new(false),
		FailedJobsHistoryLimit:     new(int32(3)),
		SuccessfulJobsHistoryLimit: new(int32(3)),
		JobTemplate: batchv1.JobTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: labels},
			Spec:       r.diskSnapshotJobSpec(app, labels, "backup", nil),
		},
	}
	applyPodSpecServerDefaults(&spec.JobTemplate.Spec.Template.Spec)
	return spec
}

// diskSnapshotJobSpec builds the Job that runs one disk-snapshot command. The
// same shape serves backup, restore and purge — they differ only in the
// argument, the volume they need, and whether they carry the decrypt key.
func (r *AppReconciler) diskSnapshotJobSpec(app *appv1alpha1.App, labels map[string]string, command string, extraEnv []corev1.EnvVar) batchv1.JobSpec {
	mountsVolume := command != "purge"
	capacityGB := diskCapacityGB(app)
	isBackup := command == "backup"
	env := append([]corev1.EnvVar{
		{Name: "BEX_DISK_SNAPSHOT_ENDPOINT", Value: r.DiskSnapshots.Endpoint},
		{Name: "BEX_DISK_SNAPSHOT_BUCKET", Value: r.DiskSnapshots.Bucket},
		{Name: "BEX_DISK_SNAPSHOT_PREFIX", Value: r.DiskSnapshots.Prefix},
		{Name: "BEX_DISK_SNAPSHOT_REGION", Value: r.DiskSnapshots.Region},
		{Name: "BEX_DISK_SNAPSHOT_RETAIN", Value: fmt.Sprint(diskBackupRetention)},
		{Name: "BEX_DISK_MOUNT_PATH", Value: diskSnapshotMountPath},
		{Name: "BEX_DISK_WORKSPACE", Value: diskSnapshotWorkspace(app)},
		{Name: "BEX_DISK_ID", Value: app.Name},
		{Name: "BEX_DISK_SIZE_GB", Value: fmt.Sprint(capacityGB)},
		{Name: "HOME", Value: "/tmp"},
		{Name: awsIMDSDisabledEnv, Value: awsIMDSDisabled},
	}, extraEnv...)
	if command != "purge" {
		env = append(env, corev1.EnvVar{Name: "AGE_PUBLIC_KEY", Value: r.DiskSnapshots.AgePublicKey})
	}

	container := corev1.Container{
		Name:    "snapshot",
		Image:   r.BackupHelperImage,
		Command: []string{"/disk-snapshot"},
		Args:    []string{command},
		Env:     env,
		EnvFrom: []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{
			LocalObjectReference: corev1.LocalObjectReference{Name: r.DiskSnapshots.S3Secret},
		}}},
		// The stream is produced and uploaded in one process with nothing
		// staged, so this needs working memory for the gzip/age buffers only —
		// not a budget derived from the volume's size the way the KeyValue
		// pipeline's EmptyDir must be.
		Resources:       diskSnapshotResources(isBackup, capacityGB),
		SecurityContext: execution.RestrictedContainerSecurityContext(),
	}
	podSpec := corev1.PodSpec{
		// No legacy Docker-link env vars (w4/m123) — a platform maintenance pod.
		EnableServiceLinks:           new(false),
		RestartPolicy:                corev1.RestartPolicyNever,
		AutomountServiceAccountToken: new(false),
	}
	if mountsVolume {
		container.VolumeMounts = []corev1.VolumeMount{{
			Name: diskVolumeName, MountPath: diskSnapshotMountPath, ReadOnly: isBackup,
		}}
		// Volume-touching commands run as root with exactly the DAC bypass a
		// backup needs. The operator image is USER 65532, and a non-root uid
		// cannot read a real ext4 volume: lost+found is root-owned 0700, and
		// tenant files carry whatever uid the service wrote them with — so
		// every backup died with "permission denied" on the first real PVC
		// (found live by the w2/m86 prod drill; the CAPD e2e's local-path
		// volume is a 777 hostPath dir, which hid it). fsGroup is not an
		// alternative: kubelet would recursively chown/chmod the tenant's
		// files at publish time. All three added capabilities are on the PSS
		// baseline allowlist (tenant namespaces enforce baseline); restore
		// additionally needs CHOWN/FOWNER to re-create archived ownership, and
		// backup's read-only bind makes the write caps inert there.
		container.SecurityContext = &corev1.SecurityContext{
			RunAsUser:                new(int64(0)),
			RunAsGroup:               new(int64(0)),
			AllowPrivilegeEscalation: new(false),
			Capabilities: &corev1.Capabilities{
				Drop: []corev1.Capability{"ALL"},
				Add:  []corev1.Capability{"DAC_OVERRIDE", "CHOWN", "FOWNER"},
			},
			SeccompProfile: &corev1.SeccompProfile{Type: corev1.SeccompProfileTypeRuntimeDefault},
		}
		// The claim SOURCE is deliberately never ReadOnly, only the container's
		// bind above. A read-only source makes the CSI node-publish itself ro,
		// and on the LUKS class that is a direct `mount -o ro` of the mapper
		// device — which the kernel refuses (EBUSY) while the service's own pod
		// holds the same device rw, so a running app's nightly backup could
		// never mount (found live by the w2/m86 prod drill). Publishing rw
		// shares the existing superblock; the container still sees a read-only
		// bind, which is the guarantee that matters.
		podSpec.Volumes = []corev1.Volume{{
			Name: diskVolumeName,
			VolumeSource: corev1.VolumeSource{
				PersistentVolumeClaim: &corev1.PersistentVolumeClaimVolumeSource{
					ClaimName: diskPVCName(app.Name),
				},
			},
		}}
		// The volume is ReadWriteOnce. A second pod may mount it only on the
		// node that already has it attached, so the snapshot pod sits beside the
		// service's own pod. While the service runs, that is required: on any
		// other node the mount fails with Multi-Attach until the Job's deadline,
		// and MostAllocated packing routinely leaves the service's node too full
		// for a preference to win (the 2026-11 node roll stranded nightly
		// backups exactly that way). A suspended or scaled-to-zero service has
		// no pod to sit beside and its volume attaches anywhere, and restore
		// runs after the service is scaled down, so those only prefer it.
		// The snapshot pod carries the same app label, so when no service pod
		// exists yet (a first release still failing) the required term matches
		// the pod itself and it schedules anywhere rather than hanging.
		beside := corev1.PodAffinityTerm{
			LabelSelector: &metav1.LabelSelector{MatchLabels: map[string]string{labelApp: app.Name}},
			TopologyKey:   "kubernetes.io/hostname",
		}
		podSpec.Affinity = &corev1.Affinity{PodAffinity: &corev1.PodAffinity{}}
		if command == "backup" && effectiveReplicas(app) > 0 {
			podSpec.Affinity.PodAffinity.RequiredDuringSchedulingIgnoredDuringExecution = []corev1.PodAffinityTerm{beside}
		} else {
			podSpec.Affinity.PodAffinity.PreferredDuringSchedulingIgnoredDuringExecution = []corev1.WeightedPodAffinityTerm{{
				Weight: 100, PodAffinityTerm: beside,
			}}
		}
		// That node may be one of the App's dedicated serving pool (a large
		// tier, w2/m250), whose taint would otherwise strand the snapshot
		// beside a volume it can never reach. Use App.RunningTier() so a
		// save-only compute plan change targeting another pool does not strand
		// backup or restore Jobs Pending before the deploy moves the service.
		execution.TolerateServingPool(&podSpec, tiers.Compute.ServingPool(app.RunningTier()))
	}
	podSpec.Containers = []corev1.Container{container}

	spec := batchv1.JobSpec{
		BackoffLimit:          new(int32(2)),
		ActiveDeadlineSeconds: new(diskBackupDeadlineSeconds),
		Template: corev1.PodTemplateSpec{
			ObjectMeta: metav1.ObjectMeta{Labels: labels},
			Spec:       podSpec,
		},
	}
	applyPodSpecServerDefaults(&spec.Template.Spec)
	return spec
}

// diskSnapshotResources reserves no CPU and no memory, keeping the full limits.
// A running service's snapshot must schedule onto that service's node, and
// bin-packing fills nodes to the last few millicores and mebibytes (a
// 2026-11-05 backup could not fit even a 10m request, and 64Mi of memory kept
// three backups off a node 99.4% requested until their deadline on 2026-12-15,
// w10/m1179), so the stream runs on spare capacity up to its limits instead of
// failing to schedule at all. Under memory pressure the kubelet evicts it
// before the service it sits beside, and the Job tries again. A restore runs
// with the service scaled down, so its node has the service's memory to spare.
// The explicit zeros are kept: a LimitRange default applies only when a
// request is absent.
//
// A backup's memory limit also covers what its uploader buffers: the parts grow
// with the disk so a large volume stays under S3's part limit
// (disksnapshot.PlanUpload), and a disk's parts can pass a GiB. Only the
// buffering beyond what a small disk already uses is added, and a restore or a
// purge uploads nothing.
func diskSnapshotResources(isBackup bool, capacityGB int64) corev1.ResourceRequirements {
	memory := resource.MustParse("256Mi")
	if isBackup {
		if extra := disksnapshot.PlanUpload(capacityGB).BufferBytes() - disksnapshot.PlanUpload(0).BufferBytes(); extra > 0 {
			memory.Add(*resource.NewQuantity(extra, resource.BinarySI))
		}
	}
	res := backupResources("100m", memory.String(), diskSnapshotEphemeralBudget())
	res.Requests = res.Requests.DeepCopy()
	res.Requests[corev1.ResourceCPU] = resource.MustParse("0")
	res.Requests[corev1.ResourceMemory] = resource.MustParse("0")
	return res
}

// diskCapacityGB is the volume's capacity as far as the operator knows it: the
// largest of the size requested, the size the claim was allocated and the size
// the filesystem reports. A volume only grows, and a 1 GB disk sits on a 10 GB
// volume, so the largest is what bounds a snapshot's stream.
func diskCapacityGB(app *appv1alpha1.App) int64 {
	capacity := int64(diskAllocatedGB(app))
	if app.Spec.Disk != nil {
		capacity = max(capacity, int64(app.Spec.Disk.SizeGB))
	}
	if app.Status.Disk != nil {
		capacity = max(capacity, int64(app.Status.Disk.CapacityGB))
	}
	return capacity
}

// diskSnapshotEphemeralBudget bounds the Job's writable layer. The pipeline
// stages nothing, so this only has to cover logs and the multipart uploader's
// in-flight parts — not a budget derived from the volume's size.
func diskSnapshotEphemeralBudget() resource.Quantity { return resource.MustParse("1Gi") }

// diskSnapshotWorkspace is the object-store path segment a disk's snapshots
// live under. The tenant label is the workspace when the App carries one; a
// hand-applied CR without it falls back to its namespace, which is still a
// per-tenant scope under ADR043.
func diskSnapshotWorkspace(app *appv1alpha1.App) string {
	if tenant := app.Labels[labelWorkspace]; tenant != "" {
		return tenant
	}
	// The control plane also stamps the workspace as a bare tenant label on the
	// CR itself; either is a per-tenant scope under ADR043.
	if tenant := app.Labels[appv1alpha1.LabelTenant]; tenant != "" {
		return tenant
	}
	return app.Namespace
}

// markDiskSnapshots records cleanup authority before any snapshot writer is
// created or removed. It survives a configuration loss or manager restart.
func (r *AppReconciler) markDiskSnapshots(ctx context.Context, app *appv1alpha1.App) error {
	if app.Annotations[annotDiskSnapshots] == string(app.UID) && app.Annotations[annotDiskPurgeComplete] == "" {
		return nil
	}
	return r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotDiskSnapshots, string(app.UID))
		delete(meta.Annotations, annotDiskPurgeComplete)
	})
}

func (r *AppReconciler) markDiskSnapshotCleanup(ctx context.Context, app *appv1alpha1.App) error {
	if app.Annotations[annotDiskPurgePending] == string(app.UID) {
		return nil
	}
	return r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotDiskSnapshots, string(app.UID))
		metav1.SetMetaDataAnnotation(meta, annotDiskPurgePending, string(app.UID))
	})
}

// reconcileDiskSnapshotCleanup stops every owned writer before purging, then
// retains the App until the successful purge Job and its Pods are observed gone.
func (r *AppReconciler) reconcileDiskSnapshotCleanup(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	hadDisk := app.Spec.Disk != nil || app.Annotations[annotDiskProvisioned] != ""
	if !hadDisk && app.Annotations[annotDiskSnapshots] == "" {
		return true, nil
	}
	if workspace, alias := app.Labels[labelWorkspace], app.Labels[appv1alpha1.LabelTenant]; app.Namespace == "" ||
		(workspace != "" && workspace != app.Namespace) || (alias != "" && alias != app.Namespace) {
		return false, fmt.Errorf("disk snapshot cleanup scope does not match the App namespace")
	}
	for _, key := range []string{annotDiskSnapshots, annotDiskPurgePending, annotDiskPurgeComplete} {
		if marker := app.Annotations[key]; marker != "" && marker != string(app.UID) {
			return false, fmt.Errorf("disk snapshot cleanup belongs to a different App lifetime")
		}
	}
	if hadDisk && r.DiskSnapshots.configured() && app.Annotations[annotDiskSnapshots] == "" {
		if err := r.markDiskSnapshots(ctx, app); err != nil {
			return false, err
		}
	}
	if app.Annotations[annotDiskSnapshots] != "" {
		if err := r.markDiskSnapshotCleanup(ctx, app); err != nil {
			return false, err
		}
	}
	writersGone, err := r.quiesceDiskSnapshotWriters(ctx, app)
	if err != nil || !writersGone {
		return false, err
	}
	if app.Annotations[annotDiskSnapshots] == "" {
		return true, nil // a disk in a cluster where snapshots were never enabled
	}
	if app.UID == "" {
		return false, fmt.Errorf("cannot purge disk snapshots without an App UID")
	}
	if app.Annotations[annotDiskPurgeComplete] != string(app.UID) {
		if ready, err := r.prepareDiskSnapshotPurge(ctx, app); err != nil || !ready {
			return false, err
		}
	}
	job, err := r.diskSnapshotPurgeJob(app)
	if err != nil {
		return false, err
	}
	done, err := reconcileCleanupJob(ctx, r.Client, app, job, annotDiskPurgeComplete)
	if err != nil || !done {
		return false, err
	}
	return true, r.releaseDiskSnapshotKey(ctx, app)
}

// prepareDiskSnapshotPurge puts the credential the purge Job signs with in the
// App's namespace. False means the workspace's own key is not minted yet.
func (r *AppReconciler) prepareDiskSnapshotPurge(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	store := r.DiskSnapshots
	if store.Endpoint == "" || store.Bucket == "" || store.S3Secret == "" || r.BackupHelperImage == "" {
		return false, fmt.Errorf("disk snapshot purge configuration is unavailable")
	}
	switch key, err := r.projectDiskSnapshotSecret(ctx, app); {
	case errors.Is(err, errNoWorkspaceDiskKey):
		// Purged with the credential the namespace still has.
	case err != nil:
		return false, fmt.Errorf("project disk snapshot purge credential: %w", err)
	case key == backupKeyPending:
		setDiskCondition(app, false, appv1alpha1.DiskReasonSnapshotCredentialUnavailable,
			"deleting the disk's snapshots waits for this workspace's own snapshot key")
		return false, nil
	}
	if err := validateAWSCredentialSecret(ctx, r.uncachedSecretClient(), app.Namespace, store.S3Secret); err != nil {
		return false, fmt.Errorf("disk snapshot purge %w", err)
	}
	return true, nil
}

func (r *AppReconciler) diskSnapshotPurgeJob(app *appv1alpha1.App) (*batchv1.Job, error) {
	labels := (execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID),
		Workspace: diskSnapshotWorkspace(app), Namespace: app.Namespace}).Labels(diskPurgeComponent)
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: diskPurgeName(app), Namespace: app.Namespace, Labels: labels,
	}}
	job.Spec = r.diskSnapshotJobSpec(app, labels, "purge", nil)
	if err := controllerutil.SetControllerReference(app, job, r.Scheme); err != nil {
		return nil, err
	}
	return job, nil
}

func diskSnapshotWriterOwned(app *appv1alpha1.App, obj metav1.Object, parents map[types.UID]bool) bool {
	owner := metav1.GetControllerOf(obj)
	if owner != nil && owner.Kind == appKind && owner.UID != app.UID {
		return false
	}
	if uid := obj.GetLabels()[execution.LabelAppUID]; uid != "" {
		return (execution.ArtifactIdentity{Name: app.Name, UID: string(app.UID)}).Owns(obj)
	}
	return owner != nil && ((owner.Kind == appKind && owner.UID == app.UID && app.UID != "") || parents[owner.UID])
}

func (r *AppReconciler) quiesceDiskSnapshotWriters(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	// Legacy writers lack App UID labels. Foreground deletion retains their
	// CronJob/Job owner chain until the dependent Pods are gone.
	objects, hasBackupWriter, err := r.collectDiskSnapshotWriters(ctx, app)
	if err != nil {
		return false, err
	}
	if len(objects) == 0 {
		return true, nil
	}
	if hasBackupWriter {
		if err := r.markDiskSnapshotCleanup(ctx, app); err != nil {
			return false, err
		}
	}
	for _, obj := range objects {
		if obj.GetDeletionTimestamp().IsZero() {
			uid := obj.GetUID()
			if err := r.Delete(ctx, obj, client.Preconditions{UID: &uid}, client.PropagationPolicy(metav1.DeletePropagationForeground)); err != nil && !apierrors.IsNotFound(err) {
				return false, err
			}
		}
	}
	return false, nil
}

func (r *AppReconciler) collectDiskSnapshotWriters(ctx context.Context, app *appv1alpha1.App) ([]client.Object, bool, error) {
	parents := map[types.UID]bool{}
	seenJobs := map[types.UID]bool{}
	var restoreJobUID types.UID
	var objects []client.Object
	hasBackupWriter := false
	strict := app.Annotations[annotDiskSnapshots] != ""

	cron := &batchv1.CronJob{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: diskBackupName(app.Name)}, cron); err == nil {
		if diskSnapshotWriterOwned(app, cron, parents) {
			parents[cron.UID] = true
			hasBackupWriter = true
			objects = append(objects, cron)
		} else if strict {
			return nil, false, fmt.Errorf("disk snapshot schedule belongs to a different App lifetime")
		}
	} else if !apierrors.IsNotFound(err) {
		return nil, false, err
	}

	// Look up the restore Job directly by name too, so a lingering dskrst- Job
	// is always removed during disk teardown even when annotDiskSnapshots is
	// absent or the Job lacks backup-component labels (w35/m826). A restore Job
	// reads snapshots rather than writing them, so finding it alone never sets
	// hasBackupWriter (which would require an S3 purge).
	restoreName := diskRestoreName(app.Name)
	restoreJob := &batchv1.Job{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: restoreName}, restoreJob); err == nil {
		if diskSnapshotWriterOwned(app, restoreJob, parents) {
			parents[restoreJob.UID] = true
			seenJobs[restoreJob.UID] = true
			restoreJobUID = restoreJob.UID
			objects = append(objects, restoreJob)
		} else if strict {
			return nil, false, fmt.Errorf("disk snapshot Job %s belongs to an unverified App lifetime", restoreJob.Name)
		}
	} else if !apierrors.IsNotFound(err) {
		return nil, false, err
	}

	jobs, jobHasBackup, jobRestoreUID, err := r.collectDiskWriterJobs(ctx, app, parents, seenJobs, restoreName, strict)
	if err != nil {
		return nil, false, err
	}
	if jobRestoreUID != "" {
		restoreJobUID = jobRestoreUID
	}
	hasBackupWriter = hasBackupWriter || jobHasBackup
	objects = append(objects, jobs...)

	pods, podHasBackup, err := r.collectDiskWriterPods(ctx, app, parents, restoreJobUID, strict)
	if err != nil {
		return nil, false, err
	}
	hasBackupWriter = hasBackupWriter || podHasBackup
	objects = append(objects, pods...)
	return objects, hasBackupWriter, nil
}

func isDiskBackupWriter(obj metav1.Object) bool {
	return obj.GetLabels()[execution.LabelComponent] == diskBackupComponent || obj.GetLabels()["app.kubernetes.io/name"] == diskBackupComponent
}

func (r *AppReconciler) collectDiskWriterJobs(ctx context.Context, app *appv1alpha1.App, parents, seenJobs map[types.UID]bool, restoreName string, strict bool) ([]client.Object, bool, types.UID, error) {
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(app.Namespace), client.MatchingLabels{labelApp: app.Name}); err != nil {
		return nil, false, "", err
	}
	var objects []client.Object
	hasBackupWriter := false
	var restoreJobUID types.UID
	for i := range jobs.Items {
		job := &jobs.Items[i]
		if seenJobs[job.UID] || !isDiskBackupWriter(job) {
			continue
		}
		if !diskSnapshotWriterOwned(app, job, parents) {
			if strict {
				return nil, false, "", fmt.Errorf("disk snapshot Job %s belongs to an unverified App lifetime", job.Name)
			}
			continue
		}
		parents[job.UID] = true
		if job.Name == restoreName {
			restoreJobUID = job.UID
		} else {
			hasBackupWriter = true
		}
		objects = append(objects, job)
	}
	return objects, hasBackupWriter, restoreJobUID, nil
}

func (r *AppReconciler) collectDiskWriterPods(ctx context.Context, app *appv1alpha1.App, parents map[types.UID]bool, restoreJobUID types.UID, strict bool) ([]client.Object, bool, error) {
	var pods corev1.PodList
	if err := r.List(ctx, &pods, client.InNamespace(app.Namespace), client.MatchingLabels{labelApp: app.Name}); err != nil {
		return nil, false, err
	}
	var objects []client.Object
	hasBackupWriter := false
	for i := range pods.Items {
		pod := &pods.Items[i]
		owner := metav1.GetControllerOf(pod)
		ownedByRestore := owner != nil && restoreJobUID != "" && owner.UID == restoreJobUID
		if !ownedByRestore && !isDiskBackupWriter(pod) {
			continue
		}
		if !diskSnapshotWriterOwned(app, pod, parents) {
			if strict {
				return nil, false, fmt.Errorf("disk snapshot Pod %s belongs to an unverified App lifetime", pod.Name)
			}
			continue
		}
		if !ownedByRestore {
			hasBackupWriter = true
		}
		objects = append(objects, pod)
	}
	return objects, hasBackupWriter, nil
}

// --- Restore (ADR082 D5) ---

const (
	diskRestorePrefix = "dskrst-"
	// annotDiskRestored records the snapshot the last completed restore used.
	// It is what makes the intent edge-triggered: the operator acts when
	// spec.disk.restoreSnapshot differs from this, so a finished restore does
	// not loop, and re-requesting the SAME snapshot deliberately runs again.
	annotDiskRestored           = appv1alpha1.DiskRestoredAnnotation
	annotDiskRestoreFailed      = appv1alpha1.DiskRestoreFailedAnnotation
	annotDiskRestoreStarted     = appv1alpha1.DiskRestoreStartedAnnotation
	annotDiskRestoreCompletedAt = appv1alpha1.DiskRestoreCompletedAtAnnotation
	// annotDiskRestoreRequest records, on the restore Job, which request it
	// serves (App.DiskRestoreRequest).
	annotDiskRestoreRequest = "app.bex.co/disk-restore-request"
	// diskRestorePoll is how often a mid-restore App is re-checked. A restore
	// streams a whole volume back, so this is a progress poll, not a timeout.
	diskRestorePoll = 15 * time.Second
)

func diskRestoreName(appName string) string {
	return appv1alpha1.DiskChildName(diskRestorePrefix, appName)
}

// reconcileDiskRestore runs a requested restore to completion.
//
// The sequence is forced by the volume: a ReadWriteOnce disk cannot be rewritten
// underneath a running service, and a half-restored filesystem must never be
// served. So the service is scaled to zero first, the Job gets the freed volume
// to itself, and only a SUCCEEDED Job clears the request — a failed one leaves
// the intent in place, visible, and retryable, rather than quietly bringing the
// service back up on partially-restored data.
//
// It reports whether the App is mid-restore, which halts the rest of the
// reconcile so nothing scales the service back up while the Job is running.
func (r *AppReconciler) reconcileDiskRestore(ctx context.Context, app *appv1alpha1.App) (bool, error) {
	if !diskRestoreOwed(app) {
		if app.DiskRestoreRequest() == "" {
			// A request taken back by hand: the volume is used as it is.
			return false, r.clearDiskRestoreStarted(ctx, app)
		}
		return false, nil
	}
	requested := app.Spec.Disk.RestoreSnapshot
	request := app.DiskRestoreRequest()
	if !r.DiskSnapshots.restorable() || r.BackupHelperImage == "" {
		// Never start a restore that cannot finish: the Job wipes the volume
		// before it extracts, so one that fails to start correctly would
		// destroy data and restore nothing.
		setDiskCondition(app, false, appv1alpha1.DiskReasonSnapshotStoreUnavailable,
			"a snapshot restore was requested but the snapshot store, decrypt key, or operator image is not available")
		return diskRestoreUnfinished(app), nil
	}

	job := &batchv1.Job{}
	key := client.ObjectKey{Namespace: app.Namespace, Name: diskRestoreName(app.Name)}
	switch err := r.Get(ctx, key, job); {
	case apierrors.IsNotFound(err):
		return r.startDiskRestore(ctx, app, requested, request)
	case err != nil:
		return true, err
	}

	if job.DeletionTimestamp != nil {
		setDiskCondition(app, false, appv1alpha1.DiskReasonRestorePending, "clearing the previous restore before this one")
		return true, nil
	}
	if job.Status.Succeeded == 0 {
		// An earlier operator started this Job without recording it.
		if err := r.markDiskRestoreStarted(ctx, app); err != nil {
			return true, err
		}
		if !restoreJobFailed(job) {
			if err := r.ensureDiskRestoreKey(ctx, app, job); err != nil {
				// The Job's pod waits for its key, and the next poll tries again.
				logf.FromContext(ctx).Error(err, "disk restore Job has no key yet", "app", app.Name, "job", job.Name)
			}
		}
	}
	if restoreJobRequest(job) != request {
		if job.Status.Succeeded == 0 && !restoreJobFailed(job) {
			// A restore for an earlier request is still writing the volume.
			// Never interrupt it: the new one starts after it ends.
			setDiskCondition(app, false, appv1alpha1.DiskReasonRestoreRunning, "finishing an earlier restore before this one")
			return true, nil
		}
		// A finished Job for an earlier request (a retry after a failure, or
		// the same snapshot asked for again). Clear it; the next pass stops
		// the service and starts this request's Job.
		if job.Status.Succeeded > 0 {
			if err := r.clearDiskRestoreStarted(ctx, app); err != nil {
				return true, err
			}
		}
		if err := r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil &&
			!apierrors.IsNotFound(err) {
			return true, err
		}
		setDiskCondition(app, false, appv1alpha1.DiskReasonRestorePending, "clearing the previous restore before this one")
		return true, nil
	}

	switch {
	case job.Status.Succeeded > 0:
		// Record what was restored, delete the Job, and let the normal reconcile
		// bring the service back on the restored volume.
		if err := r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
			metav1.SetMetaDataAnnotation(meta, annotDiskRestored, request)
			delete(meta.Annotations, annotDiskRestoreFailed)
			delete(meta.Annotations, annotDiskRestoreStarted)
			metav1.SetMetaDataAnnotation(meta, annotDiskRestoreCompletedAt, time.Now().UTC().Format(time.RFC3339))
		}); err != nil {
			return true, err
		}
		if err := r.Delete(ctx, job, client.PropagationPolicy(metav1.DeletePropagationBackground)); err != nil &&
			!apierrors.IsNotFound(err) {
			return true, err
		}
		setDiskCondition(app, true, appv1alpha1.DiskReasonRestored, fmt.Sprintf("restored the disk from %s", requested))
		return false, nil
	case restoreJobFailed(job):
		// Deliberately terminal: the volume may hold a partial extraction, so
		// the service stays down and the request stays pending until an owner
		// retries or clears it. Bringing it up here would serve half a disk.
		return r.failDiskRestore(ctx, app, request)
	default:
		setDiskCondition(app, false, appv1alpha1.DiskReasonRestoreRunning, fmt.Sprintf("restoring the disk from %s", requested))
		return true, nil
	}
}

// startDiskRestore opens the requested snapshot, stops the service and creates
// the restore Job, over as many passes as the stop takes. A snapshot that
// cannot be opened ends the request there, one attempt per ask, with the
// service still running.
func (r *AppReconciler) startDiskRestore(ctx context.Context, app *appv1alpha1.App, requested, request string) (bool, error) {
	if app.Annotations[annotDiskRestoreFailed] == request {
		return r.failDiskRestore(ctx, app, request)
	}
	if key, err := r.projectDiskSnapshotSecret(ctx, app); err == nil && key == backupKeyPending {
		return diskRestoreUnfinished(app), nil // the request waits for the key, as its condition says
	}
	stopped, detached, err := r.diskServiceStopped(ctx, app)
	if err != nil {
		return true, err
	}
	if detached {
		// An initial deploy hook still running mounts the same volume beside
		// the service's node. It is left to finish, like an earlier restore:
		// the restore starts once it has let go (w33/m435).
		if held, err := r.initialDeployHookHoldsDisk(ctx, app); err != nil || held {
			setDiskCondition(app, false, appv1alpha1.DiskReasonRestorePending, "waiting for the initial deploy hook to finish before restoring the disk")
			return true, err
		}
	}
	// Opened before the stop and again for the Job, not on every pass between.
	var fileKey []byte
	if !stopped || detached {
		if fileKey, err = r.openDiskSnapshot(ctx, app, requested); err != nil {
			logf.FromContext(ctx).Error(err, "disk restore not started", "app", app.Name, "request", request)
			if !retryDiskRestoreOpen(app, err) {
				return r.failDiskRestore(ctx, app, request)
			}
			if !stopped && !diskRestoreUnfinished(app) {
				return false, nil // the service runs on until the snapshot can be read
			}
			setDiskCondition(app, false, appv1alpha1.DiskReasonRestorePending, "the snapshot could not be read yet; trying again before restoring the disk")
			return true, nil
		}
	}
	// Recorded before the stop, so a step below that errors leaves the
	// downtime explained.
	setDiskCondition(app, false, appv1alpha1.DiskReasonRestorePending, "stopping the service before restoring its disk")
	// Scale to zero BEFORE the Job exists: the restore container mounts the
	// same claim, and starting it while the service still holds the volume
	// would either block on attach or, worse, rewrite files under a live
	// process. A rollout's disk holder has nothing left to hold for.
	r.releaseDiskHold(ctx, app, diskHoldEndStopped)
	// Only a pass that found it stopped goes on: detached is from before the
	// snapshot was opened, and a service still up may have started pods since.
	if err := r.scaleDeploymentToZero(ctx, app); err != nil || !stopped || !detached {
		return true, err
	}
	if err := r.markDiskRestoreStarted(ctx, app); err != nil {
		return true, err
	}
	return true, r.createDiskRestoreJob(ctx, app, requested, request, fileKey)
}

// restoreJobFailed reports a restore Job that ended without restoring: its one
// attempt failed, or its deadline passed. A Job no pod was ever created for (a
// storage or compute quota refused it) counts no failed pod, and only its
// condition says it ended.
func restoreJobFailed(job *batchv1.Job) bool {
	return job.Status.Failed > 0 || execution.JobHasCondition(job, batchv1.JobFailed)
}

// stampDiskRestoreDowntime records that the service is down for its disk
// restore: Ready is False, with the restore's own reason, from the pass that
// stops the service until an instance is ready again. A Running service kept
// Ready=True through it, so bex-api could not tell a service starting again
// after a restore from one whose instance had just failed, and read a service
// that a failed restore left stopped as healthy.
//
// Ready keeps the generation it was observed at, because this pass ends before
// it acts on the spec. In any other phase Ready already says why the service is
// not ready, or that it is parked.
func stampDiskRestoreDowntime(app *appv1alpha1.App) {
	// No instance is left for an earlier pass's observation to describe.
	meta.SetStatusCondition(&app.Status.Conditions, servingUnobserved(app))
	ready := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionReady)
	if app.Status.Phase != appv1alpha1.PhaseRunning || ready == nil {
		return
	}
	reason, message := appv1alpha1.DiskReasonRestoreRunning, "the service is stopped while its disk is restored from a snapshot"
	if disk := meta.FindStatusCondition(app.Status.Conditions, appv1alpha1.ConditionDiskReady); disk != nil && disk.Reason == appv1alpha1.DiskReasonRestoreFailed {
		reason, message = disk.Reason, "restoring the disk from a snapshot failed; the service is stopped until a restore succeeds"
	}
	meta.SetStatusCondition(&app.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason,
		Message: message, ObservedGeneration: ready.ObservedGeneration,
	})
	keepHealthCheckFailureWithReady(app)
}

// scaleDeploymentToZero takes the service to zero without touching
// spec.replicas, so the owner's own instance count is what it comes back to —
// for a disk restore, for a canceled release nothing served (w1/132), and for an
// ended first release that a newer one replaces (stopReplacedFirstRelease).
func (r *AppReconciler) scaleDeploymentToZero(ctx context.Context, app *appv1alpha1.App) error {
	dep := &appsv1.Deployment{}
	key := client.ObjectKey{Namespace: app.Namespace, Name: app.Name}
	if err := r.Get(ctx, key, dep); err != nil {
		if apierrors.IsNotFound(err) {
			return nil // nothing running; the volume is already free
		}
		return err
	}
	if dep.Spec.Replicas != nil && *dep.Spec.Replicas == 0 {
		return nil
	}
	base := dep.DeepCopy()
	dep.Spec.Replicas = new(int32(0))
	return r.Patch(ctx, dep, client.MergeFrom(base))
}

// diskServiceStopped reports whether the service is scaled to zero, and whether
// it has no pods left, which is what frees a ReadWriteOnce volume for the
// restore Job to mount.
//
// It reads the Deployment's own status rather than listing pods by app label.
// The snapshot Jobs' pods carry that same label and linger after completing
// (the CronJob keeps a few for history), so a label list would count a finished
// backup pod as "the service is still running" and the restore would never
// start — which is exactly what happened the first time this ran on a cluster.
func (r *AppReconciler) diskServiceStopped(ctx context.Context, app *appv1alpha1.App) (stopped, detached bool, err error) {
	dep := &appsv1.Deployment{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, dep); err != nil {
		if apierrors.IsNotFound(err) {
			return true, true, nil // nothing to hold the volume
		}
		return false, false, err
	}
	if dep.Status.ObservedGeneration < dep.Generation {
		return specReplicas(dep) == 0, false, nil // the status is of an earlier spec
	}
	// Status.Replicas counts pods the Deployment still owns, terminating ones
	// included, so it goes to zero exactly when the volume is released.
	return specReplicas(dep) == 0, dep.Status.Replicas == 0, nil
}

// diskRestoreOwed reports a restore the owner requested that no completed
// restore has served yet.
func diskRestoreOwed(app *appv1alpha1.App) bool {
	request := app.DiskRestoreRequest()
	return request != "" && app.Annotations[annotDiskRestored] != request
}

// restoreJobRequest is the request a restore Job serves. A Job created before
// requests were recorded serves its snapshot alone.
func restoreJobRequest(job *batchv1.Job) string {
	if request, ok := job.Annotations[annotDiskRestoreRequest]; ok {
		return request
	}
	return restoreJobEnv(job, disksnapshot.SnapshotKeyEnv)
}

// restoreJobEnv is the value a restore Job gives its environment variable name.
func restoreJobEnv(job *batchv1.Job, name string) string {
	for _, c := range job.Spec.Template.Spec.Containers {
		for _, e := range c.Env {
			if e.Name == name {
				return e.Value
			}
		}
	}
	return ""
}

func (r *AppReconciler) createDiskRestoreJob(ctx context.Context, app *appv1alpha1.App, object, request string, fileKey []byte) error {
	if err := r.deleteDiskRestoreKey(ctx, app); err != nil {
		return err
	}
	labels := diskBackupLabels(app)
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{
		Name: diskRestoreName(app.Name), Namespace: app.Namespace, Labels: labels,
		Annotations: map[string]string{annotDiskRestoreRequest: request},
	}}
	job.Spec = r.diskSnapshotJobSpec(app, labels, "restore", []corev1.EnvVar{
		{Name: disksnapshot.SnapshotKeyEnv, Value: object},
		{Name: disksnapshot.FileKeyEnv, ValueFrom: &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: diskRestoreKeyName(app.Name)},
			Key:                  diskFileKeyKey,
		}}},
	})
	// One attempt. A restore is destructive and re-running it automatically
	// would repeat the wipe; an owner decides whether to try again.
	job.Spec.BackoffLimit = new(int32(0))
	if err := controllerutil.SetControllerReference(app, job, r.Scheme); err != nil {
		return err
	}
	switch err := r.Create(ctx, job); {
	case apierrors.IsAlreadyExists(err):
		return nil // the next pass finds it and gives it its key
	case err != nil:
		return err
	}
	return r.writeDiskRestoreKey(ctx, app, job, fileKey)
}
