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

package apps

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

// limit_surface_test.go pins the pagination limit contract of custom domains,
// build sources, and blueprint syncs across GraphQL and MCP (matching REST's
// OpenAPI limitParam 1..100 check): omitted keeps each surface's default,
// valid 1..100 pages as asked, and out-of-range values (<= 0 or > 100) fail
// with ErrBadRequest.

func limitTestCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
}

func TestOutOfRangeDomainLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc, _ := newService(nil, appWithHosts("web", "a.example.com", "b.example.com", "c.example.com"))
	ctx := limitTestCtx()

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	c1, c2 := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, c1, nil); err != nil {
		t.Fatal(err)
	}
	cli := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := cli.Connect(ctx, c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	for _, bad := range []int{-5, -1, 101, 500} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ customDomains(id: "web", limit: %d) { name } }`, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("GraphQL customDomains limit=%d errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}

		out, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_custom_domains",
			Arguments: map[string]any{"serviceId": "web", "limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP list_custom_domains limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(out.Content)
		if !out.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
			t.Errorf("MCP list_custom_domains limit=%d isErr=%v content=%s, want %q", bad, out.IsError, raw, coretest.LimitRefusal(bad))
		}
	}

	// Omitted keeps complete list; valid 1 and 100 succeed.
	for _, tc := range []struct {
		gql  string
		args map[string]any
		want int
	}{
		{`{ customDomains(id: "web") { name } }`, map[string]any{"serviceId": "web"}, 3},
		{`{ customDomains(id: "web", limit: 1) { name } }`, map[string]any{"serviceId": "web", "limit": 1}, 1},
		{`{ customDomains(id: "web", limit: 100) { name } }`, map[string]any{"serviceId": "web", "limit": 100}, 3},
		// A zero is every domain, as REST reads it (w6/m1164).
		{`{ customDomains(id: "web", limit: 0) { name } }`, map[string]any{"serviceId": "web", "limit": 0}, 3},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s errors: %v", tc.gql, res.Errors)
		}
		if got := len(res.Data.(map[string]any)["customDomains"].([]any)); got != tc.want {
			t.Errorf("GraphQL %s = %d, want %d", tc.gql, got, tc.want)
		}
		out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_custom_domains", Arguments: tc.args})
		if err != nil || out.IsError {
			t.Fatalf("MCP %v: %v isErr=%v", tc.args, err, out != nil && out.IsError)
		}
		var mcpRes domainListResult
		payload, _ := json.Marshal(out.StructuredContent)
		if err := json.Unmarshal(payload, &mcpRes); err != nil {
			t.Fatalf("decode MCP result: %v", err)
		}
		if len(mcpRes.CustomDomains) != tc.want {
			t.Errorf("MCP %v = %d, want %d", tc.args, len(mcpRes.CustomDomains), tc.want)
		}
	}
}

func seedThreeBuildSources(t *testing.T) (*Service, context.Context) {
	t.Helper()
	svc, _, ctx := newBuildSourceService(t)
	for _, name := range []string{"one", "two", "three"} {
		req := monorepoSource
		req.Name = "Source " + name
		req.Git = &BuildSourceGit{RepoURL: "https://github.com/acme/" + name, Branch: "main", Runtime: "node", BuildCommand: "make"}
		if _, err := svc.CreateBuildSource(ctx, req); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	return svc, ctx
}

func TestOutOfRangeBuildSourceLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc, ctx := seedThreeBuildSources(t)

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	c1, c2 := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, c1, nil); err != nil {
		t.Fatal(err)
	}
	cli := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := cli.Connect(ctx, c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	for _, bad := range []int{-5, -1, 101, 500} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ buildSources(limit: %d) { id } }`, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("GraphQL buildSources limit=%d errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}

		out, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_build_sources",
			Arguments: map[string]any{"limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP list_build_sources limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(out.Content)
		if !out.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
			t.Errorf("MCP list_build_sources limit=%d isErr=%v content=%s, want %q", bad, out.IsError, raw, coretest.LimitRefusal(bad))
		}
	}

	for _, tc := range []struct {
		gql  string
		args map[string]any
		want int
	}{
		{`{ buildSources { id } }`, map[string]any{}, 3},
		{`{ buildSources(limit: 1) { id } }`, map[string]any{"limit": 1}, 1},
		{`{ buildSources(limit: 100) { id } }`, map[string]any{"limit": 100}, 3},
		// A zero is every build source, as REST reads it (w6/m1164).
		{`{ buildSources(limit: 0) { id } }`, map[string]any{"limit": 0}, 3},
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s errors: %v", tc.gql, res.Errors)
		}
		if got := len(res.Data.(map[string]any)["buildSources"].([]any)); got != tc.want {
			t.Errorf("GraphQL %s = %d, want %d", tc.gql, got, tc.want)
		}
		out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_build_sources", Arguments: tc.args})
		if err != nil || out.IsError {
			t.Fatalf("MCP %v: %v isErr=%v", tc.args, err, out != nil && out.IsError)
		}
		var mcpRes listBuildSourcesResult
		payload, _ := json.Marshal(out.StructuredContent)
		if err := json.Unmarshal(payload, &mcpRes); err != nil {
			t.Fatalf("decode MCP result: %v", err)
		}
		if len(mcpRes.BuildSources) != tc.want {
			t.Errorf("MCP %v = %d, want %d", tc.args, len(mcpRes.BuildSources), tc.want)
		}
	}
}

func TestOutOfRangeBlueprintSyncsLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	fs := newFakeBlueprintStore(store.Blueprint{ID: "bp-1", TenantID: "tea-a", Name: "stack"})
	svc := newBlueprintService(fs, fakeWorkspace{"user-a": "tea-a"})
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "session"})

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	c1, c2 := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, c1, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	for _, bad := range []int{-5, -1, 101, 500} {
		fs.gotSyncLimit = 0
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ blueprintSyncs(id: "bp-1", ownerId: "tea-a", limit: %d) { id } }`, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("GraphQL blueprintSyncs limit=%d errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}
		if fs.gotSyncLimit != 0 {
			t.Errorf("GraphQL blueprintSyncs limit=%d reached store with %d", bad, fs.gotSyncLimit)
		}

		fs.gotSyncLimit = 0
		out, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_blueprint_syncs",
			Arguments: map[string]any{"id": "bp-1", "limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP list_blueprint_syncs limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(out.Content)
		if !out.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
			t.Errorf("MCP list_blueprint_syncs limit=%d isErr=%v content=%s, want %q", bad, out.IsError, raw, coretest.LimitRefusal(bad))
		}
		if fs.gotSyncLimit != 0 {
			t.Errorf("MCP list_blueprint_syncs limit=%d reached store with %d", bad, fs.gotSyncLimit)
		}
	}

	// Omitted defaults to DefaultPageLimit (20); valid 1 and 100 reach the store.
	for _, tc := range []struct {
		gql  string
		args map[string]any
		want int
	}{
		{`{ blueprintSyncs(id: "bp-1", ownerId: "tea-a") { id } }`, map[string]any{"id": "bp-1"}, core.DefaultPageLimit},
		{`{ blueprintSyncs(id: "bp-1", ownerId: "tea-a", limit: 1) { id } }`, map[string]any{"id": "bp-1", "limit": 1}, 1},
		{`{ blueprintSyncs(id: "bp-1", ownerId: "tea-a", limit: 100) { id } }`, map[string]any{"id": "bp-1", "limit": 100}, 100},
		// A zero is a history's first 1000, as REST reads it (core.ZeroFirstThousand, w6/m1164).
		{`{ blueprintSyncs(id: "bp-1", ownerId: "tea-a", limit: 0) { id } }`, map[string]any{"id": "bp-1", "limit": 0}, int(core.ZeroFirstThousand)},
	} {
		fs.gotSyncLimit = 0
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.gql})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL %s errors: %v", tc.gql, res.Errors)
		}
		if fs.gotSyncLimit != tc.want {
			t.Errorf("GraphQL %s store limit = %d, want %d", tc.gql, fs.gotSyncLimit, tc.want)
		}

		fs.gotSyncLimit = 0
		out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_blueprint_syncs", Arguments: tc.args})
		if err != nil || out.IsError {
			t.Fatalf("MCP %v: %v isErr=%v", tc.args, err, out != nil && out.IsError)
		}
		if fs.gotSyncLimit != tc.want {
			t.Errorf("MCP %v store limit = %d, want %d", tc.args, fs.gotSyncLimit, tc.want)
		}
	}
}

func TestOmittedBuildSourceLimitKeepsTheDefaultPage(t *testing.T) {
	svc, ctx := seedThreeBuildSources(t)

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/build-sources", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST omitted: status %d (%s)", rec.Code, rec.Body.String())
	}
	var restPage []buildSourceWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &restPage); err != nil {
		t.Fatalf("decode REST page: %v (%s)", err, rec.Body.String())
	}
	if len(restPage) != 3 {
		t.Errorf("REST omitted limit returned %d build sources, want all 3", len(restPage))
	}
}
