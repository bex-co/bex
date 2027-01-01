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

package build

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

func TestNativeBaseAnnotationsFormatAndValidation(t *testing.T) {
	baseDigest := "sha256:" + strings.Repeat("a", 64)
	primaryDigest := "sha256:" + strings.Repeat("b", 64)
	donorDigest := "sha256:" + strings.Repeat("c", 64)
	anns := NativeBaseAnnotations(
		"node", "24", "24.22.3", false,
		"ghcr.io/bex-co/bex-cnb-run@"+baseDigest,
		"node:24-bookworm@"+primaryDigest,
		"ghcr.io/bex-co/bex-cnb-run@"+donorDigest,
	)
	if got := anns[OCIBaseNameAnnotation]; got != "ghcr.io/bex-co/bex-cnb-run" {
		t.Fatalf("base name = %q", got)
	}
	if got := anns[OCIBaseDigestAnnotation]; got != baseDigest {
		t.Fatalf("base digest = %q", got)
	}
	if got := anns[NativePrimaryAnnotation]; got != "node:24-bookworm@"+primaryDigest {
		t.Fatalf("primary = %q", got)
	}
	if got := anns[NativePrimaryArtifactAnnotation]; got != "ghcr.io/bex-co/bex-cnb-run@"+donorDigest {
		t.Fatalf("primary artifact = %q", got)
	}
	if _, hasExact := anns[NativeExactAnnotation]; hasExact {
		t.Fatalf("non-exact build should omit %s", NativeExactAnnotation)
	}
	formatted, err := FormatNativeBaseAnnotations(anns)
	if err != nil {
		t.Fatalf("FormatNativeBaseAnnotations: %v", err)
	}
	if !strings.Contains(formatted, OCIBaseNameAnnotation+"=ghcr.io/bex-co/bex-cnb-run\n") ||
		!strings.Contains(formatted, OCIBaseDigestAnnotation+"="+baseDigest+"\n") {
		t.Fatalf("formatted annotations missing OCI base keys:\n%s", formatted)
	}
	if _, err := FormatNativeBaseAnnotations(map[string]string{"bad,key": "val"}); err == nil {
		t.Fatalf("expected comma in annotation key to be rejected")
	}
	if _, err := FormatNativeBaseAnnotations(map[string]string{OCIBaseNameAnnotation: "foo,bar"}); err == nil {
		t.Fatalf("expected comma in annotation value to be rejected")
	}
}

func TestNativePreparerRecordsBaseMetadata(t *testing.T) {
	o := Options{
		Builder:      BuilderNative,
		Runtime:      "node",
		BuildCommand: "npm ci",
		StartCommand: "npm start",
		Name:         "app",
		Registry:     "zot.local:5000",
		Revision:     "gen-1",
	}
	prep := nativeBuildPreparer(o)
	foundEnv := ""
	for _, e := range prep.Env {
		if e.Name == "BEX_NATIVE_BASE_ANNOTATIONS" {
			foundEnv = e.Value
		}
	}
	if !strings.Contains(foundEnv, OCIBaseNameAnnotation+"=node:24-bookworm") ||
		!strings.Contains(foundEnv, NativeRuntimeAnnotation+"=node") {
		t.Fatalf("preparer missing default native base annotations: %q", foundEnv)
	}
	if !strings.Contains(prep.Args[0], NativeBaseAnnotationsFile) {
		t.Fatalf("preparer script does not write %s", NativeBaseAnnotationsFile)
	}
}

func TestResolveNativeBuildExactWritesBaseAnnotationsAndBoundary(t *testing.T) {
	for _, tc := range []struct {
		name       string
		withCommon bool
	}{
		{name: "common-base", withCommon: true},
		{name: "direct-from", withCommon: false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if !tc.withCommon {
				orig := nativeCommonBase
				nativeCommonBase = ""
				t.Cleanup(func() { nativeCommonBase = orig })
			}
			dir := t.TempDir()
			srcDir := filepath.Join(dir, "src")
			if err := os.MkdirAll(srcDir, 0o755); err != nil {
				t.Fatal(err)
			}
			dockerfilePath := filepath.Join(dir, "Dockerfile")
			bundlePath := filepath.Join(dir, "render-env")
			o := Options{
				Builder:             BuilderNative,
				Runtime:             "node",
				BuildCommand:        "npm ci",
				StartCommand:        "npm start",
				NativeResolverImage: "bex:test",
			}
			if err := os.WriteFile(dockerfilePath, []byte(nativeDockerfile(o)), 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(bundlePath, nil, 0o600); err != nil {
				t.Fatal(err)
			}
			line24, ok := nativeToolchains["node"].find("24")
			if !ok {
				t.Fatal("missing node 24 line")
			}
			exact := &stubExactResolver{
				envByImage: map[string][]string{
					line24.image: {"NODE_VERSION=" + line24.version, "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"},
				},
			}
			if _, err := ResolveNativeBuildExact(context.Background(), exact, time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), "node", bundlePath, dockerfilePath, srcDir, ""); err != nil {
				t.Fatalf("ResolveNativeBuildExact: %v", err)
			}

			dfBytes, err := os.ReadFile(dockerfilePath)
			if err != nil {
				t.Fatal(err)
			}
			df := string(dfBytes)
			expectedFrom := line24.image
			if tc.withCommon {
				expectedFrom = nativeCommonBase
			}
			if !strings.Contains(df, "\nFROM "+expectedFrom+"\n") {
				t.Fatalf("expected final FROM %s:\n%s", expectedFrom, df)
			}

			annBytes, err := os.ReadFile(filepath.Join(dir, nativeBaseAnnotationsName))
			if err != nil {
				t.Fatalf("read base annotations: %v", err)
			}
			annMap := map[string]string{}
			for line := range strings.SplitSeq(strings.TrimSpace(string(annBytes)), "\n") {
				k, v, ok := strings.Cut(line, "=")
				if !ok {
					t.Fatalf("malformed annotation line %q", line)
				}
				annMap[k] = v
			}
			wantBaseName, wantBaseDigest, _ := splitPinnedImage(expectedFrom)
			if annMap[OCIBaseNameAnnotation] != wantBaseName || annMap[OCIBaseDigestAnnotation] != wantBaseDigest {
				t.Fatalf("unexpected OCI base annotations: got %q@%q, want %q@%q",
					annMap[OCIBaseNameAnnotation], annMap[OCIBaseDigestAnnotation], wantBaseName, wantBaseDigest)
			}
			if annMap[NativeRuntimeAnnotation] != "node" || annMap[NativeLineAnnotation] != "24" {
				t.Fatalf("unexpected runtime/line annotations: %#v", annMap)
			}
			if tc.withCommon && annMap[NativePrimaryAnnotation] != line24.image {
				t.Fatalf("common-base build must record primary %s, got %q", line24.image, annMap[NativePrimaryAnnotation])
			}
			if !tc.withCommon && annMap[NativePrimaryAnnotation] != "" {
				t.Fatalf("direct-FROM build should not record separate primary: %q", annMap[NativePrimaryAnnotation])
			}
		})
	}
}

func TestNativeBaseAnnotationsStampShellRewritesOutputArg(t *testing.T) {
	dir := t.TempDir()
	annFile := filepath.Join(dir, "base-annotations")
	baseDigest := "sha256:" + strings.Repeat("d", 64)
	content, err := FormatNativeBaseAnnotations(map[string]string{
		OCIBaseNameAnnotation:   "node:24-bookworm",
		OCIBaseDigestAnnotation: baseDigest,
		NativeRuntimeAnnotation: "node",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(annFile, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	script := strings.ReplaceAll(nativeBaseAnnotationsStamp, NativeBaseAnnotationsFile, annFile) +
		`for a in "$@"; do printf '<%s>\n' "$a"; done`
	cmd := exec.Command("sh", "-eu", "-c", script, "bex-test",
		"build",
		"--frontend", "dockerfile.v0",
		"--output", imageOutput,
		"--opt", "label:msg=hello world",
	)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("sh failed: %v\n%s", err, out)
	}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	want := []string{
		"<build>",
		"<--frontend>",
		"<dockerfile.v0>",
		"<--output>",
		"<" + imageOutput +
			",annotation-manifest." + NativeRuntimeAnnotation + "=node" +
			",annotation-manifest." + OCIBaseDigestAnnotation + "=" + baseDigest +
			",annotation-manifest." + OCIBaseNameAnnotation + "=node:24-bookworm>",
		"<--opt>",
		"<label:msg=hello world>",
	}
	if !slices.Equal(lines, want) {
		t.Fatalf("rewritten args mismatch:\ngot:  %q\nwant: %q", lines, want)
	}
}

func TestIdentifyNativeBaseAnnotationsLegacyAndDockerNegative(t *testing.T) {
	commonDigest := "sha256:" + strings.Repeat("1", 64)
	node24, ok := nativeToolchains["node"].find("24")
	if !ok {
		t.Fatal("missing node 24")
	}
	nodeName, nodeDigest, _ := splitPinnedImage(node24.image)
	commonName, actualCommonDigest, _ := splitPinnedImage(nativeCommonBase)

	baseLayers := []registry.LayerDescriptor{
		{MediaType: "application/vnd.oci.image.layer.v1.tar+gzip", Digest: "sha256:" + strings.Repeat("a", 64), Size: 100},
		{MediaType: "application/vnd.oci.image.layer.v1.tar+gzip", Digest: "sha256:" + strings.Repeat("b", 64), Size: 200},
	}
	baseDiffIDs := []string{
		"sha256:" + strings.Repeat("1", 64),
		"sha256:" + strings.Repeat("2", 64),
	}
	appLayer := registry.LayerDescriptor{
		MediaType: "application/vnd.oci.image.layer.v1.tar+zstd",
		Digest:    "sha256:" + strings.Repeat("f", 64),
		Size:      50,
	}

	t.Run("annotated common-base image", func(t *testing.T) {
		primaryLayer := registry.LayerDescriptor{
			MediaType: "application/vnd.oci.image.layer.v1.tar+zstd",
			Digest:    "sha256:" + strings.Repeat("c", 64),
			Size:      300,
		}
		target := registry.ImageDetail{
			Annotations: NativeBaseAnnotations("node", "24", "24.22.3", false, commonName+"@"+commonDigest, node24.image, node24.image),
			Layers:      []registry.LayerDescriptor{baseLayers[0], baseLayers[1], primaryLayer, appLayer},
			DiffIDs:     []string{baseDiffIDs[0], baseDiffIDs[1], "sha256:" + strings.Repeat("3", 64), "sha256:" + strings.Repeat("4", 64)},
			History: []registry.HistoryEntry{
				{CreatedBy: "ADD rootfs.tar.xz /"},
				{CreatedBy: "RUN apt-get install"},
				{CreatedBy: "COPY --link --from=" + node24.image + " /usr/lib/os-release /opt/bex-primary-os-release", EmptyLayer: true},
				{CreatedBy: "COPY --link --from=" + node24.image + " /usr/local/ /usr/local/"},
				{CreatedBy: "WORKDIR /opt/render/project/src", EmptyLayer: true},
				{CreatedBy: "COPY . ."},
			},
		}
		id, found := IdentifyNativeBase(target, nil)
		if !found {
			t.Fatal("expected annotated image to be identified")
		}
		if id.IdentifiedBy != "annotation" || !id.CommonBase || id.Runtime != "node" || id.Line != "24" {
			t.Fatalf("unexpected identity: %+v", id)
		}
		if id.BaseLayerCount != 2 || id.PrimaryLayerIdx != 2 || id.AppLayerStart != 3 {
			t.Fatalf("unexpected boundaries: base=%d primary=%d app=%d", id.BaseLayerCount, id.PrimaryLayerIdx, id.AppLayerStart)
		}
	})

	t.Run("legacy unannotated native image matches bottom DiffIDs", func(t *testing.T) {
		knownBase := registry.ImageDetail{
			Digest:  actualCommonDigest,
			Layers:  baseLayers,
			DiffIDs: baseDiffIDs,
			History: []registry.HistoryEntry{
				{CreatedBy: "ADD rootfs.tar.xz /"},
				{CreatedBy: "RUN apt-get install"},
				{CreatedBy: "ENV PATH=/usr/local/bin:/usr/bin", EmptyLayer: true},
			},
		}
		// Simulate BuildKit recompressing base layers to zstd while keeping identical DiffIDs.
		recompressedBase := []registry.LayerDescriptor{
			{MediaType: "application/vnd.oci.image.layer.v1.tar+zstd", Digest: "sha256:" + strings.Repeat("9", 64), Size: 90},
			{MediaType: "application/vnd.oci.image.layer.v1.tar+zstd", Digest: "sha256:" + strings.Repeat("8", 64), Size: 180},
		}
		primaryLayer := registry.LayerDescriptor{
			MediaType: "application/vnd.oci.image.layer.v1.tar+zstd",
			Digest:    "sha256:" + strings.Repeat("c", 64),
			Size:      300,
		}
		target := registry.ImageDetail{
			Layers:  []registry.LayerDescriptor{recompressedBase[0], recompressedBase[1], primaryLayer, appLayer},
			DiffIDs: []string{baseDiffIDs[0], baseDiffIDs[1], "sha256:" + strings.Repeat("3", 64), "sha256:" + strings.Repeat("4", 64)},
			Env:     []string{"NODE_VERSION=24.22.3"},
			History: []registry.HistoryEntry{
				{CreatedBy: "ADD rootfs.tar.xz /"},
				{CreatedBy: "RUN apt-get install"},
				{CreatedBy: "ENV PATH=/usr/local/bin:/usr/bin", EmptyLayer: true},
				{CreatedBy: "COPY --link --from=" + node24.image + " /usr/local/ /usr/local/"},
				{CreatedBy: "COPY . ."},
				{CreatedBy: "COPY /opt/bex/load-env", EmptyLayer: true},
			},
		}
		id, found := IdentifyNativeBase(target, map[string]registry.ImageDetail{nativeCommonBase: knownBase})
		if !found {
			t.Fatal("expected legacy native build to be identified by bottom layers")
		}
		if id.IdentifiedBy != "layer-match" || !id.CommonBase || id.BaseLayerCount != 2 || id.BaseHistoryLen != 3 {
			t.Fatalf("unexpected legacy identity: %+v", id)
		}
		if id.Primary != node24.image || id.PrimaryLayerIdx != 2 || id.AppLayerStart != 3 || id.Runtime != "node" || id.Line != "24" {
			t.Fatalf("unexpected legacy common-base details: %+v", id)
		}
	})

	t.Run("customer Dockerfile image built FROM node:24-bookworm reports none", func(t *testing.T) {
		nodeBaseDetail := registry.ImageDetail{
			Digest:  nodeDigest,
			Layers:  baseLayers,
			DiffIDs: baseDiffIDs,
			History: []registry.HistoryEntry{
				{CreatedBy: "ADD rootfs.tar.xz /"},
				{CreatedBy: "RUN install node"},
			},
		}
		dockerImage := registry.ImageDetail{
			Layers:  []registry.LayerDescriptor{baseLayers[0], baseLayers[1], appLayer},
			DiffIDs: []string{baseDiffIDs[0], baseDiffIDs[1], "sha256:" + strings.Repeat("e", 64)},
			Env:     []string{"NODE_VERSION=24.22.3"},
			History: []registry.HistoryEntry{
				{CreatedBy: "ADD rootfs.tar.xz /"},
				{CreatedBy: "RUN install node"},
				{CreatedBy: "COPY . /app"},
			},
		}
		if id, found := IdentifyNativeBase(dockerImage, map[string]registry.ImageDetail{
			nodeName + "@" + nodeDigest: nodeBaseDetail,
		}); found {
			t.Fatalf("customer Dockerfile image must report none, got %+v", id)
		}
	})

	t.Run("unknown base on native build reports none", func(t *testing.T) {
		unknownNative := registry.ImageDetail{
			Layers:  []registry.LayerDescriptor{appLayer},
			DiffIDs: []string{"sha256:" + strings.Repeat("e", 64)},
			History: []registry.HistoryEntry{
				{CreatedBy: "COPY /opt/bex/load-env"},
			},
		}
		if id, found := IdentifyNativeBase(unknownNative, map[string]registry.ImageDetail{
			nativeCommonBase: {Layers: baseLayers, DiffIDs: baseDiffIDs},
		}); found {
			t.Fatalf("unknown base must report none, got %+v", id)
		}
	})
}

type stubExactResolver struct {
	envByImage map[string][]string
}

func (s *stubExactResolver) ResolveTag(_ context.Context, _, _ string) (string, bool, error) {
	return "", false, nil
}

func (s *stubExactResolver) ListTags(_ context.Context, _, _ string) ([]string, error) {
	return nil, nil
}

func (s *stubExactResolver) FindTag(_ context.Context, _, _ string, _ *regexp.Regexp) (string, error) {
	return "", nil
}

func (s *stubExactResolver) ImageMetadata(_ context.Context, image string) ([]string, []string, error) {
	if env, ok := s.envByImage[image]; ok {
		return env, nil, nil
	}
	return nil, nil, nil
}

func (s *stubExactResolver) NodeSourceDigest(_ context.Context, _ string) (string, error) {
	return "", nil
}
