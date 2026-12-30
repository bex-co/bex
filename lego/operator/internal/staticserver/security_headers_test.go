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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's static sites send HSTS and nosniff on every file of the platform
// host (w8/194); on this older site a miss is the bare 404, with nosniff only
// (w8/322). A saved header rule replaces nosniff, but not HSTS: Render's
// default replaces the site's own HSTS rule there (w6/206).
func TestStaticResponsesCarryRendersSecurityHeaders(t *testing.T) {
	h, _ := newTestHandler(t, Site{Headers: []StaticHeader{
		{Path: "/custom/*", Name: "Strict-Transport-Security", Value: "max-age=60"},
		{Path: "/custom/*", Name: "X-Content-Type-Options", Value: "custom"},
	}}, map[string]Object{
		key("index.html"):      {Body: []byte("<p>hi</p>"), ContentType: "text/html"},
		key("app.js"):          {Body: []byte("x"), ContentType: "text/javascript"},
		key("custom/app.js"):   {Body: []byte("x"), ContentType: "text/javascript"},
		key("img/logo.png"):    {Body: []byte("png"), ContentType: "image/png"},
		key("404.html"):        {Body: []byte("<p>nope</p>"), ContentType: "text/html"},
		key("docs/index.html"): {Body: []byte("<p>docs</p>"), ContentType: "text/html"},
	})
	const hsts = "max-age=315360000; includeSubdomains; preload"
	check := func(label string, rec interface{ Header() http.Header }, wantHSTS, wantSniff string) {
		t.Helper()
		if got := rec.Header().Get("Strict-Transport-Security"); got != wantHSTS {
			t.Errorf("%s Strict-Transport-Security = %q, want %q", label, got, wantHSTS)
		}
		if got := rec.Header().Get("X-Content-Type-Options"); got != wantSniff {
			t.Errorf("%s X-Content-Type-Options = %q, want %q", label, got, wantSniff)
		}
	}
	for _, p := range []string{"/", "/app.js", "/img/logo.png", "/docs/"} {
		check("GET "+p, doWith(h, http.MethodGet, p, nil), hsts, "nosniff")
	}
	check("HEAD", doWith(h, http.MethodHead, "/app.js", nil), hsts, "nosniff")
	check("206", doWith(h, http.MethodGet, "/img/logo.png", http.Header{"Range": {"bytes=0-0"}}), hsts, "nosniff")
	first := doWith(h, http.MethodGet, "/app.js", nil)
	rec304 := doWith(h, http.MethodGet, "/app.js", http.Header{"If-None-Match": {first.Header().Get("Etag")}})
	if rec304.Code != http.StatusNotModified {
		t.Fatalf("conditional GET => %d, want 304", rec304.Code)
	}
	check("304", rec304, hsts, "nosniff")
	check("custom rule", doWith(h, http.MethodGet, "/custom/app.js", nil), hsts, "custom")

	assertBareNotFound(t, doWith(h, http.MethodGet, "/missing.js", nil))
}

// Render sends its HSTS default only on the onrender.com host, where it
// replaces the site's own HSTS rule; a custom domain carries the site's rule
// or no HSTS at all, and nosniff everywhere (w6/206, captured 2026-12-01 on
// delsol-clock.onrender.com against delsol.markgarrison.io and on
// v5-chriskrycho-com.onrender.com against v5.chriskrycho.com). The resolver
// marks the platform host, so this runs through it. Under a port, which the
// tenant edge passes on unless it is 443, the platform host reads as a custom
// domain (captured 2026-12-30 on eight sites, the 404.html page's on four,
// w8-routine/591).
func TestOnlyThePlatformHostCarriesRendersHSTSDefault(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	app := &appv1alpha1.App{
		// Created after the cutoff, so a miss serves the 404.html page.
		ObjectMeta: metav1.ObjectMeta{Name: appID, Namespace: "apps", CreationTimestamp: metav1.NewTime(SPAFallbackCutoff)},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeStaticSite, Expose: true, Subdomain: "mysite-ab12",
			Host:    "www.example.com",
			Hosts:   []string{"shop.example.com", "*.wild.example.com"},
			Headers: []appv1alpha1.StaticHeader{{Path: "/custom/*", Name: "Strict-Transport-Security", Value: "max-age=60"}},
		},
		Status: appv1alpha1.AppStatus{ActiveRevision: rev, StaticPrefix: appID + "/" + rev + "/"},
	}
	resolver := NewCachedResolver(asServed(fake.NewClientBuilder().WithScheme(scheme).WithObjects(app).Build()), "", "onbex.co")
	if err := resolver.Refresh(t.Context()); err != nil {
		t.Fatal(err)
	}
	h := New(resolver, newFakeOrigin(map[string]Object{
		key("index.html"):    {Body: []byte("<p>hi</p>"), ContentType: "text/html"},
		key("custom/app.js"): {Body: []byte("x"), ContentType: "text/javascript"},
		key("404.html"):      {Body: []byte("<p>nope</p>"), ContentType: "text/html"},
	}), 1<<20)
	const hsts = "max-age=315360000; includeSubdomains; preload"
	for _, tc := range []struct {
		host, path string
		code       int
		wantHSTS   string
	}{
		{"mysite-ab12.onbex.co", "/", 200, hsts},
		{"MySite-AB12.onbex.co", "/", 200, hsts},
		{"mysite-ab12.onbex.co", "/custom/app.js", 200, hsts},
		{"mysite-ab12.onbex.co", "/missing", 404, hsts},
		{"mysite-ab12.onbex.co:8443", "/", 200, ""},
		{"mysite-ab12.onbex.co:80", "/", 200, ""},
		{"mysite-ab12.onbex.co:8443", "/custom/app.js", 200, "max-age=60"},
		{"mysite-ab12.onbex.co:8443", "/missing", 404, ""},
		{"www.example.com:8443", "/", 200, ""},
		{"www.example.com:8443", "/custom/app.js", 200, "max-age=60"},
		{"www.example.com", "/", 200, ""},
		{"www.example.com", "/custom/app.js", 200, "max-age=60"},
		{"www.example.com", "/missing", 404, ""},
		{"shop.example.com", "/", 200, ""},
		{"shop.example.com", "/custom/app.js", 200, "max-age=60"},
		{"a.wild.example.com", "/", 200, ""},
		{"a.wild.example.com", "/custom/app.js", 200, "max-age=60"},
	} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			// Each method misses a path of its own: a HEAD of a path answered
			// before reads the origin's own answer (w8-routine/547).
			target := tc.path
			if tc.code == http.StatusNotFound {
				target += "-" + method
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, httptest.NewRequest(method, "https://"+tc.host+target, nil))
			hdr := rec.Header()
			if rec.Code != tc.code || hdr.Get("Strict-Transport-Security") != tc.wantHSTS || hdr.Get("X-Content-Type-Options") != "nosniff" {
				t.Errorf("%s %s%s = %d HSTS %q nosniff %q, want %d HSTS %q and nosniff",
					method, tc.host, tc.path, rec.Code, hdr.Get("Strict-Transport-Security"), hdr.Get("X-Content-Type-Options"), tc.code, tc.wantHSTS)
			}
		}
	}
}
