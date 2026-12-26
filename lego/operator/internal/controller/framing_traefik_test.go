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
	"compress/gzip"
	"crypto/tls"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestFramingOnTheDeployedTraefik is w8-routine/531's actual-proxy gate. On
// bex's Traefik build, with the entrypoints and a web service's chain as in
// production, an answer is framed as Render's hosts framed it on 2026-12-26
// (docs/render-artifacts/edge-headers.md § An answer's framing): one of a
// type the edge compresses reaches a client that does not take Brotli with
// no length, chunked over HTTP/1.1, encoded or not, gunicorn's empty 200 and
// 404 and its untyped teapot among them, with neither a length nor a
// transfer coding to a HEAD, with no content-length over HTTP/2 and closing
// its connection over HTTP/1.0; an image, a byte stream and an answer the
// app gzipped keep their length; uvicorn's empty answers, which come with no
// length, stay chunked to gzip too; and a browser, which takes Brotli, reads
// the app's length, or Go's server's for the gzip body. bex.19 fails it: an
// answer the edge did not encode kept the app's length, a short one it
// gzipped got Go's, and uvicorn's empty answers read Content-Length: 0 to
// gzip. Opt-in: needs Docker.
func TestFramingOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the framing of the deployed Traefik build's answers")
	}
	origin := framingProbeOrigin()
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec, "probe-origin-server": originServerSpec(true)})
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	_, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "framing", chain: slices.Concat([]string{"probe-https"}, names, []string{"probe-origin-server"}),
		middlewares: middlewares, tls: true, readyPath: "/html", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	browser := "gzip, deflate, br, zstd"
	h1 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}, DisableCompression: true}
	h2 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true, DisableCompression: true}
	t.Cleanup(h1.CloseIdleConnections)
	t.Cleanup(h2.CloseIdleConnections)
	for _, row := range []struct {
		method, path, acceptEncoding string
		// want is the HTTP/1.1 framing; over HTTP/2 every answer but a
		// chunked one or none carries its content-length.
		want string
	}{
		{"GET", "/html", "", framedChunked},
		{"GET", "/html", "gzip", framedChunked},
		{"GET", "/html", "br;q=0, gzip", framedChunked},
		{"GET", "/html", browser, framedLength},
		{"GET", "/html", "br", framedLength},
		{"HEAD", "/html", "", framedNone},
		{"HEAD", "/html", "gzip", framedNone},
		{"HEAD", "/html", browser, framedLength},
		{"GET", "/json", "", framedChunked},
		{"GET", "/json", "gzip", framedChunked},
		{"GET", "/empty", "", framedChunked},
		{"GET", "/empty", "gzip", framedChunked},
		{"GET", "/404", "gzip", framedChunked},
		{"GET", "/teapot", "", framedChunked},
		{"GET", "/teapot", "gzip", framedChunked},
		{"GET", "/png", "", framedLength},
		{"GET", "/png", "gzip", framedLength},
		{"HEAD", "/png", "", framedLength},
		{"GET", "/bytes", "gzip", framedLength},
		{"GET", "/gzip", "gzip", framedLength},
		{"GET", "/gzip", "", framedChunked},
		{"GET", "/uvicorn-empty", "", framedChunked},
		{"GET", "/uvicorn-empty", "gzip", framedChunked},
		{"GET", "/uvicorn-500", "gzip", framedChunked},
	} {
		for _, rt := range []*http.Transport{h1, h2} {
			req, err := http.NewRequest(row.method, tlsBase+row.path, nil)
			if err != nil {
				t.Fatal(err)
			}
			// A tenant host on 443, which the redirect passes on.
			req.Host = "probe.onbex.co"
			if row.acceptEncoding != "" {
				req.Header.Set("Accept-Encoding", row.acceptEncoding)
			}
			resp, err := rt.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			got := framedAs(t, resp)
			want := row.want
			if resp.ProtoMajor == 2 && want == framedChunked {
				want = framedNone
			}
			if got != want {
				t.Errorf("%s %s, Accept-Encoding %q, %s: %d framed %s (%v), want %s", row.method, row.path, row.acceptEncoding, resp.Proto, resp.StatusCode, got, resp.Header, want)
			}
		}
	}

	// HTTP/1.0 has no chunks: a page ends with its connection, an image
	// keeps its length.
	for _, row := range []struct {
		path       string
		wantLength bool
	}{{"/html", false}, {"/png", true}} {
		answers, closed := keepAliveExchange(t, tlsBase, "GET "+row.path+" HTTP/1.0\r\nHost: probe.onbex.co\r\n\r\n")
		if len(answers) != 1 {
			t.Fatalf("GET %s over HTTP/1.0: %d answers, want one", row.path, len(answers))
		}
		names := answers[0].names
		if slices.Contains(names, "Content-Length") != row.wantLength || slices.Contains(names, "Transfer-Encoding") || !closed {
			t.Errorf("GET %s over HTTP/1.0: %s %q, closed %v; want a length %v, no transfer coding, the connection closed", row.path, answers[0].status, names, closed, row.wantLength)
		}
	}
}

// framingProbeOrigin is the gate's app, a Go server answering as gunicorn's
// and uvicorn's httpbin do.
func framingProbeOrigin() http.HandlerFunc {
	html := "<!DOCTYPE html><html><body>" + strings.Repeat("bex framing probe line\n", 60) + "</body></html>"
	png := append([]byte("\x89PNG\x0D\x0A\x1A\x0A"), bytes.Repeat([]byte{0, 1, 2, 3}, 100)...)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	_, _ = io.WriteString(zw, html)
	_ = zw.Close()
	return func(rw http.ResponseWriter, req *http.Request) {
		// The origin is a Go server, which would type and size an answer
		// itself.
		h := rw.Header()
		h["Content-Type"] = nil
		sized := func(contentType string, status int, body []byte) {
			if contentType != "" {
				h.Set("Content-Type", contentType)
			}
			h.Set("Content-Length", strconv.Itoa(len(body)))
			rw.WriteHeader(status)
			if req.Method != http.MethodHead {
				_, _ = rw.Write(body)
			}
		}
		switch req.URL.Path {
		case "/html":
			sized("text/html; charset=utf-8", http.StatusOK, []byte(html))
		case "/json":
			sized("application/json", http.StatusOK, []byte(`{"slideshow": {"title": "probe"}}`))
		case "/empty":
			// gunicorn's /status/200 and /status/404.
			sized("text/html; charset=utf-8", http.StatusOK, nil)
		case "/404":
			sized("text/html; charset=utf-8", http.StatusNotFound, nil)
		case "/teapot":
			sized("", http.StatusTeapot, []byte(strings.Repeat("-=[ teapot ]=-\n", 9)))
		case "/png":
			sized("image/png", http.StatusOK, png)
		case "/bytes":
			sized("application/octet-stream", http.StatusOK, png[:10])
		case "/gzip":
			h.Set("Content-Encoding", "gzip")
			sized("application/json", http.StatusOK, gz.Bytes())
		case "/uvicorn-empty":
			// uvicorn's empty /status/200: chunked, with no type.
			_ = http.NewResponseController(rw).Flush()
		case "/uvicorn-500":
			rw.WriteHeader(http.StatusInternalServerError)
			_ = http.NewResponseController(rw).Flush()
		}
	}
}

// The framing a client reads.
const (
	framedChunked = "chunked"
	framedLength  = "length"
	framedNone    = "none"
)

// framedAs reads resp whole and says how it was framed: chunked, by its
// length (which must be the body's), or neither.
func framedAs(t *testing.T, resp *http.Response) string {
	t.Helper()
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	cl, sized := resp.Header["Content-Length"]
	switch {
	case len(resp.TransferEncoding) > 0:
		return framedChunked
	case !sized:
		return framedNone
	case resp.Request.Method != http.MethodHead && !slices.Equal(cl, []string{strconv.Itoa(len(body))}):
		t.Errorf("%s %s, %s: Content-Length %q for %d bytes", resp.Request.Method, resp.Request.URL.Path, resp.Proto, cl, len(body))
	}
	return framedLength
}
