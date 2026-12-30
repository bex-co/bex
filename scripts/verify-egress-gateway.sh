#!/usr/bin/env bash
# Copyright 2026.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# Isolated live matrix for stable tenant egress (docs/ADR125-stable-tenant-egress.md,
# w21/m616 t003). It creates a three-node Cilium 1.20.5 kind cluster with the
# datapath ADR125 D9 asks production for (kube-proxy replacement, BPF
# masquerading, the egress gateway, WireGuard with node encryption, legacy host
# routing) and checks, before any of it reaches production:
#
#   1. a tenant pod's public egress leaves from the egress IP, both from another
#      node and from the gateway node itself; a platform pod's does not;
#   2. the free-plan SMTP deny still refuses 587 while the same pod reaches 18001;
#   3. the egress meter counts a gateway-routed UDP datagram exactly once, summed
#      over every node's meter (ADR125 D10);
#   4. how soon a new pod's first connection leaves from the egress IP (D11);
#   5. a build pod in bex-build, under production's own build-boundary
#      policies, leaves from the egress IP on 443 and still cannot reach a port
#      the boundary does not open (D5, w4/741);
#   6. an image-backed tenant pod's kubelet pull — and a control-plane metadata
#      check from bex-system/bex-api — against an HTTPS private registry on
#      8.8.8.8:443 that enforces BOTH source IP == $EGRESS_IP AND Basic auth
#      succeed via bex-image-pull-proxy + CiliumEgressGatewayPolicy, while
#      missing/wrong imagePullSecrets and direct non-proxied platform checks
#      are refused (D12, w4/m717).
#
# The control-plane node plays the internet: it holds 8.8.8.8/32 and runs the
# peers, and the workers route 8.8.8.8 to it. The egress IP is a spare address
# of the kind network on the gateway node's eth0, as a Floating IP is a /32 on a
# Hetzner node's eth0. The peers report the address they saw; no third-party
# echo service is used. KEEP_CLUSTER=1 keeps the cluster, REUSE_CLUSTER=1
# reuses it.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
CLUSTER_NAME=${CLUSTER_NAME:-bex-egress-gw}
CONTEXT="kind-${CLUSTER_NAME}"
# The cluster's kubeconfig stays out of the user's ~/.kube/config (why:
# scripts/kind-kubeconfig-validate.sh); KEEP_CLUSTER and REUSE_CLUSTER find it here.
export KUBECONFIG="${BEX_KIND_KUBECONFIG:-${XDG_CACHE_HOME:-$HOME/.cache}/bex-kind/${CLUSTER_NAME}.kubeconfig}"
mkdir -p "$(dirname "$KUBECONFIG")"
KEEP_CLUSTER=${KEEP_CLUSTER:-0}
REUSE_CLUSTER=${REUSE_CLUSTER:-0}
OPERATOR_IMAGE="bex/operator:egress-gw"
PROXY_IMAGE="bex/image-pull-proxy:egress-gw"
FIXTURE_IMAGE="bex/egress-fixture:egress-gw"
PUBLIC_IP=8.8.8.8
BYTES_PORT=18000
SOURCE_PORT=18001
SMTP_PORT=587
BUILD_PORT=443
BUILD_NS=bex-build
METRIC=bex_app_direct_egress_bytes_total
PIDS=()
CREATED_CLUSTER=0
CP="${CLUSTER_NAME}-control-plane"
TENANT_NODE="${CLUSTER_NAME}-worker"
GATEWAY_NODE="${CLUSTER_NAME}-worker2"

cleanup() {
  for pid in "${PIDS[@]:-}"; do
    kill "$pid" >/dev/null 2>&1 || true
  done
  if [[ "$CREATED_CLUSTER" == 1 && "$KEEP_CLUSTER" != 1 ]]; then
    kind delete cluster --name "$CLUSTER_NAME" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

for command in docker kind kubectl helm curl awk python3 go; do
  command -v "$command" >/dev/null || {
    printf 'required command not found: %s\n' "$command" >&2
    exit 1
  }
done

k() { kubectl --context "$CONTEXT" "$@"; }
node_ip() { docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$1"; }
fail() {
  printf 'FAIL: %s\n' "$*" >&2
  exit 1
}

# source_of <pod> <port> [namespace]: the address the peer saw for one
# connection.
source_of() {
  k -n "${3:-default}" exec "$1" -- /egress-fixture source-client "${PUBLIC_IP}:$2" 2>/dev/null | awk '$2 == "ok" { print $3 }'
}

# wait_source <pod> <want> [port] [namespace]
wait_source() {
  local pod=$1 want=$2 port=${3:-$SOURCE_PORT} namespace=${4:-default} got=""
  for _ in $(seq 1 60); do
    got=$(source_of "$pod" "$port" "$namespace" || true)
    [[ "$got" == "$want" ]] && return 0
    sleep 1
  done
  fail "$pod left from '${got}', want ${want}"
}

metric_sum() {
  local total=0 value port
  for port in "$@"; do
    value=$(curl -fsS "http://127.0.0.1:${port}/metrics" | awk -v metric="$METRIC" -v needle="$NEEDLE" '
      index($0, metric) == 1 && index($0, needle) > 0 { sum += $NF } END { print sum + 0 }')
    total=$(awk -v a="$total" -v b="$value" 'BEGIN { print a + b }')
  done
  printf '%s\n' "$total"
}

start_forward() {
  local pod=$1 port=$2 log pid
  log=$(mktemp)
  for _ in $(seq 1 30); do
    k -n system port-forward "pod/${pod}" "${port}:9091" >"$log" 2>&1 &
    pid=$!
    sleep 1
    if kill -0 "$pid" >/dev/null 2>&1 && curl -fsS "http://127.0.0.1:${port}/metrics" >/dev/null 2>&1; then
      PIDS+=("$pid")
      return
    fi
    kill "$pid" >/dev/null 2>&1 || true
  done
  fail "port-forward to ${pod}: $(tail -1 "$log")"
}

# Extract one YAML document by metadata.name from a multi-document manifest,
# so the matrix applies production's own SMTP deny rather than a copy.
manifest_doc() {
  python3 -I - "$1" "$2" <<'PY'
import re, sys
path, name = sys.argv[1], sys.argv[2]
for doc in re.split(r"(?m)^---\s*$", open(path).read()):
    if re.search(r"(?m)^  name: " + re.escape(name) + r"\s*$", doc):
        print(doc.strip())
        sys.exit(0)
sys.exit(f"{name} not found in {path}")
PY
}

if ! kubectl config get-contexts "$CONTEXT" >/dev/null 2>&1; then
  [[ "$REUSE_CLUSTER" != 1 ]] || fail "REUSE_CLUSTER=1 but context ${CONTEXT} does not exist"
  kind create cluster --name "$CLUSTER_NAME" --image kindest/node:v1.36.1 --config=- <<'YAML'
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
networking:
  disableDefaultCNI: true
  kubeProxyMode: none
nodes:
  - role: control-plane
  - role: worker
  - role: worker
YAML
  CREATED_CLUSTER=1
fi

API_IP=$(node_ip "$CP")
helm repo add cilium https://helm.cilium.io/ --force-update >/dev/null
helm repo update cilium >/dev/null
# ADR125 D9: production's flags (app-cluster.yml, envoyConfig included since
# w4/m1208) plus the four the egress gateway needs. kind nodes have one NIC, so
# devices is left to detection.
helm --kube-context "$CONTEXT" upgrade --install cilium cilium/cilium \
  --namespace kube-system --version 1.20.5 \
  --set "k8sServiceHost=${API_IP}" --set k8sServicePort=6443 \
  --set kubeProxyReplacement=true --set ipam.mode=kubernetes \
  --set routingMode=tunnel --set tunnelProtocol=vxlan \
  --set encryption.enabled=true --set encryption.type=wireguard \
  --set encryption.nodeEncryption=true \
  --set bpf.hostLegacyRouting=true --set bpf.masquerade=true \
  --set egressGateway.enabled=true --set l7Proxy=true \
  --set envoyConfig.enabled=true \
  --set operator.replicas=1 --wait --timeout 10m
k wait node --all --for=condition=Ready --timeout=5m
k -n kube-system rollout status daemonset/cilium --timeout=5m

CP_IP=$(node_ip "$CP")
TENANT_IP=$(node_ip "$TENANT_NODE")
GATEWAY_IP=$(node_ip "$GATEWAY_NODE")
EGRESS_IP=$(python3 -I -c 'import ipaddress, sys; print(list(ipaddress.ip_network(sys.argv[1]).hosts())[-6])' \
  "$(docker network inspect kind -f '{{range .IPAM.Config}}{{.Subnet}} {{end}}' | tr ' ' '\n' | grep -m1 '\.')")
docker exec "$CP" ip address replace "${PUBLIC_IP}/32" dev eth0
docker exec "$GATEWAY_NODE" ip address replace "${EGRESS_IP}/32" dev eth0
for node in "$TENANT_NODE" "$GATEWAY_NODE"; do
  docker exec "$node" ip route replace "${PUBLIC_IP}/32" via "$CP_IP" dev eth0
done
k label node "$GATEWAY_NODE" egress.bex.co/gateway=active --overwrite >/dev/null
printf 'nodes: tenant %s, gateway %s (egress IP %s), internet %s\n' "$TENANT_IP" "$GATEWAY_IP" "$EGRESS_IP" "$CP_IP"

# The matrix runs only the egress meter from the product image, so it builds
# that binary and the fixture into scratch images on the host: no BuildKit and
# no base-image pull, and minutes faster than the full product image.
case $(docker info -f '{{.Architecture}}') in
  aarch64 | arm64) GOARCH=arm64 ;;
  x86_64 | amd64) GOARCH=amd64 ;;
  *) fail "unsupported Docker architecture" ;;
esac
scratch_image() {
  local tag=$1 dir=$2 package=$3 binary=$4 build
  build=$(mktemp -d)
  (cd "$dir" && GOOS=linux GOARCH=$GOARCH CGO_ENABLED=0 GOWORK=off go build -trimpath -o "$build/$binary" "$package")
  printf 'FROM scratch\nCOPY %s /%s\nENTRYPOINT ["/%s"]\n' "$binary" "$binary" "$binary" >"$build/Dockerfile"
  docker build -q -t "$tag" "$build" >/dev/null
  rm -rf -- "$build"
}
scratch_image "$OPERATOR_IMAGE" "$ROOT/lego/operator" ./cmd/egress-meter egress-meter
scratch_image "$PROXY_IMAGE" "$ROOT/lego/operator" ./cmd/image-pull-proxy image-pull-proxy
scratch_image "$FIXTURE_IMAGE" "$ROOT/scripts/fixtures/egress-matrix" ./main.go egress-fixture
kind load docker-image --name "$CLUSTER_NAME" "$OPERATOR_IMAGE" "$PROXY_IMAGE" "$FIXTURE_IMAGE" >/dev/null

k create namespace system --dry-run=client -o yaml | k apply -f - >/dev/null
k apply -k "$ROOT/lego/operator/config/egress-meter" >/dev/null
k -n system set image daemonset/egress-meter "egress-meter=${OPERATOR_IMAGE}" >/dev/null
# The meter listens on its node's internal address; start_forward dials
# localhost, so here it listens on every address.
k -n system patch daemonset egress-meter --type=strategic -p \
  '{"spec":{"template":{"spec":{"containers":[{"name":"egress-meter","imagePullPolicy":"IfNotPresent","env":[{"name":"BEX_EGRESS_METRICS_ADDR","value":":9091"}]}]}}}}' >/dev/null

k -n default delete pod -l egress-gw-matrix --ignore-not-found --wait=true >/dev/null
k -n "$BUILD_NS" delete pod -l egress-gw-matrix --ignore-not-found --wait=true >/dev/null 2>&1 || true
k delete ciliumegressgatewaypolicy tenant-egress --ignore-not-found >/dev/null

peer() {
  cat <<YAML
---
apiVersion: v1
kind: Pod
metadata: {name: $1, namespace: default, labels: {egress-gw-matrix: peer}}
spec:
  hostNetwork: true
  nodeName: ${CP}
  tolerations: [{operator: Exists}]
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: [$2, "${PUBLIC_IP}:$3"]
YAML
}

# client <name> <node> <app-id> <extra labels>: an idle fixture pod.
client() {
  cat <<YAML
---
apiVersion: v1
kind: Pod
metadata:
  name: $1
  namespace: default
  labels: {egress-gw-matrix: client, app.bex.co/app: $1, bex.co/app-id: $3$4}
spec:
  nodeName: $2
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["idle"]
YAML
}

{
  peer bytes-peer public-server "$BYTES_PORT"
  peer source-peer source-echo "$SOURCE_PORT"
  peer smtp-peer source-echo "$SMTP_PORT"
  peer build-peer source-echo "$BUILD_PORT"
  client tenant-client "$TENANT_NODE" srv-gw-tenant ", app.bex.co/workspace: tea-gw-matrix"
  client gateway-client "$GATEWAY_NODE" srv-gw-local ", app.bex.co/workspace: tea-gw-matrix"
  client free-client "$TENANT_NODE" srv-gw-free ", app.bex.co/workspace: tea-gw-matrix, app.bex.co/free-plan: \"true\""
  client platform-client "$TENANT_NODE" srv-gw-platform ""
  printf -- '---\n'
  manifest_doc "$ROOT/deploy/gitops/base/tenant-node-egress.yaml" deny-free-plan-smtp-egress
} | k apply -f - >/dev/null

# A build pod labelled as the operator labels one (build.AppBuildPodLabels),
# in production's own bex-build namespace and policies: default deny, then
# DNS, Zot and public 22/80/443 only, with the node and metadata denies.
{
  for doc in bex-build default-deny allow-required-egress deny-build-node-and-metadata-egress; do
    printf -- '---\n'
    manifest_doc "$ROOT/deploy/gitops/base/build-boundary.yaml" "$doc"
    printf '\n'
  done
  cat <<YAML
---
apiVersion: v1
kind: Pod
metadata:
  name: build-client
  namespace: ${BUILD_NS}
  labels: {egress-gw-matrix: client, app.bex.co/app: build-client, app.bex.co/build: build-client, app.bex.co/app-uid: 7410e6f1-0000-4000-8000-000000000741, app.bex.co/component: build, app.bex.co/workspace: tea-gw-matrix}
spec:
  nodeName: ${TENANT_NODE}
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["idle"]
YAML
} | k apply -f - >/dev/null
k -n default wait pod -l egress-gw-matrix --for=condition=Ready --timeout=3m >/dev/null
k -n "$BUILD_NS" wait pod/build-client --for=condition=Ready --timeout=3m >/dev/null
k -n system rollout status daemonset/egress-meter --timeout=3m >/dev/null

# Control: with no policy, a tenant pod leaves from its own node.
wait_source tenant-client "$TENANT_IP"
wait_source build-client "$TENANT_IP" "$BUILD_PORT" "$BUILD_NS"
printf 'ok: without the policy, tenant and build egress leave from their node (%s)\n' "$TENANT_IP"

# The policy t003 ships (ADR125 D5 + D12): workspace pods (build pods in
# bex-build included) minus datastores and sandboxes, plus bex-system's
# image-pull-proxy pods, to public destinations. The egress-gateway controller
# (t004) owns the gateway selection and egressIP on production.
k apply -f - >/dev/null <<YAML
apiVersion: cilium.io/v2
kind: CiliumEgressGatewayPolicy
metadata:
  name: tenant-egress
spec:
  selectors:
    - podSelector:
        matchExpressions:
          - {key: app.bex.co/workspace, operator: Exists}
          - {key: cnpg.io/cluster, operator: DoesNotExist}
          - {key: app.bex.co/keyvalue, operator: DoesNotExist}
          - {key: bex.co/sandbox-id, operator: DoesNotExist}
          - {key: bex.co/agent-session, operator: DoesNotExist}
    - namespaceSelector:
        matchLabels:
          kubernetes.io/metadata.name: bex-system
      podSelector:
        matchLabels:
          app.bex.co/component: image-pull-proxy
  destinationCIDRs: ["0.0.0.0/0"]
  excludedCIDRs: ["10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "169.254.0.0/16"]
  egressGateway:
    nodeSelector:
      matchLabels: {egress.bex.co/gateway: active}
    egressIP: ${EGRESS_IP}
YAML

wait_source tenant-client "$EGRESS_IP"
printf 'ok: a tenant pod on another node leaves from the egress IP\n'
wait_source gateway-client "$EGRESS_IP"
printf 'ok: a tenant pod on the gateway node leaves from the egress IP\n'
platform_source=$(source_of platform-client "$SOURCE_PORT")
[[ "$platform_source" == "$TENANT_IP" ]] || fail "platform pod left from '${platform_source}', want its node ${TENANT_IP}"
printf 'ok: a pod with no workspace label keeps its node address\n'

# ADR125 D5 (w4/741): a build's own requests leave from the set, as Render's
# builds leave from the workspace's outbound IPs, and bex-build's boundary is
# still enforced at the source before the redirect.
wait_source build-client "$EGRESS_IP" "$BUILD_PORT" "$BUILD_NS"
if k -n "$BUILD_NS" exec build-client -- /egress-fixture source-client "${PUBLIC_IP}:${SOURCE_PORT}" >/dev/null 2>&1; then
  fail "build pod reached ${SOURCE_PORT}, which bex-build's allow-required-egress does not open"
fi
printf 'ok: a build pod leaves from the egress IP on %s; bex-build still refuses %s\n' "$BUILD_PORT" "$SOURCE_PORT"

free_source=$(source_of free-client "$SOURCE_PORT")
[[ "$free_source" == "$EGRESS_IP" ]] || fail "free pod left from '${free_source}' on ${SOURCE_PORT}, want ${EGRESS_IP}"
if k -n default exec free-client -- /egress-fixture source-client "${PUBLIC_IP}:${SMTP_PORT}" >/dev/null 2>&1; then
  fail "free-plan pod reached ${SMTP_PORT} through the gateway"
fi
paid_smtp=$(source_of tenant-client "$SMTP_PORT")
[[ "$paid_smtp" == "$EGRESS_IP" ]] || fail "paid pod's ${SMTP_PORT} left from '${paid_smtp}', want ${EGRESS_IP}"
printf 'ok: the free-plan SMTP deny refuses %s; a paid pod reaches it from the egress IP\n' "$SMTP_PORT"

# ADR125 D10: one gateway-routed datagram, counted once across every meter.
METERS=()
port=19191
for node in "$TENANT_NODE" "$GATEWAY_NODE"; do
  pod=$(k -n system get pod -l app.bex.co/component=egress-meter --field-selector "spec.nodeName=${node}" -o jsonpath='{.items[0].metadata.name}')
  start_forward "$pod" "$port"
  METERS+=("$port")
  port=$((port + 1))
done
for app in srv-gw-tenant srv-gw-local; do
  pod=tenant-client
  [[ "$app" == srv-gw-local ]] && pod=gateway-client
  NEEDLE="app_id=\"${app}\""
  before=$(metric_sum "${METERS[@]}")
  k -n default exec "$pod" -- /egress-fixture direct-client udp "${PUBLIC_IP}:${BYTES_PORT}" 512 128 >/dev/null
  delta=0
  for _ in $(seq 1 30); do
    delta=$(awk -v a="$(metric_sum "${METERS[@]}")" -v b="$before" 'BEGIN { print a - b }')
    [[ "$delta" == 544 ]] && break
    sleep 1
  done
  per_node=$(for p in "${METERS[@]}"; do printf '%s:%s ' "$p" "$(metric_sum "$p")"; done)
  [[ "$delta" == 544 ]] || fail "meter counted ${delta} bytes for ${app}'s 544-byte datagram (per meter: ${per_node})"
  printf 'ok: the meter counts %s once (544 bytes)\n' "$app"
done

# ADR125 D11: a new pod's first connections, from the moment its container runs.
k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: fresh-client
  namespace: default
  labels: {egress-gw-matrix: client, app.bex.co/app: fresh-client, bex.co/app-id: srv-gw-fresh, app.bex.co/workspace: tea-gw-matrix}
spec:
  nodeName: ${TENANT_NODE}
  restartPolicy: Never
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["source-client", "${PUBLIC_IP}:${SOURCE_PORT}", "50", "50"]
YAML
k -n default wait pod/fresh-client --for=jsonpath='{.status.phase}'=Succeeded --timeout=2m >/dev/null
fresh=$(k -n default logs fresh-client)
leaked=$(awk -v ip="$EGRESS_IP" '$2 == "ok" && $3 != ip' <<<"$fresh" | wc -l | tr -d ' ')
first_ok=$(awk -v ip="$EGRESS_IP" '$2 == "ok" && $3 == ip { print $1; exit }' <<<"$fresh")
start=$(awk 'NR == 1 { print $1 }' <<<"$fresh")
printf 'new pod: %s of 50 connections left from another address; the first from the egress IP came %s ms after the first attempt\n' \
  "$leaked" "$(awk -v a="${first_ok:-0}" -v b="${start:-0}" 'BEGIN { print a - b }')"
printf '%s\n' "$fresh" | awk '{ print "  " $0 }' | head -8

# ADR125 D12 (w4/m717): private-registry kubelet pull + control-plane metadata
# check through bex-image-pull-proxy and CiliumEgressGatewayPolicy.
# Free 8.8.8.8:443 (held by build-peer above) so the private HTTPS OCI registry
# listens on real TCP 443 with no port relaxation on the proxy.
k -n default delete pod build-peer --ignore-not-found --wait=true >/dev/null
k -n default delete pod -l egress-gw-matrix=image-pull --ignore-not-found --wait=true >/dev/null
k -n bex-system delete pod -l egress-gw-matrix=image-pull --ignore-not-found --wait=true >/dev/null 2>&1 || true

REG_CERT_DIR=$(mktemp -d)
(cd "$ROOT/scripts/fixtures/egress-matrix" && GOWORK=off go run ./main.go gen-cert "$PUBLIC_IP" "$REG_CERT_DIR")
REG_GOOD_CRED="tenant-a:secret-a"

k create namespace bex-system --dry-run=client -o yaml | k apply -f - >/dev/null
k -n default create secret generic egress-reg-tls \
  --from-file=server.crt="$REG_CERT_DIR/server.crt" \
  --from-file=server.key="$REG_CERT_DIR/server.key" \
  --dry-run=client -o yaml | k apply -f - >/dev/null
k -n bex-system create configmap egress-reg-ca \
  --from-file=ca.crt="$REG_CERT_DIR/ca.crt" \
  --dry-run=client -o yaml | k apply -f - >/dev/null
k -n default create secret docker-registry tenant-reg-good \
  --docker-server="$PUBLIC_IP" --docker-username=tenant-a --docker-password=secret-a \
  --dry-run=client -o yaml | k apply -f - >/dev/null
k -n default create secret docker-registry tenant-reg-bad \
  --docker-server="$PUBLIC_IP" --docker-username=tenant-b --docker-password=wrong-secret \
  --dry-run=client -o yaml | k apply -f - >/dev/null

# Deploy bex-image-pull-proxy (real binary + Service NodePort 30501 +
# production's own CiliumNetworkPolicies) off the tenant node, plus the
# allowlisted private HTTPS registry on 8.8.8.8:443 and a bex-api metadata
# probe pod in bex-system.
{
  printf -- '---\n'
  manifest_doc "$ROOT/deploy/gitops/base/tenant-node-egress.yaml" image-pull-proxy-ingress
  printf '\n---\n'
  manifest_doc "$ROOT/deploy/gitops/base/tenant-node-egress.yaml" image-pull-proxy-egress
  printf '\n---\n'
  cat <<YAML
apiVersion: v1
kind: ServiceAccount
metadata: {name: bex-image-pull-proxy, namespace: bex-system}
automountServiceAccountToken: false
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: bex-api, namespace: bex-system}
automountServiceAccountToken: false
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: bex-image-pull-proxy, namespace: bex-system}
spec:
  replicas: 1
  selector:
    matchLabels: {app.bex.co/component: image-pull-proxy}
  template:
    metadata:
      labels: {app.bex.co/component: image-pull-proxy, app.kubernetes.io/name: bex-image-pull-proxy}
    spec:
      serviceAccountName: bex-image-pull-proxy
      automountServiceAccountToken: false
      nodeName: ${GATEWAY_NODE}
      containers:
        - name: image-pull-proxy
          image: ${PROXY_IMAGE}
          imagePullPolicy: IfNotPresent
          ports: [{name: proxy, containerPort: 3128}]
          readinessProbe:
            httpGet: {path: /readyz, port: proxy}
            initialDelaySeconds: 1
            periodSeconds: 2
---
apiVersion: v1
kind: Service
metadata: {name: bex-image-pull-proxy, namespace: bex-system}
spec:
  type: NodePort
  selector: {app.bex.co/component: image-pull-proxy}
  ports: [{name: proxy, protocol: TCP, port: 3128, targetPort: proxy, nodePort: 30501}]
---
apiVersion: v1
kind: Pod
metadata:
  name: registry-peer
  namespace: default
  labels: {egress-gw-matrix: image-pull}
spec:
  hostNetwork: true
  nodeName: ${CP}
  tolerations: [{operator: Exists}]
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["private-registry", "${PUBLIC_IP}:443", "${EGRESS_IP}", "${REG_GOOD_CRED}", "/tls/server.crt", "/tls/server.key"]
      volumeMounts: [{name: tls, mountPath: /tls, readOnly: true}]
  volumes:
    - name: tls
      secret: {secretName: egress-reg-tls}
---
apiVersion: v1
kind: Pod
metadata:
  name: api-registry-probe
  namespace: bex-system
  labels: {egress-gw-matrix: image-pull, app.kubernetes.io/name: bex-api}
spec:
  serviceAccountName: bex-api
  nodeName: ${TENANT_NODE}
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["idle"]
      volumeMounts: [{name: ca, mountPath: /ca, readOnly: true}]
  volumes:
    - name: ca
      configMap: {name: egress-reg-ca}
YAML
} | k apply -f - >/dev/null

k -n bex-system rollout status deployment/bex-image-pull-proxy --timeout=2m >/dev/null
k -n default wait pod/registry-peer --for=condition=Ready --timeout=2m >/dev/null
k -n bex-system wait pod/api-registry-probe --for=condition=Ready --timeout=2m >/dev/null

# Wait until registry-peer is listening on 8.8.8.8:443.
for _ in $(seq 1 30); do
  if k -n default logs registry-peer 2>/dev/null | grep -q "^READY "; then
    break
  fi
  sleep 1
done
k -n default logs registry-peer | grep -q "^READY " || fail "registry-peer did not report READY"

# Configure $TENANT_NODE containerd with the test CA cert and t003's exact
# /run/systemd/system/containerd.service.d/30-bex-image-proxy.conf once
# NodePort 127.0.0.1:30501/readyz answers 200 OK.
docker exec "$TENANT_NODE" bash -euo pipefail -c '
  until curl -fsS --connect-timeout 2 --max-time 3 http://127.0.0.1:30501/readyz >/dev/null 2>&1; do
    sleep 0.5
  done
  mkdir -p /etc/containerd/certs.d/'"$PUBLIC_IP"' /run/systemd/system/containerd.service.d
'
docker cp "$REG_CERT_DIR/ca.crt" "${TENANT_NODE}:/etc/containerd/certs.d/${PUBLIC_IP}/ca.crt"
docker exec "$TENANT_NODE" bash -euo pipefail -c '
  cat >/etc/containerd/certs.d/'"$PUBLIC_IP"'/hosts.toml <<EOF
server = "https://'"$PUBLIC_IP"'"
[host."https://'"$PUBLIC_IP"'"]
  ca = "/etc/containerd/certs.d/'"$PUBLIC_IP"'/ca.crt"
  capabilities = ["pull", "resolve"]
EOF
  if ! grep -q '\''config_path = "/etc/containerd/certs.d"'\'' /etc/containerd/config.toml; then
    sed -i -E '\''/^[[:space:]]*\[plugins\..*cri.*\.registry\]$/,/^[[:space:]]*\[/ s#^([[:space:]]*)config_path =.*#\1config_path = "/etc/containerd/certs.d"#'\'' /etc/containerd/config.toml
  fi
  cat >/run/systemd/system/containerd.service.d/30-bex-image-proxy.conf <<EOF
[Service]
Environment="HTTPS_PROXY=http://127.0.0.1:30501"
Environment="NO_PROXY=127.0.0.1,localhost,::1,10.0.0.0/8,172.16.0.0/12,192.168.0.0/16,100.64.0.0/10,169.254.0.0/16,zot.bex-registry.svc,zot.local,.svc,.cluster.local"
EOF
  systemctl daemon-reload
  systemctl restart containerd
  systemctl show -p Environment containerd | grep -q "HTTPS_PROXY=http://127.0.0.1:30501"
'
rm -rf -- "$REG_CERT_DIR"
printf 'ok: tenant-node containerd activated HTTPS_PROXY=http://127.0.0.1:30501 after /readyz\n'

# 1. Positive kubelet pull: valid imagePullSecret from allowlisted private registry.
k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: private-pull-ok
  namespace: default
  labels: {egress-gw-matrix: image-pull, app.bex.co/workspace: tea-gw-matrix}
spec:
  nodeName: ${TENANT_NODE}
  restartPolicy: Never
  imagePullSecrets: [{name: tenant-reg-good}]
  containers:
    - name: app
      image: ${PUBLIC_IP}/acme/private-app:v1
      imagePullPolicy: Always
      args: ["source-client", "${PUBLIC_IP}:${SOURCE_PORT}"]
YAML
k -n default wait pod/private-pull-ok --for=jsonpath='{.status.phase}'=Succeeded --timeout=2m >/dev/null
reg_logs=$(k -n default logs registry-peer)
grep -qE "ALLOW ${EGRESS_IP} (HEAD|GET) /v2/acme/private-app/manifests/v1" <<<"$reg_logs" || fail "registry-peer did not log ALLOW from ${EGRESS_IP} for manifest"
grep -q "ALLOW ${EGRESS_IP} GET /v2/acme/private-app/manifests/sha256:" <<<"$reg_logs" || fail "registry-peer did not log ALLOW from ${EGRESS_IP} for manifest digest"
grep -q "ALLOW ${EGRESS_IP} GET /v2/acme/private-app/blobs/" <<<"$reg_logs" || fail "registry-peer did not log ALLOW from ${EGRESS_IP} for blobs"
printf 'ok: tenant pod pulled allowlisted private image with valid imagePullSecret via %s\n' "$EGRESS_IP"

# 2. ADR022 isolation negative tests: missing secret and wrong-tenant secret
#    must both fail with ErrImagePull / ImagePullBackOff (zero shared cache or
#    credential leak).
wait_pull_refused() {
  local pod=$1 reason=""
  for _ in $(seq 1 45); do
    reason=$(k -n default get pod "$pod" -o jsonpath='{.status.containerStatuses[0].state.waiting.reason}' 2>/dev/null || true)
    [[ "$reason" == "ErrImagePull" || "$reason" == "ImagePullBackOff" ]] && return 0
    sleep 1
  done
  fail "$pod waiting reason='${reason}', want ErrImagePull or ImagePullBackOff"
}

k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: private-pull-noauth
  namespace: default
  labels: {egress-gw-matrix: image-pull, app.bex.co/workspace: tea-gw-matrix}
spec:
  nodeName: ${TENANT_NODE}
  restartPolicy: Never
  containers:
    - name: app
      image: ${PUBLIC_IP}/acme/private-app:v1
      imagePullPolicy: Always
      args: ["idle"]
---
apiVersion: v1
kind: Pod
metadata:
  name: private-pull-badauth
  namespace: default
  labels: {egress-gw-matrix: image-pull, app.bex.co/workspace: tea-gw-matrix}
spec:
  nodeName: ${TENANT_NODE}
  restartPolicy: Never
  imagePullSecrets: [{name: tenant-reg-bad}]
  containers:
    - name: app
      image: ${PUBLIC_IP}/acme/private-app:v1
      imagePullPolicy: Always
      args: ["idle"]
YAML
wait_pull_refused private-pull-noauth
wait_pull_refused private-pull-badauth
reg_logs=$(k -n default logs registry-peer)
grep -q "CHALLENGE ${EGRESS_IP} " <<<"$reg_logs" || fail "registry-peer did not challenge unauthenticated pull from ${EGRESS_IP}"
grep -q "DENY_AUTH ${EGRESS_IP} " <<<"$reg_logs" || fail "registry-peer did not deny wrong-tenant pull from ${EGRESS_IP}"
k -n default delete pod private-pull-noauth private-pull-badauth --ignore-not-found --wait=false >/dev/null
printf 'ok: missing and wrong-tenant imagePullSecrets were refused (ADR022 credential isolation)\n'

# 3. Control-plane metadata check (t004): bex-api succeeds via ClusterIP proxy
#    from $EGRESS_IP and is refused 403 when dialing directly without the proxy.
k -n bex-system exec api-registry-probe -- /egress-fixture registry-check \
  "https://${PUBLIC_IP}/v2/acme/private-app/manifests/v1" "${REG_GOOD_CRED}" /ca/ca.crt \
  "http://bex-image-pull-proxy.bex-system.svc.cluster.local:3128" >/dev/null \
  || fail "bex-api metadata check through bex-image-pull-proxy failed"
if k -n bex-system exec api-registry-probe -- /egress-fixture registry-check \
  "https://${PUBLIC_IP}/v2/acme/private-app/manifests/v1" "${REG_GOOD_CRED}" /ca/ca.crt >/dev/null 2>&1; then
  fail "direct non-proxied bex-api metadata check unexpectedly succeeded against IP-allowlisted registry"
fi
reg_logs=$(k -n default logs registry-peer)
grep -q "DENY_IP ${TENANT_IP} " <<<"$reg_logs" || fail "registry-peer did not log DENY_IP for direct platform probe from ${TENANT_IP}"
printf 'ok: control-plane metadata check succeeds via proxy (%s) and fails direct (%s)\n' "$EGRESS_IP" "$TENANT_IP"

# 4. Non-bypass proof: scaling the proxy to 0 causes even a valid-secret pull
#    (imagePullPolicy: Always) to fail, proving pulls truly traverse the proxy
#    rather than bypassing it or succeeding from a local cache.
k -n bex-system scale deployment/bex-image-pull-proxy --replicas=0 >/dev/null
for _ in $(seq 1 30); do
  [[ "$(k -n bex-system get pods -l app.bex.co/component=image-pull-proxy -o name | wc -l | tr -d ' ')" == 0 ]] && break
  sleep 1
done
k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: private-pull-proxy-down
  namespace: default
  labels: {egress-gw-matrix: image-pull, app.bex.co/workspace: tea-gw-matrix}
spec:
  nodeName: ${TENANT_NODE}
  restartPolicy: Never
  imagePullSecrets: [{name: tenant-reg-good}]
  containers:
    - name: app
      image: ${PUBLIC_IP}/acme/private-app:v1
      imagePullPolicy: Always
      args: ["idle"]
YAML
wait_pull_refused private-pull-proxy-down
k -n default delete pod private-pull-proxy-down --ignore-not-found --wait=false >/dev/null
k -n bex-system scale deployment/bex-image-pull-proxy --replicas=1 >/dev/null
k -n bex-system rollout status deployment/bex-image-pull-proxy --timeout=2m >/dev/null
printf 'ok: stopping bex-image-pull-proxy fails a valid-secret pull (no proxy bypass)\n'

# 5. Non-regression: platform pod without workspace label still keeps $TENANT_IP.
platform_source_after=$(source_of platform-client "$SOURCE_PORT")
[[ "$platform_source_after" == "$TENANT_IP" ]] || fail "platform pod after proxy setup left from '${platform_source_after}', want ${TENANT_IP}"
printf 'ok: unrelated platform pod still keeps its node IP (%s)\n' "$TENANT_IP"

printf 'egress gateway matrix: ok\n'
