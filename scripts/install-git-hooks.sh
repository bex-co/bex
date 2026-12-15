#!/usr/bin/env bash
# install-git-hooks.sh — point this clone's git at scripts/githooks (w2/134).
# Idempotent: run it as often as you like. It sets the clone-local
# core.hooksPath, which wins over a user-level one, so the pre-push hook runs
# in every clone that has run this once. `bash scripts/install-git-hooks.sh
# --check` only reports (exit 1 when not installed).
set -euo pipefail
root=$(cd "$(dirname "$0")/.." && pwd)
cd "$root"
want=scripts/githooks
have=$(git config --local --get core.hooksPath || true)
if [ "$have" = "$want" ]; then
  echo "git hooks: already installed ($want)"
  exit 0
fi
if [ "${1:-}" = "--check" ]; then
  echo "git hooks: not installed (run: bash scripts/install-git-hooks.sh)" >&2
  exit 1
fi
[ -x "$want/pre-push" ] || { echo "git hooks: $want/pre-push is missing or not executable" >&2; exit 1; }
git config --local core.hooksPath "$want"
echo "git hooks: installed ($want${have:+, replacing $have})"
