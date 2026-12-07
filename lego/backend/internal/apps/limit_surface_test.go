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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// limit_surface_test.go pins the explicit-zero limit contract of the custom
// domain list and the build source list on all three surfaces. An omitted
// limit keeps each surface's default, but an explicit limit=0 is a degenerate
// page size and floors at one item everywhere — REST's `?limit=0` through
// core.PageParams and GraphQL's limit: 0 through gqlutil.Page.
//
// The MCP tools used to conflate the two: their non-pointer Limit read an
// explicit 0 as omitted and answered the complete list, while the GraphQL
// buildSources resolver answered the default page, disagreeing with REST on
// the same input.

func limitTestCtx() context.Context {
	return core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})
}

func TestExplicitZeroDomainLimitAgreesOnEverySurface(t *testing.T) {
	svc, _ := newService(nil, appWithHosts("web", "a.example.com", "b.example.com", "c.example.com"))
	ctx := limitTestCtx()

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/web/custom-domains?limit=0", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST ?limit=0: status %d (%s)", rec.Code, rec.Body.String())
	}
	var restPage []renderCustomDomain
	if err := json.Unmarshal(rec.Body.Bytes(), &restPage); err != nil {
		t.Fatalf("decode REST page: %v (%s)", err, rec.Body.String())
	}
	if len(restPage) != 1 {
		t.Errorf("REST ?limit=0 returned %d domains, want the 1-item floor", len(restPage))
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ customDomains(id: "web", limit: 0) { name } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", res.Errors)
	}
	if got := len(res.Data.(map[string]any)["customDomains"].([]any)); got != 1 {
		t.Errorf("GraphQL limit: 0 returned %d domains, want the 1-item floor", got)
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
	out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_custom_domains", Arguments: map[string]any{"serviceId": "web", "limit": 0}})
	if err != nil || out.IsError {
		t.Fatalf("MCP list_custom_domains: %v isErr=%v", err, out != nil && out.IsError)
	}
	var mcpRes domainListResult
	payload, _ := json.Marshal(out.StructuredContent)
	if err := json.Unmarshal(payload, &mcpRes); err != nil {
		t.Fatalf("decode MCP result: %v", err)
	}
	if len(mcpRes.CustomDomains) != 1 {
		t.Errorf("MCP limit 0 returned %d domains, want the 1-item floor", len(mcpRes.CustomDomains))
	}
}

func seedThreeBuildSources(t *testing.T) (*Service, context.Context) {
	t.Helper()
	svc, _, ctx := newBuildSourceService(t)
	for i, name := range []string{"one", "two", "three"} {
		req := monorepoSource
		req.Name = "Source " + name
		req.Git = &BuildSourceGit{RepoURL: "https://github.com/acme/" + name, Branch: "main", Runtime: "node", BuildCommand: "make"}
		_ = i
		if _, err := svc.CreateBuildSource(ctx, req); err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
	}
	return svc, ctx
}

func TestExplicitZeroBuildSourceLimitAgreesOnEverySurface(t *testing.T) {
	svc, ctx := seedThreeBuildSources(t)

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/build-sources?limit=0", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST ?limit=0: status %d (%s)", rec.Code, rec.Body.String())
	}
	var restPage []buildSourceWithCursor
	if err := json.Unmarshal(rec.Body.Bytes(), &restPage); err != nil {
		t.Fatalf("decode REST page: %v (%s)", err, rec.Body.String())
	}
	if len(restPage) != 1 {
		t.Errorf("REST ?limit=0 returned %d build sources, want the 1-item floor", len(restPage))
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: `{ buildSources(limit: 0) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL errors: %v", res.Errors)
	}
	if got := len(res.Data.(map[string]any)["buildSources"].([]any)); got != 1 {
		t.Errorf("GraphQL limit: 0 returned %d build sources, want the 1-item floor", got)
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
	out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_build_sources", Arguments: map[string]any{"limit": 0}})
	if err != nil || out.IsError {
		t.Fatalf("MCP list_build_sources: %v isErr=%v", err, out != nil && out.IsError)
	}
	var mcpRes listBuildSourcesResult
	payload, _ := json.Marshal(out.StructuredContent)
	if err := json.Unmarshal(payload, &mcpRes); err != nil {
		t.Fatalf("decode MCP result: %v", err)
	}
	if len(mcpRes.BuildSources) != 1 {
		t.Errorf("MCP limit 0 returned %d build sources, want the 1-item floor", len(mcpRes.BuildSources))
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
