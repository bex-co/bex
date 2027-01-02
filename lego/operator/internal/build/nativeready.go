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
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	corev1 "k8s.io/api/core/v1"
)

// The ready copy (w33/m984, docs/ADR060 D3).
//
// A native build's BuildKit starts empty in every pod, so before the build
// command it used to pull and unpack the common base and the runtime and run
// bex's own toolchain steps: about 48 seconds at p50. Render's build host has
// all of that in place. The ready copy is bex's: one public image whose only
// layer is a BuildKit state directory that has already solved the generated
// Dockerfile, up to its source copy, for the shapes most builds have
// (nativeReadyShapes). The native-ready DaemonSet keeps it on the build nodes,
// a native build's pod mounts it read-only (an image volume), and the
// buildkit phase links its snapshots and blobs into its own empty state
// (nativeReadySeed). BuildKit then finds those steps done and their layers
// unpacked, and the overlay mount of each step reads them in place.
//
// The copy holds platform images alone, never a tenant's bytes, and no build
// writes to it: containerd gives each pod its own overlay over the node's
// layers, mounted read-only. It changes how long a build takes and nothing
// else. A shape it does not hold starts from the base's layers, and a build
// without it, or with one that fails its check, starts empty, as before.
//
// scripts/native-ready-image.sh makes the image, native-ready-image.yml
// publishes it and moves its pin whenever what it has to hold changes
// (NativeReadyFiles), so a moved runtime pin needs no second change. The nodes
// get a new copy hours before production gets the operator of the same commit,
// so a copy holds the toolchains of both, and of the operator before them
// (operators in scripts/lib/native_ready.py).
const (
	// NativeReadyDaemonSet is the DaemonSet that keeps the copy on the build
	// nodes, in the operator's own namespace
	// (deploy/gitops/base/native-ready.yaml). Its volume names the image the
	// operator gives native builds, so the two cannot differ.
	NativeReadyDaemonSet = "native-ready"
	// NativeReadyVolume names the copy's volume, in that DaemonSet as in the
	// build pod, and nativeReadyMount is where it is mounted.
	NativeReadyVolume = "native-ready"
	nativeReadyMount  = "/native-ready"
	// nativeReadyFormat is the layout nativeReadySeed reads and
	// scripts/lib/native_ready.py writes. Raise it in both when it changes.
	nativeReadyFormat = "1"
	// nativeReadyMarker says the copy is whole: "<format> <BuildKit image>
	// <snapshots> <blobs>", the layer's last member. BuildKit goes by its
	// upstream name, as it did before builds ran bex's copy of it: one copy
	// serves the operators before and after a change only if both accept it.
	nativeReadyMarker = nativeReadyMount + "/bex-ready"
	// nativeReadyToolchains names the toolchains the copy holds whole, one
	// nativeToolchainKey to a line. A copy made before there was such a list
	// has none, and names no toolchain.
	nativeReadyToolchains = nativeReadyMount + "/bex-toolchains"
	// nativeReadyFile is where nativeReadySeed says, for the phase's report
	// and the layer cache's export (copyHoldsToolchain), whether the
	// build started from the copy.
	nativeReadyFile = "/tmp/bex-ready"
	// buildkitState is BuildKit's root in its image, a volume of the pod's.
	buildkitState = "/var/lib/buildkit"
	// nativeReadyToolsPython is the Python line whose image the copy is made
	// in: the first with zstd in its standard library.
	nativeReadyToolsPython = "3.14"
	// nativeSourceCopyLine is the line a generated Dockerfile's toolchain
	// ends at: what precedes it is the same for every service of a shape
	// (nativeSourceCopy).
	nativeSourceCopyLine = "COPY . ."
)

// nativeReadyImage is the only image a build may mount as a volume: bex's own
// public package, by digest. The bex-build-job-shape admission policy holds
// every build Job to the same pattern
// (deploy/gitops/base/operator-workload-admission.yaml).
var nativeReadyImage = regexp.MustCompile(`^ghcr\.io/bex-co/bex-cnb-run@sha256:[0-9a-f]{64}$`)

// nativeReadyShape is one kind of service whose toolchain the copy holds: a
// service's settings and the version files in its repository.
type nativeReadyShape struct {
	name    string
	options Options
	files   map[string]string
	// previousDefault creates the service in the window before Node's newest
	// default, as one created then still builds on it. Every runtime but
	// Node's own has that default beside it (nativeJSCompanionRuntimes).
	previousDefault bool
}

// nativeReadyShapes are what the copy holds: what most of production's builds
// run, and what most services of Render's public example repositories ask for,
// as a new customer's first deploy does (the counts are in docs/ADR060 D3). A
// shape costs the copy its runtime's tree alone: the base and the tools are
// shared.
//
// Left out: Python 3.12 without a uv.lock, 3.11 and 3.10, which split over
// patches; Ruby's default, Node 18, Bun and Elixir, which few ask for; and Rust,
// 1.3 GB that moves with each release.
func nativeReadyShapes() []nativeReadyShape {
	node := Options{Runtime: nativeNodeRuntime}
	// Any repository: its name is taken out (nativeGoSource).
	golang := Options{Runtime: "go", Repo: "https://github.com/bex-co/bex"}
	return []nativeReadyShape{
		{name: "node", options: node},
		{name: "node-previous", options: node, previousDefault: true},
		{name: "node-range", options: node, files: map[string]string{"package.json": `{"engines":{"node":">=20"}}`}},
		{name: "node-24", options: node, files: map[string]string{nodeVersionFile: "24"}},
		{name: "node-22", options: node, files: map[string]string{nodeVersionFile: "22"}},
		{name: "node-20", options: node, files: map[string]string{nodeVersionFile: "20"}},
		{name: "python", options: Options{Runtime: nativePythonRuntime}},
		{name: "python-3.13-uv", options: Options{Runtime: nativePythonRuntime}, files: map[string]string{".python-version": "3.13", "uv.lock": ""}},
		{name: "python-3.12-uv", options: Options{Runtime: nativePythonRuntime}, files: map[string]string{".python-version": "3.12", "uv.lock": ""}},
		{name: "go", options: golang},
		{name: "go-previous", options: golang, previousDefault: true},
		{name: "ruby-3.3", options: Options{Runtime: nativeRubyRuntime}, files: map[string]string{".ruby-version": "3.3"}},
		{name: "static", options: Options{Runtime: nativeNodeRuntime, StaticSite: true}},
	}
}

// NativeReadyFiles is what scripts/native-ready-image.sh makes the copy from,
// by file name: <shape>.Dockerfile for each toolchain it holds, resolved as a
// build of such a service would be at now; buildkit-image, the BuildKit that
// makes it and that every build reads it with; tools-image, the pinned image
// it is made in; seed, the script a build starts from it with; toolchains,
// the list the copy carries of what it holds (nativeReadyToolchains); and key,
// which names the lot. The copy is made again when the key changes.
//
// It fails when a registry read does. A build then goes on with its line's
// reviewed image, but a copy made of that would hold what no other build runs.
func NativeReadyFiles(ctx context.Context, exact ExactImageResolver, now time.Time) (map[string]string, error) {
	dir, err := os.MkdirTemp("", "native-ready-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	files, seen := map[string]string{}, map[string]bool{}
	key := sha256.New()
	// The list's name is in it, so a copy from before the list is made again.
	buildkit := upstreamOfCopy(defaultBuildkitImage)
	_, _ = fmt.Fprintf(key, "%s\n%s\n%s\n", nativeReadyFormat, nativeReadyToolchains, buildkit)
	for _, shape := range nativeReadyShapes() {
		prefix, err := shape.prefix(ctx, exact, now, filepath.Join(dir, shape.name))
		if err != nil {
			return nil, fmt.Errorf("ready copy's shape %s: %w", shape.name, err)
		}
		if seen[prefix] {
			continue
		}
		seen[prefix] = true
		files[shape.name+".Dockerfile"] = prefix
		files["toolchains"] += nativeToolchainKey(prefix) + "\n"
		_, _ = fmt.Fprintf(key, "%s %d\n%s", shape.name, len(prefix), prefix)
	}
	files["key"] = hex.EncodeToString(key.Sum(nil)) + "\n"
	files["buildkit-image"] = buildkit + "\n"
	tools, ok := nativeToolchains[nativePythonRuntime].find(nativeReadyToolsPython)
	if !ok {
		return nil, fmt.Errorf("no reviewed Python %s image", nativeReadyToolsPython)
	}
	files["tools-image"] = tools.image + "\n"
	files["seed"] = nativeReadySeed
	return files, nil
}

func (s nativeReadyShape) prefix(ctx context.Context, exact ExactImageResolver, now time.Time, dir string) (string, error) {
	source, bundle, dockerfile := filepath.Join(dir, "source"), filepath.Join(dir, "render-env"), filepath.Join(dir, "Dockerfile")
	if err := os.MkdirAll(source, 0o755); err != nil {
		return "", err
	}
	o := s.options
	o.Builder, o.StartCommand = BuilderNative, "start"
	// Production keeps every native build's caches in object storage, which
	// Python's virtualenv step is written for (depscache.go).
	o.BuildCache, o.AppUID, o.CacheSaveImage = true, s.name, s.name
	o.CacheStore = CacheStore{Endpoint: s.name, Bucket: s.name, Secret: s.name}
	files := map[string]string{bundle: "", dockerfile: nativeDockerfile(o)}
	for name, body := range s.files {
		files[filepath.Join(source, name)] = body
	}
	for path, body := range files {
		if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
			return "", err
		}
	}
	reads := &failedReads{ExactImageResolver: exact}
	created := now
	if s.previousDefault {
		steps := exactDefaults[nativeNodeRuntime]
		created = steps[len(steps)-1].From.Add(-time.Hour)
	}
	if _, err := ResolveNativeBuildExact(ctx, reads, created, o.Runtime, bundle, dockerfile, source, ""); err != nil {
		return "", err
	}
	if reads.err != nil {
		return "", reads.err
	}
	resolved, err := os.ReadFile(dockerfile)
	if err != nil {
		return "", err
	}
	prefix, _, found := cutAtSource(pulledFromCopies(string(resolved)))
	if !found {
		return "", fmt.Errorf("its Dockerfile has no %q line", nativeSourceCopyLine)
	}
	return nativeGoSourceLine.ReplaceAllString(prefix+"\n", ""), nil
}

// nativeGoSource is in each line that puts a Go service's source under its
// repository's name (nativeGoSourceDir, nativeSourceLink), and in no other line
// of a toolchain. A toolchain's name leaves those lines out, or every Go service
// would have a toolchain of its own.
const nativeGoSource = " " + nativeGoPath + "/src/"

var nativeGoSourceLine = regexp.MustCompile(`(?m)^.*` + nativeGoSource + `.*\n`)

// nativeToolchainKey names the toolchain whose Dockerfile is prefix, all that
// precedes the source copy but nativeGoSource's lines, as the buildkit phase
// names the one it built with (bex_deps_key in xdgSeed, without the machine).
func nativeToolchainKey(prefix string) string {
	sum := sha256.Sum256([]byte(prefix + nativeSourceCopyLine + "\n"))
	return hex.EncodeToString(sum[:])
}

// failedReads is an ExactImageResolver that keeps its first error.
type failedReads struct {
	ExactImageResolver
	err error
}

func (f *failedReads) ResolveTag(ctx context.Context, repo, tag string) (string, bool, error) {
	digest, ok, err := f.ExactImageResolver.ResolveTag(ctx, repo, tag)
	f.err = cmp.Or(f.err, err)
	return digest, ok, err
}

func (f *failedReads) ListTags(ctx context.Context, repo, prefix string) ([]string, error) {
	tags, err := f.ExactImageResolver.ListTags(ctx, repo, prefix)
	f.err = cmp.Or(f.err, err)
	return tags, err
}

func (f *failedReads) FindTag(ctx context.Context, repo, prefix string, want *regexp.Regexp) (string, error) {
	tag, err := f.ExactImageResolver.FindTag(ctx, repo, prefix, want)
	f.err = cmp.Or(f.err, err)
	return tag, err
}

func (f *failedReads) ImageMetadata(ctx context.Context, image string) (env, history []string, err error) {
	env, history, err = f.ExactImageResolver.ImageMetadata(ctx, image)
	f.err = cmp.Or(f.err, err)
	return env, history, err
}

// nativeReadySeed starts the buildkit phase from the ready copy, before
// buildkitd does: BuildKit's databases are copied, a few megabytes, and every
// snapshot and blob is a link into the read-only volume, so it takes a
// hundredth of a second and none of the pod's disk. BuildKit's own writes, a
// build's new snapshots among them, land beside the links in the pod's state.
//
// The copy is checked, never trusted: another layout, a copy another BuildKit
// made (this phase's image is $1), or one with a snapshot or a blob missing,
// leaves the state empty, and the build pulls what it needs as it did before.
// Nothing here fails the build or reaches its log.
const nativeReadySeed = `bex_ready() {
  bex_from=` + nativeReadyMount + ` bex_to=` + buildkitState + `
  read -r bex_format bex_image bex_snapshots bex_blobs < ` + nativeReadyMarker + ` &&
    [ "$bex_format $bex_image" = "` + nativeReadyFormat + ` $1" ] &&
    [ "$(ls $bex_from/runc-overlayfs/snapshots/snapshots | wc -l)" -eq "$bex_snapshots" ] &&
    [ "$(ls $bex_from/runc-overlayfs/content/blobs/sha256 | wc -l)" -eq "$bex_blobs" ] &&
    mkdir -p $bex_to/runc-overlayfs/snapshots/snapshots $bex_to/runc-overlayfs/content/blobs/sha256 $bex_to/runc-overlayfs/content/ingest &&
    cp $bex_from/cache.db $bex_to/ &&
    cp $bex_from/runc-overlayfs/containerdmeta.db $bex_from/runc-overlayfs/metadata_v2.db $bex_from/runc-overlayfs/workerid $bex_to/runc-overlayfs/ &&
    cp $bex_from/runc-overlayfs/snapshots/metadata.db $bex_to/runc-overlayfs/snapshots/ &&
    ln -s $bex_from/runc-overlayfs/snapshots/snapshots/* $bex_to/runc-overlayfs/snapshots/snapshots/ &&
    ln -s $bex_from/runc-overlayfs/content/blobs/sha256/* $bex_to/runc-overlayfs/content/blobs/sha256/
}
if { bex_ready "$BEX_BUILDKIT_IMAGE"; } 2>/dev/null; then
  echo 'ready yes' > ` + nativeReadyFile + `
else
  rm -rf ` + buildkitState + `/* 2>/dev/null || :
  echo 'ready no' > ` + nativeReadyFile + `
fi
`

// nativeReadyStart is what o's buildkit phase runs to start from the ready
// copy, "" for a build that is given none.
func nativeReadyStart(o Options) string {
	if !o.nativeReady() {
		return ""
	}
	return nativeReadySeed
}

// withNativeReady gives a native build's buildkit phase the ready copy, and
// returns volumes with its volume added. A build given none, or one that may
// not be mounted, is left as it is.
//
// The volume is an image, so a node that does not hold it yet pulls it before
// the pod starts, which took production's nodes up to 1m40s. That is why the
// operator gives builds the copy only once every build node holds it.
func withNativeReady(o Options, buildkit *corev1.Container, volumes []corev1.Volume) []corev1.Volume {
	if !o.nativeReady() {
		return volumes
	}
	buildkit.Env = append(buildkit.Env, corev1.EnvVar{Name: "BEX_BUILDKIT_IMAGE", Value: upstreamOfCopy(buildkit.Image)})
	buildkit.VolumeMounts = append(buildkit.VolumeMounts, corev1.VolumeMount{Name: NativeReadyVolume, MountPath: nativeReadyMount, ReadOnly: true})
	return append(volumes, corev1.Volume{Name: NativeReadyVolume, VolumeSource: corev1.VolumeSource{
		Image: &corev1.ImageVolumeSource{Reference: o.NativeReadyImage, PullPolicy: corev1.PullIfNotPresent},
	}})
}

// nativeReady reports whether o's build starts from the ready copy.
func (o Options) nativeReady() bool {
	return o.Builder == BuilderNative && nativeReadyImage.MatchString(o.NativeReadyImage)
}

// mayHoldLayerCache reports whether the ready copy may hold what o's layer
// cache would (copyHoldsToolchain): a native build that is given a copy and
// keeps its caches in the S3 store.
func (o Options) mayHoldLayerCache() bool { return o.nativeReady() && o.xdgCache() }
