#!/usr/bin/env bash
# Create the Kubernetes Secret bex-api consumes for Connect Slack (w6/m1034,
# docs/ADR052-notifications.md § Slack destination), out-of-band of GitOps: the
# client secret is a credential and never lives in git or Argo-managed manifests.
#
# Reads the repo-local .env (gitignored; never commit or print it). Keys:
#   BEX_SLACK_CLIENT_SECRET  the Slack app's client secret (Basic Information)
#
# Put the app's client ID, which is no secret, in
# lego/operator/config/prod/api-settings.yaml as BEX_SLACK_CLIENT_ID and let it
# deploy first: bex-api refuses to start with the secret alone.
#
# The Secret's key names are what lego/operator/config/api/deployment.yaml
# references via secretKeyRef (optional: without it Slack is unavailable).
#
# Usage: scripts/slack-app-secret.sh             # create/update the Secret (idempotent)
#        DRY_RUN=1 scripts/slack-app-secret.sh   # print what would be applied (names only)
# Requires: kubectl (respects $KUBECONFIG).
set -euo pipefail
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$(dirname "$0")/.."
# shellcheck source=ops/lib/secret-install.sh
. "$script_dir/ops/lib/secret-install.sh"

NS=bex-system

if [ -f .env ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
fi

# require NAME: assert the key exists and is non-empty. Never prints the value.
require() {
  local name="$1"
  [ -n "${!name:-}" ] || { echo "error: $name is missing or empty (.env or environment)" >&2; exit 1; }
}

require BEX_SLACK_CLIENT_SECRET

if [ "${DRY_RUN:-}" = "1" ]; then
  echo "would ensure namespace $NS"
  echo "would apply secret $NS/bex-slack-app (keys: client-secret)"
  exit 0
fi

kubectl get namespace "$NS" >/dev/null 2>&1 || kubectl create namespace "$NS" >/dev/null

apply_secret "$NS" bex-slack-app Opaque \
  client-secret "$BEX_SLACK_CLIENT_SECRET"

echo "applied secret $NS/bex-slack-app"
