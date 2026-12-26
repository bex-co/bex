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

package environments

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// list_authz_order_test.go pins the environments list authz invariant: a list
// read authorizes can_view before judging its filter arguments, the way the
// deploy, jobs, metrics, events, audit, webhook, and env-group lists do. An
// unauthorized caller naming a bad limit or time bound reads 403/404, never
// the argument's 400 — otherwise the 400/403 split tells an unauthorized
// caller which argument was wrong. An authorized caller still reads each
// argument's 400. GraphQL and MCP authorize first. REST judges its time
// filters first, as Render's list does before it reads an owner or a project
// (read live 2026-12-25, w6/421): their answer is the same whichever project
// is named, so it tells the caller nothing of one.

// deniedListService is the environments Service behind an authz checker that
// refuses every relation: the unauthorized caller for these cells.
func deniedListService() *Service {
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	return &Service{
		Base:  &core.Base{Authz: fakeDenyChecker{}, Workspace: coretest.Workspaces{"tea-a"}},
		Store: st,
	}
}

func environmentsSchema(t *testing.T, svc *Service) *graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	return &schema
}

// TestRESTEnvironmentListJudgesTimeFiltersBeforeTheProject pins REST's order:
// a bad time filter is the same 400 for a denied caller as for an authorized
// one, and a denied caller with valid filters reads the refusal.
func TestRESTEnvironmentListJudgesTimeFiltersBeforeTheProject(t *testing.T) {
	svc := deniedListService()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	badPaths := []string{
		"/v1/environments?projectId=prj-1&createdBefore=yesterday",
		"/v1/environments?projectId=prj-1&createdAfter=yesterday",
		"/v1/environments?projectId=prj-1&updatedBefore=yesterday",
		"/v1/environments?projectId=prj-1&updatedAfter=yesterday",
	}
	ran := 0
	for _, path := range badPaths {
		ran++
		if rec := doREST(t, mux, http.MethodGet, path, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("denied GET %s = %d (%s), want the filter's 400", path, rec.Code, rec.Body.String())
		}
	}
	if ran != len(badPaths) {
		t.Fatalf("ran %d denied bad-arg cells, want %d", ran, len(badPaths))
	}

	// Control: the same caller with valid arguments finds no project, as
	// Render answers a project it cannot find, whether it exists nowhere or
	// in a workspace the caller is not in (w6/422).
	if rec := doREST(t, mux, http.MethodGet, "/v1/environments?projectId=prj-1", ""); rec.Code != http.StatusBadRequest ||
		!strings.Contains(rec.Body.String(), `"no projects found with the provided projectIDs"`) {
		t.Errorf("denied valid list = %d %s, want 400 no projects found", rec.Code, rec.Body.String())
	}

	// Control: an authorized caller reads each argument's 400 too.
	allowed, allowedMux := restHarness(t)
	ran = 0
	for _, path := range badPaths {
		ran++
		if rec := doREST(t, allowedMux, http.MethodGet, path, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d %s, want 400", path, rec.Code, rec.Body.String())
		}
	}
	if ran != len(badPaths) {
		t.Fatalf("ran %d authorized bad-arg cells, want %d", ran, len(badPaths))
	}
	_ = allowed
	if rec := doREST(t, allowedMux, http.MethodGet, "/v1/environments?projectId=prj-1", ""); rec.Code != http.StatusOK {
		t.Errorf("authorized valid list = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// TestGraphQLEnvironmentListAuthorizesBeforeJudgingLimit is the same invariant
// through the environments and workspaceEnvironments queries: a denied caller
// naming a bad limit reads the authz refusal, not the limit's 400.
func TestGraphQLEnvironmentListAuthorizesBeforeJudgingLimit(t *testing.T) {
	svc := deniedListService()
	schema := environmentsSchema(t, svc)
	ctx := ctxAs("user-a")

	queries := []string{
		`{ environments(projectId: "prj-1", limit: -1) { id } }`,
		`{ workspaceEnvironments(ownerId: "tea-a", limit: -1) { id } }`,
	}
	ran := 0
	for _, q := range queries {
		ran++
		res := graphql.Do(graphql.Params{Schema: *schema, Context: ctx, RequestString: q})
		if len(res.Errors) == 0 {
			t.Errorf("denied %s: want an error, got none", q)
			continue
		}
		if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
			t.Errorf("denied %s error = %q, want it to name forbidden, not the argument", q, msg)
		}
	}
	if ran != len(queries) {
		t.Fatalf("ran %d denied bad-arg cells, want %d", ran, len(queries))
	}

	// Control: the same caller with valid arguments is still refused.
	for _, q := range []string{
		`{ environments(projectId: "prj-1") { id } }`,
		`{ workspaceEnvironments(ownerId: "tea-a") { id } }`,
	} {
		res := graphql.Do(graphql.Params{Schema: *schema, Context: ctx, RequestString: q})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "forbidden") {
			t.Errorf("denied valid %s = %+v, want a forbidden error", q, res.Errors)
		}
	}

	// Control: an authorized caller still reads the limit's 400.
	allowed := seedThreeEnvironments(t)
	allowedSchema := environmentsSchema(t, allowed)
	ran = 0
	for _, q := range []string{
		`{ environments(projectId: "prj-1", limit: -1) { id } }`,
		`{ workspaceEnvironments(ownerId: "tea-a", limit: -1) { id } }`,
	} {
		ran++
		res := graphql.Do(graphql.Params{Schema: *allowedSchema, Context: ctx, RequestString: q})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "invalid limit: negative") {
			t.Errorf("authorized %s errors = %+v, want the limit 400", q, res.Errors)
		}
	}
	if ran != len(queries) {
		t.Fatalf("ran %d authorized bad-arg cells, want %d", ran, len(queries))
	}
}

// TestMCPListEnvironmentsAuthorizesBeforeJudgingLimit is the same invariant
// through the list_environments tool.
func TestMCPListEnvironmentsAuthorizesBeforeJudgingLimit(t *testing.T) {
	svc := deniedListService()
	ctx := ctxAs("user-a")
	cs := newMCPClient(t, ctx, svc)

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_environments",
		Arguments: map[string]any{"projectId": "prj-1", "limit": -1},
	})
	if msg := mcpListEnvironmentsText(res, err); !strings.Contains(msg, "forbidden") {
		t.Errorf("denied list_environments(limit -1) = %q, want it to name forbidden, not the argument", msg)
	}

	// Control: the same caller with valid arguments is still refused.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_environments",
		Arguments: map[string]any{"projectId": "prj-1"},
	})
	if msg := mcpListEnvironmentsText(res, err); !strings.Contains(msg, "forbidden") {
		t.Errorf("denied list_environments(valid) = %q, want forbidden", msg)
	}

	// Control: an authorized caller still reads the limit's 400.
	allowed := seedThreeEnvironments(t)
	allowedCS := newMCPClient(t, ctx, allowed)
	res, err = allowedCS.CallTool(ctx, &mcp.CallToolParams{
		Name:      "list_environments",
		Arguments: map[string]any{"projectId": "prj-1", "limit": -1},
	})
	if msg := mcpListEnvironmentsText(res, err); !strings.Contains(msg, "invalid limit: negative") {
		t.Errorf("authorized list_environments(limit -1) = %q, want the limit 400", msg)
	}
}

// mcpListEnvironmentsText renders whatever a tool call answered — transport
// error, tool error result, or payload — as one string for assertions.
func mcpListEnvironmentsText(res *mcp.CallToolResult, err error) string {
	if err != nil {
		return err.Error()
	}
	if res == nil {
		return "<nil result>"
	}
	raw, _ := json.Marshal(res.Content)
	if res.IsError {
		return "isError: " + string(raw)
	}
	return string(raw)
}
