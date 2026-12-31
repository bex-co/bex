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
	"encoding/hex"
	"hash/maphash"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Render's edge stores an answer by the host the request names, its port
// included, and by the path it asks for, not by the site or the file (captured
// 2026-12-30 on vue, delsol-clock, whatseasonisitinhorizon and
// v5-chriskrycho-com .onrender.com and the last three's custom domains,
// w8-routine/581): a file stored for the onrender.com host reads MISS, then
// HIT, on the site's custom domain, under another port, as /index.html after /,
// and at each path a rewrite serves it for. No query plays a part, but each
// Origin a request names does (captured 2026-12-31 on vue and create-react-app
// .onrender.com, w8-routine/597).
//
// This server stores a file once for its site (Site.cacheKey), so it marks what
// Render's edge would hold: in Handler.edgeCopies the files it has answered
// with, the empty 200s (emptymiss.go) and the paths of external rewrites
// (proxyorder.go), and in Handler.missMarks the missing paths (missmark.go).

// maxEdgeCopies bounds the answers marked at once, on every site, in about
// 7 MiB: a flood of ports, of Origins, or of paths a rewrite or the empty 200
// answers, overwrites the oldest marks, and an answer that loses its mark only
// reads MISS once more, or as a rewritten path's first.
const maxEdgeCopies = 1 << 16

// edgeMarks is a set of marks, by a hash of their keys (edgeKey), in a ring of
// the order they were made in.
type edgeMarks struct {
	mu    sync.Mutex
	seed  maphash.Seed
	marks map[uint64]edgeMark
	ring  []uint64
	// next is the place in ring the next mark overwrites.
	next int
}

// edgeMark is a mark's place in the ring, and when it was last made.
type edgeMark struct {
	slot int
	at   time.Time
}

func newEdgeMarks(n int) *edgeMarks {
	return &edgeMarks{seed: maphash.MakeSeed(), marks: map[uint64]edgeMark{}, ring: make([]uint64, n)}
}

// mark marks key now, the time it returns, overwriting the oldest mark once the
// ring is full. A key marked already keeps its place.
func (m *edgeMarks) mark(key string) time.Time {
	k, now := maphash.String(m.seed, key), time.Now()
	m.mu.Lock()
	defer m.mu.Unlock()
	if old, marked := m.marks[k]; marked {
		m.marks[k] = edgeMark{old.slot, now}
		return now
	}
	if old := m.ring[m.next]; m.marks[old].slot == m.next {
		delete(m.marks, old)
	}
	m.ring[m.next], m.marks[k] = k, edgeMark{m.next, now}
	m.next = (m.next + 1) % len(m.ring)
	return now
}

// madeAt is when key was last marked, and whether it is.
func (m *edgeMarks) madeAt(key string) (at time.Time, marked bool) {
	k := maphash.String(m.seed, key)
	m.mu.Lock()
	defer m.mu.Unlock()
	mark, marked := m.marks[k]
	return mark.at, marked
}

// take clears key's mark, and reports whether it had one.
func (m *edgeMarks) take(key string) bool {
	k := maphash.String(m.seed, key)
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, marked := m.marks[k]; !marked {
		return false
	}
	delete(m.marks, k)
	return true
}

// edgeKey is what Render's edge would store site's answer to r under. The
// tenant edge has written r.Host in lower case and left port 443 out. The
// site's revision is part of it: Render drops every stored copy when a deploy
// goes live (https://render.com/docs/static-sites).
func edgeKey(r *http.Request, site Site) string {
	return r.Host + "\x00" + r.Header.Get("Origin") + "\x00" + site.cacheKey(edgePath(r.URL))
}

// escapedByte is a percent-encoded byte of a path, and unreserved the ones an
// encoding says nothing of (RFC 3986 section 2.3).
var (
	escapedByte = regexp.MustCompile(`%[0-9A-Fa-f]{2}`)
	unreserved  = regexp.MustCompile(`^[A-Za-z0-9._~-]$`)
)

// edgePath is u's path as Render's edge reads it: //a, /./a and /%61 are /a,
// and %2f is %2F, but not the / this server decodes it to (the same capture).
func edgePath(u *url.URL) string {
	return normalizePath(escapedByte.ReplaceAllStringFunc(u.EscapedPath(), func(e string) string {
		if b, _ := hex.DecodeString(e[1:]); unreserved.Match(b) {
			return string(b)
		}
		return strings.ToUpper(e)
	}))
}

// edgeCopy reports whether Render's edge would answer r, for a published file
// of site, from a copy it has stored, and whether it has revalidated that copy
// (edgeCopyLife); one it would fetch instead is stored from now on. A file this
// server fetched for r (cached unset) is one the edge would fetch too. Render's
// edge neither reads nor stores a copy for a request with an Upgrade (captured
// 2026-12-30, w8-routine/580, w8-routine/581).
func (h *Handler) edgeCopy(r *http.Request, site Site, cached bool) (stored, revalidated bool) {
	if r.Header.Get("Upgrade") != "" {
		return false, false
	}
	key := edgeKey(r, site)
	if at, marked := h.edgeCopies.madeAt(key); cached && marked {
		return true, time.Since(at) >= edgeCopyLife
	}
	h.edgeCopies.mark(key)
	return false, false
}
