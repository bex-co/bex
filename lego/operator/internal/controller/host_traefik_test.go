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
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"
)

// testHost is w8-routine/573's part of TestUnreadRequestsOnTheDeployedTraefik.
// The host a request names is read as on Render
// (docs/render-artifacts/edge-headers.md § A request's host): the front's 400
// page to one it refuses, that page with a ray to one whose port is no number,
// and a 403 on a kept connection to one whose port is empty, 0 or past 65535.
// Any other port reaches the app. bex.56 fails it: each reached the router.
func (e *unreadEdge) testHost(t *testing.T) {
	const noPort = "Cloudflare encountered an error processing this request: "
	request := func(host string) string {
		return "GET /seen HTTP/1.1\r\nHost: " + host + "\r\n\r\n"
	}
	for _, l := range e.listeners {
		for _, row := range []struct{ host, status, page, ray, connection string }{
			{"a,b", "400 Bad Request", badRequestPage, "-", "close"},
			{"probe..onbex.co", "400 Bad Request", badRequestPage, "-", "close"},
			{"probe.onbex.co:x", "400 Bad Request", badRequestPage, "minted", "close"},
			{"[::1", "400 Bad Request", badRequestPage, "minted", "close"},
			{"probe.onbex.co:0", "403 Forbidden", noPort, "minted", "keep-alive"},
			{"probe.onbex.co:", "403 Forbidden", noPort, "minted", "keep-alive"},
			{"probe.onbex.co:65536", "403 Forbidden", noPort, "minted", "keep-alive"},
		} {
			if l.name == "plain HTTP to websecure" && row.ray != "-" {
				row.status, row.page, row.ray, row.connection = "400 Bad Request", plainHTTPPage, "-", "close"
			}
			before := e.reached.Load()
			answer, _ := rawExchange(t, l.addr, l.tls, request(row.host)+unreadRequest("GET /next HTTP/1.1", "Connection: close"))
			first, next, _ := strings.Cut(answer, row.page)
			status, _, header, _ := rawAnswerParts(first + row.page)
			ray := header["CF-RAY"]
			if cfRayShape.MatchString(ray) {
				ray = "minted"
			}
			served := int32(0)
			if row.connection == "keep-alive" {
				served = 1
			}
			if status != "HTTP/1.1 "+row.status || ray != row.ray || header["Connection"] != row.connection ||
				strings.HasPrefix(next, "HTTP/1.1 200 OK\r\n") != (served == 1) || e.reached.Load() != before+served {
				t.Errorf("%s: Host %s: %q; want %s with its page, a ray %s and Connection %s", l.name, row.host, answer, row.status, row.ray, row.connection)
			}
		}
		if l.name == "plain HTTP to websecure" {
			continue
		}
		for _, host := range []string{"probe.onbex.co:80", "probe.onbex.co:443", "probe.onbex.co:8080"} {
			answer, _ := rawExchange(t, l.addr, l.tls, strings.TrimSuffix(request(host), "\r\n")+"Connection: close\r\n\r\n")
			if status, _, header, _ := rawAnswerParts(answer); status != "HTTP/1.1 200 OK" || header["x-probe-host"] != host {
				t.Errorf("%s: Host %s: %s, and the app read %q", l.name, host, status, header["x-probe-host"])
			}
		}
	}
}

// testRedirectReadsThePort is w8-routine/573's rows of a route's chain. Over
// HTTPS a request whose host names a port is served, and the app, which says
// what it read in X-Seen-Host, reads the host in lower case with a port other
// than 443. Plain HTTP's redirect keeps a port other than 80. The plugin before
// it sent HTTPS on port 80 to the host with no port, passed ":443" on and
// dropped every port from its Location.
func testRedirectReadsThePort(t *testing.T, get func(url, host string) *http.Response, base, tlsBase string) {
	t.Helper()
	for host, want := range map[string]struct{ location, seen string }{
		"Probe.OnBex.co":       {"probe.onbex.co", "probe.onbex.co"},
		"probe.onbex.co:80":    {"probe.onbex.co", "probe.onbex.co:80"},
		"probe.onbex.co:0080":  {"probe.onbex.co", "probe.onbex.co:0080"},
		"probe.onbex.co:443":   {"probe.onbex.co:443", "probe.onbex.co"},
		"Probe.onbex.co:00443": {"probe.onbex.co:00443", "probe.onbex.co"},
		"probe.onbex.co:8080":  {"probe.onbex.co:8080", "probe.onbex.co:8080"},
	} {
		if resp := get(base+"/x?q=1", host); resp.StatusCode != http.StatusMovedPermanently || resp.Header.Get("Location") != "https://"+want.location+"/x?q=1" {
			t.Errorf("http, Host %s: %d to %q; want 301 to https://%s/x?q=1", host, resp.StatusCode, resp.Header.Get("Location"), want.location)
		}
		if resp := get(tlsBase+"/x?q=1", host); resp.StatusCode != http.StatusOK || resp.Header.Get("X-Seen-Host") != want.seen+" "+want.seen {
			t.Errorf("https, Host %s: %d, and the app read the host and X-Forwarded-Host %q; want 200 and %s in both", host, resp.StatusCode, resp.Header.Get("X-Seen-Host"), want.seen)
		}
	}
}

// testFirstFaultAndWholeBody is w8-routine/573's part of
// TestHTTP2RefusalsAndABodyOnItsWayOnTheDeployedTraefik. The first fault of a
// header block answers it, an empty field name ends the connection, a host is
// read as over HTTP/1, and a request is served once its body has its declared
// length, though the client has not ended the stream: a byte more gets the 400
// page while the app, slow at /slow, has not answered, and draws no frame once
// it has. bex.56 fails it: it reset a stream for a fault wherever it stood, and
// for an empty name, and waited for the stream's end.
func testFirstFaultAndWholeBody(t *testing.T, tlsBase string) {
	t.Helper()
	get := func(authority string, header ...string) func(h2Conn) {
		return func(c h2Conn) {
			c.requestTo(t, 1, true, "GET", authority, "/x", header...)
		}
	}
	const probe = "probe.onbex.co"
	post := func(path string, steps ...func(h2Conn)) func(h2Conn) {
		return func(c h2Conn) {
			c.request(t, 1, false, "POST", path, "content-length", "3")
			for _, step := range steps {
				step(c)
			}
		}
	}
	data := func(body string, end bool) func(h2Conn) {
		return func(c h2Conn) {
			if err := c.fr.WriteData(1, end, []byte(body)); err != nil {
				t.Fatal(err)
			}
		}
	}
	pause := func(h2Conn) { time.Sleep(500 * time.Millisecond) }
	for _, row := range []struct {
		what, want string
		send       func(h2Conn)
	}{
		{"get, then an upper-case name", "400 -", func(c h2Conn) { c.request(t, 1, true, "get", "/x", "X-V", "1") }},
		{"a second path, then an empty name", "400 -", get(probe, ":path", "/x", "", "1")},
		{"an upper-case name, then a second path", "PROTOCOL_ERROR", get(probe, "X-V", "1", ":path", "/x")},
		{"an empty name", "GOAWAY PROTOCOL_ERROR", get(probe, "", "1")},
		{"an empty scheme, then an upper-case name", "400 -, GOAWAY PROTOCOL_ERROR", get(probe, ":scheme", "", "X-V", "1")},
		{"a host of two names", "400 -", get("a,b")},
		{"a port that is no number", "400 minted", get(probe + ":x")},
		{"port 0", "403 minted", get(probe + ":0")},
		{"port 8080", "200 minted", get(probe + ":8080")},
		{"a whole body with no end", "200 minted", post("/x", data("abc", false))},
		{"and a byte after the answer", "200 minted", post("/x", data("abc", false), pause, data("d", true))},
		{"a byte too many at once", "400 minted", post("/slow", data("abc", false), data("d", false))},
		{"a byte too many for a slow app", "400 minted", post("/slow", data("abc", false), pause, data("d", false))},
		{"the end for a slow app", "200 minted", post("/slow", data("abc", false), pause, data("", true))},
	} {
		c := h2Dial(t, tlsBase)
		row.send(c)
		if got := c.outcome(t); got != row.want {
			t.Errorf("%s: %q, want %q", row.what, got, row.want)
		}
		_ = c.conn.Close()
	}
}

// outcome reads what stream 1's request gets, each answer's status with its ray
// ("minted" for one of the request's own), a reset's error code and a GOAWAY's,
// up to the answer to a request sent on the next stream two seconds after
// it, or to the end of the connection.
func (c h2Conn) outcome(t *testing.T) string {
	t.Helper()
	var got []string
	next := time.AfterFunc(2*time.Second, func() { c.request(t, 3, true, "PURGE", "/x") })
	defer next.Stop()
	for {
		f, err := c.fr.ReadFrame()
		if errors.Is(err, io.EOF) && len(got) > 0 && strings.HasPrefix(got[len(got)-1], "GOAWAY") {
			return strings.Join(got, ", ")
		}
		if err != nil {
			return strings.Join(append(got, err.Error()), ", ")
		}
		switch f := f.(type) {
		case *http2.MetaHeadersFrame:
			if f.StreamID == 3 {
				return strings.Join(got, ", ")
			}
			i := slices.IndexFunc(f.Fields, func(hf hpack.HeaderField) bool { return hf.Name == "cf-ray" })
			ray := "none"
			if i >= 0 {
				if ray = f.Fields[i].Value; cfRayShape.MatchString(ray) {
					ray = "minted"
				}
			}
			got = append(got, f.PseudoValue("status")+" "+ray)
		case *http2.RSTStreamFrame:
			got = append(got, f.ErrCode.String())
		case *http2.GoAwayFrame:
			got = append(got, "GOAWAY "+f.ErrCode.String())
		}
	}
}
