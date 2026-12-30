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

// Package staticserver is the shared static-site origin proxy (w1/m21): one
// always-on HTTP server, behind Traefik, that serves every static_site App's
// built output from the object-store origin. It dispatches by request Host to
// the App's current revision prefix, fetches objects with signed GETs (the
// bucket stays private), and applies the App's edge rules — redirects/rewrites
// (Spec.Routes, Render's /routes) and custom response headers (Spec.Headers,
// Render's /headers) — plus index.html defaulting and SPA fallback. Objects are
// cached in memory or on the pod's disk (cache.go): a revision prefix is
// immutable, so a hit is never stale, and caching keeps egress inside the
// object store's fair-use budget. Replicas route each path to the one that
// caches it (peers.go), so the pool fetches it once.
//
// The handler is decoupled from Kubernetes and S3 via two seams — Resolver
// (host → Site) and Origin (key → bytes) — so the edge-rule behavior is unit
// tested with fakes (staticserver_test.go); the real wiring lives in resolver.go
// (a controller-runtime cache over static_site Apps, read through the App view
// in crd.go, which is no API, so controller-gen renders no CRD from this
// package) and s3origin.go.
// +kubebuilder:skip
package staticserver

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"mime"
	"net/http"
	"net/url"
	"path"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/sync/semaphore"
	"golang.org/x/sync/singleflight"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
	"github.com/bex-co/bex/lego/operator/internal/identity"
	"github.com/bex-co/bex/lego/operator/internal/notserving"
	"github.com/bex-co/bex/lego/types/netutil"
	"github.com/bex-co/bex/lego/types/routepattern"
)

// ErrNotFound is what an Origin returns when the requested key does not exist.
var ErrNotFound = errors.New("staticserver: object not found")

// ErrOverloaded is returned when the origin-fetch admission gate is at capacity;
// the handler sheds it as 503 rather than buffering unbounded misses (finding 12).
var ErrOverloaded = errors.New("staticserver: origin fetch capacity reached")

// maxOriginObjectBytes bounds a single origin object read into memory. Generous
// for real static assets, far below the pod memory budget. A larger object is
// never held whole (codex-security #10): it streams from the store per request
// (stream.go, w6/m737), as Render serves a file of any size.
const maxOriginObjectBytes = 32 << 20 // 32 MiB

// DefaultCacheBytes is the default in-memory object cache budget (main.go may
// override it via BEX_STATIC_CACHE_BYTES).
const DefaultCacheBytes = 256 << 20 // 256 MiB

// With a cache directory (BEX_STATIC_CACHE_DIR, UseDiskCache) the bodies are
// files within DefaultCacheDiskBytes (BEX_STATIC_CACHE_DISK_BYTES), and only
// the cache's index stays in memory, within DefaultCacheIndexBytes
// (BEX_STATIC_CACHE_INDEX_BYTES): a few hundred bytes an entry, so about
// 200,000 entries (w37/m1135).
const (
	DefaultCacheDiskBytes  = 4 << 30   // 4 GiB
	DefaultCacheIndexBytes = 128 << 20 // 128 MiB
)

// defaultMaxLiveBodyBytes bounds the summed size of response bodies held live
// while being written to clients. The fetch gate releases its reservation when
// the origin read completes, but the fetched body stays allocated until the
// response write finishes — and a cache entry can be evicted mid-write, taking
// the body out of cache accounting — so distinct large objects served to slow
// clients need their own budget. Weighted by actual body size; on exhaustion
// the handler sheds with 503 rather than writing past the budget. Encodes
// lease their working set from it too (encoding.go).
//
// Aggregate memory budget (codex-security round 18, w37/m1134): the three
// independent ceilings must sum well below the 2 GiB pod limit in
// config/staticserver/deployment.yaml:
//
//	cache            256 MiB  (DefaultCacheBytes; a disk cache's index
//	                           takes DefaultCacheIndexBytes, 128 MiB)
//	live bodies      384 MiB  (defaultMaxLiveBodyBytes)
//	fetch bytes      384 MiB  (defaultMaxInflightBytes, fetchgate.go)
//	─────────────────────────
//	worst case     1024 MiB = 50% of the 2 GiB cgroup limit
//
// leaving ~1 GiB for the bodies of unknown length that io.ReadAll grows, the
// Go runtime/GC (further softened by GOMEMLIMIT=1500MiB), the S3 SDK, and the
// resolver. budget_test.go asserts this invariant so a knob bump trips CI.
// A streamed object (above maxOriginObjectBytes) holds no body: each of the
// defaultMaxStreams streams holds one copy buffer and its two connections'
// buffers, a few MiB in all (stream.go).
const defaultMaxLiveBodyBytes = 384 << 20 // 384 MiB

// Object is a fetched origin object.
type Object struct {
	Body        []byte
	ContentType string // from the origin; may be empty (then inferred from extension)
	// Open marks an object larger than maxOriginObjectBytes, which the origin
	// returns without its Body: Open reads its bytes start through end
	// (inclusive) from the store, for one response (stream.go, w6/m737).
	Open func(ctx context.Context, start, end int64) (io.ReadCloser, error)
	// Size is a streamed or a filed object's length in bytes.
	Size int64
	// StoreETag is the store's entity tag of a streamed object, from which
	// its served ETag is derived (streamETag); empty when the store sent none.
	StoreETag string
	// LastModified is the store's upload time of the object, sent as its
	// Last-Modified (setFileHeaders). A deploy writes every file under a new
	// revision prefix, so it is the file's own upload time in that deploy, as
	// on Render (w6/208). Zero when the store sent none.
	LastModified time.Time
	// etag is the strong validator over Body, set by Handler.get when the
	// object is fetched (w4/341); a cached object is hashed once for all its
	// revalidations.
	etag string
	// fetched is when the store sent the object (UnixNano: every entry of
	// the cache's index holds one), a cached one's age (edgeRevalidated).
	fetched int64
	// cached marks an object get read from the cache rather than fetched
	// for this request (cachestatus.go). The cache never stores it set.
	cached bool
	// negative marks a cached confirmed miss. A revision prefix is immutable,
	// so "this key does not exist" is as permanent as any object within the
	// revision — caching it keeps the lookup-before-rules order (w4/m94) from
	// re-asking the origin for the same SPA deep link or redirect path on
	// every request, and from letting those misses exhaust the per-site fetch
	// slots real objects need.
	negative bool
	// file holds the body of an object the cache keeps on disk (cache.go),
	// opened for the one request that read it, which closes it once it is
	// answered (requestFiles). Body is then empty.
	file *cachedFile
	// manifest is a revision's manifest, read from its manifest key
	// (manifest.go). The cache keeps it in memory.
	manifest *manifestIndex
}

// size is the length of obj's bytes, buffered, filed or streamed.
func (obj Object) size() int64 {
	if obj.Open != nil || obj.file != nil {
		return obj.Size
	}
	return int64(len(obj.Body))
}

// reader reads a buffered body, or a filed one from its file.
func (obj Object) reader() io.ReadSeeker {
	if obj.file != nil {
		return &fileBody{SectionReader: io.NewSectionReader(obj.file, 0, obj.Size)}
	}
	return bytes.NewReader(obj.Body)
}

// Origin fetches objects from the static-site object store by key.
type Origin interface {
	// Get returns the object at key, or ErrNotFound if it does not exist.
	Get(ctx context.Context, key string) (Object, error)
}

// headOrigin is an Origin that can read an object past maxOriginObjectBytes
// by its metadata alone (S3Origin.Head), which the handler asks for once a
// revision's manifest lists the object past that bound (Handler.read).
type headOrigin interface {
	// Head returns what Get would, without starting a body it would not
	// read.
	Head(ctx context.Context, key string) (Object, error)
}

// Site is the serving config for one static_site App, keyed by request host.
type Site struct {
	AppID    string         // the App's name, the first key segment when Prefix is empty
	Revision string         // last key segment (e.g. "rev-7"); immutable per revision
	Prefix   string         // full object-key prefix including trailing slash when known
	Routes   []StaticRoute  // ordered redirect/rewrite rules
	Headers  []StaticHeader // custom response headers by path
	// Incarnation is the App's UID. Object keys restart at rev-1 when a site is
	// deleted and recreated under its name, so the cache keys by it too
	// (cacheKey, w8/146).
	Incarnation string
	// Unavailable marks a published site that is suspended in the last
	// snapshot. Its host stays known so a request reaching the static-server
	// across the suspend/resume Ingress handoff reads the suspended page
	// (w4/669), never the unknown-host 404 that says the site is gone
	// (w4/307). It serves no site bytes.
	Unavailable bool
	// PlatformSuspended distinguishes a platform suspension (x-render-routing:
	// suspend, cf-cache-status: DYNAMIC) from an owner suspension
	// (suspend-by-user, BYPASS to GET/HEAD) while Unavailable is true (w4/755).
	PlatformSuspended bool
	// NoSPAFallback is Render's miss handling (w8/183): a path that matches no
	// file and no rule answers 404 with the site's own /404.html when it has
	// one. Unset, a site keeps the implicit single-page-app fallback it was
	// created with (ADR029 § Default SPA fallback); the resolver sets it for
	// sites created on or after SPAFallbackCutoff.
	NoSPAFallback bool
	// PlatformHost marks the site's own `<slug>.<BEX_BASE_DOMAIN>` host, as
	// against a custom domain. Render sends its static-site HSTS default only
	// on the onrender.com host, where it replaces the site's own HSTS rule; a
	// custom domain carries the site's rule or no HSTS (w6/206). The resolver
	// sets it per host.
	PlatformHost bool
}

// SPAFallbackCutoff is when the static server stopped serving a site's root
// index.html with 200 for every extension-less miss (w8/183). Render answers a
// miss with 404 and the site's 404.html, and client-side routing is an explicit
// `/* → /index.html` rewrite. Sites created before it keep the implicit
// fallback, so a deploy never turns a running single-page app's deep links into
// 404s; they opt in by adding the rewrite.
var SPAFallbackCutoff = time.Date(2026, time.October, 23, 0, 0, 0, 0, time.UTC)

// revisionPrefix is the object-key prefix of the revision s serves, with its
// trailing slash.
func (s Site) revisionPrefix() string {
	prefix := s.Prefix
	if prefix == "" {
		prefix = s.AppID + "/" + s.Revision + "/"
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix
}

// keyFor is the object-store key for a site-relative request path.
func (s Site) keyFor(reqPath string) string {
	return s.revisionPrefix() + strings.TrimPrefix(reqPath, "/")
}

// cacheKey is the cache's key for a site-relative path: the object key under
// the App's incarnation, so a recreated site never reads its predecessor's
// cached bytes, misses or encodings for a reused revision key.
func (s Site) cacheKey(reqPath string) string {
	return s.cacheKeyOf(s.keyFor(reqPath))
}

// cacheKeyOf is the cache's key for an object key of s.
func (s Site) cacheKeyOf(key string) string {
	return s.Incarnation + "\x00" + key
}

// Resolver maps a request host to its Site config.
type Resolver interface {
	// Resolve returns the Site for host, or ok=false when no static_site App
	// serves that host.
	Resolve(host string) (Site, bool)
}

// Handler is the static-site origin proxy. Construct with New.
type Handler struct {
	resolver Resolver
	origin   Origin
	cache    *cache
	// group collapses concurrent encodes of one variant (encoding.go).
	group singleflight.Group
	// fetches collapses concurrent misses for the same object key into one origin
	// fetch (flight.go).
	fetches *flights
	// gate bounds concurrent origin fetches (count + in-flight bytes) so a burst
	// of distinct misses can't buffer an unbounded amount of memory (finding 12).
	gate *fetchGate
	// clients bounds the origin fetches one client holds at once, so it cannot
	// take the gate's slots from other tenants' sites.
	clients *keyedLimiter
	// admission lets a miss over the client, site or replica cap wait briefly
	// for a slot before it is shed.
	admission *admission
	// liveBodies bounds the total bytes of response bodies held live while being
	// written to clients, extending memory accounting from fetch until the
	// response write completes (the fetch gate alone releases at read time).
	liveBodies *semaphore.Weighted
	// encodes bounds concurrent Brotli encodes (CPU), globally and per site;
	// their working memory is leased from liveBodies (encoding.go). An encode
	// that finds no slot waits briefly in encodeWaits.
	encodes     *fetchGate
	encodeWaits *admission
	// external fetches external rewrite destinations (proxy.go, w8/184).
	external *externalProxy
	// streams bounds the objects above maxOriginObjectBytes being copied from
	// the store to clients, per replica and per site, and clientStreams per
	// client (stream.go, w6/m737).
	streams       *fetchGate
	clientStreams *keyedLimiter
	// metrics, when set (Instrument), is what the handler reports to.
	metrics *Metrics
	// peers, when set (UsePeers), are the replicas a request is routed among
	// (peers.go).
	peers *Peers
	// manifests, when set (UseManifests), has each revision's manifest read
	// before its objects are asked of the store (manifest.go).
	manifests bool
	// missMarks are the missing paths whose next HEAD reads Render's
	// origin's own answer (missmark.go).
	missMarks *missMarks
}

// New builds a Handler over a Resolver and Origin. cacheBytes caps the in-memory
// object cache (0 disables caching).
func New(resolver Resolver, origin Origin, cacheBytes int64) *Handler {
	return &Handler{
		resolver:      resolver,
		origin:        origin,
		cache:         newCache(cacheBytes),
		fetches:       newFlights(),
		gate:          newFetchGate(defaultMaxConcurrentFetches, defaultMaxInflightBytes, defaultMaxSiteFetches),
		clients:       newKeyedLimiter(defaultMaxClientFetches),
		admission:     newAdmission(),
		liveBodies:    semaphore.NewWeighted(defaultMaxLiveBodyBytes),
		encodes:       newFetchGate(defaultMaxConcurrentEncodes, 0, defaultMaxSiteEncodes),
		encodeWaits:   newAdmission(),
		external:      newExternalProxy(netutil.UnsafeOriginIP),
		streams:       newFetchGate(defaultMaxStreams, 0, defaultMaxSiteStreams),
		clientStreams: newKeyedLimiter(defaultMaxClientStreams),
		missMarks:     newMissMarks(maxMissMarks),
	}
}

// UsePeers routes each request for a site's path to the replica of peers
// that owns it (peers.go), and returns h.
func (h *Handler) UsePeers(p *Peers) *Handler {
	h.peers = p
	p.instrument(h.metrics)
	return h
}

// UseDiskCache keeps the bodies h caches, objects and their variants, as
// files under dir within diskBytes, and the cache's index in memory within
// indexBytes (cache.go, w37/m1135). It empties dir, and replaces whatever h
// had cached.
func (h *Handler) UseDiskCache(dir string, diskBytes, indexBytes int64) error {
	c, err := newDiskCache(dir, diskBytes, indexBytes)
	if err != nil {
		return err
	}
	c.metrics = h.metrics
	h.cache = c
	return nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The hop marker is honored from a peer only, and goes no further.
	hop := r.Header.Get(peerHopHeader) != "" && h.peers.fromPeer(r)
	r.Header.Del(peerHopHeader)
	site, ok := h.resolver.Resolve(hostOnly(r.Host))
	// A request a peer forwarded is the owner's to serve; any other goes to
	// the owner of its path, which counts it.
	if ok && !hop && h.forward(w, r, site) {
		return
	}
	h.serve(w, r, site, ok)
}

// serve answers r on this replica, for site when ok, the host's site.
func (h *Handler) serve(w http.ResponseWriter, r *http.Request, site Site, ok bool) {
	if h.metrics != nil {
		// Each answer below notes its outcome (noteOutcome); it is counted
		// however the request ends, an aborted response included.
		var outcome requestOutcome
		r = r.WithContext(context.WithValue(r.Context(), outcomeKey{}, &outcome))
		defer func(ctx context.Context) { h.metrics.request(ctx, outcome) }(r.Context())
	}
	// A published file replaces it in serveObject (cachestatus.go).
	w.Header().Set(cachepolicy.StatusHeader, defaultCacheStatus(r.Method))
	if !ok {
		noteOutcome(r, outcomeUnknownHost)
		http.Error(w, "no static site for host", http.StatusNotFound)
		return
	}
	files := &requestFiles{}
	defer files.close()
	r = r.WithContext(h.withManifestRead(withRequestFiles(withClient(r.Context(), clientKey(r)), files)))

	// requestPath is the visitor's normalized path and stays immutable: custom
	// headers match against it on every response (Render's request-path
	// contract, w4/m94), while the (possibly rewritten) served path drives
	// origin keys and content type.
	requestPath := normalizePath(r.URL.Path)
	if site.Unavailable {
		noteOutcome(r, outcomeSuspended)
		serveSiteUnavailable(w, r, site, requestPath)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		h.serveOtherMethod(w, r, site, requestPath)
		return
	}
	// Git metadata is never part of a site (w4/565). Sites published before
	// the publish step dropped .git still hold it.
	if hasGitSegment(requestPath) {
		h.serveNotFound(w, r, site, requestPath)
		return
	}
	// Render answers a path its store cannot look up before any rule
	// (w8-routine/483, w8-routine/500).
	if answersEmptyMiss(requestPath) {
		serveEmptyMiss(w, r)
		return
	}

	// An existing published object, or the page an extensionless path names,
	// wins over both redirect and rewrite rules, matching Render's documented
	// order. Only a genuine miss advances to the ordered rules; permission
	// denials, timeouts, capacity and size failures keep their own classes
	// below rather than degrading into a rule.
	//
	// The store cannot name a key past identity.MaxStaticKeyBytes (w6/047) or one
	// holding a line feed (w8-routine/483), so a path whose derived key (after
	// index.html defaulting) is one can never match an object, nor be an SPA
	// route. fetchPage treats it as a miss without an origin round trip
	// instead of misreporting the store's refusal as an origin failure.
	unstorable := unstorableKey(site, requestPath)
	obj, servedPath, err := h.fetchPage(r.Context(), site, requestPath)
	if err == nil {
		h.serveObject(w, r, site, obj, servedPath, requestPath)
		return
	}
	if !errors.Is(err, ErrNotFound) {
		serveOriginError(w, r, site, requestPath, err)
		return
	}

	// Miss: edge rules run in order, first match wins. A same-site rewrite
	// passes over a missing asset Render does not rewrite (w8-routine/432).
	act, target, routeErr := matchRoutes(site.Routes, requestPath, renderUnrewrittenExtensions[path.Ext(requestPath)])
	if act == actRedirect {
		serveRedirect(w, r, site, requestPath, target, routeErr)
		return
	}
	if routeErr != nil {
		noteOutcome(r, outcomeInvalidRule)
		serveSiteError(w, site, requestPath, http.StatusBadRequest, "invalid rewrite target")
		return
	}

	if act == actNone && unstorable {
		// No rule claimed the path; it can never be an object and is not
		// plausibly an SPA route either.
		h.serveNotFound(w, r, site, requestPath)
		return
	}

	fallbackPath := requestPath
	if isExternalRewrite(act, target) {
		// An external rewrite serves the destination URL's content here, "/"
		// included: Render names "/" as a valid source and applies its rules
		// there (w6/207). Only a published object, matched above, wins.
		h.serveExternalRewrite(w, r, site, requestPath, target)
		return
	}
	if act == actRewrite {
		fallbackPath = normalizePath(target.Path)
		if unstorableKey(site, fallbackPath) {
			h.serveNotFound(w, r, site, requestPath)
			return
		}
		// A rewrite target resolves as a request for it would, page included.
		obj, servedPath, err = h.fetchPage(r.Context(), site, fallbackPath)
		if err == nil {
			h.serveObject(w, r, site, obj, servedPath, requestPath)
			return
		}
		if !errors.Is(err, ErrNotFound) {
			serveOriginError(w, r, site, requestPath, err)
			return
		}
	}

	// Sites created before SPAFallbackCutoff keep the implicit SPA fallback: if
	// the miss (after any rewrite) is a bare path with no extension and an
	// index.html exists at the root, serve it so client-side routing works even
	// without an explicit route. A missing asset (has an extension) stays a 404.
	if !site.NoSPAFallback {
		if fallback, fok := h.spaFallback(r.Context(), site, fallbackPath); fok {
			h.serveObject(w, r, site, fallback, "/index.html", requestPath)
			return
		}
	}
	h.serveNotFound(w, r, site, requestPath)
}

// serveOtherMethod answers a method other than GET and HEAD on a live site. A
// site's objects are read with those two; any other method reaches content
// only through an external rewrite, Render's way to reach an API from a
// static site (w8/184). Only an external redirect rule (full URL destination)
// answers non-GET/HEAD with 301 (w8/324, w4/758: captured 2026-11-29 on
// wc3v.onrender.com and perf-email.onrender.com); no lookup runs, as for an
// external rewrite, and Render's answer for a file under an external redirect
// rule is uncaptured. A local redirect rule (catch-all, wildcard or exact)
// leaves those methods to Render's bare 200 (captured 2026-11-28/29 on
// vue.onrender.com, v5.chriskrycho.com and beeblog.onrender.com), along with
// anything else: Content-Length: 0, no body and none of the site's headers
// (w8/319, captured on four Render static sites 2026-11-13).
func (h *Handler) serveOtherMethod(w http.ResponseWriter, r *http.Request, site Site, requestPath string) {
	act, target, err := matchRoutes(site.Routes, requestPath, false)
	switch {
	case err == nil && isExternalRedirect(act, target) && !hasGitSegment(requestPath):
		serveRedirect(w, r, site, requestPath, target, nil)
		return
	case err == nil && isExternalRewrite(act, target) && !hasGitSegment(requestPath):
		// As on the GET path and the redirect arm above, a git-metadata path
		// matches no rule: it must not reach a destination on any method
		// (w4/565).
		h.serveExternalRewrite(w, r, site, requestPath, target)
		return
	}
	noteOutcome(r, outcomeOtherMethod)
	w.Header().Set("Content-Length", "0")
	listOwnOrder(w.Header())
	w.WriteHeader(http.StatusOK)
}

// renderEmptyMissKeyBytes is the length of a looked-up key, in decoded bytes
// and without the leading slash, from which Render's static sites answer the
// empty 200 (w8-routine/500, captured 2026-12-24 on wc3v.onrender.com,
// create-react-app.onrender.com, vue.onrender.com and
// sveltekit-static.onrender.com): a key of 949 bytes gets the site's miss and
// one of 950 the empty 200, as `/<948 bytes>/` does, whose key ends in
// index.html. A query does not count.
const renderEmptyMissKeyBytes = 950

// answersEmptyMiss reports whether Render's static sites answer a GET or HEAD
// of requestPath with the empty 200 before any rule: a path that is not UTF-8
// once decoded, which no object key can name (w8-routine/483), or one whose
// looked-up key is renderEmptyMissKeyBytes or longer (w8-routine/500).
func answersEmptyMiss(requestPath string) bool {
	return !utf8.ValidString(requestPath) ||
		len(strings.TrimPrefix(lookupPath(requestPath), "/")) >= renderEmptyMissKeyBytes
}

// serveEmptyMiss answers a GET or HEAD of a path answersEmptyMiss names
// (`/%ff`, a Latin-1 `/caf%e9.txt`, 950 `x`) as Render's static sites do
// before any rule (w8-routine/483, captured 2026-12-22 on four Render static
// sites and 2026-12-23 on vue.onrender.com, beeblog.onrender.com and
// wc3v.onrender.com; w8-routine/500 for the long key): 200 with an empty body,
// Content-Length: 0, a Last-Modified of the moment it answers, Accept-Ranges
// and Vary, and no Content-Type, cache policy, nosniff, HSTS or header rule
// (wc3v's "/*" rules are absent). Render's CDN reads MISS and then caches it;
// nothing here is cached, so every answer reads MISS. The store is never
// asked, and the request counts as not_found: the site has no such file.
func serveEmptyMiss(w http.ResponseWriter, r *http.Request) {
	noteOutcome(r, outcomeNotFound)
	hdr := w.Header()
	hdr.Set(cachepolicy.StatusHeader, "MISS")
	hdr.Set("Content-Length", "0")
	hdr.Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
	hdr.Set("Accept-Ranges", "bytes")
	hdr.Set("Vary", "accept-encoding")
	// In the order Render's hosts wrote it, MISS (vue.onrender.com/%ff,
	// captured 2026-12-27, w8-routine/537).
	listEdgeOrder(hdr, []string{"Last-Modified", "Vary", "Rndr-Id", "Accept-Ranges"}, []string{cacheStatusKey, "Server"})
	w.WriteHeader(http.StatusOK)
}

// serveRedirect answers a matched redirect rule as Render does (w8/324,
// w4/758, captured on wc3v, perf-email, vue, v5.chriskrycho.com and beeblog):
// a 301 to the expanded destination carrying the request's query, with none of
// the site's rules, HSTS or the cache policy. GET and HEAD carry Content-Type,
// Location and Vary: Accept-Encoding (CF-Cache-Status: BYPASS); non-GET/HEAD
// external redirects carry Location and Content-Length: 0 with no Content-Type
// or Vary (CF-Cache-Status: DYNAMIC). A target that failed to expand
// (expandErr) is a 400 instead. The request's query is checked apart from the
// destination: past the "?" a reverse solidus cannot move the Location's host
// or path. A raw "#" in it is escaped, so the visitor's text never becomes the
// Location's fragment.
func serveRedirect(w http.ResponseWriter, r *http.Request, site Site, requestPath string, target *url.URL, expandErr error) {
	query := r.URL.RawQuery
	var location string
	if expandErr == nil {
		location = target.String()
	}
	if expandErr != nil || !safeRedirectLocation(location, target) || hasControlByte(query) {
		noteOutcome(r, outcomeInvalidRule)
		serveSiteError(w, site, requestPath, http.StatusBadRequest, "invalid redirect target")
		return
	}
	noteOutcome(r, outcomeRedirect)
	if query != "" {
		location = withVisitorQuery(target, strings.ReplaceAll(query, "#", "%23")).String()
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		w.Header().Set("Vary", "Accept-Encoding")
	} else {
		w.Header().Set("Content-Length", "0")
	}
	// http.Redirect adds Location and, for GET and HEAD, Content-Type.
	w.Header().Set("Location", location)
	listOwnOrder(w.Header())
	http.Redirect(w, r, location, http.StatusMovedPermanently)
}

// isExternalRedirect reports whether a matched rule redirects to a full URL,
// which answers non-GET/HEAD methods with 301 as on Render (w4/758). A local
// redirect rule leaves those methods to Render's bare 200.
func isExternalRedirect(act routeAction, target *url.URL) bool {
	return act == actRedirect && target != nil && target.Host != ""
}

// isExternalRewrite reports whether a matched rule rewrites to a full URL,
// which the static server proxies (w8/184).
func isExternalRewrite(act routeAction, target *url.URL) bool {
	return act == actRewrite && target != nil && target.Host != ""
}

// serveNotFound answers a miss as Render does (w8/322, captured 2026-11-14 on
// four Render sites with /* rules): 404 with the site's root /404.html, sent
// with the headers of any published file (the default cache policy, HSTS,
// nosniff, the page's own ETag and the matching rules), else a bare 404 with
// nosniff, no ETag and none of the site's rules. The page is a 404 whatever
// the request's preconditions or Range say, never a 304, 412 or 206: Render
// sends the page's tag and still answers a matching If-None-Match with the
// full 404 (captured 2026-11-20 on four sites, w8/360). A HEAD of a path
// answered since its last such HEAD reads Render's origin's own answer to a
// HEAD instead (takeMissMark).
func (h *Handler) serveNotFound(w http.ResponseWriter, r *http.Request, site Site, requestPath string) {
	noteOutcome(r, outcomeNotFound)
	if h.takeMissMark(r, site, requestPath) {
		serveMarkedHead(w, r)
		return
	}
	if !site.NoSPAFallback {
		serveBareNotFound(w, r)
		return
	}
	obj, err := h.get(r.Context(), site, "/404.html")
	if err != nil {
		serveBareNotFound(w, r)
		return
	}
	unlease, ok := h.leaseBody(w, r, site, obj, requestPath)
	if !ok {
		return
	}
	defer unlease()
	hdr := w.Header()
	setFileHeaders(hdr, site, requestPath, contentType("/404.html", obj.ContentType), obj)
	class := encodingCandidate(hdr)
	// Render sends the page br to a br client but identity to a gzip one
	// (captured 2026-11-20, w8/359). Its length goes with the bodies a file's
	// does: Render framed a 2,511-byte br page, and sent the identity page
	// unframed (captured 2026-12-02, w6/214).
	body, framed, release := h.encodeBody(r, hdr, site, "/404.html", obj, false)
	defer release()
	if framed {
		hdr.Set("Content-Length", strconv.FormatInt(body.size(), 10))
	}
	listFileOrder(hdr, r, http.StatusNotFound, class, sentCoding(hdr, class), false)
	if body.Open != nil {
		h.streamNotFoundPage(w, r, site, body, requestPath)
		return
	}
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		rd := body.reader()
		_, _ = io.Copy(w, rd)
		abortOnReadError(rd)
	}
	if !framed {
		flushUnframed(w)
	}
}

// abortOnReadError aborts a response whose filed body rd failed part way,
// which would otherwise end short as if whole. http.ErrAbortHandler closes
// the connection unlogged.
func abortOnReadError(rd io.Reader) {
	if readFailed(rd) {
		panic(http.ErrAbortHandler)
	}
}

// bareNotFoundBody is Render's bare 404 body, and bareNotFoundBrotli its br
// form, which Render sends a br client and no other (captured 2026-11-20,
// w8/359).
var (
	bareNotFoundBody   = []byte("Not Found\n")
	bareNotFoundBrotli = sync.OnceValue(func() []byte { return brotliOf(bareNotFoundBody) })
)

// brotliOf is body's Brotli form, nil when it does not encode.
func brotliOf(body []byte) []byte {
	enc, _ := encode(codingBrotli, body)
	return enc
}

// serveBareNotFound is Render's answer to a miss on a site with no 404.html
// (w8/322): text/plain "Not Found" with nosniff and none of the site's rules,
// varying by Accept-Encoding like every file it serves (w8/359), with a
// Content-Length on its br form only (captured 2026-12-02, w6/214).
func serveBareNotFound(w http.ResponseWriter, r *http.Request) {
	noteOutcome(r, outcomeNotFound)
	writeBareNotFound(w, r, bareNotFoundBody, bareNotFoundBrotli())
}

// writeBareNotFound writes the bare 404 with body, and its Brotli form brotli,
// framed, to a client that takes br.
func writeBareNotFound(w http.ResponseWriter, r *http.Request, body, brotli []byte) {
	hdr := w.Header()
	hdr.Set("Content-Type", "text/plain; charset=utf-8")
	hdr.Set("X-Content-Type-Options", "nosniff")
	hdr.Set("Vary", "Accept-Encoding")
	framed := brotli != nil && negotiateCoding(r.Header) == codingBrotli
	if framed {
		body = brotli
		hdr.Set("Content-Encoding", codingBrotli)
		hdr.Set("Content-Length", strconv.Itoa(len(body)))
	}
	listOwnOrder(hdr)
	w.WriteHeader(http.StatusNotFound)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	if !framed {
		flushUnframed(w)
	}
}

// lastModifiedLayout is Render's Last-Modified form: RFC 9110's IMF-fixdate
// with a literal UTC where the RFC writes GMT, the same instant (captured
// 2026-12-01 on six sites, w6/208).
const lastModifiedLayout = "Mon, 02 Jan 2006 15:04:05 UTC"

// setFileHeaders gives a published file obj's response its headers: its type,
// the default cache policy, nosniff (w8/194), its generated ETag and its
// upload time as Last-Modified (w6/208), then the site's rules matching the
// request path, which win over each (last write for a key), so a saved ETag
// rule replaces the generated one (w4/272). The platform host then gets
// Render's HSTS default over any HSTS rule, and a custom domain keeps only the
// site's rule (w6/206). Vary: Accept-Encoding is merged in last: Render sends
// it on every file it serves, images included (captured 2026-11-20, w8/359),
// and a second line on a type its origin compresses (w8-routine/546).
func setFileHeaders(hdr http.Header, site Site, requestPath, servedType string, obj Object) {
	hdr.Set("Content-Type", servedType)
	hdr.Set("Cache-Control", defaultCacheControl)
	hdr.Set("X-Content-Type-Options", "nosniff")
	etag := obj.etag
	if etag != "" {
		hdr.Set("Etag", etag)
	}
	if !obj.LastModified.IsZero() {
		hdr.Set("Last-Modified", obj.LastModified.UTC().Format(lastModifiedLayout))
	}
	applyHeaders(hdr, site.Headers, requestPath)
	if site.PlatformHost {
		hdr.Set("Strict-Transport-Security", defaultStrictTransportSecurity)
	}
	// A Content-Type rule changes the representation, so the generated tag
	// follows it: a 304 carries no Content-Type, and a browser holding the
	// old tag would keep the old type (w5/182).
	if final := hdr.Get("Content-Type"); etag != "" && final != servedType && hdr.Get("Etag") == etag {
		hdr.Set("Etag", retypedETag(etag, final))
	}
	varyAcceptEncoding(hdr)
}

// serveOriginError maps a non-miss fetch failure onto its response class:
// overload 503 + Retry-After, anything else 502. No object is refused for its
// size: a large one streams (w6/m737). Custom headers still apply (w4/m101) —
// a CORS/security rule must cover origin failures too.
func serveOriginError(w http.ResponseWriter, r *http.Request, site Site, requestPath string, err error) {
	if errors.Is(err, ErrOverloaded) {
		serveSiteBusy(w, r, site, requestPath)
		return
	}
	noteOutcome(r, outcomeOriginError)
	serveSiteError(w, site, requestPath, http.StatusBadGateway, "origin error")
}

// serveObject writes a successful object response. servedPath (the resolved
// object) drives content type; requestPath (the visitor's path) drives custom
// header matching.
func (h *Handler) serveObject(w http.ResponseWriter, r *http.Request, site Site, obj Object, servedPath, requestPath string) {
	hdr := w.Header()
	servedType := contentType(servedPath, obj.ContentType)
	setFileHeaders(hdr, site, requestPath, servedType, obj)
	hdr.Set(cachepolicy.StatusHeader, fileCacheStatus(obj.cached && r.Header.Get("Upgrade") == "", hdr))
	tag, lastModified := hdr.Get("Etag"), hdr.Get("Last-Modified")
	class := encodingCandidate(hdr)

	// A revalidation of the file the visitor holds is answered before any body
	// is leased, encoded or fetched (w37/m1134): with Render's max-age=0
	// default every returning visitor sends one, and its 304 sends no bytes.
	// The tag setFileHeaders settled is the one a 304 carries in any coding
	// (encodeBody only weakens it, which the weak comparison ignores), so this
	// is the 304 http.ServeContent would answer below.
	if inm := r.Header.Values("If-None-Match"); len(inm) > 0 && cachepolicy.NoneMatch(strings.Join(inm, ","), tag) {
		writeNotModified(w, r, class, edgeRevalidated(obj))
		noteOutcome(r, outcomeNotModified)
		return
	}
	unlease, ok := h.leaseBody(w, r, site, obj, requestPath)
	if !ok {
		return
	}
	defer unlease()

	// Automatic Brotli and gzip (w8/m79, w8/m132, w8/359). The representation
	// and its tag (w8/361) are chosen before ServeContent, so its byte ranges
	// apply to the bytes actually sent.
	body, ranged, release := h.encodeBody(r, hdr, site, servedPath, obj, true)
	defer release()
	noteOutcome(r, fileOutcome(obj, body))

	// A body past maxOriginObjectBytes, identity or a stored variant, streams
	// from the store (stream.go), and answers several ranges with a multipart
	// 206 as a buffered body does (w6/216).
	maxRanges := 0
	if ranged {
		maxRanges = byterange.MaxEdgeRangeSpecs
	}
	edge := edgeRequest(r, body.size(), maxRanges, lastModified)
	// A Range on a body of no bytes parses yet satisfies nothing:
	// byterange.Parse answers ([], true), the edge's empty 416 (w6/213,
	// w6/215), but ServeContent answers any Range on an empty body with 200.
	// fileResponseWriter turns that 200 into the empty 416, after the
	// preconditions, as the edgecache sibling's HIT orders them: a matching
	// If-None-Match has answered 304 above, and an If-Range that does not
	// match the sent tag drops the Range to the plain 200. Only a
	// body that takes ranges: a compressible file's identity body answers any
	// Range with the whole body (ADR029 § Range), empty or not.
	refuseEmpty := ranged && body.size() == 0 && rangeRead(r, 0) && ifRangeAllows(r, hdr.Get("Etag"), lastModified)
	var content io.ReadSeeker
	var stream *streamWriter
	if body.Open != nil {
		stream = h.newStreamWriter(w, r, site, body, requestPath)
		defer stream.close()
		stream.ranges, _ = byterange.Parse(edge.Header.Get("Range"), body.size())
		w, content = stream, stream.body
	} else {
		content = body.reader()
	}
	fw := &fileResponseWriter{ResponseWriter: w, size: body.size(), etag: tag, lastModified: lastModified, cacheControl: hdr.Values("Cache-Control"), ranged: ranged, refuseEmpty: refuseEmpty,
		r: r, class: class, revalidated: edgeRevalidated(obj)}

	// ServeContent serves byte ranges; HEAD gets headers only. The zero
	// modtime keeps If-Modified-Since from ever answering 304, and
	// If-Unmodified-Since 412, as on Render, which sends a Last-Modified in
	// its own form (setFileHeaders) and still answers 200 (w6/208).
	http.ServeContent(fw, edge, servedPath, time.Time{}, content)
	// A streamed body is past Go's chunking buffer, so only a buffered one
	// needs the flush, and a failed stream's error answer keeps its framing.
	if stream != nil {
		stream.finish()
		return
	}
	abortOnReadError(content)
	if fw.unframed {
		flushUnframed(fw)
	}
}

// fileOutcome is where the bytes of a published file obj, sent as body, come
// from: the store for a streamed body, else the cache or this request's fetch.
func fileOutcome(obj, body Object) requestOutcome {
	switch {
	case body.Open != nil:
		return outcomeBypass
	case obj.cached:
		return outcomeHit
	}
	return outcomeMiss
}

// leaseBody holds a live-body lease on a buffered obj for the whole write:
// the body stays allocated until the response reaches the client, so slow
// clients must count against the in-flight memory budget even after the
// fetch gate released its reservation. A streamed object holds no body, nor
// does a filed one, which is copied from its file, and HEAD responses carry
// none, nor does a 304, which serveObject answers before it leases. On
// exhaustion it sheds with 503 rather than buffering past the budget, and
// reports false. The shed drops the file headers already set, as a failed
// stream does (stream.go), so it carries no generated ETag or default
// Cache-Control.
func (h *Handler) leaseBody(w http.ResponseWriter, r *http.Request, site Site, obj Object, requestPath string) (unlease func(), ok bool) {
	if obj.Open != nil || r.Method == http.MethodHead {
		return func() {}, true
	}
	lease := int64(len(obj.Body))
	if !h.liveBodies.TryAcquire(lease) {
		h.metrics.shed(shedLiveBodies)
		hdr := w.Header()
		clear(hdr)
		hdr.Set(cachepolicy.StatusHeader, defaultCacheStatus(r.Method))
		serveSiteBusy(w, r, site, requestPath)
		return nil, false
	}
	return func() { h.liveBodies.Release(lease) }, true
}

// writeNotModified answers 304 with the file headers the response holds,
// less the representation metadata a 304 does not carry, as
// http.ServeContent trims them (RFC 9110 §15.4.5): no Content-Type,
// Content-Length, Content-Encoding or Accept-Ranges. It keeps the strong
// ETag, which Render's edge sends on every revalidation in any coding
// (captured 2026-11-21, w8/361), and Last-Modified beside it, which
// ServeContent drops and Render's 304 keeps (captured 2026-12-02 on four
// sites, w6/208), with Cache-Control, Vary, CF-Cache-Status and the site's
// rules, in the order Render's hosts write a 304 for a file of class
// (listFileOrder).
func writeNotModified(w http.ResponseWriter, r *http.Request, class compression, revalidated bool) {
	hdr := w.Header()
	hdr.Del("Content-Type")
	hdr.Del("Content-Length")
	hdr.Del("Content-Encoding")
	hdr.Del("Accept-Ranges")
	listFileOrder(hdr, r, http.StatusNotModified, class, "", revalidated)
	w.WriteHeader(http.StatusNotModified)
}

// edgeRequest is r as Render's static-site edge reads it, for a body of size
// bytes that answers at most maxRanges ranges. It drops the request headers
// that edge ignores (captured 2026-11-21 on seven sites, w8/362): If-Match on
// every file, so a stale tag still gets 200 and the file, and Range on a body
// no Range addresses (maxRanges 0), so a range gets 200 and the whole body; an
// If-Range then has nothing to apply to. On a body that takes ranges the Range
// is the one the edge reads (edgeRangeHeader, w6/215). It also drops an
// If-Range that is exactly the response's lastModified, which that edge takes
// as a match and answers with the range, where any other date gets the whole
// body (captured 2026-12-02, w6/208): ServeContent's zero modtime reads every
// date as a mismatch. It copies r only when it changes one.
func edgeRequest(r *http.Request, size int64, maxRanges int, lastModified string) *http.Request {
	_, ifMatch := r.Header["If-Match"]
	ifRangeDate := lastModified != "" && r.Header.Get("If-Range") == lastModified
	rangeValue, rangeChanged := edgeRangeHeader(r.Header, size, maxRanges)
	if !ifMatch && !ifRangeDate && !rangeChanged {
		return r
	}
	r = r.WithContext(r.Context())
	r.Header = r.Header.Clone()
	r.Header.Del("If-Match")
	if ifRangeDate {
		r.Header.Del("If-Range")
	}
	if rangeValue == "" {
		r.Header.Del("Range")
	} else {
		r.Header.Set("Range", rangeValue)
	}
	return r
}

// safeRedirectTarget validates the final, expanded Location at the output sink.
// Route validation cannot prove this invariant because :splat is request data;
// browsers normalize reverse solidus like slash in navigation URLs.
func safeRedirectTarget(target string) bool {
	return strings.HasPrefix(target, "/") &&
		!strings.HasPrefix(target, "//") &&
		!strings.HasPrefix(target, `/\`) &&
		!strings.Contains(target, "\\") &&
		!hasControlByte(target)
}

func hasControlByte(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r < 0x20 || r == 0x7f }) >= 0
}

func hasHTTPScheme(dest string) bool {
	lower := strings.ToLower(dest)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

// safeAbsoluteHost accepts only a valid literal DNS hostname or canonical IP
// literal (optionally with a 1..65535 TCP port) and no userinfo: a capture
// expands in the path after the authority, so it can never change which host
// the Location names.
func safeAbsoluteHost(u *url.URL) bool {
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	if !netutil.ValidLiteralURLHost(u) {
		return false
	}
	if port := u.Port(); port != "" {
		n, err := strconv.ParseUint(port, 10, 16)
		if err != nil || n < 1 {
			return false
		}
	}
	return true
}

// safeRedirectLocation validates the final Location at the output sink: a
// local path, or (for a redirect only) a plain http(s) URL with a literal host.
func safeRedirectLocation(location string, target *url.URL) bool {
	if safeRedirectTarget(location) {
		return true
	}
	return hasHTTPScheme(location) && safeAbsoluteHost(target) && !strings.Contains(location, "\\") && !hasControlByte(location) &&
		(target.Path == "" || safeRedirectTarget(target.Path))
}

// fetch resolves reqPath to an object, applying index.html defaulting for "/"
// and directory-style paths. Returns the served key path for content typing.
func (h *Handler) fetch(ctx context.Context, site Site, reqPath string) (Object, string, error) {
	lookup := lookupPath(reqPath)
	obj, err := h.get(ctx, site, lookup)
	return obj, lookup, err
}

// unstorableKey reports whether p's derived object key (after index.html
// defaulting) is one the store cannot name (identity.StaticKeyFault), and so
// can never match an object: past the store's key cap, not UTF-8, or holding
// a line feed. The handler answers it up front rather than letting the
// store's client error surface as a 502 "origin error" (w6/047,
// w8-routine/483), and a publish stores no such file (w8-routine/m988).
func unstorableKey(site Site, p string) bool {
	return identity.StaticKeyFault(site.keyFor(lookupPath(p))) != ""
}

// lookupPath applies index.html defaulting: "/" and directory-style paths
// resolve to the index.html beneath them.
func lookupPath(reqPath string) string {
	if reqPath == "/" || strings.HasSuffix(reqPath, "/") {
		return strings.TrimSuffix(reqPath, "/") + "/index.html"
	}
	return reqPath
}

// fetchPage resolves reqPath as Render serves a visitor's path: the object at
// it (index.html beneath "/" or a slash path), else the page an extensionless
// path names, in place with 200 and no redirect (w8/317, w8/318). `/about`
// and `/about/` serve a published about.html, and `/blog` serves
// blog/index.html. Only a miss is ErrNotFound; any other origin error is
// returned, so the caller answers its class rather than a wrong page.
//
// The object at the path is looked up without its trailing white space, as
// Render does: `/llms.txt%0a`, `/llms.txt%20` and `/llms.txt%c2%a0` serve
// llms.txt and `/%0a` the site's `/`, while the page an extensionless path
// names is not (`/api%0a` and `/api%20` miss where `/api` serves
// api/index.html; captured 2026-12-23 on wc3v.onrender.com, w8-routine/483).
func (h *Handler) fetchPage(ctx context.Context, site Site, reqPath string) (Object, string, error) {
	if direct := directPath(reqPath); !unstorableKey(site, direct) {
		obj, servedPath, err := h.fetch(ctx, site, direct)
		if !errors.Is(err, ErrNotFound) {
			return obj, servedPath, err
		}
	}
	return h.resolvePage(ctx, site, reqPath)
}

// directPath is the path whose object fetchPage looks up first: reqPath
// without its trailing white space.
func directPath(reqPath string) string {
	return strings.TrimRightFunc(reqPath, unicode.IsSpace)
}

// resolvePage is fetchPage's miss step. Only .html is tried, so a path with an
// extension (`/favicon`'s favicon.png, `/about.html/`) stays a miss. A
// slashless path tries <path>.html before <path>/index.html; a slash path's
// directory index was fetch's own lookup. Render's order when both exist was
// not captured.
func (h *Handler) resolvePage(ctx context.Context, site Site, reqPath string) (Object, string, error) {
	page := strings.TrimSuffix(reqPath, "/")
	if page == "" || path.Ext(page) != "" {
		return Object{}, "", ErrNotFound
	}
	candidates := []string{page + ".html"}
	if !strings.HasSuffix(reqPath, "/") {
		candidates = append(candidates, lookupPath(page+"/"))
	}
	for _, candidate := range candidates {
		if unstorableKey(site, candidate) {
			continue
		}
		obj, err := h.get(ctx, site, candidate)
		if !errors.Is(err, ErrNotFound) {
			return obj, candidate, err
		}
	}
	return Object{}, "", ErrNotFound
}

// spaFallback fetches the site's root index.html for extension-less misses so a
// single-page app's client-side routes resolve. Returns ok=false for asset-like
// paths (those with a file extension) or when there is no root index.html.
func (h *Handler) spaFallback(ctx context.Context, site Site, reqPath string) (Object, bool) {
	if path.Ext(reqPath) != "" {
		return Object{}, false
	}
	obj, err := h.get(ctx, site, "/index.html")
	if err != nil {
		return Object{}, false
	}
	return obj, true
}

// get fetches a site-relative path through the cache. A revision prefix is
// immutable, so a cached object is never stale within a revision. Concurrent
// misses for the same key share a single origin fetch (flights), admitted
// through the fetch gate, so a burst can neither stampede the origin nor buffer
// unbounded memory (finding 12).
func (h *Handler) get(ctx context.Context, site Site, reqPath string) (Object, error) {
	if hasGitSegment(reqPath) {
		// No rewrite destination reaches git metadata either.
		return Object{}, ErrNotFound
	}
	return h.getKey(ctx, site, manifestName("", reqPath), site.keyFor(reqPath), func(_ context.Context, obj Object) (Object, error) {
		if servedType := contentType(reqPath, obj.ContentType); obj.Open != nil {
			obj.etag = streamETag(obj.StoreETag, servedType)
		} else {
			obj.etag = contentETag(obj.Body, servedType)
		}
		return obj, nil
	})
}

// getKey is get for an object key of site, which its revision's manifest
// lists as name. A name the manifest does not list is a miss with no store
// request (manifest.go). finish, when set, gives a fetched object its entity
// tag before it is cached; a stored variant (storedVariant) has none of its
// own.
func (h *Handler) getKey(ctx context.Context, site Site, name, key string, finish func(context.Context, Object) (Object, error)) (Object, error) {
	ck := site.cacheKeyOf(key)
	obj, hit, err := h.cachedOrShared(ctx, ck, func(recheck bool) (Object, error) {
		size, ok := h.listed(ctx, site, name)
		if !ok {
			return unlisted, nil
		}
		return h.fetchKey(ctx, site.AppID, key, ck, size, finish, recheck)
	})
	if errors.Is(err, errCachedMeanwhile) {
		return Object{}, ErrOverloaded // evicted as soon as it was cached, twice over
	}
	if err != nil {
		return Object{}, err
	}
	obj.cached = hit
	return obj, negativeErr(obj)
}

// fetchKey is getKey's miss: one origin fetch for ck, shared by every request
// that misses it meanwhile, which reads it as fetched. size is what the
// revision's manifest lists for key, -1 when unknown (read). finish, when set,
// makes what the store sent into what is cached, still holding the fetch's
// bytes (reserveFetchBytes); an error it returns is the fetch's, and nothing
// is cached. recheck first looks whether a prior fetch for the key has just
// cached it.
func (h *Handler) fetchKey(ctx context.Context, appID, key, ck string, size int64, finish func(context.Context, Object) (Object, error), recheck bool) (Object, error) {
	client := clientFrom(ctx)
	return h.fetches.do(ctx, ck, func(fetchCtx context.Context) (Object, error) {
		if recheck && h.cache.has(ck) {
			return Object{}, errCachedMeanwhile
		}
		release, ok := h.admit(fetchCtx, appID, client)
		if !ok {
			return Object{}, ErrOverloaded
		}
		release = sync.OnceFunc(release)
		defer release()
		// The body's bytes stay reserved until it is cached below.
		lease := h.gate.lease()
		defer lease.release()
		leased := withFetchLease(fetchCtx, lease)
		start := time.Now()
		obj, gerr := h.read(leased, key, size)
		// The store has answered: caching what it sent, a file write
		// included, holds no fetch slot.
		release()
		if errors.Is(gerr, ErrOverloaded) {
			// The store answered, but the fetch byte budget had no room for
			// the body it announced: a shed, not a store error.
			h.metrics.shed(shedFetchBytes)
			return Object{}, gerr
		}
		h.metrics.originFetch(fetchCtx, originGet, gerr, time.Since(start))
		h.metrics.originRead(originGet, len(obj.Body))
		if errors.Is(gerr, ErrNotFound) {
			// A confirmed miss is immutable within the revision too; cache it
			// so it stops costing origin round trips and fetch-gate slots.
			// Only ErrNotFound: a denial, timeout, or overload is transient
			// and must be re-asked.
			miss := Object{negative: true}
			h.cache.put(appID, ck, miss)
			return miss, nil
		}
		if gerr != nil {
			return Object{}, gerr
		}
		if finish != nil {
			if obj, gerr = finish(leased, obj); gerr != nil {
				return Object{}, gerr
			}
		}
		// A streamed object caches its metadata only; its bytes stay in the
		// store.
		obj.fetched = time.Now().UnixNano()
		h.cache.put(appID, ck, obj)
		return obj, nil
	})
}

// read asks the store for key, size bytes long by its revision's manifest
// (-1 when unknown). An object the manifest lists past maxOriginObjectBytes
// streams whatever Get finds, so a store that can answer its metadata alone
// (headOrigin) is asked for that: Get would start its body only to drop it.
// Without a manifest Get answers in the one request either way.
func (h *Handler) read(ctx context.Context, key string, size int64) (Object, error) {
	if o, ok := h.origin.(headOrigin); ok && size > maxOriginObjectBytes {
		return o.Head(ctx, key)
	}
	return h.origin.Get(ctx, key)
}

// admit reserves what one origin fetch needs: a slot of its client's cap (when
// the client is known) and a fetch-gate slot. A request that finds either at
// capacity waits briefly for one to free (admission.go) before it is shed.
func (h *Handler) admit(ctx context.Context, appID, client string) (release func(), ok bool) {
	return h.admitTo(ctx, h.clients, h.gate, fetchSheds, appID, client)
}

// shedReasons names the caps of one kind of admission (a client cap before a
// fetchGate) as sheds_total reads them.
type shedReasons struct {
	client, site, global shedReason
}

var (
	fetchSheds  = shedReasons{client: shedFetchClient, site: shedFetchSite, global: shedFetchGlobal}
	streamSheds = shedReasons{client: shedStreamClient, site: shedStreamSite, global: shedStreamGlobal}
)

// admitTo is admit over a given client cap and gate: the origin fetches', or
// the streams' (stream.go), whose caps sheds names. A request it refuses is
// counted as shed by the cap that refused it last; one whose context ended
// while it waited is not.
func (h *Handler) admitTo(ctx context.Context, clients *keyedLimiter, gate *fetchGate, sheds shedReasons, appID, client string) (release func(), ok bool) {
	try := func() (func(), shedReason) { return h.tryAdmit(clients, gate, sheds, appID, client) }
	release, refused := try()
	if release == nil {
		release, refused = h.admission.await(ctx, client, refused, try)
	}
	if release == nil && refused != "" {
		h.metrics.shed(refused)
	}
	return release, release != nil
}

// tryAdmit is admitTo without waiting: the client cap first, then the gate.
// When the gate refuses, the client slot taken a moment ago is given back and
// the waiters are woken, since one of them may have been refused by that very
// slot. A refusal names the cap that refused it.
func (h *Handler) tryAdmit(clients *keyedLimiter, gate *fetchGate, sheds shedReasons, appID, client string) (release func(), refused shedReason) {
	if client != "" && !clients.acquire(client) {
		return nil, sheds.client
	}
	if full := gate.take(appID); full != capFree {
		if client != "" {
			clients.release(client)
			h.admission.notify()
		}
		return nil, sheds.of(full)
	}
	return func() {
		gate.release(appID)
		if client != "" {
			clients.release(client)
		}
		h.admission.notify()
	}, ""
}

// of is the shed reason of a gate's full cap.
func (s shedReasons) of(full gateCap) shedReason {
	if full == capSite {
		return s.site
	}
	return s.global
}

// contentETag is the strong entity tag for an object's bytes and served type:
// changed bytes after a republish get a new tag, so revalidation returns them
// (w4/m160), and so does a corrected type, which a 304 would not carry (w4/581).
func contentETag(body []byte, servedType string) string {
	return hashTag([]byte(servedType), body)
}

// retypedETag is the generated tag of an object served as servedType by a
// header rule, without hashing its bytes again.
func retypedETag(tag, servedType string) string {
	return hashTag([]byte(tag), []byte(servedType))
}

// hashTag is a generated strong entity tag: the first 128 bits of SHA-256 over
// parts joined by NUL, base64url and quoted.
func hashTag(parts ...[]byte) string {
	h := sha256.New()
	for i, part := range parts {
		if i > 0 {
			h.Write([]byte{0})
		}
		h.Write(part)
	}
	return `"` + base64.RawURLEncoding.EncodeToString(h.Sum(nil)[:16]) + `"`
}

// negativeErr maps a cached confirmed miss back onto the ErrNotFound contract.
func negativeErr(obj Object) error {
	if obj.negative {
		return ErrNotFound
	}
	return nil
}

type routeAction int

const (
	actNone routeAction = iota
	actRedirect
	actRewrite
)

// matchRoutes evaluates the ordered routes against reqPath, first match wins,
// returning the action and the expanded destination. matchRouteSource is the
// source grammar; expandDestCaptures puts what it captured into the
// destination. skipLocalRewrites passes over every same-site rewrite, so a
// later rule may still match (renderUnrewrittenExtensions). No rule matches a
// path holding a line feed (holdsLineFeed).
func matchRoutes(routes []StaticRoute, reqPath string, skipLocalRewrites bool) (routeAction, *url.URL, error) {
	if holdsLineFeed(reqPath) {
		return actNone, nil, nil
	}
	for _, rt := range routes {
		stars, names, ok := matchRouteSource(rt.Source, reqPath)
		if !ok {
			continue
		}
		var action routeAction
		switch rt.Type {
		case "redirect":
			action = actRedirect
		case "rewrite":
			if skipLocalRewrites && !hasHTTPScheme(rt.Destination) {
				continue
			}
			action = actRewrite
		default:
			continue
		}
		dest, err := expandDestCaptures(rt.Destination, stars, names, true)
		return action, dest, err
	}
	return actNone, nil, nil
}

// matchRouteSource matches reqPath against a route source by Render's rule
// (render.com/docs/redirects-rewrites § Wildcards, w4/m698): a "*" matches
// any string, "/" included, from its position, and a whole ":name" segment
// matches one non-empty segment (w4/m240). Everything else is literal. So
// "/*" matches every path, "/" included, and "/x/*" needs the slash after
// "/x", never matching the bare "/x" (w8/325). stars holds what each "*"
// captured, in source order.
//
// The text before the first "*" is anchored at the start of the path and the
// text after the last "*" at its end, so a source with one "*" has exactly
// one capture. The pieces between two "*"s match leftmost: an earlier "*"
// takes the shortest string that lets the rest match. Matching is linear in
// the path, and a ":name" between two "*"s shares a work budget of the same
// order (findPiece).
func matchRouteSource(source, reqPath string) (stars []string, names map[string]string, ok bool) {
	head, rest, hasStar := strings.Cut(source, "*")
	start, ok := matchPiece(head, true, !hasStar, reqPath, &names)
	if !ok || !hasStar {
		return nil, names, ok && start == len(reqPath)
	}
	tail, last := rest, strings.LastIndexByte(rest, '*')
	if last >= 0 {
		tail = rest[last+1:]
	}
	end, ok := tailStart(tail, reqPath, start)
	if !ok {
		return nil, nil, false
	}
	between := reqPath[start:end]
	stars = make([]string, 0, strings.Count(rest, "*")+1)
	from := 0
	if last >= 0 {
		work := routeMatchWorkFloor + routeMatchWorkPerByte*(len(reqPath)+len(source))
		for piece := range strings.SplitSeq(rest[:last], "*") {
			at, n, ok := findPiece(piece, between[from:], &names, &work)
			if !ok {
				return nil, nil, false
			}
			stars = append(stars, between[from:from+at])
			from += at + n
		}
	}
	// The tail is matched last so that, as everywhere else, a repeated ":name"
	// (writers refuse one; a direct CR write can hold it) keeps its last segment.
	if n, ok := matchPiece(tail, false, true, reqPath[end:], &names); !ok || n != len(reqPath)-end {
		return nil, nil, false
	}
	return append(stars, between[from:]), names, true
}

// The bytes findPiece may read trying a piece with a ":name" at each
// candidate: a floor no path of a sane length reaches, plus a multiple of the
// path and source, so the bound stays linear in them.
const (
	routeMatchWorkFloor   = 64 << 10
	routeMatchWorkPerByte = 16
)

// matchPiece matches a "*"-free piece of a route source against the start of
// s and returns how far into s it read: the bytes it matched when ok, where
// it stopped otherwise. A segment of the piece is a ":name" placeholder only
// when it is a whole segment of the source: wholeStart says the piece starts
// the source and wholeEnd that it ends it, since a segment that touches a
// "*" is literal.
func matchPiece(piece string, wholeStart, wholeEnd bool, s string, names *map[string]string) (int, bool) {
	pos := 0
	for i := 0; i < len(piece); {
		if name, next, ok := placeholderAt(piece, i, wholeStart, wholeEnd); ok {
			n := strings.IndexByte(s[pos:], '/')
			if n < 0 {
				n = len(s) - pos
			}
			if n == 0 {
				return pos, false
			}
			if *names == nil {
				*names = map[string]string{}
			}
			(*names)[name] = s[pos : pos+n]
			pos, i = pos+n, next
			continue
		}
		if pos == len(s) || s[pos] != piece[i] {
			return pos, false
		}
		pos, i = pos+1, i+1
	}
	return pos, true
}

// placeholderAt reports whether a whole ":name" segment starts at piece[i],
// returning its name and the index after it.
func placeholderAt(piece string, i int, wholeStart, wholeEnd bool) (string, int, bool) {
	if piece[i] != ':' || i == 0 && !wholeStart || i > 0 && piece[i-1] != '/' {
		return "", 0, false
	}
	next := strings.IndexByte(piece[i:], '/')
	switch {
	case next >= 0:
		next += i
	case wholeEnd:
		next = len(piece)
	default:
		return "", 0, false
	}
	name, ok := routepattern.PlaceholderName(piece[i:next])
	return name, next, ok
}

// tailStart returns where the piece after a source's last "*" starts in s
// when it ends s, no earlier than from. A ":name" holds no slash, so the
// piece's slashes are the last ones in s, and only its first fragment, the
// literal text that touches the "*", comes before them.
func tailStart(tail, s string, from int) (int, bool) {
	at := len(s)
	for range strings.Count(tail, "/") {
		if at = strings.LastIndexByte(s[:at], '/'); at < 0 {
			return 0, false
		}
	}
	first, _, _ := strings.Cut(tail, "/")
	at -= len(first)
	return at, at >= from
}

// findPiece finds the leftmost match of a piece between two "*"s in s,
// returning where it starts and its length. A piece with no ":name" is a
// plain substring. One with a ":name" is tried at each occurrence of the
// literal text before it, and each try charges what it read to *work, so a
// pathological source on a long path gives up instead of reading the path
// once per candidate.
func findPiece(piece, s string, names *map[string]string, work *int) (int, int, bool) {
	lead, _, hasName := strings.Cut(piece, "/:")
	if !hasName {
		at := strings.Index(s, piece)
		return at, len(piece), at >= 0
	}
	lead += "/"
	for from := 0; *work > 0; {
		i := strings.Index(s[from:], lead)
		if i < 0 {
			return 0, 0, false
		}
		at := from + i
		n, ok := matchPiece(piece, false, false, s[at:], names)
		if ok {
			return at, n, true
		}
		*work -= n + len(piece)
		from = at + 1
	}
	return 0, 0, false
}

const (
	maxRouteDestinationBytes  = 2048     // Matches the configured destination limit.
	maxExpandedRoutePathBytes = 8 * 1024 // Bounds capture amplification before allocating.
)

// expandDest separates URL syntax before substituting decoded path data. Never
// parse the expanded path again: a captured ?/#/% is a filename character, not
// a new query, fragment, or escape. Configured query/fragment values stay literal.
// substituteCaptures expands a destination path's "*"s, ":splat" and declared
// ":name" tokens, bounding the total first so a repeated token cannot amplify
// a capture past maxExpandedRoutePathBytes. The destination's nth "*" takes
// the source's nth capture (starCapture), and ":splat" its first, falling
// back to a ":splat" source segment's capture when the source has no "*"
// (splatCapture). Undeclared
// ":name" tokens stay literal (writers refuse them; a direct CR write must
// not panic).
func substituteCaptures(destPath string, stars []string, captures map[string]string) (string, error) {
	type token struct {
		start, end int
		value      string
	}
	var tokens []token
	expandedLen, starsSeen := len(destPath), 0
	add := func(start, end int, value string) {
		tokens = append(tokens, token{start, end, value})
		expandedLen += len(value) - (end - start)
	}
	for i := 0; i < len(destPath); {
		if destPath[i] == '*' {
			add(i, i+1, starCapture(stars, starsSeen))
			starsSeen++
		}
		if destPath[i] != ':' {
			i++
			continue
		}
		j := i + 1
		for j < len(destPath) && (destPath[j] == '_' || destPath[j] >= 'a' && destPath[j] <= 'z' || destPath[j] >= 'A' && destPath[j] <= 'Z' || destPath[j] >= '0' && destPath[j] <= '9') {
			j++
		}
		name := destPath[i+1 : j]
		if _, ok := routepattern.PlaceholderName(":" + name); !ok {
			i++
			continue
		}
		if name == "splat" {
			add(i, j, splatCapture(stars, captures))
		} else if value, ok := captures[name]; ok {
			add(i, j, value)
		}
		i = j
	}
	if expandedLen > maxExpandedRoutePathBytes {
		return "", errors.New("expanded destination exceeds size limit")
	}
	if len(tokens) == 0 {
		return destPath, nil
	}
	var b strings.Builder
	b.Grow(expandedLen)
	pos := 0
	for _, tok := range tokens {
		b.WriteString(destPath[pos:tok.start])
		b.WriteString(tok.value)
		pos = tok.end
	}
	b.WriteString(destPath[pos:])
	return b.String(), nil
}

// starCapture is what a destination's ith "*" expands to: the string the
// source's ith "*" captured, its last capture past the source's count, and
// nothing for a source without a "*".
func starCapture(stars []string, i int) string {
	if len(stars) == 0 {
		return ""
	}
	return stars[min(i, len(stars)-1)]
}

// splatCapture is what a destination's ":splat" expands to: the source's
// first "*" capture, or, when the source has no "*" to capture with, the
// segment a whole ":splat" source segment captured. A source ":splat" matches
// exactly like any ":name" (matchPiece), but the expander used to read only
// the star captures, so a starless "/blog/:splat" → "/new/:splat" rule saved
// on every surface and silently redirected "/blog/hello" to "/new/".
func splatCapture(stars []string, captures map[string]string) string {
	if len(stars) > 0 {
		return stars[0]
	}
	return captures["splat"]
}

func expandDestCaptures(dest string, stars []string, captures map[string]string, allowAbsolute bool) (*url.URL, error) {
	if len(dest) > maxRouteDestinationBytes {
		return nil, errors.New("destination exceeds size limit")
	}
	// A redirect may leave the site for a fixed http(s) host, as Render allows
	// (w8/162), and so may a rewrite, which fetches it through the SSRF-guarded
	// proxy (w8/184).
	absolute := allowAbsolute && hasHTTPScheme(dest)
	if !absolute && !safeRedirectTarget(dest) {
		return nil, errors.New("destination must be local")
	}
	target, err := url.Parse(dest)
	if err != nil {
		return nil, err
	}
	if _, err := url.QueryUnescape(target.RawQuery); err != nil {
		return nil, err
	}
	if absolute {
		if !safeAbsoluteHost(target) || strings.ContainsAny(dest, "\\") || hasControlByte(dest) || (target.Path != "" && !safeRedirectTarget(target.Path)) {
			return nil, errors.New("destination must be a plain http(s) URL with a literal host")
		}
	} else if target.Host != "" || target.Scheme != "" || !safeRedirectTarget(target.Path) {
		return nil, errors.New("destination must be local")
	}
	expanded, err := substituteCaptures(target.Path, stars, captures)
	if err != nil {
		return nil, err
	}
	target.Path = expanded
	if (!absolute || target.Path != "") && !safeRedirectTarget(target.Path) {
		return nil, errors.New("expanded destination must be local")
	}
	target.RawPath = ""
	return target, nil
}

// matchHeaderPattern is the header grammar, segment-bounded unlike a route
// source's "*" (matchRouteSource). A globstar requires at least one directory:
// Render distinguishes /*.css from /**/*.css, and /**/* also matches a
// trailing directory slash. Unsupported metacharacters retain their literal
// meaning; matching is bounded by path size. No pattern matches a path holding
// a line feed (holdsLineFeed).
func matchHeaderPattern(pattern, reqPath string) bool {
	if holdsLineFeed(reqPath) {
		return false
	}
	if suffix, ok := strings.CutPrefix(pattern, "/**/*"); ok && !strings.ContainsAny(suffix, "/*") {
		slash := strings.LastIndexByte(reqPath, '/')
		return slash > 0 && strings.HasSuffix(reqPath[slash+1:], suffix)
	}
	if prefix, suffix, ok := strings.Cut(pattern, "*"); ok && suffix != "" &&
		strings.HasSuffix(prefix, "/") && !strings.ContainsAny(suffix, "/*") {
		file, underPrefix := strings.CutPrefix(reqPath, prefix)
		return underPrefix && !strings.Contains(file, "/") && strings.HasSuffix(file, suffix)
	}
	if pattern == "/*" {
		return true
	}
	// "/x/*" covers "/x/" and the paths below it, never the bare "/x" (w8/325).
	if prefix, ok := strings.CutSuffix(pattern, "/*"); ok {
		return strings.HasPrefix(reqPath, prefix+"/")
	}
	return pattern == reqPath
}

// refusedHeaderRule reports a rule no response carries: a reserved
// framing/hop-by-hop name, an edge-owned name or a cross-tenant Set-Cookie
// (Domain attribute). The API refuses it, but a rule saved before that check or
// a hand-applied CR must not abort responses or leak cookies across
// shared-hosting tenants (w4/204, w34-routine/090).
func refusedHeaderRule(rule StaticHeader) bool {
	return reservedStaticHeader(rule.Name) || edgeOwnedHeader(rule.Name) || crossTenantSetCookie(rule.Name, rule.Value)
}

// applyHeaders adds every custom header whose path pattern matches reqPath. Set
// (not Add) so a repeated header name resolves to the last matching rule.
func applyHeaders(h http.Header, headers []StaticHeader, reqPath string) {
	for _, rule := range headers {
		if refusedHeaderRule(rule) {
			continue
		}
		if matchHeaderPattern(rule.Path, reqPath) {
			h.Set(rule.Name, rule.Value)
		}
	}
}

// applyErrorHeaders is applyHeaders for a resolved site's error response. It
// skips Content-Type too: http.Error owns it, and a custom one would make the
// error body lie about what it is (w4/m101). Callers that need a platform
// Retry-After must set it after this helper (see serveSiteBusy).
func applyErrorHeaders(h http.Header, headers []StaticHeader, reqPath string) {
	for _, rule := range headers {
		if refusedHeaderRule(rule) || http.CanonicalHeaderKey(rule.Name) == "Content-Type" {
			continue
		}
		if matchHeaderPattern(rule.Path, reqPath) {
			h.Set(rule.Name, rule.Value)
		}
	}
}

// serveSiteError writes an error for a resolved site. Custom headers apply
// before http.Error so every error class for a known site carries the
// visitor's matching rules (w4/m101), except a bare 404, which Render sends
// without them (serveBareNotFound, w8/322). A request that never
// resolved a site (an unknown host) stays on bare http.Error: there are no
// rules, and applying host-derived headers there would be an existence oracle.
func serveSiteError(w http.ResponseWriter, site Site, requestPath string, code int, msg string) {
	applyErrorHeaders(w.Header(), site.Headers, requestPath)
	http.Error(w, msg, code)
}

// serveSiteBusy is the shared 503 shed path (origin overload + live-body
// exhaustion). Platform Retry-After is set after custom headers so a customer
// rule cannot disable shedding backoff.
func serveSiteBusy(w http.ResponseWriter, r *http.Request, site Site, requestPath string) {
	noteOutcome(r, outcomeShed)
	applyErrorHeaders(w.Header(), site.Headers, requestPath)
	w.Header().Set("Retry-After", "1")
	http.Error(w, "server busy", http.StatusServiceUnavailable)
}

// serveSiteUnavailable answers a site the snapshot sees suspended with the
// activator's suspended response (w4/669, w4/755, w9/m788). It runs after the
// custom headers so a customer rule cannot overwrite X-Render-Routing,
// CF-Cache-Status, or inject Retry-After or Cache-Control.
func serveSiteUnavailable(w http.ResponseWriter, r *http.Request, site Site, requestPath string) {
	applyErrorHeaders(w.Header(), site.Headers, requestPath)
	notserving.WriteSuspended(w, r, notserving.SuspendedOptions{
		Platform:   site.PlatformSuspended,
		StaticSite: true,
	})
}

// normalizePath cleans a request path to a rooted, slash-separated form,
// preserving a trailing slash (which drives index.html defaulting).
func normalizePath(p string) string {
	if p == "" {
		return "/"
	}
	trailing := strings.HasSuffix(p, "/") && p != "/"
	c := path.Clean("/" + strings.TrimPrefix(p, "/"))
	if trailing && !strings.HasSuffix(c, "/") {
		c += "/"
	}
	return c
}

// holdsLineFeed reports whether a request path holds a line feed, which no
// redirect, rewrite or header rule of Render's matches, "/*" included: Render
// answers `/nope%0a` with the site's 404.html and `/llms.txt%0a` with llms.txt,
// each without the `/*` header rules the same site's `/nope` and `/llms.txt`
// carry, and a site whose misses rewrite to its index.html answers
// `/about%0a` 404 (captured 2026-12-22/23 on wc3v.onrender.com and three other
// Render static sites, w8-routine/483). A carriage return, a tab or a space
// matches as any other byte does.
func holdsLineFeed(p string) bool {
	return strings.IndexByte(p, '\n') >= 0
}

// hasGitSegment reports whether a site-relative path names git metadata: a
// ".git" directory or submodule gitfile at any depth.
func hasGitSegment(p string) bool {
	for seg := range strings.SplitSeq(p, "/") {
		if seg == ".git" {
			return true
		}
	}
	return false
}

// hostOnly strips a port from a Host header value.
func hostOnly(host string) string {
	h, _, _ := strings.Cut(host, ":")
	return h
}

// contentType serves Render's type for the extensions renderExtensionTypes
// names, else prefers the origin's content type, else infers from the
// extension, else falls back to binary/octet-stream. An unknown origin type in
// either spelling counts as none: the publish upload sets no type for an
// extension the AWS CLI doesn't know, and the store then reports
// binary/octet-stream (w4/581). The fallback is Render's answer for a file it
// has no type for (LICENSE, .nojekyll; w6/209, captured 2026-12-01).
func contentType(servedPath, originType string) string {
	ext := strings.ToLower(path.Ext(servedPath))
	if ct := renderExtensionTypes[ext]; ct != "" {
		return ct
	}
	if originType != "" && originType != "application/octet-stream" && originType != "binary/octet-stream" {
		return originType
	}
	if ct := staticExtensionTypes[ext]; ct != "" {
		return ct
	}
	if ct := mime.TypeByExtension(ext); ct != "" {
		return ct
	}
	return "binary/octet-stream"
}

// staticExtensionTypes are the IANA types of web extensions Go's built-in
// table lacks; the distroless image has no /etc/mime.types to add them.
var staticExtensionTypes = map[string]string{
	".woff":  "font/woff",
	".woff2": "font/woff2",
	".ttf":   "font/ttf",
	".otf":   "font/otf",
	".map":   "application/json",
	".yaml":  "application/yaml",
	".yml":   "application/yaml",
	".ogg":   "audio/ogg",
}

// renderExtensionTypes are the types Render's static sites serve for these
// extensions whatever the upload guessed (w8/326, captured 2026-11-14 on five
// Render sites). The publish uploader's Python 3.12 table stores text/javascript,
// text/xml and application/manifest+json instead. Render sends no charset on
// any of the three and leaves a manifest uncompressed. .mjs and .cjs were not
// captured, so they follow .js.
var renderExtensionTypes = map[string]string{
	".js":          "application/javascript",
	".mjs":         "application/javascript",
	".cjs":         "application/javascript",
	".xml":         "application/xml",
	".webmanifest": "binary/octet-stream",
}

// renderUnrewrittenExtensions are the extensions whose GET or HEAD miss no
// same-site rewrite rule answers on Render, so a `/* → /index.html` site
// answers a missing script, stylesheet, image or page 404 (its 404.html, else
// the bare page) instead of serving the index (w8-routine/432). Captured
// 2026-12-10 on Render's wrappedforlinkedin demo and five other Render static
// sites, each extension with a unique missing name: these 23 skipped the rule,
// while json, svg, ico, woff2, mjs, map, wasm, xml, webp and others, an
// extensionless path and an uppercase .JS were rewritten. The key is path.Ext
// of the request path, case-sensitive, query excluded. Redirect rules and
// external rewrites still apply to these paths, as on Render.
var renderUnrewrittenExtensions = map[string]bool{
	".js": true, ".css": true, ".txt": true, ".png": true, ".html": true, ".htm": true,
	".php": true, ".jpg": true, ".jpeg": true, ".gif": true, ".pdf": true, ".mp3": true,
	".mp4": true, ".zip": true, ".doc": true, ".exe": true, ".wav": true, ".mov": true,
	".tiff": true, ".rar": true, ".avi": true, ".mpeg": true, ".flv": true,
}

// defaultCacheControl is the browser/CDN policy for every successful response,
// its 304, and the 404.html page (w8/322) without a matching custom
// Cache-Control rule: Render's static-site value, captured 2026-11-20 on five
// Render sites (w8/358). Revision prefixes keep origin objects immutable, but
// browsers key responses by public URL, which survives a republish, so
// max-age=0 makes a browser revalidate any filename, hashed-looking or not
// (w4/m160), and the ETag changes with the bytes. s-maxage=300 lets a shared
// cache in front of a custom domain keep a response five minutes, as on
// Render; bex puts no shared cache in front of static sites. Owners with
// content-addressed assets opt into long freshness through a header rule.
const defaultCacheControl = "public, max-age=0, s-maxage=300"

// defaultStrictTransportSecurity is what Render's static sites send on every
// successful response and the 404.html page (w8/194, w8/322) on the
// onrender.com host, whatever the site's own HSTS rule says, and never on a
// custom domain (w6/206): HTTPS only, ten years, subdomains, preloadable.
const defaultStrictTransportSecurity = "max-age=315360000; includeSubdomains; preload"
