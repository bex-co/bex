#!/usr/bin/env bash
# The bare-metal host's Robot firewall rule set (scripts/metal-robot-firewall.sh,
# w6/m331): the bex network comes first, since Robot also filters the vSwitch
# VLAN and leaving it out cut the API server off the kubelet (2026-12-13);
# from the internet only SSH and ICMP open a connection.
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
form="$(DRY_RUN=1 bash "$repo_root/scripts/metal-robot-firewall.sh" 3121194)"
fails=0
fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}
grep -qx 'rules\[input\]\[0\]\[src_ip\]=10.10.0.0/16' <<<"$form" || fail "input rule 0 must admit the bex network (vSwitch traffic)"
grep -qx 'rules\[input\]\[0\]\[action\]=accept' <<<"$form" || fail "input rule 0 must accept"
grep -qx 'status=active' <<<"$form" || fail "the firewall must be active"
dst_ports="$(grep -E '^rules\[input\]\[[0-9]+\]\[dst_port\]=' <<<"$form" | cut -d= -f2 | sort -u | tr '\n' ' ')"
[ "$dst_ports" = "22 32768-65535 " ] || fail "only SSH and the UDP reply range may be opened by destination port, got: $dst_ports"
grep -q 'rules\[input\]\[[0-9]*\]\[tcp_flags\]=ack' <<<"$form" || fail "TCP must be admitted only as replies (ACK set) beyond SSH"
if bash "$repo_root/scripts/metal-robot-firewall.sh" 31x >/dev/null 2>&1; then fail "a non-numeric server number must be refused"; fi
[ "$fails" -eq 0 ] || { echo "metal-robot-firewall: $fails failure(s)" >&2; exit 1; }
echo "PASS metal-robot-firewall"
