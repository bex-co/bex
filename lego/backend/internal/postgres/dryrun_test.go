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
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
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
	body := `{"name":"preview-db","version":"16","databaseName":"preview_data","databaseUser":"preview_owner","plan":"basic-1gb","dryRun":true}`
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
	body := `{"name":"preview-qp","version":"16","plan":"free"}`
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
		"version": 16,
		"name":    "mcp-preview",
		"plan":    "basic-1gb",
		"dryRun":  true,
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
	if got["plan"] != "basic_1gb" { // REST's plan spelling (w4/m378, w36/m843 t002)
		t.Fatalf("preview plan = %v, want basic_1gb", got["plan"])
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

// TestCreatePostgresVersionIsRequiredWhereRendersIs pins w6/424, which
// replaced w4/m378 t013's default on REST and MCP: Render's REST create
// refuses a body with no version, a null or blank one included, with `version
// is required`, and its MCP create_postgres relays that refusal for a call
// that names none (read live 2026-12-25 and 2026-12-26). GraphQL, whose
// clients (bex's dashboard, like Render's form) always send the version they
// show, creates the default major and stores it in spec.version. A named
// major is kept.
func TestCreatePostgresVersionIsRequiredWhereRendersIs(t *testing.T) {
	svc, cl := pgGQLNewService()
	for _, body := range []string{
		`{"name":"rest-default","plan":"basic-256mb"}`,
		`{"name":"rest-default","plan":"basic-256mb","version":null}`,
		`{"name":"rest-default","plan":"basic-256mb","version":""}`,
	} {
		rest := serveREST(svc, http.MethodPost, "/v1/postgres", body)
		if rest.Code != http.StatusBadRequest || !strings.Contains(rest.Body.String(), `"message":"version is required"`) {
			t.Fatalf("REST create %s = %d: %s, want 400 version is required", body, rest.Code, rest.Body.String())
		}
	}

	cs, cleanup := pgMCPSession(t, svc)
	defer cleanup()
	for _, args := range []map[string]any{
		{"name": "mcp-default", "plan": "basic-256mb"},
		{"name": "mcp-default", "plan": "basic-256mb", "version": ""},
	} {
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "create_postgres", Arguments: args})
		if err != nil {
			t.Fatal(err)
		}
		if got := rendertest.MCPText(t, res); !res.IsError || got != "received response code 400: version is required" {
			t.Fatalf("MCP create %v = %q (isError %v), want Render's relayed refusal", args, got, res.IsError)
		}
	}
	if n := countDatabases(t, cl); n != 0 {
		t.Fatalf("refused creates left %d Databases", n)
	}

	call, cleanupCall := pgMCPClient(t, svc)
	defer cleanupCall()
	if got := call("create_postgres", map[string]any{"name": "mcp-sixteen", "plan": "basic-256mb", "version": "16"}); got["version"] != "16" {
		t.Fatalf("MCP create naming 16 answered version %v", got["version"])
	}

	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(),
		RequestString: `mutation { createDatabase(name: "gql-default", plan: "basic-256mb") { id version } }`})
	if len(res.Errors) != 0 {
		t.Fatalf("GraphQL create with no version: %v", res.Errors)
	}
	created := res.Data.(map[string]any)["createDatabase"].(map[string]any)
	if created["version"] != appv1alpha1.DefaultPostgresVersion {
		t.Fatalf("GraphQL create version = %v, want %s", created["version"], appv1alpha1.DefaultPostgresVersion)
	}
	if cr := getDatabase(t, cl, created["id"].(string)); cr.Spec.Version != appv1alpha1.DefaultPostgresVersion {
		t.Fatalf("spec.version = %q, want %s", cr.Spec.Version, appv1alpha1.DefaultPostgresVersion)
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

		rec := serveREST(svc, http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"rest-noplan","version":"16"}`)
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
		mcpBody := call("create_postgres", map[string]any{"name": "mcp-noplan", "version": 16, "dryRun": true})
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
			{"REST dryRun query", "/v1/postgres?dryRun=true", `{"name":"rest-noplan-dry","version":"16"}`},
			{"REST real", "/v1/postgres", `{"name":"rest-noplan-real","version":"16"}`},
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
				Arguments: map[string]any{"name": "mcp-noplan-blocked", "version": 16, "dryRun": dryRun},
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
			lock: func(ctx context.Context, tenantID string, fn func(context.Context) error) error {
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

// generationBumpingPatchClient wraps a client.Client to mimic a real Kubernetes
// API server incrementing metadata.generation on Patch (including DryRunAll).
type generationBumpingPatchClient struct {
	client.Client
}

func (c *generationBumpingPatchClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	if err := c.Client.Patch(ctx, obj, patch, opts...); err != nil {
		return err
	}
	obj.SetGeneration(obj.GetGeneration() + 1)
	return nil
}

// TestDryRunCreateFreePostgresTimestampsAndExpiry verifies w36/m842 t004:
// dryRun: true free Postgres creates return createdAt == now and expiresAt ==
// now + 30d across REST, MCP, and GraphQL (never 2026-11-26T00:00:00Z).
func TestDryRunCreateFreePostgresTimestampsAndExpiry(t *testing.T) {
	now := time.Date(2026, 12, 4, 17, 17, 45, 0, time.UTC)
	wantCreated := now.Format(time.RFC3339)
	wantExpires := now.Add(FreeLifetime).Format(time.RFC3339)

	svc, cl := newService()
	svc.Clock = func() time.Time { return now }

	// 1. REST POST /v1/postgres?dryRun=true
	w := serveREST(svc, http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"free-dry-rest","version":"16","plan":"free"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("REST dry-run create => %d: %s", w.Code, w.Body.String())
	}
	var restView PostgresView
	if err := json.Unmarshal(w.Body.Bytes(), &restView); err != nil {
		t.Fatalf("decode REST view: %v", err)
	}
	if restView.CreatedAt != wantCreated || restView.ExpiresAt != wantExpires {
		t.Fatalf("REST free dry-run createdAt=%q expiresAt=%q, want %q / %q", restView.CreatedAt, restView.ExpiresAt, wantCreated, wantExpires)
	}

	// Paid plan omits expiresAt but still populates createdAt.
	wPaid := serveREST(svc, http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"paid-dry-rest","version":"16","plan":"basic-1gb"}`)
	if wPaid.Code != http.StatusOK {
		t.Fatalf("REST paid dry-run create => %d: %s", wPaid.Code, wPaid.Body.String())
	}
	var paidView PostgresView
	if err := json.Unmarshal(wPaid.Body.Bytes(), &paidView); err != nil {
		t.Fatalf("decode paid REST view: %v", err)
	}
	if paidView.CreatedAt != wantCreated || paidView.ExpiresAt != "" {
		t.Fatalf("REST paid dry-run createdAt=%q expiresAt=%q, want %q / empty", paidView.CreatedAt, paidView.ExpiresAt, wantCreated)
	}

	// 2. MCP create_postgres dryRun: true
	session, cleanup := pgMCPSession(t, svc)
	defer cleanup()
	mcpRes, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "create_postgres",
		Arguments: map[string]any{"version": 16, "name": "free-dry-mcp", "plan": "free", "dryRun": true},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP dry-run create: err=%v res=%+v", err, mcpRes)
	}
	var mcpView PostgresView
	if err := json.Unmarshal([]byte(rendertest.MCPText(t, mcpRes)), &mcpView); err != nil {
		t.Fatalf("decode MCP view: %v", err)
	}
	if mcpView.CreatedAt != wantCreated || mcpView.ExpiresAt != wantExpires {
		t.Fatalf("MCP free dry-run createdAt=%q expiresAt=%q, want %q / %q", mcpView.CreatedAt, mcpView.ExpiresAt, wantCreated, wantExpires)
	}

	// 3. GraphQL createDatabase(dryRun: true)
	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: `mutation { createDatabase(name:"free-dry-gql", plan:"free", dryRun:true) { id createdAt expiresAt } }`,
	})
	if len(gqlRes.Errors) > 0 {
		t.Fatalf("GraphQL dry-run create errors: %v", gqlRes.Errors)
	}
	gqlData := gqlRes.Data.(map[string]any)["createDatabase"].(map[string]any)
	if gqlData["createdAt"] != wantCreated || gqlData["expiresAt"] != wantExpires {
		t.Fatalf("GraphQL free dry-run = %+v, want createdAt=%q expiresAt=%q", gqlData, wantCreated, wantExpires)
	}

	if n := countDatabases(t, cl); n != 0 {
		t.Fatalf("dry-run creates persisted %d databases", n)
	}
}

// TestDryRunUpdatePostgresPreviewsVersionAndPreservesStatusAndUpdatedAt verifies
// w36/m842 t004: UpdatePostgresDryRun echoes requested version upgrades and
// preserves status "available", updatedAt, and lastUpgradeRun even when the
// Kubernetes API server returns a simulated generation bump on DryRunAll.
func TestDryRunUpdatePostgresPreviewsVersionAndPreservesStatusAndUpdatedAt(t *testing.T) {
	initialTime := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	laterTime := initialTime.Add(15 * time.Minute)
	wantUpdatedAt := initialTime.Format(time.RFC3339Nano)

	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{
			Name:       "dpg-dry-upd",
			Namespace:  "default",
			Generation: 5,
			Labels:     map[string]string{core.LabelTenant: "tea-dry"},
		},
		Spec: appv1alpha1.DatabaseSpec{
			Name:    "orders",
			Plan:    "free",
			Version: "17",
		},
		Status: appv1alpha1.DatabaseStatus{
			Phase:          appv1alpha1.DBPhaseReady,
			Provisioned:    true,
			CurrentVersion: "17",
			Conditions: []metav1.Condition{{
				Type:               appv1alpha1.ConditionReady,
				Status:             metav1.ConditionTrue,
				Reason:             appv1alpha1.ReasonProvisioned,
				ObservedGeneration: 5,
			}},
		},
	}
	resourcemeta.Touch(db, initialTime)

	svc, baseCl := newService(db)
	svc.Client = &generationBumpingPatchClient{Client: baseCl}
	svc.Clock = func() time.Time { return laterTime }

	// 1. REST PATCH ?dryRun=true with version upgrade 17 -> 18.
	w := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-dry-upd?dryRun=true", `{"version":"18"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("REST dry-run version upgrade => %d: %s", w.Code, w.Body.String())
	}
	var restVer PostgresView
	if err := json.Unmarshal(w.Body.Bytes(), &restVer); err != nil {
		t.Fatalf("decode REST view: %v", err)
	}
	if restVer.Version != "18" || restVer.Status != core.DatastoreAvailable || restVer.UpdatedAt != wantUpdatedAt || restVer.LastUpgradeRun != nil {
		t.Fatalf("REST dry-run version view = %+v, want version=18 status=available updatedAt=%s lastUpgradeRun=nil", restVer, wantUpdatedAt)
	}

	// 2. MCP update_postgres dryRun: true with version upgrade 17 -> 18.
	session, cleanup := pgMCPSession(t, svc)
	defer cleanup()
	mcpVerRes, err := session.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "update_postgres",
		Arguments: map[string]any{"postgresId": "dpg-dry-upd", "version": "18", "dryRun": true},
	})
	if err != nil || mcpVerRes.IsError {
		t.Fatalf("MCP dry-run version upgrade: err=%v res=%+v", err, mcpVerRes)
	}
	var mcpVer PostgresView
	if err := json.Unmarshal([]byte(rendertest.MCPText(t, mcpVerRes)), &mcpVer); err != nil {
		t.Fatalf("decode MCP view: %v", err)
	}
	if mcpVer.Version != "18" || mcpVer.Status != core.DatastoreAvailable || mcpVer.UpdatedAt != wantUpdatedAt || mcpVer.LastUpgradeRun != nil {
		t.Fatalf("MCP dry-run version view = %+v, want version=18 status=available updatedAt=%s lastUpgradeRun=nil", mcpVer, wantUpdatedAt)
	}

	// 3. Restarting plan dry-run across REST, MCP, and GraphQL preserves available + updatedAt.
	wPlan := serveREST(svc, http.MethodPatch, "/v1/postgres/dpg-dry-upd?dryRun=true", `{"plan":"basic_256mb"}`)
	if wPlan.Code != http.StatusOK {
		t.Fatalf("REST dry-run plan => %d: %s", wPlan.Code, wPlan.Body.String())
	}
	var restPlan PostgresView
	if err := json.Unmarshal(wPlan.Body.Bytes(), &restPlan); err != nil {
		t.Fatalf("decode REST plan view: %v", err)
	}
	if restPlan.Status != core.DatastoreAvailable || restPlan.UpdatedAt != wantUpdatedAt {
		t.Fatalf("REST dry-run plan status=%q updatedAt=%q, want available / %q", restPlan.Status, restPlan.UpdatedAt, wantUpdatedAt)
	}

	schema, err := pgGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	gqlPlan := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       context.Background(),
		RequestString: `mutation { updateDatabasePlan(id:"dpg-dry-upd", plan:"basic-256mb", dryRun:true) { id plan status updatedAt } }`,
	})
	if len(gqlPlan.Errors) > 0 {
		t.Fatalf("GraphQL dry-run plan errors: %v", gqlPlan.Errors)
	}
	gqlData := gqlPlan.Data.(map[string]any)["updateDatabasePlan"].(map[string]any)
	if gqlData["status"] != core.DatastoreAvailable || gqlData["updatedAt"] != wantUpdatedAt {
		t.Fatalf("GraphQL dry-run plan = %+v, want status=available updatedAt=%q", gqlData, wantUpdatedAt)
	}

	// Stored CR remains untouched.
	stored := getDatabase(t, baseCl, "dpg-dry-upd")
	if stored.Spec.Version != "17" || stored.Spec.Plan != "free" || resourcemeta.UpdatedAt(stored) != wantUpdatedAt {
		t.Fatalf("dry-run mutated stored CR: version=%q plan=%q updatedAt=%q", stored.Spec.Version, stored.Spec.Plan, resourcemeta.UpdatedAt(stored))
	}

	// 4. Positive control: live non-dry-run version upgrade writes Spec.Version="18",
	// keeps live view.Version="17" (CurrentVersion), bumps updatedAt, and stamps upgrade-run.
	target := "18"
	liveView, err := svc.UpdatePostgres(context.Background(), "dpg-dry-upd", PostgresPatch{Version: &target})
	if err != nil {
		t.Fatalf("live UpdatePostgres version: %v", err)
	}
	if liveView.Version != "17" || liveView.UpdatedAt != laterTime.Format(time.RFC3339Nano) || liveView.LastUpgradeRun == nil {
		t.Fatalf("live version upgrade view = %+v, want version=17 updatedAt=%s lastUpgradeRun!=nil", liveView, laterTime.Format(time.RFC3339Nano))
	}
	if storedAfter := getDatabase(t, baseCl, "dpg-dry-upd"); storedAfter.Spec.Version != "18" {
		t.Fatalf("live upgrade did not write Spec.Version=18: got %q", storedAfter.Spec.Version)
	}
}
