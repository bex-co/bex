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

package edgecache

import (
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"os"
	"strconv"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
)

type rangedResponse struct {
	entry  *entry
	body   *os.File
	status string
}

// ifRangeAllows reports whether reqHeader's If-Range precondition (if present)
// allows Range processing against header per RFC 9110 §13.1.5.
func ifRangeAllows(reqHeader, header http.Header) bool {
	vals := reqHeader.Values("If-Range")
	if len(vals) == 0 {
		return true
	}
	if len(vals) != 1 {
		return false
	}
	return byterange.IfRangeMatches(vals[0], header.Get("ETag"), header.Get("Last-Modified"))
}

// writeRangeResponse evaluates reqHeader's Range / If-Range headers against a
// 200 OK entry and writes a 206 Partial Content (single or multipart/byteranges)
// or 416 Range Not Satisfiable response. It returns false when Range is absent,
// ignored, or rejected by If-Range, telling the caller to send the full 200.
func writeRangeResponse(w http.ResponseWriter, reqHeader http.Header, e *entry, body io.ReaderAt) (bool, error) {
	if e.status != http.StatusOK || len(reqHeader.Values("Range")) == 0 {
		return false, nil
	}
	if !ifRangeAllows(reqHeader, e.header) {
		return false, nil
	}
	ranges, ok := byterange.Parse(reqHeader.Get("Range"), e.size)
	if !ok {
		return false, nil
	}

	header := w.Header()
	if len(ranges) == 0 {
		header.Set("Content-Range", "bytes */"+strconv.FormatInt(e.size, 10))
		header.Set("Content-Length", "0")
		header.Del("Content-Type")
		header.Del("Content-Encoding")
		// A 416 carries no Accept-Ranges (w8/363): the stored 200's must
		// not leak onto it.
		header.Del("Accept-Ranges")
		w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
		return true, nil
	}

	if len(ranges) == 1 {
		r := ranges[0]
		header.Set("Content-Range", formatContentRange(r, e.size))
		header.Set("Content-Length", strconv.FormatInt(r.Length(), 10))
		// Render's edge sends no Accept-Ranges on a 206 (w8/363), and the
		// static server sibling drops it too: the stored 200's survives
		// only on the 200 fallback.
		header.Del("Accept-Ranges")
		w.WriteHeader(http.StatusPartialContent)
		var buf []byte
		if body != nil {
			buf = proxyBuffers.Get()
			defer proxyBuffers.Put(buf)
		}
		return true, writeRangeBytes(w, e, body, r, buf)
	}

	partContentType := e.header.Get("Content-Type")
	boundary := multipart.NewWriter(io.Discard).Boundary()
	totalLen, err := multipartRangesLength(boundary, partContentType, e.size, ranges)
	if err != nil {
		return false, nil
	}

	header.Del("Content-Range")
	header.Set("Content-Type", "multipart/byteranges; boundary="+boundary)
	header.Set("Content-Length", strconv.FormatInt(totalLen, 10))
	// No Accept-Ranges on a 206 (w8/363), as on the single-range path above.
	header.Del("Accept-Ranges")
	w.WriteHeader(http.StatusPartialContent)

	var buf []byte
	if body != nil {
		buf = proxyBuffers.Get()
		defer proxyBuffers.Put(buf)
	}
	mw := multipart.NewWriter(w)
	if err := mw.SetBoundary(boundary); err != nil {
		return true, err
	}
	for _, r := range ranges {
		pw, err := mw.CreatePart(rangePartHeader(r, e.size, partContentType))
		if err != nil {
			return true, err
		}
		if err := writeRangeBytes(pw, e, body, r, buf); err != nil {
			return true, err
		}
	}
	return true, mw.Close()
}

func formatContentRange(r byterange.Range, size int64) string {
	return fmt.Sprintf("bytes %d-%d/%d", r.First, r.Last, size)
}

func rangePartHeader(r byterange.Range, size int64, contentType string) textproto.MIMEHeader {
	hdr := textproto.MIMEHeader{
		"Content-Range": {formatContentRange(r, size)},
	}
	if contentType != "" {
		hdr.Set("Content-Type", contentType)
	}
	return hdr
}

func writeRangeBytes(dst io.Writer, e *entry, body io.ReaderAt, r byterange.Range, buf []byte) error {
	if body != nil {
		_, err := io.CopyBuffer(dst, io.NewSectionReader(body, r.First, r.Length()), buf)
		return err
	}
	_, err := dst.Write(e.body[r.First : r.Last+1])
	return err
}

type countingWriter int64

func (c *countingWriter) Write(p []byte) (int, error) {
	*c += countingWriter(len(p))
	return len(p), nil
}

func multipartRangesLength(boundary, contentType string, size int64, ranges []byterange.Range) (int64, error) {
	var cw countingWriter
	mw := multipart.NewWriter(&cw)
	if err := mw.SetBoundary(boundary); err != nil {
		return 0, err
	}
	for _, r := range ranges {
		if _, err := mw.CreatePart(rangePartHeader(r, size, contentType)); err != nil {
			return 0, err
		}
		cw += countingWriter(r.Length())
	}
	if err := mw.Close(); err != nil {
		return 0, err
	}
	return int64(cw), nil
}
