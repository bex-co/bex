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
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// w9/m851. A tier replica stores a response up to 512 MiB, the cacheable size
// Cloudflare, Render's CDN, documents, and passes a larger one through. These
// tests run the tier's own bounds (TierMaxBytes, TierMaxObjectBytes,
// TierMaxFillBytes) over generated bodies of hundreds of MiB, streamed and
// checked byte by byte, never held whole in the test's memory.

const (
	mib = int64(1) << 20
	// storedSize is under the cap, passedSize over it.
	storedSize = 400 * mib
	passedSize = 600 * mib
)

// patternCycle is the period of a generated body: a prime, so a slice taken
// from the wrong offset, or a byte dropped or repeated, shows.
const patternCycle = 251

var patternBlock = func() []byte {
	b := make([]byte, 64<<10+patternCycle)
	for i := range b {
		b[i] = byte(i % patternCycle)
	}
	return b
}()

// patternAt reads the generated body at any offset.
type patternAt struct{}

func (patternAt) ReadAt(b []byte, off int64) (int, error) {
	for n := 0; n < len(b); {
		n += copy(b[n:], patternBlock[(off+int64(n))%patternCycle:])
	}
	return len(b), nil
}

// largeOrigin serves a generated body of ?size= bytes, cacheable for ten
// minutes, with its length and byte ranges as Go's file server serves them,
// or, with ?chunked and no Range, streamed with no length.
type largeOrigin struct {
	hits, ranged atomic.Int64
}

func (o *largeOrigin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	o.hits.Add(1)
	if r.Header.Get("Range") != "" {
		o.ranged.Add(1)
	}
	size, _ := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	w.Header().Set("Cache-Control", "max-age=600")
	w.Header().Set("Content-Type", "application/octet-stream")
	body := io.NewSectionReader(patternAt{}, 0, size)
	if r.URL.Query().Has("chunked") && r.Header.Get("Range") == "" {
		_, _ = io.Copy(w, body)
		return
	}
	http.ServeContent(w, r, "", time.Time{}, body)
}

// bodyCheck is a response writer that keeps no body: it counts the bytes and
// checks each against the generated body from offset from.
type bodyCheck struct {
	header   http.Header
	code     int
	from, n  int64
	mismatch bool
}

func (c *bodyCheck) Header() http.Header { return c.header }

func (c *bodyCheck) WriteHeader(code int) {
	if c.code == 0 {
		c.code = code
	}
}

func (c *bodyCheck) Write(p []byte) (int, error) {
	c.WriteHeader(http.StatusOK)
	for i := 0; i < len(p); {
		at := (c.from + c.n + int64(i)) % patternCycle
		k := min(len(p)-i, len(patternBlock)-int(at))
		if !bytes.Equal(p[i:i+k], patternBlock[at:int(at)+k]) {
			c.mismatch = true
		}
		i += k
	}
	c.n += int64(len(p))
	return len(p), nil
}

func (c *bodyCheck) Flush() {}

// serveLarge sends h one request and checks its body as the generated one
// from offset from.
func serveLarge(h http.Handler, method, target string, from int64, header map[string]string) *bodyCheck {
	r := httptest.NewRequest(method, target, nil)
	for k, v := range header {
		r.Header.Set(k, v)
	}
	c := &bodyCheck{header: http.Header{}, from: from}
	h.ServeHTTP(c, r)
	return c
}

// assertLarge checks that c answered code with status and exactly n bytes of
// the generated body.
func assertLarge(t *testing.T, what string, c *bodyCheck, code int, status string, n int64) {
	t.Helper()
	if c.code != code || c.header.Get(StatusHeader) != status || c.n != n || c.mismatch {
		t.Fatalf("%s = %d %s with %d bytes (mismatch %v), want %d %s with %d bytes of the body",
			what, c.code, c.header.Get(StatusHeader), c.n, c.mismatch, code, status, n)
	}
}

// newTierCache is a cache with a tier replica's bounds over a largeOrigin.
func newTierCache(t *testing.T) (*Handler, *largeOrigin, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("moves hundreds of MiB through the cache")
	}
	o := &largeOrigin{}
	h, dir := newDiskCache(t, o, Config{MaxBytes: TierMaxBytes, MaxObjectBytes: TierMaxObjectBytes,
		MaxFillBytes: TierMaxFillBytes, MaxIndexBytes: TierMaxIndexBytes})
	return h, o, dir
}

// assertStoredOnly checks that dir holds exactly the body files of the
// entries the cache holds, sized as they are, and that no copy holds any of
// the fill budget: nothing is left half filled.
func assertStoredOnly(t *testing.T, h *Handler, dir string, sizes ...int64) {
	t.Helper()
	h.mu.Lock()
	held := map[string]int64{}
	for el := h.lru.Front(); el != nil; el = el.Next() {
		e := el.Value.(*entry)
		held[filepath.Base(e.file)] = e.size
	}
	h.mu.Unlock()
	names := files(t, dir)
	if len(names) != len(sizes) || len(held) != len(sizes) {
		t.Fatalf("%s holds %v and the cache %d entries, want %d stored bodies", dir, names, len(held), len(sizes))
	}
	for _, name := range names {
		info, err := os.Stat(filepath.Join(dir, name))
		if size, ok := held[name]; err != nil || !ok || info.Size() != size {
			t.Fatalf("%s: %v, %v; want the body of a stored entry", name, info, err)
		}
	}
	awaitFreeBudget(t, h)
}

// awaitFreeBudget waits until no copy holds any of the fill budget: a live
// fill lets go of its share only after its client has the last bytes.
func awaitFreeBudget(t *testing.T, h *Handler) {
	t.Helper()
	eventually(t, "the fill budget's release", func() bool { return h.fillBytes.used.Load() == 0 })
}

// streamed runs serve, failing t when it allocates more than 64 MiB: a body
// streamed to its file and back allocates a few copy buffers, and one held in
// memory at least its own 400 MiB.
func streamed(t *testing.T, what string, serve func()) {
	t.Helper()
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	serve()
	runtime.ReadMemStats(&after)
	if alloc := after.TotalAlloc - before.TotalAlloc; alloc > 64<<20 {
		t.Fatalf("%s allocated %d MiB", what, alloc>>20)
	}
}

func TestTheTierStoresA400MiBResponseOnDiskAndServesItsHitsFromThere(t *testing.T) {
	h, o, dir := newTierCache(t)
	target := fmt.Sprintf("http://app.test/installer.bin?size=%d", storedSize)
	streamed(t, "a 400 MiB fill and hit", func() {
		assertLarge(t, "the fill", serveLarge(h, "GET", target, 0, nil), http.StatusOK, statusMiss, storedSize)
		assertLarge(t, "the next GET", serveLarge(h, "GET", target, 0, nil), http.StatusOK, statusHit, storedSize)
	})
	if o.hits.Load() != 1 {
		t.Fatalf("origin hits = %d, want 1", o.hits.Load())
	}
	assertStoredOnly(t, h, dir, storedSize)
}

// Cloudflare's cap is 512 MB, read as MiB: a body of exactly the cap is
// stored, one byte more is passed through, announced or not, and leaves no
// file.
func TestTheTierStoresUpToTheCapAndNotOneByteMore(t *testing.T) {
	h, o, dir := newTierCache(t)
	if TierMaxObjectBytes != 512*mib {
		t.Fatalf("the cap is %d bytes, want Cloudflare's 512 MB as 512 MiB", int64(TierMaxObjectBytes))
	}
	atCap := fmt.Sprintf("http://app.test/at-cap.bin?size=%d", TierMaxObjectBytes)
	assertLarge(t, "the fill at the cap", serveLarge(h, "GET", atCap, 0, nil), http.StatusOK, statusMiss, TierMaxObjectBytes)
	assertLarge(t, "the GET after it", serveLarge(h, "GET", atCap, 0, nil), http.StatusOK, statusHit, TierMaxObjectBytes)

	over := fmt.Sprintf("http://app.test/over.bin?size=%d", TierMaxObjectBytes+1)
	assertLarge(t, "an announced byte over the cap", serveLarge(h, "GET", over, 0, nil), http.StatusOK, statusDynamic, TierMaxObjectBytes+1)
	// Unannounced, the fill learns the length only as the body overflows.
	assertLarge(t, "an unannounced byte over the cap", serveLarge(h, "GET", over+"&chunked", 0, nil), http.StatusOK, statusMiss, TierMaxObjectBytes+1)
	assertLarge(t, "the unannounced body again", serveLarge(h, "GET", over+"&chunked", 0, nil), http.StatusOK, statusMiss, TierMaxObjectBytes+1)
	if o.hits.Load() != 4 {
		t.Fatalf("origin hits = %d, want 1 for the stored body and 3 for the one over the cap", o.hits.Load())
	}
	assertStoredOnly(t, h, dir, TierMaxObjectBytes)
}

// A cold Range miss on a large body fills the whole body once, without the
// Range, and answers the leader its slice; the next Range is sliced from the
// store. Over the cap, the client's own Range goes to the app, and the full
// body is never read into the store.
func TestALargeRangeMissFillsOnceAndOneOverTheCapIsProxied(t *testing.T) {
	h, o, dir := newTierCache(t)
	stored := fmt.Sprintf("http://app.test/video.mp4?size=%d", storedSize)
	first, last := storedSize-1000, storedSize-601
	slice := map[string]string{"Range": fmt.Sprintf("bytes=%d-%d", first, last)}
	var c *bodyCheck
	streamed(t, "a 400 MiB ranged fill", func() { c = serveLarge(h, "GET", stored, first, slice) })
	assertLarge(t, "the cold Range", c, http.StatusPartialContent, statusMiss, last-first+1)
	if cr := c.header.Get("Content-Range"); cr != fmt.Sprintf("bytes %d-%d/%d", first, last, storedSize) {
		t.Fatalf("the cold Range's Content-Range = %q", cr)
	}
	mid := 200 * mib
	c = serveLarge(h, "GET", stored, mid, map[string]string{"Range": fmt.Sprintf("bytes=%d-", mid)})
	assertLarge(t, "the next Range", c, http.StatusPartialContent, statusHit, storedSize-mid)
	if o.hits.Load() != 1 || o.ranged.Load() != 0 {
		t.Fatalf("origin hits = %d, %d with a Range; want one fill without it", o.hits.Load(), o.ranged.Load())
	}

	passed := fmt.Sprintf("http://app.test/film.mp4?size=%d", passedSize)
	first = passedSize - 1000
	for range 2 {
		c = serveLarge(h, "GET", passed, first, map[string]string{"Range": fmt.Sprintf("bytes=%d-", first)})
		assertLarge(t, "a Range over the cap", c, http.StatusPartialContent, statusDynamic, 1000)
	}
	if o.ranged.Load() != 2 {
		t.Fatalf("the app saw %d Range requests, want both clients'", o.ranged.Load())
	}
	assertStoredOnly(t, h, dir, storedSize)
}

// A HEAD miss on a large body is filled with a GET whose body only the store
// reads, and the next GET is a hit. Over the cap the HEAD reads no body, and
// GETs pass through.
func TestALargeHeadMissFillsTheStoreAndOneOverTheCapPassesThrough(t *testing.T) {
	h, o, dir := newTierCache(t)
	stored := fmt.Sprintf("http://app.test/archive.zip?size=%d", storedSize)
	var c *bodyCheck
	streamed(t, "a 400 MiB HEAD fill", func() { c = serveLarge(h, "HEAD", stored, 0, nil) })
	assertLarge(t, "the HEAD miss", c, http.StatusOK, statusMiss, 0)
	if c.header.Get("Content-Length") != strconv.FormatInt(storedSize, 10) {
		t.Fatalf("the HEAD's Content-Length = %q, want the body's", c.header.Get("Content-Length"))
	}
	assertLarge(t, "the GET after it", serveLarge(h, "GET", stored, 0, nil), http.StatusOK, statusHit, storedSize)
	if o.hits.Load() != 1 {
		t.Fatalf("origin hits = %d, want the HEAD's one fill", o.hits.Load())
	}

	passed := fmt.Sprintf("http://app.test/disk-image.iso?size=%d", passedSize)
	c = serveLarge(h, "HEAD", passed, 0, nil)
	assertLarge(t, "a HEAD over the cap", c, http.StatusOK, statusDynamic, 0)
	if c.header.Get("Content-Length") != strconv.FormatInt(passedSize, 10) {
		t.Fatalf("the HEAD's Content-Length = %q, want the body's", c.header.Get("Content-Length"))
	}
	assertLarge(t, "a GET over the cap", serveLarge(h, "GET", passed, 0, nil), http.StatusOK, statusDynamic, passedSize)
	if o.hits.Load() != 3 {
		t.Fatalf("origin hits = %d, want 1 for the stored body and 2 for the one over the cap", o.hits.Load())
	}
	assertStoredOnly(t, h, dir, storedSize)
}

// Concurrent clients of a large body collapse onto its one fill; over the cap
// each is passed through, and none of them is kept.
func TestConcurrentClientsOfALargeBodyShareOneFill(t *testing.T) {
	h, o, dir := newTierCache(t)
	for _, tc := range []struct {
		size    int64
		hits    int64
		stored  []int64
		allowed map[string]bool
	}{
		{storedSize, 1, []int64{storedSize}, map[string]bool{statusMiss: true, statusHit: true}},
		{passedSize, 2, []int64{storedSize}, map[string]bool{statusDynamic: true, statusMiss: true}},
	} {
		o.hits.Store(0)
		target := fmt.Sprintf("http://app.test/shared.bin?size=%d", tc.size)
		var wg sync.WaitGroup
		results := make([]*bodyCheck, 2)
		for i := range results {
			wg.Go(func() { results[i] = serveLarge(h, "GET", target, 0, nil) })
		}
		wg.Wait()
		for i, c := range results {
			if !tc.allowed[c.header.Get(StatusHeader)] {
				t.Fatalf("client %d of the %d MiB body got %s", i, tc.size>>20, c.header.Get(StatusHeader))
			}
			assertLarge(t, fmt.Sprintf("client %d of the %d MiB body", i, tc.size>>20), c, http.StatusOK, c.header.Get(StatusHeader), tc.size)
		}
		if o.hits.Load() != tc.hits {
			t.Fatalf("%d MiB: origin hits = %d, want %d", tc.size>>20, o.hits.Load(), tc.hits)
		}
		assertStoredOnly(t, h, dir, tc.stored...)
	}
}

// stallingOrigin serves /slow* as a body of ?size= bytes, announced unless
// ?chunked: half of it, then the rest once release closes. Every other path is
// a largeOrigin's.
type stallingOrigin struct {
	largeOrigin
	release chan struct{}
	stalled atomic.Int64
}

// newStallingCache is a disk cache with cfg over a stallingOrigin, which the
// end of the test releases before its server closes, so a failure cannot
// leave a request stalled.
func newStallingCache(t *testing.T, cfg Config) (*Handler, *stallingOrigin, func(), string) {
	t.Helper()
	o := &stallingOrigin{release: make(chan struct{})}
	h, dir := newDiskCache(t, o, cfg)
	release := sync.OnceFunc(func() { close(o.release) })
	t.Cleanup(release)
	return h, o, release, dir
}

func (o *stallingOrigin) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !strings.HasPrefix(r.URL.Path, "/slow") {
		o.largeOrigin.ServeHTTP(w, r)
		return
	}
	size, _ := strconv.ParseInt(r.URL.Query().Get("size"), 10, 64)
	w.Header().Set("Cache-Control", "max-age=600")
	if !r.URL.Query().Has("chunked") {
		w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	}
	body := io.NewSectionReader(patternAt{}, 0, size)
	_, _ = io.CopyN(w, body, size/2)
	w.(http.Flusher).Flush()
	o.stalled.Add(1)
	<-o.release
	_, _ = io.Copy(w, body)
}

// eventually waits for cond, failing t when it does not hold within ten
// seconds.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); !cond(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("%s never happened", what)
		}
	}
}

// within fails t when done has not closed within ten seconds.
func within(t *testing.T, what string, done <-chan struct{}) {
	t.Helper()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s waited for room in the fill budget", what)
	}
}

// A fill that finds no room in the fill budget, announced or not and ranged or
// not, passes its response through as a MISS at once, keeps nothing, and the
// next request fills once the budget has room again.
func TestAFillWithNoRoomInTheBudgetPassesThroughWithoutWaiting(t *testing.T) {
	h, _, release, dir := newStallingCache(t, Config{MaxBytes: 64 * mib, MaxObjectBytes: mib, MaxFillBytes: mib + mib/2})
	slow := fmt.Sprintf("http://app.test/slow.bin?size=%d", mib)
	filled := make(chan *bodyCheck, 1)
	go func() { filled <- serveLarge(h, "GET", slow, 0, nil) }()
	eventually(t, "the slow fill holding its announced MiB in its file", func() bool {
		return h.fillBytes.used.Load() == mib && len(files(t, dir)) == 1
	})

	other := fmt.Sprintf("http://app.test/other.bin?size=%d", mib)
	for _, tc := range []struct {
		what, target string
		from         int64
		header       map[string]string
		code         int
		n            int64
	}{
		{"an announced fill", other, 0, nil, http.StatusOK, mib},
		{"an unannounced fill", other + "&chunked", 0, nil, http.StatusOK, mib},
		{"an announced ranged fill", other, 1000, map[string]string{"Range": "bytes=1000-1999"}, http.StatusPartialContent, 1000},
		{"an unannounced ranged fill", other + "&chunked", 1000, map[string]string{"Range": "bytes=1000-1999"}, http.StatusPartialContent, 1000},
	} {
		done := make(chan struct{})
		var c *bodyCheck
		go func() { defer close(done); c = serveLarge(h, "GET", tc.target, tc.from, tc.header) }()
		within(t, tc.what, done)
		assertLarge(t, tc.what+" over the budget", c, tc.code, statusMiss, tc.n)
		if got := files(t, dir); len(got) != 1 || h.fillBytes.used.Load() != mib {
			t.Fatalf("after %s: %s holds %v and the budget %d bytes, want only the slow fill's", tc.what, dir, got, h.fillBytes.used.Load())
		}
	}

	release()
	assertLarge(t, "the slow fill", <-filled, http.StatusOK, statusMiss, mib)
	awaitFreeBudget(t, h)
	assertLarge(t, "the next fill", serveLarge(h, "GET", other, 0, nil), http.StatusOK, statusMiss, mib)
	assertLarge(t, "its next GET", serveLarge(h, "GET", other, 0, nil), http.StatusOK, statusHit, mib)
	assertStoredOnly(t, h, dir, mib, mib)
}

// However many fills run at once, the bytes they hold on disk stay within
// the budget, and every client gets its whole body. With room for two 1 MiB
// bodies, two of eight concurrent announced fills are kept. Unannounced ones
// reserve as their bytes arrive, and each that finds no room drops out on the
// way; several can find it full at once, so how many are kept depends on the
// timing.
func TestConcurrentFillsNeverHoldMoreThanTheBudget(t *testing.T) {
	for _, chunked := range []bool{false, true} {
		t.Run(fmt.Sprintf("chunked=%v", chunked), func(t *testing.T) {
			const fills = 8
			budget := 2*mib + mib/2
			h, o, release, dir := newStallingCache(t, Config{MaxBytes: 64 * mib, MaxObjectBytes: mib, MaxFillBytes: budget, MaxFills: fills})
			results := make([]*bodyCheck, fills)
			var wg sync.WaitGroup
			for i := range results {
				target := fmt.Sprintf("http://app.test/slow-%d.bin?size=%d", i, mib)
				if chunked {
					target += "&chunked"
				}
				wg.Go(func() { results[i] = serveLarge(h, "GET", target, 0, nil) })
			}
			eventually(t, "every fill stalling halfway", func() bool { return o.stalled.Load() == fills })
			time.Sleep(50 * time.Millisecond) // the halves reach the proxy
			var held int64
			for _, name := range files(t, dir) {
				if info, err := os.Stat(filepath.Join(dir, name)); err == nil {
					held += info.Size()
				}
			}
			if used := h.fillBytes.used.Load(); held > budget || used > budget || used < held {
				t.Fatalf("the fills hold %d bytes on disk and %d of the budget, over its %d", held, used, budget)
			}
			release()
			wg.Wait()
			for i, c := range results {
				assertLarge(t, fmt.Sprintf("client %d", i), c, http.StatusOK, statusMiss, mib)
			}
			h.mu.Lock()
			kept := h.lru.Len()
			h.mu.Unlock()
			if !chunked && kept != 2 {
				t.Fatalf("%d of the announced fills were kept, want the 2 the budget has room for", kept)
			}
			sizes := make([]int64, kept)
			for i := range sizes {
				sizes[i] = mib
			}
			assertStoredOnly(t, h, dir, sizes...)
		})
	}
}

// A page a peer hands over, or that a peek reads, takes its size from the
// fill budget while it is received, and is refused when there is no room.
func TestATransferWithNoRoomInTheBudgetIsRefused(t *testing.T) {
	h, _, release, dir := newStallingCache(t, Config{MaxBytes: 64 * mib, MaxObjectBytes: mib, MaxFillBytes: mib + mib/2})
	filled := make(chan *bodyCheck, 1)
	go func() { filled <- serveLarge(h, "GET", fmt.Sprintf("http://app.test/slow.bin?size=%d", mib), 0, nil) }()
	// The fill reserves its budget before its file exists.
	eventually(t, "the slow fill holding its announced MiB and its file", func() bool {
		return h.fillBytes.used.Load() == mib && len(files(t, dir)) == 1
	})
	// 10.0.0.1 is leaving: it may push.
	h.SetPeers("10.0.0.2:80", []string{"10.0.0.1:80", "10.0.0.2:80"})
	h.SetPeers("10.0.0.2:80", []string{"10.0.0.2:80"})
	now := time.Now()
	body := bytes.Repeat([]byte("p"), int(mib))
	e := &entry{key: cacheKey(request("GET", "/pushed.css")), status: http.StatusOK, header: http.Header{}, body: body, size: mib,
		stored: now, expires: now.Add(time.Hour), retainUntil: now.Add(time.Hour), stamps: stamps{profile: ProfileAll}}
	push := func() int {
		head, _ := transferHead(e)
		r := httptest.NewRequest(http.MethodPost, "http://10.0.0.2/", transferPayload(head, e, nil))
		r.RemoteAddr = "10.0.0.1:4444"
		r.Header.Set(HopHeader, "1")
		r.Header.Set(TransferHeader, transferPush)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w.Code
	}
	if code := push(); code == http.StatusNoContent {
		t.Fatal("a push with no room in the fill budget was kept")
	}
	if got := files(t, dir); len(got) != 1 || h.fillBytes.used.Load() != mib {
		t.Fatalf("after the refused push %s holds %v and the budget %d bytes", dir, got, h.fillBytes.used.Load())
	}
	release()
	<-filled
	awaitFreeBudget(t, h)
	if code := push(); code != http.StatusNoContent {
		t.Fatalf("a push with room = %d, want 204", code)
	}
	assertStoredOnly(t, h, dir, mib, mib)
}
