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
	"compress/gzip"
	"io"
	"net"
	"net/http"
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

// clientAcceptsGzip reports whether the request's Accept-Encoding lists gzip
// (ignoring any q-value; a q=0 refusal is rare and the cost of honoring the
// coarse check is nil).
func clientAcceptsGzip(r *http.Request) bool {
	for _, part := range strings.Split(r.Header.Get("Accept-Encoding"), ",") {
		token := strings.TrimSpace(strings.SplitN(part, ";", 2)[0])
		if strings.EqualFold(token, "gzip") {
			return true
		}
	}
	return false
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
