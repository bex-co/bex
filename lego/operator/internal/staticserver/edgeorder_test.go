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
	"testing/synctest"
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
		// As an icon's, where Cloudflare has not polished the image, which
		// bex never does (w8-routine/583).
		{"a 304 of an image", "GET", "/logo.png", with(bare(h1), "If-None-Match", "logo.png"), 304,
			"Cache-Control, X-Content-Type-Options, Etag, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Vary, Cf-Cache-Status"},
		// The site's own answers: cf-cache-status and Server last.
		{"a route redirect", "GET", "/old/page", h1, 301,
			"Location, Rndr-Id, Vary, Cf-Cache-Status, Server"},
		{"a bare 404", "GET", "/missing.js", bare(h1), 404,
			"Rndr-Id, Vary, X-Content-Type-Options, Cf-Cache-Status, Server"},
		{"a bare 404 to a client that takes Brotli", "GET", "/missing.js", with(h1, "Accept-Encoding", "br"), 404,
			"Content-Encoding, Rndr-Id, Vary, X-Content-Type-Options, Cf-Cache-Status, Server"},
		{"POST", "POST", "/", h1, 200, "Rndr-Id, Cf-Cache-Status, Server"},
		// The empty 200 of a path no key can name, and what a stored copy of it
		// answers (wc3v, create-react-app and vue .onrender.com, w8-routine/596),
		// each name in Render's spelling (w8-routine/598).
		{"the empty 200, fetched", "GET", "/%ff", h1, 200,
			"last-modified, VARY, Rndr-Id, Accept-Ranges, Cf-Cache-Status, Server"},
		{"the empty 200, stored", "GET", "/%ff", h1, 200,
			"last-modified, Age, Rndr-Id, Accept-Ranges, VARY, Cf-Cache-Status, Server"},
		{"HEAD of the empty 200, stored", "HEAD", "/%ff", h1, 200,
			"last-modified, Age, Rndr-Id, Accept-Ranges, Cf-Cache-Status, VARY, Server"},
		{"the empty 200, stored, over HTTP/2", "GET", "/%ff", h2, 200,
			"last-modified, Age, Rndr-Id, Accept-Ranges, Cf-Cache-Status, VARY, Server"},
		{"HEAD of the empty 200, fetched", "HEAD", "/%fe", h1, 200,
			"last-modified, Rndr-Id, Accept-Ranges, Cf-Cache-Status, VARY, Server"},
		{"the empty 200, fetched, over HTTP/2", "GET", "/%fd", h2, 200,
			"last-modified, Rndr-Id, Accept-Ranges, Cf-Cache-Status, VARY, Server"},
		{"the empty 200 to an Upgrade", "GET", "/%ff", with(h1, "Upgrade", "foo"), 200,
			"last-modified, Rndr-Id, Accept-Ranges, Cf-Cache-Status, Server"},
		{"the empty 200's 416 to an Upgrade", "GET", "/%ff", with(h1, "Upgrade", "foo", "Range", "bytes=0-"), 416,
			"content-range, Rndr-Id, Cf-Cache-Status, Server"},
		{"the empty 200's 304", "GET", "/%ff", with(h1, "If-Modified-Since", "Fri, 01 Jan 2100 00:00:00 GMT"), 304,
			"last-modified, Rndr-Id, Age, Cf-Cache-Status, VARY, Server"},
		{"the empty 200's 416, fetched", "GET", "/%fc", with(h1, "Range", "bytes=0-"), 416,
			"content-range, VARY, Rndr-Id, Cf-Cache-Status, Server"},
		{"the empty 200's 416, stored", "GET", "/%fc", with(h1, "Range", "bytes=0-"), 416,
			"content-range, VARY, Rndr-Id, Age, Cf-Cache-Status, Server"},
		{"HEAD of the empty 200's 416, stored", "HEAD", "/%fc", with(h1, "Range", "bytes=0-"), 416,
			"content-range, Rndr-Id, Age, Cf-Cache-Status, VARY, Server"},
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

// TestAHeaderRulesFieldsTakeTheirPlaces is w8-routine/583: Cloudflare fills
// the places of the fields it takes out of a file's answer for its 304 with
// the answer's last ones, a header rule's too, by whether it fetched the copy
// or had it stored, by Render's origin's framing of the file's Brotli, and by
// whether an Upgrade asks; and a rule's Access-Control-Allow-Origin reads ahead
// of Cache-Control, and its Content-Security-Policy after an ETag Cloudflare
// weakened, in every answer. By this rule read 12,961 of 13,012 304s of 937
// files of 196 static sites on Render whose rules set these fields and others,
// less the Age bex does not send (captured 2026-12-30,
// docs/render-artifacts/edge-headers.md § A static site's 304).
func TestAHeaderRulesFieldsTakeTheirPlaces(t *testing.T) {
	site := Site{Headers: []StaticHeader{
		{Path: "/*", Name: "Access-Control-Allow-Origin", Value: "*"},
		{Path: "/*", Name: "Content-Security-Policy", Value: "default-src 'self'"},
		{Path: "/*", Name: "X-Frame-Options", Value: "DENY"},
		{Path: "/logo.png", Name: "Content-Disposition", Value: "attachment"},
	}}
	h, _ := newTestHandler(t, site, map[string]Object{
		key("small.css"):   {Body: bytes.Repeat([]byte("body { color: #123456; }\n"), 40), ContentType: "text/css; charset=utf-8"},
		key("large.css"):   {Body: bytes.Repeat([]byte("body { color: #123456; }\n"), 1000), ContentType: "text/css; charset=utf-8"},
		key("favicon.ico"): {Body: append([]byte{0, 0, 1, 0}, bytes.Repeat([]byte{7}, 4000)...), ContentType: "image/vnd.microsoft.icon"},
		key("logo.png"):    {Body: bytes.Repeat([]byte{9}, 20000), ContentType: "image/png"},
		key("new.css"):     {Body: bytes.Repeat([]byte("body { color: #123456; }\n"), 40), ContentType: "text/css; charset=utf-8"},
		key("new.ico"):     {Body: append([]byte{0, 0, 1, 0}, bytes.Repeat([]byte{7}, 4000)...), ContentType: "image/vnd.microsoft.icon"},
		key("README.md"):   {Body: bytes.Repeat([]byte("# Read me\n"), 40), ContentType: "text/markdown; charset=utf-8"},
	})
	const upgraded = "Access-Control-Allow-Origin, Cache-Control, X-Content-Type-Options, Vary, Content-Security-Policy, X-Frame-Options, Etag, Rndr-Id, Server, Strict-Transport-Security, Cf-Cache-Status"
	for _, row := range []struct{ path, fetched, stored, upgrade string }{
		{"/small.css", upgraded,
			"Access-Control-Allow-Origin, Cache-Control, X-Frame-Options, X-Content-Type-Options, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Vary, Cf-Cache-Status",
			upgraded},
		{"/large.css",
			"Access-Control-Allow-Origin, Cache-Control, X-Content-Type-Options, Vary, X-Frame-Options, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Cf-Cache-Status",
			"Access-Control-Allow-Origin, Cache-Control, X-Frame-Options, X-Content-Type-Options, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Vary, Cf-Cache-Status",
			"Access-Control-Allow-Origin, Cache-Control, X-Content-Type-Options, Vary, X-Frame-Options, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Cf-Cache-Status"},
		{"/favicon.ico",
			"Access-Control-Allow-Origin, Cache-Control, X-Frame-Options, X-Content-Type-Options, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Vary, Cf-Cache-Status",
			"Access-Control-Allow-Origin, Cache-Control, X-Frame-Options, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, Cf-Cache-Status",
			upgraded},
		{"/logo.png",
			"Access-Control-Allow-Origin, Cache-Control, X-Frame-Options, X-Content-Type-Options, Content-Disposition, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Vary, Cf-Cache-Status",
			"Access-Control-Allow-Origin, Cache-Control, X-Frame-Options, Content-Disposition, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, Cf-Cache-Status",
			"Access-Control-Allow-Origin, Cache-Control, X-Content-Type-Options, Vary, Content-Disposition, Content-Security-Policy, X-Frame-Options, Etag, Rndr-Id, Server, Strict-Transport-Security, Cf-Cache-Status"},
	} {
		for _, ask := range []struct {
			what, status, want string
			header             http.Header
		}{
			{"fetched", "MISS", row.fetched, http.Header{}},
			{"stored", "HIT", row.stored, http.Header{}},
			{"to an Upgrade", "MISS", row.upgrade, http.Header{"Upgrade": {"foo"}}},
		} {
			ask.header.Set("If-None-Match", "*")
			rec := doWith(h, http.MethodGet, row.path, ask.header)
			got := rec.Header().Get(edgeOrderHeader)
			if rec.Code != http.StatusNotModified || rec.Header().Get(cacheStatusKey) != ask.status || got != ask.want {
				t.Errorf("%s, %s: %d %s\n got %s\nwant %s, %s", row.path, ask.what, rec.Code, rec.Header().Get(cacheStatusKey), got, ask.status, ask.want)
			}
		}
	}

	const file = "Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, X-Frame-Options"
	for _, row := range []struct {
		what, method, path string
		header             http.Header
		want               string
	}{
		// Render's origin names the length of the small file's Brotli alone,
		// and cf-cache-status leads only there.
		{"a small file, fetched, decoded", "GET", "/small.css", http.Header{"Upgrade": {"foo"}},
			"Access-Control-Allow-Origin, Cache-Control, Cf-Cache-Status, Etag, Content-Security-Policy, " + file},
		{"a large file, fetched, decoded", "GET", "/large.css", http.Header{"Upgrade": {"foo"}},
			"Access-Control-Allow-Origin, Cache-Control, Etag, Content-Security-Policy, " + file + ", Cf-Cache-Status"},
		{"a stored file, gzipped", "GET", "/large.css", http.Header{"Accept-Encoding": {"gzip"}},
			"Access-Control-Allow-Origin, Cache-Control, Etag, Content-Security-Policy, " + file + ", Cf-Cache-Status, Content-Encoding"},
		{"a stored file in Brotli, its ETag strong", "GET", "/small.css", http.Header{"Accept-Encoding": {"br"}},
			"Access-Control-Allow-Origin, Cache-Control, Content-Encoding, Content-Security-Policy, Etag, " + file + ", Accept-Ranges, Cf-Cache-Status"},
		{"an icon, fetched, gzipped", "GET", "/favicon.ico", http.Header{"Accept-Encoding": {"gzip"}, "Upgrade": {"foo"}},
			"Access-Control-Allow-Origin, Cache-Control, Etag, Content-Security-Policy, " + file + ", Cf-Cache-Status, Content-Encoding"},
		{"a range", "GET", "/logo.png", http.Header{"Range": {"bytes=0-9"}},
			"Access-Control-Allow-Origin, Cache-Control, Content-Range, Content-Disposition, Content-Security-Policy, Etag, " + file + ", Cf-Cache-Status"},
		// Cloudflare puts the weak ETag of a HEAD it fetches after the
		// origin's fields, but not to an Upgrade (w8-routine/586).
		{"HEAD of an icon, fetched, gzipped", "HEAD", "/new.ico", http.Header{"Accept-Encoding": {"gzip"}},
			"Access-Control-Allow-Origin, Cache-Control, Content-Security-Policy, " + file + ", Etag, Cf-Cache-Status, Content-Encoding"},
		{"the same to an Upgrade", "HEAD", "/favicon.ico", http.Header{"Accept-Encoding": {"gzip"}, "Upgrade": {"foo"}},
			"Access-Control-Allow-Origin, Cache-Control, Etag, Content-Security-Policy, " + file + ", Cf-Cache-Status, Content-Encoding"},
		// The last field takes the Content-Type's place in a 416 where a 304
		// fills a third one (w8-routine/586).
		{"a small file's 416, fetched", "GET", "/new.css", http.Header{"Accept-Encoding": {"br"}, "Range": {"bytes=99999-"}},
			"Access-Control-Allow-Origin, Cache-Control, Content-Range, X-Frame-Options, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, Cf-Cache-Status"},
		{"a small file's 416, stored", "GET", "/new.css", http.Header{"Accept-Encoding": {"br"}, "Range": {"bytes=99999-"}},
			"Access-Control-Allow-Origin, Cache-Control, Content-Range, Content-Security-Policy, Etag, " + file + ", Cf-Cache-Status"},
		{"a Markdown file's 416, fetched", "GET", "/README.md", http.Header{"Range": {"bytes=99999-"}},
			"Access-Control-Allow-Origin, Cache-Control, Content-Range, Content-Security-Policy, Etag, " + file + ", Cf-Cache-Status"},
		{"the same to an Upgrade", "GET", "/README.md", http.Header{"Range": {"bytes=99999-"}, "Upgrade": {"foo"}},
			"Access-Control-Allow-Origin, Cache-Control, Content-Range, X-Frame-Options, Content-Security-Policy, Etag, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, Cf-Cache-Status"},
	} {
		if got := doWith(h, row.method, row.path, row.header).Header().Get(edgeOrderHeader); got != row.want {
			t.Errorf("%s: %s %s\n got %s\nwant %s", row.what, row.method, row.path, got, row.want)
		}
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

// TestAStoredCopysCacheControlIsListedByItsAge is w8-routine/559: Render's
// hosts write the Cache-Control of a file their cache fetched, and of the copy
// it stores, in Cloudflare's own spelling for 300 seconds, and then, the copy
// revalidated, as the origin sent it, cache-control, whatever lifetime a
// header rule names and whether or not it forbids storing (57 files of eleven
// .onrender.com sites, and 137 under no-store, no-cache or a zero lifetime,
// captured 2026-12-29; docs/render-artifacts/edge-headers.md § An answer's
// field names). The rest of the order does not move.
func TestAStoredCopysCacheControlIsListedByItsAge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		icon := append([]byte{0, 0, 1, 0}, bytes.Repeat([]byte{7}, 4000)...)
		css := []byte(strings.Repeat("body { color: #123456; }\n", 40))
		h, _ := newTestHandler(t, Site{NoSPAFallback: true, Headers: []StaticHeader{
			{Path: "/hashed.css", Name: "Cache-Control", Value: "public, max-age=31536000, immutable"},
			{Path: "/private.css", Name: "cache-control", Value: "private"},
			{Path: "/varied.css", Name: "Vary", Value: "Origin"},
		}}, map[string]Object{
			key("app.css"):     {Body: css, ContentType: "text/css; charset=utf-8"},
			key("hashed.css"):  {Body: css, ContentType: "text/css; charset=utf-8"},
			key("private.css"): {Body: css, ContentType: "text/css; charset=utf-8"},
			key("varied.css"):  {Body: css, ContentType: "text/css; charset=utf-8"},
			key("favicon.ico"): {Body: icon, ContentType: "image/vnd.microsoft.icon"},
			key("404.html"):    {Body: []byte("<p>not here</p>"), ContentType: "text/html"},
		})
		type answer struct{ status, cacheControl, rest string }
		read := func(method, path string, code int, header http.Header) answer {
			t.Helper()
			rec := doWith(h, method, path, header)
			if rec.Code != code {
				t.Errorf("%s %s %v => %d, want %d", method, path, header, rec.Code, code)
			}
			name, rest, _ := strings.Cut(rec.Header().Get(edgeOrderHeader), ", ")
			return answer{rec.Header().Get("Cf-Cache-Status"), name, rest}
		}
		shapes := []struct {
			method, path string
			header       http.Header
			code         int
		}{
			{"GET", "/app.css", http.Header{}, 200},
			{"GET", "/app.css", http.Header{"Accept-Encoding": {"gzip"}}, 200},
			{"GET", "/app.css", http.Header{"Accept-Encoding": {"gzip, deflate, br, zstd"}}, 200},
			{"HEAD", "/app.css", http.Header{}, 200},
			{"GET", "/app.css", http.Header{"If-None-Match": {"*"}}, 304},
			{"GET", "/favicon.ico", http.Header{"Range": {"bytes=0-9"}}, 206},
			{"GET", "/favicon.ico", http.Header{"Range": {"bytes=9000-"}}, 416},
			{"GET", "/hashed.css", http.Header{}, 200},
			{"GET", "/private.css", http.Header{}, 200},
		}
		for _, path := range []string{"/app.css", "/favicon.ico", "/hashed.css", "/private.css"} {
			if got := read("GET", path, 200, nil); got.status != "MISS" || got.cacheControl != "Cache-Control" {
				t.Errorf("%s, fetched: %+v, want MISS with Cache-Control", path, got)
			}
		}
		fresh := make([]answer, len(shapes))
		stored := time.Now()
		for _, age := range []time.Duration{0, 299 * time.Second, 300 * time.Second, 24 * time.Hour} {
			time.Sleep(time.Until(stored.Add(age)))
			want := "Cache-Control"
			if age >= 300*time.Second {
				want = "cache-control"
			}
			for i, s := range shapes {
				got := read(s.method, s.path, s.code, s.header)
				if age == 0 {
					fresh[i] = got
				}
				if got.status != "HIT" || got.cacheControl != want || got.rest != fresh[i].rest {
					t.Errorf("%s %s %v, %v old: %+v, want HIT with %s and then %s", s.method, s.path, s.header, age, got, want, fresh[i].rest)
				}
			}
		}
		// Only a stored copy's: a file no cache keeps and the 404.html page,
		// which this server's cache holds just as long, read BYPASS.
		for range 2 {
			for path, code := range map[string]int{"/varied.css": 200, "/missing": 404} {
				if got := read("GET", path, code, nil); got.status != "BYPASS" || got.cacheControl != "Cache-Control" {
					t.Errorf("%s: %+v, want BYPASS with Cache-Control", path, got)
				}
			}
			time.Sleep(time.Hour)
		}
	})
}
