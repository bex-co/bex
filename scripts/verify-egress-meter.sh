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

# Isolated, non-casual live traffic matrix for outbound-bandwidth accounting.
# It creates a three-node Cilium 1.20.5 kind cluster unless REUSE_CLUSTER=1,
# runs every included and excluded byte path, then exercises source resets.
# Its last stage holds each outbound connection cap Render documents
# (render.com/docs/outbound-connections, w41/m8): 3,000 for a paid instance,
# 800 for a Free one, 4,096 for an allow-all sandbox and 1,024 for an
# allow-list one, the private network uncounted, and two allow-list sandboxes
# on one node each hold their own 1,024 at once through the node's Envoy
# (w41/019); then it turns the caps off (BEX_EGRESS_CONNECTION_CAPS=off) and
# the same Pods go past every number.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
CLUSTER_NAME=${CLUSTER_NAME:-bex-egress-matrix}
CONTEXT="kind-${CLUSTER_NAME}"
# The cluster's kubeconfig stays out of the user's ~/.kube/config (why:
# scripts/kind-kubeconfig-validate.sh); KEEP_CLUSTER and REUSE_CLUSTER find it here.
export KUBECONFIG="${BEX_KIND_KUBECONFIG:-${XDG_CACHE_HOME:-$HOME/.cache}/bex-kind/${CLUSTER_NAME}.kubeconfig}"
mkdir -p "$(dirname "$KUBECONFIG")"
KEEP_CLUSTER=${KEEP_CLUSTER:-0}
REUSE_CLUSTER=${REUSE_CLUSTER:-0}
OPERATOR_IMAGE="bex/operator:egress-matrix"
FIXTURE_IMAGE="bex/egress-fixture:matrix"
# Route one real-public address entirely inside the disposable Docker network.
# Documentation/benchmark ranges are deliberately excluded by the meter.
PUBLIC_IP=8.8.8.8
PUBLIC_PORT=18000
PIDS=()
CREATED_CLUSTER=0

cleanup() {
  for pid in "${PIDS[@]:-}"; do
    kill "$pid" >/dev/null 2>&1 || true
  done
  if [[ "$CREATED_CLUSTER" == 1 && "$KEEP_CLUSTER" != 1 ]]; then
    kind delete cluster --name "$CLUSTER_NAME" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

for command in docker kind kubectl helm curl awk go python3; do
  command -v "$command" >/dev/null || {
    printf 'required command not found: %s\n' "$command" >&2
    exit 1
  }
done

wait_http() {
  local url=$1
  for _ in $(seq 1 60); do
    if curl -fsS --max-time 2 "$url" >/dev/null 2>&1; then
      return
    fi
    sleep 1
  done
  printf 'timed out waiting for %s\n' "$url" >&2
  return 1
}

metric_value() {
  local url=$1 metric=$2 needle=${3:-}
  curl -fsS "$url" | awk -v metric="$metric" -v needle="$needle" '
    index($0, metric) == 1 && index($0, needle) > 0 && $1 !~ /^#/ { sum += $NF; found = 1 }
    END { if (found) print sum; else print 0 }
  '
}

source_instance() {
  curl -fsS "$1" | awk '
    /^bex_egress_meter_healthy\{/ {
      line = $0
      sub(/^.*source_instance="/, "", line)
      sub(/".*$/, "", line)
      print line
      exit
    }
  '
}

wait_metric() {
  local url=$1 metric=$2 needle=$3 expected=${4:-}
  local value
  for _ in $(seq 1 60); do
    value=$(metric_value "$url" "$metric" "$needle" 2>/dev/null || true)
    if [[ -n "$value" && ( -z "$expected" || "$value" == "$expected" ) ]]; then
      printf '%s\n' "$value"
      return
    fi
    sleep 1
  done
  printf 'timed out waiting for metric %s %s expected=%s\n' "$metric" "$needle" "$expected" >&2
  return 1
}

wait_positive_metric() {
  local url=$1 metric=$2 needle=$3
  local value
  for _ in $(seq 1 60); do
    value=$(metric_value "$url" "$metric" "$needle" 2>/dev/null || true)
    if [[ -n "$value" ]] && awk -v value="$value" 'BEGIN { exit !(value > 0) }'; then
      printf '%s\n' "$value"
      return
    fi
    sleep 1
  done
  printf 'timed out waiting for positive metric %s %s\n' "$metric" "$needle" >&2
  return 1
}

assert_equal() {
  local label=$1 actual=$2 expected=$3
  awk -v a="$actual" -v e="$expected" 'BEGIN { exit !(a == e) }' || {
    printf '%s: got %s, want %s\n' "$label" "$actual" "$expected" >&2
    exit 1
  }
}

assert_between() {
  local label=$1 actual=$2 minimum=$3 maximum=$4
  awk -v a="$actual" -v lo="$minimum" -v hi="$maximum" 'BEGIN { exit !(a >= lo && a <= hi) }' || {
    printf '%s: got %s, want [%s,%s]\n' "$label" "$actual" "$minimum" "$maximum" >&2
    exit 1
  }
}

start_forward() {
  local namespace=$1 resource=$2
  shift 2
  local log="/tmp/${CLUSTER_NAME}-port-forward-${#PIDS[@]}.log" pid
  for _ in $(seq 1 30); do
    kubectl --context "$CONTEXT" -n "$namespace" port-forward "$resource" "$@" >"$log" 2>&1 &
    pid=$!
    sleep 1
    if kill -0 "$pid" >/dev/null 2>&1; then
      PIDS+=("$pid")
      return
    fi
  done
  printf 'failed to establish port-forward for %s/%s: ' "$namespace" "$resource" >&2
  tail -1 "$log" >&2
  return 1
}

if ! kubectl config get-contexts "$CONTEXT" >/dev/null 2>&1; then
  [[ "$REUSE_CLUSTER" != 1 ]] || {
    printf 'REUSE_CLUSTER=1 but context %s does not exist\n' "$CONTEXT" >&2
    exit 1
  }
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
  API_IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "${CLUSTER_NAME}-control-plane")
  helm repo add cilium https://helm.cilium.io/ --force-update >/dev/null
  helm repo update cilium >/dev/null
  # envoy.clusterMaxConnections and envoy.rollOutPods are production's
  # (.github/workflows/app-cluster.yml, w41/019): each node's Envoy lets the
  # allow-list sandboxes it SNI-checks hold 16,384 between them, not 1,024.
  helm --kube-context "$CONTEXT" upgrade --install cilium cilium/cilium \
    --namespace kube-system --version 1.20.5 \
    --set "k8sServiceHost=${API_IP}" --set k8sServicePort=6443 \
    --set kubeProxyReplacement=true --set ipam.mode=kubernetes \
    --set routingMode=tunnel --set tunnelProtocol=vxlan \
    --set encryption.enabled=true --set encryption.type=wireguard \
    --set bpf.hostLegacyRouting=true --set envoyConfig.enabled=true \
    --set envoy.clusterMaxConnections=16384 --set envoy.rollOutPods=true \
    --set operator.replicas=1 --wait --timeout 10m
  kubectl --context "$CONTEXT" wait node --all --for=condition=Ready --timeout=5m
fi

# REUSE_CLUSTER is intentionally supported for development, but it must not
# weaken the production-equivalent netfilter path selected by this matrix. A
# desktop VM restart can also reassign the kind control-plane IP, so refresh
# the explicit kube-proxy-free API endpoint on every reuse.
API_IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "${CLUSTER_NAME}-control-plane")
helm repo add cilium https://helm.cilium.io/ --force-update >/dev/null
helm --kube-context "$CONTEXT" upgrade cilium cilium/cilium \
  --namespace kube-system --version 1.20.5 --reuse-values \
  --set "k8sServiceHost=${API_IP}" --set k8sServicePort=6443 \
  --set bpf.hostLegacyRouting=true \
  --set envoy.clusterMaxConnections=16384 --set envoy.rollOutPods=true --wait --timeout 10m
kubectl --context "$CONTEXT" wait node --all --for=condition=Ready --timeout=5m
kubectl --context "$CONTEXT" -n kube-system rollout status daemonset/cilium --timeout=5m
sleep 5

WORKER="${CLUSTER_NAME}-worker"
PLATFORM="${CLUSTER_NAME}-worker2"
kubectl --context "$CONTEXT" label node "$WORKER" meter-test-enabled=true --overwrite
kubectl --context "$CONTEXT" label node "$PLATFORM" bex.co/pool=platform --overwrite

docker build -t "$OPERATOR_IMAGE" "$ROOT/lego"
docker build -t "$FIXTURE_IMAGE" "$ROOT/scripts/fixtures/egress-matrix"
kind load docker-image --name "$CLUSTER_NAME" "$OPERATOR_IMAGE" "$FIXTURE_IMAGE"
go build -o "/tmp/${CLUSTER_NAME}-egress-fixture" "$ROOT/scripts/fixtures/egress-matrix/main.go"
CLIENT="/tmp/${CLUSTER_NAME}-egress-fixture"

kubectl --context "$CONTEXT" create namespace system --dry-run=client -o yaml | kubectl --context "$CONTEXT" apply -f -
kubectl --context "$CONTEXT" create namespace traefik --dry-run=client -o yaml | kubectl --context "$CONTEXT" apply -f -
kubectl --context "$CONTEXT" apply -f "$ROOT/lego/operator/config/crd/bases/app.bex.co_databases.yaml"
kubectl --context "$CONTEXT" apply -f "$ROOT/lego/operator/config/crd/bases/app.bex.co_keyvalues.yaml"
kubectl --context "$CONTEXT" apply -k "$ROOT/lego/operator/config/egress-meter"
kubectl --context "$CONTEXT" apply -k "$ROOT/lego/operator/config/pg-sni-proxy"
# The regional TLS Certificate (w22/m822) needs cert-manager, which this
# cluster does not run; the proxy mounts its Secret as optional.
kubectl --context "$CONTEXT" kustomize "$ROOT/lego/operator/config/kv-sni-proxy" \
  | python3 -I -c 'import re, sys; docs = re.split(r"(?m)^---\s*$", sys.stdin.read()); print("\n---\n".join(d for d in docs if not re.search(r"(?m)^kind: Certificate\s*$", d)))' \
  | kubectl --context "$CONTEXT" apply -f -
kubectl --context "$CONTEXT" -n system set image daemonset/egress-meter "egress-meter=${OPERATOR_IMAGE}"
kubectl --context "$CONTEXT" -n system set image daemonset/pg-sni-proxy "pg-sni-proxy=${OPERATOR_IMAGE}"
kubectl --context "$CONTEXT" -n system set image daemonset/kv-sni-proxy "kv-sni-proxy=${OPERATOR_IMAGE}"
# The meter listens on its node's internal address; the port-forwards below dial
# localhost, so here it listens on every address.
kubectl --context "$CONTEXT" -n system patch daemonset egress-meter --type=strategic -p \
  '{"spec":{"template":{"spec":{"nodeSelector":{"meter-test-enabled":"true"},"containers":[{"name":"egress-meter","imagePullPolicy":"IfNotPresent","env":[{"name":"BEX_EGRESS_METRICS_ADDR","value":":9091"}]}]}}}}'
kubectl --context "$CONTEXT" -n system patch daemonset pg-sni-proxy --type=strategic -p \
  '{"spec":{"template":{"spec":{"containers":[{"name":"pg-sni-proxy","imagePullPolicy":"IfNotPresent"}]}}}}'
kubectl --context "$CONTEXT" -n system patch daemonset kv-sni-proxy --type=strategic -p \
  '{"spec":{"template":{"spec":{"containers":[{"name":"kv-sni-proxy","imagePullPolicy":"IfNotPresent"}]}}}}'

kubectl --context "$CONTEXT" apply -k "$ROOT/deploy/gitops/charts/traefik-plugins"
helm repo add traefik https://traefik.github.io/charts >/dev/null
helm repo update traefik >/dev/null
if [[ "$REUSE_CLUSTER" == 1 ]]; then
  # A developer may previously have patched this singleton host-port
  # Deployment. Recreate it so Helm owns the strategy field for this run.
  kubectl --context "$CONTEXT" -n traefik delete deployment traefik --ignore-not-found --wait=true
fi
helm --kube-context "$CONTEXT" upgrade --install traefik traefik/traefik \
  --namespace traefik --version 41.0.0 \
  -f "$ROOT/deploy/gitops/base/values/traefik.values.yaml" --wait --timeout 10m

PLATFORM_IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$PLATFORM")
docker exec "$PLATFORM" ip address add "${PUBLIC_IP}/32" dev eth0 2>/dev/null || true
docker exec "$WORKER" ip route replace "${PUBLIC_IP}/32" via "$PLATFORM_IP" dev eth0

# The named Pods are intentionally immutable fixtures. Removing them makes a
# REUSE_CLUSTER development run as deterministic as a fresh CI cluster.
kubectl --context "$CONTEXT" -n default delete pod \
  public-egress-server direct-client dropped-client private-server \
  --ignore-not-found --wait=true
kubectl --context "$CONTEXT" -n default delete deployment \
  datastore-egress-fixtures ws-egress-fixture --ignore-not-found --wait=true
kubectl --context "$CONTEXT" -n system delete pod \
  -l 'app.bex.co/component in (pg-sni-proxy,kv-sni-proxy)' --wait=true

kubectl --context "$CONTEXT" apply -f - <<YAML
apiVersion: apps/v1
kind: Deployment
metadata: {name: datastore-egress-fixtures, namespace: default}
spec:
  replicas: 1
  selector: {matchLabels: {app: datastore-egress-fixtures}}
  template:
    metadata: {labels: {app: datastore-egress-fixtures}}
    spec:
      nodeName: ${WORKER}
      containers:
        - name: postgres
          image: ${FIXTURE_IMAGE}
          imagePullPolicy: IfNotPresent
          args: ["pg-server", ":5432"]
          ports: [{name: postgres, containerPort: 5432}]
          readinessProbe: {tcpSocket: {port: postgres}}
        - name: key-value
          image: ${FIXTURE_IMAGE}
          imagePullPolicy: IfNotPresent
          args: ["tls-server", ":6380"]
          ports: [{name: tls, containerPort: 6380}]
          readinessProbe: {tcpSocket: {port: tls}}
---
apiVersion: v1
kind: Service
metadata: {name: db-live-rw, namespace: default}
spec:
  selector: {app: datastore-egress-fixtures}
  ports: [{name: postgres, port: 5432, targetPort: postgres}]
---
apiVersion: v1
kind: Service
metadata: {name: kv-live, namespace: default}
spec:
  selector: {app: datastore-egress-fixtures}
  ports: [{name: tls, port: 6380, targetPort: tls}]
---
apiVersion: app.bex.co/v1alpha1
kind: Database
metadata: {name: db-live, namespace: default}
spec:
  name: db-live
  public: true
  ipAllowList: [{cidr: 192.0.2.0/24}]
---
apiVersion: app.bex.co/v1alpha1
kind: KeyValue
metadata: {name: kv-live, namespace: default}
spec:
  name: kv-live
  public: true
  ipAllowList: [{cidr: 192.0.2.0/24}]
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: ws-egress-fixture, namespace: default}
spec:
  replicas: 1
  selector: {matchLabels: {app: ws-egress-fixture}}
  template:
    metadata:
      labels:
        app: ws-egress-fixture
        app.bex.co/app: ws-egress-fixture
        bex.co/app-id: srv-live-ws
    spec:
      nodeName: ${WORKER}
      containers:
        - name: fixture
          image: ${FIXTURE_IMAGE}
          imagePullPolicy: IfNotPresent
          args: ["ws-server", ":8080"]
          ports: [{name: http, containerPort: 8080}]
          readinessProbe: {httpGet: {path: /healthz, port: http}}
---
apiVersion: v1
kind: Service
metadata: {name: ws-egress-fixture, namespace: default}
spec:
  selector: {app: ws-egress-fixture}
  ports: [{port: 80, targetPort: http}]
---
apiVersion: traefik.io/v1alpha1
kind: Middleware
metadata: {name: ws-egress-meter, namespace: default}
spec:
  plugin:
    bexWebsocketEgress: {appId: srv-live-ws, metricsAddr: ":9101"}
---
apiVersion: networking.k8s.io/v1
kind: Ingress
metadata:
  name: ws-egress-fixture
  namespace: default
  annotations:
    traefik.ingress.kubernetes.io/router.middlewares: default-ws-egress-meter@kubernetescrd
spec:
  ingressClassName: traefik
  rules:
    - host: ws.test
      http:
        paths:
          - path: /
            pathType: Prefix
            backend:
              service: {name: ws-egress-fixture, port: {number: 80}}
---
apiVersion: v1
kind: Pod
metadata:
  name: public-egress-server
  namespace: default
spec:
  hostNetwork: true
  nodeName: ${PLATFORM}
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["public-server", "${PUBLIC_IP}:${PUBLIC_PORT}"]
---
apiVersion: v1
kind: Pod
metadata:
  name: direct-client
  namespace: default
  labels:
    meter-case: allowed
    app.bex.co/app: direct-client
    bex.co/app-id: srv-live-direct
spec:
  nodeName: ${WORKER}
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["idle"]
---
apiVersion: v1
kind: Pod
metadata:
  name: dropped-client
  namespace: default
  labels:
    meter-case: dropped
    app.bex.co/app: dropped-client
    bex.co/app-id: srv-live-dropped
spec:
  nodeName: ${WORKER}
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["idle"]
---
apiVersion: v1
kind: Pod
metadata: {name: private-server, namespace: default, labels: {app: private-server}}
spec:
  nodeName: ${PLATFORM}
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["public-server", ":18000"]
---
apiVersion: v1
kind: Service
metadata: {name: private-server, namespace: default}
spec:
  selector: {app: private-server}
  ports: [{port: 18000, targetPort: 18000}]
---
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata: {name: drop-public-egress, namespace: default}
spec:
  podSelector: {matchLabels: {meter-case: dropped}}
  policyTypes: [Egress]
  egress: []
YAML

# The public proxy deliberately follows the operator-published status host, not
# spec.public alone. This mirrors the fail-closed production handoff after the
# TLS Certificate and backend port have reconciled.
kubectl --context "$CONTEXT" -n default patch keyvalues.app.bex.co kv-live \
  --subresource=status --type=merge \
  -p '{"status":{"externalHost":"kv-live.kv.bex.co"}}'

kubectl --context "$CONTEXT" -n default rollout status deployment/datastore-egress-fixtures --timeout=3m
kubectl --context "$CONTEXT" -n default rollout status deployment/ws-egress-fixture --timeout=3m
kubectl --context "$CONTEXT" -n default wait pod/direct-client pod/dropped-client pod/private-server pod/public-egress-server --for=condition=Ready --timeout=3m
kubectl --context "$CONTEXT" -n system rollout status daemonset/egress-meter --timeout=3m
kubectl --context "$CONTEXT" -n system rollout status daemonset/pg-sni-proxy --timeout=3m
kubectl --context "$CONTEXT" -n system rollout status daemonset/kv-sni-proxy --timeout=3m

# A Ready Pod can briefly precede Cilium's policy regeneration. Confirm the
# selected endpoint has realized egress enforcement before proving that denied
# packets never reach the post-policy meter hook.
CILIUM_POD=$(kubectl --context "$CONTEXT" -n kube-system get pod -l k8s-app=cilium --field-selector "spec.nodeName=${WORKER}" -o jsonpath='{.items[0].metadata.name}')
DROPPED_ENDPOINT=$(kubectl --context "$CONTEXT" -n default get ciliumendpoint dropped-client -o jsonpath='{.status.id}')
for _ in $(seq 1 60); do
  if kubectl --context "$CONTEXT" -n kube-system exec "$CILIUM_POD" -- cilium-dbg endpoint get "$DROPPED_ENDPOINT" 2>/dev/null | grep -q '"policy-enabled": "egress"'; then
    break
  fi
  sleep 1
done
kubectl --context "$CONTEXT" -n kube-system exec "$CILIUM_POD" -- cilium-dbg endpoint get "$DROPPED_ENDPOINT" 2>/dev/null | grep -q '"policy-enabled": "egress"' || {
  printf 'timed out waiting for Cilium egress policy on dropped-client\n' >&2
  exit 1
}

METER_POD=$(kubectl --context "$CONTEXT" -n system get pod -l app.bex.co/component=egress-meter --field-selector "spec.nodeName=${WORKER}" -o jsonpath='{.items[0].metadata.name}')
start_forward system "pod/${METER_POD}" 19091:9091
start_forward traefik deployment/traefik 18080:80 19100:9100 19101:9101
start_forward system service/pg-sni-proxy 15432:5432 19092:9092
start_forward system service/kv-sni-proxy 16379:6379 19093:9093
wait_http http://127.0.0.1:19091/metrics
wait_http http://127.0.0.1:19100/metrics
wait_http http://127.0.0.1:19092/metrics
wait_http http://127.0.0.1:19093/metrics

DIRECT_METRIC=bex_app_direct_egress_bytes_total
direct_before=$(wait_metric http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
kubectl --context "$CONTEXT" exec direct-client -- /egress-fixture direct-client udp "${PUBLIC_IP}:${PUBLIC_PORT}" 512 128
direct_udp=$(metric_value http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
udp_delta=$(awk -v a="$direct_udp" -v b="$direct_before" 'BEGIN { print a-b }')
assert_equal direct_udp_delta "$udp_delta" 544
kubectl --context "$CONTEXT" exec direct-client -- /egress-fixture direct-client tcp "${PUBLIC_IP}:${PUBLIC_PORT}" 4096 1024
direct_tcp=$(metric_value http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
tcp_delta=$(awk -v a="$direct_tcp" -v b="$direct_udp" 'BEGIN { print a-b }')
assert_between direct_tcp_delta "$tcp_delta" 4104 6500

private_before=$direct_tcp
kubectl --context "$CONTEXT" exec direct-client -- /egress-fixture direct-client tcp private-server.default.svc.cluster.local:18000 2048 512
private_after=$(metric_value http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
assert_equal private_and_cluster_dns_delta "$private_after" "$private_before"
dropped_before=$(metric_value http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-dropped"')
if kubectl --context "$CONTEXT" exec dropped-client -- /egress-fixture direct-client udp "${PUBLIC_IP}:${PUBLIC_PORT}" 512 128; then
  printf 'Cilium-denied UDP unexpectedly completed\n' >&2
  exit 1
fi
dropped=$(metric_value http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-dropped"')
assert_equal dropped_delta "$dropped" "$dropped_before"

# Plain HTTP lands on the web entrypoint's split router (`web-<key>`): both
# entrypoints carry http.middlewares, so Traefik renames per entrypoint
# (core.TraefikRouterNamesForIngress; block-eden-mono w1/069).
http_before=$(metric_value http://127.0.0.1:19100/metrics traefik_router_responses_bytes_total 'router="web-default-ws-egress-fixture-ws-test@kubernetes"')
curl -fsS -H 'Host: ws.test' 'http://127.0.0.1:18080/bytes?n=4096' >/dev/null
http_after=$(metric_value http://127.0.0.1:19100/metrics traefik_router_responses_bytes_total 'router="web-default-ws-egress-fixture-ws-test@kubernetes"')
http_delta=$(awk -v a="$http_after" -v b="$http_before" 'BEGIN { print a-b }')
assert_equal http_router_delta "$http_delta" 4096
"$CLIENT" ws-client 127.0.0.1:18080 ws.test 2048 4096
ws_value=$(wait_positive_metric http://127.0.0.1:19101/metrics bex_websocket_egress_bytes_total 'app_id="srv-live-ws"')
assert_equal websocket_downstream_wire "$ws_value" 4100
ws_direct=$(metric_value http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-ws"')
assert_equal websocket_private_backend_hop "$ws_direct" 0

pg_before=$(metric_value http://127.0.0.1:19092/metrics bex_pg_proxy_egress_bytes_total 'resource_id="db-live"')
kv_before=$(metric_value http://127.0.0.1:19093/metrics bex_kv_proxy_egress_bytes_total 'resource_id="kv-live"')
if "$CLIENT" pg-client 127.0.0.1:15432 db-live.db.bex.co 65536 4096; then
  printf 'Postgres allowlist denial unexpectedly completed\n' >&2
  exit 1
fi
if "$CLIENT" tls-client 127.0.0.1:16379 kv-live.kv.bex.co 65536 4096; then
  printf 'Key Value allowlist denial unexpectedly completed\n' >&2
  exit 1
fi
assert_equal denied_postgres_delta "$(metric_value http://127.0.0.1:19092/metrics bex_pg_proxy_egress_bytes_total 'resource_id="db-live"')" "$pg_before"
assert_equal denied_key_value_delta "$(metric_value http://127.0.0.1:19093/metrics bex_kv_proxy_egress_bytes_total 'resource_id="kv-live"')" "$kv_before"
kubectl --context "$CONTEXT" patch database db-live --type=merge -p '{"spec":{"ipAllowList":[]}}'
kubectl --context "$CONTEXT" patch keyvalue kv-live --type=merge -p '{"spec":{"ipAllowList":[]}}'
sleep 2
"$CLIENT" pg-client 127.0.0.1:15432 db-live.db.bex.co 65536 4096
"$CLIENT" tls-client 127.0.0.1:16379 kv-live.kv.bex.co 65536 4096
pg_value=$(wait_positive_metric http://127.0.0.1:19092/metrics bex_pg_proxy_egress_bytes_total 'resource_id="db-live"')
kv_value=$(wait_positive_metric http://127.0.0.1:19093/metrics bex_kv_proxy_egress_bytes_total 'resource_id="kv-live"')
assert_between postgres_downstream_wire "$pg_value" 4096 12000
assert_between key_value_downstream_wire "$kv_value" 4096 12000

# Churn the App Pod, then prove the stable resource counter continues instead
# of following the deleted Pod UID or a potentially reused Pod IP.
pod_churn_before=$(metric_value http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
kubectl --context "$CONTEXT" delete pod direct-client --wait=true
kubectl --context "$CONTEXT" apply -f - <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: direct-client
  namespace: default
  labels:
    meter-case: allowed
    app.bex.co/app: direct-client
    bex.co/app-id: srv-live-direct
spec:
  nodeName: ${WORKER}
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["idle"]
YAML
kubectl --context "$CONTEXT" wait pod/direct-client --for=condition=Ready --timeout=2m
# The exporter deliberately reconciles Pod UID/IP attribution every five
# seconds. Do not send the first packet from the replacement into that bounded
# observation gap.
sleep 6
pod_churn_retained=$(wait_metric http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
assert_equal pod_churn_retained "$pod_churn_retained" "$pod_churn_before"
kubectl --context "$CONTEXT" exec direct-client -- /egress-fixture direct-client udp "${PUBLIC_IP}:${PUBLIC_PORT}" 512 128
pod_churn_after=$(metric_value http://127.0.0.1:19091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
assert_equal pod_churn_increment "$pod_churn_after" "$(awk -v a="$pod_churn_before" 'BEGIN { print a+544 }')"

source_before=$(source_instance http://127.0.0.1:19091/metrics)
counter_before_restart=$pod_churn_after
kubectl --context "$CONTEXT" -n system delete pod "$METER_POD" --wait=true
sleep 2
kill "${PIDS[0]}" >/dev/null 2>&1 || true
METER_POD=$(kubectl --context "$CONTEXT" -n system get pod -l app.bex.co/component=egress-meter --field-selector "spec.nodeName=${WORKER}" -o jsonpath='{.items[0].metadata.name}')
kubectl --context "$CONTEXT" -n system wait "pod/${METER_POD}" --for=condition=Ready --timeout=2m
start_forward system "pod/${METER_POD}" 29091:9091
wait_http http://127.0.0.1:29091/metrics
source_after=$(source_instance http://127.0.0.1:29091/metrics)
assert_equal process_restart_source_instance "$source_after" "$source_before"
assert_equal process_restart_counter "$(metric_value http://127.0.0.1:29091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')" "$counter_before_restart"
loss_events_before=$(metric_value http://127.0.0.1:29091/metrics bex_egress_meter_counter_loss_events_total 'node=')

# Stop the node meter, remove only its pinned maps/links, and restart. The
# node-local checkpoint must restore the prior monotonic resource counter.
kubectl --context "$CONTEXT" label node "$WORKER" meter-test-enabled-
kubectl --context "$CONTEXT" -n system wait --for=delete "pod/${METER_POD}" --timeout=2m
docker exec "$WORKER" rm -rf /sys/fs/bpf/bex-egress-meter
kubectl --context "$CONTEXT" label node "$WORKER" meter-test-enabled=true
kubectl --context "$CONTEXT" -n system rollout status daemonset/egress-meter --timeout=3m
METER_POD=$(kubectl --context "$CONTEXT" -n system get pod -l app.bex.co/component=egress-meter --field-selector "spec.nodeName=${WORKER}" -o jsonpath='{.items[0].metadata.name}')
start_forward system "pod/${METER_POD}" 39091:9091
wait_http http://127.0.0.1:39091/metrics
assert_equal map_reset_source_instance "$(source_instance http://127.0.0.1:39091/metrics)" "$source_before"
map_restored=$(metric_value http://127.0.0.1:39091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
assert_between map_reset_restored_counter "$map_restored" 1 "$counter_before_restart"
reset_gap=$(awk -v before="$counter_before_restart" -v restored="$map_restored" 'BEGIN { print before-restored }')
loss_events=$(metric_value http://127.0.0.1:39091/metrics bex_egress_meter_counter_loss_events_total 'node=')
assert_equal map_reset_loss_signal "$loss_events" "$(awk -v before="$loss_events_before" 'BEGIN { print before+1 }')"
loss_time=$(metric_value http://127.0.0.1:39091/metrics bex_egress_meter_last_counter_loss_time_seconds 'node=')
assert_between map_reset_loss_timestamp "$loss_time" 1 9999999999

# A Docker-node restart models a tenant node reboot. The source identity and
# restored resource total remain node-persistent; readiness catches any attach
# delay while Cilium and bpffs return.
docker restart "$WORKER" >/dev/null
kubectl --context "$CONTEXT" wait "node/${WORKER}" --for=condition=Ready --timeout=5m
kubectl --context "$CONTEXT" -n kube-system wait pod -l k8s-app=cilium --for=condition=Ready --timeout=5m
kubectl --context "$CONTEXT" -n system rollout status daemonset/egress-meter --timeout=5m
METER_POD=$(kubectl --context "$CONTEXT" -n system get pod -l app.bex.co/component=egress-meter --field-selector "spec.nodeName=${WORKER}" -o jsonpath='{.items[0].metadata.name}')
kubectl --context "$CONTEXT" -n system wait "pod/${METER_POD}" --for=condition=Ready --timeout=5m
start_forward system "pod/${METER_POD}" 49091:9091
wait_http http://127.0.0.1:49091/readyz
assert_equal node_restart_source_instance "$(source_instance http://127.0.0.1:49091/metrics)" "$source_before"
node_counter=$(metric_value http://127.0.0.1:49091/metrics "$DIRECT_METRIC" 'app_id="srv-live-direct"')
assert_equal node_restart_counter "$node_counter" "$map_restored"
node_loss_events=$(metric_value http://127.0.0.1:49091/metrics bex_egress_meter_counter_loss_events_total 'node=')
assert_between node_restart_loss_events "$node_loss_events" "$loss_events" "$(awk -v before="$loss_events" 'BEGIN { print before+1 }')"
node_loss_time=$(metric_value http://127.0.0.1:49091/metrics bex_egress_meter_last_counter_loss_time_seconds 'node=')
assert_between node_restart_loss_timestamp "$node_loss_time" "$loss_time" 9999999999

# Outbound connection caps (w41/m8, ADR022 § Outbound connection caps). The
# control-plane node plays the internet on two more addresses (the platform
# node's Traefik owns :443 there), with a plain and TLS echo on 443 and
# CAP_PORT; CoreDNS names them for the allow-list sandboxes. Every allow-list
# sandbox outside a group on a node shares one cluster of that node's Envoy,
# which allows envoy.clusterMaxConnections connections: Cilium's default 1,024
# would refuse the second sandbox's first while the first holds 1,024, so the
# cluster runs production's 16,384 (w41/019) and each check shows the cap's
# own refusal.
CONTROL_PLANE="${CLUSTER_NAME}-control-plane"
CONTROL_PLANE_IP=$(docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$CONTROL_PLANE")
CAP_IP_A=9.9.9.9
CAP_IP_B=149.112.112.112
CAP_PORT=18002
CAP_NS=tea-capmatrix-sandbox
for ip in "$CAP_IP_A" "$CAP_IP_B"; do
  docker exec "$CONTROL_PLANE" ip address replace "${ip}/32" dev eth0
  docker exec "$WORKER" ip route replace "${ip}/32" via "$CONTROL_PLANE_IP" dev eth0
done
kubectl --context "$CONTEXT" -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}' >"/tmp/${CLUSTER_NAME}-Corefile"
python3 -I - "/tmp/${CLUSTER_NAME}-Corefile" "$CAP_IP_A cap-a.example.com" "$CAP_IP_B cap-b.example.com" <<'PY'
import sys
path, *entries = sys.argv[1:]
text = open(path).read()
if "connection-cap-matrix" not in text:
    block = "    hosts {  # connection-cap-matrix\n" + "".join(f"       {e}\n" for e in entries) + "       fallthrough\n    }\n"
    text = text.replace(".:53 {\n", ".:53 {\n" + block, 1)
    open(path, "w").write(text)
PY
kubectl --context "$CONTEXT" -n kube-system create configmap coredns --from-file=Corefile="/tmp/${CLUSTER_NAME}-Corefile" --dry-run=client -o yaml | kubectl --context "$CONTEXT" apply -f -
kubectl --context "$CONTEXT" -n kube-system rollout restart deployment/coredns
kubectl --context "$CONTEXT" -n kube-system rollout status deployment/coredns --timeout=3m

kubectl --context "$CONTEXT" -n default delete pod cap-server cap-paid cap-free --ignore-not-found --wait=true
kubectl --context "$CONTEXT" delete namespace "$CAP_NS" --ignore-not-found --wait=true
kubectl --context "$CONTEXT" apply -f - <<YAML
apiVersion: v1
kind: Pod
metadata: {name: cap-server, namespace: default}
spec:
  hostNetwork: true
  nodeName: ${CONTROL_PLANE}
  tolerations: [{operator: Exists}]
  containers:
    - name: fixture
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: ["cap-server", "${CAP_IP_A}:443", "${CAP_IP_A}:${CAP_PORT}", "${CAP_IP_B}:443"]
---
apiVersion: v1
kind: Pod
metadata:
  name: cap-paid
  namespace: default
  labels: {app.bex.co/app: cap-paid, bex.co/app-id: srv-cap-paid}
spec:
  nodeName: ${WORKER}
  containers:
    - {name: fixture, image: "${FIXTURE_IMAGE}", imagePullPolicy: IfNotPresent, args: ["idle"]}
---
apiVersion: v1
kind: Pod
metadata:
  name: cap-free
  namespace: default
  labels: {app.bex.co/app: cap-free, bex.co/app-id: srv-cap-free, app.bex.co/free-plan: "true"}
spec:
  nodeName: ${WORKER}
  containers:
    - {name: fixture, image: "${FIXTURE_IMAGE}", imagePullPolicy: IfNotPresent, args: ["idle"]}
---
apiVersion: v1
kind: Namespace
metadata: {name: ${CAP_NS}}
---
apiVersion: v1
kind: Pod
metadata:
  name: cap-sbx-all
  namespace: ${CAP_NS}
  labels: {bex.co/sandbox-id: sbx-capmatrixallowall, bex.co/egress: allow-all}
spec:
  nodeName: ${WORKER}
  containers:
    - {name: fixture, image: "${FIXTURE_IMAGE}", imagePullPolicy: IfNotPresent, args: ["idle"]}
---
apiVersion: v1
kind: Pod
metadata:
  name: cap-sbx-list
  namespace: ${CAP_NS}
  labels: {bex.co/sandbox-id: sbx-capmatrixallowlst, bex.co/egress: allow-list}
spec:
  nodeName: ${WORKER}
  containers:
    - {name: fixture, image: "${FIXTURE_IMAGE}", imagePullPolicy: IfNotPresent, args: ["idle"]}
---
apiVersion: v1
kind: Pod
metadata:
  name: cap-sbx-list2
  namespace: ${CAP_NS}
  labels: {bex.co/sandbox-id: sbx-capmatrixallowls2, bex.co/egress: allow-list}
spec:
  nodeName: ${WORKER}
  containers:
    - {name: fixture, image: "${FIXTURE_IMAGE}", imagePullPolicy: IfNotPresent, args: ["idle"]}
YAML
# The shape sessionegress.RenderSandboxPolicy gives an allow-list sandbox
# outside a group, one policy each: filtered DNS for, and TLS 443 with a
# matching SNI to, the listed names. Cilium's Envoy checks the SNI and opens
# the connection out from the sandbox's own address.
for sandbox in cap-sbx-list:sbx-capmatrixallowlst cap-sbx-list2:sbx-capmatrixallowls2; do
  kubectl --context "$CONTEXT" apply -f - <<YAML
apiVersion: cilium.io/v2
kind: CiliumNetworkPolicy
metadata: {name: ${sandbox%%:*}, namespace: ${CAP_NS}}
spec:
  endpointSelector: {matchLabels: {bex.co/sandbox-id: ${sandbox#*:}}}
  egress:
    - toEndpoints: [{matchLabels: {k8s:io.kubernetes.pod.namespace: kube-system, k8s:k8s-app: kube-dns}}]
      toPorts:
        - ports: [{port: "53", protocol: ANY}]
          rules: {dns: [{matchName: cap-a.example.com}, {matchName: cap-b.example.com}]}
    - toFQDNs: [{matchName: cap-a.example.com}, {matchName: cap-b.example.com}]
      toPorts:
        - ports: [{port: "443", protocol: TCP}]
          serverNames: [cap-a.example.com, cap-b.example.com]
YAML
done
kubectl --context "$CONTEXT" -n default wait pod/cap-server pod/cap-paid pod/cap-free --for=condition=Ready --timeout=3m
kubectl --context "$CONTEXT" -n "$CAP_NS" wait pod/cap-sbx-all pod/cap-sbx-list pod/cap-sbx-list2 --for=condition=Ready --timeout=3m
CAP_METRICS=http://127.0.0.1:49091/metrics
wait_metric "$CAP_METRICS" bex_egress_connection_cap_pods 'cap="800"' 1 >/dev/null
wait_metric "$CAP_METRICS" bex_egress_connection_cap_pods 'cap="4096"' 1 >/dev/null
wait_metric "$CAP_METRICS" bex_egress_connection_cap_pods 'cap="1024"' 2 >/dev/null
assert_equal connection_caps_healthy "$(metric_value "$CAP_METRICS" bex_egress_connection_cap_healthy 'node=')" 1

# cap_client <namespace> <pod> <fixture cap-client args...>: one run's JSON.
cap_client() {
  local namespace=$1 pod=$2
  shift 2
  kubectl --context "$CONTEXT" -n "$namespace" exec "$pod" -- /egress-fixture cap-client "$@"
}
# cap_check <label> <json> <python expression over r>
cap_check() {
  python3 -I -c 'import json, sys; r = json.loads(sys.argv[1]); sys.exit(0 if eval(sys.argv[2]) else 1)' "$2" "$3" || {
    printf '%s: %s\n' "$1" "$2" >&2
    exit 1
  }
  printf 'ok: %s %s\n' "$1" "$2"
}
# At its cap a Pod holds every connection and one of the next few (5% of the
# cap, at least 5: the kernel's count can trail a burst) fails;
# closing 10 lets 10 open, and one of the next few fails again.
held_at_cap() { printf 'r["held"] == %s and r["held_echo"] == %s and r["next_refused"] and r["reopened"] == 10 and r["after_reopen_refused"]' "$1" "$1"; }
past_cap() { printf 'r["held"] == %s and not r["next_refused"]' "$1"; }
PAID_TARGET="tcp:${CAP_IP_A}:${CAP_PORT}"
SANDBOX_MIX=("tcp:${CAP_IP_A}:443" "tcp:${CAP_IP_A}:${CAP_PORT}")
ALLOW_LIST=(tls:cap-a.example.com:443 tls:cap-b.example.com:443)
refused_before=$(metric_value "$CAP_METRICS" bex_egress_connection_cap_refused_total 'cap="3000"')

# 1 and 3: a paid instance holds 3,000, the 3,001st fails and each of the
# 3,000 still echoes, closing 10 lets 10 open; while it holds 3,000 it still
# reaches a private Service and cluster DNS.
paid=$(cap_client default cap-paid 3000 10 "$PAID_TARGET" --private \
  tcp:private-server.default.svc.cluster.local:18000 tcp:kube-dns.kube-system.svc.cluster.local:53)
cap_check "paid instance holds 3,000 and its 3,001st fails" "$paid" "$(held_at_cap 3000)"
cap_check "paid instance at its cap reaches a private Service and cluster DNS" "$paid" 'len(r["private_opened"] or []) == 2'
refused_after=$(metric_value "$CAP_METRICS" bex_egress_connection_cap_refused_total 'cap="3000"')
assert_between paid_refusals_counted "$(awk -v a="$refused_after" -v b="$refused_before" 'BEGIN { print a-b }')" 2 20

# 2: a Free instance's 801st fails; without the Free label the same Pod holds
# the paid 3,000.
free=$(cap_client default cap-free 800 10 "$PAID_TARGET")
cap_check "Free instance holds 800 and its 801st fails" "$free" "$(held_at_cap 800)"
kubectl --context "$CONTEXT" -n default label pod cap-free app.bex.co/free-plan-
wait_metric "$CAP_METRICS" bex_egress_connection_cap_pods 'cap="800"' 0 >/dev/null
upgraded=$(cap_client default cap-free 3000 10 "tcp:${CAP_IP_B}:443")
cap_check "the same Pod on a paid plan holds 3,000 and its 3,001st fails" "$upgraded" "$(held_at_cap 3000)"
kubectl --context "$CONTEXT" -n default label pod cap-free app.bex.co/free-plan=true
wait_metric "$CAP_METRICS" bex_egress_connection_cap_pods 'cap="800"' 1 >/dev/null

# 4: an allow-all sandbox holds 4,096 across 443 and another port.
sandbox_all=$(cap_client "$CAP_NS" cap-sbx-all 4096 10 "${SANDBOX_MIX[@]}")
cap_check "allow-all sandbox holds 4,096 across 443 and ${CAP_PORT} and its 4,097th fails" "$sandbox_all" "$(held_at_cap 4096)"

envoy_rss_kib() {
  docker exec "$WORKER" sh -c 'for p in /proc/[0-9]*; do [ "$(cat "$p/comm" 2>/dev/null)" = cilium-envoy ] && grep "^VmRSS:" "$p/status"; done; true' \
    | awk '{ kib += $2 } END { print kib + 0 }'
}
# hold_client <pod> <count> <free> <out>: cap-client over the allow-list
# names in the background, holding its connections after its first line
# (written to <out>) until `release /hold-release` in the same Pod, when it
# writes a second line: how many still echoed. Sets HOLD_PID.
hold_client() {
  local pod=$1 count=$2 free=$3 out=$4 pid
  : >"$out"
  kubectl --context "$CONTEXT" -n "$CAP_NS" exec "$pod" -- \
    /egress-fixture cap-client "$count" "$free" "${ALLOW_LIST[@]}" --hold /hold-release >"$out" &
  pid=$!
  PIDS+=("$pid")
  for _ in $(seq 1 900); do
    if [[ $(wc -l <"$out") -ge 1 ]]; then
      HOLD_PID=$pid
      return
    fi
    kill -0 "$pid" 2>/dev/null || break
    sleep 1
  done
  printf '%s: cap-client %s wrote no result\n' "$pod" "$count" >&2
  exit 1
}
release_holds() {
  local pod
  for pod in "$@"; do
    kubectl --context "$CONTEXT" -n "$CAP_NS" exec "$pod" -- /egress-fixture release /hold-release
  done
}
HOLD_A="/tmp/${CLUSTER_NAME}-hold-a.json"
HOLD_B="/tmp/${CLUSTER_NAME}-hold-b.json"

# 4, allow-list (w41/019): two allow-list sandboxes on one node each hold
# 1,024 across their two names, counted where Envoy opens them from each
# sandbox's address. The first keeps its 1,024 open while the second opens
# its own, so the node's Envoy carries 2,048 for them; under Cilium's default
# 1,024 the second would open none. While both hold, each one's next
# connection fails, and each one's 1,024 still echo afterwards.
envoy_idle=$(envoy_rss_kib)
assert_between cilium_envoy_resident_kib "$envoy_idle" 1 999999999
hold_client cap-sbx-list 1024 10 "$HOLD_A"
hold_a=$HOLD_PID
cap_check "allow-list sandbox holds 1,024 across two names and its 1,025th fails" "$(sed -n 1p "$HOLD_A")" "$(held_at_cap 1024)"
envoy_one=$(envoy_rss_kib)
hold_client cap-sbx-list2 1024 10 "$HOLD_B"
hold_b=$HOLD_PID
cap_check "a second allow-list sandbox on the node holds its own 1,024 beside the first's and its 1,025th fails" "$(sed -n 1p "$HOLD_B")" "$(held_at_cap 1024)"
envoy_two=$(envoy_rss_kib)
cap_check "while both hold 1,024, the first's next connection fails" "$(cap_client "$CAP_NS" cap-sbx-list 0 0 "${ALLOW_LIST[@]}")" 'r["held"] == 0 and r["next_refused"]'
cap_check "while both hold 1,024, the second's next connection fails" "$(cap_client "$CAP_NS" cap-sbx-list2 0 0 "${ALLOW_LIST[@]}")" 'r["held"] == 0 and r["next_refused"]'
release_holds cap-sbx-list cap-sbx-list2
wait "$hold_a" "$hold_b"
cap_check "the first allow-list sandbox's 1,024 still echo" "$(sed -n 2p "$HOLD_A")" 'r["hold_echo"] == 1024'
cap_check "the second allow-list sandbox's 1,024 still echo" "$(sed -n 2p "$HOLD_B")" 'r["hold_echo"] == 1024'
printf 'MEASURE cilium-envoy resident memory: %s KiB before, %s KiB with one allow-list sandbox at 1,024, %s KiB with two (%s KiB a connection)\n' \
  "$envoy_idle" "$envoy_one" "$envoy_two" "$(awk -v a="$envoy_two" -v b="$envoy_idle" 'BEGIN { printf "%.1f", (a - b) / 2048 }')"

# 5: with the caps off, every Pod above goes past its number, so each check
# above fails without the cap.
kubectl --context "$CONTEXT" -n system set env daemonset/egress-meter BEX_EGRESS_CONNECTION_CAPS=off
kubectl --context "$CONTEXT" -n system rollout status daemonset/egress-meter --timeout=3m
for _ in $(seq 1 30); do
  docker exec "$WORKER" nft list table inet bex_egress_conn_cap >/dev/null 2>&1 || break
  sleep 1
done
if docker exec "$WORKER" nft list table inet bex_egress_conn_cap >/dev/null 2>&1; then
  printf 'BEX_EGRESS_CONNECTION_CAPS=off left the cap table\n' >&2
  exit 1
fi
cap_check "without the cap a paid instance opens 3,001" "$(cap_client default cap-paid 3001 0 "$PAID_TARGET")" "$(past_cap 3001)"
cap_check "without the cap a Free instance opens 801" "$(cap_client default cap-free 801 0 "$PAID_TARGET")" "$(past_cap 801)"
cap_check "without the cap an allow-all sandbox opens 4,097" "$(cap_client "$CAP_NS" cap-sbx-all 4097 0 "${SANDBOX_MIX[@]}")" "$(past_cap 4097)"
cap_check "without the cap an allow-list sandbox opens 1,025" "$(cap_client "$CAP_NS" cap-sbx-list 1025 0 "${ALLOW_LIST[@]}")" "$(past_cap 1025)"
# Without the cap the node's Envoy is what bounds them: its allow-list
# sandboxes hold production's 16,384 between them (envoy.clusterMaxConnections,
# w41/019), and the next is refused.
envoy_before=$(envoy_rss_kib)
hold_client cap-sbx-list 16384 0 "$HOLD_A"
hold_a=$HOLD_PID
cap_check "without the cap the node's Envoy holds its allow-list sandboxes to 16,384 and the next fails" "$(sed -n 1p "$HOLD_A")" 'r["held"] == 16384 and r["held_echo"] == 16384 and r["next_refused"]'
envoy_full=$(envoy_rss_kib)
release_holds cap-sbx-list
wait "$hold_a"
printf 'MEASURE cilium-envoy resident memory: %s KiB before, %s KiB with 16,384 allow-list connections (%s KiB a connection)\n' \
  "$envoy_before" "$envoy_full" "$(awk -v a="$envoy_full" -v b="$envoy_before" 'BEGIN { printf "%.1f", (a - b) / 16384 }')"
kubectl --context "$CONTEXT" -n system set env daemonset/egress-meter BEX_EGRESS_CONNECTION_CAPS-
kubectl --context "$CONTEXT" -n system rollout status daemonset/egress-meter --timeout=3m
cap_refusals=$refused_after

printf 'PASS HTTP=%s WebSocket=%s direct_udp=%s direct_tcp=%s Postgres=%s KeyValue=%s private=0 dropped=0 loss_events=%s reset_gap=%s caps=paid:3000,free:800,allow-all:4096,allow-list:1024x2 envoy_allow_list:16384 cap_refusals_3000=%s\n' \
	"$http_delta" "$ws_value" "$udp_delta" "$tcp_delta" "$pg_value" "$kv_value" "$node_loss_events" "$reset_gap" "$cap_refusals"
