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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/tarball"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w22/m785: an import Render accepts and then fails to convert answers 201
// and fails its build with Render's code: unsupported_platform for a source
// with no linux/amd64 image, missing_boot_tools for an image without the
// tools render.com/docs/sandboxes-creating § Image requirements lists, and
// invalid_image for one whose layers or config cannot be read.

// tarEntry is one entry of a test layer; a regular file holds size zero
// bytes, or a short script when size is 0.
type tarEntry struct {
	name, link string
	kind       byte
	size       int
}

func file(name string) tarEntry { return tarEntry{name: name, kind: tar.TypeReg} }
func dir(name string) tarEntry  { return tarEntry{name: name, kind: tar.TypeDir} }
func symlink(name, target string) tarEntry {
	return tarEntry{name: name, link: target, kind: tar.TypeSymlink}
}
func hardlink(name, target string) tarEntry {
	return tarEntry{name: name, link: target, kind: tar.TypeLink}
}

// whiteout removes name from the layers below, as an OCI layer does.
func whiteout(name string) tarEntry { return file(path.Join(path.Dir(name), ".wh."+path.Base(name))) }

// opaque hides everything the layers below hold under dir.
func opaque(dir string) tarEntry { return file(path.Join(dir, ".wh..wh..opq")) }

// tarLayer is a gzipped layer holding entries.
func tarLayer(t *testing.T, entries ...tarEntry) v1.Layer {
	t.Helper()
	var buf bytes.Buffer
	w := tar.NewWriter(&buf)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Linkname: e.link, Typeflag: e.kind, Mode: 0o755}
		var body []byte
		if e.kind == tar.TypeReg {
			body = []byte("#!/tool\n")
			if e.size > 0 {
				body = make([]byte, e.size)
			}
			h.Size = int64(len(body))
		}
		if err := w.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(body); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	raw := buf.Bytes()
	l, err := tarball.LayerFromOpener(func() (io.ReadCloser, error) { return io.NopCloser(bytes.NewReader(raw)), nil })
	if err != nil {
		t.Fatal(err)
	}
	return l
}

// bootToolsLayer holds the six tools Render requires, as plain files.
func bootToolsLayer(t *testing.T) v1.Layer {
	t.Helper()
	return tarLayer(t, file("bin/sh"), file("bin/cat"), file("bin/mkdir"), file("bin/mount"), file("bin/umount"), file("sbin/pivot_root"))
}

// imageOf stacks layers, first at the bottom, into a linux/amd64 image.
func imageOf(t *testing.T, layers ...v1.Layer) v1.Image {
	t.Helper()
	img, err := mutate.AppendLayers(empty.Image, layers...)
	if err != nil {
		t.Fatal(err)
	}
	return onPlatform(t, img, linuxAMD64)
}

func TestMissingBootTools(t *testing.T) {
	complete := []tarEntry{file("bin/sh"), file("bin/cat"), file("bin/mkdir"), file("bin/mount"), file("bin/umount"), file("sbin/pivot_root")}
	for _, tc := range []struct {
		name   string
		layers [][]tarEntry
		path   string
		want   []string
	}{
		{name: "every tool, as files", layers: [][]tarEntry{complete}},
		// Render's list, spelled out: a tool dropped from bootTools fails here.
		{name: "an empty image", layers: [][]tarEntry{{dir("etc")}}, want: []string{"/bin/sh", "cat", "mkdir", "mount", "pivot_root", "umount"}},
		// Alpine: busybox, linked absolutely and relatively, pivot_root in /sbin.
		{name: "busybox links", layers: [][]tarEntry{{dir("bin"), file("bin/busybox"), symlink("bin/sh", "/bin/busybox"),
			symlink("bin/cat", "busybox"), symlink("bin/mkdir", "/bin/busybox"), symlink("bin/mount", "/bin/busybox"),
			symlink("bin/umount", "./busybox"), symlink("sbin/pivot_root", "../bin/busybox")}}},
		// Debian bookworm: merged usr, /bin/sh is dash.
		{name: "merged usr", layers: [][]tarEntry{{symlink("bin", "usr/bin"), symlink("sbin", "usr/sbin"), dir("usr/bin"),
			file("usr/bin/dash"), symlink("usr/bin/sh", "dash"), file("usr/bin/cat"), file("usr/bin/mkdir"), file("usr/bin/mount"),
			file("usr/bin/umount"), file("usr/sbin/pivot_root")}}},
		{name: "a chain through /etc/alternatives", layers: [][]tarEntry{append(slices.Clone(complete[1:]),
			symlink("bin/sh", "/etc/alternatives/sh"), symlink("etc/alternatives/sh", "/usr/bin/dash"), file("usr/bin/dash"))}},
		{name: "hardlinks to busybox", layers: [][]tarEntry{{file("bin/busybox"), hardlink("bin/sh", "bin/busybox"), hardlink("bin/cat", "bin/busybox"),
			hardlink("bin/mkdir", "./bin/busybox"), hardlink("bin/mount", "bin/busybox"), hardlink("bin/umount", "bin/busybox"),
			hardlink("sbin/pivot_root", "bin/busybox")}}},
		{name: "a later layer's whiteout", layers: [][]tarEntry{complete, {whiteout("bin/mount"), whiteout("sbin/pivot_root")}},
			want: []string{"mount", "pivot_root"}},
		{name: "a later layer's opaque directory", layers: [][]tarEntry{complete, {opaque("bin"), file("bin/cat")}},
			want: []string{"/bin/sh", "mkdir", "mount", "umount"}},
		{name: "a later layer puts a tool back", layers: [][]tarEntry{complete, {whiteout("bin/cat")}, {file("usr/bin/cat")}}},
		{name: "a symlink loop", layers: [][]tarEntry{append(slices.Clone(complete[1:]), symlink("bin/sh", "/bin/sh2"), symlink("bin/sh2", "sh"))},
			want: []string{"/bin/sh"}},
		{name: "a dangling symlink", layers: [][]tarEntry{append(slices.Clone(complete[:1]), symlink("bin/cat", "/nowhere/cat"),
			file("bin/mkdir"), file("bin/mount"), file("bin/umount"), file("sbin/pivot_root"))}, want: []string{"cat"}},
		{name: "a directory where a tool goes", layers: [][]tarEntry{append(slices.Clone(complete[1:]), dir("bin/sh"))}, want: []string{"/bin/sh"}},
		{name: "a file where a directory goes", layers: [][]tarEntry{append(slices.Clone(complete[1:]), file("bin2"), symlink("bin/sh", "/bin2/sh"))},
			want: []string{"/bin/sh"}},
		// /bin/sh is looked for at its path, the rest on the image's PATH.
		{name: "tools on the image's PATH", path: "/opt/tools:relative/dir", layers: [][]tarEntry{{file("bin/sh"), file("opt/tools/cat"),
			file("opt/tools/mkdir"), file("opt/tools/mount"), file("opt/tools/umount"), file("opt/tools/pivot_root")}}},
		{name: "tools off the image's PATH", path: "/opt/tools", layers: [][]tarEntry{complete}, want: []string{"cat", "mkdir", "mount", "pivot_root", "umount"}},
		{name: "a shell elsewhere", layers: [][]tarEntry{append(slices.Clone(complete[1:]), file("usr/bin/sh"))}, want: []string{"/bin/sh"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var layers []v1.Layer
			for _, entries := range tc.layers {
				layers = append(layers, tarLayer(t, entries...))
			}
			got, err := missingBootTools(context.Background(), imageOf(t, layers...), cmp.Or(tc.path, defaultSearchPath), defaultInspectLimits(defaultImportStorageBytes))
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("missingBootTools = %v, %v; want %v", got, err, tc.want)
			}
		})
	}
	// Each tool, alone missing, is named alone.
	for _, tool := range bootTools {
		entries := slices.DeleteFunc(slices.Clone(complete), func(e tarEntry) bool { return path.Base(e.name) == path.Base(tool) })
		got, err := missingBootTools(context.Background(), imageOf(t, tarLayer(t, entries...)), defaultSearchPath, defaultInspectLimits(defaultImportStorageBytes))
		if err != nil || !slices.Equal(got, []string{tool}) {
			t.Errorf("without %s: missingBootTools = %v, %v", tool, got, err)
		}
	}
}

func TestImagePath(t *testing.T) {
	for _, tc := range []struct {
		env  []string
		want string
	}{
		{nil, defaultSearchPath},
		{[]string{"LANG=C.UTF-8"}, defaultSearchPath},
		{[]string{"PATH=/opt/bin:/bin", "HOME=/root"}, "/opt/bin:/bin"},
		{[]string{"PATH=/first", "PATH=/last"}, "/last"},
		{[]string{"PATH="}, ""},
	} {
		if got := imagePath(tc.env); got != tc.want {
			t.Errorf("imagePath(%q) = %q, want %q", tc.env, got, tc.want)
		}
	}
}

// pushTo writes img at ref on the source registry and returns its digest.
func pushTo(t *testing.T, ref string, img v1.Image, opts ...remote.Option) string {
	t.Helper()
	r, err := name.ParseReference(ref)
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(r, img, opts...); err != nil {
		t.Fatal(err)
	}
	d, _ := img.Digest()
	return d.String()
}

// rawImage is a manifest naming a config blob as is, for a config no
// v1.ConfigFile could produce.
type rawImage struct {
	manifest []byte
	mt       types.MediaType
}

func (r rawImage) RawManifest() ([]byte, error)        { return r.manifest, nil }
func (r rawImage) MediaType() (types.MediaType, error) { return r.mt, nil }

// pushRawConfig writes an image whose config is config, of media type mt, with
// one bootable layer, at ref on the source registry and returns its digest.
func pushRawConfig(t *testing.T, ref string, config []byte, mt types.MediaType) string {
	t.Helper()
	r, err := name.ParseReference(ref)
	if err != nil {
		t.Fatal(err)
	}
	cfgBlob, layer := static.NewLayer(config, mt), bootToolsLayer(t)
	for _, l := range []v1.Layer{cfgBlob, layer} {
		if err := remote.WriteLayer(r.Context(), l); err != nil {
			t.Fatal(err)
		}
	}
	descriptor := func(l v1.Layer) map[string]any {
		d, _ := l.Digest()
		size, _ := l.Size()
		media, _ := l.MediaType()
		return map[string]any{"mediaType": media, "digest": d.String(), "size": size}
	}
	manifest, err := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": types.OCIManifestSchema1,
		"config": descriptor(cfgBlob), "layers": []any{descriptor(layer)},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Put(r, rawImage{manifest, types.OCIManifestSchema1}); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(manifest)
	return "sha256:" + hex.EncodeToString(sum[:])
}

// gzipped is data, gzip-compressed, with its tail cut off when truncate is set.
func gzipped(t *testing.T, data []byte, truncate bool) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	out := buf.Bytes()
	if truncate {
		out = out[:len(out)/2]
	}
	return out
}

func TestImportFailsAsRendersConversionDoes(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: f.sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
	src := hostOf(f.source)

	arm := mustRandom(t, v1.Platform{OS: "linux", Architecture: "arm64"})
	armV7 := mustRandom(t, v1.Platform{OS: "linux", Architecture: "arm", Variant: "v7"})
	attestation := mustRandom(t, v1.Platform{OS: "unknown", Architecture: "unknown"})
	armIndex := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: arm, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}},
		mutate.IndexAddendum{Add: armV7, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm", Variant: "v7"}}},
		mutate.IndexAddendum{Add: attestation, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "unknown", Architecture: "unknown"}}})
	r, _ := name.ParseReference(src + "/acme/arm-index:1")
	if err := remote.WriteIndex(r, armIndex); err != nil {
		t.Fatal(err)
	}
	armIndexDigest, _ := armIndex.Digest()

	// A tar with a regular file, then that tar's gzip cut in half.
	tarBytes := func() []byte {
		rc, err := tarLayer(t, file("etc/os-release")).Uncompressed()
		if err != nil {
			t.Fatal(err)
		}
		defer rc.Close()
		b, _ := io.ReadAll(rc)
		return b
	}()
	notTar := bytes.Repeat([]byte("this is not a tar archive. "), 64)

	for _, tc := range []struct {
		name, ref, digest, code string
		mentions                []string
	}{
		{"an arm64 image", src + "/acme/arm:1", pushTo(t, src+"/acme/arm:1", arm), buildFailedPlatform,
			[]string{"source image is linux/arm64; only linux/amd64 is supported"}},
		{"an index with no linux/amd64 child", src + "/acme/arm-index:1", armIndexDigest.String(), buildFailedPlatform,
			[]string{"source image is linux/arm64,linux/arm/v7; only linux/amd64 is supported"}},
		{"a distroless image", src + "/acme/distroless:1", pushTo(t, src+"/acme/distroless:1", imageOf(t, tarLayer(t, file("etc/passwd"), file("app")))),
			buildFailedBootTools, []string{"image lacks /bin/sh, cat, mkdir, mount, pivot_root and umount, which sandbox boot requires;",
				"on their PATH (this image's: " + defaultSearchPath + ")"}},
		{"an image with no pivot_root", src + "/acme/nopivot:1", pushTo(t, src+"/acme/nopivot:1", imageOf(t, tarLayer(t, file("bin/sh"), file("bin/cat"),
			file("bin/mkdir"), file("bin/mount"), file("bin/umount")))), buildFailedBootTools, []string{"image lacks pivot_root, which sandbox boot requires"}},
		{"a corrupt gzip layer", src + "/acme/corrupt:1", pushTo(t, src+"/acme/corrupt:1", imageOf(t, bootToolsLayer(t),
			static.NewLayer(gzipped(t, tarBytes, true), types.DockerLayer))), buildFailedInvalid, []string{"read image tar: ", "EOF"}},
		{"a layer that is not a tar", src + "/acme/nottar:1", pushTo(t, src+"/acme/nottar:1", imageOf(t, bootToolsLayer(t),
			static.NewLayer(gzipped(t, notTar, false), types.DockerLayer))), buildFailedInvalid, []string{"read image tar: ", "invalid tar header"}},
		{"a Helm chart", src + "/acme/chart:1", pushRawConfig(t, src+"/acme/chart:1", []byte(`{"name":"chart","version":"0.1.0"}`),
			"application/vnd.cncf.helm.config.v1+json"), buildFailedInvalid, []string{"not a container image", "application/vnd.cncf.helm.config.v1+json"}},
		{"a config that is not JSON", src + "/acme/badconfig:1", pushRawConfig(t, src+"/acme/badconfig:1", []byte(`not json`), types.OCIConfigJSON),
			buildFailedInvalid, []string{"source image config is not an image config"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := f.mustImport(t, fmt.Sprintf(`{"name":"refused","sourceImage":%q}`, tc.ref))
			if b.SourceDigest != tc.digest || b.Status != store.SandboxBuildPending || b.FailureCode != nil {
				t.Fatalf("import = %+v, want 201 pending with sourceDigest %s", b, tc.digest)
			}
			done := f.waitBuild(t, b.ID)
			if done.Status != store.SandboxBuildFailed || done.FailureCode == nil || *done.FailureCode != tc.code || done.FailureReason == nil || done.FinishedAt == nil {
				t.Fatalf("settled build = %+v (code %v, reason %v), want failed with %s", done, deref(done.FailureCode), deref(done.FailureReason), tc.code)
			}
			t.Logf("failureReason: %s", *done.FailureReason)
			for _, m := range tc.mentions {
				if !strings.Contains(*done.FailureReason, m) {
					t.Errorf("failureReason %q does not mention %q", *done.FailureReason, m)
				}
			}
			// Nothing stays in the sandbox registry for the build.
			repo, err := f.svc.Images.imageRepository(f.ws, b.ID)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := remote.Head(repo.Tag(imageTag), remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: "bex-sandbox-importer", Password: "importer-pw"}))); err == nil {
				t.Error("the failed build's image is still in the sandbox registry")
			}
			// Importing again starts a new build, as Render's create retries one.
			again := f.mustImport(t, fmt.Sprintf(`{"name":"refused","sourceImage":%q}`, tc.ref))
			if again.ID == b.ID {
				t.Errorf("a second import returned the failed build %s", b.ID)
			}
			f.waitBuild(t, again.ID)
		})
	}

	// An index with a linux/amd64 child among others still imports that child.
	amd := mustRandom(t, linuxAMD64)
	mixed := mutate.AppendManifests(armIndex, mutate.IndexAddendum{Add: amd, Descriptor: v1.Descriptor{Platform: &linuxAMD64}})
	r, _ = name.ParseReference(src + "/acme/mixed:1")
	if err := remote.WriteIndex(r, mixed); err != nil {
		t.Fatal(err)
	}
	if b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"mixed","sourceImage":%q}`, src+"/acme/mixed:1")).ID); b.Status != store.SandboxBuildSucceeded {
		t.Fatalf("an index with a linux/amd64 child = %+v, want succeeded", b)
	}
	// Tools on the PATH the image's config sets, and nowhere else, are found.
	tools, err := mutate.Config(imageOf(t, tarLayer(t, file("bin/sh"), file("opt/tools/cat"), file("opt/tools/mkdir"),
		file("opt/tools/mount"), file("opt/tools/pivot_root"), file("opt/tools/umount"))), v1.Config{Env: []string{"PATH=/opt/tools:/bin"}})
	if err != nil {
		t.Fatal(err)
	}
	pushTo(t, src+"/acme/opt-tools:1", tools)
	if b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"opt-tools","sourceImage":%q}`, src+"/acme/opt-tools:1")).ID); b.Status != store.SandboxBuildSucceeded {
		t.Fatalf("an image with its tools on its own PATH = %+v (reason %s), want succeeded", b, deref(b.FailureReason))
	}
}

// A failure to read the stored image back is the sandbox registry's, not the
// image's: internal_error, never invalid_image, whether the registry has lost
// a layer or cuts every answer short until one gives nothing (which a gzip
// reader alone would read as a truncated layer).
func TestARegistryFaultDuringTheCheckIsInternal(t *testing.T) {
	for _, tc := range []struct {
		name  string
		serve func(w http.ResponseWriter, rec *httptest.ResponseRecorder)
	}{
		{"lost", func(w http.ResponseWriter, _ *httptest.ResponseRecorder) { w.WriteHeader(http.StatusNotFound) }},
		{"cut short", func(w http.ResponseWriter, rec *httptest.ResponseRecorder) {
			body := rec.Body.Bytes()
			cutAt(w, rec, len(body)/2)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newImageFixture(t)
			f.serveLayersThrough(t, tc.serve)
			b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"app","sourceImage":%q}`, hostOf(f.source)+"/acme/app:1")).ID)
			if b.Status != store.SandboxBuildFailed || b.FailureCode == nil || *b.FailureCode != buildFailedInternal {
				t.Fatalf("a registry fault while checking = %+v (code %v, reason %v), want failed internal_error", b, deref(b.FailureCode), deref(b.FailureReason))
			}
			t.Logf("failureReason: %s", *b.FailureReason)
			if !strings.Contains(*b.FailureReason, "sandbox registry") {
				t.Errorf("failureReason %q does not name the sandbox registry", *b.FailureReason)
			}
		})
	}
}

// A registry that ends each answer partway, as Zot ends every response at its
// 60s writeTimeout while the check is still decompressing a large layer
// (python:3.13's 243 MB one on production, w22/m785 t009), is asked for the
// rest from where it stopped, and the import succeeds.
func TestTheCheckResumesALayerTheRegistryCuts(t *testing.T) {
	f := newImageFixture(t)
	const perAnswer = 4096
	var mu sync.Mutex
	var ranges []string
	f.serveLayersThrough(t, func(w http.ResponseWriter, rec *httptest.ResponseRecorder) {
		mu.Lock()
		ranges = append(ranges, rec.Header().Get("Content-Range"))
		mu.Unlock()
		cutAt(w, rec, perAnswer)
	})
	b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"app","sourceImage":%q}`, hostOf(f.source)+"/acme/app:1")).ID)
	if b.Status != store.SandboxBuildSucceeded {
		t.Fatalf("an import whose layers the registry cuts every %d bytes = %+v (code %v, reason %v), want succeeded", perAnswer, b, deref(b.FailureCode), deref(b.FailureReason))
	}
	mu.Lock()
	defer mu.Unlock()
	// Each layer's first answer is whole-blob; every later one a range that
	// starts where the answer before it stopped.
	resumed := 0
	for i, r := range ranges {
		if r == "" {
			continue
		}
		resumed++
		var from, to, size int
		if _, err := fmt.Sscanf(r, "bytes %d-%d/%d", &from, &to, &size); err != nil || from%perAnswer != 0 || to != size-1 {
			t.Errorf("answer %d has Content-Range %q, want bytes <a multiple of %d>-<the end>/<size>", i, r, perAnswer)
		}
	}
	if resumed < 3 {
		t.Errorf("the check asked for the rest of a layer %d times (answers %q), want one per cut", resumed, ranges)
	}
}

// serveLayersThrough puts a 64 KiB image at acme/app:1 on the source registry
// and has the sandbox registry answer the check's reads of its layers through
// serve, which sees what the registry would have answered. Every other call,
// the copy's included, reaches the registry as it is.
func (f *imageFixture) serveLayersThrough(t *testing.T, serve func(w http.ResponseWriter, rec *httptest.ResponseRecorder)) {
	t.Helper()
	img, _ := pushImage(t, hostOf(f.source)+"/acme/app:1", linuxAMD64, 64<<10)
	config, _ := img.ConfigName()
	var written atomic.Bool
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut && strings.Contains(r.URL.Path, "/manifests/") {
			defer written.Store(true)
		}
		if !written.Load() || r.Method != http.MethodGet || !strings.Contains(r.URL.Path, "/blobs/") || strings.HasSuffix(r.URL.Path, config.String()) {
			f.sink.Config.Handler.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		f.sink.Config.Handler.ServeHTTP(rec, r)
		serve(w, rec)
	}))
	t.Cleanup(sink.Close)
	f.svc.Images.Registry.BaseURL = sink.URL
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
}

// cutAt answers what rec holds, status and headers included, but ends the
// body after n bytes, as a registry that drops the connection does.
func cutAt(w http.ResponseWriter, rec *httptest.ResponseRecorder, n int) {
	for k, v := range rec.Header() {
		w.Header()[k] = v
	}
	body := rec.Body.Bytes()
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(rec.Code)
	_, _ = w.Write(body[:min(n, len(body))])
}

func deref(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}

// A failed import reads the same on REST, GraphQL and MCP (w22/m785 t005):
// each surface's import answers pending with the source's digest, and every
// surface's read and list of each build shows failed with Render's code and
// the same failureReason.
func TestAFailedImportReadsTheSameOnEverySurface(t *testing.T) {
	f := newImageFixture(t)
	// The three imports go in before any has failed, past Render's two in
	// flight (TestAGroupImportsTwoImagesAtOnceAndTheNextRetriesAfter30Seconds).
	f.svc.Images.MaxInFlight = 3
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	rest := restDriver{t: t, f: f.groupFixture}
	ref := hostOf(f.source) + "/acme/arm:1"
	_, digest := pushImage(t, ref, v1.Platform{OS: "linux", Architecture: "arm64"}, 128)
	const fields = `id status sourceDigest failureCode failureReason`
	result := func(out outcome) map[string]any {
		t.Helper()
		m, ok := out.Raw["result"].(map[string]any)
		if out.Code != "" || !ok {
			t.Fatalf("answer = %+v, want a build", out)
		}
		return m
	}
	var built []string
	for surface, imp := range map[string]func() outcome{
		"REST": func() outcome {
			return rest.call(http.MethodPost, "/v1/sandbox-groups/"+f.group.ID+"/builds", fmt.Sprintf(`{"name":"rest","sourceImage":%q}`, ref))
		},
		"GraphQL": func() outcome {
			return gql.run("importSandboxImage", `mutation($g: String!, $s: String!) { importSandboxImage(sandboxGroupId: $g, name: "gql", sourceImage: $s) { `+fields+` } }`,
				map[string]any{"g": f.group.ID, "s": ref})
		},
		"MCP": func() outcome {
			return mcpd.call("import_sandbox_image", map[string]any{"sandboxGroupId": f.group.ID, "name": "mcp", "sourceImage": ref})
		},
	} {
		b := result(imp())
		if b["status"] != store.SandboxBuildPending || b["sourceDigest"] != digest || b["failureCode"] != nil {
			t.Errorf("%s import = %v, want pending with sourceDigest %s and no failureCode", surface, b, digest)
		}
		built = append(built, b["id"].(string))
	}
	for _, id := range built {
		want := f.waitBuild(t, id)
		if want.FailureCode == nil || *want.FailureCode != buildFailedPlatform {
			t.Fatalf("build %s = %+v, want failed %s", id, want, buildFailedPlatform)
		}
		for surface, read := range map[string]map[string]any{
			"REST":    result(rest.call(http.MethodGet, "/v1/sandbox-groups/"+f.group.ID+"/builds/"+id, "")),
			"GraphQL": result(gql.run("sandboxImage", `query($g: String!, $id: String!) { sandboxImage(sandboxGroupId: $g, id: $id) { `+fields+` } }`, map[string]any{"g": f.group.ID, "id": id})),
			"MCP":     result(mcpd.call("get_sandbox_image", map[string]any{"sandboxGroupId": f.group.ID, "id": id})),
		} {
			if read["status"] != store.SandboxBuildFailed || read["failureCode"] != buildFailedPlatform || read["failureReason"] != *want.FailureReason {
				t.Errorf("%s read of %s = %v, want failed %s %q", surface, id, read, buildFailedPlatform, *want.FailureReason)
			}
		}
	}
	listed := map[string][]any{}
	if l, ok := gql.run("sandboxImages", `query($g: String!) { sandboxImages(sandboxGroupId: $g, status: ["failed"]) { `+fields+` } }`, map[string]any{"g": f.group.ID}).Raw["result"].([]any); ok {
		listed["GraphQL"] = l
	}
	if l, ok := result(mcpd.call("list_sandbox_images", map[string]any{"sandboxGroupId": f.group.ID, "status": []string{"failed"}}))["sandboxImages"].([]any); ok {
		listed["MCP"] = l
	}
	for _, surface := range []string{"GraphQL", "MCP"} {
		if len(listed[surface]) != len(built) {
			t.Errorf("%s lists %d failed images, want %d", surface, len(listed[surface]), len(built))
		}
		for _, item := range listed[surface] {
			if b, _ := item.(map[string]any); b["failureCode"] != buildFailedPlatform {
				t.Errorf("%s lists %v, want failureCode %s", surface, b, buildFailedPlatform)
			}
		}
	}
}

// streamLayer is a v1.Layer backed by an on-demand tar generator so tests can
// exercise multi-hundred-thousand-entry or multi-gigabyte-header bombs without
// materializing hundreds of megabytes in memory.
type streamLayer struct {
	write func(w io.Writer) error
}

func (l streamLayer) Digest() (v1.Hash, error) {
	return v1.Hash{Algorithm: "sha256", Hex: strings.Repeat("0", 64)}, nil
}
func (l streamLayer) DiffID() (v1.Hash, error)            { return l.Digest() }
func (l streamLayer) Compressed() (io.ReadCloser, error)  { return l.Uncompressed() } // stored as a plain tar
func (l streamLayer) Size() (int64, error)                { return 0, nil }
func (l streamLayer) MediaType() (types.MediaType, error) { return types.OCILayer, nil }

func (l streamLayer) Uncompressed() (io.ReadCloser, error) {
	pr, pw := io.Pipe()
	done := make(chan struct{})
	go func() {
		defer close(done)
		bw := bufio.NewWriterSize(pw, 64<<10)
		err := l.write(bw)
		if err == nil {
			err = bw.Flush()
		}
		_ = pw.CloseWithError(err)
	}()
	return &joinedPipeReader{pr: pr, done: done}, nil
}

type joinedPipeReader struct {
	pr   *io.PipeReader
	done chan struct{}
}

func (r *joinedPipeReader) Read(p []byte) (int, error) { return r.pr.Read(p) }
func (r *joinedPipeReader) Close() error {
	err := r.pr.Close()
	<-r.done
	return err
}

// streamImage exposes a fixed list of v1.Layers to readFiles / missingBootTools.
type streamImage struct {
	v1.Image
	layers []v1.Layer
}

func (i streamImage) Layers() ([]v1.Layer, error) { return i.layers, nil }

func TestReadFilesBoundsTarEntriesAndMetadata(t *testing.T) {
	assertBuildFailure := func(t *testing.T, err error, wantCode string, mentions ...string) {
		t.Helper()
		var refused *buildFailure
		if !errors.As(err, &refused) || refused.code != wantCode {
			t.Fatalf("err = %v, want *buildFailure with code %s", err, wantCode)
		}
		for _, m := range mentions {
			if !strings.Contains(refused.reason, m) {
				t.Errorf("failureReason %q does not mention %q", refused.reason, m)
			}
		}
	}

	t.Run("500k zero-byte tar entries trip the default entry cap with unpacked=0", func(t *testing.T) {
		var emitted atomic.Int64
		layer := streamLayer{write: func(w io.Writer) error {
			tw := tar.NewWriter(w)
			for i := range 500_000 {
				if err := tw.WriteHeader(&tar.Header{
					Name:     fmt.Sprintf("f/%d", i),
					Typeflag: tar.TypeReg,
					Mode:     0o644,
					Size:     0,
				}); err != nil {
					return err
				}
				emitted.Add(1)
			}
			return tw.Close()
		}}
		_, err := readFiles(context.Background(), streamImage{Image: empty.Image, layers: []v1.Layer{layer}}, defaultInspectLimits(defaultImportStorageBytes))
		assertBuildFailure(t, err, buildFailedInvalid, "read image tar: ", strconv.Itoa(defaultMaxInspectEntries))
		if got := emitted.Load(); got >= 500_000 {
			t.Errorf("read %d entries before stopping, want prompt stop near %d", got, defaultMaxInspectEntries)
		}
	})

	t.Run("500k zero-byte long-path entries trip the default 32 MiB metadata cap", func(t *testing.T) {
		prefix := "a/" + strings.Repeat("p", 190) + "/"
		var emitted atomic.Int64
		layer := streamLayer{write: func(w io.Writer) error {
			tw := tar.NewWriter(w)
			for i := range 500_000 {
				if err := tw.WriteHeader(&tar.Header{
					Name:     fmt.Sprintf("%s%07d", prefix, i),
					Typeflag: tar.TypeReg,
					Mode:     0o644,
					Size:     0,
				}); err != nil {
					return err
				}
				emitted.Add(1)
			}
			return tw.Close()
		}}
		_, err := readFiles(context.Background(), streamImage{Image: empty.Image, layers: []v1.Layer{layer}}, defaultInspectLimits(defaultImportStorageBytes))
		assertBuildFailure(t, err, buildFailedInvalid, "read image tar: ", "metadata", "32 MiB")
		if got := emitted.Load(); got > 200_000 {
			t.Errorf("read %d long-path entries before stopping, want stop near 168k (32 MiB)", got)
		}
	})

	t.Run("long symlink targets count toward retained metadata cap", func(t *testing.T) {
		lim := inspectLimits{maxEntries: 1000, maxTreeBytes: 1024, maxStreamBytes: 1 << 20}.withDefaults(defaultImportStorageBytes)
		var entries []tarEntry
		target := "/" + strings.Repeat("x", 256)
		for i := range 10 {
			entries = append(entries, symlink(fmt.Sprintf("l/%d", i), target))
		}
		_, err := readFiles(context.Background(), imageOf(t, tarLayer(t, entries...)), lim)
		assertBuildFailure(t, err, buildFailedInvalid, "read image tar: ", "metadata")
	})

	t.Run("whiteout tombstone and opaque-dir floods are bounded too", func(t *testing.T) {
		lim := inspectLimits{maxEntries: 50, maxTreeBytes: 1 << 20, maxStreamBytes: 1 << 20}.withDefaults(defaultImportStorageBytes)
		var tombstones, opaques []tarEntry
		for i := range 60 {
			tombstones = append(tombstones, whiteout(fmt.Sprintf("d/f%d", i)))
			opaques = append(opaques, opaque(fmt.Sprintf("d%d", i)))
		}
		_, err := readFiles(context.Background(), imageOf(t, tarLayer(t, tombstones...)), lim)
		assertBuildFailure(t, err, buildFailedInvalid, "read image tar: ", "50")
		_, err = readFiles(context.Background(), imageOf(t, tarLayer(t, opaques...)), lim)
		assertBuildFailure(t, err, buildFailedInvalid, "read image tar: ", "50")
	})

	t.Run("whited-out 100 GB file fails immediately without decompressing payload", func(t *testing.T) {
		// Lower layer declares a 100 GB header and writes no payload because
		// readFiles must reject the header before calling r.Next() to skip it.
		var rawHeader bytes.Buffer
		tw := tar.NewWriter(&rawHeader)
		if err := tw.WriteHeader(&tar.Header{
			Name:     "var/huge",
			Typeflag: tar.TypeReg,
			Mode:     0o644,
			Size:     100 * store.BytesPerDecimalGB,
		}); err != nil {
			t.Fatal(err)
		}
		headerOnly := rawHeader.Bytes()
		lower := streamLayer{write: func(w io.Writer) error {
			_, err := w.Write(headerOnly)
			return err
		}}
		upper := tarLayer(t, whiteout("var/huge"))
		_, err := readFiles(context.Background(), streamImage{Image: empty.Image, layers: []v1.Layer{lower, upper}}, defaultInspectLimits(defaultImportStorageBytes))
		assertBuildFailure(t, err, buildFailedInvalid, "read image tar: ", "80.0 GB")
	})

	t.Run("trailing garbage past stream cap after tar EOF fails invalid_image", func(t *testing.T) {
		lim := inspectLimits{maxEntries: 100, maxTreeBytes: 1 << 20, maxStreamBytes: 4096}.withDefaults(defaultImportStorageBytes)
		layer := streamLayer{write: func(w io.Writer) error {
			tw := tar.NewWriter(w)
			if err := tw.WriteHeader(&tar.Header{Name: "bin/sh", Typeflag: tar.TypeReg, Mode: 0o755, Size: 0}); err != nil {
				return err
			}
			if err := tw.Close(); err != nil {
				return err
			}
			_, err := w.Write(make([]byte, 16<<10))
			return err
		}}
		_, err := readFiles(context.Background(), streamImage{Image: empty.Image, layers: []v1.Layer{layer}}, lim)
		assertBuildFailure(t, err, buildFailedInvalid, "read image tar: ", "4 KiB")
	})

	t.Run("visible file past 40 GB still fails with Render importStorageExceeded first", func(t *testing.T) {
		var rawHeader bytes.Buffer
		tw := tar.NewWriter(&rawHeader)
		if err := tw.WriteHeader(&tar.Header{
			Name:     "var/huge",
			Typeflag: tar.TypeReg,
			Mode:     0o644,
			Size:     100 * store.BytesPerDecimalGB,
		}); err != nil {
			t.Fatal(err)
		}
		headerOnly := rawHeader.Bytes()
		layer := streamLayer{write: func(w io.Writer) error {
			_, err := w.Write(headerOnly)
			return err
		}}
		_, err := readFiles(context.Background(), streamImage{Image: empty.Image, layers: []v1.Layer{layer}}, defaultInspectLimits(defaultImportStorageBytes))
		assertBuildFailure(t, err, buildFailedInternal, "temporary storage", "40.0 GB", "unpack to more than that")
	})

	t.Run("lower-layer whiteout behind recreated upper-layer directory preserves upper children", func(t *testing.T) {
		for _, withExplicitDir := range []bool{true, false} {
			upper := []tarEntry{file("bin/sh"), file("bin/cat"), file("bin/mkdir"), file("bin/mount"), file("bin/umount"), file("sbin/pivot_root")}
			if withExplicitDir {
				upper = append([]tarEntry{dir("bin")}, upper...)
			}
			img := imageOf(t,
				tarLayer(t, file("bin/old"), file("bin/sh")),
				tarLayer(t, whiteout("bin")),
				tarLayer(t, upper...),
			)
			files, err := readFiles(context.Background(), img, defaultInspectLimits(defaultImportStorageBytes))
			if err != nil {
				t.Fatalf("withExplicitDir=%v: readFiles = %v", withExplicitDir, err)
			}
			if !files.regular("/bin/sh") {
				t.Errorf("withExplicitDir=%v: /bin/sh missing after upper layer recreated /bin", withExplicitDir)
			}
			if files.regular("/bin/old") {
				t.Errorf("withExplicitDir=%v: /bin/old leaked through middle-layer whiteout of /bin", withExplicitDir)
			}
		}
	})

	t.Run("merged-usr boot-tool check passes under default limits", func(t *testing.T) {
		img := imageOf(t, tarLayer(t,
			symlink("bin", "usr/bin"),
			symlink("sbin", "usr/sbin"),
			dir("usr/bin"),
			file("usr/bin/dash"),
			symlink("usr/bin/sh", "dash"),
			file("usr/bin/busybox"),
			hardlink("usr/bin/cat", "usr/bin/busybox"),
			symlink("usr/bin/mkdir", "busybox"),
			file("usr/bin/mount"),
			file("usr/bin/umount"),
			file("usr/sbin/pivot_root"),
		))
		missing, err := missingBootTools(context.Background(), img, defaultSearchPath, defaultInspectLimits(defaultImportStorageBytes))
		if err != nil || len(missing) != 0 {
			t.Fatalf("merged-usr missingBootTools = %v, %v; want none", missing, err)
		}
	})
}

// w33/m1062: exceeding tar-entry, retained-metadata, or inspection sub-timeout
// bounds fails deterministically across REST, GraphQL, and MCP, deletes the
// copied Zot tag, and frees the tenant and global import worker slots.
func TestImportInspectionBoundsFailCleanlyAndFreeWorker(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: f.sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
	src := hostOf(f.source)
	gql := newGQLDriver(t, f.svc)
	mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
	rest := restDriver{t: t, f: f.groupFixture}

	inSink := func(t *testing.T, buildID string) bool {
		t.Helper()
		repo, err := f.svc.Images.imageRepository(f.ws, buildID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = remote.Head(repo.Tag(imageTag), remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: "bex-sandbox-importer", Password: "importer-pw"})))
		return err == nil
	}

	readAllSurfaces := func(t *testing.T, id string) map[string]map[string]any {
		t.Helper()
		extract := func(out outcome) map[string]any {
			m, ok := out.Raw["result"].(map[string]any)
			if out.Code != "" || !ok {
				t.Fatalf("answer = %+v, want a build", out)
			}
			return m
		}
		const fields = `id status failureCode failureReason`
		return map[string]map[string]any{
			"REST":    extract(rest.call(http.MethodGet, "/v1/sandbox-groups/"+f.group.ID+"/builds/"+id, "")),
			"GraphQL": extract(gql.run("sandboxImage", `query($g: String!, $id: String!) { sandboxImage(sandboxGroupId: $g, id: $id) { `+fields+` } }`, map[string]any{"g": f.group.ID, "id": id})),
			"MCP":     extract(mcpd.call("get_sandbox_image", map[string]any{"sandboxGroupId": f.group.ID, "id": id})),
		}
	}

	t.Run("tar-entry cap fails invalid_image, deletes Zot tag, and frees worker", func(t *testing.T) {
		f.svc.Images.inspectCaps = inspectLimits{maxEntries: 12}
		t.Cleanup(func() { f.svc.Images.inspectCaps = inspectLimits{} })

		entries := []tarEntry{file("bin/sh"), file("bin/cat"), file("bin/mkdir"), file("bin/mount"), file("bin/umount"), file("sbin/pivot_root")}
		for i := range 20 {
			entries = append(entries, tarEntry{name: fmt.Sprintf("z/%d", i), kind: tar.TypeReg, size: 0})
		}
		ref := src + "/acme/many-entries:1"
		pushTo(t, ref, imageOf(t, tarLayer(t, entries...)))

		b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"many","sourceImage":%q}`, ref)).ID)
		if b.Status != store.SandboxBuildFailed || deref(b.FailureCode) != buildFailedInvalid || !strings.HasPrefix(deref(b.FailureReason), "read image tar: ") {
			t.Fatalf("build = %+v (code %s, reason %q), want failed invalid_image with read image tar prefix", b, deref(b.FailureCode), deref(b.FailureReason))
		}
		if inSink(t, b.ID) {
			t.Errorf("failed build %s tag stayed in Zot", b.ID)
		}
		for surface, got := range readAllSurfaces(t, b.ID) {
			if got["status"] != store.SandboxBuildFailed || got["failureCode"] != buildFailedInvalid || got["failureReason"] != *b.FailureReason {
				t.Errorf("%s read = %v, want failed %s %q", surface, got, buildFailedInvalid, *b.FailureReason)
			}
		}

		// A valid small image immediately succeeds, proving worker and tenant slots were freed.
		okRef := src + "/acme/small-ok:1"
		pushTo(t, okRef, imageOf(t, bootToolsLayer(t)))
		if okBuild := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"ok","sourceImage":%q}`, okRef)).ID); okBuild.Status != store.SandboxBuildSucceeded {
			t.Fatalf("subsequent valid build = %+v (reason %s), want succeeded", okBuild, deref(okBuild.FailureReason))
		}
	})

	t.Run("retained metadata cap fails invalid_image and deletes Zot tag", func(t *testing.T) {
		f.svc.Images.inspectCaps = inspectLimits{maxTreeBytes: 256}
		t.Cleanup(func() { f.svc.Images.inspectCaps = inspectLimits{} })

		entries := []tarEntry{file("bin/sh"), file("bin/cat"), file("bin/mkdir"), file("bin/mount"), file("bin/umount"), file("sbin/pivot_root")}
		for i := range 5 {
			entries = append(entries, file(fmt.Sprintf("long/%s/%d", strings.Repeat("a", 80), i)))
		}
		ref := src + "/acme/long-paths:1"
		pushTo(t, ref, imageOf(t, tarLayer(t, entries...)))

		b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"long","sourceImage":%q}`, ref)).ID)
		if b.Status != store.SandboxBuildFailed || deref(b.FailureCode) != buildFailedInvalid || !strings.HasPrefix(deref(b.FailureReason), "read image tar: ") {
			t.Fatalf("build = %+v (code %s, reason %q), want failed invalid_image with read image tar prefix", b, deref(b.FailureCode), deref(b.FailureReason))
		}
		if inSink(t, b.ID) {
			t.Errorf("failed build %s tag stayed in Zot", b.ID)
		}
	})

	t.Run("checkImported sub-timeout fails deadline_exceeded, deletes Zot tag, and frees worker", func(t *testing.T) {
		f2 := newImageFixture(t)
		f2.svc.Images.checkTimeout = 100 * time.Millisecond
		var stall atomic.Bool
		stall.Store(true)
		f2.serveLayersThrough(t, func(w http.ResponseWriter, rec *httptest.ResponseRecorder) {
			if stall.Load() {
				time.Sleep(400 * time.Millisecond)
			}
			for k, v := range rec.Header() {
				w.Header()[k] = v
			}
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
		})

		b := f2.waitBuild(t, f2.mustImport(t, fmt.Sprintf(`{"name":"slow","sourceImage":%q}`, hostOf(f2.source)+"/acme/app:1")).ID)
		if b.Status != store.SandboxBuildFailed || deref(b.FailureCode) != buildFailedDeadline || !strings.Contains(deref(b.FailureReason), "image inspection did not finish within") {
			t.Fatalf("slow inspection = %+v (code %s, reason %q), want failed deadline_exceeded", b, deref(b.FailureCode), deref(b.FailureReason))
		}
		repo, err := f2.svc.Images.imageRepository(f2.ws, b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := remote.Head(repo.Tag(imageTag), remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: "bex-sandbox-importer", Password: "importer-pw"}))); err == nil {
			t.Errorf("timed-out inspection build %s tag stayed in Zot", b.ID)
		}

		// Once inspection is fast again, another import succeeds immediately.
		stall.Store(false)
		f2.svc.Images.checkTimeout = 10 * time.Second
		if okBuild := f2.waitBuild(t, f2.mustImport(t, fmt.Sprintf(`{"name":"fast","sourceImage":%q}`, hostOf(f2.source)+"/acme/app:1")).ID); okBuild.Status != store.SandboxBuildSucceeded {
			t.Fatalf("fast retry = %+v (reason %s), want succeeded", okBuild, deref(okBuild.FailureReason))
		}
	})
}

// defaultInspectLimits is what an Importer with no caps of its own inspects
// under (withDefaults).
func defaultInspectLimits(unpacked int64) inspectLimits {
	return (inspectLimits{}).withDefaults(unpacked)
}
