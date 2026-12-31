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
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/workspaces"
)

// memberCalls calls the rig's server as its member on REST, GraphQL and MCP. Each
// call answers "" when it was allowed, and its refusal otherwise.
type memberCalls struct {
	*deleteRace
	as core.Identity
}

func newMemberCalls(t *testing.T) *memberCalls {
	r := newDeleteRace(t)
	schema, err := r.srv.newSchema()
	r.must(err)
	r.srv.schema = schema
	return &memberCalls{deleteRace: r, as: core.Identity{Subject: r.member, Method: core.MethodSession, Human: true}}
}

func (s *memberCalls) graphql(query string) string {
	out := graphqlDo(s.t, s.srv, s.as, query)
	if out["errors"] == nil {
		return ""
	}
	return fmt.Sprint(out["errors"])
}

func (s *memberCalls) rest(method, path, body string) string {
	if rec := e2eCall(s.mux, s.ctx, s.member, method, path, body); rec.Code >= 400 {
		return rec.Body.String()
	}
	return ""
}

func (s *memberCalls) tool(name string, args map[string]any) string {
	args["workspaceId"] = s.ws.ID
	if res := mcpCall(s.t, s.srv, s.as, name, args); res.IsError {
		return mcpText(res)
	}
	return ""
}

// expect makes each call and wants refusal in its answer, or "" for a yes.
func (s *memberCalls) expect(when string, calls map[string]func() string, refusal string) {
	s.t.Helper()
	for what, call := range calls {
		switch got := call(); {
		case refusal == "" && got != "":
			s.t.Errorf("%s: %s = %s, want it allowed", when, what, got)
		case refusal != "" && !strings.Contains(got, refusal):
			s.t.Errorf("%s: %s = %q, want a refusal with %q", when, what, got, refusal)
		}
	}
}

const rolePending = "your workspace role change is still being applied"

// While OpenFGA has not taken a member's new role, REAL Postgres and REAL
// OpenFGA answer for the role that is recorded: an Admin on the way down acts as
// one on no surface, an Admin whose Admin role is owed again notices nothing,
// and once the role is applied each holds exactly what it gives.
func TestAQueuedRoleHoldsOnEverySurfaceE2E(t *testing.T) {
	r := newMemberCalls(t)
	r.seat("admin")
	n := 0
	manage := map[string]func() string{
		"GraphQL renames the workspace": func() string {
			n++
			return r.graphql(fmt.Sprintf(`mutation { renameWorkspace(id: %q, name: "renamed %d") { id } }`, r.ws.ID, n))
		},
		"REST changes a member's role": func() string {
			return r.rest(http.MethodPatch, "/v1/workspaces/"+r.ws.ID+"/members/"+r.admin, `{"role":"ADMIN"}`)
		},
		"MCP changes a member's role": func() string {
			return r.tool("change_workspace_member_role", map[string]any{"userId": r.admin, "role": "ADMIN"})
		},
	}
	billing := map[string]func() string{
		"REST sets the billing email": func() string {
			return r.rest(http.MethodPut, "/v1/workspaces/"+r.ws.ID+"/billing/email", `{"email":"bills@example.com"}`)
		},
		"MCP sets the billing email": func() string {
			return r.tool("update_billing_email", map[string]any{"email": "bills@example.com"})
		},
	}
	deletes := func() string {
		ws, err := r.st.GetTenant(r.ctx, r.ws.ID)
		r.must(err)
		return r.graphql(fmt.Sprintf(`mutation { deleteWorkspace(id: %q, confirmation: %q) }`, r.ws.ID, workspaces.DeleteConfirmation(ws.Label())))
	}
	r.expect("an Admin", manage, "")
	r.expect("an Admin", billing, "")

	for _, role := range []string{"viewer", "billing", "admin"} {
		// The row and the queue move, and OpenFGA keeps the Admin tuple.
		r.grant(r.member, "admin")
		r.must(r.st.UpdateMemberRole(r.ctx, r.ws.ID, r.member, role))
		queued := "queued as " + role
		manageRefusal, billingRefusal := rolePending, rolePending
		if role == "admin" {
			manageRefusal = ""
		}
		if role != "viewer" {
			billingRefusal = ""
		}
		r.expect(queued, manage, manageRefusal)
		r.expect(queued, billing, billingRefusal)
		if manageRefusal != "" {
			r.expect(queued, map[string]func() string{"GraphQL deletes the workspace": deletes}, rolePending)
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
		r.expect("settled as "+role, manage, manageRefusal)
		r.expect("settled as "+role, billing, billingRefusal)
	}
	if got := deletes(); got != "" {
		t.Fatalf("the Admin deletes the workspace = %s, want it gone", got)
	}
}

// A member whose change to Viewer is still queued keeps nothing that a Viewer
// lacks, with REAL Postgres and REAL OpenFGA, which still has the role before:
// no service is created, no secret read and no shell opened, on any surface,
// and their capabilities say so. What a Viewer may do works.
func TestAMemberWhoseRoleWasLoweredHoldsTheNewOneE2E(t *testing.T) {
	r := newMemberCalls(t)
	r.seat("developer")
	run := strings.ToLower(uniqueRunSuffix())
	rec := e2eCall(r.mux, r.ctx, r.member, http.MethodPost, "/v1/services", imageService(r.ws.ID, "web-"+run))
	var created struct{ Service struct{ ID string } }
	if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &created) != nil || created.Service.ID == "" {
		t.Fatalf("a Developer creates a service: %d %s", rec.Code, rec.Body)
	}
	web := created.Service.ID
	n := 0
	name := func() string { n++; return fmt.Sprintf("more-%s-%d", run, n) }
	developers := map[string]func() string{
		"REST creates a service": func() string {
			return r.rest(http.MethodPost, "/v1/services", imageService(r.ws.ID, name()))
		},
		"GraphQL creates a service": func() string {
			return r.graphql(fmt.Sprintf(`mutation { createService(name: %q, ownerId: %q, image: "nginx", plan: "starter") { id } }`, name(), r.ws.ID))
		},
		"MCP creates a service": func() string {
			return r.tool("create_web_service", map[string]any{"name": name(), "image": "nginx", "runtime": "image", "plan": "starter"})
		},
		"REST reads the secrets":    func() string { return r.rest(http.MethodGet, "/v1/services/"+web+"/env-vars", "") },
		"GraphQL reads the secrets": func() string { return r.graphql(fmt.Sprintf(`{ envVars(serviceId: %q) { cursor } }`, web)) },
		"MCP reads the secrets":     func() string { return r.tool("list_env_vars", map[string]any{"serviceId": web}) },
	}
	viewers := map[string]func() string{
		"REST lists the services":     func() string { return r.rest(http.MethodGet, "/v1/services?ownerId="+r.ws.ID, "") },
		"GraphQL reads the service":   func() string { return r.graphql(fmt.Sprintf(`{ service(id: %q) { id } }`, web)) },
		"MCP lists the services":      func() string { return r.tool("list_services", map[string]any{}) },
		"REST lists their own keys":   func() string { return r.rest(http.MethodGet, "/v1/ssh-keys", "") },
		"REST reads the event stream": func() string { return r.rest(http.MethodGet, "/v1/services/"+web+"/events", "") },
	}
	// A shell needs a running instance, which this rig has none of: whoever may
	// open one is told so, and nobody else gets that far.
	shells := map[string]func() string{
		"the web shell": func() string {
			return r.graphql(fmt.Sprintf(`mutation { createShellSession(id: %q) { ticket } }`, web))
		},
		"SSH": func() string {
			ctx := core.WithIdentity(r.ctx, core.Identity{Subject: r.member, Method: core.MethodSSH})
			_, err := r.srv.Apps.ResolveSSHSession(ctx, web)
			return fmt.Sprint(err)
		},
	}
	capabilities := func() (held []string) {
		caps, err := r.srv.Members.Capabilities(core.WithIdentity(r.ctx, r.as), r.ws.ID, false)
		r.must(err)
		for _, grant := range caps.Grants {
			if grant.Outcome == core.DecisionAllowed {
				held = append(held, grant.Action)
			}
		}
		slices.Sort(held)
		return held
	}
	viewerHolds := []string{core.RelCanView, core.RelCanViewActivity}

	r.expect("a Developer", developers, "")
	r.expect("a Developer", viewers, "")
	for what, open := range shells {
		if got := open(); strings.Contains(got, "forbidden") {
			t.Errorf("a Developer opens %s = %s, want no 403", what, got)
		}
	}

	// The row and the queue move, and OpenFGA keeps the Developer tuple.
	r.must(r.st.UpdateMemberRole(r.ctx, r.ws.ID, r.member, "viewer"))
	r.srv.Members.AnyRoleQueued = core.GlanceAtRoleQueue(r.st.AnyRoleQueued) // as once its last look has aged
	r.expect("queued as viewer", developers, rolePending)
	r.expect("queued as viewer", shells, rolePending)
	r.expect("queued as viewer", viewers, "")
	if held := capabilities(); !slices.Equal(held, viewerHolds) {
		t.Errorf("queued as viewer: capabilities %v, want %v", held, viewerHolds)
	}

	// The same change again finishes it, as the repair does.
	if _, err := r.srv.Members.ChangeRole(r.asAdmin(), r.ws.ID, r.member, "viewer"); err != nil {
		t.Fatal(err)
	}
	r.expect("settled as viewer", developers, "forbidden")
	r.expect("settled as viewer", shells, "forbidden")
	r.expect("settled as viewer", viewers, "")

	// A role on its way up takes nothing away, and gives nothing early.
	r.must(r.st.UpdateMemberRole(r.ctx, r.ws.ID, r.member, "developer"))
	r.expect("queued as developer", viewers, "")
	r.expect("queued as developer", developers, "forbidden")
	r.grant(r.member, "developer")
	r.expect("queued as developer, which OpenFGA has", developers, "")
}

func imageService(workspaceID, name string) string {
	return fmt.Sprintf(`{"type":"web_service","name":%q,"image":{"imagePath":"nginx"},"ownerId":%q,"serviceDetails":{"plan":"starter"}}`, name, workspaceID)
}
