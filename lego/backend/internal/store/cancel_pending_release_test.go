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
	"errors"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/m117: deploy A (generation 1) is in flight when deploy B (generation 2)
// is triggered into the pending slot and canceled. The stamp names A as the
// release the cancel leaves running, with the commit A's row records, and every
// later cancel restates it: one that also ends A says that none survived, so
// neither a suspend nor a second Cancel leaves the operator carrying a canceled
// release.
func TestCancelOfThePendingSlotNamesTheReleaseItLeavesRunning(t *testing.T) {
	ctx := context.Background()
	patches := 0
	cl := cancelTestClient(t, &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web",
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}},
		Spec: appv1alpha1.AppSpec{Repo: "https://example.invalid/acme/web.git", BuildCommit: "bbb"},
	}, interceptor.Funcs{Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
		patches++
		return c.Patch(ctx, obj, patch, opts...)
	}})
	app := func() *appv1alpha1.App {
		return &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
	}
	expect := func(step, canceled, survivor, commit string) {
		t.Helper()
		a := app()
		if err := cl.Get(ctx, client.ObjectKeyFromObject(a), a); err != nil {
			t.Fatal(err)
		}
		if c, s, b := a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration],
			a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration], a.Spec.BuildCommit; c != canceled || s != survivor || b != commit {
			t.Fatalf("%s: canceled=%q survivor=%q commit=%q, want %q %q %q", step, c, s, b, canceled, survivor, commit)
		}
	}
	a := &Deploy{Generation: 1, Commit: "aaa"}

	if err := CancelRelease(ctx, cl, app(), 2, a, ""); err != nil {
		t.Fatal(err)
	}
	expect("cancel B", "2", "1", "aaa")
	before := patches
	if err := CancelRelease(ctx, cl, app(), 2, a, ""); err != nil || patches != before {
		t.Fatalf("a repeated cancel = %v after %d more patches, want a no-op", err, patches-before)
	}

	// A suspend, or Cancel of A itself: the stamp cannot move back to A, so
	// it is the survivor's name that changes.
	if err := CancelRelease(ctx, cl, app(), 1, nil, ""); err != nil {
		t.Fatal(err)
	}
	expect("cancel A after B", "2", appv1alpha1.NoSurvivingRelease, "aaa")
	before = patches
	if err := CancelRelease(ctx, cl, app(), 1, nil, ""); err != nil || patches != before {
		t.Fatalf("a repeated cancel = %v after %d more patches, want a no-op", err, patches-before)
	}
}

// A deploy C opened between Cancel choosing A and the stamp landing is newer
// than both: the cancel of B leaves C's commit alone. Nobody canceled A, which
// goes on ahead of C, so the stamp names it (w8-routine/640).
func TestCancelRacingANewerDeployKeepsTheReleaseInFlight(t *testing.T) {
	ctx := context.Background()
	cl := cancelTestClient(t, &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web",
			Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "3"}},
		Spec: appv1alpha1.AppSpec{Repo: "https://example.invalid/acme/web.git", BuildCommit: "ccc"},
	}, interceptor.Funcs{})
	a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
	if err := CancelRelease(ctx, cl, a, 2, &Deploy{Generation: 1, Commit: "aaa"}, ""); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(a), a); err != nil {
		t.Fatal(err)
	}
	if survivor := a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration]; survivor != "1" || a.Spec.BuildCommit != "ccc" {
		t.Fatalf("survivor=%q commit=%q, want A named and C's commit", survivor, a.Spec.BuildCommit)
	}
}

// The App has one cancel stamp, and it never moves back (w8-routine/640). A
// cancel it cannot name, or moves past, is still said: the operator would run
// the canceled release on otherwise. A release nobody canceled is never said to
// have ended.
func TestCancelStampSaysWhatHappenedToTheReleaseInFlight(t *testing.T) {
	const none = appv1alpha1.NoSurvivingRelease
	ctx := context.Background()
	for _, tc := range []struct {
		name               string
		canceled, survivor string // the stamp found
		requested          string
		inFlight           int64
		cancel             int64
		leaves             *Deploy
		want, wantSurvivor string
	}{
		{"the survivor, once a newer deploy was requested", "2", "1", "3", 1, 1, nil, "2", none},
		{"the release in flight past a stamp that names nobody", "2", "", "3", 1, 1, nil, "2", none},
		{"a release the operator never took up", "2", "", "3", 0, 1, nil, "2", ""},
		{"the next one before the operator has looked", "1", "", "2", 1, 2, nil, "2", none},
		{"another after both", "2", none, "3", 1, 3, nil, "3", none},
		{"one behind a newer release that runs on", "1", "", "3", 1, 3, &Deploy{Generation: 2}, "3", "2"},
		{"a waiting one whose survivor was canceled meanwhile", "1", "", "2", 1, 2, &Deploy{Generation: 1}, "2", none},
		{"a configuration change behind a release nobody canceled", "", "", "2", 1, 2, nil, "2", ""},
		{"a deploy on its own", "", "", "1", 1, 1, nil, "1", ""},
		{"a deploy long after both", "2", none, "9", 9, 9, nil, "9", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stored := &appv1alpha1.App{
				ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web",
					Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: tc.requested}},
				Spec:   appv1alpha1.AppSpec{Image: "registry.example/web:1"},
				Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseDeploying, ReleaseGeneration: tc.inFlight},
			}
			for key, value := range map[string]string{appv1alpha1.AnnotationCanceledReleaseGeneration: tc.canceled,
				appv1alpha1.AnnotationSurvivingReleaseGeneration: tc.survivor} {
				if value != "" {
					stored.Annotations[key] = value
				}
			}
			a := stored.DeepCopy()
			cl := cancelTestClient(t, stored, interceptor.Funcs{})
			if err := CancelUnservedRelease(ctx, cl, a, tc.cancel, tc.leaves, ""); err != nil {
				t.Fatal(err)
			}
			if err := cl.Get(ctx, client.ObjectKeyFromObject(a), a); err != nil {
				t.Fatal(err)
			}
			if got, survivor := a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration], a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration]; got != tc.want || survivor != tc.wantSurvivor {
				t.Fatalf("canceled=%q survivor=%q, want %q %q", got, survivor, tc.want, tc.wantSurvivor)
			}
		})
	}
}

// A release that went live before its cancel landed is live, also when a newer
// deploy's cancel already holds the stamp (w8/265).
func TestCancelOfAServedSurvivorIsTooLate(t *testing.T) {
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web", Annotations: map[string]string{
			appv1alpha1.AnnotationReleaseGeneration: "3", appv1alpha1.AnnotationCanceledReleaseGeneration: "2",
			appv1alpha1.AnnotationSurvivingReleaseGeneration: "1"}},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, ReleaseGeneration: 1, ActiveRevision: "rev-1"},
	}
	cl := cancelTestClient(t, a.DeepCopy(), interceptor.Funcs{})
	if err := CancelUnservedRelease(context.Background(), cl, a, 1, nil, ""); !errors.Is(err, ErrReleaseServes) {
		t.Fatalf("cancel = %v, want ErrReleaseServes", err)
	}
	if got := a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration]; got != "1" {
		t.Fatalf("survivor = %q, want the stamp left alone", got)
	}
}

// bex-api before w8-routine/640 closed the deploy in flight as canceled and
// could not tell the operator, and a cancel made at the same moment as another
// can name a release that is canceled. The next pass says it, once. A release
// whose deploy is open, or closed for another reason, goes on.
func TestReconcileEndsTheCanceledReleaseStillInFlight(t *testing.T) {
	const none = appv1alpha1.NoSurvivingRelease
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		row      string // the deploy in flight's status
		survivor string
		phase    appv1alpha1.AppPhase
		serving  string
		want     string
	}{
		{"canceled, the stamp names nobody", DeployCanceled, "", appv1alpha1.PhaseDeploying, "", none},
		{"canceled while it builds", DeployCanceled, "", appv1alpha1.PhaseBuilding, "", none},
		{"canceled, the stamp names it", DeployCanceled, "1", appv1alpha1.PhaseDeploying, "", none},
		{"open", DeployUpdateInProgress, "", appv1alpha1.PhaseDeploying, "", ""},
		{"open and named", DeployUpdateInProgress, "1", appv1alpha1.PhaseDeploying, "", "1"},
		{"failed", DeployUpdateFailed, "", appv1alpha1.PhaseDeploying, "", ""},
		{"canceled, and it serves", DeployCanceled, "", appv1alpha1.PhaseDeploying, "rev-1", ""},
		{"canceled, and it has settled", DeployCanceled, "", appv1alpha1.PhaseFailed, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, st, cl := newTestReconciler(t)
			tenant, err := st.CreateTenant(ctx, "both-canceled", PlanHobby)
			if err != nil {
				t.Fatal(err)
			}
			row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Image: "nginx:1.27-alpine", Port: 80, Replicas: 1, Tier: "free"})
			if err != nil {
				t.Fatal(err)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			first, err := st.DeployIDByGeneration(ctx, row.ID, 1)
			if err != nil || first == "" {
				t.Fatalf("the create deploy: %q, %v", first, err)
			}
			d := st.deploys[first]
			d.Status = tc.row
			if !IsOpenDeployStatus(tc.row) {
				closed := d.CreatedAt
				d.FinishedAt = &closed
			}
			st.deploys[first] = d
			if _, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, row.Image, 3, CommitInfo{}, ""); err != nil {
				t.Fatal(err)
			}
			app := projectedApp(t, cl)
			app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
			app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "2"
			if tc.survivor != "" {
				app.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration] = tc.survivor
			}
			if err := cl.Update(ctx, app); err != nil {
				t.Fatal(err)
			}
			app.Status.Phase, app.Status.ReleaseGeneration, app.Status.ActiveRevision = tc.phase, 1, tc.serving
			if err := cl.Status().Update(ctx, app); err != nil {
				t.Fatal(err)
			}

			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			said := projectedApp(t, cl)
			if got := said.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration]; got != tc.want {
				t.Fatalf("survivor = %q, want %q", got, tc.want)
			}
			if got := said.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration]; got != "2" {
				t.Fatalf("canceled = %q, want the newer cancel kept", got)
			}
			if err := rec.ReconcileOnce(ctx); err != nil {
				t.Fatal(err)
			}
			if again := projectedApp(t, cl); again.ResourceVersion != said.ResourceVersion {
				t.Fatal("a second pass wrote the App again")
			}
		})
	}
}

// projectedApp is the one App the reconciler projected.
func projectedApp(t *testing.T, cl client.Client) *appv1alpha1.App {
	t.Helper()
	var apps appv1alpha1.AppList
	if err := cl.List(context.Background(), &apps); err != nil || len(apps.Items) != 1 {
		t.Fatalf("%d Apps, %v", len(apps.Items), err)
	}
	app := &apps.Items[0]
	if app.Annotations == nil {
		app.Annotations = map[string]string{}
	}
	return app
}

// A cancel whose stamp landed while its row write failed closes on the next
// pass, also when a newer deploy's cancel holds the stamp.
func TestStampedCancelOfTheReleaseInFlightClosesItsRow(t *testing.T) {
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", Generation: 3, Annotations: map[string]string{
			appv1alpha1.AnnotationReleaseGeneration: "3", appv1alpha1.AnnotationCanceledReleaseGeneration: "2",
			appv1alpha1.AnnotationSurvivingReleaseGeneration: appv1alpha1.NoSurvivingRelease}},
		Spec:   appv1alpha1.AppSpec{Image: "python:3.12-alpine"},
		Status: appv1alpha1.AppStatus{ReleaseGeneration: 1, Phase: appv1alpha1.PhaseDeploying},
	}
	if got := observedDeployStatus(Deploy{Generation: 1, Status: DeployUpdateInProgress}, app, false); got != DeployCanceled {
		t.Errorf("the canceled deploy = %q, want canceled", got)
	}
	if got := observedDeployStatus(Deploy{Generation: 3, Status: DeployQueued, OverlapPending: true}, app, false); got == DeployCanceled {
		t.Error("the deploy requested after both reads canceled")
	}
}

// A's row is open when B's cancel lands. Whether it closes depends on whether
// A's release is still the one in flight; when the cancel settled below it,
// the row closes now — not at its gate timeout — naming the canceled deploy.
func TestCancelOfANewerReleaseClosesAnOlderRowOnlyOnceSettledBelowIt(t *testing.T) {
	ctx := context.Background()
	cr := func(reported int64) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", Generation: 2, Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration:         "2",
				appv1alpha1.AnnotationCanceledReleaseGeneration: "2",
			}},
			Spec:   appv1alpha1.AppSpec{Repo: "https://example.invalid/acme/web.git"},
			Status: appv1alpha1.AppStatus{ReleaseGeneration: reported, Phase: appv1alpha1.PhaseBuilding},
		}
	}
	older := Deploy{Generation: 1, Status: DeployQueued}

	if got, settled := supersededDeployStatus(older, cr(1), false); settled {
		t.Errorf("A in flight = (%q, settled); the cancel of B must leave it running", got)
	}
	if got, settled := supersededDeployStatus(Deploy{Generation: 3, Status: DeployQueued, OverlapPending: true}, cr(1), false); settled && got == DeployCanceled {
		t.Errorf("a row newer than the cancel closed %q", got)
	}

	st := newMemStore()
	tenant, err := st.CreateTenant(ctx, "cancel-along", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Repo: "https://example.invalid/acme/web.git", Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	firstID, err := st.DeployIDByGeneration(ctx, row.ID, 1)
	if err != nil || firstID == "" {
		t.Fatalf("the create deploy: %q, %v", firstID, err)
	}
	second, err := st.CreateDeploy(ctx, row.ID, TriggerConfigChange, "", 2, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := st.CloseDeploy(ctx, second.ID, DeployCanceled, ""); err != nil || !won {
		t.Fatalf("cancel B: won=%v err=%v", won, err)
	}
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	settled := cr(0)
	rec := NewReconciler(fake.NewClientBuilder().WithScheme(scheme).WithObjects(settled.DeepCopy()).Build(), st)
	open, err := st.GetDeploy(ctx, row.ID, firstID)
	if err != nil {
		t.Fatal(err)
	}
	rec.recordDeploy(ctx, DesiredApp{App: row}, open, settled)
	got, err := st.GetDeploy(ctx, row.ID, firstID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != DeployCanceled || got.CancelReason != "Canceled along with "+second.ID {
		t.Fatalf("A after the cancel settled below it = %s %q, want canceled along with %s", got.Status, got.CancelReason, second.ID)
	}
}

// A saved-image service has no build to pin, so B's request replaced A's
// release before B was canceled: the reported release is B's (or the settled
// one below both) until the operator rolls A again. A's row waits for that,
// within its gate timeout, instead of closing as superseded or canceled along
// (w8/m117, the 2026-10-28 hosted replay).
func TestASavedImageSurvivorsRowWaitsForItsRelease(t *testing.T) {
	cr := func(reported int64) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", Generation: 2, Annotations: map[string]string{
				appv1alpha1.AnnotationReleaseGeneration:          "2",
				appv1alpha1.AnnotationCanceledReleaseGeneration:  "2",
				appv1alpha1.AnnotationSurvivingReleaseGeneration: "1",
			}},
			Spec:   appv1alpha1.AppSpec{Image: "python:3.12-alpine"},
			Status: appv1alpha1.AppStatus{ReleaseGeneration: reported, Phase: appv1alpha1.PhaseDeploying},
		}
	}
	survivor := Deploy{Generation: 1, Status: DeployCreated}
	for _, reported := range []int64{2, 0} {
		if got := observedDeployStatus(survivor, cr(reported), false); got != "" {
			t.Errorf("reported release %d: A = %q, want it left open for the redispatch", reported, got)
		}
	}
	if got := observedDeployStatus(survivor, cr(2), true); got == "" {
		t.Error("past its gate timeout A must still close")
	}
	if got := observedDeployStatus(Deploy{Generation: 1, Status: DeployCreated}, cr(1), false); got == DeployCanceled {
		t.Error("once A is the reported release its own evidence decides, not the cancel")
	}
	newer := cr(3)
	newer.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
	if got := observedDeployStatus(survivor, newer, false); got != DeployCanceled {
		t.Errorf("a deploy requested after the cancel replaces A too: A = %q, want canceled", got)
	}
}
