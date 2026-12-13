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
	"slices"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// descBlueprintStore mirrors PGStore.ListBlueprints' ORDER BY created_at DESC
// over the fake's map, so a list's store order is newest-first while REST and
// MCP answer it id-ordered (StablePage(…, true, …)).
type descBlueprintStore struct{ *fakeBlueprintStore }

func (d descBlueprintStore) ListBlueprints(ctx context.Context, tenantID string) ([]store.Blueprint, error) {
	out, err := d.fakeBlueprintStore.ListBlueprints(ctx, tenantID)
	slices.SortFunc(out, func(a, b store.Blueprint) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, err
}

// An unpaged GraphQL blueprints list answers in REST's id order, not the
// store's newest-first (w2/121's rule, completed for the fields it did not
// reach): one workspace must not read two orders off two surfaces.
func TestGraphQLBlueprintsUnpagedMatchesRESTOrder(t *testing.T) {
	st := newFakeBlueprintStore()
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := range 3 {
		id := ids.New(ids.Blueprint)
		synced := base.Add(time.Duration(i) * time.Hour)
		// LastSyncAt stamps the row approved; without it an in_sync row reads
		// created and REST's approved list excludes it (toBlueprintView).
		st.blueprints[id] = store.Blueprint{ID: id, TenantID: "tea-a", Name: "stack",
			Repo: "https://github.com/a/app", Branch: "main", Path: "render.yaml",
			Status: store.BlueprintStatusInSync, CreatedAt: synced, LastSyncAt: &synced}
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(), Namespace: "default",
		Workspace: fakeWorkspace{"user-a": "tea-a"}}, Blueprints: descBlueprintStore{st}}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-a", Method: "oauth2"})

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/blueprints?ownerId=tea-a", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST list = %d %s", rec.Code, rec.Body)
	}
	var restRows []struct{ Cursor string }
	if err := json.Unmarshal(rec.Body.Bytes(), &restRows); err != nil {
		t.Fatal(err)
	}
	restIDs := make([]string, len(restRows))
	for i, r := range restRows {
		restIDs[i] = r.Cursor
	}

	out := graphql.Do(graphql.Params{Schema: blueprintSchema(t, svc), Context: ctx,
		RequestString: `{ blueprints(ownerId:"tea-a") { id } }`})
	if len(out.Errors) > 0 {
		t.Fatalf("GraphQL: %v", out.Errors)
	}
	rows := out.Data.(map[string]any)["blueprints"].([]any)
	gqlIDs := make([]string, len(rows))
	for i, r := range rows {
		gqlIDs[i] = r.(map[string]any)["id"].(string)
	}
	if !slices.Equal(gqlIDs, restIDs) {
		t.Errorf("GraphQL unpaged blueprints = %v, REST = %v", gqlIDs, restIDs)
	}
}

// A paged GraphQL services list walks in REST's order (the list's own order,
// cursor=id), not id order, so the first page names the same service on both
// surfaces even when name order and creation order disagree.
func TestGraphQLServicesPageMatchesRESTOrder(t *testing.T) {
	svc, _ := newService(nil,
		managedApp("zeta", "srv-aaaaaaaaaaaaaaaaaaaa"),
		managedApp("alpha", "srv-zzzzzzzzzzzzzzzzzzzz"))
	ctx := context.Background()

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	validated(t, mux).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services?limit=1", nil).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST list = %d %s", rec.Code, rec.Body)
	}
	var restRows []struct {
		Service struct{ Name string }
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &restRows); err != nil || len(restRows) != 1 {
		t.Fatalf("REST rows = %+v (%v), body %s", restRows, err, rec.Body)
	}

	out := graphql.Do(graphql.Params{Schema: gqlSchema(t, svc), Context: ctx,
		RequestString: `{ services(limit: 1) { name } }`})
	if len(out.Errors) > 0 {
		t.Fatalf("GraphQL: %v", out.Errors)
	}
	rows := out.Data.(map[string]any)["services"].([]any)
	if len(rows) != 1 {
		t.Fatalf("GraphQL rows = %v, want one", rows)
	}
	if got := rows[0].(map[string]any)["name"].(string); got != restRows[0].Service.Name {
		t.Errorf("GraphQL first page = %q, REST first page = %q", got, restRows[0].Service.Name)
	}
}
