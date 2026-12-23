# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w5/m503/t007: Prometheus 3 stores a scraped classic-histogram bucket le="5"
# as le="5.0", so a rule or panel matching le="5" reads nothing, and
# BexApiLogsReadSlow sat silent on production while promtool's unit test
# (whose input keeps le="5") passed. Match a bucket as le=~"5|5\\.0".
echo "==> no rule or panel matches a histogram bucket by an integer le"
integer_le="$(grep -rnE 'le[[:space:]]*!?=[[:space:]]*\\?"[0-9]+\\?"' deploy/gitops \
  --include='*.yml' --include='*.yaml' --include='*.json' |
  grep -vE '^[^:]+_test\.yml:|^[^:]+:[0-9]+:[[:space:]]*#' || true)"
if [ -n "$integer_le" ]; then
  printf '%s\n' "$integer_le" >&2
  echo "FAIL: Prometheus 3 stores le=\"N\" as le=\"N.0\"; match the bucket as le=~\"N|N\\\\.0\"" >&2
  fail=1
fi

if command -v promtool >/dev/null 2>&1; then
  # CI exercises the pinned filesystem exporter while reusing the same render;
  # ordinary local validation remains Docker-free unless explicitly requested.
  platform_metrics_args=()
  if [ "${GITOPS_TEST_FILESYSTEM_COLLECTOR:-0}" = "1" ]; then
    platform_metrics_args+=(--collector)
  fi
  python3 scripts/test_platform_metrics.py "${platform_metrics_args[@]}" || fail=1
  echo "==> promtool check + test rules (extracted from prometheus.yaml)"
  # helm `values:` is a block-scalar string — from_yaml re-parses it in-process so
  # we can pull the rule groups out in a single yq (no second pipe stage).
  cp deploy/gitops/base/rules/alerting_rules.yml "$tmp/alerting_rules.yml"
  yq '.spec.source.helm.values | from_yaml | .serverFiles."platform_gitops_expected.yml"' \
    deploy/gitops/base/prometheus.yaml >"$tmp/platform_gitops_expected.yml"
  cp deploy/gitops/base/rules/*_test.yml "$tmp/"
  # Run inside $tmp so the test file's `rule_files: [alerting_rules.yml]` resolves
  # to the freshly-extracted pack (promtool resolves rule_files from the CWD).
  ( cd "$tmp" && promtool check rules alerting_rules.yml platform_gitops_expected.yml ) \
    || { echo "FAIL: alerting rules do not check clean — see deploy/gitops/base/prometheus.yaml + rules/alerting_rules.yml" >&2; fail=1; }
  # One promtool per test file, side by side, each held to a time budget
  # (w37/m1140; docs/ADR010-observability.md, the rule tests).
  bash scripts/promtool-test-rules.sh "$tmp" || fail=1
else
  echo "WARN: promtool not installed — skipping alerting-rule check/test (docs/ADR010-observability.md)" >&2
fi

# The Alertmanager config (w10/m1181): nothing loaded it before production
# did. amtool is the version production runs (the prometheus chart's
# alertmanager appVersion, v0.27.0; CI installs it beside promtool). Each tier
# must reach its receiver (scripts/test_alert_digest.py replays the warning
# digest's schedule over a year of Pacific time).
if command -v amtool >/dev/null 2>&1; then
  echo "==> amtool check-config + routes test (Alertmanager config from prometheus.yaml)"
  yq '.spec.source.helm.values | from_yaml | .alertmanager.config' \
    deploy/gitops/base/prometheus.yaml >"$tmp/alertmanager.yml"
  amtool check-config "$tmp/alertmanager.yml" >/dev/null \
    || { echo "FAIL: amtool check-config rejects the Alertmanager config in deploy/gitops/base/prometheus.yaml" >&2; fail=1; }
  # receiver, then the labels of an alert that must reach it.
  while read -r -a route; do
    amtool config routes test --config.file="$tmp/alertmanager.yml" \
      --verify.receivers="${route[0]}" "${route[@]:1}" >/dev/null \
      || { echo "FAIL: an alert labelled ${route[*]:1} does not reach receiver ${route[0]}" >&2; fail=1; }
  done <<'ROUTES'
platform-digest alertname=ZotRegistryFillingUp severity=warning namespace=bex-registry
platform alertname=ZotRegistryAlmostFull severity=critical namespace=bex-registry
null alertname=TenantCustomDomainCertNotReady severity=info
null alertname=Watchdog severity=none
ROUTES
else
  echo "WARN: amtool not installed — skipping the Alertmanager config check (docs/ADR010-observability.md)" >&2
fi
