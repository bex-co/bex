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

// Package edgetypes lists the media types Cloudflare, in front of everything
// Render hosts, encodes on its own. The operator gives a web service's routes
// the list, and the static server serves a site's files by it.
//
// It links nothing of bex and nothing of Kubernetes, so only an edit to a list
// here, which changes what a site serves, rolls the static server (w37/m1136).
package edgetypes

// CloudflareAlone are the types Cloudflare encodes and Render's proxy, in
// front of a web service, does not, each in the case it is matched in: an
// application/x-mpegURL goes out as it is. Read on go-httpbin.onrender.com on
// 2026-12-29, 330 types (w8-routine/568, docs/render-artifacts/edge-headers.md
// § Which types are encoded). The last three are not on the list Cloudflare
// documents.
var CloudflareAlone = []string{
	"application/vnd.api+json", "application/ld+json", "application/geo+json", "application/graphql+json",
	"application/manifest+json", "application/xhtml+xml", "application/x-protobuf", "application/wasm",
	"application/javascript-binast", "application/x-perl", "application/x-httpd-cgi",
	"font/ttf", "font/otf", "font/x-woff", "application/vnd.ms-fontobject", "application/eot",
	"application/font", "application/font-sfnt", "application/font-woff", "application/ttf", "application/x-ttf",
	"application/otf", "application/x-otf", "application/truetype", "application/opentype", "application/x-opentype",
	"image/x-icon", "image/vnd.microsoft.icon",
	"text/x-component", "text/x-markdown", "text/x-script", "text/x-java-source", "text/js", "text/richtext",
	"multipart/bag", "multipart/mixed",
	"text/vnd.turbo-stream.html", "application/vnd.apple.mpegurl", "application/x-mpegurl",
}
