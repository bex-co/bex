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

// Package edgecache is Render's web-service edge caching
// (render.com/docs/web-service-caching) as a caching reverse proxy in front of
// the app (w5/m151). It caches what Render caches and reports it the way
// Render does:
//
//   - Profiles: ProfileStatic caches Render's "common static files" list,
//     ProfileAll caches every eligible response.
//   - Eligibility: a GET or HEAD with no Authorization or Upgrade; a
//     response without Set-Cookie, with a Vary of at most Accept-Encoding,
//     not an event stream, and either a default-cacheable status (200, 206,
//     301, 302, 303, 404, 410) or an explicit positive freshness directive on
//     an RFC-cacheable non-5xx status (203, 204, 300, 307, 308, 405, 414; or
//     another non-5xx status excluding 304/401 with explicit public).
//   - Byte ranges (w2/m768): GET requests with Range (and optional If-Range)
//     slice cached 200 entries directly into 206 Partial Content (single or
//     multipart/byteranges) or 416 Range Not Satisfiable using the Render-
//     calibrated parser shared with staticserver (internal/byterange). Cold
//     cacheable misses fill the full 200 once (stripping Range/If-Range) and
//     answer the leader with its slice; oversized (> MaxObjectBytes) or
//     uncacheable responses abort the fill and proxy the original Range request
//     straight from origin, and upstream 206s are never stored under the
//     un-ranged key.
//   - Encodings (w3/075, w3/077, w2/m769): a page is keyed by the canonical
//     subset of {zstd, br, gzip} accepted by the client (at most 8 bounded
//     buckets per URL, plus identity, respecting RFC 9110 §12.5.3 q=0 refusals
//     and "*" wildcards). Origin fills forward only the bucket's normalized
//     Accept-Encoding, decide refuses to store any response whose
//     Content-Encoding does not fit the bucket (BYPASS), and lookups verify the
//     stored Content-Encoding is accepted by the client. A miss whose client
//     accepts identity reads a fresh unencoded page stored in any other bucket
//     for the same resource so unencoded assets fill once across all clients.
//   - HEAD (w3/075): a HEAD is answered from a stored GET; a miss is filled
//     with a GET whose header fields alone the client gets, as Cloudflare
//     fills one.
//   - TTL & revalidation (w2/m766, w2/m767): CDN-Cache-Control beats
//     Cache-Control when it carries caching directives, s-maxage beats max-age,
//     and Expires (relative to Date or now) applies when neither is set;
//     no-store, private and no-cache disable caching, and without a directive
//     the status's default applies (200/206/301: 120 minutes, 302/303: 20
//     minutes, 404/410: 3 minutes). Expired entries carrying ETag or
//     Last-Modified revalidate conditionally against the origin (upstream 304
//     refreshes metadata in place as REVALIDATED). stale-while-revalidate
//     serves stale immediately (UPDATING/STALE) while coalescing one
//     asynchronous background refresh (blocked by must-revalidate/
//     proxy-revalidate); stale-if-error serves stale (STALE) on upstream
//     500/502/503/504 or transport errors even when must-revalidate is set
//     (RFC 5861 §4).
//   - CF-Cache-Status: HIT, MISS, EXPIRED, REVALIDATED, UPDATING, STALE,
//     BYPASS (response opted out or non-default status with no caching
//     directive) or DYNAMIC (request not eligible, event stream, or body over
//     the object cap).
//   - Concurrent misses for one key collapse into a single upstream request.
//   - Conditional requests (w3/m488): a client whose If-None-Match or
//     If-Modified-Since matches the page gets 304 Not Modified, from a stored
//     page and from the fill alike, so caching never turns an app's 304s into
//     full 200s. Every answer from a stored page carries its Age.
//
// Every request, cached or not, goes upstream through one
// httputil.ReverseProxy, so the app sees the same headers either way.
//
// It runs in one of two shapes. As a sidecar in each app pod (w5/m151) it
// keeps bodies in memory (Config.Dir empty) and has no peers, so the cache
// lives and dies with the pod. As a service's cache tier (w3/m489), a small
// Deployment in front of the app's Service, it keeps bodies on its pod's
// bounded disk (Config.Dir) and only their metadata in memory, and the
// replicas share one cache by key affinity (peers.go): each key has one owner
// replica, the others forward it there, so every key is filled once for the
// whole service and a restart, a scale change or a crash of the app keeps it.
// A manual purge, a profile switch and, for the tier, a successful deploy reach
// a running proxy through its control file (control.go, w3/m486), so none
// restarts an instance, as on Render's CDN. The tier's cache also outlives
// its proxy process and its pods (w9/m850): a process restarted in place
// reloads what it stored (persist.go), and replicas hand entries to each
// other when a key's owner changes (transfer.go), every entry keeping the
// stamps it was filled under so none filled before a purge the cache has
// taken is served again.
package edgecache

import (
	"bytes"
	"container/list"
	"context"
	"errors"
	"io"
	"math"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Profiles, named as Render's API names them (serviceDetails.cache.profile).
const (
	ProfileNone   = "no-cache"
	ProfileStatic = "origin-controlled"
	ProfileAll    = "origin-controlled-all"
)

// StatusHeader is the response header Render reports cache status in, and
// these its values.
const (
	StatusHeader      = "CF-Cache-Status"
	statusHit         = "HIT"
	statusMiss        = "MISS"
	statusExpired     = "EXPIRED"
	statusRevalidated = "REVALIDATED"
	statusUpdating    = "UPDATING"
	statusStale       = "STALE"
	statusBypass      = "BYPASS"
	statusDynamic     = "DYNAMIC"
)

const (
	// validatorGraceWindow bounds how long an expired entry carrying an ETag or
	// Last-Modified validator stays retainable for conditional origin
	// revalidation (still subject to LRU eviction and immediate Purge removal).
	validatorGraceWindow = 24 * time.Hour
	// bgRefreshTimeout bounds an asynchronous stale-while-revalidate refresh so
	// a hanging origin cannot pin a fill slot or goroutine indefinitely.
	bgRefreshTimeout = 30 * time.Second
)

// errServeStaleIfError signals ReverseProxy to discard an upstream 5xx response
// body and invoke ErrorHandler so stale-if-error can serve the retained entry.
var (
	errServeStaleIfError  = errors.New("edgecache: serve stale-if-error")
	errRangeReady         = errors.New("edgecache: ranged response ready")
	errProxyOriginalRange = errors.New("edgecache: proxy original range request")
)

type fallbackStatusKey struct{}

// staticExtensions is Render's "common static files" list. Render publishes
// none and its edge is Cloudflare, so this is Cloudflare's default cached file
// extensions (developers.cloudflare.com/cache/concepts/default-cache-behavior/,
// read 2026-12-07), pinned by TestStaticExtensionsAreCloudflares.
var staticExtensions = map[string]bool{}

func init() {
	for ext := range strings.FieldsSeq("7z apk avi avif bin bmp bz2 class css csv dmg doc docx eot ejs eps exe flac gif gz ico iso jar jpeg jpg js mid midi mkv mp3 mp4 ogg otf pdf pict pls png ppt pptx ps rar svg svgz swf tar tif tiff ttf webm webp woff woff2 xls xlsx zip zst") {
		staticExtensions[ext] = true
	}
}

// defaultTTL is Render's default TTL for a default-cacheable status when the
// response provides no explicit freshness directive (s-maxage, max-age, or
// Expires); zero means the status is not default-cacheable.
func defaultTTL(status int) time.Duration {
	switch status {
	case http.StatusOK, http.StatusPartialContent, http.StatusMovedPermanently:
		return 120 * time.Minute
	case http.StatusFound, http.StatusSeeOther:
		return 20 * time.Minute
	case http.StatusNotFound, http.StatusGone:
		return 3 * time.Minute
	}
	return 0
}

// Config bounds one cache.
type Config struct {
	// Profile is the profile the proxy starts with (SetProfile replaces it).
	Profile string
	// MaxBytes bounds the whole cache; MaxObjectBytes one response body;
	// MaxFills how many responses may be kept for storing at once, each in
	// memory or in a temporary file under Dir.
	MaxBytes, MaxObjectBytes int64
	MaxFills                 int
	// MaxFillBytes bounds what the copies not yet stored hold at once: the
	// fills' and the entries a peer is sending (MaxFills × MaxObjectBytes when
	// not positive). A fill reserves its announced length before its first
	// byte, or its bytes as they arrive when none is announced, and a copy
	// that finds no room is not kept: its response passes through uncached,
	// as a MISS, and never waits for room. So Dir needs room for MaxBytes and
	// MaxFillBytes whatever the objects' sizes (w9/m851).
	MaxFillBytes int64
	// Dir, when set, keeps response bodies as files in this directory, never
	// whole in memory; New creates it and empties it. MaxBytes then bounds the
	// stored bodies on disk, and MaxIndexBytes the metadata kept in memory for
	// them (key, header and each entry's own structure; MaxBytes/32 when not
	// positive). Empty, everything an entry holds is in memory and MaxBytes
	// bounds it all.
	Dir           string
	MaxIndexBytes int64
	// Persist, with Dir, keeps each stored entry's metadata in a file beside
	// its body (charged one disk block against MaxBytes), and New reloads what
	// Dir holds instead of emptying it. The reloaded entries are served from
	// the first control read on, those filled under its stamps only
	// (Controller.Sync, restore).
	Persist bool
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// The bounds of one cache tier replica (w9/m851), which the operator gives
// every tier pod (internal/controller, edge_cache.go):
//
//   - TierMaxObjectBytes: a response up to 512 MiB is stored, the cacheable
//     size Cloudflare, Render's CDN, documents for the plans Render runs on
//     ("Free, Pro and Business customers have a limit of 512 MB",
//     developers.cloudflare.com/cache/concepts/default-cache-behavior, read
//     2026-12-07), read as MiB, the larger of the two readings.
//   - TierMaxBytes: a replica stores 4 GiB, least recently used first out as
//     Cloudflare's own cache is, so one object at the cap takes an eighth.
//   - TierMaxFillBytes: fills not yet stored hold 1 GiB at once, one object
//     at the cap beside the four 128 MiB fills the tier had room for before.
//   - TierMaxIndexBytes: the metadata kept in memory stays at the 32 MiB the
//     1 GiB store had, within the proxy's memory limit, so a replica holds
//     about as many entries as before and the larger store serves larger
//     objects.
const (
	TierMaxBytes       = 4 << 30
	TierMaxObjectBytes = 512 << 20
	TierMaxFillBytes   = 1 << 30
	TierMaxIndexBytes  = 32 << 20
)

// Handler is the caching proxy in front of upstream.
type Handler struct {
	cfg   Config
	proxy *httputil.ReverseProxy
	fills chan struct{}
	// fillBytes is Config.MaxFillBytes: what the copies not yet stored hold.
	fillBytes byteBudget
	profile   atomic.Pointer[string]
	// peers is the tier this replica shares its cache with (peers.go); nil or
	// empty, every request is served here.
	peers     atomic.Pointer[peerSet]
	forwarder *httputil.ReverseProxy
	// transfers peeks at and pushes to peers (transfer.go).
	transfers *http.Client

	mu      sync.Mutex
	entries map[string]*list.Element
	lru     *list.List
	// size is what the entries are charged against MaxBytes, index what they
	// are charged against MaxIndexBytes (disk mode only): see charge.
	size, index int64
	flights     map[string]*flight
	// fileRefs counts active owners of each stored disk body file (cached
	// entries and in-flight revalidations) under mu; a file is queued for
	// unlink only when its count reaches zero.
	fileRefs map[string]int
	// unlinked holds the body files whose refcount reached zero while mu was
	// held; unlock removes them.
	unlinked []string
	// generation counts purges: a fill started under an older one is not
	// stored, so a purge empties the cache of responses fetched before it. It
	// changes only under mu, and a fill in flight reads it without the lock to
	// drop its temporary file at once.
	generation atomic.Uint64
	// bgWG tracks in-flight asynchronous stale-while-revalidate goroutines.
	bgWG sync.WaitGroup
	// stamps are what a fill that starts now is filled under (under mu); every
	// change of them purges.
	stamps stamps
	// reloaded holds the entries a persisting cache found on disk at start
	// until the first control read keeps or drops them (restore).
	reloaded []*entry
}

// responsePolicy is the parsed freshness and revalidation policy for a
// cacheable response.
type responsePolicy struct {
	ttl                  time.Duration
	staleWhileRevalidate time.Duration
	staleIfError         time.Duration
	mustRevalidate       bool
}

type entry struct {
	key    string
	status int
	header http.Header
	// The body is in body, or, in disk mode, in the file at path file (none
	// for an empty body); size is its length either way.
	body []byte
	file string
	size int64
	// born is when the upstream generated the response: the time it was
	// stored less the Age the upstream gave it (RFC 9111 §4.2.3).
	born, expires time.Time
	// Revalidation policy parsed from CDN-Cache-Control / Cache-Control.
	staleWhileRevalidate time.Duration
	staleIfError         time.Duration
	mustRevalidate       bool
	// retainUntil is the latest instant an expired entry remains addressable
	// for stale-while-revalidate, stale-if-error, or conditional origin
	// revalidation (still subject to LRU eviction and immediate Purge removal).
	retainUntil time.Time
	// stamps are what it was filled under; stored is when it was stored, and
	// meta its metadata file in a persisting cache (persist.go).
	stamps stamps
	stored time.Time
	meta   string
}

func (e *entry) isFresh(now time.Time) bool {
	return now.Before(e.expires)
}

func (e *entry) canServeSWR(now time.Time) bool {
	return !e.mustRevalidate && e.staleWhileRevalidate > 0 && now.Before(e.expires.Add(e.staleWhileRevalidate))
}

func (e *entry) canServeSIE(now time.Time) bool {
	return e.staleIfError > 0 && now.Before(e.expires.Add(e.staleIfError))
}

func (e *entry) isRetainable(now time.Time) bool {
	return now.Before(e.retainUntil)
}

func hasOriginValidators(header http.Header) bool {
	return strings.TrimSpace(header.Get("ETag")) != "" || strings.TrimSpace(header.Get("Last-Modified")) != ""
}

func newEntry(key string, status int, header http.Header, body []byte, file string, size int64, now time.Time, pol responsePolicy) *entry {
	expires := now.Add(pol.ttl)
	return &entry{
		key:                  key,
		status:               status,
		header:               header,
		body:                 body,
		file:                 file,
		size:                 size,
		born:                 now.Add(-upstreamAge(header)),
		expires:              expires,
		staleWhileRevalidate: pol.staleWhileRevalidate,
		staleIfError:         pol.staleIfError,
		mustRevalidate:       pol.mustRevalidate,
		retainUntil:          computeRetainUntil(expires, header, pol),
	}
}

func computeRetainUntil(expires time.Time, header http.Header, p responsePolicy) time.Time {
	until := expires
	if !p.mustRevalidate && p.staleWhileRevalidate > 0 {
		if t := expires.Add(p.staleWhileRevalidate); t.After(until) {
			until = t
		}
	}
	if p.staleIfError > 0 {
		if t := expires.Add(p.staleIfError); t.After(until) {
			until = t
		}
	}
	if hasOriginValidators(header) {
		if t := expires.Add(validatorGraceWindow); t.After(until) {
			until = t
		}
	}
	return until
}

// flight is one upstream fetch other requests for the key wait on. done
// closes as soon as the leader knows whether it will store or reuse a response;
// stored then holds the entry (with status naming the CF-Cache-Status for
// waiters, typically HIT or STALE), or nil when no cached entry answers them.
// Settling also removes the flight from h.flights and releases its fill slot so
// subsequent requests never coalesce onto an already-settled flight while the
// leader is still streaming its response or unwinding runFlight.
type flight struct {
	done        chan struct{}
	once        sync.Once
	releaseOnce sync.Once
	detached    atomic.Bool
	stored      *entry
	status      string
	key         string
	handler     *Handler
	// live is the fill's file, which clients read as it is written (live.go),
	// once the origin's response is known to be one; ready closes then, or
	// when the flight settles without one.
	live      atomic.Pointer[liveFill]
	ready     chan struct{}
	readyOnce sync.Once
}

// startFlightLocked registers a new active flight for key while h.mu is held
// and after the caller has acquired a slot in h.fills.
func (h *Handler) startFlightLocked(key string) *flight {
	f := &flight{
		done:    make(chan struct{}),
		ready:   make(chan struct{}),
		key:     key,
		handler: h,
	}
	h.flights[key] = f
	return f
}

// detachLocked removes f from h.flights and releases its fill slot once while
// h.mu is held. Receiving from h.fills cannot block because f owns one slot in
// h.fills until releaseOnce runs.
func (f *flight) detachLocked() {
	if f.handler == nil {
		return
	}
	f.releaseOnce.Do(func() {
		if f.handler.flights[f.key] == f {
			delete(f.handler.flights, f.key)
		}
		<-f.handler.fills
		f.detached.Store(true)
	})
}

func (f *flight) settle(e *entry, status string) {
	f.once.Do(func() {
		f.stored = e
		f.status = status
		if f.handler != nil && !f.detached.Load() {
			f.handler.mu.Lock()
			f.detachLocked()
			f.handler.unlock()
		}
		f.readyOnce.Do(func() { close(f.ready) })
		close(f.done)
	})
}

type fillKey struct{}

// fill is one leader's fetch in progress, carried on the request context.
type fill struct {
	key, fetched string
	bucket       encodingMask
	flight       *flight
	// client is the leader's own request header, validators and all; the
	// upstream sees none (except the stored entry's validators on conditional
	// revalidation), so the body it sends suits every client.
	client    http.Header
	method    string
	clientCtx context.Context
	// head marks a HEAD leader, which is sent the GET's header fields alone.
	head       bool
	ranged     bool
	background bool
	// stale is the retained expired entry being revalidated or held for
	// stale-if-error fallback; its disk body file is refcounted in h.fileRefs
	// for the lifetime of this fill.
	stale *entry
	// live is the fill when it streams to its clients from its file
	// (live.go); liveBody is the leader's handle on it. Once started, the
	// fill runs to its end whatever becomes of the leader's request:
	// cancelOrigin stops the origin's request, and liveStarted stops the
	// leader's own cancellation from doing it.
	live            *liveFill
	liveBody        *liveBody
	liveStarted     atomic.Bool
	cancelOrigin    context.CancelFunc
	revalidating    bool
	handledInDecide bool
	rangedResp      *rangedResponse
	fallbackStatus  string
	keep            bool
	policy          responsePolicy
	status          int
	header          http.Header
	// The copy kept for storing, at most maxBody bytes: in body, or in disk
	// mode in a temporary file under dir, created at the first byte. A longer
	// body, a purge, a disk failure or no room in the fill budget discards
	// it, and nothing is stored.
	body      bytes.Buffer
	dir       string
	file      *os.File
	written   int64
	maxBody   int64
	discarded bool
	// reserved is the copy's share of budget, the handler's fill bytes
	// (Config.MaxFillBytes), held until the copy is stored or discarded;
	// overBudget marks a copy discarded for want of it.
	budget     *byteBudget
	reserved   int64
	overBudget bool
	// generation is the purge count the fill began under; purges is the
	// handler's, which moves past it when a purge comes. stamps are the
	// handler's at that count, which the stored entry carries.
	generation uint64
	purges     *atomic.Uint64
	stamps     stamps
}

// Write keeps p for storing while the response is kept and still fits.
func (st *fill) Write(p []byte) (int, error) {
	if !st.keep || st.discarded || len(p) == 0 {
		return len(p), nil
	}
	if st.purges.Load() != st.generation || !st.fits(st.written+int64(len(p))) {
		st.discard()
		return len(p), nil
	}
	if st.dir == "" {
		st.body.Write(p)
	} else if err := st.writeFile(p); err != nil {
		st.discard()
		return len(p), nil
	}
	st.written += int64(len(p))
	return len(p), nil
}

func (st *fill) writeFile(p []byte) error {
	if st.file == nil {
		f, err := os.CreateTemp(st.dir, "fill-*")
		if err != nil {
			return err
		}
		st.file = f
	}
	_, err := st.file.Write(p)
	return err
}

// discard drops the kept copy, removing its temporary file, and releases the
// requests waiting on the fill to fetch for themselves: nothing will be
// stored for them.
func (st *fill) discard() {
	if st.file != nil {
		_ = st.file.Close()
		_ = os.Remove(st.file.Name())
		st.file = nil
	}
	st.body = bytes.Buffer{}
	st.discarded = true
	st.release()
	st.flight.settle(nil, "")
}

// fits reports whether a copy of n bytes may be kept: within the object cap
// and with its share of the fill budget reserved. A copy over the budget is
// marked so.
func (st *fill) fits(n int64) bool {
	if n > st.maxBody {
		return false
	}
	if !st.reserve(n) {
		st.overBudget = true
		return false
	}
	return true
}

// reserve grows the copy's share of the fill budget to n bytes, reporting
// false, with the share unchanged, when the budget has no room for it.
func (st *fill) reserve(n int64) bool {
	if n <= st.reserved {
		return true
	}
	if !st.budget.reserve(n - st.reserved) {
		return false
	}
	st.reserved = n
	return true
}

// release returns the copy's share of the fill budget, once its bytes are
// stored, and charged to the cache, or gone.
func (st *fill) release() {
	st.budget.release(st.reserved)
	st.reserved = 0
}

// byteBudget bounds the bytes held at once by copies that reserve them first.
type byteBudget struct {
	limit int64
	used  atomic.Int64
}

// reserve takes n bytes of the budget, reporting false, and taking none, when
// they do not fit.
func (b *byteBudget) reserve(n int64) bool {
	for {
		used := b.used.Load()
		if n > b.limit-used {
			return false
		}
		if b.used.CompareAndSwap(used, used+n) {
			return true
		}
	}
}

func (b *byteBudget) release(n int64) { b.used.Add(-n) }

// entry is the kept response as an entry to store, its temporary file closed
// and handed over, or nil when nothing is kept.
func (st *fill) entry(now time.Time) *entry {
	if !st.keep || st.discarded {
		return nil
	}
	var (
		body []byte
		file string
	)
	if st.file != nil {
		if err := st.file.Close(); err != nil {
			st.discard()
			return nil
		}
		file = st.file.Name()
		st.file = nil
	} else if st.dir == "" {
		body = st.body.Bytes()
	}
	e := newEntry(st.key, st.status, st.header, body, file, st.written, now, st.policy)
	e.stamps = st.stamps
	return e
}

// New returns a Handler proxying to upstream (e.g. http://127.0.0.1:10000).
// With cfg.Dir set it creates the directory and removes everything in it, or,
// with cfg.Persist too, reloads the entries it holds (load).
func New(upstream *url.URL, cfg Config) (*Handler, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.MaxFills <= 0 {
		cfg.MaxFills = 4
	}
	if cfg.MaxFillBytes <= 0 {
		cfg.MaxFillBytes = int64(cfg.MaxFills) * min(cfg.MaxObjectBytes, math.MaxInt64/int64(cfg.MaxFills))
	}
	if cfg.Dir != "" {
		if cfg.MaxIndexBytes <= 0 {
			cfg.MaxIndexBytes = cfg.MaxBytes / 32
		}
	} else {
		cfg.Persist = false
	}
	h := &Handler{
		cfg: cfg, fills: make(chan struct{}, cfg.MaxFills),
		entries: map[string]*list.Element{}, lru: list.New(),
		flights: map[string]*flight{}, fileRefs: map[string]int{},
		stamps: stamps{profile: cfg.Profile},
	}
	h.fillBytes.limit = cfg.MaxFillBytes
	switch {
	case cfg.Persist:
		if err := h.load(); err != nil {
			return nil, err
		}
	case cfg.Dir != "":
		if err := EmptyDir(cfg.Dir); err != nil {
			return nil, err
		}
	}
	h.profile.Store(&cfg.Profile)
	h.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(upstream)
			pr.Out.Host = pr.In.Host
			// The hop and transfer markers are between replicas; the app
			// never sees them.
			pr.Out.Header.Del(HopHeader)
			pr.Out.Header.Del(TransferHeader)
			setForwarded(pr)
		},
		// The tier reaches the app over the cluster network through one
		// Service address, so it keeps a pool of connections to it, where
		// http.DefaultTransport keeps two idle: past two requests at once every
		// request would open, and leave behind, a connection of its own.
		Transport:  upstreamTransport(),
		BufferPool: &proxyBuffers,
		// Flush as bytes arrive, so streamed and long-poll responses flow.
		FlushInterval:  -1,
		ModifyResponse: h.decide,
		ErrorHandler:   h.handleProxyError,
	}
	h.forwarder = newForwarder(h)
	h.transfers = newTransferClient()
	return h, nil
}

// upstreamTransport is http.DefaultTransport with an idle pool sized for a
// tier's whole service.
func upstreamTransport() *http.Transport {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.MaxIdleConns, t.MaxIdleConnsPerHost = 256, 128
	return t
}

// proxyBuffers lends the proxies their copy buffers, so a proxied response
// allocates none.
var proxyBuffers bufferPool

type bufferPool struct{ sync.Pool }

func (p *bufferPool) Get() []byte {
	if b, ok := p.Pool.Get().(*[]byte); ok {
		return *b
	}
	return make([]byte, 32<<10)
}

func (p *bufferPool) Put(b []byte) { p.Pool.Put(&b) }

// EmptyDir creates dir and removes everything in it: a cache that does not
// persist (Config.Persist) starts empty, as the static server's does.
func EmptyDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	names, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := os.RemoveAll(filepath.Join(dir, name.Name())); err != nil {
			return err
		}
	}
	return nil
}

// setForwarded sets the X-Forwarded-For, -Host and -Proto the app sees.
// ReverseProxy strips the inbound ones. Traefik sets them and is the only edge
// that reaches this proxy, so the app sees the client address and scheme the
// edge saw, as through the activator's proxy (ADR004; w21/m394 t015, R25-07):
// the inbound X-Forwarded-For is copied before SetXForwarded, which appends the
// peer, and an http or https X-Forwarded-Proto replaces its "http". A request
// another replica forwarded (an accepted hop, peers.go) carries the three as
// that replica computed them here for its own request, so they pass on
// verbatim: the app sees the same whichever replica fills.
func setForwarded(pr *httputil.ProxyRequest) {
	if hop, _ := pr.In.Context().Value(hopKey{}).(bool); hop {
		for _, name := range []string{"X-Forwarded-For", "X-Forwarded-Host", "X-Forwarded-Proto"} {
			if values := pr.In.Header.Values(name); len(values) > 0 {
				pr.Out.Header[name] = slices.Clone(values)
			}
		}
		return
	}
	if forwardedFor := pr.In.Header.Values("X-Forwarded-For"); len(forwardedFor) > 0 {
		pr.Out.Header["X-Forwarded-For"] = slices.Clone(forwardedFor)
	}
	pr.SetXForwarded()
	if proto := strings.ToLower(pr.In.Header.Get("X-Forwarded-Proto")); proto == "https" || proto == "http" {
		pr.Out.Header.Set("X-Forwarded-Proto", proto)
	}
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if h.serveTransfer(w, r) {
		return
	}
	hop := h.fromPeer(r, false)
	if hop {
		r = r.WithContext(context.WithValue(r.Context(), hopKey{}, true))
	}
	if !h.requestEligible(r) {
		w.Header().Set(StatusHeader, statusDynamic)
		h.proxy.ServeHTTP(w, r)
		return
	}
	acceptValues := r.Header.Values("Accept-Encoding")
	prefs := parseAcceptEncoding(acceptValues...)
	if prefs.bucket == 0 && !prefs.identity {
		// Client refuses every coding we can cache (including identity), e.g.
		// Accept-Encoding: *;q=0 or identity;q=0. Pass through uncached.
		h.proxyWithStatus(w, r, statusBypass)
		return
	}
	resource := resourceKey(r)
	key := variantKey(resource, prefs.bucket)
	if !hop {
		if owner := h.owner(resource); owner != "" {
			h.forward(w, r, key, owner, prefs)
			return
		}
	}
	h.serve(w, r, resource, key, acceptValues, prefs)
}

// serve answers an eligible request from this replica's own cache, filling or
// revalidating it on a miss or expiry.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, resource, key string, acceptValues []string, prefs acceptPrefs) {
	state, e, body, cacheStatus, bg := h.lookupForServe(key, acceptValues, prefs)
	if bg != nil {
		h.startBackgroundRefresh(r, key, prefs.bucket, bg)
	}
	if state == lookupIncompatible {
		h.proxyWithStatus(w, r, statusBypass)
		return
	}
	if state == lookupFresh || (state == lookupStale && e != nil) {
		h.writeEntryWithStatus(w, r.Method, r.Header, e, body, cacheStatus)
		return
	}
	if state == lookupMiss {
		if alt, altBody := h.unencodedVariant(resource, prefs); alt != nil {
			h.writeEntryWithStatus(w, r.Method, r.Header, alt, altBody, statusHit)
			return
		}
	}
	fetched := statusMiss
	if state == lookupExpired || state == lookupStale {
		fetched = statusExpired
	}
	h.fetch(w, r, key, acceptValues, prefs, fetched)
}

// Profile is the profile the proxy caches by.
func (h *Handler) Profile() string { return *h.profile.Load() }

// SetProfile replaces the profile from the next request on, and purges the
// entries stored under the old one, as a switch did when it rolled the pods.
// Any other value than ProfileStatic or ProfileAll passes every request
// through (DYNAMIC): caching turned off, until the route leaves the proxy. It
// reports whether the profile changed.
func (h *Handler) SetProfile(profile string) bool {
	h.mu.Lock()
	defer h.unlock()
	if h.Profile() == profile {
		return false
	}
	h.profile.Store(&profile)
	h.stamps.profile = profile
	h.purgeLocked()
	return true
}

// Purge empties the cache: every stored entry leaves, its body file with it
// (once no in-flight revalidation holds a reference), and any fill or
// background refresh already in flight is discarded rather than stored.
func (h *Handler) Purge() {
	h.mu.Lock()
	defer h.unlock()
	h.purgeLocked()
}

// setControl makes purgedAt and revision, a control file's purge stamp and
// cache revision, the stamps fills from now on are filled under, purging what
// the cache holds when purge is set (Controller.Sync).
func (h *Handler) setControl(purgedAt, revision string, purge bool) {
	h.mu.Lock()
	defer h.unlock()
	h.stamps.purgedAt, h.stamps.revision = purgedAt, revision
	if purge {
		h.purgeLocked()
	}
}

func (h *Handler) purgeLocked() {
	for el := h.lru.Front(); el != nil; el = el.Next() {
		e := el.Value.(*entry)
		h.releaseFileLocked(e.file)
		h.unlinkMetaLocked(e)
	}
	clear(h.entries)
	clear(h.flights)
	h.lru.Init()
	h.size, h.index = 0, 0
	h.generation.Add(1)
}

// waitBackground waits for any in-flight asynchronous stale-while-revalidate
// refreshes to finish.
func (h *Handler) waitBackground() {
	h.bgWG.Wait()
}

// unlock releases h.mu, then removes the body files whose refcount reached zero
// while it was held: no request waits on the disk behind the lock, and a file
// out of the index with zero remaining owners is never opened again (one a
// request already has open stays readable until it closes it).
func (h *Handler) unlock() {
	files := h.unlinked
	h.unlinked = nil
	h.mu.Unlock()
	for _, name := range files {
		_ = os.Remove(name)
	}
}

func (h *Handler) retainFileLocked(name string) {
	if name != "" {
		h.fileRefs[name]++
	}
}

func (h *Handler) releaseFileLocked(name string) {
	if name == "" {
		return
	}
	if n := h.fileRefs[name] - 1; n > 0 {
		h.fileRefs[name] = n
		return
	}
	delete(h.fileRefs, name)
	h.unlinked = append(h.unlinked, name)
}

// unlinkLocked removes the files of e, an entry no other one shares a body
// file with: one that was never stored, or a reloaded one restore drops.
func (h *Handler) unlinkLocked(e *entry) {
	if e.file != "" {
		h.unlinked = append(h.unlinked, e.file)
	}
	h.unlinkMetaLocked(e)
}

// unlinkMetaLocked removes e's metadata file, which only e holds.
func (h *Handler) unlinkMetaLocked(e *entry) {
	if e.meta != "" {
		h.unlinked = append(h.unlinked, e.meta)
	}
}

func (h *Handler) evictIfSame(key string, target *entry, generation uint64) {
	h.mu.Lock()
	defer h.unlock()
	if generation != h.generation.Load() {
		return
	}
	if el, ok := h.entries[key]; ok && el.Value.(*entry) == target {
		h.removeLocked(el)
	}
}

// requestEligible is the request half of Render's rules.
func (h *Handler) requestEligible(r *http.Request) bool {
	profile := h.Profile()
	if profile != ProfileStatic && profile != ProfileAll {
		return false
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return false
	}
	if r.Header.Get("Authorization") != "" || r.Header.Get("Upgrade") != "" {
		return false
	}
	if profile == ProfileStatic {
		ext := strings.TrimPrefix(strings.ToLower(path.Ext(r.URL.Path)), ".")
		return staticExtensions[ext]
	}
	return true
}

// resourceKey names what r asks for, whatever encodings it takes. The tier
// routes by it (peers.go), so all encoding variants of a resource live on its
// owner.
func resourceKey(r *http.Request) string {
	return r.Host + "\x00" + r.URL.RequestURI()
}

// cacheKey is the key r's page is stored under: its resource and the canonical
// subset of {zstd, br, gzip} its client accepts (bounded to 8 buckets).
func cacheKey(r *http.Request) string {
	return variantKey(resourceKey(r), parseAcceptEncoding(r.Header.Values("Accept-Encoding")...).bucket)
}

func variantKey(resource string, bucket encodingMask) string {
	return resource + "\x00" + bucketKeyNames[bucket]
}

// unencodedVariant answers a request that missed its own key from a fresh
// unencoded page stored for the same resource under any other encoding bucket,
// when r accepts identity: the page then suits r as well as one of its own
// preference would (RFC 9110 §12.5.3), and states no encoding r did not
// accept. An encoded (br/zstd/gzip) page never answers a miss in another
// bucket. The edge needs it both ways: Traefik adds Accept-Encoding: gzip to a
// GET that came without one but passes a HEAD as it came, so a bare client's
// GET fills the gzip key and its HEAD asks for identity (w3/075), a HEAD's
// fill stores identity for the client's next GET (w3/077), and an unencoded
// asset filled by a browser (br,gzip) answers gzip-only, zstd, and bare
// clients with one origin fill (w2/m769). It returns nil when there is no such
// page.
func (h *Handler) unencodedVariant(resource string, prefs acceptPrefs) (*entry, *os.File) {
	if !prefs.identity {
		return nil, nil
	}
	now := h.cfg.Now()
	h.mu.Lock()
	defer h.unlock()
	for bucket := encodingMask(0); bucket <= encAll; bucket++ {
		if bucket == prefs.bucket {
			continue
		}
		el, ok := h.entries[variantKey(resource, bucket)]
		if !ok {
			continue
		}
		e := el.Value.(*entry)
		if !e.isFresh(now) {
			if !e.isRetainable(now) {
				h.removeLocked(el)
			}
			continue
		}
		if !unencoded(e.header) {
			continue
		}
		body, err := openBody(e)
		if err != nil {
			h.removeLocked(el)
			continue
		}
		h.lru.MoveToFront(el)
		return e, body
	}
	return nil, nil
}

type lookupState int

const (
	lookupMiss lookupState = iota
	lookupFresh
	lookupStale
	lookupExpired
	lookupIncompatible
)

type bgRefreshPlan struct {
	stale      *entry
	flight     *flight
	generation uint64
	stamps     stamps
}

// lookupForServe inspects key under h.mu and returns:
//   - lookupFresh + e + open body + statusHit when fresh and accepted by acceptValues;
//   - lookupIncompatible when a fresh or SWR-eligible entry's Content-Encoding
//     is not accepted by acceptValues (e.g., an unencoded entry for identity;q=0);
//   - lookupStale + e + open body + statusUpdating/statusStale (+ optional
//     bgRefreshPlan to launch) when expired within stale-while-revalidate;
//   - lookupStale + nil when expired outside SWR but still retainable for
//     conditional revalidation or stale-if-error;
//   - lookupExpired + nil when expired beyond retention and removed now;
//   - lookupMiss + nil when absent.
func (h *Handler) lookupForServe(key string, acceptValues []string, prefs acceptPrefs) (lookupState, *entry, *os.File, string, *bgRefreshPlan) {
	h.mu.Lock()
	defer h.unlock()
	el, ok := h.entries[key]
	if !ok {
		return lookupMiss, nil, nil, "", nil
	}
	e := el.Value.(*entry)
	now := h.cfg.Now()
	if e.isFresh(now) {
		if !encodingAcceptedPrefs(prefs, acceptValues, e.header.Values("Content-Encoding")) {
			return lookupIncompatible, nil, nil, "", nil
		}
		body, err := openBody(e)
		if err != nil {
			h.removeLocked(el)
			return lookupMiss, nil, nil, "", nil
		}
		h.lru.MoveToFront(el)
		return lookupFresh, e, body, statusHit, nil
	}
	if !e.isRetainable(now) {
		h.removeLocked(el)
		return lookupExpired, nil, nil, "", nil
	}
	if e.canServeSWR(now) {
		if !encodingAcceptedPrefs(prefs, acceptValues, e.header.Values("Content-Encoding")) {
			return lookupIncompatible, nil, nil, "", nil
		}
		body, err := openBody(e)
		if err != nil {
			h.removeLocked(el)
			return lookupExpired, nil, nil, "", nil
		}
		if _, inFlight := h.flights[key]; inFlight {
			return lookupStale, e, body, statusUpdating, nil
		}
		select {
		case h.fills <- struct{}{}:
			f := h.startFlightLocked(key)
			generation := h.generation.Load()
			h.retainFileLocked(e.file)
			h.bgWG.Add(1)
			return lookupStale, e, body, statusUpdating, &bgRefreshPlan{
				stale: e, flight: f, generation: generation, stamps: h.stamps,
			}
		default:
			// All fill slots are busy: serve the stale copy immediately without
			// blocking the client; a subsequent request will trigger refresh.
			return lookupStale, e, body, statusStale, nil
		}
	}
	return lookupStale, nil, nil, "", nil
}

// openStored opens the body of e, the entry a fill stored, for a request that
// waited on the fill: under h.mu and only while e is still stored, since an
// eviction removes the file. It reports false when that body is gone.
func (h *Handler) openStored(e *entry) (*os.File, bool) {
	if e.file == "" {
		return nil, true
	}
	h.mu.Lock()
	defer h.unlock()
	if el, ok := h.entries[e.key]; !ok || el.Value.(*entry) != e {
		return nil, false
	}
	body, err := openBody(e)
	return body, err == nil
}

// openBody opens e's body file; an entry without one has nothing to open.
func openBody(e *entry) (*os.File, error) {
	if e.file == "" {
		return nil, nil
	}
	return os.Open(e.file)
}

// fetch fetches or revalidates key once, however many requests miss or expire
// on it at the same time.
func (h *Handler) fetch(w http.ResponseWriter, r *http.Request, key string, acceptValues []string, prefs acceptPrefs, fetched string) {
	h.mu.Lock()
	// A concurrent refresh may have stored a fresh entry since lookupForServe.
	if el, ok := h.entries[key]; ok {
		e := el.Value.(*entry)
		now := h.cfg.Now()
		if e.isFresh(now) {
			if !encodingAcceptedPrefs(prefs, acceptValues, e.header.Values("Content-Encoding")) {
				h.unlock()
				h.proxyWithStatus(w, r, statusBypass)
				return
			}
			if body, err := openBody(e); err == nil {
				h.lru.MoveToFront(el)
				h.unlock()
				h.writeEntryWithStatus(w, r.Method, r.Header, e, body, statusHit)
				return
			}
			h.removeLocked(el)
		}
	}
	if f, ok := h.flights[key]; ok {
		h.unlock()
		lv, ok := f.waitLive(r.Context())
		if !ok {
			return
		}
		if lv != nil && encodingAcceptedPrefs(prefs, acceptValues, lv.entry.header.Values("Content-Encoding")) {
			if body, err := lv.open(r.Context()); err == nil {
				h.serveLive(w, r, lv, body, statusHit, true)
				return
			}
		}
		select {
		case <-f.done:
		case <-r.Context().Done():
			return
		}
		if e := f.stored; e != nil {
			if !encodingAcceptedPrefs(prefs, acceptValues, e.header.Values("Content-Encoding")) {
				h.proxyWithStatus(w, r, statusBypass)
				return
			}
			if body, ok := h.openStored(e); ok {
				status := f.status
				if status == "" {
					status = statusHit
				}
				h.writeEntryWithStatus(w, r.Method, r.Header, e, body, status)
				return
			}
		}
		w.Header().Set(StatusHeader, statusMiss)
		h.proxy.ServeHTTP(w, r)
		return
	}
	var stale *entry
	if el, ok := h.entries[key]; ok {
		e := el.Value.(*entry)
		if e.isRetainable(h.cfg.Now()) {
			if !encodingAcceptedPrefs(prefs, acceptValues, e.header.Values("Content-Encoding")) {
				h.unlock()
				h.proxyWithStatus(w, r, statusBypass)
				return
			}
			stale = e
			fetched = statusExpired
		} else {
			h.removeLocked(el)
			fetched = statusExpired
		}
	}
	select {
	case h.fills <- struct{}{}:
	default:
		// Too many responses buffering already: serve this one uncached.
		h.unlock()
		w.Header().Set(StatusHeader, statusMiss)
		h.proxy.ServeHTTP(w, r)
		return
	}
	f := h.startFlightLocked(key)
	generation, filling := h.generation.Load(), h.stamps
	if stale != nil {
		h.retainFileLocked(stale.file)
	}
	h.unlock()
	// The resource's owner reads a peer's copy before the app (transfer.go).
	if stale == nil && h.readThrough(w, r, f, generation, filling) {
		return
	}
	rr, fallbackStatus := h.runFlight(w, r, key, prefs.bucket, fetched, stale, f, generation, filling, false)
	if rr != nil {
		h.writeEntry(w, r.Method, r.Header, rr.entry, rr.body, rr.status, false)
		return
	}
	if fallbackStatus != "" {
		h.proxyWithStatus(w, r, fallbackStatus)
	}
}

func (h *Handler) proxyWithStatus(w http.ResponseWriter, r *http.Request, status string) {
	w.Header().Set(StatusHeader, status)
	ctx := context.WithValue(r.Context(), fallbackStatusKey{}, status)
	h.proxy.ServeHTTP(w, r.WithContext(ctx))
}

// startBackgroundRefresh launches a detached, coalesced background revalidation
// for an expired stale-while-revalidate entry. The caller has already acquired
// h.fills, installed bg.flight in h.flights, retained bg.stale.file, and added
// to h.bgWG.
func (h *Handler) startBackgroundRefresh(r *http.Request, key string, bucket encodingMask, bg *bgRefreshPlan) {
	// Clone the minimal request fields needed by ReverseProxy before ServeHTTP
	// returns and the HTTP server can reuse r.
	u := *r.URL
	bgReq := &http.Request{
		Method:     http.MethodGet,
		URL:        &u,
		Proto:      "HTTP/1.1",
		ProtoMajor: 1,
		ProtoMinor: 1,
		Header:     r.Header.Clone(),
		Body:       http.NoBody,
		Host:       r.Host,
		RemoteAddr: r.RemoteAddr,
	}
	bgCtx := context.WithoutCancel(r.Context())
	bgReq = bgReq.WithContext(bgCtx)
	go func() {
		defer h.bgWG.Done()
		ctx, cancel := context.WithTimeout(bgReq.Context(), bgRefreshTimeout)
		defer cancel()
		_, _ = h.runFlight(&discardResponseWriter{header: http.Header{}}, bgReq.WithContext(ctx), key, bucket, statusExpired, bg.stale, bg.flight, bg.generation, bg.stamps, true)
	}()
}

// runFlight executes one coalesced upstream fill or revalidation, foreground
// or background, releasing the fill slot, flight map entry, and any retained
// stale body file reference when done. For a foreground Range leader it returns
// either a ready rangedResponse to slice or a fallbackStatus to proxy the
// client's original Range request directly after fill resources are released.
func (h *Handler) runFlight(w http.ResponseWriter, r *http.Request, key string, bucket encodingMask, fetched string, stale *entry, f *flight, generation uint64, filling stamps, background bool) (*rangedResponse, string) {
	var clientHeader http.Header
	if !background {
		clientHeader = r.Header
	}
	st := &fill{
		key:        key,
		fetched:    fetched,
		bucket:     bucket,
		flight:     f,
		client:     clientHeader,
		method:     r.Method,
		clientCtx:  r.Context(),
		head:       !background && r.Method == http.MethodHead,
		ranged:     !background && r.Method == http.MethodGet && r.Header.Get("Range") != "",
		background: background,
		stale:      stale,
		dir:        h.cfg.Dir,
		maxBody:    h.cfg.MaxObjectBytes,
		budget:     &h.fillBytes,
		generation: generation,
		purges:     &h.generation,
		stamps:     filling,
	}
	// The origin's request outlives the leader's once the fill is live.
	originCtx, cancelOrigin := context.WithCancel(context.WithoutCancel(r.Context()))
	st.cancelOrigin = cancelOrigin
	stopWatch := context.AfterFunc(r.Context(), func() {
		if !st.liveStarted.Load() {
			cancelOrigin()
		}
	})
	defer func() {
		stopWatch()
		if st.live != nil {
			// fillLive owns the fill from here: its file, budget, flight
			// and the stale entry's file.
			return
		}
		cancelOrigin()
		if st.rangedResp != nil && st.rangedResp.body != nil {
			_ = st.rangedResp.body.Close()
			st.rangedResp.body = nil
		}
		// A temporary file the store did not take is removed, whether the
		// body was too long, purged, or cut off by a panic in the proxy, and
		// what the copy held of the fill budget is free again.
		if st.file != nil {
			st.discard()
		}
		st.release()
		f.settle(nil, "")
		if stale != nil {
			h.mu.Lock()
			h.releaseFileLocked(stale.file)
			h.unlock()
		}
	}()

	// The stored body must suit every client the key covers, so the upstream
	// sees one canonical encoding preference and never the client's own
	// validators or Range/If-Range headers; when revalidating an expired entry
	// with stored validators, send the stored entry's validators instead so the
	// origin can answer 304. A HEAD is filled with a GET, as Cloudflare fills
	// one (developers.cloudflare.com/cache/concepts/cache-behavior): the page
	// is stored, and decide sends the leader its header fields alone.
	out := r.Clone(context.WithValue(originCtx, fillKey{}, st))
	out.Method = http.MethodGet
	out.Header.Del("If-None-Match")
	out.Header.Del("If-Modified-Since")
	out.Header.Del("Range")
	out.Header.Del("If-Range")
	if stale != nil {
		if etag := strings.TrimSpace(stale.header.Get("ETag")); etag != "" {
			out.Header.Set("If-None-Match", etag)
			st.revalidating = true
		}
		if lm := strings.TrimSpace(stale.header.Get("Last-Modified")); lm != "" {
			out.Header.Set("If-Modified-Since", lm)
			st.revalidating = true
		}
	}
	out.Header.Set("Accept-Encoding", bucketAcceptHeaders[bucket])
	h.proxy.ServeHTTP(&teeWriter{ResponseWriter: w, st: st}, out)
	if st.live != nil {
		h.serveLive(w, r, st.live, st.liveBody, fetched, false)
		return nil, ""
	}
	if st.rangedResp != nil {
		rr := st.rangedResp
		st.rangedResp = nil
		return rr, ""
	}
	if st.fallbackStatus != "" {
		if stale != nil {
			h.evictIfSame(key, stale, generation)
		}
		return nil, st.fallbackStatus
	}
	if st.handledInDecide {
		return nil, ""
	}
	if e := st.entry(h.cfg.Now()); e != nil && h.storeForFlight(e, generation, false, f) {
		f.settle(e, statusHit)
		return nil, ""
	}
	if stale != nil {
		h.evictIfSame(key, stale, generation)
	}
	return nil, ""
}

// discardResponseWriter discards response output for asynchronous background
// refreshes while allowing teeWriter to capture the upstream body.
type discardResponseWriter struct {
	header http.Header
}

func (d *discardResponseWriter) Header() http.Header         { return d.header }
func (d *discardResponseWriter) WriteHeader(int)             {}
func (d *discardResponseWriter) Write(p []byte) (int, error) { return len(p), nil }

// decide is the ReverseProxy's ModifyResponse: for a leader's fetch it
// decides whether to keep the response, handles conditional 304 revalidation
// and stale-if-error 5xx interception, and releases waiters at once when
// nothing is stored. A leader whose own validators match the response gets a
// 304, as the app would have sent it, and a HEAD leader the header fields
// alone; either way a kept body is read into the store here, since the leader
// is sent none of it, and one not kept is not read at all.
func (h *Handler) decide(resp *http.Response) error {
	st, _ := resp.Request.Context().Value(fillKey{}).(*fill)
	if st == nil {
		if status, _ := resp.Request.Context().Value(fallbackStatusKey{}).(string); status != "" {
			resp.Header.Set(StatusHeader, status)
		}
		return nil
	}
	now := h.cfg.Now()
	if resp.StatusCode == http.StatusNotModified && st.revalidating && st.stale != nil {
		return h.handleNotModified(resp, st, now)
	}
	if isStaleIfErrorStatus(resp.StatusCode) && st.stale != nil && st.stale.canServeSIE(now) {
		return errServeStaleIfError
	}
	pol, status := responsePolicyAt(resp.StatusCode, resp.Header, now)
	// Never store an upstream 206 Partial Content under the un-ranged resource
	// key: partial bytes must not poison full 200 hits or other byte ranges.
	cacheable := pol.ttl > 0 && resp.StatusCode != http.StatusPartialContent && resp.ContentLength <= h.cfg.MaxObjectBytes
	// Never store a response whose Content-Encoding is unsupported, multi-coded,
	// or outside the fill bucket's accepted codings (cross-encoding poisoning
	// guard, w2/m769).
	if cacheable && !codingFitsBucket(resp.Header, st.bucket) {
		cacheable = false
		status = statusBypass
	}
	// An announced length takes its share of the fill budget before the first
	// byte. Without room the response passes through unkept, a miss, as when
	// every fill slot is busy.
	if cacheable && !st.reserve(resp.ContentLength) {
		cacheable = false
		status = st.fetched
	}
	if cacheable {
		st.keep, st.policy, st.status, st.header = true, pol, resp.StatusCode, resp.Header.Clone()
		status = st.fetched
	} else {
		if status == "" {
			status = statusDynamic
		}
		st.flight.settle(nil, "")
	}
	resp.Header.Set(StatusHeader, status)
	unmodified := !st.background && notModified(st.client, resp.StatusCode, resp.Header)
	if unmodified || st.head || st.background {
		answerWithoutBody(resp, st, unmodified)
		return nil
	}
	if cacheable && h.startLive(resp, st) {
		return errServeLive
	}
	if !st.ranged {
		return nil
	}
	if cacheable && resp.StatusCode == http.StatusOK {
		return h.handleRangedFill(resp, st)
	}
	if !cacheable && (resp.StatusCode == http.StatusOK || resp.StatusCode == http.StatusPartialContent) {
		// Abort the full-body fill without draining and proxy the client's
		// original Range request directly to upstream.
		_ = resp.Body.Close()
		resp.Body = http.NoBody
		st.fallbackStatus = status
		return errProxyOriginalRange
	}
	return nil
}

// answerWithoutBody sends a leader that is answered no body (a 304 to its own
// validators, a HEAD) or none at all (a background refresh) the header fields
// alone, reading a kept body into the store first, since the leader is sent
// none of it.
func answerWithoutBody(resp *http.Response, st *fill, unmodified bool) {
	if st.keep {
		// The limit stops reading a body that overflows: nothing is stored.
		if _, err := io.Copy(st, io.LimitReader(resp.Body, st.maxBody+1)); err != nil {
			st.discard()
		}
	}
	_ = resp.Body.Close()
	resp.Body = http.NoBody
	if unmodified {
		resp.StatusCode, resp.ContentLength = http.StatusNotModified, 0
		notModifiedHeader(resp.Header)
	}
}

// handleRangedFill buffers a cacheable 200 OK fill (up to MaxObjectBytes),
// stores it and settles waiting followers, then hands the opened entry back to
// runFlight to slice the leader's requested Range response. If an unannounced
// body exceeds MaxObjectBytes or the fill budget, or a purge races mid-fill, it
// aborts without draining and falls back to proxying the client's original
// Range request.
func (h *Handler) handleRangedFill(resp *http.Response, st *fill) error {
	_, copyErr := io.Copy(st, io.LimitReader(resp.Body, st.maxBody+1))
	_ = resp.Body.Close()
	resp.Body = http.NoBody
	if copyErr != nil {
		st.discard()
		return copyErr
	}
	if st.discarded {
		st.fallbackStatus = statusDynamic
		if st.purges.Load() != st.generation || st.overBudget {
			st.fallbackStatus = st.fetched
		}
		return errProxyOriginalRange
	}
	e := st.entry(h.cfg.Now())
	if e == nil {
		st.fallbackStatus = statusDynamic
		return errProxyOriginalRange
	}
	// Open the body file before h.store can unlink it (e.g. concurrent purge
	// or MaxBytes rejection) so the open fd stays readable for the leader.
	body, openErr := openBody(e)
	if openErr != nil {
		if e.file != "" {
			_ = os.Remove(e.file)
		}
		st.flight.settle(nil, "")
		return openErr
	}
	if h.storeForFlight(e, st.generation, false, st.flight) {
		st.flight.settle(e, statusHit)
	} else {
		st.flight.settle(nil, "")
		if st.stale != nil {
			h.evictIfSame(st.key, st.stale, st.generation)
		}
	}
	st.handledInDecide = true
	st.rangedResp = &rangedResponse{entry: e, body: body, status: st.fetched}
	return errRangeReady
}

// handleNotModified processes an upstream 304 Not Modified response for a
// conditional revalidation: it merges headers per RFC 9111 §3.2, refreshes the
// stored entry in place without re-writing the body file (or evicts if the 304
// opted out), and rewrites resp for the client with CF-Cache-Status:
// REVALIDATED.
func (h *Handler) handleNotModified(resp *http.Response, st *fill, now time.Time) error {
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	_ = resp.Body.Close()
	resp.Body = http.NoBody

	merged := mergeNotModifiedHeaders(st.stale.header, resp.Header)
	pol, _ := responsePolicyAt(st.stale.status, merged, now)
	// The 304 carries no representation, so a Content-Encoding it names can
	// never describe the stored bytes: refreshing or answering with it would
	// relabel those bytes for the wrong codec (w2/m769 poisoning guard).
	// Only a match keeps the stored labeling byte-true.
	if pol.ttl > 0 && codingFitsBucket(merged, st.bucket) && sameContentEncoding(st.stale.header, merged) {
		refreshed := newEntry(st.key, st.stale.status, merged, st.stale.body, st.stale.file, st.stale.size, now, pol)
		refreshed.stamps = st.stamps
		if h.storeForFlight(refreshed, st.generation, refreshed.file != "", st.flight) {
			st.flight.settle(refreshed, statusHit)
		} else {
			st.flight.settle(nil, "")
		}
	} else {
		h.evictIfSame(st.key, st.stale, st.generation)
		st.flight.settle(nil, "")
		// Answer the leader from the stored labeling: the bytes served are
		// the stale's, whatever the 304 claimed.
		if ce, ok := st.stale.header["Content-Encoding"]; ok {
			merged["Content-Encoding"] = slices.Clone(ce)
		} else {
			merged.Del("Content-Encoding")
		}
	}
	st.handledInDecide = true
	if st.background {
		return nil
	}

	resp.Header = merged.Clone()
	resp.Header.Set(StatusHeader, statusRevalidated)
	resp.TransferEncoding = nil
	if notModified(st.client, st.stale.status, resp.Header) {
		resp.StatusCode, resp.ContentLength = http.StatusNotModified, 0
		notModifiedHeader(resp.Header)
		return nil
	}
	if st.ranged && st.stale.status == http.StatusOK {
		body, err := openBody(st.stale)
		if err != nil {
			return err
		}
		respEntry := &entry{
			status: st.stale.status,
			header: merged,
			body:   st.stale.body,
			file:   st.stale.file,
			size:   st.stale.size,
		}
		st.rangedResp = &rangedResponse{entry: respEntry, body: body, status: statusRevalidated}
		return errRangeReady
	}
	if st.stale.status == http.StatusNoContent {
		resp.StatusCode, resp.ContentLength = http.StatusNoContent, 0
		resp.Header.Del("Content-Length")
		return nil
	}
	resp.StatusCode = st.stale.status
	resp.Header.Set("Content-Length", strconv.FormatInt(st.stale.size, 10))
	resp.ContentLength = st.stale.size
	if st.head {
		return nil
	}
	if st.stale.file != "" {
		// st.stale.file is retained in h.fileRefs for the duration of runFlight,
		// so concurrent eviction or Purge cannot unlink it before Open.
		body, err := os.Open(st.stale.file)
		if err != nil {
			return err
		}
		resp.Body = body
		return nil
	}
	resp.Body = io.NopCloser(bytes.NewReader(st.stale.body))
	return nil
}

// handleProxyError serves the retained stale entry on upstream 500/502/503/504
// or transport errors when stale-if-error applies (RFC 5861 §4), settling
// waiting followers with STALE too; otherwise it answers 502 Bad Gateway.
func (h *Handler) handleProxyError(rw http.ResponseWriter, out *http.Request, err error) {
	if errors.Is(err, errRangeReady) || errors.Is(err, errProxyOriginalRange) || errors.Is(err, errServeLive) {
		return
	}
	st, _ := out.Context().Value(fillKey{}).(*fill)
	if st != nil && st.stale != nil && st.stale.canServeSIE(h.cfg.Now()) &&
		(errors.Is(err, errServeStaleIfError) || st.background || st.clientCtx.Err() == nil) {
		st.handledInDecide = true
		st.flight.settle(st.stale, statusStale)
		if st.background {
			return
		}
		if tw, ok := rw.(*teeWriter); ok {
			rw = tw.ResponseWriter
		}
		if body, openErr := openBody(st.stale); openErr == nil {
			h.writeEntryWithStatus(rw, st.method, st.client, st.stale, body, statusStale)
			return
		}
	}
	if st != nil {
		st.flight.settle(nil, "")
	}
	if out.Context().Err() == nil {
		rw.WriteHeader(http.StatusBadGateway)
	}
}

// isStaleIfErrorStatus reports whether code is one of the RFC 5861 §4 error
// statuses eligible for stale-if-error fallback.
func isStaleIfErrorStatus(code int) bool {
	switch code {
	case http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout:
		return true
	}
	return false
}

// mergeNotModifiedHeaders merges updated headers from an upstream 304 Not
// Modified response into a clone of the stored entry's headers per RFC 9111
// §3.2, skipping hop-by-hop headers, Content-Length, and CF-Cache-Status.
func mergeNotModifiedHeaders(stored, incoming http.Header) http.Header {
	merged := stored.Clone()
	merged.Del("Age")
	merged.Del(StatusHeader)
	connSkip := map[string]bool{}
	for _, v := range incoming.Values("Connection") {
		for field := range strings.SplitSeq(v, ",") {
			if name := http.CanonicalHeaderKey(strings.TrimSpace(field)); name != "" {
				connSkip[name] = true
			}
		}
	}
	for k, vs := range incoming {
		ck := http.CanonicalHeaderKey(k)
		if isHopByHopHeader(ck) || connSkip[ck] || ck == "Content-Length" || ck == http.CanonicalHeaderKey(StatusHeader) {
			continue
		}
		merged[ck] = slices.Clone(vs)
	}
	return merged
}

func isHopByHopHeader(canonicalName string) bool {
	switch canonicalName {
	case "Connection",
		"Keep-Alive",
		"Proxy-Authenticate",
		"Proxy-Authorization",
		"Proxy-Connection",
		"Te",
		"Trailer",
		"Transfer-Encoding",
		"Upgrade":
		return true
	}
	return false
}

// notModified reports whether a GET or HEAD carrying reqHeader is answered 304
// Not Modified by a response with status and header, as RFC 9110 §13.2.2
// orders the validators: If-None-Match by weak comparison, and, only without
// it, If-Modified-Since against Last-Modified. Only a 2xx is ever replaced
// (§13.2.1).
func notModified(reqHeader http.Header, status int, header http.Header) bool {
	if status < 200 || status > 299 {
		return false
	}
	if inm := strings.Join(reqHeader.Values("If-None-Match"), ","); inm != "" {
		return NoneMatch(inm, header.Get("ETag"))
	}
	ims := reqHeader.Values("If-Modified-Since")
	if len(ims) != 1 {
		return false
	}
	since, err := http.ParseTime(ims[0])
	if err != nil {
		return false
	}
	modified, err := http.ParseTime(header.Get("Last-Modified"))
	return err == nil && !modified.After(since)
}

// NoneMatch reports whether an If-None-Match value is "*" or names etag by weak
// comparison (RFC 9110 §8.8.3.2, §13.1.2), scanning entity-tags as net/http's
// file server does: an entity-tag may hold a comma, and a malformed one
// (unquoted, unterminated, or holding a byte etagc excludes) ends the value.
// A request's field lines are one list: join them with commas (§5.3).
func NoneMatch(tags, etag string) bool {
	etag = strings.TrimPrefix(etag, "W/")
	for {
		tags = strings.TrimLeft(tags, " \t,")
		if tags == "" {
			return false
		}
		if tags[0] == '*' {
			return true
		}
		tag, rest, ok := cutOpaqueTag(strings.TrimPrefix(tags, "W/"))
		if !ok {
			return false
		}
		if tag == etag {
			return true
		}
		tags = rest
	}
}

// cutOpaqueTag splits s after the quoted opaque-tag it starts with: a DQUOTE,
// etagc bytes (%x21 / %x23-7E / obs-text, RFC 9110 §8.8.3) and a DQUOTE.
func cutOpaqueTag(s string) (tag, rest string, ok bool) {
	if !strings.HasPrefix(s, `"`) {
		return "", "", false
	}
	for i := 1; i < len(s); i++ {
		switch c := s[i]; {
		case c == '"':
			return s[:i+1], s[i+1:], true
		case c != 0x21 && (c < 0x23 || c > 0x7e) && c < 0x80:
			return "", "", false
		}
	}
	return "", "", false
}

// notModifiedHeader trims a 2xx's header to its 304's, as net/http's file
// server does (RFC 9110 §15.4.5): no representation metadata beyond what
// updates the client's stored copy, so Last-Modified stays only without an
// ETag.
func notModifiedHeader(header http.Header) {
	header.Del("Content-Type")
	header.Del("Content-Length")
	header.Del("Content-Encoding")
	if header.Get("ETag") != "" {
		header.Del("Last-Modified")
	}
}

// upstreamAge is the Age the upstream gave a response (RFC 9111 §5.1): none,
// or one that is not a count of seconds, is zero, and one too large counts as
// 2^31 - 1 seconds (§1.2.2).
func upstreamAge(header http.Header) time.Duration {
	d, _ := parseDeltaSeconds(strings.TrimSpace(header.Get("Age")))
	return d
}

// ResponseTTL is the response half of Render's rules for an answer with code
// and header: how long to keep it, and the status to report when it is not
// kept. The static server reads it too, for a static site's files (w4/m703).
func ResponseTTL(code int, header http.Header) (time.Duration, string) {
	return responseTTLAt(code, header, time.Now())
}

func responseTTLAt(code int, header http.Header, now time.Time) (time.Duration, string) {
	pol, status := responsePolicyAt(code, header, now)
	return pol.ttl, status
}

func responsePolicyAt(code int, header http.Header, now time.Time) (responsePolicy, string) {
	// 1xx, 5xx (never cached regardless of Cache-Control), 304 (must never be
	// stored standalone), and 401 (authentication challenge) always bypass.
	if code < 200 || code >= 500 || code == http.StatusNotModified || code == http.StatusUnauthorized {
		return responsePolicy{}, statusBypass
	}
	if len(header.Values("Set-Cookie")) > 0 {
		return responsePolicy{}, statusBypass
	}
	for _, v := range header.Values("Vary") {
		for field := range strings.SplitSeq(v, ",") {
			if f := strings.TrimSpace(field); f != "" && !strings.EqualFold(f, "Accept-Encoding") {
				return responsePolicy{}, statusBypass
			}
		}
	}
	if ct, _, _ := mime.ParseMediaType(header.Get("Content-Type")); ct == "text/event-stream" {
		return responsePolicy{}, statusDynamic
	}

	cdn := parseCacheControl(header.Values("CDN-Cache-Control"))
	active := cdn
	var cc cacheDirectives
	if !cdn.hasControl() {
		cc = parseCacheControl(header.Values("Cache-Control"))
		active = cc
	}
	if active.disablesCache() {
		return responsePolicy{}, statusBypass
	}

	pol := responsePolicy{
		staleWhileRevalidate: active.staleWhileRevalidate,
		staleIfError:         active.staleIfError,
		mustRevalidate:       active.mustRevalidate,
	}
	if !cdn.hasControl() {
		if cdn.hasSWR {
			pol.staleWhileRevalidate = cdn.staleWhileRevalidate
		}
		if cdn.hasSIE {
			pol.staleIfError = cdn.staleIfError
		}
		if cdn.mustRevalidate {
			pol.mustRevalidate = true
		}
	}

	if ttl, ok := active.freshness(); ok {
		if ttl <= 0 || !statusAllowsExplicitCache(code, active.public) {
			return responsePolicy{}, statusBypass
		}
		pol.ttl = ttl
		return pol, ""
	}

	if ttl, ok := parseExpires(header, now); ok {
		// Only the governing header's public counts: reaching here means
		// CDN-Cache-Control carries no opt-out or freshness, so Cache-Control
		// governs (active == cc) and a TTL-less CDN-Cache-Control (e.g. bare
		// "public") stays inert, as in the max-age branch above.
		if ttl <= 0 || !statusAllowsExplicitCache(code, active.public) {
			return responsePolicy{}, statusBypass
		}
		pol.ttl = ttl
		return pol, ""
	}

	if ttl := defaultTTL(code); ttl > 0 {
		pol.ttl = ttl
		return pol, ""
	}
	return responsePolicy{}, statusBypass
}

// statusAllowsExplicitCache reports whether a response with status code
// (already filtered to 200..499 excluding 304 and 401) may be cached when an
// explicit positive freshness lifetime is present. Default-cacheable statuses
// and RFC 9110/9111 cacheable statuses require only explicit freshness; other
// non-5xx statuses (such as 403 or 429) require an explicit public directive
// per RFC 9111 §3.
func statusAllowsExplicitCache(code int, public bool) bool {
	if defaultTTL(code) > 0 {
		return true
	}
	switch code {
	case http.StatusNonAuthoritativeInfo,
		http.StatusNoContent,
		http.StatusMultipleChoices,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect,
		http.StatusMethodNotAllowed,
		http.StatusRequestURITooLong:
		return true
	}
	return public
}

// teeWriter passes a leader's response through and gives its fill a copy of
// the body.
type teeWriter struct {
	http.ResponseWriter
	st *fill
}

func (t *teeWriter) Write(p []byte) (int, error) {
	_, _ = t.st.Write(p)
	return t.ResponseWriter.Write(p)
}

func (t *teeWriter) Flush() {
	if f, ok := t.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (t *teeWriter) Unwrap() http.ResponseWriter { return t.ResponseWriter }

// store keeps e, fetched under generation, unless it is larger than the
// cache's bounds; a newly created body file it does not keep it removes
// (reusedFile=true means the caller's fill holds a fileRefs count on e.file).
// It reports whether e answers the requests waiting on its fill: not when a
// purge came after the fetch began (nothing is kept then), and not when its
// body file is gone.
func (h *Handler) store(e *entry, generation uint64, reusedFile bool) bool {
	return h.storeForFlight(e, generation, reusedFile, nil)
}

func (h *Handler) storeForFlight(e *entry, generation uint64, reusedFile bool, f *flight) bool {
	e.stored = h.cfg.Now()
	h.writeMeta(e)
	h.mu.Lock()
	defer h.unlock()
	if f != nil {
		defer f.detachLocked()
	}
	if generation != h.generation.Load() {
		h.discardLocked(e, reusedFile)
		return false
	}
	if old, ok := h.entries[e.key]; ok {
		h.removeLocked(old)
	}
	size, index := h.charge(e)
	if !h.within(size, index) {
		h.discardLocked(e, reusedFile)
		return e.file == ""
	}
	// Entries past their retention deadline leave first from the cold end,
	// whether or not their key is ever asked for again; then the least
	// recently used entries make room.
	now := h.cfg.Now()
	for el := h.lru.Back(); el != nil && !el.Value.(*entry).isRetainable(now); el = h.lru.Back() {
		h.removeLocked(el)
	}
	for !h.within(h.size+size, h.index+index) && h.lru.Len() > 0 {
		h.removeLocked(h.lru.Back())
	}
	h.entries[e.key] = h.lru.PushFront(e)
	h.size += size
	h.index += index
	h.retainFileLocked(e.file)
	return true
}

// discardLocked removes the files of e, an entry that is not stored: its
// metadata file, and its body file too unless reusedFile says another holder
// keeps it.
func (h *Handler) discardLocked(e *entry, reusedFile bool) {
	if reusedFile {
		h.unlinkMetaLocked(e)
		return
	}
	h.unlinkLocked(e)
}

func (h *Handler) removeLocked(el *list.Element) {
	e := el.Value.(*entry)
	h.lru.Remove(el)
	delete(h.entries, e.key)
	size, index := h.charge(e)
	h.size -= size
	h.index -= index
	h.releaseFileLocked(e.file)
	h.unlinkMetaLocked(e)
}

// within reports whether size bytes against MaxBytes and index bytes against
// MaxIndexBytes fit the cache's bounds.
func (h *Handler) within(size, index int64) bool {
	return size <= h.cfg.MaxBytes && (h.cfg.Dir == "" || index <= h.cfg.MaxIndexBytes)
}

// diskBlock is the allocation unit a body file is charged in: the kubelet
// measures an emptyDir's use by the blocks its files hold, so a small body
// costs a whole block of the volume's size limit.
const diskBlock = 4096

// charge is what e is charged against the cache's two bounds, so store and
// removeLocked agree. In memory everything e holds counts against MaxBytes,
// and there is no index bound; on disk MaxBytes is charged the blocks its body
// file takes, and a persisting cache's metadata file one more, and
// MaxIndexBytes the metadata kept in memory.
func (h *Handler) charge(e *entry) (size, index int64) {
	if h.cfg.Dir == "" {
		return entryCost(e), 0
	}
	size = (e.size + diskBlock - 1) / diskBlock * diskBlock
	if h.cfg.Persist {
		size += diskBlock
	}
	return size, metaCost(e) + int64(len(e.file)) + int64(len(e.meta))
}

// entryOverhead is the fixed cost charged for an entry's own structure, beyond
// its body, key and headers: the list element, the two map slots, the entry and
// the cloned header map. It was measured at about 756 bytes per entry (w21/m394
// t015, R25-06) and is rounded up. Charging it makes the byte budget bound how
// many entries the cache holds too, so a flood of unique tiny 404s cannot
// exhaust the process's memory behind an honest-looking byte count.
const entryOverhead = 1024

// entryCost is what an entry held in memory is charged against the byte
// budget: everything the cache keeps for it.
func entryCost(e *entry) int64 {
	// Capacity, not length: the body comes from a bytes.Buffer, whose spare
	// capacity stays allocated while the entry lives.
	return int64(cap(e.body)) + metaCost(e)
}

// metaCost is what an entry's metadata costs in memory: its key, its header
// and its own structure.
func metaCost(e *entry) int64 {
	cost := int64(len(e.key)) + entryOverhead
	for name, values := range e.header {
		cost += int64(len(name))
		for _, value := range values {
			cost += int64(len(value))
		}
	}
	return cost
}

// writeEntryWithStatus answers a request from a stored page: 304 Not Modified
// when reqHeader's validators match it, a byte-range 206/416 when GET carries
// a valid Range (and matching If-Range) for a 200 entry, or the full page
// otherwise. Every answer carries cacheStatus in CF-Cache-Status and the page's
// Age, in place of any it was stored with (RFC 9111 §4, §5.1). body is the
// page's open body file, when it has one; writeEntryWithStatus closes it.
func (h *Handler) writeEntryWithStatus(w http.ResponseWriter, method string, reqHeader http.Header, e *entry, body *os.File, cacheStatus string) {
	h.writeEntry(w, method, reqHeader, e, body, cacheStatus, true)
}

func (h *Handler) writeEntry(w http.ResponseWriter, method string, reqHeader http.Header, e *entry, body *os.File, cacheStatus string, withAge bool) {
	var src io.ReaderAt
	if body != nil {
		defer func() { _ = body.Close() }()
		src = body
	}
	_ = h.writeEntryFrom(w, method, reqHeader, e, src, cacheStatus, withAge)
}

// entryHeader sets w's header fields to e's, with cacheStatus in
// CF-Cache-Status, and returns them.
func entryHeader(w http.ResponseWriter, e *entry, cacheStatus string) http.Header {
	header := w.Header()
	for k, vs := range e.header {
		header[k] = append([]string(nil), vs...)
	}
	header.Set(StatusHeader, cacheStatus)
	return header
}

// writeEntryFrom is writeEntry over any body that can be read at an offset,
// including one still being filled (live.go). It returns the error that cut
// the body short, if any, after the header went out.
func (h *Handler) writeEntryFrom(w http.ResponseWriter, method string, reqHeader http.Header, e *entry, body io.ReaderAt, cacheStatus string, withAge bool) error {
	header := entryHeader(w, e, cacheStatus)
	if withAge {
		header.Set("Age", strconv.FormatInt(int64(max(h.cfg.Now().Sub(e.born), 0)/time.Second), 10))
	}
	if notModified(reqHeader, e.status, header) {
		notModifiedHeader(header)
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	if method == http.MethodGet {
		if handled, err := writeRangeResponse(w, reqHeader, e, body); handled {
			return err
		}
	}
	if e.status == http.StatusNoContent {
		header.Del("Content-Length")
		w.WriteHeader(e.status)
		return nil
	}
	header.Set("Content-Length", strconv.FormatInt(e.size, 10))
	w.WriteHeader(e.status)
	switch {
	case method == http.MethodHead:
	case body != nil:
		// A stored file was opened before any eviction could unlink it, and
		// an open file stays readable after its name is gone.
		if f, ok := body.(*os.File); ok {
			_, err := io.Copy(w, f)
			return err
		}
		buf := proxyBuffers.Get()
		defer proxyBuffers.Put(buf)
		_, err := io.CopyBuffer(w, io.NewSectionReader(body, 0, e.size), buf)
		return err
	default:
		_, err := w.Write(e.body)
		return err
	}
	return nil
}
