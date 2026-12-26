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
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestHeaderOrderOnTheDeployedTraefik is w8-routine/526's actual-proxy gate.
// On bex's Traefik build, with the entrypoints and a web service's chain as
// in production, every HTTP/1.1 answer reads its header in the order
// go-httpbin.onrender.com's read on 2026-12-26
// (docs/render-artifacts/edge-headers.md § The order of an answer's header):
// Date, Content-Type, the framing and Connection first, then the app's
// fields by name in lower case, Server among them, and cf-cache-status and
// CF-RAY last, cf-cache-status among the app's fields where Cloudflare
// decodes Render's proxy's Brotli and Content-Encoding last where it gzips
// it again; port 80's redirects and Cloudflare's refusals in the orders of
// their own. bex.14 fails it: every answer read in Go's sorted order, Cf-Ray
// first and Connection last. Every vary line reads its name in lower case,
// an empty 204 carries Render's proxy's Content-Encoding, and the vary
// Cloudflare adds to an answer the app encoded follows the app's fields
// (w8-routine/528), which bex.16 fails. An answer Cloudflare decodes leads
// with Transfer-Encoding, and a HEAD's with no framing field
// (w8-routine/531), which bex.19 fails. Opt-in: needs Docker.
func TestHeaderOrderOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the header order of the deployed Traefik build's answers")
	}
	text := strings.Repeat("bex header order probe line\n", 40)
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		h := rw.Header()
		// The fields go-httpbin sets on every answer.
		h.Set("Access-Control-Allow-Credentials", "true")
		h.Set("Access-Control-Allow-Origin", "*")
		switch req.URL.Path {
		case "/json":
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("X-Zeta", "1")
			h.Set("A-Alpha", "2")
			h.Add("Set-Cookie", "a=1")
			h.Add("Set-Cookie", "b=2")
		case "/png":
			h.Set("Content-Type", "image/png")
		case "/gzip", "/gzip-vary":
			// go-httpbin's /gzip encodes whatever the request named.
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("Content-Encoding", "gzip")
			if req.URL.Path == "/gzip-vary" {
				h.Set("Vary", "Origin")
			}
			gz := gzip.NewWriter(rw)
			_, _ = io.WriteString(gz, text)
			_ = gz.Close()
			return
		case "/204":
			h.Set("Content-Type", "text/plain; charset=utf-8")
			rw.WriteHeader(http.StatusNoContent)
			return
		case "/stream":
			h.Set("Content-Type", "application/json; charset=utf-8")
			_, _ = io.WriteString(rw, text)
			rw.(http.Flusher).Flush()
		}
		_, _ = io.WriteString(rw, text)
	})
	app := &appv1alpha1.App{}
	app.Name = "probe"
	names, specs := edgeCompressionMiddlewares(app)
	middlewares := tenantEdgeMiddlewares(map[string]any{"probe-https": httpsRedirectSpec, "probe-origin-server": originServerSpec(true)})
	for i, name := range names {
		middlewares[name] = specs[i]
	}
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, origin), edgeTraefikConfig{
		label: "header-order", chain: slices.Concat([]string{"probe-https"}, names, []string{"probe-origin-server"}),
		middlewares: middlewares, tls: true, readyPath: "/json", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})

	fields := ""
	for i := range 256 {
		fields += "X-H" + strconv.Itoa(i) + ": v\r\n"
	}
	request := func(line, header string) string {
		return line + "\r\nHost: probe.onbex.co\r\n" + header + "Connection: close\r\n\r\n"
	}
	acao := []string{"Access-Control-Allow-Credentials", "Access-Control-Allow-Origin"}
	jsonAnswer := func(lead []string, middle ...string) []string {
		return slices.Concat(lead, []string{"A-Alpha"}, acao, middle)
	}
	cookies := []string{"Rndr-Id", "Server", "Set-Cookie", "Set-Cookie", "vary", "X-Render-Origin-Server", "X-Zeta"}
	sized := []string{"Date", "Content-Type", "Content-Length", "Connection"}
	chunked := []string{"Date", "Content-Type", "Transfer-Encoding", "Connection"}
	coded := []string{"Date", "Content-Type", "Content-Length", "Connection", "Cache-Control", "Expires", "Referrer-Policy", "X-Frame-Options", "Server", "CF-RAY"}
	for _, row := range []struct {
		what, base, request string
		want                []string
	}{
		// Chunked where Cloudflare decodes Render's proxy's Brotli, and
		// with no framing field to a HEAD (w8-routine/531).
		{"an app's JSON", tlsBase, request("GET /json HTTP/1.1", ""),
			jsonAnswer(chunked, slices.Concat([]string{"cf-cache-status"}, cookies, []string{"CF-RAY"})...)},
		{"an app's JSON, gzipped", tlsBase, request("GET /json HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			jsonAnswer(chunked, slices.Concat([]string{"cf-cache-status"}, cookies, []string{"Content-Encoding", "CF-RAY"})...)},
		{"an app's JSON to a browser", tlsBase, request("GET /json HTTP/1.1", "Accept-Encoding: gzip, deflate, br, zstd\r\n"),
			jsonAnswer(sized, slices.Concat([]string{"Content-Encoding"}, cookies, []string{"cf-cache-status", "CF-RAY"})...)},
		{"HEAD", tlsBase, request("HEAD /json HTTP/1.1", ""),
			jsonAnswer([]string{"Date", "Content-Type", "Connection"}, slices.Concat(cookies, []string{"cf-cache-status", "CF-RAY"})...)},
		{"an image", tlsBase, request("GET /png HTTP/1.1", ""),
			slices.Concat(sized, acao, []string{"Rndr-Id", "Server", "X-Render-Origin-Server", "cf-cache-status", "CF-RAY"})},
		{"a 204", tlsBase, request("GET /204 HTTP/1.1", ""),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"Content-Encoding", "Rndr-Id", "Server", "vary", "X-Render-Origin-Server", "cf-cache-status", "CF-RAY"})},
		{"a stream", tlsBase, request("GET /stream HTTP/1.1", ""),
			slices.Concat(chunked, acao, []string{"cf-cache-status", "Rndr-Id", "Server", "vary", "X-Render-Origin-Server", "CF-RAY"})},
		// go-httpbin.onrender.com's /gzip (w8-routine/528): passed on as it
		// came to a client that takes gzip, Cloudflare's vary after the
		// app's fields; decoded for one that names no encoding; and the
		// app's own Vary, Cloudflare's value a line beside it.
		{"an app's gzip", tlsBase, request("GET /gzip HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(sized, acao, []string{"Content-Encoding", "Rndr-Id", "Server", "X-Render-Origin-Server", "vary", "cf-cache-status", "CF-RAY"})},
		{"an app's gzip, decoded", tlsBase, request("GET /gzip HTTP/1.1", ""),
			slices.Concat(chunked, acao, []string{"cf-cache-status", "Rndr-Id", "Server", "X-Render-Origin-Server", "vary", "CF-RAY"})},
		{"an app's gzip with its own Vary", tlsBase, request("GET /gzip-vary HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(sized, acao, []string{"Content-Encoding", "Rndr-Id", "Server", "vary", "vary", "X-Render-Origin-Server", "cf-cache-status", "CF-RAY"})},
		{"port 80's 301", base, request("GET /json HTTP/1.1", ""),
			[]string{"Date", "Content-Type", "Content-Length", "Connection", "Location", "cf-cache-status", "Server", "CF-RAY"}},
		{"port 80's 307", base, request("POST /json HTTP/1.1", "Content-Length: 0\r\n"),
			[]string{"Date", "Content-Length", "Connection", "Location", "cf-cache-status", "Server", "CF-RAY"}},
		{"TRACE", tlsBase, request("TRACE / HTTP/1.1", ""),
			[]string{"Server", "Date", "Content-Type", "Content-Length", "Connection", "CF-RAY"}},
		{"PURGE", tlsBase, request("PURGE / HTTP/1.1", ""),
			[]string{"Date", "Content-Type", "Content-Length", "Connection", "X-Frame-Options", "Cache-Control", "Expires", "Referrer-Policy", "Server", "CF-RAY"}},
		{"a method Cloudflare does not pass", tlsBase, request("FOO / HTTP/1.1", ""),
			[]string{"Date", "Content-Length", "Connection", "cf-cache-status", "Server", "CF-RAY"}},
		{"error 1000", tlsBase, request("GET / HTTP/1.1", "CDN-Loop: cloudflare; loops=16\r\n"), coded},
		{"too many header fields", tlsBase, request("GET / HTTP/1.1", fields),
			[]string{"Date", "Content-Length", "Connection", "Server", "Cache-Control", "CF-RAY"}},
		{"a control byte in a value", tlsBase, request("GET / HTTP/1.1", "X-V: a\x01b\r\n"),
			[]string{"Date", "Content-Length", "Connection", "CF-RAY"}},
		{"a cut-short escape's 520", tlsBase, request("GET /100% HTTP/1.1", ""), coded},
		{"a cut-short escape's 400 over plain HTTP", base, request("GET /100% HTTP/1.1", ""),
			[]string{"Date", "Content-Type", "Content-Length", "Connection", "cf-cache-status", "Server", "CF-RAY"}},
	} {
		answers, _ := keepAliveExchange(t, row.base, row.request)
		if len(answers) != 1 {
			t.Errorf("%s: %d answers, want one", row.what, len(answers))
			continue
		}
		if got := answers[0].names; !slices.Equal(got, row.want) {
			t.Errorf("%s: %s:\n got %q\nwant %q", row.what, answers[0].status, got, row.want)
		}
	}
}
