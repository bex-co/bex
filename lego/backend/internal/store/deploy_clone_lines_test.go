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

	// w6/m786 + w6/223: a direct publish records AccessLost beside narration;
	// handing the release over to the native build restamps it build with
	// AccessLost cleared, so the log reads the build's own clone lines alone.
	app.Status.CloneLines = &appv1alpha1.CloneLinesStatus{Generation: 3, Writer: appv1alpha1.CloneLinesNarration, AccessLost: true}
	app.Generation, app.Status.ReleaseGeneration = 3, 3
	app.Status.Conditions[0].ObservedGeneration = 3
	got3 := pass("dep-3")
	if got3.CloneLines != appv1alpha1.CloneLinesNarration || !got3.CloneAccessLost {
		t.Fatalf("the direct publish's row = (%q, accessLost=%v), want (%q, true)", got3.CloneLines, got3.CloneAccessLost, appv1alpha1.CloneLinesNarration)
	}
	app.Status.CloneLines.Writer, app.Status.CloneLines.AccessLost = appv1alpha1.CloneLinesBuild, false
	got3 = pass("dep-3")
	if got3.CloneLines != appv1alpha1.CloneLinesBuild || got3.CloneAccessLost {
		t.Fatalf("the handed-over row = (%q, accessLost=%v), want (%q, false)", got3.CloneLines, got3.CloneAccessLost, appv1alpha1.CloneLinesBuild)
	}

	closed := time.Now()
	m.deploys["dep-4"] = Deploy{ID: "dep-4", Generation: 4, Status: DeployLive, CreatedAt: closed, FinishedAt: &closed}
	if err := m.SetDeployCloneLines(ctx, "dep-4", appv1alpha1.CloneLinesBuild, true); err != nil {
		t.Fatal(err)
	}
	if got := m.deploys["dep-4"]; got.CloneLines != "" || got.CloneAccessLost {
		t.Fatalf("a closed row took a record: %q accessLost=%v", got.CloneLines, got.CloneAccessLost)
	}
}
