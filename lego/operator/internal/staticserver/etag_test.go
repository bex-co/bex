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
	"strconv"
	"strings"
	"testing"

	"golang.org/x/sync/semaphore"
)

// w4/341: the m160 default makes browsers revalidate every view, but with no
// validator a revalidation could never be a 304, so each one re-downloaded
// (and billed) the whole file. Every successful response now carries a tag
// over the bytes it represents: strong on br and on a file with one
// representation, weak on a compressible file's identity and gzip bodies, as
// on Render (w8/361).

// TestEveryServePathCarriesTheGeneratedETag covers the three serveObject
// callers: a direct object, a rewrite target and the SPA fallback. Each tags
// the bytes it served and answers its own tag with a bodyless 304 that
// carries the strong form.
func TestEveryServePathCarriesTheGeneratedETag(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Routes: []StaticRoute{{Type: "rewrite", Source: "/app", Destination: "/app.html"}},
	}, map[string]Object{
		key("index.html"): {Body: []byte("<h1>spa</h1>"), ContentType: "text/html"},
		key("app.html"):   {Body: []byte("<h1>app</h1>"), ContentType: "text/html"},
		key("site.css"):   {Body: []byte("body{}"), ContentType: "text/css"},
	})
	for _, tc := range []struct{ path, served, servedType string }{
		{"/site.css", "body{}", "text/css"},
		{"/app", "<h1>app</h1>", "text/html"},
		{"/dashboard/settings", "<h1>spa</h1>", "text/html"},
	} {
		rec := do(h, http.MethodGet, tc.path)
		strong := contentETag([]byte(tc.served), tc.servedType)
		if rec.Code != http.StatusOK || rec.Body.String() != tc.served || rec.Header().Get("ETag") != "W/"+strong {
			t.Fatalf("GET %s => %d %q ETag %q, want 200 %q ETag W/%s", tc.path, rec.Code, rec.Body, rec.Header().Get("ETag"), tc.served, strong)
		}
		// Render's 304 repeats the default policy (w8/358), as RFC 9110 asks.
		if again := doWith(h, http.MethodGet, tc.path, http.Header{"If-None-Match": {rec.Header().Get("ETag")}}); again.Code != http.StatusNotModified || again.Body.Len() != 0 ||
			again.Header().Get("Cache-Control") != renderCacheControl || again.Header().Get("ETag") != strong {
			t.Errorf("GET %s If-None-Match => %d (%d bytes) Cache-Control %q ETag %q, want bodyless 304 with %q and %s",
				tc.path, again.Code, again.Body.Len(), again.Header().Get("Cache-Control"), again.Header().Get("ETag"), renderCacheControl, strong)
		}
	}
}

// TestETagStrengthFollowsRender (w8/361): Render's edge sends a compressible
// file's tag strong with br and weak (W/) with gzip, identity, no
// Accept-Encoding and HEAD, keeps an image's tag strong for every client, and
// answers each revalidation, in any coding and with either form, with a
// bodyless 304 carrying the strong tag (captured 2026-11-21 on
// sveltekit-static, mentorship-guide and buzz-docs).
func TestETagStrengthFollowsRender(t *testing.T) {
	js := repeated("console.log('etag');\n")
	png := []byte("\x89PNG\r\n\x1a\nnot a real picture")
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("app.js"):   {Body: js, ContentType: "text/javascript"},
		key("logo.png"): {Body: png, ContentType: "image/png"},
	})
	strong := contentETag(js, contentType("/app.js", "text/javascript"))
	for _, tc := range []struct{ method, offer, want string }{
		{http.MethodGet, "br", strong},
		{http.MethodGet, "gzip, br", strong},
		{http.MethodHead, "br", strong},
		{http.MethodGet, "gzip", "W/" + strong},
		{http.MethodGet, "identity", "W/" + strong},
		{http.MethodGet, "", "W/" + strong},
		{http.MethodHead, "", "W/" + strong},
	} {
		label := tc.method + " offered " + strconv.Quote(tc.offer)
		if rec := doWith(h, tc.method, "/app.js", offerHeader(tc.offer)); rec.Code != http.StatusOK || rec.Header().Get("ETag") != tc.want {
			t.Errorf("%s => %d ETag %q, want 200 ETag %s", label, rec.Code, rec.Header().Get("ETag"), tc.want)
		}
		for _, inm := range []string{strong, "W/" + strong} {
			rec := doWith(h, tc.method, "/app.js", offerHeader(tc.offer, "If-None-Match", inm))
			if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("ETag") != strong ||
				rec.Header().Get("Content-Encoding") != "" || !hasVaryAcceptEncoding(rec.Header()) {
				t.Errorf("%s If-None-Match %s => %d (%d bytes) ETag %q CE %q Vary %v, want a bodyless 304 with Vary and ETag %s",
					label, inm, rec.Code, rec.Body.Len(), rec.Header().Get("ETag"), rec.Header().Get("Content-Encoding"), rec.Header().Values("Vary"), strong)
			}
		}
	}
	image := contentETag(png, contentType("/logo.png", "image/png"))
	for _, offer := range []string{"br", "gzip", ""} {
		if got := doWith(h, http.MethodGet, "/logo.png", offerHeader(offer)).Header().Get("ETag"); got != image {
			t.Errorf("PNG offered %q ETag = %q, want the strong %s", offer, got, image)
		}
		if rec := doWith(h, http.MethodGet, "/logo.png", offerHeader(offer, "If-None-Match", image)); rec.Code != http.StatusNotModified || rec.Header().Get("ETag") != image {
			t.Errorf("PNG offered %q revalidation => %d ETag %q, want 304 with %s", offer, rec.Code, rec.Header().Get("ETag"), image)
		}
	}
}

// favicon is a 15,004-byte icon, the w8/363 acceptance fixture's size.
func favicon() []byte {
	return append([]byte{0, 0, 1, 0}, make([]byte, 15000)...)
}

// TestIconAndMarkdownTagsFollowRendersEdgeCompression (captured 2026-11-21 on
// six Render sites, w8/363, and 2026-12-30 on 42 with Markdown files,
// w8-routine/586): Render's origin serves an icon or a Markdown file identity
// and the Cloudflare edge compresses it, the other way round to a page. A br
// or gzip body sends the weak tag and no Accept-Ranges. Identity, HEAD and a
// GET with no Accept-Encoding send the strong tag with Content-Length and
// Accept-Ranges: bytes, and a Range gets a part of the identity bytes in every
// coding. Every 304 carries the strong tag.
func TestIconAndMarkdownTagsFollowRendersEdgeCompression(t *testing.T) {
	t.Run("icon", func(t *testing.T) { wantEdgeCompressed(t, "favicon.ico", "image/vnd.microsoft.icon", favicon()) })
	t.Run("Markdown", func(t *testing.T) {
		wantEdgeCompressed(t, "README.md", "text/markdown; charset=utf-8", repeated("# Read me\n"))
	})
}

func wantEdgeCompressed(t *testing.T, name, mediaType string, file []byte) {
	t.Helper()
	h, _ := newTestHandler(t, Site{}, map[string]Object{key(name): {Body: file, ContentType: mediaType}})
	strong := contentETag(file, mediaType)
	// The edge marks a request whose client sent no Accept-Encoding, and its
	// forwarder then asks for gzip itself (noAcceptEncodingHeader).
	headerless := []string{noAcceptEncodingHeader, "1"}
	for _, tc := range []struct {
		method, offer string
		kv            []string
		coding        string // "" for identity
	}{
		{http.MethodGet, "br", nil, "br"},
		{http.MethodGet, "gzip, br", nil, "br"},
		{http.MethodGet, "gzip", nil, "gzip"},
		{http.MethodHead, "br", nil, "br"},
		{http.MethodGet, "identity", nil, ""},
		{http.MethodGet, "", nil, ""},
		{http.MethodHead, "", nil, ""},
		{http.MethodGet, "gzip", headerless, ""},
	} {
		label := fmt.Sprintf("%s offered %q %v", tc.method, tc.offer, tc.kv)
		rec := doWith(h, tc.method, "/"+name, offerHeader(tc.offer, tc.kv...))
		hdr := rec.Header()
		wantTag, wantRanges, wantLength := "W/"+strong, "", ""
		if tc.coding == "" {
			wantTag, wantRanges, wantLength = strong, "bytes", strconv.Itoa(len(file))
		}
		if rec.Code != http.StatusOK || hdr.Get("Content-Encoding") != tc.coding || hdr.Get("ETag") != wantTag ||
			hdr.Get("Accept-Ranges") != wantRanges || wantLength != "" && hdr.Get("Content-Length") != wantLength ||
			!hasVaryAcceptEncoding(hdr) {
			t.Errorf("%s => %d CE %q ETag %q Accept-Ranges %q Content-Length %q, want 200 CE %q ETag %s Accept-Ranges %q",
				label, rec.Code, hdr.Get("Content-Encoding"), hdr.Get("ETag"), hdr.Get("Accept-Ranges"), hdr.Get("Content-Length"),
				tc.coding, wantTag, wantRanges)
		}
		body := rec.Body.Bytes()
		if tc.method == http.MethodGet && tc.coding != "" {
			body = decodeBody(t, tc.coding, body)
		}
		if tc.method == http.MethodGet && !bytes.Equal(body, file) {
			t.Errorf("%s body does not decode to the file", label)
		}
		if tc.method == http.MethodGet {
			rec := doWith(h, tc.method, "/"+name, offerHeader(tc.offer, append([]string{"Range", "bytes=0-3"}, tc.kv...)...))
			if rec.Code != http.StatusPartialContent || rec.Header().Get("ETag") != strong || rec.Header().Get("Content-Encoding") != "" ||
				!bytes.Equal(rec.Body.Bytes(), file[:4]) {
				t.Errorf("%s with a Range => %d %v %q, want the file's first four bytes under %s", label, rec.Code, rec.Header(), rec.Body, strong)
			}
		}
		for _, inm := range []string{strong, "W/" + strong} {
			rec := doWith(h, tc.method, "/"+name, offerHeader(tc.offer, append([]string{"If-None-Match", inm}, tc.kv...)...))
			if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("ETag") != strong ||
				rec.Header().Get("Content-Encoding") != "" {
				t.Errorf("%s If-None-Match %s => %d (%d bytes) ETag %q CE %q, want a bodyless 304 with ETag %s",
					label, inm, rec.Code, rec.Body.Len(), rec.Header().Get("ETag"), rec.Header().Get("Content-Encoding"), strong)
			}
		}
	}
}

// TestTextOnNeitherListIsServedAsItIs (captured 2026-12-30, w8-routine/586):
// neither Render's static sites' origin nor Cloudflare compresses a CSV file,
// captions, a calendar, source code or JSON of its own kind, so each keeps one
// body, one strong tag, its length and its ranges for every client.
func TestTextOnNeitherListIsServedAsItIs(t *testing.T) {
	rules := []StaticHeader{{Path: "/catalog", Name: "Content-Type", Value: "application/linkset+json"}}
	files := map[string]string{
		"data.csv": "text/csv; charset=utf-8", "captions.vtt": "text/vtt; charset=utf-8", "events.ics": "text/calendar; charset=utf-8",
		"tool.py": "text/x-python; charset=utf-8", "render.yaml": "binary/octet-stream", "catalog": "binary/octet-stream",
	}
	body := repeated("a,b\n")
	for name, stored := range files {
		h, _ := newTestHandler(t, Site{Headers: rules}, map[string]Object{key(name): {Body: body, ContentType: stored}})
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			for _, offer := range []string{"", "br", "gzip"} {
				rec := doWith(h, method, "/"+name, offerHeader(offer))
				hdr := rec.Header()
				if hdr.Get("Content-Encoding") != "" || strings.HasPrefix(hdr.Get("ETag"), "W/") || hdr.Get("Accept-Ranges") != "bytes" ||
					hdr.Get("Content-Length") != strconv.Itoa(len(body)) || method == http.MethodGet && !bytes.Equal(rec.Body.Bytes(), body) {
					t.Errorf("%s /%s offered %q => %v, want the file as it is, its tag strong, with its length and ranges", method, name, offer, hdr)
				}
			}
		}
		if rec := doWith(h, http.MethodGet, "/"+name, offerHeader("br", "Range", "bytes=0-3")); rec.Code != http.StatusPartialContent || rec.Body.String() != "a,b\n" {
			t.Errorf("/%s with a Range => %d %q, want its first four bytes", name, rec.Code, rec.Body)
		}
	}
}

// TestNoAcceptEncodingMarkerLeavesTextToTheEdgesDecoder: on a text file the
// marker changes nothing. Its gzip body goes to the edge's forwarder, which
// decodes it, so the client gets the weak tag and no Content-Length, as
// Render sends a client with no Accept-Encoding (w8/359, w8/361).
func TestNoAcceptEncodingMarkerLeavesTextToTheEdgesDecoder(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("app.js"): {Body: repeated("console.log('etag');\n"), ContentType: "text/javascript"},
	})
	rec := doWith(h, http.MethodGet, "/app.js", offerHeader("gzip", noAcceptEncodingHeader, "1"))
	if rec.Header().Get("Content-Encoding") != "gzip" || !strings.HasPrefix(rec.Header().Get("ETag"), "W/") {
		t.Errorf("marked gzip request => CE %q ETag %q, want the weak gzip body", rec.Header().Get("Content-Encoding"), rec.Header().Get("ETag"))
	}
}

// TestRepublishChangesTheTagOnlyWhenBytesChange keeps m160's guarantee: after
// a republish with new bytes the old tag no longer matches, so the next
// revalidation returns them; identical bytes under a new revision keep the tag.
func TestRepublishChangesTheTagOnlyWhenBytesChange(t *testing.T) {
	origin := newFakeOrigin(map[string]Object{
		appID + "/rev-1/version.txt": {Body: []byte("v1"), ContentType: "text/plain"},
		appID + "/rev-2/version.txt": {Body: []byte("v2"), ContentType: "text/plain"},
		appID + "/rev-3/version.txt": {Body: []byte("v2"), ContentType: "text/plain"},
	})
	site := Site{AppID: appID, Revision: "rev-1"}
	h := New(publishResolver{site: &site}, origin, 1<<20)

	old := do(h, http.MethodGet, "/version.txt").Header().Get("ETag")
	site.Revision = "rev-2"
	rec := doWith(h, http.MethodGet, "/version.txt", http.Header{"If-None-Match": {old}})
	if rec.Code != http.StatusOK || rec.Body.String() != "v2" || rec.Header().Get("ETag") == old {
		t.Fatalf("old tag after a changed republish => %d %q ETag %q, want 200 \"v2\" with a new tag", rec.Code, rec.Body, rec.Header().Get("ETag"))
	}
	current := rec.Header().Get("ETag")
	site.Revision = "rev-3"
	if rec := doWith(h, http.MethodGet, "/version.txt", http.Header{"If-None-Match": {current}}); rec.Code != http.StatusNotModified {
		t.Errorf("same bytes under a new revision => %d, want 304", rec.Code)
	}
}

// TestRangeResumeFollowsTheTagsStrength: If-Range needs a strong tag (RFC 9110
// §13.1.5), so a resume holds where the tag is strong, on a file with one
// representation and on a small br body (Render sends a 206 of the br bytes,
// captured 2026-11-21, w8/361), and a stale tag gets the whole file. A
// compressible file's identity body sends the weak form and takes no ranges
// (w8/362), so If-Range with either form gets the whole identity file, and br
// bytes are never spliced onto identity bytes.
func TestRangeResumeFollowsTheTagsStrength(t *testing.T) {
	js := repeated("console.log('resume');\n")
	bin := repeated("\x00\x01resume")
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("app.js"):   {Body: js, ContentType: "text/javascript"},
		key("data.bin"): {Body: bin, ContentType: "application/octet-stream"},
	})
	resume := func(path, offer, ifRange string) *httptest.ResponseRecorder {
		return doWith(h, http.MethodGet, path, http.Header{"Accept-Encoding": {offer}, "Range": {"bytes=0-9"}, "If-Range": {ifRange}})
	}

	binTag := contentETag(bin, contentType("/data.bin", "application/octet-stream"))
	if rec := resume("/data.bin", "br", binTag); rec.Code != http.StatusPartialContent || rec.Body.String() != string(bin[:10]) {
		t.Errorf("If-Range current tag => %d %q, want 206 of the first 10 bytes", rec.Code, rec.Body)
	}
	if rec := resume("/data.bin", "br", `"stale"`); rec.Code != http.StatusOK || rec.Body.Len() != len(bin) {
		t.Errorf("If-Range stale tag => %d (%d bytes), want 200 with the whole file", rec.Code, rec.Body.Len())
	}

	jsTag := contentETag(js, contentType("/app.js", "text/javascript"))
	full := doWith(h, http.MethodGet, "/app.js", brHeader("br"))
	part := resume("/app.js", "br", jsTag)
	if part.Code != http.StatusPartialContent || part.Header().Get("Content-Encoding") != codingBrotli ||
		!bytes.Equal(part.Body.Bytes(), full.Body.Bytes()[:10]) || part.Header().Get("Content-Range") != fmt.Sprintf("bytes 0-9/%d", full.Body.Len()) {
		t.Errorf("br If-Range br tag => %d CE %q Content-Range %q, want 206 of the first 10 br bytes",
			part.Code, part.Header().Get("Content-Encoding"), part.Header().Get("Content-Range"))
	}
	for _, ifRange := range []string{jsTag, "W/" + jsTag} {
		assertIdentity(t, "identity If-Range "+ifRange, resume("/app.js", "identity", ifRange), js)
	}
}

// TestALiveBodyShedCarriesNoGeneratedETag: a request shed for live-body
// memory goes through serveObject and describes no stored representation, so
// it may not leak the generated tag. (A range past the end carries the file's
// tag, as on Render: range_not_satisfiable_test.go, w6/213.)
func TestALiveBodyShedCarriesNoGeneratedETag(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("version.txt"): {Body: []byte(versionBytes), ContentType: "text/plain"},
	})
	h.liveBodies = semaphore.NewWeighted(1)
	rec := do(h, http.MethodGet, "/version.txt")
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("ETag") != "" {
		t.Errorf("live-body shed => %d ETag %q, want 503 with no ETag", rec.Code, rec.Header().Get("ETag"))
	}
}
