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

package staticpublish

import (
	"crypto/md5"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeStore is an in-memory S3 endpoint, path-style, for one bucket. It
// answers the requests static-publish makes, computes ETags as S3 does (the
// MD5 of a body, or of a multipart upload's part MD5s with "-N"), pages its
// listings pageSize keys at a time, and logs every request as
// "<OP> <key>".
type fakeStore struct {
	bucket   string
	pageSize int

	mu      sync.Mutex
	objects map[string]*fakeObject
	uploads map[string]*fakeUpload
	nextID  int
	log     []string
	headers []http.Header
	fail    func(op, key string) bool
}

type fakeObject struct {
	body         []byte
	contentType  string
	etag         string
	encodingSent bool
}

type fakeUpload struct {
	key         string
	contentType string
	parts       map[int][]byte
}

func newFakeStore(t *testing.T) (*fakeStore, *httptest.Server) {
	t.Helper()
	f := &fakeStore{bucket: "bex-static", pageSize: 2, objects: map[string]*fakeObject{}, uploads: map[string]*fakeUpload{}}
	server := httptest.NewServer(f)
	t.Cleanup(server.Close)
	return f, server
}

// seed stores body as key, as a single PUT would, typed contentType.
func (f *fakeStore) seed(key, contentType string, body []byte) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.objects[key] = &fakeObject{body: body, contentType: contentType, etag: md5ETag(body)}
}

// seedParts stores body as key as a multipart upload in parts of size would.
func (f *fakeStore) seedParts(key, contentType string, body []byte, size int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var parts [][]byte
	for off := 0; off < len(body); off += size {
		parts = append(parts, body[off:min(off+size, len(body))])
	}
	f.objects[key] = &fakeObject{body: body, contentType: contentType, etag: multipartETag(parts)}
}

func (f *fakeStore) object(key string) *fakeObject {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.objects[key]
}

// keys lists the stored keys under prefix, sorted.
func (f *fakeStore) keys(prefix string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var keys []string
	for k := range f.objects {
		if strings.HasPrefix(k, prefix) {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	return keys
}

func (f *fakeStore) requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log)
}

func md5ETag(body []byte) string {
	sum := md5.Sum(body)
	return `"` + hex.EncodeToString(sum[:]) + `"`
}

func multipartETag(parts [][]byte) string {
	var sums []byte
	for _, p := range parts {
		sum := md5.Sum(p)
		sums = append(sums, sum[:]...)
	}
	sum := md5.Sum(sums)
	return fmt.Sprintf(`"%s-%d"`, hex.EncodeToString(sum[:]), len(parts))
}

// operation names the S3 operation r makes.
func operation(r *http.Request) string {
	q := r.URL.Query()
	copied := r.Header.Get("X-Amz-Copy-Source") != ""
	switch r.Method {
	case http.MethodGet:
		if q.Get("list-type") == "2" {
			return "LIST"
		}
		return "GET"
	case http.MethodHead:
		return "HEAD"
	case http.MethodPut:
		switch {
		case q.Has("uploadId") && copied:
			return "PARTCOPY"
		case q.Has("uploadId"):
			return "PART"
		case copied:
			return "COPY"
		}
		return "PUT"
	case http.MethodPost:
		if q.Has("uploads") {
			return "CREATE"
		}
		return "COMPLETE"
	case http.MethodDelete:
		if q.Has("uploadId") {
			return "ABORT"
		}
		return "DELETE"
	}
	return ""
}

func (f *fakeStore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	key, ok := strings.CutPrefix(r.URL.Path, "/"+f.bucket)
	op := operation(r)
	if !ok || op == "" {
		http.Error(w, "unsupported", http.StatusNotImplemented)
		return
	}
	key = strings.TrimPrefix(key, "/")
	if op == "LIST" {
		key = r.URL.Query().Get("prefix")
	}
	body, _ := io.ReadAll(r.Body)
	f.mu.Lock()
	defer f.mu.Unlock()
	f.log = append(f.log, op+" "+key)
	f.headers = append(f.headers, r.Header.Clone())
	if f.fail != nil && f.fail(op, key) {
		w.WriteHeader(http.StatusForbidden)
		_, _ = io.WriteString(w, `<Error><Code>AccessDenied</Code><Message>Access Denied</Message></Error>`)
		return
	}
	map[string]func(http.ResponseWriter, *http.Request, string, []byte){
		"LIST": func(w http.ResponseWriter, r *http.Request, key string, _ []byte) {
			f.list(w, key, r.URL.Query().Get("continuation-token"))
		},
		"GET": f.get, "HEAD": f.get, "PUT": f.put, "COPY": f.copyObject, "CREATE": f.create,
		"PART": f.part, "PARTCOPY": f.part, "COMPLETE": f.complete,
		"ABORT": func(w http.ResponseWriter, r *http.Request, _ string, _ []byte) {
			delete(f.uploads, r.URL.Query().Get("uploadId"))
			w.WriteHeader(http.StatusNoContent)
		},
		"DELETE": func(w http.ResponseWriter, _ *http.Request, key string, _ []byte) {
			delete(f.objects, key)
			w.WriteHeader(http.StatusNoContent)
		},
	}[op](w, r, key, body)
}

func (f *fakeStore) get(w http.ResponseWriter, r *http.Request, key string, _ []byte) {
	o := f.objects[key]
	if o == nil {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `<Error><Code>NoSuchKey</Code></Error>`)
		return
	}
	w.Header().Set("Content-Type", o.contentType)
	w.Header().Set("ETag", o.etag)
	w.Header().Set("Last-Modified", time.Now().UTC().Format(http.TimeFormat))
	w.Header().Set("Content-Length", strconv.Itoa(len(o.body)))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodGet {
		_, _ = w.Write(o.body)
	}
}

func (f *fakeStore) put(w http.ResponseWriter, r *http.Request, key string, body []byte) {
	_, encoded := r.Header["Content-Encoding"]
	o := &fakeObject{body: body, contentType: r.Header.Get("Content-Type"), etag: md5ETag(body), encodingSent: encoded}
	f.objects[key] = o
	w.Header().Set("ETag", o.etag)
}

func (f *fakeStore) copyObject(w http.ResponseWriter, r *http.Request, key string, _ []byte) {
	src, ok := f.source(w, r.Header.Get("X-Amz-Copy-Source"))
	if !ok {
		return
	}
	if r.Header.Get("X-Amz-Metadata-Directive") != "COPY" {
		http.Error(w, "want metadata directive COPY", http.StatusBadRequest)
		return
	}
	o := &fakeObject{body: slices.Clone(src.body), contentType: src.contentType, etag: md5ETag(src.body)}
	f.objects[key] = o
	_, _ = fmt.Fprintf(w, `<CopyObjectResult><ETag>%s</ETag></CopyObjectResult>`, o.etag)
}

func (f *fakeStore) create(w http.ResponseWriter, r *http.Request, key string, _ []byte) {
	f.nextID++
	id := strconv.Itoa(f.nextID)
	f.uploads[id] = &fakeUpload{key: key, contentType: r.Header.Get("Content-Type"), parts: map[int][]byte{}}
	_, _ = fmt.Fprintf(w, `<InitiateMultipartUploadResult><Bucket>%s</Bucket><Key>%s</Key><UploadId>%s</UploadId>`+
		`</InitiateMultipartUploadResult>`, f.bucket, key, id)
}

// part stores an UploadPart's body, or an UploadPartCopy's range of its
// source.
func (f *fakeStore) part(w http.ResponseWriter, r *http.Request, _ string, body []byte) {
	q := r.URL.Query()
	up := f.uploads[q.Get("uploadId")]
	n, _ := strconv.Atoi(q.Get("partNumber"))
	if up == nil || n < 1 {
		http.Error(w, "no such upload", http.StatusNotFound)
		return
	}
	data := body
	copied := r.Header.Get("X-Amz-Copy-Source") != ""
	if copied {
		src, ok := f.source(w, r.Header.Get("X-Amz-Copy-Source"))
		if !ok {
			return
		}
		var from, to int
		if _, err := fmt.Sscanf(r.Header.Get("X-Amz-Copy-Source-Range"), "bytes=%d-%d", &from, &to); err != nil ||
			to >= len(src.body) || from > to {
			http.Error(w, "bad range", http.StatusBadRequest)
			return
		}
		data = slices.Clone(src.body[from : to+1])
	}
	up.parts[n] = data
	if copied {
		_, _ = fmt.Fprintf(w, `<CopyPartResult><ETag>%s</ETag></CopyPartResult>`, md5ETag(data))
		return
	}
	w.Header().Set("ETag", md5ETag(data))
}

func (f *fakeStore) complete(w http.ResponseWriter, r *http.Request, _ string, body []byte) {
	id := r.URL.Query().Get("uploadId")
	up := f.uploads[id]
	var done struct {
		Parts []struct {
			ETag       string
			PartNumber int
		} `xml:"Part"`
	}
	if up == nil || xml.Unmarshal(body, &done) != nil {
		http.Error(w, "bad complete", http.StatusBadRequest)
		return
	}
	parts := make([][]byte, 0, len(done.Parts))
	var all []byte
	for i, p := range done.Parts {
		data, ok := up.parts[p.PartNumber]
		if !ok || p.PartNumber != i+1 || p.ETag != md5ETag(data) {
			http.Error(w, "bad part", http.StatusBadRequest)
			return
		}
		parts = append(parts, data)
		all = append(all, data...)
	}
	o := &fakeObject{body: all, contentType: up.contentType, etag: multipartETag(parts)}
	f.objects[up.key] = o
	delete(f.uploads, id)
	_, _ = fmt.Fprintf(w, `<CompleteMultipartUploadResult><Key>%s</Key><ETag>%s</ETag></CompleteMultipartUploadResult>`, up.key, o.etag)
}

// source resolves an x-amz-copy-source, which must be URL-encoded: only
// unreserved bytes, slashes and escapes.
func (f *fakeStore) source(w http.ResponseWriter, header string) (*fakeObject, bool) {
	for _, c := range []byte(header) {
		if (c < 'A' || c > 'Z') && (c < 'a' || c > 'z') && (c < '0' || c > '9') && strings.IndexByte("-._~/%", c) < 0 {
			http.Error(w, "copy source is not URL-encoded", http.StatusBadRequest)
			return nil, false
		}
	}
	decoded, err := url.PathUnescape(header)
	key, ok := strings.CutPrefix(decoded, f.bucket+"/")
	if err != nil || !ok || f.objects[key] == nil {
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `<Error><Code>NoSuchKey</Code></Error>`)
		return nil, false
	}
	return f.objects[key], true
}

// list answers a ListObjectsV2 page: pageSize keys from after the token.
func (f *fakeStore) list(w http.ResponseWriter, prefix, token string) {
	var keys []string
	for k := range f.objects {
		if strings.HasPrefix(k, prefix) && k > token {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	truncated := len(keys) > f.pageSize
	if truncated {
		keys = keys[:f.pageSize]
	}
	var b strings.Builder
	b.WriteString(`<ListBucketResult><Name>` + f.bucket + `</Name><Prefix>` + xmlText(prefix) + `</Prefix>`)
	for _, k := range keys {
		fmt.Fprintf(&b, `<Contents><Key>%s</Key><Size>%d</Size><ETag>%s</ETag></Contents>`, xmlText(k), len(f.objects[k].body), xmlText(f.objects[k].etag))
	}
	fmt.Fprintf(&b, `<KeyCount>%d</KeyCount><IsTruncated>%t</IsTruncated>`, len(keys), truncated)
	if truncated {
		b.WriteString(`<NextContinuationToken>` + xmlText(keys[len(keys)-1]) + `</NextContinuationToken>`)
	}
	b.WriteString(`</ListBucketResult>`)
	w.Header().Set("Content-Type", "application/xml")
	_, _ = io.WriteString(w, b.String())
}

func xmlText(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
