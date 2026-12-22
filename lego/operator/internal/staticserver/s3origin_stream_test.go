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
	"context"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/byterange"
)

const bigObjectPath = "/bex-static/site/rev-1/big.txt"

// fakeS3Object serves one object of size bytes (byte i is 'a'+i%26) at
// bigObjectPath with tag as its ETag and lastModified as its Last-Modified,
// honoring a single closed Range and If-Match as S3 does, and HEAD. It
// records each GET's Range and If-Match, and each HEAD as "HEAD".
type fakeS3Object struct {
	size            int64
	tag             string
	contentType     string
	contentEncoding string
	// ignoreRange answers a ranged GET with the whole object, as a store
	// without range support would.
	ignoreRange bool
	// lastModified, when set, is sent as the object's Last-Modified.
	lastModified time.Time

	mu   sync.Mutex
	gets []string
}

func (f *fakeS3Object) byteAt(i int64) byte { return 'a' + byte(i%26) }

func (f *fakeS3Object) bytes(start, end int64) []byte {
	b := make([]byte, 0, end-start+1)
	for i := start; i <= end; i++ {
		b = append(b, f.byteAt(i))
	}
	return b
}

func (f *fakeS3Object) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead || r.URL.Path != bigObjectPath {
		http.NotFound(w, r)
		return
	}
	rng, ifMatch := r.Header.Get("Range"), r.Header.Get("If-Match")
	f.mu.Lock()
	if r.Method == http.MethodHead {
		f.gets = append(f.gets, "HEAD")
	} else {
		f.gets = append(f.gets, rng+"|"+ifMatch)
	}
	f.mu.Unlock()
	if f.contentEncoding != "" {
		w.Header().Set("Content-Encoding", f.contentEncoding)
	}
	if ifMatch != "" && ifMatch != f.tag {
		w.Header().Set("Content-Type", "application/xml")
		w.WriteHeader(http.StatusPreconditionFailed)
		_, _ = fmt.Fprint(w, `<Error><Code>PreconditionFailed</Code><Message>At least one of the pre-conditions you specified did not hold</Message></Error>`)
		return
	}
	w.Header().Set("Etag", f.tag)
	w.Header().Set("Content-Type", f.contentType)
	if !f.lastModified.IsZero() {
		w.Header().Set("Last-Modified", f.lastModified.UTC().Format(http.TimeFormat))
	}
	start, end := int64(0), f.size-1
	status := http.StatusOK
	if rng != "" && !f.ignoreRange {
		if _, err := fmt.Sscanf(rng, "bytes=%d-%d", &start, &end); err != nil {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		status = http.StatusPartialContent
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, f.size))
	}
	w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	// The client may close early (a streamed object's metadata read stops
	// after its prefix); a failed write then ends the copy.
	_, _ = io.CopyN(w, &alphabetReader{offset: start}, end-start+1)
}

func (f *fakeS3Object) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.gets...)
}

// alphabetReader yields fakeS3Object's bytes from offset on without holding
// them.
type alphabetReader struct{ offset int64 }

func (a *alphabetReader) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = 'a' + byte((a.offset+int64(i))%26)
	}
	a.offset += int64(len(p))
	return len(p), nil
}

func TestS3OriginStreamsAnObjectPastTheBound(t *testing.T) {
	store := &fakeS3Object{size: maxOriginObjectBytes + 1, tag: `"5d41402abc4b2a76b9719d911017c592-5"`, contentType: "text/plain"}
	origin := newTestS3Origin(t, store)
	obj, err := origin.Get(t.Context(), "site/rev-1/big.txt")
	if err != nil {
		t.Fatalf("Get = %v, want the streamed object", err)
	}
	if obj.Body != nil || obj.Open == nil {
		t.Fatalf("Get returned a %d-byte body (Open set: %t), want no body and an opener", len(obj.Body), obj.Open != nil)
	}
	if obj.Size != maxOriginObjectBytes+1 || obj.StoreETag != store.tag {
		t.Errorf("Size, StoreETag = %d, %q, want %d, %q", obj.Size, obj.StoreETag, maxOriginObjectBytes+1, store.tag)
	}
	if obj.ContentType != "text/plain; charset=utf-8" {
		t.Errorf("ContentType = %q, want UTF-8 declared from the valid text it began with", obj.ContentType)
	}

	body, err := obj.Open(t.Context(), 1000, 1099)
	if err != nil {
		t.Fatalf("Open(1000, 1099) = %v", err)
	}
	got, err := io.ReadAll(body)
	_ = body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, store.bytes(1000, 1099)) {
		t.Errorf("Open(1000, 1099) read %q, want bytes 1000-1099", got)
	}
	reqs := store.requests()
	if len(reqs) != 2 || reqs[0] != "|" || reqs[1] != "bytes=1000-1099|"+store.tag {
		t.Errorf("store GETs (Range|If-Match) = %q, want the metadata GET then only the range, held to the tag", reqs)
	}
}

// Head reads an object past the bound by its metadata alone: one HEAD, then
// only the ranges its responses send. An identity text type that names no
// charset has its first utf8PrefixBytes read in one ranged request, held to
// the tag, to declare UTF-8 as Get does; a declared charset, a binary type
// and a stored variant's encoded bytes need none.
func TestS3OriginHeadReadsALargeObjectByItsMetadata(t *testing.T) {
	const tag = `"5d41402abc4b2a76b9719d911017c592-7"`
	modified := time.Date(2026, time.December, 20, 9, 30, 0, 0, time.UTC)
	for _, tc := range []struct {
		name, contentType, encoding, want string
		sniff                             bool
	}{
		{name: "binary", contentType: "video/mp4", want: "video/mp4"},
		{name: "text without a charset", contentType: "text/plain", want: "text/plain; charset=utf-8", sniff: true},
		{name: "text with a charset", contentType: "text/plain; charset=iso-8859-1", want: "text/plain; charset=iso-8859-1"},
		{name: "a stored variant", contentType: "text/plain", encoding: "br", want: "text/plain"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeS3Object{size: maxOriginObjectBytes + 1, tag: tag, contentType: tc.contentType, contentEncoding: tc.encoding, lastModified: modified}
			obj, err := newTestS3Origin(t, store).Head(t.Context(), "site/rev-1/big.txt")
			if err != nil {
				t.Fatal(err)
			}
			if obj.Body != nil || obj.Open == nil || obj.Size != maxOriginObjectBytes+1 || obj.StoreETag != tag || !obj.LastModified.Equal(modified) {
				t.Fatalf("Head = %d-byte body, opener %t, size %d, tag %q, modified %v; want the streamed object's metadata",
					len(obj.Body), obj.Open != nil, obj.Size, obj.StoreETag, obj.LastModified)
			}
			if obj.ContentType != tc.want {
				t.Errorf("ContentType = %q, want %q", obj.ContentType, tc.want)
			}
			want := []string{"HEAD"}
			if tc.sniff {
				want = append(want, fmt.Sprintf("bytes=0-%d|%s", utf8PrefixBytes-1, tag))
			}
			if reqs := store.requests(); !slices.Equal(reqs, want) {
				t.Errorf("store requests = %q, want %q", reqs, want)
			}
			body, err := obj.Open(t.Context(), 26, 30)
			if err != nil {
				t.Fatal(err)
			}
			got, _ := io.ReadAll(body)
			_ = body.Close()
			if string(got) != "abcde" {
				t.Errorf("Open(26, 30) read %q, want the object's bytes", got)
			}
		})
	}
}

// An object Head finds within the bound after all is read whole by Get, so
// only an object past the bound streams; a missing one is ErrNotFound.
func TestS3OriginHeadReadsAnObjectWithinTheBoundWhole(t *testing.T) {
	store := &fakeS3Object{size: 64, tag: `"small"`, contentType: "application/octet-stream"}
	origin := newTestS3Origin(t, store)
	obj, err := origin.Head(t.Context(), "site/rev-1/big.txt")
	if err != nil || obj.Open != nil || len(obj.Body) != 64 {
		t.Fatalf("Head = %d bytes (opener %t), %v; want the whole 64-byte body", len(obj.Body), obj.Open != nil, err)
	}
	if reqs := store.requests(); !slices.Equal(reqs, []string{"HEAD", "|"}) {
		t.Errorf("store requests = %q, want the HEAD, then one GET", reqs)
	}
	if _, err := origin.Head(t.Context(), "site/rev-1/missing.txt"); !errors.Is(err, ErrNotFound) {
		t.Errorf("Head(missing) = %v, want ErrNotFound", err)
	}
}

func TestS3OriginKeepsAnObjectAtTheBoundBuffered(t *testing.T) {
	store := &fakeS3Object{size: maxOriginObjectBytes, tag: `"at-bound"`, contentType: "application/octet-stream"}
	obj, err := newTestS3Origin(t, store).Get(t.Context(), "site/rev-1/big.txt")
	if err != nil {
		t.Fatal(err)
	}
	if obj.Open != nil || len(obj.Body) != maxOriginObjectBytes {
		t.Fatalf("Get returned %d bytes (Open set: %t), want the whole %d-byte body and no opener", len(obj.Body), obj.Open != nil, maxOriginObjectBytes)
	}
	if !bytes.Equal(obj.Body[:52], store.bytes(0, 51)) {
		t.Errorf("body begins %q, want the object's bytes", obj.Body[:52])
	}
}

func TestS3OriginOpenRefusesOtherBytes(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*fakeS3Object)
		want  string
	}{
		{name: "store ignores the range", setup: func(f *fakeS3Object) { f.ignoreRange = true }, want: "the store sent"},
		{name: "object replaced", setup: func(f *fakeS3Object) { f.tag = `"replaced"` }, want: "PreconditionFailed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			store := &fakeS3Object{size: maxOriginObjectBytes + 10, tag: `"original"`, contentType: "video/mp4"}
			origin := newTestS3Origin(t, store)
			obj, err := origin.Get(t.Context(), "site/rev-1/big.txt")
			if err != nil {
				t.Fatal(err)
			}
			tc.setup(store)
			if body, err := obj.Open(t.Context(), 0, 9); err == nil {
				_ = body.Close()
				t.Fatal("Open succeeded, want it to refuse bytes other than the range of the object described")
			} else if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Open = %v, want an error naming %q", err, tc.want)
			}
		})
	}
}

// A multipart answer of a streamed object reads each span of the store as a
// single range does (w6/216): a ranged GET held to the tag with If-Match. So
// an object replaced between two parts cuts the response off, never sending a
// part of other bytes under the headers of the first.
func TestS3OriginReadsEachSpanOfAMultipartAnswerHeldToTheTag(t *testing.T) {
	store := &fakeS3Object{size: maxOriginObjectBytes + 1, tag: `"multipart"`, contentType: "video/mp4"}
	var mu sync.Mutex
	replaced, ranged := false, 0
	origin := newTestS3Origin(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if r.Header.Get("Range") != "" {
			ranged++
		}
		stale := replaced && ranged > 1
		mu.Unlock()
		if stale {
			r.Header.Set("If-Match", `"before-the-replace"`)
		}
		store.ServeHTTP(w, r)
	}))
	h := New(staticResolver{host: testHost, site: Site{AppID: "site", Revision: "rev-1", PlatformHost: true}}, origin, 1<<20)
	server := httptest.NewServer(h)
	t.Cleanup(server.Close)
	far := []byterange.Range{{First: 0, Last: 9}, {First: 30000000, Last: 30000009}}
	header := http.Header{"Range": {byterange.Format(far, store.size)}}

	res, body := roundTripTo(t, server.URL, http.MethodGet, "/big.txt", header)
	mediaType, params, err := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if res.StatusCode != http.StatusPartialContent || err != nil || mediaType != "multipart/byteranges" {
		t.Fatalf("GET => %d %q, want a multipart 206", res.StatusCode, res.Header.Get("Content-Type"))
	}
	parts := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	for _, r := range far {
		p, err := parts.NextPart()
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(p); !bytes.Equal(got, store.bytes(r.First, r.Last)) {
			t.Errorf("part %d-%d = %q, want the store's bytes", r.First, r.Last, got)
		}
	}
	held := func(rng string) string { return rng + "|" + store.tag }
	want := []string{"|", held("bytes=0-9"), held("bytes=30000000-30000009")}
	if got := store.requests(); !slices.Equal(got, want) {
		t.Errorf("store GETs (Range|If-Match) = %q, want the metadata GET then one GET per span, each held to the tag", got)
	}

	mu.Lock()
	replaced, ranged = true, 0
	mu.Unlock()
	req, err := http.NewRequest(http.MethodGet, server.URL+"/big.txt", nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host, req.Header = testHost, header
	// A new connection: Go's transport retries a GET whose reused
	// connection closes before the response starts, as this one does.
	transport := &http.Transport{}
	t.Cleanup(transport.CloseIdleConnections)
	if res, err := transport.RoundTrip(req); err == nil {
		got, err := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if err == nil {
			t.Fatalf("GET after the object was replaced => %d with %d bytes, want the response cut off", res.StatusCode, len(got))
		}
	}
	want = slices.Concat(want, []string{held("bytes=0-9"), `bytes=30000000-30000009|"before-the-replace"`})
	if got := store.requests(); !slices.Equal(got, want) {
		t.Errorf("store GETs (Range|If-Match) = %q, want the second span refused and nothing after it", got)
	}
	waitForNoStreams(t, h)
}

func TestS3OriginLeavesAStreamedTypeWithInvalidTextAsSent(t *testing.T) {
	store := &invalidTextStore{size: maxOriginObjectBytes + 1}
	obj, err := newTestS3Origin(t, store).Get(context.Background(), "site/rev-1/big.txt")
	if err != nil {
		t.Fatal(err)
	}
	if obj.ContentType != "text/plain" {
		t.Errorf("ContentType = %q, want text/plain as stored: its first bytes are not UTF-8", obj.ContentType)
	}
}

// invalidTextStore serves a text/plain object that begins with Latin-1 bytes.
type invalidTextStore struct{ size int64 }

func (s *invalidTextStore) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain")
	w.Header().Set("Content-Length", strconv.FormatInt(s.size, 10))
	_, _ = w.Write([]byte("caf\xe9 "))
	_, _ = io.CopyN(w, &alphabetReader{}, s.size-5)
}

func TestValidUTF8PrefixDropsOnlyACutRune(t *testing.T) {
	for in, want := range map[string]string{
		"plain":             "plain",
		"caf\xc3\xa9":       "caf\xc3\xa9",
		"caf\xc3":           "caf",
		"\xe2\x82":          "",
		"x\xf0\x9f\x98":     "x",
		"x\xf0\x9f\x98\x80": "x\xf0\x9f\x98\x80",
		"bad\xff":           "bad\xff",
	} {
		if got := string(validUTF8Prefix([]byte(in))); got != want {
			t.Errorf("validUTF8Prefix(%q) = %q, want %q", in, got, want)
		}
	}
}
