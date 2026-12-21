#!/usr/bin/env bash
# Regression tests for scripts/obs-scrape-keep-check.sh (w6/122): the current
# tree passes; dropping a family an alert reads from its job's keep-list fails
# and names the series (the w6/m334 bex_usage_* miss). The same holds for a
# kube-state-metrics metric that is not on its allowlist.
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fail=0

if ! bash scripts/obs-scrape-keep-check.sh >"$tmp/pass.out" 2>&1; then
  echo "FAIL: the current tree should pass:" >&2
  tail -5 "$tmp/pass.out" >&2
  fail=1
fi

sed 's/|api|usage)_\.\*/|api)_.*/' deploy/gitops/base/prometheus.yaml >"$tmp/prometheus.yaml"
if cmp -s deploy/gitops/base/prometheus.yaml "$tmp/prometheus.yaml"; then
  echo "FAIL: fixture edit did not apply; update this test with the bex-api keep-list" >&2
  fail=1
elif OBS_PROMETHEUS_FILE="$tmp/prometheus.yaml" bash scripts/obs-scrape-keep-check.sh >"$tmp/drop.out" 2>&1; then
  echo "FAIL: a dropped bex_usage_* family should fail the check" >&2
  fail=1
elif ! grep -q 'bex_usage_oldest_unmetered_hour_timestamp_seconds (read by UsageHourNearlyUnmeterable) is kept by no scrape job' "$tmp/drop.out"; then
  echo "FAIL: the failure should name the dropped series and its alert:" >&2
  tail -3 "$tmp/drop.out" >&2
  fail=1
fi

# kube-state-metrics (w27/m1135): a rule, dashboard, source or runbook may name
# only a metric its metricAllowlist exports.
expect_fail() { # what it proves, text the failure must contain, then VAR=value…
  local name="$1" want="$2"
  shift 2
  if env "$@" bash scripts/obs-scrape-keep-check.sh >"$tmp/out" 2>&1; then
    echo "FAIL: $name should fail the check" >&2
    fail=1
  elif ! grep -qF -- "$want" "$tmp/out"; then
    echo "FAIL: $name should say: $want" >&2
    tail -3 "$tmp/out" >&2
    fail=1
  fi
}

prom=deploy/gitops/base/prometheus.yaml
yq '.groups[0].rules += [{"alert": "QuotaFull", "expr": "kube_resourcequota{type=\"used\"} > 9"}]' \
  deploy/gitops/base/rules/alerting_rules.yml >"$tmp/rules.yml"
expect_fail "a rule naming an unlisted metric" \
  "kube_resourcequota (named in $tmp/rules.yml) is not exported: add ^kube_resourcequota\$ to" OBS_RULES_FILE="$tmp/rules.yml"

sed 's/^\( *- \)^kube_pod_info\$$/&\n\1^kube_resourcequota$/' "$prom" >"$tmp/listed.yaml"
if ! OBS_RULES_FILE="$tmp/rules.yml" OBS_PROMETHEUS_FILE="$tmp/listed.yaml" \
  bash scripts/obs-scrape-keep-check.sh >"$tmp/out" 2>&1; then
  echo "FAIL: the same rule should pass once the metric is listed:" >&2
  tail -3 "$tmp/out" >&2
  fail=1
fi

# The query's first name follows a JSON line break.
printf '%s\n' '"expr": "sum(\nkube_limitrange)"' >"$tmp/dashboard.yaml"
expect_fail "a dashboard naming an unlisted metric" \
  "kube_limitrange (named in $tmp/dashboard.yaml) is not exported" OBS_READER_FILE="$tmp/dashboard.yaml"

cat >"$tmp/query.go" <<'EOF'
query := `{__name__=~"kube_pod_(info|owner)"}`
EOF
expect_fail "a name the check cannot read whole" \
  "kube_pod_ (named in $tmp/query.go) is part of a metric name" OBS_READER_FILE="$tmp/query.go"

# Dropping a listed metric names the reader it would blind, in the default scan.
while read -r metric reader; do
  grep -vF -- "- ^$metric\$" "$prom" >"$tmp/dropped.yaml"
  expect_fail "dropping $metric" "$reader" OBS_PROMETHEUS_FILE="$tmp/dropped.yaml"
done <<'EOF'
kube_persistentvolumeclaim_resource_requests_storage_bytes lego/backend/internal/usage/service.go
kube_node_status_allocatable deploy/gitops/base/values/grafana.values.yaml
bex_caph_hcloudmachine_server_create_succeeded HetznerServerCreateRefused) is kept by no scrape job
EOF

sed '/^ *metricAllowlist:$/d; /^ *- ^[a-z0-9_]*\$$/d' "$prom" >"$tmp/unlisted.yaml"
expect_fail "removing the allowlist" "sets no kube-state-metrics.metricAllowlist" OBS_PROMETHEUS_FILE="$tmp/unlisted.yaml"

[ "$fail" = 0 ] && echo "PASS: obs-scrape-keep-check tests"
exit "$fail"
