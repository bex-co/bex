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
	"crypto/tls"
	"errors"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// plainHTTPPage is Cloudflare's page for plain HTTP sent to one of its HTTPS
// ports, nginx's 497 answer: 253 bytes, each line ending in CRLF.
const plainHTTPPage = "<html>\r\n<head><title>400 The plain HTTP request was sent to HTTPS port</title></head>\r\n<body>\r\n" +
	"<center><h1>400 Bad Request</h1></center>\r\n<center>The plain HTTP request was sent to HTTPS port</center>\r\n" +
	"<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"

// TestPlainHTTPToHTTPSPortOnTheDeployedTraefik is w8-routine/512's
// actual-proxy gate. On bex's Traefik build, with websecure configured as in
// production (every router on it a TLS one, through
// entryPoints.websecure.http.tls) and listening on 8443, as behind the
// production load balancer, plain HTTP sent to websecure gets the answers
// Render's hosts give plain HTTP sent to port 443: Cloudflare's page that
// says so, with "cf-ray: -" and the connection closed, after the 400 and 405
// pages of what Cloudflare's front refuses first. None reaches the app, and
// TLS on the same port and plain HTTP on web are served as before. The bex.4
// build fails it: it answers Traefik's "404 page not found" on a kept
// connection. Opt-in: needs Docker.
func TestPlainHTTPToHTTPSPortOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to send plain HTTP to the deployed Traefik build's HTTPS port")
	}
	var reached atomic.Int32
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		reached.Add(1)
		rw.Header().Set("X-Probe-Uri", req.RequestURI)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "plain-http-https-port", chain: []string{}, tls: true, readyPath: "/",
		middlewares: tenantEdgeMiddlewares(nil),
		dockerArgs:  dockerArgs, traefikArgs: append(traefikArgs, "--entrypoints.websecure.http.tls=true"),
	})
	secure, err := url.Parse(tlsBase)
	if err != nil {
		t.Fatal(err)
	}

	plain := edgeRefusalCase{code: http.StatusBadRequest, body: plainHTTPPage, want: map[string]string{
		"Content-Type": "text/html", "Content-Length": "253", "Cf-Ray": "-",
	}}
	front := edgeRefusalCase{code: http.StatusBadRequest, body: badRequestPage, want: cloudflareFront}
	notAllowed := edgeRefusalCase{code: http.StatusMethodNotAllowed, body: notAllowedPage, want: cloudflareFront}
	request := func(line string, header ...string) string {
		return line + "\r\nHost: probe.onbex.co\r\n" + strings.Join(append(header, "User-Agent: probe"), "\r\n") + "\r\n\r\n"
	}
	for _, row := range []struct {
		method, request string
		want            edgeRefusalCase
	}{
		{http.MethodGet, request("GET / HTTP/1.1"), plain},
		{http.MethodHead, request("HEAD / HTTP/1.1"), plain},
		{http.MethodPost, request("POST /post HTTP/1.1", "Content-Length: 3") + "a=1", plain},
		{http.MethodGet, request("GET / HTTP/1.0"), plain},
		{http.MethodGet, "GET / HTTP/1.1\r\nHost: no-such-host.onbex.co\r\n\r\n", plain},
		{http.MethodGet, request("GET http://probe.onbex.co/ HTTP/1.1"), plain},
		{http.MethodGet, request("GET / HTTP/1.1", "Connection: Upgrade", "Upgrade: websocket", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ=="), plain},
		{"PURGE", request("PURGE / HTTP/1.1"), plain},
		{"FOO", request("FOO / HTTP/1.1"), plain},
		{http.MethodGet, request("GET / HTTP/1.1", "CDN-Loop: cloudflare; loops=16"), plain},
		{http.MethodGet, request("GET /100% HTTP/1.1"), plain},
		{"get", request("get / HTTP/1.1"), front},
		{http.MethodGet, request("GET /a%00b HTTP/1.1"), front},
		{http.MethodGet, request("GET /../ HTTP/1.1"), front},
		{http.MethodGet, request("GET /%zz HTTP/1.1"), front},
		{http.MethodOptions, request("OPTIONS * HTTP/1.1"), front},
		{http.MethodConnect, request("CONNECT probe.onbex.co:443 HTTP/1.1"), front},
		{http.MethodTrace, request("TRACE / HTTP/1.1"), notAllowed},
	} {
		line, _, _ := strings.Cut(row.request, "\r\n")
		t.Run(line, func(t *testing.T) {
			before := reached.Load()
			resp, body, closed := plainExchange(t, secure.Host, row.method, row.request)
			if reached.Load() != before {
				t.Error("the request reached the app")
			}
			if resp.StatusCode != row.want.code || resp.Proto != "HTTP/1.1" {
				t.Errorf("%s %d, want HTTP/1.1 %d", resp.Proto, resp.StatusCode, row.want.code)
			}
			want := row.want.body
			if row.method == http.MethodHead {
				want = ""
			}
			if body != want {
				t.Errorf("body %q, want %q", body, want)
			}
			wantHeader := map[string]string{"Server": "cloudflare", "X-Content-Type-Options": ""}
			maps.Copy(wantHeader, row.want.want)
			for name, value := range wantHeader {
				if got := resp.Header.Values(name); value == "" && len(got) != 0 || value != "" && (len(got) != 1 || got[0] != value) {
					t.Errorf("%s = %q, want %q", name, got, value)
				}
			}
			if !resp.Close || !closed {
				t.Errorf("Connection: close %v, closed %v, want the connection closed", resp.Close, closed)
			}
		})
	}

	// TLS on the same port, and plain HTTP on web, still reach the app.
	h1 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, DisableKeepAlives: true}
	for _, b := range []string{tlsBase, base} {
		before := reached.Load()
		resp, _ := edgeTargetRoundTrip(t, h1, http.MethodGet, b, "/served", nil, nil)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("X-Probe-Uri") != "/served" || reached.Load() != before+1 {
			t.Errorf("GET %s/served: %d, the app saw %q; want the app's 200", b, resp.StatusCode, resp.Header.Get("X-Probe-Uri"))
		}
	}
}

// plainExchange writes request as plain HTTP to addr and reads one answer to
// a request of method, and whether the edge then closed the connection.
func plainExchange(t *testing.T, addr, method, request string) (*http.Response, string, bool) {
	t.Helper()
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatal(err)
	}
	br := bufio.NewReader(conn)
	resp, err := http.ReadResponse(br, &http.Request{Method: method})
	if err != nil {
		t.Fatalf("reading the answer: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("reading the body: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(time.Second))
	_, err = br.ReadByte()
	var timeout net.Error
	closed := err != nil && (!errors.As(err, &timeout) || !timeout.Timeout())
	return resp, string(body), closed
}
