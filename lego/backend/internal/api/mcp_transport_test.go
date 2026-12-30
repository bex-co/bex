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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// postMCP POSTs body to h in an MCP session of its own, as a client does
// after initialize; header overrides any header, and an empty Mcp-Session-Id
// sends none.
func postMCP(t *testing.T, h http.Handler, body string, header map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, mcpPost(body, header))
	return rec
}

// mcpPost is the request postMCP sends.
func mcpPost(body string, header map[string]string) *http.Request {
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
	req.Header.Set(mcpSessionHeader, newMCPSessionID())
	for k, v := range header {
		req.Header.Set(k, v)
		if v == "" {
			req.Header.Del(k)
		}
	}
	return req
}

// mcpPostTo is mcpPost's request for a client to send to ts.
func mcpPostTo(ts *httptest.Server, body string) *http.Request {
	req := mcpPost(body, nil)
	req.RequestURI, req.URL.Scheme, req.URL.Host = "", "http", ts.Listener.Addr().String()
	req.Host = req.URL.Host
	return req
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
	h := withGzip(mcpStreamableHandler(srv.MCPServer, mcpEndpoint{path: "/mcp"}))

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

// /mcp/cloud-agents answers its listing on Devin's event stream, which no
// layer compresses (w37/087), so the listing itself must fit the wire budget:
// 173,783 bytes for its 41 tools on 2026-12-30, which Claude Code 2.1.358,
// Codex 0.180.0 and OpenCode 1.19.6 read on loopback.
func TestMCPCloudAgentsListingIsWithinBudget(t *testing.T) {
	h := withGzip(fullyWiredServer().mcpToolsetHTTPHandler(ToolsetCloudAgents))
	rec := postMCP(t, h, mcpToolsListBody, map[string]string{"Accept-Encoding": "gzip"})
	message, ok := devinStreamMessage(rec)
	if !ok || rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("tools/list => %d %v %.200q, want Devin's event stream", rec.Code, rec.Header(), rec.Body.String())
	}
	if n := rec.Body.Len(); n > mcpToolsListWireBudget {
		t.Fatalf("tools/list is %d bytes on the wire, over its %d byte budget", n, mcpToolsListWireBudget)
	}
	if names, _ := mcpListedNames([]byte(message)); !slices.Contains(names, "list_agent_sessions") {
		t.Fatalf("tools/list lists %v, want the cloud-agents toolset", names)
	}
}

// The bound on the work one tools/list does (w4/779). Rebuilding the listing
// on every call (each input schema JSON round-tripped, then every schema
// walked again to encode it) took about 216,000 allocations and 33 MB a call,
// most of a second under bex-api's 200m CPU limit. Built once and served from
// its encoded bytes it takes about 2,200.
func TestMCPToolsListWorkIsBounded(t *testing.T) {
	h := mcpStreamableHandler(fullyWiredServer().MCPServer, mcpEndpoint{path: "/mcp"})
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
	ts := httptest.NewServer(withGzip(mcpStreamableHandler(srv.MCPServer, mcpEndpoint{path: "/mcp"})))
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
	srv := mcp.NewServer(&mcp.Implementation{Name: "t", Version: "0"}, &mcp.ServerOptions{SupportedProtocolVersions: mcpProtocolVersions})
	mcputil.AddTool(srv, &mcp.Tool{Name: "tick"}, func(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, any, error) {
		if token := req.Params.GetProgressToken(); token != nil {
			_ = req.Session.NotifyProgress(ctx, &mcp.ProgressNotificationParams{ProgressToken: token, Message: "step", Progress: 1})
		}
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "done"}}}, nil, nil
	})
	return srv
}

// A call that asks for progress keeps the event stream, so its progress
// lines (wait_agent_sessions') still arrive before the answer, under mcp-go's
// headers: no X-Accel-Buffering (w37/047). Any other call is one JSON body, as
// mcp-go answers a call that sends no notification.
func TestMCPProgressCallKeepsEventStream(t *testing.T) {
	h := withGzip(mcpStreamableHandler(sync.OnceValue(progressServer), mcpEndpoint{path: "/mcp"}))

	rec := postMCP(t, h, `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"tick","arguments":{},"_meta":{"progressToken":"p1"}}}`,
		map[string]string{"Accept-Encoding": "gzip"})
	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("progress call Content-Type = %q, want text/event-stream", ct)
	}
	if rec.Header().Get("Content-Encoding") != "" || rec.Header().Get("Cache-Control") != "no-store, no-transform" || rec.Header().Values("X-Accel-Buffering") != nil {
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
	h := withGzip(mcpStreamableHandler(sync.OnceValue(progressServer), mcpEndpoint{path: "/mcp"}))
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

// A call asks for progress as mcp-go reads its params into mcp.Meta: _meta
// in any case, progressToken by its exact name, and a token that is not null.
// Only a tools/call can be answered with progress.
func TestMCPReadsAProgressTokenAsMCPGo(t *testing.T) {
	for body, want := range map[string]bool{
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{"progressToken":"a"}}}`:   true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{"progressToken":7}}}`:     true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_META":{"progressToken":7}}}`:     true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","PARAMS":{"name":"x","_meta":{"progressToken":7}}}`:     true,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{"progressToken":null}}}`:  false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{"PROGRESSTOKEN":7}}}`:     false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","_meta":{}}}`:                      false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"x","arguments":{"progressToken":7}}}`: false,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"_meta":{"progressToken":7}}}`:                false,
	} {
		var message mcpMessage
		if err := json.Unmarshal([]byte(body), &message); err != nil {
			t.Fatal(err)
		}
		if got := readMCPGo(message.Method, []byte(body)).progress; got != want {
			t.Errorf("readMCPGo(%s).progress = %v, want %v", body, got, want)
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
		{"/mcp", withGzip(mcpStreamableHandler(srv.MCPServer, mcpEndpoint{path: "/mcp"}))},
		{"/mcp/cloud-agents", withGzip(mcpStreamableHandler(func() *mcp.Server { return srv.MCPToolsetServer(ToolsetCloudAgents) }, mcpEndpoint{path: cloudAgentsMountPath}))},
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

// An error that carries no JSON-RPC code answers -32603, the code mcp-go
// v1.4.0's handlerError gives a handler's error for Render's server
// (server/handler_errors.go), with the error's own message. go-sdk v1.8.0
// answered 0 (w37/047).
func TestMCPUncodedErrorAnswersInternalError(t *testing.T) {
	srv := progressServer()
	srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
			if method == "tools/call" {
				return nil, errors.New("the store is unreachable")
			}
			return next(ctx, method, req)
		}
	})
	h := mcpStreamableHandler(func() *mcp.Server { return srv }, mcpEndpoint{path: "/mcp"})
	rec := postMCP(t, h, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"tick","arguments":{}}}`, nil)
	want := `{"jsonrpc":"2.0","id":4,"error":{"code":-32603,"message":"the store is unreachable"}}` + "\n"
	if rec.Code != http.StatusOK || rec.Body.String() != want {
		t.Fatalf("uncoded error = %d %q, want 200 %q", rec.Code, rec.Body.String(), want)
	}
}

// A method bex does not serve answers what mcp-go v1.4.0's dispatcher answers
// for Render's server (w34-routine/559): the JSON-RPC error -32601 under HTTP
// 200 with the request's own id, 202 for a message without one, and with no
// session still the 404 that tells the client to initialize. /mcp/cloud-agents
// answers Devin's -32601 "Method not found" instead, the method as data, on
// Devin's event stream, and serves the prompts, resources, logging and
// completion methods Devin's server serves as it does (devinOwnMethods,
// TestMCPDevinAnswers).
func TestMCPUnservedMethodAnswersMCPGosError(t *testing.T) {
	srv := fullyWiredServer()
	for path, h := range map[string]http.Handler{
		"/mcp":               srv.mcpHTTPHandler(),
		cloudAgentsMountPath: srv.mcpToolsetHTTPHandler(ToolsetCloudAgents),
	} {
		for _, c := range []struct{ id, method, message string }{
			{`7`, "no/such", "Method no/such not found"},
			{`"a-1"`, "no/such", "Method no/such not found"},
			{`""`, "roots/list", "Method roots/list not found"},
			{`9007199254740993`, "tools/List", "Method tools/List not found"},
			{`1`, "notifications/initialized", "Method notifications/initialized not found"},
			{`1`, "tasks/get", "tasks not supported"},
			{`1`, "tasks/list", "tasks not supported"},
			{`1`, "tasks/result", "tasks not supported"},
			{`1`, "tasks/cancel", "tasks not supported"},
			{`1`, "logging/setLevel", "logging not supported"},
			{`1`, "prompts/list", "prompts not supported"},
			{`1`, "prompts/get", "prompts not supported"},
			{`1`, "resources/list", "resources not supported"},
			{`1`, "resources/templates/list", "resources not supported"},
			{`1`, "resources/read", "resources not supported"},
			{`1`, "resources/subscribe", "resources not supported"},
			{`1`, "resources/unsubscribe", "resources not supported"},
			{`1`, "completion/complete", "completions not supported"},
			{`1`, "server/discover", `\"server/discover\" requires protocol version 2026-07-28 or later`},
			{`1`, "subscriptions/listen", `\"subscriptions/listen\" requires protocol version 2026-07-28 or later`},
		} {
			if _, own := devinOwnMethods[c.method]; own && path == cloudAgentsMountPath {
				continue
			}
			want := `{"jsonrpc":"2.0","id":` + c.id + `,"error":{"code":-32601,"message":"` + c.message + `"}}`
			if path == cloudAgentsMountPath {
				// Devin's words for a method its server does not serve, the
				// method as data, on its event stream (w37/m1154, w37/087).
				want = `{"jsonrpc":"2.0","id":` + c.id + `,"error":{"code":-32601,"message":"Method not found","data":"` + c.method + `"}}`
			}
			// mcp-go refuses the method before it reads the params, so a
			// request without the ones it needs answers the same. The progress
			// token would otherwise pick the event stream.
			for _, params := range []string{``, `,"params":{"_meta":{"progressToken":"p1"}}`} {
				body := `{"jsonrpc":"2.0","id":` + c.id + `,"method":"` + c.method + `"` + params + `}`
				for _, version := range []string{"2025-06-18", "2024-11-05", ""} {
					rec := postMCP(t, h, body, map[string]string{"Mcp-Protocol-Version": version})
					if got := mcpAnswered(path, rec); got != want {
						t.Errorf("%s %s in %q = %d %s %q, want 200 %q", path, body, version, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String(), want)
					}
				}
				if rec := postMCP(t, h, body, map[string]string{mcpSessionHeader: ""}); rec.Code != http.StatusNotFound || rec.Body.String() != "Invalid session ID\n" {
					t.Errorf("%s %s with no session = %d %q, want mcp-go's 404", path, body, rec.Code, rec.Body.String())
				}
			}
		}
		for _, body := range []string{
			`{"jsonrpc":"2.0","method":"no/such"}`,
			`{"jsonrpc":"2.0","id":null,"method":"notifications/tasks/status"}`,
			`{"jsonrpc":"2.0","method":"tools/list"}`,
		} {
			if rec := postMCP(t, h, body, nil); rec.Code != http.StatusAccepted || rec.Body.Len() != 0 {
				t.Errorf("%s %s = %d %q, want 202 and no body", path, body, rec.Code, rec.Body.String())
			}
			if rec := postMCP(t, h, body, map[string]string{mcpSessionHeader: ""}); rec.Code != http.StatusNotFound || rec.Body.String() != "Invalid session ID\n" {
				t.Errorf("%s %s with no session = %d %q, want mcp-go's 404", path, body, rec.Code, rec.Body.String())
			}
		}
		// What the go-sdk cannot read answers mcp-go's words too
		// (TestMCPUnreadableMessagesAnswerMCPGos).
	}
}

// bex hands the go-sdk only methods it accepts, so a go-sdk upgrade that drops
// one fails here.
func TestMCPServedMethodsAreTheSDKs(t *testing.T) {
	sdk := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return progressServer() },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true})
	refused := func(id, method string) bool {
		// The message has no params: a refusal for that comes after the method
		// is accepted.
		rec := postMCP(t, sdk, `{"jsonrpc":"2.0",`+id+`"method":"`+method+`"}`, nil)
		body := rec.Body.String()
		return strings.HasPrefix(body, "JSON RPC not handled: ") || strings.HasPrefix(body, "invalid request: unexpected id") || strings.HasPrefix(body, "invalid request: missing id")
	}
	for _, method := range mcpRequestMethods {
		if refused(`"id":1,`, method) {
			t.Errorf("the go-sdk refuses %s with an id, so mcpRequestMethods must not name it", method)
		}
	}
	for _, method := range mcpNotificationMethods {
		if refused("", method) {
			t.Errorf("the go-sdk refuses %s without an id, so mcpNotificationMethods must not name it", method)
		}
	}
}

// GET and DELETE answer what mcp-go v1.4.0 answers for Render's server
// (w37/m990): a 2026-07-28 request is refused 405 with Allow: POST and
// mcp-go's sentence, an unknown protocol version 400, and HEAD 200 and any
// other method 404, on /mcp. /mcp/cloud-agents answers Devin's instead
// (TestMCPDevinMethodAnswers).
func TestMCPGetAndDeleteRefusalsAreMCPGos(t *testing.T) {
	srv := fullyWiredServer()
	for path, h := range map[string]http.Handler{"/mcp": srv.mcpHTTPHandler()} {
		send := func(method, version string) *httptest.ResponseRecorder {
			// A refusal answers at once. A GET that opens the listening
			// stream instead is ended by this deadline, so the check below
			// names its 200 rather than the test timing out.
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			req := httptest.NewRequestWithContext(ctx, method, path, nil)
			if version != "" {
				req.Header.Set("Mcp-Protocol-Version", version)
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			return rec
		}
		for _, method := range []string{http.MethodGet, http.MethodDelete} {
			for _, version := range []string{"2026-07-28", "2027-01-01"} {
				rec := send(method, version)
				want := method + " is not supported in protocol version 2026-07-28: server-to-client messages use subscriptions/listen\n"
				if rec.Code != http.StatusMethodNotAllowed || rec.Header().Get("Allow") != http.MethodPost || rec.Body.String() != want {
					t.Errorf("%s %s in %s = %d Allow %q %q, want 405 Allow POST %q", method, path, version, rec.Code, rec.Header().Get("Allow"), rec.Body.String(), want)
				}
			}
			if rec := send(method, "2025-01-01"); rec.Code != http.StatusBadRequest || rec.Body.String() != "Unsupported protocol version: 2025-01-01\n" ||
				rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
				t.Errorf("%s %s in an unknown version = %d %q (%s), want mcp-go's 400", method, path, rec.Code, rec.Body.String(), rec.Header().Get("Content-Type"))
			}
		}
		for _, version := range []string{"", "2025-06-18", "2024-11-05"} {
			if rec := send(http.MethodDelete, version); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
				t.Errorf("DELETE %s in %q = %d %q, want 200 and no body", path, version, rec.Code, rec.Body.String())
			}
		}
		if rec := send(http.MethodHead, ""); rec.Code != http.StatusOK || rec.Body.Len() != 0 {
			t.Errorf("HEAD %s = %d %q, want 200", path, rec.Code, rec.Body.String())
		}
		for _, method := range []string{http.MethodPut, http.MethodPatch, "PROPFIND"} {
			if rec := send(method, ""); rec.Code != http.StatusNotFound || rec.Body.String() != "404 page not found\n" {
				t.Errorf("%s %s = %d %q, want mcp-go's 404", method, path, rec.Code, rec.Body.String())
			}
		}
	}
}

// OPTIONS on an MCP endpoint answers as Render's hosted server does
// (mcp.render.com, 2026-12-27), whatever Origin and preflight headers it
// carries: 401 with an empty body and the endpoint's challenge without a
// credential, as a POST without one, and mcp-go's 404 with one, where
// /mcp/cloud-agents answers Devin's 405 for a method it does not serve
// (w37/091). No answer
// carries an Access-Control-* header, the allowed dashboard origin's included,
// because render-mcp-server configures no CORS (w37/053); the discovery
// documents' answers are TestProtectedResourceMetadataAnswersAsRenders'.
func TestMCPOptionsAnswersAsRendersServer(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.OAuthIssuer, srv.OAuthResource = "https://oauth.bex.co", "https://api.bex.co/mcp"
	srv.CORSOrigin = corsTestOrigin
	h := buildHandler(t, srv)
	challenges := srv.mcpChallenges()
	with := func(header map[string]string, token string) map[string]string {
		out := map[string]string{}
		for k, v := range header {
			out[k] = v
		}
		if token != "" {
			out["Authorization"] = "Bearer " + token
		}
		return out
	}
	noCORS := func(what string, w *httptest.ResponseRecorder) {
		t.Helper()
		for name := range w.Header() {
			if strings.HasPrefix(name, "Access-Control-") {
				t.Errorf("%s: %s = %q, want no CORS header", what, name, w.Header().Get(name))
			}
		}
	}
	preflight := func(origin string) map[string]string {
		return map[string]string{"Origin": origin, "Access-Control-Request-Method": http.MethodPost, "Access-Control-Request-Headers": "authorization, content-type"}
	}
	for _, path := range mcpEndpointPaths {
		for name, header := range map[string]map[string]string{
			"bare":                          nil,
			"preflight from the dashboard":  preflight(corsTestOrigin),
			"preflight from another origin": preflight("https://example.com"),
		} {
			what := "OPTIONS " + path + " " + name
			w := request(h, http.MethodOptions, path, "", with(header, ""))
			if w.Code != http.StatusUnauthorized || w.Body.Len() != 0 || w.Header().Get("Content-Type") != "" {
				t.Errorf("%s without a credential = %d %q (%s), want 401 with no body", what, w.Code, w.Body.String(), w.Header().Get("Content-Type"))
			}
			if got := w.Header().Get("WWW-Authenticate"); got != challenges[path] {
				t.Errorf("%s without a credential: WWW-Authenticate = %q, want %q", what, got, challenges[path])
			}
			noCORS(what+" without a credential", w)

			w = request(h, http.MethodOptions, path, "", with(header, testToken))
			status, answer := http.StatusNotFound, "404 page not found\n"
			if path == cloudAgentsMountPath {
				status, answer = http.StatusMethodNotAllowed, "Method Not Allowed"
			}
			if w.Code != status || w.Body.String() != answer || w.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
				t.Errorf("%s with a credential = %d %q (%s), want %d %q", what, w.Code, w.Body.String(), w.Header().Get("Content-Type"), status, answer)
			}
			noCORS(what+" with a credential", w)
		}
		w := request(h, http.MethodPost, path, "", map[string]string{"Origin": corsTestOrigin, "Content-Type": "application/json"})
		if w.Code != http.StatusUnauthorized || w.Body.Len() != 0 || w.Header().Get("WWW-Authenticate") != challenges[path] {
			t.Errorf("POST %s without a credential = %d %q WWW-Authenticate %q, want Render's 401 with no body", path, w.Code, w.Body.String(), w.Header().Get("WWW-Authenticate"))
		}
		noCORS("POST "+path, w)
	}
	// A 401 elsewhere keeps the API's JSON error.
	if w := do(t, h, http.MethodGet, "/v1/services", "", ""); w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), `"message":"unauthorized"`) {
		t.Errorf("GET /v1/services without a credential = %d %q, want the API's JSON 401", w.Code, w.Body.String())
	}
}

// An MCP answer can carry environment values, keys and query results, so it
// keeps the API's Cache-Control: no-store on both endpoints (w4/522,
// w37/m1144). The JSON body carries no no-transform, which would keep the
// edge from decoding gzip for a client that never offered it (w4/779), with a
// progress token too when no notification comes before the answer, as mcp-go
// answers it (w37/m1153). An event stream keeps no-transform, so no proxy
// holds it back (TestMCPProgressCallKeepsEventStream): /mcp/cloud-agents
// answers every request on one, Devin's, whose no-cache bex answers no-store
// (w37/087).
func TestMCPAnswersAreNoStore(t *testing.T) {
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	h := buildHandler(t, srv)
	for _, path := range mcpEndpointPaths {
		contentType, cacheControl := "application/json", "no-store"
		if path == cloudAgentsMountPath {
			contentType, cacheControl = "text/event-stream", "no-store, no-transform"
		}
		for _, tc := range []struct{ name, meta string }{{"plain", ``}, {"with a progress token", `,"_meta":{"progressToken":"p1"}`}} {
			for _, method := range []string{"tools/list", "tools/call"} {
				params := `{"name":"list_workspaces","arguments":{}` + tc.meta + `}`
				if method == "tools/list" {
					params = `{` + strings.TrimPrefix(tc.meta, ",") + `}`
				}
				req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"`+method+`","params":`+params+`}`))
				req.Header.Set("Authorization", "Bearer "+testToken)
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Accept", "application/json, text/event-stream")
				req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
				req.Header.Set(mcpSessionHeader, newMCPSessionID())
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != contentType || !strings.Contains(rec.Body.String(), `"id":1`) {
					t.Fatalf("%s %s as %s = %d %q %s", path, method, tc.name, rec.Code, rec.Header().Get("Content-Type"), rec.Body.String())
				}
				if got := rec.Header().Values("Cache-Control"); len(got) != 1 || got[0] != cacheControl {
					t.Errorf("%s %s as %s: Cache-Control = %q, want %q", path, method, tc.name, got, cacheControl)
				}
			}
		}
	}
}

// The standalone GET opens Render's listening stream on /mcp through every
// layer in front of it: 200 text/event-stream, flushed at once, and held past
// the request budget and the server's write timeout with nothing sent, until
// the client leaves or bex-api shuts down, which ends it cleanly (w37/m990).
// /mcp/cloud-agents holds none, as Devin's server holds none
// (TestMCPDevinMethodAnswers).
func TestMCPGetHoldsTheListeningStream(t *testing.T) {
	const path = "/mcp"
	goingAway := make(chan struct{})
	srv := NewServer(&core.Base{Client: fakeClient(), Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.OAuthIssuer = "https://auth.example.test"
	srv.OAuthResource = "https://api.example.test"
	srv.MCPGoingAway = goingAway
	srv.requestBudget = 100 * time.Millisecond
	reg := prometheus.NewRegistry()
	metrics := NewOriginMetrics(reg)
	srv.OriginMetrics = metrics
	handler, err := srv.Handler()
	if err != nil {
		t.Fatal(err)
	}
	t.Parallel()
	returned := make(chan struct{}, 2)
	ts := httptest.NewUnstartedServer(metrics.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handler.ServeHTTP(w, r)
		returned <- struct{}{}
	})))
	ts.Config.WriteTimeout = 200 * time.Millisecond
	ts.Start()
	t.Cleanup(ts.Close)

	open := func(ctx context.Context) (*http.Response, chan error) {
		t.Helper()
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, ts.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		req.Header.Set("Accept", "text/event-stream")
		req.Header.Set("Accept-Encoding", "gzip")
		req.Header.Set("Mcp-Protocol-Version", "2025-06-18")
		req.Header.Set(mcpSessionHeader, newMCPSessionID())
		resp, err := ts.Client().Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		if resp.StatusCode != http.StatusOK || resp.Header.Get("Content-Type") != "text/event-stream" ||
			resp.Header.Get("Cache-Control") != "no-store" || resp.Header.Get("Content-Encoding") != "" {
			t.Fatalf("GET %s = %d %v, want 200 text/event-stream, no-store, not compressed", path, resp.StatusCode, resp.Header)
		}
		ended := make(chan error, 1)
		go func() {
			body, err := io.ReadAll(resp.Body)
			if err == nil && len(body) > 0 {
				err = fmt.Errorf("the stream sent %q", body)
			}
			ended <- err
		}()
		return resp, ended
	}

	ctx, leave := context.WithCancel(context.Background())
	defer leave()
	resp, ended := open(ctx)
	defer resp.Body.Close()
	select {
	case err := <-ended:
		t.Fatalf("the stream ended before the client left: %v", err)
	case <-time.After(time.Second):
	}
	leave()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("the handler still holds the stream after the client left")
	}
	if held := srv.mcpListens.Held(); held != 0 {
		t.Fatalf("%d leases held once the client left, want 0", held)
	}

	// Past the write timeout, so its end is written after it.
	resp, ended = open(context.Background())
	defer resp.Body.Close()
	time.Sleep(3 * ts.Config.WriteTimeout)
	close(goingAway)
	select {
	case err := <-ended:
		if err != nil {
			t.Fatalf("shutdown ended the stream with %v, want a clean end", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("shutdown did not end the stream")
	}
	<-returned
	if held := srv.mcpListens.Held(); held != 0 {
		t.Fatalf("%d leases held after shutdown, want 0", held)
	}
}
