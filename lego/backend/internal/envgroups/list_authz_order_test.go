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
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// list_authz_order_test.go pins the env-groups list authz invariant: a list
// read authorizes can_view on every listed workspace before judging its
// filter arguments, the way the deploy, jobs, metrics, events, audit and
// webhook lists do. An unauthorized caller naming a bad limit or time bound
// reads 403/404, never the argument's 400 — otherwise the 400/403 split
// tells an unauthorized caller which argument was wrong. An authorized caller
// still reads each argument's 400. REST, GraphQL and MCP share the one
// Service list verb, so all three adapters authorize first.

// deniedListService is the env-groups Service behind an authz checker that
// refuses every relation: the unauthorized caller for these cells.
func deniedListService() *Service {
	return withGroups(&Service{
		Base:  &core.Base{Client: fakeClient(), Namespace: "default", Authz: &fakeChecker{allow: false}},
		Store: newFakeStore(),
	})
}

// TestRESTEnvGroupListAuthorizesBeforeJudgingFilter is the invariant through
// the real REST verb: denied + bad argument => 403/404, never 400.
func TestRESTEnvGroupListAuthorizesBeforeJudgingFilter(t *testing.T) {
	svc := deniedListService()
	ctx := testCtx()

	badPaths := []string{
		"/v1/env-groups?createdBefore=yesterday",
		"/v1/env-groups?createdAfter=yesterday",
		"/v1/env-groups?updatedBefore=yesterday",
		"/v1/env-groups?updatedAfter=yesterday",
	}
	ran := 0
	for _, path := range badPaths {
		ran++
		rec := serveRESTContext(ctx, svc, http.MethodGet, path, "")
		if rec.Code == http.StatusBadRequest {
			t.Errorf("denied GET %s = 400 (%s), want the authz refusal, never 400", path, rec.Body.String())
		}
		if rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
			t.Errorf("denied GET %s = %d (%s), want 403 or 404", path, rec.Code, rec.Body.String())
		}
	}
	if ran != len(badPaths) {
		t.Fatalf("ran %d denied bad-arg cells, want %d", ran, len(badPaths))
	}

	// Control: the same caller with valid arguments is still refused.
	if rec := serveRESTContext(ctx, svc, http.MethodGet, "/v1/env-groups", ""); rec.Code != http.StatusForbidden && rec.Code != http.StatusNotFound {
		t.Errorf("denied valid list = %d, want 403 or 404", rec.Code)
	}

	// Control: an authorized caller still reads each argument's 400 — the
	// reorder changes nothing past authorization.
	allowed := newService(newFakeStore())
	ran = 0
	for _, path := range badPaths {
		ran++
		if rec := serveREST(allowed, http.MethodGet, path, ""); rec.Code != http.StatusBadRequest {
			t.Errorf("authorized GET %s = %d %s, want 400", path, rec.Code, rec.Body.String())
		}
	}
	if ran != len(badPaths) {
		t.Fatalf("ran %d authorized bad-arg cells, want %d", ran, len(badPaths))
	}
	if rec := serveREST(allowed, http.MethodGet, "/v1/env-groups", ""); rec.Code != http.StatusOK {
		t.Errorf("authorized valid list = %d %s, want 200", rec.Code, rec.Body.String())
	}
}

// TestGraphQLEnvGroupListAuthorizesBeforeJudgingFilter is the same invariant
// through the envGroups query: a denied caller naming a bad limit reads the
// authz refusal, not the limit's 400.
func TestGraphQLEnvGroupListAuthorizesBeforeJudgingFilter(t *testing.T) {
	svc := deniedListService()
	schema := envGroupSchema(t, svc)

	res := graphql.Do(graphql.Params{
		Schema:        *schema,
		Context:       testCtx(),
		RequestString: `{ envGroups(limit: -1) { id } }`,
	})
	if len(res.Errors) == 0 {
		t.Fatal("denied envGroups(limit: -1): want an error, got none")
	}
	if msg := res.Errors[0].Message; !strings.Contains(msg, "forbidden") {
		t.Errorf("denied envGroups(limit: -1) error = %q, want it to name forbidden, not the argument", msg)
	}

	// Control: the same caller with valid arguments is still refused.
	res = graphql.Do(graphql.Params{
		Schema:        *schema,
		Context:       testCtx(),
		RequestString: `{ envGroups { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "forbidden") {
		t.Errorf("denied valid envGroups = %+v, want a forbidden error", res.Errors)
	}

	// Control: an authorized caller still reads the limit's 400.
	allowed := newService(newFakeStore())
	allowedSchema := envGroupSchema(t, allowed)
	res = graphql.Do(graphql.Params{
		Schema:        *allowedSchema,
		Context:       testCtx(),
		RequestString: `{ envGroups(limit: -1) { id } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "limit must be an integer between 1 and 100") {
		t.Errorf("authorized envGroups(limit: -1) errors = %+v, want the limit 400", res.Errors)
	}
}

// TestMCPListEnvGroupsAuthorizesBeforeJudgingFilter is the same invariant
// through the list_env_groups tool.
func TestMCPListEnvGroupsAuthorizesBeforeJudgingFilter(t *testing.T) {
	svc := deniedListService()
	cs := mcpListGroupsSession(t, svc)

	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_env_groups",
		Arguments: map[string]any{"limit": -1},
	})
	msg := mcpListGroupsText(res, err)
	if !strings.Contains(msg, "forbidden") {
		t.Errorf("denied list_env_groups(limit -1) = %q, want it to name forbidden, not the argument", msg)
	}

	// Control: an authorized caller still reads the limit's 400.
	allowed := newService(newFakeStore())
	allowedCS := mcpListGroupsSession(t, allowed)
	res, err = allowedCS.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "list_env_groups",
		Arguments: map[string]any{"limit": -1},
	})
	if msg := mcpListGroupsText(res, err); !strings.Contains(msg, "limit must be an integer between 1 and 100") {
		t.Errorf("authorized list_env_groups(limit -1) = %q, want the limit 400", msg)
	}
}

// mcpListGroupsSession connects an in-memory MCP client to svc's tools.
func mcpListGroupsSession(t *testing.T, svc *Service) *mcp.ClientSession {
	t.Helper()
	ctx := testCtx()
	srv := mcp.NewServer(&mcp.Implementation{Name: "bex", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// mcpListGroupsText renders whatever a tool call answered — transport error,
// tool error result, or payload — as one string for assertions.
func mcpListGroupsText(res *mcp.CallToolResult, err error) string {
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
