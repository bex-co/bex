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
	"compress/gzip"
	"fmt"
	"io"
	"strings"

	"github.com/andybalholm/brotli"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

// Publish-time variants (w6/m744, ADR029 § Files above the in-memory bound).
// Render compresses a compressible file whatever its size: a 59 MB .wasm as
// br, a 15 MB JSON file as br or gzip. Encoding such a file costs seconds of
// the shared static server's whole CPU quota, so the server encodes only up to
// maxBrotliBytes. A larger compressible file is encoded once per deploy by the
// site's own publish Job (cmd/static-variants), which stores a br and a gzip
// variant beside the revision. The server then reads a variant like any
// other object, buffered up to maxOriginObjectBytes and streamed above it.
//
// This file is the contract both sides share: which files get variants
// (Precompressed), where they live under identity.StaticVariantPrefix
// (VariantPath) and how they are encoded (EncodeVariant, with the server's own
// settings).

// VariantCodings are the codings a publish stores a variant in.
var VariantCodings = []string{codingBrotli, codingGzip}

// Precompressed reports whether a publish stores variants of the file at
// sitePath, size bytes long: a type Render compresses, larger than the
// server's own encode bound. The type is the one the file's extension gives,
// as the server's is. A file a header rule retypes into another class has no
// variant and is served identity.
func Precompressed(sitePath string, size int64) bool {
	return size > maxBrotliBytes && compressionOf(renderType(sitePath)) != uncompressed
}

// The forms of an image a publish stores beside its codings (w8-routine/m1002,
// ADR029 § Images). Each is there only if it is smaller than what it is sent
// in place of, so the manifest says which bodies a request can get: the WebP
// is smaller than the other form and the published file, and the other form,
// in the image's own format, than the published file.
const (
	ImageWebP    = "webp"
	ImageSmaller = "smaller"
)

// ImageForms are the forms of an image a publish may store.
var ImageForms = []string{ImageWebP, ImageSmaller}

// maxReencodedBytes is the largest image a publish re-encodes, the largest
// Cloudflare's documentation has its Polish take.
const maxReencodedBytes = 20 << 20

// Reencoded reports whether a publish stores forms of the file at sitePath,
// size bytes long: a PNG or a JPEG, by its extension as Precompressed goes.
func Reencoded(sitePath string, size int64) bool {
	return size <= maxReencodedBytes && reencodedType(renderType(sitePath))
}

func reencodedType(contentType string) bool {
	return contentType == "image/png" || contentType == "image/jpeg"
}

// VariantPath is where the coding variant of the file at sitePath lives
// under its revision's identity.StaticVariantPrefix: "<coding>/<site path>".
// An image's form goes by its name as a coding does.
func VariantPath(coding, sitePath string) string {
	return coding + "/" + strings.TrimPrefix(sitePath, "/")
}

// variantKeyFor is the store key of the coding variant of the file a request
// is served from servedPath on s.
func (s Site) variantKeyFor(coding, servedPath string) string {
	return identity.StaticVariantPrefix(s.revisionPrefix()) + VariantPath(coding, servedPath)
}

// EncodeVariant writes src encoded in coding to dst, with the encoder
// settings the server uses for its own encodes, so a file's br body is the
// same kind of bytes on either side of maxBrotliBytes.
func EncodeVariant(dst io.Writer, src io.Reader, coding string) error {
	var w io.WriteCloser
	switch coding {
	case codingBrotli:
		w = brotli.NewWriterOptions(dst, brotli.WriterOptions{Quality: brotliQuality, LGWin: brotliWindowBits})
	case codingGzip:
		gz, err := gzip.NewWriterLevel(dst, gzipLevel)
		if err != nil {
			return err
		}
		w = gz
	default:
		return fmt.Errorf("staticserver: no variant coding %q", coding)
	}
	if _, err := io.Copy(w, src); err != nil {
		return err
	}
	return w.Close()
}
