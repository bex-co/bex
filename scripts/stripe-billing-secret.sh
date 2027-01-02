#!/usr/bin/env bash
# Install the Stripe credentials of direct billing out of band as
# bex-system/bex-stripe. The Secret is deliberately not committed or rendered
# by GitOps; the bex-api Deployment only carries optional secretKeyRefs.
#
# Values come from the environment or the repo-local, gitignored .env:
#   BEX_STRIPE_SECRET_KEY       dedicated rk_test_*/rk_live_* runtime key
#   BEX_STRIPE_PUBLISHABLE_KEY  matching pk_test_*/pk_live_* Stripe.js key
#   BEX_STRIPE_WEBHOOK_SECRET   whsec_* for /v1/webhooks/stripe
#
# Everything else about billing is no secret and is committed in
# lego/operator/config/prod/api-settings.yaml: the payment gate, the export
# floor (BEX_STRIPE_EPOCH), the coupon, the portal, dunning and tax. This script
# reads the two a key must never run without back from the cluster and refuses to
# install one before they are deployed.
#
# Usage:
#   scripts/stripe-billing-secret.sh
#   DRY_RUN=1 scripts/stripe-billing-secret.sh
#
# kubectl respects KUBECONFIG/current-context. Secret material reaches it on
# stdin; it is never printed, written to disk or placed in process arguments.
set -euo pipefail
cd "$(dirname "$0")/.."

namespace="${BEX_SYSTEM_NAMESPACE:-bex-system}"
secret_name="${BEX_STRIPE_SECRET_NAME:-bex-stripe}"

env_file="${BEX_STRIPE_ENV_FILE:-.env}"
if [ -f "$env_file" ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env "$env_file" || exit 1
fi

require() {
  local name="$1" value="${!1:-}"
  [ -n "$value" ] || { echo "error: $name is missing or empty (.env or environment)" >&2; exit 1; }
}

require BEX_STRIPE_SECRET_KEY
require BEX_STRIPE_PUBLISHABLE_KEY

case "$BEX_STRIPE_SECRET_KEY" in
  rk_test_*) stripe_mode='test' ;;
  rk_live_*)
    [ "${BEX_STRIPE_ALLOW_LIVE:-0}" = 1 ] || {
      echo "error: live restricted keys are refused by default; BEX_STRIPE_ALLOW_LIVE=1 is a separate future go-live decision" >&2
      exit 1
    }
    stripe_mode=live
    ;;
  *)
    echo "error: BEX_STRIPE_SECRET_KEY must be a dedicated restricted key (rk_test_* or rk_live_*); refusing an unrestricted or non-Stripe credential" >&2
    exit 1
    ;;
esac

case "$stripe_mode:$BEX_STRIPE_PUBLISHABLE_KEY" in
  test:pk_test_*|live:pk_live_*) ;;
  *) echo "error: BEX_STRIPE_PUBLISHABLE_KEY must match the restricted key's test/live mode" >&2; exit 1 ;;
esac

# The test endpoint created by the operator setup flow is also kept in the
# macOS login keychain. This fallback keeps whsec_* out of shell history and
# .env; it is test-only by construction and is never consulted for rk_live_*.
if [ "$stripe_mode" = test ] && [ -z "${BEX_STRIPE_WEBHOOK_SECRET:-}" ] && command -v security >/dev/null; then
  BEX_STRIPE_WEBHOOK_SECRET="$(security find-generic-password -s bex-stripe-test-webhook -w 2>/dev/null || true)"
fi
require BEX_STRIPE_WEBHOOK_SECRET
case "$BEX_STRIPE_WEBHOOK_SECRET" in
  whsec_*) ;;
  *) echo "error: BEX_STRIPE_WEBHOOK_SECRET must start with whsec_" >&2; exit 1 ;;
esac

command -v kubectl >/dev/null || { echo "error: kubectl is required" >&2; exit 1; }
command -v jq >/dev/null || { echo "error: jq is required" >&2; exit 1; }

# setting NAME: the value bex-api's Deployment gives NAME, empty when it gives
# none or takes it from a Secret.
settings="lego/operator/config/prod/api-settings.yaml"
deployment="$(kubectl -n "$namespace" get deployment/bex-api -o json)" || {
  echo "error: could not read $namespace/bex-api; deploy it with its Stripe settings ($settings) before its key" >&2
  exit 1
}
setting() {
  jq -r --arg name "$1" '[.spec.template.spec.containers[].env[]? | select(.name == $name) | .value // empty][0] // ""' <<<"$deployment"
}
# The export floor: usage from before it is never billed. After a database
# restore it has to be raised first, or Stripe is sent the same usage twice
# (docs/runbooks/control-plane-restore.md §6).
epoch="$(setting BEX_STRIPE_EPOCH)"
[ -n "$epoch" ] || {
  echo "error: the deployed bex-api has no BEX_STRIPE_EPOCH of its own; set it in $settings and let it deploy first" >&2
  exit 1
}
# Without the scoped portal configuration (w4/m81 t003), portal sessions fall
# back to the account's default one, which either errors (none activated) or
# allows subscription cancellation and plan changes, breaking the
# one-subscription-per-workspace invariant the scoped bpc_* keeps. Provision it
# with `stripe-billing-setup.py --live --dashboard-url https://dashboard.bex.co`.
if [ "$stripe_mode" = live ]; then
  case "$(setting BEX_STRIPE_PORTAL_CONFIGURATION_ID)" in
    bpc_*) ;;
    *) echo "error: live mode requires BEX_STRIPE_PORTAL_CONFIGURATION_ID (a bpc_*) in $settings, deployed first; the account-default portal allows subscription cancellation" >&2; exit 1 ;;
  esac
fi

if [ "${DRY_RUN:-0}" = "1" ]; then
  echo "would apply Secret $namespace/$secret_name (keys: BEX_STRIPE_SECRET_KEY BEX_STRIPE_PUBLISHABLE_KEY BEX_STRIPE_WEBHOOK_SECRET)"
  echo "mode=$stripe_mode epoch=$epoch"
  exit 0
fi

. scripts/ops/lib/secret-install.sh
apply_secret "$namespace" "$secret_name" Opaque \
  BEX_STRIPE_SECRET_KEY "$BEX_STRIPE_SECRET_KEY" \
  BEX_STRIPE_PUBLISHABLE_KEY "$BEX_STRIPE_PUBLISHABLE_KEY" \
  BEX_STRIPE_WEBHOOK_SECRET "$BEX_STRIPE_WEBHOOK_SECRET"

kubectl -n "$namespace" rollout restart deployment/bex-api >/dev/null
kubectl -n "$namespace" rollout status deployment/bex-api --timeout=300s >/dev/null

echo "installed $namespace/$secret_name for Stripe $stripe_mode mode, billing usage from $epoch on; bex-api rollout is ready"
