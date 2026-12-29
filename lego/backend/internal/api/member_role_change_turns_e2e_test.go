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
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// stoppableLifecycle is a sandbox runtime whose agents stop when asked.
type stoppableLifecycle struct{ apiNoopSessionLifecycle }

func (stoppableLifecycle) InterruptSessionTurn(context.Context, string, string, string, int) error {
	return nil
}

// TestARoleChangeEndsTheMembersAgentTurnsOnEverySurfaceE2E drives every verb
// that changes a member's role (Render's PATCH /v1/owners/{id}/members, bex's
// /v1/workspaces, GraphQL and MCP) through the composed server on real
// Postgres and OpenFGA: a role that may start no agent turn ends the member's
// running one, on a colleague's session here, and REST, GraphQL and MCP read
// the same phase, code and reason. A role that may start one ends nothing. A
// removal ends such a turn too.
func TestARoleChangeEndsTheMembersAgentTurnsOnEverySurfaceE2E(t *testing.T) {
	dbURI, fgaURL := os.Getenv("BEX_TEST_DB_URI"), os.Getenv("BEX_TEST_OPENFGA_URL")
	if dbURI == "" || fgaURL == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI and BEX_TEST_OPENFGA_URL not both set")
	}
	ctx := context.Background()
	if err := store.Migrate(dbURI); err != nil {
		t.Fatal(err)
	}
	pool, err := pgxpool.New(ctx, dbURI)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	st := store.NewPGStore(pool)
	run := uniqueRunSuffix()
	checker := authz.NewOpenFGAChecker(fgaURL, os.Getenv("BEX_TEST_OPENFGA_TOKEN"))
	roles := checker.(store.MembershipGranter)
	tuples := checker.(agentsessions.TupleWriter)
	admin := core.Identity{Subject: "admin-" + run, Method: core.MethodSession}
	ws, err := st.CreateWorkspace(ctx, "roleturns-"+run, store.PlanScale, admin.Subject)
	if err != nil {
		t.Fatal(err)
	}
	if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+admin.Subject, "admin"); err != nil {
		t.Fatal(err)
	}
	resolver := tenancy.NewTenantService(st, roles)
	base := &core.Base{Client: fakeClient(), Namespace: "default", Authz: checker, Workspace: resolver}
	srv := NewServer(base, Deps{
		Store: st, WorkspaceStore: st, MembersStore: st, MembersGranter: roles, MembersRevoker: roles, KeyBinder: resolver,
		AgentSessionStore: st, AgentSessionTuples: tuples,
		AgentSessionTicketSecret: []byte("01234567890123456789012345678901"),
		AgentSessionGatewayURL:   "https://gateway.example.test",
		AgentModelProxyURL:       "http://proxy.internal:8080",
	})
	srv.AgentSessions.Sandbox = stoppableLifecycle{}
	gated := srv.withScopeClassREST(srv.restHandler(), srv.restHandler())
	if srv.schema, err = srv.newSchema(); err != nil {
		t.Fatal(err)
	}
	rest := func(method, path, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		gated.ServeHTTP(rec, req.WithContext(core.WithIdentity(ctx, admin)))
		return rec
	}
	// runningTurn is a turn member started on the admin's session.
	runningTurn := func(member string) string {
		t.Helper()
		row, err := st.CreateAgentSession(ctx, store.AgentSession{WorkspaceID: ws.ID, Repo: "bex-co/example",
			AgentConfig: json.RawMessage(`{"agent":"claude","task":"qa"}`), InitialPrompt: "qa", CreatedBy: admin.Subject})
		if err != nil {
			t.Fatal(err)
		}
		if err := tuples.GrantAgentSessionWorkspace(ctx, row.ID, ws.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.FinalizeAgentSession(ctx, row.ID, agentsessions.PhaseCompleted, "", "", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := st.BeginAgentSessionTurn(ctx, row.ID, "go on", "redispatch", "redispatching", "redispatching", store.AgentAttachmentBinding{}, store.AgentTurnOutput{}, nil, nil, nil, member); err != nil {
			t.Fatal(err)
		}
		if _, err := st.RecordAgentSessionDispatch(ctx, row.ID, "sbx-"+row.ID, "running", "running", "redispatch", 2); err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	// read is the session's phase, code and reason as each surface answers them.
	read := func(id string) map[string][3]string {
		t.Helper()
		type view struct{ Phase, FailureReasonCode, FailureReason string }
		var viaREST, viaMCP view
		if rec := rest(http.MethodGet, "/v1/agent-sessions/"+id, ""); rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &viaREST) != nil {
			t.Fatalf("REST read: %d %s", rec.Code, rec.Body)
		}
		var gql struct {
			Data struct{ AgentSession view }
		}
		raw, _ := json.Marshal(graphqlDo(t, srv, admin, fmt.Sprintf(`{ agentSession(id: %q) { phase failureReasonCode failureReason } }`, id)))
		if err := json.Unmarshal(raw, &gql); err != nil {
			t.Fatal(err)
		}
		res := mcpCall(t, srv, admin, "get_agent_session", map[string]any{"id": id})
		raw, _ = json.Marshal(res.StructuredContent)
		if err := json.Unmarshal(raw, &viaMCP); err != nil || res.IsError {
			t.Fatalf("MCP read: %v %s", err, mcpText(res))
		}
		out := map[string][3]string{}
		for surface, v := range map[string]view{"REST": viaREST, "GraphQL": gql.Data.AgentSession, "MCP": viaMCP} {
			out[surface] = [3]string{v.Phase, v.FailureReasonCode, v.FailureReason}
		}
		return out
	}

	verbs := map[string]func(subject, role string) error{
		"REST /v1/owners": func(subject, role string) error {
			owned, err := st.OwnerIDsForSubjects(ctx, []string{subject})
			if err != nil {
				return err
			}
			if role != "ADMIN" && role != "DEVELOPER" {
				role = "WORKSPACE_" + role // Render's enum
			}
			if rec := rest(http.MethodPatch, "/v1/owners/"+ws.ID+"/members/"+owned[subject], `{"role":"`+role+`"}`); rec.Code != http.StatusOK {
				return fmt.Errorf("%d %s", rec.Code, rec.Body)
			}
			return nil
		},
		"REST /v1/workspaces": func(subject, role string) error {
			if rec := rest(http.MethodPatch, "/v1/workspaces/"+ws.ID+"/members/"+subject, `{"role":"`+role+`"}`); rec.Code != http.StatusOK {
				return fmt.Errorf("%d %s", rec.Code, rec.Body)
			}
			return nil
		},
		"GraphQL": func(subject, role string) error {
			if out := graphqlDo(t, srv, admin, fmt.Sprintf(`mutation { changeWorkspaceMemberRole(workspaceId: %q, userId: %q, role: %q) { role } }`, ws.ID, subject, role)); out["errors"] != nil {
				return fmt.Errorf("%v", out)
			}
			return nil
		},
		"MCP": func(subject, role string) error {
			if res := mcpCall(t, srv, admin, "change_workspace_member_role", map[string]any{"userId": subject, "role": role}); res.IsError {
				return fmt.Errorf("%s", mcpText(res))
			}
			return nil
		},
	}
	ends := map[string]string{"REST /v1/owners": "CONTRIBUTOR", "REST /v1/workspaces": "VIEWER", "GraphQL": "BILLING", "MCP": "CONTRIBUTOR"}
	n := 0
	for verb, change := range verbs {
		t.Run(verb, func(t *testing.T) {
			n++
			member := fmt.Sprintf("member%d-%s", n, run)
			if err := st.AddMember(ctx, member, ws.ID, "admin"); err != nil {
				t.Fatal(err)
			}
			if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+member, "admin"); err != nil {
				t.Fatal(err)
			}
			id := runningTurn(member)
			if err := change(member, "DEVELOPER"); err != nil {
				t.Fatal(err)
			}
			for surface, got := range read(id) {
				if got != [3]string{"running", "", ""} {
					t.Errorf("after Admin to Developer, %s reads %q, want the turn running", surface, got)
				}
			}
			if err := change(member, ends[verb]); err != nil {
				t.Fatal(err)
			}
			answers := read(id)
			for surface, got := range answers {
				if got != answers["REST"] || got[0] != "failed" || got[1] != agentsessions.StarterLostAccessCode || got[2] == "" {
					t.Errorf("after the change to %s, %s reads %q, want the turn failed with its code and reason", ends[verb], surface, got)
				}
			}
		})
	}

	t.Run("removal", func(t *testing.T) {
		member := "removed-" + run
		if err := st.AddMember(ctx, member, ws.ID, "developer"); err != nil {
			t.Fatal(err)
		}
		if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+member, "developer"); err != nil {
			t.Fatal(err)
		}
		id := runningTurn(member)
		if rec := rest(http.MethodDelete, "/v1/workspaces/"+ws.ID+"/members/"+member, ""); rec.Code >= 300 {
			t.Fatalf("remove: %d %s", rec.Code, rec.Body)
		}
		if got := read(id)["REST"]; got[0] != "failed" || got[1] != agentsessions.StarterLostAccessCode {
			t.Errorf("a removed member's turn on a colleague's session reads %q, want it failed", got)
		}
	})
}
