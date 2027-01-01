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
	"bytes"
	"crypto/tls"
	"io"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestSniffedTypeOnTheDeployedTraefik is w8-routine/530's actual-proxy gate.
// On bex's Traefik build, with the entrypoints and a web service's chain as
// in production, an app's answer with a body and no Content-Type reads the
// type Go's server sniffs, and that type's Vary, as Render's proxy, a Go
// server, gives it (docs/render-artifacts/edge-headers.md § An answer with
// no type): gunicorn's teapot reads text/plain; charset=utf-8 and
// Accept-Encoding, a page text/html and gzip where the edge gzips, and an
// image's bytes image/png and no Vary, while a HEAD's and an empty answer
// read none. A stream whose header the app flushes before its body reads
// the type of the first piece the app sends right behind its header, as
// Render's proxy reads uvicorn's stream in most reads (w8-routine/541), and
// none when its first piece lags; its header is not held for the stream's
// later parts, and it carries no Vary. A client that takes gzip reads the
// typed one gzipped and the lagging one as the app wrote it, as Cloudflare
// encodes the first and compresses no answer with no type (w8-routine/552).
// A stream the app types whose first piece lags reads its header before that
// piece to such a client too, an event stream's and a byte stream's as the app
// wrote them and JSON's with the gzip its body gets, as Render's edge sends an
// event stream's to every client and Render's proxy its Brotli's
// (w8-routine/560).
// Over plain HTTP and HTTPS on HTTP/2, with Accept-Encoding gzip and none.
// bex.18 fails it: an answer with no type passed on with none; and so does
// the edge plugin before w8-routine/541, which flushed a stream's header
// before its first piece, and bex.38, which gave the typed stream its type's
// Vary and held the lagging one's header for its first piece to gzip it, and
// bex.47, which held a typed lagging one's.
// Opt-in: needs Docker.
func TestSniffedTypeOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the type the deployed Traefik build gives an answer with none")
	}
	teapot := strings.Repeat("-=[ teapot ]=-\n", 9)
	text := strings.Repeat("bex sniffed type probe line\n", 30)
	html := "<!DOCTYPE html><html><body>" + text + "</body></html>"
	png := append([]byte("\x89PNG\x0D\x0A\x1A\x0A"), bytes.Repeat([]byte{0, 1, 2, 3}, 100)...)
	streamGap := time.Second
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		// The origin is a Go server, which would sniff the type itself.
		rw.Header()["Content-Type"] = nil
		switch req.URL.Path {
		case "/teapot":
			rw.WriteHeader(http.StatusTeapot)
			_, _ = io.WriteString(rw, teapot)
		case "/text":
			_, _ = io.WriteString(rw, text)
		case "/html":
			_, _ = io.WriteString(rw, html)
		case "/png":
			_, _ = rw.Write(png)
		case "/stream":
			rc := http.NewResponseController(rw)
			_ = rc.Flush()
			_, _ = io.WriteString(rw, "0123456789\n")
			_ = rc.Flush()
			time.Sleep(streamGap)
			_, _ = io.WriteString(rw, html)
		case "/lagging":
			if mediaType := req.URL.Query().Get("type"); mediaType != "" {
				rw.Header().Set("Content-Type", mediaType)
			}
			rc := http.NewResponseController(rw)
			_ = rc.Flush()
			time.Sleep(streamGap)
			_, _ = io.WriteString(rw, html)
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
		label: "sniffed-type", chain: append(names, "probe-origin-server"), middlewares: middlewares,
		tls: true, readyPath: "/text", dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	ae := []string{"Accept-Encoding"}
	rows := []struct {
		method, path, wantType string
		wantVary               []string
		gzipped                bool
		body                   string
	}{
		{http.MethodGet, "/teapot", "text/plain; charset=utf-8", ae, false, teapot},
		{http.MethodGet, "/text", "text/plain; charset=utf-8", ae, true, text},
		{http.MethodGet, "/html", "text/html; charset=utf-8", ae, true, html},
		{http.MethodGet, "/png", "image/png", nil, false, string(png)},
		{http.MethodHead, "/teapot", "", nil, false, ""},
		{http.MethodGet, "/empty", "", nil, false, ""},
	}
	streams := []edgeStream{
		{path: "/stream", wantType: "text/plain; charset=utf-8", gzipped: true, body: "0123456789\n" + html},
		{path: "/lagging", body: html},
		{path: "/lagging?type=text/event-stream", wantType: "text/event-stream", body: html},
		{path: "/lagging?type=application/octet-stream", wantType: "application/octet-stream", body: html},
		{path: "/lagging?type=application/json", wantType: "application/json", wantVary: ae, gzipped: true, body: html},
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
			for _, acceptEncoding := range []string{"gzip", ""} {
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
					body, _ := io.ReadAll(resp.Body)
					_ = resp.Body.Close()
					if got := resp.Header.Values("Content-Type"); !slices.Equal(got, typeValues(row.wantType)) {
						t.Errorf("%s %s, Accept-Encoding %q: %d, Content-Type %q, want %q", row.method, row.path, acceptEncoding, resp.StatusCode, got, row.wantType)
					}
					if got := resp.Header.Values("Vary"); !slices.Equal(got, row.wantVary) {
						t.Errorf("%s %s, Accept-Encoding %q: Vary %q, want %q", row.method, row.path, acceptEncoding, got, row.wantVary)
					}
					wantEncoding := ""
					if row.gzipped && acceptEncoding == "gzip" {
						wantEncoding = "gzip"
						body = gunzipBytes(t, body)
					}
					if ce := resp.Header.Get("Content-Encoding"); ce != wantEncoding {
						t.Errorf("%s %s, Accept-Encoding %q: Content-Encoding %q, want %q", row.method, row.path, acceptEncoding, ce, wantEncoding)
					}
					if string(body) != row.body {
						t.Errorf("%s %s, Accept-Encoding %q: %d bytes, want the app's %d", row.method, row.path, acceptEncoding, len(body), len(row.body))
					}
				}

				// A stream's header, flushed before its body, comes with the
				// first piece right behind it, typed by it, or with none when
				// the first piece lags, and before the origin's next part.
				for _, stream := range streams {
					assertStream(t, ep.rt, ep.base, acceptEncoding, stream, streamGap)
				}
			}
		})
	}
}

// edgeStream is a stream of the origin's and what its client reads: its body
// gzipped to one that takes gzip when gzipped.
type edgeStream struct {
	path, wantType string
	wantVary       []string
	gzipped        bool
	body           string
}

// assertStream reads the stream at base with acceptEncoding: its header comes
// within gap, the origin's pause before its next part.
func assertStream(t *testing.T, rt http.RoundTripper, base, acceptEncoding string, want edgeStream, gap time.Duration) {
	t.Helper()
	url := base + want.path
	start := time.Now()
	req, err := http.NewRequest(http.MethodGet, url, nil)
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
	defer func() { _ = resp.Body.Close() }()
	if waited := time.Since(start); waited >= gap {
		t.Errorf("%s, Accept-Encoding %q: the header came after %v, want it before the origin's next part", url, acceptEncoding, waited)
	}
	if got := resp.Header.Values("Content-Type"); !slices.Equal(got, typeValues(want.wantType)) {
		t.Errorf("%s, Accept-Encoding %q: Content-Type %q, want %q", url, acceptEncoding, got, want.wantType)
	}
	if got := resp.Header.Values("Vary"); !slices.Equal(got, want.wantVary) {
		t.Errorf("%s, Accept-Encoding %q: Vary %q, want %q", url, acceptEncoding, got, want.wantVary)
	}
	wantEncoding := ""
	if want.gzipped && acceptEncoding == "gzip" {
		wantEncoding = "gzip"
	}
	ce := resp.Header.Get("Content-Encoding")
	if ce != wantEncoding {
		t.Errorf("%s, Accept-Encoding %q: Content-Encoding %q, want %q", url, acceptEncoding, ce, wantEncoding)
	}
	body, _ := io.ReadAll(resp.Body)
	if ce == "gzip" {
		body = gunzipBytes(t, body)
	}
	if string(body) != want.body {
		t.Errorf("%s, Accept-Encoding %q: %d bytes, want the app's %d", url, acceptEncoding, len(body), len(want.body))
	}
}

// typeValues is the Content-Type field of an answer of mediaType, none for
// "".
func typeValues(mediaType string) []string {
	if mediaType == "" {
		return nil
	}
	return []string{mediaType}
}
