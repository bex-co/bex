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
	"slices"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// createdOrderProjectStore answers ListProjects in creation order, mirroring
// PGStore's ORDER BY created_at, which need not be id order (concurrent
// creates commit out of mint order; equal timestamps have no tiebreak).
type createdOrderProjectStore struct {
	*fakeProjectStore
	rows []store.Project
}

func (s createdOrderProjectStore) ListProjects(_ context.Context, tenantID string) ([]store.Project, error) {
	out := make([]store.Project, 0, len(s.rows))
	for _, p := range s.rows {
		if p.TenantID == tenantID {
			out = append(out, p)
		}
	}
	return out, nil
}

// An unpaged GraphQL projects list answers in REST's id order, not the
// store's creation order (w2/121's rule): the same rows in the same order.
func TestGraphQLProjectsUnpagedMatchesRESTOrder(t *testing.T) {
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	rows := []store.Project{
		{ID: "prj-c", TenantID: "tea-a", Name: "charlie", CreatedAt: base},
		{ID: "prj-a", TenantID: "tea-a", Name: "alpha", CreatedAt: base.Add(time.Hour)},
		{ID: "prj-b", TenantID: "tea-a", Name: "bravo", CreatedAt: base.Add(2 * time.Hour)},
	}
	svc := &Service{Base: &core.Base{Authz: allowChecker{}, Workspace: defaultProjectWorkspace{}},
		Store: createdOrderProjectStore{newFakeProjectStore(rows...), rows}}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/projects", nil).WithContext(limitTestCtx()))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST list = %d %s", rec.Code, rec.Body)
	}
	var rest []struct{ Cursor string }
	if err := json.Unmarshal(rec.Body.Bytes(), &rest); err != nil {
		t.Fatal(err)
	}
	restIDs := make([]string, len(rest))
	for i, p := range rest {
		restIDs[i] = p.Cursor
	}

	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: limitTestCtx(),
		RequestString: `{ projects(ownerId: "tea-a") { id } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("GraphQL: %v", res.Errors)
	}
	items := res.Data.(map[string]any)["projects"].([]any)
	gqlIDs := make([]string, len(items))
	for i, it := range items {
		gqlIDs[i] = it.(map[string]any)["id"].(string)
	}
	if !slices.Equal(gqlIDs, restIDs) {
		t.Errorf("GraphQL unpaged projects = %v, REST = %v", gqlIDs, restIDs)
	}
}
