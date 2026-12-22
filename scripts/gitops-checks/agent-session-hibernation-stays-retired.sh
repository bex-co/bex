# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> agent-session hibernation stays retired (ADR059 superseded 2026-10-25)"
retired_agent_env="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-api") |
  .spec.template.spec.containers[] | select(.name == "api") |
  .env[] | select(.name | test("^BEX_AGENT_(SNAPSHOT_|MAX_PINNED_)")) | .name
' "$tmp/bex-operator-prod.yaml" | paste -sd, -)"
if [ -n "$retired_agent_env" ]; then
  echo "FAIL: bex-api still sets retired agent-snapshot env: $retired_agent_env" >&2
  fail=1
fi
