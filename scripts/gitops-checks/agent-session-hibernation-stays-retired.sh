#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/agent-session-hibernation-stays-retired.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
render="$(gitops_render bex-operator-prod)"

echo "==> agent-session hibernation stays retired (ADR059 superseded 2026-10-25)"
retired_agent_env="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-api") |
  .spec.template.spec.containers[] | select(.name == "api") |
  .env[] | select(.name | test("^BEX_AGENT_(SNAPSHOT_|MAX_PINNED_)")) | .name
' "$render" | paste -sd, -)"
if [ -n "$retired_agent_env" ]; then
  echo "FAIL: bex-api still sets retired agent-snapshot env: $retired_agent_env" >&2
  fail=1
fi
