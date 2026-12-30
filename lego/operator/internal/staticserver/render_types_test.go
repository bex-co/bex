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
	"strings"
	"testing"
)

// readOnRender is what Render's static sites sent on 2026-12-30 for the
// extensions named, over 2,001 files of 290 sites with no Content-Type rule
// for the file (w8-routine/588), and for .js since 2026-11-14 (w8/326).
var readOnRender = map[string]string{
	"application/gzip":                        "gz",
	"application/javascript":                  "js mjs",
	"application/json":                        "json",
	"application/octet-stream":                "bin",
	"application/pdf":                         "pdf",
	"application/postscript":                  "eps",
	"application/ld+json":                     "jsonld",
	"application/rdf+xml":                     "rdf",
	"application/vnd.android.package-archive": "apk",
	"application/vnd.google-earth.kml+xml":    "kml",
	"application/vnd.ms-fontobject":           "eot",
	"application/wasm":                        "wasm",
	"application/x-apple-diskimage":           "dmg",
	"application/x-mpegURL":                   "m3u8",
	"application/x-msdos-program":             "bat",
	"application/x-sql":                       "sql",
	"application/xml":                         "xml",
	"application/zip":                         "zip",
	"audio/flac":                              "flac",
	"audio/mpeg":                              "mp3 m4a",
	"audio/ogg":                               "ogg",
	"audio/x-wav":                             "wav",
	"font/ttf":                                "ttf otf",
	"font/woff":                               "woff",
	"font/woff2":                              "woff2",
	"image/avif":                              "avif",
	"image/gif":                               "gif",
	"image/jpeg":                              "jpg jpeg JPG",
	"image/png":                               "png",
	"image/svg+xml":                           "svg",
	"image/vnd.microsoft.icon":                "ico",
	"image/webp":                              "webp",
	"image/x-photoshop":                       "psd",
	"text/css":                                "css",
	"text/csv":                                "csv",
	"text/html":                               "html",
	"text/markdown":                           "md",
	"text/plain":                              "txt",
	"text/vcard":                              "vcf",
	"text/vtt":                                "vtt",
	"text/x-bibtex":                           "bib",
	"text/x-chdr":                             "h",
	"text/x-csrc":                             "c",
	"text/x-diff":                             "diff patch",
	"text/x-python":                           "py",
	"text/x-sh":                               "sh",
	"video/MP2T":                              "ts",
	"video/mp4":                               "mp4",
	"video/webm":                              "webm",
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": "pptx",
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         "xlsx",
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   "docx",
	"binary/octet-stream": "webmanifest yaml yml map cjs mts tsx scss php toml conf log data dat geojson glb gltf br ps1 frag symbols sha256",
}

// A file is served the type Render gives its extension, whatever the upload
// stored: a text type declared UTF-8 when its origin found it so, every other
// with no charset.
func TestContentTypeIsRendersByExtension(t *testing.T) {
	for want, exts := range readOnRender {
		for ext := range strings.FieldsSeq(exts) {
			for _, stored := range []string{"", "binary/octet-stream", "text/javascript", "application/manifest+json"} {
				if got := contentType("/assets/v1.2/f."+ext, stored); got != want {
					t.Errorf("contentType(f.%s, %q) = %q, want Render's %q", ext, stored, got, want)
				}
			}
			declared := want
			if strings.HasPrefix(want, "text/") {
				declared += "; charset=utf-8"
			}
			if got := contentType("/f."+ext, "text/x-any; charset=utf-8"); got != declared {
				t.Errorf("contentType(f.%s) of UTF-8 text = %q, want %q", ext, got, declared)
			}
		}
	}
	// The last extension alone counts, and a name with none has no type.
	for file, want := range map[string]string{
		"/sitemap.xml.gz": "application/gzip", "/_framework/dotnet.wasm.br": "binary/octet-stream", "/app.js.map": "binary/octet-stream",
		"/LICENSE": "binary/octet-stream", "/.nojekyll": "binary/octet-stream", "/docs/CNAME": "binary/octet-stream",
		"/v1.js/file": "binary/octet-stream", "/f.unknownext": "binary/octet-stream",
	} {
		if got := contentType(file, "text/xml"); got != want {
			t.Errorf("contentType(%s) = %q, want %q", file, got, want)
		}
	}
	// A corrected type is a new entity: a cache holding the old type
	// revalidates into a 200 that carries it (a 304 would not).
	if contentETag([]byte("x"), "font/ttf") == contentETag([]byte("x"), "font/otf") {
		t.Error("the ETag ignores the served type")
	}
}

// Each line of the table is a type and its extensions, and no extension is on
// two of them, so the order of the lines says nothing.
func TestRenderTypeTableNamesEachExtensionOnce(t *testing.T) {
	named := 0
	for line := range strings.Lines(renderTypeTable) {
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		if major, minor, ok := strings.Cut(fields[0], "/"); !ok || major == "" || minor == "" || len(fields) == 1 {
			t.Errorf("line %q is not a type and its extensions", line)
		}
		named += len(fields) - 1
	}
	if len(renderTypes) != named || named < 500 {
		t.Errorf("the table names %d extensions, %d of them once, want each once and Ubuntu's 551 among them", named, len(renderTypes))
	}
}

// Served: each file's type, and the coding Render's edge sends a file of that
// type in (compressionOf). A Content-Type header rule still wins (w4/272).
func TestRenderTypesServed(t *testing.T) {
	body := repeated("console.log('render');\n")
	files := map[string]struct {
		stored, want string
		class        compression
	}{
		"app.js":           {"text/javascript", "application/javascript", originCompressed},
		"sitemap.xml":      {"text/xml", "application/xml", originCompressed},
		"icons.otf":        {"", "font/ttf", originCompressed},
		"icons.eot":        {"", "application/vnd.ms-fontobject", originCompressed},
		"graph.jsonld":     {"", "application/ld+json", edgeCompressed},
		"site.webmanifest": {"application/manifest+json", "binary/octet-stream", uncompressed},
		"render.yaml":      {"", "binary/octet-stream", uncompressed},
		"app.js.map":       {"", "binary/octet-stream", uncompressed},
		"config.cjs":       {"", "binary/octet-stream", uncompressed},
		"sitemap.xml.gz":   {"text/xml", "application/gzip", uncompressed},
		"run.bat":          {"text/plain", "application/x-msdos-program", uncompressed},
		"route.kml":        {"", "application/vnd.google-earth.kml+xml", uncompressed},
	}
	objs := map[string]Object{}
	for name, f := range files {
		objs[key(name)] = Object{Body: body, ContentType: f.stored}
		objs[key("custom/"+name)] = objs[key(name)]
	}
	h, _ := newTestHandler(t, Site{
		Headers: []StaticHeader{{Path: "/custom/*", Name: "Content-Type", Value: "text/javascript; charset=utf-8"}},
	}, objs)
	for name, f := range files {
		rec := doWith(h, http.MethodGet, "/"+name, brHeader("br, gzip"))
		if got := rec.Header().Get("Content-Type"); got != f.want {
			t.Errorf("GET /%s Content-Type = %q, want %q", name, got, f.want)
		}
		if f.class == uncompressed {
			assertIdentity(t, "/"+name, rec, body)
		} else if got := rec.Header().Get("Content-Encoding"); got != "br" || string(decodeBrotli(t, rec.Body.Bytes())) != string(body) {
			t.Errorf("GET /%s Content-Encoding = %q, want the file in br", name, got)
		}
		if weak := strings.HasPrefix(rec.Header().Get("Etag"), "W/"); weak != (f.class == edgeCompressed) {
			t.Errorf("GET /%s ETag = %q, weak only on a body Cloudflare encodes", name, rec.Header().Get("Etag"))
		}
		if got := do(h, http.MethodGet, "/custom/"+name).Header().Get("Content-Type"); got != "text/javascript; charset=utf-8" {
			t.Errorf("GET /custom/%s under a Content-Type rule = %q, want the rule's type", name, got)
		}
	}
}

// w6/209: a published file no table types (LICENSE, .nojekyll) is served
// Render's binary/octet-stream, buffered or streamed from the store past the
// in-memory bound, for GET and HEAD and identity whatever the client accepts.
func TestUntypedFilesServedAsRendersOctetStream(t *testing.T) {
	license := repeated("Permission is hereby granted, free of charge.\n")
	stream := &fakeStream{data: largeFile()}
	h, _ := newTestHandler(t, Site{}, map[string]Object{
		key("LICENSE"):     {Body: license, ContentType: "binary/octet-stream"},
		key(".nojekyll"):   {Body: []byte{}, ContentType: "binary/octet-stream"},
		key("dataset"):     stream.object("binary/octet-stream", largeStoreTag),
		key("fonts/a.ttf"): {Body: []byte("x"), ContentType: "binary/octet-stream"},
	})
	for path, body := range map[string][]byte{"/LICENSE": license, "/.nojekyll": {}, "/dataset": largeFile()} {
		for _, method := range []string{http.MethodGet, http.MethodHead} {
			rec := doWith(h, method, path, brHeader("br, gzip"))
			label, want := method+" "+path, body
			if method == http.MethodHead {
				want = nil
			}
			assertIdentity(t, label, rec, want)
			if got := rec.Header().Get("Content-Type"); got != "binary/octet-stream" {
				t.Errorf("%s Content-Type = %q, want Render's binary/octet-stream", label, got)
			}
		}
	}
	if got := do(h, http.MethodGet, "/fonts/a.ttf").Header().Get("Content-Type"); got != "font/ttf" {
		t.Errorf("GET /fonts/a.ttf Content-Type = %q, want w4/581's font/ttf", got)
	}
}
