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
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// forgedForwarded is every forwarded header a caller can send once the
// entrypoints trust them (w8/402), in both spellings.
func forgedForwarded() http.Header {
	return http.Header{
		"Forwarded":                        {"for=203.0.113.7;host=proxy.example;proto=http"},
		"X-Forwarded-For":                  {"203.0.113.7"},
		"X-Forwarded-Proto":                {"gopher"},
		"X-Forwarded-Host":                 {"evil.example"},
		"X-Forwarded-Port":                 {"1"},
		"X-Forwarded-Server":               {"traefik-pod"},
		"X-Real-Ip":                        {"203.0.113.8"},
		"X-Forwarded-Uri":                  {"/admin"},
		"X-Forwarded-Method":               {"DELETE"},
		"X-Forwarded-Prefix":               {"/forged"},
		"X-Forwarded-Tls-Client-Cert":      {"forged"},
		"X-Forwarded-Tls-Client-Cert-Info": {"forged"},
		"X_forwarded_for":                  {"203.0.113.9"},
		"X_forwarded_proto":                {"https"},
		"X_forwarded_host":                 {"evil.example"},
		"X_real_ip":                        {"203.0.113.10"},
		"X_forwarded_server":               {"forged"},
	}
}

// w8/402: Forwarded passes as the caller sent it, as on Render, and so does
// X-Forwarded-For (Traefik's proxy then appends the client). Every other
// forwarded header reaches the app as Traefik set it for an untrusted caller,
// whatever the caller sent.
func TestForwardedHeaders(t *testing.T) {
	websocket := http.Header{"Connection": {"keep-alive, Upgrade"}, "Upgrade": {"websocket"}}
	for _, tc := range []struct {
		name, url, host, peer string
		header                http.Header
		want                  map[string]string // "" = absent
	}{
		{"forged over HTTPS", "https://web.onbex.co/", "", "198.51.100.20:51234", forgedForwarded(), map[string]string{
			"Forwarded":       "for=203.0.113.7;host=proxy.example;proto=http",
			"X-Forwarded-For": "203.0.113.7", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "web.onbex.co",
			"X-Forwarded-Port": "443", "X-Forwarded-Server": "traefik-pod", "X-Real-Ip": "198.51.100.20",
			"X-Forwarded-Uri": "", "X-Forwarded-Method": "", "X-Forwarded-Prefix": "",
			"X-Forwarded-Tls-Client-Cert": "", "X-Forwarded-Tls-Client-Cert-Info": "",
			"X_forwarded_for": "", "X_forwarded_proto": "", "X_forwarded_host": "", "X_real_ip": "", "X_forwarded_server": "",
		}},
		{"forged over plain HTTP", "http://web.onbex.co/", "", "198.51.100.20:51234", forgedForwarded(), map[string]string{
			"X-Forwarded-For": "203.0.113.7", "X-Forwarded-Proto": "http", "X-Forwarded-Port": "80", "X-Real-Ip": "198.51.100.20",
		}},
		{"none sent", "https://web.onbex.co/", "", "198.51.100.20:51234", http.Header{}, map[string]string{
			"Forwarded": "", "X-Forwarded-For": "", "X-Forwarded-Proto": "https", "X-Forwarded-Host": "web.onbex.co",
			"X-Forwarded-Port": "443", "X-Real-Ip": "198.51.100.20",
		}},
		{"a Host with a port", "https://web.onbex.co:8443/", "", "198.51.100.20:51234", forgedForwarded(), map[string]string{
			"X-Forwarded-Host": "web.onbex.co:8443", "X-Forwarded-Port": "8443",
		}},
		{"a WebSocket upgrade over HTTPS", "https://web.onbex.co/", "", "198.51.100.20:51234", websocket.Clone(), map[string]string{
			"X-Forwarded-Proto": "https", "X-Forwarded-Port": "443",
		}},
		{"a WebSocket upgrade over plain HTTP", "http://web.onbex.co/", "", "198.51.100.20:51234", websocket.Clone(), map[string]string{
			"X-Forwarded-Proto": "http", "X-Forwarded-Port": "80",
		}},
		{"an IPv6 peer with a zone", "https://web.onbex.co/", "", "[fe80::1%eth0]:443", forgedForwarded(), map[string]string{
			"X-Real-Ip": "fe80::1", "True-Client-Ip": "fe80::1", "Cf-Connecting-Ip": "fe80::1",
		}},
		{"an unparseable peer", "https://web.onbex.co/", "", "@unix", forgedForwarded(), map[string]string{
			"X-Real-Ip": "", "X-Forwarded-For": "203.0.113.7",
		}},
		{"no Host", "https://web.onbex.co/", "-", "198.51.100.20:51234", forgedForwarded(), map[string]string{
			"X-Forwarded-Host": "",
		}},
	} {
		var seen http.Header
		next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = r.Header })
		h, err := New(context.Background(), next, CreateConfig(), "client-ip-headers")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, tc.url, nil)
		r.RemoteAddr = tc.peer
		if tc.host == "-" {
			r.Host = ""
		}
		r.Header = tc.header
		h.ServeHTTP(httptest.NewRecorder(), r)
		for name, want := range tc.want {
			got := strings.Join(seen[name], ",")
			if got != want || want != "" && len(seen[name]) != 1 {
				t.Errorf("%s: %s = %q, want exactly %q", tc.name, name, seen[name], want)
			}
		}
	}
}

// Of each header the edge sets, removes or reads, an app gets the hyphenated
// spelling alone, whoever the peer is: no other punctuation stands for a "-".
// Every other header reaches the app as its caller spelled it.
func TestReservedHeadersHaveOneSpelling(t *testing.T) {
	reserved := []string{
		"True-Client-IP", "X-Client-IP", "Rndr-Id", "X-Request-Start", "X-Bex-Edge-Refusal", "X-Bex-Connecting-Ip-Claim", submitKeyHeader,
		"CF-Connecting-IP", "CF-Connecting-IPv6", "CF-IPCountry", "CF-Ray", "CF-Visitor", "CF-Worker", "CDN-Loop",
		"X-Real-IP", "X-Forwarded-For", "X-Forwarded-Proto", "X-Forwarded-Host", "X-Forwarded-Port", "X-Forwarded-Server",
		"X-Forwarded-Uri", "X-Forwarded-Method", "X-Forwarded-Prefix", "X-Forwarded-Tls-Client-Cert", "X-Forwarded-Tls-Client-Cert-Info",
		noAcceptEncodingHeader, edgeHTTP2Header,
	}
	own := []string{"X.Custom.App", "X_Custom_App", "X!Custom!App", "X-Amz-Meta-A_b.c", "X.Forwarded.Protocol", "CF.Custom"}
	for _, tc := range []struct {
		name, peer string
		header     http.Header
		want       map[string]string
	}{
		{"an ordinary client", "198.51.100.20:1", http.Header{}, map[string]string{
			"True-Client-Ip": "198.51.100.20", "Cf-Connecting-Ip": "198.51.100.20", "Cf-Ipcountry": "XX", "Cdn-Loop": "cloudflare; loops=1",
			"X-Real-Ip": "198.51.100.20", "X-Forwarded-Proto": "https", "X-Forwarded-For": "",
		}},
		{"a Cloudflare edge", "172.70.1.2:443", http.Header{"Cf-Connecting-Ip": {"203.0.113.66"}, "Cf-Ipcountry": {"DE"}, "Cdn-Loop": {"cloudflare; loops=1"}, "X-Forwarded-For": {"203.0.113.66"}}, map[string]string{
			"True-Client-Ip": "203.0.113.66", "Cf-Connecting-Ip": "203.0.113.66", "Cf-Ipcountry": "DE", "Cdn-Loop": "cloudflare; loops=1",
			"X-Real-Ip": "172.70.1.2", "X-Forwarded-Proto": "https", "X-Forwarded-For": "203.0.113.66",
		}},
	} {
		header := tc.header
		for _, name := range reserved {
			for _, c := range []string{"_", ".", "!", "~"} {
				header[strings.ReplaceAll(name, "-", c)] = []string{"caller"}
			}
			header[strings.ToLower(strings.Replace(name, "-", ".", 1))] = []string{"caller"}
		}
		for _, name := range own {
			header[name] = []string{"caller"}
		}
		seen := throughSanitizer(t, func(next http.Handler) http.Handler { return next }, tc.peer, header)
		for _, name := range own {
			if got := seen[name]; len(got) != 1 || got[0] != "caller" {
				t.Errorf("%s: the app read %s %q, want its caller's", tc.name, name, got)
			}
			delete(seen, name)
		}
		for name, values := range seen {
			if len(values) != 1 || values[0] == "caller" {
				t.Errorf("%s: the app read %s %q, want the edge's alone", tc.name, name, values)
			}
		}
		for name, want := range tc.want {
			if got := strings.Join(seen[name], ","); got != want {
				t.Errorf("%s: the app read %s %q, want %q", tc.name, name, got, want)
			}
		}
	}
}

// The same holds for each byte net/http takes in a field's name, which a ":"
// ends.
func TestReservedHeadersHaveOneSpellingOnTheWire(t *testing.T) {
	var seen []string
	h, err := New(context.Background(), http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		for name := range r.Header {
			if lower := strings.ToLower(name); strings.Contains(lower, "forwarded") && strings.HasSuffix(lower, "proto") {
				seen = append(seen, name)
			}
		}
		w.WriteHeader(http.StatusNoContent)
	}), CreateConfig(), "client-ip-headers")
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(h)
	defer server.Close()
	passed := ""
	for c := 0; c < 256; c++ {
		if c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == ':' {
			continue
		}
		seen = nil
		conn, err := net.Dial("tcp", server.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		sep := string([]byte{byte(c)})
		_, _ = fmt.Fprintf(conn, "GET / HTTP/1.1\r\nHost: web.onbex.co\r\nConnection: close\r\nX%sForwarded%sProto: caller\r\n\r\n", sep, sep)
		answer, _ := io.ReadAll(conn)
		_ = conn.Close()
		if !strings.HasPrefix(string(answer), "HTTP/1.1 204 ") {
			continue
		}
		passed += sep
		if len(seen) != 1 || seen[0] != "X-Forwarded-Proto" {
			t.Errorf("with %q for its \"-\", the app read %q, want X-Forwarded-Proto alone", sep, seen)
		}
	}
	if want := "!#$%&'*+-.^_`|~"; passed != want {
		t.Errorf("net/http took %q in a field's name, want %q", passed, want)
	}
}
