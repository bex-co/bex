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
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// listingDeployStore adds the deploy history the Wait rule reads.
type listingDeployStore struct {
	fakeDeployStore
	open []store.Deploy
}

func (f *listingDeployStore) ListDeploys(_ context.Context, _ string, _ store.DeployFilter) ([]store.Deploy, error) {
	return f.open, nil
}

// adoptionFixture is a live service (release 1 adopted) whose next deploy,
// release 2, is executing. patchedAt records the release the operator had
// adopted when the tracked write reached the API server.
func adoptionFixture(t *testing.T, labels map[string]string) (client.Client, *appv1alpha1.App, *listingDeployStore, *atomic.Int64) {
	t.Helper()
	var patchedAt atomic.Int64
	patchedAt.Store(-1)
	cl, a := lockedPatchFixture(t, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			stored := &appv1alpha1.App{}
			if err := c.Get(ctx, client.ObjectKeyFromObject(obj), stored); err != nil {
				return err
			}
			if err := c.Patch(ctx, obj, patch, opts...); err != nil {
				return err
			}
			patchedAt.Store(stored.Status.ReleaseGeneration)
			return nil
		},
	})
	for k, v := range labels {
		a.Labels[k] = v
	}
	a.Status.ReleaseGeneration = 1
	if err := cl.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	ds := &listingDeployStore{open: []store.Deploy{{ID: "dep-ahead", Status: store.DeployCreated, Generation: 2}}}
	return cl, a, ds, &patchedAt
}

// adoptAfter records the operator adopting release gen after d.
func adoptAfter(t *testing.T, cl client.Client, a *appv1alpha1.App, gen int64, d time.Duration) {
	t.Helper()
	key := client.ObjectKeyFromObject(a)
	go func() {
		time.Sleep(d)
		live := &appv1alpha1.App{}
		if err := cl.Get(context.Background(), key, live); err != nil {
			t.Error(err)
			return
		}
		live.Status.ReleaseGeneration = gen
		if err := cl.Update(context.Background(), live); err != nil {
			t.Error(err)
		}
	}()
}

func healthCheck(a *appv1alpha1.App) error {
	a.Spec.HealthCheckPath = "/healthz"
	return nil
}

// w8/390: a configuration save that rolls a release behind a deploy the
// operator has not adopted yet waits for that adoption, then writes through
// and pends behind the release in flight, instead of replacing it before the
// operator could pin it.
func TestARollingWriteWaitsForTheDeployAheadToBeAdopted(t *testing.T) {
	cl, a, ds, patchedAt := adoptionFixture(t, nil)
	adoptAfter(t, cl, a, 2, 300*time.Millisecond)
	start := time.Now()
	if err := patchSetting(&Tracker{Store: ds, AdoptionWait: 10 * time.Second}, context.Background(), cl, a, healthCheck); err != nil {
		t.Fatal(err)
	}
	if got := patchedAt.Load(); got != 2 || time.Since(start) < 250*time.Millisecond {
		t.Fatalf("the save reached the App with release %d adopted after %s; want it after the operator adopted release 2", got, time.Since(start))
	}
	if len(ds.created) != 1 || a.Spec.HealthCheckPath != "/healthz" {
		t.Fatalf("rows %d, healthCheckPath %q; want the save written and recorded once", len(ds.created), a.Spec.HealthCheckPath)
	}
}

// w34-routine/416: AdoptionWait bounds the write, not each attempt of a locked
// patch. The operator updates the App's status while the write waits, so the
// first patch loses the race; a retry that waited in full again outlasted the
// request's budget.
func TestALockedWriteThatRetriesDoesNotWaitTwice(t *testing.T) {
	const wait = time.Second
	patches := 0
	cl, a := lockedPatchFixture(t, interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if patches++; patches == 1 {
				return apierrors.NewConflict(schema.GroupResource{Resource: "apps"}, obj.GetName(), nil)
			}
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	a.Status.ReleaseGeneration = 1
	if err := cl.Update(context.Background(), a); err != nil {
		t.Fatal(err)
	}
	ds := &listingDeployStore{open: []store.Deploy{{ID: "dep-ahead", Status: store.DeployCreated, Generation: 2}}}
	start := time.Now()
	if err := (&Tracker{Store: ds, AdoptionWait: wait}).PatchLocked(context.Background(), cl, a, store.TriggerConfigChange, healthCheck); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); patches != 2 || took < wait || took >= 2*wait {
		t.Fatalf("%d patches in %s, want 2 after one wait of %s", patches, took, wait)
	}
}

// w8/390: the wait never refuses a save. One the operator does not adopt in
// time writes through as before; Render's Override policy replaces the
// deploy in flight at once; and a deploy the operator already adopted, a
// deploy waiting in the latest-pending slot behind a release in flight, or a
// first release (the operator has adopted nothing yet, and its first release
// reads the saved settings) does not hold it.
func TestARollingWriteDoesNotWaitWhereNothingCanBeReplaced(t *testing.T) {
	cases := map[string]struct {
		labels   map[string]string
		adopted  int64
		open     []store.Deploy
		wait     time.Duration
		minWait  time.Duration
		maxWait  time.Duration
		released int64
	}{
		"not adopted in time": {adopted: 1, wait: 300 * time.Millisecond, minWait: 300 * time.Millisecond, maxWait: 5 * time.Second, released: 1},
		"override policy": {labels: map[string]string{appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride},
			adopted: 1, wait: 10 * time.Second, maxWait: 2 * time.Second, released: 1},
		"already adopted": {adopted: 2, wait: 10 * time.Second, maxWait: 2 * time.Second, released: 2},
		"a deploy pending behind one in flight": {adopted: 2, open: []store.Deploy{
			{ID: "dep-ahead", Status: store.DeployBuildInProgress, Generation: 2},
			{ID: "dep-pending", Status: store.DeployQueued, Generation: 3, OverlapPending: true},
		}, wait: 10 * time.Second, maxWait: 2 * time.Second, released: 2},
		"first release": {adopted: 0, wait: 10 * time.Second, maxWait: 2 * time.Second, released: 0},
		"wait off":      {adopted: 1, wait: -1, maxWait: 2 * time.Second, released: 1},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cl, a, ds, patchedAt := adoptionFixture(t, tc.labels)
			a.Status.ReleaseGeneration = tc.adopted
			if err := cl.Update(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			if tc.open != nil {
				ds.open = tc.open
			}
			start := time.Now()
			if err := (&Tracker{Store: ds, AdoptionWait: tc.wait}).PatchLocked(context.Background(), cl, a, store.TriggerSettingsChange, healthCheck); err != nil {
				t.Fatal(err)
			}
			if took := time.Since(start); took < tc.minWait || took > tc.maxWait || patchedAt.Load() != tc.released {
				t.Fatalf("the save took %s and reached the App with release %d adopted; want %s–%s and %d", took, patchedAt.Load(), tc.minWait, tc.maxWait, tc.released)
			}
			if len(ds.created) != 1 {
				t.Fatalf("rows %d, want the save recorded once", len(ds.created))
			}
		})
	}
}

// w8/396: once the deploy ahead has ended, the deploy waiting in the
// latest-pending slot is the one in progress, and the operator adopts it on
// its next pass. A save written before then replaced it in the operator,
// although the deploy row had already moved on to it. The save waits for that
// adoption whether the reconciler has recorded the deploy ahead (no row is
// executing) or not yet (the App reports its release served).
func TestARollingWriteWaitsForTheWaitingDeployOnceTheDeployAheadEnded(t *testing.T) {
	cases := map[string][]store.Deploy{
		"recorded": {{ID: "dep-waiting", Status: store.DeployQueued, Generation: 2, OverlapPending: true}},
		"served, not yet recorded": {
			{ID: "dep-ahead", Status: store.DeployUpdateInProgress, Generation: 1},
			{ID: "dep-waiting", Status: store.DeployQueued, Generation: 2, OverlapPending: true},
		},
	}
	for name, open := range cases {
		t.Run(name, func(t *testing.T) {
			cl, a, ds, patchedAt := adoptionFixture(t, nil)
			a.Status.ActiveRevision = "rev-1"
			if err := cl.Update(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			ds.open = open
			adoptAfter(t, cl, a, 2, 300*time.Millisecond)
			start := time.Now()
			if err := (&Tracker{Store: ds, AdoptionWait: 10 * time.Second}).PatchLocked(context.Background(), cl, a, store.TriggerSettingsChange, healthCheck); err != nil {
				t.Fatal(err)
			}
			if got := patchedAt.Load(); got != 2 || time.Since(start) < 250*time.Millisecond {
				t.Fatalf("the save reached the App with release %d adopted after %s; want it after the operator adopted the waiting release 2", got, time.Since(start))
			}
		})
	}
}

// w8/390: a write that does not roll a release has nothing to replace and
// never waits.
func TestAWriteThatRollsNothingDoesNotWait(t *testing.T) {
	cl, a, ds, _ := adoptionFixture(t, nil)
	start := time.Now()
	err := (&Tracker{Store: ds, AdoptionWait: 10 * time.Second}).PatchLocked(context.Background(), cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
		a.Annotations = map[string]string{"example.com/note": "x"}
		return nil
	})
	if err != nil || time.Since(start) > 2*time.Second || len(ds.created) != 0 {
		t.Fatalf("err %v, took %s, rows %d; want an untracked write at once", err, time.Since(start), len(ds.created))
	}
}

// w8/390: a staged write (a Render-shaped service PATCH) waits on the
// operator's status, which only the API server's copy carries.
func TestAStagedRollingWriteWaitsOnTheLiveApp(t *testing.T) {
	cl, a, ds, _ := adoptionFixture(t, nil)
	stage := NewStage(cl, a)
	adoptAfter(t, cl, a, 2, 300*time.Millisecond)
	start := time.Now()
	staged := a.DeepCopy()
	if err := (&Tracker{Store: ds, AdoptionWait: 10 * time.Second}).PatchLocked(context.Background(), stage, staged, store.TriggerSettingsChange, healthCheck); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 250*time.Millisecond || took > 5*time.Second {
		t.Fatalf("the staged save took %s; want it to wait for the live App's adoption", took)
	}
}

// w4/880: a staged write that leaves the spec alone goes to the API server
// under the lock of the App the stage was made from. When the operator has
// written the App since, the write tries again on what it left and the change
// staged before it stays.
func TestAStagedWriteThatChangesNoSpecFollowsTheLiveApp(t *testing.T) {
	cl, a, ds, _ := adoptionFixture(t, nil)
	ctx := WithSaveOnly(context.Background())
	stage, tr := NewStage(cl, a), &Tracker{Store: ds}
	if err := patchSetting(tr, ctx, stage, a.DeepCopy(), healthCheck); err != nil {
		t.Fatal(err)
	}
	stamp(t, cl, a, 2, func(live *appv1alpha1.App) { live.Status.ReleaseGeneration = 2 })
	staged := &appv1alpha1.App{}
	if err := stage.Get(ctx, client.ObjectKeyFromObject(a), staged); err != nil {
		t.Fatal(err)
	}
	if err := patchSetting(tr, ctx, stage, staged, func(a *appv1alpha1.App) error {
		a.Annotations["example.com/note"] = "kept"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	published, err := stage.Publish(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if published.Spec.HealthCheckPath != "/healthz" || published.Annotations["example.com/note"] != "kept" || published.Status.ReleaseGeneration != 2 {
		t.Fatalf("published %+v; want both changes on the App the operator wrote", published)
	}
}

// stamp marks release gen requested on the live App: a deploy verb opened it
// and the operator has not adopted it unless status says so.
func stamp(t *testing.T, cl client.Client, a *appv1alpha1.App, gen int64, mutate func(*appv1alpha1.App)) {
	t.Helper()
	live := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(a), live); err != nil {
		t.Fatal(err)
	}
	if live.Annotations == nil {
		live.Annotations = map[string]string{}
	}
	live.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(gen, 10)
	if mutate != nil {
		mutate(live)
	}
	if err := cl.Update(context.Background(), live); err != nil {
		t.Fatal(err)
	}
	live.DeepCopyInto(a)
}

// requestedRelease reads the record a held write left on a.
func requestedRelease(t *testing.T, a *appv1alpha1.App) *appv1alpha1.RequestedRelease {
	t.Helper()
	rec, err := appv1alpha1.RequestedReleaseOf(a)
	if err != nil {
		t.Fatal(err)
	}
	return rec
}

// w22/m787: a change saved for the next deploy (Render's Update Service)
// behind a deploy the operator has not adopted yet answers at once, under
// either overlap policy, even when the operator never adopts that deploy. The
// same write records the spec the deploy was requested with, which the
// operator runs it on; held without the record, the save held the deploy too
// (w6/163). That covers a deploy executing unadopted, and one waiting in the
// latest-pending slot behind an adopted release still rolling out. The save
// holds itself without stamping a release or opening a row.
func TestAHeldWriteRecordsTheDeployAheadAndAnswersAtOnce(t *testing.T) {
	policies := map[string]map[string]string{
		"wait":     nil,
		"override": {appv1alpha1.LabelOverlappingDeployPolicy: appv1alpha1.OverlappingDeployPolicyOverride},
	}
	ahead := map[string]struct {
		adopted, stamped int64
		open             []store.Deploy
	}{
		"executing": {adopted: 1, stamped: 2},
		"waiting behind an adopted release": {adopted: 2, stamped: 3, open: []store.Deploy{
			{ID: "dep-ahead", Status: store.DeployBuildInProgress, Generation: 2},
			{ID: "dep-pending", Status: store.DeployQueued, Generation: 3, OverlapPending: true},
		}},
	}
	for policy, labels := range policies {
		for where, tc := range ahead {
			t.Run(policy+"/"+where, func(t *testing.T) {
				cl, a, ds, patchedAt := adoptionFixture(t, labels)
				if tc.open != nil {
					ds.open = tc.open
				}
				stamp(t, cl, a, tc.stamped, func(live *appv1alpha1.App) { live.Status.ReleaseGeneration = tc.adopted })
				requested := a.Spec
				start := time.Now()
				if err := patchSetting(&Tracker{Store: ds, AdoptionWait: 10 * time.Second}, WithSaveOnly(context.Background()), cl, a, healthCheck); err != nil {
					t.Fatal(err)
				}
				if took := time.Since(start); took > time.Second || patchedAt.Load() != tc.adopted {
					t.Fatalf("the save took %s and reached the App with release %d adopted; want it at once, before the operator adopted release %d", took, patchedAt.Load(), tc.stamped)
				}
				if len(ds.created) != 0 || a.Annotations[appv1alpha1.AnnotationReleaseGeneration] != strconv.FormatInt(tc.stamped, 10) ||
					a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" || a.Spec.HealthCheckPath != "/healthz" {
					t.Fatalf("rows %d, annotations %v, healthCheckPath %q; want the save held for the next deploy, with no row and the deploy's stamp kept",
						len(ds.created), a.Annotations, a.Spec.HealthCheckPath)
				}
				if rec := requestedRelease(t, a); rec == nil || rec.Generation != tc.stamped || !reflect.DeepEqual(rec.Spec, requested) {
					t.Fatalf("record %+v; want release %d with the spec before the save %+v", rec, tc.stamped, requested)
				}
			})
		}
	}
}

// w22/m787: the spec before the first held save is the deploy's own, so a
// second save behind the same deploy keeps the first record. A save behind a
// deploy stamped since replaces it with the spec that deploy was requested
// with, which includes the first save: that deploy consumed it.
func TestAHeldWriteKeepsTheFirstRecordUntilANewerDeploy(t *testing.T) {
	cl, a, ds, _ := adoptionFixture(t, nil)
	stamp(t, cl, a, 2, nil)
	requested := a.Spec
	tr := &Tracker{Store: ds}
	ctx := WithSaveOnly(context.Background())
	if err := tr.PatchLocked(ctx, cl, a, store.TriggerSettingsChange, healthCheck); err != nil {
		t.Fatal(err)
	}
	if err := tr.PatchLocked(ctx, cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
		a.Spec.StartCommand = "node next.js"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if rec := requestedRelease(t, a); rec == nil || rec.Generation != 2 || !reflect.DeepEqual(rec.Spec, requested) {
		t.Fatalf("record after a second save %+v; want release 2's own spec %+v", rec, requested)
	}

	stamp(t, cl, a, 4, func(live *appv1alpha1.App) { live.Spec.RestartedAt = "deploy 4" })
	consumed := a.Spec
	if err := tr.PatchLocked(ctx, cl, a, store.TriggerSettingsChange, func(a *appv1alpha1.App) error {
		a.Spec.HealthCheckPath = "/ready"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if rec := requestedRelease(t, a); rec == nil || rec.Generation != 4 || !reflect.DeepEqual(rec.Spec, consumed) {
		t.Fatalf("record after a newer deploy %+v; want release 4 with the saves it consumed %+v", rec, consumed)
	}
}

// w22/m787: a held save with no unadopted deploy ahead records nothing, and
// drops a record left from an earlier one: nothing was ever requested, the
// deploy ahead is adopted already and runs its adopted spec, or the service
// is suspended and deploys nothing. Each answers at once.
func TestAHeldWriteWithNothingAheadRecordsNothing(t *testing.T) {
	cases := map[string]struct {
		stamped, adopted int64
		suspended        bool
	}{
		"nothing requested": {adopted: 1},
		"already adopted":   {stamped: 2, adopted: 2},
		"suspended":         {stamped: 2, adopted: 1, suspended: true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			cl, a, ds, _ := adoptionFixture(t, nil)
			live := a.DeepCopy()
			if err := appv1alpha1.SetRequestedRelease(live, 1, live.Spec); err != nil {
				t.Fatal(err)
			}
			if tc.stamped > 0 {
				live.Annotations[appv1alpha1.AnnotationReleaseGeneration] = strconv.FormatInt(tc.stamped, 10)
			}
			live.Spec.Suspended = tc.suspended
			live.Status.ReleaseGeneration = tc.adopted
			if err := cl.Update(context.Background(), live); err != nil {
				t.Fatal(err)
			}
			live.DeepCopyInto(a)
			start := time.Now()
			if err := (&Tracker{Store: ds, AdoptionWait: 10 * time.Second}).PatchLocked(WithSaveOnly(context.Background()), cl, a, store.TriggerSettingsChange, healthCheck); err != nil {
				t.Fatal(err)
			}
			if took := time.Since(start); took > time.Second {
				t.Fatalf("the held save took %s; want it at once", took)
			}
			if _, recorded := a.Annotations[appv1alpha1.AnnotationRequestedRelease]; recorded || a.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] == "" || len(ds.created) != 0 {
				t.Fatalf("annotations %v, rows %d; want the change held with no record", a.Annotations, len(ds.created))
			}
		})
	}
}

// w22/m787: a staged patch (Render's Update Service) publishes its held
// change once, and a publish that loses the App race decides the record again
// against the live App, as it stamps the pending marker again: live's own
// record of the deploy it stamps is kept, a deploy stamped since gets the
// spec it was requested with, which the patch has not touched, and a deploy
// adopted since gets none. A source save's marker reaches the API server ahead
// of the publish, and the publish decides both again all the same
// (w34-routine/508).
func TestAStagedHeldWriteDecidesItsRecordAgainstTheLiveApp(t *testing.T) {
	other := appv1alpha1.AppSpec{Image: "web:recorded"}
	cases := map[string]struct {
		race func(live *appv1alpha1.App)
		want func(live *appv1alpha1.App) *appv1alpha1.RequestedRelease
	}{
		"no race": {
			want: func(live *appv1alpha1.App) *appv1alpha1.RequestedRelease {
				return &appv1alpha1.RequestedRelease{Generation: 2, Spec: appv1alpha1.AppSpec{Image: "web:v1"}}
			},
		},
		"live recorded the deploy": {
			race: func(live *appv1alpha1.App) {
				if err := appv1alpha1.SetRequestedRelease(live, 2, other); err != nil {
					t.Fatal(err)
				}
			},
			want: func(*appv1alpha1.App) *appv1alpha1.RequestedRelease {
				return &appv1alpha1.RequestedRelease{Generation: 2, Spec: other}
			},
		},
		"a deploy stamped since": {
			race: func(live *appv1alpha1.App) {
				live.Spec.RestartedAt = "deploy 3"
				live.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
			},
			want: func(*appv1alpha1.App) *appv1alpha1.RequestedRelease {
				return &appv1alpha1.RequestedRelease{Generation: 3, Spec: appv1alpha1.AppSpec{Image: "web:v1", RestartedAt: "deploy 3"}}
			},
		},
		"the deploy adopted since": {
			race: func(live *appv1alpha1.App) { live.Status.ReleaseGeneration = 2 },
			want: func(*appv1alpha1.App) *appv1alpha1.RequestedRelease { return nil },
		},
	}
	ctx := WithSaveOnly(context.Background())
	saves := map[string]func(ds *listingDeployStore, stage *Stage, a *appv1alpha1.App) error{
		"a held setting": func(ds *listingDeployStore, stage *Stage, a *appv1alpha1.App) error {
			return (&Tracker{Store: ds}).PatchLocked(ctx, stage, a, store.TriggerSettingsChange, healthCheck)
		},
		// apps.SetSourceAndRegistryCredential's order: the marker alone, then
		// the change it holds.
		"a marker, then its change": func(_ *listingDeployStore, stage *Stage, a *appv1alpha1.App) error {
			base := client.MergeFrom(a.DeepCopy())
			if err := core.HoldForNextDeploy(a, StoredSpec(stage, a)); err != nil {
				return err
			}
			if err := stage.Patch(ctx, a, base); err != nil {
				return err
			}
			base = client.MergeFrom(a.DeepCopy())
			if err := healthCheck(a); err != nil {
				return err
			}
			return stage.Patch(ctx, a, base)
		},
	}
	for saveName, save := range saves {
		for name, tc := range cases {
			t.Run(saveName+"/"+name, func(t *testing.T) {
				cl, a, ds, _ := adoptionFixture(t, nil)
				stamp(t, cl, a, 2, nil)
				stage := NewStage(cl, a)
				if err := save(ds, stage, a.DeepCopy()); err != nil {
					t.Fatal(err)
				}
				live := &appv1alpha1.App{}
				if err := cl.Get(context.Background(), client.ObjectKeyFromObject(a), live); err != nil {
					t.Fatal(err)
				}
				if tc.race != nil {
					tc.race(live)
					live.Generation++
					if err := cl.Update(context.Background(), live); err != nil {
						t.Fatal(err)
					}
				}
				published, err := stage.Publish(context.Background(), nil)
				if err != nil {
					t.Fatal(err)
				}
				if want := strconv.FormatInt(live.Generation+1, 10); published.Spec.HealthCheckPath != "/healthz" || published.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != want {
					t.Fatalf("published spec %+v, annotations %v; want the held change saved and pending at %s", published.Spec, published.Annotations, want)
				}
				if got, want := requestedRelease(t, published), tc.want(published); !reflect.DeepEqual(got, want) {
					t.Fatalf("record %+v, want %+v", got, want)
				}
			})
		}
	}
}
