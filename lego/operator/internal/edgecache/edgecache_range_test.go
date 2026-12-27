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
	"compress/gzip"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
)

func distinctPayload(n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte('A' + (i % 26))
		if i%64 == 0 {
			b[i] = byte('0' + ((i / 64) % 10))
		}
	}
	return b
}

func makeRangeHandler(t *testing.T, disk bool, upstream http.Handler, cfg Config) (*Handler, string) {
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
	if disk {
		cfg.Dir = t.TempDir()
	}
	srv := httptest.NewServer(upstream)
	t.Cleanup(srv.Close)
	u, _ := url.Parse(srv.URL)
	return mustNew(t, u, cfg), cfg.Dir
}

func TestCached200ServesSingleMulti416FallbackAndIfRange(t *testing.T) {
	payload := distinctPayload(1024)
	const etag = `"strong-v1"`
	const lm = "Tue, 17 Nov 2026 10:00:00 GMT"

	for _, mode := range []struct {
		name string
		disk bool
	}{
		{"memory", false},
		{"disk", true},
	} {
		t.Run(mode.name, func(t *testing.T) {
			clock := time.Unix(1_800_000_000, 0)
			now := func() time.Time { return clock }
			var hits atomic.Int64
			h, _ := makeRangeHandler(t, mode.disk, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				w.Header().Set("Cache-Control", "max-age=600")
				w.Header().Set("Content-Type", "video/mp4")
				// A ranged static origin answers 200 with Accept-Ranges, so the
				// stored entry carries it: 206/416 answers must still drop it.
				w.Header().Set("Accept-Ranges", "bytes")
				w.Header().Set("ETag", etag)
				w.Header().Set("Last-Modified", lm)
				_, _ = w.Write(payload)
			}), Config{Now: now})

			if w := get(h, "GET", "http://app.test/clip.mp4", nil); w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusMiss {
				t.Fatalf("warm GET = %d %s, want 200 MISS", w.Code, w.Header().Get(StatusHeader))
			}
			clock = clock.Add(15 * time.Second)

			assertSingleRanges(t, h, payload)
			assertMultiAndSpecCap(t, h, payload)
			assert416AndFallbacks(t, h, payload)
			assertIfRangeAndPreconditions(t, h, payload, etag, lm)

			if hits.Load() != 1 {
				t.Fatalf("origin hits = %d, want 1 (every Range hit served from cache)", hits.Load())
			}
		})
	}
}

func assertSingleRanges(t *testing.T, h *Handler, payload []byte) {
	t.Helper()
	for _, tc := range []struct {
		name      string
		rangeHdr  string
		wantFirst int
		wantLast  int
	}{
		{"first 10", "bytes=0-9", 0, 9},
		{"middle", "bytes=100-149", 100, 149},
		{"suffix -10", "bytes=-10", 1014, 1023},
		{"open-ended 1010-", "bytes=1010-", 1010, 1023},
		{"single byte", "bytes=0-0", 0, 0},
		{"clamp past end", "bytes=1020-99999", 1020, 1023},
	} {
		t.Run("single/"+tc.name, func(t *testing.T) {
			w := get(h, "GET", "http://app.test/clip.mp4", map[string]string{"Range": tc.rangeHdr})
			wantLen := tc.wantLast - tc.wantFirst + 1
			wantCR := fmt.Sprintf("bytes %d-%d/%d", tc.wantFirst, tc.wantLast, len(payload))
			// Render's edge sends no Accept-Ranges on a 206 (w8/363), and the
			// static server sibling drops it too: the stored 200's survives
			// only on the 200 fallback.
			if w.Code != http.StatusPartialContent ||
				w.Header().Get("Content-Range") != wantCR ||
				w.Header().Get("Content-Length") != strconv.Itoa(wantLen) ||
				w.Header().Get("Accept-Ranges") != "" ||
				w.Header().Get(StatusHeader) != statusHit ||
				w.Header().Get("Age") != "15" ||
				!bytes.Equal(w.Body.Bytes(), payload[tc.wantFirst:tc.wantLast+1]) {
				t.Fatalf("Range %q => %d CR=%q CL=%q AR=%q status=%q Age=%q len=%d, want 206 %q len=%d HIT Age=15",
					tc.rangeHdr, w.Code, w.Header().Get("Content-Range"), w.Header().Get("Content-Length"),
					w.Header().Get("Accept-Ranges"), w.Header().Get(StatusHeader), w.Header().Get("Age"), w.Body.Len(),
					wantCR, wantLen)
			}
		})
	}
}

func assertMultiAndSpecCap(t *testing.T, h *Handler, payload []byte) {
	t.Helper()
	t.Run("multi-range", func(t *testing.T) {
		w := get(h, "GET", "http://app.test/clip.mp4", map[string]string{"Range": "bytes=0-3, 10-13, -4"})
		if w.Code != http.StatusPartialContent ||
			w.Header().Get(StatusHeader) != statusHit ||
			w.Header().Get("Age") != "15" ||
			w.Header().Get("Accept-Ranges") != "" ||
			w.Header().Get("Content-Range") != "" {
			t.Fatalf("multi-range => %d status=%q Age=%q AR=%q CR=%q",
				w.Code, w.Header().Get(StatusHeader), w.Header().Get("Age"),
				w.Header().Get("Accept-Ranges"), w.Header().Get("Content-Range"))
		}
		if got := w.Header().Get("Content-Length"); got != strconv.Itoa(w.Body.Len()) {
			t.Fatalf("multipart Content-Length = %q, want %d", got, w.Body.Len())
		}
		mt, params, err := mime.ParseMediaType(w.Header().Get("Content-Type"))
		if err != nil || mt != "multipart/byteranges" || params["boundary"] == "" {
			t.Fatalf("Content-Type = %q (%v), want multipart/byteranges", w.Header().Get("Content-Type"), err)
		}
		mr := multipart.NewReader(bytes.NewReader(w.Body.Bytes()), params["boundary"])
		wantSpans := [][2]int{{0, 3}, {10, 13}, {1020, 1023}}
		for i, sp := range wantSpans {
			part, err := mr.NextPart()
			if err != nil {
				t.Fatalf("part %d: %v", i, err)
			}
			body, _ := io.ReadAll(part)
			wantCR := fmt.Sprintf("bytes %d-%d/%d", sp[0], sp[1], len(payload))
			if part.Header.Get("Content-Range") != wantCR ||
				part.Header.Get("Content-Type") != "video/mp4" ||
				!bytes.Equal(body, payload[sp[0]:sp[1]+1]) {
				t.Fatalf("part %d CR=%q CT=%q body=%q, want %q video/mp4 %q",
					i, part.Header.Get("Content-Range"), part.Header.Get("Content-Type"), body, wantCR, payload[sp[0]:sp[1]+1])
			}
		}
		if _, err := mr.NextPart(); err != io.EOF {
			t.Fatalf("expected EOF after 3 parts, got %v", err)
		}
	})

	t.Run("499-vs-500-specs", func(t *testing.T) {
		specs := make([]string, byterange.MaxEdgeRangeSpecs+1)
		for i := range specs {
			specs[i] = fmt.Sprintf("%d-%d", i, i)
		}
		ok499 := "bytes=" + strings.Join(specs[:byterange.MaxEdgeRangeSpecs], ",")
		w := get(h, "GET", "http://app.test/clip.mp4", map[string]string{"Range": ok499})
		if w.Code != http.StatusPartialContent {
			t.Fatalf("499 specs => %d, want 206", w.Code)
		}
		tooMany := "bytes=" + strings.Join(specs, ",")
		w = get(h, "GET", "http://app.test/clip.mp4", map[string]string{"Range": tooMany})
		if w.Code != http.StatusOK || w.Body.Len() != len(payload) || w.Header().Get(StatusHeader) != statusHit {
			t.Fatalf("500 specs => %d len=%d status=%q, want 200 full HIT", w.Code, w.Body.Len(), w.Header().Get(StatusHeader))
		}
	})
}

func assert416AndFallbacks(t *testing.T, h *Handler, payload []byte) {
	t.Helper()
	for _, bad := range []string{"bytes=1024-1024", "bytes=99999-", "bytes=", "bytes=-0", "bytes=9-2"} {
		t.Run("416/"+bad, func(t *testing.T) {
			w := get(h, "GET", "http://app.test/clip.mp4", map[string]string{"Range": bad})
			// The stored 200's Accept-Ranges must not leak onto the 416:
			// Render's 416 carries none, and neither does the static server's.
			if w.Code != http.StatusRequestedRangeNotSatisfiable ||
				w.Header().Get("Content-Range") != "bytes */1024" ||
				w.Header().Get("Content-Length") != "0" ||
				w.Header().Get("Accept-Ranges") != "" ||
				w.Header().Get(StatusHeader) != statusHit ||
				w.Header().Get("Age") != "15" ||
				w.Body.Len() != 0 {
				t.Fatalf("Range %q => %d CR=%q CL=%q AR=%q status=%q Age=%q len=%d, want 416 bytes */1024",
					bad, w.Code, w.Header().Get("Content-Range"), w.Header().Get("Content-Length"),
					w.Header().Get("Accept-Ranges"), w.Header().Get(StatusHeader), w.Header().Get("Age"), w.Body.Len())
			}
		})
	}
	for _, ig := range []string{"items=0-9", "bytes=0 - 9", "bytes=0-9,5-14", "bytes=20-29,0-9", "bytes=abc"} {
		t.Run("fallback200/"+ig, func(t *testing.T) {
			w := get(h, "GET", "http://app.test/clip.mp4", map[string]string{"Range": ig})
			// The ignored Range falls back to the stored 200 untouched, so the
			// origin's Accept-Ranges survives here, unlike on 206/416.
			if w.Code != http.StatusOK ||
				w.Header().Get("Content-Range") != "" ||
				w.Header().Get("Accept-Ranges") != "bytes" ||
				w.Header().Get(StatusHeader) != statusHit ||
				w.Header().Get("Age") != "15" ||
				!bytes.Equal(w.Body.Bytes(), payload) {
				t.Fatalf("Range %q => %d CR=%q AR=%q status=%q len=%d, want 200 full HIT", ig, w.Code,
					w.Header().Get("Content-Range"), w.Header().Get("Accept-Ranges"), w.Header().Get(StatusHeader), w.Body.Len())
			}
		})
	}
}

func assertIfRangeAndPreconditions(t *testing.T, h *Handler, payload []byte, etag, lm string) {
	t.Helper()
	for _, tc := range []struct {
		name     string
		ifRange  string
		wantCode int
	}{
		{"strong etag match", etag, http.StatusPartialContent},
		{"strong etag mismatch", `"other"`, http.StatusOK},
		{"weak etag rejected", "W/" + etag, http.StatusOK},
		{"exact last-modified match", lm, http.StatusPartialContent},
		{"last-modified earlier mismatch", "Tue, 17 Nov 2026 09:59:59 GMT", http.StatusOK},
		{"last-modified later mismatch", "Tue, 17 Nov 2026 10:00:01 GMT", http.StatusOK},
		{"malformed if-range", "garbage", http.StatusOK},
	} {
		t.Run("if-range/"+tc.name, func(t *testing.T) {
			w := get(h, "GET", "http://app.test/clip.mp4", map[string]string{
				"Range":    "bytes=0-9",
				"If-Range": tc.ifRange,
			})
			if w.Code != tc.wantCode || w.Header().Get(StatusHeader) != statusHit {
				t.Fatalf("If-Range %q => %d %s, want %d HIT", tc.ifRange, w.Code, w.Header().Get(StatusHeader), tc.wantCode)
			}
			if tc.wantCode == http.StatusPartialContent && !bytes.Equal(w.Body.Bytes(), payload[:10]) {
				t.Fatalf("If-Range %q got wrong slice", tc.ifRange)
			}
			if tc.wantCode == http.StatusOK && !bytes.Equal(w.Body.Bytes(), payload) {
				t.Fatalf("If-Range %q got %d bytes, want full %d", tc.ifRange, w.Body.Len(), len(payload))
			}
		})
	}

	r := httptest.NewRequest("GET", "http://app.test/clip.mp4", nil)
	r.Header.Set("Range", "bytes=0-9")
	r.Header.Add("If-Range", etag)
	r.Header.Add("If-Range", lm)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), payload) {
		t.Fatalf("multiple If-Range => %d len=%d, want 200 full", w.Code, w.Body.Len())
	}

	w = get(h, "GET", "http://app.test/clip.mp4", map[string]string{
		"Range":         "bytes=0-9",
		"If-None-Match": etag,
	})
	if w.Code != http.StatusNotModified || w.Body.Len() != 0 || w.Header().Get(StatusHeader) != statusHit {
		t.Fatalf("matching If-None-Match + Range => %d len=%d %s, want 304 HIT", w.Code, w.Body.Len(), w.Header().Get(StatusHeader))
	}

	w = get(h, "HEAD", "http://app.test/clip.mp4", map[string]string{"Range": "bytes=0-9"})
	if w.Code != http.StatusOK || w.Body.Len() != 0 ||
		w.Header().Get("Content-Length") != "1024" || w.Header().Get(StatusHeader) != statusHit {
		t.Fatalf("HEAD + Range => %d len=%d CL=%q %s, want 200 HIT empty body",
			w.Code, w.Body.Len(), w.Header().Get("Content-Length"), w.Header().Get(StatusHeader))
	}
}

func TestIfRangeRejectsWeakStoredETag(t *testing.T) {
	payload := distinctPayload(64)
	h, _ := makeRangeHandler(t, false, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("ETag", `W/"weak"`)
		_, _ = w.Write(payload)
	}), Config{})
	get(h, "GET", "http://app.test/f", nil)
	for _, ir := range []string{`"weak"`, `W/"weak"`} {
		w := get(h, "GET", "http://app.test/f", map[string]string{"Range": "bytes=0-9", "If-Range": ir})
		if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), payload) {
			t.Fatalf("stored weak ETag with If-Range %q => %d len=%d, want 200 full", ir, w.Code, w.Body.Len())
		}
	}
}

func TestRangeOnZeroByteAndNon200CachedEntries(t *testing.T) {
	t.Run("zero-byte 200", func(t *testing.T) {
		var hits atomic.Int64
		h, _ := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			w.Header().Set("Cache-Control", "max-age=600")
			w.WriteHeader(http.StatusOK)
		}), Config{})
		get(h, "GET", "http://app.test/empty", nil)
		w := get(h, "GET", "http://app.test/empty", map[string]string{"Range": "bytes=0-0"})
		if w.Code != http.StatusRequestedRangeNotSatisfiable ||
			w.Header().Get("Content-Range") != "bytes */0" ||
			w.Header().Get("Content-Length") != "0" ||
			w.Header().Get(StatusHeader) != statusHit {
			t.Fatalf("0-byte Range => %d CR=%q CL=%q %s, want 416 bytes */0 HIT",
				w.Code, w.Header().Get("Content-Range"), w.Header().Get("Content-Length"), w.Header().Get(StatusHeader))
		}
		if hits.Load() != 1 {
			t.Fatalf("origin hits = %d, want 1", hits.Load())
		}
	})

	for _, status := range []int{http.StatusMovedPermanently, http.StatusNotFound} {
		t.Run(fmt.Sprintf("status-%d", status), func(t *testing.T) {
			var hits atomic.Int64
			h, _ := makeRangeHandler(t, false, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				hits.Add(1)
				if status == http.StatusMovedPermanently {
					w.Header().Set("Location", "/new")
				}
				w.WriteHeader(status)
				_, _ = w.Write([]byte("status-body"))
			}), Config{})
			w1 := get(h, "GET", "http://app.test/r", map[string]string{"Range": "bytes=0-3"})
			w2 := get(h, "GET", "http://app.test/r", map[string]string{"Range": "bytes=0-3"})
			if w1.Code != status || w1.Body.String() != "status-body" || w1.Header().Get(StatusHeader) != statusMiss {
				t.Fatalf("first => %d %s %q, want %d MISS", w1.Code, w1.Header().Get(StatusHeader), w1.Body.String(), status)
			}
			if w2.Code != status || w2.Body.String() != "status-body" || w2.Header().Get(StatusHeader) != statusHit {
				t.Fatalf("second => %d %s %q, want %d HIT", w2.Code, w2.Header().Get(StatusHeader), w2.Body.String(), status)
			}
			if hits.Load() != 1 {
				t.Fatalf("origin hits = %d, want 1", hits.Load())
			}
		})
	}
}

func TestColdRangeMissFillsFull200OnceAndCoalescesConcurrentRanges(t *testing.T) {
	payload := distinctPayload(2048)

	for _, disk := range []bool{false, true} {
		name := "memory"
		if disk {
			name = "disk"
		}
		t.Run(name, func(t *testing.T) {
			clock := time.Unix(1_800_000_000, 0)
			now := func() time.Time { return clock }
			var hits atomic.Int64
			var sawRange atomic.Bool
			var sawIfRange atomic.Bool
			h, _ := makeRangeHandler(t, disk, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				hits.Add(1)
				if r.Header.Get("Range") != "" {
					sawRange.Store(true)
				}
				if r.Header.Get("If-Range") != "" {
					sawIfRange.Store(true)
				}
				time.Sleep(30 * time.Millisecond)
				w.Header().Set("Cache-Control", "max-age=600")
				w.Header().Set("ETag", `"clip-1"`)
				_, _ = w.Write(payload)
			}), Config{Profile: ProfileStatic, Now: now})

			// Cold Range miss on a static-profile .mp4 fills full 200 and answers leader 206 MISS.
			w1 := get(h, "GET", "http://app.test/clip.mp4", map[string]string{
				"Range":    "bytes=0-9",
				"If-Range": `"clip-1"`,
			})
			if w1.Code != http.StatusPartialContent ||
				w1.Header().Get("Content-Range") != "bytes 0-9/2048" ||
				w1.Header().Get("Content-Length") != "10" ||
				w1.Header().Get("Accept-Ranges") != "" ||
				w1.Header().Get(StatusHeader) != statusMiss ||
				w1.Header().Get("Age") != "" ||
				!bytes.Equal(w1.Body.Bytes(), payload[:10]) {
				t.Fatalf("cold Range => %d CR=%q CL=%q AR=%q status=%q Age=%q, want 206 MISS",
					w1.Code, w1.Header().Get("Content-Range"), w1.Header().Get("Content-Length"),
					w1.Header().Get("Accept-Ranges"), w1.Header().Get(StatusHeader), w1.Header().Get("Age"))
			}

			clock = clock.Add(5 * time.Second)
			w2 := get(h, "GET", "http://app.test/clip.mp4", map[string]string{"Range": "bytes=10-19"})
			if w2.Code != http.StatusPartialContent ||
				w2.Header().Get("Content-Range") != "bytes 10-19/2048" ||
				w2.Header().Get(StatusHeader) != statusHit ||
				w2.Header().Get("Age") != "5" ||
				!bytes.Equal(w2.Body.Bytes(), payload[10:20]) {
				t.Fatalf("second Range => %d CR=%q status=%q Age=%q, want 206 HIT Age=5",
					w2.Code, w2.Header().Get("Content-Range"), w2.Header().Get(StatusHeader), w2.Header().Get("Age"))
			}
			if hits.Load() != 1 || sawRange.Load() || sawIfRange.Load() {
				t.Fatalf("hits=%d sawRange=%v sawIfRange=%v, want 1 false false", hits.Load(), sawRange.Load(), sawIfRange.Load())
			}

			// 10 concurrent Range requests for different offsets on a cold URL collapse into 1 origin fetch.
			hits.Store(0)
			var wg sync.WaitGroup
			for i := range 10 {
				start := i * 50
				end := start + 24
				wg.Go(func() {
					w := get(h, "GET", "http://app.test/hot.mp4", map[string]string{
						"Range": fmt.Sprintf("bytes=%d-%d", start, end),
					})
					wantCR := fmt.Sprintf("bytes %d-%d/2048", start, end)
					if w.Code != http.StatusPartialContent ||
						w.Header().Get("Content-Range") != wantCR ||
						!bytes.Equal(w.Body.Bytes(), payload[start:end+1]) {
						t.Errorf("caller %d => %d CR=%q len=%d, want 206 %q", i, w.Code, w.Header().Get("Content-Range"), w.Body.Len(), wantCR)
					}
					if s := w.Header().Get(StatusHeader); s != statusMiss && s != statusHit {
						t.Errorf("caller %d status = %q, want MISS or HIT", i, s)
					}
				})
			}
			wg.Wait()
			if hits.Load() != 1 {
				t.Fatalf("10 concurrent cold Range requests hit origin %d times, want 1", hits.Load())
			}
		})
	}
}

func TestOversizedAndUncacheableRangeProxiesDirectlyToOrigin(t *testing.T) {
	const maxObj = 1024
	big := distinctPayload(maxObj * 8) // 8x MaxObjectBytes

	t.Run("announced oversized", func(t *testing.T) {
		var fullReqs, rangeReqs atomic.Int64
		var bytesWrittenOnFull atomic.Int64
		h, dir := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if rg := r.Header.Get("Range"); rg != "" {
				rangeReqs.Add(1)
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 0-15/%d", len(big)))
				w.Header().Set("Content-Length", "16")
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(big[:16])
				return
			}
			fullReqs.Add(1)
			w.Header().Set("Cache-Control", "max-age=600")
			w.Header().Set("Content-Length", strconv.Itoa(len(big)))
			w.WriteHeader(http.StatusOK)
			n, _ := w.Write(big)
			bytesWrittenOnFull.Add(int64(n))
		}), Config{MaxBytes: 1 << 20, MaxObjectBytes: maxObj})

		w := get(h, "GET", "http://app.test/huge.mp4", map[string]string{"Range": "bytes=0-15"})
		if w.Code != http.StatusPartialContent ||
			w.Header().Get("Content-Range") != fmt.Sprintf("bytes 0-15/%d", len(big)) ||
			w.Header().Get(StatusHeader) != statusDynamic ||
			!bytes.Equal(w.Body.Bytes(), big[:16]) {
			t.Fatalf("oversized Range => %d CR=%q status=%q len=%d, want 206 DYNAMIC 16 bytes",
				w.Code, w.Header().Get("Content-Range"), w.Header().Get(StatusHeader), w.Body.Len())
		}
		if fullReqs.Load() != 1 || rangeReqs.Load() != 1 {
			t.Fatalf("fullReqs=%d rangeReqs=%d, want 1 and 1", fullReqs.Load(), rangeReqs.Load())
		}
		if got := files(t, dir); len(got) != 0 {
			t.Fatalf("disk dir holds %v after oversized Range, want empty", got)
		}
	})

	t.Run("unannounced chunked oversized", func(t *testing.T) {
		var rangeReqs atomic.Int64
		h, dir := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Range") != "" {
				rangeReqs.Add(1)
				w.Header().Set("Content-Range", fmt.Sprintf("bytes 10-19/%d", len(big)))
				w.Header().Set("Content-Length", "10")
				w.WriteHeader(http.StatusPartialContent)
				_, _ = w.Write(big[10:20])
				return
			}
			w.Header().Set("Cache-Control", "max-age=600")
			for chunk := range slices.Chunk(big, 512) {
				if _, err := w.Write(chunk); err != nil {
					return
				}
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
			}
		}), Config{MaxBytes: 1 << 20, MaxObjectBytes: maxObj})

		w := get(h, "GET", "http://app.test/chunked.mp4", map[string]string{"Range": "bytes=10-19"})
		if w.Code != http.StatusPartialContent ||
			w.Header().Get(StatusHeader) != statusDynamic ||
			!bytes.Equal(w.Body.Bytes(), big[10:20]) {
			t.Fatalf("chunked oversized Range => %d status=%q len=%d, want 206 DYNAMIC 10 bytes",
				w.Code, w.Header().Get(StatusHeader), w.Body.Len())
		}
		if rangeReqs.Load() != 1 {
			t.Fatalf("rangeReqs = %d, want 1", rangeReqs.Load())
		}
		if got := files(t, dir); len(got) != 0 {
			t.Fatalf("disk dir holds %v after chunked oversized Range, want empty", got)
		}
	})

	for name, optOut := range map[string]http.Header{
		"no-store":   {"Cache-Control": {"no-store"}},
		"Set-Cookie": {"Set-Cookie": {"sid=1"}},
	} {
		t.Run("uncacheable/"+name, func(t *testing.T) {
			var rangeReqs atomic.Int64
			h, dir := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, vs := range optOut {
					w.Header()[k] = slices.Clone(vs)
				}
				if r.Header.Get("Range") != "" {
					rangeReqs.Add(1)
					w.Header().Set("Content-Range", "bytes 0-7/100")
					w.Header().Set("Content-Length", "8")
					w.WriteHeader(http.StatusPartialContent)
					_, _ = w.Write(big[:8])
					return
				}
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write(big[:100])
			}), Config{MaxBytes: 1 << 20, MaxObjectBytes: maxObj})

			w := get(h, "GET", "http://app.test/private.bin", map[string]string{"Range": "bytes=0-7"})
			if w.Code != http.StatusPartialContent ||
				w.Header().Get(StatusHeader) != statusBypass ||
				!bytes.Equal(w.Body.Bytes(), big[:8]) {
				t.Fatalf("uncacheable %s Range => %d status=%q len=%d, want 206 BYPASS 8 bytes",
					name, w.Code, w.Header().Get(StatusHeader), w.Body.Len())
			}
			if rangeReqs.Load() != 1 {
				t.Fatalf("rangeReqs = %d, want 1", rangeReqs.Load())
			}
			if got := files(t, dir); len(got) != 0 {
				t.Fatalf("disk dir holds %v, want empty", got)
			}
		})
	}
}

func TestUpstream206IsNeverStoredAsFull200(t *testing.T) {
	var hits atomic.Int64
	h, _ := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=600")
		if n == 1 {
			// Quirky upstream answers 206 even to a plain GET.
			w.Header().Set("Content-Range", "bytes 0-3/10")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write([]byte("0123"))
			return
		}
		_, _ = w.Write([]byte("0123456789"))
	}), Config{})

	w1 := get(h, "GET", "http://app.test/partial", nil)
	if w1.Code != http.StatusPartialContent || w1.Body.String() != "0123" || w1.Header().Get(StatusHeader) == statusHit {
		t.Fatalf("first GET => %d %s %q, want unstored 206", w1.Code, w1.Header().Get(StatusHeader), w1.Body.String())
	}
	w2 := get(h, "GET", "http://app.test/partial", nil)
	if w2.Code != http.StatusOK || w2.Body.String() != "0123456789" || w2.Header().Get(StatusHeader) != statusMiss {
		t.Fatalf("second GET => %d %s %q, want fresh 200 MISS (206 must never poison full key)",
			w2.Code, w2.Header().Get(StatusHeader), w2.Body.String())
	}
	w3 := get(h, "GET", "http://app.test/partial", map[string]string{"Range": "bytes=4-7"})
	if w3.Code != http.StatusPartialContent || w3.Body.String() != "4567" || w3.Header().Get(StatusHeader) != statusHit {
		t.Fatalf("Range after 200 stored => %d %s %q, want 206 HIT 4567",
			w3.Code, w3.Header().Get(StatusHeader), w3.Body.String())
	}
}

func TestRangeOnGzipEncodedEntryPreservesRepresentationOffsets(t *testing.T) {
	plain := []byte(strings.Repeat("edgecache range compression test payload\n", 40))
	var gzBuf bytes.Buffer
	gw := gzip.NewWriter(&gzBuf)
	if _, err := gw.Write(plain); err != nil {
		t.Fatal(err)
	}
	if err := gw.Close(); err != nil {
		t.Fatal(err)
	}
	gzBytes := gzBuf.Bytes()

	var hits atomic.Int64
	h, _ := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("Content-Type", "text/plain")
		w.Header().Set("Vary", "Accept-Encoding")
		if strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			w.Header().Set("Content-Encoding", "gzip")
			_, _ = w.Write(gzBytes)
			return
		}
		_, _ = w.Write(plain)
	}), Config{})

	// Warm gzip variant.
	wFull := get(h, "GET", "http://app.test/doc.txt", map[string]string{"Accept-Encoding": "gzip"})
	if wFull.Code != http.StatusOK || wFull.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("warm gzip => %d CE=%q", wFull.Code, wFull.Header().Get("Content-Encoding"))
	}

	// Slice gzip representation into two halves and reassemble + decompress.
	mid := len(gzBytes) / 2
	p1 := get(h, "GET", "http://app.test/doc.txt", map[string]string{
		"Accept-Encoding": "gzip",
		"Range":           fmt.Sprintf("bytes=0-%d", mid-1),
	})
	p2 := get(h, "GET", "http://app.test/doc.txt", map[string]string{
		"Accept-Encoding": "gzip",
		"Range":           fmt.Sprintf("bytes=%d-", mid),
	})
	if p1.Code != http.StatusPartialContent || p1.Header().Get("Content-Encoding") != "gzip" ||
		p1.Header().Get(StatusHeader) != statusHit ||
		p1.Header().Get("Content-Range") != fmt.Sprintf("bytes 0-%d/%d", mid-1, len(gzBytes)) {
		t.Fatalf("p1 => %d CE=%q CR=%q %s", p1.Code, p1.Header().Get("Content-Encoding"), p1.Header().Get("Content-Range"), p1.Header().Get(StatusHeader))
	}
	if p2.Code != http.StatusPartialContent || p2.Header().Get("Content-Encoding") != "gzip" ||
		p2.Header().Get(StatusHeader) != statusHit ||
		p2.Header().Get("Content-Range") != fmt.Sprintf("bytes %d-%d/%d", mid, len(gzBytes)-1, len(gzBytes)) {
		t.Fatalf("p2 => %d CE=%q CR=%q %s", p2.Code, p2.Header().Get("Content-Encoding"), p2.Header().Get("Content-Range"), p2.Header().Get(StatusHeader))
	}
	combined := append(slices.Clone(p1.Body.Bytes()), p2.Body.Bytes()...)
	gr, err := gzip.NewReader(bytes.NewReader(combined))
	if err != nil {
		t.Fatalf("gunzip reassembled slices: %v", err)
	}
	gotPlain, err := io.ReadAll(gr)
	_ = gr.Close()
	if err != nil || !bytes.Equal(gotPlain, plain) {
		t.Fatalf("reassembled gzip decoded to %d bytes (err=%v), want %d plaintext bytes", len(gotPlain), err, len(plain))
	}

	// 416 on gzip entry omits Content-Encoding.
	w416 := get(h, "GET", "http://app.test/doc.txt", map[string]string{
		"Accept-Encoding": "gzip",
		"Range":           fmt.Sprintf("bytes=%d-", len(gzBytes)+10),
	})
	if w416.Code != http.StatusRequestedRangeNotSatisfiable ||
		w416.Header().Get("Content-Encoding") != "" ||
		w416.Header().Get("Content-Range") != fmt.Sprintf("bytes */%d", len(gzBytes)) {
		t.Fatalf("416 on gzip => %d CE=%q CR=%q", w416.Code, w416.Header().Get("Content-Encoding"), w416.Header().Get("Content-Range"))
	}

	// Identity client must NOT slice the gzip blob: it fetches and slices plaintext.
	id := get(h, "GET", "http://app.test/doc.txt", map[string]string{
		"Accept-Encoding": "identity",
		"Range":           "bytes=0-19",
	})
	if id.Code != http.StatusPartialContent ||
		id.Header().Get("Content-Encoding") != "" ||
		id.Header().Get("Content-Range") != fmt.Sprintf("bytes 0-19/%d", len(plain)) ||
		!bytes.Equal(id.Body.Bytes(), plain[:20]) {
		t.Fatalf("identity Range => %d CE=%q CR=%q body=%q, want plaintext slice",
			id.Code, id.Header().Get("Content-Encoding"), id.Header().Get("Content-Range"), id.Body.String())
	}
	if hits.Load() != 2 {
		t.Fatalf("origin hits = %d, want 2 (gzip + identity)", hits.Load())
	}
}

func TestRangeWithRevalidationSWRAndSIE(t *testing.T) {
	payload := distinctPayload(128)
	clock := time.Unix(1_800_000_000, 0)
	now := func() time.Time { return clock }

	var mode atomic.Int32 // 0=200, 1=304, 2=503
	var sawRange atomic.Bool
	h, _ := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "" {
			sawRange.Store(true)
		}
		switch mode.Load() {
		case 1:
			if r.Header.Get("If-None-Match") == `"rev-1"` {
				w.Header().Set("Cache-Control", "max-age=60, stale-while-revalidate=30, stale-if-error=120")
				w.Header().Set("ETag", `"rev-1"`)
				w.WriteHeader(http.StatusNotModified)
				return
			}
		case 2:
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Cache-Control", "max-age=60, stale-while-revalidate=30, stale-if-error=120")
		w.Header().Set("ETag", `"rev-1"`)
		_, _ = w.Write(payload)
	}), Config{Now: now})

	// Warm.
	get(h, "GET", "http://app.test/r.bin", nil)

	// Expire past SWR (into validator grace + SIE window), origin answers 304 -> REVALIDATED 206.
	clock = clock.Add(95 * time.Second)
	mode.Store(1)
	w := get(h, "GET", "http://app.test/r.bin", map[string]string{"Range": "bytes=0-9"})
	if w.Code != http.StatusPartialContent ||
		w.Header().Get(StatusHeader) != statusRevalidated ||
		w.Header().Get("Content-Range") != "bytes 0-9/128" ||
		!bytes.Equal(w.Body.Bytes(), payload[:10]) {
		t.Fatalf("revalidated Range => %d %s CR=%q, want 206 REVALIDATED",
			w.Code, w.Header().Get(StatusHeader), w.Header().Get("Content-Range"))
	}

	// Advance into SWR window -> UPDATING 206 immediately, background refresh strips Range.
	clock = clock.Add(70 * time.Second)
	w = get(h, "GET", "http://app.test/r.bin", map[string]string{"Range": "bytes=10-19"})
	h.waitBackground()
	if w.Code != http.StatusPartialContent ||
		w.Header().Get(StatusHeader) != statusUpdating ||
		!bytes.Equal(w.Body.Bytes(), payload[10:20]) {
		t.Fatalf("SWR Range => %d %s, want 206 UPDATING", w.Code, w.Header().Get(StatusHeader))
	}

	// Advance past SWR into SIE window, origin returns 503 -> STALE 206.
	clock = clock.Add(95 * time.Second)
	mode.Store(2)
	w = get(h, "GET", "http://app.test/r.bin", map[string]string{"Range": "bytes=20-29"})
	if w.Code != http.StatusPartialContent ||
		w.Header().Get(StatusHeader) != statusStale ||
		!bytes.Equal(w.Body.Bytes(), payload[20:30]) {
		t.Fatalf("SIE Range => %d %s, want 206 STALE", w.Code, w.Header().Get(StatusHeader))
	}
	if sawRange.Load() {
		t.Fatal("origin revalidation/background refresh must not receive client Range header")
	}
}

func TestDiskModeConcurrentRangeSlicesUnderPurge(t *testing.T) {
	payload := distinctPayload(32 << 10)
	h, dir := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "max-age=600")
		http.ServeContent(w, r, "big.mp4", time.Time{}, bytes.NewReader(payload))
	}), Config{MaxBytes: 1 << 20, MaxObjectBytes: 64 << 10})

	get(h, "GET", "http://app.test/big.mp4", nil)

	var wg sync.WaitGroup
	for i := range 20 {
		start := i * 1000
		end := start + 499
		wg.Go(func() {
			for range 5 {
				w := get(h, "GET", "http://app.test/big.mp4", map[string]string{
					"Range": fmt.Sprintf("bytes=%d-%d", start, end),
				})
				if w.Code != http.StatusPartialContent || !bytes.Equal(w.Body.Bytes(), payload[start:end+1]) {
					t.Errorf("concurrent range %d-%d => %d len=%d", start, end, w.Code, w.Body.Len())
				}
			}
		})
	}
	wg.Go(func() {
		for range 5 {
			time.Sleep(time.Millisecond)
			h.Purge()
		}
	})
	wg.Wait()

	// A range client has its slice before the live fill it reads from ends,
	// so a fill can outlast the final Purge; it removes its file when it ends
	// and finds the purge.
	h.Purge()
	eventually(t, "an empty disk dir after the final Purge", func() bool {
		return len(files(t, dir)) == 0
	})
}

func TestRangeWhenFillSlotsSaturatedProxiesDirectly(t *testing.T) {
	payload := distinctPayload(256)
	started := make(chan struct{})
	release := make(chan struct{})
	h, _ := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/slow" {
			close(started)
			<-release
			w.Header().Set("Cache-Control", "max-age=600")
			_, _ = w.Write(payload)
			return
		}
		w.Header().Set("Cache-Control", "max-age=600")
		http.ServeContent(w, r, "other.mp4", time.Time{}, bytes.NewReader(payload))
	}), Config{MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, MaxFills: 1})

	done := make(chan struct{})
	go func() {
		defer close(done)
		get(h, "GET", "http://app.test/slow", nil)
	}()
	<-started

	// Fill slot is occupied by /slow; Range on /other.mp4 proxies directly with Range intact.
	w := get(h, "GET", "http://app.test/other.mp4", map[string]string{"Range": "bytes=10-25"})
	close(release)
	<-done

	if w.Code != http.StatusPartialContent ||
		w.Header().Get("Content-Range") != "bytes 10-25/256" ||
		w.Header().Get(StatusHeader) != statusMiss ||
		!bytes.Equal(w.Body.Bytes(), payload[10:26]) {
		t.Fatalf("saturated Range => %d %s CR=%q len=%d, want 206 MISS 16 bytes",
			w.Code, w.Header().Get(StatusHeader), w.Header().Get("Content-Range"), w.Body.Len())
	}
}

func TestPeerTierCachesAndServesRangeAcrossReplicas(t *testing.T) {
	payload := distinctPayload(4096)
	var hits atomic.Int64
	var sawRange atomic.Bool
	app := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("Range") != "" {
			sawRange.Store(true)
		}
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write(payload)
	})
	a, b := newTierWithConfig(t, app, func() Config {
		return Config{
			Profile:        ProfileAll,
			MaxBytes:       1 << 20,
			MaxObjectBytes: 1 << 16,
			Dir:            t.TempDir(),
		}
	})
	path := ownedBy(t, b, a, ".mp4")

	// Fill via non-owner replica A with Range: bytes=0-9.
	resp1, body1 := a.do(t, path, map[string]string{"Range": "bytes=0-9"})
	if resp1.StatusCode != http.StatusPartialContent ||
		resp1.Header.Get(StatusHeader) != statusMiss ||
		resp1.Header.Get("Content-Range") != "bytes 0-9/4096" ||
		resp1.Header.Get("Accept-Ranges") != "" ||
		body1 != string(payload[:10]) {
		t.Fatalf("replica A cold Range => %d %s CR=%q len=%d, want 206 MISS",
			resp1.StatusCode, resp1.Header.Get(StatusHeader), resp1.Header.Get("Content-Range"), len(body1))
	}
	if owned := ownerStored(b.h, 1); owned != 1 || storedCount(a.h) != 0 {
		t.Fatalf("stored %d on owner b, %d on forwarder a; want 1 and 0", owned, storedCount(a.h))
	}

	// Hit from owner replica B with a different byte offset.
	resp2, body2 := b.do(t, path, map[string]string{"Range": "bytes=10-19"})
	if resp2.StatusCode != http.StatusPartialContent ||
		resp2.Header.Get(StatusHeader) != statusHit ||
		resp2.Header.Get("Content-Range") != "bytes 10-19/4096" ||
		len(resp2.Header.Values("Age")) != 1 ||
		body2 != string(payload[10:20]) {
		t.Fatalf("replica B Range hit => %d %s CR=%q Age=%v, want 206 HIT",
			resp2.StatusCode, resp2.Header.Get(StatusHeader), resp2.Header.Get("Content-Range"), resp2.Header.Values("Age"))
	}

	// Multi-range hit via forwarder replica A.
	resp3, body3 := a.do(t, path, map[string]string{"Range": "bytes=0-3, 100-103"})
	mt, params, err := mime.ParseMediaType(resp3.Header.Get("Content-Type"))
	if resp3.StatusCode != http.StatusPartialContent || resp3.Header.Get(StatusHeader) != statusHit || err != nil || mt != "multipart/byteranges" {
		t.Fatalf("replica A multi-range => %d %s CT=%q (%v)", resp3.StatusCode, resp3.Header.Get(StatusHeader), resp3.Header.Get("Content-Type"), err)
	}
	mr := multipart.NewReader(strings.NewReader(body3), params["boundary"])
	for i, sp := range [][2]int{{0, 3}, {100, 103}} {
		part, err := mr.NextPart()
		if err != nil {
			t.Fatalf("peer multipart part %d: %v", i, err)
		}
		got, _ := io.ReadAll(part)
		if !bytes.Equal(got, payload[sp[0]:sp[1]+1]) {
			t.Fatalf("peer multipart part %d mismatch", i)
		}
	}

	if hits.Load() != 1 || sawRange.Load() {
		t.Fatalf("origin hits=%d sawRange=%v, want 1 false", hits.Load(), sawRange.Load())
	}
}

func TestRangeHitsUnencodedVariantWithoutDoubleEncoding(t *testing.T) {
	payload := distinctPayload(512)
	var hits atomic.Int64
	h, _ := makeRangeHandler(t, true, http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		w.Header().Set("Cache-Control", "max-age=600")
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write(payload)
	}), Config{})

	// Bare HEAD fills the identity key with an unencoded 200.
	if w := get(h, "HEAD", "http://app.test/notes.txt", nil); w.Code != http.StatusOK || w.Header().Get(StatusHeader) != statusMiss {
		t.Fatalf("HEAD => %d %s", w.Code, w.Header().Get(StatusHeader))
	}

	// Client with Accept-Encoding: gzip + Range hits the unencoded variant,
	// receiving exact identity 206 bytes with no Content-Encoding (Traefik's
	// gzip middleware passes 206 through untouched).
	w := get(h, "GET", "http://app.test/notes.txt", map[string]string{
		"Accept-Encoding": "gzip",
		"Range":           "bytes=100-149",
	})
	if w.Code != http.StatusPartialContent ||
		w.Header().Get(StatusHeader) != statusHit ||
		w.Header().Get("Content-Encoding") != "" ||
		w.Header().Get("Content-Range") != "bytes 100-149/512" ||
		!bytes.Equal(w.Body.Bytes(), payload[100:150]) {
		t.Fatalf("gzip+Range on unencoded variant => %d %s CE=%q CR=%q len=%d, want 206 HIT identity slice",
			w.Code, w.Header().Get(StatusHeader), w.Header().Get("Content-Encoding"), w.Header().Get("Content-Range"), w.Body.Len())
	}
	if hits.Load() != 1 {
		t.Fatalf("origin hits = %d, want 1", hits.Load())
	}
}
