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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/324, w4/758: Render's redirect rules (captured on wc3v, perf-email, vue,
// v5.chriskrycho.com and beeblog, 2026-11-14 and 2026-11-29) carry the
// visitor's query to the destination and send none of the site's rules, HSTS
// or the cache policy. GET and HEAD 301s carry Content-Type, Location and
// Vary: Accept-Encoding (CF-Cache-Status: BYPASS). Only external (full-URL)
// redirects answer non-GET/HEAD with 301 (Location, Content-Length: 0,
// CF-Cache-Status: DYNAMIC, no Content-Type or Vary); local redirects (exact,
// wildcard or catch-all) leave non-GET/HEAD to Render's bare 200.
func redirectSite(t *testing.T) *Handler {
	t.Helper()
	h, _ := newTestHandler(t, Site{
		Headers: []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "SAMEORIGIN"}},
		Routes: []appv1alpha1.StaticRoute{
			{Type: "redirect", Source: "/ext/*", Destination: "https://cdn.example.com/ext/*"},
			{Type: "redirect", Source: "/ext-exact", Destination: "https://cdn.example.com/rss"},
			{Type: "redirect", Source: "/loc/*", Destination: "/target/*"},
			{Type: "redirect", Source: "/exact", Destination: "/index.html"},
			{Type: "redirect", Source: "/tagged/*", Destination: "https://cdn.example.com/t/*?src=rule#top"},
			{Type: "redirect", Source: "/broken/*", Destination: "/" + strings.Repeat(":splat/", 250)},
			{Type: "rewrite", Source: "/spa/*", Destination: "/index.html"},
		},
	}, map[string]Object{key("index.html"): {Body: []byte("HOME"), ContentType: "text/html"}})
	return h
}

func TestRedirectCarriesTheRequestQuery(t *testing.T) {
	h := redirectSite(t)
	for _, tc := range []struct{ path, location string }{
		{"/ext/foo.jpg?v=1&x=2", "https://cdn.example.com/ext/foo.jpg?v=1&x=2"},
		{"/ext/foo.jpg", "https://cdn.example.com/ext/foo.jpg"},
		{"/ext/foo.jpg?", "https://cdn.example.com/ext/foo.jpg"},
		{"/loc/x.txt?q=1", "/target/x.txt?q=1"},
		// The destination's own query stays first; the visitor's follows it,
		// and the fragment stays last.
		{"/tagged/x.png?v=2", "https://cdn.example.com/t/x.png?src=rule&v=2#top"},
		// A raw "#" a client sent stays query text, never the fragment.
		{"/tagged/x.png?v=2#a", "https://cdn.example.com/t/x.png?src=rule&v=2%23a#top"},
		// Past the "?" a reverse solidus cannot move the Location's host.
		{`/ext/x?q=a\b`, `https://cdn.example.com/ext/x?q=a\b`},
	} {
		rec := do(h, http.MethodGet, tc.path)
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != tc.location {
			t.Errorf("GET %s => %d Location=%q, want 301 %q", tc.path, rec.Code, rec.Header().Get("Location"), tc.location)
		}
	}
}

var redirectForbiddenHeaders = []string{
	"X-Frame-Options",
	"Strict-Transport-Security",
	"Cache-Control",
	"X-Content-Type-Options",
}

func assertRedirectRead(t *testing.T, rec *httptest.ResponseRecorder, label, method, wantLocation string) {
	t.Helper()
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != wantLocation {
		t.Fatalf("%s => %d Location=%q, want 301 %q", label, rec.Code, rec.Header().Get("Location"), wantLocation)
	}
	if got := rec.Header().Get("Content-Type"); got != "text/html; charset=utf-8" {
		t.Errorf("%s Content-Type=%q, want text/html; charset=utf-8", label, got)
	}
	if got := rec.Header().Get("Vary"); got != "Accept-Encoding" {
		t.Errorf("%s Vary=%q, want Accept-Encoding", label, got)
	}
	if got := rec.Header().Get("Cf-Cache-Status"); got != "BYPASS" {
		t.Errorf("%s CF-Cache-Status=%q, want BYPASS", label, got)
	}
	for _, name := range redirectForbiddenHeaders {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("%s 301 carried %s=%q", label, name, got)
		}
	}
	if method == http.MethodHead && rec.Body.Len() != 0 {
		t.Errorf("%s HEAD 301 body %q, want none", label, rec.Body)
	}
}

func assertBareDynamicOK(t *testing.T, rec *httptest.ResponseRecorder, label string) {
	t.Helper()
	if rec.Code != http.StatusOK || rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != "0" {
		t.Fatalf("%s => %d len=%q body=%q, want bare 200", label, rec.Code, rec.Header().Get("Content-Length"), rec.Body)
	}
	if got := rec.Header().Get("Cf-Cache-Status"); got != "DYNAMIC" {
		t.Errorf("%s CF-Cache-Status=%q, want DYNAMIC", label, got)
	}
	for _, name := range append([]string{"Location", "Content-Type", "Vary"}, redirectForbiddenHeaders...) {
		if got := rec.Header().Get(name); got != "" {
			t.Errorf("%s bare 200 carried %s=%q, want none", label, name, got)
		}
	}
}

func TestExternalRedirectAnswersEveryMethod(t *testing.T) {
	h := redirectSite(t)
	readMethods := []string{http.MethodGet, http.MethodHead}
	otherMethods := []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions}

	for _, tc := range []struct{ path, location string }{
		{"/ext/map.jpg?v=1", "https://cdn.example.com/ext/map.jpg?v=1"},
		{"/ext-exact?v=1", "https://cdn.example.com/rss?v=1"},
	} {
		for _, method := range readMethods {
			assertRedirectRead(t, do(h, method, tc.path), method+" "+tc.path, method, tc.location)
		}
		for _, method := range otherMethods {
			rec := do(h, method, tc.path)
			if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != tc.location {
				t.Fatalf("%s %s => %d Location=%q, want external 301 %q", method, tc.path, rec.Code, rec.Header().Get("Location"), tc.location)
			}
			if rec.Body.Len() != 0 || rec.Header().Get("Content-Length") != "0" {
				t.Errorf("%s %s body=%q Content-Length=%q, want empty 0", method, tc.path, rec.Body, rec.Header().Get("Content-Length"))
			}
			if got := rec.Header().Get("Cf-Cache-Status"); got != "DYNAMIC" {
				t.Errorf("%s %s CF-Cache-Status=%q, want DYNAMIC", method, tc.path, got)
			}
			for _, name := range append([]string{"Content-Type", "Vary"}, redirectForbiddenHeaders...) {
				if got := rec.Header().Get(name); got != "" {
					t.Errorf("%s %s external 301 carried %s=%q, want none", method, tc.path, name, got)
				}
			}
		}
	}
}

func TestLocalRedirectLeavesOtherMethodsBareOK(t *testing.T) {
	h := redirectSite(t)
	catchAll, _ := newTestHandler(t, Site{
		Headers: []appv1alpha1.StaticHeader{{Path: "/*", Name: "X-Frame-Options", Value: "SAMEORIGIN"}},
		Routes:  []appv1alpha1.StaticRoute{{Type: "redirect", Source: "/*", Destination: "/index.html"}},
	}, map[string]Object{key("index.html"): {Body: []byte("HOME"), ContentType: "text/html"}})
	readMethods := []string{http.MethodGet, http.MethodHead}
	otherMethods := []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch, http.MethodOptions}

	for _, tc := range []struct {
		name           string
		handler        *Handler
		path, location string
	}{
		{"wildcard local", h, "/loc/x.txt?q=1", "/target/x.txt?q=1"},
		{"exact local", h, "/exact", "/index.html"},
		{"catch-all local", catchAll, "/no-such-path", "/index.html"},
	} {
		for _, method := range readMethods {
			assertRedirectRead(t, do(tc.handler, method, tc.path), tc.name+" "+method+" "+tc.path, method, tc.location)
		}
		for _, method := range otherMethods {
			assertBareDynamicOK(t, do(tc.handler, method, tc.path), tc.name+" "+method+" "+tc.path)
		}
	}

	// A local target that fails to expand is refused 400 on GET/HEAD (rules
	// included), and keeps the bare 200 for other methods.
	brokenPath := "/broken/" + strings.Repeat("a", 100)
	for _, method := range readMethods {
		rec := do(h, method, brokenPath)
		if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" || rec.Header().Get("X-Frame-Options") != "SAMEORIGIN" {
			t.Errorf("%s broken => %d Location=%q headers %v, want 400 with custom headers", method, rec.Code, rec.Header().Get("Location"), rec.Header())
		}
	}
	for _, method := range otherMethods {
		assertBareDynamicOK(t, do(h, method, brokenPath), method+" broken")
	}

	// A local rewrite, and git metadata (never part of a site), keep w8/319's
	// bare 200 for another method.
	for _, p := range []string{"/spa/x", "/ext/.git/config"} {
		assertBareDynamicOK(t, do(h, http.MethodPost, p), "POST "+p)
	}
}
