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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// --- w33/m1200: a build the ready copy serves keeps no layer cache ---

// servicePods runs one native service's builds, one pod after another, against
// one store: each pod's phases in its order (nativePodLogIn), then its
// cache-save.
type servicePods struct {
	t     *testing.T
	o     Options
	cache *cacheScriptRig
	// exported is the whole layout BuildKit exports when a build asks it to.
	exported string
	// narration is the resolve phase's.
	narration string
	// message is the last buildkit phase's termination message, and restored
	// what the last cache-restore said of the layers.
	message, restored string
}

func newServicePods(t *testing.T, repo string) *servicePods {
	t.Helper()
	p := &servicePods{t: t, o: cachedNativeOptions(repo), cache: newCacheScriptRig(t), exported: t.TempDir()}
	p.o.NativeReadyImage = testReadyImage
	p.cache.writeLayout(p.exported)
	return p
}

// build runs the service's next build in a pod whose node has what copied
// writes at the copy's mount, nil for none, and returns its log.
func (p *servicePods) build(o Options, copied func(root string), env ...string) string {
	p.t.Helper()
	for _, dir := range []string{p.cache.in, p.cache.out, p.cache.xin, p.cache.xout} {
		mustRemove(p.t, dir)
		must(p.t, os.MkdirAll(dir, 0o755))
	}
	dir := p.t.TempDir()
	must(p.t, os.Mkdir(filepath.Join(dir, "buildkit"), 0o755))
	if copied != nil {
		copied(filepath.Join(dir, "native-ready"))
	}
	log, exit := nativePodLogIn(p.t, dir, o, p.cache, p.narration, "", nativeTranscript(o.BuildCommand, ""),
		append([]string{"FAKE_CACHE_LAYOUT=" + p.exported}, env...)...)
	if exit != 0 || !strings.Contains(log, "Running build command '"+o.BuildCommand+"'...") {
		p.t.Fatalf("the buildkit phase exited %d:\n%s", exit, log)
	}
	message, err := os.ReadFile(filepath.Join(dir, "termination-log"))
	must(p.t, err)
	p.message = string(message)
	p.restored, _, _ = strings.Cut(p.cache.layerOutcome(), " ")
	spec := s3Spec(o)
	if out, err := p.cache.run(cachePhaseIn(&spec, cacheSavePhase)); err != nil {
		p.t.Fatalf("cache-save: %v\n%s", err, out)
	}
	return log
}

// holds is a node's copy that holds toolchains.
func (p *servicePods) holds(toolchains ...string) func(string) {
	return func(root string) { writeReadyCopy(p.t, root, defaultBuildkitImage, toolchains...) }
}

// stores says what the store has of the service's layers: "whole" for a layout
// with every blob it names, "held" for the index alone that leaves them to
// the ready copy, and what is there otherwise.
func (p *servicePods) stores() string {
	p.t.Helper()
	index, _ := os.ReadFile(p.cache.layerCache("index.json"))
	blobs, _ := os.ReadDir(p.cache.layerCache("blobs/sha256"))
	exported, err := os.ReadFile(filepath.Join(p.exported, "index.json"))
	must(p.t, err)
	switch {
	case string(index) == heldLayerCache+"\n" && len(blobs) == 0:
		return "held"
	case string(index) == string(exported) && len(blobs) == 3:
		return "whole"
	}
	return string(index) + " and blobs " + strings.Join(entryNames(blobs), " ")
}

func entryNames(entries []os.DirEntry) []string {
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

// bothOrders runs test with BuildKit beside the push and whole before it
// (buildkitBesidePush).
func bothOrders(t *testing.T, test func(t *testing.T, p *servicePods)) {
	repo, _ := cloneFixture(t)
	for name, whole := range map[string]bool{"beside the push": false, "whole before it": true} {
		t.Run(name, func(t *testing.T) {
			p := newServicePods(t, repo)
			p.o.SharedCacheCredential = whole
			if p.o.buildkitBesidePush() == whole {
				t.Fatal("the build does not run BuildKit in that order")
			}
			test(t, p)
		})
	}
}

// A build whose toolchain the copy holds stores none of its layers, and takes
// out the ones an earlier build stored. The next build fetches none, imports
// nothing and still shows Render's two restore lines.
func TestABuildTheCopyServesStoresAndFetchesNoLayer(t *testing.T) {
	bothOrders(t, func(t *testing.T, p *servicePods) {
		without := p.o
		without.NativeReadyImage = ""
		p.build(without, nil)
		if got := p.stores(); got != "whole" {
			t.Fatalf("a build with no copy stored %s", got)
		}
		for _, build := range []string{"after a whole layout", "after its own"} {
			log := p.build(p.o, p.holds("FROM another\n", podToolchain))
			if got := p.stores(); got != "held" {
				t.Fatalf("%s: the store has %s", build, got)
			}
			if lines := strings.Join(arrowLines(log), "\n"); !strings.HasPrefix(lines, "==> Downloading cache...\n") || !strings.Contains(lines, "\n==> Downloaded ") {
				t.Errorf("%s: the log lacks Render's restore lines:\n%s", build, log)
			}
			if strings.Contains(log, "no usable build cache") || strings.Contains(log, "local cache import") {
				t.Errorf("%s: the log says a cache was lost:\n%s", build, log)
			}
		}
		if fetched, err := os.ReadDir(filepath.Join(p.cache.in, "blobs/sha256")); err != nil || len(fetched) != 0 {
			t.Errorf("the last build fetched the layers %v (%v)", entryNames(fetched), err)
		}
	})
}

// "Clear build cache & deploy" leaves nothing of such a build, on a service or
// a Build Source: the rebuild's log has no restore lines.
func TestClearingTheCacheTakesTheHeldIndex(t *testing.T) {
	bothOrders(t, func(t *testing.T, p *servicePods) {
		for name, source := range map[string]bool{"a service": false, "a Build Source": true} {
			o := p.o
			o.BuildOnly = source
			p.build(o, p.holds(podToolchain))
			if got := p.stores(); got != "held" {
				t.Fatalf("%s: the store has %s", name, got)
			}
			o.SkipCacheImport = true
			spec := s3Spec(o)
			if out, err := p.cache.run(cachePhaseIn(&spec, cachePurgePhase)); err != nil || p.cache.stored("index.json") {
				t.Errorf("%s: the purge left the index (%v)\n%s", name, err, out)
			}
			if log := p.build(o, p.holds(podToolchain)); strings.Contains(log, "Download") {
				t.Errorf("%s: a cleared build shows a cache:\n%s", name, log)
			}
		}
	})
}

// Whatever is short of the last build's cache, the next one runs its command,
// goes on to its image and stores what the one after it needs. The fake
// BuildKit fails a build that is given a layout with a layer missing, as the
// real one does (TestBuildKitAndALayerCacheThatIsNotWhole).
func TestAnyLostLayerCacheBuildsClean(t *testing.T) {
	type node = func(p *servicePods) func(root string)
	served := func(p *servicePods) func(string) { return p.holds(podToolchain) }
	lacking := func(p *servicePods) func(string) { return p.holds("FROM another\n") }
	none := func(*servicePods) func(string) { return nil }
	listed := func(list string) node {
		return func(p *servicePods) func(string) {
			return func(root string) {
				served(p)(root)
				mustRemove(p.t, filepath.Join(root, filepath.Base(nativeReadyToolchains)))
				if list != "" {
					writeFile(p.t, filepath.Join(root, filepath.Base(nativeReadyToolchains)), list)
				}
			}
		}
	}
	anothers := func(p *servicePods) func(string) {
		return func(root string) { writeReadyCopy(p.t, root, "moby/buildkit:v0.1.0@sha256:01", podToolchain) }
	}
	layer := "blobs/sha256/" + strings.Repeat("1", 64)
	for name, tc := range map[string]struct {
		// earlier is the node of the service's last build, nil for a first
		// build, and lose what happens to the store after it.
		earlier  node
		lose     func(t *testing.T, p *servicePods)
		now      node
		restored string // what cache-restore says of the layers
		stores   string // what the build leaves for the next
	}{
		"an empty store": {nil, nil, served, CacheMiss, "held"},
		"an empty store, on a toolchain of its own":   {nil, nil, lacking, CacheMiss, "whole"},
		"a store that cannot be listed":               {lacking, func(_ *testing.T, p *servicePods) { p.cache.env = []string{"FAKE_S3_FAIL=ls", "FAKE_S3_FAIL_RC=253"} }, lacking, CacheError, "whole"},
		"a blob neither the store nor the copy holds": {lacking, func(t *testing.T, p *servicePods) { must(t, os.Remove(p.cache.layerCache(layer))) }, lacking, CacheIncomplete, "whole"},
		"a copy that no longer holds the toolchain":   {served, nil, lacking, CacheHit, "whole"},
		"no copy, after one":                          {served, nil, none, CacheIncomplete, "whole"},
		"a copy that fails its check, after one":      {served, nil, anothers, CacheHit, "whole"},
		"a copy without its list, after one":          {served, nil, listed(""), CacheHit, "whole"},
		"a copy with a list of garbage, after one":    {served, nil, listed("\x00\n\n" + nativeToolchainKey(podToolchain)[:63] + "\n"), CacheHit, "whole"},
		"an index that is gone":                       {served, func(t *testing.T, p *servicePods) { must(t, os.Remove(p.cache.layerCache("index.json"))) }, lacking, CacheMiss, "whole"},
		"an index of garbage":                         {served, func(t *testing.T, p *servicePods) { writeFile(t, p.cache.layerCache("index.json"), "\x00{garbage") }, lacking, CacheHit, "whole"},
		"layers left beside an index without them":    {served, func(t *testing.T, p *servicePods) { writeFile(t, p.cache.layerCache(layer), "layer bytes") }, lacking, CacheHit, "whole"},
	} {
		t.Run(name, func(t *testing.T) {
			bothOrders(t, func(t *testing.T, p *servicePods) {
				if tc.earlier != nil {
					p.build(p.o, tc.earlier(p))
				}
				if tc.lose != nil {
					tc.lose(t, p)
				}
				o, copied := p.o, tc.now(p)
				if copied == nil {
					o.NativeReadyImage = ""
				}
				p.build(o, copied)
				if p.restored != tc.restored {
					t.Errorf("cache-restore said %q, want %q", p.restored, tc.restored)
				}
				if got := p.stores(); got != tc.stores {
					t.Errorf("the store has %s, want %s", got, tc.stores)
				}
			})
		})
	}
}

// What such a build stores is a layout whose one blob is missing to every
// build that does not know it: a Dockerfile build, one given no copy and one
// by an earlier operator, whose scripts these are. Each refuses it before
// BuildKit sees it, and builds clean.
func TestEveryOtherBuildRefusesAnIndexWithoutItsLayers(t *testing.T) {
	native := xdgOpts()
	for name, o := range map[string]Options{"a Dockerfile build": s3CacheOpts(), "a native build with no copy": native} {
		r := newCacheScriptRig(t)
		writeFile(t, r.layerCache("index.json"), heldLayerCache+"\n")
		// A layer its save did not get to prune.
		writeFile(t, r.layerCache("blobs/sha256/"+strings.Repeat("1", 64)), "layer bytes")
		spec := s3Spec(o)
		restore := cachePhaseIn(&spec, cacheRestorePhase)
		out, err := r.run(restore)
		if err != nil || r.layerOutcome() != CacheIncomplete {
			t.Errorf("%s: err=%v outcome=%q\n%s", name, err, r.layerOutcome(), out)
		}
		if left, _ := os.ReadDir(r.in); len(left) != 0 {
			t.Errorf("%s: BuildKit is offered %v", name, entryNames(left))
		}
		if script := scriptOf(t, restore) + scriptOf(t, cachePhaseIn(&spec, buildkitPhase)); strings.Contains(script, heldLayerCache) || strings.Contains(script, nativeReadyToolchains) {
			t.Errorf("%s knows the copy's index", name)
		}
	}
	// The registry backend keeps its layers whichever node the build is on.
	registry := nativeRegistryCacheOpts()
	registry.NativeReadyImage = testReadyImage
	if buildctlWrapper(registry) != buildctlWrapper(nativeRegistryCacheOpts()) {
		t.Error("the copy changed what a registry-backend build exports")
	}
}

// Why no build hands BuildKit a layout that is not whole: the pinned BuildKit
// fails a build whose cached step has lost its layer. An index it can read
// nothing from costs the cache alone. fakeBuildctl answers as this does.
func TestBuildKitAndALayerCacheThatIsNotWhole(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run against the pinned BuildKit image")
	}
	dir := t.TempDir()
	must(t, os.Chmod(dir, 0o755))
	writeFile(t, filepath.Join(dir, "src/Dockerfile"), "FROM scratch\nCOPY tool /tool\nCOPY tool /usr/bin/tool\nWORKDIR /src\nCOPY source .\n")
	writeFile(t, filepath.Join(dir, "src/tool"), strings.Repeat("a platform file\n", 4096))
	writeFile(t, filepath.Join(dir, "src/source"), "the first commit")
	solve := func(args ...string) (string, error) {
		t.Helper()
		script := `buildctl-daemonless.sh "$@" --output type=tar,dest=/dev/null || exit; chown -R ` + strconv.Itoa(os.Getuid()) + " /work && chmod -R u+w /work"
		log, err := exec.Command("docker", append([]string{"run", "--rm", "--privileged", "--network", "none", "--entrypoint", "sh",
			"-v", dir + ":/work", defaultBuildkitImage, "-c", script, "sh", "build", "--progress", "plain", "--frontend", "dockerfile.v0",
			"--local", "context=/work/src", "--local", "dockerfile=/work/src"}, args...)...).CombinedOutput()
		return string(log), err
	}
	if log, err := solve("--export-cache", strings.Replace(cacheExport, cacheOutMount, "/work/cache", 1)); err != nil {
		t.Fatalf("the first build: %v\n%s", err, log)
	}
	writeFile(t, filepath.Join(dir, "src/source"), "the second commit")
	index := filepath.Join(dir, "cache/index.json")
	whole, err := os.ReadFile(index)
	must(t, err)
	digest := regexp.MustCompile(`"digest": *"sha256:([0-9a-f]{64})"`)
	blob := func(name string) string { return filepath.Join(dir, "cache/blobs/sha256", name) }
	manifest := blob(digest.FindStringSubmatch(string(whole))[1])
	named, err := os.ReadFile(manifest)
	must(t, err)
	_, layers, _ := strings.Cut(string(named), `"layers"`)
	for _, tc := range []struct {
		name   string
		lose   func()
		cached bool // the platform's step is served from the layout
		fails  bool
	}{
		{"whole", func() {}, true, false},
		{"an index without its layers", func() { writeFile(t, index, heldLayerCache+"\n") }, false, false},
		{"an index of garbage", func() { writeFile(t, index, "\x00{garbage") }, false, false},
		{"an index that names nothing", func() { writeFile(t, index, `{"schemaVersion":2,"manifests":[]}`) }, false, false},
		{"a manifest of garbage", func() { writeFile(t, index, string(whole)); writeFile(t, manifest, "\x00{garbage") }, false, false},
		{"a manifest that is gone", func() { must(t, os.Remove(manifest)) }, false, false},
		{"layers that are gone", func() {
			writeFile(t, manifest, string(named))
			for _, layer := range digest.FindAllStringSubmatch(layers, -1) {
				must(t, os.Remove(blob(layer[1])))
			}
		}, true, true},
	} {
		tc.lose()
		log, err := solve("--import-cache", "type=local,src=/work/cache")
		if (err != nil) != tc.fails || strings.Contains(log, " CACHED\n") != tc.cached {
			t.Errorf("%s: err=%v, want a failure: %t, a cached step: %t\n%s", tc.name, err, tc.fails, tc.cached, log)
		}
	}
}
