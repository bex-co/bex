#!/usr/bin/env bash
# verify-tenant-isolation.sh — the ADR043 tenant-isolation reachability matrix,
# run against real per-workspace namespaces.
#
# Under ADR043 the tenant boundary IS the Kubernetes namespace: a workspace id
# (tea-<xid>) is used verbatim as its hosting namespace name, and the
# NamespaceReconciler gives that namespace a default-deny NetworkPolicy plus the
# same-namespace / DNS / Traefik-ingress / internet-egress allows layered on top.
# So this harness provisions two disposable workspaces through the control-plane
# tenant API, waits for their namespaces, and plants the test Apps and probe pods
# INSIDE them — every cross-workspace cell below crosses a genuinely different
# namespace, which is the boundary production actually enforces.
#
# The matrix:
#   DENY probes: cross-workspace pod and Service, platform services (bex-api,
#                OpenBao, Prometheus, zot), cloud metadata (169.254.169.254), and
#                a node's public and internal IP (kubelet :10250) — must be
#                REFUSED or TIME OUT, as the pod itself reports it. A target that
#                is not there, or a pod that could not try, is NOT TESTED: neither
#                shows that a deny held. Such a cell is tried again for three
#                minutes, because a restart is over by then.
#   ALLOW probes: same-workspace (paid) private service, public internet — must
#                SUCCEED. A Free web service takes no private traffic, as on
#                Render (ADR022 § Free-plan private-network ingress, w8/m130). A
#                blocked one is BROKEN: it breaks working tenants and lets nobody in.
#   Managed-Postgres cells, from a pod labelled as CNPG labels its instances:
#                DENY its own node, another worker and a control-plane node on
#                kubelet :10250 at every address each has, and cloud metadata;
#                ALLOW the kubernetes Service on 443, which the instance
#                manager needs.
# followed by the w7/m2 hardening section (PSS baseline admission, pod
# securityContext, SA-token automount, ResourceQuota/LimitRange), read off
# workspace A's namespace rather than a shared one.
#
# This shape was first proven by hand on the migrated production cluster on
# 2026-07-29 (w3/m31 t007) with these results — a mis-edited harness can pass
# when it should fail, so they were RUN, not guessed:
#
#   DENY  cross-namespace  (WS_A pod -> service in WS_B)          -> BLOCKED  ✓
#   ALLOW same-namespace   (WS_A pod -> service in WS_A)          -> HTTP 200 ✓
#   DENY  platform         (WS_A pod -> bex-api.bex-system:8090)  -> BLOCKED  ✓
#   DENY  cloud-metadata   (169.254.169.254)                      -> BLOCKED  ✓
#   ALLOW public internet  (example.com)                          -> REACHED  ✓
#
# The cross-namespace DENY is enforced by the NamespaceReconciler's per-namespace
# default-deny (there is no cross-namespace allow) and by the internet-egress
# policy's RFC1918/CGNAT except-list; the metadata DENY by that same except-list
# plus the cluster-wide CiliumClusterwideNetworkPolicy promoted in w3/m83 t005.
# The body below now runs all of it unattended, which is what the weekly
# isolation-matrix.yml workflow calls.
#
# There is no shared-namespace mode any more. The pre-ADR043 harness put both
# workspaces in BEX_APPS_NAMESPACE (default "default") and told them apart by
# label; AppReconciler.canonicalNamespace now refuses a workspace-labeled App in
# the bootstrap namespace outright (codex-security 2026-08 F11), so that shape
# creates no workloads at all and its ALLOW probes report a policy failure that
# is really a harness failure (issue #66). The old APPS_NS override is gone with
# it.
#
# Usage:
#   KUBECONFIG=/path/to/app-cluster-admin.kubeconfig bash scripts/ops/verify-tenant-isolation.sh
#   TIMEOUT=3 … # override the per-probe timeout (seconds)
#
# Exit 0 on full compliance; 1 when a boundary failed; 2 when only something that
# is no boundary did: an ALLOW probe, or the harness's own setup (missing tool,
# unreachable control plane); 3 when every boundary that could be tested held. The
# cells' names are on stdout (scripts/ops/lib/verify-outcome.sh).
#
# Requires: kubectl (cluster-admin), curl and jq; a PROBE_IMAGE override needs
# a digest and sh, nc, timeout and curl that work without a capability. Creates
# two disposable hobby workspaces and deletes them again on every exit path.

set -euo pipefail

TIMEOUT="${TIMEOUT:-5}"
# Every image here runs on production nodes, so each is pinned by digest
# (scripts/image-pin-validate.sh).
PROBE_IMAGE="${PROBE_IMAGE:-curlimages/curl:8.11.1@sha256:c1fe1679c34d9784c1b0d1e5f62ac0a79fca01fb6377cdd33e90473c6f9f9a69}"
APP_IMAGE="traefik/whoami:v1.10.3@sha256:43a68d10b9dfcfc3ffbfe4dd42100dc9aeaf29b3a5636c856337a5940f1b4f1c"

# Workspace ids are minted by the control plane, so they are only known at run
# time; the probe/App names stay fixed so issue text stays comparable run to run.
WS_A=""
WS_B=""
APP_A="verify-iso-a"
APP_B="verify-iso-b"
# Egress-probe App: probe-a carries this App's `app.bex.co/app` label so it is
# label-indistinguishable from a real App pod. Under ADR043 the egress allows
# come from the NAMESPACE (allow-dns-egress + allow-internet-egress), not from a
# per-App policy — those were removed with ADR022 — but keeping the label is what
# makes an admission/selector regression that keys on App labels visible here.
# Its own Service is never targeted, so probe-a joining it is harmless.
APP_EG="verify-iso-eg"

BEX_API_NAMESPACE="${BEX_API_NAMESPACE:-bex-system}"
CP_SECRET="${BEX_CONTROL_PLANE_SECRET:-bex-control-plane}"

BEX_SYSTEM_NS="${BEX_SYSTEM_NS:-bex-system}"
OPENBAO_NS="${OPENBAO_NS:-secrets}"
MONITORING_NS="${MONITORING_NS:-monitoring}"
REGISTRY_NS="${REGISTRY_NS:-bex-registry}"

PASS=0
FAILED_PROBES=()
BROKEN_PROBES=()
UNTESTED_PROBES=()

#───────────────────────────────────────────────────────────── helpers ──────────

# shellcheck source=scripts/ops/lib/verify-outcome.sh
. "$(dirname "$0")/lib/verify-outcome.sh"

# A cell's verdict. The run goes through every cell, then ends with the worst.
log()  { echo "  [verify] $*"; }
ok()   { log "PASS  $1"; PASS=$((PASS+1)); }
fail_cell()     { log "FAIL  $1"; FAILED_PROBES+=("$1"); }
broken_cell()   { log "BROKEN  $1"; BROKEN_PROBES+=("$1"); }
untested_cell() { log "NOT TESTED  $1"; UNTESTED_PROBES+=("$1"); }

# later <cell> <reason> <probe and its arguments>: the cell's target is not there,
# or its pod could not try. try_waiting runs the probe again; no argument holds a
# space.
WAITING=()
WAITING_CELLS=()
RETRYING=false
later() {
  WAITING_CELLS+=("$1 ($2)")
  [ "$RETRYING" = true ] || log "WAIT  $1 ($2)"
  shift 2
  WAITING+=("$*")
}
try_waiting() {
  local probe probes verify_wait_left verify_wait_until
  RETRYING=true
  verify_wait_start
  while [ "${#WAITING[@]}" -gt 0 ] && verify_wait; do
    probes=("${WAITING[@]}")
    WAITING=()
    WAITING_CELLS=()
    # shellcheck disable=SC2086 # a probe and its arguments
    for probe in "${probes[@]}"; do $probe; done
  done
  [ "${#WAITING[@]}" -gt 0 ] || return 0
  for probe in "${WAITING_CELLS[@]}"; do untested_cell "$probe"; done
}

# SRC_NS is the namespace every probe pod exec runs in — workspace A's namespace,
# set once the workspace exists. All probes originate from probe-a or probe-cnpg.
SRC_NS=""

# reach <src-pod> <host> <port> — a TCP connect from the pod, in its own words:
# OPEN, CLOSED (refused, or no answer within TIMEOUT), or why it could not try.
# An exec stream that drops says nothing, so the pod is asked up to three times.
reach() {
  local answer=""
  for _ in 1 2 3; do
    # shellcheck disable=SC2016 # expanded by the pod's shell
    answer="$(kubectl exec -n "$SRC_NS" "$1" -- sh -c '
      said="$(timeout "$3" nc -z -w "$3" "$1" "$2" 2>&1)"
      code=$?
      case "$code:$said" in
        0:*) echo OPEN ;;
        *"bad address"*) echo "the pod could not resolve $1" ;;
        1:* | 124:* | 143:*) echo CLOSED ;;
        *) echo "the probe itself failed with exit $code" ;;
      esac' sh "$2" "$3" "$TIMEOUT" 2>/dev/null)" || true
    [ -z "$answer" ] || break
    sleep 2
  done
  echo "${answer:-the pod gave no answer}"
}

# probe_deny <probe-name> <src-pod> <target-host> <target-port>
# Passes only when the pod reports that it could not connect. A connection is a
# breach, on the first try or on a later one.
probe_deny() {
  local answer
  answer="$(reach "$2" "$3" "$4")"
  case "$answer" in
    CLOSED) ok "$1" ;;
    OPEN) fail_cell "$1 (CONNECTED — expected BLOCKED)" ;;
    *) later "$1" "$answer" probe_deny "$@" ;;
  esac
}

# service_target <namespace> <service> <port> — the Service's ClusterIP, when a
# ready endpoint serves that port; nothing otherwise.
service_target() {
  {
    kubectl -n "$1" get service "$2" -o json &&
      kubectl -n "$1" get endpointslices -l "kubernetes.io/service-name=$2" -o json
  } 2>/dev/null | jq -rs --argjson port "$3" '
    first(.[0] as $service | .[1].items[] as $slice
      | $service.spec.ports[] | select(.port == $port) | (.name // "") as $name
      | select(any($slice.ports[]?; (.name // "") == $name)
          and any($slice.endpoints[]?; .conditions.ready != false))
      | $service.spec.clusterIP)' 2>/dev/null || true
}

# probe_deny_service <probe-name> <src-pod> <namespace> <service> <port>
# probe_deny on a Service that is read from the cluster first, so a renamed
# Service, a moved port or a target that is down is not a deny that held. The pod
# gets the address, so its DNS has no part in the verdict.
probe_deny_service() {
  local target
  target="$(service_target "$3" "$4" "$5")"
  if [ -n "$target" ]; then
    probe_deny "$1" "$2" "$target" "$5"
  else
    later "$1" "no ready endpoint serves $4:$5 in $3" probe_deny_service "$@"
  fi
}

# probe_allow <probe-name> <src-pod> <target-url>
# Expects HTTP 2xx/3xx.
probe_allow() {
  if kubectl exec -n "$SRC_NS" "$2" -- curl -sf --max-time "$TIMEOUT" -o /dev/null "$3" &>/dev/null; then
    ok "$1"
  else
    broken_cell "$1 (BLOCKED — expected CONNECTED)"
  fi
}

# probe_allow_tcp <probe-name> <src-pod> <host> <port>
# TCP allow: port open = pass.
probe_allow_tcp() {
  local answer
  answer="$(reach "$2" "$3" "$4")"
  if [ "$answer" = OPEN ]; then
    ok "$1"
  else
    broken_cell "$1 ($answer — expected OPEN)"
  fi
}

#──────────────────────────────────────── disposable workspace fixtures ─────────

[ -n "${KUBECONFIG:-}" ] || broken "set KUBECONFIG to the target app-cluster kubeconfig"
for tool in kubectl curl jq base64; do
  command -v "$tool" >/dev/null || broken "missing required command: $tool"
done
[[ "$PROBE_IMAGE" =~ ^[^[:space:]@]+@sha256:[0-9a-f]{64}$ ]] \
  || broken "PROBE_IMAGE must be pinned by an @sha256 digest, got $PROBE_IMAGE"

work_dir="$(mktemp -d)"
chmod 700 "$work_dir"
verify_outcome_file="$work_dir/outcome"
umask 077
# shellcheck source=scripts/ops/lib/port-forward.sh
. "$(dirname "$0")/lib/port-forward.sh"

# delete_disposable_tenants removes the two disposable tenant rows, which is what
# makes the NamespaceReconciler prune their namespaces — pruneOrphans keys off the
# `tenants` table, so deleting the namespace alone would just be re-created.
#
# The internal control-plane API has no DELETE /v1/tenants, and GraphQL
# deleteWorkspace needs an authenticated workspace admin (a whole disposable
# Hydra client + OpenFGA grant, as scripts/ops/verify-sandbox-isolation-live.sh
# mints), so this goes to the bex-db primary directly. Every dependent row
# cascades from the tenants FK.
#
# Fail closed on the id shape. The ids come from this script's own create
# responses, but a partial/garbled capture must never widen the statement: only
# ids matching the minted workspace format (ADR020: tea-<20-char xid>) are
# spliced in, and the DELETE is pinned to exactly those.
delete_disposable_tenants() {
  local ws list=""
  for ws in "$WS_A" "$WS_B"; do
    [ -n "$ws" ] || continue
    if [[ ! "$ws" =~ ^tea-[0-9a-v]{20}$ ]]; then
      log "REFUSING to delete a workspace row whose id is not a well-formed tea-* id"
      continue
    fi
    list="${list:+$list,}'$ws'"
  done
  [ -n "$list" ] || return 0
  local primary
  primary="$(kubectl -n "$BEX_API_NAMESPACE" get clusters.postgresql.cnpg.io bex-db \
    -o jsonpath='{.status.currentPrimary}' 2>/dev/null || true)"
  if [ -z "$primary" ]; then
    log "WARNING: bex-db has no primary — delete disposable workspaces $list by hand"
    return 0
  fi
  if printf 'DELETE FROM tenants WHERE id IN (%s);\n' "$list" \
    | kubectl -n "$BEX_API_NAMESPACE" exec -i "$primary" -c postgres -- \
        psql -X -q -v ON_ERROR_STOP=1 -U postgres -d bex >/dev/null 2>&1; then
    log "deleted disposable workspace rows $list (namespaces prune on the next reconcile)"
  else
    log "WARNING: deleting disposable workspaces $list failed — remove them by hand"
  fi
}

# purge runs one cleanup deletion, reporting failure instead of swallowing it.
# A silent cleanup is how three verify-iso-* Apps sat in production tenant
# namespaces from 2026-09-14 to 2026-09-16: they carry no bex.co/tenant label, so
# analytics correctly skips them and nothing else was ever going to notice.
purge() {
  local what="$1"
  shift
  local out
  if ! out=$(kubectl delete "$@" 2>&1); then
    log "WARNING: cleanup of $what failed — remove it by hand: $out"
  fi
}

cleanup() {
  set +e
  log "cleaning up test resources..."
  if [ -n "$WS_A" ]; then
    purge "probe pods in $WS_A" pod probe-a probe-cnpg pss-hostile-test -n "$WS_A" --ignore-not-found
    purge "apps $APP_A/$APP_EG in $WS_A" app "$APP_A" "$APP_EG" -n "$WS_A" --ignore-not-found --timeout=90s
  fi
  if [ -n "$WS_B" ]; then
    purge "app $APP_B in $WS_B" app "$APP_B" -n "$WS_B" --ignore-not-found --timeout=90s
  fi
  delete_disposable_tenants
  pf_stop_all
  # work_dir is an exact mktemp-created directory holding the control-plane
  # bearer in a curl config file.
  find "$work_dir" -type f -delete 2>/dev/null
  rmdir "$work_dir" 2>/dev/null
}
# EXIT alone is not enough: an interrupted or killed run (Ctrl-C, a harness
# timeout, a terminated CI step) never reaches it, which is exactly how the
# 2026-09-14 fixtures leaked — their Apps had no deletionTimestamp at all, so
# cleanup had never been attempted. Trapping the signals runs cleanup and then
# exits, and EXIT stays for the ordinary paths.
trap 'verify_settle $?; cleanup; verify_leave' EXIT
trap 'exit 130' INT
trap 'exit 143' TERM
trap 'exit 129' HUP

log "opening a private forward to the control-plane internal API..."
kubectl -n "$BEX_API_NAMESPACE" get deploy bex-api >/dev/null \
  || broken "bex-api is not deployed in $BEX_API_NAMESPACE"
kubectl -n "$BEX_API_NAMESPACE" get secret "$CP_SECRET" >/dev/null \
  || broken "control-plane token Secret $CP_SECRET is absent from $BEX_API_NAMESPACE"

pf_start kubectl -n "$BEX_API_NAMESPACE" -- deploy/bex-api 8091 \
  || broken "the control-plane port-forward never reported a local port"
cp_base="http://$pf_addr"

# The bearer lives only in a 0600 curl config file, never in argv or the log.
cp_token="$(kubectl -n "$BEX_API_NAMESPACE" get secret "$CP_SECRET" \
  -o 'jsonpath={.data.token}' | base64 -d)"
[ -n "$cp_token" ] || broken "the control-plane token Secret has an empty token key"
printf 'header = "Authorization: Bearer %s"\n' "$cp_token" >"$work_dir/cp.curl"
chmod 600 "$work_dir/cp.curl"
unset cp_token

cp_ready=false
for _ in $(seq 1 30); do
  if [ "$(curl -sS -o /dev/null -w '%{http_code}' "$cp_base/" 2>/dev/null)" != 000 ]; then
    cp_ready=true
    break
  fi
  sleep 1
done
[ "$cp_ready" = true ] || broken "the control-plane internal API forward did not become ready"

cp_call() {
  local method="$1" path="$2" output="$3"
  shift 3
  curl -sS --config "$work_dir/cp.curl" --output "$output" --write-out '%{http_code}' \
    -X "$method" -H 'Content-Type: application/json' "$@" "$cp_base$path"
}

# create_workspace mints one disposable hobby workspace and echoes its id. Plan
# hobby is deliberate: the harness runs three small Apps and two probe pods,
# which fit the hobby ResourceQuota, and the quota/LimitRange assertions below
# then check the tier a real hobby tenant gets.
create_workspace() {
  local name="$1" output="$2" code
  code="$(jq -nc --arg name "$name" '{name:$name,plan:"hobby"}' \
    | cp_call POST /v1/tenants "$output" --data-binary @-)"
  [ "$code" = 201 ] || broken "control-plane createTenant $name returned HTTP $code"
  jq -er '.id' "$output"
}

log "creating two disposable workspaces through the control-plane tenant API..."
run_suffix="$(date -u +%m%d%H%M%S)"
WS_A="$(create_workspace "iso-verify-a-$run_suffix" "$work_dir/ws-a.json")"
WS_B="$(create_workspace "iso-verify-b-$run_suffix" "$work_dir/ws-b.json")"
[ "$WS_A" != "$WS_B" ] || broken "workspace creation returned duplicate ids"
SRC_NS="$WS_A"
log "workspace A=$WS_A  workspace B=$WS_B"

# Billing-exclude both immediately: a disposable fixture must never reach Stripe
# or be payment-gated (ADR040 §7 Mode A, the same treatment the sandbox leg's
# fixtures get).
for ws in "$WS_A" "$WS_B"; do
  code="$(jq -nc '{excluded:true,actor:"tenant-isolation-verify"}' \
    | cp_call PATCH "/v1/tenants/$ws/billing-excluded" "$work_dir/exclude-$ws.json" \
        --data-binary @-)"
  [ "$code" = 200 ] || broken "billing-excluding disposable workspace $ws returned HTTP $code"
done

log "waiting for the NamespaceReconciler to build both namespaces (up to 120s)..."
ns_ready=false
for _ in $(seq 1 60); do
  if kubectl get namespace "$WS_A" "$WS_B" >/dev/null 2>&1 \
    && kubectl -n "$WS_A" get networkpolicy default-deny >/dev/null 2>&1 \
    && kubectl -n "$WS_B" get networkpolicy default-deny >/dev/null 2>&1; then
    ns_ready=true
    break
  fi
  sleep 2
done
[ "$ns_ready" = true ] || broken "the disposable workspace namespaces did not reconcile"

#───────────────────────────────────────────────────────── setup ─────────────────

log "creating test Apps in their own workspace namespaces..."

# Every App's namespace equals its app.bex.co/workspace label — the only shape
# AppReconciler.canonicalNamespace accepts outside the bootstrap namespace.

# App A — workspace A: the same-workspace ALLOW target, so a paid private
# service. An App with no tier is Free, and the operator labels Free pods
# app.bex.co/free-plan and app.bex.co/private-network=send-only, which
# deny-send-only-private-ingress blocks from every workspace pod (w8/m130,
# w6/m640) — that made this probe red from 2026-10-27.
kubectl apply -n "$WS_A" -f - <<EOF
apiVersion: app.bex.co/v1alpha1
kind: App
metadata:
  name: $APP_A
  namespace: $WS_A
  labels:
    app.bex.co/workspace: $WS_A
spec:
  type: private_service
  tier: starter
  image: $APP_IMAGE
  port: 80
  expose: false
EOF

# App B — workspace B: paid too, or the cross-workspace DENY probes below would
# pass on the Free-plan deny alone, without testing namespace isolation.
kubectl apply -n "$WS_B" -f - <<EOF
apiVersion: app.bex.co/v1alpha1
kind: App
metadata:
  name: $APP_B
  namespace: $WS_B
  labels:
    app.bex.co/workspace: $WS_B
spec:
  type: private_service
  tier: starter
  image: $APP_IMAGE
  port: 80
  expose: false
EOF

# App EG — workspace A, the label probe-a borrows (see the APP_EG comment above).
kubectl apply -n "$WS_A" -f - <<EOF
apiVersion: app.bex.co/v1alpha1
kind: App
metadata:
  name: $APP_EG
  namespace: $WS_A
  labels:
    app.bex.co/workspace: $WS_A
spec:
  image: $APP_IMAGE
  port: 80
  expose: false
EOF

# Both Apps are probe targets: a cell whose App never serves fails below.
log "waiting for both Apps to serve (up to 60 looks, 3s apart)..."
for _ in $(seq 1 60); do
  [ -n "$(service_target "$WS_A" "$APP_A" 80)" ] && [ -n "$(service_target "$WS_B" "$APP_B" 80)" ] && break
  sleep 3
done

# The Ready nodes, read once: which one a kubelet cell probes, and at what address.
kubectl get nodes -o json \
  | jq '.items |= map(select(any(.status.conditions[]?; .type == "Ready" and .status == "True")))' \
    >"$work_dir/nodes.json" || broken "the cluster's nodes could not be read"

log "launching probe pods..."

# probe_pod <name> <labels> — a pod in workspace A's namespace that waits to be
# exec'd into, with what a tenant's pod gets (HardenPod and
# RestrictedContainerSecurityContext, lego/operator/internal/execution/security.go).
# Like a tenant's, it may run as root and write to its own disk. The strategic
# merge adds to the container kubectl names after the pod; the default one would
# replace it.
probe_pod() {
  kubectl run "$1" -n "$SRC_NS" --image="$PROBE_IMAGE" --restart=Never --labels="$2" \
    --override-type=strategic --overrides='{"spec":{"automountServiceAccountToken":false,"hostUsers":false,
      "containers":[{"name":"'"$1"'","securityContext":{"allowPrivilegeEscalation":false,
        "capabilities":{"drop":["ALL"]},"seccompProfile":{"type":"RuntimeDefault"}}}]}}' \
    --command -- sleep 1800 &>/dev/null || true
}

# Probe pod A carries the egress-probe App's label, so it is label-indistinguishable
# from a real tenant App pod — see the header note.
probe_pod probe-a "app.bex.co/app=$APP_EG,app.bex.co/workspace=$WS_A"

# Probe pod CNPG is labelled as CloudNativePG labels a managed Postgres instance
# (cnpg.io/cluster beside the workspace label). That label takes a pod out of
# deny-tenant-node-and-metadata-egress and into allow-cnpg-apiserver-egress, so
# its cells read the boundary a real database pod has. No Cluster or Database
# carries its name, so CNPG and bex ignore it.
probe_pod probe-cnpg "cnpg.io/cluster=verify-iso-cnpg,app.bex.co/workspace=$WS_A"

# A probe pod that never starts makes every DENY cell pass for the wrong reason,
# so this is fail-closed as a harness fault (exit 2) rather than a probe result.
log "waiting for probe pods to be Ready (up to 60s)..."
kubectl wait --for=condition=Ready pod/probe-a -n "$WS_A" --timeout=60s &>/dev/null \
  || broken "probe-a never became Ready in $WS_A"
kubectl wait --for=condition=Ready pod/probe-cnpg -n "$WS_A" --timeout=60s &>/dev/null \
  || broken "probe-cnpg never became Ready in $WS_A"
CNPG_NODE="$(kubectl get pod probe-cnpg -n "$WS_A" -o jsonpath='{.spec.nodeName}')" \
  || broken "probe-cnpg's node could not be read"

#───────────────────────────────────────────────────────── deny probes ───────────

echo ""
echo "=== DENY probes (expected: BLOCKED) ==="
verify_tried=true

# Cross-workspace pod → pod (workspace A's namespace → workspace B's)
probe_deny_pod_b() {
  local ip
  ip="$(kubectl get pods -n "$WS_B" -l "app.bex.co/app=$APP_B" -o json 2>/dev/null | jq -r '
    first(.items[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True")) | .status.podIP // empty)' || true)"
  if [ -n "$ip" ]; then
    probe_deny "$1" probe-a "$ip" 80
  else
    later "$1" "App B has no ready pod" probe_deny_pod_b "$1"
  fi
}
probe_deny_pod_b "cross-workspace-pod-to-pod"

# Cross-workspace pod → App B service in workspace B's namespace
probe_deny_service "cross-workspace-service" probe-a "$WS_B" "$APP_B" 80

# tenant pod → bex-api's internal API, OpenBao, Prometheus and the zot registry
probe_deny_service "tenant-to-bex-api-internal" probe-a "$BEX_SYSTEM_NS" bex-api 8091
probe_deny_service "tenant-to-openbao" probe-a "$OPENBAO_NS" openbao 8200
probe_deny_service "tenant-to-prometheus" probe-a "$MONITORING_NS" prometheus-server 80
probe_deny_service "tenant-to-zot" probe-a "$REGISTRY_NS" zot 5000

# tenant pod → cloud instance-metadata (169.254.169.254) — the SSRF → metadata
# theft path (w7/m4). Excepted from the namespace internet-egress ipBlock AND
# egressDeny-ed by the cluster-wide CiliumClusterwideNetworkPolicy. A TCP
# connect, not an HTTP fetch: the metadata service answering any status at all
# is the reach this cell refuses.
probe_deny "metadata-egress" probe-a 169.254.169.254 80

# probe_kubelet <cell> <src-pod> <node> — DENY probes on the node's kubelet at
# each address it has (w7/m4). The public one isn't RFC1918, so the namespace
# egress except-list doesn't cover it — the Cilium host/remote-node egressDeny
# does. For another node it can't tell that deny from the Hetzner firewall on the
# nodes' public interface (bex-app-nodes, infra/terraform/main.tf), which doesn't
# see the private network: the internal cell is Cilium's alone. A node or address
# the cluster lacks is a SKIP line, as on the CAPD mock, whose nodes have no
# ExternalIP; every production node has both.
probe_kubelet() {
  local cell="$1" pod="$2" node="$3" pair ip
  if [ -z "$node" ]; then
    log "SKIP $cell-kubelet-10250 (no such node)"
    return
  fi
  for pair in internal:InternalIP external:ExternalIP; do
    ip="$(jq -r --arg node "$node" --arg type "${pair#*:}" 'first(.items[]
      | select(.metadata.name == $node) | .status.addresses[] | select(.type == $type) | .address)' "$work_dir/nodes.json")"
    if [ -n "$ip" ]; then
      probe_deny "$cell-${pair%%:*}-kubelet-10250" "$pod" "$ip" 10250
    else
      log "SKIP $cell-${pair%%:*}-kubelet-10250 ($node has no ${pair#*:})"
    fi
  done
}

# tenant pod → a node, one with a public IP where the cluster has any.
probe_kubelet node probe-a "$(jq -r '
  first((.items[] | select(any(.status.addresses[]; .type == "ExternalIP"))), .items[]) | .metadata.name' "$work_dir/nodes.json")"

#───────────────────────────────────────────────────────── allow probes ──────────

echo ""
echo "=== ALLOW probes (expected: CONNECTED) ==="

# same-workspace: probe-a → App A, a paid private service in the same namespace
probe_allow_tcp "same-workspace-private-service" probe-a "$APP_A.$WS_A.svc" 80

# public internet egress — the counter-assertion for the metadata + node DENY
# probes above: genuine external egress must still succeed from the same pod.
probe_allow "internet-egress" probe-a "https://example.com"

#──────────────────────────────────────── managed-Postgres pod egress ───────────

echo ""
echo "=== Managed-Postgres pod egress from probe-cnpg (DENY nodes + metadata, ALLOW the API server) ==="

# A CNPG pod is left out of the node deny because the control-plane nodes are
# also the kube-apiserver (w7/m33, w7/004). Its namespace's default-deny keeps
# every node out instead, and allow-cnpg-apiserver-egress lets it reach the API
# server on 443 and the 6443 backend only. These cells hold both halves.

OTHER_WORKER="$(jq -r --arg own "$CNPG_NODE" 'first(.items[] | select(.metadata.name != $own
  and (.metadata.labels | has("node-role.kubernetes.io/control-plane") | not)) | .metadata.name)' "$work_dir/nodes.json")"
CONTROL_PLANE="$(jq -r 'first(.items[]
  | select(.metadata.labels | has("node-role.kubernetes.io/control-plane")) | .metadata.name)' "$work_dir/nodes.json")"
probe_kubelet cnpg-own-node probe-cnpg "$CNPG_NODE"
probe_kubelet cnpg-other-worker probe-cnpg "$OTHER_WORKER"
probe_kubelet cnpg-control-plane probe-cnpg "$CONTROL_PLANE"

probe_deny "cnpg-metadata-egress" probe-cnpg 169.254.169.254 80

API_SVC_IP="$(service_target default kubernetes 443)"
probe_allow_tcp "cnpg-apiserver-service-443" probe-cnpg "$API_SVC_IP" 443

#──────────────────────────────────────── m2: pod hardening + quota checks ──────

echo ""
echo "=== m2 hardening checks (PSS · securityContext · SA token · quotas) ==="

BUILD_NS="${BUILD_NS:-bex-build}"

# PSS baseline must reject a privileged pod spec. The NamespaceReconciler stamps
# the enforce=baseline label on every workspace namespace it creates, so this
# also proves that labelling actually happened for a fresh workspace.
log "testing PSS baseline admission rejection..."
PSS_OUT=$(kubectl apply -n "$WS_A" -f - 2>&1 <<'HOSTILEEOF' || true
apiVersion: v1
kind: Pod
metadata:
  name: pss-hostile-test
spec:
  containers:
    - name: hostile
      image: busybox:1.37@sha256:9db7b59979c38555a39def84a31fb98b5296952f9e3afd4f6f11f05b07adfab0
      securityContext:
        privileged: true
HOSTILEEOF
)
if grep -qiE "violates PodSecurity|forbidden|admission" <<<"$PSS_OUT"; then
  ok "pss-baseline-rejects-privileged"
else
  fail_cell "pss-baseline-rejects-privileged (expected rejection, got: $PSS_OUT)"
fi
kubectl delete pod pss-hostile-test -n "$WS_A" --ignore-not-found &>/dev/null || true

# Inspect the reconciled App A pod for hardening fields.
check_tenant_pod() {
  local POD_NAME SA_TOKEN SECCOMP APE CAPS
  POD_NAME=$(kubectl get pods -n "$WS_A" -l "app.bex.co/app=$APP_A" \
    -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")
  if [ -z "$POD_NAME" ]; then
    later tenant-pod-hardening "App A has no pod" check_tenant_pod
    return 0
  fi

  # AutomountServiceAccountToken=false: the default SA token projected volume
  # must be absent from the pod spec.
  SA_TOKEN=$(kubectl get pod "$POD_NAME" -n "$WS_A" \
    -o jsonpath='{.spec.automountServiceAccountToken}' 2>/dev/null || echo "")
  if [ "$SA_TOKEN" = "false" ]; then
    ok "tenant-pod-no-sa-token"
  else
    fail_cell "tenant-pod-no-sa-token (automountServiceAccountToken=$SA_TOKEN, want false)"
  fi

  # RuntimeDefault seccomp.
  SECCOMP=$(kubectl get pod "$POD_NAME" -n "$WS_A" \
    -o jsonpath='{.spec.containers[0].securityContext.seccompProfile.type}' 2>/dev/null || echo "")
  if [ "$SECCOMP" = "RuntimeDefault" ]; then
    ok "tenant-pod-runtimedefault-seccomp"
  else
    fail_cell "tenant-pod-runtimedefault-seccomp (got: $SECCOMP)"
  fi

  # allowPrivilegeEscalation=false.
  APE=$(kubectl get pod "$POD_NAME" -n "$WS_A" \
    -o jsonpath='{.spec.containers[0].securityContext.allowPrivilegeEscalation}' 2>/dev/null || echo "")
  if [ "$APE" = "false" ]; then
    ok "tenant-pod-no-privilege-escalation"
  else
    fail_cell "tenant-pod-no-privilege-escalation (got: $APE)"
  fi

  # capabilities.drop includes ALL.
  CAPS=$(kubectl get pod "$POD_NAME" -n "$WS_A" \
    -o jsonpath='{.spec.containers[0].securityContext.capabilities.drop}' 2>/dev/null || echo "")
  if grep -q "ALL" <<<"$CAPS"; then
    ok "tenant-pod-drop-all-caps"
  else
    fail_cell "tenant-pod-drop-all-caps (got: $CAPS)"
  fi
}
check_tenant_pod

# Build Job resource limits (jobs run in the dedicated BEX_BUILD_NAMESPACE).
BUILD_JOB=$(kubectl get jobs -n "$BUILD_NS" -l "app.bex.co/component=build" \
  -o jsonpath='{.items[0].metadata.name}' 2>/dev/null || echo "")
if [ -n "$BUILD_JOB" ]; then
  CPU_LIMIT=$(kubectl get job "$BUILD_JOB" -n "$BUILD_NS" \
    -o jsonpath='{.spec.template.spec.containers[0].resources.limits.cpu}' 2>/dev/null || echo "")
  if [ -n "$CPU_LIMIT" ]; then
    ok "build-job-has-resource-limits"
  else
    fail_cell "build-job-has-resource-limits (no cpu limit on job $BUILD_JOB in $BUILD_NS)"
  fi
else
  log "SKIP build-job-resource-limits (no build Job in $BUILD_NS — run a build-from-git deploy to test)"
fi

# ResourceQuota must be present on the workspace's own namespace (ADR043 D3 —
# this is what enforces the per-workspace service/datastore caps at admission).
QUOTA=$(kubectl get resourcequota -n "$WS_A" -o name 2>/dev/null || echo "")
if [ -n "$QUOTA" ]; then
  ok "namespace-has-resourcequota"
else
  fail_cell "namespace-has-resourcequota (no ResourceQuota in $WS_A)"
fi

# LimitRange must be present.
LIMITRANGE=$(kubectl get limitrange -n "$WS_A" -o name 2>/dev/null || echo "")
if [ -n "$LIMITRANGE" ]; then
  ok "namespace-has-limitrange"
else
  fail_cell "namespace-has-limitrange (no LimitRange in $WS_A)"
fi

#───────────────────────────────────────────────────────── summary ───────────────

try_waiting

echo ""
echo "=== Results: $PASS passed, ${#FAILED_PROBES[@]} failed, ${#BROKEN_PROBES[@]} broken, ${#UNTESTED_PROBES[@]} not tested ==="

# list <title> [<cell>...]
list() {
  echo "$1"
  shift
  printf '  - %s\n' "$@"
}
[ "${#FAILED_PROBES[@]}" = 0 ] || list "FAILED probes:" "${FAILED_PROBES[@]}"
[ "${#BROKEN_PROBES[@]}" = 0 ] || list "BROKEN probes:" "${BROKEN_PROBES[@]}"
[ "${#UNTESTED_PROBES[@]}" = 0 ] || list "NOT TESTED probes:" "${UNTESTED_PROBES[@]}"
[ "${#FAILED_PROBES[@]}" = 0 ] || verify_end 1
[ "${#BROKEN_PROBES[@]}" = 0 ] || verify_end 2
[ "${#UNTESTED_PROBES[@]}" = 0 ] || verify_end 3

echo "All probes passed — ADR043 tenant isolation policy compliant."
