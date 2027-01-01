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
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/types/renderlog"
)

var otpSourceChecksum = regexp.MustCompile(`(?:^|[\t ;&])OTP_DOWNLOAD_SHA256="([a-f0-9]{64})"(?:[\t ;&]|$)`)

func pinCommonNativePrimary(ctx context.Context, exact ExactImageResolver, runtime string, choice NativeChoice) (NativeChoice, error) {
	var history []string
	var err error
	choice.imageEnv, history, err = exact.ImageMetadata(ctx, choice.Image)
	if err != nil {
		return NativeChoice{}, fmt.Errorf("read selected native primary environment: %w", err)
	}
	if runtime != nativeElixirRuntime {
		return commonNativeRuntimeChoice(ctx, exact, runtime, choice)
	}
	suite, err := nativeDebianSuite(history)
	if err != nil {
		return NativeChoice{}, err
	}
	// The Erlang of an official image on the common base's own Debian runs there,
	// so a build takes that image whole unless bex pins it and has the small ones.
	if suite == commonDebian && shippedTools(choice.Image) == "" {
		return choice, nil
	}
	otp, err := commonImageVariable(choice.imageEnv, "OTP_VERSION")
	if err != nil || !otpRelease.MatchString(otp) {
		return NativeChoice{}, fmt.Errorf("selected Elixir has no valid exact OTP environment")
	}
	if choice.otp != "" && !slices.Equal(otpParts(choice.otp), otpParts(otp)) {
		return NativeChoice{}, fmt.Errorf("selected exact OTP differs from its verified environment")
	}
	if choice.elixirImage == "" {
		version, err := commonImageVariable(choice.imageEnv, "ELIXIR_VERSION")
		if err != nil || !fullVersion.MatchString(strings.TrimPrefix(version, "v")) {
			return NativeChoice{}, fmt.Errorf("selected Elixir has no valid release environment")
		}
		choice.elixirImage = choice.Image
		choice.elixirVersion = strings.TrimPrefix(version, "v")
	}
	choice.commonOTP = otp
	if choice.primaryImage = shippedErlang(otp); choice.primaryImage != "" {
		return choice, nil
	}
	checksum, err := commonOTPSourceChecksum(history)
	if err != nil {
		return NativeChoice{}, err
	}
	// BuildKit caches this immutable common-base/version/checksum tuple. No
	// apt operation, moving release, or new unavailable-version result.
	choice.primaryImage = "bex-otp-bookworm"
	choice.primaryStage = "FROM " + nativeCommonBase + " AS bex-otp-bookworm\n" + erlangCompileStep(choice.Image, otp, checksum) + "\n"
	return choice, nil
}

// erlangCompileStep compiles an Erlang/OTP release from its source in the build
// itself, and compares it with the official image's applications, drivers and
// headers, so that a service loses none of them. hexpm's Bookworm builds of a
// release save no time here: they have no wx driver and no application's
// sources, so none passes (docs/ADR060 D7, w8-routine/m1007).
func erlangCompileStep(official, otp, checksum string) string {
	return "RUN --mount=type=bind,from=" + official + ",source=/usr/local/lib/erlang,target=/opt/bex-otp-reference,readonly " +
		"echo '" + erlangCompileOpening + otp + " from source, which takes about 5 minutes...' && " +
		"/usr/libexec/bex-native/build-otp " + otp + " " + checksum
}

// erlangCompileOpening starts the line a build's log gets when the build starts
// to compile its Erlang, minutes in which nothing else reaches the log. The step
// prints it, so a build that finds the result in its layer cache does not, and
// nativeLogDisplay lets it through. Render's line for a runtime it installs
// reads `==> Installing Python version 3.13.7...`; none is on record for Erlang.
var erlangCompileOpening = renderlog.Plain.Line("Installing Erlang version ")

func commonImageVariable(env []string, key string) (string, error) {
	value := ""
	found := false
	for _, entry := range env {
		if candidate, ok := strings.CutPrefix(entry, key+"="); ok {
			if found || candidate == "" {
				return "", fmt.Errorf("ambiguous image environment %s", key)
			}
			value, found = candidate, true
		}
	}
	if !found {
		return "", fmt.Errorf("image environment lacks %s", key)
	}
	return value, nil
}

func commonOTPSourceChecksum(history []string) (string, error) {
	if _, err := nativeDebianSuite(history); err != nil {
		return "", err
	}
	checksum := ""
	for _, entry := range history {
		for _, match := range otpSourceChecksum.FindAllStringSubmatch(entry, -1) {
			if checksum != "" {
				return "", fmt.Errorf("ambiguous exact OTP source checksum")
			}
			if !strings.Contains(entry, `OTP_DOWNLOAD_URL="https://github.com/erlang/otp/releases/download/OTP-${OTP_VERSION}/otp_src_${OTP_VERSION}.tar.gz"`) {
				return "", fmt.Errorf("OTP source checksum is not bound to the official release URL")
			}
			checksum = match[1]
		}
	}
	if checksum == "" {
		return "", fmt.Errorf("selected OTP image lacks a verified source checksum")
	}
	return checksum, nil
}

func commonErlangToolLines(choice NativeChoice) string {
	if choice.commonOTP == "" {
		return ""
	}
	// Every official image of a release that bex has compiled has its rebar and
	// rebar3: a service on 28.5 has the 1.19 line's, as no erlang:28.5 is pinned.
	tools := cmp.Or(shippedTools(choice.Image), shippedRelease(choice.commonOTP).Tools, choice.Image)
	return "COPY --link --from=" + tools + " /usr/local/bin/rebar /usr/local/bin/rebar\n" +
		"COPY --link --from=" + tools + " /usr/local/bin/rebar3 /usr/local/bin/rebar3\n" +
		"RUN --network=none erl -noshell -eval '{ok,B}=file:read_file(filename:join([code:root_dir(),\"releases\",erlang:system_info(otp_release),\"OTP_VERSION\"])), \"" + choice.commonOTP + "\"=string:trim(binary_to_list(B)), halt(0).' && rebar --version && rebar3 --version\n"
}
