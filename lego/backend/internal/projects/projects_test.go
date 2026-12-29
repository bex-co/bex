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

package projects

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
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type fakeProjectStore struct {
	projects map[string]store.Project
	services map[string][]string
	// envAttached simulates apps.environment_id IS NOT NULL for a service name
	// — w4/m32's SetProjectServices tests use withEnv to seed it, then assert
	// the departure return value/clearing behavior against it.
	envAttached map[string]bool
	// inEnvironmentOf is the project whose environment a service not yet in
	// that project is in: the one place SetProjectServices may take it from
	// (w1/m764). See inEnvironment.
	inEnvironmentOf map[string]string
	// serviceReads counts ListServicesForProjects calls (w5/155).
	serviceReads int
}

// environmentStore is a fakeProjectStore that also lists its projects'
// environments, which the datastore membership refusal reads (w1/m764).
type environmentStore struct {
	*fakeProjectStore
	environments []store.Environment
}

func withEnvironments(f *fakeProjectStore, environments ...store.Environment) *environmentStore {
	return &environmentStore{fakeProjectStore: f, environments: environments}
}

func (f *environmentStore) ListEnvironmentsForProjects(_ context.Context, projectIDs []string) ([]store.Environment, error) {
	var out []store.Environment
	for _, e := range f.environments {
		if slices.Contains(projectIDs, e.ProjectID) {
			out = append(out, e)
		}
	}
	return out, nil
}

// inEnvironment places names in one of projectID's environments, so its
// membership write may name them (w1/m764).
func (f *fakeProjectStore) inEnvironment(projectID string, names ...string) *fakeProjectStore {
	if f.inEnvironmentOf == nil {
		f.inEnvironmentOf = map[string]string{}
	}
	for _, n := range names {
		f.inEnvironmentOf[n] = projectID
	}
	return f
}

func newFakeProjectStore(projects ...store.Project) *fakeProjectStore {
	f := &fakeProjectStore{projects: map[string]store.Project{}, services: map[string][]string{}, envAttached: map[string]bool{}}
	for _, p := range projects {
		f.projects[p.ID] = p
	}
	return f
}

// withEnv marks names as carrying a (simulated) non-null environment_id —
// see envAttached.
func (f *fakeProjectStore) withEnv(names ...string) *fakeProjectStore {
	for _, n := range names {
		f.envAttached[n] = true
	}
	return f
}

func (f *fakeProjectStore) CreateProject(_ context.Context, tenantID, name string) (store.Project, error) {
	for _, existing := range f.projects {
		if existing.TenantID == tenantID && existing.Name == name {
			// Mirrors the real store's classify() on a UNIQUE(tenant_id, name)
			// violation (w6/m49).
			return store.Project{}, fmt.Errorf("project: %w", store.ErrConflict)
		}
	}
	now := time.Now().UTC()
	p := store.Project{ID: ids.New(ids.Project), TenantID: tenantID, Name: name, CreatedAt: now, UpdatedAt: now}
	f.projects[p.ID] = p
	return p, nil
}

func (f *fakeProjectStore) GetProject(_ context.Context, projectID string) (store.Project, error) {
	p, ok := f.projects[projectID]
	if !ok {
		return store.Project{}, fmt.Errorf("project: %w", store.ErrNotFound)
	}
	return p, nil
}

func (f *fakeProjectStore) ListProjects(_ context.Context, tenantID string) ([]store.Project, error) {
	var out []store.Project
	for _, p := range f.projects {
		if p.TenantID == tenantID {
			out = append(out, p)
		}
	}
	// PGStore's order, created_at then id, rather than map order.
	slices.SortFunc(out, func(a, b store.Project) int {
		return cmp.Or(a.CreatedAt.Compare(b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

func (f *fakeProjectStore) RenameProject(_ context.Context, projectID, name string) error {
	p, ok := f.projects[projectID]
	if !ok {
		return fmt.Errorf("project: %w", store.ErrNotFound)
	}
	for id, other := range f.projects {
		if id != projectID && other.TenantID == p.TenantID && other.Name == name {
			// The real store's UNIQUE(tenant_id, name) on UPDATE (w4/155).
			return fmt.Errorf("project: %w", store.ErrConflict)
		}
	}
	p.Name = name
	p.UpdatedAt = advanceProjectTime(p)
	f.projects[projectID] = p
	return nil
}

func (f *fakeProjectStore) TouchProject(_ context.Context, projectID string) error {
	p, ok := f.projects[projectID]
	if !ok {
		return fmt.Errorf("project: %w", store.ErrNotFound)
	}
	p.UpdatedAt = advanceProjectTime(p)
	f.projects[projectID] = p
	return nil
}

func advanceProjectTime(p store.Project) time.Time {
	base := p.UpdatedAt
	if base.IsZero() {
		base = p.CreatedAt
	}
	if base.IsZero() {
		return time.Now().UTC()
	}
	return base.Add(time.Second)
}

func (f *fakeProjectStore) DeleteProject(_ context.Context, projectID string) error {
	if _, ok := f.projects[projectID]; !ok {
		return fmt.Errorf("project: %w", store.ErrNotFound)
	}
	delete(f.projects, projectID)
	delete(f.services, projectID)
	return nil
}

func (f *fakeProjectStore) SetProjectServices(_ context.Context, projectID, _ string, serviceNames []string, exit core.EnvironmentExitGuard) ([]core.ServicePlacementChange, error) {
	// Like the PG store: a named service must already be the project's, or in
	// one of its environments (w1/m764).
	var outside []string
	for _, n := range serviceNames {
		if !slices.Contains(f.services[projectID], n) && f.inEnvironmentOf[n] != projectID {
			outside = append(outside, n)
		}
	}
	if len(outside) > 0 {
		slices.Sort(outside)
		return nil, &store.ProjectMemberNeedsEnvironmentError{IDs: outside}
	}
	want := make(map[string]bool, len(serviceNames))
	for _, n := range serviceNames {
		want[n] = true
	}
	var changes []core.ServicePlacementChange
	for _, n := range f.services[projectID] {
		if want[n] {
			continue
		}
		mv := core.ServiceMove{ProjectFrom: &projectID}
		if f.envAttached[n] {
			env := "env-" + n
			mv.EnvironmentFrom = &env
		}
		changes = append(changes, core.ServicePlacementChange{ServiceID: n, ServiceName: "name-of-" + n, ServiceMove: mv})
	}
	for _, n := range serviceNames {
		if !slices.Contains(f.services[projectID], n) {
			mv := core.ServiceMove{ProjectTo: &projectID}
			if f.envAttached[n] {
				// An incoming member's environment belongs to its former
				// project, so the store NULLs it in the same transaction
				// (w4/m187); a retained member's environment is compatible.
				env := "env-" + n
				mv.EnvironmentFrom = &env
			}
			changes = append(changes, core.ServicePlacementChange{
				ServiceID:   n,
				ServiceName: "name-of-" + n,
				ServiceMove: mv,
			})
		}
	}
	// Like the PG store: the guard sees the diff before anything commits.
	if exit != nil {
		if err := exit(core.LeftEnvironments(changes)...); err != nil {
			return nil, err
		}
	}
	for _, c := range changes {
		if c.EnvironmentFrom != nil {
			delete(f.envAttached, c.ServiceID) // environment_id NULLed in the same transaction
		}
		if c.ProjectTo != nil {
			for other, members := range f.services {
				if other != projectID {
					f.services[other] = slices.DeleteFunc(slices.Clone(members), func(n string) bool { return n == c.ServiceID })
				}
			}
		}
	}
	f.services[projectID] = append([]string(nil), serviceNames...)
	p := f.projects[projectID]
	p.UpdatedAt = advanceProjectTime(p)
	f.projects[projectID] = p
	return changes, nil
}

func (f *fakeProjectStore) ListServicesForProjects(_ context.Context, projectIDs []string) (map[string][]string, error) {
	f.serviceReads++
	out := map[string][]string{}
	for _, id := range projectIDs {
		if sids := f.services[id]; len(sids) > 0 {
			out[id] = append([]string(nil), sids...)
		}
	}
	return out, nil
}

type allowChecker struct{}

func (allowChecker) Check(context.Context, string, string, string) (bool, error) { return true, nil }

type denyObjectChecker string

func (d denyObjectChecker) Check(_ context.Context, _, _, object string) (bool, error) {
	return object != string(d), nil
}

func ctxAs(subject string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: subject, Method: "session"})
}

func newMCPClient(t *testing.T, ctx context.Context, svc *Service) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = client.Close() })
	return client
}

func TestGetCrossTenantIsForbiddenNotNotFound(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-other", TenantID: "tea-other", Name: "other"})
	svc := &Service{
		Base:  &core.Base{Authz: denyObjectChecker(core.WorkspaceObject("tea-other"))},
		Store: st,
	}

	_, err := svc.Get(ctxAs("user-a"), "prj-other")
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("cross-tenant Get: got %v, want ErrForbidden", err)
	}
	if errors.Is(err, core.ErrNotFound) {
		t.Fatalf("cross-tenant Get leaked nonexistence semantics: %v", err)
	}
}

func TestGetNonexistentIsNotFound(t *testing.T) {
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: newFakeProjectStore()}
	_, err := svc.Get(ctxAs("user-a"), "prj-missing")
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("nonexistent Get: got %v, want ErrNotFound", err)
	}
}

func (f *fakeProjectStore) RunGroupingTx(ctx context.Context, fn func(store.GroupingStore) error) error {
	return fn(fakeProjectGroupings{f})
}

// fakeProjectGroupings adapts the fake to the tx-scoped GroupingStore the
// quota path reads; only the project half is real, the environment half inert.
type fakeProjectGroupings struct{ f *fakeProjectStore }

func (g fakeProjectGroupings) ListProjects(ctx context.Context, tenantID string) ([]store.Project, error) {
	return g.f.ListProjects(ctx, tenantID)
}
func (g fakeProjectGroupings) CreateProject(ctx context.Context, tenantID, name string) (store.Project, error) {
	return g.f.CreateProject(ctx, tenantID, name)
}
func (fakeProjectGroupings) ListEnvironments(context.Context, string) ([]store.Environment, error) {
	return nil, nil
}
func (fakeProjectGroupings) CreateEnvironment(context.Context, string, string, string) (store.Environment, error) {
	return store.Environment{}, nil
}
func (fakeProjectGroupings) SetEnvironmentACL(context.Context, string, string, bool, []core.IPAllowListEntry) error {
	return nil
}

func (fakeProjectGroupings) UpdateEnvironmentACL(context.Context, string, store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	return store.Environment{}, store.Environment{}, nil
}
func (fakeProjectGroupings) WorkspacePlan(context.Context, string) (string, error) { return "", nil }
func (g fakeProjectGroupings) CountWorkspaceGroupings(ctx context.Context, tenantID string) (int, int, error) {
	ps, err := g.f.ListProjects(ctx, tenantID)
	return len(ps), 0, err
}

// TestCreateEnforcesGroupingQuota pins codex-security round 12, finding 5: the
// direct project create shares the Blueprint grouping quota — an over-cap
// workspace is refused with the same coded BLUEPRINT_GROUPING_LIMIT error
// across every surface, and 0 disables the bound.
func TestCreateEnforcesGroupingQuota(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-held", TenantID: "tea-a", Name: "held"})
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st, MaxGroupings: 1}
	ctx := ctxAs("user-a")

	_, err := svc.CreateWithEnvironments(ctx, "tea-a", "next", []EnvironmentInput{{Name: "Production"}})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "BLUEPRINT_GROUPING_LIMIT" {
		t.Fatalf("over-quota create = %v, want BLUEPRINT_GROUPING_LIMIT", err)
	}
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("quota refusal must be conflict-class, got %v", err)
	}

	// 0 disables the cap (the documented boundary), and one below-cap create
	// still succeeds through the transactional path.
	svc.MaxGroupings = 0
	if _, err := svc.CreateWithEnvironments(ctx, "tea-a", "next", []EnvironmentInput{{Name: "Production"}}); err != nil {
		t.Fatalf("uncapped create: %v", err)
	}
	svc.MaxGroupings = 3 // workspace now holds 2 projects — one more fits
	if _, err := svc.CreateWithEnvironments(ctx, "tea-a", "another", []EnvironmentInput{{Name: "Production"}}); err != nil {
		t.Fatalf("below-cap create through the tx path: %v", err)
	}
}

// TestCreateDuplicateNameIsConflict is w6/m49's regression: a duplicate
// project name in the same workspace must be a coded 409 that names the
// attempted name — the pre-fix message ("project: already exists") named
// neither.
func TestCreateDuplicateNameIsConflict(t *testing.T) {
	st := newFakeProjectStore()
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}
	ctx := ctxAs("user-a")

	if _, err := svc.CreateWithEnvironments(ctx, "tea-a", "dup", []EnvironmentInput{{Name: "Production"}}); err != nil {
		t.Fatalf("first create: %v", err)
	}
	_, err := svc.CreateWithEnvironments(ctx, "tea-a", "dup", []EnvironmentInput{{Name: "Production"}})
	if !errors.Is(err, core.ErrConflict) {
		t.Fatalf("duplicate name: got %v, want ErrConflict", err)
	}
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "CONFLICT" {
		t.Fatalf("duplicate name: got %v, want *core.CodedError{Code: CONFLICT}", err)
	}
	if !strings.Contains(err.Error(), `"dup"`) {
		t.Errorf("message = %q, want it to name the attempted name", err.Error())
	}
}

// dupEnvGroupings is a GroupingStore fake whose CreateEnvironment enforces
// (project, name) uniqueness the way the real grouping tx does (w4/372);
// dupEnvTxStore carries the created environment names across the tx boundary
// so the test can see what landed.
type dupEnvGroupings struct{ t *dupEnvTxStore }

type dupEnvTxStore struct {
	*fakeProjectStore
	envs map[string][]string
}

func (t *dupEnvTxStore) RunGroupingTx(ctx context.Context, fn func(store.GroupingStore) error) error {
	return fn(dupEnvGroupings{t})
}

func (dupEnvGroupings) WorkspacePlan(context.Context, string) (string, error) { return "", nil }

func (g dupEnvGroupings) ListProjects(ctx context.Context, tenantID string) ([]store.Project, error) {
	return g.t.ListProjects(ctx, tenantID)
}

func (g dupEnvGroupings) CreateProject(ctx context.Context, tenantID, name string) (store.Project, error) {
	return g.t.CreateProject(ctx, tenantID, name)
}

func (dupEnvGroupings) ListEnvironments(context.Context, string) ([]store.Environment, error) {
	return nil, nil
}

func (g dupEnvGroupings) CreateEnvironment(_ context.Context, projectID, _, name string) (store.Environment, error) {
	for _, n := range g.t.envs[projectID] {
		if n == name {
			// Mirrors the real store's classify("environment", …) on a
			// UNIQUE(project_id, name) violation.
			return store.Environment{}, fmt.Errorf("environment: %w", store.ErrConflict)
		}
	}
	g.t.envs[projectID] = append(g.t.envs[projectID], name)
	return store.Environment{ID: "env-" + name, Name: name}, nil
}

func (dupEnvGroupings) SetEnvironmentACL(context.Context, string, string, bool, []core.IPAllowListEntry) error {
	return nil
}

func (dupEnvGroupings) UpdateEnvironmentACL(context.Context, string, store.EnvironmentACLPatch) (before, after store.Environment, err error) {
	return store.Environment{}, store.Environment{}, nil
}

func (g dupEnvGroupings) CountWorkspaceGroupings(ctx context.Context, tenantID string) (int, int, error) {
	ps, err := g.t.ListProjects(ctx, tenantID)
	if err != nil {
		return 0, 0, err
	}
	n := 0
	for _, names := range g.t.envs {
		n += len(names)
	}
	return len(ps), n, nil
}

// w4/372: a duplicate environment supplied inline in the project-create body
// must conflict naming that environment — the same message POST
// /v1/environments gives — not the unnamed "environment: already exists".
func TestCreateWithDuplicateInlineEnvironmentNamesIt(t *testing.T) {
	newSvc := func() (*Service, *dupEnvTxStore) {
		st := &dupEnvTxStore{fakeProjectStore: newFakeProjectStore(), envs: map[string][]string{}}
		return &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}, st
	}
	svc, _ := newSvc()
	ctx := ctxAs("user-a")

	_, err := svc.CreateWithEnvironments(ctx, "tea-a", "proj", []EnvironmentInput{{Name: "staging"}, {Name: "staging"}})
	var coded *core.CodedError
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "CONFLICT" {
		t.Fatalf("duplicate inline environment: got %v, want a CONFLICT-coded 409", err)
	}
	if want := `an environment named "staging" already exists in this project`; err.Error() != want {
		t.Errorf("message = %q, want %q", err.Error(), want)
	}

	// Distinct inline names still create both in one call.
	svc, st := newSvc()
	created, err := svc.CreateWithEnvironments(ctx, "tea-a", "proj2", []EnvironmentInput{{Name: "staging"}, {Name: "prod"}})
	if err != nil {
		t.Fatalf("distinct inline environments: %v", err)
	}
	if got := st.envs[created.ID]; len(got) != 2 {
		t.Errorf("created environments = %v, want staging+prod", got)
	}
}

// w4/155: a rename onto a taken name answers like a create does, and a rename
// to the row's own name is not a conflict with itself.
func TestRenameOntoATakenNameIsANamedConflict(t *testing.T) {
	st := newFakeProjectStore(
		store.Project{ID: "prj-a", TenantID: "tea-a", Name: "alpha"},
		store.Project{ID: "prj-b", TenantID: "tea-a", Name: "beta"},
	)
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}
	ctx := ctxAs("user-a")

	_, err := svc.Rename(ctx, "prj-b", "alpha")
	var coded *core.CodedError
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "CONFLICT" {
		t.Fatalf("rename onto a taken name: got %v, want a CONFLICT-coded 409", err)
	}
	if err.Error() != `a project named "alpha" already exists in this workspace` {
		t.Errorf("message = %q, want the create path's wording", err.Error())
	}
	if _, err := svc.Rename(ctx, "prj-b", "beta"); err != nil {
		t.Fatalf("renaming to its own name must not self-conflict: %v", err)
	}
}

func TestCrossTenantGetIsForbiddenAcrossAdapters(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-other", TenantID: "tea-other", Name: "other"})
	svc := &Service{
		Base:  &core.Base{Authz: denyObjectChecker(core.WorkspaceObject("tea-other"))},
		Store: st,
	}
	ctx := ctxAs("user-a")

	t.Run("REST", func(t *testing.T) {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/projects/prj-other", nil)
		mux.ServeHTTP(rec, req.WithContext(ctx))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("status = %d, want 403 (body: %s)", rec.Code, rec.Body.String())
		}
	})

	t.Run("GraphQL", func(t *testing.T) {
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		})
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		result := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `{ project(id: "prj-other") { id } }`,
		})
		if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Message, core.ErrForbidden.Error()) {
			t.Fatalf("GraphQL errors = %#v, want forbidden resolver error", result.Errors)
		}
	})

	t.Run("MCP", func(t *testing.T) {
		client := newMCPClient(t, ctx, svc)
		result, err := client.CallTool(ctx, &mcp.CallToolParams{
			Name:      "get_project",
			Arguments: map[string]any{"id": "prj-other"},
		})
		if err != nil {
			t.Fatalf("transport error: %v", err)
		}
		raw, _ := json.Marshal(result.Content)
		if !result.IsError || !strings.Contains(string(raw), core.ErrForbidden.Error()) {
			t.Fatalf("MCP result = %#v content=%s, want forbidden tool error", result, raw)
		}
	})
}

func TestUnavailableStoreAcrossAdapters(t *testing.T) {
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}}

	t.Run("REST is 503 with Render error envelope", func(t *testing.T) {
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/v1/projects/prj-missing", nil)
		mux.ServeHTTP(rec, req.WithContext(ctxAs("user-a")))
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("status = %d, want 503 (body: %s)", rec.Code, rec.Body.String())
		}
		var body map[string]string
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatalf("decode REST body: %v", err)
		}
		if body["id"] != "unavailable" || body["message"] != ErrProjectsUnavailable.Error() {
			t.Fatalf("REST body = %#v, want Render unavailable envelope", body)
		}
	})

	t.Run("GraphQL is a resolver error", func(t *testing.T) {
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		})
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		result := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctxAs("user-a"),
			RequestString: `{ project(id: "prj-missing") { id } }`,
		})
		if len(result.Errors) != 1 || !strings.Contains(result.Errors[0].Message, ErrProjectsUnavailable.Error()) {
			t.Fatalf("GraphQL errors = %#v, want projects-unavailable resolver error", result.Errors)
		}
	})

	t.Run("MCP is a tool error", func(t *testing.T) {
		ctx := ctxAs("user-a")
		client := newMCPClient(t, ctx, svc)

		result, err := client.CallTool(ctx, &mcp.CallToolParams{
			Name:      "get_project",
			Arguments: map[string]any{"id": "prj-missing"},
		})
		if err != nil {
			t.Fatalf("transport error: %v", err)
		}
		if !result.IsError {
			t.Fatalf("MCP result = %#v, want tool error", result)
		}
		raw, _ := json.Marshal(result.Content)
		if !strings.Contains(string(raw), ErrProjectsUnavailable.Error()) {
			t.Fatalf("MCP error content = %s, want projects-unavailable message", raw)
		}
	})
}

func TestProjectListPaginationAcrossExtensionSurfaces(t *testing.T) {
	seeded := make([]store.Project, 0, 5)
	for i := 1; i <= 5; i++ {
		seeded = append(seeded, store.Project{
			ID:       fmt.Sprintf("prj-%02d", i),
			TenantID: "tea-1",
			Name:     fmt.Sprintf("project-%02d", i),
		})
	}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: newFakeProjectStore(seeded...)}
	ctx := ctxAs("user-a")

	t.Run("GraphQL", func(t *testing.T) {
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		page := func(cursor string, paged bool) []string {
			t.Helper()
			args := `ownerId: "tea-1"`
			if paged {
				args += `, limit: 2`
				if cursor != "" {
					args += fmt.Sprintf(`, cursor: %q`, cursor)
				}
			}
			result := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: `{ projects(` + args + `) { id } }`,
			})
			if len(result.Errors) > 0 {
				t.Fatalf("GraphQL errors: %#v", result.Errors)
			}
			raw, _ := json.Marshal(result.Data)
			var body struct {
				Projects []struct {
					ID string `json:"id"`
				} `json:"projects"`
			}
			if err := json.Unmarshal(raw, &body); err != nil {
				t.Fatal(err)
			}
			ids := make([]string, len(body.Projects))
			for i := range body.Projects {
				ids[i] = body.Projects[i].ID
			}
			return ids
		}
		if got := page("", true); strings.Join(got, ",") != "prj-01,prj-02" {
			t.Fatalf("first GraphQL page = %v", got)
		}
		if got := page("prj-02", true); strings.Join(got, ",") != "prj-03,prj-04" {
			t.Fatalf("second GraphQL page = %v", got)
		}
		if got := page("", false); len(got) != len(seeded) {
			t.Fatalf("unpaged GraphQL list = %d, want %d", len(got), len(seeded))
		}
	})

	t.Run("MCP", func(t *testing.T) {
		mcpCtx := core.WithWorkspace(ctx, "tea-1")
		client := newMCPClient(t, mcpCtx, svc)
		first, cursor := callListProjects(t, mcpCtx, client, map[string]any{"limit": 2})
		if len(first) != 2 || first[0].ID != "prj-01" || cursor != "prj-02" {
			t.Fatalf("first MCP page = %+v, cursor %q", first, cursor)
		}
		second, cursor := callListProjects(t, mcpCtx, client, map[string]any{"limit": 2, "cursor": cursor})
		if len(second) != 2 || second[0].ID != "prj-03" || cursor != "prj-04" {
			t.Fatalf("second MCP page = %+v, cursor %q", second, cursor)
		}
		if all, cursor := callListProjects(t, mcpCtx, client, nil); len(all) != len(seeded) || cursor != "" {
			t.Fatalf("unpaged MCP list = %d with cursor %q, want %d with no cursor", len(all), cursor, len(seeded))
		}
	})
}

// recordingEnvironmentIndex is a call-recording EnvironmentIndex double for
// w4/m32's cross-feature member-clear fan-out — projects_test.go can't import
// environments' own test fixtures (different package), so this stands in for
// *environments.Service structurally.
type recordingEnvironmentIndex struct {
	clearedServices []string
	clearedProjects []string
	err             error
}

func (r *recordingEnvironmentIndex) ClearServiceEnvironmentLayer(_ context.Context, serviceIDs []string) error {
	r.clearedServices = append(r.clearedServices, serviceIDs...)
	return r.err
}

func (r *recordingEnvironmentIndex) ClearMembersForProject(_ context.Context, projectID string) error {
	r.clearedProjects = append(r.clearedProjects, projectID)
	return r.err
}

// TestSetServicesClearsEnvironmentLayerForDeparting is w4/m32/t001: a service
// leaving its project that also carried a (simulated) non-null
// environment_id must have its App CR's environment-projected layer cleared
// via EnvironmentIndex — the store already NULLs the column, but only this
// fan-out can touch the k8s CR.
func TestSetServicesClearsEnvironmentLayerForDeparting(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"}).withEnv("web")
	st.services["prj-1"] = []string{"web", "worker"}
	envIdx := &recordingEnvironmentIndex{}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st, Environments: envIdx}

	if _, err := svc.SetServices(ctxAs("user-a"), "prj-1", []string{"worker"}); err != nil {
		t.Fatalf("SetServices: %v", err)
	}
	if len(envIdx.clearedServices) != 1 || envIdx.clearedServices[0] != "web" {
		t.Errorf("cleared services = %v, want [web] (worker stayed, web departed carrying environment_id)", envIdx.clearedServices)
	}
}

// TestSetServicesRefusesAServiceFromAnotherProject: w4/m187 moved a service
// arriving from another project's environment into this project with no
// environment. A resource now joins a project only through one of its
// environments (w1/m764), so the write is refused with nothing changed: the
// service keeps its environment and nothing is cleared.
func TestSetServicesRefusesAServiceFromAnotherProject(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-2", TenantID: "tea-a", Name: "target"}).withEnv("web", "worker")
	st.services["prj-2"] = []string{"worker"}
	st.services["prj-1"] = []string{"web"}
	envIdx := &recordingEnvironmentIndex{}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st, Environments: envIdx}

	_, err := svc.SetServices(ctxAs("user-a"), "prj-2", []string{"worker", "web"})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != CodeProjectMemberNeedsEnvironment || !errors.Is(err, core.ErrConflict) {
		t.Fatalf("SetServices = %v, want %s", err, CodeProjectMemberNeedsEnvironment)
	}
	if !slices.Equal(st.services["prj-2"], []string{"worker"}) || !slices.Equal(st.services["prj-1"], []string{"web"}) || !st.envAttached["web"] {
		t.Errorf("a refused write moved a service: prj-1=%v prj-2=%v webEnv=%v", st.services["prj-1"], st.services["prj-2"], st.envAttached["web"])
	}
	if len(envIdx.clearedServices) != 0 {
		t.Errorf("a refused write cleared %v", envIdx.clearedServices)
	}
}

// TestSetServicesSkipsClearForDeparturesWithNoEnvironment: a departing
// service that never carried an environment_id triggers no EnvironmentIndex
// call at all — nothing to clear, and the optional fan-out should not fire
// on every ordinary membership change.
func TestSetServicesSkipsClearForDeparturesWithNoEnvironment(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	st.services["prj-1"] = []string{"web", "worker"}
	envIdx := &recordingEnvironmentIndex{}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st, Environments: envIdx}

	if _, err := svc.SetServices(ctxAs("user-a"), "prj-1", []string{"worker"}); err != nil {
		t.Fatalf("SetServices: %v", err)
	}
	if len(envIdx.clearedServices) != 0 {
		t.Errorf("cleared services = %v, want none", envIdx.clearedServices)
	}
}

// TestSetServicesToleratesUnwiredEnvironments: Environments nil (unwired)
// degrades the same way every other optional cross-feature index in this
// codebase does — SetServices still succeeds, the clear is just skipped.
func TestSetServicesToleratesUnwiredEnvironments(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"}).withEnv("web")
	st.services["prj-1"] = []string{"web", "worker"}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}

	if _, err := svc.SetServices(ctxAs("user-a"), "prj-1", []string{"worker"}); err != nil {
		t.Fatalf("SetServices with Environments unwired: %v", err)
	}
}

// TestDeleteClearsEnvironmentMembersBeforeRemovingProject is w4/m32/t002:
// deleting a project fans the environment-layer clear to every child
// environment's members via EnvironmentIndex before the project row (and its
// cascaded environment rows) disappear.
func TestDeleteClearsEnvironmentMembersBeforeRemovingProject(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	envIdx := &recordingEnvironmentIndex{}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st, Environments: envIdx}

	if err := svc.Delete(ctxAs("user-a"), "prj-1"); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if len(envIdx.clearedProjects) != 1 || envIdx.clearedProjects[0] != "prj-1" {
		t.Errorf("cleared projects = %v, want one entry for prj-1", envIdx.clearedProjects)
	}
	if _, err := st.GetProject(ctxAs("user-a"), "prj-1"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("project still exists after Delete: %v", err)
	}
}

// TestDeleteAbortsBeforeRemovingProjectIfEnvironmentClearFails: an error
// clearing member CRs must stop the delete — never remove the project row
// (and cascade its environments away) while member CRs might still carry
// stale enforcement, since there would be no environment row left to re-derive
// the correct state from.
func TestDeleteAbortsBeforeRemovingProjectIfEnvironmentClearFails(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	envIdx := &recordingEnvironmentIndex{err: errors.New("clear failed")}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st, Environments: envIdx}

	if err := svc.Delete(ctxAs("user-a"), "prj-1"); err == nil {
		t.Fatal("Delete succeeded despite the environment-clear failure")
	}
	if _, err := st.GetProject(ctxAs("user-a"), "prj-1"); err != nil {
		t.Errorf("project should still exist after the aborted delete: %v", err)
	}
}

// An inline environment asks what creating it alone does.
type denyManageChecker struct{}

func (denyManageChecker) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != core.RelCanManage, nil
}

func TestCreateInlineEnvironmentValidationAndAuthorization(t *testing.T) {
	for _, tc := range []struct {
		name       string
		input      EnvironmentInput
		denyManage bool
		want       error
	}{
		{"empty name", EnvironmentInput{Name: " "}, false, core.ErrBadRequest},
		{"invalid status", EnvironmentInput{Name: "prod", ProtectedStatus: "invalid"}, false, core.ErrBadRequest},
		{"invalid CIDR", EnvironmentInput{Name: "prod", IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "invalid"}}}, false, core.ErrBadRequest},
		{"protected", EnvironmentInput{Name: "prod", ProtectedStatus: core.ProtectedStatusProtected}, true, core.ErrForbidden},
		{"isolated", EnvironmentInput{Name: "prod", NetworkIsolationEnabled: true}, true, core.ErrForbidden},
		{"protected with a list", EnvironmentInput{Name: "prod", ProtectedStatus: core.ProtectedStatusProtected, IPAllowList: []core.IPAllowListEntry{}}, true, core.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeProjectStore()
			base := &core.Base{Authz: allowChecker{}}
			if tc.denyManage {
				base.Authz = denyManageChecker{}
			}
			svc := &Service{Base: base, Store: st}
			_, err := svc.CreateWithEnvironments(ctxAs("user-a"), "tea-1", "project", []EnvironmentInput{tc.input})
			if !errors.Is(err, tc.want) {
				t.Fatalf("Create error = %v, want %v", err, tc.want)
			}
			ps, err := st.ListProjects(ctxAs("user-a"), "tea-1")
			if err != nil || len(ps) != 0 {
				t.Fatalf("rejected create wrote projects: %+v, %v", ps, err)
			}
		})
	}
}

// occupiedEnvironmentIndex adds the occupancy answer *environments.Service
// gives the REST delete.
type occupiedEnvironmentIndex struct {
	recordingEnvironmentIndex
	occupied string // the occupied environment's public id, "" for none
}

func (o *occupiedEnvironmentIndex) OccupiedEnvironment(context.Context, string) (string, error) {
	return o.occupied, nil
}

// w8/188: Render deletes only a project whose environments are all empty and
// answers 409 otherwise; the confirmed flow (Delete) still cascades.
func TestDeleteIfEmptyRefusesAProjectWithOccupiedEnvironments(t *testing.T) {
	for _, occupied := range []string{"evm-1", ""} {
		st := newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
		envIdx := &occupiedEnvironmentIndex{occupied: occupied}
		svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st, Environments: envIdx}

		err := svc.DeleteIfEmpty(ctxAs("user-a"), "prj-1")
		if occupied != "" {
			if !errors.Is(err, core.ErrConflict) || err.Error() != "cannot delete environment that contains resources: evm-1" {
				t.Fatalf("delete of an occupied project = %v, want Render's conflict naming evm-1", err)
			}
			if _, getErr := svc.Get(ctxAs("user-a"), "prj-1"); getErr != nil {
				t.Fatalf("the refused delete removed the project: %v", getErr)
			}
			if len(envIdx.clearedProjects) != 0 {
				t.Fatalf("the refused delete cleared members: %v", envIdx.clearedProjects)
			}
			continue
		}
		if err != nil {
			t.Fatalf("delete of an empty project: %v", err)
		}
	}
}
