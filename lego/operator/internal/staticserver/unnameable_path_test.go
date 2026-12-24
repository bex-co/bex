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
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

// w8-routine/483: a path no object key can name (not UTF-8 once decoded, or
// holding a line feed) is answered as Render's static sites answer it, never
// with the store's refusal as a 502 "origin error". w8-routine/500: so is a
// path whose looked-up key is 950 bytes or longer.

// unnameableSiteObjs is a site with a page, a text file, an index, a 404 page
// and a UTF-8 name outside ASCII.
func unnameableSiteObjs() map[string]Object {
	return map[string]Object{
		key("index.html"):      htmlFile("home"),
		key("about.html"):      htmlFile("about"),
		key("404.html"):        htmlFile("missing"),
		key("docs/index.html"): htmlFile("docs"),
		key("llms.txt"):        {Body: []byte("llms"), ContentType: "text/plain"},
		key("café.txt"):        {Body: []byte("café"), ContentType: "text/plain"},
	}
}

// ruleHeaders are "/*" header rules, as wc3v.onrender.com has.
func ruleHeaders() []StaticHeader {
	return []StaticHeader{
		{Path: "/*", Name: "X-Frame-Options", Value: "SAMEORIGIN"},
		{Path: "/*", Name: "Referrer-Policy", Value: "strict-origin-when-cross-origin"},
	}
}

// assertNoUnnameableKey fails when the store was asked for a key it cannot
// name.
func assertNoUnnameableKey(t *testing.T, origin *fakeOrigin) {
	t.Helper()
	for k, n := range storeGets(origin) {
		if !utf8.ValidString(k) || strings.Contains(k, "\n") {
			t.Errorf("store asked %d times for %q, a key it cannot name", n, k)
		}
	}
}

// assertRendersEmpty200 checks Render's answer to a path that is not UTF-8
// (captured 2026-12-23 on vue.onrender.com, beeblog.onrender.com and
// wc3v.onrender.com): 200, no body, Content-Length: 0, Last-Modified now,
// Accept-Ranges, Vary, CF-Cache-Status MISS, and nothing else of a file's or
// the site's.
func assertRendersEmpty200(t *testing.T, what string, code int, hdr http.Header, body string) {
	t.Helper()
	if code != http.StatusOK || body != "" {
		t.Fatalf("%s = %d %q, want 200 with an empty body", what, code, body)
	}
	for name, want := range map[string]string{
		"Content-Length":  "0",
		"Accept-Ranges":   "bytes",
		"Vary":            "accept-encoding",
		"Cf-Cache-Status": "MISS",
	} {
		if got := hdr.Values(name); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %s = %q, want %q", what, name, got, want)
		}
	}
	if lm, err := http.ParseTime(hdr.Get("Last-Modified")); err != nil || time.Since(lm) > time.Minute || !strings.HasSuffix(hdr.Get("Last-Modified"), " GMT") {
		t.Errorf("%s: Last-Modified = %q, want this moment in GMT", what, hdr.Get("Last-Modified"))
	}
	for _, name := range []string{
		"Content-Type", "Cache-Control", "Etag", "X-Content-Type-Options", "Strict-Transport-Security",
		"X-Frame-Options", "Referrer-Policy", "X-Qa-Marker", "Content-Encoding",
	} {
		if got := hdr.Get(name); got != "" {
			t.Errorf("%s: %s = %q, want none", what, name, got)
		}
	}
}

var notUTF8Paths = []string{
	"/%ff", "/%fe", "/%80", "/%c3", "/%c3%28", "/%ed%a0%80", "/%f4%90%80%80",
	"/caf%e9.txt", "/assets/%ff.js", "/docs/%ff", "/%ff/", "/%ff?x=1", "/%ff%0a",
}

func TestAPathThatIsNotUTF8AnswersRendersEmpty200(t *testing.T) {
	for _, tc := range []struct {
		name     string
		site     Site
		manifest bool
	}{
		{name: "404.html site", site: Site{NoSPAFallback: true}},
		{name: "header rules", site: Site{NoSPAFallback: true, Headers: append(ruleHeaders(), markerHeaders()...)}},
		{name: "SPA rewrite", site: Site{NoSPAFallback: true, Routes: []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}}}},
		{name: "redirect rule", site: Site{NoSPAFallback: true, Routes: []StaticRoute{{Type: "redirect", Source: "/*", Destination: "/index.html"}}}},
		{name: "implicit SPA fallback", site: Site{}},
		{name: "manifest", site: Site{NoSPAFallback: true, Headers: ruleHeaders()}, manifest: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var h *Handler
			var origin *fakeOrigin
			if tc.manifest {
				h, origin = newManifestHandler(t, tc.site, unnameableSiteObjs())
			} else {
				h, origin = newTestHandler(t, tc.site, unnameableSiteObjs())
			}
			for _, p := range notUTF8Paths {
				for _, method := range []string{http.MethodGet, http.MethodHead} {
					rec := do(h, method, p)
					assertRendersEmpty200(t, method+" "+p, rec.Code, rec.Header(), rec.Body.String())
				}
			}
			assertStoreGets(t, origin, map[string]int{})

			// A UTF-8 name still serves its file, and a miss its 404.
			if rec := do(h, http.MethodGet, "/caf%c3%a9.txt"); rec.Code != http.StatusOK || rec.Body.String() != "café" {
				t.Errorf("GET /caf%%c3%%a9.txt = %d %q, want café.txt", rec.Code, rec.Body)
			}
			if !tc.site.NoSPAFallback || len(tc.site.Routes) > 0 {
				return
			}
			if rec := do(h, http.MethodGet, "/nope"); rec.Code != http.StatusNotFound || rec.Body.String() != "missing" {
				t.Errorf("GET /nope = %d %q, want 404.html", rec.Code, rec.Body)
			}
		})
	}
}

// repeatX is n bytes of "x".
func repeatX(n int) string { return strings.Repeat("x", n) }

// Render's static sites answer a path whose looked-up key, decoded and
// without its leading slash, is 950 bytes or longer with the empty 200 before
// any rule, as they answer a path that is not UTF-8; 949 bytes get the site's
// miss (captured 2026-12-24 on wc3v.onrender.com,
// create-react-app.onrender.com, vue.onrender.com and
// sveltekit-static.onrender.com, w8-routine/500).
func TestALongKeyAnswersRendersEmpty200(t *testing.T) {
	long := []string{
		"/" + repeatX(950),
		"/" + repeatX(2000),
		"/" + strings.Repeat("%78", 950),
		"/" + strings.Repeat("%C3%A9", 475), // 950 bytes in 475 characters
		"/a/" + repeatX(948),                // 950 bytes after the leading slash
		"/" + repeatX(948) + "/",            // 949 bytes, 959 with its index.html
		"/" + repeatX(950) + "?" + repeatX(50),
	}
	short := []string{
		"/" + repeatX(949),
		"/" + strings.Repeat("%78", 940), // 2,820 characters on the wire
		"/" + strings.Repeat("%C3%A9", 474),
		"/" + repeatX(938) + "/",               // 949 bytes with its index.html
		"/" + repeatX(949) + "?" + repeatX(50), // the query does not count
	}
	for _, tc := range []struct {
		name     string
		site     Site
		manifest bool
		// missCode and missBody are the site's answer to a short path.
		missCode int
		missBody string
	}{
		{name: "404.html site", site: Site{NoSPAFallback: true}, missCode: http.StatusNotFound, missBody: "missing"},
		{name: "header rules", site: Site{NoSPAFallback: true, Headers: append(ruleHeaders(), markerHeaders()...)}, missCode: http.StatusNotFound, missBody: "missing"},
		{name: "SPA rewrite", site: Site{NoSPAFallback: true, Routes: []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}}}, missCode: http.StatusOK, missBody: "home"},
		{name: "redirect rule", site: Site{NoSPAFallback: true, Routes: []StaticRoute{{Type: "redirect", Source: "/*", Destination: "/index.html"}}}, missCode: http.StatusMovedPermanently},
		{name: "implicit SPA fallback", site: Site{}, missCode: http.StatusOK, missBody: "home"},
		{name: "manifest", site: Site{NoSPAFallback: true, Headers: ruleHeaders()}, manifest: true, missCode: http.StatusNotFound, missBody: "missing"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var h *Handler
			var origin *fakeOrigin
			if tc.manifest {
				h, origin = newManifestHandler(t, tc.site, unnameableSiteObjs())
			} else {
				h, origin = newTestHandler(t, tc.site, unnameableSiteObjs())
			}
			for _, p := range long {
				for _, method := range []string{http.MethodGet, http.MethodHead} {
					rec := do(h, method, p)
					assertRendersEmpty200(t, fmt.Sprintf("%s %.24s… (%d)", method, p, len(p)), rec.Code, rec.Header(), rec.Body.String())
				}
			}
			assertStoreGets(t, origin, map[string]int{})

			for _, p := range short {
				for _, method := range []string{http.MethodGet, http.MethodHead} {
					rec := do(h, method, p)
					if rec.Code != tc.missCode || method == http.MethodGet && tc.missBody != "" && rec.Body.String() != tc.missBody {
						t.Errorf("%s %.24s… (%d) = %d %q, want the site's miss, %d %q", method, p, len(p), rec.Code, rec.Body, tc.missCode, tc.missBody)
					}
				}
			}
		})
	}
}

// Through a real server, as a visitor reads it: net/http adds no type to the
// empty body.
func TestAPathThatIsNotUTF8AnswersEmptyOverTheWire(t *testing.T) {
	h, origin := newTestHandler(t, Site{NoSPAFallback: true, Headers: ruleHeaders()}, unnameableSiteObjs())
	srv := httptest.NewServer(h)
	defer srv.Close()
	for _, p := range []string{"/caf%e9.txt", "/" + repeatX(950)} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			res, body := roundTripTo(t, srv.URL, method, p, http.Header{"Accept-Encoding": {"br, gzip"}})
			res.Header.Del("Date")
			assertRendersEmpty200(t, fmt.Sprintf("%s %.24s", method, p), res.StatusCode, res.Header, string(body))
		}
	}
	assertStoreGets(t, origin, map[string]int{})
}

// A path that is not UTF-8 or too long counts as a miss of the site's, never
// as an origin fetch, so it cannot move StaticServerOriginHighErrorRate.
func TestAPathThatIsNotUTF8IsNoOriginFetch(t *testing.T) {
	h, _, m := instrumentedHandler(t, Site{NoSPAFallback: true}, unnameableSiteObjs())
	do(h, http.MethodGet, "/%ff")
	do(h, http.MethodHead, "/caf%e9.txt")
	do(h, http.MethodGet, "/"+repeatX(950))
	wantCounts(t, "requests", requestCounts(m), map[requestOutcome]float64{outcomeNotFound: 3})
	wantCounts(t, "origin fetches", fetchCounts(m), map[string]float64{})
}

// Render matches no rule against a path holding a line feed, and looks its
// object up without trailing white space (captured 2026-12-22/23 on
// wc3v.onrender.com and three other Render static sites).
func TestALineFeedPathMatchesNoRule(t *testing.T) {
	site := Site{
		NoSPAFallback: true,
		Headers:       ruleHeaders(),
		Routes:        []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
	}
	for _, manifest := range []bool{false, true} {
		var h *Handler
		var origin *fakeOrigin
		if manifest {
			h, origin = newManifestHandler(t, site, unnameableSiteObjs())
		} else {
			h, origin = newTestHandler(t, site, unnameableSiteObjs())
		}
		for _, tc := range []struct {
			path, body string
			code       int
		}{
			// The site's 404 page, with neither the rewrite nor the header rules.
			{"/about%0a", "missing", http.StatusNotFound},
			{"/about%0d%0a", "missing", http.StatusNotFound},
			{"/a%0ab", "missing", http.StatusNotFound},
			{"/%0aabout", "missing", http.StatusNotFound},
			{"/docs/%0a/x", "missing", http.StatusNotFound},
			{"/llms%0a.txt", "missing", http.StatusNotFound},
			// The file the path names without its trailing white space.
			{"/%0a", "home", http.StatusOK},
			{"/docs/%0a", "docs", http.StatusOK},
			{"/llms.txt%0a", "llms", http.StatusOK},
			{"/llms.txt%0d%0a", "llms", http.StatusOK},
			{"/llms.txt%0a%20", "llms", http.StatusOK},
		} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				rec := do(h, method, tc.path)
				body := tc.body
				if method == http.MethodHead {
					body = ""
				}
				if rec.Code != tc.code || rec.Body.String() != body {
					t.Errorf("manifest %v: %s %s = %d %q, want %d %q", manifest, method, tc.path, rec.Code, rec.Body, tc.code, body)
				}
				for _, name := range []string{"X-Frame-Options", "Referrer-Policy"} {
					if got := rec.Header().Get(name); got != "" {
						t.Errorf("manifest %v: %s %s: %s = %q, want no header rule", manifest, method, tc.path, name, got)
					}
				}
			}
		}
		if rec := do(h, http.MethodGet, "/llms.txt%0a"); rec.Header().Get("Content-Type") != "text/plain" {
			t.Errorf("GET /llms.txt%%0a: Content-Type = %q, want llms.txt's", rec.Header().Get("Content-Type"))
		}
		assertNoUnnameableKey(t, origin)
	}
}

// A carriage return, a tab, a space or other trailing white space is no line
// feed: the rules still match, and the object is still looked up without it,
// as on Render (`/llms.txt%0d`, `%20`, `%09`, `%0b`, `%0c`, `%c2%a0` serve
// llms.txt with wc3v's "/*" rules; `/api%20` misses with them).
func TestTrailingWhiteSpaceKeepsTheRules(t *testing.T) {
	h, origin := newTestHandler(t, Site{NoSPAFallback: true, Headers: ruleHeaders()}, unnameableSiteObjs())
	for _, tc := range []struct {
		path, body string
		code       int
	}{
		{"/llms.txt%0d", "llms", http.StatusOK},
		{"/llms.txt%20", "llms", http.StatusOK},
		{"/llms.txt%09", "llms", http.StatusOK},
		{"/llms.txt%0b%0c", "llms", http.StatusOK},
		{"/llms.txt%c2%a0", "llms", http.StatusOK},
		{"/llms.txt%e2%80%83", "llms", http.StatusOK},
		{"/docs/%20", "docs", http.StatusOK},
		// The page an extensionless path names is not looked up without it.
		{"/about%20", "missing", http.StatusNotFound},
		{"/about%0d", "missing", http.StatusNotFound},
		{"/ll%20ms.txt", "missing", http.StatusNotFound},
	} {
		rec := do(h, http.MethodGet, tc.path)
		if rec.Code != tc.code || rec.Body.String() != tc.body {
			t.Errorf("GET %s = %d %q, want %d %q", tc.path, rec.Code, rec.Body, tc.code, tc.body)
		}
		if got := rec.Header().Get("X-Frame-Options"); got != "SAMEORIGIN" {
			t.Errorf("GET %s: X-Frame-Options = %q, want the site's rule", tc.path, got)
		}
	}
	if n := storeGets(origin)[key("llms.txt")]; n != 1 {
		t.Errorf("llms.txt fetched %d times, want once: every spelling shares its cached object", n)
	}
}

// Without a 404.html or under the implicit SPA fallback a line-feed path is
// the bare 404, as Render's single-page app answers it without its rewrite.
func TestALineFeedPathSkipsTheImplicitFallback(t *testing.T) {
	h, origin := newTestHandler(t, Site{}, map[string]Object{key("index.html"): htmlFile("home")})
	for _, p := range []string{"/about%0a", "/a%0ab", "/x%0d%0a"} {
		assertBareNotFound(t, do(h, http.MethodGet, p))
	}
	if rec := do(h, http.MethodGet, "/about"); rec.Code != http.StatusOK || rec.Body.String() != "home" {
		t.Errorf("GET /about = %d %q, want the SPA fallback's index.html", rec.Code, rec.Body)
	}
	assertNoUnnameableKey(t, origin)
}

// A rewrite target the store cannot name is a miss, not an origin error.
func TestAnUnnameableRewriteTargetIsAMiss(t *testing.T) {
	h, origin := newTestHandler(t, Site{
		NoSPAFallback: true,
		Routes: []StaticRoute{
			{Type: "rewrite", Source: "/latin1", Destination: "/caf%e9.txt"},
			{Type: "rewrite", Source: "/page", Destination: "/%ff"},
		},
	}, unnameableSiteObjs())
	for _, p := range []string{"/latin1", "/page"} {
		rec := do(h, http.MethodGet, p)
		if rec.Code != http.StatusNotFound || rec.Body.String() != "missing" {
			t.Errorf("GET %s = %d %q, want the site's 404.html", p, rec.Code, rec.Body)
		}
	}
	assertNoUnnameableKey(t, origin)
}

// No replica forwards a path that is not UTF-8, and a path with trailing
// white space goes to the replica that owns the object it serves, so the pool
// still fetches that object once.
func TestPeersRouteByTheObjectAPathNames(t *testing.T) {
	origin := newFakeOrigin(map[string]Object{})
	pool := newPool(t, peerSite, origin, nil)
	// A file replica 1 owns whose spelling with a trailing tab replica 0 would
	// own, were it routed by that spelling. A space can leave every owner as it
	// was: fnv-1a's lowest bit is the parity of the bytes' lowest bits, and it
	// alone decides between two ports that differ in it, as macOS hands out.
	peers := pool[0].h.peers
	var p string
	for n := range 1000 {
		candidate := fmt.Sprintf("/f%d.txt", n)
		if peers.owner(peerSite.cacheKey(candidate)) == pool[1].addr && peers.owner(peerSite.cacheKey(candidate+"\t")) == pool[0].addr {
			p = candidate
			break
		}
	}
	if p == "" {
		t.Fatal("no path splits its owners")
	}
	origin.objs[key(strings.TrimPrefix(p, "/"))] = Object{Body: []byte("f"), ContentType: "text/plain"}
	for i, path := range []string{p, p + "%09", p + "%20", p + "%0a"} {
		res, body := getVia(t, pool[0], path, nil)
		want := "HIT"
		if i == 0 {
			want = "MISS"
		}
		if res.StatusCode != http.StatusOK || string(body) != "f" || res.Header.Get("Cf-Cache-Status") != want {
			t.Errorf("GET %s via replica 0 = %d %q %s, want 200 f %s", path, res.StatusCode, body, res.Header.Get("Cf-Cache-Status"), want)
		}
	}
	if n := origin.gets[key(strings.TrimPrefix(p, "/"))]; n != 1 {
		t.Errorf("%s fetched %d times across the pool, want once", p, n)
	}
	before := forwards(pool[0].m, peerForwarded)
	res, body := getVia(t, pool[0], "/%ff", nil)
	assertRendersEmpty200(t, "GET /%ff", res.StatusCode, res.Header, string(body))
	if got := forwards(pool[0].m, peerForwarded); got != before {
		t.Errorf("GET /%%ff was forwarded (%v forwards, want %v)", got, before)
	}
}
