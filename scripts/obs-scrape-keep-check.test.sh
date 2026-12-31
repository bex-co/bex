#!/usr/bin/env bash
# Regression tests for scripts/obs-scrape-keep-check.sh (w6/122): the current
# tree passes; dropping a family an alert reads from its job's keep-list fails
# and names the series (the w6/m334 bex_usage_* miss). The same holds for a
# kube-state-metrics metric that is not on its allowlist, and for a Traefik or
# cAdvisor metric that its scrape job drops.
#
# Nearly every case is a run of the check, so they run in four groups at once:
# ship-gates.sh waits for this before a push (gate 31).
set -euo pipefail
cd "$(dirname "$0")/.."

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
prom=deploy/gitops/base/prometheus.yaml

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

drop_kept() { # text of a keep rule, what replaces it, text the failure must contain
  KEPT="$1" LEFT="$2" python3 -c 'import os, sys
text = sys.stdin.read()
assert text.count(os.environ["KEPT"]) == 1, "update this test with the keep rule: " + os.environ["KEPT"]
print(text.replace(os.environ["KEPT"], os.environ["LEFT"]), end="")' <"$prom" >"$tmp/dropped.yaml"
  expect_fail "dropping $1" "$3" OBS_PROMETHEUS_FILE="$tmp/dropped.yaml"
}

alert_rules() {
  if ! bash scripts/obs-scrape-keep-check.sh >"$tmp/pass.out" 2>&1; then
    echo "FAIL: the current tree should pass:" >&2
    tail -5 "$tmp/pass.out" >&2
    fail=1
  fi

  sed '/regex: bex_(/s/|usage//' deploy/gitops/base/prometheus.yaml >"$tmp/prometheus.yaml"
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
  yq '.groups[0].rules += [{"alert": "QuotaFull", "expr": "kube_resourcequota{type=\"used\"} > 9"}]' \
    deploy/gitops/base/rules/alerting_rules.yml >"$tmp/rules.yml"
  expect_fail "a rule naming an unlisted metric" \
    "kube_resourcequota (named in $tmp/rules.yml) is not stored: add ^kube_resourcequota\$ to" OBS_RULES_FILE="$tmp/rules.yml"

  sed 's/^\( *- \)^kube_pod_info\$$/&\n\1^kube_resourcequota$/' "$prom" >"$tmp/listed.yaml"
  if ! OBS_RULES_FILE="$tmp/rules.yml" OBS_PROMETHEUS_FILE="$tmp/listed.yaml" \
    bash scripts/obs-scrape-keep-check.sh >"$tmp/out" 2>&1; then
    echo "FAIL: the same rule should pass once the metric is listed:" >&2
    tail -3 "$tmp/out" >&2
    fail=1
  fi
}

exporter_allowlist() {
  # The query's first name follows a JSON line break.
  printf '%s\n' '"expr": "sum(\nkube_limitrange)"' >"$tmp/dashboard.yaml"
  expect_fail "a dashboard naming an unlisted metric" \
    "kube_limitrange (named in $tmp/dashboard.yaml) is not stored" OBS_READER_FILE="$tmp/dashboard.yaml"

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
}

scrape_jobs() {
  # Traefik and cAdvisor (w27/009): the scrape job drops the names nothing reads.
  printf '%s\n' '"expr": "sum(\nrate(traefik_entrypoint_requests_total[5m]))"' >"$tmp/dashboard.yaml"
  expect_fail "a dashboard naming a Traefik metric the scrape drops" \
    "traefik_entrypoint_requests_total (named in $tmp/dashboard.yaml) is not stored: add traefik_entrypoint_requests_total to the traefik job's" \
    OBS_READER_FILE="$tmp/dashboard.yaml"
  yq '.groups[0].rules += [{"alert": "OOMKilled", "expr": "increase(container_oom_events_total[5m]) > 0"}]' \
    deploy/gitops/base/rules/alerting_rules.yml >"$tmp/rules.yml"
  expect_fail "a rule naming a cAdvisor metric the scrape drops" \
    "container_oom_events_total (named in $tmp/rules.yml) is not stored: add container_oom_events_total to the kubernetes-cadvisor job's" \
    OBS_RULES_FILE="$tmp/rules.yml"
  printf '%s\n' 'fmt.Sprintf("container_memory_%s", kind)' >"$tmp/query.go"
  expect_fail "a cAdvisor name built from parts" \
    "container_memory_ (named in $tmp/query.go) is part of a metric name" OBS_READER_FILE="$tmp/query.go"
  # Every Go process exports this name, so only the job the query selects tells.
  printf '%s\n' '"expr": "go_goroutines{pod=\"a\", job=\"traefik\"}"' >"$tmp/dashboard.yaml"
  expect_fail "a query that selects the job and a name it drops" \
    "go_goroutines (named in $tmp/dashboard.yaml) is not stored" OBS_READER_FILE="$tmp/dashboard.yaml"
}

keep_rules() {
  # Dropping a kept name names the reader it would blind, in the default scan.
  drop_kept '|traefik_open_connections|process_start_time_seconds' '|traefik_open_connections' \
    "process_start_time_seconds (named in lego/backend/internal/egressquery/query.go) is not stored"
  drop_kept '|requests_total|responses_bytes_total)|traefik_service' '|requests_total)|traefik_service' \
    "traefik_router_responses_bytes_total (named in lego/backend/internal/egressquery/query.go"
  drop_kept '(working_set_bytes|rss|cache)' '(working_set_bytes|rss)' \
    "container_memory_cache (named in lego/backend/internal/metrics/source.go) is not stored"
  drop_kept 'sandbox_pod_(cpu_usage_seconds_total|memory_working_set_bytes)' 'sandbox_pod_memory_working_set_bytes' \
    "sandbox_pod_cpu_usage_seconds_total (named in lego/backend/internal/sandbox/cpu_meter.go"

  # A job without its keep rule would store every name again.
  yq '.spec.source.helm.values |= sub("regex: container_cpu_[^\n]*\n *action: keep", "regex: .*")' "$prom" >"$tmp/unkept.yaml"
  expect_fail "removing the cAdvisor keep rule" \
    "has no __name__ keep rule on the kubernetes-cadvisor job" OBS_PROMETHEUS_FILE="$tmp/unkept.yaml"
}

groups=(alert_rules exporter_allowlist scrape_jobs keep_rules)
pids=()
for group in "${groups[@]}"; do
  mkdir "$tmp/$group"
  (
    tmp="$tmp/$group" fail=0
    "$group"
    exit "$fail"
  ) >"$tmp/$group.log" 2>&1 &
  pids+=("$!")
done
failed=0
for i in "${!groups[@]}"; do
  wait "${pids[$i]}" || { # a group that stops partway says why on its last line
    failed=1
    cat "$tmp/${groups[$i]}.log" >&2
  }
done
[ "$failed" = 0 ] && echo "PASS: obs-scrape-keep-check tests"
exit "$failed"
