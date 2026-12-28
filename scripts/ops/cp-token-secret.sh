#!/usr/bin/env bash
set -euo pipefail
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/secret-install.sh
. "$script_dir/lib/secret-install.sh"
# shellcheck source=lib/start-inputs.sh
. "$script_dir/lib/start-inputs.sh"

# Install the internal control-plane API bearer token (w1/m53) without ever
# rendering its bytes to stdout or checking them into Git.
#
# bex-api's internal tenant API on :8091 (BEX_CP_ADDR) grants workspace-admin and
# performs cross-tenant writes; it is reachable from platform-namespace pods
# (bex-system/traefik/monitoring). bex-api reads this token from the
# bex-control-plane Secret (key `token`) and refuses to start the :8091 listener
# when it is empty (requireCPAuth), so this Secret must exist BEFORE the w1/m53
# deployment change rolls, or the pod crash-loops with a clear fatal log.
#
# Value precedence:
#   1. $BEX_CP_TOKEN from the environment (e.g. sourced from .env).
#   2. An existing in-cluster bex-control-plane Secret — reused as-is (idempotent
#      re-runs never rotate it).
#   3. A freshly generated 256-bit random token (first install).
# Set ROTATE=1 to force a new random token even when one already exists (existing
# callers must be updated with the new value).

namespace="${BEX_SYSTEM_NAMESPACE:-bex-system}"
secret_name="bex-control-plane"

for command in kubectl jq; do
  command -v "$command" >/dev/null || { echo "missing required command: $command" >&2; exit 1; }
done

# Base64, and empty only when there is no Secret: a read that fails stops here,
# since taking it for a missing token would rotate the one in use.
existing="$(kubectl -n "$namespace" get secret "$secret_name" --ignore-not-found -o jsonpath='{.data.token}')"
secret_value="${BEX_CP_TOKEN:-}"

if [[ -z "$secret_value" && "${ROTATE:-0}" != "1" ]]; then
  # Reuse the existing token so re-runs are idempotent.
  secret_value="$(base64 --decode <<<"$existing")"
fi

if [[ -z "$secret_value" ]]; then
  command -v openssl >/dev/null || { echo "missing required command: openssl (needed to generate a token)" >&2; exit 1; }
  secret_value="$(openssl rand -hex 32)"
  echo "generated a new 256-bit control-plane token"
fi

new_token=1
[[ "$existing" != "$(secret_b64 "$secret_value")" ]] || new_token=0
apply_secret "$namespace" "$secret_name" Opaque token "$secret_value"
unset secret_value existing
echo "installed $secret_name in namespace $namespace; control-plane API now requires a bearer"

# bex-api reads BEX_CP_TOKEN once at startup, so a new token needs new pods. An
# unchanged one does not: a deploy runs this before Argo CD has synced its pin,
# and a restart here only rolled bex-api onto the image it already ran
# (w33/m1199). What the restarted pods read is recorded, so the deploy's own
# wait (operator-pins.sh api) does not restart them again for this change.
if [[ "$new_token" = 0 ]]; then
  echo "the token is unchanged: bex-api not restarted"
elif [[ -z "$(kubectl -n "$namespace" get deployment bex-api --ignore-not-found -o name)" ]]; then
  echo "the token is new and bex-api is not deployed yet: nothing to restart"
else
  readable=1
  read_start_inputs "$namespace" bex-api || readable=0
  restart_once "$namespace" bex-api "its control-plane token changed"
  [[ "$readable" = 0 ]] || record_start_inputs "$namespace" bex-api
fi
