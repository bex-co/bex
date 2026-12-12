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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// list_authz_order_test.go pins the agentsessions list authz invariant: the
// session, automation and automation-runs lists authorize before judging
// their filter arguments, the way the deploy, jobs, metrics, events, audit,
// env-groups and webhook lists do. An unauthorized caller naming a bad limit,
// mine or time bound reads 403/404, never the argument's 400 — otherwise the
// 400/403 split tells an unauthorized caller which argument was wrong. An
// authorized caller still reads each argument's 400. REST, GraphQL and MCP
// share the one Service list verb each, so all three adapters authorize first.

// deniedListsFixture is the agentsessions Service behind an authz checker that
// refuses the viewer every list relation, serving both REST registrations.
type deniedListsFixture struct {
	t   *testing.T
	svc *Service
	mux *http.ServeMux
}

func newDeniedListsFixture(t *testing.T) *deniedListsFixture {
	t.Helper()
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	// The viewer is a workspace member denied every list relation, so the
	// refusal rides the relation check exactly as in production — not a
	// membership or store-off artifact.
	svc.Workspace = resolver{map[string]string{"viewer": "tea-a"}}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	return &deniedListsFixture{t: t, svc: svc, mux: mux}
}

func (f *deniedListsFixture) restDenied(path string) (int, string) {
	f.t.Helper()
	rec := httptest.NewRecorder()
	f.mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(caller("viewer")))
	return rec.Code, rec.Body.String()
}

func (f *deniedListsFixture) gqlDenied(query string) string {
	f.t.Helper()
	result := graphql.Do(graphql.Params{Schema: environmentSchema(f.t, f.svc), Context: caller("viewer"), RequestString: query})
	if len(result.Errors) == 0 {
		f.t.Fatalf("GraphQL %s as viewer returned no errors", query)
		return ""
	}
	// A codeless error is the argument's 400 (ErrLimitNotPositive carries no
	// code extension); only FORBIDDEN is the authz refusal.
	code, _ := result.Errors[0].Extensions["code"].(string)
	return code
}

func (f *deniedListsFixture) mcpDenied(tool string, args map[string]any) string {
	f.t.Helper()
	res, err := newMCPClient(f.t, caller("viewer"), f.svc).CallTool(caller("viewer"), &mcp.CallToolParams{Name: tool, Arguments: args})
	if err != nil {
		f.t.Fatalf("MCP %s: %v", tool, err)
	}
	if !res.IsError {
		f.t.Fatalf("MCP %s as viewer succeeded, want the authz refusal", tool)
	}
	return res.Content[0].(*mcp.TextContent).Text
}

// TestRESTListsAuthorizeBeforeJudgingFilter is the invariant through the real
// REST verbs: denied + bad argument => 403/404, never 400.
func TestRESTListsAuthorizeBeforeJudgingFilter(t *testing.T) {
	f := newDeniedListsFixture(t)
	badPaths := []string{
		"/v1/agent-sessions?ownerId=tea-a&limit=0",
		"/v1/agent-sessions?ownerId=tea-a&mine=bogus",
		"/v1/agent-sessions?ownerId=tea-a&createdBefore=yesterday",
		"/v1/agent-automations?ownerId=tea-a&limit=0",
		"/v1/agent-automations?ownerId=tea-a&mine=bogus",
		"/v1/agent-automations/nightly/runs?ownerId=tea-a&limit=0",
	}
	for _, path := range badPaths {
		code, body := f.restDenied(path)
		if code == http.StatusBadRequest {
			t.Errorf("denied GET %s = 400 (%s), want the authz refusal, never 400", path, body)
		}
		if code != http.StatusForbidden && code != http.StatusNotFound {
			t.Errorf("denied GET %s = %d (%s), want 403 or 404", path, code, body)
		}
	}
}

// TestGraphQLListsAuthorizeBeforeJudgingFilter is the invariant through the
// GraphQL resolvers: denied + bad limit => FORBIDDEN, never the limit's 400.
func TestGraphQLListsAuthorizeBeforeJudgingFilter(t *testing.T) {
	f := newDeniedListsFixture(t)
	queries := []string{
		`{ agentSessions(ownerId: "tea-a", limit: 0) { id } }`,
		`{ agentAutomations(ownerId: "tea-a", limit: 0) { nextCursor } }`,
		`{ agentAutomationRuns(ownerId: "tea-a", id: "nightly", limit: 0) { nextCursor } }`,
	}
	for _, query := range queries {
		if code := f.gqlDenied(query); code != "FORBIDDEN" {
			t.Errorf("denied GraphQL %s = %q, want FORBIDDEN, never the limit's 400", query, code)
		}
	}
}

// TestMCPListsAuthorizeBeforeJudgingFilter is the invariant through the MCP
// tools: denied + bad limit => FORBIDDEN, never the limit's 400.
func TestMCPListsAuthorizeBeforeJudgingFilter(t *testing.T) {
	f := newDeniedListsFixture(t)
	calls := []struct {
		tool string
		args map[string]any
	}{
		{"list_agent_sessions", map[string]any{"ownerId": "tea-a", "limit": 0}},
		{"list_agent_sessions", map[string]any{"ownerId": "tea-a", "createdBefore": "yesterday"}},
		{"list_agent_automations", map[string]any{"ownerId": "tea-a", "limit": 0}},
		{"list_agent_automation_runs", map[string]any{"ownerId": "tea-a", "automation": "nightly", "limit": 0}},
	}
	for _, call := range calls {
		text := f.mcpDenied(call.tool, call.args)
		if !strings.Contains(text, "FORBIDDEN") {
			t.Errorf("denied MCP %s %v = %q, want FORBIDDEN, never the limit's 400", call.tool, call.args, text)
		}
	}
}

// TestListsStillJudgeFilterForAuthorizedCallers guards the reorder's other
// side: an authorized caller naming a bad argument still reads its 400.
func TestListsStillJudgeFilterForAuthorizedCallers(t *testing.T) {
	svc, _ := automationTestService("tea-a", newFakeAutomations())
	// dev is a member holding the list relations, so the heads pass and each
	// surface still judges the bad argument.
	svc.Workspace = resolver{map[string]string{"dev": "tea-a"}}
	devCtx := caller("dev")
	created, err := svc.CreateAgentAutomation(devCtx, "tea-a", automationInput("nightly"))
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rest := func(path string) (int, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil).WithContext(devCtx))
		return rec.Code, rec.Body.String()
	}
	for _, path := range []string{
		"/v1/agent-sessions?ownerId=tea-a&limit=0",
		"/v1/agent-sessions?ownerId=tea-a&createdBefore=yesterday",
		"/v1/agent-automations?ownerId=tea-a&limit=0",
		"/v1/agent-automations?ownerId=tea-a&mine=bogus",
		"/v1/agent-automations/" + created.ID + "/runs?ownerId=tea-a&limit=0",
	} {
		if code, body := rest(path); code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d (%s), want the argument's 400", path, code, body)
		}
	}
	schema := environmentSchema(t, svc)
	gql := func(query string) string {
		t.Helper()
		result := graphql.Do(graphql.Params{Schema: schema, Context: devCtx, RequestString: query})
		if len(result.Errors) == 0 {
			t.Fatalf("GraphQL %s as dev returned no errors, want the limit's 400", query)
			return ""
		}
		code, _ := result.Errors[0].Extensions["code"].(string)
		return code
	}
	for _, query := range []string{
		`{ agentSessions(ownerId: "tea-a", limit: 0) { id } }`,
		`{ agentAutomations(ownerId: "tea-a", limit: 0) { nextCursor } }`,
		`{ agentAutomationRuns(ownerId: "tea-a", id: "nightly", limit: 0) { nextCursor } }`,
	} {
		if code := gql(query); code == "FORBIDDEN" {
			t.Errorf("authorized GraphQL %s = FORBIDDEN, want the limit's 400", query)
		}
	}
	for _, call := range []struct {
		tool string
		args map[string]any
	}{
		{"list_agent_sessions", map[string]any{"ownerId": "tea-a", "limit": 0}},
		{"list_agent_automations", map[string]any{"ownerId": "tea-a", "limit": 0}},
		{"list_agent_automation_runs", map[string]any{"ownerId": "tea-a", "automation": "nightly", "limit": 0}},
	} {
		res, err := newMCPClient(t, devCtx, svc).CallTool(devCtx, &mcp.CallToolParams{Name: call.tool, Arguments: call.args})
		if err != nil {
			t.Fatal(err)
		}
		if !res.IsError {
			t.Errorf("authorized MCP %s %v succeeded, want the limit's 400", call.tool, call.args)
			continue
		}
		if text := res.Content[0].(*mcp.TextContent).Text; strings.Contains(text, "FORBIDDEN") {
			t.Errorf("authorized MCP %s %v = %q, want the limit's 400, never FORBIDDEN", call.tool, call.args, text)
		}
	}
}
