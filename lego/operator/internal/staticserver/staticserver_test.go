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
	"errors"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"unicode/utf8"

	"golang.org/x/sync/semaphore"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

// fakeOrigin is an in-memory object store keyed by full object key; it counts
// gets so tests can assert caching, and can serve injected per-key errors so
// tests can assert failure classes. Gets may run concurrently.
type fakeOrigin struct {
	mu   sync.Mutex
	objs map[string]Object
	gets map[string]int
	errs map[string]error
}

func newFakeOrigin(objs map[string]Object) *fakeOrigin {
	return &fakeOrigin{objs: objs, gets: map[string]int{}, errs: map[string]error{}}
}

func (f *fakeOrigin) Get(ctx context.Context, key string) (Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.gets[key]++
	if err, ok := f.errs[key]; ok {
		return Object{}, err
	}
	// Emulate the store's key cap: real S3 answers a key past 1024 bytes with a
	// KeyTooLongError client error, not a clean not-found (w6/047).
	if len(key) > identity.MaxStaticKeyBytes {
		return Object{}, errors.New("api error KeyTooLongError: your key is too long")
	}
	// The store refuses a key that is not UTF-8 or holds a line feed with an
	// error that is no miss either (w8-routine/483; the production error was
	// not captured).
	if !utf8.ValidString(key) || strings.Contains(key, "\n") {
		return Object{}, errors.New("api error InvalidURI: Couldn't parse the specified URI.")
	}
	obj, ok := f.objs[key]
	if !ok {
		return Object{}, ErrNotFound
	}
	// A body is reserved before it is read, as the S3 origin reserves the
	// length the store reports.
	if obj.Open == nil && !reserveFetchBytes(ctx, int64(len(obj.Body))) {
		return Object{}, ErrOverloaded
	}
	return obj, nil
}

// staticResolver maps a fixed host to a fixed Site.
type staticResolver struct {
	host string
	site Site
}

func (s staticResolver) Resolve(host string) (Site, bool) {
	if host == s.host {
		return s.site, true
	}
	return Site{}, false
}

const (
	testHost = "site.onbex.co"
	appID    = "mysite"
	rev      = "rev-3"
)

// key builds the object key the handler will look up for a site-relative path.
func key(p string) string { return appID + "/" + rev + "/" + p }

// cachedKey is the cache's key for key(p) on the test site.
func cachedKey(p string) string { return Site{AppID: appID, Revision: rev}.cacheKey(p) }

// newTestHandler serves site at testHost, its platform host.
func newTestHandler(t *testing.T, site Site, objs map[string]Object) (*Handler, *fakeOrigin) {
	t.Helper()
	origin := newFakeOrigin(objs)
	site.AppID, site.Revision, site.PlatformHost = appID, rev, true
	return New(staticResolver{host: testHost, site: site}, origin, 1<<20), origin
}

func do(h *Handler, method, path string) *httptest.ResponseRecorder {
	return doWith(h, method, path, nil)
}

func doWith(h *Handler, method, path string, header http.Header) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, "http://"+testHost+path, nil)
	req.Host = testHost
	maps.Copy(req.Header, header)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// roundTripTo sends one request to the test server for testHost, without
// decoding the body.
func roundTripTo(t *testing.T, base, method, path string, header http.Header) (*http.Response, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, base+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = testHost
	req.Header = header
	res, err := http.DefaultTransport.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	body, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res, body
}

// unframed reports whether res arrived with no Content-Length, as Render's
// edge sends a body no Range addresses (w6/214): chunked on a GET, and with
// neither header on a HEAD.
func unframed(res *http.Response) bool {
	if _, ok := res.Header["Content-Length"]; ok || res.ContentLength != -1 {
		return false
	}
	if res.Request.Method == http.MethodHead {
		return len(res.TransferEncoding) == 0
	}
	return slices.Equal(res.TransferEncoding, []string{"chunked"})
}

func TestServesIndexAtRoot(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("index.html"): {Body: []byte("<h1>home</h1>"), ContentType: "text/html"},
	})
	rec := do(h, http.MethodGet, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET / => %d, want 200 (body %q)", rec.Code, rec.Body)
	}
	if got := rec.Body.String(); got != "<h1>home</h1>" {
		t.Errorf("body = %q, want index.html contents", got)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "text/html" {
		t.Errorf("content-type = %q, want text/html", ct)
	}
}

func TestServesNestedAsset(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("assets/app.js"): {Body: []byte("console.log(1)")},
	})
	rec := do(h, http.MethodGet, "/assets/app.js")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /assets/app.js => %d, want 200", rec.Code)
	}
	// Content-Type inferred from extension when the origin gives none.
	if ct := rec.Header().Get("Content-Type"); ct == "" {
		t.Errorf("content-type not set; want inferred from .js")
	}
	if cc := rec.Header().Get("Cache-Control"); cc != renderCacheControl {
		t.Errorf("cache-control = %q, want %q (w4/m160: no extension-based immutability)", cc, renderCacheControl)
	}
}

func TestRedirectRoute(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "redirect", Source: "/old", Destination: "/new"}},
	}, map[string]Object{})
	rec := do(h, http.MethodGet, "/old")
	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("GET /old => %d, want 301", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "/new" {
		t.Errorf("Location = %q, want /new", loc)
	}
}

func TestWildcardRedirectRejectsUnsafeExpandedLocation(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "redirect", Source: "/old/*", Destination: "/:splat"}},
	}, map[string]Object{})
	for _, path := range []string{"/old/%5Cevil.example", "/old/%5C%5Cevil.example"} {
		rec := do(h, http.MethodGet, path)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("GET %s => %d Location=%q, want 400 with no redirect", path, rec.Code, rec.Header().Get("Location"))
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("unsafe expanded redirect emitted Location %q", loc)
		}
	}
}

func TestRewriteRoute(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/app", Destination: "/app.html"}},
	}, map[string]Object{
		key("app.html"): {Body: []byte("APP"), ContentType: "text/html"},
	})
	rec := do(h, http.MethodGet, "/app")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /app (rewrite) => %d, want 200", rec.Code)
	}
	if rec.Body.String() != "APP" {
		t.Errorf("body = %q, want rewritten content APP", rec.Body.String())
	}
}

func TestRewriteNeverFetchesAnUpstreamURL(t *testing.T) {
	// The API accepts only destinations beginning with "/". Even if a tenant
	// makes the remainder look like an internal URL, the static server cleans it
	// as a path and asks the S3 Origin seam for that object key. It never creates
	// an HTTP request to the apparent host.
	h, origin := newTestHandler(t, Site{
		Routes: []StaticRoute{{
			Type:        "rewrite",
			Source:      "/internal",
			Destination: "/http://bex-api.bex-system.svc:8091/private",
		}},
	}, map[string]Object{})
	rec := do(h, http.MethodGet, "/internal")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("internal-looking rewrite => %d, want object-store 404", rec.Code)
	}
	if got := origin.gets[key("http:/bex-api.bex-system.svc:8091/private")]; got != 1 {
		t.Fatalf("origin object lookup count = %d, want 1", got)
	}
}

// A .html request skips a same-site rewrite (w8-routine/432), so the splat
// carries a .json name.
func TestSplatRewrite(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/docs/*", Destination: "/help/:splat"}},
	}, map[string]Object{
		key("help/intro.json"): {Body: []byte("INTRO"), ContentType: "application/json"},
	})
	rec := do(h, http.MethodGet, "/docs/intro.json")
	if rec.Code != http.StatusOK || rec.Body.String() != "INTRO" {
		t.Fatalf("GET /docs/intro.json => %d %q, want 200 INTRO", rec.Code, rec.Body)
	}
}

func TestSPAFallbackRoute(t *testing.T) {
	// The canonical SPA rule: rewrite everything to /index.html.
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
	}, map[string]Object{
		key("index.html"): {Body: []byte("SPA"), ContentType: "text/html"},
	})
	rec := do(h, http.MethodGet, "/some/client/route")
	if rec.Code != http.StatusOK || rec.Body.String() != "SPA" {
		t.Fatalf("SPA route => %d %q, want 200 SPA", rec.Code, rec.Body)
	}
}

func TestImplicitSPAFallback(t *testing.T) {
	// No explicit route, but an extension-less miss falls back to index.html so
	// client-side routing works; an asset miss (has extension) stays 404.
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("index.html"): {Body: []byte("SPA"), ContentType: "text/html"},
	})
	if rec := do(h, http.MethodGet, "/dashboard"); rec.Code != http.StatusOK || rec.Body.String() != "SPA" {
		t.Errorf("extension-less miss => %d %q, want 200 SPA", rec.Code, rec.Body)
	}
	if rec := do(h, http.MethodGet, "/missing.png"); rec.Code != http.StatusNotFound {
		t.Errorf("asset miss => %d, want 404", rec.Code)
	}
}

// longPrefix is a revision prefix long enough that the store's key cap falls
// below the key length Render answers with its empty 200
// (renderEmptyMissKeyBytes), so a path past the cap reaches w6/047's guard.
var longPrefix = strings.Repeat("p", 199) + "/"

func TestOverlongPathIs404NotOriginError(t *testing.T) {
	// The store caps object keys at identity.MaxStaticKeyBytes; a request path whose
	// derived key is longer can never match an object, so it must be a hard 404
	// with no origin round trip — not even the SPA fallback — rather than a 502
	// "origin error" from the store's key-length complaint (w6/047).
	pad := identity.MaxStaticKeyBytes - len(longPrefix) // longest legal site-relative key
	deep := strings.Repeat("a", pad-len(".html")) + ".html"
	h, origin := newTestHandler(t, Site{Prefix: longPrefix}, map[string]Object{
		longPrefix + deep:         {Body: []byte("deep"), ContentType: "text/html"},
		longPrefix + "index.html": {Body: []byte("SPA"), ContentType: "text/html"},
	})

	// Control: a long-but-legal path (key exactly at the cap) still serves.
	if rec := do(h, http.MethodGet, "/"+deep); rec.Code != http.StatusOK || rec.Body.String() != "deep" {
		t.Fatalf("GET key at cap => %d %q, want 200 deep", rec.Code, rec.Body)
	}

	for _, p := range []string{
		"/" + strings.Repeat("a", pad+1-len(".html")) + ".html",   // asset-like, one byte past the cap
		"/" + strings.Repeat("a", pad+1),                          // extension-less: still no SPA fallback
		"/" + strings.Repeat("a", pad+1-len("/index.html")) + "/", // legal raw key, but index.html defaulting crosses the cap
	} {
		if rec := do(h, http.MethodGet, p); rec.Code != http.StatusNotFound {
			t.Errorf("GET overlong %d-byte path => %d (body %q), want 404", len(p), rec.Code, rec.Body)
		}
	}
	if n := origin.gets[longPrefix+"index.html"]; n != 0 {
		t.Errorf("SPA fallback fetched index.html %d times for impossible keys, want 0", n)
	}
	for k, n := range origin.gets {
		if len(k) > identity.MaxStaticKeyBytes {
			t.Errorf("origin saw impossible %d-byte key (%d gets)", len(k), n)
		}
	}
}

func TestCustomHeaderApplied(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Headers: []StaticHeader{
			{Path: "/*", Name: "X-Frame-Options", Value: "DENY"},
			{Path: "/assets/*", Name: "X-Asset", Value: "yes"},
		},
	}, map[string]Object{
		key("index.html"):   {Body: []byte("H"), ContentType: "text/html"},
		key("assets/a.css"): {Body: []byte("C")},
	})
	rec := do(h, http.MethodGet, "/")
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want DENY", got)
	}
	if got := rec.Header().Get("X-Asset"); got != "" {
		t.Errorf("X-Asset should not apply to /, got %q", got)
	}
	rec = do(h, http.MethodGet, "/assets/a.css")
	if got := rec.Header().Get("X-Asset"); got != "yes" {
		t.Errorf("X-Asset = %q on /assets/a.css, want yes", got)
	}
}

func TestUnknownHost404(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{})
	req := httptest.NewRequest(http.MethodGet, "http://other.example/", nil)
	req.Host = "other.example"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown host => %d, want 404", rec.Code)
	}
}

// w8/319: Render's edge answers any other method on a static site with a bare
// 200 (no body, no content type, none of the site's headers), on every path,
// whether a file is there or not (four Render sites, 24 probes, 2026-11-13).
func TestOtherMethodsGetABareOK(t *testing.T) {
	// A local rewrite or local redirect serves GET/HEAD only; external rules
	// handle other methods (TestExternalRedirectAnswersEveryMethod).
	h, _ := newTestHandler(t, Site{Headers: markerHeaders(), NoSPAFallback: true, Routes: []StaticRoute{
		{Type: "rewrite", Source: "/*", Destination: "/index.html"},
	}}, map[string]Object{
		key("index.html"): {Body: []byte("HOME"), ContentType: "text/html"},
		key("app.js"):     {Body: []byte("JS"), ContentType: "text/javascript"},
		key("404.html"):   {Body: []byte("CUSTOM-404"), ContentType: "text/html"},
	})
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions} {
		for _, p := range []string{"/", "/app.js", "/missing", "/spa/x"} {
			rec := do(h, method, p)
			if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != "0" {
				t.Fatalf("%s %s => %d len %q body %q, want a bare 200", method, p, rec.Code, rec.Header().Get("Content-Length"), rec.Body)
			}
			for _, name := range []string{"Content-Type", "Allow", "X-Qa-Marker", "Strict-Transport-Security", "X-Content-Type-Options"} {
				if got := rec.Header().Get(name); got != "" {
					t.Fatalf("%s %s carried %s=%q, want no headers", method, p, name, got)
				}
			}
		}
	}
}

// A suspended site answers every method with Render's suspended HTML response,
// never a 200 that reads as live.
func TestASuspendedSiteRefusesOtherMethodsToo(t *testing.T) {
	h, _ := newTestHandler(t, Site{Unavailable: true}, map[string]Object{key("index.html"): {Body: []byte("HOME")}})
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodOptions} {
		assertSuspended(t, method+" / on a suspended site", do(h, method, "/"), false)
	}
}

func TestCacheServesFromMemory(t *testing.T) {
	h, origin := newTestHandler(t, Site{}, map[string]Object{
		key("index.html"): {Body: []byte("home"), ContentType: "text/html"},
	})
	for range 3 {
		if rec := do(h, http.MethodGet, "/"); rec.Code != http.StatusOK {
			t.Fatalf("GET / => %d, want 200", rec.Code)
		}
	}
	if n := origin.gets[key("index.html")]; n != 1 {
		t.Errorf("origin gets = %d, want 1 (subsequent served from cache)", n)
	}
}

func TestRedirectFirstMatchWins(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{
			{Type: "redirect", Source: "/a", Destination: "/first"},
			{Type: "redirect", Source: "/a", Destination: "/second"},
		},
	}, map[string]Object{})
	rec := do(h, http.MethodGet, "/a")
	if loc := rec.Header().Get("Location"); loc != "/first" {
		t.Errorf("Location = %q, want /first (first match wins)", loc)
	}
}

func TestHeadRequestNoBody(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("index.html"): {Body: []byte("home"), ContentType: "text/html"},
	})
	rec := do(h, http.MethodHead, "/")
	if rec.Code != http.StatusOK {
		t.Fatalf("HEAD / => %d, want 200", rec.Code)
	}
	if rec.Body.Len() != 0 {
		t.Errorf("HEAD body = %q, want empty", rec.Body)
	}
}

func TestKeyForPrefersRecordedPrefix(t *testing.T) {
	s := Site{AppID: "web", Revision: "rev-1", Prefix: "tea-aaaaaaaaaaaaaaaaaaaa/web/rev-1/"}
	if got, want := s.keyFor("/index.html"), "tea-aaaaaaaaaaaaaaaaaaaa/web/rev-1/index.html"; got != want {
		t.Errorf("keyFor = %q, want %q", got, want)
	}
}

func TestKeyForWithoutARecordedPrefix(t *testing.T) {
	s := Site{AppID: "web", Revision: "rev-1"}
	if got, want := s.keyFor("/index.html"), "web/rev-1/index.html"; got != want {
		t.Errorf("keyFor = %q, want %q", got, want)
	}
}

// The w4/m94 t001 regression: an existing published object must win over a
// catch-all rewrite (the UI's own SPA example), preserving its exact body,
// content type, and cache policy — while a genuine miss still rewrites.
func TestExistingObjectWinsOverCatchAllRewrite(t *testing.T) {
	yaml := "services:\n  - type: web\n"
	h, origin := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
	}, map[string]Object{
		key("render.yaml"): {Body: []byte(yaml), ContentType: "binary/octet-stream"},
		key("index.html"):  {Body: []byte("<h1>SPA</h1>"), ContentType: "text/html"},
	})

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := do(h, method, "/render.yaml")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s /render.yaml => %d, want 200", method, rec.Code)
		}
		if ct := rec.Header().Get("Content-Type"); ct != "application/yaml" {
			t.Errorf("%s content-type = %q, want the YAML type, not the store's binary/octet-stream (w4/581)", method, ct)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != renderCacheControl {
			t.Errorf("%s cache-control = %q, want the default %q", method, cc, renderCacheControl)
		}
		if method == http.MethodGet && rec.Body.String() != yaml {
			t.Errorf("body = %q, want the original object bytes", rec.Body.String())
		}
	}

	// A genuine miss still follows the rewrite.
	rec := do(h, http.MethodGet, "/qa-route")
	if rec.Code != http.StatusOK || rec.Body.String() != "<h1>SPA</h1>" {
		t.Fatalf("GET /qa-route => %d %q, want the rewritten index.html", rec.Code, rec.Body)
	}

	// The existing-object win costs exactly one origin get; a repeat is cached.
	if rec := do(h, http.MethodGet, "/render.yaml"); rec.Code != http.StatusOK {
		t.Fatal("cached repeat failed")
	}
	if n := origin.gets[key("render.yaml")]; n != 1 {
		t.Errorf("render.yaml origin gets = %d, want 1 (cached repeat)", n)
	}
}

func TestExistingObjectWinsOverMatchingRedirect(t *testing.T) {
	yaml := "services: []\n"
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{
			{Type: "redirect", Source: "/render.yaml", Destination: "/index.html"},
			{Type: "redirect", Source: "/qa-old", Destination: "/index.html"},
		},
	}, map[string]Object{
		key("render.yaml"): {Body: []byte(yaml)},
		key("index.html"):  {Body: []byte("<h1>SPA</h1>"), ContentType: "text/html"},
	})

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := do(h, method, "/render.yaml")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s /render.yaml => %d, want 200 (existing file wins)", method, rec.Code)
		}
		if loc := rec.Header().Get("Location"); loc != "" {
			t.Errorf("%s emitted Location %q for an existing file", method, loc)
		}
	}

	// The missing path still redirects.
	rec := do(h, http.MethodGet, "/qa-old")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/index.html" {
		t.Fatalf("GET /qa-old => %d Location=%q, want 301 /index.html", rec.Code, rec.Header().Get("Location"))
	}
}

// The w4/m94 t002 regression: custom headers match the visitor's request path,
// not the rewrite destination — and a destination-scoped header must not leak
// onto rewritten requests.
func TestHeadersMatchOriginalRequestPathUnderRewrite(t *testing.T) {
	site := Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
		Headers: []StaticHeader{
			{Path: "/qa-route", Name: "X-QA-Path", Value: "request-path"},
			{Path: "/*", Name: "X-QA-All", Value: "all-paths"},
			{Path: "/index.html", Name: "X-QA-Dest", Value: "destination-only"},
		},
	}
	h, _ := newTestHandler(t, site, map[string]Object{
		key("index.html"): {Body: []byte("<h1>SPA</h1>"), ContentType: "text/html"},
	})

	for _, method := range []string{http.MethodGet, http.MethodHead} {
		rec := do(h, method, "/qa-route")
		if rec.Code != http.StatusOK {
			t.Fatalf("%s /qa-route => %d, want 200", method, rec.Code)
		}
		if got := rec.Header().Get("X-QA-Path"); got != "request-path" {
			t.Errorf("%s X-QA-Path = %q, want request-path (matched on the request path)", method, got)
		}
		if got := rec.Header().Get("X-QA-All"); got != "all-paths" {
			t.Errorf("%s X-QA-All = %q, want all-paths", method, got)
		}
		if got := rec.Header().Get("X-QA-Dest"); got != "" {
			t.Errorf("%s X-QA-Dest = %q; a destination-scoped header must not apply to /qa-route", method, got)
		}
	}

	// A direct request for the destination still gets its scoped header.
	rec := do(h, http.MethodGet, "/index.html")
	if got := rec.Header().Get("X-QA-Dest"); got != "destination-only" {
		t.Errorf("X-QA-Dest = %q on /index.html itself, want destination-only", got)
	}
}

// Pin the previously-working control: with no explicit rule, the implicit SPA
// fallback already matched headers on the request path. Keep it that way.
func TestHeadersMatchRequestPathOnImplicitFallback(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Headers: []StaticHeader{
			{Path: "/qa-route", Name: "X-QA-Path", Value: "request-path"},
			{Path: "/index.html", Name: "X-QA-Dest", Value: "destination-only"},
		},
	}, map[string]Object{
		key("index.html"): {Body: []byte("<h1>SPA</h1>"), ContentType: "text/html"},
	})
	rec := do(h, http.MethodGet, "/qa-route")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /qa-route => %d, want 200 (implicit fallback)", rec.Code)
	}
	if got := rec.Header().Get("X-QA-Path"); got != "request-path" {
		t.Errorf("X-QA-Path = %q, want request-path", got)
	}
	if got := rec.Header().Get("X-QA-Dest"); got != "" {
		t.Errorf("X-QA-Dest = %q; must not leak onto /qa-route", got)
	}
}

// The first lookup must not turn origin failures into rules or fallbacks:
// permission denial stays 502 and overload stays 503 + Retry-After, even with a
// catch-all rewrite and a matching redirect.
func TestOriginFailureDoesNotFallThroughToRules(t *testing.T) {
	cases := []struct {
		name       string
		err        error
		wantCode   int
		wantHeader string
	}{
		{"denial", errors.New("api error AccessDenied"), http.StatusBadGateway, ""},
		{"overload", ErrOverloaded, http.StatusServiceUnavailable, "Retry-After"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, origin := newTestHandler(t, Site{
				Routes: []StaticRoute{
					{Type: "redirect", Source: "/render.yaml", Destination: "/index.html"},
					{Type: "rewrite", Source: "/*", Destination: "/index.html"},
				},
			}, map[string]Object{
				key("index.html"): {Body: []byte("<h1>SPA</h1>"), ContentType: "text/html"},
			})
			origin.errs[key("render.yaml")] = tc.err
			rec := do(h, http.MethodGet, "/render.yaml")
			if rec.Code != tc.wantCode {
				t.Fatalf("GET /render.yaml => %d, want %d (no rule/fallback on %s)", rec.Code, tc.wantCode, tc.name)
			}
			if loc := rec.Header().Get("Location"); loc != "" {
				t.Errorf("origin %s produced a redirect Location %q", tc.name, loc)
			}
			if tc.wantHeader != "" && rec.Header().Get(tc.wantHeader) == "" {
				t.Errorf("missing %s header", tc.wantHeader)
			}
		})
	}
}

// A rewrite target that misses still degrades exactly as before: origin errors
// on the rewritten lookup keep their classes, and a missing rewritten asset
// (with extension) is a 404, not a silent fallback.
func TestRewriteTargetFailureClasses(t *testing.T) {
	h, origin := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/app", Destination: "/app.html"}},
	}, map[string]Object{})
	origin.errs[key("app.html")] = ErrOverloaded
	if rec := do(h, http.MethodGet, "/app"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("rewrite-target overload => %d, want 503", rec.Code)
	}
	delete(origin.errs, key("app.html"))
	if rec := do(h, http.MethodGet, "/app"); rec.Code != http.StatusNotFound {
		t.Fatalf("missing rewrite target => %d, want 404", rec.Code)
	}
}

// Directory-style requests keep index.html defaulting even with a catch-all
// rewrite saved: /docs/ serves docs/index.html, not the rewrite destination.
func TestDirectoryIndexWinsOverCatchAllRewrite(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
	}, map[string]Object{
		key("docs/index.html"): {Body: []byte("DOCS"), ContentType: "text/html"},
		key("index.html"):      {Body: []byte("ROOT"), ContentType: "text/html"},
	})
	rec := do(h, http.MethodGet, "/docs/")
	if rec.Code != http.StatusOK || rec.Body.String() != "DOCS" {
		t.Fatalf("GET /docs/ => %d %q, want the directory index", rec.Code, rec.Body)
	}
}

// A confirmed miss is immutable within a revision, so it is negatively cached:
// repeated requests to the same SPA deep link or redirect path cost exactly one
// origin round trip and stop consuming fetch-gate slots (w4/m94 follow-through
// for the lookup-before-rules order).
func TestConfirmedMissIsNegativelyCached(t *testing.T) {
	h, origin := newTestHandler(t, Site{
		Routes: []StaticRoute{
			{Type: "redirect", Source: "/qa-old", Destination: "/index.html"},
			{Type: "rewrite", Source: "/*", Destination: "/index.html"},
		},
	}, map[string]Object{
		key("index.html"): {Body: []byte("<h1>SPA</h1>"), ContentType: "text/html"},
	})

	for range 3 {
		if rec := do(h, http.MethodGet, "/qa-old"); rec.Code != http.StatusMovedPermanently {
			t.Fatalf("GET /qa-old => %d, want 301", rec.Code)
		}
		if rec := do(h, http.MethodGet, "/deep/client/route"); rec.Code != http.StatusOK {
			t.Fatalf("GET /deep/client/route => %d, want 200", rec.Code)
		}
	}
	if n := origin.gets[key("qa-old")]; n != 1 {
		t.Errorf("redirect-path miss origin gets = %d, want 1 (negatively cached)", n)
	}
	if n := origin.gets[key("deep/client/route")]; n != 1 {
		t.Errorf("SPA deep-link miss origin gets = %d, want 1 (negatively cached)", n)
	}
	if n := origin.gets[key("index.html")]; n != 1 {
		t.Errorf("rewrite target origin gets = %d, want 1 (positively cached)", n)
	}
}

// Only a confirmed miss is cached: transient failures (denial, overload) must
// be re-asked so recovery is immediate.
func TestTransientOriginFailureIsNotNegativelyCached(t *testing.T) {
	h, origin := newTestHandler(t, Site{}, map[string]Object{})
	origin.errs[key("flaky.txt")] = errors.New("api error AccessDenied")
	if rec := do(h, http.MethodGet, "/flaky.txt"); rec.Code != http.StatusBadGateway {
		t.Fatalf("denied => %d, want 502", rec.Code)
	}
	delete(origin.errs, key("flaky.txt"))
	origin.objs[key("flaky.txt")] = Object{Body: []byte("ok")}
	if rec := do(h, http.MethodGet, "/flaky.txt"); rec.Code != http.StatusOK {
		t.Fatalf("recovered origin => %d, want 200 (failure must not be cached)", rec.Code)
	}
}

// --- w4/m101: custom headers on every resolved-site response class ---

func markerHeaders() []StaticHeader {
	return []StaticHeader{
		{Path: "/*", Name: "X-Qa-Marker", Value: "m101"},
		{Path: "/*", Name: "Content-Type", Value: "text/evil"},
		{Path: "/*", Name: "Content-Length", Value: "999"},
		{Path: "/*", Name: "Retry-After", Value: "999"},
	}
}

func assertMarker(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("X-Qa-Marker"); got != "m101" {
		t.Errorf("X-Qa-Marker = %q, want m101", got)
	}
	ct := rec.Header().Get("Content-Type")
	if strings.Contains(ct, "evil") {
		t.Errorf("Content-Type corrupted by custom rule: %q", ct)
	}
}

// assertBareNotFound checks Render's answer to a miss on a site with no
// 404.html (w8/322): a plain-text 404 with nosniff and none of the site's
// rules.
func assertBareNotFound(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if rec.Code != http.StatusNotFound || rec.Body.String() != "Not Found\n" ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" ||
		rec.Header().Get("Vary") != "Accept-Encoding" {
		t.Fatalf("miss = %d %q %v, want a bare 404 Not Found with nosniff and Vary: Accept-Encoding", rec.Code, rec.Body, rec.Header())
	}
	for _, name := range []string{"X-Qa-Marker", "Strict-Transport-Security", "Cache-Control"} {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("%s = %q on a bare 404, want only nosniff", name, got)
		}
	}
}

// Error classes other than the bare 404 carry the site's matching rules
// (w4/m101); Render's answers for them were not captured (w8/322).
func TestErrorResponsesCarryCustomHeaders(t *testing.T) {
	t.Run("404 miss", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{Headers: markerHeaders()}, nil)
		assertBareNotFound(t, do(h, http.MethodGet, "/nope.html"))
	})

	t.Run("400 invalid redirect", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{
			Headers: markerHeaders(),
			Routes:  []StaticRoute{{Type: "redirect", Source: "/go", Destination: "//evil.example"}},
		}, nil)
		rec := do(h, http.MethodGet, "/go")
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("code = %d, want 400", rec.Code)
		}
		assertMarker(t, rec)
	})

	t.Run("404 overlong path", func(t *testing.T) {
		pad := identity.MaxStaticKeyBytes - len(longPrefix)
		p := "/" + strings.Repeat("a", pad+1-len(".html")) + ".html"
		h, _ := newTestHandler(t, Site{Prefix: longPrefix, Headers: markerHeaders()}, nil)
		assertBareNotFound(t, do(h, http.MethodGet, p))
	})

	t.Run("404 overlong rewrite target", func(t *testing.T) {
		pad := identity.MaxStaticKeyBytes - len(key(""))
		dest := "/" + strings.Repeat("b", pad+1-len(".html")) + ".html"
		h, _ := newTestHandler(t, Site{
			Headers: markerHeaders(),
			Routes:  []StaticRoute{{Type: "rewrite", Source: "/short", Destination: dest}},
		}, nil)
		assertBareNotFound(t, do(h, http.MethodGet, "/short"))
	})

	t.Run("502 origin denial", func(t *testing.T) {
		h, origin := newTestHandler(t, Site{Headers: markerHeaders()}, nil)
		origin.errs[key("denied.bin")] = errors.New("api error AccessDenied")
		rec := do(h, http.MethodGet, "/denied.bin")
		if rec.Code != http.StatusBadGateway {
			t.Fatalf("code = %d, want 502", rec.Code)
		}
		assertMarker(t, rec)
	})

	t.Run("503 origin overload keeps platform Retry-After", func(t *testing.T) {
		h, origin := newTestHandler(t, Site{Headers: markerHeaders()}, nil)
		origin.errs[key("busy.bin")] = ErrOverloaded
		rec := do(h, http.MethodGet, "/busy.bin")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("code = %d, want 503", rec.Code)
		}
		assertMarker(t, rec)
		if got := rec.Header().Get("Retry-After"); got != "1" {
			t.Errorf("Retry-After = %q, want platform 1 (not custom 999)", got)
		}
	})

	t.Run("503 live-body shed keeps platform Retry-After", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{Headers: markerHeaders()}, map[string]Object{
			key("index.html"): {Body: []byte("0123456789abcdef"), ContentType: "text/html"},
		})
		h.liveBodies = semaphore.NewWeighted(1) // body is 16 bytes — will not fit
		rec := do(h, http.MethodGet, "/")
		if rec.Code != http.StatusServiceUnavailable {
			t.Fatalf("code = %d, want 503", rec.Code)
		}
		assertMarker(t, rec)
		if got := rec.Header().Get("Retry-After"); got != "1" {
			t.Errorf("Retry-After = %q, want platform 1", got)
		}
	})
}

func TestUnresolvedHostStaysHeaderless(t *testing.T) {
	h, _ := newTestHandler(t, Site{Headers: markerHeaders()}, nil)

	req := httptest.NewRequest(http.MethodGet, "http://unknown.onbex.co/nope.html", nil)
	req.Host = "unknown.onbex.co"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown host => %d, want 404", rec.Code)
	}
	if got := rec.Header().Get("X-Qa-Marker"); got != "" {
		t.Errorf("unknown-host 404 must stay headerless, got X-Qa-Marker=%q", got)
	}
	// The host is resolved before the method gate, so another method on an
	// unknown host keeps the 404 (w8/319).
	req = httptest.NewRequest(http.MethodPost, "http://unknown.onbex.co/", nil)
	req.Host = "unknown.onbex.co"
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("POST to an unknown host => %d, want 404", rec.Code)
	}
}

// w4/581: an origin type that says nothing (none, application/octet-stream,
// or the store's binary/octet-stream for an upload with no type) gives way to
// the extension's IANA type, including the web types Go's table lacks; a
// specific origin type still wins. A file no table types (an unknown
// extension, LICENSE, .nojekyll) is served Render's binary/octet-stream
// (w6/209), as is .webmanifest (w8/326, TestRenderExtensionTypes).
func TestContentTypeForUntypedObjects(t *testing.T) {
	for ext, want := range map[string]string{
		".webp": "image/webp", ".woff": "font/woff", ".woff2": "font/woff2", ".ttf": "font/ttf", ".otf": "font/otf",
		".map": "application/json", ".yaml": "application/yaml", ".yml": "application/yaml",
		".ogg": "audio/ogg", ".TTF": "font/ttf",
	} {
		for _, origin := range []string{"", "application/octet-stream", "binary/octet-stream"} {
			if got := contentType("/assets/f"+ext, origin); got != want {
				t.Errorf("contentType(f%s, %q) = %q, want %q", ext, origin, got, want)
			}
		}
	}
	for _, file := range []string{"/LICENSE", "/.nojekyll", "/docs/CNAME", "/assets/f.unknownext"} {
		for _, origin := range []string{"", "application/octet-stream", "binary/octet-stream"} {
			if got := contentType(file, origin); got != "binary/octet-stream" {
				t.Errorf("contentType(%s, %q) = %q, want Render's binary/octet-stream", file, origin, got)
			}
		}
	}
	if got := contentType("/a.md", "text/markdown"); got != "text/markdown" {
		t.Errorf("a specific origin type = %q, want it kept", got)
	}
	// A corrected type is a new entity: a cache holding the old type
	// revalidates into a 200 that carries it (a 304 would not).
	if contentETag([]byte("x"), "font/ttf") == contentETag([]byte("x"), "binary/octet-stream") {
		t.Error("the ETag ignores the served type")
	}
	for _, ct := range []string{"font/ttf", "font/otf", "application/json", "application/yaml"} {
		if compressionOf(ct) != originCompressed {
			t.Errorf("%s is not origin compressed", ct)
		}
	}
}
