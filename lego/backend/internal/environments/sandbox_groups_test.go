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
	"fmt"
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w22/m603: Render's CLI v2.38.0 and SDK v1.10.0 put a sandbox group in a
// project environment, move it and take it out with POST and DELETE
// /environments/{id}/resources alone. The client sequences themselves are
// replayed over REST in internal/sandbox (group_environment_contract_test.go);
// this file holds the membership rules.

// fakeSandboxGroupIndex holds sandbox groups as their store rows; its move is
// the store's compare-and-set: a group no longer where the caller saw it stays
// where it is, and the answer says where that is.
type fakeSandboxGroupIndex struct {
	groups []store.SandboxGroup
	// refuse fails every move of that group, with refuseWith when it is set.
	refuse     string
	refuseWith error
}

func (f *fakeSandboxGroupIndex) add(workspace string) string {
	g := store.SandboxGroup{ID: ids.New(ids.SandboxGroup), WorkspaceID: workspace}
	f.groups = append(f.groups, g)
	return g.ID
}

func (f *fakeSandboxGroupIndex) SandboxGroups(_ context.Context, workspaceID string) ([]store.SandboxGroup, error) {
	var out []store.SandboxGroup
	for _, g := range f.groups {
		if g.WorkspaceID == workspaceID {
			out = append(out, g)
		}
	}
	return out, nil
}

func (f *fakeSandboxGroupIndex) SetSandboxGroupEnvironment(_ context.Context, workspaceID, id, from, to string) (string, error) {
	if id == f.refuse {
		if f.refuseWith != nil {
			return "", f.refuseWith
		}
		return "", errors.New("store unavailable")
	}
	for i := range f.groups {
		if g := &f.groups[i]; g.ID == id && g.WorkspaceID == workspaceID {
			if g.EnvironmentID == from {
				g.EnvironmentID = to
			}
			return g.EnvironmentID, nil
		}
	}
	return "", fmt.Errorf("sandbox group: %w", store.ErrNotFound)
}

// in is where group id is: its environment's public id, or "" for none.
func (f *fakeSandboxGroupIndex) in(id string) string {
	for _, g := range f.groups {
		if g.ID == id && g.EnvironmentID != "" {
			return ids.EnvironmentPublicID(g.EnvironmentID)
		}
	}
	return ""
}

// sandboxGroupFixture is a workspace with two environments and the sandbox
// group index wired.
type sandboxGroupFixture struct {
	st                  *fakeStore
	svc                 *Service
	groups              *fakeSandboxGroupIndex
	staging, production string
}

func newSandboxGroupFixture(t *testing.T) sandboxGroupFixture {
	t.Helper()
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "stack"})
	svc := newService(st)
	groups := &fakeSandboxGroupIndex{}
	svc.SandboxGroups = groups
	staging, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	production, err := svc.Create(ctxAs("user-a"), "prj-1", "production")
	if err != nil {
		t.Fatal(err)
	}
	return sandboxGroupFixture{st: st, svc: svc, groups: groups, staging: staging.ID, production: production.ID}
}

// The clients' three calls: an add places a group in no environment, an add
// to another environment moves it there (the CLI "relies on the API to move
// the group out of any environment it was in"), and a removal leaves it in
// none. Removing a group that is not in the environment changes nothing and
// refuses nothing, as for every other kind; the environment's own view lists
// no groups, as Render's environment object does not.
func TestChangeResourcesPlacesMovesAndClearsASandboxGroup(t *testing.T) {
	f := newSandboxGroupFixture(t)
	ctx := ctxAs("user-a")
	g := f.groups.add("tea-a")
	other := f.groups.add("tea-a")

	view, err := f.svc.ChangeResources(ctx, f.staging, []string{g}, true)
	if err != nil || f.groups.in(g) != f.staging {
		t.Fatalf("add to staging = %v; group in %q, want %q", err, f.groups.in(g), f.staging)
	}
	if view.ID != f.staging || EnvironmentOccupied(view) {
		t.Fatalf("add answered %+v, want staging with no member listed", view)
	}
	if _, err := f.svc.ChangeResources(ctx, f.production, []string{g}, true); err != nil || f.groups.in(g) != f.production {
		t.Fatalf("add to production = %v; group in %q, want it moved to %q", err, f.groups.in(g), f.production)
	}
	// Adding it again changes nothing.
	if _, err := f.svc.ChangeResources(ctx, f.production, []string{g}, true); err != nil || f.groups.in(g) != f.production {
		t.Fatalf("second add = %v; group in %q", err, f.groups.in(g))
	}
	// A removal from an environment the group is not in is no change.
	if _, err := f.svc.ChangeResources(ctx, f.staging, []string{g}, false); err != nil || f.groups.in(g) != f.production {
		t.Fatalf("removal from staging = %v; group in %q, want it left in production", err, f.groups.in(g))
	}
	if _, err := f.svc.ChangeResources(ctx, f.production, []string{g}, false); err != nil || f.groups.in(g) != "" {
		t.Fatalf("removal from production = %v; group in %q, want none", err, f.groups.in(g))
	}
	if _, err := f.svc.ChangeResources(ctx, f.production, []string{g}, false); err != nil {
		t.Fatalf("removing a group in no environment = %v, want no change", err)
	}
	if f.groups.in(other) != "" {
		t.Fatalf("a group no request named moved to %q", f.groups.in(other))
	}
}

// One request moves groups out of different environments into a third, and
// each one's source is checked: all land, and none is left behind.
func TestChangeResourcesMovesSandboxGroupsFromSeveralEnvironments(t *testing.T) {
	f := newSandboxGroupFixture(t)
	ctx := ctxAs("user-a")
	third, err := f.svc.Create(ctx, "prj-1", "qa")
	if err != nil {
		t.Fatal(err)
	}
	a, b, loose := f.groups.add("tea-a"), f.groups.add("tea-a"), f.groups.add("tea-a")
	if _, err := f.svc.ChangeResources(ctx, f.staging, []string{a}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ChangeResources(ctx, f.production, []string{b}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.ChangeResources(ctx, third.ID, []string{a, b, loose}, true); err != nil {
		t.Fatal(err)
	}
	for _, g := range []string{a, b, loose} {
		if f.groups.in(g) != third.ID {
			t.Errorf("%s is in %q, want %s", g, f.groups.in(g), third.ID)
		}
	}
}

// An sbg- id that names no group of the environment's workspace answers 404
// "sandbox group not found", the CLI's own reading of it, on an add and on a
// removal, and identically for another workspace's group and for one that
// does not exist. It refuses the whole request before any member changes: a
// service named beside it is not added.
func TestChangeResourcesRefusesAnUnknownOrForeignSandboxGroupAsNotFound(t *testing.T) {
	f := newSandboxGroupFixture(t)
	ctx := ctxAs("user-a")
	foreign := f.groups.add("tea-b")
	unknown := ids.New(ids.SandboxGroup)
	web := ids.New(ids.Service)

	var first string
	for _, add := range []bool{true, false} {
		for name, id := range map[string]string{"another workspace's group": foreign, "an unknown group": unknown} {
			_, err := f.svc.ChangeResources(ctx, f.staging, []string{web, id}, add)
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != core.SandboxGroupNotFoundCode || !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("%s (add %v) = %v, want 404 %s", name, add, err, core.SandboxGroupNotFoundCode)
			}
			if first == "" {
				first = coded.Error()
			} else if coded.Error() != first {
				t.Fatalf("%s answered %q where another not-found answered %q", name, coded.Error(), first)
			}
		}
	}
	if got, _ := f.svc.Get(ctx, f.staging); len(got.ServiceIDs) != 0 {
		t.Fatalf("a refused request added services %v", got.ServiceIDs)
	}
	if f.groups.in(foreign) != "" {
		t.Fatalf("another workspace's group moved to %q", f.groups.in(foreign))
	}

	// A deployment that keeps no groups cannot move one.
	f.svc.SandboxGroups = nil
	if _, err := f.svc.ChangeResources(ctx, f.staging, []string{ids.New(ids.SandboxGroup)}, true); !errors.Is(err, ErrEnvironmentsUnavailable) {
		t.Fatalf("an sbg- id with no group store = %v, want unavailable", err)
	}
}

// A request that fails after its sandbox group moved returns the group to
// where it was: to the environment an add took it from, to none when it was
// in none, and back into the environment a removal took it out of. The group
// moves first, so the failure is a later kind's.
func TestChangeResourcesFailureReturnsASandboxGroupToWhereItWas(t *testing.T) {
	f := newSandboxGroupFixture(t)
	ctx := ctxAs("user-a")
	fromStaging, fromNone := f.groups.add("tea-a"), f.groups.add("tea-a")
	envGroup := ids.New(ids.EnvGroup)
	failing := &failingEnvGroupIndex{refuse: envGroup}
	failing.groups = []envgroups.EnvGroupView{{ID: envGroup, OwnerID: "tea-a"}}
	f.svc.EnvGroups = failing
	if _, err := f.svc.ChangeResources(ctx, f.staging, []string{fromStaging}, true); err != nil {
		t.Fatal(err)
	}

	if _, err := f.svc.ChangeResources(ctx, f.production, []string{fromStaging, fromNone, envGroup}, true); err == nil {
		t.Fatal("an add whose env group fails succeeded")
	}
	if f.groups.in(fromStaging) != f.staging || f.groups.in(fromNone) != "" {
		t.Fatalf("after the failed add: %s in %q (want staging), %s in %q (want none)",
			fromStaging, f.groups.in(fromStaging), fromNone, f.groups.in(fromNone))
	}

	failing.groups[0].EnvironmentID = ids.EnvironmentStorageID(f.staging)
	if _, err := f.svc.ChangeResources(ctx, f.staging, []string{fromStaging, envGroup}, false); err == nil {
		t.Fatal("a removal whose env group fails succeeded")
	}
	if f.groups.in(fromStaging) != f.staging {
		t.Fatalf("after the failed removal the group is in %q, want it back in staging", f.groups.in(fromStaging))
	}
}

// A group's move that cannot be returned is named in the partial-membership
// conflict, like any member's.
func TestChangeResourcesNamesASandboxGroupItCouldNotReturn(t *testing.T) {
	f := newSandboxGroupFixture(t)
	ctx := ctxAs("user-a")
	g := f.groups.add("tea-a")
	envGroup := ids.New(ids.EnvGroup)
	failing := &failingEnvGroupIndex{refuse: envGroup}
	failing.groups = []envgroups.EnvGroupView{{ID: envGroup, OwnerID: "tea-a"}}
	f.svc.EnvGroups = failing
	f.svc.SandboxGroups = &oneWayGroupIndex{f.groups}

	_, err := f.svc.ChangeResources(ctx, f.staging, []string{g, envGroup}, true)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "ENVIRONMENT_MEMBERSHIP_PARTIAL" {
		t.Fatalf("failed add with a failed return = %v, want the partial-membership conflict", err)
	}
	if changed, _ := coded.Params["changedIds"].([]string); !slices.Equal(changed, []string{g}) || coded.Params["failedId"] != envGroup {
		t.Fatalf("partial outcome = %v, want %s still changed and %s failed", coded.Params, g, envGroup)
	}
}

// oneWayGroupIndex places groups but cannot take one out of an environment.
type oneWayGroupIndex struct{ *fakeSandboxGroupIndex }

func (o *oneWayGroupIndex) SetSandboxGroupEnvironment(ctx context.Context, workspaceID, id, from, to string) (string, error) {
	if to == "" {
		return "", errors.New("store unavailable")
	}
	return o.fakeSandboxGroupIndex.SetSandboxGroupEnvironment(ctx, workspaceID, id, from, to)
}

// A group another request moved after this one listed it is not taken from
// where that request put it: the add is refused as a placement change.
func TestChangeResourcesRefusesASandboxGroupMovedMeanwhile(t *testing.T) {
	f := newSandboxGroupFixture(t)
	g := f.groups.add("tea-a")
	racing := &racingGroupIndex{fakeSandboxGroupIndex: f.groups, to: ids.EnvironmentStorageID(f.staging)}
	f.svc.SandboxGroups = racing

	_, err := f.svc.ChangeResources(ctxAs("user-a"), f.production, []string{g}, true)
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "RESOURCE_PLACEMENT_CHANGED" {
		t.Fatalf("add of a group moved meanwhile = %v, want RESOURCE_PLACEMENT_CHANGED", err)
	}
	if f.groups.in(g) != f.staging {
		t.Fatalf("the group is in %q, want it left where the other request put it (%s)", f.groups.in(g), f.staging)
	}
}

// racingGroupIndex moves every group to `to` just before the first move it
// is asked for, as a concurrent request would.
type racingGroupIndex struct {
	*fakeSandboxGroupIndex
	to    string
	raced bool
}

func (r *racingGroupIndex) SetSandboxGroupEnvironment(ctx context.Context, workspaceID, id, from, to string) (string, error) {
	if !r.raced {
		r.raced = true
		for i := range r.groups {
			r.groups[i].EnvironmentID = r.to
		}
	}
	return r.fakeSandboxGroupIndex.SetSandboxGroupEnvironment(ctx, workspaceID, id, from, to)
}

// w22/030: Render's server refuses deleting an environment, or a project, that
// contains the workspace's default sandbox group, with
// `default_sandbox_group_not_deletable`: its dashboard reads that errorCode from
// deleteEnvironment and deleteProject and says "This environment contains the
// default sandbox group. Make another group the default first." Every delete
// path refuses it before anything in it is deleted, after the refusals that
// come first (the last environment, REST's occupied environment). A group that
// is not the default refuses nothing.
func TestDeletingWhatHoldsTheDefaultSandboxGroupIsRefused(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	deleted := &recordingServiceDeleter{}
	svc.Services = deleted
	groups := &fakeSandboxGroupIndex{}
	svc.SandboxGroups = groups
	ctx := ctxAs("user-a")
	var envs []string
	for _, name := range []string{"staging", "production", "qa"} {
		e, err := svc.Create(ctx, "prj-1", name)
		if err != nil {
			t.Fatal(err)
		}
		envs = append(envs, e.ID)
	}
	staging, production, qa := envs[0], envs[1], envs[2]
	if _, err := svc.SetServices(ctx, staging, []string{"web"}); err != nil {
		t.Fatal(err)
	}
	// An older write placed the default group (adding it is refused since
	// round 14, w2/m1156), so it becomes the default after it is placed.
	def, other := groups.add("tea-a"), groups.add("tea-a")
	if _, err := svc.ChangeResources(ctx, staging, []string{def}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeResources(ctx, production, []string{other}, true); err != nil {
		t.Fatal(err)
	}
	groups.setDefault(def)

	refused := func(err error, kind, id string) {
		t.Helper()
		want := fmt.Sprintf("This %s contains the default sandbox group. Make another group the default first.", kind)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != core.DefaultSandboxGroupNotDeletableCode || !errors.Is(err, core.ErrConflict) ||
			coded.Error() != want || coded.Params["id"] != id {
			t.Fatalf("delete = %v, want 409 %s %q naming %s", err, core.DefaultSandboxGroupNotDeletableCode, want, id)
		}
	}
	refused(svc.Delete(ctx, staging), "environment", staging)
	if len(deleted.deleted) != 0 {
		t.Fatalf("the refused delete deleted services %v", deleted.deleted)
	}
	if got, err := svc.Get(ctx, staging); err != nil || !slices.Equal(got.ServiceIDs, []string{"web"}) || groups.in(def) != staging {
		t.Fatalf("after the refusal staging = %+v, %v and the group is in %q; want both unchanged", got, err, groups.in(def))
	}
	refused((&ProjectMemberClearer{Service: svc}).ClearMembersForProject(ctx, "prj-1"), "project", "prj-1")
	// REST's delete refuses an occupied environment (services or sandbox groups, w22/044).
	var coded *core.CodedError
	if err := svc.DeleteIfEmpty(ctx, staging); !errors.As(err, &coded) || coded.Code != codeEnvironmentNotEmpty {
		t.Fatalf("REST delete of an occupied environment = %v, want %s first", err, codeEnvironmentNotEmpty)
	}
	if _, err := svc.SetServices(ctx, staging, nil); err != nil {
		t.Fatal(err)
	}
	coded = nil
	if err := svc.DeleteIfEmpty(ctx, staging); !errors.As(err, &coded) || coded.Code != codeEnvironmentNotEmpty {
		t.Fatalf("REST delete of an environment holding only the default sandbox group = %v, want %s", err, codeEnvironmentNotEmpty)
	}
	// REST delete of an environment holding only a non-default sandbox group is also 409 ENVIRONMENT_NOT_EMPTY.
	coded = nil
	if err := svc.DeleteIfEmpty(ctx, production); !errors.As(err, &coded) || coded.Code != codeEnvironmentNotEmpty {
		t.Fatalf("REST delete of an environment holding only a non-default sandbox group = %v, want %s", err, codeEnvironmentNotEmpty)
	}

	// The store refuses it again under the environment's lock, for a group
	// made the default or moved in after the check: the same answer.
	svc.Store = defaultGroupArrivesStore{st}
	refused(svc.Delete(ctx, qa), "environment", qa)
	svc.Store = st

	// With another group the default, staging goes and production, which now
	// holds the default, is refused on cascading Delete and 409 occupied on REST;
	// a default in no environment refuses none.
	groups.setDefault(other)
	if err := svc.Delete(ctx, staging); err != nil {
		t.Fatalf("deleting an environment holding a group that is not the default = %v", err)
	}
	refused(svc.Delete(ctx, production), "environment", production)
	coded = nil
	if err := svc.DeleteIfEmpty(ctx, production); !errors.As(err, &coded) || coded.Code != codeEnvironmentNotEmpty {
		t.Fatalf("REST delete of production holding default group = %v, want %s", err, codeEnvironmentNotEmpty)
	}
	if _, err := svc.ChangeResources(ctx, production, []string{other}, false); err != nil {
		t.Fatal(err)
	}
	if err := svc.DeleteIfEmpty(ctx, production); err != nil {
		t.Fatalf("deleting production with the default in no environment = %v", err)
	}
}

type recordingSandboxGroupDeleter struct {
	groups     *fakeSandboxGroupIndex
	deleted    []string
	workspaces []string
	failID     string
	failErr    error
}

func (r *recordingSandboxGroupDeleter) DeleteGroup(ctx context.Context, id string) error {
	if id == r.failID {
		return r.failErr
	}
	if ws, ok := core.WorkspaceFrom(ctx); ok {
		r.workspaces = append(r.workspaces, ws)
	}
	r.deleted = append(r.deleted, id)
	if r.groups != nil {
		r.groups.groups = slices.DeleteFunc(r.groups.groups, func(g store.SandboxGroup) bool { return g.ID == id })
	}
	return nil
}

// w22/044: Render live-probed 2026-12-06 — REST DELETE /v1/environments/{id}
// returns 409 when only a non-default sandbox group is present (leaving the
// group untouched), while cascading environment and project deletes delete
// every non-default sandbox group in the target environment(s) via
// sandbox.Service.DeleteGroup before clearing memberships, still refusing any
// environment or project holding the workspace's default group before the first
// delete.
func TestDeletingEnvironmentOrProjectDeletesNonDefaultSandboxGroups(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "stack"})
	svc, _ := newServiceWithClient(st, sampleApp("web"))
	svcDel := &recordingServiceDeleter{}
	svc.Services = svcDel
	envGroups := &fakeEnvGroupIndex{}
	svc.EnvGroups = envGroups
	groups := &fakeSandboxGroupIndex{}
	svc.SandboxGroups = groups
	sbgDel := &recordingSandboxGroupDeleter{groups: groups}
	svc.SandboxGroupDeleter = sbgDel

	ctx := ctxAs("user-a")
	staging, err := svc.Create(ctx, "prj-1", "staging")
	if err != nil {
		t.Fatal(err)
	}
	production, err := svc.Create(ctx, "prj-1", "production")
	if err != nil {
		t.Fatal(err)
	}
	def := groups.add("tea-a")
	groups.setDefault(def)
	sbgStage := groups.add("tea-a")
	sbgProd := groups.add("tea-a")
	sbgLoose := groups.add("tea-a")
	if _, err := svc.ChangeResources(ctx, staging.ID, []string{sbgStage}, true); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ChangeResources(ctx, production.ID, []string{sbgProd}, true); err != nil {
		t.Fatal(err)
	}

	// 1. REST DeleteIfEmpty and ProjectMemberClearer.OccupiedEnvironment count
	//    non-default sandbox groups as occupied resources and delete nothing.
	var coded *core.CodedError
	if err := svc.DeleteIfEmpty(ctx, staging.ID); !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != codeEnvironmentNotEmpty {
		t.Fatalf("DeleteIfEmpty with non-default sandbox group = %v, want 409 %s", err, codeEnvironmentNotEmpty)
	}
	if len(sbgDel.deleted) != 0 || groups.in(sbgStage) != staging.ID {
		t.Fatalf("DeleteIfEmpty mutated sandbox group: deleted=%v in=%q", sbgDel.deleted, groups.in(sbgStage))
	}
	clearer := &ProjectMemberClearer{Service: svc}
	if occupied, err := clearer.OccupiedEnvironment(ctx, "prj-1"); err != nil || occupied != staging.ID {
		t.Fatalf("OccupiedEnvironment with only non-default sandbox groups = %q, %v; want the first occupied, %s", occupied, err, staging.ID)
	}

	// 2. If DeleteGroup fails, Delete leaves env groups, services, and the
	//    environment row intact so a retry finds them.
	if _, err := svc.SetServices(ctx, staging.ID, []string{"web"}); err != nil {
		t.Fatal(err)
	}
	envGroups.groups = append(envGroups.groups, envgroups.EnvGroupView{
		ID: "evg-1", OwnerID: "tea-a", EnvironmentID: ids.EnvironmentStorageID(staging.ID),
	})
	sbgDel.failID = sbgStage
	sbgDel.failErr = errors.New("sandbox delete failed")
	if err := svc.Delete(ctx, staging.ID); err == nil {
		t.Fatal("Delete succeeded despite sandbox group delete failure")
	}
	if len(svcDel.deleted) != 0 || envGroups.groups[0].EnvironmentID != ids.EnvironmentStorageID(staging.ID) {
		t.Fatalf("failed sandbox group delete mutated siblings: services=%v envGroup=%q", svcDel.deleted, envGroups.groups[0].EnvironmentID)
	}
	if _, err := st.GetEnvironment(ctx, ids.EnvironmentStorageID(staging.ID)); err != nil {
		t.Fatalf("failed sandbox group delete removed environment: %v", err)
	}

	// 3. A group concurrently made default maps to Render's environment refusal.
	sbgDel.failErr = core.NewConflictError(core.DefaultSandboxGroupNotDeletableCode, "default group", nil)
	err = svc.Delete(ctx, staging.ID)
	coded = nil
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != core.DefaultSandboxGroupNotDeletableCode ||
		coded.Error() != "This environment contains the default sandbox group. Make another group the default first." {
		t.Fatalf("concurrent default group refusal = %v, want environment default refusal", err)
	}
	sbgDel.failID, sbgDel.failErr = "", nil

	// 4. Cascading environment Delete deletes staging's non-default group with
	//    workspace scope and leaves production's and loose groups untouched.
	if err := svc.Delete(ctx, staging.ID); err != nil {
		t.Fatalf("Delete staging = %v", err)
	}
	if !slices.Equal(sbgDel.deleted, []string{sbgStage}) || !slices.Equal(sbgDel.workspaces, []string{"tea-a"}) {
		t.Fatalf("deleted=%v workspaces=%v, want [%s] [tea-a]", sbgDel.deleted, sbgDel.workspaces, sbgStage)
	}
	if groups.in(sbgProd) != production.ID || groups.in(sbgLoose) != "" || groups.in(def) != "" {
		t.Fatalf("other groups affected: prod=%q loose=%q def=%q", groups.in(sbgProd), groups.in(sbgLoose), groups.in(def))
	}

	// 5. Project cascade refuses if another environment holds the default group
	//    without deleting any non-default group first.
	qa, err := svc.Create(ctx, "prj-1", "qa")
	if err != nil {
		t.Fatal(err)
	}
	groups.place(def, ids.EnvironmentStorageID(qa.ID)) // an older placement: adding the default is refused now
	sbgDel.deleted = nil
	err = clearer.ClearMembersAndDeleteSandboxGroupsForProject(ctx, "prj-1")
	coded = nil
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != core.DefaultSandboxGroupNotDeletableCode {
		t.Fatalf("project cascade with default group = %v, want 409 %s", err, core.DefaultSandboxGroupNotDeletableCode)
	}
	if len(sbgDel.deleted) != 0 || groups.in(sbgProd) != production.ID {
		t.Fatalf("refused project cascade deleted non-default group: deleted=%v", sbgDel.deleted)
	}

	// 6. Once the default group leaves the project, project cascade deletes
	//    every non-default sandbox group across its environments.
	if _, err := svc.ChangeResources(ctx, qa.ID, []string{def}, false); err != nil {
		t.Fatal(err)
	}
	listed, err := clearer.ProjectSandboxGroups(ctx, "prj-1")
	if err != nil || !slices.Equal(listed, []string{sbgProd}) {
		t.Fatalf("ProjectSandboxGroups = %v, %v; want [%s], nil", listed, err, sbgProd)
	}
	if err := clearer.ClearMembersAndDeleteSandboxGroupsForProject(ctx, "prj-1"); err != nil {
		t.Fatalf("ClearMembersAndDeleteSandboxGroupsForProject = %v", err)
	}
	if !slices.Equal(sbgDel.deleted, []string{sbgProd}) {
		t.Fatalf("project cascade deleted = %v, want [%s]", sbgDel.deleted, sbgProd)
	}
	if occupied, err := clearer.OccupiedEnvironment(ctx, "prj-1"); err != nil || occupied != "" {
		t.Fatalf("OccupiedEnvironment after deleting groups = %q, %v; want none", occupied, err)
	}
}

// A group made the default after the membership write read the groups is
// refused by the store, under the row lock its set-default takes too
// (store.ErrDefaultSandboxGroupInEnvironment): the answer is the same 409 in
// Render's words, and the group stays out of the environment (w6/299).
func TestADefaultSandboxGroupRacingIntoAnEnvironmentIsRefused(t *testing.T) {
	f := newSandboxGroupFixture(t)
	raced := f.groups.add("tea-a")
	f.groups.refuse, f.groups.refuseWith = raced, store.ErrDefaultSandboxGroupInEnvironment

	_, err := f.svc.ChangeResources(ctxAs("user-a"), f.staging, []string{raced}, true)
	var coded *core.CodedError
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != core.DefaultSandboxGroupNotAllowedInEnvironmentCode ||
		coded.Error() != "The resources include the workspace's default sandbox group, which can't be in an environment. Set another group as the default first." {
		t.Fatalf("adding a group the store finds is the default = %v, want 409 %s", err, core.DefaultSandboxGroupNotAllowedInEnvironmentCode)
	}
	if f.groups.in(raced) != "" {
		t.Fatalf("the refused add placed the group in %q", f.groups.in(raced))
	}
}

// place puts group id in environment storage id env without the membership
// write's checks, as a placement made before round 14 (w2/m1156) stands.
func (f *fakeSandboxGroupIndex) place(id, env string) {
	for i := range f.groups {
		if f.groups[i].ID == id {
			f.groups[i].EnvironmentID = env
		}
	}
}

// setDefault makes id the workspace's one default group.
func (f *fakeSandboxGroupIndex) setDefault(id string) {
	for i := range f.groups {
		f.groups[i].IsDefault = f.groups[i].ID == id
	}
}

// defaultGroupArrivesStore refuses every environment delete as the PG store
// does when the default sandbox group is in the environment by then.
type defaultGroupArrivesStore struct{ *fakeStore }

func (defaultGroupArrivesStore) DeleteEnvironment(context.Context, string) error {
	return store.ErrContainsDefaultSandboxGroup
}

// Adding the workspace's default sandbox group to an environment is refused
// 409 default_sandbox_group_not_allowed_in_environment before any member
// changes, a non-default group still moves, and the refusal ends once another
// group is the default (round 14, w2/m1156).
func TestAddingTheDefaultSandboxGroupToAnEnvironmentIsRefused(t *testing.T) {
	f := newSandboxGroupFixture(t)
	ctx := ctxAs("user-a")
	def, other := f.groups.add("tea-a"), f.groups.add("tea-a")
	f.groups.setDefault(def)

	var coded *core.CodedError
	_, err := f.svc.ChangeResources(ctx, f.staging, []string{other, def}, true)
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != core.DefaultSandboxGroupNotAllowedInEnvironmentCode {
		t.Fatalf("adding the default group = %v, want 409 %s", err, core.DefaultSandboxGroupNotAllowedInEnvironmentCode)
	}
	if f.groups.in(other) != "" || f.groups.in(def) != "" {
		t.Fatalf("a refused request moved a group: other=%q default=%q", f.groups.in(other), f.groups.in(def))
	}
	if _, err := f.svc.ChangeResources(ctx, f.staging, []string{other}, true); err != nil || f.groups.in(other) != f.staging {
		t.Fatalf("adding a non-default group = %v, in %q, want it in %s", err, f.groups.in(other), f.staging)
	}
	// Removing is never refused, and a group that stopped being the default
	// may join.
	f.groups.setDefault(other)
	if _, err := f.svc.ChangeResources(ctx, f.production, []string{def}, true); err != nil || f.groups.in(def) != f.production {
		t.Fatalf("adding a group that is no longer the default = %v, in %q", err, f.groups.in(def))
	}
	if _, err := f.svc.ChangeResources(ctx, f.staging, []string{other}, false); err != nil || f.groups.in(other) != "" {
		t.Fatalf("removing the default group = %v, in %q", err, f.groups.in(other))
	}
}
