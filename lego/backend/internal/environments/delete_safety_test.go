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
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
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

// TestDeleteProtectedAdminRefusalPrecedesAll409Checks (w31/488, w31/493):
// A non-Admin Developer targeting a protected environment, whatever else it
// sets, must receive 403 FORBIDDEN (with a denied
// can_manage audit row and zero allowed rows) ahead of LAST_ENVIRONMENT,
// ENVIRONMENT_NOT_EMPTY, and default_sandbox_group_not_deletable. An Admin
// keeps Render's 409 precedence (LAST_ENVIRONMENT -> ENVIRONMENT_NOT_EMPTY ->
// default_sandbox_group_not_deletable).
func TestDeleteProtectedAdminRefusalPrecedesAll409Checks(t *testing.T) {
	aclCases := []struct {
		name string
		req  CreateEnvironmentRequest
	}{
		{name: "protected", req: CreateEnvironmentRequest{ProtectedStatus: ProtectedStatusProtected}},
		{name: "protected and isolated", req: CreateEnvironmentRequest{ProtectedStatus: ProtectedStatusProtected, NetworkIsolationEnabled: true}},
		{name: "protected with an ip allowlist", req: CreateEnvironmentRequest{ProtectedStatus: ProtectedStatusProtected, IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}}},
	}
	for _, tc := range aclCases {
		t.Run(tc.name, func(t *testing.T) {
			st := newFakeStore()
			st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
			admin, _ := newServiceWithClient(st, sampleApp("web"))
			groups := &fakeSandboxGroupIndex{}
			admin.SandboxGroups = groups

			ctx := ctxAs("user-a")
			req := tc.req
			req.ProjectID, req.Name = "prj-1", "prod"
			prod, err := admin.CreateWithACL(ctx, req)
			if err != nil {
				t.Fatalf("admin CreateWithACL: %v", err)
			}
			if _, err := admin.SetServices(ctx, prod.ID, []string{"web"}); err != nil {
				t.Fatalf("admin SetServices: %v", err)
			}
			defGroup := groups.add("tea-a")
			if _, err := admin.ChangeResources(ctx, prod.ID, []string{defGroup}, true); err != nil {
				t.Fatalf("admin ChangeResources(sandbox group): %v", err)
			}
			groups.setDefault(defGroup) // made the default after its placement, as before round 14 (w2/m1156)

			sink := &recordingSink{}
			dev := &Service{
				Base:          &core.Base{Authz: developerChecker{}, Audit: sink},
				Store:         st,
				SandboxGroups: groups,
			}

			assertForbiddenWithDeniedAudit := func(what string, err error) {
				t.Helper()
				if !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("%s = %v, want 403 ErrForbidden (never 409)", what, err)
				}
				var denied, allowed int
				for _, ev := range sink.events {
					switch ev.Outcome {
					case core.AuditDenied:
						if ev.Relation == core.RelCanManage {
							denied++
						}
					case core.AuditAllowed:
						allowed++
					}
				}
				if denied != 1 || allowed != 0 {
					t.Fatalf("%s audit = %+v, want 1 denied can_manage row and 0 allowed rows", what, sink.events)
				}
				sink.events = nil
			}

			// 1. Sole environment (LAST_ENVIRONMENT would otherwise fire):
			assertForbiddenWithDeniedAudit("Developer Delete of sole ACL env", dev.Delete(ctx, prod.ID))
			assertForbiddenWithDeniedAudit("Developer DeleteIfEmpty of sole ACL env", dev.DeleteIfEmpty(ctx, prod.ID))

			// Admin on the same sole occupied environment still hits LAST_ENVIRONMENT first.
			requireLastEnvironment(t, "Admin Delete of sole ACL env", admin.Delete(ctx, prod.ID))
			requireLastEnvironment(t, "Admin DeleteIfEmpty of sole ACL env", admin.DeleteIfEmpty(ctx, prod.ID))

			// 2. Add sibling so LAST_ENVIRONMENT clears; prod is still occupied + holds default sandbox group.
			if _, err := admin.Create(ctx, "prj-1", "staging"); err != nil {
				t.Fatal(err)
			}
			assertForbiddenWithDeniedAudit("Developer DeleteIfEmpty of occupied ACL env", dev.DeleteIfEmpty(ctx, prod.ID))
			assertForbiddenWithDeniedAudit("Developer Delete of ACL env holding default sandbox group", dev.Delete(ctx, prod.ID))

			// Admin DeleteIfEmpty hits ENVIRONMENT_NOT_EMPTY ahead of default_sandbox_group_not_deletable.
			var coded *core.CodedError
			if err := admin.DeleteIfEmpty(ctx, prod.ID); !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != codeEnvironmentNotEmpty {
				t.Fatalf("Admin DeleteIfEmpty of occupied ACL env = %v, want 409 %s", err, codeEnvironmentNotEmpty)
			}

			// 3. Remove service so only the default sandbox group remains.
			if _, err := admin.SetServices(ctx, prod.ID, nil); err != nil {
				t.Fatal(err)
			}
			assertForbiddenWithDeniedAudit("Developer DeleteIfEmpty of ACL env holding default sandbox group", dev.DeleteIfEmpty(ctx, prod.ID))
			assertForbiddenWithDeniedAudit("Developer Delete of empty ACL env holding default sandbox group", dev.Delete(ctx, prod.ID))

			// Admin now hits default_sandbox_group_not_deletable on cascading Delete,
			// and ENVIRONMENT_NOT_EMPTY on REST DeleteIfEmpty (sandbox groups occupy
			// an environment on REST, w22/044).
			var c *core.CodedError
			if err := admin.Delete(ctx, prod.ID); !errors.Is(err, core.ErrConflict) || !errors.As(err, &c) || c.Code != core.DefaultSandboxGroupNotDeletableCode {
				t.Fatalf("Admin Delete of ACL env holding default sandbox group = %v, want 409 %s", err, core.DefaultSandboxGroupNotDeletableCode)
			}
			c = nil
			if err := admin.DeleteIfEmpty(ctx, prod.ID); !errors.Is(err, core.ErrConflict) || !errors.As(err, &c) || c.Code != codeEnvironmentNotEmpty {
				t.Fatalf("Admin DeleteIfEmpty of ACL env holding default sandbox group = %v, want 409 %s", err, codeEnvironmentNotEmpty)
			}

			// 4. ProjectMemberClearer.AuthorizeProjectEnvironmentDeletes refuses Developer with denied audit row.
			devClearer := &ProjectMemberClearer{Service: dev}
			assertForbiddenWithDeniedAudit("Developer AuthorizeProjectEnvironmentDeletes", devClearer.AuthorizeProjectEnvironmentDeletes(ctx, "projects.DeleteIfEmpty", "prj-1"))
		})
	}
}

type recordingDatastoreDeleter struct {
	deleted []string
}

func (r *recordingDatastoreDeleter) DeletePostgres(_ context.Context, name string) error {
	r.deleted = append(r.deleted, "pg:"+name)
	return nil
}

func (r *recordingDatastoreDeleter) DeleteKeyValue(_ context.Context, name string) error {
	r.deleted = append(r.deleted, "kv:"+name)
	return nil
}

// TestDeleteEnvironmentEnforcesScopedAPIKeyCascadeGrants (w31/059):
// A projects:read_write-only API key cannot cascade-delete services, Postgres
// databases, or Key Value stores via Delete; it fails closed with 403
// api_key_permission_denied naming only the missing resource-family actions
// before detaching env groups or deleting any resource. Empty environments
// (including ones holding only env groups) remain deletable with projects:
// read_write alone.
func TestDeleteEnvironmentEnforcesScopedAPIKeyCascadeGrants(t *testing.T) {
	setup := func(t *testing.T, withSvc, withPG, withKV, withEG bool) (*fakeStore, *Service, string, *recordingServiceDeleter, *recordingDatastoreDeleter, *fakeEnvGroupIndex) {
		t.Helper()
		st := newFakeStore()
		st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
		st.addSibling("prj-1")
		svc, _ := newServiceWithClient(st, sampleApp("web"))
		svcDel := &recordingServiceDeleter{}
		dsDel := &recordingDatastoreDeleter{}
		dbs := newDatabaseIndex()
		kvs := newKeyValueIndex()
		egs := &fakeEnvGroupIndex{}
		svc.Services = svcDel
		svc.Databases = dbs
		svc.KeyValues = kvs
		svc.PostgresDeleter = dsDel
		svc.KeyValueDeleter = dsDel
		svc.EnvGroups = egs

		e, err := svc.Create(ctxAs("user-a"), "prj-1", "staging")
		if err != nil {
			t.Fatal(err)
		}
		if withSvc {
			if _, err := svc.SetServices(ctxAs("user-a"), e.ID, []string{"web"}); err != nil {
				t.Fatal(err)
			}
		}
		if withPG {
			dbs.add(postgres.PostgresView{ID: "dpg-1", OwnerID: "tea-a", ProjectID: "prj-1", EnvironmentID: e.ID})
		}
		if withKV {
			kvs.add(keyvalue.KeyValueView{ID: "red-1", OwnerID: "tea-a", ProjectID: "prj-1", EnvironmentID: e.ID})
		}
		if withEG {
			egs.groups = append(egs.groups, envgroups.EnvGroupView{ID: "evg-1", OwnerID: "tea-a", EnvironmentID: id.EnvironmentStorageID(e.ID)})
		}
		return st, svc, e.ID, svcDel, dsDel, egs
	}

	deniedCases := []struct {
		name                    string
		withSvc, withPG, withKV bool
		grant                   []string
		wantMissing             []string
	}{
		{"service only", true, false, false, []string{"projects:read_write"}, []string{string(core.KeyServicesManage)}},
		{"postgres only", false, true, false, []string{"projects:read_write"}, []string{string(core.KeyPostgresManage)}},
		{"keyvalue only", false, false, true, []string{"projects:read_write"}, []string{string(core.KeyKeyValueManage)}},
		{"all three with projects only", true, true, true, []string{"projects:read_write"}, []string{string(core.KeyServicesManage), string(core.KeyPostgresManage), string(core.KeyKeyValueManage)}},
		{"partial grant missing postgres and kv", true, true, true, []string{"projects:read_write", "services:read_write"}, []string{string(core.KeyPostgresManage), string(core.KeyKeyValueManage)}},
	}

	for _, tc := range deniedCases {
		t.Run(tc.name, func(t *testing.T) {
			st, svc, envID, svcDel, dsDel, egs := setup(t, tc.withSvc, tc.withPG, tc.withKV, true)
			svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
				return core.KeyGrantFromEntries(tc.grant), nil
			})
			err := svc.Delete(apiKeyCtx("key-1"), envID)
			var coded *core.CodedError
			if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
				t.Fatalf("Delete = %v, want 403 %s", err, core.KeyPermissionDeniedCode)
			}
			if got, _ := coded.Params["required"].([]string); !slices.Equal(got, tc.wantMissing) {
				t.Fatalf("required = %v, want %v", got, tc.wantMissing)
			}
			if len(svcDel.deleted) != 0 || len(dsDel.deleted) != 0 {
				t.Fatalf("refused delete mutated resources: services=%v datastores=%v", svcDel.deleted, dsDel.deleted)
			}
			if egs.groups[0].EnvironmentID != id.EnvironmentStorageID(envID) {
				t.Fatalf("refused delete detached env group: got %q, want %q", egs.groups[0].EnvironmentID, id.EnvironmentStorageID(envID))
			}
			if _, err := st.GetEnvironment(ctxAs("user-a"), envID); err != nil {
				t.Fatalf("refused delete removed environment: %v", err)
			}
		})
	}

	t.Run("empty or env-group-only environment succeeds with projects read_write alone", func(t *testing.T) {
		st, svc, envID, svcDel, dsDel, egs := setup(t, false, false, false, true)
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"projects:read_write"}), nil
		})
		if err := svc.Delete(apiKeyCtx("key-1"), envID); err != nil {
			t.Fatalf("Delete empty/env-group-only env with projects:read_write = %v, want nil", err)
		}
		if len(svcDel.deleted) != 0 || len(dsDel.deleted) != 0 {
			t.Fatalf("unexpected resource deletions: services=%v datastores=%v", svcDel.deleted, dsDel.deleted)
		}
		if egs.groups[0].EnvironmentID != "" {
			t.Fatalf("env group was not detached: %q", egs.groups[0].EnvironmentID)
		}
		if _, err := st.GetEnvironment(ctxAs("user-a"), envID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("environment still exists: %v", err)
		}
	})

	t.Run("matching resource grants succeed and delete all members", func(t *testing.T) {
		st, svc, envID, svcDel, dsDel, _ := setup(t, true, true, true, true)
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"projects:read_write", "services:read_write", "postgres:read_write", "key_value:read_write"}), nil
		})
		if err := svc.Delete(apiKeyCtx("key-1"), envID); err != nil {
			t.Fatalf("Delete with full matching grants = %v, want nil", err)
		}
		if !slices.Equal(svcDel.deleted, []string{"web"}) || !slices.Equal(dsDel.deleted, []string{"pg:dpg-1", "kv:red-1"}) {
			t.Fatalf("deleted services=%v datastores=%v", svcDel.deleted, dsDel.deleted)
		}
		if _, err := st.GetEnvironment(ctxAs("user-a"), envID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("environment still exists: %v", err)
		}
	})

	t.Run("non-default sandbox group requires sandboxes.groups grant before deleting siblings (w22/044)", func(t *testing.T) {
		st, svc, envID, _, dsDel, egs := setup(t, false, true, false, true)
		groups := &fakeSandboxGroupIndex{}
		def := groups.add("tea-a")
		groups.setDefault(def)
		other := groups.add("tea-a")
		svc.SandboxGroups = groups
		sbgDel := &recordingSandboxGroupDeleter{groups: groups}
		svc.SandboxGroupDeleter = sbgDel
		if _, err := svc.ChangeResources(ctxAs("user-a"), envID, []string{other}, true); err != nil {
			t.Fatal(err)
		}

		// projects:read_write + postgres:read_write (missing sandboxes.groups)
		// must fail preflight with 403 api_key_permission_denied BEFORE deleting
		// the Postgres database or detaching the env group.
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"projects:read_write", "postgres:read_write"}), nil
		})
		err := svc.Delete(apiKeyCtx("key-1"), envID)
		var coded *core.CodedError
		if !errors.Is(err, core.ErrForbidden) || !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
			t.Fatalf("Delete env with sandbox group (missing sandboxes.groups) = %v, want 403 %s", err, core.KeyPermissionDeniedCode)
		}
		if got, _ := coded.Params["required"].([]string); !slices.Equal(got, []string{string(core.KeySandboxesGroups)}) {
			t.Fatalf("required = %v, want [%s]", got, core.KeySandboxesGroups)
		}
		if len(dsDel.deleted) != 0 || len(sbgDel.deleted) != 0 || egs.groups[0].EnvironmentID != id.EnvironmentStorageID(envID) {
			t.Fatalf("refused delete mutated state: datastores=%v sandboxGroups=%v envGroup=%q", dsDel.deleted, sbgDel.deleted, egs.groups[0].EnvironmentID)
		}

		// Adding sandboxes:read_write lets the cascade delete Postgres, the sandbox group, and the environment.
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrantFromEntries([]string{"projects:read_write", "postgres:read_write", "sandboxes:read_write"}), nil
		})
		if err := svc.Delete(apiKeyCtx("key-1"), envID); err != nil {
			t.Fatalf("Delete env with sandbox group and matching grants = %v, want nil", err)
		}
		if !slices.Equal(dsDel.deleted, []string{"pg:dpg-1"}) || !slices.Equal(sbgDel.deleted, []string{other}) {
			t.Fatalf("deleted datastores=%v sandboxGroups=%v, want [pg:dpg-1] [%s]", dsDel.deleted, sbgDel.deleted, other)
		}
		if _, err := st.GetEnvironment(ctxAs("user-a"), envID); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("environment still exists: %v", err)
		}
	})

	t.Run("unreadable key grant fails closed before deleting", func(t *testing.T) {
		_, svc, envID, svcDel, dsDel, _ := setup(t, true, false, false, false)
		svc.KeyGrants = keyGrantsFunc(func(context.Context, string) (core.KeyGrant, error) {
			return core.KeyGrant{}, errors.New("grant store down")
		})
		if err := svc.Delete(apiKeyCtx("key-1"), envID); !errors.Is(err, core.ErrAuthzUnavailable) {
			t.Fatalf("Delete with unreadable grant = %v, want ErrAuthzUnavailable", err)
		}
		if len(svcDel.deleted) != 0 || len(dsDel.deleted) != 0 {
			t.Fatalf("unreadable grant deleted resources: services=%v datastores=%v", svcDel.deleted, dsDel.deleted)
		}
	})
}
