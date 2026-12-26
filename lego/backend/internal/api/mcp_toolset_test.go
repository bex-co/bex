package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func toolsetSession(t *testing.T, srv *Server, name string) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	toolset := srv.MCPToolsetServer(name)
	if toolset == nil {
		t.Fatalf("no toolset %q", name)
	}
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := toolset.Connect(ctx, serverT, nil); err != nil {
		t.Fatal(err)
	}
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).Connect(ctx, clientT, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

// The cloud-agents mount lists exactly its toolset (ADR094 D1/D2), and every
// name in it is a tool /mcp really registers — the narrow endpoint is a filter
// of the one registry, so it cannot name a tool that does not exist.
func TestCloudAgentsToolsetListsExactlyItsTools(t *testing.T) {
	srv := fullyWiredServer()
	full := map[string]bool{}
	for _, tool := range listBexTools(t, srv).Tools {
		full[tool.Name] = true
	}
	listed, err := toolsetSession(t, srv, ToolsetCloudAgents).ListTools(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, tool := range listed.Tools {
		got = append(got, tool.Name)
	}
	sort.Strings(got)
	var want []string
	for name := range mcpToolsets[ToolsetCloudAgents] {
		if !full[name] {
			t.Errorf("toolset names %q, which /mcp does not register", name)
		}
		want = append(want, name)
	}
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("cloud-agents tools = %v, want %v", got, want)
	}
	for _, banned := range []string{"delete_service", "update_env_vars", "archive_agent_session", "attach_agent_session", "update_agent_environment"} {
		for _, name := range got {
			if name == banned {
				t.Errorf("cloud-agents leaks %s", banned)
			}
		}
	}
}

func TestCloudAgentsToolsetRefusesToolsOutsideIt(t *testing.T) {
	srv := fullyWiredServer()
	reg := prometheus.NewRegistry()
	srv.OriginMetrics = NewOriginMetrics(reg)
	cs := toolsetSession(t, srv, ToolsetCloudAgents)

	for _, tc := range []struct {
		name string
		args map[string]any
	}{
		{name: "archive_agent_session", args: map[string]any{"id": "ags-x"}},
		{name: "list_services", args: map[string]any{}},
		{name: "does_not_exist_r4x9b2", args: map[string]any{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: tc.name, Arguments: tc.args})
			if err == nil {
				t.Fatalf("%s on /mcp/cloud-agents succeeded with result %+v, want JSON-RPC -32602 error", tc.name, res)
			}
			var rpcErr *jsonrpc.Error
			if !errors.As(err, &rpcErr) {
				t.Fatalf("%s error type = %T (%v), want *jsonrpc.Error", tc.name, err, err)
			}
			if rpcErr.Code != jsonrpc.CodeInvalidParams {
				t.Fatalf("%s error code = %d, want %d (Invalid params)", tc.name, rpcErr.Code, jsonrpc.CodeInvalidParams)
			}
			// The refusal must name the toolset, not merely be "some tool error": a
			// nonexistent session would fail inside the handler too, so a test that
			// only checks an error would pass even with the toolset filter gone.
			if want := fmt.Sprintf("unknown tool %q on this endpoint", tc.name); rpcErr.Message != want {
				t.Fatalf("%s error message = %q, want %q", tc.name, rpcErr.Message, want)
			}
		})
	}

	// Out-of-toolset calls are rejected before mcpMetricsMiddleware and never
	// count as tool calls or mint metric labels.
	samples := gatherSamples(t, reg)
	if tools := labelValues(samples, "bex_api_mcp_tool_duration_seconds", "tool"); len(tools) != 0 {
		t.Fatalf("unexpected MCP tool metric series for rejected calls: %v", tools)
	}
}

func TestCloudAgentsToolsetWireUnknownToolReturnsInvalidParams(t *testing.T) {
	srv := fullyWiredServer()
	mcpHandler := mcpStreamableHandler(srv.MCPServer, mcpEndpoint{path: "/mcp"})
	cloudAgentsHandler := mcpStreamableHandler(func() *mcp.Server { return srv.MCPToolsetServer(ToolsetCloudAgents) }, mcpEndpoint{path: cloudAgentsMountPath})

	cases := []struct {
		name        string
		path        string
		handler     http.Handler
		tool        string
		wantMessage string
	}{
		// /mcp answers Render's mcp-go sentence (w37/013); the cloud-agents
		// mount below keeps its own.
		{
			name:        "control_mcp_nonexistent",
			path:        "/mcp",
			handler:     mcpHandler,
			tool:        "does_not_exist_r4x9b2",
			wantMessage: `tool 'does_not_exist_r4x9b2' not found: tool not found`,
		},
		{
			name:        "cloud_agents_nonexistent",
			path:        cloudAgentsMountPath,
			handler:     cloudAgentsHandler,
			tool:        "does_not_exist_r4x9b2",
			wantMessage: `unknown tool "does_not_exist_r4x9b2" on this endpoint`,
		},
		{
			name:        "cloud_agents_disallowed_mcp_tool",
			path:        cloudAgentsMountPath,
			handler:     cloudAgentsHandler,
			tool:        "list_services",
			wantMessage: `unknown tool "list_services" on this endpoint`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, tc.tool)
			req := httptest.NewRequest(http.MethodPost, tc.path, strings.NewReader(body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Accept", "application/json, text/event-stream")
			req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
			req.Header.Set(mcpSessionHeader, newMCPSessionID())
			rec := httptest.NewRecorder()
			tc.handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("%s => HTTP %d %s, want 200", tc.path, rec.Code, rec.Body.String())
			}
			var env struct {
				Result json.RawMessage `json:"result"`
				Error  *struct {
					Code    int64  `json:"code"`
					Message string `json:"message"`
				} `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil {
				t.Fatalf("decode JSON-RPC response %q: %v", rec.Body.String(), err)
			}
			if len(env.Result) != 0 {
				t.Fatalf("%s returned result %s, want JSON-RPC error without result", tc.path, string(env.Result))
			}
			if env.Error == nil {
				t.Fatalf("%s returned no error object: %s", tc.path, rec.Body.String())
			}
			if env.Error.Code != jsonrpc.CodeInvalidParams {
				t.Fatalf("%s error.code = %d, want %d (body: %s)", tc.path, env.Error.Code, jsonrpc.CodeInvalidParams, rec.Body.String())
			}
			if env.Error.Message != tc.wantMessage {
				t.Fatalf("%s error.message = %q, want %q", tc.path, env.Error.Message, tc.wantMessage)
			}
		})
	}
}

func TestCloudAgentsMountIsAuthGatedAndDiscoverable(t *testing.T) {
	base := &core.Base{Client: fakeClient(), Namespace: "default"}
	srv := NewServer(base, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.OAuthIssuer, srv.OAuthResource = "https://oauth.example", "https://api.example/mcp"
	h := buildHandler(t, srv)
	if w := do(t, h, http.MethodPost, "/mcp/cloud-agents", "", `{}`); w.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated /mcp/cloud-agents = %d, want 401", w.Code)
	}
	w := do(t, h, http.MethodGet, "/.well-known/oauth-protected-resource/mcp/cloud-agents", "", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"resource":"https://api.example/mcp/cloud-agents"`) {
		t.Fatalf("metadata = %d %s", w.Code, w.Body.String())
	}
}

func TestUnknownToolsetIsNil(t *testing.T) {
	if NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{}).MCPToolsetServer("nope") != nil {
		t.Fatal("unknown toolset built a server")
	}
}
