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
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func utcAt(day, hour, minute int) time.Time {
	return time.Date(2026, 10, day, hour, minute, 0, 0, time.UTC)
}

// The snapshot of the first 02:00–02:59 UTC window opening after the reference
// must exist by 10:00: the window, the 1h starting deadline and a 6h run.
func TestDiskSnapshotDueBy(t *testing.T) {
	for _, tc := range []struct {
		name     string
		ref, due time.Time
	}{
		{"created before the window", utcAt(21, 1, 0), utcAt(21, 10, 0)},
		{"created in the afternoon", utcAt(21, 14, 49), utcAt(22, 10, 0)},
		{"created at the window's start", utcAt(21, 2, 0), utcAt(22, 10, 0)},
		{"snapshot late in the window", utcAt(22, 2, 59), utcAt(23, 10, 0)},
		{"non-UTC reference", time.Date(2026, 10, 21, 20, 0, 0, 0, time.FixedZone("PDT", -7*3600)), utcAt(23, 10, 0)},
	} {
		if got := diskSnapshotDueBy(tc.ref); !got.Equal(tc.due) {
			t.Errorf("%s: due %v, want %v", tc.name, got, tc.due)
		}
	}
}

func newHealthService(t *testing.T, created time.Time, now time.Time, cond *metav1.Condition, objects ...DiskSnapshotObject) (*Service, string) {
	t.Helper()
	app := diskEligibleApp("web")
	app.Labels[core.LabelTenant] = "tea-snap"
	if cond != nil {
		app.Status.Conditions = []metav1.Condition{*cond}
	}
	svc, _, st := newDiskService(app)
	svc.DiskSnapshots = &fakeSnapshotLister{objects: objects}
	svc.SnapshotSecret = snapshotSecret
	svc.Base.Clock = func() time.Time { return now }
	view, err := svc.AddDisk(context.Background(), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatal(err)
	}
	d := st.disks[view.ID]
	d.CreatedAt = created
	st.disks[view.ID] = d
	return svc, view.ID
}

func snapshotAt(ts time.Time) DiskSnapshotObject {
	return DiskSnapshotObject{Key: "tea-snap/web/" + ts.Format(time.RFC3339) + ".tar.gz.age", CreatedAt: ts}
}

func TestDiskSnapshotHealthStates(t *testing.T) {
	ctx := context.Background()
	t.Run("a new disk before its first window is ok", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 49), utcAt(22, 3, 29), nil)
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil || h.State != DiskSnapshotHealthOK || h.LastSnapshotAt != nil || !h.DueBy.Equal(utcAt(22, 10, 0)) {
			t.Fatalf("health = %+v, %v; want ok, due 22 10:00", h, err)
		}
	})
	t.Run("a missed first window is overdue", func(t *testing.T) {
		// The w6/089 case: created 14:49, still nothing at 10:01 the next day.
		svc, id := newHealthService(t, utcAt(21, 14, 49), utcAt(22, 10, 1), nil)
		if h, _ := svc.DiskSnapshotHealth(ctx, id); h.State != DiskSnapshotHealthOverdue {
			t.Fatalf("state = %q, want overdue", h.State)
		}
	})
	t.Run("last night's snapshot keeps it ok, and the newest one is reported", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(1, 9, 0), utcAt(22, 12, 0), nil, snapshotAt(utcAt(21, 2, 40)), snapshotAt(utcAt(22, 2, 40)))
		h, _ := svc.DiskSnapshotHealth(ctx, id)
		if h.State != DiskSnapshotHealthOK || h.LastSnapshotAt == nil || !h.LastSnapshotAt.Equal(utcAt(22, 2, 40)) || !h.DueBy.Equal(utcAt(23, 10, 0)) {
			t.Fatalf("health = %+v, want ok with last 22 02:40, due 23 10:00", h)
		}
	})
	t.Run("a snapshot stopped two nights ago is overdue", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(1, 9, 0), utcAt(22, 10, 1), nil, snapshotAt(utcAt(20, 2, 40)))
		if h, _ := svc.DiskSnapshotHealth(ctx, id); h.State != DiskSnapshotHealthOverdue {
			t.Fatalf("state = %q, want overdue", h.State)
		}
	})
	t.Run("an operator scheduling failure is unavailable, with only its code", func(t *testing.T) {
		cond := &metav1.Condition{Type: appv1alpha1.ConditionDiskReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.DiskReasonSnapshotCredentialUnavailable, Message: "run scripts/disk-snapshot-secret.sh install"}
		svc, id := newHealthService(t, utcAt(21, 14, 49), utcAt(21, 15, 0), cond)
		h, _ := svc.DiskSnapshotHealth(ctx, id)
		if h.State != DiskSnapshotHealthUnavailable || h.Reason != "SnapshotCredentialUnavailable" {
			t.Fatalf("health = %+v, want unavailable SnapshotCredentialUnavailable", h)
		}
	})
	// A resize, or a restore that could not run, says nothing about the
	// nightly schedule.
	for _, reason := range []string{"DiskResizePending", "SnapshotStoreUnavailable", "DiskRestoreFailed"} {
		t.Run(reason+" does not mean snapshots stopped", func(t *testing.T) {
			cond := &metav1.Condition{Type: appv1alpha1.ConditionDiskReady, Status: metav1.ConditionFalse, Reason: reason}
			svc, id := newHealthService(t, utcAt(21, 14, 49), utcAt(21, 15, 0), cond)
			if h, _ := svc.DiskSnapshotHealth(ctx, id); h.State != DiskSnapshotHealthOK || h.Reason != "" {
				t.Fatalf("health = %+v, want ok", h)
			}
		})
	}
	t.Run("the operator's verdict survives a failing store listing", func(t *testing.T) {
		cond := &metav1.Condition{Type: appv1alpha1.ConditionDiskReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.DiskReasonSnapshotImageUnresolved}
		svc, id := newHealthService(t, utcAt(21, 14, 49), utcAt(21, 15, 0), cond)
		svc.DiskSnapshots = &fakeSnapshotLister{err: errors.New("bucket unreachable")}
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil || h.State != DiskSnapshotHealthUnavailable {
			t.Fatalf("health = %+v, %v; want unavailable", h, err)
		}
	})
	t.Run("a failing listing is an error when there is no verdict", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 49), utcAt(21, 15, 0), nil)
		svc.DiskSnapshots = &fakeSnapshotLister{err: errors.New("bucket unreachable")}
		if _, err := svc.DiskSnapshotHealth(ctx, id); err == nil {
			t.Fatal("want the listing error, got nil")
		}
	})
}

func TestDiskSnapshotHealthWithoutAStoreIsNotConfigured(t *testing.T) {
	svc, id := newHealthService(t, utcAt(21, 14, 49), utcAt(22, 10, 1), nil)
	svc.DiskSnapshots = nil
	_, err := svc.DiskSnapshotHealth(context.Background(), id)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != DiskSnapshotsNotConfiguredCode {
		t.Fatalf("err = %v, want code %s", err, DiskSnapshotsNotConfiguredCode)
	}
}

func failureAt(stage string, ts time.Time) DiskSnapshotObject {
	return DiskSnapshotObject{Key: "tea-snap/web/" + appv1alpha1.DiskSnapshotFailureRecordPrefix + stage, CreatedAt: ts}
}

// A failed backup attempt is reported with the stage it stopped at, from the
// record the snapshot Job leaves beside the snapshots (w6/m154).
func TestDiskSnapshotHealthReportsAFailedAttempt(t *testing.T) {
	ctx := context.Background()
	t.Run("a failure after the last snapshot is failing, with its stage", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(1, 9, 0), utcAt(22, 3, 0), nil,
			snapshotAt(utcAt(21, 2, 45)), failureAt("read", utcAt(22, 2, 47)))
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil || h.State != DiskSnapshotHealthFailing || h.Reason != "read" {
			t.Fatalf("health = %+v, %v; want failing/read before the due time", h, err)
		}
	})
	t.Run("a failure older than the last snapshot is history", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(1, 9, 0), utcAt(22, 3, 0), nil,
			failureAt("upload", utcAt(21, 2, 47)), snapshotAt(utcAt(22, 2, 45)))
		if h, _ := svc.DiskSnapshotHealth(ctx, id); h.State != DiskSnapshotHealthOK {
			t.Fatalf("state = %q, want ok", h.State)
		}
	})
	t.Run("a failure with no snapshot yet is failing", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 49), utcAt(22, 3, 0), nil, failureAt("config", utcAt(22, 2, 45)))
		if h, _ := svc.DiskSnapshotHealth(ctx, id); h.State != DiskSnapshotHealthFailing || h.Reason != "config" {
			t.Fatalf("health = %+v, want failing/config", h)
		}
	})
	t.Run("the operator's scheduling verdict outranks a failed attempt", func(t *testing.T) {
		cond := &metav1.Condition{Type: appv1alpha1.ConditionDiskReady, Status: metav1.ConditionFalse, Reason: appv1alpha1.DiskReasonSnapshotImageUnresolved}
		svc, id := newHealthService(t, utcAt(1, 9, 0), utcAt(22, 3, 0), cond, failureAt("read", utcAt(22, 2, 47)))
		if h, _ := svc.DiskSnapshotHealth(ctx, id); h.State != DiskSnapshotHealthUnavailable {
			t.Fatalf("state = %q, want unavailable", h.State)
		}
	})
	t.Run("a failure record is never offered as a restorable snapshot", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(1, 9, 0), utcAt(22, 3, 0), nil, failureAt("read", utcAt(22, 2, 47)))
		if views, err := svc.ListDiskSnapshots(ctx, id); err != nil || len(views) != 0 {
			t.Fatalf("ListDiskSnapshots = %v, %v; want none", views, err)
		}
	})
}

func TestDiskSnapshotHealthProjectsRestoreLifecycle(t *testing.T) {
	ctx := context.Background()
	requestedAt := utcAt(22, 11, 0)
	completedAt := utcAt(22, 11, 4)
	snapKey := "tea-snap/web/2026-10-22T02:00:00Z.tar.gz.age"
	reqKey := appv1alpha1.DiskRestoreRequestKey(snapKey, requestedAt.Format(time.RFC3339Nano))

	mutateApp := func(t *testing.T, svc *Service, fn func(*appv1alpha1.App), cond *metav1.Condition) {
		t.Helper()
		var stored appv1alpha1.App
		if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &stored); err != nil {
			t.Fatalf("get app: %v", err)
		}
		if fn != nil {
			fn(&stored)
		}
		if cond != nil {
			stored.Status.Conditions = []metav1.Condition{*cond}
		}
		if err := svc.Client.Update(ctx, &stored); err != nil {
			t.Fatalf("update app: %v", err)
		}
	}

	t.Run("idle when no restore has been requested", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 0), utcAt(22, 11, 0), nil, snapshotAt(utcAt(22, 2, 0)))
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil {
			t.Fatalf("DiskSnapshotHealth: %v", err)
		}
		if h.Restore.State != DiskRestoreStateIdle || h.Restore.RequestedAt != nil || h.Restore.CompletedAt != nil {
			t.Fatalf("Restore = %+v, want idle", h.Restore)
		}
	})

	t.Run("pending right after request and during DiskRestorePending", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 0), utcAt(22, 11, 1), nil, snapshotAt(utcAt(22, 2, 0)))
		mutateApp(t, svc, func(a *appv1alpha1.App) {
			a.Spec.Disk.RestoreSnapshot = snapKey
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, requestedAt.Format(time.RFC3339Nano))
		}, nil)
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil {
			t.Fatalf("DiskSnapshotHealth: %v", err)
		}
		if h.Restore.State != DiskRestoreStatePending || h.Restore.RequestedAt == nil || !h.Restore.RequestedAt.Equal(requestedAt) {
			t.Fatalf("Restore = %+v, want pending at %v", h.Restore, requestedAt)
		}

		mutateApp(t, svc, nil, &metav1.Condition{
			Type:               appv1alpha1.ConditionDiskReady,
			Status:             metav1.ConditionFalse,
			Reason:             appv1alpha1.DiskReasonRestorePending,
			Message:            "stopping the service before restoring its disk",
			LastTransitionTime: metav1.NewTime(requestedAt.Add(2 * time.Second)),
		})
		h, err = svc.DiskSnapshotHealth(ctx, id)
		if err != nil || h.Restore.State != DiskRestoreStatePending || h.Restore.Message != "stopping the service before restoring its disk" {
			t.Fatalf("Restore = %+v, %v; want pending with operator message", h.Restore, err)
		}
	})

	t.Run("running while restore Job executes", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 0), utcAt(22, 11, 2), nil, snapshotAt(utcAt(22, 2, 0)))
		mutateApp(t, svc, func(a *appv1alpha1.App) {
			a.Spec.Disk.RestoreSnapshot = snapKey
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, requestedAt.Format(time.RFC3339Nano))
		}, &metav1.Condition{
			Type:               appv1alpha1.ConditionDiskReady,
			Status:             metav1.ConditionFalse,
			Reason:             appv1alpha1.DiskReasonRestoreRunning,
			Message:            "restoring the disk from " + snapKey,
			LastTransitionTime: metav1.NewTime(requestedAt.Add(10 * time.Second)),
		})
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil || h.Restore.State != DiskRestoreStateRunning || h.Restore.Reason != appv1alpha1.DiskReasonRestoreRunning {
			t.Fatalf("Restore = %+v, %v; want running", h.Restore, err)
		}
	})

	t.Run("failed projects reason, message, and timestamps without marking backup schedule unhealthy", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 0), utcAt(22, 11, 5), nil, snapshotAt(utcAt(22, 2, 0)))
		mutateApp(t, svc, func(a *appv1alpha1.App) {
			a.Spec.Disk.RestoreSnapshot = snapKey
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, requestedAt.Format(time.RFC3339Nano))
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreFailedAnnotation, reqKey)
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreCompletedAtAnnotation, completedAt.Format(time.RFC3339Nano))
		}, &metav1.Condition{
			Type:               appv1alpha1.ConditionDiskReady,
			Status:             metav1.ConditionFalse,
			Reason:             appv1alpha1.DiskReasonRestoreFailed,
			Message:            "restoring the disk failed; the service is stopped",
			LastTransitionTime: metav1.NewTime(completedAt),
		})
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil {
			t.Fatalf("DiskSnapshotHealth: %v", err)
		}
		if h.State != DiskSnapshotHealthOK {
			t.Fatalf("health.State = %q, want ok", h.State)
		}
		if h.Restore.State != DiskRestoreStateFailed || h.Restore.Reason != appv1alpha1.DiskReasonRestoreFailed ||
			h.Restore.CompletedAt == nil || !h.Restore.CompletedAt.Equal(completedAt) ||
			!strings.Contains(h.Restore.Message, "service is stopped") {
			t.Fatalf("Restore = %+v, want failed at %v", h.Restore, completedAt)
		}
	})

	t.Run("a restore that never started leaves the service and disk as they were", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 0), utcAt(22, 11, 5), nil, snapshotAt(utcAt(22, 2, 0)))
		refused := func(a *appv1alpha1.App) {
			a.Spec.Disk.RestoreSnapshot = snapKey
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, requestedAt.Format(time.RFC3339Nano))
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreFailedAnnotation, reqKey)
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreCompletedAtAnnotation, completedAt.Format(time.RFC3339Nano))
		}
		mutateApp(t, svc, refused, &metav1.Condition{
			Type: appv1alpha1.ConditionDiskReady, Status: metav1.ConditionTrue, Reason: "DiskReady", LastTransitionTime: metav1.NewTime(requestedAt),
		})
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil {
			t.Fatalf("DiskSnapshotHealth: %v", err)
		}
		if h.Restore.State != DiskRestoreStateFailed || h.Restore.Reason != appv1alpha1.DiskReasonRestoreRefused ||
			!strings.Contains(h.Restore.Message, "unchanged") || h.Restore.inProgress() {
			t.Fatalf("Restore = %+v, want failed as refused, and open to another request", h.Restore)
		}
		// The volume may hold part of a snapshot: the service is stopped.
		mutateApp(t, svc, func(a *appv1alpha1.App) {
			refused(a)
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreStartedAnnotation, "true")
		}, nil)
		if h, err = svc.DiskSnapshotHealth(ctx, id); err != nil || h.Restore.Reason != appv1alpha1.DiskReasonRestoreFailed {
			t.Fatalf("Restore = %+v, %v; want DiskRestoreFailed", h.Restore, err)
		}
	})

	t.Run("SnapshotStoreUnavailable sanitizes operator internals from message", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 0), utcAt(22, 11, 5), nil, snapshotAt(utcAt(22, 2, 0)))
		mutateApp(t, svc, func(a *appv1alpha1.App) {
			a.Spec.Disk.RestoreSnapshot = snapKey
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, requestedAt.Format(time.RFC3339Nano))
		}, &metav1.Condition{
			Type:               appv1alpha1.ConditionDiskReady,
			Status:             metav1.ConditionFalse,
			Reason:             appv1alpha1.DiskReasonSnapshotStoreUnavailable,
			Message:            "a snapshot restore was requested but the snapshot store, decrypt key, or operator image is not available",
			LastTransitionTime: metav1.NewTime(completedAt),
		})
		h, err := svc.DiskSnapshotHealth(ctx, id)
		if err != nil || h.Restore.State != DiskRestoreStateFailed {
			t.Fatalf("Restore = %+v, %v; want failed", h.Restore, err)
		}
		if strings.Contains(h.Restore.Message, "operator image") {
			t.Fatalf("SnapshotStoreUnavailable leaked internal copy: %q", h.Restore.Message)
		}
	})

	t.Run("succeeded survives later DiskReady reset and exposes GraphQL fields", func(t *testing.T) {
		svc, id := newHealthService(t, utcAt(21, 14, 0), utcAt(22, 11, 6), nil, snapshotAt(utcAt(22, 2, 0)))
		mutateApp(t, svc, func(a *appv1alpha1.App) {
			a.Spec.Disk.RestoreSnapshot = snapKey
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreRequestedAtAnnotation, requestedAt.Format(time.RFC3339Nano))
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoredAnnotation, reqKey)
			metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.DiskRestoreCompletedAtAnnotation, completedAt.Format(time.RFC3339Nano))
		}, &metav1.Condition{
			Type:               appv1alpha1.ConditionDiskReady,
			Status:             metav1.ConditionTrue,
			Reason:             "DiskReady",
			Message:            "10GB disk mounted at /var/data",
			LastTransitionTime: metav1.NewTime(completedAt.Add(time.Minute)),
		})
		res := graphql.Do(graphql.Params{
			Schema:  mustSchema(t, svc),
			Context: ctx,
			RequestString: fmt.Sprintf(`query {
				diskSnapshotHealth(id: %q) {
					state
					restore { state reason message requestedAt completedAt }
				}
			}`, id),
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL errors = %+v", res.Errors)
		}
		data := res.Data.(map[string]any)["diskSnapshotHealth"].(map[string]any)
		restore := data["restore"].(map[string]any)
		if restore["state"] != DiskRestoreStateSucceeded ||
			restore["reason"] != appv1alpha1.DiskReasonRestored ||
			restore["requestedAt"] != requestedAt.Format(time.RFC3339) ||
			restore["completedAt"] != completedAt.Format(time.RFC3339) {
			t.Fatalf("GraphQL restore = %+v, want succeeded with timestamps", restore)
		}
	})
}
