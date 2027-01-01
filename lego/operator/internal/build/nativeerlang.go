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
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/bex-co/bex/lego/types/toolchains"
)

// Exact Erlang/OTP (w8/197). Render installs the Erlang/OTP release a service
// pins with ERLANG_VERSION (28.3), not just its major. The official elixir
// images carry whatever OTP of the major they were built on, so an exact
// release builds on two other images, both pinned by digest for the build:
//
//   - the official erlang image of that release, which is the official elixir
//     image's own base (the same Debian buildpack-deps toolchain, OTP and
//     rebar3 under /usr/local), and
//   - Elixir's tree from an image of hexpm's for the OTP major (hexpmElixir).
//
// When either is missing the build fails by name; it never builds on another
// OTP, and the log names the OTP the image installs. An Erlang/OTP major other
// than the line's (Elixir 1.18.4 on 27), and an Elixir no line carries (1.16.3,
// on the newest major it supports unless ERLANG_VERSION names one), build the
// same way (w8/373).

// hexpmElixirTag is a hexpm Debian build: <elixir>-erlang-<otp>-debian-<os>-<date>.
var hexpmElixirTag = regexp.MustCompile(`^\d+\.\d+\.\d+-erlang-\d+(?:\.\d+){1,3}-debian-[a-z]+-\d{8}(?:\.\d+)?$`)

// otpFourPart is an official erlang tag that names exactly one release.
var otpFourPart = regexp.MustCompile(`^\d+\.\d+\.\d+\.\d+$`)

// pinErlangVersion swaps an Elixir choice's image for the official erlang image
// of the OTP release the request selects, with Elixir from hexpm's build for that
// release's major.
func pinErlangVersion(ctx context.Context, exact ExactImageResolver, choice NativeChoice) (NativeChoice, error) {
	elixir := choice.Exact
	if elixir == "" {
		line, _ := nativeToolchains[nativeElixirRuntime].find(choice.Line)
		elixir = line.version
	}
	request, major := choice.erlang, otpParts(choice.erlang)[0]
	erlangImage, otp, err := officialErlang(ctx, exact, request)
	if err != nil {
		return NativeChoice{}, fmt.Errorf("look up Erlang/OTP %s: %w", request, err)
	}
	if erlangImage == "" {
		hint := ""
		if line, _ := nativeToolchains[nativeElixirRuntime].find(choice.Line); !choice.unreviewed && strconv.Itoa(major) == line.otp {
			hint = fmt.Sprintf(" (or %d for the line's own)", major)
		}
		return NativeChoice{}, &UnsupportedVersionError{Msg: fmt.Sprintf(
			"ERLANG_VERSION=%[1]s is not available: no published image carries Erlang/OTP %[1]s; set ERLANG_VERSION to %[2]s%[3]s",
			request, insteadOfErlang(ctx, exact, request), hint)}
	}
	elixirImage, err := hexpmElixir(ctx, exact, elixir, major)
	if err != nil {
		return NativeChoice{}, fmt.Errorf("look up Elixir %s on Erlang/OTP %s: %w", elixir, request, err)
	}
	if elixirImage == "" {
		newest := ""
		if !strings.Contains(choice.Source, "ERLANG_VERSION=") {
			newest = ", the newest it supports"
		}
		return NativeChoice{}, &UnsupportedVersionError{Msg: fmt.Sprintf(
			"%s is not available: no published image carries Elixir %s on Erlang/OTP %d%s; set ELIXIR_VERSION to a published Elixir release, or ERLANG_VERSION to another compatible release",
			toolchains.BoundedRequest(choice.Source), elixir, major, newest)}
	}
	choice.Image, choice.elixirImage = erlangImage, elixirImage
	choice.Line, choice.otp = elixir, otp
	return choice, nil
}

// officialErlang is the official erlang image of the OTP release a request
// selects, and that release; both are "" when there is none. A four-part release
// selects itself. Anything shorter, a minor (28.5) as a rule, selects the newest
// of its releases that bex has compiled for the common base, so that a patch
// published today costs no build the five minutes of a compile
// (w8-routine/630). Where bex has compiled none, it is the newest official one.
func officialErlang(ctx context.Context, exact ExactImageResolver, request string) (image, otp string, err error) {
	release := request
	if strings.Count(request, ".") != 3 {
		release = newestShippedErlang(request)
	}
	if release == "" {
		releases, err := erlangReleases(ctx, exact, otpName(request)+".")
		if err != nil {
			return "", "", err
		}
		releases = slices.DeleteFunc(releases, func(release string) bool { return !otpMatches(release, request) })
		if len(releases) == 0 {
			return "", "", nil
		}
		release = releases[len(releases)-1]
	}
	tag := otpTag(release)
	digest, found, err := exact.ResolveTag(ctx, erlangRepo, tag)
	if err != nil || !found {
		return "", "", err
	}
	return erlangRepo + ":" + tag + "@" + digest, otpName(release), nil
}

// erlangReleases is the Erlang/OTP releases with an official image whose
// four-part tags begin with prefix, oldest first.
func erlangReleases(ctx context.Context, exact ExactImageResolver, prefix string) ([]string, error) {
	tags, err := exact.ListTags(ctx, erlangRepo, prefix)
	if err != nil {
		return nil, err
	}
	releases := slices.DeleteFunc(tags, func(tag string) bool { return !otpFourPart.MatchString(tag) })
	slices.SortFunc(releases, compareOTP)
	return releases, nil
}

// insteadOfErlang is what a refusal says to set in place of a release that has
// no official image, as 32 of the 166 from Render's minimum to 29.2.1 have none
// (w8-routine/633): the next release of the major that has one, which for the
// last of a minor (28.4.3) is another minor's, or the newest when none follows.
// The refusal stands without it, so a listing that fails only leaves it unnamed.
func insteadOfErlang(ctx context.Context, exact ExactImageResolver, request string) string {
	major := otpParts(request)[0]
	releases, err := erlangReleases(ctx, exact, strconv.Itoa(major)+".")
	if err != nil || len(releases) == 0 {
		return fmt.Sprintf("another OTP %d release", major)
	}
	next := slices.IndexFunc(releases, func(release string) bool { return compareOTP(release, request) > 0 })
	if next < 0 {
		return fmt.Sprintf("%s, the newest OTP %d release available", otpName(releases[len(releases)-1]), major)
	}
	return otpName(releases[next]) + ", the next release available"
}

// hexpmElixir is an image of hexpm's with Elixir's build for an Erlang/OTP
// major, "" when there is none.
//
// Elixir is published once for each OTP major it supports, as the archive
// v<elixir>-otp-<major>.zip, whose checksum hex.pm's builds.txt gives. hexpm
// unpacks that archive into the image of every OTP release of the major, so each
// of them has the same Elixir, and the one for the very release a service runs on
// need not exist: since 2026 hexpm builds a new Elixir on a few releases of each
// major only (w8-routine/630).
//
// Elixir 1.18.5 and 1.18.6 support OTP 28 and have no archive for it. Elixir's
// own advice is the archive of the major before, which OTP runs unchanged: "you
// may use Elixir v1.18.4 precompiled for Erlang/OTP 27, as it is binary
// compatible with Erlang/OTP 28" (its v1.18 changelog). No older one is tried,
// and pairElixirOTP has refused every pair that Elixir does not support.
func hexpmElixir(ctx context.Context, exact ExactImageResolver, elixir string, major int) (string, error) {
	for _, built := range []int{major, major - 1} {
		tag, err := exact.FindTag(ctx, hexpmElixirRepo, fmt.Sprintf("%s-erlang-%d.", elixir, built), hexpmElixirTag)
		if err != nil {
			return "", err
		}
		if tag == "" {
			continue
		}
		digest, found, err := exact.ResolveTag(ctx, hexpmElixirRepo, tag)
		if err != nil {
			return "", err
		}
		if !found {
			return "", fmt.Errorf("%s:%s is listed and has no manifest", hexpmElixirRepo, tag)
		}
		return hexpmElixirRepo + ":" + tag + "@" + digest, nil
	}
	return "", nil
}

// pinDefaultErlang installs Render's default OTP under the default Elixir
// (w8/333) the way pinErlangVersion installs a requested one. It is a default,
// as an exact default patch is: when no image carries it or the registry cannot
// be read, the build keeps the default Elixir's own image, with the OTP that
// image was built on, and the log says so.
func pinDefaultErlang(ctx context.Context, exact ExactImageResolver, choice NativeChoice) NativeChoice {
	pinned, err := pinErlangVersion(ctx, exact, choice)
	if err == nil {
		return pinned
	}
	reason := err.Error()
	if _, unavailable := errors.AsType[*UnsupportedVersionError](err); unavailable {
		reason = "no published image carries it"
	}
	note := fmt.Sprintf("==> Could not install the default Erlang/OTP %s (%s); using the Erlang/OTP of the Elixir image", otpName(choice.erlang), reason)
	choice.erlang = ""
	choice = pinExactVersion(ctx, exact, choice)
	choice.note = strings.TrimSuffix(note+"\n"+choice.note, "\n")
	return choice
}

// otpName is how OTP names a release, without trailing zero parts past the
// minor (28.3.0 → 28.3), so every tag of the release and its patches begins
// with it.
func otpName(release string) string {
	parts := strings.Split(release, ".")
	for len(parts) > 2 && strings.Trim(parts[len(parts)-1], "0") == "" {
		parts = parts[:len(parts)-1]
	}
	return strings.Join(parts, ".")
}

// nativeElixirTreeLines installs Elixir on the erlang base exactly as the
// official elixir image does on its own: the tree in /usr/local/lib/elixir, its
// commands linked into /usr/local/bin, and the image's LANG and ELIXIR_VERSION.
func nativeElixirTreeLines(elixirImage, version string) string {
	return "COPY --link --from=" + cmp.Or(shippedTools(elixirImage), elixirImage) + " /usr/local/lib/elixir /usr/local/lib/elixir\n" +
		"RUN ln -s ../lib/elixir/bin/elixir ../lib/elixir/bin/elixirc ../lib/elixir/bin/iex ../lib/elixir/bin/mix /usr/local/bin/\n" +
		"ENV LANG=C.UTF-8 ELIXIR_VERSION=v" + version + "\n"
}

// otpParts is an OTP release's numbers, padded to four (28.3 → 28.3.0.0).
func otpParts(release string) []int {
	parts := []int{0, 0, 0, 0}
	for i, p := range strings.SplitN(release, ".", 4) {
		parts[i], _ = strconv.Atoi(p)
	}
	return parts
}

// compareOTP orders OTP releases, oldest first.
func compareOTP(a, b string) int { return slices.Compare(otpParts(a), otpParts(b)) }

// otpMatches reports whether release is the requested one or one of its
// patches: 28.3 matches 28.3, 28.3.1 and 28.3.3; 28.3.0 matches 28.3 and its
// maintenance patches (28.3.0.x), not 28.3.1.
func otpMatches(release, request string) bool {
	n := strings.Count(request, ".") + 1
	return slices.Equal(otpParts(release)[:n], otpParts(request)[:n])
}

// otpTag is the official erlang tag that names exactly one OTP release: the
// four-part one (28.3.3.0). The shorter tags (28.3, 28.3.3) follow the newest
// release beneath them.
func otpTag(release string) string {
	p := otpParts(release)
	return fmt.Sprintf("%d.%d.%d.%d", p[0], p[1], p[2], p[3])
}
