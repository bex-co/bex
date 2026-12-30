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
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httptrace"
	"net/textproto"
	"strings"
	"testing"
)

func jsonHandler(body string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", "999") // deliberately wrong; must be dropped
		_, _ = io.WriteString(w, body)
	})
}

func withTestCORS(origin, pattern string, next http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle(pattern, next)
	return withCORS(origin, corsRoutes{root: mux})
}

func TestWithGzip_CompressesJSONWhenAccepted(t *testing.T) {
	body := strings.Repeat(`{"k":"v"},`, 500) // repetitive => highly compressible
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/graphql", nil)
	req.Header.Set("Accept-Encoding", "gzip, deflate, br")

	withGzip(jsonHandler(body)).ServeHTTP(rec, req)
	res := rec.Result()

	if got := res.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	if got := res.Header.Get("Vary"); !strings.Contains(got, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want to contain Accept-Encoding", got)
	}
	if got := res.Header.Get("Content-Length"); got != "" {
		t.Fatalf("Content-Length = %q, want dropped for a compressed body", got)
	}
	gr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	decoded, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	if string(decoded) != body {
		t.Fatalf("decoded body != original (len %d vs %d)", len(decoded), len(body))
	}
	if len(rec.Body.Bytes()) >= len(body) {
		t.Fatalf("compressed size %d not smaller than raw %d", len(rec.Body.Bytes()), len(body))
	}
}

// TestWithGzip_VarySurvivesCORS composes the real middleware chain
// (withGzip outermost, then withCORS) as server.go wires it. withCORS
// contributes Vary: Origin; a naive Set would clobber the Vary:
// Accept-Encoding withGzip added, letting a shared cache serve a gzip body
// to an identity-only client. Both field values must survive. (Regression
// for the w9/044 live-verification finding — the app dropped its own
// Vary: Accept-Encoding whenever CORS was configured.)
func TestWithGzip_VarySurvivesCORS(t *testing.T) {
	body := strings.Repeat(`{"k":"v"},`, 200)
	handler := withGzip(withTestCORS("https://dash.example", "/graphql", jsonHandler(body)))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/graphql", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Origin", "https://dash.example")

	handler.ServeHTTP(rec, req)
	res := rec.Result()

	if got := res.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	vary := res.Header.Values("Vary")
	tokens := commaFoldedTokens(strings.Join(vary, ","))
	if !tokens["accept-encoding"] || !tokens["origin"] {
		t.Fatalf("Vary = %v, want to advertise both Accept-Encoding and Origin", vary)
	}
}

func TestWithGzip_IdentityWhenNotAccepted(t *testing.T) {
	body := `{"ok":true}`
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/graphql", nil) // no Accept-Encoding

	withGzip(jsonHandler(body)).ServeHTTP(rec, req)
	res := rec.Result()

	if got := res.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("Content-Encoding = %q, want empty (identity)", got)
	}
	if rec.Body.String() != body {
		t.Fatalf("body = %q, want %q", rec.Body.String(), body)
	}
}

func TestWithGzip_SkipsEventStream(t *testing.T) {
	sse := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, ok := w.(http.Flusher)
		if !ok {
			t.Error("gzip writer must expose http.Flusher to SSE handlers")
			return
		}
		for i := 0; i < 3; i++ {
			_, _ = io.WriteString(w, "data: event\n\n")
			fl.Flush() // per-event flush must reach the client
		}
	})

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	withGzip(sse).ServeHTTP(rec, req)
	res := rec.Result()

	if got := res.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("SSE Content-Encoding = %q, want empty (never compress a stream)", got)
	}
	if !rec.Flushed {
		t.Fatal("SSE response was not flushed per event")
	}
	if got := rec.Body.String(); got != strings.Repeat("data: event\n\n", 3) {
		t.Fatalf("SSE body = %q, want the raw un-compressed events", got)
	}
}

// TestWithGzip_SSEUntouchedThroughComposedChain wraps an SSE handler in the
// EXACT middleware chain server.go builds — withGzip(withSecurityHeaders(
// withCORS(...))) — and proves the real deployed wiring never compresses an
// event stream and keeps flushing per event. The isolated TestWithGzip_
// SkipsEventStream can't catch a regression where an inner wrapper hides the
// gzipResponseWriter's Flusher; this exercises the whole stack the way prod
// runs it (w9/044 live-verification, SSE leg).
func TestWithGzip_SSEUntouchedThroughComposedChain(t *testing.T) {
	events := 4
	sse := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		fl, ok := w.(http.Flusher)
		if !ok {
			t.Error("SSE handler must still see an http.Flusher through the composed chain")
			return
		}
		for i := 0; i < events; i++ {
			_, _ = io.WriteString(w, "data: event\n\n")
			fl.Flush()
		}
	})
	handler := withGzip(withSecurityHeaders(nil,
		withTestCORS("https://dash.example", "/v1/logs/subscribe", sse)))

	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/v1/logs/subscribe", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("Origin", "https://dash.example")

	handler.ServeHTTP(rec, req)
	res := rec.Result()

	if got := res.Header.Get("Content-Encoding"); got != "" {
		t.Fatalf("SSE Content-Encoding = %q, want empty through the composed chain", got)
	}
	if !rec.Flushed {
		t.Fatal("SSE response was not flushed per event through the composed chain")
	}
	if got := rec.Body.String(); got != strings.Repeat("data: event\n\n", events) {
		t.Fatalf("SSE body = %q, want the raw un-compressed events", got)
	}
}

func TestWithGzip_LeavesPreEncodedResponseAlone(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Encoding", "gzip") // handler already encoded
		_, _ = io.WriteString(w, "pre-encoded-bytes")
	})
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/x", nil)
	req.Header.Set("Accept-Encoding", "gzip")

	withGzip(h).ServeHTTP(rec, req)

	if rec.Body.String() != "pre-encoded-bytes" {
		t.Fatalf("double-compressed a pre-encoded body: %q", rec.Body.String())
	}
}

func TestClientAcceptsGzip(t *testing.T) {
	cases := map[string]bool{
		"gzip":              true,
		"gzip, deflate, br": true,
		"br, gzip":          true,
		"identity":          false,
		"":                  false,
		"deflate":           false,
		"x-gzip":            false,
		" gzip ;q=1.0":      true,
		"gzip;q=0.5":        true,
		// An explicit q=0 refusal is honored, and a duplicate entry
		// cannot override it.
		"gzip;q=0":       false,
		"gzip;q=0, br":   false,
		"gzip, gzip;q=0": false,
		"gzip;q=0, gzip": false,
		"gzip;q=0;q=1":   false,
		"gzip;q=bogus":   false,
	}
	for header, want := range cases {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		if header != "" {
			r.Header.Set("Accept-Encoding", header)
		}
		if got := clientAcceptsGzip(r); got != want {
			t.Errorf("clientAcceptsGzip(%q) = %v, want %v", header, got, want)
		}
	}
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header["Accept-Encoding"] = []string{"gzip;q=0", "gzip"}
	if clientAcceptsGzip(r) {
		t.Errorf("clientAcceptsGzip(gzip refused on one line, offered bare on the next) = true, want false")
	}
}

func TestWithGzip_BodilessResponsesStayEmptyAndUncompressed(t *testing.T) {
	cases := []struct {
		name    string
		method  string
		path    string
		headers map[string]string
		handler http.Handler
		want    int
	}{
		{
			name:   "bodiless 200",
			method: http.MethodPost,
			path:   "/v1/services/srv-1/restart",
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusOK)
			}),
			want: http.StatusOK,
		},
		{
			name:   "bodiless 202",
			method: http.MethodPost,
			path:   "/v1/sandboxes/sbx-1/suspend",
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
			}),
			want: http.StatusAccepted,
		},
		{
			name:   "bodiless 202 with empty write",
			method: http.MethodDelete,
			path:   "/v1/sandbox-groups/sbg-1/credentials/crd-1",
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write(nil)
				_, _ = w.Write([]byte{})
			}),
			want: http.StatusAccepted,
		},
		{
			name:   "implicit empty 200",
			method: http.MethodPost,
			path:   "/empty",
			handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				// writes neither header nor body
			}),
			want: http.StatusOK,
		},
		{
			name:   "204 No Content",
			method: http.MethodDelete,
			path:   "/v1/env-groups/evg-1/env-vars/K",
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			}),
			want: http.StatusNoContent,
		},
		{
			name:   "304 Not Modified",
			method: http.MethodGet,
			path:   "/resource",
			handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(http.StatusNotModified)
			}),
			want: http.StatusNotModified,
		},
		{
			name:   "CORS OPTIONS preflight",
			method: http.MethodOptions,
			path:   "/graphql",
			headers: map[string]string{
				"Origin":                        "https://dash.example",
				"Access-Control-Request-Method": http.MethodPost,
			},
			handler: withTestCORS("https://dash.example", "/graphql", jsonHandler(`{"ok":true}`)),
			want:    http.StatusNoContent,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, nil)
			req.Header.Set("Accept-Encoding", "gzip")
			for k, v := range tc.headers {
				req.Header.Set(k, v)
			}

			withGzip(tc.handler).ServeHTTP(rec, req)
			res := rec.Result()

			if res.StatusCode != tc.want {
				t.Fatalf("status = %d, want %d", res.StatusCode, tc.want)
			}
			if got := res.Header.Get("Content-Encoding"); got != "" {
				t.Fatalf("Content-Encoding = %q, want empty", got)
			}
			if n := rec.Body.Len(); n != 0 {
				t.Fatalf("body len = %d (%x), want 0", n, rec.Body.Bytes())
			}
		})
	}
}

// TestWithGzip_WireBodilessAndHead verifies the real HTTP wire contract:
// bodiless 202 arrives with Content-Length: 0 (required by @renderinc/sdk's
// openapi-fetch to skip JSON parsing) and no Content-Encoding; 204 and HEAD
// arrive with 0 bytes and no Content-Encoding.
func TestWithGzip_WireBodilessAndHead(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /suspend", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusAccepted)
	})
	mux.HandleFunc("DELETE /item", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		_, _ = io.WriteString(w, "ok\n")
	})

	ts := httptest.NewServer(withGzip(mux))
	defer ts.Close()
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}

	for _, tc := range []struct {
		name           string
		method         string
		path           string
		wantStatus     int
		wantZeroLength bool
	}{
		{"202 suspend", http.MethodPost, "/suspend", http.StatusAccepted, true},
		{"204 delete", http.MethodDelete, "/item", http.StatusNoContent, false},
		{"HEAD healthz", http.MethodHead, "/healthz", http.StatusOK, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, err := http.NewRequest(tc.method, ts.URL+tc.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Accept-Encoding", "gzip")
			resp, err := client.Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(resp.Body)
			_ = resp.Body.Close()
			if err != nil {
				t.Fatal(err)
			}
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			if got := resp.Header.Get("Content-Encoding"); got != "" {
				t.Fatalf("Content-Encoding = %q, want empty", got)
			}
			if len(body) != 0 {
				t.Fatalf("body len = %d (%x), want 0", len(body), body)
			}
			if tc.wantZeroLength && resp.Header.Get("Content-Length") != "0" {
				t.Fatalf("Content-Length = %q, want 0", resp.Header.Get("Content-Length"))
			}
		})
	}
}

func TestWithGzip_FlushBeforeWriteLeavesResponseUncompressed(t *testing.T) {
	for _, tc := range []struct {
		name        string
		writeHeader bool
	}{
		{"with WriteHeader", true},
		{"without WriteHeader", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if tc.writeHeader {
					w.WriteHeader(http.StatusOK)
				}
				w.(http.Flusher).Flush()
				_, _ = io.WriteString(w, "plain-chunk")
			})
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "/stream", nil)
			req.Header.Set("Accept-Encoding", "gzip")

			withGzip(h).ServeHTTP(rec, req)
			res := rec.Result()

			if got := res.Header.Get("Content-Encoding"); got != "" {
				t.Fatalf("Content-Encoding = %q, want empty after early Flush", got)
			}
			if got := rec.Body.String(); got != "plain-chunk" {
				t.Fatalf("body = %q, want plain-chunk", got)
			}
		})
	}
}

func TestWithGzip_Informational1xxThenCompressedBody(t *testing.T) {
	body := strings.Repeat(`{"hint":true},`, 100)
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Add("Link", "</app.css>; rel=preload; as=style")
		w.WriteHeader(http.StatusEarlyHints)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = io.WriteString(w, body)
	})
	ts := httptest.NewServer(withGzip(h))
	defer ts.Close()
	client := &http.Client{Transport: &http.Transport{DisableCompression: true}}

	var got1xx int
	var got1xxEncoding string
	trace := &httptrace.ClientTrace{
		Got1xxResponse: func(code int, header textproto.MIMEHeader) error {
			got1xx = code
			got1xxEncoding = header.Get("Content-Encoding")
			return nil
		},
	}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(t.Context(), trace), http.MethodPost, ts.URL+"/page", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if got1xx != http.StatusEarlyHints {
		t.Fatalf("1xx status = %d, want 103", got1xx)
	}
	if got1xxEncoding != "" {
		t.Fatalf("1xx Content-Encoding = %q, want empty", got1xxEncoding)
	}
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("status = %d, want 201", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Encoding"); got != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", got)
	}
	gr, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatalf("gzip.NewReader: %v", err)
	}
	decoded, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("read gzip body: %v", err)
	}
	if string(decoded) != body {
		t.Fatalf("decoded body mismatch: len %d vs %d", len(decoded), len(body))
	}
}
