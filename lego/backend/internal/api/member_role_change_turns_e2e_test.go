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

	"github.com/bex-co/bex/lego/backend/internal/agentsession"
	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/authz"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
	"github.com/bex-co/bex/lego/backend/internal/sessionegress"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/tenancy"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
)

// stoppableLifecycle is a sandbox runtime that starts any sandbox and whose
// agents stop when asked.
type stoppableLifecycle struct{ apiNoopSessionLifecycle }

func (stoppableLifecycle) CreateAgentSessionSandbox(_ context.Context, spec sandbox.AgentSessionSandbox) (sandbox.Sandbox, error) {
	return sandbox.Sandbox{ID: "sbx-" + spec.SessionID, Status: sandbox.StatusRunning}, nil
}

func (stoppableLifecycle) EnterAgentSessionPhase(context.Context, string, string, string, string, sessionegress.Egress) error {
	return nil
}

func (stoppableLifecycle) CleanupAgentDispatches(context.Context, []store.AgentDispatch) error {
	return nil
}

func (stoppableLifecycle) CancelAgentSessionSandbox(context.Context, string, string, string) error {
	return nil
}

func (stoppableLifecycle) InterruptSessionTurn(context.Context, string, string, string, int) error {
	return nil
}

// TestARoleChangeEndsTheMembersAgentTurnsOnEverySurfaceE2E drives every verb
// that changes a member's role (Render's PATCH /v1/owners/{id}/members, bex's
// /v1/workspaces, GraphQL and MCP) through the composed server on real
// Postgres and OpenFGA: a role that may start no agent turn ends the member's
// running one, on a colleague's session here, and REST, GraphQL and MCP read
// the same phase, code and reason. A role that may start one ends nothing. A
// removal, a leave and an account deletion end such a turn too, and leave the
// member's own session to the colleague who works in it.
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
		Store: st, WorkspaceStore: st, MembersStore: st, MembersGranter: roles, MembersRevoker: roles, KeyBinder: resolver, AccountStore: st,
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
	// turnOn is a running turn that starter started on creator's session.
	turnOn := func(creator, starter string) string {
		t.Helper()
		row, err := st.CreateAgentSession(ctx, store.AgentSession{WorkspaceID: ws.ID, Repo: "bex-co/example",
			AgentConfig: json.RawMessage(`{"agent":"claude","task":"qa"}`), InitialPrompt: "qa", CreatedBy: creator})
		if err != nil {
			t.Fatal(err)
		}
		if err := tuples.GrantAgentSessionWorkspace(ctx, row.ID, ws.ID); err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.FinalizeAgentSession(ctx, row.ID, row.Turns, agentsessions.PhaseCompleted, "", "", ""); err != nil {
			t.Fatal(err)
		}
		if _, err := st.BeginAgentSessionTurn(ctx, row.ID, "go on", "redispatch", "redispatching", "redispatching", store.AgentAttachmentBinding{}, store.AgentTurnOutput{}, nil, nil, nil, starter); err != nil {
			t.Fatal(err)
		}
		if _, err := st.RecordAgentSessionDispatch(ctx, row.ID, "sbx-"+row.ID, "running", "running", "redispatch", 2); err != nil {
			t.Fatal(err)
		}
		return row.ID
	}
	runningTurn := func(member string) string { return turnOn(admin.Subject, member) }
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

	exits := map[string]func(member string) error{
		"removal": func(member string) error {
			if rec := rest(http.MethodDelete, "/v1/workspaces/"+ws.ID+"/members/"+member, ""); rec.Code >= 300 {
				return fmt.Errorf("%d %s", rec.Code, rec.Body)
			}
			return nil
		},
		"leave": func(member string) error {
			return srv.Members.LeaveWorkspace(core.WithIdentity(ctx, core.Identity{Subject: member, Method: core.MethodSession}), ws.ID)
		},
		"account deletion": func(member string) error { return srv.Accounts.Members.Remove(ctx, ws.ID, member) },
	}
	for name, exit := range exits {
		t.Run(name, func(t *testing.T) {
			member := strings.ReplaceAll(name, " ", "-") + "-" + run
			if err := st.AddMember(ctx, member, ws.ID, "developer"); err != nil {
				t.Fatal(err)
			}
			if err := roles.GrantWorkspaceRole(ctx, ws.ID, "user:"+member, "developer"); err != nil {
				t.Fatal(err)
			}
			theirs, onColleagues, colleagues := turnOn(member, member), runningTurn(member), turnOn(member, admin.Subject)
			if err := exit(member); err != nil {
				t.Fatal(err)
			}
			for where, id := range map[string]string{"their own session": theirs, "a colleague's session": onColleagues} {
				if got := read(id)["REST"]; got[0] != "failed" || got[1] != agentsessions.StarterLostAccessCode {
					t.Errorf("the turn of the member who left on %s reads %q, want it failed", where, got)
				}
			}
			for surface, got := range read(colleagues) {
				if got != [3]string{"running", "", ""} {
					t.Errorf("a colleague's turn on the session of the member who left, %s reads %q, want it running", surface, got)
				}
			}
			// That turn's agent goes on starting children, as the colleague's.
			child, err := srv.AgentSessions.SpawnSession(ctx, agentsession.SpawnEnvelope{
				Kind: agentsession.SpawnKind, Op: agentsession.SpawnOpCreate, Workspace: ws.ID, SessionID: colleagues,
				PodName: "sbx-" + colleagues + "-0", PodUID: "uid", Spawn: &agentsession.SpawnContent{Task: "help"},
			})
			if err != nil {
				t.Fatalf("the colleague's turn starts a child: %v", err)
			}
			if row, err := st.GetAgentSession(ctx, child.SessionID); err != nil || row.CreatedBy != admin.Subject {
				t.Errorf("the child is %q's / %v, want the colleague's", row.CreatedBy, err)
			}
			// Once it ends, a failed check starts a turn that is the colleague's too.
			if _, _, err := st.FinalizeAgentSession(ctx, colleagues, 2, agentsessions.PhaseCompleted, "", "", ""); err != nil {
				t.Fatal(err)
			}
			if _, err := st.QueueAgentSessionFeedback(ctx, store.AgentSessionFeedback{SessionID: colleagues, SourceKey: "suite:1",
				Kind: store.FeedbackCIFailure, Actor: member, Body: "CI failed"}); err != nil {
				t.Fatal(err)
			}
			if err := (&agentsessions.PRFeedback{Sessions: srv.AgentSessions, Store: st}).RunOnce(ctx); err != nil {
				t.Fatal(err)
			}
			if starter, err := st.AgentSessionTurnStarter(ctx, colleagues, 3); err != nil || starter != admin.Subject {
				t.Errorf("the failed check's turn works for %q / %v, want the colleague", starter, err)
			}
		})
	}
}
