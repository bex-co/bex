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

package postgres

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// A workspace's Postgres list answers in one order on every surface (w2/121,
// completed in #463 for the fields it reached): REST pages in stable id
// order, so an unpaged GraphQL list and the MCP list must too. #463 left
// databases on gqlutil.Page on the theory that the view id (the CR name) is
// "listed in name order within one namespace" — but ListPostgres lists
// cluster-wide by tenant label (DatastoreListOptions), spanning the shared
// namespace and the workspace's own, and a cluster-wide list orders by
// namespace then name. Mid-cutover (an un-migrated database still in the
// shared namespace beside a migrated one in its own), store order and id
// order disagree, and the unpaged GraphQL/MCP lists read the store's.
func TestDatastoreListOrderAgreesAcrossSurfaces(t *testing.T) {
	svc, cl := newService()
	svc.Workspace = fakeWorkspace{"user-a": "tea-a"}
	// Seed the shared-namespace database first and with the later id: both
	// the API server's namespace/name list order ("default" < "tea-a") and
	// insertion order put dpg-zzz ahead of dpg-aaa, the reverse of id order.
	for _, db := range []*appv1alpha1.Database{
		{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-zzz", Namespace: "default",
				Labels: map[string]string{core.LabelTenant: "tea-a"}},
			Spec:   appv1alpha1.DatabaseSpec{Plan: "free", Public: true},
			Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
		},
		{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-aaa", Namespace: "tea-a",
				Labels: map[string]string{core.LabelTenant: "tea-a"}},
			Spec:   appv1alpha1.DatabaseSpec{Plan: "free", Public: true},
			Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady},
		},
	} {
		if err := cl.Create(t.Context(), db); err != nil {
			t.Fatalf("seed %s: %v", db.Name, err)
		}
	}

	// REST control: the stable-id-ordered first page.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/postgres?ownerId=tea-a", nil).WithContext(ctxAs("user-a")))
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
	if !slices.IsSorted(restIDs) || len(restIDs) != 2 {
		t.Fatalf("REST ids = %v, want both databases in id order", restIDs)
	}

	// Unpaged GraphQL: the whole list, in REST's order.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	out := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
		RequestString: `{ databases(ownerId:"tea-a") { id } }`})
	if len(out.Errors) > 0 {
		t.Fatalf("GraphQL: %v", out.Errors)
	}
	rows := out.Data.(map[string]any)["databases"].([]any)
	gqlIDs := make([]string, len(rows))
	for i, r := range rows {
		gqlIDs[i] = r.(map[string]any)["id"].(string)
	}
	if !slices.Equal(gqlIDs, restIDs) {
		t.Errorf("GraphQL unpaged databases = %v, REST = %v", gqlIDs, restIDs)
	}

	// MCP list: the same order again.
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := core.WithWorkspace(ctxAs("user-a"), "tea-a")
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("mcp connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("mcp client: %v", err)
	}
	defer cs.Close()
	listed, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_postgres_instances"})
	if err != nil || listed.IsError {
		t.Fatalf("list_postgres_instances: err=%v result=%+v", err, listed)
	}
	var list []renderPostgres
	rendertest.DecodeMCPText(t, listed, &list)
	mcpIDs := make([]string, len(list))
	for i, pg := range list {
		mcpIDs[i] = pg.ID
	}
	if !slices.Equal(mcpIDs, restIDs) {
		t.Errorf("MCP databases = %v, REST = %v", mcpIDs, restIDs)
	}
}
