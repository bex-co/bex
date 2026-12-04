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
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"
)

func canonicalHeader(in http.Header) http.Header {
	hdr := make(http.Header, len(in))
	for k, vs := range in {
		for _, v := range vs {
			hdr.Add(k, v)
		}
	}
	return hdr
}

func TestResponseTTLDirectivesAndPrecedence(t *testing.T) {
	now := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)
	dateHeader := now.Format(http.TimeFormat)
	future5m := now.Add(5 * time.Minute).Format(http.TimeFormat)
	future10m := now.Add(10 * time.Minute).Format(http.TimeFormat)
	pastDate := now.Add(-1 * time.Hour).Format(http.TimeFormat)

	tests := []struct {
		name       string
		code       int
		header     http.Header
		wantTTL    time.Duration
		wantStatus string
	}{
		// Expires handling (RFC 9111 §5.3)
		{
			name:       "Expires 0 disables caching",
			code:       http.StatusOK,
			header:     http.Header{"Expires": {"0"}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name:       "Expires -1 disables caching",
			code:       http.StatusOK,
			header:     http.Header{"Expires": {"-1"}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name:       "Expires empty disables caching",
			code:       http.StatusOK,
			header:     http.Header{"Expires": {""}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name:       "Expires epoch disables caching",
			code:       http.StatusOK,
			header:     http.Header{"Expires": {"Thu, 01 Jan 1970 00:00:00 GMT"}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name:       "Expires in the past relative to Date disables caching",
			code:       http.StatusOK,
			header:     http.Header{"Date": {dateHeader}, "Expires": {pastDate}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name:       "Expires equal to Date disables caching",
			code:       http.StatusOK,
			header:     http.Header{"Date": {dateHeader}, "Expires": {dateHeader}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name:       "future Expires with Date computes Expires minus Date",
			code:       http.StatusOK,
			header:     http.Header{"Date": {dateHeader}, "Expires": {future5m}},
			wantTTL:    5 * time.Minute,
			wantStatus: "",
		},
		{
			name:       "future Expires without Date uses now",
			code:       http.StatusOK,
			header:     http.Header{"Expires": {future10m}},
			wantTTL:    10 * time.Minute,
			wantStatus: "",
		},
		{
			name:       "future Expires with invalid Date falls back to now",
			code:       http.StatusOK,
			header:     http.Header{"Date": {"not-a-date"}, "Expires": {future5m}},
			wantTTL:    5 * time.Minute,
			wantStatus: "",
		},
		{
			name:       "multiple Expires takes earliest",
			code:       http.StatusOK,
			header:     http.Header{"Date": {dateHeader}, "Expires": {future10m, future5m}},
			wantTTL:    5 * time.Minute,
			wantStatus: "",
		},
		{
			name:       "multiple Expires with one invalid disables caching",
			code:       http.StatusOK,
			header:     http.Header{"Date": {dateHeader}, "Expires": {future10m, "0"}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name:       "explicit max-age takes precedence over Expires 0",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"max-age=60"}, "Expires": {"0"}},
			wantTTL:    60 * time.Second,
			wantStatus: "",
		},
		{
			name:       "explicit s-maxage takes precedence over Expires",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"s-maxage=90"}, "Expires": {future10m}},
			wantTTL:    90 * time.Second,
			wantStatus: "",
		},
		{
			name:       "Cache-Control public without max-age still honors Expires 0",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"public"}, "Expires": {"0"}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},

		// CDN-Cache-Control vs Cache-Control precedence (RFC 9213)
		{
			name: "CDN-Cache-Control max-age overrides Cache-Control no-store",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"max-age=60"},
				"Cache-Control":     {"no-store"},
			},
			wantTTL:    60 * time.Second,
			wantStatus: "",
		},
		{
			name: "CDN-Cache-Control s-maxage beats CDN max-age and Cache-Control private",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"max-age=120, s-maxage=45"},
				"Cache-Control":     {"private, no-cache"},
			},
			wantTTL:    45 * time.Second,
			wantStatus: "",
		},
		{
			name: "CDN-Cache-Control max-age beats Cache-Control s-maxage",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"max-age=60"},
				"Cache-Control":     {"s-maxage=300"},
			},
			wantTTL:    60 * time.Second,
			wantStatus: "",
		},
		{
			name: "CDN-Cache-Control max-age=0 overrides Cache-Control max-age=600",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"max-age=0"},
				"Cache-Control":     {"max-age=600"},
			},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name: "CDN-Cache-Control no-store overrides Cache-Control max-age",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"no-store"},
				"Cache-Control":     {"public, max-age=600"},
			},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name: "CDN-Cache-Control public does not discard Cache-Control no-store",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"public"},
				"Cache-Control":     {"no-store"},
			},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name: "CDN-Cache-Control public does not discard Cache-Control private",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"public"},
				"Cache-Control":     {"private"},
			},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name: "CDN-Cache-Control public does not discard Cache-Control max-age",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"public"},
				"Cache-Control":     {"max-age=30"},
			},
			wantTTL:    30 * time.Second,
			wantStatus: "",
		},
		{
			name: "CDN-Cache-Control empty does not discard Cache-Control no-store",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {""},
				"Cache-Control":     {"no-store"},
			},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name: "CDN-Cache-Control malformed max-age falls back to Cache-Control no-store",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"max-age=bogus"},
				"Cache-Control":     {"no-store"},
			},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name: "CDN-Cache-Control unrecognized directive falls back to Cache-Control max-age",
			code: http.StatusOK,
			header: http.Header{
				"CDN-Cache-Control": {"no-transform, foo=bar"},
				"Cache-Control":     {"max-age=75"},
			},
			wantTTL:    75 * time.Second,
			wantStatus: "",
		},

		// RFC 9111 §1.2.2 / §5.2 directive parsing
		{
			name:       "malformed max-age ignored on default-cacheable status",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"max-age=bogus"}},
			wantTTL:    120 * time.Minute,
			wantStatus: "",
		},
		{
			name:       "negative max-age ignored per RFC 9111 §1.2.2",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"max-age=-10"}},
			wantTTL:    120 * time.Minute,
			wantStatus: "",
		},
		{
			name:       "malformed s-maxage ignored and valid max-age honored",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"s-maxage=bogus, max-age=42"}},
			wantTTL:    42 * time.Second,
			wantStatus: "",
		},
		{
			name:       "negative s-maxage ignored and valid max-age honored",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"s-maxage=-5, max-age=42"}},
			wantTTL:    42 * time.Second,
			wantStatus: "",
		},
		{
			name:       "trailing garbage after max-age ignored",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"max-age=60 seconds"}},
			wantTTL:    120 * time.Minute,
			wantStatus: "",
		},
		{
			name:       "delta-seconds overflow clamped to 2^31-1",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"max-age=99999999999999999999999"}},
			wantTTL:    maxFreshnessTTL,
			wantStatus: "",
		},
		{
			name:       "delta-seconds 2^31 clamped to 2^31-1",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"s-maxage=2147483648"}},
			wantTTL:    maxFreshnessTTL,
			wantStatus: "",
		},
		{
			name:       "quoted parameter with comma does not inject false opt-out",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {`x-ext="a, no-store, private", max-age=60`}},
			wantTTL:    60 * time.Second,
			wantStatus: "",
		},
		{
			name:       "quoted parameter with escaped quote parses cleanly",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {`x-ext="escaped\"quote, no-store", max-age="90"`}},
			wantTTL:    90 * time.Second,
			wantStatus: "",
		},
		{
			name:       "no-cache with quoted field-name list disables caching",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {`no-cache="Set-Cookie, Authorization", max-age=60`}},
			wantTTL:    0,
			wantStatus: statusBypass,
		},
		{
			name:       "case-insensitive directives and whitespace around equals",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"Public , Max-Age = 120 , S-MaxAge = \"45\""}},
			wantTTL:    45 * time.Second,
			wantStatus: "",
		},
		{
			name:       "duplicate max-age takes conservative minimum",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {"max-age=600", "max-age=30"}},
			wantTTL:    30 * time.Second,
			wantStatus: "",
		},
		{
			name:       "unterminated quoted max-age is ignored",
			code:       http.StatusOK,
			header:     http.Header{"Cache-Control": {`max-age="60`}},
			wantTTL:    120 * time.Minute,
			wantStatus: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hdr := canonicalHeader(tc.header)
			gotTTL, gotStatus := responseTTLAt(tc.code, hdr, now)
			if gotTTL != tc.wantTTL || gotStatus != tc.wantStatus {
				t.Fatalf("responseTTLAt(%d, %v) = (%v, %q), want (%v, %q)",
					tc.code, hdr, gotTTL, gotStatus, tc.wantTTL, tc.wantStatus)
			}
		})
	}
}

func TestResponseTTLStatusEligibility(t *testing.T) {
	now := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)
	future5m := now.Add(5 * time.Minute).Format(http.TimeFormat)

	tests := []struct {
		name       string
		code       int
		header     http.Header
		wantTTL    time.Duration
		wantStatus string
	}{
		// Default-cacheable statuses without directives
		{"200 default", http.StatusOK, nil, 120 * time.Minute, ""},
		{"206 default", http.StatusPartialContent, nil, 120 * time.Minute, ""},
		{"301 default", http.StatusMovedPermanently, nil, 120 * time.Minute, ""},
		{"302 default", http.StatusFound, nil, 20 * time.Minute, ""},
		{"303 default", http.StatusSeeOther, nil, 20 * time.Minute, ""},
		{"404 default", http.StatusNotFound, nil, 3 * time.Minute, ""},
		{"410 default", http.StatusGone, nil, 3 * time.Minute, ""},

		// Non-default statuses without Cache-Control return BYPASS (not DYNAMIC)
		{"203 without Cache-Control", http.StatusNonAuthoritativeInfo, nil, 0, statusBypass},
		{"204 without Cache-Control", http.StatusNoContent, nil, 0, statusBypass},
		{"300 without Cache-Control", http.StatusMultipleChoices, nil, 0, statusBypass},
		{"307 without Cache-Control", http.StatusTemporaryRedirect, nil, 0, statusBypass},
		{"308 without Cache-Control", http.StatusPermanentRedirect, nil, 0, statusBypass},
		{"403 without Cache-Control", http.StatusForbidden, nil, 0, statusBypass},
		{"405 without Cache-Control", http.StatusMethodNotAllowed, nil, 0, statusBypass},
		{"414 without Cache-Control", http.StatusRequestURITooLong, nil, 0, statusBypass},
		{"429 without Cache-Control", http.StatusTooManyRequests, nil, 0, statusBypass},

		// RFC-cacheable non-default statuses honor explicit freshness
		{"203 with public max-age", http.StatusNonAuthoritativeInfo, http.Header{"Cache-Control": {"public, max-age=60"}}, 60 * time.Second, ""},
		{"204 with public max-age", http.StatusNoContent, http.Header{"Cache-Control": {"public, max-age=60"}}, 60 * time.Second, ""},
		{"307 with public max-age", http.StatusTemporaryRedirect, http.Header{"Cache-Control": {"public, max-age=60"}}, 60 * time.Second, ""},
		{"308 with public max-age", http.StatusPermanentRedirect, http.Header{"Cache-Control": {"public, max-age=60"}}, 60 * time.Second, ""},
		{"405 with max-age", http.StatusMethodNotAllowed, http.Header{"Cache-Control": {"max-age=60"}}, 60 * time.Second, ""},
		{"307 with CDN-Cache-Control s-maxage", http.StatusTemporaryRedirect, http.Header{"CDN-Cache-Control": {"s-maxage=90"}}, 90 * time.Second, ""},
		{"307 with future Expires", http.StatusTemporaryRedirect, http.Header{"Expires": {future5m}}, 5 * time.Minute, ""},
		{"307 with public but no TTL bypasses", http.StatusTemporaryRedirect, http.Header{"Cache-Control": {"public"}}, 0, statusBypass},
		{"307 with malformed max-age bypasses", http.StatusTemporaryRedirect, http.Header{"Cache-Control": {"max-age=bogus"}}, 0, statusBypass},

		// 403 and 429 require explicit public + freshness
		{"403 with max-age without public bypasses", http.StatusForbidden, http.Header{"Cache-Control": {"max-age=60"}}, 0, statusBypass},
		{"403 with future Expires without public bypasses", http.StatusForbidden, http.Header{"Expires": {future5m}}, 0, statusBypass},
		{"403 with public max-age caches", http.StatusForbidden, http.Header{"Cache-Control": {"public, max-age=60"}}, 60 * time.Second, ""},
		{"429 with max-age without public bypasses", http.StatusTooManyRequests, http.Header{"Cache-Control": {"max-age=60"}}, 0, statusBypass},
		{"429 with public max-age caches", http.StatusTooManyRequests, http.Header{"Cache-Control": {"public, max-age=60"}}, 60 * time.Second, ""},

		// Always uncacheable: 1xx, 304, 401, and all 5xx
		{"100 refused", http.StatusContinue, http.Header{"Cache-Control": {"public, max-age=60"}}, 0, statusBypass},
		{"304 refused even with public max-age", http.StatusNotModified, http.Header{"Cache-Control": {"public, max-age=600"}}, 0, statusBypass},
		{"401 refused even with public max-age", http.StatusUnauthorized, http.Header{"Cache-Control": {"public, max-age=600"}}, 0, statusBypass},
		{"500 refused even with public max-age", http.StatusInternalServerError, http.Header{"Cache-Control": {"public, max-age=600"}}, 0, statusBypass},
		{"501 refused even with public max-age", http.StatusNotImplemented, http.Header{"Cache-Control": {"public, max-age=600"}}, 0, statusBypass},
		{"502 refused even with public max-age", http.StatusBadGateway, http.Header{"Cache-Control": {"public, max-age=600"}}, 0, statusBypass},
		{"503 refused even with public max-age", http.StatusServiceUnavailable, http.Header{"Cache-Control": {"public, max-age=600"}}, 0, statusBypass},
		{"504 refused even with public max-age", http.StatusGatewayTimeout, http.Header{"Cache-Control": {"public, max-age=600"}}, 0, statusBypass},

		// Event stream stays DYNAMIC; Set-Cookie / Vary stay BYPASS
		{"text/event-stream stays DYNAMIC", http.StatusOK, http.Header{"Content-Type": {"text/event-stream"}, "Cache-Control": {"public, max-age=60"}}, 0, statusDynamic},
		{"Set-Cookie stays BYPASS", http.StatusOK, http.Header{"Set-Cookie": {"sid=1"}, "Cache-Control": {"public, max-age=60"}}, 0, statusBypass},
		{"Vary Cookie stays BYPASS", http.StatusOK, http.Header{"Vary": {"Cookie"}, "Cache-Control": {"public, max-age=60"}}, 0, statusBypass},
		{"Vary Accept-Encoding allowed", http.StatusOK, http.Header{"Vary": {"Accept-Encoding"}, "Cache-Control": {"public, max-age=60"}}, 60 * time.Second, ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			hdr := canonicalHeader(tc.header)
			gotTTL, gotStatus := responseTTLAt(tc.code, hdr, now)
			if gotTTL != tc.wantTTL || gotStatus != tc.wantStatus {
				t.Fatalf("responseTTLAt(%d, %v) = (%v, %q), want (%v, %q)",
					tc.code, hdr, gotTTL, gotStatus, tc.wantTTL, tc.wantStatus)
			}
		})
	}
}

// TestResponseTTLPublicAgreesAcrossFreshnessSources pins that max-age and
// Expires freshness give the same cacheable/not verdict for the same
// effective directives: only the governing header's public counts, so a
// TTL-less CDN-Cache-Control ("public") never grants odd-status caching that
// the max-age path refuses.
func TestResponseTTLPublicAgreesAcrossFreshnessSources(t *testing.T) {
	now := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)
	future := now.Add(5 * time.Minute).Format(http.TimeFormat)
	// Odd statuses: not default-cacheable and outside the RFC-cacheable list,
	// so each needs explicit public + positive freshness to be kept.
	codes := []int{400, 403, 416, 429}
	publics := []struct {
		name   string
		header http.Header
	}{
		{"no public anywhere", http.Header{}},
		{"public in Cache-Control", http.Header{"Cache-Control": {"public"}}},
		{"public in CDN-Cache-Control", http.Header{"CDN-Cache-Control": {"public"}}},
		{"public in both", http.Header{"Cache-Control": {"public"}, "CDN-Cache-Control": {"public"}}},
	}
	coveredBypass, coveredCache := false, false
	for _, code := range codes {
		for _, pub := range publics {
			maxAge := canonicalHeader(pub.header)
			maxAge.Set("Cache-Control", maxAge.Get("Cache-Control")+", max-age=60")
			expires := canonicalHeader(pub.header)
			expires.Set("Expires", future)
			ttl1, st1 := responseTTLAt(code, maxAge, now)
			ttl2, st2 := responseTTLAt(code, expires, now)
			kept1, kept2 := ttl1 > 0 && st1 == "", ttl2 > 0 && st2 == ""
			if kept1 != kept2 {
				t.Fatalf("code %d %s: max-age path kept=%v (%v,%q), Expires path kept=%v (%v,%q)",
					code, pub.name, kept1, ttl1, st1, kept2, ttl2, st2)
			}
			if kept1 {
				coveredCache = true
			} else {
				coveredBypass = true
			}
		}
	}
	if !coveredBypass || !coveredCache {
		t.Fatalf("matrix never settled both ways (bypass=%v cache=%v)", coveredBypass, coveredCache)
	}
}

func TestWireNonDefaultStatusesBypassWithoutCacheControl(t *testing.T) {
	for _, code := range []int{
		http.StatusNonAuthoritativeInfo,
		http.StatusNoContent,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect,
		http.StatusMethodNotAllowed,
		http.StatusTooManyRequests,
		http.StatusInternalServerError,
		http.StatusBadGateway,
		http.StatusServiceUnavailable,
		http.StatusGatewayTimeout,
	} {
		var hits atomic.Int64
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			if code == http.StatusTemporaryRedirect || code == http.StatusPermanentRedirect {
				w.Header().Set("Location", "/target")
			}
			w.WriteHeader(code)
			if code != http.StatusNoContent {
				_, _ = w.Write([]byte("x"))
			}
		}))
		t.Cleanup(srv.Close)
		u, _ := url.Parse(srv.URL)
		h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16})

		first := get(h, "GET", "http://app.test/x", nil)
		second := get(h, "GET", "http://app.test/x", nil)
		if first.Code != code || first.Header().Get(StatusHeader) != statusBypass {
			t.Fatalf("status %d first = %d %q, want %d BYPASS", code, first.Code, first.Header().Get(StatusHeader), code)
		}
		if second.Header().Get(StatusHeader) != statusBypass || hits.Load() != 2 {
			t.Fatalf("status %d second = %q hits=%d, want BYPASS and 2 origin hits", code, second.Header().Get(StatusHeader), hits.Load())
		}
	}
}

func TestWireRedirects307And308CacheWithExplicitTTL(t *testing.T) {
	for _, code := range []int{http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		clock := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)
		var hits atomic.Int64
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			w.Header().Set("Location", "/next")
			w.Header().Set("Cache-Control", "public, max-age=60")
			w.WriteHeader(code)
		}))
		t.Cleanup(srv.Close)
		u, _ := url.Parse(srv.URL)
		h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Now: func() time.Time { return clock }})

		w1 := get(h, "GET", "http://app.test/redir", nil)
		if w1.Code != code || w1.Header().Get(StatusHeader) != statusMiss || w1.Header().Get("Location") != "/next" {
			t.Fatalf("%d first = %d %q Location=%q, want MISS /next", code, w1.Code, w1.Header().Get(StatusHeader), w1.Header().Get("Location"))
		}
		clock = clock.Add(30 * time.Second)
		w2 := get(h, "GET", "http://app.test/redir", nil)
		if w2.Code != code || w2.Header().Get(StatusHeader) != statusHit || w2.Header().Get("Location") != "/next" {
			t.Fatalf("%d second = %d %q Location=%q, want HIT /next", code, w2.Code, w2.Header().Get(StatusHeader), w2.Header().Get("Location"))
		}
		if hits.Load() != 1 {
			t.Fatalf("%d hits = %d, want 1", code, hits.Load())
		}
		clock = clock.Add(31 * time.Second)
		w3 := get(h, "GET", "http://app.test/redir", nil)
		if w3.Code != code || w3.Header().Get(StatusHeader) != statusExpired || hits.Load() != 2 {
			t.Fatalf("%d after expiry = %d %q hits=%d, want EXPIRED with 2 hits", code, w3.Code, w3.Header().Get(StatusHeader), hits.Load())
		}
	}
}

func TestWire204CachesWithoutContentLength(t *testing.T) {
	var hits atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(upstream.Close)
	u, _ := url.Parse(upstream.URL)
	h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16})
	proxy := httptest.NewServer(h)
	t.Cleanup(proxy.Close)

	for i, wantStatus := range []string{statusMiss, statusHit} {
		resp, err := http.Get(proxy.URL + "/empty")
		if err != nil {
			t.Fatalf("request %d failed: %v", i, err)
		}
		body, _ := io.ReadAll(resp.Body)
		_ = resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent || resp.Header.Get(StatusHeader) != wantStatus || len(body) != 0 {
			t.Fatalf("request %d = %d %q body=%q, want 204 %s empty", i, resp.StatusCode, resp.Header.Get(StatusHeader), string(body), wantStatus)
		}
		if cl := resp.Header.Get("Content-Length"); cl != "" {
			t.Fatalf("request %d sent Content-Length=%q on 204", i, cl)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("hits = %d, want 1", hits.Load())
	}
}

func TestWire5xxNeverCachesAndReturnsBypass(t *testing.T) {
	for _, code := range []int{http.StatusInternalServerError, http.StatusBadGateway, http.StatusServiceUnavailable, http.StatusGatewayTimeout} {
		o := &origin{status: code, header: http.Header{"Cache-Control": {"public, max-age=600"}}}
		h := newCache(t, ProfileAll, o, nil)
		w1 := get(h, "GET", "http://app.test/err", nil)
		w2 := get(h, "GET", "http://app.test/err", nil)
		if w1.Header().Get(StatusHeader) != statusBypass || w2.Header().Get(StatusHeader) != statusBypass || o.hits.Load() != 2 {
			t.Fatalf("%d = %q/%q hits=%d, want BYPASS/BYPASS with 2 hits", code, w1.Header().Get(StatusHeader), w2.Header().Get(StatusHeader), o.hits.Load())
		}
	}
}

func TestWireExpiresAndCDNCacheControlOptOutsReturnBypass(t *testing.T) {
	for name, hdr := range map[string]http.Header{
		"Expires 0":                       {"Expires": {"0"}},
		"Expires past":                    {"Expires": {"Thu, 01 Jan 1970 00:00:00 GMT"}},
		"CDN public + CC no-store":        {"CDN-Cache-Control": {"public"}, "Cache-Control": {"no-store"}},
		"CDN malformed + CC private":      {"CDN-Cache-Control": {"max-age=bogus"}, "Cache-Control": {"private"}},
		"CDN max-age=0 + CC max-age=3600": {"CDN-Cache-Control": {"max-age=0"}, "Cache-Control": {"max-age=3600"}},
	} {
		t.Run(name, func(t *testing.T) {
			o := &origin{header: hdr}
			h := newCache(t, ProfileAll, o, nil)
			w1 := get(h, "GET", "http://app.test/x", nil)
			w2 := get(h, "GET", "http://app.test/x", nil)
			if w1.Header().Get(StatusHeader) != statusBypass || w2.Header().Get(StatusHeader) != statusBypass || o.hits.Load() != 2 {
				t.Fatalf("got %q/%q hits=%d, want BYPASS/BYPASS with 2 hits", w1.Header().Get(StatusHeader), w2.Header().Get(StatusHeader), o.hits.Load())
			}
		})
	}
}

func TestWireFutureExpiresUsesHandlerClockWhenDateAbsent(t *testing.T) {
	clock := time.Date(2026, time.December, 4, 12, 0, 0, 0, time.UTC)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header()["Date"] = nil // suppress net/http's automatic wall-clock Date header
		w.Header().Set("Expires", clock.Add(30*time.Second).Format(http.TimeFormat))
		_, _ = w.Write([]byte("exp"))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Now: func() time.Time { return clock }})

	if s := get(h, "GET", "http://app.test/exp", nil).Header().Get(StatusHeader); s != statusMiss {
		t.Fatalf("first = %q, want MISS", s)
	}
	clock = clock.Add(20 * time.Second)
	if s := get(h, "GET", "http://app.test/exp", nil).Header().Get(StatusHeader); s != statusHit {
		t.Fatalf("within Expires = %q, want HIT", s)
	}
	clock = clock.Add(15 * time.Second)
	if s := get(h, "GET", "http://app.test/exp", nil).Header().Get(StatusHeader); s != statusExpired {
		t.Fatalf("past Expires = %q, want EXPIRED", s)
	}
}

func TestWireOversizedCacheableResponseReportsDynamic(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "public, max-age=60")
		w.Header().Set("Content-Length", "200")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(make([]byte, 200))
	}))
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 100})

	w := get(h, "GET", "http://app.test/big", nil)
	if s := w.Header().Get(StatusHeader); s != statusDynamic {
		t.Fatalf("oversized response with max-age = %q, want DYNAMIC", s)
	}
}
