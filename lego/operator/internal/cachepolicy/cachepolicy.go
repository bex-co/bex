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

// Package cachepolicy is what Render's two edge caches here share: the web
// services' edge cache (internal/edgecache) and the static server
// (internal/staticserver). It holds the status header and its values, how long
// a response's headers let the edge keep it, the If-None-Match match, which
// replica of a pool owns a key, and the empty start of a cache directory.
//
// It links nothing of bex and nothing of Kubernetes. The static server links
// it and not edgecache, so an edit to the web services' cache leaves
// /staticserver byte-identical and an operator deploy keeps its image pin
// (w37/m1136, TestAnUnrelatedEditLeavesTheStaticServerByteIdentical in
// cmd/staticserver).
package cachepolicy

import (
	"mime"
	"net/http"
	"strings"
	"time"
)

// StatusHeader is the response header Render reports cache status in, and
// these its values.
const (
	StatusHeader      = "CF-Cache-Status"
	StatusHit         = "HIT"
	StatusMiss        = "MISS"
	StatusExpired     = "EXPIRED"
	StatusRevalidated = "REVALIDATED"
	StatusUpdating    = "UPDATING"
	StatusStale       = "STALE"
	StatusBypass      = "BYPASS"
	StatusDynamic     = "DYNAMIC"
)

// Policy is the parsed freshness and revalidation policy for a cacheable
// response.
type Policy struct {
	TTL                  time.Duration
	StaleWhileRevalidate time.Duration
	StaleIfError         time.Duration
	MustRevalidate       bool
}

// ResponseTTL is the response half of Render's rules for an answer with code
// and header: how long to keep it, and the status to report when it is not
// kept. The static server reads it too, for a static site's files (w4/m703).
func ResponseTTL(code int, header http.Header) (time.Duration, string) {
	return responseTTLAt(code, header, time.Now())
}

func responseTTLAt(code int, header http.Header, now time.Time) (time.Duration, string) {
	pol, status := ResponsePolicy(code, header, now)
	return pol.TTL, status
}

// ResponsePolicy is Render's rules for an answer with code and header at now:
// the policy to keep it under, or the status to report when it is not kept.
func ResponsePolicy(code int, header http.Header, now time.Time) (Policy, string) {
	// 1xx, 5xx (never cached regardless of Cache-Control), 304 (must never be
	// stored standalone), and 401 (authentication challenge) always bypass.
	if code < 200 || code >= 500 || code == http.StatusNotModified || code == http.StatusUnauthorized {
		return Policy{}, StatusBypass
	}
	if len(header.Values("Set-Cookie")) > 0 {
		return Policy{}, StatusBypass
	}
	for _, v := range header.Values("Vary") {
		for field := range strings.SplitSeq(v, ",") {
			if f := strings.TrimSpace(field); f != "" && !strings.EqualFold(f, "Accept-Encoding") {
				return Policy{}, StatusBypass
			}
		}
	}
	if ct, _, _ := mime.ParseMediaType(header.Get("Content-Type")); ct == "text/event-stream" {
		return Policy{}, StatusDynamic
	}

	cdn := parseCacheControl(header.Values("CDN-Cache-Control"))
	active := cdn
	var cc cacheDirectives
	if !cdn.hasControl() {
		cc = parseCacheControl(header.Values("Cache-Control"))
		active = cc
	}
	if active.disablesCache() {
		return Policy{}, StatusBypass
	}

	pol := Policy{
		StaleWhileRevalidate: active.staleWhileRevalidate,
		StaleIfError:         active.staleIfError,
		MustRevalidate:       active.mustRevalidate,
	}
	if !cdn.hasControl() {
		if cdn.hasSWR {
			pol.StaleWhileRevalidate = cdn.staleWhileRevalidate
		}
		if cdn.hasSIE {
			pol.StaleIfError = cdn.staleIfError
		}
		if cdn.mustRevalidate {
			pol.MustRevalidate = true
		}
	}

	if ttl, ok := active.freshness(); ok {
		if ttl <= 0 || !statusAllowsExplicitCache(code, active.public) {
			return Policy{}, StatusBypass
		}
		pol.TTL = ttl
		return pol, ""
	}

	if ttl, ok := parseExpires(header, now); ok {
		// Only the governing header's public counts: reaching here means
		// CDN-Cache-Control carries no opt-out or freshness, so Cache-Control
		// governs (active == cc) and a TTL-less CDN-Cache-Control (e.g. bare
		// "public") stays inert, as in the max-age branch above.
		if ttl <= 0 || !statusAllowsExplicitCache(code, active.public) {
			return Policy{}, StatusBypass
		}
		pol.TTL = ttl
		return pol, ""
	}

	if ttl := defaultTTL(code); ttl > 0 {
		pol.TTL = ttl
		return pol, ""
	}
	return Policy{}, StatusBypass
}

// defaultTTL is Render's default TTL for a default-cacheable status when the
// response provides no explicit freshness directive (s-maxage, max-age, or
// Expires); zero means the status is not default-cacheable.
func defaultTTL(status int) time.Duration {
	switch status {
	case http.StatusOK, http.StatusPartialContent, http.StatusMovedPermanently:
		return 120 * time.Minute
	case http.StatusFound, http.StatusSeeOther:
		return 20 * time.Minute
	case http.StatusNotFound, http.StatusGone:
		return 3 * time.Minute
	}
	return 0
}

// statusAllowsExplicitCache reports whether a response with status code
// (already filtered to 200..499 excluding 304 and 401) may be cached when an
// explicit positive freshness lifetime is present. Default-cacheable statuses
// and RFC 9110/9111 cacheable statuses require only explicit freshness; other
// non-5xx statuses (such as 403 or 429) require an explicit public directive
// per RFC 9111 §3.
func statusAllowsExplicitCache(code int, public bool) bool {
	if defaultTTL(code) > 0 {
		return true
	}
	switch code {
	case http.StatusNonAuthoritativeInfo,
		http.StatusNoContent,
		http.StatusMultipleChoices,
		http.StatusTemporaryRedirect,
		http.StatusPermanentRedirect,
		http.StatusMethodNotAllowed,
		http.StatusRequestURITooLong:
		return true
	}
	return public
}

// Age is the Age the upstream gave a response (RFC 9111 §5.1): none,
// or one that is not a count of seconds, is zero, and one too large counts as
// 2^31 - 1 seconds (§1.2.2).
func Age(header http.Header) time.Duration {
	d, _ := parseDeltaSeconds(strings.TrimSpace(header.Get("Age")))
	return d
}
