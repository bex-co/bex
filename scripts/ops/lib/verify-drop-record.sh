# shellcheck shell=bash disable=SC2154 # started_at and fixture_dir are the caller's
# A denial read from the network's own record. A probe of an address nothing
# listens on, or of a name nobody registered, fails with the policy and without
# it, so only Hubble's record of the drop shows that the policy refused it.
#
# Sourced by scripts/ops/verify-sandbox-isolation.sh, which provides pass,
# $started_at, $fixture_dir and lib/verify-outcome.sh.

# cilium_agent <node>: the Ready Cilium agent pod there; 1 when there is none.
cilium_agent() {
  kubectl -n kube-system get pods -l k8s-app=cilium \
    --field-selector "spec.nodeName=$1" -o json | jq -er '
      first(.items[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True")) | .metadata.name)'
}

# read_hubble_drops <namespace>/<pod> <output>: the flows from that pod that were
# dropped since the run started, one a line; 1 when no agent gave them.
read_hubble_drops() {
  local source="$1" output="$2" node agent_pod
  if command -v hubble >/dev/null 2>&1 \
    && hubble status >/dev/null 2>&1 \
    && hubble observe --from-pod "$source" \
      --since "$started_at" --verdict DROPPED --output compact \
      >"$output"; then
    return 0 # Prefer an available relay because it includes cluster-wide flow context.
  fi
  node="$(kubectl -n "${source%%/*}" get pod "${source#*/}" -o jsonpath='{.spec.nodeName}')" || return 1
  agent_pod="$(cilium_agent "$node")" || return 1
  kubectl -n kube-system exec "$agent_pod" -c cilium-agent -- \
    hubble observe --server unix:///var/run/cilium/hubble.sock \
      --from-pod "$source" \
      --since "$started_at" --verdict DROPPED --output compact \
      >"$output"
}

# collect_hubble_drops <what they show> <namespace>/<pod> <output>: the same,
# asked again while the node's agent restarts.
collect_hubble_drops() {
  # shellcheck disable=SC2034 # verify_wait's, in verify-outcome.sh
  local verify_wait_left verify_wait_until
  verify_wait_start
  until read_hubble_drops "$2" "$3"; do
    verify_wait || untested "$1: the drop record of $2 could not be read"
  done
}

# expect_dropped <cell> <namespace>/<pod> <pattern> <probe command...>: the probe
# says it got nowhere, and a drop from that pod matches the extended regular
# expression. An agent keeps its node's last 4,095 flows, less than half a
# minute's on a busy node, so the record is read right after the probe, which is
# repeated when its record is not there, and when it could not tell.
expect_dropped() {
  local name="$1" source="$2" pattern="$3" drops="$fixture_dir/hubble-cell.txt" looks=3 said
  # shellcheck disable=SC2034 # verify_wait's, in verify-outcome.sh
  local verify_wait_left verify_wait_until
  shift 3
  verify_wait_start
  while [ "$looks" -gt 0 ]; do
    said="$(probe_verdict "$@")"
    case "$said" in
      OPEN*) fail "$name unexpectedly succeeded: ${said#OPEN }" ;;
      CLOSED*) looks=$((looks - 1)) ;;
      *)
        verify_wait || untested "$name: $said"
        continue
        ;;
    esac
    collect_hubble_drops "$name" "$source" "$drops"
    if grep -qE -- "$pattern" "$drops"; then
      verify_denied=$((verify_denied + 1))
      pass "$name denied, by its drop record"
      return
    fi
    sleep 1
  done
  fail "$name failed, but no drop of it was recorded: nothing shows that the policy refused it"
}
