# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w37/m1149, w6/164: a Traefik roll lets HTTP requests in flight finish and gives
# open native SSH sessions Render's hour, ends WebSockets 10 s in, leaves every
# new pod room beside the draining ones and no node without an edge pod (w38/002),
# and Prometheus scrapes the draining pod's meters until it exits, its WebSocket
# meter told of the drain through the drained file (w37/064)
# (scripts/edge-drain-validate.sh).
echo "==> a Traefik roll drains HTTP requests and native SSH, ends WebSockets early and meters what it drains, without stalling, dropping new connections or failing egress windows (w37/m1149, w6/164, w38/002)"
TRAEFIK_BASE_RENDER="$tmp/traefik-base.yaml" TRAEFIK_PROD_RENDER="$tmp/traefik-prod.yaml" \
  bash scripts/edge-drain-validate.sh || fail=1

check_fixed_edge_nodeport() {
  local label="$1" manifest="$2" service="$3" port_name="$4" expected="$5"
  local service_type traffic_policy node_port lb_name
  service_type="$(yq -N "select(.kind == \"Service\" and .metadata.name == \"$service\") | .spec.type" "$manifest" | tr -d '\n')"
  traffic_policy="$(yq -N "select(.kind == \"Service\" and .metadata.name == \"$service\") | .spec.externalTrafficPolicy" "$manifest" | tr -d '\n')"
  node_port="$(yq -N "select(.kind == \"Service\" and .metadata.name == \"$service\") | .spec.ports[] | select(.name == \"$port_name\") | .nodePort" "$manifest" | tr -d '\n')"
  lb_name="$(yq -N "select(.kind == \"Service\" and .metadata.name == \"$service\") | .metadata.annotations.\"load-balancer.hetzner.cloud/name\"" "$manifest" | tr -d '\n')"
  if [ "$service_type" != NodePort ] || [ "$traffic_policy" != Local ] || [ "$node_port" != "$expected" ] || { [ -n "$lb_name" ] && [ "$lb_name" != null ]; }; then
    echo "FAIL: $label must render NodePort $expected with externalTrafficPolicy=Local and no hcloud LB adoption annotation (got type=$service_type policy=$traffic_policy nodePort=$node_port annotation=$lb_name)" >&2
    fail=1
  fi
}
