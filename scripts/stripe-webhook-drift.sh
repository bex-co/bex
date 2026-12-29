#!/usr/bin/env bash
# stripe-webhook-drift.sh — assert bex's live Stripe webhook endpoint still
# agrees with the code that consumes it.
#
# Why this exists: on 2026-09-16 the endpoint was configured correctly and
# nothing enforced it. Two drifts are silent and unrecoverable if they happen:
#
#   1. enabled_events losing a type bex handles — those events simply never
#      arrive. Nothing errors, nothing retries, nothing logs.
#   2. api_version leaving stripe-go's API release. The receiver dispatches any
#      version, but the lifecycle, trust and customer.updated handlers decode
#      the payload, which a new release may reshape, so another release is
#      drift (it pages BillingWebhookDrift). A different date within the
#      SDK's release is skew: a note, and an optional rotation (runbook §5).
#
# The bex endpoint is identified by its receiver: the URL without its query, so
# an endpoint a rotation created (`?version=<api version>`, runbook §5) is
# found too. Two enabled ones mean a rotation left half done: bex-api holds
# one signing secret, so one of them fails every delivery. The Stripe account
# is shared with other products (beancount, blockeden, cuckoo, tianpan); this
# script MUST NOT read their configuration into its output or modify them. It
# performs no writes.
#
# Note on scope: filtering by event type cannot isolate products on a shared
# account — Stripe endpoints are account-wide and the noisy types (invoice.*,
# customer.subscription.*) are exactly the ones bex needs. Ownership is enforced
# by bex_workspace metadata in the handlers, not here. This script is about
# drift, not isolation.
#
# Required:
#   BEX_STRIPE_SECRET_KEY   a Stripe key with webhook-endpoint read access
# Optional:
#   BEX_WEBHOOK_URL         default https://api.bex.co/v1/webhooks/stripe
#
# Exit 0 when the endpoint matches (same-release skew included); 1 on drift; 2
# when the script was not given what it needs (missing tool or key, endpoint
# absent) — an operator to-do.

set -euo pipefail

WEBHOOK_URL="${BEX_WEBHOOK_URL:-https://api.bex.co/v1/webhooks/stripe}"
BACKEND_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/../lego/backend" && pwd)"
# shellcheck source=scripts/ops/lib/curl-auth.sh
. "$(dirname "${BASH_SOURCE[0]}")/ops/lib/curl-auth.sh"

fail() { echo "FAIL: $*" >&2; exit 1; }
unusable() { echo "UNUSABLE: $*" >&2; exit 2; }

for cmd in curl jq go; do
  command -v "$cmd" >/dev/null || unusable "missing required command: $cmd"
done
: "${BEX_STRIPE_SECRET_KEY:?set BEX_STRIPE_SECRET_KEY (read-only use)}"

# The expected sets come from the Go code itself, so this can never drift from
# what the receiver actually handles — the failure mode a duplicated literal here
# would reintroduce.
expected_events="$(cd "$BACKEND_DIR" && go run ./internal/billing/cmd/webhookcontract events)" \
  || unusable "could not read the handled event set from the backend module"
expected_version="$(cd "$BACKEND_DIR" && go run ./internal/billing/cmd/webhookcontract version)" \
  || unusable "could not read the pinned Stripe API version from the backend module"

endpoints="$(bex_curl_bearer BEX_STRIPE_SECRET_KEY -sS "https://api.stripe.com/v1/webhook_endpoints?limit=100")" \
  || unusable "could not list Stripe webhook endpoints"
if [ "$(echo "$endpoints" | jq -r 'has("error")')" = "true" ]; then
  unusable "Stripe rejected the endpoint list: $(echo "$endpoints" | jq -r '.error.message')"
fi

# Select ONLY bex's endpoints. Every other product's configuration stays unread.
receiver="${WEBHOOK_URL%%\?*}"
bex_endpoints="$(echo "$endpoints" | jq -c --arg receiver "$receiver" '[.data[] | select((.url | split("?")[0]) == $receiver)]')"
[ "$(echo "$bex_endpoints" | jq length)" -gt 0 ] || unusable "no Stripe webhook endpoint is configured for $receiver"
enabled_count="$(echo "$bex_endpoints" | jq '[.[] | select(.status == "enabled")] | length')"
if [ "$enabled_count" -gt 1 ]; then
  echo "DRIFT: $enabled_count enabled endpoints deliver to $receiver ($(echo "$bex_endpoints" | jq -r '[.[] | select(.status == "enabled") | .url] | join(", ")')); bex-api holds one signing secret, so finish the rotation in docs/runbooks/stripe-billing-setup.md §5" >&2
  fail "the Stripe webhook endpoints for $receiver are mid-rotation"
fi
# The enabled endpoint, else the one Stripe disabled (reported below).
endpoint="$(echo "$bex_endpoints" | jq '(map(select(.status == "enabled")) + .)[0]')"

status="$(echo "$endpoint" | jq -r '.status')"
version="$(echo "$endpoint" | jq -r '.api_version // "account default"')"
actual_events="$(echo "$endpoint" | jq -r '.enabled_events[]' | sort)"

problems=0

if [ "$status" != "enabled" ]; then
  echo "DRIFT: endpoint status is '$status', want 'enabled' — Stripe disables endpoints that fail persistently" >&2
  problems=1
fi

missing="$(comm -23 <(echo "$expected_events") <(echo "$actual_events") || true)"
extra="$(comm -13 <(echo "$expected_events") <(echo "$actual_events") || true)"

if [ -n "$missing" ]; then
  echo "DRIFT: bex handles these events but Stripe does not send them (they will never arrive, silently):" >&2
  echo "$missing" | sed 's/^/  - /' >&2
  problems=1
fi
if [ -n "$extra" ]; then
  echo "DRIFT: Stripe sends these events but bex handles none of them (harmless, but the contract is stale):" >&2
  echo "$extra" | sed 's/^/  + /' >&2
  problems=1
fi

# Versions read <date>.<release>; Stripe makes breaking changes only in a new
# release, and stripe-go's own check compares only the release.
release() { case "$1" in *.*) echo "${1#*.}" ;; *) echo "" ;; esac; }
if [ "$version" != "$expected_version" ]; then
  if [ -n "$(release "$version")" ] && [ "$(release "$version")" = "$(release "$expected_version")" ]; then
    echo "NOTE: endpoint api_version is '$version', the SDK's is '$expected_version' — the same release, so this is skew: events dispatch normally, and rotating is optional (runbook §5)" >&2
  else
    echo "DRIFT: endpoint api_version '$version' is not in the SDK's release ('$expected_version'); rotate the endpoint (runbook §5) or pin stripe-go back" >&2
    problems=1
  fi
fi

if [ "$problems" -ne 0 ]; then
  fail "the Stripe webhook endpoint for $receiver has drifted from the code"
fi

echo "OK: $(echo "$endpoint" | jq -r .url) is enabled and subscribes to exactly the $(echo "$expected_events" | wc -l | tr -d ' ') events bex handles (api_version $version)"
