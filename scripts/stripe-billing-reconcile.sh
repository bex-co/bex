#!/usr/bin/env bash
# Reconcile or explicitly repair the production-hosted Stripe outbox.
# `report` and `issues` are read-only and may run against a live key under the
# explicit BEX_STRIPE_ALLOW_LIVE=1 go-live decision (w4/m81 t005). `repair` is
# dry-run unless APPLY=1 and refuses live keys unconditionally — a misfired
# re-emission bills real money. `repair-all` works one class of open issues
# oldest first and is dry-run unless APPLY=1. Applying a `retry` needs the key
# of the account the target bex-api bills, and a live one also needs the
# separate BEX_STRIPE_ALLOW_LIVE_REPAIR=1 decision (w9/m1191). Applying an
# `acknowledge` needs no key: it only closes the issue in bex-api and sends
# nothing to Stripe.
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=scripts/lib/stripe-billing.sh
source scripts/lib/stripe-billing.sh

cp_url="${BEX_CP_URL:-http://127.0.0.1:8091}"
cp_token="${BEX_CP_TOKEN:-}"
[ -n "$cp_token" ] || { echo "error: BEX_CP_TOKEN is required" >&2; exit 2; }

tmp_dir="$(mktemp -d)"
auth_config="$tmp_dir/curl-auth"
cleanup() {
  unlink "$auth_config" 2>/dev/null || true
  find "$tmp_dir" -type f -delete
  rmdir "$tmp_dir" 2>/dev/null || true
}
trap cleanup EXIT
umask 077
printf 'header = "Authorization: Bearer %s"\n' "$cp_token" >"$auth_config"
unset cp_token

cp_curl() { curl -fsS --config "$auth_config" "$@"; }
usage() {
  echo "usage: $0 report WORKSPACE START_RFC3339 END_RFC3339 | issues | repair TRANSACTION_ID acknowledge|retry|mark_repaired ACTOR REASON | repair-all ISSUE_KIND ERROR_CODE retry|acknowledge ACTOR REASON [KIND[,KIND...]]" >&2
  exit 2
}

# open_issues FILE: every open issue, one JSON object a line, in the order the
# control plane first saw them. It pages with limit/after, so a queue of any
# size is read whole (the list stopped at the oldest 100 before w9/m1191).
open_issues() {
  local out="$1" after="" page="$tmp_dir/page.json" n
  : >"$out"
  while :; do
    cp_curl --get --data-urlencode limit=500 --data-urlencode "after=$after" \
      "$cp_url/v1/billing/export-issues" >"$page"
    jq -c '.issues[]' "$page" >>"$out"
    n="$(jq '.issues | length' "$page")"
    [ "$n" -eq 500 ] || return 0
    after="$(jq -r '.issues[-1].transactionId' "$page")"
  done
}

# A retried row must still be picked up by an hourly emitter run: bex-api
# refuses a retry once the hour is 34 days old (billing_operations.go) and the
# emitter ships nothing older (emitter.go BackfillHorizon), so a row within an
# hour of that is listed for acknowledgement instead.
retry_horizon_seconds=$((34 * 24 * 3600 - 3600))

command_name="${1:-}"
case "$command_name" in
  report)
    [ "$#" -eq 4 ] || usage
    workspace="$2" start="$3" end="$4"
    case "$workspace" in tea-*) ;; *) echo "error: workspace must be a tea-* workspace id" >&2; exit 2 ;; esac
    bex_stripe_require_key_for read-only "${BEX_STRIPE_SECRET_KEY:-}"
    command -v stripe >/dev/null || { echo "error: stripe CLI is required" >&2; exit 2; }
    local_json="$tmp_dir/local.json"
    cp_curl --get --data-urlencode "start=$start" --data-urlencode "end=$end" \
      "$cp_url/v1/tenants/$workspace/billing-export" >"$local_json"
    python3 scripts/stripe_billing_reconcile.py --local "$local_json" --start "$start" --end "$end"
    ;;
  issues)
    [ "$#" -eq 1 ] || usage
    open_issues "$tmp_dir/open.jsonl"
    jq -S -s '{issues: .}' "$tmp_dir/open.jsonl"
    ;;
  repair)
    [ "$#" -eq 5 ] || usage
    # w4/m81 t005: repair re-emits through the target bex-api — a mutating
    # path. A shell carrying a live key is refused regardless of
    # BEX_STRIPE_ALLOW_LIVE; a guarded live repair needs its own decision
    # (a misfired re-emission bills real money).
    if [ -n "${BEX_STRIPE_SECRET_KEY:-}" ]; then
      bex_stripe_require_key_for mutating "$BEX_STRIPE_SECRET_KEY"
    fi
    transaction_id="$2" action="$3" actor="$4" reason="$5"
    case "$transaction_id" in *[!A-Za-z0-9_-]*|'') echo "error: invalid transaction id" >&2; exit 2 ;; esac
    case "$action" in acknowledge|retry|mark_repaired) ;; *) usage ;; esac
    open_issues "$tmp_dir/open.jsonl"
    selected="$(jq -c --arg id "$transaction_id" 'select(.transactionId==$id)' "$tmp_dir/open.jsonl")"
    [ -n "$selected" ] || { echo "error: open issue not found" >&2; exit 1; }
    if [ "${APPLY:-0}" != 1 ]; then
      printf '%s\n' "$selected" | jq -S .
      echo "DRY RUN: would action=$action transaction=$transaction_id actor=$actor; set APPLY=1 after provider reconciliation"
      exit 0
    fi
    body="$(jq -cn --arg action "$action" --arg actor "$actor" --arg reason "$reason" '{action:$action,actor:$actor,reason:$reason}')"
    cp_curl -H 'Content-Type: application/json' -X POST -d "$body" \
      "$cp_url/v1/billing/export-issues/$transaction_id/resolve" | jq -S .
    ;;
  repair-all)
    # w9/m1191: one class of open issues (issue kind + error code, optionally
    # only some usage kinds), oldest hour first. It prints counts and windows,
    # never a workspace id, and stops at the first answer it did not expect.
    [ "$#" -eq 6 ] || [ "$#" -eq 7 ] || usage
    issue_kind="$2" error_code="$3" action="$4" actor="$5" reason="$6" kinds="${7:-}"
    case "$issue_kind" in permanent_reject|stamp_ambiguity) ;; *) echo "error: issue kind must be permanent_reject or stamp_ambiguity" >&2; exit 2 ;; esac
    case "$error_code" in *[!A-Za-z0-9_.-]*|'') echo "error: invalid error code" >&2; exit 2 ;; esac
    case "$action" in retry|acknowledge) ;; *) usage ;; esac
    case "$kinds" in *[!a-z0-9_,]*) echo "error: kinds is a comma-separated list of usage kinds" >&2; exit 2 ;; esac
    [ -n "$actor" ] && [ -n "$reason" ] || { echo "error: actor and reason are required" >&2; exit 2; }
    if [ "$action" = retry ] && [ "$issue_kind" != permanent_reject ]; then
      echo "error: only a permanent_reject can be retried; reconcile an ambiguous row, then mark_repaired or acknowledge it" >&2
      exit 2
    fi
    open_issues "$tmp_dir/open.jsonl"
    # Each issue gains .past: its hour is too old for a retry to be emitted.
    # windowStart is RFC 3339 in bex-api's own zone (Z on production, an
    # offset where TZ is set), which fromdateiso8601 alone does not read.
    jq -c -s --arg kind "$issue_kind" --arg code "$error_code" --arg kinds "$kinds" \
      --argjson horizon "$retry_horizon_seconds" '
        def epoch: capture("^(?<t>[0-9-]+T[0-9:]+)(\\.[0-9]+)?(?<z>Z|(?<s>[+-])(?<h>[0-9]{2}):(?<m>[0-9]{2}))$")
          | (.t + "Z" | fromdateiso8601)
            - (if .z == "Z" then 0 else (.s + "1" | tonumber) * ((.h | tonumber) * 3600 + (.m | tonumber) * 60) end);
        ($kinds | split(",") | map(select(. != ""))) as $only
        | map(select(.issueKind == $kind and .errorCode == $code
            and (($only | length) == 0 or (.kind as $k | $only | index($k))))
          | . + {epoch: (.windowStart | epoch)})
        | sort_by(.epoch, .transactionId)
        | map(. + {past: (.epoch <= (now - $horizon))} | del(.epoch))
        | .[]' "$tmp_dir/open.jsonl" >"$tmp_dir/class.jsonl"
    if [ "$action" = retry ]; then
      jq -c 'select(.past | not)' "$tmp_dir/class.jsonl" >"$tmp_dir/act.jsonl"
      jq -c 'select(.past)' "$tmp_dir/class.jsonl" >"$tmp_dir/past.jsonl"
    else
      cp "$tmp_dir/class.jsonl" "$tmp_dir/act.jsonl"
      : >"$tmp_dir/past.jsonl"
    fi
    # shellcheck disable=SC2016 # a jq program: $n is jq's, not the shell's
    summary='length as $n | if $n == 0 then "0" else "\($n) (windows \(.[0].windowStart) to \(.[-1].windowStart); \(group_by(.kind) | map("\(.[0].kind) \(length)") | join(", ")))" end'
    echo "open issues: $(wc -l <"$tmp_dir/open.jsonl" | tr -d ' '); class $issue_kind/$error_code${kinds:+ ($kinds)}: $(jq -r -s "$summary" "$tmp_dir/class.jsonl")"
    echo "to $action, oldest first: $(jq -r -s "$summary" "$tmp_dir/act.jsonl")"
    if [ -s "$tmp_dir/past.jsonl" ]; then
      echo "past the retry horizon, listed for acknowledge and never retried: $(jq -r -s "$summary" "$tmp_dir/past.jsonl")"
      jq -r '"  past horizon: \(.transactionId) \(.windowStart) \(.kind)"' "$tmp_dir/past.jsonl"
    fi
    if [ "${APPLY:-0}" != 1 ]; then
      echo "DRY RUN: would $action $(wc -l <"$tmp_dir/act.jsonl" | tr -d ' ') issues as actor=$actor; set APPLY=1 to apply"
      exit 0
    fi
    # A retry sends the rows to Stripe again, and the key of the account the
    # target bex-api bills says whether that is live, so it does not run blind.
    if [ "$action" = retry ]; then
      [ -n "${BEX_STRIPE_SECRET_KEY:-}" ] || { echo "error: APPLY=1 retry needs BEX_STRIPE_SECRET_KEY, the key of the account the target bex-api bills, to tell a live repair from a test one" >&2; exit 2; }
      bex_stripe_require_key_for repair "$BEX_STRIPE_SECRET_KEY" || exit 2
    fi
    body="$(jq -cn --arg action "$action" --arg actor "$actor" --arg reason "$reason" '{action:$action,actor:$actor,reason:$reason}')"
    done_count=0
    while IFS= read -r transaction_id; do
      case "$transaction_id" in *[!A-Za-z0-9_-]*|'') echo "error: invalid transaction id in the queue; stopped after $done_count" >&2; exit 1 ;; esac
      status="$(curl -sS --config "$auth_config" -o "$tmp_dir/resolve.json" -w '%{http_code}' \
        -H 'Content-Type: application/json' -X POST -d "$body" \
        "$cp_url/v1/billing/export-issues/$transaction_id/resolve")" || status=000
      if [ "$status" != 200 ]; then
        echo "error: $action $transaction_id answered $status: $(jq -r '.error // .message // .' "$tmp_dir/resolve.json" 2>/dev/null | head -c 300); stopped after $done_count" >&2
        exit 1
      fi
      done_count=$((done_count + 1))
      [ $((done_count % 100)) -ne 0 ] || echo "$action: $done_count done"
    done < <(jq -r '.transactionId' "$tmp_dir/act.jsonl")
    echo "applied: $action $done_count issues"
    ;;
  *) usage ;;
esac
