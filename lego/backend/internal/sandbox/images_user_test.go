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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w3-routine/m765: Render ignores an image's USER, and every command in a sandbox
// starts as root. The container runtime takes a Pod's user from its image, so
// the image a sandbox starts from is stored with none. These run against a
// real control-plane Postgres, a source registry and the sandbox registry.

var importerAuth = remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: "bex-sandbox-importer", Password: "importer-pw"}))

// userImage is a linux/amd64 image whose config names user and carries the
// rest of what a Dockerfile sets, which the import must keep.
func userImage(t *testing.T, user string) v1.Image {
	t.Helper()
	img, err := random.Image(256, 3)
	if err != nil {
		t.Fatal(err)
	}
	if img, err = mutate.AppendLayers(img, bootToolsLayer(t)); err != nil {
		t.Fatal(err)
	}
	cfg, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.DeepCopy()
	cfg.OS, cfg.Architecture = linuxAMD64.OS, linuxAMD64.Architecture
	cfg.Config.User = user
	cfg.Config.WorkingDir = "/home/app"
	cfg.Config.Env = []string{"PATH=/usr/local/bin:/usr/bin:/bin:/sbin", "CURL_CA_BUNDLE=/cacert.pem"}
	cfg.Config.Entrypoint = []string{"/entrypoint.sh"}
	cfg.Config.Cmd = []string{"serve"}
	cfg.Config.Labels = map[string]string{"org.opencontainers.image.title": "fixture"}
	if img, err = mutate.ConfigFile(img, cfg); err != nil {
		t.Fatal(err)
	}
	return img
}

// storedTag is one of a build's tags in the sandbox registry.
func (f *imageFixture) storedTag(t *testing.T, buildID, tag string) name.Tag {
	t.Helper()
	repo, err := f.svc.Images.imageRepository(f.ws, buildID)
	if err != nil {
		t.Fatal(err)
	}
	return repo.Tag(tag)
}

// storedImage is the image the sandbox registry holds under a build's tag,
// and its digest.
func (f *imageFixture) storedImage(t *testing.T, buildID, tag string) (v1.Image, string) {
	t.Helper()
	img, err := remote.Image(f.storedTag(t, buildID, tag), importerAuth)
	if err != nil {
		t.Fatalf("image %s of %s: %v", tag, buildID, err)
	}
	digest, err := img.Digest()
	if err != nil {
		t.Fatal(err)
	}
	return img, digest.String()
}

func (f *imageFixture) buildRow(t *testing.T, buildID string) store.SandboxBuild {
	t.Helper()
	b, err := f.st.SandboxBuild(context.Background(), f.ws, f.group.ID, buildID)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// startedFrom creates a sandbox from the build and returns the image its Pod
// was started with.
func (f *imageFixture) startedFrom(t *testing.T, buildID string) string {
	t.Helper()
	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q}`, f.ws, f.group.ID, buildID))
	var sb Sandbox
	if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
		t.Fatalf("create from %s = %d %s", buildID, code, body)
	}
	return f.os.boxes[f.os.idOf(sb.ID)].image
}

func layerDigests(t *testing.T, img v1.Image) []string {
	t.Helper()
	layers, err := img.Layers()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range layers {
		d, err := l.Digest()
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, d.String())
	}
	return out
}

// sameButForUser fails unless stored is source with its config's User
// emptied: every other field of the config, and every layer, as the source
// has them.
func sameButForUser(t *testing.T, source, stored v1.Image) {
	t.Helper()
	want, err := source.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	got, err := stored.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	if got.Config.User != "" {
		t.Fatalf("the stored image's USER is %q, want none: its sandbox would not run as root", got.Config.User)
	}
	want = want.DeepCopy()
	want.Config.User = ""
	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(got)
	if string(gotJSON) != string(wantJSON) {
		t.Fatalf("the stored config = %s\nwant the source's but for its USER: %s", gotJSON, wantJSON)
	}
	if got, want := layerDigests(t, stored), layerDigests(t, source); !slices.Equal(got, want) {
		t.Fatalf("the stored layers = %v, want the source's %v", got, want)
	}
}

func TestImportStoresAnImageWithItsUserIgnored(t *testing.T) {
	f := newImageFixture(t)
	// Zot links a mounted layer from any repository the importer reads
	// (w5/192): the rewritten image must be uploaded as the plain one is.
	mounts := f.watchSink(t, isMount)

	for n, user := range []string{"app", "1000", "app:staff", "1000:1000", "root", "0"} {
		imageName := fmt.Sprintf("user-%d", n)
		ref := fmt.Sprintf("%s/acme/%s:1", hostOf(f.source), imageName)
		source := userImage(t, user)
		sourceDigest := pushTo(t, ref, source)
		b := f.mustImport(t, fmt.Sprintf(`{"name":%q,"sourceImage":%q}`, imageName, ref))
		if done := f.waitBuild(t, b.ID); done.Status != store.SandboxBuildSucceeded || done.SourceDigest != sourceDigest {
			t.Fatalf("USER %s: import = %+v, want it succeeded with the source's digest %s", user, done, sourceDigest)
		}
		stored, storedDigest := f.storedImage(t, b.ID, imageTag)
		sameButForUser(t, source, stored)
		row := f.buildRow(t, b.ID)
		if !row.UserIgnored || row.ImageDigest == nil || *row.ImageDigest != storedDigest || storedDigest == sourceDigest {
			t.Fatalf("USER %s: build row = %+v, want it to name the stored image %s, which is not the source's %s", user, row, storedDigest, sourceDigest)
		}
		if got, want := *row.SizeBytes, mustImageBytes(t, stored); got != want {
			t.Fatalf("USER %s: recorded size = %d, want the stored image's %d", user, got, want)
		}
		// A sandbox starts from the stored image, pinned by its digest.
		want := fmt.Sprintf("/snapshots/%s/images/%s@%s", store.SandboxNamespace(f.ws), b.ID, storedDigest)
		if got := f.startedFrom(t, b.ID); !strings.HasSuffix(got, want) {
			t.Fatalf("USER %s: the sandbox started from %q, want %q", user, got, want)
		}
		// The same tag again is the same build: the dedupe is on the source's digest.
		if again := f.mustImport(t, fmt.Sprintf(`{"name":%q,"sourceImage":%q}`, imageName, ref)); again.ID != b.ID {
			t.Fatalf("USER %s: re-import = %s, want the existing build %s", user, again.ID, b.ID)
		}
	}
	if got := mounts(); len(got) != 0 {
		t.Fatalf("the import asked the sandbox registry to mount blobs: %v", got)
	}
}

func mustImageBytes(t *testing.T, img v1.Image) int64 {
	t.Helper()
	n, err := imageBytes(img)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// An image that names no USER is stored byte for byte, as before: its digest
// is the source's.
func TestImportLeavesAnImageWithoutAUserAsItIs(t *testing.T) {
	f := newImageFixture(t)
	ref := hostOf(f.source) + "/acme/rootful:1"
	source := userImage(t, "")
	digest := pushTo(t, ref, source)
	b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"rootful","sourceImage":%q}`, ref)).ID)
	_, stored := f.storedImage(t, b.ID, imageTag)
	if row := f.buildRow(t, b.ID); b.Status != store.SandboxBuildSucceeded || stored != digest || !row.UserIgnored || *row.ImageDigest != digest {
		t.Fatalf("import = %+v, stored %s, row %+v; want the source's own image %s", b, stored, row, digest)
	}
}

// A private source is read with the caller's credential, and its USER is
// ignored like any other's.
func TestPrivateImportIgnoresTheUserToo(t *testing.T) {
	f := newImageFixture(t)
	const password = "s3cret-registry-token"
	reg := registry.New()
	private := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if user, pass, ok := r.BasicAuth(); !ok || user != "bot" || pass != password {
			w.Header().Set("WWW-Authenticate", `Basic realm="private"`)
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		reg.ServeHTTP(w, r)
	}))
	t.Cleanup(private.Close)
	source := userImage(t, "app")
	ref := hostOf(private) + "/acme/private:1"
	pushTo(t, ref, source, remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: "bot", Password: password})))
	b := f.mustImport(t, fmt.Sprintf(`{"name":"private","sourceImage":%q,"registryCredential":{"username":"bot","password":%q}}`, ref, password))
	if done := f.waitBuild(t, b.ID); done.Status != store.SandboxBuildSucceeded {
		t.Fatalf("private import = %+v", done)
	}
	stored, _ := f.storedImage(t, b.ID, imageTag)
	sameButForUser(t, source, stored)
}

// importedBefore leaves a succeeded build as an import before w3-routine/m765 left
// it: the source's own image under the build's tag, and a row that names it
// and does not say its USER is ignored.
func (f *imageFixture) importedBefore(t *testing.T, imageName string, source v1.Image) (store.SandboxBuild, string) {
	t.Helper()
	// The build's row comes from an import of some other image, so the
	// registry holds nothing of source's that today's import would write.
	ref := fmt.Sprintf("%s/acme/%s:1", hostOf(f.source), imageName)
	pushTo(t, ref, userImage(t, ""))
	b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":%q,"sourceImage":%q}`, imageName, ref)).ID)
	if b.Status != store.SandboxBuildSucceeded {
		t.Fatalf("import = %+v", b)
	}
	digest := pushTo(t, f.storedTag(t, b.ID, imageTag).String(), source, importerAuth)
	if _, err := f.st.Pool.Exec(context.Background(),
		`UPDATE sandbox_builds SET source_digest = $2, image_digest = $2, size_bytes = $3, user_ignored = false WHERE id = $1`,
		b.ID, digest, mustImageBytes(t, source)); err != nil {
		t.Fatal(err)
	}
	return f.buildRow(t, b.ID), digest
}

// isWrite picks a request that changes the sandbox registry.
func isWrite(r *http.Request) bool { return r.Method != http.MethodGet && r.Method != http.MethodHead }

// A build imported before the change still names its image's USER. The first
// sandbox created from it starts from that image with the USER ignored, and
// the build then names what is stored, so the next create asks the registry
// nothing.
func TestACreateIgnoresTheUserOfABuildImportedBefore(t *testing.T) {
	f := newImageFixture(t)
	source := userImage(t, "app:staff")
	before, sourceDigest := f.importedBefore(t, "legacy", source)
	if before.UserIgnored || *before.ImageDigest != sourceDigest {
		t.Fatalf("fixture row = %+v", before)
	}
	writes := f.watchSink(t, isWrite)

	started := f.startedFrom(t, before.ID)
	stored, storedDigest := f.storedImage(t, before.ID, rootImageTag)
	sameButForUser(t, source, stored)
	if want := fmt.Sprintf("/snapshots/%s/images/%s@%s", store.SandboxNamespace(f.ws), before.ID, storedDigest); !strings.HasSuffix(started, want) {
		t.Fatalf("the sandbox started from %q, want the rewritten image %s", started, storedDigest)
	}
	after := f.buildRow(t, before.ID)
	if !after.UserIgnored || *after.ImageDigest != storedDigest || after.SourceDigest != sourceDigest || !after.FinishedAt.Equal(*before.FinishedAt) {
		t.Fatalf("build row after the create = %+v, want the stored image %s, the source's digest and the import's own finish time", after, storedDigest)
	}
	// Only a config and a manifest were written: no layer was uploaded again.
	var blobs, manifests int
	rewrite := writes()
	for _, w := range rewrite {
		switch {
		case strings.HasPrefix(w, "PUT ") && strings.Contains(w, "/manifests/"):
			manifests++
		case strings.HasPrefix(w, "POST ") && strings.Contains(w, "/blobs/uploads"):
			blobs++
		}
	}
	if manifests != 1 || blobs != 1 {
		t.Fatalf("the rewrite made these writes: %v; want one blob (the config) and one manifest", rewrite)
	}
	// The image as it was imported stays under its own tag, so a rewrite the
	// database did not record loses nothing (TestARewriteThatWasNotRecordedIsMadeAgain).
	if _, kept := f.storedImage(t, before.ID, imageTag); kept != sourceDigest {
		t.Fatalf("the import's own tag names %s, want it left at %s", kept, sourceDigest)
	}
	// The read still shows the source's digest.
	code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+f.group.ID+"/builds/"+before.ID, "")
	if code != http.StatusOK || !strings.Contains(body, `"sourceDigest":"`+sourceDigest+`"`) || strings.Contains(body, storedDigest) {
		t.Fatalf("read = %d %s, want the source's digest and not the stored one", code, body)
	}

	if again := f.startedFrom(t, before.ID); again != started || len(writes()) != len(rewrite) {
		t.Fatalf("a second create started %q after writes %v; want %q and nothing more written than %v", again, writes(), started, rewrite)
	}
}

// A build imported before whose image names no USER is only marked: nothing
// is written, and its digest stays.
func TestACreateOnlyMarksABuildImportedBeforeThatNamesNoUser(t *testing.T) {
	f := newImageFixture(t)
	before, digest := f.importedBefore(t, "legacy-root", userImage(t, ""))
	writes := f.watchSink(t, isWrite)
	started := f.startedFrom(t, before.ID)
	if after := f.buildRow(t, before.ID); !after.UserIgnored || *after.ImageDigest != digest || !strings.HasSuffix(started, "@"+digest) || len(writes()) != 0 {
		t.Fatalf("row = %+v, started %q, writes %v; want the same image %s, marked, and nothing written", after, started, writes(), digest)
	}
}

// A build imported before whose image the registry cannot serve is a 503 the
// caller can retry, not a sandbox that would run as the image's user.
func TestACreateFromABuildImportedBeforeNeedsItsImage(t *testing.T) {
	f := newImageFixture(t)
	before, _ := f.importedBefore(t, "legacy-gone", userImage(t, "app"))
	gone := "sha256:" + strings.Repeat("0", 64)
	if _, err := f.st.Pool.Exec(context.Background(), `UPDATE sandbox_builds SET image_digest = $2 WHERE id = $1`, before.ID, gone); err != nil {
		t.Fatal(err)
	}
	created := len(f.os.boxes)
	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q}`, f.ws, f.group.ID, before.ID))
	if code != http.StatusServiceUnavailable || errCode(body) != CodeSandboxImagesUnavailable || strings.Contains(body, hostOf(f.sink)) {
		t.Fatalf("create = %d %s, want 503 %s and no registry address", code, body, CodeSandboxImagesUnavailable)
	}
	if after := f.buildRow(t, before.ID); after.UserIgnored || *after.ImageDigest != gone || len(f.os.boxes) != created {
		t.Fatalf("row = %+v with %d sandboxes; want it unchanged and no sandbox started", after, len(f.os.boxes))
	}
}

// deletedMeanwhile is a store whose build is deleted between a create's read
// of it and the record of its rewrite.
type deletedMeanwhile struct{ ImageStore }

func (deletedMeanwhile) IgnoreSandboxBuildUser(context.Context, string, string) (bool, error) {
	return false, nil
}

// failsOnce is a store that cannot record a rewrite the first time.
type failsOnce struct {
	ImageStore
	failed bool
}

func (s *failsOnce) IgnoreSandboxBuildUser(ctx context.Context, id, imageDigest string) (bool, error) {
	if !s.failed {
		s.failed = true
		return false, errors.New("the database is restarting")
	}
	return s.ImageStore.IgnoreSandboxBuildUser(ctx, id, imageDigest)
}

// A rewrite the database did not record starts no sandbox and loses nothing:
// the build still names its own image, and the next create writes the same
// one again.
func TestARewriteThatWasNotRecordedIsMadeAgain(t *testing.T) {
	f := newImageFixture(t)
	source := userImage(t, "app")
	before, sourceDigest := f.importedBefore(t, "legacy-retry", source)
	f.svc.Images.Store = &failsOnce{ImageStore: f.svc.Images.Store}
	created := len(f.os.boxes)
	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q}`, f.ws, f.group.ID, before.ID))
	if code < 500 || len(f.os.boxes) != created {
		t.Fatalf("create = %d %s with %d sandboxes, want an error and none started", code, body, len(f.os.boxes)-created)
	}
	if row := f.buildRow(t, before.ID); row.UserIgnored || *row.ImageDigest != sourceDigest {
		t.Fatalf("row = %+v, want it unchanged", row)
	}
	_, written := f.storedImage(t, before.ID, rootImageTag)
	if started := f.startedFrom(t, before.ID); !strings.HasSuffix(started, "@"+written) {
		t.Fatalf("the next create started %q, want the rewritten image %s", started, written)
	}
}

// Deleting a build imported before deletes both of its images.
func TestDeletingABuildImportedBeforeDeletesBothItsImages(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: f.svc.Images.Registry}
	before, _ := f.importedBefore(t, "legacy-both", userImage(t, "app"))
	f.startedFrom(t, before.ID)
	f.storedImage(t, before.ID, rootImageTag)
	if err := f.svc.Images.deleteImported(context.Background(), f.ws, []string{before.ID}); err != nil {
		t.Fatal(err)
	}
	f.noImage(t, before.ID)
}

// noImage fails while the sandbox registry holds an image of the build.
func (f *imageFixture) noImage(t *testing.T, buildID string) {
	t.Helper()
	for _, tag := range []string{imageTag, rootImageTag} {
		if _, err := remote.Head(f.storedTag(t, buildID, tag), importerAuth); err == nil {
			t.Errorf("the registry still holds %s under %s", buildID, tag)
		}
	}
}

// A build deleted while a create rewrites its image answers not found, and
// the image just written does not stay behind under the deleted build's tag.
func TestABuildDeletedWhileItsUserIsIgnoredLeavesNoImage(t *testing.T) {
	f := newImageFixture(t)
	before, _ := f.importedBefore(t, "legacy-deleted", userImage(t, "app"))
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: f.svc.Images.Registry}
	f.svc.Images.Store = deletedMeanwhile{f.svc.Images.Store}
	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q}`, f.ws, f.group.ID, before.ID))
	if code != http.StatusNotFound || errCode(body) != CodeBuildNotFound {
		t.Fatalf("create = %d %s, want 404 %s", code, body, CodeBuildNotFound)
	}
	f.noImage(t, before.ID)
}
