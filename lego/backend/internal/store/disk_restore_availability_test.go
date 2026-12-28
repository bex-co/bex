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
package store

import (
	"context"
	"fmt"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const restoreSnapshot = "tea-a/srv-a/2026-12-26T02:00:00Z.tar.gz.age"

// diskRestoreAt is a service with a disk whose owner asked for a snapshot
// restore at requested, as the operator reports it at each stage.
type diskRestoreAt struct{ requested time.Time }

func (r diskRestoreAt) request() string {
	return appv1alpha1.DiskRestoreRequestKey(restoreSnapshot, r.requested.Format(time.RFC3339Nano))
}

// cr is the service with DiskReady's reason disk, and Ready's reason ready
// since at: "Deployed" is up, anything else down.
func (r diskRestoreAt) cr(disk, ready string, at time.Time) *appv1alpha1.App {
	status := func(up bool) metav1.ConditionStatus {
		if up {
			return metav1.ConditionTrue
		}
		return metav1.ConditionFalse
	}
	cr := &appv1alpha1.App{}
	cr.Spec.Type = appv1alpha1.TypeWebService
	cr.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1, RestoreSnapshot: restoreSnapshot}
	cr.Annotations = map[string]string{appv1alpha1.DiskRestoreRequestedAtAnnotation: r.requested.Format(time.RFC3339Nano)}
	cr.Status.Phase = appv1alpha1.PhaseRunning
	cr.Status.ActiveRevision = "rev-1"
	cr.Status.Conditions = []metav1.Condition{
		{Type: appv1alpha1.ConditionReady, Status: status(ready == "Deployed"), Reason: ready, LastTransitionTime: metav1.NewTime(at)},
		{Type: appv1alpha1.ConditionDiskReady, Status: status(disk == appv1alpha1.DiskReasonRestored || disk == "DiskReady"), Reason: disk},
	}
	return cr
}

// restored is cr once the restore finished at finished.
func (r diskRestoreAt) restored(finished time.Time, ready string, at time.Time) *appv1alpha1.App {
	cr := r.cr(appv1alpha1.DiskReasonRestored, ready, at)
	cr.Annotations[appv1alpha1.DiskRestoredAnnotation] = r.request()
	cr.Annotations[appv1alpha1.DiskRestoreCompletedAtAnnotation] = finished.Format(time.RFC3339)
	return cr
}

// failed is cr once the restore failed at finished, the service left stopped.
func (r diskRestoreAt) failed(finished time.Time, ready string, at time.Time) *appv1alpha1.App {
	cr := r.cr(appv1alpha1.DiskReasonRestoreFailed, ready, at)
	cr.Annotations[appv1alpha1.DiskRestoreFailedAnnotation] = r.request()
	cr.Annotations[appv1alpha1.DiskRestoreCompletedAtAnnotation] = finished.Format(time.RFC3339)
	return cr
}

// The downtime of a restore its owner asked for is no failed instance, and
// nothing else is hidden behind it. The first row but one is what production
// recorded as server_failed: the restore finished, and the service was starting
// again on the restored disk.
func TestDiskRestoreDowntimeIsNoInstanceFailure(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	const progressing, restoring = "RolloutProgressing", appv1alpha1.DiskReasonRestoreRunning
	recent := diskRestoreAt{ago(40 * time.Second)}
	old := diskRestoreAt{ago(20 * time.Minute)}
	suspended := recent.failed(ago(10*time.Second), appv1alpha1.DiskReasonRestoreFailed, ago(35*time.Second))
	suspended.Spec.Suspended = true
	neverServed := recent.failed(ago(10*time.Second), appv1alpha1.DiskReasonRestoreFailed, ago(35*time.Second))
	neverServed.Status.ActiveRevision = ""
	crashed := recent.restored(ago(10*time.Second), appv1alpha1.ReasonCrashLoopBackOff, ago(35*time.Second))
	crashed.Status.InstanceExits = []appv1alpha1.InstanceExit{{Instance: "web-a", RestartCount: 1, ExitCode: 3, FinishedAt: metav1.NewTime(ago(5 * time.Second))}}
	// The restore was refused before it stopped the service.
	refused := recent.cr("DiskReady", progressing, ago(5*time.Second))
	refused.Annotations[appv1alpha1.DiskRestoreFailedAnnotation] = recent.request()
	for _, tc := range []struct {
		name string
		cr   *appv1alpha1.App
		open bool
		// want is the outage's reason code, "" for no conclusion and "node"
		// for a lost machine's, which carries none; at is when it began.
		want string
		at   time.Time
	}{
		{"stopping the service", recent.cr(appv1alpha1.DiskReasonRestorePending, restoring, ago(35*time.Second)), false, "", time.Time{}},
		{"starting on the restored disk", recent.restored(ago(10*time.Second), progressing, ago(35*time.Second)), false, "", time.Time{}},
		{"restoring a large disk for hours", diskRestoreAt{ago(3 * time.Hour)}.cr(restoring, restoring, ago(3*time.Hour)), false, "", time.Time{}},
		{"not passing its health check yet", recent.restored(ago(10*time.Second), appv1alpha1.ReasonHealthCheckFailing, ago(35*time.Second)), false, "", time.Time{}},

		{"the restore failed", recent.failed(ago(10*time.Second), appv1alpha1.DiskReasonRestoreFailed, ago(35*time.Second)), false, EventReasonDiskRestoreFailed, ago(10 * time.Second)},
		{"the restore failed under an open deploy", recent.failed(ago(10*time.Second), appv1alpha1.DiskReasonRestoreFailed, ago(35*time.Second)), true, EventReasonDiskRestoreFailed, ago(10 * time.Second)},
		{"the restore failed before the operator said Ready is False", recent.failed(ago(10*time.Second), "Deployed", ago(time.Hour)), false, EventReasonDiskRestoreFailed, ago(10 * time.Second)},
		{"the restore of a suspended service failed", suspended, false, "", time.Time{}},
		{"the restore of a service that never served failed", neverServed, false, "", time.Time{}},
		{"crash-looping on the restored disk", crashed, false, EventReasonNonZeroExit, ago(10 * time.Second)},
		{"its machine lost as it started", recent.restored(ago(10*time.Second), appv1alpha1.ReasonNodeLost, ago(35*time.Second)), false, "node", ago(10 * time.Second)},
		{"not back 15 minutes after the restore", old.restored(ago(16*time.Minute), progressing, ago(20*time.Minute)), false, EventReasonReadinessFailed, ago(time.Minute)},
		{"not stopped 15 minutes after the request", old.cr(appv1alpha1.DiskReasonRestorePending, restoring, ago(20*time.Minute)), false, EventReasonReadinessFailed, ago(5 * time.Minute)},
		{"back, then failing again", recent.restored(ago(30*time.Second), appv1alpha1.ReasonHealthCheckFailing, ago(5*time.Second)), false, EventReasonReadinessFailed, ago(5 * time.Second)},
		{"asked for, but not started, as the service fails", recent.cr("DiskReady", progressing, ago(5*time.Second)), false, EventReasonReadinessFailed, ago(5 * time.Second)},
		{"refused, as the service fails", refused, false, EventReasonReadinessFailed, ago(5 * time.Second)},
		{"asked for with no snapshot store to read", recent.cr(appv1alpha1.DiskReasonSnapshotStoreUnavailable, progressing, ago(5*time.Second)), false, EventReasonReadinessFailed, ago(5 * time.Second)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			obs := observedServiceStateFor("srv-a", tc.cr, tc.open)
			if tc.want == "" {
				if obs.AvailabilityObserved || obs.ReasonCode != "" {
					t.Fatalf("observation = %+v, want no availability conclusion", obs)
				}
				return
			}
			code := tc.want
			if tc.want == "node" {
				code = ""
			}
			if !obs.AvailabilityObserved || obs.Availability != "unhealthy" || obs.ReasonCode != code || obs.NodeLost != (tc.want == "node") {
				t.Fatalf("observation = %+v, want an outage with reason %q", obs, tc.want)
			}
			if !obs.ReadyTransitionAt.Equal(tc.at) {
				t.Fatalf("the outage began %s, want %s", obs.ReadyTransitionAt, tc.at)
			}
		})
	}
}

// Through the checkpoint: a restore that works records nothing, a restore that
// fails records one server_failed when it failed, and the restore that then
// brings the service back one server_available.
func TestPGDiskRestoreRecordsOnlyItsFailure(t *testing.T) {
	st, _, tenant := openDatastoreTestStore(t)
	ctx := context.Background()
	record := func(t *testing.T, sequence ...*appv1alpha1.App) []ServiceEventFact {
		t.Helper()
		app, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: fmt.Sprintf("restore-%d", time.Now().UnixNano()), Image: "traefik/whoami", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
		if err != nil {
			t.Fatalf("create app: %v", err)
		}
		var got []ServiceEventFact
		for _, cr := range sequence {
			// Twice each, as passes repeat what they see.
			for range 2 {
				facts, err := st.RecordObservedServiceState(ctx, observedServiceStateFor(app.ID, cr, false))
				if err != nil {
					t.Fatalf("record observed state: %v", err)
				}
				got = append(got, facts...)
			}
		}
		return got
	}

	// The checkpoint starts with the first pass, so the restore happens after it
	// for its own times to date the edges.
	now := time.Now().UTC().Truncate(time.Second)
	at := func(s int) time.Time { return now.Add(time.Duration(s) * time.Second) }
	first := diskRestoreAt{at(1)}
	up := first.cr("DiskReady", "Deployed", at(-3600))
	up.Spec.Disk.RestoreSnapshot = ""
	stopping := first.cr(appv1alpha1.DiskReasonRestorePending, appv1alpha1.DiskReasonRestoreRunning, at(1))
	running := first.cr(appv1alpha1.DiskReasonRestoreRunning, appv1alpha1.DiskReasonRestoreRunning, at(1))

	if got := record(t, up, stopping, running, first.restored(at(2), "RolloutProgressing", at(1)), first.restored(at(2), "Deployed", at(3))); len(got) != 0 {
		t.Errorf("a restore that worked recorded %+v, want nothing", got)
	}

	second := diskRestoreAt{at(3)}
	got := record(t, up, stopping, running,
		first.failed(at(2), appv1alpha1.DiskReasonRestoreFailed, at(1)),
		second.cr(appv1alpha1.DiskReasonRestoreRunning, appv1alpha1.DiskReasonRestoreRunning, at(1)),
		second.restored(at(4), "RolloutProgressing", at(1)),
		second.restored(at(4), "Deployed", at(5)))
	if len(got) != 2 || got[0].Type != EventFactServerFailed || got[0].ReasonCode != EventReasonDiskRestoreFailed || got[1].Type != EventFactServerAvailable {
		t.Errorf("a failed restore, then one that worked, recorded %+v, want one server_failed and one server_available", got)
	}
}
