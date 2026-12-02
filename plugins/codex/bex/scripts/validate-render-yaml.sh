#!/usr/bin/env bash
# Validates a Blueprint with `bex blueprints validate`: the Codex plugin's
# helper, adapted from Render's scripts/validate-render-yaml.sh
# (render-oss/render-codex-plugin, MIT). With no argument the CLI validates
# ./render.yaml; any argument is passed through.
set -euo pipefail

if ! command -v bex &>/dev/null; then
  echo "[bex plugin] bex CLI not found. Install it to validate render.yaml:"
  echo "  https://bex.co/docs/cli#install-bex"
  exit 0
fi

exec bex blueprints validate "$@"
