#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/platform-network-policies-are-as-reviewed.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# These policies decide who reaches a platform, sandbox or build workload, or
# what one reaches, and what every tenant pod is refused.
# Each is compared whole with the spec reviewed here, as production renders it:
# one more peer, port, entity or rule changes what it admits. A change to one of
# them changes its text below too, and a new one is listed here with its spec:
# production renders no policy this check does not list.
echo "==> platform network policies are as reviewed"
policies="$check_tmp/policies.json"
production_objects '.*NetworkPolicy' >"$policies"

listed=""
# reviewed KIND NAMESPACE NAME: the policy's spec is the JSON on stdin. A
# CiliumClusterwideNetworkPolicy's NAMESPACE is "-".
reviewed() {
  local want got
  listed+="$1 $2/$3"$'\n'
  want="$(jq -S .)"
  got="$(jq -S --arg kind "$1" --arg namespace "$2" --arg name "$3" \
    'select(.kind == $kind and (.metadata.namespace // "-") == $namespace and .metadata.name == $name) | .spec' "$policies")"
  same "$want" "$got" "$1 $2/$3 must have exactly the spec this check lists"
}

# Traefik reaches 2222 (native SSH), 8080 (Browser Web Shell) and 8083 (agent
# attach), which ssh-gateway-edge-ingress refuses to every other pod; monitoring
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
   "ports": [{"port": 2222, "protocol": "TCP"}, {"port": 8080, "protocol": "TCP"}, {"port": 8083, "protocol": "TCP"}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "monitoring"}}}],
   "ports": [{"port": 9090, "protocol": "TCP"}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"app.bex.co/regime": "sandbox"}}}],
   "ports": [{"port": 8082, "protocol": "TCP"}, {"port": 8084, "protocol": "TCP"}, {"port": 8085, "protocol": "TCP"},
             {"port": 8086, "protocol": "TCP"}, {"port": 8087, "protocol": "TCP"}]}]}
SPEC

# The gateway's sandbox ports again, by identity: 8082, 8084 and 8085 answer
# every sandbox Pod, 8086 and 8087 only an allow-all or allow-list
# /v1/sandboxes Pod of a group, never an agent session (ADR122 D6). Policies add
# up, so the denies name every other identity, the nodes and the world.
reviewed CiliumClusterwideNetworkPolicy - agent-credential-gateway-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {
   "k8s:io.kubernetes.pod.namespace": "bex-system",
   "k8s:io.cilium.k8s.policy.serviceaccount": "bex-ssh-gateway",
   "k8s:app.kubernetes.io/name": "bex-ssh-gateway"}},
 "ingressDeny": [
  {"fromEndpoints": [{"matchExpressions": [{"key": "app.bex.co/regime", "operator": "NotIn", "values": ["sandbox"]}]}],
   "toPorts": [{"ports": [{"port": "8082", "protocol": "TCP"}, {"port": "8084", "protocol": "TCP"}, {"port": "8085", "protocol": "TCP"}]}]},
  {"fromEntities": ["world", "host", "remote-node"],
   "toPorts": [{"ports": [{"port": "8082", "protocol": "TCP"}, {"port": "8084", "protocol": "TCP"}, {"port": "8085", "protocol": "TCP"}]}]}],
 "ingress": [
  {"fromEndpoints": [{"matchLabels": {"app.bex.co/regime": "sandbox"}}],
   "toPorts": [{"ports": [{"port": "8082", "protocol": "TCP"}, {"port": "8084", "protocol": "TCP"}, {"port": "8085", "protocol": "TCP"}]}]}]}
SPEC
reviewed CiliumClusterwideNetworkPolicy - sandbox-credential-broker-gateway-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {
   "k8s:io.kubernetes.pod.namespace": "bex-system",
   "k8s:io.cilium.k8s.policy.serviceaccount": "bex-ssh-gateway",
   "k8s:app.kubernetes.io/name": "bex-ssh-gateway"}},
 "ingressDeny": [
  {"fromEndpoints": [{"matchExpressions": [{"key": "app.bex.co/regime", "operator": "NotIn", "values": ["sandbox"]}]}],
   "toPorts": [{"ports": [{"port": "8086", "protocol": "TCP"}, {"port": "8087", "protocol": "TCP"}]}]},
  {"fromEndpoints": [{"matchExpressions": [{"key": "bex.co/egress", "operator": "NotIn", "values": ["allow-all", "allow-list"]}]}],
   "toPorts": [{"ports": [{"port": "8086", "protocol": "TCP"}, {"port": "8087", "protocol": "TCP"}]}]},
  {"fromEndpoints": [{"matchExpressions": [{"key": "bex.co/agent-session", "operator": "Exists"}]}],
   "toPorts": [{"ports": [{"port": "8086", "protocol": "TCP"}, {"port": "8087", "protocol": "TCP"}]}]},
  {"fromEndpoints": [{"matchExpressions": [{"key": "bex.co/sandbox-group", "operator": "DoesNotExist"}]}],
   "toPorts": [{"ports": [{"port": "8086", "protocol": "TCP"}, {"port": "8087", "protocol": "TCP"}]}]},
  {"fromEntities": ["world", "host", "remote-node"],
   "toPorts": [{"ports": [{"port": "8086", "protocol": "TCP"}, {"port": "8087", "protocol": "TCP"}]}]}],
 "ingress": [
  {"fromEndpoints": [{"matchLabels": {"app.bex.co/regime": "sandbox"},
                      "matchExpressions": [{"key": "bex.co/egress", "operator": "In", "values": ["allow-all", "allow-list"]},
                                           {"key": "bex.co/agent-session", "operator": "DoesNotExist"},
                                           {"key": "bex.co/sandbox-group", "operator": "Exists"}]}],
   "toPorts": [{"ports": [{"port": "8086", "protocol": "TCP"}, {"port": "8087", "protocol": "TCP"}]}]}]}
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

# A platform namespace admits its own pods and the platform namespaces listed
# here, never `default` or a workspace's (w6/m6, ADR022 § platform-side).
# openbao-admits-its-callers.sh holds secrets, edge-admits-its-callers.sh
# traefik. Policies add up, so bex-system's leaves out the two pods with a
# tighter policy of their own: the listener reader, which answers the operator
# alone, and the image-pull proxy, below.
reviewed NetworkPolicy bex-system deny-tenant-ingress <<'SPEC'
{"podSelector": {"matchExpressions": [{"key": "app.bex.co/component", "operator": "NotIn", "values": ["listener-reader", "image-pull-proxy"]}]},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}}}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "traefik"}}}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "monitoring"}}}]}]}
SPEC
reviewed NetworkPolicy bex-system bex-listener-reader <<'SPEC'
{"podSelector": {"matchLabels": {"app.bex.co/component": "listener-reader"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"podSelector": {"matchLabels": {"control-plane": "controller-manager"}}}],
   "ports": [{"port": 9097, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy bex-registry deny-tenant-ingress <<'SPEC'
{"podSelector": {},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}}}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "kpack"}}}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-build"}}}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-build-kpack"}}}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "opensandbox-snapshot"}}}]}]}
SPEC

# monitoring admits only itself to every pod, because Prometheus's remote-write
# receiver keeps whatever reaches it (w22/m1206), and from bex-system the
# callers of Loki and of the Prometheus server, each on its port.
# monitoring-admits-its-callers.sh compares them with the workloads that call.
reviewed NetworkPolicy monitoring deny-tenant-ingress <<'SPEC'
{"podSelector": {},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "monitoring"}}}]}]}
SPEC
reviewed NetworkPolicy monitoring allow-bex-system-loki <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "loki"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}}},
            {"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"app.bex.co/component": "log-forwarder"}}}],
   "ports": [{"port": 3100, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy monitoring allow-bex-system-prometheus <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "prometheus", "app.kubernetes.io/component": "server"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}}},
            {"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"app.bex.co/component": "log-forwarder"}}},
            {"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"control-plane": "controller-manager"}}}],
   "ports": [{"port": 9090, "protocol": "TCP"}]}]}
SPEC

# Public front doors inside default-deny namespaces: the raw-TCP datastore
# proxies, which route by SNI and hold each resource's IP allowlist, and Dex's
# web port behind Traefik, not its telemetry port (ADR012 §10).
reviewed NetworkPolicy bex-system allow-production-edge-proxies <<'SPEC'
{"podSelector": {"matchExpressions": [{"key": "app.bex.co/component", "operator": "In", "values": ["pg-sni-proxy", "kv-sni-proxy"]}]},
 "policyTypes": ["Ingress"],
 "ingress": [{"ports": [{"port": 5432, "protocol": "TCP"}, {"port": 6379, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy auth allow-dex-public-edge <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "dex"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "traefik"}}}],
   "ports": [{"port": 5556, "protocol": "TCP"}]}]}
SPEC

# Every sandbox Pod: no node, API server, metadata address or private HTTPS
# address, whatever another policy allows, and nothing else unless one does.
reviewed CiliumClusterwideNetworkPolicy - sandbox-egress-default-deny <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/regime": "sandbox"}},
 "enableDefaultDeny": {"egress": true},
 "egressDeny": [
  {"toEntities": ["host", "remote-node", "kube-apiserver"]},
  {"toCIDR": ["169.254.0.0/16", "fe80::/10"]},
  {"toCIDR": ["10.0.0.0/8", "100.64.0.0/10", "172.16.0.0/12", "192.168.0.0/16", "fc00::/7"],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}]}]}]}
SPEC

# A sandbox that is neither an agent session nor stamped with a Render egress
# policy reaches these hosts by DNS name, address and SNI, and the gateway's
# Git credential listener.
legacy_names='{"matchName": "api.github.com"}, {"matchName": "github.com"}, {"matchName": "objects.githubusercontent.com"},
  {"matchName": "raw.githubusercontent.com"}, {"matchName": "registry.npmjs.org"}, {"matchName": "pypi.org"},
  {"matchName": "files.pythonhosted.org"}, {"matchName": "api.anthropic.com"}, {"matchName": "api.openai.com"}'
reviewed CiliumClusterwideNetworkPolicy - sandbox-egress-legacy-allowlist <<SPEC
{"endpointSelector": {"matchLabels": {"app.bex.co/regime": "sandbox"},
                      "matchExpressions": [{"key": "bex.co/agent-session", "operator": "DoesNotExist"},
                                           {"key": "bex.co/egress", "operator": "DoesNotExist"}]},
 "enableDefaultDeny": {"egress": true},
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}],
                "rules": {"dns": [$legacy_names, {"matchName": "bex-ssh-gateway.bex-system.svc.cluster.local"}]}}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system",
                                    "k8s:io.cilium.k8s.policy.serviceaccount": "bex-ssh-gateway",
                                    "k8s:app.kubernetes.io/name": "bex-ssh-gateway"}}],
   "toPorts": [{"ports": [{"port": "8082", "protocol": "TCP"}]}]},
  {"toFQDNs": [$legacy_names],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}],
                "serverNames": ["api.github.com", "github.com", "objects.githubusercontent.com", "raw.githubusercontent.com",
                                "registry.npmjs.org", "pypi.org", "files.pythonhosted.org", "api.anthropic.com", "api.openai.com"]}]}]}
SPEC

# Render's allow-all sandbox posture (w32/m283): any public destination, but
# only for Pods bex stamped allow-all, never agent sessions, and by CIDR, since
# an entity would take in the nodes or the cluster. The redirect hands a group
# sandbox's TCP 443 to those same addresses over to the credential broker's
# listener, which reads nothing first (w4/m1208, w8-routine/m987, ADR122 D6
# item 8). A Pod bex-api stamped bex.co/sandbox-https: direct, started while
# its group had no credential, is left out (w8-routine/m989); NotIn keeps an
# unstamped Pod in.
public_addresses='[
    {"cidr": "0.0.0.0/0", "except": ["0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
                                     "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/4", "240.0.0.0/4"]},
    {"cidr": "::/0", "except": ["::1/128", "fc00::/7", "fe80::/10", "ff00::/8"]}]'
reviewed CiliumClusterwideNetworkPolicy - sandbox-egress-allow-all <<SPEC
{"endpointSelector": {"matchLabels": {"app.bex.co/regime": "sandbox", "bex.co/egress": "allow-all"},
                      "matchExpressions": [{"key": "bex.co/agent-session", "operator": "DoesNotExist"}]},
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}], "rules": {"dns": [{"matchPattern": "*"}]}}]},
  {"toCIDRSet": $public_addresses}]}
SPEC
reviewed CiliumClusterwideNetworkPolicy - sandbox-credential-broker-redirect <<SPEC
{"endpointSelector": {"matchLabels": {"app.bex.co/regime": "sandbox", "bex.co/egress": "allow-all"},
                      "matchExpressions": [{"key": "bex.co/agent-session", "operator": "DoesNotExist"},
                                           {"key": "bex.co/sandbox-group", "operator": "Exists"},
                                           {"key": "bex.co/sandbox-https", "operator": "NotIn", "values": ["direct"]}]},
 "egress": [
  {"toCIDRSet": $public_addresses,
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}],
                "listener": {"envoyConfig": {"kind": "CiliumClusterwideEnvoyConfig", "name": "sandbox-credential-broker"},
                             "name": "sandbox-tcp-443"}}]}]}
SPEC

# A group sandbox reaches the broker on 8086 and resolves its name (w2/m535,
# ADR122 D6). Nothing lets it open 8087, the entry Cilium's Envoy uses.
reviewed CiliumClusterwideNetworkPolicy - sandbox-credential-broker-egress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/regime": "sandbox"},
                      "matchExpressions": [{"key": "bex.co/egress", "operator": "In", "values": ["allow-all", "allow-list"]},
                                           {"key": "bex.co/agent-session", "operator": "DoesNotExist"},
                                           {"key": "bex.co/sandbox-group", "operator": "Exists"}]},
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}],
                "rules": {"dns": [{"matchName": "bex-ssh-gateway.bex-system.svc.cluster.local"}]}}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system",
                                    "k8s:io.cilium.k8s.policy.serviceaccount": "bex-ssh-gateway",
                                    "k8s:app.kubernetes.io/name": "bex-ssh-gateway"}}],
   "toPorts": [{"ports": [{"port": "8086", "protocol": "TCP"}]}]}]}
SPEC

# Into a sandbox Pod: the gateway to the agent driver, and the sandbox-ports
# edge to a /v1/sandboxes Pod's every TCP port but 44772, where an old Pod runs
# execd, and to 44772 only on a Pod that runs none (w22/m937, w22/m957). The
# edge reaches those, bex-api's resolve verb and DNS, and nothing else.
reviewed CiliumClusterwideNetworkPolicy - sandbox-agent-driver-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/regime": "sandbox"}},
 "ingress": [
  {"fromEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system",
                                      "k8s:io.cilium.k8s.policy.serviceaccount": "bex-ssh-gateway",
                                      "k8s:app.kubernetes.io/name": "bex-ssh-gateway"}}],
   "toPorts": [{"ports": [{"port": "8787", "protocol": "TCP"}]}]}]}
SPEC
reviewed CiliumClusterwideNetworkPolicy - sandbox-ports-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/regime": "sandbox"},
                      "matchExpressions": [{"key": "bex.co/sandbox-id", "operator": "Exists"},
                                           {"key": "bex.co/agent-session", "operator": "DoesNotExist"}]},
 "ingress": [
  {"fromEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system",
                                      "k8s:io.cilium.k8s.policy.serviceaccount": "bex-sandbox-ports",
                                      "k8s:app.kubernetes.io/name": "bex-sandbox-ports"}}],
   "toPorts": [{"ports": [{"port": "1", "endPort": 44771, "protocol": "TCP"}, {"port": "44773", "endPort": 65535, "protocol": "TCP"}]}]}]}
SPEC
reviewed CiliumClusterwideNetworkPolicy - sandbox-ports-execd-free-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/regime": "sandbox", "bex.co/execd": "none"},
                      "matchExpressions": [{"key": "bex.co/sandbox-id", "operator": "Exists"},
                                           {"key": "bex.co/agent-session", "operator": "DoesNotExist"}]},
 "ingress": [
  {"fromEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system",
                                      "k8s:io.cilium.k8s.policy.serviceaccount": "bex-sandbox-ports",
                                      "k8s:app.kubernetes.io/name": "bex-sandbox-ports"}}],
   "toPorts": [{"ports": [{"port": "44772", "protocol": "TCP"}]}]}]}
SPEC
reviewed CiliumClusterwideNetworkPolicy - sandbox-ports-edge-egress <<'SPEC'
{"endpointSelector": {"matchLabels": {
   "k8s:io.kubernetes.pod.namespace": "bex-system",
   "k8s:io.cilium.k8s.policy.serviceaccount": "bex-sandbox-ports",
   "k8s:app.kubernetes.io/name": "bex-sandbox-ports"}},
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}]}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system",
                                    "k8s:io.cilium.k8s.policy.serviceaccount": "bex-api",
                                    "k8s:app.kubernetes.io/name": "bex-api"}}],
   "toPorts": [{"ports": [{"port": "8095", "protocol": "TCP"}]}]},
  {"toEndpoints": [{"matchLabels": {"k8s:app.bex.co/regime": "sandbox"},
                    "matchExpressions": [{"key": "k8s:bex.co/sandbox-id", "operator": "Exists"},
                                         {"key": "k8s:bex.co/agent-session", "operator": "DoesNotExist"}]}],
   "toPorts": [{"ports": [{"port": "1", "endPort": 44771, "protocol": "TCP"}, {"port": "44773", "endPort": 65535, "protocol": "TCP"}]}]},
  {"toEndpoints": [{"matchLabels": {"k8s:app.bex.co/regime": "sandbox", "k8s:bex.co/execd": "none"},
                    "matchExpressions": [{"key": "k8s:bex.co/sandbox-id", "operator": "Exists"},
                                         {"key": "k8s:bex.co/agent-session", "operator": "DoesNotExist"}]}],
   "toPorts": [{"ports": [{"port": "44772", "protocol": "TCP"}]}]}]}
SPEC

# The OpenSandbox lifecycle server answers bex-api alone, by identity; the
# namespace's own NetworkPolicy admits nobody. It resolves and calls bex-api's
# tenant lookup and the API server, and no sandbox Pod (w22/m957).
reviewed NetworkPolicy opensandbox-system admit-only-bex-api <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "opensandbox-server"}},
 "policyTypes": ["Ingress"],
 "ingress": []}
SPEC
reviewed CiliumClusterwideNetworkPolicy - opensandbox-server-ingress <<'SPEC'
{"endpointSelector": {"matchLabels": {
   "k8s:io.kubernetes.pod.namespace": "opensandbox-system",
   "k8s:io.cilium.k8s.policy.serviceaccount": "opensandbox-server",
   "k8s:app.kubernetes.io/name": "opensandbox-server"}},
 "ingress": [
  {"fromEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system",
                                      "k8s:io.cilium.k8s.policy.serviceaccount": "bex-api",
                                      "k8s:app.kubernetes.io/name": "bex-api"}}],
   "toPorts": [{"ports": [{"port": "8077", "protocol": "TCP"}]}]}]}
SPEC
reviewed CiliumClusterwideNetworkPolicy - opensandbox-server-egress <<'SPEC'
{"endpointSelector": {"matchLabels": {
   "k8s:io.kubernetes.pod.namespace": "opensandbox-system",
   "k8s:io.cilium.k8s.policy.serviceaccount": "opensandbox-server",
   "k8s:app.kubernetes.io/name": "opensandbox-server"}},
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}],
                "rules": {"dns": [{"matchName": "bex-api.bex-system.svc.opensandbox-system.svc.cluster.local"},
                                  {"matchName": "bex-api.bex-system.svc.svc.cluster.local"},
                                  {"matchName": "bex-api.bex-system.svc.cluster.local"}]}}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system",
                                    "k8s:io.cilium.k8s.policy.serviceaccount": "bex-api",
                                    "k8s:app.kubernetes.io/name": "bex-api"}}],
   "toPorts": [{"ports": [{"port": "8091", "protocol": "TCP"}]}]},
  {"toEntities": ["kube-apiserver"],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}, {"port": "6443", "protocol": "TCP"}]}]}]}
SPEC

# Pods in `default`: workspace pods reach no node or metadata address. CNPG's
# are left out, because their init containers need the API server, whose
# control-plane nodes are those entities too (w7/m33, w7/004). The metadata
# deny covers every pod there, so it must not default-deny: CNPG, the backup
# purge and the autoscaler keep their egress. The cluster-wide deny is
# workspace-pods-reach-no-node-or-metadata.sh's.
reviewed CiliumNetworkPolicy default deny-tenant-node-and-metadata-egress <<'SPEC'
{"endpointSelector": {"matchExpressions": [{"key": "app.bex.co/workspace", "operator": "Exists"},
                                           {"key": "cnpg.io/cluster", "operator": "DoesNotExist"}]},
 "egressDeny": [{"toEntities": ["host", "remote-node"]}, {"toCIDR": ["169.254.0.0/16"]}]}
SPEC
reviewed CiliumNetworkPolicy default deny-metadata-egress-all-pods <<'SPEC'
{"endpointSelector": {},
 "enableDefaultDeny": {"egress": false},
 "egressDeny": [{"toCIDR": ["169.254.0.0/16"]}]}
SPEC

# CNPG's way to the API server in a namespace that default-denies, on 443 and
# the 6443 backend only. It adds and denies nothing: default deny here would
# strand every cluster in a namespace without one (ADR043 D8.3).
reviewed CiliumClusterwideNetworkPolicy - allow-cnpg-apiserver-egress <<'SPEC'
{"endpointSelector": {"matchExpressions": [{"key": "cnpg.io/cluster", "operator": "Exists"}]},
 "enableDefaultDeny": {"egress": false},
 "egress": [
  {"toEntities": ["kube-apiserver"],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}, {"port": "6443", "protocol": "TCP"}]}]}]}
SPEC

# Free-plan pods send no mail: TCP 25, 465 and 587 to the world (w8/m127).
reviewed CiliumClusterwideNetworkPolicy - deny-free-plan-smtp-egress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/free-plan": "true"}},
 "enableDefaultDeny": {"egress": false},
 "egressDeny": [
  {"toEntities": ["world"],
   "toPorts": [{"ports": [{"port": "25", "protocol": "TCP"}, {"port": "465", "protocol": "TCP"}, {"port": "587", "protocol": "TCP"}]}]}]}
SPEC

# The static server watches Apps through the API server, which Cilium also
# labels host and remote-node on the control-plane nodes, so its policy only
# allows: an egressDeny there, or an ingress rule that default-denies Traefik,
# would stop every static site (ADR103). Its only pods are kube-dns and the
# replica that caches a path (w37/m1135).
reviewed CiliumNetworkPolicy bex-system static-server-egress <<'SPEC'
{"endpointSelector": {"matchLabels": {"app.bex.co/component": "static-server"}},
 "enableDefaultDeny": {"egress": true},
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}]}]},
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "bex-system", "app.bex.co/component": "static-server"}}],
   "toPorts": [{"ports": [{"port": "8080", "protocol": "TCP"}]}]},
  {"toEntities": ["kube-apiserver"],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}, {"port": "6443", "protocol": "TCP"}]}]},
  {"toCIDRSet": [
    {"cidr": "0.0.0.0/0", "except": ["0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12",
                                     "192.0.0.0/24", "192.168.0.0/16", "198.18.0.0/15", "224.0.0.0/3"]},
    {"cidr": "::/0", "except": ["::1/128", "fc00::/7", "fe80::/10", "ff00::/8"]}],
   "toPorts": [{"ports": [{"port": "1", "endPort": 65535, "protocol": "TCP"}]}]}]}
SPEC

# The node fence and cx-return, which hold the Hetzner token, reach DNS for
# Hetzner's API and its search expansions, that API and the API server (ADR127
# F8). node-fence-runs-production-behind-allow.sh ties the host to the fence's
# own endpoint.
for hetzner_client in node-fence cx-return; do
  reviewed CiliumNetworkPolicy bex-capi "$hetzner_client-egress" <<SPEC
{"endpointSelector": {"matchLabels": {"app.bex.co/component": "$hetzner_client"}},
 "enableDefaultDeny": {"egress": true},
 "egress": [
  {"toEndpoints": [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}],
   "toPorts": [{"ports": [{"port": "53", "protocol": "ANY"}],
                "rules": {"dns": [{"matchName": "api.hetzner.cloud"}, {"matchName": "api.hetzner.cloud.bex-capi.svc.cluster.local"},
                                  {"matchName": "api.hetzner.cloud.svc.cluster.local"}, {"matchName": "api.hetzner.cloud.cluster.local"}]}}]},
  {"toFQDNs": [{"matchName": "api.hetzner.cloud"}], "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}]}]},
  {"toEntities": ["kube-apiserver"],
   "toPorts": [{"ports": [{"port": "443", "protocol": "TCP"}, {"port": "6443", "protocol": "TCP"}]}]}]}
SPEC
done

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

# A build Pod, kpack's included, gets nothing but what another policy allows, and
# no node or metadata address whatever one allows. It reaches DNS, the registry,
# and public Git, HTTP and HTTPS.
for build_namespace in bex-build bex-build-kpack; do
  reviewed NetworkPolicy $build_namespace default-deny <<'SPEC'
{"podSelector": {}, "policyTypes": ["Ingress", "Egress"]}
SPEC
  reviewed CiliumNetworkPolicy $build_namespace deny-build-node-and-metadata-egress <<'SPEC'
{"endpointSelector": {},
 "egressDeny": [{"toEntities": ["host", "remote-node"]}, {"toCIDR": ["169.254.0.0/16"]}]}
SPEC
  reviewed NetworkPolicy $build_namespace allow-required-egress <<'SPEC'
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
done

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

# auth holds Kratos (public 4433, admin 4434), Hydra (public 4444, admin 4445),
# OpenFGA (8080) and their databases. The admin APIs authenticate nobody, so
# the namespace answers itself and, each on the ports it calls, bex-api, the SSH
# gateway, bex-s3 and the dashboard; the edge gets the two public ports, and
# 8089 on cert-manager's HTTP-01 solvers.
reviewed NetworkPolicy auth default-deny-auth-ingress <<'SPEC'
{"podSelector": {},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "auth"}}}]}]}
SPEC
reviewed NetworkPolicy auth allow-bex-auth-clients <<'SPEC'
{"podSelector": {},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}}}],
   "ports": [{"port": 4433, "protocol": "TCP"}, {"port": 4434, "protocol": "TCP"}, {"port": 4445, "protocol": "TCP"},
             {"port": 8080, "protocol": "TCP"}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-ssh-gateway"}}}],
   "ports": [{"port": 8080, "protocol": "TCP"}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "bex-system"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-s3"}}}],
   "ports": [{"port": 4434, "protocol": "TCP"}, {"port": 8080, "protocol": "TCP"}]},
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "dashboard"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-dashboard"}}}],
   "ports": [{"port": 4433, "protocol": "TCP"}, {"port": 4445, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy auth allow-auth-public-edge <<'SPEC'
{"podSelector": {},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "traefik"}}}],
   "ports": [{"port": 4433, "protocol": "TCP"}, {"port": 4444, "protocol": "TCP"}]}]}
SPEC
for solver_namespace in auth monitoring; do
  reviewed NetworkPolicy "$solver_namespace" "allow-acme-solver-$solver_namespace" <<'SPEC'
{"podSelector": {"matchLabels": {"acme.cert-manager.io/http01-solver": "true"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "traefik"}}}],
   "ports": [{"port": 8089, "protocol": "TCP"}]}]}
SPEC
done

# Of auth's databases, CNPG's operator reaches the instance managers and
# monitoring the metrics; neither reaches Postgres (5432).
reviewed NetworkPolicy auth allow-cnpg-auth-db-management <<'SPEC'
{"podSelector": {"matchExpressions": [{"key": "cnpg.io/cluster", "operator": "In", "values": ["hydra-db", "kratos-db", "openfga-db"]}]},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "cnpg-system"}}}],
   "ports": [{"port": 8000, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy auth allow-monitoring-auth-db-metrics <<'SPEC'
{"podSelector": {"matchExpressions": [{"key": "cnpg.io/cluster", "operator": "In", "values": ["hydra-db", "kratos-db", "openfga-db"]}]},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "monitoring"}}}],
   "ports": [{"port": 9187, "protocol": "TCP"}]}]}
SPEC

# The operator's webhook port names no peer, because an API server calls from a
# host and matches no selector; operator-webhook-ingress refuses it to every pod.
reviewed NetworkPolicy bex-system allow-apiserver-to-operator-webhooks <<'SPEC'
{"podSelector": {"matchLabels": {"control-plane": "controller-manager"}},
 "policyTypes": ["Ingress"],
 "ingress": [{"ports": [{"port": 9443, "protocol": "TCP"}]}]}
SPEC

# bex-api answers the dashboard on its public port, and on its control-plane
# port (8091) the dashboard, Kratos, the OpenSandbox lifecycle server and the
# SSH gateway.
reviewed NetworkPolicy bex-system allow-dashboard-ssr-to-bex-api <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "dashboard"}}}],
   "ports": [{"port": 8090, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy bex-system allow-dashboard-consent-to-cp-api <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "dashboard"}}}],
   "ports": [{"port": 8091, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy bex-system allow-kratos-settings-guard-to-cp-api <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "auth"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "kratos"}}}],
   "ports": [{"port": 8091, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy bex-system allow-opensandbox-to-cp-api <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "opensandbox-system"}},
             "podSelector": {"matchLabels": {"app.kubernetes.io/name": "opensandbox-server"}}}],
   "ports": [{"port": 8091, "protocol": "TCP"}]}]}
SPEC
reviewed NetworkPolicy bex-system allow-ssh-gateway-to-cp-api <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-api"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "bex-ssh-gateway"}}}],
   "ports": [{"port": 8091, "protocol": "TCP"}]}]}
SPEC

# Of monitoring, the edge reaches Grafana alone.
reviewed NetworkPolicy monitoring allow-obs-public-edge <<'SPEC'
{"podSelector": {"matchLabels": {"app.kubernetes.io/name": "grafana", "app.kubernetes.io/instance": "grafana"}},
 "policyTypes": ["Ingress"],
 "ingress": [
  {"from": [{"namespaceSelector": {"matchLabels": {"kubernetes.io/metadata.name": "traefik"}}}],
   "ports": [{"port": 3000, "protocol": "TCP"}]}]}
SPEC

# A kubelet pulls from the registry as its node, which no NetworkPolicy matches.
reviewed CiliumNetworkPolicy bex-registry allow-node-image-pulls <<'SPEC'
{"endpointSelector": {}, "ingress": [{"fromEntities": ["host", "remote-node"]}]}
SPEC

# These have a check of their own, scripts/<name>.sh, which compares the spec.
while read -r kind policy check; do
  listed+="$kind $policy"$'\n'
  grep -qF -- "${policy#*/}" "scripts/$check.sh" \
    || { echo "FAIL: scripts/$check.sh no longer names $kind $policy, whose spec this check leaves to it" >&2; fail=1; }
done <<'ELSEWHERE'
CiliumClusterwideNetworkPolicy -/bex-api-internal-ingress gitops-checks/control-plane-ports-refuse-edge-monitoring
CiliumClusterwideNetworkPolicy -/bex-db-ingress gitops-checks/control-plane-ports-refuse-edge-monitoring
CiliumClusterwideNetworkPolicy -/operator-webhook-ingress gitops-checks/control-plane-ports-refuse-edge-monitoring
CiliumClusterwideNetworkPolicy -/ssh-gateway-edge-ingress gitops-checks/control-plane-ports-refuse-edge-monitoring
CiliumClusterwideNetworkPolicy -/deny-send-only-private-ingress private-ingress-deny-check
CiliumClusterwideNetworkPolicy -/deny-tenant-node-and-metadata-egress gitops-checks/workspace-pods-reach-no-node-or-metadata
CiliumClusterwideNetworkPolicy -/edge-cache-tier-boundary gitops-checks/edge-cache-tier-boundary
CiliumNetworkPolicy bex-system/deny-activator-node-egress gitops-checks/activator-bex-api-reach-nodes-on-api-ports
CiliumNetworkPolicy bex-system/deny-bex-api-node-egress gitops-checks/activator-bex-api-reach-nodes-on-api-ports
CiliumNetworkPolicy cert-manager/cert-manager-egress gitops-checks/cert-manager-controller-egress-is-allow-only
NetworkPolicy secrets/allow-monitoring-openbao-metrics gitops-checks/openbao-admits-its-callers
NetworkPolicy secrets/deny-tenant-ingress gitops-checks/openbao-admits-its-callers
NetworkPolicy traefik/edge-ingress gitops-checks/edge-admits-its-callers
ELSEWHERE

# rendered FILTER: the policies jq's FILTER keeps, named as in $listed.
rendered() {
  jq -r "$1"' | "\(.kind) \(.metadata.namespace // "-")/\(.metadata.name)"' "$policies" | sort
}
same "$(sort <<<"${listed%$'\n'}")" "$(rendered .)" \
  "production's network policies are not the ones this check lists; list a new policy here in a reviewed block with its spec, and remove the entry of one that is gone"
# Cilium reads a policy's "specs" beside its spec, and no comparison above does.
same "" "$(rendered 'select(has("specs"))')" "a network policy must hold all its rules in spec, with no specs beside it"
