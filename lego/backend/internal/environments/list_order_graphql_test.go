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
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// seedCreatedOrderEnvironments plants three environments whose creation order
// (the store's one order: created_at, then id) disagrees with id order: the
// earliest-created carries the largest id. Their ids are minted in order and
// dealt back-to-front, as concurrent creates committing out of mint order
// produce. It returns the earliest-created environment's public id.
func seedCreatedOrderEnvironments(t *testing.T) (*Service, string) {
	t.Helper()
	st := newFakeStore()
	st.addProject(store.Project{ID: "prj-1", TenantID: "tea-a", Name: "web-stack"})
	svc, _ := newServiceWithClient(st)
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	minted := []string{ids.New(ids.Environment), ids.New(ids.Environment), ids.New(ids.Environment)}
	// minted[0] < minted[1] < minted[2]; earliest creation gets minted[2].
	for i := range minted {
		durable := minted[2-i]
		st.envs[durable] = store.Environment{ID: durable, ProjectID: "prj-1", TenantID: "tea-a",
			Name: []string{"dev", "staging", "prod"}[i], CreatedAt: base.Add(time.Duration(i) * time.Hour)}
	}
	return svc, ids.EnvironmentPublicID(minted[2])
}

// A paged GraphQL or MCP environment list walks in REST's order (creation,
// then id), not id order, so the first page names the same environment on
// every surface.
func TestEnvironmentListPageMatchesRESTOrder(t *testing.T) {
	svc, first := seedCreatedOrderEnvironments(t)
	ctx := ctxAs("user-a")

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ environments(projectId: "prj-1", limit: 1) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	items := res.Data.(map[string]any)["environments"].([]any)
	if len(items) != 1 {
		t.Fatalf("GraphQL rows = %v, want one", items)
	}
	if got := items[0].(map[string]any)["id"].(string); got != first {
		t.Errorf("GraphQL first page = %q, want earliest-created %q", got, first)
	}

	cs := newMCPClient(t, ctx, svc)
	mres, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_environments",
		Arguments: map[string]any{"projectId": "prj-1", "limit": 1}})
	if err != nil || mres.IsError {
		t.Fatalf("MCP list_environments: %v isErr=%v", err, mres != nil && mres.IsError)
	}
	var out environmentsResult
	payload, _ := json.Marshal(mres.StructuredContent)
	if err := json.Unmarshal(payload, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Environments) != 1 || out.Environments[0].ID != first {
		t.Errorf("MCP first page = %+v, want earliest-created %q", out.Environments, first)
	}

	// REST's first page (its default limit pages in creation order) names
	// the same environment.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := doREST(t, mux, http.MethodGet, "/v1/environments?projectId=prj-1&limit=1", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("REST list = %d %s", rec.Code, rec.Body)
	}
	var rows []struct{ Cursor string }
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("REST rows = %+v (%v), body %s", rows, err, rec.Body)
	}
	if rows[0].Cursor != first {
		t.Errorf("REST first page = %q, want earliest-created %q", rows[0].Cursor, first)
	}
}
