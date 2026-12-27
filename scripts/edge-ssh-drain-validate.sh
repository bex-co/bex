#!/usr/bin/env bash
# What an edge roll keeps: open SSH sessions, new connections, and the meters of
# what a draining pod serves (w37/m1149). The edge's half of Render's SSH maintenance hour (w6/164) — pure client-side,
# no cluster. Render "gives existing connections one hour before automatically
# closing them" when it maintains the infrastructure behind SSH
# (render.com/docs/ssh). The ssh-gateway gives that hour on its own release
# (w6/m482); Traefik sits in front of it on :22, and before w6/164 a Traefik
# roll closed every native SSH session 10 s after the old pod's SIGTERM.
#
# Over the rendered Traefik releases and the Prometheus Application:
#
#   1. Production gives the `ssh` entrypoint's open streams at least an hour
#      (transport.lifeCycle.graceTimeOut), and the pod's grace period covers
#      its preStop pause, that hour and Traefik's own close, or the kubelet kills the drain.
#   2. Production spreads its pods with a hostname topology spread, never with
#      required pod anti-affinity. The scheduler counts a terminating pod for
#      anti-affinity but not for a topology spread, so under anti-affinity the
#      roll's second new pod waits Pending behind a draining old pod for the
#      hour, and the edge runs two releases for that hour.
#      The spread counts one release at a time (matchLabelKeys), so a roll puts
#      one new pod on every node.
#   3. No node is left without an edge pod by a roll (w38/002): one replica per
#      platform node, and a preStop pause in which an old pod still serves while
#      its node's new pod becomes Ready. The load balancer takes 30 to 75 s to
#      see a node lose its only edge pod, and connections sent there hang.
#   4. The base edge, one hostNetwork pod rolled with Recreate, keeps the
#      default grace on every entrypoint: Recreate starts the new pod only
#      after the old one exits, so an hour's drain there is an hour with no
#      edge.
#   5. Prometheus scrapes a draining Traefik pod for the traefik,
#      traefik-websocket-meter and traefik-request-hold jobs until it exits
#      (w37/m1149, w37/064): bex's Traefik build keeps its metrics entrypoint
#      open until the HTTP entrypoints have drained and a scrape has read
#      bex_edge_drained (traefik-patches/0010), and a scrape of the WebSocket
#      meter has read the drained file BEX_EDGE_DRAINED_FILE names, which both
#      releases set (traefik-patches/0012), so what it served in its drain is
#      billed and egressquery judges the pod on its own.
#   6. The pod grace covers the preStop pause, the longest drain of any
#      entrypoint, the metrics entrypoint's wait for its last scrape and
#      Traefik's own close (w37/m1149).
#
# Called by scripts/gitops-validate.sh with the manifests it renders;
# scripts/edge-ssh-drain-validate.test.sh drives it against fixtures.
# Requires: yq v4.
set -euo pipefail
cd "$(dirname "$0")/.."

TRAEFIK_BASE_RENDER="${TRAEFIK_BASE_RENDER:?the rendered base Traefik release}"
TRAEFIK_PROD_RENDER="${TRAEFIK_PROD_RENDER:?the rendered production Traefik release}"
PROMETHEUS_APP="${PROMETHEUS_APP:-deploy/gitops/base/prometheus.yaml}"
CLUSTER_MANIFEST="${CLUSTER_MANIFEST:-infra/clusterapi/overlays/hetzner-caph/cluster.yaml}"
HOUR=3600
# Traefik's own close stage after the bound (Server.Close panics after 10 s),
# with room to spare.
CLOSE_MARGIN=30
# How long the metrics entrypoint waits, after the others drained, for a scrape
# to read bex_edge_drained (traefik-patches/0010's drainedScrapeWait).
DRAINED_SCRAPE_WAIT=30
# Traefik's default graceTimeOut, for an entrypoint that sets none.
DEFAULT_DRAIN=10
# The least an old pod serves on, for a new one that must first pull its image.
MIN_PRESTOP=60
SPREAD='{"labelSelector":{"matchLabels":{"app.kubernetes.io/instance":"traefik-traefik","app.kubernetes.io/name":"traefik"}},"matchLabelKeys":["pod-template-hash"],"maxSkew":1,"topologyKey":"kubernetes.io/hostname","whenUnsatisfiable":"DoNotSchedule"}'

fail=0

# seconds <duration> — a whole number of s, m or h (Traefik's spelling) in
# seconds, or nothing for any other spelling.
seconds() {
  [[ "$1" =~ ^([0-9]+)([smh])$ ]] || return 0
  case "${BASH_REMATCH[2]}" in
    s) echo $((10#${BASH_REMATCH[1]})) ;;
    m) echo $((10#${BASH_REMATCH[1]} * 60)) ;;
    h) echo $((10#${BASH_REMATCH[1]} * 3600)) ;;
  esac
}

deployment() { yq -N "select(.kind == \"Deployment\") | $1" "$2"; }

# arg <render> <entrypoint> <lifeCycle key> — the rendered flag's value.
arg() {
  deployment ".spec.template.spec.containers[] | select(.name == \"traefik\") | .args[] | select(test(\"^--entryPoints\\.$2\\.transport\\.lifeCycle\\.$3=\")) | sub(\"^[^=]*=\"; \"\")" "$1"
}
ssh_grace_arg() { arg "$1" ssh graceTimeOut; }

prod_drain="$(ssh_grace_arg "$TRAEFIK_PROD_RENDER")"
prod_drain_s="$(seconds "$prod_drain")"
# The longest drain of any entrypoint the grace must cover.
longest_drain=0
for ep in ssh web websecure; do
  value="$(arg "$TRAEFIK_PROD_RENDER" "$ep" graceTimeOut)"
  drain="$DEFAULT_DRAIN"
  [ -z "$value" ] || drain="$(seconds "$value")"
  [[ "$drain" =~ ^[0-9]+$ ]] && ((drain > longest_drain)) && longest_drain="$drain"
done
prod_pod_grace="$(deployment '.spec.template.spec.terminationGracePeriodSeconds' "$TRAEFIK_PROD_RENDER")"
prod_prestop="$(deployment '.spec.template.spec.containers[] | select(.name == "traefik") | .lifecycle.preStop.sleep.seconds' "$TRAEFIK_PROD_RENDER")"
if ! [[ "$prod_prestop" =~ ^[0-9]+$ ]] || ((prod_prestop < MIN_PRESTOP)); then
  echo "FAIL: production Traefik preStop sleep is '$prod_prestop' s, want at least $MIN_PRESTOP: an old edge pod otherwise closes its listeners while the load balancer and kube-proxy still send it connections (w38/002)" >&2
  fail=1
  prod_prestop=0
fi
if ! [[ "$prod_drain_s" =~ ^[0-9]+$ ]] || ((prod_drain_s < HOUR)); then
  echo "FAIL: production Traefik ssh entrypoint graceTimeOut is '$prod_drain', want at least ${HOUR}s: a Traefik roll otherwise closes every native SSH session 10 s after the old pod's SIGTERM, where Render gives them an hour (w6/164)" >&2
  fail=1
elif ! [[ "$prod_pod_grace" =~ ^[0-9]+$ ]] || ((prod_pod_grace < prod_prestop + longest_drain + DRAINED_SCRAPE_WAIT + CLOSE_MARGIN)); then
  echo "FAIL: production Traefik terminationGracePeriodSeconds is '$prod_pod_grace', want at least the preStop sleep ($prod_prestop s) plus the longest graceTimeOut ($longest_drain s) plus the metrics entrypoint's ${DRAINED_SCRAPE_WAIT} s wait for its last scrape plus ${CLOSE_MARGIN} s, or the kubelet kills a draining edge pod mid-session (w6/164, w37/m1149)" >&2
  fail=1
fi


platform_nodes="$(yq -N 'select(.kind == "MachineDeployment" and .metadata.name == "bex-platform") | .metadata.annotations."cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size"' "$CLUSTER_MANIFEST")"
prod_replicas="$(deployment '.spec.replicas' "$TRAEFIK_PROD_RENDER")"
if ! [[ "$platform_nodes" =~ ^[0-9]+$ ]] || [ "$prod_replicas" != "$platform_nodes" ]; then
  echo "FAIL: production Traefik has '$prod_replicas' replicas for '$platform_nodes' platform nodes, want one per node: a roll otherwise moves the edge off a node the load balancer still sends to for up to 75 s (w38/002)" >&2
  fail=1
fi

prod_required="$(deployment '.spec.template.spec.affinity.podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution[]? | .topologyKey' "$TRAEFIK_PROD_RENDER")"
prod_spread="$(yq -N -o=json -I=0 'select(.kind == "Deployment") | .spec.template.spec.topologySpreadConstraints[]? | sort_keys(..)' "$TRAEFIK_PROD_RENDER" | grep -cxF "$SPREAD" || true)"
if [ -n "$prod_required" ]; then
  echo "FAIL: production Traefik uses required pod anti-affinity ($prod_required): the scheduler counts a draining pod for it, so a roll's new pod waits up to an hour behind the first old one; spread with a topology spread constraint instead (w6/164)" >&2
  fail=1
fi
if [ "$prod_spread" != 1 ]; then
  echo "FAIL: production Traefik must carry exactly the topology spread $SPREAD (one pod of each release per node; terminating pods are not counted, and without matchLabelKeys the old release counts too, so two new pods could share a node and leave another empty) (w6/164, w38/002)" >&2
  fail=1
fi

base_strategy="$(deployment '.spec.strategy.type' "$TRAEFIK_BASE_RENDER")"
for ep in ssh web websecure; do
  base_drain="$(arg "$TRAEFIK_BASE_RENDER" "$ep" graceTimeOut)"
  if [ "$base_strategy" = Recreate ] && [ -n "$base_drain" ]; then
    echo "FAIL: the base Traefik release rolls with Recreate but sets an $ep graceTimeOut ($base_drain): its new pod would start only after the old one drained, with no edge meanwhile; set a drain in the production overlay only (w6/164, w37/m1149)" >&2
    fail=1
  fi
done

# keep <job> — the job's pod keep rule, as JSON.
keep() {
  yq -N -o=json -I=0 "
    .spec.source.helm.values | from_yaml |
    .serverFiles.\"prometheus.yml\".scrape_configs[] | select(.job_name == \"$1\") |
    .relabel_configs[] | select(.action == \"keep\") | {\"src\": .source_labels, \"regex\": .regex}" "$PROMETHEUS_APP"
}
running='{"src":["__meta_kubernetes_pod_label_app_kubernetes_io_name","__meta_kubernetes_pod_phase"],"regex":"traefik;Running"}'
for job in traefik traefik-websocket-meter traefik-request-hold; do
  if [ "$(keep "$job")" != "$running" ]; then
    echo "FAIL: Prometheus job $job keeps '$(keep "$job")', want every Running traefik pod, a draining one included (source_labels [__meta_kubernetes_pod_label_app_kubernetes_io_name, __meta_kubernetes_pod_phase], regex traefik;Running): what a draining edge pod serves, and holds, is otherwise never read, and its answers are never billed (w37/m1149, w37/064)" >&2
    fail=1
  fi
done

# drained_file <render> — the drained file the Traefik container names.
drained_file() {
  deployment '.spec.template.spec.containers[] | select(.name == "traefik") | .env[]? | select(.name == "BEX_EDGE_DRAINED_FILE") | .value' "$1"
}
for release in base prod; do
  render="$TRAEFIK_BASE_RENDER"
  [ "$release" = base ] || render="$TRAEFIK_PROD_RENDER"
  if [[ "$(drained_file "$render")" != /tmp/* ]]; then
    echo "FAIL: the $release Traefik release names BEX_EDGE_DRAINED_FILE '$(drained_file "$render")', want a file under /tmp, the pod's emptyDir: bex's Traefik build hands its drain to the WebSocket meter through it and serves until that meter has been scraped reading it, so without it a draining pod's WebSocket egress is never billed (traefik-patches/0012, w37/064)" >&2
    fail=1
  fi
done

exit "$fail"
