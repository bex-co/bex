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

package rollout

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// fakeDeployStore records CreateDeploy arguments and returns a configured prior
// commit from LatestDeployCommit — enough to unit-test Tracker.Open's carry.
// It deliberately reports no deploy history: a store without it is the
// unknown-history case.
type fakeDeployStore struct {
	prior   store.CommitInfo
	created []store.Deploy
	// adopted is each CreateDeploy's store.AdoptedRelease.
	adopted []int64
	// freePlan is each CreateDeploy's store.FreePlanTransition, and plans
	// its store.ReleasePlan.
	freePlan []bool
	plans    []string
	// credentials are each CreateDeploy's store.ReleaseCredential.
	credentials []string
	// updatedProperties are the settings named by each CreateDeploy.
	updatedProperties []string
	// err fails every CreateDeploy.
	err error
}

func (f *fakeDeployStore) LatestDeployCommit(_ context.Context, _ string) (store.CommitInfo, error) {
	return f.prior, nil
}

// racingStore is a fakeDeployStore that also reports open deploys, so Stamp
// sees the wait rule's input while the unknown-history fake keeps its
// contract.
type racingStore struct {
	fakeDeployStore
	open []store.Deploy
}

func (s *racingStore) ListDeploys(_ context.Context, _ string, _ store.DeployFilter) ([]store.Deploy, error) {
	return s.open, nil
}

func (f *fakeDeployStore) CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error) {
	f.adopted = append(f.adopted, store.AdoptedRelease(ctx))
	f.freePlan = append(f.freePlan, store.FreePlanTransition(ctx))
	f.plans = append(f.plans, store.ReleasePlan(ctx))
	f.credentials = append(f.credentials, store.ReleaseCredential(ctx))
	f.updatedProperties = append(f.updatedProperties, store.DeployUpdatedProperty(ctx))
	if f.err != nil {
		return store.Deploy{}, f.err
	}
	d := store.Deploy{
		ID: "dep-recorded", AppID: appID, Trigger: trigger, Image: image, Generation: generation,
		Commit: commit.Hash, CommitMessage: commit.Message, CommitAuthorAt: commit.AuthorAt, BuildID: commit.BuildID, TriggeredBy: triggeredBy,
	}
	f.created = append(f.created, d)
	return d, nil
}

func openConfigChange(t *testing.T, ds *fakeDeployStore) {
	t.Helper()
	tr := &Tracker{Store: ds}
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Generation: 2},
		Spec:       appv1alpha1.AppSpec{Image: "web:v1"},
	}
	tr.Open(context.Background(), Snapshot{appID: "srv-web", generation: 1, rolls: true}, a, store.TriggerConfigChange)
	if len(ds.created) != 1 {
		t.Fatalf("CreateDeploy calls = %d, want 1", len(ds.created))
	}
}

// TestOpenCarriesPriorCommit: a config_change re-roll of a repo-backed release
// must record the same commit id+message(+authorAt) the prior deploy carried.
func TestOpenCarriesPriorCommit(t *testing.T) {
	authorAt := time.Date(2026, 9, 13, 9, 35, 0, 0, time.UTC)
	prior := store.CommitInfo{Hash: "5ef5e18799fa7edbc6477ca3128c78686833b06b", Message: "update", AuthorAt: &authorAt}
	ds := &fakeDeployStore{prior: prior}
	openConfigChange(t, ds)
	got := ds.created[0]
	if got.Commit != prior.Hash || got.CommitMessage != prior.Message {
		t.Fatalf("carried commit = %q/%q, want %q/%q", got.Commit, got.CommitMessage, prior.Hash, prior.Message)
	}
	if got.CommitAuthorAt == nil || !got.CommitAuthorAt.Equal(authorAt) {
		t.Fatalf("carried authorAt = %v, want %v", got.CommitAuthorAt, authorAt)
	}
	if got.Trigger != store.TriggerConfigChange {
		t.Errorf("trigger = %q, want %q", got.Trigger, store.TriggerConfigChange)
	}
}

// linkedStore is a liveStore whose build source recorded builds, by image.
type linkedStore struct {
	liveStore
	builds map[string]store.CommitInfo
}

func (s *linkedStore) LinkedBuild(_ context.Context, _, carrierID, image string) (store.CommitInfo, error) {
	if carrierID != "bds-src" {
		return store.CommitInfo{}, fmt.Errorf("build source %q, want bds-src", carrierID)
	}
	return s.builds[image], nil
}

// w34-routine/640: the row of a linked service's release names the build whose
// image the release runs, never the newest deploy's commit: the live deploy's
// build for an artifact that deploy runs, else the one that made the image the
// release selects, or the link when it selects none.
func TestOpenNamesTheBuildALinkedReleaseShips(t *testing.T) {
	const linkImage, served = "zot/ws/bds-src@sha256:2", "zot/ws/web@sha256:1"
	first := store.CommitInfo{Hash: "aaa", BuildID: "bld-1"}
	second := store.CommitInfo{Hash: "bbb", BuildID: "bld-2"}
	builds := map[string]store.CommitInfo{served: first, linkImage: second}
	for _, tc := range []struct {
		name     string
		selected string
		live     store.Deploy
		builds   map[string]store.CommitInfo
		want     store.CommitInfo
	}{
		{name: "the link's image", live: store.Deploy{ResolvedImage: served, Commit: "aaa", BuildID: "bld-1"}, builds: builds, want: second},
		{name: "the live build, rerun", selected: served, live: store.Deploy{ResolvedImage: served, Commit: "aaa", BuildID: "bld-1"}, want: first},
		{name: "a live image source build, rerun", selected: served, live: store.Deploy{ResolvedImage: served, BuildID: "bld-3"}, builds: builds, want: store.CommitInfo{BuildID: "bld-3"}},
		{name: "a live build its row does not name, rerun", selected: served, live: store.Deploy{ResolvedImage: served, Commit: "aaa"}, builds: builds, want: first},
		{name: "the service's own build from before the link, rerun", selected: served, live: store.Deploy{ResolvedImage: served, Commit: "aaa"}, want: store.CommitInfo{Hash: "aaa"}},
		{name: "an image no build recorded", live: store.Deploy{ResolvedImage: served, Commit: "aaa", BuildID: "bld-1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.live.Status = store.DeployLive
			ds := &linkedStore{liveStore: liveStore{fakeDeployStore: fakeDeployStore{prior: store.CommitInfo{Hash: "newest"}}, live: []store.Deploy{tc.live}}, builds: tc.builds}
			a := imageApp()
			a.Generation, a.Labels[core.LabelTenant] = 6, "tea-1"
			a.Spec.Image, a.Spec.BuildSource = "", &appv1alpha1.BuildSourceLink{Name: "tea-1-bds-src", Image: linkImage}
			if tc.selected != "" {
				a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 6, Image: tc.selected}
			}
			(&Tracker{Store: ds}).Open(context.Background(), Snapshot{appID: "srv-web", generation: 5, rolls: true}, a, store.TriggerConfigChange)
			if len(ds.created) != 1 {
				t.Fatalf("deploy rows = %+v, want one", ds.created)
			}
			if got := (store.CommitInfo{Hash: ds.created[0].Commit, BuildID: ds.created[0].BuildID}); got != tc.want {
				t.Fatalf("the row names %+v, want %+v", got, tc.want)
			}
		})
	}
}

// w8/396: the row a saved change opens names the release the patched App
// reports adopted, so it waits behind a waiting deploy the operator already
// runs rather than replacing it.
func TestOpenNamesTheReleaseTheAppAdopted(t *testing.T) {
	ds := &fakeDeployStore{}
	a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Generation: 4}, Spec: appv1alpha1.AppSpec{Image: "web:v1"}}
	a.Status.ReleaseGeneration = 3
	(&Tracker{Store: ds}).Open(context.Background(), Snapshot{appID: "srv-web", generation: 3, rolls: true}, a, store.TriggerConfigChange)
	if len(ds.adopted) != 1 || ds.adopted[0] != 3 {
		t.Fatalf("adopted releases named = %v, want [3]", ds.adopted)
	}
}

func TestOpenRecordsTheSettingThatCausedTheRelease(t *testing.T) {
	before := appv1alpha1.AppSpec{RootDir: "old", DockerContext: "old/context"}
	for _, tc := range []struct {
		name, trigger, want string
		edit                func(*appv1alpha1.AppSpec)
	}{
		{"compute plan", store.TriggerSettingsChange, "Plan", func(s *appv1alpha1.AppSpec) { s.Tier = "standard" }},
		{"root directory with rebased context", store.TriggerSettingsChange, "Root Directory", func(s *appv1alpha1.AppSpec) {
			s.RootDir, s.DockerContext = "new", "new/context"
		}},
		{"start command", store.TriggerSettingsChange, "Start Command", func(s *appv1alpha1.AppSpec) { s.StartCommand = "npm start" }},
		{"multiple settings", store.TriggerSettingsChange, "Settings", func(s *appv1alpha1.AppSpec) {
			s.BuildCommand, s.StartCommand = "npm ci", "npm start"
		}},
		{"internal setting", store.TriggerSettingsChange, "", func(s *appv1alpha1.AppSpec) { s.ContainerPolicy = "render-v1" }},
		{"environment change", store.TriggerConfigChange, "", func(s *appv1alpha1.AppSpec) { s.EnvFromSecret = "env" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := &fakeDeployStore{}
			a := &appv1alpha1.App{Spec: before}
			tc.edit(&a.Spec)
			(&Tracker{Store: ds}).Open(t.Context(), Snapshot{appID: "srv-web", generation: 1, rolls: true, spec: before}, a, tc.trigger)
			if len(ds.updatedProperties) != 1 || ds.updatedProperties[0] != tc.want {
				t.Fatalf("rollout properties = %q, want [%q]", ds.updatedProperties, tc.want)
			}
		})
	}
}

func TestUpdatedPropertyNamesTheSettingRatherThanItsEffects(t *testing.T) {
	t.Run("Docker cron command", func(t *testing.T) {
		before := appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Image: "test:v1"}
		after := before
		after.Command = "echo hello"
		if property := updatedProperty(before, after); property != "Docker Command" {
			t.Fatalf("updated property = %q, want Docker Command", property)
		}
	})
	t.Run("downgrading to Free clears the pre-deploy command", func(t *testing.T) {
		before := appv1alpha1.AppSpec{Tier: "starter", PreDeployCommand: "./migrate"}
		after := appv1alpha1.AppSpec{Tier: "free"}
		if property := updatedProperty(before, after); property != "Plan" {
			t.Fatalf("updated property = %q, want Plan", property)
		}
	})
}

// w3/105: Open reports the row it opened through WithOpenedDeploy, so a verb
// can hand its caller the deploy to open, and reports nothing for a write that
// opened none: one that does not roll, or a row the store refused.
func TestOpenReportsTheDeployItOpened(t *testing.T) {
	a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Generation: 2}, Spec: appv1alpha1.AppSpec{Image: "web:v1"}}
	cases := []struct {
		name  string
		rolls bool
		err   error
		want  string
	}{
		{"a rolling write", true, nil, "dep-recorded"},
		{"a write that does not roll", false, nil, ""},
		{"a row the store refused", true, errors.New("control plane unavailable"), ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, opened := WithOpenedDeploy(context.Background())
			(&Tracker{Store: &fakeDeployStore{err: tc.err}}).Open(ctx, Snapshot{appID: "srv-web", generation: 1, rolls: tc.rolls}, a, store.TriggerSettingsChange)
			if got := opened(); got != tc.want {
				t.Fatalf("opened deploy = %q, want %q", got, tc.want)
			}
		})
	}
}

// w1/m659: a write that moves a service from a paid plan to the free one opens
// the deploy Render's deploy page notes as "Updated to a free compute plan";
// no other write does. Since w5/m930 the move is judged from the plan the
// instances run (App.RunningTier) to the plan the release runs, not between
// two saved plans: a plan saved for the next deploy (w6/m609) moved nothing.
func TestOpenMarksAMoveToTheFreePlan(t *testing.T) {
	for _, tc := range []struct {
		name, running, before, after string
		want                         bool
	}{
		{"paid to free", "starter", "starter", "free", true},
		{"paid to the empty free tier", "standard", "standard", "", true},
		{"free to paid", "free", "free", "starter", false},
		{"paid to paid", "starter", "starter", "standard", false},
		{"free stays free", "free", "free", "free", false},
		// w34-routine/392: Starter saved on a Free service, then Free again.
		{"a Free service back onto Free from a saved Starter", "free", "starter", "free", false},
		// Free saved on a Starter service; another setting's deploy applies it.
		{"a Starter service onto a saved Free", "starter", "free", "free", true},
		// Nothing ran yet: the running plan is the saved one.
		{"before any plan served", "", "starter", "free", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := &fakeDeployStore{}
			a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Generation: 2}, Spec: appv1alpha1.AppSpec{Image: "web:v1", Tier: tc.after},
				Status: appv1alpha1.AppStatus{ServedTier: tc.running}}
			before := Snapshot{appID: "srv-web", generation: 1, rolls: true, spec: appv1alpha1.AppSpec{Image: "web:v1", Tier: tc.before}}
			(&Tracker{Store: ds}).Open(context.Background(), before, a, store.TriggerSettingsChange)
			if len(ds.freePlan) != 1 || ds.freePlan[0] != tc.want {
				t.Fatalf("free plan moves marked = %v, want [%v]", ds.freePlan, tc.want)
			}
			if len(ds.plans) != 1 || ds.plans[0] != tc.after {
				t.Fatalf("release plans recorded = %q, want [%q]", ds.plans, tc.after)
			}
		})
	}
}

// A settings deploy pulls with the saved registry credential and names it,
// although the App still holds the Restart it was last deployed by, whose
// release pulled with an earlier one (w27/007).
func TestOpenNamesTheSavedCredentialAfterARestart(t *testing.T) {
	ds := &fakeDeployStore{}
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Generation: 6},
		Spec: appv1alpha1.AppSpec{Image: "acme/web:1", RegistryCredentialID: new("rgc-saved"), ReleaseConfig: &appv1alpha1.ReleaseConfigReference{
			Generation: 5, SourceGeneration: 4, Image: "acme/web:1", Registry: &appv1alpha1.ReleaseRegistryBinding{CredentialID: "rgc-earlier", PullSecret: "web-registry-pull-rgc-earlier"}}},
		Status: appv1alpha1.AppStatus{ReleaseGeneration: 5, SelectedReleaseGeneration: 5},
	}
	(&Tracker{Store: ds}).Open(context.Background(), Snapshot{appID: "srv-web", generation: 5, rolls: true}, a, store.TriggerSettingsChange)
	if !slices.Equal(ds.credentials, []string{"rgc-saved"}) {
		t.Fatalf("credentials recorded = %q, want the saved one", ds.credentials)
	}
}

// TestOpenKeepsEmptyCommitWithoutPrior: image-backed services (no prior commit
// row) must still open an empty-commit config_change — never synthesize one.
func TestOpenKeepsEmptyCommitWithoutPrior(t *testing.T) {
	ds := &fakeDeployStore{}
	openConfigChange(t, ds)
	got := ds.created[0]
	if got.Commit != "" || got.CommitMessage != "" || got.CommitAuthorAt != nil {
		t.Fatalf("commit = %+v, want empty CommitInfo for image-backed / no prior", got)
	}
}

func lockedPatchFixture(t *testing.T, funcs interceptor.Funcs) (client.Client, *appv1alpha1.App) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Labels: map[string]string{
			store.LabelManagedBy: store.ManagedByValue, store.LabelAppID: "srv-web",
		}},
		Spec: appv1alpha1.AppSpec{Image: "web:v1"},
	}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).WithInterceptorFuncs(funcs).Build()
	read := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(app), read); err != nil {
		t.Fatal(err)
	}
	return cl, read
}

// TestPatchLockedDecidesAgainAfterAConflict (w5/m131): a write that loses the
// App race re-reads the App and runs its mutate again, so its patch lands on
// what the winner left instead of overwriting it, and the rollout it requests
// is recorded once.
func TestPatchLockedDecidesAgainAfterAConflict(t *testing.T) {
	cl, read := lockedPatchFixture(t, interceptor.Funcs{})
	winner := read.DeepCopy()
	winner.Spec.FilesFromSecrets = []string{"web-files"}
	if err := cl.Update(context.Background(), winner); err != nil {
		t.Fatal(err)
	}
	ds := &fakeDeployStore{}
	var seen [][]string
	err := (&Tracker{Store: ds}).PatchLocked(context.Background(), cl, read, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
		seen = append(seen, a.Spec.FilesFromSecrets)
		a.Spec.FilesFromSecrets = append(a.Spec.FilesFromSecrets, "web-group-files")
		a.Spec.RestartedAt = fmt.Sprintf("restart-%d", len(seen))
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	live := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(read), live); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || len(seen[1]) != 1 || seen[1][0] != "web-files" {
		t.Fatalf("mutate saw %v, want a second run on the winner's App", seen)
	}
	if got := live.Spec.FilesFromSecrets; len(got) != 2 || got[0] != "web-files" || live.Spec.RestartedAt != "restart-2" {
		t.Fatalf("live App = %v %q, want the winner's reference kept and the retry's write", got, live.Spec.RestartedAt)
	}
	if len(ds.created) != 1 {
		t.Fatalf("deploy rows = %d, want one for the patch that landed", len(ds.created))
	}
}

// TestPatchLockedGivesUpUnderPersistentContention (w5/m131): a write that
// keeps losing tries again until core.Contention ends it, then answers
// core.ErrConflict, not the raw Kubernetes conflict an API surface would report
// as an internal error, and records no rollout.
func TestPatchLockedGivesUpUnderPersistentContention(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		cl, read := lockedPatchFixture(t, interceptor.Funcs{
			Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
				return apierrors.NewConflict(schema.GroupResource{Group: "app.bex.co", Resource: "apps"}, "web", fmt.Errorf("changed"))
			},
		})
		ds := &fakeDeployStore{}
		runs, began := 0, time.Now()
		err := (&Tracker{Store: ds}).PatchLocked(context.Background(), cl, read, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
			runs++
			a.Spec.RestartedAt = "restart"
			return nil
		})
		if !errors.Is(err, core.ErrConflict) || runs < 5 || len(ds.created) != 0 {
			t.Fatalf("err = %v after %d runs and %d rows, want the conflict after several runs and no row", err, runs, len(ds.created))
		}
		if took := time.Since(began); took > core.ContentionBound {
			t.Fatalf("the write took %s, want at most %s", took, core.ContentionBound)
		}
	})
}

// TestPatchLockedLeavesARecreatedNamesakeAlone (w5/157): a write whose App was
// deleted and recreated under its name before its patch landed lost the
// patch's lock, re-read the App by name and ran its mutate again on the
// namesake. It now refuses with core.ErrServiceReplaced after one run, keeps
// its own App rather than the namesake's, and records no rollout.
func TestPatchLockedLeavesARecreatedNamesakeAlone(t *testing.T) {
	recreated := false
	cl, read := lockedPatchFixture(t, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if !recreated {
				recreated = true
				if err := c.Delete(ctx, &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default"}}); err != nil {
					return err
				}
				namesake := &appv1alpha1.App{
					ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", UID: "uid-namesake"},
					Spec:       appv1alpha1.AppSpec{Image: "web:namesake"},
				}
				if err := c.Create(ctx, namesake); err != nil {
					return err
				}
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	ds := &fakeDeployStore{}
	runs := 0
	err := (&Tracker{Store: ds}).PatchLocked(context.Background(), cl, read, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
		runs++
		a.Spec.RestartedAt = "restart"
		return nil
	})
	if !errors.Is(err, core.ErrServiceReplaced) || runs != 1 || len(ds.created) != 0 {
		t.Fatalf("err = %v after %d runs and %d rows, want the replaced-service conflict after one run and no row", err, runs, len(ds.created))
	}
	if read.UID == "uid-namesake" || read.Spec.Image != "web:v1" {
		t.Fatalf("the write's App became %s %q, want its own", read.UID, read.Spec.Image)
	}
	live := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(read), live); err != nil {
		t.Fatal(err)
	}
	if live.UID != "uid-namesake" || live.Spec.RestartedAt != "" {
		t.Fatalf("the namesake = %s restarted at %q, want it untouched", live.UID, live.Spec.RestartedAt)
	}
}

// TestARollingWriteOnASuspendedServiceIsHeldForTheNextDeploy is w4/m234: a
// release-rolling write on a suspended service stamped a release and opened a
// config-change row the reconciler then closed as canceled. It now opens no
// row and marks the change pending, so the operator keeps the prior release
// serving through Resume and the next deploy rolls it; a running service's
// write still opens exactly one row.
func TestARollingWriteOnASuspendedServiceIsHeldForTheNextDeploy(t *testing.T) {
	for _, suspended := range []bool{true, false} {
		t.Run(fmt.Sprintf("suspended=%v", suspended), func(t *testing.T) {
			cl, a := lockedPatchFixture(t, interceptor.Funcs{})
			if suspended {
				a.Spec.Suspended = true
				if err := cl.Update(context.Background(), a); err != nil {
					t.Fatal(err)
				}
			}
			ds := &fakeDeployStore{}
			tr := &Tracker{Store: ds}
			if err := tr.PatchLocked(context.Background(), cl, a, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
				a.Spec.HealthCheckPath = "/healthz"
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			_, stamped := a.Annotations[appv1alpha1.AnnotationReleaseGeneration]
			_, pending := a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]
			switch {
			case suspended && (len(ds.created) != 0 || stamped || !pending):
				t.Fatalf("suspended write: rows %d, stamped %v, pending %v; want no row, no stamp, pending", len(ds.created), stamped, pending)
			case !suspended && (len(ds.created) != 1 || !stamped || pending):
				t.Fatalf("running write: rows %d, stamped %v, pending %v; want one row, a stamp, nothing pending", len(ds.created), stamped, pending)
			}
		})
	}
}

// trackerPatches runs a settings_change write through Patch and PatchLocked.
var trackerPatches = map[string]func(*Tracker, context.Context, client.Client, *appv1alpha1.App, func(*appv1alpha1.App) error) error{
	"Patch": func(tr *Tracker, ctx context.Context, cl client.Client, a *appv1alpha1.App, m func(*appv1alpha1.App) error) error {
		return tr.Patch(ctx, cl, a, store.TriggerSettingsChange, m)
	},
	"PatchLocked": func(tr *Tracker, ctx context.Context, cl client.Client, a *appv1alpha1.App, m func(*appv1alpha1.App) error) error {
		return tr.PatchLocked(ctx, cl, a, store.TriggerSettingsChange, m)
	},
}

// TestASaveOnlyRollingWriteIsHeldForTheNextDeploy is w8/m135: under
// WithSaveOnly (Render's Update Service), a release-rolling write is saved and
// held exactly like a suspended one — no row, no release stamp, the pending
// marker set — through both Patch and PatchLocked, while an operational write
// marks nothing pending.
func TestASaveOnlyRollingWriteIsHeldForTheNextDeploy(t *testing.T) {
	for name, patch := range trackerPatches {
		t.Run(name, func(t *testing.T) {
			cl, a := lockedPatchFixture(t, interceptor.Funcs{})
			ds := &fakeDeployStore{}
			tr := &Tracker{Store: ds}
			ctx := WithSaveOnly(context.Background())
			if err := patch(tr, ctx, cl, a, func(a *appv1alpha1.App) error {
				a.Spec.HealthCheckPath = "/hz2"
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			_, stamped := a.Annotations[appv1alpha1.AnnotationReleaseGeneration]
			if len(ds.created) != 0 || stamped || a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" {
				t.Fatalf("save-only write: rows %d, stamped %v, annotations %v; want no row, no stamp, pending",
					len(ds.created), stamped, a.Annotations)
			}
			if a.Spec.HealthCheckPath != "/hz2" {
				t.Fatalf("healthCheckPath = %q, want the saved /hz2", a.Spec.HealthCheckPath)
			}

			cl, a = lockedPatchFixture(t, interceptor.Funcs{})
			if err := patch(tr, ctx, cl, a, func(a *appv1alpha1.App) error {
				a.Spec.Replicas = 3
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if _, pending := a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; pending || len(ds.created) != 0 {
				t.Fatalf("an operational save-only write marked a release pending or opened a row")
			}
		})
	}
}

// TestAWriteThatUndoesAHeldSaveStampsAReleaseTheOperatorAdopts is w5/215: a
// Free service with Starter saved through Update Service, then moved back to
// Free on the dashboard's Compute page. The write rolls against the saved
// Starter, but the operator compares the release with the Free one it runs, so
// a release with nothing else changed was never adopted and its deploy row
// waited out the deploy gate. The release over a held save carries a restart
// stamp of its own; a write with nothing held, or one that stamps its own
// restart, keeps its spec as written.
func TestAWriteThatUndoesAHeldSaveStampsAReleaseTheOperatorAdopts(t *testing.T) {
	setPlan := func(plan string) func(*appv1alpha1.App) error {
		return func(a *appv1alpha1.App) error {
			a.Spec.Tier = plan
			return nil
		}
	}
	for name, patch := range trackerPatches {
		t.Run(name, func(t *testing.T) {
			cl, a := lockedPatchFixture(t, interceptor.Funcs{})
			// Live on Free at its creation's release, generation 1. The fake
			// client leaves metadata.generation where a test puts it.
			a.Generation, a.Spec.Tier = 1, "free"
			a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}
			if err := cl.Update(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			running := a.Spec
			ds := &fakeDeployStore{}
			tr := &Tracker{Store: ds}
			if err := patch(tr, WithSaveOnly(context.Background()), cl, a, setPlan("starter")); err != nil {
				t.Fatal(err)
			}
			if err := patch(tr, context.Background(), cl, a, setPlan("free")); err != nil {
				t.Fatal(err)
			}
			if len(ds.created) != 1 || a.Spec.Tier != "free" {
				t.Fatalf("rows %d, plan %q; want one settings deploy on free", len(ds.created), a.Spec.Tier)
			}
			if a.Spec.RestartedAt == "" || !appv1alpha1.SpecRollsRelease(running, a.Spec) {
				t.Fatalf("restartedAt %q: the release puts back the Free one running, which the operator never adopts", a.Spec.RestartedAt)
			}

			// The held save is consumed: the next write rolls as written.
			stamp := a.Spec.RestartedAt
			if err := patch(tr, context.Background(), cl, a, setPlan("starter")); err != nil {
				t.Fatal(err)
			}
			if len(ds.created) != 2 || a.Spec.RestartedAt != stamp {
				t.Fatalf("rows %d, restartedAt %q; want a second row and the restart stamp %q left alone", len(ds.created), a.Spec.RestartedAt, stamp)
			}
		})
	}

	// A write that stamps its own restart over a held save keeps it.
	cl, a := lockedPatchFixture(t, interceptor.Funcs{})
	tr := &Tracker{Store: &fakeDeployStore{}}
	if err := tr.Patch(WithSaveOnly(context.Background()), cl, a, store.TriggerSettingsChange, setPlan("starter")); err != nil {
		t.Fatal(err)
	}
	if err := tr.PatchLocked(context.Background(), cl, a, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
		a.Spec.RestartedAt = "2026-12-11T01:45:34Z"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if a.Spec.RestartedAt != "2026-12-11T01:45:34Z" {
		t.Fatalf("restartedAt = %q, want the write's own stamp", a.Spec.RestartedAt)
	}
}

// TestARevertRacingAnUnadoptedReleaseStampsAnAdoptableRelease: a Free service
// moves to Starter and, before the operator adopts that release, moves back to
// Free — with nothing ever held, so no pending-source annotation restamps the
// second write. The stamped revert is identical to the running release, which
// the operator never adopts: its deploy row waits out the deploy gate and
// holds every deploy behind it. A release stamped while a release is still in
// flight ahead of it therefore carries a restart stamp of its own, exactly as
// a release over a held save does; a write that stamps its own restart keeps
// it, and a write with nothing ahead rolls as written.
func TestARevertRacingAnUnadoptedReleaseStampsAnAdoptableRelease(t *testing.T) {
	setPlan := func(plan string) func(*appv1alpha1.App) error {
		return func(a *appv1alpha1.App) error {
			a.Spec.Tier = plan
			return nil
		}
	}
	for name, patch := range trackerPatches {
		t.Run(name, func(t *testing.T) {
			cl, a := lockedPatchFixture(t, interceptor.Funcs{})
			// Live on Free at its creation's release, generation 1, adopted.
			a.Generation, a.Spec.Tier = 1, "free"
			a.Status.ReleaseGeneration = 1
			a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "1"}
			if err := cl.Update(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			running := a.Spec
			ds := &racingStore{}
			// The wait itself is adoption_test's subject; the stamp decision
			// under test happens before it.
			tr := &Tracker{Store: ds, AdoptionWait: -1}
			if err := patch(tr, context.Background(), cl, a, setPlan("starter")); err != nil {
				t.Fatal(err)
			}
			if len(ds.created) != 1 || a.Spec.RestartedAt != "" {
				t.Fatalf("rows %d, restartedAt %q; want one row and no stamp with nothing ahead", len(ds.created), a.Spec.RestartedAt)
			}
			// The Starter release is still in flight: its row is open and the
			// operator has adopted nothing past the running release.
			ds.open = []store.Deploy{{ID: "dep-inflight", AppID: "srv-web", Generation: 2}}
			if err := patch(tr, context.Background(), cl, a, setPlan("free")); err != nil {
				t.Fatal(err)
			}
			if len(ds.created) != 2 || a.Spec.Tier != "free" {
				t.Fatalf("rows %d, plan %q; want a second row on free", len(ds.created), a.Spec.Tier)
			}
			if a.Spec.RestartedAt == "" || !appv1alpha1.SpecRollsRelease(running, a.Spec) {
				t.Fatalf("restartedAt %q: the revert is identical to the running release, which the operator never adopts", a.Spec.RestartedAt)
			}

			// A racing write that stamps its own restart keeps it.
			own := "2026-12-11T01:45:34Z"
			if err := patch(tr, context.Background(), cl, a, func(a *appv1alpha1.App) error {
				a.Spec.Tier = "starter"
				a.Spec.RestartedAt = own
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if len(ds.created) != 3 || a.Spec.RestartedAt != own {
				t.Fatalf("rows %d, restartedAt %q; want a third row and the write's own stamp %q", len(ds.created), a.Spec.RestartedAt, own)
			}
		})
	}
}

// TestStagedGroupLinksShipWithTheNextRollingWriteOnly (w4/m239): a staged link
// changes no release-identity field, a write that does not roll leaves it
// staged, and the write that rolls folds it into the spec under its own row.
func TestStagedGroupLinksShipWithTheNextRollingWriteOnly(t *testing.T) {
	cl, a := lockedPatchFixture(t, interceptor.Funcs{})
	before := a.Spec.DeepCopy()
	StageGroupLink(a, "evg-1-env", "evg-1-files", true)
	if appv1alpha1.SpecRollsRelease(*before, a.Spec) {
		t.Fatal("staging a link moved the release identity")
	}
	if env, files := EffectiveGroupSecrets(a); len(env) != 1 || len(files) != 1 {
		t.Fatalf("effective refs = %v %v, want the staged link", env, files)
	}
	if err := cl.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	ds := &fakeDeployStore{}
	tr := &Tracker{Store: ds}

	if err := tr.PatchLocked(context.Background(), cl, a, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
		a.Spec.Replicas = 2 // operational: not a release
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(ds.created) != 0 || len(a.Spec.EnvFromSecrets) != 0 || a.Annotations[appv1alpha1.AnnotationPendingGroupLinks] == "" {
		t.Fatalf("a non-rolling write shipped the staged link: rows %d spec %v", len(ds.created), a.Spec.EnvFromSecrets)
	}

	if err := tr.PatchLocked(context.Background(), cl, a, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
		a.Spec.HealthCheckPath = "/healthz"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(ds.created) != 1 || len(a.Spec.EnvFromSecrets) != 1 || len(a.Spec.FilesFromSecrets) != 1 || a.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
		t.Fatalf("the rolling write did not carry the link: rows %d spec %+v annotations %v", len(ds.created), a.Spec, a.Annotations)
	}
}

func TestStagedGroupLinkRoundTrips(t *testing.T) {
	a := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{EnvFromSecrets: []string{"evg-1-env"}, FilesFromSecrets: []string{"evg-1-files"}}}
	StageGroupLink(a, "evg-1-env", "evg-1-files", false)
	if env, _ := EffectiveGroupSecrets(a); len(env) != 0 || len(a.Spec.EnvFromSecrets) != 1 {
		t.Fatalf("staged unlink: effective %v spec %v", env, a.Spec.EnvFromSecrets)
	}
	StageGroupLink(a, "evg-1-env", "evg-1-files", true)
	if a.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
		t.Fatalf("unlink then relink of a mounted group left %v staged", a.Annotations)
	}
}

// fakeCloneCredential is a CloneCredential that records the repo of each mint
// and how many App patches had landed when it ran.
type fakeCloneCredential struct {
	err     error
	patches *int
	mints   []string
	// patchesAtMint is *patches at each mint.
	patchesAtMint []int
}

func (f *fakeCloneCredential) EnsureAppCloneSecret(_ context.Context, a *appv1alpha1.App) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	f.mints = append(f.mints, a.Spec.Repo)
	f.patchesAtMint = append(f.patchesAtMint, *f.patches)
	return appv1alpha1.CloneSecretName(a.Name), nil
}

// repoPatchFixture is lockedPatchFixture for a repo-backed service whose App
// names no clone Secret yet, counting the App patches that reach the API
// server.
func repoPatchFixture(t *testing.T) (client.Client, *appv1alpha1.App, *fakeCloneCredential) {
	t.Helper()
	patches := 0
	cl, a := lockedPatchFixture(t, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			patches++
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	a.Spec.Image, a.Spec.Repo = "", "https://github.com/acme/private"
	if err := cl.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	return cl, a, &fakeCloneCredential{patches: &patches}
}

// TestARollingWriteMintsTheCloneCredentialBeforeItsPatch is w32/047: a
// settings_change on a private-repo service whose release must build cloned
// with the last deploy trigger's installation token, expired an hour after it
// was minted, and its build failed at checkout. A rolling write now mints the
// credential before the patch that bumps the generation, as a deploy trigger
// does, and names its Secret in the same patch.
func TestARollingWriteMintsTheCloneCredentialBeforeItsPatch(t *testing.T) {
	for name, patch := range trackerPatches {
		t.Run(name, func(t *testing.T) {
			cl, a, cc := repoPatchFixture(t)
			ds := &fakeDeployStore{}
			if err := patch(&Tracker{Store: ds, CloneSecrets: cc}, context.Background(), cl, a, func(a *appv1alpha1.App) error {
				a.Spec.BuildCommand = "make build"
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if len(cc.mints) != 1 || cc.mints[0] != "https://github.com/acme/private" || cc.patchesAtMint[0] != 0 {
				t.Fatalf("mints %v with %v patches landed, want one mint of the repo before any patch", cc.mints, cc.patchesAtMint)
			}
			live := &appv1alpha1.App{}
			if err := cl.Get(context.Background(), client.ObjectKeyFromObject(a), live); err != nil {
				t.Fatal(err)
			}
			if live.Spec.CloneSecret != "web-clone" || live.Spec.BuildCommand != "make build" {
				t.Fatalf("live spec cloneSecret %q buildCommand %q, want the minted Secret in the rolling patch", live.Spec.CloneSecret, live.Spec.BuildCommand)
			}
			if len(ds.created) != 1 || ds.created[0].Trigger != store.TriggerSettingsChange {
				t.Fatalf("deploy rows %+v, want one settings_change", ds.created)
			}
		})
	}
}

// A write that builds nothing mints nothing: a deploy trigger's token reaches
// the build of every release that does build.
func TestAWriteThatBuildsNothingMintsNoCloneCredential(t *testing.T) {
	for _, tc := range []struct {
		name   string
		ctx    context.Context
		before func(*appv1alpha1.App)
		mutate func(*appv1alpha1.App)
		// rolls: the write still stamps a release, which builds nothing.
		rolls bool
	}{
		{name: "operational", ctx: context.Background(), mutate: func(a *appv1alpha1.App) { a.Spec.Replicas = 3 }},
		{name: "save only", ctx: WithSaveOnly(context.Background()), mutate: func(a *appv1alpha1.App) { a.Spec.BuildCommand = "make build" }},
		{name: "suspended", ctx: context.Background(),
			before: func(a *appv1alpha1.App) { a.Spec.Suspended = true },
			mutate: func(a *appv1alpha1.App) { a.Spec.BuildCommand = "make build" }},
		{name: "image-backed", ctx: context.Background(),
			before: func(a *appv1alpha1.App) { a.Spec.Repo, a.Spec.Image = "", "web:v1" },
			mutate: func(a *appv1alpha1.App) { a.Spec.HealthCheckPath = "/healthz" }, rolls: true},
		// An environment "Save and deploy" reruns the build serving now.
		{name: "reruns the served build", ctx: context.Background(), mutate: func(a *appv1alpha1.App) {
			a.Spec.RestartedAt = "restart"
			SelectReleaseImage(a, "registry/web@sha256:abc")
		}, rolls: true},
	} {
		for name, patch := range trackerPatches {
			t.Run(tc.name+"/"+name, func(t *testing.T) {
				cl, a, cc := repoPatchFixture(t)
				if tc.before != nil {
					tc.before(a)
					if err := cl.Update(context.Background(), a); err != nil {
						t.Fatal(err)
					}
				}
				if err := patch(&Tracker{Store: &fakeDeployStore{}, CloneSecrets: cc}, tc.ctx, cl, a, func(a *appv1alpha1.App) error {
					tc.mutate(a)
					return nil
				}); err != nil {
					t.Fatal(err)
				}
				if _, stamped := a.Annotations[appv1alpha1.AnnotationReleaseGeneration]; stamped != tc.rolls {
					t.Fatalf("release stamped = %v, want %v", stamped, tc.rolls)
				}
				if len(cc.mints) != 0 || a.Spec.CloneSecret != "" {
					t.Fatalf("mints %v, cloneSecret %q; want none", cc.mints, a.Spec.CloneSecret)
				}
			})
		}
	}
}

// A mint failure fails the write before anything is patched or recorded, as
// a deploy trigger's does: a private repo never builds on a stale credential.
func TestACloneCredentialMintFailureFailsTheWrite(t *testing.T) {
	for name, patch := range trackerPatches {
		t.Run(name, func(t *testing.T) {
			cl, a, cc := repoPatchFixture(t)
			cc.err = errors.New("github down")
			ds := &fakeDeployStore{}
			err := patch(&Tracker{Store: ds, CloneSecrets: cc}, context.Background(), cl, a, func(a *appv1alpha1.App) error {
				a.Spec.BuildCommand = "make build"
				return nil
			})
			if !errors.Is(err, cc.err) || *cc.patches != 0 || len(ds.created) != 0 {
				t.Fatalf("err %v after %d patches and %d rows, want the mint's error and nothing written", err, *cc.patches, len(ds.created))
			}
		})
	}
}

// A locked write that loses the App race runs its mutation again but mints
// once.
func TestALockedWriteMintsOnceAcrossARetry(t *testing.T) {
	cl, read, cc := repoPatchFixture(t)
	winner := read.DeepCopy()
	winner.Spec.FilesFromSecrets = []string{"web-files"}
	if err := cl.Update(context.Background(), winner); err != nil {
		t.Fatal(err)
	}
	runs := 0
	if err := (&Tracker{Store: &fakeDeployStore{}, CloneSecrets: cc}).PatchLocked(context.Background(), cl, read, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
		runs++
		a.Spec.BuildCommand = "make build"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if runs != 2 || len(cc.mints) != 1 || read.Spec.CloneSecret != "web-clone" {
		t.Fatalf("%d runs, mints %v, cloneSecret %q; want two runs, one mint, the Secret named", runs, cc.mints, read.Spec.CloneSecret)
	}
}

// w3-routine/219: a rolling Stamp activates staged pending env/file projection
// annotations into spec and clears them, while a save-only Stamp leaves them
// staged for the next deploy.
func TestStampActivatesPendingProjectionReferencesOnlyOnRollout(t *testing.T) {
	cl, a, _ := repoPatchFixture(t)
	a.Annotations = map[string]string{
		appv1alpha1.PendingEnvSecretAnnotation:   "web-env",
		appv1alpha1.PendingFilesSecretAnnotation: "web-files",
	}
	if err := cl.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}

	// Save-only leaves pending projections staged.
	tr := &Tracker{Store: &fakeDeployStore{}}
	if err := tr.Patch(WithSaveOnly(context.Background()), cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
		a.Spec.BuildCommand = "make held"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if a.Spec.EnvFromSecret != "" || len(a.Spec.FilesFromSecrets) != 0 ||
		a.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "web-env" ||
		a.Annotations[appv1alpha1.PendingFilesSecretAnnotation] != "web-files" {
		t.Fatalf("save-only patch mutated pending projections: env=%q files=%v ann=%v",
			a.Spec.EnvFromSecret, a.Spec.FilesFromSecrets, a.Annotations)
	}

	// Rolling patch activates both into spec and clears both annotations.
	if err := tr.Patch(context.Background(), cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
		a.Spec.BuildCommand = "make live"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if a.Spec.EnvFromSecret != "web-env" || len(a.Spec.FilesFromSecrets) != 1 || a.Spec.FilesFromSecrets[0] != "web-files" {
		t.Fatalf("rolling patch spec = env:%q files:%v, want web-env / [web-files]", a.Spec.EnvFromSecret, a.Spec.FilesFromSecrets)
	}
	if a.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "" || a.Annotations[appv1alpha1.PendingFilesSecretAnnotation] != "" {
		t.Fatalf("rolling patch left pending annotations behind: %v", a.Annotations)
	}
}

// enforcedIn is a billing gate that refuses tenant, with the gate's own
// error, and counts what it is asked.
func enforcedIn(tenant string, asked *[]string) func(context.Context, string) error {
	return func(_ context.Context, workspaceID string) error {
		*asked = append(*asked, workspaceID)
		if workspaceID == tenant {
			return core.NewBillingEnforcedError()
		}
		return nil
	}
}

// TestARollingWriteUnderBillingEnforcementStampsNoRelease is w22/m1211: a
// write that would roll a release in a workspace under billing enforcement is
// refused and patches nothing, or, under WithBillingHold, is saved and held
// for the next deploy as on a suspended service. Neither stamps a release nor
// opens a row; a write that rolls nothing is never asked.
func TestARollingWriteUnderBillingEnforcementStampsNoRelease(t *testing.T) {
	for name, patch := range trackerPatches {
		for _, hold := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/hold=%v", name, hold), func(t *testing.T) {
				cl, a := lockedPatchFixture(t, interceptor.Funcs{})
				a.Labels[core.LabelTenant] = "tea-late"
				var asked []string
				ds := &fakeDeployStore{}
				tr := &Tracker{Store: ds, RequireBillingMutation: enforcedIn("tea-late", &asked)}
				ctx, held := context.Background(), func() error { return nil }
				if hold {
					ctx, held = WithBillingHold(ctx)
				}
				err := patch(tr, ctx, cl, a, func(a *appv1alpha1.App) error {
					a.Spec.HealthCheckPath = "/hz"
					return nil
				})
				live := &appv1alpha1.App{}
				if getErr := cl.Get(context.Background(), client.ObjectKeyFromObject(a), live); getErr != nil {
					t.Fatal(getErr)
				}
				_, stamped := live.Annotations[appv1alpha1.AnnotationReleaseGeneration]
				_, pending := live.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]
				if len(ds.created) != 0 || stamped || len(asked) != 1 {
					t.Fatalf("rows %d, stamped %v, gate asked %v; want no row, no stamp, one ask", len(ds.created), stamped, asked)
				}
				if hold {
					if err != nil || !errors.Is(held(), core.ErrBillingEnforced) || !pending || live.Spec.HealthCheckPath != "/hz" {
						t.Fatalf("held write: err %v, held %v, pending %v, path %q; want saved and held", err, held(), pending, live.Spec.HealthCheckPath)
					}
					return
				}
				if !errors.Is(err, core.ErrBillingEnforced) || pending || live.Spec.HealthCheckPath != "" {
					t.Fatalf("refused write: err %v, pending %v, path %q; want BILLING_ENFORCED and nothing saved", err, pending, live.Spec.HealthCheckPath)
				}
			})
		}
	}
}

// TestBillingEnforcementAsksOnlyAWriteThatWouldRoll: an operational write, a
// held one (suspended, save-only) and one in a workspace in good standing all
// land as before; only a rolling write asks the gate, and a gate that cannot
// answer fails the write rather than waving it through, held or not.
func TestBillingEnforcementAsksOnlyAWriteThatWouldRoll(t *testing.T) {
	cases := map[string]struct {
		tenant  string
		ctx     func() context.Context
		before  func(*appv1alpha1.App)
		mutate  func(*appv1alpha1.App)
		asks    bool
		wantRow bool
	}{
		"operational": {tenant: "tea-late", ctx: context.Background, mutate: func(a *appv1alpha1.App) { a.Spec.Replicas = 3 }},
		"suspended": {tenant: "tea-late", ctx: context.Background, before: func(a *appv1alpha1.App) { a.Spec.Suspended = true },
			mutate: func(a *appv1alpha1.App) { a.Spec.HealthCheckPath = "/hz" }},
		"save-only": {tenant: "tea-late", ctx: func() context.Context { return WithSaveOnly(context.Background()) },
			mutate: func(a *appv1alpha1.App) { a.Spec.HealthCheckPath = "/hz" }},
		"good standing": {tenant: "tea-paid", ctx: context.Background,
			mutate: func(a *appv1alpha1.App) { a.Spec.HealthCheckPath = "/hz" }, asks: true, wantRow: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cl, a := lockedPatchFixture(t, interceptor.Funcs{})
			a.Labels[core.LabelTenant] = tc.tenant
			if tc.before != nil {
				tc.before(a)
				if err := cl.Update(context.Background(), a); err != nil {
					t.Fatal(err)
				}
			}
			var asked []string
			ds := &fakeDeployStore{}
			tr := &Tracker{Store: ds, RequireBillingMutation: enforcedIn("tea-late", &asked)}
			if err := tr.PatchLocked(tc.ctx(), cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
				tc.mutate(a)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			if (len(asked) == 1) != tc.asks || (len(ds.created) == 1) != tc.wantRow {
				t.Fatalf("gate asked %v, rows %d; want asked=%v, row=%v", asked, len(ds.created), tc.asks, tc.wantRow)
			}
		})
	}

	for _, hold := range []bool{false, true} {
		cl, a := lockedPatchFixture(t, interceptor.Funcs{})
		down := errors.New("billing store unreachable")
		tr := &Tracker{Store: &fakeDeployStore{}, RequireBillingMutation: func(context.Context, string) error { return down }}
		ctx := context.Background()
		if hold {
			ctx, _ = WithBillingHold(ctx)
		}
		if err := tr.PatchLocked(ctx, cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
			a.Spec.HealthCheckPath = "/hz"
			return nil
		}); !errors.Is(err, down) {
			t.Fatalf("hold=%v: an unanswerable gate answered %v, want its error", hold, err)
		}
	}
}

// w4/m995: the operator builds nothing for a service waiting for its
// repository's first commit, so a deploy row a settings or environment save
// opened would never settle, and the first push would wait behind it. The save
// is held for that push; one that gives the service another source ends the wait.
func TestARollingWriteOnAnEmptyRepositoryIsHeldForTheFirstPush(t *testing.T) {
	const repo = "https://github.com/octo/empty"
	for name, tc := range map[string]struct {
		mutate   func(*appv1alpha1.App)
		wantHeld bool
	}{
		"a setting":        {func(a *appv1alpha1.App) { a.Spec.HealthCheckPath = "/healthz" }, true},
		"another repo":     {func(a *appv1alpha1.App) { a.Spec.Repo = "https://github.com/octo/app" }, false},
		"a prebuilt image": {func(a *appv1alpha1.App) { a.Spec.Repo, a.Spec.Image = "", "nginx:1" }, false},
	} {
		t.Run(name, func(t *testing.T) {
			cl, a := lockedPatchFixture(t, interceptor.Funcs{})
			a.Spec.Repo, a.Spec.Image = repo, ""
			a.Annotations = map[string]string{appv1alpha1.AnnotationRepoEmpty: "true"}
			if err := cl.Update(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			ds := &fakeDeployStore{}
			if err := (&Tracker{Store: ds}).PatchLocked(context.Background(), cl, a, store.TriggerConfigChange, func(a *appv1alpha1.App) error {
				tc.mutate(a)
				return nil
			}); err != nil {
				t.Fatal(err)
			}
			_, waiting := a.Annotations[appv1alpha1.AnnotationRepoEmpty]
			_, pending := a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]
			if opened := len(ds.created) == 1; waiting != tc.wantHeld || pending != tc.wantHeld || opened == tc.wantHeld {
				t.Errorf("waiting %v, pending %v, deploy opened %v; want held %v", waiting, pending, opened, tc.wantHeld)
			}
		})
	}
}
