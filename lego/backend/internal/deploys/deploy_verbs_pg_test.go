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

package deploys

import (
	"context"
	"fmt"
	"strconv"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestPGRollbackAndCancelThroughTheReconciler runs the deploy verbs and the
// store reconciler on one real database, where the other tests of Rollback
// and Cancel use fakeStore: a rollback runs the digest the reconciler recorded
// for the live deploy, not the tag it was created from, and no later pass
// reopens a canceled deploy. The test writes the App status the operator
// reports, which the operator's envtest suites cover.
func TestPGRollbackAndCancelThroughTheReconciler(t *testing.T) {
	ctx := context.Background()
	st := openPGStore(t)
	stamp := fmt.Sprintf("w36-028-%d", time.Now().UnixNano())
	ten, err := st.CreateWorkspace(ctx, stamp, store.PlanHobby, "owner-"+stamp)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), ten.ID) })
	row, err := st.CreateApp(ctx, store.App{TenantID: ten.ID, Name: "web", Image: "nginx:1", Branch: "main", Port: 80, Replicas: 1, Tier: "starter"})
	if err != nil {
		t.Fatal(err)
	}
	cl := generationBumpingClient()
	rec := store.NewReconciler(cl, st)
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Clock: time.Now}, Store: st}

	app := func() *appv1alpha1.App {
		t.Helper()
		var apps appv1alpha1.AppList
		if err := cl.List(ctx, &apps, client.MatchingLabels{store.LabelAppID: row.ID}); err != nil || len(apps.Items) != 1 {
			t.Fatalf("Apps of %s = %d (err %v), want one", row.ID, len(apps.Items), err)
		}
		return &apps.Items[0]
	}
	// observe is a reconciler pass over what the operator says of the newest
	// release: that it serves image, or, without one, that its pull fails.
	observe := func(image string) {
		t.Helper()
		a := app()
		release, err := strconv.ParseInt(a.Annotations[appv1alpha1.AnnotationReleaseGeneration], 10, 64)
		if err != nil {
			release = 1 // the first release carries no annotation
		}
		a.Status.ReleaseGeneration, a.Status.ObservedGeneration = release, a.Generation
		rollout := metav1.Condition{Type: appv1alpha1.ConditionRollout, Status: metav1.ConditionTrue, Reason: "Healthy", ObservedGeneration: release}
		if image != "" {
			a.Status.Phase, a.Status.Image = appv1alpha1.PhaseRunning, image
			a.Status.ActiveRevision = fmt.Sprintf("rev-%d", release)
		} else {
			rollout.Status, rollout.Reason, rollout.Message = metav1.ConditionFalse, "ImagePullBackOff", "image pull failed: manifest unknown"
		}
		a.Status.Conditions = []metav1.Condition{rollout}
		if err := cl.Update(ctx, a); err != nil {
			t.Fatal(err)
		}
		if err := rec.ReconcileOnce(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// newest is the service's newest deploy, once it has want of them.
	newest := func(want int, status string) DeployView {
		t.Helper()
		list, err := svc.List(ctx, row.ID, ListFilter{})
		if err != nil || len(list) != want || list[0].Status != status {
			t.Fatalf("deploys = %+v (err %v), want %d, the newest %s", list, err, want, status)
		}
		return list[0]
	}

	const digest = "sha256:1111111111111111111111111111111111111111111111111111111111111111"
	const served = "docker.io/library/nginx@" + digest
	if err := rec.ReconcileOnce(ctx); err != nil { // creates the App
		t.Fatal(err)
	}
	created := app()
	created.Generation = 1 // the API server's first; the fake client leaves 0
	if err := cl.Update(ctx, created); err != nil {
		t.Fatal(err)
	}
	observe(served)
	good := newest(1, store.DeployLive)

	if _, err := svc.Trigger(ctx, row.ID, TriggerParams{ImageURL: "nginx:missing"}); err != nil {
		t.Fatal(err)
	}
	observe("")
	newest(2, store.DeployUpdateFailed)

	recordLiveReleases(t, svc)
	rolled, err := svc.Rollback(ctx, row.ID, good.ID)
	if err != nil {
		t.Fatal(err)
	}
	if rolled.Trigger != store.TriggerRollback || rolled.RollbackOf != good.ID {
		t.Fatalf("rollback = %+v, want one of %s", rolled, good.ID)
	}
	if ref := app().Spec.ReleaseConfig; ref == nil || ref.Image != "nginx@"+digest {
		t.Fatalf("rollback runs %+v, want the digest the live deploy served, %s", ref, digest)
	}
	observe(served)
	if d := newest(3, store.DeployLive); d.ID != rolled.ID {
		t.Fatalf("live deploy = %s, want the rollback %s", d.ID, rolled.ID)
	}

	toCancel, err := svc.Trigger(ctx, row.ID, TriggerParams{})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := svc.Cancel(ctx, row.ID, toCancel.ID); err != nil || got.Status != store.DeployCanceled {
		t.Fatalf("cancel = %+v (err %v), want it canceled", got, err)
	}
	observe(served) // the operator raced the cancel: it reports the release serving
	if d := newest(4, store.DeployCanceled); d.ID != toCancel.ID {
		t.Fatalf("canceled deploy = %s, want %s", d.ID, toCancel.ID)
	}
	if got, err := svc.Get(ctx, row.ID, rolled.ID); err != nil || got.Status != store.DeployLive {
		t.Fatalf("the rollback after the cancel = %+v (err %v), want it still live", got, err)
	}
}
