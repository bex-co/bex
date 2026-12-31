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
// answer reads its Cache-Control, then the origin's fields by name in
// lower case, Server among them, and CF-RAY last; the site's own answers,
// which Render's origin sends with no Server, read their fields by name and
// end with cf-cache-status and Cloudflare's Server. Only this server knows
// which answer is which, so it lists each one's order in edgeOrderHeader:
// bex's tenant edge writes the answer in that order (its Traefik build's
// patch 0022, which the edge plugin's staticSite instance points at the
// field) and never sends the field on. An external rewrite's has an order of its
// own (proxyorder.go). An answer it lists no order for, an error's, reads as an
// app's.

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

// serverKey is the field Cloudflare names itself in.
const serverKey = "Server"

// rndrIDKey is the field the edge plugin mints a request's id in.
const rndrIDKey = "Rndr-Id"

// edgeAddedFields are the fields the edge adds to every answer of this
// server's: the Rndr-Id the edge plugin mints and Cloudflare's Server.
var edgeAddedFields = []string{rndrIDKey, serverKey}

// cacheStatusKey is the canonical key of the CF-Cache-Status every answer
// carries (cachestatus.go).
var cacheStatusKey = http.CanonicalHeaderKey(cachepolicy.StatusHeader)

// listEdgeOrder lists hdr's order in edgeOrderHeader: the fields head names,
// then the others by name in lower case, Rndr-Id and Server among them, then
// those tail names, each only if the answer carries it, under its canonical
// key but for the revalidatedCacheControl and the ownVaryName they may name. A
// head that starts with the file's Cache-Control follows the fields named before
// it, a header rule's Access-Control-Allow-Origin first (672 of 672 answers of
// 42 files, captured 2026-12-30, w8-routine/583). CF-RAY, which the edge writes
// last, is never listed.
func listEdgeOrder(hdr http.Header, head, tail []string) {
	named := slices.Concat(head, tail)
	rest := edgeFieldsByName(hdr, func(key string) bool {
		return slices.ContainsFunc(named, func(name string) bool { return strings.EqualFold(name, key) })
	})
	first := 0
	if len(head) > 0 && strings.EqualFold(head[0], "Cache-Control") {
		first, _ = placeByName(rest, "Cache-Control")
	}
	setEdgeOrder(hdr, slices.Concat(rest[:first], head, rest[first:], tail))
}

// edgeFieldsByName returns the keys of hdr, and of the fields the edge adds,
// by name in lower case, less those the edge places itself and those placed
// reports.
func edgeFieldsByName(hdr http.Header, placed func(key string) bool) []string {
	var keys []string
	for key := range hdr {
		if !slices.Contains(edgeLeadFields, key) && !slices.Contains(edgeAddedFields, key) &&
			key != "Cf-Ray" && key != edgeOrderHeader && !placed(key) {
			keys = append(keys, key)
		}
	}
	for _, key := range edgeAddedFields {
		if !placed(key) {
			keys = append(keys, key)
		}
	}
	slices.SortFunc(keys, compareFieldNames)
	return keys
}

func compareFieldNames(a, b string) int {
	return strings.Compare(strings.ToLower(a), strings.ToLower(b))
}

// placeByName returns name's place in keys, which are by name in lower case,
// and whether it is one of them.
func placeByName(keys []string, name string) (int, bool) {
	return slices.BinarySearchFunc(keys, name, compareFieldNames)
}

// setEdgeOrder lists order in edgeOrderHeader, less the fields the answer
// does not carry.
func setEdgeOrder(hdr http.Header, order []string) {
	order = slices.DeleteFunc(order, func(name string) bool {
		_, ok := hdr[http.CanonicalHeaderKey(name)]
		return !ok && !slices.Contains(edgeAddedFields, name)
	})
	hdr.Set(edgeOrderHeader, strings.Join(order, ", "))
}

// listOwnOrder lists the order of an answer of the site's own, which Render's
// origin sends with no Server of its own: a route redirect, a bare 404, the
// empty 200 to another method. Cloudflare writes its fields by name, then
// cf-cache-status and its own Server (vue's /nope-537.js → 301
// /index.html: location, rndr-id, vary, cf-cache-status, Server).
func listOwnOrder(hdr http.Header) {
	listEdgeOrder(hdr, nil, []string{cacheStatusKey, serverKey})
}

// listEmptyMissOrder lists the order of the answer with code to r for a path no
// key can name (serveEmptyMiss). Its Vary is Cloudflare's own (ownVaryName), and
// reads right ahead of Server, but to a GET over HTTP/1.1 ahead of Rndr-Id, and
// of cf-cache-status in a stored 200; a 304 has one order (captured 2026-12-31 on
// wc3v, create-react-app and vue .onrender.com, w8-routine/596). Its
// last-modified and content-range read in lower case to every request, and are
// listed so because to an Upgrade the edge would else write them by Go's
// canonical key (w8-routine/598).
func listEmptyMissOrder(hdr http.Header, r *http.Request, code int) {
	order := []string{"content-range", "last-modified", rndrIDKey, "Age", cacheStatusKey, serverKey}
	if code == http.StatusOK {
		order = []string{"last-modified", "Age", rndrIDKey, "Accept-Ranges", cacheStatusKey, serverKey}
	}
	next := serverKey
	if r.Method == http.MethodGet && r.Header.Get(edgeHTTP2Header) == "" && code != http.StatusNotModified {
		next = rndrIDKey
		if code == http.StatusOK && hdr.Get(cacheStatusKey) == cachepolicy.StatusHit {
			next = cacheStatusKey
		}
	}
	setEdgeOrder(hdr, slices.Insert(order, slices.Index(order, next), ownVaryName))
}

// edgeCopyLife is how long Cloudflare's cache answers with a static site's
// file before it revalidates its copy with Render's origin, whatever lifetime
// the file's Cache-Control names: 57 files of eleven sites read HIT until 296
// seconds after their MISS and EXPIRED from 304 on, those a header rule gives
// max-age=86400 or 31536000 among them (captured 2026-12-29, w8-routine/559).
// This server's copies never expire, and read HIT all along (cachestatus.go).
const edgeCopyLife = 300 * time.Second

// revalidatedCacheControl is how the list names the Cache-Control of a copy
// Cloudflare has revalidated. Its cache then writes the name as the origin
// sent it, where it wrote Cache-Control, its own spelling, on the MISS that
// stored the copy and each HIT since (the same capture, 570 of 570 HITs and
// then 171 of 171 answers). The edge writes the name as it is listed (its
// Traefik build's patch 0034).
const revalidatedCacheControl = "cache-control"

// maxFramedBytes is the largest file of a type Render's origin compresses
// whose Brotli this server takes to fit the 4 KiB that origin still names a
// length for (maxRangedBrotliBytes). Cloudflare places fields by that framing
// in answers this server sends without encoding the file, so it goes by the
// file's own size, which reads 760 of 775 files of 194 sites right (captured
// 2026-12-30, w8-routine/583).
const maxFramedBytes = 18 << 10

// edgeFile is what the order of an answer for a file goes by, beside the
// answer itself.
type edgeFile struct {
	class compression
	// framed is whether Render's origin names the length of the file's
	// Brotli, if its class has it compress the file (maxFramedBytes).
	framed bool
	// revalidated is whether Render's edge has revalidated its copy (edgeCopy).
	revalidated bool
	// reencoded is whether it is an image with a smaller form (images.go).
	reencoded bool
}

// cacheControl is the name the edge writes the file's Cache-Control under.
func (f edgeFile) cacheControl(stored bool) string {
	if stored && f.revalidated {
		return revalidatedCacheControl
	}
	return "Cache-Control"
}

// listFileOrder lists the order of the answer with code to r for file, its
// 404.html page included, which this server sent in coding ("" for identity),
// as Cloudflare's cache writes it. A 304 has an order of its own
// (listNotModifiedOrder); in any other:
//
//   - Cache-Control comes first, as revalidatedCacheControl on a stored copy
//     it has revalidated, and a range's Content-Range next. A stored copy
//     (HIT) then reads its Age, and its Accept-Ranges after the origin's
//     fields; a copy fetched from the origin (MISS, EXPIRED) its
//     Accept-Ranges after Cache-Control. A 206 reads its Age after the
//     origin's fields.
//   - cf-cache-status comes after the origin's fields, but ahead of them where
//     Cloudflare decodes a fetched copy, Render's origin's Brotli of a type it
//     compresses for a client that does not take Brotli, whose length that
//     origin named (296 of 296 files, captured 2026-12-30, w8-routine/583),
//     unless it answers a GET over HTTP/2.
//   - An ETag Cloudflare weakens comes ahead of the origin's fields too, so
//     of a header rule's Content-Security-Policy, but after them in a type
//     Cloudflare encodes itself, an icon or Markdown, on a stored copy or to a
//     HEAD (the same capture) that asks for no Upgrade (519 of 519 answers,
//     captured 2026-12-30, w8-routine/586).
//   - A fetched copy's 416 has no Content-Type, whose place, after the
//     Content-Range, the field that is last by name fills where a 304's third
//     place is (listNotModifiedOrder): for a type Render's origin compresses
//     and, for any, to an Upgrade (457 of 460 answers of the same capture).
//   - A coding Cloudflare writes itself, its gzip of what it decoded and an
//     icon's, comes last; Render's origin's Brotli among the origin's fields.
func listFileOrder(hdr http.Header, r *http.Request, code int, coding string, file edgeFile) {
	status := hdr.Get(cacheStatusKey)
	stored := status == cachepolicy.StatusHit
	if code == http.StatusNotModified {
		listNotModifiedOrder(hdr, r, stored, file)
		return
	}
	head := []string{file.cacheControl(stored), "Content-Range"}
	var tail []string
	if code == http.StatusPartialContent {
		tail = append(tail, "Age")
	} else {
		head = append(head, "Age")
	}
	if stored {
		tail = append(tail, "Accept-Ranges")
	} else {
		head = append(head, "Accept-Ranges")
	}
	fetched := status == cachepolicy.StatusMiss || status == cachepolicy.StatusExpired
	upgrade := r.Header.Get("Upgrade") != ""
	refused := code == http.StatusRequestedRangeNotSatisfiable
	decoded := file.class == originCompressed && coding != codingBrotli && !refused
	encoded := file.class == edgeCompressed && coding != ""
	lateStatus := r.Method == http.MethodGet && r.Header.Get(edgeHTTP2Header) != ""
	earlyStatus := fetched && decoded && file.framed && !lateStatus
	if earlyStatus {
		head = append(head, cacheStatusKey)
	}
	switch {
	case decoded, encoded && !stored && (r.Method != http.MethodHead || upgrade):
		head = append(head, "Etag")
	case encoded:
		tail = append(tail, "Etag")
	}
	if !earlyStatus {
		tail = append(tail, cacheStatusKey)
	}
	if coding == codingGzip || encoded {
		tail = append(tail, "Content-Encoding")
	}
	if refused && fetched && (file.class == originCompressed || upgrade) {
		byName := edgeFieldsByName(hdr, func(key string) bool { return slices.Contains(tail, key) })
		head = append(head, byName[len(byName)-1])
	}
	listEdgeOrder(hdr, head, tail)
}

// listNotModifiedOrder lists the order of a 304 to r for file. Cloudflare
// takes the fields of the body out of the file's answer, whose fields stand
// by name, with a stored copy's Age last, and fills each place it leaves with
// the field that is last by then (12,961 of 13,012 304s of 937 files of 196
// sites with header rules, captured 2026-12-30, w8-routine/583,
// docs/render-artifacts/edge-headers.md § A static site's 304):
//
//   - Two places right after Cache-Control, the first filled first.
//   - A third one, filled ahead of them, for a type Render's origin
//     compresses, and for any type to an Upgrade. It is Content-Type's own,
//     by name, but the one after those two on a stored copy of a Brotli that
//     origin named the length of, and on a fetched copy of any other Brotli.
//
// An image it has re-encoded keeps every field in its place by name instead
// (9 of 9 304s of four images, captured 2026-12-31, w8-routine/m1002).
// cf-cache-status follows them all.
func listNotModifiedOrder(hdr http.Header, r *http.Request, stored bool, file edgeFile) {
	order := edgeFieldsByName(hdr, func(key string) bool { return key == cacheStatusKey || stored && key == "Age" })
	if stored {
		order = append(order, "Age")
	}
	if file.reencoded {
		if place, sent := placeByName(order[:len(order)-1], "Cache-Control"); sent {
			order[place] = file.cacheControl(stored)
		}
		setEdgeOrder(hdr, append(order, cacheStatusKey))
		return
	}
	last := func() string {
		name := order[len(order)-1]
		order = order[:len(order)-1]
		return name
	}
	compressed := file.class == originCompressed
	var third []string
	if compressed || r.Header.Get("Upgrade") != "" {
		third = []string{last()}
	}
	two := []string{last(), last()}

	place, sent := placeByName(order, "Cache-Control")
	if sent {
		order[place] = file.cacheControl(stored)
		place++
	}
	typePlace, _ := placeByName(order, "Content-Type")
	if compressed && file.framed == stored {
		typePlace = place
	}
	setEdgeOrder(hdr, slices.Concat(order[:place], two, order[place:typePlace], third, order[typePlace:], []string{cacheStatusKey}))
}
