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
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// limit_surface_test.go pins the explicit-zero limit contract of the
// environment list on all three surfaces. An omitted limit keeps each
// surface's default (REST: the first page; GraphQL/MCP: the historical
// complete list), but an explicit limit=0 is a degenerate page size and
// floors at one item everywhere — REST's `?limit=0` through core.PageParams
// and GraphQL's limit: 0 through gqlutil.Page.
//
// The MCP tool used to conflate the two: its non-pointer Limit read an
// explicit 0 as omitted and answered the complete list, disagreeing with both
// twins on the same input.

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

func TestExplicitZeroEnvironmentLimitAgreesOnEverySurface(t *testing.T) {
	svc := seedThreeEnvironments(t)
	if got := countRESTEnvironments(t, svc, "&limit=0"); got != 1 {
		t.Errorf("REST ?limit=0 returned %d environments, want the 1-item floor", got)
	}
	if got := countGraphQLEnvironments(t, svc, `, limit: 0`); got != 1 {
		t.Errorf("GraphQL limit: 0 returned %d environments, want the 1-item floor", got)
	}
	if got := countMCPEnvironments(t, svc, map[string]any{"projectId": "prj-1", "limit": 0}); got != 1 {
		t.Errorf("MCP limit 0 returned %d environments, want the 1-item floor", got)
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
