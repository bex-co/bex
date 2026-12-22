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
	"io"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// Metrics is the static server's own telemetry (w37/m1133, ADR010 § Static
// hosting path), served on its internal listener and never on the tenant port.
// It is a private registry, so the static-variants command, which imports this
// package, registers nothing. Every label is a closed set, created at zero: no
// host, site, path or object key is ever one. A nil *Metrics records nothing.
type Metrics struct {
	registry *prometheus.Registry

	requests            *prometheus.CounterVec
	originFetches       *prometheus.CounterVec
	originFetchDuration *prometheus.HistogramVec
	originBytes         *prometheus.CounterVec
	cacheBytes          prometheus.Gauge
	cacheEntries        *prometheus.GaugeVec
	cacheEvictions      *prometheus.CounterVec
	cacheDiskBytes      prometheus.Gauge
	cacheDiskEntries    prometheus.Gauge
	cacheDiskErrors     *prometheus.CounterVec
	encodeDuration      *prometheus.HistogramVec
	encodeFallbacks     *prometheus.CounterVec
	admissionWait       prometheus.Histogram
	sheds               *prometheus.CounterVec
	peers               prometheus.Gauge
	peerForwards        *prometheus.CounterVec
}

// requestOutcome is what a request ended in: the closed label of
// bex_static_server_requests_total. A published file is a hit when its bytes
// came from the pod's cache, a miss when this request fetched them into it,
// and a bypass when they stream from the store (above maxOriginObjectBytes),
// which no cache holds.
type requestOutcome string

const (
	outcomeHit             requestOutcome = "hit"
	outcomeMiss            requestOutcome = "miss"
	outcomeNotModified     requestOutcome = "not_modified"
	outcomeBypass          requestOutcome = "bypass"
	outcomeRedirect        requestOutcome = "redirect"
	outcomeInvalidRule     requestOutcome = "invalid_rule"
	outcomeRewriteExternal requestOutcome = "rewrite_external"
	outcomeNotFound        requestOutcome = "not_found"
	outcomeSuspended       requestOutcome = "suspended"
	outcomeUnknownHost     requestOutcome = "unknown_host"
	outcomeShed            requestOutcome = "shed"
	outcomeOriginError     requestOutcome = "origin_error"
	outcomeClientCanceled  requestOutcome = "client_canceled"
	outcomeOtherMethod     requestOutcome = "other_method"
	outcomeDegraded        requestOutcome = "degraded"
)

var allOutcomes = []requestOutcome{
	outcomeHit, outcomeMiss, outcomeNotModified, outcomeBypass, outcomeRedirect, outcomeInvalidRule,
	outcomeRewriteExternal, outcomeNotFound, outcomeSuspended, outcomeUnknownHost, outcomeShed,
	outcomeOriginError, outcomeClientCanceled, outcomeOtherMethod, outcomeDegraded,
}

// originPath is how an origin fetch reads the store: get reads a whole object
// (or a streamed one's metadata) through the cache, stream reads a span of a
// streamed object for one response (stream.go).
type originPath string

const (
	originGet    originPath = "get"
	originStream originPath = "stream"
)

// originResult is how an origin fetch ended. A missing key and a fetch nobody
// waits for any more are the visitor's, not the store's, so neither is an
// error.
type originResult string

const (
	originOK       originResult = "ok"
	originNotFound originResult = "not_found"
	originCanceled originResult = "canceled"
	originError    originResult = "error"
)

// encodeFallback is why a response that could have been compressed was sent
// identity instead (encoding.go).
type encodeFallback string

const (
	fallbackSlotBusy        encodeFallback = "slot_busy"
	fallbackEncodeLeaseBusy encodeFallback = "encode_lease_busy"
	fallbackBodyLeaseBusy   encodeFallback = "body_lease_busy"
	fallbackEncodeError     encodeFallback = "encode_error"
)

// shedReason names the cap that refused a request capacity it needed. The
// client caps (fetch_client, waiter_client, stream_client) hold back one
// visitor; every other reason is capacity a site or the replica shares.
type shedReason string

const (
	shedFetchClient   shedReason = "fetch_client"
	shedFetchSite     shedReason = "fetch_site"
	shedFetchGlobal   shedReason = "fetch_global"
	shedFetchBytes    shedReason = "fetch_bytes"
	shedWaiterClient  shedReason = "waiter_client"
	shedWaiterGlobal  shedReason = "waiter_global"
	shedLiveBodies    shedReason = "live_bodies"
	shedStreamClient  shedReason = "stream_client"
	shedStreamSite    shedReason = "stream_site"
	shedStreamGlobal  shedReason = "stream_global"
	shedExternalProxy shedReason = "external_proxy"
)

var allShedReasons = []shedReason{
	shedFetchClient, shedFetchSite, shedFetchGlobal, shedFetchBytes, shedWaiterClient, shedWaiterGlobal,
	shedLiveBodies, shedStreamClient, shedStreamSite, shedStreamGlobal, shedExternalProxy,
}

// The families' name prefix, bex_static_server_.
const (
	metricsNamespace = "bex"
	metricsSubsystem = "static_server"
)

// NewMetrics builds the static server's registry with every series at zero, so
// a rate over a quiet series reads 0, not absent.
func NewMetrics() *Metrics {
	m := &Metrics{
		registry: prometheus.NewRegistry(),
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "requests_total",
			Help: "Requests the static server answered, by outcome: a published file is a hit (pod cache), a miss (fetched for this request) or a bypass (streamed from the store).",
		}, []string{"outcome"}),
		originFetches: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "origin_fetches_total",
			Help: "Object-store requests, by path (get: a whole object or a streamed one's metadata; stream: one span of a streamed object) and result.",
		}, []string{"path", "result"}),
		originFetchDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "origin_fetch_duration_seconds",
			Help:    "Object-store request latency by path, canceled fetches left out: a get to its whole body, a stream to its response headers.",
			Buckets: []float64{.005, .01, .025, .05, .1, .25, .5, 1, 2.5, 5, 10, 30},
		}, []string{"path"}),
		originBytes: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "origin_bytes_total",
			Help: "Body bytes read from the object store, by path: the store's egress to this replica.",
		}, []string{"path"}),
		cacheBytes: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "cache_bytes",
			Help: "Bytes the object cache charges against its in-memory budget: its entries, with the bodies it holds in memory (BEX_STATIC_CACHE_BYTES), or, with a cache directory, its index (BEX_STATIC_CACHE_INDEX_BYTES).",
		}),
		cacheEntries: prometheus.NewGaugeVec(prometheus.GaugeOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "cache_entries",
			Help: "Entries in the object cache, by kind: positive (an object or its variant) or negative (a confirmed miss or a failed encode).",
		}, []string{"kind"}),
		cacheEvictions: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "cache_evictions_total",
			Help: "Entries evicted from the object cache to make room, by kind.",
		}, []string{"kind"}),
		cacheDiskBytes: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "cache_disk_bytes",
			Help: "Bytes the object cache's files charge against its disk budget (BEX_STATIC_CACHE_DISK_BYTES), each rounded up to its 4 KiB blocks.",
		}),
		cacheDiskEntries: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "cache_disk_entries",
			Help: "Positive cache entries whose body is a file in the cache directory.",
		}),
		cacheDiskErrors: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "cache_disk_errors_total",
			Help: "Cache files that could not be written (the object is served uncached) or opened (it is fetched again), by operation.",
		}, []string{"op"}),
		encodeDuration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "encode_duration_seconds",
			Help:    "Time one on-the-fly compression of an object took, by coding.",
			Buckets: []float64{.0005, .001, .0025, .005, .01, .025, .05, .1, .25, .5, 1, 2.5},
		}, []string{"coding"}),
		encodeFallbacks: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "encode_fallbacks_total",
			Help: "Compressible responses sent identity instead, by reason: no encode slot, no live-body room for the encode or for its body, or a failed encode.",
		}, []string{"reason"}),
		admissionWait: prometheus.NewHistogram(prometheus.HistogramOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "admission_wait_seconds",
			Help:    "Time a fetch or stream over its cap waited for a slot, admitted or not.",
			Buckets: []float64{.001, .005, .01, .025, .05, .1, .25, .5, 1, 2.5},
		}),
		sheds: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "sheds_total",
			Help: "Fetches, streams and responses refused for capacity, by the cap that refused them; a waiter that timed out names the cap its last try met.",
		}, []string{"reason"}),
		peers: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "peers",
			Help: "Replicas this one routes requests among, itself included, as its last lookup of the peers Service found them.",
		}),
		peerForwards: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace, Subsystem: metricsSubsystem, Name: "peer_forwards_total",
			Help: "Requests forwarded to the replica that owns their path, by result: forwarded (the owner answered; it counts the request in requests_total), fallback (the owner could not be reached, so this replica served it) or canceled (the visitor left first).",
		}, []string{"result"}),
	}
	m.registry.MustRegister(m.requests, m.originFetches, m.originFetchDuration, m.originBytes, m.cacheBytes,
		m.cacheEntries, m.cacheEvictions, m.cacheDiskBytes, m.cacheDiskEntries, m.cacheDiskErrors,
		m.encodeDuration, m.encodeFallbacks, m.admissionWait, m.sheds, m.peers, m.peerForwards)
	for _, o := range allOutcomes {
		m.requests.WithLabelValues(string(o))
	}
	for _, p := range []originPath{originGet, originStream} {
		for _, r := range []originResult{originOK, originNotFound, originCanceled, originError} {
			m.originFetches.WithLabelValues(string(p), string(r))
		}
		m.originFetchDuration.WithLabelValues(string(p))
		m.originBytes.WithLabelValues(string(p))
	}
	for _, kind := range []string{cachePositive, cacheNegative} {
		m.cacheEntries.WithLabelValues(kind)
		m.cacheEvictions.WithLabelValues(kind)
	}
	for _, op := range allDiskOps {
		m.cacheDiskErrors.WithLabelValues(string(op))
	}
	for _, coding := range []string{codingBrotli, codingGzip} {
		m.encodeDuration.WithLabelValues(coding)
	}
	for _, f := range []encodeFallback{fallbackSlotBusy, fallbackEncodeLeaseBusy, fallbackBodyLeaseBusy, fallbackEncodeError} {
		m.encodeFallbacks.WithLabelValues(string(f))
	}
	for _, s := range allShedReasons {
		m.sheds.WithLabelValues(string(s))
	}
	for _, r := range allPeerResults {
		m.peerForwards.WithLabelValues(string(r))
	}
	m.peers.Set(1) // a replica routing to none
	return m
}

// Handler serves the Prometheus exposition.
func (m *Metrics) Handler() http.Handler {
	return promhttp.HandlerFor(m.registry, promhttp.HandlerOpts{})
}

// Degraded counts every request h answers as the degraded outcome: what the
// server answers while its object store is not configured (main.go).
func (m *Metrics) Degraded(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.ServeHTTP(w, r)
		m.request(r.Context(), outcomeDegraded)
	})
}

// Instrument reports h's requests, origin fetches, cache, compression,
// shedding and peer routing to m, and returns h.
func (h *Handler) Instrument(m *Metrics) *Handler {
	h.metrics = m
	h.cache.metrics = m
	h.admission.metrics = m
	h.peers.instrument(m)
	return h
}

// request counts a request that ended in o. One whose client went away before
// it was answered (ctx, the request's, ended) counts as client_canceled,
// whatever it was answered with: a fetch it gave up reads as an error, and a
// stream cut short as a file.
func (m *Metrics) request(ctx context.Context, o requestOutcome) {
	if m == nil {
		return
	}
	if ctx.Err() != nil {
		o = outcomeClientCanceled
	}
	m.requests.WithLabelValues(string(o)).Inc()
}

// originFetch counts one object-store request on path, made under ctx, that
// ended in err and whose answer took d.
func (m *Metrics) originFetch(ctx context.Context, path originPath, err error, d time.Duration) {
	if m == nil {
		return
	}
	result := fetchResult(ctx, err)
	m.originFetches.WithLabelValues(string(path), string(result)).Inc()
	if result != originCanceled {
		m.originFetchDuration.WithLabelValues(string(path)).Observe(d.Seconds())
	}
}

// fetchResult classifies an object-store request's error. A fetch whose own
// context was canceled was given up by every request waiting on it; one past
// its deadline (originFetchTimeout) is the store's fault.
func fetchResult(ctx context.Context, err error) originResult {
	switch {
	case err == nil:
		return originOK
	case errors.Is(err, ErrNotFound):
		return originNotFound
	case errors.Is(err, context.Canceled) || errors.Is(ctx.Err(), context.Canceled):
		return originCanceled
	}
	return originError
}

func (m *Metrics) originRead(path originPath, n int) {
	if m == nil || n <= 0 {
		return
	}
	m.originBytes.WithLabelValues(string(path)).Add(float64(n))
}

// Cache entry kinds.
const (
	cachePositive = "positive"
	cacheNegative = "negative"
)

// cacheCounts is what the cache holds: the bytes it charges in memory and on
// disk, and its entries by kind, those with a file among the positive ones.
type cacheCounts struct {
	bytes, diskBytes          int64
	positive, negative, files int
}

func (m *Metrics) cacheState(c cacheCounts) {
	if m == nil {
		return
	}
	m.cacheBytes.Set(float64(c.bytes))
	m.cacheEntries.WithLabelValues(cachePositive).Set(float64(c.positive))
	m.cacheEntries.WithLabelValues(cacheNegative).Set(float64(c.negative))
	m.cacheDiskBytes.Set(float64(c.diskBytes))
	m.cacheDiskEntries.Set(float64(c.files))
}

// diskOp is the cache file operation a disk error failed.
type diskOp string

const (
	diskWrite diskOp = "write"
	diskOpen  diskOp = "open"
)

var allDiskOps = []diskOp{diskWrite, diskOpen}

func (m *Metrics) cacheDiskError(op diskOp) {
	if m == nil {
		return
	}
	m.cacheDiskErrors.WithLabelValues(string(op)).Inc()
}

func (m *Metrics) cacheEvicted(negative bool) {
	if m == nil {
		return
	}
	kind := cachePositive
	if negative {
		kind = cacheNegative
	}
	m.cacheEvictions.WithLabelValues(kind).Inc()
}

func (m *Metrics) encoded(coding string, d time.Duration) {
	if m == nil {
		return
	}
	m.encodeDuration.WithLabelValues(coding).Observe(d.Seconds())
}

func (m *Metrics) encodeFellBack(f encodeFallback) {
	if m == nil {
		return
	}
	m.encodeFallbacks.WithLabelValues(string(f)).Inc()
}

func (m *Metrics) waited(d time.Duration) {
	if m == nil {
		return
	}
	m.admissionWait.Observe(d.Seconds())
}

func (m *Metrics) shed(reason shedReason) {
	if m == nil {
		return
	}
	m.sheds.WithLabelValues(string(reason)).Inc()
}

// peerResult is how a forward to a path's owner ended (peers.go).
type peerResult string

const (
	peerForwarded peerResult = "forwarded"
	peerFallback  peerResult = "fallback"
	peerCanceled  peerResult = "canceled"
)

var allPeerResults = []peerResult{peerForwarded, peerFallback, peerCanceled}

func (m *Metrics) peerForward(r peerResult) {
	if m == nil {
		return
	}
	m.peerForwards.WithLabelValues(string(r)).Inc()
}

func (m *Metrics) peerCount(n int) {
	if m == nil {
		return
	}
	m.peers.Set(float64(n))
}

// outcomeKey holds a request's *requestOutcome in its context while the
// handler is instrumented.
type outcomeKey struct{}

// noteOutcome records what r is ending in. The last note wins, so a response
// that fails after it was classified (a shed lease, a failed stream) reads as
// its failure.
func noteOutcome(r *http.Request, o requestOutcome) {
	if p, ok := r.Context().Value(outcomeKey{}).(*requestOutcome); ok {
		*p = o
	}
}

// originBody counts what a streamed span reads from the store, and once it is
// closed the span's request: failed if a read failed, its latency the time
// its answer took to arrive (latency).
type originBody struct {
	io.ReadCloser
	m       *Metrics
	ctx     context.Context
	latency time.Duration
	err     error
}

func (b *originBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.m.originRead(originStream, n)
	if err != nil && !errors.Is(err, io.EOF) && b.err == nil {
		b.err = err
	}
	return n, err
}

func (b *originBody) Close() error {
	b.m.originFetch(b.ctx, originStream, b.err, b.latency)
	return b.ReadCloser.Close()
}
