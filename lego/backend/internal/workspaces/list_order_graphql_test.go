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

package workspaces

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// A paged GraphQL workspaces list walks in REST's order (creation order, the
// store's order), not id order, so the first page names the same workspace on
// both surfaces even when creation order and id order disagree.
func TestGraphQLWorkspacesPageMatchesRESTOrder(t *testing.T) {
	st := newFakeStore()
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i, id := range []string{"tea-c", "tea-a", "tea-b"} {
		st.tenants[id] = store.Tenant{ID: id, Name: id, Plan: "pro",
			CreatedAt: base.Add(time.Duration(i) * time.Hour)}
		st.members[id] = []store.TenantMember{{TenantID: id, Subject: "user-a", Role: "admin"}}
	}
	svc := &Service{Base: &core.Base{Authz: &fakeChecker{allow: true}, Workspace: &fakeResolver{store: st}}, Store: st}
	ctx := ctxAs("user-a")

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ workspaces(limit: 1) { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	items := res.Data.(map[string]any)["workspaces"].([]any)
	if len(items) != 1 {
		t.Fatalf("GraphQL rows = %v, want one", items)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/owners?limit=1", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST list = %d %s", rec.Code, rec.Body)
	}
	var rows []struct {
		Owner struct{ ID string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("REST rows = %+v (%v), body %s", rows, err, rec.Body)
	}
	if got := items[0].(map[string]any)["id"].(string); got != rows[0].Owner.ID {
		t.Errorf("GraphQL first page = %q, REST first page = %q", got, rows[0].Owner.ID)
	}
}
