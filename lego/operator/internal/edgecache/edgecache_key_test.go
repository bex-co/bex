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

package edgecache

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// A stored page answers every request of its key, so the key holds what the
// app may have answered by: the fields Cloudflare keys by. A request's body is
// in no key, and its answer is in no store.

// echoApp answers from one request field and the body, as answer writes them,
// and counts its requests.
type echoApp struct {
	field string
	hits  atomic.Int64
}

func (a *echoApp) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.hits.Add(1)
	body, _ := io.ReadAll(r.Body)
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.Header().Set("ETag", `"v1"`) // an expired page is kept, to be revalidated
	_, _ = io.WriteString(w, answer(r.Header.Get(a.field), string(body)))
}

func answer(value, body string) string { return fmt.Sprintf("field %q body %q", value, body) }

func newEchoCache(t *testing.T, field string, now func() time.Time) (*Handler, *echoApp) {
	app := &echoApp{field: field}
	return newCacheOver(t, app, Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Now: now}), app
}

// with is the one field of a request, or none for an empty value.
func with(field, value string) map[string]string {
	if value == "" {
		return nil
	}
	return map[string]string{field: value}
}

func TestEachValueOfAKeyFieldHasAPageOfItsOwn(t *testing.T) {
	const target = "http://app.test/x.css"
	values := map[string][]string{"X-Forwarded-Scheme": {"http", "https"}}
	for _, field := range []string{
		// Cloudflare's default key (read 2026-12-28), less the one the edge sets.
		"Origin", "X-HTTP-Method-Override", "X-HTTP-Method", "X-Method-Override",
		"X-Host", "X-Forwarded-Scheme", "X-Original-URL", "X-Rewrite-URL", "Forwarded",
		// The spelling a CGI-style framework reads as the same variable.
		"X_Original_URL", "X-Original_URL",
	} {
		pair := values[field]
		if pair == nil {
			pair = []string{"/one", "/two"}
		}
		for _, order := range [][]string{{pair[0], "", pair[1]}, {"", pair[1], pair[0]}} {
			t.Run(fmt.Sprintf("%s in the order %q", field, order), func(t *testing.T) {
				h, app := newEchoCache(t, field, nil)
				for _, status := range []string{statusMiss, statusHit} {
					for _, value := range order {
						w := get(h, "GET", target, with(field, value))
						if w.Header().Get(StatusHeader) != status || w.Body.String() != answer(value, "") {
							t.Errorf("GET with %q = %s %s, want its own page as a %s", value, w.Header().Get(StatusHeader), w.Body.String(), status)
						}
					}
				}
				if app.hits.Load() != 3 {
					t.Errorf("the app got %d requests, want one for each page", app.hits.Load())
				}
			})
		}
	}
}

// The fields of an ordinary request, the ones the edge adds included, leave
// its key as it is: visitors share one page, and a page stored under that key
// keeps answering them.
func TestAnOrdinaryRequestsKeyIsItsHostTargetAndEncodings(t *testing.T) {
	visitor := func(n string) map[string]string {
		return map[string]string{
			"Accept": "text/css," + n, "Accept-Encoding": "gzip, deflate, br, zstd", "Accept-Language": "en;q=0." + n,
			"Cookie": "a=" + n, "Referer": "https://app.test/" + n, "Sec-Fetch-Mode": "no-cors", "User-Agent": "Browser/" + n,
			"CDN-Loop": "cloudflare; loops=" + n, "CF-Connecting-IP": "198.51.100." + n, "CF-Ray": n, "CF-Visitor": `{"scheme":"https"}`,
			"Rndr-Id": n, "True-Client-IP": "198.51.100." + n, "X-Forwarded-For": "198.51.100." + n, "X-Forwarded-Host": "app.test",
			"X-Forwarded-Port": "443", "X-Forwarded-Proto": "https", "X-Forwarded-Server": n, "X-Real-IP": "198.51.100." + n, "X-Request-Start": n,
		}
	}
	r := httptest.NewRequest("GET", "http://app.test/x.css?v=1", nil)
	for name, value := range visitor("1") {
		r.Header.Set(name, value)
	}
	if got, want := cacheKey(r), "app.test\x00/x.css?v=1\x00zstd,br,gzip"; got != want {
		t.Errorf("the key is %q, want %q", got, want)
	}
	h, app := newEchoCache(t, "", nil)
	for i, status := range []string{statusMiss, statusHit, statusHit} {
		if w := get(h, "GET", "http://app.test/x.css?v=1", visitor(fmt.Sprint(i+1))); w.Header().Get(StatusHeader) != status {
			t.Errorf("visitor %d got %s, want %s", i+1, w.Header().Get(StatusHeader), status)
		}
	}
	if app.hits.Load() != 1 {
		t.Errorf("the app got %d requests, want one for every visitor", app.hits.Load())
	}
}

func TestAPurgeClearsEveryPageOfAURL(t *testing.T) {
	const target = "http://app.test/font.woff2"
	origins := []string{"https://one.test", "https://two.test", ""}
	app, dir := &echoApp{field: "Origin"}, t.TempDir()
	h := newCacheOver(t, app, Config{Profile: ProfileStatic, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16, Dir: dir})
	for round := range 2 {
		for _, status := range []string{statusMiss, statusHit} {
			for _, origin := range origins {
				w := get(h, "GET", target, with("Origin", origin))
				if w.Header().Get(StatusHeader) != status || w.Body.String() != answer(origin, "") {
					t.Fatalf("round %d: GET from %q = %s %s, want its own page as a %s", round, origin, w.Header().Get(StatusHeader), w.Body.String(), status)
				}
			}
		}
		if got := ownerStored(h, len(origins)); got != len(origins) {
			t.Fatalf("round %d: %d pages are stored, want one for each origin", round, got)
		}
		h.Purge()
		if storedCount(h) != 0 {
			t.Fatalf("round %d: %d pages are left after a purge", round, storedCount(h))
		}
	}
	if app.hits.Load() != 6 {
		t.Fatalf("the app got %d requests, want one for each page before the purge and after it", app.hits.Load())
	}
}

// Both replicas compute one key from a request, so each page has one owner,
// whichever replica the edge reached.
func TestATierFillsEachValueOfAKeyFieldOnce(t *testing.T) {
	app := &echoApp{field: "Origin"}
	a, b := newDiskTier(t, app)
	origins := []string{"", "https://one.test", "https://two.test", "https://three.test", "https://four.test"}
	for _, origin := range origins {
		for i, rep := range []*replica{a, b, a} {
			resp, body := rep.do(t, "/x.css", with("Origin", origin))
			if body != answer(origin, "") || (resp.Header.Get(StatusHeader) == statusHit) != (i > 0) {
				t.Fatalf("GET %d from %q = %s %s, want its own page, filled once", i, origin, resp.Header.Get(StatusHeader), body)
			}
		}
	}
	if got := app.hits.Load(); got != int64(len(origins)) {
		t.Fatalf("the app got %d requests, want one for each of %d pages", got, len(origins))
	}
}

// An owner asks its peers for the page of the request's own key: one stored
// for another value of a key field is neither offered nor taken.
func TestAPeekAsksForThePageOfTheRequestsKeyFields(t *testing.T) {
	app := &echoApp{field: "Origin"}
	a, b := newDiskTier(t, app)
	b.h.SetPeers(b.addr, []string{b.addr}) // b serves alone, and fills
	both := []string{a.addr, b.addr}
	origins := []string{"", "https://one.test", "https://two.test"}
	owned := func(path string) bool { // by a, for every origin
		for _, origin := range origins {
			r := request("GET", path)
			if origin != "" {
				r.Header.Set("Origin", origin)
			}
			if cachepolicy.Rendezvous(resourceKey(r), both) != a.addr {
				return false
			}
		}
		return true
	}
	path := ""
	for i := 0; path == ""; i++ {
		if p := fmt.Sprintf("/f%d.css", i); owned(p) {
			path = p
		}
	}
	held := origins[:2]
	for i, origin := range held {
		b.do(t, path, with("Origin", origin))
		if ownerStored(b.h, i+1) != i+1 {
			t.Fatalf("the peer stored %d pages, want %d", storedCount(b.h), i+1)
		}
	}
	b.h.SetPeers(b.addr, both)
	for _, tc := range []struct {
		origin, status string
	}{{origins[2], statusMiss}, {origins[1], statusHit}, {origins[0], statusHit}} {
		resp, body := a.do(t, path, with("Origin", tc.origin))
		if resp.Header.Get(StatusHeader) != tc.status || body != answer(tc.origin, "") {
			t.Errorf("GET from %q = %s %s, want its own page as a %s", tc.origin, resp.Header.Get(StatusHeader), body, tc.status)
		}
	}
	if app.hits.Load() != 3 {
		t.Errorf("the app got %d requests, want the peer's two fills and the one page it did not hold", app.hits.Load())
	}
}

// getWithBody is get with a body, of unannounced length when chunked.
func getWithBody(h http.Handler, target, body string, chunked bool) *httptest.ResponseRecorder {
	r := httptest.NewRequest("GET", target, strings.NewReader(body))
	if chunked {
		r.ContentLength = -1
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

func TestTheAnswerToARequestWithABodyIsNotStored(t *testing.T) {
	const target = "http://app.test/search"
	for name, chunked := range map[string]bool{"announced": false, "chunked": true} {
		t.Run(name, func(t *testing.T) {
			clock := newSyncedClock(time.Unix(1_800_000_000, 0))
			h, _ := newEchoCache(t, "", clock.Now)
			own := func(when string) {
				t.Helper()
				if w := getWithBody(h, target, "q", chunked); w.Header().Get(StatusHeader) != statusDynamic || w.Body.String() != answer("", "q") {
					t.Errorf("%s, a GET with a body = %s %s, want the app's answer to it as DYNAMIC", when, w.Header().Get(StatusHeader), w.Body.String())
				}
			}
			page := func(when, status string, w *httptest.ResponseRecorder) {
				t.Helper()
				if w.Header().Get(StatusHeader) != status || w.Body.String() != answer("", "") {
					t.Errorf("%s = %s %s, want the page as a %s", when, w.Header().Get(StatusHeader), w.Body.String(), status)
				}
			}
			own("with nothing stored")
			page("the next GET", statusMiss, get(h, "GET", target, nil))
			page("a GET with a body on a stored page", statusHit, getWithBody(h, target, "q", chunked))
			clock.Advance(61 * time.Second)
			own("on an expired page")
			page("the next GET", statusExpired, get(h, "GET", target, nil))
		})
	}
}

// A request with a body waits on no fill either: the page it brings is no
// answer to that body.
func TestARequestWithABodyJoinsNoFill(t *testing.T) {
	const target = "http://app.test/search"
	filling, gate := make(chan struct{}), make(chan struct{})
	app := &echoApp{}
	h := newCacheOver(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.ContentLength == 0 {
			close(filling)
			<-gate
		}
		app.ServeHTTP(w, r)
	}), Config{Profile: ProfileAll, MaxBytes: 1 << 20, MaxObjectBytes: 1 << 16})
	leader := make(chan *httptest.ResponseRecorder, 1)
	go func() { leader <- get(h, "GET", target, nil) }()
	<-filling
	joined := make(chan *httptest.ResponseRecorder, 1)
	go func() { joined <- getWithBody(h, target, "q", false) }()
	select {
	case w := <-joined:
		if w.Header().Get(StatusHeader) != statusDynamic || w.Body.String() != answer("", "q") {
			t.Errorf("a GET with a body during a fill = %s %s, want the app's answer to it", w.Header().Get(StatusHeader), w.Body.String())
		}
	case <-time.After(5 * time.Second):
		t.Error("a GET with a body waited on the fill")
	}
	close(gate)
	if w := <-leader; w.Header().Get(StatusHeader) != statusMiss || w.Body.String() != answer("", "") {
		t.Errorf("the fill's leader got %s %s, want its page", w.Header().Get(StatusHeader), w.Body.String())
	}
}

// A page belongs to the Forwarded it was asked with: the app reads that field,
// and no request without it, or with another, gets the page.
func TestAPageIsItsForwardedsAlone(t *testing.T) {
	app := &echoApp{field: "Forwarded"}
	a, b := newDiskTier(t, app)
	const named = "for=203.0.113.9;host=proxy.test;proto=http"
	for _, path := range []string{"/", "/x.css"} {
		for _, step := range []struct{ value, status string }{
			{named, statusMiss}, {"", statusMiss}, {"host=other.test", statusMiss}, {named, statusHit}, {"", statusHit},
		} {
			for i, rep := range []*replica{a, b} {
				want := step.status
				if i > 0 {
					want = statusHit
				}
				resp, body := rep.do(t, path, with("Forwarded", step.value))
				if got := resp.Header.Get(StatusHeader); got != want || body != answer(step.value, "") {
					t.Errorf("GET %s with Forwarded %q through replica %d = %s %s, want its own page as a %s", path, step.value, i, got, body, want)
				}
			}
		}
	}
}
