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
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/183: a miss answers 404 with the site's own 404.html (plain 404 without
// one), and client-side routing is an explicit `/* → /index.html` rewrite.
func TestMissServes404HTMLWithStatus404(t *testing.T) {
	site := Site{
		NoSPAFallback: true,
		Headers:       []StaticHeader{{Path: "/*", Name: "X-Site", Value: "yes"}},
	}
	h, _ := newTestHandler(t, site, map[string]Object{
		key("index.html"): {Body: []byte("HOME"), ContentType: "text/html"},
		key("404.html"):   {Body: []byte("custom 404"), ContentType: "text/html"},
	})
	for _, p := range []string{"/no-such-page", "/blog/missing-post", "/missing.css", "/images/nope.png"} {
		rec := do(h, http.MethodGet, p)
		if rec.Code != http.StatusNotFound || rec.Body.String() != "custom 404" {
			t.Errorf("GET %s => %d %q, want 404 custom 404", p, rec.Code, rec.Body)
		}
		// The page goes out with a published file's headers, as on Render
		// (w8/322), its own ETag included (w8/360), weak on identity (w8/361).
		hdr := rec.Header()
		if hdr.Get("X-Site") != "yes" || hdr.Get("Etag") != "W/"+contentETag([]byte("custom 404"), "text/html") || hdr.Get("Cache-Control") != renderCacheControl ||
			hdr.Get("Strict-Transport-Security") != defaultStrictTransportSecurity || hdr.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("GET %s headers = %v, want the site's rules, HSTS, the cache policy, nosniff and the page's ETag", p, hdr)
		}
	}
	// Render sends the identity page with no Content-Length (w6/214).
	head := do(h, http.MethodHead, "/no-such-page")
	if _, framed := head.Header()["Content-Length"]; head.Code != http.StatusNotFound || head.Body.Len() != 0 || framed {
		t.Errorf("HEAD => %d body %q Content-Length %q, want 404 with neither", head.Code, head.Body, head.Header().Get("Content-Length"))
	}
	// The published page itself is an ordinary file.
	if rec := do(h, http.MethodGet, "/404.html"); rec.Code != http.StatusOK || rec.Body.String() != "custom 404" {
		t.Errorf("GET /404.html => %d %q, want 200", rec.Code, rec.Body)
	}
	if rec := do(h, http.MethodGet, "/"); rec.Code != http.StatusOK || rec.Body.String() != "HOME" {
		t.Errorf("GET / => %d %q", rec.Code, rec.Body)
	}
}

// The 404.html page takes the site's rules as a file does: one replaces its
// cache policy or type, its length stays its own (sent on its br body only,
// w6/214), and on the platform host Render's HSTS replaces the site's
// (w6/206).
func TestThe404PageTakesTheSitesRulesAsAFileDoes(t *testing.T) {
	h, _ := newTestHandler(t, Site{NoSPAFallback: true, Headers: []StaticHeader{
		{Path: "/*", Name: "Cache-Control", Value: "no-store"},
		{Path: "/*", Name: "Strict-Transport-Security", Value: "max-age=60"},
		{Path: "/*", Name: "Content-Type", Value: "text/plain; charset=utf-8"},
		{Path: "/*", Name: "Content-Length", Value: "999"},
	}}, map[string]Object{key("404.html"): {Body: []byte("custom 404"), ContentType: "text/html"}})
	rec := do(h, http.MethodGet, "/missing")
	hdr := rec.Header()
	if _, framed := hdr["Content-Length"]; rec.Code != http.StatusNotFound || rec.Body.String() != "custom 404" || hdr.Get("Cache-Control") != "no-store" ||
		hdr.Get("Strict-Transport-Security") != defaultStrictTransportSecurity || hdr.Get("Content-Type") != "text/plain; charset=utf-8" || framed {
		t.Fatalf("miss = %d %q %v, want the page with the rules' cache policy and type, Render's HSTS, and no length", rec.Code, rec.Body, hdr)
	}
	if br := doWith(h, http.MethodGet, "/missing", brHeader("br")); br.Header().Get("Content-Length") != strconv.Itoa(br.Body.Len()) {
		t.Fatalf("br miss Content-Length = %q, want its own %d", br.Header().Get("Content-Length"), br.Body.Len())
	}
	// Its tag follows the rule's type, as the file's does (w5/182, w8/360),
	// in the weak form identity sends (w8/361).
	retyped := "W/" + retypedETag(contentETag([]byte("custom 404"), "text/html"), "text/plain; charset=utf-8")
	if file := do(h, http.MethodGet, "/404.html"); hdr.Get("Etag") != retyped || file.Header().Get("Etag") != retyped {
		t.Fatalf("miss ETag %q, file ETag %q, want both the retyped tag %q", hdr.Get("Etag"), file.Header().Get("Etag"), retyped)
	}
}

// Render sends a 404.html miss the page's own ETag, the tag a fetch of
// /404.html gets in the same coding, and answers the full 404 whatever the
// request's preconditions or Range say: never 304, 412 or 206 (captured
// 2026-11-20 on mentorship-guide, buzz-docs, breadcrumbs-wiki and wc3v,
// w8/360). The page goes identity to a gzip-only client (w8/359), so that
// client gets identity's tag. Its Content-Length is the file's too: on a br
// body a Range addresses and on no other (w6/214).
func TestThe404PageSendsItsOwnETagAndStaysA404(t *testing.T) {
	page := repeated("<p>custom 404</p>\n")
	h, _ := newTestHandler(t, Site{NoSPAFallback: true}, map[string]Object{key("404.html"): {Body: page, ContentType: "text/html"}})
	// Each request misses a path of its own: a HEAD of a path answered
	// before reads the origin's own answer (TestAHeadOfAMissedPathAlternates).
	paths := 0
	for offer, fileOffer := range map[string]string{"": "", "gzip": "", "gzip, br": "gzip, br"} {
		file := doWith(h, http.MethodGet, "/404.html", brHeader(fileOffer))
		tag, coding := file.Header().Get("Etag"), file.Header().Get("Content-Encoding")
		if file.Code != http.StatusOK || tag == "" {
			t.Fatalf("GET /404.html offered %q => %d ETag %q, want 200 with a tag", fileOffer, file.Code, tag)
		}
		// Render's page tag is strong on br and weak otherwise (w8/360, w8/361).
		if weak := strings.HasPrefix(tag, "W/"); weak == (coding == codingBrotli) {
			t.Fatalf("GET /404.html offered %q ETag %q with coding %q, want strong on br and weak otherwise", fileOffer, tag, coding)
		}
		for name, cond := range map[string]http.Header{
			"plain":                  {},
			"matching If-None-Match": {"If-None-Match": {tag}},
			"If-None-Match *":        {"If-None-Match": {"*"}},
			"foreign If-Match":       {"If-Match": {`"qa-nope"`}},
			"Range":                  {"Range": {"bytes=0-9"}},
		} {
			for _, method := range []string{http.MethodGet, http.MethodHead} {
				req := cond.Clone()
				req.Set("Accept-Encoding", offer)
				paths++
				rec := doWith(h, method, "/qa-nope-z"+strconv.Itoa(paths), req)
				got := rec.Header()
				if rec.Code != http.StatusNotFound || got.Get("Etag") != tag || got.Get("Content-Encoding") != coding ||
					got.Get("Content-Range") != "" || got.Get("Accept-Ranges") != "" {
					t.Fatalf("%s %s offered %q => %d ETag %q CE %q Content-Range %q, want the 404 with the file's tag %q and coding %q",
						method, name, offer, rec.Code, got.Get("Etag"), got.Get("Content-Encoding"), got.Get("Content-Range"), tag, coding)
				}
				want := file.Body.Bytes()
				if method == http.MethodHead {
					want = nil
				}
				if !bytes.Equal(rec.Body.Bytes(), want) || got.Get("Content-Length") != file.Header().Get("Content-Length") {
					t.Fatalf("%s %s offered %q => %d body bytes, Content-Length %q, want the file's %d bytes and Content-Length %q",
						method, name, offer, rec.Body.Len(), got.Get("Content-Length"), file.Body.Len(), file.Header().Get("Content-Length"))
				}
			}
		}
	}
	// A bare 404 sends no tag, whatever its preconditions (Render, w8/360).
	bare, _ := newTestHandler(t, Site{NoSPAFallback: true}, nil)
	for _, offer := range []string{"", "gzip, br"} {
		if rec := doWith(bare, http.MethodGet, "/qa-nope-y", http.Header{"Accept-Encoding": {offer}, "If-None-Match": {"*"}}); rec.Code != http.StatusNotFound || rec.Header().Get("Etag") != "" {
			t.Fatalf("bare miss offered %q => %d ETag %q, want 404 with no tag", offer, rec.Code, rec.Header().Get("Etag"))
		}
	}
}

// Render answers a miss on a site without a 404.html with a bare plain-text
// 404: nosniff only, none of the site's rules (w8/322).
func TestMissWithoutA404PageIsAPlain404(t *testing.T) {
	h, _ := newTestHandler(t, Site{NoSPAFallback: true, Headers: markerHeaders()}, map[string]Object{
		key("index.html"): {Body: []byte("HOME"), ContentType: "text/html"},
	})
	for _, p := range []string{"/no-such-page", "/missing.css"} {
		assertBareNotFound(t, do(h, http.MethodGet, p))
	}
}

// TestAHeadOfAMissedPathAlternates is w8-routine/547, as Render's static
// sites answered (hugo, gatsby, jekyll and create-react-app .onrender.com,
// captured 2026-12-28): a HEAD of a missing path answered since its last such
// HEAD reads the bare 404's header with no body framed, MISS, whether or not
// the site publishes a 404.html; any other answer to the path, a GET's always,
// reads the page or the bare 404, BYPASS. The query plays no part.
func TestAHeadOfAMissedPathAlternates(t *testing.T) {
	page := []byte(strings.Repeat("<p>not here</p>\n", 40))
	rules := []StaticHeader{{Path: "/*", Name: "X-Qa-Marker", Value: "m101"}}
	withPage, _ := newTestHandler(t, Site{NoSPAFallback: true, Headers: rules}, map[string]Object{
		key("404.html"): {Body: page, ContentType: "text/html"},
	})
	withoutPage, _ := newTestHandler(t, Site{NoSPAFallback: true, Headers: rules}, nil)
	const (
		thePage  = "the page, BYPASS"
		bare     = "the bare 404, BYPASS"
		itsOwn   = "the origin's HEAD, MISS"
		whatElse = "something else"
	)
	answer := func(rec *httptest.ResponseRecorder) string {
		hdr := rec.Header()
		switch {
		case rec.Code != http.StatusNotFound:
		case hdr.Get("Content-Type") == "text/html" && hdr.Get("Cf-Cache-Status") == "BYPASS":
			return thePage
		case hdr.Get("Content-Type") == "text/plain; charset=utf-8" && hdr.Get("Cf-Cache-Status") == "BYPASS":
			return bare
		case hdr.Get("Content-Type") == "text/plain; charset=utf-8" && hdr.Get("Cf-Cache-Status") == "MISS":
			return itsOwn
		}
		return whatElse
	}
	for _, row := range []struct {
		what     string
		h        *Handler
		requests []string
		want     []string
	}{
		{"HEADs of one path", withPage, []string{"HEAD /a", "HEAD /a", "HEAD /a", "HEAD /a"},
			[]string{thePage, itsOwn, thePage, itsOwn}},
		{"GETs between HEADs", withPage, []string{"HEAD /b", "GET /b", "HEAD /b", "GET /b", "HEAD /b", "HEAD /b"},
			[]string{thePage, thePage, itsOwn, thePage, itsOwn, thePage}},
		{"GETs alone", withPage, []string{"GET /c", "GET /c", "GET /c"}, []string{thePage, thePage, thePage}},
		{"HEADs of paths of their own", withPage, []string{"HEAD /d1", "HEAD /d2", "HEAD /d3"}, []string{thePage, thePage, thePage}},
		{"a query", withPage, []string{"HEAD /e?a=1", "HEAD /e?a=2", "HEAD /e"}, []string{thePage, itsOwn, thePage}},
		{"no 404.html", withoutPage, []string{"HEAD /f", "HEAD /f", "HEAD /f", "HEAD /f", "GET /f", "HEAD /f", "GET /f", "GET /f"},
			[]string{bare, itsOwn, bare, itsOwn, bare, itsOwn, bare, bare}},
	} {
		for i, request := range row.requests {
			method, target, _ := strings.Cut(request, " ")
			rec := do(row.h, method, target)
			if got := answer(rec); got != row.want[i] {
				t.Errorf("%s: request %d, %s => %s (%d %v), want %s", row.what, i+1, request, got, rec.Code, rec.Header(), row.want[i])
			}
		}
	}

	// The origin's answer: nosniff and Vary, none of the page's fields or the
	// site's rules, no body and no length, in the bare 404's order.
	do(withPage, http.MethodGet, "/g")
	rec := do(withPage, http.MethodHead, "/g")
	hdr := rec.Header()
	if _, framed := hdr["Content-Length"]; answer(rec) != itsOwn || rec.Body.Len() != 0 || framed || hdr.Get("X-Content-Type-Options") != "nosniff" ||
		len(hdr.Values("Vary")) != 1 || hdr.Get("Vary") != "Accept-Encoding" || hdr.Get("Content-Encoding") != "" {
		t.Fatalf("HEAD of a marked path => %d %v body %q, want the bare 404's header, MISS, with no length", rec.Code, hdr, rec.Body)
	}
	for _, name := range []string{"Cache-Control", "Etag", "Last-Modified", "Strict-Transport-Security", "X-Qa-Marker"} {
		if got := hdr.Get(name); got != "" {
			t.Errorf("HEAD of a marked path %s = %q, want none", name, got)
		}
	}
	if got, want := hdr.Get(edgeOrderHeader), "Rndr-Id, Vary, X-Content-Type-Options, Cf-Cache-Status, Server"; got != want {
		t.Errorf("HEAD of a marked path lists\n got %s\nwant %s", got, want)
	}

	// To a client that takes br it frames the one byte of an empty body's
	// Brotli, where the page's HEAD frames the page's.
	if decoded := decodeBrotli(t, emptyBrotli()); len(decoded) != 0 {
		t.Errorf("the empty body's Brotli decodes to %q", decoded)
	}
	for _, offer := range []string{"br", "gzip, deflate, br, zstd"} {
		full := doWith(withPage, http.MethodGet, "/h", brHeader(offer))
		marked := doWith(withPage, http.MethodHead, "/h", brHeader(offer))
		if mh := marked.Header(); answer(marked) != itsOwn || mh.Get("Content-Encoding") != codingBrotli || mh.Get("Content-Length") != "1" || marked.Body.Len() != 0 {
			t.Errorf("HEAD of a marked path offered %q => %v, want MISS, br and Content-Length: 1", offer, mh)
		}
		unmarked := doWith(withPage, http.MethodHead, "/h", brHeader(offer))
		if uh := unmarked.Header(); answer(unmarked) != thePage || uh.Get("Content-Encoding") != codingBrotli || uh.Get("Content-Length") != strconv.Itoa(full.Body.Len()) {
			t.Errorf("HEAD of the unmarked path offered %q => %v, want the page's br, its length %d", offer, uh, full.Body.Len())
		}
	}
}

// A catch-all rewrite is how a Render site opts into client-side routing.
func TestSPARewriteStillServesTheIndex(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		NoSPAFallback: true,
		Routes:        []StaticRoute{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
	}, map[string]Object{
		key("index.html"): {Body: []byte("HOME"), ContentType: "text/html"},
		key("404.html"):   {Body: []byte("custom 404"), ContentType: "text/html"},
	})
	if rec := do(h, http.MethodGet, "/deep/link"); rec.Code != http.StatusOK || rec.Body.String() != "HOME" {
		t.Errorf("GET /deep/link => %d %q, want the index with 200", rec.Code, rec.Body)
	}
}

// Sites created before the cutoff keep the implicit fallback; later ones get
// Render's miss handling.
func TestResolverGivesNewSitesRendersMissHandling(t *testing.T) {
	before := SPAFallbackCutoff.Add(-time.Hour)
	after := SPAFallbackCutoff.Add(time.Hour)
	for name, tc := range map[string]struct {
		created time.Time
		want    bool
	}{"existing site": {before, false}, "new site": {after, true}, "unknown creation": {time.Time{}, false}} {
		app := &appv1alpha1.App{
			ObjectMeta: metav1.ObjectMeta{Name: "docs", Namespace: "bex-system", CreationTimestamp: metav1.NewTime(tc.created)},
			Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Host: "docs.onbex.co"},
			Status:     appv1alpha1.AppStatus{ActiveRevision: "rev-1", URL: "https://docs.onbex.co"},
		}
		scheme := runtime.NewScheme()
		if err := appv1alpha1.AddToScheme(scheme); err != nil {
			t.Fatal(err)
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()
		resolver := NewCachedResolver(asServed(cl), "bex-system", "onbex.co")
		if err := resolver.Refresh(context.Background()); err != nil {
			t.Fatal(err)
		}
		site, ok := resolver.Resolve("docs.onbex.co")
		if !ok || site.NoSPAFallback != tc.want {
			t.Errorf("%s: NoSPAFallback = %v (found %v), want %v", name, site.NoSPAFallback, ok, tc.want)
		}
	}
}
