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
	"slices"
	"strings"
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
)

// w9/m180 t002: the fan-out ledger. A live carrier build is pending until its
// fan-out completes; a claim excludes it while its lease is live and from a
// second claimant; only each carrier's latest live build is pending; other
// apps' deploys never are.
func TestPGBuildFanoutLedger(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "build-fanout")
	ctx := context.Background()
	carrierID := ids.New(ids.BuildSource)
	carrier, err := s.CreateApp(ctx, App{ID: carrierID, TenantID: tenant.ID, Name: carrierID, DisplayName: "fanout", Type: TypeBuildSource, Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	web, err := s.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web-fanout", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	live := func(appID string, gen int64) Deploy {
		t.Helper()
		d, err := s.CreateDeploy(ctx, appID, TriggerNewCommit, "img:1", gen, CommitInfo{}, "")
		if err != nil {
			t.Fatal(err)
		}
		if ok, err := s.TransitionDeploy(ctx, d.ID, DeployLive, RanImage{Ref: "zot/src@sha256:" + d.ID}, "", "", "", nil); err != nil || !ok {
			t.Fatalf("transition %s live: ok=%v err=%v", d.ID, ok, err)
		}
		return d
	}
	pending := func(lease time.Duration) []string {
		t.Helper()
		ds, err := s.PendingBuildFanouts(ctx, lease)
		if err != nil {
			t.Fatal(err)
		}
		var ids []string
		for _, d := range ds {
			if d.AppID == carrier.ID || d.AppID == web.ID {
				ids = append(ids, d.ID)
			}
		}
		return ids
	}

	first := live(carrier.ID, 2)
	live(web.ID, 2)
	if got := pending(time.Hour); len(got) != 1 || got[0] != first.ID {
		t.Fatalf("pending = %v, want only the carrier build %s", got, first.ID)
	}
	if ds, _ := s.PendingBuildFanouts(ctx, time.Hour); ds[0].ResolvedImage != "zot/src@sha256:"+first.ID {
		t.Fatalf("pending build carries resolved image %q", ds[0].ResolvedImage)
	}

	// A claim takes it out of the queue, and a second claimant is refused.
	if ok, err := s.ClaimBuildFanout(ctx, first.ID, time.Hour); err != nil || !ok {
		t.Fatalf("first claim ok=%v err=%v", ok, err)
	}
	if ok, _ := s.ClaimBuildFanout(ctx, first.ID, time.Hour); ok {
		t.Fatal("a second claimant took a live lease")
	}
	if got := pending(time.Hour); len(got) != 0 {
		t.Fatalf("a claimed build is still pending: %v", got)
	}
	// An expired lease (an interrupted run) is pending and claimable again.
	time.Sleep(20 * time.Millisecond)
	if got := pending(10 * time.Millisecond); len(got) != 1 {
		t.Fatalf("an expired claim is not pending: %v", got)
	}
	if ok, _ := s.ClaimBuildFanout(ctx, first.ID, 10*time.Millisecond); !ok {
		t.Fatal("an expired lease could not be reclaimed")
	}

	// A newer live build supersedes an incomplete older one.
	second := live(carrier.ID, 3)
	if got := pending(time.Hour); len(got) != 1 || got[0] != second.ID {
		t.Fatalf("pending = %v, want only the newer build %s", got, second.ID)
	}

	// Completion is final: never pending, never claimable.
	if err := s.CompleteBuildFanout(ctx, second.ID); err != nil {
		t.Fatal(err)
	}
	if got := pending(0); len(got) != 0 {
		t.Fatalf("a completed build is pending: %v", got)
	}
	if ok, _ := s.ClaimBuildFanout(ctx, second.ID, 0); ok {
		t.Fatal("a completed build was claimed")
	}
}

// w4/m596 t002: awaiting-build deploy rows pre-created at trigger time,
// promoted in place on build success, or closed terminally when the carrier
// build fails/cancels.
func TestPGBuildSourceDeployScopeAwaitingDeploys(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "build-scope")
	ctx := context.Background()
	carrierID := ids.New(ids.BuildSource)
	carrier, err := s.CreateApp(ctx, App{ID: carrierID, TenantID: tenant.ID, Name: carrierID, DisplayName: "scope", Type: TypeBuildSource, Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	web, err := s.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web-scope", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}

	// Build 1: scope=custom, pre-create awaiting-build deploy, promote in place.
	b1, err := s.CreateDeploy(WithBuildDeployScope(ctx, BuildDeployScopeCustom), carrier.ID, TriggerAPI, "img:1", 2, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if b1.BuildDeployScope != BuildDeployScopeCustom {
		t.Fatalf("carrier deploy scope = %q, want %q", b1.BuildDeployScope, BuildDeployScopeCustom)
	}
	buildID1 := "bld-" + b1.ID[len("dep-"):]
	planned1, err := s.CreateAwaitingBuildDeploy(ctx, web.ID, TriggerAPI, buildID1, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if !planned1.AwaitingBuild || planned1.BuildID != buildID1 {
		t.Fatalf("planned1 = %+v, want awaiting_build=true build_id=%s", planned1, buildID1)
	}
	// Awaiting-build row does NOT block another active deploy on the same app.
	active, err := s.CreateDeploy(ctx, web.ID, TriggerAPI, "img:1", 2, CommitInfo{}, "")
	if err != nil {
		t.Fatalf("active deploy beside awaiting-build row: %v", err)
	}
	if _, err := s.TransitionDeploy(ctx, active.ID, DeployLive, RanImage{Ref: "img:1"}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	// Promote planned1 in place using WithAwaitingBuildDeploy.
	promoted, err := s.CreateDeploy(WithAwaitingBuildDeploy(ctx, planned1.ID), web.ID, TriggerAPI, "img:2", 3, CommitInfo{BuildID: buildID1}, "")
	if err != nil {
		t.Fatalf("promote awaiting deploy: %v", err)
	}
	if promoted.ID != planned1.ID || promoted.AwaitingBuild || promoted.BuildID != buildID1 {
		t.Fatalf("promoted = %+v, want same id %s and awaiting_build=false", promoted, planned1.ID)
	}

	// Build 2: carrier build fails -> awaiting-build deploy closes terminally in the same transaction.
	b2, err := s.CreateDeploy(WithBuildDeployScope(ctx, BuildDeployScopeAutoDeployOnly), carrier.ID, TriggerAPI, "img:1", 3, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	buildID2 := "bld-" + b2.ID[len("dep-"):]
	planned2, err := s.CreateAwaitingBuildDeploy(ctx, web.ID, TriggerAPI, buildID2, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.TransitionDeploy(ctx, b2.ID, DeployBuildFailed, RanImage{}, "", "build failed", "", nil); err != nil || !ok {
		t.Fatalf("transition b2 build_failed: ok=%v err=%v", ok, err)
	}
	got2, err := s.GetDeploy(ctx, web.ID, planned2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got2.Status != DeployBuildFailed || got2.AwaitingBuild {
		t.Fatalf("after failed build, planned2 = %+v, want build_failed and awaiting_build=false", got2)
	}
}

// w2/107: deploys a link plans on a build still running are written only
// while it runs, each waiting for it and closed by its failure; a build that
// already closed, or another carrier's, refuses the plan and nothing is
// written.
func TestPGCreateAwaitingDeploysOnOpenBuild(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "open-build-plan")
	ctx := context.Background()
	carrierID := ids.New(ids.BuildSource)
	carrier, err := s.CreateApp(ctx, App{ID: carrierID, TenantID: tenant.ID, Name: carrierID, DisplayName: "open-plan", Type: TypeBuildSource, Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	var services []string
	for _, name := range []string{"web-open-plan", "api-open-plan"} {
		a, err := s.CreateApp(ctx, App{TenantID: tenant.ID, Name: name, Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
		if err != nil {
			t.Fatal(err)
		}
		services = append(services, a.ID)
	}
	build := func(gen int64) (Deploy, string) {
		t.Helper()
		d, err := s.CreateDeploy(ctx, carrier.ID, TriggerNewCommit, "img:1", gen, CommitInfo{Hash: "c1"}, "")
		if err != nil {
			t.Fatal(err)
		}
		return d, "bld-" + d.ID[len("dep-"):]
	}

	running, runningID := build(2)
	planned, err := s.CreateAwaitingDeploysOnOpenBuild(ctx, carrier.ID, runningID, services, TriggerAPI, CommitInfo{Hash: "c1"}, "")
	if err != nil || len(planned) != len(services) {
		t.Fatalf("plan on a running build = %+v, %v; want one deploy per service", planned, err)
	}
	for i, d := range planned {
		if d.AppID != services[i] || !d.AwaitingBuild || d.BuildID != runningID || d.Commit != "c1" {
			t.Fatalf("planned[%d] = %+v, want %s waiting for %s at c1", i, d, services[i], runningID)
		}
	}
	if ok, err := s.TransitionDeploy(ctx, running.ID, DeployBuildFailed, RanImage{}, "build failed", "", "", nil); err != nil || !ok {
		t.Fatalf("fail the running build: ok=%v err=%v", ok, err)
	}
	if got, err := s.GetDeploy(ctx, services[0], planned[0].ID); err != nil || got.Status != DeployBuildFailed || got.AwaitingBuild {
		t.Fatalf("after the build failed, planned = %+v, %v; want build_failed", got, err)
	}

	live, liveID := build(3)
	if ok, err := s.TransitionDeploy(ctx, live.ID, DeployLive, RanImage{Ref: "zot/src@sha256:c1"}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("take the build live: ok=%v err=%v", ok, err)
	}
	_, openID := build(4)
	for _, tc := range []struct{ name, carrier, build string }{
		{"a build that went live", carrier.ID, liveID},
		{"another carrier's build", services[0], openID},
	} {
		if _, err := s.CreateAwaitingDeploysOnOpenBuild(ctx, tc.carrier, tc.build, services, TriggerAPI, CommitInfo{Hash: "c1"}, ""); !errors.Is(err, ErrBuildClosed) {
			t.Fatalf("%s: err = %v, want ErrBuildClosed", tc.name, err)
		}
		if rows, err := s.ListBuildAwaitingDeploys(ctx, tc.build); err != nil || len(rows) != 0 {
			t.Fatalf("%s: wrote %+v, %v; want nothing", tc.name, rows, err)
		}
	}
}

// w36/m834 t003: CreateDeferredDeploy persists build_deploy_scope and
// promoteDeferredDeploy preserves it across promotion for "none", "custom",
// and "autodeploy_only"; superseding a deferred carrier build reaps its
// awaiting_build service deploys.
func TestPGStoreDeferredBuildDeployScopeRoundTripAndSupersededReap(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "defer-scope")
	ctx := context.Background()
	carrierID := ids.New(ids.BuildSource)
	carrier, err := s.CreateApp(ctx, App{
		ID: carrierID, TenantID: tenant.ID, Name: carrierID, DisplayName: "defer-scope",
		Type: TypeBuildSource, Repo: "https://github.com/acme/mono", Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.TransitionDeploy(ctx, carrier.FirstDeployID, DeployLive, RanImage{Ref: "img:init"}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("close initial build: ok=%v err=%v", ok, err)
	}
	web, err := s.CreateApp(ctx, App{TenantID: tenant.ID, Name: "web-defer-scope", Image: "img:1", Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}

	gen := int64(2)
	for _, scope := range []string{BuildDeployScopeNone, BuildDeployScopeCustom, BuildDeployScopeAutoDeployOnly} {
		// Open an active carrier build so CreateDeferredDeploy queues behind it.
		ahead, err := s.CreateDeploy(ctx, carrier.ID, TriggerAPI, "", gen, CommitInfo{}, "")
		if err != nil {
			t.Fatalf("ahead build (%s): %v", scope, err)
		}
		gen++
		def, deferred, err := s.CreateDeferredDeploy(WithBuildDeployScope(ctx, scope), Deploy{AppID: carrier.ID, Trigger: TriggerAPI}, DeferredRequest{})
		if err != nil || !deferred {
			t.Fatalf("CreateDeferredDeploy(%s) = (%+v, %v, %v)", scope, def, deferred, err)
		}
		if def.BuildDeployScope != scope {
			t.Fatalf("CreateDeferredDeploy(%s) returned BuildDeployScope=%q, want %q", scope, def.BuildDeployScope, scope)
		}
		stored, err := s.GetDeploy(ctx, carrier.ID, def.ID)
		if err != nil || stored.BuildDeployScope != scope {
			t.Fatalf("stored deferred deploy (%s) = %+v, %v; want scope %q", scope, stored, err, scope)
		}
		// Finish the ahead build and promote the deferred build.
		if ok, err := s.TransitionDeploy(ctx, ahead.ID, DeployLive, RanImage{Ref: "img:ahead"}, "", "", "", nil); err != nil || !ok {
			t.Fatalf("close ahead (%s): ok=%v err=%v", scope, ok, err)
		}
		promoted, err := s.CreateDeploy(WithDeferredDeploy(ctx, def.ID), carrier.ID, TriggerAPI, "", gen, CommitInfo{}, "")
		if err != nil {
			t.Fatalf("promote deferred (%s): %v", scope, err)
		}
		gen++
		if promoted.BuildDeployScope != scope {
			t.Fatalf("promoted deferred deploy (%s) BuildDeployScope=%q, want %q", scope, promoted.BuildDeployScope, scope)
		}
		if ok, err := s.TransitionDeploy(ctx, promoted.ID, DeployLive, RanImage{Ref: "img:done"}, "", "", "", nil); err != nil || !ok {
			t.Fatalf("close promoted (%s): ok=%v err=%v", scope, ok, err)
		}
	}

	// Superseding a deferred carrier build cancels it, and ReapTerminalBuildAwaitingDeploys
	// closes the superseded build's pre-created awaiting_build service deploy rows.
	ahead, err := s.CreateDeploy(ctx, carrier.ID, TriggerAPI, "", gen, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	def1, deferred, err := s.CreateDeferredDeploy(WithBuildDeployScope(ctx, BuildDeployScopeCustom), Deploy{AppID: carrier.ID, Trigger: TriggerAPI}, DeferredRequest{})
	if err != nil || !deferred {
		t.Fatalf("def1 = (%+v, %v, %v)", def1, deferred, err)
	}
	buildID1 := "bld-" + def1.ID[len("dep-"):]
	planned1, err := s.CreateAwaitingBuildDeploy(ctx, web.ID, TriggerAPI, buildID1, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	def2, deferred, err := s.CreateDeferredDeploy(WithBuildDeployScope(ctx, BuildDeployScopeNone), Deploy{AppID: carrier.ID, Trigger: TriggerAPI}, DeferredRequest{})
	if err != nil || !deferred {
		t.Fatalf("def2 = (%+v, %v, %v)", def2, deferred, err)
	}
	if def2.BuildDeployScope != BuildDeployScopeNone {
		t.Fatalf("def2 scope = %q, want %q", def2.BuildDeployScope, BuildDeployScopeNone)
	}
	if _, err := s.ReapTerminalBuildAwaitingDeploys(ctx); err != nil {
		t.Fatalf("ReapTerminalBuildAwaitingDeploys: %v", err)
	}
	reaped, err := s.GetDeploy(ctx, web.ID, planned1.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reaped.Status != DeployCanceled || reaped.AwaitingBuild {
		t.Fatalf("superseded awaiting deploy = %+v, want canceled and awaiting_build=false", reaped)
	}
	_ = ahead
}

// w36/m834 t004 + t005: deploy.runtime persists across CreateApp, CreateDeploy,
// CreateDeferredDeploy, and promoteDeferredDeploy; attachDeployEnds populates
// DeployRepo on ListServiceEvents and GetServiceEvent; SetAppBuildSource zeroes
// apps.github_repo_id.
func TestPGStoreDeployRuntimeDeployRepoAndBuildSourceClearsGitHubRepoID(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "prov-t004-t005")
	ctx := context.Background()

	// 1. CreateApp records runtime on initial Git deploy row and leaves it empty on image row.
	carrierID := ids.New(ids.BuildSource)
	carrier, err := s.CreateApp(WithDeployRuntime(ctx, "node"), App{
		ID: carrierID, TenantID: tenant.ID, Name: carrierID, DisplayName: "git-src",
		Type: TypeBuildSource, Repo: "https://github.com/acme/repo-a", Branch: "main", Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	firstBuild, err := s.GetDeploy(ctx, carrier.ID, carrier.FirstDeployID)
	if err != nil {
		t.Fatal(err)
	}
	if firstBuild.Runtime != "node" || firstBuild.Repo != "https://github.com/acme/repo-a" {
		t.Fatalf("initial git build = runtime %q repo %q, want node / repo-a", firstBuild.Runtime, firstBuild.Repo)
	}

	// 2. CreateDeferredDeploy + promoteDeferredDeploy preserve/record runtime.
	def, deferred, err := s.CreateDeferredDeploy(WithDeployRuntime(ctx, "python"), Deploy{AppID: carrier.ID, Trigger: TriggerAPI}, DeferredRequest{})
	if err != nil || !deferred || def.Runtime != "python" {
		t.Fatalf("deferred git build = (%+v, %v, %v), want deferred with runtime=python", def, deferred, err)
	}
	if ok, err := s.TransitionDeploy(ctx, firstBuild.ID, DeployLive, RanImage{Ref: "img:1"}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("close firstBuild: ok=%v err=%v", ok, err)
	}
	promoted, err := s.CreateDeploy(WithDeployRuntime(WithDeferredDeploy(ctx, def.ID), "python"), carrier.ID, TriggerAPI, "", 2, CommitInfo{Hash: "abc1234"}, "")
	if err != nil || promoted.Runtime != "python" || promoted.Repo != "https://github.com/acme/repo-a" {
		t.Fatalf("promoted git build = %+v, %v; want runtime=python repo=repo-a", promoted, err)
	}

	// 3. ListServiceEvents + GetServiceEvent populate DeployRepo on deploy events.
	evRows, err := s.ListServiceEvents(ctx, carrier.ID, tenant.ID, ServiceEventFilter{
		Phases: []string{EventPhaseStarted, EventPhaseEnded},
		Limit:  10,
	})
	if err != nil {
		t.Fatal(err)
	}
	var deployEv *ServiceEventRow
	for i := range evRows {
		if evRows[i].Source == EventSourceDeploy && evRows[i].DeployID == promoted.ID {
			deployEv = &evRows[i]
			break
		}
	}
	if deployEv == nil || deployEv.DeployRepo != "https://github.com/acme/repo-a" {
		t.Fatalf("ListServiceEvents deploy event = %+v, want DeployRepo repo-a", deployEv)
	}
	gotEv, err := s.GetServiceEvent(ctx, tenant.ID, ids.Derive(ids.Event, deployEv.Key))
	if err != nil || gotEv.Event.DeployRepo != "https://github.com/acme/repo-a" {
		t.Fatalf("GetServiceEvent = %+v, %v; want DeployRepo repo-a", gotEv, err)
	}

	// 4. SetAppBuildSource clears apps.github_repo_id = 0.
	svcApp, err := s.CreateApp(WithDeployRuntime(ctx, "node"), App{
		TenantID: tenant.ID, Name: "gh-svc", Repo: "https://github.com/acme/priv", Branch: "main",
		Port: 10000, Replicas: 1, Tier: "free", GitHubRepoID: 987654,
	})
	if err != nil {
		t.Fatal(err)
	}
	wrote, err := s.SetAppBuildSource(ctx, svcApp.ID, carrier.ID, "img:1")
	if err != nil || !wrote {
		t.Fatalf("SetAppBuildSource = (%v, %v), want (true, nil)", wrote, err)
	}
	reloaded, err := s.GetApp(ctx, svcApp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded.GitHubRepoID != 0 || reloaded.Repo != "" || reloaded.BuildSourceID != carrier.ID {
		t.Fatalf("reloaded app after SetAppBuildSource = %+v, want github_repo_id=0 repo=\"\" build_source_id=%s", reloaded, carrier.ID)
	}
}

// w2/091: a build's deploys are the deploys of the workspace's services that
// ship it, newest first, each with the name its service is shown by and its
// type. The carrier's own build row, another build's deploys and another
// workspace's rows naming the build are not.
func TestPGListBuildDeploys(t *testing.T) {
	s, pool, tenant := agentSessionPGStore(t, "build-deploys")
	ctx := context.Background()
	other, err := s.CreateTenant(ctx, "build-deploys-other-"+time.Now().Format("150405.000000000"), PlanPro)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(ctx, `DELETE FROM tenants WHERE id=$1`, other.ID) })
	app := func(a App) App {
		t.Helper()
		a.Image, a.Branch, a.Port, a.Replicas, a.Tier = "img:1", "main", 80, 1, "free"
		a, err := s.CreateApp(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	carrierID := ids.New(ids.BuildSource)
	carrier := app(App{ID: carrierID, TenantID: tenant.ID, Name: carrierID, DisplayName: "src", Type: TypeBuildSource})
	web := app(App{TenantID: tenant.ID, Name: "web-build-deploys", Type: "web_service"})
	if err := s.SetAppDisplayName(ctx, web.ID, "Storefront"); err != nil {
		t.Fatal(err)
	}
	worker := app(App{TenantID: tenant.ID, Name: "worker-build-deploys", Type: "background_worker"})
	stranger := app(App{TenantID: other.ID, Name: "stranger-build-deploys", Type: "web_service"})

	b1, err := s.CreateDeploy(ctx, carrier.ID, TriggerAPI, "", 2, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	build := "bld-" + b1.ID[len("dep-"):]
	b2, err := s.CreateDeploy(ctx, carrier.ID, TriggerAPI, "", 3, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	otherBuild := "bld-" + b2.ID[len("dep-"):]
	deploy := func(appID, buildID string) Deploy {
		t.Helper()
		d, err := s.CreateDeploy(ctx, appID, TriggerNewCommit, "", 2, CommitInfo{Hash: "abc1234", BuildID: buildID}, "")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	fanout := deploy(web.ID, build)
	deploy(web.ID, otherBuild)
	deploy(web.ID, "")
	deploy(stranger.ID, build)
	planned, err := s.CreateAwaitingBuildDeploy(ctx, worker.ID, TriggerAPI, build, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}

	got, err := s.ListBuildDeploys(ctx, tenant.ID, []string{build})
	if err != nil {
		t.Fatal(err)
	}
	type row struct{ id, app, build, name, typ string }
	var rows []row
	for _, d := range got {
		rows = append(rows, row{d.ID, d.AppID, d.BuildID, d.ServiceName, d.ServiceType})
	}
	want := []row{
		{planned.ID, worker.ID, build, "worker-build-deploys", "background_worker"},
		{fanout.ID, web.ID, build, "Storefront", "web_service"},
	}
	if !slices.Equal(rows, want) {
		t.Fatalf("build deploys = %+v, want %+v", rows, want)
	}
	if got[0].Trigger != TriggerAPI || !got[0].AwaitingBuild || got[1].Trigger != TriggerNewCommit || got[1].Commit != "abc1234" {
		t.Errorf("build deploys carry their rows: %+v", got)
	}

	both, err := s.ListBuildDeploys(ctx, tenant.ID, []string{build, otherBuild})
	if err != nil || len(both) != 3 {
		t.Fatalf("both builds' deploys = %d, %v; want 3", len(both), err)
	}
	if none, err := s.ListBuildDeploys(ctx, tenant.ID, nil); err != nil || none != nil {
		t.Fatalf("no builds' deploys = %+v, %v; want none", none, err)
	}
}

// w34-routine/640: an image names the build of the source that made it, by the
// source's own reference or by the digest the service's copy keeps. Several
// builds of one image leave the one the service deployed last, else the
// newest. A deploy of an image source's build reads that build's image and
// credential.
func TestPGLinkedBuildIsTheBuildTheServiceRuns(t *testing.T) {
	s, pool, tenant := agentSessionPGStore(t, "linked-build")
	ctx := context.Background()
	digest := func(c string) string { return "@sha256:" + strings.Repeat(c, 64) }
	app := func(a App) App {
		t.Helper()
		a.TenantID, a.Image, a.Branch, a.Port, a.Replicas, a.Tier = tenant.ID, "docker.io/acme/web:v1", "main", 80, 1, "free"
		a, err := s.CreateApp(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		return a
	}
	carrierID, otherID := ids.New(ids.BuildSource), ids.New(ids.BuildSource)
	carrier := app(App{ID: carrierID, Name: carrierID, DisplayName: "src", Type: TypeBuildSource})
	other := app(App{ID: otherID, Name: otherID, DisplayName: "other", Type: TypeBuildSource})
	web := app(App{Name: "web-linked-build", Type: "web_service"})
	generation := int64(1)
	build := func(source App, image, resolved, commit string) string {
		t.Helper()
		generation++
		d, err := s.CreateDeploy(ctx, source.ID, TriggerAPI, image, generation, CommitInfo{Hash: commit, Message: "m-" + commit}, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `UPDATE deploys SET status = $2, overlap_pending = false, resolved_image = $3, registry_credential_name = $4, finished_at = now() WHERE id = $1`,
			d.ID, DeployLive, resolved, "hub"); err != nil {
			t.Fatal(err)
		}
		return DeployBuildID(d.ID)
	}
	ships := func(buildID string) Deploy {
		t.Helper()
		generation++
		d, err := s.CreateDeploy(ctx, web.ID, TriggerAPI, "", generation, CommitInfo{BuildID: buildID}, "")
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	check := func(what, image, wantBuild, wantCommit string) {
		t.Helper()
		got, err := s.LinkedBuild(ctx, web.ID, carrier.ID, image)
		if err != nil || got.BuildID != wantBuild || got.Hash != wantCommit || (wantCommit != "" && got.Message != "m-"+wantCommit) {
			t.Errorf("%s = %+v, %v; want build %q at %q", what, got, err, wantBuild, wantCommit)
		}
	}

	gitImage := "zot.svc:5000/ws/src"
	a1 := build(carrier, "", gitImage+digest("a"), "aaa")
	b1 := build(carrier, "", gitImage+digest("b"), "bbb")
	a2 := build(carrier, "", gitImage+digest("a"), "ccc") // the same content again
	build(other, "", gitImage+digest("d"), "ddd")
	check("an image two builds made, never deployed", gitImage+digest("a"), a2, "ccc")
	ships(a1)
	ships(b1)
	check("an image two builds made", gitImage+digest("a"), a1, "aaa")
	check("the service's own copy", "zot.svc:5000/ws/web"+digest("b"), b1, "bbb")
	check("another source's build", gitImage+digest("d"), "", "")
	check("no image", "", "", "")

	v1 := build(carrier, "docker.io/acme/web:v5", "docker.io/acme/web:v5", "")
	v2 := build(carrier, "docker.io/acme/web:v6", "docker.io/acme/web:v6", "")
	check("an image source's older image", "docker.io/acme/web:v5", v1, "")
	check("an image source's image", "docker.io/acme/web:v6", v2, "")
	opened := ships(v1)
	read, err := s.GetDeploy(ctx, web.ID, opened.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []Deploy{opened, read} {
		if d.Image != "" || d.BuildImage != "docker.io/acme/web:v5" || d.BuildCredentialName != "hub" {
			t.Errorf("deploy of an image source's build = image %q, build image %q with %q", d.Image, d.BuildImage, d.BuildCredentialName)
		}
	}
	if git, err := s.GetDeploy(ctx, web.ID, ships(b1).ID); err != nil || git.BuildImage != "" {
		t.Errorf("deploy of a Git build names image %q, %v; want none", git.BuildImage, err)
	}
}

// w37/031: creating a service on a build source whose first build is running
// plans its create deploy on that build (awaiting_build, trigger=create),
// promotes in place on success, closes on failure, adopts a just-finished live
// build on Race 1, and reopens the fan-out ledger on CompleteAppCreation if the
// build finished while creation_pending was true (Race 2).
func TestPGCreateAppOnUnbuiltBuildSourcePlansFirstDeployAndHandlesRaces(t *testing.T) {
	s, _, tenant := agentSessionPGStore(t, "create-first-build")
	ctx := context.Background()

	// 1. Carrier's first build is running: create deploy waits on it, stays
	// hidden from ListBuildAwaitingDeploys while creation_pending=true, and
	// becomes visible once CompleteAppCreation runs.
	c1ID := ids.New(ids.BuildSource)
	c1, err := s.CreateApp(ctx, App{
		ID: c1ID, TenantID: tenant.ID, Name: c1ID, DisplayName: "src-running",
		Type: TypeBuildSource, Repo: "https://github.com/acme/mono", Branch: "main",
		Port: 80, Replicas: 1, Tier: "free",
		FirstDeployCommit: CommitInfo{Hash: "1111111", Message: "first commit"},
	})
	if err != nil {
		t.Fatal(err)
	}
	b1 := "bld-" + c1.FirstDeployID[len("dep-"):]
	svc1, err := s.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "svc-running", Type: "web_service",
		BuildSourceID: c1.ID, Port: 80, Replicas: 1, Tier: "free", CreationPending: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	d1, err := s.GetDeploy(ctx, svc1.ID, svc1.FirstDeployID)
	if err != nil {
		t.Fatal(err)
	}
	if !d1.AwaitingBuild || d1.Generation != 0 || d1.Trigger != TriggerCreate || d1.Status != DeployCreated || d1.BuildID != b1 || d1.Commit != "1111111" {
		t.Fatalf("create deploy while first build runs = %+v, want awaiting_build create deploy on %s at 1111111", d1, b1)
	}
	if awaiting, err := s.ListBuildAwaitingDeploys(ctx, b1); err != nil || len(awaiting) != 0 {
		t.Fatalf("ListBuildAwaitingDeploys while creation_pending = %+v, %v; want empty", awaiting, err)
	}
	if err := s.CompleteAppCreation(ctx, svc1.ID); err != nil {
		t.Fatal(err)
	}
	if awaiting, err := s.ListBuildAwaitingDeploys(ctx, b1); err != nil || len(awaiting) != 1 || awaiting[0].ID != d1.ID {
		t.Fatalf("ListBuildAwaitingDeploys after CompleteAppCreation = %+v, %v; want [%s]", awaiting, err, d1.ID)
	}
	promoted, err := s.CreateDeploy(WithAwaitingBuildDeploy(ctx, d1.ID), svc1.ID, TriggerCreate, "", 2, CommitInfo{Hash: "1111111", Message: "first commit", BuildID: b1}, "")
	if err != nil {
		t.Fatalf("promote create deploy: %v", err)
	}
	if promoted.ID != d1.ID || promoted.AwaitingBuild || promoted.Trigger != TriggerCreate || promoted.Generation != 2 || promoted.BuildID != b1 {
		t.Fatalf("promoted create deploy = %+v, want same id %s, trigger=create, gen=2, build=%s", promoted, d1.ID, b1)
	}
	if all, err := s.ListDeploys(ctx, svc1.ID, DeployFilter{Limit: 10}); err != nil || len(all) != 1 {
		t.Fatalf("svc1 deploys = %+v, %v; want exactly 1", all, err)
	}

	// 2. Carrier's first build fails: create deploy closes build_failed.
	c2ID := ids.New(ids.BuildSource)
	c2, err := s.CreateApp(ctx, App{
		ID: c2ID, TenantID: tenant.ID, Name: c2ID, DisplayName: "src-failing",
		Type: TypeBuildSource, Repo: "https://github.com/acme/mono", Branch: "main",
		Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc2, err := s.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "svc-failing", Type: "web_service",
		BuildSourceID: c2.ID, Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.TransitionDeploy(ctx, c2.FirstDeployID, DeployBuildFailed, RanImage{}, "build failed", "", "", nil); err != nil || !ok {
		t.Fatalf("fail c2: ok=%v err=%v", ok, err)
	}
	if d2, err := s.GetDeploy(ctx, svc2.ID, svc2.FirstDeployID); err != nil || d2.Status != DeployBuildFailed || d2.AwaitingBuild {
		t.Fatalf("svc2 create deploy after failed build = %+v, %v; want build_failed non-awaiting", d2, err)
	}

	// 3. Race 1: carrier's first build went live before CreateApp ran. CreateApp
	// adopts its resolved image and build id immediately in generation 1.
	c3ID := ids.New(ids.BuildSource)
	c3, err := s.CreateApp(ctx, App{
		ID: c3ID, TenantID: tenant.ID, Name: c3ID, DisplayName: "src-live",
		Type: TypeBuildSource, Repo: "https://github.com/acme/mono", Branch: "main",
		Port: 80, Replicas: 1, Tier: "free",
		FirstDeployCommit: CommitInfo{Hash: "3333333", Message: "live commit"},
	})
	if err != nil {
		t.Fatal(err)
	}
	const img3 = "zot.test/tea/src3@sha256:3333"
	if ok, err := s.TransitionDeploy(ctx, c3.FirstDeployID, DeployLive, RanImage{Ref: img3}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("live c3: ok=%v err=%v", ok, err)
	}
	b3 := "bld-" + c3.FirstDeployID[len("dep-"):]
	svc3, err := s.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "svc-race1", Type: "web_service",
		BuildSourceID: c3.ID, BuildSourceImage: "", Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	if svc3.BuildSourceImage != img3 {
		t.Fatalf("svc3.BuildSourceImage = %q, want %q", svc3.BuildSourceImage, img3)
	}
	d3, err := s.GetDeploy(ctx, svc3.ID, svc3.FirstDeployID)
	if err != nil {
		t.Fatal(err)
	}
	if d3.AwaitingBuild || d3.Generation != FirstDeployGeneration || d3.BuildID != b3 || d3.Commit != "3333333" {
		t.Fatalf("svc3 create deploy = %+v, want immediate gen-1 deploy on %s at 3333333", d3, b3)
	}

	// 4. Race 2: carrier's build goes live and seals its fan-out while the new
	// service is still creation_pending. CompleteAppCreation reopens that
	// build's fan-out ledger, and CompleteBuildFanout refuses to seal it again
	// until the awaiting deploy is promoted.
	pendingContains := func(deployID string) bool {
		t.Helper()
		list, err := s.PendingBuildFanouts(ctx, time.Hour)
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range list {
			if item.ID == deployID {
				return true
			}
		}
		return false
	}
	c4ID := ids.New(ids.BuildSource)
	c4, err := s.CreateApp(ctx, App{
		ID: c4ID, TenantID: tenant.ID, Name: c4ID, DisplayName: "src-race2",
		Type: TypeBuildSource, Repo: "https://github.com/acme/mono", Branch: "main",
		Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc4, err := s.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "svc-race2", Type: "web_service",
		BuildSourceID: c4.ID, Port: 80, Replicas: 1, Tier: "free", CreationPending: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.TransitionDeploy(ctx, c4.FirstDeployID, DeployLive, RanImage{Ref: "zot.test/tea/src4@sha256:4444"}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("live c4: ok=%v err=%v", ok, err)
	}
	if ok, err := s.ClaimBuildFanout(ctx, c4.FirstDeployID, time.Hour); err != nil || !ok {
		t.Fatalf("claim c4: ok=%v err=%v", ok, err)
	}
	if err := s.CompleteBuildFanout(ctx, c4.FirstDeployID); err != nil {
		t.Fatal(err)
	}
	if pendingContains(c4.FirstDeployID) {
		t.Fatal("c4 should be sealed while svc4 is still creation_pending")
	}
	if err := s.CompleteAppCreation(ctx, svc4.ID); err != nil {
		t.Fatal(err)
	}
	if !pendingContains(c4.FirstDeployID) {
		t.Fatal("CompleteAppCreation did not reopen c4's fan-out ledger")
	}
	// A stale concurrent CompleteBuildFanout must not seal c4 while svc4's
	// non-pending awaiting_build deploy still waits on it.
	if err := s.CompleteBuildFanout(ctx, c4.FirstDeployID); err != nil {
		t.Fatal(err)
	}
	if !pendingContains(c4.FirstDeployID) {
		t.Fatal("CompleteBuildFanout sealed c4 while svc4 still awaited it")
	}
	if _, err := s.CreateDeploy(WithAwaitingBuildDeploy(ctx, svc4.FirstDeployID), svc4.ID, TriggerCreate, "", 2, CommitInfo{BuildID: "bld-" + c4.FirstDeployID[len("dep-"):]}, ""); err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteBuildFanout(ctx, c4.FirstDeployID); err != nil {
		t.Fatal(err)
	}
	if pendingContains(c4.FirstDeployID) {
		t.Fatal("c4 stayed pending after svc4 was promoted and fan-out completed")
	}

	// 5. Race 2b: carrier's awaited build was already deactivated by a newer
	// live build while svc5 was creation_pending. CompleteAppCreation retargets
	// svc5's awaiting deploy onto the newer live build and reopens its fan-out.
	c5ID := ids.New(ids.BuildSource)
	c5, err := s.CreateApp(ctx, App{
		ID: c5ID, TenantID: tenant.ID, Name: c5ID, DisplayName: "src-race2b",
		Type: TypeBuildSource, Repo: "https://github.com/acme/mono", Branch: "main",
		Port: 80, Replicas: 1, Tier: "free",
	})
	if err != nil {
		t.Fatal(err)
	}
	svc5, err := s.CreateApp(ctx, App{
		TenantID: tenant.ID, Name: "svc-race2b", Type: "web_service",
		BuildSourceID: c5.ID, Port: 80, Replicas: 1, Tier: "free", CreationPending: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.TransitionDeploy(ctx, c5.FirstDeployID, DeployLive, RanImage{Ref: "zot.test/tea/src5@sha256:5551"}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("live c5 first: ok=%v err=%v", ok, err)
	}
	c5Second, err := s.CreateDeploy(ctx, c5.ID, TriggerNewCommit, "", 2, CommitInfo{Hash: "5555552", Message: "second"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := s.TransitionDeploy(ctx, c5Second.ID, DeployLive, RanImage{Ref: "zot.test/tea/src5@sha256:5552"}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("live c5 second: ok=%v err=%v", ok, err)
	}
	if err := s.CompleteBuildFanout(ctx, c5Second.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CompleteAppCreation(ctx, svc5.ID); err != nil {
		t.Fatal(err)
	}
	d5, err := s.GetDeploy(ctx, svc5.ID, svc5.FirstDeployID)
	if err != nil {
		t.Fatal(err)
	}
	wantB5Second := "bld-" + c5Second.ID[len("dep-"):]
	if d5.BuildID != wantB5Second || d5.Commit != "5555552" || !d5.AwaitingBuild {
		t.Fatalf("svc5 create deploy after retarget = %+v, want awaiting on %s at 5555552", d5, wantB5Second)
	}
	if !pendingContains(c5Second.ID) {
		t.Fatal("CompleteAppCreation did not reopen the superseding live build's fan-out ledger")
	}
}
