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
		{"the edge's http overrides the TLS state", "https://probe.onbex.co/x", "", "http", "https://probe.onbex.co/x"},
		{"http drops port 80", "/x?q=1", "probe.onbex.co:80", "", "https://probe.onbex.co/x?q=1"},
		{"http drops port 0080", "/x", "probe.onbex.co:0080", "", "https://probe.onbex.co/x"},
		{"http keeps port 443", "/x", "Probe.onbex.co:443", "", "https://probe.onbex.co:443/x"},
		{"http keeps another port", "/x", "probe.onbex.co:8080", "", "https://probe.onbex.co:8080/x"},
		{"https on port 80 passes through", "https://probe.onbex.co/x", "probe.onbex.co:80", "", ""},
		{"https on another port passes through", "https://probe.onbex.co:8443/x", "", "", ""},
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

// w8-routine/573: an app reads its host in lower case and with the port the
// client named, but for HTTPS's own, as on Render (captured 2026-12-30), and
// X-Forwarded-Host says the same.
func TestHTTPSRedirectPassesTheHostAsRendersEdgeDoes(t *testing.T) {
	for host, want := range map[string]string{
		"probe.onbex.co":         "probe.onbex.co",
		"Probe.OnBex.co":         "probe.onbex.co",
		"probe.onbex.co:443":     "probe.onbex.co",
		"Probe.onbex.co:000443":  "probe.onbex.co",
		"probe.onbex.co:80":      "probe.onbex.co:80",
		"probe.onbex.co:0080":    "probe.onbex.co:0080",
		"Probe.onbex.co:8080":    "probe.onbex.co:8080",
		"probe.onbex.co:":        "probe.onbex.co", // an absolute-form target's
		"[2001:DB8::1]:443":      "[2001:db8::1]",
		"[2001:db8::1]:8443":     "[2001:db8::1]:8443",
		"probe.onbex.co:4430":    "probe.onbex.co:4430",
		"www.probe.onbex.co:443": "www.probe.onbex.co",
	} {
		var got []string
		h, err := New(context.Background(), http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			got = append(r.Header.Values("X-Forwarded-Host"), r.Host)
		}), &Config{HTTPSRedirect: true}, "https")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "https://probe.onbex.co/x", nil)
		r.Host = host
		r.Header.Set("X-Forwarded-Host", host)
		h.ServeHTTP(httptest.NewRecorder(), r)
		if len(got) != 2 || got[0] != want || got[1] != want {
			t.Errorf("%s: the app reads %q; want %q in both", host, got, want)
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
// HTTP/1.0 one carries the mark (w8-routine/532), one to an Upgrade too
// (w8-routine/576).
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
		{"an upgrade passed on over HTTP/1.0", http.MethodGet, "https://probe.onbex.co/x", &Config{HTTPSRedirect: true}, "HTTP/1.0 upgrade", "keep-alive"},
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

// w8-routine/539: a static site's GET and HEAD redirect read BYPASS with no
// Age every time, a path's first and its next, with a query or none, in any
// case of host, as Render's static sites read on 2026-12-27: Render's CDN
// stores none. Each answer varies by encoding and carries no rndr-id.
func TestStaticSiteRedirectReadsBYPASSEveryTime(t *testing.T) {
	config := &Config{HTTPSRedirect: true, StaticSite: true}
	for i, tc := range []struct {
		method, target, host string
	}{
		{http.MethodGet, "/w8-routine-539/a%20b", "redirect.onbex.co"},
		{http.MethodGet, "/w8-routine-539/a%20b", "redirect.onbex.co"},
		{http.MethodHead, "/w8-routine-539/a%20b", "Redirect.onbex.co:80"},
		{http.MethodHead, "/w8-routine-539/a%20b", "redirect.onbex.co"},
		{http.MethodGet, "/w8-routine-539/a%20b?q=1", "redirect.onbex.co"},
		{http.MethodGet, "/w8-routine-539/a%20b?q=1", "redirect.onbex.co"},
		{http.MethodGet, "/", "redirect.onbex.co"},
		{http.MethodGet, "/", "redirect.onbex.co"},
	} {
		r := httptest.NewRequest(tc.method, tc.target, nil)
		r.Host = tc.host
		rec, passed := serveRedirectWith(t, config, r)
		h := rec.Header()
		if passed || rec.Code != http.StatusMovedPermanently || h.Get("Location") != "https://redirect.onbex.co"+tc.target ||
			h.Get("Cf-Cache-Status") != "BYPASS" || len(h.Values("Age")) != 0 ||
			h.Get("Vary") != "accept-encoding" || h.Get("Cf-Ray") != "0123456789abcdef-FRA" || len(h.Values("Rndr-Id")) != 0 {
			t.Errorf("#%d %s %s%s: passed %v, %d %v; want 301 to the same URL reading BYPASS, no Age, Vary accept-encoding, the ray and no Rndr-Id",
				i, tc.method, tc.host, tc.target, passed, rec.Code, h)
		}
	}
}

// w8-routine/556: a static site's 301 names its body's Content-Length to the
// first HEAD of a path the edge has redirected neither a GET nor a HEAD of,
// and none after either, whatever the query and the spelling of the host, as
// Render's static sites read on 2026-12-29. The HTTP-to-HTTPS hop and a
// pair's hop on to its canonical host remember apart, and another method's 307
// leaves no mark. A web service's and the unknown host's name none.
func TestStaticSiteRedirectNamesItsLengthToAPathsFirstHead(t *testing.T) {
	staticRedirects = newRedirectMarks()
	site := &Config{HTTPSRedirect: true, StaticSite: true, RedirectHosts: map[string]string{"www.len.example.com": "len.example.com"}}
	const http80, https = "http://len.example.com", "https://www.len.example.com"
	length := func(location string) string { // Go's http.Redirect body, HTML-escaped
		r := httptest.NewRequest(http.MethodGet, location, nil)
		rec := httptest.NewRecorder()
		http.Redirect(rec, r, location, http.StatusMovedPermanently)
		return strconv.Itoa(rec.Body.Len())
	}
	for i, tc := range []struct {
		config         *Config
		method, target string
		want           string // the location whose body the answer's length is; "" for none
	}{
		{site, http.MethodHead, http80 + "/a", "https://len.example.com/a"},
		{site, http.MethodHead, http80 + "/a", ""},
		{site, http.MethodHead, http80 + "/a?q=1", ""},
		{site, http.MethodHead, "http://LEN.example.com:80/a", ""},
		{site, http.MethodGet, http80 + "/b", ""},
		{site, http.MethodHead, http80 + "/b", ""},
		{site, http.MethodHead, http80 + "/c?a=1&b='<2>'", "https://len.example.com/c?a=1&b='<2>'"},
		{site, http.MethodHead, http80 + "/c", ""},
		{site, http.MethodPost, http80 + "/d", ""},
		{site, http.MethodPut, http80 + "/d", ""},
		{site, http.MethodHead, http80 + "/d", "https://len.example.com/d"},
		{site, http.MethodHead, http80 + "/e%2Ff", "https://len.example.com/e%2Ff"},
		{site, http.MethodHead, http80 + "/e/f", "https://len.example.com/e/f"},
		{site, http.MethodHead, "http://other.example.com/a", "https://other.example.com/a"},
		{site, http.MethodHead, "http://www.len.example.com/a", "https://www.len.example.com/a"},
		{site, http.MethodHead, https + "/a", "https://len.example.com/a"},
		{site, http.MethodHead, https + "/a", ""},
		{site, http.MethodGet, https + "/g", ""},
		{site, http.MethodHead, https + "/g", ""},
		{site, http.MethodHead, http80 + "/g", "https://len.example.com/g"},
		{&Config{HTTPSRedirect: true}, http.MethodHead, http80 + "/web", ""},
		{&Config{HTTPSRedirect: true, PlatformFallback: true}, http.MethodHead, http80 + "/none", ""},
	} {
		rec, passed := serveRedirectWith(t, tc.config, httptest.NewRequest(tc.method, tc.target, nil))
		want := tc.want
		if want != "" {
			want = length(want)
		}
		if got := rec.Header().Get("Content-Length"); passed || rec.Code/100 != 3 || got != want || tc.method == http.MethodHead && rec.Body.Len() != 0 {
			t.Errorf("#%d %s %s: passed %v, %d with Content-Length %q and %d bytes; want a redirect with %q",
				i, tc.method, tc.target, passed, rec.Code, got, rec.Body.Len(), want)
		}
	}
}

// w8-routine/556: a path is remembered for a turn at least after it was last
// asked for, and forgotten after two, and the other pods are told of it once a
// turn. The marks are bounded: a flood of new paths forgets the oldest, never
// the newest.
func TestRedirectMarksForgetTheOldest(t *testing.T) {
	m := newRedirectMarks()
	at := time.Date(2026, 12, 29, 13, 0, 0, 0, time.UTC)
	for i, tc := range []struct {
		after        time.Duration // since the path was last asked for
		marked, tell bool
	}{
		{0, false, true},
		{time.Second, true, false},
		{redirectMarkTurn - 2*time.Second, true, false},
		{redirectMarkTurn - time.Second, true, true},
		{redirectMarkTurn, true, true},
		{2 * redirectMarkTurn, false, true},
		{100 * redirectMarkTurn, false, true},
	} {
		at = at.Add(tc.after)
		if marked, tell := m.mark(7, at); marked != tc.marked || tell != tc.tell {
			t.Errorf("#%d, %v after the last: marked %v, tell %v; want %v, %v", i, tc.after, marked, tell, tc.marked, tc.tell)
		}
	}

	marked := func(key uint64) bool {
		was, _ := m.mark(key, at)
		return was
	}
	const kept, idle, a, b = 1, 2, 1 << 20, 1 << 21
	flood := func(first uint64, n int) {
		for i := 0; i < n; i++ { // Yaegi v0.16.1 has no range over an int
			m.mark(first+uint64(i), at)
		}
		if len(m.newer) > maxRedirectMarks || len(m.older) > maxRedirectMarks {
			t.Fatalf("%d and %d paths marked, want at most %d in each set", len(m.newer), len(m.older), maxRedirectMarks)
		}
	}
	marked(kept)
	marked(idle)
	flood(a, maxRedirectMarks)
	if !marked(kept) {
		t.Error("a path was forgotten before as many new ones came as a set holds")
	}
	flood(b, maxRedirectMarks)
	if !marked(kept) || !marked(b+maxRedirectMarks-1) {
		t.Error("a path asked for again, or the newest, was forgotten")
	}
	if marked(idle) {
		t.Error("the oldest path was never forgotten")
	}
}

// w8-routine/556: a path one edge pod redirects is marked on the others within
// a moment, so a client's next HEAD names no length at whichever pod it
// reaches. A pod takes no mark from an address that is not one of theirs, or
// of another size, and one that is alone opens no port.
func TestRedirectMarksReachTheOtherPods(t *testing.T) {
	// Two pods, and a stranger, on ports of their own.
	free := func() string {
		c, err := net.ListenPacket("udp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = c.Close() }()
		return c.LocalAddr().String()
	}
	addrs := []string{free(), free()}
	pod := func(listen string, listed ...string) *markPeers {
		p := &markPeers{marks: newRedirectMarks(), listen: listen, lookup: func() ([]string, error) { return listed, nil }}
		p.refresh()
		return p
	}
	one, two := pod(addrs[0], addrs...), pod(addrs[1], addrs...)
	defer func() { _ = one.conn.Close(); _ = two.conn.Close() }()
	marked := func(p *markPeers, key uint64) bool {
		p.marks.mu.Lock()
		defer p.marks.mu.Unlock()
		return p.marks.newer[key]
	}

	stranger, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stranger.Close() }()
	_, _ = stranger.WriteTo([]byte{0, 0, 0, 0, 0, 0, 0, 1}, two.peers[addrs[1]])
	_, _ = one.conn.WriteTo([]byte{0, 0, 0, 0, 0, 0, 0, 2, 0}, two.peers[addrs[1]])
	_, _ = one.conn.WriteTo([]byte{3}, two.peers[addrs[1]])
	one.send(4)
	for i := 0; i < 500 && !marked(two, 4); i++ {
		time.Sleep(10 * time.Millisecond)
	}
	if !marked(two, 4) {
		t.Fatal("a mark never reached the other pod")
	}
	for key := uint64(0); key < 4; key++ { // sent before it, so read before it
		if marked(two, key) {
			t.Errorf("mark %d was taken from a stranger, or from a datagram that is no mark", key)
		}
	}

	alone := pod(free(), addrs[0])
	alone.send(5)
	if alone.conn != nil {
		t.Error("a pod that is alone opened a port")
	}
	one.lookup = func() ([]string, error) { return nil, io.EOF }
	one.refresh()
	if len(one.peers) != 2 {
		t.Error("a lookup that failed dropped the peers")
	}
}

// w8-routine/577: over HTTPS a host with a dot at its end reads the unknown
// host's 404, on every kind of route and on a pair's redirecting half, whatever
// its port, and plain HTTP the redirect to the same name (captured 2026-12-30
// on go-httpbin.onrender.com, wc3v.onrender.com and a custom domain). A static
// site's reads BYPASS and varies by encoding to a GET or a HEAD, and varies to
// a PUT. An Upgrade's never varies, and reads its fields in the spelling of
// Render's proxy (w8-routine/581).
func TestHTTPSAnswersAHostWithADotAsNoServer(t *testing.T) {
	const varies, after = "Connection Vary x-content-type-options", "cf-cache-status Vary Server"
	const upgraded = "Connection X-Content-Type-Options X-Render-Routing cf-cache-status Server"
	pair := map[string]string{"probe.onbex.co": "other.onbex.co"}
	for _, tc := range []struct {
		name, method, status, vary, order string
		config                            *Config
	}{
		{"a web service", http.MethodGet, "DYNAMIC", "", varies, &Config{HTTPSRedirect: true}},
		{"a web service", http.MethodPost, "DYNAMIC", "", after, &Config{HTTPSRedirect: true, Workspace: "tea-x"}},
		{"a pair's redirecting half", http.MethodGet, "DYNAMIC", "", varies, &Config{HTTPSRedirect: true, RedirectHosts: pair}},
		{"the unknown host", http.MethodGet, "DYNAMIC", "", varies, &Config{HTTPSRedirect: true, PlatformFallback: true}},
		{"a static site", http.MethodGet, "BYPASS", "accept-encoding", varies, &Config{HTTPSRedirect: true, StaticSite: true}},
		{"a static site", http.MethodHead, "BYPASS", "accept-encoding", after, &Config{HTTPSRedirect: true, StaticSite: true}},
		{"a static site", http.MethodPut, "DYNAMIC", "accept-encoding", after, &Config{HTTPSRedirect: true, StaticSite: true}},
		{"a static site", http.MethodPost, "DYNAMIC", "", after, &Config{HTTPSRedirect: true, StaticSite: true}},
	} {
		for _, host := range []string{"probe.onbex.co.", "Probe.onbex.co.:443", "probe.onbex.co.:8080"} {
			r := httptest.NewRequest(tc.method, "https://probe.onbex.co/a.js", strings.NewReader("abc"))
			r.Host = host
			asked := r.Clone(r.Context())
			asked.Header.Set("Upgrade", "websocket")
			rec, passed := serveRedirectWith(t, tc.config, asked)
			if h := rec.Header(); passed || rec.Code != http.StatusNotFound || h.Get("Cf-Cache-Status") != tc.status || h["Vary"] != nil ||
				!strings.Contains(strings.Join(h[edgeOrderKey], " "), upgraded) {
				t.Errorf("%s, %s to %s with an Upgrade: passed %v, %d %v; want the unknown host's 404 with status %s, no Vary and %s", tc.name, tc.method, host, passed, rec.Code, h, tc.status, upgraded)
			}
			r.Body = io.NopCloser(strings.NewReader("abc"))
			rec, passed = serveRedirectWith(t, tc.config, r)
			h := rec.Header()
			if passed || rec.Code != http.StatusNotFound || rec.Body.String() != "Not Found\n" || h.Get("Content-Length") != "10" ||
				h.Get("Content-Type") != "text/plain; charset=utf-8" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("X-Render-Routing") != "no-server" ||
				h.Get("Cf-Cache-Status") != tc.status || h.Get("Vary") != tc.vary || h.Get("Cf-Ray") == "" || h.Get("Rndr-Id") != "" ||
				h.Get("Connection") != "keep-alive" || !strings.Contains(strings.Join(h[edgeOrderKey], " "), tc.order) {
				t.Errorf("%s, %s to %s: passed %v, %d %v %q; want the unknown host's 404 with status %s and Vary %q", tc.name, tc.method, host, passed, rec.Code, h, rec.Body, tc.status, tc.vary)
			}
			if rest, _ := io.ReadAll(r.Body); len(rest) != 0 || r.Header.Get(edgeRefusalHeader) != "1" {
				t.Errorf("%s, %s to %s: %d bytes of the body unread, and %s %q; want none and 1", tc.name, tc.method, host, len(rest), edgeRefusalHeader, r.Header.Get(edgeRefusalHeader))
			}
		}
		r := httptest.NewRequest(http.MethodGet, "/a.js", nil)
		r.Host = "Probe.onbex.co."
		if rec, passed := serveRedirectWith(t, tc.config, r); passed || rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "https://probe.onbex.co./a.js" {
			t.Errorf("%s, plain HTTP: passed %v, %d to %q; want 301 to the same name", tc.name, passed, rec.Code, rec.Header().Get("Location"))
		}
	}
	r := httptest.NewRequest(http.MethodGet, "https://probe.onbex.co/a.js", nil)
	r.Host, r.ProtoMajor = "probe.onbex.co.", 2
	if rec, _ := serveRedirectWith(t, &Config{HTTPSRedirect: true, StaticSite: true}, r); !strings.Contains(strings.Join(rec.Header()[edgeOrderKey], " "), after) || rec.Header().Get("Connection") != "" {
		t.Errorf("over HTTP/2: %v; want Vary after cf-cache-status and no Connection", rec.Header())
	}
}

// w8-routine/581: plain HTTP for a host with a dot ahead, which Traefik's rule
// for *.onbex.co takes, reads error 1003 as an address does, whatever its port
// and the method (captured 2026-12-30 on .onrender.com).
func TestPlainHTTPRefusesAHostWithADotAhead(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodHead, http.MethodPost} {
		for _, host := range []string{".onbex.co", ".Onbex.co:8080"} {
			r := httptest.NewRequest(method, "/a.js", nil)
			r.Host = host
			rec, passed := serveRedirectWith(t, &Config{HTTPSRedirect: true, PlatformFallback: true}, r)
			h := rec.Header()
			if passed || rec.Code != http.StatusForbidden || rec.Body.String() != "error code: 1003\n" || h.Get("Content-Length") != "17" ||
				h.Get("Content-Type") != "text/plain; charset=UTF-8" || h.Get("X-Frame-Options") != "SAMEORIGIN" || h.Get("Location") != "" ||
				h.Get("Cf-Cache-Status") != "" || h.Get("Cf-Ray") == "" || h.Get("Rndr-Id") != "" || h.Get("Connection") != "keep-alive" ||
				r.Header.Get(edgeRefusalHeader) != "1" {
				t.Errorf("%s of Host %s: passed %v, %d %v %q; want error 1003", method, host, passed, rec.Code, h, rec.Body)
			}
		}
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
// site's redirect status (BYPASS + vary: accept-encoding, w8-routine/539) and
// drops Rndr-Id, while a platform-suspended web service's redirect stays DYNAMIC.
func TestDropRndrIDKeepsHTTPRedirectSemantics(t *testing.T) {
	staticCfg := &Config{HTTPSRedirect: true, StaticSite: true, DropRndrID: true}
	for i, tc := range []struct {
		method, target, status string
		wantVary               bool
	}{
		{http.MethodGet, "/w4-755/page", "BYPASS", true},
		{http.MethodHead, "/w4-755/page", "BYPASS", true},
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
// byte for byte and the host in lower case. The first hop keeps a port other
// than 80, and the second drops any (captured 2026-12-30). Each reads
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
		{"https on another port", http.MethodGet, "https://www.example.com:8443/x", "", "", 301, "https://example.com/x"},
		{"https on port 80", http.MethodGet, "https://www.example.com/x", "www.example.com:80", "", 301, "https://example.com/x"},
		{"http on another port", http.MethodGet, "/x", "www.example.com:8080", "", 301, "https://www.example.com:8080/x"},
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

// w4/m966: a static site's redirecting half reads what Render's CDN reports
// for it: its 301 on to the canonical host reads BYPASS, never stored, with
// or without a query (captured 2026-12-11), and so does its plain-HTTP 301,
// like any static-site redirect (w8-routine/539). Both vary by encoding and
// carry no Age; a 307 reads DYNAMIC.
func TestStaticSiteRedirectHostsNeverStoreEitherHop(t *testing.T) {
	config := &Config{HTTPSRedirect: true, StaticSite: true, RedirectHosts: map[string]string{"static-pair.example.com": "www.static-pair.example.com"}}
	for i, tc := range []struct {
		method, target, host, location, status, age, vary string
	}{
		{http.MethodGet, "https://static-pair.example.com/w4-m966", "", "https://www.static-pair.example.com/w4-m966", "BYPASS", "", "accept-encoding"},
		{http.MethodHead, "https://static-pair.example.com/w4-m966", "", "https://www.static-pair.example.com/w4-m966", "BYPASS", "", "accept-encoding"},
		{http.MethodGet, "https://static-pair.example.com/w4-m966?q=1", "", "https://www.static-pair.example.com/w4-m966?q=1", "BYPASS", "", "accept-encoding"},
		{http.MethodPost, "https://static-pair.example.com/w4-m966", "", "https://www.static-pair.example.com/w4-m966", "DYNAMIC", "", ""},
		{http.MethodGet, "/w4-m966", "static-pair.example.com", "https://static-pair.example.com/w4-m966", "BYPASS", "", "accept-encoding"},
		{http.MethodGet, "/w4-m966", "static-pair.example.com", "https://static-pair.example.com/w4-m966", "BYPASS", "", "accept-encoding"},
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

// w8-routine/580: a static site's redirect of a request with an Upgrade does not
// vary by encoding, and names its length to every HEAD, as Render's CDN reads no
// such request (captured 2026-12-30 on vue.onrender.com and wc3v.onrender.com).
func TestStaticSiteRedirectToAnUpgrade(t *testing.T) {
	staticRedirects = newRedirectMarks()
	config := &Config{HTTPSRedirect: true, StaticSite: true}
	for i, tc := range []struct {
		method, upgrade string
		status, vary    string
		length          bool
	}{
		{http.MethodGet, "websocket", "BYPASS", "", false},
		{http.MethodHead, "foo", "BYPASS", "", true},
		{http.MethodHead, "", "BYPASS", "accept-encoding", true}, // the first the CDN reads
		{http.MethodHead, "", "BYPASS", "accept-encoding", false},
		{http.MethodHead, "foo", "BYPASS", "", true},
		{http.MethodPut, "foo", "DYNAMIC", "", false},
		{http.MethodPut, "", "DYNAMIC", "accept-encoding", false},
	} {
		r := httptest.NewRequest(tc.method, "http://upgrade.example.com/a", nil)
		if tc.upgrade != "" {
			r.Header.Set("Connection", "Upgrade")
			r.Header.Set("Upgrade", tc.upgrade)
		}
		rec, passed := serveRedirectWith(t, config, r)
		h := rec.Header()
		if passed || rec.Code/100 != 3 || h.Get("Cf-Cache-Status") != tc.status || h.Get("Vary") != tc.vary || (h.Get("Content-Length") != "") != tc.length {
			t.Errorf("#%d %s, Upgrade %q: passed %v, %d %v; want a redirect reading %s with Vary %q, its length named %v",
				i, tc.method, tc.upgrade, passed, rec.Code, h, tc.status, tc.vary, tc.length)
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
