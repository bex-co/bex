// Copyright 2026.
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//     http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package bex_client_ip_headers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

// w8/363: a static site's route marks exactly the requests whose client sent
// no Accept-Encoding, whatever the caller sent as the marker itself.
func TestStaticSiteMarksNoAcceptEncoding(t *testing.T) {
	for _, tc := range []struct {
		name   string
		header http.Header
		want   string
	}{
		{"no Accept-Encoding", http.Header{}, "1"},
		{"an empty Accept-Encoding", http.Header{"Accept-Encoding": {""}}, "1"},
		{"a forged marker with no Accept-Encoding", http.Header{noAcceptEncodingHeader: {"0"}}, "1"},
		{"br", http.Header{"Accept-Encoding": {"br"}}, ""},
		{"gzip", http.Header{"Accept-Encoding": {"gzip"}}, ""},
		{"identity", http.Header{"Accept-Encoding": {"identity"}}, ""},
		{"a forged marker with gzip", http.Header{"Accept-Encoding": {"gzip"}, noAcceptEncodingHeader: {"1"}}, ""},
	} {
		var got []string
		reached := false
		next := http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
			reached = true
			got = r.Header.Values(noAcceptEncodingHeader)
		})
		h, err := New(context.Background(), next, &Config{StaticSite: true}, "static-site")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "https://site.onbex.co/favicon.ico", nil)
		r.Header = tc.header
		h.ServeHTTP(httptest.NewRecorder(), r)
		want := []string(nil)
		if tc.want != "" {
			want = []string{tc.want}
		}
		if !reached || len(got) != len(want) || len(want) == 1 && got[0] != want[0] {
			t.Errorf("%s: reached %v, marker %q, want %q", tc.name, reached, got, want)
		}
	}
}

// w8-routine/537: a static site's route marks exactly the requests that came
// over HTTP/2, whatever the caller sent as the mark, and names, on every
// answer, the field in which the static server lists the answer's order.
func TestStaticSiteMarksHTTP2AndNamesItsOrder(t *testing.T) {
	for _, tc := range []struct {
		name  string
		major int
		forge bool
		want  string
	}{
		{"HTTP/2", 2, false, "1"},
		{"HTTP/1.1", 1, false, ""},
		{"a forged mark over HTTP/1.1", 1, true, ""},
		{"a forged mark over HTTP/2", 2, true, "1"},
	} {
		var got []string
		next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.Header.Values(edgeHTTP2Header)
			w.WriteHeader(http.StatusOK)
		})
		h, err := New(context.Background(), next, &Config{StaticSite: true}, "static-site")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "https://site.onbex.co/app.css", nil)
		r.ProtoMajor = tc.major
		if tc.forge {
			r.Header.Set(edgeHTTP2Header, "2")
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if tc.want == "" && len(got) != 0 || tc.want != "" && (len(got) != 1 || got[0] != tc.want) {
			t.Errorf("%s: mark %q, want %q", tc.name, got, tc.want)
		}
		if named := rec.Header()[edgeOriginOrderKey]; len(named) != 1 || named[0] != edgeOrderHeader {
			t.Errorf("%s: %s names %q, want %s", tc.name, edgeOriginOrderKey, named, edgeOrderHeader)
		}
	}
}

// w8-routine/m1006: a route that leads to a service's own answers names that
// service, by its Middleware, for an HTTP/2 GET or HEAD, which a 103 Early Hints
// may answer; one to a maintenance page (neither NoDeploy nor EdgeCache) and a
// suspended static site's, whose redirect took the Rndr-Id out, name none.
func TestRoutesNameTheServiceWhosePagesHaveHints(t *testing.T) {
	direct, cached, site := &Config{OriginServer: true, NoDeploy: true}, &Config{OriginServer: true, EdgeCache: true}, &Config{StaticSite: true}
	for _, tc := range []struct {
		name   string
		config *Config
		method string
		major  int
		rndrID bool
		want   bool
	}{
		{"a web service", direct, http.MethodGet, 2, true, true},
		{"a web service's HEAD", direct, http.MethodHead, 2, true, true},
		{"a web service's edge cache", cached, http.MethodGet, 2, true, true},
		{"a static site", site, http.MethodGet, 2, true, true},
		{"a POST", direct, http.MethodPost, 2, true, false},
		{"over HTTP/1.1", direct, http.MethodGet, 1, true, false},
		{"a static site over HTTP/1.1", site, http.MethodGet, 1, true, false},
		{"a maintenance page", &Config{OriginServer: true}, http.MethodGet, 2, true, false},
		{"a suspended static site", site, http.MethodGet, 2, false, false},
	} {
		var got []string
		h, err := New(context.Background(), http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			got = w.Header()["Edge Hints"]
		}), tc.config, "tea-a-srv-b@kubernetescrd")
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(tc.method, "https://a.onbex.co/", nil)
		r.ProtoMajor = tc.major
		w := httptest.NewRecorder()
		if tc.rndrID {
			w.Header().Set("Rndr-Id", "0123abcd-4567-89ab")
		}
		h.ServeHTTP(w, r)
		if named := len(got) == 1 && got[0] == "tea-a-srv-b@kubernetescrd"; named != tc.want || len(got) > 0 && !named {
			t.Errorf("%s: named %q, want named %v", tc.name, got, tc.want)
		}
	}
}
