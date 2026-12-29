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
	"slices"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/cachepolicy"
)

// Render's static sites sit behind Cloudflare's cache, which writes their
// answers' fields in orders of its own (captured 2026-12-27 on vue, hugo,
// create-react-app, gatsby, sveltekit-static and wc3v .onrender.com,
// w8-routine/537, docs/render-artifacts/edge-headers.md § A static site's
// answers). After Date, Content-Type, the framing and Connection, a file's
// answer reads its Cache-Control first, then the origin's fields by name in
// lower case, Server among them, and CF-RAY last; the site's own answers,
// which Render's origin sends with no Server, read their fields by name and
// end with cf-cache-status and Cloudflare's Server. Only this server knows
// which answer is which, so it lists each one's order in edgeOrderHeader:
// bex's tenant edge writes the answer in that order (its Traefik build's
// patch 0022, which the edge plugin's staticSite instance points at the
// field) and never sends the field on. An answer it lists no order for, an
// external rewrite's or an error's, reads as an app's.

// edgeOrderHeader is the field each answer's order is listed in. It must
// equal the edge plugin's edgeOrderHeader
// (deploy/gitops/charts/traefik-plugins/clientipheaders);
// scripts/gitops-checks/traefik-entrypoints-sanitize-client-identity.sh
// fails when the two drift.
const edgeOrderHeader = "X-Bex-Edge-Order"

// edgeHTTP2Header marks a request that reached the edge over HTTP/2. The edge
// plugin's staticSite instance sets it, as Traefik's forwarder reaches this
// server over HTTP/1.1 whatever the client spoke: Cloudflare writes the
// cf-cache-status of a GET's answer it decodes after the origin's fields
// over HTTP/2, where over HTTP/1.1 it sits among them. A forged mark only
// moves that field in its sender's own answer. It must equal the plugin's.
const edgeHTTP2Header = "X-Bex-Edge-Http2"

// edgeLeadFields are the fields the edge writes ahead of the origin's in
// every answer, whatever the list says, and so are never listed.
var edgeLeadFields = []string{"Date", "Content-Type", "Content-Length", "Transfer-Encoding", "Connection"}

// edgeAddedFields are the fields the edge adds to every answer of this
// server's: the Rndr-Id the edge plugin mints and Cloudflare's Server.
var edgeAddedFields = []string{"Rndr-Id", "Server"}

// cacheStatusKey is the canonical key of the CF-Cache-Status every answer
// carries (cachestatus.go).
var cacheStatusKey = http.CanonicalHeaderKey(cachepolicy.StatusHeader)

// listEdgeOrder lists hdr's order in edgeOrderHeader: the fields head names,
// then the others by name in lower case, Rndr-Id and Server among them, then
// those tail names, each only if the answer carries it, under its canonical
// key but for the revalidatedCacheControl head may name. CF-RAY, which the
// edge writes last, is never listed.
func listEdgeOrder(hdr http.Header, head, tail []string) {
	carried := func(name string) bool {
		_, ok := hdr[http.CanonicalHeaderKey(name)]
		return ok || slices.Contains(edgeAddedFields, name)
	}
	placed := func(key string) bool {
		return slices.Contains(head, key) || slices.Contains(tail, key) ||
			key == "Cache-Control" && slices.Contains(head, revalidatedCacheControl)
	}
	var rest []string
	for key := range hdr {
		if !placed(key) && !slices.Contains(edgeLeadFields, key) && !slices.Contains(edgeAddedFields, key) &&
			key != "Cf-Ray" && key != edgeOrderHeader {
			rest = append(rest, key)
		}
	}
	for _, key := range edgeAddedFields {
		if !placed(key) {
			rest = append(rest, key)
		}
	}
	slices.SortFunc(rest, func(a, b string) int { return strings.Compare(strings.ToLower(a), strings.ToLower(b)) })
	order := make([]string, 0, len(head)+len(rest)+len(tail))
	for _, key := range head {
		if carried(key) {
			order = append(order, key)
		}
	}
	order = append(order, rest...)
	for _, key := range tail {
		if carried(key) {
			order = append(order, key)
		}
	}
	hdr.Set(edgeOrderHeader, strings.Join(order, ", "))
}

// listOwnOrder lists the order of an answer of the site's own, which Render's
// origin sends with no Server of its own: a route redirect, a bare 404, the
// empty 200 to another method. Cloudflare writes its fields by name, then
// cf-cache-status and its own Server (vue's /nope-537.js → 301
// /index.html: location, rndr-id, vary, cf-cache-status, Server).
func listOwnOrder(hdr http.Header) {
	listEdgeOrder(hdr, nil, []string{cacheStatusKey, "Server"})
}

// edgeCopyLife is how long Cloudflare's cache answers with a static site's
// file before it revalidates its copy with Render's origin, whatever lifetime
// the file's Cache-Control names: 57 files of eleven sites read HIT until 296
// seconds after their MISS and EXPIRED from 304 on, those a header rule gives
// max-age=86400 or 31536000 among them (captured 2026-12-29, w8-routine/559).
const edgeCopyLife = 300 * time.Second

// revalidatedCacheControl is how the list names the Cache-Control of a copy
// Cloudflare has revalidated. Its cache then writes the name as the origin
// sent it, where it wrote Cache-Control, its own spelling, on the MISS that
// stored the copy and each HIT since (the same capture, 570 of 570 HITs and
// then 171 of 171 answers). The edge writes the name as it is listed (its
// Traefik build's patch 0034).
const revalidatedCacheControl = "cache-control"

// edgeRevalidated reports whether Cloudflare would have revalidated a copy of
// obj stored when this server fetched it. This server never expires its own,
// which reads HIT all along (cachestatus.go).
func edgeRevalidated(obj Object) bool {
	return time.Since(time.Unix(0, obj.fetched)) >= edgeCopyLife
}

// listFileOrder lists the order of the answer with code to r for a file,
// its 404.html page included, of compression class, which this server sent in
// coding ("" for identity), as Cloudflare's cache writes it, from a copy it
// has revalidated or not (edgeRevalidated):
//
//   - Cache-Control first, as revalidatedCacheControl on a stored copy it has
//     revalidated. A stored copy (HIT) then reads its Age, and its
//     Accept-Ranges after the origin's fields; a copy fetched from the origin
//     (MISS, EXPIRED) its Accept-Ranges after Cache-Control. A 206 reads its
//     Age after the origin's fields.
//   - cf-cache-status after the origin's fields, but among them, by name,
//     where Cloudflare decodes a fetched copy, Render's origin's Brotli of a
//     type it compresses for a client that does not take Brotli, unless it
//     answers a GET over HTTP/2.
//   - A coding Cloudflare writes itself, its gzip of what it decoded and an
//     icon's, last; Render's origin's Brotli among the origin's fields. A
//     stored icon Cloudflare encodes reads its ETag, which Cloudflare
//     weakens, after the origin's fields too.
//   - A 304 reads in orders of its own: a type Render's origin compresses
//     X-Content-Type-Options, Vary and Age after Cache-Control, an icon Age
//     and X-Content-Type-Options, and any other type its Age after the
//     origin's fields.
func listFileOrder(hdr http.Header, r *http.Request, code int, class compression, coding string, revalidated bool) {
	status := hdr.Get(cacheStatusKey)
	stored := status == "HIT"
	head := []string{"Cache-Control"}
	if stored && revalidated {
		head[0] = revalidatedCacheControl
	}
	var tail []string
	if code == http.StatusNotModified {
		switch class {
		case originCompressed:
			head = append(head, "X-Content-Type-Options", "Vary", "Age")
		case edgeCompressed:
			head = append(head, "Age", "X-Content-Type-Options")
		default:
			tail = append(tail, "Age")
		}
		listEdgeOrder(hdr, head, append(tail, cacheStatusKey))
		return
	}
	if code == http.StatusPartialContent {
		tail = append(tail, "Age")
	} else {
		head = append(head, "Age")
	}
	edgeCoded := coding == codingGzip || coding != "" && class == edgeCompressed
	if stored {
		tail = append(tail, "Accept-Ranges")
		if class == edgeCompressed && coding != "" {
			tail = append(tail, "Etag")
		}
	} else {
		head = append(head, "Accept-Ranges")
	}
	fetched := status == "MISS" || status == "EXPIRED"
	decoded := class == originCompressed && coding != codingBrotli
	lateStatus := r.Method == http.MethodGet && r.Header.Get(edgeHTTP2Header) != ""
	if !fetched || !decoded || lateStatus {
		tail = append(tail, cacheStatusKey)
	}
	if edgeCoded {
		tail = append(tail, "Content-Encoding")
	}
	listEdgeOrder(hdr, head, tail)
}
