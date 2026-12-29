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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/registry"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/empty"
	"github.com/google/go-containerregistry/pkg/v1/mutate"
	"github.com/google/go-containerregistry/pkg/v1/random"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/types"
	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w2/m358: imported sandbox images against a real control-plane Postgres, a
// source registry and the sandbox registry (both in-process), with every
// /v1/sandbox-groups response checked against Render's pinned schema.

type imageFixture struct {
	*groupFixture
	source, sink *httptest.Server
	group        Group
}

func newImageFixture(t *testing.T) *imageFixture {
	t.Helper()
	f := newGroupFixture(t)
	source := httptest.NewServer(registry.New())
	t.Cleanup(source.Close)
	sink := httptest.NewServer(registry.New())
	t.Cleanup(sink.Close)
	f.svc.Images = &Images{
		Store:    f.st,
		Registry: RegistryConfig{BaseURL: sink.URL, Prefix: DefaultSnapshotRepoPrefix, User: "bex-sandbox-importer", Password: "importer-pw"},
		// The in-process registries listen on loopback, which the default
		// transport's dial guard refuses (TestImportRefusesAPrivateSource).
		SourceTransport: http.DefaultTransport,
	}
	g := f.createGroup(t, "images")
	return &imageFixture{groupFixture: f, source: source, sink: sink, group: g}
}

func hostOf(s *httptest.Server) string { return strings.TrimPrefix(s.URL, "http://") }

// pushImage puts a random image with the given platform, holding the tools
// Render requires of a sandbox image (bootToolsLayer), at ref on the source
// registry and returns its digest.
func pushImage(t *testing.T, ref string, platform v1.Platform, layerBytes int64) (v1.Image, string) {
	t.Helper()
	img, err := random.Image(layerBytes, 2)
	if err != nil {
		t.Fatal(err)
	}
	if img, err = mutate.AppendLayers(img, bootToolsLayer(t)); err != nil {
		t.Fatal(err)
	}
	img = onPlatform(t, img, platform)
	return img, pushTo(t, ref, img)
}

// onPlatform is img with its config naming platform.
func onPlatform(t *testing.T, img v1.Image, platform v1.Platform) v1.Image {
	t.Helper()
	cfg, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.DeepCopy()
	cfg.OS, cfg.Architecture, cfg.Variant = platform.OS, platform.Architecture, platform.Variant
	if img, err = mutate.ConfigFile(img, cfg); err != nil {
		t.Fatal(err)
	}
	return img
}

func (f *imageFixture) importImage(t *testing.T, body string) (int, string) {
	t.Helper()
	return f.do(t, http.MethodPost, "/v1/sandbox-groups/"+f.group.ID+"/builds", body)
}

// waitBuild polls the build until it settles.
func (f *imageFixture) waitBuild(t *testing.T, id string) Build {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for {
		code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+f.group.ID+"/builds/"+id, "")
		var b Build
		if err := json.Unmarshal([]byte(body), &b); code != http.StatusOK || err != nil {
			t.Fatalf("get build = %d %s", code, body)
		}
		if b.Status == store.SandboxBuildSucceeded || b.Status == store.SandboxBuildFailed {
			return b
		}
		if time.Now().After(deadline) {
			t.Fatalf("build %s still %s", id, b.Status)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func (f *imageFixture) mustImport(t *testing.T, body string) Build {
	t.Helper()
	code, body := f.importImage(t, body)
	var b Build
	if err := json.Unmarshal([]byte(body), &b); code != http.StatusCreated || err != nil {
		t.Fatalf("import = %d %s", code, body)
	}
	return b
}

// A build's source reads as Render's contract, CLI and SDKs split it
// (w8-routine/482): the registry and repository path, then the image's own
// name. The rows are as the store keeps them, the registry and the whole path,
// which is also how every build imported before the split was stored.
func TestBuildViewSplitsTheSourceAsRender(t *testing.T) {
	digest := "sha256:" + strings.Repeat("c", 64)
	for _, tc := range []struct {
		ref                       string // what the import named
		registry, path, reference string // as the store keeps it
		repository, image         string // as every surface reads it
	}{
		{"python:3.13", "docker.io", "library/python", "3.13", "docker.io/library", "python"},
		{"nginxinc/nginx-unprivileged:alpine-slim", "docker.io", "nginxinc/nginx-unprivileged", "alpine-slim", "docker.io/nginxinc", "nginx-unprivileged"},
		{"ghcr.io/acme/tools/agent@" + digest, "ghcr.io", "acme/tools/agent", digest, "ghcr.io/acme/tools", "agent"},
		{"registry.example.com/agent:1", "registry.example.com", "agent", "1", "registry.example.com", "agent"},
	} {
		got := buildView(store.SandboxBuild{SourceRepository: tc.registry, SourceImage: tc.path, SourceReference: tc.reference}).Source
		if want := (BuildSource{Repository: tc.repository, Image: tc.image, Reference: tc.reference}); got != want {
			t.Errorf("%s: source = %+v, want %+v", tc.ref, got, want)
		}
	}
}

func TestImportImageThenStartASandboxFromIt(t *testing.T) {
	f := newImageFixture(t)
	ref := hostOf(f.source) + "/library/py:3.13"
	_, digest := pushImage(t, ref, linuxAMD64, 512)

	b := f.mustImport(t, fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref))
	if b.SourceDigest != digest || b.Source != (BuildSource{Repository: hostOf(f.source) + "/library", Image: "py", Reference: "3.13"}) ||
		b.SandboxGroupID != f.group.ID || (b.Status != store.SandboxBuildPending && b.Status != store.SandboxBuildRunning) {
		t.Fatalf("import = %+v, want source %s digest %s, pending or running", b, ref, digest)
	}
	done := f.waitBuild(t, b.ID)
	if done.Status != store.SandboxBuildSucceeded || done.FinishedAt == nil || done.FailureReason != nil {
		t.Fatalf("settled build = %+v", done)
	}

	// The copy is in the workspace's snapshot namespace in the sandbox registry.
	stored, err := name.ParseReference(fmt.Sprintf("%s/snapshots/%s/images/%s:image", hostOf(f.sink), store.SandboxNamespace(f.ws), b.ID), name.Insecure)
	if err != nil {
		t.Fatal(err)
	}
	desc, err := remote.Head(stored)
	if err != nil || desc.Digest.String() != digest {
		t.Fatalf("stored image = %+v, %v; want %s", desc, err, digest)
	}

	// The same name and tag returns the same build and copies nothing again.
	if again := f.mustImport(t, fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref)); again.ID != b.ID {
		t.Fatalf("re-import = %s, want %s", again.ID, b.ID)
	}
	code, body := f.do(t, http.MethodGet, "/v1/sandbox-groups/"+f.group.ID+"/builds?name=py", "")
	var list []BuildEnvelope
	if err := json.Unmarshal([]byte(body), &list); code != http.StatusOK || err != nil || len(list) != 1 || list[0].Cursor != b.ID {
		t.Fatalf("list = %d %s", code, body)
	}

	// A sandbox started by name or by id runs the stored digest.
	want := fmt.Sprintf("%s/snapshots/%s/images/%s@%s", hostOf(f.sink), store.SandboxNamespace(f.ws), b.ID, digest)
	for _, sel := range []string{`"buildName":"py"`, fmt.Sprintf(`"buildId":%q`, b.ID)} {
		code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,%s}`, f.ws, f.group.ID, sel))
		var sb Sandbox
		if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
			t.Fatalf("create with %s = %d %s", sel, code, body)
		}
		if got := f.os.boxes[f.os.idOf(sb.ID)].image; got != want {
			t.Fatalf("create with %s started %q, want %q", sel, got, want)
		}
	}
	// A read shows the build, never the sandbox registry's internal address.
	code, body = f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"buildName":"py"}`, f.ws))
	if code != http.StatusCreated || strings.Contains(body, hostOf(f.sink)) || !strings.Contains(body, `"image":"`+b.ID+`"`) {
		t.Fatalf("create in the default group (this one) = %d %s, want image %s and no registry address", code, body, b.ID)
	}
	// Another group has no image of that name.
	other := f.createGroup(t, "other")
	code, body = f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildName":"py"}`, f.ws, other.ID))
	if code != http.StatusNotFound || errCode(body) != CodeBuildNotFound {
		t.Fatalf("create by name in a group without it = %d %s", code, body)
	}
}

// importEverywhere asks for the same import on REST, GraphQL and MCP as the
// caller ctx names, and returns each surface's answer.
func (f *imageFixture) importEverywhere(t *testing.T, ctx context.Context, imageName, ref string) map[string]string {
	t.Helper()
	rec := f.recordCtx(ctx, http.MethodPost, "/v1/sandbox-groups/"+f.group.ID+"/builds", fmt.Sprintf(`{"name":%q,"sourceImage":%q}`, imageName, ref))
	answers := map[string]string{"REST": rec.Body.String()}

	args := map[string]any{"sandboxGroupId": f.group.ID, "name": imageName, "sourceImage": ref}
	res := graphql.Do(graphql.Params{Schema: newGQLDriver(t, f.svc).schema, Context: ctx, VariableValues: args,
		RequestString: `mutation($sandboxGroupId: String!, $name: String!, $sourceImage: String!) {
			importSandboxImage(sandboxGroupId: $sandboxGroupId, name: $name, sourceImage: $sourceImage) { id } }`})
	out, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	answers["GraphQL"] = string(out)

	tool, err := mcpClientAs(t, f.svc, ctx).CallTool(context.Background(), &mcp.CallToolParams{Name: "import_sandbox_image", Arguments: args})
	if err != nil {
		t.Fatal(err)
	}
	answers["MCP"] = tool.Content[0].(*mcp.TextContent).Text
	return answers
}

// Importing an image takes the export class (ADR012 §7), as on Render, whose
// keys import images and whose OAuth apps have no sandbox tool. An app a person
// connected reads the class's refusal on every surface, whatever its scopes,
// and leaves no build. The person's session, their API key and the bex CLI
// import on every surface, and the app starts a sandbox from an image the
// group already has.
func TestImportingAnImageTakesTheExportClass(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Base.Workspace = fakeWorkspace{"id-a": f.ws, "key-a": f.ws, "key-orphan": f.ws}
	f.svc.Base.PlatformClients = coretest.PlatformClients{"bex-cli": true}
	f.svc.Base.KeyCreators = coretest.KeyCreators{"key-a": "id-a", "key-orphan": ""}
	ref := hostOf(f.source) + "/library/py:3.13"
	pushImage(t, ref, linuxAMD64, 256)
	token := func(client string, scopes ...string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{
			Subject: "id-a", Method: core.MethodOAuth2, Human: true, ClientID: client, CanonicalScopes: strings.Join(scopes, " "),
		})
	}
	key := func(id string) context.Context {
		return core.WithIdentity(context.Background(), core.Identity{Subject: id, ClientID: id, Method: core.MethodOAuth2})
	}
	connected := token("claude", core.ScopeRead, core.ScopeWrite, core.ScopeSensitive, core.ScopeCloudAgents)

	for _, c := range []struct {
		who, says string
		ctx       context.Context
	}{
		{"a connected app with every scope", "apps connected with OAuth cannot do this", connected},
		{"a connected app with bex.write alone", "apps connected with OAuth cannot do this", token("claude", core.ScopeWrite)},
		{"a key with no recorded creator", "no recorded creator", key("key-orphan")},
	} {
		for surface, answer := range f.importEverywhere(t, c.ctx, "refused", ref) {
			if !strings.Contains(answer, "FORBIDDEN") || !strings.Contains(answer, c.says) {
				t.Errorf("%s on %s = %s, want FORBIDDEN saying %q", c.who, surface, answer, c.says)
			}
		}
	}
	if rows, err := f.st.SandboxBuilds(context.Background(), f.ws, f.group.ID, "", nil); err != nil || len(rows) != 0 {
		t.Fatalf("refused imports left %d builds, %v", len(rows), err)
	}

	for who, ctx := range map[string]context.Context{
		"session": callerCtx(), "key": key("key-a"), "cli": token("bex-cli", core.ScopeRead, core.ScopeWrite),
	} {
		for surface, answer := range f.importEverywhere(t, ctx, who, ref) {
			if !strings.Contains(answer, `"sbb-`) {
				t.Errorf("%s on %s = %s, want a build", who, surface, answer)
			}
		}
		// The three surfaces asked for one name and digest, so one build.
		rows, err := f.st.SandboxBuilds(context.Background(), f.ws, f.group.ID, who, nil)
		if err != nil || len(rows) != 1 {
			t.Fatalf("%s left %d builds, %v; want 1", who, len(rows), err)
		}
		if done := f.waitBuild(t, rows[0].ID); done.Status != store.SandboxBuildSucceeded {
			t.Fatalf("%s's import = %+v", who, done)
		}
	}

	if rec := f.recordCtx(connected, http.MethodPost, "/v1/sandboxes",
		fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildName":"session"}`, f.ws, f.group.ID)); rec.Code != http.StatusCreated {
		t.Errorf("a connected app's sandbox from the group's image = %d %s, want 201", rec.Code, rec.Body)
	}
}

func TestImportPicksTheLinuxAMD64ImageOfAnIndex(t *testing.T) {
	f := newImageFixture(t)
	amd, armImg := mustRandom(t, linuxAMD64), mustRandom(t, v1.Platform{OS: "linux", Architecture: "arm64"})
	idx := mutate.AppendManifests(empty.Index,
		mutate.IndexAddendum{Add: armImg, Descriptor: v1.Descriptor{Platform: &v1.Platform{OS: "linux", Architecture: "arm64"}}},
		mutate.IndexAddendum{Add: amd, Descriptor: v1.Descriptor{Platform: &linuxAMD64}})
	ref := hostOf(f.source) + "/acme/tool:1"
	r, _ := name.ParseReference(ref)
	if err := remote.WriteIndex(r, idx); err != nil {
		t.Fatal(err)
	}
	idxDigest, _ := idx.Digest()
	amdDigest, _ := amd.Digest()

	b := f.mustImport(t, fmt.Sprintf(`{"name":"tool","sourceImage":%q}`, ref))
	if b.SourceDigest != idxDigest.String() {
		t.Fatalf("sourceDigest = %s, want the index's %s", b.SourceDigest, idxDigest)
	}
	if done := f.waitBuild(t, b.ID); done.Status != store.SandboxBuildSucceeded {
		t.Fatalf("index import = %+v", done)
	}
	stored, _ := f.st.SandboxBuild(context.Background(), f.ws, f.group.ID, b.ID)
	if stored.ImageDigest == nil || *stored.ImageDigest != amdDigest.String() {
		t.Fatalf("stored digest = %v, want the amd64 child's %s", stored.ImageDigest, amdDigest)
	}
}

func mustRandom(t *testing.T, p v1.Platform) v1.Image {
	t.Helper()
	img, err := random.Image(256, 1)
	if err != nil {
		t.Fatal(err)
	}
	if img, err = mutate.AppendLayers(img, bootToolsLayer(t)); err != nil {
		t.Fatal(err)
	}
	return onPlatform(t, img, p)
}

// What stays a 400 before any build exists (w22/m785 line 4): a malformed
// reference, a reference the registry cannot serve and a name Render refuses.
// An image of another platform, or one past an import's temporary storage, is
// a build that fails (TestImportFailsAsRendersConversionDoes,
// TestAnImportIsBoundByRendersTemporaryStorage).
func TestImportRefusesImagesASandboxCannotRun(t *testing.T) {
	f := newImageFixture(t)
	app := hostOf(f.source) + "/acme/app:1"
	pushImage(t, app, linuxAMD64, 256)

	for _, tc := range []struct{ body, code, mentions string }{
		{fmt.Sprintf(`{"name":"gone","sourceImage":%q}`, hostOf(f.source)+"/acme/missing:1"), CodeSandboxImageUnavailable, "could not serve"},
		{`{"name":"bad","sourceImage":"UPPER/Case::x"}`, CodeSandboxImageInvalid, "not an image reference"},
		{fmt.Sprintf(`{"name":"","sourceImage":%q}`, app), CodeSandboxImageInvalid, "name must be"},
		// Render reserves the build-id prefix (w8/m442).
		{fmt.Sprintf(`{"name":"sbb-anything","sourceImage":%q}`, app), CodeSandboxImageInvalid, "the prefix reserved for build IDs"},
	} {
		code, body := f.importImage(t, tc.body)
		if code != http.StatusBadRequest || errCode(body) != tc.code || !strings.Contains(body, tc.mentions) {
			t.Errorf("%s = %d %s, want 400 %s mentioning %q", tc.body, code, body, tc.code, tc.mentions)
		}
	}
	if rows, err := f.st.SandboxBuilds(context.Background(), f.ws, f.group.ID, "", nil); err != nil || len(rows) != 0 {
		t.Fatalf("refused imports left %d builds, %v", len(rows), err)
	}
}

// w5/m383: an import brings in only bytes bex copies. A source in the sandbox
// registry itself is refused (its blobs would be mounted across repositories
// with the importer's credential), and so is a source with a layer that
// carries download URLs (containerd would fetch it from them on the node);
// both before anything is written.
func TestImportRefusesSourcesItWouldNotCopy(t *testing.T) {
	f := newImageFixture(t)
	img, _ := pushImage(t, hostOf(f.source)+"/acme/base:1", linuxAMD64, 256)
	foreign, err := random.Layer(128, types.DockerForeignLayer)
	if err != nil {
		t.Fatal(err)
	}
	withForeign, err := mutate.Append(img, mutate.Addendum{Layer: foreign, MediaType: types.DockerForeignLayer,
		URLs: []string{"https://downloads.example/layer.tar.gz"}})
	if err != nil {
		t.Fatal(err)
	}
	foreignRef, err := name.ParseReference(hostOf(f.source) + "/acme/foreign:1")
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Write(foreignRef, withForeign); err != nil {
		t.Fatal(err)
	}
	foreignDigest, _ := foreign.Digest()

	for _, tc := range []struct{ source, mentions string }{
		{hostOf(f.sink) + "/snapshots/other-workspace/image:latest", "sandbox registry itself"},
		{strings.ToUpper(hostOf(f.sink)) + "/snapshots/other-workspace/image:latest", "sandbox registry itself"},
		{hostOf(f.source) + "/acme/foreign:1", foreignDigest.String()},
	} {
		code, body := f.importImage(t, fmt.Sprintf(`{"name":"refused","sourceImage":%q}`, tc.source))
		if code != http.StatusBadRequest || errCode(body) != CodeSandboxImageInvalid || !strings.Contains(body, tc.mentions) {
			t.Errorf("import of %s = %d %s, want 400 %s mentioning %q", tc.source, code, body, CodeSandboxImageInvalid, tc.mentions)
		}
	}
	if rows, err := f.st.SandboxBuilds(context.Background(), f.ws, f.group.ID, "", nil); err != nil || len(rows) != 0 {
		t.Fatalf("refused imports left %d builds, %v", len(rows), err)
	}
	// The ordinary image beside them still imports.
	if b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"base","sourceImage":%q}`, hostOf(f.source)+"/acme/base:1")).ID); b.Status != store.SandboxBuildSucceeded {
		t.Fatalf("the ordinary import = %+v", b)
	}
}

// w5/192: the sandbox registry (Zot with dedupe) links a blob by digest from
// any repository on a mount request, with or without a from repository
// (verified against v2.1.22), so the importer must never send one: it would
// let a manifest naming another workspace's layer digest borrow that layer.
// go-containerregistry asks to mount every layer it read from any source, so
// the copy hands it plain layers (uploadOnly) and every blob is uploaded.
func TestImportNeverAsksTheSandboxRegistryToMount(t *testing.T) {
	f := newImageFixture(t)
	mounts := f.watchSink(t, isMount)
	pushImage(t, hostOf(f.source)+"/acme/mountless:1", linuxAMD64, 512)
	b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"mountless","sourceImage":%q}`, hostOf(f.source)+"/acme/mountless:1")).ID)
	if b.Status != store.SandboxBuildSucceeded {
		t.Fatalf("import = %+v", b)
	}
	if got := mounts(); len(got) != 0 {
		t.Fatalf("the import asked the sandbox registry to mount blobs: %v", got)
	}
}

// watchSink puts a recorder in front of the sandbox registry and returns a
// read of the requests match has picked so far, each as "METHOD path?query".
func (f *imageFixture) watchSink(t *testing.T, match func(*http.Request) bool) func() []string {
	t.Helper()
	var mu sync.Mutex
	var seen []string
	sink := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if match(r) {
			mu.Lock()
			seen = append(seen, r.Method+" "+r.URL.String())
			mu.Unlock()
		}
		f.sink.Config.Handler.ServeHTTP(w, r)
	}))
	t.Cleanup(sink.Close)
	f.svc.Images.Registry.BaseURL = sink.URL
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
}

// isMount picks a request that asks the registry to mount a blob from
// another repository (w5/192).
func isMount(r *http.Request) bool { return r.URL.Query().Has("mount") }

// w5/m383: the copy writes only the image resolveSource checked. A registry
// labels a manifest by header, so the same bytes could read as an image at
// the check and as an index at the copy, which then picks another child.
func TestCopyWritesOnlyTheCheckedImage(t *testing.T) {
	f := newImageFixture(t)
	ctx := context.Background()
	img, digest := pushImage(t, hostOf(f.source)+"/acme/pinned:1", linuxAMD64, 256)
	ref, err := name.NewDigest(hostOf(f.source) + "/acme/pinned@" + digest)
	if err != nil {
		t.Fatal(err)
	}
	build := store.SandboxBuild{ID: "sbb-pinnedcopytest000000", WorkspaceID: f.ws}
	other := v1.Hash{Algorithm: "sha256", Hex: strings.Repeat("0", 64)}
	if _, _, err := f.svc.Images.copy(ctx, build, ref, other, nil); err == nil || !strings.Contains(err.Error(), "not the") {
		t.Fatalf("copy of a different image than checked = %v, want a refusal", err)
	}
	repo, err := f.svc.Images.imageRepository(build.WorkspaceID, build.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := remote.Head(repo.Tag(imageTag), remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: "bex-sandbox-importer", Password: "importer-pw"}))); err == nil {
		t.Fatal("a refused copy wrote the image anyway")
	}
	checked, _ := img.Digest()
	if _, _, err := f.svc.Images.copy(ctx, build, ref, checked, nil); err != nil {
		t.Fatalf("copy of the checked image: %v", err)
	}
}

// w5/m383: the imported bytes of every workspace together stay under the
// platform budget: an import that would pass it is a 429 before anything is
// written, while repeating an import already counted is not refused.
func TestImportStaysUnderThePlatformBudget(t *testing.T) {
	f := newImageFixture(t)
	ctx := context.Background()
	first, _ := pushImage(t, hostOf(f.source)+"/acme/first:1", linuxAMD64, 512)
	second, _ := pushImage(t, hostOf(f.source)+"/acme/second:1", linuxAMD64, 512)
	// The store's platformImportedBytesSQL, read from outside the package.
	imported := func() int64 {
		t.Helper()
		var n int64
		if err := f.st.Pool.QueryRow(ctx, `SELECT COALESCE(sum(size_bytes), 0) FROM sandbox_builds
			WHERE status <> 'failed' AND deleted_at IS NULL`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	firstSize, err := imageBytes(first)
	if err != nil {
		t.Fatal(err)
	}
	secondSize, err := imageBytes(second)
	if err != nil {
		t.Fatal(err)
	}
	// Room for the first, one byte short for the second as well; the
	// workspace's share does not bind here.
	f.svc.Images.PlatformBudgetBytes = imported() + firstSize + secondSize - 1
	f.svc.Images.WorkspaceShareBytes = firstSize + secondSize
	firstBody := fmt.Sprintf(`{"name":"first","sourceImage":%q}`, hostOf(f.source)+"/acme/first:1")
	built := f.waitBuild(t, f.mustImport(t, firstBody).ID)
	if built.Status != store.SandboxBuildSucceeded {
		t.Fatalf("the import within the budget = %+v", built)
	}
	code, body := f.importImage(t, fmt.Sprintf(`{"name":"second","sourceImage":%q}`, hostOf(f.source)+"/acme/second:1"))
	if code != http.StatusTooManyRequests || errCode(body) != CodeSandboxImportCapacity {
		t.Fatalf("an import past the platform budget = %d %s, want 429 %s", code, body, CodeSandboxImportCapacity)
	}
	if again := f.mustImport(t, firstBody); again.ID != built.ID {
		t.Fatalf("repeating a counted import = %s, want the existing build %s", again.ID, built.ID)
	}
	// A workspace past its share is refused however much room the platform
	// has, so one workspace cannot hold the whole budget.
	f.svc.Images.PlatformBudgetBytes = imported() + 100*(firstSize+secondSize)
	f.svc.Images.WorkspaceShareBytes = firstSize + secondSize - 1
	code, body = f.importImage(t, fmt.Sprintf(`{"name":"second","sourceImage":%q}`, hostOf(f.source)+"/acme/second:1"))
	if code != http.StatusTooManyRequests || errCode(body) != CodeSandboxImportCapacity || !strings.Contains(body, "share") {
		t.Fatalf("an import past the workspace's share = %d %s, want 429 %s naming the share", code, body, CodeSandboxImportCapacity)
	}
	f.svc.Images.PlatformBudgetBytes, f.svc.Images.WorkspaceShareBytes = 0, 0 // off: those bounds alone refused it
	if b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"second","sourceImage":%q}`, hostOf(f.source)+"/acme/second:1")).ID); b.Status != store.SandboxBuildSucceeded {
		t.Fatalf("the second import without the bounds = %+v", b)
	}
}

// A private source is pulled with the request's credential, which neither the
// database nor bex-api's log ever holds.
func TestPrivateImportUsesTheCredentialOnceAndKeepsNone(t *testing.T) {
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
	img := mustRandom(t, linuxAMD64)
	ref := hostOf(private) + "/acme/agent:1"
	r, _ := name.ParseReference(ref)
	if err := remote.Write(r, img, remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: "bot", Password: password}))); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prev) })

	code, body := f.importImage(t, fmt.Sprintf(`{"name":"agent","sourceImage":%q}`, ref))
	if code != http.StatusBadRequest || errCode(body) != CodeSandboxImageUnavailable {
		t.Fatalf("without a credential = %d %s, want 400 %s", code, body, CodeSandboxImageUnavailable)
	}
	b := f.mustImport(t, fmt.Sprintf(`{"name":"agent","sourceImage":%q,"registryCredential":{"username":"bot","password":%q}}`, ref, password))
	if done := f.waitBuild(t, b.ID); done.Status != store.SandboxBuildSucceeded {
		t.Fatalf("private import = %+v", done)
	}
	var row string
	if err := f.st.Pool.QueryRow(context.Background(), `SELECT row_to_json(b)::text FROM sandbox_builds b WHERE id = $1`, b.ID).Scan(&row); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row, password) || strings.Contains(logs.String(), password) {
		t.Fatalf("the credential was kept: row %s, logs %q", row, logs.String())
	}
}

func TestImageReadsAndCreateRefusals(t *testing.T) {
	f := newImageFixture(t)
	// A build id's shape whose last character carries bits past an xid's 96.
	const notXIDBuild = "sbb-aaaaaaaaaaaaaaaaaaaa"
	ctx := context.Background()
	other := f.createGroup(t, "other")
	pending, _, err := f.st.CreateSandboxBuild(ctx, store.NewSandboxBuild{
		WorkspaceID: f.ws, SandboxGroupID: f.group.ID, Name: "slow",
		SourceRepository: "docker.io", SourceImage: "library/slow", SourceReference: "1", SourceDigest: "sha256:" + strings.Repeat("a", 64),
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"get malformed id", http.MethodGet, "/v1/sandbox-groups/" + f.group.ID + "/builds/nope", "", 400, CodeSandboxImageInvalid},
		// The shape alone is not an id: Render decodes it as an xid (w6/410).
		{"get id that is no xid", http.MethodGet, "/v1/sandbox-groups/" + f.group.ID + "/builds/" + notXIDBuild, "", 400, CodeSandboxImageInvalid},
		{"delete id that is no xid", http.MethodDelete, "/v1/sandbox-groups/" + f.group.ID + "/builds/" + notXIDBuild, "", 400, CodeSandboxImageInvalid},
		{"get unknown", http.MethodGet, "/v1/sandbox-groups/" + f.group.ID + "/builds/" + ids.New(ids.SandboxBuild), "", 404, CodeBuildNotFound},
		{"get another group's build", http.MethodGet, "/v1/sandbox-groups/" + other.ID + "/builds/" + pending.ID, "", 404, CodeBuildNotFound},
		{"list unknown status", http.MethodGet, "/v1/sandbox-groups/" + f.group.ID + "/builds?status=done", "", 400, CodeInvalidBuildStatus},
		{"import into a malformed group", http.MethodPost, "/v1/sandbox-groups/nope/builds", `{"name":"x","sourceImage":"python:3.13"}`, 400, CodeInvalidSandboxGroupID},
		{"create from a pending build", http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q}`, f.ws, f.group.ID, pending.ID), 409, CodeBuildNotSucceeded},
		// Render's 404 is for a name no build has; a name whose only build is
		// still importing is its 409 (w8/314).
		{"create from a name still importing", http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildName":"slow"}`, f.ws, f.group.ID), 409, CodeBuildNotSucceeded},
		{"create from an unknown name", http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildName":"nope"}`, f.ws, f.group.ID), 404, CodeBuildNotFound},
		{"create from another group's build", http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q}`, f.ws, other.ID, pending.ID), 404, CodeBuildNotFound},
		{"create naming both", http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"buildId":%q,"buildName":"slow"}`, f.ws, pending.ID), 400, CodeSandboxImageInvalid},
	} {
		code, body := f.do(t, tc.method, tc.path, tc.body)
		if code != tc.status || errCode(body) != tc.code {
			t.Errorf("%s = %d %s, want %d %s", tc.name, code, body, tc.status, tc.code)
		}
	}
	// GraphQL and MCP judge it the same way, in the Service's sentence.
	gql := newGQLDriver(t, f.svc)
	if out := gql.run("sandboxImage", `query($g: String!, $id: String!) { sandboxImage(sandboxGroupId: $g, id: $id) { id } }`,
		map[string]any{"g": f.group.ID, "id": notXIDBuild}); out.Code != CodeSandboxImageInvalid {
		t.Errorf("GraphQL get of an id that is no xid = %+v", out)
	}
	if out := (mcpDriver{t: t, client: mcpClient(t, f.svc)}).call("get_sandbox_image", map[string]any{"sandboxGroupId": f.group.ID, "id": notXIDBuild}); out.Code != CodeSandboxImageInvalid {
		t.Errorf("MCP get of an id that is no xid = %+v", out)
	}
	if n := f.os.count("Running"); n != 0 {
		t.Fatalf("a refused create started %d sandboxes", n)
	}
	// The group's in-flight limit answers 429 and names the limit.
	f.svc.Images.MaxInFlight = 1
	ref := hostOf(f.source) + "/library/py:3.13"
	pushImage(t, ref, linuxAMD64, 256)
	code, body := f.importImage(t, fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref))
	if code != http.StatusTooManyRequests || errCode(body) != CodeSandboxBuildLimit || !strings.Contains(body, "1 images importing") {
		t.Fatalf("import past the in-flight limit = %d %s", code, body)
	}
}

// w8-routine/438: a group runs two imports at once, and a third sent with them
// is Render's 429 naming the limit with `Retry-After: 30`
// (render.com/docs/sandboxes-limits § Image import limits). Once the two
// finish, the retry is accepted.
func TestAGroupImportsTwoImagesAtOnceAndTheNextRetriesAfter30Seconds(t *testing.T) {
	f := newImageFixture(t)
	ref := hostOf(f.source) + "/library/py:3.13"
	pushImage(t, ref, linuxAMD64, 256)
	// Holding the workspace's import slot keeps every accepted import pending.
	hold, ok := f.svc.Images.tenants.acquire(context.Background(), f.ws)
	if !ok {
		t.Fatal("the workspace's import slot is taken")
	}
	var once sync.Once
	release := func() { once.Do(hold) }
	t.Cleanup(release)

	path := "/v1/sandbox-groups/" + f.group.ID + "/builds"
	importBody := func(i int) string { return fmt.Sprintf(`{"name":"py-%d","sourceImage":%q}`, i, ref) }
	recs := make([]*httptest.ResponseRecorder, 3)
	var wg sync.WaitGroup
	for i := range recs {
		wg.Go(func() { recs[i] = f.record("id-a", http.MethodPost, path, importBody(i)) })
	}
	wg.Wait()

	var accepted []Build
	refused := -1
	for i, rec := range recs {
		switch rec.Code {
		case http.StatusCreated:
			var b Build
			if err := json.Unmarshal(rec.Body.Bytes(), &b); err != nil {
				t.Fatal(err)
			}
			accepted = append(accepted, b)
		case http.StatusTooManyRequests:
			refused = i
		default:
			t.Fatalf("import %d = %d %s", i, rec.Code, rec.Body)
		}
	}
	if len(accepted) != 2 || refused < 0 {
		t.Fatalf("three imports at once: %d accepted, want 2 and one 429", len(accepted))
	}
	rec := recs[refused]
	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Errorf("the 429's Retry-After = %q, want Render's 30", got)
	}
	var envelope struct {
		ID, Code, Message string
		Params            struct {
			Limit             int `json:"limit"`
			RetryAfterSeconds int `json:"retryAfterSeconds"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
		t.Fatal(err)
	}
	if envelope.ID != "too_many_requests" || envelope.Code != CodeSandboxBuildLimit || envelope.Params.Limit != 2 ||
		envelope.Params.RetryAfterSeconds != 30 || !strings.Contains(envelope.Message, "already has 2 images importing") {
		t.Fatalf("the 429 = %s, want %s naming the limit 2", rec.Body, CodeSandboxBuildLimit)
	}

	release()
	for _, b := range accepted {
		if done := f.waitBuild(t, b.ID); done.Status != store.SandboxBuildSucceeded {
			t.Fatalf("accepted import = %+v", done)
		}
	}
	f.waitBuild(t, f.mustImport(t, importBody(refused)).ID)
}

// The default source transport refuses a private destination, so an import
// cannot reach the cluster or cloud metadata (the in-process registry here
// listens on loopback).
func TestImportRefusesAPrivateSource(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Images.SourceTransport = nil
	ref := hostOf(f.source) + "/library/py:3.13"
	pushImage(t, ref, linuxAMD64, 256)
	code, body := f.importImage(t, fmt.Sprintf(`{"name":"py","sourceImage":%q}`, ref))
	if code != http.StatusBadRequest || errCode(body) != CodeSandboxImageUnavailable {
		t.Fatalf("import from loopback = %d %s, want 400 %s", code, body, CodeSandboxImageUnavailable)
	}
}

// w8/m442: Render reserves the build-id prefix, so a name that starts with it
// is refused with a message naming the prefix; a name that merely contains it,
// or spells it in another case, is still a name.
func TestAnImageNameMayNotStartWithTheBuildIDPrefix(t *testing.T) {
	for name, refused := range map[string]bool{
		"sbb-anything":          true,
		"sbb-":                  true,
		"sbb-d4e5f6g7h8i9j0k1l": true,
		"my-sbb-image":          false,
		"sbb":                   false,
		"sbbx-image":            false,
		"SBB-image":             false,
	} {
		err := validateImageName(name)
		var coded *core.CodedError
		switch {
		case !refused && err != nil:
			t.Errorf("validateImageName(%q) = %v, want accepted", name, err)
		case refused && (!errors.As(err, &coded) || coded.Code != CodeSandboxImageInvalid || !strings.Contains(err.Error(), `"sbb-"`)):
			t.Errorf("validateImageName(%q) = %v, want %s naming the reserved prefix", name, err, CodeSandboxImageInvalid)
		}
	}
}

// pushImageWithWorkdir pushes a linux/amd64 image with boot tools and an
// explicit OCI Config.WorkingDir ("" for no WORKDIR).
func pushImageWithWorkdir(t *testing.T, ref, workdir string) string {
	t.Helper()
	img := mustRandom(t, linuxAMD64)
	cfg, err := img.ConfigFile()
	if err != nil {
		t.Fatal(err)
	}
	cfg = cfg.DeepCopy()
	cfg.Config.WorkingDir = workdir
	if img, err = mutate.ConfigFile(img, cfg); err != nil {
		t.Fatal(err)
	}
	return pushTo(t, ref, img)
}

// w3-routine/m828: withImageWorkingDir appends `_ <cleaned-workdir>` to a
// `sh -c <script>` template entrypoint without mutating the caller's slice,
// and leaves non-shell templates, nil, and empty WorkingDir untouched.
func TestWithImageWorkingDir(t *testing.T) {
	strPtr := func(s string) *string { return &s }
	base := []string{"/bin/sh", "-c", "decide_start_dir /etc/bex/start-directory \"${1:-}\"\nexec sleep infinity"}
	baseSnapshot := slices.Clone(base)

	for _, tc := range []struct {
		name  string
		entry []string
		wd    *string
		want  []string
	}{
		{"nil legacy build", base, nil, base},
		{"empty workdir", base, strPtr(""), base},
		{"workdir root", base, strPtr("/"), []string{base[0], base[1], base[2], "_", "/"}},
		{"workdir redundant slashes", base, strPtr("//"), []string{base[0], base[1], base[2], "_", "/"}},
		{"workdir dot slash", base, strPtr("/."), []string{base[0], base[1], base[2], "_", "/"}},
		{"workdir app", base, strPtr("/app/"), []string{base[0], base[1], base[2], "_", "/app"}},
		{"relative workdir", base, strPtr("app"), []string{base[0], base[1], base[2], "_", "app"}},
		{"non-shell agent entrypoint", []string{"bex-agent-driver"}, strPtr("/"), []string{"bex-agent-driver"}},
		{"already has args", append(slices.Clone(base), "_", "/old"), strPtr("/"), append(slices.Clone(base), "_", "/old")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := withImageWorkingDir(tc.entry, tc.wd)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("withImageWorkingDir = %q, want %q", got, tc.want)
			}
		})
	}
	if !slices.Equal(base, baseSnapshot) {
		t.Fatalf("base template entrypoint was mutated: %q", base)
	}
}

// w3-routine/m828: ImportImage persists cfg.Config.WorkingDir on sandbox_builds
// (without exposing it on the public Render Build response), and Create passes
// it as a positional arg to `sh -c` (preserved through Broker.Inject, with no
// env var of its own) while leaving no-WORKDIR, pre-migration nil, and snapshot
// restores unchanged.
func TestImportImagePersistsWorkingDirAndPassesItToCreate(t *testing.T) {
	f := newImageFixture(t)
	ctx := context.Background()
	now := time.Now().UTC()
	caPEM, _, _, _ := generateTestCA(t, "broker-ca", true, now.Add(-time.Hour), now.Add(24*time.Hour))
	const script = `decide_start_dir /etc/bex/start-directory "${1:-}"` + "\nexec sleep infinity"
	f.svc.Templates = map[string]Template{
		"base": {Image: "alpine:3", Entrypoint: []string{"/bin/sh", "-c", script}, CPU: "500m", Memory: "512Mi"},
	}
	f.svc.DefaultTemplate = "base"
	f.svc.Broker = &BrokerConfig{ProxyURL: "http://bex-ssh-gateway.bex-system.svc.cluster.local:8086", CACertPEM: caPEM}

	for _, tc := range []struct {
		name, workdir string
		wantArgs      []string // trailing args after entry[:3]; nil means len == 3
	}{
		{"wd-root", "/", []string{"_", "/"}},
		{"wd-slashes", "//", []string{"_", "/"}},
		{"wd-app", "/app", []string{"_", "/app"}},
		{"wd-empty", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ref := hostOf(f.source) + "/acme/" + tc.name + ":1"
			pushImageWithWorkdir(t, ref, tc.workdir)
			code, rawBody := f.importImage(t, fmt.Sprintf(`{"name":%q,"sourceImage":%q}`, tc.name, ref))
			if code != http.StatusCreated {
				t.Fatalf("import = %d %s", code, rawBody)
			}
			// Public Build schema must stay Render-identical (no workingDir field).
			if strings.Contains(rawBody, "workingDir") || strings.Contains(rawBody, "working_dir") {
				t.Fatalf("import response leaked workingDir: %s", rawBody)
			}
			var b Build
			if err := json.Unmarshal([]byte(rawBody), &b); err != nil {
				t.Fatal(err)
			}
			if done := f.waitBuild(t, b.ID); done.Status != store.SandboxBuildSucceeded {
				t.Fatalf("settled build = %+v", done)
			}
			row, err := f.st.SandboxBuild(ctx, f.ws, f.group.ID, b.ID)
			if err != nil || row.WorkingDir == nil || *row.WorkingDir != tc.workdir {
				t.Fatalf("stored WorkingDir = %v, %v; want %q", row.WorkingDir, err, tc.workdir)
			}

			// Allow-all create (exercises Broker.Inject / wrapEntrypointWithBrokerCA).
			code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q}`, f.ws, f.group.ID, b.ID))
			var sb Sandbox
			if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
				t.Fatalf("create allow-all = %d %s", code, body)
			}
			box := f.os.boxes[f.os.idOf(sb.ID)]
			wantLen := 3 + len(tc.wantArgs)
			if len(box.entrypoint) != wantLen || box.entrypoint[0] != "/bin/sh" || box.entrypoint[1] != "-c" || !slices.Equal(box.entrypoint[3:], tc.wantArgs) {
				t.Fatalf("allow-all entrypoint = %q, want len %d trailing %q", box.entrypoint, wantLen, tc.wantArgs)
			}
			if !strings.Contains(box.entrypoint[2], "BEX_SANDBOX_BROKER_CA_EOF") || !strings.Contains(box.entrypoint[2], script) {
				t.Fatalf("allow-all script missing broker CA or base script: %q", box.entrypoint[2])
			}
			for k := range box.env {
				if strings.Contains(strings.ToUpper(k), "WORKDIR") || strings.Contains(strings.ToUpper(k), "START_DIR") {
					t.Fatalf("unexpected workdir env var leaked into sandbox: %s=%q", k, box.env[k])
				}
			}

			// Deny-all create: the same arguments, and no env var but Render's TLS ones.
			code, body = f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q,"networkPolicy":{"default":"deny-all"}}`, f.ws, f.group.ID, b.ID))
			if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
				t.Fatalf("create deny-all = %d %s", code, body)
			}
			box = f.os.boxes[f.os.idOf(sb.ID)]
			if len(box.entrypoint) != wantLen || !slices.Equal(box.entrypoint[3:], tc.wantArgs) || !strings.HasSuffix(box.entrypoint[2], "\n"+script) || !maps.Equal(box.env, tlsEnv(false)) {
				t.Fatalf("deny-all entrypoint=%q env=%v, want the base script last, trailing %q and only the TLS variables", box.entrypoint, box.env, tc.wantArgs)
			}
		})
	}

	// Pre-migration build (working_dir IS NULL) whose mirrored image is in the
	// sandbox registry lazily backfills working_dir on first Create (including
	// "" for no WORKDIR so subsequent Creates never hit the registry again).
	for _, tc := range []struct {
		name, workdir string
		wantArgs      []string
	}{
		{"legacy-with-workdir", "/srv", []string{"_", "/srv"}},
		{"legacy-no-workdir", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			legacy, _, err := f.st.CreateSandboxBuild(ctx, store.NewSandboxBuild{
				WorkspaceID: f.ws, SandboxGroupID: f.group.ID, Name: tc.name,
				SourceRepository: "docker.io", SourceImage: "library/" + tc.name, SourceReference: "1",
				SourceDigest: "sha256:" + strings.Repeat(fmt.Sprintf("%x", len(tc.name)%16), 64),
			}, 0)
			if err != nil {
				t.Fatal(err)
			}
			repo, err := f.svc.Images.imageRepository(f.ws, legacy.ID)
			if err != nil {
				t.Fatal(err)
			}
			digest := pushImageWithWorkdir(t, repo.Tag(imageTag).String(), tc.workdir)
			if ok, err := f.st.StartSandboxBuild(ctx, legacy.ID); err != nil || !ok {
				t.Fatalf("start legacy = %v, %v", ok, err)
			}
			if ok, err := f.st.SucceedSandboxBuild(ctx, legacy.ID, digest, 128); err != nil || !ok {
				t.Fatalf("succeed legacy = %v, %v", ok, err)
			}
			code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q,"networkPolicy":{"default":"deny-all"}}`, f.ws, f.group.ID, legacy.ID))
			var sb Sandbox
			if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
				t.Fatalf("create legacy = %d %s", code, body)
			}
			got := f.os.boxes[f.os.idOf(sb.ID)].entrypoint
			if len(got) != 3+len(tc.wantArgs) || !slices.Equal(got[3:], tc.wantArgs) {
				t.Fatalf("legacy build entrypoint = %q, want trailing %q", got, tc.wantArgs)
			}
			row, err := f.st.SandboxBuild(ctx, f.ws, f.group.ID, legacy.ID)
			if err != nil || row.WorkingDir == nil || *row.WorkingDir != tc.workdir {
				t.Fatalf("backfilled WorkingDir = %v, %v; want %q", row.WorkingDir, err, tc.workdir)
			}
		})
	}

	// Pre-migration build whose image cannot be read while the registry is down
	// still creates cleanly with entrypoint unchanged (best-effort backfill).
	// One the registry says it does not hold is failed (images_lost_test.go).
	legacyMissing, _, err := f.st.CreateSandboxBuild(ctx, store.NewSandboxBuild{
		WorkspaceID: f.ws, SandboxGroupID: f.group.ID, Name: "legacy",
		SourceRepository: "docker.io", SourceImage: "library/legacy", SourceReference: "1",
		SourceDigest: "sha256:" + strings.Repeat("1", 64),
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := f.st.StartSandboxBuild(ctx, legacyMissing.ID); err != nil || !ok {
		t.Fatalf("start legacy = %v, %v", ok, err)
	}
	if ok, err := f.st.SucceedSandboxBuild(ctx, legacyMissing.ID, "sha256:"+strings.Repeat("2", 64), 128); err != nil || !ok {
		t.Fatalf("succeed legacy = %v, %v", ok, err)
	}
	f.svc.Images.Registry.BaseURL = "http://127.0.0.1:1" // nothing listens
	code, body := f.do(t, http.MethodPost, "/v1/sandboxes", fmt.Sprintf(`{"ownerId":%q,"sandboxGroupId":%q,"buildId":%q,"networkPolicy":{"default":"deny-all"}}`, f.ws, f.group.ID, legacyMissing.ID))
	var sb Sandbox
	if err := json.Unmarshal([]byte(body), &sb); code != http.StatusCreated || err != nil {
		t.Fatalf("create legacy = %d %s", code, body)
	}
	if got := f.os.boxes[f.os.idOf(sb.ID)].entrypoint; len(got) != 3 {
		t.Fatalf("legacy build entrypoint = %q, want 3 args unchanged", got)
	}
}

// w33/m1062: when FailStaleSandboxBuilds marks an interrupted import failed,
// the sweeper attempts best-effort registry cleanup so a tag written before a
// replica crash is not orphaned.
func TestSweepStaleImagesDeletesInterruptedRegistryTags(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: f.sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
	ctx := context.Background()

	stale, _, err := f.st.CreateSandboxBuild(ctx, store.NewSandboxBuild{
		WorkspaceID: f.ws, SandboxGroupID: f.group.ID, Name: "stalled",
		SourceRepository: "docker.io", SourceImage: "acme/stalled", SourceReference: "1",
		SourceDigest: "sha256:" + strings.Repeat("a", 64),
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ok, err := f.st.StartSandboxBuild(ctx, stale.ID); err != nil || !ok {
		t.Fatalf("start stalled = %v, %v", ok, err)
	}
	repo, err := f.svc.Images.imageRepository(f.ws, stale.ID)
	if err != nil {
		t.Fatal(err)
	}
	stored := repo.Tag(imageTag)
	pushTo(t, stored.String(), imageOf(t, bootToolsLayer(t)))
	if _, err := remote.Head(stored); err != nil {
		t.Fatalf("stalled image tag not stored: %v", err)
	}

	if err := f.svc.sweepStaleImages(ctx, -time.Minute); err != nil {
		t.Fatalf("sweepStaleImages = %v", err)
	}
	row, err := f.st.SandboxBuild(ctx, f.ws, f.group.ID, stale.ID)
	if err != nil || row.Status != store.SandboxBuildFailed || deref(row.FailureCode) != buildFailedInternal {
		t.Fatalf("swept build = %+v, %v; want failed internal_error", row, err)
	}
	if _, err := remote.Head(stored); err == nil {
		t.Error("sweepStaleImages left interrupted build's tag in registry")
	}
}
