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
	"bufio"
	"cmp"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/types/toolchains"

	"github.com/Masterminds/semver/v3"
)

// The resolve-native-runtime phase (w8/m51) runs bex's own image after the
// preparer: it reads the decoded env the build will see and the checked-out
// source, picks the toolchain line, rewrites the generated Dockerfile's FROM
// to that line's pin, and narrates the choice into the build log.
const (
	// NativeServiceCreatedEnv carries the App's creation time (RFC 3339) to the
	// resolve phase, where Render's creation-date defaults need it (w8/174).
	NativeServiceCreatedEnv = "BEX_SERVICE_CREATED_AT"
	// NativeProjectDirEnv carries the service's source directory in the image
	// (NativeSourceDir), under which the log names the version file it read,
	// as Render's does (w9/139).
	NativeProjectDirEnv    = "BEX_NATIVE_PROJECT_DIR"
	nativeResolveContainer = "resolve-native-runtime"
	// NativeResolveBinary is the entrypoint in bex's image (lego/Dockerfile).
	NativeResolveBinary = "/native-resolve"
	// NativeCacheTransferEnv names, on a build that may restore
	// $XDG_CACHE_HOME, the file cache-restore leaves when it restored a cache
	// (xdgTransfer). When it exists, the buildkit phase prints the cache's
	// `==> Downloaded …` line once its seed has run, and the resolve phase
	// leaves its narration in NativeNarrationFile to follow that line, as
	// Render's log has the cache before the version lines (w8/429).
	NativeCacheTransferEnv = "BEX_NATIVE_CACHE_TRANSFER"
	// NativeNarrationFile is where the resolve phase leaves its narration
	// for nativeLogDisplay to print after the cache's line.
	NativeNarrationFile = "/native/narration"
	// NativeQuietDefaultNodeEnv tells /native-resolve to omit the default
	// Node.js version and docs lines when nothing explicitly pinned Node
	// (w6/231): Render omits them on an unpinned no-build static site
	// (Anaxagorius/S.I.R.E.#24, Ali5829511/N-M#17/#19/#22) while still
	// printing them on static sites with a build command
	// (Dmengine/multivendorBackendAPI#16, yashsaini0759/propertclinic#4/#5,
	// dukens11-create/Flupflap#8/#9) and on non-static Node services with no
	// build command (nickmora38-blip/My-CRM#24).
	NativeQuietDefaultNodeEnv = "BEX_NATIVE_QUIET_DEFAULT_NODE"
	// NativeInstallNarrationEnv names, on a static site's build that installs
	// its dependencies (nativeStaticInstall), the file where the resolve phase
	// leaves its narration for nativeLogDisplay to print after the install's
	// opening line: Render's log has `==> Installing dependencies with
	// pnpm...` before `==> Using Node.js version 22.16.0 (default)` and the
	// docs line, then the install's output (Roman-De-Las-Heras/Portfolio#19,
	// failagainfailbetter/beatflow#4), and npm's the same
	// (Dmengine/multivendorBackendAPI#16, dukens11-create/Flupflap#8; w41/029).
	NativeInstallNarrationEnv = "BEX_NATIVE_INSTALL_NARRATION"
	// NativeInstallNarrationFile is that file.
	NativeInstallNarrationFile = "/native/install-narration"
	// NativeBuildCommandEnv carries the build command, to the buildkit
	// phase's log filter (buildCommandEnv) and, on a static site's build that
	// installs its dependencies, to the resolve phase, where a command that
	// runs Python, pip, Poetry or uv, itself or in a script, asks for them
	// (w41/041).
	NativeBuildCommandEnv = "BEX_BUILD_COMMAND"
	// nativePipNarrationSuffix names, after that file's path, the file where
	// the resolve phase leaves a static site's Python, Poetry and uv lines,
	// for nativeLogDisplay to print after the pip install's opening line
	// (w41/039), or the build command's (w41/m16). Render's static image sets
	// a runtime up on its first use and prints its lines then, as the Node.js
	// lines follow npm's line, so no Render log has them before a JavaScript
	// install's output.
	nativePipNarrationSuffix = "-pip"
	// nativePipNarrationFile is that file beside NativeInstallNarrationFile.
	nativePipNarrationFile = NativeInstallNarrationFile + nativePipNarrationSuffix
)

// SayNativeNarration ends the resolve phase's narration: it prints it to
// stdout, or, when the phase succeeded, leaves it in a file for the buildkit
// phase to print later. On a static site's build that installs its
// dependencies, install names that file, and the narration follows the
// install's opening line (NativeInstallNarrationEnv); pip, a static site's
// Python, Poetry and uv lines, goes beside it and follows the pip install's
// line or the build command's (nativePipNarrationFile), or the rest when it
// cannot.
// Otherwise, when transfer names a file that exists, the narration goes to
// file and follows the cache's line (NativeCacheTransferEnv). A failed phase
// prints it at once, before its error, and so does a phase that cannot write
// the file, so the log always names the versions.
func SayNativeNarration(narration, pip string, ok bool, install, transfer, file string, stdout io.Writer) {
	if ok && install != "" {
		held, pipFile := narration, install+nativePipNarrationSuffix
		if pip != "" && os.WriteFile(pipFile, []byte(pip), 0o600) != nil {
			held += pip
		}
		if os.WriteFile(install, []byte(held), 0o600) == nil {
			return
		}
		_ = os.Remove(pipFile)
	}
	narration += pip
	if ok && transfer != "" {
		if _, err := os.Stat(transfer); err == nil && os.WriteFile(file, []byte(narration), 0o600) == nil {
			return
		}
	}
	_, _ = io.WriteString(stdout, narration)
}

// ResolveNativeBuildExact is the resolve phase: env bundle and Dockerfile
// paths, the service's root directory in the checkout, the runtime, the build
// command (a static site's, which can ask for Python, w41/041), and the
// registry that resolves a service's exact pinned version (w8/175). It returns
// the choices it applied, the primary toolchain first, then Python's Poetry
// (w8/m72) and, for a uv project, uv (w8/m81), Ruby's and Python's Node
// (w8/m77), a Gemfile static site's Ruby (w8/m105) and any opted-in companion
// (Bun); an *UnsupportedVersionError is tenant input.
func ResolveNativeBuildExact(ctx context.Context, exact ExactImageResolver, created time.Time, runtime, bundlePath, dockerfilePath, sourceDir, buildCommand string) ([]NativeChoice, error) {
	env, err := readEnvBundle(bundlePath)
	if err != nil {
		return nil, err
	}
	readFile := func(name string) ([]byte, bool) { return toolchains.ReadVersionFile(sourceDir, name) }
	nodePackage := nodePackageJSON(sourceDir)
	choice, err := ResolveNativeVersionAt(created, runtime, env, readFile, nodePackage)
	if err != nil {
		return nil, err
	}
	reviewed := choice
	choice, err = pinNativePrimary(ctx, exact, runtime, reviewed, readFile)
	if err != nil {
		return nil, err
	}
	bun, withBun, err := resolveNativeBunExact(ctx, exact, created, env, readFile)
	if err != nil {
		return nil, err
	}
	dockerfile, err := os.ReadFile(dockerfilePath)
	if err != nil {
		return nil, fmt.Errorf("read generated Dockerfile: %w", err)
	}
	rewritten, err := rewriteNativePrimaryBase(string(dockerfile), runtime, choice)
	if err != nil {
		return nil, err
	}
	if choice.elixirImage != "" {
		if rewritten, err = afterNativeBase(rewritten, choice.Image, nativeElixirTreeLines(choice.elixirImage, cmp.Or(choice.elixirVersion, choice.Line))); err != nil {
			return nil, err
		}
	}
	choices := []NativeChoice{choice}
	if runtime == nativePythonRuntime {
		poetry, err := ResolveNativePoetry(env)
		if err != nil {
			return nil, err
		}
		uv, withUV, err := ResolveNativeUV(created, env, readFile)
		if err != nil {
			return nil, err
		}
		// Each step lands right after the FROM, so uv goes in first to follow
		// Poetry's layer, which a uv version change then leaves cached.
		if withUV {
			if rewritten, err = addNativeUV(rewritten, choice.Image, uv.Line); err != nil {
				return nil, err
			}
		}
		if rewritten, err = addNativePoetry(rewritten, choice, poetry); err != nil {
			return nil, err
		}
		choices = append(choices, poetry)
		if withUV {
			choices = append(choices, uv)
		}
	}
	if nativeJSCompanionRuntimes[runtime] {
		node, lines, err := resolveNativeCompanion(ctx, exact, created, nativeNodeRuntime, env, readFile, nodePackage)
		if err != nil {
			return nil, err
		}
		pythonLines, err := nativeHistoricalNodePythonLines(choice.Image, node.Line)
		if err != nil {
			return nil, err
		}
		lines += pythonLines
		if rewritten, err = afterNativeBase(rewritten, choice.Image, lines); err != nil {
			return nil, err
		}
		if rewritten, err = prependNativeRuntimeStage(rewritten, choice.Image, node.primaryStage); err != nil {
			return nil, err
		}
		choices = append(choices, node)
	}
	var companions []NativeChoice
	if rewritten, companions, err = addNativeStaticCompanions(ctx, exact, created, rewritten, choice.Image, sourceDir, buildCommand, env, readFile, nodePackage); err != nil {
		return nil, err
	}
	choices = append(choices, companions...)
	if withBun {
		if rewritten, err = addNativeBun(rewritten, runtime, choice.Image, bun); err != nil {
			return nil, err
		}
		choices = append(choices, bun)
	}
	if rewritten, err = applyNativeCommonBase(rewritten, reviewed.Image, choice); err != nil {
		return nil, err
	}
	if err := writeResolvedNativeDockerfile(dockerfilePath, rewritten, runtime, reviewed, choice); err != nil {
		return nil, err
	}
	return choices, nil
}

// addNativeStaticCompanions gives a static site whose dependencies bex
// installs (its Dockerfile carries the install step) the Ruby its Gemfile asks for, chosen as a Ruby service's would be
// (w8/m105), and, when its project asks for Python (nativeStaticWantsPython),
// the Python a Python service's precedence picks (w41/035) with that
// service's Poetry and uv (w41/m16), each copied in right after baseImage's
// FROM. Neither file need be the site's — a mobile app's CocoaPods Gemfile
// pins its own Ruby, a backend in the same repository its own Python — so a
// version no line serves is left out with a line saying so, and the site
// builds as it did before the runtime was supplied. Whether Render's dated
// Ruby defaults reach a static site is unmeasured, so Ruby's default stays
// the line's reviewed patch (w8/370). Python's dated defaults do: Render's
// static sites logged 3.7.10 in 2022 and 2023, 3.11.8 in 2024 and 3.14 in
// 2026, each the default for a service created then. Python and its tools
// are narrated where Render's static image sets them up, at their first use
// (NativeChoice.pip, w41/039).
func addNativeStaticCompanions(ctx context.Context, exact ExactImageResolver, created time.Time, dockerfile, baseImage, sourceDir, buildCommand string, env map[string]string, readFile func(string) ([]byte, bool), nodePackage string) (string, []NativeChoice, error) {
	if !strings.Contains(dockerfile, nativeStaticInstallCopy) {
		return dockerfile, nil, nil
	}
	commands := nativeStaticCommandText(sourceDir, buildCommand)
	var choices []NativeChoice
	for _, companion := range []struct {
		runtime string
		wanted  bool
		created time.Time
	}{
		{nativeRubyRuntime, hasRootFile(sourceDir, "Gemfile"), time.Time{}},
		{nativePythonRuntime, nativeStaticWantsPython(sourceDir, commands, env), created},
	} {
		if !companion.wanted {
			continue
		}
		picked, lines, err := resolveNativeCompanion(ctx, exact, companion.created, companion.runtime, env, readFile, nodePackage)
		var unsupported *UnsupportedVersionError
		switch {
		case errors.As(err, &unsupported):
			choices = append(choices, NativeChoice{Label: nativeToolchains[companion.runtime].label, declined: unsupported.Error()})
			continue
		case err != nil:
			return "", nil, err
		}
		var tools []NativeChoice
		if companion.runtime == nativePythonRuntime {
			var toolLines string
			if toolLines, tools, err = nativeStaticPythonTools(picked, created, env, readFile, commandRuns(commands, nativeStaticUVCommands...)); err != nil {
				return "", nil, err
			}
			lines += toolLines
			picked.pip = true
		}
		if dockerfile, err = afterNativeBase(dockerfile, baseImage, lines); err != nil {
			return "", nil, err
		}
		choices = append(append(choices, picked), tools...)
	}
	return dockerfile, choices, nil
}

// nativeStaticPythonFiles, nativeStaticPythonVars and
// nativeStaticPythonCommands are what asks a static site's build for Python
// (w41/m16): a Python project file in its root directory, a Python or Poetry
// version in its environment, or a build command that runs Python, pip,
// Poetry or uv, as `cd docs && poetry install` does for a project below the
// root (w41/041), itself or in a script it runs (nativeStaticCommandText).
// Render's static image has Python, pip, Poetry and uv on every site's PATH
// and sets each up when the command first runs it (Render community topic
// 24069, 2024; farevalon/hv_game#25, 2026), which bex cannot do with a pinned
// Python mid-command; supplying them to every static site would cost every
// site's build and layer cache. UV_VERSION alone is not one: as for a Python
// service, a uv.lock adds uv, and so, on a static site, does a command that
// runs uv or uvx (nativeStaticUVCommands); UV_VERSION then picks its release
// (nativeUVRelease).
var (
	nativeStaticPythonFiles    = []string{"requirements.txt", "pyproject.toml", "poetry.lock", "uv.lock", ".python-version"}
	nativeStaticPythonVars     = []string{"PYTHON_VERSION", "POETRY_VERSION"}
	nativeStaticPythonCommands = []string{"python", "python3", "pip", "pip3", "poetry", "uv", "uvx"}
	nativeStaticUVCommands     = []string{"uv", "uvx"}
)

// nativeStaticWantsPython reports whether a static site's project asks for
// Python: a regular nativeStaticPythonFiles file in sourceDir, a
// nativeStaticPythonVars variable that is not blank, or commands, the build
// command and the scripts it runs (nativeStaticCommandText), that run one of
// nativeStaticPythonCommands.
func nativeStaticWantsPython(sourceDir, commands string, env map[string]string) bool {
	return slices.ContainsFunc(nativeStaticPythonVars, func(name string) bool { return strings.TrimSpace(env[name]) != "" }) ||
		slices.ContainsFunc(nativeStaticPythonFiles, func(name string) bool { return hasRootFile(sourceDir, name) }) ||
		commandRuns(commands, nativeStaticPythonCommands...)
}

// commandRuns reports whether one of command's words is one of programs, by
// itself or as a path's last element (.venv/bin/python). commandWords splits
// them, so `cd docs && poetry install`, `bash -c "pip install mkdocs"` and
// `$(python3 -c …)` each run theirs; a word that only names a program
// (`echo pip`) counts too, which costs that site the tools' layers and
// nothing else.
func commandRuns(command string, programs ...string) bool {
	return slices.ContainsFunc(commandWords(command), func(word string) bool { return slices.Contains(programs, word[strings.LastIndex(word, "/")+1:]) })
}

// nativeStaticPythonTools are the lines that give a static site's Python the
// Poetry and uv a Python service gets (ResolveNativePoetry, ResolveNativeUV),
// installed as that service's are, after the Python tree and its virtualenv,
// and Render's UV_NO_MANAGED_PYTHON, which its static image sets
// (farevalon/hv_game#26, 2026-12-21: uv refused it beside a
// UV_PYTHON_PREFERENCE), so uv runs the site's Python rather than one it
// downloads. uv comes for a uv.lock in the root directory, as a Python
// service's does, or, with runsUV, for a command that runs it (w41/041). A
// POETRY_VERSION or UV_VERSION bex cannot install is left out with a line
// saying so, as an unsupported Python is. Each choice is narrated with
// Python's.
func nativeStaticPythonTools(python NativeChoice, created time.Time, env map[string]string, readFile func(string) ([]byte, bool), runsUV bool) (string, []NativeChoice, error) {
	lines := ""
	poetry, err := ResolveNativePoetry(env)
	if err == nil {
		var line string
		if line, err = nativePoetryInstall(python, poetry); err != nil {
			return "", nil, err
		}
		lines += line
	}
	if poetry, err = declineUnsupported("Poetry", poetry, err); err != nil {
		return "", nil, err
	}
	choices := []NativeChoice{poetry}
	uv, withUV, err := ResolveNativeUV(created, env, readFile)
	if runsUV && !withUV && err == nil {
		uv, err = nativeUVRelease(created, env, "")
		withUV = err == nil
	}
	if withUV {
		lines += nativeUVInstall(uv.Line)
	}
	if withUV || err != nil {
		if uv, err = declineUnsupported("uv", uv, err); err != nil {
			return "", nil, err
		}
		choices = append(choices, uv)
	}
	for i := range choices {
		choices[i].pip = true
	}
	return lines + nativeStaticUVEnv, choices, nil
}

// declineUnsupported turns a release bex cannot install into a choice that
// says so; any other error stays one.
func declineUnsupported(label string, choice NativeChoice, err error) (NativeChoice, error) {
	if unsupported, ok := errors.AsType[*UnsupportedVersionError](err); ok {
		return NativeChoice{Label: label, declined: unsupported.Error()}, nil
	}
	return choice, err
}

// nativeStaticUVEnv is the UV_NO_MANAGED_PYTHON Render's static image sets.
const nativeStaticUVEnv = "ENV UV_NO_MANAGED_PYTHON=1\n"

func writeResolvedNativeDockerfile(dockerfilePath, rewritten, runtime string, reviewed, choice NativeChoice) error {
	if err := os.WriteFile(dockerfilePath, []byte(rewritten), 0o600); err != nil {
		return fmt.Errorf("write generated Dockerfile: %w", err)
	}
	if err := writeNativeBaseAnnotations(dockerfilePath, runtime, reviewed, choice, carriesStaticSite(rewritten)); err != nil {
		return fmt.Errorf("write native base annotations: %w", err)
	}
	return nil
}

// rewriteNativePrimaryBase points the generated Dockerfile at the selected
// primary line, and copies an exact Node release from its older-variant image
// onto it (w8/309). That copy is inserted last, so it lands first after the
// base: the release's npm is in place before the legacy node-gyp patch edits it.
func rewriteNativePrimaryBase(dockerfile, runtime string, choice NativeChoice) (string, error) {
	rewritten, err := rewriteNativeLineBase(dockerfile, runtime, choice)
	if err != nil || choice.nodeDonor == "" {
		return rewritten, err
	}
	return afterNativeBase(rewritten, choice.Image, nativeNodeDonorLines(choice.nodeDonor, choice.Line))
}

// rewriteNativeLineBase points the generated Dockerfile at the selected line.
// The generator wrote the default Node line's pnpm; Node 14/16, and a Node 18
// release before 18.12, get the standalone instead (w8/226, w8/309).
func rewriteNativeLineBase(dockerfile, runtime string, choice NativeChoice) (string, error) {
	rewritten, err := rewriteNativeBase(dockerfile, nativeToolchains[runtime].defaultImage(), choice.Image)
	if err != nil || runtime != nativeNodeRuntime || !nativeLegacyPnpmRelease(choice.Line) {
		return rewritten, err
	}
	if strings.Count(rewritten, nativePnpmInstall()) != 1 {
		return "", fmt.Errorf("generated Node build lacks its unique pnpm layers")
	}
	rewritten = strings.Replace(rewritten, nativePnpmInstall(), nativeLegacyPnpmInstall(), 1)
	if nativeLegacyPnpmLine(choice.Line) {
		lines, err := nativeHistoricalNodePythonLines(choice.Image, choice.Line)
		if err != nil {
			return "", err
		}
		if lines != "" {
			if rewritten, err = afterNativeBase(rewritten, choice.Image, lines); err != nil {
				return "", err
			}
		}
	}
	return prependNativeRuntimeStage(rewritten, choice.Image, nativeLegacyPnpmStages())
}

// addNativeBun copies the chosen Bun binary into the toolchain image right
// after its FROM, before the source and the authored build, so the build, the
// pre-deploy step and the started service all find bun and bunx on the image
// PATH. --link keeps the Bun layer cached when the primary line changes. For a
// native Node service starting under native-init, it also writes the resolved
// Bun version pair so native-init logs it at every start (w32/093).
func addNativeBun(dockerfile, runtime, baseImage string, bun NativeChoice) (string, error) {
	var startLines []string
	if runtime == nativeNodeRuntime && hasNativeInit(dockerfile) {
		startLines = bun.StartLines()
	}
	return afterNativeBase(dockerfile, baseImage, "COPY --link --from="+bun.Image+" /usr/local/bin/bun /usr/local/bin/bun\n"+
		"RUN ln -sf bun /usr/local/bin/bunx\n"+nativeInitStartLinesStep(startLines))
}

// nativeJSCompanionRuntimes are the primary runtimes whose native builds also
// carry Render's documented JavaScript tools — Node, npm, Yarn and pnpm, at
// build and runtime: a Rails, Django, Phoenix or Go/Rust web app builds its
// frontend assets with them (w8/m77 Ruby/Python, w4/m213 Go/Rust/Elixir).
// Primary Node already has them.
var nativeJSCompanionRuntimes = map[string]bool{nativeRubyRuntime: true, nativePythonRuntime: true, "go": true, nativeRustRuntime: true, nativeElixirRuntime: true}

// nativeYarnDir is Yarn 1 as the official Node 22/24 images ship it.
const nativeYarnDir = "/opt/yarn-v1.22.22"

// nativeYarnSourceLine is the reviewed Node line whose pinned image Yarn 1 is
// copied from. Yarn 1 is plain JavaScript, so one source serves every Node
// line and every companion; it is named rather than "the default image" so a
// later default of 26 — whose image ships no Yarn — cannot silently drop it.
const nativeYarnSourceLine = "24"

// nativeYarnInstall copies Yarn 1 out of the reviewed source image and links
// yarn and yarnpkg onto the image PATH, the way the official node images do.
// Shared by primary Node (w4/320) and the JavaScript companion (w8/m77).
func nativeYarnInstall() string {
	source, _ := nativeToolchains[nativeNodeRuntime].find(nativeYarnSourceLine)
	return "COPY --link --from=" + source.image + " " + nativeYarnDir + " " + nativeYarnDir + "\n" +
		"RUN ln -sf " + nativeYarnDir + "/bin/yarn /usr/local/bin/yarn && ln -sf " + nativeYarnDir + "/bin/yarnpkg /usr/local/bin/yarnpkg\n"
}

// addNativeJSTools copies the selected Node line's node binary and its global
// node_modules (npm, plus Corepack where the line has it) out of that line's
// pinned image, then adds Yarn and the pinned pnpm for that line — right after the primary
// FROM, before the source and the authored build, with the links the official
// node images use. The Node images are Debian bookworm; every primary image is
// bookworm or (Elixir 1.18/1.19) trixie, whose glibc and libstdc++ are newer
// and backward compatible, so the copied binary runs on the primary image's own
// libraries — the real-image gate executes it on every line. --link keeps these
// layers cached when the primary line changes.
func nativeJSToolLines(nodeImage, line string) string {
	return "COPY --link --from=" + nodeImage + " /usr/local/bin/node /usr/local/bin/node\n" +
		"COPY --link --from=" + nodeImage + " /usr/local/lib/node_modules /usr/local/lib/node_modules\n" +
		"RUN ln -sf ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm" +
		" && ln -sf ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx\n" +
		nativeYarnInstall() + nativePnpmFor(line)
}

// nativeRubyToolLines copies the selected Ruby line's /usr/local — the
// interpreter, standard library, headers and executables (gem, bundle, rake,
// …) its pinned image installs there — and gives Bundler Render's layout, as a
// Ruby service has (w8/117): gems and binstubs in nativeRubyGems, beside the
// source rather than in the published tree, a committed .bundle/config still
// honored, and Ruby reading source as UTF-8 (the node images set no LANG).
// Deployment mode is a Ruby service's default only. The two images' /usr/local
// trees share no file, and both are Debian bookworm on buildpack-deps, so the
// shared libraries Ruby links (libyaml, libssl, libffi, libgmp, zlib) are
// already there.
func nativeRubyToolLines(rubyImage string) string {
	return "COPY --link --from=" + rubyImage + " /usr/local/ /usr/local/\n" +
		"ENV LANG=C.UTF-8 BUNDLE_SILENCE_ROOT_WARNING=1 BUNDLE_PATH=" + nativeRubyGems + " BUNDLE_BIN=" + nativeRubyGems + "/bin" +
		" PATH=" + nativeRubyGems + "/bin:$PATH\n"
}

// nativeStaticPythonToolLines copies the selected Python line's /usr/local —
// the interpreter, its standard library, headers, pip and executables — into
// a static site's Node image, refreshes the loader's cache for its shared
// libpython, and makes and activates a Python service's virtualenv with it
// (nativePythonVenv), into which the install step's pip installs a
// requirements.txt and from which the build command runs what it installed
// (w41/035). checks run on the copied tree before the virtualenv is made. As
// with Ruby, the two images' /usr/local trees share no file and both are
// Debian bookworm on buildpack-deps.
func nativeStaticPythonToolLines(pythonImage, checks string) string {
	return "COPY --link --from=" + pythonImage + " /usr/local/ /usr/local/\n" +
		"RUN --network=none /sbin/ldconfig\n" + checks + nativeStaticPythonVenv
}

// nativeStaticPythonVenv makes and activates the virtualenv with the copied
// interpreter.
const nativeStaticPythonVenv = "RUN --network=none /usr/local/bin/python3 -m venv " + nativePythonVenv + "\n" + nativePythonVenvEnv

// addNativePoetry keeps Poetry's dependencies private. On the common Bookworm
// base, its modern default needs the system Python to bootstrap beside an old
// application Python: Poetry 2.1.3 requires >=3.9, so using Python 3.7/3.8 here
// would fail even a pip-only build before its authored command. Explicit Poetry
// choices keep their existing compatible-version requirement.
func addNativePoetry(dockerfile string, primary, poetry NativeChoice) (string, error) {
	line, err := nativePoetryInstall(primary, poetry)
	if err != nil {
		return "", err
	}
	return afterNativeBase(dockerfile, primary.Image, line)
}

// nativePoetryInstall is the step that installs poetry beside the selected
// python, a Python service's primary or a static site's Python (w41/m16).
func nativePoetryInstall(python, poetry NativeChoice) (string, error) {
	interpreter := "/usr/local/bin/python"
	if nativeCommonBase != "" && poetry.Source == "" && poetry.Line == "2.1.3" {
		version, err := commonImageVariable(python.imageEnv, "PYTHON_VERSION")
		if err != nil {
			return "", err
		}
		if strings.HasPrefix(version, "3.7.") || strings.HasPrefix(version, "3.8.") {
			interpreter = "/usr/bin/python3"
		}
	}
	return nativePythonToolInstall(interpreter, "poetry", poetry.Line, "poetry"), nil
}

// addNativeUV installs the chosen uv, with uvx (w8/m81); see
// nativePythonToolInstall. uv discovers interpreters itself: the image's
// selected Python on PATH serves a project whose pin it satisfies, and a
// project pinning another patch (bex builds a line's reviewed patch) gets the
// CPython uv downloads for it, as uv does anywhere.
func addNativeUV(dockerfile, baseImage, version string) (string, error) {
	return afterNativeBase(dockerfile, baseImage, nativeUVInstall(version))
}

// nativeUVInstall is the step that installs the chosen uv on the image's
// selected Python.
func nativeUVInstall(version string) string {
	return nativePythonToolInstall("/usr/local/bin/python", "uv", version, "uv", "uvx")
}

// nativePythonToolInstall is the step that installs an exact PyPI release of a
// Python-packaged tool right after the FROM, before the source and the
// authored build, into its own virtualenv /opt/bex/<pkg> on the selected
// interpreter, and links its commands onto the image PATH so the build, the
// pre-deploy step and the started service all find them. The application's
// packages, virtualenvs and PATH never share that virtualenv, and the tool's
// dependencies never land in the image's site-packages. The step runs under
// the image's own environment, not the service's, and sits before COPY so a
// source change reuses it; a changed version is a changed instruction.
//
// Each command is linked into Render's own directory for the tool too
// (nativeRenderToolBin), which is not on PATH, so a bare name runs what it
// did, and a command that names the directory, as Render's Poetry installer
// tells the user to, finds it (w41/042). The directory holds only the tool's
// commands, never its virtualenv's python or pip, so a build that puts it
// first on PATH still runs the application's own.
func nativePythonToolInstall(python, pkg, version string, commands ...string) string {
	home, render := "/opt/bex/"+pkg, nativeRenderToolBin(pkg)
	requirement := pkg + "==" + version
	if nativeCommonBase != "" && python == "/usr/bin/python3" && pkg == "poetry" && version == "2.1.3" {
		// Upstream Poetry 2.1.4 caps this dependency because 20.33+ can
		// select the wrong project Python. Keep the unchanged 2.1.3 default
		// beside an old app interpreter without changing other tool routes.
		requirement += " 'virtualenv<20.33.0'"
	}
	var links strings.Builder
	links.WriteString(" && mkdir -p " + render)
	for _, command := range commands {
		fmt.Fprintf(&links, " && ln -s %[1]s/bin/%[2]s /usr/local/bin/%[2]s && ln -s %[1]s/bin/%[2]s %[3]s/%[2]s", home, command, render)
	}
	return fmt.Sprintf("RUN %[1]s -m venv %[2]s && %[2]s/bin/pip install --no-cache-dir --disable-pip-version-check --no-input %[3]s%[4]s\n",
		python, home, requirement, links.String())
}

// nativeRenderToolBin is where Render keeps a Python tool's commands:
// /opt/render/project/poetry/bin and /opt/render/project/uv/bin. A static
// site's build PATH holds both (w6/187, read 2026-11-29). Render's Poetry
// installer names its directory on a static site and on a Node service's
// first pip3 (Render community topic 24069, 2024; Jeevan-2275/trading_bot's
// pasted log, 2026-07-17), and a Python service's build script put it on
// PATH (LucasPires50/django_project_advanced, 2024-01). A Python service's uv
// directory is not on record; Render's static PATH joins each native
// runtime's own entries (Go's /opt/render/project/go/bin, Rust's
// /opt/render/project/.cargo/bin), and a Python service runs uv through the
// same /home/render/envwrappers/uv wrapper (tripathiayush8591-lang/Aakaro's
// deploy notes, 2026-09-28), so it gets the static site's.
func nativeRenderToolBin(pkg string) string {
	return "/opt/render/project/" + pkg + "/bin"
}

// afterNativeBase inserts lines right after the generated Dockerfile's FROM.
func afterNativeBase(dockerfile, baseImage, lines string) (string, error) {
	from, n := nativeBaseFrom(dockerfile, baseImage)
	if n == 0 {
		return "", fmt.Errorf("generated Dockerfile does not carry the base %s", baseImage)
	}
	return strings.Replace(dockerfile, from, from+lines, 1), nil
}

// nativeBaseFrom is the line, with the newlines around it, on which the
// generated Dockerfile's main stage starts from image: "FROM <image>", with
// the static carrier's build-stage name when it has one
// (nativeStaticBuildAlias), and how many such lines it holds.
func nativeBaseFrom(dockerfile, image string) (from string, count int) {
	for _, alias := range []string{"", nativeStaticBuildAlias} {
		from = "\nFROM " + image + alias + "\n"
		if count = strings.Count(dockerfile, from); count > 0 {
			return from, count
		}
	}
	return "", 0
}

// readEnvBundle decodes the preparer's KEY=base64 bundle. A later line wins,
// exactly as the in-image env loader exports them (literals after secrets).
func readEnvBundle(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("read env bundle: %w", err)
	}
	defer func() { _ = f.Close() }()
	env := map[string]string{}
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 64*1024), 16<<20)
	for scanner.Scan() {
		key, encoded, ok := strings.Cut(scanner.Text(), "=")
		if !ok || key == "" {
			continue
		}
		value, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, fmt.Errorf("decode env bundle entry %s: %w", key, err)
		}
		env[key] = string(value)
	}
	return env, scanner.Err()
}

// hasRootFile reports whether the service's root directory has a regular
// file of that name, judged like toolchains.ReadVersionFile, which never
// follows a link.
func hasRootFile(sourceDir, name string) bool {
	info, err := os.Lstat(filepath.Join(sourceDir, name))
	return err == nil && info.Mode().IsRegular()
}

// With no package.json at the root, Render's Node "uses the first package.json
// file it finds in a subdirectory" (render.com/docs/node-version, w8/399), in
// an order its docs leave open. bex takes the shallowest: breadth-first, each
// directory's entries in lexical order, at most nodePackageDepth levels and
// nodePackageDirs directories down, skipping node_modules and dot-directories,
// never through a symlink.
const (
	nodePackageDepth = 3
	nodePackageDirs  = 1000
)

// nodePackageJSON is the package.json a Node build reads engines.node from,
// relative to sourceDir, the service's root directory: the root's own whenever
// the root has one, else the first regular one the search finds, else "".
func nodePackageJSON(sourceDir string) string {
	if _, err := os.Lstat(filepath.Join(sourceDir, packageJSON)); err == nil {
		return packageJSON
	}
	level, visited := []string{"."}, 0
	for depth := 0; depth <= nodePackageDepth && len(level) > 0; depth++ {
		var next []string
		for _, dir := range level {
			if visited++; visited > nodePackageDirs {
				return ""
			}
			entries, err := os.ReadDir(filepath.Join(sourceDir, dir))
			if err != nil {
				continue
			}
			for _, e := range entries {
				switch name := e.Name(); {
				case depth > 0 && name == packageJSON && e.Type().IsRegular():
					return filepath.ToSlash(filepath.Join(dir, name))
				case depth < nodePackageDepth && e.IsDir() && name != "node_modules" && !strings.HasPrefix(name, "."):
					next = append(next, filepath.Join(dir, name))
				}
			}
		}
		level = next
	}
	return ""
}

// rewriteNativeBase swaps the generated Dockerfile's single FROM (the default
// line) for the chosen line, keeping its stage name, refusing anything it did
// not generate.
func rewriteNativeBase(dockerfile, defaultImage, image string) (string, error) {
	from, n := nativeBaseFrom(dockerfile, defaultImage)
	if n != 1 {
		return "", fmt.Errorf("generated Dockerfile does not carry the expected base %s", defaultImage)
	}
	alias := strings.TrimSuffix(strings.TrimPrefix(from, "\nFROM "+defaultImage), "\n")
	return strings.Replace(dockerfile, from, "\nFROM "+image+alias+"\n", 1), nil
}

// quietDefaultNodeNarration reports whether o's resolve phase omits the
// default Node.js version and docs lines when no explicit Node version signal
// is present (w6/231): only a static site on the Node toolchain with no build
// command.
func quietDefaultNodeNarration(o Options) bool {
	return o.StaticSite && nativeRuntime(o) == nativeNodeRuntime && strings.TrimSpace(o.BuildCommand) == ""
}

// nativeVersionResolver is the resolve phase's container: bex's own image,
// the preparer's non-root identity (it rewrites the 0600 Dockerfile the
// preparer wrote), the checkout read-only, no service account token. On a
// static site's build that installs its dependencies it also reads the build
// command, which can ask for Python (NativeBuildCommandEnv, w41/041). On a
// build that may restore $XDG_CACHE_HOME it also reads, read-only, whether
// cache-restore restored one (NativeCacheTransferEnv).
func nativeVersionResolver(o Options) corev1.Container {
	env := []corev1.EnvVar{
		{Name: "BEX_NATIVE_RUNTIME", Value: nativeRuntime(o)},
		{Name: "BEX_NATIVE_SOURCE_DIR", Value: execution.KubernetesLiteral(boundedSourceDir(o.RootDir))},
		{Name: NativeProjectDirEnv, Value: execution.KubernetesLiteral(nativeSourceDir(o))},
		{Name: NativeSourceEnv, Value: execution.KubernetesLiteral(nativeContextDir(o))},
	}
	if !o.ServiceCreatedAt.IsZero() {
		env = append(env, corev1.EnvVar{Name: NativeServiceCreatedEnv, Value: o.ServiceCreatedAt.UTC().Format(time.RFC3339)})
	}
	if nativeServingInit(o) {
		env = append(env, corev1.EnvVar{Name: NativeInitEnv, Value: nativeInitDir + "/" + nativeInitFile})
	}
	if quietDefaultNodeNarration(o) {
		env = append(env, corev1.EnvVar{Name: NativeQuietDefaultNodeEnv, Value: "1"})
	}
	if nativeStaticInstalls(o) {
		env = append(env, corev1.EnvVar{Name: NativeInstallNarrationEnv, Value: NativeInstallNarrationFile}, buildCommandEnv(o.BuildCommand))
	}
	mounts := []corev1.VolumeMount{
		{Name: "native-build", MountPath: "/native"},
		{Name: sourceVolume, MountPath: sourceMount, ReadOnly: true},
		{Name: "output", MountPath: outputMount}, // RegistryWaitFile
	}
	if o.xdgCache() && !o.SkipCacheImport {
		env = append(env, corev1.EnvVar{Name: NativeCacheTransferEnv, Value: xdgTransfer})
		mounts = append(mounts, corev1.VolumeMount{Name: xdgInVolume, MountPath: xdgInMount, ReadOnly: true})
	}
	return corev1.Container{
		Name:         nativeResolveContainer,
		Image:        o.NativeResolverImage,
		Command:      []string{NativeResolveBinary},
		Env:          env,
		VolumeMounts: mounts,
		SecurityContext: &corev1.SecurityContext{
			RunAsUser:                new(int64(65532)),
			RunAsGroup:               new(int64(65532)),
			RunAsNonRoot:             new(true),
			AllowPrivilegeEscalation: new(false),
			ReadOnlyRootFilesystem:   new(true),
			Capabilities:             &corev1.Capabilities{Drop: []corev1.Capability{"ALL"}},
		},
		Resources: corev1.ResourceRequirements{
			Requests: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse("10m"),
				corev1.ResourceMemory: resource.MustParse("32Mi"),
			},
			// For packing the source (PackNativeSource), as sourceStepResources.
			Limits: corev1.ResourceList{
				corev1.ResourceCPU:    resource.MustParse(buildCPULimit),
				corev1.ResourceMemory: resource.MustParse(sourceMemoryLimit),
			},
		},
	}
}

// resolveNativeBunExact is ResolveNativeBun with an exact version or a
// floating tag (latest, canary) pinned to the digest it has for this build,
// the floating one narrated in the build log; an unreachable registry keeps
// the reviewed line (pinExactVersion). A release on no reviewed line has no
// line to keep, so it installs or fails by name (pinBunRelease).
func resolveNativeBunExact(ctx context.Context, exact ExactImageResolver, created time.Time, env map[string]string, readFile func(string) ([]byte, bool)) (NativeChoice, bool, error) {
	bun, withBun, err := ResolveNativeBun(created, env, readFile)
	if err != nil || !withBun || bun.Exact == "" {
		return bun, withBun, err
	}
	if bun.unreviewed {
		bun, err = pinBunRelease(ctx, exact, bun, readFile)
		return bun, withBun, err
	}
	bun = pinExactVersion(ctx, exact, bun)
	if slices.Contains(nativeBun.floating, bun.Line) {
		bun.note = "==> Bun " + bun.Exact + " is " + bun.Image
	}
	return bun, withBun, nil
}

// pinBunRelease installs a Bun release no reviewed line carries (BUN_VERSION=1.1.38),
// as Render installs any exact Bun release (render.com/docs/bun-version,
// w8/372): Bun's official image of that release, pinned by digest like the
// lines' images. Every Bun release since 1.0.0 has one. A release with no
// image does not exist, and the build fails by name rather than on another
// Bun; so does a registry that cannot be read. A version too long to be a tag
// names no release either.
func pinBunRelease(ctx context.Context, exact ExactImageResolver, bun NativeChoice, readFile func(string) ([]byte, bool)) (NativeChoice, error) {
	var digest string
	var found bool
	var err error
	if tagPattern.MatchString(bun.Exact) {
		digest, found, err = exact.ResolveTag(ctx, bunRepo, bun.Exact)
	}
	if err != nil {
		return NativeChoice{}, fmt.Errorf("look up Bun %s (%s:%s): %w", bun.Exact, bunRepo, bun.Exact, err)
	}
	if !found {
		what := bun.Source
		if !strings.Contains(what, "=") {
			what = fmt.Sprintf("%s %q", what, firstLine(readFile, what))
		}
		return NativeChoice{}, &UnsupportedVersionError{Msg: fmt.Sprintf(
			"%s is not a Bun release: no official image %s:%s exists; set a published Bun release or a supported Bun line (%s)",
			toolchains.BoundedRequest(what), bunRepo, toolchains.BoundedRequest(bun.Exact), nativeBun.supportedLines())}
	}
	bun.Image = bunRepo + ":" + bun.Exact + "@" + digest
	bun.Line = bun.Exact
	return bun, nil
}

// pinExactVersion swaps the line's reviewed image for the official image of the
// exact version the service pinned (w8/175), pinned by digest like the line's:
// the slim one where a build can take it (slimImage), else the full one.
// A tag that does not exist or a registry that cannot be reached keeps the
// reviewed patch and says so in the build log; the build never fails on it.
func pinExactVersion(ctx context.Context, exact ExactImageResolver, choice NativeChoice) NativeChoice {
	if choice.Exact == "" && choice.rangeRequest != "" {
		if choice = pinRangeRelease(ctx, exact, choice); choice.Exact == "" {
			return choice
		}
	}
	repo, tag, ok := exactImage(choice)
	if !ok {
		return choice
	}
	if image := slimImage(ctx, exact, repo, tag); image != "" {
		choice.Image, choice.Line = image, choice.Exact
		return choice
	}
	digest, found, err := exact.ResolveTag(ctx, repo, tag)
	if err == nil && !found {
		var donor string
		if donor, err = olderVariantImage(ctx, exact, repo, tag); donor != "" {
			return withOlderVariant(choice, repo, tag, donor)
		}
	}
	switch {
	case err != nil:
		choice.note = fmt.Sprintf("==> %s; using the reviewed %s %s image", lookupFailure("Could not look up "+repo+":"+tag, err), choice.Label, choice.Line)
	case !found:
		choice.note = fmt.Sprintf("==> No official image %s:%s; using the reviewed %s %s image", repo, tag, choice.Label, choice.Line)
	default:
		choice.Image = repo + ":" + tag + "@" + digest
		choice.Line = choice.Exact
	}
	return choice
}

// slimImage is the digest-pinned slim image of the release whose full image is
// repo:tag (w33/050). A build copies only the release's /usr/local onto the
// common base, and the two images have the same one, but a full image is about
// 380 MB to download and a slim one 45 to 80. It is "" when slimTag names none,
// when the tag does not exist and when the lookup failed: the caller then asks
// for the full image, and says in its words what went wrong.
func slimImage(ctx context.Context, exact ExactImageResolver, repo, tag string) string {
	slim := slimTag(repo, tag)
	if slim == "" {
		return ""
	}
	digest, found, err := exact.ResolveTag(ctx, repo, slim)
	if err != nil || !found {
		return ""
	}
	return repo + ":" + slim + "@" + digest
}

// slimTag is the slim variant of a full image's tag: 3.12.8-slim-bookworm of
// 3.12.8-bookworm for Python and Ruby, 20.11.1-bookworm-slim of
// 20.11.1-bookworm for Node. It is "" for
//   - an image bex pins (shippedDigest), which needs no lookup, has bex's copy
//     and may be on the nodes' ready copy;
//   - a build with no common base, which runs on the official image itself and
//     needs its compilers;
//   - Node on an older Debian, which nativeCommonSourceGuard knows by the end
//     of the full image's tag.
func slimTag(repo, tag string) string {
	if nativeCommonBase == "" || shippedDigest(repo, tag) != "" {
		return ""
	}
	switch repo {
	case nativePythonRuntime, nativeRubyRuntime:
		if i := strings.LastIndex(tag, "-"); i > 0 {
			return tag[:i] + "-slim" + tag[i:]
		}
	case nativeNodeRuntime:
		if strings.HasSuffix(tag, "-bookworm") {
			return tag + "-slim"
		}
	}
	return ""
}

// lookupFailure says in the build log why a lookup gave no answer.
func lookupFailure(what string, err error) string {
	if limited, ok := errors.AsType[*RateLimitedError](err); ok {
		return limited.Error()
	}
	return fmt.Sprintf("%s (%v)", what, err)
}

// withOlderVariant installs choice's exact release from donor, its official
// image in an older Debian variant, as repo:tag does not exist (w8/309).
func withOlderVariant(choice NativeChoice, repo, tag, donor string) NativeChoice {
	donorRef, _, _ := strings.Cut(donor, "@")
	if nativeCommonBase != "" {
		// The common base takes its runtime from the selected image, so the
		// older-variant image is the exact primary itself.
		choice.note = fmt.Sprintf("==> %s:%s does not exist; using %s %s from %s", repo, tag, choice.Label, choice.Exact, donorRef)
		choice.Image = donor
	} else {
		choice.note = fmt.Sprintf("==> %s:%s does not exist; copying Node %s from %s onto the %s %s image", repo, tag, choice.Exact, donorRef, choice.Label, choice.Line)
		choice.nodeDonor = donor
	}
	choice.Line = choice.Exact
	return choice
}

// pinNodeRelease installs a Node release no reviewed line carries, as Render
// installs the release node-version-alias resolves a request to
// (render.com/docs/node-version, w8/398): the version itself (`.nvmrc`
// 25.8.1), or the newest release of the line a range reached that satisfies
// it when that line's final release does not. It comes from its official
// image, slim where a build can take that one (slimImage), pinned by digest
// like the lines' images, or from an older Debian variant's (Node 15, 17 and
// 19 have no bookworm images, w8/309; a release before 14 may come from
// stretch or wheezy, w8/401). A release with no image, or only an image in
// Docker's retired v1 format, which the builder cannot pull, fails by name
// rather than on another Node; so does a registry that cannot be read.
func pinNodeRelease(ctx context.Context, exact ExactImageResolver, choice NativeChoice, readFile func(string) ([]byte, bool)) (NativeChoice, error) {
	what := choice.Source
	if !strings.Contains(what, "=") {
		what = fmt.Sprintf("%s %q", what, nodeRequestText(choice.Source, readFile))
	}
	what = toolchains.BoundedRequest(what)
	supported := nativeToolchains[nativeNodeRuntime].supportedLines()
	repo, suffix, ok := lineImageVariant(choice)
	if !ok {
		return NativeChoice{}, fmt.Errorf("the default Node line's image %s names no variant", choice.Image)
	}
	if choice.Exact == "" {
		release, err := newestNodeRelease(ctx, exact, choice, repo, suffix)
		if err != nil {
			return NativeChoice{}, err
		}
		if release == "" {
			return NativeChoice{}, &UnsupportedVersionError{Msg: fmt.Sprintf(
				"%s matches no Node release: no official %s:%s.x image (bookworm, %s) satisfies it; set a published Node release or a supported Node line (%s)",
				what, repo, choice.releaseLine, variantNames(nodeVariantsFor(choice.releaseLine)), supported)}
		}
		choice.Exact = release
	}
	tag := choice.Exact + suffix
	if !tagPattern.MatchString(tag) {
		return NativeChoice{}, &UnsupportedVersionError{Msg: fmt.Sprintf("%s is not a Node release; set a published Node release or a supported Node line (%s)", what, supported)}
	}
	if image := slimImage(ctx, exact, repo, tag); image != "" {
		choice.Image, choice.Line = image, choice.Exact
		return choice, nil
	}
	variants := nodeVariantsFor(choice.Exact)
	v1Image := ""
	for _, variant := range append([]string{suffix}, variants...) {
		candidate := choice.Exact + variant
		digest, found, err := exact.ResolveTag(ctx, repo, candidate)
		switch {
		case errors.Is(err, errV1Manifest):
			v1Image = cmp.Or(v1Image, repo+":"+candidate)
		case err != nil:
			return NativeChoice{}, fmt.Errorf("look up Node %s (%s:%s): %w", choice.Exact, repo, candidate, err)
		case found && variant == suffix:
			choice.Image = repo + ":" + tag + "@" + digest
			choice.Line = choice.Exact
			return choice, nil
		case found:
			return withOlderVariant(choice, repo, tag, repo+":"+candidate+"@"+digest), nil
		}
	}
	if v1Image != "" {
		return NativeChoice{}, &UnsupportedVersionError{Msg: fmt.Sprintf(
			"%s cannot be installed: Node %s's only official image, %s, is in Docker's retired v1 image format, which the builder cannot pull; set another Node release or a supported Node line (%s)",
			what, choice.Exact, v1Image, supported)}
	}
	lead := "is not a Node release"
	if nodeBefore14(choice.Exact) {
		// nodejs.org has releases before 0.10.45 that no image carries.
		lead = "cannot be installed"
	}
	return NativeChoice{}, &UnsupportedVersionError{Msg: fmt.Sprintf(
		"%s %s: no official image %s:%s (or its %s variant) exists; set a published Node release or a supported Node line (%s)",
		what, lead, repo, toolchains.BoundedRequest(tag), variantNames(variants), supported)}
}

// newestNodeRelease is the newest official release of choice.releaseLine that
// satisfies choice.rangeRequest, bookworm images first as pinRangeRelease
// takes them, or "" when no image of any variant does.
func newestNodeRelease(ctx context.Context, exact ExactImageResolver, choice NativeChoice, repo, suffix string) (string, error) {
	constraint, err := semver.NewConstraint(choice.rangeRequest)
	if err != nil {
		return "", fmt.Errorf("node range %q: %w", choice.rangeRequest, err)
	}
	tags, err := exact.ListTags(ctx, repo, choice.releaseLine+".")
	if err != nil {
		return "", fmt.Errorf("list Node %s releases (%s:%s.x) for %s: %w", choice.releaseLine, repo, choice.releaseLine, choice.rangeRequest, err)
	}
	for _, variant := range append([]string{suffix}, nodeVariantsFor(choice.releaseLine)...) {
		if best := newestTagRelease(tags, variant, constraint); best != nil {
			return best.Original(), nil
		}
	}
	return "", nil
}

// pinRangeRelease sets choice.Exact to the newest official release of the
// line's image variant that satisfies the service's range, or leaves the
// reviewed patch with a build-log line saying why (w8/307). Official tags are
// the only releases bex can install, so an old range (Node 16.13 predates
// Debian bookworm) can find none. Only Node records a range.
func pinRangeRelease(ctx context.Context, exact ExactImageResolver, choice NativeChoice) NativeChoice {
	constraint, err := semver.NewConstraint(choice.rangeRequest)
	if err != nil {
		return choice
	}
	repo, suffix, ok := lineImageVariant(choice)
	if !ok {
		return choice
	}
	reviewed := choice.Line
	if line, ok := nativeToolchains[nativeNodeRuntime].find(choice.Line); ok {
		reviewed = line.version
	}
	tags, err := exact.ListTags(ctx, repo, choice.Line+".")
	if err != nil {
		choice.note = fmt.Sprintf("==> %s; using the reviewed %s %s image (%s)",
			lookupFailure(fmt.Sprintf("Could not list %s releases for %s", repo, choice.rangeRequest), err), choice.Label, choice.Line, reviewed)
		return choice
	}
	best := newestTagRelease(tags, suffix, constraint)
	searched := repo + ":" + choice.Line + ".x" + suffix
	if best == nil && repo == nativeNodeRuntime && suffix == "-bookworm" {
		searched = repo + ":" + choice.Line + ".x (bookworm, bullseye or buster)"
		// pinExactVersion copies a release from its older variant (w8/309).
		for _, older := range nodeOlderVariants {
			if best = newestTagRelease(tags, older, constraint); best != nil {
				break
			}
		}
	}
	if best == nil {
		choice.note = fmt.Sprintf("==> No official %s image satisfies %s; using the reviewed %s %s image (%s)", searched, choice.rangeRequest, choice.Label, choice.Line, reviewed)
		return choice
	}
	choice.Exact = best.Original()
	return choice
}

// newestTagRelease is the newest X.Y.Z among tags of the given variant suffix
// that satisfies constraint, or nil.
func newestTagRelease(tags []string, suffix string, constraint *semver.Constraints) *semver.Version {
	var best *semver.Version
	for _, tag := range tags {
		version, ok := strings.CutSuffix(tag, suffix)
		if !ok || !fullVersion.MatchString(version) {
			continue
		}
		v, err := semver.NewVersion(version)
		if err != nil || !constraint.Check(v) {
			continue
		}
		if best == nil || v.GreaterThan(best) {
			best = v
		}
	}
	return best
}

// nodeOlderVariants are the Debian variants an official Node image of a
// release older than its line's bookworm images is published in, newest first.
var nodeOlderVariants = []string{"-bullseye", "-buster"}

// nodeLegacyVariants add, for a release before 14, the older Debian variants
// its official image may be published in only: stretch (4.8.4 to 12.5.0) and
// wheezy (0.10.45 to 8.2.0). Docker Hub, read 2026-11-22, has no Debian
// image of an older release, and none whose only one is jessie (w8/401).
var nodeLegacyVariants = slices.Concat(nodeOlderVariants, []string{"-stretch", "-wheezy"})

// nodeVariantsFor are the older variants a Node release or released line's
// image may be published in.
func nodeVariantsFor(release string) []string {
	if nodeBefore14(release) {
		return nodeLegacyVariants
	}
	return nodeOlderVariants
}

// nodeBefore14 reports whether a Node release or line predates Node 14.
func nodeBefore14(release string) bool {
	major, _, _ := strings.Cut(release, ".")
	n, err := strconv.Atoi(major)
	return err == nil && n < 14
}

// variantNames lists variant suffixes for a message: "bullseye or buster".
func variantNames(variants []string) string {
	names := make([]string, len(variants))
	for i, v := range variants {
		names[i] = strings.TrimPrefix(v, "-")
	}
	if len(names) < 2 {
		return strings.Join(names, "")
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

// olderVariants are the older Debian variants an exact release whose bookworm
// tag does not exist may come from. The node binary is the same nodejs.org
// build in every variant (glibc 2.17 baseline), so it runs on bookworm
// (w8/309). Ruby's links bullseye's libssl1.1 and libffi7, which only the
// common base carries beside bookworm's, as it does for the 3.0 line; a buster
// Ruby would need libffi6, so Ruby stops at bullseye (w9/133: 3.1.0 to 3.1.3,
// 3.2.0 and 3.2.1 have bullseye images only).
func olderVariants(repo string) []string {
	switch {
	case repo == nativeNodeRuntime:
		return nodeOlderVariants
	case repo == nativeRubyRuntime && nativeCommonBase != "":
		return []string{"-bullseye"}
	}
	return nil
}

// olderVariantImage is the digest-pinned official image of a release whose
// bookworm tag does not exist, in the newest older Debian variant that has it,
// or "" when none does. A variant that could not be looked up is an error only
// when no other has the release.
func olderVariantImage(ctx context.Context, exact ExactImageResolver, repo, tag string) (string, error) {
	release, ok := strings.CutSuffix(tag, "-bookworm")
	if !ok {
		return "", nil
	}
	var failed error
	for _, variant := range olderVariants(repo) {
		digest, found, err := exact.ResolveTag(ctx, repo, release+variant)
		if err == nil && found {
			return repo + ":" + release + variant + "@" + digest, nil
		}
		failed = cmp.Or(failed, err)
	}
	return "", failed
}

// nativeNodeDonorLines copies an exact Node release's binary, global
// node_modules (npm, Corepack) and headers over the line image's, with the
// npm links, a Corepack link only where the release ships Corepack (16.9+),
// and the image's NODE_VERSION.
func nativeNodeDonorLines(donor, release string) string {
	return "COPY --link --from=" + donor + " /usr/local/bin/node /usr/local/bin/node\n" +
		"RUN rm -rf /usr/local/lib/node_modules /usr/local/include/node\n" +
		"COPY --link --from=" + donor + " /usr/local/lib/node_modules /usr/local/lib/node_modules\n" +
		"COPY --link --from=" + donor + " /usr/local/include/node /usr/local/include/node\n" +
		"RUN ln -sf ../lib/node_modules/npm/bin/npm-cli.js /usr/local/bin/npm" +
		" && ln -sf ../lib/node_modules/npm/bin/npx-cli.js /usr/local/bin/npx" +
		" && if [ -e /usr/local/lib/node_modules/corepack/dist/corepack.js ]; then ln -sf ../lib/node_modules/corepack/dist/corepack.js /usr/local/bin/corepack; else rm -f /usr/local/bin/corepack; fi\n" +
		"ENV NODE_VERSION=" + release + "\n"
}
