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
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// Objects larger than maxOriginObjectBytes (w6/m737, ADR029 § Files above the
// in-memory bound). Render documents no per-file limit for a static site, so
// such an object is served like any other file: its type, the cache policy,
// the security defaults, the site's header rules, its ETag and Last-Modified,
// HEAD, a byte range and If-None-Match. A compressible one is sent in the
// coding the request negotiates, from the variants its publish stored
// (variants.go, w6/m744). It is never held in memory (codex-security #10): the
// origin returns its metadata, which the cache keeps, and each response copies
// the bytes it sends from the store through one fixed-size buffer. A range
// reads only its own bytes from the store, and several ranges answer a
// multipart 206 that reads them in at most maxStoreSpans store requests.
//
// A copy holds a slot of the replica's, its site's and its client's stream
// caps until it ends, so memory stays flat however many large downloads run.
// A request that finds no slot waits briefly for one (admission.go) and is
// then shed with 503 + Retry-After. HEAD, a 304 and a 416 copy nothing and
// take no slot.
const (
	defaultMaxStreams       = 64
	defaultMaxSiteStreams   = 32
	defaultMaxClientStreams = 16
)

// streamWriteTimeout bounds each write of a streamed body to its client. It
// replaces the server's whole-response WriteTimeout for that response, so a
// large file over a slow link completes, while a client that stops reading is
// cut off and gives its slot back. A var so a test can shorten it.
var streamWriteTimeout = 30 * time.Second

// A multipart 206 of a streamed body (w6/216) reads its ranges from the store
// in spans (storeSpans): ranges at most storeSpanGap apart share one ranged
// GET, which reads through the bytes between them, and past maxStoreSpans the
// narrowest gaps left are read through too. A response therefore costs at
// most maxStoreSpans store requests and never more bytes than the whole
// object, so it costs the store no more than a 200 does, plus 15 requests. A
// gap of up to 1 MiB is read through rather than paid for with another
// request's round trip.
const (
	maxStoreSpans = 16
	storeSpanGap  = 1 << 20
)

var (
	errStreamNotOpen = errors.New("staticserver: streamed body read before it was opened")
	errStreamFailed  = errors.New("staticserver: streamed body replaced by an error response")
	errStreamStopped = errors.New("staticserver: streamed body read after its response ended")
)

// streamNotFoundPage writes a 404.html body above maxOriginObjectBytes,
// identity or a stored variant, whose headers serveNotFound has set: the
// status and the whole body.
func (h *Handler) streamNotFoundPage(w http.ResponseWriter, r *http.Request, site Site, body Object, requestPath string) {
	s := h.newStreamWriter(w, r, site, body, requestPath)
	defer s.close()
	s.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead && !s.failed {
		_, _ = io.CopyN(s, s.body, body.Size)
	}
	s.finish()
}

func (h *Handler) newStreamWriter(w http.ResponseWriter, r *http.Request, site Site, obj Object, requestPath string) *streamWriter {
	ctx, cancel := context.WithCancel(r.Context())
	return &streamWriter{
		ResponseWriter: w,
		rc:             http.NewResponseController(w),
		h:              h,
		r:              r,
		site:           site,
		requestPath:    requestPath,
		body:           &streamBody{open: obj.Open, size: obj.Size, ctx: ctx, cancel: cancel, metrics: h.metrics},
	}
}

// streamBody is the io.ReadSeeker http.ServeContent reads a streamed object
// through. Seeking only moves its position: ServeContent learns the length and
// settles the status and the ranges without a store request. Once
// streamWriter has opened the spans of the store the response sends (begin),
// a read takes its bytes from the span that holds the position, read forward
// through any bytes between two ranges in it, and opens the next span when the
// position passes the end of the open one.
//
// ServeContent reads a multipart 206 from a goroutine of its own, which may
// still be inside a read when the response ends, so mu holds each read
// against stop, which first cancels ctx so that a read waiting on the store
// returns at once.
type streamBody struct {
	open   func(ctx context.Context, start, end int64) (io.ReadCloser, error)
	size   int64
	ctx    context.Context
	cancel context.CancelFunc
	// metrics, when set, counts each span's store request and bytes.
	metrics *Metrics

	mu     sync.Mutex
	offset int64
	// spans are the store spans the response reads, and next the index of
	// the one to open after the open one.
	spans []byterange.Range
	next  int
	// rc reads the open span, whose last byte is end, from at.
	rc      io.ReadCloser
	at, end int64
	// left counts the bytes of the response's ranges not yet read.
	left    int64
	stopped bool
}

func (b *streamBody) Seek(offset int64, whence int) (int64, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += b.offset
	case io.SeekEnd:
		offset += b.size
	default:
		return 0, fmt.Errorf("staticserver: seek whence %d", whence)
	}
	if offset < 0 {
		return 0, fmt.Errorf("staticserver: seek to %d of a streamed body", offset)
	}
	b.offset = offset
	return offset, nil
}

func (b *streamBody) Read(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch {
	case b.stopped:
		return 0, errStreamStopped
	case b.spans == nil:
		return 0, errStreamNotOpen
	}
	if err := b.reach(); err != nil {
		return 0, err
	}
	n, err := b.rc.Read(p)
	b.at += int64(n)
	b.offset += int64(n)
	b.left -= int64(n)
	return n, err
}

// begin opens the first of the store spans a response of ranges reads; the
// rest open as the reads reach them.
func (b *streamBody) begin(ranges []byterange.Range) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.spans = storeSpans(ranges)
	if err := b.openSpan(); err != nil {
		b.spans = nil
		return err
	}
	for _, r := range ranges {
		b.left += r.Length()
	}
	return nil
}

// reach moves the store's read to offset: through the bytes before it in the
// open span, or to the span that holds it, which it opens.
func (b *streamBody) reach() error {
	if b.rc != nil && b.offset > b.end {
		_ = b.rc.Close()
		b.rc = nil
	}
	if b.rc == nil {
		for b.next < len(b.spans) && b.spans[b.next].Last < b.offset {
			b.next++
		}
		if b.next == len(b.spans) || b.spans[b.next].First > b.offset {
			return fmt.Errorf("staticserver: read at %d of a streamed body outside the spans it opened", b.offset)
		}
		if err := b.openSpan(); err != nil {
			return err
		}
	}
	if b.offset < b.at {
		return fmt.Errorf("staticserver: read at %d of a streamed body behind its store read at %d", b.offset, b.at)
	}
	n, err := io.CopyN(io.Discard, b.rc, b.offset-b.at)
	b.at += n
	return err
}

// openSpan opens spans[next].
func (b *streamBody) openSpan() error {
	span := b.spans[b.next]
	start := time.Now()
	rc, err := b.open(b.ctx, span.First, span.Last)
	if err != nil {
		b.metrics.originFetch(b.ctx, originStream, err, time.Since(start))
		return err
	}
	if b.metrics != nil {
		rc = &originBody{ReadCloser: rc, m: b.metrics, ctx: b.ctx, latency: time.Since(start)}
	}
	b.next++
	b.rc, b.at, b.end = rc, span.First, span.Last
	return nil
}

// stop ends the store's reads for good: what a read is waiting on is
// cancelled, the open body is closed, and no read after it reaches the store.
// It reports whether the response's ranges were read short.
func (b *streamBody) stop() (short bool) {
	b.cancel()
	b.mu.Lock()
	defer b.mu.Unlock()
	b.stopped = true
	if b.rc != nil {
		_ = b.rc.Close()
		b.rc = nil
	}
	return b.left > 0
}

// storeSpans is the spans of the store a response of ranges, ascending and
// apart as byterange.Parse reads them, reads: one span for each run of ranges
// no more than storeSpanGap apart, and at most maxStoreSpans, cut at the widest
// gaps (the earlier of two as wide).
func storeSpans(ranges []byterange.Range) []byterange.Range {
	gap := func(i int) int64 { return ranges[i].First - ranges[i-1].Last - 1 }
	// cuts holds the index of each range that starts a span after the first.
	var cuts []int
	for i := 1; i < len(ranges); i++ {
		if gap(i) > storeSpanGap {
			cuts = append(cuts, i)
		}
	}
	if len(cuts) >= maxStoreSpans {
		slices.SortStableFunc(cuts, func(i, j int) int { return cmp.Compare(gap(j), gap(i)) })
		cuts = cuts[:maxStoreSpans-1]
		slices.Sort(cuts)
	}
	spans := make([]byterange.Range, 0, len(cuts)+1)
	first := 0
	for _, next := range append(cuts, len(ranges)) {
		spans = append(spans, byterange.Range{First: ranges[first].First, Last: ranges[next-1].Last})
		first = next
	}
	return spans
}

// streamWriter is the response writer of a streamed object. It opens the
// store's bytes when the response's status is written, once ServeContent has
// settled the status and the ranges and before anything is sent, so a refused
// slot or a failed store request still answers its own class (503 or 502)
// rather than a truncated 200. Each write extends the connection's write
// deadline by streamWriteTimeout.
type streamWriter struct {
	http.ResponseWriter
	rc          *http.ResponseController
	h           *Handler
	r           *http.Request
	site        Site
	requestPath string
	body        *streamBody
	// ranges are the ranges the request ServeContent read names, as
	// edgeRequest wrote them: what a 206 sends.
	ranges  []byterange.Range
	release func()
	failed  bool
}

func (s *streamWriter) WriteHeader(code int) {
	if s.r.Method != http.MethodHead && (code == http.StatusOK || code == http.StatusPartialContent || code == http.StatusNotFound) {
		if err := s.open(code); err != nil {
			s.failed = true
			hdr := s.Header()
			clear(hdr)
			hdr.Set(cachepolicy.StatusHeader, defaultCacheStatus(s.r.Method))
			serveOriginError(s.ResponseWriter, s.r, s.site, s.requestPath, err)
			return
		}
	}
	s.ResponseWriter.WriteHeader(code)
}

// open takes a stream slot and opens the bytes a code response sends: the
// ranges of a 206, one or a multipart answer's, else the whole object. One
// slot covers every span a multipart answer reads, one after the other.
func (s *streamWriter) open(code int) error {
	ranges := []byterange.Range{{First: 0, Last: s.body.size - 1}}
	if code == http.StatusPartialContent {
		if len(s.ranges) == 0 {
			return errors.New("staticserver: streamed 206 for a request that names no range")
		}
		ranges = s.ranges
	}
	ctx := s.r.Context()
	release, ok := s.h.admitTo(ctx, s.h.clientStreams, s.h.streams, streamSheds, s.site.AppID, clientFrom(ctx))
	if !ok {
		return ErrOverloaded
	}
	if err := s.body.begin(ranges); err != nil {
		release()
		return err
	}
	s.release = release
	return nil
}

// finish ends the response's store reads and aborts a response whose copy
// stopped short of the bytes it opened: the store dropped, or the client left
// or stalled. A body sent without Content-Length (w6/214) would otherwise end
// its chunks as if complete, and a framed one is cut off the same way, so the
// client sees a truncated body. http.ErrAbortHandler closes the connection
// unlogged.
func (s *streamWriter) finish() {
	if s.body.stop() {
		panic(http.ErrAbortHandler)
	}
}

func (s *streamWriter) Write(p []byte) (int, error) {
	if s.failed {
		return 0, errStreamFailed
	}
	// A writer with no deadline support (a test recorder) keeps none.
	_ = s.rc.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
	return s.ResponseWriter.Write(p)
}

// close ends the copy: the store's body is closed, which cancels what is left
// of its read, and the stream slot is given back.
func (s *streamWriter) close() {
	s.body.stop()
	if s.release != nil {
		s.release()
	}
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (s *streamWriter) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// streamETag is a streamed object's strong entity tag (ADR029 § Files above
// the in-memory bound): derived from the store's ETag of its bytes and its
// served type, since its bytes are never all in one place to hash. It is the
// same on every replica and after a restart, changes when the bytes or the
// type change, and has contentETag's form. No store tag, no tag.
func streamETag(storeTag, servedType string) string {
	if storeTag == "" {
		return ""
	}
	return hashTag([]byte("store"), []byte(storeTag), []byte(servedType))
}
