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

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// denyAllKVRelations refuses every relation: the unauthorized caller for the
// log authz-order cells below.
type denyAllKVRelations struct{}

func (denyAllKVRelations) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

func seedOwnedKVWithLogs(t *testing.T) *Service {
	t.Helper()
	svc, cl := newService()
	seedKeyValue(t, cl, "owned-kv")
	seedKVPods(t, svc, "owned-kv", "owned-kv-1")
	svc.PodLogs = staticKVPodLogs(map[string]string{
		"owned-kv-1": "2026-07-15T10:00:00.000000000Z * Ready to accept connections\n",
	})
	return svc
}

func kvLogsSchema(t *testing.T, svc *Service) graphql.Schema {
	t.Helper()
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	return schema
}

func callKVLogsMCP(t *testing.T, svc *Service, ctx context.Context, args map[string]any) (bool, string) {
	t.Helper()
	// Identity binds at server-connect time, so the server connects with the
	// caller ctx (like postgres's newAuthPostgresMCPClient).
	srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, serverT, nil); err != nil {
		t.Fatalf("server connect: %v", err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	defer cs.Close()
	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_key_value_logs", Arguments: args})
	if err != nil {
		t.Fatalf("get_key_value_logs transport: %v", err)
	}
	var sb strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			sb.WriteString(tc.Text)
		}
	}
	return res.IsError, sb.String()
}

// TestKeyValueLogsAuthorizeBeforeJudgingFilters pins the guard-ordering
// invariant for the Key Value log endpoints: an unauthorized or
// nonexistent-ID caller sending a bad limit or time bound reads the authz
// refusal (403/404), never the argument's 400. Postgres's log endpoints
// already order this way (its authz_before_validation_test); Key Value is
// the sibling projection that must agree.
func TestKeyValueLogsAuthorizeBeforeJudgingFilters(t *testing.T) {
	t.Run("REST: authz beats limit and startTime", func(t *testing.T) {
		svc := seedOwnedKVWithLogs(t)
		svc.Authz = denyAllKVRelations{}
		for _, qs := range []string{"?limit=bogus", "?limit=999", "?startTime=bogus"} {
			rec := serveREST(svc, http.MethodGet, "/v1/key-value/owned-kv/logs"+qs, "")
			if rec.Code != http.StatusForbidden {
				t.Fatalf("unauthorized REST logs %s => %d %s, want 403", qs, rec.Code, rec.Body.String())
			}
		}

		svc.Authz = allowAllRelations{}
		rec := serveREST(svc, http.MethodGet, "/v1/key-value/no-such-kv/logs?limit=bogus", "")
		if rec.Code != http.StatusNotFound {
			t.Fatalf("nonexistent REST logs bad limit => %d %s, want 404", rec.Code, rec.Body.String())
		}
	})

	t.Run("GraphQL: authz beats limit and startTime", func(t *testing.T) {
		svc := seedOwnedKVWithLogs(t)
		svc.Authz = denyAllKVRelations{}
		schema := kvLogsSchema(t, svc)
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctxAsCaller(),
			RequestString: `query { keyValueLogs(id: "owned-kv", startTime: "bogus", limit: 999) { message } }`,
		})
		raw, _ := json.Marshal(gqlRes.Errors)
		if len(gqlRes.Errors) == 0 || !strings.Contains(string(raw), "FORBIDDEN") {
			t.Fatalf("unauthorized GQL logs => %s, want FORBIDDEN", raw)
		}

		svc.Authz = allowAllRelations{}
		schema = kvLogsSchema(t, svc)
		gqlRes = graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctxAsCaller(),
			RequestString: `query { keyValueLogs(id: "no-such-kv", startTime: "bogus", limit: 999) { message } }`,
		})
		raw, _ = json.Marshal(gqlRes.Errors)
		if len(gqlRes.Errors) == 0 || !strings.Contains(string(raw), "NOT_FOUND") {
			t.Fatalf("nonexistent GQL logs => %s, want NOT_FOUND", raw)
		}
	})

	t.Run("MCP: authz beats limit and startTime", func(t *testing.T) {
		svc := seedOwnedKVWithLogs(t)
		svc.Authz = denyAllKVRelations{}
		isErr, text := callKVLogsMCP(t, svc, ctxAsCaller(), map[string]any{
			"keyValueId": "owned-kv", "startTime": "bogus", "limit": 999,
		})
		if !isErr || !strings.Contains(text, "FORBIDDEN") {
			t.Fatalf("unauthorized MCP logs => isErr=%v text=%q, want FORBIDDEN", isErr, text)
		}

		svc.Authz = allowAllRelations{}
		isErr, text = callKVLogsMCP(t, svc, ctxAsCaller(), map[string]any{
			"keyValueId": "no-such-kv", "startTime": "bogus", "limit": 999,
		})
		if !isErr || !strings.Contains(text, "NOT_FOUND") {
			t.Fatalf("nonexistent MCP logs => isErr=%v text=%q, want NOT_FOUND", isErr, text)
		}
	})

	t.Run("authorized caller still reads each argument's 400 and the entries", func(t *testing.T) {
		svc := seedOwnedKVWithLogs(t)
		svc.Authz = allowAllRelations{}
		for _, qs := range []string{"?limit=bogus", "?limit=999", "?startTime=bogus"} {
			rec := serveREST(svc, http.MethodGet, "/v1/key-value/owned-kv/logs"+qs, "")
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("authorized REST logs %s => %d %s, want 400", qs, rec.Code, rec.Body.String())
			}
		}
		rec := serveREST(svc, http.MethodGet, "/v1/key-value/owned-kv/logs", "")
		if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Ready to accept connections") {
			t.Fatalf("authorized REST logs => %d %s, want 200 with entries", rec.Code, rec.Body.String())
		}
		var entries []map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &entries); err != nil || len(entries) != 1 {
			t.Fatalf("authorized REST logs decode = %+v err=%v, want 1 entry", entries, err)
		}

		schema := kvLogsSchema(t, svc)
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctxAsCaller(),
			RequestString: `query { keyValueLogs(id: "owned-kv", limit: 999) { message } }`,
		})
		raw, _ := json.Marshal(gqlRes.Errors)
		if len(gqlRes.Errors) == 0 || !strings.Contains(strings.ToLower(string(raw)), "limit") {
			t.Fatalf("authorized GQL bad limit => %s, want the limit 400", raw)
		}

		isErr, text := callKVLogsMCP(t, svc, ctxAsCaller(), map[string]any{
			"keyValueId": "owned-kv", "limit": 999,
		})
		if !isErr || !strings.Contains(strings.ToLower(text), "limit") {
			t.Fatalf("authorized MCP bad limit => isErr=%v text=%q, want the limit error", isErr, text)
		}
	})
}
