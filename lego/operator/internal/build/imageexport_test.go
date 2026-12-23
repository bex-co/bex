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
	"bufio"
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
	"syscall"
	"testing"
	"time"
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

// dockerfileExport is the end of a Dockerfile build's transcript up to the
// image's export of its config, as BuildKit v0.30.0 printed it for
// bex-canary's qa-20261223-w22-122-docker (disposable) on production
// (w22/122), digests abridged. Its RUN step prints the export's words as
// output of its own.
const dockerfileExport = `#9 [build 3/3] RUN echo sending tarball
#9 0.087 sending tarball
#9 DONE 0.1s

#11 [stage-1 2/2] COPY --from=build /out/app /app
#11 DONE 0.1s

#12 exporting to docker image format
#12 exporting layers 0.1s done
#12 exporting manifest sha256:fe28b768 done
#12 exporting config sha256:d489a575 done
`

// dockerfileSendingTarball is what BuildKit prints next, while it streams
// the archive to buildctl, and Render's log never shows.
const dockerfileSendingTarball = "#12 sending tarball\n#12 sending tarball 0.2s done\n"

// dockerfileAfterExport closes the image's step with BuildKit's own seconds,
// then exports the layer cache, as that build's log read.
const dockerfileAfterExport = `#12 DONE 0.3s

#13 exporting cache to client directory
#13 preparing build cache for export
#13 writing cache image manifest sha256:9a8b7c done
#13 DONE 2.6s
`

// w22/127: a Dockerfile build's log is BuildKit's transcript, but the image's
// export step reads as Render's four captures do, from `exporting config
// sha256:… done` straight to its `DONE`, which keeps BuildKit's seconds. A
// RUN step's own output and another step's lines pass as they came.
func TestADockerfileBuildsLogSendsNoTarball(t *testing.T) {
	// BuildKit's plain printer gives the status's end its seconds, unless it
	// took under 0.01 s, and prints its start and end as one line when both
	// came between two of its prints (a local build of a one-file image).
	sends := map[string]string{
		"production":  dockerfileSendingTarball,
		"large image": "#12 sending tarball\n#12 sending tarball 21.4s done\n",
		"one print":   "#12 sending tarball done\n",
	}
	other := "#14 [internal] sending tarball\n#14 sending tarball\n#14 DONE 0.0s\n"
	for name, o := range map[string]Options{"dockerfile": opts(), "cached dockerfile": cacheOpts()} {
		for send, sent := range sends {
			t.Run(name+"/"+send, func(t *testing.T) {
				log, message, exit := runBuildkit(t, o, dockerfileExport+sent+dockerfileAfterExport+other, 0)
				if want := dockerfileExport + dockerfileAfterExport + other; exit != 0 || log != want {
					t.Fatalf("exit %d, log:\n%s\nwant:\n%s", exit, log, want)
				}
				if message != "" {
					t.Errorf("a build that succeeded left a termination message: %q", message)
				}
			})
		}
	}
}

// w22/127: an export that fails after the archive was sent still shows
// BuildKit's error, and the termination message, which the failure reason
// reads, is the transcript's tail as BuildKit printed it.
func TestADockerfileBuildsFailedExportStillSaysWhy(t *testing.T) {
	failure := "#12 ERROR: failed to copy: write /output/image.tar: no space left on device\n" +
		"------\n > exporting to docker image format:\n------\n" +
		"error: failed to solve: failed to copy: write /output/image.tar: no space left on device\n"
	transcript := dockerfileExport + dockerfileSendingTarball + failure
	log, message, exit := runBuildkit(t, opts(), transcript, 1)
	if exit != ExitTenantError || log != dockerfileExport+failure {
		t.Fatalf("exit %d, log:\n%s", exit, log)
	}
	if !strings.HasSuffix(message, dockerfileSendingTarball+failure) {
		t.Errorf("termination message %q is not the transcript's tail", message)
	}
}

// w22/127, w7/m28: the filter passes each line on as BuildKit prints it, as
// cat did. The stand-in buildctl holds the rest of the export back until the
// log has shown the step's config line.
func TestADockerfileBuildsLogStillStreams(t *testing.T) {
	streamingAwk(t)
	fifo := filepath.Join(t.TempDir(), "transcript")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	const config = "#12 exporting config sha256:d489a575 done"
	shown := make(chan struct{})
	var log strings.Builder
	read := make(chan struct{})
	go func() {
		defer close(read)
		lines := bufio.NewScanner(r)
		for lines.Scan() {
			log.WriteString(lines.Text() + "\n")
			if lines.Text() == config {
				close(shown)
			}
		}
	}()
	streamed := make(chan bool, 1)
	go func() {
		f, err := os.OpenFile(fifo, os.O_WRONLY, 0)
		if err != nil {
			streamed <- false
			return
		}
		defer func() { _ = f.Close() }()
		_, _ = f.WriteString(dockerfileExport + "#12 sending tarball\n")
		select {
		case <-shown:
			streamed <- true
		case <-time.After(10 * time.Second):
			streamed <- false
		}
		_, _ = f.WriteString("#12 sending tarball 0.2s done\n" + dockerfileAfterExport)
	}()
	_, exit := runBuildkitInto(t, cacheOpts(), fifo, 0, t.TempDir(), w)
	_ = w.Close()
	<-read
	select {
	case ok := <-streamed:
		if !ok {
			t.Fatal("the log showed the export's config line only once BuildKit's transcript had ended")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the stand-in buildctl never read the transcript")
	}
	if want := dockerfileExport + dockerfileAfterExport; exit != 0 || log.String() != want {
		t.Fatalf("exit %d, log:\n%s\nwant:\n%s", exit, log.String(), want)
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

// helloBuild is a one-file Dockerfile build's context, src, and the empty
// directory, out, that stands for the build's output volume.
func helloBuild(t *testing.T) (src, out string) {
	t.Helper()
	dir := t.TempDir()
	src, out = filepath.Join(dir, "src"), filepath.Join(dir, "out")
	writeFile(t, filepath.Join(src, "Dockerfile"), "FROM scratch\nCOPY hello.txt /hello.txt\n")
	writeFile(t, filepath.Join(src, "hello.txt"), "hello\n")
	must(t, os.MkdirAll(out, 0o777))
	return src, out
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
	src, out := helloBuild(t)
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

// w22/127, on the pinned BuildKit: the image's export step BuildKit prints
// for a Dockerfile build sends a tarball, and what a Dockerfile build's log
// shows of that transcript, through the BuildKit image's own awk, is all of
// it but those lines. Opt-in, as TestTheDockerExportPushesTheImageTheOCIExportDid.
func TestABuildKitTranscriptShowsNoTarballInADockerfileBuildsLog(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run against the pinned BuildKit image")
	}
	src, out := helloBuild(t)

	o := opts()
	job := BuildJob(o, o.ImageRef()).Spec.Template.Spec
	run := []string{"run", "--rm", "--privileged", "--network", "none", "--entrypoint", "buildctl-daemonless.sh",
		"-v", src + ":/source:ro", "-v", out + ":" + outputMount, defaultBuildkitImage}
	raw, err := exec.Command("docker", append(run, containerByName(job.Containers, "buildkit").Args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("buildkit: %v\n%s", err, raw)
	}
	transcript := string(raw)
	step := regexp.MustCompile(`(?m)^#(\d+) ` + regexp.QuoteMeta(renderImageExport) + `$`).FindStringSubmatch(transcript)
	if step == nil {
		t.Fatalf("the transcript has no image export step:\n%s", transcript)
	}
	sending := regexp.MustCompile(`(?m)^#` + step[1] + ` sending tarball( [0-9]+\.[0-9]s)?( done)?\n`)
	if !sending.MatchString(transcript) {
		t.Fatalf("BuildKit no longer prints the step's sending tarball:\n%s", transcript)
	}

	display := exec.Command("docker", "run", "--rm", "-i", "--network", "none", "--entrypoint", "sh", defaultBuildkitImage,
		"-c", dockerfileLogDisplay+"bex_display")
	display.Stdin = strings.NewReader(transcript)
	shown, err := display.Output()
	if err != nil {
		t.Fatalf("display: %v", err)
	}
	if want := sending.ReplaceAllString(transcript, ""); string(shown) != want {
		t.Fatalf("the log shows\n%s\nwant\n%s", shown, want)
	}
}
