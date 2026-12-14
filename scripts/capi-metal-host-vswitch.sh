#!/usr/bin/env bash
# Adds a bare-metal host's vSwitch address to the NICs CAPH recorded for it
# (w6/m331, infra/clusterapi/overlays/hetzner-caph/sandbox-metal.yaml).
#
# CAPH approves a kubelet's serving certificate only when every IP in it is an
# address of the machine, and a bare-metal machine's addresses are the NICs it
# found in the host's rescue system (spec.status.hardwareDetails.nics). The
# rescue system has no VLAN, so the node's InternalIP, its vSwitch address,
# is never among them, and CAPH would Deny every serving CSR the kubelet
# sends: `kubectl exec` and `logs` would fail on the node. CAPH collects the
# NICs once, when the host first registers, and never again, so this adds the
# vSwitch address beside them once. Run it after the host has registered
# (its NICs are set) and before the kubelet's first CSR; it is a no-op when the
# address is already there. A re-created HetznerBareMetalHost needs it again.
#
# The address comes from the bootstrap's own table in sandbox-metal.yaml, so
# the two cannot disagree.
#
# Usage:  scripts/capi-metal-host-vswitch.sh <HetznerBareMetalHost name>
# Env:    CAPI_NAMESPACE (default bex-capi), METAL_OVERLAY_FILE, KUBECONFIG
set -euo pipefail
cd "$(dirname "$0")/.."

NS="${CAPI_NAMESPACE:-bex-capi}"
MANIFEST="${METAL_OVERLAY_FILE:-infra/clusterapi/overlays/hetzner-caph/sandbox-metal.yaml}"
host="${1:?usage: capi-metal-host-vswitch.sh <HetznerBareMetalHost name>}"
die() {
  echo "capi-metal-host-vswitch: $*" >&2
  exit 1
}

json="$(kubectl -n "$NS" get hetznerbaremetalhost "$host" -o json)"
server_id="$(jq -r '.spec.serverID' <<<"$json")"
case "$server_id" in '' | *[!0-9]*) die "host $host has no numeric serverID" ;; esac
addr="$(grep -oE "bm-bex-${server_id}\) VSWITCH_ADDR=[0-9./]+" "$MANIFEST" | sed 's/.*VSWITCH_ADDR=//' | head -1)"
[ -n "$addr" ] || die "no vSwitch address for server $server_id in $MANIFEST"

nics="$(jq -c '.spec.status.hardwareDetails.nics // empty' <<<"$json")"
[ -n "$nics" ] || die "host $host has no recorded NICs yet: wait until it has registered"
if jq -e --arg a "$addr" 'any(.[]; .ip == $a)' <<<"$nics" >/dev/null; then
  echo "$host already lists $addr"
  exit 0
fi
# The VLAN rides the NIC that carries the public IPv4 address.
mac="$(jq -r '[.[] | select(.ip | test("^[0-9]+\\.[0-9]+\\.[0-9]+\\.[0-9]+(/|$)"))][0].mac // empty' <<<"$nics")"
[ -n "$mac" ] || die "host $host lists no IPv4 NIC to put the VLAN on"

patch="$(jq -cn --arg a "$addr" --arg m "$mac" \
  '[{op: "add", path: "/spec/status/hardwareDetails/nics/-", value: {name: "vlan4000", model: "Robot vSwitch, VLAN 4000", mac: $m, ip: $a}}]')"
kubectl -n "$NS" patch hetznerbaremetalhost "$host" --type=json -p "$patch" >/dev/null
echo "$host now lists $addr"
