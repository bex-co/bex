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
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestVaryOnTheDeployedTraefik is w8-routine/522's actual-proxy gate. On
// bex's Traefik build, with the entrypoints and a web service's chain as in
// production, an answer's Vary is the one Render's proxy gives it, read on
// httpbin.onrender.com and httpbin-1.onrender.com on 2026-12-26
// (docs/render-artifacts/edge-headers.md § An answer's Vary): Accept-Encoding,
// after the app's own values and never folded into them, on every answer of
// a type the edge compresses, whatever the request named, its method, its
// status and its size, and on no other answer, an image, a byte stream, an
// event stream and an answer with no type among them. Over plain HTTP and
// HTTPS on HTTP/2, with Accept-Encoding gzip, br and none. bex.11 fails it:
// the compress middleware added Vary to every answer to a request naming
// gzip and to no other. Opt-in: needs Docker.
func TestVaryOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the Vary of the deployed Traefik build's answers")
	}
	text := strings.Repeat("bex vary probe line\n", 40)
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		h := rw.Header()
		status, body := http.StatusOK, text
		switch req.URL.Path {
		case "/html":
			h.Set("Content-Type", "text/html; charset=utf-8")
		case "/svg":
			h.Set("Content-Type", "image/svg+xml")
		case "/204":
			h.Set("Content-Type", "text/html; charset=utf-8")
			status, body = http.StatusNoContent, ""
		case "/418":
			h.Set("Content-Type", "text/plain; charset=utf-8")
			status, body = http.StatusTeapot, "I'm a teapot"
		case "/500":
			h.Set("Content-Type", "text/html; charset=utf-8")
			status, body = http.StatusInternalServerError, ""
		case "/302":
			h.Set("Content-Type", "text/html; charset=utf-8")
			h.Set("Location", "/html")
			status = http.StatusFound
		case "/png":
			h.Set("Content-Type", "image/png")
		case "/bytes":
			h.Set("Content-Type", "application/octet-stream")
		case "/events":
			h.Set("Content-Type", "text/event-stream")
		case "/empty":
			body = ""
		case "/empty500":
			status, body = http.StatusInternalServerError, ""
		case "/304":
			status, body = http.StatusNotModified, ""
		case "/vary-origin":
			h.Set("Content-Type", "text/plain")
			h.Set("Vary", "Origin")
		case "/vary-accept-encoding":
			h.Set("Content-Type", "application/json")
			h.Set("Vary", "Accept-Encoding")
		case "/png-vary-accept-encoding":
			h.Set("Content-Type", "image/png")
			h.Set("Vary", "Accept-Encoding")
		}
		rw.WriteHeader(status)
		_, _ = io.WriteString(rw, body)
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
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "vary", chain: append(names, "probe-origin-server"), middlewares: middlewares,
		tls: true, readyPath: "/html", dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	// gzipped: the edge gzips the answer to a GET or POST naming gzip.
	edge := []string{"Accept-Encoding"}
	rows := []struct {
		method, path string
		want         []string
		gzipped      bool
	}{
		{http.MethodGet, "/html", edge, true},
		{http.MethodGet, "/svg", edge, true},
		{http.MethodGet, "/204", edge, false},
		{http.MethodGet, "/418", edge, false},
		{http.MethodGet, "/500", edge, false},
		{http.MethodGet, "/302", edge, true},
		{http.MethodHead, "/html", edge, false},
		{http.MethodPost, "/500", edge, false},
		{http.MethodGet, "/png", nil, false},
		{http.MethodHead, "/png", nil, false},
		{http.MethodGet, "/bytes", nil, false},
		{http.MethodGet, "/events", nil, false},
		{http.MethodGet, "/empty", nil, false},
		{http.MethodGet, "/empty500", nil, false},
		{http.MethodGet, "/304", nil, false},
		{http.MethodGet, "/vary-origin", []string{"Origin", "Accept-Encoding"}, true},
		{http.MethodGet, "/vary-accept-encoding", []string{"Accept-Encoding", "Accept-Encoding"}, true},
		{http.MethodGet, "/png-vary-accept-encoding", []string{"Accept-Encoding"}, false},
	}
	for _, ep := range []struct {
		name, base string
		rt         *http.Transport
	}{
		{"plain HTTP", base, &http.Transport{DisableCompression: true}},
		{"HTTPS over HTTP/2", tlsBase, &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true, DisableCompression: true}},
	} {
		t.Cleanup(ep.rt.CloseIdleConnections)
		t.Run(ep.name, func(t *testing.T) {
			for _, acceptEncoding := range []string{"gzip", "br", ""} {
				for _, row := range rows {
					req, err := http.NewRequest(row.method, ep.base+row.path, nil)
					if err != nil {
						t.Fatal(err)
					}
					if acceptEncoding != "" {
						req.Header.Set("Accept-Encoding", acceptEncoding)
					}
					resp, err := ep.rt.RoundTrip(req)
					if err != nil {
						t.Fatal(err)
					}
					_, _ = io.Copy(io.Discard, resp.Body)
					_ = resp.Body.Close()
					if got := resp.Header.Values("Vary"); !slices.Equal(got, row.want) {
						t.Errorf("%s %s, Accept-Encoding %q: %d, Vary %q, want %q", row.method, row.path, acceptEncoding, resp.StatusCode, got, row.want)
					}
					if encoded := resp.Header.Get("Content-Encoding") == "gzip"; encoded != (row.gzipped && acceptEncoding == "gzip") {
						t.Errorf("%s %s, Accept-Encoding %q: Content-Encoding %q", row.method, row.path, acceptEncoding, resp.Header.Get("Content-Encoding"))
					}
				}
			}
		})
	}
}
