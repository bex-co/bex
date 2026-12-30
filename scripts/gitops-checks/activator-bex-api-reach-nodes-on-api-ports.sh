#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/activator-bex-api-reach-nodes-on-api-ports.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
render="$(gitops_render prod-apps)"
operator="$(gitops_render bex-operator-prod)"
kubectl kustomize deploy/gitops/overlays/local >"$check_tmp/local.yaml"

# The whole spec is compared, since each change to it is an outage or a gap:
# default deny cuts the pods' DNS and every Service, a denied 443 or 6443 cuts
# the API server (its control-plane nodes are remote-node too), and a missing
# entity, port or protocol opens a node.
echo "==> the activator and bex-api reach cluster nodes on 443 and 6443 only (ADR022)"
ports='[{"endPort":442,"port":"1","protocol":"ANY"},{"endPort":6442,"port":"444","protocol":"ANY"},{"endPort":65535,"port":"6444","protocol":"ANY"}]'
# node_egress POLICY DEPLOYMENT LABEL VALUE: production denies DEPLOYMENT's
# pods, which carry LABEL=VALUE, the nodes on every other port.
node_egress() {
  local want got label
  want="{\"egressDeny\":[{\"toEntities\":[\"host\",\"remote-node\"],\"toPorts\":[{\"ports\":$ports}]}],\"enableDefaultDeny\":{\"egress\":false},\"endpointSelector\":{\"matchLabels\":{\"$3\":\"$4\"}}}"
  got="$(yq -N -o=json -I=0 "select(.kind == \"CiliumNetworkPolicy\" and .metadata.namespace == \"bex-system\" and .metadata.name == \"$1\") | .spec | sort_keys(..)" "$render")"
  if [ "$got" != "$want" ]; then
    echo "FAIL: CiliumNetworkPolicy bex-system/$1 must deny $2 the host and remote-node entities on every port but 443 and 6443, and default-deny nothing" >&2
    echo "  want: $want" >&2
    echo "  got:  ${got:-no such policy}" >&2
    fail=1
  fi
  label="$(yq -N "select(.kind == \"Deployment\" and .metadata.namespace == \"bex-system\" and .metadata.name == \"$2\") | .spec.template.metadata.labels.\"$3\"" "$operator")"
  if [ "$label" != "$4" ]; then
    echo "FAIL: $2's pods must carry $3: $4, which $1 selects (got '$label')" >&2
    fail=1
  fi
  if grep -qF "name: $1" "$check_tmp/local.yaml"; then
    echo "FAIL: the local overlay must drop $1: its cluster has no Cilium" >&2
    fail=1
  fi
}
node_egress deny-activator-node-egress bex-activator app.bex.co/component activator
node_egress deny-bex-api-node-egress bex-api app.kubernetes.io/name bex-api
