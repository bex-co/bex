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
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
)

// TestRefusalsAndABodyOnItsWayOnTheDeployedTraefik is w8-routine/533's
// actual-proxy gate. On bex's Traefik build, behind the entrypoint sanitizer
// and a web service's redirect as in production, Cloudflare's own refusals
// end their connection as on Render's hosts when the request's body is
// still on its way, over HTTP/1.1 and over HTTP/1.0 that asks for
// keep-alive, on port 80 and over HTTPS: PURGE's 400 comes at once with
// "Connection: keep-alive" and the connection then ends, unless the whole
// body came with the request; error 1000, the 405 to a method Cloudflare
// does not pass, the empty 400 to too many header fields and, over HTTPS,
// the 520 of a cut-short escape come once the body has arrived and keep
// the connection. A client that waits for "100 Continue" reads it first,
// ahead of each (w8-routine/534). bex.22 fails it: PURGE waited for the
// body over HTTP/1.1, the others came at once and closed over HTTP/1.0,
// and to a client that waits for "100 Continue" they came at once with no
// 100 and closed; bex.23 wrote PURGE's 400 no 100 and "Connection: close".
//
// Port 80's redirect and each of the answers that wait for the body read it
// to its end past 8 MiB too, as Render's do after the last byte of 16 MiB
// (w8-routine/545): the edge plugin before c57029f8b1 read 8 MiB, answered
// and ended the connection, and bex.33's own answers did too. Opt-in: needs
// Docker.
func TestRefusalsAndABodyOnItsWayOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to send refused requests with a body on its way to the deployed Traefik build")
	}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		_ = json.NewEncoder(rw).Encode(req.Header)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "refusal-body", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/ready?wait=1", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	fields := ""
	for i := range 256 {
		fields += "X-F" + strconv.Itoa(i) + ": v\r\n"
	}
	const host, cl = "Host: probe.onbex.co\r\n", "Content-Length: 3\r\n"
	for _, way := range []struct {
		name, base string
		https      bool
	}{{"port 80", base, false}, {"HTTPS", tlsBase, true}} {
		for _, version := range []string{"HTTP/1.1", "HTTP/1.0"} {
			head := func(method, target string) string {
				h := method + " " + target + " " + version + "\r\n" + host
				if version == "HTTP/1.0" {
					h += keepAliveHeader
				}
				return h
			}
			type row struct {
				what, request, status string
				waits                 bool
			}
			rows := []row{
				{"PURGE", head("PURGE", "/x"), "400", false},
				{"a PURGE the server answers", head("PURGE", "/%e"), "400", false},
				{"a CDN-Loop past 16", head("POST", "/x") + "CDN-Loop: cloudflare; loops=16\r\n", "403", true},
				{"a CDN-Loop past 16 the server answers", head("POST", "/%e") + "CDN-Loop: cloudflare; loops=16\r\n", "403", true},
				{"FOO", head("FOO", "/x"), "405", true},
				{"257 header fields", head("POST", "/x") + fields, "400", true},
				{"257 header fields the server answers", head("POST", "/%e") + fields, "400", true},
			}
			if way.https {
				rows = append(rows, row{"a cut-short escape", head("POST", "/%e"), "520", true})
			} else if version == "HTTP/1.1" { // over HTTP/1.0 its 400 closes the connection
				rows = append(rows, row{"a cut-short escape", head("POST", "/%e"), "400", true})
			}
			for _, row := range rows {
				what := way.name + ", " + version + ": " + row.what
				want := refusalBodyAnswer{row.status, "keep-alive", !row.waits, false, row.waits, ""}
				if got := refusalBodyExchange(t, way.base, row.request+cl+"\r\n", "abc"); got != want {
					t.Errorf("%s, the body on its way: %+v, want %+v", what, got, want)
				}
				want = refusalBodyAnswer{row.status, "keep-alive", true, false, true, ""}
				if got := refusalBodyExchange(t, way.base, row.request+cl+"\r\nabc", ""); got != want {
					t.Errorf("%s, the whole body: %+v, want %+v", what, got, want)
				}
				if version == "HTTP/1.0" {
					continue
				}
				// A client that waits for "100 Continue" reads it first,
				// ahead of PURGE's 400 too, which then ends the connection
				// at once (w8-routine/534).
				want = refusalBodyAnswer{row.status, "keep-alive", !row.waits, true, row.waits, ""}
				if got := refusalBodyExchange(t, way.base, row.request+"Expect: 100-continue\r\n"+cl+"\r\n", "abc"); got != want {
					t.Errorf("%s, 100-continue: %+v, want %+v", what, got, want)
				}
			}
		}
		// A body past 8 MiB, its last byte sent after a pause: each answer
		// comes once it has arrived, and keeps the connection.
		const size = 9 << 20
		body := "Content-Length: " + strconv.Itoa(size) + "\r\n\r\n" + strings.Repeat("a", size-1)
		head := func(method, target string) string {
			return method + " " + target + " HTTP/1.1\r\n" + host
		}
		rows := []struct{ what, request, status string }{
			{"FOO", head("FOO", "/x"), "405"},
			{"a CDN-Loop past 16", head("POST", "/x") + "CDN-Loop: cloudflare; loops=16\r\n", "403"},
			{"a CDN-Loop past 16 the server answers", head("POST", "/%e") + "CDN-Loop: cloudflare; loops=16\r\n", "403"},
			{"257 header fields", head("POST", "/x") + fields, "400"},
			{"257 header fields the server answers", head("POST", "/%e") + fields, "400"},
		}
		if way.https {
			rows = append(rows, struct{ what, request, status string }{"a cut-short escape", head("POST", "/%e"), "520"})
		} else {
			rows = append(rows, struct{ what, request, status string }{"the redirect", head("POST", "/x"), "307"},
				struct{ what, request, status string }{"a cut-short escape", head("POST", "/%e"), "400"})
		}
		for _, row := range rows {
			want := refusalBodyAnswer{row.status, "keep-alive", false, false, true, ""}
			if got := refusalBodyExchange(t, way.base, row.request+body, "a"); got != want {
				t.Errorf("%s: %s, 9 MiB: %+v, want %+v", way.name, row.what, got, want)
			}
		}
	}
}

// TestHTTP2RefusalsAndABodyOnItsWayOnTheDeployedTraefik is
// w8-routine/553's actual-proxy gate. On bex's Traefik build, behind the
// entrypoint sanitizer and a web service's redirect as in production,
// Cloudflare's own refusals answer an HTTP/2 stream whose body is still on
// its way as Render's hosts do: error 1000, the 405 to a method Cloudflare
// does not pass, the empty 400 to too many header fields and the 520 of a
// cut-short escape only once the body has arrived, past 8 MiB too, and
// PURGE's 400 and the front's pages at once, each with the connection serving
// its next stream. None of them, and no app's answer, comes after a "100
// Continue" to a client that asks for one. The edge plugin before it answered
// each at once, as did bex.40 its own, and wrote an app's answer a 100.
//
// An answer that comes at once lets the rest of the body come, past the
// window the stream began with too, and no frame resets the stream
// (w8-routine/561); bex.48 reset it with NO_ERROR, and with STREAM_CLOSED for
// each DATA sent after that.
//
// A control byte in a field's value reads as one of those answers too, by the
// field it is in, or is left out with a field Cloudflare drops, and a NUL or a
// line end resets the stream alone (w8-routine/566). bex.51 reset the stream
// for each and ended the connection once the body came.
//
// The fields of an HTTP/1 connection and those whose name a name may not be
// are left out, so the app is served without them, and an unknown transfer
// coding, one beside a Content-Length, a request that names no path or no host
// and a body that is not as long as it declares read the front's pages
// (w8-routine/569). bex.53 answered the first with a 400 of Go's own, reset the
// stream for most of the others, and ended the connection for a frame on a
// stream no request opened.
//
// The first fault of a request answers it, and its body is whole at its
// Content-Length (testFirstFaultAndWholeBody). bex.56 fails those rows.
// Opt-in: needs Docker.
func TestHTTP2RefusalsAndABodyOnItsWayOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to send refused HTTP/2 requests with a body on its way to the deployed Traefik build")
	}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		_, _ = io.Copy(io.Discard, req.Body)
		if req.URL.Path == "/slow" {
			select {
			case <-req.Context().Done():
			case <-time.After(1500 * time.Millisecond):
			}
		}
		var got []string
		for _, name := range []string{"Connection", "Keep-Alive", "Proxy-Connection", "Te", "Transfer-Encoding", "Upgrade", "X Named", "X-Named"} {
			if _, ok := req.Header[name]; ok {
				got = append(got, name)
			}
		}
		rw.Header().Set("X-Got", strings.Join(got, ","))
		_, _ = io.WriteString(rw, "app")
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "refusal-h2", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/ready?wait=1", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	loop := []string{"cdn-loop", "cloudflare; loops=16"}
	fields := make([]string, 0, 2*257)
	for i := range 257 {
		fields = append(fields, "x-f"+strconv.Itoa(i), "v")
	}
	const size = 9 << 20
	for _, row := range []struct {
		what, method, path string
		header             []string
		status             string
		waits              bool
	}{
		{"PURGE", "PURGE", "/x", nil, "400", false},
		{"a PURGE the server answers", "PURGE", "/%e", nil, "400", false},
		{"TRACE", "TRACE", "/x", nil, "405", false},
		{"a NUL in the path", "POST", "/a%00b", nil, "400", false},
		{"a bad escape the server answers", "POST", "/%zz", nil, "400", false},
		{"a CDN-Loop past 16", "POST", "/x", loop, "403", true},
		{"a CDN-Loop past 16 the server answers", "POST", "/%e", loop, "403", true},
		{"FOO", "FOO", "/x", nil, "405", true},
		{"257 header fields", "POST", "/x", fields, "400", true},
		{"257 header fields the server answers", "POST", "/%e", fields, "400", true},
		{"a cut-short escape", "POST", "/%e", nil, "520", true},
		{"an app's answer", "POST", "/x", nil, "200", true},
		{"a control byte in a value", "POST", "/x", []string{"x-v", "a\x01b"}, "400", false},
		{"a control byte in the path", "POST", "/x\x01", nil, "400", false},
		{"a control byte in a Host", "POST", "/x", []string{"host", "probe.onbex.co\x01"}, "400", false},
		{"a control byte in a Transfer-Encoding", "POST", "/x", []string{"transfer-encoding", "chunked\x01"}, "501", false},
		{"a control byte in TE", "POST", "/x", []string{"te", "trailers\x01"}, "200", true},
		{"a NUL in a value", "POST", "/x", []string{"x-v", "a\x00b"}, h2StreamReset, false},
		{"a line end in a value", "POST", "/x", []string{"x-v", "a\nb"}, h2StreamReset, false},
		{"a Connection", "POST", "/x", []string{"connection", "close"}, "200", true},
		{"a space in a name", "POST", "/x", []string{"x y", "1"}, "200", true},
		{"an upper-case name", "POST", "/x", []string{"X-V", "1"}, h2StreamReset, false},
		{"an unknown transfer coding", "POST", "/x", []string{"transfer-encoding", "gzip"}, "501", false},
		{"a transfer coding beside a length", "POST", "/x", []string{"transfer-encoding", "chunked"}, "400", false},
		{"no path", "POST", "", nil, "400", false},
		{"a Host that is none", "POST", "/x", []string{"host", "a b"}, "400", false},
		{"a Host's name with a space", "POST", "/x", []string{"host ", "other.onbex.co"}, "400", false},
	} {
		expect := append([]string{"expect", "100-continue"}, row.header...)
		early := ""
		if !row.waits {
			early = row.status
		}
		if at, after := h2BodyExchange(t, tlsBase, row.method, row.path, row.header, 3); at != early || after != row.status {
			t.Errorf("%s: %q before its body's end and %q after it, want %q and %q", row.what, at, after, early, row.status)
		}
		if at, after := h2BodyExchange(t, tlsBase, row.method, row.path, expect, 3); at != early || after != row.status {
			t.Errorf("%s, 100-continue: %q before its body's end and %q after it, want %q and %q", row.what, at, after, early, row.status)
		}
		if row.status == h2StreamReset {
			continue // a client sends little of a body after a reset
		}
		if at, after := h2BodyExchange(t, tlsBase, row.method, row.path, row.header, size); at != early || after != row.status {
			t.Errorf("%s, 9 MiB: %q before its body's end and %q after it, want %q and %q", row.what, at, after, early, row.status)
		}
	}
	// A body of 3 bytes that is not as long as it declares.
	for length, early := range map[string]string{"1": "400", "5": ""} {
		for _, method := range []string{"POST", "FOO"} {
			if at, after := h2BodyExchange(t, tlsBase, method, "/x", []string{"content-length", length}, 3); at != early || after != "400" {
				t.Errorf("%s, 3 bytes for %s: %q before its body's end and %q after it, want %q and 400", method, length, at, after, early)
			}
		}
	}
	// What the app reads of a request that copies an HTTP/1 one's fields, on a
	// connection that sent frames on streams no request opened.
	c := h2Dial(t, tlsBase)
	defer func() { _ = c.conn.Close() }()
	if err := errors.Join(c.fr.WriteData(5, true, []byte("abc")), c.fr.WriteRSTStream(7, http2.ErrCodeCancel), c.fr.WriteWindowUpdate(9, 1)); err != nil {
		t.Fatal(err)
	}
	c.request(t, 1, true, "GET", "/x", "connection", "keep-alive, x-named", "keep-alive", "timeout=5", "proxy-connection", "keep-alive",
		"te", "trailers", "transfer-encoding", "chunked", "upgrade", "h2c", "x named", "1", "x-named", "1")
	got := map[string]string{}
	for _, hf := range c.answer(t, 1, "a request with an HTTP/1 one's fields") {
		got[hf.Name] = hf.Value
	}
	if got[":status"] != "200" || got["x-got"] != "X-Named" {
		t.Errorf("a request with an HTTP/1 one's fields: status %s, and the app read %q, want 200 and X-Named alone", got[":status"], got["x-got"])
	}
	testFirstFaultAndWholeBody(t, tlsBase)
}

// h2StreamReset is what h2BodyExchange gives for a request the edge answers
// with a reset of its stream alone.
const h2StreamReset = "PROTOCOL_ERROR"

// h2BodyExchange sends a request with a body of size bytes to tlsBase over
// HTTP/2, all but the last byte at once, that byte half a second later, and
// then a PURGE on the next stream, which must be answered. The request declares
// that size, unless header has a content-length. A window that
// stays shut on the body, or a connection that ends, fails the test. It
// returns the statuses that came before the last byte was sent, joined by a
// space, a 100 among them, and every status of the request; a reset of its
// stream reads as one, by its error code.
func h2BodyExchange(t *testing.T, tlsBase, method, path string, header []string, size int) (early, all string) {
	t.Helper()
	c := h2Dial(t, tlsBase)
	defer func() { _ = c.conn.Close() }()
	type event struct {
		stream uint32
		status string // of a HEADERS frame
		window uint32 // of a WINDOW_UPDATE frame
		reset  string // of a RST_STREAM frame
		err    error
	}
	events := make(chan event, 64)
	go func() {
		for {
			f, err := c.fr.ReadFrame()
			if err != nil {
				events <- event{err: err}
				return
			}
			switch f := f.(type) {
			case *http2.MetaHeadersFrame:
				events <- event{stream: f.StreamID, status: f.PseudoValue("status")}
			case *http2.WindowUpdateFrame:
				events <- event{stream: f.StreamID, window: f.Increment}
			case *http2.RSTStreamFrame:
				events <- event{stream: f.StreamID, reset: f.ErrCode.String()}
			}
		}
	}()
	var statuses []string
	next := false
	// The windows an HTTP/2 connection and a stream start with.
	windows := map[uint32]int{0: 65535, 1: 65535}
	read := func(timeout time.Duration) bool {
		select {
		case e := <-events:
			switch {
			case e.err != nil:
				t.Fatalf("%s %s: %v", method, path, e.err)
			case e.reset != "" && e.stream != 1:
				t.Errorf("%s %s: stream %d reset with %s", method, path, e.stream, e.reset)
			case e.window > 0:
				windows[e.stream] += int(e.window)
			case e.stream == 1:
				statuses = append(statuses, e.status+e.reset)
			case e.stream == 3:
				next = true
			}
			return true
		case <-time.After(timeout):
			return false
		}
	}
	send := func(n int, end bool) {
		for n > 0 {
			chunk := min(n, 16384, windows[0], windows[1])
			if chunk == 0 {
				if !read(5 * time.Second) {
					t.Errorf("%s %s: no window for the last %d bytes of the body", method, path, n)
					return
				}
				continue
			}
			n -= chunk
			windows[0], windows[1] = windows[0]-chunk, windows[1]-chunk
			if err := c.fr.WriteData(1, end && n == 0, make([]byte, chunk)); err != nil {
				t.Fatalf("%s %s: sending the body: %v", method, path, err)
			}
		}
	}
	if !slices.Contains(header, "content-length") {
		header = append([]string{"content-length", strconv.Itoa(size)}, header...)
	}
	c.request(t, 1, false, method, path, header...)
	send(size-1, false)
	for deadline := time.Now().Add(500 * time.Millisecond); read(time.Until(deadline)); {
	}
	early = strings.Join(statuses, " ")
	send(1, true)
	c.request(t, 3, true, "PURGE", "/x")
	for (len(statuses) == 0 || statuses[len(statuses)-1] == "100" || !next) && read(5*time.Second) {
	}
	if !next {
		t.Errorf("%s %s: the connection's next stream got no answer", method, path)
	}
	return early, strings.Join(statuses, " ")
}

// refusalBodyAnswer is what refusalBodyExchange read.
type refusalBodyAnswer struct {
	status, connection string
	// early: the answer came before the rest of the body was sent;
	// continued: a 100 Continue came before it too; kept: the connection
	// then served the next request.
	early, continued, kept bool
	// body is a 200's body, the app's.
	body string
}

// refusalBodyExchange sends request on a new connection to base, waits
// half a second for an answer, sends rest and the next request, and reads
// the answer, if it has not come, and the next one. A 100 Continue after
// the rest was sent, or one that carries a field, fails the test.
func refusalBodyExchange(t *testing.T, base, request, rest string) (a refusalBodyAnswer) {
	t.Helper()
	conn, br := keepAliveDial(t, base)
	defer func() { _ = conn.Close() }()
	method := strings.Fields(request)[0]
	sent := false
	final := func() (*http.Response, error) {
		for {
			resp, err := http.ReadResponse(br, &http.Request{Method: method})
			if err != nil || resp.StatusCode != http.StatusContinue {
				return resp, err
			}
			if sent || len(resp.Header) > 0 {
				t.Errorf("%q: a 100 Continue with %v, after the rest was sent: %v", keepAliveLine(request), resp.Header, sent)
			}
			a.continued = true
		}
	}
	// A request the edge stops reading partway fails to send whole, and
	// its answer has come.
	_, sendErr := io.WriteString(conn, request)
	_ = conn.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	resp, err := final()
	switch {
	case err == nil:
		a.early = true
	case sendErr != nil:
		t.Fatalf("%q: sending it: %v, and no answer: %v", keepAliveLine(request), sendErr, err)
	case !errors.Is(err, os.ErrDeadlineExceeded):
		t.Fatalf("%q: %v", keepAliveLine(request), err)
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	sent = true
	if _, err := io.WriteString(conn, rest+keepAliveNext); err != nil && !a.early {
		t.Fatalf("%q: sending the rest: %v", keepAliveLine(request), err)
	}
	if resp == nil {
		if resp, err = final(); err != nil {
			t.Fatalf("%q: no answer after the rest of the body: %v", keepAliveLine(request), err)
		}
	}
	body, _ := io.ReadAll(resp.Body)
	a.status = strconv.Itoa(resp.StatusCode)
	if resp.StatusCode == http.StatusOK {
		a.body = string(body)
	}
	a.connection = resp.Header.Get("Connection")
	if resp.Close {
		a.connection = "close"
	}
	next, err := http.ReadResponse(br, &http.Request{Method: http.MethodGet})
	a.kept = err == nil && (next.StatusCode == http.StatusOK || next.StatusCode == http.StatusMovedPermanently)
	return a
}
