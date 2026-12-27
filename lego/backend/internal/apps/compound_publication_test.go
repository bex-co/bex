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

package apps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// appWrites observes what the operator would: every App state the API server
// actually stores, in order. Dry-runs store nothing and are not recorded.
type appWrites struct {
	mu     sync.Mutex
	stored []appv1alpha1.App
	// beforePatch, when set, runs ahead of each real App patch — a racing
	// writer the test controls.
	beforePatch func(ctx context.Context, cl client.WithWatch) error
}

func observeAppWrites(svc *Service, inner client.Client) *appWrites {
	w := &appWrites{}
	record := func(ctx context.Context, cl client.WithWatch, obj client.Object) {
		a, ok := obj.(*appv1alpha1.App)
		if !ok {
			return
		}
		var stored appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(a), &stored); err == nil {
			w.mu.Lock()
			w.stored = append(w.stored, stored)
			w.mu.Unlock()
		}
	}
	svc.Client = interceptor.NewClient(inner.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			var po client.PatchOptions
			po.ApplyOptions(opts)
			if _, ok := obj.(*appv1alpha1.App); ok && len(po.DryRun) == 0 && w.beforePatch != nil {
				if err := w.beforePatch(ctx, cl); err != nil {
					return err
				}
			}
			if err := cl.Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			if len(po.DryRun) == 0 {
				record(ctx, cl, obj)
			}
			return nil
		},
		Update: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			var uo client.UpdateOptions
			uo.ApplyOptions(opts)
			if err := cl.Update(ctx, obj, opts...); err != nil {
				return err
			}
			if len(uo.DryRun) == 0 {
				record(ctx, cl, obj)
			}
			return nil
		},
	})
	return w
}

func (w *appWrites) states() []appv1alpha1.App {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]appv1alpha1.App(nil), w.stored...)
}

// specChanges is the stored states that moved the spec — the ones the operator
// can release. A metadata-only write (a touch, the pending-source marker) is
// not one of them.
func (w *appWrites) specChanges(from *appv1alpha1.App) []appv1alpha1.App {
	var changed []appv1alpha1.App
	prev := from.Spec
	for _, a := range w.states() {
		if !apiequality.Semantic.DeepEqual(prev, a.Spec) {
			changed = append(changed, a)
		}
		prev = a.Spec
	}
	return changed
}

// preDeployApp is a managed web service with a health check and a pre-deploy
// command — the fixture the w8/m56 live repro created.
func preDeployApp() *appv1alpha1.App {
	a := managedRepoApp("web")
	a.Spec.HealthCheckPath = "/healthz"
	a.Spec.PreDeployCommand = "printf marker-old"
	return a
}

// TestCompoundClearNeverStoresTheRemovedCommandBesideTheOtherChange is w8/m56:
// `services update --pre-deploy-command ” --health-check-path ”` stored
// "health cleared, old pre-deploy command" first, the operator released it,
// and the release ran the command the same request removed. Every App state
// the API server stores must be the complete requested configuration.
func TestCompoundClearNeverStoresTheRemovedCommandBesideTheOtherChange(t *testing.T) {
	st := &recordingStore{}
	svc, cl := newService(st, preDeployApp())
	writes := observeAppWrites(svc, cl)
	empty := ""
	if _, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{
		HealthCheckPath: &empty, PreDeployCommand: &empty,
	}); err != nil {
		t.Fatalf("ApplyServicePatch: %v", err)
	}
	stored := writes.specChanges(preDeployApp())
	for i, a := range stored {
		if a.Spec.PreDeployCommand != "" || a.Spec.HealthCheckPath != "" {
			t.Errorf("stored state %d: health=%q preDeploy=%q — a partial configuration the operator can release",
				i, a.Spec.HealthCheckPath, a.Spec.PreDeployCommand)
		}
	}
	if len(stored) != 1 {
		t.Fatalf("the patch stored %d spec changes, want exactly 1", len(stored))
	}
	// Render's Update Service saves only (w8/m135): the change is held for
	// the next deploy under the generation the publish produced.
	assertHeldForNextDeploy(t, &stored[0], "5")
	if len(st.deployCalls) != 0 {
		t.Fatalf("deploy rows = %+v, want none: a settings PATCH deploys nothing", st.deployCalls)
	}
}

// assertHeldForNextDeploy checks a stored App holds its release change for
// the next deploy at pending, without stamping a release of its own.
func assertHeldForNextDeploy(t *testing.T, a *appv1alpha1.App, pending string) {
	t.Helper()
	if got := a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; got != pending {
		t.Errorf("pending generation = %q, want %s: the change waits for the next deploy", got, pending)
	}
	if got, ok := a.Annotations[appv1alpha1.AnnotationReleaseGeneration]; ok {
		t.Errorf("release generation = %q, want none: a save-only change stamps no release", got)
	}
}

// TestSingleFieldClearKeepsTheOtherSetting is the control the live repro ran:
// clearing only the pre-deploy command leaves the health check alone.
func TestSingleFieldClearKeepsTheOtherSetting(t *testing.T) {
	svc, cl := newService(&recordingStore{}, preDeployApp())
	writes := observeAppWrites(svc, cl)
	empty := ""
	if _, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{PreDeployCommand: &empty}); err != nil {
		t.Fatalf("ApplyServicePatch: %v", err)
	}
	stored := writes.specChanges(preDeployApp())
	if len(stored) != 1 || stored[0].Spec.PreDeployCommand != "" || stored[0].Spec.HealthCheckPath != "/healthz" {
		t.Fatalf("stored states = %+v, want one with the command cleared and /healthz kept", stored)
	}
}

// TestWideCompoundPatchIsOneAppWrite: every row the web service accepts writes
// through the stage — a setter that reached the API server directly would
// publish its own partial configuration again.
func TestWideCompoundPatchIsOneAppWrite(t *testing.T) {
	st := &recordingStore{}
	seed := func() *appv1alpha1.App {
		a := preDeployApp()
		a.Spec.Port = 9000 // stored before w1/m1203; the patch clears it
		return a
	}
	svc, cl := newService(st, seed())
	writes := observeAppWrites(svc, cl)
	display, root, health, pre := "Web", "services/api", "/livez", "printf marker-new"
	build, start, notify := "go build -o app ./cmd", "./app --serve", "notify"
	delay, port := int32(45), int32(0)
	autoDeploy := false
	allow := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "office"}}
	view, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{
		DisplayName: &display, MaxShutdownDelaySeconds: &delay, RootDir: &root, AutoDeploy: &autoDeploy,
		HealthCheckPath: &health, PreDeployCommand: &pre, BuildCommand: &build, StartCommand: &start,
		Port: &port, NotifyOnFail: &notify, IPAllowList: &allow,
	})
	if err != nil {
		t.Fatalf("ApplyServicePatch: %v", err)
	}
	stored := writes.specChanges(seed())
	if len(stored) != 1 {
		t.Fatalf("an eleven-field patch stored %d spec changes, want exactly 1", len(stored))
	}
	got := stored[0].Spec
	if got.DisplayName != display || got.RootDir != root || got.AutoDeploy || got.HealthCheckPath != health ||
		got.PreDeployCommand != pre || got.BuildCommand != build || got.StartCommand != start || got.Port != appv1alpha1.DefaultPort ||
		got.MaxShutdownDelaySeconds == nil || *got.MaxShutdownDelaySeconds != delay || len(got.IPAllowListEntries) != 1 {
		t.Fatalf("published spec = %+v, want every requested field", got)
	}
	assertHeldForNextDeploy(t, &stored[0], "5")
	if len(st.deployCalls) != 0 {
		t.Fatalf("deploy rows = %d, want none: a settings PATCH deploys nothing", len(st.deployCalls))
	}
	if view.HealthCheckPath != health || view.StartCommand != start {
		t.Errorf("answered view = health %q start %q, want the published configuration", view.HealthCheckPath, view.StartCommand)
	}
}

// TestCompoundPatchRebasesOnALostRace: a writer that lands between the read and
// the publish keeps its change, the request keeps its own, and the release
// stamp and history row name the generation the publish actually produced.
func TestCompoundPatchRebasesOnALostRace(t *testing.T) {
	st := &recordingStore{}
	svc, cl := newService(st, preDeployApp())
	writes := observeAppWrites(svc, cl)
	raced := false
	writes.beforePatch = func(ctx context.Context, inner client.WithWatch) error {
		if raced {
			return nil
		}
		raced = true
		var live appv1alpha1.App
		if err := inner.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &live); err != nil {
			return err
		}
		base := client.MergeFrom(live.DeepCopy())
		live.Spec.Replicas = 3
		live.Generation = 7 // what a real API server's intervening writes leave
		return inner.Patch(ctx, &live, base)
	}
	empty := ""
	if _, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{
		HealthCheckPath: &empty, PreDeployCommand: &empty,
	}); err != nil {
		t.Fatalf("ApplyServicePatch: %v", err)
	}
	final := getApp(t, cl, "web")
	if final.Spec.Replicas != 3 || final.Spec.HealthCheckPath != "" || final.Spec.PreDeployCommand != "" {
		t.Fatalf("final spec = %+v, want the racing scale kept and both settings cleared", final.Spec)
	}
	assertHeldForNextDeploy(t, final, strconv.Itoa(8))
	if len(st.deployCalls) != 0 {
		t.Fatalf("deploy rows = %+v, want none", st.deployCalls)
	}
}

// TestCompoundPatchWithPlanHoldsEveryChange: a plan change is saved for the
// next deploy like every other field (w6/m609; render.com/docs/compute-plans:
// "The Update service endpoint does not trigger a new deploy"), so a PATCH
// that carries it with another setting publishes both as one held change and
// opens no deploy.
func TestCompoundPatchWithPlanHoldsEveryChange(t *testing.T) {
	st := &recordingStore{}
	svc, cl := newService(st, preDeployApp())
	writes := observeAppWrites(svc, cl)
	plan, health := "standard", "/livez"
	if _, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{Plan: &plan, HealthCheckPath: &health}); err != nil {
		t.Fatalf("ApplyServicePatch: %v", err)
	}
	stored := writes.specChanges(preDeployApp())
	if len(stored) != 1 || stored[0].Spec.HealthCheckPath != health || stored[0].Spec.Tier != plan {
		t.Fatalf("stored spec changes = %+v, want one carrying the plan and the health path", stored)
	}
	assertHeldForNextDeploy(t, &stored[0], "5")
	if len(st.deployCalls) != 0 {
		t.Fatalf("deploy rows = %+v, want none: a plan PATCH deploys nothing", st.deployCalls)
	}
	if len(st.tierCalls) != 1 || st.tierCalls[0].tier != plan {
		t.Errorf("store plan writes = %v, want the saved %s", st.tierCalls, plan)
	}
}

// TestCompoundPatchRacedBySuspendIsHeld: a suspend that lands between the
// staged setters and the publish must hold the change for the next deploy.
// Stamping the release with no row would let Resume roll it unrecorded
// (w4/m234, w5/m114).
func TestCompoundPatchRacedBySuspendIsHeld(t *testing.T) {
	st := &recordingStore{}
	app := preDeployApp()
	svc, cl := newService(st, app)
	writes := observeAppWrites(svc, cl)
	raced := false
	writes.beforePatch = func(ctx context.Context, inner client.WithWatch) error {
		if raced {
			return nil
		}
		raced = true
		var live appv1alpha1.App
		if err := inner.Get(ctx, client.ObjectKey{Namespace: "default", Name: "web"}, &live); err != nil {
			return err
		}
		base := client.MergeFrom(live.DeepCopy())
		live.Spec.Suspended = true
		live.Generation = 7
		return inner.Patch(ctx, &live, base)
	}
	empty := ""
	if _, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{
		HealthCheckPath: &empty, PreDeployCommand: &empty,
	}); err != nil {
		t.Fatalf("ApplyServicePatch: %v", err)
	}
	final := getApp(t, cl, "web")
	if !final.Spec.Suspended || final.Spec.HealthCheckPath != "" || final.Spec.PreDeployCommand != "" {
		t.Fatalf("final spec = %+v, want suspended with both settings cleared", final.Spec)
	}
	if got, want := final.Annotations[appv1alpha1.AnnotationReleaseGeneration], app.Annotations[appv1alpha1.AnnotationReleaseGeneration]; got != want {
		t.Errorf("release generation = %q, want the prior %q: nothing deploys while suspended", got, want)
	}
	if got := final.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; got != "8" {
		t.Errorf("pending generation = %q, want 8: the change waits for the next deploy", got)
	}
	if len(st.deployCalls) != 0 {
		t.Fatalf("deploy rows = %+v, want none for a suspended service", st.deployCalls)
	}
}

// TestCompoundPatchStopsAfterRepeatedConflicts: a publish that keeps losing
// answers a retryable conflict rather than overwriting the winner.
func TestCompoundPatchStopsAfterRepeatedConflicts(t *testing.T) {
	st := &recordingStore{}
	svc, cl := newService(st, preDeployApp())
	writes := observeAppWrites(svc, cl)
	writes.beforePatch = func(context.Context, client.WithWatch) error {
		return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co", Resource: "apps"}, "web", nil)
	}
	empty := ""
	_, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{
		HealthCheckPath: &empty, PreDeployCommand: &empty,
	})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("err = %v, want core.ErrConflict", err)
	}
	if a := getApp(t, cl, "web"); a.Spec.PreDeployCommand == "" || a.Spec.HealthCheckPath == "" {
		t.Fatalf("a refused publish changed the service: %+v", a.Spec)
	}
	if len(st.deployCalls) != 0 {
		t.Fatalf("a refused publish filed %d deploy rows for a release that never rolled", len(st.deployCalls))
	}
}

// TestSaveOnlySourceInACompoundPatchStaysDeferred: Update Source is saved for
// the next deploy (Render's contract); publishing it with an operational field
// in one write must not turn it into a rollout.
func TestSaveOnlySourceInACompoundPatchStaysDeferred(t *testing.T) {
	st := &recordingStore{}
	svc, cl := newService(st, preDeployApp())
	writes := observeAppWrites(svc, cl)
	branch, autoDeploy := "release", false
	if _, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{Branch: &branch, AutoDeploy: &autoDeploy}); err != nil {
		t.Fatalf("ApplyServicePatch: %v", err)
	}
	// The pending-source marker lands first, on its own: it must be durable
	// before the store's source row, which the projector may project at any
	// moment. It changes no spec.
	all := writes.states()
	if len(all) == 0 || all[0].Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" || all[0].Spec.Branch != "main" {
		t.Fatalf("first stored state = %+v, want the pending-source marker on the unchanged spec", all)
	}
	stored := writes.specChanges(preDeployApp())
	if len(stored) != 1 || stored[0].Spec.Branch != branch || stored[0].Spec.AutoDeploy {
		t.Fatalf("stored spec changes = %d, want one carrying the new branch and auto-deploy off", len(stored))
	}
	if got := stored[0].Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; got != "5" {
		t.Errorf("pending source generation = %q, want 5", got)
	}
	if _, ok := stored[0].Annotations[appv1alpha1.AnnotationReleaseGeneration]; ok {
		t.Errorf("a save-only source update stamped a release generation")
	}
	if len(st.deployCalls) != 0 {
		t.Fatalf("a save-only source patch opened %d deploy rows, want none", len(st.deployCalls))
	}
}

// heldSave is one path that saves a change for the next deploy.
type heldSave struct {
	// writes is how many App writes it makes: a source save marks the App
	// before its row and then writes the change, any other held save publishes
	// once.
	writes int
	// sameSource says it keeps the commit and clone token of the source it
	// finds: the same repository under its new URL.
	sameSource bool
	// start prepares the save on an App at generation 4 with release 4
	// requested, adopted being the release the operator runs.
	start func(t *testing.T, adopted int64) (svc *Service, key client.ObjectKey, save func() error)
}

// heldSaves are the paths that save a source, and a held setting beside them.
func heldSaves() map[string]heldSave {
	branch, repo, image, autoDeploy, health := "release", "https://github.com/bex-co/other.git", "nginx:1.27", false, "/livez"
	atRelease4 := func(a *appv1alpha1.App, adopted int64) *appv1alpha1.App {
		a.Generation = 4
		resourcemeta.StampRelease(a, 4, time.Now())
		a.Status.ReleaseGeneration = adopted
		return a
	}
	service := func(writes int, save func(svc *Service, a *appv1alpha1.App) error) heldSave {
		return heldSave{writes: writes, start: func(t *testing.T, adopted int64) (*Service, client.ObjectKey, func() error) {
			app := atRelease4(preDeployApp(), adopted)
			app.Spec.DisplayName = "Old name"
			svc, cl := newService(&recordingStore{}, app)
			a := getApp(t, cl, "web")
			return svc, client.ObjectKeyFromObject(a), func() error { return save(svc, a) }
		}}
	}
	patch := func(writes int, p ServicePatch) heldSave {
		return service(writes, func(svc *Service, _ *appv1alpha1.App) error {
			_, err := svc.ApplyServicePatch(context.Background(), "web", p)
			return err
		})
	}
	source := func(p sourcePatch) heldSave {
		return service(2, func(svc *Service, _ *appv1alpha1.App) error {
			_, err := svc.SetSourceAndRegistryCredential(context.Background(), "web", p)
			return err
		})
	}
	moved := service(2, func(svc *Service, a *appv1alpha1.App) error {
		ids := newRepoIDStore(map[string]repoIDRow{"srv-test": {repo: a.Spec.Repo, id: 7}})
		return svc.moveAppRepo(context.Background(), ids, a, "srv-test", 7, "https://github.com/bex-co/renamed")
	})
	moved.sameSource = true
	// besideBuildSource saves on a build source (carrier) or on a service
	// beside it, whichever onCarrier names.
	besideBuildSource := func(onCarrier bool, save func(ctx context.Context, svc *Service, carrierID, serviceID string) error) heldSave {
		return heldSave{writes: 2, start: func(t *testing.T, adopted int64) (*Service, client.ObjectKey, func() error) {
			svc, _, ctx := newBuildSourceService(t)
			carrier, err := svc.CreateBuildSource(ctx, monorepoSource)
			if err != nil {
				t.Fatal(err)
			}
			web, err := svc.Create(ctx, CreateRequest{OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService,
				Repo: "https://github.com/acme/web", Branch: "main", Runtime: "docker"})
			if err != nil {
				t.Fatal(err)
			}
			var list appv1alpha1.AppList
			if err := svc.Client.List(ctx, &list); err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(list.Items, func(a appv1alpha1.App) bool { return core.IsBuildSource(&a) == onCarrier })
			if err := svc.Client.Update(ctx, atRelease4(&list.Items[i], adopted)); err != nil {
				t.Fatal(err)
			}
			return svc, client.ObjectKeyFromObject(&list.Items[i]), func() error { return save(ctx, svc, carrier.ID, web.ID) }
		}}
	}
	updateBuildSource := func(git BuildSourceGitPatch) heldSave {
		return besideBuildSource(true, func(ctx context.Context, svc *Service, carrierID, _ string) error {
			_, err := svc.UpdateBuildSource(ctx, carrierID, UpdateBuildSourceRequest{Git: &git})
			return err
		})
	}
	return map[string]heldSave{
		"PATCH, source alone":               patch(2, ServicePatch{Branch: &branch}),
		"PATCH, source and auto-deploy":     patch(2, ServicePatch{Branch: &branch, AutoDeploy: &autoDeploy}),
		"PATCH, source and a held setting":  patch(2, ServicePatch{Branch: &branch, HealthCheckPath: &health}),
		"PATCH, display name, then source":  patch(2, ServicePatch{DisplayName: new("Web"), Branch: &branch}),
		"PATCH, display name, held setting": patch(1, ServicePatch{DisplayName: new("Web"), HealthCheckPath: &health}),
		"setBranch":                         source(sourcePatch{Branch: &branch}),
		"setRepo":                           source(sourcePatch{Repo: &repo, Branch: &branch}),
		"setImage":                          source(sourcePatch{Image: &image}),
		"repository moved on GitHub":        moved,
		"build source's branch":             updateBuildSource(BuildSourceGitPatch{Branch: &branch}),
		"build source's build command":      updateBuildSource(BuildSourceGitPatch{BuildCommand: new("make")}),
		"build source linked": besideBuildSource(false, func(ctx context.Context, svc *Service, carrierID, serviceID string) error {
			_, err := svc.LinkBuildSource(ctx, serviceID, carrierID, new("npm start"), false)
			return err
		}),
	}
}

// TestSourcePatchDecidesItsHoldAgainstTheLiveApp is w34-routine/508 and
// w36/018: a source save writes its pending marker straight to the App, ahead
// of the row and then the change. A write that lands before the marker, or
// between it and the change, must not leave the marker naming a generation the
// App already reached: a deploy requested there would run the saved source
// instead of the spec it was requested with. The record of that deploy is
// decided against the live App too. Every path that saves a source holds to it.
func TestSourcePatchDecidesItsHoldAgainstTheLiveApp(t *testing.T) {
	races := map[string]struct {
		adopted  int64 // the release the operator adopted before the save; 4 is requested
		race     func(live *appv1alpha1.App)
		pending  string
		recorded int64 // the release the record is for; 0 for no record
	}{
		"no race, deploy ahead unadopted": {adopted: 3, race: func(*appv1alpha1.App) {}, pending: "5", recorded: 4},
		"a deploy requested": {adopted: 4, race: func(live *appv1alpha1.App) {
			live.Generation = 5
			live.Spec.RestartedAt = "2026-12-05T18:30:00Z"
			live.Spec.BuildCommit, live.Spec.CloneSecret = "the-old-branch-tip", "bex-clone-web"
			live.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "5"
		}, pending: "6", recorded: 5},
		"the deploy ahead adopted": {adopted: 3, race: func(live *appv1alpha1.App) {
			live.Status.ReleaseGeneration = 4
		}, pending: "5"},
		"the service suspended": {adopted: 3, race: func(live *appv1alpha1.App) {
			live.Generation = 5
			live.Spec.Suspended = true
		}, pending: "6"},
		// A Resume's deploy rolls out while the App still reads suspended
		// (w5/m773), so it is one the save waits behind (w36/030).
		"the service suspended and a Resume's deploy requested": {adopted: 4, race: func(live *appv1alpha1.App) {
			live.Generation = 6
			live.Spec.Suspended = true
			live.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "6"
			live.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = "6"
		}, pending: "7", recorded: 6},
	}
	for saveName, path := range heldSaves() {
		for raceName, tc := range races {
			for write := 1; write <= path.writes; write++ {
				t.Run(fmt.Sprintf("%s/%s/before write %d", saveName, raceName, write), func(t *testing.T) {
					svc, key, save := path.start(t, tc.adopted)
					cl := svc.Client
					var before, requested, final appv1alpha1.App
					if err := cl.Get(context.Background(), key, &before); err != nil {
						t.Fatal(err)
					}
					writes := observeAppWrites(svc, cl)
					n := 0
					writes.beforePatch = func(ctx context.Context, inner client.WithWatch) error {
						if n++; n != write {
							return nil
						}
						if err := inner.Get(ctx, key, &requested); err != nil {
							return err
						}
						tc.race(&requested)
						return inner.Update(ctx, requested.DeepCopy())
					}
					if err := save(); err != nil {
						t.Fatal(err)
					}
					if n < path.writes {
						t.Fatalf("the save made %d App writes, want at least %d", n, path.writes)
					}
					if err := cl.Get(context.Background(), key, &final); err != nil {
						t.Fatal(err)
					}
					if !appv1alpha1.SpecRollsRelease(before.Spec, final.Spec) {
						t.Fatalf("spec = %+v, want the saved change on it", final.Spec)
					}
					newRepo := !path.sameSource && final.Spec.Repo != before.Spec.Repo
					if newRepo && final.Spec.CloneSecret != "" {
						t.Errorf("the saved repository keeps clone Secret %q, minted for the one it left", final.Spec.CloneSecret)
					}
					if (newRepo || final.Spec.Branch != before.Spec.Branch) && final.Spec.BuildCommit != "" {
						t.Errorf("the saved source keeps commit %q, pinned for the source it left", final.Spec.BuildCommit)
					}
					if got := final.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; got != tc.pending {
						t.Errorf("pending generation = %q, want %s: the change waits for the next deploy", got, tc.pending)
					}
					rec, err := appv1alpha1.RequestedReleaseOf(&final)
					if err != nil {
						t.Fatal(err)
					}
					if tc.recorded == 0 {
						if rec != nil {
							t.Fatalf("record %+v, want none: no deploy ahead is waiting to run", rec)
						}
						return
					}
					if rec == nil || rec.Generation != tc.recorded || !apiequality.Semantic.DeepEqual(rec.Spec, requested.Spec) {
						t.Fatalf("record %+v; want release %d with the spec it was requested with %+v", rec, tc.recorded, requested.Spec)
					}
				})
			}
		}
	}
}

// A projector resync between a source save's row and its App write copies the
// row's source fields, and only those, onto the App (w36/018). The save still
// lands whole: what a switch to a prebuilt image drops and keeps follows from
// the source the save read, not from the half the resync wrote. The deploy the
// resync held keeps its record.
func TestASourceSaveLandsWholeOverAResyncThatCopiedItsRow(t *testing.T) {
	image := "nginx:1.27"
	for name, deployed := range map[string]bool{"a resync alone": false, "a deploy, then a resync": true} {
		t.Run(name, func(t *testing.T) {
			app := preDeployApp()
			app.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "4"}
			app.Status.ReleaseGeneration = 4
			app.Spec.CloneSecret, app.Spec.BuildCommit = "bex-clone-web", "main-tip"
			svc, cl := newService(&recordingStore{}, app)
			writes := observeAppWrites(svc, cl)
			requested := *app.Spec.DeepCopy()
			n, pending := 0, "6"
			writes.beforePatch = func(ctx context.Context, inner client.WithWatch) error {
				if n++; n != 2 {
					return nil
				}
				live := getApp(t, inner, "web")
				if deployed {
					pending = "7"
					live.Generation = 5
					live.Spec.RestartedAt = "2026-12-05T18:30:00Z"
					live.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "5"
					requested = *live.Spec.DeepCopy()
				}
				// As the store's Reconciler does (holdCopiedSource).
				live.Spec.Repo, live.Spec.Image = "", image
				if deployed {
					if err := core.HoldForNextDeploy(live, requested); err != nil {
						return err
					}
				}
				live.Generation++
				return inner.Update(ctx, live)
			}
			if _, err := svc.SetSourceAndRegistryCredential(context.Background(), "web", sourcePatch{Image: &image}); err != nil {
				t.Fatal(err)
			}
			final := getApp(t, cl, "web")
			if final.Spec.Image != image || final.Spec.Repo != "" || final.Spec.BuildCommand != "" || final.Spec.StartCommand != "" ||
				final.Spec.CloneSecret != "" || final.Spec.BuildCommit != "" {
				t.Fatalf("spec = %+v, want the image with nothing of the repository's build", final.Spec)
			}
			if kept := switchBackCommands(final); kept != (nativeCommands{build: "go build -o app .", start: "./app"}) {
				t.Fatalf("kept commands = %+v, want the build's own for a switch back", kept)
			}
			if got := final.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; got != pending {
				t.Fatalf("pending generation = %q, want %s", got, pending)
			}
			rec, err := appv1alpha1.RequestedReleaseOf(final)
			if err != nil {
				t.Fatal(err)
			}
			if !deployed {
				if rec != nil {
					t.Fatalf("record %+v, want none", rec)
				}
				return
			}
			if rec == nil || rec.Generation != 5 || !apiequality.Semantic.DeepEqual(rec.Spec, requested) {
				t.Fatalf("record %+v; want release 5 with the spec it was requested with", rec)
			}
		})
	}
}

// TestEveryRowWritesThroughTheStage covers the rows the eleven-field patch
// cannot carry on one service: each case is a compound patch for the kind that
// accepts it, and each must store exactly one App state.
func TestEveryRowWritesThroughTheStage(t *testing.T) {
	str := func(v string) *string { return &v }
	i32 := func(v int32) *int32 { return &v }
	cron := func() *appv1alpha1.App {
		a := managedRepoApp("web")
		a.Spec.Type = appv1alpha1.TypeCronJob
		a.Spec.Schedule = "0 * * * *"
		a.Spec.Command = "./job"
		a.Spec.Replicas = 0
		return a
	}
	static := func() *appv1alpha1.App {
		a := managedRepoApp("web")
		a.Spec.Type = appv1alpha1.TypeStaticSite
		a.Spec.Replicas = 0
		a.Spec.PublishPath = "dist"
		return a
	}
	cases := []struct {
		name  string
		app   *appv1alpha1.App
		patch ServicePatch
	}{
		{"plan, maintenance, autoscaling, subdomain, filter, notifications", preDeployApp(), ServicePatch{
			Plan: str("standard"), MaintenanceMode: &MaintenanceModeView{Enabled: true},
			Autoscaling:           &SetAutoscalingRequest{MinInstances: 1, MaxInstances: 3, TargetCPUPercent: i32(70)},
			RenderSubdomainPolicy: str("enabled"), BuildFilter: &BuildFilterView{Paths: []string{"src/**"}},
			NotificationsToSend: str("all"), HealthCheckPath: str(""), PreDeployCommand: str(""),
		}},
		{"source with build settings", func() *appv1alpha1.App {
			a := preDeployApp()
			a.Spec.Runtime = "docker"
			return a
		}(), ServicePatch{
			Branch: str("release"), DockerfilePath: str("./Dockerfile"), PreDeployCommand: str(""),
		}},
		{"free downgrade disabling maintenance first", func() *appv1alpha1.App {
			a := preDeployApp()
			a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
			a.Spec.Replicas = 1
			a.Spec.IdleTTLSeconds = 600 // a window an older bex stored; the patch clears it
			return a
		}(), ServicePatch{
			MaintenanceBeforeFreeDowngrade: true, PreDeployBeforeFreeDowngrade: true, MaintenanceMode: &MaintenanceModeView{}, Plan: str("free"),
			IdleTTLSeconds: i32(0), PreDeployCommand: str(""),
		}},
		{"cron schedule and command", cron(), ServicePatch{Schedule: str("*/5 * * * *"), Command: str("./job --all"), BuildCommand: str("make")}},
		{"static publish path", static(), ServicePatch{PublishPath: str("public"), BuildCommand: str("npm run build")}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newService(&recordingStore{}, tc.app)
			writes := observeAppWrites(svc, cl)
			if _, err := svc.ApplyServicePatch(context.Background(), "web", tc.patch); err != nil {
				t.Fatalf("ApplyServicePatch: %v", err)
			}
			if n := len(writes.specChanges(tc.app)); n != 1 {
				t.Fatalf("stored %d spec changes, want exactly 1", n)
			}
		})
	}
}

// portFailingStore fails only the port row's store write — an unexpected
// failure past the preflight, partway through the table.
type portFailingStore struct{ *recordingStore }

func (portFailingStore) SetAppPort(context.Context, string, int32, string) error {
	return errors.New("ledger down")
}

// TestFailurePartwayStillPublishesTheRowsBeforeIt: the preflight closes the
// deterministic refusals, not a mid-table store outage. The rows ahead of the
// failure already recorded their effects, so they are published — still as one
// write — and the request answers the failure (w4/123's truthful partial).
func TestFailurePartwayStillPublishesTheRowsBeforeIt(t *testing.T) {
	st := &recordingStore{}
	seed := func() *appv1alpha1.App {
		a := preDeployApp()
		a.Spec.Port = 9000
		return a
	}
	svc, cl := newService(portFailingStore{st}, seed())
	writes := observeAppWrites(svc, cl)
	empty, port := "", int32(0)
	_, err := svc.ApplyServicePatch(context.Background(), "web", ServicePatch{
		HealthCheckPath: &empty, PreDeployCommand: &empty, Port: &port,
	})
	if err == nil {
		t.Fatal("a failed port row answered success")
	}
	stored := writes.specChanges(seed())
	if len(stored) != 1 || stored[0].Spec.HealthCheckPath != "" || stored[0].Spec.PreDeployCommand != "" || stored[0].Spec.Port != 9000 {
		t.Fatalf("stored spec changes = %+v, want one carrying both clears and not the failed port", stored)
	}
	assertHeldForNextDeploy(t, &stored[0], "5")
	if len(st.deployCalls) != 0 {
		t.Fatalf("deploy rows = %d, want none: the published rows are held for the next deploy", len(st.deployCalls))
	}
}

// w4/880: a dashboard save decides again on the App another writer left, so
// what that writer changed stays. A save judged on a copy of the service writes
// only the settings it changes, and a shutdown delay is not kept on a service
// that got a disk meanwhile.
func TestASettingsSaveThatLosesTheRaceKeepsTheWinnersChange(t *testing.T) {
	ptrTo := func(s string) *string { return &s }
	for name, tc := range map[string]struct {
		race func(*appv1alpha1.AppSpec)
		save func(context.Context, *Service) (AppView, error)
		want func(appv1alpha1.AppSpec) bool
		rows int
	}{
		"a root directory with its settings": {
			race: func(s *appv1alpha1.AppSpec) { s.HealthCheckPath = "/ready" },
			save: func(ctx context.Context, svc *Service) (AppView, error) {
				return svc.setRootDirWithSettings(ctx, "web", ServicePatch{RootDir: ptrTo("api"), BuildCommand: ptrTo("make")}, false)
			},
			want: func(s appv1alpha1.AppSpec) bool {
				return s.RootDir == "api" && s.BuildCommand == "make" && s.HealthCheckPath == "/ready"
			},
			rows: 1,
		},
		"a runtime with its commands": {
			race: func(s *appv1alpha1.AppSpec) { s.HealthCheckPath = "/ready" },
			save: func(ctx context.Context, svc *Service) (AppView, error) {
				return svc.SetRuntime(ctx, "web", "python", ptrTo("pip install ."), ptrTo("python app.py"))
			},
			want: func(s appv1alpha1.AppSpec) bool {
				return s.Runtime == "python" && s.StartCommand == "python app.py" && s.HealthCheckPath == "/ready"
			},
			rows: 1,
		},
		"a shutdown delay": {
			race: func(s *appv1alpha1.AppSpec) {
				s.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/data", SizeGB: 1}
			},
			save: func(ctx context.Context, svc *Service) (AppView, error) {
				return svc.SetMaxShutdownDelay(ctx, "web", 60)
			},
			want: func(s appv1alpha1.AppSpec) bool { return s.Disk != nil && s.MaxShutdownDelaySeconds == nil },
		},
	} {
		t.Run(name, func(t *testing.T) {
			app := managedRepoApp("web")
			app.Spec.Runtime, app.Spec.Builder = "node", appv1alpha1.BuilderNative
			app.Spec.BuildCommand, app.Spec.StartCommand = "npm ci", "npm start"
			st := &recordingStore{}
			svc, cl := newService(st, app)
			raced := false
			observeAppWrites(svc, cl).beforePatch = func(ctx context.Context, inner client.WithWatch) error {
				if raced {
					return nil
				}
				raced = true
				live := getApp(t, inner, "web")
				tc.race(&live.Spec)
				return inner.Update(ctx, live)
			}
			if _, err := tc.save(context.Background(), svc); err != nil {
				t.Fatal(err)
			}
			if got := getApp(t, cl, "web").Spec; !raced || !tc.want(got) {
				t.Errorf("stored spec = %+v", got)
			}
			if len(st.deployCalls) != tc.rows {
				t.Errorf("deploy rows = %+v, want %d", st.deployCalls, tc.rows)
			}
		})
	}
}
