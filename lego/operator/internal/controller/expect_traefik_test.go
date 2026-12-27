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
	"fmt"
	"io"
	"net/http"
	"os"
	"testing"
)

// TestExpectOnTheDeployedTraefik is w8-routine/534's actual-proxy gate. On
// bex's Traefik build, behind the entrypoint sanitizer and a web service's
// redirect as in production, Expect reads as Render's edge reads it, on port
// 80 and over HTTPS: an HTTP/1.1 request whose one Expect reads
// "100-continue" whole, in any case, gets 100 Continue at once, with a body
// or none, ahead of every answer but Cloudflare's front's (its 400 page,
// TRACE's 405), which come with none; any other Expect is served as though
// none were sent, and the app reads no Expect; and more than one Expect
// field gets the front's 400 page. bex.23 fails it: "Expect: foo" got Go's
// 417, "100-continue, foo" read a 100, a request with no body and a control
// byte's 400 read none, and two Expect fields were served. Opt-in: needs
// Docker.
func TestExpectOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to send requests with Expect to the deployed Traefik build")
	}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		body, _ := io.ReadAll(req.Body)
		_, _ = fmt.Fprintf(rw, "%d %q %s", req.ContentLength, req.Header.Get("Expect"), body)
	})
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "expect", chain: []string{"probe-https"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec}),
		readyPath:   "/ready?wait=1", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	const (
		host = "Host: probe.onbex.co\r\n"
		cl   = "Content-Length: 3\r\n"
		ec   = "Expect: 100-continue\r\n"
		// held and none are the app's echo of a 3-byte body and of none:
		// its length, its Expect and its bytes.
		held = `3 "" abc`
		none = `0 "" `
	)
	req := func(method, target, head string) string {
		return method + " " + target + " HTTP/1.1\r\n" + host + head + "\r\n"
	}
	type row struct {
		what, request, rest string
		want                refusalBodyAnswer
	}
	https := []row{
		// 100 Continue at once, and the app's answer once the body has come.
		{"100-continue", req("POST", "/x", cl+ec), "abc", refusalBodyAnswer{"200", "keep-alive", false, true, true, held}},
		{"100-Continue", req("POST", "/x", cl+"Expect: 100-Continue\r\n"), "abc", refusalBodyAnswer{"200", "keep-alive", false, true, true, held}},
		{"100-continue, no body", req("GET", "/x", ec), "", refusalBodyAnswer{"200", "keep-alive", true, true, true, none}},
		{"100-continue, Content-Length: 0", req("POST", "/x", "Content-Length: 0\r\n"+ec), "", refusalBodyAnswer{"200", "keep-alive", true, true, true, none}},
		// Any other Expect is served as though none were sent.
		{"foo", req("POST", "/x", cl+"Expect: foo\r\n"), "abc", refusalBodyAnswer{"200", "keep-alive", false, false, true, held}},
		{"100-continue, foo", req("POST", "/x", cl+"Expect: 100-continue, foo\r\n"), "abc", refusalBodyAnswer{"200", "keep-alive", false, false, true, held}},
		{"foo, no body", req("GET", "/x", "Expect: foo\r\n"), "", refusalBodyAnswer{"200", "keep-alive", true, false, true, none}},
		// Two Expect fields get the front's 400 page.
		{"two Expect fields", req("POST", "/x", cl+ec+"Expect: foo\r\n"), "abc", refusalBodyAnswer{"400", "close", true, false, false, ""}},
		// Cloudflare's front answers these itself, from the entrypoint
		// sanitizer, with no 100.
		{"TRACE", req("TRACE", "/x", cl+ec), "abc", refusalBodyAnswer{"405", "close", true, false, false, ""}},
		{"a method the front cannot read", req("get", "/x", cl+ec), "abc", refusalBodyAnswer{"400", "close", true, false, false, ""}},
		{"a path that decodes to a NUL", req("POST", "/a%00b", cl+ec), "abc", refusalBodyAnswer{"400", "close", true, false, false, ""}},
		{"a climb behind an escaped slash", req("POST", "/..%2fx", cl+ec), "abc", refusalBodyAnswer{"400", "close", true, false, false, ""}},
		// A climb the entrypoint cleans out is served, its 100 written on
		// the hold's first read of the body.
		{"a climb the entrypoint cleans", req("POST", "/../x", cl+ec), "abc", refusalBodyAnswer{"200", "keep-alive", false, true, true, held}},
		// The answers that follow the front's come after the 100.
		{"a control byte in a value", req("POST", "/x", cl+ec+"X-V: a\x01\r\n"), "abc", refusalBodyAnswer{"400", "close", true, true, false, ""}},
		{"PURGE", req("PURGE", "/x", cl+ec), "abc", refusalBodyAnswer{"400", "keep-alive", true, true, false, ""}},
	}
	port80 := []row{
		{"100-continue", req("POST", "/x", cl+ec), "abc", refusalBodyAnswer{"307", "keep-alive", false, true, true, ""}},
		{"100-continue, no body", req("GET", "/x", ec), "", refusalBodyAnswer{"301", "keep-alive", true, true, true, ""}},
		{"foo", req("POST", "/x", cl+"Expect: foo\r\n"), "abc", refusalBodyAnswer{"307", "keep-alive", false, false, true, ""}},
		{"two Expect fields", req("GET", "/x", ec+ec), "", refusalBodyAnswer{"400", "close", true, false, false, ""}},
		{"TRACE", req("TRACE", "/x", cl+ec), "abc", refusalBodyAnswer{"405", "close", true, false, false, ""}},
	}
	for _, way := range []struct {
		name, base string
		rows       []row
	}{{"HTTPS", tlsBase, https}, {"port 80", base, port80}} {
		for _, row := range way.rows {
			if got := refusalBodyExchange(t, way.base, row.request, row.rest); got != row.want {
				t.Errorf("%s, %s: %+v, want %+v", way.name, row.what, got, row.want)
			}
		}
	}
}
