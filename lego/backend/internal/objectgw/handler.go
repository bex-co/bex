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

package objectgw

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

const (
	// StreamDeadline is the longest one response may take to write, and
	// WriteStall how long a reader may go without taking a byte. The server's own
	// 120 s write timeout would cut a large object going to a slow reader, so each
	// streamed GET extends it as bytes are taken (a reader that stops is cut after
	// WriteStall, one that keeps up runs until StreamDeadline, the bound bex-api's
	// streams use too, ADR112 D3).
	StreamDeadline = 30 * time.Minute
	WriteStall     = time.Minute
)

// entityHeaders are the headers of Wasabi's answer that reach the visitor: what
// the object was stored with (ADR112 D4 serves the stored Content-Type and
// Cache-Control) and what describes the answer's bytes. Nothing else of Wasabi's
// is relayed: no x-amz-* header and no request id.
var entityHeaders = []string{
	"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified",
	"Cache-Control", "Content-Disposition", "Content-Encoding", "Content-Language", "Expires",
}

// copyBufs holds the buffers relayed bodies are copied through, so a stream does
// not allocate one of its own.
var copyBufs = sync.Pool{New: func() any { b := make([]byte, 32<<10); return &b }}

// Handler is the gateway: GET and HEAD of a public bucket's objects, and CORS
// preflight. Everything else is 404 or 405.
type Handler struct {
	Resolver Resolver
	Origin   Origin
	Limits   *Limits
	Meter    *Meter
	Metrics  *Metrics

	cache     *objectCache
	buffering chan struct{}
}

// NewHandler builds a handler over its parts, with a cache of the production size.
func NewHandler(resolver Resolver, origin Origin, limits *Limits, meter *Meter, metrics *Metrics) *Handler {
	return &Handler{
		Resolver: resolver, Origin: origin, Limits: limits, Meter: meter, Metrics: metrics,
		cache: newObjectCache(), buffering: make(chan struct{}, MaxBufferedFetches),
	}
}

// reqState is what one request learns on its way, for the telemetry written
// after it ends.
type reqState struct {
	workspaceID string
	origin      responseOrigin
	result      requestResult
}

// countingWriter counts the body bytes written, which is what the meters and the
// byte counter report: exactly what went to the visitor. A streamed response
// also keeps its write deadline ahead of the reader (see WriteStall).
type countingWriter struct {
	http.ResponseWriter
	n      int64
	status int // 0 until an answer starts

	rc       *http.ResponseController // set by stream
	hardStop time.Time
	deadline time.Time
}

func (c *countingWriter) WriteHeader(code int) {
	if c.status == 0 {
		c.status = code
	}
	c.ResponseWriter.WriteHeader(code)
}

func (c *countingWriter) Write(p []byte) (int, error) {
	if c.rc != nil {
		c.extendDeadline()
	}
	n, err := c.ResponseWriter.Write(p)
	c.n += int64(n)
	return n, err
}

func (c *countingWriter) Unwrap() http.ResponseWriter { return c.ResponseWriter }

// stream starts the rolling write deadline of a response that may be large.
func (c *countingWriter) stream() {
	c.rc = http.NewResponseController(c.ResponseWriter)
	c.hardStop = time.Now().Add(StreamDeadline)
	c.extendDeadline()
}

// extendDeadline pushes the write deadline WriteStall ahead, never past the hard
// stop, and only when half of it has gone, so a fast stream does not set a timer
// per write. A writer that cannot take a deadline (a test's) keeps its own.
func (c *countingWriter) extendDeadline() {
	now := time.Now()
	if c.deadline.Sub(now) > WriteStall/2 {
		return
	}
	c.deadline = now.Add(WriteStall)
	if c.deadline.After(c.hardStop) {
		c.deadline = c.hardStop
	}
	_ = c.rc.SetWriteDeadline(c.deadline)
}

func (h *Handler) ServeHTTP(rw http.ResponseWriter, r *http.Request) {
	w := &countingWriter{ResponseWriter: rw}
	// Every answer, errors included, forbids sniffing: content is the tenant's.
	w.Header().Set("X-Content-Type-Options", "nosniff")
	st := &reqState{result: resultOK, origin: originWasabi}
	h.serve(w, r, st)
	// What an object's bytes cost is what the visitor received of the object:
	// the short text of an error is not an object's, whoever wrote it.
	if w.status >= http.StatusBadRequest {
		w.n = 0
	}
	if st.result == resultOK {
		switch w.status {
		case http.StatusNotModified:
			st.result = resultNotModified
		case http.StatusRequestedRangeNotSatisfiable:
			st.result = resultRangeNotSatisfiable
		case http.StatusPreconditionFailed:
			// A cached object's failed precondition is answered by ServeContent.
			st.result = resultPreconditionFailed
		}
	}
	if h.Metrics != nil {
		// No status is no answer: the visitor left before one could start.
		if w.status != 0 {
			h.Metrics.requests.WithLabelValues(string(st.result)).Inc()
		}
		if w.n > 0 {
			h.Metrics.responseBytes.WithLabelValues(string(st.origin)).Add(float64(w.n))
		}
	}
	h.Meter.Add(st.workspaceID, w.n)
}

func (h *Handler) serve(w *countingWriter, r *http.Request, st *reqState) {
	// A host that is not shaped like a bucket's costs no lookup.
	if !isBucketHost(r.Host) {
		plain(w, st, http.StatusNotFound, resultNotFound, "not found")
		return
	}
	bucket, err := h.Resolver.Lookup(r.Context(), r.Host)
	switch {
	case errors.Is(err, ErrNotFound):
		plain(w, st, http.StatusNotFound, resultNotFound, "not found")
		return
	case errors.Is(err, ErrBusy):
		unavailable(w, st, 1, "try again shortly")
		return
	case err != nil:
		log.Printf("objectgw: lookup: %v", err)
		unavailable(w, st, 5, "temporarily unavailable")
		return
	}
	st.workspaceID = bucket.WorkspaceID

	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
	default:
		methodNotAllowed(w, st)
		return
	}

	release, refusal := h.Limits.Admit(bucket.ID, bucket.WorkspaceID)
	if refusal != nil {
		w.Header().Set("Retry-After", strconv.Itoa(refusal.RetryAfterSeconds))
		plain(w, st, refusal.Status, refusal.Result, http.StatusText(refusal.Status))
		return
	}
	defer release()

	if r.Method == http.MethodOptions {
		preflight(w, r, bucket, st)
		return
	}

	// The object is whatever follows the slash; the query is ignored, so no
	// parameter of S3's (a listing, a version, a response override) is ever
	// passed on. The root, and any path that is not a valid key, is 404.
	key := strings.TrimPrefix(r.URL.Path, "/")
	wasabiKey, err := objectstorage.ObjectKey(bucket.WorkspaceID, bucket.ID, key)
	if err != nil {
		plain(w, st, http.StatusNotFound, resultNotFound, "not found")
		return
	}
	addCORS(w, r, bucket)
	h.serveObject(w, r, bucket, key, wasabiKey, st)
}

// writePlain answers with a short plain-text body, which is never cached: a
// missing object may be uploaded a moment later.
func writePlain(w http.ResponseWriter, status int, message string) {
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, message+"\n")
}

func plain(w *countingWriter, st *reqState, status int, result requestResult, message string) {
	st.result = result
	writePlain(w, status, message)
}

// unavailable answers 503 and tells the visitor when to come back.
func unavailable(w *countingWriter, st *reqState, retryAfterSeconds int, message string) {
	w.Header().Set("Retry-After", strconv.Itoa(retryAfterSeconds))
	plain(w, st, http.StatusServiceUnavailable, resultUnavailable, message)
}

func methodNotAllowed(w *countingWriter, st *reqState) {
	w.Header().Set("Allow", "GET, HEAD, OPTIONS")
	plain(w, st, http.StatusMethodNotAllowed, resultMethodNotAllowed, "method not allowed")
}

// addCORS adds the headers of the first CORS rule that admits the request's
// origin, and Vary: Origin whenever the bucket has rules, so a shared cache does
// not hand one origin's answer to another.
func addCORS(w http.ResponseWriter, r *http.Request, b Bucket) {
	if len(b.CORS) == 0 {
		return
	}
	w.Header().Add("Vary", "Origin")
	origin := r.Header.Get("Origin")
	if m, ok := objectstorage.MatchCORS(b.CORS, origin, r.Method, nil); ok {
		m.SetActual(w.Header(), origin)
	}
}

// preflight answers a CORS preflight from the bucket's rules. An OPTIONS that is
// not a preflight, and one no rule admits, is refused with no CORS header.
func preflight(w *countingWriter, r *http.Request, b Bucket, st *reqState) {
	origin := r.Header.Get("Origin")
	method := r.Header.Get("Access-Control-Request-Method")
	if origin == "" || method == "" {
		methodNotAllowed(w, st)
		return
	}
	requested := objectstorage.SplitHeaderList(r.Header.Get("Access-Control-Request-Headers"))
	hdr := w.Header()
	hdr.Add("Vary", "Origin")
	hdr.Add("Vary", "Access-Control-Request-Method")
	hdr.Add("Vary", "Access-Control-Request-Headers")
	m, ok := objectstorage.MatchCORS(b.CORS, origin, method, requested)
	if !ok {
		plain(w, st, http.StatusForbidden, resultPreflight, "this origin, method or header is not allowed by the bucket's CORS rules")
		return
	}
	m.SetPreflight(hdr, origin, requested)
	st.result = resultPreflight
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) serveObject(w *countingWriter, r *http.Request, b Bucket, key, wasabiKey string, st *reqState) {
	cacheKey := b.ID + "/" + key
	if obj, ok := h.cache.get(cacheKey); ok {
		st.origin = originCache
		h.serveCached(w, r, b, obj)
		return
	}

	w.stream()
	if conditionalRequest(r) {
		h.serveJudgedMiss(w, r, b, wasabiKey, st)
		return
	}
	forwarded := forwardHeaders(r.Header)
	resp := h.fetchObject(w, r, b, wasabiKey, st, r.Method, forwarded)
	if resp == nil {
		return
	}
	// Read to its end before it is closed, so the connection goes back to the pool.
	defer drainClose(resp)

	if cacheable(r, forwarded, resp) {
		if obj, filled, err := h.tryFill(cacheKey, resp); filled {
			if err != nil {
				if r.Context().Err() != nil {
					return // the visitor left, as above
				}
				// A body that did not read whole is not served half: the headers
				// are still unsent, so the visitor gets an error, not a truncated object.
				log.Printf("objectgw: reading %s to cache it: %v", cacheKey, err)
				plain(w, st, http.StatusBadGateway, resultError, "bad gateway")
				return
			}
			h.serveCached(w, r, b, obj)
			return
		}
	}
	h.relayAnswer(w, r, b, resp, st)
}

// conditionalRequest reports whether the visitor sent a Range or any of the
// four conditional headers: the requests a miss must judge as S3 does instead
// of relaying Wasabi's own answers to. An If-Range alone is not one, as a
// range is what it qualifies.
func conditionalRequest(r *http.Request) bool {
	for _, name := range forwardedRequestHeaders {
		if r.Header.Get(name) != "" {
			return true
		}
	}
	return false
}

// fetchObject asks the store for the object with the given method and
// forwarded headers. A nil answer means the visitor was already answered: a
// 503 for a failed fetch, or nothing when the visitor left during it.
func (h *Handler) fetchObject(w *countingWriter, r *http.Request, b Bucket, wasabiKey string, st *reqState, method string, forwarded http.Header) *http.Response {
	resp, err := h.Origin.Fetch(r.Context(), b.Region, wasabiKey, method, forwarded)
	if err != nil {
		if r.Context().Err() != nil {
			// The visitor left during the fetch: there is no one to answer.
			return nil
		}
		log.Printf("objectgw: origin: %v", err)
		unavailable(w, st, 5, "temporarily unavailable")
		return nil
	}
	return resp
}

// relayAnswer answers from one store response: its status relayed for a served
// object, and a plain line (never the store's XML) for every refusal.
func (h *Handler) relayAnswer(w *countingWriter, r *http.Request, b Bucket, resp *http.Response, st *reqState) {
	switch resp.StatusCode {
	case http.StatusOK, http.StatusPartialContent, http.StatusNotModified:
		h.relay(w, r, b, resp)
	case http.StatusPreconditionFailed:
		plain(w, st, http.StatusPreconditionFailed, resultPreconditionFailed, "precondition failed")
	case http.StatusRequestedRangeNotSatisfiable:
		if cr := resp.Header.Get("Content-Range"); cr != "" {
			w.Header().Set("Content-Range", cr)
		}
		plain(w, st, http.StatusRequestedRangeNotSatisfiable, resultRangeNotSatisfiable, "range not satisfiable")
	case http.StatusNotFound:
		plain(w, st, http.StatusNotFound, resultNotFound, "not found")
	default:
		// Anything else (the store's 403 for our own credential, a 5xx) is the
		// gateway's problem, not the visitor's, and its detail stays in the log.
		log.Printf("objectgw: origin answered %d for %s", resp.StatusCode, b.ID)
		plain(w, st, http.StatusBadGateway, resultError, "bad gateway")
	}
}

// rangeNotSatisfiable answers a past-end range for an object of size bytes,
// as a cache hit does.
func rangeNotSatisfiable(w *countingWriter, st *reqState, size int64) {
	if size >= 0 {
		w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", size))
	}
	plain(w, st, http.StatusRequestedRangeNotSatisfiable, resultRangeNotSatisfiable, "range not satisfiable")
}

// serveJudgedMiss answers a conditional or ranged request that missed the
// cache as S3 does, where Wasabi's own answers to the same headers differ
// (measured, #771/#780) and are not what a hit answers. Most such requests
// still reach Wasabi once, with their conditions in the form Wasabi answers
// as S3 does; the rest — a list of tags, or a 412 condition beside a 304 one —
// are judged here from a HEAD, and the version judged is then opened pinned
// by its ETag, as the S3 gateway opens it. If-Range is judged here either
// way, from the answered object's validators: a match keeps the range, a
// mismatch serves the whole object, and a past-end range is 416 only on a
// match, never the whole object on a stale validator spliced into a resume.
func (h *Handler) serveJudgedMiss(w *countingWriter, r *http.Request, b Bucket, wasabiKey string, st *reqState) {
	opts := objectstorage.ConditionsFromHeader(r.Header, "")
	rng := r.Header.Get("Range")
	if len(rng) > maxForwardedHeaderBytes {
		rng = ""
	}
	ifRange := r.Header.Get("If-Range")
	if send, ok := opts.StoreConditions(); ok && withinForwardBound(r.Header) {
		forwarded := conditionHeaders(send)
		if rng != "" {
			forwarded.Set("Range", rng)
		}
		h.serveNormalizedMiss(w, r, b, wasabiKey, st, forwarded, rng, ifRange)
		return
	}
	h.serveHeadJudgedMiss(w, r, b, wasabiKey, st, opts, rng, ifRange)
}

// withinForwardBound reports whether every forwardable header of the request
// is within the bound forwarded values have always had.
func withinForwardBound(h http.Header) bool {
	for _, name := range forwardedRequestHeaders {
		if len(h.Get(name)) > maxForwardedHeaderBytes {
			return false
		}
	}
	return true
}

// conditionHeaders renders conditions in the header form they are forwarded in.
func conditionHeaders(o objectstorage.GetOptions) http.Header {
	h := http.Header{}
	if o.IfMatch != "" {
		h.Set("If-Match", o.IfMatch)
	}
	if o.IfNoneMatch != "" {
		h.Set("If-None-Match", o.IfNoneMatch)
	}
	if !o.IfModifiedSince.IsZero() {
		h.Set("If-Modified-Since", o.IfModifiedSince.UTC().Format(http.TimeFormat))
	}
	if !o.IfUnmodifiedSince.IsZero() {
		h.Set("If-Unmodified-Since", o.IfUnmodifiedSince.UTC().Format(http.TimeFormat))
	}
	return h
}

func headerTime(h http.Header, name string) time.Time {
	t, err := http.ParseTime(h.Get(name))
	if err != nil {
		return time.Time{}
	}
	return t
}

// serveNormalizedMiss is the one-request form: the store judges the normalized
// conditions as S3 does, and the gateway judges only If-Range and the store's
// past-end range answer (a presigned range past the end gets the whole object
// from Wasabi, measured) against the answered object.
func (h *Handler) serveNormalizedMiss(w *countingWriter, r *http.Request, b Bucket, wasabiKey string, st *reqState, forwarded http.Header, rng, ifRange string) {
	resp := h.fetchObject(w, r, b, wasabiKey, st, r.Method, forwarded)
	if resp == nil {
		return
	}
	etag, modified := resp.Header.Get("ETag"), headerTime(resp.Header, "Last-Modified")
	if rng != "" && ifRange != "" && resp.StatusCode == http.StatusPartialContent &&
		!objectstorage.IfRangeMatches(ifRange, etag, modified) {
		drainClose(resp)
		whole := forwarded.Clone()
		whole.Del("Range")
		resp = h.fetchObject(w, r, b, wasabiKey, st, r.Method, whole)
		if resp == nil {
			return
		}
		defer drainClose(resp)
		h.relayAnswer(w, r, b, resp, st)
		return
	}
	if rng != "" && resp.StatusCode == http.StatusOK && resp.ContentLength >= 0 &&
		!objectstorage.RangeSatisfiable(rng, resp.ContentLength) {
		// Wasabi answered a range past its end with the whole object. On a
		// stale If-Range that whole object is the right answer; otherwise the
		// range is not satisfiable, as a hit answers.
		if ifRange != "" && !objectstorage.IfRangeMatches(ifRange, etag, modified) {
			defer drainClose(resp)
			h.relayAnswer(w, r, b, resp, st)
			return
		}
		size := resp.ContentLength
		drainClose(resp)
		rangeNotSatisfiable(w, st, size)
		return
	}
	if rng != "" && ifRange != "" && resp.StatusCode == http.StatusRequestedRangeNotSatisfiable {
		// A past-end range opens nothing to judge If-Range by, so a HEAD names
		// the object: a mismatch serves the whole object instead of the 416.
		cr := resp.Header.Get("Content-Range")
		drainClose(resp)
		head := h.fetchObject(w, r, b, wasabiKey, st, http.MethodHead, http.Header{})
		if head == nil {
			return
		}
		match := head.StatusCode == http.StatusOK &&
			objectstorage.IfRangeMatches(ifRange, head.Header.Get("ETag"), headerTime(head.Header, "Last-Modified"))
		notFound := head.StatusCode == http.StatusNotFound
		drainClose(head)
		switch {
		case notFound:
			plain(w, st, http.StatusNotFound, resultNotFound, "not found")
		case match:
			if cr != "" {
				w.Header().Set("Content-Range", cr)
			}
			plain(w, st, http.StatusRequestedRangeNotSatisfiable, resultRangeNotSatisfiable, "range not satisfiable")
		default:
			whole := forwarded.Clone()
			whole.Del("Range")
			resp = h.fetchObject(w, r, b, wasabiKey, st, r.Method, whole)
			if resp == nil {
				return
			}
			defer drainClose(resp)
			h.relayAnswer(w, r, b, resp, st)
		}
		return
	}
	defer drainClose(resp)
	h.relayAnswer(w, r, b, resp, st)
}

// serveHeadJudgedMiss judges the conditions here from a HEAD, then opens the
// version that was judged pinned by its ETag. An object replaced in between
// (the pinned open answers 412) is judged from the start, a few times.
func (h *Handler) serveHeadJudgedMiss(w *countingWriter, r *http.Request, b Bucket, wasabiKey string, st *reqState, opts objectstorage.GetOptions, rng, ifRange string) {
	for range 3 {
		head := h.fetchObject(w, r, b, wasabiKey, st, http.MethodHead, http.Header{})
		if head == nil {
			return
		}
		if head.StatusCode == http.StatusNotFound {
			drainClose(head)
			plain(w, st, http.StatusNotFound, resultNotFound, "not found")
			return
		}
		if head.StatusCode != http.StatusOK {
			status := head.StatusCode
			drainClose(head)
			log.Printf("objectgw: origin answered %d for %s", status, b.ID)
			plain(w, st, http.StatusBadGateway, resultError, "bad gateway")
			return
		}
		etag, modified, size := head.Header.Get("ETag"), headerTime(head.Header, "Last-Modified"), head.ContentLength
		entity := entityHeadersOf(head.Header)
		drainClose(head)
		switch opts.ConditionStatus(etag, modified) {
		case http.StatusNotModified:
			for name, values := range entity {
				w.Header()[name] = values
			}
			// A 304 promises no bytes: the HEAD's Content-Length must not ride on it.
			w.Header().Del("Content-Length")
			w.Header().Del("Content-Range")
			w.WriteHeader(http.StatusNotModified)
			return
		case http.StatusPreconditionFailed:
			plain(w, st, http.StatusPreconditionFailed, resultPreconditionFailed, "precondition failed")
			return
		}
		useRange := rng
		if ifRange != "" && rng != "" && !objectstorage.IfRangeMatches(ifRange, etag, modified) {
			useRange = ""
		}
		if useRange != "" && size >= 0 && !objectstorage.RangeSatisfiable(useRange, size) {
			rangeNotSatisfiable(w, st, size)
			return
		}
		forwarded := http.Header{}
		if etag != "" {
			forwarded.Set("If-Match", etag)
		}
		if useRange != "" {
			forwarded.Set("Range", useRange)
		}
		resp := h.fetchObject(w, r, b, wasabiKey, st, r.Method, forwarded)
		if resp == nil {
			return
		}
		if resp.StatusCode == http.StatusPreconditionFailed {
			drainClose(resp)
			continue // replaced between the HEAD and the open: judge the new one
		}
		h.relayAnswer(w, r, b, resp, st)
		drainClose(resp)
		return
	}
	log.Printf("objectgw: object for %s changed at every open", b.ID)
	plain(w, st, http.StatusBadGateway, resultError, "bad gateway")
}

// cacheable reports whether the answer is a whole small object the cache may
// hold: a plain GET (no Range, no condition) answered 200 and not over the
// per-object bound.
func cacheable(r *http.Request, forwarded http.Header, resp *http.Response) bool {
	return r.Method == http.MethodGet && len(forwarded) == 0 && resp.StatusCode == http.StatusOK &&
		resp.ContentLength >= 0 && resp.ContentLength <= CacheMaxObjectBytes
}

// tryFill reads a cacheable object whole into the cache, if one of the
// MaxBufferedFetches fill slots is free. filled is false when none was, and the
// caller streams the object instead; err is why the body did not read whole.
func (h *Handler) tryFill(cacheKey string, resp *http.Response) (obj *cachedObject, filled bool, err error) {
	select {
	case h.buffering <- struct{}{}:
		defer func() { <-h.buffering }()
	default:
		return nil, false, nil
	}
	body := make([]byte, resp.ContentLength)
	if _, err := io.ReadFull(resp.Body, body); err != nil {
		return nil, true, err
	}
	obj = &cachedObject{key: cacheKey, body: body, header: entityHeadersOf(resp.Header)}
	obj.modTime, _ = http.ParseTime(resp.Header.Get("Last-Modified"))
	h.cache.put(obj)
	return obj, true, nil
}

func entityHeadersOf(in http.Header) http.Header {
	out := http.Header{}
	for _, name := range entityHeaders {
		if v := in.Get(name); v != "" {
			out.Set(name, v)
		}
	}
	return out
}

// serveCached answers from a whole object in memory. The four conditional
// headers and If-Range are judged here as S3 does, then ServeContent serves
// the range (or the whole object) and answers HEAD, so a hit and a miss
// differ only in where the bytes came from. ServeContent's own judging is
// stricter than S3's in places Wasabi's is too — a weak or unquoted tag never
// matches it — which is why the conditions are stripped from the request it
// sees once they have passed here.
func (h *Handler) serveCached(w *countingWriter, r *http.Request, b Bucket, obj *cachedObject) {
	etag := obj.header.Get("ETag")
	if etag != "" && !obj.modTime.IsZero() && (conditionalRequest(r) || r.Header.Get("If-Range") != "") {
		switch objectstorage.ConditionsFromHeader(r.Header, "").ConditionStatus(etag, obj.modTime) {
		case http.StatusPreconditionFailed:
			writePlain(w, http.StatusPreconditionFailed, "precondition failed")
			h.Limits.Charge(b.ID, b.WorkspaceID, w.n)
			return
		case http.StatusNotModified:
			hdr := w.Header()
			for name, values := range obj.header {
				hdr[name] = values
			}
			// As ServeContent's own 304: no type or length rides on an answer
			// that carries no bytes.
			hdr.Del("Content-Length")
			hdr.Del("Content-Type")
			hdr.Del("Content-Encoding")
			hdr.Del("Content-Range")
			w.WriteHeader(http.StatusNotModified)
			h.Limits.Charge(b.ID, b.WorkspaceID, w.n)
			return
		}
		r = judgedRequest(r, etag, obj.modTime)
	}
	hdr := w.Header()
	for name, values := range obj.header {
		hdr[name] = values
	}
	if hdr.Get("Content-Type") == "" {
		// Without one, ServeContent would sniff the body.
		hdr.Set("Content-Type", "application/octet-stream")
	}
	http.ServeContent(preconditionWriter{w, obj.header}, r, "", obj.modTime, bytes.NewReader(obj.body))
	h.Limits.Charge(b.ID, b.WorkspaceID, w.n)
}

// judgedRequest is r with the conditions already judged seen removed, and
// with Range removed when If-Range does not name the object: ServeContent
// then serves exactly what the judging decided.
func judgedRequest(r *http.Request, etag string, modTime time.Time) *http.Request {
	clone := r.Clone(r.Context())
	clone.Header = r.Header.Clone()
	for _, name := range []string{"If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since"} {
		clone.Header.Del(name)
	}
	if ifRange := r.Header.Get("If-Range"); ifRange != "" {
		clone.Header.Del("If-Range")
		if r.Header.Get("Range") != "" && !objectstorage.IfRangeMatches(ifRange, etag, modTime) {
			clone.Header.Del("Range")
		}
	}
	return clone
}

// preconditionWriter makes the answer ServeContent gives to a failed If-Match
// or If-Unmodified-Since the answer the uncached path gives: a plain line that
// is never cached, none of the object's own headers. ServeContent writes that
// status with no body, so the headers copied from the object (its stored
// Cache-Control, ETag and Last-Modified, and Wasabi's Content-Length, which
// promised bytes that never came and reset the visitor's HTTP/2 stream) must
// not ride on it.
type preconditionWriter struct {
	*countingWriter
	entity http.Header
}

func (p preconditionWriter) WriteHeader(code int) {
	if code != http.StatusPreconditionFailed {
		p.countingWriter.WriteHeader(code)
		return
	}
	for name := range p.entity {
		p.Header().Del(name)
	}
	writePlain(p.countingWriter, code, "precondition failed")
}

// writerOnly and readerOnly hide the ReaderFrom and WriterTo shortcuts of what
// they wrap, so io.CopyBuffer uses the pooled buffer.
type (
	writerOnly struct{ io.Writer }
	readerOnly struct{ io.Reader }
)

// relay streams Wasabi's answer to the visitor unchanged: its status, the entity
// headers and the body.
func (h *Handler) relay(w *countingWriter, r *http.Request, b Bucket, resp *http.Response) {
	hdr := w.Header()
	for name, values := range entityHeadersOf(resp.Header) {
		hdr[name] = values
	}
	sendsBody := r.Method == http.MethodGet && resp.StatusCode != http.StatusNotModified
	if sendsBody && resp.ContentLength > 0 {
		// Charged as it starts: the bucket owes these bytes whether or not the
		// reader stays to the end.
		h.Limits.Charge(b.ID, b.WorkspaceID, resp.ContentLength)
	}
	w.WriteHeader(resp.StatusCode)
	if !sendsBody {
		return
	}
	buf := copyBufs.Get().(*[]byte)
	defer copyBufs.Put(buf)
	if _, err := io.CopyBuffer(writerOnly{w}, readerOnly{resp.Body}, *buf); err != nil && r.Context().Err() == nil {
		log.Printf("objectgw: relaying %s: %v", b.ID, err)
	}
}
