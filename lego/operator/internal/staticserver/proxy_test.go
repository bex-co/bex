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
	"bufio"
	"context"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/notserving"
)

// w8/184: a rewrite whose destination is a public URL serves that URL's content
// at the original path, for any method.

func externalSite(destination string) Site {
	return Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/api/*", Destination: destination}},
		Headers: []StaticHeader{
			{Path: "/*", Name: "X-Site", Value: "yes"},
		},
	}
}

func TestExternalRewriteProxiesAnyMethodAtTheOriginalPath(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		body, _ := io.ReadAll(r.Body)
		w.Header().Set("X-Upstream-Path", r.URL.RequestURI())
		w.Header().Set("X-Upstream-Method", r.Method)
		w.Header().Set("X-Upstream-Host", r.Host)
		w.Header().Set("X-Upstream-Custom", r.Header.Get("X-Custom"))
		w.Header().Set("X-Upstream-Hop", r.Header.Get(proxyHopHeader))
		w.Header().Set("Location", "https://elsewhere.example/next")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write(append([]byte("api:"), body...))
	}))
	defer upstream.Close()
	host := strings.TrimPrefix(upstream.URL, "http://")

	h, _ := newTestHandler(t, externalSite("http://"+host+"/v1/*"), nil)
	h.external = newExternalProxy(func(net.IP) bool { return false }) // the test dials loopback

	req := httptest.NewRequest(http.MethodPost, "https://site.onbex.co/api/users?x=1", strings.NewReader("payload"))
	req.Header.Set("X-Custom", "kept")
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)

	if rr.Code != http.StatusCreated || rr.Body.String() != "api:payload" {
		t.Fatalf("response = %d %q, want the destination's own", rr.Code, rr.Body.String())
	}
	for header, want := range map[string]string{
		"X-Upstream-Path": "/v1/users?x=1", "X-Upstream-Method": "POST", "X-Upstream-Host": host,
		"X-Upstream-Custom": "kept", "X-Upstream-Hop": "1",
		"Location": "https://elsewhere.example/next", // a redirect is passed through, not followed
		"X-Site":   "",                               // no header rule of the site's applies (w8-routine/593)
	} {
		if got := rr.Header().Get(header); got != want {
			t.Errorf("%s = %q, want %q", header, got, want)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("upstream saw %d requests, want 1", hits.Load())
	}

	// GET works the same, and a method no rule claims gets the bare 200.
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://site.onbex.co/api/ping", nil))
	if rr.Code != http.StatusCreated || rr.Header().Get("X-Upstream-Path") != "/v1/ping" {
		t.Errorf("GET = %d, path %q", rr.Code, rr.Header().Get("X-Upstream-Path"))
	}
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "https://site.onbex.co/other", nil))
	if rr.Code != http.StatusOK || rr.Body.Len() != 0 {
		t.Errorf("POST to an unclaimed path = %d %q, want a bare 200", rr.Code, rr.Body)
	}
}

// A published file wins over the rule, at "/" (its index.html) as on any path.
func TestExternalRewriteNeverShadowsAFile(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer upstream.Close()
	host := strings.TrimPrefix(upstream.URL, "http://")
	site := Site{Routes: []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "http://" + host + "/*"}}}
	h, _ := newTestHandler(t, site, map[string]Object{
		key("app.js"):     {Body: []byte("JS")},
		key("index.html"): {Body: []byte("HOME")},
	})
	h.external = newExternalProxy(func(net.IP) bool { return false })

	for path, want := range map[string]string{"/app.js": "JS", "/": "HOME"} {
		if rec := do(h, http.MethodGet, path); rec.Code != http.StatusOK || rec.Body.String() != want {
			t.Errorf("GET %s = %d %q, want the published file", path, rec.Code, rec.Body)
		}
		if rec := do(h, http.MethodHead, path); rec.Code != http.StatusOK {
			t.Errorf("HEAD %s = %d, want the published file's 200", path, rec.Code)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("upstream saw %d requests", hits.Load())
	}
}

// w6/207: Render names "/" as a valid source ("such as /blog, or even /",
// render.com/docs/redirects-rewrites) and applies its rules there, so on a site
// with no /index.html an external rewrite claiming "/" proxies it for every
// method, whether the rule's source is "/" itself or a catch-all.
func TestExternalRewriteAppliesAtTheRoot(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Upstream-Path", r.URL.RequestURI())
		w.Header().Set("X-Upstream-Method", r.Method)
		_, _ = w.Write([]byte("upstream home"))
	}))
	defer upstream.Close()
	for source, wantPath := range map[string]string{"/": "/landing", "/*": "/landing/"} {
		route := StaticRoute{Type: "rewrite", Source: source, Destination: upstream.URL + "/landing"}
		if source == "/*" {
			route.Destination += "/*"
		}
		h, _ := newTestHandler(t, Site{Routes: []StaticRoute{route}}, nil)
		h.external = newExternalProxy(func(net.IP) bool { return false }) // the test dials loopback

		for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
			rec := do(h, method, "/")
			if rec.Code != http.StatusOK || rec.Header().Get("X-Upstream-Method") != method ||
				rec.Header().Get("X-Upstream-Path") != wantPath {
				t.Errorf("%s %s / = %d (upstream %s %q), want the destination %q",
					source, method, rec.Code, rec.Header().Get("X-Upstream-Method"),
					rec.Header().Get("X-Upstream-Path"), wantPath)
			}
			wantBody := "upstream home"
			if method == http.MethodHead {
				wantBody = ""
			}
			if rec.Body.String() != wantBody {
				t.Errorf("%s %s / body = %q, want %q", source, method, rec.Body, wantBody)
			}
		}
	}
}

// The default proxy refuses every non-public destination: nothing is dialled.
func TestExternalRewriteRefusesNonPublicDestinations(t *testing.T) {
	var hits atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { hits.Add(1) }))
	defer upstream.Close()
	for _, dest := range []string{
		upstream.URL + "/*",                    // loopback
		"http://127.0.0.1:1/*",                 // loopback literal
		"http://10.0.0.1/*",                    // private
		"http://169.254.169.254/latest/*",      // cloud metadata
		"http://localhost/*",                   // resolves to loopback
		"http://kubernetes.default.svc/*",      // cluster-internal name
		"http://bex-api.bex-system.svc:8090/*", // control plane
	} {
		h, _ := newTestHandler(t, externalSite(dest), nil) // the production dialer
		rr := httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://site.onbex.co/api/x", nil))
		if rr.Code != http.StatusBadGateway {
			t.Errorf("%s: response = %d, want 502", dest, rr.Code)
		}
	}
	if hits.Load() != 0 {
		t.Errorf("a refused destination was dialled %d times", hits.Load())
	}
}

// A destination on the platform's own static hosts, or a request this server
// already proxied, is a loop.
func TestExternalRewriteRefusesLoops(t *testing.T) {
	h, _ := newTestHandler(t, externalSite("https://"+testHost+"/*"), nil)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://site.onbex.co/api/x", nil)) // the test resolver knows site.onbex.co
	if rr.Code != http.StatusLoopDetected || rr.Header().Get("X-Site") != "" {
		t.Errorf("a static-host destination = %d %v, want 508 and no header rule", rr.Code, rr.Header())
	}
	req := httptest.NewRequest(http.MethodGet, "https://site.onbex.co/api/x", nil)
	req.Header.Set(proxyHopHeader, "1")
	rr = httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if rr.Code != http.StatusLoopDetected {
		t.Errorf("a proxied request = %d, want 508", rr.Code)
	}
}

// ADR103 F1: the edge's own X-Forwarded-Server (a Traefik pod name) and its
// no-Accept-Encoding marker (w8/363) never reach a destination; the visitor's
// forwarding headers still do.
func TestExternalRewriteDropsPlatformInternalHeaders(t *testing.T) {
	seen := make(chan http.Header, 1)
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen <- r.Header.Clone()
	}))
	defer upstream.Close()
	h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
	h.external = newExternalProxy(func(net.IP) bool { return false })

	req := httptest.NewRequest(http.MethodGet, "https://site.onbex.co/api/x", nil)
	req.Header.Set("X-Forwarded-Server", "traefik-7d9c5b8f6-abcde")
	req.Header.Set("X-Forwarded-For", "203.0.113.7")
	req.Header.Set("Forwarded", "for=203.0.113.7;host=proxy.example")
	req.Header.Set(noAcceptEncodingHeader, "1")
	h.ServeHTTP(httptest.NewRecorder(), req)

	var got http.Header
	select {
	case got = <-seen:
	default:
		t.Fatal("the request was not proxied")
	}
	if v := got.Get("X-Forwarded-Server"); v != "" {
		t.Errorf("X-Forwarded-Server = %q reached the destination", v)
	}
	if v := got.Get(noAcceptEncodingHeader); v != "" {
		t.Errorf("%s = %q reached the destination", noAcceptEncodingHeader, v)
	}
	if v := got.Get("X-Forwarded-For"); v != "203.0.113.7" {
		t.Errorf("X-Forwarded-For = %q, want the visitor's", v)
	}
	if v := got.Values("Forwarded"); len(v) != 1 || v[0] != "for=203.0.113.7;host=proxy.example" {
		t.Errorf("Forwarded = %q, want the visitor's", v)
	}
}

// ADR103 F2: one site's proxied requests in flight are bounded, and a site at
// its bound leaves every other site's rewrites alone.
func TestExternalRewriteBoundsOneSitesProxiesInFlight(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()
	busy := externalSite(upstream.URL + "/*")
	busy.AppID = "busy"
	h, _ := newTestHandler(t, busy, nil)
	h.external = newExternalProxy(func(net.IP) bool { return false })
	for range maxSiteProxies {
		if !h.external.gate.acquire("busy") {
			t.Fatal("could not fill the busy site's slots")
		}
	}

	rr := httptest.NewRecorder()
	h.serveExternalRewrite(rr, httptest.NewRequest(http.MethodGet, "https://busy.onbex.co/api/x", nil), busy, "/api/x", mustParseURL(t, upstream.URL+"/x"))
	if rr.Code != http.StatusServiceUnavailable || rr.Header().Get("Retry-After") != "1" {
		t.Fatalf("a site at its bound answered %d (Retry-After %q), want 503 with Retry-After 1", rr.Code, rr.Header().Get("Retry-After"))
	}

	// Another site is untouched, and its finished requests give their slots
	// back: more of them in a row than its bound all succeed.
	other := busy
	other.AppID = "other"
	for i := range maxSiteProxies + 1 {
		rr = httptest.NewRecorder()
		h.serveExternalRewrite(rr, httptest.NewRequest(http.MethodGet, "https://other.onbex.co/api/x", nil), other, "/api/x", mustParseURL(t, upstream.URL+"/x"))
		if rr.Code != http.StatusOK || rr.Body.String() != "ok" {
			t.Fatalf("another site's request %d answered %d %q, want its destination's 200", i, rr.Code, rr.Body.String())
		}
	}
}

// ADR103 F3: a destination answering more than the response budget aborts
// the response rather than delivering a truncated body under its success
// status; a body of exactly the budget is delivered whole.
func TestExternalRewriteAbortsAnOversizedResponse(t *testing.T) {
	var size atomic.Int32
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, strings.Repeat("x", int(size.Load())))
	}))
	defer upstream.Close()
	h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
	h.external = newExternalProxy(func(net.IP) bool { return false })
	h.external.maxResponse = 10

	serve := func() (rr *httptest.ResponseRecorder, aborted bool) {
		defer func() {
			if v := recover(); v != nil {
				if v != http.ErrAbortHandler {
					panic(v)
				}
				aborted = true
			}
		}()
		rr = httptest.NewRecorder()
		h.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "https://site.onbex.co/api/x", nil))
		return rr, false
	}
	size.Store(10)
	if rr, aborted := serve(); aborted || rr.Body.Len() != 10 {
		t.Fatalf("a body of exactly the budget: aborted %v, %d bytes; want it delivered whole", aborted, rr.Body.Len())
	}
	size.Store(11)
	if _, aborted := serve(); !aborted {
		t.Fatal("a body over the budget was delivered truncated, want the response aborted")
	}
}

func mustParseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

type hostMapResolver map[string]Site

func (m hostMapResolver) Resolve(host string) (Site, bool) {
	s, ok := m[strings.ToLower(host)]
	return s, ok
}

const customDomainHost = "app.example.com"

func newDualHostExternalHandler(baseSite Site) *Handler {
	baseSite.AppID, baseSite.Revision = appID, rev
	platformSite := baseSite
	platformSite.PlatformHost = true
	customSite := baseSite
	customSite.PlatformHost = false
	h := New(hostMapResolver{
		testHost:         platformSite,
		customDomainHost: customSite,
	}, newFakeOrigin(nil), 1<<20)
	h.external = newExternalProxy(func(net.IP) bool { return false })
	return h
}

// nonFlushingWriter exposes only http.ResponseWriter so ResponseController.Flush
// returns http.ErrNotSupported.
type nonFlushingWriter struct {
	hdr  http.Header
	code int
	body strings.Builder
}

func (w *nonFlushingWriter) Header() http.Header         { return w.hdr }
func (w *nonFlushingWriter) WriteHeader(code int)        { w.code = code }
func (w *nonFlushingWriter) Write(p []byte) (int, error) { return w.body.Write(p) }

// TestExternalRewriteFiltersPlatformHostCookiesAndRelaysHSTS: on the shared
// platform suffix (*.onbex.co), under a port too, upstream Domain= Set-Cookie
// headers are stripped (w33/m1110 t001), while a custom domain passes them on.
// Both relay the upstream's HSTS or its absence, whatever rule the site has, as
// 116 of 116 rewrites on Render did (w8-routine/593).
func TestExternalRewriteFiltersPlatformHostCookiesAndRelaysHSTS(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Set-Cookie", "host=1; Path=/")
		w.Header().Add("Set-Cookie", "bad1=1; Domain=.onbex.co")
		w.Header().Add("Set-Cookie", "bad2=1; Domain=onbex.co")
		w.Header().Add("Set-Cookie", "bad3=1; Domain = .onbex.co")
		w.Header().Add("Set-Cookie", "bad4=1; Domain\t= onbex.co; Path=/")
		w.Header().Add("Set-Cookie", "custom=1; Domain=example.com")
		w.Header().Add("Set-Cookie", "host2=2; HttpOnly; Secure; SameSite=Lax")
		if hsts := r.Header.Get("X-Want-HSTS"); hsts != "" {
			w.Header().Set("Strict-Transport-Security", hsts)
		}
		_, _ = io.WriteString(w, "ok")
	}))
	defer upstream.Close()

	h := newDualHostExternalHandler(Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/api/*", Destination: upstream.URL + "/*"}},
		Headers: []StaticHeader{
			{Path: "/api/rule/*", Name: "Strict-Transport-Security", Value: "max-age=60"},
		},
	})

	wantPlatformCookies := []string{"host=1; Path=/", "host2=2; HttpOnly; Secure; SameSite=Lax"}
	wantCustomCookies := []string{
		"host=1; Path=/",
		"bad1=1; Domain=.onbex.co",
		"bad2=1; Domain=onbex.co",
		"bad3=1; Domain = .onbex.co",
		"bad4=1; Domain\t= onbex.co; Path=/",
		"custom=1; Domain=example.com",
		"host2=2; HttpOnly; Secure; SameSite=Lax",
	}

	for _, tc := range []struct {
		name         string
		host         string
		path         string
		method       string
		upstreamHSTS string
		wantCookies  []string
		wantHSTS     string
	}{
		{
			name:         "platform host drops Domain cookies and relays upstream HSTS",
			host:         testHost,
			path:         "/api/test",
			method:       http.MethodGet,
			upstreamHSTS: "max-age=600",
			wantCookies:  wantPlatformCookies,
			wantHSTS:     "max-age=600",
		},
		{
			name:        "platform host sends no HSTS when upstream omits it (POST)",
			host:        testHost,
			path:        "/api/test",
			method:      http.MethodPost,
			wantCookies: wantPlatformCookies,
			wantHSTS:    "",
		},
		{
			name:        "platform host lets no HSTS rule apply (HEAD)",
			host:        testHost,
			path:        "/api/rule/test",
			method:      http.MethodHead,
			wantCookies: wantPlatformCookies,
			wantHSTS:    "",
		},
		{
			name:         "platform host under a port drops Domain cookies and keeps upstream HSTS",
			host:         testHost + ":8443",
			path:         "/api/test",
			method:       http.MethodGet,
			upstreamHSTS: "max-age=600; includeSubDomains",
			wantCookies:  wantPlatformCookies,
			wantHSTS:     "max-age=600; includeSubDomains",
		},
		{
			name:        "platform host under a port omits HSTS when upstream omits it",
			host:        testHost + ":8443",
			path:        "/api/test",
			method:      http.MethodGet,
			wantCookies: wantPlatformCookies,
			wantHSTS:    "",
		},
		{
			name:         "custom domain preserves upstream Domain cookies and HSTS",
			host:         "app.example.com",
			path:         "/api/test",
			method:       http.MethodGet,
			upstreamHSTS: "max-age=600; includeSubDomains",
			wantCookies:  wantCustomCookies,
			wantHSTS:     "max-age=600; includeSubDomains",
		},
		{
			name:        "custom domain omits HSTS when upstream omits it",
			host:        "app.example.com",
			path:        "/api/test",
			method:      http.MethodGet,
			wantCookies: wantCustomCookies,
			wantHSTS:    "",
		},
		{
			name:         "custom domain lets no HSTS rule replace upstream's",
			host:         "app.example.com",
			path:         "/api/rule/test",
			method:       http.MethodGet,
			upstreamHSTS: "max-age=600",
			wantCookies:  wantCustomCookies,
			wantHSTS:     "max-age=600",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rr := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, "https://"+tc.host+tc.path, nil)
			if tc.upstreamHSTS != "" {
				req.Header.Set("X-Want-HSTS", tc.upstreamHSTS)
			}
			h.ServeHTTP(rr, req)
			if rr.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rr.Code)
			}
			if got := rr.Header().Values("Set-Cookie"); !slices.Equal(got, tc.wantCookies) {
				t.Errorf("Set-Cookie = %q, want %q", got, tc.wantCookies)
			}
			if got := rr.Header().Get("Strict-Transport-Security"); got != tc.wantHSTS {
				t.Errorf("Strict-Transport-Security = %q, want %q", got, tc.wantHSTS)
			}
		})
	}
}

// TestExternalRewriteRelaysTheDestinationsFields: a header rule for the site's
// pages, whatever it names, reaches no answer the site relays, and the
// destination's own fields do, those an edge like Render's adds included: 52
// static sites whose rules read on / sent none of them on a rewritten path, 100
// of 100 destinations on Render had their X-Render-Origin-Server and Rndr-Id
// relayed, and a suspended one its X-Render-Routing (captured 2026-12-31,
// w8-routine/593). The fields the CDN writes over an origin's stay its own: the
// cache status, the ray and the order bex's edge writes the answer in.
func TestExternalRewriteRelaysTheDestinationsFields(t *testing.T) {
	const upstreamCSP = "default-src 'none'"
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name, value := range map[string]string{
			"X-Render-Origin-Server": "uvicorn", "Rndr-Id": "0f7f9bdb-3e4d-4aeb",
			"Content-Security-Policy": upstreamCSP, "X-App": "kept",
			// The edge's own.
			"CF-Cache-Status": "HIT", "Cf-Ray": "0000000000000000-AAA", "Alt-Svc": `h3=":443"`, edgeOrderHeader: "X-App, Cf-Ray",
		} {
			w.Header().Set(name, value)
		}
		if r.URL.Path == "/suspended" {
			w.Header().Set(notserving.RoutingHeader, notserving.RoutingSuspendByUser)
			w.WriteHeader(http.StatusServiceUnavailable)
		}
		_, _ = io.WriteString(w, "upstream")
	}))
	defer upstream.Close()

	site := Site{Routes: []StaticRoute{{Type: "rewrite", Source: "/api/*", Destination: upstream.URL + "/*"}}}
	for _, name := range []string{
		"X-Site", "X-App", "Content-Security-Policy", "Cache-Control", "Content-Type", "Vary", "Strict-Transport-Security",
		"x-render-routing", "cf-ray", "rndr-id", "x-render-origin-server", "cf-cache-status", "x-bex-edge-order",
	} {
		site.Headers = append(site.Headers, StaticHeader{Path: "/*", Name: name, Value: "rule"}, StaticHeader{Path: "/api/*", Name: name, Value: "rule"})
	}
	h := newDualHostExternalHandler(site)

	for _, host := range []string{testHost, customDomainHost} {
		for _, tc := range []struct {
			method, path, routing, status string
			code                          int
		}{
			{http.MethodGet, "/api/ping", "", "BYPASS", http.StatusOK},
			{http.MethodHead, "/api/ping", "", "BYPASS", http.StatusOK},
			{http.MethodPost, "/api/ping", "", "DYNAMIC", http.StatusOK},
			{http.MethodGet, "/api/suspended", notserving.RoutingSuspendByUser, "BYPASS", http.StatusServiceUnavailable},
		} {
			rr := httptest.NewRecorder()
			h.ServeHTTP(rr, httptest.NewRequest(tc.method, "https://"+host+tc.path, nil))
			if rr.Code != tc.code {
				t.Errorf("%s %s%s = %d, want %d", tc.method, host, tc.path, rr.Code, tc.code)
			}
			for name, want := range map[string]string{
				"X-Render-Origin-Server": "uvicorn", "Rndr-Id": "0f7f9bdb-3e4d-4aeb", notserving.RoutingHeader: tc.routing,
				"Content-Security-Policy": upstreamCSP, "X-App": "kept", "X-Site": "", "Strict-Transport-Security": "",
				"CF-Cache-Status": tc.status, "Cf-Ray": "", "Alt-Svc": "",
			} {
				if got := strings.Join(rr.Header().Values(name), "|"); got != want {
					t.Errorf("%s %s%s: %s = %q, want %q", tc.method, host, tc.path, name, got, want)
				}
			}
			if got := rr.Header().Values(edgeOrderHeader); len(got) != 1 || !strings.HasPrefix(got[0], "Cache-Control, ") {
				t.Errorf("%s %s%s: order %q, want this server's own", tc.method, host, tc.path, got)
			}
			for name, values := range rr.Header() {
				if slices.Contains(values, "rule") {
					t.Errorf("%s %s%s: %s = %q, a header rule's", tc.method, host, tc.path, name, values)
				}
			}
		}
	}
}

// TestExternalRewriteWritesVaryAsRendersCDN reads each shape of Vary a
// destination was found to send, and what Render's CDN made of it, whatever the
// status (222 answers of 37 rewrites, captured 2026-12-31, w8-routine/593).
func TestExternalRewriteWritesVaryAsRendersCDN(t *testing.T) {
	var vary []string
	status := http.StatusOK
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header()["Vary"] = vary
		w.WriteHeader(status)
	}))
	defer upstream.Close()
	h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
	h.external = newExternalProxy(func(net.IP) bool { return false })

	for _, tc := range []struct{ sent, want []string }{
		{nil, []string{"accept-encoding"}},
		{[]string{"Accept-Encoding"}, []string{"Accept-Encoding"}},
		{[]string{"Accept-Encoding, origin"}, []string{"Accept-Encoding, origin"}},
		{[]string{"Origin"}, []string{"Origin, accept-encoding"}},
		{[]string{"Origin", "Accept-Encoding"}, []string{"Origin, accept-encoding"}},
		{[]string{"Origin", "Accept-Encoding", "Accept-Encoding"}, []string{"Origin, accept-encoding"}},
		{[]string{"Origin, Accept-Encoding", "Accept-Encoding"}, []string{"Origin, Accept-Encoding", "Accept-Encoding"}},
		{
			[]string{"Origin", "Access-Control-Request-Method", "Access-Control-Request-Headers", "Accept-Encoding"},
			[]string{"Origin, accept-encoding"},
		},
		{[]string{"*"}, []string{"*"}},
	} {
		for _, status = range []int{http.StatusOK, http.StatusNotModified, http.StatusNotFound} {
			for method, want := range map[string][]string{
				http.MethodGet: tc.want, http.MethodHead: tc.want, http.MethodPut: tc.want,
				http.MethodPost: tc.sent, http.MethodOptions: tc.sent,
			} {
				vary = tc.sent
				if got := do(h, method, "/api/x").Header().Values("Vary"); !slices.Equal(got, want) {
					t.Errorf("%s, %d, sent %q: Vary = %q, want %q", method, status, tc.sent, got, want)
				}
			}
		}
	}
}

// TestExternalRewriteNamesACacheControlForADestinationElsewhere: Render sends
// max-age=0 where the destination sent no Cache-Control and runs outside its
// static sites' region, another host or a service in another region (31 of 31
// rewrites), and none for a service in that region (38 of 39), to any method
// (captured 2026-12-31, w8-routine/593). Every service of bex's runs beside the
// static server.
func TestExternalRewriteNamesACacheControlForADestinationElsewhere(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if sent := r.URL.Query().Get("cc"); sent != "" {
			w.Header().Set("Cache-Control", sent)
		}
	}))
	defer upstream.Close()
	dial := func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, upstream.Listener.Addr().String())
	}
	for _, tc := range []struct{ base, destination, query, want string }{
		{"onbex.co", "api.example.com", "", "max-age=0"},
		{"onbex.co", "api.example.com", "?cc=public,max-age=60", "public,max-age=60"},
		{"onbex.co", "api.onbex.co", "", ""},
		{"onbex.co", "API.OnBex.co", "", ""},
		{"onbex.co", "api.onbex.co:8080", "", ""},
		{"onbex.co", "api.onbex.co", "?cc=no-store", "no-store"},
		{"onbex.co", "notonbex.co", "", "max-age=0"},
		{"", "api.example.com", "", "max-age=0"},
	} {
		site := externalSite("http://" + tc.destination + "/*")
		site.BaseDomain = tc.base
		h, _ := newTestHandler(t, site, nil)
		h.external.client.Transport.(*http.Transport).DialContext = dial
		for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
			rr := do(h, method, "/api/x"+tc.query)
			if got := rr.Header().Get("Cache-Control"); rr.Code != http.StatusOK || got != tc.want {
				t.Errorf("%s of %s%s on %q: %d, Cache-Control %q, want %q", method, tc.destination, tc.query, tc.base, rr.Code, got, tc.want)
			}
		}
	}
}

// TestExternalRewriteAnswersForASilentDestinationAsRender: a destination that
// gives no answer reads Render's empty 502, which names itself, with none of
// the site's rules or HSTS (captured 2026-12-31 on 26 static sites,
// w8-routine/593), its fields in the order of the method and the protocol, and to
// an Upgrade with no Vary (captured the same day, w8-routine/595).
func TestExternalRewriteAnswersForASilentDestinationAsRender(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	h := newDualHostExternalHandler(externalSite(gone.URL + "/*"))
	const (
		varyFirst = "VARY, Rndr-Id, X-Render-Routing, Cf-Cache-Status, Server"
		varyLate  = "Rndr-Id, X-Render-Routing, Cf-Cache-Status, VARY, Server"
		noVary    = "Rndr-Id, X-Render-Routing, Cf-Cache-Status, Server"
	)
	http2, upgrade := http.Header{edgeHTTP2Header: {"1"}}, http.Header{"Connection": {"Upgrade"}, "Upgrade": {"foo"}}
	for _, tc := range []struct {
		method                      string
		header                      http.Header
		status, vary, length, order string
	}{
		{http.MethodGet, nil, "BYPASS", "accept-encoding", "0", varyFirst},
		{http.MethodGet, http2, "BYPASS", "accept-encoding", "0", varyLate},
		{http.MethodGet, upgrade, "BYPASS", "", "0", noVary},
		{http.MethodHead, nil, "BYPASS", "accept-encoding", "", varyLate},
		{http.MethodHead, http2, "BYPASS", "accept-encoding", "", varyLate},
		{http.MethodHead, upgrade, "BYPASS", "", "0", noVary},
		{http.MethodPut, nil, "DYNAMIC", "accept-encoding", "0", varyFirst},
		{http.MethodPut, http2, "DYNAMIC", "accept-encoding", "0", varyFirst},
		{http.MethodPost, nil, "DYNAMIC", "", "0", noVary},
		{http.MethodDelete, http2, "DYNAMIC", "", "0", noVary},
	} {
		want := http.Header{"X-Render-Routing": {"rewrite-error"}, "Cf-Cache-Status": {tc.status}, edgeOrderHeader: {tc.order}}
		for name, value := range map[string]string{"Vary": tc.vary, "Content-Length": tc.length} {
			if value != "" {
				want.Set(name, value)
			}
		}
		rr := doWith(h, tc.method, "/api/x", tc.header)
		if rr.Code != http.StatusBadGateway || rr.Body.Len() != 0 || !maps.EqualFunc(rr.Header(), want, slices.Equal) {
			t.Errorf("%s %v = %d %q %v, want an empty 502 with %v", tc.method, tc.header, rr.Code, rr.Body, rr.Header(), want)
		}
	}
}

// TestExternalRewriteStreamsSSEAndChunkedIncrementally verifies w33/m1110 t003:
// SSE (including with charset parameters or known Content-Length) and chunked
// unknown-length responses flush headers and each chunk immediately before the
// upstream emits subsequent chunks, while HEAD and bodyless 204/304 answers
// complete without stalling.
func TestExternalRewriteStreamsSSEAndChunkedIncrementally(t *testing.T) {
	for _, tc := range []struct {
		name        string
		contentType string
		knownLength bool
		chunk1      string
		chunk2      string
	}{
		{
			name:        "SSE with charset parameter",
			contentType: "text/event-stream; charset=utf-8",
			chunk1:      "data: one\n",
			chunk2:      "data: two\n",
		},
		{
			name:        "SSE with explicit Content-Length",
			contentType: "text/event-stream",
			knownLength: true,
			chunk1:      "data: first\n",
			chunk2:      "data: second\n",
		},
		{
			name:        "chunked unknown-length NDJSON",
			contentType: "application/x-ndjson",
			chunk1:      "{\"n\":1}\n",
			chunk2:      "{\"n\":2}\n",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sendChunk1 := make(chan struct{})
			sendChunk2 := make(chan struct{})
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				rc := http.NewResponseController(w)
				w.Header().Set("Content-Type", tc.contentType)
				if tc.knownLength {
					w.Header().Set("Content-Length", strconv.Itoa(len(tc.chunk1)+len(tc.chunk2)))
				}
				w.WriteHeader(http.StatusOK)
				_ = rc.Flush()
				select {
				case <-sendChunk1:
				case <-r.Context().Done():
					return
				}
				_, _ = io.WriteString(w, tc.chunk1)
				_ = rc.Flush()
				select {
				case <-sendChunk2:
				case <-r.Context().Done():
					return
				}
				_, _ = io.WriteString(w, tc.chunk2)
				_ = rc.Flush()
			}))
			defer upstream.Close()

			h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
			h.external = newExternalProxy(func(net.IP) bool { return false })
			proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Host = testHost
				h.ServeHTTP(w, r)
			}))
			defer proxySrv.Close()

			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, proxySrv.URL+"/api/stream", nil)
			if err != nil {
				t.Fatal(err)
			}
			resp, err := proxySrv.Client().Do(req)
			if err != nil {
				t.Fatalf("client did not receive flushed headers before chunk 1: %v", err)
			}
			defer func() { _ = resp.Body.Close() }()
			if resp.StatusCode != http.StatusOK ||
				resp.Header.Get("Cf-Cache-Status") != "BYPASS" {
				t.Fatalf("headers = %d %v, want 200 BYPASS", resp.StatusCode, resp.Header)
			}

			// Release chunk 1 while keeping chunk 2 blocked: client must read chunk 1 immediately.
			close(sendChunk1)
			reader := bufio.NewReader(resp.Body)
			line1, err := reader.ReadString('\n')
			if err != nil || line1 != tc.chunk1 {
				t.Fatalf("chunk 1 = %q err=%v, want %q before chunk 2 is released", line1, err, tc.chunk1)
			}

			close(sendChunk2)
			line2, err := reader.ReadString('\n')
			if err != nil || line2 != tc.chunk2 {
				t.Fatalf("chunk 2 = %q err=%v, want %q", line2, err, tc.chunk2)
			}
			rest, err := io.ReadAll(reader)
			if err != nil || len(rest) != 0 {
				t.Fatalf("trailing = %q err=%v, want clean EOF", rest, err)
			}
		})
	}

	t.Run("HEAD and bodyless 204/304 on event-stream", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			w.Header().Set(notserving.RoutingHeader, "no-server")
			switch r.URL.Path {
			case "/204":
				w.WriteHeader(http.StatusNoContent)
			case "/304":
				w.WriteHeader(http.StatusNotModified)
			default:
				w.WriteHeader(http.StatusOK)
			}
		}))
		defer upstream.Close()
		h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
		h.external = newExternalProxy(func(net.IP) bool { return false })

		for _, tc := range []struct {
			method, path string
			wantCode     int
		}{
			{http.MethodHead, "/api/events", http.StatusOK},
			{http.MethodGet, "/api/204", http.StatusNoContent},
			{http.MethodGet, "/api/304", http.StatusNotModified},
		} {
			rr := do(h, tc.method, tc.path)
			if rr.Code != tc.wantCode || rr.Body.Len() != 0 || rr.Flushed ||
				rr.Header().Get("Cf-Cache-Status") != "BYPASS" ||
				rr.Header().Get(notserving.RoutingHeader) != "no-server" {
				t.Errorf("%s %s = %d flushed=%v body=%q hdr=%v", tc.method, tc.path, rr.Code, rr.Flushed, rr.Body.String(), rr.Header())
			}
		}
	})

	t.Run("fixed-length non-SSE does not eagerly flush", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/problem+json")
			w.Header().Set("Content-Length", "11")
			_, _ = io.WriteString(w, `{"ok":true}`)
		}))
		defer upstream.Close()
		h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
		h.external = newExternalProxy(func(net.IP) bool { return false })

		rr := do(h, http.MethodGet, "/api/json")
		if rr.Code != http.StatusOK || rr.Body.String() != `{"ok":true}` || rr.Flushed {
			t.Fatalf("fixed-length JSON = %d flushed=%v body=%q, want 200 un-flushed", rr.Code, rr.Flushed, rr.Body.String())
		}
	})
}

// TestExternalRewriteStreamingHandlesNonFlusherAndClientCancel verifies that a
// non-Flusher ResponseWriter works without panicking (tolerating
// http.ErrNotSupported) and that mid-stream client disconnect cancels the
// upstream request and releases the site's fetchGate slot.
func TestExternalRewriteStreamingHandlesNonFlusherAndClientCancel(t *testing.T) {
	t.Run("ResponseWriter without Flusher", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "text/event-stream")
			_, _ = io.WriteString(w, "data: ok\n\n")
		}))
		defer upstream.Close()
		h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
		h.external = newExternalProxy(func(net.IP) bool { return false })

		nw := &nonFlushingWriter{hdr: make(http.Header)}
		h.ServeHTTP(nw, httptest.NewRequest(http.MethodGet, "https://"+testHost+"/api/sse", nil))
		if nw.code != http.StatusOK || nw.body.String() != "data: ok\n\n" {
			t.Fatalf("non-flushing response = %d %q, want 200 data: ok\\n\\n", nw.code, nw.body.String())
		}
	})

	t.Run("client disconnect cancels upstream and releases fetchGate", func(t *testing.T) {
		upstreamCanceled := make(chan struct{})
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/ok" {
				_, _ = io.WriteString(w, "ready")
				return
			}
			rc := http.NewResponseController(w)
			w.Header().Set("Content-Type", "text/event-stream")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, "data: open\n")
			_ = rc.Flush()
			<-r.Context().Done()
			close(upstreamCanceled)
		}))
		defer upstream.Close()

		h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
		h.external = newExternalProxy(func(net.IP) bool { return false })
		h.external.gate = newFetchGate(1, 0, 1)

		serveDone := make(chan struct{}, 1)
		proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Host = testHost
			h.ServeHTTP(w, r)
			if r.URL.Path == "/api/hang" {
				serveDone <- struct{}{}
			}
		}))
		defer proxySrv.Close()

		reqCtx, cancelReq := context.WithCancel(t.Context())
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, proxySrv.URL+"/api/hang", nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := proxySrv.Client().Do(req)
		if err != nil {
			t.Fatalf("open stream failed: %v", err)
		}
		line, err := bufio.NewReader(resp.Body).ReadString('\n')
		if err != nil || line != "data: open\n" {
			_ = resp.Body.Close()
			cancelReq()
			t.Fatalf("first event = %q err=%v", line, err)
		}
		cancelReq()
		_ = resp.Body.Close()

		select {
		case <-upstreamCanceled:
		case <-time.After(3 * time.Second):
			t.Fatal("upstream was not canceled after client disconnect")
		}
		select {
		case <-serveDone:
		case <-time.After(3 * time.Second):
			t.Fatal("proxy handler did not finish after client disconnect")
		}

		// With the single gate slot released, the next request must succeed.
		nextResp, err := proxySrv.Client().Get(proxySrv.URL + "/api/ok")
		if err != nil {
			t.Fatalf("follow-up GET failed: %v", err)
		}
		defer func() { _ = nextResp.Body.Close() }()
		body, _ := io.ReadAll(nextResp.Body)
		if nextResp.StatusCode != http.StatusOK || string(body) != "ready" {
			t.Fatalf("follow-up after cancel = %d %q, want 200 ready (gate slot leaked?)", nextResp.StatusCode, body)
		}
	})
}

// TestExternalRewriteStreamingEnforcesADR103Bounds verifies that streaming
// responses preserve ADR103 F2/F3 protections: maxProxyResponseBytes exact
// boundary vs abort on limit+1, ResponseHeaderTimeout, proxyTimeout mid-stream
// abort, and fetchGate slot release after each failure.
func TestExternalRewriteStreamingEnforcesADR103Bounds(t *testing.T) {
	t.Run("chunked limit boundary vs over-limit abort", testExternalRewriteStreamingLimitBoundary)
	t.Run("ResponseHeaderTimeout returns 502 and releases gate", testExternalRewriteResponseHeaderTimeout)
	t.Run("proxyTimeout aborts stalled stream instead of clean EOF", testExternalRewriteProxyTimeoutMidStream)
	t.Run("non-canonical upstream header keys are canonicalized and filtered", testExternalRewriteNonCanonicalHeaders)
	t.Run("write error returns cleanly without panicking", testExternalRewriteWriteErrorReturnsCleanly)
}

func testExternalRewriteStreamingLimitBoundary(t *testing.T) {
	for _, tc := range []struct {
		name      string
		chunks    []string
		wantAbort bool
	}{
		{"exact limit across chunks", []string{"123456", "7890"}, false},
		{"over limit on second chunk", []string{"123456", "78901"}, true},
		{"over limit after hitting exact limit", []string{"1234567890", "x"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/probe" {
					_, _ = io.WriteString(w, "ok")
					return
				}
				rc := http.NewResponseController(w)
				w.Header().Set("Content-Type", "text/event-stream")
				w.WriteHeader(http.StatusOK)
				for _, c := range tc.chunks {
					_, _ = io.WriteString(w, c)
					_ = rc.Flush()
				}
			}))
			defer upstream.Close()

			h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
			h.external = newExternalProxy(func(net.IP) bool { return false })
			h.external.maxResponse = 10
			h.external.gate = newFetchGate(1, 0, 1)

			done := make(chan struct{}, 1)
			proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Host = testHost
				defer func() {
					if r.URL.Path == "/api/stream" {
						done <- struct{}{}
					}
				}()
				h.ServeHTTP(w, r)
			}))
			defer proxySrv.Close()

			resp, err := proxySrv.Client().Get(proxySrv.URL + "/api/stream")
			if err != nil {
				t.Fatalf("GET /api/stream failed: %v", err)
			}
			body, readErr := io.ReadAll(resp.Body)
			_ = resp.Body.Close()

			select {
			case <-done:
			case <-time.After(3 * time.Second):
				t.Fatal("proxy handler did not return")
			}

			if tc.wantAbort {
				if readErr == nil {
					t.Fatalf("oversized stream completed cleanly with %q, want aborted transfer error", body)
				}
			} else if readErr != nil || string(body) != "1234567890" {
				t.Fatalf("exact-limit stream = %q err=%v, want 1234567890 nil", body, readErr)
			}

			// Verify fetchGate slot was released even on abort.
			probe, err := proxySrv.Client().Get(proxySrv.URL + "/api/probe")
			if err != nil {
				t.Fatalf("probe after %s failed: %v", tc.name, err)
			}
			defer func() { _ = probe.Body.Close() }()
			if probe.StatusCode != http.StatusOK {
				t.Fatalf("probe status = %d, want 200 (gate slot leaked)", probe.StatusCode)
			}
		})
	}
}

func testExternalRewriteResponseHeaderTimeout(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			_, _ = io.WriteString(w, "ok")
			return
		}
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(release)
		upstream.Close()
	}()

	h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
	h.external = newExternalProxy(func(net.IP) bool { return false })
	h.external.client.Transport.(*http.Transport).ResponseHeaderTimeout = 40 * time.Millisecond
	h.external.gate = newFetchGate(1, 0, 1)

	rr := do(h, http.MethodGet, "/api/slow-head")
	if rr.Code != http.StatusBadGateway {
		t.Fatalf("slow headers = %d, want 502", rr.Code)
	}
	if rr2 := do(h, http.MethodGet, "/api/ok"); rr2.Code != http.StatusOK {
		t.Fatalf("follow-up = %d, want 200 (gate slot leaked)", rr2.Code)
	}
}

func testExternalRewriteProxyTimeoutMidStream(t *testing.T) {
	release := make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ok" {
			_, _ = io.WriteString(w, "ok")
			return
		}
		rc := http.NewResponseController(w)
		w.Header().Set("Content-Type", "text/event-stream")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "data: start\n")
		_ = rc.Flush()
		select {
		case <-release:
		case <-r.Context().Done():
		}
	}))
	defer func() {
		close(release)
		upstream.Close()
	}()

	h, _ := newTestHandler(t, externalSite(upstream.URL+"/*"), nil)
	h.external = newExternalProxy(func(net.IP) bool { return false })
	h.external.timeout = 80 * time.Millisecond
	h.external.gate = newFetchGate(1, 0, 1)

	done := make(chan struct{}, 1)
	proxySrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Host = testHost
		defer func() {
			if r.URL.Path == "/api/stall" {
				done <- struct{}{}
			}
		}()
		h.ServeHTTP(w, r)
	}))
	defer proxySrv.Close()

	resp, err := proxySrv.Client().Get(proxySrv.URL + "/api/stall")
	if err != nil {
		t.Fatalf("GET /api/stall failed: %v", err)
	}
	reader := bufio.NewReader(resp.Body)
	line, err := reader.ReadString('\n')
	if err != nil || line != "data: start\n" {
		_ = resp.Body.Close()
		t.Fatalf("first event = %q err=%v", line, err)
	}
	_, readErr := io.ReadAll(reader)
	_ = resp.Body.Close()
	if readErr == nil || errors.Is(readErr, io.EOF) {
		t.Fatalf("stalled stream after proxyTimeout ended with err=%v, want aborted transfer error", readErr)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("proxy handler did not return after proxyTimeout")
	}
	probe, err := proxySrv.Client().Get(proxySrv.URL + "/api/ok")
	if err != nil {
		t.Fatalf("probe after proxyTimeout failed: %v", err)
	}
	defer func() { _ = probe.Body.Close() }()
	if probe.StatusCode != http.StatusOK {
		t.Fatalf("probe status = %d, want 200 (gate slot leaked)", probe.StatusCode)
	}
}

func testExternalRewriteNonCanonicalHeaders(t *testing.T) {
	dst := make(http.Header)
	src := http.Header{
		"set-cookie":       {"host=1; Path=/", "bad=1; Domain=.onbex.co"},
		"x-render-routing": {"suspend-by-user"},
		"cf-ray":           {"forged-ray"},
		"x-custom":         {"kept"},
	}
	copyProxyResponseHeaders(dst, src, true)
	if got := dst.Values("Set-Cookie"); !slices.Equal(got, []string{"host=1; Path=/"}) {
		t.Errorf("Set-Cookie = %q, want [host=1; Path=/]", got)
	}
	if got := dst.Get(notserving.RoutingHeader); got != "suspend-by-user" {
		t.Errorf("X-Render-Routing = %q, want relayed", got)
	}
	if got := dst.Values("Cf-Ray"); len(got) != 0 {
		t.Errorf("Cf-Ray = %q, want stripped", got)
	}
	if got := dst.Get("X-Custom"); got != "kept" {
		t.Errorf("X-Custom = %q, want kept", got)
	}
}

func testExternalRewriteWriteErrorReturnsCleanly(t *testing.T) {
	fw := &failingWriter{hdr: make(http.Header)}
	if copyProxyBody(fw, http.NewResponseController(fw), t.Context(), strings.NewReader("payload"), 64, true) {
		t.Error("a body its client refused reads as copied whole")
	}
	if fw.writes != 1 {
		t.Fatalf("writes = %d, want 1 (stop on first write error)", fw.writes)
	}
}

type failingWriter struct {
	hdr    http.Header
	writes int
}

func (w *failingWriter) Header() http.Header { return w.hdr }
func (w *failingWriter) WriteHeader(int)     {}
func (w *failingWriter) Write([]byte) (int, error) {
	w.writes++
	return 0, errors.New("broken pipe")
}
