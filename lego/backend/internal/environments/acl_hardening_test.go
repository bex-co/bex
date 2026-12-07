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

// w34-routine/234: ACL-bearing CreateWithACL, Update, SetACL, and Delete must
// use uncached AuthorizeFreshOn so a recently demoted Admin cannot unprotect
// or destroy an environment within OpenFGA's positive cache window.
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

	t.Run("Update ACL-bearing refused", func(t *testing.T) {
		svc, st := setup()
		unprot := ProtectedStatusUnprotected
		if _, err := svc.Update(ctxAs("user-a"), "env-prod", EnvironmentPatch{ProtectedStatus: &unprot}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("Update(unprotect) with stale manage = %v, want ErrForbidden", err)
		}
		if st.envs["env-prod"].ProtectedStatus != ProtectedStatusProtected {
			t.Fatal("refused Update mutated protectedStatus")
		}
	})

	t.Run("CreateWithACL ACL-bearing refused", func(t *testing.T) {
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

	t.Run("Delete ACL-bearing refused", func(t *testing.T) {
		svc, st := setup()
		if err := svc.Delete(ctxAs("user-a"), "env-prod"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("Delete(protected) with stale manage = %v, want ErrForbidden", err)
		}
		if _, ok := st.envs["env-prod"]; !ok {
			t.Fatal("refused Delete removed env-prod")
		}
	})
}

// w31/276: ACL-bearing environment mutations (SetACL, ACL-bearing Update,
// ACL-bearing CreateWithACL, and Delete of an ACL-bearing environment) enforce
// AuthorizeExportClass, blocking delegated third-party OAuth 2.1 bex.write
// tokens and unattributed legacy API keys while admitting direct human
// sessions, first-party platform OAuth clients, and attributed Admin API keys,
// and leaving plain non-ACL mutations open.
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
		svc.PlatformClients = coretest.PlatformClients{"bex-cli": true}
		svc.KeyCreators = coretest.KeyCreators{"key-admin-1": "user-a"}
		return svc, st
	}

	creds := []struct {
		name      string
		ctx       context.Context
		wantAllow bool
	}{
		{"third-party OAuth bex.write", thirdPartyOAuthWriteCtx(), false},
		{"unattributed API key", unattributedAPIKeyCtx(), false},
		{"human session", ctxAs("user-a"), true},
		{"first-party platform OAuth", platformOAuthWriteCtx(), true},
		{"attributed Admin API key", attributedAPIKeyCtx(), true},
	}

	for _, cred := range creds {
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
