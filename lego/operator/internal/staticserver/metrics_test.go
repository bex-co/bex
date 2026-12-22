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
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
	"golang.org/x/sync/semaphore"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w37/m1133: the static server's own telemetry. Each test reads the counters
// a request moved and asserts that nothing else moved.

// instrumentedHandler is newTestHandler reporting to fresh metrics.
func instrumentedHandler(t *testing.T, site Site, objs map[string]Object) (*Handler, *fakeOrigin, *Metrics) {
	t.Helper()
	h, origin := newTestHandler(t, site, objs)
	m := NewMetrics()
	return h.Instrument(m), origin, m
}

// requestCounts is every requests_total series that is not zero.
func requestCounts(m *Metrics) map[requestOutcome]float64 {
	got := map[requestOutcome]float64{}
	for _, o := range allOutcomes {
		if v := testutil.ToFloat64(m.requests.WithLabelValues(string(o))); v != 0 {
			got[o] = v
		}
	}
	return got
}

// shedCounts is every sheds_total series that is not zero.
func shedCounts(m *Metrics) map[shedReason]float64 {
	got := map[shedReason]float64{}
	for _, s := range allShedReasons {
		if v := testutil.ToFloat64(m.sheds.WithLabelValues(string(s))); v != 0 {
			got[s] = v
		}
	}
	return got
}

// fetchCounts is every origin_fetches_total series that is not zero, keyed
// "path/result".
func fetchCounts(m *Metrics) map[string]float64 {
	got := map[string]float64{}
	for _, p := range []originPath{originGet, originStream} {
		for _, r := range []originResult{originOK, originNotFound, originCanceled, originError} {
			if v := testutil.ToFloat64(m.originFetches.WithLabelValues(string(p), string(r))); v != 0 {
				got[string(p)+"/"+string(r)] = v
			}
		}
	}
	return got
}

// observations is how many values a histogram series holds.
func observations(t *testing.T, o prometheus.Observer) uint64 {
	t.Helper()
	var d dto.Metric
	if err := o.(prometheus.Metric).Write(&d); err != nil {
		t.Fatal(err)
	}
	return d.GetHistogram().GetSampleCount()
}

func wantCounts[K comparable](t *testing.T, what string, got, want map[K]float64) {
	t.Helper()
	if !maps.Equal(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// getGone is a GET of path whose visitor has already gone.
func getGone(t *testing.T, h http.Handler, path string) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+testHost+path, nil))
}

// untilCanceledOrigin answers no Get until its context ends.
type untilCanceledOrigin struct{}

func (untilCanceledOrigin) Get(ctx context.Context, _ string) (Object, error) {
	<-ctx.Done()
	return Object{}, fmt.Errorf("staticserver: get: %w", ctx.Err())
}

func TestEveryFamilyIsServedAtZeroWithClosedLabels(t *testing.T) {
	m := NewMetrics()
	rec := httptest.NewRecorder()
	m.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	text := rec.Body.String()
	for _, series := range []string{
		`bex_static_server_requests_total{outcome="hit"} 0`,
		`bex_static_server_requests_total{outcome="degraded"} 0`,
		`bex_static_server_origin_fetches_total{path="get",result="error"} 0`,
		`bex_static_server_origin_fetches_total{path="stream",result="canceled"} 0`,
		`bex_static_server_origin_fetch_duration_seconds_count{path="stream"} 0`,
		`bex_static_server_origin_bytes_total{path="get"} 0`,
		`bex_static_server_cache_bytes 0`,
		`bex_static_server_cache_entries{kind="negative"} 0`,
		`bex_static_server_cache_evictions_total{kind="positive"} 0`,
		`bex_static_server_encode_duration_seconds_count{coding="gzip"} 0`,
		`bex_static_server_encode_fallbacks_total{reason="body_lease_busy"} 0`,
		`bex_static_server_admission_wait_seconds_count 0`,
		`bex_static_server_sheds_total{reason="external_proxy"} 0`,
	} {
		if !strings.Contains(text, series+"\n") {
			t.Errorf("exposition lacks %s", series)
		}
	}
	// Only the server's own families: no Go or process collector, and no
	// global registration another importer would collide with.
	for line := range strings.SplitSeq(text, "\n") {
		if line != "" && !strings.HasPrefix(line, "#") && !strings.HasPrefix(line, "bex_static_server_") {
			t.Errorf("exposition serves %q", line)
		}
	}
	if n := testutil.CollectAndCount(m.requests); n != len(allOutcomes) {
		t.Errorf("requests_total has %d series, want one per outcome (%d)", n, len(allOutcomes))
	}
	if n := testutil.CollectAndCount(m.sheds); n != len(allShedReasons) {
		t.Errorf("sheds_total has %d series, want one per reason (%d)", n, len(allShedReasons))
	}
	if n := testutil.CollectAndCount(m.cacheDiskErrors); n != len(allDiskOps) {
		t.Errorf("cache_disk_errors_total has %d series, want one per operation (%d)", n, len(allDiskOps))
	}
	if n := testutil.CollectAndCount(m.peerForwards); n != len(allPeerResults) {
		t.Errorf("peer_forwards_total has %d series, want one per result (%d)", n, len(allPeerResults))
	}
}

func TestEveryAnswerCountsItsOutcomeOnce(t *testing.T) {
	page := Object{Body: []byte("<p>page</p>"), ContentType: "text/html"}
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "api")
	}))
	defer upstream.Close()

	cases := []struct {
		name    string
		site    Site
		objs    map[string]Object
		prepare func(*Handler, *fakeOrigin)
		// requests are sent in order; the last one's code is checked.
		requests []string
		header   http.Header
		method   string
		code     int
		want     map[requestOutcome]float64
	}{
		{name: "a first read fetches", requests: []string{"/page.html"}, code: 200,
			want: map[requestOutcome]float64{outcomeMiss: 1}},
		{name: "a second read is cached", requests: []string{"/page.html", "/page.html"}, code: 200,
			want: map[requestOutcome]float64{outcomeMiss: 1, outcomeHit: 1}},
		{name: "a streamed file", objs: map[string]Object{key("big.bin"): (&fakeStream{data: largeFile()}).object("application/octet-stream", `"big"`)},
			requests: []string{"/big.bin"}, header: http.Header{"Range": {"bytes=0-99"}}, code: 206,
			want: map[requestOutcome]float64{outcomeBypass: 1}},
		{name: "a redirect rule", site: Site{Routes: []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/old", Destination: "/new"}}},
			requests: []string{"/old"}, code: 301, want: map[requestOutcome]float64{outcomeRedirect: 1}},
		{name: "an unsafe redirect", site: Site{Routes: []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/old/*", Destination: "/:splat"}}},
			requests: []string{"/old/%5Cevil.example"}, code: 400, want: map[requestOutcome]float64{outcomeInvalidRule: 1}},
		{name: "an unrooted rewrite", site: Site{Routes: []appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/fn/*", Destination: "replace_with_api_url/*"}}},
			requests: []string{"/fn/graphql"}, code: 400, want: map[requestOutcome]float64{outcomeInvalidRule: 1}},
		{name: "an external rewrite", site: externalSite(upstream.URL + "/*"),
			prepare:  func(h *Handler, _ *fakeOrigin) { h.external = newExternalProxy(func(net.IP) bool { return false }) },
			requests: []string{"/api/x"}, code: 200, want: map[requestOutcome]float64{outcomeRewriteExternal: 1}},
		{name: "an external rewrite's failure is the destination's", site: externalSite("http://127.0.0.1:1/*"),
			requests: []string{"/api/x"}, code: 502, want: map[requestOutcome]float64{outcomeRewriteExternal: 1}},
		{name: "a missing file", requests: []string{"/missing.css"}, code: 404,
			want: map[requestOutcome]float64{outcomeNotFound: 1}},
		{name: "a missing file with the site's 404 page", site: Site{NoSPAFallback: true},
			objs: map[string]Object{key("404.html"): page}, requests: []string{"/missing"}, code: 404,
			want: map[requestOutcome]float64{outcomeNotFound: 1}},
		{name: "git metadata", objs: map[string]Object{key(".git/config"): page}, requests: []string{"/.git/config"}, code: 404,
			want: map[requestOutcome]float64{outcomeNotFound: 1}},
		{name: "a suspended site", site: Site{Unavailable: true}, requests: []string{"/page.html"}, code: 503,
			want: map[requestOutcome]float64{outcomeSuspended: 1}},
		{name: "no live-body room", prepare: func(h *Handler, _ *fakeOrigin) { h.liveBodies = semaphore.NewWeighted(1) },
			requests: []string{"/page.html"}, code: 503, want: map[requestOutcome]float64{outcomeShed: 1}},
		{name: "an origin failure", prepare: func(_ *Handler, o *fakeOrigin) { o.errs[key("page.html")] = errors.New("boom") },
			requests: []string{"/page.html"}, code: 502, want: map[requestOutcome]float64{outcomeOriginError: 1}},
		{name: "another method", method: http.MethodPost, requests: []string{"/page.html"}, code: 200,
			want: map[requestOutcome]float64{outcomeOtherMethod: 1}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			objs := tc.objs
			if objs == nil {
				objs = map[string]Object{key("page.html"): page}
			}
			h, origin, m := instrumentedHandler(t, tc.site, objs)
			if tc.prepare != nil {
				tc.prepare(h, origin)
			}
			var rec *httptest.ResponseRecorder
			for _, p := range tc.requests {
				rec = doWith(h, cmp.Or(tc.method, http.MethodGet), p, tc.header)
			}
			if rec.Code != tc.code {
				t.Fatalf("last answer = %d, want %d", rec.Code, tc.code)
			}
			wantCounts(t, "requests_total", requestCounts(m), tc.want)
		})
	}
}

func TestARevalidationIsNotModified(t *testing.T) {
	h, _, m := instrumentedHandler(t, Site{}, map[string]Object{key("page.html"): {Body: []byte("<p>page</p>"), ContentType: "text/html"}})
	tag := do(h, http.MethodGet, "/page.html").Header().Get("Etag")
	if rec := doWith(h, http.MethodGet, "/page.html", http.Header{"If-None-Match": {tag}}); rec.Code != http.StatusNotModified {
		t.Fatalf("revalidation = %d, want 304", rec.Code)
	}
	wantCounts(t, "requests_total", requestCounts(m), map[requestOutcome]float64{outcomeMiss: 1, outcomeNotModified: 1})
}

func TestUnknownHostsAndTheDegradedServerCountTheirOwn(t *testing.T) {
	h, _, m := instrumentedHandler(t, Site{}, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "http://elsewhere.onbex.co/", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("unknown host = %d", rec.Code)
	}
	degraded := m.Degraded(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "static origin not configured", http.StatusServiceUnavailable)
	}))
	degraded.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "http://"+testHost+"/", nil))
	wantCounts(t, "requests_total", requestCounts(m), map[requestOutcome]float64{outcomeUnknownHost: 1, outcomeDegraded: 1})
}

// A visitor who leaves while its file is fetched is not an origin error, and
// the fetch it gave up is not a store error either.
func TestAClientThatLeavesIsNotAnOriginError(t *testing.T) {
	m := NewMetrics()
	h := New(staticResolver{host: testHost, site: Site{AppID: appID, Revision: rev}}, untilCanceledOrigin{}, 1<<20).Instrument(m)
	getGone(t, h, "/page.html")
	wantCounts(t, "requests_total", requestCounts(m), map[requestOutcome]float64{outcomeClientCanceled: 1})
	wantCounts(t, "origin_fetches_total", fetchCounts(m), map[string]float64{"get/canceled": 1})
	if n := observations(t, m.originFetchDuration.WithLabelValues("get")); n != 0 {
		t.Errorf("a canceled fetch's duration was observed (%d)", n)
	}
}

func TestOriginGetsCountResultBytesAndLatency(t *testing.T) {
	h, origin, m := instrumentedHandler(t, Site{}, map[string]Object{key("page.html"): {Body: []byte("123456789"), ContentType: "text/html"}})
	origin.errs[key("boom.css")] = errors.New("store down")
	for _, p := range []string{"/page.html", "/page.html", "/missing.css", "/boom.css"} {
		do(h, http.MethodGet, p)
	}
	wantCounts(t, "origin_fetches_total", fetchCounts(m), map[string]float64{"get/ok": 1, "get/not_found": 1, "get/error": 1})
	if got := testutil.ToFloat64(m.originBytes.WithLabelValues("get")); got != 9 {
		t.Errorf("origin_bytes_total{path=get} = %v, want the one fetched body's 9", got)
	}
	if n := observations(t, m.originFetchDuration.WithLabelValues("get")); n != 3 {
		t.Errorf("get fetch durations observed = %d, want 3 (ok, not_found, error)", n)
	}
}

// The real S3 origin's answers, through the handler: a missing key is the
// store's NoSuchKey, a denial an error, and a file past the in-memory bound a
// metadata get and then one ranged stream of exactly the bytes sent.
func TestS3OriginFetchesAreCountedOnBothPaths(t *testing.T) {
	big := &fakeS3Object{size: maxOriginObjectBytes + 1, tag: `"big"`, contentType: "application/octet-stream"}
	origin := newTestS3Origin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bex-static/site/rev-1/big.bin": // not text, so a Range addresses it
			r.URL.Path = bigObjectPath
			big.ServeHTTP(w, r)
		case "/bex-static/site/rev-1/index.html":
			w.Header().Set("Content-Type", "text/html")
			_, _ = io.WriteString(w, "hello")
		case "/bex-static/site/rev-1/denied.css":
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusForbidden)
			_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><Message>denied</Message></Error>`)
		default:
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, `<Error><Code>NoSuchKey</Code><Message>missing</Message></Error>`)
		}
	}))
	m := NewMetrics()
	h := New(staticResolver{host: testHost, site: Site{Prefix: "site/rev-1/"}}, origin, 1<<20).Instrument(m)
	for path, code := range map[string]int{"/": 200, "/missing.css": 404, "/denied.css": 502} {
		if rec := do(h, http.MethodGet, path); rec.Code != code {
			t.Fatalf("GET %s = %d, want %d", path, rec.Code, code)
		}
	}
	if rec := doWith(h, http.MethodGet, "/big.bin", http.Header{"Range": {"bytes=100-199"}}); rec.Code != http.StatusPartialContent || rec.Body.Len() != 100 {
		t.Fatalf("ranged GET of the streamed file = %d with %d bytes", rec.Code, rec.Body.Len())
	}
	wantCounts(t, "origin_fetches_total", fetchCounts(m), map[string]float64{
		"get/ok": 2, "get/not_found": 1, "get/error": 1, "stream/ok": 1,
	})
	if got := testutil.ToFloat64(m.originBytes.WithLabelValues("stream")); got != 100 {
		t.Errorf("origin_bytes_total{path=stream} = %v, want the range's 100", got)
	}
	if got := testutil.ToFloat64(m.originBytes.WithLabelValues("get")); got != 5 {
		t.Errorf("origin_bytes_total{path=get} = %v, want index.html's 5 (a streamed file's metadata get holds no body)", got)
	}
	if n := observations(t, m.originFetchDuration.WithLabelValues("stream")); n != 1 {
		t.Errorf("stream fetch durations observed = %d, want 1", n)
	}
}

func TestStreamedFetchesCountFailuresAndCancels(t *testing.T) {
	t.Run("a store that refuses the span", func(t *testing.T) {
		stream := &fakeStream{data: largeFile(), fail: errors.New("store down")}
		h, _, m := instrumentedHandler(t, Site{}, map[string]Object{key("big.bin"): stream.object("application/octet-stream", `"big"`)})
		if rec := doWith(h, http.MethodGet, "/big.bin", http.Header{"Range": {"bytes=0-99"}}); rec.Code != http.StatusBadGateway {
			t.Fatalf("GET = %d, want 502", rec.Code)
		}
		wantCounts(t, "origin_fetches_total", fetchCounts(m), map[string]float64{"get/ok": 1, "stream/error": 1})
		wantCounts(t, "requests_total", requestCounts(m), map[requestOutcome]float64{outcomeOriginError: 1})
	})
	t.Run("a visitor who leaves mid-stream", func(t *testing.T) {
		stream := &fakeStream{data: largeFile()}
		h, _, m := instrumentedHandler(t, Site{}, map[string]Object{key("big.bin"): stream.object("application/octet-stream", `"big"`)})
		ctx, cancel := context.WithCancel(t.Context())
		req := httptest.NewRequestWithContext(ctx, http.MethodGet, "http://"+testHost+"/big.bin", nil)
		req.Header.Set("Range", "bytes=0-4194303")
		func() {
			defer func() {
				if p := recover(); p != nil && p != http.ErrAbortHandler {
					panic(p)
				}
			}()
			h.ServeHTTP(&leavingWriter{ResponseRecorder: httptest.NewRecorder(), leave: cancel}, req)
		}()
		wantCounts(t, "origin_fetches_total", fetchCounts(m), map[string]float64{"get/ok": 1, "stream/canceled": 1})
		wantCounts(t, "requests_total", requestCounts(m), map[requestOutcome]float64{outcomeClientCanceled: 1})
		if got := testutil.ToFloat64(m.originBytes.WithLabelValues("stream")); got <= 0 || got >= 4<<20 {
			t.Errorf("origin_bytes_total{path=stream} = %v, want the bytes read before the visitor left", got)
		}
	})
}

// leavingWriter is a client that goes away after its first body write.
type leavingWriter struct {
	*httptest.ResponseRecorder
	leave func()
	once  sync.Once
}

func (w *leavingWriter) Write(p []byte) (int, error) {
	n, err := w.ResponseRecorder.Write(p)
	w.once.Do(w.leave)
	return n, err
}

func TestTheCacheReportsItsBudgetEntriesAndEvictions(t *testing.T) {
	m := NewMetrics()
	c := newCache(4 << 10) // its negative share is 512 bytes
	c.metrics = m
	for i := range 4 {
		c.put("site", fmt.Sprintf("k%d", i), Object{Body: make([]byte, 800)})
	}
	c.put("site", "miss-1", Object{negative: true})
	c.put("site", "miss-2", Object{negative: true})
	if got := testutil.ToFloat64(m.cacheEvictions.WithLabelValues(cachePositive)); got != 1 {
		t.Errorf("positive evictions = %v, want 1 (the fourth object needs a third's room)", got)
	}
	if got := testutil.ToFloat64(m.cacheEvictions.WithLabelValues(cacheNegative)); got != 1 {
		t.Errorf("negative evictions = %v, want 1 (one miss fits the share)", got)
	}
	if got := testutil.ToFloat64(m.cacheEntries.WithLabelValues(cachePositive)); got != 3 {
		t.Errorf("positive entries = %v, want 3", got)
	}
	if got := testutil.ToFloat64(m.cacheEntries.WithLabelValues(cacheNegative)); got != 1 {
		t.Errorf("negative entries = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.cacheBytes); got != float64(c.used) || got == 0 {
		t.Errorf("cache_bytes = %v, want what the cache charges (%d)", got, c.used)
	}
}

func TestCompressionReportsItsTimeAndEveryFallback(t *testing.T) {
	body := repeated("body { color: red }\n")
	objs := map[string]Object{key("app.css"): {Body: body, ContentType: "text/css"}}
	fallbacks := func(m *Metrics) map[encodeFallback]float64 {
		got := map[encodeFallback]float64{}
		for _, f := range []encodeFallback{fallbackSlotBusy, fallbackEncodeLeaseBusy, fallbackBodyLeaseBusy, fallbackEncodeError} {
			if v := testutil.ToFloat64(m.encodeFallbacks.WithLabelValues(string(f))); v != 0 {
				got[f] = v
			}
		}
		return got
	}

	h, _, m := instrumentedHandler(t, Site{}, objs)
	assertBrotli(t, "br", doWith(h, http.MethodGet, "/app.css", brHeader("br")), body)
	if n := observations(t, m.encodeDuration.WithLabelValues(codingBrotli)); n != 1 {
		t.Errorf("br encodes observed = %d, want 1", n)
	}
	// The variant is cached; a live-body budget with room for the identity
	// body only leaves the br body nowhere to go.
	h.liveBodies = semaphore.NewWeighted(int64(len(body)) + 1)
	assertIdentity(t, "no room for the br body", doWith(h, http.MethodGet, "/app.css", brHeader("br")), body)
	wantCounts(t, "encode_fallbacks_total", fallbacks(m), map[encodeFallback]float64{fallbackBodyLeaseBusy: 1})

	h, _, m = instrumentedHandler(t, Site{}, objs)
	h.liveBodies = semaphore.NewWeighted(int64(len(body)) + 1)
	assertIdentity(t, "no room to encode", doWith(h, http.MethodGet, "/app.css", brHeader("br")), body)
	wantCounts(t, "encode_fallbacks_total", fallbacks(m), map[encodeFallback]float64{fallbackEncodeLeaseBusy: 1})

	h, _, m = instrumentedHandler(t, Site{}, objs)
	h.encodeWaits.wait = 0
	defer holdSiteEncode(t, h)()
	assertIdentity(t, "no encode slot", doWith(h, http.MethodGet, "/app.css", brHeader("br")), body)
	wantCounts(t, "encode_fallbacks_total", fallbacks(m), map[encodeFallback]float64{fallbackSlotBusy: 1})

	h, _, m = instrumentedHandler(t, Site{}, objs)
	if _, ok := h.encodedVariant(context.Background(), "compress", appID, "app.css", Object{Body: body}); ok {
		t.Fatal("an unknown coding encoded")
	}
	wantCounts(t, "encode_fallbacks_total", fallbacks(m), map[encodeFallback]float64{fallbackEncodeError: 1})
}

// Each cap that refuses a request names itself. A waiter that times out names
// the cap its last try met, so a visitor held to its own cap stays apart from
// a site or a replica out of capacity.
func TestEveryCapShedsUnderItsOwnReason(t *testing.T) {
	const client = "192.0.2.1" // httptest.NewRequest's peer
	page := map[string]Object{key("page.html"): {Body: []byte("page"), ContentType: "text/html"}}
	streamed := map[string]Object{key("big.bin"): (&fakeStream{data: largeFile()}).object("application/octet-stream", `"big"`)}
	ranged := http.Header{"Range": {"bytes=0-99"}}
	holdN := func(n int, take func(int) bool) {
		for i := range n {
			if !take(i) {
				t.Fatalf("could not take slot %d", i)
			}
		}
	}
	cases := []struct {
		name    string
		objs    map[string]Object
		path    string
		header  http.Header
		prepare func(*Handler)
		want    shedReason
	}{
		{name: "the client's fetches", path: "/page.html", want: shedFetchClient, prepare: func(h *Handler) {
			holdN(defaultMaxClientFetches, func(int) bool { return h.clients.acquire(client) })
		}},
		{name: "the site's fetches", path: "/page.html", want: shedFetchSite, prepare: func(h *Handler) {
			holdN(defaultMaxSiteFetches, func(int) bool { return h.gate.acquire(appID) })
		}},
		{name: "the replica's fetches", path: "/page.html", want: shedFetchGlobal, prepare: func(h *Handler) {
			holdN(defaultMaxConcurrentFetches, func(i int) bool { return h.gate.acquire(fmt.Sprintf("other-%d", i)) })
		}},
		{name: "the replica's fetch bytes", path: "/page.html", want: shedFetchBytes, prepare: func(h *Handler) {
			h.gate = newFetchGate(defaultMaxConcurrentFetches, maxOriginObjectBytes, defaultMaxSiteFetches)
			holdN(1, func(int) bool { return h.gate.lease().reserve(maxOriginObjectBytes) })
		}},
		{name: "the client's waiting room", path: "/page.html", want: shedWaiterClient, prepare: func(h *Handler) {
			h.admission.maxPerClient = 0
			holdN(defaultMaxSiteFetches, func(int) bool { return h.gate.acquire(appID) })
		}},
		{name: "the replica's waiting room", path: "/page.html", want: shedWaiterGlobal, prepare: func(h *Handler) {
			h.admission.maxWaiters = 0
			holdN(defaultMaxClientFetches, func(int) bool { return h.clients.acquire(client) })
		}},
		{name: "a server that never waits", path: "/page.html", want: shedFetchSite, prepare: func(h *Handler) {
			h.admission.wait = 0
			holdN(defaultMaxSiteFetches, func(int) bool { return h.gate.acquire(appID) })
		}},
		{name: "the live bodies", path: "/page.html", want: shedLiveBodies, prepare: func(h *Handler) {
			h.liveBodies = semaphore.NewWeighted(1)
		}},
		{name: "the client's streams", objs: streamed, path: "/big.bin", header: ranged, want: shedStreamClient, prepare: func(h *Handler) {
			holdN(defaultMaxClientStreams, func(int) bool { return h.clientStreams.acquire(client) })
		}},
		{name: "the site's streams", objs: streamed, path: "/big.bin", header: ranged, want: shedStreamSite, prepare: func(h *Handler) {
			holdN(defaultMaxSiteStreams, func(int) bool { return h.streams.acquire(appID) })
		}},
		{name: "the replica's streams", objs: streamed, path: "/big.bin", header: ranged, want: shedStreamGlobal, prepare: func(h *Handler) {
			h.streams = newFetchGate(2, 0, 2)
			holdN(2, func(i int) bool { return h.streams.acquire(fmt.Sprintf("other-%d", i)) })
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			objs := tc.objs
			if objs == nil {
				objs = page
			}
			h, _, m := instrumentedHandler(t, Site{}, objs)
			h.admission.wait = 20 * time.Millisecond
			tc.prepare(h)
			if rec := doWith(h, http.MethodGet, tc.path, tc.header); rec.Code != http.StatusServiceUnavailable {
				t.Fatalf("GET %s = %d, want 503", tc.path, rec.Code)
			}
			wantCounts(t, "sheds_total", shedCounts(m), map[shedReason]float64{tc.want: 1})
			wantCounts(t, "requests_total", requestCounts(m), map[requestOutcome]float64{outcomeShed: 1})
			waited := uint64(1)
			// A body with no room in the byte budget is refused once the store
			// has said its length, and does not wait.
			if h.admission.wait <= 0 || tc.want == shedWaiterClient || tc.want == shedWaiterGlobal || tc.want == shedLiveBodies || tc.want == shedFetchBytes {
				waited = 0
			}
			if n := observations(t, m.admissionWait); n != waited {
				t.Errorf("admission waits observed = %d, want %d", n, waited)
			}
		})
	}
}

func TestAFullProxyGateShedsTheExternalRewrite(t *testing.T) {
	h, _, m := instrumentedHandler(t, externalSite("https://api.example.com/*"), nil)
	h.external.gate = newFetchGate(1, 0, 1)
	if !h.external.gate.acquire(appID) {
		t.Fatal("could not fill the proxy gate")
	}
	if rec := do(h, http.MethodGet, "/api/x"); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("GET = %d, want 503", rec.Code)
	}
	wantCounts(t, "sheds_total", shedCounts(m), map[shedReason]float64{shedExternalProxy: 1})
	wantCounts(t, "requests_total", requestCounts(m), map[requestOutcome]float64{outcomeShed: 1})
}

// A request whose visitor leaves while it waits for a slot is not shed.
func TestAWaiterWhoLeavesIsNotShed(t *testing.T) {
	h, _, m := instrumentedHandler(t, Site{}, map[string]Object{key("page.html"): {Body: []byte("page")}})
	h.admission.wait = 5 * time.Second
	for range defaultMaxSiteFetches {
		if !h.gate.acquire(appID) {
			t.Fatal("could not fill the site's slots")
		}
	}
	getGone(t, h, "/page.html")
	wantCounts(t, "sheds_total", shedCounts(m), map[shedReason]float64{})
	wantCounts(t, "requests_total", requestCounts(m), map[requestOutcome]float64{outcomeClientCanceled: 1})
}

// No series a request moves carries its host, path or object key.
func TestNoLabelNamesATenantHostOrPath(t *testing.T) {
	h, origin, m := instrumentedHandler(t, Site{Routes: []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/old", Destination: "/new"}}},
		map[string]Object{key("page.html"): {Body: []byte("page"), ContentType: "text/html"}})
	origin.errs[key("boom.css")] = errors.New("store down")
	for _, p := range []string{"/page.html", "/page.html", "/missing.css", "/boom.css", "/old"} {
		do(h, http.MethodGet, p)
	}
	families, err := m.registry.Gather()
	if err != nil {
		t.Fatal(err)
	}
	allowed := map[string]bool{"outcome": true, "path": true, "result": true, "kind": true, "coding": true, "reason": true, "op": true}
	for _, f := range families {
		for _, metric := range f.GetMetric() {
			for _, l := range metric.GetLabel() {
				if !allowed[l.GetName()] {
					t.Errorf("%s carries label %s", f.GetName(), l.GetName())
				}
				if v := l.GetValue(); strings.Contains(v, ".") || strings.Contains(v, "/") || strings.Contains(v, appID) {
					t.Errorf("%s{%s=%q} names a host, path or key", f.GetName(), l.GetName(), v)
				}
			}
		}
	}
}

// A handler without metrics records nothing and serves as before.
func TestAnUninstrumentedHandlerServes(t *testing.T) {
	h, _ := newTestHandler(t, Site{}, map[string]Object{key("page.html"): {Body: []byte("page"), ContentType: "text/html"}})
	if rec := do(h, http.MethodGet, "/page.html"); rec.Code != http.StatusOK || rec.Body.String() != "page" {
		t.Fatalf("GET = %d %q", rec.Code, rec.Body)
	}
	var m *Metrics
	m.shed(shedLiveBodies)
	m.request(t.Context(), outcomeHit)
	m.originFetch(t.Context(), originGet, nil, time.Second)
}
