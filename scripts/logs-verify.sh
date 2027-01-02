#!/usr/bin/env bash
# E2E for durable logs (docs/ADR010-observability.md, w3/m5) and the Application /
# Request split + structured filters (w3/m8), against the current kubeconfig
# cluster's Loki (deploy/gitops/base/loki.yaml) + log-shipper. Proves both
# milestones' points over the real surfaces:
#
#   1. DURABLE: deploy a whoami App, wait for a boot line to ship into Loki, note
#      the pre-restart timestamp window, then `kubectl delete pod` and wait for the
#      replacement. Query the pre-restart window over REST (GET /v1/logs) AND MCP
#      (list_logs) with BEX_LOKI_URL set: the pre-restart line still returns even
#      though the pod that wrote it is gone — the kubelet buffer went with it, Loki
#      kept it.
#   2. BOUNDED: a time-range query that ends BEFORE the pre-restart line excludes
#      it — the range is a real bounded search, not best-effort over a live stream.
#   3. FALLBACK (truthful degraded answer): rerun the same post-restart query with
#      BEX_LOKI_URL unset. The pre-restart line is GONE (the new pod's buffer never
#      held it) — the honest live-only answer. In the same mode, `type=request` and
#      the structured filters return 503, never a fake empty page (w3/m8).
#   4. REQUEST (w3/m8): curl the App through the Traefik edge on a unique path, then
#      `type=request` returns exactly that access line with a truthful method/status,
#      the `path` filter finds it, and a wrong-status filter excludes it.
#   5. SPLIT (w3/m8): `type=app` returns NO request lines and `type=request` returns
#      no app lines — the split is clean in both directions.
#   6. LEVEL (w3/m8): a JSON-logging fixture App plants one error line; `level=error`
#      isolates exactly it, and its plaintext line reads `info`, as Render labels a
#      line with no level (w4/838), never guessed from its words.
#   7. DISCOVERY (w3/m8): `list_log_label_values` / GET /v1/logs/values answers
#      `level` and `method` with Render's fixed lists (w6/344) and lists the
#      service's own statuses, hosts, types and instances — and never another
#      service's (tenancy).
#
# Like secrets-verify.sh, bex-api runs on the host (go build) talking to the
# cluster apiserver via $KUBECONFIG; Loki and Hydra are reached through kubectl
# port-forwards (Hydra unconditionally — bex-api now refuses to start without
# BEX_HYDRA_ADMIN_URL regardless of authz/BEX_OPENFGA_URL, so a bearer is always
# minted via the seeded bex-bootstrap client, same pattern as secrets-verify.sh).
# bex-api keeps its rows in a throwaway Postgres of this run's own, as it needs
# one to start at all (w22/m1227), under a control-plane identity of its own
# (BEX_CP_IDENTITY), so it prunes nothing another bex-api on the cluster owns.
# Through that control plane's API the run makes a workspace with bex-bootstrap
# its admin, and the fixture Apps live in that workspace's namespace.
# The operator itself does NOT run on the host — this script never starts one —
# so the target cluster must already have something reconciling App CRs: prod's
# in-cluster manager (the common case, via `HCLOUD_TOKEN=… scripts/ops/fetch-app-kubeconfig.sh <path>`
# — no mgmt cluster post-pivot), or on the CAPD mock cluster the operator
# scripts/mock-cluster.sh deploys, which every dev-N shares.
#
# Usage: scripts/logs-verify.sh      # respects $KUBECONFIG; exits 0 on pass
# Requires: kubectl, curl, jq, yq v4, go, docker; a cluster with Loki + log-shipper synced
# (deploy/gitops/base/loki.yaml + log-shipper.yaml), Hydra (ns auth, or AUTH_NS) for the bearer
# token bex-api now unconditionally requires to start, and an operator reconciling
# App CRs (prod: the in-cluster manager; the mock cluster's shared operator).
# A dev-N stack has all of it: Hydra (AUTH_NS=dev-N-auth), Loki, and a shipper
# that runs production's request and JSON-level pipelines
# (scripts/dev-env/values/log-shipper.values.yaml, w22/146). Run it there with
# KUBECONFIG naming dev-N's .kubeconfig, AUTH_NS set to dev-N-auth, and
# BEX_BOOTSTRAP_CLIENT_SECRET exported as dev-N-bootstrap-secret, the value
# dev-env.sh seeds. The preflight refuses a cluster whose shipper has no
# request pipeline. On any cluster but the local one,
# BEX_BOOTSTRAP_CLIENT_SECRET (exported or in .env) must be the secret that
# cluster was deployed with (scripts/lib/verify-bootstrap-secret.sh).
set -euo pipefail
cd "$(dirname "$0")/.."
# `go run`'s own PID is a wrapper, not its compiled child — walking up from the
# repo root (no go.mod there; the workspace is lego/go.work) also fails to
# resolve the module. Both bit this script before; build once instead (below).
export GOWORK="$PWD/lego/go.work"

# shellcheck source=scripts/lib/throwaway-postgres.sh
. scripts/lib/throwaway-postgres.sh
# shellcheck source=scripts/lib/mcp-session.sh
. scripts/lib/mcp-session.sh
# shellcheck source=scripts/lib/wait-server.sh
. scripts/lib/wait-server.sh
# shellcheck source=scripts/ops/lib/port-forward.sh
. scripts/ops/lib/port-forward.sh

MON_NS=monitoring
AUTH_NS=${AUTH_NS:-auth} # a dev-N stack's Hydra is in dev-N-auth
TRAEFIK_NS=traefik
SVC=whoami-logs   # a dedicated App so a rerun never collides with examples/whoami
JSVC=jsonlog-logs # the JSON-logging fixture App (level labelling, w3/m8)
HOST=logs-verify.local
NONCE="m8-$(date -u +%s)" # unique per run: the exact request path / planted line

# Loki, Hydra and the Traefik edge: this run's own port-forwards, set once up.
LOKI=""
EDGE_PORT="" # the Traefik websecure entrypoint: plain HTTP to a tenant host is redirected (w8/m118)
API=127.0.0.1:18090
CP=127.0.0.1:18091 # bex-api's control-plane listener (BEX_CP_ADDR)
CP_TOKEN="$(openssl rand -hex 16)"
CP_IDENTITY="logs-verify-$(openssl rand -hex 4)"
DB="$CP_IDENTITY-db" # bex-api's throwaway control-plane database
# Render's log reads name their workspace (`ownerId is required`, w6/354): the
# one this run creates below, whose namespace holds the fixture Apps.
OWNER=""
APP_NS=""
HYDRA_PUBLIC=""
HYDRA_ADMIN=""
API_PID=""
OP_PID=""
BINDIR="" # this run's bex-api build, about 150 MB, and its log

cleanup() {
  [ -n "$OP_PID" ] && { kill "$OP_PID" 2>/dev/null || true; }
  # bex-api drains for some seconds; a rerun needs its ports.
  [ -n "$API_PID" ] && { kill "$API_PID" 2>/dev/null || true; wait "$API_PID" 2>/dev/null || true; }
  pf_stop_all
  if [ -n "$APP_NS" ]; then
    kubectl -n "$APP_NS" delete job -l app.bex.co/app="$JSVC" --ignore-not-found >/dev/null 2>&1 || true
    kubectl -n "$APP_NS" delete app.app.bex.co "$SVC" "$JSVC" --ignore-not-found >/dev/null 2>&1 || true
  fi
  # Only what this run's control plane stamped with its own identity.
  kubectl delete namespace -l "app.bex.co/control-plane=$CP_IDENTITY" --wait=false >/dev/null 2>&1 || true
  docker rm -f -v "$DB" >/dev/null 2>&1 || true
  [ -z "$BINDIR" ] || rm -rf "$BINDIR"
}
trap cleanup EXIT
# A `curl -f` failing inside $(…) ends the run under set -e before any fail()
# can speak: name the line instead of exiting with curl's bare 22.
trap 'rc=$?; printf "\033[31mFAIL\033[0m line %s exited %s: %s\n" "$LINENO" "$rc" "$BASH_COMMAND" >&2' ERR

pass() { printf '\033[32mPASS\033[0m %s\n' "$1"; }
fail() { printf '\033[31mFAIL\033[0m %s\n' "$1"; exit 1; }
info() { printf '\033[36m•\033[0m %s\n' "$1"; }

# --- preflight: Loki must be synced, else this test can't prove anything ---
if ! kubectl -n "$MON_NS" get svc loki >/dev/null 2>&1; then
  fail "Loki service not found in ns/$MON_NS — sync deploy/gitops/base/loki.yaml first (mock-cluster.sh + GitOps)."
fi
# The request (4), attribution (4b) and level (6) phases read lines only
# production's pipelines write (deploy/gitops/base/log-shipper.yaml, which a
# dev-N's shipper copies): its Traefik pipeline, found by its ServiceName
# regex, and its JSON-level parsing. Without them the run fails at phase 4
# after minutes, blaming Traefik.
expr_line="$(kubectl -n "$MON_NS" get configmap -o json \
  | jq -r '.items[] | (.data // {}) | to_entries[] | .value' 2>/dev/null \
  | grep -F 'expression =' | grep -F '@kubernetes' | head -n1 || true)"
[ -n "$expr_line" ] \
  || fail "no deployed ConfigMap in ns/$MON_NS carries the shipper's Traefik ServiceName regex: this cluster's log-shipper has no request pipeline, so phases 4-7 cannot pass here (on a dev-N, \`bash scripts/dev-env.sh N up\` installs one)"
# Resolved before the run changes the cluster (see the helper for the rules).
. scripts/lib/verify-bootstrap-secret.sh && bex_verify_bootstrap_secret || exit 1

# --- port-forward Loki ---
pf_start kubectl -n "$MON_NS" -- svc/loki 3100 || fail "no port-forward to Loki"
LOKI="$pf_addr"
curl -sf "http://$LOKI/ready" >/dev/null 2>&1 || info "loki /ready not yet 200 (still starting is OK if pushes land)"

# --- build bex-api once; BEX_HYDRA_ADMIN_URL is now unconditionally required to
#     even start, so mint a bearer too (authz stays off — no BEX_OPENFGA_URL — but
#     AuthN alone still 401s an unauthenticated GET /v1/logs) ---
BINDIR="$(mktemp -d)"
info "building bex-api, and starting its throwaway control-plane database"
CP_DB_URI="$(bex_throwaway_postgres "$DB")" || fail "no control-plane database for bex-api"
(cd lego/backend && go build -o "$BINDIR/bex-api" ./cmd/api)

pf_start kubectl -n "$AUTH_NS" -- svc/hydra-public 4444 || fail "no port-forward to Hydra's public API"
HYDRA_PUBLIC="$pf_addr"
pf_start kubectl -n "$AUTH_NS" -- svc/hydra-admin 4445 || fail "no port-forward to Hydra's admin API"
HYDRA_ADMIN="$pf_addr"

info "seeding the bex-bootstrap OAuth2 client + minting a bearer token"
HYDRA_ADMIN_URL="http://$HYDRA_ADMIN" bash scripts/ops/auth-bootstrap-client.sh >/dev/null
# shellcheck source=scripts/ops/lib/curl-auth.sh
. scripts/ops/lib/curl-auth.sh
BOOT_TOKEN="$(bex_hydra_token_request BEX_BOOTSTRAP_CLIENT_SECRET bex-bootstrap "http://$HYDRA_PUBLIC/oauth2/token" -f \
  | yq -p json '.access_token // ""' -)"
[ -n "$BOOT_TOKEN" ] && [ "$BOOT_TOKEN" != "null" ] || fail "no access_token for the bootstrap client"
api_curl() { bex_curl_bearer BOOT_TOKEN "$@"; }

# --- start bex-api on the host with Loki wired ---
start_api() { # $1 = BEX_LOKI_URL (empty => fallback)
  # A `go run`-backgrounded process's PID is its wrapper, not the compiled child
  # holding the port — killing it orphans the real server, so the NEXT start_api
  # call's healthz check can pass against the STALE (wrong-BEX_LOKI_URL) orphan
  # and silently invalidate the fallback assertion below. Run the built binary.
  [ -n "$API_PID" ] && { kill "$API_PID" 2>/dev/null || true; wait "$API_PID" 2>/dev/null || true; API_PID=""; }
  # BEX_ALLOW_INSECURE_AUTHZ=1: no OpenFGA here, and bex-api refuses to start
  # without one otherwise; bex-bootstrap is its workspace's one member.
  BEX_API_ADDR="$API" BEX_LOKI_URL="$1" \
    BEX_HYDRA_ADMIN_URL="http://$HYDRA_ADMIN" BEX_ALLOW_INSECURE_AUTHZ=1 \
    BEX_CP_DB_URI="$CP_DB_URI" BEX_CP_ADDR="$CP" BEX_CP_TOKEN="$CP_TOKEN" BEX_CP_IDENTITY="$CP_IDENTITY" \
    "$BINDIR/bex-api" >"$BINDIR/api.log" 2>&1 &
  API_PID=$!
  wait_server "http://$API/healthz" 30 "$API_PID" "$BINDIR/api.log" || fail "bex-api did not come up"
}

start_api "http://$LOKI"

# --- this run's workspace: bex-bootstrap its admin, its namespace the Apps' ---
info "creating this run's workspace through the control-plane API"
# The body goes inline: the bearer helper's stdin carries the token. Pro, the
# cheapest plan with HTTP request logs (core.FeatureRequestLogs, as on Render):
# on Hobby every type=request read below is refused before it reaches a store.
tenant="$(bex_curl_bearer CP_TOKEN -s -X POST -H 'Content-Type: application/json' \
  -d "$(jq -nc '{name:"logs-verify",plan:"pro",admin:"bex-bootstrap"}')" "http://$CP/v1/tenants")" \
  || { tail -n 40 "$BINDIR/api.log" >&2; fail "the control-plane API did not answer; the end of bex-api's log is above"; }
OWNER="$(jq -r '.id // ""' <<<"$tenant" 2>/dev/null || true)"
[ -n "$OWNER" ] || fail "the control-plane API created no workspace: $(head -c 400 <<<"$tenant")"
APP_NS="$OWNER"
# Nothing kicks the namespace reconciler on a control-plane tenant create, so
# the namespace comes with its next pass: up to its 60 s resync
# (defaultNamespaceResync) after bex-api started, plus the pass, which reads
# every managed object on the cluster. 60 s of waiting lost that race on dev-22.
kubectl wait --for=create "namespace/$APP_NS" --timeout=150s >/dev/null || fail "the control plane never made namespace $APP_NS"
info "workspace $OWNER, namespace $APP_NS"

# --- deploy the App and wait for it Running ---
# spec.hosts gives it an Ingress on the shared Traefik edge regardless of
# BEX_BASE_DOMAIN, which is what makes the request-log phase (4) possible.
# Both labels bex-api's projection stamps: bex.co/tenant is what its log
# reads gate the App on, and the operator reconciles an App in a workspace
# namespace only when app.bex.co/workspace names that namespace (codex #4).
info "deploying App/$SVC (host $HOST)"
cat <<YAML | kubectl apply -f - >/dev/null
apiVersion: app.bex.co/v1alpha1
kind: App
metadata: { name: $SVC, namespace: $APP_NS, labels: { bex.co/tenant: $OWNER, app.bex.co/workspace: $OWNER } }
spec:
  image: traefik/whoami
  port: 80
  hosts: [$HOST]
YAML
kubectl -n "$APP_NS" wait --for=jsonpath='{.status.phase}'=Running "app.app.bex.co/$SVC" --timeout=180s \
  || fail "App/$SVC never reached Running"

OLD_POD="$(kubectl -n "$APP_NS" get pods -l app.bex.co/app="$SVC" -o jsonpath='{.items[0].metadata.name}')"
info "pod $OLD_POD up; waiting for its boot line to ship into Loki"

# whoami prints a boot line on start; poll Loki until the OLD pod's stream appears.
lokiq() { # $1=query $2=start(ns) $3=end(ns)
  curl -sf "http://$LOKI/loki/api/v1/query_range" \
    --data-urlencode "query=$1" --data-urlencode "start=$2" --data-urlencode "end=$3" \
    --data-urlencode "limit=100" --data-urlencode "direction=backward"
}
WINDOW_START="$(date -u -v-5M +%s 2>/dev/null || date -u -d '5 min ago' +%s)000000000"
for _ in $(seq 1 30); do
  now="$(date -u +%s)000000000"
  n="$(lokiq "{namespace=\"$APP_NS\", app=\"$SVC\", container=\"app\"}" "$WINDOW_START" "$now" | jq '[.data.result[].values[]] | length')"
  [ "${n:-0}" -gt 0 ] && break
  sleep 2
done
[ "${n:-0}" -gt 0 ] || fail "no lines shipped to Loki after 60s — check the log-shipper DaemonSet"
pass "boot line(s) for $OLD_POD are in Loki ($n line(s))"
# A line names its instance by a public id derived from the pod name
# (<resource>-<slug>, w4/m736), never by the name, and an `instance` filter
# takes only Render's srv-/crn- ids (w6/353), which a hand-applied App has
# none of. So read the old pod's id now, while its lines are the only ones.
instances() { jq -r '[.logs[]?.labels[]? | select(.name == "instance") | .value] | unique | join(",")'; }
OLD_INSTANCE="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&limit=100" | instances)"
[ -n "$OLD_INSTANCE" ] && [[ "$OLD_INSTANCE" != *,* ]] \
  || fail "before the restart $SVC's lines should name one instance, got '$OLD_INSTANCE'"

# --- restart: delete the pod, wait for a NEW one ---
info "deleting pod $OLD_POD to force a restart"
# A terminating pod stays Ready through its preStop drain and shutdown delay,
# which can outlast a minute: wait out its own grace period, so the claims
# below are made with the old pod (and its kubelet buffer) really gone.
GRACE="$(kubectl -n "$APP_NS" get pod "$OLD_POD" -o jsonpath='{.spec.terminationGracePeriodSeconds}')"
GONE_WITHIN=$((${GRACE:-30} + 60))
kubectl -n "$APP_NS" delete pod "$OLD_POD" --wait=false >/dev/null
kubectl -n "$APP_NS" wait --for=delete "pod/$OLD_POD" --timeout="${GONE_WITHIN}s" >/dev/null \
  || fail "pod $OLD_POD was still there ${GONE_WITHIN}s after its delete"
kubectl -n "$APP_NS" wait --for=condition=Ready pod -l app.bex.co/app="$SVC" --timeout=120s >/dev/null \
  || fail "replacement pod never became Ready"
NEW_POD="$(kubectl -n "$APP_NS" get pods -l app.bex.co/app="$SVC" -o name | sed 's|^pod/||' | grep -vxF "$OLD_POD" | head -n1 || true)"
[ -n "$NEW_POD" ] || fail "pod was not actually replaced"
info "replacement pod is $NEW_POD (old $OLD_POD is gone, and so is its kubelet buffer)"

START_RFC="$(date -u -v-10M +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '10 min ago' +%Y-%m-%dT%H:%M:%SZ)"
END_RFC="$(date -u +%Y-%m-%dT%H:%M:%SZ)"

# 1. DURABLE over REST: the pre-restart window still returns lines from the OLD
#    pod. Oldest first, so its lines lead the page whatever the new pod wrote.
rest="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&startTime=$START_RFC&endTime=$END_RFC&direction=forward&limit=100")"
oldlines="$(jq --arg i "$OLD_INSTANCE" '[.logs[]? | select(any(.labels[]?; .name == "instance" and .value == $i))] | length' <<<"$rest")"
[ "${oldlines:-0}" -gt 0 ] \
  && pass "REST: $oldlines pre-restart line(s) from the deleted pod $OLD_POD ($OLD_INSTANCE) still served (durable)" \
  || fail "REST returned no lines from the deleted pod ($OLD_INSTANCE) — durability broken: $(head -c 400 <<<"$rest")"

# 1b. DURABLE over MCP list_logs (same read, agent surface): POST /mcp with
#     the same bearer, as an agent calls it.
mcp_call() { bex_mcp_call "$1" "$2" api_curl -f "http://$API/mcp"; } # tool arguments-json
mcp="$(mcp_call list_logs "$(jq -nc --arg w "$OWNER" --arg r "$SVC" --arg s "$START_RFC" --arg e "$END_RFC" \
  '{workspaceId:$w,resource:[$r],startTime:$s,endTime:$e,direction:"forward",limit:100}')")" || fail "MCP list_logs: the call failed"
jq -e --arg i "$OLD_INSTANCE" '.error == null and .result.isError != true and
  ([.result.structuredContent.logs[]? | select(any(.labels[]?; .name == "instance" and .value == $i))] | length > 0)' <<<"$mcp" >/dev/null \
  && pass "MCP list_logs: pre-restart lines from $OLD_POD ($OLD_INSTANCE) present too (three-adapter parity)" \
  || fail "MCP list_logs returned no lines from the deleted pod $OLD_POD ($OLD_INSTANCE): $(head -c 400 <<<"$mcp")"

# 2. BOUNDED: a range ending before the run excludes everything.
past="$(date -u -v-1H +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '1 hour ago' +%Y-%m-%dT%H:%M:%SZ)"
past_end="$(date -u -v-30M +%Y-%m-%dT%H:%M:%SZ 2>/dev/null || date -u -d '30 min ago' +%Y-%m-%dT%H:%M:%SZ)"
empty="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&startTime=$past&endTime=$past_end&limit=100" | jq '.logs | length')"
[ "${empty:-1}" -eq 0 ] \
  && pass "BOUNDED: a pre-run time range returns 0 lines (real bounds, not a live tail)" \
  || fail "a pre-run time range should be empty, got $empty lines"

# 3. FALLBACK: same post-restart query with Loki unwired => the deleted pod's
#    lines are GONE (only the live pod's buffer remains) — the truthful answer.
start_api ""
fb="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&startTime=$START_RFC&endTime=$END_RFC&limit=100")"
NEW_INSTANCE="$(instances <<<"$fb")"
[ -n "$NEW_INSTANCE" ] && [[ "$NEW_INSTANCE" != *,* ]] && [ "$NEW_INSTANCE" != "$OLD_INSTANCE" ] \
  && pass "FALLBACK: with BEX_LOKI_URL unset only the live pod's lines ($NEW_INSTANCE) remain; the deleted pod's ($OLD_INSTANCE) are gone (honest live-only answer)" \
  || fail "fallback should answer only the live pod's lines, not the deleted pod's ($OLD_INSTANCE): its lines name '${NEW_INSTANCE:-no instance}'"

# 3b. FALLBACK HONESTY (w3/m8): the labels live in the store, not in a pod's
#     stdout — so a store-only filter is REFUSED (503), never silently ignored and
#     answered with unfiltered lines.
for filter in "type=request" "level=error" "statusCode=500" "method=GET" "path=/x"; do
  answer="$(api_curl -s -w '\n%{http_code}' "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&$filter")"
  code="${answer##*$'\n'}"
  [ "$code" = "503" ] || fail "fallback: $filter should be 503 (store-only), got $code: $(head -c 300 <<<"${answer%$'\n'*}")"
done
pass "FALLBACK HONESTY: type=request + every store-only filter => 503, not a fake empty page"

# --- back to the Loki-wired API for the w3/m8 phases ---
start_api "http://$LOKI"

# 4. REQUEST: drive one request through the real Traefik edge on a unique path, then
#    read it back as a request log with a truthful method/status.
pf_start kubectl -n "$TRAEFIK_NS" -- svc/traefik 443 || fail "no port-forward to the Traefik edge"
EDGE_PORT="$pf_port"
# -k: the fixture host has no issued certificate, so Traefik serves its default.
# --connect-to keeps the URL on :443 — the redirect sends any other port there.
curl -sfk --connect-to "$HOST:443:127.0.0.1:$EDGE_PORT" "https://$HOST/$NONCE" >/dev/null \
  || fail "could not reach App/$SVC through the Traefik edge (Host: $HOST) — no access line to verify"
info "requested https://$HOST/$NONCE through the edge; waiting for the access line to ship"

req=""
for _ in $(seq 1 30); do
  req="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&type=request&limit=100")"
  # The nonce is the request path, a label since w4/m325 (the message is
  # Render's summary); an older bex-api kept it in the raw access line.
  echo "$req" | jq -e --arg n "$NONCE" '[.logs[] | select((.message | contains($n)) or any(.labels[]?; .name == "path" and (.value | contains($n))))] | length > 0' >/dev/null 2>&1 && break
  sleep 2
done
line="$(echo "$req" | jq -c --arg n "$NONCE" 'first(.logs[] | select((.message | contains($n)) or any(.labels[]?; .name == "path" and (.value | contains($n)))))' 2>/dev/null)"
[ -n "$line" ] && [ "$line" != "null" ] \
  || fail "type=request returned no access line for /$NONCE after 60s (check Traefik access logs + the shipper)"

lbl() { echo "$line" | jq -r --arg k "$1" 'first(.labels[] | select(.name == $k) | .value) // ""'; }
[ "$(lbl type)" = "request" ] || fail "the access line's type label is '$(lbl type)', want request"
[ "$(lbl method)" = "GET" ] || fail "the access line's method label is '$(lbl method)', want GET"
[ "$(lbl statusCode)" = "200" ] || fail "the access line's statusCode label is '$(lbl statusCode)', want 200"
pass "REQUEST: type=request returns the access line for /$NONCE (method=GET, statusCode=200 — truthful)"

# path is line-searchable (never a stream label — the cardinality budget), statusCode narrows.
n_path="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&type=request&path=/$NONCE&limit=100" | jq '.logs | length')"
[ "${n_path:-0}" -gt 0 ] || fail "the path filter should find /$NONCE, got $n_path lines"
n_500s="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&type=request&statusCode=5*&limit=100" \
  | jq --arg n "$NONCE" '[.logs[] | select((.message | contains($n)) or any(.labels[]?; .name == "path" and (.value | contains($n))))] | length')"
[ "${n_500s:-1}" -eq 0 ] || fail "statusCode=5* must exclude the 200 access line, got $n_500s"
pass "REQUEST FILTERS: path=/$NONCE finds it; statusCode=5* excludes it (filters really narrow)"

# 4b. TENANT ATTRIBUTION (w6/m131). Everything above runs in this run's own
#     tea-<xid> workspace namespace, but a fixture in `default`, exactly the
#     namespace the w6/m131 bug did NOT break, would have passed. The
#     shipper reconstructs {namespace, app} by parsing Traefik's ServiceName, and
#     its regex was anchored to the literal `default`; under ADR043 a tenant App
#     lives in `tea-<xid>`, so every REAL service's access line was dropped as
#     not_a_tenant_app while this script's own fixture kept passing. Running this
#     script in production would have gone green through the entire outage.
#
#     So assert the property the fixture cannot: that the regex in the LIVE,
#     DEPLOYED ConfigMap (read in the preflight) attributes a tenant
#     namespace. Reading the cluster's own copy (not the repo's) is what makes
#     this answer "did the GitOps change actually reach the running shipper?" —
#     including the w3/m13 failure mode where Argo CD freezes the live
#     ConfigMap at an older render.
deployed_re="${expr_line#*\"}"
deployed_re="${deployed_re%\"*}"
# RE2 named groups and \d are not POSIX ERE; translate for grep -E.
# The ConfigMap holds River SOURCE, so \d appears escaped as \\d; handle a
# single backslash too in case the config is ever written unescaped.
ere="$(printf '%s' "$deployed_re" | sed -e 's/(?P<[a-z]*>/(/g' -e 's/\\\\d/[0-9]/g' -e 's/\\d/[0-9]/g')"
info "deployed ServiceName regex: $deployed_re"
XID=abcdefghijklmnopqrst # 20 chars, the [a-z0-9]{20} xid shape
grep -Eq "$ere" <<<"tea-$XID-tea-$XID-web-80@kubernetes" \
  || fail "the DEPLOYED ServiceName regex does not match a tenant (tea-<xid>) namespace — every tenant access line is being dropped as not_a_tenant_app (w6/m131). Deployed: $deployed_re"
grep -Eq "$ere" <<<"default-$SVC-80@kubernetes" \
  || fail "the deployed ServiceName regex no longer matches the shared \`default\` namespace — its Apps would stop being attributed. Deployed: $deployed_re"
if grep -Eq "$ere" <<<"kube-system-traefik-80@kubernetes"; then
  fail "the deployed ServiceName regex matches a NON-tenant namespace (kube-system) — platform access lines would be attributed to a tenant App. Deployed: $deployed_re"
fi
pass "TENANT ATTRIBUTION: the live shipper regex attributes tea-<xid> AND default, and rejects kube-system"

# 5. SPLIT: the two types don't bleed into each other, in either direction.
app_reqs="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&type=app&limit=100" \
  | jq '[.logs[] | select(.labels[]? | select(.name == "type") | .value == "request")] | length')"
[ "${app_reqs:-1}" -eq 0 ] || fail "type=app returned $app_reqs request line(s) — the split leaks"
req_apps="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$SVC&type=request&limit=100" \
  | jq '[.logs[] | select(.labels[]? | select(.name == "type") | .value == "app")] | length')"
[ "${req_apps:-1}" -eq 0 ] || fail "type=request returned $req_apps app line(s) — the split leaks"
pass "SPLIT: type=app excludes access lines and type=request excludes app lines (clean both ways)"

# 6. LEVEL: a JSON-logging fixture plants exactly one error line. A cron-type App is
#    the CR path that honors spec.command, and `kubectl create job --from` runs it
#    once now — its pod carries the App label, so the shipper treats it as app logs.
info "deploying the JSON-logging fixture App/$JSVC and planting one error line"
cat <<YAML | kubectl apply -f - >/dev/null
apiVersion: app.bex.co/v1alpha1
kind: App
metadata: { name: $JSVC, namespace: $APP_NS, labels: { bex.co/tenant: $OWNER, app.bex.co/workspace: $OWNER } }
spec:
  type: cron_job
  schedule: "0 0 31 2 *" # never fires on its own (Feb 31) — the run below is explicit
  image: busybox
  command: >-
    echo '{"level":"info","msg":"json fixture up $NONCE"}';
    echo '{"level":"error","msg":"planted failure $NONCE"}';
    echo 'plain text, not json $NONCE'
YAML
for _ in $(seq 1 30); do kubectl -n "$APP_NS" get cronjob "$JSVC" >/dev/null 2>&1 && break; sleep 2; done
kubectl -n "$APP_NS" get cronjob "$JSVC" >/dev/null 2>&1 || fail "the operator never created CronJob/$JSVC"
kubectl -n "$APP_NS" create job "$JSVC-$NONCE" --from="cronjob/$JSVC" >/dev/null
kubectl -n "$APP_NS" wait --for=condition=complete "job/$JSVC-$NONCE" --timeout=120s >/dev/null \
  || fail "the JSON-logging fixture job never completed"

errs=""
for _ in $(seq 1 30); do
  errs="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$JSVC&type=app&level=error&limit=100")"
  [ "$(echo "$errs" | jq '.logs | length')" -gt 0 ] && break
  sleep 2
done
n_err="$(echo "$errs" | jq '.logs | length')"
[ "${n_err:-0}" -eq 1 ] || fail "level=error should isolate exactly the 1 planted line, got ${n_err:-0}"
echo "$errs" | jq -e --arg n "$NONCE" '.logs[0].message | contains("planted failure") and contains($n)' >/dev/null \
  || fail "level=error returned the wrong line: $(echo "$errs" | jq -c '.logs[0].message')"
pass "LEVEL: level=error isolates exactly the planted error line (parsed from JSON, not guessed)"

# A line with no level reads `info`, as on Render (w4/838): level=info finds the
# plaintext line beside the JSON info line, and never the error line.
infos="$(api_curl -sf "http://$API/v1/logs?ownerId=$OWNER&resource=$JSVC&type=app&level=info&limit=100")"
jq -e --arg n "$NONCE" '[.logs[].message | select(contains($n))] as $m
  | ($m | any(contains("plain text, not json"))) and ($m | any(contains("json fixture up"))) and ($m | all(contains("planted failure") | not))' <<<"$infos" >/dev/null \
  && pass "LEVEL: the plaintext line reads info, as Render labels a line with no level (never guessed from its words)" \
  || fail "level=info should hold the plaintext and JSON info lines and not the error line: $(jq -c '[.logs[].message]' <<<"$infos" | head -c 400)"

# 7. DISCOVERY. Render answers `level` and `method` with one fixed list for
#    every resource, whatever its lines carry (w6/344). statusCode, host,
#    instance and type list what the asking resource's own lines carry.
RENDER_LEVELS='["debug","info","notice","warning","error","critical","alert","emergency"]'
RENDER_METHODS='["GET","HEAD","POST","PUT","DELETE","CONNECT","OPTIONS","TRACE","PATCH"]'
label_values() { api_curl -sf "http://$API/v1/logs/values?ownerId=$OWNER&resource=$1&label=$2&limit=100"; } # resource label
for r in "$SVC" "$JSVC"; do
  got="$(label_values "$r" level)"
  jq -e --argjson want "$RENDER_LEVELS" '. == $want' <<<"$got" >/dev/null \
    || fail "level discovery for $r should answer Render's eight levels, got $got"
  got="$(label_values "$r" method)"
  jq -e --argjson want "$RENDER_METHODS" '. == $want' <<<"$got" >/dev/null \
    || fail "method discovery for $r should answer Render's nine methods, got $got"
done
statuses="$(label_values "$SVC" statusCode)"
jq -e 'index("200") != null' <<<"$statuses" >/dev/null || fail "statusCode discovery should list 200 for $SVC, got $statuses"
hosts="$(label_values "$SVC" host)"
jq -e --arg h "$HOST" 'index($h) != null' <<<"$hosts" >/dev/null || fail "host discovery should list $HOST for $SVC, got $hosts"
pass "DISCOVERY: level and method answer Render's fixed lists; $SVC's statusCode and host list its request's ($(jq -c . <<<"$statuses"), $(jq -c . <<<"$hosts"))"

# TENANCY: the JSON fixture never served a request, so the labels only a
# request line carries list nothing for it, and its types hold no request:
# discovery reads the asking service's lines, never the whole store's.
for label in statusCode host; do
  got="$(label_values "$JSVC" "$label")"
  [ "$(jq 'length' <<<"$got")" -eq 0 ] || fail "TENANCY LEAK: $JSVC has no request logs but $label discovery returned $got"
done
jtypes="$(label_values "$JSVC" type)"
jq -e 'index("app") != null and index("request") == null' <<<"$jtypes" >/dev/null \
  || fail "TENANCY LEAK (or no line of its own): $JSVC's type discovery should list app and no request, got $jtypes"
# Discovery names each instance under the asking resource (<resource>-<slug>),
# so a leaked $SVC pod would read as $JSVC-<that pod's slug>: compare slugs.
jinst="$(label_values "$JSVC" instance)"
for inst in "$OLD_INSTANCE" "$NEW_INSTANCE"; do
  slug="${inst#"$SVC"-}"
  jq -e --arg pre "$JSVC-" --arg s "${slug:0:5}" 'length > 0 and ([.[] | ltrimstr($pre) | .[0:5]] | index($s) == null)' <<<"$jinst" >/dev/null \
    || fail "TENANCY LEAK (or no instance of its own): $JSVC's instance discovery $jinst lists $SVC's instance $inst"
done
pass "TENANCY: $JSVC's discovery never returns $SVC's statuses, host, request type or pods (scoped to the caller's service)"

# 7b. The same discovery over MCP, under the official tool's name/args: a
#     value only the store's request line holds.
mcpv="$(mcp_call list_log_label_values "$(jq -nc --arg w "$OWNER" --arg r "$SVC" '{workspaceId:$w,label:"statusCode",resource:[$r]}')")" \
  || fail "MCP list_log_label_values: the call failed"
jq -e '.error == null and .result.isError != true and (.result | tostring | contains("200"))' <<<"$mcpv" >/dev/null \
  && pass "MCP list_log_label_values: discovers the same statuses (three-adapter parity)" \
  || fail "MCP list_log_label_values did not list $SVC's status 200: $(head -c 400 <<<"$mcpv")"

echo
pass "logs verified: history survives restarts; the app/request split is real and clean; level=error is truthful; discovery is scoped"
