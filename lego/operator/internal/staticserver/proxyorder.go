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
	"cmp"
	"maps"
	"net/http"
	"slices"
)

// Render's CDN stores no answer an external rewrite relays, but it notes the
// host and path it relayed one for as it does a file's (edgeKey), and reads the
// first request for one apart (captured 2026-12-31 on 84 paths of 50 static
// sites, w8-routine/597, docs/render-artifacts/edge-headers.md § The first
// answer of a rewritten path): it asks a HEAD's as a GET, so that HEAD reads a
// GET's length, and 200 where the destination refuses a HEAD, and it adds
// Accept-Ranges to a 200 that names its length.

// firstRelayed reports whether Render's CDN would read r, for a path an external
// rewrite of site answers, as the first of its key, and marks the key. A GET and
// a HEAD share it, a request with an Authorization has one of its own, and one
// with an Upgrade neither reads nor makes a mark, so each is a first.
func (h *Handler) firstRelayed(r *http.Request, site Site) bool {
	if !reads(r) {
		return false
	}
	if r.Header.Get("Upgrade") != "" {
		return true
	}
	key := edgeKey(r, site)
	if _, ok := r.Header["Authorization"]; ok {
		key += "\x00Authorization"
	}
	_, marked := h.edgeCopies.madeAt(key)
	if !marked {
		h.edgeCopies.mark(key)
	}
	return !marked
}

// relayedOrder is what the order of an answer an external rewrite relays goes
// by, beside the answer itself.
type relayedOrder struct {
	// status and ray are whether its destination sent a CF-Cache-Status and a
	// CF-Ray, as one elsewhere that sits behind Cloudflare does. Render's static
	// sites reach a service beside them without its edge, whose answer has
	// neither, so a destination on the platform counts as sending none.
	status, ray bool
	// ownVary is whether the CDN added its Vary (relayVary).
	ownVary bool
	// ownRanges is whether the CDN added its Accept-Ranges (firstRelayed), and
	// rangesOut whether it took one out, its own or the destination's, as it
	// decoded the body. It then weakened a strong ETag too (weakened).
	ownRanges, rangesOut, weakened bool
}

// addRanges adds the Accept-Ranges Render's CDN adds to a path's first 200 that
// names its length (firstRelayed), unless its destination sent one: resp, whose
// fields are in hdr. The CDN takes it out again as it decodes the body, whose
// Brotli its origin named the length of: a short one's (maxFramedBytes), as most
// of unknown length are.
func (o *relayedOrder) addRanges(hdr http.Header, resp *http.Response, decoded bool) {
	switch {
	case resp.Header.Get("Accept-Ranges") != "":
	case hdr.Get("Content-Length") != "":
		hdr.Set("Accept-Ranges", "bytes")
		o.ownRanges = true
	case decoded && resp.ContentLength <= maxFramedBytes:
		o.ownRanges, o.rangesOut = true, true
	}
}

// ownVaryName is how a list names a Vary that Cloudflare adds. It writes that
// name Vary over HTTP/1.1, and an origin's vary: the edge writes a field listed
// in capitals in Cloudflare's own spelling (its Traefik build's patch 0055).
const ownVaryName = "VARY"

// Entries of a list that name no field, but the place of one Cloudflare takes
// out: the destination's CF-Ray, two right after it, and an Accept-Ranges.
// setEdgeOrder leaves out those no field has filled.
const (
	rayPlace    = "Cf-Ray"
	bodyPlace   = "Cf-Ray!"
	nextPlace   = "Cf-Ray~"
	rangesPlace = "Accept-Ranges~"
)

// listRelayedOrder lists the order in which Cloudflare writes the answer with
// code to r that an external rewrite relays (captured 2026-12-31 on 107 static
// sites, w8-routine/597, docs/render-artifacts/edge-headers.md § The order of a
// rewritten answer's fields). The fields stand by name, and the one that is last fills the place of
// each that Cloudflare takes out:
//
//   - To a GET and a HEAD that is the CF-Ray's. Cloudflare writes its
//     cf-cache-status over the destination's, or after the fields where that
//     sent none.
//   - An Accept-Ranges it takes out as it decodes the body leaves a place too
//     over HTTP/1.1, filled last of all. Over HTTP/2 the place closes, but where
//     the cf-cache-status is written over the destination's.
//   - To any other method the CF-Cache-Status goes as well, and is written last
//     by then, and one more place opens after the CF-Ray's. Render reads so in
//     seven of ten answers and as to a GET in the others, one shape both ways.
//   - An answer that never has a body leaves one place more.
//
// What Cloudflare adds or weakens has a place of its own (relayedPlaces).
func listRelayedOrder(hdr http.Header, r *http.Request, code int, by relayedOrder) {
	at := relayedPlaces(hdr, r, code, by)
	order := edgeFieldsByName(hdr, func(key string) bool {
		_, placed := at[key]
		return placed || key == cacheStatusKey || by.ownVary && key == "Vary"
	})
	order = slices.AppendSeq(order, maps.Keys(at))
	slices.SortFunc(order, func(a, b string) int {
		return cmp.Or(compareFieldNames(cmp.Or(at[a], a), cmp.Or(at[b], b)), compareFieldNames(a, b))
	})
	fill := func(place string) {
		if i := slices.Index(order, place); i >= 0 {
			order[i] = order[len(order)-1]
			order = order[:len(order)-1]
		}
	}

	fill(bodyPlace)
	if by.status && !reads(r) {
		fill(cacheStatusKey)
		order = append(order, cacheStatusKey)
	}
	fill(rayPlace)
	fill(nextPlace)
	if !by.status {
		order = append(order, cacheStatusKey)
	}
	if r.Header.Get(edgeHTTP2Header) == "" || by.status && !by.ownRanges {
		fill(rangesPlace)
	}
	if by.ownVary && at["Vary"] == "" && at[ownVaryName] == "" {
		order = append(order, ownVaryName)
	}
	setEdgeOrder(hdr, order)
}

// relayedPlaces returns the places Cloudflare takes a field out of the answer
// with code to r that an external rewrite relays, and the fields it writes in
// another place than their name's, each with the name it stands by:
//
//   - The Accept-Ranges it adds stands in the CF-Ray's place, and so does the
//     one it takes out again as it decodes the body.
//   - An ETag it weakens stands in the Content-Encoding's.
//   - A Vary it adds stands ahead of its cf-cache-status to a GET over HTTP/1.1
//     and in a GET's 200, and right ahead of the Content-Encoding of an answer
//     its destination encoded. It has no place here where it is written last.
func relayedPlaces(hdr http.Header, r *http.Request, code int, by relayedOrder) map[string]string {
	at := map[string]string{}
	if by.weakened {
		at["Etag"] = "Content-Encoding"
	}
	if by.status {
		at[cacheStatusKey] = cacheStatusKey
	}
	if by.ray && !by.ownRanges {
		at[rayPlace] = rayPlace
	}
	if !reads(r) {
		at[nextPlace] = nextPlace
		if bodyless(code) {
			at[bodyPlace] = bodyPlace
		}
		return at
	}
	switch {
	case by.ownRanges && by.rangesOut:
		at[rangesPlace] = rayPlace
	case by.ownRanges:
		at["Accept-Ranges"] = rayPlace
	case by.rangesOut:
		at[rangesPlace] = "Accept-Ranges"
	}
	switch {
	case bodyless(code):
		at[nextPlace] = nextPlace
	case !by.ownVary:
	case hdr.Get("Content-Encoding") != "":
		at["Vary"] = nextPlace
	case r.Method != http.MethodGet || r.Header.Get(edgeHTTP2Header) != "" && code != http.StatusOK:
	case by.status:
		at[ownVaryName] = "Cf" // ahead of the cf-cache-status
	default:
		at[ownVaryName] = rayPlace
	}
	return at
}

// reads reports whether r is a GET or a HEAD, which Render's CDN reads against
// its cache.
func reads(r *http.Request) bool {
	return r.Method == http.MethodGet || r.Method == http.MethodHead
}
