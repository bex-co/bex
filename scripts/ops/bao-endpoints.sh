#!/usr/bin/env bash
# Shared OpenBao endpoint resolution for bao-init.sh / bao-k8s-auth.sh.
# Sourced, never executed directly — defines one function:
#
#   bao_resolve_endpoints [namespace]   builds the ordered list of reachable
#       OpenBao endpoints and sets the global array `bao_urls` (plus
#       `bao_leader` = its first element, the raft leader). When BAO_ADDR is
#       set, that single off-cluster endpoint is the list. Otherwise every
#       OpenBao pod is port-forwarded directly — the `openbao` Service
#       round-robins across sealed+unsealed members, so per-pod is the only
#       reliable target in HA (docs/ADR013-secrets.md §3). Pods are visited in ordinal
#       order so openbao-0 leads init. Launches background port-forwards
#       (scripts/ops/lib/port-forward.sh), each on a local port the kernel
#       picks, which the caller's trap stops with pf_stop_all.
#
# Keeping this logic in one place is what lets both prod-deploy scripts target
# the leader directly instead of the round-robin Service (the HA fix
# bao-init.sh already had, now shared with bao-k8s-auth.sh).
# shellcheck source=scripts/ops/lib/require-bash.sh
. "$(dirname "${BASH_SOURCE[0]}")/lib/require-bash.sh"
# shellcheck source=scripts/ops/lib/port-forward.sh
. "$(dirname "${BASH_SOURCE[0]}")/lib/port-forward.sh"

bao_resolve_endpoints() {
  require_bash 4
  local NS="${1:-secrets}"
  bao_urls=()
  if [ -n "${BAO_ADDR:-}" ]; then
    bao_urls=("$BAO_ADDR")
  else
    local pods=() pod local_url ready
    mapfile -t pods < <(kubectl -n "$NS" get pods -l app.kubernetes.io/name=openbao \
      -o jsonpath='{.items[*].metadata.name}' 2>/dev/null | tr ' ' '\n' | sort)
    [ "${#pods[@]}" -gt 0 ] || { echo "error: no openbao pods found in ns $NS (is the OpenBao rollout done?)" >&2; exit 1; }
    for pod in "${pods[@]}"; do
      pf_start kubectl -n "$NS" -- "pod/$pod" 8200 \
        || { echo "error: no port-forward to pod/$pod in ns $NS" >&2; exit 1; }
      local_url="http://$pf_addr"
      # Wait until OpenBao answers through it: a seal-status body with a
      # `sealed` field, not just any response.
      ready=""
      for _ in $(seq 1 30); do
        if curl -sf "$local_url/v1/sys/seal-status" 2>/dev/null | yq -e 'has("sealed")' - >/dev/null 2>&1; then
          ready=1; break
        fi
        sleep 2
      done
      [ -n "$ready" ] || { echo "error: pod/$pod never answered a valid OpenBao seal-status through its port-forward" >&2; exit 1; }
      bao_urls+=("$local_url")
    done
  fi
  # shellcheck disable=SC2034 # the callers read it
  bao_leader="${bao_urls[0]}"
}
