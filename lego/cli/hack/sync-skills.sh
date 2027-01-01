#!/usr/bin/env bash
# Regenerates lego/cli/internal/skills/pack from render-oss/skills at the
# commit pinned in internal/skills/packgen (w8/m143), and the agent plugins
# that carry it (w4/m631, w4/m745). Re-run after changing the pin or the
# rewrite rules, then review the diff.
set -euo pipefail
cd "$(dirname "$0")/.."
commit="$(sed -n 's/^const UpstreamCommit = "\(.*\)"$/\1/p' internal/skills/packgen/packgen.go)"
src="$(mktemp -d)"
trap 'rm -rf "$src"' EXIT
# An option of clone, not of git: the clone keeps it, so the checkout below
# writes a link as a plain file too, and the pack holds only upstream's text.
git clone -q --config core.symlinks=false https://github.com/render-oss/skills.git "$src"
git -C "$src" checkout -q "$commit"
go run ./hack/skillspack "$src" internal/skills/pack
go run ./hack/plugins
