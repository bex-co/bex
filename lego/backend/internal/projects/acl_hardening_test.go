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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

type staleManageChecker struct{}

func (staleManageChecker) Check(_ context.Context, _, _, _ string) (bool, error) {
	return true, nil
}

func (staleManageChecker) CheckFresh(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != core.RelCanManage, nil
}

// w31/449: inline ACL-bearing environments in CreateWithEnvironments (POST
// /v1/projects) must enforce AuthorizeFreshOn and AuthorizeExportClass before
// input validation, blocking delegated third-party OAuth 2.1 bex.write tokens
// and recently demoted Admins while keeping non-ACL defaults open.
func TestCreateWithEnvironmentsEnforcesACLAuthzFreshAndExportClass(t *testing.T) {
	thirdPartyOAuth := core.WithIdentity(context.Background(), core.Identity{
		Subject:         "user-a",
		Method:          "oauth2",
		Human:           true,
		ClientID:        "third-party-app",
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
	platformOAuth := core.WithIdentity(context.Background(), core.Identity{
		Subject:         "user-a",
		Method:          "oauth2",
		Human:           true,
		ClientID:        "bex-cli",
		CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})
	attributedKey := core.WithIdentity(context.Background(), core.Identity{
		Subject:  "key-admin-1",
		Method:   core.MethodOAuth2,
		ClientID: "key-admin-1",
	})
	unattributedKey := core.WithIdentity(context.Background(), core.Identity{
		Subject:  "key-legacy-1",
		Method:   core.MethodOAuth2,
		ClientID: "key-legacy-1",
	})

	aclInputs := []struct {
		name  string
		input EnvironmentInput
	}{
		{"protected", EnvironmentInput{Name: "prod", ProtectedStatus: core.ProtectedStatusProtected}},
		{"isolated", EnvironmentInput{Name: "prod", NetworkIsolationEnabled: true}},
		{"custom allowlist", EnvironmentInput{Name: "prod", IPAllowList: []core.IPAllowListEntry{{CIDRBlock: "10.0.0.0/8"}}}},
	}

	for _, in := range aclInputs {
		for _, cred := range []struct {
			name      string
			ctx       context.Context
			wantAllow bool
		}{
			{"third-party OAuth bex.write", thirdPartyOAuth, false},
			{"unattributed API key", unattributedKey, false},
			{"human session", ctxAs("user-a"), true},
			{"first-party platform OAuth", platformOAuth, true},
			{"attributed Admin API key", attributedKey, true},
		} {
			t.Run(in.name+"/"+cred.name, func(t *testing.T) {
				st := &dupEnvTxStore{fakeProjectStore: newFakeProjectStore(), envs: map[string][]string{}}
				svc := &Service{
					Base: &core.Base{
						Authz:           allowChecker{},
						PlatformClients: coretest.PlatformClients{"bex-cli": true},
						KeyCreators:     coretest.KeyCreators{"key-admin-1": "user-a"},
					},
					Store: st,
				}
				_, err := svc.CreateWithEnvironments(cred.ctx, "tea-1", "proj", []EnvironmentInput{in.input})
				if cred.wantAllow {
					if err != nil {
						t.Fatalf("CreateWithEnvironments = %v, want allowed", err)
					}
					return
				}
				if !errors.Is(err, core.ErrForbidden) {
					t.Fatalf("CreateWithEnvironments = %v, want ErrForbidden", err)
				}
				ps, listErr := st.ListProjects(ctxAs("user-a"), "tea-1")
				if listErr != nil || len(ps) != 0 {
					t.Fatalf("refused create left projects=%+v err=%v", ps, listErr)
				}
			})
		}
	}

	t.Run("authz runs before blank project/env validation", func(t *testing.T) {
		st := &dupEnvTxStore{fakeProjectStore: newFakeProjectStore(), envs: map[string][]string{}}
		svc := &Service{
			Base: &core.Base{
				Authz:           allowChecker{},
				PlatformClients: coretest.PlatformClients{"bex-cli": true},
			},
			Store: st,
		}
		if _, err := svc.CreateWithEnvironments(thirdPartyOAuth, "tea-1", " ", []EnvironmentInput{{
			Name:            " ",
			ProtectedStatus: core.ProtectedStatusProtected,
		}}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("delegated OAuth with blank name + protected env = %v, want ErrForbidden", err)
		}
	})

	t.Run("stale cached can_manage refused by AuthorizeFreshOn", func(t *testing.T) {
		st := &dupEnvTxStore{fakeProjectStore: newFakeProjectStore(), envs: map[string][]string{}}
		svc := &Service{
			Base:  &core.Base{Authz: staleManageChecker{}},
			Store: st,
		}
		if _, err := svc.CreateWithEnvironments(ctxAs("user-a"), "tea-1", "proj", []EnvironmentInput{{
			Name:            "prod",
			ProtectedStatus: core.ProtectedStatusProtected,
		}}); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("stale manage CreateWithEnvironments = %v, want ErrForbidden", err)
		}
		ps, listErr := st.ListProjects(ctxAs("user-a"), "tea-1")
		if listErr != nil || len(ps) != 0 {
			t.Fatalf("refused create left projects=%+v err=%v", ps, listErr)
		}
	})

	t.Run("non-ACL defaults stay allowed for delegated bex.write", func(t *testing.T) {
		st := &dupEnvTxStore{fakeProjectStore: newFakeProjectStore(), envs: map[string][]string{}}
		svc := &Service{
			Base: &core.Base{
				Authz:           denyManageChecker{},
				PlatformClients: coretest.PlatformClients{"bex-cli": true},
			},
			Store: st,
		}
		if _, err := svc.CreateWithEnvironments(thirdPartyOAuth, "tea-1", "proj", []EnvironmentInput{{
			Name:                    "staging",
			ProtectedStatus:         core.ProtectedStatusUnprotected,
			NetworkIsolationEnabled: false,
			IPAllowList:             core.DefaultEnvironmentAllowList(),
		}}); err != nil {
			t.Fatalf("plain defaults CreateWithEnvironments = %v, want allowed", err)
		}
	})
}
