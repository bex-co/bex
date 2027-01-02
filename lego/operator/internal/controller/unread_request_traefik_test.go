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
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/net/http2"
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
//
// Since w8-routine/m997, a request line nginx reads and Go's parser does
// not reaches the app with the target Render's app receives, a body is
// framed as Cloudflare's front frames it, a transfer coding beside a
// Content-Length gets the front's 400 page with a ray of its own, an
// HTTP/1.0 request with no Host gets Cloudflare's 403, and a connection the
// edge lingered on ends as nginx ends it, with a reset over plain TCP. The
// bex.9 build fails those rows.
//
// A field that says where a request ends or where it goes (Content-Length,
// Transfer-Encoding, Host, Connection) is read whole, or the request is
// refused, the connection closed and nothing after it on the connection
// read. The bex.10 build fails those rows.
//
// The connection of a request with a transfer coding is kept only after one
// Transfer-Encoding field, "chunked"; after any other the edge serves, the
// answer closes it and nothing behind it is read. The bex.13 build fails
// those rows.
//
// A field a request's Connection names reaches the app (testConnection). The
// bex.55 build fails those rows. The host a request names is read as
// Cloudflare reads it (testHost). The bex.56 build fails those rows. A line's
// target is read before its version. The bex.67 build fails those rows. A line
// the front refuses is answered as it ends. The bex.68 build fails those rows. The
// path of a target with a space in it is written again. The bex.69 build fails
// those rows. HTTP/2's client preface without TLS gets the 400 page at its "*".
// The bex.74 build, which speaks HTTP/2 to it on web, fails those rows. A bare
// CR past the server's buffer gets the 400 page wherever the buffer ends. The
// bex.76 build fails that row.
// Opt-in: needs Docker.
func TestUnreadRequestsOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to send requests Go cannot read to the deployed Traefik build")
	}
	e := &unreadEdge{}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		e.reached.Add(1)
		// A WebSocket's handshake, as an app reads one.
		if req.URL.Path == "/ws" && req.Header.Get("Connection") == "Upgrade" && req.Header.Get("Sec-WebSocket-Key") != "" {
			echoWebSocket(rw)
			return
		}
		body, _ := io.ReadAll(req.Body)
		rw.Header().Set("X-Probe-Host", req.Host)
		rw.Header().Set("X-Probe-Uri", req.RequestURI)
		rw.Header().Set("X-Probe-Body", string(body))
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
	t.Run("a framing field the edge cannot read", e.testFramingFields)
	t.Run("a body the front leaves unread", e.testUnreadBody)
	t.Run("a request line nginx reads", e.testNginxLines)
	t.Run("a body framed as Cloudflare frames it", e.testFraming)
	t.Run("HTTP/1.0 with no host", e.testNoHost)
	t.Run("a repeated field the front reads once", e.testReadOnce)
	t.Run("what a request's Connection does", e.testConnection)
	t.Run("the host a request names", e.testHost)
	t.Run("the end of a lingered connection", func(t *testing.T) {
		e.testLingerEnd(t, fmt.Sprintf("bex-%s-it-%d", "unread-request", os.Getpid()))
	})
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
		// The front reads a line's method and target before its version, or
		// that it has none (w8-routine/589).
		{"GET foo\r\n", "400 Bad Request", badRequestPage, false},
		{"GET *\r\n", "400 Bad Request", badRequestPage, false},
		// HTTP/2's client preface is such a line, for the front speaks no
		// HTTP/2 that TLS did not agree on.
		{"PRI *", "400 Bad Request", badRequestPage, false},
		{"PRI * HTTP/2.0\r\n", "400 Bad Request", badRequestPage, false},
		{unreadRequest("PRI * HTTP/2.0"), "400 Bad Request", badRequestPage, false},
		{http2.ClientPreface, "400 Bad Request", badRequestPage, false},
		{"GET http:/x\r\n", "400 Bad Request", badRequestPage, false},
		{"GET http://probe.onbex.co#a\r\n", "400 Bad Request", badRequestPage, false},
		{"GET /a\x00b\r\n", "400 Bad Request", badRequestPage, false},
		{"get /\r\n", "400 Bad Request", badRequestPage, false},
		{"HEAD foo\r\n", "400 Bad Request", badRequestPage, true},
		{unreadRequest("GET foo HTTP/2.0"), "400 Bad Request", badRequestPage, false},
		{unreadRequest("get / HTTP/9"), "400 Bad Request", badRequestPage, false},
		{unreadRequest("GET http://a_b/ HTTP/1.1"), "400 Bad Request", badRequestPage, false},
		// It answers what it refuses as the line ends, or at the byte that has
		// it refuse a method, a host or a version, with the header still to
		// come (w8-routine/592).
		{"GET foo HTTP/1.1\r\n", "400 Bad Request", badRequestPage, false},
		{"GET /%zz HTTP/1.1\r\n", "400 Bad Request", badRequestPage, false},
		{"GET /a%00b HTTP/1.1\r\n", "400 Bad Request", badRequestPage, false},
		{"get / HTTP/1.1\r\n", "400 Bad Request", badRequestPage, false},
		{"HEAD /%zz HTTP/1.1\r\n", "400 Bad Request", badRequestPage, true},
		{"GET / HTTP/1.1\r\nHost: a,b\r\n", "400 Bad Request", badRequestPage, false},
		{"GET / HTTP/1.1\r\nX-V: \x00", "400 Bad Request", badRequestPage, false},
		{"g", "400 Bad Request", badRequestPage, false},
		{"GET http://a_", "400 Bad Request", badRequestPage, false},
		{"GET / HTTP/2", "505 HTTP Version Not Supported", versionPage, false},
		// So it does past the server's 4 KiB buffer (w8-routine/594).
		{"GET / HTTP/1.1\r\nX-V: " + strings.Repeat("a", 5000) + "\x00", "400 Bad Request", badRequestPage, false},
		{"HEAD /" + strings.Repeat("a", 5000) + "\ra", "400 Bad Request", badRequestPage, true},
		{"GET / HTTP/1.1\r\nX-V: a" + strings.Repeat("\r", 4096) + "b", "400 Bad Request", badRequestPage, false},
		// An unknown transfer coding comes after a header with no Host and TRACE.
		{"GET / HTTP/1.1\r\nTransfer-Encoding: gzip\r\n\r\n", "400 Bad Request", badRequestPage, false},
		{unreadRequest("TRACE / HTTP/1.1", "Transfer-Encoding: gzip"), "405 Method Not Allowed", notAllowedPage, false},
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
	const text = "Cloudflare encountered an error processing this request: "
	pages := map[string]string{"web": text, "websecure": forbiddenPage, "plain HTTP to websecure": plainHTTPPage}
	// A target that names a host the edge serves reads over TLS what port 80
	// does, and one with a space in its query nothing there (w8-routine/589).
	named := map[string]string{"web": text, "websecure": text, "plain HTTP to websecure": plainHTTPPage}
	query := map[string]string{"websecure": forbiddenPage, "plain HTTP to websecure": plainHTTPPage}
	for _, l := range e.listeners {
		for _, row := range []struct{ request, want string }{
			{"GET /\r\n", pages[l.name]},
			{"GET / http/1.1\r\nHost: probe.onbex.co\r\n\r\n", pages[l.name]},
			{"POST /\r\n", badRequestPage},
			{"GET /%zz\r\n", badRequestPage},
			{"GET /%e\r\n", pages[l.name]},
			{"GET /a?b c\r\n", query[l.name]},
			{"GET /é\r\n", query[l.name]},
			{"GET /é b%e\r\n", pages[l.name]},
			{"GET http://probe.onbex.co/a\r\n", named[l.name]},
			{"GET http://probe.onbex.co \r\n", named[l.name]},
			{"GET http://a..b/\r\n", badRequestPage},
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
			if status != "HTTP/1.1 200 OK" || header["x-probe-host"] != "probe.onbex.co" || e.reached.Load() != before+1 ||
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

		// Beside a body, the connection closes after it.
		before = e.reached.Load()
		answer, closed := rawExchange(t, l.addr, l.tls, unreadRequest("POST /post HTTP/1.1", "X-V: a\x01b", "Content-Length: 3")+"a=1"+unreadRequest("GET /next HTTP/1.1"))
		status, _, header, body := rawAnswerParts(answer)
		if status != "HTTP/1.1 400 Bad Request" || header["Connection"] != "close" || body != "" || !closed || e.reached.Load() != before {
			t.Errorf("%s: a control byte beside a body: %q, closed %v; want Cloudflare's empty 400 alone and the connection closed", l.name, answer, closed)
		}
	}
}

// testFramingFields sends each request with another behind it on the same
// connection: the edge answers the first alone, closes the connection, and
// passes neither to the app.
func (e *unreadEdge) testFramingFields(t *testing.T) {
	const chunked = "3\r\na=1\r\n0\r\n\r\n"
	post := func(body string, header ...string) string {
		return unreadRequest("POST /post HTTP/1.1", header...) + body
	}
	for _, row := range []struct{ what, request, status, page string }{
		{"a control byte in Content-Length", post("a=1", "Content-Length: 3\x0b"), "400 Bad Request", badRequestPage},
		{"a space after Content-Length", post("a=1", "Content-Length : 3"), "400 Bad Request", badRequestPage},
		{"a folded Content-Length", post("a=1", "Content-Length: 3", " 4"), "400 Bad Request", badRequestPage},
		{"a control byte in Transfer-Encoding", post(chunked, "Transfer-Encoding: chunked\x0b"), "501 Not Implemented", notImplementedPage},
		{"a space after Transfer-Encoding", post(chunked, "Transfer-Encoding : chunked"), "400 Bad Request", badRequestPage},
		{"a folded Transfer-Encoding", post(chunked, "Transfer-Encoding: chunked", " , identity"), "400 Bad Request", badRequestPage},
		{"a space after Connection", post("", "Connection : close"), "400 Bad Request", badRequestPage},
		{"two hosts", "GET /seen HTTP/1.1\r\nHost: probe.onbex.co\r\nHost: other.onbex.co\r\n\r\n", "400 Bad Request", badRequestPage},
	} {
		for _, l := range e.listeners {
			before := e.reached.Load()
			answer, closed := rawExchange(t, l.addr, l.tls, row.request+unreadRequest("GET /next HTTP/1.1"))
			if !isFrontPage(answer, "HTTP/1.1 "+row.status, row.page) || !closed || e.reached.Load() != before {
				t.Errorf("%s: %s: %q, closed %v, %d requests reached the app; want %s alone, the connection closed and none", l.name, row.what, answer, closed, e.reached.Load()-before, row.status)
			}
		}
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
		{"an unknown transfer coding", unreadRequest("POST / HTTP/1.1", "Transfer-Encoding: gzip", "Content-Length: 3") + "a", true},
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

// unreadExchange writes request to l and reads the answers until the
// connection closes, or 10 seconds pass, with the app's view of each.
func unreadExchange(t *testing.T, l unreadListener, request string) []*http.Response {
	t.Helper()
	conn := rawDial(t, l.addr, l.tls)
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	_, _ = io.WriteString(conn, request)
	br := bufio.NewReader(conn)
	var answers []*http.Response
	for {
		resp, err := http.ReadResponse(br, &http.Request{Method: strings.Fields(request)[0]})
		if err != nil {
			return answers
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		answers = append(answers, resp)
		if resp.Close {
			return answers
		}
	}
}

func (e *unreadEdge) testNginxLines(t *testing.T) {
	for _, row := range []struct{ line, uri string }{
		{"GET  /seen HTTP/1.1", "/seen"},
		{"GET /seen  HTTP/1.1", "/seen"},
		{"GET /seen HTTP/1.1 ", "/seen"},
		{"GET /seen/a b HTTP/1.1", "/seen/a%20b"},
		{"GET /seen/a b?x=1 HTTP/1.1", "/seen/a%20b?x=1"},
		{"GET /seen HTTP/1.10", "/seen"},
		{"GET /seen HTTP/1.01", "/seen"},
		// A target's fragment is left out (w8-routine/587).
		{"GET /seen#a b HTTP/1.1", "/seen"},
		{"GET /seen#/../%zz HTTP/1.1", "/seen"},
		{"GET /seen?x=1#b?c HTTP/1.1", "/seen?x=1"},
		// A space anywhere in a target has its path written again
		// (w8-routine/594).
		{"GET /seen/café menu.pdf HTTP/1.1", "/seen/caf%C3%A9%20menu.pdf"},
		{"GET /seen/a \x01\x7f?x=%2F HTTP/1.1", "/seen/a%20%01%7F?x=%2F"},
		{"GET /seen/a b%2Fc%3f%25%e HTTP/1.1", "/seen/a%20b/c%3F%25"},
		{"GET /x y%2F..//seen/./é#\x01 HTTP/1.1", "/seen/%C3%A9"},
		{"GET http://probe.onbex.co/seen/é b HTTP/1.1", "/seen/%C3%A9%20b"},
		{"GET http://[probe.onbex.co]/seen HTTP/1.1", "/seen"},
	} {
		for _, l := range e.listeners[:2] {
			before := e.reached.Load()
			answers := unreadExchange(t, l, unreadRequest(row.line)+unreadRequest("GET /next HTTP/1.1", "Connection: close"))
			if len(answers) != 2 || answers[0].StatusCode != http.StatusOK || answers[0].Close ||
				answers[0].Header.Get("X-Probe-Uri") != row.uri || answers[1].Header.Get("X-Probe-Uri") != "/next" || e.reached.Load() != before+2 {
				t.Errorf("%s: %q: %v; want the app's 200 for %s on a kept connection, then /next", l.name, row.line, answers, row.uri)
			}
		}
	}
	// A space in the query, or a control byte or one past ASCII in the
	// target, gets Cloudflare's empty 400 once its front has read it.
	for _, line := range []string{"GET /seen?x=1 y HTTP/1.1", "GET /seen/a\tb HTTP/1.1", "GET /seen#\x01 HTTP/1.1", "GET /seen/é HTTP/1.1", "GET /seen/a b?é HTTP/1.1"} {
		for _, l := range e.listeners[:2] {
			before := e.reached.Load()
			answers := unreadExchange(t, l, unreadRequest(line)+unreadRequest("GET /next HTTP/1.1", "Connection: close"))
			if len(answers) != 2 || answers[0].StatusCode != http.StatusBadRequest || answers[0].ContentLength != 0 || answers[0].Close ||
				answers[0].Header.Get("Cf-Ray") == "-" || e.reached.Load() != before+1 {
				t.Errorf("%s: %q: %v; want Cloudflare's empty 400 on a kept connection, then /next", l.name, line, answers)
			}
		}
	}
}

// testFraming sends each request with another behind it on the same
// connection, served only when the first keeps it. PURGE's refusal is an
// answer of the edge's own.
func (e *unreadEdge) testFraming(t *testing.T) {
	const chunked = "3\r\na=1\r\n0\r\n\r\n"
	for _, row := range []struct {
		what, request, body string
		status              int
		kept                bool
	}{
		{"chunked", unreadRequest("POST /seen HTTP/1.1", "Transfer-Encoding: chunked") + chunked, "a=1", 200, true},
		{"Chunked", unreadRequest("POST /seen HTTP/1.1", "Transfer-Encoding: Chunked") + chunked, "a=1", 200, true},
		{"identity", unreadRequest("POST /seen HTTP/1.1", "Transfer-Encoding: identity"), "", 200, false},
		{"identity, a chunked body behind it", unreadRequest("POST /seen HTTP/1.1", "Transfer-Encoding: identity") + chunked, "", 200, false},
		{"identity, then chunked", unreadRequest("POST /seen HTTP/1.1", "Transfer-Encoding: identity", "Transfer-Encoding: chunked"), "", 200, false},
		{"chunked, then identity", unreadRequest("POST /seen HTTP/1.1", "Transfer-Encoding: chunked", "Transfer-Encoding: identity") + chunked, "a=1", 200, false},
		{"two chunked lines", unreadRequest("POST /seen HTTP/1.1", "Transfer-Encoding: chunked", "Transfer-Encoding: chunked") + chunked, "a=1", 200, false},
		{"HTTP/1.0 chunked", unreadRequest("POST /seen HTTP/1.0", "Transfer-Encoding: chunked") + chunked, "a=1", 200, false},
		{"PURGE, chunked", unreadRequest("PURGE /seen HTTP/1.1", "Transfer-Encoding: chunked") + chunked, "", 400, true},
		{"PURGE, two chunked lines", unreadRequest("PURGE /seen HTTP/1.1", "Transfer-Encoding: chunked", "Transfer-Encoding: chunked") + chunked, "", 400, false},
		{"PURGE, identity", unreadRequest("PURGE /seen HTTP/1.1", "Transfer-Encoding: identity"), "", 400, false},
	} {
		for _, l := range e.listeners[:2] {
			before := e.reached.Load()
			answers := unreadExchange(t, l, row.request+unreadRequest("GET /next HTTP/1.1", "Connection: close"))
			served, reached := 1, int32(0)
			if row.status == http.StatusOK {
				reached++
			}
			if row.kept {
				served, reached = served+1, reached+1
			}
			if len(answers) != served || answers[0].StatusCode != row.status || answers[0].Header.Get("X-Probe-Body") != row.body ||
				answers[0].Close == row.kept || e.reached.Load() != before+reached {
				t.Errorf("%s: %s: %v, %d requests reached the app; want %d for the body %q on a connection kept: %v, and %d", l.name, row.what, answers, e.reached.Load()-before, row.status, row.body, row.kept, reached)
			}
		}
	}
	// A transfer coding beside a Content-Length never reaches the app: the
	// front's 400 page, with a ray of its own. HTTP/1.0's gzip gets the 501
	// page.
	for _, l := range e.listeners {
		for _, row := range []struct{ request, status, page string }{
			{unreadRequest("POST /seen HTTP/1.1", "Transfer-Encoding: chunked", "Content-Length: 3") + chunked, "HTTP/1.1 400 Bad Request", badRequestPage},
			{unreadRequest("POST /seen HTTP/1.1", "Content-Length: 3", "Transfer-Encoding: identity") + "a=1", "HTTP/1.1 400 Bad Request", badRequestPage},
			{unreadRequest("POST /seen HTTP/1.0", "Transfer-Encoding: gzip"), "HTTP/1.1 501 Not Implemented", notImplementedPage},
		} {
			before := e.reached.Load()
			answer, closed := rawExchange(t, l.addr, l.tls, row.request)
			got, names, header, body := rawAnswerParts(answer)
			switch {
			case l.name == "plain HTTP to websecure" && row.page == badRequestPage:
				if body != plainHTTPPage || !closed {
					t.Errorf("%s: %q; want the plain-HTTP page", l.name, answer)
				}
			case row.page == notImplementedPage:
				if !isFrontPage(answer, row.status, row.page) || !closed {
					t.Errorf("%s: %q; want the 501 page", l.name, answer)
				}
			case got != row.status || body != row.page || !closed || header["CF-RAY"] == "-" || header["CF-RAY"] == "" ||
				!slices.Equal(names, []string{"Server", "Date", "Content-Type", "Content-Length", "Connection", "CF-RAY"}):
				t.Errorf("%s: %q, closed %v; want the front's 400 page with a ray of its own", l.name, answer, closed)
			}
			if e.reached.Load() != before {
				t.Errorf("%s: %q reached the app", l.name, strings.SplitN(row.request, "\r\n", 2)[0])
			}
		}
	}
}

func (e *unreadEdge) testNoHost(t *testing.T) {
	for _, l := range e.listeners {
		for _, request := range []string{"GET /seen HTTP/1.0\r\n\r\n", "HEAD /seen HTTP/1.0\r\n\r\n", "POST /seen HTTP/1.0\r\nContent-Length: 3\r\n\r\na=1"} {
			head := strings.HasPrefix(request, "HEAD")
			before := e.reached.Load()
			answer, closed := rawExchange(t, l.addr, l.tls, request)
			got, names, header, body := rawAnswerParts(answer)
			switch l.name {
			case "plain HTTP to websecure":
				if !strings.HasPrefix(got, "HTTP/1.1 400") || !head && body != plainHTTPPage {
					t.Errorf("%s: %q: %q; want the plain-HTTP page", l.name, request, answer)
				}
			case "websecure":
				want := forbiddenPage
				if head {
					want = ""
				}
				if got != "HTTP/1.1 403 Forbidden" || body != want || header["CF-RAY"] == "-" ||
					!slices.Equal(names, []string{"Server", "Date", "Content-Type", "Content-Length", "Connection", "CF-RAY"}) {
					t.Errorf("%s: %q: %q; want Cloudflare's 403 page with a ray", l.name, request, answer)
				}
			default:
				want := "Cloudflare encountered an error processing this request: "
				if head {
					want = ""
				}
				if got != "HTTP/1.1 403 Forbidden" || body != want || header["CF-RAY"] == "-" || header["Content-Length"] != "57" ||
					!slices.Equal(names, []string{"Date", "Content-Length", "Connection", "Cache-Control", "Referrer-Policy", "Expires", "CF-RAY"}) {
					t.Errorf("%s: %q: %q; want Cloudflare's 403 with its error text", l.name, request, answer)
				}
			}
			if !closed || e.reached.Load() != before {
				t.Errorf("%s: %q: closed %v, reached the app %v; want the connection closed and the app unreached", l.name, request, closed, e.reached.Load() != before)
			}
		}
	}
}

// testLingerEnd reads, from inside the container's own network so that
// Docker's port proxy does not stand between, how a connection the edge
// lingered on for a body that did not come ends: with a reset over plain TCP,
// and over TLS with no TLS close.
func (e *unreadEdge) testLingerEnd(t *testing.T, container string) {
	copyEdgeDialer(t, container)
	for _, row := range []struct {
		what, port string
		tls        bool
		request    string
	}{
		{"web: TRACE", "8000", false, unreadRequest("TRACE / HTTP/1.1", "Content-Length: 3")},
		{"websecure: plain HTTP", "8443", false, unreadRequest("POST / HTTP/1.1", "Content-Length: 3")},
		{"web: a coding beside a length", "8000", false, unreadRequest("POST / HTTP/1.1", "Transfer-Encoding: chunked", "Content-Length: 3")},
		{"websecure: TRACE", "8443", true, unreadRequest("TRACE / HTTP/1.1", "Content-Length: 3")},
	} {
		start := time.Now()
		conn, reset := dialInside(t, container, row.port)
		var raw *recordingConn
		if row.tls {
			raw = &recordingConn{Conn: conn}
			conn = tls.Client(raw, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12, NextProtos: []string{"http/1.1"}})
		}
		_, _ = io.WriteString(conn, row.request)
		answer, err := io.ReadAll(conn)
		took := time.Since(start)
		_ = conn.Close()
		end := fmt.Sprint(err)
		switch {
		case reset():
			end = "reset"
		case err == nil && raw != nil && !raw.alerted():
			end = "no TLS close"
		case err == nil:
			end = "orderly"
		}
		want := "reset"
		if row.tls {
			want = "no TLS close"
		}
		if !strings.HasPrefix(string(answer), "HTTP/1.1 4") || end != want || took < 4*time.Second || took > 8*time.Second {
			t.Errorf("%s: %.40q, ended %s after %v; want the edge's answer, then %s after nginx's five-second linger", row.what, answer, end, took, want)
		}
	}
}

// edgeDialer is a program that connects to the address it is given and passes
// its input and the answer through. It exits with edgeDialerReset when the
// other end resets the connection.
const (
	edgeDialerPath  = "/edge-dialer"
	edgeDialerReset = 3
	edgeDialer      = `package main

import (
	"errors"
	"io"
	"net"
	"os"
	"syscall"
)

func main() {
	conn, err := net.Dial("tcp", os.Args[1])
	if err != nil {
		println(err.Error())
		os.Exit(1)
	}
	go func() { _, _ = io.Copy(conn, os.Stdin) }()
	if _, err := io.Copy(os.Stdout, conn); errors.Is(err, syscall.ECONNRESET) {
		os.Exit(3)
	}
}
`
)

// copyEdgeDialer builds edgeDialer and puts it in the container.
func copyEdgeDialer(t *testing.T, container string) {
	t.Helper()
	arch, err := exec.Command("docker", "version", "-f", "{{.Server.Arch}}").Output()
	if err != nil {
		t.Fatalf("docker version: %v", err)
	}
	dir := t.TempDir()
	source, program := filepath.Join(dir, "main.go"), filepath.Join(dir, "edge-dialer")
	if err := os.WriteFile(source, []byte(edgeDialer), 0o600); err != nil {
		t.Fatal(err)
	}
	build := exec.Command("go", "build", "-o", program, source)
	build.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS=linux", "GOARCH="+strings.TrimSpace(string(arch)))
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build the edge dialer: %v\n%s", err, out)
	}
	if out, err := exec.Command("docker", "cp", program, container+":"+edgeDialerPath).CombinedOutput(); err != nil {
		t.Fatalf("docker cp: %v\n%s", err, out)
	}
}

// dialInside connects to a port of the container from inside it, which also
// works on a host with no route to a container's address, such as macOS.
// Once conn has ended, reset reports whether the container reset it. The
// connection is cut after 12 seconds.
func dialInside(t *testing.T, container, port string) (conn net.Conn, reset func() bool) {
	t.Helper()
	conn, inside := net.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), 12*time.Second)
	cmd := exec.CommandContext(ctx, "docker", "exec", "-i", container, edgeDialerPath, "127.0.0.1:"+port)
	cmd.Stdout, cmd.Stderr = inside, os.Stderr
	stdin, err := cmd.StdinPipe()
	if err == nil {
		err = cmd.Start()
	}
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	go func() { _, _ = io.Copy(stdin, inside) }()
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		defer cancel()
		_ = cmd.Wait()
		_ = inside.Close()
	}()
	return conn, func() bool {
		<-ended
		return cmd.ProcessState.ExitCode() == edgeDialerReset
	}
}

// recordingConn is a client's TCP connection that keeps what it reads.
type recordingConn struct {
	net.Conn
	read []byte
}

func (c *recordingConn) Read(p []byte) (int, error) {
	n, err := c.Conn.Read(p)
	c.read = append(c.read, p[:n]...)
	return n, err
}

// alerted reports whether the TLS 1.2 records c read hold an alert, as a
// TLS close is.
func (c *recordingConn) alerted() bool {
	for rec := c.read; len(rec) >= 5; {
		if rec[0] == 21 {
			return true
		}
		rec = rec[min(5+(int(rec[3])<<8|int(rec[4])), len(rec)):]
	}
	return false
}
