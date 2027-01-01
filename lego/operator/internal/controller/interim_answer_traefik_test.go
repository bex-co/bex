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
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// gunicornFinal is what gunicorn 19.9.0 writes for an app that returns
// code as its final answer, as kennethreitz/httpbin's /status/102 does: the
// status line, its Connection: keep-alive, and the end of an empty chunked
// body, read on the wire on 2026-12-25 (w8-routine/513).
const gunicornFinal = "HTTP/1.1 %d PROCESSING\r\nServer: gunicorn/19.9.0\r\nDate: Fri, 25 Dec 2026 14:08:14 GMT\r\n" +
	"Connection: keep-alive\r\nTransfer-Encoding: chunked\r\nContent-Type: text/html; charset=utf-8\r\n\r\n0\r\n\r\n"

// TestInterimAnswersOnTheDeployedTraefik is w8-routine/513's actual-proxy
// gate. On bex's Traefik build, with the entrypoints and a web service's
// chain as in production, no interim answer reaches the client: an app
// that writes a 1xx and then 200, as go-httpbin does, is read as its 200
// alone, with the edge's own headers. An app whose final answer is a 1xx
// on gunicorn, whose interim carries Connection, gets Cloudflare's 520 and
// its header alone, over HTTPS on HTTP/1.1 and HTTP/2 and over plain HTTP,
// as httpbin-1.onrender.com answers /status/102
// (docs/render-artifacts/edge-headers.md § An app's interim answers). The
// bex.5 build fails it: it passes the interim on, then answers 500 over
// HTTP/1.1 and ends the HTTP/2 stream. Opt-in: needs Docker.
func TestInterimAnswersOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the interim answers of the deployed Traefik build")
	}
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		kind, code, _ := strings.Cut(strings.TrimPrefix(req.URL.Path, "/"), "/")
		n, _ := strconv.Atoi(code)
		switch kind {
		case "interim":
			// Go's server writes a 1xx as an interim, then the 200.
			rw.WriteHeader(n)
		case "final":
			conn, buf, err := http.NewResponseController(rw).Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			defer func() { _ = conn.Close() }()
			_, _ = fmt.Fprintf(buf, gunicornFinal, n)
			_ = buf.Flush()
			// gunicorn keeps the connection until the edge drops it.
			_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
			_, _ = io.Copy(io.Discard, conn)
		}
	})
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := tenantEdgeMiddlewares(nil)
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	middlewares["probe-origin-server"] = originServerSpec(true, false)
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "interim", chain: append(names, "probe-origin-server"), middlewares: middlewares,
		tls: true, readyPath: "/", dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	// Connections are kept, as a browser keeps them: Render's 520 keeps an
	// HTTP/1.1 connection open.
	insecure := &tls.Config{InsecureSkipVerify: true}
	for _, ep := range []struct {
		name, base string
		rt         *http.Transport
	}{
		{"HTTPS over HTTP/1.1", tlsBase, &http.Transport{TLSClientConfig: insecure}},
		{"HTTPS over HTTP/2", tlsBase, &http.Transport{TLSClientConfig: insecure, ForceAttemptHTTP2: true}},
		{"plain HTTP", base, &http.Transport{}},
	} {
		t.Cleanup(ep.rt.CloseIdleConnections)
		t.Run(ep.name, func(t *testing.T) {
			for _, code := range []int{100, 102, 103, 199} {
				resp, body, interims := interimRoundTrip(t, ep.rt, ep.base, fmt.Sprintf("/interim/%d", code))
				if len(interims) > 0 || resp.StatusCode != http.StatusOK || len(body) != 0 {
					t.Errorf("an interim %d, then 200: interims %v, then %d %q, want the 200 alone", code, interims, resp.StatusCode, body)
				}
				for _, h := range []string{"Rndr-Id", "X-Render-Origin-Server", "Cf-Cache-Status"} {
					if resp.Header.Get(h) == "" {
						t.Errorf("the 200 after an interim %d has no %s: %v", code, h, resp.Header)
					}
				}

				resp, body, interims = interimRoundTrip(t, ep.rt, ep.base, fmt.Sprintf("/final/%d", code))
				if len(interims) > 0 {
					t.Errorf("a final %d on gunicorn: the client read interims %v", code, interims)
				}
				wantEdgeRefusal(t, resp, body, edgeOriginErrorCase)
				if resp.ProtoMajor == 1 && (resp.Status != "520 <none>" || resp.Close) {
					t.Errorf("a final %d on gunicorn reads %q, close %v, want %q on a kept connection", code, resp.Status, resp.Close, "520 <none>")
				}
				// Cloudflare's own answer: no header of Render's proxy or
				// the app, such as X-Render-Origin-Server or Cf-Cache-Status.
				for name := range resp.Header {
					if _, ok := edgeOriginErrorCase.want[name]; !ok && !slices.Contains([]string{"Server", "Date", "Connection"}, name) {
						t.Errorf("a final %d on gunicorn: the 520 carries %s %q", code, name, resp.Header.Values(name))
					}
				}
			}
		})
	}
}

// interimRoundTrip gets target from base through rt, with the interim
// answers the client read.
func interimRoundTrip(t *testing.T, rt http.RoundTripper, base, target string) (*http.Response, []byte, []int) {
	t.Helper()
	var interims []int
	trace := &httptrace.ClientTrace{Got1xxResponse: func(code int, _ textproto.MIMEHeader) error {
		interims = append(interims, code)
		return nil
	}}
	resp, body := edgeTargetRoundTrip(t, rt, http.MethodGet, base, target, nil, trace)
	return resp, body, interims
}
