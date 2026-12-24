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

package projects

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the pagination limit contract of the project list
// across GraphQL and MCP (matching REST's OpenAPI limitParam 1..100 check):
// omitted keeps each surface's default, valid 1..100 pages as asked, and
// out-of-range values (<= 0 or > 100) fail with ErrBadRequest.

func seedThreeProjects(t *testing.T) *Service {
	t.Helper()
	st := newFakeProjectStore(
		store.Project{ID: "prj-1", TenantID: "tea-a", Name: "alpha"},
		store.Project{ID: "prj-2", TenantID: "tea-a", Name: "bravo"},
		store.Project{ID: "prj-3", TenantID: "tea-a", Name: "charlie"},
	)
	return &Service{Base: &core.Base{Authz: allowChecker{}, Workspace: defaultProjectWorkspace{}}, Store: st}
}

func limitTestCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "member", Method: "session"})
}

func countRESTProjects(t *testing.T, svc *Service, query string) int {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/projects"+query, nil).WithContext(limitTestCtx()))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET projects%s: status %d (%s)", query, rec.Code, rec.Body.String())
	}
	var page []ProjectView
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode projects%s: %v (%s)", query, err, rec.Body.String())
	}
	return len(page)
}

func countGraphQLProjects(t *testing.T, svc *Service, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: limitTestCtx(),
		RequestString: `{ projects(ownerId: "tea-a"` + limitClause + `) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	projects, ok := res.Data.(map[string]any)["projects"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(projects)
}

// The MCP tool answers Render's text (a JSON array plus an optional cursor
// sentence), so the count is the projects whose names appear: an explicit 0
// must name exactly the first project and no other.
func checkMCPProjects(t *testing.T, svc *Service, args map[string]any, want []string, reject []string) {
	t.Helper()
	ctx := limitTestCtx()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_projects", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_projects(%v): %v isErr=%v", args, err, res != nil && res.IsError)
	}
	var text string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			text += tc.Text
		}
	}
	for _, name := range want {
		if !strings.Contains(text, name) {
			t.Errorf("list_projects(%v) is missing %q: %s", args, name, text)
		}
	}
	for _, name := range reject {
		if strings.Contains(text, name) {
			t.Errorf("list_projects(%v) unexpectedly names %q: %s", args, name, text)
		}
	}
}

func TestOutOfRangeProjectLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc := seedThreeProjects(t)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := limitTestCtx()
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	for _, bad := range []int{-5, -1, 101, 500} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ projects(ownerId: "tea-a", limit: %d) { id } }`, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("GraphQL limit=%d errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}

		mcpRes, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_projects",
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

	if got := countGraphQLProjects(t, svc, `, limit: 1`); got != 1 {
		t.Errorf("GraphQL limit: 1 returned %d projects, want 1", got)
	}
	checkMCPProjects(t, svc, map[string]any{"limit": 1}, []string{"alpha"}, []string{"bravo", "charlie"})
	if got := countGraphQLProjects(t, svc, `, limit: 100`); got != 3 {
		t.Errorf("GraphQL limit: 100 returned %d projects, want 3", got)
	}
	checkMCPProjects(t, svc, map[string]any{"limit": 100}, []string{"alpha", "bravo", "charlie"}, nil)
	// A zero is every project, as REST reads it (w6/m1164).
	if got := countRESTProjects(t, svc, "?limit=0"); got != 3 {
		t.Errorf("REST limit=0 returned %d projects, want 3", got)
	}
	if got := countGraphQLProjects(t, svc, `, limit: 0`); got != 3 {
		t.Errorf("GraphQL limit: 0 returned %d projects, want 3", got)
	}
	checkMCPProjects(t, svc, map[string]any{"limit": 0}, []string{"alpha", "bravo", "charlie"}, nil)
}

func TestOmittedProjectLimitKeepsEachSurfaceDefault(t *testing.T) {
	svc := seedThreeProjects(t)
	if got := countRESTProjects(t, svc, ""); got != 3 {
		t.Errorf("REST omitted limit returned %d projects, want all 3 in the first page", got)
	}
	if got := countGraphQLProjects(t, svc, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d projects, want all 3", got)
	}
	checkMCPProjects(t, svc, map[string]any{}, []string{"alpha", "bravo", "charlie"}, nil)
}
