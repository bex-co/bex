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
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
)

// testConnection is w8-routine/572's part of
// TestUnreadRequestsOnTheDeployedTraefik. Over HTTP/1.1 the app receives the
// fields a request's Connection names, as on Render
// (docs/render-artifacts/edge-headers.md § What a request's Connection does),
// and never its TE or Keep-Alive. Its first Upgrade reaches the app whatever
// the Connection says, so a WebSocket opens without a "Connection: Upgrade",
// unless it is for h2c, which is left out with its HTTP2-Settings. The last
// line of Connection that holds "close" or "keep-alive" decides whether the
// connection is kept. bex.55 fails it: the app received no field a Connection
// named and no HTTP2-Settings, but did receive "TE: trailers", and the
// WebSocket had to say "Connection: Upgrade".
func (e *unreadEdge) testConnection(t *testing.T) {
	const settings = "HTTP2-Settings: AAMAAABkAAQAoAAAAAIAAAAA"
	for _, row := range []struct {
		fields []string
		want   []string // of the fields below, those the app receives
	}{
		{[]string{"Connection: x-foo, cookie, x-forwarded-for, cf-connecting-ip", "X-Foo: 1", "Cookie: a=b"},
			[]string{"Cookie: a=b", "X-Foo: 1"}},
		{[]string{"TE: trailers", "Keep-Alive: timeout=5"}, nil},
		{[]string{"Upgrade: foo", "X-Foo: 1"}, []string{"Connection: Upgrade", "Upgrade: foo", "X-Foo: 1"}},
		{[]string{"Connection: HTTP2-Settings", settings}, []string{settings}},
		{[]string{"Connection: Upgrade, HTTP2-Settings, x-foo", "Upgrade: h2c", settings, "X-Foo: 1"}, []string{"X-Foo: 1"}},
	} {
		for _, l := range e.listeners[:2] {
			answer, _ := rawExchange(t, l.addr, l.tls, unreadRequest("GET /seen HTTP/1.1", append(row.fields, "Connection: close")...))
			status, _, _, body := rawAnswerParts(answer)
			var seen http.Header
			_ = json.Unmarshal([]byte(body), &seen)
			var got []string
			for _, name := range []string{"Connection", "Cookie", "HTTP2-Settings", "Keep-Alive", "TE", "Upgrade", "X-Foo"} {
				for _, value := range seen.Values(name) {
					got = append(got, name+": "+value)
				}
			}
			if status != "HTTP/1.1 200 OK" || !slices.Equal(got, row.want) {
				t.Errorf("%s: %q: %s, and the app received %q; want 200 and %q", l.name, row.fields, status, got, row.want)
			}
			if seen.Get("X-Forwarded-For") == "" || seen.Get("CF-Connecting-IP") == "" {
				t.Errorf("%s: %q: the app received no X-Forwarded-For or no CF-Connecting-IP: %q", l.name, row.fields, seen)
			}
		}
	}

	for _, row := range []struct {
		lines []string
		kept  bool
	}{
		{[]string{"Connection: x-foo"}, true},
		{[]string{"Connection: close", "Connection: keep-alive"}, true},
		{[]string{"Connection: keep-alive", "Connection: close"}, false},
		{[]string{"Connection: x-close"}, false},
	} {
		for _, l := range e.listeners[:2] {
			want := 1
			if row.kept {
				want = 2
			}
			if answers := unreadExchange(t, l, unreadRequest("GET /seen HTTP/1.1", row.lines...)+unreadRequest("GET /next HTTP/1.1", "Connection: close")); len(answers) != want {
				t.Errorf("%s: %q: %d answers on the connection, want %d", l.name, row.lines, len(answers), want)
			}
		}
	}

	for _, lines := range [][]string{nil, {"Connection: keep-alive"}, {"Connection: close"}, {"Connection: Upgrade, Sec-WebSocket-Key"}} {
		func() {
			conn := rawDial(t, e.listeners[1].addr, true)
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
			_, _ = io.WriteString(conn, unreadRequest("GET /ws HTTP/1.1", append(lines, "Upgrade: websocket", "Sec-WebSocket-Version: 13", "Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==")...))
			br := bufio.NewReader(conn)
			resp, err := http.ReadResponse(br, nil)
			if err != nil || resp.StatusCode != http.StatusSwitchingProtocols || !strings.EqualFold(resp.Header.Get("Connection"), "upgrade") {
				t.Errorf("a WebSocket with %q: %v, %v; want 101", lines, resp, err)
				return
			}
			_, _ = io.WriteString(conn, "ping")
			echo := make([]byte, 4)
			if _, err := io.ReadFull(br, echo); err != nil || string(echo) != "ping" {
				t.Errorf("a WebSocket with %q: echo %q, %v; want ping", lines, echo, err)
			}
		}()
	}
}
