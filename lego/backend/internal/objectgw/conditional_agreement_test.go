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
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// TestConditionalAndRangeAnswersDoNotDependOnTheCache holds one invariant: a
// conditional or ranged request answers as S3 does (measured on a public AWS
// S3 object, #771/#780) whether the object is served from the cache or fetched
// from Wasabi, whose own answers to the same headers differ (the fake is set
// to Wasabi's measured quirks: weak/list/"*" tags and past-end ranges). The
// deferred half of #778 and the direction #777's closing comment named: move
// the miss toward S3, not the hit toward Wasabi.
func TestConditionalAndRangeAnswersDoNotDependOnTheCache(t *testing.T) {
	type row struct {
		name    string
		headers func(etag, modified, bare string, size int) [][2]string
		want    int
		body    string // "whole", "slice" or "" (do not check beyond status)
	}
	rows := []row{
		{"weak If-None-Match matches", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"If-None-Match", "W/" + etag}}
		}, http.StatusNotModified, ""},
		{"weak If-Match matches", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"If-Match", "W/" + etag}}
		}, http.StatusOK, "whole"},
		{"If-Match star", func(_, _, _ string, _ int) [][2]string {
			return [][2]string{{"If-Match", "*"}}
		}, http.StatusOK, "whole"},
		{"If-Match list holds the tag", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"If-Match", `"other", ` + etag}}
		}, http.StatusOK, "whole"},
		{"If-None-Match list holds the tag", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"If-None-Match", `"other", ` + etag}}
		}, http.StatusNotModified, ""},
		{"If-Match fails beside a matching If-None-Match", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"If-Match", `"other"`}, {"If-None-Match", etag}}
		}, http.StatusPreconditionFailed, ""},
		{"If-Match and If-None-Match both match", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"If-Match", etag}, {"If-None-Match", etag}}
		}, http.StatusNotModified, ""},
		{"unquoted If-None-Match matches", func(_, _, bare string, _ int) [][2]string {
			return [][2]string{{"If-None-Match", bare}}
		}, http.StatusNotModified, ""},
		{"unquoted If-Match matches", func(_, _, bare string, _ int) [][2]string {
			return [][2]string{{"If-Match", bare}}
		}, http.StatusOK, "whole"},
		{"Range with a matching If-Range tag", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"Range", "bytes=0-9"}, {"If-Range", etag}}
		}, http.StatusPartialContent, "slice"},
		{"Range with a weak matching If-Range tag", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"Range", "bytes=0-9"}, {"If-Range", "W/" + etag}}
		}, http.StatusPartialContent, "slice"},
		{"Range with a matching If-Range date", func(_, modified, _ string, _ int) [][2]string {
			return [][2]string{{"Range", "bytes=0-9"}, {"If-Range", modified}}
		}, http.StatusPartialContent, "slice"},
		{"Range with a stale If-Range tag", func(_, _, _ string, _ int) [][2]string {
			return [][2]string{{"Range", "bytes=0-9"}, {"If-Range", `"other"`}}
		}, http.StatusOK, "whole"},
		{"Range with a stale If-Range date", func(_, _, _ string, _ int) [][2]string {
			later := time.Now().AddDate(-1, 0, 0).UTC().Format(http.TimeFormat)
			return [][2]string{{"Range", "bytes=0-9"}, {"If-Range", later}}
		}, http.StatusOK, "whole"},
		{"past-end Range with a matching If-Range", func(etag, _, _ string, size int) [][2]string {
			return [][2]string{{"Range", fmt.Sprintf("bytes=%d-", size)}, {"If-Range", etag}}
		}, http.StatusRequestedRangeNotSatisfiable, ""},
		{"past-end Range with a stale If-Range", func(_, _, _ string, size int) [][2]string {
			return [][2]string{{"Range", fmt.Sprintf("bytes=%d-", size)}, {"If-Range", `"other"`}}
		}, http.StatusOK, "whole"},
		{"past-end Range", func(_, _, _ string, size int) [][2]string {
			return [][2]string{{"Range", fmt.Sprintf("bytes=%d-", size)}}
		}, http.StatusRequestedRangeNotSatisfiable, ""},
		{"Range with a weak If-Match and a matching If-Range", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"Range", "bytes=0-9"}, {"If-Match", "W/" + etag}, {"If-Range", etag}}
		}, http.StatusPartialContent, "slice"},
		{"Range with a matching If-None-Match", func(etag, _, _ string, _ int) [][2]string {
			return [][2]string{{"Range", "bytes=0-9"}, {"If-None-Match", etag}}
		}, http.StatusNotModified, ""},
	}

	run := func(t *testing.T, e *gwEnv, body []byte) {
		t.Helper()
		first := e.do(http.MethodGet, "/o")
		etag, modified := first.Header().Get("ETag"), first.Header().Get("Last-Modified")
		if etag == "" || modified == "" {
			t.Fatalf("no validators: %v", first.Header())
		}
		bare := strings.Trim(etag, `"`)
		for _, c := range rows {
			var flat []string
			for _, h := range c.headers(etag, modified, bare, len(body)) {
				flat = append(flat, h[0], h[1])
			}
			rec := e.do(http.MethodGet, "/o", flat...)
			if rec.Code != c.want {
				t.Errorf("%s: GET = %d, want %d", c.name, rec.Code, c.want)
				continue
			}
			switch c.body {
			case "whole":
				if !bytes.Equal(rec.Body.Bytes(), body) {
					t.Errorf("%s: GET body is %d bytes, want the whole object", c.name, rec.Body.Len())
				}
			case "slice":
				if !bytes.Equal(rec.Body.Bytes(), body[:10]) {
					t.Errorf("%s: GET body is %q, want the first 10 bytes", c.name, rec.Body.String())
				}
			}
			if c.want == http.StatusNotModified && rec.Header().Get("ETag") != etag {
				t.Errorf("%s: a 304 without the ETag: %v", c.name, rec.Header())
			}
			if c.want >= 400 && strings.Contains(rec.Body.String(), "<") {
				t.Errorf("%s: the store's XML reached the visitor: %q", c.name, rec.Body)
			}
		}
		// HEAD answers the conditions as GET does, with no body.
		for name, headers := range map[string][]string{
			"weak If-Match":      {"If-Match", "W/" + etag},
			"If-Match list":      {"If-Match", `"other", ` + etag},
			"weak If-None-Match": {"If-None-Match", "W/" + etag},
		} {
			want := http.StatusOK
			if strings.Contains(name, "None") {
				want = http.StatusNotModified
			}
			rec := e.do(http.MethodHead, "/o", headers...)
			if rec.Code != want || rec.Body.Len() != 0 {
				t.Errorf("HEAD %s: = %d with %d body bytes, want %d and none", name, rec.Code, rec.Body.Len(), want)
			}
		}
	}

	t.Run("miss", func(t *testing.T) {
		e := newGW(t)
		e.fake.SetConditionQuirk(true)
		e.fake.SetRangeQuirk(true)
		body := randomBytes(t, CacheMaxObjectBytes+100) // over the cache bound: always a miss
		e.put("o", body, objectstorage.ObjectHeaders{})
		run(t, e, body)
	})
	t.Run("hit", func(t *testing.T) {
		e := newGW(t)
		e.fake.SetConditionQuirk(true)
		e.fake.SetRangeQuirk(true)
		body := randomBytes(t, 2000)
		e.put("o", body, objectstorage.ObjectHeaders{})
		e.do(http.MethodGet, "/o") // fill the cache; the rows below are hits
		run(t, e, body)
	})
}
