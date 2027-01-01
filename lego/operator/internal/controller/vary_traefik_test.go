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
	"compress/gzip"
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
// event stream, NDJSON (w8-routine/571) and an answer with no type among them.
// Over plain HTTP and HTTPS on HTTP/2, with Accept-Encoding gzip, br and none.
// bex.11 fails it: the compress middleware added Vary to every answer to a
// request naming gzip and to no other. An answer the app encoded carries
// Cloudflare's accept-encoding in place of Render's proxy's, but a HEAD's none,
// and an empty 204 of a listed type Render's proxy's Content-Encoding: br
// (w8-routine/528), which bex.16 fails. An app's gzip reaches a client
// that does not take gzip decoded, its HEAD's with no Content-Encoding
// (w8-routine/540), which bex.28 fails. A type only Cloudflare encodes reads
// no Vary, its HEAD naming the gzip a GET's gets, and one only Render's proxy
// encodes reads that Vary and, to gzip, no coding (w8-routine/568), which
// bex.52 fails. Opt-in: needs Docker.
func TestVaryOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the Vary of the deployed Traefik build's answers")
	}
	text := strings.Repeat("bex vary probe line\n", 40)
	origin := varyProbeOrigin(text)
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
		label: "vary", chain: append(names, "probe-origin-server"), middlewares: middlewares,
		tls: true, readyPath: "/html", dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	edge := []string{"Accept-Encoding"}
	cloudflare := []string{"accept-encoding"}
	rows := []varyRow{
		{http.MethodGet, "/html", edge, true, false, false},
		{http.MethodGet, "/svg", edge, true, false, false},
		{http.MethodGet, "/font", nil, true, false, false},
		{http.MethodHead, "/font", nil, true, false, false},
		{http.MethodGet, "/jsonapi", nil, true, false, false},
		{http.MethodGet, "/csv", edge, false, false, false},
		{http.MethodGet, "/vtt", edge, false, false, false},
		{http.MethodGet, "/204", edge, false, false, true},
		{http.MethodHead, "/204", edge, false, false, true},
		{http.MethodGet, "/app-gzip", cloudflare, false, true, false},
		{http.MethodHead, "/app-gzip", nil, false, true, false},
		{http.MethodGet, "/app-gzip-png", cloudflare, false, true, false},
		{http.MethodGet, "/app-gzip-vary-origin", []string{"Origin", "accept-encoding"}, false, true, false},
		{http.MethodGet, "/app-gzip-vary-accept-encoding", edge, false, true, false},
		{http.MethodGet, "/418", edge, false, false, false},
		{http.MethodGet, "/500", edge, false, false, false},
		{http.MethodGet, "/302", edge, false, false, false},
		{http.MethodHead, "/html", edge, false, false, false},
		{http.MethodPost, "/500", edge, false, false, false},
		{http.MethodGet, "/png", nil, false, false, false},
		{http.MethodHead, "/png", nil, false, false, false},
		{http.MethodGet, "/bytes", nil, false, false, false},
		{http.MethodGet, "/problem", nil, false, false, false},
		{http.MethodGet, "/graphql", nil, false, false, false},
		{http.MethodGet, "/ndjson", nil, false, false, false},
		{http.MethodHead, "/ndjson", nil, false, false, false},
		{http.MethodGet, "/events", nil, false, false, false},
		{http.MethodGet, "/empty", nil, false, false, false},
		{http.MethodGet, "/empty500", nil, false, false, false},
		{http.MethodGet, "/304", nil, false, false, false},
		{http.MethodGet, "/vary-origin", []string{"Origin", "Accept-Encoding"}, true, false, false},
		{http.MethodGet, "/vary-accept-encoding", []string{"Accept-Encoding", "Accept-Encoding"}, true, false, false},
		{http.MethodGet, "/png-vary-accept-encoding", []string{"Accept-Encoding"}, false, false, false},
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
					row.check(t, ep.rt, ep.base, acceptEncoding, text)
				}
			}
		})
	}
}

// varyProbeOrigin answers each path of TestVaryOnTheDeployedTraefik with
// text or the answer it names.
func varyProbeOrigin(text string) http.HandlerFunc {
	return func(rw http.ResponseWriter, req *http.Request) {
		h := rw.Header()
		status, body := http.StatusOK, text
		switch req.URL.Path {
		case "/html":
			h.Set("Content-Type", "text/html; charset=utf-8")
		case "/svg":
			h.Set("Content-Type", "image/svg+xml")
		case "/font":
			h.Set("Content-Type", "font/ttf")
		case "/jsonapi":
			h.Set("Content-Type", "application/vnd.api+json")
		case "/csv":
			h.Set("Content-Type", "text/csv; charset=utf-8")
		case "/vtt":
			h.Set("Content-Type", "text/vtt")
		case "/problem":
			h.Set("Content-Type", "application/problem+json")
		case "/graphql":
			h.Set("Content-Type", "application/graphql-response+json; charset=utf-8")
		case "/ndjson":
			h.Set("Content-Type", "application/x-ndjson")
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
		case "/app-gzip", "/app-gzip-png", "/app-gzip-vary-origin", "/app-gzip-vary-accept-encoding":
			// An answer the app encodes whatever the request named, as
			// httpbin's /gzip.
			h.Set("Content-Type", "application/json")
			switch req.URL.Path {
			case "/app-gzip-png":
				h.Set("Content-Type", "image/png")
			case "/app-gzip-vary-origin":
				h.Set("Vary", "Origin")
			case "/app-gzip-vary-accept-encoding":
				h.Set("Vary", "Accept-Encoding")
			}
			h.Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(rw)
			_, _ = io.WriteString(gz, text)
			_ = gz.Close()
			return
		}
		rw.WriteHeader(status)
		_, _ = io.WriteString(rw, body)
	}
}

// A varyRow is a request of TestVaryOnTheDeployedTraefik and the Vary its
// answer reads. gzipped: the edge gzips the answer to a request naming
// gzip; appEncoded: the app gzips it whatever the request named, and the
// edge decodes it for a request that does not take gzip, as Cloudflare
// does; br: Render's proxy's Content-Encoding on a 204, whatever the request
// named.
type varyRow struct {
	method, path            string
	want                    []string
	gzipped, appEncoded, br bool
}

// check sends row with acceptEncoding through rt to base and reads its
// answer's Vary, its Content-Encoding and, where the edge decodes it, its
// body.
func (row varyRow) check(t *testing.T, rt http.RoundTripper, base, acceptEncoding, text string) {
	t.Helper()
	req, err := http.NewRequest(row.method, base+row.path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if acceptEncoding != "" {
		req.Header.Set("Accept-Encoding", acceptEncoding)
	}
	resp, err := rt.RoundTrip(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if got := resp.Header.Values("Vary"); !slices.Equal(got, row.want) {
		t.Errorf("%s %s, Accept-Encoding %q: %d, Vary %q, want %q", row.method, row.path, acceptEncoding, resp.StatusCode, got, row.want)
	}
	wantEncoding := ""
	switch {
	case row.br:
		wantEncoding = "br"
	case row.appEncoded && acceptEncoding == "gzip":
		wantEncoding = "gzip"
	case row.gzipped && acceptEncoding == "gzip":
		wantEncoding = "gzip"
	}
	if ce := resp.Header.Get("Content-Encoding"); ce != wantEncoding {
		t.Errorf("%s %s, Accept-Encoding %q: Content-Encoding %q, want %q", row.method, row.path, acceptEncoding, ce, wantEncoding)
	}
	if row.appEncoded && wantEncoding == "" && row.method != http.MethodHead && string(body) != text {
		t.Errorf("%s %s, Accept-Encoding %q: %q, want the app's answer decoded", row.method, row.path, acceptEncoding, body)
	}
}
