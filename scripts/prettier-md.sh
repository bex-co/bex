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
set -euo pipefail

here=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
# shellcheck source=lib/toolchains-path.sh
. "$here/lib/toolchains-path.sh"
toolchains_path npx
if ! command -v npx >/dev/null 2>&1; then
  echo "prettier-md: no npx on PATH or under ~/.local/toolchains/node-*/bin; install Node" >&2
  exit 127
fi
if [ "$#" = 0 ]; then
  cd "$here/.."
  set -- "**/*.md"
fi
exec npx --yes prettier@3.4.2 --write "$@"
