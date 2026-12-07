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

// dryrun_test.go — zero-side-effect assertions for w2/m29.
//
// Every test asserts that a dry-run call on REST, GraphQL, or MCP returns the
// resolved spec preview without creating or modifying any Database CR in k8s.

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// countDatabases returns the number of Database CRs in the fake client's namespace.
func countDatabases(t *testing.T, cl client.Client) int {
	t.Helper()
	var list appv1alpha1.DatabaseList
	if err := cl.List(context.Background(), &list, client.InNamespace("default")); err != nil {
		t.Fatalf("list databases: %v", err)
	}
	return len(list.Items)
}

// getDatabase fetches a single Database CR by name.
func getDatabase(t *testing.T, cl client.Client, name string) *appv1alpha1.Database {
	t.Helper()
	var d appv1alpha1.Database
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &d); err != nil {
		t.Fatalf("get database %s: %v", name, err)
	}
	return &d
}

// ---- REST ----------------------------------------------------------------

func TestRESTDryRunCreatePostgres(t *testing.T) {
	svc, cl := newService()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// dryRun in request body => 200, no CR created.
	body := `{"name":"preview-db","databaseName":"preview_data","databaseUser":"preview_owner","plan":"basic-1gb","dryRun":true}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/postgres", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run create => 200, got %d: %s", rec.Code, rec.Body)
	}
	var got PostgresView
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if !strings.HasPrefix(got.ID, "dpg-") || got.Name != "preview-db" || got.DatabaseName != "preview_data" || got.DatabaseUser != "preview_owner" || got.Plan != "basic_1gb" { // REST spelling (w8/057)
		t.Fatalf("preview wrong: %+v", got)
	}
	if n := countDatabases(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d Database(s)", n)
	}
}

func TestRESTDryRunCreatePostgresQueryParam(t *testing.T) {
	svc, cl := newService()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// dryRun via query param => 200, no CR created.
	body := `{"name":"preview-qp","plan":"free"}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/postgres?dryRun=true", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run (query param) => 200, got %d: %s", rec.Code, rec.Body)
	}
	if n := countDatabases(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d Database(s)", n)
	}
}

func TestRESTDryRunPatchPostgresPlan(t *testing.T) {
	svc, cl := newService()
	seedDatabase(t, cl, "patch-db")
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// dryRun PATCH => 200, plan not written.
	body := `{"plan":"basic-1gb","dryRun":true}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/postgres/patch-db", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run patch => 200, got %d: %s", rec.Code, rec.Body)
	}
	// The preview should reflect the new plan.
	var preview PostgresView
	_ = json.Unmarshal(rec.Body.Bytes(), &preview)
	if preview.Plan != "basic_1gb" { // Render's REST enum spelling (w8/057)
		t.Fatalf("preview plan = %v, want basic_1gb", preview.Plan)
	}
	// CR must still carry the original plan.
	got := getDatabase(t, cl, "patch-db")
	if got.Spec.Plan != "free" {
		t.Fatalf("dry-run must not modify CR, got plan=%q", got.Spec.Plan)
	}
}

// ---- GraphQL -------------------------------------------------------------

func pgGQLSchema(svc *Service) (graphql.Schema, error) {
	return graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
}

func TestGraphQLDryRunCreateDatabase(t *testing.T) {
	svc, cl := pgGQLNewService()
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { createDatabase(name:"gql-preview", plan:"basic-1gb", dryRun:true) { id name plan } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql createDatabase dryRun: %v", res.Errors)
	}
	data := res.Data.(map[string]any)["createDatabase"].(map[string]any)
	if !strings.HasPrefix(data["id"].(string), "dpg-") || data["name"] != "gql-preview" || data["plan"] != "basic-1gb" {
		t.Fatalf("preview wrong: %+v", data)
	}
	if n := countDatabases(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d Database(s)", n)
	}
}

// renameDatabase carries the same dryRun contract as updateDatabasePlan but had
// no test for it: only the applying direction was covered, so a dry run that
// silently WROTE the rename would have gone unnoticed — and the response of a
// preview and of an apply are identical, so nothing else would surface it.
func TestGraphQLDryRunRenameDatabase(t *testing.T) {
	svc, cl := pgGQLNewService()
	seedDatabase(t, cl, "gql-rename-dry")
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { renameDatabase(id:"gql-rename-dry", name:"renamed", dryRun:true) { id name } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql renameDatabase dryRun: %v", res.Errors)
	}
	preview := res.Data.(map[string]any)["renameDatabase"].(map[string]any)
	if preview["name"] != "renamed" {
		t.Fatalf("preview name = %v, want renamed", preview["name"])
	}
	if got := getDatabase(t, cl, "gql-rename-dry"); got.Spec.Name != "" {
		t.Fatalf("dry-run must not modify the CR, got spec.name=%q", got.Spec.Name)
	}
}

func TestGraphQLDryRunUpdateDatabasePlan(t *testing.T) {
	svc, cl := pgGQLNewService()
	seedDatabase(t, cl, "gql-update")
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { updateDatabasePlan(id:"gql-update", plan:"basic-1gb", dryRun:true) { id plan } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql updateDatabasePlan dryRun: %v", res.Errors)
	}
	preview := res.Data.(map[string]any)["updateDatabasePlan"].(map[string]any)
	if preview["plan"] != "basic-1gb" {
		t.Fatalf("preview plan = %v, want basic-1gb", preview["plan"])
	}
	// CR must be unchanged.
	got := getDatabase(t, cl, "gql-update")
	if got.Spec.Plan != "free" {
		t.Fatalf("dry-run must not modify CR, got plan=%q", got.Spec.Plan)
	}
}

// ---- MCP -----------------------------------------------------------------

func pgMCPClient(t *testing.T, svc *Service) (func(string, map[string]any) map[string]any, func()) {
	t.Helper()
	cs, cleanup := pgMCPSession(t, svc)
	call := func(name string, args map[string]any) map[string]any {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || res.IsError {
			t.Fatalf("%s: err=%v isErr=%v", name, err, res.IsError)
		}
		out := map[string]any{}
		if res.StructuredContent != nil {
			b, _ := json.Marshal(res.StructuredContent)
			_ = json.Unmarshal(b, &out)
		}
		return out
	}
	return call, cleanup
}

func pgMCPSession(t *testing.T, svc *Service) (*mcp.ClientSession, func()) {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	ctx := context.Background()
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	return cs, func() { _ = cs.Close() }
}

func TestMCPDryRunCreatePostgres(t *testing.T) {
	svc, cl := pgGQLNewService()
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()

	got := call("create_postgres", map[string]any{
		"name":   "mcp-preview",
		"plan":   "basic-1gb",
		"dryRun": true,
	})
	if !strings.HasPrefix(got["id"].(string), "dpg-") || got["name"] != "mcp-preview" || got["plan"] != "basic_1gb" { // REST's plan spelling (w4/m378)
		t.Fatalf("preview wrong: %+v", got)
	}
	if n := countDatabases(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d Database(s)", n)
	}
}

func TestMCPDryRunUpdatePostgresPlan(t *testing.T) {
	svc, cl := pgGQLNewService()
	seedDatabase(t, cl, "mcp-update")
	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()

	got := call("update_postgres", map[string]any{
		"postgresId": "mcp-update",
		"plan":       "basic-1gb",
		"dryRun":     true,
	})
	if got["plan"] != "basic-1gb" {
		t.Fatalf("preview plan = %v, want basic-1gb", got["plan"])
	}
	// CR must be unchanged.
	cr := getDatabase(t, cl, "mcp-update")
	if cr.Spec.Plan != "free" {
		t.Fatalf("dry-run must not modify CR, got plan=%q", cr.Spec.Plan)
	}
}

// pgGQLNewService creates a fresh service + client for GraphQL/MCP tests —
// the local newService() helper in postgres_test.go takes variadic client.Object
// which requires the scheme to be built the same way.
func pgGQLNewService() (*Service, client.Client) {
	svc, cl := newService()
	return svc, cl
}

// TestCreatePostgresAnswersTheMajorItWillRun pins w4/m378 t013: version is in
// Render's postgres schema's required list, so a create that names no version
// answers the default major the cluster will run, on REST and MCP alike, and
// stores it in spec.version. A named major is kept.
func TestCreatePostgresAnswersTheMajorItWillRun(t *testing.T) {
	svc, cl := pgGQLNewService()
	rest := serveREST(svc, http.MethodPost, "/v1/postgres", `{"name":"rest-default","plan":"basic-256mb"}`)
	if rest.Code != http.StatusCreated {
		t.Fatalf("REST create = %d: %s", rest.Code, rest.Body.String())
	}
	var restBody map[string]any
	if err := json.Unmarshal(rest.Body.Bytes(), &restBody); err != nil {
		t.Fatal(err)
	}
	if restBody["version"] != appv1alpha1.DefaultPostgresVersion {
		t.Fatalf("REST create version = %v, want %s", restBody["version"], appv1alpha1.DefaultPostgresVersion)
	}
	if cr := getDatabase(t, cl, restBody["id"].(string)); cr.Spec.Version != appv1alpha1.DefaultPostgresVersion {
		t.Fatalf("spec.version = %q, want %s", cr.Spec.Version, appv1alpha1.DefaultPostgresVersion)
	}

	call, cleanup := pgMCPClient(t, svc)
	defer cleanup()
	if got := call("create_postgres", map[string]any{"name": "mcp-default", "plan": "basic-256mb"}); got["version"] != appv1alpha1.DefaultPostgresVersion {
		t.Fatalf("MCP create version = %v, want %s", got["version"], appv1alpha1.DefaultPostgresVersion)
	}
	if got := call("create_postgres", map[string]any{"name": "mcp-sixteen", "plan": "basic-256mb", "version": "16"}); got["version"] != "16" {
		t.Fatalf("MCP create naming 16 answered version %v", got["version"])
	}
}

// TestOmittedPlanDefaultsToFreeAndEnforcesFreeLimitAcrossSurfaces pins
// w34-routine/037: omitting plan on Postgres create must resolve to "free"
// across REST, GraphQL, and MCP on dryRun and real creates alike, acquire the
// tenant free-slot lock, enforce FREE_INSTANCE_LIMIT when a free database is
// held, and defend against empty spec.plan in CreateResource.
func TestOmittedPlanDefaultsToFreeAndEnforcesFreeLimitAcrossSurfaces(t *testing.T) {
	t.Run("dryRun preview resolves omitted plan to free across surfaces", func(t *testing.T) {
		svc, cl := pgGQLNewService()

		rec := serveREST(svc, http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"rest-noplan"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST dryRun => %d: %s", rec.Code, rec.Body.String())
		}
		var restBody map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
			t.Fatal(err)
		}
		if restBody["plan"] != core.FreePlanID {
			t.Fatalf("REST dryRun plan = %v, want %q", restBody["plan"], core.FreePlanID)
		}

		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			RequestString: `mutation { createDatabase(name:"gql-noplan", dryRun:true) { id name plan } }`,
			Context:       context.Background(),
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL dryRun errors: %v", res.Errors)
		}
		gqlBody := res.Data.(map[string]any)["createDatabase"].(map[string]any)
		if gqlBody["plan"] != core.FreePlanID {
			t.Fatalf("GraphQL dryRun plan = %v, want %q", gqlBody["plan"], core.FreePlanID)
		}

		call, cleanup := pgMCPClient(t, svc)
		defer cleanup()
		mcpBody := call("create_postgres", map[string]any{"name": "mcp-noplan", "dryRun": true})
		if mcpBody["plan"] != core.FreePlanID {
			t.Fatalf("MCP dryRun plan = %v, want %q", mcpBody["plan"], core.FreePlanID)
		}

		if n := countDatabases(t, cl); n != 0 {
			t.Fatalf("dryRun must create 0 Databases, got %d", n)
		}
	})

	t.Run("omitted plan refuses second free across REST, GraphQL, and MCP", func(t *testing.T) {
		svc, cl := pgGQLNewService()
		seedDatabase(t, cl, "dpg-holder")

		for _, tc := range []struct {
			name string
			path string
			body string
		}{
			{"REST dryRun query", "/v1/postgres?dryRun=true", `{"name":"rest-noplan-dry"}`},
			{"REST real", "/v1/postgres", `{"name":"rest-noplan-real"}`},
		} {
			rec := serveREST(svc, http.MethodPost, tc.path, tc.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), core.FreeInstanceLimitCode) {
				t.Fatalf("%s => %d %s, want 400 %s", tc.name, rec.Code, rec.Body.String(), core.FreeInstanceLimitCode)
			}
		}

		schema, err := pgGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`mutation { createDatabase(name:"gql-noplan-dry", dryRun:true) { id plan } }`,
			`mutation { createDatabase(name:"gql-noplan-real") { id plan } }`,
		} {
			res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: context.Background()})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "already has a free Postgres database") {
				t.Fatalf("GraphQL %s => errors=%v, want FREE_INSTANCE_LIMIT", q, res.Errors)
			}
		}

		cs, cleanup := pgMCPSession(t, svc)
		defer cleanup()
		for _, dryRun := range []bool{true, false} {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "create_postgres",
				Arguments: map[string]any{"name": "mcp-noplan-blocked", "dryRun": dryRun},
			})
			if err != nil || !res.IsError {
				t.Fatalf("MCP dryRun=%v => err=%v isError=%v, want error", dryRun, err, res != nil && res.IsError)
			}
			if got := rendertest.MCPText(t, res); !strings.Contains(got, core.FreeInstanceLimitCode) {
				t.Fatalf("MCP dryRun=%v refusal = %q, want %s", dryRun, got, core.FreeInstanceLimitCode)
			}
		}

		if n := countDatabases(t, cl); n != 1 {
			t.Fatalf("refused creates must leave only the holder, got %d Databases", n)
		}
	})

	t.Run("omitted plan acquires tenant free-slot lock and serializes concurrent creates", func(t *testing.T) {
		svc, _ := newService()
		var locks atomic.Int32
		baseLock := mutexLock()
		svc.Workspace = &lockingWorkspace{
			fakeWorkspace: fakeWorkspace{"user-a": "tea-a"},
			lock: func(ctx context.Context, tenantID string, fn func() error) error {
				locks.Add(1)
				return baseLock(ctx, tenantID, fn)
			},
		}
		var wg sync.WaitGroup
		errs := make([]error, 4)
		for i := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = svc.CreatePostgres(ctxAs("user-a"), CreatePostgresRequest{Name: "noplan-race-" + string(rune('a'+i))})
			}()
		}
		wg.Wait()
		if locks.Load() == 0 {
			t.Fatalf("omitted-plan create did not acquire tenant free-slot lock")
		}
		admitted := 0
		for _, err := range errs {
			if err == nil {
				admitted++
			} else if errorCode(err) != core.FreeInstanceLimitCode {
				t.Fatalf("unexpected error = %v, want nil or %s", err, core.FreeInstanceLimitCode)
			}
		}
		if admitted != 1 {
			t.Fatalf("concurrent omitted-plan creates admitted %d, want 1 (errs=%v)", admitted, errs)
		}
	})

	t.Run("CreateResource defaults empty plan and enforces free limit", func(t *testing.T) {
		svc, cl := newService()
		first := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-first-empty", Namespace: "default"},
			Spec:       appv1alpha1.DatabaseSpec{Name: "first-empty"},
		}
		if err := CreateResource(context.Background(), svc.Base, "", first); err != nil {
			t.Fatalf("first CreateResource with empty plan => %v, want admitted", err)
		}
		if first.Spec.Plan != core.FreePlanID {
			t.Fatalf("first.Spec.Plan = %q, want %q", first.Spec.Plan, core.FreePlanID)
		}
		second := &appv1alpha1.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "dpg-second-empty", Namespace: "default"},
			Spec:       appv1alpha1.DatabaseSpec{Name: "second-empty"},
		}
		if err := CreateResource(context.Background(), svc.Base, "", second); errorCode(err) != core.FreeInstanceLimitCode {
			t.Fatalf("second CreateResource with empty plan => %v, want %s", err, core.FreeInstanceLimitCode)
		}
		if n := countDatabases(t, cl); n != 1 {
			t.Fatalf("databases = %d, want 1", n)
		}
	})
}
