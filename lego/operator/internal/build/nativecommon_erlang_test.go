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
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/registry"
)

func commonOTPSyntheticHistory(suite string) []string {
	return []string{"# debian.sh --arch 'amd64' out/ '" + suite + "' '@1793059200'", `RUN /bin/sh -c set -xe && OTP_DOWNLOAD_URL="https://github.com/erlang/otp/releases/download/OTP-${OTP_VERSION}/otp_src_${OTP_VERSION}.tar.gz" && OTP_DOWNLOAD_SHA256="` + strings.Repeat("a", 64) + `" && curl -fSL -o otp-src.tar.gz "$OTP_DOWNLOAD_URL"`}
}

// uncompiledOTP is an Erlang/OTP release that bex has not compiled and never
// will, because the Erlang project has no such release.
const uncompiledOTP = "29.99.1"

// An Erlang/OTP release bex has not compiled is compiled in the build, from the
// source its official image was compiled from, and the log says so first
// (w8-routine/m1007). Nothing else of the selection changes.
func TestCommonElixirKeepsExactOTPAndFullRuntimeFeatures(t *testing.T) {
	original := nativeCommonBase
	t.Cleanup(func() { nativeCommonBase = original })
	nativeCommonBase = commonFixtureImage
	for _, tc := range []struct{ line, elixir, otp string }{{"1.19", "1.19.99", "28.99"}, {"1.20", "1.20.99", uncompiledOTP}} {
		t.Run(tc.elixir+"/"+tc.otp, func(t *testing.T) {
			env := map[string]string{"ELIXIR_VERSION": tc.line}
			reviewed, err := ResolveNativeVersion(nativeElixirRuntime, env, files(nil))
			must(t, err)
			fake := &fakeExact{digests: map[string]string{}, envByImage: map[string]fakeExactMetadata{}}
			sourceEnv := []string{"OTP_VERSION=" + tc.otp, "ELIXIR_VERSION=v" + tc.elixir, "REBAR_VERSION=2.6.4", "REBAR3_VERSION=3.27.0", "PATH=/usr/local/bin:/usr/bin"}
			fake.envByImage[reviewed.Image] = fakeExactMetadata{sourceEnv, commonOTPSyntheticHistory("trixie")}
			nodeLine, _ := nativeToolchains[nativeNodeRuntime].find("24")
			fake.envByImage[nodeLine.image] = fakeExactMetadata{env: []string{"NODE_VERSION=" + nodeLine.version, "PATH=/usr/local/bin:/usr/bin"}}
			choices, recipe := resolveExact(t, fake, nativeElixirRuntime, env, nil)
			choice := choices[0]
			if choice.Image != reviewed.Image || choice.Line != tc.line || choice.commonOTP != tc.otp {
				t.Fatalf("selected version was changed: %+v", choice)
			}
			tools := shippedTools(reviewed.Image)
			for _, want := range []string{
				"FROM " + commonFixtureImage + " AS bex-otp-bookworm\n" +
					"RUN --mount=type=bind,from=" + reviewed.Image + ",source=/usr/local/lib/erlang,target=/opt/bex-otp-reference,readonly " +
					"echo '==> Installing Erlang version " + tc.otp + " from source, which takes about 5 minutes...' && " +
					"/usr/libexec/bex-native/build-otp " + tc.otp + " " + strings.Repeat("a", 64) + "\n",
				"COPY --link --from=bex-otp-bookworm /usr/local/ /usr/local/\n",
				"COPY --link --from=" + tools + " /usr/local/lib/elixir /usr/local/lib/elixir\n",
				"COPY --link --from=" + tools + " /usr/local/bin/rebar3 /usr/local/bin/rebar3\n",
				"COPY --link --from=" + tools + " /usr/local/bin/rebar /usr/local/bin/rebar\n",
				"ENV OTP_VERSION=\"" + tc.otp + "\"", "ENV LANG=C.UTF-8 ELIXIR_VERSION=v" + tc.elixir,
			} {
				if !strings.Contains(recipe, want) {
					t.Fatalf("missing exact/common runtime component %q:\n%s", want, recipe)
				}
			}
			assertElixirAssemblyOrder(t, recipe, "bex-otp-bookworm")
			if strings.Contains(recipe, "apt-get") {
				t.Fatal("OTP compatibility installed tenant apt packages")
			}
		})
	}
}

// assertElixirAssemblyOrder fails unless a recipe on commonFixtureImage copies
// Erlang from primary, then its tools, then Node.js.
func assertElixirAssemblyOrder(t *testing.T, recipe, primary string) {
	t.Helper()
	final := strings.Index(recipe, "\nFROM "+commonFixtureImage+"\n")
	erlang := strings.Index(recipe, "COPY --link --from="+primary+" /usr/local/ /usr/local/\n")
	rebar := strings.Index(recipe, " /usr/local/bin/rebar3 /usr/local/bin/rebar3")
	node := strings.Index(recipe, " /usr/local/bin/node /usr/local/bin/node")
	elixir := strings.Index(recipe, " /usr/local/lib/elixir /usr/local/lib/elixir")
	if final < 0 || erlang < final || rebar < erlang || node < rebar || elixir < erlang {
		t.Fatalf("primary/tool/companion order lost:\n%s", recipe)
	}
}

// preparedElixirs are the exact Elixir releases whose own official image is on
// Debian 13 and that no line is on any more, with the Erlang/OTP of that image:
// every one Docker Hub has (w8-routine/626, w8-routine/628).
var preparedElixirs = map[string]string{
	"1.18.4": "28.5.0.8",
	"1.19.4": "28.3.1", "1.19.5": "28.5.0.6", "1.19.6": "28.5.0.8",
	"1.20.0": "29.0.1", "1.20.1": "29.0.3", "1.20.2": "29.0.5", "1.20.3": "29.0.5", "1.20.4": "29.1.2",
}

// preparedErlangs are the releases that an ERLANG_VERSION of a minor selects
// from 28.3 on, the form of Render's version page, with an Elixir that supports
// each: the newest official release of every minor there is (read on Docker Hub
// 2027-01-01, w8-routine/630). Older releases are on Debian 12.
var preparedErlangs = []struct{ elixir, minor, otp string }{
	{"1.18.6", "28.3", "28.3.3"}, {"1.19.7", "28.4", "28.4.2"}, {"1.20.5", "28.5", "28.5.0.11"},
	{"1.20.5", "29.0", "29.0.6"}, {"1.20.5", "29.1", "29.1.3"}, {"1.20.5", "29.2", "29.2.1"},
}

// No service on a reviewed Elixir line, on an exact Elixir release or on a minor
// of Erlang/OTP compiles Erlang in its build (w8-routine/m1007, w8-routine/626,
// w8-routine/628), or pulls an official image, which is 620 to 690 MB, for the
// few it takes of one (w8-routine/634): bex has compiled the Erlang, and has the
// rest in an image of its own. A line that moves to another Erlang/OTP release
// has to bring its own.
func TestReviewedElixirNeverCompilesErlang(t *testing.T) {
	type request struct {
		env map[string]string
		otp string // "" for a line, whose image says it
	}
	requests := map[string]request{}
	for _, line := range nativeToolchains[nativeElixirRuntime].lines {
		env, _ := nativeLineSignal(nativeElixirRuntime, line.line)
		requests[line.line] = request{env: env}
	}
	fake := &fakeExact{digests: map[string]string{}, envByImage: map[string]fakeExactMetadata{}}
	for _, image := range nativeImages().byDigest {
		fake.envByImage[image.Image] = fakeExactMetadata{image.Env, image.History}
	}
	// An exact release runs on its own official image, with the Erlang/OTP of
	// its day.
	for version, otp := range preparedElixirs {
		_, fake.digests["elixir:"+version], _ = strings.Cut(shippedImageOf(t, "elixir:"+version).Image, "@")
		requests[version] = request{map[string]string{"ELIXIR_VERSION": version}, otp}
	}
	// A minor of Erlang/OTP runs on the official image of its release.
	for _, tc := range preparedErlangs {
		image := "erlang:" + otpTag(tc.otp)
		fake.digests[image], fake.digests[hexpmElixirRepo+":"+tc.elixir+"-erlang-"+tc.otp+"-debian-trixie-20261218"] = exactDigest, otherDigest
		fake.envByImage[image+"@"+exactDigest] = fakeExactMetadata{[]string{"OTP_VERSION=" + tc.otp, "PATH=/usr/local/bin:/usr/bin"}, commonOTPSyntheticHistory("trixie")}
		requests[tc.elixir+" on "+tc.minor] = request{map[string]string{"ELIXIR_VERSION": tc.elixir, "ERLANG_VERSION": tc.minor}, tc.otp}
	}
	// Render's default pair has an Elixir of hexpm's.
	for _, ref := range []string{"erlang:28.0.2.0", hexpmElixirRepo + ":" + defaultOTPElixir} {
		_, fake.digests[ref], _ = strings.Cut(shippedImageOf(t, ref).Image, "@")
	}
	requests["Render's default pair"] = request{map[string]string{"ELIXIR_VERSION": "1.18.4", "ERLANG_VERSION": "28.0.2"}, "28.0.2"}
	for name, request := range requests {
		t.Run(name, func(t *testing.T) {
			choices, recipe := resolveExact(t, fake, nativeElixirRuntime, request.env, nil)
			if strings.Contains(recipe, "build-otp") || strings.Contains(recipe, "Installing Erlang") {
				ref, _, _ := strings.Cut(choices[0].Image, "@")
				t.Fatalf("the build compiles Erlang/OTP %s: run `gh workflow run native-image-copies.yml -f image=%s@<its digest>`, pin it in "+
					"toolchain-freshness.json, then run `python3 scripts/lib/toolchain-freshness.py native-images`:\n%s", choices[0].commonOTP, ref, recipe)
			}
			primary := shippedErlang(choices[0].commonOTP)
			if !strings.HasPrefix(primary, "ghcr.io/bex-co/bex-cnb-run:otp-"+choices[0].commonOTP+"-bookworm@") {
				t.Fatalf("the Erlang/OTP %q of %s is %q", choices[0].commonOTP, choices[0].Image, primary)
			}
			if request.otp != "" && choices[0].commonOTP != request.otp {
				t.Errorf("runs on Erlang/OTP %s, want %s", choices[0].commonOTP, request.otp)
			}
			if strings.Contains(recipe, choices[0].Image) {
				t.Errorf("the build pulls %s whole:\n%s", choices[0].Image, recipe)
			}
			tools := cmp.Or(shippedTools(choices[0].Image), shippedRelease(choices[0].commonOTP).Tools)
			for _, want := range []string{"COPY --link --from=" + primary + " /usr/lib/os-release /opt/bex-primary-os-release\n",
				"COPY --link --from=" + primary + " /usr/local/ /usr/local/\n",
				"COPY --link --from=" + tools + " /usr/local/bin/rebar /usr/local/bin/rebar\n",
				"COPY --link --from=" + tools + " /usr/local/bin/rebar3 /usr/local/bin/rebar3\n",
				"COPY --link --from=" + cmp.Or(shippedTools(choices[0].elixirImage), choices[0].elixirImage) + " /usr/local/lib/elixir /usr/local/lib/elixir\n",
				// The image's own check of the release it got stays.
				`"` + choices[0].commonOTP + `"=string:trim(`} {
				if !strings.Contains(recipe, want) {
					t.Errorf("the recipe lacks %q:\n%s", want, recipe)
				}
			}
		})
	}
}

// shippedImageOf is what native-images.json holds of repo:tag.
func shippedImageOf(t *testing.T, ref string) nativeImage {
	t.Helper()
	image, ok := nativeImages().byDigest[nativeImages().digests[ref]]
	if !ok {
		t.Fatalf("native-images.json does not hold %s", ref)
	}
	return image
}

// The Erlang images are linux/amd64's, as are those of an official image's
// tools, so a cluster of another platform compiles its own Erlang and takes the
// tools from the official image.
func TestCompiledErlangIsLinuxAMD64Alone(t *testing.T) {
	t.Cleanup(func() { registry.SetHostingPlatform(registry.DefaultPlatform) })
	if shippedErlang("28.3.3") == "" || shippedErlang(uncompiledOTP) != "" {
		t.Fatalf("28.3.3 is %q and %s %q", shippedErlang("28.3.3"), uncompiledOTP, shippedErlang(uncompiledOTP))
	}
	line, _ := nativeToolchains[nativeElixirRuntime].find("1.20")
	if shippedTools(line.image) == "" || shippedTools("elixir:1.20@"+exactDigest) != "" {
		t.Fatalf("the tools of %s are %q", line.image, shippedTools(line.image))
	}
	registry.SetHostingPlatform(registry.Platform{OS: "linux", Architecture: "arm64"})
	if got := shippedErlang("28.3.3") + shippedTools(line.image); got != "" {
		t.Fatalf("linux/arm64 was given %s", got)
	}
}

func TestCommonBookwormExactOTP280NeedsNoReplacement(t *testing.T) {
	original := nativeCommonBase
	t.Cleanup(func() { nativeCommonBase = original })
	nativeCommonBase = commonFixtureImage
	tag := "1.18.4-erlang-28.0-debian-bookworm-20260610"
	image := "erlang:28.0.0.0@" + exactDigest
	fake := &fakeExact{digests: map[string]string{"erlang:28.0.0.0": exactDigest, hexpmElixirRepo + ":" + tag: otherDigest}, envByImage: map[string]fakeExactMetadata{image: {[]string{"OTP_VERSION=28.0", "PATH=/usr/local/bin:/usr/bin"}, commonOTPSyntheticHistory("bookworm")}}}
	nodeLine, _ := nativeToolchains[nativeNodeRuntime].find("24")
	fake.envByImage[nodeLine.image] = fakeExactMetadata{env: []string{"NODE_VERSION=" + nodeLine.version, "PATH=/usr/local/bin:/usr/bin"}}
	o := nativeOptions()
	o.Runtime = nativeElixirRuntime
	bundle, path, source := writeResolveFixture(t, o, map[string]string{"ELIXIR_VERSION": "1.18.4", "ERLANG_VERSION": "28.0"}, nil)
	choices, err := ResolveNativeBuildExact(context.Background(), fake, time.Time{}, o.Runtime, bundle, path, source, "")
	must(t, err)
	raw, err := os.ReadFile(path)
	must(t, err)
	recipe := string(raw)
	if choices[0].Image != image || choices[0].otp != "28.0" || strings.Contains(recipe, "bex-otp-bookworm") || !strings.Contains(recipe, "COPY --link --from="+image+" /usr/local/ /usr/local/\n") {
		t.Fatalf("existing exact Bookworm OTP changed:\n%s", recipe)
	}
}

func TestCommonOTPSourceChecksumRequiresOneBoundedOfficialSource(t *testing.T) {
	good := commonOTPSyntheticHistory("trixie")
	if got, err := commonOTPSourceChecksum(good); err != nil || got != strings.Repeat("a", 64) {
		t.Fatalf("good source: %q %v", got, err)
	}
	for name, history := range map[string][]string{
		"missing": good[:1], "duplicate": append(append([]string{}, good...), good[1]),
		"other host": {good[0], strings.Replace(good[1], "github.com/erlang/otp", "example.invalid/otp", 1)},
		"bad hash":   {good[0], strings.Replace(good[1], strings.Repeat("a", 64), "not-a-digest", 1)},
		"oversize":   {good[0], good[1] + strings.Repeat("x", 65<<10)},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := commonOTPSourceChecksum(history); err == nil {
				t.Fatal("invalid/ambiguous source checksum accepted")
			}
		})
	}
}
