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
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// panicValue is what the handlers below panic with: text a client must never
// read, standing in for the customer data a real panic value can carry.
const panicValue = "panic-value-for-the-log-only"

// panicsBySurface reads bex_api_panics_total. The counter belongs to the
// process, so a test compares two readings.
func panicsBySurface(t *testing.T, reg *prometheus.Registry) map[string]float64 {
	t.Helper()
	counts := map[string]float64{}
	for _, surface := range []string{surfaceREST, surfaceGraphQL, surfaceMCP, surfaceAuth, surfaceInternal} {
		counts[surface] = counterValue(t, reg, "bex_api_panics_total", map[string]string{"surface": surface})
	}
	return counts
}

// expectPanics fails unless exactly want panics were counted since before, on
// surface alone.
func expectPanics(t *testing.T, reg *prometheus.Registry, before map[string]float64, surface string, want float64) {
	t.Helper()
	for s, count := range panicsBySurface(t, reg) {
		expected := 0.0
		if s == surface {
			expected = want
		}
		if got := count - before[s]; got != expected {
			t.Errorf("bex_api_panics_total{surface=%q} rose by %v, want %v", s, got, expected)
		}
	}
}

// listAppsPanics is the frame a logged stack must name.
func listAppsPanics(context.Context, client.WithWatch, client.ObjectList, ...client.ListOption) error {
	panic(panicValue)
}

// TestAPanicIsCountedOnEverySurface drives one crashing dependency through the
// stack cmd/api serves (w36/016): whichever surface reaches it, the caller
// reads the generic internal error, the panic is counted once on that surface,
// and the log names the function that panicked.
func TestAPanicIsCountedOnEverySurface(t *testing.T) {
	base := &core.Base{
		Client:    interceptor.NewClient(fakeClient(sampleApp("web")).(client.WithWatch), interceptor.Funcs{List: listAppsPanics}),
		Namespace: "default",
	}
	h, reg, srv := meteredServer(t, base, Deps{})
	session := mcpSession(t, srv)

	for _, tc := range []struct {
		surface string
		call    func(t *testing.T) string // returns what the client read
	}{
		{surfaceREST, func(t *testing.T) string {
			w := do(t, h, http.MethodGet, "/v1/services", testToken, "")
			if _, message := decodeErrBody(t, w); w.Code != http.StatusInternalServerError || message != "internal error" {
				t.Errorf("answered %d %q, want a JSON 500 internal error", w.Code, w.Body)
			}
			return w.Body.String()
		}},
		{surfaceGraphQL, func(t *testing.T) string {
			w := do(t, h, http.MethodPost, "/graphql", testToken, `{"query":"{ services { id } }"}`)
			var body struct {
				Errors []struct {
					Message    string
					Extensions map[string]any
				}
			}
			if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK || len(body.Errors) != 1 ||
				body.Errors[0].Message != "internal error" || body.Errors[0].Extensions["code"] != core.CodeInternal {
				t.Errorf("answered %d %q, want one %s field error", w.Code, w.Body, core.CodeInternal)
			}
			return w.Body.String()
		}},
		{surfaceMCP, func(t *testing.T) string {
			res, err := session.CallTool(t.Context(), &mcp.CallToolParams{Name: "list_services"})
			if err != nil {
				t.Fatal(err)
			}
			text := res.Content[0].(*mcp.TextContent).Text
			if !res.IsError || text != "internal error" {
				t.Errorf("answered isError=%v %q, want an internal error result", res.IsError, text)
			}
			return text
		}},
	} {
		t.Run(tc.surface, func(t *testing.T) {
			logged := captureLog(t)
			before := panicsBySurface(t, reg)
			if answer := tc.call(t); strings.Contains(answer, panicValue) {
				t.Errorf("the client read the panic value: %q", answer)
			}
			expectPanics(t, reg, before, tc.surface, 1)
			if text := logged.String(); strings.Count(text, panicValue) != 1 || !strings.Contains(text, "listAppsPanics") {
				t.Errorf("want the panic logged once, with the stack that names listAppsPanics; logged:\n%s", text)
			}
		})
	}

	const requests = "bex_api_http_requests_total"
	if got := counterValue(t, reg, requests, map[string]string{"surface": surfaceREST, "route": "GET /v1/services", "status": "500"}); got != 1 {
		t.Errorf("%s counted %v 500s of GET /v1/services, want 1", requests, got)
	}
}

// TestAPanickingHandlerIsSettled: what the client reads and what is counted
// when a handler panics, by how much of its answer had left (w36/016). The
// in-flight gauge returns to 0 in every case.
func TestAPanickingHandlerIsSettled(t *testing.T) {
	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		answers bool    // the client reads the JSON 500; otherwise its connection is cut
		counted float64 // panics and 500s counted
	}{
		{"before writing", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "4096")
			w.Header().Set("Content-Encoding", "br")
			w.Header().Set("Cache-Control", "public, max-age=3600")
			panic(panicValue)
		}, true, 1},
		{"after an informational status", func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusEarlyHints)
			panic(panicValue)
		}, true, 1},
		{"after part of the body", func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, `{"items":[`)
			panic(panicValue)
		}, false, 1},
		{"after a flush", func(w http.ResponseWriter, _ *http.Request) {
			w.(http.Flusher).Flush()
			panic(panicValue)
		}, false, 1},
		{"aborting on purpose", func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) }, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			captureLog(t)
			reg := prometheus.NewRegistry()
			metrics := NewOriginMetrics(reg)
			root := http.NewServeMux()
			root.HandleFunc("GET /v1/boom", tc.handler)
			srv := &Server{CORSOrigin: corsTestOrigin}
			// The wrappers every product route runs under, gzip and CORS included.
			server := httptest.NewServer(metrics.Middleware(srv.wrapMuxes(serverMuxes{root: root, rest: http.NewServeMux()})))
			defer server.Close()
			before := panicsBySurface(t, reg)

			req, err := http.NewRequest(http.MethodGet, server.URL+"/v1/boom", nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Origin", corsTestOrigin)
			resp, err := server.Client().Do(req)
			var body []byte
			if err == nil {
				body, err = io.ReadAll(resp.Body)
				_ = resp.Body.Close()
			}
			switch {
			case !tc.answers:
				if err == nil {
					t.Errorf("the client read a whole answer, %d %q, want a cut connection", resp.StatusCode, body)
				}
			case err != nil:
				t.Errorf("the client read no answer: %v", err)
			default:
				var parsed map[string]any
				if err := json.Unmarshal(body, &parsed); err != nil || resp.StatusCode != http.StatusInternalServerError || parsed["message"] != "internal error" {
					t.Errorf("answered %d %q, want a JSON 500 internal error", resp.StatusCode, body)
				}
				for name, want := range map[string]string{
					"Content-Type": "application/json", "Cache-Control": "no-store", "Content-Encoding": "",
					"Access-Control-Allow-Origin": corsTestOrigin, // a browser can read it
				} {
					if got := resp.Header.Get(name); got != want {
						t.Errorf("%s = %q, want %q", name, got, want)
					}
				}
			}

			expectPanics(t, reg, before, surfaceREST, tc.counted)
			route := map[string]string{"surface": surfaceREST, "route": "GET /v1/boom"}
			if tc.counted == 0 {
				if hasSample(gatherSamples(t, reg), "bex_api_http_requests_total", route) {
					t.Error("an aborted request was counted")
				}
			} else {
				route["status"] = "500"
				if got := counterValue(t, reg, "bex_api_http_requests_total", route); got != tc.counted {
					t.Errorf("counted %v 500s, want %v", got, tc.counted)
				}
			}
			if scrape := scrapeText(t, reg); !strings.Contains(scrape, `bex_api_http_in_flight_requests{surface="rest"} 0`) {
				t.Errorf("the in-flight gauge did not return to 0:\n%s", scrape)
			}
		})
	}
}

// panicOnceMCPSessions panics on its first read, inside the workspace gate.
type panicOnceMCPSessions struct {
	MCPSessionStore
	panicked bool
}

func (s *panicOnceMCPSessions) MCPSessionWorkspace(ctx context.Context, sessionID, subject string, now time.Time) (string, error) {
	if !s.panicked {
		s.panicked = true
		panic(panicValue)
	}
	return s.MCPSessionStore.MCPSessionWorkspace(ctx, sessionID, subject, now)
}

const mcpListServicesBody = `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_services","arguments":{}}}`

// TestAPanicInAnMCPMiddlewareIsAnswered drives a crashing dependency of the
// middleware around the tools through the stack cmd/api serves (w36/029). The
// SDK runs it on a goroutine net/http's recovery does not cover, so the
// process, this test's included, outlives it only if bex recovers it there.
func TestAPanicInAnMCPMiddlewareIsAnswered(t *testing.T) {
	logged := captureLog(t)
	base := &core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}
	h, reg, _ := meteredServer(t, base, Deps{MCPSessions: &panicOnceMCPSessions{MCPSessionStore: newMemMCPSessions()}})
	call := func() *mcp.CallToolResult {
		t.Helper()
		w := postMCP(t, h, mcpListServicesBody, map[string]string{"Authorization": "Bearer " + testToken})
		var body struct{ Result mcp.CallToolResult }
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil || w.Code != http.StatusOK || len(body.Result.Content) == 0 {
			t.Fatalf("answered %d %q, want a tool result", w.Code, w.Body)
		}
		return &body.Result
	}

	before := panicsBySurface(t, reg)
	if res := call(); !res.IsError || mcpText(res) != "internal error" {
		t.Errorf("answered isError=%v %q, want the error result a tool's panic answers", res.IsError, mcpText(res))
	}
	expectPanics(t, reg, before, surfaceMCP, 1)
	if text := logged.String(); strings.Count(text, panicValue) != 1 || !strings.Contains(text, "mcp list_services: ") || !strings.Contains(text, "panicOnceMCPSessions") {
		t.Errorf("want the panic logged once, with its tool and the stack that names panicOnceMCPSessions; logged:\n%s", text)
	}
	if !hasSample(gatherSamples(t, reg), "bex_api_mcp_tool_duration_seconds", map[string]string{"tool": "list_services", "outcome": mcpOutcomeError}) {
		t.Error("the call is missing from the tool metric's errors")
	}

	if res := call(); res.IsError || !strings.Contains(mcpText(res), `"web"`) {
		t.Errorf("the next call answered isError=%v %q, want the services", res.IsError, mcpText(res))
	}
	expectPanics(t, reg, before, surfaceMCP, 1)
}

// panicsEncoding is a tool output that panics as the SDK encodes it, after the
// tool's handler has returned.
type panicsEncoding struct{}

func (panicsEncoding) MarshalJSON() ([]byte, error) { panic(panicValue) }

// TestMCPRecoverPanicsAnswersByRequest: what the caller reads by the kind of
// request that panicked, and what names it in the log. The same connection
// serves the next request each time (w36/029).
func TestMCPRecoverPanicsAnswersByRequest(t *testing.T) {
	callTool := func(name string) func(*mcp.Client, *mcp.ClientSession) error {
		return func(_ *mcp.Client, cs *mcp.ClientSession) error {
			res, err := cs.CallTool(t.Context(), &mcp.CallToolParams{Name: name})
			if err != nil {
				return err
			}
			if !res.IsError {
				return errors.New("a success")
			}
			return errors.New(mcpText(res))
		}
	}
	for _, tc := range []struct {
		name    string
		panicOn string // the method a middleware panics on; none leaves the SDK's encoding of the tool's output to
		send    func(*mcp.Client, *mcp.ClientSession) error
		answer  string // in the error the client reads
		logged  string
	}{
		{"a tool call in a middleware", "tools/call", callTool("get_service"), "internal error", "mcp get_service: "},
		{"a call of a tool the caller made up", "tools/call", callTool("made_up"), "internal error", "mcp tools/call: "},
		{"a tool call in the SDK", "", callTool("get_service"), "internal error", "mcp get_service: "},
		{"a listing", "tools/list", func(_ *mcp.Client, cs *mcp.ClientSession) error {
			_, err := cs.ListTools(t.Context(), nil)
			var rpc *jsonrpc.Error
			if errors.As(err, &rpc) && rpc.Code != jsonrpc.CodeInternalError {
				t.Errorf("answered code %d, want %d", rpc.Code, jsonrpc.CodeInternalError)
			}
			return err
		}, "internal error", "mcp tools/list: "},
		{"a notification", "notifications/roots/list_changed", func(c *mcp.Client, _ *mcp.ClientSession) error {
			c.AddRoots(&mcp.Root{URI: "file:///"})
			return nil
		}, "", "mcp notifications/roots/list_changed: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logged := captureLog(t)
			reg := prometheus.NewRegistry()
			NewOriginMetrics(reg)
			// bex-api's protocol versions: go-sdk v1.9.0's client refuses a ping
			// on a session it negotiated at 2026-07-28 without sending it.
			srv := mcp.NewServer(&mcp.Implementation{Name: "test", Version: "0"}, &mcp.ServerOptions{SupportedProtocolVersions: mcpProtocolVersions})
			mcputil.AddTool(srv, &mcp.Tool{Name: "get_service"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
				return nil, panicsEncoding{}, nil
			})
			srv.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
				return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
					if method == tc.panicOn {
						panic(panicValue)
					}
					return next(ctx, method, req)
				}
			})
			srv.AddReceivingMiddleware(mcpRecoverPanics)
			serverT, clientT := mcp.NewInMemoryTransports()
			if _, err := srv.Connect(t.Context(), serverT, nil); err != nil {
				t.Fatal(err)
			}
			client := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "0"}, nil)
			cs, err := client.Connect(t.Context(), clientT, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = cs.Close() }()

			before := panicsBySurface(t, reg)
			err = tc.send(client, cs)
			if tc.answer == "" && err != nil || tc.answer != "" && (err == nil || !strings.Contains(err.Error(), tc.answer) || strings.Contains(err.Error(), panicValue)) {
				t.Errorf("answered %v, want %q", err, tc.answer)
			}
			// The connection handles a notification before a later request.
			if err := cs.Ping(t.Context(), nil); err != nil {
				t.Errorf("the next request: %v", err)
			}
			expectPanics(t, reg, before, surfaceMCP, 1)
			if text := logged.String(); strings.Count(text, panicValue) != 1 || !strings.Contains(text, "bex-api: panic: "+tc.logged) || strings.Contains(text, "made_up") {
				t.Errorf("want the panic logged once as %q; logged:\n%s", tc.logged, text)
			}
		})
	}
}

// crashingWriter panics once: at the status, write or flush after the first
// healthy ones.
type crashingWriter struct {
	http.ResponseWriter
	at      string
	healthy int
}

func (w *crashingWriter) step(step string) {
	if step != w.at {
		return
	}
	w.healthy--
	if w.healthy == -1 {
		panic(panicValue)
	}
}

func (w *crashingWriter) WriteHeader(code int) {
	w.step("status")
	w.ResponseWriter.WriteHeader(code)
}

func (w *crashingWriter) Write(b []byte) (int, error) {
	w.step("write")
	return w.ResponseWriter.Write(b)
}

func (w *crashingWriter) Flush() {
	w.step("flush")
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// TestAPanicWritingAnMCPAnswerIsSettled: the SDK writes an answer on its own
// goroutine, past every middleware, and a panic there is counted and answered
// as any HTTP handler's is, by how much of the answer had left (w36/029).
func TestAPanicWritingAnMCPAnswerIsSettled(t *testing.T) {
	const tick = `{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"tick","arguments":{}`
	for _, tc := range []struct {
		name    string
		writer  crashingWriter
		version string
		body    string
		answers bool // the client reads the JSON 500; otherwise its connection is cut
	}{
		{"a JSON answer", crashingWriter{at: "write"}, "2025-06-18", tick + `}}`, true},
		{"the status of a refusal", crashingWriter{at: "status"}, mcpSessionlessProtocol,
			`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{"_meta":{"io.modelcontextprotocol/protocolVersion":"` + mcpSessionlessProtocol + `","io.modelcontextprotocol/clientCapabilities":{}}}}`, true},
		{"the first event of a stream", crashingWriter{at: "write"}, "2025-06-18", tick + `,"_meta":{"progressToken":"p"}}}`, true},
		{"its flush", crashingWriter{at: "flush"}, "2025-06-18", tick + `,"_meta":{"progressToken":"p"}}}`, false},
		{"a later event", crashingWriter{at: "write", healthy: 1}, "2025-06-18", tick + `,"_meta":{"progressToken":"p"}}}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logged := captureLog(t)
			reg := prometheus.NewRegistry()
			mcpHandler := mcpStreamableHandler(sync.OnceValue(progressServer), mcpEndpoint{path: "/mcp"})
			const crash = "Crash" // the header of a request whose answer crashes
			server := httptest.NewServer(NewOriginMetrics(reg).Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get(crash) != "" {
					writer := tc.writer
					writer.ResponseWriter = w
					w = &writer
				}
				mcpHandler.ServeHTTP(w, r)
			})))
			defer server.Close()
			post := func(crashes, version, body string) (int, string, error) {
				req, err := http.NewRequest(http.MethodPost, server.URL+"/mcp", strings.NewReader(body))
				if err != nil {
					t.Fatal(err)
				}
				req.Header.Set(crash, crashes)
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Accept", "application/json, text/event-stream")
				req.Header.Set("Mcp-Protocol-Version", version)
				req.Header.Set("Mcp-Method", "tools/list") // the sessionless protocol's
				req.Header.Set(mcpSessionHeader, newMCPSessionID())
				resp, err := server.Client().Do(req)
				if err != nil {
					return 0, "", err
				}
				defer func() { _ = resp.Body.Close() }()
				answer, err := io.ReadAll(resp.Body)
				return resp.StatusCode, string(answer), err
			}

			before := panicsBySurface(t, reg)
			code, answer, err := post("yes", tc.version, tc.body)
			switch {
			case strings.Contains(answer, panicValue):
				t.Errorf("the client read the panic value: %q", answer)
			case !tc.answers && err == nil:
				t.Errorf("the client read a whole answer, %d %q, want a cut connection", code, answer)
			case tc.answers && (err != nil || code != http.StatusInternalServerError || !strings.Contains(answer, `"message":"internal error"`)):
				t.Errorf("answered %d %q %v, want a JSON 500 internal error", code, answer, err)
			}
			expectPanics(t, reg, before, surfaceMCP, 1)
			if text := logged.String(); strings.Count(text, panicValue) != 1 || !strings.Contains(text, "crashingWriter") {
				t.Errorf("want the panic logged once, with the stack that names crashingWriter; logged:\n%s", text)
			}

			if code, answer, err := post("", "2025-06-18", tick+`}}`); err != nil || code != http.StatusOK || !strings.Contains(answer, "done") {
				t.Errorf("the next request answered %d %q %v", code, answer, err)
			}
		})
	}
}

// FuzzMCPMessage: no message a caller can send panics. In a middleware or a
// tool that would be counted; where the SDK decodes a message and encodes its
// answer, outside every middleware, nothing can recover it and it would end
// this process (w36/029). `go test` runs the seeds, so an SDK upgrade does too.
func FuzzMCPMessage(f *testing.F) {
	srv := NewServer(&core.Base{Client: fakeClient(sampleApp("web")), Namespace: "default"}, Deps{})
	h := mcpStreamableHandler(srv.MCPServer, mcpEndpoint{path: "/mcp"})
	reg := prometheus.NewRegistry()
	NewOriginMetrics(reg)
	for _, message := range []string{
		mcpToolsListBody,
		mcpListServicesBody,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":null}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_workspaces","arguments":null,"_meta":{"progressToken":{}}}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"create_web_service","arguments":{"envVars":[null,{"key":1,"x":[]}],"plan":1e400}}}`,
		`{"jsonrpc":"2.0","id":1,"method":"tools/list","params":{"cursor":"AAAA","_meta":{"io.modelcontextprotocol/protocolVersion":"2026-07-28","io.modelcontextprotocol/clientCapabilities":null}}}`,
		`{"jsonrpc":"2.0","id":"a","method":"initialize","params":{"protocolVersion":7,"capabilities":{"roots":null},"clientInfo":[]}}`,
		`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1.5}}`,
		`{"jsonrpc":"2.0","method":"notifications/progress","params":[]}`,
		`{"jsonrpc":"2.0","id":1,"error":{"code":"x"}}`,
		`[{"jsonrpc":"2.0","id":1,"method":"ping"},{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":1}},{"jsonrpc":"2.0","id":1,"method":"tools/list"}]`,
	} {
		f.Add(message, false)
		f.Add(message, true)
	}
	f.Fuzz(func(t *testing.T, message string, batches bool) {
		header := map[string]string{}
		if batches {
			header["Mcp-Protocol-Version"] = "2025-03-26" // the last version with batches
		}
		before := panicsBySurface(t, reg)
		postMCP(t, h, message, header)
		expectPanics(t, reg, before, surfaceMCP, 0)
	})
}
