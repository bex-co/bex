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
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"

	"github.com/bex-co/bex/lego/types/toolchains"
)

// --- w33/m984: a native build starts from the build nodes' ready copy ---

const testReadyImage = "ghcr.io/bex-co/bex-cnb-run@" + exactDigest

// fakeLoadSeconds is what fakeBuildctl counts for loading the platform's
// images into an empty state, about what production's builds spent.
const fakeLoadSeconds = "30"

// writeReadyCopy writes a copy of three snapshots and two blobs that holds the
// toolchains of prefixes at root, as scripts/lib/native_ready.py packs one.
func writeReadyCopy(t *testing.T, root, buildkitImage string, prefixes ...string) {
	t.Helper()
	const snapshots, blobs = 3, 2
	for _, name := range []string{"cache.db", "runc-overlayfs/containerdmeta.db", "runc-overlayfs/metadata_v2.db", "runc-overlayfs/workerid", "runc-overlayfs/snapshots/metadata.db"} {
		writeFile(t, filepath.Join(root, name), name)
	}
	for i := range snapshots {
		writeFile(t, filepath.Join(root, "runc-overlayfs/snapshots/snapshots", strconv.Itoa(i+1), "fs/base"), "a platform file")
	}
	for i := range blobs {
		writeFile(t, filepath.Join(root, "runc-overlayfs/content/blobs/sha256", fmt.Sprintf("%064d", i)), "a blob")
	}
	var held strings.Builder
	for _, prefix := range prefixes {
		held.WriteString(nativeToolchainKey(prefix) + "\n")
	}
	writeFile(t, filepath.Join(root, filepath.Base(nativeReadyToolchains)), held.String())
	writeFile(t, filepath.Join(root, filepath.Base(nativeReadyMarker)),
		fmt.Sprintf("%s %s %d %d\n", nativeReadyFormat, buildkitImage, snapshots, blobs))
}

// The copy reaches a native build's buildkit container alone, read-only, and
// only as bex's own image by digest. Any other build's Job is what it was.
func TestTheReadyCopyIsMountedInANativeBuildsBuildkitAlone(t *testing.T) {
	native := xdgOpts()
	with := native
	with.NativeReadyImage = testReadyImage
	spec := s3Spec(with)
	var volumes []corev1.Volume
	for _, v := range spec.Volumes {
		if v.Image != nil {
			volumes = append(volumes, v)
		}
	}
	if len(volumes) != 1 || volumes[0].Name != NativeReadyVolume || volumes[0].Image.Reference != testReadyImage || volumes[0].Image.PullPolicy != corev1.PullIfNotPresent {
		t.Fatalf("image volumes = %+v, want the ready copy", volumes)
	}
	for _, c := range slices.Concat(spec.InitContainers, spec.Containers) {
		i := slices.IndexFunc(c.VolumeMounts, func(m corev1.VolumeMount) bool { return m.Name == NativeReadyVolume })
		switch {
		case c.Name != buildkitPhase && i >= 0:
			t.Errorf("%s mounts the copy", c.Name)
		case c.Name == buildkitPhase && (i < 0 || !c.VolumeMounts[i].ReadOnly || c.VolumeMounts[i].MountPath != nativeReadyMount):
			t.Errorf("the buildkit phase's mounts are %+v, want the copy read-only at %s", c.VolumeMounts, nativeReadyMount)
		}
	}

	dockerfile := s3CacheOpts()
	dockerfile.Builder = BuilderDockerfile
	for name, tc := range map[string]struct {
		o     Options
		image string
	}{
		"a Dockerfile build":        {dockerfile, testReadyImage},
		"no copy":                   {native, ""},
		"a tag":                     {native, "ghcr.io/bex-co/bex-cnb-run:native-ready"},
		"another repository":        {native, "ghcr.io/bex-co/bex-operator@" + exactDigest},
		"another registry":          {native, "evil.example/ghcr.io/bex-co/bex-cnb-run@" + exactDigest},
		"a digest with a suffix":    {native, testReadyImage + "0"},
		"a second line":             {native, testReadyImage + "\nx"},
		"the registry's own prefix": {native, "x" + testReadyImage},
	} {
		want := BuildJob(tc.o, tc.o.ImageRef())
		tc.o.NativeReadyImage = tc.image
		if got := BuildJob(tc.o, tc.o.ImageRef()); !reflect.DeepEqual(got, want) {
			t.Errorf("%s changed the Job", name)
		}
	}
}

// BuildKit's state starts as the copy's databases and links to its snapshots
// and blobs, writable beside them, and a copy that is not whole, not this
// layout's or not this BuildKit's leaves it empty.
func TestTheBuildStartsFromAReadyCopyThatIsWhole(t *testing.T) {
	const image = "moby/buildkit:v0.30.0@sha256:0168"
	for name, tc := range map[string]struct {
		damage func(t *testing.T, root string)
		used   bool
	}{
		"whole":     {func(*testing.T, string) {}, true},
		"no copy":   {func(t *testing.T, root string) { mustRemove(t, root) }, false},
		"no marker": {func(t *testing.T, root string) { mustRemove(t, filepath.Join(root, "bex-ready")) }, false},
		"a snapshot": {func(t *testing.T, root string) {
			mustRemove(t, filepath.Join(root, "runc-overlayfs/snapshots/snapshots/2"))
		}, false},
		"a blob": {func(t *testing.T, root string) {
			mustRemove(t, filepath.Join(root, "runc-overlayfs/content/blobs/sha256", strings.Repeat("0", 64)))
		}, false},
		"a database": {func(t *testing.T, root string) { mustRemove(t, filepath.Join(root, "runc-overlayfs/metadata_v2.db")) }, false},
		"another BuildKit's": {func(t *testing.T, root string) {
			writeFile(t, filepath.Join(root, "bex-ready"), "1 moby/buildkit:v0.31.0@sha256:9999 3 2\n")
		}, false},
		"another layout": {func(t *testing.T, root string) { writeFile(t, filepath.Join(root, "bex-ready"), "2 "+image+" 3 2\n") }, false},
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			from, state, report := filepath.Join(dir, "native-ready"), filepath.Join(dir, "buildkit"), filepath.Join(dir, "report")
			writeReadyCopy(t, from, image)
			tc.damage(t, from)
			if err := os.Mkdir(state, 0o755); err != nil {
				t.Fatal(err)
			}
			script := strings.NewReplacer(nativeReadyMount, from, buildkitState, state, nativeReadyFile, report).Replace(nativeReadySeed)
			cmd := exec.Command("sh", "-eu", "-c", script)
			cmd.Env = []string{"PATH=/usr/bin:/bin", "BEX_BUILDKIT_IMAGE=" + image}
			if out, err := cmd.CombinedOutput(); err != nil || len(out) > 0 {
				t.Fatalf("the seed must neither fail nor speak: %v\n%s", err, out)
			}
			said, err := os.ReadFile(report)
			if err != nil {
				t.Fatal(err)
			}
			entries, err := os.ReadDir(state)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.used {
				if string(said) != "ready no\n" || len(entries) != 0 {
					t.Fatalf("reported %q with %v in the state, want an empty one", said, entries)
				}
				return
			}
			if string(said) != "ready yes\n" {
				t.Fatalf("reported %q", said)
			}
			snapshots := filepath.Join(state, "runc-overlayfs/snapshots/snapshots")
			for _, id := range []string{"1", "2", "3"} {
				if target, err := os.Readlink(filepath.Join(snapshots, id)); err != nil || target != filepath.Join(from, "runc-overlayfs/snapshots/snapshots", id) {
					t.Errorf("snapshot %s is %q (%v), want a link into the copy", id, target, err)
				}
			}
			// A build's own snapshot lands in the pod, and a database it
			// writes is the pod's copy.
			writeFile(t, filepath.Join(snapshots, "4", "fs", "own"), "the build's")
			writeFile(t, filepath.Join(state, "cache.db"), "changed")
			if _, err := os.Stat(filepath.Join(from, "runc-overlayfs/snapshots/snapshots/4")); !os.IsNotExist(err) {
				t.Errorf("the build's snapshot reached the copy: %v", err)
			}
			if body, _ := os.ReadFile(filepath.Join(from, "cache.db")); string(body) != "cache.db" {
				t.Errorf("the build wrote the copy's database: %q", body)
			}
		})
	}
}

func mustRemove(t *testing.T, path string) {
	t.Helper()
	if err := os.RemoveAll(path); err != nil {
		t.Fatal(err)
	}
}

// readyExact answers the exact releases Render's Node defaults name.
func readyExact() *fakeExact {
	exact := &fakeExact{digests: map[string]string{}}
	for _, step := range exactDefaults[nativeNodeRuntime] {
		exact.digests["node:"+step.Version+"-bookworm"] = exactDigest
	}
	for _, step := range toolchains.PythonDefaults {
		exact.digests["python:"+step.Version+"-bookworm"] = exactDigest
	}
	return exact
}

// What the copy holds is what a build runs: BuildKit finds a step by its
// text and its images, so each shape's Dockerfile must be, to the byte, what
// a real service's build resolves to above its source, whatever its settings
// and repository.
func TestTheReadyCopyHoldsTheToolchainARealBuildRuns(t *testing.T) {
	now := time.Now()
	files, err := NativeReadyFiles(context.Background(), readyExact(), now)
	if err != nil {
		t.Fatal(err)
	}
	web := func(runtime, build string) Options {
		o := xdgOpts()
		o.Runtime, o.BuildCommand, o.RootDir = runtime, build, "services/api"
		o.BuildEnv, o.RuntimeEnvSecret = []corev1.EnvVar{{Name: "GREETING", Value: "hi"}}, "web-env"
		o.NativeFilesSecrets, o.NativeFiles = []string{"files"}, []string{".env"}
		o.NativeEnvRevision, o.Revision = "a1", "gen-9"
		return o
	}
	golang := func(repo, rootDir string) Options {
		o := web("go", "go build -o app .")
		o.Repo, o.RootDir = repo, rootDir
		return o
	}
	goMod := map[string]string{"go.mod": "module example.com/api\n\ngo 1.27\n"}
	static := web("", "npm run build")
	static.StaticSite, static.StaticPublishPath, static.StartCommand = true, "dist", ""
	ran := map[string]bool{}
	for shape, service := range map[string]struct {
		o       Options
		created time.Time
		files   map[string]string
	}{
		"node":          {web("node", "npm ci && npm run build"), now, map[string]string{"package.json": `{"name":"app"}`}},
		"node-previous": {web("node", "yarn"), renderNodeDefault20261209.Add(48 * time.Hour), nil},
		"node-range":    {web("node", "npm install"), now, map[string]string{"package.json": `{"engines":{"node":">=20"}}`}},
		"node-24":       {web("node", "pnpm i"), now, map[string]string{".nvmrc": "24\n"}},
		"node-22":       {web("node", "npm ci"), now, map[string]string{".node-version": "22"}},
		"node-20":       {web("node", "npm ci"), now, map[string]string{".node-version": "20.20.2\n", "package.json": `{"name":"app"}`}},
		"python":        {web("python", "pip install -r requirements.txt"), now, map[string]string{"requirements.txt": "flask"}},
		"python-3.13-uv": {web("python", "uv sync --frozen"), now, map[string]string{
			".python-version": "3.13\n", "pyproject.toml": "[project]\nname = \"app\"", "uv.lock": "version = 1\nrequires-python = \">=3.13\"\n",
		}},
		// Its frontend's package.json names no Node version.
		"python-3.12-uv": {web("python", "cd web/diagram && npm ci && npm run build && cd ../..\npip install --upgrade uv && uv sync --frozen\n"), now, map[string]string{
			".python-version": "3.12\n", "pyproject.toml": "[project]\nname = \"app\"\nrequires-python = \">=3.12\"\n", "uv.lock": "version = 1\nrevision = 3\nrequires-python = \">=3.12\"\n",
			"web/diagram/package.json": `{"name":"diagram","private":true,"type":"module"}`,
		}},
		"go":          {golang("https://github.com/acme/api", ""), now, goMod},
		"go-previous": {golang("https://github.com/Example-Org/mono.repo.git", "services/api"), renderNodeDefault20261221.Add(-72 * time.Hour), goMod},
		"ruby-3.3": {web("ruby", "bundle install"), now, map[string]string{
			".ruby-version": "3.3.14\n", "Gemfile": "source 'https://rubygems.org'\nruby '3.3.14'\n",
			"Gemfile.lock": "RUBY VERSION\n   ruby 3.3.14p0\n\nBUNDLED WITH\n   2.6.2\n",
		}},
		"static": {static, now, map[string]string{"package.json": `{"name":"site"}`}},
	} {
		t.Run(shape, func(t *testing.T) {
			dir := t.TempDir()
			dockerfile, bundle, source := filepath.Join(dir, "Dockerfile"), filepath.Join(dir, "render-env"), filepath.Join(dir, "source")
			writeFile(t, dockerfile, nativeDockerfile(service.o))
			writeFile(t, bundle, "")
			writeFile(t, filepath.Join(source, "README.md"), "a service")
			for name, body := range service.files {
				writeFile(t, filepath.Join(source, name), body)
			}
			if _, err := ResolveNativeBuildExact(context.Background(), readyExact(), service.created, nativeRuntime(service.o), bundle, dockerfile, source, service.o.BuildCommand); err != nil {
				t.Fatal(err)
			}
			must(t, PullNativeImagesFromCopies(dockerfile))
			resolved, err := os.ReadFile(dockerfile)
			if err != nil {
				t.Fatal(err)
			}
			// The build finds itself on the copy's list, with its source added
			// as an archive or copied.
			for _, source := range []string{nativeSourceCopyLine, nativeSourceAddLine} {
				if !copyServes(t, strings.Replace(string(resolved), "\n"+nativeSourceCopyLine+"\n", "\n"+source+"\n", 1), files["toolchains"]) {
					t.Errorf("with %q, the build is not on the copy's list:\n%s", source, files["toolchains"])
				}
			}
			toolchain, _, found := strings.Cut(string(resolved), nativeSourceCopyLine+"\n")
			// The stage's name is no part of a step BuildKit looks up.
			toolchain = strings.Replace(toolchain, nativeStaticBuildAlias+"\n", "\n", 1)
			// What is left of a Go service's are the steps that put its source
			// under its repository's name.
			toolchain, _, _ = strings.Cut(toolchain, "WORKDIR "+nativeGoPath+"/src/github.com/")
			// Shapes that resolve alike share one file: with the 24 line
			// pinned at Render's 2026-12-09 default, `.node-version 24`
			// builds what a service created before 2026-12-21 does.
			ran[toolchain] = true
			if held := files[shape+".Dockerfile"]; !found || !slices.ContainsFunc(slices.Collect(maps.Values(files)), func(f string) bool { return f == toolchain }) {
				t.Errorf("the build runs:\n%s\nthe copy holds:\n%s", toolchain, held)
			}
		})
	}
	if len(files) != len(ran)+5 {
		t.Errorf("the copy is made from %d files, want the %d toolchains builds run, their list, the images, the seed and the key", len(files), len(ran))
	}
}

// copyServes reports whether a build of dockerfile, started from a copy whose
// list is held, exports no layer cache.
func copyServes(t *testing.T, dockerfile, held string) bool {
	t.Helper()
	r := newWrapperRig(t, dockerfile)
	r.opts.NativeReadyImage = testReadyImage
	writeFile(t, r.readyFile(), "ready yes\n")
	writeFile(t, r.toolchains(), held)
	if out, err := r.run(wrapperBuildArgs); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return !slices.ContainsFunc(r.calls(), func(c string) bool { return callTarget(c) == "cache" })
}

// readyBuildkit is the builds' BuildKit as a ready copy names it: production's
// operator accepts a copy made from newer source, and a newer one a copy made
// before builds ran bex's own copy of BuildKit (w8-routine/m1004).
var readyBuildkit = upstreamOfCopy(defaultBuildkitImage)

// A runtime pin that moves, an official image rebuilt under an exact
// release's tag and a new BuildKit each change the key, so the copy is made
// again with nothing else to edit. The same inputs keep it.
func TestTheReadyCopysKeyFollowsThePins(t *testing.T) {
	key := func() string {
		files, err := NativeReadyFiles(context.Background(), readyExact(), renderNodeDefault20261221.Add(time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		return files["key"]
	}
	first := key()
	if again := key(); again != first {
		t.Fatalf("the same pins gave %s and %s", first, again)
	}
	base := nativeCommonBase
	t.Cleanup(func() { nativeCommonBase = base })
	nativeCommonBase = "ghcr.io/bex-co/bex-cnb-run@" + exactDigest
	if key() == first {
		t.Error("a new common base kept the key")
	}
	nativeCommonBase = base
	rebuilt := readyExact()
	for tag := range rebuilt.digests {
		rebuilt.digests[tag] = "sha256:" + strings.Repeat("2", 64)
	}
	files, err := NativeReadyFiles(context.Background(), rebuilt, renderNodeDefault20261221.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if files["key"] == first {
		t.Error("a rebuilt official image kept the key")
	}
	unreachable := readyExact()
	unreachable.err = errors.New("status 429")
	if files, err := NativeReadyFiles(context.Background(), unreachable, renderNodeDefault20261221.Add(time.Hour)); err == nil {
		t.Errorf("a registry that refused its reads still gave key %s", files["key"])
	}
	if !strings.HasPrefix(readyBuildkit, "moby/buildkit:v") || files["buildkit-image"] != readyBuildkit+"\n" || files["seed"] != nativeReadySeed {
		t.Error("the copy is made with another BuildKit or checked with another seed than the builds'")
	}
}

// The build log reaches the command within the budget (w33/m984 README, from
// `Checking out commit`): the phases run in pod order against a BuildKit that
// takes 30 s to load the platform's images into an empty state, and a store
// that sends a layout of them at production's rate. With the copy on the node,
// no build spends either's seconds. Without it, or with one that fails its
// check, a build does, and goes on to the same log.
func TestANativeBuildReachesItsCommandWithinItsBudget(t *testing.T) {
	const (
		budget = 20 * time.Second
		// rest is what the stretch takes besides, on production's cores: the
		// pods' containers starting, the source's archive and the copy of it
		// (w33/m1200/t001).
		rest = 14 * time.Second
		// A layer of 11 kB at 1,400 bytes a second stands for the
		// platform's 1.1 GB at the 140 MB a second production's store sends.
		platformBytes, storeRate = 11_000, 1_400
	)
	for _, shape := range []struct {
		name           string
		cached, purged bool
	}{{"first", false, false}, {"cached, with no dependency archive", true, false}, {"clear-cache", true, true}} {
		for _, copied := range []struct {
			name     string
			buildkit string // whose copy the node holds, "" for none
			ready    bool
		}{{"with the copy", readyBuildkit, true}, {"without it", "", false}, {"with another BuildKit's", "moby/buildkit:v0.1.0@sha256:01", false}} {
			t.Run(shape.name+"/"+copied.name, func(t *testing.T) {
				bothOrders(t, func(t *testing.T, p *servicePods) {
					p.narration = nodeNarration(t)
					writeFile(t, filepath.Join(p.exported, "blobs/sha256", strings.Repeat("1", 64)), strings.Repeat("x", platformBytes))
					node := func(root string) {
						if copied.buildkit != "" {
							writeReadyCopy(t, root, copied.buildkit, podToolchain)
						}
					}
					if shape.cached {
						p.build(p.o, node)
					}
					clock := filepath.Join(t.TempDir(), "clock")
					p.cache.env = []string{"FAKE_CLOCK=" + clock, "FAKE_S3_RATE=" + strconv.Itoa(storeRate)}
					o := p.o
					o.SkipCacheImport = shape.purged
					log := p.build(o, node, "FAKE_CLOCK="+clock)
					_, stretch, checkedOut := strings.Cut(log, "Checking out commit ")
					if !checkedOut || !strings.Contains(stretch, "Running build command '"+o.BuildCommand+"'...") || !strings.Contains(stretch, "Uploading build...") {
						t.Fatalf("the build did not run its command:\n%s", log)
					}
					if restored := shape.cached && !shape.purged; strings.Contains(stretch, "Downloaded ") != restored {
						t.Errorf("the log shows a restored cache: %t, want %t:\n%s", !restored, restored, log)
					}
					took := rest
					if counted, err := os.ReadFile(clock); err == nil {
						for seconds := range strings.FieldsSeq(string(counted)) {
							s, err := time.ParseDuration(seconds + "s")
							must(t, err)
							took += s
						}
					}
					if (took <= budget) != copied.ready {
						t.Errorf("the command came after %s, budget %s", took, budget)
					}
					if want := map[bool]string{true: "\nready yes\n", false: "\nready no\n"}[copied.ready]; !strings.Contains(p.message, want) {
						t.Errorf("the phase reported:\n%s\nwant %q", p.message, want)
					}
				})
			})
		}
	}
}
