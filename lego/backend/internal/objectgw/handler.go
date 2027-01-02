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
			// A cached object's failed precondition.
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
	resp := h.fetchObject(w, r, b, wasabiKey, st, r.Method, objectstorage.GetOptions{})
	if resp == nil {
		return
	}
	// Read to its end before it is closed, so the connection goes back to the pool.
	defer drainClose(resp)

	if r.Method == http.MethodGet && cacheable(resp) {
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

// conditionalRequest reports whether the visitor sent a Range or any of the four
// conditional headers. An If-Range alone is not one, as a range is what it qualifies.
func conditionalRequest(r *http.Request) bool {
	for _, name := range []string{"Range", "If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since"} {
		if r.Header.Get(name) != "" {
			return true
		}
	}
	return false
}

// fetchObject asks the store for the object with the given method, range and
// conditions. A nil answer means the visitor was already answered: a 503 for a
// failed fetch, or nothing when the visitor left during it.
func (h *Handler) fetchObject(w *countingWriter, r *http.Request, b Bucket, wasabiKey string, st *reqState, method string, opts objectstorage.GetOptions) *http.Response {
	resp, err := h.Origin.Fetch(r.Context(), b.Region, wasabiKey, method, storeHeaders(opts))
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
	case http.StatusOK, http.StatusPartialContent:
		h.relay(w, r, b, resp)
	case http.StatusNotModified:
		notModified(w, entityHeadersOf(resp.Header))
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

// rangeNotSatisfiable answers a range past the end of an object of size bytes.
func rangeNotSatisfiable(w *countingWriter, size int64) {
	w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", size))
	writePlain(w, http.StatusRequestedRangeNotSatisfiable, "range not satisfiable")
}

// notModified answers 304 with the object's headers, without the ones that describe
// a body it does not carry.
func notModified(w *countingWriter, entity http.Header) {
	hdr := w.Header()
	for name, values := range entity {
		hdr[name] = values
	}
	for _, name := range []string{"Content-Length", "Content-Type", "Content-Encoding", "Content-Range"} {
		hdr.Del(name)
	}
	w.WriteHeader(http.StatusNotModified)
}

// staleIfRange reports whether the visitor's If-Range names another object than the one
// with these headers, so that the whole object is the answer and not a range of it.
func staleIfRange(r *http.Request, entity http.Header) bool {
	v := r.Header.Get("If-Range")
	return v != "" && !objectstorage.IfRangeMatches(v, entity.Get("ETag"), lastModified(entity))
}

// lastModified is the object's Last-Modified, or the zero time when it names none.
func lastModified(entity http.Header) time.Time {
	t, _ := http.ParseTime(entity.Get("Last-Modified"))
	return t
}

// DroppedAnswerBytes is what an answer the visitor does not get is charged at most.
// Wasabi goes on sending until the close reaches it: a public S3 object read over a
// 70 ms round trip had sent 25 KB with its headers and 75 KB one round trip later
// (measured 2027-01-01).
const DroppedAnswerBytes = 128 << 10

// dropAnswer closes an answer whose body is not the visitor's, and charges what of it
// left Wasabi all the same: no other charge covers those bytes.
func (h *Handler) dropAnswer(r *http.Request, b Bucket, resp *http.Response) {
	if r.Method == http.MethodGet {
		h.Limits.Charge(b.ID, b.WorkspaceID, min(resp.ContentLength, DroppedAnswerBytes))
	}
	drainClose(resp)
}

// serveJudgedMiss answers a conditional or ranged request that missed the cache as S3
// does and as a hit does, where Wasabi's own answers differ (#771, #780). Almost every one
// is one request to the store, with its conditions in the form Wasabi answers as S3 does.
// What is left to judge here is what Wasabi ignores, by the object it answered with: an
// If-Range, and a range past the end, which a presigned read answers with the whole object.
func (h *Handler) serveJudgedMiss(w *countingWriter, r *http.Request, b Bucket, wasabiKey string, st *reqState) {
	opts := objectstorage.ConditionsFromHeader(r.Header, "")
	opts.Range = objectstorage.SingleRange(r.Header.Get("Range"))
	send, ok := opts.StoreConditions()
	if !ok || len(send.IfMatch) > maxForwardedHeaderBytes || len(send.IfNoneMatch) > maxForwardedHeaderBytes {
		h.serveHeadJudgedMiss(w, r, b, wasabiKey, st, opts)
		return
	}
	resp := h.fetchObject(w, r, b, wasabiKey, st, r.Method, send)
	if resp == nil {
		return
	}
	size, whole := resp.ContentLength, false
	switch {
	case send.Range == "":
	case resp.StatusCode == http.StatusPartialContent:
		whole = staleIfRange(r, resp.Header)
	case resp.StatusCode == http.StatusOK && size >= 0 && !objectstorage.RangeSatisfiable(send.Range, size) && !staleIfRange(r, resp.Header):
		h.dropAnswer(r, b, resp)
		rangeNotSatisfiable(w, size)
		return
	case resp.StatusCode == http.StatusRequestedRangeNotSatisfiable && r.Header.Get("If-Range") != "":
		// Not Wasabi's answer today. It names no object to judge the If-Range by.
		head := h.fetchObject(w, r, b, wasabiKey, st, http.MethodHead, objectstorage.GetOptions{})
		if head == nil {
			drainClose(resp)
			return
		}
		drainClose(head)
		whole = head.StatusCode == http.StatusOK && staleIfRange(r, head.Header)
	}
	if whole {
		h.dropAnswer(r, b, resp)
		send.Range = ""
		if resp = h.fetchObject(w, r, b, wasabiKey, st, r.Method, send); resp == nil {
			return
		}
	}
	defer drainClose(resp)
	h.relayAnswer(w, r, b, resp, st)
}

// serveHeadJudgedMiss judges conditions Wasabi has no form for (a list of tags, or a 412
// condition beside a 304 one) by a HEAD, then opens the version that was judged, pinned by
// its ETag, as the S3 gateway does (objectstorage's getJudged). An object replaced in
// between is judged from the start.
func (h *Handler) serveHeadJudgedMiss(w *countingWriter, r *http.Request, b Bucket, wasabiKey string, st *reqState, opts objectstorage.GetOptions) {
	for range 3 {
		head := h.fetchObject(w, r, b, wasabiKey, st, http.MethodHead, objectstorage.GetOptions{})
		if head == nil {
			return
		}
		drainClose(head)
		if head.StatusCode != http.StatusOK {
			h.relayAnswer(w, r, b, head, st)
			return
		}
		etag, size := head.Header.Get("ETag"), head.ContentLength
		switch opts.ConditionStatus(etag, lastModified(head.Header)) {
		case http.StatusNotModified:
			notModified(w, entityHeadersOf(head.Header))
			return
		case http.StatusPreconditionFailed:
			plain(w, st, http.StatusPreconditionFailed, resultPreconditionFailed, "precondition failed")
			return
		}
		judged := objectstorage.GetOptions{Range: opts.Range, IfMatch: etag}
		if staleIfRange(r, head.Header) {
			judged.Range = ""
		}
		if judged.Range != "" && size >= 0 && !objectstorage.RangeSatisfiable(judged.Range, size) {
			rangeNotSatisfiable(w, size)
			return
		}
		if r.Method == http.MethodHead && judged.Range == "" {
			h.relayAnswer(w, r, b, head, st)
			return
		}
		resp := h.fetchObject(w, r, b, wasabiKey, st, r.Method, judged)
		if resp == nil {
			return
		}
		if resp.StatusCode == http.StatusPreconditionFailed {
			drainClose(resp)
			continue
		}
		defer drainClose(resp)
		h.relayAnswer(w, r, b, resp, st)
		return
	}
	unavailable(w, st, 1, "the object is changing, try again shortly")
}

// cacheable reports whether the answer to a plain GET (no Range, no condition: those
// take serveJudgedMiss, which caches nothing) is a whole small object the cache may hold.
func cacheable(resp *http.Response) bool {
	return resp.StatusCode == http.StatusOK && resp.ContentLength >= 0 && resp.ContentLength <= CacheMaxObjectBytes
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
	obj = &cachedObject{key: cacheKey, body: body, header: entityHeadersOf(resp.Header), modTime: lastModified(resp.Header)}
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

// serveCached answers from a whole object in memory. The conditions, If-Range and the
// range are judged as for a miss, so the two differ only in where the bytes come from;
// ServeContent, which judges weak tags, unquoted ones and several ranges its own way,
// is left to write the object or the one range of it.
func (h *Handler) serveCached(w *countingWriter, r *http.Request, b Bucket, obj *cachedObject) {
	defer func() { h.Limits.Charge(b.ID, b.WorkspaceID, w.n) }()
	if etag := obj.header.Get("ETag"); etag != "" && !obj.modTime.IsZero() {
		switch objectstorage.ConditionsFromHeader(r.Header, "").ConditionStatus(etag, obj.modTime) {
		case http.StatusPreconditionFailed:
			writePlain(w, http.StatusPreconditionFailed, "precondition failed")
			return
		case http.StatusNotModified:
			notModified(w, obj.header)
			return
		}
	}
	judged := r.WithContext(r.Context())
	judged.Header = http.Header{}
	if rng := objectstorage.SingleRange(r.Header.Get("Range")); rng != "" && !staleIfRange(r, obj.header) {
		size := int64(len(obj.body))
		if !objectstorage.RangeSatisfiable(rng, size) {
			rangeNotSatisfiable(w, size)
			return
		}
		if size > 0 { // ServeContent calls the last bytes of an empty object a 206
			judged.Header.Set("Range", rng)
		}
	}
	hdr := w.Header()
	for name, values := range obj.header {
		hdr[name] = values
	}
	if hdr.Get("Content-Type") == "" {
		// Without one, ServeContent would sniff the body.
		hdr.Set("Content-Type", "application/octet-stream")
	}
	http.ServeContent(w, judged, "", obj.modTime, bytes.NewReader(obj.body))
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
	sendsBody := r.Method == http.MethodGet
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
