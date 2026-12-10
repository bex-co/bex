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
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/432: Render's `/* → /index.html` rewrite passes over a missing
// .js, .css, .png, .html and 19 other extensions, which answer 404, and
// rewrites every other miss. Captured 2026-12-10 on Render's
// wrappedforlinkedin demo, serving the same files.

var (
	spaRewrite      = appv1alpha1.StaticRoute{Type: "rewrite", Source: "/*", Destination: "/index.html"}
	unrewrittenMiss = []string{"/zz.js", "/assets/zz.css", "/zz.png?v=1", "/zz.html", "/.js", "/x.min.js", "/zz.txt", "/zz.flv"}
	rewrittenMiss   = []string{"/zz", "/zz.json", "/zz.svg", "/zz.JS", "/zz.js/foo", "/zz.png/", "/zz.js.", "/zz.mjs", "/zz.woff2"}
)

func TestSameSiteRewritePassesOverRendersAssetExtensions(t *testing.T) {
	headers := append(markerHeaders(), appv1alpha1.StaticHeader{Path: "/assets/*", Name: "Cache-Control", Value: "public, max-age=31536000, immutable"})
	index := Object{Body: []byte("HOME"), ContentType: "text/html"}

	t.Run("bare page without a 404.html", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{NoSPAFallback: true, Routes: []appv1alpha1.StaticRoute{spaRewrite}, Headers: headers},
			map[string]Object{key("index.html"): index})
		for _, p := range unrewrittenMiss {
			assertBareNotFound(t, do(h, http.MethodGet, p))
		}
		if rec := do(h, http.MethodHead, "/assets/missing-zz.js"); rec.Code != http.StatusNotFound || rec.Body.Len() != 0 {
			t.Errorf("HEAD /assets/missing-zz.js => %d %q, want a bodiless 404", rec.Code, rec.Body)
		}
		for _, p := range rewrittenMiss {
			if rec := do(h, http.MethodGet, p); rec.Code != http.StatusOK || rec.Body.String() != "HOME" {
				t.Errorf("GET %s => %d %q, want the index with 200", p, rec.Code, rec.Body)
			}
		}
	})

	t.Run("the site's 404.html", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{NoSPAFallback: true, Routes: []appv1alpha1.StaticRoute{spaRewrite}, Headers: headers},
			map[string]Object{key("index.html"): index, key("404.html"): {Body: []byte("custom 404"), ContentType: "text/html"}})
		for _, p := range unrewrittenMiss {
			if rec := do(h, http.MethodGet, p); rec.Code != http.StatusNotFound || rec.Body.String() != "custom 404" {
				t.Errorf("GET %s => %d %q, want the 404.html with 404", p, rec.Code, rec.Body)
			}
		}
		// A file that exists is served whatever its extension.
		h2, _ := newTestHandler(t, Site{NoSPAFallback: true, Routes: []appv1alpha1.StaticRoute{spaRewrite}},
			map[string]Object{key("index.html"): index, key("app.js"): {Body: []byte("js"), ContentType: "text/javascript"}})
		if rec := do(h2, http.MethodGet, "/app.js"); rec.Code != http.StatusOK || rec.Body.String() != "js" {
			t.Errorf("GET /app.js => %d %q, want the file", rec.Code, rec.Body)
		}
	})

	t.Run("a pre-cutoff site keeps refusing them", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{Routes: []appv1alpha1.StaticRoute{spaRewrite}}, map[string]Object{key("index.html"): index})
		if rec := do(h, http.MethodGet, "/zz.css"); rec.Code != http.StatusNotFound {
			t.Errorf("GET /zz.css => %d %q, want 404", rec.Code, rec.Body)
		}
	})

	// Render passed over `/*.js → /<an image>` and the like, whose destination
	// exists, the same way.
	t.Run("whatever the destination", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{NoSPAFallback: true, Routes: []appv1alpha1.StaticRoute{
			{Type: "rewrite", Source: "/*.js", Destination: "/logo.svg"},
			{Type: "rewrite", Source: "/docs/*", Destination: "/help/:splat"},
		}}, map[string]Object{key("logo.svg"): {Body: []byte("<svg/>"), ContentType: "image/svg+xml"}, key("help/intro.html"): {Body: []byte("INTRO"), ContentType: "text/html"}})
		for _, p := range []string{"/x.js", "/docs/intro.html"} {
			if rec := do(h, http.MethodGet, p); rec.Code != http.StatusNotFound {
				t.Errorf("GET %s => %d %q, want 404", p, rec.Code, rec.Body)
			}
		}
		if rec := do(h, http.MethodGet, "/docs/intro"); rec.Code != http.StatusOK || rec.Body.String() != "INTRO" {
			t.Errorf("GET /docs/intro => %d %q, want the rewritten page", rec.Code, rec.Body)
		}
	})

	t.Run("redirect rules still apply", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{NoSPAFallback: true, Routes: []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/*", Destination: "/index.html"}}},
			map[string]Object{key("index.html"): index})
		if rec := do(h, http.MethodGet, "/zz.js"); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/index.html" {
			t.Errorf("GET /zz.js => %d Location %q, want 301 to /index.html", rec.Code, rec.Header().Get("Location"))
		}
	})

	// Render's order after a passed-over rewrite was not captured: bex tries
	// the next rule, recorded in ADR029.
	t.Run("a later rule still matches", func(t *testing.T) {
		h, _ := newTestHandler(t, Site{NoSPAFallback: true, Routes: []appv1alpha1.StaticRoute{
			spaRewrite, {Type: "redirect", Source: "/old.js", Destination: "/new.js"},
		}}, map[string]Object{key("index.html"): index})
		if rec := do(h, http.MethodGet, "/old.js"); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/new.js" {
			t.Errorf("GET /old.js => %d Location %q, want the later rule's 301", rec.Code, rec.Header().Get("Location"))
		}
	})

	t.Run("external rewrites still proxy", func(t *testing.T) {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("X-Upstream-Path", r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"not found"}`))
		}))
		defer upstream.Close()
		h, _ := newTestHandler(t, Site{NoSPAFallback: true, Routes: []appv1alpha1.StaticRoute{
			{Type: "rewrite", Source: "/api/*", Destination: upstream.URL + "/api/*"}, spaRewrite,
		}}, map[string]Object{key("index.html"): index})
		h.external = newExternalProxy(func(net.IP) bool { return false }) // the test dials loopback
		for _, p := range []string{"/api/zz.js", "/api/zz.png"} {
			rec := do(h, http.MethodGet, p)
			if rec.Code != http.StatusNotFound || rec.Header().Get("X-Upstream-Path") != p || !strings.Contains(rec.Body.String(), "not found") {
				t.Errorf("GET %s => %d %q upstream path %q, want the backend's own 404", p, rec.Code, rec.Body, rec.Header().Get("X-Upstream-Path"))
			}
		}
	})
}
