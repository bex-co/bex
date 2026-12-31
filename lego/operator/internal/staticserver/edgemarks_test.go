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
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// anyHostResolver serves the site it points at on every host.
type anyHostResolver struct{ site *Site }

func (r anyHostResolver) Resolve(string) (Site, bool) { return *r.site, true }

// newAnyHostHandler serves site over objs on every host, and returns with it a
// request to one of them.
func newAnyHostHandler(site *Site, objs map[string]Object) (h *Handler, origin *fakeOrigin, ask func(host, method, path string, header http.Header) *httptest.ResponseRecorder) {
	site.AppID, site.Revision, site.NoSPAFallback = appID, rev, true
	origin = newFakeOrigin(objs)
	h = New(anyHostResolver{site}, origin, 1<<20)
	return h, origin, func(host, method, path string, header http.Header) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, "http://"+host+path, nil)
		if header != nil {
			req.Header = header
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec
	}
}

// w8-routine/581: Render's edge stores a file by the host and the path it is
// asked for, so each reads MISS once, whatever other host, port or path has
// read the file, while the store is asked for it once. Rows as captured
// 2026-12-30 on vue, delsol-clock, whatseasonisitinhorizon and
// v5-chriskrycho-com .onrender.com and the last three's custom domains
// (docs/render-artifacts/edge-headers.md).
func TestEachHostAndPathOfAFileReadsMissOnce(t *testing.T) {
	_, origin, ask := newAnyHostHandler(&Site{Routes: []StaticRoute{
		{Type: "rewrite", Source: "/*", Destination: "/index.html"},
	}}, map[string]Object{
		key("index.html"):  {Body: []byte("<h1>home</h1>"), ContentType: "text/html"},
		key("icons/a.png"): {Body: []byte("png"), ContentType: "image/png"},
		key("b-c,d.png"):   {Body: []byte("png"), ContentType: "image/png"},
	})
	const custom = "www.example.com"
	upgrade := http.Header{"Upgrade": {"foo"}}
	tag := ask("tag."+custom, http.MethodGet, "/icons/a.png", nil).Header().Get("Etag")
	for i, tc := range []struct {
		host, method, path string
		header             http.Header
		code               int
		status             string
	}{
		{testHost, "GET", "/icons/a.png", nil, 200, "MISS"},
		{testHost, "GET", "/icons/a.png", nil, 200, "HIT"},
		{custom, "GET", "/icons/a.png", nil, 200, "MISS"},
		{custom, "GET", "/icons/a.png", nil, 200, "HIT"},
		{testHost, "GET", "/icons/a.png", nil, 200, "HIT"},
		{testHost + ":8081", "GET", "/icons/a.png", nil, 200, "MISS"},
		{testHost + ":8081", "GET", "/icons/a.png", nil, 200, "HIT"},
		{testHost + ":08081", "GET", "/icons/a.png", nil, 200, "MISS"},

		// Each Origin named has a copy of its own (w8-routine/597).
		{testHost, "GET", "/icons/a.png", http.Header{"Origin": {"https://a.example"}}, 200, "MISS"},
		{testHost, "GET", "/icons/a.png", http.Header{"Origin": {"https://b.example"}}, 200, "MISS"},
		{testHost, "GET", "/icons/a.png", http.Header{"Origin": {"https://a.example"}}, 200, "HIT"},
		{testHost, "GET", "/icons/a.png", nil, 200, "HIT"},

		// Every first request but one with an Upgrade stores the copy.
		{testHost + ":1", "HEAD", "/icons/a.png", nil, 200, "MISS"},
		{testHost + ":1", "GET", "/icons/a.png", nil, 200, "HIT"},
		{testHost + ":2", "GET", "/icons/a.png", http.Header{"Range": {"bytes=0-1"}}, 206, "MISS"},
		{testHost + ":2", "GET", "/icons/a.png", nil, 200, "HIT"},
		{testHost + ":3", "GET", "/icons/a.png", http.Header{"If-None-Match": {tag}}, 304, "MISS"},
		{testHost + ":3", "GET", "/icons/a.png", http.Header{"If-None-Match": {tag}}, 304, "HIT"},
		{testHost + ":4", "GET", "/icons/a.png", upgrade, 200, "MISS"},
		{testHost + ":4", "GET", "/icons/a.png", nil, 200, "MISS"},
		{testHost + ":4", "GET", "/icons/a.png", upgrade, 200, "MISS"},
		{testHost + ":4", "GET", "/icons/a.png", nil, 200, "HIT"},

		// The path as asked for, not the file it names.
		{testHost, "GET", "/", nil, 200, "MISS"},
		{testHost, "GET", "/index.html", nil, 200, "MISS"},
		{testHost, "GET", "/deep/a", nil, 200, "MISS"},
		{testHost, "GET", "/deep/a", nil, 200, "HIT"},
		{testHost, "GET", "/deep/a/", nil, 200, "MISS"},
		{testHost, "GET", "/deep/b", nil, 200, "MISS"},
		{testHost, "GET", "/icons/a.png%20", nil, 200, "MISS"},

		// Spellings of one path share a copy; a reserved byte's encoding is
		// another path, though the file is the same.
		{testHost, "GET", "/icons/a.png?x=1", nil, 200, "HIT"},
		{testHost, "GET", "//icons/a.png", nil, 200, "HIT"},
		{testHost, "GET", "/icons/./a.png", nil, 200, "HIT"},
		{testHost, "GET", "/x/../icons//a.png", nil, 200, "HIT"},
		{testHost, "GET", "/%69cons/a%2Epng", nil, 200, "HIT"},
		{testHost, "GET", "/icons%2Fa.png", nil, 200, "MISS"},
		{testHost, "GET", "/icons%2fa.png", nil, 200, "HIT"},
		{testHost, "GET", "/b-c,d.png", nil, 200, "MISS"},
		{testHost, "GET", "/b-c%2cd.png", nil, 200, "MISS"},
		{testHost, "GET", "/b%2dc%2Cd.png", nil, 200, "HIT"},
	} {
		rec := ask(tc.host, tc.method, tc.path, tc.header)
		if got := rec.Header().Get("Cf-Cache-Status"); rec.Code != tc.code || got != tc.status {
			t.Errorf("#%d %s %s%s %v: %d %s, want %d %s", i, tc.method, tc.host, tc.path, tc.header, rec.Code, got, tc.code, tc.status)
		}
	}
	for _, name := range []string{"index.html", "icons/a.png", "b-c,d.png"} {
		if n := origin.gets[key(name)]; n != 1 {
			t.Errorf("%s was fetched %d times, want once for every host and path", name, n)
		}
	}
}

// w8-routine/581: a deploy leaves Render's edge no copy under any host, so
// each host and path of the new revision reads MISS again.
func TestANewRevisionReadsMissOnEveryHost(t *testing.T) {
	site := &Site{}
	_, origin, ask := newAnyHostHandler(site, map[string]Object{key("app.css"): {Body: []byte("a{}"), ContentType: "text/css"}})
	read := func() (statuses []string) {
		for _, host := range []string{testHost, "www.example.com", testHost, "www.example.com"} {
			statuses = append(statuses, ask(host, http.MethodGet, "/app.css", nil).Header().Get("Cf-Cache-Status"))
		}
		return statuses
	}
	want := []string{"MISS", "MISS", "HIT", "HIT"}
	if got := read(); !slices.Equal(got, want) {
		t.Fatalf("the first revision read %v, want %v", got, want)
	}
	site.Revision = "rev-4"
	origin.objs[site.keyFor("/app.css")] = Object{Body: []byte("b{}"), ContentType: "text/css"}
	if got := read(); !slices.Equal(got, want) {
		t.Fatalf("the next revision read %v, want %v", got, want)
	}
}

// w8-routine/581: each host's copy has an age of its own, from the request that
// stored it, and starts again when the file has to be fetched again. The
// Cache-Control of a copy 300 seconds old is listed as revalidated
// (w8-routine/559).
func TestEachHostsCopyHasItsOwnAge(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h, _, ask := newAnyHostHandler(&Site{}, map[string]Object{key("app.css"): {Body: []byte("a{}"), ContentType: "text/css"}})
		const custom = "www.example.com"
		read := func(host string) string {
			hdr := ask(host, http.MethodGet, "/app.css", nil).Header()
			cacheControl, _, _ := strings.Cut(hdr.Get(edgeOrderHeader), ",")
			return hdr.Get("Cf-Cache-Status") + " " + cacheControl
		}
		start := time.Now()
		for _, tc := range []struct {
			at      time.Duration
			evict   bool
			onbex   string
			customs string
		}{
			{0, false, "MISS Cache-Control", ""},
			{200 * time.Second, false, "HIT Cache-Control", "MISS Cache-Control"},
			{300 * time.Second, false, "HIT cache-control", "HIT Cache-Control"},
			{500 * time.Second, false, "HIT cache-control", "HIT cache-control"},
			{600 * time.Second, true, "MISS Cache-Control", "HIT cache-control"},
			{700 * time.Second, false, "HIT Cache-Control", "HIT cache-control"},
		} {
			time.Sleep(time.Until(start.Add(tc.at)))
			if tc.evict {
				h.cache = newCache(1 << 20)
			}
			if got := read(testHost); got != tc.onbex {
				t.Errorf("%s after %v: %s, want %s", testHost, tc.at, got, tc.onbex)
			}
			if tc.customs == "" {
				continue
			}
			if got := read(custom); got != tc.customs {
				t.Errorf("%s after %v: %s, want %s", custom, tc.at, got, tc.customs)
			}
		}
	})
}

// w8-routine/581: a missing path's mark (w8-routine/547) is its host's, port
// included: a GET under one leaves the next HEAD under another its first
// (captured 2026-12-30 on wc3v, delsol-clock and whatseasonisitinhorizon
// .onrender.com).
func TestAMissingPathIsMarkedPerHost(t *testing.T) {
	_, _, ask := newAnyHostHandler(&Site{}, nil)
	const a, b = testHost + ":8081", testHost + ":8082"
	for i, tc := range []struct{ host, method, status string }{
		{a, "GET", "BYPASS"}, {b, "HEAD", "BYPASS"}, {b, "HEAD", "MISS"}, {a, "HEAD", "MISS"}, {a, "HEAD", "BYPASS"},
		{b, "GET", "BYPASS"}, {testHost, "HEAD", "BYPASS"}, {testHost, "HEAD", "MISS"},
	} {
		if got := ask(tc.host, tc.method, "/nope.png", nil).Header().Get("Cf-Cache-Status"); got != tc.status {
			t.Errorf("#%d %s %s: %s, want %s", i, tc.method, tc.host, got, tc.status)
		}
	}
}
