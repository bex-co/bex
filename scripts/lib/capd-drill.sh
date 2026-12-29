#!/usr/bin/env bash
# Shared by the drills that roll a disposable CAPD cluster of their own on the
# bex-mgmt kind cluster (control-plane-roll-drill.sh, tenant-roll-drill.sh).
# Source it with DRILL_CLUSTER, DRILL_NS and state set: state is the directory,
# outside the repository, that holds the kubeconfigs and the run records.
# shellcheck disable=SC2154 # state is the sourcing script's
MGMT_KUBECONFIG="$state/mgmt.kubeconfig"
WL_KUBECONFIG="$state/workload.kubeconfig"
CALICO=https://raw.githubusercontent.com/projectcalico/calico/v3.28.2/manifests/calico.yaml
# shellcheck disable=SC2034 # the drills' workload image
AGNHOST=registry.k8s.io/e2e-test-images/agnhost:2.53

log() { printf '%s %s\n' "$(date -u +%T)" "$*" >&2; }
die() { log "error: $*"; exit 1; }
mgmt() { kubectl --kubeconfig "$MGMT_KUBECONFIG" "$@"; }
wl() { kubectl --kubeconfig "$WL_KUBECONFIG" --request-timeout="${WL_TIMEOUT:-10s}" "$@"; }

# private_file writes what a command prints to a file that is private to its
# owner from the first byte. A command that fails leaves the file as it was.
private_file() ( # <file> <command...>
  file=$1 copy=""
  shift
  umask 077
  trap 'rm -f -- "$copy"' EXIT
  copy=$(mktemp "$file.tmp.XXXXXX") && "$@" >"$copy" && mv "$copy" "$file"
)

refresh_mgmt() {
  mkdir -p "$state"
  private_file "$MGMT_KUBECONFIG" kind get kubeconfig --name bex-mgmt ||
    die "no bex-mgmt kind cluster: run scripts/mock-cluster.sh first"
}

# kubeconfig_of prints a CAPD cluster's kubeconfig, pointed at its load
# balancer's host-published port: CAPD's internal addresses are not reachable
# from here.
kubeconfig_of() { # <cluster> <namespace>
  local port
  port=$(docker port "$1-lb" 6443/tcp | head -1 | sed 's/.*://')
  [ -n "$port" ] || die "no published port on $1-lb"
  mgmt -n "$2" get secret "$1-kubeconfig" -o jsonpath='{.data.value}' | base64 -d |
    sed -E "s#server: https://[^ ]+#server: https://127.0.0.1:$port#"
}

publish_kubeconfig() {
  private_file "$WL_KUBECONFIG" kubeconfig_of "$DRILL_CLUSTER" "$DRILL_NS"
}

wait_for() { # <seconds> <what> <command...>
  local deadline=$(($(date +%s) + $1)) what=$2
  shift 2
  until "$@" >/dev/null 2>&1; do
    [ "$(date +%s)" -lt "$deadline" ] || die "timed out waiting for $what"
    sleep 5
  done
}

# approve_serving_certs approves pending kubelet serving-certificate requests:
# the quick-start kubelets rotate their serving certificates (w2/m81), and
# until one is issued nothing reaches that kubelet, KCP's etcd checks through
# it included. scripts/mock-cluster.sh installs kubelet-csr-approver for this;
# the drills' nodes come and go too fast to wait for a chart.
approve_serving_certs() {
  local csr
  for csr in $(wl get csr -o json 2>/dev/null | jq -r '.items[]
      | select(.spec.signerName == "kubernetes.io/kubelet-serving" and ((.status.conditions // []) | length) == 0)
      | .metadata.name'); do
    wl certificate approve "$csr" >/dev/null 2>&1 || true
  done
}

# cluster_api_up waits for the drill cluster's API and installs Calico, without
# which no node turns Ready.
cluster_api_up() {
  log "waiting for the control plane (several minutes)"
  wait_for 1200 "the kubeconfig secret" mgmt -n "$DRILL_NS" get secret "$DRILL_CLUSTER-kubeconfig"
  wait_for 600 "the load balancer" docker port "$DRILL_CLUSTER-lb" 6443/tcp
  publish_kubeconfig
  wait_for 600 "the API" wl get --raw /readyz
  log "installing Calico"
  wl apply -f "$CALICO" >/dev/null
}
