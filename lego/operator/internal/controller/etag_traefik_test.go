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
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

// TestETagOnTheDeployedTraefik is w8-routine/548's actual-proxy gate. On
// bex's Traefik build, with the entrypoints and a web service's chain as in
// production, an app's ETag and Accept-Ranges reach the client as
// go-httpbin.onrender.com's did on 2026-12-29
// (docs/render-artifacts/edge-headers.md § An answer's ETag and
// Accept-Ranges): an answer Render's edge decodes for the client, a HEAD's
// too, reads a strong ETag weak and no Accept-Ranges, and one it passes on,
// to a client that takes Brotli, an image, a 304, an app's gzip the client
// takes or any answer to a GET with a Range, reads both as the app sent them,
// the last with the app's length and a Vary only when the client takes a
// coding Render's proxy encodes in. bex.35 fails it: every ETag strong,
// Accept-Ranges on all but what the edge gzipped, and a 206 varied. An answer
// of a type only Cloudflare encodes reads both as the app sent them where it is
// not encoded, and with no Vary either way (w8-routine/568), which bex.52
// fails. Opt-in: needs Docker.
func TestETagOnTheDeployedTraefik(t *testing.T) {
	if os.Getenv("BEX_TRAEFIK_INTEGRATION") == "" {
		t.Skip("set BEX_TRAEFIK_INTEGRATION=1 to read the ETag of the deployed Traefik build's answers")
	}
	_, tlsBase := runWebServiceEdge(t, "etag", "/text", etagProbeOrigin(t))

	h1 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, TLSNextProto: map[string]func(string, *tls.Conn) http.RoundTripper{}, DisableCompression: true}
	h2 := &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, ForceAttemptHTTP2: true, DisableCompression: true}
	t.Cleanup(h1.CloseIdleConnections)
	t.Cleanup(h2.CloseIdleConnections)
	const (
		browser = "gzip, deflate, br, zstd"
		strong  = `"v"`
		weak    = `W/"v"`
	)
	for _, row := range []struct {
		method, path, acceptEncoding, field, value string
		status                                     int
		etag                                       string
		ranges                                     bool
		vary                                       string
		framing                                    string
	}{
		{"GET", "/text", "", "", "", 200, weak, false, "Accept-Encoding", framedChunked},
		{"GET", "/text", "gzip", "", "", 200, weak, false, "Accept-Encoding", framedChunked},
		{"GET", "/text", "br", "", "", 200, strong, true, "Accept-Encoding", framedLength},
		{"GET", "/text", browser, "", "", 200, strong, true, "Accept-Encoding", framedLength},
		{"HEAD", "/text", "", "", "", 200, weak, false, "Accept-Encoding", framedNone},
		{"HEAD", "/text", "gzip", "", "", 200, weak, false, "Accept-Encoding", framedNone},
		{"HEAD", "/text", browser, "", "", 200, strong, true, "Accept-Encoding", framedLength},
		{"GET", "/weak", "gzip", "", "", 200, weak, false, "Accept-Encoding", framedChunked},
		{"GET", "/unquoted", "", "", "", 200, "", false, "Accept-Encoding", framedChunked},
		{"GET", "/png", "gzip", "", "", 200, strong, true, "", framedLength},
		{"GET", "/font", "", "", "", 200, strong, true, "", framedLength},
		{"GET", "/font", "br", "", "", 200, strong, true, "", framedLength},
		{"GET", "/font", "gzip", "", "", 200, weak, false, "", framedChunked},
		{"GET", "/font", browser, "", "", 200, weak, false, "", framedChunked},
		{"GET", "/font", "gzip", "Range", "bytes=0-9", 206, strong, true, "", framedLength},
		{"HEAD", "/font", "gzip", "", "", 200, weak, false, "", framedNone},
		{"HEAD", "/font", "", "", "", 200, strong, true, "", framedLength},
		// Cloudflare decodes under no-transform too, and gzips nothing again.
		{"GET", "/no-transform", "gzip", "", "", 200, weak, false, "Accept-Encoding", framedChunked},
		// A client sends the weak tag back, and the app answers by it.
		{"GET", "/text", "gzip", "If-None-Match", weak, 304, strong, false, "", framedNone},
		{"GET", "/text", "", "Range", "bytes=0-9", 206, strong, true, "", framedLength},
		{"GET", "/text", browser, "Range", "bytes=0-9", 206, strong, true, "Accept-Encoding", framedLength},
		{"GET", "/no-ranges", "", "Range", "bytes=0-9", 200, strong, true, "", framedLength},
		{"GET", "/no-ranges", "zstd", "Range", "bytes=0-9", 200, strong, true, "", framedLength},
		{"GET", "/gzip", "gzip", "", "", 200, strong, true, "accept-encoding", framedLength},
		{"GET", "/gzip", "", "", "", 200, weak, false, "accept-encoding", framedChunked},
		{"HEAD", "/gzip", "", "", "", 200, weak, false, "", framedNone},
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
			if row.field != "" {
				req.Header.Set(row.field, row.value)
			}
			resp, err := rt.RoundTrip(req)
			if err != nil {
				t.Fatal(err)
			}
			framing := framedAs(t, resp)
			want := row.framing
			if resp.ProtoMajor == 2 && want == framedChunked {
				want = framedNone
			}
			h := resp.Header
			if resp.StatusCode != row.status || strings.Join(h.Values("ETag"), "|") != row.etag || (h.Get("Accept-Ranges") == "bytes") != row.ranges ||
				strings.Join(h.Values("Vary"), "|") != row.vary || framing != want {
				t.Errorf("%s %s, Accept-Encoding %q, %s %q, %s: %d framed %s (%v), want %d, ETag %s, Accept-Ranges %v, Vary %q, framed %s",
					row.method, row.path, row.acceptEncoding, row.field, row.value, resp.Proto, resp.StatusCode, framing, h, row.status, row.etag, row.ranges, row.vary, want)
			}
		}
	}
}

// etagProbeOrigin is the gate's app: files Go's server serves with an ETag
// and Accept-Ranges, conditions and ranges included, and a page the app
// gzipped with both.
func etagProbeOrigin(t *testing.T) http.HandlerFunc {
	t.Helper()
	text := []byte(strings.Repeat("bex etag probe line\n", 60))
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	if _, err := zw.Write(text); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return func(rw http.ResponseWriter, req *http.Request) {
		h := rw.Header()
		h.Set("Content-Type", "text/plain; charset=utf-8")
		h.Set("ETag", `"v"`)
		switch req.URL.Path {
		case "/weak":
			h.Set("ETag", `W/"v"`)
		case "/unquoted":
			h.Set("ETag", "v")
		case "/no-transform":
			h.Set("Cache-Control", "no-transform")
		case "/png":
			h.Set("Content-Type", "image/png")
		case "/font":
			h.Set("Content-Type", "font/ttf")
		case "/no-ranges":
			// An app that names ranges and serves none.
			h.Set("Accept-Ranges", "bytes")
			_, _ = rw.Write(text)
			return
		case "/gzip":
			h.Set("Content-Encoding", "gzip")
			h.Set("Accept-Ranges", "bytes")
			_, _ = rw.Write(gz.Bytes())
			return
		}
		http.ServeContent(rw, req, "", time.Time{}, bytes.NewReader(text))
	}
}
