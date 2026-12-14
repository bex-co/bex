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
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestReconcilerCopiesRollbackRuntimeAndRecordsRebasedDigest(t *testing.T) {
	ctx := context.Background()
	m := newMemStore()
	oldDigest := "sha256:" + strings.Repeat("1", 64)
	newDigest := "sha256:" + strings.Repeat("2", 64)
	oldRef := "zot.bex-registry.svc:5000/tea-w1/web:gen-1@" + oldDigest
	newRef := "zot.bex-registry.svc:5000/tea-w1/web:gen-3@" + newDigest
	now := time.Now().UTC()

	m.deploys["dep-1"] = Deploy{
		ID: "dep-1", AppID: "srv-1", Trigger: TriggerCreate, Generation: 1,
		Status: DeployLive, ResolvedImage: oldRef, ImageSHA: oldDigest,
		CreatedAt: now.Add(-time.Hour), FinishedAt: new(now.Add(-59 * time.Minute)),
	}
	m.deploys["dep-3"] = Deploy{
		ID: "dep-3", AppID: "srv-1", Trigger: TriggerRollback, RollbackOf: "dep-1",
		Generation: 3, Image: oldRef, Status: DeployQueued, CreatedAt: now,
	}
	m.deploys["dep-4"] = Deploy{
		ID: "dep-4", AppID: "srv-1", Trigger: TriggerRollback, RollbackOf: "dep-1",
		Generation: 4, Image: oldRef, Status: DeployQueued, CreatedAt: now,
	}

	r := &Reconciler{Store: m, DeployGateTimeout: deploybudgets.DeployGateTimeout, BuildGateTimeout: deploybudgets.BuildGateTimeout}
	app := &appv1alpha1.App{}
	app.Generation = 3
	app.Status.ReleaseGeneration = 3
	app.Status.ObservedGeneration = 3
	app.Status.ActiveRevision = "rev-3"
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.Image = newRef
	app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 3, Digest: newDigest}
	app.Status.RollbackRuntime = &appv1alpha1.RollbackRuntimeStatus{
		Generation: 3,
		Message:    "Using current Node 24.22.3 runtime base for rollback",
	}
	app.Status.Conditions = []metav1.Condition{{
		Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue,
		Reason: "Ready", ObservedGeneration: 3,
	}}

	desired := DesiredApp{}
	desired.ID = "srv-1"
	// Mismatched generation 4 must not receive generation 3's rollback runtime note.
	r.recordDeploy(ctx, desired, m.deploys["dep-4"], app)
	if got := m.deploys["dep-4"].RollbackRuntimeNote; got != "" {
		t.Fatalf("generation 3 note leaked to generation 4: %q", got)
	}

	// Generation 3 closes live with the rebased image/digest, rollbackOf preserved, and note stamped.
	r.recordDeploy(ctx, desired, m.deploys["dep-3"], app)
	got3 := m.deploys["dep-3"]
	if got3.Status != DeployLive {
		t.Fatalf("dep-3 status = %q, want live", got3.Status)
	}
	if got3.RollbackOf != "dep-1" {
		t.Fatalf("dep-3 rollbackOf = %q, want dep-1", got3.RollbackOf)
	}
	if got3.ResolvedImage != newRef || got3.ImageSHA != newDigest {
		t.Fatalf("dep-3 ran image = (%q, %q), want (%q, %q)", got3.ResolvedImage, got3.ImageSHA, newRef, newDigest)
	}
	if got3.RollbackRuntimeNote != "Using current Node 24.22.3 runtime base for rollback" {
		t.Fatalf("dep-3 RollbackRuntimeNote = %q", got3.RollbackRuntimeNote)
	}

	// Closed deploy row ignores later overwrites, and target deploy 1 stays untouched.
	if err := m.SetDeployRollbackRuntime(ctx, "dep-3", "other note"); err != nil {
		t.Fatal(err)
	}
	if m.deploys["dep-3"].RollbackRuntimeNote != "Using current Node 24.22.3 runtime base for rollback" {
		t.Fatalf("closed row overwrote RollbackRuntimeNote: %q", m.deploys["dep-3"].RollbackRuntimeNote)
	}
	if m.deploys["dep-1"].ResolvedImage != oldRef || m.deploys["dep-1"].ImageSHA != oldDigest {
		t.Fatalf("target deploy 1 was modified: %+v", m.deploys["dep-1"])
	}
}
