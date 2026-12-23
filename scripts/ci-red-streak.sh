#!/usr/bin/env bash
# ci-red-streak.sh — find workflows that have been failing on main long enough
# that they are no longer telling anyone anything.
#
# Why this exists: `gitops (render)` failed on EVERY push to main from
# 2026-09-12 to 2026-09-17 and nobody noticed. The assertion that broke it
# shipped broken and never passed once. Nothing caught it because nothing has
# to: deploy.yml's build job gates on the test suites, secret-scan and
# supersession — not on gitops — so a red render check blocks nothing and
# costs nothing to ignore. Five days and a dozen pushes later the only reason
# it surfaced was someone reading run history by hand.
#
# A permanently-red check is worse than no check. It guards nothing, and it
# teaches people that red is the normal colour — which is exactly how a REAL
# failure gets waved through next time. This does not gate anything (that trade
# was considered and rejected: binding production deploys to a static renderer
# means any flake in it stops releases). It just makes a standing red loud.
#
# A streak is consecutive failures among main's push/schedule runs, newest
# first. Cancelled and skipped runs are ignored rather than counted either way:
# a cancelled run is not evidence of health, and treating it as success would
# hide a streak that spans one.
#
# "Last good" is the newest pass that tested something. A suite that
# scripts/suite_due.py batched, or a deploy with nothing to deploy, concludes
# success with every job but its gate skipped: naming that run would clear the
# pushes before it, which nothing has tested.
#
# Runs are grouped by workflow id, not by name. A push GitHub could not parse
# the workflow file for fails with no jobs and is named after the file path
# (every bex workflow declares `name:`, so only those runs carry a
# `.github/...` name). Grouped by name, those runs formed a workflow of their
# own that no later run could ever clear: native-base-image.yml's 2026-10-30
# parse failures stayed on issue #109 for weeks, while the workflow, by then
# dispatch-only, passed every run. A later success of the workflow from any
# event ends such parse failures. Real push/schedule failures are still ended
# only by a push/schedule success: a manual dispatch passing does not show the
# push path is healthy.
#
# Config:
#   BEX_CI_STREAK_THRESHOLD  consecutive failures before reporting (default 3)
#   BEX_CI_RUNS_JSON         read runs from this file instead of the GitHub API
#                            (the self-test's seam; never set in CI)
#   BEX_CI_RUN_LIMIT         runs to fetch per workflow (default 30)
#
# Exit 0 when every workflow is within the threshold, 1 when at least one is
# over it, 2 when the script cannot do its job (missing tool, API failure).

set -euo pipefail

THRESHOLD="${BEX_CI_STREAK_THRESHOLD:-3}"
LIMIT="${BEX_CI_RUN_LIMIT:-30}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"

unusable() { echo "UNUSABLE: $*" >&2; exit 2; }

command -v jq >/dev/null || unusable "missing required command: jq"

if [ -n "${BEX_CI_RUNS_JSON:-}" ]; then
  [ -r "$BEX_CI_RUNS_JSON" ] || unusable "BEX_CI_RUNS_JSON is not readable: $BEX_CI_RUNS_JSON"
  runs="$(cat "$BEX_CI_RUNS_JSON")"
else
  command -v gh >/dev/null || unusable "missing required command: gh"
  # One failed list call among ~45 made the whole check unusable (run
  # 42065334477, "could not list workflow runs"); retry each.
  # shellcheck source=ops/lib/gh-retry.sh
  . "$here/ops/lib/gh-retry.sh"
  # Fetch per workflow, not one global window. A global `--limit 100` is the
  # newest 100 runs across every workflow — about six hours on a busy main —
  # so a deploy.yml streak whose failures were spread among supersession
  # cancels and other workflows' runs fell outside it and read as a streak of
  # one (2026-09-22: five straight deploy failures, issue #73 listed only
  # `test (mobile)`). One list call per active workflow.
  #
  # Never `--branch main`: GitHub answers a branch filter by searching runs,
  # and its search lags, so newer runs can be missing from it (cli/cli#7341).
  # List the workflow's newest runs and keep main's in the filter below; other
  # branches were at most 2 of any workflow's newest 30 (measured 2026-10-06).
  # GitHub's own dynamic workflows (Copilot, Dependabot, CodeQL) never run a
  # push or schedule event, so they are not listed.
  workflows="$(gh_retry gh workflow list --limit 200 --json id,path \
      --jq '.[] | select(.path | startswith(".github/")) | .id' 2>/dev/null)" \
    || unusable "could not list workflows"
  runs="$(for wf in $workflows; do
      gh_retry gh run list --workflow "$wf" --limit "$LIMIT" \
        --json databaseId,workflowDatabaseId,name,conclusion,status,event,headBranch,headSha,createdAt,url 2>/dev/null || exit 1
    done | jq -s 'add // []')" \
    || unusable "could not list workflow runs"
fi

echo "$runs" | jq -e 'type == "array"' >/dev/null 2>&1 \
  || unusable "run data is not a JSON array"

# last_tested <id>:<sha>,... — the first of these passes that tested something
# (suite_due.py's `tested`), or "never". A fixture without run ids has no jobs
# to read, so its passes count as they are.
last_tested() {
  local pass id jobs tested
  for pass in ${1//,/ }; do
    id="${pass%%:*}"
    if [ -n "$id" ]; then
      jobs="$(gh_retry gh api "repos/{owner}/{repo}/actions/runs/$id/jobs?per_page=100" 2>/dev/null)" \
        || unusable "could not read the jobs of run $id"
      tested="$(python3 -B -c 'import json, sys
sys.path.insert(0, sys.argv[1])
import suite_due
print(suite_due.tested(json.load(sys.stdin)["jobs"]))' "$here" <<<"$jobs")" || unusable "could not judge the jobs of run $id"
      [ "$tested" = True ] || continue
    fi
    echo "${pass#*:}"
    return
  done
  echo never
}

# One row per workflow: streak, and the run that broke it. `passes` are the
# successes under the streak, newest first, of which `last_tested` picks "Last
# good" — naming it is the whole point, because the commit that turned a check
# red is the one that has to be looked at, and finding it by hand is what made
# the gitops case take an afternoon.
report="$(echo "$runs" | jq -r --argjson threshold "$THRESHOLD" '
  def parse_failure: .name | startswith(".github/");
  [ .[]
    | select(.status == "completed")
    | select(.headBranch == "main")
  ]
  # Fixtures without an id fall back to grouping by name.
  | group_by(.workflowDatabaseId // .name)
  | map(
      # group_by does not preserve order; sort newest-first within each workflow.
      (sort_by(.createdAt) | reverse) as $all
      # A fork pull request runs its own copy of the workflow file, so its
      # success says nothing about whether main parses.
      | ([ $all[] | select(.conclusion == "success" and .event != "pull_request") | .createdAt ] | first) as $healthy_at
      | {
          # Prefer the declared name over a parse failure file path.
          name: (first($all[] | select(parse_failure | not) | .name) // $all[0].name),
          runs: [ $all[]
            | select(.event == "push" or .event == "schedule")
            | select(.conclusion != "cancelled" and .conclusion != "skipped" and .conclusion != "neutral")
            # null sorts below every string, so with no success nothing is dropped.
            | select((parse_failure | not) or .createdAt > $healthy_at)
          ]
        }
    )
  | map(
      . as $w
      # Index of the newest success == how many failures precede it. When there
      # is no success at all the streak is the whole window, which is the case
      # that matters: `first` of an empty list is null, and null // X takes the
      # fallback. Bound through $w because inside the collector `.` is the array,
      # not the workflow.
      | . + { streak: (
          ([ $w.runs | to_entries[]
             | select(.value.conclusion == "success")
             | .key ] | first) // ($w.runs | length)
        ) }
    )
  | map(
      . as $w
      | . + {
          first_failure: ($w.runs[$w.streak - 1] // null),
          passes: ([ $w.runs[$w.streak:][] | select(.conclusion == "success")
                     | "\(.databaseId // ""):\(.headSha[0:9])" ] | join(","))
        }
    )
  | map(select(.streak >= $threshold))
  | sort_by(-.streak)
  | .[]
  | "\(.name)\t\(.streak)\t\(.first_failure.headSha[0:9] // "?")\t\(.first_failure.createdAt[0:16] // "?")\t\(if .passes == "" then "-" else .passes end)\t\(.first_failure.url // "-")"
')"

if [ -z "$report" ]; then
  echo "OK: no workflow has failed $THRESHOLD or more times in a row on main."
  exit 0
fi

echo "Workflows failing persistently on main (threshold: $THRESHOLD consecutive runs):"
echo
while IFS=$'\t' read -r name streak first_sha first_at passes url; do
  [ -n "$name" ] || continue
  last_good="$(last_tested "${passes#-}")"
  echo "- **$name** — $streak consecutive failures"
  if [ "$last_good" = never ]; then
    echo "  Never passed in the runs inspected. The check may have shipped broken."
  else
    echo "  Last good: \`$last_good\`. First failure: \`$first_sha\` ($first_at)."
  fi
  echo "  $url"
  echo
done <<EOF
$report
EOF

cat <<'EOF'
A check this red is not reporting anything. Either the assertion is wrong — as
in `d82cc98cd`, where a yq expression returned one line per document and so
could never compare equal, failing regardless of the manifest — or it is right
and something has been broken for as long as the streak.

Fix it or delete it. Leaving it red is the one option that costs something: it
normalizes a red workflow, and the next genuine failure goes unread.
EOF
exit 1
