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
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// scopeGetterStore is a viewStore whose environments resolve by id, as
// *store.PGStore's GetEnvironment does (the public alias accepted).
type scopeGetterStore struct {
	*viewStore
	envs map[string]store.Environment // keyed by storage (env-) id
}

func (s *scopeGetterStore) GetEnvironment(_ context.Context, id string) (store.Environment, error) {
	if e, ok := s.envs[ids.EnvironmentStorageID(id)]; ok {
		return e, nil
	}
	return store.Environment{}, fmt.Errorf("environment: %w", store.ErrNotFound)
}

// scopeListerStore is a viewStore whose environments list by project only, for
// a store with the lister capability but no by-id getter.
type scopeListerStore struct {
	*viewStore
	envs []store.Environment
}

func (s *scopeListerStore) ListEnvironmentsForProjects(_ context.Context, projectIDs []string) ([]store.Environment, error) {
	var out []store.Environment
	for _, e := range s.envs {
		for _, pid := range projectIDs {
			if e.ProjectID == pid {
				out = append(out, e)
			}
		}
	}
	return out, nil
}

// scopeWorld is one caller-workspace project with an environment (and
// resources in and out of it), a second same-workspace project with its own
// environment, and a project in a workspace the caller cannot view — served
// through each store capability flavor.
type scopeWorld struct {
	getter, lister, neither *Service
	pubA, pubB, pubC        string // public (evm-) ids of envA, envB, envC
	storA                   string // storage (env-) id of envA
	missing                 string // a well-formed public id no environment carries
}

func newScopeWorld() *scopeWorld {
	second := store.Project{ID: "prj-second", TenantID: "tea-own", Name: "second"}
	envA := store.Environment{ID: ids.EnvironmentStorageID(ids.New(ids.Environment)), ProjectID: ownProject.ID, TenantID: ownProject.TenantID}
	envB := store.Environment{ID: ids.EnvironmentStorageID(ids.New(ids.Environment)), ProjectID: second.ID, TenantID: second.TenantID}
	envC := store.Environment{ID: ids.EnvironmentStorageID(ids.New(ids.Environment)), ProjectID: otherProject.ID, TenantID: otherProject.TenantID}

	mk := func(vs *viewStore, wrapped ProjectStore) *Service {
		vs.services[ownProject.ID] = []store.ProjectService{
			{ID: "srv-web", Name: "storefront", Type: "web_service", EnvironmentID: ids.EnvironmentPublicID(envA.ID)},
			{ID: "srv-cron", Name: "nightly", Type: "cron_job"},
		}
		svc := &Service{Base: &core.Base{Authz: denyObjectChecker(core.WorkspaceObject("tea-other"))}, Store: vs}
		if wrapped != nil {
			svc.Store = wrapped
		}
		svc.Databases = newFakeResourceIndex("tea-own",
			projectResource{id: "dpg-db", projectID: ownProject.ID, environmentID: envA.ID})
		svc.KeyValues = newFakeResourceIndex("tea-own",
			projectResource{id: "red-kv", projectID: ownProject.ID})
		return svc
	}

	gv, lv, nv := newViewStore(ownProject, second, otherProject), newViewStore(ownProject, second, otherProject), newViewStore(ownProject, second, otherProject)
	envs := map[string]store.Environment{envA.ID: envA, envB.ID: envB, envC.ID: envC}
	return &scopeWorld{
		getter:  mk(gv, &scopeGetterStore{viewStore: gv, envs: envs}),
		lister:  mk(lv, &scopeListerStore{viewStore: lv, envs: []store.Environment{envA, envB, envC}}),
		neither: mk(nv, nil),
		pubA:    ids.EnvironmentPublicID(envA.ID),
		pubB:    ids.EnvironmentPublicID(envB.ID),
		pubC:    ids.EnvironmentPublicID(envC.ID),
		storA:   envA.ID,
		missing: ids.EnvironmentPublicID(ids.EnvironmentStorageID(ids.New(ids.Environment))),
	}
}

// TestProjectScopeResourcesDecisionMatrix pins the scope-resolution contract:
// what a project, environment, or paired project+environment read answers —
// the resources of exactly that scope, a refusal for what the caller may not
// view, not found for what does not exist, and bad request for a viewable
// environment outside the project — across every store capability flavor.
func TestProjectScopeResourcesDecisionMatrix(t *testing.T) {
	w := newScopeWorld()
	member := ctxAs("member")
	viewer := &Service{Base: &core.Base{Authz: viewerChecker{}}, Store: w.getter.Store}
	viewer.Databases, viewer.KeyValues = w.getter.Databases, w.getter.KeyValues

	all := []string{"srv-web", "srv-cron", "dpg-db", "red-kv"}
	inEnv := []string{"srv-web", "dpg-db"}

	read := func(t *testing.T, svc *Service, project, env string) []string {
		t.Helper()
		tenant, resources, err := svc.ProjectScopeResources(member, project, env)
		if err != nil {
			t.Fatalf("ProjectScopeResources(%q, %q) = %q, %v", project, env, tenant, err)
		}
		if tenant != "tea-own" {
			t.Fatalf("ProjectScopeResources(%q, %q) tenant = %q, want tea-own", project, env, tenant)
		}
		var got []string
		for _, r := range resources {
			got = append(got, r.ID)
		}
		return got
	}
	if got := read(t, w.getter, ownProject.ID, ""); fmt.Sprint(got) != fmt.Sprint(all) {
		t.Fatalf("project-only = %v, want %v", got, all)
	}
	if got := read(t, w.getter, "", w.pubA); fmt.Sprint(got) != fmt.Sprint(inEnv) {
		t.Fatalf("environment-only = %v, want %v", got, inEnv)
	}
	if got := read(t, w.getter, ownProject.ID, w.pubA); fmt.Sprint(got) != fmt.Sprint(inEnv) {
		t.Fatalf("project+environment = %v, want %v", got, inEnv)
	}
	// The storage spelling of the same environment resolves identically.
	if got := read(t, w.getter, ownProject.ID, w.storA); fmt.Sprint(got) != fmt.Sprint(inEnv) {
		t.Fatalf("project+environment storage id = %v, want %v", got, inEnv)
	}
	if got := read(t, viewer, ownProject.ID, ""); fmt.Sprint(got) != fmt.Sprint(all) {
		t.Fatalf("viewer project-only = %v, want %v", got, all)
	}

	refusals := []struct {
		name         string
		svc          *Service
		project, env string
		want         error
	}{
		{"neither scope", w.getter, "", "", core.ErrBadRequest},
		{"unknown project", w.getter, "prj-missing", "", core.ErrNotFound},
		{"cross-workspace project", w.getter, otherProject.ID, "", core.ErrForbidden},
		{"unknown environment", w.getter, "", w.missing, core.ErrNotFound},
		{"cross-workspace environment", w.getter, "", w.pubC, core.ErrForbidden},
		{"project with cross-workspace environment", w.getter, ownProject.ID, w.pubC, core.ErrForbidden},
		{"unknown environment with project", w.getter, ownProject.ID, w.missing, core.ErrNotFound},
		{"viewable environment of another project", w.getter, ownProject.ID, w.pubB, core.ErrBadRequest},
		{"cross-workspace project with own environment", w.getter, otherProject.ID, w.pubA, core.ErrForbidden},
		{"lister unknown environment with project", w.lister, ownProject.ID, w.missing, core.ErrBadRequest},
	}
	named := core.WithWorkspace(member, "tea-own")
	for _, tc := range []struct {
		name         string
		project, env string
		want         error
	}{
		// A scope outside the named workspace is not found in it, as every
		// by-id read in a named workspace is (ADR072's by-id matrix).
		{"project outside the named workspace", otherProject.ID, "", core.ErrNotFound},
		{"environment outside the named workspace", ownProject.ID, w.pubC, core.ErrNotFound},
	} {
		if _, _, err := w.getter.ProjectScopeResources(named, tc.project, tc.env); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}
	for _, tc := range refusals {
		if _, _, err := tc.svc.ProjectScopeResources(member, tc.project, tc.env); !errors.Is(err, tc.want) {
			t.Errorf("%s: err = %v, want %v", tc.name, err, tc.want)
		}
	}

	// The lister flavor agrees with the getter on same-project scopes.
	if got := read(t, w.lister, ownProject.ID, w.pubA); fmt.Sprint(got) != fmt.Sprint(inEnv) {
		t.Fatalf("lister project+environment = %v, want %v", got, inEnv)
	}

	// Without either capability the project scope still reads, and an unknown
	// environment degrades to no resources rather than an error or a leak.
	if got := read(t, w.neither, ownProject.ID, ""); fmt.Sprint(got) != fmt.Sprint(all) {
		t.Fatalf("neither project-only = %v, want %v", got, all)
	}
	if tenant, got, err := w.neither.ProjectScopeResources(member, ownProject.ID, w.missing); err != nil || tenant != "tea-own" || len(got) != 0 {
		t.Fatalf("neither unknown environment = %q, %+v, %v; want tea-own, none, nil", tenant, got, err)
	}
	if _, _, err := w.neither.ProjectScopeResources(member, "", w.pubA); !errors.Is(err, core.ErrUnavailable) {
		t.Fatalf("neither environment-only = %v, want unavailable", err)
	}
}

// TestProjectScopeRefusalsNameTheScope (w6/351): each 404 of a project or
// environment, and an environment outside the project, names the kind and
// the id the request gave (savedsearch.ScopeNotFound), alike for one that
// exists nowhere and one outside the workspace a request names, so Render's
// REST sentence `not found: project: <id>` tells a caller nothing the status
// does not. A refusal of a scope the caller may not view names none.
func TestProjectScopeRefusalsNameTheScope(t *testing.T) {
	w := newScopeWorld()
	member := ctxAs("member")
	named := core.WithWorkspace(member, "tea-own")
	for _, tc := range []struct {
		name         string
		ctx          context.Context
		svc          *Service
		project, env string
		kind, id     string
	}{
		{"unknown project", member, w.getter, "prj-missing", "", "project", "prj-missing"},
		{"project outside the named workspace", named, w.getter, otherProject.ID, "", "project", otherProject.ID},
		{"unknown environment", member, w.getter, "", w.missing, "environment", w.missing},
		{"environment outside the named workspace", named, w.getter, "", w.pubC, "environment", w.pubC},
		{"unknown environment with project", member, w.getter, ownProject.ID, w.missing, "environment", w.missing},
		{"environment with project outside the named workspace", named, w.getter, ownProject.ID, w.pubC, "environment", w.pubC},
		{"viewable environment of another project", member, w.getter, ownProject.ID, w.pubB, "environment", w.pubB},
		{"lister unknown environment with project", member, w.lister, ownProject.ID, w.missing, "environment", w.missing},
		{"cross-workspace project", member, w.getter, otherProject.ID, "", "", ""},
		{"cross-workspace environment", member, w.getter, "", w.pubC, "", ""},
		{"neither scope", member, w.getter, "", "", "", ""},
	} {
		_, _, err := tc.svc.ProjectScopeResources(tc.ctx, tc.project, tc.env)
		var scope *savedsearch.ScopeNotFound
		switch {
		case err == nil:
			t.Errorf("%s: no refusal", tc.name)
		case tc.kind == "" && errors.As(err, &scope):
			t.Errorf("%s: %v names the scope %s %s, want it unnamed", tc.name, err, scope.Kind, scope.ID)
		case tc.kind != "" && (!errors.As(err, &scope) || scope.Kind != tc.kind || scope.ID != tc.id):
			t.Errorf("%s: %v names %+v, want %s %s", tc.name, err, scope, tc.kind, tc.id)
		}
	}
}

// regionIndex is a fakeResourceIndex whose views read back a region per id,
// as the Postgres and Key Value views do.
type regionIndex struct {
	*fakeResourceIndex
	regions map[string]string
}

func (r regionIndex) ListPostgres(ctx context.Context, ownerID string) ([]postgres.PostgresView, error) {
	views, err := r.fakeResourceIndex.ListPostgres(ctx, ownerID)
	for i := range views {
		views[i].Region = r.regions[views[i].ID]
	}
	return views, err
}

func (r regionIndex) ListKeyValues(ctx context.Context, ownerID string) ([]keyvalue.KeyValueView, error) {
	views, err := r.fakeResourceIndex.ListKeyValues(ctx, ownerID)
	for i := range views {
		views[i].Region = r.regions[views[i].ID]
	}
	return views, err
}

type fakeServiceRegions struct {
	regions map[string]string
	err     error
	tenants []string
}

func (f *fakeServiceRegions) ServiceRegions(_ context.Context, tenantID string) (map[string]string, error) {
	f.tenants = append(f.tenants, tenantID)
	return f.regions, f.err
}

// TestProjectScopeResourcesCarryEachResourcesRegion (w8/426): a project or
// environment scope carries the region each resource reads back, a service's
// from its App and a datastore's from its view, so the logs and metrics scope
// can narrow by region.
func TestProjectScopeResourcesCarryEachResourcesRegion(t *testing.T) {
	w := newScopeWorld()
	svc := w.getter
	regions := map[string]string{"dpg-db": "frankfurt", "red-kv": "oregon"}
	svc.Databases = regionIndex{newFakeResourceIndex("tea-own",
		projectResource{id: "dpg-db", projectID: ownProject.ID, environmentID: w.storA}), regions}
	svc.KeyValues = regionIndex{newFakeResourceIndex("tea-own",
		projectResource{id: "red-kv", projectID: ownProject.ID}), regions}
	// srv-cron has no App yet: it reads as the region an unstamped one is in.
	services := &fakeServiceRegions{regions: map[string]string{"srv-web": "frankfurt", "srv-other": "ohio"}}
	svc.ServiceRegions = services
	member := ctxAs("member")

	regionsOf := func(project, env string) string {
		t.Helper()
		_, resources, err := svc.ProjectScopeResources(member, project, env)
		if err != nil {
			t.Fatalf("ProjectScopeResources(%q, %q): %v", project, env, err)
		}
		var got []string
		for _, r := range resources {
			got = append(got, r.ID+"="+r.Region)
		}
		return fmt.Sprint(got)
	}
	if got, want := regionsOf(ownProject.ID, ""), "[srv-web=frankfurt srv-cron= dpg-db=frankfurt red-kv=oregon]"; got != want {
		t.Fatalf("project scope regions = %s, want %s", got, want)
	}
	if got, want := regionsOf("", w.pubA), "[srv-web=frankfurt dpg-db=frankfurt]"; got != want {
		t.Fatalf("environment scope regions = %s, want %s", got, want)
	}
	if fmt.Sprint(services.tenants) != "[tea-own tea-own]" {
		t.Fatalf("ServiceRegions read workspaces %v, want the project's tea-own once per scope", services.tenants)
	}

	services.err = errors.New("apps unavailable")
	if _, _, err := svc.ProjectScopeResources(member, ownProject.ID, ""); !errors.Is(err, services.err) {
		t.Fatalf("ServiceRegions failure = %v, want it surfaced", err)
	}
}

// w31/253: scoped API keys lacking projects: read (KeyProjectsView) must be
// refused 403 api_key_permission_denied before any project/environment lookup,
// and keys with projects: read must only receive resource families they are
// granted to view (services.view, postgres.view, keyvalue.view).
func TestProjectScopeResourcesRequiresProjectsViewAndFiltersFamilies(t *testing.T) {
	keyCtx := func(clientID string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject:  clientID,
			Method:   core.MethodOAuth2,
			ClientID: clientID,
		})
	}
	grantOf := func(perms ...string) core.KeyGrant {
		entries := make([]core.KeyGrantEntry, len(perms))
		for i, p := range perms {
			entries[i] = core.KeyGrantEntry{Permission: p, Level: core.KeyLevelRead}
		}
		return core.KeyGrant{All: false, Grants: entries}
	}

	w := newScopeWorld()
	w.getter.KeyGrants = coretest.KeyGrants{
		"key-mon-only":    grantOf("monitoring"),
		"key-mon-prj":     grantOf("monitoring", "projects"),
		"key-mon-prj-svc": grantOf("monitoring", "projects", "services"),
		"key-mon-prj-pg":  grantOf("monitoring", "projects", "postgres"),
		"key-mon-prj-kv":  grantOf("monitoring", "projects", "key_value"),
		"key-all":         core.AllKeyGrant(),
	}

	// 1. monitoring:read-only key is refused on ProjectLogResources and all
	// ProjectScopeResources shapes (project, environment, both).
	for _, tc := range []struct {
		name         string
		project, env string
	}{
		{"project only", ownProject.ID, ""},
		{"environment only", "", w.pubA},
		{"project and environment", ownProject.ID, w.pubA},
	} {
		_, _, err := w.getter.ProjectScopeResources(keyCtx("key-mon-only"), tc.project, tc.env)
		var coded *core.CodedError
		if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Fatalf("%s with monitoring-only key = %v, want 403 %s", tc.name, err, core.KeyPermissionDeniedCode)
		}
	}
	if _, _, err := w.getter.ProjectLogResources(keyCtx("key-mon-only"), ownProject.ID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("ProjectLogResources with monitoring-only key = %v, want ErrForbidden", err)
	}

	// 2. Resource-family filtering when projects: read is held.
	idsOf := func(t *testing.T, ctx context.Context) []string {
		t.Helper()
		_, resources, err := w.getter.ProjectScopeResources(ctx, ownProject.ID, "")
		if err != nil {
			t.Fatalf("ProjectScopeResources: %v", err)
		}
		out := make([]string, len(resources))
		for i, r := range resources {
			out[i] = r.ID
		}
		return out
	}
	if got := idsOf(t, keyCtx("key-mon-prj")); len(got) != 0 {
		t.Fatalf("monitoring+projects only = %v, want []", got)
	}
	if got := idsOf(t, keyCtx("key-mon-prj-svc")); fmt.Sprint(got) != "[srv-web srv-cron]" {
		t.Fatalf("monitoring+projects+services = %v, want [srv-web srv-cron]", got)
	}
	if got := idsOf(t, keyCtx("key-mon-prj-pg")); fmt.Sprint(got) != "[dpg-db]" {
		t.Fatalf("monitoring+projects+postgres = %v, want [dpg-db]", got)
	}
	if got := idsOf(t, keyCtx("key-mon-prj-kv")); fmt.Sprint(got) != "[red-kv]" {
		t.Fatalf("monitoring+projects+key_value = %v, want [red-kv]", got)
	}
	if got := idsOf(t, keyCtx("key-all")); fmt.Sprint(got) != "[srv-web srv-cron dpg-db red-kv]" {
		t.Fatalf("all-permissions key = %v, want all 4 resources", got)
	}
	if got := idsOf(t, ctxAs("member")); fmt.Sprint(got) != "[srv-web srv-cron dpg-db red-kv]" {
		t.Fatalf("human session = %v, want all 4 resources", got)
	}

	// 3. Key-grant resolver failure fails closed.
	w.getter.KeyGrants = coretest.KeyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
		return core.KeyGrant{}, errors.New("db down")
	})
	if _, _, err := w.getter.ProjectScopeResources(keyCtx("key-all"), ownProject.ID, ""); !errors.Is(err, core.ErrAuthzUnavailable) {
		t.Fatalf("resolver error = %v, want ErrAuthzUnavailable", err)
	}
}
