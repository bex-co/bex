#!/usr/bin/env bash
# Fail a worker of the local CAPD cluster outright and time each kind of bex
# workload back to serving (w10/m779, ADR004 § A node that fails outright).
#
#   bash scripts/node-loss-drill.sh setup         # NFS server, attachable class, workloads on two drill nodes
#   bash scripts/node-loss-drill.sh steer NS APP  # also put a real App's pods there (its events)
#   bash scripts/node-loss-drill.sh run           # fail the node the workloads run on, time each kind back
#   bash scripts/node-loss-drill.sh teardown      # remove everything setup made, release the drill nodes
#
# The drill takes two of the tenant pool's workers that run nothing of anyone
# else's (scale the pool first: `kubectl scale md` on the mgmt cluster), labels
# and taints them bex.co/drill=node-loss so no other pod lands there, and runs
# its workloads in $DRILL_NS. `run` kills node A's container (no drain, no
# shutdown: SIGKILL, as a power cut; or, with DRILL_FAILURE=hang, freezes it
# as a hung kernel would; or, with DRILL_FAILURE=held, cuts it while pg-ha's
# standby waits for the answer to its new WAL receiver's first command, which
# CloudNativePG without patch 0006 never fails over from, w1/m1202) and polls until every kind answers again or
# $DRILL_TIMEOUT seconds pass. It prints each kind's time back, what held it,
# and any moment a ReadWriteOnce volume was attached to two nodes.
#
# The failed node is left to the cluster: its MachineHealthCheck replaces it,
# or the node fence (lego/operator/cmd/node-fence) fences it when that runs
# against this cluster with --provider=docker. Re-run setup before the next run.
set -euo pipefail

cd "$(dirname "$0")/.."
export KUBECONFIG="${KUBECONFIG:-$PWD/infra/local/bex.kubeconfig}"
DRILL_NS="${DRILL_NS:-dev-10-drill}"
DRILL_TIMEOUT="${DRILL_TIMEOUT:-1200}"
CSI_NS=bex-drill-csi
NFS_CONTAINER=bex-drill-nfs
LABEL=bex.co/drill
# web, disk, kv, pg, pg-ha and zot: the kinds the prober answers for.
PROBED=6
dir=scripts/node-loss-drill

log() { printf '%s %s\n' "$(date -u +%T)" "$*" >&2; }
die() { log "error: $*"; exit 1; }
iso() { date -u -r "$1" +%FT%TZ 2>/dev/null || date -u -d "@$1" +%FT%TZ; }

drill_nodes() { kubectl get nodes -l "$LABEL=node-loss" -o jsonpath='{range .items[*]}{.metadata.name}{"\n"}{end}' | sort; }

# node_pair sets a and b, the drill's two nodes; the workloads prefer a.
node_pair() {
  { read -r a; read -r b; } < <(drill_nodes) || true
  [ -n "${a:-}" ] && [ -n "${b:-}" ] || die "no drill nodes; run setup first"
}

# pick_nodes labels Ready tenant workers that run no pod outside a DaemonSet,
# kube-system or the drill's own namespaces until the drill has two.
pick_nodes() {
  local have need pods free=()
  have=$(drill_nodes | wc -l | tr -d ' ')
  need=$((2 - have))
  [ "$need" -gt 0 ] || return 0
  pods=$(kubectl get pods -A -o json | jq -r --arg ns "$DRILL_NS" --arg csi "$CSI_NS" '.items[]
    | select(.spec.nodeName != null and .status.phase != "Succeeded" and .status.phase != "Failed")
    | select((.metadata.ownerReferences // []) | map(.kind) | index("DaemonSet") | not)
    | select(.metadata.namespace != "kube-system" and .metadata.namespace != $ns and .metadata.namespace != $csi)
    | .spec.nodeName' | sort -u)
  while read -r n; do
    if [ -n "$n" ] && ! grep -qx "$n" <<<"$pods"; then free+=("$n"); fi
  done < <(kubectl get nodes -l "bex.co/pool=tenant,!node-role.kubernetes.io/control-plane,!$LABEL" -o json |
    jq -r '.items[] | select(any(.status.conditions[]; .type == "Ready" and .status == "True")) | .metadata.name')
  [ "${#free[@]}" -ge "$need" ] || die "need $need more tenant worker(s) that run nobody else's pods, found ${#free[@]} (scale the pool: KUBECONFIG=infra/local/bex-mgmt.kubeconfig kubectl scale md <tenant-0 md> --replicas=N)"
  for n in "${free[@]:0:need}"; do
    kubectl taint node "$n" "$LABEL=node-loss:NoSchedule" --overwrite >/dev/null
    kubectl label node "$n" "$LABEL=node-loss" --overwrite >/dev/null
    # An empty-looking node is the autoscaler's first pick for removal.
    kubectl annotate node "$n" cluster-autoscaler.kubernetes.io/scale-down-disabled=true --overwrite >/dev/null
    log "drill node: $n"
  done
}

nfs_server() {
  if [ -z "$(docker ps -q --filter "name=^${NFS_CONTAINER}$")" ]; then
    docker rm -f "$NFS_CONTAINER" >/dev/null 2>&1 || true
    docker volume create "$NFS_CONTAINER" >/dev/null
    # The image exports /exports; an overlay filesystem cannot be exported, so
    # it is a volume.
    docker run -d --privileged --name "$NFS_CONTAINER" --network kind --restart unless-stopped \
      -v "$NFS_CONTAINER:/exports" registry.k8s.io/e2e-test-images/volume/nfs:1.4 >/dev/null
  fi
  docker inspect "$NFS_CONTAINER" -f '{{.NetworkSettings.Networks.kind.IPAddress}}'
}

# render FILE [KEY=VALUE...] substitutes the drill's placeholders in a file of
# $dir, and @KEY@ for each pair given.
render() {
  local file=$1 args=(-e "s|@NS@|$DRILL_NS|g" -e "s|@NODE_A@|$a|g" -e "s|@NODE_B@|$b|g") kv
  shift
  for kv in "$@"; do args+=(-e "s|@${kv%%=*}@|${kv#*=}|g"); done
  sed "${args[@]}" "$dir/$file"
}

# drill_pods prints the drill's workload pods (not the prober or the seed Job)
# as JSON objects.
drill_pods() {
  kubectl -n "$DRILL_NS" get pods -o json |
    jq -c '.items[] | select(.metadata.labels.drill != "prober" and (.metadata.name | startswith("seed-") | not))'
}

placement() {
  drill_pods | jq -r '[.metadata.name, (.spec.nodeName // "-"), (.metadata.labels["cnpg.io/instanceRole"] // ""),
    (if .metadata.deletionTimestamp then "terminating" else .status.phase end)] | @tsv' | sort | column -t >&2
}

# all_up reads prober lines on stdin and succeeds when every probed kind's
# last state is up.
all_up() { [ "$(awk '{s[$2]=$3} END {for (k in s) if (s[k]=="up") n++; print n+0}')" -eq "$PROBED" ]; }

setup() {
  pick_nodes
  local a b ip
  node_pair
  ip=$(nfs_server)
  log "NFS server $NFS_CONTAINER at $ip"
  sed "s|@NFS_SERVER@|$ip|" "$dir/csi-nfs.yaml" | kubectl apply -f - >/dev/null
  kubectl -n "$CSI_NS" rollout status deploy/csi-nfs-controller --timeout=300s >/dev/null
  kubectl -n "$CSI_NS" rollout status ds/csi-nfs-node --timeout=300s >/dev/null
  # The prober reads the CNPG app Secrets, so it starts once they exist.
  render workloads.yaml | kubectl apply -f - >/dev/null
  log "waiting for the workloads on $a"
  local deadline=$((SECONDS + 900)) w
  until kubectl -n "$DRILL_NS" get cluster.postgresql.cnpg.io pg pg-ha -o jsonpath='{.items[*].status.readyInstances}' 2>/dev/null | grep -qx '1 2'; do
    [ "$SECONDS" -lt "$deadline" ] || die "CNPG Clusters not ready after 15 minutes"
    sleep 5
  done
  for w in deploy/web deploy/worker deploy/disk sts/kv sts/zot deploy/prober; do
    kubectl -n "$DRILL_NS" rollout status "$w" --timeout=600s >/dev/null
  done
  kubectl -n "$DRILL_NS" delete job seed-zot --ignore-not-found >/dev/null
  render seed-zot.yaml | kubectl -n "$DRILL_NS" apply -f - >/dev/null
  kubectl -n "$DRILL_NS" wait --for=condition=Complete job/seed-zot --timeout=300s >/dev/null
  placement
  until kubectl -n "$DRILL_NS" logs deploy/prober --tail=-1 2>/dev/null | all_up; do
    [ "$SECONDS" -lt "$deadline" ] || die "the prober does not see every kind up"
    sleep 3
  done
  log "ready: every kind serves from $a; run: bash scripts/node-loss-drill.sh run"
}

pg_ha() { kubectl -n "$DRILL_NS" exec -i "$1" -c postgres -- "${@:2}"; }

# hold_receiver PRIMARY STANDBY gives the standby a new WAL receiver whose
# first command, IDENTIFY_SYSTEM, the primary's kernel acknowledges and its
# PostgreSQL never answers. The walsender logs each command before it runs it
# (log_replication_commands), so with the logger stopped and its pipe full it
# waits there.
hold_receiver() {
  local primary=$1 standby=$2 held
  # shellcheck disable=SC2016 # expands in the pod
  pg_ha "$primary" bash -c 'for p in /proc/[0-9]*; do
      case "$(tr "\0" " " <"$p/cmdline")" in "postgres: "*": logger "*) kill -STOP "${p#/proc/}" && exit ;; esac
    done 2>/dev/null; exit 1' || die "no PostgreSQL logger to stop in $primary"
  # Fills the pipe, then waits on it until the node is gone. Short lines, so
  # that no room is left for the walsender's.
  pg_ha "$primary" psql -qc "DO \$\$ BEGIN FOR i IN 1..5000 LOOP RAISE LOG ''; END LOOP; END \$\$" >/dev/null 2>&1 &
  sleep 3
  # Not pg_terminate_backend: it refuses an auxiliary process.
  # shellcheck disable=SC2016 # expands in the pod
  pg_ha "$standby" bash -c 'kill -TERM "$(psql -Atqc "SELECT pid FROM pg_stat_wal_receiver")"'
  for _ in $(seq 1 30); do
    held=$(pg_ha "$standby" psql -Atqc "SELECT w.pid FROM pg_stat_wal_receiver w JOIN pg_stat_activity USING (pid)
      WHERE wait_event = 'LibpqwalreceiverReceive' AND now() - backend_start > '3s'
        AND last_msg_receipt_time - backend_start < '2s'")
    [ -z "$held" ] || { log "WAL receiver $held of $standby waits for an answer from $primary"; return; }
    sleep 1
  done
  die "$standby's new WAL receiver is not held"
}

run() {
  local a b
  node_pair
  kubectl -n "$DRILL_NS" logs deploy/prober --tail=-1 2>/dev/null | all_up || die "not every kind is up"
  local primary
  primary=$(kubectl -n "$DRILL_NS" get pods -l cnpg.io/cluster=pg-ha,cnpg.io/instanceRole=primary -o jsonpath='{.items[0].metadata.name} {.items[0].spec.nodeName}')
  local pod=${primary% *} standby; primary=${primary#* }
  standby=$(kubectl -n "$DRILL_NS" get pods -l cnpg.io/cluster=pg-ha,cnpg.io/instanceRole=replica -o jsonpath='{.items[0].metadata.name}')
  [ "$primary" = "$a" ] || log "warning: pg-ha's primary runs on $primary, not $a; its failover is not exercised"
  placement

  local out; out=$(mktemp -d "${TMPDIR:-/tmp}/node-loss-drill.XXXXXX")
  log "timeline in $out"
  # The prober runs on node b and logs only changes: follow it into a file.
  kubectl -n "$DRILL_NS" logs -f deploy/prober --tail=-1 >"$out/prober.log" 2>/dev/null &
  local follow=$!
  # shellcheck disable=SC2064 # $follow is meant to expand now
  trap "kill $follow 2>/dev/null || true" EXIT
  local failure=${DRILL_FAILURE:-cut}
  if [ "$failure" = held ]; then
    [ "$primary" = "$a" ] || die "held needs pg-ha's primary on $a"
    hold_receiver "$pod" "$standby"
  fi
  # The standby's WAL receiver, twice a second: CloudNativePG starts no
  # failover while there is one.
  pg_ha "$standby" psql -Atq -F ' ' >"$out/receiver.log" 2>/dev/null \
    <<<'SELECT extract(epoch FROM now()), (SELECT pid FROM pg_stat_wal_receiver) \watch 0.5' &
  # shellcheck disable=SC2064 # $follow and $! are meant to expand now
  trap "kill $follow $! 2>/dev/null || true" EXIT
  local t0; t0=$(date -u +%s)
  case "$failure" in
    cut | held)
      # A CAPD node restarts on failure; a power cut does not. Docker may
      # give up waiting for the exit of a node with many processes and
      # mounts; the container still dies.
      docker update --restart=no "$a" >/dev/null
      # Off the network first, or its dying processes close their connections,
      # which a power cut never does.
      docker network disconnect -f kind "$a"
      docker kill "$a" >/dev/null 2>&1 || true
      ;;
    hang)
      # A hung kernel: every process frozen, the server still "running", so
      # only a power-off ends it.
      docker pause "$a" >/dev/null
      ;;
    *) die "DRILL_FAILURE must be cut, hang or held" ;;
  esac
  log "$failure: $a at $(iso "$t0")"

  local deadline=$((SECONDS + DRILL_TIMEOUT)) now=0 pods
  while [ "$SECONDS" -lt "$deadline" ]; do
    now=$(($(date -u +%s) - t0))
    kubectl get node "$a" -o json 2>/dev/null |
      jq -r --arg t "$now" '[$t, (.status.conditions[] | select(.type=="Ready") | .status), ([.spec.taints[]?.key] | join(","))] | @tsv' >>"$out/node.tsv" ||
      printf '%s\tgone\t\n' "$now" >>"$out/node.tsv"
    pods=$(drill_pods)
    jq -r --arg t "$now" '[$t, .metadata.name, (.spec.nodeName // "-"), (if .metadata.deletionTimestamp then "terminating" else .status.phase end),
      ((.status.conditions // [] | map(select(.type=="Ready"))[0].status) // "-"), (.metadata.labels["cnpg.io/instanceRole"] // "")] | @tsv' \
      <<<"$pods" >>"$out/pods.tsv"
    # Every attached VolumeAttachment, to find a volume attached to two nodes.
    kubectl get volumeattachments -o json |
      jq -r --arg t "$now" '.items[] | select(.status.attached == true) | [$t, .spec.source.persistentVolumeName, .spec.nodeName] | @tsv' >>"$out/attachments.tsv"
    # Done once every kind answers again and the worker is Ready elsewhere.
    if [ "$now" -ge 30 ] && all_up <"$out/prober.log" &&
      jq -se --arg a "$a" 'any(.[]; (.metadata.name | startswith("worker-")) and .spec.nodeName != $a and .metadata.deletionTimestamp == null
        and any(.status.conditions // [] | .[]; .type == "Ready" and .status == "True"))' <<<"$pods" >/dev/null; then
      break
    fi
    sleep 2
  done

  kubectl -n "$DRILL_NS" get events -o json |
    jq -r '.items[] | [(.lastTimestamp // .eventTime // ""), .reason, .involvedObject.name, ((.count // 1) | tostring), (.message | gsub("\n"; " "))] | @tsv' \
      >"$out/events.tsv"
  python3 -I "$dir/report.py" "$out" "$t0" "$a" "$now"
  log "raw timeline: $out"
}

steer() {
  local ns=${1:?usage: steer NAMESPACE APP} app=${2:?usage: steer NAMESPACE APP} a b
  node_pair
  DRILL_NS=$ns render steer.yaml "APP=$app" | kubectl apply -f - >/dev/null
  # An App pod mounts the operator's own image (the health probe), which
  # `mock-cluster.sh operator` imported only onto the nodes it found then.
  local img n tar
  img=$(kubectl -n bex-system get deploy bex-controller-manager -o jsonpath='{.spec.template.spec.containers[0].image}' 2>/dev/null || true)
  if [ -n "$img" ] && docker image inspect "$img" >/dev/null 2>&1; then
    tar=$(mktemp "${TMPDIR:-/tmp}/node-loss-drill-image.XXXXXX")
    docker save "$img" -o "$tar"
    for n in "$a" "$b"; do
      docker exec -i "$n" ctr -n k8s.io images import - <"$tar" >/dev/null
    done
    rm -f "$tar"
    log "imported $img onto the drill nodes"
  fi
  log "pods of $ns/$app now land on the drill nodes, preferring $a; restart the App to move its running instance"
}

teardown() {
  kubectl delete mutatingadmissionpolicybinding,mutatingadmissionpolicy bex-drill-steer --ignore-not-found >/dev/null 2>&1 || true
  kubectl delete ns "$DRILL_NS" --ignore-not-found --wait=true --timeout=300s >/dev/null || true
  kubectl delete -f "$dir/csi-nfs.yaml" --ignore-not-found >/dev/null 2>&1 || true
  local n
  for n in $(drill_nodes); do
    kubectl taint node "$n" "$LABEL=node-loss:NoSchedule-" >/dev/null 2>&1 || true
    kubectl label node "$n" "$LABEL-" >/dev/null 2>&1 || true
    kubectl annotate node "$n" cluster-autoscaler.kubernetes.io/scale-down-disabled- >/dev/null 2>&1 || true
  done
  docker rm -f "$NFS_CONTAINER" >/dev/null 2>&1 || true
  docker volume rm "$NFS_CONTAINER" >/dev/null 2>&1 || true
  log "torn down; scale the tenant pool back when done"
}

case "${1:-}" in
  setup) setup ;;
  run) run ;;
  steer) shift; steer "$@" ;;
  teardown) teardown ;;
  *) echo "usage: bash scripts/node-loss-drill.sh setup|run|steer NAMESPACE APP|teardown" >&2; exit 2 ;;
esac
