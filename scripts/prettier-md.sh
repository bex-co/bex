#!/usr/bin/env bash
# prettier-md.sh — format markdown with the prettier docs.yml checks it with,
# from any shell (w5/227).
#
#   bash scripts/prettier-md.sh [PATH...]
#
# PATHs (files or globs) are read from the caller's directory. With none, it
# formats "**/*.md" from the repository root, whose .prettierignore applies, as
# docs.yml does. A non-interactive shell on a dev host may lack the
# ~/.local/toolchains Node an interactive one has, and a bare `npx` there exits
# 127, so when npx is missing this appends that Node to PATH first
# (scripts/lib/toolchains-path.sh, as ship-gates.sh does); an npx already on
# PATH wins. The exit status is prettier's.
#
# A path under a private board (.internal/, see .claude/skills/loopx/SKILL.md
# § Private boards) is gitignored and listed in .prettierignore, so prettier's
# default ignore files would skip it without a word. Such paths are formatted
# in a run of their own that ignores nothing. Pass options as --name=value, so
# their values are not read as paths.
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib/toolchains-path.sh
. "$here/lib/toolchains-path.sh"
toolchains_path npx
if ! command -v npx >/dev/null 2>&1; then
  echo "prettier-md: no npx on PATH or under ~/.local/toolchains/node-*/bin; install Node" >&2
  exit 127
fi
opts=() public=() private=()
for arg in "$@"; do
  case "$arg" in
    -*) opts+=("$arg") ;;
    .internal/* | ./.internal/* | */.internal/*) private+=("$arg") ;;
    *) public+=("$arg") ;;
  esac
done
if [ "${#public[@]}" = 0 ] && [ "${#private[@]}" = 0 ]; then
  cd "$here/.."
  public=("**/*.md")
fi
status=0
if [ "${#public[@]}" -gt 0 ]; then
  npx --yes prettier@3.4.2 --write ${opts[@]+"${opts[@]}"} "${public[@]}" || status=$?
fi
if [ "${#private[@]}" -gt 0 ]; then
  npx --yes prettier@3.4.2 --write --ignore-path /dev/null ${opts[@]+"${opts[@]}"} "${private[@]}" || status=$?
fi
exit "$status"
