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
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// renderEmptyMissKeyBytes is the length of a looked-up key, in decoded bytes
// and without the leading slash, from which Render's static sites answer the
// empty 200 (w8-routine/500, captured 2026-12-24 on wc3v.onrender.com,
// create-react-app.onrender.com, vue.onrender.com and
// sveltekit-static.onrender.com): a key of 949 bytes gets the site's miss and
// one of 950 the empty 200, as `/<948 bytes>/` does, whose key ends in
// index.html. A query does not count.
const renderEmptyMissKeyBytes = 950

// answersEmptyMiss reports whether Render's static sites answer a GET or HEAD
// of requestPath with the empty 200 before any rule: a path that is not UTF-8
// once decoded, which no object key can name (w8-routine/483), or one whose
// looked-up key is renderEmptyMissKeyBytes or longer (w8-routine/500).
func answersEmptyMiss(requestPath string) bool {
	return !utf8.ValidString(requestPath) ||
		len(strings.TrimPrefix(lookupPath(requestPath), "/")) >= renderEmptyMissKeyBytes
}

// serveEmptyMiss answers a GET or HEAD of a path answersEmptyMiss names
// (`/%ff`, a Latin-1 `/caf%e9.txt`, 950 `x`) as Render's static sites do
// before any rule (w8-routine/483, captured 2026-12-22 on four Render static
// sites and 2026-12-23 on vue.onrender.com, beeblog.onrender.com and
// wc3v.onrender.com; w8-routine/500 for the long key): 200 with an empty body,
// Content-Length: 0, the Last-Modified of the moment it is made, Accept-Ranges
// and Vary, and no Content-Type, cache policy, nosniff, HSTS or header rule
// (wc3v's "/*" rules are absent). The store is never asked, and the request
// counts as not_found: the site has no such file.
//
// Render's CDN stores the answer and reads requests against its copy as it does
// a file's (emptyCopy; captured 2026-12-31 on wc3v, create-react-app, vue and
// sveltekit-static .onrender.com, w8-routine/596): a stored copy carries its
// Age and answers a later If-Modified-Since with a 304, unless an If-None-Match
// goes with it, since it has no ETag to match. A Range gets the empty 416 of a
// body of no bytes, and with an If-Range, which nothing here matches, the 200.
// An answer to an Upgrade, which that CDN does not read, has no Vary.
func (h *Handler) serveEmptyMiss(w http.ResponseWriter, r *http.Request, site Site) {
	noteOutcome(r, outcomeNotFound)
	at, status := h.emptyCopy(r, site)
	hdr := w.Header()
	hdr.Set(cachepolicy.StatusHeader, status)
	hdr.Set("Last-Modified", at.UTC().Format(http.TimeFormat))
	if status == cachepolicy.StatusHit {
		hdr.Set("Age", strconv.Itoa(int(time.Since(at).Seconds())))
	}
	if r.Header.Get("Upgrade") == "" {
		hdr.Set("Vary", "accept-encoding")
	}
	code := http.StatusOK
	switch _, ifRange := r.Header["If-Range"]; {
	case status == cachepolicy.StatusHit && unmodifiedSince(r, at):
		code = http.StatusNotModified
	case !ifRange && rangeRead(r, 0):
		code = http.StatusRequestedRangeNotSatisfiable
		hdr.Del("Last-Modified")
		hdr.Set("Content-Range", "bytes */0")
		hdr.Set("Content-Length", "0")
	default:
		hdr.Set("Accept-Ranges", "bytes")
		hdr.Set("Content-Length", "0")
	}
	listEmptyMissOrder(hdr, r, code)
	w.WriteHeader(code)
}

// emptyCopy is the CF-Cache-Status Render's CDN would answer r, a request for
// the empty 200, with, and when the answer it sends was made: a copy it stored
// under r's host and path (edgeKey) less than edgeCopyLife ago, HIT, or else
// one its origin makes now, which it then stores, MISS where it held none and
// EXPIRED where it held an older one (18 of 18 paths read HIT until 298 seconds
// after their MISS and EXPIRED from 301 on). An Upgrade reads and stores none.
func (h *Handler) emptyCopy(r *http.Request, site Site) (at time.Time, status string) {
	if r.Header.Get("Upgrade") != "" {
		return time.Now(), cachepolicy.StatusMiss
	}
	key := edgeKey(r, site)
	at, marked := h.edgeCopies.madeAt(key)
	switch {
	case !marked:
		status = cachepolicy.StatusMiss
	case time.Since(at) >= edgeCopyLife:
		status = cachepolicy.StatusExpired
	default:
		return at, cachepolicy.StatusHit
	}
	return h.edgeCopies.mark(key), status
}

// unmodifiedSince reports whether r asks only for an answer made after at.
func unmodifiedSince(r *http.Request, at time.Time) bool {
	if _, ok := r.Header["If-None-Match"]; ok {
		return false
	}
	since, err := http.ParseTime(r.Header.Get("If-Modified-Since"))
	return err == nil && !at.Truncate(time.Second).After(since)
}
