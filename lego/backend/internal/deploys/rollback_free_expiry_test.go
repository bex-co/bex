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
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// rollback_free_expiry_test.go is w41/m5/t002. Render's rollbacks page (§ Build
// retention, read 2026-12-21): "a build artifact for a free web service
// expires 7 days after it's created, _unless_ it's the service's current live
// build artifact. This behavior is independent of the build retention limit."
// render.com/docs/free now lists Rollbacks with no qualifier. bex held a Free
// web service to its two most recent previous deploys (w8/262) and expired
// nothing by age.

const day = 24 * time.Hour

// freeHistory is an image service whose deploys went live in turn, oldest
// first, the i-th created ages[i] before the service's clock (fixedNow) from
// a digest of its own; the last one is live. saved and running are the plan
// saved for the next deploy and the plan its instances run (w6/m609).
func freeHistory(t *testing.T, saved, running, svcType string, ages ...time.Duration) (*Service, *fakeStore, []store.Deploy) {
	t.Helper()
	ds := newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Tier, app.Spec.Type, app.Status.ServedTier = saved, svcType, running
	app.Spec.Image = "docker.io/traefik/whoami:v1.10.4"
	rows := make([]store.Deploy, len(ages))
	for i, age := range ages {
		digest := fmt.Sprintf("sha256:%064d", i+1)
		rows[i] = liveDeploy(t, ds, "srv-1", "docker.io/traefik/whoami:v1.10.4", int64(i+1), "docker.io/traefik/whoami@"+digest)
		ageDeploy(ds, "srv-1", rows[i].ID, age)
		rows[i] = mustDeploy(t, ds, "srv-1", rows[i].ID)
	}
	last := rows[len(rows)-1]
	app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: last.Generation, Digest: last.PulledDigest()}
	svc, _ := newService(ds, app)
	recordLiveReleases(t, svc)
	return svc, ds, rows
}

// ageDeploy makes appID's deploy id created age before fixedNow.
func ageDeploy(ds *fakeStore, appID, id string, age time.Duration) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i, row := range ds.byApp[appID] {
		if row.ID == id {
			ds.byApp[appID][i].CreatedAt = fixedNow().Add(-age)
		}
	}
}

// wantExpired asserts that a rollback to target is the 409 an evicted build
// gets, naming Free's 7 days, and that it changed nothing.
func wantExpired(t *testing.T, svc *Service, ds *fakeStore, target store.Deploy) {
	t.Helper()
	ctx := context.Background()
	before, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50})
	_, err := svc.Rollback(ctx, "web", target.ID)
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("rollback to %s = %v, want a conflict", target.ID, err)
	}
	for _, want := range []string{target.ID, "no longer stored", "Free web service's builds are kept for 7 days", "Deploy its image again"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal %q does not say %q", err, want)
		}
	}
	if after, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50}); len(after) != len(before) {
		t.Fatalf("the refused rollback added a deploy row: %d, was %d", len(after), len(before))
	}
	if app := getApp(t, svc.Client, "web"); app.Spec.ReleaseConfig != nil || app.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "" {
		t.Fatalf("the refused rollback wrote the App: %+v %v", app.Spec.ReleaseConfig, app.Annotations)
	}
}

// goneByID is each listed deploy's BuildGone, and Get's agrees with it.
func goneByID(t *testing.T, svc *Service) map[string]bool {
	t.Helper()
	rows, err := svc.List(context.Background(), "web", ListFilter{})
	if err != nil {
		t.Fatal(err)
	}
	gone := map[string]bool{}
	for _, r := range rows {
		gone[r.ID] = r.BuildGone
		if one, err := svc.Get(context.Background(), "web", r.ID); err != nil || one.BuildGone != r.BuildGone {
			t.Errorf("Get(%s) BuildGone = %v (err %v), List says %v", r.ID, one.BuildGone, err, r.BuildGone)
		}
	}
	return gone
}

// Five replaced deploys built 1 to 6 days ago roll back on every surface,
// however deep they sit; the one built 8 days ago does not, however few
// deploys sit after it, and every read marks it gone.
func TestAFreeWebServicesBuildsExpireSevenDaysAfterTheyAreBuilt(t *testing.T) {
	ages := []time.Duration{8 * day, 6 * day, 4 * day, 3 * day, 2 * day, 1 * day, 12 * time.Hour}
	for _, surface := range rollbackSurfaces() {
		t.Run(surface.name, func(t *testing.T) {
			svc, ds, rows := freeHistory(t, "free", "free", appv1alpha1.TypeWebService, ages...)
			before, _ := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{Limit: 50})
			accepted, body := surface.roll(t, svc, rows[0].ID)
			if accepted || !strings.Contains(body, "no longer stored") || !strings.Contains(body, "kept for 7 days") {
				t.Fatalf("rollback to the 8-day-old build: accepted=%v %q, want the no-longer-stored refusal", accepted, body)
			}
			if after, _ := ds.ListDeploys(context.Background(), "srv-1", store.DeployFilter{Limit: 50}); len(after) != len(before) {
				t.Fatalf("the refused rollback added a deploy row: %d, was %d", len(after), len(before))
			}
			// Each on a service of its own, so no rollback waits behind another.
			for i := 1; i <= 5; i++ {
				svc, _, rows := freeHistory(t, "free", "free", appv1alpha1.TypeWebService, ages...)
				if accepted, body := surface.roll(t, svc, rows[i].ID); !accepted {
					t.Errorf("rollback to the build %s old: %s", ages[i], body)
				}
			}
		})
	}

	svc, ds, rows := freeHistory(t, "free", "free", appv1alpha1.TypeWebService, ages...)
	wantExpired(t, svc, ds, rows[0])
	gone := goneByID(t, svc)
	for i, d := range rows {
		if gone[d.ID] != (i == 0) {
			t.Errorf("deploy %d (%s old) BuildGone = %v, want only the 8-day-old one gone", i+1, ages[i], gone[d.ID])
		}
	}
	if pre := rollbackPrecondition(t, svc, "web"); pre != "" {
		t.Errorf("rollback precondition = %q, want none: five builds are younger than 7 days", pre)
	}
}

// The expiry falls exactly 7 days after the build: a moment before, the build
// is a target.
func TestAFreeBuildExpiresAtSevenDays(t *testing.T) {
	for age, gone := range map[time.Duration]bool{
		7*day - time.Minute: false,
		7 * day:             true,
	} {
		svc, _, rows := freeHistory(t, "free", "free", appv1alpha1.TypeWebService, age, time.Hour)
		if got := goneByID(t, svc)[rows[0].ID]; got != gone {
			t.Errorf("a build %s old: BuildGone = %v, want %v", age, got, gone)
		}
	}
}

// With the 8-day-old build the only one replaced, deployActions offers no
// rollback, as the verb refuses it.
func TestDeployActionsCountNoExpiredFreeBuild(t *testing.T) {
	svc, _, _ := freeHistory(t, "free", "free", appv1alpha1.TypeWebService, 8*day, time.Hour)
	if pre := rollbackPrecondition(t, svc, "web"); pre != core.PrecondNoEligibleRollbackTarget {
		t.Errorf("rollback precondition = %q, want no_eligible_rollback_target", pre)
	}
}

// A build's age counts from the build, not from the deploy that ran it: a
// rollback deploy two days old that ran a build first deployed nine days ago
// expires with it, while the build of a five-day-old deploy is kept.
func TestAFreeBuildsAgeCountsFromItsFirstDeploy(t *testing.T) {
	ctx := context.Background()
	ds := newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Tier, app.Spec.Type, app.Status.ServedTier = "free", appv1alpha1.TypeWebService, "free"
	app.Spec.Image, app.Spec.Repo = "", "https://github.com/a/app"
	built := liveDeploy(t, ds, "srv-1", "", 1, clusterRepo+":gen-1@"+digestOld)
	kept := liveDeploy(t, ds, "srv-1", "", 2, clusterRepo+":gen-2@"+digestPrev)
	reused, err := ds.CreateRollbackDeploy(ctx, "srv-1", "", clusterRepo+":gen-1@"+digestOld, built.ID, 3, store.CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := ds.CloseDeploy(ctx, reused.ID, store.DeployLive, clusterRepo+":gen-1@"+digestOld); err != nil || !won {
		t.Fatalf("close the rollback live: won=%v err=%v", won, err)
	}
	live := liveDeploy(t, ds, "srv-1", "", 4, clusterRepo+":gen-4@"+digestLive)
	for id, age := range map[string]time.Duration{built.ID: 9 * day, kept.ID: 5 * day, reused.ID: 2 * day, live.ID: day} {
		ageDeploy(ds, "srv-1", id, age)
	}
	app.Status.Image = clusterRepo + ":gen-4@" + digestLive
	app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 4, Digest: digestLive}
	svc, _ := newService(ds, app)

	recordLiveReleases(t, svc)
	gone := goneByID(t, svc)
	if !gone[built.ID] || !gone[reused.ID] || gone[kept.ID] || gone[live.ID] {
		t.Errorf("BuildGone = %v, want the 9-day-old build gone under both of its deploys", gone)
	}
	reusedRow := mustDeploy(t, ds, "srv-1", reused.ID)
	before, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50})
	if _, err := svc.Rollback(ctx, "web", reusedRow.ID); !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "kept for 7 days") {
		t.Fatalf("rollback to a 2-day-old deploy of a 9-day-old build = %v, want the Free expiry", err)
	}
	if after, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50}); len(after) != len(before) {
		t.Fatal("the refused rollback added a deploy row")
	}
	if _, err := svc.Rollback(ctx, "web", kept.ID); err != nil {
		t.Fatalf("rollback to the 5-day-old build: %v", err)
	}
}

// The build serving now never expires: not the live deploy's, however old,
// and not a replaced deploy that ran it, as after a rollback to it.
func TestAFreeServicesLiveBuildNeverExpires(t *testing.T) {
	ctx := context.Background()
	svc, ds, rows := freeHistory(t, "free", "free", appv1alpha1.TypeWebService, 40*day, 30*day)
	if gone := goneByID(t, svc); gone[rows[1].ID] {
		t.Error("the live deploy of a 30-day-old build reads as gone")
	}

	// A rollback to the 30-day-old build ran it again, and a later deploy of
	// the same build replaced that one: the build still serves.
	again, err := ds.CreateRollbackDeploy(ctx, "srv-1", "", rows[1].ResolvedImage, rows[1].ID, 3, store.CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if won, err := ds.CloseDeploy(ctx, again.ID, store.DeployLive, rows[1].ResolvedImage); err != nil || !won {
		t.Fatalf("close the rollback live: won=%v err=%v", won, err)
	}
	gone := goneByID(t, svc)
	if gone[rows[1].ID] || gone[again.ID] {
		t.Errorf("BuildGone = %v, want the serving build kept under both of its deploys", gone)
	}
	if !gone[rows[0].ID] {
		t.Error("the 40-day-old build that is not serving reads as kept")
	}
}

// The expiry is a Free web service's, judged while either plan is Free
// (w5/m930): a Free service with Starter saved still runs Free, and a Starter
// service with Free saved would run the rollback on Free. A paid web service,
// and a Free service of another type, roll back to a 30-day-old build the
// registry still holds.
func TestTheFreeExpiryHoldsWhileEitherPlanIsFree(t *testing.T) {
	for name, tc := range map[string]struct {
		saved, running, svcType string
		expires                 bool
	}{
		"Free running, Starter saved": {"starter", "free", appv1alpha1.TypeWebService, true},
		"Starter running, Free saved": {"free", "starter", appv1alpha1.TypeWebService, true},
		"a paid web service":          {"starter", "starter", appv1alpha1.TypeWebService, false},
		"a free private service":      {"free", "free", appv1alpha1.TypePrivateService, false},
		"a free background worker":    {"free", "free", appv1alpha1.TypeBackgroundWorker, false},
	} {
		t.Run(name, func(t *testing.T) {
			svc, ds, rows := freeHistory(t, tc.saved, tc.running, tc.svcType, 30*day, 20*day, time.Hour)
			if gone := goneByID(t, svc); gone[rows[0].ID] != tc.expires {
				t.Errorf("BuildGone for the 30-day-old build = %v, want %v", gone[rows[0].ID], tc.expires)
			}
			pre := rollbackPrecondition(t, svc, "web")
			if !tc.expires {
				if pre != "" {
					t.Errorf("rollback precondition = %q, want none", pre)
				}
				if _, err := svc.Rollback(context.Background(), "web", rows[0].ID); err != nil {
					t.Fatalf("rollback to the 30-day-old build: %v", err)
				}
				return
			}
			if pre != core.PrecondNoEligibleRollbackTarget {
				t.Errorf("rollback precondition = %q, want no_eligible_rollback_target", pre)
			}
			wantExpired(t, svc, ds, rows[0])
		})
	}
}

// planDeploy records that appID's deploy id ran plan (Deploy.Plan, w5/m930).
func planDeploy(ds *fakeStore, appID, id, plan string) {
	ds.mu.Lock()
	defer ds.mu.Unlock()
	for i, row := range ds.byApp[appID] {
		if row.ID == id {
			ds.byApp[appID][i].Plan = plan
		}
	}
}

// upgradedService is a web service with Starter saved and running whose build
// was made 8 days ago on builtOn (built). The plan change's deploy ran that
// build again on Starter 2 days ago (moved), and a build of an hour ago
// serves.
func upgradedService(t *testing.T, builtOn string) (svc *Service, ds *fakeStore, built, moved store.Deploy) {
	t.Helper()
	ds = newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Tier, app.Spec.Type, app.Status.ServedTier = "starter", appv1alpha1.TypeWebService, "starter"
	app.Spec.Image = "docker.io/traefik/whoami:v1.10.4"
	old, serving := "sha256:"+strings.Repeat("1", 64), "sha256:"+strings.Repeat("4", 64)
	built = liveDeploy(t, ds, "srv-1", "docker.io/traefik/whoami:v1.10.1", 1, "docker.io/traefik/whoami@"+old)
	moved = liveDeploy(t, ds, "srv-1", "docker.io/traefik/whoami:v1.10.1", 2, "docker.io/traefik/whoami@"+old)
	live := liveDeploy(t, ds, "srv-1", "docker.io/traefik/whoami:v1.10.4", 3, "docker.io/traefik/whoami@"+serving)
	for id, row := range map[string]struct {
		age  time.Duration
		plan string
	}{built.ID: {8 * day, builtOn}, moved.ID: {2 * day, "starter"}, live.ID: {time.Hour, "starter"}} {
		ageDeploy(ds, "srv-1", id, row.age)
		planDeploy(ds, "srv-1", id, row.plan)
	}
	app.Status.ImageDigest = &appv1alpha1.ImageDigestStatus{Generation: 3, Digest: serving}
	svc, _ = newService(ds, app)
	recordLiveReleases(t, svc)
	return svc, ds, mustDeploy(t, ds, "srv-1", built.ID), mustDeploy(t, ds, "srv-1", moved.ID)
}

// w41/016: Render's Free web service build "expires 7 days after it's
// created" (render.com/docs/rollbacks § Build retention), and an expired build
// is gone, so a paid plan brings none back. bex's registry still holds it
// (ADR060 D4), so bex-api judges it by the plan its first deploy ran: a build
// made on Free 8 days ago stays expired once both plans are Starter, on every
// surface and under the Starter deploy that ran it again, while a build made
// on a paid plan as long ago rolls back, and so does one whose deploy recorded
// no plan.
func TestAFreeWebServicesExpiredBuildStaysExpiredOnAPaidPlan(t *testing.T) {
	buildAvailable := deployGQLType.Fields()["buildAvailable"].Resolve
	available := func(t *testing.T, svc *Service, id string) bool {
		t.Helper()
		v, err := svc.Get(context.Background(), "web", id)
		if err != nil {
			t.Fatal(err)
		}
		got, err := buildAvailable(graphql.ResolveParams{Source: v})
		if err != nil {
			t.Fatal(err)
		}
		return got.(bool)
	}

	t.Run("built on Free", func(t *testing.T) {
		svc, ds, built, moved := upgradedService(t, "free")
		if available(t, svc, built.ID) || available(t, svc, moved.ID) {
			t.Error("buildAvailable is true for the build made on Free 8 days ago, want false under both of its deploys")
		}
		if gone := goneByID(t, svc); !gone[built.ID] || !gone[moved.ID] {
			t.Errorf("BuildGone = %v, want the Free build gone under both of its deploys", gone)
		}
		if pre := rollbackPrecondition(t, svc, "web"); pre != core.PrecondNoEligibleRollbackTarget {
			t.Errorf("rollback precondition = %q, want no_eligible_rollback_target", pre)
		}
		wantExpired(t, svc, ds, built)
		wantExpired(t, svc, ds, moved)
		for _, surface := range rollbackSurfaces() {
			accepted, body := surface.roll(t, svc, built.ID)
			if accepted || !strings.Contains(body, "no longer stored") || !strings.Contains(body, "kept for 7 days") {
				t.Errorf("%s rollback to the expired Free build: accepted=%v %q, want the Free expiry", surface.name, accepted, body)
			}
		}
	})

	for name, builtOn := range map[string]string{
		"built on Starter":                     "starter",
		"built before deploys recorded a plan": "",
	} {
		t.Run(name, func(t *testing.T) {
			svc, _, built, _ := upgradedService(t, builtOn)
			if !available(t, svc, built.ID) {
				t.Error("buildAvailable is false for an 8-day-old build not made on Free")
			}
			if pre := rollbackPrecondition(t, svc, "web"); pre != "" {
				t.Errorf("rollback precondition = %q, want none", pre)
			}
			if _, err := svc.Rollback(context.Background(), "web", built.ID); err != nil {
				t.Fatalf("rollback to the 8-day-old build: %v", err)
			}
		})
	}
}

// fourLiveDeploys is an image service whose four deploys each went live in
// turn: D4 is live and D3, D2, D1 are the previous ones, newest first.
func fourLiveDeploys(t *testing.T, tier, svcType string) (svc *Service, ds *fakeStore, d1, d2, d3, d4 store.Deploy) {
	t.Helper()
	return fourLiveDeploysOn(t, tier, tier, svcType)
}

// fourLiveDeploysOn is fourLiveDeploys with saved, the plan saved for the
// next deploy, beside running, the plan its instances run (w6/m609).
func fourLiveDeploysOn(t *testing.T, saved, running, svcType string) (svc *Service, ds *fakeStore, d1, d2, d3, d4 store.Deploy) {
	t.Helper()
	ds = newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Tier, app.Spec.Type, app.Status.ServedTier = saved, svcType, running
	app.Spec.Image = "docker.io/traefik/whoami:v1.10.4"
	mk := func(gen int64, tag, digest string) store.Deploy {
		return liveDeploy(t, ds, "srv-1", "docker.io/traefik/whoami:"+tag, gen, "docker.io/traefik/whoami@sha256:"+strings.Repeat(digest, 64))
	}
	d1, d2, d3, d4 = mk(1, "v1.10.1", "1"), mk(2, "v1.10.2", "2"), mk(3, "v1.10.3", "3"), mk(4, "v1.10.4", "4")
	svc, _ = newService(ds, app)
	recordLiveReleases(t, svc)
	return svc, ds, d1, d2, d3, d4
}

// The two-deploy limit is gone (render.com/docs/free no longer states it): a
// Free web service whose builds are all younger than 7 days rolls back to its
// third previous deploy.
func TestAFreeWebServiceRollsBackPastItsTwoMostRecentPreviousDeploys(t *testing.T) {
	svc, _, d1, _, _, _ := fourLiveDeploys(t, "free", appv1alpha1.TypeWebService)
	if gone := goneByID(t, svc); gone[d1.ID] {
		t.Error("the third previous deploy reads as gone")
	}
	if _, err := svc.Rollback(context.Background(), "web", d1.ID); err != nil {
		t.Fatalf("rollback to the third previous deploy: %v", err)
	}
}

// A rollback refusal says how to bring the deploy back, in the terms of the
// target deploy's own source: its commit, its image, or a build of the linked
// build source (QA round 161).
func TestRedeployHintFollowsTheTargetsSource(t *testing.T) {
	repo := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Repo: "https://github.com/a/app"}}
	image := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Image: "docker.io/traefik/whoami:v1.10.1"}}
	linked := &appv1alpha1.App{Spec: appv1alpha1.AppSpec{BuildSource: &appv1alpha1.BuildSourceLink{}}}
	built := store.Deploy{Commit: "7e9ae1d5bf898167b01d5fad9327d8d08daabc03"}
	ran := store.Deploy{Image: "docker.io/traefik/whoami:v1.10.0"}
	for name, tc := range map[string]struct {
		app     *appv1alpha1.App
		target  store.Deploy
		capital bool
		want    string
	}{
		"a build":                               {repo, built, false, "deploy its commit again"},
		"a build, capitalized":                  {repo, built, true, "Deploy its commit again"},
		"a build with no recorded commit":       {repo, store.Deploy{}, false, "deploy its commit again"},
		"an image":                              {image, ran, false, "deploy its image again"},
		"an image, capitalized":                 {image, ran, true, "Deploy its image again"},
		"an image before the switch to a repo":  {repo, ran, false, "deploy its image again"},
		"a build before the switch to an image": {image, built, false, "deploy its commit again"},
		"a linked service's build":              {linked, built, false, "build its commit again in the build source"},
	} {
		if got := redeployHint(tc.app, tc.target, tc.capital); got != tc.want {
			t.Errorf("%s: redeployHint = %q, want %q", name, got, tc.want)
		}
	}
}

// The expiry is judged again on the App the rollback's release write changes,
// read under the trigger lock: a Free plan saved between the verb's first
// read and that write cannot take an expired build onto Free, since the
// release runs the saved plan. A save after the write waits for the next
// deploy, and the operator runs the rollback on the spec it was requested
// with (w22/m787).
func TestAPlanSavedWhileARollbackOpensCannotTakeAnExpiredBuildOntoFree(t *testing.T) {
	ctx := context.Background()
	ds := newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Tier, app.Spec.Type, app.Status.ServedTier = "starter", appv1alpha1.TypeWebService, "starter"
	app.Spec.Image = "docker.io/traefik/whoami:v1.10.4"
	old := liveDeploy(t, ds, "srv-1", "docker.io/traefik/whoami:v1.10.1", 1, "docker.io/traefik/whoami@sha256:"+strings.Repeat("1", 64))
	liveDeploy(t, ds, "srv-1", "docker.io/traefik/whoami:v1.10.4", 2, "docker.io/traefik/whoami@sha256:"+strings.Repeat("4", 64))
	ageDeploy(ds, "srv-1", old.ID, 10*day)
	var saved sync.Once
	cl := interceptor.NewClient(fakeClient(app).(client.WithWatch), interceptor.Funcs{
		// The save lands once the verb has read the App, before its write.
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			saved.Do(func() {
				live := &appv1alpha1.App{}
				if err := c.Get(ctx, client.ObjectKeyFromObject(obj), live); err != nil {
					t.Error(err)
					return
				}
				live.Spec.Tier = "free"
				if err := c.Update(ctx, live); err != nil {
					t.Error(err)
				}
			})
			return c.Patch(ctx, obj, patch, opts...)
		},
	})
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default", Clock: fixedNow}, Store: ds}
	recordLiveReleases(t, svc)
	before, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50})
	_, err := svc.Rollback(ctx, "web", old.ID)
	if !errors.Is(err, core.ErrConflict) || !strings.Contains(err.Error(), "kept for 7 days") {
		t.Fatalf("rollback with Free saved before its write = %v, want the Free expiry", err)
	}
	got := getApp(t, cl, "web")
	if got.Spec.ReleaseConfig != nil || got.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "" {
		t.Fatalf("the refused rollback stamped a release: %+v %v", got.Spec.ReleaseConfig, got.Annotations)
	}
	if after, _ := ds.ListDeploys(ctx, "srv-1", store.DeployFilter{Limit: 50}); len(after) != len(before) {
		t.Fatalf("the refused rollback added a deploy row: %d, was %d", len(after), len(before))
	}
}
