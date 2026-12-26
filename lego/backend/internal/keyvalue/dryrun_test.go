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

package keyvalue

// dryrun_test.go — zero-side-effect assertions for w2/m29.
//
// Every test asserts that a dry-run call on REST, GraphQL, or MCP returns the
// resolved spec preview without creating or modifying any KeyValue CR in k8s.

import (
	"context"
	"encoding/json"
	"fmt"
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
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// countKeyValues returns the number of KeyValue CRs in the fake client's namespace.
func countKeyValues(t *testing.T, cl client.Client) int {
	t.Helper()
	var list appv1alpha1.KeyValueList
	if err := cl.List(context.Background(), &list, client.InNamespace("default")); err != nil {
		t.Fatalf("list keyvalues: %v", err)
	}
	return len(list.Items)
}

// getKeyValue fetches a single KeyValue CR by name.
func getKeyValueCR(t *testing.T, cl client.Client, name string) *appv1alpha1.KeyValue {
	t.Helper()
	var kv appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &kv); err != nil {
		t.Fatalf("get keyvalue %s: %v", name, err)
	}
	return &kv
}

// ---- REST ----------------------------------------------------------------

func TestRESTDryRunCreateKeyValue(t *testing.T) {
	svc, cl := newService()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// dryRun in request body => 200, no CR created.
	body := `{"ownerId":"tea-test","name":"preview-kv","plan":"starter","dryRun":true}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/key-value", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run create => 200, got %d: %s", rec.Code, rec.Body)
	}
	var got KeyValueView
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	// A dry-run mints an opaque red- id (identity split, w9/m6) but writes no CR;
	// the display name is what the caller supplied.
	if !mintedKVID(got.ID) || got.Name != "preview-kv" || got.Plan != "starter" {
		t.Fatalf("preview wrong: %+v", got)
	}
	if n := countKeyValues(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d KeyValue(s)", n)
	}
}

func TestRESTDryRunCreateKeyValueQueryParam(t *testing.T) {
	svc, cl := newService()
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// dryRun via query param => 200, no CR created.
	body := `{"ownerId":"tea-test","name":"preview-qp","plan":"free"}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("POST", "/v1/key-value?dryRun=true", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run (query param) => 200, got %d: %s", rec.Code, rec.Body)
	}
	if n := countKeyValues(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d KeyValue(s)", n)
	}
}

func TestRESTDryRunPatchKeyValuePlan(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "patch-kv")
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// dryRun PATCH => 200, plan not written.
	body := `{"plan":"starter","dryRun":true}`
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("PATCH", "/v1/key-value/patch-kv", strings.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("dry-run patch => 200, got %d: %s", rec.Code, rec.Body)
	}
	// The preview should reflect the new plan.
	var preview KeyValueView
	_ = json.Unmarshal(rec.Body.Bytes(), &preview)
	if preview.Plan != "starter" {
		t.Fatalf("preview plan = %v, want starter", preview.Plan)
	}
	// CR must still carry the original plan.
	got := getKeyValueCR(t, cl, "patch-kv")
	if got.Spec.Plan != "free" {
		t.Fatalf("dry-run must not modify CR, got plan=%q", got.Spec.Plan)
	}
}

// ---- GraphQL -------------------------------------------------------------

func kvGQLSchema(svc *Service) (graphql.Schema, error) {
	return graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
}

func TestGraphQLDryRunCreateKeyValue(t *testing.T) {
	svc, cl := newService()
	schema, err := kvGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { createKeyValue(name:"gql-preview", plan:"starter", dryRun:true) { id name plan } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql createKeyValue dryRun: %v", res.Errors)
	}
	data := res.Data.(map[string]any)["createKeyValue"].(map[string]any)
	if !mintedKVID(data["id"].(string)) || data["name"] != "gql-preview" || data["plan"] != "starter" {
		t.Fatalf("preview wrong: %+v", data)
	}
	if n := countKeyValues(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d KeyValue(s)", n)
	}
}

// renameKeyValue and setKeyValueMaxmemoryPolicy carry the same dryRun contract
// as updateKeyValuePlan but had no test for it: only the applying direction was
// covered, so a dry run that silently WROTE would have gone unnoticed — a
// preview and an apply return identical responses, so nothing else surfaces it.
func TestGraphQLDryRunRenameKeyValue(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "gql-rename-dry")
	schema, err := kvGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { renameKeyValue(id:"gql-rename-dry", name:"renamed", dryRun:true) { id name } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql renameKeyValue dryRun: %v", res.Errors)
	}
	if preview := res.Data.(map[string]any)["renameKeyValue"].(map[string]any); preview["name"] != "renamed" {
		t.Fatalf("preview name = %v, want renamed", preview["name"])
	}
	if got := getKeyValueCR(t, cl, "gql-rename-dry"); got.Spec.Name != "" {
		t.Fatalf("dry-run must not modify the CR, got spec.name=%q", got.Spec.Name)
	}
}

func TestGraphQLDryRunSetKeyValueMaxmemoryPolicy(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "gql-mm-dry")
	schema, err := kvGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { setKeyValueMaxmemoryPolicy(id:"gql-mm-dry", maxmemoryPolicy:"noeviction", dryRun:true) { id maxmemoryPolicy } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql setKeyValueMaxmemoryPolicy dryRun: %v", res.Errors)
	}
	preview := res.Data.(map[string]any)["setKeyValueMaxmemoryPolicy"].(map[string]any)
	if preview["maxmemoryPolicy"] != "noeviction" {
		t.Fatalf("preview maxmemoryPolicy = %v, want noeviction", preview["maxmemoryPolicy"])
	}
	if got := getKeyValueCR(t, cl, "gql-mm-dry"); got.Spec.MaxmemoryPolicy != "" {
		t.Fatalf("dry-run must not modify the CR, got maxmemoryPolicy=%q", got.Spec.MaxmemoryPolicy)
	}
}

func TestGraphQLDryRunUpdateKeyValuePlan(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "gql-update")
	schema, err := kvGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	res := graphql.Do(graphql.Params{
		Schema:        schema,
		RequestString: `mutation { updateKeyValuePlan(id:"gql-update", plan:"starter", dryRun:true) { id plan } }`,
		Context:       context.Background(),
	})
	if len(res.Errors) > 0 {
		t.Fatalf("gql updateKeyValuePlan dryRun: %v", res.Errors)
	}
	preview := res.Data.(map[string]any)["updateKeyValuePlan"].(map[string]any)
	if preview["plan"] != "starter" {
		t.Fatalf("preview plan = %v, want starter", preview["plan"])
	}
	// CR must be unchanged.
	got := getKeyValueCR(t, cl, "gql-update")
	if got.Spec.Plan != "free" {
		t.Fatalf("dry-run must not modify CR, got plan=%q", got.Spec.Plan)
	}
}

// ---- MCP -----------------------------------------------------------------

// kvMCPSession connects an in-memory MCP client to svc's tools.
func kvMCPSession(t *testing.T, svc *Service) *mcp.ClientSession {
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
	return cs
}

func kvMCPClient(t *testing.T, svc *Service) (func(string, map[string]any) map[string]any, func()) {
	t.Helper()
	ctx := context.Background()
	cs := kvMCPSession(t, svc)
	call := func(name string, args map[string]any) map[string]any {
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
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
	return call, func() { cs.Close() }
}

func TestMCPDryRunCreateKeyValue(t *testing.T) {
	svc, cl := newService()
	call, cleanup := kvMCPClient(t, svc)
	defer cleanup()

	got := call("create_key_value", map[string]any{
		"name":   "mcp-preview",
		"plan":   "starter",
		"dryRun": true,
	})
	if id, _ := got["id"].(string); !mintedKVID(id) || got["name"] != "mcp-preview" || got["plan"] != "starter" {
		t.Fatalf("preview wrong: %+v", got)
	}
	if n := countKeyValues(t, cl); n != 0 {
		t.Fatalf("dry-run must not create a CR, got %d KeyValue(s)", n)
	}
}

func TestMCPDryRunUpdateKeyValuePlan(t *testing.T) {
	svc, cl := newService()
	seedKeyValue(t, cl, "mcp-update")
	call, cleanup := kvMCPClient(t, svc)
	defer cleanup()

	got := call("update_key_value", map[string]any{
		"keyValueId": "mcp-update",
		"plan":       "starter",
		"dryRun":     true,
	})
	if got["plan"] != "starter" {
		t.Fatalf("preview plan = %v, want starter", got["plan"])
	}
	// CR must be unchanged.
	cr := getKeyValueCR(t, cl, "mcp-update")
	if cr.Spec.Plan != "free" {
		t.Fatalf("dry-run must not modify CR, got plan=%q", cr.Spec.Plan)
	}
}

// generationBumpingPatchClient answers a Patch, dry-run or not, with the next
// metadata.generation, as the API server does for a spec change and the fake
// client does not.
type generationBumpingPatchClient struct {
	client.Client
}

func (c *generationBumpingPatchClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	generation := obj.GetGeneration()
	if err := c.Client.Patch(ctx, obj, patch, opts...); err != nil {
		return err
	}
	obj.SetGeneration(generation + 1)
	return nil
}

// TestDryRunUpdateKeepsStatusAndUpdatedAt: a preview of a change that restarts
// the store shows the new setting on a store that is still available and was
// last updated when it really was, on every surface; the write itself reads
// config_restart with a new updatedAt (w34-routine/326).
func TestDryRunUpdateKeepsStatusAndUpdatedAt(t *testing.T) {
	const id = "red-dry-upd"
	updated := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	later := updated.Add(15 * time.Minute)

	rest := func(path, body string) func(*testing.T, *Service, bool) map[string]any {
		return func(t *testing.T, svc *Service, dryRun bool) map[string]any {
			t.Helper()
			target := fmt.Sprintf("%s?dryRun=%t", path, dryRun)
			rec := serveREST(svc, http.MethodPatch, target, body)
			if rec.Code != http.StatusOK {
				t.Fatalf("PATCH %s => %d: %s", target, rec.Code, rec.Body)
			}
			var out map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			return out
		}
	}
	mcpTool := func(setting, value string) func(*testing.T, *Service, bool) map[string]any {
		return func(t *testing.T, svc *Service, dryRun bool) map[string]any {
			t.Helper()
			call, cleanup := kvMCPClient(t, svc)
			defer cleanup()
			return call("update_key_value", map[string]any{"keyValueId": id, setting: value, "dryRun": dryRun})
		}
	}
	gql := func(mutation, setting, value string) func(*testing.T, *Service, bool) map[string]any {
		return func(t *testing.T, svc *Service, dryRun bool) map[string]any {
			t.Helper()
			schema, err := kvGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{
				Schema:  schema,
				Context: context.Background(),
				RequestString: fmt.Sprintf(`mutation { %s(id:%q, %s:%q, dryRun:%t) { %s status updatedAt } }`,
					mutation, id, setting, value, dryRun, setting),
			})
			if len(res.Errors) > 0 {
				t.Fatalf("%s: %v", mutation, res.Errors)
			}
			return res.Data.(map[string]any)[mutation].(map[string]any)
		}
	}

	for _, tc := range []struct {
		name, setting, value string
		update               func(*testing.T, *Service, bool) map[string]any
	}{
		{"REST key-value plan", "plan", "standard", rest("/v1/key-value/"+id, `{"plan":"standard"}`)},
		{"REST redis plan", "plan", "standard", rest("/v1/redis/"+id, `{"plan":"standard"}`)},
		{"REST persistenceMode", "persistenceMode", "snapshot", rest("/v1/key-value/"+id, `{"persistenceMode":"snapshot"}`)},
		{"MCP plan", "plan", "standard", mcpTool("plan", "standard")},
		{"MCP persistenceMode", "persistenceMode", "snapshot", mcpTool("persistenceMode", "snapshot")},
		{"GraphQL updateKeyValuePlan", "plan", "standard", gql("updateKeyValuePlan", "plan", "standard")},
		{"GraphQL setKeyValuePersistenceMode", "persistenceMode", "snapshot", gql("setKeyValuePersistenceMode", "persistenceMode", "snapshot")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc, cl := newService(availableKeyValue(id, "starter", updated))
			svc.Client = &generationBumpingPatchClient{Client: cl}
			svc.Clock = func() time.Time { return later }
			check := func(call string, got map[string]any, status string, at time.Time) {
				t.Helper()
				want := at.Format(time.RFC3339Nano)
				// REST and MCP nest the settings Render keeps under options.
				if options, ok := got["options"].(map[string]any); ok && got[tc.setting] == nil {
					got[tc.setting] = options[tc.setting]
				}
				if got[tc.setting] != tc.value || got["status"] != status || got["updatedAt"] != want {
					t.Fatalf("%s: %s=%v status=%v updatedAt=%v, want %s %s %s", call,
						tc.setting, got[tc.setting], got["status"], got["updatedAt"], tc.value, status, want)
				}
			}
			before := getKeyValueCR(t, cl, id)
			check("dry run", tc.update(t, svc, true), core.DatastoreAvailable, updated)
			if after := getKeyValueCR(t, cl, id); after.ResourceVersion != before.ResourceVersion {
				t.Fatal("the dry run wrote the store")
			}
			check("write", tc.update(t, svc, false), core.DatastoreConfigRestart, later)
		})
	}
}

// TestOmittedPlanAndOptionsDefaultsAcrossSurfaces pins w34-routine/037:
// omitting plan, maxmemoryPolicy, or persistenceMode on Key Value create must
// apply the CRD defaults (free, allkeys-lru, journal-snapshot on paid plans /
// off on in-memory free plans) across REST, GraphQL, and MCP for both dryRun
// previews and real creates, enforce FREE_INSTANCE_LIMIT under the tenant
// free-slot lock when a free store exists, keep kvView untouched for legacy
// pre-default CRs, and defend against empty spec.plan in CreateResource.
func TestOmittedPlanAndOptionsDefaultsAcrossSurfaces(t *testing.T) {
	t.Run("paid dryRun and real create default maxmemoryPolicy and persistenceMode across surfaces", func(t *testing.T) {
		svc, cl := newService()

		for _, path := range []string{"/v1/key-value?dryRun=true", "/v1/redis?dryRun=true"} {
			rec := serveREST(svc, http.MethodPost, path, `{"ownerId":"tea-test","name":"rest-paid-dry","plan":"starter"}`)
			if rec.Code != http.StatusOK {
				t.Fatalf("POST %s => %d: %s", path, rec.Code, rec.Body.String())
			}
			var got renderKeyValue
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if got.Plan != "starter" || got.Options.MaxmemoryPolicy != "allkeys_lru" || got.Options.PersistenceMode != "journal_snapshot" {
				t.Fatalf("POST %s preview = %+v, want starter with options {allkeys_lru, journal_snapshot}", path, got)
			}
		}

		schema, err := kvGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			RequestString: `mutation { createKeyValue(name:"gql-paid-dry", plan:"starter", dryRun:true) { id name plan maxmemoryPolicy persistenceMode } }`,
			Context:       context.Background(),
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL paid dryRun errors: %v", res.Errors)
		}
		gqlBody := res.Data.(map[string]any)["createKeyValue"].(map[string]any)
		if gqlBody["plan"] != "starter" || gqlBody["maxmemoryPolicy"] != "allkeys_lru" || gqlBody["persistenceMode"] != "journal_snapshot" {
			t.Fatalf("GraphQL paid dryRun = %+v, want starter / allkeys_lru / journal_snapshot", gqlBody)
		}

		call, cleanup := kvMCPClient(t, svc)
		defer cleanup()
		mcpBody := call("create_key_value", map[string]any{"name": "mcp-paid-dry", "plan": "starter", "dryRun": true})
		opts, _ := mcpBody["options"].(map[string]any)
		if mcpBody["plan"] != "starter" || opts["maxmemoryPolicy"] != "allkeys_lru" || opts["persistenceMode"] != "journal_snapshot" {
			t.Fatalf("MCP paid dryRun = %+v, want starter with options {allkeys_lru, journal_snapshot}", mcpBody)
		}

		if n := countKeyValues(t, cl); n != 0 {
			t.Fatalf("dryRun must create 0 KeyValues, got %d", n)
		}

		// Real paid create writes the same defaults to the CR spec.
		created, err := svc.CreateKeyValue(context.Background(), CreateKeyValueRequest{Name: "paid-real", Plan: "starter"})
		if err != nil {
			t.Fatalf("real paid create: %v", err)
		}
		if created.MaxmemoryPolicy != "allkeys_lru" || created.PersistenceMode != "journal_snapshot" {
			t.Fatalf("real paid view = %+v, want allkeys_lru / journal_snapshot", created)
		}
		cr := getKeyValueCR(t, cl, created.ID)
		if cr.Spec.MaxmemoryPolicy != "allkeys-lru" || cr.Spec.PersistenceMode != "journal-snapshot" {
			t.Fatalf("real paid spec = %+v, want allkeys-lru / journal-snapshot", cr.Spec)
		}
	})

	t.Run("omitted plan dryRun and real create default to free, allkeys_lru, and off across surfaces", func(t *testing.T) {
		svc, cl := newService()

		rec := serveREST(svc, http.MethodPost, "/v1/key-value?dryRun=true", `{"ownerId":"tea-test","name":"rest-noplan-dry"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST dryRun => %d: %s", rec.Code, rec.Body.String())
		}
		var restBody renderKeyValue
		if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
			t.Fatal(err)
		}
		if restBody.Plan != core.FreePlanID || restBody.Options.MaxmemoryPolicy != "allkeys_lru" || restBody.Options.PersistenceMode != "off" {
			t.Fatalf("REST noplan dryRun = %+v, want free with options {allkeys_lru, off}", restBody)
		}

		schema, err := kvGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			RequestString: `mutation { createKeyValue(name:"gql-noplan-dry", dryRun:true) { id name plan maxmemoryPolicy persistenceMode } }`,
			Context:       context.Background(),
		})
		if len(res.Errors) > 0 {
			t.Fatalf("GraphQL noplan dryRun errors: %v", res.Errors)
		}
		gqlBody := res.Data.(map[string]any)["createKeyValue"].(map[string]any)
		if gqlBody["plan"] != core.FreePlanID || gqlBody["maxmemoryPolicy"] != "allkeys_lru" || gqlBody["persistenceMode"] != "off" {
			t.Fatalf("GraphQL noplan dryRun = %+v, want free / allkeys_lru / off", gqlBody)
		}

		call, cleanup := kvMCPClient(t, svc)
		defer cleanup()
		mcpBody := call("create_key_value", map[string]any{"name": "mcp-noplan-dry", "dryRun": true})
		opts, _ := mcpBody["options"].(map[string]any)
		if mcpBody["plan"] != core.FreePlanID || opts["maxmemoryPolicy"] != "allkeys_lru" || opts["persistenceMode"] != "off" {
			t.Fatalf("MCP noplan dryRun = %+v, want free with options {allkeys_lru, off}", mcpBody)
		}

		if n := countKeyValues(t, cl); n != 0 {
			t.Fatalf("dryRun must create 0 KeyValues, got %d", n)
		}

		created, err := svc.CreateKeyValue(context.Background(), CreateKeyValueRequest{Name: "noplan-real"})
		if err != nil {
			t.Fatalf("real noplan create: %v", err)
		}
		cr := getKeyValueCR(t, cl, created.ID)
		if cr.Spec.Plan != core.FreePlanID || cr.Spec.MaxmemoryPolicy != "allkeys-lru" || cr.Spec.PersistenceMode != "off" {
			t.Fatalf("real noplan spec = %+v, want free / allkeys-lru / off", cr.Spec)
		}
	})

	t.Run("legacy pre-default CR preserves empty spec fields in kvView", func(t *testing.T) {
		legacy := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: "red-legacy", Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: "legacy", Plan: "starter"},
		}
		v := kvView(legacy)
		if v.MaxmemoryPolicy != "" || v.PersistenceMode != "" {
			t.Fatalf("legacy kvView = %q/%q, want empty strings preserved", v.MaxmemoryPolicy, v.PersistenceMode)
		}
	})

	t.Run("omitted plan refuses second free across REST, GraphQL, and MCP", func(t *testing.T) {
		svc, cl := newService()
		seedFreeKeyValue(t, svc, "red-holder")

		for _, tc := range []struct {
			name string
			path string
			body string
		}{
			{"REST key-value dryRun", "/v1/key-value?dryRun=true", `{"ownerId":"tea-test","name":"rest-noplan-dry"}`},
			{"REST key-value real", "/v1/key-value", `{"ownerId":"tea-test","name":"rest-noplan-real"}`},
			{"REST redis dryRun", "/v1/redis?dryRun=true", `{"ownerId":"tea-test","name":"redis-noplan-dry"}`},
		} {
			rec := serveREST(svc, http.MethodPost, tc.path, tc.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), core.FreeInstanceLimitCode) {
				t.Fatalf("%s => %d %s, want 400 %s", tc.name, rec.Code, rec.Body.String(), core.FreeInstanceLimitCode)
			}
		}

		schema, err := kvGQLSchema(svc)
		if err != nil {
			t.Fatal(err)
		}
		for _, q := range []string{
			`mutation { createKeyValue(name:"gql-noplan-dry", dryRun:true) { id plan } }`,
			`mutation { createKeyValue(name:"gql-noplan-real") { id plan } }`,
		} {
			res := graphql.Do(graphql.Params{Schema: schema, RequestString: q, Context: context.Background()})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "already has a free Key Value store") {
				t.Fatalf("GraphQL %s => errors=%v, want FREE_INSTANCE_LIMIT", q, res.Errors)
			}
		}

		cs := kvMCPSession(t, svc)
		defer func() { _ = cs.Close() }()
		for _, dryRun := range []bool{true, false} {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
				Name:      "create_key_value",
				Arguments: map[string]any{"name": "mcp-noplan-blocked", "dryRun": dryRun},
			})
			if err != nil || !res.IsError {
				t.Fatalf("MCP dryRun=%v => err=%v isError=%v, want error", dryRun, err, res != nil && res.IsError)
			}
			if got := rendertest.MCPText(t, res); !strings.Contains(got, core.FreeInstanceLimitCode) {
				t.Fatalf("MCP dryRun=%v refusal = %q, want %s", dryRun, got, core.FreeInstanceLimitCode)
			}
		}

		if n := countKeyValues(t, cl); n != 1 {
			t.Fatalf("refused creates must leave only the holder, got %d KeyValues", n)
		}
	})

	t.Run("omitted plan acquires tenant free-slot lock and serializes concurrent creates", func(t *testing.T) {
		svc, _ := newService()
		var locks atomic.Int32
		baseLock := kvMutexLock()
		svc.Workspace = &kvLockingWorkspace{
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
				_, errs[i] = svc.CreateKeyValue(ctxAs("user-a"), CreateKeyValueRequest{Name: "noplan-race-" + string(rune('a'+i))})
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
		first := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: "red-first-empty", Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: "first-empty"},
		}
		if err := CreateResource(context.Background(), svc.Base, "", first); err != nil {
			t.Fatalf("first CreateResource with empty plan => %v, want admitted", err)
		}
		if first.Spec.Plan != core.FreePlanID {
			t.Fatalf("first.Spec.Plan = %q, want %q", first.Spec.Plan, core.FreePlanID)
		}
		second := &appv1alpha1.KeyValue{
			ObjectMeta: metav1.ObjectMeta{Name: "red-second-empty", Namespace: "default"},
			Spec:       appv1alpha1.KeyValueSpec{Name: "second-empty"},
		}
		if err := CreateResource(context.Background(), svc.Base, "", second); errorCode(err) != core.FreeInstanceLimitCode {
			t.Fatalf("second CreateResource with empty plan => %v, want %s", err, core.FreeInstanceLimitCode)
		}
		if n := countKeyValues(t, cl); n != 1 {
			t.Fatalf("keyvalues = %d, want 1", n)
		}
	})
}
