#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/edge-cache-tier-boundary.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
render="$(gitops_render prod-apps)"

# The whole spec is compared, since each change to it is an outage or a leak:
# default deny, a wider source or another denied entity cuts kubelet probes,
# Traefik, the replicas from each other, DNS or the app, and a narrower source
# or selector lets a sibling pod in. That the operator's labels fall on the
# right side of it is TestTheTierBoundaryPolicyKnowsTheTiersPods's to prove
# (lego/operator/internal/controller).
echo "==> an edge-cache tier refuses workspace pods other than tier pods and opens nothing to the internet (ADR004, ADR022)"
want='{"egressDeny":[{"toEntities":["world"]}],"enableDefaultDeny":{"egress":false,"ingress":false},"endpointSelector":{"matchLabels":{"app.bex.co/component":"edge-cache"}},"ingressDeny":[{"fromEndpoints":[{"matchExpressions":[{"key":"app.bex.co/workspace","operator":"Exists"},{"key":"app.bex.co/component","operator":"NotIn","values":["edge-cache"]}]}]}]}'
got="$(yq -N -o=json -I=0 'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "edge-cache-tier-boundary") | .spec | sort_keys(..)' "$render")"
if [ "$got" != "$want" ]; then
  echo "FAIL: CiliumClusterwideNetworkPolicy edge-cache-tier-boundary must deny edge-cache pods ingress from every other workspace-labeled pod and egress to world, and default-deny nothing" >&2
  echo "  want: $want" >&2
  echo "  got:  ${got:-no such policy}" >&2
  fail=1
fi
