#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/log-streams-alert-follows-the-limit.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Loki reports the streams it holds and never the most it takes, so the alert
# repeats the number.
echo "==> LogDeliveryLokiStreamsNearLimit fires at 60% of Loki's stream limit"
limit="$(yq 'select(.kind == "Application" and .metadata.name == "loki") | .spec.source.helm.values | from_yaml | .loki.limits_config.max_global_streams_per_user' "$(gitops_render prod-apps)")"
if [[ ! "$limit" =~ ^[1-9][0-9]*$ ]]; then
  echo "FAIL: production's loki Application sets no max_global_streams_per_user (read '$limit')" >&2
  exit 1
fi
want="max(loki_ingester_memory_streams{job=\"loki\"}) > $((limit * 3 / 5))"
got="$(yq '.groups[].rules[] | select(.alert == "LogDeliveryLokiStreamsNearLimit") | .expr' deploy/gitops/base/rules/alerting_rules.yml)"
if [ "$got" != "$want" ]; then
  echo "FAIL: LogDeliveryLokiStreamsNearLimit is '$got'; 60% of the limit of $limit is '$want'" >&2
  fail=1
fi
