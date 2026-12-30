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

package environments

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
)

// w3/m281: Render lets only workspace Admins create resources in a protected
// environment or move them into or out of it (render.com/docs/projects).

// placementRefused reports whether err is the coded placement refusal (still
// a 403: it wraps ErrForbidden).
func placementRefused(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == core.ProtectedPlacementCode && errors.Is(err, core.ErrForbidden)
}

func TestCreatingInAProtectedEnvironmentNeedsAnAdmin(t *testing.T) {
	ctx := ctxAs("user-a")
	f := newExitFixture(t)
	developer := NewCreateResolver(f.developer())
	admin := NewCreateResolver(f.admin)

	_, err := core.ResolveEnvironmentForCreate(ctx, developer, id.EnvironmentPublicID(f.prod.ID), "tea-a")
	if !placementRefused(err) {
		t.Fatalf("developer create in protected prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
	var coded *core.CodedError
	if errors.As(err, &coded); coded.Params["environmentId"] != id.EnvironmentPublicID(f.prod.ID) {
		t.Fatalf("refusal params = %v, want the public environment id", coded.Params)
	}
	got, err := core.ResolveEnvironmentForCreate(ctx, admin, f.prod.ID, "tea-a")
	if err != nil || got.ID != f.prod.ID || !got.Protected {
		t.Fatalf("admin create in prod = %+v, %v; want prod, protected", got, err)
	}
	// Unprotected and no-environment creates are unchanged for a developer.
	if got, err := core.ResolveEnvironmentForCreate(ctx, developer, f.staging.ID, "tea-a"); err != nil || got.ID != f.staging.ID || got.Protected {
		t.Fatalf("developer create in staging = %+v, %v", got, err)
	}
	if got, err := core.ResolveEnvironmentForCreate(ctx, developer, "", "tea-a"); err != nil || got.ID != "" {
		t.Fatalf("developer create with no environment = %+v, %v", got, err)
	}
	// Re-reading an existing member's environment places nothing.
	if got, err := core.ResolveEnvironmentMembership(ctx, developer, f.prod.ID, "tea-a"); err != nil || got.ID != f.prod.ID {
		t.Fatalf("developer membership read of prod = %+v, %v", got, err)
	}
}

func TestAnAuthzOutageOnAProtectedCreateIsNotARoleRefusal(t *testing.T) {
	ctx := ctxAs("user-a")
	f := newExitFixture(t)
	down := &Service{Base: &core.Base{Authz: unavailableChecker{}}, Store: f.st}
	_, err := core.ResolveEnvironmentForCreate(ctx, NewCreateResolver(down), f.prod.ID, "tea-a")
	if !errors.Is(err, core.ErrAuthzUnavailable) || placementRefused(err) {
		t.Fatalf("create with authz down = %v, want ErrAuthzUnavailable, not a role refusal", err)
	}
}

func TestMovingAServiceIntoOrOutOfAProtectedEnvironmentNeedsAnAdmin(t *testing.T) {
	ctx := ctxAs("user-a")
	f := newExitFixture(t)
	dev := f.developer()

	// Out of protected prod into bare staging.
	if _, err := dev.SetServices(ctx, f.staging.ID, []string{"web"}); !placementRefused(err) {
		t.Fatalf("developer move out of prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
	// Out of prod into Unassigned (prod's membership replaced without web).
	if _, err := dev.SetServices(ctx, f.prod.ID, nil); !placementRefused(err) {
		t.Fatalf("developer unassign from prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
	if got := f.servicesIn(t, f.prod); !slices.Equal(got, []string{"web"}) {
		t.Fatalf("refused moves changed prod: %v", got)
	}
	// The admin moves it to staging; the developer cannot move it back in.
	if _, err := f.admin.SetServices(ctx, f.staging.ID, []string{"web"}); err != nil {
		t.Fatalf("admin move to staging: %v", err)
	}
	if _, err := dev.SetServices(ctx, f.prod.ID, []string{"web"}); !placementRefused(err) {
		t.Fatalf("developer move into prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
	if got := f.servicesIn(t, f.staging); !slices.Equal(got, []string{"web"}) {
		t.Fatalf("refused move-in changed staging: %v", got)
	}
	if _, err := f.admin.SetServices(ctx, f.prod.ID, []string{"web"}); err != nil {
		t.Fatalf("admin move into prod: %v", err)
	}
}

func TestMovingADatastoreIntoAProtectedEnvironmentNeedsAnAdmin(t *testing.T) {
	ctx := ctxAs("user-a")
	f := newExitFixture(t)
	dbs := newDatabaseIndex()
	dbs.add(postgres.PostgresView{ID: "dpg-one", OwnerID: "tea-a", ProjectID: "prj-1", EnvironmentID: f.staging.ID})
	dev := f.developer()
	dev.Databases, f.admin.Databases = dbs, dbs

	if _, err := dev.SetDatabases(ctx, f.prod.ID, []string{"dpg-one"}); !placementRefused(err) {
		t.Fatalf("developer move into prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
	if got := id.EnvironmentStorageID(dbs.dbs["dpg-one"].EnvironmentID); got != f.staging.ID {
		t.Fatalf("a refused move-in changed placement to %q", got)
	}
	if _, err := f.admin.SetDatabases(ctx, f.prod.ID, []string{"dpg-one"}); err != nil {
		t.Fatalf("admin move into prod: %v", err)
	}
}

// w6/m1175: Render's boundary is protection. A developer moves resources out
// of and into an environment that is only isolated or IP-restricted, and an
// environment this workspace's reads have never seen still needs an Admin.
func TestADeveloperMovesInAndOutOfAnUnprotectedEnvironment(t *testing.T) {
	ctx := ctxAs("user-a")
	for name, req := range map[string]CreateEnvironmentRequest{
		"isolated":      {NetworkIsolationEnabled: true},
		"IP-restricted": {IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "203.0.113.7/32"}}},
		"isolated and IP-restricted": {NetworkIsolationEnabled: true,
			IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "203.0.113.7/32"}}},
	} {
		t.Run(name, func(t *testing.T) {
			f := newExitFixture(t)
			req.ProjectID, req.Name = "prj-1", "guarded"
			view, err := f.admin.CreateWithACL(ctx, req)
			if err != nil {
				t.Fatal(err)
			}
			guarded, _ := f.st.GetEnvironment(ctx, view.ID)
			if _, err := f.admin.SetServices(ctx, f.staging.ID, []string{"web"}); err != nil {
				t.Fatal(err)
			}
			dev := f.developer()

			if _, err := dev.SetServices(ctx, guarded.ID, []string{"web"}); err != nil {
				t.Fatalf("developer move in = %v, want admitted", err)
			}
			if got := f.servicesIn(t, guarded); !slices.Equal(got, []string{"web"}) {
				t.Fatalf("services after the move in = %v, want web", got)
			}
			// Into protected prod it is still the target's refusal.
			if _, err := dev.SetServices(ctx, f.prod.ID, []string{"web"}); !placementRefused(err) {
				t.Fatalf("developer move from guarded into prod = %v, want %s", err, core.ProtectedPlacementCode)
			}
			if _, err := dev.SetServices(ctx, f.staging.ID, []string{"web"}); err != nil {
				t.Fatalf("developer move out = %v, want admitted", err)
			}
			if got := f.servicesIn(t, guarded); len(got) != 0 {
				t.Fatalf("services after the move out = %v, want none", got)
			}

			exit, err := dev.loadExitGuard(ctx, "tea-a")
			if err != nil {
				t.Fatal(err)
			}
			if err := exit(guarded.ID); err != nil {
				t.Fatalf("developer leaving %s = %v, want admitted", name, err)
			}
			if err := exit(f.prod.ID); !placementRefused(err) {
				t.Fatalf("developer leaving protected prod = %v, want %s", err, core.ProtectedPlacementCode)
			}
			if err := exit("env-unseen"); !errors.Is(err, core.ErrForbidden) {
				t.Fatalf("developer leaving an environment the guard never read = %v, want ErrForbidden", err)
			}
		})
	}
}

// unavailableChecker is an OpenFGA that cannot answer.
type unavailableChecker struct{}

func (unavailableChecker) Check(context.Context, string, string, string) (bool, error) {
	return false, errors.New("fga down")
}

// w3/m292: this package admits the create and the move in of a Blueprint's own
// sync (no identity, core.WithBlueprintSync) in a protected environment. Which
// Blueprint may place there is asked before the sync's first write
// (apps.requireStackReach). It takes nothing out of one, whatever else the
// environment sets: that is an Admin's. One that is not protected it leaves as a
// Developer does (w6/m1175). A member's call carrying the mark is
// gated both ways.
func TestABlueprintSyncEntersAProtectedEnvironmentAndLeavesNone(t *testing.T) {
	f := newExitFixture(t)
	dev := f.developer()
	acl := func(name, protectedStatus string, isolated bool, rules ...core.IPAllowListEntry) string {
		t.Helper()
		v, err := f.admin.CreateWithACL(ctxAs("user-a"), CreateEnvironmentRequest{ProjectID: "prj-1", Name: name,
			ProtectedStatus: protectedStatus, NetworkIsolationEnabled: isolated, IPAllowList: rules})
		if err != nil {
			t.Fatal(err)
		}
		return id.EnvironmentStorageID(v.ID)
	}
	rule := core.IPAllowListEntry{CIDRBlock: "203.0.113.7/32"}
	leaves := []struct {
		name, id string
		refused  bool // with the placement code
	}{
		{"protected", acl("protected", ProtectedStatusProtected, false), true},
		{"protected and isolated", f.prod.ID, true},
		{"protected with IP rules", acl("protected-rules", ProtectedStatusProtected, false, rule), true},
		{"isolated", acl("isolated", ProtectedStatusUnprotected, true), false},
		{"IP rules", acl("rules", ProtectedStatusUnprotected, false, rule), false},
		{"none of these", f.staging.ID, false},
	}
	sync := core.WithBlueprintSync(core.WithActingTenant(context.Background(), "tea-a"))
	if got, err := core.ResolveEnvironmentForCreate(sync, NewCreateResolver(dev), f.prod.ID, "tea-a"); err != nil || got.ID != f.prod.ID {
		t.Fatalf("Blueprint sync create in prod = %+v, %v; want prod", got, err)
	}
	guard, err := ExitGuards(dev).Load(sync, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	adminGuard, err := ExitGuards(f.admin).Load(ctxAs("user-a"), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	for _, from := range leaves {
		if err := guard(from.id); placementRefused(err) != from.refused || (err != nil && !from.refused) {
			t.Errorf("Blueprint sync leaving an environment (%s) = %v, want refused %v", from.name, err, from.refused)
		}
		if err := adminGuard(from.id); err != nil {
			t.Errorf("an Admin leaving an environment (%s) = %v, want admitted", from.name, err)
		}
	}

	member := core.WithBlueprintSync(ctxAs("user-a"))
	if _, err := core.ResolveEnvironmentForCreate(member, NewCreateResolver(dev), f.prod.ID, "tea-a"); !placementRefused(err) {
		t.Fatalf("member's marked create in prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
	guard, err = ExitGuards(dev).Load(member, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := guard(f.prod.ID); !placementRefused(err) {
		t.Fatalf("member's marked exit from prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
}

// w22/m603: "Moving a group into or out of a protected environment requires an
// admin" (Render CLI v2.38.0 `sandbox-groups environment set`). The rule holds
// on both sides of a move, on Render's environment-resources routes, and a
// refused request leaves the group, and every other member it names, where
// they were. A Developer still moves a group between unprotected environments.
func TestMovingASandboxGroupIntoOrOutOfAProtectedEnvironmentNeedsAnAdmin(t *testing.T) {
	ctx := ctxAs("user-a")
	f := newExitFixture(t)
	groups := &fakeSandboxGroupIndex{}
	g := groups.add("tea-a")
	dev := f.developer()
	dev.SandboxGroups, f.admin.SandboxGroups = groups, groups
	prod, staging, qa := id.EnvironmentPublicID(f.prod.ID), id.EnvironmentPublicID(f.staging.ID), id.EnvironmentPublicID(f.qa.ID)

	// Unprotected moves stay open to a Developer.
	if _, err := dev.ChangeResources(ctx, staging, []string{g}, true); err != nil || groups.in(g) != staging {
		t.Fatalf("developer into staging = %v; group in %q", err, groups.in(g))
	}
	// Into protected prod.
	if _, err := dev.ChangeResources(ctx, prod, []string{g}, true); !placementRefused(err) {
		t.Fatalf("developer into prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
	if groups.in(g) != staging {
		t.Fatalf("a refused move-in left the group in %q, want staging", groups.in(g))
	}
	if _, err := f.admin.ChangeResources(ctx, prod, []string{g}, true); err != nil || groups.in(g) != prod {
		t.Fatalf("admin into prod = %v; group in %q", err, groups.in(g))
	}
	// Out of prod: by removal, and by an add elsewhere, which also names a
	// service; neither changes anything.
	if _, err := dev.ChangeResources(ctx, prod, []string{g}, false); !placementRefused(err) {
		t.Fatalf("developer removal from prod = %v, want %s", err, core.ProtectedPlacementCode)
	}
	web := id.New(id.Service)
	writes := &countingServiceStore{fakeStore: f.st}
	dev.Store = writes
	_, err := dev.ChangeResources(ctx, qa, []string{web, g}, true)
	var coded *core.CodedError
	if !placementRefused(err) || !errors.As(err, &coded) || coded.Params["environmentId"] != prod {
		t.Fatalf("developer move from prod to qa = %v, want %s naming prod", err, core.ProtectedPlacementCode)
	}
	if groups.in(g) != prod || writes.calls != 0 {
		t.Fatalf("refused moves out: group in %q, %d service writes; want the group in prod and no write, not one undone", groups.in(g), writes.calls)
	}
	if _, err := f.admin.ChangeResources(ctx, qa, []string{g}, true); err != nil || groups.in(g) != qa {
		t.Fatalf("admin move from prod to qa = %v; group in %q", err, groups.in(g))
	}
	if _, err := dev.ChangeResources(ctx, qa, []string{g}, false); err != nil || groups.in(g) != "" {
		t.Fatalf("developer removal from qa = %v; group in %q", err, groups.in(g))
	}
}

// countingServiceStore counts service placement writes, so a test can tell a
// request refused before any change from one whose change was undone.
type countingServiceStore struct {
	*fakeStore
	calls int
}

func (c *countingServiceStore) ChangeEnvironmentServices(ctx context.Context, environmentID, projectID, tenantID string, serviceIDs []string, add bool, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	c.calls++
	return c.fakeStore.ChangeEnvironmentServices(ctx, environmentID, projectID, tenantID, serviceIDs, add, exit)
}
