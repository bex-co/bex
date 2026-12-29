#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/cert-manager-controller-egress-is-allow-only.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

echo "==> cert-manager's controller reaches only DNS, the API server, Traefik and public addresses"
name=cert-manager-egress
policy="$(yq -o=json -I=0 "select(.kind == \"CiliumNetworkPolicy\" and .metadata.namespace == \"cert-manager\" and .metadata.name == \"$name\") | .spec" \
  "$(gitops_render prod-apps)" | jq -cS .)"
if [ -z "$policy" ]; then
  echo "FAIL: production renders no CiliumNetworkPolicy cert-manager/$name, so the controller reaches any address" >&2
  exit 1
fi

# What the policy holds, and what stops when a line is gone. Ports are listed
# for each CIDR, and a line given twice counts twice, so no second rule can
# carry a port or an exception for the first.
wanted() {
  cat <<'EOT'
selects {"matchLabels":{"app.kubernetes.io/component":"controller","app.kubernetes.io/name":"cert-manager"}}|it covers other pods than the controller, or none
default-denies egress|it refuses nothing
{"toEndpoints":[{"matchLabels":{"k8s:io.kubernetes.pod.namespace":"kube-system","k8s:k8s-app":"kube-dns"}}]} on ANY/53|the controller resolves no name
{"toEntities":["kube-apiserver"]} on TCP/443|the controller loses the API server
{"toEntities":["kube-apiserver"]} on TCP/6443|the controller loses the API server, whose backend Cilium sees on 6443
{"toEndpoints":[{"matchLabels":{"app.kubernetes.io/name":"traefik","k8s:io.kubernetes.pod.namespace":"traefik"}}]} on TCP/8000|HTTP-01 checks fail once Cilium balances Services
{"toEndpoints":[{"matchLabels":{"app.kubernetes.io/name":"traefik","k8s:io.kubernetes.pod.namespace":"traefik"}}]} on TCP/8443|HTTP-01 checks fail once Cilium balances Services
EOT
  local cidr range
  for cidr in 0.0.0.0/0 ::/0; do
    cat <<EOT
$cidr|public addresses are closed
$cidr on TCP/80|HTTP-01 checks fail
$cidr on TCP/443|no ACME server is reached, nor Cloudflare's API
$cidr on UDP/53|DNS-01 certificates stop renewing
$cidr on TCP/53|DNS-01 certificates stop renewing when an answer outgrows UDP
EOT
  done
  for range in 0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 127.0.0.0/8 169.254.0.0/16 172.16.0.0/12 \
    192.0.0.0/24 192.168.0.0/16 198.18.0.0/15 224.0.0.0/3; do
    echo "0.0.0.0/0 except $range|a range that is not public is open"
  done
  for range in ::1/128 fc00::/7 fe80::/10 ff00::/8; do
    echo "::/0 except $range|a range that is not public is open"
  done
}

got="$(jq -r '
  "selects \(.endpointSelector)",
  (if .enableDefaultDeny == {egress: true} then "default-denies egress" else empty end),
  (del(.endpointSelector, .enableDefaultDeny, .egress) | keys[]),
  (.egress[]?
    | [(.toPorts // [{}])[]
        | if .ports then .ports[] | "\(.protocol)/\(.port)" + (if .endPort then "-\(.endPort)" else "" end) else "every port" end] as $ports
    | (.toPorts[]? | del(.ports) | select(. != {}) | tostring),
      (del(.toPorts, .toCIDRSet) as $peer | if .toCIDRSet and $peer == {} then empty else "\($peer) on \($ports[])" end),
      (.toCIDRSet[]? | .cidr, "\(.cidr) on \($ports[])", "\(.cidr) except \(.except[]?)"))
' <<<"$policy" | sort)"
while IFS='|' read -r line stops; do
  grep -qxF -- "$line" <<<"$got" && continue
  echo "FAIL: cert-manager/$name lacks '$line': $stops" >&2
  fail=1
done < <(wanted)
while IFS= read -r line; do
  echo "FAIL: cert-manager/$name holds '$line', which the controller does not need or which overrides a rule it does" >&2
  fail=1
done < <(comm -23 - <(wanted | cut -d '|' -f 1 | sort) <<<"$got")

# In base it would reach installs whose own edge is not a public address to
# Cilium, where every HTTP-01 check would then fail.
if grep -rqF "name: $name" "${GITOPS_BASE:-deploy/gitops/base}"; then
  echo "FAIL: $name is in deploy/gitops/base; it belongs in overlays/prod, since HTTP-01 checks would fail elsewhere" >&2
  fail=1
fi
