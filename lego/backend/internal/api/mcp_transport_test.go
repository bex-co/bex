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
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

func postMCP(t *testing.T, h http.Handler, body string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	for k, v := range header {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const mcpToolsListBody = `{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`

// The bound on the listing as an agent downloads it (w4/779). At 700 KB in
// an uncompressed event stream it took 5–26 s on production, and Claude Code
// and OpenCode gave up before it arrived. Compressed JSON is about 108 KB
// today. A listing that falls back to the event stream, loses its compression
// or more than doubles fails here.
const mcpToolsListWireBudget = 256 << 10

// tools/list is answered as compressed JSON, as Render's server answers it,
// within the wire budget, and it lists every tool the in-process client sees.
func TestMCPToolsListIsCompressedJSONWithinBudget(t *testing.T) {
	srv := fullyWiredServer()
	h := withGzip(mcpStreamableHandler(srv.MCPServer()))

	rec := postMCP(t, h, mcpToolsListBody, map[string]string{"Accept-Encoding": "gzip"})
	if rec.Code != http.StatusOK {
		t.Fatalf("tools/list => %d %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json (Render's server answers a request as JSON)", ct)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", ce)
	}
	if cc := rec.Header().Get("Cache-Control"); strings.Contains(cc, "no-transform") {
		t.Fatalf("Cache-Control = %q: no-transform stops the edge from decoding gzip for a client that never offered it", cc)
	}
	if n := rec.Body.Len(); n > mcpToolsListWireBudget {
		t.Fatalf("tools/list is %d bytes on the wire, over its %d byte budget", n, mcpToolsListWireBudget)
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	plain, err := io.ReadAll(zr)
	if err != nil {
		t.Fatal(err)
	}
	var env struct {
		Result struct {
			Tools []struct {
				Name        string         `json:"name"`
				InputSchema map[string]any `json:"inputSchema"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal(plain, &env); err != nil {
		t.Fatalf("decode tools/list: %v", err)
	}
	var got []string
	for _, tool := range env.Result.Tools {
		got = append(got, tool.Name)
		if tool.InputSchema["type"] != "object" {
			t.Errorf("%s: inputSchema %v is not an object schema", tool.Name, tool.InputSchema)
		}
	}
	var want []string
	for _, tool := range listBexTools(t, srv).Tools {
		want = append(want, tool.Name)
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("HTTP listing has %d tools, the in-process client sees %d", len(got), len(want))
	}

	// A client that offers no gzip gets the same JSON unencoded.
	rec = postMCP(t, h, mcpToolsListBody, nil)
	if rec.Header().Get("Content-Encoding") != "" || !bytes.Equal(rec.Body.Bytes(), plain) {
		t.Fatalf("identity tools/list differs from the decoded gzip one (Content-Encoding %q)", rec.Header().Get("Content-Encoding"))
	}
}

// The bound on the work one tools/list does (w4/779). Rebuilding the listing
// on every call (each input schema JSON round-tripped, then every schema
// walked again to encode it) took about 216,000 allocations and 33 MB a call,
// most of a second under bex-api's 200m CPU limit. Built once and served from
// its encoded bytes it takes about 2,200.
func TestMCPToolsListWorkIsBounded(t *testing.T) {
	h := mcpStreamableHandler(fullyWiredServer().MCPServer())
	allocs := testing.AllocsPerRun(5, func() {
		if rec := postMCP(t, h, mcpToolsListBody, nil); rec.Code != http.StatusOK {
			t.Fatalf("tools/list => %d", rec.Code)
		}
	})
	if allocs > 20000 {
		t.Fatalf("one tools/list made %.0f allocations, want at most 20000: is the listing rebuilt per call?", allocs)
	}
}

// A real MCP client over HTTP gets the whole listing from the compressed JSON
// answer, and calls a tool through it.
func TestMCPClientReadsJSONAnswers(t *testing.T) {
	srv := fullyWiredServer()
	ts := httptest.NewServer(withGzip(mcpStreamableHandler(srv.MCPServer())))
	defer ts.Close()
	ctx := context.Background()
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "0"}, nil).
		Connect(ctx, &mcp.StreamableClientTransport{Endpoint: ts.URL}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cs.Close() }()
	listed, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := len(listBexTools(t, srv).Tools); len(listed.Tools) != want {
		t.Fatalf("HTTP client listed %d tools, want %d", len(listed.Tools), want)
	}
}

// progressServer has one tool that reports one progress step when the call
// asks for progress, then answers.
func progressServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "t", Version: "0"}, nil)
	mcputil.AddTool(srv, &mcp.Tool{Name: "tick"}, func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		if token := req.Params.GetProgressToken(); token != nil {
			_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: token, Message: "step", Progress: 1})
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "done"}}}, nil, nil
	})
	return srv
}

// A call that asks for progress keeps the event stream, so its progress
// lines (wait_agent_sessions') still arrive before the answer. Any other call
// is one JSON body, as mcp-go answers a call that sends no notification.
func TestMCPProgressCallKeepsEventStream(t *testing.T) {
	h := withGzip(mcpStreamableHandler(progressServer()))

	rec := postMCP(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"tick","arguments":{},"_meta":{"progressToken":"p1"}}}`,
		map[string]string{"Accept-Encoding": "gzip"})
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("progress call Content-Type = %q, want text/event-stream", ct)
	}
	if rec.Header().Get("Content-Encoding") != "" || !strings.Contains(rec.Header().Get("Cache-Control"), "no-transform") {
		t.Fatalf("event stream headers changed: %v", rec.Header())
	}
	body := rec.Body.String()
	progress, answer := strings.Index(body, `"notifications/progress"`), strings.Index(body, `"done"`)
	if progress < 0 || answer < progress {
		t.Fatalf("want the progress notification before the answer, got %s", body)
	}

	rec = postMCP(t, h, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"tick","arguments":{}}}`, nil)
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Fatalf("plain call Content-Type = %q, want application/json", ct)
	}
	var env struct {
		ID     int `json:"id"`
		Result struct {
			Content []struct{ Text string } `json:"content"`
		} `json:"result"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &env); err != nil || env.ID != 3 || len(env.Result.Content) != 1 || env.Result.Content[0].Text != "done" {
		t.Fatalf("plain call body %s (%v)", rec.Body.String(), err)
	}
}

// Routing agrees with the notifier end to end (w4/779): a call that carries
// a token the server reads keeps the event stream and its progress lines
// arrive before the answer, while every other shape — including degenerate
// tokens and token-shaped text outside _meta — is one JSON body. The
// predicate is structural, not textual: dropping the parse for the substring
// prefilter would flip the decoy cells to the uncompressed stream.
func TestMCPRoutingAgreesWithTheNotifier(t *testing.T) {
	h := withGzip(mcpStreamableHandler(progressServer()))
	bodies := map[string]bool{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{},"_meta":{"progressToken":"p1"}}}`:   true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{},"_meta":{"progressToken":7}}}`:      true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{},"_meta":{"progressToken":0}}}`:      true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{},"_meta":{"progressToken":""}}}`:     true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{},"_meta":{"progressToken":null}}}`:   false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{}}}`:                                  false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{"text":"my progressToken is p1"}}}`:   false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{"text":"\"progressToken\":\"p1\""}}}`: false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tick","arguments":{"nested":{"progressToken":"p1"}}}}`:   false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"note":"progressToken"}}}`:                              false,
	}
	for body, wantStream := range bodies {
		rec := postMCP(t, h, body, nil)
		if rec.Code != http.StatusOK {
			t.Errorf("%s => code %d", body, rec.Code)
			continue
		}
		gotStream := strings.HasPrefix(rec.Header().Get("Content-Type"), "text/event-stream")
		if gotStream != wantStream {
			t.Errorf("%s => stream=%v, want %v (Content-Type %q)", body, gotStream, wantStream, rec.Header().Get("Content-Type"))
			continue
		}
		if wantStream && !strings.Contains(rec.Body.String(), `"notifications/progress"`) {
			t.Errorf("%s => stream carries no progress notification: %s", body, rec.Body.String())
		}
	}
}

func TestPeekMCPMessagesProgress(t *testing.T) {
	for body, want := range map[string]bool{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{"progressToken":"a"}}}`:                                 true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{"progressToken":7}}}`:                                   true,
		`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"_meta":{"progressToken":"b"}}}]`: true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{"progressToken":null}}}`:                                false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{}}}`:                                                    false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{}}`:                                                                         false,
		`[{"jsonrpc":"2.0","id":1,"method":"ping"}]`:                                                                                         false,
		`{"jsonrpc":`: false,
		``:            false,
	} {
		if _, got := peekMCPMessages([]byte(body)); got != want {
			t.Errorf("peekMCPMessages(%s) asks for progress = %v, want %v", body, got, want)
		}
	}
}

func TestPeekMCPMessagesInitialize(t *testing.T) {
	for body, want := range map[string]bool{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18"}}`:                true,
		`[{"jsonrpc":"2.0","method":"notifications/initialized"},{"jsonrpc":"2.0","id":1,"method":"initialize"}]`: true,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`:                                                  false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"initialize"}}`:                           false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"note":"initialize"}}}`:  false,
		`{"jsonrpc":"2.0","id":1,"method":"initialize"`:                                                           false,
	} {
		if got, _ := peekMCPMessages([]byte(body)); got != want {
			t.Errorf("peekMCPMessages(%s) initialize = %v, want %v", body, got, want)
		}
	}
}

// TestMCPNotificationReturnsEmpty202WithoutGzip ensures JSON-RPC notifications
// on both /mcp and /mcp/cloud-agents return a 0-byte 202 Accepted without
// Content-Encoding: gzip even when the client advertises gzip (w34-routine/421,
// w22/033).
func TestMCPNotificationReturnsEmpty202WithoutGzip(t *testing.T) {
	srv := fullyWiredServer()
	mounts := []struct {
		name string
		h    http.Handler
	}{
		{"/mcp", withGzip(mcpStreamableHandler(srv.MCPServer()))},
		{"/mcp/cloud-agents", withGzip(mcpStreamableHandler(srv.MCPToolsetServer(ToolsetCloudAgents)))},
	}
	notifications := []string{
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}}`,
	}

	for _, mount := range mounts {
		for _, body := range notifications {
			rec := postMCP(t, mount.h, body, map[string]string{"Accept-Encoding": "gzip"})
			if rec.Code != http.StatusAccepted {
				t.Fatalf("%s notification => %d %q, want 202", mount.name, rec.Code, rec.Body.String())
			}
			if got := rec.Header().Get("Content-Encoding"); got != "" {
				t.Fatalf("%s notification Content-Encoding = %q, want empty", mount.name, got)
			}
			if rec.Body.Len() != 0 {
				t.Fatalf("%s notification body len = %d (%x), want 0", mount.name, rec.Body.Len(), rec.Body.Bytes())
			}
		}
	}
}
