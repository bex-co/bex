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
	"fmt"
	"slices"
	"strings"
	"time"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	exportWorkVolume = "export-work"
	// maxConcurrentExportsPerDB bounds simultaneous active pg_dump Jobs per Database
	// so a tenant cannot fan out unbounded long-running exports (codex-security #13).
	maxConcurrentExportsPerDB = 3
	// exportWorkVolumeSize bounds the disk-backed work volume each pg_dump Job uses.
	exportWorkVolumeSize = 20 * (1 << 30) // 20 GiB
	// logicalExportsPrefix is where every logical export lives below the backup
	// destination, one prefix per database archive base (logicalExportObjectKey).
	logicalExportsPrefix = "logical-exports"
)

// cnpgExportImages pins every Postgres major a tenant may request for the
// logical-export pg_dump Job (round-16 #11). The set is closed by
// DatabaseSpec.Version's kubebuilder enum — adding a major without a digest
// here fails TestCNPGExportImagesArePinnedForEveryPermittedVersion. Digests
// are the multi-arch index digests from
// `docker buildx imagetools inspect ghcr.io/cloudnative-pg/postgresql:<v>`.
var cnpgExportImages = map[string]string{
	"13": "ghcr.io/cloudnative-pg/postgresql:13@sha256:bd12cfd185d2a5cb09ac51dd7c61cb7801da6250e8d9bd72d2891fcdedace32b",
	"14": "ghcr.io/cloudnative-pg/postgresql:14@sha256:d9bbdd7ab2bcb4c2b89bc6c9e7285060c674581c81c883c706488a66a5e0c0d9",
	"15": "ghcr.io/cloudnative-pg/postgresql:15@sha256:cbab476b80bb605e9563a6ae9b0fa7fedc0e6fa923986a99c332fd740ec80611",
	"16": "ghcr.io/cloudnative-pg/postgresql:16@sha256:e38d10bb2c7420e62efe9afabf207c005d93cdcf30f19f692d047f7dc660271e",
	"17": "ghcr.io/cloudnative-pg/postgresql:17@sha256:03cacc5491ebdabf58eeecec2ae401076f1062f14f84af9956fd6ec235082188",
	"18": "ghcr.io/cloudnative-pg/postgresql:18@sha256:d7a81cb5da3182d95d0da5fabfb9e484e375db899dcd54b684105f1e8966e9ca",
	// Upstream publishes no bare "19" tag: this is the bookworm system image
	// the 19 operand is built from (deploy/pg-operand/matrix.json).
	"19": "ghcr.io/cloudnative-pg/postgresql:19.0-system-bookworm@sha256:1fce13cd63c3a8fe182ba8c61afec0ece18e9d946a00e7fa4011370be0f0349a",
}

// cnpgExportImage resolves the digest-pinned CNPG client image for a major.
// Empty/unknown falls back to the pinned logicalExportClientVersion image —
// never a mutable tag composed from the version string.
//
// The client is the source's own major: pg_dump refuses a server newer than
// itself, so one fixed client could not serve every major once a newer one is
// offered (an 18 pg_dump cannot dump a 19 server), and each major's archive
// stays what its own pg_dump writes.
//
// A major served by a bex operand (bexOperandImages) exports from its
// bexExportImages entry, a bex operand of the same PostgreSQL version, or from
// the serving image when it has none. A major on the upstream image exports
// from that one.
func cnpgExportImage(version string) string {
	if _, ok := cnpgExportImages[version]; !ok {
		version = logicalExportClientVersion
	}
	image, operand := cnpgOperandImage(version)
	if export := bexExportImages[version]; operand && export != "" {
		return export
	}
	if image != "" {
		return image
	}
	// Unreachable while logicalExportClientVersion stays in the map; kept so a
	// mis-edit fails closed rather than composing a tag.
	return cnpgExportImages[logicalExportClientVersion]
}

// Operand exports keep pg_ivm's metadata coherent with the directory dump.
// The upstream image lacks this helper and retains its existing command.
func postgresExportCommand(version string) string {
	if _, ok := cnpgExportImages[version]; !ok {
		version = logicalExportClientVersion
	}
	if _, operand := cnpgOperandImage(version); operand {
		return "exec /usr/local/bin/bex-postgres-export"
	}
	return `mkdir -p "/work/${EXPORT_DIRECTORY}/${PGDATABASE}"
pg_dump --format=directory --jobs=2 --no-owner --no-privileges --file="/work/${EXPORT_DIRECTORY}/${PGDATABASE}"
tar -C /work -czf "/work/${EXPORT_FILENAME}" "${EXPORT_DIRECTORY}"`
}

// reconcileExports projects append-only Database.spec.exports requests into
// Jobs and reports an honest lifecycle in Database.status.exports. It returns
// the next required poll: short while Jobs run, or the exact next retention
// deadline for an available artifact.
func (r *DatabaseReconciler) reconcileExports(ctx context.Context, db *appv1alpha1.Database, storeConfigured bool) (time.Duration, error) {
	if len(db.Spec.Exports) == 0 {
		db.Status.Exports = nil
		return 0, nil
	}

	statusByID := make(map[string]appv1alpha1.DatabaseExportStatus, len(db.Status.Exports))
	for _, status := range db.Status.Exports {
		statusByID[status.ID] = status
	}

	var store *BackupStore
	live := slices.ContainsFunc(db.Spec.Exports, func(request appv1alpha1.DatabaseExportRequest) bool {
		phase := statusByID[request.ID].Phase
		return phase != appv1alpha1.DatabaseExportFailed && phase != appv1alpha1.DatabaseExportExpired
	})
	if live {
		var err error
		if store, err = r.exportStore(ctx, db); err != nil {
			return 0, err
		}
	}
	now := r.exportNow()
	statuses := make([]appv1alpha1.DatabaseExportStatus, 0, len(db.Spec.Exports))
	var nextRequeue time.Duration
	switch {
	case live && store == nil:
		nextRequeue = backupKeyRequeue
	case live && storeConfigured:
		db.Status.BackupS3SecretName = store.S3Secret
	}
	for _, request := range db.Spec.Exports {
		status, exists := statusByID[request.ID]
		if !exists {
			status = r.initialExportStatus(request, db, now)
		}

		switch status.Phase {
		case appv1alpha1.DatabaseExportCreated, appv1alpha1.DatabaseExportRunning:
			if !storeConfigured {
				status.Phase = appv1alpha1.DatabaseExportFailed
				status.CompletedAt = now.Format(time.RFC3339)
				status.FailureReason = "logical exports require a configured backup store"
				break
			}
			if err := r.reconcileExportJob(ctx, db, request, &status, now, store); err != nil {
				return 0, err
			}

		case appv1alpha1.DatabaseExportAvailable:
			expiresAt, err := time.Parse(time.RFC3339, status.ExpiresAt)
			if err != nil {
				expiresAt = exportCreatedAt(request, now).Add(r.exportRetention())
				status.ExpiresAt = expiresAt.Format(time.RFC3339)
			}
			if !now.Before(expiresAt) {
				status.Phase = appv1alpha1.DatabaseExportExpiring
			}

		case appv1alpha1.DatabaseExportExpiring:
			if err := r.reconcileExportCleanupJob(ctx, db, &status, store); err != nil {
				return 0, err
			}
		}

		switch status.Phase {
		case appv1alpha1.DatabaseExportCreated, appv1alpha1.DatabaseExportRunning, appv1alpha1.DatabaseExportExpiring:
			nextRequeue = soonerRequeue(nextRequeue, logicalExportPollInterval)
		case appv1alpha1.DatabaseExportAvailable:
			if expiresAt, parseErr := time.Parse(time.RFC3339, status.ExpiresAt); parseErr == nil {
				nextRequeue = soonerRequeue(nextRequeue, expiresAt.Sub(now))
			}
		}

		statuses = append(statuses, status)
	}
	db.Status.Exports = statuses
	return nextRequeue, nil
}

// exportStore is the backup store with the credential a Database's logical
// exports are written, read and deleted with, and nil while that credential
// holds no key yet. Where each workspace has its own keys, exports have one
// apart from Barman's (TenantExportSecretName).
func (r *DatabaseReconciler) exportStore(ctx context.Context, db *appv1alpha1.Database) (*BackupStore, error) {
	store, src := r.Backup, r.BackupSourceNamespace
	if r.WorkspaceBackupKeys == nil || src == "" || src == db.Namespace {
		return &store, nil
	}
	store.S3Secret = TenantExportSecretName
	key, err := projectBackupCredentialScope(ctx, r.secretClient(), src, db.Namespace, store.S3Secret, r.WorkspaceBackupKeys)
	if err != nil || key == backupKeyPending {
		return nil, err
	}
	return &store, nil
}

// databaseHasExports reports whether the store may hold an export of this
// Database's.
func databaseHasExports(db *appv1alpha1.Database) bool {
	return len(db.Spec.Exports) > 0 || len(db.Status.Exports) > 0
}

// databaseExportsPrefix is where this Database's exports live below the backup
// destination (logicalExportObjectKey), or "" when it cannot be told: a bare
// logicalExportsPrefix would name every database's.
func databaseExportsPrefix(db *appv1alpha1.Database) string {
	base := databaseArchiveBase(db.Namespace, db.Name)
	if base == "" {
		return ""
	}
	return logicalExportsPrefix + "/" + base
}

// reconcileExportJob observes the request's Job, and creates it once the
// exports' credential holds a key: store is nil until then.
func (r *DatabaseReconciler) reconcileExportJob(
	ctx context.Context,
	db *appv1alpha1.Database,
	request appv1alpha1.DatabaseExportRequest,
	status *appv1alpha1.DatabaseExportStatus,
	now time.Time,
	store *BackupStore,
) error {
	job := &batchv1.Job{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: exportJobName(request.ID)}, job); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		if store == nil {
			return nil
		}
		// An unversioned existing database must report its running major
		// before a new export chooses a runtime/helper. Keep observing any
		// existing Job above; an unknown major only defers new work.
		if effectivePostgresVersion(db.Spec.Version, db.Status.CurrentVersion, false) == "" {
			return nil
		}
		// Bound concurrent pg_dump Jobs per Database so a tenant can't fan out
		// unbounded long-running exports (codex-security #13). Defer this one
		// until a slot frees; its status stays Created and the requeue retries.
		active, err := r.countActiveExportJobs(ctx, db)
		if err != nil {
			return err
		}
		if active >= maxConcurrentExportsPerDB {
			return nil
		}
		job = exportJob(db, request, *store)
		// Status can already exist for an export queued before the prefix
		// migration. The upload must use the same key as its download.
		for i, variable := range job.Spec.Template.Spec.Containers[0].Env {
			if variable.Name == "OBJECT_KEY" {
				job.Spec.Template.Spec.Containers[0].Env[i].Value = status.ObjectKey
			}
		}
		if err := controllerutil.SetControllerReference(db, job, r.Scheme); err != nil {
			return err
		}
		if err := r.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create postgres export job %s: %w", request.ID, err)
		}
		return nil
	}

	// A job may have been created under the legacy prefix before its status
	// update succeeded. Adopt the actual upload key when observing that job.
	for _, container := range job.Spec.Template.Spec.Containers {
		if container.Name != "upload" {
			continue
		}
		for _, variable := range container.Env {
			if variable.Name == "OBJECT_KEY" && variable.Value != "" {
				status.ObjectKey = variable.Value
			}
		}
	}

	if status.StartedAt == "" && job.Status.StartTime != nil {
		status.StartedAt = job.Status.StartTime.UTC().Format(time.RFC3339)
	}
	if reason, code, failed := exportJobFailure(job); failed {
		status.Phase = appv1alpha1.DatabaseExportFailed
		status.CompletedAt = jobFinishedAt(job, now).Format(time.RFC3339)
		status.FailureReason = reason
		status.FailureCode = code
		return nil
	}
	if exportJobComplete(job) {
		status.Phase = appv1alpha1.DatabaseExportAvailable
		status.CompletedAt = jobFinishedAt(job, now).Format(time.RFC3339)
		status.FailureReason = ""
		status.FailureCode = ""
		// Keep the completed Job until its TTL elapses. If persisting Database
		// status fails, the next reconcile can still observe completion instead of
		// dispatching a duplicate dump.
		return nil
	}
	if job.Status.Active > 0 || job.Status.StartTime != nil {
		status.Phase = appv1alpha1.DatabaseExportRunning
		if status.StartedAt == "" {
			status.StartedAt = now.UTC().Format(time.RFC3339)
		}
	}
	return nil
}

func (r *DatabaseReconciler) reconcileExportCleanupJob(
	ctx context.Context,
	db *appv1alpha1.Database,
	status *appv1alpha1.DatabaseExportStatus,
	store *BackupStore,
) error {
	job := &batchv1.Job{}
	if err := r.Get(ctx, client.ObjectKey{Namespace: db.Namespace, Name: exportCleanupJobName(status.ID)}, job); err != nil {
		if !apierrors.IsNotFound(err) {
			return err
		}
		if store == nil {
			return nil
		}
		job = exportCleanupJob(db, *status, *store)
		if err := controllerutil.SetControllerReference(db, job, r.Scheme); err != nil {
			return err
		}
		if err := r.Create(ctx, job); err != nil && !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create postgres export cleanup job %s: %w", status.ID, err)
		}
		return nil
	}

	if exportJobComplete(job) {
		status.Phase = appv1alpha1.DatabaseExportExpired
		status.FailureReason = ""
		return nil
	}
	if reason, _, failed := exportJobFailure(job); failed {
		// Expiry is retried rather than lying that the artifact is gone. Delete the
		// failed Job so the next reconcile can dispatch a clean retry.
		status.FailureReason = "artifact expiry failed: " + reason
		_ = r.Delete(ctx, job)
		return nil
	}
	return nil
}

func (r *DatabaseReconciler) initialExportStatus(request appv1alpha1.DatabaseExportRequest, db *appv1alpha1.Database, now time.Time) appv1alpha1.DatabaseExportStatus {
	created := exportCreatedAt(request, now)
	filename := exportFilename(created)
	return appv1alpha1.DatabaseExportStatus{
		ID:        request.ID,
		Phase:     appv1alpha1.DatabaseExportCreated,
		CreatedAt: created.Format(time.RFC3339),
		ExpiresAt: created.Add(r.exportRetention()).Format(time.RFC3339),
		ObjectKey: logicalExportObjectKey(r.Backup.DestinationPath, db, request.ID, filename),
		Filename:  filename,
	}
}

func exportCreatedAt(request appv1alpha1.DatabaseExportRequest, fallback time.Time) time.Time {
	if parsed, err := time.Parse(time.RFC3339, request.RequestedAt); err == nil {
		return parsed.UTC()
	}
	return fallback.UTC()
}

func (r *DatabaseReconciler) exportNow() time.Time {
	if r.Now != nil {
		return r.Now().UTC()
	}
	return time.Now().UTC()
}

func (r *DatabaseReconciler) exportRetention() time.Duration {
	if r.ExportRetention > 0 {
		return r.ExportRetention
	}
	return logicalExportRetention
}

func exportFilename(created time.Time) string {
	return created.UTC().Format("2006-01-02T15_04Z") + ".dir.tar.gz"
}

func logicalExportObjectKey(destination string, db *appv1alpha1.Database, exportID, filename string) string {
	return strings.TrimRight(destination, "/") + "/" + databaseExportsPrefix(db) + "/" + exportID + "/" + filename
}

func exportJobName(exportID string) string { return "postgres-export-" + exportID }

func exportCleanupJobName(exportID string) string { return "postgres-export-expire-" + exportID }

// exportJob uses the CNPG Postgres image for a version-compatible pg_dump, then
// the platform's pinned AWS CLI image to upload the archive. The dump only
// traverses an emptyDir shared by the two containers; it never enters bex-api.
func exportJob(db *appv1alpha1.Database, request appv1alpha1.DatabaseExportRequest, store BackupStore) *batchv1.Job {
	created := exportCreatedAt(request, time.Now())
	filename := exportFilename(created)
	directory := created.UTC().Format("2006-01-02T15:04Z")
	objectKey := logicalExportObjectKey(store.DestinationPath, db, request.ID, filename)
	version := effectivePostgresVersion(db.Spec.Version, db.Status.CurrentVersion, false)
	labels := exportLabels(db, request.ID)
	backoff := int32(0)
	deadline := int64((2 * time.Hour).Seconds())
	ttl := int32((8 * 24 * time.Hour).Seconds())
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: exportJobName(request.ID), Namespace: db.Namespace, Labels: labels},
		Spec: batchv1.JobSpec{
			BackoffLimit:            &backoff,
			ActiveDeadlineSeconds:   &deadline,
			TTLSecondsAfterFinished: &ttl,
			Template: corev1.PodTemplateSpec{
				ObjectMeta: metav1.ObjectMeta{Labels: labels},
				Spec: corev1.PodSpec{
					// No legacy Docker-link env vars (w4/m123) — a platform maintenance pod.
					EnableServiceLinks:           new(false),
					RestartPolicy:                corev1.RestartPolicyNever,
					AutomountServiceAccountToken: new(false),
					// Not charged to the services' compute quota (datastore_priority.go).
					PriorityClassName: appv1alpha1.DatastorePriorityClassName,
					Volumes: []corev1.Volume{{Name: exportWorkVolume, VolumeSource: corev1.VolumeSource{EmptyDir: &corev1.EmptyDirVolumeSource{
						SizeLimit: resource.NewQuantity(exportWorkVolumeSize, resource.BinarySI),
					}}}},
					InitContainers: []corev1.Container{{
						Name:            "pg-dump",
						Image:           cnpgExportImage(version),
						ImagePullPolicy: corev1.PullIfNotPresent,
						Command:         []string{shellBinary, "-ec"},
						Args:            []string{postgresExportCommand(version)},
						Env: append(databaseSecretEnv(db.Status.SecretName),
							corev1.EnvVar{Name: "EXPORT_DIRECTORY", Value: directory},
							corev1.EnvVar{Name: "EXPORT_FILENAME", Value: filename},
						),
						VolumeMounts:    []corev1.VolumeMount{{Name: exportWorkVolume, MountPath: "/work"}},
						Resources:       guaranteedResources("250m", "512Mi"),
						SecurityContext: execution.RestrictedContainerSecurityContext(),
					}},
					Containers: []corev1.Container{{
						Name:            "upload",
						Image:           publish.DefaultAWSCLIImage,
						ImagePullPolicy: corev1.PullIfNotPresent,
						Command:         []string{shellBinary, "-ec"},
						Args:            []string{`exec aws s3 cp "/work/${EXPORT_FILENAME}" "${OBJECT_KEY}" --endpoint-url "${ENDPOINT_URL}" --region "${AWS_REGION:-${AWS_DEFAULT_REGION:-us-east-1}}"`},
						Env: []corev1.EnvVar{
							{Name: "EXPORT_FILENAME", Value: filename},
							{Name: "OBJECT_KEY", Value: objectKey},
							{Name: "ENDPOINT_URL", Value: store.EndpointURL},
							{Name: awsIMDSDisabledEnv, Value: awsIMDSDisabled},
						},
						EnvFrom:         []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: store.S3Secret}}}},
						VolumeMounts:    []corev1.VolumeMount{{Name: exportWorkVolume, MountPath: "/work"}},
						Resources:       guaranteedResources("100m", "128Mi"),
						SecurityContext: execution.RestrictedContainerSecurityContext(),
					}},
				},
			},
		},
	}
}

// databaseSecretEnv is the libpq environment for a database's own Secret. It
// connects with TLS only, which CloudNativePG always serves, and like bex-api's
// own dials does not verify the certificate (ADR009 § SQL connections require TLS).
func databaseSecretEnv(secretName string) []corev1.EnvVar {
	fromSecret := func(key string) *corev1.EnvVarSource {
		return &corev1.EnvVarSource{SecretKeyRef: &corev1.SecretKeySelector{
			LocalObjectReference: corev1.LocalObjectReference{Name: secretName},
			Key:                  key,
		}}
	}
	return []corev1.EnvVar{
		{Name: "PGHOST", ValueFrom: fromSecret("host")},
		{Name: "PGPORT", ValueFrom: fromSecret("port")},
		{Name: "PGUSER", ValueFrom: fromSecret("username")},
		{Name: "PGPASSWORD", ValueFrom: fromSecret("password")},
		{Name: "PGDATABASE", ValueFrom: fromSecret("dbname")},
		{Name: "PGSSLMODE", Value: "require"},
	}
}

func exportCleanupJob(db *appv1alpha1.Database, status appv1alpha1.DatabaseExportStatus, store BackupStore) *batchv1.Job {
	labels := exportLabels(db, status.ID)
	backoff := int32(0)
	deadline := int64((10 * time.Minute).Seconds())
	ttl := int32(time.Hour.Seconds())
	return &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{Name: exportCleanupJobName(status.ID), Namespace: db.Namespace, Labels: labels},
		Spec: batchv1.JobSpec{
			BackoffLimit:            &backoff,
			ActiveDeadlineSeconds:   &deadline,
			TTLSecondsAfterFinished: &ttl,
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
						Name:            "expire",
						Image:           publish.DefaultAWSCLIImage,
						ImagePullPolicy: corev1.PullIfNotPresent,
						Command:         []string{shellBinary, "-ec"},
						Args:            []string{`exec aws s3 rm "${OBJECT_KEY}" --endpoint-url "${ENDPOINT_URL}" --region "${AWS_REGION:-${AWS_DEFAULT_REGION:-us-east-1}}"`},
						Env: []corev1.EnvVar{
							{Name: "OBJECT_KEY", Value: status.ObjectKey},
							{Name: "ENDPOINT_URL", Value: store.EndpointURL},
							{Name: awsIMDSDisabledEnv, Value: awsIMDSDisabled},
						},
						EnvFrom:         []corev1.EnvFromSource{{SecretRef: &corev1.SecretEnvSource{LocalObjectReference: corev1.LocalObjectReference{Name: store.S3Secret}}}},
						Resources:       guaranteedResources("100m", "128Mi"),
						SecurityContext: execution.RestrictedContainerSecurityContext(),
					}},
				},
			},
		},
	}
}

func exportLabels(db *appv1alpha1.Database, exportID string) map[string]string {
	labels := map[string]string{logicalExportLabel: exportID, logicalExportDBLabel: db.Name}
	if workspace := db.Labels[labelWorkspace]; workspace != "" {
		labels[labelWorkspace] = workspace
	}
	// It carries the database's region, as every pod of the database does
	// (w4/m712; metadata only since w10/m1020).
	return withRegion(labels, db)
}

// countActiveExportJobs reports how many non-terminal pg_dump export Jobs exist
// for db — the long-running dumps, not the short expire-cleanup Jobs (excluded by
// name). Used to cap per-Database concurrency (codex-security #13).
func (r *DatabaseReconciler) countActiveExportJobs(ctx context.Context, db *appv1alpha1.Database) (int, error) {
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(db.Namespace), client.MatchingLabels{logicalExportDBLabel: db.Name}); err != nil {
		return 0, err
	}
	active := 0
	for i := range jobs.Items {
		j := &jobs.Items[i]
		if strings.HasPrefix(j.Name, "postgres-export-expire-") {
			continue
		}
		if exportJobComplete(j) {
			continue
		}
		if _, _, failed := exportJobFailure(j); failed {
			continue
		}
		active++
	}
	return active, nil
}

func exportJobComplete(job *batchv1.Job) bool {
	if job.Status.Succeeded > 0 {
		return true
	}
	for _, condition := range job.Status.Conditions {
		if condition.Type == batchv1.JobComplete && condition.Status == corev1.ConditionTrue {
			return true
		}
	}
	return false
}

func exportJobFailure(job *batchv1.Job) (string, appv1alpha1.DatabaseExportFailureCode, bool) {
	for _, condition := range job.Status.Conditions {
		if condition.Type != batchv1.JobFailed || condition.Status != corev1.ConditionTrue {
			continue
		}
		reason := condition.Message
		if reason == "" {
			reason = condition.Reason
		}
		if reason == "" {
			reason = "export Job failed"
		}
		var code appv1alpha1.DatabaseExportFailureCode
		switch condition.Reason {
		case "DeadlineExceeded":
			code = appv1alpha1.DatabaseExportFailureTimedOut
		case "BackoffLimitExceeded":
			// Only report retries_exhausted when the Job actually allowed retries.
			if job.Spec.BackoffLimit != nil && *job.Spec.BackoffLimit > 0 {
				code = appv1alpha1.DatabaseExportFailureRetriesExhausted
			}
		}
		return reason, code, true
	}
	return "", "", false
}

func jobFinishedAt(job *batchv1.Job, fallback time.Time) time.Time {
	if job.Status.CompletionTime != nil {
		return job.Status.CompletionTime.UTC()
	}
	for _, condition := range job.Status.Conditions {
		if !condition.LastTransitionTime.IsZero() &&
			(condition.Type == batchv1.JobComplete || condition.Type == batchv1.JobFailed) {
			return condition.LastTransitionTime.UTC()
		}
	}
	return fallback.UTC()
}
