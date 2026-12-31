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

// The static server's own cap on the ranges http.ServeContent reads
// (cmd/staticserver/main.go, w6/217), so this package's tests serve a Range
// as the binary does.
//
//go:debug httpservecontentmaxranges=499

package staticserver

import (
	"bytes"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
)

// Each Range form below was sent to Render's static sites on 2026-12-02
// (w6/215, docs/render-artifacts/static-site-large-files.md): to
// freelance-euradicle.onrender.com's Home/b4logo.png (6,695 bytes) and
// Testimonial/6.mp4 (64,074,101 bytes), which answered every form alike, and
// a subset to sveltekit-static.onrender.com's favicon.png. The spans are the
// ones b4logo.png's 206 sent, so the bodies here are 6,695 bytes too.
const capturedPNGBytes = 6695

type rangeForm struct {
	header []string          // the Range header lines sent
	spans  []byterange.Range // the ranges a 206 sends
	whole  bool              // 200 and the whole body
}

func ignoredRange(value string) rangeForm { return rangeForm{header: []string{value}, whole: true} }
func refusedRange(value string) rangeForm { return rangeForm{header: []string{value}} }
func servedRange(value string, spans ...byterange.Range) rangeForm {
	return rangeForm{header: []string{value}, spans: spans}
}

// rangeSpecs is a Range of n one-byte specs, 0-0 to n-1 - n-1, then extra.
func rangeSpecs(n int, extra ...string) string {
	specs := make([]string, 0, n+len(extra))
	for i := range n {
		specs = append(specs, fmt.Sprintf("%d-%d", i, i))
	}
	return "bytes=" + strings.Join(append(specs, extra...), ",")
}

func oneByteSpans(n int) []byterange.Range {
	spans := make([]byterange.Range, n)
	for i := range spans {
		spans[i] = byterange.Range{First: int64(i), Last: int64(i)}
	}
	return spans
}

var (
	firstTen   = byterange.Range{First: 0, Last: 9}
	twentieths = byterange.Range{First: 20, Last: 29}
	wholePNG   = byterange.Range{First: 0, Last: capturedPNGBytes - 1}
	zeros      = strings.Repeat("0", 3000)
)

var edgeRangeForms = []rangeForm{
	// The edge ignores these and sends the whole body.
	ignoredRange("bytes=abc"),
	ignoredRange("items=0-9"),
	ignoredRange("bytes=0-9,abc"),
	ignoredRange("bytes=0 - 9"),
	ignoredRange("bytes =0-9"),
	ignoredRange("bytes = 0-9"),
	ignoredRange("bytes=0-9 20-29"),
	ignoredRange("bytes=Bytes=0-9"),
	ignoredRange("bytes"),
	ignoredRange(""),
	ignoredRange("bytes=,"),
	ignoredRange("bytes=0-9,"),
	ignoredRange("bytes=,0-9"),
	ignoredRange("bytes=0-9,,20-29"),
	ignoredRange("bytes=0-9,20-29,"),
	ignoredRange("bytes=--1"),
	ignoredRange("bytes=1-a"),
	ignoredRange("bytes=a-9"),
	ignoredRange("bytes=+0-9"),
	ignoredRange("bytes=0-+9"),
	ignoredRange("bytes=0x0-9"),
	ignoredRange("bytes=0-9;x"),
	ignoredRange("bytes=0-0,0-0"),
	ignoredRange("bytes=0-9,0-9"),
	ignoredRange("bytes=0-9,5-14"),
	ignoredRange("bytes=0-9,9-19"),
	ignoredRange("bytes=20-29,0-9"),
	ignoredRange("bytes=0-9,20-29,10-15"),
	ignoredRange("bytes=-10,0-9"),
	ignoredRange("bytes=6000-,0-9"),
	ignoredRange("bytes=0-6690,-10"),
	ignoredRange("bytes=-5,-10"),
	ignoredRange(rangeSpecs(byterange.MaxEdgeRangeSpecs + 1)),
	ignoredRange(rangeSpecs(byterange.MaxEdgeRangeSpecs, "99999999-")),

	// It refuses these with the empty 416.
	refusedRange("bytes="),
	refusedRange("bytes= "),
	refusedRange("bytes=\t"),
	refusedRange("bytes=-"),
	refusedRange("bytes=-0"),
	refusedRange("bytes=9-2"),
	refusedRange("bytes=99999999-"),
	refusedRange("bytes=6695-6695"),
	refusedRange("bytes=99999999999999999999-"),
	refusedRange("bytes=-99999999999999999999"),

	// It reads these.
	servedRange("bytes=0-9", firstTen),
	servedRange(" bytes=0-9", firstTen),
	servedRange("bytes= 0-9", firstTen),
	servedRange("bytes=0-9 ", firstTen),
	servedRange("bytes=\t0-9", firstTen),
	servedRange("bytes=0-9\t", firstTen),
	servedRange("Bytes=0-9", firstTen),
	servedRange("BYTES=0-9", firstTen),
	servedRange("bytes=00-09", firstTen),
	servedRange("bytes=9-9", byterange.Range{First: 9, Last: 9}),
	servedRange("bytes=6694-6694", byterange.Range{First: 6694, Last: 6694}),
	servedRange("bytes=-10", byterange.Range{First: 6685, Last: 6694}),
	servedRange("bytes=0-", wholePNG),
	servedRange("bytes=-6695", wholePNG),
	servedRange("bytes=-6696", wholePNG),
	servedRange("bytes=-99999999", wholePNG),
	servedRange("bytes=0-99999999", wholePNG),
	servedRange("bytes=0-99999999999999999999", wholePNG),
	servedRange("bytes=0-9,9-2", firstTen),
	servedRange("bytes=0-9,-0", firstTen),
	servedRange("bytes=0-9,99999999-", firstTen),
	servedRange("bytes=99999999-,0-9", firstTen),
	servedRange("bytes=0-9,20-29", firstTen, twentieths),
	servedRange("bytes=0-9, 20-29", firstTen, twentieths),
	servedRange("bytes=0-9 ,20-29", firstTen, twentieths),
	servedRange("bytes=0-9 , 20-29", firstTen, twentieths),
	servedRange("bytes=0-9,9-2,20-29", firstTen, twentieths),
	servedRange("bytes=0-9,-0,20-29", firstTen, twentieths),
	servedRange("bytes="+zeros+"0-"+zeros+"9,"+zeros+"20-"+zeros+"29", firstTen, twentieths),
	servedRange("bytes=0-9,10-19", firstTen, byterange.Range{First: 10, Last: 19}),
	servedRange("bytes=0-9,11-19", firstTen, byterange.Range{First: 11, Last: 19}),
	servedRange("bytes=0-9,10-", firstTen, byterange.Range{First: 10, Last: 6694}),
	servedRange("bytes=0-9,-10", firstTen, byterange.Range{First: 6685, Last: 6694}),
	servedRange(rangeSpecs(byterange.MaxEdgeRangeSpecs), oneByteSpans(byterange.MaxEdgeRangeSpecs)...),
	// Two Range lines: the edge reads the first, over HTTP/2 and HTTP/1.1.
	{header: []string{"bytes=0-9", "bytes=20-29"}, spans: []byterange.Range{firstTen}},
}

// capturedPNG is capturedPNGBytes of distinct bytes, so a wrong span shows.
func capturedPNG() []byte {
	b := make([]byte, capturedPNGBytes)
	for i := range b {
		b[i] = byte(i*7 + i>>8)
	}
	return b
}

// TestARangeIsReadAsRendersEdgeReadsIt sends each captured form to a buffered
// image and a streamed video of the same size, by GET and HEAD. Both answer
// alike, a streamed body's several ranges with a multipart 206 too (w6/216),
// which on this small a body reads all its parts in one span of the store.
func TestARangeIsReadAsRendersEdgeReadsIt(t *testing.T) {
	data := capturedPNG()
	stream := &fakeStream{data: data}
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("logo.png"): {Body: data, ContentType: "image/png"},
		key("clip.mp4"): stream.object("video/mp4", largeStoreTag),
	})
	for _, form := range edgeRangeForms {
		for _, path := range []string{"/logo.png", "/clip.mp4"} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				before := len(stream.reads())
				rec := doWith(h, method, path, http.Header{"Range": form.header})
				label := fmt.Sprintf("%s %s Range %.60q", method, path, form.header)
				checkRangeAnswer(t, label, rec, method, data, form)
				if path != "/clip.mp4" {
					continue
				}
				var wantReads []string
				switch {
				case method == http.MethodHead:
				case form.whole:
					wantReads = []string{fmt.Sprintf("0-%d", len(data)-1)}
				case len(form.spans) > 0:
					wantReads = []string{fmt.Sprintf("%d-%d", form.spans[0].First, form.spans[len(form.spans)-1].Last)}
				}
				if got := stream.reads()[before:]; !slices.Equal(got, wantReads) {
					t.Errorf("%s read %v from the store, want %v", label, got, wantReads)
				}
			}
		}
	}
	if got := len(h.streams.slots); got != 0 {
		t.Errorf("%d stream slots still held", got)
	}
}

// Render read malformed and empty ranges the same way on its 243-byte br
// index.html (captured 2026-12-02): a br body a Range addresses takes the
// edge's reading of it in br bytes.
func TestARangeOnABrBodyIsReadAsRendersEdgeReadsIt(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("app.js"): {Body: []byte(strings.Repeat("console.log('range');\n", 64)), ContentType: "text/javascript"},
	})
	full := doWith(h, http.MethodGet, "/app.js", offerHeader("br"))
	br := full.Body.Bytes()
	if full.Header().Get("Content-Encoding") != codingBrotli || len(br) > maxRangedBrotliBytes || len(br) < 30 {
		t.Fatalf("app.js => CE %q, %d bytes, want a br body a Range addresses", full.Header().Get("Content-Encoding"), len(br))
	}
	for _, form := range []rangeForm{
		ignoredRange("bytes=abc"),
		ignoredRange("bytes=20-29,0-9"),
		refusedRange("bytes="),
		refusedRange("bytes=-0"),
		servedRange("Bytes=0-9", firstTen),
		servedRange("bytes=0-9,-0", firstTen),
		servedRange("bytes=0-9,20-29", firstTen, twentieths),
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := doWith(h, method, "/app.js", offerHeader("br", "Range", form.header[0]))
			label := fmt.Sprintf("%s /app.js br Range %q", method, form.header)
			checkRangeAnswer(t, label, rec, method, br, form)
			wantCoding := codingBrotli
			if rec.Code == http.StatusRequestedRangeNotSatisfiable {
				wantCoding = ""
			}
			if got := rec.Header().Get("Content-Encoding"); got != wantCoding {
				t.Errorf("%s => %d Content-Encoding %q, want %q", label, rec.Code, got, wantCoding)
			}
		}
	}
}

// checkRangeAnswer checks rec against want for a body of data.
func checkRangeAnswer(t *testing.T, label string, rec *httptest.ResponseRecorder, method string, data []byte, want rangeForm) {
	t.Helper()
	hdr := rec.Header()
	size := len(data)
	head := method == http.MethodHead
	switch {
	case want.whole:
		if rec.Code != http.StatusOK || hdr.Get("Content-Range") != "" ||
			hdr.Get("Content-Length") != strconv.Itoa(size) || hdr.Get("Accept-Ranges") != "bytes" {
			t.Errorf("%s => %d Content-Range %q Content-Length %q Accept-Ranges %q, want the whole body's 200",
				label, rec.Code, hdr.Get("Content-Range"), hdr.Get("Content-Length"), hdr.Get("Accept-Ranges"))
			return
		}
		if !head && !bytes.Equal(rec.Body.Bytes(), data) {
			t.Errorf("%s sent %d body bytes, want the whole %d", label, rec.Body.Len(), size)
		}
	case len(want.spans) == 0:
		if rec.Code != http.StatusRequestedRangeNotSatisfiable || hdr.Get("Content-Range") != fmt.Sprintf("bytes */%d", size) ||
			hdr.Get("Content-Length") != "0" || hdr.Get("Content-Type") != "" || rec.Body.Len() != 0 {
			t.Errorf("%s => %d Content-Range %q Content-Length %q Content-Type %q and %d body bytes, want the empty 416",
				label, rec.Code, hdr.Get("Content-Range"), hdr.Get("Content-Length"), hdr.Get("Content-Type"), rec.Body.Len())
		}
	case len(want.spans) == 1:
		r := want.spans[0]
		part := data[r.First : r.Last+1]
		if rec.Code != http.StatusPartialContent || hdr.Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", r.First, r.Last, size) ||
			hdr.Get("Content-Length") != strconv.Itoa(len(part)) {
			t.Errorf("%s => %d Content-Range %q Content-Length %q, want 206 of bytes %d-%d",
				label, rec.Code, hdr.Get("Content-Range"), hdr.Get("Content-Length"), r.First, r.Last)
			return
		}
		if !head && !bytes.Equal(rec.Body.Bytes(), part) {
			t.Errorf("%s sent %d body bytes, want bytes %d-%d", label, rec.Body.Len(), r.First, r.Last)
		}
	default:
		mediaType, params, err := mime.ParseMediaType(hdr.Get("Content-Type"))
		if rec.Code != http.StatusPartialContent || err != nil || mediaType != "multipart/byteranges" {
			t.Errorf("%s => %d Content-Type %q, want a multipart 206", label, rec.Code, hdr.Get("Content-Type"))
			return
		}
		if head {
			return
		}
		if got := hdr.Get("Content-Length"); got != strconv.Itoa(rec.Body.Len()) {
			t.Errorf("%s multipart Content-Length = %q, want the %d bytes sent", label, got, rec.Body.Len())
		}
		parts := multipart.NewReader(rec.Body, params["boundary"])
		for i, r := range want.spans {
			p, err := parts.NextPart()
			if err != nil {
				t.Errorf("%s part %d: %v", label, i, err)
				return
			}
			got, _ := io.ReadAll(p)
			if cr := p.Header.Get("Content-Range"); cr != fmt.Sprintf("bytes %d-%d/%d", r.First, r.Last, size) || !bytes.Equal(got, data[r.First:r.Last+1]) {
				t.Errorf("%s part %d = %q with %d bytes, want bytes %d-%d", label, i, cr, len(got), r.First, r.Last)
				return
			}
		}
		if _, err := parts.NextPart(); err != io.EOF {
			t.Errorf("%s has more than %d parts (%v)", label, len(want.spans), err)
		}
	}
}

// FuzzEdgeRanges holds every reading to what ServeContent answers exactly:
// ranges inside the body, ascending without overlap, at most
// byterange.MaxEdgeRangeSpecs of them, and a header that reads back to the
// same ranges.
func FuzzEdgeRanges(f *testing.F) {
	for _, form := range edgeRangeForms {
		f.Add(form.header[0], int64(capturedPNGBytes))
	}
	f.Add("bytes=0-9", int64(0))
	f.Add("bytes=-1", int64(1))
	f.Fuzz(func(t *testing.T, value string, size int64) {
		if size < 0 {
			size = -(size + 1)
		}
		ranges, ok := byterange.Parse(value, size)
		if !ok {
			if ranges != nil {
				t.Fatalf("byterange.Parse(%q, %d) ignored the header with ranges %v", value, size, ranges)
			}
			return
		}
		if len(ranges) > byterange.MaxEdgeRangeSpecs {
			t.Fatalf("byterange.Parse(%q, %d) = %d ranges, past %d", value, size, len(ranges), byterange.MaxEdgeRangeSpecs)
		}
		prev := int64(-1)
		for _, r := range ranges {
			if r.First <= prev || r.Last < r.First || r.Last >= size {
				t.Fatalf("byterange.Parse(%q, %d) = %v: %v is outside the body or out of order", value, size, ranges, r)
			}
			prev = r.Last
		}
		header := byterange.Format(ranges, size)
		again, ok := byterange.Parse(header, size)
		if !ok || !slices.Equal(again, ranges) {
			t.Fatalf("byterange.Format(%v) = %q reads back as %v, %v", ranges, header, again, ok)
		}
	})
}

// TestARangeOnAnEmptyFileIsRefused: a Range on a body of no bytes parses yet
// satisfies nothing — byterange.Parse answers ([], true), which the edge reads
// as its empty 416 (w6/213, w6/215; the edgecache sibling pins Content-Range
// bytes */0) — but ServeContent answers any Range on an empty body with 200,
// so fileResponseWriter answers the 416. Ignored forms, a suffix among them
// (w8-routine/596), still answer as the plain GET, as does any Range on a compressible file's identity body, which
// takes no ranges at any size (ADR029 § Range). By GET and HEAD alike.
func TestARangeOnAnEmptyFileIsRefused(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("empty.png"): {Body: []byte{}, ContentType: "image/png"},
		key("empty.txt"): {Body: []byte{}, ContentType: "text/plain"},
	})
	refused := []string{"bytes=0-", "bytes=0-0", "bytes=-0", "bytes=5-", "bytes="}
	ignored := []string{"items=0-9", "bytes=0-9,", "bytes=0 - 9", "bytes=-3"}
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		for _, path := range []string{"/empty.png", "/empty.txt"} {
			plain := doWith(h, method, path, nil)
			if plain.Code != http.StatusOK || plain.Header().Get("Content-Range") != "" {
				t.Fatalf("%s %s => %d Content-Range %q, want the plain 200", method, path, plain.Code, plain.Header().Get("Content-Range"))
			}
			asPlain := ignored
			if path == "/empty.png" {
				for _, header := range refused {
					rec := doWith(h, method, path, http.Header{"Range": []string{header}})
					checkRangeAnswer(t, fmt.Sprintf("%s %s Range %q", method, path, header), rec, method, []byte{}, refusedRange(header))
				}
			} else {
				asPlain = append(append([]string(nil), refused...), ignored...)
			}
			for _, header := range asPlain {
				rec := doWith(h, method, path, http.Header{"Range": []string{header}})
				label := fmt.Sprintf("%s %s Range %q", method, path, header)
				if rec.Code != plain.Code || rec.Header().Get("Content-Range") != "" ||
					rec.Header().Get("Content-Type") != plain.Header().Get("Content-Type") ||
					!bytes.Equal(rec.Body.Bytes(), plain.Body.Bytes()) {
					t.Errorf("%s => %d Content-Range %q Content-Type %q and %d body bytes, want the plain GET's answer",
						label, rec.Code, rec.Header().Get("Content-Range"), rec.Header().Get("Content-Type"), rec.Body.Len())
				}
			}
		}
	}
}

// TestAnEmptyFileRangeKeepsItsPreconditions: the empty 416 is the Range's own
// answer, so it waits on the preconditions ServeContent evaluates first, as the
// edgecache sibling's HIT does: a matching If-None-Match still answers 304, and
// an If-Range that does not match the file's tag drops the Range to the plain
// 200. A matching If-Range keeps the 416. By GET and HEAD alike.
func TestAnEmptyFileRangeKeepsItsPreconditions(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("empty.png"): {Body: []byte{}, ContentType: "image/png"},
	})
	for _, method := range []string{http.MethodGet, http.MethodHead} {
		tag := doWith(h, method, "/empty.png", nil).Header().Get("Etag")
		if !strings.HasPrefix(tag, `"`) {
			t.Fatalf("%s /empty.png sent ETag %q, want a strong tag", method, tag)
		}
		cases := []struct {
			name   string
			header http.Header
			want   int
		}{
			{"If-None-Match matches", http.Header{"Range": {"bytes=0-"}, "If-None-Match": {tag}}, http.StatusNotModified},
			{"If-Range is another tag", http.Header{"Range": {"bytes=0-"}, "If-Range": {`"other"`}}, http.StatusOK},
			{"If-Range is the weak tag", http.Header{"Range": {"bytes=0-"}, "If-Range": {"W/" + tag}}, http.StatusOK},
			{"If-Range matches", http.Header{"Range": {"bytes=0-"}, "If-Range": {tag}}, http.StatusRequestedRangeNotSatisfiable},
		}
		for _, c := range cases {
			rec := doWith(h, method, "/empty.png", c.header)
			if rec.Code != c.want {
				t.Errorf("%s /empty.png %s => %d, want %d", method, c.name, rec.Code, c.want)
			}
			if c.want != http.StatusRequestedRangeNotSatisfiable && rec.Header().Get("Content-Range") != "" {
				t.Errorf("%s /empty.png %s sent Content-Range %q", method, c.name, rec.Header().Get("Content-Range"))
			}
		}
	}
}
