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

// TestPostgresValidatorErrorsNeverEchoCallerInput pins w36/m843 t004
// (w34-routine/424 Postgres slice and w34-routine/457): none of the five
// Managed Postgres validator errors echo arbitrary caller input into error
// messages, REST params, GraphQL extensions, or MCP tool error text, while
// preserving machine-readable codes and safe metadata.
func TestPostgresValidatorErrorsNeverEchoCallerInput(t *testing.T) {
	const sentinel = "SENTINEL_UNTRUSTED_TOKEN_999"

	svc, cl := newService()
	seedLifecycleDBWithSpec(t, cl, "dpg-san", appv1alpha1.DatabaseSpec{
		Name:      "san-db",
		Plan:      "0.5c-1g",
		StorageGB: 10,
		Version:   "16",
	})
	svc.Authz = allowAllRelations{}
	ctx := ctxAsCaller()

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema := newPostgresMutationSchema(t, svc)
	cs := newAuthPostgresMCPClient(t, svc, ctx)

	assertNoSentinel := func(t *testing.T, label, payload string) {
		t.Helper()
		if strings.Contains(payload, sentinel) {
			t.Fatalf("%s leaked untrusted caller input %q in response: %s", label, sentinel, payload)
		}
	}

	callMCP := func(t *testing.T, tool string, args map[string]any) string {
		t.Helper()
		res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s transport error: %v", tool, err)
		}
		if !res.IsError {
			t.Fatalf("MCP %s succeeded, want tool error", tool)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return sb.String()
	}

	t.Run("UnknownVersionError preserves code and supportedVersions without echoing version", func(t *testing.T) {
		rec := doReqWithCtx(t, mux, ctx, http.MethodPatch, "/v1/postgres/dpg-san", `{"version":"`+sentinel+`"}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "POSTGRES_VERSION_UNKNOWN") {
			t.Fatalf("REST PATCH version = %d %s", rec.Code, rec.Body.String())
		}
		assertNoSentinel(t, "REST PATCH version", rec.Body.String())
		var restBody map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &restBody)
		params, _ := restBody["params"].(map[string]any)
		if _, ok := params["supportedVersions"]; !ok {
			t.Errorf("REST version params = %v, want supportedVersions", params)
		}

		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { updateDatabaseVersion(id: "dpg-san", version: "` + sentinel + `") { id } }`,
		})
		gqlRaw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != "POSTGRES_VERSION_UNKNOWN" {
			t.Fatalf("GQL updateDatabaseVersion = %s", gqlRaw)
		}
		assertNoSentinel(t, "GQL updateDatabaseVersion", string(gqlRaw))

		mcpText := callMCP(t, "update_postgres", map[string]any{"postgresId": "dpg-san", "version": sentinel, "dryRun": true})
		if !strings.Contains(mcpText, "POSTGRES_VERSION_UNKNOWN") {
			t.Fatalf("MCP update_postgres version = %q", mcpText)
		}
		assertNoSentinel(t, "MCP update_postgres version", mcpText)

		// create_postgres relays Render's REST refusal (w6/424), which
		// names a version made of an id's characters only.
		mcpCreate := callMCP(t, "create_postgres", map[string]any{"name": "san-v", "plan": "free", "version": sentinel, "dryRun": true})
		if mcpCreate != "received response code 400: invalid Postgres major version" {
			t.Fatalf("MCP create_postgres version = %q", mcpCreate)
		}
		assertNoSentinel(t, "MCP create_postgres version", mcpCreate)
	})

	t.Run("unknownConnectionPoolError preserves code without echoing connectionPool", func(t *testing.T) {
		rec := doReqWithCtx(t, mux, ctx, http.MethodPatch, "/v1/postgres/dpg-san", `{"connectionPool":"`+sentinel+`"}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "POSTGRES_CONNECTION_POOL_UNKNOWN") {
			t.Fatalf("REST PATCH connectionPool = %d %s", rec.Code, rec.Body.String())
		}
		assertNoSentinel(t, "REST PATCH connectionPool", rec.Body.String())

		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { updateDatabaseConnectionPool(id: "dpg-san", connectionPool: "` + sentinel + `") { id } }`,
		})
		gqlRaw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != "POSTGRES_CONNECTION_POOL_UNKNOWN" {
			t.Fatalf("GQL updateDatabaseConnectionPool = %s", gqlRaw)
		}
		assertNoSentinel(t, "GQL updateDatabaseConnectionPool", string(gqlRaw))

		mcpText := callMCP(t, "update_postgres", map[string]any{"postgresId": "dpg-san", "connectionPool": sentinel, "dryRun": true})
		if !strings.Contains(mcpText, "POSTGRES_CONNECTION_POOL_UNKNOWN") {
			t.Fatalf("MCP update_postgres connectionPool = %q", mcpText)
		}
		assertNoSentinel(t, "MCP update_postgres connectionPool", mcpText)
	})

	t.Run("checkReadReplicaNames invalid and duplicate preserve code and metadata without echoing name", func(t *testing.T) {
		invalidRep := sentinel + "!"
		dupRep := "dup-" + strings.ToLower(strings.ReplaceAll(sentinel, "_", "-"))

		// Invalid replica name across REST, GraphQL, MCP.
		rec := doReqWithCtx(t, mux, ctx, http.MethodPatch, "/v1/postgres/dpg-san", `{"readReplicas":[{"name":"`+invalidRep+`"}]}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "POSTGRES_READ_REPLICA_NAME_INVALID") {
			t.Fatalf("REST invalid replica = %d %s", rec.Code, rec.Body.String())
		}
		assertNoSentinel(t, "REST invalid replica", rec.Body.String())
		var restBody map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &restBody)
		params, _ := restBody["params"].(map[string]any)
		if params["field"] != "readReplicas" || params["maxLength"] == nil {
			t.Errorf("REST invalid replica params = %v, want field=readReplicas and maxLength", params)
		}

		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { setDatabaseReadReplicas(id: "dpg-san", readReplicas: [{name: "` + invalidRep + `"}]) { id } }`,
		})
		gqlRaw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != "POSTGRES_READ_REPLICA_NAME_INVALID" {
			t.Fatalf("GQL invalid replica = %s", gqlRaw)
		}
		assertNoSentinel(t, "GQL invalid replica", string(gqlRaw))

		mcpText := callMCP(t, "update_postgres", map[string]any{"postgresId": "dpg-san", "readReplicas": []map[string]any{{"name": invalidRep}}, "dryRun": true})
		if !strings.Contains(mcpText, "POSTGRES_READ_REPLICA_NAME_INVALID") {
			t.Fatalf("MCP invalid replica = %q", mcpText)
		}
		assertNoSentinel(t, "MCP invalid replica", mcpText)

		// Duplicate replica name across REST, GraphQL, MCP.
		rec = doReqWithCtx(t, mux, ctx, http.MethodPatch, "/v1/postgres/dpg-san", `{"readReplicas":[{"name":"`+dupRep+`"},{"name":"`+dupRep+`"}]}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "POSTGRES_READ_REPLICA_NAME_DUPLICATE") {
			t.Fatalf("REST dup replica = %d %s", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), dupRep) {
			t.Fatalf("REST dup replica echoed %q: %s", dupRep, rec.Body.String())
		}

		res = graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { setDatabaseReadReplicas(id: "dpg-san", readReplicas: [{name: "` + dupRep + `"}, {name: "` + dupRep + `"}]) { id } }`,
		})
		gqlRaw, _ = json.Marshal(res.Errors)
		if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != "POSTGRES_READ_REPLICA_NAME_DUPLICATE" {
			t.Fatalf("GQL dup replica = %s", gqlRaw)
		}
		if strings.Contains(string(gqlRaw), dupRep) {
			t.Fatalf("GQL dup replica echoed %q: %s", dupRep, gqlRaw)
		}

		mcpText = callMCP(t, "update_postgres", map[string]any{"postgresId": "dpg-san", "readReplicas": []map[string]any{{"name": dupRep}, {"name": dupRep}}, "dryRun": true})
		if !strings.Contains(mcpText, "POSTGRES_READ_REPLICA_NAME_DUPLICATE") {
			t.Fatalf("MCP dup replica = %q", mcpText)
		}
		if strings.Contains(mcpText, dupRep) {
			t.Fatalf("MCP dup replica echoed %q: %s", dupRep, mcpText)
		}
	})

	t.Run("AcknowledgeUpgrade POSTGRES_UPGRADE_RUN_NOT_FOUND never echoes runId", func(t *testing.T) {
		res := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { acknowledgeDatabaseUpgrade(id: "dpg-san", runId: "` + sentinel + `") { id } }`,
		})
		gqlRaw, _ := json.Marshal(res.Errors)
		if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != PostgresUpgradeRunNotFoundCode {
			t.Fatalf("GQL acknowledgeDatabaseUpgrade = %s", gqlRaw)
		}
		assertNoSentinel(t, "GQL acknowledgeDatabaseUpgrade", string(gqlRaw))
	})

	t.Run("reservedIdentifierError with pg_/cnpg_ prefix never echoes arbitrary suffix", func(t *testing.T) {
		for _, reserved := range []string{"pg_" + sentinel, "cnpg_" + sentinel} {
			rec := doReqWithCtx(t, mux, ctx, http.MethodPost, "/v1/postgres?dryRun=true", `{"name":"san-res","version":"16","plan":"free","databaseUser":"`+reserved+`"}`)
			if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "POSTGRES_IDENTIFIER_RESERVED") {
				t.Fatalf("REST create databaseUser=%s => %d %s", reserved, rec.Code, rec.Body.String())
			}
			assertNoSentinel(t, "REST create databaseUser", rec.Body.String())
			var restBody map[string]any
			_ = json.Unmarshal(rec.Body.Bytes(), &restBody)
			if params, _ := restBody["params"].(map[string]any); params["field"] != "databaseUser" {
				t.Errorf("REST reserved params = %v, want field=databaseUser", params)
			}

			res := graphql.Do(graphql.Params{
				Schema:        schema,
				Context:       ctx,
				RequestString: `mutation { createDatabase(name: "san-res-gql", plan: "free", databaseUser: "` + reserved + `", dryRun: true) { id } }`,
			})
			gqlRaw, _ := json.Marshal(res.Errors)
			if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != "POSTGRES_IDENTIFIER_RESERVED" {
				t.Fatalf("GQL createDatabase databaseUser=%s => %s", reserved, gqlRaw)
			}
			assertNoSentinel(t, "GQL createDatabase databaseUser", string(gqlRaw))

			mcpCreate := callMCP(t, "create_postgres", map[string]any{"version": 16, "name": "san-res-mcp", "plan": "free", "databaseUser": reserved, "dryRun": true})
			if !strings.Contains(mcpCreate, "POSTGRES_IDENTIFIER_RESERVED") {
				t.Fatalf("MCP create_postgres databaseUser=%s => %q", reserved, mcpCreate)
			}
			assertNoSentinel(t, "MCP create_postgres databaseUser", mcpCreate)

			mcpUser := callMCP(t, "create_postgres_user", map[string]any{"postgresId": "dpg-san", "name": reserved})
			if !strings.Contains(mcpUser, "POSTGRES_IDENTIFIER_RESERVED") {
				t.Fatalf("MCP create_postgres_user name=%s => %q", reserved, mcpUser)
			}
			assertNoSentinel(t, "MCP create_postgres_user", mcpUser)
		}
	})
}
