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
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// uvicornFinal is what uvicorn under httptools writes for an app that
// returns code as its final answer: gunicorn's answer without its
// Connection (w8-routine/513). Go's transport reads it as an interim HTTP/2
// accepts, then the "0" chunk as an answer it cannot read.
const uvicornFinal = "HTTP/1.1 %d Processing\r\nserver: uvicorn\r\ndate: Fri, 25 Dec 2026 14:12:40 GMT\r\n" +
	"content-type: text/html; charset=utf-8\r\ntransfer-encoding: chunked\r\n\r\n0\r\n\r\n"

// renderProxyErrorHeader is every header of Render's proxy's empty 502 that
// bex's edge gives, read on httpbin.onrender.com and httpbin-1.onrender.com
// on 2026-12-25 (w8-routine/517): Date, Content-Length: 0, Connection over
// HTTP/1.1, rndr-id, Server: cloudflare, x-render-origin-server: Render,
// cf-cache-status: DYNAMIC and CF-RAY. Render's alt-svc is a signed-off
// difference. The Vary: Accept-Encoding the compress middleware adds to
// every answer whose request names an encoding is w8-routine/522's: Render's
// carries none.
var renderProxyErrorHeader = []string{"Date", "Content-Length", "Connection", "Rndr-Id", "Server", "X-Render-Origin-Server", "Cf-Cache-Status", "Cf-Ray", "Vary"}

// TestFailedRoundTripsOnTheDeployedTraefik is w8-routine/517's actual-proxy
// gate. On bex's Traefik build, with the entrypoints and a web service's
// chain as in production, an app whose answer the edge cannot pass on gets
// Render's proxy's answer, an empty 502 with the edge's own headers, over
// HTTPS on HTTP/1.1 and HTTP/2 and over plain HTTP: an app that closes with
// no byte, as uvicorn under h11 does for a final 1xx, gunicorn's final 101,
// asked for no upgrade, uvicorn under httptools's final 102, and an app that
// refuses the connection (docs/render-artifacts/edge-headers.md § An app's
// interim answers), with and without Accept-Encoding: gzip. The bex.7 build
// fails it: Traefik's 502 "Bad Gateway" and 500 "Internal Server Error",
// each with its phrase as the body. bex.8 fails it without an encoding: the
// edge plugin flushes the header of an answer of no stated length, and the
// server sent the empty 502 chunked. Opt-in: needs Docker.
func TestFailedRoundTripsOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the failed round trips of the deployed Traefik build")
	}
	gunicornSwitch := strings.Replace(fmt.Sprintf(gunicornFinal, http.StatusSwitchingProtocols), "PROCESSING", "SWITCHING PROTOCOLS", 1)
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		var answer string
		switch req.URL.Path {
		case "/close":
		case "/gunicorn/101":
			answer = gunicornSwitch
		case "/uvicorn/102":
			answer = fmt.Sprintf(uvicornFinal, http.StatusProcessing)
		default:
			return
		}
		conn, buf, err := http.NewResponseController(rw).Hijack()
		if err != nil {
			t.Errorf("hijack: %v", err)
			return
		}
		defer func() { _ = conn.Close() }()
		if answer == "" {
			return
		}
		_, _ = buf.WriteString(answer)
		_ = buf.Flush()
		// The app keeps the connection until the edge drops it.
		_ = conn.SetReadDeadline(time.Now().Add(15 * time.Second))
		_, _ = io.Copy(io.Discard, conn)
	})
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := tenantEdgeMiddlewares(nil)
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	middlewares["probe-origin-server"] = originServerSpec(true)
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	cfg := edgeTraefikConfig{
		label: "failed", chain: append(names, "probe-origin-server"), middlewares: middlewares,
		tls: true, readyPath: "/", dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	}
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), cfg)
	// An app that refuses the connection: nothing listens on its port.
	cfg.label, cfg.readyStatus = "refused", http.StatusBadGateway
	refusedBase, refusedTLSBase := runEdgeTraefik(t, freePort(t), cfg)

	// A config of its own for each transport: an HTTP/2 transport adds "h2"
	// to the NextProtos of the config it is given.
	insecure := func() *tls.Config { return &tls.Config{InsecureSkipVerify: true} }
	type endpoint struct {
		name, base, refusedBase string
		rt                      *http.Transport
	}
	endpoints := make([]endpoint, 0, 6)
	// Go's client asks for gzip unless DisableCompression; curl asks for no
	// encoding, and the compress middleware then passes the answer through
	// unbuffered.
	for _, gzip := range []bool{true, false} {
		suffix := ", Accept-Encoding: gzip"
		if !gzip {
			suffix = ", no Accept-Encoding"
		}
		endpoints = append(endpoints,
			endpoint{"HTTPS over HTTP/1.1" + suffix, tlsBase, refusedTLSBase, &http.Transport{TLSClientConfig: insecure(), DisableCompression: !gzip}},
			endpoint{"HTTPS over HTTP/2" + suffix, tlsBase, refusedTLSBase, &http.Transport{TLSClientConfig: insecure(), ForceAttemptHTTP2: true, DisableCompression: !gzip}},
			endpoint{"plain HTTP" + suffix, base, refusedBase, &http.Transport{DisableCompression: !gzip}})
	}
	for _, ep := range endpoints {
		t.Cleanup(ep.rt.CloseIdleConnections)
		t.Run(ep.name, func(t *testing.T) {
			for _, probe := range []struct{ name, base, target string }{
				{"an app that closes with no byte", ep.base, "/close"},
				{"gunicorn's final 101", ep.base, "/gunicorn/101"},
				{"uvicorn's final 102", ep.base, "/uvicorn/102"},
				{"an app that refuses the connection", ep.refusedBase, "/"},
			} {
				resp, body, interims := interimRoundTrip(t, ep.rt, probe.base, probe.target)
				if len(interims) > 0 || resp.StatusCode != http.StatusBadGateway || len(body) != 0 {
					t.Errorf("%s: interims %v, then %d %q, want an empty 502 alone", probe.name, interims, resp.StatusCode, body)
				}
				if resp.ProtoMajor == 1 && (resp.Status != "502 Bad Gateway" || resp.Close) {
					t.Errorf("%s reads %q, close %v, want %q on a kept connection", probe.name, resp.Status, resp.Close, "502 Bad Gateway")
				}
				for name, want := range map[string]string{
					"Content-Length": "0", "Server": "cloudflare", "X-Render-Origin-Server": "Render", "Cf-Cache-Status": "DYNAMIC",
				} {
					if got := resp.Header.Values(name); len(got) != 1 || got[0] != want {
						t.Errorf("%s: %s %q, want %q", probe.name, name, got, want)
					}
				}
				for _, name := range []string{"Rndr-Id", "Cf-Ray"} {
					if resp.Header.Get(name) == "" {
						t.Errorf("%s: no %s: %v", probe.name, name, resp.Header)
					}
				}
				if ep.rt.DisableCompression && resp.Header.Get("Vary") != "" {
					t.Errorf("%s: Vary %q on a request that names no encoding", probe.name, resp.Header.Values("Vary"))
				}
				for name := range resp.Header {
					if !slices.Contains(renderProxyErrorHeader, name) {
						t.Errorf("%s: the 502 carries %s %q, which Render's does not", probe.name, name, resp.Header.Values(name))
					}
				}
			}
		})
	}
}
