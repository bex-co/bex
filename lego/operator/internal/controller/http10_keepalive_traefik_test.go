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
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestHTTP10KeepAliveOnTheDeployedTraefik is w8-routine/524's actual-proxy
// gate. On bex's Traefik build, behind the entrypoint sanitizer and a web
// service's redirect as in production, an HTTP/1.0 request that asks for
// keep-alive keeps its connection after an answer of Cloudflare's own, as
// on Render's hosts: port 80's 301 and 307, the 403 to a request with no
// Host, PURGE's 400, error 1000, a method Cloudflare does not pass, a
// control byte's empty 400, too many header fields and, over HTTPS, a
// cut-short escape's 520. The front's pages and the 400 plain HTTP passes
// on for a cut-short escape close it, as does a request that does not ask.
// Over HTTPS the 403 waits for a body still on its way, a chunked one too,
// and keeps the connection once it arrives. The bex.12 build fails it:
// every HTTP/1.0 connection closed.
//
// On a web service's chain (w8-routine/532), an app's answer with a length
// or no body keeps the connection too, as on Render's hosts: a HEAD, a 204,
// a 304, an image, a byte stream, one the app gzipped, the gzip body a
// browser reads, Traefik's empty 502 for an app that closed with no answer
// and Cloudflare's 520 for a malformed interim; one that reaches the client
// with no length, of a type the edge compresses, closes it. bex.20 and the
// plugin before w8-routine/532 fail it: every app answer closed, and the
// 520 does on bex.20 still. Opt-in: needs Docker.
func TestHTTP10KeepAliveOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to send HTTP/1.0 keep-alive requests to the deployed Traefik build")
	}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		_ = json.NewEncoder(rw).Encode(req.Header)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "http10-keepalive", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/ready?wait=1", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	t.Run("Cloudflare's own answers", func(t *testing.T) { testHTTP10KeepAliveAnswers(t, base, tlsBase) })
	t.Run("a body still on its way", func(t *testing.T) { testHTTP10KeepAliveBodyOnItsWay(t, base, tlsBase) })
	t.Run("a chunked body without keep-alive", func(t *testing.T) { testHTTP10ChunkedBodyLinger(t, tlsBase) })
	t.Run("a web service's answers", testHTTP10KeepAliveWebService)
}

// testHTTP10KeepAliveWebService sends each row over HTTPS to a web
// service's chain as in production, the redirect, the edge's compression
// and the origin-server instance, and the request behind it on the same
// connection, as w8-routine/532 read each on Render's hosts on 2026-12-26.
func testHTTP10KeepAliveWebService(t *testing.T) {
	probe := framingProbeOrigin()
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/204":
			rw.WriteHeader(http.StatusNoContent)
		case "/304":
			rw.WriteHeader(http.StatusNotModified)
		case "/stream":
			_, _ = io.WriteString(rw, "a")
			_ = http.NewResponseController(rw).Flush()
			_, _ = io.WriteString(rw, "b")
		case "/final/102", "/no-answer":
			conn, buf, err := http.NewResponseController(rw).Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			defer func() { _ = conn.Close() }()
			if req.URL.Path == "/no-answer" {
				return
			}
			_, _ = fmt.Fprintf(buf, gunicornFinal, http.StatusProcessing)
			_ = buf.Flush()
			_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			_, _ = io.Copy(io.Discard, conn)
		case "/next":
			_, _ = io.WriteString(rw, "next")
		default:
			probe(rw, req)
		}
	})
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec, "probe-origin-server": originServerSpec(true)})
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "http10-keepalive-web", chain: slices.Concat([]string{"probe-https"}, names, []string{"probe-origin-server"}),
		middlewares: middlewares, tls: true, readyPath: "/next", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	const ka, next = keepAliveHeader, "GET /next HTTP/1.1\r\nHost: probe.onbex.co\r\n\r\n"
	for _, row := range []struct {
		method, path, header, status string
		kept                         bool
	}{
		// No length: a type the edge compresses, or a stream.
		{"GET", "/json", ka, "200 OK", false},
		{"GET", "/html", ka, "200 OK", false},
		{"GET", "/html", ka + "Accept-Encoding: identity\r\n", "200 OK", false},
		{"GET", "/html", ka + "Accept-Encoding: gzip\r\n", "200 OK", false},
		{"GET", "/empty", ka, "200 OK", false},
		{"GET", "/uvicorn-empty", ka, "200 OK", false},
		{"GET", "/stream", ka, "200 OK", false},
		// A length, or no body.
		{"HEAD", "/html", ka, "200 OK", true},
		{"GET", "/png", ka, "200 OK", true},
		{"HEAD", "/png", ka, "200 OK", true},
		{"GET", "/bytes", ka + "Accept-Encoding: gzip\r\n", "200 OK", true},
		{"GET", "/gzip", ka + "Accept-Encoding: gzip\r\n", "200 OK", true},
		{"GET", "/html", ka + "Accept-Encoding: gzip, deflate, br, zstd\r\n", "200 OK", true},
		{"GET", "/204", ka, "204 No Content", true},
		{"GET", "/304", ka, "304 Not Modified", true},
		{"GET", "/no-answer", ka, "502 Bad Gateway", true},
		{"GET", "/final/102", ka, "520 <none>", true},
		// A request that does not ask, or asks to close.
		{"GET", "/png", "", "200 OK", false},
		{"GET", "/png", "Connection: keep-alive, close\r\n", "200 OK", false},
	} {
		what := row.method + " " + row.path + " with " + strings.TrimSuffix(strings.ReplaceAll(row.header, "\r\n", ", "), ", ")
		answers, closed := keepAliveExchange(t, tlsBase, row.method+" "+row.path+" HTTP/1.0\r\nHost: probe.onbex.co\r\n"+row.header+"\r\n", next)
		if len(answers) == 0 {
			t.Errorf("%s: no answer", what)
			continue
		}
		connection := "close"
		if row.kept {
			connection = "keep-alive"
		}
		if a := answers[0]; a.status != "HTTP/1.1 "+row.status || !slices.Equal(a.connection, []string{connection}) {
			t.Errorf("%s: %q with Connection %q (%q), want %q with %q", what, a.status, a.connection, a.names, "HTTP/1.1 "+row.status, connection)
		}
		if served := len(answers) == 2 && answers[1].status == "HTTP/1.1 200 OK"; served != row.kept || row.kept && closed {
			t.Errorf("%s: the next request on the connection was served: %v, the connection closed after it: %v; want served %v", what, served, closed, row.kept)
		}
	}
}

// keepAliveHeader is the field an HTTP/1.0 request asks for keep-alive with,
// and keepAliveNext the request sent behind it on the same connection.
const (
	keepAliveHeader = "Connection: keep-alive\r\n"
	keepAliveNext   = "GET /next HTTP/1.1\r\nHost: probe.onbex.co\r\n\r\n"
)

// testHTTP10KeepAliveAnswers sends each row to port 80 (base) and HTTPS
// (tlsBase), and the request behind it on the same connection.
func testHTTP10KeepAliveAnswers(t *testing.T, base, tlsBase string) {
	const ka, next = keepAliveHeader, keepAliveNext
	fields := ""
	for i := range 256 {
		fields += "X-F" + strconv.Itoa(i) + ": v\r\n"
	}
	for _, way := range []struct {
		name, base, next string
	}{
		{"port 80", base, "301 Moved Permanently"},
		{"HTTPS", tlsBase, "200 OK"},
	} {
		https := way.base == tlsBase
		// What a request that names its host gets: port 80's redirect, or
		// the app's answer over HTTPS.
		get, post := "301 Moved Permanently", "307 Temporary Redirect"
		if https {
			get, post = "200 OK", "200 OK"
		}
		cut := "400 Bad Request"
		if https {
			cut = "520 <none>"
		}
		for _, row := range []struct {
			what, request, status string
			kept                  bool
		}{
			// Port 80's redirect, and over HTTPS the app's answer with a
			// length (w8-routine/532).
			{"GET", "GET /x HTTP/1.0\r\nHost: probe.onbex.co\r\n" + ka + "\r\n", get, true},
			{"POST", "POST /x HTTP/1.0\r\nHost: probe.onbex.co\r\n" + ka + "Content-Length: 3\r\n\r\na=1", post, true},
			{"GET with Keep-Alive", "GET /x HTTP/1.0\r\nHost: probe.onbex.co\r\nConnection: Keep-Alive\r\n\r\n", get, true},
			{"GET with no keep-alive", "GET /x HTTP/1.0\r\nHost: probe.onbex.co\r\n\r\n", get, false},
			{"GET with keep-alive, close", "GET /x HTTP/1.0\r\nHost: probe.onbex.co\r\nConnection: keep-alive, close\r\n\r\n", get, false},
			{"no Host", "GET /x HTTP/1.0\r\n" + ka + "\r\n", "403 Forbidden", true},
			{"no Host, a body sent", "POST /x HTTP/1.0\r\n" + ka + "Content-Length: 3\r\n\r\na=1", "403 Forbidden", true},
			{"no Host, an absolute-form target", "GET http://probe.onbex.co/x HTTP/1.0\r\n" + ka + "\r\n", "403 Forbidden", true},
			{"no Host, no keep-alive", "GET /x HTTP/1.0\r\n\r\n", "403 Forbidden", false},
			{"PURGE", "PURGE /x HTTP/1.0\r\nHost: probe.onbex.co\r\n" + ka + "\r\n", "400 Bad Request", true},
			{"a CDN-Loop past 16", "GET /x HTTP/1.0\r\nHost: probe.onbex.co\r\nCDN-Loop: cloudflare; loops=16\r\n" + ka + "\r\n", "403 Forbidden", true},
			{"FOO", "FOO /x HTTP/1.0\r\nHost: probe.onbex.co\r\n" + ka + "\r\n", "405 Method Not Allowed", true},
			{"a control byte in a value", "GET /x HTTP/1.0\r\nHost: probe.onbex.co\r\nX-V: a\x01b\r\n" + ka + "\r\n", "400 Bad Request", true},
			{"257 header fields", "GET /x HTTP/1.0\r\nHost: probe.onbex.co\r\n" + fields + ka + "\r\n", "400 Bad Request", true},
			{"a cut-short escape", "GET /100% HTTP/1.0\r\nHost: probe.onbex.co\r\n" + ka + "\r\n", cut, https},
			{"the 400 page", "GET /%zz HTTP/1.0\r\nHost: probe.onbex.co\r\n" + ka + "\r\n", "400 Bad Request", false},
			{"TRACE", "TRACE /x HTTP/1.0\r\nHost: probe.onbex.co\r\n" + ka + "\r\n", "405 Method Not Allowed", false},
		} {
			what := way.name + ": " + row.what
			answers, closed := keepAliveExchange(t, way.base, row.request, next)
			if len(answers) == 0 {
				t.Errorf("%s: no answer", what)
				continue
			}
			a := answers[0]
			connection := "close"
			if row.kept {
				connection = "keep-alive"
			}
			if a.status != "HTTP/1.1 "+row.status || !slices.Equal(a.connection, []string{connection}) {
				t.Errorf("%s: %q with Connection %q, want %q with %q", what, a.status, a.connection, "HTTP/1.1 "+row.status, connection)
			}
			if served := len(answers) == 2 && answers[1].status == "HTTP/1.1 "+way.next; served != row.kept {
				t.Errorf("%s: the next request on the connection was served: %v, want %v", what, served, row.kept)
			}
			if row.kept && closed {
				t.Errorf("%s: the edge closed the connection after the next answer", what)
			}
			for i, a := range answers {
				var seen http.Header
				if json.Unmarshal(a.body, &seen) == nil && len(seen.Values("Connection")) != 0 {
					t.Errorf("%s: answer %d: the app saw Connection %q, want none", what, i+1, seen.Values("Connection"))
				}
			}
		}
		// The kept 301, and over HTTPS the app's kept answer, names the
		// connection where the HTTP/1.1 one does, and the kept 403 where the
		// one that closes does.
		pairs := [][2]string{
			{"GET /x HTTP/1.0\r\n" + ka + "\r\n", "GET /x HTTP/1.0\r\n\r\n"},
			{"GET /x HTTP/1.0\r\nHost: probe.onbex.co\r\n" + ka + "\r\n", "GET /x HTTP/1.1\r\nHost: probe.onbex.co\r\n\r\n"},
		}
		for _, pair := range pairs {
			kept, _ := keepAliveExchange(t, way.base, pair[0])
			other, _ := keepAliveExchange(t, way.base, pair[1])
			if len(kept) != 1 || len(other) != 1 || !slices.Equal(kept[0].names, other[0].names) {
				t.Errorf("%s: %q's header %v, want %q's %v", way.name, keepAliveLine(pair[0]), keepAliveNames(kept), keepAliveLine(pair[1]), keepAliveNames(other))
			}
		}
	}
}

// testHTTP10KeepAliveBodyOnItsWay: over HTTPS the 403 waits for the rest of
// a body, a chunked one too; once it arrives the next request is served, and
// with none of it the connection ends after the 5 s linger. Over plain HTTP
// it ends at once.
func testHTTP10KeepAliveBodyOnItsWay(t *testing.T, base, tlsBase string) {
	const ka, next = keepAliveHeader, keepAliveNext
	for _, way := range []struct {
		name, base string
		linger     bool
	}{{"port 80", base, false}, {"HTTPS", tlsBase, true}} {
		for _, row := range []struct{ what, request, rest string }{
			{"a declared body", "POST /x HTTP/1.0\r\n" + ka + "Content-Length: 3\r\n\r\n", "a=1"},
			{"a chunked body", "POST /x HTTP/1.0\r\n" + ka + "Transfer-Encoding: chunked\r\n\r\n", "3\r\na=1\r\n0\r\n\r\n"},
		} {
			for _, sent := range []bool{true, false} {
				what := way.name + ": " + row.what
				if !sent {
					what += " never sent"
				}
				conn, br := keepAliveDial(t, way.base)
				start := time.Now()
				_, _ = io.WriteString(conn, row.request)
				resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
				if err != nil {
					t.Fatalf("%s: %v", what, err)
				}
				_, _ = io.Copy(io.Discard, resp.Body)
				if resp.StatusCode != http.StatusForbidden || resp.Header.Get("Connection") != "keep-alive" || time.Since(start) > 2*time.Second {
					t.Errorf("%s: %d with Connection %q after %v, want the 403 with keep-alive at once", what, resp.StatusCode, resp.Header.Get("Connection"), time.Since(start))
				}
				if sent {
					time.Sleep(500 * time.Millisecond)
					_, _ = io.WriteString(conn, row.rest+next)
				}
				nextResp, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
				after := time.Since(start)
				switch {
				case way.linger && sent:
					if err != nil || nextResp.StatusCode != http.StatusOK {
						t.Errorf("%s: the next request after the rest of the body: %v, want the app's 200", what, err)
					}
				case way.linger:
					if err == nil || after < 4*time.Second || after > 8*time.Second {
						t.Errorf("%s: the connection ended after %v (%v), want after the 5 s linger", what, after, err)
					}
				default:
					if err == nil || after > 2*time.Second {
						t.Errorf("%s: the connection ended after %v (%v), want at once", what, after, err)
					}
				}
				_ = conn.Close()
			}
		}
	}

}

// testHTTP10ChunkedBodyLinger: over HTTPS, a request that does not ask for
// keep-alive: the 403 waits for a chunked body as for a declared one, and
// ends the connection once it arrives, or after the linger.
func testHTTP10ChunkedBodyLinger(t *testing.T, tlsBase string) {
	for _, sent := range []bool{true, false} {
		conn, br := keepAliveDial(t, tlsBase)
		start := time.Now()
		_, _ = io.WriteString(conn, "POST /x HTTP/1.0\r\nTransfer-Encoding: chunked\r\n\r\n")
		resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		if sent {
			time.Sleep(500 * time.Millisecond)
			_, _ = io.WriteString(conn, "3\r\na=1\r\n0\r\n\r\n")
		}
		_, err = br.ReadByte()
		after := time.Since(start)
		if want := map[bool]string{true: "at once after the body", false: "after the 5 s linger"}[sent]; err == nil || resp.StatusCode != http.StatusForbidden ||
			sent && after > 2*time.Second || !sent && (after < 4*time.Second || after > 8*time.Second) {
			t.Errorf("HTTPS: no keep-alive, a chunked body (sent %v): %d, the connection ended after %v (%v), want the 403 and the end %s", sent, resp.StatusCode, after, err, want)
		}
		_ = conn.Close()
	}
}

// keepAliveAnswer is one answer read off the wire: its status line, its
// header field names in order, its header, its Connection values as sent,
// which http.ReadResponse drops for "close", and its body.
type keepAliveAnswer struct {
	status     string
	names      []string
	header     http.Header
	connection []string
	body       []byte
}

// keepAliveDial opens a connection to base, over TLS (HTTP/1.1 by ALPN)
// for https.
func keepAliveDial(t *testing.T, base string) (net.Conn, *bufio.Reader) {
	t.Helper()
	scheme, host, _ := strings.Cut(base, "://")
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	var conn net.Conn
	var err error
	if scheme == "https" {
		conn, err = tls.DialWithDialer(dialer, "tcp", host, &tls.Config{InsecureSkipVerify: true, NextProtos: []string{"http/1.1"}})
	} else {
		conn, err = dialer.Dial("tcp", host)
	}
	if err != nil {
		t.Fatal(err)
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	return conn, bufio.NewReader(conn)
}

// keepAliveExchange sends each request in reqs on one connection to base,
// one after the answer to the other, and reads the answers until one does
// not come. closed reports whether the edge closed the connection after the
// last answer it read.
func keepAliveExchange(t *testing.T, base string, reqs ...string) (answers []keepAliveAnswer, closed bool) {
	t.Helper()
	conn, _ := keepAliveDial(t, base)
	defer func() { _ = conn.Close() }()
	var raw bytes.Buffer
	br := bufio.NewReader(io.TeeReader(conn, &raw))
	for _, req := range reqs {
		raw.Reset()
		if _, err := io.WriteString(conn, req); err != nil {
			return answers, true
		}
		resp, err := http.ReadResponse(br, &http.Request{Method: strings.Fields(req)[0]})
		if err != nil {
			return answers, true
		}
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			t.Fatalf("%q: reading the body: %v", keepAliveLine(req), err)
		}
		head, _, _ := strings.Cut(raw.String(), "\r\n\r\n")
		lines := strings.Split(head, "\r\n")
		answer := keepAliveAnswer{status: lines[0], header: resp.Header, body: body}
		for _, line := range lines[1:] {
			name, value, _ := strings.Cut(line, ":")
			answer.names = append(answer.names, name)
			if http.CanonicalHeaderKey(name) == "Connection" {
				answer.connection = append(answer.connection, strings.TrimSpace(value))
			}
		}
		answers = append(answers, answer)
	}
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err := br.ReadByte()
	timeout, isNetErr := errors.AsType[net.Error](err)
	return answers, err != nil && (!isNetErr || !timeout.Timeout())
}

// keepAliveLine is a request's request line.
func keepAliveLine(req string) string {
	line, _, _ := strings.Cut(req, "\r\n")
	return line
}

// keepAliveNames is the header field names of each answer.
func keepAliveNames(answers []keepAliveAnswer) [][]string {
	out := make([][]string, len(answers))
	for i, a := range answers {
		out[i] = a.names
	}
	return out
}
