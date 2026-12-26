#!/usr/bin/env bash
# Self-test for scripts/verify-elastic.sh's preflight. A stub kubectl proves
# the production MachineDeployment and cluster-autoscaler are read from the
# bex-capi namespace (where infra/clusterapi and the GitOps autoscaler
# Application put them), not the default namespace the script used before.
# The stub's kube-scheduler pod carries no --config, so the run stops at the
# scheduler check, after the MachineDeployment selection it must prove.
set -euo pipefail
cd "$(dirname "$0")/.."

work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
mkdir -p "$work/bin"
export KUBECTL_LOG="$work/kubectl.log"
: >"$KUBECTL_LOG"

cat >"$work/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
echo "$*" >>"$KUBECTL_LOG"
case "$*" in
  *"-n bex-capi cluster-autoscaler-clusterapi-cluster-autoscaler"*)
    echo '{"metadata":{"name":"cluster-autoscaler-clusterapi-cluster-autoscaler"}}' ;;
  *"get deploy -n "*)
    echo "Error: deployment.apps \"cluster-autoscaler-clusterapi-cluster-autoscaler\" not found" >&2
    exit 1 ;;
  *"get machinedeployments -n bex-capi -o json"*)
    cat <<'JSON'
{"items":[{"metadata":{"name":"bex-tenant-0","namespace":"bex-capi","annotations":{
  "cluster.x-k8s.io/cluster-api-autoscaler-node-group-min-size":"1",
  "cluster.x-k8s.io/cluster-api-autoscaler-node-group-max-size":"8"}}}]}
JSON
    ;;
  *"get machinedeployments -n "*)
    echo '{"items":[]}' ;;
  *"get pods -n kube-system -l component=kube-scheduler -o json"*)
    # No --config in the command: the script must fail its scheduler check.
    echo '{"items":[{"spec":{"containers":[{"command":["kube-scheduler"]}]}}]}' ;;
  *"get pods -n default -o json"*)
    echo '{"items":[]}' ;;
  *"delete ns "*"|--ignore-not-found"*)
    : ;;
  *)
    echo "stub kubectl: unhandled call: $*" >&2
    exit 1 ;;
esac
STUB
chmod +x "$work/bin/kubectl"

set +e
output="$(PATH="$work/bin:$PATH" WL_KUBECONFIG="$work/kubeconfig" \
  bash scripts/verify-elastic.sh 2>&1)"
status=$?
set -e

fails=0
check() {
  if eval "$2"; then
    echo "ok: $1"
  else
    echo "FAIL: $1" >&2
    fails=$((fails + 1))
  fi
}

check "autoscaler is read from bex-capi" \
  'grep -q "get deploy -n bex-capi cluster-autoscaler" "$KUBECTL_LOG"'
check "MachineDeployments are read from bex-capi" \
  'grep -q "get machinedeployments -n bex-capi -o json" "$KUBECTL_LOG"'
check "nothing is read from the default namespace" \
  '! grep -qE "get (deploy|machinedeployments) -n default" "$KUBECTL_LOG"'
check "the annotated bex-tenant-0 MachineDeployment is selected" \
  'grep -q "elastic MachineDeployment: bex-tenant-0 (min=1 max=8)" <<<"$output"'
if [ "$status" -ne 0 ] && grep -q "kube-scheduler is not running" <<<"$output"; then
  echo "ok: the run stops at the scheduler check, not the preflight"
else
  echo "FAIL: the run stops at the scheduler check, not the preflight" >&2
  fails=$((fails + 1))
fi

if [ "$fails" -ne 0 ]; then
  echo "--- kubectl calls ---" >&2
  cat "$KUBECTL_LOG" >&2
  echo "--- script output ---" >&2
  printf '%s\n' "$output" >&2
  exit 1
fi
echo "PASS: verify-elastic preflight reads CAPI objects from bex-capi"
