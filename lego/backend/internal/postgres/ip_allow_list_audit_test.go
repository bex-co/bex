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
	"net/http"
	"slices"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestIPAllowListChangeRecordsItsOwnVerb is w8-routine/433: Render's audit log
// records UpdateIPAllowListEvent when a Postgres database's IP allow list
// changes, and bex maps postgres.SetIPAllowList onto it. Every entry point
// delegated to UpdatePostgres, so the only row was the generic
// postgres.UpdatePostgres, which the REST list hides by default. Each surface
// that changes the rules in effect now records one postgres.SetIPAllowList
// row naming the database; an unchanged list, a dry run and a refused change
// record none.
func TestIPAllowListChangeRecordsItsOwnVerb(t *testing.T) {
	setup := func(t *testing.T) (*Service, *webhookAuditSink) {
		t.Helper()
		svc, _, _ := protectedReadyDatabase(t, false)
		sink := &webhookAuditSink{}
		svc.Audit = sink
		return svc, sink
	}
	rest := func(method, path, body string) func(*testing.T, *Service) {
		return func(t *testing.T, svc *Service) {
			if rec := serveREST(svc, method, path, body); rec.Code != http.StatusOK {
				t.Fatalf("%s %s %s: %d %s", method, path, body, rec.Code, rec.Body)
			}
		}
	}
	gql := func(query string) func(*testing.T, *Service) {
		return func(t *testing.T, svc *Service) {
			schema := newPostgresMutationSchema(t, svc)
			if res := graphql.Do(graphql.Params{Schema: schema, RequestString: query, Context: context.Background()}); len(res.Errors) > 0 {
				t.Fatalf("GraphQL errors: %v", res.Errors)
			}
		}
	}
	mcpCall := func(args map[string]any) func(*testing.T, *Service) {
		return func(t *testing.T, svc *Service) {
			session := newPostgresMCPClient(t, svc)
			res, err := session.CallTool(context.Background(), &mcp.CallToolParams{Name: "update_postgres", Arguments: args})
			if err != nil || res.IsError {
				t.Fatalf("MCP update_postgres %v: err=%v res=%+v", args, err, res)
			}
		}
	}

	changes := []struct {
		name  string
		write func(*testing.T, *Service)
	}{
		{"REST PATCH a new list", rest(http.MethodPatch, "/v1/postgres/dpg-orders", `{"ipAllowList":[{"cidrBlock":"10.1.0.0/16","description":"b"}]}`)},
		{"REST PATCH clears the list", rest(http.MethodPatch, "/v1/postgres/dpg-orders", `{"ipAllowList":[]}`)},
		{"REST PATCH a new description", rest(http.MethodPatch, "/v1/postgres/dpg-orders", `{"ipAllowList":[{"cidrBlock":"203.0.113.0/24","description":"home"}]}`)},
		{"REST PATCH turns external access off", rest(http.MethodPatch, "/v1/postgres/dpg-orders", `{"public":false}`)},
		{"REST PUT ip-allow-list", rest(http.MethodPut, "/v1/postgres/dpg-orders/ip-allow-list", `{"cidrs":["10.2.0.0/16"]}`)},
		{"GraphQL setDatabaseIpAllowList", gql(`mutation { setDatabaseIpAllowList(id: "dpg-orders", entries: [{cidrBlock: "10.0.0.0/8", description: "private"}]) { id } }`)},
		{"MCP update_postgres", mcpCall(map[string]any{"postgresId": "dpg-orders", "ipAllowList": []map[string]any{{"cidrBlock": "10.0.0.0/8", "description": "private"}}})},
	}
	for _, tc := range changes {
		t.Run(tc.name, func(t *testing.T) {
			svc, sink := setup(t)
			tc.write(t, svc)
			got := allowedAuditEvents(sink.events)
			if len(got) != 1 {
				t.Fatalf("allowed rows = %+v, want one %s", got, core.AuditVerbPostgresIPAllowListChanged)
			}
			if ev := got[0]; ev.Verb != core.AuditVerbPostgresIPAllowListChanged ||
				ev.Target != core.DatabaseTarget("dpg-orders") || ev.TargetName != "orders" {
				t.Fatalf("row = %+v, want %s naming dpg-orders (orders)", ev, core.AuditVerbPostgresIPAllowListChanged)
			}
		})
	}

	unchanged := []struct {
		name  string
		write func(*testing.T, *Service)
	}{
		{"REST PATCH the same list", rest(http.MethodPatch, "/v1/postgres/dpg-orders", `{"ipAllowList":[{"cidrBlock":"203.0.113.0/24","description":"office"}]}`)},
		{"REST PATCH a dry run", rest(http.MethodPatch, "/v1/postgres/dpg-orders", `{"dryRun":true,"ipAllowList":[{"cidrBlock":"10.0.0.0/8"}]}`)},
		{"REST PATCH a rename only", rest(http.MethodPatch, "/v1/postgres/dpg-orders", `{"name":"orders-2"}`)},
	}
	for _, tc := range unchanged {
		t.Run(tc.name, func(t *testing.T) {
			svc, sink := setup(t)
			tc.write(t, svc)
			for _, ev := range sink.events {
				if ev.Verb == core.AuditVerbPostgresIPAllowListChanged {
					t.Fatalf("recorded %+v for a write that left the rules in effect as they were", ev)
				}
			}
		})
	}

	t.Run("a refused change records no allowed row", func(t *testing.T) {
		svc, _, _ := protectedReadyDatabase(t, true)
		svc.Authz = denyWorkspaceManage{}
		sink := &webhookAuditSink{}
		svc.Audit = sink
		if _, err := svc.SetIPAllowList(ctxAsCaller(), "dpg-orders", slices.Clone(newRules)); !adminOnlyRefusal(err) {
			t.Fatalf("SetIPAllowList by a non-admin in a protected environment = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		assertNoAllowedAudit(t, sink, "refused SetIPAllowList")
	})

	// The dedicated verb's own authorization names it, so a caller refused
	// there reads UpdateIPAllowListEvent with status error, as a web service's
	// refused apps.SetIPAllowList does.
	t.Run("a denied caller's row names the verb", func(t *testing.T) {
		svc, sink := setup(t)
		svc.Authz = &fakeChecker{allow: false}
		if _, err := svc.SetIPAllowList(ctxAsCaller(), "dpg-orders", slices.Clone(newRules)); !errors.Is(err, core.ErrForbidden) && !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("SetIPAllowList by a denied caller = %v, want forbidden or not found", err)
		}
		if len(sink.events) == 0 {
			t.Fatal("a denied SetIPAllowList recorded no row")
		}
		for _, ev := range sink.events {
			if ev.Verb != core.AuditVerbPostgresIPAllowListChanged || ev.Outcome != core.AuditDenied {
				t.Fatalf("denied row = %+v, want a denied %s", ev, core.AuditVerbPostgresIPAllowListChanged)
			}
		}
	})
}
