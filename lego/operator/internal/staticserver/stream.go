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
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/edgecache"
)

// Objects larger than maxOriginObjectBytes (w6/m737, ADR029 § Files above the
// in-memory bound). Render documents no per-file limit for a static site, so
// such an object is served like any other file: its type, the cache policy,
// the security defaults, the site's header rules, its ETag and Last-Modified,
// HEAD, a byte range and If-None-Match. It is never held in memory (codex-security #10): the
// origin returns its metadata, which the cache keeps, and each response copies
// the bytes it sends from the store through one fixed-size buffer. A range
// reads only its own bytes from the store.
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

var (
	errStreamNotOpen = errors.New("staticserver: streamed body read before it was opened")
	errStreamFailed  = errors.New("staticserver: streamed body replaced by an error response")
)

// serveStream answers a streamed object as serveObject answers a buffered one,
// through http.ServeContent over the object's length. Its body is identity:
// encodeBody compresses nothing past maxBrotliBytes either. A request naming
// more than one range gets the whole body, since a multipart answer would read
// the object from the store once per part.
func (h *Handler) serveStream(w http.ResponseWriter, r *http.Request, site Site, obj Object, servedPath, requestPath string) {
	hdr := w.Header()
	setFileHeaders(hdr, site, requestPath, contentType(servedPath, obj.ContentType), obj)
	hdr.Set(edgecache.StatusHeader, fileCacheStatus(obj.cached, hdr))
	s := h.newStreamWriter(w, r, site, obj, requestPath)
	defer s.close()
	singleRange := !strings.Contains(r.Header.Get("Range"), ",")
	lastModified := hdr.Get("Last-Modified")
	fw := &fileResponseWriter{ResponseWriter: s, size: obj.Size, notModifiedETag: hdr.Get("Etag"), lastModified: lastModified, ranged: true}
	http.ServeContent(fw, edgeRequest(r, singleRange, lastModified), servedPath, time.Time{}, s.body)
}

// streamNotFoundPage is serveNotFound for a 404.html above
// maxOriginObjectBytes: the page's headers and its whole identity body.
func (h *Handler) streamNotFoundPage(w http.ResponseWriter, r *http.Request, site Site, obj Object, requestPath string) {
	hdr := w.Header()
	setFileHeaders(hdr, site, requestPath, contentType("/404.html", obj.ContentType), obj)
	hdr.Set("Content-Length", strconv.FormatInt(obj.Size, 10))
	s := h.newStreamWriter(w, r, site, obj, requestPath)
	defer s.close()
	s.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead && !s.failed {
		_, _ = io.CopyN(s, s.body, obj.Size)
	}
}

func (h *Handler) newStreamWriter(w http.ResponseWriter, r *http.Request, site Site, obj Object, requestPath string) *streamWriter {
	return &streamWriter{
		ResponseWriter: w,
		rc:             http.NewResponseController(w),
		h:              h,
		r:              r,
		site:           site,
		requestPath:    requestPath,
		body:           &streamBody{open: obj.Open, size: obj.Size},
	}
}

// streamBody is the io.ReadSeeker http.ServeContent reads a streamed object
// through. Seeking only moves its position: ServeContent learns the length and
// settles the range without a store request, and streamWriter opens the bytes
// the response sends.
type streamBody struct {
	open   func(ctx context.Context, start, end int64) (io.ReadCloser, error)
	size   int64
	offset int64
	rc     io.ReadCloser
}

func (b *streamBody) Seek(offset int64, whence int) (int64, error) {
	switch whence {
	case io.SeekStart:
	case io.SeekCurrent:
		offset += b.offset
	case io.SeekEnd:
		offset += b.size
	default:
		return 0, fmt.Errorf("staticserver: seek whence %d", whence)
	}
	if offset < 0 || b.rc != nil {
		return 0, fmt.Errorf("staticserver: seek to %d of a streamed body", offset)
	}
	b.offset = offset
	return offset, nil
}

func (b *streamBody) Read(p []byte) (int, error) {
	if b.rc == nil {
		return 0, errStreamNotOpen
	}
	return b.rc.Read(p)
}

// streamWriter is the response writer of a streamed object. It opens the
// store's bytes when the response's status is written, once ServeContent has
// settled the status and the range and before anything is sent, so a refused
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
	release     func()
	failed      bool
}

func (s *streamWriter) WriteHeader(code int) {
	if s.r.Method != http.MethodHead && (code == http.StatusOK || code == http.StatusPartialContent || code == http.StatusNotFound) {
		if err := s.open(code); err != nil {
			s.failed = true
			hdr := s.Header()
			clear(hdr)
			hdr.Set(edgecache.StatusHeader, defaultCacheStatus(s.r.Method))
			serveOriginError(s.ResponseWriter, s.site, s.requestPath, err)
			return
		}
	}
	s.ResponseWriter.WriteHeader(code)
}

// open takes a stream slot and opens the bytes a code response sends: the
// range ServeContent wrote into Content-Range for a 206, else the whole object.
func (s *streamWriter) open(code int) error {
	start, end := int64(0), s.body.size-1
	if code == http.StatusPartialContent {
		var size int64
		if _, err := fmt.Sscanf(s.Header().Get("Content-Range"), "bytes %d-%d/%d", &start, &end, &size); err != nil {
			return fmt.Errorf("staticserver: streamed range: %w", err)
		}
	}
	ctx := s.r.Context()
	release, ok := s.h.admitTo(ctx, s.h.clientStreams, s.h.streams, s.site.AppID, clientFrom(ctx))
	if !ok {
		return ErrOverloaded
	}
	rc, err := s.body.open(ctx, start, end)
	if err != nil {
		release()
		return err
	}
	s.release, s.body.rc = release, rc
	return nil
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
	if s.body.rc != nil {
		_ = s.body.rc.Close()
	}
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
