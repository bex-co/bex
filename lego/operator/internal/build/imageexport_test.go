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
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// renderImageExport is the image's export step as all four timestamped Render
// Dockerfile build logs name it (w22/122).
const renderImageExport = "exporting to docker image format"

// outputAttrs splits an --output value into its attributes.
func outputAttrs(output string) map[string]string {
	attrs := map[string]string{}
	for kv := range strings.SplitSeq(output, ",") {
		k, v, _ := strings.Cut(kv, "=")
		attrs[k] = v
	}
	return attrs
}

// w22/122: a Dockerfile build's log is BuildKit's transcript, and BuildKit
// names the image's export step after the exporter's type, `exporting to
// <type> image format` (v0.30.0 exporter/oci/export.go). Render's reads
// `docker`, so the image's export is BuildKit's docker variant, with the OCI
// media types the oci variant wrote, into the archive the push reads as an
// OCI archive. The native display finds the same step by name.
func TestTheImagesExportStepReadsAsRenders(t *testing.T) {
	for name, o := range map[string]Options{"dockerfile": opts(), "cached dockerfile": cacheOpts(), "native": nativeOptions()} {
		t.Run(name, func(t *testing.T) {
			spec := BuildJob(o, o.ImageRef()).Spec.Template.Spec
			bk := cachePhaseIn(&spec, "buildkit")
			if bk == nil {
				t.Fatal("buildkit phase missing")
			}
			at := slices.Index(bk.Args, "--output")
			if at < 0 || at+1 >= len(bk.Args) {
				t.Fatalf("no --output: %q", bk.Args)
			}
			attrs := outputAttrs(bk.Args[at+1])
			if step := "exporting to " + attrs["type"] + " image format"; step != renderImageExport {
				t.Errorf("BuildKit names the image's export %q, Render's log %q", step, renderImageExport)
			}
			if attrs["oci-mediatypes"] != "true" {
				t.Errorf("--output %q does not keep the OCI media types the push carried", bk.Args[at+1])
			}
			if attrs["dest"] != outputMount+"/image.tar" {
				t.Errorf("--output %q is not the archive the push reads", bk.Args[at+1])
			}
			push := cachePhaseIn(&spec, "push")
			if push == nil || !slices.Contains(push.Args, "oci-archive:"+outputMount+"/image.tar") {
				t.Errorf("the push does not read the archive as an OCI archive: %v", push)
			}
		})
	}
	if buildkitImageExport != renderImageExport {
		t.Errorf("the native display looks for %q, BuildKit prints %q", buildkitImageExport, renderImageExport)
	}
}

// archiveFiles reads every regular file of an image archive.
func archiveFiles(t *testing.T, archive string) map[string][]byte {
	t.Helper()
	f, err := os.Open(archive)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	files := map[string][]byte{}
	tr := tar.NewReader(f)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return files
		}
		if err != nil {
			t.Fatal(err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if files[hdr.Name], err = io.ReadAll(tr); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// archiveManifest is the first image manifest an archive's OCI index names.
func archiveManifest(t *testing.T, files map[string][]byte) []byte {
	t.Helper()
	var index struct{ Manifests []struct{ Digest string } }
	if err := json.Unmarshal(files["index.json"], &index); err != nil || len(index.Manifests) == 0 {
		t.Fatalf("index.json names no manifest (%v): %s", err, files["index.json"])
	}
	return archiveBlob(t, files, index.Manifests[0].Digest)
}

// archiveBlob is the blob an archive holds for the sha256 digest d.
func archiveBlob(t *testing.T, files map[string][]byte, d string) []byte {
	t.Helper()
	blob, ok := files["blobs/sha256/"+strings.TrimPrefix(d, "sha256:")]
	if !ok {
		t.Fatalf("the archive lacks the blob %s", d)
	}
	return blob
}

// w22/122, on the pinned BuildKit and skopeo: a Dockerfile build's transcript
// names the image's export as Render's does, and what the push uploads from
// the docker variant's archive is the manifest the oci variant wrote for the
// same build, byte for byte, so its layers, labels and a native build's base
// annotations (nativeBaseAnnotationsStamp) are too. Opt-in: needs a
// privileged Docker daemon that can mount the test's temporary directory.
func TestTheDockerExportPushesTheImageTheOCIExportDid(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run against the pinned BuildKit and skopeo images")
	}
	dir := t.TempDir()
	src, out := filepath.Join(dir, "src"), filepath.Join(dir, "out")
	writeFile(t, filepath.Join(src, "Dockerfile"), "FROM scratch\nCOPY hello.txt /hello.txt\n")
	writeFile(t, filepath.Join(src, "hello.txt"), "hello\n")
	must(t, os.MkdirAll(out, 0o777))
	state := fmt.Sprintf("bex-image-export-it-%d", os.Getpid())
	t.Cleanup(func() { _ = exec.Command("docker", "volume", "rm", "-f", state).Run() })

	o := opts()
	job := BuildJob(o, o.ImageRef()).Spec.Template.Spec
	// The revision label the phase adds (revisionStamp), and a fixed epoch so
	// the two solves' configs carry the same timestamps.
	args := append(slices.Clone(containerByName(job.Containers, "buildkit").Args),
		"--opt", "label:"+revisionLabel+"=0123abc", "--opt", "build-arg:SOURCE_DATE_EPOCH=1700000000")
	at := slices.Index(args, "--output") + 1
	const annotation = ",annotation-manifest." + OCIBaseNameAnnotation + "=scratch"
	build := func(output string) string {
		t.Helper()
		a := slices.Clone(args)
		a[at] = output + annotation
		run := []string{"run", "--rm", "--privileged", "--network", "none", "--entrypoint", "buildctl-daemonless.sh",
			"-v", src + ":/source:ro", "-v", out + ":" + outputMount, "-v", state + ":/var/lib/buildkit", defaultBuildkitImage}
		log, err := exec.Command("docker", append(run, a...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("buildkit: %v\n%s", err, log)
		}
		return string(log)
	}
	build("type=oci,dest=" + outputMount + "/oci.tar,compression=zstd")
	log := build(args[at])

	step := regexp.MustCompile(`(?m)^#(\d+) ` + regexp.QuoteMeta(renderImageExport) + `$`).FindStringSubmatch(log)
	if step == nil || strings.Contains(log, "oci image format") {
		t.Fatalf("the transcript does not name the image's export %q:\n%s", renderImageExport, log)
	}
	printed := regexp.MustCompile(`(?m)^#` + step[1] + ` exporting manifest (sha256:[0-9a-f]{64}) done$`).FindStringSubmatch(log)
	if printed == nil {
		t.Fatalf("the export step prints no manifest:\n%s", log)
	}
	want := archiveManifest(t, archiveFiles(t, filepath.Join(out, "oci.tar")))
	files := archiveFiles(t, filepath.Join(out, "image.tar"))
	if _, ok := files["manifest.json"]; !ok {
		t.Errorf("the archive is not the docker variant's: %v", slices.Sorted(maps.Keys(files)))
	}

	push := containerByName(job.Containers, "push")
	source := push.Args[slices.IndexFunc(push.Args, func(a string) bool { return strings.HasPrefix(a, "oci-archive:") })]
	if log, err := exec.Command("docker", "run", "--rm", "--network", "none", "-v", out+":"+outputMount, defaultPushImage,
		"copy", source, "dir:"+outputMount+"/pushed").CombinedOutput(); err != nil {
		t.Fatalf("skopeo: %v\n%s", err, log)
	}
	pushed, err := os.ReadFile(filepath.Join(out, "pushed", "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(pushed, want) {
		t.Fatalf("the push uploads\n%s\nwhere the oci variant wrote\n%s", pushed, want)
	}
	if sum := sha256.Sum256(pushed); "sha256:"+hex.EncodeToString(sum[:]) != printed[1] {
		t.Errorf("the pushed manifest is not the transcript's %s", printed[1])
	}
	var manifest struct {
		MediaType   string
		Config      struct{ MediaType, Digest string }
		Layers      []struct{ MediaType string }
		Annotations map[string]string
	}
	if err := json.Unmarshal(pushed, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.MediaType != "application/vnd.oci.image.manifest.v1+json" || manifest.Config.MediaType != "application/vnd.oci.image.config.v1+json" ||
		len(manifest.Layers) != 1 || manifest.Layers[0].MediaType != "application/vnd.oci.image.layer.v1.tar+zstd" {
		t.Errorf("the pushed manifest is not OCI with a zstd layer: %s", pushed)
	}
	if manifest.Annotations[OCIBaseNameAnnotation] != "scratch" {
		t.Errorf("the pushed manifest lacks the base annotation: %s", pushed)
	}
	if config := archiveBlob(t, files, manifest.Config.Digest); !bytes.Contains(config, []byte(`"`+revisionLabel+`":"0123abc"`)) {
		t.Errorf("the pushed config lacks the revision label: %s", config)
	}
}
