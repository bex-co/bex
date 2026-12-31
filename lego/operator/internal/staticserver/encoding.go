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
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/http/httpguts"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
	"github.com/bex-co/bex/lego/operator/internal/edgetypes"
	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// Automatic Brotli (w8/m79, Render's documented static-site behavior) and gzip
// (w8/m132, what Render's live static sites also serve to a client that
// accepts gzip but not br): an eligible text-like object is served br-encoded
// to a visitor that accepts br, else gzip-encoded to one that accepts gzip.
// As on Render (w8/359), br has no size floor and neither coding a savings
// test. The encoded variant is computed once per immutable object key and
// cached beside the identity object under the same shared byte budget, so the
// CPU cost is paid per published object, not per request. Everything here
// degrades to the identity representation — never to an error — when a bound
// is reached.
const (
	// brotliQuality trades ratio for encode speed. 5 is the usual on-the-fly
	// sweet spot (most of quality 11's ratio at a fraction of the CPU).
	// Changing it, the window or the library re-encodes br bodies under their
	// unchanged strong ETag (w8/361), which only a resumed br range notices.
	brotliQuality = 5
	// brotliWindowBits is the encoder's LZ window (1 MiB). The library default
	// (4 MiB) roughly triples encoder memory for little gain on web assets.
	brotliWindowBits = 20
	// minGzipBytes is the smallest body served gzip. Render's static sites
	// gzip a 67-byte robots.txt (into 78 bytes) but send a 27-byte JSON file
	// identity (captured 2026-11-20, w8/359), matching the 48-byte gzip floor
	// of the Cloudflare edge in front of them. br has no floor: Render sends a
	// 10-byte body as 14 br bytes.
	minGzipBytes = 48
	// minEdgeEncodedBytes is the smallest edge-compressed file sent encoded:
	// Cloudflare passes a body of under 50 bytes on as it came, to a br client
	// and a gzip one alike (w8-routine/568). Render's static sites send a
	// 10-byte Markdown file so and a 66-byte one encoded (captured 2026-12-30,
	// w8-routine/586).
	minEdgeEncodedBytes = 50
	// maxBrotliBytes bounds the input of one encode so a single request cannot
	// pin a core (or its share of the live-body budget) for long. A larger
	// eligible object is never encoded here: its publish stored its variants
	// (variants.go, w6/m744), and without one it is served identity.
	maxBrotliBytes = 8 << 20 // 8 MiB
	// maxRangedBrotliBytes is the largest br body a Range addresses. Render's
	// edge sends a 206 of br bodies up to 2,641 bytes and the whole br body
	// from 4,573 bytes up (captured 2026-11-21 on seven sites, w8/362). It
	// names the length of those up to 4,084 bytes and of none from 4,146 up
	// (775 files of 194 sites, captured 2026-12-30, w8-routine/583).
	maxRangedBrotliBytes = 4 << 10
	// defaultMaxConcurrentEncodes bounds encode CPU on the shared server (two
	// cores, config/staticserver/deployment.yaml), and defaultMaxSiteEncodes
	// keeps one site from holding every slot. A request that finds no slot
	// waits for one as briefly as a fetch waits for its own (admitEncode),
	// then is served identity.
	defaultMaxConcurrentEncodes = 4
	defaultMaxSiteEncodes       = 2
	// gzipLevel is the usual on-the-fly speed/ratio balance (stdlib default 6).
	gzipLevel = 6
	// brotliEncoderStateBytes is the encoder's ring buffer + hash tables at
	// brotliQuality/brotliWindowBits, with headroom over the ~14 MiB measured
	// for an 8 MiB input (TestBrotliEncoderStateBound).
	brotliEncoderStateBytes = 24 << 20 // 24 MiB
)

// encodedBound caps one encode's output for n input bytes. It sits well above
// either encoder's worst-case expansion (Brotli adds a few bytes per 16 KiB,
// gzip 5 per stored block plus an 18-byte frame), so it only stops an encode
// that has gone wrong.
func encodedBound(n int) int { return n + n/64 + 64 }

// encodeLease is the live-body budget one encode of n input bytes holds: the
// output buffer and its exact-size copy (each at most encodedBound(n)) plus
// encoder state. Leasing it from the live-body budget means encoding adds no
// memory ceiling of its own.
func encodeLease(n int) int64 { return 2*int64(encodedBound(n)) + brotliEncoderStateBytes }

// Content codings a static object can be served in, in server preference order.
const (
	codingBrotli = "br"
	codingGzip   = "gzip"
)

// errEncodeBusy reports that no encode slot or live-body capacity was free; the
// caller serves identity and does not cache the outcome.
var errEncodeBusy = errors.New("staticserver: brotli encode capacity reached")

// variantKey names the cached variant of key in coding. The leading NUL can
// never begin a key built by Site.keyFor, so no request path can name (and be
// served) a variant's bytes as if they were an identity object.
func variantKey(coding, key string) string { return "\x00" + coding + "\x00" + key }

// compression is where Render compresses a media type, which decides its tag
// strength, its ranges and its Vary (captured 2026-11-21, w8/361, w8/362,
// w8/363).
type compression int

const (
	// uncompressed: one representation, one strong tag, ranges in every coding
	// (PNG, woff, woff2, PDF, CSV).
	uncompressed compression = iota
	// originCompressed: Render's origin encodes it, and its edge decodes br for
	// other clients. The tag is strong on br only (encodeBody).
	originCompressed
	// edgeCompressed: Render's origin serves it identity and the Cloudflare
	// edge in front encodes it for a br or gzip client (icons, Markdown). The
	// tag is weak on those bodies only, and a Range gets the identity bytes
	// (encodeBody).
	edgeCompressed
)

// encodingCandidate reports how the response being prepared in hdr can be
// encoded: by its media type's compression, whatever its size (w6/m744), with
// no authored Content-Encoding (a precompressed asset is served exactly as
// published, w4/204) and no Cache-Control: no-transform.
func encodingCandidate(hdr http.Header) compression {
	if transformForbidden(hdr) {
		return uncompressed
	}
	return compressionOf(hdr.Get("Content-Type"))
}

// transformForbidden reports whether the site's headers have the file sent
// exactly as published: an authored Content-Encoding, or no-transform.
func transformForbidden(hdr http.Header) bool {
	_, authored := hdr["Content-Encoding"]
	return authored || httpguts.HeaderValuesContainsToken(hdr.Values("Cache-Control"), "no-transform")
}

// compressionOf is where Render compresses a media type, the one the file is
// sent under, a header rule's included. Read on Render's static sites, 668
// files of 250 of them on 2026-12-30 (w8-routine/586, ADR029 § Edge-compressed
// types), after w8/361 and w8/363. Its origin compresses a short list, and
// Cloudflare those of the other types that are on its own. A type on neither
// list goes out as it is, text or not: text/csv, text/vtt, text/calendar,
// text/x-python, application/linkset+json, and the +xml types of a .kml and an
// .rdf (w8-routine/588).
func compressionOf(contentType string) compression {
	mediaType, _, _ := strings.Cut(contentType, ";")
	mediaType = strings.TrimSpace(mediaType)
	lower := strings.ToLower(mediaType)
	switch lower {
	case "text/html", "text/css", "text/javascript", "text/plain",
		"application/javascript", "application/json", "application/xml", "application/wasm",
		"image/svg+xml", "font/ttf", "application/vnd.ms-fontobject",
		// No Render static site was found sending these.
		"font/otf", "application/x-javascript", "application/ecmascript", "text/xml", "image/bmp",
		"application/rss+xml", "application/x-font-ttf", "application/x-font-otf":
		return originCompressed
	}
	// text/markdown is on Render's proxy's list as well as Cloudflare's, but
	// not on its static sites' origin's.
	if mediaType == "text/markdown" || slices.Contains(edgetypes.CloudflareAlone, mediaType) {
		return edgeCompressed
	}
	return uncompressed
}

// negotiateCoding picks the content coding for the request's Accept-Encoding
// (RFC 9110 §12.5.3): br or gzip, whichever the client weights higher, br at
// equal weight; "" for identity. A "*" entry names no coding, as Render's edge
// reads it: a client that names neither br nor gzip gets the identity body,
// whatever it says of any coding (captured 2026-12-29 on vue and hugo
// .onrender.com, w8-routine/557). An unparseable weight counts as zero, so a
// malformed offer gets the always-acceptable identity representation.
func negotiateCoding(header http.Header) string {
	brQ, gzipQ := codingWeights(header)
	switch {
	case brQ > 0 && brQ >= gzipQ:
		return codingBrotli
	case gzipQ > 0:
		return codingGzip
	}
	return ""
}

// codingWeights reads the weights the request's Accept-Encoding gives br and
// gzip, zero for one it does not name.
func codingWeights(header http.Header) (brQ, gzipQ float64) {
	for _, line := range header.Values("Accept-Encoding") {
		for member := range strings.SplitSeq(line, ",") {
			coding, params, _ := strings.Cut(member, ";")
			switch strings.ToLower(strings.TrimSpace(coding)) {
			case codingBrotli:
				brQ = qvalue(params)
			case codingGzip, "x-gzip":
				gzipQ = qvalue(params)
			}
		}
	}
	return brQ, gzipQ
}

// qvalue extracts the weight from an Accept-Encoding member's parameters:
// 1 when absent, 0 when malformed or out of range.
func qvalue(params string) float64 {
	for param := range strings.SplitSeq(params, ";") {
		name, value, _ := strings.Cut(param, "=")
		if !strings.EqualFold(strings.TrimSpace(name), "q") {
			continue
		}
		q, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
		if err != nil || !(q >= 0 && q <= 1) {
			return 0
		}
		return q
	}
	return 1
}

// varyAcceptEncoding records that the file response being prepared in hdr
// depends on Accept-Encoding: merged into any authored Vary (a "*" already
// covers it), as Render sends it on every file it serves (w8/359), then, on a
// file of a type Render's origin compresses, a second line of the
// compression's own after the file's, never folded into it. Render's
// stylesheets, scripts, pages and 404.html page read vary: Accept-Encoding
// twice, side by side, in every coding and on their 304s, and its icons and
// images once (captured 2026-12-27 and 2026-12-28 on vue, hugo and
// create-react-app .onrender.com, w8-routine/546).
func varyAcceptEncoding(hdr http.Header) {
	if !coversAcceptEncoding(hdr.Values("Vary")) {
		hdr.Add("Vary", "Accept-Encoding")
	}
	if encodingCandidate(hdr) == originCompressed {
		hdr.Add("Vary", "Accept-Encoding")
	}
}

// coversAcceptEncoding reports whether Vary lines name Accept-Encoding or "*",
// which covers it.
func coversAcceptEncoding(vary []string) bool {
	return httpguts.HeaderValuesContainsToken(vary, "Accept-Encoding") || httpguts.HeaderValuesContainsToken(vary, "*")
}

// weakenETag marks a strong ETag, generated or authored, weak.
func weakenETag(hdr http.Header) {
	if tag := hdr.Get("Etag"); strings.HasPrefix(tag, `"`) {
		hdr.Set("Etag", "W/"+tag)
	}
}

// encodeBody picks the body a file response sends for obj, whose headers so
// far are in hdr: br for a client that prefers it, at any size; gzip, when
// gzipOK, from minGzipBytes up; else identity. Anything short of a ready
// variant within budget is identity. out holds the chosen bytes, or opens
// them from the store when they stream (out.Open, stream.go). release returns
// the encoded body's live-body lease once the response is written.
//
// A compressed file's strong tag names one of its bodies and its other bodies
// send the weak form, as Render's edge sends them. So one strong validator
// never describes two byte sequences (RFC 9110 §8.8.1), and If-None-Match, a
// weak comparison, matches either form on any coding. An uncompressed file
// has one representation and keeps its tag.
//
//   - An origin-compressed file's strong tag belongs to its br body, and its
//     identity and gzip bodies send the weak form, as Render's edge sends them
//     (captured 2026-11-21 on three sites, w8/361). A Range addresses only a
//     br body of at most maxRangedBrotliBytes (seven sites, w8/362): the
//     identity and gzip bodies and a larger br body answer it with the whole
//     body.
//   - An edge-compressed file's strong tag belongs to its identity body, and
//     its br and gzip bodies send the weak form (six sites, w8/363). A
//     request with a Range gets the identity bytes in every coding, as does a
//     client that sent no Accept-Encoding (noAcceptEncodingHeader), and every
//     client of a file under minEdgeEncodedBytes.
//
// rangeRead reports whether the request names a Range Render's edge reads:
// present and parsed (edgeRanges ok), whatever it selects. A satisfiable set
// gets the identity bytes and an unsatisfiable one Render's 416, both under
// the ranged framing; an ignored header (bad unit, space in a spec,
// overlapping or unordered ranges, past the spec cap) must not change the
// encoding — the edge answers it as the plain GET (w6/215).
func rangeRead(r *http.Request, size int64) bool {
	raw := r.Header.Get("Range")
	if raw == "" {
		return false
	}
	_, ok := byterange.Parse(raw, size)
	return ok
}

// ifRangeAllows reports whether r's If-Range, if any, lets its Range apply:
// a single value matching the response's strong tag or Last-Modified, as the
// edgecache sibling reads it.
func ifRangeAllows(r *http.Request, etag, lastModified string) bool {
	vals := r.Header.Values("If-Range")
	return len(vals) == 0 || len(vals) == 1 && byterange.IfRangeMatches(vals[0], etag, lastModified)
}

// ranged reports whether a Range addresses out.
func (h *Handler) encodeBody(r *http.Request, hdr http.Header, site Site, servedPath string, obj Object, gzipOK bool) (out Object, ranged bool, release func()) {
	class := encodingCandidate(hdr)
	if class == uncompressed ||
		class == edgeCompressed && (obj.size() < minEdgeEncodedBytes || rangeRead(r, obj.size()) || r.Header.Get(noAcceptEncodingHeader) != "") {
		return obj, true, func() {}
	}
	out, coding, release := h.negotiatedBody(r, site, servedPath, obj, gzipOK)
	if coding != "" {
		hdr.Set("Content-Encoding", coding)
	}
	if class == edgeCompressed {
		if coding != "" {
			weakenETag(hdr)
		}
		return out, coding == "", release
	}
	if coding != codingBrotli {
		weakenETag(hdr)
	}
	return out, coding == codingBrotli && out.size() <= maxRangedBrotliBytes, release
}

// sentCoding is the coding this server encoded the body of a file of class
// in, as hdr names it once encodeBody has run: "" for identity, and for an
// uncompressed file, whose Content-Encoding, if any, the site published.
func sentCoding(hdr http.Header, class compression) string {
	if class == uncompressed {
		return ""
	}
	return hdr.Get("Content-Encoding")
}

// noAcceptEncodingHeader marks a request whose client sent no
// Accept-Encoding. The edge plugin's staticSite instance sets it on every
// static site's route (deploy/gitops/charts/traefik-plugins/clientipheaders,
// w8/363): Traefik's forwarder asks for gzip on such a request and decodes the
// answer itself, so the server would otherwise take that client for a gzip
// one. A forged marker only gets its sender the identity body.
const noAcceptEncodingHeader = "X-Bex-No-Accept-Encoding"

// negotiatedBody is encodeBody's choice of body for a candidate: its variant
// in the coding the request negotiates, or obj and "" for identity. A body of
// at most maxBrotliBytes is encoded here once and cached (encodedVariant); a
// larger one's variant is the one its publish stored (storedVariant), so no
// request encodes it.
func (h *Handler) negotiatedBody(r *http.Request, site Site, servedPath string, obj Object, gzipOK bool) (out Object, coding string, release func()) {
	release = func() {}
	coding = negotiateCoding(r.Header)
	if coding == "" || coding == codingGzip && (!gzipOK || obj.size() < minGzipBytes) {
		return obj, "", release
	}
	var enc Object
	var ok bool
	if obj.Open == nil && obj.size() <= maxBrotliBytes {
		enc, ok = h.encodedVariant(r.Context(), coding, site.AppID, site.cacheKey(servedPath), obj)
	} else {
		enc, ok = h.storedVariant(r.Context(), site, servedPath, coding)
	}
	if ok {
		release, ok = h.leaseVariant(r, enc)
	}
	if !ok {
		return obj, "", release
	}
	return enc, coding, release
}

// leaseVariant leases a variant's bytes for r's response on top of the
// identity lease (the identity body stays referenced). HEAD writes none, and a
// filed one is copied from its file; a streamed one holds a stream slot while
// it is copied, as a streamed identity body does (stream.go). ok=false means
// there is no room: the published file is served rather than the request shed.
func (h *Handler) leaseVariant(r *http.Request, variant Object) (release func(), ok bool) {
	lease := int64(len(variant.Body))
	if variant.Open != nil || r.Method == http.MethodHead {
		lease = 0
	}
	if !h.liveBodies.TryAcquire(lease) {
		h.metrics.encodeFellBack(fallbackBodyLeaseBusy)
		return func() {}, false
	}
	return func() { h.liveBodies.Release(lease) }, true
}

// storedVariant is the coding variant, or an image's form, of the file served
// from servedPath that the site's publish stored (variants.go), read through
// the cache, the fetch gate and the singleflight like the file itself: its
// bytes up to maxOriginObjectBytes, an opener above. ok=false means serve
// identity: the publish stored none (a revision published before w6/m744, or a
// file past the publish's bounds), or the fetch was shed or failed. Only a
// confirmed miss is cached.
func (h *Handler) storedVariant(ctx context.Context, site Site, servedPath, coding string) (variant Object, ok bool) {
	variant, err := h.getKey(ctx, site, staticmanifest.Name(coding, servedPath), site.variantKeyFor(coding, servedPath), nil)
	return variant, err == nil
}

// encodedVariant returns the coding encoding of identity, the body stored
// under key, computing it at most once per key and coding: concurrent requests
// collapse onto one encode (singleflight) and the result — including a failed
// encode, so it is not re-tried every request — is cached against the site's
// budget. A filed identity body is encoded as it is read from its file, and a
// filed variant comes back open, for this request. ok=false means serve
// identity.
func (h *Handler) encodedVariant(ctx context.Context, coding, appID, key string, identity Object) (variant Object, ok bool) {
	vkey := variantKey(coding, key)
	variant, _, err := h.cachedOrShared(ctx, vkey, func(recheck bool) (Object, error) {
		v, err, _ := h.group.Do(vkey, func() (any, error) {
			if recheck && h.cache.has(vkey) {
				return Object{}, errCachedMeanwhile
			}
			return h.encodeVariant(ctx, coding, appID, vkey, identity)
		})
		return v.(Object), err
	})
	return variant, err == nil && !variant.negative
}

// encodeVariant is encodedVariant's encode of identity into the variant it
// caches under vkey.
func (h *Handler) encodeVariant(ctx context.Context, coding, appID, vkey string, identity Object) (Object, error) {
	release, admitted := h.admitEncode(ctx, appID)
	if !admitted {
		h.metrics.encodeFellBack(fallbackSlotBusy)
		return Object{}, errEncodeBusy
	}
	defer release()
	lease := encodeLease(int(identity.size()))
	if !h.liveBodies.TryAcquire(lease) {
		h.metrics.encodeFellBack(fallbackEncodeLeaseBusy)
		return Object{}, errEncodeBusy
	}
	defer h.liveBodies.Release(lease)
	start := time.Now()
	src := identity.reader()
	enc, encoded := encodeFrom(coding, src, identity.size())
	if readFailed(src) {
		// The file failed, not the encoder: nothing is cached, and this
		// request is served identity, from its own read of the file.
		h.metrics.encodeFellBack(fallbackEncodeError)
		return Object{}, errCacheRead
	}
	if encoded {
		h.metrics.encoded(coding, time.Since(start))
	} else {
		h.metrics.encodeFellBack(fallbackEncodeError)
	}
	variant := Object{Body: enc, negative: !encoded}
	h.cache.put(appID, vkey, variant)
	return variant, nil
}

// admitEncode takes one of appID's encode slots, and when every slot it may
// take is busy waits briefly for one to free (encodeWaits, as a fetch waits
// in admission.go): a cold page asks for its files together, and a file
// served identity stays identity in the visitor's cache until it changes,
// since its weak tag matches on every revalidation. A waiter holds no slot.
// ok=false means none freed in time, or the request ended.
func (h *Handler) admitEncode(ctx context.Context, appID string) (release func(), ok bool) {
	try := func() (func(), shedReason) {
		if !h.encodes.acquire(appID) {
			return nil, ""
		}
		return func() {
			h.encodes.release(appID)
			h.encodeWaits.notify()
		}, ""
	}
	if release, _ = try(); release == nil {
		release, _ = h.encodeWaits.await(ctx, clientFrom(ctx), "", try)
	}
	return release, release != nil
}

// encode compresses src in coding whatever the result's size: Render serves
// br even where it is larger than identity (a 27-byte JSON file as 29 br
// bytes) and gzips a 67-byte robots.txt into 78 bytes (w8/359). ok=false (and
// no bytes) means the encode failed or outgrew encodedBound.
func encode(coding string, src []byte) (encoded []byte, ok bool) {
	return encodeFrom(coding, bytes.NewReader(src), int64(len(src)))
}

// encodeFrom is encode of the n bytes src reads.
func encodeFrom(coding string, src io.Reader, n int64) (encoded []byte, ok bool) {
	out := &cappedBuffer{buf: make([]byte, 0, encodedBound(int(n)))}
	if err := EncodeVariant(out, src, coding); err != nil {
		return nil, false
	}
	// Copy to an exact-size slice: the cache charges capacity, and the
	// worst-case buffer would otherwise stay allocated behind a small result.
	return append([]byte(nil), out.buf...), true
}

// errBufferFull aborts an encode whose output outgrew encodedBound.
var errBufferFull = errors.New("staticserver: encoded output past its bound")

// cappedBuffer is an io.Writer that refuses to grow past its initial capacity.
type cappedBuffer struct{ buf []byte }

func (b *cappedBuffer) Write(p []byte) (int, error) {
	if len(b.buf)+len(p) > cap(b.buf) {
		return 0, errBufferFull
	}
	b.buf = append(b.buf, p...)
	return len(p), nil
}

// fileResponseWriter finishes the file response http.ServeContent writes for
// the size-byte body encodeBody chose.
//   - A 200 sends the exact length on a body a Range addresses (ranged), and
//     no Content-Length on any other, GET and HEAD alike, as Render's edge
//     frames them (captured 2026-12-02 on two sites, w6/214): a compressible
//     file's identity and gzip bodies and its br body over
//     maxRangedBrotliBytes go unframed, and an icon's br and gzip bodies too.
//     ServeContent sets the length on an identity body only (it assumes a
//     compressing wrapper behind Content-Encoding), so it is set or dropped
//     here, and serveObject flushes an unframed body (flushUnframed).
//   - A status other than 200/206 carries no encoded body, so the coding is
//     dropped (416 already strips it). A 304 never reaches it: serveObject
//     answers a matching If-None-Match first (writeNotModified).
//   - A 416 is the file's headers with an empty body, as Render answers a
//     range past the end, buffered or streamed, on a file or a small br body
//     (captured 2026-12-02 on two sites, w6/213): Content-Length 0, no
//     Content-Type, Content-Range and the file's Cache-Control, ETag and
//     Last-Modified. ServeContent answers through http.Error, which strips
//     those three and sends its error text as text/plain, so they come back
//     from what the response held before (cacheControl, etag, lastModified;
//     a body a Range addresses was never weakened) and the text is dropped.
//   - Accept-Ranges, which ServeContent sets on every 200 and 206, goes only
//     on a 200 whose body a Range addresses (ranged), as on Render's edge:
//     none on the other 200s (w8/362) and none on a 206 (captured 2026-11-21
//     on an icon, PNG, woff, PDF, JSON, XML and text, w8/363).
type fileResponseWriter struct {
	http.ResponseWriter
	size         int64
	etag         string
	lastModified string
	cacheControl []string
	ranged       bool
	// bodyless drops what ServeContent writes after a 416's header.
	bodyless bool
	// unframed records a 200 sent without Content-Length.
	unframed bool
	// refuseEmpty answers ServeContent's 200 for a live Range on an empty
	// body with the edge's empty 416 (serveObject).
	refuseEmpty bool
	// r and file are the request and what the order of the answer's fields
	// goes by (listFileOrder).
	r    *http.Request
	file edgeFile
}

func (w *fileResponseWriter) WriteHeader(code int) {
	hdr := w.Header()
	if code == http.StatusOK && w.refuseEmpty {
		code = http.StatusRequestedRangeNotSatisfiable
		hdr.Set("Content-Range", "bytes */0")
		hdr.Del("Accept-Ranges")
	}
	if !w.ranged || code == http.StatusPartialContent {
		hdr.Del("Accept-Ranges")
	}
	switch code {
	case http.StatusOK:
		if w.ranged {
			hdr.Set("Content-Length", strconv.FormatInt(w.size, 10))
		} else {
			hdr.Del("Content-Length")
			w.unframed = true
		}
	case http.StatusPartialContent:
		// ServeContent sets the range's own Content-Length.
	case http.StatusRequestedRangeNotSatisfiable:
		w.bodyless = true
		hdr.Del("Content-Type")
		hdr.Set("Content-Length", "0")
		if len(w.cacheControl) > 0 {
			hdr["Cache-Control"] = w.cacheControl
		}
		if w.etag != "" {
			hdr.Set("Etag", w.etag)
		}
		if w.lastModified != "" {
			hdr.Set("Last-Modified", w.lastModified)
		}
		fallthrough
	default:
		hdr.Del("Content-Encoding")
	}
	listFileOrder(hdr, w.r, code, sentCoding(hdr, w.file.class), w.file)
	w.ResponseWriter.WriteHeader(code)
}

func (w *fileResponseWriter) Write(p []byte) (int, error) {
	if w.bodyless {
		return len(p), nil
	}
	return w.ResponseWriter.Write(p)
}

// flushUnframed sends a response written without Content-Length before its
// handler returns. Go's server would otherwise frame a body that fits its
// chunking buffer (2 KiB) with its length; flushed, the body goes chunked, as
// Render's edge sends it (w6/214). A larger body is chunked anyway.
func flushUnframed(w http.ResponseWriter) {
	_ = http.NewResponseController(w).Flush()
}

// Unwrap exposes the underlying writer to http.ResponseController.
func (w *fileResponseWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
