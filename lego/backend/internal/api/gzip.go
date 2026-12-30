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

package api

import (
	"bufio"
	"bytes"
	"compress/flate"
	"compress/gzip"
	"encoding/binary"
	"hash/crc32"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
)

// gzipWriterPool reuses gzip.Writers across requests — each compressed response
// borrows one and returns it on close, so a high request rate doesn't churn the
// allocator (w9/m61).
var gzipWriterPool = sync.Pool{
	New: func() any { return gzip.NewWriter(io.Discard) },
}

// withGzip compresses read-path responses (GraphQL/REST JSON compresses 70–85%)
// when the client offers `Accept-Encoding: gzip`, while leaving streaming and
// bodiless responses untouched. The compress/skip decision is made from the
// response the handler actually produces (its status code, `Content-Type`, and
// whether it writes any bytes), not a route allowlist, so a future SSE route
// can never silently regress into a buffered, latency-added stream and bodiless
// `200`/`202`/`204`/`304`/`HEAD` responses never carry `Content-Encoding: gzip`
// or an empty 23-byte gzip frame (w34-routine/421, w22/033).
func withGzip(next http.Handler) http.Handler {
	return gzipHandler(next, false)
}

// withGzipVaryOnCompress is withGzip naming Accept-Encoding in Vary only on a
// response it compresses, as Render's Managed OIDC issuer does: its bodiless
// 405 and health check carry no Vary, its documents and 404 do (probed
// 2026-12-10, w8-routine/436).
func withGzipVaryOnCompress(next http.Handler) http.Handler {
	return gzipHandler(next, true)
}

func gzipHandler(next http.Handler, varyOnCompress bool) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodHead || !clientAcceptsGzip(r) {
			next.ServeHTTP(w, r)
			return
		}
		// Advertise that the representation varies by Accept-Encoding so shared
		// caches don't hand a gzip body to an identity-only client.
		if !varyOnCompress {
			w.Header().Add("Vary", "Accept-Encoding")
		}
		gw := &gzipResponseWriter{ResponseWriter: w, varyOnCompress: varyOnCompress}
		defer gw.close()
		next.ServeHTTP(gw, r)
	})
}

// clientAcceptsGzip reports whether the request's Accept-Encoding lists
// gzip with a non-zero weight. An explicit q=0 refusal is honored:
// duplicate entries (and repeated q parameters) take the conservative
// minimum weight, as the edge tiers read them, so a later bare repetition
// cannot override a refusal. A malformed weight counts as zero.
func clientAcceptsGzip(r *http.Request) bool {
	q := -1.0
	for _, line := range r.Header.Values("Accept-Encoding") {
		for _, part := range strings.Split(line, ",") {
			token, params, _ := strings.Cut(part, ";")
			if !strings.EqualFold(strings.TrimSpace(token), "gzip") {
				continue
			}
			if v := gzipQValue(params); q < 0 || v < q {
				q = v
			}
		}
	}
	return q > 0
}

// gzipQValue extracts the weight from one gzip entry's parameters: 1 when
// absent, 0 when malformed or out of range; repeated q parameters take the
// conservative minimum.
func gzipQValue(params string) float64 {
	q := 1.0
	for _, param := range strings.Split(params, ";") {
		name, value, _ := strings.Cut(param, "=")
		if !strings.EqualFold(strings.TrimSpace(name), "q") {
			continue
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || !(v >= 0 && v <= 1) {
			return 0
		}
		if v < q {
			q = v
		}
	}
	return q
}

func statusForbidsBody(code int) bool {
	return code < 200 || code == http.StatusNoContent || code == http.StatusNotModified
}

type gzipResponseWriter struct {
	http.ResponseWriter
	gz             *gzip.Writer
	status         int
	decided        bool
	compress       bool
	wroteHeader    bool
	varyOnCompress bool
}

// decide runs once, at the first non-empty Write, and chooses whether to
// compress from the headers the handler set.
func (g *gzipResponseWriter) decide() {
	if g.decided {
		return
	}
	g.decided = true
	h := g.Header()
	ct := h.Get("Content-Type")
	// Never compress an event stream (per-event flush latency) or a body the
	// handler already encoded itself.
	if strings.HasPrefix(ct, "text/event-stream") || h.Get("Content-Encoding") != "" {
		return
	}
	g.compress = true
	// Length is unknown after compression, and a stale identity length would be
	// wrong on the wire.
	h.Del("Content-Length")
	h.Set("Content-Encoding", "gzip")
	if g.varyOnCompress {
		h.Add("Vary", "Accept-Encoding")
	}
	gz := gzipWriterPool.Get().(*gzip.Writer)
	gz.Reset(g.ResponseWriter)
	g.gz = gz
}

func (g *gzipResponseWriter) WriteHeader(code int) {
	if g.wroteHeader || g.status != 0 {
		return
	}
	// Informational 1xx responses (other than 101 Switching Protocols) precede
	// the final status and carry no body; forward them uncompressed without
	// locking in the final status code.
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		g.ResponseWriter.WriteHeader(code)
		return
	}
	g.status = code
	h := g.Header()
	if statusForbidsBody(code) || strings.HasPrefix(h.Get("Content-Type"), "text/event-stream") || h.Get("Content-Encoding") != "" {
		g.decided = true
		g.compress = false
		g.wroteHeader = true
		g.ResponseWriter.WriteHeader(code)
	}
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	if !g.wroteHeader {
		if g.status == 0 {
			g.status = http.StatusOK
		}
		g.decide()
		g.wroteHeader = true
		g.ResponseWriter.WriteHeader(g.status)
	}
	if g.compress {
		return g.gz.Write(b)
	}
	return g.ResponseWriter.Write(b)
}

// Flush keeps streaming responses live: if headers are still deferred, it sends
// them uncompressed before flushing so the wire headers match subsequent writes;
// for a compressed body it flushes the gzip framing first.
func (g *gzipResponseWriter) Flush() {
	if !g.wroteHeader {
		g.decided = true
		g.compress = false
		g.wroteHeader = true
		if g.status != 0 {
			g.ResponseWriter.WriteHeader(g.status)
		}
	}
	if g.compress && g.gz != nil {
		_ = g.gz.Flush()
	}
	if f, ok := g.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// Hijack passes through so any hijacking handler (never compressed) still works.
func (g *gzipResponseWriter) Hijack() (net.Conn, *bufio.ReadWriter, error) {
	if h, ok := g.ResponseWriter.(http.Hijacker); ok {
		conn, rw, err := h.Hijack()
		if err == nil {
			g.decided = true
			g.compress = false
			g.wroteHeader = true
		}
		return conn, rw, err
	}
	return nil, nil, http.ErrNotSupported
}

// Unwrap lets http.ResponseController reach the underlying writer's
// Flusher/Hijacker/etc. when a handler uses the controller API.
func (g *gzipResponseWriter) Unwrap() http.ResponseWriter {
	return g.ResponseWriter
}

// close finishes the gzip stream and returns the writer to the pool, or sends a
// deferred bodiless status header uncompressed with 0 bytes.
func (g *gzipResponseWriter) close() {
	if g.gz != nil {
		_ = g.gz.Close()
		gzipWriterPool.Put(g.gz)
		g.gz = nil
		return
	}
	if !g.wroteHeader && g.status != 0 {
		g.wroteHeader = true
		g.ResponseWriter.WriteHeader(g.status)
	}
}

// deflateBlocks compresses body into whole deflate blocks, none of them the
// last, so that gzipAround can put the same ones in many answers.
func deflateBlocks(body []byte) []byte {
	var blocks bytes.Buffer
	w, _ := flate.NewWriter(&blocks, flate.DefaultCompression) // errs on an unknown level only
	_, _ = w.Write(body)
	_ = w.Flush()
	return bytes.Clone(blocks.Bytes())
}

// gzipAround is the gzip encoding, in parts, of head, body and tail together,
// where deflated is deflateBlocks(body). head and tail are stored as they are.
func gzipAround(head, body, deflated, tail []byte) [][]byte {
	header := []byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 0xff} // RFC 1952: deflate, no time, unknown OS
	sum := crc32.ChecksumIEEE(head)
	sum = crc32.Update(sum, crc32.IEEETable, body)
	sum = crc32.Update(sum, crc32.IEEETable, tail)
	end := appendStoredBlocks(nil, tail, true)
	end = binary.LittleEndian.AppendUint32(end, sum)
	end = binary.LittleEndian.AppendUint32(end, uint32(len(head)+len(body)+len(tail)))
	return [][]byte{appendStoredBlocks(header, head, false), deflated, end}
}

// appendStoredBlocks appends p as deflate's uncompressed blocks (RFC 1951
// section 3.2.4), of at most 65,535 bytes each; last ends the deflate stream.
func appendStoredBlocks(dst, p []byte, last bool) []byte {
	for more := true; more; {
		n := min(len(p), 1<<16-1)
		block := p[:n]
		p = p[n:]
		more = len(p) > 0
		var final byte
		if last && !more {
			final = 1
		}
		dst = append(dst, final)
		dst = binary.LittleEndian.AppendUint16(dst, uint16(n))
		dst = binary.LittleEndian.AppendUint16(dst, ^uint16(n))
		dst = append(dst, block...)
	}
	return dst
}
