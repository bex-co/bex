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
package apps

import (
	"context"
	"strings"
	"time"

	"github.com/graphql-go/graphql"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Disk snapshot health states (w6/m152). An empty snapshot list cannot tell
// "the first nightly window has not come yet" from "snapshots are not
// running", so the dashboard asks for this verdict alongside the list.
const (
	DiskSnapshotHealthOK          = "ok"
	DiskSnapshotHealthOverdue     = "overdue"
	DiskSnapshotHealthUnavailable = "unavailable"
	// DiskSnapshotHealthFailing: the last backup attempt failed after the
	// last good snapshot; Reason is the stage it stopped at (read, upload,
	// config), from the failure record the snapshot Job leaves (w6/m154).
	DiskSnapshotHealthFailing = "failing"
)

// Disk snapshot restore lifecycle states (w35/m826), projected from the App
// CR's spec.disk.restoreSnapshot, restore annotations, and DiskReady condition.
const (
	DiskRestoreStateIdle      = "idle"
	DiskRestoreStatePending   = "pending"
	DiskRestoreStateRunning   = "running"
	DiskRestoreStateFailed    = "failed"
	DiskRestoreStateSucceeded = "succeeded"
)

// DiskRestoreStatus describes the active or most recent disk snapshot restore
// on a disk. Both RestoreDiskSnapshot's concurrent-restore guard and the
// health/GraphQL/MCP projections read this single classification helper.
type DiskRestoreStatus struct {
	State       string     `json:"state"`
	Reason      string     `json:"reason,omitempty"`
	Message     string     `json:"message,omitempty"`
	RequestedAt *time.Time `json:"requestedAt,omitempty"`
	CompletedAt *time.Time `json:"completedAt,omitempty"`
}

func (r DiskRestoreStatus) inProgress() bool {
	return r.State == DiskRestoreStatePending || r.State == DiskRestoreStateRunning
}

// diskSnapshotDueAfterWindowStart is the latest a nightly snapshot can land
// after its window opens: the hour-long window, the CronJob's starting
// deadline, then a full run. Anything later did not happen.
const diskSnapshotDueAfterWindowStart = time.Hour + appv1alpha1.DiskBackupStartingDeadline + appv1alpha1.DiskBackupActiveDeadline

// DiskSnapshotHealth is whether a disk's nightly snapshots are happening, plus
// the lifecycle status of any active or recent snapshot restore.
type DiskSnapshotHealth struct {
	State string
	// Reason is the operator's DiskReady reason code when State is
	// unavailable; never its message, which names operator internals.
	Reason         string
	LastSnapshotAt *time.Time
	// DueBy is when the next snapshot should exist; zero when unavailable and
	// the store could not be listed.
	DueBy   time.Time
	Restore DiskRestoreStatus
}

// DiskSnapshotHealth reports whether a disk's nightly snapshots are being
// taken: unavailable when the operator could not schedule them, overdue when
// the first nightly snapshot due after the newer of the last snapshot and the
// disk's creation has not landed, else ok.
func (s *Service) DiskSnapshotHealth(ctx context.Context, diskID string) (DiskSnapshotHealth, error) {
	disk, a, err := s.authorizeDiskSnapshots(ctx, diskID)
	if err != nil {
		return DiskSnapshotHealth{}, err
	}
	health := DiskSnapshotHealth{
		State:   DiskSnapshotHealthOK,
		Restore: projectDiskRestoreStatus(a),
	}
	if reason, ok := diskSnapshotUnavailableReason(a); ok {
		health.State, health.Reason = DiskSnapshotHealthUnavailable, reason
	}
	objects, failures, err := s.diskSnapshotPrefixObjects(ctx, a)
	if err != nil {
		// The operator's verdict stands on its own; only overdue needs the list.
		if health.State == DiskSnapshotHealthUnavailable {
			return health, nil
		}
		return DiskSnapshotHealth{}, err
	}
	for _, obj := range objects {
		if at := snapshotCreatedAt(obj); health.LastSnapshotAt == nil || at.After(*health.LastSnapshotAt) {
			health.LastSnapshotAt = &at
		}
	}
	reference := disk.CreatedAt
	if health.LastSnapshotAt != nil && health.LastSnapshotAt.After(reference) {
		reference = *health.LastSnapshotAt
	}
	health.DueBy = diskSnapshotDueBy(reference)
	if health.State != DiskSnapshotHealthOK {
		return health, nil
	}
	if stage, ok := latestFailureAfter(failures, objects, diskSnapshotPrefix(a)); ok {
		health.State, health.Reason = DiskSnapshotHealthFailing, stage
	} else if s.Now().After(health.DueBy) {
		health.State = DiskSnapshotHealthOverdue
	}
	return health, nil
}

// latestFailureAfter returns the stage of the newest failure record stored
// after the newest snapshot (any record, when there is none); an older record
// that a later success failed to clear is history. Both sides compare the
// store's own LastModified, never the Job's clock in a snapshot's name.
func latestFailureAfter(failures, snapshots []DiskSnapshotObject, prefix string) (string, bool) {
	newest := func(objects []DiskSnapshotObject) *DiskSnapshotObject {
		var n *DiskSnapshotObject
		for i := range objects {
			if n == nil || objects[i].CreatedAt.After(n.CreatedAt) {
				n = &objects[i]
			}
		}
		return n
	}
	failure, snapshot := newest(failures), newest(snapshots)
	if failure == nil || (snapshot != nil && !failure.CreatedAt.After(snapshot.CreatedAt)) {
		return "", false
	}
	return strings.TrimPrefix(strings.TrimPrefix(failure.Key, prefix), appv1alpha1.DiskSnapshotFailureRecordPrefix), true
}

// diskSnapshotDueBy is when the snapshot of the first nightly window opening
// after ref must exist.
func diskSnapshotDueBy(ref time.Time) time.Time {
	ref = ref.UTC()
	start := time.Date(ref.Year(), ref.Month(), ref.Day(), appv1alpha1.DiskBackupHourUTC, 0, 0, 0, time.UTC)
	if !start.After(ref) {
		start = start.AddDate(0, 0, 1)
	}
	return start.Add(diskSnapshotDueAfterWindowStart)
}

// diskSnapshotUnavailableReason reads the operator's verdict that it could not
// schedule this disk's snapshots. Other DiskReady reasons, including a failed
// restore's, say nothing about the nightly schedule.
func diskSnapshotUnavailableReason(a *appv1alpha1.App) (string, bool) {
	cond := meta.FindStatusCondition(a.Status.Conditions, appv1alpha1.ConditionDiskReady)
	if cond == nil || cond.Status != metav1.ConditionFalse {
		return "", false
	}
	switch cond.Reason {
	case appv1alpha1.DiskReasonSnapshotImageUnresolved, appv1alpha1.DiskReasonSnapshotCredentialUnavailable:
		return cond.Reason, true
	}
	return "", false
}

// projectDiskRestoreStatus classifies the active or most recent disk snapshot
// restore from the App CR's spec, annotations, and DiskReady condition. It is
// the single source of truth shared between the DISK_RESTORE_IN_PROGRESS guard
// and GraphQL/MCP status views.
func projectDiskRestoreStatus(a *appv1alpha1.App) DiskRestoreStatus {
	if a == nil {
		return DiskRestoreStatus{State: DiskRestoreStateIdle}
	}
	cond := meta.FindStatusCondition(a.Status.Conditions, appv1alpha1.ConditionDiskReady)
	requestedSnapshot := ""
	if a.Spec.Disk != nil {
		requestedSnapshot = a.Spec.Disk.RestoreSnapshot
	}
	requestedAtRaw := a.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation]
	requestedAt := parseOptionalRFC3339(requestedAtRaw)
	completedAt := parseOptionalRFC3339(a.Annotations[appv1alpha1.DiskRestoreCompletedAtAnnotation])
	requestKey := a.DiskRestoreRequest()
	restoredKey := a.Annotations[appv1alpha1.DiskRestoredAnnotation]
	failedKey := a.Annotations[appv1alpha1.DiskRestoreFailedAnnotation]

	status := func(state, reason, rawMsg string, terminal bool) DiskRestoreStatus {
		out := DiskRestoreStatus{
			State:       state,
			Reason:      reason,
			Message:     diskRestoreMessage(reason, rawMsg),
			RequestedAt: requestedAt,
		}
		if terminal {
			out.CompletedAt = restoreCompletedAt(completedAt, requestedAt, cond, reason)
		}
		return out
	}

	if requestedSnapshot == "" {
		if cond != nil {
			switch {
			case cond.Status == metav1.ConditionFalse && cond.Reason == appv1alpha1.DiskReasonRestorePending:
				return status(DiskRestoreStatePending, cond.Reason, cond.Message, false)
			case cond.Status == metav1.ConditionFalse && cond.Reason == appv1alpha1.DiskReasonRestoreRunning:
				return status(DiskRestoreStateRunning, cond.Reason, cond.Message, false)
			case cond.Status == metav1.ConditionFalse && cond.Reason == appv1alpha1.DiskReasonRestoreFailed:
				return status(DiskRestoreStateFailed, cond.Reason, cond.Message, true)
			case cond.Status == metav1.ConditionTrue && cond.Reason == appv1alpha1.DiskReasonRestored:
				return status(DiskRestoreStateSucceeded, cond.Reason, cond.Message, true)
			}
		}
		return DiskRestoreStatus{State: DiskRestoreStateIdle}
	}

	if restoredKey != "" && restoredKey == requestKey {
		msg := ""
		if cond != nil && cond.Reason == appv1alpha1.DiskReasonRestored {
			msg = cond.Message
		}
		return status(DiskRestoreStateSucceeded, appv1alpha1.DiskReasonRestored, msg, true)
	}

	if failedKey != "" && failedKey == requestKey {
		reason := appv1alpha1.DiskReasonRestoreFailed
		msg := ""
		if cond != nil && cond.Status == metav1.ConditionFalse &&
			(cond.Reason == appv1alpha1.DiskReasonRestoreFailed || cond.Reason == appv1alpha1.DiskReasonSnapshotStoreUnavailable) {
			reason = cond.Reason
			msg = cond.Message
		} else if a.DiskRestoreRefused() {
			reason = appv1alpha1.DiskReasonRestoreRefused
		}
		return status(DiskRestoreStateFailed, reason, msg, true)
	}

	if cond != nil && cond.Status == metav1.ConditionFalse {
		switch cond.Reason {
		case appv1alpha1.DiskReasonRestoreFailed, appv1alpha1.DiskReasonSnapshotStoreUnavailable:
			// If failedKey names an earlier request, or requestedAt is strictly
			// newer than the failure transition time, a retry is now pending.
			staleFailure := failedKey != "" ||
				(requestedAt != nil && !cond.LastTransitionTime.IsZero() && requestedAt.After(cond.LastTransitionTime.Time))
			if !staleFailure {
				return status(DiskRestoreStateFailed, cond.Reason, cond.Message, true)
			}
		case appv1alpha1.DiskReasonRestoreRunning:
			return status(DiskRestoreStateRunning, cond.Reason, cond.Message, false)
		case appv1alpha1.DiskReasonRestorePending:
			return status(DiskRestoreStatePending, cond.Reason, cond.Message, false)
		}
	}

	return status(DiskRestoreStatePending, appv1alpha1.DiskReasonRestorePending, "", false)
}

func parseOptionalRFC3339(raw string) *time.Time {
	if raw == "" {
		return nil
	}
	if ts, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		t := ts.UTC()
		return &t
	}
	return nil
}

func restoreCompletedAt(annotated, requestedAt *time.Time, cond *metav1.Condition, matchReason string) *time.Time {
	if annotated != nil && (requestedAt == nil || !annotated.Before(*requestedAt)) {
		return annotated
	}
	if cond != nil && cond.Reason == matchReason && !cond.LastTransitionTime.IsZero() {
		t := cond.LastTransitionTime.Time.UTC()
		if requestedAt == nil || !t.Before(*requestedAt) {
			return &t
		}
	}
	return nil
}

func diskRestoreMessage(reason, raw string) string {
	switch reason {
	case appv1alpha1.DiskReasonSnapshotStoreUnavailable:
		return "Snapshot restore is currently unavailable because snapshot storage is not configured."
	case appv1alpha1.DiskReasonRestorePending:
		if raw != "" {
			return raw
		}
		return "Waiting to stop the service and start the disk snapshot restore."
	case appv1alpha1.DiskReasonRestoreRunning:
		if raw != "" {
			return raw
		}
		return "Restoring the disk from the selected snapshot."
	case appv1alpha1.DiskReasonRestoreFailed:
		if raw != "" {
			return raw
		}
		return "The disk snapshot restore failed; the service is held at 0 replicas until you retry or delete the disk."
	case appv1alpha1.DiskReasonRestoreRefused:
		return "The disk snapshot restore did not start because the snapshot could not be opened; the service and its disk are unchanged."
	case appv1alpha1.DiskReasonRestored:
		if raw != "" {
			return raw
		}
		return "The disk snapshot restore completed."
	default:
		return raw
	}
}

var diskRestoreStatusGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "DiskRestoreStatus",
	Description: "Lifecycle status of the disk's active or latest snapshot restore.",
	Fields: graphql.Fields{
		"state":       gqlutil.StrField(func(v DiskRestoreStatus) any { return v.State }),
		"reason":      gqlutil.StrField(func(v DiskRestoreStatus) any { return v.Reason }),
		"message":     gqlutil.StrField(func(v DiskRestoreStatus) any { return v.Message }),
		"requestedAt": gqlutil.TimeField(func(v DiskRestoreStatus) any { return v.RequestedAt }),
		"completedAt": gqlutil.TimeField(func(v DiskRestoreStatus) any { return v.CompletedAt }),
	},
})

var diskSnapshotHealthGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "DiskSnapshotHealth",
	Description: "Whether a disk's nightly snapshots are being taken (bex extension).",
	Fields: graphql.Fields{
		"state": gqlutil.StrField(func(v DiskSnapshotHealth) any { return v.State }),
		"reason": func() *graphql.Field {
			f := gqlutil.StrField(func(v DiskSnapshotHealth) any { return v.Reason })
			f.Description = "unavailable: a code for why the disk is not ready; failing: the stage the last backup stopped at (read, upload, config); otherwise empty."
			return f
		}(),
		"lastSnapshotAt": gqlutil.TimeField(func(v DiskSnapshotHealth) any { return v.LastSnapshotAt }),
		"dueBy":          gqlutil.TimeField(func(v DiskSnapshotHealth) any { return v.DueBy }),
		"restore": &graphql.Field{
			Type:        diskRestoreStatusGQLType,
			Description: "Status of the active or latest snapshot restore on this disk.",
			Resolve: func(p graphql.ResolveParams) (any, error) {
				h, ok := p.Source.(DiskSnapshotHealth)
				if !ok {
					return nil, nil
				}
				return h.Restore, nil
			},
		},
	},
})
