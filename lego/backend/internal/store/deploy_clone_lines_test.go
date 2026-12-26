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

	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m771: the reconciler copies how the operator cloned a release onto that
// release's own open row, on the same pass that records the row's start and
// before it, so the deploy log never reads `==> Building from` beside the
// clone's own lines. A record of another release never stamps a row, the
// first record stands but for a build's over a narration (w6/m786), and a
// closed row keeps what it had.
func TestReconcilerCopiesTheReleasesCloneLinesOntoItsOwnRow(t *testing.T) {
	ctx := context.Background()
	m := newMemStore()
	m.deploys["dep-2"] = Deploy{ID: "dep-2", Generation: 2, Status: DeployQueued, CreatedAt: time.Now()}
	m.deploys["dep-3"] = Deploy{ID: "dep-3", Generation: 3, Status: DeployQueued, CreatedAt: time.Now()}
	r := &Reconciler{Store: m, DeployGateTimeout: deploybudgets.DeployGateTimeout, BuildGateTimeout: deploybudgets.BuildGateTimeout}
	app := &appv1alpha1.App{}
	app.Generation = 2
	app.Status.ReleaseGeneration = 2
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
		Reason: appv1alpha1.ReasonBuilding, ObservedGeneration: 2}}
	app.Status.CloneLines = &appv1alpha1.CloneLinesStatus{Generation: 2, Writer: appv1alpha1.CloneLinesBuild}
	pass := func(id string) Deploy {
		t.Helper()
		r.recordDeploy(ctx, DesiredApp{}, m.deploys[id], app)
		return m.deploys[id]
	}

	d := pass("dep-2")
	if d.Status != DeployBuildInProgress || d.StartedAt == nil {
		t.Fatalf("row = %s started %v, want the pass to start the build", d.Status, d.StartedAt)
	}
	if d.CloneLines != appv1alpha1.CloneLinesBuild {
		t.Fatalf("clone lines = %q on the pass that started the row, want %q", d.CloneLines, appv1alpha1.CloneLinesBuild)
	}
	if got := pass("dep-3").CloneLines; got != "" {
		t.Fatalf("release 2's record stamped release 3's row: %q", got)
	}

	app.Status.CloneLines.Writer = appv1alpha1.CloneLinesNarration
	if got := pass("dep-2").CloneLines; got != appv1alpha1.CloneLinesBuild {
		t.Fatalf("a later record rewrote the row's to %q", got)
	}

	// w6/m786 + w6/223 + w6/225: a direct publish records AccessLost beside
	// narration, then its clone start and checkout moments as they arrive;
	// handing the release over to the native build restamps it build with
	// AccessLost and clone moments cleared, so the log reads the build's own
	// clone lines alone.
	app.Status.CloneLines = &appv1alpha1.CloneLinesStatus{Generation: 3, Writer: appv1alpha1.CloneLinesNarration, AccessLost: true}
	app.Generation, app.Status.ReleaseGeneration = 3, 3
	app.Status.Conditions[0].ObservedGeneration = 3
	got3 := pass("dep-3")
	if got3.CloneLines != appv1alpha1.CloneLinesNarration || !got3.CloneAccessLost || got3.CloneStartedAt != nil || got3.CloneCheckedOutAt != nil {
		t.Fatalf("the direct publish's row = (%q, accessLost=%v, started=%v, checkedOut=%v), want (%q, true, nil, nil)", got3.CloneLines, got3.CloneAccessLost, got3.CloneStartedAt, got3.CloneCheckedOutAt, appv1alpha1.CloneLinesNarration)
	}
	cloneStart := metav1.NewTime(time.Date(2026, 12, 5, 10, 0, 4, 0, time.UTC))
	cloneCheckout := metav1.NewTime(time.Date(2026, 12, 5, 10, 0, 9, 0, time.UTC))
	app.Status.CloneLines.StartedAt = &cloneStart
	got3 = pass("dep-3")
	if !got3.CloneAccessLost || got3.CloneStartedAt == nil || !got3.CloneStartedAt.Equal(cloneStart.Time) || got3.CloneCheckedOutAt != nil {
		t.Fatalf("after clone start = (accessLost=%v, started=%v, checkedOut=%v), want (true, %v, nil)", got3.CloneAccessLost, got3.CloneStartedAt, got3.CloneCheckedOutAt, cloneStart.Time)
	}
	// w41/034: git's meters from the checkout come with its moment.
	const meter = "Filtering content:  50% (1/2)\rFiltering content: 100% (2/2), done."
	app.Status.CloneLines.CheckedOutAt, app.Status.CloneLines.CheckoutOutput = &cloneCheckout, meter
	got3 = pass("dep-3")
	if !got3.CloneAccessLost || got3.CloneStartedAt == nil || !got3.CloneStartedAt.Equal(cloneStart.Time) || got3.CloneCheckedOutAt == nil || !got3.CloneCheckedOutAt.Equal(cloneCheckout.Time) {
		t.Fatalf("after checkout = (accessLost=%v, started=%v, checkedOut=%v), want (true, %v, %v)", got3.CloneAccessLost, got3.CloneStartedAt, got3.CloneCheckedOutAt, cloneStart.Time, cloneCheckout.Time)
	}
	if got3.CloneCheckoutOutput != meter {
		t.Fatalf("after checkout the row's checkout output = %q, want %q", got3.CloneCheckoutOutput, meter)
	}
	app.Status.CloneLines = &appv1alpha1.CloneLinesStatus{Generation: 3, Writer: appv1alpha1.CloneLinesBuild}
	got3 = pass("dep-3")
	if got3.CloneLines != appv1alpha1.CloneLinesBuild || got3.CloneAccessLost || got3.CloneStartedAt != nil || got3.CloneCheckedOutAt != nil || got3.CloneCheckoutOutput != "" {
		t.Fatalf("the handed-over row = (%q, accessLost=%v, started=%v, checkedOut=%v), want (%q, false, nil, nil)", got3.CloneLines, got3.CloneAccessLost, got3.CloneStartedAt, got3.CloneCheckedOutAt, appv1alpha1.CloneLinesBuild)
	}

	// w3-routine/259: a build that leaves `==> Cloning from` to the deploy log
	// keeps the clone's start and the lost-access verdict on its record.
	m.deploys["dep-3"] = Deploy{ID: "dep-3", Generation: 3, Status: DeployBuildInProgress, CreatedAt: time.Now(),
		CloneLines: appv1alpha1.CloneLinesNarration, CloneAccessLost: true, CloneStartedAt: &cloneStart.Time}
	app.Status.CloneLines = &appv1alpha1.CloneLinesStatus{Generation: 3, Writer: appv1alpha1.CloneLinesBuild, AccessLost: true, StartedAt: &cloneStart}
	got3 = pass("dep-3")
	if got3.CloneLines != appv1alpha1.CloneLinesBuild || !got3.CloneAccessLost || got3.CloneStartedAt == nil || !got3.CloneStartedAt.Equal(cloneStart.Time) {
		t.Fatalf("the handed-over row = (%q, accessLost=%v, started=%v), want (%q, true, %v)", got3.CloneLines, got3.CloneAccessLost, got3.CloneStartedAt, appv1alpha1.CloneLinesBuild, cloneStart.Time)
	}

	closed := time.Now()
	m.deploys["dep-4"] = Deploy{ID: "dep-4", Generation: 4, Status: DeployLive, CreatedAt: closed, FinishedAt: &closed}
	if err := m.SetDeployCloneLines(ctx, "dep-4", DeployCloneLines{Writer: appv1alpha1.CloneLinesBuild, AccessLost: true, StartedAt: &cloneStart.Time, CheckedOutAt: &cloneCheckout.Time}); err != nil {
		t.Fatal(err)
	}
	if got := m.deploys["dep-4"]; got.CloneLines != "" || got.CloneAccessLost || got.CloneStartedAt != nil || got.CloneCheckedOutAt != nil {
		t.Fatalf("a closed row took a record: %q accessLost=%v started=%v checkedOut=%v", got.CloneLines, got.CloneAccessLost, got.CloneStartedAt, got.CloneCheckedOutAt)
	}
}
