#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/openbao-admits-its-callers.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
apps="$(gitops_render prod-apps)"
operator="$(gitops_render bex-operator-prod)"
sources="$(gitops_render argo-sources)"

# The secrets namespace admits its own pods on every port and, on OpenBao's
# :8200, the Prometheus server and the bex-system workloads that read a secret
# (deny-tenant-ingress and allow-monitoring-openbao-metrics in
# deploy/gitops/base/network-policies.yaml). Two comparisons hold it: the
# namespace's policies are exactly the ones below, so no rule reaches further;
# and the workloads they admit from bex-system are exactly those, anywhere,
# whose manifest names a host in secrets, so a renamed label or a new caller
# fails here and not on production, where it would cut environment variables,
# S3 keys or log streams.
echo "==> OpenBao admits its own namespace, the Prometheus server and exactly the workloads that use it"

own='{"from":[{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"secrets"}}}]}'
port='"ports":[{"port":8200,"protocol":"TCP"}]'
# peer NAMESPACE LABELS: a rule's peer, the pods in NAMESPACE that carry LABELS.
peer() { printf '{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"%s"}},"podSelector":{"matchLabels":{%s}}}' "$1" "$2"; }
api="$(peer bex-system '"app.kubernetes.io/name":"bex-api"')"
forwarder="$(peer bex-system '"app.bex.co/component":"log-forwarder"')"
s3="$(peer bex-system '"app.bex.co/component":"s3gw"')"
prometheus="$(peer monitoring '"app.kubernetes.io/component":"server","app.kubernetes.io/name":"prometheus"')"
want="NetworkPolicy allow-monitoring-openbao-metrics {\"ingress\":[{\"from\":[$prometheus],$port}],\"podSelector\":{\"matchLabels\":{\"app.kubernetes.io/name\":\"openbao\",\"component\":\"server\"}},\"policyTypes\":[\"Ingress\"]}
NetworkPolicy deny-tenant-ingress {\"ingress\":[{\"from\":[$api,$forwarder,$s3],$port},$own],\"podSelector\":{},\"policyTypes\":[\"Ingress\"]}"

yq -o=json -I=0 'sort_keys(..)' "$apps" "$operator" "$sources" | jq -rs '
  [ .[] | select(.metadata.namespace == "secrets" and (.kind | IN("NetworkPolicy", "CiliumNetworkPolicy"))) ] as $policies
  | [ $policies[].spec.ingress[]?.from[]? | select(.namespaceSelector.matchLabels["kubernetes.io/metadata.name"] == "bex-system")
      | .podSelector.matchLabels // {} ] as $peers
  | ($policies[] | "policy: \(.kind) \(.metadata.name) \(.spec // .specs | tojson)"),
    (.[] | (.spec.jobTemplate.spec.template? // .spec.template?) as $pod | select($pod.spec.containers? and .metadata.namespace != "secrets")
      | "\(.metadata.namespace)/\(.metadata.name)" as $name | ($pod.metadata.labels // {}) as $labels
      | (select(.metadata.namespace == "bex-system" and any($peers[]; . as $peer | $labels + $peer == $labels)) | "admitted: \($name)"),
        (select(any($pod.spec | .. | strings; test("[a-z0-9-][.]secrets([.]svc|[:/]|$)"))) | "caller: \($name)"))
' | sort -u >"$check_tmp/lines"

lines() { sed -n "s/^$1: //p" "$check_tmp/lines"; }
same "$want" "$(lines policy)" "the network policies in secrets are not the two this check names"
same "$(lines caller)" "$(lines admitted)" \
  "the bex-system workloads OpenBao admits are not the ones whose manifests name a host in secrets; change deny-tenant-ingress in secrets and this check with the manifest"
