#!/usr/bin/env bash
# Verify the repository's own security settings match the shape w3/m365 set:
#   - secret scanning and push protection are enabled, so a credential in a
#     format GitHub recognizes is refused at push time instead of being found
#     after it is public (the gitleaks job in deploy.yml only runs post-push);
#   - `main` carries active `deletion` and `non_fast_forward` rules, from
#     rulesets with no bypass actor, so it cannot be deleted or force-pushed;
#   - once .github/main-review.json says its rule is active, `main` requires a
#     pull request and an owner's review as written there, with no bypass
#     actor, and GitHub accepts every line of CODEOWNERS (it ignores a bad one).
#     Until then the check says that the rule is off, and passes;
#   - the release tags are created, moved and deleted only by the roles
#     .github/release-tags.json names.
# All live in repository settings, invisible to every file in this tree, so a
# settings change could silently remove them. A deliberate history rewrite
# disables the ruleset first (docs/runbooks/main-history-rewrite.md), and this
# check is how its re-enable is confirmed.
#
# What a token can read differs. `security_and_analysis` is returned only to
# admins; without it the check falls back to the secret-scanning alerts
# endpoint (200 = enabled, 404 = disabled) and says push protection was not
# read. Rules are public; who may bypass a ruleset is not, and a NOTE says so.
# Non-provider patterns and validity checks need a paid GitHub Secret Protection
# licence (the org is on the free plan, 2026-11-13), so they are not required.
#
# Exit: 0 matches (NOTE lines name anything this token could not read) ·
#       1 drift (one DRIFT line per finding) · 2 unusable (missing tool, a
#       failed or unparseable API answer — never a silent pass).
#
# Env:
#   GITHUB_REPOSITORY                  owner/repo (default: gh's {owner}/{repo}
#                                      from the git remote, no network call)
#   GH_RETRY_ATTEMPTS, GH_RETRY_DELAY  see scripts/ops/lib/gh-retry.sh
#   BEX_REPO_SECURITY_FIXTURE_DIR      read fixtures instead of the API (self-test):
#                                      repo.json, rules-main.json,
#                                      rulesets.json, ruleset-<id>.json,
#                                      main-review.json, codeowners-errors.json, and
#                                      secret-scanning-alerts.status (an HTTP code)
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
FIXTURES="${BEX_REPO_SECURITY_FIXTURE_DIR:-}"
repo="${GITHUB_REPOSITORY:-}"
[ -n "$repo" ] || repo='{owner}/{repo}' # gh fills these in from the git remote

unusable() { echo "UNUSABLE: $*" >&2; exit 2; }
command -v jq >/dev/null || unusable "missing required command: jq"
if [ -z "$FIXTURES" ]; then
  command -v gh >/dev/null || unusable "missing required command: gh"
  # shellcheck source=ops/lib/gh-retry.sh
  . "$here/ops/lib/gh-retry.sh"
fi

# fetch <fixture file> <api path> <jq type> — the JSON body, or unusable.
fetch() {
  local out
  if [ -n "$FIXTURES" ]; then
    out="$(cat "$FIXTURES/$1" 2>/dev/null)" || unusable "fixture missing: $1"
  else
    out="$(gh_retry gh api "$2" 2>/dev/null)" || unusable "GitHub API $2 failed"
  fi
  printf '%s' "$out" | jq -e --arg t "$3" 'type == $t' >/dev/null 2>&1 || unusable "$2 did not answer a JSON $3"
  printf '%s' "$out"
}

# alerts_status — 200, 404 or 403 for the secret-scanning alerts list; any
# other answer, after retries, is unusable.
alerts_status() {
  local out attempt attempts="${GH_RETRY_ATTEMPTS:-3}"
  if [ -n "$FIXTURES" ]; then
    out="$(cat "$FIXTURES/secret-scanning-alerts.status" 2>/dev/null)" || unusable "fixture missing: secret-scanning-alerts.status"
    case "$out" in 200 | 404 | 403) echo "$out" ;; *) unusable "secret-scanning alerts answered $out" ;; esac
    return 0
  fi
  for ((attempt = 1; attempt <= attempts; attempt++)); do
    if out="$(gh api "repos/$repo/secret-scanning/alerts?per_page=1" 2>&1)"; then
      echo 200
      return 0
    fi
    case "$out" in
      *"HTTP 404"*) echo 404 && return 0 ;;
      *"HTTP 401"* | *"HTTP 403"*) echo 403 && return 0 ;;
    esac
    [ "$attempt" -ge "$attempts" ] || sleep $((attempt * ${GH_RETRY_DELAY:-10}))
  done
  unusable "secret-scanning alerts: $out"
}

drift=0 notes=0
report() { echo "DRIFT: $1"; drift=1; }
note() { echo "NOTE: $1"; notes=1; }

repo_json="$(fetch repo.json "repos/$repo" object)"
settings="$(printf '%s' "$repo_json" | jq -r 'if (.security_and_analysis | type) == "object"
  then .security_and_analysis | "\(.secret_scanning.status // "absent") \(.secret_scanning_push_protection.status // "absent")"
  else "unread" end')"
if [ "$settings" != unread ]; then
  read -r scanning push <<<"$settings"
  [ "$scanning" = enabled ] || report "secret_scanning is $scanning; enable it in Settings → Advanced Security (w3/m365)"
  [ "$push" = enabled ] || report "secret_scanning_push_protection is $push; enable it in Settings → Advanced Security (w3/m365)"
else
  # Assigned first: a `case "$(…)"` would swallow the subshell's unusable exit.
  status="$(alerts_status)"
  case "$status" in
    200) note "secret scanning is enabled; push protection needs an admin token to read and was not checked" ;;
    404) report "secret_scanning is disabled (the alerts endpoint answers 404); enable it and push protection in Settings → Advanced Security (w3/m365)" ;;
    403) note "this token can read neither security_and_analysis nor secret-scanning alerts; secret scanning and push protection were not checked" ;;
  esac
fi

rules="$(fetch rules-main.json "repos/$repo/rules/branches/main" array)"

# The owner's review of main (docs/runbooks/main-owner-review.md). A rule that
# asks for less than main-review.json does not count as that rule.
review_file="$here/../.github/main-review.json"
[ -z "$FIXTURES" ] || review_file="$FIXTURES/main-review.json"
review="$(jq -r .enforcement "$review_file" 2>/dev/null)" || unusable "cannot read $review_file"
required="deletion non_fast_forward"
if [ "$review" = active ]; then
  required="$required pull_request"
  rules="$(printf '%s' "$rules" | jq -c '[.[] | select(.type != "pull_request" or
    (.parameters | .require_code_owner_review and .dismiss_stale_reviews_on_push))]')"
  errors="$(fetch codeowners-errors.json "repos/$repo/codeowners/errors" object | jq -r '[.errors[] | "line \(.line): \(.kind)"] | join("; ")')"
  [ -z "$errors" ] || report "GitHub ignores part of .github/CODEOWNERS: $errors"
elif printf '%s' "$rules" | jq -e 'any(.[]; .type == "pull_request")' >/dev/null; then
  echo "REVIEW: main requires a pull request, and .github/main-review.json does not record it yet (docs/runbooks/main-owner-review.md)"
else
  echo "REVIEW: off; main takes direct pushes (docs/runbooks/main-owner-review.md)"
fi

# One verdict per ruleset carrying one of the rules, each fetched once:
# "<id> clean", "<id> unread" or "<id> bypass <who>".
verdicts=""
for id in $(printf '%s' "$rules" | jq -r --arg required "$required" '[.[] | select(.type | IN($required | split(" ")[])) | .ruleset_id // empty] | unique | .[]'); do
  verdict="$(fetch "ruleset-$id.json" "repos/$repo/rulesets/$id" object | jq -r '
    if (.bypass_actors | type) != "array" then "unread"
    elif (.bypass_actors | length) == 0 then "clean"
    else "bypass \(.name // .id): " + ([.bypass_actors[] | "\(.actor_type)\(if .actor_id then "#\(.actor_id)" else "" end)"] | join(","))
    end')"
  verdicts="$verdicts$id $verdict"$'\n'
done
for rule in $required; do
  ids="$(printf '%s' "$rules" | jq -r --arg r "$rule" '[.[] | select(.type == $r) | .ruleset_id // empty] | unique | .[]')"
  if [ -z "$ids" ]; then
    if [ "$rule" = pull_request ]; then
      report "main does not require an owner's review as .github/main-review.json records; switch it on again (docs/runbooks/main-owner-review.md)"
    else
      report "main has no active '$rule' rule; restore the 'main history' ruleset (docs/runbooks/main-history-rewrite.md)"
    fi
    continue
  fi
  mine="$(grep -E "^($(printf '%s' "$ids" | paste -sd'|' -)) " <<<"$verdicts" | cut -d' ' -f2-)"
  if grep -qx clean <<<"$mine"; then
    continue # one unbypassable ruleset enforces the rule
  elif grep -qx unread <<<"$mine"; then
    note "main's '$rule' rule is active; this token cannot read its bypass list"
  else
    report "main's '$rule' rule can be bypassed by$(sed 's/^bypass / /' <<<"$mine" | paste -sd';' -); remove the bypass actors"
  fi
done

# The release tags: for each pattern of release-tags.json, one active ruleset
# carries all its rules and lets no role but its own past them.
tags_file="$here/../.github/release-tags.json"
tag_rulesets=""
listed="$(fetch rulesets.json "repos/$repo/rulesets?targets=tag&per_page=100" array)"
for id in $(printf '%s' "$listed" | jq -r '.[] | select(.target == "tag" and .enforcement == "active") | .id'); do
  tag_rulesets="$tag_rulesets$(fetch "ruleset-$id.json" "repos/$repo/rulesets/$id" object)"
done
findings="$(printf '%s' "$tag_rulesets" | jq -rs --slurpfile want "$tags_file" '
  def actors: map("\(.actor_type)\(if .actor_id then "#\(.actor_id)" else "" end)");
  . as $live | $want[0] as $want | $want.conditions.ref_name.include[] as $tag
  | [$live[] | select((.conditions.ref_name | (.exclude // []) == [] and (.include | index($tag) or index("~ALL")))
      and ([$want.rules[].type] - [.rules[].type]) == [])
    | if (.bypass_actors | type) == "array" then (.bypass_actors | actors) - ($want.bypass_actors | actors) else null end] as $wider
  | if $wider == [] then "drift no active ruleset covers \($tag)"
    elif any($wider[]; . == []) then empty
    elif any($wider[]; . == null) then "note a ruleset covers \($tag); this token cannot read its bypass list"
    else "drift the ruleset of \($tag) can be bypassed by \($wider | map(join(",")) | join("; "))"
    end' 2>/dev/null)" || unusable "the tag rulesets do not compare with $tags_file"
while read -r kind finding; do
  case "$kind" in
    drift) report "$finding; the owner sets it as docs/runbooks/main-history-rewrite.md#the-release-tags says" ;;
    note) note "$finding" ;;
  esac
done <<<"$findings"

if [ "$drift" -eq 0 ]; then
  suffix=""
  [ "$notes" = 0 ] || suffix=" (except what the NOTE lines say was not read)"
  echo "OK: secret scanning settings, main's rules ($(tr ' ' ',' <<<"$required")) and the release tags' match what the repository records$suffix"
fi
exit "$drift"
