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
	"testing"
	"time"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w5/m930: every row that opens a release records the plan the release runs
// and whether it moves the service off the paid plan its instances ran onto
// Free (Render's "Updated to a free compute plan"): a new deploy, a rollback,
// a checked commit's deploy, and a waiting row promoted into its release,
// deferred or awaiting a build. A service's first deploy runs the plan it is
// created on. Every read returns what was written.
func TestPGEveryReleaseRowRecordsItsPlan(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	if first.Plan != "free" || first.FreePlanTransition {
		t.Fatalf("first deploy plan %q, move %v; want the free plan it was created on, no move", first.Plan, first.FreePlanTransition)
	}
	ontoFree := WithReleasePlan(ctx, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Tier: "free"}, Status: appv1alpha1.AppStatus{ServedTier: "starter"}})
	onStandard := WithReleasePlan(ctx, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Tier: "standard"}, Status: appv1alpha1.AppStatus{ServedTier: "starter"}})
	want := func(what string, d Deploy, plan string, move bool) {
		t.Helper()
		got, err := st.GetDeploy(ctx, row.ID, d.ID)
		if err != nil {
			t.Fatal(err)
		}
		if d.Plan != plan || d.FreePlanTransition != move || got.Plan != plan || got.FreePlanTransition != move {
			t.Fatalf("%s: written plan %q move %v, read %q %v; want %q %v", what, d.Plan, d.FreePlanTransition, got.Plan, got.FreePlanTransition, plan, move)
		}
	}
	settle := func(d Deploy) {
		t.Helper()
		if _, err := st.TransitionDeploy(ctx, d.ID, DeployLive, RanImage{Ref: "img:1"}, "", "", "", nil); err != nil {
			t.Fatal(err)
		}
	}
	settle(first)
	gen := first.Generation

	gen++
	deployed, err := st.CreateDeploy(ontoFree, row.ID, TriggerAPI, "img:1", gen, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	want("a new deploy", deployed, "free", true)

	// Behind it, a deferred deploy waits with no release, then is promoted.
	waiting, deferred, err := st.CreateDeferredDeploy(ctx, Deploy{AppID: row.ID, Trigger: TriggerAPI}, DeferredRequest{})
	if err != nil || !deferred {
		t.Fatalf("deferred=%v err=%v, want a waiting deploy", deferred, err)
	}
	want("a deferred deploy still waiting", waiting, "", false)
	settle(deployed)
	gen++
	promoted, err := st.CreateDeploy(WithDeferredDeploy(onStandard, waiting.ID), row.ID, TriggerAPI, "img:1", gen, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	want("a promoted deferred deploy", promoted, "standard", false)
	settle(promoted)

	gen++
	rollback, err := st.CreateRollbackDeploy(ontoFree, row.ID, "img:1", "img:1", deployed.ID, gen, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	want("a rollback", rollback, "free", true)
	settle(rollback)

	gen++
	checked, err := st.EnsureCheckedDeploy(ontoFree, row.ID, gen, CommitInfo{Hash: "3597548b2424b9dee1ce4b07820b0f8cb007f747"})
	if err != nil {
		t.Fatal(err)
	}
	want("a checked commit's deploy", checked, "free", true)
	settle(checked)

	planned, err := st.CreateAwaitingBuildDeploy(ctx, row.ID, TriggerAPI, "bld-"+checked.ID[len("dep-"):], CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	gen++
	built, err := st.CreateDeploy(WithAwaitingBuildDeploy(ontoFree, planned.ID), row.ID, TriggerAPI, "img:2", gen, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	want("a promoted awaiting-build deploy", built, "free", true)
}

// w27/007: every row that opens a release records the name of the registry
// credential the release pulls its image with, and keeps it through a rename
// or a delete: a service's first deploy, a new deploy, a restart, a rollback, a
// checked commit's deploy, and a waiting row promoted into its release. A
// waiting row, an anonymous pull, a deleted credential and another
// workspace's name none.
func TestPGEveryReleaseRowNamesItsRegistryCredential(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	ten, other := lifecycleTenant(t, st, "deploy-credential"), lifecycleTenant(t, st, "deploy-credential-other")
	credential := func(workspace, name string) string {
		t.Helper()
		c, err := st.CreateRegistryCredential(ctx, RegistryCredential{WorkspaceID: workspace, Name: name, Registry: "DOCKER", Host: "docker.io", Username: "acme"})
		if err != nil {
			t.Fatal(err)
		}
		return c.ID
	}
	saved, earlier, foreign := credential(ten.ID, "saved"), credential(ten.ID, "earlier"), credential(other.ID, "foreign")
	row, err := st.CreateApp(ctx, App{TenantID: ten.ID, Name: "web", Image: "acme/web:1", RegistryCredentialID: &saved, Branch: "main", Port: 80, Replicas: 1, Tier: "free"})
	if err != nil {
		t.Fatal(err)
	}
	want := func(what, id, name string) {
		t.Helper()
		got, err := st.GetDeploy(ctx, row.ID, id)
		if err != nil {
			t.Fatal(err)
		}
		if got.RegistryCredentialName != name {
			t.Errorf("%s names credential %q, want %q", what, got.RegistryCredentialName, name)
		}
	}
	gen := FirstDeployGeneration
	// opened checks a row as written and as read, then takes it live.
	opened := func(what, name string, open func() (Deploy, error)) Deploy {
		t.Helper()
		gen++
		d, err := open()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		if d.RegistryCredentialName != name {
			t.Errorf("%s was written with credential %q, want %q", what, d.RegistryCredentialName, name)
		}
		want(what, d.ID, name)
		if _, err := st.TransitionDeploy(ctx, d.ID, DeployLive, RanImage{Ref: "acme/web:1"}, "", "", "", nil); err != nil {
			t.Fatal(err)
		}
		return d
	}
	pulls := func(id *string) context.Context {
		return WithReleasePlan(ctx, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Tier: "free", RegistryCredentialID: id}})
	}
	onSaved := pulls(&saved)
	onEarlier := WithReleaseCredential(onSaved, earlier)
	deploy := func(ctx context.Context) func() (Deploy, error) {
		return func() (Deploy, error) {
			return st.CreateDeploy(ctx, row.ID, TriggerAPI, "acme/web:1", gen, CommitInfo{}, "")
		}
	}
	restart := func(ctx context.Context) func() (Deploy, error) {
		return func() (Deploy, error) {
			return st.CreateRestartDeploy(ctx, row.ID, "acme/web:1", gen, CommitInfo{}, "")
		}
	}
	rollback := func(ctx context.Context) func() (Deploy, error) {
		return func() (Deploy, error) {
			return st.CreateRollbackDeploy(ctx, row.ID, "acme/web:1", "acme/web:1", row.FirstDeployID, gen, CommitInfo{}, "")
		}
	}

	want("a service's first deploy", row.FirstDeployID, "saved")
	if _, err := st.TransitionDeploy(ctx, row.FirstDeployID, DeployLive, RanImage{Ref: "acme/web:1"}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	opened("a new deploy", "saved", deploy(onSaved))
	opened("a deploy with no credential", "", deploy(pulls(nil)))
	opened("a deploy with its credential cleared", "", deploy(pulls(new(""))))
	opened("a deploy with another workspace's credential", "", deploy(pulls(&foreign)))
	opened("a restart", "earlier", restart(onEarlier))
	opened("a rollback", "earlier", rollback(onEarlier))
	opened("a rollback that pulls anonymously", "", rollback(WithReleaseCredential(onSaved, "")))
	opened("a checked commit's deploy", "saved", func() (Deploy, error) {
		return st.EnsureCheckedDeploy(onSaved, row.ID, gen, CommitInfo{Hash: "3597548b2424b9dee1ce4b07820b0f8cb007f747"})
	})

	// Waiting rows: a deploy and a rollback deferred behind one in flight, and
	// a deploy awaiting its build.
	for _, tc := range []struct {
		trigger, name string
		promote       func(ctx context.Context) func() (Deploy, error)
		ctx           context.Context
	}{{TriggerAPI, "saved", deploy, onSaved}, {TriggerRollback, "earlier", rollback, onEarlier}} {
		gen++
		ahead, err := st.CreateDeploy(onSaved, row.ID, TriggerAPI, "acme/web:1", gen, CommitInfo{}, "")
		if err != nil {
			t.Fatal(err)
		}
		waiting, deferred, err := st.CreateDeferredDeploy(onSaved, Deploy{AppID: row.ID, Trigger: tc.trigger, Image: "acme/web:1"}, DeferredRequest{})
		if err != nil || !deferred {
			t.Fatalf("deferred %s: %v, %v", tc.trigger, deferred, err)
		}
		want("a deferred "+tc.trigger+" deploy still waiting", waiting.ID, "")
		if _, err := st.TransitionDeploy(ctx, ahead.ID, DeployLive, RanImage{Ref: "acme/web:1"}, "", "", "", nil); err != nil {
			t.Fatal(err)
		}
		if d := opened("a promoted deferred "+tc.trigger+" deploy", tc.name, tc.promote(WithDeferredDeploy(tc.ctx, waiting.ID))); d.ID != waiting.ID {
			t.Fatalf("promoted %s, want the waiting %s", d.ID, waiting.ID)
		}
	}
	planned, err := st.CreateAwaitingBuildDeploy(onSaved, row.ID, TriggerAPI, "bld-"+row.FirstDeployID[len("dep-"):], CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	want("an awaiting-build deploy still waiting", planned.ID, "")
	built := opened("a promoted awaiting-build deploy", "saved", deploy(WithAwaitingBuildDeploy(onSaved, planned.ID)))

	// A past deploy keeps the name; a release opened since reads the new one,
	// and none once the credential is gone.
	if _, err := st.UpdateRegistryCredential(ctx, ten.ID, saved, RegistryCredentialPatch{Name: new("renamed")}, func(context.Context) error { return nil }); err != nil {
		t.Fatal(err)
	}
	renamed := opened("a deploy after the rename", "renamed", deploy(onSaved))
	for _, id := range []string{saved, earlier} {
		if err := st.DeleteRegistryCredential(ctx, ten.ID, id); err != nil {
			t.Fatal(err)
		}
	}
	opened("a restart after the credential was deleted", "", restart(onEarlier))
	opened("a rollback after the credential was deleted", "", rollback(onEarlier))
	want("a deploy from before the rename", built.ID, "saved")
	want("a deploy from before the delete", renamed.ID, "renamed")
}

// w5/m930: the feed and the by-id read carry what an out-of-memory event
// recorded: the plan of the deploy whose release ran out (deploys.plan) and
// the limit a server_failed recorded as it happened (memory_limit).
func TestPGOutOfMemoryEventsCarryTheirRecordedLimit(t *testing.T) {
	ctx := context.Background()
	st := openLifecyclePG(t)
	row, first := deferredRestartApp(t, st)
	if _, err := st.TransitionDeploy(ctx, first.ID, DeployLive, RanImage{Ref: "img:1"}, "", "", "", nil); err != nil {
		t.Fatal(err)
	}
	onFree := WithReleasePlan(ctx, &appv1alpha1.App{Spec: appv1alpha1.AppSpec{Tier: "free"}, Status: appv1alpha1.AppStatus{ServedTier: "free"}})
	ran, err := st.CreateDeploy(onFree, row.ID, TriggerAPI, "img:1", first.Generation+1, CommitInfo{}, "")
	if err != nil {
		t.Fatal(err)
	}
	exit := int32(137)
	if _, err := st.TransitionDeploy(ctx, ran.ID, DeployUpdateFailed, RanImage{}, "out of memory", "", "", nil, DeployEnd{ExitCode: &exit, OOMKilled: true}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertServiceEventFacts(ctx, []ServiceEventFact{{
		SourceKey: "exit:" + row.ID + ":web-a:1", AppID: row.ID, Type: EventFactServerFailed, At: time.Now().UTC(),
		ReasonCode: EventReasonOOMKilled, MemoryLimit: "512Mi",
	}}); err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListServiceEvents(ctx, row.ID, row.TenantID, ServiceEventFilter{
		Phases: []string{EventPhaseEnded}, FactTypes: []string{string(EventFactServerFailed)},
	})
	if err != nil {
		t.Fatal(err)
	}
	var deployEnded, serverFailed *ServiceEventRow
	for i, r := range rows {
		switch {
		case r.Source == EventSourceDeploy && r.DeployID == ran.ID:
			deployEnded = &rows[i]
		case r.FactType == string(EventFactServerFailed):
			serverFailed = &rows[i]
		}
	}
	if deployEnded == nil || deployEnded.DeployPlan != "free" || serverFailed == nil || serverFailed.FactMemoryLimit != "512Mi" {
		t.Fatalf("feed = %+v, want the deploy's free plan and the server_failed's 512Mi", rows)
	}
	for _, r := range []*ServiceEventRow{deployEnded, serverFailed} {
		got, err := st.GetServiceEvent(ctx, row.TenantID, ids.Derive(ids.Event, r.Key))
		if err != nil {
			t.Fatal(err)
		}
		if got.Event.DeployPlan != r.DeployPlan || got.Event.FactMemoryLimit != r.FactMemoryLimit {
			t.Fatalf("by id %s = plan %q limit %q, want %q %q", r.Key, got.Event.DeployPlan, got.Event.FactMemoryLimit, r.DeployPlan, r.FactMemoryLimit)
		}
	}
}
