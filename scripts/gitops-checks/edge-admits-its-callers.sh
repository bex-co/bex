#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/edge-admits-its-callers.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
apps="$(gitops_render prod-apps)"
sources="$(gitops_render argo-sources)"

# Production's edge pods admit anyone on the entrypoints behind the load
# balancer, only the Prometheus server on the ports it scrapes, and only each
# other on the ports of the Services the edge's values add for its pods
# (deploy/gitops/overlays/prod/edge-ingress.yaml). Every port comes from where
# it is set, the edge's values and Prometheus's scrape jobs: an entrypoint the
# policy misses, or a "from" on one, cuts off every service on it, and a missed
# metrics port loses the edge's egress readings. An entrypoint that no rule
# admits is a listener nobody can use.
echo "==> production's edge admits anyone on the load balancer's entrypoints, only Prometheus on its metrics ports and only its own pods on theirs"

prometheus='{"namespaceSelector":{"matchLabels":{"kubernetes.io/metadata.name":"monitoring"}},"podSelector":{"matchLabels":{"app.kubernetes.io/component":"server","app.kubernetes.io/name":"prometheus"}}}'

yq -o=json -I=0 'sort_keys(..)' "$apps" "$sources" | jq -rs --arg prometheus "$prometheus" '
  (.[] | select(.kind == "ArgoChartValues" and .metadata.name == "traefik") | .spec.values) as $edge
  | $edge.ports as $entrypoints
  | ([$entrypoints[] | select(.nodePort).port]) as $public
  | ([.[] | select(.kind == "ArgoChartValues" and .metadata.name == "prometheus")
      | .spec.values.serverFiles["prometheus.yml"].scrape_configs[]
      | select(any(.kubernetes_sd_configs[]?.namespaces.names[]?; . == "traefik"))
      | .relabel_configs[] | select(.target_label == "__address__").replacement | split(":")[1] | tonumber]) as $scraped
  | "want: NetworkPolicy edge-ingress {\"matchLabels\":{\"app.kubernetes.io/name\":\"traefik\"}} [\"Ingress\"]",
    ($public[] | "want: anyone -> TCP/\(.)"),
    ($scraped[] | "want: \($prometheus) -> TCP/\(.)"),
    ($edge.extraObjects[]? | select(.kind == "Service").spec.ports[]
      | "want: {\"podSelector\":{\"matchLabels\":{\"app.kubernetes.io/name\":\"traefik\"}}} -> \(.protocol // "TCP")/\(.targetPort // .port)"),
    ($entrypoints | to_entries[] | select(.value.port | IN($public[], $scraped[]) | not) | "unused: \(.key) on \(.value.port)"),
    (.[] | select(.metadata.namespace == "traefik" and (.kind | IN("NetworkPolicy", "CiliumNetworkPolicy")))
      | "got: \(.kind) \(.metadata.name) \(.spec.podSelector | tojson) \(.spec.policyTypes | tojson)",
        (.spec.ingress[]?
          | (if (.from // []) == [] then "anyone" else .from[] | tojson end) as $peer
          | (if (.ports // []) == [] then "every port"
             else .ports[] | "\(.protocol // "TCP")/\(.port)\(if .endPort then "-\(.endPort)" else "" end)" end)
          | "got: \($peer) -> \(.)"))
' | sort -u >"$check_tmp/lines"

lines() { sed -n "s/^$1: //p" "$check_tmp/lines"; }
same "$(lines want)" "$(lines got)" \
  "the network policies in traefik are not edge-ingress with the load balancer's entrypoints open to anyone, Prometheus's scrape ports to its server and the edge's own Services to its pods; change edge-ingress with the edge's values or the scrape jobs"
unused="$(lines unused)"
if [ -n "$unused" ]; then
  echo "FAIL: the edge has an entrypoint that neither the load balancer nor Prometheus connects to: $unused" >&2
  fail=1
fi
