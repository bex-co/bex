#!/usr/bin/env bash
# What an edge roll keeps: the HTTP requests and SSH sessions in flight, new
# connections, the meters of what a draining pod serves, and room for the next
# roll's pods (w6/164, w38/002, w37/m1149). Pure client-side, no cluster.
#
# Render's edge lets an upload in flight finish across its releases, and its SSH
# maintenance "gives existing connections one hour before automatically closing
# them" (render.com/docs/ssh). Traefik's default is 10 s for both.
#
# Over the rendered Traefik releases, the Prometheus Application and the alert
# rules:
#
#   1. Production drains the `web` and `websecure` entrypoints for at least
#      16,800 s and the `ssh` one for at least an hour
#      (transport.lifeCycle.graceTimeOut).
#   2. The pod grace covers the preStop pause, the longest drain of any
#      entrypoint, the metrics entrypoint's wait for its last scrape and
#      Traefik's own close, or the kubelet kills the drain.
#   3. Both HTTP entrypoints of both releases end an upgraded connection, a
#      WebSocket, 10 s into a drain (upgradedGraceTimeOut, traefik-patches/0009),
#      as Cloudflare's code releases end them. It would else hold its old pod for
#      the whole HTTP drain.
#   4. Production bounds how many old pods may drain on one node
#      (BEX_EDGE_MAX_DRAINING, traefik-patches/0033), and EdgeRollRoomLow watches
#      that each platform node has room for these, the pod that serves and the
#      one a roll starts. Without the bound, releases close to one another leave
#      old pods on a node until a new one waits Pending.
#   5. Production spreads its pods with a hostname topology spread, never with
#      required pod anti-affinity. The scheduler counts a terminating pod for
#      anti-affinity but not for a topology spread, so under anti-affinity the
#      roll's second new pod waits Pending behind a draining old pod, and the
#      edge runs two releases meanwhile.
#      The spread counts one release at a time (matchLabelKeys), so a roll puts
#      one new pod on every node.
#   6. No node is left without an edge pod by a roll (w38/002): one replica per
#      platform node, and a preStop pause in which an old pod still serves while
#      its node's new pod becomes Ready. The load balancer takes 30 to 75 s to
#      see a node lose its only edge pod, and connections sent there hang.
#   7. The base edge, one hostNetwork pod rolled with Recreate, keeps the
#      default grace on every entrypoint: Recreate starts the new pod only
#      after the old one exits, so a drain there is as long with no edge.
#   8. Prometheus scrapes a draining Traefik pod for the traefik,
#      traefik-websocket-meter and traefik-request-hold jobs until it exits
#      (w37/m1149, w37/064): bex's Traefik build keeps its metrics entrypoint
#      open until the HTTP entrypoints have drained and a scrape has read
#      bex_edge_drained (traefik-patches/0010), and a scrape of the WebSocket
#      meter has read the drained file BEX_EDGE_DRAINED_FILE names, which both
#      releases set (traefik-patches/0012), so what it served in its drain is
#      billed and egressquery judges the pod on its own.
#
# Called by scripts/gitops-validate.sh with the manifests it renders;
# scripts/edge-drain-validate.test.sh drives it against fixtures.
# Requires: yq v4.
set -euo pipefail
cd "$(dirname "$0")/.."

TRAEFIK_BASE_RENDER="${TRAEFIK_BASE_RENDER:?the rendered base Traefik release}"
TRAEFIK_PROD_RENDER="${TRAEFIK_PROD_RENDER:?the rendered production Traefik release}"
PROMETHEUS_APP="${PROMETHEUS_APP:-deploy/gitops/base/prometheus.yaml}"
CLUSTER_MANIFEST="${CLUSTER_MANIFEST:-infra/clusterapi/overlays/hetzner-caph/cluster.yaml}"
ALERT_RULES="${ALERT_RULES:-deploy/gitops/base/rules/alerting_rules.yml}"
HOUR=3600
# The 10,800 s an upload may take (readTimeout) plus Render's 100 minutes for its
# answer (docs/ADR022-tenant-isolation.md § An edge roll's drain).
HTTP_DRAIN=16800
# An upgraded connection's bound in a drain.
UPGRADED_BOUND=10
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

prod_drain="$(arg "$TRAEFIK_PROD_RENDER" ssh graceTimeOut)"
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
for ep in web websecure; do
  drain="$(arg "$TRAEFIK_PROD_RENDER" "$ep" graceTimeOut)"
  drain_s="$(seconds "$drain")"
  if ! [[ "$drain_s" =~ ^[0-9]+$ ]] || ((drain_s < HTTP_DRAIN)); then
    echo "FAIL: production Traefik $ep entrypoint graceTimeOut is '$drain', want at least ${HTTP_DRAIN}s: an edge roll otherwise cuts the uploads and answers in flight, which Render's edge lets finish (w37/m1149)" >&2
    fail=1
  fi
done
if ! [[ "$prod_drain_s" =~ ^[0-9]+$ ]] || ((prod_drain_s < HOUR)); then
  echo "FAIL: production Traefik ssh entrypoint graceTimeOut is '$prod_drain', want at least ${HOUR}s: a Traefik roll otherwise closes every native SSH session 10 s after the old pod's SIGTERM, where Render gives them an hour (w6/164)" >&2
  fail=1
elif ! [[ "$prod_pod_grace" =~ ^[0-9]+$ ]] || ((prod_pod_grace < prod_prestop + longest_drain + DRAINED_SCRAPE_WAIT + CLOSE_MARGIN)); then
  echo "FAIL: production Traefik terminationGracePeriodSeconds is '$prod_pod_grace', want at least the preStop sleep ($prod_prestop s) plus the longest graceTimeOut ($longest_drain s) plus the metrics entrypoint's ${DRAINED_SCRAPE_WAIT} s wait for its last scrape plus ${CLOSE_MARGIN} s, or the kubelet kills a draining edge pod mid-session (w6/164, w37/m1149)" >&2
  fail=1
fi

# container_env <render> <name> — the value the Traefik container's variable has.
container_env() {
  deployment ".spec.template.spec.containers[] | select(.name == \"traefik\") | .env[]? | select(.name == \"$2\") | .value" "$1"
}
max_draining="$(container_env "$TRAEFIK_PROD_RENDER" BEX_EDGE_MAX_DRAINING)"
if ! [[ "$max_draining" =~ ^[1-9][0-9]*$ ]]; then
  echo "FAIL: production Traefik names BEX_EDGE_MAX_DRAINING '$max_draining', want a count of pods: edge rolls close to one another otherwise leave old pods draining on a node until a new one finds no room there (traefik-patches/0033, w37/m1149)" >&2
  fail=1
else
  room="$((max_draining + 2)) * max by (resource) (kube_pod_container_resource_requests{namespace=\"traefik\", container=\"traefik\"})"
  watched="$(yq -N '.groups[].rules[] | select(.alert == "EdgeRollRoomLow") | .expr' "$ALERT_RULES" | tr -s ' \n' ' ')"
  if [[ "$watched" != *"$room"* ]]; then
    echo "FAIL: EdgeRollRoomLow does not watch for '$room', the room a platform node needs for the $max_draining old edge pods that may drain on it (BEX_EDGE_MAX_DRAINING), the one that serves and the one a roll starts (w37/m1149)" >&2
    fail=1
  fi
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
  echo "FAIL: production Traefik uses required pod anti-affinity ($prod_required): the scheduler counts a draining pod for it, so a roll's new pod waits behind the first old one for as long as it drains; spread with a topology spread constraint instead (w6/164)" >&2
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

for release in base prod; do
  render="$TRAEFIK_BASE_RENDER"
  [ "$release" = base ] || render="$TRAEFIK_PROD_RENDER"
  for ep in web websecure; do
    bound="$(arg "$render" "$ep" upgradedGraceTimeOut)"
    if [ "$(seconds "$bound")" != "$UPGRADED_BOUND" ]; then
      echo "FAIL: the $release Traefik release gives the $ep entrypoint upgradedGraceTimeOut '$bound', want ${UPGRADED_BOUND}s: a WebSocket on a draining edge pod otherwise keeps it for its whole HTTP drain, where an edge roll ends one ${UPGRADED_BOUND} s in, as Cloudflare's releases do (w37/m1149)" >&2
      fail=1
    fi
  done
  drained_file="$(container_env "$render" BEX_EDGE_DRAINED_FILE)"
  if [[ "$drained_file" != /tmp/* ]]; then
    echo "FAIL: the $release Traefik release names BEX_EDGE_DRAINED_FILE '$drained_file', want a file under /tmp, the pod's emptyDir: bex's Traefik build hands its drain to the WebSocket meter through it and serves until that meter has been scraped reading it, so without it a draining pod's WebSocket egress is never billed (traefik-patches/0012, w37/064)" >&2
    fail=1
  fi
done

exit "$fail"
