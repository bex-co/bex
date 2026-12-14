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
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"github.com/google/go-containerregistry/pkg/v1/static"
	"github.com/google/go-containerregistry/pkg/v1/types"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// w5/214: Render bounds an image import by 40 GB of temporary storage and
// publishes no limit on an image's compressed size
// (render.com/docs/sandboxes-limits § Image import limits, read 2026-12-10).
// bex counts the bytes an import's layers unpack to, whiteouts applied, and
// fails the build past 40 GB; an image larger than that compressed fails
// before anything is copied, since an import needs at least its image's size.

// sized is a regular file of n zero bytes.
func sized(name string, n int) tarEntry { return tarEntry{name: name, kind: tar.TypeReg, size: n} }

// bootToolBytes is what bootToolsLayer's six tools unpack to.
const bootToolBytes = 6 * len("#!/tool\n")

func TestReadFilesCountsTheBytesAnImportUnpacks(t *testing.T) {
	const limit = 1000
	boot := []tarEntry{file("bin/sh"), file("bin/cat"), file("bin/mkdir"), file("bin/mount"), file("bin/umount"), file("sbin/pivot_root")}
	with := func(more ...tarEntry) []tarEntry { return append(append([]tarEntry{}, boot...), more...) }
	for _, tc := range []struct {
		name   string
		layers [][]tarEntry
		over   bool
	}{
		{name: "exactly the limit", layers: [][]tarEntry{with(sized("data", limit-bootToolBytes))}},
		{name: "one byte past it", layers: [][]tarEntry{with(sized("data", limit-bootToolBytes+1))}, over: true},
		{name: "past it across files and layers", layers: [][]tarEntry{with(sized("a", 500)), {sized("b", 500)}}, over: true},
		// Whiteouts applied: what the image's filesystem holds, not what its
		// layers carry.
		{name: "a file a later layer replaces counts once", layers: [][]tarEntry{with(sized("data", 900)), {sized("data", 900)}}},
		{name: "a file a later layer deletes counts nothing", layers: [][]tarEntry{with(sized("data", 5000)), {whiteout("data")}}},
		{name: "a directory a later layer makes opaque", layers: [][]tarEntry{with(sized("opt/big", 5000)), {opaque("opt")}}},
		{name: "a hardlink counts nothing of its own", layers: [][]tarEntry{with(sized("data", 900), hardlink("data2", "data"))}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var layers []v1.Layer
			for _, entries := range tc.layers {
				layers = append(layers, tarLayer(t, entries...))
			}
			_, err := readFiles(context.Background(), imageOf(t, layers...), defaultInspectLimits(limit))
			var refused *buildFailure
			switch {
			case !tc.over && err != nil:
				t.Fatalf("readFiles = %v, want the files", err)
			case tc.over && (!errors.As(err, &refused) || refused.code != buildFailedInternal):
				t.Fatalf("readFiles = %v, want a build failure %s", err, buildFailedInternal)
			case tc.over && !strings.Contains(refused.reason, "temporary storage"):
				t.Fatalf("failureReason %q does not name the temporary storage limit", refused.reason)
			}
		})
	}
}

// pushDeclared writes a linux/amd64 image whose one layer the manifest
// declares at layerBytes compressed, at ref on the source registry. The layer
// is not there: the import resolves an image from its manifest and config
// alone, and nothing reads the layer before its copy.
func pushDeclared(t *testing.T, ref string, layerBytes int64) {
	t.Helper()
	r, err := name.ParseReference(ref)
	if err != nil {
		t.Fatal(err)
	}
	config, err := json.Marshal(v1.ConfigFile{OS: "linux", Architecture: "amd64", RootFS: v1.RootFS{Type: "layers"}})
	if err != nil {
		t.Fatal(err)
	}
	cfg := static.NewLayer(config, types.OCIConfigJSON)
	if err := remote.WriteLayer(r.Context(), cfg); err != nil {
		t.Fatal(err)
	}
	cfgDigest, _ := cfg.Digest()
	absent := sha256.Sum256([]byte(ref))
	manifest, err := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": types.OCIManifestSchema1,
		"config": map[string]any{"mediaType": types.OCIConfigJSON, "digest": cfgDigest.String(), "size": len(config)},
		"layers": []any{map[string]any{"mediaType": types.OCILayer, "digest": "sha256:" + hex.EncodeToString(absent[:]), "size": layerBytes}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := remote.Put(r, rawImage{manifest, types.OCIManifestSchema1}); err != nil {
		t.Fatal(err)
	}
}

func TestAnImportIsBoundByRendersTemporaryStorage(t *testing.T) {
	f := newImageFixture(t)
	f.svc.Images.Reaper = &RegistryReaper{RegistryConfig: RegistryConfig{BaseURL: f.sink.URL, Prefix: DefaultSnapshotRepoPrefix}}
	// Each case imports on three surfaces at once, past Render's two in flight.
	f.svc.Images.MaxInFlight = 3
	src := hostOf(f.source)
	const fields = `id status failureCode failureReason`
	result := func(t *testing.T, out outcome) map[string]any {
		t.Helper()
		m, ok := out.Raw["result"].(map[string]any)
		if out.Code != "" || !ok {
			t.Fatalf("answer = %+v, want a build", out)
		}
		return m
	}
	inSink := func(t *testing.T, buildID string) bool {
		t.Helper()
		repo, err := f.svc.Images.imageRepository(f.ws, buildID)
		if err != nil {
			t.Fatal(err)
		}
		_, err = remote.Head(repo.Tag(imageTag), remote.WithAuth(authn.FromConfig(authn.AuthConfig{Username: "bex-sandbox-importer", Password: "importer-pw"})))
		return err == nil
	}
	// failsEverywhere imports ref on REST, GraphQL and MCP: each answers
	// pending, and every surface then reads each build failed internal_error
	// with a reason naming the temporary storage and mentioning why, and
	// nothing of it stays in the sandbox registry.
	failsEverywhere := func(t *testing.T, ref, why string) {
		t.Helper()
		gql := newGQLDriver(t, f.svc)
		mcpd := mcpDriver{t: t, client: mcpClient(t, f.svc)}
		rest := restDriver{t: t, f: f.groupFixture}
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
			b := result(t, imp())
			if b["status"] != store.SandboxBuildPending || b["failureCode"] != nil {
				t.Errorf("%s import = %v, want pending with no failureCode", surface, b)
			}
			built = append(built, b["id"].(string))
		}
		for _, id := range built {
			done := f.waitBuild(t, id)
			if done.Status != store.SandboxBuildFailed || deref(done.FailureCode) != buildFailedInternal || done.FailureReason == nil {
				t.Fatalf("build %s = %+v (code %v, reason %v), want failed %s", id, done, deref(done.FailureCode), deref(done.FailureReason), buildFailedInternal)
			}
			t.Logf("failureReason: %s", *done.FailureReason)
			for _, m := range []string{"temporary storage", why} {
				if !strings.Contains(*done.FailureReason, m) {
					t.Errorf("failureReason %q does not mention %q", *done.FailureReason, m)
				}
			}
			for surface, read := range map[string]map[string]any{
				"REST":    result(t, rest.call(http.MethodGet, "/v1/sandbox-groups/"+f.group.ID+"/builds/"+id, "")),
				"GraphQL": result(t, gql.run("sandboxImage", `query($g: String!, $id: String!) { sandboxImage(sandboxGroupId: $g, id: $id) { `+fields+` } }`, map[string]any{"g": f.group.ID, "id": id})),
				"MCP":     result(t, mcpd.call("get_sandbox_image", map[string]any{"sandboxGroupId": f.group.ID, "id": id})),
			} {
				if read["status"] != store.SandboxBuildFailed || read["failureCode"] != buildFailedInternal || read["failureReason"] != *done.FailureReason {
					t.Errorf("%s read of %s = %v, want failed %s %q", surface, id, read, buildFailedInternal, *done.FailureReason)
				}
			}
			if inSink(t, id) {
				t.Errorf("the failed build %s's image is still in the sandbox registry", id)
			}
		}
	}

	t.Run("an image above 10 GB compressed is not refused for its size", func(t *testing.T) {
		ref := src + "/acme/twelve:1"
		pushDeclared(t, ref, 12*store.BytesPerDecimalGB)
		resolved, err := f.svc.Images.resolveSource(context.Background(), ref, nil)
		if err != nil || resolved.failed != nil || resolved.size <= 12*store.BytesPerDecimalGB {
			t.Fatalf("resolve = %+v, %v; want an image to copy, of its declared size", resolved, err)
		}
		b := f.mustImport(t, fmt.Sprintf(`{"name":"twelve","sourceImage":%q}`, ref))
		// Its copy fails only for want of the layer the manifest declares,
		// which this registry does not hold.
		if done := f.waitBuild(t, b.ID); strings.Contains(deref(done.FailureReason), "temporary storage") {
			t.Fatalf("a 12 GB image = %+v, failed for its size", done)
		}
	})

	t.Run("an image above 40 GB compressed fails before it is copied", func(t *testing.T) {
		ref := src + "/acme/huge:1"
		pushDeclared(t, ref, 41*store.BytesPerDecimalGB)
		failsEverywhere(t, ref, "41.0 GB compressed")
	})

	// The rest bound the import at 64 KiB, so a file of 1 MiB of zeros
	// unpacks past it while its layer is a few KiB compressed.
	f.svc.Images.ImportStorageBytes = 64 << 10
	t.Run("an image whose layers unpack past it fails", func(t *testing.T) {
		ref := src + "/acme/unpacks:1"
		pushTo(t, ref, imageOf(t, bootToolsLayer(t), tarLayer(t, sized("var/data", 1<<20))))
		failsEverywhere(t, ref, "unpack to more than that")
	})
	t.Run("what a later layer deletes is not counted", func(t *testing.T) {
		ref := src + "/acme/deletes:1"
		pushTo(t, ref, imageOf(t, bootToolsLayer(t), tarLayer(t, sized("var/data", 1<<20)), tarLayer(t, whiteout("var/data"))))
		b := f.waitBuild(t, f.mustImport(t, fmt.Sprintf(`{"name":"deletes","sourceImage":%q}`, ref)).ID)
		if b.Status != store.SandboxBuildSucceeded || !inSink(t, b.ID) {
			t.Fatalf("an image whose big file a later layer deletes = %+v (reason %s), want succeeded", b, deref(b.FailureReason))
		}
	})
}
