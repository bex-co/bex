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
	"crypto/sha1"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// TestWebSocketAnswerOnTheDeployedTraefik is w8-routine/576's actual-proxy
// gate. On bex's Traefik build, behind a web service's chain as in production,
// a WebSocket opens as on Render (go-httpbin.onrender.com, captured 2026-12-30,
// docs/render-artifacts/edge-headers.md § The answer to a WebSocket's
// handshake): the app reads a GET of version 13 with no body and a key of the
// edge's, and the client a 101 that answers its own key, Date, the handshake's
// fields, the app's, cf-cache-status, Server and CF-RAY in that order. A client
// whose handshake is none reads a 400 or a 405 on a kept connection. An app
// that does not take it has its answer passed on whole, its fields by Go's
// canonical names and with no Rndr-Id; so are the names of any other answer to
// an Upgrade. Connection does not count against the 256 header fields, and an
// Upgrade does; a cut-short escape beside one gets the 400 of Render's proxy; and
// an HTTP/1.0 connection is kept after such an answer with a length. bex.58 with the plugin before it fails each of these.
//
// w8-routine/580: the app is offered no extension, reads Go's User-Agent where
// the client names none and the caller's own X-Request-Start or none; the lines
// of a Cookie reach any app as one; and more than 500 fields read as more than
// 256 do. bex.63 with the plugin before it fails each of these.
//
// Opt-in: needs Docker.
func TestWebSocketAnswerOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to open WebSockets through the deployed Traefik build")
	}
	e := &webSocketEdge{asked: make(chan webSocketAsked, 1)}
	_, tlsBase := runWebServiceEdge(t, "websocket-answer", "/next", http.HandlerFunc(e.origin))
	edge, err := url.Parse(tlsBase)
	if err != nil {
		t.Fatal(err)
	}
	e.listener = unreadListener{"websecure", edge.Host, true}
	t.Run("a WebSocket opens", e.testOpens)
	t.Run("a client whose handshake is none", e.testBadHandshake)
	t.Run("an answer that is no 101", e.testAnswers)
	t.Run("an HTTP/1.0 connection, and the count of fields", e.testKeptAndCounted)
	t.Run("what the app reads", e.testAsked)
	t.Run("more fields than the server keeps", e.testManyFields)
}

// testAsked reads what the app reads of the fields Render's edge changes on a
// WebSocket's handshake, and of the same to another protocol and to none.
func (e *webSocketEdge) testAsked(t *testing.T) {
	const offer, stamp = "Sec-WebSocket-Extensions: permessage-deflate; client_max_window_bits", "X-Request-Start: t=1"
	read := func(target string, fields ...string) http.Header {
		// By hand: unreadRequest names a User-Agent.
		request := "GET " + target + " HTTP/1.1\r\nHost: probe.onbex.co\r\nConnection: close\r\n" + strings.Join(fields, "\r\n") + "\r\n\r\n"
		answer, _ := rawExchange(t, e.listener.addr, true, request)
		_, _, _, body := rawAnswerParts(answer)
		var app webSocketAsked
		if err := json.Unmarshal([]byte(body), &app); err != nil {
			t.Fatalf("%q: %q, %v", fields, answer, err)
		}
		return app.Header
	}
	for _, row := range []struct {
		upgrade, agent string
		fields         []string
		offer, stamp   string // what the app reads; "edge" for a time of the edge's
	}{
		{"websocket", "Go-http-client/1.1", nil, "", ""},
		{"websocket", "mine", []string{"User-Agent: mine", offer, stamp}, "", "t=1"},
		{"WebSocket", "Go-http-client/1.1", []string{"User-Agent:", offer}, "", ""},
		{"foo", "", []string{offer, stamp}, "permessage-deflate; client_max_window_bits", "edge"},
		{"", "", []string{offer, stamp}, "permessage-deflate; client_max_window_bits", "edge"},
	} {
		fields := append([]string{"Cookie: a=b", "cookie: c=d"}, row.fields...)
		if row.upgrade != "" {
			fields = append(fields, "Upgrade: "+row.upgrade)
		}
		app := read("/seen", fields...)
		got := app.Get("X-Request-Start")
		if len(got) == 16 {
			got = "edge"
		}
		if app.Get("Sec-WebSocket-Extensions") != row.offer || app.Get("User-Agent") != row.agent || got != row.stamp || !slices.Equal(app["Cookie"], []string{"a=b; c=d"}) {
			t.Errorf("Upgrade %q with %q: the app read %q; want the extensions %q, the User-Agent %q, the X-Request-Start %q and one Cookie",
				row.upgrade, row.fields, app, row.offer, row.agent, row.stamp)
		}
	}
}

func (e *webSocketEdge) testManyFields(t *testing.T) {
	next := unreadRequest("GET /next HTTP/1.1", "Connection: close")
	for _, row := range []struct {
		line   string
		n      int
		status int
	}{
		{"X-H: v", 520, http.StatusBadRequest},
		{"X-H: v", 2500, http.StatusBadRequest},
		{"Connection: x", 520, http.StatusOK},
		{"TE: x", 520, http.StatusOK},
		{"Cookie: a=b", 520, http.StatusOK},
	} {
		answers := unreadExchange(t, e.listener, unreadRequest("GET /long HTTP/1.1", slices.Repeat([]string{row.line}, row.n)...)+next)
		if len(answers) != 2 || answers[0].StatusCode != row.status || answers[1].StatusCode != http.StatusOK {
			t.Errorf("%d lines of %q: %+v; want %d on a kept connection", row.n, row.line, answers, row.status)
		}
	}
}

// webSocketNonce is RFC 6455's own example of a client's Sec-WebSocket-Key.
const webSocketNonce = "dGhlIHNhbXBsZSBub25jZQ=="

var (
	webSocketUpgrade   = []string{"Connection: Upgrade", "Upgrade: websocket"}
	webSocketHandshake = append(slices.Clone(webSocketUpgrade), "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: "+webSocketNonce)
)

func webSocketAccept(key string) string {
	sum := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	return base64.StdEncoding.EncodeToString(sum[:])
}

// webSocketEdge is TestWebSocketAnswerOnTheDeployedTraefik's Traefik, and what
// its app read of each request for a WebSocket it opened.
type webSocketEdge struct {
	listener unreadListener
	asked    chan webSocketAsked
}

type webSocketAsked struct {
	Method string
	Length int64
	Body   string
	Header http.Header
}

// origin is the app: /ws opens a WebSocket, an echo, and the others answer one
// with an image, 3,000 bytes or a page.
func (e *webSocketEdge) origin(rw http.ResponseWriter, req *http.Request) {
	body, _ := io.ReadAll(req.Body)
	got := webSocketAsked{req.Method, req.ContentLength, string(body), req.Header.Clone()}
	switch req.URL.Path {
	case "/ws":
		conn, brw, err := http.NewResponseController(rw).Hijack()
		if err != nil {
			return
		}
		defer func() { _ = conn.Close() }()
		_, _ = brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nX-Zeta: 1\r\nUpgrade: websocket\r\nAlpha: 2\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: " +
			webSocketAccept(req.Header.Get("Sec-WebSocket-Key")) + "\r\n\r\n")
		_ = brw.Flush()
		e.asked <- got
		_, _ = io.Copy(conn, brw)
	case "/seen":
		rw.Header().Set("ETag", `"e"`)
		rw.Header().Set("X-API-Key", "k")
		rw.Header().Set("Content-Type", "image/png") // passed on as it is
		_ = json.NewEncoder(rw).Encode(got)
	case "/long":
		rw.Header().Set("Content-Type", "application/octet-stream")
		rw.Header().Set("Content-Length", "3000")
		if req.URL.RawQuery != "" {
			rw.Header().Set("Server", req.URL.RawQuery)
		}
		_, _ = io.WriteString(rw, strings.Repeat("x", 3000))
	default:
		_, _ = io.WriteString(rw, "next")
	}
}

func (e *webSocketEdge) testOpens(t *testing.T) {
	for _, proto := range []string{"HTTP/1.1", "HTTP/1.0"} {
		func() {
			conn := rawDial(t, e.listener.addr, true)
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			_, _ = io.WriteString(conn, unreadRequest("GET /ws "+proto, webSocketHandshake...))
			br := bufio.NewReader(conn)
			var head strings.Builder
			for !strings.HasSuffix(head.String(), "\r\n\r\n") {
				line, err := br.ReadString('\n')
				if err != nil {
					t.Fatalf("%s: a WebSocket: %q, %v", proto, head.String()+line, err)
				}
				head.WriteString(line)
			}
			status, names, header, _ := rawAnswerParts(head.String())
			want := []string{"Date", "Connection", "Upgrade", "Sec-WebSocket-Accept", "Alpha", "X-Zeta", "cf-cache-status", "Server", "CF-RAY"}
			if status != "HTTP/1.1 101 Switching Protocols" || !slices.Equal(names, want) || header["Sec-WebSocket-Accept"] != webSocketAccept(webSocketNonce) ||
				header["Connection"] != "upgrade" || header["cf-cache-status"] != "DYNAMIC" || header["Server"] != "cloudflare" || !strings.HasSuffix(header["CF-RAY"], "-FRA") {
				t.Errorf("%s: a WebSocket: %q; want a 101 of %q that answers the client's key", proto, head.String(), want)
			}
			app := <-e.asked
			if app.Method != http.MethodGet || app.Header.Get("Sec-WebSocket-Key") == webSocketNonce || app.Header.Get("Cf-Ray") != header["CF-RAY"] {
				t.Errorf("%s: a WebSocket: the app read %+v; want a GET with a key of the edge's and the client's cf-ray", proto, app)
			}
			_, _ = io.WriteString(conn, "ping")
			echo := make([]byte, 4)
			if _, err := io.ReadFull(br, echo); err != nil || string(echo) != "ping" {
				t.Errorf("%s: echo %q, %v; want ping", proto, echo, err)
			}
		}()
	}
}

func (e *webSocketEdge) testBadHandshake(t *testing.T) {
	next := unreadRequest("GET /next HTTP/1.1", "Connection: close")
	for _, row := range []struct {
		what, line string
		fields     []string
		body       string
		status     int
	}{
		{"no key", "GET /ws HTTP/1.1", append(slices.Clone(webSocketUpgrade), "Sec-WebSocket-Version: 13"), "", http.StatusBadRequest},
		{"no version", "GET /ws HTTP/1.1", append(slices.Clone(webSocketUpgrade), "Sec-WebSocket-Key: "+webSocketNonce), "", http.StatusBadRequest},
		{"a POST", "POST /ws HTTP/1.1", append(slices.Clone(webSocketHandshake), "Content-Length: 5"), "hello", http.StatusMethodNotAllowed},
	} {
		answers := unreadExchange(t, e.listener, unreadRequest(row.line, row.fields...)+row.body+next)
		app := <-e.asked
		if len(answers) != 2 || answers[0].StatusCode != row.status || answers[0].Header.Get("Sec-WebSocket-Version") != "13" || answers[0].Header.Get("X-Zeta") != "" {
			t.Errorf("%s: %+v; want %d with version 13, then the next request's answer", row.what, answers, row.status)
		}
		if app.Method != http.MethodGet || app.Body != "" || app.Header.Get("Sec-WebSocket-Version") != "13" {
			t.Errorf("%s: the app read %+v; want a GET of version 13 with no body", row.what, app)
		}
	}
}

func (e *webSocketEdge) testAnswers(t *testing.T) {
	sized := []string{"Date", "Content-Type", "Content-Length", "Connection"}
	for _, row := range []struct {
		what, line string
		fields     []string
		body       string
		want       []string
	}{
		{"a refused WebSocket", "GET /seen HTTP/1.1", webSocketUpgrade, "", []string{"Etag", "X-Api-Key", "cf-cache-status", "Server", "CF-RAY"}},
		{"a refused WebSocket's POST", "POST /seen HTTP/1.1", append(slices.Clone(webSocketHandshake), "Content-Length: 5"), "hello", []string{"Etag", "X-Api-Key", "cf-cache-status", "Server", "CF-RAY"}},
		{"a refused WebSocket's body", "GET /long HTTP/1.1", webSocketHandshake, "", []string{"cf-cache-status", "Server", "CF-RAY"}},
		{"a refused WebSocket of an app with a Server", "GET /long?mine HTTP/1.1", webSocketHandshake, "", []string{"Server", "cf-cache-status", "CF-RAY"}},
		{"another protocol", "GET /seen HTTP/1.1", []string{"Connection: Upgrade", "Upgrade: foo"}, "",
			[]string{"Etag", "Rndr-Id", "Server", "X-Api-Key", "X-Render-Origin-Server", "cf-cache-status", "CF-RAY"}},
	} {
		answer, _ := rawExchange(t, e.listener.addr, true, strings.Replace(unreadRequest(row.line, row.fields...), "Connection: Upgrade", "Connection: close", 1)+row.body)
		status, names, _, body := rawAnswerParts(answer)
		if status != "HTTP/1.1 200 OK" || !slices.Equal(names, slices.Concat(sized, row.want)) {
			t.Errorf("%s: %s %q; want 200 with %q", row.what, status, names, slices.Concat(sized, row.want))
		}
		if strings.Contains(row.line, "/long") {
			if len(body) != 3000 {
				t.Errorf("%s: %d bytes, want the app's 3000", row.what, len(body))
			}
			continue
		}
		var app webSocketAsked
		_ = json.Unmarshal([]byte(body), &app)
		if socket := row.what != "another protocol"; app.Method != http.MethodGet || app.Body != "" || app.Length != 0 || app.Header.Get("Content-Length") != "" ||
			socket != (app.Header.Get("Sec-WebSocket-Version") == "13" && app.Header.Get("Sec-WebSocket-Key") != "") || app.Header.Get("Sec-WebSocket-Key") == webSocketNonce {
			t.Errorf("%s: the app read %+v; want a GET with no body, and a WebSocket's with version 13 and a key of the edge's", row.what, app)
		}
	}
}

func (e *webSocketEdge) testKeptAndCounted(t *testing.T) {
	next := unreadRequest("GET /next HTTP/1.1", "Connection: close")
	for _, protocol := range []string{"websocket", "foo"} {
		for path, want := range map[string]int{"/long": 2, "/next": 1} { // the second goes out with no length
			request := unreadRequest("GET "+path+" HTTP/1.0", "Connection: keep-alive", "Upgrade: "+protocol)
			if answers := unreadExchange(t, e.listener, request+next); len(answers) != want {
				t.Errorf("%s over HTTP/1.0 to %s: %d answers on the connection, want %d", path, protocol, len(answers), want)
			}
		}
		for n, want := range map[int]string{256: "HTTP/1.1 200 OK", 257: "HTTP/1.1 400 Bad Request"} {
			fields := []string{"Connection: close", "Upgrade: " + protocol}
			for i := range n - 3 { // Host, User-Agent and the Upgrade are the others
				fields = append(fields, "X-H"+strconv.Itoa(i)+": v")
			}
			answer, _ := rawExchange(t, e.listener.addr, true, unreadRequest("GET /long HTTP/1.1", fields...))
			if status, _, _, _ := rawAnswerParts(answer); status != want {
				t.Errorf("%d fields, an Upgrade to %s among them, and Connection: %s, want %s", n, protocol, status, want)
			}
		}
		answer, _ := rawExchange(t, e.listener.addr, true, unreadRequest("GET /100% HTTP/1.1", "Connection: close", "Upgrade: "+protocol))
		if status, _, _, body := rawAnswerParts(answer); status != "HTTP/1.1 400 Bad Request" || body != "f\r\n400 Bad Request\r\n0\r\n\r\n" {
			t.Errorf("a cut-short escape and an Upgrade to %s: %q, want the 400 of Render's proxy", protocol, answer)
		}
	}
}
