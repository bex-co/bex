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
	"maps"
	"net/http"
	"strings"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
	"github.com/bex-co/bex/lego/operator/internal/notserving"
)

// Every answer the static server sends reports how Render's CDN would have
// answered it, in CF-Cache-Status (w4/m703, captured on Render's static sites
// 2026-11-27): a published file reads MISS when this request fetched it from
// the origin or is the first for it under its host and path, which Render's CDN
// stores each apart (edgeCopy), and HIT after that, but MISS to any request with
// an Upgrade, "websocket" or another protocol, which the CDN never answers from
// a stored copy (captured 2026-12-30, w8-routine/580); the empty 200 for a path
// that is not UTF-8 or too long reads as a file does, and EXPIRED once its copy
// is 300 seconds old (emptyCopy); any other answer to a GET or HEAD, a missing
// file's 404 (its 404.html page too), a route redirect, an error and the
// suspended site's 503, reads BYPASS, but a HEAD of a missing path an answer has
// marked MISS (takeMissMark), and so does one an external rewrite relays, a 200
// its Cache-Control lets a shared cache store included (captured 2026-12-31,
// w8-routine/593); and an answer to any other method, DYNAMIC.
// A header rule cannot change it, as Cloudflare overwrites an origin's.
//
// A revision's objects never change, so the cache never expires one, where
// Render's CDN revalidates a file after 300 seconds and reports EXPIRED once;
// only the spelling of its Cache-Control follows (edgeCopyLife). Nor does a
// file carry the Age Render's HIT does, as the empty 200 alone does.

// defaultCacheStatus is the status of an answer to method that is not a
// published file.
func defaultCacheStatus(method string) string {
	if method == http.MethodGet || method == http.MethodHead {
		return "BYPASS"
	}
	return "DYNAMIC"
}

// fileCacheStatus is a published file's status: MISS or HIT by whether Render's
// edge would have it stored, whatever its Cache-Control says. That edge stores
// every file of a static site for 300 seconds, one under no-store, no-cache,
// private or a zero lifetime too: 247 such files of 163 sites read MISS or
// EXPIRED, then HIT, and none BYPASS (captured 2026-12-29, w8-routine/564).
//
// What no public site was found to send still opts a file out, by the web
// services' rules, and reads BYPASS: a Set-Cookie, a Vary past
// Accept-Encoding, a CDN-Cache-Control that forbids storing, and an expired
// Expires unless the Cache-Control names a lifetime above zero. A HEAD, a 304
// and a 206 read as the file they answer for.
func fileCacheStatus(stored bool, hdr http.Header) string {
	ttl, status := cachepolicy.ResponseTTL(http.StatusOK, hdr)
	if ttl <= 0 { // see whether anything but the Cache-Control opts it out
		rest := maps.Clone(hdr)
		rest.Del("Cache-Control")
		ttl, status = cachepolicy.ResponseTTL(http.StatusOK, rest)
	}
	if ttl <= 0 {
		return status
	}
	if stored {
		return cachepolicy.StatusHit
	}
	return cachepolicy.StatusMiss
}

// edgeOwnedHeaders are canonical response headers owned by Render's and bex's
// edge on static-site responses: CF-Cache-Status is written by staticserver,
// X-Render-Routing is written only by platform routing (suspended / no-deploy /
// no-server), Cf-Ray and Rndr-Id are minted by Traefik's clientipheaders
// sanitizer, X-Render-Origin-Server belongs to Render's web-service edge, and
// edgeOrderHeader lists the order the edge writes an answer in (edgeorder.go).
// A header rule naming one is accepted by the API and skipped on emit.
var edgeOwnedHeaders = map[string]struct{}{
	http.CanonicalHeaderKey(cachepolicy.StatusHeader): {},
	http.CanonicalHeaderKey(notserving.RoutingHeader): {},
	"Cf-Ray":                 {},
	rndrIDKey:                {},
	"X-Render-Origin-Server": {},
	edgeOrderHeader:          {},
}

// edgeWrittenHeaders are the headers the edge writes over any origin's, so an
// external rewrite's destination cannot send them: Cloudflare's own three, of
// which bex sends no Alt-Svc, as it serves no HTTP/3 (docs/ADR018/deploys.md),
// and the order bex's edge writes an answer in.
var edgeWrittenHeaders = map[string]struct{}{
	http.CanonicalHeaderKey(cachepolicy.StatusHeader): {},
	"Alt-Svc":       {},
	"Cf-Ray":        {},
	edgeOrderHeader: {},
}

// edgeOwnedHeader reports whether a header rule names a header Render's edge
// overwrites: the API accepts the rule, and it has no effect.
func edgeOwnedHeader(name string) bool {
	_, owned := edgeOwnedHeaders[http.CanonicalHeaderKey(strings.TrimSpace(name))]
	return owned
}
