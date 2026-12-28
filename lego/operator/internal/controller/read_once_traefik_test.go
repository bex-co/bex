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
	"net/http"
	"strings"
	"testing"
)

// readOnceFields are the fields Render's edge, Cloudflare, reads once, as
// nginx does: a request with more than one line of one gets the front's
// 400 page, whatever the lines' values (w8-routine/544,
// docs/render-artifacts/edge-headers.md, read on httpbin.onrender.com
// 2026-12-28).
var readOnceFields = []string{
	"Authorization", "Content-Length", "Content-Range", "Expect", "If-Match",
	"If-Modified-Since", "If-None-Match", "If-Range", "If-Unmodified-Since",
}

// testReadOnce is w8-routine/544's part of
// TestUnreadRequestsOnTheDeployedTraefik. A request that repeats a field
// Cloudflare's front reads once gets the front's 400 page at once, in its
// header, with the connection closed and nothing reaching the app, on each
// way in, ahead of the edge plugin's own answers (TRACE's 405, PURGE's
// 400, error 1000 and a cut-short escape's 520), and over HTTP/2 on its own
// stream; a repeat of any other field reaches the app with each line.
// bex.32 fails it: every repeat but Content-Length's and Expect's reached
// the app, and over HTTP/2 those too, or the stream was reset.
func (e *unreadEdge) testReadOnce(t *testing.T) {
	const ims = "If-Modified-Since: Sat, 26 Dec 2026 00:00:00 GMT"
	type row struct {
		what, request string
		head          bool
	}
	rows := make([]row, 0, len(readOnceFields)+10)
	rows = append(rows, []row{
		{"two lines that differ", unreadRequest("GET / HTTP/1.1", `If-None-Match: "a"`, `If-None-Match: "b"`), false},
		{"a value with a control byte", unreadRequest("GET / HTTP/1.1", "If-Modified-Since: a\x01", ims), false},
		{"HEAD", unreadRequest("HEAD / HTTP/1.1", ims, ims), true},
		{"a body declared and not sent", unreadRequest("POST /post HTTP/1.1", "Content-Length: 3", ims, ims), false},
		{"TRACE", unreadRequest("TRACE / HTTP/1.1", ims, ims), false},
		{"PURGE", unreadRequest("PURGE / HTTP/1.1", ims, ims), false},
		{"FOO", unreadRequest("FOO / HTTP/1.1", ims, ims), false},
		{"a caller's CF-Connecting-IP", unreadRequest("GET / HTTP/1.1", "CF-Connecting-IP: 192.0.2.1", ims, ims), false},
		{"a CDN-Loop past 16", unreadRequest("GET / HTTP/1.1", "CDN-Loop: cloudflare; loops=16", ims, ims), false},
		{"a cut-short escape", unreadRequest("GET /%e HTTP/1.1", ims, ims), false},
	}...)
	for _, name := range readOnceFields {
		rows = append(rows, row{name, unreadRequest("GET / HTTP/1.1", name+": 1", name+": 1"), false})
	}
	for _, row := range rows {
		want := badRequestPage
		if row.head {
			want = ""
		}
		for _, l := range e.listeners {
			before := e.reached.Load()
			answer, closed := rawExchange(t, l.addr, l.tls, row.request)
			if !isFrontPage(answer, "HTTP/1.1 400 Bad Request", want) || !closed {
				t.Errorf("%s: %s: %.120q, closed %v; want Cloudflare's 400 page and header, and the connection closed", l.name, row.what, answer, closed)
			}
			if e.reached.Load() != before {
				t.Errorf("%s: %s reached the app", l.name, row.what)
			}
		}
	}

	// Any other field, repeated, reaches the app.
	for _, lines := range [][]string{
		{"Range: bytes=0-1", "Range: bytes=0-1"},
		{"Accept: a/b", "Accept: c/d"},
		{"X-Foo: a", "X-Foo: b"},
	} {
		name, _, _ := strings.Cut(lines[0], ":")
		for _, l := range e.listeners[:2] {
			answer, _ := rawExchange(t, l.addr, l.tls, unreadRequest("GET /seen HTTP/1.1", append(lines, "Connection: close")...))
			status, _, _, body := rawAnswerParts(answer)
			var seen http.Header
			_ = json.Unmarshal([]byte(body), &seen)
			if status != "HTTP/1.1 200 OK" || len(seen.Values(name)) != 2 {
				t.Errorf("%s: two %s lines: %.120q; want the app's 200 with both", l.name, name, answer)
			}
		}
	}

	// Over HTTP/2, each on a connection of its own.
	type h2Row struct {
		what, method, path string
		header             []string
		refused            bool
	}
	h2Rows := make([]h2Row, 0, len(readOnceFields)+3)
	h2Rows = append(h2Rows, []h2Row{
		{"content-length, values that differ", "GET", "/", []string{"content-length", "0", "content-length", "1"}, true},
		{"TRACE", "TRACE", "/", []string{"if-modified-since", "a", "if-modified-since", "a"}, true},
		{"range, served", "GET", "/seen", []string{"range", "bytes=0-1", "range", "bytes=0-1"}, false},
	}...)
	for _, name := range readOnceFields {
		name = strings.ToLower(name)
		h2Rows = append(h2Rows, h2Row{name, "GET", "/", []string{name, "0", name, "0"}, true})
	}
	tlsBase := "https://" + e.listeners[1].addr
	for _, row := range h2Rows {
		before := e.reached.Load()
		got := map[string]string{}
		for _, hf := range h2AnswerFields(t, tlsBase, row.method, row.path, row.header...) {
			got[hf.Name] = hf.Value
		}
		reached := e.reached.Load() != before
		refused := got[":status"] == "400" && got["cf-ray"] == "-"
		if refused != row.refused || reached == row.refused || !row.refused && got[":status"] != "200" {
			t.Errorf("HTTP/2, %s: %q, the app reached %v; want the front's 400 page: %v", row.what, got, reached, row.refused)
		}
	}
}
