// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bex_client_ip_headers

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"
)

// serveRedirect runs one request through the httpsRedirect instance and
// reports whether it reached the route behind it.
func serveRedirect(t *testing.T, r *http.Request) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	return serveRedirectWith(t, &Config{HTTPSRedirect: true}, r)
}

// serveRedirectWith is serveRedirect with the instance's config, behind what
// the entrypoint's sanitizer sets on every answer.
func serveRedirectWith(t *testing.T, config *Config, r *http.Request) (*httptest.ResponseRecorder, bool) {
	t.Helper()
	passed := false
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		passed = true
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, "app")
	})
	h, err := New(context.Background(), next, config, "https")
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	// Traefik's entrypoint pre-sets a nil Content-Type to stop net/http's
	// sniffing (contenttype.DisableAutoDetection).
	rec.Header()["Content-Type"] = nil
	rec.Header().Set("Cf-Ray", "0123456789abcdef-FRA")
	rec.Header().Set("Rndr-Id", "01234567-89ab-cdef")
	h.ServeHTTP(rec, r)
	return rec, passed
}

// w8/357: Render answers plain HTTP with 301 for GET and HEAD and 307 for
// every other method, keeping the path and raw query, and with Go's
// http.Redirect body: HTML for GET, nothing otherwise.
func TestHTTPSRedirectSendsRendersCodePerMethod(t *testing.T) {
	const want = "https://probe.onbex.co/x/a%20b?q=1&r=%2F"
	for _, tc := range []struct {
		method, contentType, body string
		code                      int
	}{
		{http.MethodGet, "text/html; charset=utf-8", "<a href=\"https://probe.onbex.co/x/a%20b?q=1&amp;r=%2F\">Moved Permanently</a>.\n\n", 301},
		{http.MethodHead, "text/html; charset=utf-8", "", 301},
		{http.MethodPost, "", "", 307},
		{http.MethodPut, "", "", 307},
		{http.MethodPatch, "", "", 307},
		{http.MethodDelete, "", "", 307},
		{http.MethodOptions, "", "", 307},
	} {
		r := httptest.NewRequest(tc.method, "/x/a%20b?q=1&r=%2F", nil)
		r.Host = "probe.onbex.co"
		rec, passed := serveRedirect(t, r)
		if passed || rec.Code != tc.code || rec.Header().Get("Location") != want ||
			rec.Header().Get("Content-Type") != tc.contentType || rec.Body.String() != tc.body {
			t.Errorf("%s: passed %v, %d Location %q Content-Type %q body %q; want %d %q %q %q",
				tc.method, passed, rec.Code, rec.Header().Get("Location"), rec.Header().Get("Content-Type"), rec.Body.String(),
				tc.code, want, tc.contentType, tc.body)
		}
	}
}

func TestHTTPSRedirectReadsTheSchemeAndHostAsTraefikDoes(t *testing.T) {
	for _, tc := range []struct {
		name, target, host, proto string
		want                      string // Location; "" passes through
	}{
		{"https passes through", "https://probe.onbex.co/x?q=1", "", "", ""},
		{"https on 443 passes through", "https://probe.onbex.co/x", "probe.onbex.co:443", "", ""},
		{"a WebSocket over TLS passes through", "https://probe.onbex.co/ws", "", "wss", ""},
		{"a WebSocket over plain HTTP redirects", "/ws", "probe.onbex.co", "ws", "https://probe.onbex.co/ws"},
		{"the edge's http overrides the TLS state", "https://probe.onbex.co/x", "", "http", "https://probe.onbex.co/x"},
		{"http drops port 80", "/x?q=1", "probe.onbex.co:80", "", "https://probe.onbex.co/x?q=1"},
		{"https on another port goes to 443", "https://probe.onbex.co:8443/x", "", "", "https://probe.onbex.co/x"},
		{"an absolute-form target keeps its path", "http://probe.onbex.co/a/b?c=%2F", "", "", "https://probe.onbex.co/a/b?c=%2F"},
		{"an empty query mark is kept", "/x?", "probe.onbex.co", "", "https://probe.onbex.co/x?"},
		{"an absolute-form target with no path goes to the root", "http://probe.onbex.co?q=1", "", "", "https://probe.onbex.co/?q=1"},
		{"a target with no path goes to the root", "x:@other.test/y", "probe.onbex.co", "http", "https://probe.onbex.co/"},
		{"a target of * goes to the root", "*", "probe.onbex.co", "", "https://probe.onbex.co/"},
		{"an IPv6 host keeps its brackets", "/x", "[2001:db8::1]:80", "", "https://[2001:db8::1]/x"},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.target, nil)
		if tc.host != "" {
			r.Host = tc.host
		}
		if tc.proto != "" {
			r.Header.Set("X-Forwarded-Proto", tc.proto)
		}
		rec, passed := serveRedirect(t, r)
		if tc.want == "" {
			if !passed || rec.Code != http.StatusNotFound || rec.Header().Get("Location") != "" {
				t.Errorf("%s: passed %v, %d Location %q; want it served", tc.name, passed, rec.Code, rec.Header().Get("Location"))
			}
			continue
		}
		if passed || rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != tc.want {
			t.Errorf("%s: passed %v, %d Location %q; want 301 to %q", tc.name, passed, rec.Code, rec.Header().Get("Location"), tc.want)
		}
	}
}

// w4/m703: Render's edge answers a redirect itself, with the request's cf-ray
// and no rndr-id. A web service's and the unknown host's read DYNAMIC for
// every method, with no Age or Vary, and so does a static site's 307 other than a PUT's.
func TestHTTPSRedirectAnswersRendersEdgeHeaders(t *testing.T) {
	methods := []string{http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions}
	for _, tc := range []struct {
		name    string
		config  *Config
		methods []string
	}{
		{"a web service", &Config{HTTPSRedirect: true}, methods},
		{"the unknown host", &Config{HTTPSRedirect: true, PlatformFallback: true}, methods},
		{"a static site's 307", &Config{HTTPSRedirect: true, StaticSite: true}, []string{http.MethodPost, http.MethodPatch, http.MethodDelete, http.MethodOptions}},
	} {
		for _, method := range tc.methods {
			r := httptest.NewRequest(method, "/x?q=1", nil)
			r.Host = "edge-" + method + ".onbex.co"
			rec, passed := serveRedirectWith(t, tc.config, r)
			h := rec.Header()
			if passed || rec.Code/100 != 3 || h.Get("Cf-Cache-Status") != "DYNAMIC" || h.Get("Cf-Ray") != "0123456789abcdef-FRA" ||
				len(h.Values("Rndr-Id")) != 0 || len(h.Values("Age")) != 0 || len(h.Values("Vary")) != 0 {
				t.Errorf("%s %s: passed %v, %d %v; want a redirect reading DYNAMIC with the ray and no Rndr-Id, Age or Vary", tc.name, method, passed, rec.Code, h)
			}
		}
	}
}

// w8-routine/524: Render's edge keeps an HTTP/1.0 connection that asks for
// keep-alive after its redirect, as it keeps an HTTP/1.1 one, so every
// redirect over HTTP/1, a static site's and a pair's onward hop included,
// carries the mark bex's Traefik build keeps such a connection on. HTTP/2
// has no Connection header. An HTTP/1.1 answer passed on carries none; an
// HTTP/1.0 one carries the mark (w8-routine/532), but an upgrade's.
func TestHTTPSRedirectMarksTheConnectionItKeeps(t *testing.T) {
	pair := &Config{HTTPSRedirect: true, RedirectHosts: map[string]string{"www.probe.onbex.co": "probe.onbex.co"}}
	for _, tc := range []struct {
		name, method, target string
		config               *Config
		proto                string
		want                 string
	}{
		{"GET", http.MethodGet, "http://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.1", "keep-alive"},
		{"HEAD", http.MethodHead, "http://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.1", "keep-alive"},
		{"POST", http.MethodPost, "http://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.1", "keep-alive"},
		{"GET over HTTP/1.0", http.MethodGet, "http://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.0", "keep-alive"},
		{"a static site's", http.MethodGet, "http://site.onbex.co/x", &Config{HTTPSRedirect: true, StaticSite: true}, "HTTP/1.1", "keep-alive"},
		{"the unknown host's", http.MethodGet, "http://none.onbex.co/x", &Config{HTTPSRedirect: true, PlatformFallback: true}, "HTTP/1.1", "keep-alive"},
		{"a pair's onward hop", http.MethodGet, "https://www.probe.onbex.co/x", pair, "HTTP/1.1", "keep-alive"},
		{"a pair's onward hop over HTTP/2", http.MethodGet, "https://www.probe.onbex.co/x", pair, "HTTP/2.0", ""},
		{"an answer passed on", http.MethodGet, "https://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.1", ""},
		{"an answer passed on over HTTP/2", http.MethodGet, "https://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/2.0", ""},
		{"an answer passed on over HTTP/1.0", http.MethodGet, "https://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.0", "keep-alive"},
		{"a HEAD passed on over HTTP/1.0", http.MethodHead, "https://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.0", "keep-alive"},
		{"a static site's answer over HTTP/1.0", http.MethodGet, "https://site.onbex.co/x", &Config{HTTPSRedirect: true, StaticSite: true}, "HTTP/1.0", "keep-alive"},
		{"the unknown host's 404 over HTTP/1.0", http.MethodGet, "https://none.onbex.co/x", &Config{HTTPSRedirect: true, PlatformFallback: true}, "HTTP/1.0", "keep-alive"},
		{"a suspended service's answer over HTTP/1.0", http.MethodGet, "https://probe.onbex.co/x", &Config{HTTPSRedirect: true, DropRndrID: true}, "HTTP/1.0", "keep-alive"},
		{"an upgrade passed on over HTTP/1.0", http.MethodGet, "https://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.0 upgrade", ""},
	} {
		r := httptest.NewRequest(tc.method, tc.target, nil)
		switch tc.proto {
		case "HTTP/2.0":
			r.Proto, r.ProtoMajor, r.ProtoMinor = "HTTP/2.0", 2, 0
		case "HTTP/1.0 upgrade":
			r.Header.Set("Connection", "keep-alive, Upgrade")
			r.Header.Set("Upgrade", "websocket")
			fallthrough
		case "HTTP/1.0":
			r.Proto, r.ProtoMajor, r.ProtoMinor = "HTTP/1.0", 1, 0
		}
		rec, _ := serveRedirectWith(t, tc.config, r)
		if got := rec.Header().Values("Connection"); tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0] != tc.want) {
			t.Errorf("%s: %d with Connection %q, want %q", tc.name, rec.Code, got, tc.want)
		}
	}
}

// w4/m703: a static site's GET and HEAD redirect read what Render's CDN
// reported for its stored copy: MISS the first time, then HIT with an Age, the
// two methods sharing the copy, and BYPASS with a query, which stores none.
// Each answer varies by encoding and carries no rndr-id.
func TestStaticSiteRedirectReadsTheStoredCopy(t *testing.T) {
	config := &Config{HTTPSRedirect: true, StaticSite: true}
	for i, tc := range []struct {
		method, target, host, status, age string
	}{
		{http.MethodGet, "/w4-m703/a%20b?q=1", "redirect-memo.onbex.co", "BYPASS", ""},
		{http.MethodGet, "/w4-m703/a%20b", "redirect-memo.onbex.co", "MISS", ""},
		{http.MethodHead, "/w4-m703/a%20b", "Redirect-Memo.onbex.co:80", "HIT", "0"},
		{http.MethodGet, "/w4-m703/a%20b?q=1", "redirect-memo.onbex.co", "BYPASS", ""},
		{http.MethodGet, "/w4-m703/a%20b/", "redirect-memo.onbex.co", "MISS", ""},
		{http.MethodGet, "/w4-m703/a%20b", "other-memo.onbex.co", "MISS", ""},
	} {
		r := httptest.NewRequest(tc.method, tc.target, nil)
		r.Host = tc.host
		rec, passed := serveRedirectWith(t, config, r)
		h := rec.Header()
		if passed || rec.Code != http.StatusMovedPermanently || h.Get("Cf-Cache-Status") != tc.status || h.Get("Age") != tc.age ||
			h.Get("Vary") != "accept-encoding" || h.Get("Cf-Ray") != "0123456789abcdef-FRA" || len(h.Values("Rndr-Id")) != 0 {
			t.Errorf("#%d %s %s%s: passed %v, %d %v; want 301 %s Age %q, Vary accept-encoding, the ray and no Rndr-Id",
				i, tc.method, tc.host, tc.target, passed, rec.Code, h, tc.status, tc.age)
		}
	}
}

// w4/m703: the stored copy lives staticRedirectTTL, Cloudflare's default for
// a 301, then reads EXPIRED once and is stored afresh. The Age counts whole
// seconds since it was stored.
func TestRedirectMemoExpiresAsCloudflareDoes(t *testing.T) {
	m := &redirectMemo{seen: map[string]time.Time{}}
	start := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	for i, tc := range []struct {
		after  time.Duration
		status string
		age    int64
	}{
		{0, "MISS", -1},
		{1500 * time.Millisecond, "HIT", 1},
		{staticRedirectTTL - time.Second, "HIT", int64((staticRedirectTTL - time.Second) / time.Second)},
		{staticRedirectTTL, "EXPIRED", -1},
		{staticRedirectTTL + 7*time.Second, "HIT", 7},
	} {
		status, age := m.status("site.onbex.co/x", false, start.Add(tc.after))
		if status != tc.status || age != tc.age {
			t.Errorf("#%d at +%v: %s Age %d, want %s Age %d", i, tc.after, status, age, tc.status, tc.age)
		}
	}
}

// w4/m703: the memo never holds more than maxStaticRedirects. A full memo
// drops its expired copies first, then arbitrary ones, and the URL it forgot
// reads MISS again.
func TestRedirectMemoIsBounded(t *testing.T) {
	m := &redirectMemo{seen: map[string]time.Time{}}
	start := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	for i := 0; i < maxStaticRedirects; i++ {
		at := start
		if i%2 == 0 {
			at = start.Add(-staticRedirectTTL) // stored two hours earlier
		}
		m.seen["old.onbex.co/"+strconv.Itoa(i)] = at
	}
	if status, _ := m.status("new.onbex.co/0", false, start); status != "MISS" || len(m.seen) != maxStaticRedirects/2+1 {
		t.Fatalf("%s with %d held; want MISS with only the %d fresh copies and the new one", status, len(m.seen), maxStaticRedirects/2)
	}
	for i := 1; i <= maxStaticRedirects; i++ {
		m.status("new.onbex.co/"+strconv.Itoa(i), false, start)
		if len(m.seen) > maxStaticRedirects {
			t.Fatalf("%d held after %d new URLs, past the bound %d", len(m.seen), i, maxStaticRedirects)
		}
	}
	forgotten := 0
	for i := 1; i < maxStaticRedirects; i += 2 {
		if _, ok := m.seen["old.onbex.co/"+strconv.Itoa(i)]; !ok {
			forgotten++
		}
	}
	if forgotten == 0 {
		t.Fatal("no fresh copy was evicted, though the memo filled twice")
	}
}

// w4/m703: the unknown host's 404 reads DYNAMIC and carries no rndr-id, as
// Render's no-such-service answer does, while a tenant route's passed-through
// answer keeps its rndr-id and gets no status from the redirect.
func TestFallbackMarksItsPassedThroughAnswer(t *testing.T) {
	for _, tc := range []struct {
		name          string
		config        *Config
		status, rndID string
	}{
		{"the unknown host", &Config{HTTPSRedirect: true, PlatformFallback: true}, "DYNAMIC", ""},
		{"a web service", &Config{HTTPSRedirect: true}, "", "01234567-89ab-cdef"},
		{"a static site", &Config{HTTPSRedirect: true, StaticSite: true}, "", "01234567-89ab-cdef"},
		{"a platform-suspended web service", &Config{HTTPSRedirect: true, DropRndrID: true}, "", ""},
		{"a suspended static site", &Config{HTTPSRedirect: true, StaticSite: true, DropRndrID: true}, "", ""},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
			rec, passed := serveRedirectWith(t, tc.config, httptest.NewRequest(method, "https://nobody.onbex.co/x", nil))
			h := rec.Header()
			if !passed || rec.Code != http.StatusNotFound || h.Get("Cf-Cache-Status") != tc.status || h.Get("Rndr-Id") != tc.rndID ||
				h.Get("Cf-Ray") != "0123456789abcdef-FRA" {
				t.Errorf("%s %s: passed %v, %d %v; want the route's 404 with status %q and Rndr-Id %q", tc.name, method, passed, rec.Code, h, tc.status, tc.rndID)
			}
		}
	}
}

// w4/755: a suspended static site's plain-HTTP redirect still reads the static
// site's cached redirect status (MISS/HIT/BYPASS + vary: accept-encoding) and
// drops Rndr-Id, while a platform-suspended web service's redirect stays DYNAMIC.
func TestDropRndrIDKeepsHTTPRedirectSemantics(t *testing.T) {
	staticCfg := &Config{HTTPSRedirect: true, StaticSite: true, DropRndrID: true}
	for i, tc := range []struct {
		method, target, status string
		wantVary               bool
	}{
		{http.MethodGet, "/w4-755/page", "MISS", true},
		{http.MethodHead, "/w4-755/page", "HIT", true},
		{http.MethodPost, "/w4-755/page", "DYNAMIC", false},
	} {
		r := httptest.NewRequest(tc.method, tc.target, nil)
		r.Host = "suspended-static.onbex.co"
		rec, passed := serveRedirectWith(t, staticCfg, r)
		h := rec.Header()
		if passed || rec.Code/100 != 3 || h.Get("Cf-Cache-Status") != tc.status || len(h.Values("Rndr-Id")) != 0 ||
			(h.Get("Vary") == "accept-encoding") != tc.wantVary || h.Get("Cf-Ray") != "0123456789abcdef-FRA" {
			t.Errorf("#%d %s: passed %v, %d %v; want redirect %s vary=%v no Rndr-Id", i, tc.method, passed, rec.Code, h, tc.status, tc.wantVary)
		}
	}

	webCfg := &Config{HTTPSRedirect: true, DropRndrID: true}
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		r := httptest.NewRequest(method, "/w4-755/web", nil)
		r.Host = "suspended-web.onbex.co"
		rec, passed := serveRedirectWith(t, webCfg, r)
		h := rec.Header()
		if passed || rec.Code/100 != 3 || h.Get("Cf-Cache-Status") != "DYNAMIC" || len(h.Values("Rndr-Id")) != 0 ||
			len(h.Values("Vary")) != 0 || h.Get("Cf-Ray") != "0123456789abcdef-FRA" {
			t.Errorf("web %s: passed %v, %d %v; want redirect DYNAMIC no Vary/Rndr-Id", method, passed, rec.Code, h)
		}
	}
}

// w4/m966: the redirecting half of a www/apex pair answers as Render's did
// (captured 2026-12-11): plain HTTP goes to HTTPS on its own host first, and
// HTTPS on to the canonical host, each with 301 for GET and HEAD and 307 for
// every other method, Go's http.Redirect answer, the path and raw query kept
// byte for byte, the host in lower case and any port dropped. Each reads
// DYNAMIC with the request's cf-ray and no Rndr-Id.
func TestRedirectHostsSendHTTPSToTheCanonicalHost(t *testing.T) {
	config := &Config{HTTPSRedirect: true, RedirectHosts: map[string]string{"www.example.com": "example.com", "Pair.Example.ORG": "www.pair.example.org"}}
	const path = "/a%2Fb/c;d?x=%zz&y=1+2&&z"
	for _, tc := range []struct {
		name, method, target, host, proto string
		code                              int
		want                              string
	}{
		{"https GET goes to the canonical host", http.MethodGet, "https://www.example.com" + path, "", "", 301, "https://example.com" + path},
		{"https HEAD", http.MethodHead, "https://www.example.com" + path, "", "", 301, "https://example.com" + path},
		{"https POST", http.MethodPost, "https://www.example.com" + path, "", "", 307, "https://example.com" + path},
		{"https OPTIONS", http.MethodOptions, "https://www.example.com" + path, "", "", 307, "https://example.com" + path},
		{"http GET goes to https on the same host first", http.MethodGet, "/x/a%20b?q=1", "www.example.com", "", 301, "https://www.example.com/x/a%20b?q=1"},
		{"http HEAD", http.MethodHead, "/x?q=1", "www.example.com", "", 301, "https://www.example.com/x?q=1"},
		{"http PUT", http.MethodPut, "/x?q=1", "www.example.com", "", 307, "https://www.example.com/x?q=1"},
		{"an uppercase host over https", http.MethodGet, "https://www.example.com/Path?Q=1", "WWW.Example.COM", "", 301, "https://example.com/Path?Q=1"},
		{"an uppercase host over http names it in lower case", http.MethodGet, "/Path?Q=1", "WWW.Example.COM", "", 301, "https://www.example.com/Path?Q=1"},
		{"an explicit :443", http.MethodGet, "https://www.example.com/x?q=1", "www.example.com:443", "", 301, "https://example.com/x?q=1"},
		{"an explicit :80", http.MethodGet, "/x?q=1", "www.example.com:80", "", 301, "https://www.example.com/x?q=1"},
		{"https on another port goes to 443 on the same host", http.MethodGet, "https://www.example.com:8443/x", "", "", 301, "https://www.example.com/x"},
		{"the edge's http wins over TLS", http.MethodGet, "https://www.example.com/x", "", "http", 301, "https://www.example.com/x"},
		{"a bare root", http.MethodGet, "https://www.example.com/", "", "", 301, "https://example.com/"},
		{"a configured name in mixed case", http.MethodGet, "https://pair.example.org/x", "", "", 301, "https://www.pair.example.org/x"},
	} {
		r := httptest.NewRequest(tc.method, tc.target, nil)
		if tc.host != "" {
			r.Host = tc.host
		}
		if tc.proto != "" {
			r.Header.Set("X-Forwarded-Proto", tc.proto)
		}
		rec, passed := serveRedirectWith(t, config, r)
		h := rec.Header()
		contentType, body := "", ""
		if tc.code == http.StatusMovedPermanently {
			contentType = "text/html; charset=utf-8"
			if tc.method == http.MethodGet {
				body = "<a href=\"" + strings.ReplaceAll(tc.want, "&", "&amp;") + "\">Moved Permanently</a>.\n\n"
			}
		}
		if passed || rec.Code != tc.code || h.Get("Location") != tc.want || h.Get("Content-Type") != contentType || rec.Body.String() != body ||
			h.Get("Cf-Cache-Status") != "DYNAMIC" || h.Get("Cf-Ray") != "0123456789abcdef-FRA" || len(h.Values("Rndr-Id")) != 0 ||
			len(h.Values("Age")) != 0 || len(h.Values("Vary")) != 0 {
			t.Errorf("%s: passed %v, %d %v body %q; want %d to %q, Content-Type %q, body %q, DYNAMIC, the ray and no Rndr-Id",
				tc.name, passed, rec.Code, h, rec.Body.String(), tc.code, tc.want, contentType, body)
		}
	}
}

// w4/m966: a host the redirect does not name passes through on HTTPS, so
// the operator's redirectRegex behind it, or the app, answers, and an
// instance with no redirect hosts is the plain scheme redirect, as a plugin
// from before the field reads the operator's spec.
func TestRedirectHostsPassOtherHostsThrough(t *testing.T) {
	for _, tc := range []struct {
		name   string
		config *Config
		host   string
	}{
		{"another host on the same route", &Config{HTTPSRedirect: true, RedirectHosts: map[string]string{"www.example.com": "example.com"}}, "www.other.example.com"},
		{"the canonical host itself", &Config{HTTPSRedirect: true, RedirectHosts: map[string]string{"www.example.com": "example.com"}}, "example.com"},
		{"a look-alike suffix", &Config{HTTPSRedirect: true, RedirectHosts: map[string]string{"www.example.com": "example.com"}}, "www.example.com.evil.test"},
		{"no redirect hosts", &Config{HTTPSRedirect: true}, "www.example.com"},
	} {
		r := httptest.NewRequest(http.MethodGet, "https://"+tc.host+"/x?q=1", nil)
		rec, passed := serveRedirectWith(t, tc.config, r)
		if !passed || rec.Code != http.StatusNotFound || rec.Header().Get("Location") != "" || rec.Header().Get("Rndr-Id") != "01234567-89ab-cdef" {
			t.Errorf("%s: passed %v, %d %v; want the route's own answer with its Rndr-Id", tc.name, passed, rec.Code, rec.Header())
		}
	}
}

// w4/m966: a static site's redirecting half reads what Render's CDN reported
// for it (captured 2026-12-11): its plain-HTTP 301 is the stored copy, MISS
// then HIT, like any static-site redirect, while its 301 on to the canonical
// host reads BYPASS, never stored, with or without a query. Both vary by
// encoding; a 307 reads DYNAMIC.
func TestStaticSiteRedirectHostsNeverStoreTheOnwardHop(t *testing.T) {
	config := &Config{HTTPSRedirect: true, StaticSite: true, RedirectHosts: map[string]string{"static-pair.example.com": "www.static-pair.example.com"}}
	for i, tc := range []struct {
		method, target, host, location, status, age, vary string
	}{
		{http.MethodGet, "https://static-pair.example.com/w4-m966", "", "https://www.static-pair.example.com/w4-m966", "BYPASS", "", "accept-encoding"},
		{http.MethodHead, "https://static-pair.example.com/w4-m966", "", "https://www.static-pair.example.com/w4-m966", "BYPASS", "", "accept-encoding"},
		{http.MethodGet, "https://static-pair.example.com/w4-m966?q=1", "", "https://www.static-pair.example.com/w4-m966?q=1", "BYPASS", "", "accept-encoding"},
		{http.MethodPost, "https://static-pair.example.com/w4-m966", "", "https://www.static-pair.example.com/w4-m966", "DYNAMIC", "", ""},
		{http.MethodGet, "/w4-m966", "static-pair.example.com", "https://static-pair.example.com/w4-m966", "MISS", "", "accept-encoding"},
		{http.MethodGet, "/w4-m966", "static-pair.example.com", "https://static-pair.example.com/w4-m966", "HIT", "0", "accept-encoding"},
		{http.MethodGet, "/w4-m966?q=1", "static-pair.example.com", "https://static-pair.example.com/w4-m966?q=1", "BYPASS", "", "accept-encoding"},
		{http.MethodPost, "/w4-m966", "static-pair.example.com", "https://static-pair.example.com/w4-m966", "DYNAMIC", "", ""},
	} {
		r := httptest.NewRequest(tc.method, tc.target, nil)
		if tc.host != "" {
			r.Host = tc.host
		}
		rec, passed := serveRedirectWith(t, config, r)
		h := rec.Header()
		if passed || rec.Code/100 != 3 || h.Get("Location") != tc.location || h.Get("Cf-Cache-Status") != tc.status || h.Get("Age") != tc.age ||
			h.Get("Vary") != tc.vary || len(h.Values("Rndr-Id")) != 0 {
			t.Errorf("#%d %s %s: passed %v, %d %v; want a redirect to %q reading %s, Age %q, Vary %q and no Rndr-Id",
				i, tc.method, tc.target, passed, rec.Code, h, tc.location, tc.status, tc.age, tc.vary)
		}
	}
}

// w4/845: Render's static site adds vary: accept-encoding to a PUT's 307 and
// to no other method's, with or without a body, on the HTTP hop and on a
// pair's onward hop (captured 2026-12-11). A web service's PUT carries none.
func TestStaticSitePutRedirectVariesByEncoding(t *testing.T) {
	pair := map[string]string{"put-pair.example.com": "www.put-pair.example.com"}
	for _, tc := range []struct {
		name   string
		config *Config
		target string
		host   string
		method string
		vary   string
	}{
		{"static http PUT", &Config{HTTPSRedirect: true, StaticSite: true}, "/w4-845", "put-static.example.com", http.MethodPut, "accept-encoding"},
		{"static http PATCH", &Config{HTTPSRedirect: true, StaticSite: true}, "/w4-845", "put-static.example.com", http.MethodPatch, ""},
		{"static http POST", &Config{HTTPSRedirect: true, StaticSite: true}, "/w4-845", "put-static.example.com", http.MethodPost, ""},
		{"static http DELETE", &Config{HTTPSRedirect: true, StaticSite: true}, "/w4-845", "put-static.example.com", http.MethodDelete, ""},
		{"static onward PUT", &Config{HTTPSRedirect: true, StaticSite: true, RedirectHosts: pair}, "https://put-pair.example.com/w4-845", "", http.MethodPut, "accept-encoding"},
		{"static onward POST", &Config{HTTPSRedirect: true, StaticSite: true, RedirectHosts: pair}, "https://put-pair.example.com/w4-845", "", http.MethodPost, ""},
		{"web http PUT", &Config{HTTPSRedirect: true}, "/w4-845", "put-web.example.com", http.MethodPut, ""},
		{"web onward PUT", &Config{HTTPSRedirect: true, RedirectHosts: pair}, "https://put-pair.example.com/w4-845", "", http.MethodPut, ""},
	} {
		for _, body := range []string{"", "a=1"} {
			r := httptest.NewRequest(tc.method, tc.target, strings.NewReader(body))
			if tc.host != "" {
				r.Host = tc.host
			}
			rec, passed := serveRedirectWith(t, tc.config, r)
			h := rec.Header()
			if passed || rec.Code != http.StatusTemporaryRedirect || h.Get("Vary") != tc.vary || h.Get("Cf-Cache-Status") != "DYNAMIC" {
				t.Errorf("%s (body %q): passed %v, %d %v; want 307 DYNAMIC with Vary %q", tc.name, body, passed, rec.Code, h, tc.vary)
			}
		}
	}
}

// w8-routine/m997: Render's edge reads a request's body before its
// redirect, so a client that waits to send it (Expect: 100-continue) reads
// "100 Continue" first and the 307 once the body is sent, on a connection
// it keeps. A request without a body is redirected at once.
func TestHTTPSRedirectReadsTheBodyFirst(t *testing.T) {
	h, err := New(context.Background(), http.NotFoundHandler(), &Config{HTTPSRedirect: true}, "https")
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	conn, err := net.Dial("tcp", srv.Listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	br := bufio.NewReader(conn)
	_, _ = io.WriteString(conn, "POST /p?q=1 HTTP/1.1\r\nHost: probe.onbex.co\r\nContent-Length: 3\r\nExpect: 100-continue\r\n\r\n")
	if line, err := br.ReadString('\n'); err != nil || line != "HTTP/1.1 100 Continue\r\n" {
		t.Fatalf("first: %q %v, want 100 Continue before the body is sent", line, err)
	}
	if line, _ := br.ReadString('\n'); line != "\r\n" {
		t.Fatalf("100 Continue carries %q, want no header", line)
	}
	_ = conn.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if _, err := br.Peek(1); err == nil {
		t.Fatal("the redirect came before the body was sent")
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = io.WriteString(conn, "abc")
	res, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
	if err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusTemporaryRedirect || res.Header.Get("Location") != "https://probe.onbex.co/p?q=1" || res.Close {
		t.Errorf("after the body: %d %q, want the 307 on a kept connection", res.StatusCode, res.Header)
	}
	_, _ = io.WriteString(conn, "GET / HTTP/1.1\r\nHost: probe.onbex.co\r\n\r\n")
	if res, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet}); err != nil || res.StatusCode != http.StatusMovedPermanently {
		t.Errorf("a GET next on the connection: %v %v, want the 301 at once", res, err)
	}
}

// w8-routine/525: Render's edge holds an HTTPS request until its body has
// arrived, writing "100 Continue" at once to a client that waits for it,
// and the app gets the body with its Content-Length, a chunked one too, and
// no Expect (captured 2026-12-26). A body past what the edge holds, or one
// that finds no room left, passes on as it arrives, chunked as it was sent.
func TestHTTPSHoldsTheBody(t *testing.T) {
	big := strings.Repeat("b", maxHeldBody+1)
	for _, tc := range []struct {
		name        string
		head        string
		first, rest string
		// cont: 100 Continue comes before the body; held: the app reads
		// the request only once the rest is sent; full: no room is left.
		cont, held, full bool
		// length, chunked and n: what the app reads.
		length  int64
		chunked bool
		n       int
	}{
		{name: "waiting for 100 Continue", head: "Content-Length: 3\r\nExpect: 100-continue\r\n",
			first: "ab", rest: "c", cont: true, held: true, length: 3, n: 3},
		{name: "a declared body", head: "Content-Length: 3\r\n", first: "ab", rest: "c", held: true, length: 3, n: 3},
		{name: "a chunked body", head: "Transfer-Encoding: chunked\r\nExpect: 100-continue\r\n",
			first: "3\r\nabc\r\n", rest: "0\r\n\r\n", cont: true, held: true, length: 3, n: 3},
		{name: "an empty chunked body", head: "Transfer-Encoding: chunked\r\n", first: "0\r\n", rest: "\r\n", held: true},
		{name: "no body", head: "Expect: 100-continue\r\n"},
		// Past what memory holds, the rest waits on disk (w37/m1148).
		{name: "a body past memory", head: "Transfer-Encoding: chunked\r\n",
			first: strconv.FormatInt(int64(len(big)), 16) + "\r\n" + big + "\r\n", rest: "0\r\n\r\n",
			held: true, length: int64(len(big)), n: len(big)},
		{name: "no room left", head: "Transfer-Encoding: chunked\r\n", first: "3\r\nabc\r\n", rest: "0\r\n\r\n",
			full: true, length: -1, chunked: true, n: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			holdLimit.dir = t.TempDir()
			defer func() { holdLimit.dir = holdDir }()
			if tc.full {
				// Another workspace holds both rooms whole.
				holdMemory.take("other", holdMemory.limit, 1)
				holdDisk.take("other", holdDisk.limit, 1)
				defer holdMemory.give("other", holdMemory.limit)
				defer holdDisk.give("other", holdDisk.limit)
			}
			called := make(chan struct{}, 1)
			got := make(chan string, 1)
			stamp := make(chan int64, 1)
			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				called <- struct{}{}
				start, _ := strconv.ParseInt(r.Header.Get("X-Request-Start"), 10, 64)
				stamp <- start
				b, err := io.ReadAll(r.Body)
				got <- fmt.Sprintf("%d %v %q %d %v", r.ContentLength, r.TransferEncoding, r.Header.Get("Expect"), len(b), err)
				_, _ = io.WriteString(w, "app")
			})
			h, err := New(context.Background(), next, &Config{HTTPSRedirect: true}, "https")
			if err != nil {
				t.Fatal(err)
			}
			srv := httptest.NewServer(h)
			defer srv.Close()
			conn, err := net.Dial("tcp", srv.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
			br := bufio.NewReader(conn)
			_, _ = io.WriteString(conn, "POST /p HTTP/1.1\r\nHost: probe.onbex.co\r\nX-Forwarded-Proto: https\r\n"+tc.head+"\r\n")
			if tc.cont {
				if line, err := br.ReadString('\n'); err != nil || line != "HTTP/1.1 100 Continue\r\n" {
					t.Fatalf("%q %v, want 100 Continue before the body is sent", line, err)
				}
				if line, _ := br.ReadString('\n'); line != "\r\n" {
					t.Fatalf("100 Continue carries %q, want no header", line)
				}
			}
			_, _ = io.WriteString(conn, tc.first)
			select {
			case <-called:
				if tc.held {
					t.Fatal("the app read the request before its body was sent")
				}
			case <-time.After(300 * time.Millisecond):
				if !tc.held {
					t.Fatal("the app did not read the request until its body was sent")
				}
			}
			restAt := time.Now().UnixMicro()
			_, _ = io.WriteString(conn, tc.rest)
			res, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
			if err != nil {
				t.Fatal(err)
			}
			_ = res.Body.Close()
			te := "[]"
			if tc.chunked {
				te = "[chunked]"
			}
			seen := <-got
			// Render's proxy stamps a held request once its body has come.
			if start := <-stamp; tc.held && start < restAt {
				t.Errorf("X-Request-Start %d names a moment before the body's end was sent (%d)", start, restAt)
			}
			if want := fmt.Sprintf("%d %s \"\" %d <nil>", tc.length, te, tc.n); res.StatusCode != http.StatusOK || seen != want {
				t.Errorf("%d, the app read %q; want %q", res.StatusCode, seen, want)
			}
			memory, disk := int64(0), int64(0)
			if tc.full {
				memory, disk = holdMemory.limit, holdDisk.limit
			}
			if m, d := holdMemory.held(), holdDisk.held(); m != memory || d != disk {
				t.Errorf("%d and %d bytes of room taken once the request was answered, want %d and %d", m, d, memory, disk)
			}
		})
	}
}
