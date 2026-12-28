#!/usr/bin/env bash
# Check the platform alert rules and run their unit tests: the rule pack,
# deploy/gitops/base/rules/, and the rules inline in prometheus.yaml
# (docs/ADR010-observability.md, "Rules are tested, not just linted").
#
# gitops-validate.sh runs it when promtool is installed. In CI gitops.yml's
# `rules` job runs it instead, beside `render`: it took 5 to 6 of that job's 12
# minutes. Needs promtool and yq v4.
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=lib/toolchains-path.sh
. scripts/lib/toolchains-path.sh
toolchains_path yq promtool

rules="$(mktemp -d)"
trap 'rm -rf "$rules"' EXIT
fail=0
echo "==> promtool check + test rules (extracted from prometheus.yaml)"
cp deploy/gitops/base/rules/alerting_rules.yml deploy/gitops/base/rules/*_test.yml "$rules/"
# helm `values:` is a block-scalar string — from_yaml re-parses it in-process so
# we can pull the rule groups out in a single yq (no second pipe stage).
yq '.spec.source.helm.values | from_yaml | .serverFiles."platform_gitops_expected.yml"' \
  deploy/gitops/base/prometheus.yaml >"$rules/platform_gitops_expected.yml"
# Run inside $rules so the test file's `rule_files: [alerting_rules.yml]` resolves
# to the freshly-extracted pack (promtool resolves rule_files from the CWD).
(cd "$rules" && promtool check rules alerting_rules.yml platform_gitops_expected.yml) \
  || { echo "FAIL: alerting rules do not check clean — see deploy/gitops/base/prometheus.yaml + rules/alerting_rules.yml" >&2; fail=1; }
# One promtool per test file, side by side, each held to a time budget
# (w37/m1140; docs/ADR010-observability.md, the rule tests).
bash scripts/promtool-test-rules.sh "$rules" || fail=1
exit "$fail"
