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
	"net"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/notserving"
)

// w4/m703: every answer reads the CF-Cache-Status Render's static sites
// report (captured 2026-11-27): a file MISS when this request fetched it or is
// the first for it at its path (w8-routine/581), and HIT after that, HEAD, 304
// and 206 as the file, and BYPASS for a missing
// file, the 404.html page, a route redirect and an error, but MISS for a HEAD
// of a missing path answered since its last such HEAD (w8-routine/547);
// DYNAMIC for any other method. A header rule naming the header changes
// nothing.
func TestEveryAnswerReadsRendersCacheStatus(t *testing.T) {
	rule := StaticHeader{Path: "/*", Name: "cf-cache-status", Value: "FORGED"}
	h, origin := newTestHandler(t, Site{
		NoSPAFallback: true,
		Headers:       []StaticHeader{rule},
		Routes: []StaticRoute{
			{Type: "redirect", Source: "/old", Destination: "/new"},
			{Type: "redirect", Source: "/ext/*", Destination: "https://cdn.example.com/ext/*"},
			{Type: "rewrite", Source: "/app/*", Destination: "/index.html"},
		},
	}, map[string]Object{
		key("index.html"):    {Body: []byte("<h1>home</h1>"), ContentType: "text/html"},
		key("404.html"):      {Body: []byte("<h1>gone</h1>"), ContentType: "text/html"},
		key("favicon.ico"):   {Body: append([]byte{0, 0, 1, 0}, make([]byte, 64)...), ContentType: "image/vnd.microsoft.icon"},
		key("broken/a.json"): {Body: []byte("{}"), ContentType: "application/json"},
	})
	origin.errs[key("broken/a.json")] = errFakeOrigin
	for i, tc := range []struct {
		method, path string
		header       http.Header
		code         int
		status       string
	}{
		{http.MethodGet, "/", nil, 200, "MISS"},
		{http.MethodGet, "/", nil, 200, "HIT"},
		{http.MethodHead, "/index.html", nil, 200, "MISS"},
		{http.MethodGet, "/index.html", nil, 200, "HIT"},
		{http.MethodHead, "/favicon.ico", nil, 200, "MISS"},
		{http.MethodGet, "/favicon.ico", http.Header{"Range": {"bytes=0-3"}}, 206, "HIT"},
		{http.MethodGet, "/app/deep/link", nil, 200, "MISS"},
		{http.MethodGet, "/app/deep/link", nil, 200, "HIT"},
		// w8-routine/580: Render's CDN answers no request with an Upgrade
		// from its stored copy, which still answers the next.
		{http.MethodGet, "/", http.Header{"Upgrade": {"websocket"}}, 200, "MISS"},
		{http.MethodHead, "/", http.Header{"Upgrade": {"foo"}}, 200, "MISS"},
		{http.MethodGet, "/", nil, 200, "HIT"},
		{http.MethodGet, "/missing.png", http.Header{"Upgrade": {"foo"}}, 404, "BYPASS"},
		{http.MethodPost, "/", http.Header{"Upgrade": {"foo"}}, 200, "DYNAMIC"},
		{http.MethodHead, "/missing.png", nil, 404, "BYPASS"},
		{http.MethodGet, "/missing.png", nil, 404, "BYPASS"},
		{http.MethodHead, "/missing.png", http.Header{"Upgrade": {"foo"}}, 404, "BYPASS"},
		{http.MethodHead, "/missing.png", nil, 404, "MISS"},
		{http.MethodHead, "/missing.png", nil, 404, "BYPASS"},
		{http.MethodGet, "/old", nil, 301, "BYPASS"},
		{http.MethodGet, "/ext/a.png", nil, 301, "BYPASS"},
		{http.MethodGet, "/broken/a.json", nil, 502, "BYPASS"},
		{http.MethodGet, "/.git/config", nil, 404, "BYPASS"},
		{http.MethodPost, "/", nil, 200, "DYNAMIC"},
		{http.MethodPost, "/old", nil, 200, "DYNAMIC"},
		{http.MethodDelete, "/old", nil, 200, "DYNAMIC"},
		{http.MethodDelete, "/ext/a.png", nil, 301, "DYNAMIC"},
		{http.MethodOptions, "/missing.png", nil, 200, "DYNAMIC"},
	} {
		rec := doWith(h, tc.method, tc.path, tc.header)
		if rec.Code != tc.code || rec.Header().Values("Cf-Cache-Status")[0] != tc.status || len(rec.Header().Values("Cf-Cache-Status")) != 1 {
			t.Errorf("#%d %s %s: %d CF-Cache-Status %q, want %d %s", i, tc.method, tc.path, rec.Code, rec.Header().Values("Cf-Cache-Status"), tc.code, tc.status)
		}
	}
	etag := do(h, http.MethodGet, "/").Header().Get("Etag")
	if rec := doWith(h, http.MethodGet, "/", http.Header{"If-None-Match": {etag}}); rec.Code != 304 || rec.Header().Get("Cf-Cache-Status") != "HIT" {
		t.Errorf("a matching If-None-Match: %d %q, want 304 HIT", rec.Code, rec.Header().Get("Cf-Cache-Status"))
	}
}

// errFakeOrigin is a transient origin failure, never cached.
var errFakeOrigin = &net.OpError{Op: "dial", Err: net.UnknownNetworkError("down")}

// w4/m703: a site with no 404.html and the implicit SPA fallback answers its
// bare 404 with BYPASS, and its fallback page as the file it is.
func TestBareNotFoundAndSPAFallbackReadTheirStatus(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("index.html"): {Body: []byte("<h1>home</h1>"), ContentType: "text/html"},
	})
	for i, tc := range []struct{ path, status string }{
		{"/missing.png", "BYPASS"}, {"/deep/link", "MISS"}, {"/deep/link", "HIT"}, {"/other/link", "MISS"},
	} {
		if got := do(h, http.MethodGet, tc.path).Header().Get("Cf-Cache-Status"); got != tc.status {
			t.Errorf("#%d %s: %q, want %s", i, tc.path, got, tc.status)
		}
	}
}

// w8-routine/564: a file reads MISS, then HIT, whatever its Cache-Control
// says, as Render's edge stores one under no-store, no-cache, private or a
// zero lifetime too. What Render's was not read on, a Set-Cookie, a Vary past
// Accept-Encoding, a CDN-Cache-Control that forbids storing and an expired
// Expires no lifetime overrides, reads BYPASS both times (w4/m703, w2/m766).
func TestAFilesCacheControlNeverOptsItOut(t *testing.T) {
	rule := func(name, value string) StaticHeader { return StaticHeader{Path: "/*", Name: name, Value: value} }
	const stored, bypass = "MISS,HIT,HIT,HIT", "BYPASS,BYPASS,BYPASS,BYPASS"
	for _, tc := range []struct {
		name     string
		headers  []StaticHeader
		statuses string
	}{
		{"no rule", nil, stored},
		{"always revalidate", []StaticHeader{rule("Cache-Control", "public, max-age=0, must-revalidate")}, stored},
		{"no shared lifetime", []StaticHeader{rule("Cache-Control", "public, max-age=0, must-revalidate, s-maxage=0")}, stored},
		{"no-cache", []StaticHeader{rule("Cache-Control", "no-cache")}, stored},
		{"no-store", []StaticHeader{rule("Cache-Control", "no-store")}, stored},
		{"no-cache, no-store", []StaticHeader{rule("Cache-Control", "no-cache, no-store, must-revalidate")}, stored},
		{"private", []StaticHeader{rule("Cache-Control", "private, max-age=31536000")}, stored},
		{"a year", []StaticHeader{rule("Cache-Control", "public, max-age=31536000, immutable")}, stored},
		{"no-store beside a CDN-Cache-Control that stores", []StaticHeader{
			rule("CDN-Cache-Control", "max-age=60"), rule("Cache-Control", "no-store"),
		}, stored},
		{"no-store beside a CDN-Cache-Control with no say", []StaticHeader{
			rule("CDN-Cache-Control", "public"), rule("Cache-Control", "no-store"),
		}, stored},
		{"an expired Expires beside the default Cache-Control", []StaticHeader{rule("Expires", "0")}, stored},
		{"an expired Expires beside a lifetime", []StaticHeader{
			rule("Cache-Control", "public, max-age=60"), rule("Expires", "0"),
		}, stored},

		{"an expired Expires beside no lifetime", []StaticHeader{
			rule("Cache-Control", "public"), rule("Expires", "Thu, 01 Jan 1970 00:00:00 GMT"),
		}, bypass},
		{"an expired Expires beside no-store", []StaticHeader{
			rule("Cache-Control", "no-cache, no-store, must-revalidate"), rule("Expires", "0"),
		}, bypass},
		{"a CDN-Cache-Control that forbids storing", []StaticHeader{
			rule("CDN-Cache-Control", "no-store"), rule("Cache-Control", "public, max-age=3600"),
		}, bypass},
		{"a CDN-Cache-Control and a Cache-Control that forbid it", []StaticHeader{
			rule("CDN-Cache-Control", "no-store"), rule("Cache-Control", "no-store"),
		}, bypass},
		{"a Vary past Accept-Encoding", []StaticHeader{rule("Vary", "Origin")}, bypass},
		{"a Vary past Accept-Encoding beside no-store", []StaticHeader{
			rule("Vary", "Origin"), rule("Cache-Control", "no-store"),
		}, bypass},
		{"a Set-Cookie", []StaticHeader{rule("Set-Cookie", "a=b")}, bypass},
		{"a Set-Cookie beside a zero lifetime", []StaticHeader{
			rule("Set-Cookie", "a=b"), rule("Cache-Control", "public, max-age=0"),
		}, bypass},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newTestHandler(t, Site{Headers: tc.headers}, map[string]Object{
				key("app.js"): {Body: []byte("console.log(1)"), ContentType: "text/javascript"},
			})
			first := do(h, http.MethodGet, "/app.js")
			inm := http.Header{"If-None-Match": {first.Header().Get("Etag")}}
			var got []string
			for _, rec := range []*httptest.ResponseRecorder{
				first,
				do(h, http.MethodGet, "/app.js"),
				do(h, http.MethodHead, "/app.js"),
				doWith(h, http.MethodGet, "/app.js", inm),
			} {
				got = append(got, rec.Header().Get("Cf-Cache-Status"))
				for _, rule := range tc.headers {
					if rule.Name == "Cache-Control" && rec.Header().Get("Cache-Control") != rule.Value {
						t.Errorf("Cache-Control %q, want the rule's %q", rec.Header().Get("Cache-Control"), rule.Value)
					}
				}
			}
			if strings.Join(got, ",") != tc.statuses {
				t.Errorf("read twice, with HEAD and with If-None-Match: %v, want %s", got, tc.statuses)
			}
		})
	}
}

// w4/m703: an object evicted from the cache between two reads is fetched
// again, and reads MISS again.
func TestAnEvictedFileReadsMissAgain(t *testing.T) {
	h, origin := newTestHandler(t, Site{}, map[string]Object{
		key("index.html"): {Body: []byte("<h1>home</h1>"), ContentType: "text/html"},
	})
	read := func() string { return do(h, http.MethodGet, "/").Header().Get("Cf-Cache-Status") }
	first, second := read(), read()
	h.cache = newCache(1 << 20) // every entry evicted
	statuses := []string{first, second, read()}
	if strings.Join(statuses, ",") != "MISS,HIT,MISS" || origin.gets[key("index.html")] != 2 {
		t.Fatalf("statuses %v after %d origin reads, want MISS,HIT,MISS after 2", statuses, origin.gets[key("index.html")])
	}
}

// w4/m703: requests that wait on another's origin fetch read it as fetched,
// MISS, like the request that started it; the next reads HIT.
func TestACollapsedFetchReadsMissForEveryWaiter(t *testing.T) {
	origin := &blockingOrigin{release: make(chan struct{}), entered: make(chan string, 16), body: []byte("home")}
	h := newConcurrentHandler(origin, nil)
	const n = 8
	statuses := make([]string, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Go(func() {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodGet, "http://"+testHost+"/", nil)
			h.ServeHTTP(rec, req)
			statuses[i] = rec.Header().Get("Cf-Cache-Status")
		})
	}
	<-origin.entered
	time.Sleep(100 * time.Millisecond) // the rest join the open fetch
	close(origin.release)
	wg.Wait()
	for i, got := range statuses {
		if got != "MISS" {
			t.Errorf("request %d: %q, want MISS", i, got)
		}
	}
	if origin.total.Load() != 1 {
		t.Fatalf("%d origin fetches, want the one collapsed fetch", origin.total.Load())
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://"+testHost+"/", nil))
	if got := rec.Header().Get("Cf-Cache-Status"); got != "HIT" {
		t.Fatalf("the next read: %q, want HIT", got)
	}
}

// w4/m703, w4/755, w9/m788: an owner-suspended site's answer reads
// suspend-by-user, BYPASS + Vary: Accept-Encoding to GET/HEAD (DYNAMIC to
// POST), and Render's 256-byte owner HTML page; a platform-suspended site reads
// suspend, DYNAMIC, and Render's 243-byte platform HTML page for every method,
// with no Retry-After or Cache-Control, whatever custom header rules say.
func TestASuspendedSiteReadsBypass(t *testing.T) {
	rules := []StaticHeader{
		{Path: "/*", Name: "CF-Cache-Status", Value: "HIT"},
		{Path: "/*", Name: "X-Render-Routing", Value: "forged"},
		{Path: "/*", Name: "Retry-After", Value: "60"},
		{Path: "/*", Name: "Cache-Control", Value: "public, max-age=300"},
	}
	for _, tc := range []struct {
		name              string
		platformSuspended bool
		method            string
		wantRouting       string
		wantCache         string
		wantVary          string
		wantPage          string
	}{
		{"owner GET", false, http.MethodGet, "suspend-by-user", "BYPASS", "Accept-Encoding", notserving.SuspendedPage},
		{"owner HEAD", false, http.MethodHead, "suspend-by-user", "BYPASS", "Accept-Encoding", notserving.SuspendedPage},
		{"owner POST", false, http.MethodPost, "suspend-by-user", "DYNAMIC", "", notserving.SuspendedPage},
		{"platform GET", true, http.MethodGet, "suspend", "DYNAMIC", "", notserving.PlatformSuspendedPage},
		{"platform HEAD", true, http.MethodHead, "suspend", "DYNAMIC", "", notserving.PlatformSuspendedPage},
		{"platform POST", true, http.MethodPost, "suspend", "DYNAMIC", "", notserving.PlatformSuspendedPage},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newTestHandler(t, Site{Unavailable: true, PlatformSuspended: tc.platformSuspended, Headers: rules}, nil)
			rec := do(h, tc.method, "/")
			wantBody := tc.wantPage
			if tc.method == http.MethodHead {
				wantBody = ""
			}
			if rec.Code != http.StatusServiceUnavailable ||
				rec.Header().Get("Cf-Cache-Status") != tc.wantCache ||
				rec.Header().Get("X-Render-Routing") != tc.wantRouting ||
				rec.Header().Get("Vary") != tc.wantVary ||
				rec.Header().Get("Retry-After") != "" ||
				rec.Header().Get("Cache-Control") != "" ||
				rec.Header().Get("Content-Type") != "text/html; charset=utf-8" ||
				rec.Body.String() != wantBody {
				t.Errorf("%s: %d cache=%q routing=%q vary=%q retry=%q cc=%q ct=%q body=%q",
					tc.method, rec.Code, rec.Header().Get("Cf-Cache-Status"), rec.Header().Get("X-Render-Routing"),
					rec.Header().Get("Vary"), rec.Header().Get("Retry-After"), rec.Header().Get("Cache-Control"),
					rec.Header().Get("Content-Type"), rec.Body.String())
			}
		})
	}
}

// An external rewrite's answer reads as any other the site's origin does not
// store, whatever its destination or a rule sent, a 200 a shared cache may store
// included: BYPASS to a GET and a HEAD, on 116 of 116 rewrites on Render, and
// DYNAMIC to another method (captured 2026-12-31, w8-routine/593).
func TestAnExternalRewriteReadsBypass(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("CF-Cache-Status", "HIT")
		w.Header().Set("Cache-Control", "public, max-age=3600")
		_, _ = w.Write([]byte("api"))
	}))
	defer upstream.Close()
	site := externalSite(upstream.URL + "/v1/*")
	site.Headers = []StaticHeader{{Path: "/*", Name: "CF-Cache-Status", Value: "MISS"}}
	h, _ := newTestHandler(t, site, nil)
	h.external = newExternalProxy(func(net.IP) bool { return false })
	for _, tc := range []struct{ method, want string }{
		{http.MethodGet, "BYPASS"}, {http.MethodGet, "BYPASS"}, {http.MethodHead, "BYPASS"},
		{http.MethodPost, "DYNAMIC"}, {http.MethodPut, "DYNAMIC"}, {http.MethodOptions, "DYNAMIC"},
	} {
		rec := do(h, tc.method, "/api/users")
		if got := rec.Header().Values("Cf-Cache-Status"); rec.Code != http.StatusOK || !slices.Equal(got, []string{tc.want}) {
			t.Errorf("%s: %d %q, want 200 %s", tc.method, rec.Code, got, tc.want)
		}
	}
}
