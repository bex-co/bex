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
	"reflect"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/types/deploybudgets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/m988: the reconciler copies what a static release's publish
// left out onto that release's own row on the pass that closes it live, and
// before the close, so the row's log names each file before its live line. A
// record of another release never stamps a row, and a closed row keeps what
// it had.
func TestReconcilerCopiesWhatThePublishLeftOutOntoItsOwnRow(t *testing.T) {
	ctx := context.Background()
	m := newMemStore()
	now := time.Now()
	m.deploys["dep-2"] = Deploy{ID: "dep-2", Generation: 2, Status: DeployUpdateInProgress, CreatedAt: now, StartedAt: &now}
	m.deploys["dep-3"] = Deploy{ID: "dep-3", Generation: 3, Status: DeployQueued, CreatedAt: now}
	r := &Reconciler{Store: m, DeployGateTimeout: deploybudgets.DeployGateTimeout, BuildGateTimeout: deploybudgets.BuildGateTimeout}
	app := &appv1alpha1.App{}
	app.Spec.Type = appv1alpha1.TypeStaticSite
	app.Generation = 2
	app.Status.ReleaseGeneration, app.Status.ObservedGeneration = 2, 2
	app.Status.ActiveRevision = "rev-2"
	app.Status.Phase = appv1alpha1.PhaseRunning
	app.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Published", ObservedGeneration: 2}}
	app.Status.UnpublishedFiles = &appv1alpha1.UnpublishedFilesStatus{Generation: 2, More: 3, Files: []appv1alpha1.UnpublishedFile{
		{Path: `caf\xe9-l1.txt`, Reason: appv1alpha1.UnpublishedNotUTF8},
		{Path: `docs/\xff/`, Reason: appv1alpha1.UnpublishedNotUTF8},
	}}
	pass := func(id string) Deploy {
		t.Helper()
		r.recordDeploy(ctx, DesiredApp{}, m.deploys[id], app)
		return m.deploys[id]
	}

	if got := pass("dep-3").Unpublished; got != nil {
		t.Fatalf("release 2's record stamped release 3's row: %+v", got)
	}
	d := pass("dep-2")
	want := DeployUnpublished{More: 3, Files: []DeployUnpublishedFile{
		{Path: `caf\xe9-l1.txt`, Reason: appv1alpha1.UnpublishedNotUTF8},
		{Path: `docs/\xff/`, Reason: appv1alpha1.UnpublishedNotUTF8},
	}}
	if d.Status != DeployLive || d.Unpublished == nil || !reflect.DeepEqual(*d.Unpublished, want) {
		t.Fatalf("row = %s with %+v, want it closed live holding %+v", d.Status, d.Unpublished, want)
	}

	app.Status.UnpublishedFiles = &appv1alpha1.UnpublishedFilesStatus{Generation: 2, Files: []appv1alpha1.UnpublishedFile{{Path: "other.txt", Reason: appv1alpha1.UnpublishedTooLong}}}
	if got := pass("dep-2").Unpublished; got == nil || got.Files[0].Path != `caf\xe9-l1.txt` {
		t.Fatalf("a closed row took a later record: %+v", got)
	}
	if err := m.SetDeployUnpublished(ctx, "dep-2", DeployUnpublished{More: 1}); err != nil || m.deploys["dep-2"].Unpublished.More != 3 {
		t.Fatalf("a closed row took a record: %+v, %v", m.deploys["dep-2"].Unpublished, err)
	}
}
