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
	"strings"

	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/types/renderlog"
)

// nativeStaticInstallPath is the bex-owned step a native Node static build
// runs between the env loader and its authored build command (w8/m86): Render
// installs a static site's dependencies before its build unless
// SKIP_INSTALL_DEPS=true.
const (
	nativeStaticInstallPath = "/opt/bex/install-deps"
	nativeStaticInstallEOF  = "BEX_INSTALL_DEPS"
	// nativeStaticInstallStep invokes it through bash, so the step needs no
	// exec bit, and stops the RUN with the step's own status.
	nativeStaticInstallStep = "/bin/bash " + nativeStaticInstallPath + " || exit\n"
	// nativeStaticInstallCopy writes the step into the image; the resolve
	// phase reads it as "this build installs a static site's dependencies".
	nativeStaticInstallCopy = "COPY --chmod=0755 <<'" + nativeStaticInstallEOF + "' " + nativeStaticInstallPath + "\n"
	// nativeStaticInstallDone is the line the step prints last, however it
	// ends, so the log filter can announce the build command after the
	// install's output, where Render's log has it (w8-routine/468). The
	// filter drops it, and so does a failure's summary.
	nativeStaticInstallDone = "bex-install-deps-done"
	// nativeStaticInstallFailed is the line the step prints last instead
	// when an install fails and so ends the build, so the filter and the
	// failure's summary name the install, not the build command, that never
	// ran (w41/m13). Both drop it.
	nativeStaticInstallFailed = "bex-install-deps-failed"
	// nativeStaticInstallEnv tells the filter that the build's command step
	// carries the install, so it waits for nativeStaticInstallDone.
	nativeStaticInstallEnv = "BEX_BUILD_INSTALLS_DEPS"
	// nativeStaticInstallOpening opens each install's first line, Render's
	// `==> Installing dependencies with <manager>...` or `==> Installing
	// dependencies from requirements.txt...`. The filter prints the resolve
	// phase's narration after an npm, Yarn or pnpm one, where Render's log has
	// the Node.js version lines (NativeInstallNarrationEnv, w41/029), and a
	// requirements.txt's Python lines after the pip one
	// (nativePipNarrationFile, w41/039).
	nativeStaticInstallOpening = "==> Installing dependencies "
	// nativeStaticPipInstall ends the pip install's opening line.
	nativeStaticPipInstall = "from requirements.txt"
	// nativeStaticInstallVerdict is the failure reason's verdict on an
	// install that ended the build, a format of its exit code. The log does
	// not print it: Render's goes from the manager's error to `==> Build
	// failed 😞` (w41/027).
	nativeStaticInstallVerdict = "dependency installation exited with code %s. Set SKIP_INSTALL_DEPS=true to install dependencies in the build command instead"
)

// nativeStaticInstallScript decides at build time, under the effective
// environment and in the service's root directory, as the authored command
// will run; its checks are bash builtins, so a narrow PATH cannot skew them.
//
// A package.json gets the project of the one package manager its lockfiles
// and packageManager field name, as Render runs yarn or npm install (w8/m90):
// an npm project (an npm lockfile, or none) with `npm install --include=dev`,
// a Yarn Classic one with `yarn install --production=false`, and a pnpm one
// (w41/m13) with `pnpm install --prod=false`, each keeping a current
// lockfile's versions and adding the build tools a NODE_ENV=production
// environment would otherwise omit. Yarn and pnpm also refuse a stale
// lockfile (--frozen-lockfile, given only when there is one; Yarn since
// w41/028), and pnpm runs the version packageManager names, which bex's pnpm
// switches to. An npm lockfile beside yarn.lock names Yarn, and beside
// pnpm-lock.yaml pnpm, as Render installs such a project with that manager
// (w41/028, w41/037); yarn.lock beside pnpm-lock.yaml still names two. A Bun
// project, a Yarn 2+ project (its lockfile, or packageManager naming it, which
// the installed Yarn 1 refuses), and one whose signals name more than one
// manager are left to the build command, with a line saying so. A Gemfile
// gets `bundle install` from the Ruby the resolve phase adds for it (w8/m105),
// as Render's Jekyll quickstart builds with a bare `bundle exec jekyll build`.
// A requirements.txt gets `pip install -r requirements.txt` last, into the
// virtualenv the resolve phase makes with the Python it adds for it (w41/035),
// as Render's pre-build phase installs one after the package.json and Gemfile
// dependencies (Render community topics 417, 2021, and 6768, 2022).
//
// A failed install ends the build before the authored command, as Render's
// does (pnpm and Yarn since w41/m13, npm and Bundler since w41/027, pip since
// w41/035): its exit status is the step's and its last line
// nativeStaticInstallFailed, so a Gemfile or requirements.txt beside a
// project whose install failed is not installed. Only this step's processes
// gain the image's tool directories after the service's PATH; the authored
// command keeps its PATH exactly.
//
// Each install opens with Render's line for its manager (w6/m786):
// `==> Installing dependencies with npm...` (Anaxagorius/S.I.R.E.#24, 2026),
// `==> Installing dependencies with Yarn...` and `==> Installing dependencies
// with bundler...` (Render logs of 2019 and 2022, docs/ADR018/logs.md),
// `==> Installing dependencies with pnpm...` (pnpm/pnpm#14553, 2026) and
// `==> Installing dependencies from requirements.txt...` (topic 6768, 2022).
// Unless an install ended the build, its last line is nativeStaticInstallDone.
var nativeStaticInstallScript = `#!/bin/bash
trap 'echo ` + nativeStaticInstallDone + `' EXIT
case "${SKIP_INSTALL_DEPS:-}" in
  [Tt][Rr][Uu][Ee]) echo "==> Skipping dependency installation (SKIP_INSTALL_DEPS=true)"; exit 0 ;;
esac
tools="${PATH:+$PATH:}/usr/local/bin:/usr/bin:/bin"
run_install() {
  local what=$1
  shift
  echo "` + nativeStaticInstallOpening + `$what..."
  PATH=$tools "$@"
  local status=$?
  [ "$status" -eq 0 ] && return
  trap 'echo ` + nativeStaticInstallFailed + `' EXIT
  exit "$status"
}
javascript() {
  local signals= managers= yarn_declared= npm_lock=npm frozen= manifest head
  signal() {
    signals="$signals $2"
    [[ " $managers " == *" $1 "* ]] || managers="$managers $1"
  }
  # Render installs with Yarn when yarn.lock sits beside an npm lockfile,
  # which Yarn warns about (w41/028), and with pnpm when pnpm-lock.yaml does
  # (w41/037).
  [ -e yarn.lock ] && npm_lock=yarn
  [ -e pnpm-lock.yaml ] && npm_lock=pnpm
  for lock in npm-shrinkwrap.json package-lock.json; do [ -e "$lock" ] && signal "$npm_lock" "$lock"; done
  [ -e yarn.lock ] && signal yarn yarn.lock
  [ -e pnpm-lock.yaml ] && signal pnpm pnpm-lock.yaml
  for lock in ` + strings.Join(nativeBunLockfiles, " ") + `; do [ -e "$lock" ] && signal bun "$lock"; done
  manifest=$(<package.json)
  if [[ $manifest =~ \"packageManager\"[[:space:]]*:[[:space:]]*\"(npm|yarn|pnpm|bun)@([^\"]*)\" ]]; then
    [ "${BASH_REMATCH[1]}" = yarn ] && yarn_declared=${BASH_REMATCH[2]}
    signal "${BASH_REMATCH[1]}" "packageManager ${BASH_REMATCH[1]}@${BASH_REMATCH[2]}"
  fi
  skip() {
    echo "==> Not installing dependencies automatically: $1 (${signals# }); install them in the build command"
  }
  case "$managers" in
    "" | " npm")
      run_install "with npm" npm install --include=dev ;;
    " yarn")
      # A Yarn 2+ lockfile has a __metadata block after its short comment
      # header; Yarn Classic's has none.
      if ! [[ -z $yarn_declared || $yarn_declared == 1 || $yarn_declared == 1.* ]]; then
        skip "this is a Yarn 2+ project"
        return
      fi
      if [ -f yarn.lock ]; then
        mapfile -n 8 -t head < yarn.lock
        if [[ ${head[*]} == *__metadata:* ]]; then
          skip "this is a Yarn 2+ project"
          return
        fi
        frozen=--frozen-lockfile
      fi
      run_install "with Yarn" yarn install $frozen --production=false --non-interactive ;;
    " pnpm")
      [ -f pnpm-lock.yaml ] && frozen=--frozen-lockfile
      run_install "with pnpm" pnpm install $frozen --prod=false ;;
    " "*" "*) skip "more than one package manager is named" ;;
    *) skip "this is a${managers} project" ;;
  esac
}
[ -f package.json ] && javascript
if [ -f Gemfile ]; then
  if PATH=$tools command -v bundle >/dev/null; then
    run_install "with bundler" bundle install
  else
    echo "==> Not installing Gemfile dependencies automatically: Bundler is not available; install them in the build command"
  fi
fi
if [ -f requirements.txt ]; then
  if [ -x ` + nativePythonVenv + `/bin/pip ]; then
    run_install "` + nativeStaticPipInstall + `" ` + nativePythonVenv + `/bin/pip install -r requirements.txt
  else
    echo "==> Not installing requirements.txt dependencies automatically: Python is not available; install them in the build command"
  fi
fi
exit 0
`

// nativeStaticInstall returns the Dockerfile lines that carry the install
// step and the RUN prefix that invokes it, for a native Node static build. A
// site publishing its whole root directory gets neither: installed modules
// would be published with it.
func nativeStaticInstall(o Options) (copyLines, runPrefix string) {
	if !nativeStaticInstalls(o) {
		return "", ""
	}
	return nativeStaticInstallCopy + nativeStaticInstallScript + nativeStaticInstallEOF + "\n",
		nativeStaticInstallStep
}

// nativeStaticInstalls reports whether o's build gets the install step.
func nativeStaticInstalls(o Options) bool {
	return o.StaticSite && nativeRuntime(o) == nativeNodeRuntime && !publish.PublishesRoot(o.StaticPublishPath)
}

// A native static site's build step ends by checking the publish directory,
// as Render's build does: a command that succeeded but left no such directory
// fails the build with Render's sentence before anything is uploaded, so the
// log never reports success first (w8/291). The path is checked from the
// image's working directory, its root directory (nativeSourceDir), where the
// publish Job's extract looks for it. A command that replaces the EXIT trap,
// or execs, skips the check, and extract still fails the publish.
const (
	// nativePublishCheckExit is the build step's exit for that failure.
	nativePublishCheckExit = "86"
	// nativePublishCheckVar carries the path into the check.
	nativePublishCheckVar = "bex_publish_dir"
	// nativePublishMissing and nativePublishMissingEnd frame the sentence
	// the check prints after the narration arrow, the publish Job's sentence.
	nativePublishMissing    = renderlog.MissingPublishDirectoryHead
	nativePublishMissingEnd = renderlog.MissingPublishDirectoryEnd
	// nativePublishCheckHead and nativePublishCheckTail frame the directory
	// the check looks from (nativePublishCheck).
	nativePublishCheckHead = `bex_publish_check() { bex_status=$?; [ "$bex_status" -eq 0 ] || exit "$bex_status"; (cd `
	nativePublishCheckTail = ` && [ -d "$` + nativePublishCheckVar + `" ]) && exit 0; printf '==> ` + nativePublishMissing + `%s` + nativePublishMissingEnd + `\n' "$` + nativePublishCheckVar + `"; exit ` + nativePublishCheckExit + `; }
trap bex_publish_check EXIT
`
)

// nativePublishCheck runs as the step's shell exits, looking from dir; the
// authored command follows it, so its own exit status is what the check sees.
// dir is a source directory, whose parts need no quoting (nativeSourceParts).
func nativePublishCheck(dir string) string {
	return nativePublishCheckHead + dir + nativePublishCheckTail
}

// cutPublishCheck is what follows the publish check in command, from any
// directory; ok is false when command holds none.
func cutPublishCheck(command string) (rest string, ok bool) {
	if _, after, found := strings.Cut(command, nativePublishCheckHead); found {
		_, rest, ok = strings.Cut(after, nativePublishCheckTail)
	}
	return rest, ok
}

// nativePublishCheckStep is the check's prefix for o's build step: a static
// site whose publish path is set and is not its root; "" otherwise.
func nativePublishCheckStep(o Options) string {
	if !o.StaticSite || strings.TrimSpace(o.StaticPublishPath) == "" || publish.PublishesRoot(o.StaticPublishPath) {
		return ""
	}
	return nativePublishCheckVar + "=" + shellSingleQuote(o.StaticPublishPath) + "\n" + nativePublishCheck(nativeSourceDir(o))
}
