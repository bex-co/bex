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
	"errors"
	"fmt"
	"time"

	"github.com/aws/aws-sdk-go-v2/credentials"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"

	"github.com/bex-co/bex/lego/operator/internal/disksnapshot"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A restore Job decrypts one snapshot. The operator opens that snapshot's age
// header with the private key, which stays in its own namespace, and gives the
// Job the file key inside: a key to that snapshot alone (ADR082 D5).
const (
	// diskRestoreKeyPrefix names the Secret that holds one restore Job's file
	// key. The Job owns it.
	diskRestoreKeyPrefix = "dskrstkey-"
	diskFileKeyKey       = "file-key"
	// diskAgePrivateKeyKey is the data key of the private key in the Secret
	// DiskSnapshotStore.AgeSecret names.
	diskAgePrivateKeyKey = "private"
	// annotDiskAgeRotatedAt and annotDiskSnapshotBinding are on that Secret.
	// scripts/disk-snapshot-secret.sh writes the first when a new private key
	// takes over, and leaves the second in its place once the older key is gone.
	annotDiskAgeRotatedAt    = "app.bex.co/disk-snapshot-age-rotated-at"
	annotDiskSnapshotBinding = "app.bex.co/disk-snapshot-binding"
	// diskAgeRotationSettles is how long after a rotation a snapshot can still
	// be the older key's: a Job that had already started uses that one. The
	// script counts on the same (ROTATION_SETTLES).
	diskAgeRotationSettles = 24 * time.Hour
	// diskSnapshotOpenTimeout bounds reading a snapshot's header, on a pass of
	// the App's reconcile.
	diskSnapshotOpenTimeout = 15 * time.Second
	// diskSnapshotOpenPatience is how long after it was asked for a restore is
	// tried again when its snapshot could not be read. An object store that is
	// away and a key it does not know yet both pass.
	diskSnapshotOpenPatience = 10 * time.Minute
)

// errSnapshotUnread is a snapshot that could not be read this time, as opposed
// to one that cannot be restored.
var errSnapshotUnread = errors.New("the snapshot could not be read")

func diskRestoreKeyName(appName string) string {
	return appv1alpha1.DiskChildName(diskRestoreKeyPrefix, appName)
}

// openDiskSnapshot returns the file key of the snapshot at object, which has
// to be one of app's own disk: it lies under the disk's prefix, and nothing is
// read for any other, and its header says it was written there. The private key
// is read last, once there is a header for it to open.
func (r *AppReconciler) openDiskSnapshot(ctx context.Context, app *appv1alpha1.App, object string) ([]byte, error) {
	workspace := diskSnapshotWorkspace(app)
	if workspace != app.Namespace {
		return nil, fmt.Errorf("the App's workspace %q is not its namespace", workspace)
	}
	if err := disksnapshot.CheckKey(object, disksnapshot.DiskPrefix(workspace, app.Name)); err != nil {
		return nil, err
	}
	cl := r.uncachedSecretClient()
	s3, err := awsCredentialSecret(ctx, cl, app.Namespace, r.DiskSnapshots.S3Secret)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", errSnapshotUnread, err)
	}
	store := disksnapshot.Store{
		Endpoint: r.DiskSnapshots.Endpoint, Bucket: r.DiskSnapshots.Bucket,
		Prefix: r.DiskSnapshots.Prefix, Region: r.DiskSnapshots.Region,
		Credentials: credentials.NewStaticCredentialsProvider(string(s3.Data[backupAccessKey]), string(s3.Data[backupSecretKey]), ""),
	}
	readCtx, cancel := context.WithTimeout(ctx, diskSnapshotOpenTimeout)
	defer cancel()
	header, written, err := store.Header(readCtx, object)
	switch {
	case errors.Is(err, disksnapshot.ErrNoSnapshot):
		return nil, err
	case err != nil:
		return nil, fmt.Errorf("%w: %w", errSnapshotUnread, err)
	}
	var private corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: r.DiskSnapshots.AgeNamespace, Name: r.DiskSnapshots.AgeSecret}, &private); err != nil {
		return nil, fmt.Errorf("%w: its private key: %w", errSnapshotUnread, err)
	}
	opened, err := disksnapshot.OpenHeader(header, string(private.Data[diskAgePrivateKeyKey]), object)
	if err != nil {
		return nil, err
	}
	if !opened.Bound {
		if err := checkUnboundSnapshot(private.Annotations, opened.NewestKey, written); err != nil {
			return nil, err
		}
		logf.FromContext(ctx).Info("the disk snapshot to restore is from before snapshots named their disk", "app", app.Name, "snapshot", object)
	}
	return opened.FileKey, nil
}

// checkUnboundSnapshot says whether a snapshot whose header names no object, as
// none did at first, may still be restored. The first key rotation since then
// ends such snapshots, and the age Secret's annotations say how far it is: all
// restore before it, none after it. While it is open those do that are from
// before it: the older key opens them (newestKey is false), and the store last
// wrote them (written) before the last Job with that key had ended.
func checkUnboundSnapshot(annotations map[string]string, newestKey bool, written time.Time) error {
	if _, required := annotations[annotDiskSnapshotBinding]; required {
		return errors.New("the snapshot does not name its disk, and since the last key rotation every snapshot has to")
	}
	at := annotations[annotDiskAgeRotatedAt]
	if at == "" {
		return nil
	}
	rotatedAt, err := time.Parse(time.RFC3339, at)
	if err != nil {
		return fmt.Errorf("the snapshot does not name its disk, and when the age key was rotated is unreadable: %w", err)
	}
	if newestKey || written.IsZero() || !written.Before(rotatedAt.Add(diskAgeRotationSettles)) {
		return fmt.Errorf("the snapshot does not name its disk, and it is not from before the key rotation of %s", at)
	}
	return nil
}

// retryDiskRestoreOpen reports that err may pass and the restore was asked for
// recently enough to try again.
func retryDiskRestoreOpen(app *appv1alpha1.App, err error) bool {
	askedAt, parseErr := time.Parse(time.RFC3339, app.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation])
	return errors.Is(err, errSnapshotUnread) && parseErr == nil && time.Since(askedAt) < diskSnapshotOpenPatience
}

// failDiskRestore marks request as failed, which is what lets the owner ask
// again, and reports whether the service stays stopped: it does while the
// volume may hold part of a snapshot. Otherwise it and the disk are as they
// were, and so is DiskReady (App.DiskRestoreRefused).
func (r *AppReconciler) failDiskRestore(ctx context.Context, app *appv1alpha1.App, request string) (bool, error) {
	if app.Annotations[annotDiskRestoreFailed] != request {
		if err := r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
			metav1.SetMetaDataAnnotation(meta, annotDiskRestoreFailed, request)
			metav1.SetMetaDataAnnotation(meta, annotDiskRestoreCompletedAt, time.Now().UTC().Format(time.RFC3339))
		}); err != nil {
			return true, err
		}
	}
	if !diskRestoreUnfinished(app) {
		return false, nil
	}
	setDiskCondition(app, false, appv1alpha1.DiskReasonRestoreFailed, fmt.Sprintf(
		"restoring the disk from %s failed; the service is stopped and the request is still pending", app.Spec.Disk.RestoreSnapshot))
	return true, nil
}

// diskRestoreUnfinished reports a volume that may hold part of a snapshot. The
// App of a Job that an earlier operator started, or that failed under one, is
// marked by reconcileDiskRestore before anything asks this.
func diskRestoreUnfinished(app *appv1alpha1.App) bool {
	return app.Annotations[annotDiskRestoreStarted] != ""
}

// markDiskRestoreStarted sets annotDiskRestoreStarted.
func (r *AppReconciler) markDiskRestoreStarted(ctx context.Context, app *appv1alpha1.App) error {
	if diskRestoreUnfinished(app) {
		return nil
	}
	return r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) {
		metav1.SetMetaDataAnnotation(meta, annotDiskRestoreStarted, "true")
	})
}

// clearDiskRestoreStarted removes it, for a volume that is whole.
func (r *AppReconciler) clearDiskRestoreStarted(ctx context.Context, app *appv1alpha1.App) error {
	if !diskRestoreUnfinished(app) {
		return nil
	}
	return r.patchAppMeta(ctx, app, func(meta *metav1.ObjectMeta) { delete(meta.Annotations, annotDiskRestoreStarted) })
}

// writeDiskRestoreKey gives job the file key it reads, in a Secret that goes
// when the Job does.
func (r *AppReconciler) writeDiskRestoreKey(ctx context.Context, app *appv1alpha1.App, job *batchv1.Job, fileKey []byte) error {
	secret := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: diskRestoreKeyName(app.Name), Namespace: app.Namespace,
			Labels: map[string]string{
				labelApp:                                app.Name,
				execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount,
			},
		},
		Data: map[string][]byte{diskFileKeyKey: []byte(disksnapshot.EncodeFileKey(fileKey))},
	}
	if err := controllerutil.SetControllerReference(job, secret, r.Scheme); err != nil {
		return err
	}
	if err := r.uncachedSecretClient().Create(ctx, secret); err != nil {
		return fmt.Errorf("write the disk restore key: %w", err)
	}
	return nil
}

// ensureDiskRestoreKey writes the file key of an unfinished restore Job again
// when the Job is without it: the operator can stop between creating the Job
// and its Secret, and the Job's pod waits for it. The snapshot the Job itself
// names is opened, since an earlier request's Job is left to finish.
func (r *AppReconciler) ensureDiskRestoreKey(ctx context.Context, app *appv1alpha1.App, job *batchv1.Job) error {
	if !jobReadsSecret(job, diskRestoreKeyName(app.Name)) {
		return nil // an earlier operator's Job, which reads the private key
	}
	cl := r.uncachedSecretClient()
	var secret corev1.Secret
	err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: diskRestoreKeyName(app.Name)}, &secret)
	if client.IgnoreNotFound(err) != nil {
		return fmt.Errorf("read the disk restore key: %w", err)
	}
	if err == nil {
		if metav1.IsControlledBy(&secret, job) && len(secret.Data[diskFileKeyKey]) != 0 {
			return nil
		}
		if err := r.deleteDiskRestoreKey(ctx, app); err != nil {
			return err
		}
	}
	fileKey, err := r.openDiskSnapshot(ctx, app, restoreJobEnv(job, disksnapshot.SnapshotKeyEnv))
	if err != nil {
		return err
	}
	return r.writeDiskRestoreKey(ctx, app, job, fileKey)
}

// deleteDiskRestoreKey removes the file key an earlier restore of this disk
// left. A new Job must not start with it: it opens another snapshot, so the
// one attempt a restore gets would fail.
func (r *AppReconciler) deleteDiskRestoreKey(ctx context.Context, app *appv1alpha1.App) error {
	return deleteProjectedBackupCredential(ctx, r.uncachedSecretClient(), app.Namespace, diskRestoreKeyName(app.Name))
}

// retireDiskPrivateKeyCopy deletes the copy of the private key that earlier
// operators put in the App's namespace, once no restore Job of theirs that
// reads it is left running. The source namespace keeps its own: an operator
// rolled back to such a version copies it from there.
func (r *AppReconciler) retireDiskPrivateKeyCopy(ctx context.Context, app *appv1alpha1.App) error {
	store := r.DiskSnapshots
	if app.Spec.Disk == nil || store.AgeSecret == "" || store.SourceNamespace == "" || app.Namespace == store.SourceNamespace || app.Namespace == store.AgeNamespace {
		return nil
	}
	cl := r.uncachedSecretClient()
	var held corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: store.AgeSecret}, &held); err != nil {
		return client.IgnoreNotFound(err)
	}
	var jobs batchv1.JobList
	if err := r.List(ctx, &jobs, client.InNamespace(app.Namespace)); err != nil {
		return err
	}
	for i := range jobs.Items {
		if !execution.JobFinished(&jobs.Items[i]) && jobReadsSecret(&jobs.Items[i], store.AgeSecret) {
			return nil
		}
	}
	return client.IgnoreNotFound(cl.Delete(ctx, &held, client.Preconditions{
		UID: &held.UID, ResourceVersion: &held.ResourceVersion,
	}))
}

// jobReadsSecret reports that job's pods read the Secret called name.
func jobReadsSecret(job *batchv1.Job, name string) bool {
	named := map[string]bool{}
	podSpecSecretNames(&job.Spec.Template.Spec, named)
	return named[name]
}
