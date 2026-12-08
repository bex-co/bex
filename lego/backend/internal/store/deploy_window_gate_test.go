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
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// These tests pin w5/m817: a deploy that reads update_failed never goes live
// afterwards. Before, the 18-minute gate counted from the row's move to
// update_in_progress and closed the row without telling the operator, so a
// release that started rolling later, or rolled slowly a quarter at a time,
// read failed and then served. The gate now counts from the release's recorded
// rollout start, so the operator's 15-minute whole-release verdict, which
// restores the served release, lands first; and when the gate does decide a
// close, it ends the release before closing the row.

// slowRolloutFixture is release 2 rolling over a served release 1, its
// rollout recorded as started at rolloutStarted, with an open deploy row that
// moved to update_in_progress at rowUpdated. The App is stored in the
// cluster, so a cancel stamp can land on it.
func slowRolloutFixture(t *testing.T, rowUpdated, rolloutStarted time.Time) (*Reconciler, *memStore, client.Client, *appv1alpha1.App) {
	t.Helper()
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-m817", Generation: 2, UID: "uid-m817"},
		Spec:       appv1alpha1.AppSpec{Image: "registry.example/web:slow"},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: 2, ActiveRevision: "rev-1", ObservedGeneration: 2,
			Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse, Reason: "RolloutProgressing",
				Message: "waiting for instances", ObservedGeneration: 2,
			}},
			ReleaseRollout: &appv1alpha1.ReleaseRolloutStatus{Generation: 2, StartedAt: metav1.NewMicroTime(rolloutStarted)},
		},
	}
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app.DeepCopy()).WithStatusSubresource(&appv1alpha1.App{}).Build()
	m := newMemStore()
	m.deploys["dep-2"] = Deploy{
		ID: "dep-2", AppID: "srv-m817", Generation: 2, Status: DeployUpdateInProgress,
		CreatedAt: rowUpdated.Add(-5 * time.Minute), UpdatedAt: rowUpdated,
	}
	r := &Reconciler{Client: cl, Store: m, DeployGateTimeout: deploybudgets.DeployGateTimeout}
	return r, m, cl, app
}

// canceledRelease is the release generation the stored App's cancel stamp
// names, 0 when it carries none.
func canceledRelease(t *testing.T, cl client.Client, app *appv1alpha1.App) int64 {
	t.Helper()
	var live appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), &live); err != nil {
		t.Fatal(err)
	}
	gen, _ := appv1alpha1.GenerationAnnotation(&live, appv1alpha1.AnnotationCanceledReleaseGeneration)
	return gen
}

// t001's timeline: the row moved to update_in_progress 19 minutes ago, but the
// release began rolling only 14 minutes ago. The operator's window has a
// minute left, so the gate must not close the row; before w5/m817 it closed it
// update_failed and the rollout went on to serve.
func TestGateWaitsForTheOperatorsWholeReleaseWindow(t *testing.T) {
	now := time.Now()
	r, m, cl, app := slowRolloutFixture(t, now.Add(-19*time.Minute), now.Add(-14*time.Minute))

	r.recordDeploy(context.Background(), DesiredApp{}, m.deploys["dep-2"], app.DeepCopy())
	if got := m.deploys["dep-2"].Status; got != DeployUpdateInProgress {
		t.Fatalf("status = %q, want update_in_progress while the operator's window is open", got)
	}
	if gen := canceledRelease(t, cl, app); gen != 0 {
		t.Fatalf("cancel stamp = %d, want none while the rollout may still finish", gen)
	}

	// The release finishes in time: the deploy goes live and never read failed.
	served := app.DeepCopy()
	served.Status.Phase, served.Status.ActiveRevision = appv1alpha1.PhaseRunning, "rev-2"
	served.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Deployed", ObservedGeneration: 2}}
	r.recordDeploy(context.Background(), DesiredApp{}, m.deploys["dep-2"], served)
	if got := m.deploys["dep-2"].Status; got != DeployLive {
		t.Fatalf("status = %q, want live", got)
	}
}

// The backstop agrees with the gate's clock: settleAbandonedDeploys times an
// update_in_progress row from its release's recorded rollout start whenever
// the pass read the CR, even when the pass could not converge it. Before, the
// backstop timed the row from its move to update_in_progress alone, so a
// transient spec-update failure closed a live rollout's deploy update_failed
// without ending its release — the read-failed-then-served shape t001 closed
// on the observed path. A pass that never read a CR keeps the row's own clock:
// the backstop still closes rows nothing observes.
func TestAbandonedSettleHonorsTheRecordedRolloutStart(t *testing.T) {
	now := time.Now()
	cases := []struct {
		name       string
		rowUpdated time.Duration
		rolloutAgo time.Duration
		withCR     bool
		wantStatus string
	}{
		// t001's timeline on the backstop path: the row moved 19 minutes
		// ago, the release began rolling 14 minutes ago, and the CR was
		// read but its spec update failed. The operator's window has a
		// minute left, so the row stays open.
		{name: "read but not converged holds a live rollout", rowUpdated: 19 * time.Minute, rolloutAgo: 14 * time.Minute, withCR: true, wantStatus: DeployUpdateInProgress},
		// No CR was read at all: no rollout record to honor, and a row
		// past its gate still closes rather than lingering forever.
		{name: "unread CR still closes a past-gate row", rowUpdated: 19 * time.Minute, rolloutAgo: 14 * time.Minute, withCR: false, wantStatus: DeployUpdateFailed},
		// Both clocks past the gate with the CR read: the backstop closes.
		{name: "read CR past both windows closes", rowUpdated: 25 * time.Minute, rolloutAgo: 19 * time.Minute, withCR: true, wantStatus: DeployUpdateFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r, m, _, app := slowRolloutFixture(t, now.Add(-tc.rowUpdated), now.Add(-tc.rolloutAgo))
			var cur *appv1alpha1.App
			if tc.withCR {
				cur = app.DeepCopy()
			}
			r.settleAbandonedDeploys(context.Background(), DesiredApp{}, []Deploy{m.deploys["dep-2"]}, cur)
			if got := m.deploys["dep-2"].Status; got != tc.wantStatus {
				t.Fatalf("status = %q, want %q", got, tc.wantStatus)
			}
		})
	}
}

// When the gate does decide the close (the operator never settled the
// release), it ends the release before the row reads failed, so the operator
// restores the served release instead of rolling on.
func TestGateCloseEndsTheReleaseItFails(t *testing.T) {
	now := time.Now()
	r, m, cl, app := slowRolloutFixture(t, now.Add(-25*time.Minute), now.Add(-19*time.Minute))

	r.recordDeploy(context.Background(), DesiredApp{}, m.deploys["dep-2"], app.DeepCopy())
	d := m.deploys["dep-2"]
	if d.Status != DeployUpdateFailed {
		t.Fatalf("status = %q, want update_failed at the gate", d.Status)
	}
	if d.FailureReason == "" {
		t.Error("failure_reason empty, want the gate's explanation")
	}
	if d.ResolvedImage != "" {
		t.Errorf("resolved image = %q, want none: a failed deploy is no rollback target", d.ResolvedImage)
	}
	if gen := canceledRelease(t, cl, app); gen != 2 {
		t.Fatalf("cancel stamp = %d, want release 2 ended with its failed deploy", gen)
	}
}

// The operator's own verdict closes the row with its diagnosis and needs no
// stamp: it already put the served release back.
func TestOperatorVerdictClosesWithoutACancelStamp(t *testing.T) {
	now := time.Now()
	r, m, cl, app := slowRolloutFixture(t, now.Add(-25*time.Minute), now.Add(-19*time.Minute))
	settled := app.DeepCopy()
	settled.Status.Phase = appv1alpha1.PhaseRunning
	settled.Status.Conditions = append(settled.Status.Conditions, metav1.Condition{
		Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionFalse, Reason: "ProgressDeadlineExceeded",
		Message: "rollout did not become healthy within the progress deadline", ObservedGeneration: 2,
	})

	r.recordDeploy(context.Background(), DesiredApp{}, m.deploys["dep-2"], settled)
	d := m.deploys["dep-2"]
	if d.Status != DeployUpdateFailed || d.FailureReason != "rollout did not become healthy within the progress deadline" {
		t.Fatalf("row = %q %q, want update_failed with the operator's verdict", d.Status, d.FailureReason)
	}
	if gen := canceledRelease(t, cl, app); gen != 0 {
		t.Fatalf("cancel stamp = %d, want none over the operator's own verdict", gen)
	}
}
