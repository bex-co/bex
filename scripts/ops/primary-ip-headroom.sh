#!/usr/bin/env bash
# Does the Hetzner project have Primary IPs to spare for a roll or a scale-up?
# Read-only (w5/m1151).
#
# Every Hetzner Cloud server holds one Primary IP per public address family,
# and the project has a limit. A dual-stack server takes two, an IPv4-only one
# (infra/clusterapi/overlays/hetzner-caph/README.md § Primary IPs) one. At the
# limit Hetzner refuses the server with `403 resource_limit_exceeded: Primary IP
# limit exceeded`: on 2026-12-14 the project sat at 38 of 40 and a roll's surge
# node was refused (w5/m988). This counts the project's Primary IPs, every page
# of GET /v1/primary_ips, and prints one line:
#   PASS  free >= BEX_PRIMARY_IP_SURGE_MARGIN
#   WARN  free below the margin: a roll's surge node and a scale-up beside it
#         may be refused (still exit 0)
#   FAIL  fewer than 2 free: a dual-stack server cannot be created, so no node
#         can be added or replaced (exit 1)
#   SKIP  HCLOUD_TOKEN is unset (exit 0)
# Unassigned Primary IPs (held by nothing) count against the limit too, and
# are named on the line. Those a load balancer holds are counted and named as
# well: a load balancer's public addresses are now listed as Primary IPs
# (assignee_type load_balancer, which the API reference's enum does not list
# yet), and the project's two hold four. Whether the limit counts them, the
# console's Limits page shows. Counts only: no address, id or token is printed.
#
# Env: HCLOUD_TOKEN                 Hetzner Cloud API token; it reaches curl on
#                                   stdin, never its argv (scripts/ops/lib/curl-auth.sh)
#      BEX_HCLOUD_PRIMARY_IP_LIMIT  the project's Primary IP limit. The default
#                                   of 44 is a proven lower bound, not the
#                                   limit: the most this check has counted at
#                                   once, on 2026-12-21 (40 on 20 dual-stack
#                                   servers, 4 on the load balancers; w5/m1151
#                                   Decision 2026-12-22). Below the real limit
#                                   the check can only warn early. The Cloud
#                                   API does not report the limit (no endpoint
#                                   does, and a 403 resource_limit_exceeded
#                                   names the limit, not its value): the
#                                   console's project Limits page does. That
#                                   number, or the count at which a create is
#                                   refused, replaces 44 (the history is in
#                                   infra/clusterapi/overlays/hetzner-caph/
#                                   README.md § Primary IPs).
#      BEX_PRIMARY_IP_SURGE_MARGIN  Primary IPs to keep free (default 4: two
#                                   dual-stack servers, a roll's surge node
#                                   plus one scale-up or replacement beside it)
# Exit: 0 PASS, WARN or SKIP; 1 FAIL; 2 the count could not be read or the
# settings are unusable. scripts/verify-substrate.sh runs it as its last check.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"

limit="${BEX_HCLOUD_PRIMARY_IP_LIMIT:-44}"
margin="${BEX_PRIMARY_IP_SURGE_MARGIN:-4}"
# A dual-stack server takes two, and the control plane stays dual-stack.
server_cost=2
unusable() { echo "FAIL: primary-ips: $*" >&2; exit 2; }

if [ -z "${HCLOUD_TOKEN:-}" ]; then
  echo "SKIP: primary-ips: HCLOUD_TOKEN is unset, so the Hetzner project's Primary IPs were not counted"
  exit 0
fi
[[ "$limit" =~ ^[1-9][0-9]*$ ]] || unusable "BEX_HCLOUD_PRIMARY_IP_LIMIT must be a positive integer"
[[ "$margin" =~ ^[0-9]+$ ]] || unusable "BEX_PRIMARY_IP_SURGE_MARGIN must be a non-negative integer"
# shellcheck source=scripts/ops/lib/curl-auth.sh
source "$here/lib/curl-auth.sh"

total=0 ipv4=0 ipv6=0 on_lb=0 unassigned=0 page=1
while :; do
  body="$(bex_curl_bearer HCLOUD_TOKEN --fail --silent --show-error \
    "https://api.hetzner.cloud/v1/primary_ips?per_page=50&page=$page")" \
    || unusable "the Hetzner API refused GET /v1/primary_ips (page $page); see curl's error above"
  counts="$(jq -r '(.primary_ips // error("no primary_ips")) as $ips
    | [($ips | length),
       ([$ips[] | select(.type == "ipv4")] | length),
       ([$ips[] | select(.type == "ipv6")] | length),
       ([$ips[] | select(.assignee_type == "load_balancer")] | length),
       ([$ips[] | select(.assignee_id == null)] | length),
       (.meta.pagination.next_page // 0)] | @tsv' <<<"$body" 2>/dev/null)" \
    || unusable "GET /v1/primary_ips (page $page) answered without a primary_ips list"
  read -r n v4 v6 lb idle next <<<"$counts"
  total=$((total + n)) ipv4=$((ipv4 + v4)) ipv6=$((ipv6 + v6)) on_lb=$((on_lb + lb)) unassigned=$((unassigned + idle))
  [ "$next" -ne 0 ] || break
  [ "$next" -gt "$page" ] || unusable "GET /v1/primary_ips page $page points back to page $next"
  page="$next"
done

[ "$total" -le "$limit" ] \
  || unusable "the project holds $total Primary IPs, above BEX_HCLOUD_PRIMARY_IP_LIMIT=$limit: set it to the limit the console's project Limits page shows"
free=$((limit - total))
line="$total/$limit used ($ipv4 IPv4, $ipv6 IPv6; $on_lb on load balancers, $unassigned held by nothing), $free free"
if [ "$free" -lt "$server_cost" ]; then
  echo "FAIL: primary-ips: $line: a dual-stack server takes $server_cost, so Hetzner refuses any new node, a roll's surge node or a replacement included (w5/m1151)" >&2
  exit 1
fi
if [ "$free" -lt "$margin" ]; then
  echo "WARN: primary-ips: $line, below the surge margin of $margin: a roll's surge node and a scale-up beside it may be refused with 'Primary IP limit exceeded' (w5/m1151)"
  exit 0
fi
echo "PASS: primary-ips: $line, at least the surge margin of $margin"
