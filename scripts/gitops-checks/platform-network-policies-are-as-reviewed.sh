#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/platform-network-policies-are-as-reviewed.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# These policies decide who reaches a platform workload, or what one reaches.
# Each is compared whole with the spec reviewed here, as production renders it:
# one more peer, port, entity or rule changes what it admits. A change to one of
# them changes its text below too.
echo "==> platform network policies are as reviewed"
policies="$check_tmp/policies.json"
production_objects '.*NetworkPolicy' >"$policies"

# reviewed KIND NAMESPACE NAME: the policy's spec is the JSON on stdin. A
# CiliumClusterwideNetworkPolicy's NAMESPACE is "-".
reviewed() {
  local want got
  want="$(jq -S .)"
  got="$(jq -S --arg kind "$1" --arg namespace "$2" --arg name "$3" \
    'select(.kind == $kind and (.metadata.namespace // "-") == $namespace and .metadata.name == $name) | .spec' "$policies")"
  same "$want" "$got" "$1 $2/$3 must have exactly the spec this check lists"
}

# Traefik reaches 2222 (native SSH) and 8080 (Browser Web Shell); monitoring
# scrapes 9090; sandbox-regime namespaces reach only ADR047/ADR062's source-Pod-
# bound Git/model credential listeners on 8082/8084, the full-tier egress proxy
# on 8085 (w10/m19), and the sandbox credential broker on 8086 (w2/m535) and
# its transparent entry on 8087, which Cilium's Envoy reaches with a group
# sandbox's own identity (w4/m1208).
reviewed NetworkPolicy bex-system bex-ssh-gateway-ingress <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-ssh-gateway"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "traefik"}}}],
   "ports": [{"port": 2222, "protocol": "TCP"}, {"port": 8080, "protocol": "TCP"}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "monitoring"}}}],
   "ports": [{"port": 9090, "protocol": "TCP"}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"app.bex.co/regime": "sandbox"}}}],
   "ports": [{"port": 8082, "protocol": "TCP"}, {"port": 8084, "protocol": "TCP"}, {"port": 8085, "protocol": "TCP"},
             {"port": 8086, "protocol": "TCP"}, {"port": 8087, "protocol": "TCP"}]}]}
SPEC

# Two listeners answer one caller each, by namespace, ServiceAccount and
# workload name: the SSH gateway's exec listener (8081) answers bex-api, and
# bex-api's resolve verb (8095) answers the sandbox-ports edge (w22/m937).
# bex-system's shared ingress policy admits more peers than that, so the denies
# name every other identity, the nodes and the world.
reviewed CiliumClusterwideNetworkPolicy - sandbox-exec-gateway-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {
   "k8s:io.kubernetes.pod.namespace": "bex-system",
   "k8s:io.cilium.k8s.policy.serviceaccount": "bex-ssh-gateway",
   "k8s:app.kubernetes.io/name": "bex-ssh-gateway"}},
 "ingressDeny": [
  {"fromEndpoints": [{"matchExpressions": [{"key": "k8s:io.kubernetes.pod.namespace", "operator": "NotIn", "values": ["bex-system"]}]}],
   "toPorts": [{"ports": [{"port": "8081", "protocol": "TCP"}]}]},
  {"fromEndpoints": [{"matchExpressions": [{"key": "k8s:io.cilium.k8s.policy.serviceaccount", "operator": "NotIn", "values": ["bex-api"]}]}],
   "toPorts": [{"ports": [{"port": "8081", "protocol": "TCP"}]}]},
  {"fromEndpoints": [{"matchExpressions": [{"key": "k8s:app.kubernetes.io/name", "operator": "NotIn", "values": ["bex-api"]}]}],
   "toPorts": [{"ports": [{"port": "8081", "protocol": "TCP"}]}]},
  {"fromEntities": ["world", "host", "remote-node"],
   "toPorts": [{"ports": [{"port": "8081", "protocol": "TCP"}]}]}],
 "ingress": [
  {"fromEndpoints": [{"matchLabels": {
     "k8s:io.kubernetes.pod.namespace": "bex-system",
     "k8s:io.cilium.k8s.policy.serviceaccount": "bex-api",
     "k8s:app.kubernetes.io/name": "bex-api"}}],
   "toPorts": [{"ports": [{"port": "8081", "protocol": "TCP"}]}]}]}
SPEC
reviewed CiliumClusterwideNetworkPolicy - sandbox-ports-resolver-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {
   "k8s:io.kubernetes.pod.namespace": "bex-system",
   "k8s:io.cilium.k8s.policy.serviceaccount": "bex-api",
   "k8s:app.kubernetes.io/name": "bex-api"}},
 "ingressDeny": [
  {"fromEndpoints": [{"matchExpressions": [{"key": "k8s:io.kubernetes.pod.namespace", "operator": "NotIn", "values": ["bex-system"]}]}],
   "toPorts": [{"ports": [{"port": "8095", "protocol": "TCP"}]}]},
  {"fromEndpoints": [{"matchExpressions": [{"key": "k8s:io.cilium.k8s.policy.serviceaccount", "operator": "NotIn", "values": ["bex-sandbox-ports"]}]}],
   "toPorts": [{"ports": [{"port": "8095", "protocol": "TCP"}]}]},
  {"fromEndpoints": [{"matchExpressions": [{"key": "k8s:app.kubernetes.io/name", "operator": "NotIn", "values": ["bex-sandbox-ports"]}]}],
   "toPorts": [{"ports": [{"port": "8095", "protocol": "TCP"}]}]},
  {"fromEntities": ["world", "host", "remote-node"],
   "toPorts": [{"ports": [{"port": "8095", "protocol": "TCP"}]}]}],
 "ingress": [
  {"fromEndpoints": [{"matchLabels": {
     "k8s:io.kubernetes.pod.namespace": "bex-system",
     "k8s:io.cilium.k8s.policy.serviceaccount": "bex-sandbox-ports",
     "k8s:app.kubernetes.io/name": "bex-sandbox-ports"}}],
   "toPorts": [{"ports": [{"port": "8095", "protocol": "TCP"}]}]}]}
SPEC

# The shared-filesystems store: NFS only from the nodes, the agent only from
# bex-api and Prometheus.
reviewed CiliumNetworkPolicy bex-sfs sfs-store-nfs-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/component": "sfs-store"}},
 "ingress": [
  {"fromEntities": ["host", "remote-node"], "toPorts": [{"ports": [{"port": "2049", "protocol": "TCP"}]}]}]}
SPEC
reviewed NetworkPolicy bex-sfs sfs-store-ingress <<'SPEC'
{"podSelector": {"matchLabels": {"app.bex.co/component": "sfs-store"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}}}],
   "ports": [{"port": 8080, "protocol": "TCP"}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "monitoring"}}}],
   "ports": [{"port": 9100, "protocol": "TCP"}]}]}
SPEC

# The OpenSandbox controller talks to the API server and to nothing else, DNS
# included.
reviewed CiliumClusterwideNetworkPolicy - opensandbox-controller-egress <<'SPEC'
{"endpointSelector": {"matchLabels": {
   "k8s:io.kubernetes.pod.namespace": "opensandbox-system",
   "k8s:io.cilium.k8s.policy.serviceaccount": "opensandbox-controller-manager",
   "k8s:app.kubernetes.io/name": "opensandbox"}},
 "egress": [
  {"toEntities": ["kube-apiserver"],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}, {"port": "6443", "protocol": "TCP"}]}]}]}
SPEC

# The log forwarder sends to addresses customers choose: DNS, its four sources,
# the API server and the public internet without the private ranges (ADR129 D3).
reviewed CiliumNetworkPolicy bex-system log-forwarder-egress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/component": "log-forwarder"}},
 "enableDefaultDeny": {"egress": true},
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}]}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "monitoring", "k8s:app.kubernetes.io/name": "loki"}}],
   "toPorts": [{"ports": [{"port": "3100", "protocol": "TCP"}]}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "monitoring", "k8s:app.kubernetes.io/name": "prometheus",
                                    "k8s:app.kubernetes.io/component": "server"}}],
   "toPorts": [{"ports": [{"port": "9090", "protocol": "TCP"}]}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "secrets", "k8s:app.kubernetes.io/name": "openbao"}}],
   "toPorts": [{"ports": [{"port": "8200", "protocol": "TCP"}]}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system", "k8s:cnpg.io/cluster": "bex-db"}}],
   "toPorts": [{"ports": [{"port": "5432", "protocol": "TCP"}]}]},
  {"toEntities": ["kube-apiserver"],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}, {"port": "6443", "protocol": "TCP"}]}]},
  {"toCIDRSet": [
    {"cidr": "0.0.0.0/0", "except": ["0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
                                     "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/3"]},
    {"cidr": "::/0", "except": ["::1/128", "fc00::/7", "fe80::/10", "ff00::/8"]}],
   "toPorts": [{"ports": [{"port": "1", "endPort": 65535, "protocol": "TCP"}]}]}]}
SPEC

# The image-pull proxy answers the nodes, the operator and bex-api, and reaches
# DNS and public registries on 443 (ADR125 D12).
reviewed CiliumNetworkPolicy bex-system image-pull-proxy-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/component": "image-pull-proxy"}},
 "ingress": [
  {"fromEntities": ["host", "remote-node"], "toPorts": [{"ports": [{"port": "3128", "protocol": "TCP"}]}]},
  {"fromEndpoints": [
    {"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system", "k8s:control-plane": "controller-manager",
                     "k8s:io.cilium.k8s.policy.serviceaccount": "bex-controller-manager"}},
    {"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system", "k8s:app.kubernetes.io/name": "bex-api",
                     "k8s:io.cilium.k8s.policy.serviceaccount": "bex-api"}}],
   "toPorts": [{"ports": [{"port": "3128", "protocol": "TCP"}]}]}]}
SPEC
reviewed CiliumNetworkPolicy bex-system image-pull-proxy-egress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/component": "image-pull-proxy"}},
 "enableDefaultDeny": {"egress": true},
 "egressDeny": [
  {"toEntities": ["host", "remote-node", "kube-apiserver"]},
  {"toCIDR": ["169.254.0.0/16", "fe80::/10"]},
  {"toCIDR": ["10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}]}]}],
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}]}]},
  {"toCIDRSet": [
    {"cidr": "0.0.0.0/0", "except": ["0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
                                     "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4"]}],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}]}]}]}
SPEC

# A build Pod reaches DNS, the registry, and public Git, HTTP and HTTPS.
reviewed NetworkPolicy bex-build allow-required-egress <<'SPEC'
{"podSelector": {},
 "policyTypes": ["Egress"],
 "egress": [
  {"to": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "kube-system"}},
           "podSelector": {"matchLabels": {"k8s-app": "kube-dns"}}}],
   "ports": [{"port": 53, "protocol": "UDP"}, {"port": 53, "protocol": "TCP"}]},
  {"to": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-registry"}}}],
   "ports": [{"port": 5000, "protocol": "TCP"}]},
  {"to": [{"ipBlock": {"cidr": "0.0.0.0/0",
                       "except": ["10.0.0.0/8", "100.64.0.0/10", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16"]}}],
   "ports": [{"port": 22, "protocol": "TCP"}, {"port": 80, "protocol": "TCP"}, {"port": 443, "protocol": "TCP"}]}]}
SPEC

# bex-db's instance manager sits behind bex-system's default-deny ingress.
# Without this peer the CNPG operator cannot read its status, create a standby
# or switch over, even when the Cluster manifest itself is HA-shaped.
reviewed NetworkPolicy bex-system allow-cnpg-bex-db-management <<'SPEC'
{"podSelector": {"matchLabels": {"cnpg.io/cluster": "bex-db"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "cnpg-system"}}}],
   "ports": [{"port": 8000, "protocol": "TCP"}]}]}
SPEC
