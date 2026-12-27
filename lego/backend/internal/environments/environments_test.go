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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// fakeStore is an in-memory EnvironmentStore, mirroring the Postgres error
// taxonomy (store.ErrNotFound) so mapStoreErr is exercised too. Also holds
// projects (a minimal stand-in for the sibling projects feature's rows) since
// EnvironmentStore borrows GetProject from it.
type fakeStore struct {
	mu     sync.Mutex
	projs  map[string]store.Project
	envs   map[string]store.Environment
	assign map[string]map[string]bool // environmentID -> serviceName -> true
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		projs:  map[string]store.Project{},
		envs:   map[string]store.Environment{},
		assign: map[string]map[string]bool{},
	}
}

func (f *fakeStore) addProject(p store.Project) { f.projs[p.ID] = p }

// addSibling gives the project another environment, so a test may delete the
// one it made: a project's only environment cannot be deleted (w1/181).
func (f *fakeStore) addSibling(projectID string) {
	if _, err := f.CreateEnvironment(context.Background(), projectID, f.projs[projectID].TenantID, "sibling"); err != nil {
		panic(err)
	}
}

func (f *fakeStore) GetProject(_ context.Context, id string) (store.Project, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.projs[id]
	if !ok {
		return store.Project{}, fmt.Errorf("project: %w", store.ErrNotFound)
	}
	return p, nil
}

func (f *fakeStore) CreateEnvironment(_ context.Context, projectID, tenantID, name string) (store.Environment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, e := range f.envs {
		if e.ProjectID == projectID && e.Name == name {
			return store.Environment{}, fmt.Errorf("environment: %w", store.ErrConflict)
		}
	}
	e := store.Environment{ID: id.EnvironmentStorageID(id.New(id.Environment)), ProjectID: projectID, TenantID: tenantID, Name: name, ProtectedStatus: ProtectedStatusUnprotected, IPAllowList: core.DefaultEnvironmentAllowList()}
	f.envs[e.ID] = e
	return e, nil
}

func (f *fakeStore) GetEnvironment(_ context.Context, environmentID string) (store.Environment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.envs[id.EnvironmentStorageID(environmentID)]
	if !ok {
		return store.Environment{}, fmt.Errorf("environment: %w", store.ErrNotFound)
	}
	return e, nil
}

func (f *fakeStore) ListEnvironments(_ context.Context, projectID string) ([]store.Environment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Environment
	for _, e := range f.envs {
		if e.ProjectID == projectID {
			out = append(out, e)
		}
	}
	slices.SortFunc(out, byCreation)
	return out, nil
}

// byCreation is PGStore's environment order, created_at then id: two
// environments a test creates in one clock tick otherwise come back in map
// order.
func byCreation(a, b store.Environment) int {
	return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
}

func (f *fakeStore) ListWorkspaceEnvironments(_ context.Context, tenantID string) ([]store.Environment, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Environment
	for _, e := range f.envs {
		if e.TenantID == tenantID {
			out = append(out, e)
		}
	}
	// Creation order, like PGStore and ListEnvironments above: a page walks
	// the list's own order since #463, so map order would make it random.
	slices.SortFunc(out, byCreation)
	return out, nil
}

func (f *fakeStore) RenameEnvironment(_ context.Context, id, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.envs[id]
	if !ok {
		return fmt.Errorf("environment: %w", store.ErrNotFound)
	}
	for otherID, other := range f.envs {
		if otherID != id && other.ProjectID == e.ProjectID && other.Name == name {
			// The real store's UNIQUE(project_id, name) on UPDATE (w4/155).
			return fmt.Errorf("environment: %w", store.ErrConflict)
		}
	}
	e.Name = name
	f.envs[id] = e
	return nil
}

func (f *fakeStore) DeleteEnvironment(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.envs[id]; !ok {
		return fmt.Errorf("environment: %w", store.ErrNotFound)
	}
	delete(f.envs, id)
	delete(f.assign, id)
	return nil
}

func (f *fakeStore) SetEnvironmentServices(_ context.Context, environmentID, projectID, _ string, serviceNames []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.setServicesLocked(environmentID, projectID, serviceNames, exit)
}

// ChangeEnvironmentServices applies the delta to the membership as it stands
// under the lock, as the PG store's row locks do.
func (f *fakeStore) ChangeEnvironmentServices(_ context.Context, environmentID, projectID, _ string, serviceIDs []string, add bool, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var next []string
	for n := range f.assign[environmentID] {
		if add || !slices.Contains(serviceIDs, n) {
			next = append(next, n)
		}
	}
	if add {
		next = append(next, serviceIDs...)
	}
	return f.setServicesLocked(environmentID, projectID, next, exit)
}

// ReturnEnvironmentServices moves the named services still in
// fromEnvironmentID ("" for none) to toEnvironmentID ("" for none), as the PG
// store does. The fake keeps no project, so toProjectID is only reported.
func (f *fakeStore) ReturnEnvironmentServices(_ context.Context, fromEnvironmentID, toEnvironmentID, toProjectID, _ string, serviceIDs []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	orNil := func(v string) *string {
		if v == "" {
			return nil
		}
		return &v
	}
	var changes []core.ServicePlacementChange
	for _, sid := range serviceIDs {
		if f.environmentOfLocked(sid) == fromEnvironmentID {
			changes = append(changes, core.ServicePlacementChange{ServiceID: sid, ServiceName: sid, ServiceMove: core.ServiceMove{
				EnvironmentFrom: orNil(fromEnvironmentID), EnvironmentTo: orNil(toEnvironmentID), ProjectTo: orNil(toProjectID),
			}})
		}
	}
	if exit != nil {
		if err := exit(core.LeftEnvironments(changes)...); err != nil {
			return nil, err
		}
	}
	for _, mv := range changes {
		delete(f.assign[fromEnvironmentID], mv.ServiceID)
		if toEnvironmentID == "" {
			continue
		}
		if f.assign[toEnvironmentID] == nil {
			f.assign[toEnvironmentID] = map[string]bool{}
		}
		f.assign[toEnvironmentID][mv.ServiceID] = true
	}
	return changes, nil
}

// environmentOfLocked is the environment sid is in ("" for none).
func (f *fakeStore) environmentOfLocked(sid string) string {
	for environmentID, members := range f.assign {
		if members[sid] {
			return environmentID
		}
	}
	return ""
}

func (f *fakeStore) setServicesLocked(environmentID, projectID string, serviceNames []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	m := map[string]bool{}
	var changes []core.ServicePlacementChange
	var pulled []string // environments incoming services leave
	for _, n := range serviceNames {
		m[n] = true
		if !f.assign[environmentID][n] {
			mv := core.ServiceMove{ProjectTo: &projectID, EnvironmentTo: &environmentID}
			for from, members := range f.assign {
				if from != environmentID && members[n] {
					mv.EnvironmentFrom = &from
					pulled = append(pulled, from)
				}
			}
			changes = append(changes, core.ServicePlacementChange{ServiceID: n, ServiceName: n, ServiceMove: mv})
		}
	}
	for n := range f.assign[environmentID] {
		if !m[n] {
			changes = append(changes, core.ServicePlacementChange{
				ServiceID:   n,
				ServiceName: n,
				ServiceMove: core.ServiceMove{ProjectFrom: &projectID, EnvironmentFrom: &environmentID},
			})
		}
	}
	// Like the PG store: the guard sees the diff before anything commits.
	if exit != nil {
		if err := exit(core.LeftEnvironments(changes)...); err != nil {
			return nil, err
		}
	}
	for _, from := range pulled {
		for n := range m {
			delete(f.assign[from], n)
		}
	}
	f.assign[environmentID] = m
	return changes, nil
}

func (f *fakeStore) ListEnvironmentServices(_ context.Context, environmentID, _ string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for name := range f.assign[environmentID] {
		out = append(out, name)
	}
	return out, nil
}

func (f *fakeStore) ServiceEnvironments(_ context.Context, serviceIDs []string) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]string{}
	for _, id := range serviceIDs {
		out[id] = ""
		for environmentID, services := range f.assign {
			if services[id] {
				out[id] = environmentID
			}
		}
	}
	return out, nil
}

func (f *fakeStore) ListWorkspaceEnvironmentServices(_ context.Context, tenantID string) (map[string][]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string][]string{}
	for environmentID, services := range f.assign {
		e, ok := f.envs[environmentID]
		if !ok || e.TenantID != tenantID {
			continue
		}
		for serviceID := range services {
			out[environmentID] = append(out[environmentID], serviceID)
		}
	}
	return out, nil
}

func (f *fakeStore) SetEnvironmentACL(_ context.Context, id, protectedStatus string, networkIsolationEnabled bool, ipAllowList []core.IPAllowListEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	e, ok := f.envs[id]
	if !ok {
		return fmt.Errorf("environment: %w", store.ErrNotFound)
	}
	e.ProtectedStatus, e.NetworkIsolationEnabled, e.IPAllowList = protectedStatus, networkIsolationEnabled, ipAllowList
	f.envs[id] = e
	return nil
}

func (f *fakeStore) UpdateEnvironmentACL(_ context.Context, id string, patch store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	before, ok := f.envs[id]
	if !ok {
		return store.Environment{}, store.Environment{}, fmt.Errorf("environment: %w", store.ErrNotFound)
	}
	if patch.IfOpen && before.ACLBearing() {
		return store.Environment{}, store.Environment{}, store.ErrEnvironmentRestricted
	}
	after = patch.Apply(before)
	f.envs[id] = after
	return before, after, nil
}

func (f *fakeStore) WithEnvironmentLock(ctx context.Context, _ string, fn func(context.Context) error) error {
	return fn(ctx)
}

// allowChecker allows every authz check — exercises the store/view logic
// rather than OpenFGA.
type allowChecker struct{}

func (allowChecker) Check(context.Context, string, string, string) (bool, error) { return true, nil }

// fakeDenyChecker denies every authz check.
type fakeDenyChecker struct{}

func (fakeDenyChecker) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// denyObjectChecker permits the caller-workspace preflight but denies access
// to one resource-owning workspace. That distinction is what lets the tests
// below pin 403-before-404 for an existing cross-tenant id.
type denyObjectChecker string

func (d denyObjectChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	return object != string(d), nil
}

func newService(st EnvironmentStore) *Service {
	return &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}
}

// txEnvironmentStore adds the transactional grouping runner to the plain fake
// — the capability the direct-create quota keys on (the production
// *store.PGStore has it structurally).
type txEnvironmentStore struct{ *fakeStore }

func (t txEnvironmentStore) RunGroupingTx(ctx context.Context, fn func(store.GroupingStore) error) error {
	return fn(fakeEnvironmentGroupings{t.fakeStore})
}

// fakeEnvironmentGroupings adapts the fake to the tx-scoped GroupingStore the
// quota path reads; only the environment half is real, the project half inert.
type fakeEnvironmentGroupings struct{ f *fakeStore }

func (fakeEnvironmentGroupings) ListProjects(context.Context, string) ([]store.Project, error) {
	return nil, nil
}
func (fakeEnvironmentGroupings) CreateProject(context.Context, string, string) (store.Project, error) {
	return store.Project{}, nil
}
func (g fakeEnvironmentGroupings) ListEnvironments(ctx context.Context, projectID string) ([]store.Environment, error) {
	return g.f.ListEnvironments(ctx, projectID)
}
func (g fakeEnvironmentGroupings) CreateEnvironment(ctx context.Context, projectID, tenantID, name string) (store.Environment, error) {
	return g.f.CreateEnvironment(ctx, projectID, tenantID, name)
}
func (fakeEnvironmentGroupings) SetEnvironmentACL(context.Context, string, string, bool, []core.IPAllowListEntry) error {
	return nil
}

func (fakeEnvironmentGroupings) UpdateEnvironmentACL(context.Context, string, store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	return store.Environment{}, store.Environment{}, nil
}
func (fakeEnvironmentGroupings) WorkspacePlan(context.Context, string) (string, error) {
	return "", nil
}
func (g fakeEnvironmentGroupings) CountWorkspaceGroupings(_ context.Context, tenantID string) (int, int, error) {
	g.f.mu.Lock()
	defer g.f.mu.Unlock()
	envs := 0
	for _, e := range g.f.envs {
		if e.TenantID == tenantID {
			envs++
		}
	}
	return 0, envs, nil
}

// TestCreateEnvironmentEnforcesGroupingQuota pins codex-security round 12,
// finding 5: the direct environment create shares the Blueprint grouping quota
// — counted against the PROJECT'S OWN workspace — refusing over-cap with the
// coded BLUEPRINT_GROUPING_LIMIT error; 0 disables the bound.
func TestCreateEnvironmentEnforcesGroupingQuota(t *testing.T) {
	st := &txEnvironmentStore{newFakeStore()}
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	if _, err := st.CreateEnvironment(context.Background(), "prj-1", "tea-a", "production"); err != nil {
		t.Fatal(err)
	}
	svc := newService(st)
	svc.MaxGroupings = 1
	ctx := ctxAs("user-a")

	_, err := svc.Create(ctx, "prj-1", "staging")
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_GROUPING_LIMIT" {
		t.Fatalf("over-quota create = %v, want BLUEPRINT_GROUPING_LIMIT", err)
	}
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("quota refusal must be conflict-class, got %v", err)
	}

	svc.MaxGroupings = 0
	if _, err := svc.Create(ctx, "prj-1", "staging"); err != nil {
		t.Fatalf("uncapped create: %v", err)
	}
}

// ctxAs attaches a caller identity — every Authorize/AuthorizeOn call
// requires one in context regardless of what the checker would answer.
func ctxAs(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

func TestCreateEnvironment_NestedUnderProject(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc := newService(st)

	e, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	if e.ProjectID != "prj-1" || e.Name != "staging" || e.OwnerID != "tea-a" {
		t.Fatalf("unexpected view: %+v", e)
	}
	if len(e.ServiceIDs) != 0 {
		t.Fatalf("new environment should have no services, got %+v", e.ServiceIDs)
	}
}

func TestCreateEnvironment_UnknownProjectIsNotFound(t *testing.T) {
	svc := newService(newFakeStore())
	if _, err := svc.Create(ctxAs("user-a"), "prj-missing", "staging"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("want ErrNotFound for an unknown project, got %v", err)
	}
}

func TestCreateEnvironment_DuplicateNameConflict(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc := newService(st)
	if _, err := svc.Create(ctxAs("user-a"), "prj-1", "staging"); err != nil {
		t.Fatalf("first create: %v", err)
	}
	_, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("want ErrConflict on name collision, got %v", err)
	}
	// w6/m49: a stable code and the attempted name, not just "environment:
	// already exists" — a dashboard hook can detect it without matching
	// backend copy, and the message is actually useful.
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "CONFLICT" {
		t.Fatalf("name collision: got %v, want *core.CodedError{Code: CONFLICT}", err)
	}
	if !strings.Contains(err.Error(), `"staging"`) {
		t.Errorf("message = %q, want it to name the attempted name", err.Error())
	}
}

func TestCreateResolverPinsUnknownForeignAndPolicy(t *testing.T) {
	st := newFakeStore()
	st.envs["env-staging"] = store.Environment{
		ID:                      "env-staging",
		ProjectID:               "prj-platform",
		TenantID:                "tea-a",
		NetworkIsolationEnabled: true,
		IPAllowList:             []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}},
	}
	resolver := NewCreateResolver(&Service{Store: st})

	assignment, err := resolver.ResolveForCreate(context.Background(), "env-staging", "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if assignment.ID != "env-staging" || assignment.ProjectID != "prj-platform" || !assignment.NetworkIsolationEnabled || len(assignment.IPAllowList) != 1 {
		t.Fatalf("assignment = %+v", assignment)
	}
	missingErr := func() error {
		_, err := resolver.ResolveForCreate(context.Background(), "missing", "tea-a")
		return err
	}()
	if !errors.Is(missingErr, core.ErrNotFound) {
		t.Fatalf("unknown error = %v, want ErrNotFound", missingErr)
	}
	foreignErr := func() error {
		_, err := resolver.ResolveForCreate(context.Background(), "env-staging", "tea-b")
		return err
	}()
	if !errors.Is(foreignErr, core.ErrNotFound) || foreignErr.Error() != missingErr.Error() {
		t.Fatalf("foreign error = %v, want indistinguishable ErrNotFound (%v)", foreignErr, missingErr)
	}
}

func TestListEnvironments_ScopedToProject(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addProject(store.Project{ID: "prj-2", TenantID: "tea-a", Name: "data-stack"})
	svc := newService(st)
	svc.Create(ctxAs("user-a"), "prj-1", "staging")
	svc.Create(ctxAs("user-a"), "prj-1", "production")
	svc.Create(ctxAs("user-a"), "prj-2", "staging")

	list, err := svc.List(ctxAs("user-a"), "prj-1")
	if err != nil || len(list) != 2 {
		t.Fatalf("List(prj-1) = %+v (err %v), want 2", list, err)
	}
}

// A project with no environment lists as empty without scanning the
// workspace's groups: the CLI lists every project's environments, and each
// scan cost the bex workspace 14 s (w8/m113). A project with environments
// still gets their group membership.
func TestListEnvironments_EmptyProjectSkipsMemberScans(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-empty", TenantID: "tea-a", Name: "empty"})
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	groups := &countingEnvGroupIndex{}
	svc := newService(st)
	svc.EnvGroups = groups
	svc.Create(ctxAs("user-a"), "prj-1", "staging")
	groups.lists = 0

	list, err := svc.List(ctxAs("user-a"), "prj-empty")
	if err != nil || list == nil || len(list) != 0 || groups.lists != 0 {
		t.Fatalf("List(empty) = %#v (err %v) after %d group scans, want an empty list and none", list, err, groups.lists)
	}
	if list, err := svc.List(ctxAs("user-a"), "prj-1"); err != nil || len(list) != 1 || groups.lists != 1 {
		t.Fatalf("List(prj-1) = %+v (err %v) after %d group scans, want one environment and one scan", list, err, groups.lists)
	}
}

func TestListWorkspaceEnvironments_BatchesAcrossProjectsAndScopesOwner(t *testing.T) {
	st := newFakeStore()
	st.envs["env-web"] = store.Environment{ID: "env-web", ProjectID: "prj-web", TenantID: "tea-a", Name: "web"}
	st.envs["env-data"] = store.Environment{ID: "env-data", ProjectID: "prj-data", TenantID: "tea-a", Name: "data"}
	st.envs["env-foreign"] = store.Environment{ID: "env-foreign", ProjectID: "prj-foreign", TenantID: "tea-b", Name: "foreign"}
	st.assign["env-web"] = map[string]bool{"srv-web": true}
	st.assign["env-data"] = map[string]bool{"srv-data": true}
	st.assign["env-foreign"] = map[string]bool{"srv-foreign": true}

	list, err := newService(st).ListWorkspace(ctxAs("user-a"), "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 2 {
		t.Fatalf("ListWorkspace(tea-a) = %+v, want 2", list)
	}
	got := map[string][]string{}
	for _, e := range list {
		got[e.ID] = e.ServiceIDs
	}
	if len(got["env-web"]) != 1 || got["env-web"][0] != "srv-web" ||
		len(got["env-data"]) != 1 || got["env-data"][0] != "srv-data" {
		t.Fatalf("workspace service index = %+v", got)
	}
	if _, ok := got["env-foreign"]; ok {
		t.Fatalf("foreign workspace environment leaked: %+v", got)
	}
}

func TestRenameEnvironment(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc := newService(st)
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	renamed, err := svc.Rename(ctxAs("user-a"), e.ID, "staging-v2")
	if err != nil || renamed.Name != "staging-v2" {
		t.Fatalf("Rename: %+v, %v", renamed, err)
	}
}

// w4/155: both rename paths (Rename, and Update's name half behind REST PATCH
// and MCP update_environment) answer a taken name like a create does.
func TestRenameOntoATakenEnvironmentNameIsANamedConflict(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc := newService(st)
	ctx := ctxAs("user-a")
	if _, err := svc.Create(ctx, "prj-1", "qa-dev"); err != nil {
		t.Fatal(err)
	}
	staging, _ := svc.Create(ctx, "prj-1", "qa-staging")

	want := `an environment named "qa-dev" already exists in this project`
	_, renameErr := svc.Rename(ctx, staging.ID, "qa-dev")
	name := "qa-dev"
	_, updateErr := svc.Update(ctx, staging.ID, EnvironmentPatch{Name: &name})
	for verb, err := range map[string]error{"Rename": renameErr, "Update": updateErr} {
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != "CONFLICT" || err.Error() != want {
			t.Errorf("%s onto a taken name: got %v, want CONFLICT %q", verb, err, want)
		}
	}
	if _, err := svc.Rename(ctx, staging.ID, "qa-staging"); err != nil {
		t.Fatalf("renaming to its own name must not self-conflict: %v", err)
	}
}

func TestDeleteEnvironment_NotFoundAfterDelete(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.addSibling("prj-1")
	svc := newService(st)
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err := svc.Delete(ctxAs("user-a"), e.ID); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if _, err := svc.Get(ctxAs("user-a"), e.ID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("want ErrNotFound after delete, got %v", err)
	}
}

func TestGetCrossTenantIsForbiddenNotNotFound(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-other", TenantID: "tea-other", Name: "other"})
	st.envs["env-other"] = store.Environment{
		ID:        "env-other",
		ProjectID: "prj-other",
		TenantID:  "tea-other",
		Name:      "production",
	}
	svc := &Service{
		Base:  &core.Base{Authz: denyObjectChecker(core.WorkspaceObject("tea-other"))},
		Store: st,
	}

	_, err := svc.Get(ctxAs("user-a"), "env-other")
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("cross-tenant Get: got %v, want ErrForbidden", err)
	}
	if errors.Is(err, core.ErrNotFound) {
		t.Fatalf("cross-tenant Get leaked nonexistence semantics: %v", err)
	}
}

func TestGetNonexistentIsNotFound(t *testing.T) {
	svc := newService(newFakeStore())
	_, err := svc.Get(ctxAs("user-a"), "env-missing")
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("nonexistent Get: got %v, want ErrNotFound", err)
	}
}

func TestSetServices_ReplacesFullList(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc := newService(st)
	e, _ := svc.Create(ctxAs("user-a"), "prj-1", "staging")

	got, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"alpha", "beta"})
	if err != nil {
		t.Fatalf("SetServices: %v", err)
	}
	if len(got.ServiceIDs) != 2 {
		t.Fatalf("ServiceIDs = %+v, want 2", got.ServiceIDs)
	}

	got, err = svc.SetServices(ctxAs("user-a"), e.ID, []string{"gamma"})
	if err != nil {
		t.Fatalf("SetServices (replace): %v", err)
	}
	if len(got.ServiceIDs) != 1 || got.ServiceIDs[0] != "gamma" {
		t.Fatalf("ServiceIDs after replace = %+v, want [gamma]", got.ServiceIDs)
	}
}

func TestVerbsDenyWhenUnauthorized(t *testing.T) {
	svc := &Service{Base: &core.Base{Authz: fakeDenyChecker{}}, Store: newFakeStore()}
	if _, err := svc.List(ctxAs("user-a"), "prj-1"); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("List: want ErrForbidden, got %v", err)
	}
	if _, err := svc.Create(ctxAs("user-a"), "prj-1", "x"); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("Create: want ErrForbidden, got %v", err)
	}
	if err := svc.Delete(ctxAs("user-a"), "env-1"); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("Delete: want ErrForbidden, got %v", err)
	}
}

// TestREST_StoreUnavailableIs503 proves ErrEnvironmentsUnavailable — a
// package-local sentinel core.WriteErr cannot name, since core is a leaf —
// surfaces as 503 rather than the silent 500 fallthrough. It used to need
// rest.go's own writeErr wrapper; the sentinel now carries core's
// ErrUnavailable marker instead, so core.WriteErr maps it directly.
func TestREST_StoreUnavailableIs503(t *testing.T) {
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}} // Store nil
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/v1/environments?projectId=prj-1", nil)
	mux.ServeHTTP(rec, req.WithContext(ctxAs("user-a")))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET /v1/environments with no store: got %d, want 503 (body: %s)", rec.Code, rec.Body.String())
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode REST body: %v", err)
	}
	if body["id"] != "unavailable" || body["message"] != ErrEnvironmentsUnavailable.Error() {
		t.Fatalf("REST body = %#v, want Render unavailable envelope", body)
	}
}

func TestREST_ListUsesRenderCursorEnvelope(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc := newService(st)
	created, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
	if err != nil {
		t.Fatalf("Create: %v", err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/environments?projectId=prj-1", nil)
	mux.ServeHTTP(rec, req.WithContext(ctxAs("user-a")))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (body: %s)", rec.Code, rec.Body.String())
	}
	var body []struct {
		Cursor      string         `json:"cursor"`
		Environment map[string]any `json:"environment"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode: %v (body: %s)", err, rec.Body.String())
	}
	if len(body) != 1 || body[0].Cursor != created.ID {
		t.Fatalf("list envelope = %#v, want one item cursor %q", body, created.ID)
	}
	got := body[0].Environment
	if got["id"] != created.ID || got["projectId"] != "prj-1" || got["name"] != "staging" {
		t.Fatalf("environment = %#v, want populated Render fields", got)
	}
	if _, ok := got["databasesIds"]; !ok {
		t.Fatalf("environment = %#v, missing Render databasesIds alias", got)
	}
	if _, ok := got["redisIds"]; !ok {
		t.Fatalf("environment = %#v, missing Render redisIds alias", got)
	}
}

func TestVerbs_StoreUnavailable(t *testing.T) {
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}}
	if _, err := svc.List(ctxAs("user-a"), "prj-1"); !errors.Is(err, ErrEnvironmentsUnavailable) {
		t.Errorf("List: want ErrEnvironmentsUnavailable, got %v", err)
	}
	if _, err := svc.Create(ctxAs("user-a"), "prj-1", "x"); !errors.Is(err, ErrEnvironmentsUnavailable) {
		t.Errorf("Create: want ErrEnvironmentsUnavailable, got %v", err)
	}
}
