#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/production-raw-tcp-edge-proxies-admitted.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
render="$(gitops_render bex-operator-prod)"

echo "==> production raw-TCP edge proxies are admitted through default-deny"
for proxy in pg-sni-proxy kv-sni-proxy; do
  selected="$(yq -N "select(.kind == \"NetworkPolicy\" and .metadata.name == \"allow-production-edge-proxies\") | .spec.podSelector.matchExpressions[] | select(.key == \"app.bex.co/component\" and .operator == \"In\") | .values[] | select(. == \"$proxy\")" "$render" | tr -d '\n')"
  if [ "$selected" != "$proxy" ]; then
    echo "FAIL: production edge NetworkPolicy does not select $proxy" >&2
    fail=1
  fi
done
