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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/envgroups"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/keyvalue"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// staleManageChecker simulates a recently demoted Admin inside OpenFGA's
// PositiveTTL window: cached Check still allows can_manage, while uncached
// CheckFresh refuses can_manage.
type staleManageChecker struct{}

func (staleManageChecker) Check(_ context.Context, _, _, _ string) (bool, error) {
	return true, nil
}

func (staleManageChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != core.RelCanManage, nil
}

func thirdPartyOAuthWriteCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject:         "user-a",
		Method:          "oauth2",
		Human:           true,
		ClientID:        "third-party-app",
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
}

func platformOAuthWriteCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject:         "user-a",
		Method:          "oauth2",
		Human:           true,
		ClientID:        "bex-cli",
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
}

func attributedAPIKeyCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject:  "key-admin-1",
		Method:   core.MethodOAuth2,
		ClientID: "key-admin-1",
	})
}

func unattributedAPIKeyCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{
		Subject:  "key-legacy-1",
		Method:   core.MethodOAuth2,
		ClientID: "key-legacy-1",
	})
}

// w34-routine/233: Create, CreateWithACL, Update, and SetACL check target
// existence before validating payload fields, returning 404 NOT_FOUND instead
// of 400 bad_request for nonexistent project/environment IDs.
func TestEnvironmentMutationsCheckExistenceBeforeValidation(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-real", TenantID: "tea-a", Name: "real"})
	env := store.Environment{
		ID:              "env-real",
		ProjectID:       "prj-real",
		TenantID:        "tea-a",
		Name:            "staging",
		ProtectedStatus: ProtectedStatusUnprotected,
	}
	st.envs[env.ID] = env
	svc := newService(st)
	ctx := ctxAs("user-a")

	t.Run("Create nonexistent project + blank name returns 404", func(t *testing.T) {
		if _, err := svc.Create(ctx, "prj-00000000000000000000", ""); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("Create(missing, blank) = %v, want ErrNotFound", err)
		}
		if _, err := svc.Create(ctx, "prj-real", ""); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Create(real, blank) = %v, want ErrBadRequest", err)
		}
	})

	t.Run("CreateWithACL nonexistent project + invalid fields returns 404", func(t *testing.T) {
		if _, err := svc.CreateWithACL(ctx, CreateEnvironmentRequest{
			ProjectID:       "prj-00000000000000000000",
			Name:            "",
			ProtectedStatus: "bogus",
		}); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("CreateWithACL(missing, invalid) = %v, want ErrNotFound", err)
		}
		if _, err := svc.CreateWithACL(ctx, CreateEnvironmentRequest{
			ProjectID:       "prj-real",
			Name:            "ok",
			ProtectedStatus: "bogus",
		}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("CreateWithACL(real, bogus) = %v, want ErrBadRequest", err)
		}
	})

	t.Run("Update nonexistent environment + empty/blank patch returns 404", func(t *testing.T) {
		if _, err := svc.Update(ctx, "evm-00000000000000000000", EnvironmentPatch{}); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("Update(missing, empty) = %v, want ErrNotFound", err)
		}
		blank := ""
		if _, err := svc.Update(ctx, "evm-00000000000000000000", EnvironmentPatch{Name: &blank}); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("Update(missing, blank name) = %v, want ErrNotFound", err)
		}
		if _, err := svc.Update(ctx, "env-real", EnvironmentPatch{}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Update(real, empty) = %v, want ErrBadRequest", err)
		}
		if _, err := svc.Update(ctx, "env-real", EnvironmentPatch{Name: &blank}); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("Update(real, blank name) = %v, want ErrBadRequest", err)
		}
	})

	t.Run("SetACL nonexistent environment + bogus status returns 404", func(t *testing.T) {
		if _, err := svc.SetACL(ctx, "evm-00000000000000000000", "bogus", false, nil); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("SetACL(missing, bogus) = %v, want ErrNotFound", err)
		}
		if _, err := svc.SetACL(ctx, "env-real", "bogus", false, nil); !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("SetACL(real, bogus) = %v, want ErrBadRequest", err)
		}
	})
}

// w34-routine/234: CreateWithACL of a protected environment, and Update, SetACL
// and Delete of one, must use uncached AuthorizeFreshOn so a recently demoted
// Admin cannot unprotect or destroy an environment within OpenFGA's positive
// cache window.
func TestEnvironmentACLMutationsUseAuthorizeFreshOn(t *testing.T) {
	setup := func() (*Service, *fakeStore) {
		st := newFakeStore()
		st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "app"})
		st.envs["env-prod"] = store.Environment{
			ID:              "env-prod",
			ProjectID:       "prj-1",
			TenantID:        "tea-a",
			Name:            "production",
			ProtectedStatus: ProtectedStatusProtected,
		}
		st.envs["env-dev"] = store.Environment{
			ID:              "env-dev",
			ProjectID:       "prj-1",
			TenantID:        "tea-a",
			Name:            "dev",
			ProtectedStatus: ProtectedStatusUnprotected,
		}
		svc := newService(st)
		svc.Authz = staleManageChecker{}
		return svc, st
	}

	t.Run("SetACL refused", func(t *testing.T) {
		svc, st := setup()
		if _, err := svc.SetACL(ctxAs("user-a"), "env-prod", ProtectedStatusUnprotected, false, core.DefaultEnvironmentAllowList()); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("SetACL with stale manage = %v, want ErrForbidden", err)
		}
		if st.envs["env-prod"].ProtectedStatus != ProtectedStatusProtected {
			t.Fatal("refused SetACL mutated protectedStatus")
		}
	})

	t.Run("Update of a protected one refused", func(t *testing.T) {
		svc, st := setup()
		unprot := ProtectedStatusUnprotected
		if _, err := svc.Update(ctxAs("user-a"), "env-prod", EnvironmentPatch{ProtectedStatus: &unprot}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("Update(unprotect) with stale manage = %v, want ErrForbidden", err)
		}
		if st.envs["env-prod"].ProtectedStatus != ProtectedStatusProtected {
			t.Fatal("refused Update mutated protectedStatus")
		}
	})

	t.Run("CreateWithACL protected refused", func(t *testing.T) {
		svc, st := setup()
		if _, err := svc.CreateWithACL(ctxAs("user-a"), CreateEnvironmentRequest{
			ProjectID:       "prj-1",
			Name:            "sec",
			ProtectedStatus: ProtectedStatusProtected,
		}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("CreateWithACL(protected) with stale manage = %v, want ErrForbidden", err)
		}
		if len(st.envs) != 2 {
			t.Fatalf("refused CreateWithACL created row: %d envs", len(st.envs))
		}
	})

	t.Run("Delete of a protected one refused", func(t *testing.T) {
		svc, st := setup()
		if err := svc.Delete(ctxAs("user-a"), "env-prod"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("Delete(protected) with stale manage = %v, want ErrForbidden", err)
		}
		if _, ok := st.envs["env-prod"]; !ok {
			t.Fatal("refused Delete removed env-prod")
		}
	})
}

// aclCredential is a caller whose person is a workspace Admin, and whether its
// credential's class may change an environment's access settings (w31/276).
type aclCredential struct {
	name      string
	ctx       context.Context
	wantAllow bool
}

func aclCredentials() []aclCredential {
	return []aclCredential{
		{"third-party OAuth bex.write", thirdPartyOAuthWriteCtx(), false},
		{"unattributed API key", unattributedAPIKeyCtx(), false},
		{"human session", ctxAs("user-a"), true},
		{"first-party platform OAuth", platformOAuthWriteCtx(), true},
		{"attributed Admin API key", attributedAPIKeyCtx(), true},
	}
}

// admitACLCredentials makes svc know the clients and keys aclCredentials names.
func admitACLCredentials(svc *Service) {
	svc.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	svc.KeyCreators = coretest.KeyCreators{"key-admin-1": "user-a"}
}

// check asserts err is what c's credential class answers: nothing for an
// allowed one, else the class's own refusal, which says what the caller can do
// instead, and never the one that tells an Admin only Admins may.
func (c aclCredential) check(t *testing.T, svc *Service, what string, err error) {
	t.Helper()
	if c.wantAllow {
		if err != nil {
			t.Fatalf("%s = %v, want allowed", what, err)
		}
		return
	}
	if want := svc.AuthorizeExportClass(c.ctx); want == nil || !errors.Is(err, want) {
		t.Fatalf("%s = %v, want the credential class's refusal %v", what, err, want)
	}
}

// w31/276: writes over an environment that restricts access (SetACL, an Update
// or CreateWithACL that restricts it, and its Delete), whatever role they ask
// (w6/m1175), enforce
// AuthorizeExportClass, blocking delegated third-party OAuth 2.1 bex.write
// tokens and unattributed legacy API keys while admitting direct human
// sessions, first-party platform OAuth clients, and attributed Admin API keys,
// and leaving plain non-ACL mutations open. Renaming a protected environment,
// creating in one, and taking a resource out of one that restricts access ask
// the same.
func TestEnvironmentACLMutationsEnforceAuthorizeExportClass(t *testing.T) {
	setup := func() (*Service, *fakeStore) {
		st := newFakeStore()
		st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "app"})
		st.envs["env-prod"] = store.Environment{
			ID:              "env-prod",
			ProjectID:       "prj-1",
			TenantID:        "tea-a",
			Name:            "production",
			ProtectedStatus: ProtectedStatusProtected,
		}
		st.envs["env-dev"] = store.Environment{
			ID:              "env-dev",
			ProjectID:       "prj-1",
			TenantID:        "tea-a",
			Name:            "dev",
			ProtectedStatus: ProtectedStatusUnprotected,
		}
		svc := newService(st)
		admitACLCredentials(svc)
		return svc, st
	}

	for _, cred := range aclCredentials() {
		for verb, rename := range map[string]func(*Service, string) (EnvironmentView, error){
			"Rename": func(svc *Service, name string) (EnvironmentView, error) {
				return svc.Rename(cred.ctx, "env-prod", name)
			},
			"UpdateName": func(svc *Service, name string) (EnvironmentView, error) {
				return svc.Update(cred.ctx, "env-prod", EnvironmentPatch{Name: &name})
			},
		} {
			t.Run(verb+"/"+cred.name, func(t *testing.T) {
				svc, st := setup()
				_, err := rename(svc, "live")
				cred.check(t, svc, verb+"(protected)", err)
				if got := st.envs["env-prod"].Name; (got == "live") != cred.wantAllow {
					t.Fatalf("after %s the protected environment is named %q", verb, got)
				}
			})
		}

		for setting, prod := range map[string]store.Environment{
			"protected":    {ProtectedStatus: ProtectedStatusProtected, IPAllowList: core.DefaultEnvironmentAllowList()},
			"isolated":     {ProtectedStatus: ProtectedStatusUnprotected, NetworkIsolationEnabled: true, IPAllowList: core.DefaultEnvironmentAllowList()},
			"allow-listed": {ProtectedStatus: ProtectedStatusUnprotected, IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}},
		} {
			for kind, prefix := range map[string]id.Kind{
				"service": id.Service, "Postgres": id.Postgres, "Key Value": id.KeyValue, "env group": id.EnvGroup, "sandbox group": id.SandboxGroup,
			} {
				t.Run("MoveOut/"+setting+"/"+kind+"/"+cred.name, func(t *testing.T) {
					m := newMembersFixture(t, prod)
					member := m.members[prefix]
					_, err := m.svc.ChangeResources(cred.ctx, m.staging, []string{member}, true)
					cred.check(t, m.svc, "moving a "+kind+" out", err)
					want := m.prod
					if cred.wantAllow {
						want = m.staging
					}
					if got := m.environmentOf(t, member); got != want {
						t.Fatalf("the %s is in %q, want %q", kind, got, want)
					}
				})
			}
			// The guard projects, env groups and Blueprints take a resource
			// out through.
			t.Run("ExitGuard/"+setting+"/"+cred.name, func(t *testing.T) {
				m := newMembersFixture(t, prod)
				exit, err := ExitGuards(m.svc).Load(cred.ctx, "tea-a")
				if err != nil {
					t.Fatal(err)
				}
				if err := exit(m.staging); err != nil {
					t.Fatalf("leaving a bare environment = %v, want allowed", err)
				}
				cred.check(t, m.svc, "leaving the environment", exit(m.prod))
			})
		}

		t.Run("CreateIn/"+cred.name, func(t *testing.T) {
			svc, _ := setup()
			_, err := core.ResolveEnvironmentForCreate(cred.ctx, NewCreateResolver(svc), "env-prod", "tea-a")
			cred.check(t, svc, "creating in a protected environment", err)
			if _, err := core.ResolveEnvironmentForCreate(cred.ctx, NewCreateResolver(svc), "env-dev", "tea-a"); err != nil {
				t.Fatalf("creating in an unprotected environment = %v, want allowed", err)
			}
		})

		t.Run("SetACL/"+cred.name, func(t *testing.T) {
			svc, st := setup()
			_, err := svc.SetACL(cred.ctx, "env-prod", ProtectedStatusUnprotected, false, core.DefaultEnvironmentAllowList())
			if cred.wantAllow && err != nil {
				t.Fatalf("SetACL = %v, want allowed", err)
			}
			if !cred.wantAllow {
				if !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("SetACL = %v, want ErrForbidden", err)
				}
				if st.envs["env-prod"].ProtectedStatus != ProtectedStatusProtected {
					t.Fatal("refused SetACL mutated protectedStatus")
				}
			}
		})

		t.Run("UpdateACL/"+cred.name, func(t *testing.T) {
			svc, st := setup()
			unprot := ProtectedStatusUnprotected
			_, err := svc.Update(cred.ctx, "env-prod", EnvironmentPatch{ProtectedStatus: &unprot})
			if cred.wantAllow && err != nil {
				t.Fatalf("Update(ACL) = %v, want allowed", err)
			}
			if !cred.wantAllow {
				if !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("Update(ACL) = %v, want ErrForbidden", err)
				}
				if st.envs["env-prod"].ProtectedStatus != ProtectedStatusProtected {
					t.Fatal("refused Update mutated protectedStatus")
				}
			}
		})

		t.Run("CreateWithACL/"+cred.name, func(t *testing.T) {
			svc, st := setup()
			_, err := svc.CreateWithACL(cred.ctx, CreateEnvironmentRequest{
				ProjectID:       "prj-1",
				Name:            "sec",
				ProtectedStatus: ProtectedStatusProtected,
			})
			if cred.wantAllow && err != nil {
				t.Fatalf("CreateWithACL(protected) = %v, want allowed", err)
			}
			if !cred.wantAllow {
				if !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("CreateWithACL(protected) = %v, want ErrForbidden", err)
				}
				if len(st.envs) != 2 {
					t.Fatalf("refused CreateWithACL created row: %d envs", len(st.envs))
				}
			}
		})

		t.Run("DeleteACL/"+cred.name, func(t *testing.T) {
			svc, st := setup()
			err := svc.Delete(cred.ctx, "env-prod")
			if cred.wantAllow && err != nil {
				t.Fatalf("Delete(protected) = %v, want allowed", err)
			}
			if !cred.wantAllow {
				if !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("Delete(protected) = %v, want ErrForbidden", err)
				}
				if _, ok := st.envs["env-prod"]; !ok {
					t.Fatal("refused Delete removed env-prod")
				}
			}
		})
	}

	// Plain non-ACL operations stay open to delegated third-party OAuth bex.write.
	t.Run("plain non-ACL mutations stay allowed for delegated bex.write", func(t *testing.T) {
		svc, _ := setup()
		oauthCtx := thirdPartyOAuthWriteCtx()
		created, err := svc.CreateWithACL(oauthCtx, CreateEnvironmentRequest{
			ProjectID:               "prj-1",
			Name:                    "qa",
			ProtectedStatus:         ProtectedStatusUnprotected,
			NetworkIsolationEnabled: false,
			IPAllowList:             core.DefaultEnvironmentAllowList(),
		})
		if err != nil {
			t.Fatalf("CreateWithACL(defaults) = %v, want allowed", err)
		}
		newName := "qa-renamed"
		unprot := ProtectedStatusUnprotected
		if _, err := svc.Update(oauthCtx, created.ID, EnvironmentPatch{Name: &newName, ProtectedStatus: &unprot}); err != nil {
			t.Fatalf("Update(rename+defaults on unprotected) = %v, want allowed", err)
		}
		if err := svc.Delete(oauthCtx, created.ID); err != nil {
			t.Fatalf("Delete(unprotected) = %v, want allowed", err)
		}
	})
}

// membersFixture is a workspace whose environment prod has access settings and
// holds one member of each kind, beside a bare staging.
type membersFixture struct {
	svc           *Service
	st            *fakeStore
	dbs           *fakeDatabaseIndex
	kvs           *fakeKeyValueIndex
	groups        *fakeEnvGroupIndex
	sandboxGroups *fakeSandboxGroupIndex
	prod, staging string
	members       map[id.Kind]string
}

func newMembersFixture(t *testing.T, prod store.Environment) membersFixture {
	t.Helper()
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "app"})
	storageID := func() string { return id.EnvironmentStorageID(id.New(id.Environment)) }
	prod.ID, prod.ProjectID, prod.TenantID, prod.Name = storageID(), "prj-1", "tea-a", "production"
	staging := store.Environment{ID: storageID(), ProjectID: "prj-1", TenantID: "tea-a", Name: "staging",
		ProtectedStatus: ProtectedStatusUnprotected, IPAllowList: core.DefaultEnvironmentAllowList()}
	st.envs[prod.ID], st.envs[staging.ID] = prod, staging

	m := membersFixture{st: st, dbs: newDatabaseIndex(), kvs: newKeyValueIndex(), sandboxGroups: &fakeSandboxGroupIndex{},
		prod: id.EnvironmentPublicID(prod.ID), staging: id.EnvironmentPublicID(staging.ID)}
	m.members = map[id.Kind]string{
		id.Service: id.New(id.Service), id.Postgres: id.New(id.Postgres), id.KeyValue: id.New(id.KeyValue),
		id.EnvGroup: id.New(id.EnvGroup), id.SandboxGroup: m.sandboxGroups.add("tea-a"),
	}
	m.dbs.add(postgres.PostgresView{ID: m.members[id.Postgres], OwnerID: "tea-a"})
	m.kvs.add(keyvalue.KeyValueView{ID: m.members[id.KeyValue], OwnerID: "tea-a"})
	m.groups = &fakeEnvGroupIndex{groups: []envgroups.EnvGroupView{{ID: m.members[id.EnvGroup], OwnerID: "tea-a"}}}
	m.svc, _ = newServiceWithClient(st)
	admitACLCredentials(m.svc)
	m.svc.Databases, m.svc.KeyValues, m.svc.EnvGroups, m.svc.SandboxGroups = m.dbs, m.kvs, m.groups, m.sandboxGroups
	var all []string
	for _, member := range m.members {
		all = append(all, member)
	}
	if _, err := m.svc.ChangeResources(ctxAs("user-a"), m.prod, all, true); err != nil {
		t.Fatalf("place the members in prod: %v", err)
	}
	return m
}

// environmentOf is the public id of the environment member is in, "" for none.
func (m membersFixture) environmentOf(t *testing.T, member string) string {
	t.Helper()
	switch member {
	case m.members[id.Postgres]:
		return id.EnvironmentPublicID(m.dbs.dbs[member].EnvironmentID)
	case m.members[id.KeyValue]:
		return id.EnvironmentPublicID(m.kvs.kvs[member].EnvironmentID)
	case m.members[id.EnvGroup]:
		return id.EnvironmentPublicID(m.groups.groups[0].EnvironmentID)
	case m.members[id.SandboxGroup]:
		return m.sandboxGroups.in(member)
	}
	placed, err := m.st.ServiceEnvironments(context.Background(), []string{member})
	if err != nil {
		t.Fatal(err)
	}
	return id.EnvironmentPublicID(placed[member])
}

// Between bare environments a move asks nothing of the credential's class,
// whatever else the workspace holds.
func TestMovingBetweenBareEnvironmentsStaysOpenToEveryCredential(t *testing.T) {
	for _, cred := range aclCredentials() {
		t.Run(cred.name, func(t *testing.T) {
			m := newMembersFixture(t, store.Environment{ProtectedStatus: ProtectedStatusProtected, IPAllowList: core.DefaultEnvironmentAllowList()})
			qa, err := m.svc.Create(cred.ctx, "prj-1", "qa")
			if err != nil {
				t.Fatal(err)
			}
			for _, member := range m.members {
				if _, err := m.svc.ChangeResources(ctxAs("user-a"), m.staging, []string{member}, true); err != nil {
					t.Fatal(err)
				}
				if _, err := m.svc.ChangeResources(cred.ctx, qa.ID, []string{member}, true); err != nil {
					t.Fatalf("moving %s from staging to qa = %v, want allowed", member, err)
				}
			}
		})
	}
}

// The exit guard answers inside a write that holds row locks, so the bearer it
// re-checks with Hydra is re-checked as it loads and not as it answers. A
// workspace with no environment to guard re-checks none, and leaving one its
// load did not see is then refused as a change to try again, even to an Admin.
func TestTheExitGuardAsksHydraOnlyAsItLoads(t *testing.T) {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "app"})
	svc := newService(st)
	admitACLCredentials(svc)
	asked := 0
	ctx := core.WithFreshBearerValidator(platformOAuthWriteCtx(), func(context.Context) error {
		asked++
		return nil
	})
	st.envs["env-dev"] = store.Environment{ID: "env-dev", ProjectID: "prj-1", TenantID: "tea-a", Name: "dev",
		ProtectedStatus: ProtectedStatusUnprotected, IPAllowList: core.DefaultEnvironmentAllowList()}

	exit, err := svc.loadExitGuard(ctx, "tea-a")
	if err != nil {
		t.Fatal(err)
	}
	if err := exit("env-dev", ""); err != nil {
		t.Fatalf("leaving a bare environment = %v, want nil", err)
	}
	var coded *core.CodedError
	if err := exit("env-created-since"); !errors.Is(err, core.ErrConflict) || !errors.As(err, &coded) || coded.Code != "RESOURCE_PLACEMENT_CHANGED" {
		t.Fatalf("leaving an environment created since = %v, want RESOURCE_PLACEMENT_CHANGED", err)
	}
	if asked != 0 {
		t.Fatalf("a workspace of bare environments asked Hydra %d times, want none", asked)
	}

	st.envs["env-prod"] = store.Environment{ID: "env-prod", ProjectID: "prj-1", TenantID: "tea-a", Name: "production", ProtectedStatus: ProtectedStatusProtected}
	if exit, err = svc.loadExitGuard(ctx, "tea-a"); err != nil {
		t.Fatal(err)
	}
	loaded := asked
	if err := exit("env-prod", "env-dev", "env-created-since"); err != nil {
		t.Fatalf("an Admin leaving prod = %v, want nil", err)
	}
	if loaded == 0 || asked != loaded {
		t.Fatalf("Hydra was asked %d times loading and %d answering, want it asked only loading", loaded, asked-loaded)
	}
}
