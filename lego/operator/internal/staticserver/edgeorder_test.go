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
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"
)

// TestAnswersListTheOrderCloudflaresCacheWritesThem is w8-routine/537: every
// answer of a file and of the site's own lists, in X-Bex-Edge-Order, the order
// of its fields after Date, Content-Type, the framing and Connection, as
// Render's static sites wrote them through Cloudflare's cache (vue, hugo,
// create-react-app, gatsby, sveltekit-static and wc3v .onrender.com,
// captured 2026-12-27; docs/render-artifacts/edge-headers.md § A static
// site's answers). The edge writes CF-RAY last. Requests run in order: a
// file reads MISS on its first read and HIT after.
func TestAnswersListTheOrderCloudflaresCacheWritesThem(t *testing.T) {
	icon := append([]byte{0, 0, 1, 0}, bytes.Repeat([]byte{7}, 4000)...)
	css := []byte(strings.Repeat("body { color: #123456; }\n", 40))
	site := Site{Routes: []StaticRoute{{Type: "redirect", Source: "/old/*", Destination: "/index.html"}}}
	published := time.Date(2026, 12, 27, 7, 0, 0, 0, time.UTC)
	h, _ := newTestHandler(t, site, map[string]Object{
		key("index.html"):  {Body: []byte("<h1>home</h1>"), ContentType: "text/html", LastModified: published},
		key("favicon.ico"): {Body: icon, ContentType: "image/vnd.microsoft.icon", LastModified: published},
		key("logo.png"):    {Body: bytes.Repeat([]byte{9}, 3000), ContentType: "image/png", LastModified: published},
		key("app.css"):     {Body: css, ContentType: "text/css; charset=utf-8", LastModified: published},
		key("other.css"):   {Body: css, ContentType: "text/css; charset=utf-8", LastModified: published},
		key("third.css"):   {Body: css, ContentType: "text/css; charset=utf-8", LastModified: published},
	})
	// The origin's fields of a file of the platform host, by name.
	file := "Etag, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options"
	h1 := http.Header{}
	h2 := http.Header{edgeHTTP2Header: {"1"}}
	with := func(base http.Header, kv ...string) http.Header {
		out := base.Clone()
		for i := 0; i+1 < len(kv); i += 2 {
			out.Set(kv[i], kv[i+1])
		}
		return out
	}
	// The edge plugin marks a request that came with no Accept-Encoding, and
	// Traefik's forwarder asks for gzip on a GET, whose gzip it decodes
	// itself, Content-Encoding and all.
	bare := func(base http.Header) http.Header {
		return with(base, noAcceptEncodingHeader, "1", "Accept-Encoding", "gzip")
	}
	bareHEAD := func(base http.Header) http.Header { return with(base, noAcceptEncodingHeader, "1") }
	tags := map[string]string{}
	for _, row := range []struct {
		what, method, path string
		header             http.Header
		code               int
		want               string
	}{
		// vue's and create-react-app's /favicon.ico, fetched and stored:
		// Accept-Ranges after Cache-Control, then after the origin's fields.
		{"an icon, fetched", "GET", "/favicon.ico", bare(h1), 200,
			"Cache-Control, Accept-Ranges, " + file + ", Cf-Cache-Status"},
		{"an icon, stored", "GET", "/favicon.ico", bare(h1), 200,
			"Cache-Control, " + file + ", Accept-Ranges, Cf-Cache-Status"},
		{"HEAD of an icon, stored", "HEAD", "/favicon.ico", bareHEAD(h1), 200,
			"Cache-Control, " + file + ", Accept-Ranges, Cf-Cache-Status"},
		// Cloudflare gzips and weakens a stored icon: its ETag after the
		// origin's fields and its coding last.
		{"an icon, stored, gzipped", "GET", "/favicon.ico", with(h1, "Accept-Encoding", "gzip"), 200,
			"Cache-Control, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, Etag, Cf-Cache-Status, Content-Encoding"},
		{"a range of an icon, stored", "GET", "/favicon.ico", with(bare(h1), "Range", "bytes=0-9"), 206,
			"Cache-Control, Content-Range, " + file + ", Cf-Cache-Status"},
		{"a 304 of an icon", "GET", "/favicon.ico", with(bare(h1), "If-None-Match", "favicon.ico"), 304,
			"Cache-Control, X-Content-Type-Options, Etag, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Vary, Cf-Cache-Status"},
		// create-react-app's stylesheet: fetched and decoded for a gzip
		// client, cf-cache-status among the origin's fields and the gzip
		// Cloudflare writes last; stored, cf-cache-status after them.
		{"a stylesheet, fetched, gzipped", "GET", "/app.css", with(h1, "Accept-Encoding", "gzip"), 200,
			"Cache-Control, Cf-Cache-Status, " + file + ", Content-Encoding"},
		{"a stylesheet, stored, gzipped", "GET", "/app.css", with(h1, "Accept-Encoding", "gzip"), 200,
			"Cache-Control, " + file + ", Cf-Cache-Status, Content-Encoding"},
		{"a stylesheet, stored, to a client that takes Brotli", "GET", "/app.css", with(h1, "Accept-Encoding", "gzip, deflate, br, zstd"), 200,
			"Cache-Control, Content-Encoding, " + file + ", Accept-Ranges, Cf-Cache-Status"},
		{"a stylesheet, stored, decoded", "GET", "/app.css", bare(h1), 200,
			"Cache-Control, " + file + ", Cf-Cache-Status, Content-Encoding"},
		{"a 304 of a stylesheet", "GET", "/app.css", with(bare(h1), "If-None-Match", "app.css"), 304,
			"Cache-Control, X-Content-Type-Options, Vary, Etag, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Cf-Cache-Status"},
		// Over HTTP/2 cf-cache-status follows the origin's fields of a GET's
		// decoded copy, and stays among them for a HEAD's.
		{"a stylesheet, fetched, gzipped, over HTTP/2", "GET", "/other.css", with(h2, "Accept-Encoding", "gzip"), 200,
			"Cache-Control, " + file + ", Cf-Cache-Status, Content-Encoding"},
		{"HEAD of a stylesheet, fetched, over HTTP/2", "HEAD", "/third.css", bareHEAD(h2), 200,
			"Cache-Control, Cf-Cache-Status, " + file},
		// sveltekit-static's /favicon.png.
		{"an image, fetched", "GET", "/logo.png", bare(h1), 200,
			"Cache-Control, Accept-Ranges, " + file + ", Cf-Cache-Status"},
		{"a 304 of an image", "GET", "/logo.png", with(bare(h1), "If-None-Match", "logo.png"), 304,
			"Cache-Control, " + file + ", Cf-Cache-Status"},
		// The site's own answers: cf-cache-status and Server last.
		{"a route redirect", "GET", "/old/page", h1, 301,
			"Location, Rndr-Id, Vary, Cf-Cache-Status, Server"},
		{"a bare 404", "GET", "/missing.js", bare(h1), 404,
			"Rndr-Id, Vary, X-Content-Type-Options, Cf-Cache-Status, Server"},
		{"a bare 404 to a client that takes Brotli", "GET", "/missing.js", with(h1, "Accept-Encoding", "br"), 404,
			"Content-Encoding, Rndr-Id, Vary, X-Content-Type-Options, Cf-Cache-Status, Server"},
		{"POST", "POST", "/", h1, 200, "Rndr-Id, Cf-Cache-Status, Server"},
		{"the empty 200 of a path no key can name", "GET", "/%ff", h1, 200,
			"Last-Modified, Vary, Rndr-Id, Accept-Ranges, Cf-Cache-Status, Server"},
	} {
		header := row.header.Clone()
		if inm := header.Get("If-None-Match"); inm != "" {
			header.Set("If-None-Match", tags[inm])
		}
		rec := doWith(h, row.method, row.path, header)
		if rec.Code != row.code {
			t.Errorf("%s: %s %s => %d, want %d", row.what, row.method, row.path, rec.Code, row.code)
		}
		if got := rec.Header().Get(edgeOrderHeader); got != row.want {
			t.Errorf("%s: %s %s (%s):\n got %s\nwant %s", row.what, row.method, row.path, rec.Header().Get("Cf-Cache-Status"), got, row.want)
		}
		tags[strings.TrimPrefix(row.path, "/")] = rec.Header().Get("Etag")
	}
}

// TestThe404PageListsItsOrderAsAFile is hugo.onrender.com's 404.html page
// (captured 2026-12-27, w8-routine/537): a file's order, Cache-Control first,
// read BYPASS, so cf-cache-status after the origin's fields though Cloudflare
// decodes it, and Render's origin's Brotli among them.
func TestThe404PageListsItsOrderAsAFile(t *testing.T) {
	h, _ := newTestHandler(t, Site{NoSPAFallback: true}, map[string]Object{
		key("404.html"): {Body: []byte(strings.Repeat("<p>not here</p>\n", 40)), ContentType: "text/html", LastModified: time.Date(2026, 12, 27, 7, 0, 0, 0, time.UTC)},
	})
	file := "Etag, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options"
	for _, row := range []struct{ offer, want string }{
		{"", "Cache-Control, " + file + ", Cf-Cache-Status"},
		{"gzip", "Cache-Control, " + file + ", Cf-Cache-Status"},
		{"br", "Cache-Control, Content-Encoding, " + file + ", Cf-Cache-Status"},
	} {
		rec := doWith(h, http.MethodGet, "/nope", http.Header{"Accept-Encoding": {row.offer}})
		if got := rec.Header().Get(edgeOrderHeader); rec.Code != http.StatusNotFound || got != row.want {
			t.Errorf("offered %q: %d\n got %s\nwant %s", row.offer, rec.Code, got, row.want)
		}
	}
}
