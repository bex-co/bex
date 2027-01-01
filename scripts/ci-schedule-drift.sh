#!/usr/bin/env bash
# ci-schedule-drift.sh — find scheduled workflows that have stopped running on
# time, even when every run they do make is green.
#
# Why this exists: ci-red-streak.sh catches a workflow that keeps failing, but a
# scheduled probe that passes and fires hours late is invisible to it. w7/055
# found exactly that by reading run history by hand: ssh-edge-liveness requested
# every six hours and GitHub created the runs 3h04m-5h27m after their slots, so
# half the gaps blew past the window it advertised. Each run looked fine; only
# the sequence showed the canary was not watching when it claimed to be.
#
# The same read found something worse while this was being built: every daily
# `infra (terraform)` drift run from 2026-08-30 to 2026-09-09 was CANCELLED. The
# schedule fired eleven times and not one run looked at the infrastructure. A
# checker that counted "the schedule fired" would have reported those eleven days
# as healthy, so a run only counts once it reaches a verdict — the same filter
# ci-red-streak applies: completed, and not cancelled, skipped or neutral.
#
# Like ci-red-streak this gates nothing (binding releases to an advisory checker
# is a worse trade than the problem). It runs daily and keeps one issue open
# while any workflow is outside its window.
#
# Usage:
#   ci-schedule-drift.sh            check run history against the windows below
#   ci-schedule-drift.sh validate   every scheduled workflow declares a window,
#                                   and every declared window names one
#
# A workflow is reported when, among its `event: schedule` runs:
#   - none reached a verdict in the runs inspected (never fired — the case a
#     naive gap computation reads as healthy, because there is no gap), unless
#     its schedule is newer than its window (the table's third column);
#   - the newest verdict is older than its window (overdue now); or
#   - two consecutive verdicts were further apart than its window, and the later
#     one landed inside the lookback (late, since recovered — a daily checker
#     would otherwise never see a gap that closed between two of its own runs).
#
# Config:
#   BEX_CI_DRIFT_LOOKBACK_HOURS  how far back a recovered gap is still reported
#                                (default 48: two daily checks see it)
#   BEX_CI_RUN_LIMIT             runs per page, every event; the scheduled ones
#                                are kept (default 100)
#   BEX_CI_RUN_PAGES             pages to read at most per workflow, until the
#                                runs reach past window + lookback (default 10)
#   BEX_CI_DRIFT_RUNS_JSON       read runs from this file, a JSON object keyed by
#                                workflow file, instead of the GitHub API
#   BEX_CI_DRIFT_WINDOWS         read windows from this file instead of the table
#   BEX_CI_DRIFT_WORKFLOWS_DIR   workflows to validate (default .github/workflows)
#   BEX_CI_DRIFT_NOW             "now" as epoch seconds
#   (the last four are the self-test's seams; never set in CI)
#
# Exit 0 when every workflow is inside its window, 1 when at least one is not
# (or `validate` finds a mismatch), 2 when the script cannot do its job.

set -euo pipefail

# The windows, in one place. Each is an ALERTING THRESHOLD in hours, set above
# the worst gap measured for that workflow — not a promised detection bound, and
# not to be quoted as one (ADR088 §6). Measured 2026-09-23 over up to 100
# `event: schedule` runs each, counting only runs that reached a verdict and
# excluding the 2026-08-30..09-09 cancellation outage, which is what a window
# exists to catch. `-` exempts a workflow, with the reason on the line above.
# A new schedule adds the UTC day it was added (YYYY-MM-DD): with no verdict yet
# it is reported only once a whole window has passed since. #743 reported a
# Saturday run five days after the schedule was added, before its first Saturday.
WINDOWS="
# GitHub creates far fewer scheduled runs than a cron asks for: the hourly
# heartbeat gets 2-6 a day. Every run it does create starts at once and nearly
# all pass, so these three windows sit above the gaps GitHub itself leaves.
# Re-measured 2026-11-10 over each workflow's newest 100 scheduled verdicts;
# a stop of about a day still trips each one.
# w7/055's handoff. Requested every 6h; since 10-09 median 7h17m, p90 11h17m,
# max 15h33m.
ssh-edge-liveness.yml 18
# w3/m174. Hourly; since 10-21 median 5h14m, p90 8h00m, max 10h48m.
alerting-heartbeat.yml 12
# w6/m156. Every 3h since block-eden-mono w1/m25; since 11-03 median 6h29m,
# p90 8h35m, max 10h28m.
deploy-latency.yml 12
# w4/719. Every 3h; no history yet, so deploy-latency's window: a stop of
# about half a day holds a new Go release back past Render's day.
go-line-bump.yml 12
# w3/m638. Every 3h, as go-line-bump; no history yet, so its window: a stop of
# about half a day holds a new Rust release back past the day.
rust-line-bump.yml 12
# w33/m984. Every 6h, as ssh-edge-liveness, whose measured window it takes; no
# history yet. Pushes run it too, and a late one only leaves native builds on
# the toolchains the copy still holds.
native-ready-image.yml 18
# block-eden-mono w1/m25. Hourly backup for push-triggered deploys; this repo's
# hourly crons fired every 6-10 h on 2026-11-10, so 20 h of silence must trip.
deploy.yml 20
# Daily. Worst measured 34h24m (infra); one skipped day (~48h) must still trip.
infra.yml 40
ci-red-streak.yml 40
# w3/m173. Daily; no history yet, so the daily workflows' window.
github-environments-drift.yml 40
# w3/m365. Daily; no history yet, so the daily workflows' window.
github-repo-security-drift.yml 40
# w3/m637. Daily; no history yet, so the daily workflows' window.
render-version-drift.yml 40
# w4/737. Daily; no history yet, so the daily workflows' window.
cloudflare-ranges-drift.yml 40
# w22/m904. Daily since 2026-12-10, weekly before; no daily history yet, so
# the daily workflows' window.
render-schema-drift.yml 40
# w7/m1101. Daily; no history yet, so the daily workflows' window.
mobile-android.yml 40
# Weekly. Worst measured 178h30m (build-toolchain-freshness); one skipped week
# (~336h) must still trip.
build-toolchain-freshness.yml 216
cli-release-staleness.yml 216
deploy-canary.yml 216
isolation-matrix.yml 216
render-examples-live.yml 216
# w21/m499. Weekly; no history yet, so the weekly workflows' window.
s3-contract.yml 216
# w6/m1172. Weekly; no history yet, so the weekly workflows' window.
test-under-load.yml 216 2026-12-26
# This checker. It cannot observe its own absence, and its first run would see
# no completed run of itself and report \"never fired\".
ci-schedule-drift.yml -
"

LOOKBACK="${BEX_CI_DRIFT_LOOKBACK_HOURS:-48}"
LIMIT="${BEX_CI_RUN_LIMIT:-100}"
MAX_PAGES="${BEX_CI_RUN_PAGES:-10}"
here="$(cd "$(dirname "$0")" && pwd)"
WORKFLOWS_DIR="${BEX_CI_DRIFT_WORKFLOWS_DIR:-$here/../.github/workflows}"

unusable() { echo "UNUSABLE: $*" >&2; exit 2; }

command -v jq >/dev/null || unusable "missing required command: jq"

if [ -n "${BEX_CI_DRIFT_WINDOWS:-}" ]; then
  [ -r "$BEX_CI_DRIFT_WINDOWS" ] || unusable "BEX_CI_DRIFT_WINDOWS is not readable: $BEX_CI_DRIFT_WINDOWS"
  WINDOWS="$(cat "$BEX_CI_DRIFT_WINDOWS")"
fi
# "<workflow file> <hours|-> [day added]" per line, comments and blanks dropped.
windows="$(printf '%s\n' "$WINDOWS" | sed -e 's/#.*//' -e '/^[[:space:]]*$/d')"
while read -r file hours added extra; do
  [ -z "$extra" ] || unusable "window line has extra fields: $file $hours $added $extra"
  [ -z "$added" ] || jq -en --arg d "$added" '($d + "T00:00:00Z") | fromdateiso8601 | todate[:10] == $d' >/dev/null 2>&1 \
    || unusable "day added for $file is not a YYYY-MM-DD date: '$added'"
  case "$hours" in
    -) ;;
    '' | *[!0-9]* | 0) unusable "window for $file is not a positive whole number of hours: '$hours'" ;;
  esac
done <<EOF
$windows
EOF

if [ "${1:-check}" = validate ]; then
  [ -d "$WORKFLOWS_DIR" ] || unusable "workflows directory not found: $WORKFLOWS_DIR"
  # A workflow is scheduled when its `on:` block has a `schedule:` key, which in
  # this repo's layout is always at two-space indent.
  scheduled="$(grep -l -E '^  schedule:' "$WORKFLOWS_DIR"/*.yml 2>/dev/null | xargs -n1 basename | sort || true)"
  declared="$(printf '%s\n' "$windows" | awk '{print $1}' | sort)"
  missing="$(comm -23 <(printf '%s\n' "$scheduled") <(printf '%s\n' "$declared") | sed '/^$/d')"
  stale="$(comm -13 <(printf '%s\n' "$scheduled") <(printf '%s\n' "$declared") | sed '/^$/d')"
  dupes="$(printf '%s\n' "$declared" | uniq -d)"
  rc=0
  if [ -n "$missing" ]; then
    echo "FAIL: scheduled workflows with no drift window — add each to WINDOWS in scripts/ci-schedule-drift.sh, from measured run history:" >&2
    printf '%s\n' "$missing" | sed 's/^/  /' >&2
    rc=1
  fi
  if [ -n "$stale" ]; then
    echo "FAIL: drift windows naming no scheduled workflow — remove them, or restore the schedule:" >&2
    printf '%s\n' "$stale" | sed 's/^/  /' >&2
    rc=1
  fi
  if [ -n "$dupes" ]; then
    echo "FAIL: workflows with more than one drift window:" >&2
    printf '%s\n' "$dupes" | sed 's/^/  /' >&2
    rc=1
  fi
  [ "$rc" -ne 0 ] || echo "PASS: every scheduled workflow has exactly one drift window ($(printf '%s\n' "$scheduled" | wc -l | tr -d ' ') workflows)."
  exit "$rc"
fi

now="${BEX_CI_DRIFT_NOW:-$(date -u +%s)}"

if [ -n "${BEX_CI_DRIFT_RUNS_JSON:-}" ]; then
  [ -r "$BEX_CI_DRIFT_RUNS_JSON" ] || unusable "BEX_CI_DRIFT_RUNS_JSON is not readable: $BEX_CI_DRIFT_RUNS_JSON"
  all_runs="$(cat "$BEX_CI_DRIFT_RUNS_JSON")"
  echo "$all_runs" | jq -e 'type == "object"' >/dev/null 2>&1 \
    || unusable "run data is not a JSON object keyed by workflow file"
else
  command -v gh >/dev/null || unusable "missing required command: gh"
  # One failed list call made the whole check unusable; retry each.
  # shellcheck source=ops/lib/gh-retry.sh
  . "$(dirname "${BASH_SOURCE[0]}")/ops/lib/gh-retry.sh"
fi

runs_for() { # runs_for <workflow file> <window hours> — its newest runs, newest first
  if [ -n "${BEX_CI_DRIFT_RUNS_JSON:-}" ]; then
    echo "$all_runs" | jq --arg f "$1" '.[$f] // []'
    return
  fi
  # Never an `event` filter: GitHub answers one by searching runs, and its
  # search lags, so newer runs can be missing from it (cli/cli#7341). List the
  # workflow's runs, every event, and keep the scheduled ones in the filter
  # below. One page of 100 was enough until a push-heavy workflow (deploy.yml
  # runs on every push, ~900 a week) held a single scheduled run in it and
  # read as "never fired" (#112, w3/m368). So page back until the runs reach
  # past the window and the lookback and at least one scheduled run is in
  # hand, or the history ends, or MAX_PAGES.
  local need page=1 out='[]' batch n oldest
  need=$((now - ($2 + LOOKBACK) * 3600))
  while :; do
    batch="$(gh_retry gh api "repos/{owner}/{repo}/actions/workflows/$1/runs?per_page=$LIMIT&page=$page" 2>/dev/null)" \
      || unusable "could not list runs of $1"
    batch="$(echo "$batch" | jq -c '[.workflow_runs[]? | {conclusion, status, event, createdAt: .created_at, url: .html_url}]' 2>/dev/null)" \
      || unusable "runs of $1 are not a run list"
    out="$(jq -c -s 'add' <<<"$out"$'\n'"$batch")"
    n="$(jq 'length' <<<"$batch")"
    oldest="$(jq -r 'map(.createdAt | fromdateiso8601) | min // empty' <<<"$batch")"
    if [ "$n" -lt "$LIMIT" ] || [ "$page" -ge "$MAX_PAGES" ]; then
      break
    fi
    if [ -n "$oldest" ] && [ "$oldest" -lt "$need" ] && jq -e 'any(.event == "schedule")' <<<"$out" >/dev/null; then
      break
    fi
    page=$((page + 1))
  done
  echo "$out"
}

hours() { # hours <seconds> — "27h04m"
  printf '%dh%02dm' $(($1 / 3600)) $(($1 % 3600 / 60))
}

report=""
exempt=""
new=""
while read -r file window added; do
  if [ "$window" = - ]; then
    exempt="$exempt $file"
    continue
  fi
  runs="$(runs_for "$file" "$window")"
  echo "$runs" | jq -e 'type == "array"' >/dev/null 2>&1 \
    || unusable "run data for $file is not a JSON array"
  # One tab-separated finding per line: kind, gap seconds, gap start, gap end,
  # url. Empty fields are "-", because `read` with a tab IFS merges adjacent tabs.
  findings="$(echo "$runs" | jq -r --argjson now "$now" --argjson window "$((window * 3600))" \
    --argjson lookback "$((LOOKBACK * 3600))" '
    [ .[]
      | select(.event == "schedule" and .status == "completed")
      | select(.conclusion != "cancelled" and .conclusion != "skipped" and .conclusion != "neutral")
      | { at: (.createdAt | fromdateiso8601), createdAt, url }
    ]
    | sort_by(.at) as $v
    | if ($v | length) == 0 then "never\t-\t-\t-\t-"
      else
        # The open gap (newest verdict to now) first, then closed gaps that
        # ended inside the lookback, newest first.
        ( [ { kind: "overdue", gap: ($now - $v[-1].at), from: $v[-1], to: null } ]
          + [ range(($v | length) - 1; 0; -1)
              | { kind: "late", gap: ($v[.].at - $v[. - 1].at), from: $v[. - 1], to: $v[.] }
              | select(.to.at >= $now - $lookback) ] )
        | map(select(.gap > $window))
        | .[]
        | "\(.kind)\t\(.gap)\t\(.from.createdAt)\t\(.to.createdAt // "-")\t\(.to.url // .from.url)"
      end
  ')"
  [ -n "$findings" ] || continue
  if [ -n "$added" ] && [ "${findings%%$'\t'*}" = never ] \
    && [ "$now" -le "$(jq -rn --arg d "$added" --argjson w "$window" '($d + "T00:00:00Z" | fromdateiso8601) + $w * 3600')" ]; then
    new="$new $file"
    continue
  fi
  inspected="$(echo "$runs" | jq '[.[] | select(.event == "schedule")] | length')"
  while IFS=$'\t' read -r kind gap from to url; do
    case "$kind" in
      never)
        report="$report- **$file** — no scheduled run reached a verdict in the $inspected inspected (window ${window}h). A schedule that never fires looks healthy to every other check."$'\n\n' ;;
      overdue)
        report="$report- **$file** — no scheduled run has reached a verdict for $(hours "$gap") (window ${window}h). Last: $from."$'\n'"  $url"$'\n\n' ;;
      late)
        report="$report- **$file** — consecutive scheduled verdicts $(hours "$gap") apart, $from → $to (window ${window}h)."$'\n'"  $url"$'\n\n' ;;
    esac
  done <<EOF
$findings
EOF
done <<EOF
$windows
EOF

if [ -z "$report" ]; then
  echo "OK: every scheduled workflow reached a verdict inside its window.${new:+ Too new to have run:$new.}${exempt:+ Not checked:$exempt.}"
  exit 0
fi

echo "Scheduled workflows outside their drift window (runs that reached a verdict; windows in scripts/ci-schedule-drift.sh):"
echo
printf '%s' "$report"
cat <<'EOF'
A window is an alerting threshold, not a promise: GitHub documents scheduled
workflows as best-effort, and w7/055 measured runs created up to 5h27m after
their slot. Crossing one means the probe was not watching for that long.

Look at the runs around the gap before anything else. Cancelled runs do not
count — eleven days of them is how `infra (terraform)` stopped detecting drift
in 2026-09 while its schedule kept firing. If the lateness is GitHub-side and
the window is simply wrong, widen it from fresh measurements and say so in the
commit; if it keeps growing, that reopens moving the trigger in-cluster.
EOF
exit 1
