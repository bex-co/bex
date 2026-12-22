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
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

// siteUse is what site's entries are charged, zero when it has none.
func (c *cache) siteUse(site string) siteCache {
	c.mu.Lock()
	defer c.mu.Unlock()
	if s := c.sites[site]; s != nil {
		return *s
	}
	return siteCache{}
}

// newDiskHandler is newTestHandler with its bodies filed under a fresh
// directory, within diskBytes.
func newDiskHandler(t *testing.T, site Site, objs map[string]Object, diskBytes int64) (*Handler, *fakeOrigin, string) {
	t.Helper()
	h, origin := newTestHandler(t, site, objs)
	dir := t.TempDir()
	if err := h.UseDiskCache(dir, diskBytes, 4<<20); err != nil {
		t.Fatal(err)
	}
	return h, origin, dir
}

// cacheFiles lists the files under dir.
func cacheFiles(t *testing.T, dir string) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			files = append(files, path)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// openFilesUnder counts this process's open descriptors on files under dir.
func openFilesUnder(t *testing.T, dir string) int {
	t.Helper()
	fds, err := os.ReadDir("/proc/self/fd")
	if err != nil {
		t.Skip("no /proc/self/fd to count descriptors")
	}
	n := 0
	for _, fd := range fds {
		if target, err := os.Readlink(filepath.Join("/proc/self/fd", fd.Name())); err == nil && strings.HasPrefix(target, dir) {
			n++
		}
	}
	return n
}

// The disk cache answers every request as the in-memory cache does: the same
// status, headers and bytes, on a miss and on the hit after it, in every
// coding, for a range, HEAD and a revalidation, a 404 page and a file past
// the encode bound that serves its stored variants.
func TestADiskCacheAnswersAsTheMemoryCache(t *testing.T) {
	big := compressibleFile(maxBrotliBytes + 1<<20)
	stored, err := precompress(big)
	if err != nil {
		t.Fatal(err)
	}
	objs := map[string]Object{
		key("index.html"):    {Body: repeated("<p>hello</p>\n"), ContentType: "text/html", LastModified: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)},
		key("app.js"):        {Body: repeated("console.log(1);\n"), ContentType: "text/javascript"},
		key("tiny.css"):      {Body: []byte("a{}"), ContentType: "text/css"},
		key("logo.png"):      {Body: bytes.Repeat([]byte{0x89, 'P', 'N', 'G'}, 600), ContentType: "image/png"},
		key("favicon.ico"):   {Body: repeated("icon"), ContentType: "image/x-icon"},
		key("empty.txt"):     {Body: []byte{}, ContentType: "text/plain"},
		key("404.html"):      {Body: []byte("<h1>gone</h1>"), ContentType: "text/html"},
		key("data/big.json"): {Body: big, ContentType: "application/json"},
	}
	for coding, body := range stored.variants {
		objs[Site{AppID: appID, Revision: rev}.variantKeyFor(coding, "/data/big.json")] = Object{Body: body, ContentType: "binary/octet-stream"}
	}
	site := Site{NoSPAFallback: true}
	memory, _ := newTestHandler(t, site, objs)
	memory.cache = newCache(256 << 20)
	disk, _, dir := newDiskHandler(t, site, objs, 256<<20)

	paths := []string{"/", "/app.js", "/tiny.css", "/logo.png", "/favicon.ico", "/empty.txt", "/data/big.json", "/nope.css"}
	headers := []http.Header{
		{},
		{"Accept-Encoding": {"br"}},
		{"Accept-Encoding": {"gzip"}},
		{"Range": {"bytes=2-9"}},
		{"Range": {"bytes=-5"}},
		{"Accept-Encoding": {"br"}, "Range": {"bytes=0-3"}},
		{"Accept-Encoding": {"gzip"}, noAcceptEncodingHeader: {"1"}},
		{"If-None-Match": {"*"}},
	}
	answer := func(h *Handler, method, path string, header http.Header) string {
		rec := doWith(h, method, path, header)
		res := rec.Result()
		res.Header.Del("Date")
		return fmt.Sprintf("%d %v %q", rec.Code, res.Header, rec.Body.Bytes())
	}
	for _, path := range paths {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			for _, header := range headers {
				for _, pass := range []string{"miss", "hit"} {
					want, got := answer(memory, method, path, header), answer(disk, method, path, header)
					if got != want {
						t.Errorf("%s %s %v (%s) from disk:\n%.400s\nfrom memory:\n%.400s", method, path, header, pass, got, want)
					}
				}
			}
		}
	}
	if files := cacheFiles(t, dir); len(files) == 0 || len(files) != disk.cache.files {
		t.Fatalf("%d files under the cache directory for %d filed entries, want them equal and some", len(files), disk.cache.files)
	}
	// Every body is a file: the in-memory budget holds the index alone.
	if disk.cache.used > int64(len(disk.cache.entries))*(entryOverhead+fileEntryOverhead+256) {
		t.Fatalf("the index charges %d bytes for %d entries, more than their metadata", disk.cache.used, len(disk.cache.entries))
	}
	if n := openFilesUnder(t, dir); n != 0 {
		t.Fatalf("%d cache files left open after the responses", n)
	}
}

// Only bodies are filed, each in one of the shard directories: a confirmed
// miss stays in memory, so a flood of unique missing paths creates no file,
// and a file past maxOriginObjectBytes keeps streaming from the store.
func TestADiskCacheFilesBodiesOnly(t *testing.T) {
	stream := &fakeStream{data: bytes.Repeat([]byte("v"), maxOriginObjectBytes+1)}
	h, origin, dir := newDiskHandler(t, Site{NoSPAFallback: true}, map[string]Object{
		key("app.js"):    {Body: repeated("let a = 1;\n"), ContentType: "text/javascript"},
		key("movie.mp4"): stream.object("video/mp4", `"store-tag"`),
	}, 64<<20)
	for i := range 1000 {
		if rec := do(h, http.MethodGet, fmt.Sprintf("/missing-%d.css", i)); rec.Code != http.StatusNotFound {
			t.Fatalf("GET a missing path = %d, want 404", rec.Code)
		}
	}
	if files := cacheFiles(t, dir); len(files) != 0 {
		t.Fatalf("1000 missing paths created %d files, want none", len(files))
	}
	if h.cache.negatives == 0 || h.cache.siteUse(appID).negUsed > h.cache.negativeBudget {
		t.Fatalf("negative entries %d charging %d, want some within the %d share", h.cache.negatives, h.cache.siteUse(appID).negUsed, h.cache.negativeBudget)
	}
	gets := origin.gets[key("missing-7.css")]
	do(h, http.MethodGet, "/missing-7.css")
	if origin.gets[key("missing-7.css")] != gets {
		t.Fatal("a cached miss asked the store again")
	}

	for range 2 {
		if rec := do(h, http.MethodGet, "/movie.mp4"); rec.Code != http.StatusOK || rec.Body.Len() != len(stream.data) {
			t.Fatalf("GET /movie.mp4 = %d with %d bytes", rec.Code, rec.Body.Len())
		}
	}
	if files := cacheFiles(t, dir); len(files) != 0 {
		t.Fatalf("a streamed file was filed: %v", files)
	}

	assertBrotli(t, "first", doWith(h, http.MethodGet, "/app.js", brHeader("br")), repeated("let a = 1;\n"))
	files := cacheFiles(t, dir)
	if len(files) != 2 {
		t.Fatalf("app.js and its br variant are %d files, want 2", len(files))
	}
	for _, f := range files {
		rel, _ := filepath.Rel(dir, f)
		if shard, _, ok := strings.Cut(rel, string(filepath.Separator)); !ok || len(shard) != 2 || strings.Contains(rel[3:], string(filepath.Separator)) {
			t.Errorf("file %s is not in a two-hex-digit shard directory", rel)
		}
	}
}

// A file is charged by the 4 KiB blocks it occupies, and the least recently
// used files make room for a new one.
func TestADiskCacheChargesWholeBlocks(t *testing.T) {
	c, err := newDiskCache(t.TempDir(), 16*fileBlock, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 20 {
		c.put("site", fmt.Sprintf("k%02d", i), Object{Body: []byte("x")})
	}
	if c.files != 16 || c.diskUsed != 16*fileBlock {
		t.Fatalf("20 one-byte files kept %d files charging %d bytes, want 16 whole blocks", c.files, c.diskUsed)
	}
	for i := range 20 {
		if _, ok := c.entries[fmt.Sprintf("k%02d", i)]; ok != (i >= 4) {
			t.Errorf("k%02d cached = %t, want only the 16 most recent", i, ok)
		}
	}
	if got := fileCharge(fileBlock + 1); got != 2*fileBlock {
		t.Errorf("a file one byte past a block charges %d, want two blocks", got)
	}
	if got := fileCharge(0); got != fileBlock {
		t.Errorf("an empty file charges %d, want one block", got)
	}
}

// Eviction is least recently used, in memory and on disk, and a site at its
// share evicts its own entries, never another site's.
func TestEvictionIsLeastRecentlyUsed(t *testing.T) {
	body := make([]byte, 1000)
	charge := entryCharge("a", Object{Body: body})
	for _, mode := range []string{"memory", "disk"} {
		t.Run(mode, func(t *testing.T) {
			c := newCache(3 * charge)
			if mode == "disk" {
				var err error
				if c, err = newDiskCache(t.TempDir(), 3*fileBlock, 1<<20); err != nil {
					t.Fatal(err)
				}
			}
			// Three sites, none past its share: the cache's own budget
			// evicts.
			for _, kv := range [][2]string{{"a", "s1"}, {"b", "s2"}, {"c", "s1"}} {
				c.put(kv[1], kv[0], Object{Body: body})
			}
			if obj, ok := c.get("a"); !ok {
				t.Fatal("a was not cached")
			} else if obj.file != nil {
				_ = obj.file.Close()
			}
			c.put("s3", "d", Object{Body: body})
			for k, want := range map[string]bool{"a": true, "b": false, "c": true, "d": true} {
				if c.has(k) != want {
					t.Errorf("%s cached = %t, want %t (b is the least recently used)", k, !want, want)
				}
			}
		})
	}

	c := newCache(128 << 20)
	c.perSiteBudget = 3 * charge
	c.put("other", "o", Object{Body: body}) // the oldest entry of all
	for _, k := range []string{"a", "b", "c", "d"} {
		c.put("site", k, Object{Body: body})
	}
	if !c.has("o") || c.has("a") || !c.has("d") {
		t.Fatalf("a site past its share evicted o=%t a=%t d=%t, want only its own least recent", !c.has("o"), !c.has("a"), !c.has("d"))
	}
}

// An entry evicted while a response reads its file keeps serving that
// response: the file stays, charged, until the response closes it, and is
// removed then.
func TestAnEvictedFileServesTheResponseReadingIt(t *testing.T) {
	dir := t.TempDir()
	c, err := newDiskCache(dir, 2*fileBlock, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	body := bytes.Repeat([]byte("abc"), 1000)
	c.put("site", "a", Object{Body: body})
	obj, ok := c.get("a")
	if !ok || obj.file == nil {
		t.Fatal("a was not filed")
	}
	// a's block stays charged while it is read, so c's room comes from b.
	c.put("site", "b", Object{Body: body})
	c.put("site", "c", Object{Body: body})
	if c.has("a") || c.has("b") || !c.has("c") || c.diskUsed != 2*fileBlock {
		t.Fatalf("a=%t b=%t c=%t cached charging %d, want only c, beside a's block still read", c.has("a"), c.has("b"), c.has("c"), c.diskUsed)
	}
	got, err := io.ReadAll(obj.reader())
	if err != nil || !bytes.Equal(got, body) {
		t.Fatalf("reading an evicted file = %d bytes, %v; want its %d bytes", len(got), err, len(body))
	}
	name := obj.file.Name()
	_ = obj.file.Close()
	if _, err := os.Stat(name); !errors.Is(err, fs.ErrNotExist) || c.diskUsed != fileBlock {
		t.Fatalf("a's file once its reader closed it: %v, disk charged %d; want it removed and its block free", err, c.diskUsed)
	}
	c.put("site", "d", Object{Body: body})
	if !c.has("c") || !c.has("d") {
		t.Fatal("the block a's reader freed was not reused")
	}
}

// Requests racing an eviction that keeps removing their files all get their
// bytes, no file is left open, and every file left is one the index names.
func TestConcurrentReadsSurviveEvictions(t *testing.T) {
	origin := newFakeOrigin(map[string]Object{})
	bodies := map[string][]byte{}
	for i := range 64 {
		body := bytes.Repeat([]byte{byte('a' + i%26)}, 3000+i)
		bodies[fmt.Sprintf("/f%d.png", i)] = body
		origin.objs[key(fmt.Sprintf("f%d.png", i))] = Object{Body: body, ContentType: "image/png"}
	}
	h := New(staticResolver{host: testHost, site: Site{AppID: appID, Revision: rev}}, origin, 1<<20)
	dir := t.TempDir()
	if err := h.UseDiskCache(dir, 8*fileBlock, 1<<20); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make(chan error, 16)
	for g := range 16 {
		wg.Go(func() {
			r := rand.New(rand.NewPCG(uint64(g), 1))
			for range 200 {
				path := fmt.Sprintf("/f%d.png", r.IntN(64))
				req := httptest.NewRequest(http.MethodGet, "http://"+testHost+path, nil)
				req.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", g) // its own client cap
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, req)
				if rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), bodies[path]) {
					errs <- fmt.Errorf("GET %s = %d with %d bytes, want its %d", path, rec.Code, rec.Body.Len(), len(bodies[path]))
					return
				}
			}
		})
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Error(err)
	}
	if n := openFilesUnder(t, dir); n != 0 {
		t.Errorf("%d cache files left open", n)
	}
	if files := cacheFiles(t, dir); len(files) != h.cache.files || h.cache.diskUsed > h.cache.diskBudget {
		t.Errorf("%d files under the directory for %d filed entries charging %d of %d", len(files), h.cache.files, h.cache.diskUsed, h.cache.diskBudget)
	}
}

// A disk cache starts empty: what a previous run left has no index to name it.
func TestADiskCacheStartsFromAnEmptyDirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "ab", "old"), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"stale", filepath.Join("ab", "1f"), filepath.Join("ab", "old", "x")} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("left over"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := newDiskCache(dir, 1<<20, 1<<20); err != nil {
		t.Fatal(err)
	}
	if files := cacheFiles(t, dir); len(files) != 0 {
		t.Fatalf("files left from a previous run: %v", files)
	}
	shards, err := os.ReadDir(dir)
	if err != nil || len(shards) != fileShards {
		t.Fatalf("%d shard directories (%v), want %d", len(shards), err, fileShards)
	}
	if err := os.WriteFile(filepath.Join(dir, "plain"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	h, _ := newTestHandler(t, Site{}, nil)
	if err := h.UseDiskCache(filepath.Join(dir, "plain"), 1<<20, 1<<20); err == nil {
		t.Fatal("a cache directory that is a file was accepted")
	}
}

// A file that cannot be written serves the object uncached, counted; one
// gone from disk is fetched and filed again.
func TestDiskErrorsServeUncached(t *testing.T) {
	body := repeated("a{color:red}\n")
	h, origin, dir := newDiskHandler(t, Site{}, map[string]Object{key("app.css"): {Body: body, ContentType: "text/css"}}, 64<<20)
	m := NewMetrics()
	h.Instrument(m)
	shards, _ := os.ReadDir(dir)
	for _, s := range shards {
		_ = os.RemoveAll(filepath.Join(dir, s.Name()))
	}
	for range 2 {
		assertIdentity(t, "unwritable", do(h, http.MethodGet, "/app.css"), body)
	}
	if origin.gets[key("app.css")] != 2 || h.cache.files != 0 {
		t.Fatalf("store gets %d with %d files, want each request fetched and none filed", origin.gets[key("app.css")], h.cache.files)
	}
	if got := testutil.ToFloat64(m.cacheDiskErrors.WithLabelValues(string(diskWrite))); got != 2 {
		t.Fatalf("cache_disk_errors_total{op=write} = %v, want 2", got)
	}

	if err := h.UseDiskCache(dir, 64<<20, 4<<20); err != nil {
		t.Fatal(err)
	}
	h.Instrument(m)
	do(h, http.MethodGet, "/app.css")
	for _, f := range cacheFiles(t, dir) {
		_ = os.Remove(f)
	}
	rec := do(h, http.MethodGet, "/app.css")
	assertIdentity(t, "file gone", rec, body)
	if got := rec.Header().Get("Cf-Cache-Status"); got != "MISS" || origin.gets[key("app.css")] != 4 {
		t.Fatalf("a request for a removed file = %s after %d gets, want a fresh MISS", got, origin.gets[key("app.css")])
	}
	if got := testutil.ToFloat64(m.cacheDiskErrors.WithLabelValues(string(diskOpen))); got != 1 {
		t.Fatalf("cache_disk_errors_total{op=open} = %v, want 1", got)
	}
	if rec := do(h, http.MethodGet, "/app.css"); rec.Header().Get("Cf-Cache-Status") != "HIT" {
		t.Fatal("the refetched object was not filed again")
	}
}

// A file cut short under the cache aborts the response rather than end it as
// if whole, framed or not.
func TestAShortFileAbortsTheResponse(t *testing.T) {
	objs := map[string]Object{
		key("logo.png"): {Body: bytes.Repeat([]byte("p"), 64<<10), ContentType: "image/png"},
		key("app.css"):  {Body: repeated("b{}\n"), ContentType: "text/css"},
	}
	h, _, dir := newDiskHandler(t, Site{}, objs, 64<<20)
	srv := httptest.NewServer(h)
	defer srv.Close()
	// Identity, so the css is sent unframed (w6/214) and the png framed.
	identity := http.Header{"Accept-Encoding": {"identity"}}
	for _, path := range []string{"/logo.png", "/app.css"} {
		if res, _ := roundTripTo(t, srv.URL, http.MethodGet, path, identity); res.StatusCode != http.StatusOK {
			t.Fatalf("GET %s = %d", path, res.StatusCode)
		}
	}
	for _, f := range cacheFiles(t, dir) {
		if err := os.Truncate(f, 100); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{"/logo.png", "/app.css"} {
		req, _ := http.NewRequest(http.MethodGet, srv.URL+path, nil)
		req.Host, req.Header = testHost, identity
		res, err := http.DefaultTransport.RoundTrip(req)
		if err != nil {
			continue // aborted before the headers
		}
		body, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err == nil {
			t.Errorf("GET %s from a cut file ended cleanly with %d bytes, want the response aborted", path, len(body))
		}
	}
}

// The index's charge for an entry covers what the entry holds in memory, so
// its budget bounds the heap the cache's metadata takes.
func TestTheIndexChargeCoversItsMemory(t *testing.T) {
	const n = 20000
	for _, mode := range []string{"negative", "filed"} {
		t.Run(mode, func(t *testing.T) {
			c := newCache(1 << 30)
			if mode == "filed" {
				// A filed entry holds its file's path, which fileEntryOverhead
				// charges at the length production's /var/cache/bex-static
				// gives it; macOS's t.TempDir() is over twice as long.
				dir, err := os.MkdirTemp("/tmp", "bex-static")
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = os.RemoveAll(dir) })
				if c, err = newDiskCache(dir, 1<<30, 1<<30); err != nil {
					t.Fatal(err)
				}
			}
			c.perSiteBudget, c.negativeBudget = c.budget, c.budget
			var ms runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&ms)
			before := ms.HeapAlloc
			for i := range n {
				k := fmt.Sprintf("0b7a5c1e-6f3d-4e2a-9b1c-2d3e4f5a6b7c\x00ws-abcdefgh/site/rev-12/assets/file-%06d.js", i)
				obj := Object{negative: true}
				if mode == "filed" {
					obj = Object{Body: []byte("x"), ContentType: strings.Clone("application/javascript"), etag: fmt.Sprintf(`"%022d"`, i)}
				}
				c.put("site", k, obj)
			}
			runtime.GC()
			runtime.ReadMemStats(&ms)
			held := int64(ms.HeapAlloc) - int64(before)
			if len(c.entries) != n || held > c.used {
				t.Fatalf("%d entries hold %d bytes of heap, more than the %d they are charged", len(c.entries), held, c.used)
			}
			t.Logf("%d bytes held, %d charged an entry", held/n, c.used/n)
			runtime.KeepAlive(c)
		})
	}
}

// The cache's counts reach the metrics as it changes.
func TestTheDiskCacheReportsItsFiles(t *testing.T) {
	m := NewMetrics()
	h, _, _ := newDiskHandler(t, Site{}, map[string]Object{
		key("a.png"): {Body: []byte("a"), ContentType: "image/png"},
		key("b.png"): {Body: make([]byte, fileBlock+1), ContentType: "image/png"},
	}, 64<<20)
	h.Instrument(m)
	do(h, http.MethodGet, "/a.png")
	do(h, http.MethodGet, "/b.png")
	if got := testutil.ToFloat64(m.cacheDiskEntries); got != 2 {
		t.Errorf("cache_disk_entries = %v, want 2", got)
	}
	if got := testutil.ToFloat64(m.cacheDiskBytes); got != 3*fileBlock {
		t.Errorf("cache_disk_bytes = %v, want three blocks", got)
	}
}
