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

	batchv1 "k8s.io/api/batch/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m114: once the cancel stamp lands the release is ended, so a build delete
// that fails must not keep the row open. The operator's settle rewinds the
// release generation, and no later pass would read the row as suspend-ended
// again: it would sit "in progress" until the gate timeout. A second pass sends
// no second patch for a stamp already in place.
func TestSuspendCloseSurvivesAFailedBuildDelete(t *testing.T) {
	ctx := context.Background()
	st := newMemStore()
	tenant, err := st.CreateTenant(ctx, "suspend-build", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Repo: "https://example.invalid/acme/web.git", Tier: "free", Suspended: true})
	if err != nil {
		t.Fatal(err)
	}
	open, err := st.CreateDeploy(ctx, row.ID, TriggerNewCommit, "", 7, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.TransitionDeploy(ctx, open.ID, DeployBuildInProgress, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-suspend", Generation: 8},
		Spec:       appv1alpha1.AppSpec{Repo: "https://example.invalid/acme/web.git", Suspended: true},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseHibernated, Image: "registry.example/web@sha256:six",
			ReleaseGeneration: 7, ActiveRevision: "rev-6", ObservedGeneration: 8,
		},
	}
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	patches, deletes := 0, 0
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app.DeepCopy()).WithInterceptorFuncs(interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			patches++
			return c.Patch(ctx, obj, patch, opts...)
		},
		Delete: func(_ context.Context, _ client.WithWatch, obj client.Object, _ ...client.DeleteOption) error {
			deletes++
			if obj.GetNamespace() != "bex-build" {
				t.Errorf("build delete in %q, want BEX_BUILD_NAMESPACE", obj.GetNamespace())
			}
			return errors.New("apiserver unavailable")
		},
	}).Build()
	rec := NewReconciler(cl, st)
	rec.BuildNamespace = "bex-build"

	current, err := st.GetDeploy(ctx, row.ID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	rec.recordDeploy(ctx, DesiredApp{App: row}, current, app)
	got, err := st.GetDeploy(ctx, row.ID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != DeployCanceled || got.CancelReason != suspendCancelReason {
		t.Fatalf("deploy = %s %q, want canceled by the suspend even though the build delete failed", got.Status, got.CancelReason)
	}
	if deletes == 0 {
		t.Fatal("the build delete was never attempted")
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] != "7" || patches != 1 {
		t.Fatalf("stamp = %q after %d patches, want 7 after one", stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration], patches)
	}
	if err := markReleaseCanceled(ctx, cl, &stored, 7, cancelStamp{}); err != nil || patches != 1 {
		t.Fatalf("restamp = %v after %d patches, want a no-op", err, patches)
	}
}

func cancelTestClient(t *testing.T, app *appv1alpha1.App, funcs interceptor.Funcs, builds ...client.Object) client.Client {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := batchv1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(append(builds, app)...).WithInterceptorFuncs(funcs).Build()
}

// w5/136: a buildpack release's kpack Image is named by a hash of the App's UID
// and revision, so a cancel that addressed it by the build Job's name never
// stopped it. The cancel selects it by the labels the operator stamps instead,
// the App's UID among them: the canceled release's build goes, whichever shape
// it took, while a recreated namesake App's build of the same revision and the
// App's later release stay. bex-api may list kpack Images only in the build
// namespaces: kpack's own, and the Jobs', where an operator without one wrote
// them. The operator retries the stop (w5/149), but a failed Job delete
// still must not spare the Image, and a cluster without kpack has no Image to
// stop.
func TestCancelReleaseStopsItsBuild(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"},
		Spec: appv1alpha1.AppSpec{Repo: "https://example.invalid/acme/web.git"}}
	image := func(name string, uid types.UID, generation int64) *unstructured.Unstructured {
		u := &unstructured.Unstructured{}
		u.SetGroupVersionKind(kpackImageGVK)
		u.SetNamespace("bex-build")
		u.SetName(name)
		u.SetLabels(appv1alpha1.ReleaseBuildLabels("web", string(uid), appv1alpha1.BuildRevision(generation)))
		return u
	}
	gone := func(cl client.Client, obj client.Object) bool {
		t.Helper()
		err := cl.Get(ctx, client.ObjectKeyFromObject(obj), obj.DeepCopyObject().(client.Object))
		if err != nil && !apierrors.IsNotFound(err) {
			t.Fatal(err)
		}
		return err != nil
	}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.BuildJobName("web", appv1alpha1.BuildRevision(7)), Namespace: "bex-build"}}
	canceled := image("bld-web-gen-7-0123456789ab", app.UID, 7)
	inKpacks := func(u *unstructured.Unstructured) *unstructured.Unstructured {
		u.SetNamespace("bex-build-kpack")
		return u
	}
	canceledInKpacks := inKpacks(image("bld-web-gen-7-0123456789ab", app.UID, 7))
	kept := []client.Object{image("bld-web-gen-7-ba9876543210", "uid-namesake", 7), image("bld-web-gen-8-00112233aabb", app.UID, 8),
		inKpacks(image("bld-web-gen-7-ba9876543210", "uid-namesake", 7)), inKpacks(image("bld-web-gen-8-00112233aabb", app.UID, 8))}
	cl := cancelTestClient(t, app.DeepCopy(), interceptor.Funcs{
		List: func(ctx context.Context, c client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			if ns := (&client.ListOptions{}).ApplyOptions(opts).Namespace; ns != "bex-build" && ns != "bex-build-kpack" {
				t.Errorf("kpack Images listed in %q, want only the build namespaces", ns)
			}
			return c.List(ctx, list, opts...)
		},
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if _, ok := obj.(*batchv1.Job); ok && obj.GetNamespace() != "bex-build" {
				t.Errorf("a Job deleted in %q, where no build Job runs", obj.GetNamespace())
			}
			return c.Delete(ctx, obj, opts...)
		},
	}, append(kept, job, canceled, canceledInKpacks)...)
	if err := CancelRelease(ctx, cl, app.DeepCopy(), 7, nil, "bex-build", "bex-build-kpack"); err != nil {
		t.Fatal(err)
	}
	for _, obj := range []client.Object{job, canceled, canceledInKpacks} {
		if !gone(cl, obj) {
			t.Errorf("canceled release's %s/%s survived the cancel", obj.GetNamespace(), obj.GetName())
		}
	}
	for _, obj := range kept {
		if gone(cl, obj) {
			t.Errorf("%s/%s was not the canceled release's, yet the cancel deleted it", obj.GetNamespace(), obj.GetName())
		}
	}

	jobDeleteFails := cancelTestClient(t, app.DeepCopy(), interceptor.Funcs{
		Delete: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.DeleteOption) error {
			if _, ok := obj.(*batchv1.Job); ok {
				return errors.New("apiserver unavailable")
			}
			return c.Delete(ctx, obj, opts...)
		},
	}, canceled.DeepCopy())
	if err := deleteReleaseBuild(ctx, jobDeleteFails, app, 7, "bex-build"); err == nil || !gone(jobDeleteFails, canceled) {
		t.Errorf("cancel whose Job delete fails = %v, Image stopped = %t; want the failure reported and the Image stopped anyway", err, gone(jobDeleteFails, canceled))
	}

	withoutKpack := cancelTestClient(t, app.DeepCopy(), interceptor.Funcs{
		List: func(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
			return &meta.NoKindMatchError{GroupKind: kpackImageGVK.GroupKind()}
		},
	})
	if err := deleteReleaseBuild(ctx, withoutKpack, app, 7, "bex-build"); err != nil {
		t.Fatalf("cancel where kpack is not installed = %v, want nothing to report", err)
	}
}

// w5/157: a cancel whose service was deleted and recreated under its name
// since its caller read it re-read the namesake by name and stamped it, ending
// the namesake's release of the same generation. It refuses as the service
// having changed, stamps nothing and stops none of the namesake's builds.
func TestCancelReleaseLeavesARecreatedNamesakeAlone(t *testing.T) {
	ctx := context.Background()
	namesake := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-namesake"},
		Spec: appv1alpha1.AppSpec{Repo: "https://example.invalid/acme/web.git"}}
	job := &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.BuildJobName("web", appv1alpha1.BuildRevision(7)), Namespace: "tea-a"}}
	cl := cancelTestClient(t, namesake, interceptor.Funcs{}, job)
	deleted := namesake.DeepCopy()
	deleted.UID = "uid-deleted"
	if err := CancelRelease(ctx, cl, deleted, 7, nil, ""); !errors.Is(err, core.ErrServiceReplaced) {
		t.Fatalf("a cancel for the deleted service = %v, want the conflict that the service changed", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(namesake), &stored); err != nil {
		t.Fatal(err)
	}
	if _, stamped := canceledReleaseGeneration(&stored); stamped {
		t.Fatalf("the namesake carries the cancel stamp %q", stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration])
	}
	if err := cl.Get(ctx, client.ObjectKeyFromObject(job), &batchv1.Job{}); err != nil {
		t.Fatalf("the namesake's build Job: %v, want it running", err)
	}
}

// A stamp read a pass ago must not overwrite a newer release's cancel that
// landed since: the newer marker is what keeps that release from rolling.
func TestCancelReleaseNeverOverwritesANewerCancel(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a",
		Annotations: map[string]string{appv1alpha1.AnnotationCanceledReleaseGeneration: "9"}}}
	stale := app.DeepCopy()
	stale.Annotations = nil // the copy a pass listed before the newer cancel landed
	cl := cancelTestClient(t, app, interceptor.Funcs{})
	if err := CancelRelease(ctx, cl, stale, 7, nil, ""); err != nil {
		t.Fatal(err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if got := stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration]; got != "9" {
		t.Fatalf("canceled release generation = %q, want the newer cancel 9 kept", got)
	}
}

// Once the stamp lands the release is ended, so CancelRelease succeeds even
// when its build cannot be deleted — including where kpack's Image kind is
// not served at all.
func TestCancelReleaseSucceedsOnceStamped(t *testing.T) {
	ctx := context.Background()
	for name, deleteErr := range map[string]error{
		"apiserver error": errors.New("apiserver unavailable"),
		"kind not served": &meta.NoKindMatchError{GroupKind: kpackImageGVK.GroupKind()},
	} {
		t.Run(name, func(t *testing.T) {
			app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a"},
				Spec: appv1alpha1.AppSpec{Repo: "https://example.invalid/acme/web.git"}}
			cl := cancelTestClient(t, app.DeepCopy(), interceptor.Funcs{
				Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error { return deleteErr },
			})
			if err := CancelRelease(ctx, cl, app, 7, nil, ""); err != nil {
				t.Fatalf("CancelRelease = %v, want success once the stamp landed", err)
			}
			if got := app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration]; got != "7" {
				t.Fatalf("canceled release generation = %q, want 7", got)
			}
		})
	}
	if err := deleteBuildArtifact(ctx, cancelTestClient(t, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "x", Namespace: "y"}}, interceptor.Funcs{
		Delete: func(context.Context, client.WithWatch, client.Object, ...client.DeleteOption) error {
			return &meta.NoKindMatchError{GroupKind: kpackImageGVK.GroupKind()}
		},
	}), &appv1alpha1.App{}); err != nil {
		t.Fatalf("deleting a kind the cluster does not serve = %v, want it read as already gone", err)
	}
}

// A cancel whose stamp landed but whose row never closed — deploys.Cancel
// failing after CancelRelease — closes on the next pass, even after the
// operator settled and rewound the release generation, which hides the row
// from every other close rule.
func TestStampedReleaseClosesItsStrandedRow(t *testing.T) {
	ctx := context.Background()
	rec, st, cl := newTestReconciler(t)
	tenant, err := st.CreateTenant(ctx, "stranded", PlanHobby)
	if err != nil {
		t.Fatal(err)
	}
	row, err := st.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web", Image: "registry.example/web:v7", Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	open, err := st.CreateDeploy(ctx, row.ID, TriggerAPI, row.Image, 7, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.TransitionDeploy(ctx, open.ID, DeployUpdateInProgress, RanImage{}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-stranded", Generation: 7,
			Annotations: map[string]string{appv1alpha1.AnnotationCanceledReleaseGeneration: "7"}},
		Spec: appv1alpha1.AppSpec{Image: row.Image},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, Image: "registry.example/web:v6",
			ReleaseGeneration: 6, ActiveRevision: "rev-6", ObservedGeneration: 7},
	}
	if err := cl.Create(ctx, app.DeepCopy()); err != nil {
		t.Fatal(err)
	}
	current, err := st.GetDeploy(ctx, row.ID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	rec.recordDeploy(ctx, DesiredApp{App: row}, current, app)
	got, err := st.GetDeploy(ctx, row.ID, open.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != DeployCanceled || got.CancelReason != "" {
		t.Fatalf("stranded row = %s %q, want canceled with a user cancel's empty reason", got.Status, got.CancelReason)
	}
}

// conflictingWrites makes each of the first n stamp attempts lose the
// optimistic lock for real: another writer updates the stored App after the
// cancel read it, so the fake API server itself refuses the stale patch.
// rival edits the App the way that other writer would.
func conflictingWrites(n int, attempts *int, rival func(*appv1alpha1.App)) interceptor.Funcs {
	return interceptor.Funcs{
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			*attempts++
			if *attempts <= n {
				var live appv1alpha1.App
				if err := cl.Get(ctx, client.ObjectKeyFromObject(obj), &live); err != nil {
					return err
				}
				rival(&live)
				if err := cl.Update(ctx, &live); err != nil {
					return err
				}
			}
			return cl.Patch(ctx, obj, patch, opts...)
		},
	}
}

func rolloutProgress(a *appv1alpha1.App) {
	metav1.SetMetaDataLabel(&a.ObjectMeta, "rollout-step", a.ResourceVersion)
}

// w4/287: the operator writes the App throughout a rollout, so a cancel's
// stamp can lose the optimistic lock. One attempt turned that into an internal
// error and the rollout the user canceled went live. The stamp now re-reads
// and tries again, keeping what the other writer wrote.
func TestCancelReleaseRetriesALostStamp(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
	attempts := 0
	cl := cancelTestClient(t, app.DeepCopy(), conflictingWrites(1, &attempts, rolloutProgress))
	if err := CancelRelease(ctx, cl, app.DeepCopy(), 7, nil, ""); err != nil {
		t.Fatalf("CancelRelease = %v, want the stamp to land on its second attempt", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if got := stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration]; got != "7" || attempts != 2 {
		t.Fatalf("stamp = %q after %d attempts, want 7 after two", got, attempts)
	}
	if stored.Labels["rollout-step"] == "" {
		t.Fatal("the retried stamp dropped what the other writer wrote")
	}
}

// A stamp that keeps losing stops after a bounded number of attempts and
// answers a conflict the caller can retry; nothing is stamped.
func TestCancelReleaseGivesUpAsAConflict(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
	attempts := 0
	cl := cancelTestClient(t, app.DeepCopy(), conflictingWrites(1000, &attempts, rolloutProgress))
	err := CancelRelease(ctx, cl, app.DeepCopy(), 7, nil, "")
	if !errors.Is(err, core.ErrConflict) || errors.Is(err, core.ErrServiceReplaced) {
		t.Fatalf("CancelRelease = %v, want a retryable conflict", err)
	}
	if attempts < 2 || attempts > 10 {
		t.Fatalf("attempts = %d, want a small bounded number above one", attempts)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if _, stamped := canceledReleaseGeneration(&stored); stamped {
		t.Fatal("a cancel that gave up left its stamp")
	}
}

// Only a lost lock is retried: any other read or write failure fails at once
// and keeps its own class.
func TestCancelReleaseDoesNotRetryOtherFailures(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
	down := errors.New("apiserver unavailable")
	for name, funcs := range map[string]func(*int) interceptor.Funcs{
		"patch": func(calls *int) interceptor.Funcs {
			return interceptor.Funcs{Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
				*calls++
				return down
			}}
		},
		"read": func(calls *int) interceptor.Funcs {
			return interceptor.Funcs{Get: func(context.Context, client.WithWatch, client.ObjectKey, client.Object, ...client.GetOption) error {
				*calls++
				return down
			}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			err := CancelRelease(ctx, cancelTestClient(t, app.DeepCopy(), funcs(&calls)), app.DeepCopy(), 7, nil, "")
			if !errors.Is(err, down) || errors.Is(err, core.ErrConflict) || calls != 1 {
				t.Fatalf("CancelRelease = %v after %d calls, want the failure itself after one", err, calls)
			}
		})
	}
}

// The writer that beat the stamp may itself have canceled this release or a
// newer one. The retry reads that marker and writes nothing over it.
func TestCancelReleaseRetryKeepsANewerCancelThatLandedMeanwhile(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
	attempts := 0
	cl := cancelTestClient(t, app.DeepCopy(), conflictingWrites(1, &attempts, func(a *appv1alpha1.App) {
		metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationCanceledReleaseGeneration, "9")
	}))
	if err := CancelRelease(ctx, cl, app.DeepCopy(), 7, nil, ""); err != nil {
		t.Fatal(err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if got := stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration]; got != "9" || attempts != 1 {
		t.Fatalf("stamp = %q after %d attempts, want the newer cancel 9 kept and no second write", got, attempts)
	}
}

// A service deleted and recreated under its name between attempts is another
// service: the retry refuses it rather than stamping the namesake (w5/157).
func TestCancelReleaseRetryLeavesANamesakeRecreatedMeanwhileAlone(t *testing.T) {
	ctx := context.Background()
	app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
	attempts := 0
	cl := cancelTestClient(t, app.DeepCopy(), interceptor.Funcs{
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, _ client.Patch, _ ...client.PatchOption) error {
			attempts++
			if err := cl.Delete(ctx, obj.DeepCopyObject().(client.Object)); err != nil {
				return err
			}
			namesake := app.DeepCopy()
			namesake.UID = "uid-namesake"
			if err := cl.Create(ctx, namesake); err != nil {
				return err
			}
			return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co", Resource: "apps"}, obj.GetName(), errors.New("the object has been modified"))
		},
	})
	if err := CancelRelease(ctx, cl, app.DeepCopy(), 7, nil, ""); !errors.Is(err, core.ErrServiceReplaced) {
		t.Fatalf("CancelRelease = %v, want the conflict that the service changed", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if _, stamped := canceledReleaseGeneration(&stored); stamped || attempts != 1 {
		t.Fatalf("namesake stamped = %v after %d attempts, want it untouched after one", stamped, attempts)
	}
}

// w8/265: a user's cancel of a release status.activeRevision names is too
// late, and stamps nothing. The operator writes that status while a rollout
// switches, so a write racing the stamp makes the patch lose its lock; the
// retry re-reads and refuses. The suspend's own cancel (CancelRelease) is
// unchanged.
func TestUserCancelOfAServingReleaseStampsNothing(t *testing.T) {
	ctx := context.Background()
	app := func(active string) *appv1alpha1.App {
		return &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web",
				Annotations: map[string]string{appv1alpha1.AnnotationReleaseGeneration: "7"}},
			Spec:   appv1alpha1.AppSpec{Image: "registry.example/web:7"},
			Status: appv1alpha1.AppStatus{ReleaseGeneration: 7, ActiveRevision: active},
		}
	}
	stamp := func(cl client.Client) string {
		t.Helper()
		var stored appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKey{Namespace: "tea-a", Name: "web"}, &stored); err != nil {
			t.Fatal(err)
		}
		return stored.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration]
	}

	t.Run("already serving", func(t *testing.T) {
		cl := cancelTestClient(t, app("rev-7"), interceptor.Funcs{})
		if err := CancelUnservedRelease(ctx, cl, app("rev-7"), 7, nil, "bex-build"); !errors.Is(err, ErrReleaseServes) {
			t.Fatalf("cancel = %v, want ErrReleaseServes", err)
		}
		if got := stamp(cl); got != "" {
			t.Fatalf("stamped %q", got)
		}
		// The operator records the revision as the rollout settles, so the
		// reconciler the 409 kicks closes the row live.
		settling := app("rev-7")
		settling.Generation = 7
		settling.Status.Phase = appv1alpha1.PhaseDeploying
		settling.Status.Conditions = []metav1.Condition{{Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
			Reason: appv1alpha1.ReasonRolloutSettling, ObservedGeneration: 7}}
		if got := observedDeployStatus(Deploy{Generation: 7, Status: DeployUpdateInProgress}, settling, false); got != DeployLive {
			t.Fatalf("the refused row reads %q, want live", got)
		}
		if err := CancelRelease(ctx, cl, app("rev-7"), 7, nil, "bex-build"); err != nil || stamp(cl) != "7" {
			t.Fatalf("the suspend's cancel = %v, stamp %q; want it stamped as before", err, stamp(cl))
		}
	})

	t.Run("switches while the stamp is in flight", func(t *testing.T) {
		raced := false
		cl := cancelTestClient(t, app("rev-6"), interceptor.Funcs{
			Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
				if !raced {
					raced = true
					var live appv1alpha1.App
					if err := c.Get(ctx, client.ObjectKeyFromObject(obj), &live); err != nil {
						return err
					}
					live.Status.ActiveRevision = "rev-7"
					if err := c.Update(ctx, &live); err != nil {
						return err
					}
				}
				return c.Patch(ctx, obj, patch, opts...)
			},
		})
		if err := CancelUnservedRelease(ctx, cl, app("rev-6"), 7, nil, "bex-build"); !errors.Is(err, ErrReleaseServes) {
			t.Fatalf("cancel = %v, want ErrReleaseServes after the retry", err)
		}
		if got := stamp(cl); got != "" {
			t.Fatalf("stamped %q", got)
		}
	})

	// A retry of a cancel whose stamp landed but whose row write failed keeps
	// its answer: the operator settles the stamped release canceled.
	t.Run("its own stamp in place", func(t *testing.T) {
		stamped := app("rev-7")
		stamped.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration] = "7"
		cl := cancelTestClient(t, stamped.DeepCopy(), interceptor.Funcs{})
		if err := CancelUnservedRelease(ctx, cl, stamped, 7, nil, "bex-build"); err != nil {
			t.Fatalf("retried cancel = %v, want it to stand", err)
		}
	})

	t.Run("not serving yet", func(t *testing.T) {
		cl := cancelTestClient(t, app("rev-6"), interceptor.Funcs{})
		if err := CancelUnservedRelease(ctx, cl, app("rev-6"), 7, nil, "bex-build"); err != nil || stamp(cl) != "7" {
			t.Fatalf("cancel = %v, stamp %q; want 7", err, stamp(cl))
		}
	})
}
