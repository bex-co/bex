#!/usr/bin/env bash
# E2E verify of the OpenBao substrate (docs/ADR013-secrets.md) against the current
# kubeconfig cluster:
#   1. init/unseal is idempotent — re-running bao-init.sh changes nothing.
#   2. KV v2 write/read under tenants/.
#   3. Scoped SA login: the bex-api ServiceAccount logs in via the Kubernetes
#      auth method, can read/write tenants/*, but is denied a sys/* path
#      (sys/mounts) its policy doesn't grant.
#   4. Restart durability: after deleting the pod (the chart's StatefulSet uses
#      updateStrategyType OnDelete, so this — not `rollout restart` — is how it
#      comes back) it returns SEALED (no auto-unseal, by design), Running and
#      not Ready — the KV value is unreadable until bao-init.sh's unseal step
#      runs again with the same three keys, which restores it exactly (state
#      lives in the raft PVC, not the seal state) and turns the pod Ready.
#
# A new store (BAO_ALLOW_INIT=1) gets a keys file of its own in the temporary
# directory: this never writes a key to .env. The file outlives the run, because
# it is the store's only copy, and the run says how to name it to the next one.
# An initialized store's keys are read where bao-init.sh reads them.
#
# Usage: scripts/bao-verify.sh    # respects $KUBECONFIG; exits 0 on pass
#        BAO_ALLOW_INIT=1 scripts/bao-verify.sh          # a new store
#        BAO_KEYS_FILE=/abs/path scripts/bao-verify.sh   # a store whose keys are there
# Requires: kubectl, curl, yq v4.
set -euo pipefail
cd "$(dirname "$0")/.."

# shellcheck source=scripts/ops/bao-endpoints.sh
. scripts/ops/bao-endpoints.sh

NS=secrets
BAO="" # this run's own port-forward, set once OpenBao answers through it
new_keys="" # the keys file this run made

fail() { echo "FAIL: $*" >&2; exit 1; }

cleanup() {
  pf_stop_all
  [ -n "$new_keys" ] || return 0
  if [ -s "$new_keys" ]; then
    echo "The new store's only keys are in $new_keys. To use them again: export BAO_KEYS_FILE=$new_keys"
  else
    rm -f "$new_keys"
  fi
}
trap cleanup EXIT

# start_forward: a new forward to OpenBao (a restarted pod needs one) at $BAO.
start_forward() {
  bao_forward "$NS" service/openbao || fail "no port-forward to OpenBao"
  BAO="$pf_addr"
}

# wait_pod_running — the readiness probe (/v1/sys/health) fails while sealed by
# design, so this waits for the Pod to start rather than for k8s "Ready".
wait_pod_running() {
  kubectl -n "$NS" wait --for=jsonpath='{.status.phase}'=Running pod/openbao-0 --timeout=300s
}

echo "==> waiting for openbao to start"
wait_pod_running

# The bex-api ServiceAccount is normally deployed by `make deploy`
# (operator/config/api); ensure it exists here too so this script also works
# on a cluster that only has the OpenBao substrate up.
kubectl create namespace bex-system --dry-run=client -o yaml | kubectl apply -f - >/dev/null
kubectl -n bex-system create serviceaccount bex-api --dry-run=client -o yaml | kubectl apply -f - >/dev/null

start_forward
if [ -z "${BAO_KEYS_FILE:-}" ] && [ "$(curl -sf "http://$BAO/v1/sys/seal-status" | yq '.initialized' -)" = "false" ]; then
  new_keys="$(mktemp "${TMPDIR:-/tmp}/bao-verify-keys.XXXXXX")"
  export BAO_KEYS_FILE="$new_keys"
fi

echo "==> ensuring init/unseal/tenants mount (idempotent baseline)"
bash scripts/ops/bao-init.sh

bao_load_keys || exit 1
root_token="$BAO_ROOT_TOKEN"

echo "==> init/unseal is idempotent — re-running changes nothing"
before="$(curl -sf "http://$BAO/v1/sys/seal-status")"
BAO_ADDR="http://$BAO" bash scripts/ops/bao-init.sh >/dev/null
after="$(curl -sf "http://$BAO/v1/sys/seal-status")"
[ "$before" = "$after" ] || fail "seal-status changed on a repeat bao-init.sh run"

echo "==> ensuring kubernetes auth + bex-api role"
BAO_ADDR="http://$BAO" bash scripts/ops/bao-k8s-auth.sh

echo "==> KV v2 write/read under tenants/"
VALUE="verify-$(date +%s)"
curl -sf -H "X-Vault-Token: $root_token" -X POST "http://$BAO/v1/tenants/data/verify" \
  -d "{\"data\":{\"secret\":\"$VALUE\"}}" >/dev/null || fail "KV write failed"
readback="$(curl -sf -H "X-Vault-Token: $root_token" "http://$BAO/v1/tenants/data/verify" | yq '.data.data.secret' -)"
[ "$readback" = "$VALUE" ] || fail "KV read-back mismatch: got $readback want $VALUE"

echo "==> scoped bex-api ServiceAccount login"
sa_jwt="$(kubectl -n bex-system create token bex-api --duration=10m)"
[ -n "$sa_jwt" ] || fail "could not mint a token for ServiceAccount bex-api/bex-system"
login_resp="$(curl -sf -X POST "http://$BAO/v1/auth/kubernetes/login" -d "{\"role\":\"bex-api\",\"jwt\":\"$sa_jwt\"}")"
scoped_token="$(printf '%s' "$login_resp" | yq '.auth.client_token' -)"
[ -n "$scoped_token" ] && [ "$scoped_token" != "null" ] || fail "bex-api SA login did not return a client_token"

echo "==> scoped token can read/write tenants/*"
curl -sf -H "X-Vault-Token: $scoped_token" -X POST "http://$BAO/v1/tenants/data/verify-scoped" \
  -d '{"data":{"secret":"scoped-write-ok"}}' >/dev/null || fail "scoped token could not write under tenants/"
scoped_readback="$(curl -sf -H "X-Vault-Token: $scoped_token" "http://$BAO/v1/tenants/data/verify-scoped" | yq '.data.data.secret' -)"
[ "$scoped_readback" = "scoped-write-ok" ] || fail "scoped token read-back mismatch"

echo "==> scoped token is denied outside tenants/*"
denied_code="$(curl -s -o /dev/null -w '%{http_code}' -H "X-Vault-Token: $scoped_token" "http://$BAO/v1/sys/mounts")"
[ "$denied_code" = "403" ] || fail "expected 403 reading sys/mounts with the scoped token, got $denied_code"

echo "==> restarting openbao (delete pod — StatefulSet strategy is OnDelete) — must come back sealed"
pf_stop_all
kubectl -n "$NS" delete pod openbao-0
wait_pod_running
start_forward

sealed_after_restart="$(curl -sf "http://$BAO/v1/sys/seal-status" | yq '.sealed' -)"
[ "$sealed_after_restart" = "true" ] || fail "expected OpenBao to come back SEALED after a restart (no auto-unseal configured)"
echo "    confirmed sealed (expected — no auto-unseal)"

echo "==> a sealed pod is Running and not Ready"
# No pod is Ready before its first probes (after 5 s, then every 5 s), so give
# it the time to turn Ready. A Ready sealed pod would let a drain take a second.
if kubectl -n "$NS" wait --for=condition=Ready pod/openbao-0 --timeout=20s >/dev/null 2>&1; then
  fail "the sealed pod turned Ready"
fi
sealed_pod="$(kubectl -n "$NS" get pod openbao-0 \
  -o jsonpath='{.status.phase} {.status.conditions[?(@.type=="Ready")].status}')"
[ "$sealed_pod" = "Running False" ] || fail "expected a sealed pod to be 'Running False' (phase, Ready), got '$sealed_pod'"

echo "==> sealed OpenBao must refuse KV reads"
sealed_read_code="$(curl -s -o /dev/null -w '%{http_code}' -H "X-Vault-Token: $root_token" "http://$BAO/v1/tenants/data/verify")"
[ "$sealed_read_code" = "503" ] || fail "expected 503 reading tenants/ while sealed, got $sealed_read_code"

echo "==> re-running bao-init.sh restores access with the same three keys"
BAO_ADDR="http://$BAO" bash scripts/ops/bao-init.sh
restored="$(curl -sf -H "X-Vault-Token: $root_token" "http://$BAO/v1/tenants/data/verify" | yq '.data.data.secret' -)"
[ "$restored" = "$VALUE" ] || fail "value lost across restart+unseal: got $restored want $VALUE"
kubectl -n "$NS" wait --for=condition=Ready pod/openbao-0 --timeout=60s >/dev/null || fail "the unsealed pod did not turn Ready"

echo "PASS: init/unseal idempotent, KV v2 works, bex-api SA scoped correctly, state survives restart"
