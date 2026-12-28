#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/monitoring-admits-its-callers.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
apps="$(gitops_render prod-apps)"
operator="$(gitops_render bex-operator-prod)"

# From bex-system, monitoring admits the workloads that use Loki or Prometheus,
# each on that one port, and nothing else (allow-bex-system-loki and
# allow-bex-system-prometheus in deploy/gitops/base/network-policies.yaml). Two
# comparisons hold it: the rules are exactly the ones below, so no rule reaches
# further; and the workloads they select are exactly those whose manifest names
# either service, so a renamed label or a new caller fails here and not on
# production, where it would cut the dashboard's logs or the operator's readings.
echo "==> monitoring admits from bex-system exactly the workloads that use Loki or Prometheus, each on its port"

loki='{"matchLabels":{"app.kubernetes.io/name":"loki"}} TCP/3100'
prometheus='{"matchLabels":{"app.kubernetes.io/component":"server","app.kubernetes.io/name":"prometheus"}} TCP/9090'
api='{"matchLabels":{"app.kubernetes.io/name":"bex-api"}}'
forwarder='{"matchLabels":{"app.bex.co/component":"log-forwarder"}}'
manager='{"matchLabels":{"control-plane":"controller-manager"}}'

yq -o=json -I=0 'sort_keys(..)' "$apps" "$operator" | jq -rs --arg loki "$loki" --arg prometheus "$prometheus" '
  # Every rule in monitoring that can take a bex-system pod: {to, peer}. A peer
  # without a namespaceSelector is a monitoring pod, and an ipBlock matches no
  # pod under Cilium. A selector that does not name its namespace, and a rule
  # without "from", count as taking bex-system.
  [ .[] | select(.kind == "NetworkPolicy" and .metadata.namespace == "monitoring") | .spec
    | (.podSelector | tojson) as $pods | (.ingress // [])[]
    | ([(.ports // [])[] | "\(.protocol // "TCP")/\(.port)\(if .endPort then "-\(.endPort)" else "" end)"] | join(",")) as $ports
    | (.from // [{namespaceSelector: {}}])[]
    | select(.namespaceSelector and (.namespaceSelector.matchLabels["kubernetes.io/metadata.name"] // "bex-system") == "bex-system")
    | {to: "\($pods) \(if $ports == "" then "every port" else $ports end)", peer: (.podSelector // {})} ] as $rules
  | [ .[] | select(.metadata.namespace == "bex-system")
      | {name: .metadata.name, pod: (.spec.jobTemplate.spec.template // .spec.template)} | select(.pod.spec.containers) ] as $workloads
  | ($rules[] | "rule: \(.peer | tojson) -> \(.to)"),
    # A Cilium policy that admits to monitoring adds to these rules.
    (.[] | select(.kind == "CiliumNetworkPolicy" and .metadata.namespace == "monitoring" and (.spec.ingress or .specs))
      | "rule: CiliumNetworkPolicy \(.metadata.name)"),
    ($workloads[] | .name as $name | (.pod.metadata.labels // {}) as $labels | $rules[]
      | select($labels + .peer.matchLabels == $labels) | "admitted: \($name) -> \(.to)"),
    ($workloads[] | .name as $name
      | .pod.spec | .. | strings | capture("//(?<host>[a-z0-9-]+)\\.monitoring[.:/]").host
      | "caller: \($name) -> \({loki: $loki, "prometheus-server": $prometheus}[.] // .)")
' | sort -u >"$check_tmp/lines"

lines() { sed -n "s/^$1: //p" "$check_tmp/lines"; }
# same WANT GOT MESSAGE: compare two sorted lists, one entry a line.
same() {
  [ "$1" != "$2" ] || return 0
  echo "FAIL: $3" >&2
  diff <(printf '%s\n' "$1") <(printf '%s\n' "$2") | sed -n 's/^</  missing:/p; s/^>/  extra:  /p' >&2 || true
  fail=1
}
same "$(printf '%s\n' "$api -> $loki" "$forwarder -> $loki" "$api -> $prometheus" "$forwarder -> $prometheus" "$manager -> $prometheus" | sort)" \
  "$(lines rule)" "monitoring's rules for bex-system are not the five this check names"
same "$(lines caller)" "$(lines admitted)" \
  "the bex-system workloads monitoring admits are not the ones whose manifests name Loki or Prometheus; change allow-bex-system-loki, allow-bex-system-prometheus and this check with the manifest"
