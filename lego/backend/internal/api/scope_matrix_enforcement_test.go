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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/cliauth"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/postgres"
	"github.com/bex-co/bex/lego/backend/internal/sandbox"
)

func scopedAPI(t *testing.T, sub, clientID, scope string, aud []string, platform map[string]bool) (http.Handler, *Server, *fakeAuditSink) {
	t.Helper()
	sink := &fakeAuditSink{}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", Audit: sink}
	hydra := newClassHydraScoped(t, sub, clientID, scope, aud, platform)
	srv := NewServer(base, Deps{})
	srv.HydraAdminURL = hydra.url
	srv.OAuthResource = bexResource
	srv.OAuthRequireAudience = true
	srv.OAuthPlatformClients = hydra.platformClientIDs
	h, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	return h, srv, sink
}

func auditOfVerb(events []core.AuditEvent, verb string) []core.AuditEvent {
	var out []core.AuditEvent
	for _, ev := range events {
		if ev.Verb == verb {
			out = append(out, ev)
		}
	}
	return out
}

func assertRESTInsufficientScope(t *testing.T, w *httptest.ResponseRecorder, wantCap string) {
	t.Helper()
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d body=%s, want 403", w.Code, w.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v (%s)", err, w.Body.String())
	}
	if body["code"] != core.InsufficientScopeCode {
		t.Errorf("code = %v, want %s", body["code"], core.InsufficientScopeCode)
	}
	if body["message"] == "" || body["error"] == "" || body["id"] == "" {
		t.Errorf("Render dialect missing error/message/id: %v", body)
	}
	params, _ := body["params"].(map[string]any)
	if params["required"] != wantCap {
		t.Errorf("params.required = %v, want %s", params["required"], wantCap)
	}
}

func assertGQLInsufficientScope(t *testing.T, w *httptest.ResponseRecorder, wantCap string) {
	t.Helper()
	if w.Code != http.StatusOK {
		t.Fatalf("graphql status = %d, want 200; body=%s", w.Code, w.Body.String())
	}
	var body struct {
		Errors []struct {
			Message    string         `json:"message"`
			Extensions map[string]any `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("body: %v (%s)", err, w.Body.String())
	}
	if len(body.Errors) == 0 {
		t.Fatalf("want GraphQL errors, got %s", w.Body.String())
	}
	ext := body.Errors[0].Extensions
	if ext["code"] != core.InsufficientScopeCode {
		t.Errorf("extensions.code = %v, want %s", ext["code"], core.InsufficientScopeCode)
	}
	if ext["required"] != wantCap {
		t.Errorf("extensions.required = %v, want %s", ext["required"], wantCap)
	}
}

func TestScopeClassEnforcementReadToken(t *testing.T) {
	h, srv, sink := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeRead,
		[]string{bexResource}, map[string]bool{"dcr-client": false})

	if got := do(t, h, http.MethodGet, "/v1/services", testToken, "").Code; got != http.StatusOK {
		t.Fatalf("GET /v1/services = %d, want 200", got)
	}
	if n := len(auditOfVerb(sink.events, core.AuditVerbScopeClass)); n != 0 {
		t.Fatalf("allowed read must not audit ScopeClass, got %d", n)
	}

	assertRESTInsufficientScope(t, do(t, h, http.MethodPost, "/v1/services/web/suspend", testToken, ""), core.ScopeWrite)
	assertRESTInsufficientScope(t, do(t, h, http.MethodPost, "/v1/api-keys", testToken, `{"name":"x"}`), core.ScopeWrite)
	assertRESTInsufficientScope(t, do(t, h, http.MethodGet, "/v1/services/web/env-vars", testToken, ""), core.ScopeSensitive)

	refusals := auditOfVerb(sink.events, core.AuditVerbScopeClass)
	if len(refusals) != 3 {
		t.Fatalf("scope-class refusals = %d, want 3", len(refusals))
	}
	for _, ev := range refusals {
		if ev.Outcome != core.AuditDenied {
			t.Errorf("outcome = %s, want denied", ev.Outcome)
		}
		if ev.OAuthClientID != "dcr-client" || ev.OAuthAudience != bexResource {
			t.Errorf("oauth provenance = %+v", ev)
		}
		if !slices.Contains(ev.OAuthScopes, core.ScopeRead) {
			t.Errorf("scopes = %v, want bex.read", ev.OAuthScopes)
		}
		if ev.Caller != "identity-1" || ev.CallerMethod != "oauth2" {
			t.Errorf("caller = %s/%s", ev.Caller, ev.CallerMethod)
		}
		if strings.Contains(strings.ToLower(ev.Target), "bearer") || strings.Contains(ev.Target, testToken) {
			t.Errorf("audit target leaked token material: %q", ev.Target)
		}
		if ev.Relation != "" {
			t.Errorf("typed system event must leave relation empty, got %q", ev.Relation)
		}
	}

	w := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"{ services { id } }"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("read query status = %d", w.Code)
	}
	if strings.Contains(w.Body.String(), core.InsufficientScopeCode) {
		t.Fatalf("read query refused: %s", w.Body.String())
	}
	// Nested secret reveals under a read-classified root (w4/m106). Human
	// OAuth with only bex.read — API keys are CapabilityExempt and never hit
	// this gate.
	assertGQLInsufficientScope(t, do(t, h, http.MethodPost, "/graphql", testToken,
		`{"query":"{ service(id:\"web\") { envVar(key:\"FOO\") { value } } }"}`), core.ScopeSensitive)
	assertGQLInsufficientScope(t, do(t, h, http.MethodPost, "/graphql", testToken,
		`{"query":"{ service(id:\"web\") { secretFile(name:\"a.txt\") { content } } }"}`), core.ScopeSensitive)
	// Keys-only projections must not escalate at dispatch. Authorize may still
	// demand bex.sensitive for EnvVarKeys (RelCanViewSensitive) — that is the
	// relation axis, and refusal then carries a GraphQL path.
	keysOnly := do(t, h, http.MethodPost, "/graphql", testToken,
		`{"query":"{ service(id:\"web\") { envVarKeys { key } secretFileNames { name } } }"}`)
	if keysOnly.Code != http.StatusOK {
		t.Fatalf("keys-only status = %d", keysOnly.Code)
	}
	var keysBody struct {
		Errors []struct {
			Path       []any          `json:"path"`
			Extensions map[string]any `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(keysOnly.Body.Bytes(), &keysBody); err != nil {
		t.Fatalf("keys-only body: %v", err)
	}
	for _, e := range keysBody.Errors {
		if len(e.Path) == 0 && e.Extensions["code"] == core.InsufficientScopeCode {
			t.Fatalf("keys-only must not escalate at dispatch: %s", keysOnly.Body.String())
		}
	}
	assertGQLInsufficientScope(t, do(t, h, http.MethodPost, "/graphql", testToken,
		`{"query":"mutation { suspendService(id:\"web\") { id } }"}`), core.ScopeWrite)

	cs := mcpSessionIdentity(t, srv, core.Identity{
		Subject: "identity-1", Method: "oauth2", ClientID: "dcr-client", Human: true,
		CanonicalScopes: core.ScopeRead, AcceptedAudience: bexResource,
	})
	list, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: "list_services"})
	if err != nil || list.IsError {
		t.Fatalf("list_services: %v isErr=%v", err, list != nil && list.IsError)
	}
	suspend, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "suspend_service", Arguments: map[string]any{"serviceId": "web"},
	})
	if err != nil {
		t.Fatalf("suspend_service transport: %v", err)
	}
	if suspend == nil || !suspend.IsError {
		t.Fatal("suspend_service must be a tool error")
	}
	if !strings.Contains(fmtMCP(suspend), core.InsufficientScopeCode) {
		t.Errorf("MCP error = %s, want insufficient_token_scope", fmtMCP(suspend))
	}
}

func TestScopeClassEnforcementWriteToken(t *testing.T) {
	h, srv, _ := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeWrite,
		[]string{bexResource}, map[string]bool{"dcr-client": false})

	if got := do(t, h, http.MethodPost, "/v1/services/web/suspend", testToken, "").Code; got != http.StatusAccepted {
		t.Fatalf("suspend with bex.write = %d, want 202", got)
	}
	assertRESTInsufficientScope(t, do(t, h, http.MethodGet, "/v1/services/web/env-vars", testToken, ""), core.ScopeSensitive)
	assertRESTInsufficientScope(t, do(t, h, http.MethodPost, "/v1/env-groups/evg-test/services/web", testToken, ""), core.ScopeSensitive)
	assertGQLInsufficientScope(t, do(t, h, http.MethodPost, "/graphql", testToken,
		`{"query":"mutation { linkEnvGroup(id:\"evg-test\", serviceId:\"web\") { deployId } }"}`), core.ScopeSensitive)
	// Write does not imply sensitive: nested envVar under a write mutation
	// still demands bex.sensitive.
	assertGQLInsufficientScope(t, do(t, h, http.MethodPost, "/graphql", testToken,
		`{"query":"mutation { suspendService(id:\"web\") { envVar(key:\"FOO\") { value } } }"}`), core.ScopeSensitive)

	cs := mcpSessionIdentity(t, srv, core.Identity{
		Subject: "identity-1", Method: "oauth2", ClientID: "dcr-client", Human: true,
		CanonicalScopes: core.ScopeWrite, AcceptedAudience: bexResource,
	})
	link, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "link_env_group", Arguments: map[string]any{"id": "evg-test", "serviceId": "web"},
	})
	if err != nil {
		t.Fatalf("link_env_group transport: %v", err)
	}
	if link == nil || !link.IsError || !strings.Contains(fmtMCP(link), core.InsufficientScopeCode) {
		t.Fatalf("link_env_group = %s, want insufficient_token_scope", fmtMCP(link))
	}
	// Mint class is write at dispatch; AuthorizeMintClass still refuses a
	// third-party client (plain 403, not insufficient_token_scope).
	for _, tc := range []struct {
		path string
		body string
	}{
		{"/v1/api-keys", `{"name":"x"}`},
		{"/v1/webhooks", `{"ownerId":"tea-default","name":"x","url":"https://example.com/h","eventFilter":["deploy_ended"],"enabled":true}`},
	} {
		w := do(t, h, http.MethodPost, tc.path, testToken, tc.body)
		if w.Code != http.StatusForbidden {
			t.Fatalf("third-party write token mint %s = %d (%s), want 403", tc.path, w.Code, w.Body.String())
		}
		var resp map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &resp)
		if resp["code"] == core.InsufficientScopeCode {
			t.Errorf("%s: AuthorizeMintClass must stay a plain forbidden, got insufficient_token_scope: %v", tc.path, resp)
		}
	}
}

// bodyCode extracts the Render-dialect error code (empty for a success body).
func bodyCode(w *httptest.ResponseRecorder) string {
	var body map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &body)
	code, _ := body["code"].(string)
	return code
}

// TestRenderCLITokenClearsEveryOpClassEndToEnd drives the real composed bex-api
// handler (auth gate → scope-matrix middleware → feature handler) with the
// exact token bex's device-flow adapter now mints for the unmodified Render CLI:
// a platform-marked, audience-less human OAuth delegation carrying
// cliauth.DeviceGrantScope. It is the end-to-end counterpart to
// TestScopeClassExemptions' "audience-less device flow" case, which proves the
// SAME client with identity-only scopes is refused 403 on every write — i.e.
// the "you are not allowed to take this action" the user reported. Here the
// fixed token must clear read, write, sensitive, and mint op classes at the
// dispatch matrix (the class gate never answers insufficient_token_scope, and mint
// clears AuthorizeMintClass rather than the plain mint 403).
func TestRenderCLITokenClearsEveryOpClassEndToEnd(t *testing.T) {
	// Audience-less (device flow requests no resource) + platform-marked, exactly
	// as introspection classifies the CLI's token after the fix.
	h, _, sink := scopedAPI(t, "cli-user", "render-cli", cliauth.DeviceGrantScope,
		nil, map[string]bool{"render-cli": true})

	// read — services list, the command in the bug report.
	if got := do(t, h, http.MethodGet, "/v1/services", testToken, "").Code; got != http.StatusOK {
		t.Fatalf("read: GET /v1/services = %d, want 200", got)
	}
	// write — a lifecycle verb (restart/suspend/deploy share this class).
	if got := do(t, h, http.MethodPost, "/v1/services/web/suspend", testToken, "").Code; got != http.StatusAccepted {
		t.Fatalf("write: POST suspend = %d, want 202", got)
	}
	// sensitive — env-var reveal (also powers psql/kv connection-info). The store
	// is unconfigured in this harness, so we assert only that the class gate was
	// cleared: the response is never the sensitive-scope refusal.
	if w := do(t, h, http.MethodGet, "/v1/services/web/env-vars", testToken, ""); bodyCode(w) == core.InsufficientScopeCode {
		t.Fatalf("sensitive: env-vars refused for insufficient_token_scope (%s), fix did not clear the sensitive class", w.Body.String())
	}
	// mint — API-key creation. Platform + granular clears both the dispatch
	// matrix (write) AND AuthorizeMintClass; the third-party token in
	// TestScopeClassEnforcementWriteToken gets the plain mint 403 here instead.
	if w := do(t, h, http.MethodPost, "/v1/api-keys", testToken, `{"name":"cli"}`); w.Code == http.StatusForbidden {
		t.Fatalf("mint: POST /v1/api-keys = 403 (%s), fix did not clear AuthorizeMintClass for the platform CLI token", w.Body.String())
	}

	// The whole point: not a single scope-class denial was recorded for the CLI.
	if n := len(auditOfVerb(sink.events, core.AuditVerbScopeClass)); n != 0 {
		t.Fatalf("CLI token incurred %d scope-class denials, want 0", n)
	}
}

func TestScopeClassExemptions(t *testing.T) {
	t.Run("api key", func(t *testing.T) {
		h, _, sink := scopedAPI(t, "key-1", "key-1", "", []string{bexResource}, map[string]bool{})
		if got := do(t, h, http.MethodPost, "/v1/services/web/suspend", testToken, "").Code; got != http.StatusAccepted {
			t.Fatalf("api-key suspend = %d, want 202", got)
		}
		if n := len(auditOfVerb(sink.events, core.AuditVerbScopeClass)); n != 0 {
			t.Fatalf("exempt api key audited ScopeClass %d times", n)
		}
		w := do(t, h, http.MethodPost, "/v1/api-keys", testToken, `{"name":"x"}`)
		if w.Code != http.StatusForbidden {
			t.Fatalf("api-key self-mint = %d, want 403 (AuthorizeMintClass)", w.Code)
		}
	})
	t.Run("platform client without granular grant", func(t *testing.T) {
		h, _, _ := scopedAPI(t, "identity-1", "bex-mobile", identityScopes,
			[]string{bexResource}, map[string]bool{"bex-mobile": true})
		if got := do(t, h, http.MethodPost, "/v1/services/web/suspend", testToken, "").Code; got != http.StatusForbidden {
			t.Fatalf("platform suspend = %d, want 403", got)
		}
	})
	t.Run("audience-less device flow", func(t *testing.T) {
		h, _, _ := scopedAPI(t, "identity-1", "render-cli", identityScopes,
			nil, map[string]bool{"render-cli": true})
		if got := do(t, h, http.MethodPost, "/v1/services/web/suspend", testToken, "").Code; got != http.StatusForbidden {
			t.Fatalf("device-flow suspend = %d, want 403", got)
		}
	})
}

func TestGraphQLTopLevelOps(t *testing.T) {
	got := graphqlTopLevelOps("query { services { id } envVars { key } }", "")
	if strings.Join(got, ",") != "GQL Query.services,GQL Query.envVars" {
		t.Errorf("got %v", got)
	}
	got = graphqlTopLevelOps("mutation Foo { suspendService(id:\"web\") { id } } query Bar { services { id } }", "Foo")
	if strings.Join(got, ",") != "GQL Mutation.suspendService" {
		t.Errorf("named mutation = %v", got)
	}
	got = graphqlTopLevelOps("query { __schema { types { name } } services { id } }", "")
	if strings.Join(got, ",") != "GQL Query.services" {
		t.Errorf("introspection skipped = %v", got)
	}
}

func TestGraphQLSensitiveNestedSelection(t *testing.T) {
	cases := []struct {
		query, opName string
		want          bool
	}{
		{`{ service(id:"web") { id } }`, "", false},
		{`{ service(id:"web") { envVarKeys { key } secretFileNames { name } } }`, "", false},
		{`{ service(id:"web") { envVar(key:"FOO") { value } } }`, "", true},
		{`{ service(id:"web") { secretFile(name:"a.txt") { content } } }`, "", true},
		{`{ services { envVar(key:"FOO") { key } } }`, "", true},
		{`fragment S on Service { envVar(key:"FOO") { value } } query { service(id:"web") { ...S } }`, "", true},
		{`query { service(id:"web") { ... on Service { secretFile(name:"a.txt") { content } } } }`, "", true},
		{`mutation { suspendService(id:"web") { envVar(key:"FOO") { value } } }`, "", true},
		{`mutation Foo { suspendService(id:"web") { id } } query Bar { service(id:"web") { envVar(key:"X") { value } } }`, "Foo", false},
		{`mutation Foo { suspendService(id:"web") { id } } query Bar { service(id:"web") { envVar(key:"X") { value } } }`, "Bar", true},
	}
	for _, tc := range cases {
		fragments, ops, ok := parseGraphQLDocument(tc.query)
		if !ok {
			t.Fatalf("parse %q", tc.query)
		}
		if got := graphQLSelectsSensitiveNested(fragments, ops, tc.opName); got != tc.want {
			t.Errorf("query=%q op=%q got %v want %v", tc.query, tc.opName, got, tc.want)
		}
	}
	// A fragment spread adds no nesting, in the cost gate or here: a chain
	// as long as the spread budget passes the cost gate, so the walk must
	// read to its end. A longer one is refused, and the walk still reads it.
	for _, n := range []int{1, maxGraphQLSensitiveWalkDepth, maxGraphQLSensitiveWalkDepth + 1, 4 * maxGraphQLSensitiveWalkDepth} {
		for leaf, want := range map[string]bool{
			`envVar(key:"FOO") { value }`:          true,
			`secretFile(name:"a.txt") { content }`: true,
			`envVarKeys { key }`:                   false,
		} {
			doc := fragmentSpreadChain(n, leaf)
			fragments, ops, ok := parseGraphQLDocument(doc)
			if !ok {
				t.Fatalf("parse %d-spread chain", n)
			}
			if err := validateGraphQLComplexityParsed(fragments, ops, &gqlBudget{}); (err == nil) != (n <= gqlMaxSpreads) {
				t.Fatalf("cost gate on a %d-spread chain: %v", n, err)
			}
			if got := graphQLSelectsSensitiveNested(fragments, ops, ""); got != want {
				t.Errorf("%d-spread chain ending in %s: got %v want %v", n, leaf, got, want)
			}
		}
	}
	// Past its depth cap the walk has not read the whole selection, so it
	// counts the selection as sensitive rather than as clean.
	deep := `{ service(id:"web") { ` + strings.Repeat(`... on Service { `, maxGraphQLSensitiveWalkDepth+1) + `id` +
		strings.Repeat(` }`, maxGraphQLSensitiveWalkDepth+1) + ` } }`
	fragments, ops, ok := parseGraphQLDocument(deep)
	if !ok {
		t.Fatal("parse deep inline-fragment document")
	}
	if !graphQLSelectsSensitiveNested(fragments, ops, "") {
		t.Error("a selection deeper than the walk's cap counted as not sensitive")
	}
	// Telemetry label stays the root field — nested escalation must not
	// invent a new series key.
	op, _ := graphqlOperationDims(`{ service(id:"web") { envVar(key:"FOO") { value } } }`, "")
	if op != "service" {
		t.Errorf("telemetry label = %q, want service", op)
	}
}

// fragmentSpreadChain is a document whose service selection reaches leaf
// through n named fragments, each spreading the next.
func fragmentSpreadChain(n int, leaf string) string {
	var b strings.Builder
	b.WriteString(`query { service(id:"web") { ...F1 } }`)
	for i := 1; i < n; i++ {
		fmt.Fprintf(&b, " fragment F%d on Service { ...F%d }", i, i+1)
	}
	fmt.Fprintf(&b, " fragment F%d on Service { %s }", n, leaf)
	return b.String()
}

func fmtMCP(res *mcp.CallToolResult) string {
	if res == nil {
		return ""
	}
	b, _ := json.Marshal(res.Content)
	return string(b)
}

// TestObjectStorageScopeClasses (ADR112 D6): minting a presigned GET hands over
// customer bytes as a Postgres export does, so it is a sensitive read. Left a
// plain read, a human OAuth token that consented to bex.read only could read
// every object of its workspace. List stays a read; put and delete are writes.
func TestObjectStorageScopeClasses(t *testing.T) {
	const ws = "tea-abc123"
	list := "/v1/objects/" + ws + "/oregon"
	key := list + "/dumps/a.txt"
	// The server has no object store, so a request the scope gate lets through
	// is answered by the handler's named 404, never by an insufficient-scope 403.
	passes := func(t *testing.T, h http.Handler, method, path, token, body string) {
		t.Helper()
		w := do(t, h, method, path, token, body)
		if w.Code == http.StatusForbidden || strings.Contains(w.Body.String(), core.InsufficientScopeCode) {
			t.Fatalf("%s %s refused by the scope gate: %d %s", method, path, w.Code, w.Body)
		}
	}

	read, _, _ := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeRead, []string{bexResource}, map[string]bool{"dcr-client": false})
	passes(t, read, http.MethodGet, list, testToken, "")
	assertRESTInsufficientScope(t, do(t, read, http.MethodGet, key, testToken, ""), core.ScopeSensitive)
	assertRESTInsufficientScope(t, do(t, read, http.MethodPut, key, testToken, `{"sizeBytes":1}`), core.ScopeWrite)
	assertRESTInsufficientScope(t, do(t, read, http.MethodDelete, key, testToken, ""), core.ScopeWrite)

	write, _, _ := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeWrite, []string{bexResource}, map[string]bool{"dcr-client": false})
	passes(t, write, http.MethodPut, key, testToken, `{"sizeBytes":1}`)
	passes(t, write, http.MethodDelete, key, testToken, "")
	assertRESTInsufficientScope(t, do(t, write, http.MethodGet, key, testToken, ""), core.ScopeSensitive)

	sensitive, _, _ := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeSensitive, []string{bexResource}, map[string]bool{"dcr-client": false})
	passes(t, sensitive, http.MethodGet, key, testToken, "")
}

// TestBlueprintValidateReadTokenAllSurfaces (w34/012): Blueprint validation is
// read-only (can_view, KeyBlueprintsView, readOnlyHint: true) and must succeed
// with a bex.read OAuth token across REST, GraphQL, and MCP.
func TestBlueprintValidateReadTokenAllSurfaces(t *testing.T) {
	h, srv, sink := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeRead,
		[]string{bexResource}, map[string]bool{"dcr-client": false})

	const manifest = "services:\n  - type: web\n    name: demo\n    runtime: image\n    image:\n      url: nginx:latest\n"

	// REST POST /v1/blueprints/validate
	t.Run("REST", func(t *testing.T) {
		restReq, err := json.Marshal(map[string]string{"bexYaml": manifest})
		if err != nil {
			t.Fatalf("marshal rest body: %v", err)
		}
		w := do(t, h, http.MethodPost, "/v1/blueprints/validate", testToken, string(restReq))
		if w.Code != http.StatusOK {
			t.Fatalf("REST POST /v1/blueprints/validate = %d (%s), want 200", w.Code, w.Body.String())
		}
		var restResp struct {
			Valid bool `json:"valid"`
		}
		if err := json.Unmarshal(w.Body.Bytes(), &restResp); err != nil {
			t.Fatalf("unmarshal rest response: %v (%s)", err, w.Body.String())
		}
		if !restResp.Valid {
			t.Fatalf("REST valid = false, want true (%s)", w.Body.String())
		}
	})

	// GraphQL Query.validateBlueprint
	t.Run("GraphQL", func(t *testing.T) {
		gqlReq, err := json.Marshal(map[string]any{
			"query":     `query($y: String!) { validateBlueprint(bexYaml: $y) { valid } }`,
			"variables": map[string]string{"y": manifest},
		})
		if err != nil {
			t.Fatalf("marshal gql body: %v", err)
		}
		gw := do(t, h, http.MethodPost, "/graphql", testToken, string(gqlReq))
		if gw.Code != http.StatusOK {
			t.Fatalf("GQL validateBlueprint status = %d (%s), want 200", gw.Code, gw.Body.String())
		}
		var gqlResp struct {
			Data struct {
				ValidateBlueprint struct {
					Valid bool `json:"valid"`
				} `json:"validateBlueprint"`
			} `json:"data"`
			Errors []any `json:"errors"`
		}
		if err := json.Unmarshal(gw.Body.Bytes(), &gqlResp); err != nil {
			t.Fatalf("unmarshal gql response: %v (%s)", err, gw.Body.String())
		}
		if len(gqlResp.Errors) != 0 || !gqlResp.Data.ValidateBlueprint.Valid {
			t.Fatalf("GQL validateBlueprint = %s, want valid=true with no errors", gw.Body.String())
		}
	})

	// MCP validate_bex_yml
	t.Run("MCP", func(t *testing.T) {
		cs := mcpSessionIdentity(t, srv, core.Identity{
			Subject: "identity-1", Method: "oauth2", ClientID: "dcr-client", Human: true,
			CanonicalScopes: core.ScopeRead, AcceptedAudience: bexResource,
		})
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "validate_bex_yml",
			Arguments: map[string]any{"bexYaml": manifest},
		})
		if err != nil {
			t.Fatalf("MCP validate_bex_yml transport: %v", err)
		}
		if res == nil || res.IsError {
			t.Fatalf("MCP validate_bex_yml error: %s", fmtMCP(res))
		}
		if len(res.Content) == 0 {
			t.Fatalf("MCP validate_bex_yml returned empty content")
		}
		tc, ok := res.Content[0].(*mcp.TextContent)
		if !ok {
			t.Fatalf("MCP validate_bex_yml content[0] = %T, want *mcp.TextContent", res.Content[0])
		}
		var mcpResp struct {
			Valid bool `json:"valid"`
		}
		if err := json.Unmarshal([]byte(tc.Text), &mcpResp); err != nil {
			t.Fatalf("unmarshal MCP response: %v (%s)", err, tc.Text)
		}
		if !mcpResp.Valid {
			t.Fatalf("MCP validate_bex_yml valid = false, want true (%s)", tc.Text)
		}
	})

	if n := len(auditOfVerb(sink.events, core.AuditVerbScopeClass)); n != 0 {
		t.Fatalf("allowed blueprint validations must not audit ScopeClass, got %d", n)
	}
}

// The recovery-info read answers on four surfaces: Render's GET recovery, the
// bex-native POST recovery-info alias, the GraphQL query and the MCP tool.
// The verb authorizes with RelCanView and the key gate with KeyPostgresView,
// so every surface must hold a read-scoped token: a Write class on any one of
// them refuses a reader for the same bytes its twins serve (w6/m732 sibling).
func TestRecoveryInfoIsReadOnEverySurface(t *testing.T) {
	for _, op := range []string{
		"REST GET /v1/postgres/{id}/recovery",
		"REST POST /v1/postgres/{id}/recovery-info",
		"GQL Query.databaseRecoveryInfo",
		"MCP get_postgres_recovery_info",
	} {
		if got := gateScopeClass(op); got != core.OpClassRead {
			t.Errorf("%s: scope class = %q, want read", op, got)
		}
	}

	h, _, _ := scopedAPI(t, "identity-1", "dcr-client", "openid "+core.ScopeRead,
		[]string{bexResource}, map[string]bool{"dcr-client": false})
	probes := []struct{ method, path, body string }{
		{http.MethodGet, "/v1/postgres/dpg-nope/recovery", ""},
		{http.MethodPost, "/v1/postgres/dpg-nope/recovery-info", ""},
		{http.MethodPost, "/graphql", `{"query":"{ databaseRecoveryInfo(id:\"dpg-nope\") { enabled } }"}`},
	}
	for _, probe := range probes {
		w := do(t, h, probe.method, probe.path, testToken, probe.body)
		if strings.Contains(w.Body.String(), core.InsufficientScopeCode) {
			t.Errorf("%s %s: read token refused with insufficient_token_scope; want the verb's own answer: %s",
				probe.method, probe.path, w.Body.String())
		}
	}
}

// The SQL console answers on three surfaces that must agree: the REST query
// endpoint, the GraphQL mutation, and the MCP tool all run the same arbitrary
// SQL through postgres.ExecuteQuery, whose read half demands
// can_view_sensitive (bex.sensitive on a scoped OAuth token). The mutation
// used to classify as Write, so a sensitive-scoped reader was refused on
// exactly the GraphQL projection of a read its REST twin served, and a
// write-scoped token slipped past the dispatch gate into the verb (which
// refused it there, after probing resource existence) instead of getting the
// dispatch insufficient_scope its twins answer.
func TestExecuteDatabaseQueryIsSensitiveOnEverySurface(t *testing.T) {
	for _, op := range []string{
		"REST POST /v1/postgres/{id}/query",
		"GQL Mutation.executeDatabaseQuery",
		"MCP query_render_postgres",
	} {
		if got := gateScopeClass(op); got != core.OpClassSensitive {
			t.Errorf("%s: scope class = %q, want sensitive", op, got)
		}
	}

	queryServer := func(t *testing.T, scope string) http.Handler {
		t.Helper()
		sink := &fakeAuditSink{}
		base := &core.Base{
			Client: fakeClient(
				sampleApp("web"),
				conformDatabase("pg-ops"),
				conformDatastoreSecret("pg-ops-app", map[string]string{
					"username": "u", "password": "p", "dbname": "d",
					"uri": "postgresql://u:p@pg-ops-rw.default:5432/d",
				}),
			),
			Namespace: "default",
			Audit:     sink,
		}
		hydra := newClassHydraScoped(t, "identity-1", "dcr-client", "openid "+scope,
			[]string{bexResource}, map[string]bool{"dcr-client": false})
		srv := NewServer(base, Deps{})
		srv.HydraAdminURL = hydra.url
		srv.OAuthResource = bexResource
		srv.OAuthRequireAudience = true
		srv.OAuthPlatformClients = hydra.platformClientIDs
		srv.Postgres.SetQueryExecutorForTest(func(_ context.Context, _, _ string, _ bool) (postgres.QueryResult, error) {
			return postgres.QueryResult{Columns: []string{"one"}, Rows: [][]any{{int64(1)}}, RowCount: 1}, nil
		})
		h, err := srv.Handler()
		if err != nil {
			t.Fatalf("Handler: %v", err)
		}
		return h
	}
	gqlQuery := func() string {
		body, err := json.Marshal(map[string]string{
			"query": `mutation { executeDatabaseQuery(id:"pg-ops", sql:"SELECT 1") { rowCount } }`,
		})
		if err != nil {
			t.Fatalf("marshal gql body: %v", err)
		}
		return string(body)
	}

	// A sensitive-scoped reader runs the same read-only SELECT on both
	// projections and reads rows back from each.
	sensitive := queryServer(t, core.ScopeSensitive)
	if w := do(t, sensitive, http.MethodPost, "/v1/postgres/pg-ops/query", testToken, `{"sql":"SELECT 1"}`); w.Code != http.StatusOK {
		t.Fatalf("sensitive REST query = %d (%s), want 200 with rows", w.Code, w.Body.String())
	} else if !strings.Contains(w.Body.String(), `"rowCount":1`) {
		t.Fatalf("sensitive REST query body = %s, want one row", w.Body.String())
	}
	if w := do(t, sensitive, http.MethodPost, "/graphql", testToken, gqlQuery()); w.Code != http.StatusOK ||
		strings.Contains(w.Body.String(), core.InsufficientScopeCode) {
		t.Fatalf("sensitive GQL query refused: %d %s, want the row the REST twin serves", w.Code, w.Body.String())
	} else if !strings.Contains(w.Body.String(), `"rowCount":1`) {
		t.Fatalf("sensitive GQL query body = %s, want one row", w.Body.String())
	}

	// A write-scoped token holds no sensitive half: both projections refuse
	// at the dispatch gate, naming bex.sensitive without a GraphQL path.
	write := queryServer(t, core.ScopeWrite)
	assertRESTInsufficientScope(t, do(t, write, http.MethodPost, "/v1/postgres/pg-ops/query", testToken, `{"sql":"SELECT 1"}`), core.ScopeSensitive)
	gw := do(t, write, http.MethodPost, "/graphql", testToken, gqlQuery())
	if gw.Code != http.StatusOK {
		t.Fatalf("write GQL query status = %d, want 200 with dispatch errors", gw.Code)
	}
	var gqlErr struct {
		Data   any `json:"data"`
		Errors []struct {
			Path       []any          `json:"path"`
			Extensions map[string]any `json:"extensions"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(gw.Body.Bytes(), &gqlErr); err != nil {
		t.Fatalf("write GQL query body: %v (%s)", err, gw.Body.String())
	}
	if len(gqlErr.Errors) == 0 {
		t.Fatalf("write GQL query must be refused, got %s", gw.Body.String())
	}
	for _, e := range gqlErr.Errors {
		if len(e.Path) != 0 {
			t.Errorf("write GQL query refused past dispatch (path %v); want the gate's answer: %s", e.Path, gw.Body.String())
		}
		if e.Extensions["code"] != core.InsufficientScopeCode || e.Extensions["required"] != core.ScopeSensitive {
			t.Errorf("write GQL query extensions = %v, want insufficient_token_scope requiring bex.sensitive", e.Extensions)
		}
	}
}

// TestSandboxSensitiveScopeMatrixAndScopedAPIKeys pins w33/m1061 across REST,
// GraphQL, and MCP:
//  1. A delegated human OAuth token holding only bex.write (without
//     bex.sensitive) receives 403 insufficient_token_scope naming bex.sensitive
//     (audited as api.ScopeClass) on all 10 sandbox exec, file-transfer,
//     stop-execution, and snapshot-capture operations.
//  2. A delegated human OAuth token holding bex.write + bex.sensitive clears
//     the scope gate on all 10 operations with zero api.ScopeClass denials.
//  3. A Render-scoped API key holding sandboxes:read_write clears the scope
//     and key-permission gates on snapshot capture across REST, GraphQL, and
//     MCP (matching render.com/docs/api-keys and w36/m1044), while still being
//     refused exec, file-transfer, and stop-execution.
//  4. A Render-scoped API key holding sandbox_execution:execute clears the
//     scope and key-permission gates on all 7 exec, file-transfer, and
//     stop-execution operations on non-agent sandboxes across REST, GraphQL,
//     and MCP.
func TestSandboxSensitiveScopeMatrixAndScopedAPIKeys(t *testing.T) {
	newSandboxScopeServer := func(t *testing.T, scope string, grants *grantStore) (http.Handler, *Server, *fakeAuditSink) {
		t.Helper()
		sink := &fakeAuditSink{}
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodGet && r.URL.Path == "/sandboxes" {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte("[]"))
				return
			}
			http.NotFound(w, r)
		}))
		t.Cleanup(upstream.Close)
		records := newConformSandboxStore("tea-default")
		base := &core.Base{
			Client:    fakeClient(sampleApp("web")),
			Namespace: "default",
			Workspace: fakeWorkspace{"identity-1": "tea-default", "key-rw": "tea-default", "key-exec": "tea-default"},
			Authz:     &fakeChecker{allow: true},
			Audit:     sink,
			KeyGrants: grants,
		}
		srv := NewServer(base, Deps{
			SandboxClient:     sandbox.NewClient(upstream.URL),
			SandboxRecords:    records,
			SandboxExecutions: records,
		})
		if scope == "" {
			schema, err := srv.newSchema()
			if err != nil {
				t.Fatalf("newSchema: %v", err)
			}
			srv.schema = schema
			return nil, srv, sink
		}
		hydra := newClassHydraScoped(t, "identity-1", "dcr-client", "openid "+scope,
			[]string{bexResource}, map[string]bool{"dcr-client": false})
		srv.HydraAdminURL = hydra.url
		srv.OAuthResource = bexResource
		srv.OAuthRequireAudience = true
		srv.OAuthPlatformClients = hydra.platformClientIDs
		h, err := srv.Handler()
		if err != nil {
			t.Fatalf("Handler: %v", err)
		}
		return h, srv, sink
	}

	type restCase struct {
		name, path, body string
	}
	restCases := []restCase{
		{"REST exec", "/v1/sandboxes/sbx-00000000000000000000/exec", `{"command":"echo hi"}`},
		{"REST run token", "/v1/sandboxes/sbx-00000000000000000000/runs/stream/token", `{}`},
		{"REST file token", "/v1/sandboxes/sbx-00000000000000000000/files/download/token?path=/etc/hostname", ""},
		{"REST stop exec", "/v1/sandboxes/sbx-00000000000000000000/execs/exe-00000000000000000000/stop", ""},
		{"REST create snapshot", "/v1/sandboxes/sbx-00000000000000000000/snapshots", `{"kind":"filesystem"}`},
	}
	gqlCases := []struct {
		name, query string
	}{
		{"GQL stopSandboxExecution", `{"query":"mutation { stopSandboxExecution(sandboxId:\"sbx-00000000000000000000\", executionId:\"exe-00000000000000000000\") }"}`},
		{"GQL createSandboxSnapshot", `{"query":"mutation { createSandboxSnapshot(sandboxId:\"sbx-00000000000000000000\", kind:\"filesystem\") { id } }"}`},
	}
	mcpCases := []struct {
		name, tool string
		args       map[string]any
	}{
		{"MCP sandbox_exec", "sandbox_exec", map[string]any{"id": "sbx-00000000000000000000", "command": "echo hi"}},
		{"MCP stop_sandbox_execution", "stop_sandbox_execution", map[string]any{"sandboxId": "sbx-00000000000000000000", "executionId": "exe-00000000000000000000"}},
		{"MCP create_sandbox_snapshot", "create_sandbox_snapshot", map[string]any{"sandboxId": "sbx-00000000000000000000", "kind": "filesystem"}},
	}

	// 1. Delegated human OAuth token holding ONLY bex.write -> 403 insufficient_token_scope on all 10.
	t.Run("write-only OAuth refused on all 10", func(t *testing.T) {
		h, srv, sink := newSandboxScopeServer(t, core.ScopeWrite, nil)
		for _, tc := range restCases {
			assertRESTInsufficientScope(t, do(t, h, http.MethodPost, tc.path, testToken, tc.body), core.ScopeSensitive)
		}
		for _, tc := range gqlCases {
			assertGQLInsufficientScope(t, do(t, h, http.MethodPost, "/graphql", testToken, tc.query), core.ScopeSensitive)
		}
		cs := mcpSessionIdentity(t, srv, core.Identity{
			Subject: "identity-1", Method: "oauth2", ClientID: "dcr-client", Human: true,
			CanonicalScopes: core.ScopeWrite, AcceptedAudience: bexResource,
		})
		for _, tc := range mcpCases {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("%s transport: %v", tc.name, err)
			}
			if res == nil || !res.IsError || !strings.Contains(fmtMCP(res), core.InsufficientScopeCode) || !strings.Contains(fmtMCP(res), core.ScopeSensitive) {
				t.Errorf("%s = %s, want %s naming %s", tc.name, fmtMCP(res), core.InsufficientScopeCode, core.ScopeSensitive)
			}
		}
		if got := len(auditOfVerb(sink.events, core.AuditVerbScopeClass)); got != 10 {
			t.Errorf("api.ScopeClass denials = %d, want 10 (one per operation)", got)
		}
	})

	// 2. Delegated human OAuth token holding bex.write + bex.sensitive -> clears scope gate on all 10.
	t.Run("write+sensitive OAuth clears scope gate on all 10", func(t *testing.T) {
		h, srv, sink := newSandboxScopeServer(t, core.ScopeWrite+" "+core.ScopeSensitive, nil)
		for _, tc := range restCases {
			w := do(t, h, http.MethodPost, tc.path, testToken, tc.body)
			if bodyCode(w) == core.InsufficientScopeCode {
				t.Errorf("%s refused for insufficient_token_scope: %d %s", tc.name, w.Code, w.Body.String())
			}
		}
		for _, tc := range gqlCases {
			w := do(t, h, http.MethodPost, "/graphql", testToken, tc.query)
			if strings.Contains(w.Body.String(), core.InsufficientScopeCode) {
				t.Errorf("%s refused for insufficient_token_scope: %s", tc.name, w.Body.String())
			}
		}
		cs := mcpSessionIdentity(t, srv, core.Identity{
			Subject: "identity-1", Method: "oauth2", ClientID: "dcr-client", Human: true,
			CanonicalScopes: core.ScopeWrite + " " + core.ScopeSensitive, AcceptedAudience: bexResource,
		})
		for _, tc := range mcpCases {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
			if err != nil {
				t.Fatalf("%s transport: %v", tc.name, err)
			}
			if strings.Contains(fmtMCP(res), core.InsufficientScopeCode) {
				t.Errorf("%s refused for insufficient_token_scope: %s", tc.name, fmtMCP(res))
			}
		}
		if got := len(auditOfVerb(sink.events, core.AuditVerbScopeClass)); got != 0 {
			t.Errorf("api.ScopeClass denials = %d, want 0", got)
		}
	})

	// 3 & 4. Render-scoped API keys: sandboxes:read_write clears snapshots;
	// sandbox_execution:execute clears exec, file-transfer, and stop-execution.
	t.Run("Render scoped API keys", func(t *testing.T) {
		grants := &grantStore{grants: map[string]core.KeyGrant{
			"key-rw":   grantOf("sandboxes:read_write"),
			"key-exec": grantOf("sandbox_execution:execute"),
		}}
		_, srv, sink := newSandboxScopeServer(t, "", grants)

		rwKey := keyOf("key-rw")
		execKey := keyOf("key-exec")

		// sandboxes:read_write passes CreateSnapshot across REST, GraphQL, and MCP.
		if status, body := restAs(t, srv, rwKey, http.MethodPost, "/v1/sandboxes/sbx-00000000000000000000/snapshots", `{"kind":"filesystem"}`); status == http.StatusForbidden {
			t.Errorf("sandboxes:read_write REST CreateSnapshot = 403 %v, want scope & key-grant pass", body)
		}
		if out := graphqlDo(t, srv, rwKey, `mutation { createSandboxSnapshot(sandboxId: "sbx-00000000000000000000", kind: "filesystem") { id } }`); graphqlCode(out) == core.KeyPermissionDeniedCode || graphqlCode(out) == core.InsufficientScopeCode {
			t.Errorf("sandboxes:read_write GQL createSandboxSnapshot = %v, want scope & key-grant pass", out)
		}
		if res := mcpCall(t, srv, rwKey, "create_sandbox_snapshot", map[string]any{"sandboxId": "sbx-00000000000000000000", "kind": "filesystem"}); strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || strings.Contains(mcpText(res), core.InsufficientScopeCode) {
			t.Errorf("sandboxes:read_write MCP create_sandbox_snapshot = %s, want scope & key-grant pass", mcpText(res))
		}
		// sandboxes:read_write is still refused sandbox execution.
		if status, body := restAs(t, srv, rwKey, http.MethodPost, "/v1/sandboxes/sbx-00000000000000000000/exec", `{"command":"echo hi"}`); !grantRefused(status, body) {
			t.Errorf("sandboxes:read_write REST exec = %d %v, want 403 api_key_permission_denied", status, body)
		}

		// sandbox_execution:execute passes all 7 exec, file-transfer, and stop-execution ops across REST, GraphQL, and MCP.
		for _, tc := range restCases[:4] {
			status, body := restAs(t, srv, execKey, http.MethodPost, tc.path, tc.body)
			if status == http.StatusForbidden {
				t.Errorf("sandbox_execution:execute %s = 403 %v, want scope & key-grant pass", tc.name, body)
			}
		}
		if out := graphqlDo(t, srv, execKey, `mutation { stopSandboxExecution(sandboxId: "sbx-00000000000000000000", executionId: "exe-00000000000000000000") }`); graphqlCode(out) == core.KeyPermissionDeniedCode || graphqlCode(out) == core.InsufficientScopeCode {
			t.Errorf("sandbox_execution:execute GQL stopSandboxExecution = %v, want scope & key-grant pass", out)
		}
		for _, tc := range mcpCases[:2] {
			if res := mcpCall(t, srv, execKey, tc.tool, tc.args); strings.Contains(mcpText(res), core.KeyPermissionDeniedCode) || strings.Contains(mcpText(res), core.InsufficientScopeCode) {
				t.Errorf("sandbox_execution:execute %s = %s, want scope & key-grant pass", tc.name, mcpText(res))
			}
		}
		// Only the intentional sandboxes:read_write -> /exec refusal should have
		// emitted a dispatch-gate denial; all 10 allowed key calls emitted 0.
		if refusals := auditOfVerb(sink.events, core.AuditVerbScopeClass); len(refusals) != 1 || refusals[0].Caller != "key-rw" {
			t.Errorf("dispatch denials = %+v, want only the 1 expected key-rw refusal on exec", refusals)
		}
	})
}

// graphqlTopLevelOps returns GQL Query.x / GQL Mutation.x for each top-level
// field of the selected operation. Parse failures return nil so graphql.Do
// reports the canonical parse error. Introspection meta-fields (__schema) are
// omitted — they are always read-class and not in the table.
func graphqlTopLevelOps(query, operationName string) []string {
	fragments, ops, ok := parseGraphQLDocument(query)
	if !ok {
		return nil
	}
	return graphqlTopLevelOpsFrom(fragments, ops, operationName)
}
