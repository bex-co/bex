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
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// multiCodingOrigin negotiates zstd > br > gzip > identity from the request's
// Accept-Encoding header and records every request reaching it. Distinct
// deterministic payloads per coding let tests assert exact encoding isolation
// without relying on external compression codecs.
type multiCodingOrigin struct {
	supported encodingMask
	mu        sync.Mutex
	seen      []string
}

func (o *multiCodingOrigin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.mu.Lock()
	o.seen = append(o.seen, r.Method+" "+r.URL.Path+" "+r.Header.Get("Accept-Encoding"))
	o.mu.Unlock()

	w.Header().Set("Cache-Control", "max-age=600")
	w.Header().Set("ETag", `"v1"`)
	w.Header().Set("Vary", "Accept-Encoding")

	prefs := parseAcceptEncoding(r.Header.Values("Accept-Encoding")...)
	avail := prefs.bucket & o.supported
	var body string
	switch {
	case avail&encZstd != 0:
		w.Header().Set("Content-Encoding", "zstd")
		body = "zstd:" + r.URL.Path
	case avail&encBrotli != 0:
		w.Header().Set("Content-Encoding", "br")
		body = "br:" + r.URL.Path
	case avail&encGzip != 0:
		w.Header().Set("Content-Encoding", "gzip")
		body = "gzip:" + r.URL.Path
	default:
		body = "identity:" + r.URL.Path
	}
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	if r.Method != http.MethodHead {
		_, _ = w.Write([]byte(body))
	}
}

func (o *multiCodingOrigin) requests() []string {
	o.mu.Lock()
	defer o.mu.Unlock()
	out := make([]string, len(o.seen))
	copy(out, o.seen)
	return out
}

func newEncodingCacheModes(t *testing.T, app http.Handler, fn func(t *testing.T, h *Handler, dir string)) {
	t.Helper()
	for _, disk := range []bool{false, true} {
		name := "memory"
		if disk {
			name = "disk"
		}
		t.Run(name, func(t *testing.T) {
			upstream := httptest.NewServer(app)
			t.Cleanup(upstream.Close)
			u, _ := url.Parse(upstream.URL)
			var dir string
			if disk {
				dir = t.TempDir()
			}
			h := mustNew(t, u, Config{
				Profile:        ProfileAll,
				MaxBytes:       1 << 20,
				MaxObjectBytes: 1 << 16,
				Dir:            dir,
			})
			fn(t, h, dir)
		})
	}
}

func TestParseAcceptEncodingAndCanonicalBuckets(t *testing.T) {
	tests := []struct {
		name         string
		values       []string
		wantBucket   encodingMask
		wantIdentity bool
		wantHeader   string
		wantKey      string
	}{
		{"absent", nil, 0, true, "identity", "identity"},
		{"empty", []string{""}, 0, true, "identity", "identity"},
		{"gzip only", []string{"gzip"}, encGzip, true, "gzip", "gzip"},
		{"x-gzip alias", []string{"x-gzip"}, encGzip, true, "gzip", "gzip"},
		{"br only", []string{"br"}, encBrotli, true, "br", "br"},
		{"zstd only", []string{"zstd"}, encZstd, true, "zstd", "zstd"},
		{"browser gzip deflate br", []string{"gzip, deflate, br"}, encBrotli | encGzip, true, "br, gzip", "br,gzip"},
		{"browser br gzip reversed", []string{"br, gzip"}, encBrotli | encGzip, true, "br, gzip", "br,gzip"},
		{"browser gzip deflate br zstd", []string{"gzip, deflate, br, zstd"}, encAll, true, "zstd, br, gzip", "zstd,br,gzip"},
		{"br refused gzip accepted", []string{"br;q=0, gzip"}, encGzip, true, "gzip", "gzip"},
		{"gzip refused br accepted", []string{"gzip;q=0, br"}, encBrotli, true, "br", "br"},
		{"br and gzip refused", []string{"br;q=0, gzip;q=0"}, 0, true, "identity", "identity"},
		{"all compressed refused", []string{"zstd;q=0, br;q=0, gzip;q=0"}, 0, true, "identity", "identity"},
		{"wildcard all", []string{"*"}, encAll, true, "zstd, br, gzip", "zstd,br,gzip"},
		{"wildcard with br refused", []string{"*, br;q=0"}, encZstd | encGzip, true, "zstd, gzip", "zstd,gzip"},
		{"br refused before wildcard", []string{"br;q=0, *"}, encZstd | encGzip, true, "zstd, gzip", "zstd,gzip"},
		{"wildcard zero refuses everything", []string{"*;q=0"}, 0, false, "identity", "identity"},
		{"wildcard zero with explicit gzip", []string{"*;q=0, gzip"}, encGzip, false, "gzip", "gzip"},
		{"wildcard zero with explicit identity", []string{"*;q=0, identity"}, 0, true, "identity", "identity"},
		{"identity refused alone", []string{"identity;q=0"}, 0, false, "identity", "identity"},
		{"gzip with identity refused", []string{"gzip, identity;q=0"}, encGzip, false, "gzip", "gzip"},
		{"deflate only maps to identity", []string{"deflate"}, 0, true, "identity", "identity"},
		{"whitespace and case", []string{" BR ; Q = 0.0 , GZIP ; q = 0.8 "}, encGzip, true, "gzip", "gzip"},
		{"malformed q string rejected", []string{"br;q=abc, gzip"}, encGzip, true, "gzip", "gzip"},
		{"malformed q negative rejected", []string{"br;q=-0.5, gzip"}, encGzip, true, "gzip", "gzip"},
		{"malformed q over 1 rejected", []string{"br;q=1.5, gzip"}, encGzip, true, "gzip", "gzip"},
		{"malformed q NaN rejected", []string{"br;q=NaN, gzip"}, encGzip, true, "gzip", "gzip"},
		{"malformed q missing equals rejected", []string{"br;q, gzip"}, encGzip, true, "gzip", "gzip"},
		{"q after other param", []string{"br; level=5; q=0, gzip"}, encGzip, true, "gzip", "gzip"},
		{"duplicate q takes min", []string{"br;q=0.9;q=0, gzip"}, encGzip, true, "gzip", "gzip"},
		{"duplicate coding q=0 wins", []string{"br, br;q=0, gzip"}, encGzip, true, "gzip", "gzip"},
		{"duplicate coding q=0 before q=1 wins", []string{"br;q=0, br, gzip"}, encGzip, true, "gzip", "gzip"},
		{"multiple header lines", []string{"gzip", "br"}, encBrotli | encGzip, true, "br, gzip", "br,gzip"},
		{"multiple header lines with refusal", []string{"br, gzip", "br;q=0"}, encGzip, true, "gzip", "gzip"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := parseAcceptEncoding(tc.values...)
			if got.bucket != tc.wantBucket || got.identity != tc.wantIdentity {
				t.Fatalf("parseAcceptEncoding(%q) = {bucket:%d identity:%v}, want {bucket:%d identity:%v}",
					tc.values, got.bucket, got.identity, tc.wantBucket, tc.wantIdentity)
			}
			if h := bucketAcceptHeaders[got.bucket]; h != tc.wantHeader {
				t.Errorf("outbound Accept-Encoding = %q, want %q", h, tc.wantHeader)
			}
			if k := bucketKeyNames[got.bucket]; k != tc.wantKey {
				t.Errorf("bucket key = %q, want %q", k, tc.wantKey)
			}
		})
	}
}

func TestCacheKeyCardinalityIsStrictlyBounded(t *testing.T) {
	headers := []string{
		"", "identity", "gzip", "br", "zstd", "deflate", "compress", "x-gzip", "*",
		"gzip, br", "br, gzip", "gzip, deflate, br", "br;q=1.0, gzip;q=0.8",
		"gzip;q=0.5, br;q=0.9, deflate;q=0.1", "gzip, deflate, br, zstd",
		"zstd;q=0.9, br;q=0.8, gzip;q=0.7", "br;q=0, gzip", "gzip;q=0, br",
		"zstd, gzip", "zstd, br", "*, br;q=0", "*, gzip;q=0", "*, zstd;q=0",
		"br;q=0, gzip;q=0, zstd;q=0", "foo, bar, baz", "gzip;q=0.123, br;q=0.456",
	}
	keys := map[string]bool{}
	for _, h := range headers {
		r := httptest.NewRequest("GET", "http://app.test/app.js", nil)
		if h != "" {
			r.Header.Set("Accept-Encoding", h)
		}
		keys[cacheKey(r)] = true
	}
	if len(keys) > 8 {
		t.Fatalf("distinct cache keys = %d (%v), want at most 8", len(keys), keys)
	}
	if len(keys) != 8 {
		t.Fatalf("expected all 8 canonical buckets to be reachable, got %d (%v)", len(keys), keys)
	}
}

func TestEncodingAccepted(t *testing.T) {
	tests := []struct {
		accept string
		ce     []string
		want   bool
	}{
		{"", nil, true},
		{"", []string{"identity"}, true},
		{"", []string{"gzip"}, false},
		{"", []string{"br"}, false},
		{"gzip, br", []string{"br"}, true},
		{"gzip, br", []string{"BR"}, true},
		{"gzip, br", []string{"GZIP"}, true},
		{"gzip, br", []string{"zstd"}, false},
		{"gzip", []string{"br"}, false},
		{"gzip", []string{"zstd"}, false},
		{"gzip", []string{"deflate"}, false},
		{"deflate", []string{"deflate"}, true},
		{"*", []string{"deflate"}, true},
		{"*, deflate;q=0", []string{"deflate"}, false},
		{"*, br;q=0", []string{"br"}, false},
		{"*, br;q=0", []string{"zstd"}, true},
		{"gzip, br", []string{"br, gzip"}, true},
		{"gzip", []string{"br, gzip"}, false},
		{"gzip, identity;q=0", nil, false},
		{"gzip, identity;q=0", []string{"identity"}, false},
		{"gzip, identity;q=0", []string{"gzip"}, true},
		{"identity;q=0", nil, false},
		{"*;q=0", nil, false},
		{"*;q=0, identity", nil, true},
	}
	for _, tc := range tests {
		if got := encodingAcceptedPrefs(parseAcceptEncoding(tc.accept), []string{tc.accept}, tc.ce); got != tc.want {
			t.Errorf("encodingAcceptedPrefs(%q, %q) = %v, want %v", tc.accept, tc.ce, got, tc.want)
		}
	}
}

func TestMultiEncodingNegotiationEndToEnd(t *testing.T) {
	t.Run("full br zstd gzip origin", func(t *testing.T) {
		o := &multiCodingOrigin{supported: encAll}
		steps := []struct {
			name       string
			accept     string
			wantStatus string
			wantCE     string
			wantBody   string
		}{
			{"browser br miss", "gzip, deflate, br", statusMiss, "br", "br:/app.js"},
			{"browser br repeat hit", "br;q=1, gzip;q=0.5", statusHit, "br", "br:/app.js"},
			{"gzip-only miss", "gzip", statusMiss, "gzip", "gzip:/app.js"},
			{"br;q=0 gzip hit", "br;q=0, gzip", statusHit, "gzip", "gzip:/app.js"},
			{"zstd miss", "gzip, deflate, br, zstd", statusMiss, "zstd", "zstd:/app.js"},
			{"zstd repeat hit", "zstd, br, gzip", statusHit, "zstd", "zstd:/app.js"},
			{"wildcard without br", "*, br;q=0", statusMiss, "zstd", "zstd:/app.js"},
			{"identity absent miss", "", statusMiss, "", "identity:/app.js"},
			{"br;q=0 gzip;q=0 hit", "br;q=0, gzip;q=0", statusHit, "", "identity:/app.js"},
		}
		newEncodingCacheModes(t, o, func(t *testing.T, h *Handler, _ string) {
			for _, tc := range steps {
				var hdr map[string]string
				if tc.accept != "" {
					hdr = map[string]string{"Accept-Encoding": tc.accept}
				}
				w := get(h, "GET", "http://app.test/app.js", hdr)
				if w.Header().Get(StatusHeader) != tc.wantStatus || w.Header().Get("Content-Encoding") != tc.wantCE || w.Body.String() != tc.wantBody {
					t.Fatalf("%s: got %s CE=%q body=%q, want %s CE=%q body=%q",
						tc.name, w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"), w.Body.String(),
						tc.wantStatus, tc.wantCE, tc.wantBody)
				}
			}
		})
	})

	t.Run("gzip-only origin still compresses browser br,gzip requests", func(t *testing.T) {
		o := &multiCodingOrigin{supported: encGzip}
		newEncodingCacheModes(t, o, func(t *testing.T, h *Handler, _ string) {
			for _, wantStatus := range []string{statusMiss, statusHit} {
				w := get(h, "GET", "http://app.test/bundle.js", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
				if w.Header().Get(StatusHeader) != wantStatus || w.Header().Get("Content-Encoding") != "gzip" || w.Body.String() != "gzip:/bundle.js" {
					t.Fatalf("browser vs gzip-only (%s) = %s CE=%q body=%q, want %s gzip",
						wantStatus, w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"), w.Body.String(), wantStatus)
				}
			}
		})
	})
}

func TestCrossEncodingPoisoningPrevention(t *testing.T) {
	for _, tc := range []struct {
		name           string
		originEncoding []string
		requestAccept  string
		wantCached     bool
	}{
		{"br on gzip-only fill", []string{"br"}, "gzip", false},
		{"br on identity fill", []string{"br"}, "", false},
		{"zstd on br,gzip fill", []string{"zstd"}, "gzip, deflate, br", false},
		{"zstd on gzip-only fill", []string{"zstd"}, "gzip", false},
		{"deflate unsupported", []string{"deflate"}, "gzip, deflate, br", false},
		{"multi-coding br,gzip", []string{"br, gzip"}, "gzip, deflate, br", false},
		{"multi-header br and gzip", []string{"br", "gzip"}, "gzip, deflate, br", false},
		{"uppercase BR on br,gzip bucket", []string{"BR"}, "gzip, br", true},
		{"uppercase GZIP on gzip bucket", []string{"GZIP"}, "gzip", true},
		{"uppercase ZSTD on zstd bucket", []string{"ZSTD"}, "zstd", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int64
			app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.Header().Set("Cache-Control", "max-age=600")
				for _, ce := range tc.originEncoding {
					w.Header().Add("Content-Encoding", ce)
				}
				_, _ = w.Write([]byte("payload"))
			})
			newEncodingCacheModes(t, app, func(t *testing.T, h *Handler, _ string) {
				hits.Store(0)
				hdr := map[string]string{}
				if tc.requestAccept != "" {
					hdr["Accept-Encoding"] = tc.requestAccept
				}
				w1 := get(h, "GET", "http://app.test/x.js", hdr)
				w2 := get(h, "GET", "http://app.test/x.js", hdr)
				if tc.wantCached {
					if w1.Header().Get(StatusHeader) != statusMiss || w2.Header().Get(StatusHeader) != statusHit || hits.Load() != 1 {
						t.Fatalf("want MISS then HIT (1 hit), got %s then %s (%d hits)", w1.Header().Get(StatusHeader), w2.Header().Get(StatusHeader), hits.Load())
					}
					return
				}
				if w1.Header().Get(StatusHeader) != statusBypass || w2.Header().Get(StatusHeader) != statusBypass || hits.Load() != 2 {
					t.Fatalf("unaccepted encoding must BYPASS without storing: got %s then %s (%d hits)", w1.Header().Get(StatusHeader), w2.Header().Get(StatusHeader), hits.Load())
				}
			})
		})
	}
}

func TestUnconditionalBrOriginNeverPoisonsGzipOrIdentity(t *testing.T) {
	// Origin ignores Accept-Encoding and unconditionally serves Content-Encoding: br,
	// even omitting Vary: Accept-Encoding.
	var hits atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("Content-Encoding", "br")
		_, _ = w.Write([]byte("br-bytes:" + r.URL.Path))
	})
	newEncodingCacheModes(t, app, func(t *testing.T, h *Handler, _ string) {
		hits.Store(0)
		// 1. Browser fills br,gzip bucket validly.
		w := get(h, "GET", "http://app.test/x.js", map[string]string{"Accept-Encoding": "gzip, br"})
		if w.Header().Get(StatusHeader) != statusMiss || w.Header().Get("Content-Encoding") != "br" {
			t.Fatalf("browser fill = %s CE=%q", w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"))
		}
		// 2. gzip-only client must NOT get the br entry as a HIT, and its own fill must BYPASS (not poison gzip bucket).
		w = get(h, "GET", "http://app.test/x.js", map[string]string{"Accept-Encoding": "gzip"})
		if w.Header().Get(StatusHeader) != statusBypass {
			t.Fatalf("gzip-only after br fill = %s, want BYPASS", w.Header().Get(StatusHeader))
		}
		// 3. identity client must NOT get the br entry as a HIT, and its own fill must BYPASS.
		w = get(h, "GET", "http://app.test/x.js", nil)
		if w.Header().Get(StatusHeader) != statusBypass {
			t.Fatalf("identity after br fill = %s, want BYPASS", w.Header().Get(StatusHeader))
		}
		// 4. Repeat browser still gets HIT from its own bucket.
		w = get(h, "GET", "http://app.test/x.js", map[string]string{"Accept-Encoding": "gzip, br"})
		if w.Header().Get(StatusHeader) != statusHit || w.Header().Get("Content-Encoding") != "br" {
			t.Fatalf("browser repeat = %s CE=%q, want HIT br", w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"))
		}
		if hits.Load() != 3 {
			t.Fatalf("origin hits = %d, want 3 (1 browser fill + 1 gzip bypass + 1 identity bypass)", hits.Load())
		}
	})
}

func TestLookupGuardNeverServesUnacceptedCachedEntry(t *testing.T) {
	// Defense-in-depth: even if a mismatched entry is present under a bucket
	// key, lookupForServe refuses to serve it to a client that does not accept
	// its Content-Encoding.
	o := &multiCodingOrigin{supported: encGzip}
	srv := httptest.NewServer(o)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16})

	req := httptest.NewRequest("GET", "http://app.test/poison.js", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	poisoned := newEntry(
		cacheKey(req),
		http.StatusOK,
		http.Header{"Content-Encoding": {"br"}, "Cache-Control": {"max-age=600"}},
		[]byte("corrupt-br"),
		"",
		int64(len("corrupt-br")),
		h.cfg.Now(),
		cachepolicy.Policy{TTL: 10 * time.Minute},
	)
	if !h.storeForFlight(poisoned, h.generation.Load(), false, nil) {
		t.Fatal("failed to inject test entry")
	}

	w := get(h, "GET", "http://app.test/poison.js", map[string]string{"Accept-Encoding": "gzip"})
	if w.Header().Get(StatusHeader) != statusBypass || w.Header().Get("Content-Encoding") != "gzip" || w.Body.String() != "gzip:/poison.js" {
		t.Fatalf("gzip client against injected br entry = %s CE=%q body=%q, want BYPASS gzip",
			w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"), w.Body.String())
	}
}

func TestIdentityQZeroNeverReceivesUnencodedCachedEntry(t *testing.T) {
	var seenAccept []string
	var mu sync.Mutex
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		seenAccept = append(seenAccept, r.Header.Get("Accept-Encoding"))
		mu.Unlock()
		if !parseAcceptEncoding(r.Header.Get("Accept-Encoding")).identity {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Cache-Control", "max-age=600")
		_, _ = w.Write([]byte("raw-png-bytes"))
	})
	newEncodingCacheModes(t, app, func(t *testing.T, h *Handler, _ string) {
		mu.Lock()
		seenAccept = nil
		mu.Unlock()

		// Warm gzip bucket with an unencoded response.
		w := get(h, "GET", "http://app.test/logo.png", map[string]string{"Accept-Encoding": "gzip"})
		if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusMiss {
			t.Fatalf("warm gzip = %d %s", w.Code, w.Header().Get(StatusHeader))
		}
		// Client refusing identity beside gzip must NOT receive the cached unencoded entry.
		w = get(h, "GET", "http://app.test/logo.png", map[string]string{"Accept-Encoding": "gzip, identity;q=0"})
		if w.Header().Get(StatusHeader) != statusBypass || w.Code != http.StatusNotAcceptable {
			t.Fatalf("gzip, identity;q=0 = %d %s, want 406 BYPASS", w.Code, w.Header().Get(StatusHeader))
		}
		// Client refusing identity alone (identity;q=0 and *;q=0) must BYPASS directly to origin.
		for _, ae := range []string{"identity;q=0", "*;q=0", "deflate, identity;q=0"} {
			w = get(h, "GET", "http://app.test/logo.png", map[string]string{"Accept-Encoding": ae})
			if w.Header().Get(StatusHeader) != statusBypass || w.Code != http.StatusNotAcceptable {
				t.Fatalf("Accept-Encoding %q = %d %s, want 406 BYPASS", ae, w.Code, w.Header().Get(StatusHeader))
			}
		}
		// Normal gzip client still gets HIT on the warmed unencoded entry.
		w = get(h, "GET", "http://app.test/logo.png", map[string]string{"Accept-Encoding": "gzip"})
		if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusHit || w.Body.String() != "raw-png-bytes" {
			t.Fatalf("normal gzip after bypasses = %d %s %q, want 200 HIT", w.Code, w.Header().Get(StatusHeader), w.Body.String())
		}
	})
}

func TestIdentityQZeroWaiterNeverReceivesUnencodedFlightResult(t *testing.T) {
	started := make(chan struct{})
	release := make(chan struct{})
	var hits atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			close(started)
			<-release
		}
		if !parseAcceptEncoding(r.Header.Get("Accept-Encoding")).identity {
			w.WriteHeader(http.StatusNotAcceptable)
			return
		}
		w.Header().Set("Cache-Control", "max-age=600")
		_, _ = w.Write([]byte("raw-bytes"))
	})
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16})

	var wg sync.WaitGroup
	var leaderResp, waiterResp *httptest.ResponseRecorder
	wg.Go(func() {
		leaderResp = get(h, "GET", "http://app.test/img.png", map[string]string{"Accept-Encoding": "gzip"})
	})
	<-started
	wg.Go(func() {
		waiterResp = get(h, "GET", "http://app.test/img.png", map[string]string{"Accept-Encoding": "gzip, identity;q=0"})
	})
	time.Sleep(25 * time.Millisecond)
	close(release)
	wg.Wait()

	if leaderResp.Code != http.StatusOK || leaderResp.Header().Get(StatusHeader) != statusMiss {
		t.Fatalf("leader = %d %s, want 200 MISS", leaderResp.Code, leaderResp.Header().Get(StatusHeader))
	}
	if waiterResp.Header().Get(StatusHeader) != statusBypass || waiterResp.Code != http.StatusNotAcceptable {
		t.Fatalf("waiter with identity;q=0 = %d %s, want 406 BYPASS (must not serve unencoded flight result)",
			waiterResp.Code, waiterResp.Header().Get(StatusHeader))
	}
}

func TestConditional304WithIncompatibleEncodingEvictsInsteadOfPoisoning(t *testing.T) {
	clock := time.Unix(1_800_000_000, 0)
	now := func() time.Time { return clock }
	var reqCount atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := reqCount.Add(1)
		if n == 1 {
			w.Header().Set("Cache-Control", "max-age=10")
			w.Header().Set("ETag", `"v1"`)
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write([]byte("gzip-v1"))
			return
		}
		// Malformed origin 304 mutating Content-Encoding to br on a gzip bucket.
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("ETag", `"v1"`)
		w.Header().Set("Content-Encoding", "br")
		w.WriteHeader(http.StatusNotModified)
	})
	srv := httptest.NewServer(app)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Now: now})

	w := get(h, "GET", "http://app.test/a.js", map[string]string{"Accept-Encoding": "gzip"})
	if w.Header().Get(StatusHeader) != statusMiss {
		t.Fatalf("fill = %s, want MISS", w.Header().Get(StatusHeader))
	}
	clock = clock.Add(15 * time.Second)
	_ = get(h, "GET", "http://app.test/a.js", map[string]string{"Accept-Encoding": "gzip"})

	h.mu.Lock()
	remaining := len(h.entries)
	h.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("entries after 304 with incompatible Content-Encoding = %d, want 0 (evicted)", remaining)
	}
}

func TestRevalidationKeepsTheStoredBytesLabeling(t *testing.T) {
	// A 304 carries no representation, so a Content-Encoding it names can never
	// describe the stored bytes it revalidates: the refreshed entry and the
	// leader's answer must both keep the stored body's labeling, or a client
	// decodes the bytes with the wrong codec (fitting mutation poisons the
	// entry for every later client of that bucket; any mutation mislabels the
	// leader's answer).
	present := func(s string) *string { return &s }
	cells := []struct {
		name    string
		staleCE string // "" = unencoded fill
		revalCE *string
		ae      string
		mutated bool
	}{
		{"fitting br mutation of gzip bytes", "gzip", present("br"), "gzip, br", true},
		{"fitting gzip mutation of br bytes", "br", present("gzip"), "gzip, br", true},
		{"fitting gzip mutation of identity bytes", "", present("gzip"), "gzip, br", true},
		{"nonfitting br mutation of gzip bytes", "gzip", present("br"), "gzip", true},
		{"multi-coding mutation of br bytes", "br", present("br, gzip"), "gzip, br", true},
		{"unsupported mutation of gzip bytes", "gzip", present("deflate"), "gzip, br", true},
		{"unchanged gzip survives", "gzip", present("gzip"), "gzip, br", false},
		{"absent stays absent", "", nil, "gzip", false},
	}
	stored, evicted := 0, 0
	seenStale, seenReval := map[string]bool{}, map[string]bool{}
	for _, disk := range []bool{false, true} {
		for _, tc := range cells {
			name := tc.name
			if disk {
				name += "/disk"
			} else {
				name += "/memory"
			}
			t.Run(name, func(t *testing.T) {
				clock := time.Unix(1_800_000_000, 0)
				now := func() time.Time { return clock }
				staleBody := "PAYLOAD:" + tc.staleCE
				if tc.staleCE == "" {
					staleBody = "PAYLOAD:identity"
				}
				app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					w.Header().Set("ETag", `"v1"`)
					if r.Header.Get("If-None-Match") != "" {
						if tc.revalCE != nil {
							w.Header().Set("Content-Encoding", *tc.revalCE)
						}
						w.Header().Set("Cache-Control", "max-age=600")
						w.WriteHeader(http.StatusNotModified)
						return
					}
					w.Header().Set("Cache-Control", "max-age=10")
					if tc.staleCE != "" {
						w.Header().Set("Content-Encoding", tc.staleCE)
					}
					_, _ = w.Write([]byte(staleBody))
				})
				srv := httptest.NewServer(app)
				t.Cleanup(srv.Close)
				u, _ := url.Parse(srv.URL)
				var dir string
				if disk {
					dir = t.TempDir()
				}
				h := mustNew(t, u, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Now: now, Dir: dir})

				w := get(h, "GET", "http://app.test/a.js", map[string]string{"Accept-Encoding": tc.ae})
				if w.Header().Get(StatusHeader) != statusMiss || w.Body.String() != staleBody {
					t.Fatalf("fill = %s %q, want MISS %q", w.Header().Get(StatusHeader), w.Body.String(), staleBody)
				}
				clock = clock.Add(15 * time.Second)
				w = get(h, "GET", "http://app.test/a.js", map[string]string{"Accept-Encoding": tc.ae})
				if w.Header().Get(StatusHeader) != statusRevalidated {
					t.Fatalf("revalidation = %s, want REVALIDATED", w.Header().Get(StatusHeader))
				}
				if got := w.Header().Values("Content-Encoding"); tc.staleCE == "" {
					if len(got) != 0 {
						t.Fatalf("leader Content-Encoding = %q, want absent (identity bytes)", got)
					}
				} else if len(got) != 1 || !strings.EqualFold(got[0], tc.staleCE) {
					t.Fatalf("leader Content-Encoding = %q, want %q (stored bytes)", got, tc.staleCE)
				}
				if w.Body.String() != staleBody {
					t.Fatalf("leader body = %q, want %q", w.Body.String(), staleBody)
				}
				h.mu.Lock()
				remaining := len(h.entries)
				h.mu.Unlock()
				if tc.mutated && remaining != 0 {
					t.Fatalf("entries after mutating 304 = %d, want 0 (evicted, not relabeled)", remaining)
				}
				if !tc.mutated && remaining != 1 {
					t.Fatalf("entries after agreeing 304 = %d, want 1 (refreshed)", remaining)
				}
			})
		}
	}
	for _, tc := range cells {
		seenStale[tc.staleCE] = true
		seenReval[strings.ToLower(strings.Join([]string{func() string {
			if tc.revalCE == nil {
				return "<absent>"
			}
			return *tc.revalCE
		}()}, ","))] = true
		if tc.mutated {
			evicted++
		} else {
			stored++
		}
	}
	if stored == 0 || evicted == 0 {
		t.Fatalf("stored=%d evicted=%d, want both branches exercised", stored, evicted)
	}
	for _, ce := range []string{"gzip", "br", ""} {
		if !seenStale[ce] {
			t.Fatalf("stale Content-Encoding %q never exercised", ce)
		}
	}
	for _, ce := range []string{"gzip", "br", "<absent>", "deflate", "br, gzip"} {
		if !seenReval[ce] {
			t.Fatalf("304 Content-Encoding %q never exercised", ce)
		}
	}
}

func TestUnencodedAssetSingleFillAcrossAllBuckets(t *testing.T) {
	for _, assetPath := range []string{"/hero.png", "/plain.css"} {
		t.Run(assetPath, func(t *testing.T) {
			o := &origin{status: http.StatusOK, header: http.Header{"Cache-Control": {"max-age=600"}, "ETag": {`"img1"`}}}
			newEncodingCacheModes(t, o, func(t *testing.T, h *Handler, _ string) {
				o.hits.Store(0)
				// Filled by a modern browser sending gzip, deflate, br.
				w := get(h, "GET", "http://app.test"+assetPath, map[string]string{"Accept-Encoding": "gzip, deflate, br"})
				if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusMiss || w.Body.String() != "body:"+assetPath {
					t.Fatalf("initial browser fill = %d %s %q", w.Code, w.Header().Get(StatusHeader), w.Body.String())
				}
				// Every other encoding preference (including bare HEAD and bare GET) hits with 1 origin request total.
				for _, tc := range []struct {
					method string
					header map[string]string
				}{
					{"GET", map[string]string{"Accept-Encoding": "gzip"}},
					{"GET", map[string]string{"Accept-Encoding": "zstd, br, gzip"}},
					{"GET", map[string]string{"Accept-Encoding": "br"}},
					{"GET", map[string]string{"Accept-Encoding": "zstd"}},
					{"GET", map[string]string{"Accept-Encoding": "br;q=0, gzip;q=0"}},
					{"GET", map[string]string{"Accept-Encoding": "*"}},
					{"HEAD", nil},
					{"GET", nil},
				} {
					w = get(h, tc.method, "http://app.test"+assetPath, tc.header)
					if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusHit || !unencoded(w.Header()) {
						t.Fatalf("%s %v = %d %s CE=%q, want 200 HIT unencoded", tc.method, tc.header, w.Code, w.Header().Get(StatusHeader), w.Header().Values("Content-Encoding"))
					}
					if tc.method == "HEAD" {
						if w.Body.Len() != 0 {
							t.Fatalf("HEAD body len = %d, want 0", w.Body.Len())
						}
					} else if w.Body.String() != "body:"+assetPath {
						t.Fatalf("%s %v body = %q, want %q", tc.method, tc.header, w.Body.String(), "body:"+assetPath)
					}
				}
				// Conditional and Range requests across buckets also hit the same unencoded entry.
				w = get(h, "GET", "http://app.test"+assetPath, map[string]string{"Accept-Encoding": "gzip", "If-None-Match": `"img1"`})
				if w.Code != http.StatusNotModified || w.Header().Get(StatusHeader) != statusHit {
					t.Fatalf("conditional gzip HIT = %d %s, want 304 HIT", w.Code, w.Header().Get(StatusHeader))
				}
				w = get(h, "GET", "http://app.test"+assetPath, map[string]string{"Accept-Encoding": "gzip", "Range": "bytes=0-3"})
				if w.Code != http.StatusPartialContent || w.Header().Get(StatusHeader) != statusHit || w.Body.String() != "body" {
					t.Fatalf("ranged gzip HIT = %d %s %q, want 206 HIT 'body'", w.Code, w.Header().Get(StatusHeader), w.Body.String())
				}
				if o.hits.Load() != 1 {
					t.Fatalf("origin hits = %d, want 1 across all buckets", o.hits.Load())
				}
			})
		})
	}
}

func TestEncodedEntryNeverLeaksAcrossBuckets(t *testing.T) {
	// Filling gzip first must NOT prevent a br,gzip client from getting br,
	// and filling br,gzip must NOT leak br to gzip-only or identity clients.
	o := &multiCodingOrigin{supported: encBrotli | encGzip}
	newEncodingCacheModes(t, o, func(t *testing.T, h *Handler, _ string) {
		o.mu.Lock()
		o.seen = nil
		o.mu.Unlock()

		w := get(h, "GET", "http://app.test/style.css", map[string]string{"Accept-Encoding": "gzip"})
		if w.Header().Get(StatusHeader) != statusMiss || w.Header().Get("Content-Encoding") != "gzip" {
			t.Fatalf("gzip fill = %s CE=%q", w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"))
		}
		w = get(h, "GET", "http://app.test/style.css", map[string]string{"Accept-Encoding": "gzip, deflate, br"})
		if w.Header().Get(StatusHeader) != statusMiss || w.Header().Get("Content-Encoding") != "br" || w.Body.String() != "br:/style.css" {
			t.Fatalf("browser after gzip fill = %s CE=%q body=%q, want MISS br", w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"), w.Body.String())
		}
		w = get(h, "GET", "http://app.test/style.css", nil)
		if w.Header().Get(StatusHeader) != statusMiss || w.Header().Get("Content-Encoding") != "" || w.Body.String() != "identity:/style.css" {
			t.Fatalf("identity after encoded fills = %s CE=%q body=%q, want MISS identity", w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"), w.Body.String())
		}
		if got := len(o.requests()); got != 3 {
			t.Fatalf("origin requests = %d (%v), want 3 (one per encoding)", got, o.requests())
		}
	})
}

func TestTwoReplicaPeerMultiEncodingAffinityAndIsolation(t *testing.T) {
	t.Run("all encoding variants hash to the same owner via resourceKey", func(t *testing.T) {
		o := &multiCodingOrigin{supported: encAll}
		a, b := newTier(t, o)
		const paths = 16
		variants := []struct {
			accept string
			wantCE string
			prefix string
		}{
			{"gzip, deflate, br", "br", "br:"},
			{"gzip", "gzip", "gzip:"},
			{"zstd, br, gzip", "zstd", "zstd:"},
			{"", "", "identity:"},
		}
		for i := range paths {
			p := fmt.Sprintf("/p%d.js", i)
			// Verify every variant's request has the identical owner.
			r0 := httptest.NewRequest("GET", "http://app.test"+p, nil)
			ownerA := a.h.owner(resourceKey(r0))
			for _, v := range variants {
				rv := httptest.NewRequest("GET", "http://app.test"+p, nil)
				if v.accept != "" {
					rv.Header.Set("Accept-Encoding", v.accept)
				}
				if got := a.h.owner(resourceKey(rv)); got != ownerA {
					t.Fatalf("path %s accept %q owner = %q, want %q", p, v.accept, got, ownerA)
				}
			}

			// Fill each variant through replica A, then verify HIT through BOTH A and B.
			for _, v := range variants {
				hdr := map[string]string{}
				if v.accept != "" {
					hdr["Accept-Encoding"] = v.accept
				}
				resp, body := send(t, a.srv, "GET", p, hdr)
				if resp.Header.Get(StatusHeader) != statusMiss || resp.Header.Get("Content-Encoding") != v.wantCE || body != v.prefix+p {
					t.Fatalf("%s (%q) fill = %s CE=%q body=%q, want MISS %q", p, v.accept, resp.Header.Get(StatusHeader), resp.Header.Get("Content-Encoding"), body, v.wantCE)
				}
				for _, rep := range []*replica{a, b} {
					resp, body = send(t, rep.srv, "GET", p, hdr)
					if resp.Header.Get(StatusHeader) != statusHit || resp.Header.Get("Content-Encoding") != v.wantCE || body != v.prefix+p {
						t.Fatalf("%s (%q) repeat = %s CE=%q body=%q, want HIT %q", p, v.accept, resp.Header.Get(StatusHeader), resp.Header.Get("Content-Encoding"), body, v.wantCE)
					}
				}
			}
		}
		if got := len(o.requests()); got != paths*len(variants) {
			t.Fatalf("origin requests = %d, want %d (one fill per path per encoding)", got, paths*len(variants))
		}
		// Both replicas must have owned some resources and forwarded hops.
		if a.hopsServed.Load() == 0 || b.hopsServed.Load() == 0 {
			t.Fatalf("expected hops on both replicas, got a=%d b=%d", a.hopsServed.Load(), b.hopsServed.Load())
		}
	})

	t.Run("unencoded asset filled via br,gzip hits across all buckets on either replica", func(t *testing.T) {
		app := &recorder{}
		a, b := newTier(t, app)
		const paths = 16
		for i := range paths {
			p := fmt.Sprintf("/img%d.png", i)
			resp, body := send(t, a.srv, "GET", p, map[string]string{"Accept-Encoding": "gzip, deflate, br"})
			if resp.Header.Get(StatusHeader) != statusMiss || body != "body:"+p {
				t.Fatalf("fill %s = %s %q", p, resp.Header.Get(StatusHeader), body)
			}
			for _, rep := range []*replica{a, b} {
				for _, tc := range []struct {
					method string
					hdr    map[string]string
				}{
					{"GET", map[string]string{"Accept-Encoding": "gzip"}},
					{"GET", map[string]string{"Accept-Encoding": "zstd, br, gzip"}},
					{"HEAD", nil},
					{"GET", nil},
				} {
					resp, body = send(t, rep.srv, tc.method, p, tc.hdr)
					if resp.Header.Get(StatusHeader) != statusHit || !unencoded(resp.Header) {
						t.Fatalf("%s %s %v = %s CE=%q, want HIT unencoded", tc.method, p, tc.hdr, resp.Header.Get(StatusHeader), resp.Header.Values("Content-Encoding"))
					}
					if tc.method == "GET" && body != "body:"+p {
						t.Fatalf("GET %s %v body = %q, want %q", p, tc.hdr, body, "body:"+p)
					}
				}
			}
		}
		if app.hits.Load() != paths {
			t.Fatalf("app hits = %d, want %d (1 per unencoded asset across both replicas and all buckets)", app.hits.Load(), paths)
		}
	})
}

func TestDiskModeMultiVariantEvictionAndPurge(t *testing.T) {
	o := &multiCodingOrigin{supported: encAll}
	upstream := httptest.NewServer(o)
	t.Cleanup(upstream.Close)
	u, _ := url.Parse(upstream.URL)

	// Part 1: Fill all 4 variants on disk, verify HITs and Purge cleanup.
	dir := t.TempDir()
	h := mustNew(t, u, Config{
		Profile:        ProfileAll,
		MaxBytes:       1 << 20,
		MaxObjectBytes: 1 << 16,
		Dir:            dir,
	})
	variants := []struct {
		accept string
		wantCE string
		body   string
	}{
		{"gzip, br", "br", "br:/multi.js"},
		{"gzip", "gzip", "gzip:/multi.js"},
		{"zstd, br, gzip", "zstd", "zstd:/multi.js"},
		{"", "", "identity:/multi.js"},
	}
	for _, v := range variants {
		hdr := map[string]string{}
		if v.accept != "" {
			hdr["Accept-Encoding"] = v.accept
		}
		if w := get(h, "GET", "http://app.test/multi.js", hdr); w.Header().Get(StatusHeader) != statusMiss || w.Header().Get("Content-Encoding") != v.wantCE || w.Body.String() != v.body {
			t.Fatalf("fill %q = %s CE=%q %q", v.accept, w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"), w.Body.String())
		}
	}
	files, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != len(variants) {
		t.Fatalf("disk body files = %d, want %d (one per encoding variant)", len(files), len(variants))
	}
	for _, v := range variants {
		hdr := map[string]string{}
		if v.accept != "" {
			hdr["Accept-Encoding"] = v.accept
		}
		if w := get(h, "GET", "http://app.test/multi.js", hdr); w.Header().Get(StatusHeader) != statusHit || w.Header().Get("Content-Encoding") != v.wantCE || w.Body.String() != v.body {
			t.Fatalf("hit %q = %s CE=%q %q", v.accept, w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"), w.Body.String())
		}
	}
	h.Purge()
	files, err = os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 0 {
		t.Fatalf("disk files after Purge = %d, want 0", len(files))
	}

	// Part 2: Tight disk budget (2 blocks = 8192 bytes) evicts the oldest
	// encoding variant cleanly while retaining newer variants and unlinking
	// evicted body files.
	evictDir := t.TempDir()
	hSmall := mustNew(t, u, Config{
		Profile:        ProfileAll,
		MaxBytes:       2 * diskBlock,
		MaxObjectBytes: diskBlock,
		MaxIndexBytes:  1 << 20,
		Dir:            evictDir,
	})
	_ = get(hSmall, "GET", "http://app.test/evict.js", map[string]string{"Accept-Encoding": "gzip, br"})       // br (oldest)
	_ = get(hSmall, "GET", "http://app.test/evict.js", map[string]string{"Accept-Encoding": "gzip"})           // gzip
	_ = get(hSmall, "GET", "http://app.test/evict.js", map[string]string{"Accept-Encoding": "zstd, br, gzip"}) // zstd -> evicts br
	files, err = os.ReadDir(evictDir)
	if err != nil {
		t.Fatal(err)
	}
	if len(files) != 2 {
		t.Fatalf("disk files after variant eviction = %d, want 2", len(files))
	}
	if w := get(hSmall, "GET", "http://app.test/evict.js", map[string]string{"Accept-Encoding": "gzip"}); w.Header().Get(StatusHeader) != statusHit {
		t.Fatalf("retained gzip variant = %s, want HIT", w.Header().Get(StatusHeader))
	}
	if w := get(hSmall, "GET", "http://app.test/evict.js", map[string]string{"Accept-Encoding": "zstd, br, gzip"}); w.Header().Get(StatusHeader) != statusHit {
		t.Fatalf("retained zstd variant = %s, want HIT", w.Header().Get(StatusHeader))
	}
	if w := get(hSmall, "GET", "http://app.test/evict.js", map[string]string{"Accept-Encoding": "gzip, br"}); w.Header().Get(StatusHeader) != statusMiss || !strings.HasPrefix(w.Body.String(), "br:") {
		t.Fatalf("evicted br variant = %s %q, want MISS br", w.Header().Get(StatusHeader), w.Body.String())
	}
}
