#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/workspace-pods-reach-no-node-or-metadata.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The cluster-wide policy is the only node deny a workspace's own namespace has:
# the copies platform-network-policies-are-as-reviewed.sh holds select pods in
# `default`. Its whole spec is compared, so nothing narrows whom it selects or
# the ports it refuses. The isolation matrix proves it on production.
echo "==> production refuses every workspace pod but managed Postgres the nodes and the metadata address"
name=deny-tenant-node-and-metadata-egress
want='{"egressDeny":[{"toEntities":["host","kube-apiserver","remote-node"]},{"toCIDR":["169.254.0.0/16","fe80::/10"]}],"endpointSelector":{"matchExpressions":[{"key":"app.bex.co/workspace","operator":"Exists"},{"key":"cnpg.io/cluster","operator":"DoesNotExist"}]}}'
got="$(yq -o=json -I=0 "select(.kind == \"CiliumClusterwideNetworkPolicy\" and .metadata.name == \"$name\") | .spec" \
  "$(gitops_render prod-apps)" | jq -cS '(.egressDeny[]?.toEntities | arrays) |= sort')"
if [ "$got" != "$want" ]; then
  echo "FAIL: production's CiliumClusterwideNetworkPolicy $name must be as on the left (<), and is as on the right (>):" >&2
  diff <(jq . <<<"$want") <(jq . <<<"$got") >&2 || true
  fail=1
fi
