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
		held, ok := nativeImages()[digest]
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

// Two production builds failed on 2026-12-31 because Docker Hub refused to say
// what bex's own pinned images hold (w8-routine/610).
func TestReviewedVersionsResolveWhileDockerHubRefuses(t *testing.T) {
	for name, tc := range map[string]struct {
		options Options
		env     map[string]string
		image   string
	}{
		"node":           {Options{Runtime: nativeNodeRuntime}, nil, "node:"},
		"static site":    {Options{Runtime: nativeNodeRuntime, StaticSite: true}, nil, "node:"},
		"ruby":           {Options{Runtime: nativeRubyRuntime}, nil, "ruby:"},
		"go":             {Options{Runtime: "go"}, nil, "golang:"},
		"rust":           {Options{Runtime: nativeRustRuntime}, nil, "rust:"},
		"a Node line":    {Options{Runtime: nativeNodeRuntime}, map[string]string{"NODE_VERSION": "22"}, "node:22-bookworm@"},
		"a Python line":  {Options{Runtime: nativePythonRuntime}, map[string]string{"PYTHON_VERSION": "3.13"}, "python:3.13-bookworm@"},
		"an Elixir line": {Options{Runtime: nativeElixirRuntime}, map[string]string{"ELIXIR_VERSION": "1.17"}, "elixir:1.17@"},
	} {
		t.Run(name, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime, o.StaticSite = tc.options.Runtime, tc.options.StaticSite
			bundle, dockerfile, source := writeResolveFixture(t, o, tc.env, nil)
			exact, asked := refusingDockerHub(t)
			created := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
			choices, err := ResolveNativeBuildExact(t.Context(), exact, created, o.Runtime, bundle, dockerfile, source, "")
			if err != nil || len(asked()) != 0 {
				t.Fatalf("resolved with %v after asking %v", err, asked())
			}
			if !strings.HasPrefix(choices[0].Image, tc.image) {
				t.Fatalf("resolved to %s, want %s", choices[0].Image, tc.image)
			}
			resolved, err := os.ReadFile(dockerfile)
			must(t, err)
			if !strings.Contains(string(resolved), "COPY --link --from="+choices[0].Image+" /usr/local/ /usr/local/\n") {
				t.Fatalf("the Dockerfile does not copy %s:\n%s", choices[0].Image, resolved)
			}
		})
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
