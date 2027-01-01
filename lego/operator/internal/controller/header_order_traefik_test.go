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
	"cmp"
	"compress/gzip"
	"compress/zlib"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"golang.org/x/net/http2"
	"golang.org/x/net/http2/hpack"

	"github.com/bex-co/bex/lego/operator/internal/staticserver"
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
// (w8-routine/531), which bex.19 fails. An app's field names read in lower
// case, whatever case the app wrote, but for those Cloudflare spells itself
// (w8-routine/538), which bex.27 fails: every name read in Go's canonical
// case. An app's deflate, which Cloudflare decodes for every client and
// gzips again for one that takes gzip, reads as an answer it decodes, its
// own Content-Encoding last, and its HEAD with that Content-Encoding after
// cf-cache-status (w8-routine/540), which bex.28 fails: the app's deflate
// passed on. A strong ETag Cloudflare weakens reads where the
// Content-Encoding it took out stood (w8-routine/548), which bex.35 fails. A
// stream the app gives no type, which Cloudflare encodes itself, reads
// cf-cache-status after the app's fields and then its Content-Encoding, with
// no vary (w8-routine/552), which bex.38 fails. The cf-cache-status of an
// answer Cloudflare decodes reads in the place of the ETag it weakened or
// dropped, or else of the Content-Encoding it took out (w8-routine/554), which
// bex.42 fails beside a Content-Disposition. In an answer the app encoded
// that Cloudflare decodes, that ETag reads in the place of the Accept-Ranges
// it dropped, or else after its vary, and cf-cache-status in the app's
// Content-Encoding's; and in a stream Cloudflare encodes itself, the ETag
// so too, and cf-cache-status in the app's ETag's (w8-routine/558), which
// bex.45 fails. An image whose app lists Accept-Encoding in a Vary of its own,
// which Cloudflare passes on as it came, reads as any other (w8-routine/562),
// which bex.49 fails. In an answer the app encoded and named no length for, a
// HEAD's cf-cache-status reads in the place of the Accept-Ranges Cloudflare
// dropped, and a chunked one's vary in the place after cf-cache-status's
// (w8-routine/563), which bex.50 fails. An answer of a type only Cloudflare
// encodes, and a HEAD's, reads as such a stream (w8-routine/568), which bex.52
// fails.
// Opt-in: needs Docker.
func TestHeaderOrderOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the header order of the deployed Traefik build's answers")
	}
	base, tlsBase := runHeaderOrderEdge(t, "header-order")

	fields := ""
	for i := range 256 {
		fields += "X-H" + strconv.Itoa(i) + ": v\r\n"
	}
	request := func(line, header string) string {
		return line + "\r\nHost: probe.onbex.co\r\n" + header + "Connection: close\r\n\r\n"
	}
	acao := []string{"access-control-allow-credentials", "access-control-allow-origin"}
	jsonAnswer := func(lead []string, middle ...string) []string {
		return slices.Concat(lead, []string{"a-alpha"}, acao, middle)
	}
	cookies := []string{"rndr-id", "Server", "Set-Cookie", "Set-Cookie", "vary", "x-render-origin-server", "x-zeta"}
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
			slices.Concat(sized, acao, []string{"rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		// go-httpbin.onrender.com's /response-headers on image/png with a
		// Vary of the app's own (w8-routine/562).
		{"an image with the app's Vary", tlsBase, request("GET /png?vary HTTP/1.1", ""),
			slices.Concat(sized, acao, []string{"rndr-id", "Server", "vary", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		{"an image with the app's Vary, to gzip", tlsBase, request("GET /png?vary HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(sized, acao, []string{"rndr-id", "Server", "vary", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		// go-httpbin.onrender.com's /response-headers (w8-routine/538):
		// Accept-Ranges, Age, Cache-Control, Server and Set-Cookie in
		// Cloudflare's spelling, every other name in lower case, the one the
		// app wrote as x-API-key too; and an absolute Location by name, where
		// it leads over HTTP/2 (w8-routine/599).
		{"the fields Cloudflare spells itself", tlsBase, request("GET /fields HTTP/1.1", ""),
			slices.Concat(sized, []string{"Accept-Ranges"}, acao, []string{"Age", "Cache-Control", "etag", "expires", "location", "rndr-id", "Server",
				"www-authenticate", "x-api-key", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		// go-httpbin.onrender.com's /response-headers of a type Render's
		// proxy compresses (w8-routine/548): the ETag Cloudflare weakened
		// where the Content-Encoding it took out stood, cf-cache-status
		// where the app's ETag did, and no Accept-Ranges; with a Range, as
		// the app sent them.
		{"an ETag Cloudflare weakens", tlsBase, request("GET /tagged HTTP/1.1", ""),
			slices.Concat(chunked, acao, []string{"content-disposition", "etag", "content-language", "cf-cache-status", "expires", "rndr-id", "Server", "vary", "x-render-origin-server", "CF-RAY"})},
		{"an ETag Cloudflare weakens, gzipped", tlsBase, request("GET /tagged HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, acao, []string{"content-disposition", "etag", "content-language", "cf-cache-status", "expires", "rndr-id", "Server", "vary", "x-render-origin-server", "Content-Encoding", "CF-RAY"})},
		{"HEAD of an ETag Cloudflare weakens", tlsBase, request("HEAD /tagged HTTP/1.1", ""),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "Server", "vary", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		// its ETag weak, and one that is no quoted tag, which Cloudflare
		// drops (w8-routine/554).
		{"a weak ETag", tlsBase, request("GET /tagged-weak HTTP/1.1", ""),
			slices.Concat(chunked, acao, []string{"content-disposition", "cf-cache-status", "content-language", "etag", "expires", "rndr-id", "Server", "vary", "x-render-origin-server", "CF-RAY"})},
		{"an ETag Cloudflare drops", tlsBase, request("GET /tagged-unquoted HTTP/1.1", ""),
			slices.Concat(chunked, acao, []string{"content-disposition", "content-language", "cf-cache-status", "expires", "rndr-id", "Server", "vary", "x-render-origin-server", "CF-RAY"})},
		{"HEAD of an ETag Cloudflare drops", tlsBase, request("HEAD /tagged-unquoted HTTP/1.1", ""),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"content-disposition", "cf-cache-status", "content-language", "expires", "rndr-id", "Server", "vary", "x-render-origin-server", "CF-RAY"})},
		{"an ETag to a browser", tlsBase, request("GET /tagged HTTP/1.1", "Accept-Encoding: gzip, deflate, br, zstd\r\n"),
			slices.Concat(sized, []string{"Accept-Ranges"}, acao, []string{"content-disposition", "Content-Encoding", "content-language", "etag", "expires", "rndr-id", "Server", "vary", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		{"a Range the app ignores", tlsBase, request("GET /tagged HTTP/1.1", "Range: bytes=0-9\r\n"),
			slices.Concat(sized, []string{"Accept-Ranges"}, acao, []string{"content-disposition", "content-language", "etag", "expires", "rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		{"a Range the app ignores, gzipped", tlsBase, request("GET /tagged HTTP/1.1", "Range: bytes=0-9\r\nAccept-Encoding: gzip\r\n"),
			slices.Concat(sized, []string{"Accept-Ranges"}, acao, []string{"content-disposition", "Content-Encoding", "content-language", "etag", "expires", "rndr-id", "Server", "vary", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		// go-httpbin.onrender.com's /response-headers with a
		// Content-Encoding of br, which its body is not in, to a client that
		// takes gzip (w8-routine/558): the ETag Cloudflare weakened in the
		// Accept-Ranges' place, or else after its vary; where it dropped the
		// ETag, its vary in the Accept-Ranges' place; and cf-cache-status in
		// the app's Content-Encoding's.
		{"an ETag Cloudflare weakens on an app's br", tlsBase, request("GET /tagged?br HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, []string{"etag"}, acao, []string{"content-disposition", "cf-cache-status", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "vary", "Content-Encoding", "CF-RAY"})},
		{"an ETag Cloudflare weakens on an app's br with no Accept-Ranges", tlsBase, request("GET /tagged?br&unranged HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, acao, []string{"content-disposition", "cf-cache-status", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "vary", "etag", "Content-Encoding", "CF-RAY"})},
		{"an ETag Cloudflare drops on an app's br", tlsBase, request("GET /tagged-unquoted?br HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, []string{"vary"}, acao, []string{"content-disposition", "cf-cache-status", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "Content-Encoding", "CF-RAY"})},
		{"a weak ETag on an app's br", tlsBase, request("GET /tagged-weak?br HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, acao, []string{"content-disposition", "cf-cache-status", "content-language", "etag", "expires", "rndr-id", "Server", "x-render-origin-server", "vary", "Content-Encoding", "CF-RAY"})},
		{"HEAD of an ETag Cloudflare weakens on an app's br", tlsBase, request("HEAD /tagged?br&unranged HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "Content-Encoding", "CF-RAY"})},
		{"HEAD of an ETag Cloudflare drops on an app's br", tlsBase, request("HEAD /tagged-unquoted?br HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"content-disposition", "cf-cache-status", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "Content-Encoding", "CF-RAY"})},
		// the same with Accept-Ranges to a HEAD, and with no length of the
		// app's, to a HEAD and chunked (w8-routine/563).
		{"HEAD of an ETag and Accept-Ranges on an app's br", tlsBase, request("HEAD /tagged?br HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "Content-Encoding", "CF-RAY"})},
		{"HEAD of an ETag and Accept-Ranges on an app's br with no length", tlsBase, request("HEAD /tagged?br&unsized HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat([]string{"Date", "Content-Type", "Connection", "cf-cache-status"}, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "Content-Encoding", "CF-RAY"})},
		{"an ETag Cloudflare weakens on an app's chunked br", tlsBase, request("GET /tagged?br&unsized HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, []string{"etag"}, acao, []string{"content-disposition", "cf-cache-status", "content-language", "vary", "expires", "rndr-id", "Server", "x-render-origin-server", "Content-Encoding", "CF-RAY"})},
		{"a weak ETag on an app's chunked br", tlsBase, request("GET /tagged-weak?br&unsized HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, []string{"vary"}, acao, []string{"content-disposition", "cf-cache-status", "content-language", "etag", "expires", "rndr-id", "Server", "x-render-origin-server", "Content-Encoding", "CF-RAY"})},
		{"a 204", tlsBase, request("GET /204 HTTP/1.1", ""),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"Content-Encoding", "rndr-id", "Server", "vary", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		{"a stream", tlsBase, request("GET /stream HTTP/1.1", ""),
			slices.Concat(chunked, acao, []string{"cf-cache-status", "rndr-id", "Server", "vary", "x-render-origin-server", "CF-RAY"})},
		// httpbin.onrender.com's /stream/chars/20/10 (w8-routine/552).
		{"a stream with no type of the app's", tlsBase, request("GET /untyped-stream HTTP/1.1", ""),
			slices.Concat(chunked, acao, []string{"rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		{"a stream with no type of the app's, gzipped", tlsBase, request("GET /untyped-stream HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, acao, []string{"rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "Content-Encoding", "CF-RAY"})},
		// go-httpbin.onrender.com's /response-headers on font/ttf, which
		// Cloudflare encodes itself too (w8-routine/558).
		{"an ETag Cloudflare weakens on a stream with no type of the app's", tlsBase, request("GET /untyped-stream?tagged HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, []string{"etag"}, acao, []string{"content-disposition", "content-language", "cf-cache-status", "expires", "rndr-id", "Server", "x-render-origin-server", "Content-Encoding", "CF-RAY"})},
		// /response-headers on font/ttf itself, and to a HEAD, with a length of
		// the app's and with none (w8-routine/568).
		{"a font", tlsBase, request("GET /tagged?font HTTP/1.1", ""),
			slices.Concat(sized, []string{"Accept-Ranges"}, acao, []string{"content-disposition", "content-language", "etag", "expires", "rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		{"a font, gzipped", tlsBase, request("GET /tagged?font HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, []string{"etag"}, acao, []string{"content-disposition", "content-language", "cf-cache-status", "expires", "rndr-id", "Server", "x-render-origin-server", "Content-Encoding", "CF-RAY"})},
		{"HEAD of a font", tlsBase, request("HEAD /tagged?font HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat([]string{"Date", "Content-Type", "Connection", "cf-cache-status"}, acao, []string{"content-disposition", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "etag", "Content-Encoding", "CF-RAY"})},
		{"HEAD of a font with no length", tlsBase, request("HEAD /tagged?font&unsized HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat([]string{"Date", "Content-Type", "Connection", "etag"}, acao, []string{"content-disposition", "content-language", "expires", "rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "Content-Encoding", "CF-RAY"})},
		// go-httpbin.onrender.com's /gzip (w8-routine/528): passed on as it
		// came to a client that takes gzip, Cloudflare's vary after the
		// app's fields; decoded for one that names no encoding; and the
		// app's own Vary, Cloudflare's value a line beside it.
		{"an app's gzip", tlsBase, request("GET /gzip HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(sized, acao, []string{"Content-Encoding", "rndr-id", "Server", "x-render-origin-server", "vary", "cf-cache-status", "CF-RAY"})},
		{"an app's gzip, decoded", tlsBase, request("GET /gzip HTTP/1.1", ""),
			slices.Concat(chunked, acao, []string{"cf-cache-status", "rndr-id", "Server", "x-render-origin-server", "vary", "CF-RAY"})},
		{"an app's gzip with its own Vary", tlsBase, request("GET /gzip-vary HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(sized, acao, []string{"Content-Encoding", "rndr-id", "Server", "vary", "vary", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
		// go-httpbin.onrender.com's /deflate and HEAD /gzip (w8-routine/540):
		// decoded for every client, gzipped again for one that takes gzip,
		// with Cloudflare's vary and Content-Encoding last; a HEAD's names
		// that Content-Encoding after cf-cache-status, and none to a client
		// that does not take gzip.
		{"an app's deflate, gzipped again", tlsBase, request("GET /deflate HTTP/1.1", "Accept-Encoding: gzip, deflate\r\n"),
			slices.Concat(chunked, acao, []string{"cf-cache-status", "rndr-id", "Server", "x-render-origin-server", "vary", "Content-Encoding", "CF-RAY"})},
		{"an app's deflate, decoded", tlsBase, request("GET /deflate HTTP/1.1", "Accept-Encoding: deflate\r\n"),
			slices.Concat(chunked, acao, []string{"cf-cache-status", "rndr-id", "Server", "x-render-origin-server", "vary", "CF-RAY"})},
		{"HEAD of an app's deflate", tlsBase, request("HEAD /deflate HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "Content-Encoding", "CF-RAY"})},
		{"HEAD of an app's gzip, decoded", tlsBase, request("HEAD /gzip HTTP/1.1", ""),
			slices.Concat([]string{"Date", "Content-Type", "Connection"}, acao, []string{"rndr-id", "Server", "x-render-origin-server", "cf-cache-status", "CF-RAY"})},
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
			[]string{"Date", "Content-Type", "Transfer-Encoding", "Connection", "cf-cache-status", "Server", "CF-RAY"}},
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

// TestHTTP2HeaderOrderOnTheDeployedTraefik is w8-routine/536's actual-proxy
// gate. On bex's Traefik build, with a web service's chain as in production,
// every HTTP/2 answer reads its header in the order
// go-httpbin.onrender.com's read with curl --http2 on 2026-12-27
// (docs/render-artifacts/edge-headers.md § The order of an answer's header),
// as over HTTP/1.1 but with no framing field and where Cloudflare decodes
// a GET's answer: date, content-type and content-length first, the app's
// fields by name, server among them, and cf-cache-status and cf-ray last,
// cf-cache-status ahead of the content-encoding Cloudflare writes where it
// gzips Render's proxy's Brotli again for a GET, after the vary it adds to
// an answer the app encoded where it decodes that, and among the app's
// fields for a POST's, as over HTTP/1.1; Cloudflare's own answers in the
// orders they read over HTTP/1.1. bex.24 fails it: every answer read in Go's
// sorted order, cf-cache-status and cf-ray first and content-length last. A
// stream the app gives no type reads as over HTTP/1.1 (w8-routine/552), which
// bex.38 fails. The cf-cache-status of a GET's and a HEAD's answer whose
// Accept-Ranges Cloudflare drops reads in that field's place
// (w8-routine/554), which bex.42 fails. In an answer the app encoded that
// Cloudflare decodes, the ETag it weakened reads as over HTTP/1.1, and a GET's
// cf-cache-status in the place of the app's ETag, or else of the Accept-Ranges
// it dropped (w8-routine/558), which bex.45 fails. A POST's image whose app
// lists Accept-Encoding in a Vary of its own reads cf-cache-status after the
// app's fields (w8-routine/562), which bex.49 fails. The vary Cloudflare adds
// to an answer the app encoded comes ahead of cf-cache-status where both follow
// the app's fields, and a HEAD's cf-cache-status reads in the place of the
// Accept-Ranges Cloudflare dropped where the app named a length
// (w8-routine/563), which bex.50 fails. An answer of a type only Cloudflare
// encodes, and a HEAD's, reads as over HTTP/1.1 but for where its
// cf-cache-status goes (w8-routine/568), which bex.52 fails. Of an answer's
// Location values the last that does not start with a slash leads the app's
// fields, and each other stands by name (w8-routine/599), which bex.71 fails. An
// answer a 103 Early Hints came before ends with server-timing, or names it in
// the app's own (w8-routine/m1006), which bex.72 fails.
// Opt-in: needs Docker.
func TestHTTP2HeaderOrderOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the HTTP/2 header order of the deployed Traefik build's answers")
	}
	_, tlsBase := runHeaderOrderEdge(t, "h2-header-order")

	fields := make([]string, 0, 2*257)
	for i := range 257 {
		fields = append(fields, "x-h"+strconv.Itoa(i), "v")
	}
	acao := []string{"access-control-allow-credentials", "access-control-allow-origin"}
	jsonAnswer := func(lead []string, middle ...string) []string {
		return slices.Concat([]string{":status"}, lead, []string{"a-alpha"}, acao, middle)
	}
	cookies := []string{"rndr-id", "server", "set-cookie", "set-cookie", "vary", "x-render-origin-server", "x-zeta"}
	typed := []string{"date", "content-type"}
	sized := []string{"date", "content-type", "content-length"}
	coded := []string{":status", "date", "content-type", "content-length", "cache-control", "expires", "referrer-policy", "x-frame-options", "server", "cf-ray"}
	front := []string{":status", "server", "date", "content-type", "content-length", "cf-ray"}
	for _, row := range []struct {
		what, method, path string
		header             []string
		want               []string
	}{
		// No length where Cloudflare decodes Render's proxy's Brotli, nor
		// to a HEAD (w8-routine/531), and cf-cache-status after the app's
		// fields.
		{"an app's JSON", "GET", "/json", nil,
			jsonAnswer(typed, slices.Concat(cookies, []string{"cf-cache-status", "cf-ray"})...)},
		{"an app's JSON, gzipped", "GET", "/json", []string{"accept-encoding", "gzip"},
			jsonAnswer(typed, slices.Concat(cookies, []string{"cf-cache-status", "content-encoding", "cf-ray"})...)},
		// go-httpbin.onrender.com's POST /post, /gzip and DELETE /delete:
		// cf-cache-status among the app's fields, as over HTTP/1.1.
		{"a POST of an app's JSON", "POST", "/json", nil,
			jsonAnswer(typed, slices.Concat([]string{"cf-cache-status"}, cookies, []string{"cf-ray"})...)},
		{"a POST of an app's JSON, gzipped", "POST", "/json", []string{"accept-encoding", "gzip"},
			jsonAnswer(typed, slices.Concat([]string{"cf-cache-status"}, cookies, []string{"content-encoding", "cf-ray"})...)},
		{"an app's JSON to a browser", "GET", "/json", []string{"accept-encoding", "gzip, deflate, br, zstd"},
			jsonAnswer(sized, slices.Concat([]string{"content-encoding"}, cookies, []string{"cf-cache-status", "cf-ray"})...)},
		{"HEAD", "HEAD", "/json", nil,
			jsonAnswer(typed, slices.Concat(cookies, []string{"cf-cache-status", "cf-ray"})...)},
		{"an image", "GET", "/png", nil,
			slices.Concat([]string{":status"}, sized, acao, []string{"rndr-id", "server", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		// go-httpbin.onrender.com's /response-headers on image/png with a
		// vary of the app's own (w8-routine/562).
		{"a POST of an image with the app's vary", "POST", "/png?vary", nil,
			slices.Concat([]string{":status"}, sized, acao, []string{"rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		{"a 204", "GET", "/204", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"content-encoding", "rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		// go-httpbin.onrender.com's /response-headers with Accept-Ranges and
		// an ETag, strong (w8-routine/548), weak and no quoted tag: where
		// Cloudflare drops the Accept-Ranges, cf-cache-status in its place to
		// a GET and a HEAD, and with an ETag it drops too, in the
		// content-encoding's and after the app's fields (w8-routine/554).
		{"an ETag Cloudflare weakens", "GET", "/tagged", nil,
			slices.Concat([]string{":status"}, typed, []string{"cf-cache-status"}, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "server", "vary", "x-render-origin-server", "cf-ray"})},
		{"an ETag Cloudflare weakens, gzipped", "GET", "/tagged", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"cf-cache-status"}, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "server", "vary", "x-render-origin-server", "content-encoding", "cf-ray"})},
		{"HEAD of an ETag Cloudflare weakens", "HEAD", "/tagged", nil,
			slices.Concat([]string{":status"}, typed, []string{"cf-cache-status"}, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "server", "vary", "x-render-origin-server", "cf-ray"})},
		{"a POST of an ETag Cloudflare weakens", "POST", "/tagged", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"content-disposition", "etag", "content-language", "cf-cache-status", "expires", "rndr-id", "server", "vary", "x-render-origin-server", "cf-ray"})},
		{"an ETag to a browser", "GET", "/tagged", []string{"accept-encoding", "gzip, deflate, br, zstd"},
			slices.Concat([]string{":status"}, sized, []string{"accept-ranges"}, acao, []string{"content-disposition", "content-encoding", "content-language", "etag", "expires", "rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		{"a weak ETag", "GET", "/tagged-weak", nil,
			slices.Concat([]string{":status"}, typed, []string{"cf-cache-status"}, acao, []string{"content-disposition", "content-language", "etag", "expires", "rndr-id", "server", "vary", "x-render-origin-server", "cf-ray"})},
		{"an ETag Cloudflare drops", "GET", "/tagged-unquoted", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"content-disposition", "cf-cache-status", "content-language", "expires", "rndr-id", "server", "vary", "x-render-origin-server", "cf-ray"})},
		{"HEAD of an ETag Cloudflare drops", "HEAD", "/tagged-unquoted", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"content-disposition", "content-language", "expires", "rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		// go-httpbin.onrender.com's /response-headers with a content-encoding
		// of br, which its body is not in, to a client that takes gzip
		// (w8-routine/558).
		{"an ETag Cloudflare weakens on an app's br", "GET", "/tagged?br", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"etag"}, acao, []string{"content-disposition", "content-language", "cf-cache-status", "expires", "rndr-id", "server", "x-render-origin-server", "vary", "content-encoding", "cf-ray"})},
		{"an ETag Cloudflare weakens on an app's br with no Accept-Ranges", "GET", "/tagged?br&unranged", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, acao, []string{"content-disposition", "content-language", "cf-cache-status", "expires", "rndr-id", "server", "x-render-origin-server", "vary", "etag", "content-encoding", "cf-ray"})},
		{"an ETag Cloudflare drops on an app's br", "GET", "/tagged-unquoted?br", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, acao, []string{"content-disposition", "content-language", "cf-cache-status", "expires", "rndr-id", "server", "x-render-origin-server", "vary", "content-encoding", "cf-ray"})},
		{"a weak ETag on an app's br", "GET", "/tagged-weak?br", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"cf-cache-status"}, acao, []string{"content-disposition", "content-language", "etag", "expires", "rndr-id", "server", "x-render-origin-server", "vary", "content-encoding", "cf-ray"})},
		{"a POST of an ETag Cloudflare weakens on an app's br", "POST", "/tagged?br", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"etag"}, acao, []string{"content-disposition", "cf-cache-status", "content-language", "expires", "rndr-id", "server", "x-render-origin-server", "vary", "content-encoding", "cf-ray"})},
		// the same to a HEAD, with a length of the app's and with none, and
		// chunked (w8-routine/563).
		{"HEAD of an ETag Cloudflare weakens on an app's br", "HEAD", "/tagged?br", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"cf-cache-status"}, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "server", "x-render-origin-server", "content-encoding", "cf-ray"})},
		{"HEAD of an ETag Cloudflare weakens on an app's br with no length", "HEAD", "/tagged?br&unsized", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, acao, []string{"content-disposition", "etag", "content-language", "expires", "rndr-id", "server", "x-render-origin-server", "cf-cache-status", "content-encoding", "cf-ray"})},
		{"an ETag Cloudflare drops on an app's chunked br", "GET", "/tagged-unquoted?br&unsized", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"vary"}, acao, []string{"content-disposition", "content-language", "cf-cache-status", "expires", "rndr-id", "server", "x-render-origin-server", "content-encoding", "cf-ray"})},
		{"a stream", "GET", "/stream", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		// httpbin.onrender.com's /stream/chars/20/10 (w8-routine/552).
		{"a stream with no type of the app's", "GET", "/untyped-stream", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"rndr-id", "server", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		{"a stream with no type of the app's, gzipped", "GET", "/untyped-stream", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, acao, []string{"rndr-id", "server", "x-render-origin-server", "cf-cache-status", "content-encoding", "cf-ray"})},
		// go-httpbin.onrender.com's /response-headers on font/ttf, which
		// Cloudflare encodes itself too (w8-routine/558).
		{"an ETag Cloudflare weakens on a stream with no type of the app's", "GET", "/untyped-stream?tagged", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"etag"}, acao, []string{"content-disposition", "content-language", "expires", "rndr-id", "server", "x-render-origin-server", "cf-cache-status", "content-encoding", "cf-ray"})},
		// /response-headers on font/ttf itself, and to a HEAD (w8-routine/568).
		{"a font, gzipped", "GET", "/tagged?font", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"etag"}, acao, []string{"content-disposition", "content-language", "expires", "rndr-id", "server", "x-render-origin-server", "cf-cache-status", "content-encoding", "cf-ray"})},
		{"a POST of a font, gzipped", "POST", "/tagged?font", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, []string{"etag"}, acao, []string{"content-disposition", "content-language", "cf-cache-status", "expires", "rndr-id", "server", "x-render-origin-server", "content-encoding", "cf-ray"})},
		{"HEAD of a font", "HEAD", "/tagged?font", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, acao, []string{"content-disposition", "content-language", "expires", "rndr-id", "server", "x-render-origin-server", "etag", "cf-cache-status", "content-encoding", "cf-ray"})},
		// go-httpbin.onrender.com's /gzip: passed on as it came to a client
		// that takes gzip and decoded for one that names no encoding, each
		// with Cloudflare's vary after the app's fields and cf-cache-status
		// after that (w8-routine/563).
		{"an app's gzip", "GET", "/gzip", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, sized, acao, []string{"content-encoding", "rndr-id", "server", "x-render-origin-server", "vary", "cf-cache-status", "cf-ray"})},
		{"an app's gzip, decoded", "GET", "/gzip", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"rndr-id", "server", "x-render-origin-server", "vary", "cf-cache-status", "cf-ray"})},
		{"a POST of an app's gzip, decoded", "POST", "/gzip", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"cf-cache-status", "rndr-id", "server", "x-render-origin-server", "vary", "cf-ray"})},
		{"an app's gzip with its own Vary", "GET", "/gzip-vary", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, sized, acao, []string{"content-encoding", "rndr-id", "server", "vary", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		// go-httpbin.onrender.com's /deflate and its HEAD (w8-routine/540):
		// decoded and gzipped again, as an answer Cloudflare decodes, and the
		// HEAD's content-encoding after cf-cache-status too.
		{"an app's deflate, gzipped again", "GET", "/deflate", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, acao, []string{"rndr-id", "server", "x-render-origin-server", "vary", "cf-cache-status", "content-encoding", "cf-ray"})},
		{"HEAD of an app's deflate", "HEAD", "/deflate", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status"}, typed, acao, []string{"rndr-id", "server", "x-render-origin-server", "cf-cache-status", "content-encoding", "cf-ray"})},
		// go-httpbin.onrender.com's /response-headers with a Location or more
		// (w8-routine/599).
		{"an absolute Location", "GET", "/located?location=https://example.com/a", nil,
			slices.Concat([]string{":status"}, typed, []string{"location"}, acao, []string{"content-location", "rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		{"HEAD of an absolute Location", "HEAD", "/located?location=https://example.com/a", nil,
			slices.Concat([]string{":status"}, typed, []string{"location"}, acao, []string{"content-location", "rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		{"a POST of a Location that is a relative path", "POST", "/located?location=x", []string{"accept-encoding", "gzip, deflate, br, zstd"},
			slices.Concat([]string{":status"}, sized, []string{"location"}, acao, []string{"content-encoding", "content-location", "rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		{"a Location of a path from the root", "GET", "/located?location=/get", nil,
			slices.Concat([]string{":status"}, typed, acao, []string{"content-location", "location", "rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		{"two Locations", "GET", "/located?location=https://example.com/a&location=/get", nil,
			slices.Concat([]string{":status"}, typed, []string{"location"}, acao, []string{"content-location", "location", "rndr-id", "server", "vary", "x-render-origin-server", "cf-cache-status", "cf-ray"})},
		{"TRACE", "TRACE", "/", nil, front},
		// The empty 400 (w8-routine/566), for which bex.51 reset the stream.
		{"a control byte in a value", "GET", "/", []string{"x-v", "a\x01b"}, []string{":status", "date", "content-length", "cf-ray"}},
		{"a path Cloudflare cannot parse", "GET", "/%zz", nil, front},
		{"PURGE", "PURGE", "/", nil,
			[]string{":status", "date", "content-type", "content-length", "x-frame-options", "cache-control", "expires", "referrer-policy", "server", "cf-ray"}},
		{"a method Cloudflare does not pass", "FOO", "/", nil,
			[]string{":status", "date", "content-length", "cf-cache-status", "server", "cf-ray"}},
		{"error 1000", "GET", "/", []string{"cdn-loop", "cloudflare; loops=16"}, coded},
		{"too many header fields", "GET", "/", fields,
			[]string{":status", "date", "content-length", "server", "cache-control", "cf-ray"}},
		{"a cut-short escape's 520", "GET", "/100%", nil, coded},
	} {
		if got := h2HeaderNames(t, tlsBase, row.method, row.path, row.header...); !slices.Equal(got, row.want) {
			t.Errorf("%s: %s %s:\n got %q\nwant %q", row.what, row.method, row.path, got, row.want)
		}
	}
	// httpbin-1.onrender.com's /response-headers once it has sent a Link, with no
	// Server-Timing of the app's and with one (w8-routine/m1006).
	for path, want := range map[string][]string{
		"/hinted":       {"link", "rndr-id", "server", "x-render-origin-server", "cf-cache-status", "cf-ray", "server-timing"},
		"/hinted-timed": {"link", "rndr-id", "server", "server-timing", "x-render-origin-server", "cf-cache-status", "cf-ray"},
	} {
		h2HeaderNames(t, tlsBase, "GET", path)
		c := h2Dial(t, tlsBase)
		c.request(t, 1, true, "GET", path)
		if got := fieldNames(c.answer(t, 1, path)); !slices.Equal(got, []string{":status", "link"}) {
			t.Errorf("GET %s: no 103 Early Hints first, but %q", path, got)
			_ = c.conn.Close()
			continue
		}
		if got := fieldNames(c.answer(t, 1, path)); !slices.Equal(got, slices.Concat([]string{":status"}, sized, acao, want)) {
			t.Errorf("GET %s after a 103:\n got %q\nwant %q", path, got, want)
		}
		_ = c.conn.Close()
	}
}

// h2HeaderNames sends one request over HTTP/2 to tlsBase for probe.onbex.co,
// with header's name and value pairs, and returns the names of its answer's
// header fields in the order the server wrote them, :status first. Go's
// client reads them into a map, which has no order.
func h2HeaderNames(t *testing.T, tlsBase, method, path string, header ...string) []string {
	t.Helper()
	return fieldNames(h2AnswerFields(t, tlsBase, method, path, header...))
}

func fieldNames(fields []hpack.HeaderField) []string {
	names := make([]string, 0, len(fields))
	for _, hf := range fields {
		names = append(names, hf.Name)
	}
	return names
}

// h2AnswerFields is h2HeaderNames' request, and returns its answer's header
// fields, names and values, in the order the server wrote them. header may
// name a field more than once, each pair a field line of its own.
func h2AnswerFields(t *testing.T, tlsBase, method, path string, header ...string) []hpack.HeaderField {
	t.Helper()
	c := h2Dial(t, tlsBase)
	defer func() { _ = c.conn.Close() }()
	c.request(t, 1, true, method, path, header...)
	return c.answer(t, 1, method+" "+path)
}

// answer reads frames until the header of the answer on stream, to the
// request what, and returns its fields.
func (c h2Conn) answer(t *testing.T, stream uint32, what string) []hpack.HeaderField {
	t.Helper()
	for {
		f, err := c.fr.ReadFrame()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
		switch f := f.(type) {
		case *http2.SettingsFrame:
			if !f.IsAck() {
				_ = c.fr.WriteSettingsAck()
			}
		case *http2.MetaHeadersFrame:
			if f.StreamID == stream {
				return f.Fields
			}
		case *http2.RSTStreamFrame:
			t.Fatalf("%s: stream reset with %v", what, f.ErrCode)
		case *http2.GoAwayFrame:
			t.Fatalf("%s: GOAWAY %v", what, f.ErrCode)
		}
	}
}

// h2Conn is an HTTP/2 connection to the edge whose frames the test writes
// and reads itself.
type h2Conn struct {
	conn net.Conn
	fr   *http2.Framer
}

// h2DialRaw opens a connection to tlsBase for probe.onbex.co that has agreed on
// HTTP/2 and sent nothing of it.
func h2DialRaw(t *testing.T, tlsBase string) net.Conn {
	t.Helper()
	tcp, err := net.Dial("tcp", strings.TrimPrefix(tlsBase, "https://"))
	if err != nil {
		t.Fatal(err)
	}
	return h2Handshake(t, tcp)
}

// h2Handshake is h2DialRaw on a connection to the edge already open.
func h2Handshake(t *testing.T, tcp net.Conn) net.Conn {
	t.Helper()
	conn := tls.Client(tcp, &tls.Config{InsecureSkipVerify: true, ServerName: "probe.onbex.co", NextProtos: []string{"h2"}})
	if err := conn.Handshake(); err != nil {
		_ = tcp.Close()
		t.Fatal(err)
	}
	if p := conn.ConnectionState().NegotiatedProtocol; p != "h2" {
		_ = conn.Close()
		t.Fatalf("negotiated %q, want h2", p)
	}
	return conn
}

// h2Dial opens an HTTP/2 connection to tlsBase for probe.onbex.co, its
// preface and settings written.
func h2Dial(t *testing.T, tlsBase string) h2Conn {
	t.Helper()
	return h2Start(t, h2DialRaw(t, tlsBase))
}

// h2Start writes the preface and settings on a connection that has agreed on
// HTTP/2.
func h2Start(t *testing.T, conn net.Conn) h2Conn {
	t.Helper()
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	fr := http2.NewFramer(conn, conn)
	fr.ReadMetaHeaders = hpack.NewDecoder(4096, nil)
	fr.MaxHeaderListSize = 1 << 20
	if _, err := io.WriteString(conn, http2.ClientPreface); err != nil {
		t.Fatal(err)
	}
	if err := fr.WriteSettings(); err != nil {
		t.Fatal(err)
	}
	return h2Conn{conn, fr}
}

// request writes a request's HEADERS on stream, its last frame when end is
// set. header is name and value pairs.
func (c h2Conn) request(t *testing.T, stream uint32, end bool, method, path string, header ...string) {
	t.Helper()
	c.requestTo(t, stream, end, method, "probe.onbex.co", path, header...)
}

// requestTo is request with its :authority.
func (c h2Conn) requestTo(t *testing.T, stream uint32, end bool, method, authority, path string, header ...string) {
	t.Helper()
	var block bytes.Buffer
	enc := hpack.NewEncoder(&block)
	enc.SetMaxDynamicTableSize(0) // each block stands alone on its connection
	pairs := slices.Concat([]string{":method", method, ":scheme", "https", ":authority", authority, ":path", path}, header)
	for i := 0; i+1 < len(pairs); i += 2 {
		_ = enc.WriteField(hpack.HeaderField{Name: pairs[i], Value: pairs[i+1]})
	}
	if err := c.fr.WriteHeaders(http2.HeadersFrameParam{StreamID: stream, BlockFragment: block.Bytes(), EndStream: end, EndHeaders: true}); err != nil {
		t.Fatal(err)
	}
}

// runHeaderOrderEdge runs bex's Traefik build, its container named by label,
// with a web service's chain in front of an origin that answers as
// go-httpbin does, and returns its plain-HTTP and HTTPS base URLs.
func runHeaderOrderEdge(t *testing.T, label string) (base, tlsBase string) {
	t.Helper()
	text := strings.Repeat("bex header order probe line\n", 40)
	origin := http.HandlerFunc(func(rw http.ResponseWriter, req *http.Request) {
		h := rw.Header()
		// The fields go-httpbin sets on every answer.
		h.Set("Access-Control-Allow-Credentials", "true")
		h.Set("Access-Control-Allow-Origin", "*")
		// The fields go-httpbin's /response-headers is asked for.
		if query := req.URL.Query(); strings.HasPrefix(req.URL.Path, "/tagged") || query.Has("tagged") {
			if !query.Has("unranged") {
				h.Set("Accept-Ranges", "bytes")
			}
			if query.Has("br") {
				h.Set("Content-Encoding", "br") // the body is not
			}
			h.Set("Content-Disposition", "inline")
			h.Set("Content-Language", "en")
			h.Set("ETag", cmp.Or(map[string]string{"/tagged-weak": `W/"v"`, "/tagged-unquoted": "v"}[req.URL.Path], `"v"`))
			h.Set("Expires", "0")
		}
		switch req.URL.Path {
		case "/json":
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("X-Zeta", "1")
			h.Set("A-Alpha", "2")
			h.Add("Set-Cookie", "a=1")
			h.Add("Set-Cookie", "b=2")
		case "/png":
			h.Set("Content-Type", "image/png")
			if req.URL.Query().Has("vary") {
				h.Set("Vary", "Accept-Encoding")
			}
		case "/hinted", "/hinted-timed":
			h.Set("Content-Type", "image/png")
			h.Set("Link", "</a.css>; rel=preload; as=style")
			if req.URL.Path == "/hinted-timed" {
				h.Set("Server-Timing", "db;dur=5")
			}
		case "/fields":
			h.Set("Content-Type", "image/png")
			h.Set("Accept-Ranges", "bytes")
			h.Set("Age", "5")
			h.Set("Cache-Control", "no-cache")
			h.Set("ETag", `"e"`)
			h.Set("Expires", "0")
			h.Set("Location", "https://example.com/a")
			h.Set("WWW-Authenticate", "Basic")
			// Written as the app wrote it; Go's client canonicalizes it.
			h["x-API-key"] = []string{"v"}
		case "/located":
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("Content-Location", "https://example.com/a")
			h["Location"] = req.URL.Query()["location"]
		case "/tagged", "/tagged-weak", "/tagged-unquoted":
			h.Set("Content-Type", "application/json; charset=utf-8")
			if req.URL.Query().Has("font") {
				h.Set("Content-Type", "font/ttf")
			}
			if req.URL.Query().Has("unsized") {
				// The header goes out first: chunked, and with no length to
				// a HEAD.
				rw.(http.Flusher).Flush()
			}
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
		case "/deflate":
			// go-httpbin's /deflate encodes whatever the request named.
			h.Set("Content-Type", "application/json; charset=utf-8")
			h.Set("Content-Encoding", "deflate")
			zw := zlib.NewWriter(rw)
			_, _ = io.WriteString(zw, text)
			_ = zw.Close()
			return
		case "/204":
			h.Set("Content-Type", "text/plain; charset=utf-8")
			rw.WriteHeader(http.StatusNoContent)
			return
		case "/stream":
			h.Set("Content-Type", "application/json; charset=utf-8")
			_, _ = io.WriteString(rw, text)
			rw.(http.Flusher).Flush()
		case "/untyped-stream":
			// The origin is a Go server, which would sniff the type itself.
			h["Content-Type"] = nil
			_, _ = io.WriteString(rw, "0123456789\n")
			rw.(http.Flusher).Flush()
		}
		_, _ = io.WriteString(rw, text)
	})
	return runWebServiceEdge(t, label, "/json", origin)
}

// agedCopies serves h, the static server, with each answer to a request that
// carries an X-Aged-Copy as h lists it from a copy it has held for more than
// 300 seconds (TestAStoredCopysCacheControlIsListedByItsAge), which a gate
// cannot wait for.
func agedCopies(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Aged-Copy") != "" {
			w = agedCopy{w}
		}
		h.ServeHTTP(w, r)
	})
}

type agedCopy struct{ http.ResponseWriter }

func (w agedCopy) WriteHeader(code int) {
	const list = "X-Bex-Edge-Order"
	w.Header().Set(list, strings.Replace(w.Header().Get(list), "Cache-Control", "cache-control", 1))
	w.ResponseWriter.WriteHeader(code)
}

func (w agedCopy) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// orderSite is a probe site served on its platform host, with a route
// redirect and a rewrite whose destination the static server refuses to dial.
type orderSite struct{ probeSite }

const refusedDestination = "10.0.0.1"

func (orderSite) Resolve(host string) (staticserver.Site, bool) {
	return staticserver.Site{AppID: "probe", Revision: "rev-1", PlatformHost: true,
		Routes: []staticserver.StaticRoute{
			{Type: "redirect", Source: "/old/*", Destination: "/index.html"},
			{Type: "rewrite", Source: "/gone/*", Destination: "https://" + refusedDestination + "/*"},
		}}, host != refusedDestination
}

// TestStaticSiteHeaderOrderOnTheDeployedTraefik is w8-routine/537's
// actual-proxy gate. The static server behind bex's Traefik build, with the
// entrypoints and a static site's chain as in production, answers in the
// order Render's static sites wrote theirs through Cloudflare's cache on
// 2026-12-27 (docs/render-artifacts/edge-headers.md § A static site's
// answers): a file's Cache-Control first, a fetched copy's Accept-Ranges
// after it and a stored copy's after the file's fields, cf-cache-status
// among them for a fetched copy Cloudflare decodes but over HTTP/2 to a GET,
// the gzip Cloudflare writes last, and the site's own answers with
// cf-cache-status and Server last, over HTTP/1.1 and HTTP/2, with no line of
// the static server's list. bex.26 fails it: every answer read as an app's,
// Accept-Ranges first and Server among the fields. Over HTTP/1.1 the
// origin's field names read in lower case but for those Cloudflare spells
// itself, a stored copy it has revalidated its Cache-Control too
// (w8-routine/538), which bex.27 fails, but not a fetched one, as 62 of 62
// MISS answers of five static sites read on 2026-12-29 (w8-routine/551), which
// bex.37 fails, nor the copy it stores until its 300 seconds run out, as 570
// of 570 HITs of eleven read that day (w8-routine/559), which bex.46 fails.
// Port 80's redirect lists Vary ahead of Location, and to a HEAD after
// cf-cache-status, as eight static sites' did on 2026-12-29 (w8-routine/549);
// to the first HEAD of a path it names its body's Content-Length too, and to
// the next none (w8-routine/556). A request with an Upgrade reads a stored file
// as one just fetched, and port 80's redirect with no Vary and its length to
// every HEAD (w8-routine/580). A file reads MISS once under each host, port and
// path the edge passes on (w8-routine/581), and its 304 in an order that tells
// a fetched copy from a stored one (w8-routine/583). The Vary of a rewrite's 502
// and of the empty 200 is one Cloudflare adds, which it spells Vary
// (w8-routine/597, w8-routine/598), and bex.70 fails it. Opt-in: needs Docker.
func TestStaticSiteHeaderOrderOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the header order of a static site's answers on the deployed Traefik build")
	}
	published := time.Date(2026, 12, 27, 7, 0, 0, 0, time.UTC)
	css := []byte(strings.Repeat("body { color: #123456; }\n", 40))
	site := orderSite{probeSite{
		"index.html":  {Body: []byte("<h1>home</h1>"), ContentType: "text/html", LastModified: published},
		"favicon.ico": {Body: append([]byte{0, 0, 1, 0}, make([]byte, 4000)...), ContentType: "image/vnd.microsoft.icon", LastModified: published},
		"app.css":     {Body: css, ContentType: "text/css; charset=utf-8", LastModified: published},
		"h2.css":      {Body: css, ContentType: "text/css; charset=utf-8", LastModified: published},
	}}
	dockerArgs, traefikArgs := tenantEdgeArgs(t)
	base, tlsBase := runEdgeTraefik(t, startEdgeOrigin(t, agedCopies(staticserver.New(site, site, 1<<20))), edgeTraefikConfig{
		label: "static-order", chain: []string{"probe-https", "probe-static-site"}, tls: true,
		middlewares: tenantEdgeMiddlewares(map[string]any{"probe-https": staticSiteRedirectSpec, "probe-static-site": staticSiteSpec}),
		readyPath:   "/index.html", readyStatus: http.StatusMovedPermanently,
		dockerArgs: dockerArgs, traefikArgs: traefikArgs,
	})
	request := func(line, header string) string {
		return line + "\r\nHost: probe.onbex.co\r\n" + header + "Connection: close\r\n\r\n"
	}
	file := []string{"etag", "last-modified", "rndr-id", "Server", "strict-transport-security", "vary", "x-content-type-options"}
	// A type Render's origin compresses reads its vary twice, side by side
	// (w8-routine/546).
	compressed := []string{"etag", "last-modified", "rndr-id", "Server", "strict-transport-security", "vary", "vary", "x-content-type-options"}
	sized := []string{"Date", "Content-Type", "Content-Length", "Connection"}
	chunked := []string{"Date", "Content-Type", "Transfer-Encoding", "Connection"}
	bodyless := []string{"Date", "Connection"}
	empty := []string{"Date", "Content-Length", "Connection"}
	for _, row := range []struct {
		what, base, request string
		want                []string
	}{
		// vue.onrender.com's /favicon.ico, fetched, then stored, then
		// revalidated.
		{"an icon, fetched", tlsBase, request("GET /favicon.ico HTTP/1.1", ""),
			slices.Concat(sized, []string{"Cache-Control", "Accept-Ranges"}, file, []string{"cf-cache-status", "CF-RAY"})},
		{"an icon, stored", tlsBase, request("GET /favicon.ico HTTP/1.1", ""),
			slices.Concat(sized, []string{"Cache-Control"}, file, []string{"Accept-Ranges", "cf-cache-status", "CF-RAY"})},
		{"an icon, revalidated", tlsBase, request("GET /favicon.ico HTTP/1.1", "X-Aged-Copy: 1\r\n"),
			slices.Concat(sized, []string{"cache-control"}, file, []string{"Accept-Ranges", "cf-cache-status", "CF-RAY"})},
		// create-react-app.onrender.com's stylesheet, fetched for a gzip
		// client: cf-cache-status among the fields and Cloudflare's gzip
		// last; then stored, decoded for a client that names no coding, and
		// revalidated.
		{"a stylesheet, fetched, gzipped", tlsBase, request("GET /app.css HTTP/1.1", "Accept-Encoding: gzip\r\n"),
			slices.Concat(chunked, []string{"Cache-Control", "cf-cache-status"}, compressed, []string{"Content-Encoding", "CF-RAY"})},
		{"a stylesheet, stored, decoded", tlsBase, request("GET /app.css HTTP/1.1", ""),
			slices.Concat(chunked, []string{"Cache-Control"}, compressed, []string{"cf-cache-status", "CF-RAY"})},
		{"a stylesheet, revalidated, decoded", tlsBase, request("GET /app.css HTTP/1.1", "X-Aged-Copy: 1\r\n"),
			slices.Concat(chunked, []string{"cache-control"}, compressed, []string{"cf-cache-status", "CF-RAY"})},
		// vue.onrender.com's page to an Upgrade, between two HITs.
		{"a stored stylesheet, to an Upgrade", tlsBase, request("GET /app.css HTTP/1.1", "Upgrade: websocket\r\n"),
			slices.Concat(chunked, []string{"Cache-Control", "cf-cache-status", "Etag", "Last-Modified", "Rndr-Id", "Server", "Strict-Transport-Security", "Vary", "Vary", "X-Content-Type-Options", "CF-RAY"})},
		// Its 304s, whose first fields fill the places of those Cloudflare took
		// out (w8-routine/583): stored, to an Upgrade, and fetched under a port
		// of its own, where the site's host reads no HSTS (w8-routine/591).
		{"a stored stylesheet's 304", tlsBase, request("GET /app.css HTTP/1.1", "If-None-Match: *\r\n"),
			slices.Concat(bodyless, []string{"Cache-Control", "x-content-type-options", "vary", "vary", "etag", "last-modified", "rndr-id", "Server", "strict-transport-security", "cf-cache-status", "CF-RAY"})},
		{"a stylesheet's 304 to an Upgrade", tlsBase, request("GET /app.css HTTP/1.1", "If-None-Match: *\r\nUpgrade: foo\r\n"),
			slices.Concat(bodyless, []string{"Cache-Control", "Vary", "Vary", "Strict-Transport-Security", "X-Content-Type-Options", "Etag", "Last-Modified", "Rndr-Id", "Server", "cf-cache-status", "CF-RAY"})},
		{"a fetched stylesheet's 304", tlsBase, "GET /app.css HTTP/1.1\r\nHost: probe.onbex.co:8583\r\nIf-None-Match: *\r\nConnection: close\r\n\r\n",
			slices.Concat(bodyless, []string{"Cache-Control", "vary", "vary", "Server", "x-content-type-options", "etag", "last-modified", "rndr-id", "cf-cache-status", "CF-RAY"})},
		// The site's own answers, with no Server of its origin's.
		{"a route redirect", tlsBase, request("GET /old/page HTTP/1.1", ""),
			slices.Concat(sized, []string{"location", "rndr-id", "vary", "cf-cache-status", "Server", "CF-RAY"})},
		{"a bare 404", tlsBase, request("GET /missing.js HTTP/1.1", ""),
			slices.Concat(chunked, []string{"rndr-id", "vary", "x-content-type-options", "cf-cache-status", "Server", "CF-RAY"})},
		{"POST", tlsBase, request("POST / HTTP/1.1", "Content-Length: 0\r\n"),
			[]string{"Date", "Content-Length", "Connection", "rndr-id", "cf-cache-status", "Server", "CF-RAY"}},
		// The empty 200 of a path no key can name (w8-routine/596), made for the
		// request, then stored, and to an Upgrade. Its Vary is Cloudflare's own,
		// and its last-modified and content-range read in lower case to an
		// Upgrade too, beside Rndr-Id (w8-routine/598).
		{"the empty 200, fetched", tlsBase, request("GET /%ff HTTP/1.1", ""),
			slices.Concat(empty, []string{"last-modified", "Vary", "rndr-id", "Accept-Ranges", "cf-cache-status", "Server", "CF-RAY"})},
		{"the empty 200, stored", tlsBase, request("GET /%ff HTTP/1.1", ""),
			slices.Concat(empty, []string{"last-modified", "Age", "rndr-id", "Accept-Ranges", "Vary", "cf-cache-status", "Server", "CF-RAY"})},
		{"the empty 200, stored, to a HEAD", tlsBase, request("HEAD /%ff HTTP/1.1", ""),
			slices.Concat(empty, []string{"last-modified", "Age", "rndr-id", "Accept-Ranges", "cf-cache-status", "Vary", "Server", "CF-RAY"})},
		{"the empty 200's 304", tlsBase, request("GET /%ff HTTP/1.1", "If-Modified-Since: Fri, 01 Jan 2100 00:00:00 GMT\r\n"),
			slices.Concat(bodyless, []string{"last-modified", "rndr-id", "Age", "cf-cache-status", "Vary", "Server", "CF-RAY"})},
		{"the empty 200's 416", tlsBase, request("GET /%ff HTTP/1.1", "Range: bytes=0-1\r\n"),
			slices.Concat(empty, []string{"content-range", "Vary", "rndr-id", "Age", "cf-cache-status", "Server", "CF-RAY"})},
		{"the empty 200 to an Upgrade", tlsBase, request("GET /%ff HTTP/1.1", "Upgrade: foo\r\n"),
			slices.Concat(empty, []string{"last-modified", "Rndr-Id", "Accept-Ranges", "cf-cache-status", "Server", "CF-RAY"})},
		{"the empty 200's 416 to an Upgrade", tlsBase, request("GET /%ff HTTP/1.1", "Upgrade: foo\r\nRange: bytes=0-1\r\n"),
			slices.Concat(empty, []string{"content-range", "Rndr-Id", "cf-cache-status", "Server", "CF-RAY"})},
		// A rewrite whose destination gives no answer (w8-routine/595), whose
		// Vary is Cloudflare's own and reads so (w8-routine/597).
		{"a rewrite's 502", tlsBase, request("GET /gone/x HTTP/1.1", ""),
			[]string{"Date", "Content-Length", "Connection", "Vary", "rndr-id", "x-render-routing", "cf-cache-status", "Server", "CF-RAY"}},
		{"a rewrite's 502 to a HEAD", tlsBase, request("HEAD /gone/x HTTP/1.1", ""),
			[]string{"Date", "Connection", "rndr-id", "x-render-routing", "cf-cache-status", "Vary", "Server", "CF-RAY"}},
		{"a rewrite's 502 to an Upgrade", tlsBase, request("GET /gone/x HTTP/1.1", "Upgrade: foo\r\n"),
			[]string{"Date", "Content-Length", "Connection", "Rndr-Id", "X-Render-Routing", "cf-cache-status", "Server", "CF-RAY"}},
		// Port 80's redirect.
		{"port 80's 301", base, request("GET / HTTP/1.1", ""),
			slices.Concat(sized, []string{"Vary", "Location", "cf-cache-status", "Server", "CF-RAY"})},
		{"port 80's 301 to a HEAD after a GET", base, request("HEAD / HTTP/1.1", ""),
			[]string{"Date", "Content-Type", "Connection", "Location", "cf-cache-status", "Vary", "Server", "CF-RAY"}},
		{"port 80's 301 to an Upgrade", base, request("GET / HTTP/1.1", "Upgrade: foo\r\n"),
			slices.Concat(sized, []string{"Location", "cf-cache-status", "Server", "CF-RAY"})},
		{"port 80's 301 to an Upgrade's HEAD after a GET", base, request("HEAD / HTTP/1.1", "Upgrade: foo\r\n"),
			slices.Concat(sized, []string{"Location", "cf-cache-status", "Server", "CF-RAY"})},
		{"port 80's 301 to a path's first HEAD", base, request("HEAD /first-556 HTTP/1.1", ""),
			slices.Concat(sized, []string{"Location", "cf-cache-status", "Vary", "Server", "CF-RAY"})},
		{"port 80's 301 to its next HEAD", base, request("HEAD /first-556?q=1 HTTP/1.1", ""),
			[]string{"Date", "Content-Type", "Connection", "Location", "cf-cache-status", "Vary", "Server", "CF-RAY"}},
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

	// A HEAD of a missing path reads the bare 404, BYPASS, and the next HEAD
	// of it Render's origin's own answer, MISS, which frames to a client that
	// takes br the one byte of an empty body's Brotli (hugo and
	// create-react-app .onrender.com, captured 2026-12-28, w8-routine/547).
	own := []string{"rndr-id", "vary", "x-content-type-options", "cf-cache-status", "Server", "CF-RAY"}
	unsized := []string{"Date", "Content-Type", "Connection"}
	brSized := []string{"Date", "Content-Type", "Content-Length", "Connection", "Content-Encoding"}
	for _, row := range []struct {
		what, request, status, length string
		want                          []string
	}{
		{"HEAD of a missing path", request("HEAD /missing-547.js HTTP/1.1", ""), "BYPASS", "", slices.Concat(unsized, own)},
		{"HEAD of it again", request("HEAD /missing-547.js HTTP/1.1", ""), "MISS", "", slices.Concat(unsized, own)},
		{"HEAD of it to a client that takes br", request("HEAD /missing-547.js HTTP/1.1", "Accept-Encoding: br\r\n"), "BYPASS", "14", slices.Concat(brSized, own)},
		{"HEAD of it again to a client that takes br", request("HEAD /missing-547.js HTTP/1.1", "Accept-Encoding: br\r\n"), "MISS", "1", slices.Concat(brSized, own)},
	} {
		answers, _ := keepAliveExchange(t, tlsBase, row.request)
		if len(answers) != 1 {
			t.Errorf("%s: %d answers, want one", row.what, len(answers))
			continue
		}
		got := answers[0]
		if !slices.Equal(got.names, row.want) || got.header.Get("Cf-Cache-Status") != row.status || got.header.Get("Content-Length") != row.length {
			t.Errorf("%s: %s, cf-cache-status %q, Content-Length %q:\n got %q\nwant %s, %q, %q", row.what, got.status,
				got.header.Get("Cf-Cache-Status"), got.header.Get("Content-Length"), got.names, row.status, row.length, row.want)
		}
	}

	// The edge leaves a host's case and port 443 out, and a path's escapes in.
	for i, row := range []struct{ host, path, status string }{
		{"a.example", "/favicon.ico", "MISS"}, {"a.example", "/favicon.ico", "HIT"},
		{"A.Example", "/favicon.ico", "HIT"}, {"a.example:443", "/favicon.ico", "HIT"},
		{"a.example:8081", "/favicon.ico", "MISS"}, {"a.example:8081", "/favicon.ico", "HIT"},
		{"a.example", "/%2Ffavicon.ico", "MISS"}, {"a.example", "/%2ffavicon.ico", "HIT"},
		{"a.example", "//favicon%2Eico", "HIT"}, {"a.example", "/", "MISS"}, {"a.example", "/index.html", "MISS"},
		// A path no key can name, whose escapes the edge leaves in too.
		{"a.example", "/caf%E9", "MISS"}, {"a.example", "/%63af%e9?q=1", "HIT"}, {"a.example:8081", "/caf%E9", "MISS"},
	} {
		answers, _ := keepAliveExchange(t, tlsBase, "GET "+row.path+" HTTP/1.1\r\nHost: "+row.host+"\r\nConnection: close\r\n\r\n")
		if len(answers) != 1 || answers[0].header.Get("Cf-Cache-Status") != row.status {
			t.Errorf("#%d %s%s: %+v, want one answer that reads %s", i, row.host, row.path, answers, row.status)
		}
	}

	h2file := []string{"etag", "last-modified", "rndr-id", "server", "strict-transport-security", "vary", "vary", "x-content-type-options"}
	for _, row := range []struct {
		what, method, path string
		header             []string
		want               []string
	}{
		// Over HTTP/2 a GET's decoded copy reads cf-cache-status after the
		// fields (create-react-app's script, curl --http2).
		{"a stylesheet, fetched, gzipped", "GET", "/h2.css", []string{"accept-encoding", "gzip"},
			slices.Concat([]string{":status", "date", "content-type", "cache-control"}, h2file, []string{"cf-cache-status", "content-encoding", "cf-ray"})},
		{"a stylesheet, stored, to a client that takes Brotli", "GET", "/h2.css", []string{"accept-encoding", "gzip, deflate, br, zstd"},
			slices.Concat([]string{":status", "date", "content-type", "content-length", "cache-control", "content-encoding"}, h2file, []string{"accept-ranges", "cf-cache-status", "cf-ray"})},
		{"the empty 200, stored", "GET", "/%ff", nil,
			[]string{":status", "date", "content-length", "last-modified", "age", "rndr-id", "accept-ranges", "cf-cache-status", "vary", "server", "cf-ray"}},
		{"a rewrite's 502", "GET", "/gone/x", nil,
			[]string{":status", "date", "content-length", "rndr-id", "x-render-routing", "cf-cache-status", "vary", "server", "cf-ray"}},
		{"a bare 404", "GET", "/missing.js", nil,
			[]string{":status", "date", "content-type", "rndr-id", "vary", "x-content-type-options", "cf-cache-status", "server", "cf-ray"}},
	} {
		if got := h2HeaderNames(t, tlsBase, row.method, row.path, row.header...); !slices.Equal(got, row.want) {
			t.Errorf("%s over HTTP/2: %s %s:\n got %q\nwant %q", row.what, row.method, row.path, got, row.want)
		}
	}
}
