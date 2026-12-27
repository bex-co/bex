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
package v1alpha1

import "time"

// The nightly disk snapshot contract the operator schedules and bex-api judges
// (w6/m152). Both sides read these, so "is a snapshot overdue?" cannot drift
// from when the operator actually runs one.
const (
	// DiskBackupHourUTC opens the nightly window; each disk's minute within the
	// hour is spread by a hash of its App name.
	DiskBackupHourUTC = 2
	// DiskBackupStartingDeadline is how late a missed start may still run.
	DiskBackupStartingDeadline = time.Hour
	// DiskBackupActiveDeadline bounds one snapshot run.
	DiskBackupActiveDeadline = 6 * time.Hour
)

// DiskReady reasons for a disk whose nightly snapshots cannot be scheduled.
const (
	DiskReasonSnapshotImageUnresolved       = "SnapshotImageUnresolved"
	DiskReasonSnapshotCredentialUnavailable = "SnapshotCredentialUnavailable"
)

// DiskReady reasons for the disk snapshot restore lifecycle (w35/m826).
// Both operator and bex-api read and write these so restore state projection
// and concurrent-restore guarding stay in lockstep. DiskReasonRestoreRunning
// and DiskReasonRestoreFailed are also the Ready reasons of a service that is
// stopped for its restore, or that a failed one left stopped.
const (
	DiskReasonRestorePending           = "DiskRestorePending"
	DiskReasonRestoreRunning           = "DiskRestoreRunning"
	DiskReasonRestoreFailed            = "DiskRestoreFailed"
	DiskReasonRestored                 = "DiskRestored"
	DiskReasonSnapshotStoreUnavailable = "SnapshotStoreUnavailable"
)

// DiskReasonRestoreRefused is what bex-api answers for a restore that failed
// before it stopped the service or touched the disk (DiskRestoreRefused). It is
// no DiskReady reason: the disk is as it was.
const DiskReasonRestoreRefused = "DiskRestoreRefused"

// DiskRestoreRequestedAtAnnotation stamps each owner restore request (bex-api's
// RestoreDiskSnapshot). With spec.disk.restoreSnapshot it identifies one
// request, so the same snapshot can be restored again and a failed restore can
// be retried by asking again. A CR without it keeps the snapshot alone as the
// request (w6/089).
const DiskRestoreRequestedAtAnnotation = "app.bex.co/disk-restore-requested-at"

// DiskRestoredAnnotation records the DiskRestoreRequestKey the last completed
// restore served.
const DiskRestoredAnnotation = "app.bex.co/disk-restored"

// DiskRestoreFailedAnnotation records the DiskRestoreRequestKey that last
// failed, so a retry with a fresh DiskRestoreRequestedAtAnnotation is
// immediately recognized as pending before the operator clears the old Job.
const DiskRestoreFailedAnnotation = "app.bex.co/disk-restore-failed"

// DiskRestoreStartedAnnotation is on an App whose volume may hold part of a
// snapshot: from before a restore Job exists until a restore succeeds. While it
// is, the service stays stopped whatever becomes of a later restore.
const DiskRestoreStartedAnnotation = "app.bex.co/disk-restore-started"

// DiskRestoreCompletedAtAnnotation records the UTC RFC3339 timestamp when the
// last restore finished (succeeded or failed), surviving later reconciles that
// reset the DiskReady condition back to DiskReady.
const DiskRestoreCompletedAtAnnotation = "app.bex.co/disk-restore-completed-at"

// DiskRestoreRequestKey identifies one owner restore request: the snapshot
// object plus when it was asked for, or the snapshot alone on a CR from before
// requests were stamped. Both operator and bex-api compute this key so
// pending/completed/failed checks stay aligned.
func DiskRestoreRequestKey(snapshot, requestedAt string) string {
	if snapshot == "" {
		return ""
	}
	if requestedAt != "" {
		return snapshot + "@" + requestedAt
	}
	return snapshot
}

// DiskRestoreRequest is the DiskRestoreRequestKey of the restore the owner last
// asked for on a's disk, "" when there is none. The restore is done when
// DiskRestoredAnnotation names it, and failed when DiskRestoreFailedAnnotation
// does.
func (a *App) DiskRestoreRequest() string {
	if a.Spec.Disk == nil {
		return ""
	}
	return DiskRestoreRequestKey(a.Spec.Disk.RestoreSnapshot, a.Annotations[DiskRestoreRequestedAtAnnotation])
}

// DiskRestoreRefused reports that the restore the owner last asked for ended
// before its Job started, because its snapshot could not be opened: the service
// and the disk are as they were.
func (a *App) DiskRestoreRefused() bool {
	request := a.DiskRestoreRequest()
	return request != "" && a.Annotations[DiskRestoreFailedAnnotation] == request && a.Annotations[DiskRestoreStartedAnnotation] == ""
}

// A failed nightly backup leaves <disk prefix>DiskSnapshotFailureRecordPrefix
// <stage> beside the snapshots, so bex-api can tell the owner why last night's
// snapshot is missing after the Job's pods are gone (w6/m154). The record's
// LastModified is the failure time; it holds no tenant data.
const DiskSnapshotFailureRecordPrefix = "last-failure-"

// Stages a nightly backup can stop at.
const (
	DiskSnapshotFailureRead   = "read"   // the volume could not be walked or read
	DiskSnapshotFailureUpload = "upload" // the object store did not take the snapshot
	DiskSnapshotFailureConfig = "config" // the Job itself is misconfigured
)
