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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// TestBoundaryRefusesUnbindableText is w4/519: a GraphQL argument (literal,
// nested input or variable) or a REST query parameter that is not valid UTF-8
// or carries a NUL is refused at the boundary with INVALID_TEXT naming it, so
// no resolver, authorization check or store bind turns it into INTERNAL or
// "authorization service unavailable". Legal text passes untouched.
func TestBoundaryRefusesUnbindableText(t *testing.T) {
	srv := matrixServer(t)
	h, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	gql := func(body string) graphql.Result {
		t.Helper()
		rec := do(t, h, http.MethodPost, "/graphql", testToken, body)
		var result graphql.Result
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil {
			t.Fatalf("status=%d body=%s: %v", rec.Code, rec.Body.String(), err)
		}
		return result
	}
	for name, tc := range map[string]struct{ body, arg string }{
		"literal":         {`{"query":"{ service(id:\"\\u0000\") { id } }"}`, "id"},
		"literal in list": {`{"query":"{ services(name:[\"ok\",\"a\\u0000\"]) { id } }"}`, "name"},
		"variable":        {`{"query":"query($id: String!) { service(id:$id) { id } }","variables":{"id":"x\u0000"}}`, "$id"},
		"nested variable": {`{"query":"query($v: [String]) { services(name:$v) { id } }","variables":{"v":["ok","\u0000"]}}`, "$v"},
		"variable name":   {`{"query":"{ services { id } }","variables":{"bad\u0000key":"ok"}}`, "$bad"},
	} {
		t.Run(name, func(t *testing.T) {
			result := gql(tc.body)
			if len(result.Errors) != 1 || result.Data != nil {
				t.Fatalf("result = %+v, want one error and no data", result)
			}
			e := result.Errors[0]
			if e.Extensions["code"] != core.InvalidTextCode || e.Message != "invalid argument: text must be valid UTF-8 and must not contain NUL" || e.Extensions["name"] != nil {
				t.Fatalf("error = %q %v, want %s naming the kind and not %q", e.Message, e.Extensions, core.InvalidTextCode, tc.arg)
			}
		})
	}
	// Legal text keeps the resolver's own answer.
	for _, e := range gql(`{"query":"{ service(id:\"😀\") { id } }"}`).Errors {
		if e.Extensions["code"] == core.InvalidTextCode {
			t.Fatalf("emoji control refused at the boundary: %q", e.Message)
		}
	}

	// A malformed pair beside the bad one ('%zz', a ';', a trailing '%') must
	// not switch the check off: handlers still read every well-formed pair.
	for _, query := range []string{"name=%00", "name=ok&name=a%00", "name=%FF", "%00=x", "name=%00&%zz", "name=%00&a;b", "name=%FF&x=%"} {
		rec := do(t, h, http.MethodGet, "/v1/services?"+query, testToken, "")
		if rec.Code != http.StatusBadRequest || !strings.Contains(rec.Body.String(), "invalid query parameter") {
			t.Errorf("GET /v1/services?%s = %d %s, want 400 invalid query parameter", query, rec.Code, rec.Body.String())
		}
	}
	if rec := do(t, h, http.MethodGet, "/v1/services?name=%F0%9F%98%80", testToken, ""); rec.Code != http.StatusOK {
		t.Errorf("emoji control = %d %s, want 200", rec.Code, rec.Body.String())
	}
	if rec := do(t, h, http.MethodGet, "/v1/services?name=%00", "", ""); rec.Code != http.StatusUnauthorized {
		t.Errorf("unauthenticated = %d, want 401 ahead of the text check", rec.Code)
	}
}

// w4/519: an MCP tool call with such an argument is refused before the tool,
// its workspace binding or its authorization runs; legal text reaches the tool.
func TestMCPCallRefusesUnbindableText(t *testing.T) {
	reached := false
	next := func(context.Context, string, mcp.Request) (mcp.Result, error) {
		reached = true
		return &mcp.CallToolResult{}, nil
	}
	call := func(args string) mcp.Result {
		t.Helper()
		reached = false
		req := &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "get_service", Arguments: json.RawMessage(args)}}
		res, err := mcpBindCallWorkspace(context.Background(), mcpWorkspaceGate{base: &core.Base{}}, "tools/call", req, next, nil)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	for args, name := range map[string]string{
		`{"serviceId":"\u0000"}`:               "serviceId",
		`{"filter":{"tags":["ok","a\u0000"]}}`: "filter",
		`{"CANARY\u0000":"x"}`:                 "CANARY",
	} {
		res, ok := call(args).(*mcp.CallToolResult)
		if !ok || !res.IsError || reached {
			t.Fatalf("%s: result %+v reached=%v, want a refusal before the tool", args, res, reached)
		}
		raw, _ := json.Marshal(res.Content)
		if !strings.Contains(string(raw), `invalid argument: text must be`) || strings.Contains(string(raw), name) {
			t.Fatalf("%s: content %s, want the kind and not %q", args, raw, name)
		}
	}
	if call(`{"serviceId":"😀"}`); !reached {
		t.Fatal("legal text did not reach the tool")
	}
}

// w2/112: one forbidden request answers the same on REST, GraphQL and MCP. A
// key that may not do what it asks is refused api_key_permission_denied, and the
// refusal is audited, whether or not a string of the request holds a NUL; a key
// that may gets 400 INVALID_TEXT that names the kind and never the caller's own
// key, parameter or variable name.
func TestTextGuardRunsAfterTheKeyGateOnEverySurface(t *testing.T) {
	sink := &lockedAuditSink{}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", KeyGrants: grants, Audit: sink}
	srv := NewServer(base, Deps{})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	readOnly, all := keyOf("key-read-only"), keyOf("key-all")
	grants.set(readOnly.Subject, grantOf("services:read"))
	const canary = "SECRET_CANARY"

	rest := func(id core.Identity, method, path string) (int, string) {
		req := httptest.NewRequest(method, path, strings.NewReader(`{}`)).WithContext(core.WithIdentity(context.Background(), id))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux := srv.restHandler()
		srv.withRESTGates(mux, mux).ServeHTTP(rec, req)
		return rec.Code, rec.Body.String()
	}
	denials := func() int { return len(auditOfVerb(sink.events, core.AuditVerbScopeClass)) }

	for _, path := range []string{"/v1/services?x=%00", "/v1/services?" + canary + "%00=1", "/v1/services?" + canary + "=%FF"} {
		before := denials()
		status, body := rest(readOnly, http.MethodPost, path)
		if status != http.StatusForbidden || !strings.Contains(body, core.KeyPermissionDeniedCode) || denials() != before+1 {
			t.Errorf("REST read-only key POST %s = %d %s, audited %d, want 403 %s and one audited denial", path, status, body, denials()-before, core.KeyPermissionDeniedCode)
		}
	}
	status, body := rest(all, http.MethodGet, "/v1/services?"+canary+"%00=1")
	if status != http.StatusBadRequest || !strings.Contains(body, core.InvalidTextCode) || strings.Contains(body, canary) || strings.Contains(body, `"params"`) {
		t.Errorf("REST all-permissions key = %d %s, want 400 INVALID_TEXT without the parameter name", status, body)
	}

	const mutation = `mutation($id: String!) { deleteService(id: $id) }`
	before := denials()
	out := graphqlDoVars(t, srv, readOnly, mutation, map[string]any{"id": "a\x00b"})
	if graphqlCode(out) != core.KeyPermissionDeniedCode || denials() != before+1 {
		t.Errorf("GraphQL read-only key = %v, audited %d, want %s and one audited denial", out, denials()-before, core.KeyPermissionDeniedCode)
	}
	for name, vars := range map[string]map[string]any{
		"a NUL in a value":         {"id": "a\x00b"},
		"a NUL in a variable name": {"id": "ok", canary + "\x00": "x"},
	} {
		out := graphqlDoVars(t, srv, all, `{ services { id } }`, vars)
		raw, _ := json.Marshal(out)
		if graphqlCode(out) != core.InvalidTextCode || strings.Contains(string(raw), canary) {
			t.Errorf("GraphQL all-permissions key with %s = %s, want INVALID_TEXT without the name", name, raw)
		}
	}

	before = denials()
	res := mcpCall(t, srv, readOnly, "create_web_service", map[string]any{"name": "a\x00b"})
	if !res.IsError || !strings.Contains(mcpText(res), "not granted") || denials() != before+1 {
		t.Errorf("MCP read-only key = %s, audited %d, want a permission refusal and one audited denial", mcpText(res), denials()-before)
	}
	res = mcpCall(t, srv, all, "list_services", map[string]any{canary + "\x00": "x"})
	if !res.IsError || !strings.Contains(mcpText(res), "invalid argument: text must be") || strings.Contains(mcpText(res), canary) {
		t.Errorf("MCP all-permissions key = %s, want INVALID_TEXT without the argument name", mcpText(res))
	}
}
