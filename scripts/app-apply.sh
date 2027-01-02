#!/usr/bin/env bash
# Apply a Render Blueprint through bex-api's one authoritative compiler.
#
# Usage: BEX_API_URL=https://api.example BEX_API_TOKEN=... \
#   scripts/app-apply.sh <render.yaml | project-dir>
#
# An omitted path in a project directory discovers render.yaml first, then the
# legacy bex.yml filename alias. This helper intentionally performs no YAML
# parsing and never writes App/Database CRs directly: API validation and deploy
# have the same compiler, authorization, action plan, and sync rules as every
# other public surface.
set -euo pipefail
# shellcheck source=scripts/ops/lib/curl-auth.sh
source "$(dirname "${BASH_SOURCE[0]}")/ops/lib/curl-auth.sh"

input_path="${1:?usage: scripts/app-apply.sh <render.yaml | project-dir>}"
if [ -d "$input_path" ]; then
  canonical="$input_path/render.yaml"
  legacy="$input_path/bex.yml"
  if [ -f "$canonical" ] && [ -f "$legacy" ]; then
    echo "error: both render.yaml and legacy bex.yml exist; pass an explicit path" >&2
    exit 1
  fi
  if [ -f "$canonical" ]; then input_path="$canonical"
  elif [ -f "$legacy" ]; then
    input_path="$legacy"
    echo "warning: bex.yml is a deprecated filename-only alias; rename it to render.yaml" >&2
  else
    echo "error: no render.yaml (or legacy bex.yml) found in $1" >&2
    exit 1
  fi
fi
[ -f "$input_path" ] || { echo "error: $input_path not found" >&2; exit 1; }

: "${BEX_API_URL:?set BEX_API_URL to the bex-api base URL}"
: "${BEX_API_TOKEN:?set BEX_API_TOKEN to a Bearer API key or OAuth token}"

api_url="${BEX_API_URL%/}"
owner_id="${BEX_OWNER_ID:-}"
confirm="${BEX_CONFIRM:-}"
# The request goes to curl as a file (mktemp makes it mode 0600): one argument
# holds at most 128 KiB on Linux, and arguments are not private.
payload="$(mktemp)"
trap 'rm -f -- "$payload"' EXIT

if [ "${DRY_RUN:-}" = "1" ]; then
  endpoint="/v1/blueprints/validate"
  jq -n --rawfile manifest "$input_path" --arg ownerId "$owner_id" '{ownerId: $ownerId, bexYaml: $manifest}' > "$payload"
else
  endpoint="/v1/blueprints/deploy"
  # BEX_REPO and BEX_BRANCH are null, left out, when unset. One that is set and
  # empty is sent as it is, which the API refuses rather than deploy the file's own.
  jq -n --rawfile manifest "$input_path" \
    --arg ownerId "$owner_id" --arg confirm "$confirm" \
    '{ownerId: $ownerId, repo: env.BEX_REPO, branch: env.BEX_BRANCH, confirm: $confirm, bexYaml: $manifest}' > "$payload"
fi

bex_curl_bearer BEX_API_TOKEN --fail-with-body --silent --show-error \
  --request POST "$api_url$endpoint" \
  --header "Content-Type: application/json" \
  --data-binary "@$payload"
