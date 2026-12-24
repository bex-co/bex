#!/usr/bin/env bash
# Run each alert-rule test file in DIR through its own `promtool test rules`,
# side by side (w37/m1140). promtool evaluates the whole rule pack at every
# evaluation step of every test group, so a file costs its steps; one serial
# call over every file took 19m35s of gitops.yml's 20-minute validate step.
#
#   bash scripts/promtool-test-rules.sh DIR
#
# DIR holds the *_test.yml files and the rule files they name (promtool reads
# rule_files from its working directory). Each file prints PASS or FAIL and its
# wall time, in file-name order however they finish, a failing file's output
# under its line. A file over BEX_PROMTOOL_FILE_BUDGET seconds (default 120)
# fails the run in CI and warns elsewhere, where a loaded host runs slower: one
# slow file is the whole phase's floor. BEX_PROMTOOL_JOBS sets how many run at
# once (default: the CPU count, at most 8).
set -euo pipefail
export LC_ALL=C
# shellcheck source=scripts/ops/lib/require-bash.sh
. "$(dirname "$0")/ops/lib/require-bash.sh"
require_bash 5
dir="${1:?usage: promtool-test-rules.sh DIR}"
budget="${BEX_PROMTOOL_FILE_BUDGET:-120}"
jobs="${BEX_PROMTOOL_JOBS:-$(getconf _NPROCESSORS_ONLN 2>/dev/null || echo 2)}"
[ -n "${BEX_PROMTOOL_JOBS:-}" ] || [ "$jobs" -le 8 ] || jobs=8
case "$budget:$jobs" in *[!0-9:]* | :* | *: | *:0) echo "FAIL: BEX_PROMTOOL_FILE_BUDGET and BEX_PROMTOOL_JOBS must be whole numbers, jobs at least 1" >&2; exit 2 ;; esac
case "${CI:-}" in "" | false | 0) over_level=WARN ;; *) over_level=FAIL ;; esac

cd "$dir"
shopt -s nullglob
files=(*_test.yml)
[ "${#files[@]}" -gt 0 ] || { echo "FAIL: no *_test.yml in $dir" >&2; exit 1; }
out="$(mktemp -d)"
trap 'rm -rf "$out"' EXIT
start="$EPOCHREALTIME"
# Each child records its verdict and exits 0, so xargs runs every file.
# shellcheck disable=SC2016 # expanded by the child bash, not here
printf '%s\0' "${files[@]}" | OUT="$out" xargs -0 -n 1 -P "$jobs" bash -c '
  s="$EPOCHREALTIME"
  if promtool test rules "$1" >"$OUT/$1.log" 2>&1; then v=PASS; else v=FAIL; fi
  echo "$v $(awk -v s="$s" -v e="$EPOCHREALTIME" "BEGIN { printf \"%.1f\", e - s }")" >"$OUT/$1.verdict"' _

failed=() over=()
for f in "${files[@]}"; do
  read -r verdict seconds <"$out/$f.verdict" || { verdict=FAIL seconds=0; }
  echo "$verdict $f ${seconds}s"
  [ "$verdict" = PASS ] || { sed 's/^/    /' "$out/$f.log"; failed+=("$f"); }
  if awk -v s="$seconds" -v b="$budget" 'BEGIN { exit !(s > b) }'; then
    echo "$over_level: $f took ${seconds}s, over the ${budget}s rule-test budget; split it, or give its long-window groups a coarser evaluation_interval (ADR010, the rule tests)" >&2
    [ "$over_level" = WARN ] || over+=("$f")
  fi
done
echo "==> ${#files[@]} rule-test files in $(awk -v s="$start" -v e="$EPOCHREALTIME" 'BEGIN { printf "%.0f", e - s }')s, $jobs at a time"
[ "${#failed[@]}" -eq 0 ] || echo "FAIL: alerting rules do not test clean in ${failed[*]} (deploy/gitops/base/rules/)" >&2
[ "${#failed[@]}" -eq 0 ] && [ "${#over[@]}" -eq 0 ]
