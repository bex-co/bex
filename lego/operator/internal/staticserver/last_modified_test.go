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
	"slices"
	"strconv"
	"testing"
	"time"
)

// Render sends every file, and a site's 404.html page, its own upload time as
// Last-Modified, in RFC 9110's form with a literal UTC for GMT, and never
// answers If-Modified-Since with 304 (captured 2026-12-01 on six sites,
// w6/208). The store may report the time in any zone; the header is UTC.
var (
	pageUploaded     = time.Date(2026, 12, 1, 17, 47, 56, 0, time.FixedZone("PST", -8*60*60))
	assetUploaded    = time.Date(2026, 12, 2, 1, 47, 58, 0, time.UTC)
	notFoundUploaded = time.Date(2026, 12, 2, 1, 47, 55, 0, time.UTC)
)

const (
	pageLastModified     = "Wed, 02 Dec 2026 01:47:56 UTC"
	assetLastModified    = "Wed, 02 Dec 2026 01:47:58 UTC"
	notFoundLastModified = "Wed, 02 Dec 2026 01:47:55 UTC"
)

// logoBytes is a binary body Render ranges: its type is never compressed.
var logoBytes = bytes.Repeat([]byte{0x89, 'P', 'N', 'G', 0, 1, 2, 3}, 512)

// lastModifiedSite publishes a compressible page, a stylesheet, an image, a
// 404.html page and a file the store gave no time, with /about rewritten to
// the page.
func lastModifiedSite(t *testing.T, site Site) (*Handler, *fakeOrigin) {
	t.Helper()
	site.NoSPAFallback = true
	site.Routes = append(site.Routes, StaticRoute{Type: "rewrite", Source: "/about", Destination: "/index.html"})
	return newTestHandler(t, site, map[string]Object{
		key("index.html"):  {Body: repeated("<p>home</p>\n"), ContentType: "text/html", LastModified: pageUploaded},
		key("style.css"):   {Body: []byte("body{margin:0}"), ContentType: "text/css", LastModified: assetUploaded},
		key("logo.png"):    {Body: logoBytes, ContentType: "image/png", LastModified: assetUploaded},
		key("404.html"):    {Body: []byte("custom 404"), ContentType: "text/html", LastModified: notFoundUploaded},
		key("untimed.txt"): {Body: []byte("no time"), ContentType: "text/plain"},
	})
}

// largeTimedFileHandler serves largeFile at /big.bin, streamed, uploaded at
// assetUploaded.
func largeTimedFileHandler(t *testing.T) (*Handler, *fakeOrigin, *fakeStream) {
	t.Helper()
	stream := &fakeStream{data: largeFile()}
	obj := stream.object("video/mp4", largeStoreTag)
	obj.LastModified = assetUploaded
	h, origin := newTestHandler(t, Site{}, map[string]Object{key("big.bin"): obj})
	return h, origin, stream
}

func TestFilesCarryTheirUploadTimeInRendersForm(t *testing.T) {
	h, _ := lastModifiedSite(t, Site{})
	cases := []struct {
		path   string
		status int
		want   string
	}{
		{"/", http.StatusOK, pageLastModified},
		{"/index.html", http.StatusOK, pageLastModified},
		{"/about", http.StatusOK, pageLastModified},
		{"/style.css", http.StatusOK, assetLastModified},
		{"/logo.png", http.StatusOK, assetLastModified},
		{"/no-such-page", http.StatusNotFound, notFoundLastModified},
		{"/untimed.txt", http.StatusOK, ""},
	}
	for _, tc := range cases {
		for _, offer := range []string{"", "gzip", "br"} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				// Each miss is of a path of its own: a HEAD of a path answered
				// before reads the origin's own answer (w8-routine/547).
				target := tc.path
				if tc.status == http.StatusNotFound {
					target += "-" + method + "-" + offer
				}
				rec := doWith(h, method, target, brHeader(offer))
				label := fmt.Sprintf("%s %s offered %q", method, target, offer)
				if rec.Code != tc.status {
					t.Errorf("%s => %d, want %d", label, rec.Code, tc.status)
				}
				if got := rec.Header().Get("Last-Modified"); got != tc.want {
					t.Errorf("%s Last-Modified = %q, want %q", label, got, tc.want)
				}
			}
		}
	}

	big, _, _ := largeTimedFileHandler(t)
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		if got := do(big, method, "/big.bin").Header().Get("Last-Modified"); got != assetLastModified {
			t.Errorf("%s streamed file Last-Modified = %q, want %q", method, got, assetLastModified)
		}
	}
	stream := &fakeStream{data: largeFile()}
	page := stream.object("text/html; charset=utf-8", largeStoreTag)
	page.LastModified = notFoundUploaded
	streamed404, _ := newTestHandler(t, Site{NoSPAFallback: true}, map[string]Object{key("404.html"): page})
	if rec := do(streamed404, http.MethodGet, "/missing"); rec.Code != http.StatusNotFound || rec.Header().Get("Last-Modified") != notFoundLastModified {
		t.Errorf("streamed 404.html miss => %d Last-Modified %q, want 404 with %q", rec.Code, rec.Header().Get("Last-Modified"), notFoundLastModified)
	}
}

// Render answers 200 and the body whatever If-Modified-Since says, the file's
// own value or a later time included, and ignores If-Unmodified-Since.
func TestIfModifiedSinceStillAnswersTheFile(t *testing.T) {
	h, _ := lastModifiedSite(t, Site{})
	big, _, _ := largeTimedFileHandler(t)
	for _, tc := range []struct{ header, value string }{
		{"If-Modified-Since", "Tue, 01 Dec 2026 00:00:00 GMT"},
		{"If-Modified-Since", "Wed, 02 Dec 2026 01:47:58 GMT"},
		{"If-Modified-Since", assetLastModified},
		{"If-Modified-Since", "Thu, 03 Dec 2026 00:00:00 GMT"},
		{"If-Unmodified-Since", "Mon, 01 Jan 2001 00:00:00 GMT"},
	} {
		precondition := http.Header{tc.header: {tc.value}}
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := doWith(h, method, "/style.css", precondition)
			wantBody := "body{margin:0}"
			if method == http.MethodHead {
				wantBody = ""
			}
			if rec.Code != http.StatusOK || rec.Body.String() != wantBody || rec.Header().Get("Last-Modified") != assetLastModified {
				t.Errorf("%s %s: %s => %d %q Last-Modified %q, want 200 %q with %q", method, tc.header, tc.value, rec.Code, rec.Body, rec.Header().Get("Last-Modified"), wantBody, assetLastModified)
			}
		}
		if rec := doWith(big, http.MethodHead, "/big.bin", precondition); rec.Code != http.StatusOK {
			t.Errorf("HEAD streamed file %s: %s => %d, want 200", tc.header, tc.value, rec.Code)
		}
	}
}

// A matching If-None-Match still gets its bodyless 304, which keeps the
// file's Last-Modified beside the strong tag, as Render's 304 does (captured
// 2026-12-02 on four sites, w6/208); Go's ServeContent would drop it.
func TestA304KeepsTheFilesLastModified(t *testing.T) {
	h, _ := lastModifiedSite(t, Site{})
	for _, offer := range []string{"", "gzip", "br"} {
		tag := doWith(h, http.MethodGet, "/", brHeader(offer)).Header().Get("Etag")
		header := brHeader(offer)
		header.Set("If-None-Match", tag)
		rec := doWith(h, http.MethodGet, "/", header)
		if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 || rec.Header().Get("Last-Modified") != pageLastModified ||
			rec.Header().Get("Etag") != contentETag(repeated("<p>home</p>\n"), "text/html") {
			t.Errorf("offered %q: If-None-Match %s => %d (%d bytes) Last-Modified %q ETag %q, want a bodyless 304 with %q and the strong tag",
				offer, tag, rec.Code, rec.Body.Len(), rec.Header().Get("Last-Modified"), rec.Header().Get("Etag"), pageLastModified)
		}
	}

	big, _, stream := largeTimedFileHandler(t)
	rec := doWith(big, http.MethodGet, "/big.bin", http.Header{"If-None-Match": {streamETag(largeStoreTag, "video/mp4")}})
	if rec.Code != http.StatusNotModified || rec.Header().Get("Last-Modified") != assetLastModified {
		t.Errorf("streamed file If-None-Match => %d Last-Modified %q, want 304 with %q", rec.Code, rec.Header().Get("Last-Modified"), assetLastModified)
	}
	if got := stream.reads(); len(got) != 0 {
		t.Errorf("store reads = %v, want none for a 304", got)
	}
}

// Render's edge takes an If-Range that is exactly the file's Last-Modified as
// a match and sends the range; any other date, the RFC's GMT form of the same
// instant included, gets the whole file (captured 2026-12-02, w6/208).
func TestIfRangeWithTheLastModifiedValueTakesTheRange(t *testing.T) {
	h, _ := lastModifiedSite(t, Site{})
	big, _, _ := largeTimedFileHandler(t)
	data := largeFile()
	cases := []struct {
		ifRange string
		ranged  bool
	}{
		{assetLastModified, true},
		{"Wed, 02 Dec 2026 01:47:58 GMT", false},
		{"Wed, 02 Dec 2026 01:47:57 UTC", false},
		{"Thu, 03 Dec 2026 01:47:58 UTC", false},
		{"wed, 02 dec 2026 01:47:58 utc", false},
	}
	for _, tc := range cases {
		header := http.Header{"Range": {"bytes=0-9"}, "If-Range": {tc.ifRange}}
		rec := doWith(h, http.MethodGet, "/logo.png", header)
		want, wantBody := http.StatusOK, logoBytes
		if tc.ranged {
			want, wantBody = http.StatusPartialContent, logoBytes[:10]
		}
		if rec.Code != want || !bytes.Equal(rec.Body.Bytes(), wantBody) {
			t.Errorf("If-Range %q => %d with %d bytes, want %d with %d", tc.ifRange, rec.Code, rec.Body.Len(), want, len(wantBody))
		}
		if tc.ranged && rec.Header().Get("Content-Range") != "bytes 0-9/"+strconv.Itoa(len(logoBytes)) {
			t.Errorf("If-Range %q Content-Range = %q", tc.ifRange, rec.Header().Get("Content-Range"))
		}

		rec = doWith(big, http.MethodGet, "/big.bin", header)
		want, wantBody = http.StatusOK, data
		if tc.ranged {
			want, wantBody = http.StatusPartialContent, data[:10]
		}
		if rec.Code != want || !bytes.Equal(rec.Body.Bytes(), wantBody) {
			t.Errorf("streamed If-Range %q => %d with %d bytes, want %d with %d", tc.ifRange, rec.Code, rec.Body.Len(), want, len(wantBody))
		}
	}
}

// The cache keeps an object's time with its bytes or its metadata, so a
// cached response carries the same Last-Modified as the fetch.
func TestACachedObjectKeepsItsUploadTime(t *testing.T) {
	h, origin := lastModifiedSite(t, Site{})
	big, bigOrigin, _ := largeTimedFileHandler(t)
	for _, tc := range []struct {
		h      *Handler
		origin *fakeOrigin
		path   string
	}{{h, origin, "/style.css"}, {big, bigOrigin, "/big.bin"}} {
		got := make([]string, 0, 2)
		for range 2 {
			rec := do(tc.h, http.MethodGet, tc.path)
			got = append(got, rec.Header().Get("Cf-Cache-Status")+" "+rec.Header().Get("Last-Modified"))
		}
		if want := []string{"MISS " + assetLastModified, "HIT " + assetLastModified}; !slices.Equal(got, want) {
			t.Errorf("%s responses = %q, want %q", tc.path, got, want)
		}
		if n := tc.origin.gets[key(tc.path[1:])]; n != 1 {
			t.Errorf("%s origin fetches = %d, want 1", tc.path, n)
		}
	}
}

// A saved Last-Modified rule replaces the upload time, as a saved ETag rule
// replaces the generated tag (w4/272), and its 304 keeps the rule's value.
func TestALastModifiedRuleReplacesTheUploadTime(t *testing.T) {
	const ruled = "Fri, 01 Jan 2021 00:00:00 GMT"
	h, _ := lastModifiedSite(t, Site{Headers: []StaticHeader{{Path: "/style.css", Name: "Last-Modified", Value: ruled}}})
	first := do(h, http.MethodGet, "/style.css")
	if got := first.Header().Get("Last-Modified"); got != ruled {
		t.Fatalf("Last-Modified = %q, want the rule's %q", got, ruled)
	}
	rec := doWith(h, http.MethodGet, "/style.css", http.Header{"If-None-Match": {first.Header().Get("Etag")}})
	if rec.Code != http.StatusNotModified || rec.Header().Get("Last-Modified") != ruled {
		t.Errorf("If-None-Match => %d Last-Modified %q, want 304 with the rule's %q", rec.Code, rec.Header().Get("Last-Modified"), ruled)
	}
	if got := do(h, http.MethodGet, "/logo.png").Header().Get("Last-Modified"); got != assetLastModified {
		t.Errorf("unmatched path Last-Modified = %q, want the upload time %q", got, assetLastModified)
	}
}

// S3Origin keeps the store's Last-Modified on a buffered object and on a
// streamed one's metadata.
func TestS3OriginKeepsTheStoresUploadTime(t *testing.T) {
	for _, size := range []int64{5, maxOriginObjectBytes + 1} {
		store := &fakeS3Object{size: size, tag: `"t"`, contentType: "application/octet-stream", lastModified: assetUploaded}
		obj, err := newTestS3Origin(t, store).Get(t.Context(), "site/rev-1/big.txt")
		if err != nil {
			t.Fatal(err)
		}
		if !obj.LastModified.Equal(assetUploaded) {
			t.Errorf("%d-byte object (streamed: %t) LastModified = %v, want %v", size, obj.Open != nil, obj.LastModified, assetUploaded)
		}
	}
}
