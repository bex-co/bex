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

package postgres

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// adminOnlyRefusal reports err as the coded refusal a protected environment
// gives a non-Admin (w4/m594): 403, PROTECTED_ENVIRONMENT_ADMIN_REQUIRED, and
// the environment's public id in params.
func adminOnlyRefusal(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == core.ProtectedPlacementCode &&
		errors.Is(err, core.ErrForbidden) && coded.Params["environmentId"] == "env-production"
}

// protectedReadyDatabase is seedDatabase's Ready public database, a member of
// env-production (protected unless protected is false), with saved rules.
func protectedReadyDatabase(t *testing.T, protected bool) (*Service, client.Client, *fakeProtectionStore) {
	t.Helper()
	svc, cl, store := protectedPostgresService()
	seedDatabase(t, cl, "dpg-orders")
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-orders"}, &db); err != nil {
		t.Fatal(err)
	}
	db.Labels = map[string]string{core.LabelEnvironment: "env-production"}
	db.Spec.Name = "orders"
	db.Spec.IPAllowList = []appv1alpha1.IPAllowEntry{{CIDR: "203.0.113.0/24", Description: "office"}}
	if err := cl.Update(context.Background(), &db); err != nil {
		t.Fatal(err)
	}
	if !protected {
		store.statuses["env-production"] = core.ProtectedStatusUnprotected
	}
	return svc, cl, store
}

func storedAllowList(t *testing.T, cl client.Client) []appv1alpha1.IPAllowEntry {
	t.Helper()
	var db appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-orders"}, &db); err != nil {
		t.Fatal(err)
	}
	return db.Spec.IPAllowList
}

var newRules = []core.IPAllowListEntry{{CIDRBlock: "198.51.100.0/24", Description: "vpn"}}

// Render: in a protected environment only Admins "view passwords or
// connection URLs for any Postgres" and "modify access control IPs" for it
// (render.com/docs/projects; w4/m594). Before, a Developer read both and
// changed the rules, as can_view_sensitive and can_operate let them anywhere.
func TestProtectedDatabaseCredentialsAndIPRulesNeedAnAdmin(t *testing.T) {
	verbs := []struct {
		name string
		run  func(*Service, context.Context) error
	}{
		{"connection info", func(s *Service, ctx context.Context) error {
			_, err := s.PostgresConnectionInfo(ctx, "dpg-orders")
			return err
		}},
		{"create user", func(s *Service, ctx context.Context) error {
			_, err := s.CreateUser(ctx, "dpg-orders", "reporting")
			return err
		}},
		{"patch ipAllowList", func(s *Service, ctx context.Context) error {
			rules := slices.Clone(newRules)
			_, err := s.UpdatePostgres(ctx, "dpg-orders", PostgresPatch{IPAllowList: &rules})
			return err
		}},
		{"set ip allow list", func(s *Service, ctx context.Context) error {
			_, err := s.SetIPAllowList(ctx, "dpg-orders", slices.Clone(newRules))
			return err
		}},
		{"patch public off", func(s *Service, ctx context.Context) error {
			off := false
			_, err := s.UpdatePostgres(ctx, "dpg-orders", PostgresPatch{Public: &off})
			return err
		}},
		{"dry-run ipAllowList", func(s *Service, ctx context.Context) error {
			rules := slices.Clone(newRules)
			_, err := s.UpdatePostgresDryRun(ctx, "dpg-orders", PostgresPatch{IPAllowList: &rules})
			return err
		}},
		{"mixed patch: rename + ipAllowList", func(s *Service, ctx context.Context) error {
			rules, name := slices.Clone(newRules), "orders-2"
			_, err := s.UpdatePostgres(ctx, "dpg-orders", PostgresPatch{Name: &name, IPAllowList: &rules})
			return err
		}},
	}
	roles := []struct {
		name  string
		authz core.Checker
		admin bool
	}{{"admin", allowAllRelations{}, true}, {"developer", denyWorkspaceManage{}, false}}
	for _, verb := range verbs {
		for _, role := range roles {
			for _, protected := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/protected=%t", verb.name, role.name, protected), func(t *testing.T) {
					svc, cl, _ := protectedReadyDatabase(t, protected)
					svc.Authz = role.authz
					sink := &webhookAuditSink{}
					svc.Audit = sink

					err := verb.run(svc, ctxAsCaller())
					if role.admin || !protected {
						if err != nil {
							t.Fatalf("%s by an allowed caller: %v", verb.name, err)
						}
						return
					}
					if !adminOnlyRefusal(err) {
						t.Fatalf("%s by a Developer on a protected database = %v, want the coded admin-only refusal", verb.name, err)
					}
					if strings.Contains(err.Error(), "s3cret") {
						t.Errorf("the refusal leaked the password: %v", err)
					}
					if got := storedAllowList(t, cl); len(got) != 1 || got[0].CIDR != "203.0.113.0/24" {
						t.Errorf("a refused write changed the rules: %+v", got)
					}
					for _, ev := range sink.events {
						if ev.Verb == core.AuditVerbViewConnectionInfo {
							t.Errorf("a refused read recorded a credential view: %+v", ev)
						}
					}
				})
			}
		}
	}
}

// Re-sending the rules a read returned changes nothing, so it needs no Admin,
// and a patch that leaves the rules alone is not an access-control change.
func TestProtectedDatabaseUnchangedRulesAreOpen(t *testing.T) {
	svc, cl, _ := protectedReadyDatabase(t, true)
	svc.Authz = denyWorkspaceManage{}
	current, err := svc.GetIPAllowList(ctxAsCaller(), "dpg-orders")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetIPAllowList(ctxAsCaller(), "dpg-orders", current); err != nil {
		t.Fatalf("re-sending the stored rules: %v", err)
	}
	on := true
	if _, err := svc.UpdatePostgres(ctxAsCaller(), "dpg-orders", PostgresPatch{Public: &on}); err != nil {
		t.Fatalf("an already-public database's public=true: %v", err)
	}
	if got := storedAllowList(t, cl); len(got) != 1 || got[0].Description != "office" {
		t.Fatalf("the rules moved: %+v", got)
	}
	// A description is part of the rule: changing only it is a change.
	edited := []core.IPAllowListEntry{{CIDRBlock: "203.0.113.0/24", Description: "home"}}
	if _, err := svc.SetIPAllowList(ctxAsCaller(), "dpg-orders", edited); !adminOnlyRefusal(err) {
		t.Fatalf("a description change by a Developer = %v, want the coded admin-only refusal", err)
	}
}

// A protection status that cannot be read refuses the credential read and the
// rule change rather than letting them through.
func TestProtectedDatabaseGatesFailClosed(t *testing.T) {
	svc, _, _ := protectedReadyDatabase(t, true)
	svc.Authz = allowAllRelations{}
	svc.Protection = failingProtection{}
	if _, err := svc.PostgresConnectionInfo(ctxAsCaller(), "dpg-orders"); err == nil {
		t.Fatal("connection info with an unreadable protection status succeeded")
	}
	if _, err := svc.SetIPAllowList(ctxAsCaller(), "dpg-orders", slices.Clone(newRules)); err == nil {
		t.Fatal("an IP rule change with an unreadable protection status succeeded")
	}
}

// The refusal reaches REST as a 403 naming the action, on the Render route as
// on bex's own.
func TestProtectedDatabaseRefusalOverREST(t *testing.T) {
	svc, _, _ := protectedReadyDatabase(t, true)
	svc.Authz = denyWorkspaceManage{}
	for _, tc := range []struct{ method, path, body string }{
		{http.MethodGet, "/v1/postgres/dpg-orders/connection-info", ""},
		{http.MethodPatch, "/v1/postgres/dpg-orders", `{"ipAllowList":[{"cidrBlock":"198.51.100.0/24","description":"vpn"}]}`},
	} {
		got := serveREST(svc, tc.method, tc.path, tc.body)
		if got.Code != http.StatusForbidden || !strings.Contains(got.Body.String(), core.ProtectedPlacementCode) ||
			strings.Contains(got.Body.String(), "s3cret") {
			t.Errorf("%s %s = %d %s, want 403 %s", tc.method, tc.path, got.Code, got.Body.String(), core.ProtectedPlacementCode)
		}
	}
}

// The projection says what the verbs do (w4/m594): for an Admin, a Developer
// and a Viewer, on a protected and an unprotected member, view_connection_info,
// update_ip_allow_list and delete (w4/724) read allowed exactly when the verb
// succeeds, a protected Developer's refusal is named, and a Viewer reads the
// role reason. Before w4/724 there was no delete row, and the dashboard gated
// Delete on can_create, which a Developer holds.
func TestActionCapabilities_CredentialsAndIPRulesAgreeWithTheVerbs(t *testing.T) {
	roles := []struct {
		name   string
		authz  core.Checker
		reason string // the projection's reason on a protected member, "" when allowed
	}{
		{"admin", allowAllRelations{}, ""},
		{"developer", denyWorkspaceManage{}, core.ReasonProtectedEnvironmentAdmin},
		{"viewer", viewerOnly{}, core.ReasonInsufficientPermission},
	}
	verbs := map[string]func(*Service, context.Context) error{
		core.ActionViewConnectionInfo: func(s *Service, ctx context.Context) error {
			_, err := s.PostgresConnectionInfo(ctx, "dpg-orders")
			return err
		},
		core.ActionManageCredentials: func(s *Service, ctx context.Context) error {
			_, err := s.CreateCredential(ctx, "dpg-orders", "rotated_cap")
			return err
		},
		core.ActionUpdateIPAllowList: func(s *Service, ctx context.Context) error {
			_, err := s.SetIPAllowList(ctx, "dpg-orders", slices.Clone(newRules))
			return err
		},
		core.ActionDelete: func(s *Service, ctx context.Context) error {
			return s.DeletePostgres(ctx, "dpg-orders")
		},
	}
	for _, role := range roles {
		for _, protected := range []bool{true, false} {
			for action, verb := range verbs {
				t.Run(fmt.Sprintf("%s/%s/protected=%t", role.name, action, protected), func(t *testing.T) {
					svc, _, store := protectedReadyDatabase(t, protected)
					svc.Authz = role.authz
					ctx := ctxAsCaller()
					acts, err := svc.ActionCapabilities(ctx, "dpg-orders")
					if err != nil {
						t.Fatal(err)
					}
					if role.name != "viewer" && store.calls != 1 {
						t.Errorf("projection read protection %d times, want once for every row", store.calls)
					}
					got := actionByID(t, acts, action)
					verbErr := verb(svc, ctx)
					if (got.Outcome == core.DecisionAllowed) != (verbErr == nil) {
						t.Fatalf("projection %+v and verb error %v disagree", got, verbErr)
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

// viewerOnly is a Viewer in the role ladder: it may view and nothing more.
type viewerOnly struct{}

func (viewerOnly) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation == core.RelCanView, nil
}

type countingExportSigner struct{ calls int }

func (s *countingExportSigner) Presign(_ context.Context, _ *appv1alpha1.Database, st appv1alpha1.DatabaseExportStatus, _ time.Duration) (string, error) {
	s.calls++
	return "https://exports.example/" + st.ID, nil
}

// w34-routine/347, 217, 261: on a protected-environment database, credential
// mutations (CreateCredential, DeleteCredential, DeleteUser) and owner-secret
// data/dump/query-text endpoints (ExecuteQuery read/write, Query, ListExports
// with URLs, Processes, TopQueries) all refuse non-Admin Developers with 403
// PROTECTED_ENVIRONMENT_ADMIN_REQUIRED, while Admins on protected databases,
// Developers on unprotected databases, status-only ListExports
// (withoutExportURLs), and non-sensitive telemetry (Sizes, TableScans) succeed.
func TestProtectedDatabaseCredentialsSQLAndInsightsNeedAnAdmin(t *testing.T) {
	type probe struct {
		name  string
		setup func(*testing.T, *Service, client.Client)
		run   func(*Service, context.Context) error
		check func(*testing.T, *Service, client.Client, *int, *countingExportSigner)
	}
	seedExport := func(t *testing.T, cl client.Client) {
		t.Helper()
		var db appv1alpha1.Database
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-orders"}, &db); err != nil {
			t.Fatal(err)
		}
		exp := time.Now().UTC().Add(24 * time.Hour).Format(time.RFC3339)
		db.Spec.Exports = []appv1alpha1.DatabaseExportRequest{{ID: "exp-1", RequestedAt: time.Now().UTC().Format(time.RFC3339)}}
		db.Status.Exports = []appv1alpha1.DatabaseExportStatus{{ID: "exp-1", Phase: appv1alpha1.DatabaseExportAvailable, ExpiresAt: exp}}
		if err := cl.Update(context.Background(), &db); err != nil {
			t.Fatal(err)
		}
	}
	seedManagedUsers := func(t *testing.T, cl client.Client) {
		t.Helper()
		var db appv1alpha1.Database
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-orders"}, &db); err != nil {
			t.Fatal(err)
		}
		db.Spec.DefaultUser = "rotated"
		db.Spec.Users = []appv1alpha1.DatabaseUser{
			{Name: "rotated", SecretName: "dpg-orders-user-rot", OwnerPrivileges: true},
			{Name: "appuser", SecretName: "dpg-orders-user-app"},
		}
		db.Status.SecretName = db.ConnectionSecretName()
		if err := cl.Update(context.Background(), &db); err != nil {
			t.Fatal(err)
		}
	}

	probes := []probe{
		{
			name: "CreateCredential",
			run: func(s *Service, ctx context.Context) error {
				_, err := s.CreateCredential(ctx, "dpg-orders", "rotated_cred")
				return err
			},
			check: func(t *testing.T, _ *Service, cl client.Client, _ *int, _ *countingExportSigner) {
				var db appv1alpha1.Database
				if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-orders"}, &db); err != nil {
					t.Fatal(err)
				}
				if db.Spec.DefaultUser != "" || len(db.Spec.Users) != 0 {
					t.Errorf("refused CreateCredential mutated spec: default=%q users=%+v", db.Spec.DefaultUser, db.Spec.Users)
				}
			},
		},
		{
			name:  "DeleteUser",
			setup: func(t *testing.T, _ *Service, cl client.Client) { seedManagedUsers(t, cl) },
			run:   func(s *Service, ctx context.Context) error { return s.DeleteUser(ctx, "dpg-orders", "appuser") },
			check: func(t *testing.T, _ *Service, cl client.Client, _ *int, _ *countingExportSigner) {
				var db appv1alpha1.Database
				if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "dpg-orders"}, &db); err != nil {
					t.Fatal(err)
				}
				if len(db.Spec.Users) != 2 || len(db.Spec.DeletedUsers) != 0 {
					t.Errorf("refused DeleteUser mutated spec: users=%+v deleted=%v", db.Spec.Users, db.Spec.DeletedUsers)
				}
			},
		},
		{
			name:  "DeleteCredential managed user",
			setup: func(t *testing.T, _ *Service, cl client.Client) { seedManagedUsers(t, cl) },
			run: func(s *Service, ctx context.Context) error {
				_, err := s.DeleteCredential(ctx, "dpg-orders", "appuser")
				return err
			},
		},
		{
			name:  "DeleteCredential original owner",
			setup: func(t *testing.T, _ *Service, cl client.Client) { seedManagedUsers(t, cl) },
			run: func(s *Service, ctx context.Context) error {
				var db appv1alpha1.Database
				_ = s.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-orders"}, &db)
				_, err := s.DeleteCredential(ctx, "dpg-orders", db.Spec.EffectiveDatabaseUser(db.Name))
				return err
			},
		},
		{
			name: "ExecuteQuery write",
			run: func(s *Service, ctx context.Context) error {
				_, err := s.ExecuteQuery(ctx, "dpg-orders", "DROP TABLE t", true)
				return err
			},
		},
		{
			name: "ExecuteQuery read",
			run: func(s *Service, ctx context.Context) error {
				_, err := s.ExecuteQuery(ctx, "dpg-orders", "SELECT 1", false)
				return err
			},
		},
		{
			name: "Query (MCP)",
			run: func(s *Service, ctx context.Context) error {
				_, err := s.Query(ctx, "dpg-orders", "SELECT 1")
				return err
			},
		},
		{
			name:  "ListExports with URLs",
			setup: func(t *testing.T, _ *Service, cl client.Client) { seedExport(t, cl) },
			run: func(s *Service, ctx context.Context) error {
				_, err := s.ListExports(ctx, "dpg-orders")
				return err
			},
		},
		{
			name: "Processes",
			run: func(s *Service, ctx context.Context) error {
				_, err := s.Processes(ctx, "dpg-orders")
				return err
			},
		},
		{
			name: "TopQueries",
			run: func(s *Service, ctx context.Context) error {
				_, err := s.TopQueries(ctx, "dpg-orders")
				return err
			},
		},
	}

	roles := []struct {
		name  string
		authz core.Checker
		admin bool
	}{{"admin", allowAllRelations{}, true}, {"developer", denyWorkspaceManage{}, false}}

	for _, p := range probes {
		for _, role := range roles {
			for _, protected := range []bool{true, false} {
				t.Run(fmt.Sprintf("%s/%s/protected=%t", p.name, role.name, protected), func(t *testing.T) {
					svc, cl, _ := protectedReadyDatabase(t, protected)
					if p.setup != nil {
						p.setup(t, svc, cl)
					}
					svc.Authz = role.authz
					sqlCalls := 0
					svc.queryExecutor = func(_ context.Context, _, _ string, _ queryLimits, _ bool) (QueryResult, error) {
						sqlCalls++
						return QueryResult{}, nil
					}
					signer := &countingExportSigner{}
					svc.ExportSigner = signer

					err := p.run(svc, ctxAsCaller())
					if role.admin || !protected {
						if err != nil {
							t.Fatalf("%s by allowed caller: %v", p.name, err)
						}
						return
					}
					if !adminOnlyRefusal(err) {
						t.Fatalf("%s by Developer on protected DB = %v, want %s", p.name, err, core.ProtectedPlacementCode)
					}
					if sqlCalls != 0 {
						t.Errorf("%s executed SQL %d times after refusal, want 0", p.name, sqlCalls)
					}
					if signer.calls != 0 {
						t.Errorf("%s presigned %d export URLs after refusal, want 0", p.name, signer.calls)
					}
					if p.check != nil {
						p.check(t, svc, cl, &sqlCalls, signer)
					}
				})
			}
		}
	}

	// Controls: status-only ListExports (withoutExportURLs) and non-sensitive
	// telemetry insights (Sizes, TableScans) remain open to Developers on
	// protected databases.
	t.Run("developer controls remain open on protected DB", func(t *testing.T) {
		svc, cl, _ := protectedReadyDatabase(t, true)
		seedExport(t, cl)
		svc.Authz = denyWorkspaceManage{}
		signer := &countingExportSigner{}
		svc.ExportSigner = signer
		svc.queryExecutor = func(_ context.Context, _, _ string, _ queryLimits, _ bool) (QueryResult, error) {
			return QueryResult{Rows: [][]any{{int64(1024)}}}, nil
		}

		exports, err := svc.ListExports(withoutExportURLs(ctxAsCaller()), "dpg-orders")
		if err != nil || len(exports) != 1 || exports[0].URL != "" || signer.calls != 0 {
			t.Fatalf("withoutExportURLs ListExports = %+v, err=%v, signer=%d", exports, err, signer.calls)
		}
		if _, err := svc.Sizes(ctxAsCaller(), "dpg-orders"); err != nil {
			t.Fatalf("Sizes by Developer on protected DB: %v", err)
		}
		if _, err := svc.TableScans(ctxAsCaller(), "dpg-orders"); err != nil {
			t.Fatalf("TableScans by Developer on protected DB: %v", err)
		}
	})
}
