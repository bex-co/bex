#!/usr/bin/env bash
# Roll a control plane under load on a disposable CAPD cluster and check that
# every worker stays Ready and every endpoint stays up (w9/m1192).
#
#   bash scripts/control-plane-roll-drill.sh up                # 3 control-plane + 2 worker cluster, Calico, a web workload
#   bash scripts/control-plane-roll-drill.sh run               # roll the control plane as production has it today
#   bash scripts/control-plane-roll-drill.sh run --handoff     # ... with drain-guard's API-server hand-off (w9/m1192/t003)
#   bash scripts/control-plane-roll-drill.sh down              # delete the cluster and everything up made
#
# On 2026-12-11 a control-plane roll removed an etcd member while its node's API
# server kept running. Every worker kubelet held its one connection there, so
# their node leases stopped for over a minute, nodes went Unknown and every
# endpoint on them was dropped. `run` reproduces that roll: it sets the
# KubeadmControlPlane's rollout.after and, while KCP replaces all three
# machines, samples every worker's node lease and Ready condition and the web
# workload's ready endpoints every DRILL_SAMPLE seconds, and has a prober on
# the docker network request the workload every second. It ends DRILL_SETTLE
# seconds after the roll, prints the figures, and exits 1 unless no worker
# lease gap passed DRILL_MAX_GAP seconds (20), no worker left Ready, no worker
# was tainted unreachable, the workload never lost its endpoint, no request
# failed and no worker Machine was replaced.
#
# CAPD deletes a Machine's container within seconds of KCP removing its etcd
# member, which kills the API server and resets its connections at once. On
# Hetzner the server outlives its member: on 2026-12-11 the workers' leases
# stopped for about 90 s. So the drill keeps that window open itself: its own
# pre-terminate hook stops a leaving node's etcd and holds KCP's member removal
# DRILL_STALE seconds (90), with the node's API server still up, as production
# had it. With --handoff it acts only once drain-guard's hook is gone.
#
# The cluster is its own (DRILL_CLUSTER in namespace DRILL_NS on the bex-mgmt
# kind cluster), never the shared mock: a control-plane roll of that would cut
# every dev-N off for its duration. Its API load balancer is configured like
# Hetzner's (a TCP health check every 15 s), not CAPD's HTTP /healthz check.
# --handoff runs drain-guard from this checkout against the cluster (the hook
# and the request) and copies the apiserver-handoff agent onto each
# control-plane node as it appears, as production's DaemonSet would run it.
# bex-api is not part of the drill: the failure facts a roll would record are
# covered by lego/backend/internal/store's TestPGUnreachableNodeHold.
set -euo pipefail

cd "$(dirname "$0")/.."

DRILL_CLUSTER="${DRILL_CLUSTER:-cp-roll-drill}"
DRILL_NS="${DRILL_NS:-cp-roll-drill}"
DRILL_VERSION="${DRILL_VERSION:-v1.36.1}"
DRILL_SAMPLE="${DRILL_SAMPLE:-3}"
DRILL_STALE="${DRILL_STALE:-90}"
DRILL_SETTLE="${DRILL_SETTLE:-90}"
DRILL_TIMEOUT="${DRILL_TIMEOUT:-2400}"
DRILL_MAX_GAP="${DRILL_MAX_GAP:-20}"
# Kubeconfigs and run records, outside the repository.
state="${DRILL_STATE:-$HOME/.cache/bex/control-plane-roll-drill/$DRILL_CLUSTER}"
MGMT_KUBECONFIG="$state/mgmt.kubeconfig"
WL_KUBECONFIG="$state/workload.kubeconfig"
WEB_NS=drill
CALICO=https://raw.githubusercontent.com/projectcalico/calico/v3.28.2/manifests/calico.yaml
AGNHOST=registry.k8s.io/e2e-test-images/agnhost:2.53
CURL=curlimages/curl:8.11.1
STALE_HOOK=pre-terminate.delete.hook.machine.cluster.x-k8s.io/drill-stale-apiserver
HANDOFF_HOOK=pre-terminate.delete.hook.machine.cluster.x-k8s.io/bex-apiserver-handoff
guard_pid=""

log() { printf '%s %s\n' "$(date -u +%T)" "$*" >&2; }
die() { log "error: $*"; exit 1; }
mgmt() { kubectl --kubeconfig "$MGMT_KUBECONFIG" "$@"; }
wl() { kubectl --kubeconfig "$WL_KUBECONFIG" --request-timeout="${WL_TIMEOUT:-10s}" "$@"; }

refresh_mgmt() {
  mkdir -p "$state"
  kind get kubeconfig --name bex-mgmt >"$state/mgmt.tmp" || die "no bex-mgmt kind cluster: run scripts/mock-cluster.sh first"
  chmod 600 "$state/mgmt.tmp"
  mv "$state/mgmt.tmp" "$MGMT_KUBECONFIG"
}

# publish_kubeconfig points the workload kubeconfig at the load balancer's
# host-published port: CAPD's internal addresses are not reachable from here.
publish_kubeconfig() {
  local port
  port=$(docker port "$DRILL_CLUSTER-lb" 6443/tcp | head -1 | sed 's/.*://')
  [ -n "$port" ] || die "no published port on $DRILL_CLUSTER-lb"
  mgmt -n "$DRILL_NS" get secret "$DRILL_CLUSTER-kubeconfig" -o jsonpath='{.data.value}' | base64 -d |
    sed -E "s#server: https://[^ ]+#server: https://127.0.0.1:$port#" >"$state/workload.tmp"
  chmod 600 "$state/workload.tmp"
  mv "$state/workload.tmp" "$WL_KUBECONFIG"
}

wait_for() { # <seconds> <what> <command...>
  local deadline=$(($(date +%s) + $1)) what=$2
  shift 2
  until "$@" >/dev/null 2>&1; do
    [ "$(date +%s)" -lt "$deadline" ] || die "timed out waiting for $what"
    sleep 5
  done
}

# approve_serving_certs approves pending kubelet serving-certificate requests:
# the quick-start kubelets rotate their serving certificates (w2/m81), and
# until one is issued nothing reaches that kubelet, KCP's etcd checks through
# it included. scripts/mock-cluster.sh installs kubelet-csr-approver for this;
# the drill's nodes come and go too fast to wait for a chart.
approve_serving_certs() {
  local csr
  for csr in $(wl get csr -o json 2>/dev/null | jq -r '.items[]
      | select(.spec.signerName == "kubernetes.io/kubelet-serving" and ((.status.conditions // []) | length) == 0)
      | .metadata.name'); do
    wl certificate approve "$csr" >/dev/null 2>&1 || true
  done
}

nodes_ready() {
  approve_serving_certs
  [ "$(wl get nodes --no-headers 2>/dev/null | awk '$2 == "Ready"' | wc -l | tr -d ' ')" -ge 5 ] &&
    [ "$(mgmt -n "$DRILL_NS" get kcp -l "cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER" -o jsonpath='{.items[0].status.readyReplicas}')" = 3 ]
}

up() {
  refresh_mgmt
  log "creating $DRILL_NS/$DRILL_CLUSTER: 3 control-plane and 2 worker machines, Kubernetes $DRILL_VERSION"
  mgmt apply -f - >/dev/null <<EOF
apiVersion: v1
kind: Namespace
metadata:
  name: $DRILL_NS
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: $DRILL_CLUSTER-haproxy-tcp
  namespace: $DRILL_NS
data:
  # Hetzner's kube-api load balancer as CAPH creates it: round robin over the
  # API servers with a TCP health check every 15 s, 3 failures to mark one down.
  value: |
    global
      log /dev/log local0
      maxconn 100000
    resolvers docker
      nameserver dns 127.0.0.11:53
    defaults
      log global
      mode tcp
      timeout connect 5000
      timeout client 50000
      timeout server 50000
      default-server init-addr none
    frontend control-plane
      bind *:{{ .FrontendControlPlanePort }}
      default_backend kube-apiservers
    backend kube-apiservers
      balance roundrobin
      {{range \$server, \$backend := .BackendServers}}
      server {{ \$server }} {{ JoinHostPort \$backend.Address \$.BackendControlPlanePort }} check inter 15s fall 3 rise 3 resolvers docker resolve-prefer ipv4
      {{- end}}
---
apiVersion: cluster.x-k8s.io/v1beta2
kind: Cluster
metadata:
  name: $DRILL_CLUSTER
  namespace: $DRILL_NS
spec:
  clusterNetwork:
    pods:
      cidrBlocks: [192.168.0.0/16]
    serviceDomain: cluster.local
    services:
      cidrBlocks: [10.128.0.0/12]
  topology:
    classRef:
      name: quick-start
      namespace: default
    version: $DRILL_VERSION
    controlPlane:
      replicas: 3
    variables:
      - name: imageRepository
        value: ""
      - name: etcdImageTag
        value: ""
      - name: coreDNSImageTag
        value: ""
      - name: podSecurityStandard
        value: {enabled: true, enforce: baseline, audit: restricted, warn: restricted}
    workers:
      machineDeployments:
        - class: default-worker
          name: md-0
          replicas: 2
EOF
  wait_for 300 "the DockerCluster" sh -c "kubectl --kubeconfig '$MGMT_KUBECONFIG' -n '$DRILL_NS' get dockercluster -l cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER -o name | grep -q ."
  local dc
  dc=$(mgmt -n "$DRILL_NS" get dockercluster -l "cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER" -o name | head -1)
  mgmt -n "$DRILL_NS" patch "$dc" --type merge -p "{\"spec\":{\"loadBalancer\":{\"customHAProxyConfigTemplateRef\":{\"name\":\"$DRILL_CLUSTER-haproxy-tcp\"}}}}" >/dev/null
  log "waiting for the control plane (several minutes)"
  wait_for 1200 "the kubeconfig secret" mgmt -n "$DRILL_NS" get secret "$DRILL_CLUSTER-kubeconfig"
  wait_for 600 "the load balancer" docker port "$DRILL_CLUSTER-lb" 6443/tcp
  publish_kubeconfig
  wait_for 600 "the API" wl get --raw /readyz
  log "installing Calico"
  wl apply -f "$CALICO" >/dev/null
  wait_for 1500 "five Ready nodes" nodes_ready
  log "deploying the web workload"
  wl apply -f - >/dev/null <<EOF
apiVersion: v1
kind: Namespace
metadata:
  name: $WEB_NS
---
apiVersion: apps/v1
kind: Deployment
metadata:
  name: web
  namespace: $WEB_NS
spec:
  # One single-instance service per worker, as a tenant's would be: a stranded
  # worker's pod goes unready with its node and its endpoint is dropped.
  replicas: 2
  selector:
    matchLabels: {app: web}
  template:
    metadata:
      labels: {app: web}
    spec:
      topologySpreadConstraints:
        - maxSkew: 1
          topologyKey: kubernetes.io/hostname
          whenUnsatisfiable: DoNotSchedule
          nodeTaintsPolicy: Honor
          labelSelector:
            matchLabels: {app: web}
      containers:
        - name: web
          image: $AGNHOST
          args: [netexec, --http-port=8080]
          readinessProbe:
            httpGet: {path: /, port: 8080}
            periodSeconds: 2
          securityContext:
            allowPrivilegeEscalation: false
            runAsNonRoot: true
            runAsUser: 65532
            capabilities: {drop: [ALL]}
            seccompProfile: {type: RuntimeDefault}
---
apiVersion: v1
kind: Service
metadata:
  name: web
  namespace: $WEB_NS
spec:
  type: NodePort
  selector: {app: web}
  ports:
    - port: 80
      targetPort: 8080
EOF
  wl -n "$WEB_NS" rollout status deploy/web --timeout=300s >/dev/null
  log "ready: KUBECONFIG=$WL_KUBECONFIG kubectl get nodes"
}

# sample writes one line per worker to leases.tsv (sample time, node, lease
# renewTime, Ready, unreachable-taint) and one to endpoints.tsv (sample time,
# ready endpoints of the web Service). A failed read is recorded as missed.
sample() {
  local out=$1 now nodes leases eps
  now=$(date +%s)
  if ! nodes=$(WL_TIMEOUT=4s wl get nodes -l '!node-role.kubernetes.io/control-plane' -o json 2>/dev/null) ||
    ! leases=$(WL_TIMEOUT=4s wl -n kube-node-lease get leases -o json 2>/dev/null); then
    echo "$now" >>"$out/missed.tsv"
    return
  fi
  jq -r --arg now "$now" --argjson leases "$leases" '.items[] | .metadata.name as $n |
    [$now, $n,
     ([$leases.items[] | select(.metadata.name == $n) | .spec.renewTime][0] // "-"),
     ([.status.conditions[] | select(.type == "Ready") | .status][0] // "-"),
     (if any(.spec.taints[]?; .key == "node.kubernetes.io/unreachable") then "1" else "0" end)] | @tsv' <<<"$nodes" >>"$out/leases.tsv"
  if eps=$(WL_TIMEOUT=4s wl -n "$WEB_NS" get endpointslices -l kubernetes.io/service-name=web -o json 2>/dev/null); then
    jq -r --arg now "$now" '[$now, ([.items[].endpoints[]? | select(.conditions.ready == true)] | length)] | @tsv' <<<"$eps" >>"$out/endpoints.tsv"
  fi
}

worker_machines() {
  mgmt -n "$DRILL_NS" get machines -l "cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER,!cluster.x-k8s.io/control-plane" \
    -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' | sort
}

rolled() {
  local kcp=$1 spec ready uptodate replicas
  read -r spec ready uptodate replicas < <(mgmt -n "$DRILL_NS" get "$kcp" \
    -o jsonpath='{.spec.replicas} {.status.readyReplicas} {.status.upToDateReplicas} {.status.replicas}')
  [ "$spec" = 3 ] && [ "$ready" = 3 ] && [ "$uptodate" = 3 ] && [ "$replicas" = 3 ]
}

# agents copies the apiserver-handoff agent onto every control-plane node
# container that does not run it yet and starts it there, reading its own Node
# through the node's admin kubeconfig.
agents() {
  local bin=$1 started=$2 n
  for n in $(docker ps --format '{{.Names}}' | grep "^$DRILL_CLUSTER-" | grep -v -- '-lb$' || true); do
    grep -qx "$n" "$started" 2>/dev/null && continue
    docker exec "$n" test -f /etc/kubernetes/manifests/kube-apiserver.yaml 2>/dev/null || continue
    docker exec "$n" test -f /etc/kubernetes/admin.conf 2>/dev/null || continue
    docker cp "$bin" "$n:/usr/local/bin/bex-apiserver-handoff" >/dev/null
    docker exec -d -e KUBECONFIG=/etc/kubernetes/admin.conf "$n" \
      sh -c "exec /usr/local/bin/bex-apiserver-handoff --node-name=$n >>/var/log/bex-apiserver-handoff.log 2>&1"
    echo "$n" >>"$started"
    log "apiserver-handoff agent started on $n"
  done
}

# stale_window keeps production's window open on the mock (see the header): it
# hooks every live control-plane Machine, and for one whose deletion waits on
# the pre-terminate hooks (drain-guard's gone, when it runs) it stops the node's
# etcd, then releases the hook DRILL_STALE seconds later for KCP to remove the
# member. stale.txt records "<machine> <node> <stopped at>".
stale_window() {
  local out=$1 json name node since
  json=$(mgmt -n "$DRILL_NS" get machines -l "cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER,cluster.x-k8s.io/control-plane" -o json) || return 0
  for name in $(jq -r --arg h "$STALE_HOOK" '.items[] | select(.metadata.deletionTimestamp == null and .metadata.annotations[$h] == null) | .metadata.name' <<<"$json"); do
    mgmt -n "$DRILL_NS" annotate machine "$name" "$STALE_HOOK=drill" >/dev/null 2>&1 || true
  done
  while IFS=$'\t' read -r name node; do
    [ -n "$name" ] || continue
    since=$(awk -v m="$name" '$1 == m {print $3}' "$out/stale.txt")
    if [ -z "$since" ]; then
      docker exec "$node" mv /etc/kubernetes/manifests/etcd.yaml /etc/kubernetes/manifests/.etcd.yaml.drill 2>/dev/null || true
      echo "$name $node $(date +%s)" >>"$out/stale.txt"
      log "stopped etcd on $node; KCP removes its member in $DRILL_STALE s"
    elif [ $(($(date +%s) - since)) -ge "$DRILL_STALE" ]; then
      mgmt -n "$DRILL_NS" annotate machine "$name" "$STALE_HOOK-" >/dev/null 2>&1 && log "released $name to KCP"
    fi
  done < <(jq -r --arg h "$STALE_HOOK" --arg g "$HANDOFF_HOOK" '.items[]
      | select(.metadata.deletionTimestamp != null and .metadata.annotations[$h] != null and .metadata.annotations[$g] == null)
      | select(any(.status.conditions[]?; .type == "Deleting" and .reason == "WaitingForPreTerminateHook"))
      | [.metadata.name, .status.nodeRef.name] | @tsv' <<<"$json")
}

run() {
  local handoff=0
  [ "${1:-}" = --handoff ] && handoff=1
  refresh_mgmt
  publish_kubeconfig
  wl get --raw /readyz >/dev/null || die "the drill cluster is not up: run '$0 up' first"
  local out kcp port ip t0 rolled_at="" now
  out="$state/run-$(date -u +%Y%m%dT%H%M%SZ)"
  [ "$handoff" = 0 ] || out="$out-handoff"
  mkdir -p "$out"
  : >"$out/leases.tsv"; : >"$out/endpoints.tsv"; : >"$out/missed.tsv"; : >"$out/stale.txt"
  worker_machines >"$out/workers-before.txt"
  kcp=$(mgmt -n "$DRILL_NS" get kcp -l "cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER" -o name | head -1)
  [ -n "$kcp" ] || die "no KubeadmControlPlane for $DRILL_CLUSTER"
  rolled "$kcp" || die "$kcp is not settled at 3 up-to-date replicas; wait, or run up again"

  [ "$(wl -n "$WEB_NS" get deploy web -o jsonpath='{.status.readyReplicas}')" = 2 ] ||
    die "the web workload does not run one ready pod on each worker: run '$0 up' again"
  port=$(wl -n "$WEB_NS" get svc web -o jsonpath='{.spec.ports[0].nodePort}')
  ip=$(wl get nodes -l '!node-role.kubernetes.io/control-plane' -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
  docker rm -f "$DRILL_CLUSTER-prober" >/dev/null 2>&1 || true
  docker run -d --network kind --name "$DRILL_CLUSTER-prober" --entrypoint sh "$CURL" -c \
    "while :; do c=\$(curl -s -o /dev/null -m 2 -w '%{http_code}' http://$ip:$port/); echo \"\$(date +%s) \$c\"; sleep 1; done" >/dev/null

  if [ "$handoff" = 1 ]; then
    log "building drain-guard and the apiserver-handoff agent"
    (cd lego/operator && GOOS=linux GOARCH="$(docker exec "$(docker ps --format '{{.Names}}' | grep "^$DRILL_CLUSTER-" | grep -v -- '-lb$' | head -1)" uname -m | sed 's/aarch64/arm64/;s/x86_64/amd64/')" \
      CGO_ENABLED=0 go build -o "$out/apiserver-handoff" ./cmd/apiserver-handoff && go build -o "$out/drain-guard" ./cmd/drain-guard)
    : >"$out/agents.txt"
    agents "$out/apiserver-handoff" "$out/agents.txt"
    KUBECONFIG="$WL_KUBECONFIG" "$out/drain-guard" --capi-kubeconfig="$MGMT_KUBECONFIG" --machine-namespace="$DRILL_NS" \
      --machine-selector='bex.co/drill-guards=none' \
      --control-plane-selector="cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER,cluster.x-k8s.io/control-plane" \
      --health-probe-bind-address=0 >"$out/drain-guard.log" 2>&1 &
    guard_pid=$!
    # drain-guard hooks the control-plane Machines before the roll starts.
    wait_for 120 "the hand-off hook on every control-plane Machine" sh -c \
      "[ \$(kubectl --kubeconfig '$MGMT_KUBECONFIG' -n '$DRILL_NS' get machines -l cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER,cluster.x-k8s.io/control-plane -o json |
        jq '[.items[] | select(.metadata.annotations[\"pre-terminate.delete.hook.machine.cluster.x-k8s.io/bex-apiserver-handoff\"] == null)] | length') = 0 ]"
  fi
  trap 'if [ -n "$guard_pid" ]; then kill "$guard_pid" 2>/dev/null || true; fi; docker rm -f "$DRILL_CLUSTER-prober" >/dev/null 2>&1 || true' EXIT

  stale_window "$out"
  for _ in 1 2 3; do sample "$out"; sleep "$DRILL_SAMPLE"; done
  t0=$(date +%s)
  echo "$t0" >"$out/t0"
  log "rolling $kcp (KCP rollout.after = now)"
  mgmt -n "$DRILL_NS" patch "$kcp" --type merge -p "{\"spec\":{\"rollout\":{\"after\":\"$(date -u +%FT%TZ)\"}}}" >/dev/null
  while :; do
    sample "$out"
    approve_serving_certs
    stale_window "$out"
    [ "$handoff" = 1 ] && agents "$out/apiserver-handoff" "$out/agents.txt"
    now=$(date +%s)
    if [ -z "$rolled_at" ] && [ $((now - t0)) -gt 60 ] && rolled "$kcp"; then
      rolled_at=$now
      log "the roll is done; sampling $DRILL_SETTLE s more"
    fi
    [ -n "$rolled_at" ] && [ $((now - rolled_at)) -ge "$DRILL_SETTLE" ] && break
    [ $((now - t0)) -lt "$DRILL_TIMEOUT" ] || die "the roll did not finish within $DRILL_TIMEOUT s (samples in $out)"
    sleep "$DRILL_SAMPLE"
  done
  # The drill's hook goes with the drill: a Machine deleted later would wait for it.
  mgmt -n "$DRILL_NS" annotate machines --all "$STALE_HOOK-" >/dev/null 2>&1 || true
  docker logs "$DRILL_CLUSTER-prober" >"$out/prober.log" 2>/dev/null
  worker_machines >"$out/workers-after.txt"
  echo "$rolled_at" >"$out/rolled_at"
  python3 -B scripts/control-plane-roll-drill/report.py "$out" "$DRILL_MAX_GAP"
}

down() {
  refresh_mgmt
  log "deleting $DRILL_NS/$DRILL_CLUSTER"
  docker rm -f "$DRILL_CLUSTER-prober" >/dev/null 2>&1 || true
  # Nothing runs to release these hooks any more, and they would hold every
  # Machine's deletion.
  mgmt -n "$DRILL_NS" annotate machines --all "$STALE_HOOK-" "$HANDOFF_HOOK-" >/dev/null 2>&1 || true
  mgmt -n "$DRILL_NS" delete cluster "$DRILL_CLUSTER" --ignore-not-found --wait=true --timeout=15m
  mgmt delete namespace "$DRILL_NS" --ignore-not-found --wait=true --timeout=5m
  rm -f "$MGMT_KUBECONFIG" "$WL_KUBECONFIG"
  log "removed; run records stay in $state"
}

case "${1:-}" in
  up) up ;;
  run) shift; run "$@" ;;
  down) down ;;
  *) sed -n '2,8p' "$0" >&2; exit 2 ;;
esac
