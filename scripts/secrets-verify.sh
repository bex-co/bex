#!/usr/bin/env bash
# E2E for the tenant env-vars feature (docs/ADR013-secrets.md, w4/m6) against the current
# kubeconfig cluster's OpenBao (m5) + Ory substrate. Proves the whole path:
#
#   1. POSITIVE: an authenticated caller PUTs env-vars on a service; the value
#      lands in OpenBao under tenants/<workspace>/services/<svc>/env (confirmed with a
#      scoped OpenBao read, not just the k8s Secret), bex-api materializes it into
#      the <svc>-env Secret, a deploy rolls the pods onto it, and the running app
#      serves the new value over HTTP (traefik/whoami echoes WHOAMI_NAME as its
#      `Name:` line).
#   2. FORBIDDEN: with authorization on (BEX_OPENFGA_URL), an OAuth2 client with
#      no tuples gets 403 on the env-vars verbs — secrets are gated by the same
#      OpenFGA checker as everything else.
#   3. UNAVAILABLE: with BEX_OPENBAO_URL unset, the env-vars verbs 503 while the
#      rest of the API (GET /v1/services) is byte-for-byte unchanged.
#
# bex-api AND the operator run on the host (go build) talking to the cluster
# apiserver via $KUBECONFIG, bex-api with a throwaway Postgres of this run's own
# for its control-plane database (it needs one to start, w22/m1227), under a
# control-plane identity of its own (BEX_CP_IDENTITY) so it prunes nothing
# another bex-api on the cluster owns. The run makes its workspace and service
# through that control plane's API, as production's rows are made, with
# bex-bootstrap the workspace's admin. OpenBao/Hydra/OpenFGA are reached through
# kubectl port-forwards. OpenBao login uses a token minted for the bex-api
# ServiceAccount (BEX_OPENBAO_JWT_PATH), the same identity the in-cluster pod would
# present. Scale an operator the cluster runs itself to 0 first: two would both
# reconcile the App.
#
# Usage: scripts/secrets-verify.sh    # respects $KUBECONFIG; exits 0 on pass
# Requires: kubectl, curl, jq, yq v4, go, openssl, docker; a cluster with m5 (OpenBao) + auth
# (Hydra, OpenFGA) running (scripts/mock-cluster.sh + the GitOps sync, or the prod
# deploy), and the operator image on its nodes (`scripts/mock-cluster.sh operator`;
# BEX_OPERATOR_IMG names another).
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=scripts/lib/throwaway-postgres.sh
. scripts/lib/throwaway-postgres.sh
# shellcheck source=scripts/lib/wait-server.sh
. scripts/lib/wait-server.sh
# shellcheck source=scripts/ops/lib/port-forward.sh
. scripts/ops/lib/port-forward.sh

AUTH_NS=auth
SECRETS_NS=secrets
SYS_NS=bex-system
SVC=whoami-secrets # a dedicated service so a rerun never collides with examples/whoami
# This run's workspace (its namespace too), the service's srv- id, and the App
# CR the control plane projects it into (its Deployment, Service and Secret
# names), all set once the control plane has made them.
OWNER=""
APP_NS=""
SVC_ID=""
CR=""
CP=127.0.0.1:18091 # bex-api's control-plane listener (BEX_CP_ADDR)
CP_TOKEN="$(openssl rand -hex 16)"
CP_IDENTITY="secrets-verify-$(openssl rand -hex 4)"
DB="$CP_IDENTITY-db" # bex-api's throwaway control-plane database

# Hydra, OpenFGA and OpenBao: this run's own port-forwards, set once up.
HYDRA_PUBLIC=""
HYDRA_ADMIN=""
OPENFGA=""
BAO=""
API=127.0.0.1:18090
API_PID=""
bindir=""
# Flow 2's caller with no permissions. It is created straight in Hydra: bex-api
# lets no client-credentials caller create an API key (AuthorizeMintClass).
NOPERM_CLIENT="secrets-verify-$(date +%s)-$$"
NOPERM_CREATED=""

cleanup() {
  local rc=$?
  if [ "$rc" != 0 ] && [ -n "$bindir" ]; then
    tail -n 5 "$bindir/operator.log" "$bindir/api.log" >&2 2>/dev/null || true
  fi
  # Before the port-forward to Hydra goes.
  if [ -n "$NOPERM_CREATED" ] && ! curl -sf -o /dev/null -X DELETE "http://$HYDRA_ADMIN/admin/clients/$NOPERM_CLIENT"; then
    echo "error: could not delete the Hydra client $NOPERM_CLIENT; delete it by hand" >&2
    rc=1
  fi
  # bex-api first, so its control plane re-makes nothing; then, while the
  # operator still runs to release the App's finalizer, only what this run's
  # control plane stamped with its own identity.
  [ -z "$API_PID" ] || stop_api
  if [ -n "$CR" ] && ! kubectl -n "$APP_NS" delete app.app.bex.co "$CR" --ignore-not-found --timeout=60s >/dev/null 2>&1; then
    kubectl -n "$APP_NS" patch app.app.bex.co "$CR" --type merge -p '{"metadata":{"finalizers":[]}}' >/dev/null 2>&1 || true
  fi
  kubectl delete namespace -l "app.bex.co/control-plane=$CP_IDENTITY" --wait=false >/dev/null 2>&1 || true
  docker rm -f -v "$DB" >/dev/null 2>&1 || true
  pf_stop_all
  # bex-api drains for some seconds; a rerun needs its port.
  # shellcheck disable=SC2046 # one pid per word
  kill $(jobs -p) 2>/dev/null || true
  wait
  [ -z "$bindir" ] || rm -rf "$bindir"
  exit "$rc"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

fail() { echo "FAIL: $*" >&2; exit 1; }

wait_http() { # url — wait until it answers at all (any HTTP status)
  for _ in $(seq 1 30); do
    code="$(curl -s -o /dev/null -w '%{http_code}' "$1" || true)"
    [ "$code" != "000" ] && return 0
    sleep 1
  done
  fail "$1 did not become reachable"
}

# --- config (never printed): OpenBao root token, OpenFGA key, bootstrap secret.
# An exported value wins over .env, which may hold production's: a local cluster
# has its own. Only these keys are read from .env, so the rest of the file never
# reaches the host-run bex-api and operator.
dotenv_value() { # KEY
  [ -f .env ] || return 0
  (. scripts/ops/lib/env-file.sh && bex_load_env ./.env && printf '%s' "${!1:-}")
}
[ -n "${BAO_ROOT_TOKEN:-}" ] || BAO_ROOT_TOKEN="$(dotenv_value BAO_ROOT_TOKEN)" || exit 1
[ -n "${OPENFGA_PRESHARED_KEY:-}" ] || OPENFGA_PRESHARED_KEY="$(dotenv_value OPENFGA_PRESHARED_KEY)" || exit 1
[ -n "$BAO_ROOT_TOKEN" ] || fail "BAO_ROOT_TOKEN missing (environment or .env) — run scripts/ops/bao-init.sh first"
export BAO_ROOT_TOKEN OPENFGA_PRESHARED_KEY
# Resolved before the run changes the cluster (see the helper for the rules).
. scripts/lib/verify-bootstrap-secret.sh && bex_verify_bootstrap_secret || exit 1

# The run sends bearers to bex-api's own listeners: nobody else may be
# listening there.
for addr in "$API" "$CP"; do
  ! (: <"/dev/tcp/${addr%:*}/${addr#*:}") 2>/dev/null || fail "$addr is already in use"
done

echo "==> ensuring the App CRD is installed"
make -C lego/operator install >/dev/null

echo "==> port-forwards (hydra, openfga, openbao) + building bex-api and the operator"
pf_start kubectl -n "$AUTH_NS" -- service/hydra-public 4444 || fail "no port-forward to Hydra's public API"
HYDRA_PUBLIC="$pf_addr"
pf_start kubectl -n "$AUTH_NS" -- service/hydra-admin 4445 || fail "no port-forward to Hydra's admin API"
HYDRA_ADMIN="$pf_addr"
pf_start kubectl -n "$AUTH_NS" -- service/openfga 8080 || fail "no port-forward to OpenFGA"
OPENFGA="$pf_addr"
pf_start kubectl -n "$SECRETS_NS" -- service/openbao 8200 || fail "no port-forward to OpenBao"
BAO="$pf_addr"
bindir="$(mktemp -d)"
CP_DB_URI="$(bex_throwaway_postgres "$DB")" || fail "no control-plane database for bex-api"
(cd lego/backend && go build -o "$bindir/bex-api" ./cmd/api)
(cd lego/operator && go build -o "$bindir/manager" ./cmd/manager)
wait_http "http://$HYDRA_ADMIN/health/ready"
wait_http "http://$OPENFGA/healthz"
wait_http "http://$BAO/v1/sys/seal-status"

echo "==> scoping the bex-api ServiceAccount in OpenBao (idempotent)"
kubectl create namespace "$SYS_NS" >/dev/null 2>&1 || true
kubectl -n "$SYS_NS" create serviceaccount bex-api >/dev/null 2>&1 || true
BAO_ADDR="http://$BAO" bash scripts/ops/bao-k8s-auth.sh >/dev/null
# Mint an SA token for OpenBao's Kubernetes auth (what the in-cluster pod projects).
jwt_file="$bindir/sa-token"
kubectl -n "$SYS_NS" create token bex-api --duration=1h > "$jwt_file"

echo "==> seeding the bootstrap OAuth2 client + OpenFGA model"
HYDRA_ADMIN_URL="http://$HYDRA_ADMIN" bash scripts/ops/auth-bootstrap-client.sh >/dev/null
OPENFGA_URL="http://$OPENFGA" bash scripts/ops/authz-model.sh >/dev/null

# shellcheck source=scripts/ops/lib/curl-auth.sh
. scripts/ops/lib/curl-auth.sh
token_for() { # CLIENT_ID SECRET_VAR_NAME -> access token ("" on failure)
  { bex_hydra_token_request "$2" "$1" "http://$HYDRA_PUBLIC/oauth2/token" || true; } | yq '.access_token // ""' -
}
boot_token="$(token_for bex-bootstrap BEX_BOOTSTRAP_CLIENT_SECRET)"
[ -n "$boot_token" ] || fail "no access_token for the bootstrap client"

# --- run the operator (materializes Apps -> Deployments) and bex-api on the host.
start_operator() {
  # The manager does not start without a certificate for its webhook server (no
  # webhook is registered here) or its own image, which it cannot look up outside
  # a pod. The app's pods run that image to install their health probe.
  (umask 077 && mkdir "$bindir/certs" && openssl req -x509 -newkey rsa:2048 -nodes -days 1 -subj /CN=secrets-verify \
    -keyout "$bindir/certs/tls.key" -out "$bindir/certs/tls.crt" 2>/dev/null)
  BEX_RUNTIME=kubernetes BEX_BACKUP_HELPER_IMAGE="${BEX_OPERATOR_IMG:-bex-operator:dev}" \
    "$bindir/manager" --health-probe-bind-address=0 --webhook-cert-path="$bindir/certs" >"$bindir/operator.log" 2>&1 &
}
start_api() { # [NAME=VALUE...], more of its environment
  # Exported, not passed to `env`, whose arguments ps shows. Authorization is on
  # throughout (OpenFGA), as in production.
  (
    # shellcheck disable=SC2163 # each argument is NAME=value
    [ $# -eq 0 ] || export "$@"
    export BEX_HYDRA_ADMIN_URL="http://$HYDRA_ADMIN" BEX_API_ADDR="$API" \
      BEX_OPENFGA_URL="http://$OPENFGA" BEX_OPENFGA_TOKEN="$OPENFGA_PRESHARED_KEY" \
      BEX_CP_DB_URI="$CP_DB_URI" BEX_CP_ADDR="$CP" BEX_CP_TOKEN="$CP_TOKEN" BEX_CP_IDENTITY="$CP_IDENTITY"
    exec "$bindir/bex-api"
  ) >>"$bindir/api.log" 2>&1 &
  API_PID=$!
  wait_server "http://$API/healthz" 30 "$API_PID" "$bindir/api.log" || fail "bex-api did not come up"
}
stop_api() { kill "$API_PID" 2>/dev/null || true; wait "$API_PID" 2>/dev/null || true; API_PID=""; }

echo "==> starting the operator and bex-api (OpenBao wired)"
start_operator
start_api "BEX_OPENBAO_URL=http://$BAO" "BEX_OPENBAO_JWT_PATH=$jwt_file"

# request METHOD PATH TOKEN_VAR_NAME BODY — sets LAST_CODE + LAST_BODY.
request() {
  local args=(-s -w '\n%{http_code}' -X "$1" "http://$API$2")
  [ -n "$4" ] && args+=(-H 'Content-Type: application/json' -d "$4")
  local out; out="$(bex_curl_bearer "$3" "${args[@]}")"
  LAST_CODE="${out##*$'\n'}"; LAST_BODY="${out%$'\n'*}"
}
assert_code() { [ "$LAST_CODE" = "$1" ] || fail "$2: got $LAST_CODE, want $1 (body: $LAST_BODY)"; echo "    ok: $2 ($LAST_CODE)"; }

cp_post() { # PATH JSON — the control-plane API's answer
  bex_curl_bearer CP_TOKEN -sf -X POST -H 'Content-Type: application/json' -d "$2" "http://$CP$1"
}
echo "==> creating this run's workspace (bex-bootstrap its admin) and the $SVC service (traefik/whoami echoes WHOAMI_NAME)"
OWNER="$(cp_post /v1/tenants '{"name":"secrets-verify","plan":"hobby","admin":"bex-bootstrap"}' | jq -r '.id // ""')"
[ -n "$OWNER" ] || fail "the control-plane API created no workspace"
APP_NS="$OWNER"
# The first deploy fails when its namespace is not made within a minute.
kubectl wait --for=create --timeout=120s namespace/"$APP_NS" >/dev/null || fail "the workspace's namespace was never created"
SVC_ID="$(cp_post /v1/apps "$(jq -nc --arg t "$OWNER" --arg n "$SVC" '{tenantId:$t,name:$n,image:"traefik/whoami",port:80,replicas:1}')" | jq -r '.id // ""')"
[ -n "$SVC_ID" ] || fail "the control-plane API created no service"
CR="$OWNER-$SVC" # core.CRName
{ kubectl -n "$APP_NS" wait --for=create --timeout=90s deployment/"$CR" &&
  kubectl -n "$APP_NS" wait --for=condition=Available --timeout=120s deployment/"$CR"; } \
  || fail "$CR Deployment never became Available (is ${BEX_OPERATOR_IMG:-bex-operator:dev} on the nodes?)"
# The next deploy supersedes one that has not gone live: wait for the first.
live=""
for _ in $(seq 1 60); do
  request GET "/v1/services/$SVC_ID/deploys?limit=1" boot_token ""
  live="$(jq -r '.[0].deploy.status // ""' <<<"$LAST_BODY" 2>/dev/null || true)"
  case "$live" in
    live) break ;;
    *_failed | canceled | deactivated) fail "the service's first deploy ended $live" ;;
  esac
  sleep 2
done
[ "$live" = live ] || fail "the service's first deploy never went live (last: '$live')"

# --- FLOW 1: positive -----------------------------------------------------------
echo "==> [1/3] positive: PUT env-vars, confirm in OpenBao, confirm served"
WANT="verified-$(date +%s)"
request PUT "/v1/services/$SVC_ID/env-vars" boot_token "[{\"key\":\"WHOAMI_NAME\",\"value\":\"$WANT\"}]"
assert_code 200 "PUT env-vars"

# Present in OpenBao itself (not only the derived k8s Secret): read with a scoped
# bex-api SA login, exactly the path bex-api wrote.
scoped="$(curl -sf -X POST "http://$BAO/v1/auth/kubernetes/login" -d @- \
  <<<"{\"role\":\"bex-api\",\"jwt\":\"$(cat "$jwt_file")\"}" | yq '.auth.client_token' -)"
[ -n "$scoped" ] && [ "$scoped" != "null" ] || fail "bex-api SA could not log into OpenBao"
bao_val="$(bex_curl_bao scoped -sf \
  "http://$BAO/v1/tenants/data/$OWNER/services/$SVC/env" | yq '.data.data.WHOAMI_NAME' -)"
[ "$bao_val" = "$WANT" ] || fail "OpenBao does not hold the value: got '$bao_val', want '$WANT'"
echo "    ok: value present in OpenBao (tenants/$OWNER/services/$SVC/env)"

kubectl -n "$APP_NS" get secret "$CR-env" >/dev/null 2>&1 || fail "$CR-env Secret was not materialized"
echo "    ok: $CR-env Secret materialized"

# The PUT only saves, and a restart keeps the running release's settings: a
# deploy takes the saved Secret into the pods.
request POST "/v1/services/$SVC_ID/deploys" boot_token '{}'
assert_code 201 "POST deploys"
env_from=""
for _ in $(seq 1 30); do
  env_from="$(kubectl -n "$APP_NS" get deployment "$CR" -o jsonpath='{.spec.template.spec.containers[0].envFrom[*].secretRef.name}')"
  [[ "$env_from" == *"$CR-env"* ]] && break
  sleep 2
done
[[ "$env_from" == *"$CR-env"* ]] || fail "the Deployment does not read $CR-env after the deploy (envFrom: '$env_from')"
kubectl -n "$APP_NS" rollout status deployment/"$CR" --timeout=120s >/dev/null || fail "rollout after env change did not complete"
echo "    ok: Deployment reads it (envFrom $env_from) and its pods rolled"

# The running app serves the new WHOAMI_NAME. whoami is a scratch image (no
# shell/wget), so curl it from the host over a port-forward to its Service. A
# forward stays on the pod it opened to, so each try opens its own.
served=""
for _ in $(seq 1 20); do
  if PF_TIMEOUT=20 pf_start kubectl -n "$APP_NS" -- service/"$CR" 80; then
    served="$(curl -s --retry 10 --retry-connrefused --retry-delay 1 "http://$pf_addr/" || true)"
    pf_stop "$pf_pid"
  fi
  grep -q "Name: $WANT" <<<"$served" && break
  sleep 3
done
grep -q "Name: $WANT" <<<"$served" || fail "app did not serve the new value (got: $(tr '\n' ' ' <<<"$served"))"
echo "    ok: running app serves 'Name: $WANT'"

# --- FLOW 2: forbidden (authorization on) --------------------------------------
echo "==> [2/3] forbidden: a tuple-less client gets 403 on the env-vars verbs"
# shellcheck disable=SC2034 # token_for reads it by name
noperm_secret="$(openssl rand -hex 32)"
printf '{"client_id":"%s","client_secret":"%s","grant_types":["client_credentials"],"token_endpoint_auth_method":"client_secret_post"}' \
  "$NOPERM_CLIENT" "$noperm_secret" |
  curl -sf -o /dev/null -X POST -H 'Content-Type: application/json' -d @- "http://$HYDRA_ADMIN/admin/clients" ||
  fail "could not create the Hydra client $NOPERM_CLIENT"
NOPERM_CREATED=1
noperm_token="$(token_for "$NOPERM_CLIENT" noperm_secret)"
[ -n "$noperm_token" ] || fail "no token for the client with no permissions"
request GET "/v1/services/$SVC_ID/env-vars" noperm_token "";                             assert_code 403 "authz: tuple-less client may not read env-vars"
request PUT "/v1/services/$SVC_ID/env-vars" noperm_token '[{"key":"X","value":"y"}]';    assert_code 403 "authz: tuple-less client may not write env-vars"
request GET "/v1/services/$SVC_ID/env-vars" boot_token "";                          assert_code 200 "authz: admin still may read env-vars"

# --- FLOW 3: unavailable (BEX_OPENBAO_URL unset) -------------------------------
echo "==> [3/3] unavailable: with no OpenBao wired, env-vars 503; the rest is unchanged"
stop_api
start_api # no BEX_OPENBAO_URL
request GET "/v1/services/$SVC_ID/env-vars" boot_token "";     assert_code 503 "no store: GET env-vars => 503"
request PUT "/v1/services/$SVC_ID/env-vars" boot_token '[]';    assert_code 503 "no store: PUT env-vars => 503"
request GET "/v1/services" boot_token "";                  assert_code 200 "no store: the rest of the API is unaffected"

echo "PASS: env-vars stored in OpenBao, materialized, served; 403 gated; 503 when unconfigured"
