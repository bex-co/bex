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
	"errors"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// The bodies of the tests' images: the server sends a form as stored, so they
// need not be images.
var (
	publishedImage = []byte(strings.Repeat("published ", 20))
	smallerImage   = []byte(strings.Repeat("smaller ", 15))
	webpImage      = []byte(strings.Repeat("webp ", 12))
)

const browserAccept = "image/avif,image/webp,image/apng,image/svg+xml,image/*,*/*;q=0.8"

// imageObjects is a site with the image at rel and the forms its publish
// stored.
func imageObjects(rel string, forms ...string) map[string]Object {
	objs := map[string]Object{key(rel): {Body: publishedImage, LastModified: time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)}}
	for _, form := range forms {
		objs[testSite.variantKeyFor(form, "/"+rel)] = Object{Body: map[string][]byte{staticmanifest.ImageWebP: webpImage, staticmanifest.ImageSmaller: smallerImage}[form]}
	}
	return objs
}

func accept(value string, more ...string) http.Header {
	h := http.Header{"Accept": {value}}
	for i := 0; i < len(more); i += 2 {
		h.Set(more[i], more[i+1])
	}
	return h
}

// assertImageAnswer checks an answer for an image whose publish stored forms:
// the body sent, with its type and length, and what is the published file's
// whatever the form.
func assertImageAnswer(t *testing.T, h *Handler, method, path string, header http.Header, want []byte, wantType, wantVary, wantPolished string) {
	t.Helper()
	rec := doWith(h, method, path, header)
	hdr := rec.Header()
	body := want
	if method == http.MethodHead {
		body = nil
	}
	if rec.Code != http.StatusOK || rec.Body.String() != string(body) {
		t.Errorf("%s %s with %v = %d %.20q, want 200 %.20q", method, path, header, rec.Code, rec.Body, body)
	}
	for name, value := range map[string]string{
		"Content-Type": wantType, "Vary": wantVary, polishedKey: wantPolished,
		"Content-Length": strconv.Itoa(len(want)), "Etag": contentETag(publishedImage, renderType(path)),
		"Last-Modified": "Thu, 31 Dec 2026 12:00:00 UTC", "Cache-Control": defaultCacheControl, "Accept-Ranges": "bytes",
		"Content-Encoding": "",
	} {
		if got := strings.Join(hdr.Values(name), " | "); got != value {
			t.Errorf("%s %s with %v: %s is %q, want %q", method, path, header, name, got, value)
		}
	}
}

// Each request is sent the form Render's edge sends it (captured 2026-12-31,
// docs/render-artifacts/static-site-images.md): WebP to an Accept that names
// it at any weight but zero, the image's own format to any other.
func TestAnImageGoesOutInTheFormTheRequestTakes(t *testing.T) {
	const both, polished = "accept, accept-encoding", "ok, orig_size=200"
	for _, path := range []string{"/a/photo.jpeg", "/a/logo.png", "/a/clip.gif"} {
		ownType := renderType(path)
		h, _ := newManifestHandler(t, Site{}, imageObjects(path[1:], staticmanifest.ImageWebP, staticmanifest.ImageSmaller))
		for _, value := range []string{browserAccept, webpType, "IMAGE/WEBP", "image/webp;q=0.1,image/png", "image/png, image/webp", "image/webp;foo=bar"} {
			assertImageAnswer(t, h, http.MethodGet, path, accept(value), webpImage, webpType, both, polished)
			assertImageAnswer(t, h, http.MethodHead, path, accept(value), webpImage, webpType, both, polished)
		}
		for _, value := range []string{"*/*", "image/*", "image/png", "image/avif", "text/html", "", "image/webp;q=0", "image/webp;q=0.0, image/png", "image/web", "ximage/webpx"} {
			assertImageAnswer(t, h, http.MethodGet, path, accept(value), smallerImage, ownType, both, polished)
			assertImageAnswer(t, h, http.MethodHead, path, accept(value), smallerImage, ownType, both, polished)
		}
		assertImageAnswer(t, h, http.MethodGet, path, http.Header{}, smallerImage, ownType, both, polished)
		assertImageAnswer(t, h, http.MethodGet, path, http.Header{"Accept": {"image/png", webpType}}, webpImage, webpType, both, polished)
	}
}

// A publish keeps a form only where it is smaller, and the answer follows what
// it kept: a revision with no form, one published before there were any, and
// one with no manifest send the published file as they did.
func TestAnImageWithoutAFormGoesOutAsPublished(t *testing.T) {
	const path = "/logo.png"
	for name, tc := range map[string]struct {
		forms          []string
		browser, other []byte
		browserType    string
		vary, polished string
	}{
		"the WebP alone": {[]string{staticmanifest.ImageWebP}, webpImage, publishedImage, webpType, "accept, accept-encoding", "ok, orig_size=200"},
		"the PNG alone":  {[]string{staticmanifest.ImageSmaller}, smallerImage, smallerImage, "image/png", "Accept-Encoding", "webp_bigger"},
		"neither":        {nil, publishedImage, publishedImage, "image/png", "Accept-Encoding", ""},
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := newManifestHandler(t, Site{}, imageObjects("logo.png", tc.forms...))
			assertImageAnswer(t, h, http.MethodGet, path, accept(browserAccept), tc.browser, tc.browserType, tc.vary, tc.polished)
			assertImageAnswer(t, h, http.MethodGet, path, accept("*/*"), tc.other, "image/png", tc.vary, tc.polished)
		})
	}
	t.Run("no manifest", func(t *testing.T) {
		h, origin := newTestHandler(t, Site{}, imageObjects("logo.png", staticmanifest.ImageWebP, staticmanifest.ImageSmaller))
		h.UseManifests()
		assertImageAnswer(t, h, http.MethodGet, path, accept(browserAccept), publishedImage, "image/png", "Accept-Encoding", "")
		for _, form := range staticmanifest.ImageForms {
			if k := testSite.variantKeyFor(form, path); storeGets(origin)[k] != 0 {
				t.Errorf("%s was asked of the store", k)
			}
		}
	})
}

// A Range counts the bytes of the form the request is sent, and the published
// file's tag matches in every form.
func TestAnImagesRangesAndConditionsGoByItsForm(t *testing.T) {
	h, _ := newManifestHandler(t, Site{}, imageObjects("logo.png", staticmanifest.ImageWebP, staticmanifest.ImageSmaller))
	tag := contentETag(publishedImage, "image/png")
	for _, tc := range []struct {
		accept string
		form   []byte
		typ    string
	}{{browserAccept, webpImage, webpType}, {"*/*", smallerImage, "image/png"}} {
		size := strconv.Itoa(len(tc.form))
		for _, row := range []struct {
			name             string
			header           http.Header
			code             int
			body, rangeField string
			typ              string
		}{
			{"a range", accept(tc.accept, "Range", "bytes=5-14"), 206, string(tc.form[5:15]), "bytes 5-14/" + size, tc.typ},
			{"a range past its end", accept(tc.accept, "Range", "bytes=150-"), 416, "", "bytes */" + size, ""},
			{"a resumed range", accept(tc.accept, "Range", "bytes=5-14", "If-Range", tag), 206, string(tc.form[5:15]), "bytes 5-14/" + size, tc.typ},
			{"a range of another file", accept(tc.accept, "Range", "bytes=5-14", "If-Range", `"other"`), 200, string(tc.form), "", tc.typ},
			{"the file the visitor has", accept(tc.accept, "If-None-Match", tag), 304, "", "", ""},
			{"another file", accept(tc.accept, "If-None-Match", `"other"`), 200, string(tc.form), "", tc.typ},
		} {
			rec := doWith(h, http.MethodGet, "/logo.png", row.header)
			hdr := rec.Header()
			if rec.Code != row.code || rec.Body.String() != row.body || hdr.Get("Content-Range") != row.rangeField || hdr.Get("Content-Type") != row.typ {
				t.Errorf("%s with Accept %.10s = %d %q, Content-Range %q, Content-Type %q; want %d %q, %q, %q", row.name, tc.accept,
					rec.Code, rec.Body, hdr.Get("Content-Range"), hdr.Get("Content-Type"), row.code, row.body, row.rangeField, row.typ)
			}
			if got := [3]string{hdr.Get("Etag"), hdr.Get("Vary"), hdr.Get(polishedKey)}; got != [3]string{tag, "accept, accept-encoding", "ok, orig_size=200"} {
				t.Errorf("%s with Accept %.10s: ETag, Vary and Cf-Polished are %q", row.name, tc.accept, got)
			}
		}
	}
}

// What the site says of an image wins: one its rules give another type, forbid
// transforming, encode or vary goes out as published, with their headers. A
// rewrite to an image, and another rule on one, change nothing.
func TestAHeaderRuleKeepsAnImageAsPublished(t *testing.T) {
	objs := imageObjects("logo.png", staticmanifest.ImageWebP, staticmanifest.ImageSmaller)
	for name, tc := range map[string]struct {
		rule StaticHeader
		want []byte
		vary string
	}{
		"another type":         {StaticHeader{Path: "/*", Name: "Content-Type", Value: "image/x-icon"}, publishedImage, "Accept-Encoding"},
		"no-transform":         {StaticHeader{Path: "/*", Name: "Cache-Control", Value: "public, no-transform"}, publishedImage, "Accept-Encoding"},
		"an encoding":          {StaticHeader{Path: "/*", Name: "Content-Encoding", Value: "br"}, publishedImage, "Accept-Encoding"},
		"a Vary of its own":    {StaticHeader{Path: "/*", Name: "Vary", Value: "Origin"}, publishedImage, "Origin | Accept-Encoding"},
		"Render's own Vary":    {StaticHeader{Path: "/*", Name: "Vary", Value: "accept-encoding"}, webpImage, "accept, accept-encoding"},
		"another cache policy": {StaticHeader{Path: "/*", Name: "Cache-Control", Value: "public, max-age=0, must-revalidate"}, webpImage, "accept, accept-encoding"},
	} {
		h, _ := newManifestHandler(t, Site{Headers: []StaticHeader{tc.rule}}, objs)
		rec := doWith(h, http.MethodGet, "/logo.png", accept(browserAccept))
		if got := rec.Header().Get(tc.rule.Name); rec.Body.String() != string(tc.want) || tc.rule.Name != "Vary" && got != tc.rule.Value {
			t.Errorf("%s: sent %.20q with %s %q", name, rec.Body, tc.rule.Name, got)
		}
		if got := strings.Join(rec.Header().Values("Vary"), " | "); got != tc.vary {
			t.Errorf("%s: Vary is %q, want %q", name, got, tc.vary)
		}
	}
	h, _ := newManifestHandler(t, Site{Routes: []StaticRoute{{Type: "rewrite", Source: "/brand", Destination: "/logo.png"}}}, objs)
	if rec := doWith(h, http.MethodGet, "/brand", accept(browserAccept)); rec.Body.String() != string(webpImage) || rec.Header().Get("Content-Type") != webpType {
		t.Errorf("a rewrite to the image = %d %.20q as %q, want its WebP", rec.Code, rec.Body, rec.Header().Get("Content-Type"))
	}
}

// A form the store has lost, or cannot be read just then, leaves the visitor
// with the published file, under its own type.
func TestALostFormGoesOutAsPublished(t *testing.T) {
	webpKey := testSite.variantKeyFor(staticmanifest.ImageWebP, "/logo.png")
	for name, lose := range map[string]func(*fakeOrigin){
		"gone":       func(o *fakeOrigin) { delete(o.objs, webpKey) },
		"unreadable": func(o *fakeOrigin) { o.errs[webpKey] = errors.New("the store is down") },
	} {
		h, origin := newManifestHandler(t, Site{}, imageObjects("logo.png", staticmanifest.ImageWebP, staticmanifest.ImageSmaller))
		lose(origin)
		assertImageAnswer(t, h, http.MethodGet, "/logo.png", accept(browserAccept), publishedImage, "image/png", "accept, accept-encoding", "ok, orig_size=200")
		if t.Failed() {
			t.Fatal(name)
		}
	}
}

// Two visitors who take different forms share one cached file: each form, and
// the published file whose tag they carry, is read from the store once.
func TestVisitorsWithDifferentAcceptsShareTheCache(t *testing.T) {
	h, origin := newManifestHandler(t, Site{}, imageObjects("logo.png", staticmanifest.ImageWebP, staticmanifest.ImageSmaller))
	for range 3 {
		assertImageAnswer(t, h, http.MethodGet, "/logo.png", accept(browserAccept), webpImage, webpType, "accept, accept-encoding", "ok, orig_size=200")
		assertImageAnswer(t, h, http.MethodGet, "/logo.png", accept("*/*"), smallerImage, "image/png", "accept, accept-encoding", "ok, orig_size=200")
	}
	assertStoreGets(t, origin, map[string]int{
		testManifestKey: 1, key("logo.png"): 1,
		testSite.variantKeyFor(staticmanifest.ImageWebP, "/logo.png"): 1, testSite.variantKeyFor(staticmanifest.ImageSmaller, "/logo.png"): 1,
	})
}

// Render's edge keeps a re-encoded image's 304 by name, where another
// image's has its last two fields after Cache-Control, and stores either:
// its Vary opts no image out of the cache.
func TestAReencodedImagesFieldOrder(t *testing.T) {
	h, _ := newManifestHandler(t, Site{}, imageObjects("logo.png", staticmanifest.ImageWebP, staticmanifest.ImageSmaller))
	conditional := accept(browserAccept, "If-None-Match", contentETag(publishedImage, "image/png"))
	for _, row := range []struct {
		name, want string
		header     http.Header
	}{
		{"fetched", "Cache-Control, Accept-Ranges, Cf-Polished, Etag, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, Cf-Cache-Status", accept(browserAccept)},
		{"stored", "Cache-Control, Cf-Polished, Etag, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, Accept-Ranges, Cf-Cache-Status", accept(browserAccept)},
		{"304", "Cache-Control, Cf-Polished, Etag, Last-Modified, Rndr-Id, Server, Strict-Transport-Security, Vary, X-Content-Type-Options, Cf-Cache-Status", conditional},
	} {
		if got := doWith(h, http.MethodGet, "/logo.png", row.header).Header().Get(edgeOrderHeader); got != row.want {
			t.Errorf("%s: order\n%q, want\n%q", row.name, got, row.want)
		}
	}
}

func TestReencodedSelectsPNGJPEGAndGIF(t *testing.T) {
	for path, want := range map[string]bool{
		"/a.png": true, "/a.PNG": true, "/a.jpg": true, "/a.jpeg": true, "/a.jpe": true, "/a.gif": true,
		"/a.webp": false, "/a.svg": false, "/favicon.ico": false, "/a.avif": false, "/a.png.txt": false, "/png": false,
	} {
		if got := Reencoded(path, 1000); got != want {
			t.Errorf("Reencoded(%q) = %t, want %t", path, got, want)
		}
	}
	if Reencoded("/a.png", maxReencodedBytes+1) {
		t.Error("an image past the bound is selected")
	}
}
