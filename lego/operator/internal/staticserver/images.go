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
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/bex-co/bex/lego/operator/internal/staticmanifest"
)

// An image's forms (w8-routine/m1002, docs/ADR029-static-sites.md § Images,
// docs/render-artifacts/static-site-images.md). Cloudflare's Polish, in front
// of Render's static sites, sends a PNG, a JPEG or a GIF re-encoded smaller: as
// WebP to a client whose Accept names it, in the image's own format to any
// other.
// A publish stores both forms beside the revision (variants.go), so this
// server encodes nothing: it picks one.

const (
	// webpType is the media type a client names to be sent WebP.
	webpType = "image/webp"
	// polishedKey is the field Polish says in what it did to an image.
	polishedKey = "Cf-Polished"
)

// imageForms is which forms of the image being served its publish stored.
type imageForms struct{ webp, smaller bool }

// imageForms is which forms of the file served from servedPath can be sent in
// its place, going by the headers the response has so far: none but for an
// image the site serves under its own type, whose Cache-Control does not
// forbid transforming it and whose Vary names nothing but Accept-Encoding, as
// Polish has it. The revision's manifest says which exist, so none is asked of
// the store; a revision with no manifest has none.
func (h *Handler) imageForms(ctx context.Context, site Site, servedPath string, hdr http.Header) imageForms {
	t := renderType(servedPath)
	if !reencodedType(t) || hdr.Get("Content-Type") != t || transformForbidden(hdr) {
		return imageForms{}
	}
	for _, line := range hdr.Values("Vary") {
		for name := range strings.SplitSeq(line, ",") {
			if !strings.EqualFold(strings.TrimSpace(name), "Accept-Encoding") {
				return imageForms{}
			}
		}
	}
	stored := func(form string) bool {
		size, ok := h.listed(ctx, site, staticmanifest.Name(form, servedPath))
		return ok && size >= 0
	}
	return imageForms{webp: stored(staticmanifest.ImageWebP), smaller: stored(staticmanifest.ImageSmaller)}
}

// mark gives the answer for an image of size published bytes what Polish says
// of one with these forms: that it was re-encoded and from how much, or that
// a WebP would have been no smaller, and, where there is one, that the answer
// goes by Accept. Every answer for the file says so, a 304 too.
func (f imageForms) mark(hdr http.Header, size int64) {
	switch {
	case f.webp:
		hdr["Vary"] = []string{"accept, accept-encoding"}
		hdr.Set(polishedKey, "ok, orig_size="+strconv.FormatInt(size, 10))
	case f.smaller:
		hdr.Set(polishedKey, "webp_bigger")
	}
}

// pick is the form a request with header is sent, "" for the published file:
// the WebP if it names that type in Accept at any weight but zero, whatever
// weight it gives the image's own, and a wildcard names none.
func (f imageForms) pick(header http.Header) string {
	switch {
	case f.webp && acceptsWebP(header):
		return staticmanifest.ImageWebP
	case f.smaller:
		return staticmanifest.ImageSmaller
	}
	return ""
}

// imageBody is the body of an image sent in form: the one its publish stored,
// read and leased as a stored coding is, or obj, the published file, when the
// store cannot give it. A Range addresses either, under the one strong tag of
// the published file, as on Render.
func (h *Handler) imageBody(r *http.Request, hdr http.Header, site Site, servedPath string, obj Object, form string) (out Object, release func()) {
	release = func() {}
	out, ok := h.storedVariant(r.Context(), site, servedPath, form)
	if ok {
		release, ok = h.leaseVariant(r, out)
	}
	if !ok {
		return obj, release
	}
	if form == staticmanifest.ImageWebP {
		hdr.Set("Content-Type", webpType)
	}
	return out, release
}

// acceptsWebP reports whether header's Accept names WebP.
func acceptsWebP(header http.Header) bool {
	for _, line := range header.Values("Accept") {
		for member := range strings.SplitSeq(line, ",") {
			mediaType, params, _ := strings.Cut(member, ";")
			if strings.EqualFold(strings.TrimSpace(mediaType), webpType) && qvalue(params) > 0 {
				return true
			}
		}
	}
	return false
}
