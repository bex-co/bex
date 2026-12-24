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
	"compress/gzip"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

// testSite is the site newTestHandler serves.
var testSite = Site{AppID: appID, Revision: rev}

// testManifestKey is the store key of the test site's manifest.
var testManifestKey = testSite.manifestKey()

// writeManifest is m gzipped, as the publish stores it.
func writeManifest(t *testing.T, m *Manifest) []byte {
	t.Helper()
	var out bytes.Buffer
	if err := m.Write(&out); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// manifestOf is the manifest a publish of objs writes: every object under
// the test revision as a file, and every one under its variant prefix as a
// variant, each with its size.
func manifestOf(t *testing.T, objs map[string]Object) []byte {
	t.Helper()
	var m Manifest
	files, variants := testSite.revisionPrefix(), identity.StaticVariantPrefix(testSite.revisionPrefix())
	for k, obj := range objs {
		if rel, ok := strings.CutPrefix(k, files); ok {
			m.AddFile(rel, obj.size())
		} else if rel, ok := strings.CutPrefix(k, variants); ok {
			coding, sitePath, _ := strings.Cut(rel, "/")
			m.AddVariant(coding, sitePath, obj.size())
		}
	}
	return writeManifest(t, &m)
}

// newManifestHandler serves site from objs, whose publish stored the
// manifest of every one of them.
func newManifestHandler(t *testing.T, site Site, objs map[string]Object) (*Handler, *fakeOrigin) {
	t.Helper()
	withManifest := maps.Clone(objs)
	withManifest[testManifestKey] = Object{Body: manifestOf(t, objs)}
	h, origin := newTestHandler(t, site, withManifest)
	return h.UseManifests(), origin
}

// storeGets is every store request origin answered, by key.
func storeGets(origin *fakeOrigin) map[string]int {
	origin.mu.Lock()
	defer origin.mu.Unlock()
	return maps.Clone(origin.gets)
}

func assertStoreGets(t *testing.T, origin *fakeOrigin, want map[string]int) {
	t.Helper()
	if got := storeGets(origin); !maps.Equal(got, want) {
		t.Errorf("store requests = %v, want %v", got, want)
	}
}

func negativeEntries(h *Handler) int {
	h.cache.mu.Lock()
	defer h.cache.mu.Unlock()
	return h.cache.negatives
}

func htmlFile(body string) Object { return Object{Body: []byte(body), ContentType: "text/html"} }

// An SPA deep link costs the store no request for the path, path.html or
// path/index.html its manifest does not list, and leaves no negative entry:
// a cold one reads the manifest and the rewrite's target, and a warm one
// nothing at all. So does the implicit fallback of a site created before
// SPAFallbackCutoff.
func TestAManifestAnswersAnSPADeepLinkWithoutProbingTheStore(t *testing.T) {
	for _, tc := range []struct {
		name string
		site Site
	}{
		{"rewrite rule", Site{NoSPAFallback: true, Routes: []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}}}},
		{"implicit fallback", Site{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, origin := newManifestHandler(t, tc.site, map[string]Object{
				key("index.html"): htmlFile("<div id=app></div>"),
				key("app.js"):     {Body: []byte("boot()"), ContentType: "text/javascript"},
			})
			for range 2 {
				rec := do(h, http.MethodGet, "/app/settings/42")
				if rec.Code != http.StatusOK || rec.Body.String() != "<div id=app></div>" {
					t.Fatalf("deep link = %d %q, want the app's index.html", rec.Code, rec.Body.String())
				}
			}
			do(h, http.MethodGet, "/app/settings/43")
			assertStoreGets(t, origin, map[string]int{testManifestKey: 1, key("index.html"): 1})
			if n := negativeEntries(h); n != 0 {
				t.Errorf("%d negative entries cached, want none for names the manifest does not list", n)
			}
		})
	}
}

// A pretty URL reads only the page its manifest lists, in Render's order:
// path, path.html, then path/index.html.
func TestAManifestReadsOnlyThePageAPrettyURLNames(t *testing.T) {
	for _, tc := range []struct {
		name  string
		pages []string
		want  string
	}{
		{"path.html", []string{"docs/intro.html"}, "docs/intro.html"},
		{"path/index.html", []string{"docs/intro/index.html"}, "docs/intro/index.html"},
		{"both: path.html first", []string{"docs/intro.html", "docs/intro/index.html"}, "docs/intro.html"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs := map[string]Object{}
			for _, p := range tc.pages {
				objs[key(p)] = htmlFile(p)
			}
			h, origin := newManifestHandler(t, Site{NoSPAFallback: true}, objs)
			rec := do(h, http.MethodGet, "/docs/intro")
			if rec.Code != http.StatusOK || rec.Body.String() != tc.want {
				t.Fatalf("GET /docs/intro = %d %q, want %s", rec.Code, rec.Body.String(), tc.want)
			}
			assertStoreGets(t, origin, map[string]int{testManifestKey: 1, key(tc.want): 1})
		})
	}
}

// A miss on a site with no 404.html reads no page for it, and one that has
// it serves it.
func TestAManifestSkipsAMissingNotFoundPage(t *testing.T) {
	h, origin := newManifestHandler(t, Site{NoSPAFallback: true}, map[string]Object{key("index.html"): htmlFile("home")})
	if rec := do(h, http.MethodGet, "/missing.css"); rec.Code != http.StatusNotFound || rec.Body.String() != "Not Found\n" {
		t.Fatalf("miss = %d %q, want the bare 404", rec.Code, rec.Body.String())
	}
	assertStoreGets(t, origin, map[string]int{testManifestKey: 1})

	h, origin = newManifestHandler(t, Site{NoSPAFallback: true}, map[string]Object{key("404.html"): htmlFile("lost")})
	if rec := do(h, http.MethodGet, "/missing.css"); rec.Code != http.StatusNotFound || rec.Body.String() != "lost" {
		t.Fatalf("miss = %d %q, want the site's 404.html", rec.Code, rec.Body.String())
	}
	assertStoreGets(t, origin, map[string]int{testManifestKey: 1, key("404.html"): 1})
}

// A large file reads only the variants its publish stored: one whose
// variants all fit the publish's budget reads the variant asked for, and one
// that ran out of budget after its br variant reads that one and serves gzip
// identity without asking the store, as a publish with none serves both.
func TestAManifestReadsOnlyTheStoredVariantsItLists(t *testing.T) {
	// The server serves a stored variant as stored, so its bytes need not
	// decode: only the identity must be large enough to have variants. It
	// is not kept for later tests, whose heap it would weigh on.
	body := compressibleFile(maxBrotliBytes + 1)
	for _, tc := range []struct {
		name   string
		stored []string
	}{
		{"both stored", VariantCodings},
		{"br only, the budget spent", []string{codingBrotli}},
		{"none stored", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs := map[string]Object{key("data.json"): {Body: body, ContentType: "application/json"}}
			for _, coding := range tc.stored {
				objs[testSite.variantKeyFor(coding, "/data.json")] = Object{Body: []byte(coding + " variant"), ContentType: "binary/octet-stream"}
			}
			h, origin := newManifestHandler(t, Site{}, objs)
			for _, coding := range VariantCodings {
				rec := doWith(h, http.MethodGet, "/data.json", offerHeader(coding))
				wantCoding, wantGets := "", 0
				if slices.Contains(tc.stored, coding) {
					wantCoding, wantGets = coding, 1
				}
				if got := rec.Header().Get("Content-Encoding"); rec.Code != http.StatusOK || got != wantCoding {
					t.Errorf("%s request = %d coded %q, want 200 coded %q", coding, rec.Code, got, wantCoding)
				}
				if got := storeGets(origin)[testSite.variantKeyFor(coding, "/data.json")]; got != wantGets {
					t.Errorf("%s variant asked of the store %d times, want %d", coding, got, wantGets)
				}
			}
			if got := storeGets(origin)[testManifestKey]; got != 1 {
				t.Errorf("manifest asked %d times, want once", got)
			}
		})
	}
}

// A name the manifest lists that the store lacks (a variants upload that
// failed part way) is asked of the store, and its miss cached as before.
func TestAListedNameTheStoreLacksIsAnOrdinaryMiss(t *testing.T) {
	var m Manifest
	m.AddFile("index.html", 4)
	m.AddFile("gone.css", 10)
	h, origin := newTestHandler(t, Site{}, map[string]Object{key("index.html"): htmlFile("home"), testManifestKey: {Body: writeManifest(t, &m)}})
	h.UseManifests()
	for range 2 {
		if rec := do(h, http.MethodGet, "/gone.css"); rec.Code != http.StatusNotFound {
			t.Fatalf("listed but missing file = %d, want 404", rec.Code)
		}
	}
	assertStoreGets(t, origin, map[string]int{testManifestKey: 1, key("gone.css"): 1})
}

// A revision with no manifest, or an unreadable one, is served as before
// manifests, every candidate asked of the store, and its manifest is asked
// for once.
func TestARevisionWithoutAReadableManifestProbesTheStoreAsBefore(t *testing.T) {
	for _, tc := range []struct {
		name     string
		manifest []byte
	}{
		{"none", nil},
		{"not gzip", []byte("not a manifest at all, just some bytes")},
		{"another format", gzipped(t, "bex-static-manifest 2\nindex.html\x004\n")},
		{"unsorted", gzipped(t, manifestHeader+"z.html\x001\na.html\x001\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			objs := map[string]Object{key("index.html"): htmlFile("home")}
			if tc.manifest != nil {
				objs[testManifestKey] = Object{Body: tc.manifest}
			}
			h, origin := newTestHandler(t, Site{}, objs)
			h.UseManifests()
			for range 2 {
				if rec := do(h, http.MethodGet, "/app/settings/42"); rec.Code != http.StatusOK || rec.Body.String() != "home" {
					t.Fatalf("deep link = %d %q, want the root index.html", rec.Code, rec.Body.String())
				}
			}
			assertStoreGets(t, origin, map[string]int{
				testManifestKey:                   1,
				key("app/settings/42"):            1,
				key("app/settings/42.html"):       1,
				key("app/settings/42/index.html"): 1,
				key("index.html"):                 1,
			})
		})
	}
}

// A manifest the store failed to answer is served without, and asked for
// again on the next miss, so it is used once the store recovers.
func TestATransientManifestFailureIsNotCached(t *testing.T) {
	h, origin := newManifestHandler(t, Site{}, map[string]Object{key("index.html"): htmlFile("home")})
	origin.mu.Lock()
	origin.errs[testManifestKey] = errors.New("connection reset by peer")
	origin.mu.Unlock()
	if rec := do(h, http.MethodGet, "/a"); rec.Code != http.StatusOK || rec.Body.String() != "home" {
		t.Fatalf("deep link while the manifest fails = %d %q, want the app", rec.Code, rec.Body.String())
	}
	if got := storeGets(origin)[key("a")]; got != 1 {
		t.Fatalf("store asked %d times for /a without a manifest, want once", got)
	}
	if got := storeGets(origin)[testManifestKey]; got != 1 {
		t.Errorf("manifest asked %d times for one request, want once for all its lookups", got)
	}
	origin.mu.Lock()
	delete(origin.errs, testManifestKey)
	origin.mu.Unlock()
	do(h, http.MethodGet, "/b")
	if got := storeGets(origin); got[testManifestKey] != 2 || got[key("b")] != 0 || got[key("b.html")] != 0 {
		t.Errorf("store requests = %v, want the manifest asked again and /b answered from it", got)
	}
}

// A manifest the fetch byte budget has no room to decompress is served
// without and asked for again, like any shed fetch.
func TestAManifestPastTheFetchByteBudgetIsNotCached(t *testing.T) {
	objs := map[string]Object{key("index.html"): htmlFile("home")}
	for i := range 4000 {
		objs[key(fmt.Sprintf("assets/chunk-%05d.js", i))] = Object{Body: []byte("x")}
	}
	h, origin := newManifestHandler(t, Site{}, objs)
	compressed := int64(len(originObject(origin, testManifestKey).Body))
	// Room for the compressed manifest and the page, not for the records.
	h.gate = newFetchGate(defaultMaxConcurrentFetches, compressed+1024, defaultMaxSiteFetches)
	for _, p := range []string{"/", "/missing.css"} {
		if rec := do(h, http.MethodGet, p); rec.Code != http.StatusOK && rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s = %d, want it answered without its manifest", p, rec.Code)
		}
	}
	if got := storeGets(origin); got[testManifestKey] != 2 || got[key("missing.css")] != 1 {
		t.Errorf("store requests = %v, want the manifest asked again after the shed, and the miss asked of the store", got)
	}
}

func originObject(origin *fakeOrigin, k string) Object {
	origin.mu.Lock()
	defer origin.mu.Unlock()
	return origin.objs[k]
}

// Without a cache no manifest is read: it would be read again for every miss.
func TestNoCacheReadsNoManifest(t *testing.T) {
	objs := map[string]Object{key("index.html"): htmlFile("home")}
	objs[testManifestKey] = Object{Body: manifestOf(t, objs)}
	origin := newFakeOrigin(objs)
	h := New(staticResolver{host: testHost, site: testSite}, origin, 0).UseManifests()
	if rec := do(h, http.MethodGet, "/"); rec.Code != http.StatusOK {
		t.Fatalf("GET / = %d, want 200", rec.Code)
	}
	assertStoreGets(t, origin, map[string]int{key("index.html"): 1})
}

// Git metadata and a path Render answers with its empty 200, past the store's
// key cap or not, keep their answers, given before any manifest is read.
func TestGitAndOverlongPathsAnswerBeforeTheManifest(t *testing.T) {
	h, origin := newManifestHandler(t, Site{}, map[string]Object{key(".git/config"): {Body: []byte("[core]")}})
	for p, want := range map[string]int{
		"/.git/config": http.StatusNotFound,
		"/" + strings.Repeat("a", identity.MaxStaticKeyBytes): http.StatusOK,
		"/" + strings.Repeat("a", renderEmptyMissKeyBytes):    http.StatusOK,
	} {
		if rec := do(h, http.MethodGet, p); rec.Code != want {
			t.Errorf("GET %.40s… = %d, want %d", p, rec.Code, want)
		}
	}
	assertStoreGets(t, origin, map[string]int{})
}

// With a cache directory the manifest stays in memory, where each lookup
// reads it, and is charged to the index.
func TestADiskCacheKeepsTheManifestInMemory(t *testing.T) {
	objs := map[string]Object{key("index.html"): htmlFile("home")}
	objs[testManifestKey] = Object{Body: manifestOf(t, objs)}
	h, origin, dir := newDiskHandler(t, Site{}, objs, 64<<20)
	h.UseManifests()
	do(h, http.MethodGet, "/")
	do(h, http.MethodGet, "/missing")
	h.cache.mu.Lock()
	e := h.cache.entries[testSite.cacheKeyOf(testManifestKey)]
	h.cache.mu.Unlock()
	if e == nil || e.obj.manifest == nil || e.file != "" || e.ram < entryOverhead+e.obj.manifest.charge() {
		t.Fatalf("manifest entry = %+v, want it held in memory and charged", e)
	}
	if files := cacheFiles(t, dir); len(files) != 1 {
		t.Errorf("cache files = %q, want index.html's alone", files)
	}
	assertStoreGets(t, origin, map[string]int{testManifestKey: 1, key("index.html"): 1})
}

// A manifest's charge covers the heap it holds.
func TestTheManifestChargeCoversItsMemory(t *testing.T) {
	var m Manifest
	for i := range 20000 {
		m.AddFile(fmt.Sprintf("docs/v%d/reference/section-%02d/page-%05d.html", i%5, i%40, i), int64(i*37))
	}
	gz := writeManifest(t, &m)
	var ms runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&ms)
	before := ms.HeapAlloc
	parsed, err := parseManifest(t.Context(), gz, maxManifestBytes)
	if err != nil {
		t.Fatal(err)
	}
	runtime.GC()
	runtime.ReadMemStats(&ms)
	if held := int64(ms.HeapAlloc) - int64(before); held > parsed.charge() {
		t.Fatalf("a manifest holds %d bytes of heap, more than the %d it is charged", held, parsed.charge())
	}
	runtime.KeepAlive(parsed)
}

// The manifest a publish writes is the one the server reads: each name it
// added, file or variant, with its size, and no other, whatever the name
// holds.
func TestAManifestReadsBackWhatThePublishListed(t *testing.T) {
	files := map[string]int64{
		"index.html": 12, "a": 1, "a/b": 2, "ab": 3, "a b/naïve file.txt": 4, "line\nfeed.txt": 5,
		"404.html": 0, "big.wasm": maxOriginObjectBytes + 1, "-dash": 6, "~tilde": 7,
	}
	var m Manifest
	for name, size := range files {
		m.AddFile("/"+name, size)
	}
	m.AddVariant(codingBrotli, "/big.wasm", 9_000_000)
	m.AddVariant(codingGzip, "big.wasm", 11_000_000)
	parsed, err := parseManifest(t.Context(), writeManifest(t, &m), maxManifestBytes)
	if err != nil {
		t.Fatal(err)
	}
	for name, size := range files {
		if got, ok := parsed.size(manifestName("", "/"+name)); !ok || got != size {
			t.Errorf("size(%q) = %d, %t; want %d", name, got, ok, size)
		}
	}
	for coding, size := range map[string]int64{codingBrotli: 9_000_000, codingGzip: 11_000_000} {
		if got, ok := parsed.size(manifestName(coding, "/big.wasm")); !ok || got != size {
			t.Errorf("%s variant size = %d, %t; want %d", coding, got, ok, size)
		}
	}
	for _, name := range []string{"", "/", "b", "a/", "a/b/c", "index.htm", "index.html\x00", "big.wasm.br", "/br/index.html", "br/big.wasm"} {
		if got, ok := parsed.size(name); ok {
			t.Errorf("size(%q) = %d, listed; want unlisted", name, got)
		}
	}
}

// The publish writes no manifest it cannot describe the site with.
func TestAManifestThatCannotDescribeTheSiteIsNotWritten(t *testing.T) {
	for _, tc := range []struct {
		name string
		add  func(*Manifest)
	}{
		{"a path that is not UTF-8", func(m *Manifest) { m.AddFile("caf\xe9.html", 1) }},
		{"a NUL", func(m *Manifest) { m.AddFile("a\x00b", 1) }},
		{"past its bound", func(m *Manifest) {
			for i := range maxManifestBytes / 16 {
				m.AddFile(fmt.Sprintf("%010d", i), 1)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var m Manifest
			m.AddFile("index.html", 1)
			tc.add(&m)
			m.AddFile("later.html", 1)
			if err := m.Write(io.Discard); !errors.Is(err, errNoManifest) {
				t.Errorf("Write = %v, want errNoManifest", err)
			}
		})
	}
}

// gzipped is text as a gzip stream.
func gzipped(t *testing.T, text string) []byte {
	t.Helper()
	var out bytes.Buffer
	zw := gzip.NewWriter(&out)
	if _, err := io.WriteString(zw, text); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// withISize is gz with its trailer's recorded size replaced by n.
func withISize(gz []byte, n uint32) []byte {
	out := bytes.Clone(gz)
	binary.LittleEndian.PutUint32(out[len(out)-4:], n)
	return out
}

// A manifest that is not exactly what a publish writes is refused, and one
// past the budget is refused before a byte of it is decompressed.
func TestParseManifestRefusesAnythingButAWellFormedManifest(t *testing.T) {
	good := gzipped(t, manifestHeader+"a.html\x001\nb.html\x002\n")
	bomb := gzipped(t, manifestHeader+strings.Repeat("a", 64<<20))
	for _, tc := range []struct {
		name string
		gz   []byte
		want error
	}{
		{"empty", nil, errManifestUnreadable},
		{"truncated", append(bytes.Clone(good[:12]), good[len(good)-8:]...), errManifestUnreadable},
		{"no header", gzipped(t, "a.html\x001\n"), errManifestUnreadable},
		{"a later format", gzipped(t, "bex-static-manifest 2\na.html\x001\n"), errManifestUnreadable},
		{"unsorted", gzipped(t, manifestHeader+"b.html\x001\na.html\x002\n"), errManifestUnreadable},
		{"a name twice", gzipped(t, manifestHeader+"a.html\x001\na.html\x001\n"), errManifestUnreadable},
		{"an empty name", gzipped(t, manifestHeader+"\x001\n"), errManifestUnreadable},
		{"no size", gzipped(t, manifestHeader+"a.html\x00\n"), errManifestUnreadable},
		{"a padded size", gzipped(t, manifestHeader+"a.html\x0001\n"), errManifestUnreadable},
		{"a negative size", gzipped(t, manifestHeader+"a.html\x00-1\n"), errManifestUnreadable},
		{"a size past int64", gzipped(t, manifestHeader+"a.html\x0099999999999999999999\n"), errManifestUnreadable},
		{"no final line feed", gzipped(t, manifestHeader+"a.html\x001"), errManifestUnreadable},
		{"a second gzip member", append(bytes.Clone(good), good...), errManifestUnreadable},
		{"a trailer that understates", withISize(good, 10), errManifestUnreadable},
		{"a trailer that overstates", withISize(good, uint32(len(manifestHeader)+64)), errManifestUnreadable},
		{"a gzip bomb", bomb, errManifestTooLarge},
		{"a gzip bomb that understates", withISize(bomb, 64), errManifestUnreadable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if m, err := parseManifest(t.Context(), tc.gz, maxManifestBytes); !errors.Is(err, tc.want) {
				t.Errorf("parseManifest = %v, %v; want %v", m, err, tc.want)
			}
		})
	}
	if _, err := parseManifest(t.Context(), good, 16); !errors.Is(err, errManifestTooLarge) {
		t.Errorf("parseManifest over a 16-byte budget = %v, want errManifestTooLarge", err)
	}
	if m, err := parseManifest(t.Context(), good, maxManifestBytes); err != nil || len(m.starts) != 2 {
		t.Errorf("parseManifest(well-formed) = %v, %v; want its two records", m, err)
	}
}

// A manifest whose gzip trailer records more than the budget is refused
// before a byte of it is decompressed, however much it would decompress to.
func TestAGzipBombIsRefusedBeforeItIsDecompressed(t *testing.T) {
	bomb := gzipped(t, manifestHeader+strings.Repeat("a", 64<<20))
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	_, err := parseManifest(t.Context(), bomb, maxManifestBytes)
	runtime.ReadMemStats(&after)
	if !errors.Is(err, errManifestTooLarge) {
		t.Fatalf("parseManifest(bomb) = %v, want errManifestTooLarge", err)
	}
	if allocated := after.TotalAlloc - before.TotalAlloc; allocated > 1<<20 {
		t.Errorf("parseManifest allocated %d bytes for a 64 MiB bomb, want it refused before decompressing", allocated)
	}
}

// What a manifest decompresses into is reserved from its fetch's byte
// budget first.
func TestParseManifestReservesItsBytesFromTheFetch(t *testing.T) {
	gz := gzipped(t, manifestHeader+strings.Repeat("x", 4096)+"\x001\n")
	gate := newFetchGate(1, 1024)
	lease := gate.lease()
	defer lease.release()
	if _, err := parseManifest(withFetchLease(t.Context(), lease), gz, maxManifestBytes); !errors.Is(err, ErrOverloaded) {
		t.Errorf("parseManifest past the fetch budget = %v, want ErrOverloaded", err)
	}
}

// headFakeOrigin is fakeOrigin with S3Origin.Head's contract: an object's
// metadata, counted apart from its gets.
type headFakeOrigin struct {
	*fakeOrigin
	heads map[string]int
}

func (f *headFakeOrigin) Head(_ context.Context, key string) (Object, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.heads[key]++
	obj, ok := f.objs[key]
	if !ok {
		return Object{}, ErrNotFound
	}
	return obj, nil
}

// alphabetObject is a streamed object of size bytes (fakeS3Object's bytes).
func alphabetObject(contentType string, size int64) Object {
	return Object{ContentType: contentType, Size: size, StoreETag: `"alphabet"`, Open: func(_ context.Context, start, end int64) (io.ReadCloser, error) {
		return io.NopCloser(io.LimitReader(&alphabetReader{offset: start}, end-start+1)), nil
	}}
}

func newHeadHandler(t *testing.T, objs map[string]Object, manifest bool) (*Handler, *headFakeOrigin) {
	t.Helper()
	objs = maps.Clone(objs)
	if manifest {
		objs[testManifestKey] = Object{Body: manifestOf(t, objs)}
	}
	origin := &headFakeOrigin{fakeOrigin: newFakeOrigin(objs), heads: map[string]int{}}
	site := testSite
	site.PlatformHost = true
	h := New(staticResolver{host: testHost, site: site}, origin, 1<<20)
	if manifest {
		h.UseManifests()
	}
	return h, origin
}

// A file its manifest lists past maxOriginObjectBytes, and a stored variant
// past it, are read by their metadata (headOrigin), never by a GET whose
// body would be dropped; without a manifest the GET reads the object in one
// request as before, and a file the manifest lists within the bound is read
// whole.
func TestAListedLargeObjectIsReadByItsMetadata(t *testing.T) {
	const big = maxOriginObjectBytes + 1
	objs := map[string]Object{
		key("movie.mp4"):  alphabetObject("video/mp4", big),
		key("data.json"):  alphabetObject("application/json", big),
		key("small.json"): {Body: []byte(`{"a":1}`), ContentType: "application/json"},
		testSite.variantKeyFor(codingBrotli, "/data.json"): alphabetObject("binary/octet-stream", big),
	}
	h, origin := newHeadHandler(t, objs, true)
	if rec := do(h, http.MethodHead, "/movie.mp4"); rec.Code != http.StatusOK || rec.Header().Get("Content-Length") != fmt.Sprint(big) {
		t.Fatalf("HEAD /movie.mp4 = %d, Content-Length %q; want 200 and its size", rec.Code, rec.Header().Get("Content-Length"))
	}
	if rec := doWith(h, http.MethodGet, "/movie.mp4", http.Header{"Range": {"bytes=0-9"}}); rec.Code != http.StatusPartialContent || rec.Body.String() != "abcdefghij" {
		t.Fatalf("ranged GET /movie.mp4 = %d %q, want its first ten bytes", rec.Code, rec.Body.String())
	}
	if rec := doWith(h, http.MethodHead, "/data.json", offerHeader("br")); rec.Header().Get("Content-Encoding") != codingBrotli {
		t.Fatalf("HEAD /data.json for br = %d coded %q, want its stored br variant", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	do(h, http.MethodGet, "/small.json")
	vkey := testSite.variantKeyFor(codingBrotli, "/data.json")
	if !maps.Equal(origin.heads, map[string]int{key("movie.mp4"): 1, key("data.json"): 1, vkey: 1}) {
		t.Errorf("metadata reads = %v, want the movie, the JSON file and its variant once each", origin.heads)
	}
	assertStoreGets(t, origin.fakeOrigin, map[string]int{testManifestKey: 1, key("small.json"): 1})

	h, origin = newHeadHandler(t, objs, false)
	do(h, http.MethodHead, "/movie.mp4")
	if len(origin.heads) != 0 || storeGets(origin.fakeOrigin)[key("movie.mp4")] != 1 {
		t.Errorf("without a manifest: metadata reads %v, gets %v; want the one GET", origin.heads, storeGets(origin.fakeOrigin))
	}
}
