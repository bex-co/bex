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

// Package notserving writes the responses bex gives a public host it is
// deliberately not serving. The activator and the static-server both answer a
// suspended service, so its page lives here once and cannot drift (w4/669).
package notserving

import (
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"github.com/bex-co/bex/lego/operator/internal/edgecache"
)

// Render's X-Render-Routing header and its suspension values (captured
// 2026-11-27, docs/render-artifacts/edge-headers.md, w4/755): suspend-by-user
// for an owner-requested suspension, suspend for a platform suspension.
const (
	RoutingHeader        = "X-Render-Routing"
	RoutingSuspend       = "suspend"
	RoutingSuspendByUser = "suspend-by-user"
)

// SuspendedOptions describes which service and suspension hold produced a
// suspended-host response (w4/755, w9/m788).
type SuspendedOptions struct {
	// Platform is true when any platform hold (free hours, bandwidth,
	// crashloop, billing enforcement) is active on the service.
	Platform bool
	// StaticSite is true for a static site (behind Cloudflare's static-site
	// cache rule on Render, where owner-suspended GET/HEAD answers BYPASS).
	StaticSite bool
}

// WriteSuspended answers a suspended service's public host with Render's exact
// "Service Suspended" HTML response (captured 2026-12-05,
// docs/render-artifacts/suspended-response.md, w9/m788): 503,
// Content-Type: text/html; charset=utf-8, Content-Length matching the HTML
// bytes (with an empty body for HEAD), X-Render-Routing, and CF-Cache-Status,
// for every HTTP method and Accept header, with no Retry-After and no
// Cache-Control. It touches nothing: the caller has already decided not to
// serve or wake the App.
//
// An owner-suspended web service answers x-render-routing: suspend-by-user,
// cf-cache-status: DYNAMIC, and SuspendedPage (256 bytes); an owner-suspended
// static site answers the same page with cf-cache-status: BYPASS and
// Vary: Accept-Encoding to GET/HEAD (DYNAMIC otherwise). Any platform
// suspension answers x-render-routing: suspend, cf-cache-status: DYNAMIC, and
// PlatformSuspendedPage (243 bytes) for every method.
func WriteSuspended(w http.ResponseWriter, r *http.Request, opts SuspendedOptions) {
	routing := RoutingSuspendByUser
	page := SuspendedPage
	cacheStatus := "DYNAMIC"
	hdr := w.Header()
	if opts.Platform {
		routing = RoutingSuspend
		page = PlatformSuspendedPage
	} else if opts.StaticSite && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
		cacheStatus = "BYPASS"
		hdr.Set("Vary", "Accept-Encoding")
	}
	hdr.Del("Retry-After")
	hdr.Del("Cache-Control")
	hdr.Set(RoutingHeader, routing)
	hdr.Set(edgecache.StatusHeader, cacheStatus)
	hdr.Set("Content-Type", "text/html; charset=utf-8")
	hdr.Set("Content-Length", strconv.Itoa(len(page)))
	w.WriteHeader(http.StatusServiceUnavailable)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, page)
	}
}

// Write answers a host bex is deliberately not serving: 503 with retryAfter,
// a page for an explicit text/html, JSON for an explicit application/json,
// and plain text for everything else.
func Write(w http.ResponseWriter, r *http.Request, retryAfter, page, json, text string) {
	w.Header().Set("Retry-After", retryAfter)
	negotiate(w, r, http.StatusServiceUnavailable, page, json, text)
}

// negotiate answers status with a page for an explicit text/html, JSON for an
// explicit application/json, and plain text for everything else.
func negotiate(w http.ResponseWriter, r *http.Request, status int, page, json, text string) {
	switch {
	case AcceptsMedia(r.Header.Values("Accept"), "text/html"):
		WriteHTMLPage(w, r, status, page)
	case AcceptsMedia(r.Header.Values("Accept"), "application/json"):
		WriteBody(w, r, status, "application/json", json)
	default:
		WriteBody(w, r, status, "text/plain; charset=utf-8", text)
	}
}

// AcceptsMedia reports whether the Accept header values name want explicitly
// with a non-zero q. Deliberately exact: a wildcard `*/*` (or no Accept at all)
// is NOT a request for any particular representation, so callers fall through
// to their own default rather than guessing a document for a curl.
func AcceptsMedia(values []string, want string) bool {
	for _, value := range values {
		for item := range strings.SplitSeq(value, ",") {
			mediaType, params, err := mime.ParseMediaType(strings.TrimSpace(item))
			if err != nil || !strings.EqualFold(mediaType, want) {
				continue
			}
			if rawQ, ok := params["q"]; ok {
				q, err := strconv.ParseFloat(rawQ, 64)
				if err != nil || q <= 0 {
					continue
				}
			}
			return true
		}
	}
	return false
}

// WriteHTMLPage writes a default page: no-store, HTML, and no body for HEAD.
func WriteHTMLPage(w http.ResponseWriter, r *http.Request, status int, page string) {
	WriteBody(w, r, status, "text/html; charset=utf-8", page)
}

// WriteBody is WriteHTMLPage's non-document sibling: the same no-store,
// HEAD-aware shape for a body whose content type the caller names.
func WriteBody(w http.ResponseWriter, r *http.Request, status int, contentType, body string) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", contentType)
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = io.WriteString(w, body)
	}
}

// Render's exact suspended HTML pages (captured 2026-12-05,
// docs/render-artifacts/suspended-response.md): 256 bytes for an owner
// suspension (x-render-routing: suspend-by-user) and 243 bytes for a platform
// suspension (x-render-routing: suspend).
const (
	SuspendedPage = "<!DOCTYPE html>\n" +
		"<html lang=\"en\">\n" +
		"<head>\n" +
		"    <meta charset=\"UTF-8\">\n" +
		"    <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\" />\n" +
		"    <title>Service Suspended</title>\n" +
		"</head>\n" +
		"<body>\n" +
		"This service has been suspended by its owner.\n" +
		"</body>\n" +
		"</html>\n"

	PlatformSuspendedPage = "<!DOCTYPE html>\n" +
		"<html lang=\"en\">\n" +
		"<head>\n" +
		"    <meta charset=\"UTF-8\">\n" +
		"    <meta name=\"viewport\" content=\"width=device-width, initial-scale=1\" />\n" +
		"    <title>Service Suspended</title>\n" +
		"</head>\n" +
		"<body>\n" +
		"This service has been suspended.\n" +
		"</body>\n" +
		"</html>\n"
)
