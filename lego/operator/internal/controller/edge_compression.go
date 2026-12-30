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

package controller

import (
	"context"
	"slices"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// edgeCompressedTypes are the response media types the edge compresses, each
// as Render's edge does (w8/m83, w8-routine/568). Two servers encode a web
// service's answers there, each by a list of its own: Render's proxy, which
// names Accept-Encoding in their Vary, and Cloudflare in front of it, which
// decodes the proxy's Brotli for a client that does not take it. bex's Traefik
// build reads whose list a type is on from the encoder parameter; one without
// it is on both (deploy/traefik/traefik-patches/0024). Read on
// go-httpbin.onrender.com on 2026-12-29, 330 types
// (docs/render-artifacts/edge-headers.md § Which types are encoded). A type on
// neither list goes out as the app wrote it, also one that would shrink:
// application/problem+json, application/graphql-response+json and
// application/x-ndjson are three (w8-routine/571). An answer's type is matched
// in its own case, whatever parameters it carries.
var edgeCompressedTypes = slices.Concat(
	[]any{
		"text/html", "text/plain", "text/css", "text/javascript", "text/xml", "text/markdown",
		"application/javascript", "application/x-javascript", "application/json", "application/xml",
		"application/rss+xml", "image/svg+xml",
	},
	// A client that takes gzip and no Brotli reads these in no coding.
	encodedBy("proxy", "text/csv", "text/vtt", "application/atom+xml"),
	// These carry no Vary of the edge's, and read as the app wrote them to a
	// client that takes no coding. The last three are not on the list
	// Cloudflare documents.
	encodedBy("cloudflare",
		"application/vnd.api+json", "application/ld+json", "application/geo+json", "application/graphql+json",
		"application/manifest+json", "application/xhtml+xml", "application/x-protobuf", "application/wasm",
		"application/javascript-binast", "application/x-perl", "application/x-httpd-cgi",
		"font/ttf", "font/otf", "font/x-woff", "application/vnd.ms-fontobject", "application/eot",
		"application/font", "application/font-sfnt", "application/font-woff", "application/ttf", "application/x-ttf",
		"application/otf", "application/x-otf", "application/truetype", "application/opentype", "application/x-opentype",
		"image/x-icon", "image/vnd.microsoft.icon",
		"text/x-component", "text/x-markdown", "text/x-script", "text/x-java-source", "text/js", "text/richtext",
		"multipart/bag", "multipart/mixed",
		"text/vnd.turbo-stream.html", "application/vnd.apple.mpegurl", "application/x-mpegurl"),
)

// encodedBy lists types only encoder, one of the two servers of Render's edge,
// encodes.
func encodedBy(encoder string, mediaTypes ...string) []any {
	listed := make([]any, len(mediaTypes))
	for i, mediaType := range mediaTypes {
		listed[i] = mediaType + "; encoder=" + encoder
	}
	return listed
}

// edgeMinGzipBytes is the smallest response the edge gzips, the 48-byte floor
// of the static server's minGzipBytes (w8/359). Render's edge has no single
// size: on a web service it gzipped JSON answers of English text from 46
// bytes and of random hex from 49 (captured 2026-11-22, w8/403), so 48 sits
// inside that range. Traefik's own default is 1024.
const edgeMinGzipBytes = 48

// edgeCompressionMiddlewares is the router chain that compresses a web
// service's public responses: Traefik's own compress, gzip only, for at least
// edgeMinGzipBytes of a listed type and never an already encoded or HEAD
// response. Brotli is left off because Traefik's Brotli writer (v3.7.5
// through the pinned v3.7.17) encodes a 206 Range body while Content-Range
// still counts identity bytes; its gzip writer passes a partial response
// through untouched. zstd is never sent: from v3.7.9 the gzip writer no
// longer negotiates it itself (w8/m145). bex's Traefik build lists
// Accept-Encoding in the Vary of every answer of a type Render's proxy
// encodes, whatever the request named, and of no other answer, as that proxy
// does (deploy/traefik/traefik-patches/0003, w8-routine/522), and gzips only an
// answer whose status is 200, 403 or 404, as Render's edge, Cloudflare, does
// (deploy/traefik/traefik-patches/0006, w8-routine/529), and gives an answer
// with a body and no type the type Go's server sniffs, as Render's proxy, a
// Go server, does, before the gzip handler and the Vary read it
// (deploy/traefik/traefik-patches/0007, w8-routine/530), and passes an
// answer of a type that proxy encodes on with no length, chunked over
// HTTP/1.1, to a client that does not take Brotli, as Render's edge does
// once it decodes its proxy's Brotli, and an app's answer of no length on
// chunked (deploy/traefik/traefik-patches/0008, w8-routine/531), and gzips
// again an answer the app encoded that bex's proxy decoded, as Render's edge
// decodes an app's deflate and zstd for every client and its gzip and br
// for a client that does not take them (deploy/traefik/traefik-patches/0011,
// w8-routine/540), and the bytes of an app's br that is no Brotli for a client
// that takes br too (deploy/traefik/traefik-patches/0015, w8-routine/550), and
// drops the Accept-Ranges and weakens the strong ETag of an answer Render's
// edge decodes for the client, as it does
// (deploy/traefik/traefik-patches/0014, w8-routine/548), and leaves an answer
// whose Cache-Control lists no-transform uncompressed where Cloudflare would
// encode it, as it does (deploy/traefik/traefik-patches/0019, w8-routine/555),
// and gzips an answer of a type only Cloudflare encodes from 50 bytes, with no
// Vary, and one of a type only Render's proxy encodes only for a client that
// takes Brotli too (deploy/traefik/traefik-patches/0024, w8-routine/568).
// One difference from Render remains, signed off by the user in ADR018: a
// client that takes Brotli reads this gzip where Render's proxy gives it
// Brotli, whatever the Cache-Control (w8/m83).
// A suspended web service's route leaves the chain out, so its 503 reads no
// Vary, as Render's does (reconcileIngressWithMiddlewares, w8-routine/542).
func edgeCompressionMiddlewares(app *appv1alpha1.App) (names []string, specs []map[string]any) {
	return []string{app.Name + "-compress"}, []map[string]any{
		{"compress": map[string]any{"encodings": []any{"gzip"}, "includedContentTypes": edgeCompressedTypes,
			"minResponseBodyBytes": int64(edgeMinGzipBytes)}},
	}
}

// reconcileEdgeCompressionMiddlewares creates (enabled) or removes the App's
// edge compression chain and returns its names in router order.
func (r *AppReconciler) reconcileEdgeCompressionMiddlewares(ctx context.Context, app *appv1alpha1.App, enabled bool) ([]string, error) {
	names, specs := edgeCompressionMiddlewares(app)
	for i, name := range names {
		if !enabled {
			if err := deleteOwned(ctx, r.Client, app, traefikHTTPMiddlewareGVK, name); err != nil {
				return nil, err
			}
			continue
		}
		if err := upsertOwned(ctx, r.Client, r.Scheme, app, traefikHTTPMiddlewareGVK, name, specs[i]); err != nil {
			return nil, err
		}
	}
	if !enabled {
		return nil, nil
	}
	return names, nil
}
