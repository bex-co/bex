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
	return map[string]copyCall{
		"CopyObject": {send("/dst/copy"), func() copied {
			body, _ := c.stored(objectstorage.Oregon, c.dst, "copy")
			counted, _, err := c.PG.ObjectStorageWriteTotals(context.Background(), c.ws, string(objectstorage.Oregon))
			if err != nil {
				c.t.Fatal(err)
			}
			return copied{int64(len(body)), counted}
		}},
		"UploadPartCopy": {send("/dst/parts?partNumber=1&uploadId=" + c.upload), func() copied {
			var left copied
			left.size = c.fake.PartSize(c.uploadWasabiID(c.upload), 1)
			for _, part := range c.listParts(c.k, "dst", "parts", c.upload).Parts {
				left.counted += part.Size
			}
			return left
		}},
	}
}

func TestACopyOfASourceThatChangesIsJudgedByTheVersionItCopies(t *testing.T) {
	before, after := []byte("before"), bytes.Repeat([]byte("after"), 1000)
	// The first version is of 2020 and the second of now.
	const between = "Fri, 01 Jan 2021 00:00:00 GMT"
	etagOf := func(body []byte) string { return fmt.Sprintf(`"%x"`, md5.Sum(body)) } //nolint:gosec // S3 ETags are MD5
	for _, op := range []string{"CopyObject", "UploadPartCopy"} {
		for _, tc := range []struct {
			name, header, value string
			status              int
		}{
			{"no condition", "", "", 200},
			{"If-Match of the first version", "x-amz-copy-source-if-match", etagOf(before), 412},
			{"If-Match of any", "x-amz-copy-source-if-match", "*", 200},
			{"If-None-Match of a third version", "x-amz-copy-source-if-none-match", `"00000000000000000000000000000000"`, 200},
			{"If-None-Match of the second version", "x-amz-copy-source-if-none-match", etagOf(after), 412},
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
				if tc.status == 200 {
					want = copied{int64(len(after)), int64(len(after))}
				}
				if got := call.left(); got != want {
					t.Errorf("%s left %+v, want %+v", op, got, want)
				}
			})
		}
	}
}

func TestACopyOfASourceThatGrowsIsHeldToTheQuotaByItsNewSize(t *testing.T) {
	for _, op := range []string{"CopyObject", "UploadPartCopy"} {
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
			if got := call.left(); got != (copied{}) {
				t.Errorf("a refused %s left %+v", op, got)
			}
			if n, objects := c.Svc.InflightForTest(c.ws, objectstorage.Oregon); n != 0 || objects != 0 {
				t.Errorf("a refused %s still holds %d bytes of %d objects", op, n, objects)
			}
		})
	}
}

func TestACopyOfASourceThatKeepsChangingIsSlowDown(t *testing.T) {
	for _, op := range []string{"CopyObject", "UploadPartCopy"} {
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
			if got := call.left(); got != (copied{}) || sent != 3 {
				t.Errorf("%s left %+v after %d tries, want nothing after 3", op, got, sent)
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
	if parts := c.listParts(c.k, "dst", "parts", c.upload).Parts; len(parts) != 1 || parts[0].Size != 0 {
		t.Errorf("the part copied from an empty object is %+v, want one of 0 bytes", parts)
	}
}
