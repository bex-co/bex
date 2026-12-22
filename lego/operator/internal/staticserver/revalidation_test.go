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
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"golang.org/x/sync/semaphore"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// renderCacheControl is the success policy every response without a matching
// custom Cache-Control rule must carry: Render's static-site default (w8/358),
// which still makes browsers revalidate every view (w4/m160). Pinned
// literally: it is the wire contract browsers and shared caches act on, not an
// implementation detail.
const renderCacheControl = "public, max-age=0, s-maxage=300"

// publishResolver serves one host whose active revision a test can swap, like
// the real resolver after an atomic publication.
type publishResolver struct{ site *Site }

func (p publishResolver) Resolve(host string) (Site, bool) {
	if host != testHost {
		return Site{}, false
	}
	return *p.site, true
}

// The w4/m160 regression: a republish changes the bytes behind an unchanged
// public URL, so that URL must never be handed to browsers as immutable — the
// live failure kept /render.yaml from rev-1 after rev-2 was serving. The
// revision-keyed origin cache must still be reused across the swap.
func TestRepublishedURLServesNewBytesAndRevalidates(t *testing.T) {
	origin := newFakeOrigin(map[string]Object{
		appID + "/rev-1/render.yaml": {Body: []byte("static-site"), ContentType: "binary/octet-stream"},
		appID + "/rev-2/render.yaml": {Body: []byte("hello-go"), ContentType: "binary/octet-stream"},
	})
	site := Site{AppID: appID, Revision: "rev-1"}
	h := New(publishResolver{site: &site}, origin, 1<<20)

	for _, step := range []struct{ rev, body string }{
		{"rev-1", "static-site"},
		{"rev-2", "hello-go"},
		{"rev-1", "static-site"}, // restore, as the live journey did
	} {
		site.Revision = step.rev
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := do(h, method, "/render.yaml")
			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s => %d, want 200", method, step.rev, rec.Code)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != renderCacheControl {
				t.Errorf("%s %s cache-control = %q, want %q", method, step.rev, cc, renderCacheControl)
			}
			if method == http.MethodGet && rec.Body.String() != step.body {
				t.Errorf("%s body = %q, want %q", step.rev, rec.Body.String(), step.body)
			}
		}
	}

	// Each immutable revision object was fetched once; the restore reused it.
	for _, r := range []string{"rev-1", "rev-2"} {
		if n := origin.gets[appID+"/"+r+"/render.yaml"]; n != 1 {
			t.Errorf("%s origin gets = %d, want 1 (revision cache reused)", r, n)
		}
	}
}

// Every successful delivery path shares the default, whatever the filename:
// no extension or content-hash heuristic may grant long freshness.
func TestSuccessResponsesDefaultToRevalidation(t *testing.T) {
	h, _ := newTestHandler(t, Site{
		Routes: []appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/app", Destination: "/assets/app.3f9a1c7e.js"}},
	}, map[string]Object{
		key("index.html"):               {Body: []byte("<h1>home</h1>"), ContentType: "text/html"},
		key("docs/index.html"):          {Body: []byte("<h1>docs</h1>"), ContentType: "text/html"},
		key("render.yaml"):              {Body: []byte("services: []\n")},
		key("assets/app.js"):            {Body: []byte("console.log(1)")},
		key("assets/app.3f9a1c7e.js"):   {Body: []byte("console.log(2)")},
		key("assets/site.css"):          {Body: []byte("body{}")},
		key("fonts/inter.woff2"):        {Body: []byte("font")},
		key("LICENSE"):                  {Body: []byte("MIT")},
		key("config/settings.json"):     {Body: []byte("{}")},
		key("images/logo.9b2e41d0.png"): {Body: []byte("png")},
	})

	for name, p := range map[string]string{
		"root index":       "/",
		"directory index":  "/docs/",
		"plain yaml":       "/render.yaml",
		"plain js":         "/assets/app.js",
		"hash-looking js":  "/assets/app.3f9a1c7e.js",
		"css":              "/assets/site.css",
		"font":             "/fonts/inter.woff2",
		"extensionless":    "/LICENSE",
		"json config":      "/config/settings.json",
		"hash-looking png": "/images/logo.9b2e41d0.png",
		"rewrite target":   "/app",
		"SPA fallback":     "/dashboard",
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := do(h, method, p)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s (%s) => %d, want 200", method, p, name, rec.Code)
			}
			if cc := rec.Header().Get("Cache-Control"); cc != renderCacheControl {
				t.Errorf("%s %s (%s) cache-control = %q, want %q", method, p, name, cc, renderCacheControl)
			}
		}
	}
}

// A matching custom Cache-Control rule still replaces the default — including
// an explicit immutable opt-in for content-addressed assets — with the last
// matching rule winning, matched on the visitor's request path.
func TestExplicitCacheControlOverridesDefault(t *testing.T) {
	const immutable = "public, max-age=31536000, immutable"
	h, _ := newTestHandler(t, Site{
		Routes: []appv1alpha1.StaticRoute{{Type: "rewrite", Source: "/app", Destination: "/assets/app.js"}},
		Headers: []appv1alpha1.StaticHeader{
			{Path: "/*", Name: "Cache-Control", Value: "no-cache"},
			{Path: "/assets/*", Name: "Cache-Control", Value: immutable},
		},
	}, map[string]Object{
		key("index.html"):    {Body: []byte("<h1>home</h1>"), ContentType: "text/html"},
		key("render.yaml"):   {Body: []byte("services: []\n")},
		key("assets/app.js"): {Body: []byte("console.log(1)")},
	})

	for p, want := range map[string]string{
		"/assets/app.js": immutable,  // later rule wins
		"/render.yaml":   "no-cache", // only the catch-all matches
		"/app":           "no-cache", // rewrite: request path, not destination
		"/dashboard":     "no-cache", // SPA fallback
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := do(h, method, p)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s %s => %d, want 200", method, p, rec.Code)
			}
			if got := rec.Header().Values("Cache-Control"); len(got) != 1 || got[0] != want {
				t.Errorf("%s %s cache-control = %q, want exactly [%q]", method, p, got, want)
			}
		}
	}
}

// The success policy belongs to successful object responses only: misses,
// redirects and origin failures keep their own headers.
func TestNonSuccessResponsesCarryNoDefaultCachePolicy(t *testing.T) {
	h, origin := newTestHandler(t, Site{
		Routes: []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/old", Destination: "/new"}},
	}, nil)
	origin.errs[key("denied.bin")] = errors.New("api error AccessDenied")
	origin.errs[key("busy.bin")] = ErrOverloaded

	for p, code := range map[string]int{
		"/missing.js": http.StatusNotFound,
		"/old":        http.StatusMovedPermanently,
		"/denied.bin": http.StatusBadGateway,
		"/busy.bin":   http.StatusServiceUnavailable,
	} {
		rec := do(h, http.MethodGet, p)
		if rec.Code != code {
			t.Fatalf("GET %s => %d, want %d", p, rec.Code, code)
		}
		if cc := rec.Header().Get("Cache-Control"); cc != "" {
			t.Errorf("GET %s (%d) cache-control = %q, want none", p, code, cc)
		}
	}
}

// w37/m1134: with the max-age=0 default every returning visitor revalidates,
// and a revalidation its copy still answers is a 304 from the file's headers
// alone. It used to lease the body, encode it or read its stored variant from
// the store, and only then let ServeContent see If-None-Match, so a 304 cost
// an encode nobody received and was shed when the live-body budget was full.
func TestARevalidationLeasesEncodesAndFetchesNothing(t *testing.T) {
	modified := time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)
	tagged := Site{AppID: appID, Revision: rev}
	bigVariant := tagged.variantKeyFor(codingBrotli, "/big.js")
	untagged := &fakeStream{data: largeFile()}
	h, origin := newTestHandler(t, Site{Headers: []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}}}, map[string]Object{
		// Encoded on request.
		key("app.css"): {Body: repeated(".hot { color: red; }\n"), ContentType: "text/css", LastModified: modified},
		// Past maxBrotliBytes: its publish stored the br variant.
		key("big.js"): {Body: bytes.Repeat([]byte("big();\n"), maxBrotliBytes/7+1), ContentType: "text/javascript", LastModified: modified},
		bigVariant:    {Body: []byte("stored br variant"), ContentType: "binary/octet-stream"},
		// Streamed, and the store sent no ETag, so the file has none.
		key("untagged.bin"): untagged.object("application/octet-stream", ""),
	})

	// The visitor's copies: each file's tag, from an identity HEAD that
	// encodes and leases nothing.
	tags := map[string]string{}
	for _, p := range []string{"/app.css", "/big.js", "/untagged.bin"} {
		rec := do(h, http.MethodHead, p)
		if rec.Code != http.StatusOK {
			t.Fatalf("warm HEAD %s => %d", p, rec.Code)
		}
		tags[p] = strings.TrimPrefix(rec.Header().Get("Etag"), "W/")
	}
	if tags["/app.css"] == "" || tags["/big.js"] == "" || tags["/untagged.bin"] != "" {
		t.Fatalf("tags = %v, want two files tagged and the untagged stream without one", tags)
	}
	// No live-body room at all: any lease sheds.
	h.liveBodies = semaphore.NewWeighted(0)

	type revalidation struct {
		path string
		inm  []string
	}
	var cases []revalidation
	for _, p := range []string{"/app.css", "/big.js"} {
		tag := tags[p]
		for _, inm := range [][]string{
			{tag},
			{"W/" + tag},
			{`"a,b", ` + tag},
			{`"stale"`, tag},
			{"*"},
		} {
			cases = append(cases, revalidation{p, inm})
		}
	}
	cases = append(cases, revalidation{"/untagged.bin", []string{"*"}})

	for _, tc := range cases {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := doWith(h, method, tc.path, http.Header{"Accept-Encoding": {"br, gzip"}, "If-None-Match": tc.inm})
			label := fmt.Sprintf("%s %s If-None-Match %q", method, tc.path, tc.inm)
			if rec.Code != http.StatusNotModified || rec.Body.Len() != 0 {
				t.Fatalf("%s => %d (%d bytes), want a bodyless 304", label, rec.Code, rec.Body.Len())
			}
			hdr := rec.Header()
			want := map[string]string{
				"Etag":                      tags[tc.path],
				"Cache-Control":             renderCacheControl,
				"Cf-Cache-Status":           "HIT",
				"Strict-Transport-Security": defaultStrictTransportSecurity,
				"X-Content-Type-Options":    "nosniff",
				"X-Frame-Options":           "DENY",
				"Last-Modified":             modified.Format(lastModifiedLayout),
				"Content-Type":              "",
				"Content-Length":            "",
				"Content-Encoding":          "",
				"Accept-Ranges":             "",
			}
			switch tc.path {
			case "/big.js":
				// Past the test cache's 1 MiB budget, so fetched again.
				want["Cf-Cache-Status"] = "MISS"
			case "/untagged.bin":
				want["Last-Modified"] = ""
			}
			for name, value := range want {
				if got := hdr.Get(name); got != value {
					t.Errorf("%s: %s = %q, want %q", label, name, got, value)
				}
			}
			if !hasVaryAcceptEncoding(hdr) {
				t.Errorf("%s: no Vary: Accept-Encoding", label)
			}
		}
	}

	for _, coding := range []string{codingBrotli, codingGzip} {
		if _, encoded := h.cache.get(variantKey(coding, cachedKey("app.css"))); encoded {
			t.Errorf("a 304 encoded app.css in %s", coding)
		}
	}
	if n := origin.gets[bigVariant]; n != 0 {
		t.Errorf("304s read big.js's stored variant from the store %d times", n)
	}
	if len(untagged.ranges) != 0 {
		t.Errorf("304s opened the streamed file: %v", untagged.ranges)
	}

	// A request its copy does not answer still needs the lease, and its 503
	// carries none of the file's headers set before the lease was refused.
	rec := doWith(h, http.MethodGet, "/app.css", http.Header{"Accept-Encoding": {"br"}, "If-None-Match": {`"stale"`}})
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") != "1" || rec.Header().Get("Cf-Cache-Status") != "BYPASS" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("stale revalidation without live-body room => %d %v, want 503 with Retry-After 1, BYPASS and the site's rule", rec.Code, rec.Header())
	}
	for _, name := range []string{"Etag", "Last-Modified", "Cache-Control", "Vary", "Strict-Transport-Security"} {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("live-body shed carries %s %q", name, got)
		}
	}
}
