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
