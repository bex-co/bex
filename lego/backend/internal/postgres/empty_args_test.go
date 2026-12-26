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
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestResolvePoolerExplicitEmptyString pins w36/m843 t003 (w34-routine/531):
// nil connectionPool means omitted, while an explicit "" (including alongside
// pooler: true) is rejected as POSTGRES_CONNECTION_POOL_UNKNOWN.
func TestResolvePoolerExplicitEmptyString(t *testing.T) {
	if got, err := resolvePooler(nil, nil); err != nil || got != nil {
		t.Fatalf("resolvePooler(nil, nil) = (%v, %v), want (nil, nil)", got, err)
	}
	yes := true
	if got, err := resolvePooler(&yes, nil); err != nil || got == nil || !*got {
		t.Fatalf("resolvePooler(&true, nil) = (%v, %v), want (&true, nil)", got, err)
	}
	empty := ""
	for _, tc := range []struct {
		name   string
		pooler *bool
	}{
		{"pooler omitted", nil},
		{"pooler true", &yes},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := resolvePooler(tc.pooler, &empty); errorCode(err) != "POSTGRES_CONNECTION_POOL_UNKNOWN" {
				t.Fatalf("resolvePooler(%v, &\"\") = %v (code %q), want POSTGRES_CONNECTION_POOL_UNKNOWN", tc.pooler, err, errorCode(err))
			}
		})
	}
}

// TestExplicitEmptyVersionAndConnectionPoolRejectedAcrossSurfaces pins w36/m843 t003
// (w34-routine/530 Postgres slice and w34-routine/531): explicit version: "" returns
// 400 POSTGRES_VERSION_UNKNOWN and explicit connectionPool: "" returns 400
// POSTGRES_CONNECTION_POOL_UNKNOWN across MCP, REST, and GraphQL (create & update),
// while omitted fields keep their defaults/no-op behavior. A REST or MCP create
// refuses a blank version as Render's create does, `version is required`, and
// one that names none too (w6/424); a GraphQL create that names none gets the
// default.
func TestExplicitEmptyVersionAndConnectionPoolRejectedAcrossSurfaces(t *testing.T) {
	svc, cl := newService()
	seedLifecycleDBWithSpec(t, cl, "dpg-empty-upd", appv1alpha1.DatabaseSpec{
		Name:    "empty-upd",
		Plan:    "basic-256mb",
		Version: "16",
	})
	svc.Authz = allowAllRelations{}
	ctx := ctxAsCaller()

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := newPostgresMutationSchema(t, svc)
	cs := newAuthPostgresMCPClient(t, svc, ctx)

	callMCP := func(t *testing.T, tool string, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			return true, err.Error()
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res.IsError, sb.String()
	}

	t.Run("MCP create_postgres rejects version: \"\" and connectionPool: \"\" and null; omitted succeeds", func(t *testing.T) {
		isErr, text := callMCP(t, "create_postgres", map[string]any{"name": "mcp-v-empty", "plan": "basic_256mb", "version": "", "dryRun": true})
		if !isErr || text != "received response code 400: version is required" {
			t.Fatalf("create_postgres version=\"\" => isErr=%v text=%q, want Render's relayed version is required", isErr, text)
		}
		isErr, text = callMCP(t, "create_postgres", map[string]any{"name": "mcp-cp-empty", "plan": "basic_256mb", "version": 16, "connectionPool": "", "dryRun": true})
		if !isErr || !strings.Contains(text, "POSTGRES_CONNECTION_POOL_UNKNOWN") {
			t.Fatalf("create_postgres connectionPool=\"\" => isErr=%v text=%q, want POSTGRES_CONNECTION_POOL_UNKNOWN", isErr, text)
		}
		isErr, _ = callMCP(t, "create_postgres", map[string]any{"name": "mcp-cp-null", "plan": "basic_256mb", "version": 16, "connectionPool": nil, "dryRun": true})
		if !isErr {
			t.Fatal("create_postgres connectionPool=null succeeded, want schema refusal")
		}
		isErr, text = callMCP(t, "create_postgres", map[string]any{"name": "mcp-omit", "plan": "basic_256mb", "dryRun": true})
		if !isErr || text != "received response code 400: version is required" {
			t.Fatalf("create_postgres omitted version => isErr=%v text=%q, want Render's relayed version is required", isErr, text)
		}
		isErr, text = callMCP(t, "create_postgres", map[string]any{"name": "mcp-omit", "plan": "basic_256mb", "version": 18, "dryRun": true})
		if isErr {
			t.Fatalf("create_postgres omitted connectionPool failed: %s", text)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(text), &out); err != nil {
			t.Fatalf("decode create_postgres: %v", err)
		}
		if out["version"] != appv1alpha1.DefaultPostgresVersion || out["connectionPool"] != ConnectionPoolNone {
			t.Fatalf("omitted create_postgres => version=%v connectionPool=%v, want %s/%s", out["version"], out["connectionPool"], appv1alpha1.DefaultPostgresVersion, ConnectionPoolNone)
		}
	})

	t.Run("MCP update_postgres rejects version: \"\" and connectionPool: \"\" and null; omitted succeeds", func(t *testing.T) {
		isErr, text := callMCP(t, "update_postgres", map[string]any{"postgresId": "dpg-empty-upd", "version": "", "dryRun": true})
		if !isErr || !strings.Contains(text, "POSTGRES_VERSION_UNKNOWN") {
			t.Fatalf("update_postgres version=\"\" => isErr=%v text=%q, want POSTGRES_VERSION_UNKNOWN", isErr, text)
		}
		isErr, text = callMCP(t, "update_postgres", map[string]any{"postgresId": "dpg-empty-upd", "connectionPool": "", "dryRun": true})
		if !isErr || !strings.Contains(text, "POSTGRES_CONNECTION_POOL_UNKNOWN") {
			t.Fatalf("update_postgres connectionPool=\"\" => isErr=%v text=%q, want POSTGRES_CONNECTION_POOL_UNKNOWN", isErr, text)
		}
		isErr, _ = callMCP(t, "update_postgres", map[string]any{"postgresId": "dpg-empty-upd", "connectionPool": nil, "dryRun": true})
		if !isErr {
			t.Fatal("update_postgres connectionPool=null succeeded, want schema refusal")
		}
		isErr, text = callMCP(t, "update_postgres", map[string]any{"postgresId": "dpg-empty-upd", "dryRun": true})
		if isErr {
			t.Fatalf("update_postgres omitted fields failed: %s", text)
		}
	})

	t.Run("REST POST and PATCH reject version: \"\" and connectionPool: \"\" (including with pooler: true)", func(t *testing.T) {
		for _, tc := range []struct {
			method, path, body, wantCode string
		}{
			// A create answers in the words of Render's REST create (w6/m1169).
			{http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"rest-v-empty","plan":"basic-256mb","version":""}`, `"message":"version is required"`},
			{http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"rest-v-omit","plan":"basic-256mb"}`, `"message":"version is required"`},
			{http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"rest-cp-empty","plan":"basic-256mb","version":"18","connectionPool":""}`, "POSTGRES_CONNECTION_POOL_UNKNOWN"},
			{http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"rest-cp-both","plan":"basic-256mb","version":"18","pooler":true,"connectionPool":""}`, "POSTGRES_CONNECTION_POOL_UNKNOWN"},
			{http.MethodPatch, "/v1/postgres/dpg-empty-upd?dryRun=true", `{"version":""}`, "POSTGRES_VERSION_UNKNOWN"},
			{http.MethodPatch, "/v1/postgres/dpg-empty-upd?dryRun=true", `{"connectionPool":""}`, "POSTGRES_CONNECTION_POOL_UNKNOWN"},
			{http.MethodPatch, "/v1/postgres/dpg-empty-upd?dryRun=true", `{"pooler":true,"connectionPool":""}`, "POSTGRES_CONNECTION_POOL_UNKNOWN"},
		} {
			rec := doReqWithCtx(t, mux, ctx, tc.method, tc.path, tc.body)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), tc.wantCode) {
				t.Fatalf("%s %s %s => %d %s, want 400 %s", tc.method, tc.path, tc.body, rec.Code, rec.Body.String(), tc.wantCode)
			}
		}
		// An omitted connectionPool still defaults cleanly.
		rec := doReqWithCtx(t, mux, ctx, http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"rest-omit","plan":"basic-256mb","version":"18"}`)
		if rec.Code != http.StatusOK {
			t.Fatalf("REST create omitted = %d %s, want 200", rec.Code, rec.Body.String())
		}
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		if body["version"] != appv1alpha1.DefaultPostgresVersion || body["connectionPool"] != ConnectionPoolNone {
			t.Fatalf("REST create omitted => version=%v connectionPool=%v", body["version"], body["connectionPool"])
		}
	})

	t.Run("GraphQL createDatabase, updateDatabaseVersion, and updateDatabaseConnectionPool reject \"\"; omitted succeeds", func(t *testing.T) {
		for _, tc := range []struct {
			query, wantCode string
		}{
			{`mutation { createDatabase(name: "gql-v-empty", plan: "basic-256mb", version: "", dryRun: true) { id version } }`, "POSTGRES_VERSION_UNKNOWN"},
			{`mutation { createDatabase(name: "gql-cp-empty", plan: "basic-256mb", connectionPool: "", dryRun: true) { id connectionPool } }`, "POSTGRES_CONNECTION_POOL_UNKNOWN"},
			{`mutation { updateDatabaseVersion(id: "dpg-empty-upd", version: "") { id } }`, "POSTGRES_VERSION_UNKNOWN"},
			{`mutation { updateDatabaseConnectionPool(id: "dpg-empty-upd", connectionPool: "") { id } }`, "POSTGRES_CONNECTION_POOL_UNKNOWN"},
		} {
			res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: tc.query})
			if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != tc.wantCode {
				t.Fatalf("%s => errors=%+v, want code %s", tc.query, res.Errors, tc.wantCode)
			}
		}
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { createDatabase(name: "gql-omit", plan: "basic-256mb", dryRun: true) { id version connectionPool } }`,
		})
		if len(res.Errors) != 0 {
			t.Fatalf("GraphQL createDatabase omitted failed: %+v", res.Errors)
		}
		created := res.Data.(map[string]any)["createDatabase"].(map[string]any)
		if created["version"] != appv1alpha1.DefaultPostgresVersion || created["connectionPool"] != ConnectionPoolNone {
			t.Fatalf("GraphQL createDatabase omitted => %+v", created)
		}
	})
}
