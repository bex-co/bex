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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/m117: a cancel ends one deploy. Canceling the deploy waiting in the
// latest-pending slot names the older one ahead of it as the release left
// running, and the commit its row records as the one to build. Canceling
// anything else names none, and the cancel settles as it always has: the older
// deploy itself, a pending deploy that brought settings of its own, or one
// behind a rollback the operator has not adopted. A saved-image service names
// its survivor too, and its saved commit is left alone: it builds nothing. So
// is a rollback or --image deploy the operator adopted (w4/666): it is held on
// its own selection, which the saved commit takes no part in.
func TestCancelOfThePendingDeployLeavesTheOlderOneRunning(t *testing.T) {
	ctx := context.Background()
	repoApp := func() *appv1alpha1.App {
		a := sampleApp("web", "srv-1")
		a.Spec.Image, a.Spec.Repo, a.Spec.BuildCommit = "", "https://example.invalid/acme/web.git", "bbb"
		a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}
		return a
	}
	imageApp := func() *appv1alpha1.App {
		a := sampleApp("web", "srv-1")
		a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}
		return a
	}
	shortImageApp := func() *appv1alpha1.App {
		a := imageApp()
		a.Spec.Image = "web:v1"
		return a
	}
	buildSourceApp := func() *appv1alpha1.App {
		a := sampleApp("web", "srv-1")
		a.Spec.Image, a.Spec.Repo = "", ""
		a.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "bds-1", Image: "docker.io/library/nginx:1.27"}
		a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}
		return a
	}
	for name, tc := range map[string]struct {
		app                    *appv1alpha1.App
		olderTrigger, olderImg string
		pendingTrigger         string
		cancelOlder            bool
		adopted                bool
		wantCanceled, wantKept string
		wantCommit             string
	}{
		"a duplicate deploy":                                        {repoApp(), store.TriggerCreate, "", store.TriggerAPI, false, false, "2", "1", "aaa"},
		"a pushed commit":                                           {repoApp(), store.TriggerAPI, "", store.TriggerNewCommit, false, false, "2", "1", "aaa"},
		"a manual deploy":                                           {repoApp(), store.TriggerAPI, "", store.TriggerManual, false, false, "2", "1", "aaa"},
		"a restart of the live commit":                              {repoApp(), store.TriggerAPI, "", store.TriggerRestart, false, false, "2", "1", "aaa"},
		"the older deploy itself":                                   {repoApp(), store.TriggerCreate, "", store.TriggerAPI, true, false, "1", "", "bbb"},
		"a configuration change":                                    {repoApp(), store.TriggerCreate, "", store.TriggerConfigChange, false, false, "2", "", "bbb"},
		"a blueprint sync":                                          {repoApp(), store.TriggerCreate, "", store.TriggerBlueprintSync, false, false, "2", "", "bbb"},
		"a deploy behind a rollback":                                {repoApp(), store.TriggerRollback, "web@sha256:old", store.TriggerAPI, false, false, "2", "", "bbb"},
		"an image-backed service":                                   {imageApp(), store.TriggerCreate, "web:v1", store.TriggerAPI, false, false, "2", "1", ""},
		"an image service's deploy behind an --image deploy":        {imageApp(), store.TriggerAPI, "web@sha256:pinned", store.TriggerAPI, false, false, "2", "", ""},
		"an image service's deploy behind its image, spelled out":   {shortImageApp(), store.TriggerAPI, "docker.io/library/web:v1", store.TriggerAPI, false, false, "2", "1", ""},
		"a pushed commit behind an adopted rollback":                {repoApp(), store.TriggerRollback, "web@sha256:old", store.TriggerNewCommit, false, true, "2", "1", "bbb"},
		"an image service's deploy behind an adopted --image":       {imageApp(), store.TriggerAPI, "web@sha256:pinned", store.TriggerAPI, false, true, "2", "1", ""},
		"a build-source-linked service":                             {buildSourceApp(), store.TriggerCreate, "docker.io/library/nginx:1.27", store.TriggerAPI, false, false, "2", "1", ""},
		"a build-source-linked service with empty row image":        {buildSourceApp(), store.TriggerCreate, "", store.TriggerNewCommit, false, false, "2", "1", ""},
		"a build-source-linked deploy behind an unadopted rollback": {buildSourceApp(), store.TriggerRollback, "docker.io/library/nginx:1.26", store.TriggerAPI, false, false, "2", "", ""},
		"a build-source-linked deploy behind an adopted rollback":   {buildSourceApp(), store.TriggerRollback, "docker.io/library/nginx:1.26", store.TriggerAPI, false, true, "2", "1", ""},
	} {
		t.Run(name, func(t *testing.T) {
			ds := newFakeStore()
			older, _ := ds.CreateDeploy(ctx, "srv-1", tc.olderTrigger, tc.olderImg, 1, store.CommitInfo{Hash: "aaa"}, "")
			// Trigger records a saved-image or build-source service's image on every row (w8/m117, w36/m834).
			pendingImg := tc.app.Spec.Image
			if tc.app.Spec.BuildSource != nil {
				pendingImg = tc.app.Spec.BuildSource.Image
			}
			pending, _ := ds.CreateDeploy(ctx, "srv-1", tc.pendingTrigger, pendingImg, 2, store.CommitInfo{Hash: "bbb"}, "")
			if !pending.OverlapPending {
				t.Fatalf("precondition: the newer deploy waits in the pending slot, got %+v", pending)
			}
			if tc.adopted {
				tc.app.Status.ReleaseGeneration, tc.app.Status.SelectedReleaseGeneration = 1, 1
			}
			svc, cl := newService(ds, tc.app)
			target, other := pending, older
			if tc.cancelOlder {
				target, other = older, pending
			}

			got, err := svc.Cancel(ctx, "web", target.ID)
			if err != nil || got.Status != store.DeployCanceled {
				t.Fatalf("Cancel = %+v, %v; want the deploy canceled", got, err)
			}
			if row, _ := ds.GetDeploy(ctx, "srv-1", other.ID); !store.IsOpenDeployStatus(row.Status) {
				t.Errorf("the other deploy is %s, want it left open", row.Status)
			}
			a := getApp(t, cl, "web")
			if canceled, kept := a.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration],
				a.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration]; canceled != tc.wantCanceled || kept != tc.wantKept {
				t.Errorf("canceled=%q left running=%q, want %q %q", canceled, kept, tc.wantCanceled, tc.wantKept)
			}
			if a.Spec.BuildCommit != tc.wantCommit {
				t.Errorf("saved commit = %q, want %q", a.Spec.BuildCommit, tc.wantCommit)
			}
		})
	}
}

// w8-routine/640: the deploy waiting behind the one in progress is canceled, a
// newer one is requested, and then the one in progress is canceled too. The
// operator has to hear of both, and the newest deploy is left alone.
func TestCancelOfTheDeployInProgressAfterTheWaitingOneReachesTheOperator(t *testing.T) {
	ctx := context.Background()
	a := sampleApp("web", "srv-1")
	a.Annotations = map[string]string{appv1alpha1.AnnotationReleaseGeneration: "2"}
	a.Status.Phase, a.Status.ReleaseGeneration = appv1alpha1.PhaseDeploying, 1
	ds := newFakeStore()
	inProgress, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerCreate, a.Spec.Image, 1, store.CommitInfo{}, "")
	waiting, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerAPI, a.Spec.Image, 2, store.CommitInfo{}, "")
	svc, cl := newService(ds, a)
	cancel := func(id, wantCanceled, wantKept string) {
		t.Helper()
		if got, err := svc.Cancel(ctx, "web", id); err != nil || got.Status != store.DeployCanceled {
			t.Fatalf("Cancel = %+v, %v; want the deploy canceled", got, err)
		}
		app := getApp(t, cl, "web")
		if canceled, kept := app.Annotations[appv1alpha1.AnnotationCanceledReleaseGeneration],
			app.Annotations[appv1alpha1.AnnotationSurvivingReleaseGeneration]; canceled != wantCanceled || kept != wantKept {
			t.Fatalf("canceled=%q left running=%q, want %q %q", canceled, kept, wantCanceled, wantKept)
		}
	}
	cancel(waiting.ID, "2", "1")

	newest, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerAPI, a.Spec.Image, 3, store.CommitInfo{}, "")
	app := getApp(t, cl, "web")
	app.Annotations[appv1alpha1.AnnotationReleaseGeneration] = "3"
	if err := cl.Update(ctx, app); err != nil {
		t.Fatal(err)
	}
	cancel(inProgress.ID, "2", appv1alpha1.NoSurvivingRelease)
	if row, _ := ds.GetDeploy(ctx, "srv-1", newest.ID); !store.IsOpenDeployStatus(row.Status) {
		t.Errorf("the newest deploy is %s, want it left open", row.Status)
	}
	if app := getApp(t, cl, "web"); app.ReleaseCanceled(3) || !app.ReleaseCanceled(1) {
		t.Error("the stamp ends the newest release, or not the one in flight")
	}
}
