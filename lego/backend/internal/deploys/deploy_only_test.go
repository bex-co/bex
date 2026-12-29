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
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w4/m991, w7/124: Render's deploy_only deploys the commit of the service's
// newest deploy, on a stored build when there is one, for a service built from
// its repository and a static site; a service linked to a build source ships the
// source's current build.

const onlyImage = "zot.bex-registry.svc:5000/ws/web:gen-2@sha256:" +
	"2222222222222222222222222222222222222222222222222222222222222222"

// repoServiceBuiltTwice is a repository service whose generation 1 build went
// live and was replaced, and whose generation 2 build is live now, its newest
// deploy: deploy_only runs generation 2's.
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
	svc, _ := newService(ds, app)
	svc.Commits = &fakeResolver{commit: store.CommitInfo{Hash: "9999999"}, ok: true}
	return ds, svc, app, mustDeploy(t, ds, "srv-1", second.ID)
}

func TestDeployOnlyRedeploysTheNewestDeploysBuildWithoutBuilding(t *testing.T) {
	ds, svc, _, built := repoServiceBuiltTwice(t)
	resolver := svc.Commits.(*fakeResolver)

	d, err := svc.Trigger(context.Background(), "web", TriggerParams{DeployMode: "deploy_only"})
	if err != nil {
		t.Fatalf("Trigger deploy_only: %v", err)
	}
	// Not the branch head.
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

// deploy_only builds the newest deploy's commit when no build of it is stored,
// as a standard deploy of that commit, and picks its stored build whatever
// became of that deploy (w7/124).
func TestDeployOnlyShipsTheNewestDeploysCommit(t *testing.T) {
	const builtImage = clusterRepo + ":gen-4@" + digestPrev
	ctx := context.Background()
	repo := "https://github.com/a/app"
	open := func(ds *fakeStore, trigger, commit string, chosen bool, change func(*store.Deploy)) {
		d, _ := ds.CreateDeploy(ctx, "srv-1", trigger, "", 4, store.CommitInfo{Hash: commit, Message: "newer", Chosen: chosen}, "")
		for i := range ds.byApp["srv-1"] {
			if row := &ds.byApp["srv-1"][i]; row.ID == d.ID {
				row.Repo, row.CommitChosen = repo, chosen
				change(row)
			}
		}
	}
	ended := func(status string) func(*store.Deploy) { return func(d *store.Deploy) { d.Status = status } }
	// waited is a deploy canceled while it waited, which recorded no commit.
	waited := func(req store.DeferredRequest) func(*store.Deploy) {
		return func(d *store.Deploy) {
			d.Status, d.Deferred, d.Commit, d.CommitMessage, d.Generation, d.Request = store.DeployCanceled, true, "", "", 0, req
		}
	}
	for _, tc := range []struct {
		name   string
		newest func(*fakeStore, *appv1alpha1.App)
		builds string // the commit it builds, "" for none
		image  string // the stored build it runs
		commit string // the commit its deploy names
		chosen bool
	}{
		{name: "failed its build", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			open(ds, store.TriggerNewCommit, "3333333", false, ended(store.DeployBuildFailed))
		}, builds: "3333333", commit: "3333333"},
		{name: "was canceled, its commit chosen", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			open(ds, store.TriggerAPI, "3333333", true, ended(store.DeployCanceled))
		}, builds: "3333333", commit: "3333333", chosen: true},
		{name: "failed, of a commit built before", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			open(ds, store.TriggerAPI, "1111111", true, ended(store.DeployBuildFailed))
		}, image: clusterRepo + ":gen-1@" + digestOld, commit: "1111111"},
		{name: "built, and then failed to roll out", newest: func(ds *fakeStore, a *appv1alpha1.App) {
			open(ds, store.TriggerNewCommit, "3333333", false, ended(store.DeployUpdateFailed))
			a.Status.ReleaseGeneration, a.Status.ArtifactImage = 4, builtImage
		}, image: builtImage, commit: "3333333"},
		{name: "built for another runtime, and then failed to roll out", newest: func(ds *fakeStore, a *appv1alpha1.App) {
			open(ds, store.TriggerNewCommit, "3333333", false, func(d *store.Deploy) { d.Status, d.Runtime = store.DeployUpdateFailed, "node" })
			a.Status.ReleaseGeneration, a.Status.ArtifactImage = 4, builtImage
		}, builds: "3333333", commit: "3333333"},
		{name: "a push canceled while it waited", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			open(ds, store.TriggerNewCommit, "", false, waited(store.DeferredRequest{CommitID: "9999999", ShipsCode: true, Pushed: true}))
		}, builds: "9999999", commit: "9999999"},
		{name: "a chosen commit canceled while it waited", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			open(ds, store.TriggerAPI, "", false, waited(store.DeferredRequest{CommitID: "9999999", ShipsCode: true}))
		}, builds: "9999999", commit: "9999999", chosen: true},
		{name: "a Restart canceled while it waited", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			open(ds, store.TriggerRestart, "", false, waited(store.DeferredRequest{}))
		}, image: onlyImage, commit: "2222222"},
		{name: "a rollback canceled while it waited", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			first := ds.byApp["srv-1"][len(ds.byApp["srv-1"])-1].ID
			open(ds, store.TriggerRollback, "", false, func(d *store.Deploy) {
				waited(store.DeferredRequest{})(d)
				d.Repo, d.RollbackOf = "", first
			})
		}, image: clusterRepo + ":gen-1@" + digestOld, commit: "1111111"},
		{name: "of a repository the service has left", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			open(ds, store.TriggerNewCommit, "3333333", false, func(d *store.Deploy) { d.Status, d.Repo = store.DeployCanceled, "https://github.com/a/old" })
		}, image: onlyImage, commit: "2222222"},
		{name: "recorded no commit", newest: func(ds *fakeStore, _ *appv1alpha1.App) {
			open(ds, store.TriggerNewCommit, "", false, ended(store.DeployBuildFailed))
		}, image: onlyImage, commit: "2222222"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds, _, app, _ := repoServiceBuiltTwice(t)
			app.Spec.Repo = repo
			tc.newest(ds, app)
			svc, cl := newService(ds, app)
			svc.Commits = &fakeResolver{commit: store.CommitInfo{Hash: "9999999"}, ok: true}

			d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
			if err != nil {
				t.Fatalf("deploy_only: %v", err)
			}
			spec, row := getApp(t, cl, "web").Spec, mustDeploy(t, ds, "srv-1", d.ID)
			image := ""
			if spec.ReleaseConfig != nil {
				image = spec.ReleaseConfig.Image
			}
			if image != tc.image || spec.BuildCommit != tc.builds {
				t.Errorf("it runs image %q and builds %q, want %q and %q", image, spec.BuildCommit, tc.image, tc.builds)
			}
			if d.CommitID != tc.commit || row.CommitChosen != tc.chosen || d.Trigger != store.TriggerAPI {
				t.Errorf("deploy = %+v (commit chosen: %v), want an api deploy of %s, chosen: %v", d, row.CommitChosen, tc.commit, tc.chosen)
			}
		})
	}
}

// A service that never went live is refused, and the trigger opens nothing: a
// new service, and one whose only builds failed.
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

// A build the registry no longer holds cannot be redeployed. With no commit
// recorded to build again, the newest one it still holds is.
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

// A build built for another runtime cannot run under the service's saved
// settings, so deploy_only skips it exactly as the rollback verb refuses it
// (restoreRefusal, w41/m5): its commit is built again, or with none recorded
// the newest matching-runtime build is redeployed.
func TestDeployOnlySkipsABuildBuiltForAnotherRuntime(t *testing.T) {
	ctx := context.Background()
	newRuntimeService := func(t *testing.T, builds []struct {
		runtime string
		gen     int64
		image   string
	}) (*Service, *fakeStore) {
		t.Helper()
		ds := newFakeStore()
		app := sampleApp("web", "srv-1")
		app.Spec.Image, app.Spec.Repo, app.Spec.Runtime = "", "https://github.com/a/app", "docker"
		var last store.Deploy
		for _, b := range builds {
			last = builtDeploy(t, ds, b.runtime, b.gen, b.image)
		}
		app.Status.Image = last.ResolvedImage
		app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: last.Generation, Digest: last.PulledDigest()}
		svc, _ := newService(ds, app)
		return svc, ds
	}

	t.Run("skips the newest build built for another runtime", func(t *testing.T) {
		svc, _ := newRuntimeService(t, []struct {
			runtime string
			gen     int64
			image   string
		}{
			{"docker", 1, clusterRepo + ":gen-1@" + digestOld},
			{"node", 2, clusterRepo + ":gen-2@" + digestLive},
		})
		d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
		if err != nil {
			t.Fatalf("deploy_only: %v", err)
		}
		if got, want := mustDeployImage(t, svc, d.ID), clusterRepo+":gen-1@"+digestOld; got != want {
			t.Fatalf("deploy image = %q, want the newest build for the service's runtime %q", got, want)
		}
	})

	t.Run("builds the commit again when only a build of another runtime went live", func(t *testing.T) {
		svc, ds := newRuntimeService(t, []struct {
			runtime string
			gen     int64
			image   string
		}{{"node", 1, clusterRepo + ":gen-1@" + digestOld}})
		d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
		if err != nil {
			t.Fatalf("deploy_only: %v", err)
		}
		spec, row := getApp(t, svc.Client, "web").Spec, mustDeploy(t, ds, "srv-1", d.ID)
		if spec.ReleaseConfig != nil || spec.BuildCommit != d.CommitID || d.CommitID == "" || row.Runtime != "docker" {
			t.Fatalf("it builds %q, selects %+v and records runtime %q, want commit %q built for docker", spec.BuildCommit, spec.ReleaseConfig, row.Runtime, d.CommitID)
		}
	})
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
// deploy; with none retained it publishes that deploy's commit again.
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

	bare, cl := newService(ds, staticSite())
	if _, err := bare.Trigger(context.Background(), "site", TriggerParams{DeployMode: "deploy_only"}); err != nil {
		t.Fatalf("static site with no retained publication: %v", err)
	}
	if spec := getApp(t, cl, "site").Spec; spec.ReleaseConfig != nil || spec.BuildCommit != "28aa2ab7" {
		t.Fatalf("it selects %+v and publishes %q, want commit 28aa2ab7", spec.ReleaseConfig, spec.BuildCommit)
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
// finish (REST's 202 is the queued status), then runs the code chosen when it
// opens: the commit of the deploy it waited for, whether that one went live,
// failed or was canceled.
func TestDeployOnlyWaitsForTheDeployInFlightThenRuns(t *testing.T) {
	ctx := context.Background()
	ds, svc := repoServiceRollingOut(t)
	before := getApp(t, svc.Client, "web")

	d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
	if err != nil || d.Status != store.DeployQueued || d.Trigger != store.TriggerAPI || rowOf(t, ds, d.ID).Image != "" {
		t.Fatalf("deploy_only behind a deploy = %+v (err %v), want queued with no build chosen", d, err)
	}
	if got := getApp(t, svc.Client, "web"); got.ResourceVersion != before.ResourceVersion {
		t.Fatal("a waiting deploy_only changed the App")
	}

	ds.set("dep-flight", func(d *store.Deploy) { d.Status = store.DeployCanceled })
	if err := (&DeferredDeployWorker{Svc: svc}).tick(ctx); err != nil {
		t.Fatal(err)
	}
	if spec := getApp(t, svc.Client, "web").Spec; spec.ReleaseConfig != nil || spec.BuildCommit != "2222222" {
		t.Fatalf("after the deploy was canceled: it selects %+v and builds %q, want its commit 2222222", spec.ReleaseConfig, spec.BuildCommit)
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
	if rec.Body.Len() != 0 {
		t.Fatalf("202 Queued body = %q, want empty (Render create_deploy 202)", rec.Body.String())
	}
}

// w35/m1087: a deploy_only queued behind a deploy in flight that succeeds with
// a newer build ships THAT newly live build when the deferred worker opens it,
// updating the row's image and commit to match what is live at start time.
func TestDeployOnlyQueuedShipsTheBuildLiveWhenItStarts(t *testing.T) {
	const newerImage = "zot.bex-registry.svc:5000/ws/web:gen-3@sha256:" +
		"3333333333333333333333333333333333333333333333333333333333333333"
	ctx := context.Background()
	ds, svc := repoServiceRollingOut(t)

	d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
	if err != nil || d.Status != store.DeployQueued {
		t.Fatalf("queued deploy_only = %+v (err %v), want queued", d, err)
	}
	// The in-flight deploy finishes live with a newer build while deploy_only waits.
	ds.set("dep-flight", func(row *store.Deploy) {
		row.Status = store.DeployLive
		row.ResolvedImage = newerImage
	})
	if err := (&DeferredDeployWorker{Svc: svc}).tick(ctx); err != nil {
		t.Fatal(err)
	}
	got := getApp(t, svc.Client, "web")
	if got.Spec.ReleaseConfig == nil || got.Spec.ReleaseConfig.Image != newerImage {
		t.Fatalf("release selection = %+v, want the newly live build %s", got.Spec.ReleaseConfig, newerImage)
	}
	row := rowOf(t, ds, d.ID)
	if row.Status != store.DeployCreated || row.Deferred || row.Image != newerImage || row.Commit != "2222222" {
		t.Fatalf("promoted row = %+v, want created on %s at commit 2222222", row, newerImage)
	}
}

// w35/m1087: deploy_only on a non-static Git service rolls the stored build
// with the service's current saved settings, activating staged env-group links
// and save-only env/secret-file projections (immediately and after deferring).
// Static sites keep staged build-time projections pending until a rebuild, and
// Rollback/Restart keep leaving staged projections untouched.
func TestDeployOnlyActivatesSavedRuntimeProjectionsAndGroupLinks(t *testing.T) {
	const (
		envSecret   = "web-env"
		filesSecret = "web-files"
		groupEnv    = "evg-1-env"
		groupFiles  = "evg-1-files"
	)
	stagePending := func(a *appv1alpha1.App) {
		if a.Annotations == nil {
			a.Annotations = map[string]string{}
		}
		a.Annotations[appv1alpha1.PendingEnvSecretAnnotation] = envSecret
		a.Annotations[appv1alpha1.PendingFilesSecretAnnotation] = filesSecret
		rollout.StageGroupLink(a, groupEnv, groupFiles, true)
	}

	t.Run("immediate non-static deploy_only activates staged projections and group links", func(t *testing.T) {
		ds, _, app, _ := repoServiceBuiltTwice(t)
		stagePending(app)
		svc, cl := newService(ds, app)

		if _, err := svc.Trigger(context.Background(), "web", TriggerParams{DeployMode: "deploy_only"}); err != nil {
			t.Fatalf("Trigger deploy_only: %v", err)
		}
		after := getApp(t, cl, "web")
		if after.Spec.EnvFromSecret != envSecret || !slices.Contains(after.Spec.FilesFromSecrets, filesSecret) {
			t.Fatalf("runtime projections = env:%q files:%v, want %q and %q", after.Spec.EnvFromSecret, after.Spec.FilesFromSecrets, envSecret, filesSecret)
		}
		if !slices.Contains(after.Spec.EnvFromSecrets, groupEnv) || !slices.Contains(after.Spec.FilesFromSecrets, groupFiles) {
			t.Fatalf("group links = env:%v files:%v, want %q and %q", after.Spec.EnvFromSecrets, after.Spec.FilesFromSecrets, groupEnv, groupFiles)
		}
		if after.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "" ||
			after.Annotations[appv1alpha1.PendingFilesSecretAnnotation] != "" ||
			after.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
			t.Fatalf("pending annotations lingered after deploy_only: %v", after.Annotations)
		}
	})

	t.Run("deferred deploy_only holds staged projections until opened", func(t *testing.T) {
		ctx := context.Background()
		ds, svc := repoServiceRollingOut(t)
		app := getApp(t, svc.Client, "web")
		stagePending(app)
		if err := svc.Client.Update(ctx, app); err != nil {
			t.Fatal(err)
		}

		d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
		if err != nil || d.Status != store.DeployQueued {
			t.Fatalf("queued deploy_only = %+v (err %v), want queued", d, err)
		}
		whileQueued := getApp(t, svc.Client, "web")
		if whileQueued.Spec.EnvFromSecret != "" || len(whileQueued.Spec.EnvFromSecrets) != 0 ||
			whileQueued.Annotations[appv1alpha1.AnnotationPendingGroupLinks] == "" {
			t.Fatalf("queued deploy_only activated projections early: spec=%+v ann=%v", whileQueued.Spec, whileQueued.Annotations)
		}

		settle(t, ds, svc, "dep-flight")
		opened := getApp(t, svc.Client, "web")
		if opened.Spec.EnvFromSecret != envSecret || !slices.Contains(opened.Spec.EnvFromSecrets, groupEnv) ||
			opened.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != "" ||
			opened.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
			t.Fatalf("opened deferred deploy_only = env:%q groups:%v ann:%v", opened.Spec.EnvFromSecret, opened.Spec.EnvFromSecrets, opened.Annotations)
		}
	})

	t.Run("static site deploy_only keeps build-time projections pending", func(t *testing.T) {
		ds := newFakeStore()
		_, live := liveStaticDeploys(t, ds)
		app := staticSite()
		stagePending(app)
		svc, cl := newService(ds, app, staticRecord(app, live.Generation, "tea-1/site/rev-2/"))

		if _, err := svc.Trigger(context.Background(), "site", TriggerParams{DeployMode: "deploy_only"}); err != nil {
			t.Fatalf("static deploy_only: %v", err)
		}
		after := getApp(t, cl, "site")
		if after.Spec.EnvFromSecret != "" || len(after.Spec.EnvFromSecrets) != 0 {
			t.Fatalf("static deploy_only mutated build-time env refs: env=%q groups=%v", after.Spec.EnvFromSecret, after.Spec.EnvFromSecrets)
		}
		if after.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != envSecret ||
			after.Annotations[appv1alpha1.AnnotationPendingGroupLinks] == "" {
			t.Fatalf("static deploy_only cleared pending build-time annotations: %v", after.Annotations)
		}
	})

	t.Run("rollback keeps staged projections pending", func(t *testing.T) {
		ds, _, app, _ := repoServiceBuiltTwice(t)
		stagePending(app)
		svc, cl := newService(ds, app)
		recordLiveReleases(t, svc)
		// Roll back to generation 1 (deactivated).
		var gen1ID string
		for _, r := range ds.byApp["srv-1"] {
			if r.Generation == 1 {
				gen1ID = r.ID
			}
		}
		if _, err := svc.Rollback(context.Background(), "web", gen1ID); err != nil {
			t.Fatalf("Rollback: %v", err)
		}
		after := getApp(t, cl, "web")
		if after.Spec.EnvFromSecret != "" || len(after.Spec.EnvFromSecrets) != 0 ||
			after.Annotations[appv1alpha1.PendingEnvSecretAnnotation] != envSecret ||
			after.Annotations[appv1alpha1.AnnotationPendingGroupLinks] == "" {
			t.Fatalf("rollback activated staged projections: env=%q groups=%v ann=%v", after.Spec.EnvFromSecret, after.Spec.EnvFromSecrets, after.Annotations)
		}
	})
}

// w35/m1087: Git-backed web, private, background worker and cron job services
// all accept deploy_only, select the image digest of their newest deploy's build
// and skip branch-HEAD commit resolution.
func TestDeployOnlySupportsAllGitServiceTypes(t *testing.T) {
	for _, svcType := range []string{
		appv1alpha1.TypeWebService,
		appv1alpha1.TypePrivateService,
		appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeCronJob,
	} {
		t.Run(string(svcType), func(t *testing.T) {
			ctx := context.Background()
			ds := newFakeStore()
			app := repoApp("svc", "srv-1", "main")
			app.Spec.Type = svcType
			if svcType == appv1alpha1.TypeCronJob {
				app.Spec.Schedule = "0 * * * *"
			}
			first, _ := ds.CreateDeploy(ctx, "srv-1", store.TriggerCreate, "", 1, store.CommitInfo{Hash: "2222222"}, "")
			ds.CloseDeploy(ctx, first.ID, store.DeployLive, onlyImage)
			svc, cl := newService(ds, app)
			resolver := &fakeResolver{commit: store.CommitInfo{Hash: "9999999"}, ok: true}
			svc.Commits = resolver

			d, err := svc.Trigger(ctx, "svc", TriggerParams{DeployMode: "deploy_only"})
			if err != nil {
				t.Fatalf("Trigger deploy_only on %s: %v", svcType, err)
			}
			if d.Trigger != store.TriggerAPI || d.CommitID != "2222222" {
				t.Fatalf("deploy = %+v, want api trigger at 2222222", d)
			}
			if resolver.calls != 0 {
				t.Errorf("resolved branch HEAD %d times, want 0", resolver.calls)
			}
			sel := getApp(t, cl, "svc").Spec.ReleaseConfig
			if sel == nil || sel.Image != onlyImage {
				t.Fatalf("selection = %+v, want %s", sel, onlyImage)
			}
		})
	}
}

// w35/m1087: a built static site (with buildCommand and a resolved image)
// republishes its retained publication without building, and a no-build static
// site records no repo/branch/runtime on the deploy row.
func TestDeployOnlyOnBuiltAndNoBuildStaticSites(t *testing.T) {
	t.Run("built static site", func(t *testing.T) {
		ctx := context.Background()
		ds := newFakeStore()
		built, _ := ds.CreateDeploy(ctx, "srv-site", store.TriggerCreate, "", 1, store.CommitInfo{Hash: "7b95b46"}, "")
		ds.CloseDeploy(ctx, built.ID, store.DeployLive, "zot.bex-registry.svc:5000/ws/site:gen-1@sha256:aa")
		app := staticSite()
		app.Spec.BuildCommand = "npm run build"
		svc, cl := newService(ds, app, staticRecord(app, 1, "tea-1/site/rev-1/"))

		d, err := svc.Trigger(ctx, "site", TriggerParams{DeployMode: "deploy_only"})
		if err != nil {
			t.Fatalf("Trigger deploy_only: %v", err)
		}
		if d.CommitID != "7b95b46" || d.Image != "" {
			t.Fatalf("deploy view = %+v, want commit 7b95b46 and no leaked image", d)
		}
		sel := getApp(t, cl, "site").Spec.ReleaseConfig
		if sel == nil || sel.StaticPrefix != "tea-1/site/rev-1/" || sel.Image != "zot.bex-registry.svc:5000/ws/site:gen-1@sha256:aa" {
			t.Fatalf("selection = %+v, want retained rev-1 publication", sel)
		}
	})

	t.Run("no-build static site leaves runtime empty on the row", func(t *testing.T) {
		ctx := context.Background()
		ds := newFakeStore()
		_, live := liveStaticDeploys(t, ds)
		app := staticSite()
		svc, _ := newService(ds, app, staticRecord(app, live.Generation, "tea-1/site/rev-2/"))

		d, err := svc.Trigger(ctx, "site", TriggerParams{DeployMode: "deploy_only"})
		if err != nil {
			t.Fatalf("Trigger deploy_only: %v", err)
		}
		row := mustDeploy(t, ds, "srv-site", d.ID)
		if row.Repo != "" || row.Branch != "" || row.Runtime != "" {
			t.Fatalf("no-build static deploy_only row = repo:%q branch:%q runtime:%q, want all empty", row.Repo, row.Branch, row.Runtime)
		}
	})
}

// w35/m1087: deploy_only on a build-source-linked service starts no carrier
// build (neither mutating the carrier nor adding a carrier deploy row), and an
// unbuilt build source refuses without opening a deploy.
func TestDeployOnlyOnBuildSourceLinkedServiceTriggersNoCarrierBuild(t *testing.T) {
	ctx := context.Background()
	ds := newFakeStore()
	carrier := builtCarrier("bds-1", "zot/src@sha256:new")
	svc, cl := newService(ds, carrier, linkedService("web", "srv-1", "bds-1", "zot/src@sha256:old", false))
	carrierBefore := getApp(t, cl, "bds-1")

	d, err := svc.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"})
	if err != nil {
		t.Fatalf("Trigger deploy_only: %v", err)
	}
	if d.Trigger != store.TriggerAPI {
		t.Fatalf("trigger = %q, want api", d.Trigger)
	}
	if after := getApp(t, cl, "bds-1"); after.ResourceVersion != carrierBefore.ResourceVersion {
		t.Fatal("deploy_only mutated the build source carrier")
	}
	if len(ds.byApp["bds-1"]) != 0 {
		t.Fatalf("carrier deploys = %d, want 0 (no build-source build triggered)", len(ds.byApp["bds-1"]))
	}

	// Unbuilt carrier refuses with no deploy opened on either app.
	unbuilt := builtCarrier("bds-empty", "")
	unbuilt.Status.Image = ""
	ds2 := newFakeStore()
	svc2, _ := newService(ds2, unbuilt, linkedService("web", "srv-1", "bds-empty", "", false))
	if _, err := svc2.Trigger(ctx, "web", TriggerParams{DeployMode: "deploy_only"}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("unbuilt linked service deploy_only err = %v, want ErrConflict", err)
	}
	if len(ds2.byApp["srv-1"]) != 0 || len(ds2.byApp["bds-empty"]) != 0 {
		t.Fatalf("refused linked deploy_only wrote deploy rows: %+v", ds2.byApp)
	}
}

// w35/m1087 t004: REST POST /v1/services/{id}/deploys with deploy_only (and
// Render SDK's default clearCache: do_not_clear) answers 201 with Render's
// Deploy JSON shape (commit present, image omitted on Git-backed services).
func TestRESTDeployOnlyResponseMatchesRenderContract(t *testing.T) {
	_, svc, _, _ := repoServiceBuiltTwice(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodPost, "/v1/services/web/deploys", strings.NewReader(`{"deployMode":"deploy_only","clearCache":"do_not_clear"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d body = %s, want 201", rec.Code, rec.Body)
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode 201 body: %v", err)
	}
	if payload["status"] != store.DeployCreated || payload["trigger"] != "api" {
		t.Fatalf("payload = %v, want status=created trigger=api", payload)
	}
	if _, hasImage := payload["image"]; hasImage {
		t.Fatalf("Git-backed deploy_only leaked image field: %v", payload["image"])
	}
	commit, _ := payload["commit"].(map[string]any)
	if commit["id"] != "2222222" {
		t.Fatalf("commit = %v, want id=2222222", commit)
	}
}

// w35/m1087 t003: GraphQL triggerDeploy's deployMode argument description and
// MCP tools/list for trigger_deploy both state that deploy_only deploys the
// newest deploy's code, on its stored build when there is one.
func TestDeployOnlyDescriptionsOnGraphQLAndMCP(t *testing.T) {
	_, svc, _, _ := repoServiceBuiltTwice(t)

	// GraphQL introspection on Mutation.triggerDeploy.args[deployMode].
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `{ __type(name: "Mutation") { fields { name args { name description } } } }`,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("introspection errors: %v", res.Errors)
	}
	raw, _ := json.Marshal(res.Data)
	var intro struct {
		Type struct {
			Fields []struct {
				Name string `json:"name"`
				Args []struct {
					Name        string `json:"name"`
					Description string `json:"description"`
				} `json:"args"`
			} `json:"fields"`
		} `json:"__type"`
	}
	if err := json.Unmarshal(raw, &intro); err != nil {
		t.Fatal(err)
	}
	var gqlDesc string
	for _, f := range intro.Type.Fields {
		if f.Name == "triggerDeploy" {
			for _, a := range f.Args {
				if a.Name == "deployMode" {
					gqlDesc = a.Description
				}
			}
		}
	}
	if !strings.Contains(gqlDesc, "newest deploy") || !strings.Contains(gqlDesc, "stored build") || strings.Contains(gqlDesc, "image-backed only") {
		t.Fatalf("GraphQL triggerDeploy.deployMode description = %q, want the newest deploy's commit and its stored build", gqlDesc)
	}

	// MCP tools/list for trigger_deploy.
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	svc.RegisterMCP(srv)
	st, ct := mcp.NewInMemoryTransports()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = srv.Run(ctx, st) }()
	cl := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil)
	session, err := cl.Connect(ctx, ct, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = session.Close() }()
	tools, err := session.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	var toolDesc, propDesc string
	for _, tool := range tools.Tools {
		if tool.Name == "trigger_deploy" {
			toolDesc = tool.Description
			if m, ok := tool.InputSchema.(map[string]any); ok {
				if props, ok := m["properties"].(map[string]any); ok {
					if dm, ok := props["deployMode"].(map[string]any); ok {
						propDesc, _ = dm["description"].(string)
					}
				}
			}
		}
	}
	if !strings.Contains(toolDesc, "deploy_only") || !strings.Contains(toolDesc, "newest deploy") {
		t.Fatalf("MCP trigger_deploy description = %q, want deploy_only's newest-deploy wording", toolDesc)
	}
	if !strings.Contains(propDesc, "newest deploy") || !strings.Contains(propDesc, "stored build") || strings.Contains(propDesc, "image-backed only") {
		t.Fatalf("MCP trigger_deploy deployMode schema description = %q, want the newest deploy's commit and its stored build", propDesc)
	}
}
