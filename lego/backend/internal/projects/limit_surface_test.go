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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the explicit-zero limit contract of the project
// list on all three surfaces. An omitted limit keeps each surface's default
// (REST: the first page; GraphQL: Page; MCP: Render's byte-bounded behavior),
// but an explicit limit=0 is a degenerate page size and floors at one item
// everywhere — REST's `?limit=0` through core.PageParams and GraphQL's
// limit: 0 through gqlutil.Page.
//
// The MCP tool used to conflate the two: its non-pointer Limit read an
// explicit 0 as omitted and answered Render's unbounded behavior, disagreeing
// with both twins on the same input.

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

func TestExplicitZeroProjectLimitAgreesOnEverySurface(t *testing.T) {
	svc := seedThreeProjects(t)
	if got := countRESTProjects(t, svc, "?limit=0"); got != 1 {
		t.Errorf("REST ?limit=0 returned %d projects, want the 1-item floor", got)
	}
	if got := countGraphQLProjects(t, svc, `, limit: 0`); got != 1 {
		t.Errorf("GraphQL limit: 0 returned %d projects, want the 1-item floor", got)
	}
	checkMCPProjects(t, svc, map[string]any{"limit": 0}, []string{"alpha"}, []string{"bravo", "charlie"})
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
