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
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render answers a range past the end of a file with that file's headers and
// nothing else: 416, Content-Length 0, Content-Range bytes */<size>, no
// Content-Type and no body, for a small file, a streamed one and a br body a
// Range addresses, with the site's rules (captured 2026-12-02 on two sites,
// docs/render-artifacts/static-site-large-files.md, w6/213).

var rangeSiteRules = []appv1alpha1.StaticHeader{
	{Path: "/*", Name: "X-Frame-Options", Value: "DENY"},
	{Path: "/logo.png", Name: "Cache-Control", Value: "public, max-age=3600"},
}

// fileHeaders are the headers a 416 shares with the file's 200.
var fileHeaders = []string{
	"Etag", "Last-Modified", "Cache-Control", "Strict-Transport-Security",
	"X-Content-Type-Options", "X-Frame-Options", "Vary",
}

func TestARangePastTheEndAnswersTheFilesHeadersWithNoBody(t *testing.T) {
	js := []byte(strings.Repeat("console.log('range');\n", 64))
	stream := &fakeStream{data: largeFile()}
	big := stream.object("video/mp4", largeStoreTag)
	big.LastModified = assetUploaded
	h, _ := newTestHandler(t, Site{Headers: rangeSiteRules}, map[string]Object{
		key("logo.png"): {Body: logoBytes, ContentType: "image/png", LastModified: assetUploaded},
		key("app.js"):   {Body: js, ContentType: "text/javascript", LastModified: assetUploaded},
		key("big.bin"):  big,
	})
	server := httptest.NewServer(h)
	defer server.Close()

	assertEmpty416(t, server.URL, "/logo.png", "br, gzip", "")
	assertEmpty416(t, server.URL, "/app.js", "br", codingBrotli)
	assertEmpty416(t, server.URL, "/big.bin", "identity", "")

	if got := stream.reads(); len(got) != 0 {
		t.Errorf("store reads = %v, want none: a 416 sends no bytes", got)
	}
	if got := len(h.streams.slots); got != 0 {
		t.Errorf("%d stream slots still held after the 416s", got)
	}
}

// A compressible file past the server's encode bound sends the br variant
// its publish stored, and a br body that small takes a Range.
func TestARangePastTheEndOfAStoredBrVariantAnswersItsHeadersWithNoBody(t *testing.T) {
	line := []byte("{\"id\":1,\"tags\":[\"a\",\"b\"]},\n")
	file, err := precompress(bytes.Repeat(line, (maxBrotliBytes+1<<20)/len(line)))
	if err != nil {
		t.Fatal(err)
	}
	if n := len(file.variants[codingBrotli]); n > maxRangedBrotliBytes {
		t.Fatalf("br variant is %d bytes, want at most %d so a Range addresses it", n, maxRangedBrotliBytes)
	}
	f := newVariantFixture(t, file, "/data.json", "application/json", false, false, true, Site{Headers: rangeSiteRules})
	obj := f.origin.objs[key("data.json")]
	obj.LastModified = assetUploaded
	f.origin.objs[key("data.json")] = obj
	server := httptest.NewServer(f.h)
	defer server.Close()

	assertEmpty416(t, server.URL, "/data.json", "br", codingBrotli)
}

// assertEmpty416 asks path, offered offer, by GET and HEAD over a real
// connection, for the ranges of the body a HEAD reports in coding that Render
// refuses: one past the end, and the empty set, a zero suffix and a last byte
// before the first (captured 2026-12-02, w6/215).
func assertEmpty416(t *testing.T, base, path, offer, coding string) {
	t.Helper()
	ref, _ := roundTripTo(t, base, http.MethodHead, path, offerHeader(offer))
	if ref.StatusCode != http.StatusOK || ref.Header.Get("Content-Encoding") != coding {
		t.Fatalf("HEAD %s => %d CE %q, want 200 in %q", path, ref.StatusCode, ref.Header.Get("Content-Encoding"), coding)
	}
	size, err := strconv.ParseInt(ref.Header.Get("Content-Length"), 10, 64)
	if err != nil {
		t.Fatalf("HEAD %s Content-Length: %v", path, err)
	}
	refused := []string{fmt.Sprintf("bytes=%d-", size+10), "bytes=", "bytes=-0", "bytes=9-2"}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, value := range refused {
			label := fmt.Sprintf("%s %s offered %q Range %q", method, path, offer, value)
			res, body := roundTripTo(t, base, method, path, offerHeader(offer, "Range", value))
			if res.StatusCode != http.StatusRequestedRangeNotSatisfiable {
				t.Errorf("%s => %d, want 416", label, res.StatusCode)
				continue
			}
			if got, want := res.Header.Get("Content-Range"), fmt.Sprintf("bytes */%d", size); got != want {
				t.Errorf("%s Content-Range = %q, want %q", label, got, want)
			}
			if res.Header.Get("Content-Length") != "0" || res.ContentLength != 0 || len(res.TransferEncoding) != 0 || len(body) != 0 {
				t.Errorf("%s => Content-Length %q TE %v and %d body bytes (%q), want Content-Length 0 and no body",
					label, res.Header.Get("Content-Length"), res.TransferEncoding, len(body), body)
			}
			for _, name := range []string{"Content-Type", "Content-Encoding", "Accept-Ranges"} {
				if v, ok := res.Header[name]; ok {
					t.Errorf("%s carries %s %q, want none", label, name, v)
				}
			}
			for _, name := range fileHeaders {
				if got, want := res.Header.Values(name), ref.Header.Values(name); len(want) == 0 || !slices.Equal(got, want) {
					t.Errorf("%s %s = %q, want the file's %q", label, name, got, want)
				}
			}
			if tag := res.Header.Get("Etag"); strings.HasPrefix(tag, "W/") {
				t.Errorf("%s Etag = %q, want the strong tag of the body the Range addresses", label, tag)
			}
		}
	}
}
