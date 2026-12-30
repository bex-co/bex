#!/usr/bin/env bash
# Every tracked shell script passes ShellCheck at warning severity, with the
# settings in .shellcheckrc, and scripts/quiet_grep_guard.py: none under
# pipefail pipes a variable or yq into grep -q. scripts.yml runs it, and
# ship-gates.sh's gate 32.
#
#   bash scripts/shellcheck-validate.sh
#
# A new script needs no line anywhere. A finding that is wrong gets a
# `# shellcheck disable=SCnnnn # why` on its line, or above a file's first
# command when the whole file is written that way.
#
# The binary is the release below: the one on PATH when it is that version (CI
# installs it), else checksum-verified and downloaded once into
# ${BEX_SHELLCHECK_CACHE:-~/.cache/bex-shellcheck}. SHELLCHECK_ROOT overrides
# the repository for the self-test (scripts/shellcheck-validate.test.sh).
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
cd "${SHELLCHECK_ROOT:-$here/..}"

readonly version=0.11.0
bin=shellcheck
if [ "$("$bin" --version 2>/dev/null | sed -n 's/^version: //p')" != "$version" ]; then
  case "$(uname -s)_$(uname -m)" in
    Darwin_arm64) platform=darwin.aarch64 sha=56affdd8de5527894dca6dc3d7e0a99a873b0f004d7aabc30ae407d3f48b0a79 ;;
    Darwin_x86_64) platform=darwin.x86_64 sha=3c89db4edcab7cf1c27bff178882e0f6f27f7afdf54e859fa041fca10febe4c6 ;;
    Linux_aarch64 | Linux_arm64) platform=linux.aarch64 sha=12b331c1d2db6b9eb13cfca64306b1b157a86eb69db83023e261eaa7e7c14588 ;;
    Linux_x86_64) platform=linux.x86_64 sha=8c3be12b05d5c177a04c29e3c78ce89ac86f1595681cab149b65b97c4e227198 ;;
    *)
      echo "shellcheck-validate: no pinned ShellCheck build for $(uname -sm)" >&2
      exit 2
      ;;
  esac
  cache="${BEX_SHELLCHECK_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/bex-shellcheck}/$version"
  bin="$cache/shellcheck"
  if [ ! -x "$bin" ]; then
    tmp=$(mktemp -d)
    trap 'rm -rf "$tmp"' EXIT
    bash "$here/ci-fetch-verified.sh" \
      "https://github.com/koalaman/shellcheck/releases/download/v$version/shellcheck-v$version.$platform.tar.xz" \
      "$sha" "$tmp/shellcheck.tar.xz" 4 >&2 || {
      echo "shellcheck-validate: could not fetch ShellCheck $version for $platform" >&2
      exit 2
    }
    tar -xJf "$tmp/shellcheck.tar.xz" -C "$tmp"
    mkdir -p "$cache"
    # Renamed into place, so a concurrent run never runs a half-written file.
    mv "$tmp/shellcheck-v$version/shellcheck" "$bin.$$"
    mv -f "$bin.$$" "$bin"
  fi
fi

# Left out: the board, which checkouts leave out; a vendored skill; and two
# files whose every edit publishes an image, until one is edited anyway.
scripts=$(git ls-files -- '*.sh' scripts/githooks/pre-push ':!.pm' ':!.claude/skills/security-audit' \
  ':!deploy/pg-operand/check.sh' ':!lego/agent-image/bex-agent-tools.sh')
# gitops-validate.sh's checks share one shell, so each reads what earlier ones
# set: they are checked through it, not one by one. That run reports
# gitops-validate.sh's own findings too, so no batch reads the file again, and
# it is the longest run of all, so it starts first, beside the batches (w37/094).
shared=$(sed -n 's/^\. \(scripts\/gitops-checks\/.*\)$/\1/p' scripts/gitops-validate.sh)
rc=0
"$bin" --severity=warning --format=gcc --check-sourced scripts/gitops-validate.sh </dev/null &
sourced=$!
grep -vxF -e scripts/gitops-validate.sh -e "$shared" <<<"$scripts" | xargs -P4 -n8 "$bin" --severity=warning --format=gcc || rc=1
wait "$sourced" || rc=1
[ "$rc" = 0 ] ||
  echo "shellcheck-validate: ShellCheck $version found the above; fix each, or say why it is wrong in a disable directive" >&2
# What ShellCheck does not see: a pipe into grep -q under pipefail, which can
# read a match as a miss (w22/148).
python3 -B "$here/quiet_grep_guard.py" <<<"$scripts" || rc=1
[ "$rc" = 0 ] || exit 1
echo "shellcheck-validate: $(wc -l <<<"$scripts" | tr -d ' ') shell scripts pass ShellCheck $version and quiet_grep_guard.py"
