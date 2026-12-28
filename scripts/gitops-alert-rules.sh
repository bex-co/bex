#!/usr/bin/env bash
# Check the platform alert rules and run their unit tests: the rule pack,
# deploy/gitops/base/rules/, and the rules inline in prometheus.yaml
# (docs/ADR010-observability.md, "Rules are tested, not just linted").
#
# gitops-validate.sh runs it when promtool is installed. In CI gitops.yml's
# `rules` job runs it instead, beside `render`: it took 5 to 6 of that job's 12
# minutes. Needs promtool and yq v4, and jq for --changed.
#
#   bash scripts/gitops-alert-rules.sh                  # every test
#   bash scripts/gitops-alert-rules.sh NAME_test.yml... # those
#   bash scripts/gitops-alert-rules.sh --changed BASE   # those the changes since BASE can break
#
# --changed (the ship gate's, scripts/gitops_gate.py) runs each changed test
# file, the tests that name an alert or series whose rule changed or reads one
# that did, and, for a change to prometheus.yaml's inline rules, every test
# that loads them. Any other changed file in rules/ runs everything.
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=lib/toolchains-path.sh
. scripts/lib/toolchains-path.sh
toolchains_path yq promtool jq
# shellcheck source=ops/lib/require-bash.sh
. scripts/ops/lib/require-bash.sh
require_bash 4 # mapfile

pack=deploy/gitops/base/rules/alerting_rules.yml
prometheus=deploy/gitops/base/prometheus.yaml
# helm `values:` is a block-scalar string — from_yaml re-parses it in-process so
# we can pull the rule groups out in a single yq (no second pipe stage).
inline_rules() { yq '.spec.source.helm.values | from_yaml | .serverFiles."platform_gitops_expected.yml"' "$@"; }

# changed_rules OLD NEW: the name of each rule that differs between two rule
# files, and of each rule of NEW whose expression reads one of those, and so on.
changed_rules() {
  jq -nr --slurpfile old <(yq -o=json '.' "$1") --slurpfile new <(yq -o=json '.' "$2") '
    def rules: [.[0].groups[]? | {interval, limit, labels, query_offset} as $group | .rules[]
      | {name: (.alert // .record), expr: (.expr | tostring), $group, rule: .}];
    def readers($rules): . as $names
      | ($names + [$rules[] | select([.expr | scan("[A-Za-z_:][A-Za-z0-9_:]*")] | any(IN($names[]))) | .name] | unique) as $more
      | if $more == $names then . else $more | readers($rules) end;
    ($old | rules) as $was | ($new | rules) as $is
    | ($was - $is) + ($is - $was) | map(.name) | unique | readers($is) | .[]'
}

all_tests() { (cd "${pack%/*}" && printf '%s\n' *_test.yml); }
tests_with() { (cd "${pack%/*}" && grep -l "$@" -- *_test.yml) || true; } # GREP-ARGUMENTS

# changed_tests COMMIT: the test files that the changes since COMMIT can break.
changed_tests() {
  local since="$1" changed path was
  was="$(mktemp -d)"
  changed="$(git diff --name-only --no-renames "$since" -- deploy/gitops/base/rules "$prometheus")"
  for path in $changed; do
    case "$path" in
      *_test.yml) [ ! -f "$path" ] || echo "${path##*/}" ;;
      *.md) ;;
      "$prometheus")
        git show "$since:$path" >"$was/prometheus.yaml" 2>/dev/null || : >"$was/prometheus.yaml"
        if ! cmp -s <(inline_rules "$was/prometheus.yaml") <(inline_rules "$prometheus"); then
          tests_with -E -e '^ *- +platform_gitops_expected\.yml'
        fi
        ;;
      "$pack")
        git show "$since:$path" >"$was/pack.yml" 2>/dev/null || echo 'groups: []' >"$was/pack.yml"
        if ! changed_rules "$was/pack.yml" "$pack" >"$was/names"; then
          all_tests
        elif [ -s "$was/names" ]; then
          tests_with -wF -f "$was/names"
        fi
        ;;
      *) all_tests ;;
    esac
  done | sort -u
  rm -rf "$was"
}

tests=()
case "${1:-}" in
  --changed)
    base="$(git merge-base "${2:?usage: gitops-alert-rules.sh --changed BASE}" HEAD)"
    selected="$(changed_tests "$base")"
    [ -z "$selected" ] || mapfile -t tests <<<"$selected"
    ;;
  "") mapfile -t tests < <(all_tests) ;;
  *) tests=("$@") ;;
esac

rules="$(mktemp -d)"
trap 'rm -rf "$rules"' EXIT
fail=0
echo "==> promtool check + test rules (extracted from prometheus.yaml)"
cp "$pack" "$rules/"
inline_rules "$prometheus" >"$rules/platform_gitops_expected.yml"
# Run inside $rules so the test file's `rule_files: [alerting_rules.yml]` resolves
# to the freshly-extracted pack (promtool resolves rule_files from the CWD).
(cd "$rules" && promtool check rules alerting_rules.yml platform_gitops_expected.yml) \
  || { echo "FAIL: alerting rules do not check clean — see $prometheus + rules/alerting_rules.yml" >&2; fail=1; }
if [ "${#tests[@]}" -eq 0 ]; then
  echo "==> no rule test can break on this change"
  exit "$fail"
fi
for file in "${tests[@]}"; do cp "${pack%/*}/$file" "$rules/"; done
# One promtool per test file, side by side, each held to a time budget
# (w37/m1140; docs/ADR010-observability.md, the rule tests).
bash scripts/promtool-test-rules.sh "$rules" || fail=1
exit "$fail"
