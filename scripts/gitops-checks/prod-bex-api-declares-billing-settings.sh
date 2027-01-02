#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/prod-bex-api-declares-billing-settings.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# These decide what customers are charged, and bex-api starts without any of
# them: with no epoch it bills up to 34 days back, with no portal configuration
# customers can cancel the subscription it bills through, and with no gate usage
# runs up unpaid. A value taken from a Secret is refused as well: the installer
# (scripts/stripe-billing-secret.sh) writes credentials alone.
echo "==> prod bex-api declares its billing settings in Git"
render="$(gitops_render bex-operator-prod)"
setting() {
  NAME="$1" yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-api") |
    [.spec.template.spec.containers[].env[]? | select(.name == strenv(NAME)) | .value // "(no value)"] | join(" ")' "$render" | sed '/^$/d'
}
expect() { # NAME REGEX WHAT
  local got
  got="$(setting "$1")"
  grep -Eqx -- "$2" <<<"$got" || {
    echo "FAIL: prod bex-api must declare $1 once as $3 (lego/operator/config/prod/api-settings.yaml), got: '$got'" >&2
    fail=1
  }
}
expect BEX_STRIPE_EPOCH '[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(Z|[+-][0-9]{2}:[0-9]{2})' "an RFC 3339 time"
expect BEX_STRIPE_PORTAL_CONFIGURATION_ID 'bpc_[A-Za-z0-9]+' "bex's own portal configuration (bpc_*)"
expect BEX_REQUIRE_PAYMENT_METHOD '1|all' "1 or all"
code="$(setting BEX_STRIPE_TAX_CODE)" behavior="$(setting BEX_STRIPE_TAX_BEHAVIOR)"
if [ -n "$code$behavior" ]; then
  expect BEX_STRIPE_TAX_CODE 'txcd_[0-9]+' "a txcd_* code, beside BEX_STRIPE_TAX_BEHAVIOR"
  expect BEX_STRIPE_TAX_BEHAVIOR 'exclusive|inclusive' "exclusive or inclusive, beside BEX_STRIPE_TAX_CODE"
fi
