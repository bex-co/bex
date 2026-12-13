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
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

type denyAllRelations struct{}

func (denyAllRelations) Check(context.Context, string, string, string) (bool, error) {
	return false, nil
}

// TestPostgresAuthzBeforeValidation pins w36/m843 t005 (Postgres slices of
// w34-routine/182, 204, 208, and 224): unauthorized or nonexistent-ID callers
// sending invalid semantic fields/query params to MCP update_postgres, REST
// POST /v1/postgres/{id}/recovery, REST PATCH /v1/postgres/{id}, and Postgres
// log endpoints (MCP/REST/GQL) receive 403/404 before input validation runs,
// while authorized callers still receive the expected 400 validation errors
// (and invalid REST limit never echoes raw caller input or strconv.ParseInt).
func TestPostgresAuthzBeforeValidation(t *testing.T) {
	newEnv := func(t *testing.T, authz core.Checker) (*Service, *http.ServeMux, graphql.Schema, *mcp.ClientSession, *webhookAuditSink) {
		t.Helper()
		svc, cl := newService()
		seedLifecycleDBWithSpec(t, cl, "dpg-owned", appv1alpha1.DatabaseSpec{
			Name:    "owned-db",
			Plan:    "basic-256mb",
			Version: "16",
		})
		seedPods(t, svc, "dpg-owned", "dpg-owned-1")
		svc.PodLogs = staticPodLogs(map[string]string{
			"dpg-owned-1": "2026-12-07T12:00:00.000000000Z LOG: ready\n",
		})
		sink := &webhookAuditSink{}
		svc.Audit = sink
		svc.Authz = authz
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		schema := newPostgresMutationSchema(t, svc)
		cs := newAuthPostgresMCPClient(t, svc, ctxAsCaller())
		return svc, mux, schema, cs, sink
	}

	callMCP := func(t *testing.T, cs *mcp.ClientSession, tool string, args map[string]any) (bool, string) {
		t.Helper()
		res, err := cs.CallTool(ctxAsCaller(), &mcp.CallToolParams{Name: tool, Arguments: args})
		if err != nil {
			t.Fatalf("MCP %s transport error: %v", tool, err)
		}
		var sb strings.Builder
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				sb.WriteString(tc.Text)
			}
		}
		return res.IsError, sb.String()
	}

	assertDeniedAudit := func(t *testing.T, sink *webhookAuditSink, label string) {
		t.Helper()
		for _, ev := range sink.events {
			if ev.Outcome == core.AuditDenied {
				return
			}
		}
		t.Fatalf("%s: expected at least one AuditDenied row, got %+v", label, sink.events)
	}

	t.Run("MCP update_postgres: authz beats connectionPool, allowlist conflict, parameterOverrides, and version", func(t *testing.T) {
		// Unauthorized caller on existing DB => FORBIDDEN (+ denied audit row).
		_, _, _, csDeny, sinkDeny := newEnv(t, denyAllRelations{})
		for _, tc := range []struct {
			name string
			args map[string]any
		}{
			{"bogus connectionPool", map[string]any{"postgresId": "dpg-owned", "connectionPool": "bogus"}},
			{"conflicting allowlist", map[string]any{
				"postgresId":       "dpg-owned",
				"ipAllowList":      []map[string]any{{"cidrBlock": "1.2.3.4/32", "description": "x"}},
				"ipAllowListCidrs": []string{"5.6.7.8/32"},
			}},
			{"retired parameterOverrides", map[string]any{"postgresId": "dpg-owned", "parameterOverrides": map[string]string{}}},
			{"unknown version", map[string]any{"postgresId": "dpg-owned", "version": "bogus"}},
		} {
			sinkDeny.events = nil
			isErr, text := callMCP(t, csDeny, "update_postgres", tc.args)
			if !isErr || !strings.Contains(text, "FORBIDDEN") {
				t.Fatalf("unauthorized %s => isErr=%v text=%q, want FORBIDDEN", tc.name, isErr, text)
			}
			assertDeniedAudit(t, sinkDeny, "unauthorized MCP update_postgres "+tc.name)
		}

		// Authorized caller on nonexistent DB => NOT_FOUND.
		_, _, _, csAllow, _ := newEnv(t, allowAllRelations{})
		for _, args := range []map[string]any{
			{"postgresId": "dpg-00000000000000000000", "connectionPool": "bogus"},
			{
				"postgresId":       "dpg-00000000000000000000",
				"ipAllowList":      []map[string]any{{"cidrBlock": "1.2.3.4/32", "description": "x"}},
				"ipAllowListCidrs": []string{"5.6.7.8/32"},
			},
		} {
			isErr, text := callMCP(t, csAllow, "update_postgres", args)
			if !isErr || !strings.Contains(text, "NOT_FOUND") {
				t.Fatalf("nonexistent MCP update_postgres %v => isErr=%v text=%q, want NOT_FOUND", args, isErr, text)
			}
		}

		// Authorized caller on existing DB still gets 400 validation errors.
		isErr, text := callMCP(t, csAllow, "update_postgres", map[string]any{"postgresId": "dpg-owned", "connectionPool": "bogus", "dryRun": true})
		if !isErr || !strings.Contains(text, "POSTGRES_CONNECTION_POOL_UNKNOWN") {
			t.Fatalf("authorized bogus connectionPool => %q, want POSTGRES_CONNECTION_POOL_UNKNOWN", text)
		}
		isErr, text = callMCP(t, csAllow, "update_postgres", map[string]any{
			"postgresId":       "dpg-owned",
			"ipAllowList":      []map[string]any{{"cidrBlock": "1.2.3.4/32", "description": "x"}},
			"ipAllowListCidrs": []string{"5.6.7.8/32"},
			"dryRun":           true,
		})
		if !isErr || !strings.Contains(text, "conflicting") {
			t.Fatalf("authorized conflicting allowlist => %q, want conflict bad request", text)
		}
	})

	t.Run("MCP create_postgres: authz beats diskSizeGb step and free-plan disk", func(t *testing.T) {
		_, _, _, csDeny, sinkDeny := newEnv(t, denyAllRelations{})
		for _, tc := range []struct {
			name string
			args map[string]any
			want string // the authorized call's argument refusal, which a denied caller must not read
		}{
			{"off-step diskSizeGb", map[string]any{"name": "x", "plan": "basic-256mb", "diskSizeGb": 7}, errPostgresDiskSizeStep.Error()},
			{"free-plan diskSizeGb", map[string]any{"name": "x", "diskSizeGb": 5}, errFreePostgresDiskSize.Error()},
		} {
			sinkDeny.events = nil
			isErr, text := callMCP(t, csDeny, "create_postgres", tc.args)
			if !isErr || !strings.Contains(text, "FORBIDDEN") {
				t.Fatalf("unauthorized %s => isErr=%v text=%q, want FORBIDDEN (not %q)", tc.name, isErr, text, tc.want)
			}
			assertDeniedAudit(t, sinkDeny, "unauthorized MCP create_postgres "+tc.name)
		}

		// Authorized caller still reads the argument refusals, worded as
		// Render's server words them (w2/m1037).
		_, _, _, csAllow, _ := newEnv(t, allowAllRelations{})
		for _, tc := range []struct {
			name string
			args map[string]any
			want string
		}{
			{"off-step diskSizeGb", map[string]any{"name": "x", "plan": "basic-256mb", "diskSizeGb": 7}, errPostgresDiskSizeStep.Error()},
			{"free-plan diskSizeGb", map[string]any{"name": "x", "diskSizeGb": 5}, errFreePostgresDiskSize.Error()},
		} {
			isErr, text := callMCP(t, csAllow, "create_postgres", tc.args)
			if !isErr || !strings.Contains(text, tc.want) {
				t.Fatalf("authorized %s => isErr=%v text=%q, want %q", tc.name, isErr, text, tc.want)
			}
		}
	})

	t.Run("REST POST /v1/postgres/{id}/recovery: authz beats datadogApiKey and datadogSite", func(t *testing.T) {
		_, muxDeny, _, _, sinkDeny := newEnv(t, denyAllRelations{})
		for _, body := range []string{
			`{"restoreName":"r","datadogApiKey":"k"}`,
			`{"restoreName":"r","datadogSite":"US1"}`,
		} {
			sinkDeny.events = nil
			rec := doReqWithCtx(t, muxDeny, ctxAsCaller(), http.MethodPost, "/v1/postgres/dpg-owned/recovery", body)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("unauthorized recovery %s => %d %s, want 403", body, rec.Code, rec.Body.String())
			}
			assertDeniedAudit(t, sinkDeny, "unauthorized recovery "+body)
		}

		_, muxAllow, _, _, _ := newEnv(t, allowAllRelations{})
		rec := doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodPost, "/v1/postgres/dpg-00000000000000000000/recovery", `{"restoreName":"r","datadogApiKey":"k"}`)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("nonexistent recovery with datadogApiKey => %d %s, want 404", rec.Code, rec.Body.String())
		}
		// Authorized caller on existing DB still receives 400 unsupported field error.
		rec = doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodPost, "/v1/postgres/dpg-owned/recovery", `{"restoreName":"r","datadogApiKey":"k"}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "recovery field datadogApiKey is unsupported") {
			t.Fatalf("authorized recovery datadogApiKey => %d %s, want 400 unsupported", rec.Code, rec.Body.String())
		}
		rec = doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodPost, "/v1/postgres/dpg-owned/recovery", `{"restoreName":"r","datadogSite":"US1"}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "recovery field datadogSite is unsupported") {
			t.Fatalf("authorized recovery datadogSite => %d %s, want 400 unsupported", rec.Code, rec.Body.String())
		}
	})

	t.Run("REST PATCH /v1/postgres/{id}: authz beats connectionPool and pooler conflict", func(t *testing.T) {
		_, muxDeny, _, _, sinkDeny := newEnv(t, denyAllRelations{})
		for _, body := range []string{
			`{"connectionPool":"bogus"}`,
			`{"pooler":true,"connectionPool":"none"}`,
		} {
			sinkDeny.events = nil
			rec := doReqWithCtx(t, muxDeny, ctxAsCaller(), http.MethodPatch, "/v1/postgres/dpg-owned", body)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("unauthorized PATCH %s => %d %s, want 403", body, rec.Code, rec.Body.String())
			}
			assertDeniedAudit(t, sinkDeny, "unauthorized PATCH "+body)
		}

		_, muxAllow, _, _, _ := newEnv(t, allowAllRelations{})
		for _, body := range []string{
			`{"connectionPool":"bogus"}`,
			`{"pooler":true,"connectionPool":"none"}`,
		} {
			rec := doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodPatch, "/v1/postgres/dpg-00000000000000000000", body)
			if rec.Code != http.StatusNotFound {
				t.Fatalf("nonexistent PATCH %s => %d %s, want 404", body, rec.Code, rec.Body.String())
			}
		}

		// Authorized caller on existing DB still gets 400 validation codes.
		rec := doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodPatch, "/v1/postgres/dpg-owned", `{"connectionPool":"bogus"}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "POSTGRES_CONNECTION_POOL_UNKNOWN") {
			t.Fatalf("authorized PATCH bogus => %d %s", rec.Code, rec.Body.String())
		}
		rec = doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodPatch, "/v1/postgres/dpg-owned", `{"pooler":true,"connectionPool":"none"}`)
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "POSTGRES_CONNECTION_POOL_CONFLICT") {
			t.Fatalf("authorized PATCH conflict => %d %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("Postgres logs (MCP/REST/GQL): authz beats startTime/endTime/limit and limit never echoes caller input", func(t *testing.T) {
		// Unauthorized caller on existing DB => 403 FORBIDDEN across REST, GraphQL, MCP.
		_, muxDeny, schemaDeny, csDeny, sinkDeny := newEnv(t, denyAllRelations{})
		rec := doReqWithCtx(t, muxDeny, ctxAsCaller(), http.MethodGet, "/v1/postgres/dpg-owned/logs?startTime=bogus&limit=bogus", "")
		if rec.Code != http.StatusForbidden {
			t.Fatalf("unauthorized REST logs => %d %s, want 403", rec.Code, rec.Body.String())
		}
		assertDeniedAudit(t, sinkDeny, "unauthorized REST logs")

		sinkDeny.events = nil
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schemaDeny,
			Context:       ctxAsCaller(),
			RequestString: `query { databaseLogs(id: "dpg-owned", startTime: "bogus", limit: 999) { message } }`,
		})
		gqlRaw, _ := json.Marshal(gqlRes.Errors)
		if len(gqlRes.Errors) == 0 || !strings.Contains(string(gqlRaw), "FORBIDDEN") {
			t.Fatalf("unauthorized GQL logs => %s, want FORBIDDEN", gqlRaw)
		}
		assertDeniedAudit(t, sinkDeny, "unauthorized GQL logs")

		sinkDeny.events = nil
		isErr, text := callMCP(t, csDeny, "get_postgres_logs", map[string]any{"postgresId": "dpg-owned", "startTime": "bogus", "limit": 999})
		if !isErr || !strings.Contains(text, "FORBIDDEN") {
			t.Fatalf("unauthorized MCP logs => isErr=%v text=%q, want FORBIDDEN", isErr, text)
		}
		assertDeniedAudit(t, sinkDeny, "unauthorized MCP logs")

		// Nonexistent ID => 404 NOT_FOUND across REST, GraphQL, MCP.
		_, muxAllow, schemaAllow, csAllow, _ := newEnv(t, allowAllRelations{})
		for _, qs := range []string{"?startTime=bogus", "?limit=bogus", "?limit=999"} {
			rec = doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodGet, "/v1/postgres/dpg-00000000000000000000/logs"+qs, "")
			if rec.Code != http.StatusNotFound {
				t.Fatalf("nonexistent REST logs %s => %d %s, want 404", qs, rec.Code, rec.Body.String())
			}
		}
		gqlRes = graphql.Do(graphql.Params{
			Schema:        schemaAllow,
			Context:       ctxAsCaller(),
			RequestString: `query { databaseLogs(id: "dpg-00000000000000000000", startTime: "bogus", limit: 999) { message } }`,
		})
		gqlRaw, _ = json.Marshal(gqlRes.Errors)
		if len(gqlRes.Errors) == 0 || !strings.Contains(string(gqlRaw), "NOT_FOUND") {
			t.Fatalf("nonexistent GQL logs => %s, want NOT_FOUND", gqlRaw)
		}
		isErr, text = callMCP(t, csAllow, "get_postgres_logs", map[string]any{"postgresId": "dpg-00000000000000000000", "startTime": "bogus", "limit": 999})
		if !isErr || !strings.Contains(text, "NOT_FOUND") {
			t.Fatalf("nonexistent MCP logs => isErr=%v text=%q, want NOT_FOUND", isErr, text)
		}

		// Authorized caller with invalid limit gets 400 without echoing caller input or strconv.ParseInt.
		const limitSentinel = "SECRET_LIMIT_SENTINEL_999"
		rec = doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodGet, "/v1/postgres/dpg-owned/logs?limit="+limitSentinel, "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("authorized REST bad limit => %d %s, want 400", rec.Code, rec.Body.String())
		}
		if strings.Contains(rec.Body.String(), limitSentinel) || strings.Contains(rec.Body.String(), "strconv.ParseInt") {
			t.Fatalf("REST limit error leaked caller input or strconv internals: %s", rec.Body.String())
		}
		rec = doReqWithCtx(t, muxAllow, ctxAsCaller(), http.MethodGet, "/v1/postgres/dpg-owned/logs?startTime=bogus", "")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("authorized REST bad startTime => %d %s, want 400", rec.Code, rec.Body.String())
		}
	})
}
