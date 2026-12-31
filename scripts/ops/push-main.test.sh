#!/usr/bin/env bash
# Self-test for scripts/ops/push-main.sh: while main takes direct pushes a
# landing is one push and nothing else; when main requires a pull request the
# same commits land through one, a change an owner has to approve stays open and
# is reported, and every other refusal leaves nothing behind. A bare repository
# whose hook answers in GitHub's words (recorded 2026-12-30) stands in for
# GitHub, and a stub for gh.
set -euo pipefail
SCRIPT="$(cd "$(dirname "$0")" && pwd)/push-main.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

unset GITHUB_REPOSITORY GH_TOKEN GITHUB_TOKEN
export GIT_CONFIG_GLOBAL="$tmp/gitconfig" GIT_CONFIG_SYSTEM=/dev/null PUSH_MAIN_DELAY=0 STATE="$tmp/state"
git config --global user.email t@t && git config --global user.name t
git config --global init.defaultBranch main

mkdir "$tmp/bin"
cat >"$tmp/bin/gh" <<'GH'
#!/usr/bin/env bash
echo "$*" >>"$STATE/gh"
case "$1 $2" in
  "pr view") [ -e "$STATE/pulls/$(basename "$3")" ] && echo "https://github.test/pull/1" ;;
  "pr create")
    [ ! -e "$STATE/no-pulls" ] || { echo "GitHub Actions is not permitted to create or approve pull requests" >&2; exit 1; }
    while [ $# -gt 0 ]; do [ "$1" != --head ] || head="$2"; shift; done
    touch "$STATE/pulls/$(basename "$head")"
    [ ! -e "$STATE/race" ] || (rm "$STATE/rule" && cd "$(cat "$STATE/race")" && git push -q origin main && touch "$STATE/rule")
    echo "https://github.test/pull/1"
    ;;
esac
GH
chmod +x "$tmp/bin/gh"
export PATH="$tmp/bin:$PATH"

# fresh — a new origin with one commit on main, and a clone of it in $wt.
fresh() {
  rm -rf "$STATE" "$tmp/origin.git" "$tmp/wt"
  mkdir -p "$STATE/pulls"
  : >"$STATE/gh"
  : >"$STATE/pushes"
  git init -q --bare "$tmp/origin.git"
  cat >"$tmp/origin.git/hooks/pre-receive" <<'HOOK'
#!/usr/bin/env bash
while read -r old new ref; do
  echo "$ref" >>"$STATE/pushes"
  [ "$ref" = refs/heads/main ] && [ -e "$STATE/rule" ] || continue
  if [ ! -e "$STATE/pulls/$(git rev-parse --short=12 "$new")" ]; then
    echo "- Changes must be made through a pull request." >&2
    exit 1
  fi
  # GitHub needs a moment to see a new pull request.
  if [ -s "$STATE/slow" ]; then
    sed -i.bak 1d "$STATE/slow"
    echo "- Changes must be made through a pull request." >&2
    exit 1
  fi
  if git diff --name-only "$old" "$new" | grep -q ^owned/ && [ ! -e "$STATE/approved" ]; then
    echo "- Waiting on code owner review from octocat." >&2
    exit 1
  fi
  if [ -e "$STATE/other-rule" ]; then
    echo "- When rebase merges are not allowed, merges must occur on the web." >&2
    exit 1
  fi
done
HOOK
  chmod +x "$tmp/origin.git/hooks/pre-receive"
  git clone -q "$tmp/origin.git" "$tmp/wt" 2>/dev/null
  wt="$tmp/wt"
  mkdir "$wt/owned"
  touch "$wt/free" "$wt/owned/script"
  git -C "$wt" add -A && git -C "$wt" commit -qm start && git -C "$wt" push -q origin main
  : >"$STATE/pushes"
}
change() { echo "$RANDOM$RANDOM" >>"$wt/$1"; git -C "$wt" commit -qam "change $1"; }
land() { rc=0; (cd "$wt" && bash "$SCRIPT") >"$tmp/out" 2>"$tmp/err" || rc=$?; }
on_main() { [ "$(git -C "$tmp/origin.git" rev-parse main)" = "$(git -C "$wt" rev-parse HEAD)" ]; }
branches() { git -C "$tmp/origin.git" for-each-ref --format='%(refname:short)' refs/heads | grep -cv '^main$' || true; }

# expect <label> <want rc> <condition…> — each condition is a shell test.
expect() {
  local label="$1" want="$2" cond
  shift 2
  if [ "$rc" -ne "$want" ]; then
    echo "FAIL: $label — exit $rc, want $want: $(cat "$tmp/err")" >&2
    fails=$((fails + 1))
    return
  fi
  for cond in "$@"; do
    if ! eval "$cond"; then
      echo "FAIL: $label — not so: $cond" >&2
      cat "$tmp/out" "$tmp/err" >&2
      fails=$((fails + 1))
      return
    fi
  done
  echo "ok: $label"
}

fresh
change free
land
expect "rule off: one push to main and no call to gh" 0 on_main '[ "$(cat "$STATE/pushes")" = refs/heads/main ]' '[ ! -s "$STATE/gh" ]'

fresh
change owned/script
land
expect "rule off: a listed path lands like any other" 0 on_main '[ ! -s "$STATE/gh" ]'

fresh
touch "$STATE/rule"
change free
change free
land
expect "rule on: every commit lands with its own id, the branch is gone" 0 on_main '[ "$(branches)" = 0 ]' 'grep -q "landed through https://github.test/pull/1" "$tmp/err"'

fresh
touch "$STATE/rule"
printf '1\n2\n' >"$STATE/slow"
change free
land
expect "rule on: waits until GitHub sees the pull request" 0 on_main

fresh
touch "$STATE/rule"
change owned/script
land
expect "rule on: a listed path waits, and the pull request stays open" 3 '! on_main' '[ "$(branches)" = 1 ]' 'grep -q "WAITS FOR REVIEW: https://github.test/pull/1 needs an approval from octocat" "$tmp/err"'
land
expect "landing it again opens no second pull request" 3 '[ "$(grep -c "^pr create" "$STATE/gh")" = 1 ]'
touch "$STATE/approved"
land
expect "once approved, it lands" 0 on_main

fresh
touch "$STATE/rule" "$STATE/no-pulls"
change free
land
expect "a refused pull request leaves no branch" 1 '! on_main' '[ "$(branches)" = 0 ]' 'grep -q "not permitted to create" "$tmp/err"'

fresh
touch "$STATE/rule" "$STATE/other-rule"
change free
land
expect "another rule's refusal leaves no branch" 1 '! on_main' '[ "$(branches)" = 0 ]' 'grep -q "rebase merges are not allowed" "$tmp/err"'

# A lost race must reach deploy.yml in the words its retry matches.
# shellcheck disable=SC2034 # read by a condition expect evaluates
retryable="$(sed -nE 's/.*grep -Eq "(\^!.*)" <<<"\$result".*/\1/p' "$(dirname "$SCRIPT")/../../.github/workflows/deploy.yml" | sed 's/\\\\/\\/g')"
for rule in off on; do
  fresh
  [ "$rule" = off ] || touch "$STATE/rule" "$STATE/pulls/$(git -C "$wt" rev-parse --short=12 HEAD)"
  git clone -q "$tmp/origin.git" "$tmp/other.$rule" 2>/dev/null
  change free
  rm -f "$STATE/rule"
  (cd "$tmp/other.$rule" && echo x >>free && git commit -qam other && git push -q origin main)
  [ "$rule" = off ] || touch "$STATE/rule"
  land
  expect "rule $rule: a lost race is one deploy.yml retries" 1 '[ -n "$retryable" ]' 'grep -Eq "$retryable" "$tmp/out"' '[ "$(branches)" = 0 ]' '[ ! -s "$STATE/gh" ]'
done

fresh
git clone -q "$tmp/origin.git" "$tmp/racer" 2>/dev/null
(cd "$tmp/racer" && echo x >>free && git commit -qam other)
echo "$tmp/racer" >"$STATE/race"
touch "$STATE/rule"
change free
land
expect "main moves while the pull request opens: a lost race, and nothing left" 1 '! on_main' 'grep -Eq "$retryable" "$tmp/out"' '[ "$(branches)" = 0 ]'

fresh
touch "$STATE/rule"
change free
mkdir "$tmp/hooks"
printf '#!/bin/sh\necho "pushcheck: refusing" >&2\nexit 1\n' >"$tmp/hooks/pre-push"
chmod +x "$tmp/hooks/pre-push"
git -C "$wt" config core.hooksPath "$tmp/hooks"
land
expect "a commit the pre-push hook refuses reaches no branch" 1 '[ ! -s "$STATE/pushes" ]' '[ ! -s "$STATE/gh" ]'

# Every workflow job that commits to main uses the script and can open its pull
# request. cli-release.yml pushes the Homebrew tap, another repository.
workflows="$(dirname "$SCRIPT")/../../.github/workflows"
# shellcheck disable=SC2034 # read by a condition expect evaluates
direct="$(cd "$workflows" && grep -lE 'git push\b.*\borigin (HEAD:)?main\b' *.yml | grep -vx cli-release.yml || true)"
callers="$(cd "$workflows" && grep -l 'scripts/ops/push-main\.sh' *.yml)"
# shellcheck disable=SC2034 # read by a condition expect evaluates
unable="$(cd "$workflows" && awk '
  function done_job() { if (calls && !(writes && token)) print FILENAME ": " job }
  FNR == 1 { done_job(); calls = 0 }
  /^  [a-z][a-z0-9-]*:$/ { done_job(); job = $1; calls = writes = token = 0 }
  /^      pull-requests: write/ { writes = 1 }
  /^          GH_TOKEN: \$\{\{ github\.token \}\}/ { token = 1 }
  /bash scripts\/ops\/push-main\.sh/ { calls = 1 }
  END { done_job() }' $callers)"
rc=0
expect "no workflow pushes main another way, and each caller can open a pull request" 0 '[ -z "$direct" ]' '[ "$(wc -w <<<"$callers")" -ge 4 ]' '[ -z "$unable" ]'

rc=0
bash "$SCRIPT" now >"$tmp/out" 2>"$tmp/err" || rc=$?
expect "an argument is a usage error" 2 'grep -q ^usage: "$tmp/err"'

[ "$fails" -eq 0 ] || { echo "$fails check(s) failed" >&2; exit 1; }
echo "push-main: ok"
