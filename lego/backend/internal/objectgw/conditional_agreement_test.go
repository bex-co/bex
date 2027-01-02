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

package objectgw

import (
	"bytes"
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// TestConditionalAndRangeAnswersDoNotDependOnTheCache holds what AWS S3 answered to each
// condition and range on public objects on 2027-01-01 (#771, #777, #780, #781), for a cached
// object and for one fetched from a store that answers as Wasabi does, on GET and HEAD. A
// miss is one request to the store unless Wasabi has no form for the conditions, or an
// If-Range turns out stale; a hit is none.
func TestConditionalAndRangeAnswersDoNotDependOnTheCache(t *testing.T) {
	const im, inm, ims, ius, rng, ifr, other = "If-Match", "If-None-Match", "If-Modified-Since", "If-Unmodified-Since", "Range", "If-Range", `"other"`
	for name, size := range map[string]int{"hit": 2000, "miss": CacheMaxObjectBytes + 100} {
		t.Run(name, func(t *testing.T) {
			limits := DefaultLimits()
			limits.BucketRequestBurst, limits.WorkspaceRequestBurst = 10_000, 10_000
			limits.BucketByteBurst, limits.WorkspaceByteBurst = 1<<30, 1<<30
			e := newGWWith(t, limits)
			e.fake.SetConditionQuirk(true)
			e.fake.SetRangeQuirk(true)
			body := randomBytes(t, size)
			e.put("o", body, objectstorage.ObjectHeaders{ContentType: "image/png"})
			first := e.do(http.MethodGet, "/o") // fills the cache when the object is small
			tag, modified := first.Header().Get("ETag"), first.Header().Get("Last-Modified")
			lm, err := http.ParseTime(modified)
			if err != nil || tag == "" {
				t.Fatalf("validators = %q %q (%v)", tag, modified, err)
			}
			bare, old, late := strings.Trim(tag, `"`), lm.Add(-time.Hour).Format(http.TimeFormat), lm.Add(time.Hour).Format(http.TimeFormat)
			past := fmt.Sprintf("bytes=%d-", size)
			for _, c := range []struct {
				headers []string
				want    int
				asks    int // requests of a GET to the store on a miss
			}{
				{[]string{im, tag}, 200, 1}, {[]string{im, other}, 412, 1}, {[]string{im, "W/" + tag}, 200, 1},
				{[]string{im, bare}, 200, 1}, {[]string{im, "*"}, 200, 1},
				{[]string{im, other + ", " + tag}, 200, 2}, {[]string{im, other + ", W/" + tag}, 200, 2}, {[]string{im, other + `, "more"`}, 412, 1},
				{[]string{inm, tag}, 304, 1}, {[]string{inm, other}, 200, 1}, {[]string{inm, "W/" + tag}, 304, 1},
				{[]string{inm, bare}, 304, 1}, {[]string{inm, "*"}, 304, 1},
				{[]string{inm, other + ", " + tag}, 304, 1}, {[]string{inm, other + ", W/" + tag}, 304, 1}, {[]string{inm, other + ", " + bare}, 304, 1},
				{[]string{inm, strings.Repeat(other+", ", 100) + tag}, 304, 1}, // longer than a forwarded header may be
				{[]string{ims, modified}, 304, 1}, {[]string{ims, old}, 200, 1}, {[]string{ims, "yesterday"}, 200, 1},
				{[]string{ius, modified}, 200, 1}, {[]string{ius, old}, 412, 1},

				{[]string{im, tag, ius, old}, 200, 1}, {[]string{im, other, ius, late}, 412, 1},
				{[]string{im, tag, inm, tag}, 304, 1}, {[]string{im, tag, inm, other}, 200, 2},
				{[]string{im, other, inm, tag}, 412, 1}, {[]string{im, other, inm, other}, 412, 1},
				{[]string{im, tag, ims, modified}, 304, 1}, {[]string{im, other, ims, modified}, 412, 1},
				{[]string{ius, old, inm, tag}, 412, 1}, {[]string{ius, old, inm, other}, 412, 1}, {[]string{ius, late, inm, tag}, 304, 1},
				{[]string{ius, old, ims, modified}, 412, 1}, {[]string{ius, late, ims, modified}, 304, 1},
				{[]string{inm, tag, ims, old}, 304, 1}, {[]string{inm, other, ims, modified}, 200, 1},

				{[]string{rng, "bytes=0-9"}, 206, 1}, {[]string{rng, past}, 416, 1}, {[]string{rng, "bytes=-0"}, 416, 1},
				// S3 ignores these: several ranges, and what is not a range.
				{[]string{rng, "bytes=0-9,20-29"}, 200, 1}, {[]string{rng, "bytes=abc"}, 200, 1}, {[]string{rng, "chars=0-9"}, 200, 1}, {[]string{rng, "bytes=5-2"}, 200, 1},
				{[]string{rng, "bytes=0-9", im, tag}, 206, 1}, {[]string{rng, "bytes=0-9", im, other}, 412, 1}, {[]string{rng, "bytes=0-9", inm, tag}, 304, 1},
				{[]string{rng, "bytes=0-9", im, other + ", " + tag}, 206, 2}, {[]string{rng, past, im, other + ", " + tag}, 416, 1},
				{[]string{rng, past, im, tag}, 416, 1}, {[]string{rng, past, im, other}, 412, 1}, {[]string{rng, past, inm, "W/" + tag}, 304, 1},

				{[]string{ifr, tag}, 200, 1}, {[]string{ifr, other}, 200, 1},
				{[]string{rng, "bytes=0-9", ifr, tag}, 206, 1}, {[]string{rng, "bytes=0-9", ifr, "W/" + tag}, 206, 1},
				{[]string{rng, "bytes=0-9", ifr, modified}, 206, 1}, {[]string{rng, "bytes=0-9", ifr, late}, 206, 1},
				{[]string{rng, "bytes=0-9", ifr, other}, 200, 2}, {[]string{rng, "bytes=0-9", ifr, old}, 200, 2}, {[]string{rng, "bytes=0-9", ifr, bare}, 200, 2},
				{[]string{rng, past, ifr, tag}, 416, 1}, {[]string{rng, past, ifr, other}, 200, 1}, {[]string{rng, past, ifr, old}, 200, 1},
				{[]string{rng, "bytes=0-9,20-29", ifr, tag}, 200, 1},
				{[]string{rng, "bytes=0-9", ifr, tag, im, "W/" + tag}, 206, 1}, {[]string{rng, "bytes=0-9", ifr, other, im, other + ", " + tag}, 200, 2},
				{[]string{rng, "bytes=0-9", ifr, other, im, other}, 412, 1}, {[]string{rng, "bytes=0-9", ifr, other, inm, tag}, 304, 1},
			} {
				for _, method := range []string{http.MethodGet, http.MethodHead} {
					before := len(e.fake.Requests())
					rec := e.do(method, "/o", c.headers...)
					asked := len(e.fake.Requests()) - before
					if rec.Code != c.want {
						t.Errorf("%s %q = %d, want %d", method, c.headers, rec.Code, c.want)
						continue
					}
					if name == "hit" && asked != 0 || name == "miss" && (asked > c.asks || method == http.MethodGet && asked != c.asks) {
						t.Errorf("%s %q on a %s asked the store %d times, want %d on a miss and 0 on a hit", method, c.headers, name, asked, c.asks)
					}
					want := map[int][]byte{200: body, 206: body[:10], 304: {}, 412: []byte("precondition failed\n"), 416: []byte("range not satisfiable\n")}[c.want]
					if method == http.MethodGet && !bytes.Equal(rec.Body.Bytes(), want) {
						t.Errorf("GET %q = %d with %d bytes, want the %d of its answer", c.headers, rec.Code, rec.Body.Len(), len(want))
					}
					h := rec.Header()
					if c.want < 400 && (h.Get("ETag") != tag || h.Get("Last-Modified") != modified) {
						t.Errorf("%s %q = %d with the validators %q %q", method, c.headers, rec.Code, h.Get("ETag"), h.Get("Last-Modified"))
					}
					wantRange := map[int]string{206: fmt.Sprintf("bytes 0-9/%d", size), 416: fmt.Sprintf("bytes */%d", size)}[c.want]
					if h.Get("Content-Range") != wantRange {
						t.Errorf("%s %q = %d with Content-Range %q, want %q", method, c.headers, rec.Code, h.Get("Content-Range"), wantRange)
					}
					if c.want >= 400 && (h.Get("Cache-Control") != "no-store" || h.Get("ETag") != "") {
						t.Errorf("%s %q = %d with the object's own headers: %v", method, c.headers, rec.Code, h)
					}
				}
			}
		})
	}
}

// TestARangeOfAnEmptyObject: S3 cannot satisfy a range that has a first byte, and answers the
// last n bytes of nothing with the (empty) object.
func TestARangeOfAnEmptyObject(t *testing.T) {
	for _, name := range []string{"miss", "hit"} {
		e := newGW(t)
		e.fake.SetRangeQuirk(true)
		e.put("o", nil, objectstorage.ObjectHeaders{})
		if name == "hit" {
			e.do(http.MethodGet, "/o")
		}
		for rng, want := range map[string]int{"bytes=0-": 416, "bytes=0-9": 416, "bytes=-5": 200, "bytes=0-9,20-29": 200} {
			if rec := e.do(http.MethodGet, "/o", "Range", rng); rec.Code != want {
				t.Errorf("%s: %s of an empty object = %d, want %d", name, rng, rec.Code, want)
			}
		}
	}
}

// TestAJudgedAnswerIsNeverCached: what a conditional or ranged request was answered is not
// what the next visitor gets.
func TestAJudgedAnswerIsNeverCached(t *testing.T) {
	e := newGW(t)
	e.fake.SetConditionQuirk(true)
	e.fake.SetRangeQuirk(true)
	body := randomBytes(t, 2000)
	e.put("o", body, objectstorage.ObjectHeaders{})
	tag := e.do(http.MethodHead, "/o").Header().Get("ETag")
	for _, headers := range [][]string{
		{"If-None-Match", tag}, {"If-None-Match", `"a", ` + tag}, {"If-Match", `"other"`}, {"If-Match", `"a", "b"`},
		{"Range", "bytes=0-9"}, {"Range", "bytes=5000-"}, {"Range", "bytes=0-9", "If-Range", `"other"`}, {"Range", "bytes=0-9", "If-Match", `"a", ` + tag},
	} {
		e.do(http.MethodGet, "/o", headers...)
		if n := len(e.handler.cache.items); n != 0 {
			t.Fatalf("%q left %d objects in the cache", headers, n)
		}
	}
	if rec := e.do(http.MethodGet, "/o"); rec.Code != http.StatusOK || !bytes.Equal(rec.Body.Bytes(), body) {
		t.Errorf("the next plain read = %d with %d bytes, want the whole object", rec.Code, rec.Body.Len())
	}
}

// replacingOrigin replaces the object after each of the first times HEADs it answers.
type replacingOrigin struct {
	Origin
	times   int
	replace func()
}

func (o *replacingOrigin) Fetch(ctx context.Context, region objectstorage.Region, key, method string, header http.Header) (*http.Response, error) {
	resp, err := o.Origin.Fetch(ctx, region, key, method, header)
	if method == http.MethodHead && o.times > 0 {
		o.times--
		o.replace()
	}
	return resp, err
}

// TestAnObjectReplacedWhileItIsJudged: the answer is the judgement of one version and the bytes
// of the same one. When the object changes every time, the visitor is told to come back.
func TestAnObjectReplacedWhileItIsJudged(t *testing.T) {
	for _, c := range []struct {
		name   string
		header string
		times  int
		want   int
	}{
		{"once", "If-None-Match", 1, http.StatusOK},
		{"once, and the visitor wants the old one", "If-Match", 1, http.StatusPreconditionFailed},
		{"every time", "If-None-Match", 100, http.StatusServiceUnavailable},
	} {
		e := newGW(t)
		var body []byte
		put := func() {
			body = randomBytes(t, 3000)
			e.put("o", body, objectstorage.ObjectHeaders{})
		}
		put()
		tags := `"a", "b"`
		if c.header == "If-Match" {
			tags = `"a", ` + e.do(http.MethodHead, "/o").Header().Get("ETag")
		}
		e.handler.Origin = &replacingOrigin{Origin: e.handler.Origin, times: c.times, replace: put}
		rec := e.do(http.MethodGet, "/o", c.header, tags)
		if rec.Code != c.want {
			t.Errorf("replaced %s: %d, want %d", c.name, rec.Code, c.want)
		}
		if c.want == http.StatusOK && !bytes.Equal(rec.Body.Bytes(), body) {
			t.Errorf("replaced %s: %d bytes that are not the new object", c.name, rec.Body.Len())
		}
		if c.want == http.StatusServiceUnavailable && rec.Header().Get("Retry-After") == "" {
			t.Errorf("replaced %s: no Retry-After", c.name)
		}
	}
}

// TestADroppedAnswerIsCharged: an answer Wasabi began and the visitor does not get still left
// Wasabi, so it counts against the caps as a streamed one does.
func TestADroppedAnswerIsCharged(t *testing.T) {
	for name, headers := range map[string][]string{
		"a range past the end": {"Range", "bytes=99999999-"},
		"a stale If-Range":     {"Range", "bytes=0-", "If-Range", `"other"`},
	} {
		e := newGW(t)
		e.fake.SetRangeQuirk(true)
		e.put("big", randomBytes(t, CacheMaxObjectBytes+5), objectstorage.ObjectHeaders{})
		tokens := func() float64 { return e.handler.Limits.bucketBytes.Bucket(e.bucket.ID).TokensAt(e.clock.now()) }
		before := tokens()
		rec := e.do(http.MethodGet, "/big", headers...)
		if spent, want := before-tokens(), float64(DroppedAnswerBytes); spent < want {
			t.Errorf("%s (%d, %d bytes) spent %.0f bytes of the cap, want at least %.0f", name, rec.Code, rec.Body.Len(), spent, want)
		}
	}
}
