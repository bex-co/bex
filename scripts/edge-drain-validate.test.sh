#!/usr/bin/env bash
# Self-test for scripts/edge-drain-validate.sh. Each failure it guards is silent
# until an edge roll: a missing or short graceTimeOut cuts every upload and
# answer in flight, or every native SSH session, 10 s into the roll (w6/164,
# w37/m1149), a pod grace below the longest drain lets the kubelet do the same at
# the grace, a WebSocket with no bound of its own holds its old pod for the whole
# drain, old pods with no cap leave a new one no room, required anti-affinity
# holds a new pod for the drain, a node left without an edge pod drops new
# connections (w38/002), a drain on the Recreate edge is as long with no edge,
# and a draining pod Prometheus does not scrape, or whose WebSocket meter learns
# of no drain, bills nothing it served (w37/m1149, w37/064).
#
# Method: synthetic rendered Traefik Deployments (the shape helm template
# gives) and copies of the real Prometheus Application and alert rules, one
# mutated fact per case, asserting the exit code and the message.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/.." && pwd)"
SCRIPT="$here/edge-drain-validate.sh"

fails=0
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# render <file> <strategy> <grace> <args...> — a rendered Traefik Deployment.
render() {
  local file="$1" strategy="$2" grace="$3"
  shift 3
  {
    cat <<YAML
apiVersion: apps/v1
kind: Deployment
metadata:
  name: traefik
  namespace: traefik
spec:
  strategy:
    type: $strategy
  template:
    spec:
      terminationGracePeriodSeconds: $grace
      containers:
        - name: traefik
          env:
            - name: BEX_EDGE_DRAINED_FILE
              value: /tmp/bex-edge-drained
          args:
            - "--entryPoints.ssh.address=:2222/tcp"
YAML
    local arg
    for arg in "$@"; do
      printf '            - "%s"\n' "$arg"
    done
  } >"$file"
}

# Both releases' bound for an upgraded connection, and production's drains.
UPGRADED=("--entryPoints.web.transport.lifeCycle.upgradedGraceTimeOut=10s" "--entryPoints.websecure.transport.lifeCycle.upgradedGraceTimeOut=10s")
HTTP=("--entryPoints.web.transport.lifeCycle.graceTimeOut=16800s" "--entryPoints.websecure.transport.lifeCycle.graceTimeOut=16800s")
SSH="--entryPoints.ssh.transport.lifeCycle.graceTimeOut=3600s"

# spread <file> [<yq update>] — add the production topology spread, replica
# count, preStop pause and cap on draining pods, then an optional mutation.
spread() {
  yq -i '.spec.template.spec.topologySpreadConstraints = [{"labelSelector": {"matchLabels": {"app.kubernetes.io/name": "traefik", "app.kubernetes.io/instance": "traefik-traefik"}}, "topologyKey": "kubernetes.io/hostname", "whenUnsatisfiable": "DoNotSchedule", "matchLabelKeys": ["pod-template-hash"], "maxSkew": 1}]' "$1"
  yq -i '.spec.replicas = 3 | .spec.template.spec.containers[0].lifecycle.preStop.sleep.seconds = 60' "$1"
  yq -i '.spec.template.spec.containers[0].env += [{"name": "BEX_EDGE_MAX_DRAINING", "value": "4"}]' "$1"
  if [ -n "${2:-}" ]; then yq -i "$2" "$1"; fi
}

# fixture <name> — a passing set of inputs; echoes the fixture dir.
fixture() {
  local dir="$tmp/$1"
  mkdir -p "$dir"
  render "$dir/base.yaml" Recreate 60 "${UPGRADED[@]}"
  render "$dir/prod.yaml" RollingUpdate 16920 "$SSH" "${HTTP[@]}" "${UPGRADED[@]}"
  spread "$dir/prod.yaml"
  cp "$root/deploy/gitops/base/prometheus.yaml" "$dir/prometheus.yaml"
  cp "$root/deploy/gitops/base/rules/alerting_rules.yml" "$dir/alerting_rules.yml"
  echo "$dir"
}

# scrape_keep <dir> <job> <yaml list> <regex> — rewrite one job's keep rule.
scrape_keep() {
  local values
  values="$(yq ".spec.source.helm.values" "$1/prometheus.yaml" | yq "
    (.serverFiles.\"prometheus.yml\".scrape_configs[] | select(.job_name == \"$2\") |
      .relabel_configs[] | select(.action == \"keep\")) |= {\"source_labels\": $3, \"action\": \"keep\", \"regex\": \"$4\"}")"
  VALUES="$values" yq -i '.spec.source.helm.values = strenv(VALUES)' "$1/prometheus.yaml"
}

# expect <name> <dir> <0|1> [<message fragment>]
expect() {
  local name="$1" dir="$2" want="$3" fragment="${4:-}" out rc=0
  out="$(TRAEFIK_BASE_RENDER="$dir/base.yaml" TRAEFIK_PROD_RENDER="$dir/prod.yaml" \
    PROMETHEUS_APP="$dir/prometheus.yaml" ALERT_RULES="$dir/alerting_rules.yml" bash "$SCRIPT" 2>&1)" || rc=$?
  if [ "$rc" != "$want" ]; then
    echo "FAIL [$name]: exit $rc, want $want; output: $out" >&2
    fails=$((fails + 1))
  elif [ -n "$fragment" ] && ! grep -qF -- "$fragment" <<<"$out"; then
    echo "FAIL [$name]: output lacks '$fragment': $out" >&2
    fails=$((fails + 1))
  else
    echo "ok   [$name]"
  fi
}

# The real Prometheus Application with the production layout passes.
dir="$(fixture pass)"
expect "the drains, their grace and cap, the spread and the scrapes pass" "$dir" 0

dir="$(fixture hour-in-minutes)"
render "$dir/prod.yaml" RollingUpdate 16920 "--entryPoints.ssh.transport.lifeCycle.graceTimeOut=60m" "${HTTP[@]}" "${UPGRADED[@]}"
spread "$dir/prod.yaml"
expect "the hour spelled 60m passes" "$dir" 0

dir="$(fixture no-hour)"
render "$dir/prod.yaml" RollingUpdate 16920 "${HTTP[@]}" "${UPGRADED[@]}"
spread "$dir/prod.yaml"
expect "no ssh graceTimeOut (Traefik's 10 s) fails" "$dir" 1 "ssh entrypoint graceTimeOut is ''"

dir="$(fixture short-hour)"
render "$dir/prod.yaml" RollingUpdate 16920 "--entryPoints.ssh.transport.lifeCycle.graceTimeOut=600s" "${HTTP[@]}" "${UPGRADED[@]}"
spread "$dir/prod.yaml"
expect "a 10-minute ssh graceTimeOut fails" "$dir" 1 "graceTimeOut is '600s'"

dir="$(fixture no-http-drain)"
render "$dir/prod.yaml" RollingUpdate 16920 "$SSH" "${HTTP[0]}" "${UPGRADED[@]}"
spread "$dir/prod.yaml"
expect "no websecure graceTimeOut (Traefik's 10 s) fails" "$dir" 1 "websecure entrypoint graceTimeOut is ''"

dir="$(fixture short-http-drain)"
render "$dir/prod.yaml" RollingUpdate 16920 "$SSH" "--entryPoints.web.transport.lifeCycle.graceTimeOut=100m" "${HTTP[1]}" "${UPGRADED[@]}"
spread "$dir/prod.yaml"
expect "a 100-minute web graceTimeOut fails" "$dir" 1 "web entrypoint graceTimeOut is '100m'"

dir="$(fixture short-pod-grace)"
spread "$dir/prod.yaml" '.spec.template.spec.terminationGracePeriodSeconds = 16800'
expect "a pod grace equal to the HTTP drain fails" "$dir" 1 "terminationGracePeriodSeconds is '16800'"

dir="$(fixture no-upgraded-bound)"
render "$dir/prod.yaml" RollingUpdate 16920 "$SSH" "${HTTP[@]}" "${UPGRADED[0]}"
spread "$dir/prod.yaml"
expect "a production websecure with no upgraded bound fails" "$dir" 1 "the prod Traefik release gives the websecure entrypoint upgradedGraceTimeOut ''"

dir="$(fixture long-upgraded-bound)"
render "$dir/base.yaml" Recreate 60 "${UPGRADED[1]}" "--entryPoints.web.transport.lifeCycle.upgradedGraceTimeOut=1m"
expect "a minute's upgraded bound on the base web fails" "$dir" 1 "the base Traefik release gives the web entrypoint upgradedGraceTimeOut '1m'"

dir="$(fixture no-cap)"
yq -i 'del(.spec.template.spec.containers[0].env[] | select(.name == "BEX_EDGE_MAX_DRAINING"))' "$dir/prod.yaml"
expect "no cap on the pods that drain on a node fails" "$dir" 1 "names BEX_EDGE_MAX_DRAINING ''"

dir="$(fixture cap-past-the-alert)"
yq -i '(.spec.template.spec.containers[0].env[] | select(.name == "BEX_EDGE_MAX_DRAINING") | .value) = "5"' "$dir/prod.yaml"
expect "a cap the room alert does not watch for fails" "$dir" 1 "EdgeRollRoomLow does not watch for '7 * max"

dir="$(fixture anti-affinity)"
yq -i '.spec.template.spec.affinity.podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution = [{"labelSelector": {"matchLabels": {"app.kubernetes.io/name": "traefik"}}, "topologyKey": "kubernetes.io/hostname"}]' "$dir/prod.yaml"
expect "required pod anti-affinity fails" "$dir" 1 "required pod anti-affinity (kubernetes.io/hostname)"

dir="$(fixture no-spread)"
yq -i 'del(.spec.template.spec.topologySpreadConstraints)' "$dir/prod.yaml"
expect "no topology spread fails" "$dir" 1 "exactly the topology spread"

dir="$(fixture soft-spread)"
spread "$dir/prod.yaml" '.spec.template.spec.topologySpreadConstraints[0].whenUnsatisfiable = "ScheduleAnyway"'
expect "a ScheduleAnyway spread fails" "$dir" 1 "exactly the topology spread"

dir="$(fixture all-revisions-spread)"
spread "$dir/prod.yaml" 'del(.spec.template.spec.topologySpreadConstraints[0].matchLabelKeys)'
expect "a spread that counts the old release too fails" "$dir" 1 "exactly the topology spread"

dir="$(fixture two-replicas)"
spread "$dir/prod.yaml" '.spec.replicas = 2'
expect "fewer replicas than platform nodes fails" "$dir" 1 "has '2' replicas for '3' platform nodes"

dir="$(fixture no-prestop)"
spread "$dir/prod.yaml" 'del(.spec.template.spec.containers[0].lifecycle)'
expect "no preStop pause fails" "$dir" 1 "preStop sleep is 'null' s"

dir="$(fixture grace-without-prestop)"
spread "$dir/prod.yaml" '.spec.template.spec.terminationGracePeriodSeconds = 16860'
expect "a pod grace that leaves out the preStop pause fails" "$dir" 1 "terminationGracePeriodSeconds is '16860'"

dir="$(fixture recreate-drain)"
render "$dir/base.yaml" Recreate 3660 "$SSH" "${UPGRADED[@]}"
expect "an hour's drain on the Recreate edge fails" "$dir" 1 "rolls with Recreate but sets an ssh graceTimeOut (3600s)"

dir="$(fixture recreate-http-drain)"
render "$dir/base.yaml" Recreate 3660 "--entryPoints.websecure.transport.lifeCycle.graceTimeOut=600s" "${UPGRADED[@]}"
expect "an HTTP drain on the Recreate edge fails" "$dir" 1 "rolls with Recreate but sets an websecure graceTimeOut (600s)"

dir="$(fixture http-drain-past-grace)"
render "$dir/prod.yaml" RollingUpdate 16920 "$SSH" "${HTTP[0]}" "--entryPoints.websecure.transport.lifeCycle.graceTimeOut=5h" "${UPGRADED[@]}"
spread "$dir/prod.yaml"
expect "a pod grace short of the longest HTTP drain fails" "$dir" 1 "the longest graceTimeOut (18000 s)"

dir="$(fixture grace-without-scrape-wait)"
spread "$dir/prod.yaml" '.spec.template.spec.terminationGracePeriodSeconds = 16890'
expect "a pod grace that leaves out the metrics entrypoint's last scrape fails" "$dir" 1 "terminationGracePeriodSeconds is '16890'"

ready='["__meta_kubernetes_pod_label_app_kubernetes_io_name", "__meta_kubernetes_pod_ready"]'
for job in traefik traefik-websocket-meter traefik-request-hold; do
  dir="$(fixture "scrape-ready-only-$job")"
  scrape_keep "$dir" "$job" "$ready" 'traefik;true'
  expect "Prometheus job $job dropping a draining pod fails" "$dir" 1 "Prometheus job $job keeps"
done

for release in base prod; do
  dir="$(fixture "no-drained-file-$release")"
  yq -i 'del(.spec.template.spec.containers[0].env)' "$dir/$release.yaml"
  expect "the $release release naming no drained file fails" "$dir" 1 "the $release Traefik release names BEX_EDGE_DRAINED_FILE ''"
done
dir="$(fixture drained-file-off-the-volume)"
yq -i '.spec.template.spec.containers[0].env[0].value = "/data/bex-edge-drained"' "$dir/prod.yaml"
expect "a drained file off /tmp fails" "$dir" 1 "names BEX_EDGE_DRAINED_FILE '/data/bex-edge-drained'"

if [ "$fails" -ne 0 ]; then
  echo "$fails case(s) failed" >&2
  exit 1
fi
echo "edge-drain-validate self-test: all cases passed"
