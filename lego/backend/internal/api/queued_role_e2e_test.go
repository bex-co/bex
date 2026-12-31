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

package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// While OpenFGA has not taken a member's new role, REAL Postgres and REAL
// OpenFGA answer for the role that is recorded: an Admin on the way down acts as
// one on no surface, an Admin whose Admin role is owed again notices nothing,
// and once the role is applied each holds exactly what it gives.
func TestAQueuedRoleHoldsOnEverySurfaceE2E(t *testing.T) {
	const pending = "your workspace role change is still being applied"
	r := newDeleteRace(t)
	schema, err := r.srv.newSchema()
	r.must(err)
	r.srv.schema = schema
	r.seat("admin")
	member := core.Identity{Subject: r.member, Method: core.MethodSession, Human: true}

	graphql := func(query string) string {
		out := graphqlDo(t, r.srv, member, query)
		if out["errors"] == nil {
			return ""
		}
		return fmt.Sprint(out["errors"])
	}
	rest := func(method, path, body string) string {
		if rec := e2eCall(r.mux, r.ctx, r.member, method, path, body); rec.Code >= 400 {
			return rec.Body.String()
		}
		return ""
	}
	tool := func(name string, args map[string]any) string {
		args["workspaceId"] = r.ws.ID
		if res := mcpCall(t, r.srv, member, name, args); res.IsError {
			return mcpText(res)
		}
		return ""
	}
	n := 0
	// Each answers "" when it was allowed, and its refusal otherwise.
	manage := map[string]func() string{
		"GraphQL renames the workspace": func() string {
			n++
			return graphql(fmt.Sprintf(`mutation { renameWorkspace(id: %q, name: "renamed %d") { id } }`, r.ws.ID, n))
		},
		"REST changes a member's role": func() string {
			return rest(http.MethodPatch, "/v1/workspaces/"+r.ws.ID+"/members/"+r.admin, `{"role":"ADMIN"}`)
		},
		"MCP changes a member's role": func() string {
			return tool("change_workspace_member_role", map[string]any{"userId": r.admin, "role": "ADMIN"})
		},
	}
	billing := map[string]func() string{
		"REST sets the billing email": func() string {
			return rest(http.MethodPut, "/v1/workspaces/"+r.ws.ID+"/billing/email", `{"email":"bills@example.com"}`)
		},
		"MCP sets the billing email": func() string {
			return tool("update_billing_email", map[string]any{"email": "bills@example.com"})
		},
	}
	deletes := func() string {
		ws, err := r.st.GetTenant(r.ctx, r.ws.ID)
		r.must(err)
		return graphql(fmt.Sprintf(`mutation { deleteWorkspace(id: %q, confirmation: %q) }`, r.ws.ID, workspaces.DeleteConfirmation(ws.Label())))
	}
	expect := func(when string, calls map[string]func() string, refusal string) {
		t.Helper()
		for what, call := range calls {
			switch got := call(); {
			case refusal == "" && got != "":
				t.Errorf("%s: %s = %s, want it allowed", when, what, got)
			case refusal != "" && !strings.Contains(got, refusal):
				t.Errorf("%s: %s = %q, want a refusal with %q", when, what, got, refusal)
			}
		}
	}

	expect("an Admin", manage, "")
	expect("an Admin", billing, "")

	for _, role := range []string{"viewer", "billing", "admin"} {
		// The row and the queue move, and OpenFGA keeps the Admin tuple.
		r.grant(r.member, "admin")
		r.must(r.st.UpdateMemberRole(r.ctx, r.ws.ID, r.member, role))
		queued := "queued as " + role
		manageRefusal, billingRefusal := pending, pending
		if role == "admin" {
			manageRefusal = ""
		}
		if role != "viewer" {
			billingRefusal = ""
		}
		expect(queued, manage, manageRefusal)
		expect(queued, billing, billingRefusal)
		if manageRefusal != "" {
			expect(queued, map[string]func() string{"GraphQL deletes the workspace": deletes}, pending)
		}

		// The same change again finishes it, as the repair does.
		if _, err := r.srv.Members.ChangeRole(r.asAdmin(), r.ws.ID, r.member, role); err != nil {
			t.Fatal(err)
		}
		if manageRefusal != "" {
			manageRefusal = "forbidden"
		}
		if billingRefusal != "" {
			billingRefusal = "forbidden"
		}
		expect("settled as "+role, manage, manageRefusal)
		expect("settled as "+role, billing, billingRefusal)
	}
	if got := deletes(); got != "" {
		t.Fatalf("the Admin deletes the workspace = %s, want it gone", got)
	}
}
