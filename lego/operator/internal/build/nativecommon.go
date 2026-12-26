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
	"slices"
	"strings"
	"time"
)

func commonNativeRuntimeChoice(ctx context.Context, exact ExactImageResolver, runtime string, choice NativeChoice) (NativeChoice, error) {
	if artifact, ok := nativeRuntimeArtifacts[choice.Image]; ok {
		if err := validateNativeBase(artifact); err != nil {
			return NativeChoice{}, err
		}
		if !strings.HasPrefix(artifact, "ghcr.io/bex-co/bex-cnb-run@") {
			return NativeChoice{}, fmt.Errorf("runtime artifact is outside the reviewed public package")
		}
		choice.primaryImage = artifact
	}
	key, command := "", ""
	switch runtime {
	case nativeNodeRuntime:
		key = "NODE_VERSION"
		command = `/usr/local/bin/node -p 'process.versions.node'`
	case nativePythonRuntime:
		key = "PYTHON_VERSION"
		command = `/usr/local/bin/python3 -I -c 'import sys; print(sys.version.split()[0])'`
	case nativeRubyRuntime:
		key = "RUBY_VERSION"
		command = `/usr/local/bin/ruby -e 'puts RUBY_VERSION'`
	default:
		return choice, nil
	}
	version, err := commonImageVariable(choice.imageEnv, key)
	if err != nil || !fullVersion.MatchString(version) || (version != choice.Line && !strings.HasPrefix(version, choice.Line+".")) {
		return NativeChoice{}, fmt.Errorf("selected %s runtime environment does not match its selected release", runtime)
	}
	choice.runtimeCheck = "RUN --network=none [ \"$(" + command + ")\" = " + version + " ]\n"
	if runtime == nativeNodeRuntime {
		if choice.primaryImage == "" && len(nativeRuntimeArtifacts) == 0 && commonNodeBackport(version) {
			checksum, err := exact.NodeSourceDigest(ctx, version)
			if err != nil {
				return NativeChoice{}, fmt.Errorf("read exact Node source identity: %w", err)
			}
			if !digestPattern.MatchString("sha256:" + checksum) {
				return NativeChoice{}, fmt.Errorf("invalid exact Node source digest")
			}
			choice.primaryImage = "bex-node-bookworm"
			choice.primaryStage, err = commonNodeBuildStage(choice.Image, version, checksum)
			if err != nil {
				return NativeChoice{}, err
			}
		}
		// A populated map is the bounded production backport catalog: the EOL
		// lines and Render's dated Node 24 defaults (w3/m672). Other exact
		// patches keep their selected official runtime; do not compile or
		// claim a fixed bundled decoder for a runtime outside that verdict.
		if choice.primaryImage != "" {
			choice.runtimeCheck += "RUN --network=none /usr/local/bin/node /usr/share/bex-security/node-check.js\n"
		}
	}
	if runtime == nativeNodeRuntime && nativeLegacyPnpmLine(version) {
		// Legacy npm/node-gyp needs a compatible default Python independently
		// of the selected app Python. Explicit finder choices retain priority.
		lines, err := nativeNodeAddonPythonLines(version, true)
		if err != nil {
			return NativeChoice{}, err
		}
		choice.runtimeCheck += lines
	}
	// The nodejs.org binary is one build in every Debian variant, needing at
	// most glibc 2.17 (none before Node 12 more than 2.9), so any older-variant
	// Node image runs on Bookworm (Node 14, an exact release with no bookworm
	// image, w8/309, and stretch and wheezy releases before 14, w8/401).
	switch {
	case runtime == nativeNodeRuntime:
		choice.legacySource = slices.ContainsFunc(nodeLegacyVariants, func(variant string) bool {
			return strings.Contains(choice.Image, variant+"@")
		})
	case strings.Contains(choice.Image, "-bullseye@"):
		// Ruby takes bullseye for its 3.0 line and for an exact release that
		// predates its line's bookworm images (3.2.0, w9/133).
		choice.legacySource = (runtime == nativePythonRuntime && strings.HasPrefix(version, "3.7.")) ||
			runtime == nativeRubyRuntime
	}
	return choice, nil
}

func commonNodeBuildStage(node, version, checksum string) (string, error) {
	_, buildPython, err := commonNodeBuildPython()
	if err != nil {
		return "", err
	}
	// Python is a compiler input only. Export the original Node installation
	// plus its repaired executable, never the builder's merged /usr/local.
	return "FROM " + nativeCommonBase + " AS bex-node-build\n" +
		"COPY --link --from=" + node + " /usr/local/ /usr/local/\n" +
		"COPY --link --from=" + buildPython + " /usr/local/ /usr/local/\n" +
		"RUN /sbin/ldconfig && /usr/local/bin/python3.9 -c 'import sys; assert sys.version_info[:2] == (3, 9)' && /usr/libexec/bex-native/build-node --common-bookworm " + version + " " + checksum + "\n" +
		"FROM scratch AS bex-node-bookworm\n" +
		"COPY --link --from=" + node + " /usr/local/ /usr/local/\n" +
		"COPY --link --from=bex-node-build /usr/local/bin/node /usr/local/bin/node\n" +
		"COPY --link --from=bex-node-build /usr/share/bex-node-brotli /usr/share/bex-node-brotli\n" +
		"COPY --link --from=" + nativeCommonBase + " /usr/lib/os-release /usr/lib/os-release\n", nil
}

func commonNodeBuildPython() (nativeLine, string, error) {
	python, found := nativeToolchains[nativePythonRuntime].find("3.9")
	if !found || !strings.HasPrefix(python.version, "3.9.") || !fullVersion.MatchString(python.version) {
		return nativeLine{}, "", fmt.Errorf("native Node tools require their reviewed Python 3.9 input")
	}
	buildPython := cmp.Or(python.upstream, python.image)
	if err := validateNativeBase(buildPython); err != nil {
		return nativeLine{}, "", err
	}
	if !strings.Contains(buildPython, "-bookworm@") {
		return nativeLine{}, "", fmt.Errorf("native Node tools require their reviewed Bookworm Python input")
	}
	return python, buildPython, nil
}

// commonNodeBackport names the EOL lines a tenant build may compile from
// source when no donor catalog is pinned. Node 24's dated defaults are
// published donors only (w3/m672); they never compile in a tenant build.
func commonNodeBackport(version string) bool {
	major, _, _ := strings.Cut(version, ".")
	return major == "14" || major == "16" || major == "18" || major == "20"
}

// commonRuntimeProvenance keeps a repaired Node's source record beside it. A
// Node primaryImage is always a reviewed backport: a published donor or the
// EOL source build.
func commonRuntimeProvenance(choice NativeChoice) string {
	if !strings.HasPrefix(choice.Image, "node:") || choice.primaryImage == "" {
		return ""
	}
	return "COPY --link --from=" + choice.primaryImage + " /usr/share/bex-node-brotli /usr/share/bex-node-brotli\n"
}

// Only the three legacy families (Node's older variants, Python 3.7 and
// bullseye Ruby) may use their old runtime tree on Bookworm. Their distinct
// libssl1.1/libffi7 SONAMEs are genuine coinstalled packages in the common
// factory; libc and current headers are never copied.
func nativeCommonSourceGuard(source string, legacy, reset bool) string {
	compatible := `[ "$primary_os" = "$VERSION_CODENAME" ]`
	release, codename := "/usr/lib/os-release", `[ -n "$VERSION_CODENAME" ] && primary_os="$VERSION_CODENAME"`
	if legacy {
		older := "bullseye"
		for _, suite := range []string{"buster", "stretch", "wheezy"} {
			if strings.Contains(source, "-"+suite+"@") {
				older = suite
			}
		}
		compatible += ` || { [ "$primary_os" = ` + older + ` ] && [ "$VERSION_CODENAME" = bookworm ]; }`
		if older == "stretch" || older == "wheezy" {
			// An early stretch (9.9 in node:6.17.1-stretch) names no
			// VERSION_CODENAME, only VERSION="9 (stretch)", and wheezy's file
			// is /etc/os-release alone (Node images before 14, w8/401).
			codename = `primary_os="${VERSION_CODENAME:-${VERSION#*(}}" && primary_os="${primary_os%)}"`
			if older == "wheezy" {
				release = "/etc/os-release"
			}
		}
	}
	lines := "COPY --link --from=" + source + " " + release + " /opt/bex-primary-os-release\n" +
		"RUN . /opt/bex-primary-os-release && " + codename + " && . /etc/os-release && [ -n \"$VERSION_CODENAME\" ] && " +
		"{ " + compatible + " || { echo 'exact native primary and supplied base have different Debian distributions' >&2; exit 1; }; } && rm -f /opt/bex-primary-os-release"
	if reset {
		lines += " && rm -rf /usr/local && mkdir -p /usr/local"
	}
	return lines + "\n"
}

func commonNativeJSToolLines(choice NativeChoice) string {
	image := cmp.Or(choice.primaryImage, choice.Image)
	return nativeCommonSourceGuard(image, choice.legacySource, false) + nativeJSToolLines(image, choice.Line) + commonRuntimeProvenance(choice) + "COPY --link --from=" + image + " /usr/local/include/node /usr/local/include/node\n" + choice.runtimeCheck
}

func commonNativeRubyToolLines(choice NativeChoice) string {
	image := cmp.Or(choice.primaryImage, choice.Image)
	return nativeCommonSourceGuard(image, choice.legacySource, false) + nativeRubyToolLines(image) + "RUN --network=none /sbin/ldconfig\n" + choice.runtimeCheck
}

// nativePythonToolsStep installs bex's packaging tools into a Python tree
// copied onto the common base, offline (deploy/native-base/README.md).
const nativePythonToolsStep = "RUN --network=none /usr/bin/bex-native-python-tools\n"

// commonNativePythonToolLines is a static site's Python on the common base
// (w41/035): the selected tree checked and added as Ruby's is, with the
// packaging tools a Python primary gets there, before its virtualenv.
func commonNativePythonToolLines(choice NativeChoice) string {
	image := cmp.Or(choice.primaryImage, choice.Image)
	return nativeCommonSourceGuard(image, choice.legacySource, false) +
		nativeStaticPythonToolLines(image, choice.runtimeCheck+nativePythonToolsStep)
}

// resolveNativeCompanion picks a companion toolchain as a primary of that
// runtime created at created would be: Render's Python, Ruby, Go and Rust
// builds name their Node's dated default, as its Node services do (w8/370),
// and a Node companion reads the package.json a Node service would (w8/399).
//
// A Node request bex cannot install never fails the other runtime's build
// (w8/400): Render installs releases bex refuses (12.18.3), so the build goes
// on with the dated default and a line naming the request it left out. A Node
// service still refuses it (w8/398).
func resolveNativeCompanion(ctx context.Context, exact ExactImageResolver, created time.Time, runtime string, env map[string]string, readFile func(string) ([]byte, bool), nodePackage string) (NativeChoice, string, error) {
	choice, err := pickNativeCompanion(ctx, exact, created, runtime, env, readFile, nodePackage)
	if unsupported, ok := errors.AsType[*UnsupportedVersionError](err); ok && runtime == nativeNodeRuntime {
		noFiles := func(string) ([]byte, bool) { return nil, false }
		if choice, err = pickNativeCompanion(ctx, exact, created, runtime, nil, noFiles, ""); err == nil {
			warning := "==> " + unsupported.Error() + "; using the default Node.js version instead"
			choice.note = strings.TrimSuffix(warning+"\n"+choice.note, "\n")
		}
	}
	if err != nil {
		return NativeChoice{}, "", err
	}
	switch runtime {
	case nativeRubyRuntime:
		if nativeCommonBase != "" {
			return choice, commonNativeRubyToolLines(choice), nil
		}
		return choice, nativeRubyToolLines(choice.Image), nil
	case nativePythonRuntime:
		if nativeCommonBase != "" {
			return choice, commonNativePythonToolLines(choice), nil
		}
		return choice, nativeStaticPythonToolLines(choice.Image, ""), nil
	}
	// The caller prepends primaryStage before the final base; a Node 14/16
	// companion's standalone pnpm stages ride with it (w8/226).
	if nativeLegacyPnpmRelease(choice.Line) {
		choice.primaryStage += nativeLegacyPnpmStages()
	}
	if nativeCommonBase != "" {
		return choice, commonNativeJSToolLines(choice), nil
	}
	return choice, nativeJSToolLines(cmp.Or(choice.nodeDonor, choice.Image), choice.Line), nil
}

// pickNativeCompanion selects and pins a companion toolchain. A companion Node
// takes an exact version, range or release no line carries like a primary
// does (w8/308, w8/398), on the common base or not, so the legacy-pnpm
// decision follows the release it pinned. A Ruby companion is pinned on the
// common base only.
func pickNativeCompanion(ctx context.Context, exact ExactImageResolver, created time.Time, runtime string, env map[string]string, readFile func(string) ([]byte, bool), nodePackage string) (NativeChoice, error) {
	choice, err := ResolveNativeVersionAt(created, runtime, env, readFile, nodePackage)
	if err != nil || (runtime != nativeNodeRuntime && nativeCommonBase == "") {
		return choice, err
	}
	return pinNativePrimary(ctx, exact, runtime, choice, readFile)
}
