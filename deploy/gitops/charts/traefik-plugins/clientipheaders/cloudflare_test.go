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
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The tests install their own country tables, so no instance downloads one.
func init() { countries.once.Do(func() {}) }

// edgeResult is what one request through the entrypoint's sanitizer did: the
// headers the app received (nil when it was not reached), the response, and
// the request's headers after the sanitizer, which the access log records.
type edgeResult struct {
	app, logged http.Header
	resp        *httptest.ResponseRecorder
}

func throughEdge(t *testing.T, config *Config, url, peer string, header http.Header) edgeResult {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, url, nil)
	r.RemoteAddr = peer
	r.Header = header
	return serveEdge(t, config, r)
}

// serveEdge sends r through the entrypoint's sanitizer and then the route's
// instances, in order, to the app.
func serveEdge(t *testing.T, config *Config, r *http.Request, route ...*Config) edgeResult {
	t.Helper()
	var res edgeResult
	var next http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		res.app = r.Header.Clone()
		_, _ = io.WriteString(w, "app")
	})
	for i := len(route) - 1; i >= 0; i-- {
		h, err := New(context.Background(), next, route[i], "route")
		if err != nil {
			t.Fatal(err)
		}
		next = h
	}
	h, err := New(context.Background(), next, config, "client-ip-headers")
	if err != nil {
		t.Fatal(err)
	}
	res.resp = httptest.NewRecorder()
	// Traefik's entrypoint pre-sets a nil Content-Type to stop net/http's
	// sniffing (contenttype.DisableAutoDetection).
	res.resp.Header()["Content-Type"] = nil
	h.ServeHTTP(res.resp, r)
	res.logged = r.Header
	return res
}

func only(t *testing.T, h http.Header, name, want string) {
	t.Helper()
	if got := h.Values(name); len(got) != 1 || got[0] != want {
		t.Errorf("%s = %q, want exactly %q", name, got, want)
	}
}

var rayShape = regexp.MustCompile(`^([0-9a-f]{16})-([A-Z]{3})$`)

// w4/m687: a request from a non-Cloudflare peer reaches the app with the
// Cloudflare headers a Render app receives (docs/render-artifacts/
// edge-headers.md), whatever the caller sent, and the answer carries the
// request's cf-ray.
func TestCloudflareHeadersFromAnOrdinaryPeer(t *testing.T) {
	table, err := parseCountries(strings.NewReader(fixtureCountries))
	if err != nil {
		t.Fatal(err)
	}
	setCountries(table)
	setTorExits(map[string]bool{"46.4.0.9": true})
	t.Cleanup(func() { setCountries(nil); setTorExits(nil) })
	forgedCloudflare := http.Header{
		"Cf-Ipcountry": {"KP"}, "Cf-Ray": {"0000000000000000-AAA"}, "Cf-Visitor": {`{"scheme":"http"}`},
		"Cf-Connecting-Ipv6": {"2001:db8::9"}, "Cf-Worker": {"forged.example"},
	}
	for _, tc := range []struct {
		name, url, peer, colo string
		header                http.Header
		client, country       string
		scheme                string
	}{
		{"HTTPS from Germany, forged values", "https://web.onbex.co/", "46.4.0.1:51234", "", forgedCloudflare, "46.4.0.1", "DE", "https"},
		{"plain HTTP from the US", "http://web.onbex.co/", "8.8.8.8:51234", "", http.Header{}, "8.8.8.8", "US", "http"},
		{"IPv6 from Japan", "https://web.onbex.co/", "[2001:200::1]:443", "", http.Header{}, "2001:200::1", "JP", "https"},
		{"a v4-mapped peer", "https://web.onbex.co/", "[::ffff:46.4.0.1]:443", "", http.Header{}, "46.4.0.1", "DE", "https"},
		{"an unallocated address", "https://web.onbex.co/", "198.51.100.20:1", "", http.Header{}, "198.51.100.20", "XX", "https"},
		{"a Tor exit in Germany", "https://web.onbex.co/", "46.4.0.9:1", "", http.Header{"Cf-Ipcountry": {"KP"}}, "46.4.0.9", "T1", "https"},
		{"another colo", "https://web.onbex.co/", "46.4.0.1:1", "HEL", http.Header{}, "46.4.0.1", "DE", "https"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			config := CreateConfig()
			if tc.colo != "" {
				config.Colo = tc.colo
			}
			res := throughEdge(t, config, tc.url, tc.peer, tc.header)
			if res.app == nil {
				t.Fatalf("the request never reached the app: %d %q", res.resp.Code, res.resp.Body.String())
			}
			only(t, res.app, "CF-Connecting-IP", tc.client)
			only(t, res.app, "True-Client-IP", tc.client)
			only(t, res.app, "CF-IPCountry", tc.country)
			only(t, res.app, "CF-Visitor", `{"scheme":"`+tc.scheme+`"}`)
			only(t, res.app, "CDN-Loop", "cloudflare; loops=1")
			for _, name := range []string{"Cf-Connecting-Ipv6", "Cf-Worker"} {
				if v, ok := res.app[name]; ok {
					t.Errorf("%s = %q reached the app", name, v)
				}
			}
			ray := res.app.Get("CF-Ray")
			m := rayShape.FindStringSubmatch(ray)
			wantColo := tc.colo
			if wantColo == "" {
				wantColo = defaultColo
			}
			if len(res.app.Values("CF-Ray")) != 1 || m == nil || m[2] != wantColo {
				t.Fatalf("CF-Ray = %q, want one 16-hex-%s ray", res.app.Values("CF-Ray"), wantColo)
			}
			if id := strings.ReplaceAll(res.app.Get("Rndr-Id"), "-", ""); id != m[1] {
				t.Errorf("CF-Ray %q and Rndr-Id %q are not one value", ray, res.app.Get("Rndr-Id"))
			}
			only(t, res.resp.Header(), "Cf-Ray", ray)
		})
	}
}

// Each request mints its own ray.
func TestCloudflareRayIsPerRequest(t *testing.T) {
	a := throughEdge(t, CreateConfig(), "https://web.onbex.co/", "198.51.100.20:1", http.Header{})
	b := throughEdge(t, CreateConfig(), "https://web.onbex.co/", "198.51.100.20:1", http.Header{})
	if a.app.Get("CF-Ray") == b.app.Get("CF-Ray") {
		t.Errorf("two requests shared CF-Ray %q", a.app.Get("CF-Ray"))
	}
}

// A tenant custom domain behind its own Cloudflare proxy keeps Cloudflare's
// values, as before w4/m687, and its answer carries Cloudflare's ray.
func TestCloudflarePeerKeepsItsHeaders(t *testing.T) {
	setCountries(nil)
	res := throughEdge(t, CreateConfig(), "https://custom.example/", "172.70.1.2:443", http.Header{
		"Cf-Connecting-Ip": {"46.4.0.1"}, "Cf-Ipcountry": {"DE"}, "Cf-Ray": {"8f00aa11bb22cc33-FRA"},
		"Cf-Visitor": {`{"scheme":"https"}`}, "Cdn-Loop": {"cloudflare; loops=1"},
	})
	if res.app == nil {
		t.Fatalf("a Cloudflare peer was refused: %d", res.resp.Code)
	}
	only(t, res.app, "CF-Connecting-IP", "46.4.0.1")
	only(t, res.app, "True-Client-IP", "46.4.0.1")
	only(t, res.app, "CF-IPCountry", "DE")
	only(t, res.app, "CF-Ray", "8f00aa11bb22cc33-FRA")
	only(t, res.app, "CF-Visitor", `{"scheme":"https"}`)
	only(t, res.app, "CDN-Loop", "cloudflare; loops=1")
	only(t, res.resp.Header(), "Cf-Ray", "8f00aa11bb22cc33-FRA")
	if res.resp.Code != http.StatusOK || res.resp.Header().Get("Rndr-Id") == "" {
		t.Errorf("answer %d with Rndr-Id %q, want the app's 200 with the edge's Rndr-Id", res.resp.Code, res.resp.Header().Get("Rndr-Id"))
	}
}

// Cloudflare keeps a caller's CDN-Loop and adds itself, as captured from
// httpbin.onrender.com on 2026-11-27, and refuses a count past 16.
func TestCDNLoop(t *testing.T) {
	for _, tc := range []struct {
		sent    []string
		want    string
		refused bool
	}{
		{nil, "cloudflare; loops=1", false},
		{[]string{"forged"}, "forged, cloudflare; loops=1", false},
		{[]string{"cloudflare; loops=1"}, "cloudflare; loops=2", false},
		{[]string{"cloudflare"}, "cloudflare; loops=1", false},
		{[]string{"foo, cloudflare; loops=3"}, "foo, cloudflare; loops=4", false},
		{[]string{"Cloudflare; loops=2"}, "Cloudflare; loops=3", false},
		{[]string{"cloudflare;loops=2;x=y"}, "cloudflare; loops=3; x=y", false},
		{[]string{"cloudflare; x=y"}, "cloudflare; x=y; loops=1", false},
		{[]string{"cloudflare; loops=abc"}, "cloudflare; loops=1", false},
		{[]string{"cloudflare; loops=2, cloudflare; loops=5"}, "cloudflare; loops=3, cloudflare; loops=6", false},
		{[]string{"foo;loops=2"}, "foo; loops=2, cloudflare; loops=1", false},
		{[]string{"a", "b"}, "a, b, cloudflare; loops=1", false},
		{[]string{"cloudflare; loops=15"}, "cloudflare; loops=16", false},
		{[]string{"cloudflare; loops=16"}, "", true},
		{[]string{"foo, cloudflare; loops=99"}, "", true},
	} {
		res := throughEdge(t, CreateConfig(), "https://web.onbex.co/", "198.51.100.20:1", http.Header{"Cdn-Loop": tc.sent})
		switch {
		case tc.refused && (res.app != nil || res.resp.Code != http.StatusForbidden):
			t.Errorf("CDN-Loop %q: answer %d, want the 403 refusal", tc.sent, res.resp.Code)
		case !tc.refused && res.app == nil:
			t.Errorf("CDN-Loop %q: refused, want %q", tc.sent, tc.want)
		case !tc.refused:
			if got := res.app.Values("CDN-Loop"); len(got) != 1 || got[0] != tc.want {
				t.Errorf("CDN-Loop %q reached the app as %q, want %q", tc.sent, got, tc.want)
			}
		}
	}
}

// w4/m687 t004: Render's edge refuses a caller's own CF-Connecting-IP from
// outside Cloudflare, but bex's replaces it with the peer, because tenants'
// reverse proxies on bex forward Cloudflare's header to other bex services.
// A Cloudflare peer's own passes.
func TestForgedConnectingIPIsReplaced(t *testing.T) {
	for _, tc := range []struct {
		name, url, peer string
		header          http.Header
		want            string
	}{
		{"an address", "https://web.onbex.co/", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": {"203.0.113.9"}}, "198.51.100.20"},
		{"not an address", "https://web.onbex.co/", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": {"hello"}}, "198.51.100.20"},
		{"plain HTTP", "http://web.onbex.co/", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": {"203.0.113.9"}}, "198.51.100.20"},
		{"an IPv6 peer", "https://web.onbex.co/", "[2001:db8::20]:1", http.Header{"Cf-Connecting-Ip": {"203.0.113.9"}}, "2001:db8::20"},
		{"the underscore spelling", "https://web.onbex.co/", "198.51.100.20:1", http.Header{"Cf_connecting_ip": {"203.0.113.9"}}, "198.51.100.20"},
		{"an unparseable peer", "https://web.onbex.co/", "@unix", http.Header{"Cf-Connecting-Ip": {"203.0.113.9"}}, ""},
		{"a Cloudflare peer", "https://web.onbex.co/", "104.16.0.1:1", http.Header{"Cf-Connecting-Ip": {"203.0.113.9"}}, "203.0.113.9"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := throughEdge(t, CreateConfig(), tc.url, tc.peer, tc.header)
			if res.app == nil {
				t.Fatalf("refused with %d %q, want the app reached", res.resp.Code, res.resp.Body.String())
			}
			if got := res.app.Values("CF-Connecting-IP"); tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0] != tc.want) {
				t.Errorf("CF-Connecting-IP = %q, want %q", got, tc.want)
			}
			if v, ok := res.app["Cf_connecting_ip"]; ok {
				t.Errorf("Cf_connecting_ip = %q reached the app", v)
			}
		})
	}
}

// w4/m687/t004: the access log tells a CF-Connecting-IP that Render's edge
// refuses from one it serves, by the request's first CDN-Loop line (captured
// 2027-01-01 from httpbin.onrender.com), and records nothing on any other
// request. No app or answer carries the mark, and a caller's is dropped.
func TestACallersConnectingIPIsRecorded(t *testing.T) {
	ip := []string{"203.0.113.9"}
	for _, tc := range []struct {
		name, peer string
		header     http.Header
		want       string
	}{
		{"alone", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": ip}, "refuse"},
		{"not an address", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": {"hello"}}, "refuse"},
		{"with an empty CDN-Loop", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": ip, "Cdn-Loop": {""}}, "refuse"},
		{"with an empty CDN-Loop line first", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": ip, "Cdn-Loop": {"", "forged"}}, "refuse"},
		{"with the underscore spelling of CDN-Loop", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": ip, "Cdn_loop": {"forged"}}, "refuse"},
		{"with the edge's CDN-Loop", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": ip, "Cdn-Loop": {"cloudflare; loops=1"}}, "pass"},
		{"with any CDN-Loop", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": ip, "Cdn-Loop": {"forged", ""}}, "pass"},
		{"from Cloudflare", "104.16.0.1:1", http.Header{"Cf-Connecting-Ip": ip}, ""},
		{"empty", "198.51.100.20:1", http.Header{"Cf-Connecting-Ip": {""}}, ""},
		{"the underscore spelling", "198.51.100.20:1", http.Header{"Cf_connecting_ip": ip}, ""},
		{"absent", "198.51.100.20:1", http.Header{"Cdn-Loop": {"cloudflare; loops=1"}}, ""},
		{"a caller's mark", "198.51.100.20:1", http.Header{connectingIPClaimHeader: {"pass"}, "X_bex_connecting_ip_claim": {"pass"}}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := throughEdge(t, CreateConfig(), "https://web.onbex.co/", tc.peer, tc.header)
			if got := res.logged.Get(connectingIPClaimHeader); got != tc.want {
				t.Errorf("the access log's %s = %q, want %q", connectingIPClaimHeader, got, tc.want)
			}
			if res.app == nil {
				t.Fatalf("refused with %d, want the app reached", res.resp.Code)
			}
			for _, name := range []string{connectingIPClaimHeader, "X_bex_connecting_ip_claim"} {
				if len(res.app[name]) != 0 || len(res.resp.Header()[name]) != 0 {
					t.Errorf("%s reached the app (%q) or the answer (%q)", name, res.app[name], res.resp.Header()[name])
				}
			}
			if v, ok := res.logged["X_bex_connecting_ip_claim"]; ok {
				t.Errorf("the access log keeps the caller's mark %q", v)
			}
		})
	}
}

// A refusal (a CDN-Loop past 16) is Render's 403 byte for byte (captured
// 2026-11-27) and never reaches the app.
func TestRefusalIsRendersAnswer(t *testing.T) {
	res := throughEdge(t, CreateConfig(), "https://web.onbex.co/", "198.51.100.20:1", http.Header{"Cdn-Loop": {"cloudflare; loops=16"}})
	if res.app != nil {
		t.Fatal("a refused request reached the app")
	}
	resp := res.resp
	if resp.Code != http.StatusForbidden || resp.Body.String() != "error code: 1000\n" {
		t.Errorf("answer %d %q, want 403 %q", resp.Code, resp.Body.String(), "error code: 1000\n")
	}
	for name, want := range map[string]string{
		"Content-Type":    "text/plain; charset=UTF-8",
		"Content-Length":  "17",
		"Cache-Control":   "private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0",
		"Expires":         "Thu, 01 Jan 1970 00:00:01 GMT",
		"Referrer-Policy": "same-origin",
		"X-Frame-Options": "SAMEORIGIN",
	} {
		only(t, resp.Header(), name, want)
	}
	// Cloudflare refuses before Render's edge sees the request: no Rndr-Id
	// on the answer, and the access log's line is marked for the shipper to
	// drop, as Render's request log never lists it. The answer's cf-ray
	// still names the id the edge minted.
	if v, ok := resp.Header()["Rndr-Id"]; ok {
		t.Errorf("the refusal carries Rndr-Id %q", v)
	}
	m := rayShape.FindStringSubmatch(resp.Header().Get("Cf-Ray"))
	if m == nil || strings.ReplaceAll(res.logged.Get("Rndr-Id"), "-", "") != m[1] {
		t.Errorf("cf-ray %q does not name the logged Rndr-Id %q", resp.Header().Get("Cf-Ray"), res.logged.Get("Rndr-Id"))
	}
	wantMarkedRefusal(t, "a loop", res)
}

// wantMarkedRefusal fails t unless the request the access log records
// carries the edge's refusal marker, by which the shipper drops its line
// (w8-routine/509), and the answer does not.
func wantMarkedRefusal(t *testing.T, label string, res edgeResult) {
	t.Helper()
	if got := res.logged.Values(edgeRefusalHeader); len(got) != 1 || got[0] != "1" {
		t.Errorf("%s: the access log's %s is %q, want exactly \"1\"", label, edgeRefusalHeader, got)
	}
	if v, ok := res.resp.Header()[edgeRefusalHeader]; ok {
		t.Errorf("%s: the answer carries %s %q", label, edgeRefusalHeader, v)
	}
}

// w8-routine/509: only the edge's own refusals are marked. A caller's marker,
// in either spelling, reaches neither the app nor the access log, and a
// request the edge passes on, or redirects, is never marked, so its line
// stays in the service's request log.
func TestOnlyTheEdgesOwnRefusalsAreMarked(t *testing.T) {
	forged := http.Header{edgeRefusalHeader: {"1"}, "X_bex_edge_refusal": {"1"}}
	for _, tc := range []struct {
		name, target string
		route        []*Config
		code         int
	}{
		{"passed on", "https://web.onbex.co/", nil, http.StatusOK},
		{"a plain-HTTP redirect", "http://web.onbex.co/", []*Config{{HTTPSRedirect: true}}, http.StatusMovedPermanently},
		{"the unknown host", "https://nope.onbex.co/", []*Config{{HTTPSRedirect: true, PlatformFallback: true}}, http.StatusOK},
		{"a static site", "https://site.onbex.co/", []*Config{{HTTPSRedirect: true, StaticSite: true}, {StaticSite: true}}, http.StatusOK},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.target, nil)
		r.RemoteAddr = "198.51.100.20:1"
		r.Header = forged.Clone()
		res := serveEdge(t, CreateConfig(), r, tc.route...)
		if res.resp.Code != tc.code {
			t.Errorf("%s: answer %d, want %d", tc.name, res.resp.Code, tc.code)
		}
		for name := range forged {
			if v, ok := res.logged[name]; ok {
				t.Errorf("%s: the access log keeps the caller's %s %q", tc.name, name, v)
			}
			if v, ok := res.app[name]; ok {
				t.Errorf("%s: the app received the caller's %s %q", tc.name, name, v)
			}
		}
	}
}

// w8-routine/488: Cloudflare answers a path that decodes to a NUL with its
// own 400 page on every Render host, a web service's, a static site's, the
// API's and the dashboard's, before the app and before a loop refusal
// (captured 2026-12-24 from wc3v.onrender.com, httpbin.onrender.com and
// api.render.com). A NUL in the query passes, and so does any other control
// character.
func TestNULPathIsCloudflaresBadRequest(t *testing.T) {
	const page = "<html>\r\n<head><title>400 Bad Request</title></head>\r\n<body>\r\n" +
		"<center><h1>400 Bad Request</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"
	if len(page) != 155 {
		t.Fatalf("the page is %d bytes, Render's is 155", len(page))
	}
	for _, tc := range []struct {
		url    string
		header http.Header
	}{
		{"https://web.onbex.co/a%00b", http.Header{}},
		{"https://site.onbex.co/x%00", http.Header{}},
		{"https://site.onbex.co/a/%00/b?x=1", http.Header{}},
		{"http://site.onbex.co/%00", http.Header{}},
		{"https://web.onbex.co/a%00b", http.Header{"Cdn-Loop": {"cloudflare; loops=16"}, "Rndr-Id": {"caller"}}},
	} {
		res := throughEdge(t, CreateConfig(), tc.url, "198.51.100.20:1", tc.header)
		if res.app != nil {
			t.Errorf("%s reached the app", tc.url)
			continue
		}
		if res.resp.Code != http.StatusBadRequest || res.resp.Body.String() != page {
			t.Errorf("%s: answer %d %q, want 400 with Cloudflare's page", tc.url, res.resp.Code, res.resp.Body.String())
		}
		for name, want := range map[string]string{
			"Content-Type":   "text/html",
			"Content-Length": "155",
			"Cf-Ray":         "-",
			"Connection":     "close",
		} {
			only(t, res.resp.Header(), name, want)
		}
		for _, name := range []string{"Rndr-Id", "Cache-Control", "Cf-Cache-Status"} {
			if v, ok := res.resp.Header()[name]; ok {
				t.Errorf("%s: the answer carries %s %q", tc.url, name, v)
			}
		}
		if id := res.logged.Get("Rndr-Id"); id == "" || id == "caller" {
			t.Errorf("%s: the logged Rndr-Id is %q, want the edge's", tc.url, id)
		}
		wantMarkedRefusal(t, tc.url, res)
	}
	for _, url := range []string{
		"https://site.onbex.co/a%01b",
		"https://site.onbex.co/llms.txt?q=%00",
		"https://site.onbex.co/a%2500b",
		"https://site.onbex.co/%c0%80",
	} {
		if res := throughEdge(t, CreateConfig(), url, "198.51.100.20:1", http.Header{}); res.app == nil || res.resp.Code != http.StatusOK {
			t.Errorf("%s: answer %d, want the app reached", url, res.resp.Code)
		}
	}
}

// Over HTTP/2 the same 400 leaves the connection open, as Cloudflare's does,
// and a HEAD gets the GET's head.
func TestNULPathOverHTTP2(t *testing.T) {
	h, err := New(context.Background(), http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("the request reached the app")
	}), CreateConfig(), "client-ip-headers")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodHead, "https://site.onbex.co/a%00b", nil)
	r.Proto, r.ProtoMajor, r.ProtoMinor = "HTTP/2.0", 2, 0
	r.RemoteAddr = "198.51.100.20:1"
	w := httptest.NewRecorder()
	w.Header()["Content-Type"] = nil
	h.ServeHTTP(w, r)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("answer %d, want 400", w.Code)
	}
	only(t, w.Header(), "Content-Length", "155")
	if v, ok := w.Header()["Connection"]; ok {
		t.Errorf("an HTTP/2 answer carries Connection %q", v)
	}
}

// edgeRequest is a request from an ordinary peer for target on host.
func edgeRequest(method, target, host string, proto int, header http.Header) *http.Request {
	r := httptest.NewRequest(method, target, nil)
	r.Host = host
	r.RemoteAddr = "198.51.100.20:1"
	if proto == 2 {
		r.Proto, r.ProtoMajor, r.ProtoMinor = "HTTP/2.0", 2, 0
	}
	r.Header = header
	return r
}

// frontPage is the 155-byte page Cloudflare's front answers with, for code.
func frontPage(code int) string {
	title := "400 Bad Request"
	if code == http.StatusMethodNotAllowed {
		title = "405 Not Allowed"
	}
	return "<html>\r\n<head><title>" + title + "</title></head>\r\n<body>\r\n" +
		"<center><h1>" + title + "</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"
}

// wantEdgeAnswer fails t unless res is code with body and exactly the
// headers in want, never reached the app, carries no Rndr-Id and is marked
// for the shipper. A cf-ray of "ray" must be the request's, and a header in
// want with an empty value must be absent.
func wantEdgeAnswer(t *testing.T, label string, res edgeResult, code int, body string, want map[string]string) {
	t.Helper()
	if res.app != nil {
		t.Errorf("%s reached the app", label)
		return
	}
	if res.resp.Code != code || res.resp.Body.String() != body {
		t.Errorf("%s: answer %d %q, want %d %q", label, res.resp.Code, res.resp.Body.String(), code, body)
	}
	for name, value := range want {
		got := res.resp.Header().Values(name)
		switch {
		case value == "" && len(got) != 0:
			t.Errorf("%s: the answer carries %s %q", label, name, got)
		case value == "ray":
			m := rayShape.FindStringSubmatch(res.resp.Header().Get(name))
			if len(got) != 1 || m == nil || strings.ReplaceAll(res.logged.Get("Rndr-Id"), "-", "") != m[1] {
				t.Errorf("%s: %s = %q, want the request's ray", label, name, got)
			}
		case value != "" && (len(got) != 1 || got[0] != value):
			t.Errorf("%s: %s = %q, want exactly %q", label, name, got, value)
		}
	}
	if v, ok := res.resp.Header()["Rndr-Id"]; ok {
		t.Errorf("%s: the answer carries Rndr-Id %q", label, v)
	}
	if id := res.logged.Get("Rndr-Id"); id == "" {
		t.Errorf("%s: the access log has no Rndr-Id", label)
	}
	wantMarkedRefusal(t, label, res)
}

// w8-routine/498: Cloudflare's front answers TRACE with its own 405 page,
// and a method it cannot read with its 400 page, on every Render host
// (captured 2026-12-24 from wc3v.onrender.com, create-react-app.onrender.com
// and httpbin.onrender.com), ahead of a loop's refusal. A NUL or a climb
// above the root in TRACE's path is the 400 first.
func TestCloudflaresFrontRefusesTRACEAndUnreadableMethods(t *testing.T) {
	for _, tc := range []struct {
		method, target string
		proto, code    int
	}{
		{"TRACE", "/", 1, http.StatusMethodNotAllowed},
		{"TRACE", "/", 2, http.StatusMethodNotAllowed},
		{"TRACE", "/a%00b", 1, http.StatusBadRequest},
		{"TRACE", "/../", 2, http.StatusBadRequest},
		{"get", "/", 1, http.StatusBadRequest},
		{"Get", "/", 2, http.StatusBadRequest},
		{"GET2", "/", 1, http.StatusBadRequest},
		{"*", "/", 1, http.StatusBadRequest},
		{"foo", "/..%2f", 1, http.StatusBadRequest},
	} {
		label := tc.method + " " + tc.target + " over HTTP/" + strconv.Itoa(tc.proto)
		res := serveEdge(t, CreateConfig(), edgeRequest(tc.method, tc.target, "site.onbex.co", tc.proto, http.Header{"Cdn-Loop": {"cloudflare; loops=16"}}))
		closed := "close"
		if tc.proto == 2 {
			closed = ""
		}
		wantEdgeAnswer(t, label, res, tc.code, frontPage(tc.code), map[string]string{
			"Content-Type": "text/html", "Content-Length": "155", "Cf-Ray": "-", "Connection": closed, "Cache-Control": "",
		})
	}
}

// w8-routine/498: past its front, Cloudflare answers PURGE with its 400 page
// and its refusals' cache headers, and any other method outside the IANA
// registry with an empty 405 its cache reads DYNAMIC, each with the request's
// ray; every registered method but CONNECT, TRACE and PRI reaches the app.
// Where more than one applies, the order is Render's: PURGE, then a loop's
// 403, then too many header fields, then the 405 (captured 2026-12-24).
func TestCloudflareRefusesMethodsItDoesNotPass(t *testing.T) {
	const noStore = "private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0"
	refusal := func(contentType string, length int) map[string]string {
		return map[string]string{
			"Content-Type": contentType, "Content-Length": strconv.Itoa(length), "Cf-Ray": "ray",
			"Cache-Control": noStore, "Expires": "Thu, 01 Jan 1970 00:00:01 GMT", "Referrer-Policy": "same-origin",
			"X-Frame-Options": "SAMEORIGIN", "Connection": "keep-alive",
		}
	}
	empty405 := map[string]string{"Content-Length": "0", "Cf-Cache-Status": "DYNAMIC", "Cf-Ray": "ray", "Content-Type": "", "Connection": "keep-alive"}
	loop := http.Header{"Cdn-Loop": {"cloudflare; loops=16"}}
	for _, tc := range []struct {
		method string
		header http.Header
		code   int
		body   string
		want   map[string]string
	}{
		{"PURGE", http.Header{}, http.StatusBadRequest, frontPage(http.StatusBadRequest), refusal("text/html; charset=UTF-8", 155)},
		{"PURGE", loop, http.StatusBadRequest, frontPage(http.StatusBadRequest), refusal("text/html; charset=UTF-8", 155)},
		{"PURGE", headerFields(300), http.StatusBadRequest, frontPage(http.StatusBadRequest), refusal("text/html; charset=UTF-8", 155)},
		{"FOO", http.Header{}, http.StatusMethodNotAllowed, "", empty405},
		{"TRACK", http.Header{}, http.StatusMethodNotAllowed, "", empty405},
		{"PRI", http.Header{}, http.StatusMethodNotAllowed, "", empty405},
		{"X_Y", http.Header{}, http.StatusMethodNotAllowed, "", empty405},
		{"M-SEARCH", http.Header{}, http.StatusMethodNotAllowed, "", empty405},
		{"FOO", loop, http.StatusForbidden, "error code: 1000\n", refusal("text/plain; charset=UTF-8", 17)},
		{"FOO", headerFields(300), http.StatusBadRequest, "", map[string]string{"Content-Length": "0", "Cache-Control": "private, no-store", "Cf-Ray": "ray", "Connection": "keep-alive"}},
	} {
		res := serveEdge(t, CreateConfig(), edgeRequest(tc.method, "/", "web.onbex.co", 1, tc.header))
		wantEdgeAnswer(t, tc.method, res, tc.code, tc.body, tc.want)
		// HTTP/2 has no Connection header (w8-routine/524).
		res = serveEdge(t, CreateConfig(), edgeRequest(tc.method, "/", "web.onbex.co", 2, tc.header))
		wantEdgeAnswer(t, tc.method+" over HTTP/2", res, tc.code, tc.body, map[string]string{"Connection": ""})
	}
	for method := range passedMethods {
		res := serveEdge(t, CreateConfig(), edgeRequest(method, "/", "web.onbex.co", 2, http.Header{}))
		if res.app == nil || res.resp.Code != http.StatusOK || res.resp.Header().Get("Rndr-Id") == "" {
			t.Errorf("%s: answer %d, want the app reached with a Rndr-Id", method, res.resp.Code)
		}
	}
}

// w8-routine/498: Cloudflare's front reads a path as decoded with its
// repeated slashes merged, and answers one whose ".." climbs above the root
// with its 400 page; a ".." at the end, or one that stays under the root,
// passes (captured 2026-12-24 from wc3v.onrender.com). On the edge Traefik
// has cleaned every target here but those behind an escaped slash
// (TestCloudflareHeadersOnTheDeployedTraefik); the sanitizer reads any.
func TestPathAboveTheRootIsCloudflaresBadRequest(t *testing.T) {
	for _, target := range []string{
		"/../", "/a/../../b", "/%2e%2e/", "/%2E%2E/", "/.%2e/", "/../a?x=1", "//../", "/a//../../",
		"/..%2f", "/..%2F", "/a/..%2F..%2Fb", "/a/%2e%2e/%2e%2e/", "/a/b/../../../c", "/a/./../../", "http://site.onbex.co/../",
	} {
		res := serveEdge(t, CreateConfig(), edgeRequest(http.MethodGet, target, "site.onbex.co", 1, http.Header{}))
		wantEdgeAnswer(t, target, res, http.StatusBadRequest, frontPage(http.StatusBadRequest), map[string]string{
			"Content-Type": "text/html", "Content-Length": "155", "Cf-Ray": "-", "Connection": "close",
		})
	}
	for _, target := range []string{
		"/a/../..", "/..", "/a/..", "/a/../b", "/a/./b", "/./", "/.../", "/?x=/../", "/..;/", "/a%2fb", "/a/..%2Fb", "http://site.onbex.co", "/",
	} {
		if res := serveEdge(t, CreateConfig(), edgeRequest(http.MethodGet, target, "site.onbex.co", 2, http.Header{})); res.app == nil {
			t.Errorf("%s: answer %d, want the app reached", target, res.resp.Code)
		}
	}
}

// headerFields is n distinct header fields; with Host, a request carries n+1.
func headerFields(n int) http.Header {
	h := http.Header{}
	for i := 0; i < n; i++ {
		h["X-H"+strconv.Itoa(i)] = []string{"v"}
	}
	return h
}

// withUpgrade adds what bex's Traefik build keeps of a WebSocket's Connection
// and Upgrade.
func withUpgrade(h http.Header) http.Header {
	h["Connection"], h["Upgrade"] = []string{"Upgrade"}, []string{"websocket"}
	return h
}

// w8-routine/498: Render's edge passes a web service 256 header fields, Host
// and each line of a repeated name counted, and answers 257 with an empty
// 400; a static site takes 255, and its 400 varies by encoding, ahead of the
// plain-HTTP redirect (captured 2026-12-24 from httpbin.onrender.com,
// wc3v.onrender.com and create-react-app.onrender.com). The fields Traefik's
// entrypoint adds are not the caller's, Connection does not count, and an
// Upgrade does (w8-routine/576).
func TestTooManyHeaderFieldsAreRefused(t *testing.T) {
	repeated := http.Header{"X-H": make([]string, 256)}
	withTraefiks := headerFields(255)
	for _, name := range traefikAdded {
		withTraefiks[name] = []string{"traefik"}
	}
	web := map[string]string{"Content-Length": "0", "Cache-Control": "private, no-store", "Cf-Ray": "ray", "Vary": "", "Content-Type": "", "Connection": "keep-alive"}
	static := map[string]string{"Content-Length": "0", "Cache-Control": "private, no-store", "Cf-Ray": "ray", "Vary": "accept-encoding", "Content-Type": "", "Connection": "keep-alive"}
	staticRedirect := &Config{HTTPSRedirect: true, StaticSite: true}
	webRedirect := &Config{HTTPSRedirect: true}
	marker := &Config{StaticSite: true}
	for _, tc := range []struct {
		name   string
		target string
		header http.Header
		route  []*Config
		chunk  bool
		want   map[string]string // nil: passed on
	}{
		{"256 to a web service", "https://web.onbex.co/", headerFields(255), nil, false, nil},
		{"256 and Traefik's own", "https://web.onbex.co/", withTraefiks, nil, false, nil},
		{"257 to a web service", "https://web.onbex.co/", headerFields(256), nil, false, web},
		{"a repeated name's 257 lines", "https://web.onbex.co/", repeated, nil, false, web},
		{"256, an Upgrade among them, and Connection", "https://web.onbex.co/", withUpgrade(headerFields(254)), nil, false, nil},
		{"257, an Upgrade among them", "https://web.onbex.co/", withUpgrade(headerFields(255)), nil, false, web},
		{"256 and Transfer-Encoding", "https://web.onbex.co/", headerFields(255), nil, true, web},
		{"256 to a web service over plain HTTP", "http://web.onbex.co/", headerFields(255), []*Config{webRedirect}, false, nil},
		{"255 to a static site", "https://site.onbex.co/", headerFields(254), []*Config{staticRedirect, marker}, false, nil},
		{"255 to a static site, an Upgrade among them, and Connection", "https://site.onbex.co/", withUpgrade(headerFields(253)), []*Config{staticRedirect, marker}, false, nil},
		{"256 to a static site", "https://site.onbex.co/", headerFields(255), []*Config{staticRedirect, marker}, false, static},
		{"256 to a static site, an Upgrade among them", "https://site.onbex.co/", withUpgrade(headerFields(254)), []*Config{staticRedirect, marker}, false, web},
		{"256 to a static site over plain HTTP", "http://site.onbex.co/", headerFields(255), []*Config{staticRedirect, marker}, false, static},
		{"256 to a static site with no redirect", "https://site.onbex.co/", headerFields(255), []*Config{marker}, false, static},
		{"257 to a static site", "https://site.onbex.co/", headerFields(256), []*Config{staticRedirect, marker}, false, web},
	} {
		r := httptest.NewRequest(http.MethodGet, tc.target, nil)
		r.RemoteAddr = "198.51.100.20:1"
		r.Header = tc.header
		if tc.chunk {
			r.TransferEncoding = []string{"chunked"}
		}
		res := serveEdge(t, CreateConfig(), r, tc.route...)
		if tc.want != nil {
			wantEdgeAnswer(t, tc.name, res, http.StatusBadRequest, "", tc.want)
			continue
		}
		if code := res.resp.Code; code != http.StatusOK && code != http.StatusMovedPermanently {
			t.Errorf("%s: answer %d, want it passed on", tc.name, code)
		}
	}
	// A loop's refusal comes first.
	header := headerFields(300)
	header["Cdn-Loop"] = []string{"cloudflare; loops=16"}
	if res := throughEdge(t, CreateConfig(), "https://web.onbex.co/", "198.51.100.20:1", header); res.resp.Code != http.StatusForbidden {
		t.Errorf("a loop with 301 fields: answer %d, want the loop's 403", res.resp.Code)
	}
}

// w8-routine/526: Render's hosts write the header of Cloudflare's own
// answers in an order of their own (captured 2026-12-26 from
// go-httpbin.onrender.com and vue.onrender.com): its front's pages lead with
// Server, PURGE's 400 lists X-Frame-Options ahead of its cache headers, the
// empty 400 to too many header fields Server ahead of Cache-Control, and the
// HTTP-to-HTTPS redirect Vary ahead of Location. A redirect's answer to a
// HEAD, and every one over HTTP/2, lists Vary after cf-cache-status, and a
// pair's hop on to its canonical host spells location in lower case
// (captured 2026-12-29, w8-routine/549). Each lists its fields under the key
// bex's Traefik build writes them in order from; error 1000, the 405 to a
// method Cloudflare does not pass and an app's answer read in the order the
// build gives an answer it passes on, and list none.
func TestCloudflaresOwnAnswersListTheirOrder(t *testing.T) {
	front := "Server Date Content-Type Content-Length Connection CF-RAY"
	purge := "Date Content-Type Content-Length Connection X-Frame-Options Cache-Control Expires Referrer-Policy Server CF-RAY"
	fields := "Date Content-Length Connection Server Cache-Control Vary CF-RAY"
	redirect := "Date Content-Type Content-Length Connection Vary Location cf-cache-status Server CF-RAY"
	headRedirect := "Date Content-Type Content-Length Connection Location cf-cache-status Vary Server CF-RAY"
	onward := "Date Content-Type Content-Length Connection Vary location cf-cache-status Server CF-RAY"
	lateVaryOnward := "Date Content-Type Content-Length Connection location cf-cache-status Vary Server CF-RAY"
	loop := http.Header{"Cdn-Loop": {"cloudflare; loops=16"}}
	staticSite := []*Config{{HTTPSRedirect: true, StaticSite: true}, {StaticSite: true}}
	pair := []*Config{{HTTPSRedirect: true, StaticSite: true, RedirectHosts: map[string]string{"www.example.com": "example.com"}}}
	for _, tc := range []struct {
		name  string
		r     *http.Request
		route []*Config
		want  string
	}{
		{"TRACE", edgeRequest("TRACE", "/", "web.onbex.co", 1, http.Header{}), nil, front},
		{"a NUL", edgeRequest(http.MethodGet, "/a%00b", "web.onbex.co", 1, http.Header{}), nil, front},
		{"PURGE", edgeRequest("PURGE", "/", "web.onbex.co", 1, http.Header{}), nil, purge},
		{"257 fields", edgeRequest(http.MethodGet, "/", "web.onbex.co", 1, headerFields(256)), nil, fields},
		{"256 fields to a static site", edgeRequest(http.MethodGet, "https://site.onbex.co/", "site.onbex.co", 1, headerFields(255)), staticSite, fields},
		{"a web service's redirect", edgeRequest(http.MethodGet, "http://web.onbex.co/", "web.onbex.co", 1, http.Header{}), []*Config{{HTTPSRedirect: true}}, redirect},
		{"a static site's redirect", edgeRequest(http.MethodGet, "http://site.onbex.co/", "site.onbex.co", 1, http.Header{}), staticSite, redirect},
		{"a static site's redirect to a HEAD", edgeRequest(http.MethodHead, "http://site.onbex.co/", "site.onbex.co", 1, http.Header{}), staticSite, headRedirect},
		{"a static site's redirect to a PUT", edgeRequest(http.MethodPut, "http://site.onbex.co/", "site.onbex.co", 1, http.Header{}), staticSite, redirect},
		{"a pair's redirect", edgeRequest(http.MethodGet, "https://www.example.com/", "www.example.com", 1, http.Header{}), pair, onward},
		{"a pair's redirect to a HEAD", edgeRequest(http.MethodHead, "https://www.example.com/", "www.example.com", 1, http.Header{}), pair, lateVaryOnward},
		{"a pair's redirect over HTTP/2", edgeRequest(http.MethodGet, "https://www.example.com/", "www.example.com", 2, http.Header{}), pair, lateVaryOnward},
		{"a pair's redirect over plain HTTP", edgeRequest(http.MethodGet, "http://www.example.com/", "www.example.com", 1, http.Header{}), pair, redirect},
		{"a POST's redirect", edgeRequest(http.MethodPost, "http://web.onbex.co/", "web.onbex.co", 1, http.Header{}), []*Config{{HTTPSRedirect: true}}, redirect},
		{"error 1000", edgeRequest(http.MethodGet, "/", "web.onbex.co", 1, loop), nil, ""},
		{"FOO", edgeRequest("FOO", "/", "web.onbex.co", 1, http.Header{}), nil, ""},
		{"an app's answer", edgeRequest(http.MethodGet, "https://web.onbex.co/", "web.onbex.co", 1, http.Header{}), []*Config{{HTTPSRedirect: true}}, ""},
	} {
		res := serveEdge(t, CreateConfig(), tc.r, tc.route...)
		if got := strings.Join(res.resp.Header()["Edge Order"], " "); got != tc.want {
			t.Errorf("%s: %d lists %q, want %q", tc.name, res.resp.Code, got, tc.want)
		}
	}
}

// orderBody is a request body that records each read of it in events.
type orderBody struct {
	r      io.Reader
	events *[]string
}

func (b *orderBody) Read(p []byte) (int, error) {
	*b.events = append(*b.events, "read")
	return b.r.Read(p)
}

func (b *orderBody) Close() error { return nil }

// orderWriter records, in events, the answer's WriteHeader.
type orderWriter struct {
	*httptest.ResponseRecorder
	events *[]string
}

func (w *orderWriter) WriteHeader(code int) {
	*w.events = append(*w.events, "answer")
	w.ResponseRecorder.WriteHeader(code)
}

// w8-routine/533: Render's edge answers error 1000, too many header fields
// and a method it does not pass only once the request's body has arrived,
// and PURGE's 400 at once, over HTTP/1.1 as over HTTP/1.0 (captured
// 2026-12-27 from httpbin.onrender.com and wc3v.onrender.com), and over
// HTTP/2 (captured 2026-12-29 from the same hosts, w8-routine/553). bex's
// Traefik build sends an answer the edge marks at once, and an HTTP/2 one
// whatever is left of the body, so the edge reads the body itself before
// the answers that wait for it.
func TestRefusalsThatWaitForTheBodyReadItFirst(t *testing.T) {
	loop := http.Header{"Cdn-Loop": {"cloudflare; loops=16"}}
	staticSite := []*Config{{HTTPSRedirect: true, StaticSite: true}, {StaticSite: true}}
	for _, tc := range []struct {
		name, method, target string
		header               http.Header
		route                []*Config
		proto, code          int
		reads                bool
	}{
		{"error 1000", http.MethodPost, "https://web.onbex.co/", loop, nil, 1, http.StatusForbidden, true},
		{"257 fields", http.MethodPost, "https://web.onbex.co/", headerFields(256), nil, 1, http.StatusBadRequest, true},
		{"FOO", "FOO", "https://web.onbex.co/", http.Header{}, nil, 1, http.StatusMethodNotAllowed, true},
		{"256 fields to a static site", http.MethodPost, "https://site.onbex.co/", headerFields(255), staticSite, 1, http.StatusBadRequest, true},
		{"PURGE", "PURGE", "https://web.onbex.co/", http.Header{}, nil, 1, http.StatusBadRequest, false},
		{"PURGE with a loop", "PURGE", "https://web.onbex.co/", loop, nil, 1, http.StatusBadRequest, false},
		{"TRACE", http.MethodTrace, "https://web.onbex.co/", http.Header{}, nil, 1, http.StatusMethodNotAllowed, false},
		{"error 1000", http.MethodPost, "https://web.onbex.co/", loop, nil, 2, http.StatusForbidden, true},
		{"257 fields", http.MethodPost, "https://web.onbex.co/", headerFields(256), nil, 2, http.StatusBadRequest, true},
		{"FOO", "FOO", "https://web.onbex.co/", http.Header{}, nil, 2, http.StatusMethodNotAllowed, true},
		{"256 fields to a static site", http.MethodPost, "https://site.onbex.co/", headerFields(255), staticSite, 2, http.StatusBadRequest, true},
		{"PURGE", "PURGE", "https://web.onbex.co/", http.Header{}, nil, 2, http.StatusBadRequest, false},
		{"TRACE", http.MethodTrace, "https://web.onbex.co/", http.Header{}, nil, 2, http.StatusMethodNotAllowed, false},
	} {
		label := tc.name + " over HTTP/" + strconv.Itoa(tc.proto)
		var events []string
		host := strings.TrimSuffix(strings.TrimPrefix(tc.target, "https://"), "/")
		r := edgeRequest(tc.method, tc.target, host, tc.proto, tc.header)
		r.Body = &orderBody{r: strings.NewReader("abc"), events: &events}
		if tc.proto == 2 {
			// The build gives an HTTP/2 request that asks for "100 Continue"
			// this function.
			r = r.WithContext(context.WithValue(r.Context(), noContinueKey, func() { events = append(events, "no-100") }))
		}
		var next http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			t.Errorf("%s reached the app", label)
		})
		for i := len(tc.route) - 1; i >= 0; i-- {
			h, err := New(context.Background(), next, tc.route[i], "route")
			if err != nil {
				t.Fatal(err)
			}
			next = h
		}
		h, err := New(context.Background(), next, CreateConfig(), "client-ip-headers")
		if err != nil {
			t.Fatal(err)
		}
		w := &orderWriter{ResponseRecorder: httptest.NewRecorder(), events: &events}
		h.ServeHTTP(w, r)
		got := strings.Join(events, " ")
		want := "answer"
		if tc.reads {
			want = "read read answer" // the body, then its end
			if tc.proto == 2 {
				want = "no-100 " + want // Render's edge writes none over HTTP/2
			}
		}
		if w.Code != tc.code || got != want {
			t.Errorf("%s: %d after %q, want %d after %q", label, w.Code, got, tc.code, want)
		}
	}
}

// w8-routine/545: Render's edge reads the whole body before port 80's
// redirect and the 405 to a method Cloudflare does not pass, 16 MiB and
// 128 MiB alike (captured 2026-12-27), where bex's edge read 8 MiB,
// answered and ended the connection. Each answer that waits for the body
// reads it to its end, and stops a byte past the largest body the hold
// passes on.
func TestAnswersThatWaitForTheBodyReadItToItsEnd(t *testing.T) {
	loop := http.Header{"Cdn-Loop": {"cloudflare; loops=16"}}
	staticSite := []*Config{{HTTPSRedirect: true, StaticSite: true}, {StaticSite: true}}
	rows := []struct {
		name, method, target string
		header               http.Header
		route                []*Config
		code                 int
	}{
		{"port 80's redirect", http.MethodPost, "http://web.onbex.co/x", http.Header{}, []*Config{{HTTPSRedirect: true}}, http.StatusTemporaryRedirect},
		{"FOO", "FOO", "https://web.onbex.co/", http.Header{}, nil, http.StatusMethodNotAllowed},
		{"error 1000", http.MethodPost, "https://web.onbex.co/", loop, nil, http.StatusForbidden},
		{"257 fields", http.MethodPost, "https://web.onbex.co/", headerFields(256), nil, http.StatusBadRequest},
		{"256 fields to a static site", http.MethodPost, "https://site.onbex.co/", headerFields(255), staticSite, http.StatusBadRequest},
	}
	for _, c := range []struct{ size, bound int64 }{
		{maxHeldBody + 1<<20, holdMaxBody}, // past what the hold keeps in memory
		{1 << 20, 1 << 20},                 // the most the hold passes on
		{1<<20 + 2, 1 << 20},               // past it
	} {
		size := c.size
		saved := holdLimit
		holdLimit.maxBody = c.bound
		for _, tc := range rows {
			label := tc.name + ", " + strconv.FormatInt(size, 10) + " bytes"
			u, _ := url.Parse(tc.target)
			r := edgeRequest(tc.method, tc.target, u.Host, 1, tc.header)
			body := &countedBody{left: size}
			// Two assignments: Yaegi v0.16.1 misreads them as one.
			r.Body = body
			r.ContentLength = size
			var next http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				t.Errorf("%s reached the app", label)
			})
			for i := len(tc.route) - 1; i >= 0; i-- {
				h, err := New(context.Background(), next, tc.route[i], "route")
				if err != nil {
					t.Fatal(err)
				}
				next = h
			}
			h, err := New(context.Background(), next, CreateConfig(), "client-ip-headers")
			if err != nil {
				t.Fatal(err)
			}
			w := &countedWriter{ResponseRecorder: httptest.NewRecorder(), body: body}
			h.ServeHTTP(w, r)
			// The whole body and its end, or a byte past the bound.
			read, ended := size, true
			if size > holdLimit.maxBody+1 {
				read, ended = holdLimit.maxBody+1, false
			}
			if w.Code != tc.code || w.read != read || w.ended != ended {
				t.Errorf("%s: %d after %d bytes, its end read %v; want %d after %d, %v", label, w.Code, w.read, w.ended, tc.code, read, ended)
			}
		}
		holdLimit = saved
	}
}

// countedBody is a request body of left bytes that counts what was read of
// it, and whether its end was.
type countedBody struct {
	left, read int64
	ended      bool
}

func (b *countedBody) Read(p []byte) (int, error) {
	if b.left == 0 {
		b.ended = true
		return 0, io.EOF
	}
	n := int64(len(p))
	if n > b.left {
		n = b.left
	}
	b.left -= n
	b.read += n
	return int(n), nil
}

func (b *countedBody) Close() error { return nil }

// countedWriter records how much of body had been read when the answer
// was written.
type countedWriter struct {
	*httptest.ResponseRecorder
	body  *countedBody
	read  int64
	ended bool
}

func (w *countedWriter) WriteHeader(code int) {
	w.read, w.ended = w.body.read, w.body.ended
	w.ResponseRecorder.WriteHeader(code)
}
