#!/usr/bin/env bash
# Regression tests for scripts/promtool-test-rules.sh (w37/m1140), with a stub
# promtool that sleeps and fails as each fixture file says: the files run side
# by side, one broken file fails the run and is named while the others pass,
# the output is in file-name order whatever order the files finish in, and a
# file over the time budget fails in CI and only warns elsewhere.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/ops/lib/require-bash.sh
require_bash 5

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fail=0
mkdir -p "$tmp/bin" "$tmp/rules"
cat >"$tmp/bin/promtool" <<'STUB'
#!/usr/bin/env bash
# promtool test rules FILE: sleep the seconds FILE names, and fail when it says so.
[ "$1 $2" = "test rules" ] && [ "$#" -eq 3 ] || { echo "stub promtool: unexpected arguments: $*" >&2; exit 2; }
[ -f alerting_rules.yml ] || { echo "stub promtool: not run from the rules directory" >&2; exit 2; }
sleep "$(sed -n 's/^# sleep //p' "$3")"
if grep -q '^# broken' "$3"; then echo "  FAILED: $3 has a broken assertion"; exit 1; fi
echo "Unit Testing: $3"
STUB
chmod +x "$tmp/bin/promtool"
touch "$tmp/rules/alerting_rules.yml"
# Finishing order is the reverse of name order: a_ is slowest.
printf '# sleep 3\n' >"$tmp/rules/a_test.yml"
printf '# sleep 2\n' >"$tmp/rules/b_test.yml"
printf '# sleep 1\n' >"$tmp/rules/c_test.yml"

run() { # run OUTFILE VAR=value…: the runner over the fixtures, under the stub
  local out="$1"
  shift
  env -u CI PATH="$tmp/bin:$PATH" "$@" bash scripts/promtool-test-rules.sh "$tmp/rules" >"$out" 2>&1
}
fails() { ! run "$@"; }
check() { # check WHAT CONDITION…: report WHAT when the condition fails
  local what="$1"
  shift
  if ! "$@"; then
    echo "FAIL: $what" >&2
    sed 's/^/    /' "$tmp/out" >&2
    fail=1
  fi
}

start="$EPOCHREALTIME"
check "three passing files pass" run "$tmp/out" BEX_PROMTOOL_JOBS=3
elapsed="$(awk -v s="$start" -v e="$EPOCHREALTIME" 'BEGIN { printf "%d", e - s }')"
check "three files of 3s, 2s and 1s at 3 at a time take about 3s, not 6s (took ${elapsed}s)" [ "$elapsed" -lt 5 ]
check "lines are in file-name order, not finishing order" \
  [ "$(grep -oE '^(PASS|FAIL) [a-z]_test.yml' "$tmp/out" | tr '\n' ' ')" = "PASS a_test.yml PASS b_test.yml PASS c_test.yml " ]
check "each line carries the file's wall time" grep -qE '^PASS a_test.yml 3\.[0-9]s$' "$tmp/out"

printf '# sleep 0\n# broken\n' >"$tmp/rules/b_test.yml"
check "one broken file fails the run" fails "$tmp/out" BEX_PROMTOOL_JOBS=3
check "the broken file is named FAIL with its promtool output under it" \
  awk '/^FAIL b_test.yml / { getline; found = /FAILED: b_test.yml has a broken assertion/ } END { exit !found }' "$tmp/out"
check "the other files still pass" [ "$(grep -c '^PASS' "$tmp/out")" -eq 2 ]
check "the closing message names the failing file" \
  grep -qx 'FAIL: alerting rules do not test clean in b_test.yml (deploy/gitops/base/rules/)' "$tmp/out"
# 1s each side of the 2s budget: a file that slept 2s took 2.1s on a busy runner.
printf '# sleep 1\n' >"$tmp/rules/b_test.yml"

budget_line='a_test.yml took 3.[0-9]s, over the 2s rule-test budget; split it, or give its long-window groups a coarser evaluation_interval (ADR010, the rule tests)'
check "over budget in CI fails the run" fails "$tmp/out" BEX_PROMTOOL_FILE_BUDGET=2 CI=true
check "over budget in CI names the file and its time" grep -qx "FAIL: $budget_line" "$tmp/out"
check "only the file over budget is named" [ "$(grep -c 'rule-test budget' "$tmp/out")" -eq 1 ]
check "over budget outside CI passes" run "$tmp/out" BEX_PROMTOOL_FILE_BUDGET=2
check "over budget outside CI warns, naming the file and its time" grep -qx "WARN: $budget_line" "$tmp/out"
check "CI=false is outside CI" run "$tmp/out" BEX_PROMTOOL_FILE_BUDGET=2 CI=false
check "the default budget passes files of a few seconds in CI" run "$tmp/out" CI=true

check "a budget that is not a number is refused" fails "$tmp/out" BEX_PROMTOOL_FILE_BUDGET=2m
check "zero jobs is refused" fails "$tmp/out" BEX_PROMTOOL_JOBS=0

rm "$tmp"/rules/*_test.yml
check "a directory without test files fails" fails "$tmp/out"

[ "$fail" -eq 0 ] && echo "PASS: promtool-test-rules.sh runs files side by side, names failures in order and holds the budget"
exit "$fail"
