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
	"slices"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/073: on production pin 6cd8f5d7e37c, otari-render-template's release
// waited for the Postgres its Blueprint created from 04:44:16 to 04:46:01, but
// once the deploy started its log dropped the wait line and dated "Deploying
// image" to 04:44:18, when the release was adopted. The control plane keeps
// each wait on the queued row, and the operator gives a held release no start
// until it leaves the wait (status.releaseStart with no time), so the row's
// start is the moment it left.
func TestHeldReleaseKeepsItsWaitsAndStartsWhenItLeavesThem(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	ten, _ := st.CreateTenant(ctx, "acme", "free")
	row, _ := st.CreateApp(ctx, App{
		TenantID: ten.ID, Name: "web", Image: "docker.io/mzdotai/otari:0.2.0", Port: 8000, Replicas: 1, Tier: "starter",
	})
	if err := rec.ReconcileOnce(ctx); err != nil {
		t.Fatalf("create projection: %v", err)
	}
	open := onlyDeploy(t, st, row.ID)
	db := DeployQueuedWait{Reason: appv1alpha1.ReasonDatastorePending, Message: appv1alpha1.FormatDeployReason(
		appv1alpha1.DeployReasonWaitingDatabase, appv1alpha1.DeployReasonParam{Name: "database", Value: "dpg-otari"})}
	kv := DeployQueuedWait{Reason: appv1alpha1.ReasonDatastorePending, Message: appv1alpha1.FormatDeployReason(
		appv1alpha1.DeployReasonWaitingKeyValue, appv1alpha1.DeployReasonParam{Name: "keyvalue", Value: "red-otari"})}
	observe := func(reason, message string, start *appv1alpha1.ReleaseStart) Deploy {
		t.Helper()
		app := getApp(t, cl)
		app.Status.Phase = appv1alpha1.PhaseDeploying
		app.Status.ReleaseGeneration = open.Generation
		app.Status.Conditions = []metav1.Condition{{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason, Message: message,
			ObservedGeneration: app.Generation,
		}}
		app.Status.ReleaseStart = start
		if err := cl.Status().Update(ctx, app); err != nil {
			t.Fatal(err)
		}
		if err := rec.ReconcileOnce(ctx); err != nil {
			t.Fatalf("observe %s: %v", reason, err)
		}
		return onlyDeploy(t, st, row.ID)
	}
	held := &appv1alpha1.ReleaseStart{Generation: open.Generation}

	got := observe(db.Reason, db.Message, held)
	if got.Status != DeployQueued || got.StartedAt != nil || !slices.Equal(got.QueuedWaits, []DeployQueuedWait{db}) {
		t.Fatalf("held on the database: status %q started %v waits %+v, want queued, no start, [%+v]", got.Status, got.StartedAt, got.QueuedWaits, db)
	}
	observe(db.Reason, db.Message, held)
	got = observe(kv.Reason, kv.Message, held)
	if !slices.Equal(got.QueuedWaits, []DeployQueuedWait{db, kv}) {
		t.Fatalf("waits = %+v, want each wait once, in the order seen: [%+v %+v]", got.QueuedWaits, db, kv)
	}

	left := open.CreatedAt.Add(105 * time.Second).UTC().Truncate(time.Second)
	got = observe("Deploying", "", &appv1alpha1.ReleaseStart{Generation: open.Generation, StartedAt: left.Format(time.RFC3339)})
	if got.Status != DeployUpdateInProgress || got.StartedAt == nil || !got.StartedAt.Equal(left) {
		t.Fatalf("left the wait: status %q started %v, want update_in_progress started at %v, when it left", got.Status, got.StartedAt, left)
	}
	if !slices.Equal(got.QueuedWaits, []DeployQueuedWait{db, kv}) {
		t.Fatalf("waits once started = %+v, want [%+v %+v] kept", got.QueuedWaits, db, kv)
	}
	if err := st.AddDeployQueuedWait(ctx, open.ID, DeployQueuedWait{Reason: appv1alpha1.ReasonServicePending, Message: "x"}); err != nil {
		t.Fatal(err)
	}
	if got := onlyDeploy(t, st, row.ID); !slices.Equal(got.QueuedWaits, []DeployQueuedWait{db, kv}) {
		t.Fatalf("a started row took a wait: %+v", got.QueuedWaits)
	}
}

// TestQueuedDependencyWaitReadsOnlyTheCurrentDependencyHold: only a Ready
// condition current for the App's generation that holds the release for a
// linked datastore or service is a wait to keep, and only on a row that has
// not left the queue.
func TestQueuedDependencyWaitReadsOnlyTheCurrentDependencyHold(t *testing.T) {
	ready := func(reason string, gen int64) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Generation: 2},
			Status: appv1alpha1.AppStatus{Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: reason, Message: "m", ObservedGeneration: gen,
			}}},
		}
	}
	queued := Deploy{Status: DeployQueued}
	for _, tc := range []struct {
		name string
		open Deploy
		app  *appv1alpha1.App
		want bool
	}{
		{"datastore hold", queued, ready(appv1alpha1.ReasonDatastorePending, 2), true},
		{"service hold on a created row", Deploy{Status: DeployCreated}, ready(appv1alpha1.ReasonServicePending, 2), true},
		{"build slot wait", queued, ready(appv1alpha1.ReasonBuildQueued, 2), false},
		{"stale generation", queued, ready(appv1alpha1.ReasonDatastorePending, 1), false},
		{"started row", Deploy{Status: DeployUpdateInProgress}, ready(appv1alpha1.ReasonDatastorePending, 2), false},
		{"already kept", Deploy{Status: DeployQueued, QueuedWaits: []DeployQueuedWait{{Reason: appv1alpha1.ReasonDatastorePending, Message: "m"}}},
			ready(appv1alpha1.ReasonDatastorePending, 2), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, got := queuedDependencyWait(tc.open, tc.app); got != tc.want {
				t.Fatalf("queuedDependencyWait = %v, want %v", got, tc.want)
			}
		})
	}
}
