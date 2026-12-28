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

package envgroups

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/id"
)

// prodEnv is a protected environment's storage id, the spelling a group's row
// and a service's label carry; every view answers with its public evm- alias.
var prodEnv = id.EnvironmentStorageID(id.New(id.Environment))

// protectionStatuses is a core.EnvironmentProtectionStore over a fixed map.
type protectionStatuses map[string]string

func (p protectionStatuses) GetEnvironmentProtectedStatus(_ context.Context, environmentID string) (string, error) {
	if status := p[environmentID]; status != "" {
		return status, nil
	}
	return core.ProtectedStatusUnprotected, nil
}

type failingProtection struct{}

func (failingProtection) GetEnvironmentProtectedStatus(context.Context, string) (string, error) {
	return "", errors.New("store down")
}

// developer allows every relation but the workspace Admin's can_manage.
var developer = refuseRelation{relation: core.RelCanManage}

// viewer may view and nothing more.
type viewer struct{}

func (viewer) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation == core.RelCanView, nil
}

func adminOnlyRefusal(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == core.ProtectedPlacementCode &&
		errors.Is(err, core.ErrForbidden) && coded.Params["environmentId"] == id.EnvironmentPublicID(prodEnv)
}

// groupScopes are the two scopes a group linked to a service in env-production
// can have: that environment, or the whole workspace.
var groupScopes = map[string]string{"environment group": prodEnv, "workspace group": ""}

// protectedGroup is a group scoped to scope (of groupScopes) holding one
// variable and one secret file, linked to web, a service in env-production.
// api is a second service there and staging one outside it, neither linked.
// Authz and protection are set after the setup.
func protectedGroup(t *testing.T, scope string, protected bool, authz core.Checker) (*Service, EnvGroupView) {
	t.Helper()
	web, api, staging := sampleApp("web"), sampleApp("api"), sampleApp("staging")
	web.Labels[core.LabelEnvironment] = prodEnv
	api.Labels[core.LabelEnvironment] = prodEnv
	staging.Labels[core.LabelEnvironment] = "env-staging"
	svc := newService(newFakeStore(), web, api, staging)
	svc.EnvironmentWorkspace = environmentResolver(prodEnv, "env-staging")
	group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{
		Name: "prod-secrets", EnvironmentID: scope,
		EnvVars:     []CreateEnvVarInput{{Key: "API_KEY", Value: "s3cret-value", ValueSet: true}},
		SecretFiles: []SecretFileView{{Name: "cert.pem", Content: "PEM-BODY"}},
		ServiceIDs:  []string{"web"},
	})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	status := core.ProtectedStatusUnprotected
	if protected {
		status = core.ProtectedStatusProtected
	}
	svc.Protection = protectionStatuses{prodEnv: status}
	svc.Authz = authz
	return svc, group
}

type groupVerb struct {
	name string
	run  func(s *Service, ctx context.Context, gid string) error
}

// contentWrites are the six verbs that write a group's variables and secret
// files, the editor's save in two of its modes.
var contentWrites = []groupVerb{
	{"replace the variables", func(s *Service, ctx context.Context, gid string) error {
		_, err := s.SetEnvGroupVars(ctx, gid, []EnvVarView{{Key: "API_KEY", Value: "changed", ValueSet: true}})
		return err
	}},
	{"set a variable", func(s *Service, ctx context.Context, gid string) error {
		_, err := s.SetEnvGroupVarInput(ctx, gid, EnvVarView{Key: "API_KEY", Value: "changed", ValueSet: true})
		return err
	}},
	{"delete a variable", func(s *Service, ctx context.Context, gid string) error {
		return s.DeleteEnvGroupVar(ctx, gid, "API_KEY")
	}},
	{"set a file", func(s *Service, ctx context.Context, gid string) error {
		_, err := s.SetEnvGroupFile(ctx, gid, "cert.pem", "CHANGED")
		return err
	}},
	{"delete a file", func(s *Service, ctx context.Context, gid string) error {
		return s.DeleteEnvGroupFile(ctx, gid, "cert.pem")
	}},
	{"save the editor's draft", func(s *Service, ctx context.Context, gid string) error {
		_, err := s.PatchEnvironment(ctx, gid, EnvironmentPatch{
			EnvVars: []EnvVarPatch{{Key: "API_KEY", Value: "changed", ValueSet: true}}, SaveMode: SaveModeOnly,
		})
		return err
	}},
	{"save and deploy the editor's draft", func(s *Service, ctx context.Context, gid string) error {
		_, err := s.PatchEnvironment(ctx, gid, EnvironmentPatch{
			SecretFiles: []SecretFilePatch{{Name: "cert.pem", Content: "CHANGED", ContentSet: true}}, SaveMode: SaveModeDeploy,
		})
		return err
	}},
}

// Render: "Deleting a group and viewing or changing its variables or secret
// files are admin-only actions in a protected environment"
// (render.com/docs/projects; w4/m594). Before, a Developer did all of it, as
// can_view_sensitive and can_create let them anywhere. A workspace group's
// variables are also those of the services it links, so the same holds for one
// linked to a service in a protected environment.
func TestProtectedEnvGroupVerbsNeedAnAdmin(t *testing.T) {
	verbs := append([]groupVerb{
		{"reveal a variable", func(s *Service, ctx context.Context, gid string) error {
			_, err := s.GetEnvGroupVar(ctx, gid, "API_KEY")
			return err
		}},
		{"reveal a file", func(s *Service, ctx context.Context, gid string) error {
			_, err := s.GetEnvGroupFile(ctx, gid, "cert.pem")
			return err
		}},
		{"export for a blueprint", func(s *Service, ctx context.Context, gid string) error {
			_, _, err := s.ExportEnvGroup(ctx, gid)
			return err
		}},
		{"apply a blueprint", func(s *Service, ctx context.Context, _ string) error {
			_, err := s.ApplyEnvGroup(ctx, "prod-secrets", map[string]string{"API_KEY": "changed"}, nil, nil)
			return err
		}},
		{"compare with a blueprint", func(s *Service, ctx context.Context, _ string) error {
			_, err := GroupWritesOwed(s)(ctx, "prod-secrets", map[string]string{"API_KEY": "guess"}, nil)
			return err
		}},
		{"copy a variable in a blueprint", func(s *Service, ctx context.Context, _ string) error {
			_, _, err := s.GroupEnvValue(ctx, "prod-secrets", "API_KEY")
			return err
		}},
		{"clone", func(s *Service, ctx context.Context, gid string) error {
			_, err := s.CloneEnvGroup(ctx, gid, CloneEnvGroupRequest{Name: "copy", EnvironmentID: "env-staging"})
			return err
		}},
		{"link a service", func(s *Service, ctx context.Context, gid string) error {
			_, err := s.LinkService(ctx, gid, "api", "")
			return err
		}},
		{"unlink a service", func(s *Service, ctx context.Context, gid string) error {
			_, err := s.UnlinkService(ctx, gid, "web", "")
			return err
		}},
		{"delete the group", func(s *Service, ctx context.Context, gid string) error {
			return s.DeleteEnvGroup(ctx, gid)
		}},
	}, contentWrites...)
	for _, verb := range verbs {
		for scopeName, scope := range groupScopes {
			for _, admin := range []bool{true, false} {
				for _, protected := range []bool{true, false} {
					t.Run(fmt.Sprintf("%s/%s/admin=%t/protected=%t", verb.name, scopeName, admin, protected), func(t *testing.T) {
						var authz core.Checker = developer
						if admin {
							authz = nil // every relation, can_manage included
						}
						svc, group := protectedGroup(t, scope, protected, authz)
						rolled := getApp(t, svc.Client, "web").Spec.RestartedAt
						err := verb.run(svc, testCtx(), group.ID)
						if admin || !protected {
							if err != nil {
								t.Fatalf("%s by an allowed caller: %v", verb.name, err)
							}
							return
						}
						if !adminOnlyRefusal(err) {
							t.Fatalf("%s by a Developer on a protected group = %v, want the coded admin-only refusal", verb.name, err)
						}
						for _, secret := range []string{"s3cret-value", "PEM-BODY"} {
							if strings.Contains(err.Error(), secret) {
								t.Errorf("the refusal leaked %q: %v", secret, err)
							}
						}
						// Nothing moved: the Admin still reads what was there.
						wantContentsUnchanged(t, svc, group.ID)
						after, err := svc.GetEnvGroup(testCtx(), group.ID)
						if err != nil || !slices.Equal(after.ServiceLinks, []string{"web"}) {
							t.Errorf("after the refusal the links read %v (%v), want [web]", after.ServiceLinks, err)
						}
						if got := getApp(t, svc.Client, "web").Spec.RestartedAt; got != rolled {
							t.Errorf("the refusal rolled the linked service: %q, want %q", got, rolled)
						}
					})
				}
			}
		}
	}
}

// wantContentsUnchanged reads, as an Admin, what protectedGroup stored.
func wantContentsUnchanged(t *testing.T, svc *Service, gid string) {
	t.Helper()
	svc.Authz = nil
	if v, err := svc.GetEnvGroupVar(testCtx(), gid, "API_KEY"); err != nil || v.Value != "s3cret-value" {
		t.Errorf("after the refusal the variable reads %+v (%v), want unchanged", v, err)
	}
	if f, err := svc.GetEnvGroupFile(testCtx(), gid, "cert.pem"); err != nil || f.Content != "PEM-BODY" {
		t.Errorf("after the refusal the file reads %+v (%v), want unchanged", f, err)
	}
}

// A write is judged on the row it writes. Between a Developer's first check and
// the group's lock, an Admin may link a service in a protected environment, or
// protect that of a linked one: the write is refused, changes nothing, rolls
// nothing and records no change, as when the protection can no longer be read.
// An Admin's write passes.
func TestAGroupProtectedBeforeTheLockIsRefused(t *testing.T) {
	for name, change := range map[string]struct {
		unlinked bool // web links the group only by the change
		make     func(svc *Service, gid string) error
		refusal  func(err error) bool
	}{
		"a service is linked": {unlinked: true, refusal: adminOnlyRefusal, make: func(svc *Service, gid string) error {
			_, err := svc.LinkService(testCtx(), gid, "web", "")
			return err
		}},
		"an environment is protected": {refusal: adminOnlyRefusal, make: func(svc *Service, _ string) error {
			svc.Protection = protectionStatuses{prodEnv: core.ProtectedStatusProtected}
			return nil
		}},
		"the protection cannot be read": {refusal: func(err error) bool { return err != nil }, make: func(svc *Service, _ string) error {
			svc.Protection = failingProtection{}
			return nil
		}},
	} {
		for _, verb := range contentWrites {
			for role, caller := range map[string]core.Checker{"admin": nil, "developer": developer} {
				t.Run(name+"/"+verb.name+"/"+role, func(t *testing.T) {
					svc, group := protectedGroup(t, "", change.unlinked, caller)
					if change.unlinked {
						svc.Authz = nil
						if _, err := svc.UnlinkService(testCtx(), group.ID, "web", ""); err != nil {
							t.Fatal(err)
						}
						svc.Authz = caller
					}
					groups, audit, web := svc.Groups, &deferredAuditSink{}, ""
					svc.Groups = &beforeContentLockStore{GroupStore: groups, before: func() {
						svc.Groups, svc.Authz = groups, nil
						if err := change.make(svc, group.ID); err != nil {
							t.Fatal(err)
						}
						svc.Authz, svc.Audit = caller, audit
						web = getApp(t, svc.Client, "web").ResourceVersion
					}}
					err := verb.run(svc, testCtx(), group.ID)
					if web == "" {
						t.Fatal("the write took no content lock")
					}
					if caller == nil {
						if err != nil || len(audit.allowed()) == 0 {
							t.Fatalf("an Admin's write = %v, recorded as %+v, want it saved and recorded", err, audit.events)
						}
						return
					}
					if !change.refusal(err) {
						t.Fatalf("a Developer's write = %v, want it refused", err)
					}
					if rows := audit.allowed(); len(rows) != 0 {
						t.Errorf("the refused write recorded %+v", rows)
					}
					if getApp(t, svc.Client, "web").ResourceVersion != web {
						t.Error("the refused write rolled the linked service")
					}
					wantContentsUnchanged(t, svc, group.ID)
				})
			}
		}
	}
}

// roleAsks records each role and login check a call makes, and lets a
// Developer's pass.
type roleAsks struct{ asked []string }

func (r *roleAsks) Check(_ context.Context, _, relation, _ string) (bool, error) {
	r.asked = append(r.asked, relation)
	return relation != core.RelCanManage, nil
}

type loginAsks struct{ *roleAsks }

func (l loginAsks) Check(context.Context, string, core.Identity) error {
	l.asked = append(l.asked, "login requirements")
	return nil
}

// lockAsks splits a write's checks into those before its content lock and those
// under it.
type lockAsks struct {
	GroupStore
	asks          *roleAsks
	before, under []string
}

func (s *lockAsks) WithEnvGroupContentLock(ctx context.Context, gid string, fn func(context.Context) error) error {
	s.before, s.asks.asked = s.asks.asked, nil
	err := s.GroupStore.WithEnvGroupContentLock(ctx, gid, fn)
	s.under = slices.Clone(s.asks.asked)
	return err
}

// Judging a write again under the lock asks OpenFGA and the sign-in service
// nothing about a group that no protected environment runs with.
func TestAWriteOfAnUnprotectedGroupAsksForTheRoleOnce(t *testing.T) {
	for _, verb := range contentWrites {
		t.Run(verb.name, func(t *testing.T) {
			svc, group := protectedGroup(t, "", false, nil)
			asks := &roleAsks{}
			svc.Authz, svc.TwoFactor = asks, loginAsks{asks}
			lock := &lockAsks{GroupStore: svc.Groups, asks: asks}
			svc.Groups = lock
			if err := verb.run(svc, testCtx(), group.ID); err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(lock.before, core.RelCanManage) {
				t.Fatalf("before the lock the write asked %v, want the role, as web is linked", lock.before)
			}
			if len(lock.under) != 0 {
				t.Errorf("under the lock the write asked %v, want nothing", lock.under)
			}
		})
	}
}

// A link hands a group's values to the service, so a group whose values only
// an Admin views is an Admin's to link, to a service that exists or a new one.
// A link that stands is no one's to give again, and taking one from a service
// outside the protected environment changes only that service.
func TestLinkingAGroupTakesWhatViewingItsValuesTakes(t *testing.T) {
	links := map[string]func(s *Service, gid string) error{
		"an existing service": func(s *Service, gid string) error {
			_, err := s.LinkService(testCtx(), gid, "staging", "")
			return err
		},
		"a member's blueprint": func(s *Service, _ string) error {
			return s.LinkEnvGroup(testCtx(), "prod-secrets", "staging")
		},
		"a new service": func(s *Service, gid string) error {
			return s.WithInitialEnvGroupIDs(testCtx(), []string{gid}, sampleApp("new"), func() error { return s.Client.Create(testCtx(), sampleApp("new")) }, nil)
		},
		"a new service's plan": func(s *Service, gid string) error {
			return s.CheckInitialEnvGroupIDs(testCtx(), []string{gid}, sampleApp("new"))
		},
	}
	for name, link := range links {
		t.Run(name, func(t *testing.T) {
			svc, group := protectedGroup(t, "", true, developer)
			if err := link(svc, group.ID); !adminOnlyRefusal(err) {
				t.Fatalf("a Developer's link = %v, want the coded admin-only refusal", err)
			}
			if got, err := linksOf(svc, group.ID); err != nil || !slices.Equal(got, []string{"web"}) {
				t.Fatalf("the refused link left %v (%v), want [web]", got, err)
			}
			if refs := getApp(t, svc.Client, "staging").Spec.EnvFromSecrets; len(refs) != 0 {
				t.Fatalf("the refused link mounted %v", refs)
			}
			if _, err := svc.GetApp(testCtx(), core.RelCanView, "new"); !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("the refused link created the service (%v)", err)
			}
			svc.Authz = nil
			if err := link(svc, group.ID); err != nil {
				t.Fatalf("an Admin's link: %v", err)
			}
		})
	}
	t.Run("a standing link", func(t *testing.T) {
		svc, group := protectedGroup(t, "", true, nil)
		if _, err := svc.LinkService(testCtx(), group.ID, "staging", ""); err != nil {
			t.Fatal(err)
		}
		svc.Authz = developer
		if err := svc.LinkEnvGroup(testCtx(), "prod-secrets", "staging"); err != nil {
			t.Fatalf("a Developer's apply over a standing link: %v", err)
		}
		if _, err := svc.UnlinkService(testCtx(), group.ID, "staging", ""); err != nil {
			t.Fatalf("a Developer's unlink of a service outside the environment: %v", err)
		}
	})
}

// The rule follows the links a group has now: once no service in a protected
// environment links it, its values are a Developer's again.
func TestAGroupNoProtectedServiceLinksIsNotProtected(t *testing.T) {
	leave := map[string]func(s *Service, gid string) error{
		"unlinked": func(s *Service, gid string) error {
			_, err := s.UnlinkService(testCtx(), gid, "web", "")
			return err
		},
		"deleted": func(s *Service, _ string) error {
			return s.Client.Delete(testCtx(), getApp(t, s.Client, "web"))
		},
	}
	for name, run := range leave {
		t.Run(name, func(t *testing.T) {
			svc, group := protectedGroup(t, "", true, nil)
			if _, err := svc.LinkService(testCtx(), group.ID, "staging", ""); err != nil {
				t.Fatal(err)
			}
			if err := run(svc, group.ID); err != nil {
				t.Fatal(err)
			}
			svc.Authz = developer
			if v, err := svc.GetEnvGroupVar(testCtx(), group.ID, "API_KEY"); err != nil || v.Value != "s3cret-value" {
				t.Fatalf("a Developer's reveal = %+v, %v", v, err)
			}
			if _, err := svc.SetEnvGroupVarInput(testCtx(), group.ID, EnvVarView{Key: "API_KEY", Value: "changed", ValueSet: true}); err != nil {
				t.Fatalf("a Developer's write: %v", err)
			}
		})
	}
}

// Render's envGroup omits envVars and secretFiles "if the caller doesn't have
// the permission to read the environment group's secret values": a Developer
// on a protected group reads its metadata, as a Viewer does anywhere, and an
// Admin reads its values.
func TestProtectedEnvGroupRESTReadOmitsTheValuesForANonAdmin(t *testing.T) {
	for _, tc := range []struct {
		name   string
		scope  string
		authz  core.Checker
		values bool
	}{
		{"developer", prodEnv, developer, false}, {"admin", prodEnv, nil, true},
		{"developer, workspace group", "", developer, false}, {"admin, workspace group", "", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, group := protectedGroup(t, tc.scope, true, tc.authz)
			rec := serveREST(svc, http.MethodGet, "/v1/env-groups/"+group.ID, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("GET = %d %s", rec.Code, rec.Body)
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			_, hasVars := body["envVars"]
			_, hasFiles := body["secretFiles"]
			if hasVars != tc.values || hasFiles != tc.values || strings.Contains(rec.Body.String(), "s3cret-value") != tc.values {
				t.Fatalf("the %s's group = %s, want values=%t", tc.name, rec.Body, tc.values)
			}
			environmentID, _ := body["environmentId"].(string)
			if links, _ := body["serviceLinks"].([]any); body["id"] != group.ID || environmentID != group.EnvironmentID || len(links) != 1 {
				t.Errorf("the group lacks its metadata: %s", rec.Body)
			}
		})
	}
}

// w31/220: Render's protected-environment Blueprint exception applies only to
// automated push/auto-sync workers marked with core.WithBlueprintSync (no
// member identity); member-authenticated ad-hoc ApplyEnvGroup / LinkEnvGroup
// calls enforce PROTECTED_ENVIRONMENT_ADMIN_REQUIRED for non-Admin Developers.
func TestProtectedEnvGroupBlueprintApplyStaysOpen(t *testing.T) {
	for scopeName, scope := range groupScopes {
		t.Run(scopeName, func(t *testing.T) { testProtectedEnvGroupBlueprintApplyStaysOpen(t, scope) })
	}
}

func testProtectedEnvGroupBlueprintApplyStaysOpen(t *testing.T, scope string) {
	svc, group := protectedGroup(t, scope, true, developer)
	if _, err := svc.ApplyEnvGroup(testCtx(), "prod-secrets", map[string]string{"API_KEY": "from-dev-deploy"}, nil, nil); !adminOnlyRefusal(err) {
		t.Fatalf("Developer's member-authenticated ApplyEnvGroup = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	if err := svc.LinkEnvGroup(testCtx(), "prod-secrets", "api"); !adminOnlyRefusal(err) {
		t.Fatalf("Developer's member-authenticated LinkEnvGroup = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	// Automated push auto-sync (core.WithBlueprintSync, no member identity) keeps
	// Render's render.yaml exception.
	syncCtx := core.WithBlueprintSync(core.WithActingTenant(context.Background(), group.OwnerID))
	if _, err := svc.ApplyEnvGroup(syncCtx, "prod-secrets", map[string]string{"API_KEY": "from-render-yaml"}, nil, nil); err != nil {
		t.Fatalf("automated Blueprint sync ApplyEnvGroup on protected group: %v", err)
	}
	if err := svc.LinkEnvGroup(syncCtx, "prod-secrets", "api"); err != nil {
		t.Fatalf("automated Blueprint sync LinkEnvGroup in protected environment: %v", err)
	}
	if value, ok, err := svc.GroupEnvValue(syncCtx, "prod-secrets", "API_KEY"); err != nil || !ok || value != "from-render-yaml" {
		t.Fatalf("automated Blueprint sync copying from a protected group = %q, %t, %v", value, ok, err)
	}
	svc.Authz = nil
	if v, err := svc.GetEnvGroupVar(testCtx(), group.ID, "API_KEY"); err != nil || v.Value != "from-render-yaml" {
		t.Fatalf("the applied variable reads %+v (%v)", v, err)
	}
	after, err := svc.GetEnvGroup(testCtx(), group.ID)
	if err != nil || !slices.Contains(after.ServiceLinks, "api") {
		t.Fatalf("after auto-sync link, ServiceLinks = %v (%v), want api linked", after.ServiceLinks, err)
	}
}

// A protection status that cannot be read, or a linked service's environment,
// refuses rather than reveals.
func TestProtectedEnvGroupGatesFailClosed(t *testing.T) {
	for scopeName, scope := range groupScopes {
		for name, fail := range map[string]func(s *Service){
			"protection": func(s *Service) { s.Protection = failingProtection{} },
			"service environment": func(s *Service) {
				s.ServiceEnvironment = func(context.Context, string) (string, error) { return "", errors.New("store down") }
			},
		} {
			if scope != "" && name == "service environment" {
				continue // its own environment answers first
			}
			t.Run(scopeName+"/"+name, func(t *testing.T) {
				svc, group := protectedGroup(t, scope, true, developer)
				fail(svc)
				if _, err := svc.GetEnvGroupVar(testCtx(), group.ID, "API_KEY"); err == nil {
					t.Error("a reveal succeeded")
				}
				if _, err := svc.SetEnvGroupVarInput(testCtx(), group.ID, EnvVarView{Key: "API_KEY", Value: "x", ValueSet: true}); err == nil {
					t.Error("a write succeeded")
				}
				if rec := serveREST(svc, http.MethodGet, "/v1/env-groups/"+group.ID, ""); rec.Code == http.StatusOK || strings.Contains(rec.Body.String(), "s3cret-value") {
					t.Errorf("a REST read = %d %s", rec.Code, rec.Body)
				}
				acts, err := svc.ActionCapabilities(testCtx(), group.ID)
				if err != nil {
					t.Fatal(err)
				}
				for _, act := range acts {
					if act.Outcome != core.DecisionUnavailable {
						t.Errorf("%s = %+v, want unavailable", act.Action, act)
					}
				}
			})
		}
	}
}

// A group with no environment and no service in a protected one is a
// Developer's.
func TestAWorkspaceGroupIsNotProtected(t *testing.T) {
	svc := newService(newFakeStore())
	group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared",
		EnvVars: []CreateEnvVarInput{{Key: "K", Value: "v", ValueSet: true}}})
	if err != nil {
		t.Fatal(err)
	}
	svc.Protection = protectionStatuses{prodEnv: core.ProtectedStatusProtected}
	svc.Authz = developer
	if _, err := svc.GetEnvGroupVar(testCtx(), group.ID, "K"); err != nil {
		t.Fatalf("a Developer's reveal on a workspace group: %v", err)
	}
}

// envGroupActions says what the verbs do (w4/m594): for an Admin, a Developer
// and a Viewer, on a protected and an unprotected group, each row reads
// allowed exactly when its verb succeeds, a protected Developer's refusal is
// named, and a Viewer reads the role reason.
func TestEnvGroupActionsAgreeWithTheVerbs(t *testing.T) {
	verbs := map[string]func(s *Service, ctx context.Context, gid string) error{
		core.ActionViewEnvVars: func(s *Service, ctx context.Context, gid string) error {
			_, err := s.GetEnvGroupVar(ctx, gid, "API_KEY")
			return err
		},
		core.ActionUpdateEnvVars: func(s *Service, ctx context.Context, gid string) error {
			_, err := s.SetEnvGroupVarInput(ctx, gid, EnvVarView{Key: "API_KEY", Value: "changed", ValueSet: true})
			return err
		},
		// The always-rolling writes' own row (#665 split) reads the same
		// single-item verb here: no scoped key is in play, so its
		// deploys.run grant is the All grant's and agrees cell for cell.
		core.ActionUpdateEnvVarsDeploy: func(s *Service, ctx context.Context, gid string) error {
			_, err := s.SetEnvGroupVarInput(ctx, gid, EnvVarView{Key: "API_KEY", Value: "changed", ValueSet: true})
			return err
		},
		core.ActionDelete: func(s *Service, ctx context.Context, gid string) error {
			return s.DeleteEnvGroup(ctx, gid)
		},
	}
	coretest.EveryActionCompared(t, slices.Collect(maps.Keys(verbs))...)
	roles := []struct {
		name   string
		authz  core.Checker
		reason string // on a protected group
	}{
		{"admin", nil, ""},
		{"developer", developer, core.ReasonProtectedEnvironmentAdmin},
		{"viewer", viewer{}, core.ReasonInsufficientPermission},
	}
	for _, role := range roles {
		for scopeName, scope := range groupScopes {
			for _, protected := range []bool{true, false} {
				for action, verb := range verbs {
					t.Run(fmt.Sprintf("%s/%s/%s/protected=%t", role.name, action, scopeName, protected), func(t *testing.T) {
						svc, group := protectedGroup(t, scope, protected, role.authz)
						acts, err := svc.ActionCapabilities(testCtx(), group.ID)
						if err != nil {
							t.Fatal(err)
						}
						var got *core.ActionDecision
						for i := range acts {
							if acts[i].Action == action {
								got = &acts[i]
							}
						}
						if got == nil {
							t.Fatalf("no %s row in %+v", action, acts)
						}
						verbErr := verb(svc, testCtx(), group.ID)
						if (got.Outcome == core.DecisionAllowed) != (verbErr == nil) {
							t.Fatalf("projection %+v and verb error %v disagree", *got, verbErr)
						}
						want := role.reason
						if !protected && role.name == "developer" {
							want = ""
						}
						if got.Reason != want {
							t.Errorf("%s reason = %q, want %q", action, got.Reason, want)
						}
					})
				}
			}
		}
	}
}

// w31/161: creating or deleting a workspace-scoped env group linked to a
// service in a protected environment modifies that service's env vars and
// triggers a rollout, so it requires a workspace Admin just like LinkService /
// UnlinkService.
func TestWorkspaceEnvGroupCreateWithProtectedServiceNeedsAdmin(t *testing.T) {
	for _, tc := range []struct {
		name      string
		authz     core.Checker
		serviceID string
		wantAdmin bool
	}{
		{"developer/protected", developer, "web", true},
		{"admin/protected", nil, "web", false},
		{"developer/unprotected", developer, "staging", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			web, staging := sampleApp("web"), sampleApp("staging")
			web.Labels[core.LabelEnvironment] = prodEnv
			staging.Labels[core.LabelEnvironment] = "env-staging"
			svc := newService(newFakeStore(), web, staging)
			svc.Protection = protectionStatuses{
				prodEnv:       core.ProtectedStatusProtected,
				"env-staging": core.ProtectedStatusUnprotected,
			}
			svc.Authz = tc.authz

			_, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{
				Name:       "ws-shared",
				ServiceIDs: []string{tc.serviceID},
				EnvVars:    []CreateEnvVarInput{{Key: "INJECTED", Value: "v1", ValueSet: true}},
			})
			if tc.wantAdmin {
				if !adminOnlyRefusal(err) {
					t.Fatalf("CreateEnvGroup(%s) = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", tc.serviceID, err)
				}
				svc.Authz = nil
				groups, listErr := svc.ListEnvGroups(testCtx(), "")
				if listErr != nil || len(groups) != 0 {
					t.Fatalf("refused create left groups=%+v err=%v", groups, listErr)
				}
				gotApp, appErr := svc.GetApp(testCtx(), core.RelCanView, "web")
				if appErr != nil {
					t.Fatal(appErr)
				}
				if len(gotApp.Spec.EnvFromSecrets) != 0 || gotApp.Spec.RestartedAt != "" {
					t.Fatalf("refused create mutated protected app: EnvFromSecrets=%v RestartedAt=%q", gotApp.Spec.EnvFromSecrets, gotApp.Spec.RestartedAt)
				}
				return
			}
			if err != nil {
				t.Fatalf("CreateEnvGroup(%s) by allowed caller: %v", tc.serviceID, err)
			}
		})
	}
}

func TestWorkspaceEnvGroupDeleteLinkedToProtectedServiceNeedsAdmin(t *testing.T) {
	for _, tc := range []struct {
		name      string
		authz     core.Checker
		serviceID string
		wantAdmin bool
	}{
		{"developer/protected", developer, "web", true},
		{"admin/protected", nil, "web", false},
		{"developer/unprotected", developer, "staging", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			web, staging := sampleApp("web"), sampleApp("staging")
			web.Labels[core.LabelEnvironment] = prodEnv
			staging.Labels[core.LabelEnvironment] = "env-staging"
			svc := newService(newFakeStore(), web, staging)
			group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{
				Name:       "ws-linked",
				ServiceIDs: []string{tc.serviceID},
				EnvVars:    []CreateEnvVarInput{{Key: "SHARED", Value: "v1", ValueSet: true}},
			})
			if err != nil {
				t.Fatalf("setup create: %v", err)
			}
			svc.Protection = protectionStatuses{
				prodEnv:       core.ProtectedStatusProtected,
				"env-staging": core.ProtectedStatusUnprotected,
			}
			svc.Authz = tc.authz

			acts, err := svc.ActionCapabilities(testCtx(), group.ID)
			if err != nil {
				t.Fatalf("ActionCapabilities: %v", err)
			}
			var delAct *core.ActionDecision
			for i := range acts {
				if acts[i].Action == core.ActionDelete {
					delAct = &acts[i]
				}
			}
			if delAct == nil {
				t.Fatalf("missing ActionDelete in %+v", acts)
			}

			err = svc.DeleteEnvGroup(testCtx(), group.ID)
			if tc.wantAdmin {
				if !adminOnlyRefusal(err) {
					t.Fatalf("DeleteEnvGroup = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
				}
				if delAct.Outcome != core.DecisionDenied || delAct.Reason != core.ReasonProtectedEnvironmentAdmin {
					t.Fatalf("ActionDelete = %+v, want denied/%s", *delAct, core.ReasonProtectedEnvironmentAdmin)
				}
				svc.Authz = nil
				after, getErr := svc.GetEnvGroup(testCtx(), group.ID)
				if getErr != nil || !slices.Equal(after.ServiceLinks, []string{tc.serviceID}) {
					t.Fatalf("refused delete mutated group: %+v (%v)", after, getErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("DeleteEnvGroup by allowed caller: %v", err)
			}
			if delAct.Outcome != core.DecisionAllowed {
				t.Fatalf("ActionDelete = %+v, want allowed", *delAct)
			}
		})
	}
}
