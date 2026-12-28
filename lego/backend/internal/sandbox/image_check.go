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

package sandbox

import (
	"archive/tar"
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"path"
	"slices"
	"strings"
	"time"

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/klauspost/compress/zstd"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// The check an import makes of the image it copied, as Render's conversion
// does after its 201 (render.com/docs/sandboxes-creating § Image
// requirements; w22/m785, docs/ADR104-sandbox-render-parity.md § Images). It
// reads the copy back from the sandbox registry, in-cluster, rather than
// downloading the source a second time, scans its layers top-down with their
// whiteouts and opaque directories, and fails the build with Render's
// missing_boot_tools when a required tool is absent, invalid_image when a
// layer does not read as a tar filesystem or exceeds in-process inspection
// bounds (w33/m1062), deadline_exceeded when inspection outruns its timeout,
// or internal_error when the layers unpack to more than an import's temporary
// storage (Render's 40 GB, w5/214).

// bootTools are the tools Render requires of a custom image, in its order:
// /bin/sh at that path, the others anywhere on the image's PATH.
var bootTools = []string{"/bin/sh", "cat", "mkdir", "mount", "pivot_root", "umount"}

// defaultSearchPath is the PATH a container runtime gives an image whose
// config sets none.
const defaultSearchPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// maxLinkHops bounds the links one lookup follows, as Linux's MAXSYMLINKS.
const maxLinkHops = 40

const (
	// defaultImportCheckTimeout bounds checkImported inside importTimeout (30m)
	// so a pathological decompression stream cannot pin one of importWorkers
	// for the entire 30-minute import window (w33/m1062).
	defaultImportCheckTimeout = 10 * time.Minute
	// defaultMaxInspectEntries bounds total tar headers scanned across all
	// layers (including whiteouts, opaque markers, directories, and shadowed
	// lower-layer entries) so a small gzipped layer with 500,000+ zero-byte
	// entries fails fast instead of exhausting bex-api memory/CPU (w33/m1062).
	defaultMaxInspectEntries = 400_000
	// defaultMaxInspectTreeBytes bounds total retained path and linkname bytes
	// across fileTree and opaque-directory tracking maps so long-path tar
	// floods cannot OOM-kill multi-tenant bex-api (512Mi limit, 2 workers).
	defaultMaxInspectTreeBytes = 32 << 20 // 32 MiB
	// defaultMaxInspectStreamBytes bounds total raw uncompressed bytes read
	// across all layers (2x Render's 40 GB unpacked limit), stopping whited-out
	// or trailing-zero gzip bombs without rejecting legitimate multi-layer
	// images that replace or remove files.
	defaultMaxInspectStreamBytes = 80 * store.BytesPerDecimalGB

	whiteoutPrefix = ".wh."
	opaqueWhiteout = ".wh..wh..opq"
)

// inspectLimits holds the resource bounds enforced while scanning an imported
// image's layers in-process.
type inspectLimits struct {
	maxUnpackedBytes int64
	maxEntries       int
	maxTreeBytes     int64
	maxStreamBytes   int64
}

func (l inspectLimits) withDefaults(unpacked int64) inspectLimits {
	return inspectLimits{
		maxUnpackedBytes: unpacked,
		maxEntries:       cmp.Or(l.maxEntries, defaultMaxInspectEntries),
		maxTreeBytes:     cmp.Or(l.maxTreeBytes, defaultMaxInspectTreeBytes),
		maxStreamBytes:   cmp.Or(l.maxStreamBytes, max(defaultMaxInspectStreamBytes, unpacked*2)),
	}
}

func (im *Images) inspectLimits() inspectLimits {
	return im.inspectCaps.withDefaults(im.importStorage())
}

func (im *Images) checkTimeoutDuration() time.Duration {
	return cmp.Or(im.checkTimeout, defaultImportCheckTimeout)
}

// checkImported checks the image the copy wrote at digest. A *buildFailure
// is the image's own fault; any other error is the sandbox registry's or the
// overall import deadline's.
func (im *Images) checkImported(ctx context.Context, b store.SandboxBuild, digest string) error {
	timeout := im.checkTimeoutDuration()
	checkCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	classifyErr := func(op string, err error) error {
		if ctx.Err() != nil {
			return fmt.Errorf("%s: %w", op, ctx.Err())
		}
		if checkCtx.Err() != nil {
			return &buildFailure{code: buildFailedDeadline,
				reason: fmt.Sprintf("the image inspection did not finish within %s", timeout)}
		}
		return fmt.Errorf("%s: %w", op, err)
	}
	repo, err := im.imageRepository(b.WorkspaceID, b.ID)
	if err != nil {
		return err
	}
	opts, err := im.registryOptions(checkCtx)
	if err != nil {
		return err
	}
	img, err := remote.Image(repo.Digest(digest), opts...)
	if err != nil {
		return classifyErr("read the imported image", err)
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		return classifyErr("read the imported image's config", err)
	}
	blobs, err := im.storedBlobs(checkCtx, b)
	if err != nil {
		return err
	}
	searchPath := imagePath(cfg.Config.Env)
	missing, err := missingBootTools(checkCtx, storedImage{img, blobs}, searchPath, im.inspectLimits())
	var read registryReadError
	var refused *buildFailure
	switch {
	case err == nil && len(missing) == 0:
		return nil
	case err == nil:
		// Render's own words, which its dashboard (and bex's, imageFailureKey)
		// rewords from the text (w1/m658), then where bex looked.
		return &buildFailure{code: buildFailedBootTools, reason: fmt.Sprintf(
			"image lacks %s, which sandbox boot requires; sandbox images must include /bin/sh, and cat, mkdir, mount, pivot_root and umount on their PATH (this image's: %s)",
			andList(missing), searchPath)}
	case errors.As(err, &refused):
		return refused
	case ctx.Err() != nil || checkCtx.Err() != nil:
		return classifyErr("read the imported image's layers", err)
	case errors.As(err, &read):
		return fmt.Errorf("read the imported image's layers: %w", err)
	}
	// "read image tar" is how Render's reason starts, which its dashboard
	// words as layers it could not read (w1/m658).
	return &buildFailure{code: buildFailedInvalid, reason: "read image tar: " + err.Error()}
}

// imagePath is the PATH a config's Env sets, or the runtime's default.
func imagePath(env []string) string {
	searchPath := defaultSearchPath
	for _, kv := range env {
		if v, ok := strings.CutPrefix(kv, "PATH="); ok {
			searchPath = v
		}
	}
	return searchPath
}

// missingBootTools lists the bootTools img's flattened filesystem lacks,
// looking up each one but /bin/sh in the absolute directories of searchPath.
// Layer scanning is bounded by lim (readFiles).
func missingBootTools(ctx context.Context, img v1.Image, searchPath string, lim inspectLimits) ([]string, error) {
	files, err := readFiles(ctx, img, lim)
	if err != nil {
		return nil, err
	}
	var dirs []string
	for _, dir := range strings.Split(searchPath, ":") {
		if path.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}
	var missing []string
	for _, tool := range bootTools {
		if !files.hasTool(tool, dirs) {
			missing = append(missing, tool)
		}
	}
	return missing, nil
}

// hasTool reports whether tool is a regular file: at its path when it is
// absolute, else in one of dirs.
func (t fileTree) hasTool(tool string, dirs []string) bool {
	if path.IsAbs(tool) {
		return t.regular(tool)
	}
	return slices.ContainsFunc(dirs, func(dir string) bool { return t.regular(path.Join(dir, tool)) })
}

// fileTree is an image's flattened filesystem: every path resolved during
// top-down layer scanning. Regular files and links have kind == entryFile
// (link == "" for a regular file; a hardlink's target is absolute as the
// archive names it; a symlink's is as written). Directories (entryDir) and
// whiteouts/devices/fifos (entryTombstone) are retained solely for cross-layer
// shadowing and never resolve as boot tools.
type fileTree map[string]fileEntry

type entryKind uint8

const (
	entryFile      entryKind = iota // regular file (link == "") or symlink/hardlink (link != "")
	entryDir                        // directory: shadows lower-layer same path, not children
	entryTombstone                  // whiteout, device, or fifo: shadows lower-layer same path and children
)

type fileEntry struct {
	link string // "" for a regular file
	hard bool
	kind entryKind
}

// readFiles scans img's layers top-down with whiteouts and opaque directories
// applied, building a fileTree while enforcing lim: Render's unpacked regular-
// file storage limit (failing with importStorageExceeded before a file past it
// is read) alongside in-process tar-entry, retained-metadata-byte, and raw
// uncompressed stream caps.
func readFiles(ctx context.Context, img v1.Image, lim inspectLimits) (fileTree, error) {
	layers, err := img.Layers()
	if err != nil {
		return nil, err
	}
	sc := imageScanner{
		lim:        lim,
		files:      fileTree{},
		opaqueDirs: map[string]struct{}{},
		streamLeft: lim.maxStreamBytes,
	}
	for i := len(layers) - 1; i >= 0; i-- {
		if err := sc.scanLayer(ctx, layers[i]); err != nil {
			return nil, err
		}
	}
	return sc.files, nil
}

type imageScanner struct {
	lim        inspectLimits
	files      fileTree
	opaqueDirs map[string]struct{}
	unpacked   int64
	entries    int
	treeBytes  int64
	streamLeft int64
}

func (sc *imageScanner) scanLayer(ctx context.Context, layer v1.Layer) error {
	rc, err := layerTar(layer)
	if err != nil {
		return fmt.Errorf("reading layer contents: %w", err)
	}
	defer func() { _ = rc.Close() }()

	stream := &limitedStreamReader{
		r:         ctxReader{ctx: ctx, r: rc},
		remaining: &sc.streamLeft,
		limit:     sc.lim.maxStreamBytes,
	}
	r := tar.NewReader(stream)
	var layerOpaque map[string]struct{}

	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return unwrapBuildFailure("reading tar", err)
		}
		if sc.entries++; sc.entries > sc.lim.maxEntries {
			return &buildFailure{code: buildFailedInvalid,
				reason: fmt.Sprintf("read image tar: image contains more than %d tar entries", sc.lim.maxEntries)}
		}
		if err := sc.processHeader(h, &layerOpaque); err != nil {
			return err
		}
	}

	for d := range layerOpaque {
		sc.opaqueDirs[d] = struct{}{}
	}
	// Drain trailing bytes after the end-of-archive marker so verifying
	// readers (gzip trailer and blobReader sha256) reach EOF and surface
	// corrupt layers or registry faults, bounded by limitedStreamReader.
	if _, err := io.Copy(io.Discard, stream); err != nil {
		return unwrapBuildFailure("verifying layer", err)
	}
	return nil
}

var (
	gzipMagic = []byte{0x1f, 0x8b}
	zstdMagic = []byte{0x28, 0xb5, 0x2f, 0xfd}
)

// layerTar is layer's tar stream, decoded from its compressed bytes as
// go-containerregistry's Uncompressed decodes them: gzip or zstd by their magic
// bytes, any other bytes as a plain tar. zstd is read one block at a time on
// the calling goroutine, holding at most a window of
// appv1alpha1.MaxLayerZstdWindowBytes. A frame that declares a larger window,
// or a single-segment frame whose content is larger, fails the read as
// invalid_image before its window is allocated.
func layerTar(layer v1.Layer) (io.ReadCloser, error) {
	rc, err := layer.Compressed()
	if err != nil {
		return nil, err
	}
	br := bufio.NewReader(rc)
	magic, err := br.Peek(len(zstdMagic))
	if err != nil && !errors.Is(err, io.EOF) {
		_ = rc.Close()
		return nil, err
	}
	switch {
	case bytes.HasPrefix(magic, gzipMagic):
		gz, err := gzip.NewReader(br)
		if err != nil {
			_ = rc.Close()
			return nil, err
		}
		return layerStream{gz, func() { _ = gz.Close() }, rc}, nil
	case bytes.Equal(magic, zstdMagic):
		dec, err := zstd.NewReader(br,
			zstd.WithDecoderConcurrency(1),
			zstd.WithDecoderLowmem(true),
			zstd.WithDecoderMaxWindow(appv1alpha1.MaxLayerZstdWindowBytes),
		)
		if err != nil {
			_ = rc.Close()
			return nil, err
		}
		digest, _ := layer.Digest()
		return layerStream{layerZstdReader{dec, digest}, dec.Close, rc}, nil
	default:
		return layerStream{br, func() {}, rc}, nil
	}
}

// layerStream is a layer's decoded bytes, closing its decoder and then its
// compressed bytes.
type layerStream struct {
	io.Reader
	closeDecoder func()
	compressed   io.Closer
}

func (s layerStream) Close() error {
	s.closeDecoder()
	return s.compressed.Close()
}

type layerZstdReader struct {
	dec    *zstd.Decoder
	digest v1.Hash
}

func (z layerZstdReader) Read(p []byte) (int, error) {
	n, err := z.dec.Read(p)
	// With one decoder goroutine, both errors come only from a frame's window
	// check: a stream read has no total size limit.
	if errors.Is(err, zstd.ErrWindowSizeExceeded) || errors.Is(err, zstd.ErrDecoderSizeExceeded) {
		err = &buildFailure{code: buildFailedInvalid, reason: fmt.Sprintf(
			"read image tar: layer %s: its zstd window is over %d MiB, the most bex reads; recompress the layer with gzip, or with zstd at level 20 or lower and without --long",
			z.digest, appv1alpha1.MaxLayerZstdWindowBytes>>20)}
	}
	return n, err
}

func unwrapBuildFailure(op string, err error) error {
	var refused *buildFailure
	if errors.As(err, &refused) {
		return refused
	}
	return fmt.Errorf("%s: %w", op, err)
}

func (sc *imageScanner) processHeader(h *tar.Header, layerOpaque *map[string]struct{}) error {
	rawName := path.Clean(h.Name)
	if unsafeArchivePath(rawName) {
		return fmt.Errorf("unsafe tar path %q", rawName)
	}
	if h.Typeflag == tar.TypeSymlink || h.Typeflag == tar.TypeLink {
		if unsafeRelativeLink(rawName, h.Linkname) {
			return sc.checkPayloadStreamBound(h)
		}
	}

	abs := path.Clean("/" + rawName)
	dir, base := path.Dir(abs), path.Base(abs)

	// An opaque marker hides lower-layer entries under dir while letting
	// entries in the current layer pass.
	if base == opaqueWhiteout {
		if err := sc.stageOpaque(dir, layerOpaque); err != nil {
			return err
		}
		return sc.checkPayloadStreamBound(h)
	}

	target := abs
	tombstone := false
	if stripped, ok := strings.CutPrefix(base, whiteoutPrefix); ok {
		tombstone = true
		target = path.Join(dir, stripped)
	}

	if existing, ok := sc.files[target]; ok {
		if tombstone && existing.kind == entryDir {
			// A lower-layer whiteout behind an upper-layer directory hides
			// everything under that directory in even lower layers without
			// disturbing the upper layer's recreated directory or children.
			if err := sc.stageOpaque(target, layerOpaque); err != nil {
				return err
			}
		}
		return sc.checkPayloadStreamBound(h)
	}
	if sc.isShadowed(target) {
		return sc.checkPayloadStreamBound(h)
	}

	if tombstone {
		if err := sc.chargeTreeBytes(int64(len(target))); err != nil {
			return err
		}
		sc.files[target] = fileEntry{kind: entryTombstone}
		return sc.checkPayloadStreamBound(h)
	}

	size := entryBytes(h)
	if size > sc.lim.maxUnpackedBytes-sc.unpacked {
		return &buildFailure{code: buildFailedInternal,
			reason: importStorageExceeded(sc.lim.maxUnpackedBytes, "its layers unpack to more than that")}
	}
	if err := sc.checkPayloadStreamBound(h); err != nil {
		return err
	}
	sc.unpacked += size

	var entry fileEntry
	switch {
	case h.Typeflag == tar.TypeDir:
		entry = fileEntry{kind: entryDir}
	case h.Typeflag == tar.TypeReg:
		entry = fileEntry{kind: entryFile}
	case h.Typeflag == tar.TypeSymlink && h.Linkname != "":
		entry = fileEntry{kind: entryFile, link: h.Linkname}
	case h.Typeflag == tar.TypeLink && h.Linkname != "":
		entry = fileEntry{kind: entryFile, link: path.Clean("/" + h.Linkname), hard: true}
	default:
		entry = fileEntry{kind: entryTombstone}
	}
	if err := sc.chargeTreeBytes(int64(len(target) + len(entry.link))); err != nil {
		return err
	}
	sc.files[target] = entry
	return nil
}

func (sc *imageScanner) stageOpaque(dir string, layerOpaque *map[string]struct{}) error {
	if _, already := sc.opaqueDirs[dir]; already {
		return nil
	}
	if *layerOpaque == nil {
		*layerOpaque = map[string]struct{}{}
	}
	if _, staged := (*layerOpaque)[dir]; staged {
		return nil
	}
	if err := sc.chargeTreeBytes(int64(len(dir))); err != nil {
		return err
	}
	(*layerOpaque)[dir] = struct{}{}
	return nil
}

func (sc *imageScanner) chargeTreeBytes(n int64) error {
	if n <= 0 {
		return nil
	}
	if n > sc.lim.maxTreeBytes-sc.treeBytes {
		return &buildFailure{code: buildFailedInvalid,
			reason: fmt.Sprintf("read image tar: image file metadata exceeds %s limit", formatByteLimit(sc.lim.maxTreeBytes))}
	}
	sc.treeBytes += n
	return nil
}

// checkPayloadStreamBound fails before tar.Reader skips a non-sparse entry
// whose payload alone exceeds the remaining uncompressed stream budget (e.g.,
// a 100 GB zero-filled file hidden behind an upper-layer whiteout).
func (sc *imageScanner) checkPayloadStreamBound(h *tar.Header) error {
	size := entryBytes(h)
	if size <= 0 || isSparseHeader(h) {
		return nil
	}
	if size > sc.streamLeft {
		return streamLimitFailure(sc.lim.maxStreamBytes)
	}
	return nil
}

func streamLimitFailure(limit int64) *buildFailure {
	label := formatByteLimit(limit)
	if limit >= store.BytesPerDecimalGB {
		label = formatGB(limit)
	}
	return &buildFailure{code: buildFailedInvalid,
		reason: fmt.Sprintf("read image tar: image layers decompress past %s", label)}
}

func isSparseHeader(h *tar.Header) bool {
	if h.Typeflag == tar.TypeGNUSparse {
		return true
	}
	for k := range h.PAXRecords {
		if strings.HasPrefix(k, "GNU.sparse.") {
			return true
		}
	}
	return false
}

func formatByteLimit(n int64) string {
	switch {
	case n >= 1<<20 && n%(1<<20) == 0:
		return fmt.Sprintf("%d MiB", n>>20)
	case n >= 1<<10 && n%(1<<10) == 0:
		return fmt.Sprintf("%d KiB", n>>10)
	default:
		return fmt.Sprintf("%d bytes", n)
	}
}

func (sc *imageScanner) isShadowed(p string) bool {
	for {
		parent := path.Dir(p)
		if parent == p {
			return false
		}
		if e, ok := sc.files[parent]; ok && e.kind != entryDir {
			return true
		}
		if _, ok := sc.opaqueDirs[parent]; ok {
			return true
		}
		p = parent
	}
}

func unsafeArchivePath(name string) bool {
	clean := cleanArchivePath(name)
	if clean == ".." || strings.HasPrefix(clean, "../") {
		return true
	}
	if strings.HasPrefix(name, "\\") {
		return true
	}
	return hasWindowsDrivePrefix(clean)
}

func unsafeRelativeLink(name, linkname string) bool {
	clean := cleanArchivePath(linkname)
	if path.IsAbs(clean) {
		return false
	}
	if hasWindowsDrivePrefix(clean) {
		return true
	}
	resolved := path.Clean(path.Join(path.Dir(strings.TrimPrefix(name, "/")), clean))
	return resolved == ".." || strings.HasPrefix(resolved, "../")
}

func cleanArchivePath(name string) string {
	return path.Clean(strings.ReplaceAll(name, "\\", "/"))
}

func hasWindowsDrivePrefix(name string) bool {
	return len(name) >= 2 &&
		(('A' <= name[0] && name[0] <= 'Z') || ('a' <= name[0] && name[0] <= 'z')) &&
		name[1] == ':'
}

// limitedStreamReader wraps a layer's uncompressed reader with a shared byte
// budget across every layer of one image inspection.
type limitedStreamReader struct {
	r         io.Reader
	remaining *int64
	limit     int64
}

func (l *limitedStreamReader) Read(p []byte) (int, error) {
	if *l.remaining <= 0 {
		// Probe 1 byte so an exact-limit EOF does not trip the cap.
		var probe [1]byte
		n, err := l.r.Read(probe[:])
		if n > 0 {
			return 0, streamLimitFailure(l.limit)
		}
		return 0, err
	}
	if int64(len(p)) > *l.remaining {
		p = p[:*l.remaining]
	}
	n, err := l.r.Read(p)
	*l.remaining -= int64(n)
	return n, err
}

// entryBytes is the bytes a tar entry unpacks to: its size, but none for a
// link, device, directory or fifo, whose size tar ignores.
func entryBytes(h *tar.Header) int64 {
	switch h.Typeflag {
	case tar.TypeLink, tar.TypeSymlink, tar.TypeChar, tar.TypeBlock, tar.TypeDir, tar.TypeFifo:
		return 0
	}
	if h.Size < 0 {
		return 0
	}
	return h.Size
}

// regular reports whether p names a regular file, following symlinks and
// hardlinks in every component of the path, at most maxLinkHops of them.
func (t fileTree) regular(p string) bool {
	dir, rest := "/", pathParts(p)
	for hops := 0; len(rest) > 0; {
		at := path.Join(dir, rest[0])
		rest = rest[1:]
		e, ok := t[at]
		switch {
		case !ok || e.kind != entryFile: // a directory, whiteout/non-file marker, or nothing
			dir = at
		case e.link == "": // a regular file, which ends the path or breaks it
			return len(rest) == 0
		default:
			if hops++; hops > maxLinkHops {
				return false
			}
			target := e.link
			if !e.hard && !path.IsAbs(target) {
				target = path.Join(dir, target)
			}
			dir, rest = "/", append(pathParts(target), rest...)
		}
	}
	return false
}

// pathParts is p's components, from the root.
func pathParts(p string) []string {
	return strings.FieldsFunc(path.Clean("/"+p), func(r rune) bool { return r == '/' })
}

// andList joins names as "a", "a and b", "a, b and c".
func andList(names []string) string {
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// ctxReader stops a read once ctx is done, so a layer that decompresses
// without end cannot outlast the import's deadline.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

// registryReadError is a failure reading the sandbox registry, as opposed to
// bytes it served that do not decode as a layer: the registry's fault
// (internal_error), not the image's (invalid_image).
type registryReadError struct{ err error }

func (e registryReadError) Error() string { return "reading the sandbox registry: " + e.err.Error() }
func (e registryReadError) Unwrap() error { return e.err }

// storedImage is the image the copy wrote, whose layers mark every error in
// reading them from the sandbox registry as a registryReadError.
type storedImage struct {
	v1.Image
	blobs storedBlobs
}

func (i storedImage) Layers() ([]v1.Layer, error) {
	layers, err := i.Image.Layers()
	if err != nil {
		return nil, registryReadError{err}
	}
	out := make([]v1.Layer, len(layers))
	for n, l := range layers {
		if out[n], err = partial.CompressedToLayer(storedLayer{l, i.blobs}); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// storedLayer is a stored layer seen only as its compressed bytes, so its
// uncompressed bytes are decoded from the marked reader.
type storedLayer struct {
	layer v1.Layer
	blobs storedBlobs
}

func (l storedLayer) Digest() (v1.Hash, error)            { return l.layer.Digest() }
func (l storedLayer) Size() (int64, error)                { return l.layer.Size() }
func (l storedLayer) MediaType() (types.MediaType, error) { return l.layer.MediaType() }

func (l storedLayer) Compressed() (io.ReadCloser, error) {
	digest, err := l.layer.Digest()
	if err != nil {
		return nil, registryReadError{err}
	}
	size, err := l.layer.Size()
	if err != nil {
		return nil, registryReadError{err}
	}
	return &blobReader{blobs: l.blobs, digest: digest, size: size, sum: sha256.New()}, nil
}

// storedBlobs GETs the blobs of one imported image's repository.
type storedBlobs struct {
	ctx            context.Context
	client         *http.Client
	url            string // the repository's blobs/ URL
	user, password string
}

// storedBlobs reads the blobs of b's image with the importer's credential.
func (im *Images) storedBlobs(ctx context.Context, b store.SandboxBuild) (storedBlobs, error) {
	user, password, err := im.Registry.credentials(ctx)
	if err != nil {
		return storedBlobs{}, fmt.Errorf("the sandbox registry credential is unavailable: %w", err)
	}
	// Not RegistryConfig.client: its timeout would cut every layer at 15 s.
	client := http.DefaultClient
	if im.Registry.HTTP != nil {
		client = im.Registry.HTTP
	}
	repo := escapeRepository(im.Registry.importedRepository(b.WorkspaceID, b.ID))
	return storedBlobs{ctx: ctx, client: client, url: strings.TrimRight(im.Registry.BaseURL, "/") + "/v2/" + repo + "/blobs/", user: user, password: password}, nil
}

// get answers digest's bytes from offset from to its end.
func (s storedBlobs) get(digest v1.Hash, from, size int64) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(s.ctx, http.MethodGet, s.url+digest.String(), nil)
	if err != nil {
		return nil, err
	}
	if s.user != "" {
		req.SetBasicAuth(s.user, s.password)
	}
	want := http.StatusOK
	if from > 0 {
		// Both ends: go-containerregistry's own registry reads no open range.
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, size-1))
		want = http.StatusPartialContent
	}
	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != want {
		_ = resp.Body.Close()
		return nil, &registryError{path: req.URL.Path, status: resp.StatusCode}
	}
	return resp.Body, nil
}

// blobReader reads one stored blob from start to end, and checks it against
// its digest. When the registry cuts a response short, it asks for the rest:
// Zot ends every response at its writeTimeout (60s on bex's registry,
// lego/operator/internal/registry/zotconfig.go), and the check reads a layer
// only as fast as bex-api decompresses it (w22/m785 t009). A response that
// ends before it gave a byte ends the read. Every error is a
// registryReadError.
type blobReader struct {
	blobs        storedBlobs
	digest       v1.Hash
	size         int64
	body         io.ReadCloser
	read, opened int64 // bytes read in all, and when body was asked for
	sum          hash.Hash
}

func (r *blobReader) Read(p []byte) (int, error) {
	if r.read == r.size {
		return 0, r.verify()
	}
	if r.body == nil {
		body, err := r.blobs.get(r.digest, r.read, r.size)
		if err != nil {
			return 0, registryReadError{err}
		}
		r.body, r.opened = body, r.read
	}
	n, err := r.body.Read(p)
	r.read += int64(n)
	r.sum.Write(p[:n])
	switch {
	case r.read > r.size:
		return n, registryReadError{fmt.Errorf("blob %s is longer than its %d bytes", r.digest, r.size)}
	case r.read == r.size:
		return n, r.verify()
	case err == nil:
		return n, nil
	}
	// The response ended early or broke: ask for the rest on the next read.
	_ = r.body.Close()
	r.body = nil
	if r.read == r.opened || r.blobs.ctx.Err() != nil {
		if errors.Is(err, io.EOF) {
			err = io.ErrUnexpectedEOF
		}
		return n, registryReadError{err}
	}
	return n, nil
}

// verify is io.EOF when the blob read back as its digest.
func (r *blobReader) verify() error {
	if got := hex.EncodeToString(r.sum.Sum(nil)); r.digest.Algorithm != "sha256" || got != r.digest.Hex {
		return registryReadError{fmt.Errorf("blob %s read back as sha256:%s", r.digest, got)}
	}
	return io.EOF
}

func (r *blobReader) Close() error {
	if r.body == nil {
		return nil
	}
	return r.body.Close()
}
