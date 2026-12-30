package api

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
	"strings"
	"testing"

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

// A tool outside the toolset is refused as Devin's MCP server refuses a tool
// it does not serve (mcpUnknownCloudAgentsTool, w37/082): a result with
// isError, before the tool runs and before mcpMetricsMiddleware counts it.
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
			if err != nil {
				t.Fatalf("%s on /mcp/cloud-agents = %v, want Devin's tool result with isError", tc.name, err)
			}
			// The words name the tool as unknown, not merely "some tool error": a
			// nonexistent session would fail inside the handler too, so a test that
			// only checks isError would pass even with the toolset filter gone.
			want := "Unknown tool: '" + tc.name + "'"
			if text, ok := soleText(res); !res.IsError || !ok || text != want || res.StructuredContent != nil {
				t.Fatalf("%s on /mcp/cloud-agents = %+v, want isError with the text %q alone", tc.name, res, want)
			}
		})
	}

	samples := gatherSamples(t, reg)
	if tools := labelValues(samples, "bex_api_mcp_tool_duration_seconds", "tool"); len(tools) != 0 {
		t.Fatalf("unexpected MCP tool metric series for rejected calls: %v", tools)
	}
}

func soleText(res *mcp.CallToolResult) (string, bool) {
	if len(res.Content) != 1 {
		return "", false
	}
	text, ok := res.Content[0].(*mcp.TextContent)
	if !ok {
		return "", false
	}
	return text.Text, true
}

// devinUnknownTool is what mcp.deepwiki.com, which runs the server
// mcp.devin.ai runs, answered on 2026-12-29 to a tools/call naming each tool
// it does not serve: a result with isError and this text.
var devinUnknownTool = map[string]string{
	"no_such":       `Unknown tool: 'no_such'`,
	"":              `Unknown tool: ''`,
	"list_services": `Unknown tool: 'list_services'`,
	"<x>":           `Unknown tool: '<x>'`,
	"it's":          `Unknown tool: "it's"`,
	`a"b'c`:         `Unknown tool: 'a"b\'c'`,
	"a\nb":          `Unknown tool: 'a\nb'`,
	"a\tb":          `Unknown tool: 'a\tb'`,
	"a\rb":          `Unknown tool: 'a\rb'`,
	"a b":           `Unknown tool: 'a b'`,
	`a\\b`:          `Unknown tool: 'a\\\\b'`,
	"café":          `Unknown tool: 'café'`,
	"a\u0301b":      "Unknown tool: 'a\u0301b'",
	"a😀b":           `Unknown tool: 'a😀b'`,
	"a\x00b":        `Unknown tool: 'a\x00b'`,
	"a\x7fb":        `Unknown tool: 'a\x7fb'`,
	"a\u0085b":      `Unknown tool: 'a\x85b'`,
	"a\u00a0b":      `Unknown tool: 'a\xa0b'`,
	"a\u00adb":      `Unknown tool: 'a\xadb'`,
	"a\u200bb":      `Unknown tool: 'a\u200bb'`,
	"a\u2028b":      `Unknown tool: 'a\u2028b'`,
	"a\ufeffb":      `Unknown tool: 'a\ufeffb'`,
	"A\u3000b":      `Unknown tool: 'A\u3000b'`,
	"a\ue000b":      `Unknown tool: 'a\ue000b'`,
	"a\U000e0001b":  `Unknown tool: 'a\U000e0001b'`,
	"a\U0010ffffb":  `Unknown tool: 'a\U0010ffffb'`,
}

// On the wire, /mcp refuses a tool it does not register in mcp-go's words, as
// Render's server does (w37/013), written by mcp-go's encoder, and
// /mcp/cloud-agents a tool outside its toolset in Devin's (w37/082), written
// as Devin's server writes them, on its event stream (w37/087).
func TestCloudAgentsToolsetWireUnknownTool(t *testing.T) {
	srv := fullyWiredServer()
	mcpHandler := mcpStreamableHandler(srv.MCPServer, mcpEndpoint{path: "/mcp"})
	cloudAgents := mcpStreamableHandler(func() *mcp.Server { return srv.MCPToolsetServer(ToolsetCloudAgents) }, mcpEndpoint{path: cloudAgentsMountPath})
	call := func(h http.Handler, path, name string) string {
		t.Helper()
		params, _ := json.Marshal(map[string]any{"name": name, "arguments": map[string]any{}})
		rec := postMCP(t, h, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":`+string(params)+`}`, nil)
		answer := mcpAnswered(path, rec)
		if answer == "" {
			t.Fatalf("%s tools/call %q => %d %s %s, want one answer", path, name, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
		}
		return answer
	}

	if got, want := call(mcpHandler, "/mcp", "does_not_exist_r4x9b2"), `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"tool 'does_not_exist_r4x9b2' not found: tool not found"}}`; got != want {
		t.Errorf("/mcp an unregistered tool = %q, want mcp-go's %q", got, want)
	}
	for _, tc := range []struct{ name, want string }{
		{"does_not_exist_r4x9b2", `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"Unknown tool: 'does_not_exist_r4x9b2'"}],"isError":true}}`},
		{"<a&b>", `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"Unknown tool: '<a&b>'"}],"isError":true}}`},
	} {
		if got := call(cloudAgents, cloudAgentsMountPath, tc.name); got != tc.want {
			t.Errorf("%s %q = %q, want %q", cloudAgentsMountPath, tc.name, got, tc.want)
		}
	}
	for name, want := range devinUnknownTool {
		var env struct {
			Error  json.RawMessage
			Result *mcp.CallToolResult
		}
		body := call(cloudAgents, cloudAgentsMountPath, name)
		if err := json.Unmarshal([]byte(body), &env); err != nil || env.Error != nil || env.Result == nil {
			t.Errorf("%s %q = %q, want a tool result (%v)", cloudAgentsMountPath, name, body, err)
			continue
		}
		if text, ok := soleText(env.Result); !env.Result.IsError || !ok || text != want {
			t.Errorf("%s %q = %q, want isError with Devin's %q", cloudAgentsMountPath, name, body, want)
		}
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
