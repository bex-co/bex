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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// limit_surface_test.go pins the pagination limit contract of the env-group
// list across GraphQL and MCP (matching REST's OpenAPI limitParam 1..100
// check): omitted keeps each surface's default, valid 1..100 pages as asked,
// and out-of-range values (<= 0 or > 100) fail with ErrBadRequest.

func seedThreeGroups(t *testing.T, svc *Service) {
	t.Helper()
	for _, name := range []string{"alpha", "bravo", "charlie"} {
		if _, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: name}); err != nil {
			t.Fatalf("seed %s: %v", name, err)
		}
	}
}

func countRESTGroups(t *testing.T, svc *Service, path string) int {
	t.Helper()
	w := serveREST(svc, http.MethodGet, path, "")
	if w.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d (body: %s)", path, w.Code, w.Body.String())
	}
	var page []envGroupWithCursor
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return len(page)
}

func countGraphQLGroups(t *testing.T, svc *Service, limitClause string) int {
	t.Helper()
	res := graphql.Do(graphql.Params{
		Schema:        *envGroupSchema(t, svc),
		Context:       testCtx(),
		RequestString: `{ envGroups` + limitClause + ` { id } }`,
	})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	groups, ok := res.Data.(map[string]any)["envGroups"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(groups)
}

func countMCPGroups(t *testing.T, cs *mcp.ClientSession, args map[string]any) int {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_env_groups", Arguments: args})
	if err != nil {
		t.Fatalf("list_env_groups(%v): %v", args, err)
	}
	if res.IsError {
		t.Fatalf("list_env_groups(%v) is error: %v", args, res.Content)
	}
	var out listEnvGroupsResult
	b, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatalf("decode list_env_groups(%v): %v", args, err)
	}
	return len(out.EnvGroups)
}

func TestOutOfRangeEnvGroupLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc := newService(newFakeStore())
	seedThreeGroups(t, svc)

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

	for _, bad := range []int{-5, -1, 101, 500} {
		res := graphql.Do(graphql.Params{
			Schema:        *envGroupSchema(t, svc),
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ envGroups(limit: %d) { id } }`, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("GraphQL limit=%d errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}

		mcpRes, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "list_env_groups",
			Arguments: map[string]any{"limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(mcpRes.Content)
		if !mcpRes.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
			t.Errorf("MCP limit=%d isErr=%v content=%s, want %q", bad, mcpRes.IsError, raw, coretest.LimitRefusal(bad))
		}
	}

	if got := countGraphQLGroups(t, svc, "(limit: 1)"); got != 1 {
		t.Errorf("GraphQL limit: 1 returned %d groups, want 1", got)
	}
	if got := countMCPGroups(t, cs, map[string]any{"limit": 1}); got != 1 {
		t.Errorf("MCP limit 1 returned %d groups, want 1", got)
	}
	if got := countGraphQLGroups(t, svc, "(limit: 100)"); got != 3 {
		t.Errorf("GraphQL limit: 100 returned %d groups, want 3", got)
	}
	if got := countMCPGroups(t, cs, map[string]any{"limit": 100}); got != 3 {
		t.Errorf("MCP limit 100 returned %d groups, want 3", got)
	}
	// A zero is every group, as REST reads it (w6/m1164).
	if got := countRESTGroups(t, svc, "/v1/env-groups?limit=0"); got != 3 {
		t.Errorf("REST limit=0 returned %d groups, want 3", got)
	}
	if got := countGraphQLGroups(t, svc, "(limit: 0)"); got != 3 {
		t.Errorf("GraphQL limit: 0 returned %d groups, want 3", got)
	}
	if got := countMCPGroups(t, cs, map[string]any{"limit": 0}); got != 3 {
		t.Errorf("MCP limit 0 returned %d groups, want 3", got)
	}
}

func TestOmittedLimitKeepsEachSurfaceDefault(t *testing.T) {
	svc := newService(newFakeStore())
	seedThreeGroups(t, svc)

	// REST pages an unpaged call (3 items fit the first page of 20); GraphQL
	// and MCP keep the historical complete list.
	if got := countRESTGroups(t, svc, "/v1/env-groups"); got != 3 {
		t.Errorf("REST omitted limit returned %d groups, want all 3 in the first page", got)
	}
	if got := countGraphQLGroups(t, svc, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d groups, want the complete list of 3", got)
	}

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
	if got := countMCPGroups(t, cs, map[string]any{}); got != 3 {
		t.Errorf("MCP omitted limit returned %d groups, want the complete list of 3", got)
	}
}
