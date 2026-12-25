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

package controller

import (
	"bufio"
	"bytes"
	"crypto/tls"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestCloudflareHeadersOnTheDeployedTraefik is w4/m687's actual-proxy gate. On
// the deployed Traefik release, with the entrypoints configured as in
// production, an app receives the Cloudflare headers a Render app receives
// whatever the caller sent, every answer reads "server: cloudflare" with the
// request's cf-ray, a caller's own CF-Connecting-IP is replaced (bex's edge
// does not refuse it as Render's does, w4/m687 t004), and a CDN-Loop past 16
// gets Cloudflare's 403 "error code: 1000" without reaching the app, on HTTPS
// and plain HTTP alike, as a path holding a NUL gets its 400 page
// (w8-routine/488). Every HTTP/1.x answer reads HTTP/1.1 and names its
// connection, keep-alive or close, and an HTTP/1.0 connection closes, as on
// Render (w8-routine/508). TestCloudflareRefusalsOnTheDeployedTraefik covers
// the rest of Cloudflare's refusals. Opt-in: needs Docker.
func TestCloudflareHeadersOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to run the Cloudflare headers on the deployed Traefik release")
	}
	var reached atomic.Int32
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		reached.Add(1)
		rw.Header().Set("Server", "bex-probe")
		if req.URL.Path == "/app-closes" {
			rw.Header().Set("Connection", "close")
		}
		_ = json.NewEncoder(rw).Encode(req.Header)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "cloudflare", chain: []string{}, tls: true, readyPath: "/",
		middlewares: tenantEdgeMiddlewares(nil),
		dockerArgs:  dockerArgs, traefikArgs: traefikArgs,
	})
	transport := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}
	send := func(t *testing.T, url string, header http.Header) (*http.Response, []byte) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, url, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = "probe.onbex.co"
		req.Header = header
		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatal(err)
		}
		return resp, body
	}

	for _, tc := range []struct{ name, url, scheme string }{{"HTTPS", tlsBase, "https"}, {"plain HTTP", base, "http"}} {
		t.Run(tc.name, func(t *testing.T) {
			resp, body := send(t, tc.url+"/", http.Header{
				"Cf-Ipcountry": {"KP"}, "Cf-Ray": {"0000000000000000-AAA"}, "Cf-Visitor": {`{"scheme":"gopher"}`},
				"Cdn-Loop": {"forged"}, "Cf-Connecting-Ipv6": {"2001:db8::9"}, "Cf-Connecting-Ip": {"203.0.113.9"},
			})
			var seen http.Header
			if err := json.Unmarshal(body, &seen); err != nil {
				t.Fatalf("%d %q: %v", resp.StatusCode, body, err)
			}
			client := seen.Get("True-Client-Ip")
			ray := seen.Get("Cf-Ray")
			for name, ok := range map[string]bool{
				"Cf-Connecting-Ip":   client != "" && !strings.HasPrefix(client, "203.0.113.") && seen.Get("Cf-Connecting-Ip") == client,
				"Cf-Ipcountry":       len(seen.Values("Cf-Ipcountry")) == 1 && seen.Get("Cf-Ipcountry") != "KP" && len(seen.Get("Cf-Ipcountry")) == 2,
				"Cf-Ray":             len(seen.Values("Cf-Ray")) == 1 && cfRayShape.MatchString(ray),
				"Cf-Visitor":         seen.Get("Cf-Visitor") == `{"scheme":"`+tc.scheme+`"}`,
				"Cdn-Loop":           seen.Get("Cdn-Loop") == "forged, cloudflare; loops=1",
				"Cf-Connecting-Ipv6": len(seen.Values("Cf-Connecting-Ipv6")) == 0,
				"Rndr-Id":            strings.ReplaceAll(seen.Get("Rndr-Id"), "-", "")+"-FRA" == ray,
			} {
				if !ok {
					t.Errorf("app saw %s = %q, want the edge's", name, seen.Values(name))
				}
			}
			// The answer's server is the edge's over the app's, its cf-ray the request's.
			wantHeaders(t, resp.Header, map[string]string{"Server": "cloudflare", "Cf-Ray": ray})
		})
	}

	t.Run("the connection over HTTPS", func(t *testing.T) { wantEdgeConnection(t, tlsBase) })
	t.Run("the connection over plain HTTP", func(t *testing.T) { wantEdgeConnection(t, base) })

	before := reached.Load()
	for _, tc := range []struct{ name, url string }{{"HTTPS", tlsBase}, {"plain HTTP", base}} {
		t.Run("a CDN-Loop past 16 over "+tc.name, func(t *testing.T) {
			resp, body := send(t, tc.url+"/", http.Header{"Cdn-Loop": {"cloudflare; loops=16"}})
			if resp.StatusCode != http.StatusForbidden || string(body) != "error code: 1000\n" {
				t.Fatalf("answer %d %q, want 403 %q", resp.StatusCode, body, "error code: 1000\n")
			}
			wantHeaders(t, resp.Header, map[string]string{
				"Content-Type": "text/plain; charset=UTF-8", "Content-Length": "17", "Server": "cloudflare",
				"Cache-Control": "private, max-age=0, no-store, no-cache, must-revalidate, post-check=0, pre-check=0",
				"Expires":       "Thu, 01 Jan 1970 00:00:01 GMT", "Referrer-Policy": "same-origin", "X-Frame-Options": "SAMEORIGIN",
			})
			if !cfRayShape.MatchString(resp.Header.Get("Cf-Ray")) || resp.Header.Get("Rndr-Id") != "" {
				t.Errorf("cf-ray %q rndr-id %q, want a ray and no Rndr-Id", resp.Header.Get("Cf-Ray"), resp.Header.Get("Rndr-Id"))
			}
		})
	}
	// w8-routine/488: Cloudflare's own 400 page for a path holding a NUL,
	// ahead of a loop refusal, as every Render host answered /a%00b.
	for _, tc := range []struct{ name, url string }{{"HTTPS", tlsBase}, {"plain HTTP", base}} {
		t.Run("a NUL in the path over "+tc.name, func(t *testing.T) {
			resp, body := send(t, tc.url+"/a%00b", http.Header{"Cdn-Loop": {"cloudflare; loops=16"}})
			if resp.StatusCode != http.StatusBadRequest || string(body) != badRequestPage {
				t.Fatalf("answer %d %q, want 400 with Cloudflare's page", resp.StatusCode, body)
			}
			wantHeaders(t, resp.Header, map[string]string{
				"Content-Type": "text/html", "Content-Length": "155", "Server": "cloudflare", "Cf-Ray": "-",
			})
			if !resp.Close || resp.Header.Get("Rndr-Id") != "" || resp.Header.Get("Cache-Control") != "" {
				t.Errorf("close %v, rndr-id %q, cache-control %q: want a closed connection and neither header",
					resp.Close, resp.Header.Get("Rndr-Id"), resp.Header.Get("Cache-Control"))
			}
		})
	}
	if n := reached.Load() - before; n != 0 {
		t.Errorf("a refused request reached the app %d times", n)
	}
	// A NUL in the query, and any other control character in the path, pass.
	for _, path := range []string{"/llms.txt?q=%00", "/a%01b"} {
		if resp, _ := send(t, tlsBase+path, http.Header{}); resp.StatusCode != http.StatusOK {
			t.Errorf("%s answered %d, want the app's 200", path, resp.StatusCode)
		}
	}
}

// wantEdgeConnection is w8-routine/508's rows: an HTTP/1.x answer from base
// reads HTTP/1.1 and names its connection, as Render's do; neither the
// client's Connection header nor the app's crosses the edge, and an HTTP/1.0
// connection closes, one asking for keep-alive included. Over HTTPS the
// edge's own 520 for a cut-short escape keeps an HTTP/1.1 connection and
// closes an HTTP/1.0 one.
func wantEdgeConnection(t *testing.T, base string) {
	answers, closed := rawEdgeExchange(t, base,
		rawEdgeGet("/", "HTTP/1.1", "Connection: keep-alive"),
		rawEdgeGet("/app-closes", "HTTP/1.1", ""),
		rawEdgeGet("/", "HTTP/1.1", "Connection: close"))
	wantRawAnswers(t, "HTTP/1.1", answers, closed, "200 OK", "keep-alive", "keep-alive", "close")
	answers, closed = rawEdgeExchange(t, base, rawEdgeGet("/", "HTTP/1.0", "Connection: keep-alive"))
	wantRawAnswers(t, "HTTP/1.0", answers, closed, "200 OK", "close")
	answers, closed = rawEdgeExchange(t, base, rawEdgeGet("/", "HTTP/1.0", ""))
	wantRawAnswers(t, "HTTP/1.0", answers, closed, "200 OK", "close")
	if strings.HasPrefix(base, "https://") {
		answers, closed = rawEdgeExchange(t, base, rawEdgeGet("/100%", "HTTP/1.1", ""), rawEdgeGet("/100%", "HTTP/1.1", "Connection: close"))
		wantRawAnswers(t, "HTTP/1.1", answers, closed, "520 <none>", "keep-alive", "close")
		answers, closed = rawEdgeExchange(t, base, rawEdgeGet("/100%", "HTTP/1.0", ""))
		wantRawAnswers(t, "HTTP/1.0", answers, closed, "520 <none>", "close")
	}
}

// rawEdgeAnswer is one answer read off the wire: its status line and its
// Connection values as sent, which http.ReadResponse drops for "close".
type rawEdgeAnswer struct {
	status     string
	connection []string
	body       []byte
}

// rawEdgeGet is a GET of target to the probe host in version, with header
// when set.
func rawEdgeGet(target, version, header string) string {
	req := "GET " + target + " " + version + "\r\nHost: probe.onbex.co\r\n"
	if header != "" {
		req += header + "\r\n"
	}
	return req + "\r\n"
}

// rawEdgeExchange sends each request in reqs on one connection to base, one
// after the answer to the other, and reads every answer. closed reports
// whether the edge closed the connection after the last.
func rawEdgeExchange(t *testing.T, base string, reqs ...string) (answers []rawEdgeAnswer, closed bool) {
	t.Helper()
	scheme, host, _ := strings.Cut(base, "://")
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var conn net.Conn
	var err error
	if scheme == "https" {
		conn, err = tls.DialWithDialer(dialer, "tcp", host, &tls.Config{InsecureSkipVerify: true})
	} else {
		conn, err = dialer.Dial("tcp", host)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	var raw bytes.Buffer
	br := bufio.NewReader(io.TeeReader(conn, &raw))
	for _, req := range reqs {
		raw.Reset()
		if _, err := io.WriteString(conn, req); err != nil {
			t.Fatalf("%q: %v", req, err)
		}
		resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
		if err != nil {
			t.Fatalf("%q: %v", req, err)
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("%q: reading the body: %v", req, err)
		}
		head, _, _ := strings.Cut(raw.String(), "\r\n\r\n")
		lines := strings.Split(head, "\r\n")
		answer := rawEdgeAnswer{status: lines[0], body: body}
		for _, line := range lines[1:] {
			if name, value, _ := strings.Cut(line, ":"); http.CanonicalHeaderKey(name) == "Connection" {
				answer.connection = append(answer.connection, strings.TrimSpace(value))
			}
		}
		answers = append(answers, answer)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err = br.ReadByte()
	timeout, isNetErr := errors.AsType[net.Error](err)
	return answers, err != nil && (!isNetErr || !timeout.Timeout())
}

// wantRawAnswers fails t unless every answer reads "HTTP/1.1 <status>" with
// the one Connection value connection names for it in turn, the connection
// closes after the last answer exactly when it says "close", and the app
// saw no Connection header on any request that reached it.
func wantRawAnswers(t *testing.T, version string, answers []rawEdgeAnswer, closed bool, status string, connection ...string) {
	t.Helper()
	for i, want := range connection {
		a := answers[i]
		if a.status != "HTTP/1.1 "+status || !slices.Equal(a.connection, []string{want}) {
			t.Errorf("%s request %d: %q with Connection %q, want %q with %q", version, i+1, a.status, a.connection, "HTTP/1.1 "+status, want)
		}
		var seen http.Header
		if json.Unmarshal(a.body, &seen) == nil && len(seen.Values("Connection")) != 0 {
			t.Errorf("%s request %d: the app saw Connection %q, want none", version, i+1, seen.Values("Connection"))
		}
	}
	if want := connection[len(connection)-1] == "close"; closed != want {
		t.Errorf("%s: the edge closed the connection after the last answer: %v, want %v", version, closed, want)
	}
}

// wantHeaders fails t unless h carries each header in want exactly once, with
// the value want gives it.
func wantHeaders(t *testing.T, h http.Header, want map[string]string) {
	t.Helper()
	for name, value := range want {
		if got := h.Values(name); len(got) != 1 || got[0] != value {
			t.Errorf("%s = %q, want exactly %q", name, got, value)
		}
	}
}
