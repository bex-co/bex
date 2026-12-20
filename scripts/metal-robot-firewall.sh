#!/usr/bin/env bash
# Sets the Hetzner Robot firewall of a bare-metal sandbox host (w6/m331): the
# second layer under the host's own nftables filter (sandbox-metal.yaml,
# bex_host_fw), which is the stateful one. Cloud Firewalls do not cover
# dedicated servers, and the node must expose what a Cloud node's
# bex-app-nodes firewall does: SSH and ICMP (infra/terraform/main.tf).
#
# Robot's firewall is stateless, so beside SSH and ICMP it admits the replies
# the node's own outbound traffic needs: TCP with ACK set, DNS and NTP replies,
# and UDP to the ephemeral ports. Everything else is discarded at Hetzner's
# edge, before it reaches the server: the kubelet (10250), VXLAN (8472) and
# the NodePorts never answer from the internet. It also filters the vSwitch
# VLAN, which carries every cluster path (the API server's calls to the
# kubelet, WireGuard between nodes), so its first rule admits the bex network,
# 10.10.0.0/16: without it `kubectl exec` timed out against the node
# (2026-12-13). IPv6 is left to the host filter:
# a stateless rule set would also drop neighbour discovery. Output keeps
# Hetzner's default (mail ports blocked, everything else allowed).
#
# Usage:  scripts/metal-robot-firewall.sh <Robot server number>
# Env:    HETZNER_ROBOT_USER, HETZNER_ROBOT_PASSWORD (else read from the
#         repository-root .env); DRY_RUN=1 prints the form without calling Robot.
set -euo pipefail
cd "$(dirname "$0")/.."

server="${1:?usage: metal-robot-firewall.sh <Robot server number>}"
case "$server" in '' | *[!0-9]*) echo "metal-robot-firewall: server number must be numeric" >&2; exit 2 ;; esac

form=(
  status=active
  filter_ipv6=false
  whitelist_hos=true
  "rules[input][0][name]=bex network" "rules[input][0][ip_version]=ipv4" "rules[input][0][src_ip]=10.10.0.0/16" "rules[input][0][action]=accept"
  "rules[input][1][name]=icmp" "rules[input][1][ip_version]=ipv4" "rules[input][1][protocol]=icmp" "rules[input][1][action]=accept"
  "rules[input][2][name]=ssh" "rules[input][2][ip_version]=ipv4" "rules[input][2][protocol]=tcp" "rules[input][2][dst_port]=22" "rules[input][2][action]=accept"
  "rules[input][3][name]=tcp replies" "rules[input][3][ip_version]=ipv4" "rules[input][3][protocol]=tcp" "rules[input][3][tcp_flags]=ack" "rules[input][3][action]=accept"
  "rules[input][4][name]=dns replies" "rules[input][4][ip_version]=ipv4" "rules[input][4][protocol]=udp" "rules[input][4][src_port]=53" "rules[input][4][action]=accept"
  "rules[input][5][name]=ntp replies" "rules[input][5][ip_version]=ipv4" "rules[input][5][protocol]=udp" "rules[input][5][src_port]=123" "rules[input][5][action]=accept"
  "rules[input][6][name]=udp replies" "rules[input][6][ip_version]=ipv4" "rules[input][6][protocol]=udp" "rules[input][6][dst_port]=32768-65535" "rules[input][6][action]=accept"
  "rules[output][0][name]=Block mail ports" "rules[output][0][ip_version]=ipv4" "rules[output][0][protocol]=tcp" "rules[output][0][dst_port]=25,465" "rules[output][0][action]=discard"
  "rules[output][1][name]=Allow all" "rules[output][1][action]=accept"
)

if [ "${DRY_RUN:-0}" = 1 ]; then
  printf '%s\n' "${form[@]}"
  exit 0
fi

if [ -z "${HETZNER_ROBOT_USER:-}" ] || [ -z "${HETZNER_ROBOT_PASSWORD:-}" ]; then
  # shellcheck source=scripts/ops/lib/env-file.sh
  . scripts/ops/lib/env-file.sh
  bex_load_env ./.env >/dev/null
fi
[ -n "${HETZNER_ROBOT_USER:-}" ] && [ -n "${HETZNER_ROBOT_PASSWORD:-}" ] || {
  echo "metal-robot-firewall: HETZNER_ROBOT_USER/HETZNER_ROBOT_PASSWORD are not set (.env)" >&2
  exit 1
}
args=()
for f in "${form[@]}"; do args+=(--data-urlencode "$f"); done
# The credentials reach curl on stdin as a config line, never on its command
# line (the here-string form of scripts/ops/lib/curl-auth.sh).
curl -fsS -K - -X POST "https://robot-ws.your-server.de/firewall/$server" "${args[@]}" \
  <<<"user = \"$HETZNER_ROBOT_USER:$HETZNER_ROBOT_PASSWORD\"" |
  python3 -c 'import json,sys; f=json.load(sys.stdin)["firewall"]; print("robot firewall", f["server_number"], f["status"], len(f["rules"]["input"]), "input rules")'
