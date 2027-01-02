#!/usr/bin/env bash
# Self-test for scripts/github-repo-security-drift.sh (w3/m365 t004): every way
# the repository's push-time secret refusal or main's history protection can
# silently turn off must be reported — secret scanning or push protection
# disabled, a missing deletion or non-fast-forward rule, an owner's review that
# is recorded as on and is missing or weaker, release tags without their ruleset
# or with a wider one, a bypass actor — the intended shape must pass, and what a
# non-admin token cannot read must be said, never passed off as checked. Fixtures
# stand in for the GitHub API.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="$here/github-repo-security-drift.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

admin_repo() { # admin_repo <secret_scanning> <push_protection>
  printf '{"full_name":"o/r","security_and_analysis":{"secret_scanning":{"status":"%s"},"secret_scanning_push_protection":{"status":"%s"},"secret_scanning_non_provider_patterns":{"status":"disabled"},"secret_scanning_validity_checks":{"status":"disabled"}}}' "$1" "$2"
}
both_rules='[{"type":"deletion","ruleset_id":7},{"type":"non_fast_forward","ruleset_id":7}]'
no_bypass='{"id":7,"name":"main history","bypass_actors":[]}'

fresh() { # a fixture dir holding the intended shape, read with an admin token
  dir="$(mktemp -d "$tmp/f.XXXXXX")"
  admin_repo enabled enabled >"$dir/repo.json"
  printf '%s' "$both_rules" >"$dir/rules-main.json"
  printf '%s' "$no_bypass" >"$dir/ruleset-7.json"
  printf '{"enforcement":"disabled"}' >"$dir/main-review.json"
  printf '[{"id":27,"target":"branch","enforcement":"active"},{"id":20,"target":"tag","enforcement":"active"}]' >"$dir/rulesets.json"
  cp "$tags_file" "$dir/ruleset-20.json"
}
tags_file="$here/../.github/release-tags.json"

# tagged <jq edit of the release tags' ruleset> — the intended shape but for that.
tagged() {
  fresh
  jq -c "$1" "$tags_file" >"$dir/ruleset-20.json"
}

# reviewed [<jq edit of the rule's parameters>] — the shape with the owner's review recorded and on.
reviewed() {
  fresh
  printf '{"enforcement":"active"}' >"$dir/main-review.json"
  printf '{"errors":[]}' >"$dir/codeowners-errors.json"
  printf '{"id":9,"name":"main review","bypass_actors":[]}' >"$dir/ruleset-9.json"
  jq -c --argjson rule '{"type":"pull_request","ruleset_id":9,"parameters":{"require_code_owner_review":true,"dismiss_stale_reviews_on_push":true}}' \
    '. + [$rule | .parameters |= ('"${1:-.}"')]' <<<"$both_rules" >"$dir/rules-main.json"
}

# case_run <label> <want-rc> <needle> [<absent needle>] — runs against $dir.
case_run() {
  local label="$1" want="$2" needle="$3" absent="${4:-}" out got
  set +e
  out="$(BEX_REPO_SECURITY_FIXTURE_DIR="$dir" "$SCRIPT" 2>&1)"
  got=$?
  set -e
  bad() { echo "FAIL: $label — $1: $out" >&2; fails=$((fails + 1)); }
  if [ "$got" -ne "$want" ]; then
    bad "exit $got, want $want"
  elif [ -n "$needle" ] && ! grep -qF "$needle" <<<"$out"; then
    bad "output did not contain '$needle'"
  elif [ -n "$absent" ] && grep -qF "$absent" <<<"$out"; then
    bad "output contained '$absent'"
  else
    echo "ok: $label"
  fi
}

fresh
case_run "intended shape passes" 0 "OK:" "DRIFT"

fresh
admin_repo disabled enabled >"$dir/repo.json"
case_run "secret scanning disabled" 1 "DRIFT: secret_scanning is disabled"

fresh
admin_repo enabled disabled >"$dir/repo.json"
case_run "push protection disabled" 1 "DRIFT: secret_scanning_push_protection is disabled"

fresh
printf '{"full_name":"o/r","security_and_analysis":{}}' >"$dir/repo.json"
case_run "settings missing from an admin read" 1 "DRIFT: secret_scanning_push_protection is absent"

fresh
printf '%s' '[{"type":"non_fast_forward","ruleset_id":7}]' >"$dir/rules-main.json"
case_run "deletion rule missing" 1 "DRIFT: main has no active 'deletion' rule"

fresh
printf '%s' '[{"type":"deletion","ruleset_id":7}]' >"$dir/rules-main.json"
case_run "non-fast-forward rule missing" 1 "DRIFT: main has no active 'non_fast_forward' rule"

fresh
printf '[]' >"$dir/rules-main.json"
case_run "ruleset removed or disabled" 1 "'non_fast_forward' rule"

fresh
printf '%s' '{"id":7,"name":"main history","bypass_actors":[{"actor_type":"RepositoryRole","actor_id":5,"bypass_mode":"always"}]}' >"$dir/ruleset-7.json"
case_run "bypass actor added" 1 "can be bypassed by main history: RepositoryRole#5"

fresh
printf '%s' '[{"type":"deletion","ruleset_id":7},{"type":"deletion","ruleset_id":8},{"type":"non_fast_forward","ruleset_id":7}]' >"$dir/rules-main.json"
printf '%s' '{"id":8,"name":"other","bypass_actors":[{"actor_type":"OrganizationAdmin"}]}' >"$dir/ruleset-8.json"
case_run "a second, bypassable ruleset does not hide an unbypassed one" 0 "OK:" "DRIFT"

fresh
printf '{"full_name":"o/r"}' >"$dir/repo.json"
printf '200' >"$dir/secret-scanning-alerts.status"
case_run "non-admin token: alerts readable" 0 "push protection needs an admin token" "DRIFT"

fresh
printf '{"full_name":"o/r"}' >"$dir/repo.json"
printf '404' >"$dir/secret-scanning-alerts.status"
case_run "non-admin token: secret scanning disabled" 1 "DRIFT: secret_scanning is disabled (the alerts endpoint answers 404)"

fresh
printf '{"full_name":"o/r"}' >"$dir/repo.json"
printf '403' >"$dir/secret-scanning-alerts.status"
case_run "non-admin token: nothing readable is said, not passed off" 0 "were not checked"

fresh
printf '%s' '{"id":7,"name":"main history"}' >"$dir/ruleset-7.json"
case_run "bypass list unreadable is a note" 0 "except what the NOTE lines say" "DRIFT"

fresh
rm "$dir/rules-main.json"
case_run "missing read is unusable, never a pass" 2 "UNUSABLE"

fresh
printf '{"full_name":"o/r"}' >"$dir/repo.json"
printf '500' >"$dir/secret-scanning-alerts.status"
case_run "non-admin token: a failed alerts read is unusable, never a pass" 2 "UNUSABLE"

fresh
printf '{"full_name":"o/r"}' >"$dir/repo.json"
case_run "non-admin token: a missing alerts answer is unusable" 2 "UNUSABLE"

fresh
printf '%s' '{"id":7,"name":"main history","bypass_actors":null}' >"$dir/ruleset-7.json"
case_run "a null bypass list is unread, not clean" 0 "cannot read its bypass list"

fresh
printf 'not json' >"$dir/ruleset-7.json"
case_run "a garbage ruleset read is unusable" 2 "UNUSABLE"

fresh
printf '%s' '[{"type":"deletion","ruleset_id":7},{"type":"non_fast_forward","ruleset_id":7}]' >"$dir/rules-main.json"
printf '%s' '{"id":7,"name":"main history","bypass_actors":[{"actor_type":"DeployKey","bypass_mode":"always"}]}' >"$dir/ruleset-7.json"
case_run "a bypass on the only ruleset is drift for both rules" 1 "'non_fast_forward' rule can be bypassed by main history: DeployKey"

fresh
printf 'not json' >"$dir/rules-main.json"
case_run "garbage read is unusable" 2 "UNUSABLE"

fresh
case_run "owner's review recorded as off: said, and no drift" 0 "REVIEW: off" "DRIFT"

reviewed
printf '{"enforcement":"disabled"}' >"$dir/main-review.json"
case_run "owner's review on before it is recorded: said, and no drift" 0 "does not record it yet" "DRIFT"

reviewed
case_run "owner's review recorded and on" 0 "main's rules (deletion,non_fast_forward,pull_request)" "DRIFT"

reviewed '.require_code_owner_review = false'
case_run "a pull request without an owner's review is drift" 1 "DRIFT: main does not require an owner's review"

reviewed '.dismiss_stale_reviews_on_push = false'
case_run "an approval that outlives a later push is drift" 1 "DRIFT: main does not require an owner's review"

reviewed
printf '%s' "$both_rules" >"$dir/rules-main.json"
case_run "owner's review removed" 1 "DRIFT: main does not require an owner's review"

reviewed
printf '{"id":9,"name":"main review","bypass_actors":[{"actor_type":"DeployKey"}]}' >"$dir/ruleset-9.json"
case_run "a bypass of the owner's review is drift" 1 "'pull_request' rule can be bypassed by main review: DeployKey"

reviewed
printf '{"errors":[{"line":2,"kind":"Unknown owner"}]}' >"$dir/codeowners-errors.json"
case_run "a CODEOWNERS line GitHub ignores is drift" 1 "DRIFT: GitHub ignores part of .github/CODEOWNERS: line 2: Unknown owner"

reviewed
rm "$dir/codeowners-errors.json"
case_run "unread CODEOWNERS errors are unusable, never a pass" 2 "UNUSABLE"

fresh
rm "$dir/main-review.json"
case_run "an unreadable record is unusable" 2 "UNUSABLE"

# The release tags' ruleset.
fresh
printf '[]' >"$dir/rulesets.json"
case_run "no ruleset for the release tags" 1 "DRIFT: no active ruleset covers refs/tags/bex-cli/v*"
case_run "no ruleset for the release tags, the mobile ones too" 1 "DRIFT: no active ruleset covers refs/tags/bex-mobile/v*"

fresh
printf '[{"id":20,"target":"tag","enforcement":"disabled"}]' >"$dir/rulesets.json"
case_run "the release tags' ruleset switched off" 1 "DRIFT: no active ruleset covers refs/tags/bex-cli/v*"

tagged '.conditions.ref_name.include = ["refs/tags/bex-cli/v*"]'
case_run "a ruleset that leaves out the mobile tags" 1 "DRIFT: no active ruleset covers refs/tags/bex-mobile/v*" "bex-cli/v*"

tagged '.conditions.ref_name.exclude = ["refs/tags/bex-cli/v1*"]'
case_run "a ruleset with an excluded tag" 1 "DRIFT: no active ruleset covers refs/tags/bex-cli/v*"

for rule in creation update deletion; do
  tagged ".rules |= map(select(.type != \"$rule\"))"
  case_run "a ruleset without its $rule rule" 1 "DRIFT: no active ruleset covers refs/tags/bex-cli/v*"
done

for actor in '{"actor_type":"RepositoryRole","actor_id":4}' '{"actor_type":"DeployKey"}' '{"actor_type":"Integration","actor_id":5}'; do
  tagged ".bypass_actors += [$actor]"
  who="$(jq -r '.actor_type + if .actor_id then "#\(.actor_id)" else "" end' <<<"$actor")"
  case_run "a wider bypass of the release tags' ruleset ($who)" 1 "DRIFT: the ruleset of refs/tags/bex-cli/v* can be bypassed by $who;"
done

tagged '.bypass_actors = []'
case_run "a narrower bypass is no drift" 0 "OK:" "DRIFT"

tagged 'del(.bypass_actors)'
case_run "the release tags' bypass list unread is a note" 0 "NOTE: a ruleset covers refs/tags/bex-mobile/v*; this token cannot read its bypass list" "DRIFT"

tagged '.conditions.ref_name.include = ["~ALL"]'
case_run "a ruleset on every tag covers the release tags" 0 "OK:" "DRIFT"

fresh
printf '[{"id":20,"target":"tag","enforcement":"active"},{"id":21,"target":"tag","enforcement":"active"}]' >"$dir/rulesets.json"
jq -c '.bypass_actors = [{"actor_type":"DeployKey"}]' "$tags_file" >"$dir/ruleset-21.json"
case_run "a second, wider tag ruleset does not hide the recorded one" 0 "OK:" "DRIFT"

fresh
rm "$dir/rulesets.json"
case_run "an unread ruleset list is unusable, never a pass" 2 "UNUSABLE"

fresh
rm "$dir/ruleset-20.json"
case_run "an unread tag ruleset is unusable, never a pass" 2 "UNUSABLE"

fresh
printf 'not json' >"$dir/ruleset-20.json"
case_run "a garbage tag ruleset is unusable" 2 "UNUSABLE"

# Every tag that starts a workflow is one the ruleset covers.
triggers="$(sed -nE 's/^    tags: \[(.*)\].*/\1/p' "$here"/../.github/workflows/*.yml | tr ',' '\n' | tr -d ' "' | sort -u | sed 's|^|refs/tags/|')"
covered="$(jq -r '.conditions.ref_name.include[]' "$tags_file" | sort)"
if [ "$triggers" = "$covered" ] && [ "$(grep -lE '^    tags:' "$here"/../.github/workflows/*.yml | wc -l)" -eq "$(wc -l <<<"$covered")" ]; then
  echo "ok: the ruleset covers each tag that starts a workflow"
else
  echo "FAIL: workflows start on '$triggers', the ruleset covers '$covered'" >&2
  fails=$((fails + 1))
fi

if [ "$fails" -gt 0 ]; then
  echo "$fails case(s) failed" >&2
  exit 1
fi
echo "all github-repo-security-drift cases passed"
