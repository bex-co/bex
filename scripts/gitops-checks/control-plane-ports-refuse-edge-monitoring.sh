#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/control-plane-ports-refuse-edge-monitoring.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
render="$(gitops_render prod-apps)"

# bex-system's deny-tenant-ingress admits the traefik and monitoring namespaces
# on every port (deploy/gitops/base/network-policies.yaml). Two Cilium denies
# take back the control-plane ports, each leaving out exactly the callers that
# use it: the Prometheus server on bex-api :8091, Grafana and the analytics
# probe on bex-db :5432, nobody on bex-db :8000. The whole spec is compared,
# since each change to it reopens a port or cuts a caller: a missing deny or
# an extra exception admits another pod, a "namespace NotIn bex-system" deny
# refuses the dashboard, Kratos and the gateways, default deny refuses every
# other port, and a host or remote-node deny on :8000 fails the kubelet's
# probes of bex-db.
#
# A third deny keeps the operator's webhook port (:9443) for the API servers,
# which call it from the control-plane hosts: it refuses every pod, in any
# namespace, and no host entity, or the webhooks stop answering.
#
# A fourth keeps the ssh-gateway's public ports (:2222, :8080, :8083) for
# Traefik, whose word the gateway takes for the client's address: it refuses
# every pod of another namespace. A missing port or another namespace left out
# admits a second peer, and default deny refuses the gateway's other ports.
echo "==> bex-api :8091, bex-db :5432/:8000, the operator's :9443 and the ssh-gateway's public ports refuse the pods that do not call them"

# pinned NAME WANT WHAT: the CiliumClusterwideNetworkPolicy's spec, keys sorted.
pinned() {
  local got
  got="$(yq -N -o=json -I=0 "select(.kind == \"CiliumClusterwideNetworkPolicy\" and .metadata.name == \"$1\") | .spec | sort_keys(..)" "$render")"
  if [ "$got" != "$2" ]; then
    echo "FAIL: CiliumClusterwideNetworkPolicy $1 must deny $3, and default-deny nothing" >&2
    echo "  want: $2" >&2
    echo "  got:  ${got:-no such policy}" >&2
    fail=1
  fi
}

pinned bex-api-internal-ingress \
  '{"enableDefaultDeny":{"ingress":false},"endpointSelector":{"matchLabels":{"k8s:app.kubernetes.io/name":"bex-api","k8s:io.kubernetes.pod.namespace":"bex-system"}},"ingressDeny":[{"fromEndpoints":[{"matchLabels":{"k8s:io.kubernetes.pod.namespace":"traefik"}},{"matchExpressions":[{"key":"k8s:io.kubernetes.pod.namespace","operator":"In","values":["monitoring"]},{"key":"k8s:app.kubernetes.io/name","operator":"NotIn","values":["prometheus"]}]},{"matchExpressions":[{"key":"k8s:io.kubernetes.pod.namespace","operator":"In","values":["monitoring"]},{"key":"k8s:app.kubernetes.io/component","operator":"NotIn","values":["server"]}]}],"toPorts":[{"ports":[{"port":"8091","protocol":"TCP"}]}]}]}' \
  "bex-api :8091 to traefik and to every monitoring pod but the Prometheus server"
pinned bex-db-ingress \
  '{"enableDefaultDeny":{"ingress":false},"endpointSelector":{"matchLabels":{"k8s:cnpg.io/cluster":"bex-db","k8s:io.kubernetes.pod.namespace":"bex-system"}},"ingressDeny":[{"fromEndpoints":[{"matchLabels":{"k8s:io.kubernetes.pod.namespace":"traefik"}},{"matchExpressions":[{"key":"k8s:io.kubernetes.pod.namespace","operator":"In","values":["monitoring"]},{"key":"k8s:app.kubernetes.io/name","operator":"NotIn","values":["grafana","analytics-datasource-probe"]}]}],"toPorts":[{"ports":[{"port":"5432","protocol":"TCP"}]}]},{"fromEndpoints":[{"matchLabels":{"k8s:io.kubernetes.pod.namespace":"traefik"}},{"matchLabels":{"k8s:io.kubernetes.pod.namespace":"monitoring"}}],"toPorts":[{"ports":[{"port":"8000","protocol":"TCP"}]}]}]}' \
  "bex-db :5432 to traefik and to every monitoring pod but Grafana and the analytics probe, and :8000 to both namespaces"
pinned operator-webhook-ingress \
  '{"enableDefaultDeny":{"ingress":false},"endpointSelector":{"matchLabels":{"k8s:control-plane":"controller-manager","k8s:io.kubernetes.pod.namespace":"bex-system"}},"ingressDeny":[{"fromEndpoints":[{"matchExpressions":[{"key":"k8s:io.kubernetes.pod.namespace","operator":"Exists"}]}],"toPorts":[{"ports":[{"port":"9443","protocol":"TCP"}]}]}]}' \
  "the operator's :9443 to every pod and to no host"
pinned ssh-gateway-edge-ingress \
  '{"enableDefaultDeny":{"ingress":false},"endpointSelector":{"matchLabels":{"k8s:app.kubernetes.io/name":"bex-ssh-gateway","k8s:io.kubernetes.pod.namespace":"bex-system"}},"ingressDeny":[{"fromEndpoints":[{"matchExpressions":[{"key":"k8s:io.kubernetes.pod.namespace","operator":"Exists"},{"key":"k8s:io.kubernetes.pod.namespace","operator":"NotIn","values":["traefik"]}]}],"toPorts":[{"ports":[{"port":"2222","protocol":"TCP"},{"port":"8080","protocol":"TCP"},{"port":"8083","protocol":"TCP"}]}]}]}' \
  "the ssh-gateway's :2222, :8080 and :8083 to every pod outside traefik and to no host"

# The probe's Job pods carry no other stable label, so without this one the
# :5432 deny refuses it and AnalyticsDatasourceProbeStale fires.
probe="$(yq ea -r '[select(.kind == "CronJob" and .metadata.name == "analytics-datasource-probe" and .metadata.namespace == "monitoring")
  | .spec.jobTemplate.spec.template.metadata.labels."app.kubernetes.io/name"] | .[0] // ""' "$render")"
if [ "$probe" != analytics-datasource-probe ]; then
  echo "FAIL: the analytics-datasource-probe CronJob's pods must carry app.kubernetes.io/name: analytics-datasource-probe, the identity bex-db-ingress lets reach :5432 (got '${probe}')" >&2
  fail=1
fi
