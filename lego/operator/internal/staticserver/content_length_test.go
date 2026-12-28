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

package staticserver

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestContentLengthGoesWhereRendersEdgeSendsIt (captured 2026-12-02 on
// sveltekit-static and mentorship-guide, w6/214): Render's edge sends
// Content-Length exactly on the bodies a Range addresses, GET and HEAD alike.
// A compressible file's identity and gzip bodies and its br body past 4 KiB
// go chunked with none, as do an icon's br and gzip bodies, while a small br
// body, an icon's identity body and a PNG in every coding are framed. The
// 404.html page and the bare 404 send theirs on a small br body only. Over a
// real connection, so the short bodies show Go's server adds no length
// either.
func TestContentLengthGoesWhereRendersEdgeSendsIt(t *testing.T) {
	ico := append([]byte{0, 0, 1, 0}, make([]byte, 1500)...)
	h, _ := newTestHandler(t, Site{NoSPAFallback: true}, map[string]Object{
		key("robots.txt"):  {Body: []byte(renderRobots), ContentType: "text/plain"},
		key("large.js"):    {Body: hexText(16 << 10), ContentType: "text/javascript"},
		key("logo.png"):    {Body: logoBytes, ContentType: "image/png"},
		key("favicon.ico"): {Body: ico, ContentType: "image/vnd.microsoft.icon"},
		key("404.html"):    {Body: []byte("<h1>custom 404</h1>\n"), ContentType: "text/html"},
	})
	site := httptest.NewServer(h)
	defer site.Close()
	bare, _ := newTestHandler(t, Site{NoSPAFallback: true}, nil)
	bareSite := httptest.NewServer(bare)
	defer bareSite.Close()

	for _, tc := range []struct {
		base, path, offer, coding string
		framed                    bool
	}{
		{site.URL, "/robots.txt", "br", codingBrotli, true},
		{site.URL, "/robots.txt", "gzip", codingGzip, false},
		{site.URL, "/robots.txt", "identity", "", false},
		{site.URL, "/large.js", "br", codingBrotli, false},
		{site.URL, "/large.js", "gzip", codingGzip, false},
		{site.URL, "/large.js", "identity", "", false},
		{site.URL, "/logo.png", "br", "", true},
		{site.URL, "/logo.png", "gzip", "", true},
		{site.URL, "/logo.png", "identity", "", true},
		{site.URL, "/favicon.ico", "br", codingBrotli, false},
		{site.URL, "/favicon.ico", "gzip", codingGzip, false},
		{site.URL, "/favicon.ico", "identity", "", true},
		// A miss of a path of its own each, HEAD first: a HEAD of a path
		// answered before reads the origin's own answer (w8-routine/547).
		{site.URL, "/missing-br", "br", codingBrotli, true},
		{site.URL, "/missing-gzip", "gzip", "", false},
		{site.URL, "/missing-identity", "identity", "", false},
		{bareSite.URL, "/missing-br", "br", codingBrotli, true},
		{bareSite.URL, "/missing-identity", "identity", "", false},
	} {
		label := fmt.Sprintf("%s offered %q", tc.path, tc.offer)
		if tc.base == bareSite.URL {
			label = "bare " + label
		}
		head, _ := roundTripTo(t, tc.base, http.MethodHead, tc.path, brHeader(tc.offer))
		get, body := roundTripTo(t, tc.base, http.MethodGet, tc.path, brHeader(tc.offer))
		if got := get.Header.Get("Content-Encoding"); got != tc.coding {
			t.Fatalf("%s Content-Encoding = %q, want %q", label, got, tc.coding)
		}
		if head.StatusCode != get.StatusCode || head.Header.Get("Content-Encoding") != tc.coding {
			t.Fatalf("HEAD %s => %d CE %q, want GET's %d and %q", label, head.StatusCode, head.Header.Get("Content-Encoding"), get.StatusCode, tc.coding)
		}
		if tc.path == "/large.js" && tc.coding == codingBrotli && len(body) <= maxRangedBrotliBytes {
			t.Fatalf("%s: br body %d bytes, want past %d", label, len(body), maxRangedBrotliBytes)
		}
		if !tc.framed {
			if !unframed(get) || !unframed(head) {
				t.Errorf("%s => GET length %d TE %v, HEAD length %d TE %v, want no Content-Length (%d bytes chunked)",
					label, get.ContentLength, get.TransferEncoding, head.ContentLength, head.TransferEncoding, len(body))
			}
			continue
		}
		if get.ContentLength != int64(len(body)) || len(get.TransferEncoding) != 0 || head.ContentLength != int64(len(body)) {
			t.Errorf("%s => GET length %d TE %v, HEAD length %d, want both %d", label, get.ContentLength, get.TransferEncoding, head.ContentLength, len(body))
		}
	}
}
