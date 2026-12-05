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
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// w2/m767. Render documents stale-while-revalidate, stale-if-error, and
// must-revalidate for Web Service Edge Caching; Cloudflare also revalidates
// expired entries carrying validators via upstream 304 (REVALIDATED) and
// reports UPDATING/STALE during stale serving.

type syncedClock struct {
	mu  sync.Mutex
	now time.Time
}

func newSyncedClock(t time.Time) *syncedClock {
	return &syncedClock{now: t}
}

func (c *syncedClock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *syncedClock) Advance(d time.Duration) {
	c.mu.Lock()
	c.now = c.now.Add(d)
	c.mu.Unlock()
}

func runMemoryAndDisk(t *testing.T, fn func(t *testing.T, disk bool)) {
	t.Helper()
	for _, tc := range []struct {
		name string
		disk bool
	}{
		{"memory", false},
		{"disk", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fn(t, tc.disk)
		})
	}
}

func newModeCache(t *testing.T, upstream http.Handler, disk bool, cfg Config) (*Handler, string) {
	t.Helper()
	if cfg.Profile == "" {
		cfg.Profile = ProfileAll
	}
	if cfg.MaxBytes == 0 {
		cfg.MaxBytes = 1 << 20
	}
	if cfg.MaxObjectBytes == 0 {
		cfg.MaxObjectBytes = 1 << 16
	}
	if disk && cfg.Dir == "" {
		cfg.Dir = t.TempDir()
	}
	return newCacheOver(t, upstream, cfg), cfg.Dir
}

func assertDiskClean(t *testing.T, h *Handler, dir string) {
	t.Helper()
	if dir == "" {
		return
	}
	if got := files(t, dir); len(got) != 0 {
		t.Fatalf("%s holds %v, want 0 leaked files", dir, got)
	}
	h.mu.Lock()
	refs := len(h.fileRefs)
	h.mu.Unlock()
	if refs != 0 {
		t.Fatalf("fileRefs has %d leaked entries", refs)
	}
}

func TestRevalidationDirectiveParsing(t *testing.T) {
	now := time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name       string
		header     http.Header
		wantTTL    time.Duration
		wantSWR    time.Duration
		wantSIE    time.Duration
		wantMust   bool
		wantStatus string
	}{
		{
			name:    "Render documented combined directives",
			header:  http.Header{"Cache-Control": {"stale-while-revalidate=60, stale-if-error=3600, public, max-age=1200"}},
			wantTTL: 1200 * time.Second,
			wantSWR: 60 * time.Second,
			wantSIE: 3600 * time.Second,
		},
		{
			name:     "must-revalidate parsed alongside SWR and SIE",
			header:   http.Header{"Cache-Control": {"max-age=60, must-revalidate, stale-while-revalidate=30, stale-if-error=300"}},
			wantTTL:  60 * time.Second,
			wantSWR:  30 * time.Second,
			wantSIE:  300 * time.Second,
			wantMust: true,
		},
		{
			name:     "proxy-revalidate sets mustRevalidate for shared cache",
			header:   http.Header{"Cache-Control": {"max-age=60, proxy-revalidate"}},
			wantTTL:  60 * time.Second,
			wantMust: true,
		},
		{
			name: "CDN-Cache-Control with freshness replaces Cache-Control revalidation directives",
			header: http.Header{
				"Cdn-Cache-Control": {"max-age=60, stale-while-revalidate=30"},
				"Cache-Control":     {"max-age=0, must-revalidate, stale-if-error=900"},
			},
			wantTTL:  60 * time.Second,
			wantSWR:  30 * time.Second,
			wantSIE:  0,
			wantMust: false,
		},
		{
			name: "CDN-Cache-Control without freshness or opt-out merges revalidation directives onto Cache-Control",
			header: http.Header{
				"Cdn-Cache-Control": {"stale-while-revalidate=45, stale-if-error=90"},
				"Cache-Control":     {"max-age=120, stale-while-revalidate=10"},
			},
			wantTTL: 120 * time.Second,
			wantSWR: 45 * time.Second,
			wantSIE: 90 * time.Second,
		},
		{
			name: "CDN-Cache-Control revalidation-only still honors Cache-Control no-store",
			header: http.Header{
				"Cdn-Cache-Control": {"stale-while-revalidate=45"},
				"Cache-Control":     {"no-store"},
			},
			wantStatus: statusBypass,
		},
		{
			name:    "malformed negative and missing delta-seconds are ignored",
			header:  http.Header{"Cache-Control": {"max-age=60, stale-while-revalidate=-5, stale-if-error=abc, stale-while-revalidate"}},
			wantTTL: 60 * time.Second,
		},
		{
			name:    "duplicate valid directives take conservative minimum",
			header:  http.Header{"Cache-Control": {"max-age=60, stale-while-revalidate=60, stale-while-revalidate=15, stale-if-error=300, stale-if-error=0"}},
			wantTTL: 60 * time.Second,
			wantSWR: 15 * time.Second,
			wantSIE: 0,
		},
		{
			name:    "quoted values and overflow clamp to maxFreshnessTTL",
			header:  http.Header{"Cache-Control": {`max-age=60, stale-while-revalidate="25", stale-if-error=999999999999`}},
			wantTTL: 60 * time.Second,
			wantSWR: 25 * time.Second,
			wantSIE: maxFreshnessTTL,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pol, status := responsePolicyAt(http.StatusOK, tc.header, now)
			if status != tc.wantStatus || pol.ttl != tc.wantTTL || pol.staleWhileRevalidate != tc.wantSWR || pol.staleIfError != tc.wantSIE || pol.mustRevalidate != tc.wantMust {
				t.Fatalf("got (%+v, %q), want (ttl=%v swr=%v sie=%v must=%v, %q)",
					pol, status, tc.wantTTL, tc.wantSWR, tc.wantSIE, tc.wantMust, tc.wantStatus)
			}
		})
	}
}

func TestExpiredRetentionRespectsLRUAndPurge(t *testing.T) {
	runMemoryAndDisk(t, func(t *testing.T, disk bool) {
		clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
		app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Cache-Control", "max-age=60, stale-if-error=300")
			w.Header().Set("ETag", `"`+r.URL.Path+`"`)
			_, _ = w.Write([]byte("payload:" + r.URL.Path))
		})
		// Tight byte bound in memory/disk so 3 entries exceed capacity and force LRU eviction.
		cfg := Config{Now: clk.Now, MaxBytes: 2 * diskBlock, MaxIndexBytes: 1 << 20, MaxObjectBytes: diskBlock}
		if !disk {
			// Two small entries (~2.2 KB total) fit; a third evicts the oldest.
			cfg.MaxBytes = 2500
		}
		h, dir := newModeCache(t, app, disk, cfg)

		get(h, "GET", "http://app.test/a", nil)
		clk.Advance(61 * time.Second) // /a is expired, still within stale-if-error + validator grace

		// Storing /b leaves retainable /a in place because capacity still fits both.
		get(h, "GET", "http://app.test/b", nil)
		h.mu.Lock()
		n := len(h.entries)
		h.mu.Unlock()
		if n != 2 {
			t.Fatalf("entries after storing /b = %d, want 2 (expired retainable /a kept under free space)", n)
		}

		// Storing /c pushes past MaxBytes, so LRU evicts /a cleanly.
		get(h, "GET", "http://app.test/c", nil)
		h.mu.Lock()
		_, hasA := h.entries[cacheKey(httptest.NewRequest("GET", "http://app.test/a", nil))]
		h.mu.Unlock()
		if hasA {
			t.Fatal("expired retainable /a must still be evicted by LRU pressure")
		}

		// Purge removes every entry (fresh and stale) and leaves zero disk files.
		clk.Advance(61 * time.Second) // /b and /c now expired & retainable
		h.Purge()
		h.mu.Lock()
		n = len(h.entries)
		h.mu.Unlock()
		if n != 0 {
			t.Fatalf("entries after Purge = %d, want 0", n)
		}
		assertDiskClean(t, h, dir)
	})
}

func TestConditionalOriginRevalidation304RefreshesMetadataInPlace(t *testing.T) {
	runMemoryAndDisk(t, func(t *testing.T, disk bool) {
		clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
		var (
			hits    atomic.Int64
			mu      sync.Mutex
			seenINM []string
			seenIMS []string
		)
		const lm = "Fri, 04 Dec 2026 11:00:00 GMT"
		app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := hits.Add(1)
			mu.Lock()
			seenINM = append(seenINM, r.Header.Get("If-None-Match"))
			seenIMS = append(seenIMS, r.Header.Get("If-Modified-Since"))
			mu.Unlock()
			if n == 1 {
				w.Header().Set("Cache-Control", "max-age=60")
				w.Header().Set("ETag", `"v1"`)
				w.Header().Set("Last-Modified", lm)
				w.Header().Set("X-Rev", "1")
				_, _ = w.Write([]byte("stable-body"))
				return
			}
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.Header().Set("Cache-Control", "max-age=120")
				w.Header().Set("X-Rev", strconv.FormatInt(n, 10))
				w.Header().Set("Content-Length", "0") // must not clobber stored Content-Length
				w.WriteHeader(http.StatusNotModified)
				return
			}
			t.Errorf("origin request #%d missing If-None-Match: %q", n, r.Header.Get("If-None-Match"))
			w.WriteHeader(http.StatusInternalServerError)
		})
		h, dir := newModeCache(t, app, disk, Config{Now: clk.Now})

		// Initial MISS.
		w := get(h, "GET", "http://app.test/asset.js", nil)
		if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusMiss || w.Body.String() != "stable-body" {
			t.Fatalf("first GET = %d %s %q", w.Code, w.Header().Get(StatusHeader), w.Body.String())
		}
		origFile := storedFile(h, "http://app.test/asset.js")

		// Expire and revalidate with plain GET -> 200 REVALIDATED + full body + updated metadata.
		clk.Advance(61 * time.Second)
		w = get(h, "GET", "http://app.test/asset.js", nil)
		if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusRevalidated || w.Body.String() != "stable-body" {
			t.Fatalf("revalidated GET = %d %s %q, want 200 REVALIDATED stable-body", w.Code, w.Header().Get(StatusHeader), w.Body.String())
		}
		if w.Header().Get("X-Rev") != "2" || w.Header().Get("Content-Length") != strconv.Itoa(len("stable-body")) {
			t.Fatalf("revalidated headers: X-Rev=%q Content-Length=%q", w.Header().Get("X-Rev"), w.Header().Get("Content-Length"))
		}
		if disk {
			if got := storedFile(h, "http://app.test/asset.js"); got != origFile {
				t.Fatalf("disk body file changed from %q to %q on 304 revalidation", origFile, got)
			}
			if got := files(t, dir); len(got) != 1 {
				t.Fatalf("dir holds %v, want single reused file", got)
			}
		}

		// Subsequent GET within refreshed 120s TTL is HIT with reset Age and 0 origin hits.
		clk.Advance(5 * time.Second)
		w = get(h, "GET", "http://app.test/asset.js", nil)
		if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusHit || w.Header().Get("X-Rev") != "2" || w.Header().Get("Age") != "5" {
			t.Fatalf("post-revalidation HIT = %d %s X-Rev=%q Age=%q", w.Code, w.Header().Get(StatusHeader), w.Header().Get("X-Rev"), w.Header().Get("Age"))
		}
		if hits.Load() != 2 {
			t.Fatalf("origin hits = %d, want 2", hits.Load())
		}

		// Expire again; client sends matching If-None-Match -> 304 REVALIDATED.
		clk.Advance(120 * time.Second)
		w = get(h, "GET", "http://app.test/asset.js", map[string]string{"If-None-Match": `"v1"`})
		if w.Code != http.StatusNotModified || w.Body.Len() != 0 || w.Header().Get(StatusHeader) != statusRevalidated || w.Header().Get("X-Rev") != "3" {
			t.Fatalf("conditional revalidated GET = %d %s body=%d X-Rev=%q", w.Code, w.Header().Get(StatusHeader), w.Body.Len(), w.Header().Get("X-Rev"))
		}

		// Expire again; client sends HEAD -> 200 REVALIDATED with Content-Length and empty body.
		clk.Advance(121 * time.Second)
		w = get(h, "HEAD", "http://app.test/asset.js", nil)
		if w.Code != http.StatusOK || w.Body.Len() != 0 || w.Header().Get(StatusHeader) != statusRevalidated || w.Header().Get("Content-Length") != strconv.Itoa(len("stable-body")) {
			t.Fatalf("revalidated HEAD = %d %s body=%d CL=%q", w.Code, w.Header().Get(StatusHeader), w.Body.Len(), w.Header().Get("Content-Length"))
		}

		mu.Lock()
		if seenINM[0] != "" || seenINM[1] != `"v1"` || seenIMS[1] != lm {
			t.Fatalf("origin saw INM=%v IMS=%v", seenINM, seenIMS)
		}
		mu.Unlock()

		// Purge after 304 revalidations removes the reused file cleanly.
		h.Purge()
		assertDiskClean(t, h, dir)
	})
}

func TestConditionalOriginRevalidationLastModifiedOnly(t *testing.T) {
	clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
	const lm = "Fri, 04 Dec 2026 11:00:00 GMT"
	var hits atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Cache-Control", "max-age=60")
			w.Header().Set("Last-Modified", lm)
			_, _ = w.Write([]byte("lm-body"))
			return
		}
		if r.Header.Get("If-Modified-Since") != lm || r.Header.Get("If-None-Match") != "" {
			t.Errorf("unexpected revalidation headers: INM=%q IMS=%q", r.Header.Get("If-None-Match"), r.Header.Get("If-Modified-Since"))
		}
		w.WriteHeader(http.StatusNotModified)
	})
	h, _ := newModeCache(t, app, false, Config{Now: clk.Now})
	get(h, "GET", "http://app.test/lm", nil)
	clk.Advance(61 * time.Second)
	w := get(h, "GET", "http://app.test/lm", nil)
	if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusRevalidated || w.Body.String() != "lm-body" {
		t.Fatalf("Last-Modified revalidation = %d %s %q", w.Code, w.Header().Get(StatusHeader), w.Body.String())
	}
}

func TestConditionalOriginRevalidation200ReplacesEntryAsExpired(t *testing.T) {
	runMemoryAndDisk(t, func(t *testing.T, disk bool) {
		clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
		var hits atomic.Int64
		app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := hits.Add(1)
			w.Header().Set("Cache-Control", "max-age=60")
			w.Header().Set("ETag", `"v`+strconv.FormatInt(n, 10)+`"`)
			_, _ = w.Write([]byte("body-v" + strconv.FormatInt(n, 10)))
		})
		h, dir := newModeCache(t, app, disk, Config{Now: clk.Now})

		get(h, "GET", "http://app.test/doc", nil)
		oldFile := storedFile(h, "http://app.test/doc")

		clk.Advance(61 * time.Second)
		w := get(h, "GET", "http://app.test/doc", nil)
		if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusExpired || w.Body.String() != "body-v2" {
			t.Fatalf("expired 200 refill = %d %s %q", w.Code, w.Header().Get(StatusHeader), w.Body.String())
		}
		if disk {
			got := files(t, dir)
			if len(got) != 1 || got[0] == filepath.Base(oldFile) {
				t.Fatalf("disk dir = %v, want only new file (old %s unlinked)", got, filepath.Base(oldFile))
			}
		}
		w = get(h, "GET", "http://app.test/doc", nil)
		if w.Header().Get(StatusHeader) != statusHit || w.Body.String() != "body-v2" {
			t.Fatalf("post-refill GET = %s %q", w.Header().Get(StatusHeader), w.Body.String())
		}
	})
}

func TestConditionalOriginRevalidation304OptOutEvictsEntry(t *testing.T) {
	runMemoryAndDisk(t, func(t *testing.T, disk bool) {
		clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
		var hits atomic.Int64
		app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			switch hits.Add(1) {
			case 1:
				w.Header().Set("Cache-Control", "max-age=60")
				w.Header().Set("ETag", `"v1"`)
				_, _ = w.Write([]byte("v1"))
			case 2:
				w.Header().Set("Cache-Control", "no-store")
				w.WriteHeader(http.StatusNotModified)
			default:
				w.Header().Set("Cache-Control", "max-age=60")
				_, _ = w.Write([]byte("v3"))
			}
		})
		h, dir := newModeCache(t, app, disk, Config{Now: clk.Now})

		get(h, "GET", "http://app.test/optout", nil)
		clk.Advance(61 * time.Second)
		w := get(h, "GET", "http://app.test/optout", nil)
		if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusRevalidated || w.Body.String() != "v1" {
			t.Fatalf("opt-out 304 = %d %s %q", w.Code, w.Header().Get(StatusHeader), w.Body.String())
		}
		assertDiskClean(t, h, dir)
		w = get(h, "GET", "http://app.test/optout", nil)
		if w.Header().Get(StatusHeader) != statusMiss || w.Body.String() != "v3" {
			t.Fatalf("after opt-out eviction = %s %q, want MISS v3", w.Header().Get(StatusHeader), w.Body.String())
		}
	})
}

func TestConditionalOriginRevalidation304PurgeMidFlightLeavesNoFile(t *testing.T) {
	clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
	inOrigin := make(chan struct{})
	release := make(chan struct{})
	var hits atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if hits.Add(1) == 1 {
			w.Header().Set("Cache-Control", "max-age=60")
			w.Header().Set("ETag", `"v1"`)
			_, _ = w.Write([]byte("disk-body"))
			return
		}
		close(inOrigin)
		<-release
		w.Header().Set("Cache-Control", "max-age=120")
		w.WriteHeader(http.StatusNotModified)
	})
	h, dir := newModeCache(t, app, true, Config{Now: clk.Now})
	get(h, "GET", "http://app.test/midpurge", nil)
	clk.Advance(61 * time.Second)

	var wg sync.WaitGroup
	var w *httptest.ResponseRecorder
	wg.Go(func() {
		w = get(h, "GET", "http://app.test/midpurge", nil)
	})
	<-inOrigin
	h.Purge()
	close(release)
	wg.Wait()

	if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusRevalidated || w.Body.String() != "disk-body" {
		t.Fatalf("mid-purge 304 response = %d %s %q", w.Code, w.Header().Get(StatusHeader), w.Body.String())
	}
	h.mu.Lock()
	n := len(h.entries)
	h.mu.Unlock()
	if n != 0 {
		t.Fatalf("entries after mid-flight purge = %d, want 0", n)
	}
	assertDiskClean(t, h, dir)
}

func TestConditionalOriginRevalidation304LRUEvictionLeavesNoFile(t *testing.T) {
	clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
	var hits atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("If-None-Match") == `"a"` {
			w.Header().Set("Cache-Control", "max-age=120")
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Cache-Control", "max-age=60")
		w.Header().Set("ETag", `"`+r.URL.Path[1:]+`"`)
		_, _ = w.Write([]byte("body:" + r.URL.Path))
	})
	// Room for exactly one 4 KiB disk block so storing /b evicts revalidated /a.
	h, dir := newModeCache(t, app, true, Config{Now: clk.Now, MaxBytes: diskBlock, MaxIndexBytes: 1 << 20, MaxObjectBytes: diskBlock})

	get(h, "GET", "http://app.test/a", nil)
	fileA := storedFile(h, "http://app.test/a")
	clk.Advance(61 * time.Second)
	if w := get(h, "GET", "http://app.test/a", nil); w.Header().Get(StatusHeader) != statusRevalidated {
		t.Fatalf("revalidated /a = %s, want REVALIDATED", w.Header().Get(StatusHeader))
	}
	// Evict /a by storing /b; /a's reused body file must be removed cleanly.
	get(h, "GET", "http://app.test/b", nil)
	got := files(t, dir)
	if len(got) != 1 || got[0] == filepath.Base(fileA) {
		t.Fatalf("dir after LRU eviction of 304-revalidated /a = %v, want only /b's file (not %s)", got, filepath.Base(fileA))
	}
	h.Purge()
	assertDiskClean(t, h, dir)
}

func TestStaleWhileRevalidateWith304UpdatesMetadataInBackground(t *testing.T) {
	runMemoryAndDisk(t, func(t *testing.T, disk bool) {
		clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
		var hits atomic.Int64
		app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if hits.Add(1) == 1 {
				w.Header().Set("Cache-Control", "max-age=60, stale-while-revalidate=30")
				w.Header().Set("ETag", `"v1"`)
				w.Header().Set("X-Rev", "1")
				_, _ = w.Write([]byte("swr-304-body"))
				return
			}
			if r.Header.Get("If-None-Match") == `"v1"` {
				w.Header().Set("Cache-Control", "max-age=120, stale-while-revalidate=30")
				w.Header().Set("X-Rev", "2")
				w.WriteHeader(http.StatusNotModified)
				return
			}
			w.WriteHeader(http.StatusInternalServerError)
		})
		h, dir := newModeCache(t, app, disk, Config{Now: clk.Now})

		get(h, "GET", "http://app.test/swr304", nil)
		origFile := storedFile(h, "http://app.test/swr304")
		clk.Advance(70 * time.Second)

		w := get(h, "GET", "http://app.test/swr304", nil)
		if w.Header().Get(StatusHeader) != statusUpdating || w.Header().Get("X-Rev") != "1" || w.Body.String() != "swr-304-body" {
			t.Fatalf("SWR 304 stale answer = %s X-Rev=%q %q", w.Header().Get(StatusHeader), w.Header().Get("X-Rev"), w.Body.String())
		}
		h.waitBackground()

		if disk {
			if got := storedFile(h, "http://app.test/swr304"); got != origFile {
				t.Fatalf("disk file changed across background 304 from %q to %q", origFile, got)
			}
		}
		w = get(h, "GET", "http://app.test/swr304", nil)
		if w.Header().Get(StatusHeader) != statusHit || w.Header().Get("X-Rev") != "2" || w.Header().Get("Age") != "0" || w.Body.String() != "swr-304-body" {
			t.Fatalf("post-SWR-304 HIT = %s X-Rev=%q Age=%q %q", w.Header().Get(StatusHeader), w.Header().Get("X-Rev"), w.Header().Get("Age"), w.Body.String())
		}
		h.Purge()
		assertDiskClean(t, h, dir)
	})
}

func TestStaleWhileRevalidateServesImmediatelyAndCoalescesOneRefresh(t *testing.T) {
	runMemoryAndDisk(t, func(t *testing.T, disk bool) {
		clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
		inOrigin := make(chan struct{})
		release := make(chan struct{})
		var hits atomic.Int64
		var bgSawINM atomic.Value
		app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			n := hits.Add(1)
			if n == 1 {
				w.Header().Set("Cache-Control", "max-age=60, stale-while-revalidate=30")
				w.Header().Set("ETag", `"v1"`)
				_, _ = w.Write([]byte("stale-v1"))
				return
			}
			bgSawINM.Store(r.Header.Get("If-None-Match"))
			if n == 2 {
				close(inOrigin)
				<-release
			}
			w.Header().Set("Cache-Control", "max-age=120, stale-while-revalidate=30")
			w.Header().Set("ETag", `"v2"`)
			_, _ = w.Write([]byte("fresh-v2"))
		})
		h, dir := newModeCache(t, app, disk, Config{Now: clk.Now})

		// Seed cache.
		if w := get(h, "GET", "http://app.test/swr", nil); w.Header().Get(StatusHeader) != statusMiss || w.Body.String() != "stale-v1" {
			t.Fatalf("seed = %s %q", w.Header().Get(StatusHeader), w.Body.String())
		}

		// Expire into stale-while-revalidate window.
		clk.Advance(70 * time.Second)

		// Fire 10 concurrent callers while the origin refresh is blocked.
		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				w := get(h, "GET", "http://app.test/swr", nil)
				if w.Code != http.StatusOK || w.Body.String() != "stale-v1" {
					t.Errorf("SWR caller got %d %q, want 200 stale-v1", w.Code, w.Body.String())
				}
				if got := w.Header().Get(StatusHeader); got != statusUpdating {
					t.Errorf("SWR CF-Cache-Status = %q, want %q", got, statusUpdating)
				}
				if got := w.Header().Get("Age"); got != "70" {
					t.Errorf("SWR Age = %q, want 70", got)
				}
			})
		}
		// All 10 callers must complete immediately without waiting on release.
		wg.Wait()
		<-inOrigin
		if hits.Load() != 2 {
			t.Fatalf("origin hits during SWR = %d, want 2 (seed + exactly 1 coalesced background refresh)", hits.Load())
		}
		if got, _ := bgSawINM.Load().(string); got != `"v1"` {
			t.Fatalf("background refresh If-None-Match = %q, want %q", got, `"v1"`)
		}

		// Complete background refresh and verify subsequent request is fresh HIT.
		close(release)
		h.waitBackground()

		w := get(h, "GET", "http://app.test/swr", nil)
		if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusHit || w.Body.String() != "fresh-v2" {
			t.Fatalf("after SWR refresh = %d %s %q, want 200 HIT fresh-v2", w.Code, w.Header().Get(StatusHeader), w.Body.String())
		}
		if hits.Load() != 2 {
			t.Fatalf("origin hits after HIT = %d, want 2", hits.Load())
		}
		if disk {
			if got := files(t, dir); len(got) != 1 {
				t.Fatalf("disk dir holds %v, want 1 file (old stale file removed)", got)
			}
		}
	})
}

func TestStaleWhileRevalidatePurgeMidRefreshDiscardsResult(t *testing.T) {
	runMemoryAndDisk(t, func(t *testing.T, disk bool) {
		clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
		inOrigin := make(chan struct{})
		release := make(chan struct{})
		var hits atomic.Int64
		app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			n := hits.Add(1)
			w.Header().Set("Cache-Control", "max-age=60, stale-while-revalidate=30")
			w.Header().Set("ETag", `"v`+strconv.FormatInt(n, 10)+`"`)
			if n == 2 {
				close(inOrigin)
				<-release
			}
			_, _ = w.Write([]byte("v" + strconv.FormatInt(n, 10)))
		})
		h, dir := newModeCache(t, app, disk, Config{Now: clk.Now})

		get(h, "GET", "http://app.test/swr-purge", nil)
		clk.Advance(70 * time.Second)

		w := get(h, "GET", "http://app.test/swr-purge", nil)
		if w.Header().Get(StatusHeader) != statusUpdating || w.Body.String() != "v1" {
			t.Fatalf("SWR = %s %q", w.Header().Get(StatusHeader), w.Body.String())
		}
		<-inOrigin

		// Purge while background refresh is still in flight.
		h.Purge()
		close(release)
		h.waitBackground()

		// Purged cache must remain empty and leak no disk files.
		h.mu.Lock()
		n := len(h.entries)
		h.mu.Unlock()
		if n != 0 {
			t.Fatalf("entries after mid-SWR Purge = %d, want 0", n)
		}
		assertDiskClean(t, h, dir)

		// Next request must be a cold MISS fetching v3.
		w = get(h, "GET", "http://app.test/swr-purge", nil)
		if w.Header().Get(StatusHeader) != statusMiss || w.Body.String() != "v3" {
			t.Fatalf("post-purge GET = %s %q, want MISS v3", w.Header().Get(StatusHeader), w.Body.String())
		}
	})
}

func TestStaleWhileRevalidateClientDisconnectDoesNotCancelBackgroundRefresh(t *testing.T) {
	clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
	inOrigin := make(chan struct{})
	release := make(chan struct{})
	var hits atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=60, stale-while-revalidate=30")
		if n == 2 {
			close(inOrigin)
			<-release
		}
		_, _ = w.Write([]byte("v" + strconv.FormatInt(n, 10)))
	})
	h, _ := newModeCache(t, app, false, Config{Now: clk.Now})

	get(h, "GET", "http://app.test/swr-ctx", nil)
	clk.Advance(70 * time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	req := httptest.NewRequest("GET", "http://app.test/swr-ctx", nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Header().Get(StatusHeader) != statusUpdating || rec.Body.String() != "v1" {
		t.Fatalf("SWR = %s %q", rec.Header().Get(StatusHeader), rec.Body.String())
	}
	<-inOrigin
	cancel() // client disconnects before origin answers
	close(release)
	h.waitBackground()

	w := get(h, "GET", "http://app.test/swr-ctx", nil)
	if w.Header().Get(StatusHeader) != statusHit || w.Body.String() != "v2" {
		t.Fatalf("after client disconnect = %s %q, want HIT v2", w.Header().Get(StatusHeader), w.Body.String())
	}
}

func TestStaleWhileRevalidatePastWindowForcesSynchronousRefresh(t *testing.T) {
	clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
	var hits atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=60, stale-while-revalidate=30")
		_, _ = w.Write([]byte("v" + strconv.FormatInt(n, 10)))
	})
	h, _ := newModeCache(t, app, false, Config{Now: clk.Now})

	get(h, "GET", "http://app.test/swr-exp", nil)
	clk.Advance(91 * time.Second) // past max-age + swr
	w := get(h, "GET", "http://app.test/swr-exp", nil)
	if w.Header().Get(StatusHeader) != statusExpired || w.Body.String() != "v2" {
		t.Fatalf("past SWR window = %s %q, want EXPIRED v2", w.Header().Get(StatusHeader), w.Body.String())
	}
}

func TestMustRevalidateBlocksStaleServingPastTTL(t *testing.T) {
	for _, directive := range []string{"must-revalidate", "proxy-revalidate"} {
		t.Run(directive, func(t *testing.T) {
			clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
			var fail atomic.Bool
			var hits atomic.Int64
			app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				n := hits.Add(1)
				if fail.Load() {
					w.WriteHeader(http.StatusServiceUnavailable)
					_, _ = w.Write([]byte("down"))
					return
				}
				w.Header().Set("Cache-Control", "max-age=60, "+directive+", stale-while-revalidate=30")
				_, _ = w.Write([]byte("v" + strconv.FormatInt(n, 10)))
			})
			h, _ := newModeCache(t, app, false, Config{Now: clk.Now})

			get(h, "GET", "http://app.test/mr", nil)
			clk.Advance(70 * time.Second) // within SWR window, but must-revalidate forbids serving stale

			// Synchronous refresh returns fresh v2 directly, never stale v1.
			w := get(h, "GET", "http://app.test/mr", nil)
			if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusExpired || w.Body.String() != "v2" {
				t.Fatalf("with %s = %d %s %q, want 200 EXPIRED v2", directive, w.Code, w.Header().Get(StatusHeader), w.Body.String())
			}

			// When origin fails and no stale-if-error is present, error propagates.
			clk.Advance(70 * time.Second)
			fail.Store(true)
			w = get(h, "GET", "http://app.test/mr", nil)
			if w.Code != http.StatusServiceUnavailable || w.Header().Get(StatusHeader) != statusBypass {
				t.Fatalf("origin 503 with %s = %d %s, want 503 BYPASS", directive, w.Code, w.Header().Get(StatusHeader))
			}
		})
	}
}

func TestStaleIfErrorServesStaleOn5xxAndTransportErrors(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		dropConn  bool
		wantAfter int
	}{
		{"500", http.StatusInternalServerError, false, http.StatusInternalServerError},
		{"502", http.StatusBadGateway, false, http.StatusBadGateway},
		{"503", http.StatusServiceUnavailable, false, http.StatusServiceUnavailable},
		{"504", http.StatusGatewayTimeout, false, http.StatusGatewayTimeout},
		{"transport reset", 0, true, http.StatusBadGateway},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runMemoryAndDisk(t, func(t *testing.T, disk bool) {
				clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
				var fail atomic.Bool
				app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if fail.Load() {
						if tc.dropConn {
							if hj, ok := w.(http.Hijacker); ok {
								if conn, _, err := hj.Hijack(); err == nil {
									_ = conn.Close()
									return
								}
							}
						}
						w.WriteHeader(tc.status)
						_, _ = w.Write([]byte("upstream error"))
						return
					}
					w.Header().Set("Cache-Control", "max-age=60, stale-if-error=3600")
					w.Header().Set("ETag", `"sie-v1"`)
					_, _ = w.Write([]byte("cached-ok"))
				})
				h, dir := newModeCache(t, app, disk, Config{Now: clk.Now})

				if w := get(h, "GET", "http://app.test/sie", nil); w.Code != http.StatusOK || w.Body.String() != "cached-ok" {
					t.Fatalf("seed = %d %q", w.Code, w.Body.String())
				}

				fail.Store(true)
				clk.Advance(100 * time.Second) // expired, within stale-if-error=3600

				// Plain GET gets 200 STALE with cached body and accurate Age.
				w := get(h, "GET", "http://app.test/sie", nil)
				if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusStale || w.Body.String() != "cached-ok" || w.Header().Get("Age") != "100" {
					t.Fatalf("within SIE GET = %d %s Age=%q %q", w.Code, w.Header().Get(StatusHeader), w.Header().Get("Age"), w.Body.String())
				}

				// HEAD within SIE gets 200 STALE with Content-Length and empty body.
				w = get(h, "HEAD", "http://app.test/sie", nil)
				if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusStale || w.Body.Len() != 0 || w.Header().Get("Content-Length") != strconv.Itoa(len("cached-ok")) {
					t.Fatalf("within SIE HEAD = %d %s body=%d CL=%q", w.Code, w.Header().Get(StatusHeader), w.Body.Len(), w.Header().Get("Content-Length"))
				}

				// Conditional client GET within SIE gets 304 STALE.
				w = get(h, "GET", "http://app.test/sie", map[string]string{"If-None-Match": `"sie-v1"`})
				if w.Code != http.StatusNotModified || w.Header().Get(StatusHeader) != statusStale || w.Body.Len() != 0 {
					t.Fatalf("within SIE conditional GET = %d %s body=%d", w.Code, w.Header().Get(StatusHeader), w.Body.Len())
				}

				// Advance past expires + stale-if-error: error propagates and entry is evicted.
				clk.Advance(3600 * time.Second)
				w = get(h, "GET", "http://app.test/sie", nil)
				if w.Code != tc.wantAfter {
					t.Fatalf("past SIE window = %d %s, want %d", w.Code, w.Header().Get(StatusHeader), tc.wantAfter)
				}
				h.mu.Lock()
				n := len(h.entries)
				h.mu.Unlock()
				if n != 0 {
					t.Fatalf("entries past SIE failure = %d, want 0", n)
				}
				assertDiskClean(t, h, dir)
			})
		})
	}
}

func TestStaleIfErrorDoesNotTriggerOn400Or404(t *testing.T) {
	for _, tc := range []struct {
		code       int
		wantStatus string
	}{
		{http.StatusBadRequest, statusBypass},
		{http.StatusNotFound, statusExpired},
	} {
		t.Run(strconv.Itoa(tc.code), func(t *testing.T) {
			clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
			var hits atomic.Int64
			app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				if hits.Add(1) == 1 {
					w.Header().Set("Cache-Control", "max-age=60, stale-if-error=3600")
					_, _ = w.Write([]byte("ok"))
					return
				}
				w.WriteHeader(tc.code)
				_, _ = w.Write([]byte("client-err"))
			})
			h, _ := newModeCache(t, app, false, Config{Now: clk.Now})
			get(h, "GET", "http://app.test/client-err", nil)
			clk.Advance(61 * time.Second)
			w := get(h, "GET", "http://app.test/client-err", nil)
			if w.Code != tc.code || w.Header().Get(StatusHeader) != tc.wantStatus || w.Body.String() != "client-err" {
				t.Fatalf("upstream %d with SIE = %d %s %q, want %d %s client-err", tc.code, w.Code, w.Header().Get(StatusHeader), w.Body.String(), tc.code, tc.wantStatus)
			}
		})
	}
}

func TestMustRevalidateAllowsExplicitStaleIfErrorOn5xx(t *testing.T) {
	clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
	var fail atomic.Bool
	var hits atomic.Int64
	app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n := hits.Add(1)
		if fail.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "max-age=60, must-revalidate, stale-if-error=3600")
		_, _ = w.Write([]byte("v" + strconv.FormatInt(n, 10)))
	})
	h, _ := newModeCache(t, app, false, Config{Now: clk.Now})

	get(h, "GET", "http://app.test/mr-sie", nil)
	clk.Advance(70 * time.Second)
	fail.Store(true)
	w := get(h, "GET", "http://app.test/mr-sie", nil)
	if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusStale || w.Body.String() != "v1" {
		t.Fatalf("must-revalidate + stale-if-error on 503 = %d %s %q, want 200 STALE v1", w.Code, w.Header().Get(StatusHeader), w.Body.String())
	}
}

func TestStaleIfErrorConcurrentFollowersReceiveStaleCleanly(t *testing.T) {
	runMemoryAndDisk(t, func(t *testing.T, disk bool) {
		clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
		var hits atomic.Int64
		app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if hits.Add(1) == 1 {
				w.Header().Set("Cache-Control", "max-age=60, stale-if-error=3600")
				_, _ = w.Write([]byte("shared-stale"))
				return
			}
			time.Sleep(30 * time.Millisecond)
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte("broken"))
		})
		h, _ := newModeCache(t, app, disk, Config{Now: clk.Now})

		get(h, "GET", "http://app.test/sie-race", nil)
		clk.Advance(70 * time.Second)

		var wg sync.WaitGroup
		for range 10 {
			wg.Go(func() {
				w := get(h, "GET", "http://app.test/sie-race", nil)
				if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusStale || w.Body.String() != "shared-stale" {
					t.Errorf("concurrent SIE caller = %d %s %q, want 200 STALE shared-stale", w.Code, w.Header().Get(StatusHeader), w.Body.String())
				}
			})
		}
		wg.Wait()
		if hits.Load() != 2 {
			t.Fatalf("origin hits = %d, want 2 (1 seed + 1 coalesced failing refresh)", hits.Load())
		}
	})
}

func TestBackgroundSWRRefreshErrorPreservesStaleIfErrorEntry(t *testing.T) {
	for _, dropConn := range []bool{false, true} {
		name := "503"
		if dropConn {
			name = "transport-reset"
		}
		t.Run(name, func(t *testing.T) {
			runMemoryAndDisk(t, func(t *testing.T, disk bool) {
				clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
				var fail atomic.Bool
				app := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
					if fail.Load() {
						if dropConn {
							if hj, ok := w.(http.Hijacker); ok {
								if conn, _, err := hj.Hijack(); err == nil {
									_ = conn.Close()
									return
								}
							}
						}
						w.WriteHeader(http.StatusServiceUnavailable)
						return
					}
					w.Header().Set("Cache-Control", "max-age=60, stale-while-revalidate=30, stale-if-error=3600")
					_, _ = w.Write([]byte("resilient"))
				})
				h, _ := newModeCache(t, app, disk, Config{Now: clk.Now})

				get(h, "GET", "http://app.test/swr-sie", nil)
				fail.Store(true)

				// Trigger background SWR refresh that fails.
				clk.Advance(70 * time.Second)
				w := get(h, "GET", "http://app.test/swr-sie", nil)
				if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusUpdating || w.Body.String() != "resilient" {
					t.Fatalf("SWR during outage = %d %s %q", w.Code, w.Header().Get(StatusHeader), w.Body.String())
				}
				h.waitBackground()

				// Past SWR window, still within stale-if-error: entry must still be intact and answer STALE.
				clk.Advance(30 * time.Second)
				w = get(h, "GET", "http://app.test/swr-sie", nil)
				if w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusStale || w.Body.String() != "resilient" {
					t.Fatalf("post-failed-SWR SIE = %d %s %q, want 200 STALE resilient", w.Code, w.Header().Get(StatusHeader), w.Body.String())
				}
			})
		})
	}
}

type blockingResponseWriter struct {
	*httptest.ResponseRecorder
	once    sync.Once
	writing chan struct{}
	release chan struct{}
}

func (b *blockingResponseWriter) Write(p []byte) (int, error) {
	b.once.Do(func() {
		close(b.writing)
		<-b.release
	})
	return b.ResponseRecorder.Write(p)
}

// TestSettledFlightDetachesBeforeBodyStreamCompletes pins the CI deadlock in
// TestPeerTierRevalidationSWRAndSIE: once a 304 revalidation or stale-if-error
// flight has settled, its map slot in h.flights and its fill slot in h.fills
// must already be released even while the leader is still streaming its body or
// unwinding runFlight. Otherwise a follow-up SWR request sees the settled flight
// in h.flights, returns UPDATING without starting a background refresh, and
// a follow-up SIE recovery request coalesces onto the already-finished STALE
// flight instead of probing the recovered origin.
func TestSettledFlightDetachesBeforeBodyStreamCompletes(t *testing.T) {
	const policy = "max-age=60, stale-while-revalidate=30, stale-if-error=300"

	t.Run("304-revalidation-into-SWR", func(t *testing.T) {
		runMemoryAndDisk(t, func(t *testing.T, disk bool) {
			clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
			var (
				mode  atomic.Int32 // 0=seed, 1=304, 2=swr-v2
				inSWR = make(chan struct{})
			)
			app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch mode.Load() {
				case 1:
					if r.Header.Get("If-None-Match") == `"v1"` {
						w.Header().Set("Cache-Control", policy)
						w.Header().Set("X-Rev", "reval")
						w.WriteHeader(http.StatusNotModified)
						return
					}
				case 2:
					close(inSWR)
					w.Header().Set("Cache-Control", policy)
					w.Header().Set("ETag", `"v2"`)
					_, _ = w.Write([]byte("v2"))
					return
				}
				w.Header().Set("Cache-Control", policy)
				w.Header().Set("ETag", `"v1"`)
				_, _ = w.Write([]byte("v1"))
			})
			// MaxFills: 1 also verifies the settled 304 flight released its fill slot.
			h, dir := newModeCache(t, app, disk, Config{Now: clk.Now, MaxFills: 1})

			if w := get(h, "GET", "http://app.test/a.css", nil); w.Header().Get(StatusHeader) != statusMiss || w.Body.String() != "v1" {
				t.Fatalf("seed = %s %q", w.Header().Get(StatusHeader), w.Body.String())
			}

			// Expire past SWR and start a 304 revalidation whose client stalls mid-body.
			clk.Advance(95 * time.Second)
			mode.Store(1)
			leader := &blockingResponseWriter{
				ResponseRecorder: httptest.NewRecorder(),
				writing:          make(chan struct{}),
				release:          make(chan struct{}),
			}
			leaderDone := make(chan struct{})
			go func() {
				defer close(leaderDone)
				h.ServeHTTP(leader, httptest.NewRequest("GET", "http://app.test/a.css", nil))
			}()
			<-leader.writing

			// While the 304 leader is still blocked writing its body, advance into the
			// refreshed entry's SWR window and send a follow-up request: it MUST start
			// a real background refresh rather than coalescing onto the settled 304 flight.
			clk.Advance(70 * time.Second)
			mode.Store(2)
			swrResp := get(h, "GET", "http://app.test/a.css", nil)
			if swrResp.Code != http.StatusOK || swrResp.Header().Get(StatusHeader) != statusUpdating || swrResp.Body.String() != "v1" {
				close(leader.release)
				<-leaderDone
				t.Fatalf("SWR follow-up = %d %s %q, want 200 UPDATING v1", swrResp.Code, swrResp.Header().Get(StatusHeader), swrResp.Body.String())
			}
			select {
			case <-inSWR:
			case <-time.After(2 * time.Second):
				close(leader.release)
				<-leaderDone
				t.Fatal("background SWR refresh never started while settled 304 leader was still streaming")
			}
			h.waitBackground()

			// Unblock the slow 304 leader and confirm both its response and the refreshed HIT.
			close(leader.release)
			<-leaderDone
			if leader.Code != http.StatusOK || leader.Header().Get(StatusHeader) != statusRevalidated || leader.Body.String() != "v1" {
				t.Fatalf("leader = %d %s %q, want 200 REVALIDATED v1", leader.Code, leader.Header().Get(StatusHeader), leader.Body.String())
			}
			if w := get(h, "GET", "http://app.test/a.css", nil); w.Header().Get(StatusHeader) != statusHit || w.Body.String() != "v2" {
				t.Fatalf("after SWR = %s %q, want HIT v2", w.Header().Get(StatusHeader), w.Body.String())
			}
			h.Purge()
			assertDiskClean(t, h, dir)
		})
	})

	t.Run("stale-if-error-into-recovery", func(t *testing.T) {
		runMemoryAndDisk(t, func(t *testing.T, disk bool) {
			clk := newSyncedClock(time.Date(2026, 12, 4, 12, 0, 0, 0, time.UTC))
			var mode atomic.Int32 // 0=seed, 1=503, 2=304-recovered
			app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch mode.Load() {
				case 1:
					w.WriteHeader(http.StatusServiceUnavailable)
					return
				case 2:
					if r.Header.Get("If-None-Match") == `"v1"` {
						w.Header().Set("Cache-Control", policy)
						w.Header().Set("X-Rev", "recovered")
						w.WriteHeader(http.StatusNotModified)
						return
					}
				}
				w.Header().Set("Cache-Control", policy)
				w.Header().Set("ETag", `"v1"`)
				_, _ = w.Write([]byte("v1"))
			})
			h, dir := newModeCache(t, app, disk, Config{Now: clk.Now, MaxFills: 1})

			get(h, "GET", "http://app.test/b.css", nil)
			clk.Advance(95 * time.Second)
			mode.Store(1)

			leader := &blockingResponseWriter{
				ResponseRecorder: httptest.NewRecorder(),
				writing:          make(chan struct{}),
				release:          make(chan struct{}),
			}
			leaderDone := make(chan struct{})
			go func() {
				defer close(leaderDone)
				h.ServeHTTP(leader, httptest.NewRequest("GET", "http://app.test/b.css", nil))
			}()
			<-leader.writing

			// Origin recovers while the SIE leader is still streaming its stale body.
			// A new request must probe origin and return REVALIDATED, not join the settled STALE flight.
			mode.Store(2)
			recResp := get(h, "GET", "http://app.test/b.css", nil)
			close(leader.release)
			<-leaderDone

			if recResp.Code != http.StatusOK || recResp.Header().Get(StatusHeader) != statusRevalidated || recResp.Header().Get("X-Rev") != "recovered" {
				t.Fatalf("recovery follow-up = %d %s X-Rev=%q, want 200 REVALIDATED X-Rev=recovered",
					recResp.Code, recResp.Header().Get(StatusHeader), recResp.Header().Get("X-Rev"))
			}
			if leader.Code != http.StatusOK || leader.Header().Get(StatusHeader) != statusStale || leader.Body.String() != "v1" {
				t.Fatalf("leader = %d %s %q, want 200 STALE v1", leader.Code, leader.Header().Get(StatusHeader), leader.Body.String())
			}
			h.Purge()
			assertDiskClean(t, h, dir)
		})
	})
}
