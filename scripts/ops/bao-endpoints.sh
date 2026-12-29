#!/usr/bin/env bash
# Shared by bao-init.sh, bao-k8s-auth.sh and bao-verify.sh: which keys a store's
# operator uses, and how to reach its pods. Sourced from the repository root,
# never executed directly. It defines:
#
#   bao_load_keys   loads the unseal keys and the root token (BAO_KEY_NAMES). The
#       environment's are used as they are when it has the root token, .env's
#       otherwise. BAO_KEYS_FILE names another file (an absolute path), for a
#       store that is not the one .env belongs to: then only that file counts,
#       and neither .env nor the environment's keys are read.
#   bao_forward <namespace> <resource>   a port-forward to OpenBao that OpenBao
#       answers through, at $pf_addr. Each try opens its own: a forward that
#       reached a pod before its server listened exits, or never works again.
#       Fails when none has answered BAO_ANSWER_TIMEOUT seconds (default 60)
#       after the first one started.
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

BAO_KEY_NAMES=(BAO_UNSEAL_KEY_1 BAO_UNSEAL_KEY_2 BAO_UNSEAL_KEY_3 BAO_ROOT_TOKEN)

bao_load_keys() {
  local file=./.env
  if [ -n "${BAO_KEYS_FILE:-}" ]; then
    file="$BAO_KEYS_FILE"
    case "$file" in
      /*) ;;
      *) echo "error: BAO_KEYS_FILE must be an absolute path, not '$file'" >&2; return 1 ;;
    esac
    unset "${BAO_KEY_NAMES[@]}"
  elif [ -n "${BAO_ROOT_TOKEN:-}" ]; then
    # Blank template lines in .env (BAO_UNSEAL_KEY_1=, as `cp .env.example .env`
    # leaves) would clobber the real values the caller exported.
    return 0
  fi
  [ -f "$file" ] || return 0
  . scripts/ops/lib/env-file.sh && bex_load_env "$file"
}

bao_forward() {
  local deadline left
  pf_start kubectl -n "$1" -- "$2" 8200 || return 1
  deadline=$((SECONDS + ${BAO_ANSWER_TIMEOUT:-60}))
  # A seal-status body with a `sealed` field, not just any response.
  until curl -sf --max-time 5 "http://$pf_addr/v1/sys/seal-status" 2>/dev/null | yq -e 'has("sealed")' - >/dev/null 2>&1; do
    pf_stop "$pf_pid"
    sleep 2
    left=$((deadline - SECONDS))
    # The limit can also run out while a new try still waits for its port.
    if [ "$left" -le 0 ] || ! PF_TIMEOUT="$left" pf_start kubectl -n "$1" -- "$2" 8200; then
      echo "error: $2 in ns $1 never answered a valid OpenBao seal-status through a port-forward" >&2
      return 1
    fi
  done
}

bao_resolve_endpoints() {
  require_bash 4
  local NS="${1:-secrets}"
  bao_urls=()
  if [ -n "${BAO_ADDR:-}" ]; then
    bao_urls=("$BAO_ADDR")
  else
    local pods=() pod
    mapfile -t pods < <(kubectl -n "$NS" get pods -l app.kubernetes.io/name=openbao \
      -o jsonpath='{.items[*].metadata.name}' 2>/dev/null | tr ' ' '\n' | sort)
    [ "${#pods[@]}" -gt 0 ] || { echo "error: no openbao pods found in ns $NS (is the OpenBao rollout done?)" >&2; exit 1; }
    for pod in "${pods[@]}"; do
      bao_forward "$NS" "pod/$pod" \
        || { echo "error: no port-forward to pod/$pod in ns $NS" >&2; exit 1; }
      bao_urls+=("http://$pf_addr")
    done
  fi
  # shellcheck disable=SC2034 # the callers read it
  bao_leader="${bao_urls[0]}"
}
