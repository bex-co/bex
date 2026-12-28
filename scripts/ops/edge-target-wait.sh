#!/usr/bin/env bash
# Wait until a label-selector target of the edge load balancer carries traffic
# on every listener, so the target it replaces can go (w37/m1150/t002).
#
#   edge-target-wait.sh <load-balancer-id> <label-selector>
#
# Terraform runs this between adding a replacement target and removing the old
# one (terraform_data.traefik_workers_ready in infra/terraform/main.tf, whose
# target has create_before_destroy). It reads GET /v1/load_balancers/<id> every
# BEX_EDGE_TARGET_POLL_SECONDS (5) and exits 0 once, on each of the load
# balancer's listen ports, the target <label-selector> resolves to a server
# Hetzner reports healthy there, and to every server another target has healthy
# there: the old target's removal then takes away only servers that carry no
# traffic. It exits 1 when that has not happened within
# BEX_EDGE_TARGET_WAIT_SECONDS (300), and the apply then stops with the old
# target still in place. A target that is not on the load balancer at all (an
# add Hetzner refused, or one the provider took as already defined) waits and
# fails the same way. When the target is the load balancer's only one there is
# nothing to hand over from, so it exits 0 at once: a first install, or a
# rebuild before the edge pods run.
#
# The token is HCLOUD_TOKEN, or TF_VAR_hcloud_token as Terraform's environment
# carries it. It reaches curl on stdin (scripts/ops/lib/curl-auth.sh), and
# nothing here prints it. Read-only: one GET per poll.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
# shellcheck source=scripts/ops/lib/curl-auth.sh
source "$here/lib/curl-auth.sh"

lb_id="${1:-}"
selector="${2:-}"
if ! [[ "$lb_id" =~ ^[1-9][0-9]*$ ]] || [ -z "$selector" ] || [ "$#" -ne 2 ]; then
  echo "usage: $0 <load-balancer-id> <label-selector>" >&2
  exit 2
fi
wait_seconds="${BEX_EDGE_TARGET_WAIT_SECONDS:-300}"
poll_seconds="${BEX_EDGE_TARGET_POLL_SECONDS:-5}"
for value in "$wait_seconds" "$poll_seconds"; do
  [[ "$value" =~ ^[0-9]+$ ]] || {
    echo "BEX_EDGE_TARGET_WAIT_SECONDS and BEX_EDGE_TARGET_POLL_SECONDS must be whole seconds" >&2
    exit 2
  }
done
HCLOUD_TOKEN="${HCLOUD_TOKEN:-${TF_VAR_hcloud_token:-}}"
if [ -z "$HCLOUD_TOKEN" ]; then
  echo "HCLOUD_TOKEN (or TF_VAR_hcloud_token) is required" >&2
  exit 2
fi

# One line per poll: whether the target is there, how many other targets the
# load balancer has, how many servers the target resolves to, and its gaps:
# `<port>:none` for a listen port with no healthy server in the target, and
# `<port>:<server>` for a server another target has healthy there and this one
# does not yet ("-" when there is no gap).
summary='
  def healthy($ts; $port):
    [ $ts[] | (if .type == "label_selector" then (.targets // [])[] else . end)
      | select(any(.health_status[]?; .listen_port == $port and .status == "healthy"))
      | (.server.id // .ip.ip) | tostring ] | unique;
  def mine: .type == "label_selector" and .label_selector.selector == $selector;
  (.load_balancer.targets // []) as $targets
  | [ $targets[] | select(mine) ] as $mine
  | [ $targets[] | select(mine | not) ] as $rest
  | [ .load_balancer.services[]?.listen_port ] | sort
  | map(. as $port | healthy($mine; $port) as $have
      | (if ($have | length) == 0 then ["\($port):none"] else [] end)
        + (healthy($rest; $port) - $have | map("\($port):\(.)")))
  | add // [] | . as $gaps
  | [ ($mine | length), ($rest | length), ([ $mine[] | (.targets // [])[] ] | length),
      (if ($gaps | length) == 0 then "-" else ($gaps | join(",")) end) ]
  | @tsv'

deadline=$((SECONDS + wait_seconds))
while :; do
  if body="$(bex_curl_bearer HCLOUD_TOKEN --fail --silent --show-error \
    "https://api.hetzner.cloud/v1/load_balancers/${lb_id}" 2>&1)" &&
    line="$(jq -er --arg selector "$selector" "$summary" <<<"$body" 2>/dev/null)"; then
    read -r present others resolved gaps <<<"$line"
    if [ "$present" -eq 0 ]; then
      state="target ${selector} is not on load balancer ${lb_id}"
    elif [ "$gaps" = - ]; then
      echo "target ${selector} serves every listener with every healthy server: ${resolved} servers, ${others} other targets"
      exit 0
    elif [ "$others" -eq 0 ]; then
      echo "target ${selector} is load balancer ${lb_id}'s only target, so nothing hands over to it: ${resolved} servers, gaps ${gaps}"
      exit 0
    else
      state="target ${selector} has gaps ${gaps} (${resolved} servers)"
    fi
  else
    state="could not read load balancer ${lb_id}: ${body:0:200}"
  fi
  if [ "$SECONDS" -ge "$deadline" ]; then
    echo "after ${wait_seconds} s, ${state}; the old target stays" >&2
    exit 1
  fi
  echo "waiting: ${state}"
  sleep "$poll_seconds"
done
