#!/usr/bin/env bash
# E2E verify of the auth substrate (Ory Kratos + Hydra backed by CNPG Postgres,
# docs/ADR012-auth.md) against the current kubeconfig cluster:
#   1. Kratos admin API: create an identity, read it back.
#   2. Hydra: register an OAuth2 client, complete a client_credentials flow,
#      introspect the token (active: true).
#   3. Negative: wrong client secret -> no token; garbage token -> active: false.
#   4. Restart both pods; identity + client survive and tokens still issue
#      (state lives in the kratos-db/hydra-db CNPG clusters, not the pods).
# It deletes the identity and the client on exit, whether or not it passed, and
# fails when it cannot.
#
# Usage: scripts/auth-verify.sh    # respects $KUBECONFIG; exits 0 on pass
# It restarts Kratos and Hydra, so it runs on a local cluster only. For another:
#   BEX_AUTH_VERIFY_ALLOW_REMOTE=I-understand-this-restarts-kratos-and-hydra
# Talks to the cluster-internal Services via kubectl port-forward — no ingress
# or DNS needed, so it works on the CAPD mock cluster as-is.
# Requires: kubectl, curl, yq v4, openssl.
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=scripts/ops/lib/port-forward.sh
. scripts/ops/lib/port-forward.sh
# shellcheck source=scripts/ops/lib/curl-auth.sh
. scripts/ops/lib/curl-auth.sh
# shellcheck source=scripts/lib/local-cluster.sh
. scripts/lib/local-cluster.sh

NS=auth
CLIENT_ID=bex-auth-verify
# This run's own port-forwards, set once up.
KRATOS_ADMIN=""
HYDRA_PUBLIC=""
HYDRA_ADMIN=""
# What this run made, for finish to delete, and whether every check passed.
identity_id=""
client_made=false
passed=false

fail() { echo "FAIL: $*" >&2; exit 1; }

# remove SERVICE PORT PATH: delete one object this run made. Through a forward
# of its own, because a run can stop while the script's forwards are down.
remove() {
  local try code
  if pf_start kubectl -n "$NS" -- "service/$1" "$2"; then
    for try in 1 2 3; do
      [ "$try" = 1 ] || sleep 2
      code="$(curl -s -o /dev/null -w '%{http_code}' -X DELETE "http://$pf_addr$3")" || true
      case "$code" in 2?? | 404) return 0 ;; esac
    done
  fi
  echo "FAIL: could not delete $3 on $1; delete it by hand" >&2
  return 1
}

finish() {
  local rc=$?
  trap - EXIT
  [ "$passed" = true ] || [ "$rc" != 0 ] || rc=1
  [ -z "$identity_id" ] || remove kratos-admin 80 "/admin/identities/$identity_id" || rc=1
  [ "$client_made" = false ] || remove hydra-admin 4445 "/admin/clients/$CLIENT_ID" || rc=1
  pf_stop_all
  [ "$rc" != 0 ] || echo "PASS: identity + client_credentials verified, state survives pod restarts"
  exit "$rc"
}
trap finish EXIT

# Before anything is made: a run without one of these would stop half way.
for command in kubectl curl yq openssl; do
  command -v "$command" >/dev/null || fail "missing required command: $command"
done

allow=I-understand-this-restarts-kratos-and-hydra
if [ "${BEX_AUTH_VERIFY_ALLOW_REMOTE:-}" != "$allow" ] && ! bex_cluster_is_local; then
  echo "error: the current kubeconfig cluster is not local, and this run restarts its Kratos and Hydra." >&2
  echo "       Point KUBECONFIG at the local mock cluster, or set BEX_AUTH_VERIFY_ALLOW_REMOTE=$allow" >&2
  exit 1
fi

# wait_http URL — poll until the endpoint answers 2xx (port-forward + pod warmup).
wait_http() {
  for _ in $(seq 1 30); do
    curl -sf -o /dev/null "$1" && return 0
    sleep 2
  done
  fail "$1 did not become ready"
}

port_forward() {
  pf_start kubectl -n "$NS" -- service/kratos-admin 80 || fail "no port-forward to Kratos's admin API"
  KRATOS_ADMIN="$pf_addr"
  pf_start kubectl -n "$NS" -- service/hydra-public 4444 || fail "no port-forward to Hydra's public API"
  HYDRA_PUBLIC="$pf_addr"
  pf_start kubectl -n "$NS" -- service/hydra-admin 4445 || fail "no port-forward to Hydra's admin API"
  HYDRA_ADMIN="$pf_addr"
  wait_http "http://$KRATOS_ADMIN/admin/health/ready"
  wait_http "http://$HYDRA_PUBLIC/.well-known/openid-configuration"
  wait_http "http://$HYDRA_ADMIN/health/ready"
}

echo "==> waiting for kratos + hydra rollouts"
kubectl -n "$NS" rollout status deploy/kratos --timeout=300s
kubectl -n "$NS" rollout status deploy/hydra --timeout=300s

port_forward

# --- 1. Kratos: create an identity via the admin API ------------------------
EMAIL="verify-$(date +%s)@bex.co"
echo "==> creating identity $EMAIL"
created="$(curl -sf -X POST "http://$KRATOS_ADMIN/admin/identities" \
  -H 'Content-Type: application/json' \
  -d "{\"schema_id\":\"default\",\"traits\":{\"email\":\"$EMAIL\"}}" | yq '.id' -)"
[ -n "$created" ] && [ "$created" != "null" ] || fail "identity creation returned no id"
identity_id="$created"
curl -sf "http://$KRATOS_ADMIN/admin/identities/$identity_id" >/dev/null \
  || fail "identity $identity_id not readable after create"
echo "    identity: $identity_id"

# --- 2. Hydra: client_credentials flow ---------------------------------------
# Random, never derived from the run: a run that is killed outright leaves the
# client on the cluster's Hydra.
CLIENT_SECRET="$(openssl rand -hex 32)"
echo "==> (re)creating OAuth2 client $CLIENT_ID"
curl -s -o /dev/null -X DELETE "http://$HYDRA_ADMIN/admin/clients/$CLIENT_ID" || true
client_made=true
# Every secret goes to curl on stdin, never as an argument.
curl -sf -X POST "http://$HYDRA_ADMIN/admin/clients" \
  -H 'Content-Type: application/json' -d @- \
  <<< "{\"client_id\":\"$CLIENT_ID\",\"client_secret\":\"$CLIENT_SECRET\",\"grant_types\":[\"client_credentials\"],\"token_endpoint_auth_method\":\"client_secret_post\"}" \
  >/dev/null || fail "client creation failed"

token_request() { # the secret's variable name -> body
  bex_hydra_token_request "$1" "$CLIENT_ID" "http://$HYDRA_PUBLIC/oauth2/token"
}

echo "==> requesting client_credentials token"
access_token="$(token_request CLIENT_SECRET | yq '.access_token' -)"
[ -n "$access_token" ] && [ "$access_token" != "null" ] || fail "no access_token issued"

echo "==> introspecting token"
active="$(curl -sf -X POST "http://$HYDRA_ADMIN/admin/oauth2/introspect" \
  -d @- <<< "token=$access_token" | yq '.active' -)"
[ "$active" = "true" ] || fail "introspection returned active=$active, want true"

# --- 3. Negative cases --------------------------------------------------------
echo "==> negative: wrong client secret must be rejected"
# shellcheck disable=SC2034 # token_request reads it by name
WRONG_SECRET=definitely-not-the-secret
bad="$(token_request WRONG_SECRET)"
[ "$(echo "$bad" | yq '.access_token' -)" = "null" ] || fail "token issued with a wrong client secret"
[ "$(echo "$bad" | yq '.error' -)" != "null" ] || fail "expected an OAuth2 error for a wrong client secret"

echo "==> negative: garbage token must introspect inactive"
garbage_active="$(curl -sf -X POST "http://$HYDRA_ADMIN/admin/oauth2/introspect" \
  -d "token=ory_at_garbage" | yq '.active' -)"
[ "$garbage_active" = "false" ] || fail "garbage token introspected active=$garbage_active, want false"

# --- 4. Restart both pods: state must live in Postgres, not the pods ----------
echo "==> restarting kratos + hydra"
pf_stop_all
kubectl -n "$NS" rollout restart deploy/kratos deploy/hydra
kubectl -n "$NS" rollout status deploy/kratos --timeout=300s
kubectl -n "$NS" rollout status deploy/hydra --timeout=300s
port_forward

echo "==> identity survives restart"
curl -sf "http://$KRATOS_ADMIN/admin/identities/$identity_id" >/dev/null \
  || fail "identity $identity_id lost after pod restart"

echo "==> token issuance survives restart (same client)"
access_token2="$(token_request CLIENT_SECRET | yq '.access_token' -)"
[ -n "$access_token2" ] && [ "$access_token2" != "null" ] || fail "no access_token after restart"

passed=true
