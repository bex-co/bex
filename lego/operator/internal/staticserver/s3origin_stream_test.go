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
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const bigObjectPath = "/bex-static/site/rev-1/big.txt"

// fakeS3Object serves one object of size bytes (byte i is 'a'+i%26) at
// bigObjectPath with tag as its ETag and lastModified as its Last-Modified,
// honoring a single closed Range and If-Match as S3 does. It records each
// GET's Range and If-Match.
type fakeS3Object struct {
	size        int64
	tag         string
	contentType string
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
	if r.Method != http.MethodGet || r.URL.Path != bigObjectPath {
		http.NotFound(w, r)
		return
	}
	rng, ifMatch := r.Header.Get("Range"), r.Header.Get("If-Match")
	f.mu.Lock()
	f.gets = append(f.gets, rng+"|"+ifMatch)
	f.mu.Unlock()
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
