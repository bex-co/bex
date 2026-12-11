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
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// unknownOperationCallers are the three kinds of caller w37/003 compares: an
// all-permissions API key (the control), a read-only scoped key and a bex.read
// OAuth token, on one server whose audit sink and key grants the test reads.
func unknownOperationCallers(t *testing.T) (*Server, *fakeAuditSink, []struct {
	name string
	id   core.Identity
}) {
	t.Helper()
	sink := &fakeAuditSink{}
	grants := &grantStore{grants: map[string]core.KeyGrant{}}
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default", KeyGrants: grants, Audit: sink}
	srv := NewServer(base, Deps{})
	schema, err := srv.newSchema()
	if err != nil {
		t.Fatal(err)
	}
	srv.schema = schema
	scoped := keyOf("key-read-only")
	grants.set(scoped.Subject, grantOf("services:read", "deploys:read", "workspaces:read"))
	return srv, sink, []struct {
		name string
		id   core.Identity
	}{
		{"all-permissions key", keyOf("key-all")},
		{"scoped key", scoped},
		{"bex.read token", core.Identity{
			Subject: "identity-1", Method: core.MethodOAuth2, ClientID: "dcr-client", Human: true,
			CanonicalScopes: core.ScopeRead, AcceptedAudience: bexResource,
		}},
	}
}

func graphqlErrorMessages(out map[string]any) []string {
	errs, _ := out["errors"].([]any)
	messages := make([]string, 0, len(errs))
	for _, e := range errs {
		m, _ := e.(map[string]any)
		msg, _ := m["message"].(string)
		messages = append(messages, msg)
	}
	return messages
}

// TestUnknownToolsAndRootFieldsAnswerAsUnknownForEveryCaller pins w37/003: a
// tool the MCP server does not register, and a root field the GraphQL schema
// does not have, answer every caller what they answer an all-permissions key
// (JSON-RPC -32602, "Cannot query field … on type …"), as Render's server and
// schema do, and as REST's unmatched path is a 404 for a scoped key too. A
// scoped key was told to "create a key with All" and a bex.read token that it
// needs bex.write, and each wrote a scope_class denial. The -32602 carries
// Render's sentence, mcp-go's `tool '<name>' not found: tool not found`, not
// the go-sdk's `unknown tool "<name>"` (w37/013).
func TestUnknownToolsAndRootFieldsAnswerAsUnknownForEveryCaller(t *testing.T) {
	srv, sink, callers := unknownOperationCallers(t)
	ctx := context.Background()

	for _, c := range callers {
		t.Run(c.name, func(t *testing.T) {
			cs := mcpSessionIdentity(t, srv, c.id)
			for _, args := range []map[string]any{
				{},
				// A workspace the caller cannot reach must not mask it either.
				{"workspaceId": "tea-not-a-member"},
			} {
				res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "nonexistent_tool_probe", Arguments: args})
				var rpcErr *jsonrpc.Error
				if !errors.As(err, &rpcErr) || rpcErr.Code != jsonrpc.CodeInvalidParams || rpcErr.Message != `tool 'nonexistent_tool_probe' not found: tool not found` {
					t.Errorf("MCP nonexistent_tool_probe %v = %v, %s; want JSON-RPC -32602 tool 'nonexistent_tool_probe' not found: tool not found", args, err, fmtMCP(res))
				}
			}

			for doc, want := range map[string]string{
				`{ nonexistentFieldProbe }`:                                            `Cannot query field "nonexistentFieldProbe" on type "Query".`,
				`mutation { nonexistentMutationProbe }`:                                `Cannot query field "nonexistentMutationProbe" on type "Mutation".`,
				`query { ...Probe } fragment Probe on Query { nonexistentFieldProbe }`: `Cannot query field "nonexistentFieldProbe" on type "Query".`,
				// A secret selected under a field that does not exist reveals nothing.
				`{ nonexistentFieldProbe { envVar(key: "K") { value } } }`: `Cannot query field "nonexistentFieldProbe" on type "Query".`,
			} {
				out := graphqlDo(t, srv, c.id, doc)
				if got := graphqlErrorMessages(out); !slices.Equal(got, []string{want}) || graphqlCode(out) != "" {
					t.Errorf("GraphQL %s = %v, want only %q", doc, out, want)
				}
			}
		})
	}
	if n := len(auditOfVerb(sink.events, core.AuditVerbScopeClass)); n != 0 {
		t.Fatalf("unknown tools and fields wrote %d scope_class denials, want 0: %+v", n, sink.events)
	}
}

// TestRealToolsAndRootFieldsStayGatedBesideUnknownOnes is the other half of
// w37/003: only names the server lacks skip the gate. A registered tool or
// declared root field the caller may not use is refused as before, naming
// what it needs, and an unknown field in the same document does not carry it
// past the gate.
func TestRealToolsAndRootFieldsStayGatedBesideUnknownOnes(t *testing.T) {
	srv, sink, callers := unknownOperationCallers(t)
	scoped, token := callers[1].id, callers[2].id
	refused := func(t *testing.T, surface, got, code, needs string) {
		t.Helper()
		if !strings.Contains(got, code) || !strings.Contains(got, needs) {
			t.Errorf("%s = %s, want %s naming %q", surface, got, code, needs)
		}
	}

	for tool, needs := range map[string]string{
		"list_api_keys":  "create a key with All",
		"delete_service": "Create, update, and delete services",
	} {
		args := map[string]any{"serviceId": "web"}
		if tool == "list_api_keys" {
			args = map[string]any{}
		}
		res := mcpCall(t, srv, scoped, tool, args)
		if !res.IsError {
			t.Errorf("scoped key ran MCP %s: %s", tool, fmtMCP(res))
		}
		refused(t, "scoped key MCP "+tool, mcpText(res), core.KeyPermissionDeniedCode, needs)
	}
	res := mcpCall(t, srv, token, "suspend_service", map[string]any{"serviceId": "web"})
	if !res.IsError {
		t.Errorf("bex.read token ran MCP suspend_service: %s", fmtMCP(res))
	}
	refused(t, "bex.read token MCP suspend_service", mcpText(res), core.InsufficientScopeCode, core.ScopeWrite)

	for _, tc := range []struct {
		id         core.Identity
		doc, code  string
		wantNeeded []string
	}{
		{scoped, `{ nonexistentFieldProbe apiKeys { id } }`, core.KeyPermissionDeniedCode, []string{string(core.KeyNoGrant)}},
		{scoped, `mutation { nonexistentMutationProbe deleteService(id: "web") }`, core.KeyPermissionDeniedCode, []string{string(core.KeyServicesManage)}},
		{scoped, `{ nonexistentFieldProbe service(id: "web") { envVar(key: "K") { value } } }`, core.KeyPermissionDeniedCode, []string{string(core.KeyServicesEnv)}},
		{token, `mutation { nonexistentMutationProbe suspendService(id: "web") { id } }`, core.InsufficientScopeCode, nil},
		{token, `{ nonexistentFieldProbe service(id: "web") { envVar(key: "K") { value } } }`, core.InsufficientScopeCode, nil},
	} {
		out := graphqlDo(t, srv, tc.id, tc.doc)
		if graphqlCode(out) != tc.code {
			t.Errorf("GraphQL %s as %s = %v, want %s", tc.doc, tc.id.Subject, out, tc.code)
		}
		if tc.wantNeeded != nil && !slices.Equal(graphqlRequiredGrants(out), tc.wantNeeded) {
			t.Errorf("GraphQL %s required = %v, want %v", tc.doc, graphqlRequiredGrants(out), tc.wantNeeded)
		}
	}
	if n := len(auditOfVerb(sink.events, core.AuditVerbScopeClass)); n != 8 {
		t.Fatalf("refusals of real tools and fields wrote %d scope_class denials, want 8", n)
	}
}

// TestMCPToolRegistryReadsEveryPageOnceAndFailsClosed pins the registry the
// gate reads: every page of the server's listing, read once, and a listing it
// cannot read counts every name as registered, so the call meets the gate.
func TestMCPToolRegistryReadsEveryPageOnceAndFailsClosed(t *testing.T) {
	ctx := context.Background()
	session := &mcp.ServerSession{}
	call := func(name string) *mcp.CallToolRequest {
		return &mcp.CallToolRequest{Session: session, Params: &mcp.CallToolParamsRaw{Name: name}}
	}
	pages := map[string]*mcp.ListToolsResult{
		"":       {Tools: []*mcp.Tool{{Name: "list_services"}}, NextCursor: "page-2"},
		"page-2": {Tools: []*mcp.Tool{{Name: "delete_service"}}},
	}
	reads := 0
	registry := &mcpToolRegistry{list: func(_ context.Context, method string, req mcp.Request) (mcp.Result, error) {
		reads++
		if method != "tools/list" {
			t.Fatalf("registry called %s, want tools/list", method)
		}
		return pages[req.(*mcp.ListToolsRequest).Params.Cursor], nil
	}}
	for name, want := range map[string]bool{"list_services": true, "delete_service": true, "nonexistent_tool_probe": false} {
		if got := registry.registered(ctx, call(name)); got != want {
			t.Errorf("registered(%s) = %v, want %v", name, got, want)
		}
	}
	if reads != 2 {
		t.Errorf("registry listed %d pages, want the 2 pages read once", reads)
	}

	failing := &mcpToolRegistry{list: func(context.Context, string, mcp.Request) (mcp.Result, error) {
		return nil, errors.New("listing unavailable")
	}}
	if !failing.registered(ctx, call("nonexistent_tool_probe")) {
		t.Error("a listing that failed must count every name as registered")
	}
	var none *mcpToolRegistry
	if !none.registered(ctx, call("nonexistent_tool_probe")) || !registry.registered(ctx, &mcp.CallToolRequest{Params: &mcp.CallToolParamsRaw{Name: "nonexistent_tool_probe"}}) {
		t.Error("a gate without a registry, or a call without a session, must count every name as registered")
	}
}
