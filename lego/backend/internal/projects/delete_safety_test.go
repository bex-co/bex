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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

type keyGrantsFunc func(ctx context.Context, clientID string) (core.KeyGrant, error)

func (f keyGrantsFunc) APIKeyGrant(ctx context.Context, clientID string) (core.KeyGrant, error) {
	return f(ctx, clientID)
}

func apiKeyCtx(clientID string) context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject:  clientID,
		ClientID: clientID,
		Method:   core.MethodOAuth2,
	})
}

type authzAwareEnvIndex struct {
	occupiedEnvironmentIndex
	authErr       error
	authCalls     int
	occupiedCalls int
}

func (a *authzAwareEnvIndex) AuthorizeProjectEnvironmentDeletes(_ context.Context, _, _ string) error {
	a.authCalls++
	return a.authErr
}

func (a *authzAwareEnvIndex) OccupiedEnvironment(ctx context.Context, projectID string) (string, error) {
	a.occupiedCalls++
	return a.occupiedEnvironmentIndex.OccupiedEnvironment(ctx, projectID)
}

type buildSourceAwareStore struct {
	*fakeProjectStore
	buildSources       map[string][]string
	links              map[string][]store.App
	errHasBuildSources bool
}

func (b *buildSourceAwareStore) ListBuildSourcesForProject(_ context.Context, projectID string) ([]string, error) {
	return slices.Clone(b.buildSources[projectID]), nil
}

func (b *buildSourceAwareStore) ListBuildSourceLinks(_ context.Context, carrierID string) ([]store.App, error) {
	return slices.Clone(b.links[carrierID]), nil
}

func (b *buildSourceAwareStore) DeleteProject(ctx context.Context, id string) error {
	if b.errHasBuildSources {
		return store.ErrProjectHasBuildSources
	}
	return b.fakeProjectStore.DeleteProject(ctx, id)
}

type recordingBuildSourceDeleter struct {
	deleted []string
	err     error
}

func (r *recordingBuildSourceDeleter) DeleteBuildSource(_ context.Context, id string) error {
	if r.err != nil {
		return r.err
	}
	r.deleted = append(r.deleted, id)
	return nil
}

// TestDeleteIfEmptyAuthorizesChildACLBearingEnvsBeforeOccupancy (w31/493):
// DeleteIfEmpty must run child environments' ACL-bearing Admin gate ahead of
// OccupiedEnvironment (PROJECT_NOT_EMPTY) and ahead of default sandbox group
// refusal.
func TestDeleteIfEmptyAuthorizesChildACLBearingEnvsBeforeOccupancy(t *testing.T) {
	st := newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	envIdx := &authzAwareEnvIndex{
		occupiedEnvironmentIndex: occupiedEnvironmentIndex{occupied: "evm-1"},
		authErr:                  core.ErrForbidden,
	}
	svc := &Service{
		Base:         &core.Base{Authz: allowChecker{}},
		Store:        st,
		Environments: envIdx,
	}

	if err := svc.DeleteIfEmpty(ctxAs("user-a"), "prj-1"); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("DeleteIfEmpty with denied child ACL env = %v, want 403 ErrForbidden (not 409 PROJECT_NOT_EMPTY)", err)
	}
	if envIdx.authCalls != 1 || envIdx.occupiedCalls != 0 {
		t.Fatalf("authCalls=%d occupiedCalls=%d, want 1 and 0", envIdx.authCalls, envIdx.occupiedCalls)
	}
	if len(envIdx.clearedProjects) != 0 {
		t.Fatalf("refused DeleteIfEmpty cleared members: %v", envIdx.clearedProjects)
	}

	// Once authorized (Admin), occupancy 409 fires normally.
	envIdx.authErr = nil
	var coded *core.CodedError
	if err := svc.DeleteIfEmpty(ctxAs("user-a"), "prj-1"); !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "PROJECT_NOT_EMPTY" {
		t.Fatalf("Admin DeleteIfEmpty on occupied project = %v, want 409 PROJECT_NOT_EMPTY", err)
	}
	if envIdx.occupiedCalls != 1 {
		t.Fatalf("occupiedCalls = %d, want 1", envIdx.occupiedCalls)
	}
}

// TestDeleteProjectEnforcesScopedAPIKeyCascadeGrants (w31/059):
// A projects:read_write-only API key cannot cascade-delete services, Postgres
// databases, Key Value stores, or project-scoped build sources via Delete; it
// fails closed with 403 api_key_permission_denied naming only missing grants
// before ClearMembersForProject or any resource deletion runs. Empty projects
// stay deletable with projects:read_write alone.
func TestDeleteProjectEnforcesScopedAPIKeyCascadeGrants(t *testing.T) {
	type fixture struct {
		st     *buildSourceAwareStore
		svc    *Service
		envIdx *recordingEnvironmentIndex
		svcDel *recordingServiceDeleter
		dsDel  *recordingDatastoreDeleter
		bdsDel *recordingBuildSourceDeleter
	}
	makeFixture := func(withSvc, withPG, withKV, withBDS bool) fixture {
		st := &buildSourceAwareStore{
			fakeProjectStore: newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"}),
			buildSources:     map[string][]string{},
			links:            map[string][]store.App{},
		}
		if withSvc {
			st.services["prj-1"] = []string{"srv-1"}
		}
		if withBDS {
			st.buildSources["prj-1"] = []string{"bds-1"}
		}
		var dbs, kvs *fakeResourceIndex
		if withPG {
			dbs = newFakeResourceIndex("tea-a", projectResource{"dpg-1", "prj-1", ""})
		} else {
			dbs = newFakeResourceIndex("tea-a")
		}
		if withKV {
			kvs = newFakeResourceIndex("tea-a", projectResource{"red-1", "prj-1", ""})
		} else {
			kvs = newFakeResourceIndex("tea-a")
		}
		envIdx := &recordingEnvironmentIndex{}
		svcDel := &recordingServiceDeleter{}
		dsDel := &recordingDatastoreDeleter{}
		bdsDel := &recordingBuildSourceDeleter{}
		svc := &Service{
			Base:               &core.Base{Authz: allowChecker{}},
			Store:              st,
			Databases:          dbs,
			KeyValues:          kvs,
			Environments:       envIdx,
			Services:           svcDel,
			BuildSourceDeleter: bdsDel,
			PostgresDeleter:    dsDel,
			KeyValueDeleter:    dsDel,
		}
		return fixture{st, svc, envIdx, svcDel, dsDel, bdsDel}
	}

	cases := []struct {
		name                             string
		withSvc, withPG, withKV, withBDS bool
		grant                            []string
		wantMissing                      []string
	}{
		{"all four with projects only", true, true, true, true, []string{"projects:read_write"}, []string{string(core.KeyServicesManage), string(core.KeyPostgresManage), string(core.KeyKeyValueManage), string(core.KeyBuildSourcesManage)}},
		{"partial grant missing kv and build_sources", true, true, true, true, []string{"projects:read_write", "services:read_write", "postgres:read_write"}, []string{string(core.KeyKeyValueManage), string(core.KeyBuildSourcesManage)}},
		{"direct service only", true, false, false, false, []string{"projects:read_write"}, []string{string(core.KeyServicesManage)}},
		{"build source only", false, false, false, true, []string{"projects:read_write"}, []string{string(core.KeyBuildSourcesManage)}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := makeFixture(tc.withSvc, tc.withPG, tc.withKV, tc.withBDS)
			f.svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
				return core.KeyGrantFromEntries(tc.grant), nil
			})
			err := f.svc.Delete(apiKeyCtx("key-1"), "prj-1")
			var coded *core.CodedError
			if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
				t.Fatalf("Delete = %v, want 403 %s", err, core.KeyPermissionDeniedCode)
			}
			if got, _ := coded.Params["required"].([]string); !slices.Equal(got, tc.wantMissing) {
				t.Fatalf("required = %v, want %v", got, tc.wantMissing)
			}
			if len(f.envIdx.clearedProjects) != 0 || len(f.svcDel.deleted) != 0 || len(f.dsDel.deleted) != 0 || len(f.bdsDel.deleted) != 0 {
				t.Fatalf("refused delete mutated state: envs=%v svcs=%v ds=%v bds=%v",
					f.envIdx.clearedProjects, f.svcDel.deleted, f.dsDel.deleted, f.bdsDel.deleted)
			}
			if _, err := f.st.GetProject(ctxAs("user-a"), "prj-1"); err != nil {
				t.Fatalf("refused delete removed project: %v", err)
			}
		})
	}

	t.Run("empty project succeeds with projects read_write alone", func(t *testing.T) {
		f := makeFixture(false, false, false, false)
		f.svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"projects:read_write"}), nil
		})
		if err := f.svc.Delete(apiKeyCtx("key-1"), "prj-1"); err != nil {
			t.Fatalf("Delete empty project = %v, want nil", err)
		}
		if _, err := f.st.GetProject(ctxAs("user-a"), "prj-1"); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("project still exists: %v", err)
		}
	})

	t.Run("full matching grants delete every family including build sources", func(t *testing.T) {
		f := makeFixture(true, true, true, true)
		f.svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{
				"projects:read_write", "services:read_write", "postgres:read_write", "key_value:read_write", "build_sources:read_write",
			}), nil
		})
		if err := f.svc.Delete(apiKeyCtx("key-1"), "prj-1"); err != nil {
			t.Fatalf("Delete with full grants = %v, want nil", err)
		}
		if !slices.Equal(f.svcDel.deleted, []string{"srv-1"}) ||
			!slices.Equal(f.dsDel.deleted, []string{"pg:dpg-1", "kv:red-1"}) ||
			!slices.Equal(f.bdsDel.deleted, []string{"bds-1"}) {
			t.Fatalf("deleted svcs=%v ds=%v bds=%v", f.svcDel.deleted, f.dsDel.deleted, f.bdsDel.deleted)
		}
	})

	t.Run("non-default sandbox group requires sandboxes.groups grant and cascades on Delete (w22/044)", func(t *testing.T) {
		f := makeFixture(false, false, false, false)
		cascadeEnv := &sandboxCascadeEnvIndex{
			recordingEnvironmentIndex: f.envIdx,
			sandboxGroups:             []string{"sbg-1"},
		}
		f.svc.Environments = cascadeEnv
		f.svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"projects:read_write"}), nil
		})
		err := f.svc.Delete(apiKeyCtx("key-1"), "prj-1")
		var coded *core.CodedError
		if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Fatalf("Delete project with sandbox group (projects only) = %v, want 403 %s", err, core.KeyPermissionDeniedCode)
		}
		if got, _ := coded.Params["required"].([]string); !slices.Equal(got, []string{string(core.KeySandboxesGroups)}) {
			t.Fatalf("required = %v, want [%s]", got, core.KeySandboxesGroups)
		}
		if len(cascadeEnv.deletedProjects) != 0 {
			t.Fatalf("refused delete ran sandbox-group cascade: %v", cascadeEnv.deletedProjects)
		}

		// With sandboxes:read_write, cascading Delete calls ClearMembersAndDeleteSandboxGroupsForProject.
		f.svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"projects:read_write", "sandboxes:read_write"}), nil
		})
		if err := f.svc.Delete(apiKeyCtx("key-1"), "prj-1"); err != nil {
			t.Fatalf("Delete project with sandbox group and matching grants = %v, want nil", err)
		}
		if !slices.Equal(cascadeEnv.deletedProjects, []string{"prj-1"}) {
			t.Fatalf("deletedProjects = %v, want [prj-1]", cascadeEnv.deletedProjects)
		}
	})
}

type sandboxCascadeEnvIndex struct {
	*recordingEnvironmentIndex
	sandboxGroups   []string
	deletedProjects []string
}

func (s *sandboxCascadeEnvIndex) ProjectSandboxGroups(context.Context, string) ([]string, error) {
	return s.sandboxGroups, nil
}

func (s *sandboxCascadeEnvIndex) ClearMembersAndDeleteSandboxGroupsForProject(_ context.Context, projectID string) error {
	s.deletedProjects = append(s.deletedProjects, projectID)
	return nil
}

// TestDeleteIfEmptyRefusesDirectMembersAndBuildSources (w31/309):
// REST DeleteIfEmpty must refuse with 409 PROJECT_NOT_EMPTY when direct
// project services, direct Postgres/Key Value datastores, or project-scoped
// build sources exist, even when environments are empty.
func TestDeleteIfEmptyRefusesDirectMembersAndBuildSources(t *testing.T) {
	cases := []struct {
		name string
		seed func(st *buildSourceAwareStore, dbs, kvs *fakeResourceIndex)
	}{
		{"direct service", func(st *buildSourceAwareStore, _, _ *fakeResourceIndex) {
			st.services["prj-1"] = []string{"srv-direct"}
		}},
		{"direct postgres", func(_ *buildSourceAwareStore, dbs, _ *fakeResourceIndex) {
			dbs.byWorkspace["tea-a"] = append(dbs.byWorkspace["tea-a"], projectResource{"dpg-direct", "prj-1", ""})
		}},
		{"direct key value", func(_ *buildSourceAwareStore, _, kvs *fakeResourceIndex) {
			kvs.byWorkspace["tea-a"] = append(kvs.byWorkspace["tea-a"], projectResource{"red-direct", "prj-1", ""})
		}},
		{"project-scoped build source", func(st *buildSourceAwareStore, _, _ *fakeResourceIndex) {
			st.buildSources["prj-1"] = []string{"bds-scoped"}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &buildSourceAwareStore{
				fakeProjectStore: newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"}),
				buildSources:     map[string][]string{},
				links:            map[string][]store.App{},
			}
			dbs := newFakeResourceIndex("tea-a")
			kvs := newFakeResourceIndex("tea-a")
			tc.seed(st, dbs, kvs)
			envIdx := &occupiedEnvironmentIndex{}
			svc := &Service{
				Base:         &core.Base{Authz: allowChecker{}},
				Store:        st,
				Databases:    dbs,
				KeyValues:    kvs,
				Environments: envIdx,
			}

			var coded *core.CodedError
			if err := svc.DeleteIfEmpty(ctxAs("user-a"), "prj-1"); !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "PROJECT_NOT_EMPTY" {
				t.Fatalf("DeleteIfEmpty(%s) = %v, want 409 PROJECT_NOT_EMPTY", tc.name, err)
			}
			// Render has no such state, so bex's own words stay (w1/316).
			if !strings.HasPrefix(coded.Error(), "the project still contains ") {
				t.Fatalf("DeleteIfEmpty(%s) says %q, want bex's own words", tc.name, coded.Error())
			}
			if len(envIdx.clearedProjects) != 0 {
				t.Fatalf("refused DeleteIfEmpty cleared members: %v", envIdx.clearedProjects)
			}
			if _, err := st.GetProject(ctxAs("user-a"), "prj-1"); err != nil {
				t.Fatalf("refused DeleteIfEmpty deleted project: %v", err)
			}
		})
	}
}

// TestDeleteProjectBuildSourceCascadeAndExternalLinkPreflight (w31/309):
// Cascading project delete deletes project-scoped build sources after deleting
// project services when only project services (or none) link them, and refuses
// upfront with 409 BUILD_SOURCE_LINKED before mutating anything if an external
// service outside the project still links one.
func TestDeleteProjectBuildSourceCascadeAndExternalLinkPreflight(t *testing.T) {
	t.Run("linked only to in-project service deletes service then build source", func(t *testing.T) {
		st := &buildSourceAwareStore{
			fakeProjectStore: newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"}),
			buildSources:     map[string][]string{"prj-1": {"bds-1"}},
			links:            map[string][]store.App{"bds-1": {{ID: "srv-in"}}},
		}
		st.services["prj-1"] = []string{"srv-in"}
		svcDel := &recordingServiceDeleter{}
		bdsDel := &recordingBuildSourceDeleter{}
		svc := &Service{
			Base:               &core.Base{Authz: allowChecker{}},
			Store:              st,
			Services:           svcDel,
			BuildSourceDeleter: bdsDel,
		}
		if err := svc.Delete(ctxAs("user-a"), "prj-1"); err != nil {
			t.Fatalf("Delete = %v, want nil", err)
		}
		if !slices.Equal(svcDel.deleted, []string{"srv-in"}) || !slices.Equal(bdsDel.deleted, []string{"bds-1"}) {
			t.Fatalf("deleted svcs=%v bds=%v, want [srv-in] and [bds-1]", svcDel.deleted, bdsDel.deleted)
		}
		if _, err := st.GetProject(ctxAs("user-a"), "prj-1"); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("project still exists: %v", err)
		}
	})

	t.Run("external service link refuses upfront before any write", func(t *testing.T) {
		st := &buildSourceAwareStore{
			fakeProjectStore: newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"}),
			buildSources:     map[string][]string{"prj-1": {"bds-1"}},
			links:            map[string][]store.App{"bds-1": {{ID: "srv-in"}, {ID: "srv-external"}}},
		}
		st.services["prj-1"] = []string{"srv-in"}
		envIdx := &recordingEnvironmentIndex{}
		svcDel := &recordingServiceDeleter{}
		bdsDel := &recordingBuildSourceDeleter{}
		svc := &Service{
			Base:               &core.Base{Authz: allowChecker{}},
			Store:              st,
			Environments:       envIdx,
			Services:           svcDel,
			BuildSourceDeleter: bdsDel,
		}
		var coded *core.CodedError
		if err := svc.Delete(ctxAs("user-a"), "prj-1"); !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "BUILD_SOURCE_LINKED" {
			t.Fatalf("Delete with externally linked build source = %v, want 409 BUILD_SOURCE_LINKED", err)
		}
		if len(envIdx.clearedProjects) != 0 || len(svcDel.deleted) != 0 || len(bdsDel.deleted) != 0 {
			t.Fatalf("refused delete mutated state: envs=%v svcs=%v bds=%v", envIdx.clearedProjects, svcDel.deleted, bdsDel.deleted)
		}
		if _, err := st.GetProject(ctxAs("user-a"), "prj-1"); err != nil {
			t.Fatalf("refused delete removed project: %v", err)
		}
	})

	t.Run("store race ErrProjectHasBuildSources maps to PROJECT_NOT_EMPTY", func(t *testing.T) {
		st := &buildSourceAwareStore{
			fakeProjectStore:   newFakeProjectStore(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"}),
			errHasBuildSources: true,
		}
		svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}
		var coded *core.CodedError
		if err := svc.Delete(ctxAs("user-a"), "prj-1"); !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "PROJECT_NOT_EMPTY" {
			t.Fatalf("Delete with store race = %v, want 409 PROJECT_NOT_EMPTY", err)
		}
	})
}
