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
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	batchv1 "k8s.io/api/batch/v1"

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
	for _, line := range nativeBun.lines {
		pinned = append(pinned, line.image)
	}
	for image := range nativeRuntimeArtifacts {
		pinned = append(pinned, image)
	}
	for _, image := range pinned {
		_, digest, _ := strings.Cut(image, "@")
		held, ok := nativeImages().byDigest[digest]
		if !ok || held.Image != image || !strings.HasPrefix(held.Copy, "ghcr.io/bex-co/bex-cnb-run:") || !strings.HasSuffix(held.Copy, "@"+digest) ||
			len(held.Env) == 0 || len(held.History) == 0 {
			t.Errorf("native-images.json does not say what %s holds: run `python3 scripts/lib/toolchain-freshness.py native-images`", image)
		}
	}
}

// refusingDockerHub is a resolver whose registry answers every request as
// Docker Hub does once the address has used up its anonymous quota. asked
// lists what it was sent.
func refusingDockerHub(t *testing.T) (resolver *DockerHubResolver, asked func() []string) {
	hub := newFakeHub(t)
	return hub.resolver, hub.asked
}

// resolveRefused runs the resolve phase for o, a service created at created,
// as native-resolve does, against a Docker Hub that refuses everything. It fails
// unless the phase needs no answer and the Dockerfile no image of Docker Hub's,
// nor a whole one that bex has small images in place of.
func resolveRefused(t *testing.T, o Options, created time.Time, env, files map[string]string) (choices []NativeChoice, dockerfile string) {
	t.Helper()
	bundle, path, source := writeResolveFixture(t, o, env, files)
	exact, asked := refusingDockerHub(t)
	choices, err := ResolveNativeBuildExact(t.Context(), exact, created, o.Runtime, bundle, path, source, "")
	if err != nil || len(asked()) != 0 {
		t.Fatalf("resolved with %v after asking %v; pin the image in toolchain-freshness.json, then run "+
			"`python3 scripts/lib/toolchain-freshness.py native-images`", err, asked())
	}
	must(t, PullNativeImagesFromCopies(path))
	resolved, err := os.ReadFile(path)
	must(t, err)
	if images := dockerHubImages(string(resolved)); len(images) != 0 {
		t.Errorf("the build pulls %v from Docker Hub, which bex has no copy of: run native-image-copies.yml with each image and pin it in "+
			"toolchain-freshness.json, then run `python3 scripts/lib/toolchain-freshness.py native-images`", images)
	}
	for digest, image := range nativeImages().byDigest {
		if image.Tools != "" && strings.Contains(string(resolved), digest) {
			t.Errorf("the build pulls %s whole:\n%s", image.Image, resolved)
		}
	}
	return choices, string(resolved)
}

// dockerfileImage is every way a generated Dockerfile names an image, a stage
// of its own included.
var dockerfileImage = regexp.MustCompile(`(?m)(?:^# syntax=|^FROM |--from=|,from=)(\S+?)(?:,|\s|$)`)

// dockerHubImages are the images a Dockerfile takes from Docker Hub.
func dockerHubImages(dockerfile string) (images []string) {
	for _, m := range dockerfileImage.FindAllStringSubmatch(dockerfile, -1) {
		if strings.ContainsAny(m[1], ":@") && onDockerHub(m[1]) {
			images = append(images, m[1])
		}
	}
	return images
}

// onDockerHub reports whether an image reference names no other registry.
func onDockerHub(image string) bool {
	host, _, nested := strings.Cut(image, "/")
	return !nested || !strings.ContainsAny(host, ".:") || host == dockerHubHost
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
				if choices[0].Image != line.image || !strings.Contains(dockerfile, cmp.Or(nativeRuntimeArtifacts[line.image], shippedTools(line.image), copyOfImage(line.image))) {
					t.Fatalf("resolved to %s, want %s:\n%s", choices[0].Image, line.image, dockerfile)
				}
			})
		}
	}
	// So do the exact Elixir releases bex has prepared, each on its own image
	// and that image's Erlang/OTP (w8-routine/626).
	for version, otp := range preparedElixirs {
		t.Run("elixir "+version, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime = nativeElixirRuntime
			choices, _ := resolveRefused(t, o, time.Time{}, map[string]string{"ELIXIR_VERSION": version}, nil)
			if image := shippedImageOf(t, "elixir:"+version).Image; choices[0].Image != image || choices[0].commonOTP != otp {
				t.Fatalf("resolved to %s on Erlang/OTP %s, want %s on %s", choices[0].Image, choices[0].commonOTP, image, otp)
			}
		})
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

// A service that names a version bex pins an image of gets that image, and no
// look for a smaller one: the pin is what the nodes' ready copy holds
// (w33/050).
func TestANamedVersionWithAPinnedImageKeepsIt(t *testing.T) {
	named := 0
	for ref, digest := range nativeImages().digests {
		repo, tag, _ := strings.Cut(ref, ":")
		version, _, _ := strings.Cut(tag, "-")
		file := map[string]string{nativePythonRuntime: ".python-version", nativeNodeRuntime: ".nvmrc", nativeRubyRuntime: ".ruby-version"}[repo]
		if file == "" || !fullVersion.MatchString(version) {
			continue
		}
		named++
		t.Run(ref, func(t *testing.T) {
			o := nativeOptions()
			o.Runtime = repo
			choices, _ := resolveRefused(t, o, time.Time{}, nil, map[string]string{file: version})
			if want := ref + "@" + digest; choices[0].Image != want {
				t.Errorf("resolved to %s, want %s", choices[0].Image, want)
			}
		})
	}
	if named == 0 {
		t.Error("native-images.json pins no exact release")
	}
}

// A version bex has not reviewed keeps its official image, by the digest it was
// resolved to, beside copies of everything bex pins. The customer's own build
// command is theirs, whatever image it names.
func TestOnlyAnUnreviewedVersionIsPulledFromDockerHub(t *testing.T) {
	hub := newFakeHub(t)
	digest, served := serve(t, "3.11.9-bookworm", []string{"PYTHON_VERSION=3.11.9"})
	hub.answer = served
	o := nativeOptions()
	node := nativeToolchains[nativeNodeRuntime].defaultImage()
	o.Runtime, o.BuildCommand = nativePythonRuntime, "docker build --build-arg FROM="+node+" --cache-from="+node+" ."
	bundle, path, source := writeResolveFixture(t, o, map[string]string{"PYTHON_VERSION": "3.11.9"}, map[string]string{"bun.lock": "{}"})
	_, err := ResolveNativeBuildExact(t.Context(), hub.resolver, fakeHubEpoch, o.Runtime, bundle, path, source, o.BuildCommand)
	must(t, err)
	must(t, PullNativeImagesFromCopies(path))
	resolved, err := os.ReadFile(path)
	must(t, err)
	toolchain, rest, _ := strings.Cut(string(resolved), nativeSourceCopyLine+"\n")
	images := dockerHubImages(toolchain)
	slices.Sort(images)
	if want := "python:3.11.9-bookworm@" + digest; len(images) == 0 || !slices.Equal(slices.Compact(images), []string{want}) {
		t.Errorf("the toolchain takes %v from Docker Hub, want only %s", images, want)
	}
	if !strings.Contains(rest, "--build-arg FROM="+node+" --cache-from="+node) {
		t.Errorf("the build command changed:\n%s", rest)
	}
}

// Every image a build's pod itself starts from is bex's to pull too: a node
// that is added while Docker Hub refuses can still start a build.
func TestNoBuildPodStartsFromDockerHub(t *testing.T) {
	native, static, dockerfile, signed := cachedNativeOptions("https://github.com/example/app"), cachedNativeOptions("https://github.com/example/app"), s3CacheOpts(), s3CacheOpts()
	native.Runtime = nativePythonRuntime
	static.StaticSite, static.StaticPublishPath, static.StartCommand = true, "dist", ""
	signed.SignKeySecret = "signing"
	jobs := map[string]*batchv1.Job{"native": BuildJob(native, native.ImageRef()), "static": BuildJob(static, static.ImageRef()),
		"dockerfile": BuildJob(dockerfile, dockerfile.ImageRef()), "signed": BuildJob(signed, signed.ImageRef()),
		"registry cache": BuildJob(cacheOpts(), "example.test/build:1"), "buildpack source": kpackSourceJob(opts())}
	for name, job := range jobs {
		spec := job.Spec.Template.Spec
		for _, c := range slices.Concat(spec.InitContainers, spec.Containers) {
			// "bex:…" is the operator's own image, as these options have it.
			if onDockerHub(c.Image) && !strings.HasPrefix(c.Image, "bex:") {
				t.Errorf("%s: container %s starts from %s on Docker Hub: name bex's copy (native-image-copies.yml)", name, c.Name, c.Image)
			}
		}
	}
	if len(jobs["native"].Spec.Template.Spec.InitContainers) < 4 {
		t.Errorf("the native Job has %d init containers", len(jobs["native"].Spec.Template.Spec.InitContainers))
	}
}

// The pinned BuildKit, starting empty and with no way to Docker Hub, builds a
// default Node.js service and a static site.
func TestBuildKitBuildsADefaultServiceWithoutDockerHub(t *testing.T) {
	if os.Getenv("BEX_BUILDKIT_INTEGRATION") == "" {
		t.Skip("set BEX_BUILDKIT_INTEGRATION=1 to run against the pinned BuildKit image")
	}
	for name, static := range map[string]bool{"node": false, "static": true} {
		t.Run(name, func(t *testing.T) {
			o := nativeOptions()
			o.StaticSite, o.BuildEnv, o.RuntimeEnvSecret = static, nil, ""
			o.BuildCommand = "mkdir -p dist && node --version && yarn --version && ffmpeg -version | head -n 1 && cp index.html dist/"
			if static {
				o.StaticPublishPath, o.StartCommand = "dist", ""
			}
			bundle, dockerfile, source := writeResolveFixture(t, o, nil, map[string]string{"index.html": "hello"})
			exact, _ := refusingDockerHub(t)
			_, err := ResolveNativeBuildExact(t.Context(), exact, time.Now(), nativeNodeRuntime, bundle, dockerfile, source, o.BuildCommand)
			must(t, err)
			must(t, PullNativeImagesFromCopies(dockerfile))
			hosts := []string{"docker.io", "index.docker.io", "registry-1.docker.io", "auth.docker.io", "production.cloudflare.docker.com"}
			offline := "for h in " + strings.Join(hosts, " ") + `; do echo "127.0.0.1 $h" >> /etc/hosts; done
buildctl-daemonless.sh "$@"`
			log, err := exec.CommandContext(t.Context(), "docker", "run", "--rm", "--privileged", "--entrypoint", "sh",
				"-v", source+":"+sourceMount+":ro", "-v", filepath.Dir(dockerfile)+":/native:ro", defaultBuildkitImage,
				"-euc", offline, "sh", "build", "--progress=plain", "--frontend", "dockerfile.v0", "--local", "context="+sourceMount,
				"--local", "dockerfile=/native", "--secret", "id=render-env,src=/native/render-env",
				"--opt", "platform=linux/amd64").CombinedOutput() // the common base has no other platform
			if err != nil || !strings.Contains(string(log), " 1.22.22") || !strings.Contains(string(log), "ffmpeg version ") || strings.Contains(string(log), "docker.io/") {
				t.Fatalf("%v\n%s", err, log)
			}
		})
	}
}

// A service that names a pinned default's version gets its image too, and every
// Erlang/OTP 28 release gets its Elixir 1.18.4 from the build bex pins. A listing
// of releases still asks, as does the Elixir of a major with no pinned build.
func TestPinnedImagesAnswerForTheirTags(t *testing.T) {
	exact, asked := refusingDockerHub(t)
	pinned := nativeImages().digests["node:24.22.1-bookworm"]
	if digest, ok, err := exact.ResolveTag(t.Context(), nativeNodeRuntime, "24.22.1-bookworm"); err != nil || !ok || digest != pinned || !digestPattern.MatchString(digest) {
		t.Errorf("ResolveTag = %q %v %v, want %q", digest, ok, err, pinned)
	}
	if image, err := hexpmElixir(t.Context(), exact, "1.18.4", 28); err != nil || nativeImages().digests["hexpm/elixir:1.18.4-erlang-28.0.2-debian-trixie-20260610"] == "" ||
		image != "hexpm/elixir:1.18.4-erlang-28.0.2-debian-trixie-20260610@"+nativeImages().digests["hexpm/elixir:1.18.4-erlang-28.0.2-debian-trixie-20260610"] {
		t.Errorf("Elixir 1.18.4 for Erlang/OTP 28 = %q %v", image, err)
	}
	if len(asked()) != 0 {
		t.Errorf("asked %v", asked())
	}
	if tags, err := exact.ListTags(t.Context(), nativeNodeRuntime, "24."); err == nil || len(asked()) == 0 {
		t.Errorf("ListTags = %v without asking", tags)
	}
	before := len(asked())
	if tag, err := exact.FindTag(t.Context(), hexpmElixirRepo, "1.18.4-erlang-27.", hexpmElixirTag); err == nil || len(asked()) == before {
		t.Errorf("FindTag = %q without asking", tag)
	}
}

// The file describes linux/amd64 images, so a cluster of another platform reads
// its own from the registry.
func TestShippedMetadataIsLinuxAMD64Alone(t *testing.T) {
	image := nativeToolchains[nativeNodeRuntime].defaultImage()
	t.Cleanup(func() { registry.SetHostingPlatform(registry.DefaultPlatform) })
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
