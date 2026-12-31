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
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/registry"
	"github.com/bex-co/bex/lego/types/toolchains"
)

// TestReviewedImagesShipTheirMetadata: a pin that moves without its entry would
// send every build of that runtime back to Docker Hub.
func TestReviewedImagesShipTheirMetadata(t *testing.T) {
	pinned := []string{toolchains.SessionBake.Image}
	for _, toolchain := range nativeToolchains {
		for _, line := range toolchain.lines {
			pinned = append(pinned, line.image)
		}
	}
	for image := range nativeRuntimeArtifacts {
		pinned = append(pinned, image)
	}
	for _, image := range pinned {
		_, digest, _ := strings.Cut(image, "@")
		held, ok := nativeImages().byDigest[digest]
		if !ok || held.Image != image || len(held.Env) == 0 || len(held.History) == 0 {
			t.Errorf("native-images.json does not say what %s holds: run `python3 scripts/lib/toolchain-freshness.py native-images`", image)
		}
	}
}

// refusingDockerHub is a resolver whose registry answers every request as
// Docker Hub does once the address has used up its anonymous quota. asked
// lists what it was sent.
func refusingDockerHub(t *testing.T) (resolver *DockerHubResolver, asked func() []string) {
	t.Helper()
	var mu sync.Mutex
	var requests []string
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		requests = append(requests, r.Method+" "+r.URL.String())
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	t.Cleanup(server.Close)
	resolver = &DockerHubResolver{Client: server.Client(), AuthURL: server.URL + "/token",
		RegistryURL: server.URL, HubURL: server.URL, NodeDistURL: server.URL + "/dist"}
	return resolver, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(requests)
	}
}

// resolveRefused runs the resolve phase for o, a service created at created,
// against a Docker Hub that refuses everything, and fails unless it needs none.
func resolveRefused(t *testing.T, o Options, created time.Time, env, files map[string]string) (choices []NativeChoice, dockerfile string) {
	t.Helper()
	bundle, path, source := writeResolveFixture(t, o, env, files)
	exact, asked := refusingDockerHub(t)
	choices, err := ResolveNativeBuildExact(t.Context(), exact, created, o.Runtime, bundle, path, source, "")
	if err != nil || len(asked()) != 0 {
		t.Fatalf("resolved with %v after asking %v; pin the image in toolchain-freshness.json, then run "+
			"`python3 scripts/lib/toolchain-freshness.py native-images`", err, asked())
	}
	resolved, err := os.ReadFile(path)
	must(t, err)
	return choices, string(resolved)
}

// Two production builds failed on 2026-12-31 because Docker Hub refused to say
// what bex's own pinned images hold (w8-routine/610).
func TestReviewedLinesResolveWhileDockerHubRefuses(t *testing.T) {
	for runtime, toolchain := range nativeToolchains {
		for _, line := range toolchain.lines {
			t.Run(runtime+" "+line.line, func(t *testing.T) {
				o := nativeOptions()
				o.Runtime = runtime
				env, files := nativeLineSignal(runtime, line.line)
				choices, dockerfile := resolveRefused(t, o, time.Time{}, env, files)
				if choices[0].Image != line.image || !strings.Contains(dockerfile, cmp.Or(nativeRuntimeArtifacts[line.image], line.image)) {
					t.Fatalf("resolved to %s, want %s:\n%s", choices[0].Image, line.image, dockerfile)
				}
			})
		}
	}
}

// A service with no version setting builds on Render's default for the day it
// was created. Each step of each table has its image pinned, so no such build
// asks Docker Hub anything, and none lands on another patch because it was
// refused (w8-routine/m1004).
func TestEveryDatedDefaultResolvesWhileDockerHubRefuses(t *testing.T) {
	tables := map[string][]toolchains.DatedDefault{
		"Node.js": exactDefaults[nativeNodeRuntime], "Ruby": exactDefaults[nativeRubyRuntime],
		"Elixir": exactDefaults[nativeElixirRuntime], "Erlang": erlangDefaults,
		"Python": toolchains.PythonDefaults, "Bun": bunDefaults,
	}
	// bex's first service could be created on 2026-06-05.
	dates := []time.Time{time.Date(2026, time.June, 5, 0, 0, 0, 0, time.UTC)}
	for _, steps := range tables {
		for _, step := range steps {
			dates = append(dates, step.From)
		}
	}
	names := map[string][]string{
		nativeNodeRuntime: {"Node.js", "Bun"}, nativePythonRuntime: {"Python", "Node.js"}, nativeRubyRuntime: {"Ruby", "Node.js"},
		nativeElixirRuntime: {"Erlang", "Elixir", "Node.js"}, "go": {"Node.js"}, nativeRustRuntime: {"Node.js"},
	}
	for runtime := range nativeToolchains {
		for _, created := range dates {
			t.Run(runtime+" "+created.Format(time.DateOnly), func(t *testing.T) {
				o := nativeOptions()
				o.Runtime = runtime
				var files map[string]string
				if runtime == nativeNodeRuntime {
					files = map[string]string{"bun.lock": "{}"} // names no version, so Bun's default
				}
				choices, _ := resolveRefused(t, o, created, nil, files)
				var log strings.Builder
				for _, choice := range choices {
					log.WriteString(shown(choice.Narration()) + "\n")
				}
				for _, name := range names[runtime] {
					want := toolchains.DatedDefaultAt(tables[name], created)
					if want == "" {
						continue // before Render's first step, the line's reviewed patch
					}
					if name == "Erlang" {
						want = otpName(want)
					}
					if line := "Using " + name + " version " + want + " (default)"; !strings.Contains(log.String(), line) {
						t.Errorf("the log has no %q:\n%s", line, log.String())
					}
				}
			})
		}
	}
	o := nativeOptions()
	o.StaticSite = true
	resolveRefused(t, o, dates[0], nil, nil)
}

// A service that names a pinned default's version gets its image too, and the
// listing of a release whose build bex pins is that build. A listing of
// releases still asks.
func TestPinnedImagesAnswerForTheirTags(t *testing.T) {
	exact, asked := refusingDockerHub(t)
	pinned := nativeImages().digests["node:24.22.1-bookworm"]
	if digest, ok, err := exact.ResolveTag(t.Context(), nativeNodeRuntime, "24.22.1-bookworm"); err != nil || !ok || digest != pinned || !digestPattern.MatchString(digest) {
		t.Errorf("ResolveTag = %q %v %v, want %q", digest, ok, err, pinned)
	}
	if tags, err := exact.ListTags(t.Context(), hexpmElixirRepo, "1.18.4-erlang-28.0.2-debian-"); err != nil || len(tags) != 1 {
		t.Errorf("ListTags of the pinned build = %v %v", tags, err)
	}
	if len(asked()) != 0 {
		t.Errorf("asked %v", asked())
	}
	for _, listing := range [][2]string{{nativeNodeRuntime, "24."}, {hexpmElixirRepo, "1.18.4-erlang-28.0.3-debian-"}} {
		before := len(asked())
		if tags, err := exact.ListTags(t.Context(), listing[0], listing[1]); err == nil || len(asked()) == before {
			t.Errorf("ListTags(%v) = %v without asking", listing, tags)
		}
	}
}

// The file describes linux/amd64 images, so a cluster of another platform reads
// its own from the registry.
func TestShippedMetadataIsLinuxAMD64Alone(t *testing.T) {
	image := nativeToolchains[nativeNodeRuntime].defaultImage()
	pause := imageMetadataRetryPause
	imageMetadataRetryPause = time.Millisecond
	t.Cleanup(func() {
		imageMetadataRetryPause = pause
		registry.SetHostingPlatform(registry.DefaultPlatform)
	})
	exact, asked := refusingDockerHub(t)
	env, history, err := exact.ImageMetadata(t.Context(), image)
	if err != nil || len(asked()) != 0 {
		t.Fatalf("on linux/amd64: %v after asking %v", err, asked())
	}
	// Each caller has a copy of its own.
	env[0], history[0] = "another caller", "another caller"
	if env, history, err = exact.ImageMetadata(t.Context(), image); err != nil || env[0] == "another caller" || history[0] == "another caller" {
		t.Fatalf("shared mutable metadata: %v %v %v", env, history, err)
	}
	registry.SetHostingPlatform(registry.Platform{OS: "linux", Architecture: "arm64"})
	if _, _, err := exact.ImageMetadata(t.Context(), image); err == nil || len(asked()) == 0 {
		t.Fatalf("on linux/arm64: %v after asking %v, want the registry's answer", err, asked())
	}
}
