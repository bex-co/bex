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
	"fmt"
	"strconv"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// TestBlueprintSyncOnSuspendedServiceHoldsTheDeploy (w4/366): a Blueprint
// sync that changes a suspended service persists the intent and spec and
// writes the pending-source hold — no release stamp, no deploy row, no
// commit resolution, no restartedAt bump — like every other release-rolling
// writer since w4/m234. The running-service control still stamps the
// release and opens exactly one Blueprint deploy row.
func TestBlueprintSyncOnSuspendedServiceHoldsTheDeploy(t *testing.T) {
	for name, tc := range map[string]struct {
		suspended  bool
		wantRows   int
		wantHold   string
		wantStamp  string
		wantCommit string
	}{
		"suspended is held": {suspended: true, wantRows: 0, wantHold: "8", wantStamp: "7", wantCommit: "oldsha"},
		"running deploys":   {suspended: false, wantRows: 1, wantHold: "", wantStamp: "8", wantCommit: ""},
	} {
		t.Run(name, func(t *testing.T) {
			existing := blueprintIntentApp(true)
			existing.Spec.Suspended = tc.suspended
			existing.Spec.StartCommand = "node old.js"
			existing.Spec.BuildCommit = "oldsha"
			existing.Spec.RestartedAt = "2026-01-01T00:00:00Z"
			existing.Annotations = map[string]string{
				appv1alpha1.AnnotationReleaseGeneration: "7",
			}
			cl := fakeClient(existing)
			rec := &recordingStore{}
			svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: rec}
			final := existing.DeepCopy()
			final.Spec.StartCommand = "node new.js"

			if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: existing.Name}, existing, final, stackChanges{specChanged: true}); err != nil {
				t.Fatal(err)
			}
			if len(rec.deployCalls) != tc.wantRows {
				t.Errorf("deploy rows = %d, want %d", len(rec.deployCalls), tc.wantRows)
			}
			stored := &appv1alpha1.App{}
			if err := cl.Get(context.Background(), client.ObjectKeyFromObject(existing), stored); err != nil {
				t.Fatal(err)
			}
			if stored.Spec.StartCommand != "node new.js" {
				t.Errorf("start command = %q, want the synced value persisted", stored.Spec.StartCommand)
			}
			if got := stored.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; got != tc.wantHold {
				t.Errorf("pending-source hold = %q, want %q", got, tc.wantHold)
			}
			if got := stored.Annotations[appv1alpha1.AnnotationReleaseGeneration]; got != tc.wantStamp {
				t.Errorf("release stamp = %q, want %q", got, tc.wantStamp)
			}
			if tc.suspended {
				if stored.Spec.BuildCommit != tc.wantCommit {
					t.Errorf("build commit = %q, want %q (no commit resolution while held)", stored.Spec.BuildCommit, tc.wantCommit)
				}
				if stored.Spec.RestartedAt != "2026-01-01T00:00:00Z" {
					t.Errorf("restartedAt = %q, want the prior value (no bump while held)", stored.Spec.RestartedAt)
				}
			}
		})
	}
}

// TestABlueprintSyncThatOnlySavesDecidesItsHoldAgainstTheLiveApp is w36/030: a
// sync only saves on a suspended service and on one waiting for its
// repository's first commit, and either can take a deploy before the sync has
// written the App: a Resume's, one right after a resume that opened none, or
// the first push's. The sync's change is held behind that deploy, whose spec is
// on record, and nothing the deploy or the resume wrote is put back.
func TestABlueprintSyncThatOnlySavesDecidesItsHoldAgainstTheLiveApp(t *testing.T) {
	suspended := func(a *appv1alpha1.App) {
		a.Spec.Suspended = true
		resourcemeta.StampRelease(a, 7, time.Now())
		a.Status.ReleaseGeneration = 7
	}
	waiting := func(a *appv1alpha1.App) {
		metav1.SetMetaDataAnnotation(&a.ObjectMeta, appv1alpha1.AnnotationRepoEmpty, "true")
	}
	deploy := func(a *appv1alpha1.App) {
		a.Generation++
		resourcemeta.StampRelease(a, a.Generation, time.Now())
		delete(a.Annotations, appv1alpha1.AnnotationRepoEmpty)
		a.Spec.RestartedAt = "2026-12-23T18:30:00Z"
		a.Spec.BuildCommit = "the-old-branch-tip"
	}
	resumeAtOnce := func(a *appv1alpha1.App) {
		a.Generation++
		a.Spec.Suspended = false
	}
	races := map[string]struct {
		state, race func(a *appv1alpha1.App)
		pending     string
		recorded    int64 // the release the record is for; 0 for no record
	}{
		"suspended, no race":                   {state: suspended, race: func(*appv1alpha1.App) {}, pending: "8"},
		"suspended, resumed without a deploy":  {state: suspended, race: resumeAtOnce, pending: "9"},
		"suspended, resumed and then deployed": {state: suspended, race: func(a *appv1alpha1.App) { resumeAtOnce(a); deploy(a) }, pending: "10", recorded: 9},
		"suspended, a Resume's deploy": {state: suspended, race: func(a *appv1alpha1.App) {
			deploy(a)
			a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = strconv.FormatInt(a.Generation, 10)
		}, pending: "9", recorded: 8},
		"waiting, no race":               {state: waiting, race: func(*appv1alpha1.App) {}, pending: "8"},
		"waiting, the first push deploy": {state: waiting, race: deploy, pending: "9", recorded: 8},
	}
	syncs := map[string]struct {
		writes int // a source change marks the App before its row
		change func(spec *appv1alpha1.AppSpec)
	}{
		"a setting":    {writes: 1, change: func(spec *appv1alpha1.AppSpec) { spec.StartCommand = "node new.js" }},
		"a branch":     {writes: 2, change: func(spec *appv1alpha1.AppSpec) { spec.Branch = "release" }},
		"a repository": {writes: 2, change: func(spec *appv1alpha1.AppSpec) { spec.Repo = "https://github.com/expressjs/express" }},
	}
	for syncName, sync := range syncs {
		for raceName, tc := range races {
			for write := 1; write <= sync.writes; write++ {
				t.Run(fmt.Sprintf("%s/%s/before write %d", syncName, raceName, write), func(t *testing.T) {
					app := blueprintIntentApp(true)
					app.Spec.Repo = checksRepo
					app.Spec.BuildCommit, app.Spec.CloneSecret = "an-earlier-tip", "bex-clone-own-source"
					tc.state(app)
					st := &recordingStore{}
					svc, cl := newService(st, app)
					svc.Commits = &emptyRepoCommits{empty: true}
					key := client.ObjectKeyFromObject(app)
					var requested, stored appv1alpha1.App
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
					existing := getApp(t, cl, app.Name)
					final := existing.DeepCopy()
					sync.change(&final.Spec)
					if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: app.Name}, existing, final, stackChanges{specChanged: true}); err != nil {
						t.Fatal(err)
					}
					if n < sync.writes || len(st.deployCalls) != 0 {
						t.Fatalf("App writes %d, deploy rows %d; want at least %d and none", n, len(st.deployCalls), sync.writes)
					}
					if err := cl.Get(context.Background(), key, &stored); err != nil {
						t.Fatal(err)
					}
					want := *requested.Spec.DeepCopy()
					sync.change(&want)
					if want.Repo != requested.Spec.Repo {
						want.CloneSecret = ""
					}
					if want.Repo != requested.Spec.Repo || want.Branch != requested.Spec.Branch {
						want.BuildCommit = ""
					}
					if !apiequality.Semantic.DeepEqual(stored.Spec, want) {
						t.Errorf("spec = %+v\nwant the sync's own change on the live one: %+v", stored.Spec, want)
					}
					if !apiequality.Semantic.DeepEqual(existing.Spec, stored.Spec) {
						t.Errorf("the apply goes on with %+v, want the App it wrote %+v", existing.Spec, stored.Spec)
					}
					for _, kept := range []string{appv1alpha1.AnnotationReleaseGeneration, appv1alpha1.AnnotationResumeReleaseGeneration, appv1alpha1.AnnotationRepoEmpty} {
						if got, want := stored.Annotations[kept], requested.Annotations[kept]; got != want {
							t.Errorf("%s = %q, want the live %q", kept, got, want)
						}
					}
					if got := stored.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; got != tc.pending {
						t.Errorf("pending generation = %q, want %s: the change waits for the next deploy", got, tc.pending)
					}
					rec, err := appv1alpha1.RequestedReleaseOf(&stored)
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
