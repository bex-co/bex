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
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m991: Render's create-deploy contract, "deploy_only: Deploy the last
// successful build without rebuilding", for a service built from its
// repository, a static site and a service linked to a build source.

const onlyImage = "zot.bex-registry.svc:5000/ws/web:gen-2@sha256:" +
	"2222222222222222222222222222222222222222222222222222222222222222"

// repoServiceBuiltTwice is a repository service whose generation 1 build went
// live and was replaced, whose generation 2 build is live now, and whose
// generation 3 build failed: deploy_only runs generation 2's.
func repoServiceBuiltTwice(t *testing.T) (*fakeStore, *Service, *appv1alpha1.App, store.Deploy) {
	t.Helper()
	ctx := context.Background()
	ds := newFakeStore()
	app := repoApp("web", "srv-1", "main")
	first, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerCreate, "", 1, store.CommitInfo{Hash: "1111111"}, "")
	ds.CloseDeploy(ctx, first.ID, store.DeployLive, clusterRepo+":gen-1@"+digestOld)
	second, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerNewCommit, "", 2, store.CommitInfo{Hash: "2222222", Message: "ship it"}, "")
	ds.CloseDeploy(ctx, second.ID, store.DeployLive, onlyImage)
	ds.CloseDeploy(ctx, first.ID, store.DeployDeactivated, "")
	failed, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerNewCommit, "", 3, store.CommitInfo{Hash: "3333333"}, "")
	ds.CloseDeploy(ctx, failed.ID, store.DeployBuildFailed, "")
	svc, _ := newService(ds, app)
	svc.Commits = &fakeResolver{commit: store.CommitInfo{Hash: "9999999"}, ok: true}
	return ds, svc, app, mustDeploy(t, ds, "srv-1", second.ID)
}

func TestDeployOnlyRedeploysTheLastSuccessfulBuildWithoutBuilding(t *testing.T) {
	ds, svc, _, built := repoServiceBuiltTwice(t)
	resolver := svc.Commits.(*fakeResolver)

	d, err := svc.Trigger(context.Background(), "web", TriggerParams{DeployMode: "deploy_only"})
	if err != nil {
		t.Fatalf("Trigger deploy_only: %v", err)
	}
	// The newest build that went live, not the failed one after it and not the
	// branch head.
	if d.Trigger != store.TriggerAPI || d.CommitID != "2222222" || d.CommitMessage != "ship it" {
		t.Fatalf("deploy = %+v, want an api deploy of %s at the build's own commit 2222222", d, built.ID)
	}
	if d.Status != store.DeployCreated || d.RollbackOf != "" {
		t.Fatalf("deploy = %+v, want a new release that rolls back nothing", d)
	}
	if resolver.calls != 0 {
		t.Errorf("deploy_only resolved the branch head %d times, want 0", resolver.calls)
	}
	got := getApp(t, svc.Client, "web")
	row := mustDeploy(t, ds, "srv-1", d.ID)
	if row.Image != onlyImage {
		t.Fatalf("row image = %q, want the build's image %q", row.Image, onlyImage)
	}
	sel := got.Spec.ReleaseConfig
	if sel == nil || sel.Image != onlyImage || sel.Generation != row.Generation || sel.StaticPrefix != "" {
		t.Fatalf("release selection = %+v, want the stored image bound to release %d", sel, row.Generation)
	}
	if got.Spec.RestartedAt == "" || got.Spec.Repo == "" || got.Spec.Image != "" || got.Spec.BuildCommit != "" {
		t.Fatalf("saved settings = restartedAt %q repo %q image %q buildCommit %q, want the repository kept and no build pinned",
			got.Spec.RestartedAt, got.Spec.Repo, got.Spec.Image, got.Spec.BuildCommit)
	}
	if row.Repo != "" || row.Branch != "" {
		t.Errorf("row records repo %q branch %q, want none (nothing is built from it)", row.Repo, row.Branch)
	}
}

func TestDeployOnlyIsRecordedAsTheTriggerThatAskedForIt(t *testing.T) {
	_, svc, _, _ := repoServiceBuiltTwice(t)
	d, err := svc.TriggerManual(context.Background(), "web", TriggerParams{DeployMode: "deploy_only"})
	if err != nil || d.Trigger != store.TriggerManual {
		t.Fatalf("manual deploy_only = %+v (err %v), want trigger manual", d, err)
	}
}

// With no build to redeploy the trigger is refused and opens nothing: a new
// service, and one whose only builds failed.
func TestDeployOnlyWithNoStoredBuildIsRefusedAndOpensNoDeploy(t *testing.T) {
	ctx := context.Background()
	ds := newFakeStore()
	failed, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerCreate, "", 1, store.CommitInfo{Hash: "1111111"}, "")
	ds.CloseDeploy(ctx, failed.ID, store.DeployBuildFailed, "")
	svc, cl := newService(ds, repoApp("web", "srv-1", "main"))
	before := getApp(t, cl, "web")

	for name, fs := range map[string]*fakeStore{"failed builds only": ds, "never deployed": newFakeStore()} {
		svc.Store = fs
		_, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
		if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "deploy_only") || !strings.Contains(err.Error(), "build_and_deploy") {
			t.Fatalf("%s: err = %v, want a bad request naming deploy_only and build_and_deploy", name, err)
		}
	}
	if rows := ds.byApp["srv-1"]; len(rows) != 1 {
		t.Fatalf("refused triggers left %d deploy rows, want the one failed build", len(rows))
	}
	if got := getApp(t, cl, "web"); got.ResourceVersion != before.ResourceVersion {
		t.Fatal("a refused deploy_only changed the App")
	}
}

// A build the registry no longer holds cannot be redeployed; the newest one it
// still holds is.
func TestDeployOnlySkipsABuildThatIsNoLongerStored(t *testing.T) {
	svc, _, app, _, prev, _ := storedBuildFixture(t)
	app.Status.StoredImages = &appv1alpha1.StoredImagesStatus{Generation: 3, Digests: []string{digestPrev}}
	app.Status.ImageDigest = nil
	cl := fakeClient(app)
	svc.Client = cl

	d, err := svc.Trigger(context.Background(), "web", TriggerParams{DeployMode: "deploy_only"})
	if err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if want, got := mustDeployImage(t, svc, prev.ID), mustDeployImage(t, svc, d.ID); got != want {
		t.Fatalf("deploy image = %q, want the newest stored build %q", got, want)
	}
}

// mustDeployImage is the image row id recorded: a live row's resolved image,
// a new deploy's chosen image.
func mustDeployImage(t *testing.T, svc *Service, id string) string {
	t.Helper()
	d, err := svc.Store.GetDeploy(context.Background(), "srv-1", id)
	if err != nil {
		t.Fatal(err)
	}
	if d.ResolvedImage != "" {
		return d.ResolvedImage
	}
	return d.Image
}

// The build-field mixes Render refuses stay refused, on a repository service
// too.
func TestDeployOnlyKeepsRefusingBuildFieldMixes(t *testing.T) {
	_, svc, _, _ := repoServiceBuiltTwice(t)
	for name, p := range map[string]TriggerParams{
		"commitId":   {DeployMode: "deploy_only", CommitID: "deadbeef"},
		"imageUrl":   {DeployMode: "deploy_only", ImageURL: "web:v9"},
		"clearCache": {DeployMode: "deploy_only", ClearCache: "clear"},
	} {
		if _, err := svc.Trigger(context.Background(), "web", p); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s: err = %v, want a bad request", name, err)
		}
	}
}

// A static site redeploys the publication it retained for its last live
// deploy; with none retained it is refused.
func TestDeployOnlyRedeploysAStaticSitesRetainedPublication(t *testing.T) {
	ds := newFakeStore()
	_, live := liveStaticDeploys(t, ds)
	app := staticSite()
	svc, cl := newService(ds, app, staticRecord(app, live.Generation, "tea-1/site/rev-2/"))

	d, err := svc.Trigger(context.Background(), "site", TriggerParams{DeployMode: "deploy_only"})
	if err != nil {
		t.Fatalf("Trigger deploy_only: %v", err)
	}
	if d.Trigger != store.TriggerAPI || d.CommitID != "28aa2ab7" {
		t.Fatalf("deploy = %+v, want an api deploy at the published commit", d)
	}
	sel := getApp(t, cl, "site").Spec.ReleaseConfig
	if sel == nil || sel.StaticPrefix != "tea-1/site/rev-2/" {
		t.Fatalf("selection = %+v, want the retained rev-2 publication", sel)
	}

	bare, _ := newService(ds, staticSite())
	if _, err := bare.Trigger(context.Background(), "site", TriggerParams{DeployMode: "deploy_only"}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("static site with no retained publication: err = %v, want a bad request", err)
	}
}

// A service linked to a build source builds nothing itself: deploy_only ships
// the source's current build, as every deploy of it does.
func TestDeployOnlyOnABuildSourceLinkedServiceShipsTheCurrentBuild(t *testing.T) {
	ds := newFakeStore()
	svc, cl := newService(ds, builtCarrier("bds-1", "zot/src@sha256:new"), linkedService("web", "srv-1", "bds-1", "zot/src@sha256:old", false))
	if _, err := svc.Trigger(context.Background(), "web", TriggerParams{DeployMode: "deploy_only"}); err != nil {
		t.Fatalf("Trigger deploy_only: %v", err)
	}
	if link := getApp(t, cl, "web").Spec.BuildSource; link == nil || link.Image != "zot/src@sha256:new" {
		t.Fatalf("link = %+v, want the source's current build", link)
	}
}

// REST answers 201 for the deploy and 400 when there is no build, GraphQL and
// MCP give the same answers (the shared validator and verb).
func TestDeployOnlyAgreesOnRESTGraphQLAndMCP(t *testing.T) {
	for _, adapter := range []string{"REST", "GraphQL", "MCP"} {
		t.Run(adapter, func(t *testing.T) {
			_, svc, _, _ := repoServiceBuiltTwice(t)
			if ok, msg := triggerVia(t, svc, adapter, map[string]string{"deployMode": "deploy_only"}); !ok {
				t.Fatalf("deploy_only refused: %s", msg)
			}
			empty, _ := newService(newFakeStore(), repoApp("web", "srv-1", "main"))
			if ok, msg := triggerVia(t, empty, adapter, map[string]string{"deployMode": "deploy_only"}); ok || !strings.Contains(msg, "build_and_deploy") {
				t.Fatalf("deploy_only with no build: ok=%v msg=%q, want the refusal", ok, msg)
			}
		})
	}
}

func TestRESTDeployOnlyOnARepoServiceIs201(t *testing.T) {
	_, svc, _, _ := repoServiceBuiltTwice(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest("POST", "/v1/services/web/deploys", strings.NewReader(`{"deployMode":"deploy_only"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("deploy_only: code=%d body=%s, want 201", rec.Code, rec.Body)
	}
}

// Under Render's Wait a deploy_only behind a deploy in flight leaves it to
// finish (REST's 202 is the queued status), then runs on the build chosen when
// it opens.
func TestDeployOnlyWaitsForTheDeployInFlightThenRuns(t *testing.T) {
	ctx := context.Background()
	ds, svc := repoServiceRollingOut(t)
	before := getApp(t, svc.Client, "web")

	d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
	if err != nil || d.Status != store.DeployQueued || d.Trigger != store.TriggerAPI || rowOf(t, ds, d.ID).Image != onlyImage {
		t.Fatalf("deploy_only behind a deploy = %+v (err %v), want queued showing the stored build", d, err)
	}
	if got := getApp(t, svc.Client, "web"); got.ResourceVersion != before.ResourceVersion {
		t.Fatal("a waiting deploy_only changed the App")
	}

	settle(t, ds, svc, "dep-flight")
	got := getApp(t, svc.Client, "web")
	if got.Spec.ReleaseConfig == nil || got.Spec.ReleaseConfig.Image != onlyImage {
		t.Fatalf("after the deploy settled: selection %+v, want the stored build %s", got.Spec.ReleaseConfig, onlyImage)
	}
	if row := rowOf(t, ds, d.ID); row.Status != store.DeployCreated || row.Deferred || row.Generation == 0 {
		t.Fatalf("deploy_only row = %+v, want %s itself promoted to a release", row, d.ID)
	}
}

// repoServiceRollingOut is a repository service whose stored build is live and
// whose next deploy is in flight.
func repoServiceRollingOut(t *testing.T) (deferringStore, *Service) {
	t.Helper()
	ctx := context.Background()
	ds := newDeferringStore()
	app := repoApp("web", "srv-1", "main")
	first, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerCreate, "", 1, store.CommitInfo{Hash: "1111111"}, "")
	ds.CloseDeploy(ctx, first.ID, store.DeployLive, onlyImage)
	flight, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerNewCommit, "", 2, store.CommitInfo{Hash: "2222222"}, "")
	ds.set(flight.ID, func(d *store.Deploy) { d.ID, d.Status = "dep-flight", store.DeployUpdateInProgress })
	app.Generation = 2
	app.Status.ReleaseGeneration = 2
	return ds, &Service{Base: &core.Base{Client: generationBumpingClient(app), Namespace: "default", Clock: fixedNow}, Store: ds}
}

// w6/m609 on deploy_only: a paid plan saved through Render's Update Service on
// a service the Free instance hours suspended applies with the deploy that
// opens a release on the saved spec — deploy_only opens one, so it lifts the
// suspension exactly as build_and_deploy does (store resume, App lift, one
// billing suspender_removed) and runs the stored build. A service still saved
// on Free stays refused.
func TestDeployOnlyAppliesASavedPaidPlanOverTheFreeHoursSuspension(t *testing.T) {
	ctx := context.Background()
	suspended := func(name, id, saved string) *appv1alpha1.App {
		a := repoApp(name, id, "main")
		a.Spec.Tier, a.Spec.Suspended = saved, true
		a.Annotations = map[string]string{core.AnnotFreeHoursSuspended: "2026-11"}
		a.Status.ServedTier = "free"
		return a
	}
	seedStoredBuild := func(t *testing.T, ds *fakeStore, id string) {
		t.Helper()
		first, _ := ds.CreateDeploy(ctx, id, store.TriggerCreate, "", 1, store.CommitInfo{Hash: "1111111"}, "")
		ds.CloseDeploy(ctx, first.ID, store.DeployLive, onlyImage)
	}
	t.Run("lifts and runs the stored build", func(t *testing.T) {
		ds := newFakeStore()
		seedStoredBuild(t, ds, "srv-1")
		svc, cl := newService(ds, suspended("web", "srv-1", "starter"))

		d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
		if err != nil {
			t.Fatalf("deploy_only over the saved paid plan: %v", err)
		}
		if row := mustDeploy(t, ds, "srv-1", d.ID); row.Image != onlyImage {
			t.Fatalf("row image = %q, want the stored build %q", row.Image, onlyImage)
		}
		got := getApp(t, cl, "web")
		if got.Spec.Suspended || got.Annotations[core.AnnotFreeHoursSuspended] != "" {
			t.Fatalf("suspended %v annotations %v; want the suspension lifted with the release", got.Spec.Suspended, got.Annotations)
		}
		if len(ds.resumed) != 1 || ds.resumed[0] != "srv-1" {
			t.Fatalf("store resumes = %v, want srv-1", ds.resumed)
		}
		var lifts []store.ServiceEventFact
		for _, f := range ds.facts {
			if f.Type == store.EventFactSuspenderRemoved || f.Type == store.EventFactSuspenderAdded {
				lifts = append(lifts, f)
			}
		}
		if len(lifts) != 1 || lifts[0].Type != store.EventFactSuspenderRemoved || lifts[0].ReasonCode != core.SuspenderBilling {
			t.Fatalf("suspender facts = %+v, want one billing suspender_removed", lifts)
		}
	})
	t.Run("still refused without a saved paid plan", func(t *testing.T) {
		ds := newFakeStore()
		seedStoredBuild(t, ds, "srv-1")
		svc, cl := newService(ds, suspended("web", "srv-1", "free"))
		before := getApp(t, cl, "web")

		if _, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"}); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("deploy_only while still saved on Free: want core.ErrConflict, got %v", err)
		}
		if got := getApp(t, cl, "web"); !got.Spec.Suspended || got.ResourceVersion != before.ResourceVersion {
			t.Fatal("a refused deploy_only must leave the suspension alone")
		}
		if len(ds.resumed) != 0 {
			t.Fatalf("store resumes = %v, want none", ds.resumed)
		}
	})
}

// REST answers Render's 202 "Queued" for the wait, and no deploy opens twice.
func TestRESTDeployOnlyBehindADeployInFlightIs202(t *testing.T) {
	ds, svc := repoServiceRollingOut(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest("POST", "/v1/services/web/deploys", strings.NewReader(`{"deployMode":"deploy_only"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("deploy_only behind a deploy: code=%d body=%s, want 202", rec.Code, rec.Body)
	}
	queued := 0
	for _, d := range ds.byApp["srv-1"] {
		if d.Status == store.DeployQueued {
			queued++
		}
	}
	if queued != 1 {
		t.Fatalf("%d queued rows, want the one waiting deploy_only", queued)
	}
}
