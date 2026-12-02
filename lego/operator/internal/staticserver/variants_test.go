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
	"net/http"
	"net/http/httptest"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/identity"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestPrecompressedSelectsCompressibleFilesPastTheServerEncodeBound(t *testing.T) {
	for _, tc := range []struct {
		path string
		size int64
		want bool
	}{
		{"/Build/WebBuild.wasm", maxBrotliBytes, false},
		{"/Build/WebBuild.wasm", maxBrotliBytes + 1, true},
		{"/data/large.json", maxBrotliBytes + 1, true},
		{"/app.js", maxBrotliBytes + 1, true},
		{"/notes.txt", 60 << 20, true},
		{"/index.html", maxBrotliBytes + 1, true},
		{"/logo.svg", maxBrotliBytes + 1, true},
		{"/app.js", 4 << 20, false},
		{"/movie.mp4", 60 << 20, false},
		{"/photo.png", maxBrotliBytes + 1, false},
		{"/dump.json.gz", maxBrotliBytes + 1, false},
		{"/font.woff2", maxBrotliBytes + 1, false},
		{"/Build/WebBuild.data", 60 << 20, false},
		{"/LICENSE", maxBrotliBytes + 1, false},
	} {
		if got := Precompressed(tc.path, tc.size); got != tc.want {
			t.Errorf("Precompressed(%q, %d) = %t, want %t", tc.path, tc.size, got, tc.want)
		}
	}
}

func TestVariantKeysSitBesideTheRevision(t *testing.T) {
	if got, want := VariantPath(codingBrotli, "/Build/WebBuild.wasm"), "br/Build/WebBuild.wasm"; got != want {
		t.Errorf("VariantPath = %q, want %q", got, want)
	}
	for _, tc := range []struct {
		site Site
		path string
		want string
	}{
		{Site{Prefix: "tea-x/web/rev-7/"}, "/Build/WebBuild.wasm", "tea-x/web/rev-7.encoded/gzip/Build/WebBuild.wasm"},
		{Site{Prefix: "tea-x/web/rev-7"}, "/a b/é.json", "tea-x/web/rev-7.encoded/gzip/a b/é.json"},
		{Site{AppID: "web", Revision: "rev-2"}, "/data.json", "web/rev-2.encoded/gzip/data.json"},
	} {
		if got := tc.site.variantKeyFor(codingGzip, tc.path); got != tc.want {
			t.Errorf("variantKeyFor(%+v, %q) = %q, want %q", tc.site, tc.path, got, tc.want)
		}
	}
}

// No request path names a variant: a key derived from it stays under the
// revision prefix, and a variant's key does not.
func TestNoRequestPathResolvesToAVariantKey(t *testing.T) {
	for _, site := range []Site{{}, {AppID: appID, Revision: rev}, {Prefix: "ws/site/rev-1/"}, {Prefix: "ws/site/rev-1"}} {
		variants := identity.StaticVariantPrefix(site.revisionPrefix())
		for _, raw := range []string{
			"/", "/data.json", "/../rev-1.encoded/br/data.json", "/%2e%2e/rev-3.encoded/br/data.json",
			"/..%2frev-1.encoded/br/data.json", "/" + VariantPath(codingBrotli, "data.json"),
		} {
			if k := site.keyFor(normalizePath(raw)); strings.HasPrefix(k, variants) {
				t.Errorf("keyFor(%+v, %q) = %q is a variant key", site, raw, k)
			}
		}
	}
	published := repeated(`{"k":"v"},`)
	variant := []byte("variant bytes, not the published file")
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("data.json"): {Body: published, ContentType: "application/json"},
		Site{AppID: appID, Revision: rev}.variantKeyFor(codingBrotli, "/data.json"): {Body: variant},
	})
	for _, p := range []string{"/../rev-3.encoded/br/data.json", "/%2e%2e/rev-3.encoded/br/data.json"} {
		if rec := do(h, http.MethodGet, p); bytes.Contains(rec.Body.Bytes(), variant) {
			t.Errorf("GET %s served a variant's bytes", p)
		}
	}
}

// compressibleFile is size bytes of JSON lines, compressible like the
// captures' JSON and .wasm files.
func compressibleFile(size int) []byte {
	var b bytes.Buffer
	b.Grow(size + 64)
	for i := 0; b.Len() < size; i++ {
		fmt.Fprintf(&b, "{\"id\":%d,\"name\":\"item-%d\",\"tags\":[\"a\",\"b\"]},\n", i, i*7)
	}
	return b.Bytes()[:size]
}

// precompressed is a published file with the variants its publish stored.
type precompressed struct {
	identity []byte
	variants map[string][]byte
}

var (
	// jsonFile is the 20 MiB JSON file of the DoD: its identity and both
	// variants are buffered.
	jsonFile = sync.OnceValues(func() (precompressed, error) { return buildPrecompressed(20 << 20) })
	// wasmFile is the 60 MiB .wasm file: its identity streams, its variants
	// (about 3 and 7 MiB) are buffered.
	wasmFile = sync.OnceValues(func() (precompressed, error) { return buildPrecompressed(60 << 20) })
)

func buildPrecompressed(size int) (precompressed, error) { return precompress(compressibleFile(size)) }

// precompress is a file of body with the variants a publish stores for it.
func precompress(body []byte) (precompressed, error) {
	p := precompressed{identity: body, variants: map[string][]byte{}}
	for _, coding := range VariantCodings {
		var out bytes.Buffer
		if err := EncodeVariant(&out, bytes.NewReader(p.identity), coding); err != nil {
			return p, err
		}
		p.variants[coding] = out.Bytes()
	}
	return p, nil
}

func mustFile(t *testing.T, f func() (precompressed, error)) precompressed {
	t.Helper()
	p, err := f()
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// variantFixture serves one precompressed file at path. streamIdentity and
// streamVariants make the store return those objects as streams, as it does
// past maxOriginObjectBytes.
type variantFixture struct {
	h      *Handler
	origin *fakeOrigin
	file   precompressed
	path   string
	// servedType is the file's Content-Type.
	servedType string
	identity   *fakeStream
	streams    map[string]*fakeStream
}

const variantStoreTag = `"0d6f3c9f5e1c4a7b8e2f1a3c5d7e9b0a-12"`

func newVariantFixture(t *testing.T, file precompressed, path, originType string, streamIdentity, streamVariants, stored bool, site Site) *variantFixture {
	t.Helper()
	f := &variantFixture{file: file, path: path, servedType: contentType(path, originType), streams: map[string]*fakeStream{}}
	objs := map[string]Object{}
	if streamIdentity {
		f.identity = &fakeStream{data: file.identity}
		objs[key(strings.TrimPrefix(path, "/"))] = f.identity.object(originType, variantStoreTag)
	} else {
		objs[key(strings.TrimPrefix(path, "/"))] = Object{Body: file.identity, ContentType: originType}
	}
	if stored {
		for coding, body := range file.variants {
			vkey := Site{AppID: appID, Revision: rev}.variantKeyFor(coding, path)
			if streamVariants {
				f.streams[coding] = &fakeStream{data: body}
				objs[vkey] = f.streams[coding].object("binary/octet-stream", `"variant-`+coding+`"`)
			} else {
				objs[vkey] = Object{Body: body, ContentType: "binary/octet-stream"}
			}
		}
	}
	f.h, f.origin = newTestHandler(t, site, objs)
	// No request may encode: holding every encode slot turns any attempt into
	// an identity answer, which the br and gzip assertions below would catch.
	for i := range defaultMaxConcurrentEncodes {
		if !f.h.encodes.acquire(fmt.Sprintf("held-%d", i)) {
			t.Fatal("could not hold the encode slots")
		}
	}
	return f
}

// tag is the file's strong tag, which its br body carries.
func (f *variantFixture) tag() string {
	if f.identity != nil {
		return streamETag(variantStoreTag, f.servedType)
	}
	return contentETag(f.file.identity, f.servedType)
}

// assertCompressibleFileAnswersAsRenders holds the captures' table for a
// compressible file (docs/render-artifacts/static-site-large-files.md § A
// compressible file over 32 MiB): br with the strong tag, gzip and identity
// with the weak one, no ranges in any coding, a 304 with the strong tag for
// either form, and HEAD's length of the coded body.
func assertCompressibleFileAnswersAsRenders(t *testing.T, f *variantFixture) {
	t.Helper()
	strong := f.tag()
	weak := "W/" + strong
	size := len(f.file.identity)
	for _, tc := range []struct {
		name   string
		method string
		header http.Header
		status int
		coding string
		etag   string
	}{
		{"br, gzip", http.MethodGet, offerHeader("br, gzip"), http.StatusOK, codingBrotli, strong},
		{"gzip", http.MethodGet, offerHeader("gzip"), http.StatusOK, codingGzip, weak},
		{"identity", http.MethodGet, offerHeader("identity"), http.StatusOK, "", weak},
		{"no Accept-Encoding", http.MethodGet, nil, http.StatusOK, "", weak},
		{"identity range", http.MethodGet, offerHeader("identity", "Range", "bytes=1000000-1000999"), http.StatusOK, "", weak},
		{"br range", http.MethodGet, offerHeader("br, gzip", "Range", "bytes=1000000-1000999"), http.StatusOK, codingBrotli, strong},
		{"gzip range", http.MethodGet, offerHeader("gzip", "Range", "bytes=0-99"), http.StatusOK, codingGzip, weak},
		{"identity range past the end", http.MethodGet, offerHeader("identity", "Range", fmt.Sprintf("bytes=%d-%d", size+10, size+20)), http.StatusOK, "", weak},
		{"br range past the end", http.MethodGet, offerHeader("br", "Range", fmt.Sprintf("bytes=%d-", size+10)), http.StatusOK, codingBrotli, strong},
		{"br If-Range with the strong tag", http.MethodGet, offerHeader("br", "Range", "bytes=0-99", "If-Range", strong), http.StatusOK, codingBrotli, strong},
		{"br two ranges", http.MethodGet, offerHeader("br", "Range", "bytes=0-9,20-29"), http.StatusOK, codingBrotli, strong},
		{"weak If-None-Match", http.MethodGet, offerHeader("identity", "If-None-Match", weak), http.StatusNotModified, "", strong},
		{"strong If-None-Match on br", http.MethodGet, offerHeader("br", "If-None-Match", strong), http.StatusNotModified, "", strong},
		{"HEAD br", http.MethodHead, offerHeader("br"), http.StatusOK, codingBrotli, strong},
		{"HEAD gzip", http.MethodHead, offerHeader("gzip"), http.StatusOK, codingGzip, weak},
		{"HEAD identity", http.MethodHead, offerHeader("identity"), http.StatusOK, "", weak},
	} {
		rec := doWith(f.h, tc.method, f.path, tc.header)
		hdr := rec.Header()
		if rec.Code != tc.status {
			t.Fatalf("%s: %s => %d, want %d (body %.80q)", f.path, tc.name, rec.Code, tc.status, rec.Body)
		}
		if got := hdr.Get("Content-Encoding"); got != tc.coding {
			t.Errorf("%s: %s Content-Encoding = %q, want %q", f.path, tc.name, got, tc.coding)
		}
		if got := hdr.Get("Etag"); got != tc.etag {
			t.Errorf("%s: %s Etag = %q, want %q", f.path, tc.name, got, tc.etag)
		}
		if got := hdr.Get("Accept-Ranges"); got != "" {
			t.Errorf("%s: %s Accept-Ranges = %q, want none", f.path, tc.name, got)
		}
		if got := hdr.Get("Content-Range"); got != "" {
			t.Errorf("%s: %s Content-Range = %q, want none", f.path, tc.name, got)
		}
		if tc.status != http.StatusOK {
			continue
		}
		if !hasVaryAcceptEncoding(hdr) {
			t.Errorf("%s: %s lacks Vary: Accept-Encoding", f.path, tc.name)
		}
		want := f.file.identity
		if tc.coding != "" {
			want = f.file.variants[tc.coding]
		}
		if got := hdr.Get("Content-Length"); got != strconv.Itoa(len(want)) {
			t.Errorf("%s: %s Content-Length = %q, want %d", f.path, tc.name, got, len(want))
		}
		if tc.method == http.MethodHead {
			if rec.Body.Len() != 0 {
				t.Errorf("%s: %s sent %d body bytes", f.path, tc.name, rec.Body.Len())
			}
			continue
		}
		got := rec.Body.Bytes()
		if tc.coding != "" {
			got = decodeBody(t, tc.coding, got)
		}
		if !bytes.Equal(got, f.file.identity) {
			t.Errorf("%s: %s body decodes to %d bytes that differ from the published %d", f.path, tc.name, len(got), size)
		}
	}
	if _, encoded := f.h.cache.get(variantKey(codingBrotli, cachedKey(strings.TrimPrefix(f.path, "/")))); encoded {
		t.Errorf("%s: the server encoded a variant of its own", f.path)
	}
}

// A compressible file between the server's encode bound and the in-memory
// bound is served from the variants its publish stored, buffered.
func TestBufferedFilePastTheEncodeBoundServesItsStoredVariants(t *testing.T) {
	f := newVariantFixture(t, mustFile(t, jsonFile), "/data/large.json", "application/json", false, false, true, Site{})
	assertCompressibleFileAnswersAsRenders(t, f)
}

// A compressible file past the in-memory bound streams its identity body and
// serves its buffered variants, the usual large .wasm.
func TestStreamedFileServesItsBufferedStoredVariants(t *testing.T) {
	f := newVariantFixture(t, mustFile(t, wasmFile), "/Build/WebBuild.wasm", "application/wasm", true, false, true, Site{})
	assertCompressibleFileAnswersAsRenders(t, f)
	for _, read := range f.identity.reads() {
		if read != fmt.Sprintf("0-%d", len(f.file.identity)-1) {
			t.Errorf("identity store read %s, want only whole-body reads", read)
		}
	}
}

// A variant past the in-memory bound streams too, holding a stream slot
// rather than a body lease, and its reads are of the variant, never the
// identity body.
func TestStreamedVariantsStreamFromTheStore(t *testing.T) {
	file := mustFile(t, wasmFile)
	f := newVariantFixture(t, file, "/Build/WebBuild.wasm", "application/wasm", true, true, true, Site{})
	assertCompressibleFileAnswersAsRenders(t, f)
	for _, coding := range VariantCodings {
		reads := f.streams[coding].reads()
		if len(reads) == 0 {
			t.Errorf("%s variant was never read from the store", coding)
		}
		for _, read := range reads {
			if read != fmt.Sprintf("0-%d", len(file.variants[coding])-1) {
				t.Errorf("%s variant store read %s, want only whole-body reads", coding, read)
			}
		}
		if open := f.streams[coding].openBodies(); open != 0 {
			t.Errorf("%s variant left %d store bodies open", coding, open)
		}
	}
	if len(f.h.streams.slots) != 0 || len(f.h.encodes.slots) != defaultMaxConcurrentEncodes {
		t.Error("serving the streamed variants leaked stream or encode slots")
	}
}

// A buffered identity body with a streamed variant (a variant above the
// in-memory bound for a file below it) streams the variant.
func TestBufferedFileWithAStreamedVariant(t *testing.T) {
	f := newVariantFixture(t, mustFile(t, jsonFile), "/data/large.json", "application/json", false, true, true, Site{})
	assertCompressibleFileAnswersAsRenders(t, f)
}

// A revision published before w6/m744, or a file past the publish's bounds,
// has no variants: it is served identity with the weak tag and no ranges, as
// Render's identity body is, never an error.
func TestAFileWithoutStoredVariantsIsServedIdentity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		file   func() (precompressed, error)
		path   string
		stream bool
	}{
		{"buffered", jsonFile, "/data/large.json", false},
		{"streamed", wasmFile, "/Build/WebBuild.wasm", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newVariantFixture(t, mustFile(t, tc.file), tc.path, contentType(tc.path, ""), tc.stream, false, false, Site{})
			weak := "W/" + f.tag()
			for _, header := range []http.Header{
				offerHeader("br, gzip"), offerHeader("gzip"), nil,
				offerHeader("br", "Range", "bytes=0-99"), offerHeader("identity", "Range", "bytes=0-99"),
			} {
				rec := doWith(f.h, http.MethodGet, tc.path, header)
				assertIdentity(t, fmt.Sprintf("%s %v", tc.path, header), rec, f.file.identity)
				if got := rec.Header().Get("Etag"); got != weak {
					t.Errorf("%v: Etag = %q, want %q", header, got, weak)
				}
				if got := rec.Header().Get("Accept-Ranges"); got != "" {
					t.Errorf("%v: Accept-Ranges = %q, want none", header, got)
				}
			}
			vkey := Site{AppID: appID, Revision: rev}.variantKeyFor(codingBrotli, tc.path)
			if got := f.origin.gets[vkey]; got != 1 {
				t.Errorf("the missing br variant was asked of the store %d times, want once (a miss is cached)", got)
			}
		})
	}
}

// A file a header rule retypes as compressible was published with no
// variant: it is served identity with the weak tag, never an error.
func TestAFileRetypedCompressibleByAHeaderRuleIsServedIdentity(t *testing.T) {
	body := compressibleFile(maxBrotliBytes + 1)
	h, _ := newTestHandler(t, Site{Headers: []appv1alpha1.StaticHeader{{Path: "/*.bin", Name: "Content-Type", Value: "application/json"}}},
		map[string]Object{key("data.bin"): {Body: body}})
	rec := doWith(h, http.MethodGet, "/data.bin", offerHeader("br, gzip"))
	assertIdentity(t, "retyped", rec, body)
	if got := rec.Header().Get("Etag"); !strings.HasPrefix(got, `W/"`) {
		t.Errorf("Etag = %q, want the weak form", got)
	}
}

// A body the site serves exactly as published (an authored Content-Encoding,
// or Cache-Control: no-transform), or one a rule retypes as uncompressed,
// keeps one representation at any size, and its variants are never looked up.
func TestAnAuthoredEncodingOrNoTransformSkipsTheStoredVariants(t *testing.T) {
	for _, rule := range []appv1alpha1.StaticHeader{
		{Path: "/*", Name: "Content-Encoding", Value: "gzip"},
		{Path: "/*", Name: "Cache-Control", Value: "public, no-transform"},
		{Path: "/*", Name: "Content-Type", Value: "image/png"},
	} {
		f := newVariantFixture(t, mustFile(t, jsonFile), "/data/large.json", "application/json", false, false, true,
			Site{Headers: []appv1alpha1.StaticHeader{rule}})
		rec := doWith(f.h, http.MethodGet, "/data/large.json", offerHeader("br, gzip", "Range", "bytes=0-99"))
		if rec.Code != http.StatusPartialContent || !bytes.Equal(rec.Body.Bytes(), f.file.identity[:100]) {
			t.Errorf("%s: a range => %d with %d bytes, want 206 of the published bytes", rule.Name, rec.Code, rec.Body.Len())
		}
		if got := rec.Header().Get("Etag"); got == "" || strings.HasPrefix(got, "W/") {
			t.Errorf("%s: Etag = %q, want a strong tag", rule.Name, got)
		}
		for _, coding := range VariantCodings {
			if got := f.origin.gets[Site{AppID: appID, Revision: rev}.variantKeyFor(coding, "/data/large.json")]; got != 0 {
				t.Errorf("%s: the %s variant was asked of the store %d times", rule.Name, coding, got)
			}
		}
	}
}

// An uncompressed type past the in-memory bound keeps one representation, a
// strong tag and ranges (the .mp4 control), and its variants are never
// looked up.
func TestALargeUncompressedFileLooksUpNoVariant(t *testing.T) {
	h, origin, _ := newLargeFileHandler(t, Site{})
	rec := doWith(h, http.MethodGet, "/big.bin", offerHeader("br, gzip", "Range", "bytes=0-99"))
	if rec.Code != http.StatusPartialContent || rec.Header().Get("Content-Encoding") != "" {
		t.Fatalf("a br range of an .mp4 => %d (%q), want 206 identity", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	for k, n := range origin.gets {
		if strings.Contains(k, ".encoded/") {
			t.Errorf("the store was asked for %s %d times", k, n)
		}
	}
}

// A variant whose fetch is shed or fails is served identity for that request
// and asked of the store again on the next one: only a confirmed miss is
// cached.
func TestAFailedVariantFetchServesIdentityAndIsRetried(t *testing.T) {
	for _, fail := range []error{ErrOverloaded, errors.New("store unavailable")} {
		f := newVariantFixture(t, mustFile(t, jsonFile), "/data/large.json", "application/json", false, false, true, Site{})
		vkey := Site{AppID: appID, Revision: rev}.variantKeyFor(codingBrotli, "/data/large.json")
		f.origin.errs[vkey] = fail
		rec := doWith(f.h, http.MethodGet, "/data/large.json", offerHeader("br"))
		assertIdentity(t, fail.Error(), rec, f.file.identity)
		delete(f.origin.errs, vkey)
		rec = doWith(f.h, http.MethodGet, "/data/large.json", offerHeader("br"))
		if got := rec.Header().Get("Content-Encoding"); got != codingBrotli {
			t.Errorf("after %v cleared, Content-Encoding = %q, want br", fail, got)
		}
		if got := f.origin.gets[vkey]; got != 2 {
			t.Errorf("after %v the variant was asked of the store %d times, want 2", fail, got)
		}
	}
}

// A buffered variant leases its bytes from the live-body budget while it is
// written; without room the response is identity, not shed.
func TestABufferedVariantWithoutLiveBodyRoomServesIdentity(t *testing.T) {
	f := newVariantFixture(t, mustFile(t, wasmFile), "/Build/WebBuild.wasm", "application/wasm", true, false, true, Site{})
	if !f.h.liveBodies.TryAcquire(defaultMaxLiveBodyBytes - 1024) {
		t.Fatal("could not fill the live-body budget")
	}
	assertIdentity(t, "no room", doWith(f.h, http.MethodGet, "/Build/WebBuild.wasm", offerHeader("br")), f.file.identity)
	f.h.liveBodies.Release(defaultMaxLiveBodyBytes - 1024)
	assertEncoded(t, "room", doWith(f.h, http.MethodGet, "/Build/WebBuild.wasm", offerHeader("br")), codingBrotli, f.file.identity)
	if !f.h.liveBodies.TryAcquire(defaultMaxLiveBodyBytes) {
		t.Fatal("serving the variant leaked its live-body lease")
	}
}

// A 404.html above the in-memory bound sends its stored br variant to a br
// client, as a small page sends its br body (w8/359).
func TestALargeNotFoundPageSendsItsStoredBrVariant(t *testing.T) {
	file := mustFile(t, wasmFile)
	page := &fakeStream{data: file.identity}
	h, _ := newTestHandler(t, Site{NoSPAFallback: true}, map[string]Object{
		key("404.html"): page.object("text/html; charset=utf-8", variantStoreTag),
		Site{AppID: appID, Revision: rev}.variantKeyFor(codingBrotli, "/404.html"): {Body: file.variants[codingBrotli]},
	})
	rec := doWith(h, http.MethodGet, "/missing", offerHeader("br, gzip"))
	if rec.Code != http.StatusNotFound || rec.Header().Get("Content-Encoding") != codingBrotli {
		t.Fatalf("a br miss => %d (%q), want 404 br", rec.Code, rec.Header().Get("Content-Encoding"))
	}
	if !bytes.Equal(decodeBody(t, codingBrotli, rec.Body.Bytes()), file.identity) {
		t.Error("the br 404 page does not decode to the published page")
	}
	if got := rec.Header().Get("Content-Length"); got != strconv.Itoa(len(file.variants[codingBrotli])) {
		t.Errorf("Content-Length = %q, want the br body's %d", got, len(file.variants[codingBrotli]))
	}
	gz := doWith(h, http.MethodGet, "/missing", offerHeader("gzip"))
	if gz.Code != http.StatusNotFound || gz.Header().Get("Content-Encoding") != "" || !bytes.Equal(gz.Body.Bytes(), file.identity) {
		t.Errorf("a gzip miss => %d (%q), want the identity 404 page", gz.Code, gz.Header().Get("Content-Encoding"))
	}
	if got := page.reads(); !slices.Equal(got, []string{fmt.Sprintf("0-%d", len(file.identity)-1)}) {
		t.Errorf("page store reads = %v, want one whole read for the gzip client", got)
	}
}

// Concurrent br downloads of a file past the in-memory bound keep the heap
// flat whether its variant is buffered (read once into the cache and shared)
// or streamed (copied through one buffer per download), within the bound
// TestStreamsKeepTheHeapFlatWhateverTheFileSize holds identity streams to.
func TestStoredVariantDownloadsKeepTheHeapFlat(t *testing.T) {
	const concurrency = 4
	const heapBound = 48 << 20
	whole := newZeroStream(64 << 20)
	streamed := newZeroStream(48 << 20)
	buffered := make([]byte, 16<<20)
	for _, tc := range []struct {
		name    string
		variant Object
		size    int64
	}{
		{"buffered variant", Object{Body: buffered}, int64(len(buffered))},
		{"streamed variant", streamed.object(), streamed.size},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h, _ := newTestHandler(t, Site{}, map[string]Object{
				key("big.bin"): {ContentType: "application/wasm", Size: whole.size, StoreETag: `"zero"`, Open: whole.open},
				Site{AppID: appID, Revision: rev}.variantKeyFor(codingBrotli, "/big.bin"): tc.variant,
			})
			server := httptest.NewServer(h)
			t.Cleanup(server.Close)
			download := func() (int64, error) {
				req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, server.URL+"/big.bin", nil)
				if err != nil {
					return 0, err
				}
				req.Host = testHost
				req.Header.Set("Accept-Encoding", "br")
				res, err := server.Client().Do(req)
				if err != nil {
					return 0, err
				}
				defer func() { _ = res.Body.Close() }()
				if got := res.Header.Get("Content-Encoding"); got != codingBrotli {
					return 0, fmt.Errorf("Content-Encoding = %q, want br", got)
				}
				return io.Copy(io.Discard, res.Body)
			}
			// The first download fetches both objects into the cache.
			if n, err := download(); err != nil || n != tc.size {
				t.Fatalf("first download: %d bytes, %v", n, err)
			}
			var before runtime.MemStats
			runtime.GC()
			runtime.ReadMemStats(&before)
			stop, peaked := make(chan struct{}), make(chan uint64)
			go func() {
				var peak uint64
				var m runtime.MemStats
				for {
					runtime.ReadMemStats(&m)
					peak = max(peak, m.HeapInuse)
					select {
					case <-stop:
						peaked <- peak
						return
					case <-time.After(2 * time.Millisecond):
					}
				}
			}()
			var wg sync.WaitGroup
			received := make([]int64, concurrency)
			errs := make([]error, concurrency)
			for i := range concurrency {
				wg.Go(func() { received[i], errs[i] = download() })
			}
			wg.Wait()
			close(stop)
			peak := <-peaked
			for i := range concurrency {
				if errs[i] != nil || received[i] != tc.size {
					t.Fatalf("download %d: %d bytes, %v", i, received[i], errs[i])
				}
			}
			growth := int64(peak) - int64(before.HeapInuse)
			t.Logf("%d br downloads with a %s: heap in use grew %.1f MiB at its peak", concurrency, tc.name, float64(growth)/(1<<20))
			if growth > heapBound {
				t.Errorf("%d br downloads grew the heap by %d MiB, want under %d MiB", concurrency, growth>>20, heapBound>>20)
			}
			if len(whole.opened) != 0 {
				t.Errorf("the identity body was read %d times for br clients", len(whole.opened))
			}
		})
	}
}

// The server encodes a compressible body of exactly maxBrotliBytes itself,
// and serves one of a byte more from the variant its publish stored.
func TestTheEncodeBoundSeparatesServerEncodesFromStoredVariants(t *testing.T) {
	atBound, past := compressibleFile(maxBrotliBytes), compressibleFile(maxBrotliBytes+1)
	stored := []byte("the br variant the publish stored")
	site := Site{AppID: appID, Revision: rev}
	h, origin := newTestHandler(t, Site{}, map[string]Object{
		key("at.json"):   {Body: atBound, ContentType: "application/json"},
		key("past.json"): {Body: past, ContentType: "application/json"},
		site.variantKeyFor(codingBrotli, "/at.json"):   {Body: []byte("never read")},
		site.variantKeyFor(codingBrotli, "/past.json"): {Body: stored},
	})
	assertEncoded(t, "at the bound", doWith(h, http.MethodGet, "/at.json", offerHeader("br")), codingBrotli, atBound)
	if _, ok := h.cache.get(variantKey(codingBrotli, cachedKey("at.json"))); !ok {
		t.Error("a body at the bound was not encoded by the server")
	}
	if got := origin.gets[site.variantKeyFor(codingBrotli, "/at.json")]; got != 0 {
		t.Errorf("a body at the bound looked up its stored variant %d times", got)
	}
	rec := doWith(h, http.MethodGet, "/past.json", offerHeader("br"))
	if rec.Header().Get("Content-Encoding") != codingBrotli || !bytes.Equal(rec.Body.Bytes(), stored) {
		t.Errorf("a body past the bound => %q with %d bytes, want the stored br variant", rec.Header().Get("Content-Encoding"), rec.Body.Len())
	}
	if _, ok := h.cache.get(variantKey(codingBrotli, cachedKey("past.json"))); ok {
		t.Error("the server encoded a body past the bound")
	}
}
