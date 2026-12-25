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
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// The pages Cloudflare's front, nginx, answers a request it cannot read
// with, as Render's hosts send them: 163 and 185 bytes, and the 403 page an
// HTTP/0.9 request gets over HTTPS, 151 bytes.
const (
	notImplementedPage = "<html>\r\n<head><title>501 Not Implemented</title></head>\r\n<body>\r\n" +
		"<center><h1>501 Not Implemented</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"
	versionPage = "<html>\r\n<head><title>505 HTTP Version Not Supported</title></head>\r\n<body>\r\n" +
		"<center><h1>505 HTTP Version Not Supported</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"
	forbiddenPage = "<html>\r\n<head><title>403 Forbidden</title></head>\r\n<body>\r\n" +
		"<center><h1>403 Forbidden</h1></center>\r\n<hr><center>cloudflare</center>\r\n</body>\r\n</html>\r\n"
)

// TestUnreadRequestsOnTheDeployedTraefik is w8-routine/516's actual-proxy
// gate. On bex's Traefik build, with the entrypoints configured as in
// production, a request Go's server cannot read gets the page Render's
// hosts answer it with, over plain HTTP, HTTPS and plain HTTP sent to
// websecure, with Cloudflare's header and the connection closed: the 400
// page for a request line or header it refuses, the 501 page for a transfer
// coding it does not know, the 505 page for a version past 1, and for
// HTTP/0.9 a page alone. What Cloudflare reads and Go refused reaches the
// app as Render's services see it, a control byte in a value gets
// Cloudflare's empty 400 on a kept connection, and the front's own answers
// do not wait for a body they leave unread. The bex.6 build fails it: Go's
// plain-text answers, a 400 for two Host fields, and a connection held open.
// Opt-in: needs Docker.
func TestUnreadRequestsOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to send requests Go cannot read to the deployed Traefik build")
	}
	e := &unreadEdge{}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		e.reached.Add(1)
		rw.Header().Set("X-Probe-Host", req.Host)
		_ = json.NewEncoder(rw).Encode(req.Header)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "unread-request", chain: []string{}, tls: true, readyPath: "/",
		middlewares: tenantEdgeMiddlewares(nil),
		dockerArgs:  dockerArgs, traefikArgs: append(traefikArgs, "--entrypoints.websecure.http.tls=true"),
	})
	web, err := url.Parse(base)
	if err != nil {
		t.Fatal(err)
	}
	secure, err := url.Parse(tlsBase)
	if err != nil {
		t.Fatal(err)
	}
	e.listeners = []unreadListener{{"web", web.Host, false}, {"websecure", secure.Host, true}, {"plain HTTP to websecure", secure.Host, false}}
	t.Run("unread", e.testPages)
	t.Run("HTTP/0.9", e.testHTTP09)
	t.Run("read as Cloudflare reads it", e.testReadAsCloudflare)
	t.Run("a control byte in a value", e.testControlByte)
	t.Run("a body the front leaves unread", e.testUnreadBody)
}

// unreadEdge is TestUnreadRequestsOnTheDeployedTraefik's Traefik: its three
// ways in, and how many requests reached the app.
type unreadEdge struct {
	listeners []unreadListener
	reached   atomic.Int32
}

// unreadListener is one way into the edge: web, websecure over TLS, or
// plain HTTP sent to websecure.
type unreadListener struct {
	name, addr string
	tls        bool
}

// unreadRequest is a request with line as its request line, a Host field,
// and header's lines.
func unreadRequest(line string, header ...string) string {
	return line + "\r\nHost: probe.onbex.co\r\n" + strings.Join(append(header, "User-Agent: probe"), "\r\n") + "\r\n\r\n"
}

func (e *unreadEdge) testPages(t *testing.T) {
	for _, row := range []struct {
		request, status, page string
		head                  bool
	}{
		{"hello\r\n\r\n", "400 Bad Request", badRequestPage, false},
		{unreadRequest("G@T / HTTP/1.1"), "400 Bad Request", badRequestPage, false},
		{"GET / HTTP/1.1\r\nUser-Agent: probe\r\n\r\n", "400 Bad Request", badRequestPage, false},
		{"GET / HTTP/1.1\r\nHost: a b\r\n\r\n", "400 Bad Request", badRequestPage, false},
		{"HEAD / HTTP/1.1\r\nHost:\r\n\r\n", "400 Bad Request", badRequestPage, true},
		{unreadRequest("POST /post HTTP/1.1", "Content-Length: 3", "Content-Length: 3") + "a=1", "400 Bad Request", badRequestPage, false},
		{unreadRequest("POST /post HTTP/1.1", "Content-Length: 3", "Content-Length: 4") + "a=1&", "400 Bad Request", badRequestPage, false},
		{unreadRequest("GET / HTTP/1.1", "X-V: a\x00b"), "400 Bad Request", badRequestPage, false},
		{unreadRequest("GET / HTTP/0.9"), "400 Bad Request", badRequestPage, false},
		{unreadRequest("POST /post HTTP/1.1", "Transfer-Encoding: gzip"), "501 Not Implemented", notImplementedPage, false},
		{unreadRequest("GET / HTTP/2.0"), "505 HTTP Version Not Supported", versionPage, false},
		{unreadRequest("GET / HTTP/9"), "505 HTTP Version Not Supported", versionPage, false},
	} {
		want := row.page
		if row.head {
			want = ""
		}
		for _, l := range e.listeners {
			line, _, _ := strings.Cut(row.request, "\r\n")
			before := e.reached.Load()
			answer, closed := rawExchange(t, l.addr, l.tls, row.request)
			if !isFrontPage(answer, "HTTP/1.1 "+row.status, want) || !closed {
				t.Errorf("%s: %q: %q, closed %v; want %s with Cloudflare's page and header, and the connection closed", l.name, line, answer, closed, row.status)
			}
			if e.reached.Load() != before {
				t.Errorf("%s: %q reached the app", l.name, line)
			}
		}
	}
}

// isFrontPage reports whether answer is status and body with the header
// Cloudflare's front writes for its pages, in its order.
func isFrontPage(answer, status, body string) bool {
	got, names, header, gotBody := rawAnswerParts(answer)
	return got == status && gotBody == body &&
		slices.Equal(names, []string{"Server", "Date", "Content-Type", "Content-Length", "Connection", "CF-RAY"}) &&
		header["Server"] == "cloudflare" && header["Content-Type"] == "text/html" && header["Connection"] == "close" && header["CF-RAY"] == "-"
}

func (e *unreadEdge) testHTTP09(t *testing.T) {
	pages := map[string]string{"web": "Cloudflare encountered an error processing this request: ", "websecure": forbiddenPage, "plain HTTP to websecure": plainHTTPPage}
	for _, l := range e.listeners {
		for _, row := range []struct{ request, want string }{
			{"GET /\r\n", pages[l.name]},
			{"GET / http/1.1\r\nHost: probe.onbex.co\r\n\r\n", pages[l.name]},
			{"POST /\r\n", badRequestPage},
			{"GET /%zz\r\n", badRequestPage},
		} {
			if answer, closed := rawExchange(t, l.addr, l.tls, row.request); answer != row.want || !closed {
				t.Errorf("%s: %q: %q, closed %v; want %q alone and the connection closed", l.name, row.request, answer, closed, row.want)
			}
		}
	}
}

func (e *unreadEdge) testReadAsCloudflare(t *testing.T) {
	for _, row := range []struct{ what, request, after string }{
		{"empty lines first", "\r\n\r\nGET /seen HTTP/1.1\r\nHost: probe.onbex.co\r\n\r\n", ""},
		{"two hosts", "GET /seen HTTP/1.1\r\nHost: probe.onbex.co\r\nHost: other.onbex.co\r\n\r\n", ""},
		{"field names Cloudflare leaves out", "GET /seen HTTP/1.1\r\nHost: probe.onbex.co\r\nX Y: z\r\nX-Foo : bar\r\nX@Y: z\r\n folded\r\nX-After: 1\r\n\r\n", "1"},
	} {
		for _, l := range e.listeners {
			before := e.reached.Load()
			if l.name == "plain HTTP to websecure" {
				if answer, closed := rawExchange(t, l.addr, l.tls, row.request); !strings.HasSuffix(answer, plainHTTPPage) || !closed {
					t.Errorf("%s: %s: %q, closed %v; want the plain-HTTP page", l.name, row.what, answer, closed)
				}
				continue
			}
			answer, _ := rawExchange(t, l.addr, l.tls, strings.TrimSuffix(row.request, "\r\n")+"Connection: close\r\n\r\n")
			status, _, header, body := rawAnswerParts(answer)
			var seen http.Header
			_ = json.Unmarshal([]byte(body), &seen)
			if status != "HTTP/1.1 200 OK" || header["X-Probe-Host"] != "probe.onbex.co" || e.reached.Load() != before+1 ||
				seen.Get("X-After") != row.after || seen.Get("X-Foo") != "" || len(seen.Values("X Y")) != 0 {
				t.Errorf("%s: %s: %q; want the app's 200 for probe.onbex.co without the fields Cloudflare leaves out", l.name, row.what, answer)
			}
		}
	}
}

func (e *unreadEdge) testControlByte(t *testing.T) {
	for _, l := range e.listeners[:2] {
		conn := rawDial(t, l.addr, l.tls)
		_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
		before := e.reached.Load()
		_, _ = io.WriteString(conn, unreadRequest("GET / HTTP/1.1", "X-V: a\x01b")+unreadRequest("GET /next HTTP/1.1"))
		br := bufio.NewReader(conn)
		resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
		if err != nil {
			t.Fatalf("%s: %v", l.name, err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		if resp.StatusCode != http.StatusBadRequest || resp.ContentLength != 0 || resp.Close ||
			resp.Header.Get("Server") != "" || resp.Header.Get("Content-Type") != "" || resp.Header.Get("Cf-Ray") == "-" {
			t.Errorf("%s: %d %q; want Cloudflare's empty 400 with a ray on a kept connection", l.name, resp.StatusCode, resp.Header)
		}
		if next, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet}); err != nil || next.StatusCode != http.StatusOK || e.reached.Load() != before+1 {
			t.Errorf("%s: the next request on the connection: %v %v; want the app's 200", l.name, next, err)
		}
		_ = conn.Close()
	}
}

func (e *unreadEdge) testUnreadBody(t *testing.T) {
	for _, row := range []struct {
		what, request string
		lingers       bool
	}{
		{"a target Go cannot parse", unreadRequest("POST /%zz HTTP/1.1", "Content-Length: 3") + "a", false},
		{"a method Cloudflare cannot read", unreadRequest("get / HTTP/1.1", "Content-Length: 3") + "a", false},
		{"TRACE", unreadRequest("TRACE / HTTP/1.1", "Content-Length: 3") + "a", true},
	} {
		want := map[bool]string{false: "at once", true: "after nginx's five-second linger"}[row.lingers]
		for _, l := range e.listeners {
			if l.name == "web" && row.lingers {
				continue // the same answer as websecure's, five seconds more
			}
			start := time.Now()
			_, closed := rawExchange(t, l.addr, l.tls, row.request)
			took := time.Since(start)
			if !closed || (took >= 4*time.Second) != row.lingers || took > 8*time.Second {
				t.Errorf("%s: %s: closed %v after %v; want closed %s", l.name, row.what, closed, took, want)
			}
		}
	}
}

// rawDial opens a connection to addr, over TLS when useTLS.
func rawDial(t *testing.T, addr string, useTLS bool) net.Conn {
	t.Helper()
	var conn net.Conn
	var err error
	if useTLS {
		conn, err = tls.Dial("tcp", addr, &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
	} else {
		conn, err = net.Dial("tcp", addr)
	}
	if err != nil {
		t.Fatal(err)
	}
	return conn
}

// rawExchange writes request to addr and reads what the edge writes until
// it closes the connection, or 10 seconds pass.
func rawExchange(t *testing.T, addr string, useTLS bool, request string) (answer string, closed bool) {
	t.Helper()
	conn := rawDial(t, addr, useTLS)
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := io.WriteString(conn, request); err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(conn)
	var timeout net.Error
	return string(b), !errors.As(err, &timeout) || !timeout.Timeout()
}

// rawAnswerParts splits an HTTP/1 answer into its status line, its header
// field names in order, their values, and its body.
func rawAnswerParts(answer string) (status string, names []string, header map[string]string, body string) {
	head, body, _ := strings.Cut(answer, "\r\n\r\n")
	lines := strings.Split(head, "\r\n")
	header = map[string]string{}
	for _, line := range lines[1:] {
		name, value, _ := strings.Cut(line, ": ")
		names = append(names, name)
		header[name] = value
	}
	return lines[0], names, header, body
}
