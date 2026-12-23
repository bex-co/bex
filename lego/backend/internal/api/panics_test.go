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
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/prometheus/client_golang/prometheus"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
