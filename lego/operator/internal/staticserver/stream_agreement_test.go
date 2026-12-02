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
	"testing"
)

// A streamed object (above maxOriginObjectBytes) answers as the buffered path
// would (w6/m737): the same status, headers and bytes for the same method and
// request headers, modulo encoding (stream.go serves identity where the
// buffered path may encode) and the multi-range carve-out below. The ETag
// values legitimately differ (contentETag vs streamETag), so these tests
// compare ETag presence and 304 behavior instead of the value.
func TestStreamedFileAgreesWithBufferedFile(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789abcdef"), 64*1024) // 1 MiB
	newPair := func(t *testing.T) (buf, strm *Handler, bufTag, strmTag string) {
		t.Helper()
		buf, _ = newTestHandler(t, Site{}, map[string]Object{
			key("f.bin"): {Body: data, ContentType: "video/mp4"},
		})
		strm, _ = newTestHandler(t, Site{}, map[string]Object{
			key("f.bin"): (&fakeStream{data: data}).object("video/mp4", `"agree-tag"`),
		})
		return buf, strm, contentETag(data, "video/mp4"), streamETag(`"agree-tag"`, "video/mp4")
	}
	cases := []struct {
		name   string
		method string
		header func(tag string) http.Header
	}{
		{name: "plain GET", method: http.MethodGet, header: func(string) http.Header { return nil }},
		{name: "HEAD", method: http.MethodHead, header: func(string) http.Header { return nil }},
		{name: "closed range", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Range": {"bytes=100-199"}} }},
		{name: "suffix range", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Range": {"bytes=-500"}} }},
		{name: "open range", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Range": {"bytes=100-"}} }},
		{name: "unsatisfiable range", method: http.MethodGet, header: func(string) http.Header {
			return http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", len(data)+10, len(data)+20)}}
		}},
		{name: "HEAD range", method: http.MethodHead, header: func(string) http.Header { return http.Header{"Range": {"bytes=100-199"}} }},
		{name: "If-None-Match match", method: http.MethodGet, header: func(tag string) http.Header { return http.Header{"If-None-Match": {tag}} }},
		{name: "If-None-Match weak", method: http.MethodGet, header: func(tag string) http.Header { return http.Header{"If-None-Match": {"W/" + tag}} }},
		{name: "If-None-Match star", method: http.MethodGet, header: func(string) http.Header { return http.Header{"If-None-Match": {"*"}} }},
		{name: "If-None-Match mismatch", method: http.MethodGet, header: func(string) http.Header { return http.Header{"If-None-Match": {`"nope"`}} }},
		{name: "If-Range match", method: http.MethodGet, header: func(tag string) http.Header { return http.Header{"Range": {"bytes=0-99"}, "If-Range": {tag}} }},
		{name: "If-Range stale", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Range": {"bytes=0-99"}, "If-Range": {`"stale"`}} }},
		{name: "gzip range", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Range": {"bytes=100-199"}, "Accept-Encoding": {"gzip"}} }},
		{name: "br range", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Range": {"bytes=100-199"}, "Accept-Encoding": {"br"}} }},
		{name: "gzip plain", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Accept-Encoding": {"gzip"}} }},
		{name: "br plain", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Accept-Encoding": {"br"}} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf, strm, bufTag, strmTag := newPair(t)
			brec := doWith(buf, tc.method, "/f.bin", tc.header(bufTag))
			srec := doWith(strm, tc.method, "/f.bin", tc.header(strmTag))
			if brec.Code != srec.Code {
				t.Errorf("status: buffered=%d streamed=%d", brec.Code, srec.Code)
			}
			assertSameFileHeaders(t, brec.Header(), srec.Header())
			if !bytes.Equal(brec.Body.Bytes(), srec.Body.Bytes()) {
				t.Errorf("body: buffered=%d bytes streamed=%d bytes", brec.Body.Len(), srec.Body.Len())
			}
		})
	}
}

// A request naming more than one range is the one deliberate file divergence:
// the buffered path serves Go's multipart 206 while the streamed path serves
// the whole body with 200, since a multipart answer would read the object from
// the store once per part (stream.go). A 200 to a Range request is RFC 9110
// §14.2-legal, so the divergence only costs multi-range clients the savings.
func TestStreamedFileDowngradesMultiRangeToWholeBody(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789abcdef"), 64*1024)
	strm, _ := newTestHandler(t, Site{}, map[string]Object{
		key("f.bin"): (&fakeStream{data: data}).object("video/mp4", `"agree-tag"`),
	})
	rec := doWith(strm, http.MethodGet, "/f.bin", http.Header{"Range": {"bytes=0-9,20-29"}})
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), data) {
		t.Fatalf("multi-range => %d with %d bytes, want 200 and the whole body", rec.Code, rec.Body.Len())
	}
	if got := rec.Header().Get("Content-Type"); got != "video/mp4" {
		t.Errorf("Content-Type = %q, want the file's type, not a multipart body", got)
	}
}

// A miss answers 404 with the site's 404.html on both projections, whatever
// the request's preconditions or Range say (serveNotFound). The streamed page
// is served identity where the buffered one follows the site's encoding rules
// (a br 404.html to a br client, w8/359), so encoding headers and the body may
// differ on a br request; the status and every other header agree.
func TestStreamedNotFoundPageAgreesWithBufferedPage(t *testing.T) {
	data := bytes.Repeat([]byte("0123456789abcdef"), 1024)
	newPair := func(t *testing.T) (buf, strm *Handler, bufTag, strmTag string) {
		t.Helper()
		buf, _ = newTestHandler(t, Site{NoSPAFallback: true}, map[string]Object{
			key("404.html"): {Body: data, ContentType: "text/html; charset=utf-8"},
		})
		strm, _ = newTestHandler(t, Site{NoSPAFallback: true}, map[string]Object{
			key("404.html"): (&fakeStream{data: data}).object("text/html; charset=utf-8", `"nf-tag"`),
		})
		return buf, strm, contentETag(data, "text/html; charset=utf-8"), streamETag(`"nf-tag"`, "text/html; charset=utf-8")
	}
	cases := []struct {
		name                string
		method              string
		header              func(tag string) http.Header
		encodesBufferedOnly bool // br cell: buffered encodes, streamed stays identity
	}{
		{name: "plain", method: http.MethodGet, header: func(string) http.Header { return nil }},
		{name: "HEAD", method: http.MethodHead, header: func(string) http.Header { return nil }},
		{name: "range ignored", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Range": {"bytes=0-9"}} }},
		{name: "If-None-Match ignored", method: http.MethodGet, header: func(tag string) http.Header { return http.Header{"If-None-Match": {tag}} }},
		{name: "br encodes buffered only", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Accept-Encoding": {"br"}} }, encodesBufferedOnly: true},
		{name: "gzip", method: http.MethodGet, header: func(string) http.Header { return http.Header{"Accept-Encoding": {"gzip"}} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			buf, strm, bufTag, strmTag := newPair(t)
			brec := doWith(buf, tc.method, "/missing", tc.header(bufTag))
			srec := doWith(strm, tc.method, "/missing", tc.header(strmTag))
			if brec.Code != http.StatusNotFound || srec.Code != http.StatusNotFound {
				t.Fatalf("status: buffered=%d streamed=%d, want 404 on both", brec.Code, srec.Code)
			}
			var skip []string
			if tc.encodesBufferedOnly {
				// The buffered page br-encodes while the streamed one stays
				// identity; those two headers follow the encoding.
				skip = []string{"Content-Encoding", "Content-Length"}
			}
			assertSameFileHeaders(t, brec.Header(), srec.Header(), skip...)
			if tc.encodesBufferedOnly {
				if got := brec.Header().Get("Content-Encoding"); got != "br" {
					t.Errorf("buffered Content-Encoding = %q, want the br 404.html", got)
				}
				if got := srec.Header().Get("Content-Encoding"); got != "" {
					t.Errorf("streamed Content-Encoding = %q, want identity", got)
				}
				return
			}
			if !bytes.Equal(brec.Body.Bytes(), srec.Body.Bytes()) {
				t.Errorf("body: buffered=%d bytes streamed=%d bytes", brec.Body.Len(), srec.Body.Len())
			}
		})
	}
}

// assertSameFileHeaders compares the response headers two projections of one
// file must share: everything but the ETag value (compared as presence) and
// any skipped names (encoding-derived headers under a documented carve-out).
func assertSameFileHeaders(t *testing.T, buffered, streamed http.Header, skip ...string) {
	t.Helper()
	for _, name := range []string{
		"Content-Type", "Content-Encoding", "Accept-Ranges", "Vary",
		"Cache-Control", "X-Content-Type-Options", "Content-Range",
		"Content-Length", "Cf-Cache-Status",
	} {
		if slices.Contains(skip, name) {
			continue
		}
		if bv, sv := buffered.Get(name), streamed.Get(name); bv != sv {
			t.Errorf("%s: buffered=%q streamed=%q", name, bv, sv)
		}
	}
	if be, se := buffered.Get("Etag"), streamed.Get("Etag"); (be == "") != (se == "") {
		t.Errorf("Etag presence: buffered=%q streamed=%q", be, se)
	}
}
