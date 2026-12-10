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

	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/partial"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// The check an import makes of the image it copied, as Render's conversion
// does after its 201 (render.com/docs/sandboxes-creating § Image
// requirements; w22/m785, docs/ADR104-sandbox-render-parity.md § Images). It
// reads the copy back from the sandbox registry, in-cluster, rather than
// downloading the source a second time, flattens its layers with their
// whiteouts (mutate.Extract), and fails the build with Render's
// missing_boot_tools when a required tool is absent, invalid_image when a
// layer does not read as a tar filesystem, or internal_error when the layers
// unpack to more than an import's temporary storage (Render's 40 GB, w5/214).

// bootTools are the tools Render requires of a custom image, in its order:
// /bin/sh at that path, the others anywhere on the image's PATH.
var bootTools = []string{"/bin/sh", "cat", "mkdir", "mount", "pivot_root", "umount"}

// defaultSearchPath is the PATH a container runtime gives an image whose
// config sets none.
const defaultSearchPath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// maxLinkHops bounds the links one lookup follows, as Linux's MAXSYMLINKS.
const maxLinkHops = 40

// checkImported checks the image the copy wrote at digest. A *buildFailure
// is the image's own fault; any other error is the sandbox registry's or the
// deadline's.
func (im *Images) checkImported(ctx context.Context, b store.SandboxBuild, digest string) error {
	repo, err := im.imageRepository(b.WorkspaceID, b.ID)
	if err != nil {
		return err
	}
	opts, err := im.registryOptions(ctx)
	if err != nil {
		return err
	}
	img, err := remote.Image(repo.Digest(digest), opts...)
	if err != nil {
		return fmt.Errorf("read the imported image: %w", err)
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		return fmt.Errorf("read the imported image's config: %w", err)
	}
	blobs, err := im.storedBlobs(ctx, b)
	if err != nil {
		return err
	}
	searchPath := imagePath(cfg.Config.Env)
	missing, err := missingBootTools(ctx, storedImage{img, blobs}, searchPath, im.importStorage())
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
		return err
	case ctx.Err() != nil:
		return fmt.Errorf("read the imported image's layers: %w", ctx.Err())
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
// Its files may unpack to at most limit bytes (readFiles).
func missingBootTools(ctx context.Context, img v1.Image, searchPath string, limit int64) ([]string, error) {
	files, err := readFiles(ctx, img, limit)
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

// fileTree is an image's flattened filesystem: every path that is not a
// directory, mapped to the link it is ("" for a regular file). A hardlink's
// target is absolute, as the archive names it; a symlink's is as written.
// Directories are implied by the paths under them, and anything else (a
// device, a fifo) is left out, as it is no tool.
type fileTree map[string]fileEntry

type fileEntry struct {
	link string // "" for a regular file
	hard bool
}

// readFiles flattens img's layers, whiteouts applied, into a fileTree. The
// bytes they unpack to, every file's that the flattening keeps, are the
// import's temporary storage: past limit, the build fails as Render's import
// does, before the file that passes it is read.
func readFiles(ctx context.Context, img v1.Image, limit int64) (fileTree, error) {
	flat := mutate.Extract(img)
	defer func() { _ = flat.Close() }()
	stream := ctxReader{ctx, flat}
	r := tar.NewReader(stream)
	files := fileTree{}
	var unpacked int64
	for {
		h, err := r.Next()
		if errors.Is(err, io.EOF) {
			// Extract ends its archive before it reports why it stopped, so
			// a layer that failed to read is the error after the archive's end.
			if _, err := io.Copy(io.Discard, stream); err != nil {
				return nil, err
			}
			return files, nil
		}
		if err != nil {
			return nil, err
		}
		size := entryBytes(h)
		if size > limit-unpacked {
			return nil, &buildFailure{code: buildFailedInternal,
				reason: importStorageExceeded(limit, "its layers unpack to more than that")}
		}
		unpacked += size
		name := path.Clean("/" + h.Name)
		switch {
		case h.Typeflag == tar.TypeReg:
			files[name] = fileEntry{}
		case h.Typeflag == tar.TypeSymlink && h.Linkname != "":
			files[name] = fileEntry{link: h.Linkname}
		case h.Typeflag == tar.TypeLink && h.Linkname != "":
			files[name] = fileEntry{link: path.Clean("/" + h.Linkname), hard: true}
		}
	}
}

// entryBytes is the bytes a tar entry unpacks to: its size, but none for a
// link, device, directory or fifo, whose size tar ignores.
func entryBytes(h *tar.Header) int64 {
	switch h.Typeflag {
	case tar.TypeLink, tar.TypeSymlink, tar.TypeChar, tar.TypeBlock, tar.TypeDir, tar.TypeFifo:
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
		case !ok: // a directory, or nothing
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
