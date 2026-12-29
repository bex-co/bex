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

package s3gw

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // S3 ETags are MD5, not a security use
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage/fakes3"
)

// copyRig is a workspace with the bucket src and the bucket dst, and the two calls that copy
// from one to the other.
type copyRig struct {
	*pgRig
	k        testKey
	fake     *fakes3.Server
	src, dst string // their key prefixes at the store
	upload   string // the open upload that a part copy writes to
}

func newCopyRig(t *testing.T) *copyRig {
	p := newWideRig(t)
	c := &copyRig{pgRig: p, k: p.newKey(objectstorage.KeyPermissionReadWrite, 0), fake: p.Fakes[objectstorage.Oregon]}
	c.src, c.dst = p.bucket("src", objectstorage.Oregon), p.bucket("dst", objectstorage.Oregon)
	c.upload = p.createUpload(c.k, "dst", "parts")
	return c
}

func (c *copyRig) setSource(body []byte) {
	c.fake.Put(objectstorage.Oregon.Bucket(), c.src+"o", body)
}

// changeOnce makes the source body once, after bex has judged it and before the store copies it.
func (c *copyRig) changeOnce(body []byte) {
	c.fake.SetBeforeCopy(func() {
		c.fake.SetBeforeCopy(nil)
		c.setSource(body)
	})
}

// copied is what a copy left behind: its size, and what bex counted for it.
type copied struct{ size, counted int64 }

// copyCall is a call that copies /src/o, sent with one more header or with "", and what it
// left behind.
type copyCall struct {
	send func(header, value string) (*httptest.ResponseRecorder, errorDoc)
	left func() copied
}

// partCopyQuirk is UploadPartCopy at a store that does not compare the source's ETag on that
// call, as Wasabi does not. A try that met another version leaves its part, and bex counts it.
const partCopyQuirk = "UploadPartCopy, ETag not compared"

var copyCalls = []string{"CopyObject", "UploadPartCopy", partCopyQuirk}

func (c *copyRig) calls() map[string]copyCall {
	send := func(target string) func(header, value string) (*httptest.ResponseRecorder, errorDoc) {
		return func(header, value string) (*httptest.ResponseRecorder, errorDoc) {
			return c.do(c.signed(c.k, "PUT", target, nil, func(r *http.Request) {
				r.ContentLength = 0
				r.Header.Set("x-amz-copy-source", "/src/o")
				if header != "" {
					r.Header.Set(header, value)
				}
			}))
		}
	}
	part := copyCall{send("/dst/parts?partNumber=1&uploadId=" + c.upload), func() copied {
		var left copied
		left.size = c.fake.PartSize(c.uploadWasabiID(c.upload), 1)
		for _, part := range c.listParts(c.k, "dst", "parts", c.upload).Parts {
			left.counted += part.Size
		}
		return left
	}}
	return map[string]copyCall{
		"CopyObject": {send("/dst/copy"), func() copied {
			body, _ := c.stored(objectstorage.Oregon, c.dst, "copy")
			counted, _, err := c.PG.ObjectStorageWriteTotals(context.Background(), c.ws, string(objectstorage.Oregon))
			if err != nil {
				c.t.Fatal(err)
			}
			return copied{int64(len(body)), counted}
		}},
		"UploadPartCopy": part,
		partCopyQuirk: {func(header, value string) (*httptest.ResponseRecorder, errorDoc) {
			c.fake.SetPartCopyQuirk(true)
			defer c.fake.SetPartCopyQuirk(false)
			return part.send(header, value)
		}, part.left},
	}
}

// md5Of is the ETag of an object put in one request, without its quotes.
func md5Of(body []byte) string { return fmt.Sprintf("%x", md5.Sum(body)) } //nolint:gosec // S3 ETags are MD5

func TestACopyOfASourceThatChangesIsJudgedByTheVersionItCopies(t *testing.T) {
	before, after := []byte("before"), bytes.Repeat([]byte("after"), 1000)
	// The first version is of 2020 and the second of now.
	const between = "Fri, 01 Jan 2021 00:00:00 GMT"
	for _, op := range copyCalls {
		for _, tc := range []struct {
			name, header, value string
			status              int
		}{
			{"no condition", "", "", 200},
			{"If-Match of the first version", "x-amz-copy-source-if-match", `"` + md5Of(before) + `"`, 412},
			{"If-Match of any", "x-amz-copy-source-if-match", "*", 200},
			{"If-None-Match of a third version", "x-amz-copy-source-if-none-match", `"00000000000000000000000000000000"`, 200},
			{"If-None-Match of the second version", "x-amz-copy-source-if-none-match", `"` + md5Of(after) + `"`, 412},
			{"If-Modified-Since an earlier date", "x-amz-copy-source-if-modified-since", "Wed, 01 Jan 2014 00:00:00 GMT", 200},
			{"If-Unmodified-Since a later date", "x-amz-copy-source-if-unmodified-since", "Fri, 01 Jan 2100 00:00:00 GMT", 200},
			{"If-Unmodified-Since a date between the two", "x-amz-copy-source-if-unmodified-since", between, 412},
		} {
			t.Run(op+"/"+tc.name, func(t *testing.T) {
				c := newCopyRig(t)
				call := c.calls()[op]
				c.setSource(before)
				c.fake.SetLastModified(objectstorage.Oregon.Bucket(), c.src+"o", time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC))
				c.changeOnce(after)
				rec, doc := call.send(tc.header, tc.value)
				if rec.Code != tc.status || (tc.status == 412 && doc.Code != "PreconditionFailed") {
					t.Fatalf("%s = %d %q, want %d", op, rec.Code, doc.Code, tc.status)
				}
				want := copied{}
				switch {
				case tc.status == 200:
					want = copied{int64(len(after)), int64(len(after))}
					if !strings.Contains(rec.Body.String(), md5Of(after)) {
						t.Errorf("%s did not copy the second version whole: %s", op, rec.Body)
					}
				case op == partCopyQuirk:
					want = copied{int64(len(before)), int64(len(before))}
				}
				if got := call.left(); got != want {
					t.Errorf("%s left %+v, want %+v", op, got, want)
				}
			})
		}
	}
}

func TestAPartCopyOfASourceThatShrinksIsJudgedByTheVersionItCopies(t *testing.T) {
	before := payload(5000)
	for _, op := range []string{"UploadPartCopy", partCopyQuirk} {
		for _, tc := range []struct {
			name, rng string
			after     []byte
			status    int
			code      string
			size      int64 // of the part
		}{
			{"the whole source", "", []byte("after"), 200, "", 5},
			{"the whole source, now empty", "", nil, 200, "", 0},
			{"a range inside both versions", "bytes=0-3", []byte("after"), 200, "", 4},
			{"a range to the end", "bytes=2-", []byte("after"), 200, "", 3},
			{"a range that now ends past the source", "bytes=0-4999", []byte("after"), 400, "InvalidArgument", 0},
			{"a range that now starts past the source", "bytes=4000-4999", []byte("after"), 416, "InvalidRange", 0},
			{"a range of a source that is now empty", "bytes=0-3", nil, 416, "InvalidRange", 0},
		} {
			t.Run(op+"/"+tc.name, func(t *testing.T) {
				c := newCopyRig(t)
				call := c.calls()[op]
				c.setSource(before)
				c.changeOnce(tc.after)
				rec, doc := call.send(rangeHeader(tc.rng))
				if rec.Code != tc.status || doc.Code != tc.code {
					t.Fatalf("a part copy = %d %q, want %d %q", rec.Code, doc.Code, tc.status, tc.code)
				}
				got := call.left()
				if tc.status == 200 && got != (copied{tc.size, tc.size}) {
					t.Errorf("a part copy left %+v, want %d bytes", got, tc.size)
				}
				if got.size > got.counted {
					t.Errorf("a part copy left %d bytes and counted %d", got.size, got.counted)
				}
			})
		}
	}
}

// rangeHeader is x-amz-copy-source-range with rng, or no header for "".
func rangeHeader(rng string) (header, value string) {
	if rng == "" {
		return "", ""
	}
	return "x-amz-copy-source-range", rng
}

func TestACopyOfASourceThatGrowsIsHeldToTheQuotaByItsNewSize(t *testing.T) {
	for _, op := range copyCalls {
		t.Run(op, func(t *testing.T) {
			c := newCopyRig(t)
			call := c.calls()[op]
			b, err := c.Svc.GetBucket(context.Background(), c.ws, "dst")
			if err != nil {
				t.Fatal(err)
			}
			// The last sweep saw the workspace 1,000 bytes under its cap.
			c.observeUsage(objectstorage.Oregon, b.ID, objectstorage.MaxWorkspaceBytes-1000, 5, time.Now().Add(-time.Minute))
			c.setSource(payload(10))
			c.changeOnce(payload(1001))
			if rec, doc := call.send("", ""); rec.Code != 403 || doc.Code != "QuotaExceeded" {
				t.Errorf("%s of a source that outgrew the quota = %d %q, want 403 QuotaExceeded", op, rec.Code, doc.Code)
			}
			want := copied{}
			if op == partCopyQuirk {
				want = copied{10, 10}
			}
			if got := call.left(); got != want {
				t.Errorf("a refused %s left %+v, want %+v", op, got, want)
			}
			if n, objects := c.Svc.InflightForTest(c.ws, objectstorage.Oregon); n != 0 || objects != 0 {
				t.Errorf("a refused %s still holds %d bytes of %d objects", op, n, objects)
			}
		})
	}
}

func TestACopyOfASourceThatKeepsChangingIsSlowDown(t *testing.T) {
	for _, op := range copyCalls {
		t.Run(op, func(t *testing.T) {
			c := newCopyRig(t)
			call := c.calls()[op]
			c.setSource(payload(1))
			sent := 0
			c.fake.SetBeforeCopy(func() {
				sent++
				c.setSource(payload(1 + sent))
			})
			// SlowDown and no other 5xx: clients retry it and S3GatewayServerErrors leaves it out.
			if rec, doc := call.send("", ""); rec.Code != 503 || doc.Code != "SlowDown" {
				t.Errorf("%s = %d %q, want 503 SlowDown", op, rec.Code, doc.Code)
			}
			want := copied{}
			if op == partCopyQuirk {
				want = copied{3, 3} // the third try was judged by 3 bytes
			}
			if got := call.left(); got != want || sent != 3 {
				t.Errorf("%s left %+v after %d tries, want %+v after 3", op, got, sent, want)
			}
			c.fake.SetBeforeCopy(nil)
			if rec, doc := call.send("", ""); rec.Code != 200 {
				t.Errorf("%s once the source is still = %d %q, want 200", op, rec.Code, doc.Code)
			}
			if got := call.left(); got != (copied{4, 4}) {
				t.Errorf("%s once the source is still left %+v, want its 4 bytes", op, got)
			}
		})
	}
}

func TestAnEmptyObjectCopies(t *testing.T) {
	c := newCopyRig(t)
	c.setSource(nil)
	for op, call := range c.calls() {
		if rec, doc := call.send("", ""); rec.Code != 200 {
			t.Errorf("%s of an empty object = %d %q, want 200", op, rec.Code, doc.Code)
		}
	}
	if _, ok := c.stored(objectstorage.Oregon, c.dst, "copy"); !ok {
		t.Error("the copy of an empty object is not stored")
	}
	parts := c.listParts(c.k, "dst", "parts", c.upload).Parts
	if len(parts) != 1 || parts[0].Size != 0 {
		t.Fatalf("the part copied from an empty object is %+v, want one of 0 bytes", parts)
	}
	// No range names the bytes of an empty source, so the part is not a copy at the store.
	for _, r := range c.fake.Requests() {
		if r.Header.Get("X-Amz-Copy-Source") != "" && r.Query.Has("partNumber") {
			t.Errorf("a part of an empty object was copied with the range %q, want it written", r.Header.Get("X-Amz-Copy-Source-Range"))
		}
	}
	if rec, doc := c.complete(c.k, "dst", "parts", c.upload, partRef{1, parts[0].ETag}); rec.Code != 200 {
		t.Errorf("complete = %d %q, want 200", rec.Code, doc.Code)
	}
	if got, ok := c.stored(objectstorage.Oregon, c.dst, "parts"); !ok || len(got) != 0 {
		t.Errorf("the object of an empty part has %d bytes (stored: %v), want 0", len(got), ok)
	}
}
