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

package sandbox

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the explicit-zero limit contract of the sandbox
// execution history on all three surfaces. An omitted limit keeps the default
// page, but an explicit limit=0 is a degenerate page size and floors at one
// item everywhere — REST's `?limit=0` through core.PageParams.
//
// The GraphQL and MCP adapters used to be presence-blind: a bare
// core.PageLimitOrDefault(gqlutil.Int(...)) / PageLimitOrDefault(in.Limit)
// read answered the default page for an explicit zero, disagreeing with REST
// on the same input.

func seedThreeExecutions(f *connectFixture) {
	rows := []store.SandboxExecution{}
	for _, id := range []string{"exe-1", "exe-2", "exe-3"} {
		rows = append(rows, store.SandboxExecution{
			ID: id, WorkspaceID: "tea-a", SandboxID: "os-1",
			Type: "runs", Operation: "sync", Subject: "id-a",
			StartedAt: time.Now().UTC().Truncate(time.Second),
		})
	}
	f.svc.Executions = &fakeExecutions{rows: rows}
}

func countRESTExecutions(t *testing.T, f *connectFixture, query string) int {
	t.Helper()
	var out []ExecutionEnvelope
	if code := getJSON(t, f.api.URL+"/v1/sandboxes/os-1/execs"+query, &out); code != 200 {
		t.Fatalf("GET execs%s: status %d (%v)", query, code, out)
	}
	return len(out)
}

func countGraphQLExecutions(t *testing.T, f *connectFixture, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: f.svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: identityCtx("id-a"),
		RequestString: `{ sandboxExecutions(id: "os-1"` + limitClause + `) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	execs, ok := res.Data.(map[string]any)["sandboxExecutions"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(execs)
}

func countMCPExecutions(t *testing.T, f *connectFixture, args map[string]any) int {
	t.Helper()
	ctx := identityCtx("id-a")
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	f.svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_sandbox_executions", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_sandbox_executions(%v): %v isErr=%v", args, err, res != nil && res.IsError)
	}
	var out listExecutionsResult
	payload, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("decode list_sandbox_executions(%v): %v", args, err)
	}
	return len(out.Executions)
}

func TestExplicitZeroExecutionLimitAgreesOnEverySurface(t *testing.T) {
	f := newConnectFixture(t, "id-a", nil)
	seedThreeExecutions(f)
	if got := countRESTExecutions(t, f, "?limit=0"); got != 1 {
		t.Errorf("REST ?limit=0 returned %d executions, want the 1-item floor", got)
	}
	if got := countGraphQLExecutions(t, f, `, limit: 0`); got != 1 {
		t.Errorf("GraphQL limit: 0 returned %d executions, want the 1-item floor", got)
	}
	if got := countMCPExecutions(t, f, map[string]any{"id": "os-1", "limit": 0}); got != 1 {
		t.Errorf("MCP limit 0 returned %d executions, want the 1-item floor", got)
	}
}

func TestOmittedExecutionLimitKeepsTheDefaultPage(t *testing.T) {
	f := newConnectFixture(t, "id-a", nil)
	seedThreeExecutions(f)
	if got := countRESTExecutions(t, f, ""); got != 3 {
		t.Errorf("REST omitted limit returned %d executions, want all 3 in the default page", got)
	}
	if got := countGraphQLExecutions(t, f, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d executions, want all 3 in the default page", got)
	}
	if got := countMCPExecutions(t, f, map[string]any{"id": "os-1"}); got != 3 {
		t.Errorf("MCP omitted limit returned %d executions, want all 3 in the default page", got)
	}
}

// limit_surface_groups_test.go pins the same explicit-zero contract for the
// sandbox group list: its GraphQL and MCP adapters used the same
// presence-blind reads and disagreed with REST's `?limit=0` on the same
// input. The group verb pages in memory, so the fake store answers every row
// and the page sizes under test are the adapters'.

func groupLimitService() *Service {
	return &Service{
		Base: &core.Base{Namespace: "default", Workspace: fakeWorkspace{"id-a": "tea-a"}},
		Groups: &fakeGroupStore{groups: map[string]store.SandboxGroup{
			"sbg-1": {ID: "sbg-1", WorkspaceID: "tea-a", Name: "one", ConcurrencyLimit: 2},
			"sbg-2": {ID: "sbg-2", WorkspaceID: "tea-a", Name: "two", ConcurrencyLimit: 2},
			"sbg-3": {ID: "sbg-3", WorkspaceID: "tea-a", Name: "three", ConcurrencyLimit: 2},
		}},
	}
}

func countRESTGroups(t *testing.T, svc *Service, query string) int {
	t.Helper()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	req := httptest.NewRequest(http.MethodGet, "/v1/sandbox-groups?ownerId=tea-a"+query, nil).WithContext(identityCtx("id-a"))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET groups%s: status %d (%s)", query, rec.Code, rec.Body.String())
	}
	var page []GroupEnvelope
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode groups%s: %v (%s)", query, err, rec.Body.String())
	}
	return len(page)
}

func countGraphQLGroups(t *testing.T, svc *Service, limitClause string) int {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: identityCtx("id-a"),
		RequestString: `{ sandboxGroups` + limitClause + ` { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("query %q errors: %v", limitClause, res.Errors)
	}
	groups, ok := res.Data.(map[string]any)["sandboxGroups"].([]any)
	if !ok {
		t.Fatalf("query %q data: %#v", limitClause, res.Data)
	}
	return len(groups)
}

func countMCPGroups(t *testing.T, svc *Service, args map[string]any) int {
	t.Helper()
	ctx := identityCtx("id-a")
	server := mcp.NewServer(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil)
	svc.RegisterMCP(server)
	serverTransport, clientTransport := mcp.NewInMemoryTransports()
	if _, err := server.Connect(ctx, serverTransport, nil); err != nil {
		t.Fatal(err)
	}
	client, err := mcp.NewClient(&mcp.Implementation{Name: "sandbox-test", Version: "0"}, nil).Connect(ctx, clientTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close() })
	res, err := client.CallTool(ctx, &mcp.CallToolParams{Name: "list_sandbox_groups", Arguments: args})
	if err != nil || res.IsError {
		t.Fatalf("list_sandbox_groups(%v): %v isErr=%v", args, err, res != nil && res.IsError)
	}
	var out listGroupsResult
	payload, _ := json.Marshal(res.StructuredContent)
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatalf("decode list_sandbox_groups(%v): %v", args, err)
	}
	return len(out.SandboxGroups)
}

func TestExplicitZeroGroupLimitAgreesOnEverySurface(t *testing.T) {
	svc := groupLimitService()
	if got := countRESTGroups(t, svc, "&limit=0"); got != 1 {
		t.Errorf("REST ?limit=0 returned %d groups, want the 1-item floor", got)
	}
	if got := countGraphQLGroups(t, svc, "(limit: 0)"); got != 1 {
		t.Errorf("GraphQL limit: 0 returned %d groups, want the 1-item floor", got)
	}
	if got := countMCPGroups(t, svc, map[string]any{"limit": 0}); got != 1 {
		t.Errorf("MCP limit 0 returned %d groups, want the 1-item floor", got)
	}
}

func TestOmittedGroupLimitKeepsTheDefaultPage(t *testing.T) {
	svc := groupLimitService()
	if got := countRESTGroups(t, svc, ""); got != 3 {
		t.Errorf("REST omitted limit returned %d groups, want all 3 in the default page", got)
	}
	if got := countGraphQLGroups(t, svc, ""); got != 3 {
		t.Errorf("GraphQL omitted limit returned %d groups, want all 3 in the default page", got)
	}
	if got := countMCPGroups(t, svc, map[string]any{}); got != 3 {
		t.Errorf("MCP omitted limit returned %d groups, want all 3 in the default page", got)
	}
}
