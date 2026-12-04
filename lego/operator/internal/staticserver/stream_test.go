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
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// largeFileBytes is the length of the large test file: past the in-memory
// bound, as t003's acceptance names.
const largeFileBytes = 40 << 20

// largeFile is a 40 MiB body no two of whose 4-byte-aligned words repeat, so
// a range read from the wrong offset never matches the right bytes.
var largeFile = sync.OnceValue(func() []byte {
	b := make([]byte, largeFileBytes)
	for i := 0; i < len(b); i += 4 {
		b[i], b[i+1], b[i+2], b[i+3] = byte(i>>2), byte(i>>10), byte(i>>18), byte(i>>26)^0x5a
	}
	return b
})

// fakeStream is a streamed object of a fake origin over data. It records the
// ranges each Open read and how many of its bodies are still open.
type fakeStream struct {
	data []byte
	// fail, when set, is what Open returns.
	fail error

	mu     sync.Mutex
	ranges []string
	open   int
}

func (f *fakeStream) object(contentType, storeTag string) Object {
	return Object{ContentType: contentType, Size: int64(len(f.data)), StoreETag: storeTag, Open: f.openRange}
}

func (f *fakeStream) openRange(ctx context.Context, start, end int64) (io.ReadCloser, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return nil, f.fail
	}
	f.ranges = append(f.ranges, fmt.Sprintf("%d-%d", start, end))
	f.open++
	return &trackedBody{ctx: ctx, r: bytes.NewReader(f.data[start : end+1]), closed: f.closed}, nil
}

func (f *fakeStream) closed() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.open--
}

func (f *fakeStream) reads() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.ranges)
}

func (f *fakeStream) openBodies() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.open
}

// trackedBody is a store body that honors its request's context, as the S3
// SDK's does, and reports its Close once.
type trackedBody struct {
	ctx    context.Context
	r      io.Reader
	closed func()
	once   sync.Once
}

func (b *trackedBody) Read(p []byte) (int, error) {
	if err := b.ctx.Err(); err != nil {
		return 0, err
	}
	return b.r.Read(p)
}

func (b *trackedBody) Close() error {
	b.once.Do(b.closed)
	return nil
}

const largeStoreTag = `"9b2cf535f27731c974343645a3985328-5"`

// newLargeFileHandler serves largeFile at /big.bin as video/mp4.
func newLargeFileHandler(t *testing.T, site Site) (*Handler, *fakeOrigin, *fakeStream) {
	t.Helper()
	stream := &fakeStream{data: largeFile()}
	h, origin := newTestHandler(t, site, map[string]Object{
		key("big.bin"): stream.object("video/mp4", largeStoreTag),
	})
	return h, origin, stream
}

func TestLargeFileServesItsWholeBodyWithFileHeaders(t *testing.T) {
	h, origin, stream := newLargeFileHandler(t, Site{})
	for i, wantStatus := range []string{"MISS", "HIT"} {
		rec := do(h, http.MethodGet, "/big.bin")
		if rec.Code != http.StatusOK {
			t.Fatalf("GET #%d => %d, want 200 (body %.80q)", i, rec.Code, rec.Body)
		}
		if !bytes.Equal(rec.Body.Bytes(), largeFile()) {
			t.Fatalf("GET #%d body is %d bytes and differs from the published file", i, rec.Body.Len())
		}
		hdr := rec.Header()
		for name, want := range map[string]string{
			"Content-Length":            strconv.Itoa(largeFileBytes),
			"Content-Type":              "video/mp4",
			"Cache-Control":             defaultCacheControl,
			"Strict-Transport-Security": defaultStrictTransportSecurity,
			"X-Content-Type-Options":    "nosniff",
			"Etag":                      streamETag(largeStoreTag, "video/mp4"),
			"Accept-Ranges":             "bytes",
			"Vary":                      "Accept-Encoding",
			"Cf-Cache-Status":           wantStatus,
		} {
			if got := hdr.Get(name); got != want {
				t.Errorf("GET #%d %s = %q, want %q", i, name, got, want)
			}
		}
	}
	if got := origin.gets[key("big.bin")]; got != 1 {
		t.Errorf("origin metadata fetches = %d, want 1: the cache keeps a streamed object's metadata", got)
	}
	whole := fmt.Sprintf("0-%d", largeFileBytes-1)
	if got := stream.reads(); !slices.Equal(got, []string{whole, whole}) {
		t.Errorf("store reads = %v, want the whole object once per GET", got)
	}
	if n := stream.openBodies(); n != 0 {
		t.Errorf("%d store bodies left open", n)
	}
	if got := len(h.streams.slots); got != 0 {
		t.Errorf("%d stream slots still held after the responses", got)
	}
}

func TestLargeFileAnswersHeadRangesAndValidatorsWithoutReadingMore(t *testing.T) {
	tag := streamETag(largeStoreTag, "video/mp4")
	data := largeFile()
	cases := []struct {
		name         string
		method       string
		header       http.Header
		status       int
		body         []byte
		contentRange string
		reads        []string
	}{
		{name: "HEAD", method: http.MethodHead, status: http.StatusOK},
		{
			name: "closed range", method: http.MethodGet, header: http.Header{"Range": {"bytes=1000000-1000999"}},
			status: http.StatusPartialContent, body: data[1000000:1001000],
			contentRange: fmt.Sprintf("bytes 1000000-1000999/%d", largeFileBytes), reads: []string{"1000000-1000999"},
		},
		{
			name: "suffix range", method: http.MethodGet, header: http.Header{"Range": {"bytes=-500"}},
			status: http.StatusPartialContent, body: data[largeFileBytes-500:],
			contentRange: fmt.Sprintf("bytes %d-%d/%d", largeFileBytes-500, largeFileBytes-1, largeFileBytes),
			reads:        []string{fmt.Sprintf("%d-%d", largeFileBytes-500, largeFileBytes-1)},
		},
		{
			name: "range past the end", method: http.MethodGet,
			header: http.Header{"Range": {fmt.Sprintf("bytes=%d-%d", largeFileBytes+10, largeFileBytes+20)}},
			status: http.StatusRequestedRangeNotSatisfiable, contentRange: fmt.Sprintf("bytes */%d", largeFileBytes),
		},
		{name: "matching If-None-Match", method: http.MethodGet, header: http.Header{"If-None-Match": {tag}}, status: http.StatusNotModified},
		{name: "weak If-None-Match", method: http.MethodGet, header: http.Header{"If-None-Match": {"W/" + tag}}, status: http.StatusNotModified},
		{name: "If-None-Match on HEAD", method: http.MethodHead, header: http.Header{"If-None-Match": {tag}}, status: http.StatusNotModified},
		{
			name: "If-Range with the current tag", method: http.MethodGet,
			header: http.Header{"Range": {"bytes=0-99"}, "If-Range": {tag}},
			status: http.StatusPartialContent, body: data[:100],
			contentRange: fmt.Sprintf("bytes 0-99/%d", largeFileBytes), reads: []string{"0-99"},
		},
		{
			name: "If-Range with a stale tag", method: http.MethodGet,
			header: http.Header{"Range": {"bytes=0-99"}, "If-Range": {`"stale"`}},
			status: http.StatusOK, body: data, reads: []string{fmt.Sprintf("0-%d", largeFileBytes-1)},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, _, stream := newLargeFileHandler(t, Site{})
			rec := doWith(h, tc.method, "/big.bin", tc.header)
			if rec.Code != tc.status {
				t.Fatalf("%s => %d, want %d (body %.80q)", tc.name, rec.Code, tc.status, rec.Body)
			}
			if tc.body != nil && !bytes.Equal(rec.Body.Bytes(), tc.body) {
				t.Errorf("body is %d bytes, want the %d requested", rec.Body.Len(), len(tc.body))
			}
			if tc.body == nil && rec.Body.Len() > 0 {
				t.Errorf("body = %d bytes, want none", rec.Body.Len())
			}
			if got := rec.Header().Get("Content-Range"); got != tc.contentRange {
				t.Errorf("Content-Range = %q, want %q", got, tc.contentRange)
			}
			if got := stream.reads(); !slices.Equal(got, tc.reads) {
				t.Errorf("store reads = %v, want %v", got, tc.reads)
			}
			switch tc.status {
			case http.StatusOK:
				if tc.method == http.MethodHead && rec.Header().Get("Content-Length") != strconv.Itoa(largeFileBytes) {
					t.Errorf("HEAD Content-Length = %q, want %d", rec.Header().Get("Content-Length"), largeFileBytes)
				}
			case http.StatusNotModified:
				if got := rec.Header().Get("Etag"); got != tag {
					t.Errorf("304 Etag = %q, want %q", got, tag)
				}
			case http.StatusPartialContent:
				if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(tc.body)) {
					t.Errorf("206 Content-Length = %q, want %d", got, len(tc.body))
				}
			}
		})
	}
}

// spacedRanges is n one-byte ranges, the first at 0 and the ith gap(i) bytes
// past the one before it.
func spacedRanges(n int, gap func(i int) int64) []byterange.Range {
	ranges := []byterange.Range{{First: 0, Last: 0}}
	for i := 1; i < n; i++ {
		at := ranges[i-1].Last + 1 + gap(i)
		ranges = append(ranges, byterange.Range{First: at, Last: at})
	}
	return ranges
}

func rangeHeader(ranges []byterange.Range) string { return byterange.Format(ranges, largeFileBytes) }

func spanReads(spans ...byterange.Range) []string {
	reads := make([]string, len(spans))
	for i, s := range spans {
		reads[i] = fmt.Sprintf("%d-%d", s.First, s.Last)
	}
	return reads
}

// Render's edge answers several ranges of its 64 MB video with a multipart 206
// (captured 2026-12-02, w6/215), and a streamed file does too (w6/216). Each
// part is read from the store: neighbors within storeSpanGap in one ranged
// GET, ranges further apart in a GET each, and never more than maxStoreSpans
// GETs, cut at the widest gaps.
func TestLargeFileAnswersSeveralRangesWithAMultipart206(t *testing.T) {
	// Render's second form: 499 one-byte ranges 1,000 bytes apart.
	rendersForm := spacedRanges(byterange.MaxEdgeRangeSpecs, func(int) int64 { return 999 })
	// 30 ranges, each gap past storeSpanGap and wider than the one before,
	// so the last 15 gaps are the cuts.
	spread := spacedRanges(30, func(i int) int64 { return storeSpanGap + 1 + int64(i)*100 })
	spreadReads := append(spanReads(byterange.Range{First: 0, Last: spread[14].Last}), spanReads(spread[15:]...)...)
	far := []byterange.Range{firstTen, {First: 30000000, Last: 30000009}, {First: largeFileBytes - 10, Last: largeFileBytes - 1}}
	for _, tc := range []struct {
		name   string
		ranges []byterange.Range
		reads  []string
	}{
		{"bytes=0-9,20-29", []byterange.Range{firstTen, twentieths}, []string{"0-29"}},
		{"499 ranges 1,000 bytes apart", rendersForm, []string{"0-498000"}},
		{"ranges far apart", far, spanReads(far...)},
		{"more spans than maxStoreSpans", spread, spreadReads},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if len(tc.reads) > maxStoreSpans {
				t.Fatalf("the case wants %d store reads, past maxStoreSpans", len(tc.reads))
			}
			h, _, stream := newLargeFileHandler(t, Site{})
			form := servedRange(rangeHeader(tc.ranges), tc.ranges...)
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				before := len(stream.reads())
				rec := doWith(h, method, "/big.bin", http.Header{"Range": form.header})
				checkRangeAnswer(t, method+" "+tc.name, rec, method, largeFile(), form)
				want := tc.reads
				if method == http.MethodHead {
					want = nil
				}
				if got := stream.reads()[before:]; !slices.Equal(got, want) {
					t.Errorf("%s read %v from the store, want %v", method, got, want)
				}
			}
			if n := stream.openBodies(); n != 0 {
				t.Errorf("%d store bodies left open", n)
			}
			if got := len(h.streams.slots); got != 0 {
				t.Errorf("%d stream slots still held", got)
			}
		})
	}
}

func TestStoreSpansReadNeighborsTogetherAndCutAtTheWidestGaps(t *testing.T) {
	gap := int64(storeSpanGap)
	// 17 far ranges, 16 gaps: the narrowest, between the third and fourth,
	// is read through.
	far := spacedRanges(17, func(i int) int64 {
		if i == 3 {
			return 2 * gap
		}
		return 3 * gap
	})
	// Equal gaps past maxStoreSpans: the earlier cuts are kept, so the last
	// span reads through the rest.
	even := spacedRanges(20, func(int) int64 { return 2 * gap })
	for _, tc := range []struct {
		name   string
		ranges []byterange.Range
		want   []byterange.Range
	}{
		{"one range", []byterange.Range{{First: 5, Last: 9}}, []byterange.Range{{First: 5, Last: 9}}},
		{"adjacent", []byterange.Range{{First: 0, Last: 9}, {First: 10, Last: 19}}, []byterange.Range{{First: 0, Last: 19}}},
		{"a gap of storeSpanGap", []byterange.Range{{First: 0, Last: 9}, {First: 10 + gap, Last: 19 + gap}}, []byterange.Range{{First: 0, Last: 19 + gap}}},
		{"a gap past it", []byterange.Range{{First: 0, Last: 9}, {First: 11 + gap, Last: 19 + gap}}, []byterange.Range{{First: 0, Last: 9}, {First: 11 + gap, Last: 19 + gap}}},
		{
			"close and far", []byterange.Range{{First: 0, Last: 0}, {First: 100, Last: 100}, {First: 5 * gap, Last: 5 * gap}, {First: 5*gap + 50, Last: 5*gap + 60}},
			[]byterange.Range{{First: 0, Last: 100}, {First: 5 * gap, Last: 5*gap + 60}},
		},
		{"one span too many", far, slices.Concat(far[:2], []byterange.Range{{First: far[2].First, Last: far[3].Last}}, far[4:])},
		{"equal gaps", even, append(slices.Clone(even[:maxStoreSpans-1]), byterange.Range{First: even[maxStoreSpans-1].First, Last: even[19].Last})},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := storeSpans(tc.ranges); !slices.Equal(got, tc.want) {
				t.Errorf("storeSpans(%v) = %v, want %v", tc.ranges, got, tc.want)
			}
		})
	}
}

func TestLargeFileFollowsTheSiteHeaderRulesAndRoutes(t *testing.T) {
	h, _, _ := newLargeFileHandler(t, Site{
		Headers: []appv1alpha1.StaticHeader{
			{Path: "/*", Name: "Cache-Control", Value: "public, max-age=3600"},
			{Path: "/movie", Name: "X-Frame-Options", Value: "DENY"},
			{Path: "/big.bin", Name: "X-Frame-Options", Value: "must-not-apply"},
		},
		Routes: []appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/movie", Destination: "/big.bin"}},
	})
	rec := doWith(h, http.MethodGet, "/movie", http.Header{"Accept-Encoding": {"br, gzip"}})
	if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), largeFile()) {
		t.Fatalf("rewritten GET => %d with %d bytes, want 200 and the whole file", rec.Code, rec.Body.Len())
	}
	if got := rec.Header().Get("Cache-Control"); got != "public, max-age=3600" {
		t.Errorf("Cache-Control = %q, want the rule's value", got)
	}
	if got := rec.Header().Get("X-Frame-Options"); got != "DENY" {
		t.Errorf("X-Frame-Options = %q, want the request path's rule", got)
	}
	if got := rec.Header().Get("Content-Encoding"); got != "" {
		t.Errorf("Content-Encoding = %q, want identity", got)
	}
}

// A 404.html above the in-memory bound streams with the small page's rules:
// its identity body sends the weak form of its tag (w8/361, w6/m744) and no
// Content-Length (w6/214).
func TestLargeNotFoundPageStreamsWith404(t *testing.T) {
	stream := &fakeStream{data: largeFile()}
	h, _ := newTestHandler(t, Site{NoSPAFallback: true}, map[string]Object{
		key("404.html"): stream.object("text/html; charset=utf-8", largeStoreTag),
	})
	rec := do(h, http.MethodGet, "/missing")
	if rec.Code != http.StatusNotFound || !bytes.Equal(rec.Body.Bytes(), largeFile()) {
		t.Fatalf("miss => %d with %d bytes, want 404 and the whole 404.html", rec.Code, rec.Body.Len())
	}
	if got, framed := rec.Header()["Content-Length"]; framed {
		t.Errorf("Content-Length = %q, want none", got)
	}
	if got := rec.Header().Get("Etag"); got != "W/"+streamETag(largeStoreTag, "text/html; charset=utf-8") {
		t.Errorf("Etag = %q, want the weak form of the page's tag", got)
	}
	head := do(h, http.MethodHead, "/missing")
	if head.Code != http.StatusNotFound || head.Body.Len() != 0 {
		t.Errorf("HEAD miss => %d with %d bytes, want 404 and no body", head.Code, head.Body.Len())
	}
	if got := len(stream.reads()); got != 1 {
		t.Errorf("store reads = %d, want 1 (HEAD reads none)", got)
	}
}

// A store failure or a full stream cap is known before the status is sent, so
// it answers its own class with the site's error headers, never a 200 cut
// short or the file's validators.
func TestLargeFileOpenFailureAnswersItsErrorClass(t *testing.T) {
	for _, tc := range []struct {
		name   string
		fail   error
		full   bool
		status int
	}{
		{name: "store error", fail: errors.New("api error InternalError"), status: http.StatusBadGateway},
		{name: "no stream slot", full: true, status: http.StatusServiceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _, stream := newLargeFileHandler(t, Site{Headers: markerHeaders()})
			stream.fail = tc.fail
			if tc.full {
				h.streams = newFetchGate(1, 0)
				h.admission.wait = 0
				if !h.streams.acquire("other-site") {
					t.Fatal("could not take the only stream slot")
				}
			}
			rec := do(h, http.MethodGet, "/big.bin")
			if rec.Code != tc.status {
				t.Fatalf("GET => %d, want %d", rec.Code, tc.status)
			}
			assertMarker(t, rec)
			for _, name := range []string{"Etag", "Cache-Control", "Accept-Ranges", "Strict-Transport-Security"} {
				if got := rec.Header().Get(name); got != "" {
					t.Errorf("%s = %q on a %d, want none", name, got, tc.status)
				}
			}
			if got := rec.Header().Get("Cf-Cache-Status"); got != "BYPASS" {
				t.Errorf("Cf-Cache-Status = %q, want BYPASS", got)
			}
			if tc.full && rec.Header().Get("Retry-After") == "" {
				t.Error("503 without Retry-After")
			}
		})
	}
}

func TestLargeFileWithoutAStoreTagHasNoETag(t *testing.T) {
	stream := &fakeStream{data: largeFile()}
	h, _ := newTestHandler(t, Site{}, map[string]Object{key("big.bin"): stream.object("video/mp4", "")})
	rec := do(h, http.MethodGet, "/big.bin")
	if rec.Code != http.StatusOK || rec.Body.Len() != largeFileBytes {
		t.Fatalf("GET => %d with %d bytes, want 200 and the whole file", rec.Code, rec.Body.Len())
	}
	if got := rec.Header().Get("Etag"); got != "" {
		t.Errorf("Etag = %q, want none without the store's tag", got)
	}
}

func TestStreamETagFollowsTheStoreTagAndType(t *testing.T) {
	base := streamETag(`"a"`, "video/mp4")
	if base != streamETag(`"a"`, "video/mp4") {
		t.Fatal("the same store tag and type give different tags")
	}
	for name, other := range map[string]string{
		"store tag": streamETag(`"b"`, "video/mp4"),
		"type":      streamETag(`"a"`, "video/webm"),
		"content":   contentETag([]byte(`"a"`), "video/mp4"),
	} {
		if other == base {
			t.Errorf("a different %s gives the same tag %s", name, base)
		}
	}
}
