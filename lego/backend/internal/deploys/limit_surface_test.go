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

package deploys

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

	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// limit_surface_test.go pins the pagination limit contract of the build-source
// builds list across GraphQL and MCP (matching REST's OpenAPI limitParam
// 1..100 check): omitted keeps the default page, valid 1..100 pages as asked,
// and out-of-range values (<= 0 or > 100) fail with ErrBadRequest.

func seedThreeBuilds(t *testing.T) (*Service, string) {
	t.Helper()
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"))
	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if _, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{}); err != nil {
			t.Fatalf("TriggerBuild %d: %v", i, err)
		}
	}
	return svc, "bds-git"
}

func countRESTBuilds(t *testing.T, svc *Service, path string) int {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s: status %d (%s)", path, rec.Code, rec.Body.String())
	}
	var page []BuildView
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode %s: %v (%s)", path, err, rec.Body.String())
	}
	return len(page)
}

func countGraphQLBuilds(t *testing.T, svc *Service, bdsID, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `{ builds(buildSourceId: "` + bdsID + `"` + limitClause + `) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	builds, ok := res.Data.(map[string]any)["builds"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(builds)
}

func countMCPBuilds(t *testing.T, svc *Service, args map[string]any) int {
	t.Helper()
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	c1, c2 := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, c1, nil); err != nil {
		t.Fatal(err)
	}
	cli := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	cs, err := cli.Connect(ctx, c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	out, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_build_source_builds", Arguments: args})
	if err != nil || out.IsError {
		t.Fatalf("list_build_source_builds(%v): %v isErr=%v", args, err, out != nil && out.IsError)
	}
	var res listBuildsResult
	payload, _ := json.Marshal(out.StructuredContent)
	if err := json.Unmarshal(payload, &res); err != nil {
		t.Fatalf("decode list_build_source_builds(%v): %v", args, err)
	}
	return len(res.Builds)
}

func TestOutOfRangeBuildLimitRejectedOnGraphQLAndMCP(t *testing.T) {
	// Render's sentences for each limit (w6/361): coretest.LimitRefusal.
	svc, bdsID := seedThreeBuilds(t)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	c1, c2 := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, c1, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, c2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })

	for _, bad := range []int{-5, -1, 101, 500} {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: fmt.Sprintf(`{ builds(buildSourceId: %q, limit: %d) { id } }`, bdsID, bad),
		})
		if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, coretest.LimitRefusal(bad)) {
			t.Errorf("GraphQL builds limit=%d errors = %v, want %q", bad, res.Errors, coretest.LimitRefusal(bad))
		}

		out, err := cs.CallTool(ctx, &mcp.CallToolParams{
			Name:      "list_build_source_builds",
			Arguments: map[string]any{"buildSourceId": bdsID, "limit": bad},
		})
		if err != nil {
			t.Fatalf("MCP list_build_source_builds limit=%d transport err: %v", bad, err)
		}
		raw, _ := json.Marshal(out.Content)
		if !out.IsError || !strings.Contains(string(raw), coretest.LimitRefusal(bad)) {
			t.Errorf("MCP list_build_source_builds limit=%d isErr=%v content=%s, want %q", bad, out.IsError, raw, coretest.LimitRefusal(bad))
		}
	}

	if got := countGraphQLBuilds(t, svc, bdsID, `, limit: 1`); got != 1 {
		t.Errorf("GraphQL limit: 1 returned %d builds, want 1", got)
	}
	if got := countMCPBuilds(t, svc, map[string]any{"buildSourceId": bdsID, "limit": 1}); got != 1 {
		t.Errorf("MCP limit 1 returned %d builds, want 1", got)
	}
	if got := countGraphQLBuilds(t, svc, bdsID, `, limit: 100`); got != 3 {
		t.Errorf("GraphQL limit: 100 returned %d builds, want 3", got)
	}
	if got := countMCPBuilds(t, svc, map[string]any{"buildSourceId": bdsID, "limit": 100}); got != 3 {
		t.Errorf("MCP limit 100 returned %d builds, want 3", got)
	}
	// A zero is every build up to the first 1000, as REST reads it (core.ZeroFirstThousand).
	if got := countRESTBuilds(t, svc, "/v1/build-sources/"+bdsID+"/builds?limit=0"); got != 3 {
		t.Errorf("REST limit=0 returned %d builds, want all 3", got)
	}
	if got := countGraphQLBuilds(t, svc, bdsID, `, limit: 0`); got != 3 {
		t.Errorf("GraphQL limit: 0 returned %d builds, want all 3", got)
	}
	if got := countMCPBuilds(t, svc, map[string]any{"buildSourceId": bdsID, "limit": 0}); got != 3 {
		t.Errorf("MCP limit 0 returned %d builds, want all 3", got)
	}
}

func TestOmittedBuildLimitKeepsTheDefaultPage(t *testing.T) {
	svc, bdsID := seedThreeBuilds(t)
	if got := countRESTBuilds(t, svc, "/v1/build-sources/"+bdsID+"/builds"); got != 3 {
		t.Errorf("REST omitted limit returned %d builds, want all 3 in the default page", got)
	}
	if got := countGraphQLBuilds(t, svc, bdsID, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d builds, want all 3 in the default page", got)
	}
	if got := countMCPBuilds(t, svc, map[string]any{"buildSourceId": bdsID}); got != 3 {
		t.Errorf("MCP omitted limit returned %d builds, want all 3 in the default page", got)
	}
}
