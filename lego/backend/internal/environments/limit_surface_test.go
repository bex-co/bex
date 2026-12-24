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
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the pagination limit contract of the environment
// list across GraphQL and MCP (matching REST's OpenAPI limitParam 1..100
// check): omitted keeps each surface's default, valid 1..100 pages as asked,
// and out-of-range values (<= 0 or > 100) fail with ErrBadRequest.

func seedThreeEnvironments(t *testing.T) *Service {
	t.Helper()
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st)
	for _, name := range []string{"dev", "staging", "prod"} {
		if _, err := svc.Create(ctxAs("user-a"), "prj-1", name); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	return svc
}

func countRESTEnvironments(t *testing.T, svc *Service, query string) int {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := doREST(t, mux, http.MethodGet, "/v1/environments?projectId=prj-1"+query, "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET environments%s: status %d (%s)", query, rec.Code, rec.Body.String())
	}
	var page []EnvironmentView
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode environments%s: %v (%s)", query, err, rec.Body.String())
	}
	return len(page)
}

func countGraphQLEnvironments(t *testing.T, svc *Service, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
		RequestString: `{ environments(projectId: "prj-1"` + limitClause + `) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	envs, ok := res.Data.(map[string]any)["environments"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(envs)
}

func countMCPEnvironments(t *testing.T, svc *Service, args map[string]any) int {
	t.Helper()
	ctx := ctxAs("user-a")
	cs := newMCPClient(t, ctx, svc)
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_environments", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_environments(%v): %v isErr=%v", args, err, res != nil && res.IsError)
	}
	var out environmentsResult
	payload, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("decode list_environments(%v): %v", args, err)
	}
	return len(out.Environments)
}

func TestOutOfRangeEnvironmentLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc := seedThreeEnvironments(t)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := ctxAs("user-a")
	cs := newMCPClient(t, ctx, svc)

	for _, bad := range []int{-5, -1, 101, 500} {
		for _, q := range []string{
			fmt.Sprintf(`{ environments(projectId: "prj-1", limit: %d) { id } }`, bad),
			fmt.Sprintf(`{ workspaceEnvironments(ownerId: "tea-a", limit: %d) { id } }`, bad),
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
				t.Errorf("GraphQL %s errors = %v, want %q", q, res.Errors, coretest.LimitRefusal(bad))
			}
		}

		mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_environments",
			Arguments: map[string]any{"projectId": "prj-1", "limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(mcpRes.Content)
		if !mcpRes.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
			t.Errorf("MCP limit=%d isErr=%v content=%s, want %q", bad, mcpRes.IsError, raw, coretest.LimitRefusal(bad))
		}
	}

	if got := countGraphQLEnvironments(t, svc, `, limit: 1`); got != 1 {
		t.Errorf("GraphQL limit: 1 returned %d environments, want 1", got)
	}
	if got := countMCPEnvironments(t, svc, map[string]any{"projectId": "prj-1", "limit": 1}); got != 1 {
		t.Errorf("MCP limit 1 returned %d environments, want 1", got)
	}
	if got := countGraphQLEnvironments(t, svc, `, limit: 100`); got != 3 {
		t.Errorf("GraphQL limit: 100 returned %d environments, want 3", got)
	}
	if got := countMCPEnvironments(t, svc, map[string]any{"projectId": "prj-1", "limit": 100}); got != 3 {
		t.Errorf("MCP limit 100 returned %d environments, want 3", got)
	}
	// A zero is every environment, as REST reads it (w6/m1164).
	if got := countRESTEnvironments(t, svc, "&limit=0"); got != 3 {
		t.Errorf("REST limit=0 returned %d environments, want 3", got)
	}
	if got := countGraphQLEnvironments(t, svc, `, limit: 0`); got != 3 {
		t.Errorf("GraphQL limit: 0 returned %d environments, want 3", got)
	}
	if got := countMCPEnvironments(t, svc, map[string]any{"projectId": "prj-1", "limit": 0}); got != 3 {
		t.Errorf("MCP limit 0 returned %d environments, want 3", got)
	}
}

func TestOmittedEnvironmentLimitKeepsEachSurfaceDefault(t *testing.T) {
	svc := seedThreeEnvironments(t)
	if got := countRESTEnvironments(t, svc, ""); got != 3 {
		t.Errorf("REST omitted limit returned %d environments, want all 3 in the first page", got)
	}
	if got := countGraphQLEnvironments(t, svc, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d environments, want the complete list of 3", got)
	}
	if got := countMCPEnvironments(t, svc, map[string]any{"projectId": "prj-1"}); got != 3 {
		t.Errorf("MCP omitted limit returned %d environments, want the complete list of 3", got)
	}
}
