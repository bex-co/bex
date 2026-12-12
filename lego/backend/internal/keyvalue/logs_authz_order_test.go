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

package keyvalue

import (
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// logs_authz_order_test.go pins the Key Value log-read authz invariant: a log
// read authorizes before judging its filter arguments, like the Postgres
// sibling does (datastorelogs.Query.Resolve runs after fetchLiveDatabase).
// An unauthorized caller naming a bad limit or time bound reads 403, and an
// authorized caller naming a nonexistent id reads 404 — never the argument's
// 400. Otherwise the 400/403 split tells an unauthorized caller which
// argument was wrong. An authorized caller still reads each argument's 400.
// REST, GraphQL and MCP share the one Service.QueryKeyValueLogs verb, so all
// three adapters must pass their filters through unresolved.
func TestKeyValueLogsAuthorizeBeforeJudgingFilters(t *testing.T) {
	newEnv := func(t *testing.T, authz core.Checker) *Service {
		t.Helper()
		svc, cl := newService()
		seedKeyValue(t, cl, "my-kv")
		seedKVPods(t, svc, "my-kv", "my-kv-1")
		svc.PodLogs = staticKVPodLogs(map[string]string{
			"my-kv-1": "2026-07-16T12:00:00.000000000Z * Ready to accept connections\n",
		})
		svc.Authz = authz
		return svc
	}
	newMCPClient := func(t *testing.T, svc *Service) *mcp.ClientSession {
		t.Helper()
		ctx := ctxAs("user-a")
		srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
		svc.RegisterMCP(srv)
		st, ct := mcp.NewInMemoryTransports()
		if _, err := srv.Connect(ctx, st, nil); err != nil {
			t.Fatal(err)
		}
		cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, ct, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = cs.Close() })
		return cs
	}

	// Unauthorized caller on the existing store: 403 across all surfaces,
	// even with invalid filter arguments.
	denied := newEnv(t, &fakeChecker{allow: false})
	if rec := serveREST(denied, http.MethodGet, "/v1/key-value/my-kv/logs?limit=bogus&startTime=bogus", ""); rec.Code != http.StatusForbidden {
		t.Errorf("denied REST logs bad filters = %d %s, want 403", rec.Code, rec.Body)
	}
	schema, err := kvGQLSchema(denied)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctxAs("user-a"),
		RequestString: `{ keyValueLogs(id:"my-kv", startTime:"bogus", limit:999) { message } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(strings.ToLower(res.Errors[0].Message), "forbidden") {
		t.Errorf("denied GraphQL logs bad filters errors = %v, want forbidden", res.Errors)
	}
	mcpText := func(res *mcp.CallToolResult) string {
		t.Helper()
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return sb.String()
	}
	cs := newMCPClient(t, denied)
	mcpRes, err := cs.CallTool(ctxAs("user-a"), &mcp.CallToolParams{Name: "get_key_value_logs", Arguments: map[string]any{
		"keyValueId": "my-kv", "startTime": "bogus", "limit": 999,
	}})
	if err != nil || !mcpRes.IsError {
		t.Fatalf("denied MCP logs bad filters = %+v, %v; want error", mcpRes, err)
	}
	if text := mcpText(mcpRes); !strings.Contains(text, "FORBIDDEN") {
		t.Errorf("denied MCP logs bad filters text = %q, want FORBIDDEN", text)
	}

	// Authorized caller on a nonexistent id: 404 across all surfaces, even
	// with invalid filter arguments.
	allowed := newEnv(t, &fakeChecker{allow: true})
	if rec := serveREST(allowed, http.MethodGet, "/v1/key-value/no-such-kv/logs?limit=bogus&startTime=bogus", ""); rec.Code != http.StatusNotFound {
		t.Errorf("nonexistent REST logs bad filters = %d %s, want 404", rec.Code, rec.Body)
	}
	schema, err = kvGQLSchema(allowed)
	if err != nil {
		t.Fatal(err)
	}
	res = graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctxAs("user-a"),
		RequestString: `{ keyValueLogs(id:"no-such-kv", startTime:"bogus", limit:999) { message } }`,
	})
	if len(res.Errors) == 0 || !strings.Contains(strings.ToLower(res.Errors[0].Message), "not found") {
		t.Errorf("nonexistent GraphQL logs bad filters errors = %v, want not found", res.Errors)
	}
	cs = newMCPClient(t, allowed)
	mcpRes, err = cs.CallTool(ctxAs("user-a"), &mcp.CallToolParams{Name: "get_key_value_logs", Arguments: map[string]any{
		"keyValueId": "no-such-kv", "startTime": "bogus", "limit": 999,
	}})
	if err != nil || !mcpRes.IsError {
		t.Fatalf("nonexistent MCP logs bad filters = %+v, %v; want error", mcpRes, err)
	}
	if text := mcpText(mcpRes); !strings.Contains(text, "NOT_FOUND") {
		t.Errorf("nonexistent MCP logs bad filters text = %q, want NOT_FOUND", text)
	}

	// Authorized caller on the existing store still reads each argument's 400.
	if rec := serveREST(allowed, http.MethodGet, "/v1/key-value/my-kv/logs?limit=999", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("authorized REST logs limit=999 = %d %s, want 400", rec.Code, rec.Body)
	}
	if rec := serveREST(allowed, http.MethodGet, "/v1/key-value/my-kv/logs?startTime=bogus", ""); rec.Code != http.StatusBadRequest {
		t.Errorf("authorized REST logs bad startTime = %d %s, want 400", rec.Code, rec.Body)
	}
}
