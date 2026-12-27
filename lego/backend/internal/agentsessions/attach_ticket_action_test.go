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

package agentsessions

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/agentsessionticket"
	"github.com/bex-co/bex/lego/backend/internal/core"
)

// An action that is neither read nor turn is the caller's mistake on every
// surface, never an internal error (w34-routine/211).
func TestAttachTicketUnknownActionIsABadRequest(t *testing.T) {
	const want = "action: must be 'read' or 'turn'"
	svc, _, _, id := steerableFixture(t)

	if _, err := svc.AttachTicket(caller("alice"), id, "bogus"); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("AttachTicket(bogus) = %v, want ErrBadRequest", err)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/agent-sessions/"+id+"/attach-ticket?action=bogus", nil).WithContext(caller("alice")))
	if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), want) {
		t.Errorf("REST = %d %s, want 400 naming the two actions", rec.Code, rec.Body)
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{
		Schema: schema, Context: caller("alice"),
		RequestString: `mutation { attachAgentSession(id: "` + id + `", action: "bogus") { id } }`,
	})
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, core.ErrBadRequest.Error()) {
		t.Errorf("GraphQL errors = %v, want one bad request", res.Errors)
	}
	// A blank action is refused too, as MCP's enum refuses it (w7/m1092).
	res = graphql.Do(graphql.Params{
		Schema: schema, Context: caller("alice"),
		RequestString: `mutation { attachAgentSession(id: "` + id + `", action: "") { id } }`,
	})
	if len(res.Errors) != 1 || !strings.Contains(res.Errors[0].Message, want) {
		t.Errorf("GraphQL blank action errors = %v, want one naming the two actions", res.Errors)
	}

	// MCP's schema refuses it before the call; an omitted action still reads.
	client := newMCPClient(t, caller("alice"), svc)
	bogus := callTool(t, client, "alice", "attach_agent_session", map[string]any{"id": id, "action": "bogus"})
	if text := toolText(bogus, 0); !bogus.IsError || !strings.Contains(text, "enum") {
		t.Errorf("MCP bogus: isError=%v text=%q, want the schema's enum refusal", bogus.IsError, text)
	}
	if omitted := callTool(t, client, "alice", "attach_agent_session", map[string]any{"id": id}); omitted.IsError {
		t.Errorf("MCP omitted action = %s, want a read ticket", toolText(omitted, 0))
	}
}

// Both mints decide uncached: a cached allow with an authoritative deny gets
// no ticket.
func TestTicketMintsDecideUncached(t *testing.T) {
	t.Run("attach", func(t *testing.T) {
		svc, _, _, id := steerableFixture(t)
		svc.Authz = &freshDenyFGA{svc.Authz.(*fakeFGA)}
		for _, action := range []string{agentsessionticket.ActionRead, agentsessionticket.ActionTurn} {
			if view, err := svc.AttachTicket(caller("alice"), id, action); !errors.Is(err, core.ErrForbidden) || view.Ticket != "" {
				t.Errorf("%s = ticket %q, %v; want forbidden and none", action, view.Ticket, err)
			}
		}
	})
	t.Run("shell", func(t *testing.T) {
		svc, st, _, id := terminalFixture(t)
		row := st.rows[id]
		row.SandboxID = "os-up" // up, so no resume makes a fresh check of its own
		st.rows[id] = row
		svc.Authz = freshDenyingChecker{vsChecker{allow: map[string]bool{"alice": true}}}
		if view, err := svc.CreateShellSession(caller("alice"), id); !errors.Is(err, core.ErrForbidden) || view.Ticket != "" {
			t.Errorf("shell = ticket %q, %v; want forbidden and none", view.Ticket, err)
		}
	})
}
