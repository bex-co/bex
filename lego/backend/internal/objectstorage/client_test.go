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

package objectstorage_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakes3"
)

const testBucket = "bex-objects-oregon"

func newTestStore(t *testing.T) (objectstorage.Store, *fakes3.Server) {
	t.Helper()
	fake := fakes3.New(testBucket)
	t.Cleanup(fake.Close)
	store := objectstorage.NewStore(objectstorage.Config{
		Endpoint: fake.URL, Region: "us-west-1", Bucket: testBucket, AccessKey: "AKIATEST", SecretKey: "secret", MaxAttempts: 1,
	})
	return store, fake
}

func TestRegionConfigUsesTheProductionConstants(t *testing.T) {
	cfg := objectstorage.Frankfurt.Config("ak", "sk")
	if cfg.Endpoint != "https://s3.eu-central-2.wasabisys.com" || cfg.Region != "eu-central-2" || cfg.Bucket != "bex-objects-frankfurt" ||
		cfg.AccessKey != "ak" || cfg.SecretKey != "sk" {
		t.Fatalf("Config = %+v", cfg)
	}
}

func TestPresignPutSignsContentLength(t *testing.T) {
	store, _ := newTestStore(t)
	raw, err := store.PresignPut(context.Background(), "tea-x/obk-y/cat.jpg", 1234, objectstorage.PresignTTL)
	if err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	signed := strings.Split(u.Query().Get("X-Amz-SignedHeaders"), ";")
	if !contains(signed, "content-length") {
		t.Fatalf("a presigned PUT must sign content-length so the upload cannot exceed what was reserved; signed headers = %v (url %s)", signed, raw)
	}
	if got := u.Query().Get("X-Amz-Expires"); got != "900" {
		t.Fatalf("X-Amz-Expires = %q, want 900 (15 minutes)", got)
	}
	if !strings.HasSuffix(u.Path, "/"+testBucket+"/tea-x/obk-y/cat.jpg") {
		t.Fatalf("path = %q: want the path-style bucket and the full key", u.Path)
	}
}

func contains(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

func TestPresignedPutThenGetRoundTripsThroughTheStore(t *testing.T) {
	store, fake := newTestStore(t)
	ctx := context.Background()
	body := []byte("hello object storage")
	putURL, err := store.PresignPut(ctx, "tea-x/obk-y/dir/a.txt", int64(len(body)), time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPut, putURL, bytes.NewReader(body))
	req.Header.Set("Content-Type", "text/plain")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != http.StatusOK {
		t.Fatalf("PUT to the presigned URL = %v, %v", resp, err)
	}
	if got, ok := fake.Get(testBucket, "tea-x/obk-y/dir/a.txt"); !ok || !bytes.Equal(got, body) {
		t.Fatalf("stored body = %q, %v", got, ok)
	}

	getURL, err := store.PresignGet(ctx, "tea-x/obk-y/dir/a.txt", time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(getURL, "response-content-disposition=attachment") {
		t.Fatalf("a presigned GET must pin content-disposition: attachment, got %s", getURL)
	}
	resp, err := http.Get(getURL)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	if !bytes.Equal(got, body) || resp.Header.Get("Content-Disposition") != "attachment" {
		t.Fatalf("GET = %q with disposition %q", got, resp.Header.Get("Content-Disposition"))
	}
}

func TestHead(t *testing.T) {
	store, fake := newTestStore(t)
	fake.Put(testBucket, "tea-x/obk-y/a", []byte("12345"))
	info, err := store.Head(context.Background(), "tea-x/obk-y/a")
	if err != nil || info.Size != 5 || info.Key != "tea-x/obk-y/a" || info.ETag == "" {
		t.Fatalf("Head = %+v, %v", info, err)
	}
	if _, err := store.Head(context.Background(), "tea-x/obk-y/missing"); !errors.Is(err, objectstorage.ErrObjectNotFound) {
		t.Fatalf("Head of a missing key = %v, want ErrObjectNotFound", err)
	}
}

// copies are the store's two copies of src to other keys.
func copies(store objectstorage.Store, src objectstorage.ObjectInfo, uploadID string) map[string]func() (objectstorage.CopyResult, error) {
	return map[string]func() (objectstorage.CopyResult, error){
		"Copy": func() (objectstorage.CopyResult, error) {
			return store.Copy(context.Background(), src, "tea-x/obk-y/copy", nil)
		},
		"UploadPartCopy": func() (objectstorage.CopyResult, error) {
			return store.UploadPartCopy(context.Background(), src, "tea-x/obk-y/parts", uploadID, 1, 0, src.Size)
		},
	}
}

func TestACopyTakesTheVersionHeadDescribed(t *testing.T) {
	store, fake := newTestStore(t)
	ctx := context.Background()
	fake.Put(testBucket, "tea-x/obk-y/a", []byte("12345"))
	src, err := store.Head(ctx, "tea-x/obk-y/a")
	if err != nil {
		t.Fatal(err)
	}
	upload, err := store.CreateMultipart(ctx, "tea-x/obk-y/parts", objectstorage.ObjectHeaders{})
	if err != nil {
		t.Fatal(err)
	}
	for name, copyOf := range copies(store, src, upload) {
		if res, err := copyOf(); err != nil || res.ETag != src.ETag {
			t.Errorf("%s = %+v, %v, want the source's ETag %s", name, res, err, src.ETag)
		}
		reqs := fake.Requests()
		if got := reqs[len(reqs)-1].Header.Get("X-Amz-Copy-Source-If-Match"); got != src.ETag {
			t.Errorf("%s names the version %q, want %q", name, got, src.ETag)
		}
	}
	fake.Put(testBucket, "tea-x/obk-y/a", []byte("another"))
	for name, copyOf := range copies(store, src, upload) {
		if _, err := copyOf(); !errors.Is(err, objectstorage.ErrCopySourceChanged) {
			t.Errorf("%s of a version that is gone = %v, want ErrCopySourceChanged", name, err)
		}
	}
	// Without an ETag there is no version to name, so nothing is sent.
	src.ETag = ""
	sent := len(fake.Requests())
	for name, copyOf := range copies(store, src, upload) {
		if _, err := copyOf(); err == nil || errors.Is(err, objectstorage.ErrCopySourceChanged) {
			t.Errorf("%s of a source without an ETag = %v, want an error of its own", name, err)
		}
	}
	if got := len(fake.Requests()); got != sent {
		t.Errorf("%d requests were sent for a source without an ETag", got-sent)
	}
}

func TestAPartCopyNamesTheBytesItTakes(t *testing.T) {
	store, fake := newTestStore(t)
	ctx := context.Background()
	fake.Put(testBucket, "tea-x/obk-y/a", []byte("12345"))
	src, err := store.Head(ctx, "tea-x/obk-y/a")
	if err != nil {
		t.Fatal(err)
	}
	upload, err := store.CreateMultipart(ctx, "tea-x/obk-y/parts", objectstorage.ObjectHeaders{})
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		first, length int64
		source, rng   string // of the request; a part of no bytes is written, not copied
	}{
		{0, 5, testBucket + "/tea-x%2Fobk-y%2Fa", "bytes=0-4"},
		{2, 1, testBucket + "/tea-x%2Fobk-y%2Fa", "bytes=2-2"},
		{0, objectstorage.MaxPartBytes, testBucket + "/tea-x%2Fobk-y%2Fa", "bytes=0-5368709119"},
		{0, 0, "", ""},
	} {
		res, err := store.UploadPartCopy(ctx, src, "tea-x/obk-y/parts", upload, 1, tc.first, tc.length)
		if err != nil || res.ETag == "" || res.LastModified.IsZero() {
			t.Errorf("a copy of %d bytes from %d = %+v, %v", tc.length, tc.first, res, err)
		}
		reqs := fake.Requests()
		h := reqs[len(reqs)-1].Header
		if source, rng := h.Get("X-Amz-Copy-Source"), h.Get("X-Amz-Copy-Source-Range"); source != tc.source || rng != tc.rng {
			t.Errorf("a copy of %d bytes from %d sent the source %q and the range %q, want %q and %q", tc.length, tc.first, source, rng, tc.source, tc.rng)
		}
	}
	if _, err := store.UploadPartCopy(ctx, src, "tea-x/obk-y/parts", "gone", 1, 0, 0); !errors.Is(err, objectstorage.ErrNoSuchUpload) {
		t.Errorf("an empty part of an upload that is gone = %v, want ErrNoSuchUpload", err)
	}
}

func TestARefusalThatSaysTheSourceChangedIsRecognised(t *testing.T) {
	src := objectstorage.ObjectInfo{Key: "tea-x/obk-y/a", ETag: `"e"`, Size: 5}
	for _, tc := range []struct {
		status int
		code   string
	}{
		{412, "PreconditionFailed"}, {200, "PreconditionFailed"}, // a store may fail a copy inside a 200
		{416, "InvalidRange"}, {200, "InvalidRange"}, // the range is inside the size that Head gave
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/xml")
			w.WriteHeader(tc.status)
			_, _ = fmt.Fprintf(w, `<?xml version="1.0" encoding="UTF-8"?><Error><Code>%s</Code><Message>changed</Message></Error>`, tc.code)
		}))
		t.Cleanup(srv.Close)
		store := objectstorage.NewStore(objectstorage.Config{Endpoint: srv.URL, Region: "us-west-1", Bucket: testBucket, AccessKey: "a", SecretKey: "s", MaxAttempts: 1})
		for name, copyOf := range copies(store, src, "u") {
			if _, err := copyOf(); !errors.Is(err, objectstorage.ErrCopySourceChanged) {
				t.Errorf("%s answered %d %s = %v, want ErrCopySourceChanged", name, tc.status, tc.code, err)
			}
		}
	}
}

func TestDeleteIsIdempotent(t *testing.T) {
	store, fake := newTestStore(t)
	fake.Put(testBucket, "tea-x/obk-y/a", []byte("x"))
	for i := range 2 {
		if err := store.Delete(context.Background(), "tea-x/obk-y/a"); err != nil {
			t.Fatalf("delete #%d: %v", i+1, err)
		}
	}
	if _, ok := fake.Get(testBucket, "tea-x/obk-y/a"); ok {
		t.Fatal("object still stored")
	}
}

func TestListPagesWithStartAfter(t *testing.T) {
	store, fake := newTestStore(t)
	for i := range 7 {
		fake.Put(testBucket, fmt.Sprintf("tea-x/obk-y/k%02d", i), []byte("v"))
	}
	fake.Put(testBucket, "tea-x/obk-other/k", []byte("v"))
	fake.Put(testBucket, "tea-z/obk-y/k", []byte("v"))

	var got []string
	start := ""
	for pages := 0; ; pages++ {
		if pages > 10 {
			t.Fatal("listing does not end")
		}
		page, err := store.List(context.Background(), "tea-x/obk-y/", start, 3)
		if err != nil {
			t.Fatal(err)
		}
		for _, o := range page.Objects {
			got = append(got, o.Key)
		}
		if page.Next == "" {
			break
		}
		start = page.Next
	}
	if len(got) != 7 || got[0] != "tea-x/obk-y/k00" || got[6] != "tea-x/obk-y/k06" {
		t.Fatalf("paged keys = %v, want the seven of the prefix in order and nothing from the neighbours", got)
	}
	for _, bad := range []int{0, -1, objectstorage.ListMaxLimit + 1} {
		if _, err := store.List(context.Background(), "p/", "", bad); err == nil {
			t.Errorf("List with limit %d did not fail", bad)
		}
	}
}

func TestDeletePrefixRemovesEverythingUnderItAndNothingElse(t *testing.T) {
	store, fake := newTestStore(t)
	for i := range 2500 { // more than one 1000-key page
		fake.Put(testBucket, fmt.Sprintf("tea-x/obk-y/k%04d", i), []byte("v"))
	}
	fake.Put(testBucket, "tea-x/obk-other/keep", []byte("v"))
	fake.Put(testBucket, "tea-xx/obk-y/keep", []byte("v")) // shares a string prefix, not a path prefix
	n, err := store.DeletePrefix(context.Background(), "tea-x/")
	if err != nil || n != 2501 {
		t.Fatalf("DeletePrefix = %d, %v; want 2501", n, err)
	}
	if left := fake.Keys(testBucket, ""); len(left) != 1 || left[0] != "tea-xx/obk-y/keep" {
		t.Fatalf("left behind: %v", left)
	}
}

func TestStoreSurfacesAnUnavailableBackend(t *testing.T) {
	store, fake := newTestStore(t)
	fake.Put(testBucket, "tea-x/obk-y/a", []byte("x"))
	fake.SetDown(true)
	ctx := context.Background()
	if _, err := store.Head(ctx, "tea-x/obk-y/a"); err == nil || errors.Is(err, objectstorage.ErrObjectNotFound) {
		t.Fatalf("Head while down = %v, want a real error, not not-found", err)
	}
	if _, err := store.List(ctx, "tea-x/", "", 10); err == nil {
		t.Fatal("List while down did not fail")
	}
	if n, err := store.DeletePrefix(ctx, "tea-x/"); err == nil || n != 0 {
		t.Fatalf("DeletePrefix while down = %d, %v", n, err)
	}
	if err := store.Delete(ctx, "tea-x/obk-y/a"); err == nil {
		t.Fatal("Delete while down did not fail")
	}
	fake.SetDown(false)
	if _, err := store.Head(ctx, "tea-x/obk-y/a"); err != nil {
		t.Fatalf("Head after recovery: %v", err)
	}
}
