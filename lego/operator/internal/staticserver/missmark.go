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
	"sync"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// A HEAD of a missing path answered since its last such HEAD reads what
// Render's origin answers a HEAD itself, MISS (captured 2026-12-28 on hugo,
// gatsby, jekyll and create-react-app .onrender.com, w8-routine/547): the bare
// 404's header whether or not the site publishes a 404.html, framing no body
// but the one byte of Brotli an empty body takes, for a client that takes br.
// Any other answer to a missing path, a GET's always, marks the path, and that
// HEAD clears the mark, so HEADs alone alternate: the page's (or the bare
// 404's) BYPASS, then the origin's MISS. A mark outlived 577 seconds on
// Render, and the query plays no part, as in Render's cache key.

// maxMissMarks bounds the paths marked at once, on every site: a flood of
// missing paths overwrites the oldest marks, and a path that loses its mark
// only answers its next HEAD as its first.
const maxMissMarks = 1 << 14

// takeMissMark reports whether r is a HEAD of a missing path of site marked by
// an answer since its last such HEAD, clearing the mark; any other request of
// the path marks it, but one with an Upgrade, which Render's CDN does not read
// (captured 2026-12-30, w8-routine/580). Each host has marks of its own
// (edgeKey).
func (h *Handler) takeMissMark(r *http.Request, site Site) bool {
	if r.Header.Get("Upgrade") != "" {
		return false
	}
	key := edgeKey(r, site)
	if r.Method == http.MethodHead && h.missMarks.take(key) {
		return true
	}
	h.missMarks.mark(key)
	return false
}

// emptyBrotli is the Brotli form of an empty body.
var emptyBrotli = sync.OnceValue(func() []byte { return brotliOf(nil) })

// serveMarkedHead answers a HEAD takeMissMark found marked, as Render's origin
// answers a HEAD of a missing path.
func serveMarkedHead(w http.ResponseWriter, r *http.Request) {
	w.Header().Set(cachepolicy.StatusHeader, cachepolicy.StatusMiss)
	writeBareNotFound(w, r, nil, emptyBrotli())
}
