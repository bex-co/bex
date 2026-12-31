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

package staticserver

import (
	"context"
	"io"
	"maps"
	"math/rand/v2"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestRelayedAnswersListTheOrderCloudflareWritesThem: the answers external
// rewrites of Render static sites gave, each from a destination that sent its
// fields, in the order they were read in (captured 2026-12-31, w8-routine/597,
// docs/render-artifacts/edge-headers.md § The order of a rewritten answer's
// fields). A destination on the platform is one beside Render's static sites.
func TestRelayedAnswersListTheOrderCloudflareWritesThem(t *testing.T) {
	const page, image = "text/html; charset=utf-8", "image/png"
	var code int
	var sent http.Header
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		maps.Copy(w.Header(), sent)
		body := make([]byte, 32)
		if size, err := strconv.Atoi(r.URL.RawQuery); err == nil {
			body = make([]byte, size)
		}
		_, _ = rand.NewChaCha8([32]byte{}).Read(body) // no coding shortens it
		if r.URL.RawQuery != "chunked" && !bodyless(code) {
			w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		}
		w.WriteHeader(code)
		if r.URL.RawQuery == "chunked" {
			w.(http.Flusher).Flush()
		}
		_, _ = w.Write(body)
	}))
	defer upstream.Close()
	handlers := map[string]*Handler{}
	for _, destination := range []string{"api.example.com", "api.onbex.co"} {
		site := externalSite("http://" + destination + "/*")
		site.BaseDomain = "onbex.co"
		h, _ := newTestHandler(t, site, nil)
		h.external.client.Transport.(*http.Transport).DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, upstream.Listener.Addr().String())
		}
		handlers[destination] = h
	}

	fields := func(names string, more ...string) http.Header {
		out := http.Header{}
		for name := range strings.FieldsSeq(names) {
			out.Set(name, "v")
		}
		for i := 0; i+1 < len(more); i += 2 {
			out.Set(more[i], more[i+1])
		}
		return out
	}
	const cdn = "Alt-Svc Cf-Cache-Status Cf-Ray Rndr-Id X-Render-Origin-Server "
	encoded := []string{"Content-Type", page, "Content-Encoding", "br", "Vary", "Accept-Encoding"}
	service := fields(cdn, encoded...)
	preflight := fields(cdn+"Access-Control-Allow-Methods Cache-Control X-Powered-By", "Vary", "Origin")
	unchanged := fields(cdn+"Access-Control-Allow-Origin Etag X-Powered-By", "Vary", "Accept-Encoding")
	unnamed := fields(cdn, "Content-Type", "application/problem+json; charset=utf-8")
	picture := fields(cdn+"Cache-Control Etag X-Content-Type-Options", "Content-Type", image)
	cached := fields("Accept-Ranges Cache-Control Strict-Transport-Security X-Cache X-Timer", "Content-Type", page, "Vary", "Accept-Encoding")
	express := fields(cdn+"Accept-Ranges Cache-Control X-Request-Id X-Xss-Protection", "Content-Type", page, "Vary", "Accept-Encoding")
	tagged := fields(cdn+"Cross-Origin-Opener-Policy X-Xss-Protection", "Content-Type", page, "Etag", `"v1"`, "Vary", "Accept-Encoding")
	health := fields(cdn+"X-Powered-By", "Content-Type", page, "Etag", `W/"v1"`, "Vary", "Accept-Encoding")
	font := fields(cdn+"X-Content-Type-Options", "Content-Type", "application/font-woff", "Content-Encoding", "br")

	const elsewhere, platform = "api.example.com", "api.onbex.co"
	browser := http.Header{"Accept-Encoding": {"br"}}
	http2 := http.Header{"Accept-Encoding": {"br"}, edgeHTTP2Header: {"1"}}
	plain, plainHTTP2 := http.Header{}, http.Header{edgeHTTP2Header: {"1"}}
	upgrade := http.Header{"Accept-Encoding": {"br"}, "Connection": {"Upgrade"}, "Upgrade": {"foo"}}
	const again = "again" // of the path asked for last; "?" and the body's size, or chunked
	path := 0
	for _, row := range []struct {
		what, destination, method, path string
		header                          http.Header
		code                            int
		sent                            http.Header
		want                            string
	}{
		{"a service elsewhere", elsewhere, "GET", "", browser, 404, service,
			"Cache-Control, Cf-Cache-Status, X-Render-Origin-Server, Content-Encoding, Rndr-Id, Server, Vary"},
		{"the same to a HEAD over HTTP/2", elsewhere, "HEAD", "", http2, 404, service,
			"Cache-Control, Cf-Cache-Status, X-Render-Origin-Server, Content-Encoding, Rndr-Id, Server, Vary"},
		{"a service beside the static server", platform, "GET", "", browser, 404, service,
			"Content-Encoding, Rndr-Id, Server, Vary, X-Render-Origin-Server, Cf-Cache-Status"},
		{"a POST elsewhere", elsewhere, "POST", "", browser, 404, service,
			"Cache-Control, X-Render-Origin-Server, Cf-Cache-Status, Vary, Content-Encoding, Rndr-Id, Server"},
		{"a DELETE beside the static server, over HTTP/2", platform, "DELETE", "", http2, 404, service,
			"X-Render-Origin-Server, Content-Encoding, Rndr-Id, Server, Vary, Cf-Cache-Status"},
		{"a preflight elsewhere", elsewhere, "OPTIONS", "", browser, 204, preflight,
			"Access-Control-Allow-Methods, Cache-Control, X-Powered-By, Cf-Cache-Status, X-Render-Origin-Server, Vary, Rndr-Id, Server"},
		{"a preflight beside the static server", platform, "OPTIONS", "", browser, 204, preflight,
			"Access-Control-Allow-Methods, Cache-Control, X-Render-Origin-Server, X-Powered-By, Rndr-Id, Server, Vary, Cf-Cache-Status"},
		{"a 304 elsewhere", elsewhere, "GET", "", browser, 304, unchanged,
			"Access-Control-Allow-Origin, Cache-Control, Cf-Cache-Status, X-Render-Origin-Server, X-Powered-By, Etag, Rndr-Id, Server, Vary"},
		{"a 304 beside the static server, to a HEAD", platform, "HEAD", "", http2, 304, unchanged,
			"Access-Control-Allow-Origin, X-Render-Origin-Server, Etag, Rndr-Id, Server, Vary, X-Powered-By, Cf-Cache-Status"},

		// The Vary the CDN adds.
		{"no Vary", elsewhere, "GET", "", browser, 404, unnamed,
			"Cache-Control, VARY, Cf-Cache-Status, X-Render-Origin-Server, Rndr-Id, Server"},
		{"no Vary to a HEAD", elsewhere, "HEAD", "", browser, 404, unnamed,
			"Cache-Control, Cf-Cache-Status, X-Render-Origin-Server, Rndr-Id, Server, VARY"},
		{"no Vary over HTTP/2", elsewhere, "GET", "", http2, 404, unnamed,
			"Cache-Control, Cf-Cache-Status, X-Render-Origin-Server, Rndr-Id, Server, VARY"},
		{"no Vary to a PUT", elsewhere, "PUT", "", browser, 404, unnamed,
			"Cache-Control, X-Render-Origin-Server, Cf-Cache-Status, Server, Rndr-Id, VARY"},
		{"no Vary beside the static server", platform, "GET", "", browser, 401, unnamed,
			"VARY, Rndr-Id, Server, X-Render-Origin-Server, Cf-Cache-Status"},
		{"no Vary on a 304", platform, "GET", "", browser, 304, unnamed,
			"X-Render-Origin-Server, Rndr-Id, Server, Cf-Cache-Status, VARY"},
		{"no Vary on an answer its destination encoded", elsewhere, "GET", "", browser, 404, font,
			"Cache-Control, Cf-Cache-Status, X-Render-Origin-Server, Vary, Content-Encoding, Rndr-Id, Server, X-Content-Type-Options"},

		// The Accept-Ranges it adds to a path's first 200, and those it takes out.
		{"an image, first", elsewhere, "GET", "", browser, 200, picture,
			"Cache-Control, VARY, Cf-Cache-Status, Accept-Ranges, Etag, Rndr-Id, Server, X-Content-Type-Options, X-Render-Origin-Server"},
		{"an image, then", elsewhere, "GET", again, http2, 200, picture,
			"Cache-Control, VARY, Cf-Cache-Status, X-Render-Origin-Server, Etag, Rndr-Id, Server, X-Content-Type-Options"},
		{"an answer to an Upgrade", platform, "GET", "", upgrade, 200, health,
			"Accept-Ranges, Content-Encoding, Etag, Rndr-Id, Server, Vary, X-Powered-By, X-Render-Origin-Server, Cf-Cache-Status"},
		{"one decoded, first", platform, "GET", "", plain, 200, health,
			"Cf-Cache-Status, Etag, Rndr-Id, Server, Vary, X-Powered-By, X-Render-Origin-Server"},
		{"one decoded, then", platform, "GET", again, plain, 200, health,
			"Etag, Rndr-Id, Server, Vary, X-Powered-By, X-Render-Origin-Server, Cf-Cache-Status"},
		{"one decoded, first, over HTTP/2", platform, "GET", "", plainHTTP2, 200, health,
			"Etag, Rndr-Id, Server, Vary, X-Powered-By, X-Render-Origin-Server, Cf-Cache-Status"},
		{"one decoded, first, elsewhere", elsewhere, "GET", "", plain, 200, health,
			"Cache-Control, Cf-Cache-Status, X-Render-Origin-Server, Etag, Rndr-Id, Server, Vary, X-Powered-By"},
		{"the same over HTTP/2", elsewhere, "GET", "", plainHTTP2, 200, health,
			"Cache-Control, Cf-Cache-Status, Etag, Rndr-Id, Server, Vary, X-Powered-By, X-Render-Origin-Server"},
		{"one decoded whose Brotli names no length, first", platform, "GET", "?20480", plain, 200, health,
			"Etag, Rndr-Id, Server, Vary, X-Powered-By, X-Render-Origin-Server, Cf-Cache-Status"},
		{"one decoded that came in chunks, first", platform, "GET", "?chunked", plain, 200, health,
			"Cf-Cache-Status, Etag, Rndr-Id, Server, Vary, X-Powered-By, X-Render-Origin-Server"},
		{"one in Brotli that names no length, first", platform, "GET", "?12288", browser, 200, health,
			"Content-Encoding, Etag, Rndr-Id, Server, Vary, X-Powered-By, X-Render-Origin-Server, Cf-Cache-Status"},
		{"an Accept-Ranges taken out", elsewhere, "GET", "", plain, 404, cached,
			"Cf-Cache-Status, Cache-Control, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Cache, X-Timer"},
		{"the same over HTTP/2", elsewhere, "GET", "", plainHTTP2, 404, cached,
			"Cache-Control, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Cache, X-Timer, Cf-Cache-Status"},
		{"the same to a client that takes Brotli", elsewhere, "GET", "", browser, 404, cached,
			"Accept-Ranges, Cache-Control, Content-Encoding, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Cache, X-Timer, Cf-Cache-Status"},
		{"one taken out behind Cloudflare", elsewhere, "GET", "", plain, 200, express,
			"X-Request-Id, Cache-Control, Cf-Cache-Status, X-Xss-Protection, Rndr-Id, Server, Vary, X-Render-Origin-Server"},
		{"the same over HTTP/2", elsewhere, "HEAD", "", plainHTTP2, 200, express,
			"X-Request-Id, Cache-Control, Cf-Cache-Status, X-Xss-Protection, Rndr-Id, Server, Vary, X-Render-Origin-Server"},
		{"an ETag weakened", elsewhere, "GET", "", plain, 404, tagged,
			"Cache-Control, Cf-Cache-Status, X-Xss-Protection, Etag, Cross-Origin-Opener-Policy, Rndr-Id, Server, Vary, X-Render-Origin-Server"},
	} {
		query := row.path
		if row.path == again {
			query = ""
		} else {
			path++
		}
		code, sent = row.code, row.sent
		rr := doWith(handlers[row.destination], row.method, "/api/"+strconv.Itoa(path)+query, row.header)
		if got := rr.Header().Get(edgeOrderHeader); rr.Code != row.code || got != row.want {
			t.Errorf("%s: %s = %d\n got %s\nwant %s", row.what, row.method, rr.Code, got, row.want)
		}
		if got := rr.Header().Get("Alt-Svc"); got != "" {
			t.Errorf("%s: Alt-Svc %q, the destination's", row.what, got)
		}
	}
}

// TestAPathsFirstRelayedAnswer: Render's CDN asks an external rewrite's
// destination for the first HEAD of a host and path with a GET, so it reads a
// GET's length, and adds Accept-Ranges to a first 200 that names one; every
// later answer goes without, whatever was asked first and with what coding
// (captured 2026-12-31 on 84 paths of 50 Render static sites, w8-routine/597).
func TestAPathsFirstRelayedAnswer(t *testing.T) {
	noise := make([]byte, 12<<10)
	for i := range noise {
		noise[i] = byte('a' + rand.IntN(26))
	}
	asked, left := make(chan string, 1), make(chan struct{}, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked <- r.Method
		body := `{"ok":true,"items":["one","two","two","two"]}`
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/image":
			w.Header().Set("Content-Type", "image/png")
		case "/long":
			body = string(noise)
		case "/missing":
			w.WriteHeader(http.StatusNotFound)
		case "/ranged":
			w.Header().Set("Accept-Ranges", "none")
		case "/stream", "/slow":
			if r.URL.Path == "/slow" {
				w.Header().Set("Content-Type", "image/png")
				w.Header().Set("Content-Length", "45")
			}
			w.(http.Flusher).Flush()
			<-r.Context().Done()
			left <- struct{}{}
		}
		_, _ = io.WriteString(w, body)
	}))
	_, base := serveRewrites(t, upstream)

	const encoded, whole = "42", "45" // the body in Brotli, and as it came
	origin := func(name string) http.Header { return http.Header{"Origin": {"https://" + name + ".example"}} }
	for i, step := range []struct {
		method, port, path    string
		header                http.Header
		asked, length, ranges string
		plain                 bool // names no Accept-Encoding
	}{
		{"HEAD", "", "/head", nil, "GET", encoded, "bytes", false},
		{"HEAD", "", "/head", nil, "HEAD", "1", "", false},
		{"GET", "", "/head", nil, "GET", encoded, "", false},
		{"GET", "", "/get", nil, "GET", encoded, "bytes", false},
		{"GET", "", "/get", nil, "GET", encoded, "", false},
		{"HEAD", "", "/get?q=1", nil, "HEAD", "1", "", false},
		// One decoded marks the path too, and a POST none.
		{"GET", "", "/plain", nil, "GET", "", "", true},
		{"HEAD", "", "/plain", nil, "HEAD", "1", "", false},
		{"POST", "", "/post", nil, "POST", encoded, "", false},
		{"HEAD", "", "/post", nil, "GET", encoded, "bytes", false},
		// Each host, port and Origin has a mark of its own, and a request with
		// an Authorization another, whatever its value.
		{"HEAD", ":81", "/get", nil, "GET", encoded, "bytes", false},
		{"HEAD", "", "/get", origin("a"), "GET", encoded, "bytes", false},
		{"HEAD", "", "/get", origin("b"), "GET", encoded, "bytes", false},
		{"HEAD", "", "/get", origin("a"), "HEAD", "1", "", false},
		{"HEAD", "", "/get", http.Header{"Authorization": {"Bearer x"}}, "GET", encoded, "bytes", false},
		{"HEAD", "", "/get", http.Header{"Authorization": {"Bearer y"}}, "HEAD", "1", "", false},
		// An Upgrade is a first each time, and marks nothing.
		{"HEAD", "", "/upgrade", http.Header{"Connection": {"Upgrade"}, "Upgrade": {"foo"}}, "GET", encoded, "bytes", false},
		{"HEAD", "", "/upgrade", http.Header{"Connection": {"Upgrade"}, "Upgrade": {"foo"}}, "GET", encoded, "bytes", false},
		{"HEAD", "", "/upgrade", nil, "GET", encoded, "bytes", false},
		// The Accept-Ranges is a 200's with a length, that names none itself.
		{"HEAD", "", "/image", nil, "GET", whole, "bytes", false},
		{"HEAD", "", "/image", nil, "HEAD", whole, "", false},
		{"HEAD", "", "/missing", nil, "GET", encoded, "", false},
		{"HEAD", "", "/long", nil, "GET", "", "", false},
		{"HEAD", "", "/ranged", nil, "GET", encoded, "none", false},
		{"HEAD", "", "/stream", nil, "GET", "", "", false},
		{"HEAD", "", "/slow", nil, "GET", whole, "bytes", false},
	} {
		req, err := http.NewRequest(step.method, base+"/api"+step.path, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = testHost + step.port
		maps.Copy(req.Header, step.header)
		req.Header.Set("Accept-Encoding", "br")
		if step.plain {
			req.Header.Set("Accept-Encoding", "identity")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("#%d %s %s: %v", i, step.method, step.path, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		_ = resp.Body.Close()
		if got := <-asked; got != step.asked || resp.Header.Get("Content-Length") != step.length || resp.Header.Get("Accept-Ranges") != step.ranges {
			t.Errorf("#%d %s %s%s %v: asked for with %s, Content-Length %q, Accept-Ranges %q, want %s, %q, %q", i, step.method, step.port, step.path, step.header,
				got, resp.Header.Get("Content-Length"), resp.Header.Get("Accept-Ranges"), step.asked, step.length, step.ranges)
		}
		if step.path == "/stream" || step.path == "/slow" { // it does not wait for a body it leaves out
			select {
			case <-left:
			case <-time.After(5 * time.Second):
				t.Errorf("#%d %s %s: the destination is still being read", i, step.method, step.path)
			}
		}
	}
}
