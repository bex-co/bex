#!/usr/bin/env bash
# Roll a tenant pool under load on a disposable CAPD cluster and check that the
# roll disrupts each service at most once (w9/m1194).
#
#   bash scripts/tenant-roll-drill.sh up      # 1 control-plane + 3 tenant nodes, Calico, attachable volumes, bex's CRDs
#   bash scripts/tenant-roll-drill.sh run     # lay the workloads out, roll the three nodes, judge the run
#   bash scripts/tenant-roll-drill.sh down    # delete the cluster and everything up and run made
#
# On 2026-12-14 a roll of bex-tenant-0 moved disk services from one old node to
# another, and they went down twice. `run` reproduces its shape: three nodes
# about 75% full, the headroom placeholder Pending, and surge 1 / unavailable 0.
# The placeholder takes a slot on the first new node, so a replacement fits on
# an old node before it fits there. The workloads are rolling-update services
# (App-shaped Deployments; web-two has both instances on one node), two disk
# services (bex Apps, reconciled by this checkout's operator) and a
# single-instance Postgres. drain-guard and the operator run on the host, from
# this checkout. A prober requests every service each second.
#
# scripts/tenant-roll-drill/report.py judges the run. It exits 1 unless every
# rolling-update service was handed over once with no failed request, every disk
# service and the Postgres went down once, no pod started on an outgoing node,
# and drain-guard's metrics and Events account for every hold. It also prints
# where each disk service's outage went. A CAPD volume detaches and attaches in
# about 3 s; Hetzner's take 25-32 s, which no local run can show.
#
#   DRILL_GUARD=<path>, DRILL_MANAGER=<path>   use these binaries instead, for
#                                              another revision's figures
#
# `up` copies the Traefik, CNPG and cert-manager CRDs the operator watches from
# the shared mock cluster (scripts/mock-cluster.sh), which it only reads.
set -euo pipefail

cd "$(dirname "$0")/.."

DRILL_CLUSTER="${DRILL_CLUSTER:-tenant-roll-drill}"
DRILL_NS="${DRILL_NS:-tenant-roll-drill}"
DRILL_VERSION="${DRILL_VERSION:-v1.36.1}"
state="${DRILL_STATE:-$HOME/.cache/bex/tenant-roll-drill/$DRILL_CLUSTER}"
NFS_CONTAINER="$DRILL_CLUSTER-nfs"
REGISTRY_CONTAINER="$DRILL_CLUSTER-registry"
# The operator's own image as the nodes pull it: containerd speaks plain HTTP to
# 127.0.0.1, and every node answers a NodePort there.
HELPER_IMAGE=127.0.0.1:30500/bex-helper:drill
DRILL_SETTLE="${DRILL_SETTLE:-20}"
DRILL_TIMEOUT="${DRILL_TIMEOUT:-1800}"
DRILL_METRICS_PORT="${DRILL_METRICS_PORT:-18094}"
WEB_NS=drill
POOL_SELECTOR="cluster.x-k8s.io/cluster-name=$DRILL_CLUSTER,topology.cluster.x-k8s.io/deployment-name=tenant-0"
DRAIN_HOOK=pre-drain.delete.hook.machine.cluster.x-k8s.io/bex-drain-guard
guard_pid=""
APP_CRDS='traefik\.io$|cnpg\.io$|cert-manager\.io$'
manager_pid=""
POSTGRES=postgres:17-alpine
# shellcheck source=scripts/lib/capd-drill.sh
. scripts/lib/capd-drill.sh

nodes_ready() {
  approve_serving_certs
  [ "$(wl get nodes --no-headers 2>/dev/null | awk '$2 == "Ready"' | wc -l | tr -d ' ')" -ge 4 ]
}

up() {
  refresh_mgmt
  log "creating $DRILL_NS/$DRILL_CLUSTER: 1 control-plane and 3 tenant machines, Kubernetes $DRILL_VERSION"
  mgmt apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Namespace
metadata:
  name: $DRILL_NS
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
      replicas: 1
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
        - class: tenant-worker
          name: tenant-0
          replicas: 3
YAML
  cluster_api_up
  wait_for 1500 "four Ready nodes" nodes_ready
  log "ready: KUBECONFIG=$WL_KUBECONFIG kubectl get nodes"
}

nfs_server() {
  if [ -z "$(docker ps -q --filter "name=^$NFS_CONTAINER$")" ]; then
    docker rm -f "$NFS_CONTAINER" >/dev/null 2>&1 || true
    docker volume create "$NFS_CONTAINER" >/dev/null
    docker run -d --privileged --name "$NFS_CONTAINER" --network kind \
      -v "$NFS_CONTAINER:/exports" registry.k8s.io/e2e-test-images/volume/nfs:1.4 >/dev/null
  fi
  docker inspect "$NFS_CONTAINER" -f '{{.NetworkSettings.Networks.kind.IPAddress}}'
}

# storage installs the node-loss drill's attachable volumes (a VolumeAttachment
# per volume, as csi.hetzner.cloud's) on every tenant node.
storage() {
  local ip
  ip=$(nfs_server)
  sed -e "s|@NFS_SERVER@|$ip|" -e 's|bex.co/drill: node-loss|bex.co/pool: tenant|' scripts/node-loss-drill/csi-nfs.yaml |
    wl apply -f - >/dev/null
  wl -n bex-drill-csi rollout status deploy/csi-nfs-controller --timeout=300s >/dev/null
  wl -n bex-drill-csi rollout status ds/csi-nfs-node --timeout=300s >/dev/null
}

# crds installs what the operator watches: bex's own CRDs from this checkout,
# and the third-party ones as the shared mock cluster has them.
crds() {
  local mock="$state/mock.kubeconfig"
  (umask 077 && kubeconfig_of bex default >"$mock")
  kubectl --kubeconfig "$mock" --request-timeout=30s get crd -o json |
    jq --arg groups "$APP_CRDS" '{apiVersion: "v1", kind: "List", items: [.items[] | select(.spec.group | test($groups))
      | {apiVersion, kind, metadata: {name: .metadata.name}, spec}]}' |
    WL_TIMEOUT=60s wl apply --server-side -f - >/dev/null
  rm -f "$mock"
  wl apply --server-side -f lego/operator/config/crd/bases >/dev/null
  wl create namespace bex-system --dry-run=client -o yaml | wl apply -f - >/dev/null
}

# helper_image serves an image with the two bex helpers the operator installs in
# every App's pod, for the nodes to pull as they do bex's own image.
helper_image() {
  local dir ip arch node
  arch=$(docker version -f '{{.Server.Arch}}')
  dir=$(mktemp -d "${TMPDIR:-/tmp}/tenant-roll-drill.XXXXXX")
  (cd lego/operator && export CGO_ENABLED=0 GOOS=linux GOARCH="$arch" &&
    go build -o "$dir/health-probe" ./cmd/health-probe && go build -o "$dir/ssh-helper" ./cmd/ssh-helper)
  docker rm -f -v "$REGISTRY_CONTAINER" >/dev/null 2>&1 || true
  docker run -d --name "$REGISTRY_CONTAINER" --network kind registry:2 >/dev/null
  ip=$(docker inspect "$REGISTRY_CONTAINER" -f '{{.NetworkSettings.Networks.kind.IPAddress}}')
  printf 'FROM scratch\nCOPY health-probe ssh-helper /\n' >"$dir/Dockerfile"
  docker build -q --provenance=false -t "$ip:5000/bex-helper:drill" "$dir" >/dev/null
  rm -rf "$dir"
  # Pushed from the control-plane node: the Docker daemon reaches no container
  # address on macOS.
  node=$(wl get nodes -l node-role.kubernetes.io/control-plane -o jsonpath='{.items[0].metadata.name}')
  docker save "$ip:5000/bex-helper:drill" | docker exec -i "$node" ctr -n k8s.io images import --platform "linux/$arch" - >/dev/null
  wait_for 60 "the image registry" docker exec "$node" curl -sf "http://$ip:5000/v2/"
  docker exec "$node" ctr -n k8s.io images push --plain-http --platform "linux/$arch" "$ip:5000/bex-helper:drill" >/dev/null
  docker rmi "$ip:5000/bex-helper:drill" >/dev/null
  wl apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Service
metadata: {name: drill-registry, namespace: default}
spec:
  type: NodePort
  ports: [{port: 5000, nodePort: 30500}]
---
apiVersion: discovery.k8s.io/v1
kind: EndpointSlice
metadata: {name: drill-registry, namespace: default, labels: {kubernetes.io/service-name: drill-registry}}
addressType: IPv4
ports: [{port: 5000}]
endpoints: [{addresses: ["$ip"]}]
YAML
}

# service_of prints a NodePort Service for the instances of <name>, whose
# pods carry the given label.
service_of() { # <name> <port> [label]
  cat <<YAML
---
apiVersion: v1
kind: Service
metadata: {name: $1, namespace: $WEB_NS, labels: {drill: probed}}
spec:
  type: NodePort
  selector: {${3:-drill}: $1}
  ports: [{port: $2, targetPort: $2}]
YAML
}

# app prints an App-shaped rolling-update Deployment and its Service: the
# labels, strategy and drain the operator gives a tenant's service.
app() { # <name> <replicas> <cpu>
  cat <<YAML
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: $1, namespace: $WEB_NS}
spec:
  replicas: $2
  strategy: {type: RollingUpdate, rollingUpdate: {maxSurge: 1, maxUnavailable: 0}}
  selector: {matchLabels: {app.bex.co/app: $1}}
  template:
    metadata: {labels: {app.bex.co/app: $1, bex.co/app-id: $1, drill: $1}}
    spec:
      nodeSelector: {bex.co/pool: tenant}
      terminationGracePeriodSeconds: 30
      containers:
        - name: app
          image: $AGNHOST
          args: [netexec, --http-port=8080]
          resources: {requests: {cpu: "$3"}}
          lifecycle: {preStop: {sleep: {seconds: 10}}}
          readinessProbe: {httpGet: {path: /, port: 8080}, periodSeconds: 2}
YAML
  service_of "$1" 8080
}

# disk_app prints a disk service as a bex App, on a Pro plan (2 CPU, 4 GB),
# whose image (about 350 MB compressed) no node but its own has.
disk_app() { # <name> <image>
  cat <<YAML
---
apiVersion: app.bex.co/v1alpha1
kind: App
metadata: {name: $1, namespace: $WEB_NS, labels: {app.bex.co/workspace: $WEB_NS}}
spec:
  type: private_service
  image: $2
  startCommand: python3 -m http.server 8080
  port: 8080
  tier: pro
  replicas: 1
  disk: {name: data, mountPath: /data, sizeGB: 1}
YAML
  service_of "$1" 8080 bex.co/app-id
}

# postgres prints a single-instance Postgres as drain-guard sees CNPG's: a pod
# with a volume, cnpg.io/cluster and no app.bex.co/app label.
postgres() { # <name> <cpu>
  cat <<YAML
---
apiVersion: apps/v1
kind: StatefulSet
metadata: {name: $1, namespace: $WEB_NS}
spec:
  replicas: 1
  serviceName: $1
  selector: {matchLabels: {drill: $1}}
  template:
    metadata: {labels: {drill: $1, cnpg.io/cluster: $1}}
    spec:
      nodeSelector: {bex.co/pool: tenant}
      terminationGracePeriodSeconds: 30
      containers:
        - name: postgres
          image: $POSTGRES
          env:
            - {name: POSTGRES_HOST_AUTH_METHOD, value: trust}
            - {name: PGDATA, value: /data/pg}
          securityContext: {runAsUser: 70, runAsGroup: 70}
          resources: {requests: {cpu: "$2"}}
          readinessProbe: {exec: {command: [pg_isready, -h, 127.0.0.1, -U, postgres]}, periodSeconds: 2}
          volumeMounts: [{name: data, mountPath: /data}]
  volumeClaimTemplates:
    - metadata: {name: data}
      spec:
        accessModes: [ReadWriteOnce]
        storageClassName: bex-drill-attachable
        resources: {requests: {storage: 1Gi}}
YAML
  service_of "$1" 5432
}

# headroom is production's tenant-headroom placeholder
# (deploy/gitops/base/tenant-headroom.yaml): priority -1, preempted by any App.
headroom() { # <cpu>
  cat <<YAML
---
apiVersion: scheduling.k8s.io/v1
kind: PriorityClass
metadata: {name: drill-headroom}
value: -1
preemptionPolicy: Never
---
apiVersion: apps/v1
kind: Deployment
metadata: {name: headroom, namespace: $WEB_NS}
spec:
  selector: {matchLabels: {drill: headroom}}
  template:
    metadata: {labels: {drill: headroom}}
    spec:
      priorityClassName: drill-headroom
      terminationGracePeriodSeconds: 0
      nodeSelector: {bex.co/pool: tenant}
      containers:
        - {name: pause, image: "registry.k8s.io/pause:3.10", resources: {requests: {cpu: "$1"}}}
YAML
}

tenant_nodes() { wl get nodes -l bex.co/pool=tenant -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' | sort; }

# on applies the manifest on stdin with every other tenant node cordoned, so
# its pods all land on <node>.
on() { # <node>
  local n
  for n in $(tenant_nodes); do [ "$n" = "$1" ] || wl cordon "$n" >/dev/null; done
  wl apply -f - >/dev/null
  wait_for 600 "the workloads on $1" settled
  for n in $(tenant_nodes); do [ "$n" = "$1" ] || wl uncordon "$n" >/dev/null; done
}

# settled: every App runs, and every pod but the placeholder is Ready.
settled() {
  wl -n "$WEB_NS" get apps.app.bex.co -o json | jq -e 'all(.items[]; .status.phase == "Running")' >/dev/null || return 1
  wl -n "$WEB_NS" get deploy,sts -o json |
    jq -e '[.items[] | select(.metadata.name != "headroom") | select((.status.readyReplicas // 0) != .spec.replicas or (.status.observedGeneration // 0) < .metadata.generation)] | length == 0' >/dev/null
}

# place lays the workloads out afresh: three nodes about 75% full, as
# production's are, and the placeholder Pending, as it is whenever the pool is
# full. It then takes a slot on the first node the roll adds.
place() {
  local a b c
  wl delete namespace "$WEB_NS" --ignore-not-found --timeout=300s >/dev/null 2>&1 || true
  WL_TIMEOUT=300s wl wait --for=delete "namespace/$WEB_NS" --timeout=300s >/dev/null 2>&1 || true
  wl create namespace "$WEB_NS" >/dev/null
  { read -r a; read -r b; read -r c; } < <(tenant_nodes)
  { app web-one 1 3; app web-two 2 3; disk_app disk-one python:3.12-bookworm; app web-a 1 6; } | on "$a"
  { disk_app disk-two python:3.13-trixie; postgres pg 3; app web-b1 1 6; app web-b2 1 6; } | on "$b"
  { app web-c1 1 6; app web-c2 1 6; app web-c3 1 6; } | on "$c"
  headroom 7 | wl apply -f - >/dev/null
}


# sample appends one reading of the pods, the tenant nodes and the Machines to
# the run's records. A failed read leaves a gap, never a wrong line. The report
# reads the pods; nodes.tsv (taints) and machines.tsv (hooks) explain a failure.
sample() {
  local out=$1 now json
  now=$(date +%s)
  if json=$(WL_TIMEOUT=4s wl -n "$WEB_NS" get pods -o json 2>/dev/null); then
    jq -r --arg t "$now" '.items[] | [$t, (.metadata.labels | .["app.bex.co/component"] // .["app.bex.co/app"] // .drill), .metadata.name, (.spec.nodeName // "-"), (.metadata.creationTimestamp | fromdate),
      ([.status.conditions[]? | select(.type == "PodScheduled" and .status == "True") | .lastTransitionTime | fromdate][0] // "-"),
      ([.status.containerStatuses[]?.state.running.startedAt | select(. != null) | fromdate][0] // "-"),
      ([.status.conditions[]? | select(.type == "Ready" and .status == "True") | .lastTransitionTime | fromdate][0] // "-"),
      (if .metadata.deletionTimestamp then "deleting" else .status.phase end)] | @tsv' <<<"$json" >>"$out/pods.tsv"
  fi
  if json=$(WL_TIMEOUT=4s wl get nodes -l bex.co/pool=tenant -o json 2>/dev/null); then
    jq -r --arg t "$now" '.items[] | [$t, .metadata.name, (.spec.unschedulable // false),
      ([.spec.taints[]? | "\(.key):\(.effect)"] | join(",") | if . == "" then "-" else . end)] | @tsv' <<<"$json" >>"$out/nodes.tsv"
  fi
  if json=$(machines_json 2>/dev/null); then
    jq -r --arg t "$now" --arg h "$DRAIN_HOOK" '.items[] | [$t, .metadata.name, (.status.nodeRef.name // "-"),
      (if .metadata.deletionTimestamp then "deleting" else "live" end), (if .metadata.annotations[$h] then "hooked" else "-" end),
      ([.status.conditions[]? | select(.type == "UpToDate") | .status][0] // "-")] | @tsv' <<<"$json" >>"$out/machines.tsv"
  fi
}

machines_json() {
  mgmt -n "$DRILL_NS" get machines -l "$POOL_SELECTOR" -o json
}

machine_deployment() {
  mgmt -n "$DRILL_NS" get machinedeployment -l "$POOL_SELECTOR" -o name | head -1
}

# rolled: every Machine is on a new node and Available.
rolled() { # <file of the nodes before the roll>
  local json
  json=$(machines_json) || return 1
  jq -e --rawfile old "$1" '($old | split("\n")) as $o | (.items | length) == 3 and all(.items[];
    .metadata.deletionTimestamp == null and ((.status.nodeRef.name // "") as $n | $n != "" and ($o | index($n)) == null)
    and any(.status.conditions[]?; .type == "Available" and .status == "True"))' <<<"$json" >/dev/null
}

# prober requests every service once a second through the control-plane node,
# which the roll leaves alone, and prints "<epoch> <service> up|down".
prober() {
  local ip svc port script=""
  ip=$(wl get nodes -l node-role.kubernetes.io/control-plane -o jsonpath='{.items[0].status.addresses[?(@.type=="InternalIP")].address}')
  docker rm -f "$DRILL_CLUSTER-prober" >/dev/null 2>&1 || true
  while read -r svc port target; do
    if [ "$target" = 5432 ]; then
      script+="(while :; do pg_isready -q -t 2 -h $ip -p $port && r=up || r=down; echo \"\$(date +%s) $svc \$r\"; sleep 1; done) & "
    else
      script+="(while :; do wget -q -T 2 -O /dev/null http://$ip:$port/ 2>/dev/null && r=up || r=down; echo \"\$(date +%s) $svc \$r\"; sleep 1; done) & "
    fi
  done < <(wl -n "$WEB_NS" get svc -l drill=probed -o jsonpath='{range .items[*]}{.metadata.name} {.spec.ports[0].nodePort} {.spec.ports[0].port}{"\n"}{end}')
  docker run -d --network kind --name "$DRILL_CLUSTER-prober" --entrypoint sh "$POSTGRES" -c "$script wait" >/dev/null
}

# operator runs this checkout's manager against the drill cluster. The webhook
# server wants a certificate, but no webhook is registered.
operator() { # <run dir>
  mkdir -p "$state/certs"
  [ -s "$state/certs/tls.key" ] || (umask 077 && openssl req -x509 -newkey rsa:2048 -nodes -days 365 -subj /CN=drill \
    -keyout "$state/certs/tls.key" -out "$state/certs/tls.crt" 2>/dev/null)
  KUBECONFIG="$WL_KUBECONFIG" BEX_DISK_STORAGE_CLASS=bex-drill-attachable \
    BEX_BACKUP_HELPER_IMAGE="$HELPER_IMAGE" BEX_IMAGE_PLATFORM="linux/$(docker version -f '{{.Server.Arch}}')" \
    "$1/manager" --health-probe-bind-address=0 --webhook-cert-path="$state/certs" >"$1/manager.log" 2>&1 &
  manager_pid=$!
}

cleanup() {
  [ -z "$guard_pid" ] || kill "$guard_pid" 2>/dev/null || true
  [ -z "$manager_pid" ] || kill "$manager_pid" 2>/dev/null || true
  docker rm -f "$DRILL_CLUSTER-prober" >/dev/null 2>&1 || true
}

# binary puts <package>'s build, or the given binary, in the run directory.
binary() { # <run dir> <name> <package> <given>
  if [ -n "$4" ]; then
    cp "$4" "$1/$2"
  else
    (cd lego/operator && go build -o "$1/$2" "$3")
  fi
}

run() {
  local out md t0 rolled_at="" now
  refresh_mgmt
  publish_kubeconfig
  wl get --raw /readyz >/dev/null || die "the drill cluster is not up: run '$0 up' first"
  out="$state/run-$(date -u +%Y%m%dT%H%M%SZ)"
  mkdir -p "$out"
  binary "$out" drain-guard ./cmd/drain-guard "${DRILL_GUARD:-}"
  binary "$out" manager ./cmd/manager "${DRILL_MANAGER:-}"
  trap cleanup EXIT
  operator "$out"
  log "laying the workloads out"
  place
  KUBECONFIG="$WL_KUBECONFIG" "$out/drain-guard" --capi-kubeconfig="$MGMT_KUBECONFIG" --machine-namespace="$DRILL_NS" \
    --machine-selector="$POOL_SELECTOR" \
    --health-probe-bind-address=0 --metrics-bind-address="127.0.0.1:$DRILL_METRICS_PORT" >"$out/drain-guard.log" 2>&1 &
  guard_pid=$!
  wait_for 120 "drain-guard's hook on every tenant Machine" hooked
  tenant_nodes >"$out/nodes-before.txt"
  prober
  sleep 10
  md=$(machine_deployment)
  t0=$(date +%s)
  echo "$t0" >"$out/t0"
  log "rolling $md"
  mgmt -n "$DRILL_NS" patch "$md" --type merge -p "{\"spec\":{\"rollout\":{\"after\":\"$(date -u +%FT%TZ)\"}}}" >/dev/null
  while :; do
    sample "$out"
    approve_serving_certs
    now=$(date +%s)
    if [ -z "$rolled_at" ] && rolled "$out/nodes-before.txt" && settled; then
      rolled_at=$now
      echo "$now" >"$out/rolled_at"
      log "the roll is done; sampling $DRILL_SETTLE s more"
    fi
    if [ -n "$rolled_at" ] && [ $((now - rolled_at)) -ge "$DRILL_SETTLE" ]; then break; fi
    [ $((now - t0)) -lt "$DRILL_TIMEOUT" ] || die "the roll did not finish within $DRILL_TIMEOUT s (samples in $out)"
    sleep 1
  done
  docker logs "$DRILL_CLUSTER-prober" >"$out/prober.log" 2>/dev/null
  curl -sf "http://127.0.0.1:$DRILL_METRICS_PORT/metrics" | grep '^bex_drain_guard_' >"$out/metrics.txt" || true
  mgmt -n "$DRILL_NS" get events -o json |
    jq -r --argjson t0 "$t0" '.items[] | select(.involvedObject.kind == "Machine" and (.reason == "DrainHeld" or .reason == "DrainReleased"))
      | ((.eventTime // .lastTimestamp) | sub("\\.[0-9]+"; "") | fromdate) as $at | select($at >= $t0)
      | [$at, .reason, .involvedObject.name, (.message // .note)] | @tsv' >"$out/events.tsv"
  wl -n "$WEB_NS" get events -o json |
    jq -r '.items[] | select(.involvedObject.kind == "Pod") | [(.eventTime // .lastTimestamp | sub("\\.[0-9]+"; "") | fromdate), .involvedObject.name, .reason, .message] | @tsv' |
    sort -n >"$out/pod-events.tsv"
  rm -f "$out/drain-guard" "$out/manager"
  log "records in $out"
  python3 -B scripts/tenant-roll-drill/report.py "$out"
}

down() {
  refresh_mgmt
  docker rm -f "$DRILL_CLUSTER-prober" >/dev/null 2>&1 || true
  # No drain-guard runs to release its hooks, which would hold every deletion.
  mgmt -n "$DRILL_NS" annotate machines --all "$DRAIN_HOOK-" >/dev/null 2>&1 || true
  mgmt -n "$DRILL_NS" delete cluster "$DRILL_CLUSTER" --ignore-not-found --timeout=600s
  mgmt delete namespace "$DRILL_NS" --ignore-not-found --timeout=120s
  docker rm -f -v "$NFS_CONTAINER" "$REGISTRY_CONTAINER" >/dev/null 2>&1 || true
  docker volume rm "$NFS_CONTAINER" >/dev/null 2>&1 || true
  rm -f "$MGMT_KUBECONFIG" "$WL_KUBECONFIG"
  rm -rf "$state/certs"
  log "deleted; the runs' records stay in $state"
}

hooked() { machines_json | jq -e --arg h "$DRAIN_HOOK" 'all(.items[]; .metadata.annotations[$h] != null)' >/dev/null; }

case "${1:-}" in
  up) up; storage; crds; helper_image ;;
  run) run ;;
  down) down ;;
  *) die "usage: $0 up|run|down" ;;
esac
