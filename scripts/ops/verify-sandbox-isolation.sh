#!/usr/bin/env bash
set -euo pipefail

# Adversarial verification for ADR042 / w3/m35. This intentionally uses the
# public sandbox API to create real OpenSandbox resources, then executes probes
# inside their gVisor workload containers with kubectl. It requires a
# production-equivalent containerd+Cilium+runsc cluster and four pre-existing
# identities:
#
#   BEX_WS_A_OWNER_TOKEN   ordinary member A in BEX_WORKSPACE_A
#   BEX_WS_A_MEMBER_TOKEN  different ordinary member B in BEX_WORKSPACE_A
#   BEX_WS_A_ADMIN_TOKEN   explicit admin in BEX_WORKSPACE_A
#   BEX_WS_B_OWNER_TOKEN   ordinary member in BEX_WORKSPACE_B
#
# Set BEX_VERIFY_AGENT_DRIVER=1 to add the agent leg: a chat-only agent session
# in workspace A (on a placeholder workspace model key) whose sandbox runs the
# real agent image, as a user's session does (w7/m393). That leg proves the
# image's headless ACP turn, raw WebSocket bridge, and port-8787 gateway-only
# identity policy, runs the muse profile (ADR108), and proves the image's
# driver refuses a standalone real-key launch: hosted agent sandboxes only ever
# hold the model-proxy placeholder (ADR062, ADR090).
#
# Set BEX_VERIFY_AGENT_RETENTION=1 as well to end that leg with the retention
# probe (ADR047 D12, w22/m413, scripts/ops/lib/verify-agent-retention.sh): Stop turn
# on the held turn keeps its disk, the next message's sandbox starts from the
# retained image and holds a file written before the Stop, and after Cancel no
# image of the session is left in the registry. It stores one image of the
# agent sandbox's disk in the registry for the minutes the probe takes.
#
# Where the sandbox-ports edge is deployed (w22/m937), the matrix proves its
# identity reaches a sandbox's user port and bex-api's :8095 resolve verb and
# nothing else of the platform or execd, and that no other identity, a label
# spoof included, reaches either. A same-workspace App and Traefik's identity,
# the internet's only way in, reach no sandbox port without the edge.
#
# Port 44772 (w22/m957): a sandbox Pod the BatchSandbox template marks
# bex.co/execd=none runs no execd, so nothing listens there until the user's
# server does, which then reaches the edge like any port; a Pod without the
# mark still runs execd, which no identity reaches but the Pod itself. The
# matrix checks whichever its sandboxes are, and a copy of one without the
# mark stands in for an older Pod at the edge.
#
# Render's sandbox groups (w22/m311) are probed over REST with the same principals:
# the first group made in workspace A is its default and a duplicate name is
# refused; the group list and its sandboxGroupId filter place each sandbox in its
# group; a group at concurrencyLimit 1 answers 429 on a second create while
# another group still admits one, and frees its slot once the first sandbox is
# terminated; a sandbox paused out of the group stops counting, so a create fills
# its slot and the resume of the paused one answers 429 and stays paused until
# the slot is free; and the workspace-B principal gets the same "sandbox group not
# found" for workspace A's group on retrieve, update, create and list as for an id that
# does not exist. It assumes the platform defaults (a ceiling of 10000 on a
# group's limit, 10 groups a workspace) and a Pro workspace A, whose groups read
# 5000 (w41/002). Groups have no delete route: the probe
# makes two in workspace A per run, plus the default group the first sandbox
# create makes in workspace B. verify-sandbox-isolation-live.sh deletes both
# disposable workspaces on exit and the store cascades their groups; against a
# long-lived workspace each run leaves two of the 10 groups Render allows.
#
# No credential is printed. Every API-created sandbox and Kubernetes fixture is
# removed by the EXIT trap, including on a failed assertion.

required_env=(
  BEX_API_URL
  BEX_WORKSPACE_A
  BEX_WORKSPACE_B
  BEX_WS_A_OWNER_TOKEN
  BEX_WS_A_MEMBER_TOKEN
  BEX_WS_A_ADMIN_TOKEN
  BEX_WS_B_OWNER_TOKEN
)
for name in "${required_env[@]}"; do
  [ -n "${!name:-}" ] || { echo "error: $name is required" >&2; exit 2; }
done
for command in curl go jq kubectl base64 python3; do
  command -v "$command" >/dev/null || { echo "error: missing required command: $command" >&2; exit 2; }
done
for workspace in "$BEX_WORKSPACE_A" "$BEX_WORKSPACE_B"; do
  [[ "$workspace" =~ ^[a-z0-9]([-a-z0-9]*[a-z0-9])?$ ]] \
    || { echo "error: unsafe workspace id: $workspace" >&2; exit 2; }
done
if [ "$BEX_WORKSPACE_A" = "$BEX_WORKSPACE_B" ]; then
  echo "error: BEX_WORKSPACE_A and BEX_WORKSPACE_B must differ" >&2
  exit 2
fi

api_url="${BEX_API_URL%/}"
namespace_a="${BEX_WORKSPACE_A}-sandbox"
namespace_b="${BEX_WORKSPACE_B}-sandbox"
run_id="m35-$(date -u +%Y%m%d%H%M%S)-$$"
started_at="$(date -u +%Y-%m-%dT%H:%M:%SZ)"
verify_agent_driver="${BEX_VERIFY_AGENT_DRIVER:-0}"
case "$verify_agent_driver" in
  0 | 1) ;;
  *) echo "error: BEX_VERIFY_AGENT_DRIVER must be 0 or 1" >&2; exit 2 ;;
esac
verify_agent_retention="${BEX_VERIFY_AGENT_RETENTION:-0}"
case "$verify_agent_retention" in
  0) ;;
  1) [ "$verify_agent_driver" = 1 ] || { echo "error: BEX_VERIFY_AGENT_RETENTION=1 needs BEX_VERIFY_AGENT_DRIVER=1 (it probes that leg's session)" >&2; exit 2; } ;;
  *) echo "error: BEX_VERIFY_AGENT_RETENTION must be 0 or 1" >&2; exit 2 ;;
esac
fixture_dir="$(mktemp -d)"
hosting_pod="${run_id}-hosting"
platform_pod="${run_id}-platform"
platform_allowed_pod="${run_id}-platform-allowed"
gateway_spoof_pod="${run_id}-gateway-spoof"
gateway_allowed_pod="${run_id}-gateway-allowed"
execd_spoof_pod="${run_id}-execd-spoof"
execd_allowed_pod="${run_id}-execd-allowed"
execd_old_pod="${run_id}-execd-old"
controller_probe_pod="${run_id}-controller"
ports_spoof_pod="${run_id}-ports-spoof"
ports_allowed_pod="${run_id}-ports-allowed"
ports_traefik_pod="${run_id}-ports-traefik"
peer_service="${run_id}-peer"
session_label="${run_id}-agent-session"
session_pod="${run_id}-session"
hold_selector="bex.co/verify-run=$run_id"

sandbox_a_id=""
sandbox_b_id=""
sandbox_c_id=""
sandbox_d_id=""
sandbox_e_id=""
agent_session_id=""
agent_key_set=false
agent_retention_next_cr=""
group_first_id=""
group_limit_id=""
group_default_id=""
group_x1_id=""
group_x2_id=""
group_x3_id=""
group_x4_id=""
group_y_id=""
group_leak_id=""
cr_a=""
cr_b=""
cr_c=""
cr_d=""
cr_agent=""
fixtures_started=false

server_as='system:serviceaccount:opensandbox-system:opensandbox-server'
controller_as='system:serviceaccount:opensandbox-system:opensandbox-controller-manager'
bex_api_as='system:serviceaccount:bex-system:bex-api'
gateway_as='system:serviceaccount:bex-system:bex-ssh-gateway'

write_auth_config() {
  local token="$1" output="$2"
  umask 077
  printf 'header = "Authorization: Bearer %s"\n' "$token" >"$output"
}
write_auth_config "$BEX_WS_A_OWNER_TOKEN" "$fixture_dir/owner-a.curl"
write_auth_config "$BEX_WS_A_MEMBER_TOKEN" "$fixture_dir/member-b.curl"
write_auth_config "$BEX_WS_A_ADMIN_TOKEN" "$fixture_dir/admin-a.curl"
write_auth_config "$BEX_WS_B_OWNER_TOKEN" "$fixture_dir/owner-c.curl"

api_call() {
  local auth_file="$1" method="$2" path="$3" output="$4"
  shift 4
  curl --config "$auth_file" --silent --show-error \
    --request "$method" --output "$output" --write-out '%{http_code}' \
    "$api_url$path" "$@"
}

cleanup() {
  set +e
  if [ "$fixtures_started" != true ]; then
    rm -rf "$fixture_dir"
    return
  fi
  [ -n "$sandbox_a_id" ] && api_call "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$sandbox_a_id/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/cleanup-a.json" >/dev/null
  [ -n "$sandbox_b_id" ] && api_call "$fixture_dir/member-b.curl" POST "/v1/sandboxes/$sandbox_b_id/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/cleanup-b.json" >/dev/null
  [ -n "$sandbox_c_id" ] && api_call "$fixture_dir/owner-c.curl" POST "/v1/sandboxes/$sandbox_c_id/terminate?ownerId=$BEX_WORKSPACE_B" "$fixture_dir/cleanup-c.json" >/dev/null
  [ -n "$sandbox_d_id" ] && api_call "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$sandbox_d_id/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/cleanup-d.json" >/dev/null
  [ -n "$sandbox_e_id" ] && api_call "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$sandbox_e_id/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/cleanup-e.json" >/dev/null
  [ -n "$agent_session_id" ] && api_call "$fixture_dir/owner-a.curl" POST "/v1/agent-sessions/$agent_session_id/cancel" "$fixture_dir/cleanup-agent.json" >/dev/null
  for group_sandbox in "$group_x1_id" "$group_x2_id" "$group_x3_id" "$group_x4_id" "$group_y_id"; do
    [ -n "$group_sandbox" ] && api_call "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$group_sandbox/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/cleanup-group-sandbox.json" >/dev/null
  done
  [ -n "$group_leak_id" ] && api_call "$fixture_dir/owner-c.curl" POST "/v1/sandboxes/$group_leak_id/terminate?ownerId=$BEX_WORKSPACE_B" "$fixture_dir/cleanup-group-leak.json" >/dev/null
  kubectl -n "$BEX_WORKSPACE_A" delete pod "$hosting_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n "$namespace_a" delete pod "$session_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n "$namespace_a" delete pod "$execd_old_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n bex-system delete pod "$platform_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n bex-system delete pod "$platform_allowed_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n bex-system delete pod "$gateway_spoof_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n bex-system delete pod "$gateway_allowed_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n opensandbox-system delete pod "$execd_spoof_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n opensandbox-system delete pod "$execd_allowed_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n opensandbox-system delete pod "$controller_probe_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n bex-system delete pod "$ports_spoof_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n bex-system delete pod "$ports_allowed_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n traefik delete pod "$ports_traefik_pod" --ignore-not-found --wait=false >/dev/null 2>&1
  kubectl -n "$namespace_a" delete service "$peer_service" --ignore-not-found >/dev/null 2>&1
  kubectl -n "$namespace_a" delete ciliumnetworkpolicy -l "bex.co/agent-session=$session_label" --ignore-not-found >/dev/null 2>&1
  kubectl -n "$namespace_a" delete ciliumnetworkpolicy -l "$hold_selector" --ignore-not-found >/dev/null 2>&1
  [ "$agent_key_set" = true ] && api_call "$fixture_dir/admin-a.curl" PATCH "/v1/agent-environment?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/cleanup-agent-key.json" \
    --header 'Content-Type: application/json' --data '{"clearModelApiKey":true}' >/dev/null
  [ -n "$cr_a" ] && kubectl -n "$namespace_a" delete batchsandbox "$cr_a" --ignore-not-found --wait=false >/dev/null 2>&1
  [ -n "$cr_b" ] && kubectl -n "$namespace_a" delete batchsandbox "$cr_b" --ignore-not-found --wait=false >/dev/null 2>&1
  [ -n "$cr_c" ] && kubectl -n "$namespace_b" delete batchsandbox "$cr_c" --ignore-not-found --wait=false >/dev/null 2>&1
  [ -n "$cr_d" ] && kubectl -n "$namespace_a" delete batchsandbox "$cr_d" --ignore-not-found --wait=false >/dev/null 2>&1
  [ -n "$sandbox_d_id" ] && kubectl -n "$namespace_a" delete ciliumnetworkpolicy -l "bex.co/sandbox-id=$sandbox_d_id" --ignore-not-found >/dev/null 2>&1
  [ -n "$cr_agent" ] && kubectl -n "$namespace_a" delete batchsandbox "$cr_agent" --ignore-not-found --wait=false >/dev/null 2>&1
  [ -n "$agent_retention_next_cr" ] && kubectl -n "$namespace_a" delete batchsandbox "$agent_retention_next_cr" --ignore-not-found --wait=false >/dev/null 2>&1
  agent_retention_stop_forward
  rm -rf "$fixture_dir"
}
trap cleanup EXIT

fail() {
  echo "FAIL: $*" >&2
  exit 1
}
pass() { echo "PASS: $*"; }
# shellcheck source=lib/verify-agent-retention.sh
. "$(dirname "$0")/lib/verify-agent-retention.sh"

preflight_cluster() {
  local resource namespace deployment image role_json sample_sandbox_node sample_cilium_pod

  echo "==> preflight hardened cluster before creating any fixture"
  [ "$(kubectl get runtimeclass gvisor -o jsonpath='{.handler}')" = runsc ] \
    || fail "RuntimeClass gvisor is absent or does not use runsc"
  [ "$(kubectl get runtimeclass gvisor-docker -o jsonpath='{.handler}')" = runsc-docker ] \
    || fail "RuntimeClass gvisor-docker is absent or does not use runsc-docker"
  [ "$(kubectl -n kube-system get configmap cilium-config -o json | jq -r '.data["enable-l7-proxy"]')" = true ] \
    || fail "Cilium L7 proxy enforcement is not enabled"
  sample_sandbox_node="$(kubectl get nodes -l bex.co/pool=sandbox -o json | jq -er '
    first(.items[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True")) | .metadata.name)')" \
    || fail "no Ready sandbox node is available"
  sample_cilium_pod="$(kubectl -n kube-system get pods -l k8s-app=cilium \
    --field-selector "spec.nodeName=$sample_sandbox_node" -o json | jq -er '
      first(.items[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True")) | .metadata.name)')" \
    || fail "no Ready Cilium agent is running on sandbox node $sample_sandbox_node"
  kubectl -n kube-system exec "$sample_cilium_pod" -c cilium-agent -- \
    hubble status --server unix:///var/run/cilium/hubble.sock >/dev/null \
    || fail "the sandbox node's Cilium agent cannot read its local Hubble socket"

  for resource in \
    ciliumclusterwidenetworkpolicy/sandbox-egress-default-deny \
    ciliumclusterwidenetworkpolicy/sandbox-egress-legacy-allowlist \
    ciliumclusterwidenetworkpolicy/sandbox-egress-allow-all \
    ciliumclusterwidenetworkpolicy/sandbox-agent-driver-ingress \
    ciliumclusterwidenetworkpolicy/opensandbox-server-ingress \
    ciliumclusterwidenetworkpolicy/sandbox-exec-gateway-ingress \
    ciliumclusterwidenetworkpolicy/agent-credential-gateway-ingress \
    ciliumclusterwidenetworkpolicy/opensandbox-server-egress \
    ciliumclusterwidenetworkpolicy/opensandbox-controller-egress \
    validatingadmissionpolicy/bex-sandbox-pods \
    validatingadmissionpolicybinding/bex-sandbox-pods \
    validatingadmissionpolicy/bex-api-tenant-namespaces \
    validatingadmissionpolicybinding/bex-api-tenant-namespaces \
    validatingadmissionpolicy/bex-api-tenant-namespace-objects \
    validatingadmissionpolicybinding/bex-api-tenant-namespace-objects \
    validatingadmissionpolicy/bex-api-session-egress \
    validatingadmissionpolicybinding/bex-api-session-egress \
    validatingadmissionpolicy/bex-api-sandbox-egress \
    validatingadmissionpolicybinding/bex-api-sandbox-egress; do
    kubectl get "$resource" >/dev/null 2>&1 \
      || fail "required hardening resource $resource is not deployed"
  done

  kubectl get validatingadmissionpolicy bex-sandbox-pods -o json | jq -e '
    .spec.failurePolicy == "Fail" and
    .spec.matchConstraints.namespaceSelector.matchLabels["app.bex.co/regime"] == "sandbox"' >/dev/null \
    || fail "sandbox Pod admission is not fail-closed on the native sandbox namespace selector"
  kubectl get validatingadmissionpolicybinding bex-sandbox-pods -o json | jq -e '
    (.spec.validationActions | sort) == ["Audit", "Deny"]' >/dev/null \
    || fail "sandbox Pod admission binding does not deny and audit violations"

  for namespace in "$namespace_a" "$namespace_b"; do
    kubectl get namespace "$namespace" -o json | jq -e --arg workspace "${namespace%-sandbox}" '
      .metadata.labels["app.kubernetes.io/managed-by"] == "bex-controlplane" and
      .metadata.labels["app.kubernetes.io/part-of"] == "bex" and
      .metadata.labels["app.bex.co/workspace"] == $workspace and
      .metadata.labels["app.bex.co/regime"] == "sandbox" and
      .metadata.labels["pod-security.kubernetes.io/enforce"] == "privileged" and
      .metadata.labels["pod-security.kubernetes.io/enforce-version"] == "latest" and
      .metadata.labels["pod-security.kubernetes.io/warn"] == "restricted" and
      .metadata.labels["pod-security.kubernetes.io/warn-version"] == "latest" and
      .metadata.labels["pod-security.kubernetes.io/audit"] == "restricted" and
      .metadata.labels["pod-security.kubernetes.io/audit-version"] == "latest"' >/dev/null \
      || fail "$namespace is not a canonical managed sandbox namespace"
    kubectl -n "$namespace" get networkpolicy default-deny >/dev/null 2>&1 \
      || fail "$namespace has no default-deny NetworkPolicy"
    for resource in allow-same-namespace allow-dns-egress; do
      if kubectl -n "$namespace" get networkpolicy "$resource" >/dev/null 2>&1; then
        fail "$namespace still has legacy broad policy $resource"
      fi
    done
    for resource in bex-tenant-sandbox-server bex-tenant-sandbox-controller bex-tenant-ssh-gateway bex-tenant-sandbox-api; do
      kubectl -n "$namespace" get rolebinding "$resource" >/dev/null 2>&1 \
        || fail "$namespace is missing RoleBinding $resource"
    done
    if kubectl -n "$namespace" get rolebinding bex-tenant-operator >/dev/null 2>&1; then
      fail "$namespace still binds the Secret-bearing tenant operator role"
    fi
  done

  role_json="$(kubectl get clusterrole opensandbox-server -o json)" \
    || fail "OpenSandbox server informer ClusterRole is absent"
  jq -e '
    ([.rules[]?.verbs[]?] | any(. == "create" or . == "update" or . == "patch" or . == "delete")) | not' \
    <<<"$role_json" >/dev/null \
    || fail "OpenSandbox server still has cluster-wide mutation verbs"
  jq -e '([.rules[]?.resources[]?] | any(. == "secrets")) | not' <<<"$role_json" >/dev/null \
    || fail "OpenSandbox server informer role can read Secrets"

  [ "$(kubectl auth can-i create pods -n "$namespace_a" --as "$server_as")" = yes ] \
    || fail "OpenSandbox server lacks its sandbox-namespace mutation grant"
  [ "$(kubectl auth can-i create pods -n opensandbox-system --as "$server_as")" = no ] \
    || fail "OpenSandbox server can create Pods in opensandbox-system"
  [ "$(kubectl auth can-i create pods -n "$namespace_a" --as "$controller_as")" = yes ] \
    || fail "OpenSandbox controller lacks its sandbox-namespace mutation grant"
  [ "$(kubectl auth can-i create pods -n opensandbox-system --as "$controller_as")" = no ] \
    || fail "OpenSandbox controller can create Pods in opensandbox-system"
  [ "$(kubectl auth can-i create pods --subresource=exec -n "$namespace_a" --as "$gateway_as")" = yes ] \
    || fail "isolated SSH gateway lacks its sandbox-namespace pods/exec grant"
  [ "$(kubectl auth can-i create pods --subresource=exec -n opensandbox-system --as "$gateway_as")" = no ] \
    || fail "isolated SSH gateway has pods/exec authority in opensandbox-system"
  # A WebSocket exec is a GET (w22/036): the gateway needs get beside create,
  # and get alone is exec authority anywhere else.
  [ "$(kubectl auth can-i get pods --subresource=exec -n "$namespace_a" --as "$gateway_as")" = yes ] \
    || fail "isolated SSH gateway lacks get on pods/exec, so its WebSocket execs fall back to SPDY"
  [ "$(kubectl auth can-i get pods --subresource=exec -n opensandbox-system --as "$gateway_as")" = no ] \
    || fail "isolated SSH gateway has WebSocket pods/exec authority in opensandbox-system"
  # bex-api reads a create's pod while it waits (w10/m497): pods get/list in
  # the sandbox namespace, and still no Secret or exec there.
  [ "$(kubectl auth can-i list pods -n "$namespace_a" --as "$bex_api_as")" = yes ] \
    || fail "bex-api lacks its sandbox-namespace pod read (bex-tenant-sandbox-api)"
  [ "$(kubectl auth can-i get secrets -n "$namespace_a" --as "$bex_api_as")" = no ] \
    || fail "bex-api can read Secrets in a sandbox namespace"
  [ "$(kubectl auth can-i create pods --subresource=exec -n "$namespace_a" --as "$bex_api_as")" = no ] \
    || fail "bex-api has pods/exec authority in a sandbox namespace"
  [ "$(kubectl auth can-i get pods --subresource=exec -n "$namespace_a" --as "$bex_api_as")" = no ] \
    || fail "bex-api has WebSocket pods/exec authority in a sandbox namespace"
  [ "$(kubectl auth can-i create ciliumnetworkpolicies.cilium.io -n "$namespace_a" --as "$bex_api_as")" = yes ] \
    || fail "bex-api lacks the admission-confined per-session Cilium policy grant"

  for deployment in opensandbox-server opensandbox-controller-manager; do
    kubectl -n opensandbox-system get deployment "$deployment" -o json | jq -e '
      (.spec.replicas // 1) > 0 and
      (.status.observedGeneration // 0) >= .metadata.generation and
      (.status.availableReplicas // 0) >= (.spec.replicas // 1)' >/dev/null \
      || fail "opensandbox-system/$deployment is not fully available"
    while IFS= read -r image; do
      [[ "$image" =~ @sha256:[0-9a-f]{64}$ ]] \
        || fail "opensandbox-system/$deployment uses mutable image $image"
    done < <(kubectl -n opensandbox-system get deployment "$deployment" -o json | jq -er \
      '.spec.template.spec.initContainers[]?.image, .spec.template.spec.containers[]?.image')
  done

  for resource in bex-platform-prod opensandbox-controller opensandbox-server; do
    kubectl -n argocd get application "$resource" -o json | jq -e '
      .status.sync.status == "Synced" and .status.health.status == "Healthy"' >/dev/null \
      || fail "Argo application $resource is not Synced and Healthy"
  done
  pass "hardening, immutable workloads, admission, Cilium, and GitOps ownership are live"
}

expect_status() {
  local want="$1" auth_file="$2" method="$3" path="$4" output="$5"
  shift 5
  local got
  got="$(api_call "$auth_file" "$method" "$path" "$output" "$@")"
  [ "$got" = "$want" ] || fail "$method $path returned $got, want $want"
}

# create_sandbox <auth> <workspace> <output> <networkPolicy JSON> [extra JSON
# fields]: Render's three postures (w32/m283) — allow-all (the default),
# deny-all, allow-list — plus optional create fields such as env (w32/m297).
create_sandbox() {
  local auth_file="$1" workspace="$2" output="$3" policy="$4" extra="${5:-}"
  expect_status 201 "$auth_file" POST "/v1/sandboxes" "$output" \
    --header 'Content-Type: application/json' \
    --data "{\"ownerId\":\"$workspace\",\"plan\":\"starter\",\"networkPolicy\":$policy${extra:+,$extra}}"
  jq -er '.id' "$output"
}

# sandbox_exec <auth> <workspace> <sandbox id> <command> <output>: run one
# command through bex's public exec path, as the Render CLI and SDK do (mint a
# run connect token, then redeem it for the SSE stream), and write the
# command's stdout to <output>.
sandbox_exec() {
  local auth_file="$1" workspace="$2" id="$3" command="$4" output="$5" body token_file
  body="$(jq -cn --arg c "$command" '{command: $c}')"
  expect_status 201 "$auth_file" POST "/v1/sandboxes/$id/runs/stream/token?ownerId=$workspace" "$output.mint" \
    --header 'Content-Type: application/json' --data "$body"
  token_file="$output.token.curl"
  write_auth_config "$(jq -er '.token' "$output.mint")" "$token_file"
  curl --config "$token_file" --silent --show-error --fail-with-body --max-time 120 \
    --request POST --header 'Accept: text/event-stream' --header 'Content-Type: application/json' \
    --data "$body" --output "$output.sse" "$(jq -er '.uri' "$output.mint")" \
    || fail "exec in $id failed: $(head -c 300 "$output.sse" 2>/dev/null)"
  # Only `event: output` frames carry {stream, data}; anything not stderr is
  # stdout, as bex's own reader treats it.
  awk '/^event: /{ev=substr($0, 8)} /^data: /{if (ev == "output") print substr($0, 7)}' "$output.sse" \
    | jq -rj 'select(.stream != "stderr") | .data' >"$output" \
    || fail "exec in $id returned an unreadable output frame"
}

# expect_code <what> <file> <code>: the error envelope in <file> carries the
# machine code <code>, one of Render's errorCode vocabulary.
expect_code() {
  local what="$1" file="$2" want="$3" got
  got="$(jq -r '.code // empty' "$file")"
  [ "$got" = "$want" ] || fail "$what answered code '$got', want $want: $(head -c 300 "$file")"
}

# expect_message <what> <file> <regex>: the error envelope's message matches
# <regex>. A refusal whose code is bex's own is told apart by its message: REST
# carries only Render's codes, as Render's error body does (w8/411).
expect_message() {
  local what="$1" file="$2" want="$3"
  jq -e --arg re "$want" '.message | test($re)' "$file" >/dev/null \
    || fail "$what answered $(head -c 300 "$file"), want a message matching '$want'"
}

# create_group <name> <output>: POST /v1/sandbox-groups as workspace A's member,
# 201 required, and print the new group's id (w22/m311).
create_group() {
  local name="$1" output="$2" status
  status="$(api_call "$fixture_dir/owner-a.curl" POST "/v1/sandbox-groups" "$output" \
    --header 'Content-Type: application/json' \
    --data "$(jq -cn --arg owner "$BEX_WORKSPACE_A" --arg name "$name" '{ownerId: $owner, name: $name}')")"
  [ "$status" = 201 ] \
    || fail "POST /v1/sandbox-groups ($name) returned $status, want 201 (the probe needs room for two groups: run it against a disposable workspace): $(head -c 300 "$output")"
  jq -er '.id' "$output"
}

# create_sandbox_when_room <auth> <workspace> <output> <networkPolicy JSON> [extra
# JSON fields]: create_sandbox, but a 429 is retried for up to a minute, because
# a sandbox that was just terminated can still be listed for a moment and hold
# its group's slot.
create_sandbox_when_room() {
  local auth_file="$1" workspace="$2" output="$3" policy="$4" extra="${5:-}" status attempt
  for attempt in $(seq 1 12); do
    status="$(api_call "$auth_file" POST "/v1/sandboxes" "$output" \
      --header 'Content-Type: application/json' \
      --data "{\"ownerId\":\"$workspace\",\"plan\":\"starter\",\"networkPolicy\":$policy${extra:+,$extra}}")"
    case "$status" in
      201)
        jq -er '.id' "$output"
        return
        ;;
      429) sleep 5 ;;
      *) fail "POST /v1/sandboxes returned $status on attempt $attempt, want 201 or 429: $(head -c 300 "$output")" ;;
    esac
  done
  fail "POST /v1/sandboxes still answered 429 a minute after the sandbox holding the slot was terminated: $(head -c 300 "$output")"
}

preflight_cluster
if [ "${BEX_PREFLIGHT_ONLY:-0}" = 1 ]; then
  pass "preflight-only mode made no fixture or API mutation"
  exit 0
fi
fixtures_started=true

# Render's sandbox groups (w22/m311). This runs before any sandbox exists, so the
# group it creates is workspace A's first and therefore its default (the
# disposable workspace has none); sandboxes A, B, D and E below name no group
# and land in it.
echo "==> sandbox groups: create, duplicate name, list, workspace default"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandbox-groups?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/groups-before.json"
groups_before="$(jq -er 'length' "$fixture_dir/groups-before.json")"
group_first_name="m311-first-$run_id"
group_limit_name="m311-limit-$run_id"
group_first_id="$(create_group "$group_first_name" "$fixture_dir/group-first.json")"
want_default=false
[ "$groups_before" = 0 ] && want_default=true
jq -e --arg owner "$BEX_WORKSPACE_A" --arg name "$group_first_name" --argjson isdefault "$want_default" '
  (.id | test("^sbg-[0-9a-v]{20}$")) and .ownerId == $owner and .name == $name
  and (.region | IN("oregon", "ohio", "virginia", "frankfurt", "singapore")) and .concurrencyLimit == 5000
  and .isDefault == $isdefault and .environmentId == null
  and (.createdAt | type == "string") and (.updatedAt | type == "string")' "$fixture_dir/group-first.json" >/dev/null \
  || fail "the first group is not Render's (a Render region, Pro's limit 5000, default=$want_default, no environment): $(head -c 400 "$fixture_dir/group-first.json")"
# The platform's region, not Render's fixed oregon (w32/016): every group and
# sandbox reads it, so sandbox A must read the same one below.
group_region="$(jq -er '.region' "$fixture_dir/group-first.json")"
expect_status 409 "$fixture_dir/owner-a.curl" POST "/v1/sandbox-groups" "$fixture_dir/group-duplicate.json" \
  --header 'Content-Type: application/json' \
  --data "$(jq -cn --arg owner "$BEX_WORKSPACE_A" --arg name "$group_first_name" '{ownerId: $owner, name: $name}')"
expect_message "a duplicate group name" "$fixture_dir/group-duplicate.json" 'already exists in this workspace'
group_limit_id="$(create_group "$group_limit_name" "$fixture_dir/group-limit.json")"
jq -e '.isDefault == false and .concurrencyLimit == 5000' "$fixture_dir/group-limit.json" >/dev/null \
  || fail "the second group is not a plain non-default group: $(head -c 400 "$fixture_dir/group-limit.json")"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandbox-groups?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/groups-list.json"
# A REST cursor is opaque, as Render's are (w6/m1165): each row carries its own.
jq -e --arg first "$group_first_id" --arg limit "$group_limit_id" '
  .[0].sandboxGroup.id == $limit
  and ([.[].sandboxGroup.id] | index($first)) != null
  and all(.[]; .cursor | type == "string" and length > 0)
  and ([.[].cursor] | unique | length) == length
  and ([.[].sandboxGroup | select(.isDefault)] | length) == 1' "$fixture_dir/groups-list.json" >/dev/null \
  || fail "the group list is not newest first with both groups, a cursor each and exactly one default: $(head -c 600 "$fixture_dir/groups-list.json")"
group_default_id="$(jq -er '[.[].sandboxGroup | select(.isDefault)][0].id' "$fixture_dir/groups-list.json")"
[ "$want_default" != true ] || [ "$group_default_id" = "$group_first_id" ] \
  || fail "workspace A's first group is not its default group"
expect_status 200 "$fixture_dir/member-b.curl" GET "/v1/sandbox-groups/$group_first_id" "$fixture_dir/group-get-member.json"
jq -e --arg id "$group_first_id" '.id == $id' "$fixture_dir/group-get-member.json" >/dev/null \
  || fail "a member of the workspace read another group by the first group's id"
pass "sandbox groups are created in Render's shape, the first is the workspace's default, and a duplicate name is refused"

echo "==> create three sandboxes in workspace A and one in workspace B"
# An allow-list needs rules; the refusal is named and precedes any runtime call.
invalid_policy_status="$(api_call "$fixture_dir/owner-a.curl" POST "/v1/sandboxes" "$fixture_dir/invalid-policy.json" \
  --header 'Content-Type: application/json' \
  --data "{\"ownerId\":\"$BEX_WORKSPACE_A\",\"networkPolicy\":{\"type\":\"allow-list\"}}")"
if [ "$invalid_policy_status" != 400 ]; then
  if [[ "$invalid_policy_status" =~ ^2 ]] && jq -e '.id' "$fixture_dir/invalid-policy.json" >/dev/null 2>&1; then
    sandbox_d_id="$(jq -er '.id' "$fixture_dir/invalid-policy.json")"
  fi
  fail "allow-list without rules returned $invalid_policy_status, want 400"
fi
expect_message "allow-list without rules" "$fixture_dir/invalid-policy.json" 'needs at least one rule'
# A is the attacker: allow-all is the most permissive tenant posture, so every
# floor probe below runs against it. B and C are deny-all; D is an allow-list.
# Render's create-time env (w32/m297): sandbox A carries one variable whose
# value is a per-run nonce, so a read that leaks it is unambiguous. Render
# reserves no name (w22/m1088), so it also carries names OpenSandbox's server
# and start once dropped, hid or ran: with OpenSandbox's bootstrap.sh this
# BOOTSTRAP_CMD would replace the entrypoint and the Pod would never be Ready.
env_probe_value="m297-$run_id"
env_probe_env="$(jq -cn --arg v "$env_probe_value" \
  '{MATRIX_ENV_PROBE: $v, EXECD: "/bin/false", EXECD_ENVS: "/tmp/m1088-probe", BOOTSTRAP_CMD: "exit 1", OPENSANDBOX_EGRESS_FOO: $v}')"
env_probe_names="$(jq -r 'keys_unsorted | join(" ")' <<<"$env_probe_env")"
env_probe_want="$(jq -r '.[]' <<<"$env_probe_env")"
sandbox_a_id="$(create_sandbox "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$fixture_dir/sandbox-a.json" '{"type":"allow-all"}' "\"env\":$env_probe_env")"
sandbox_b_id="$(create_sandbox "$fixture_dir/member-b.curl" "$BEX_WORKSPACE_A" "$fixture_dir/sandbox-b.json" '{"type":"deny-all"}')"
sandbox_c_id="$(create_sandbox "$fixture_dir/owner-c.curl" "$BEX_WORKSPACE_B" "$fixture_dir/sandbox-c.json" '{"type":"deny-all"}')"
sandbox_d_id="$(create_sandbox "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$fixture_dir/sandbox-d.json" '{"type":"allow-list","rules":[{"domain":"api.github.com","protocol":"https"}]}')"
# E (w32/m299) idles from here, so it is suspended by the end of the run,
# when a mint against it must still answer at once.
sandbox_e_id="$(create_sandbox "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$fixture_dir/sandbox-e.json" '{"type":"deny-all"}' '"idleTimeoutSeconds":300')"
if [ "$verify_agent_driver" = 1 ]; then
  # The agent image's driver starts only with a session's env (model-proxy
  # URL, session id, placeholder key), which a public sandbox create cannot
  # give it (every BEX_* name is refused), so the leg starts a chat-only
  # session the way production does, on a per-run placeholder model key (the
  # create needs one; the leg needs no model answer).
  expect_status 200 "$fixture_dir/admin-a.curl" PATCH "/v1/agent-environment?ownerId=$BEX_WORKSPACE_A" \
    "$fixture_dir/agent-environment.json" --header 'Content-Type: application/json' \
    --data "{\"modelApiKey\":\"isolation-matrix-placeholder-$run_id\"}"
  agent_key_set=true
  expect_status 201 "$fixture_dir/owner-a.curl" POST "/v1/agent-sessions?ownerId=$BEX_WORKSPACE_A" \
    "$fixture_dir/agent-session.json" --header 'Content-Type: application/json' \
    --data '{"title":"isolation matrix agent leg","agentConfig":{"agent":"claude","task":"Reply with the word ok."}}'
  agent_session_id="$(jq -er '.id' "$fixture_dir/agent-session.json")"
  # Hold that turn in flight: drop the session's egress to bex-system, where
  # the gateway's model proxy listens, so the model request hangs instead of
  # failing on the placeholder key. The session then stays running (a failed
  # session's sandbox is reclaimed at once, w5/m80) and no request leaves the
  # cluster. The dispatch runs after create answers, and its pod has to start
  # and launch the adapter before its first model call, so the hold lands
  # first; if it ever loses that race, the leg fails at its pod lookups.
  jq -n --arg name "$run_id-hold-agent-turn" --arg namespace "$namespace_a" --arg run "$run_id" \
    --arg session "$agent_session_id" '{
      apiVersion: "cilium.io/v2", kind: "CiliumNetworkPolicy",
      metadata: {name: $name, namespace: $namespace, labels: {"bex.co/verify-run": $run}},
      spec: {endpointSelector: {matchLabels: {"bex.co/agent-session": $session}},
        egressDeny: [{toEndpoints: [{matchLabels: {"k8s:io.kubernetes.pod.namespace": "bex-system"}}]}]}}' \
    | kubectl apply -f - >/dev/null || fail "could not hold the agent session's turn"
fi
[ "$(jq -r '.region' "$fixture_dir/sandbox-a.json")" = "$group_region" ] \
  || fail "sandbox A reads a region other than its group's ($group_region): $(head -c 300 "$fixture_dir/sandbox-a.json")"
owner_a="$(jq -er '.owner' "$fixture_dir/sandbox-a.json")"
owner_b="$(jq -er '.owner' "$fixture_dir/sandbox-b.json")"
for expectation in sandbox-a.json:allow-all sandbox-b.json:deny-all sandbox-c.json:deny-all sandbox-d.json:allow-list; do
  file="${expectation%%:*}" want="${expectation#*:}"
  [ "$(jq -r '.networkPolicy.type + ":" + .networkPolicy.default' "$fixture_dir/$file")" = "$want:$want" ] \
    || fail "$file did not return the requested $want policy"
done
jq -e '.networkPolicy.rules == [{"domain":"api.github.com","protocol":"https"}]' "$fixture_dir/sandbox-d.json" >/dev/null \
  || fail "the allow-list sandbox did not echo its rules"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$sandbox_d_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/get-allow-list.json"
jq -e '.networkPolicy.rules == [{"domain":"api.github.com","protocol":"https"}]' "$fixture_dir/get-allow-list.json" >/dev/null \
  || fail "a read of the allow-list sandbox lost its rules"
pass "public create returns each Render network policy durably for distinct principals"

echo "==> verify owner/member/admin and cross-workspace behavior"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$sandbox_a_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/get-own.json"
expect_status 404 "$fixture_dir/member-b.curl" GET "/v1/sandboxes/$sandbox_a_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/get-cross-owner.json"
# A sandbox read answers Render's bare `not found`; writes keep `sandbox not
# found` (w6/411, lego/backend/internal/api/render_not_found.go).
expect_message "cross-owner lookup" "$fixture_dir/get-cross-owner.json" '^not found$'
expect_status 404 "$fixture_dir/member-b.curl" POST "/v1/sandboxes/$sandbox_a_id/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/stop-cross-owner.json"
expect_status 200 "$fixture_dir/admin-a.curl" GET "/v1/sandboxes/$sandbox_a_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/get-admin.json"
expect_status 404 "$fixture_dir/owner-c.curl" GET "/v1/sandboxes/$sandbox_a_id?ownerId=$BEX_WORKSPACE_B" "$fixture_dir/get-cross-workspace.json"
expect_status 200 "$fixture_dir/member-b.curl" GET "/v1/sandboxes?ownerId=$BEX_WORKSPACE_A&limit=100" "$fixture_dir/list-member.json"
jq -e --arg own "$sandbox_b_id" --arg foreign "$sandbox_a_id" \
  '([.[].sandbox.id] | index($own)) != null and ([.[].sandbox.id] | index($foreign)) == null' \
  "$fixture_dir/list-member.json" >/dev/null || fail "ordinary member list crossed the owner boundary"
expect_status 200 "$fixture_dir/admin-a.curl" GET "/v1/sandboxes?ownerId=$BEX_WORKSPACE_A&limit=100" "$fixture_dir/list-admin.json"
jq -e --arg a "$sandbox_a_id" --arg b "$sandbox_b_id" \
  '([.[].sandbox.id] | index($a)) != null and ([.[].sandbox.id] | index($b)) != null' \
  "$fixture_dir/list-admin.json" >/dev/null || fail "workspace admin could not list both owned sandboxes"
for file in sandbox-a.json get-own.json list-admin.json; do
  ! grep -q "$env_probe_value" "$fixture_dir/$file" || fail "$file returns the sandbox's env value"
done
pass "create-time env is accepted, the platform's names included, and no read returns a value"
pass "owner isolation fails closed and can_manage is the sole override"

batchsandbox_by_label() {
  kubectl -n "$1" get batchsandboxes -l "$2" -o json 2>/dev/null | jq -r '.items[0].metadata.name // empty' || true
}

find_batchsandbox() {
  local namespace="$1" id="$2" owner="$3" template="$4" by_label
  if kubectl -n "$namespace" get batchsandbox "$id" >/dev/null 2>&1; then
    printf '%s\n' "$id"
    return
  fi
  # The public `sbx-` id rides the bex.co/sandbox-id label (ADR042 D4).
  by_label="$(batchsandbox_by_label "$namespace" "bex.co/sandbox-id=$id")"
  if [ -n "$by_label" ]; then
    printf '%s\n' "$by_label"
    return
  fi
  kubectl -n "$namespace" get batchsandboxes -o json | jq -er \
    --arg owner "$owner" --arg template "$template" --arg since "$started_at" '
      [.items[] |
       select(.metadata.labels["bex.co/owner"] == $owner and
              .metadata.labels["bex.co/template"] == $template and
              .metadata.creationTimestamp >= $since)] |
      sort_by(.metadata.creationTimestamp) | last | .metadata.name'
}

cr_a="$(find_batchsandbox "$namespace_a" "$sandbox_a_id" "$owner_a" base)"
cr_b="$(find_batchsandbox "$namespace_a" "$sandbox_b_id" "$owner_b" base)"
owner_c="$(jq -er '.owner' "$fixture_dir/sandbox-c.json")"
cr_c="$(find_batchsandbox "$namespace_b" "$sandbox_c_id" "$owner_c" base)"
cr_d="$(find_batchsandbox "$namespace_a" "$sandbox_d_id" "$owner_a" base)"
# The two workspace-A identities must own their sandboxes apart, or every
# owner-isolation probe above proves nothing. Compare the owner label bex-api
# stamps, the subject its owner checks key on: since w9/m1015 the read's owner
# names the person who minted the key, and these keys name none, so both
# sandboxes read an empty owner.
owner_label_a="$(kubectl -n "$namespace_a" get batchsandbox "$cr_a" -o jsonpath='{.metadata.labels.bex\.co/owner}')"
owner_label_b="$(kubectl -n "$namespace_a" get batchsandbox "$cr_b" -o jsonpath='{.metadata.labels.bex\.co/owner}')"
[ -n "$owner_label_a" ] && [ "$owner_label_a" != "$owner_label_b" ] \
  || fail "the two workspace-A identities resolved to the same sandbox owner"

# find_session_batchsandbox <namespace> <session id>: the BatchSandbox bex-api
# created for an agent session, which carries the session's label. The
# dispatch runs after create answers, so wait for it.
find_session_batchsandbox() {
  local namespace="$1" session="$2" deadline=$((SECONDS + 300)) cr
  while ((SECONDS < deadline)); do
    cr="$(batchsandbox_by_label "$namespace" "bex.co/agent-session=$session")"
    [ -n "$cr" ] && { printf '%s\n' "$cr"; return; }
    sleep 5
  done
  return 1
}

if [ "$verify_agent_driver" = 1 ] && ! cr_agent="$(find_session_batchsandbox "$namespace_a" "$agent_session_id")"; then
  api_call "$fixture_dir/owner-a.curl" GET "/v1/agent-sessions/$agent_session_id" "$fixture_dir/agent-session-read.json" >/dev/null || true
  fail "agent session $agent_session_id has no sandbox after 5 minutes: $(jq -c '{phase, state, status, failureReason, failureReasonCode}' "$fixture_dir/agent-session-read.json" 2>/dev/null)"
fi

# owned_pods <namespace> <cr>: the BatchSandbox's pods, as a JSON array.
owned_pods() {
  kubectl -n "$1" get pods -o json | jq -c --arg cr "$2" '
    [.items[] | select(any(.metadata.ownerReferences[]?; .kind == "BatchSandbox" and .name == $cr))]'
}

find_ready_pod() {
  local namespace="$1" cr="$2" deadline=$((SECONDS + 300)) pod=""
  while ((SECONDS < deadline)); do
    pod="$(owned_pods "$namespace" "$cr" | jq -r '
      [.[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True"))] |
      sort_by(.metadata.creationTimestamp) | last | .metadata.name // empty')"
    [ -n "$pod" ] && { printf '%s\n' "$pod"; return; }
    sleep 5
  done
  return 1
}

# explain_unready <namespace> <cr>: say why a sandbox's pod is not Ready — the
# BatchSandbox's conditions, each owned pod's phase, conditions and container
# wait/exit reasons, and the events naming any of them. Status and events
# only: no spec, so no env value reaches the log.
explain_unready() {
  local namespace="$1" cr="$2" pods
  echo "--- why $cr is not Ready" >&2
  kubectl -n "$namespace" get batchsandbox "$cr" -o json 2>/dev/null \
    | jq -c '.status | {conditions, replicas, ready}' >&2 || true
  pods="$(owned_pods "$namespace" "$cr" 2>/dev/null)"
  printf '%s' "${pods:-[]}" | jq -c '.[] | {pod: .metadata.name, phase: .status.phase,
    conditions: [.status.conditions[]? | select(.status != "True") | {type, reason, message}],
    containers: [(.status.initContainerStatuses // [])[], (.status.containerStatuses // [])[] |
      {name, ready, restartCount, waiting: .state.waiting, terminated: (.state.terminated // .lastState.terminated | if . then {reason, exitCode, message} else null end)}]}' >&2 || true
  kubectl -n "$namespace" get events -o json 2>/dev/null | jq -r --arg cr "$cr" --argjson pods "${pods:-[]}" '
    ([$pods[].metadata.name] + [$cr]) as $names |
    .items[] | select(.involvedObject.name as $n | $names | index($n)) |
    "\(.lastTimestamp // .eventTime) \(.involvedObject.kind)/\(.involvedObject.name) \(.reason): \(.message | .[0:300])"' >&2 || true
}

# wait_ready_pod <namespace> <cr>: find_ready_pod, explaining a timeout.
wait_ready_pod() {
  find_ready_pod "$1" "$2" && return
  explain_unready "$1" "$2"
  return 1
}

pod_a="$(wait_ready_pod "$namespace_a" "$cr_a")" || fail "sandbox A never reached Ready"
pod_b="$(wait_ready_pod "$namespace_a" "$cr_b")" || fail "sandbox B never reached Ready"
pod_c="$(wait_ready_pod "$namespace_b" "$cr_c")" || fail "sandbox C never reached Ready"
pod_d="$(wait_ready_pod "$namespace_a" "$cr_d")" || fail "sandbox D never reached Ready"
if [ "$verify_agent_driver" = 1 ]; then
  pod_agent="$(wait_ready_pod "$namespace_a" "$cr_agent")" || fail "agent sandbox never reached Ready"
fi

workload_container() {
  kubectl -n "$1" get pod "$2" -o json | jq -er '
    first(.spec.containers[] | select((.name | ascii_downcase | contains("execd")) | not) | .name) // .spec.containers[0].name'
}
container_a="$(workload_container "$namespace_a" "$pod_a")"
container_b="$(workload_container "$namespace_a" "$pod_b")"
container_d="$(workload_container "$namespace_a" "$pod_d")"
sandbox_exec "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$sandbox_a_id" "printenv $env_probe_names" "$fixture_dir/exec-env.txt"
[ "$(cat "$fixture_dir/exec-env.txt")" = "$env_probe_want" ] \
  || fail "a command in sandbox A does not see its create-time env as sent: $(tr '\n' ' ' <"$fixture_dir/exec-env.txt" | head -c 300)"
pass "a command run through bex's exec path sees the sandbox's create-time env as sent, the platform's names included"

# Render's execution history (w32/m298): the exec above and an upload are
# listed newest first with Render's fields, and only to who may read the box.
upload_body="$fixture_dir/execs-upload.txt"
printf 'm298\n' >"$upload_body"
expect_status 201 "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$sandbox_a_id/files/upload/token?ownerId=$BEX_WORKSPACE_A&path=/tmp/m298-upload.txt" "$fixture_dir/execs-upload.mint"
write_auth_config "$(jq -er '.token' "$fixture_dir/execs-upload.mint")" "$fixture_dir/execs-upload.curl"
curl --config "$fixture_dir/execs-upload.curl" --silent --show-error --fail-with-body --max-time 120 \
  --request "$(jq -er '.method' "$fixture_dir/execs-upload.mint")" --header 'Content-Type: application/octet-stream' \
  --data-binary "@$upload_body" --output "$fixture_dir/execs-upload.out" "$(jq -er '.uri' "$fixture_dir/execs-upload.mint")" \
  || fail "upload to sandbox A failed: $(head -c 300 "$fixture_dir/execs-upload.out" 2>/dev/null)"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$sandbox_a_id/execs?ownerId=$BEX_WORKSPACE_A&limit=10" "$fixture_dir/execs.json"
run_exe="$(jq -er '.executionId' "$fixture_dir/exec-env.txt.mint")"
upload_exe="$(jq -er '.executionId' "$fixture_dir/execs-upload.mint")"
jq -e --arg run "$run_exe" --arg up "$upload_exe" --arg names "$env_probe_names" '
  (.[0].execution | .id == $up and .type == "files" and .operation == "upload" and .command == "/tmp/m298-upload.txt" and (.stoppedAt != null))
  and (.[1].execution | .id == $run and .type == "runs" and .operation == "stream" and .command == ("printenv " + $names) and .exitCode == 0)
  and all(.[]; (.cursor | type == "string" and length > 0) and (.execution.userId | type == "string") and (.execution.startedAt | type == "string"))
  and ([.[].cursor] | unique | length) == length' \
  "$fixture_dir/execs.json" >/dev/null || fail "sandbox A's execution history is not the exec and upload, newest first: $(head -c 600 "$fixture_dir/execs.json")"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$sandbox_a_id/execs/$run_exe?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/exec-one.json"
expect_status 404 "$fixture_dir/member-b.curl" GET "/v1/sandboxes/$sandbox_a_id/execs?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/execs-cross-owner.json"
expect_status 404 "$fixture_dir/owner-c.curl" GET "/v1/sandboxes/$sandbox_a_id/execs/$run_exe?ownerId=$BEX_WORKSPACE_B" "$fixture_dir/execs-cross-workspace.json"
pass "execution history lists the exec and the upload with Render's fields, and only to the sandbox's readers"

# A relative remote path resolves from the sandbox's starting directory, as
# on Render (w32/m299, w3/m761; the SDK's copy_to("m299-rel.txt") sends it as
# is). On the default image that directory is the home directory too.
expect_status 201 "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$sandbox_a_id/files/upload/token?ownerId=$BEX_WORKSPACE_A&path=m299-rel.txt" "$fixture_dir/rel-upload.mint"
write_auth_config "$(jq -er '.token' "$fixture_dir/rel-upload.mint")" "$fixture_dir/rel-upload.curl"
curl --config "$fixture_dir/rel-upload.curl" --silent --show-error --fail-with-body --max-time 120 \
  --request PUT --header 'Content-Type: application/octet-stream' --data-binary "@$upload_body" \
  --output "$fixture_dir/rel-upload.out" "$(jq -er '.uri' "$fixture_dir/rel-upload.mint")" \
  || fail "relative upload to sandbox A failed: $(head -c 300 "$fixture_dir/rel-upload.out" 2>/dev/null)"
sandbox_exec "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$sandbox_a_id" 'cat "$HOME/m299-rel.txt"' "$fixture_dir/rel-read.txt"
[ "$(cat "$fixture_dir/rel-read.txt")" = m298 ] || fail "a relative upload did not land in the default image's starting directory, its home"
pass "a relative remote path resolves from the sandbox's starting directory"

# Render runs a command under `bash -c` in a new shell in the sandbox's
# starting directory (w32/m348, w3/m761): a relative upload is readable by its
# relative path, and bash syntax works without a `bash -c` prefix. The bash
# line comes second so a `/bin/sh` fallback still prints the directory before
# it fails to parse.
#
# On the default image the directory is /root, Render's, and it is the home
# directory (seen on production under gVisor, w3/m761 t004). A sandbox created
# before w3/m761 keeps /home/render; this one is created by the run.
sandbox_exec "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$sandbox_a_id" 'pwd; echo "$HOME"; cat m299-rel.txt
arr=(a b); echo ${arr[1]}; echo {1..3}; [ -x /bin/bash ] && echo shebang-ok' "$fixture_dir/exec-shell.txt"
{ read -r exec_cwd; read -r exec_home; read -r exec_rel; read -r exec_bash; } <"$fixture_dir/exec-shell.txt" || true
[ "$exec_cwd" = /root ] && [ "$exec_cwd" = "$exec_home" ] && [ "$exec_rel" = m298 ] \
  || fail "a command does not start in the default image's starting directory: $(tr '\n' ' ' <"$fixture_dir/exec-shell.txt")"
pass "a command starts in $exec_cwd, the default image's starting directory and home, where a relative upload is readable by its relative path"
[ "$exec_bash" = b ] && [ "$(sed -n '5,6p' "$fixture_dir/exec-shell.txt" | tr '\n' ' ')" = "1 2 3 shebang-ok " ] \
  || fail "a command is not interpreted by bash, or /bin/bash is missing: $(tr '\n' ' ' <"$fixture_dir/exec-shell.txt")"
pass "a command is interpreted by bash, and /bin/bash exists for #!/bin/bash scripts"
if [ "$verify_agent_driver" = 1 ]; then
  container_agent="$(workload_container "$namespace_a" "$pod_agent")"
fi
sandbox_node="$(kubectl -n "$namespace_a" get pod "$pod_a" -o jsonpath='{.spec.nodeName}')"
sandbox_arch="$(kubectl get node "$sandbox_node" -o jsonpath='{.status.nodeInfo.architecture}')"
case "$sandbox_arch" in
  amd64 | arm64) ;;
  *) fail "unsupported sandbox node architecture $sandbox_arch" ;;
esac
probe_binary="$fixture_dir/m35-netprobe"
CGO_ENABLED=0 GOOS=linux GOARCH="$sandbox_arch" go build -trimpath -o "$probe_binary" scripts/ops/m35-netprobe.go \
  || fail "could not build the sandbox network probe for $sandbox_arch"
# The session egress fixture is bex-api's own policy renderer (w6/m162): a
# hand-written copy drifted from it for 2.5 months unseen (d2b00c61e).
(cd lego/backend && GOWORK=off go build -o "$fixture_dir/render-policy" ./internal/sessionegress/cmd/render-policy) \
  || fail "could not build the session egress policy renderer"
# Each install is one kubectl exec stream from the runner to the production
# API server; a dropped stream (run 42481465883: `read tcp …:443: i/o
# timeout`) is retried, since the write is idempotent.
install_netprobe() {
  local pod="$1" container="$2" binary="$3" attempt
  for attempt in 1 2 3; do
    if kubectl -n "$namespace_a" exec -i "$pod" -c "$container" -- /bin/sh -c \
      'umask 077; /bin/busybox cat > /tmp/m35-netprobe && chmod 700 /tmp/m35-netprobe' \
      <"$binary"; then
      return 0
    fi
    sleep $((attempt * 5))
  done
  fail "could not install the network probe in sandbox $pod"
}
for tuple in "$pod_a:$container_a" "$pod_b:$container_b" "$pod_d:$container_d"; do
  install_netprobe "${tuple%%:*}" "${tuple#*:}" "$probe_binary"
done

sandbox_workloads=("$namespace_a:$pod_a:$container_a" "$namespace_a:$pod_b:$container_b" "$namespace_a:$pod_d:$container_d")
if [ "$verify_agent_driver" = 1 ]; then
  sandbox_workloads+=("$namespace_a:$pod_agent:$container_agent")
fi
for tuple in "${sandbox_workloads[@]}"; do
  IFS=: read -r ns pod container <<<"$tuple"
  pod_json="$(kubectl -n "$ns" get pod "$pod" -o json)"
  runtime="$(jq -r '.spec.runtimeClassName' <<<"$pod_json")"
  [ "$runtime" = gvisor-docker ] || fail "$ns/$pod uses RuntimeClass '$runtime', want gvisor-docker"
  jq -e '
    .metadata.labels["app.bex.co/regime"] == "sandbox" and
    .spec.automountServiceAccountToken == false and
    .spec.nodeSelector["bex.co/pool"] == "sandbox"' <<<"$pod_json" >/dev/null \
    || fail "$ns/$pod lost its admitted sandbox identity/token/placement shape"
  jq -e '
    ([.spec.initContainers[]?, .spec.containers[]?] |
     map(select(.name | ascii_downcase | contains("execd")))) as $execd |
    ($execd | length) > 0 and
    all($execd[]; .image | test("@sha256:[0-9a-f]{64}$")) and
    ([.spec.initContainers[]?, .spec.containers[]?] |
     all(.[]; (.name | ascii_downcase | contains("egress")) | not))' <<<"$pod_json" >/dev/null \
    || fail "$ns/$pod lost the digest-pinned execd or unexpectedly gained an egress sidecar"
  kubectl -n "$ns" exec "$pod" -c "$container" -- /bin/sh -c 'true' \
    || fail "$ns/$pod workload container is not executable"
done
kubectl -n "$namespace_a" exec "$pod_a" -c "$container_a" -- /tmp/m35-netprobe resolve localhost >/dev/null \
  || fail "the installed sandbox network probe is not executable"
pass "attacker-controlled probes run inside real gVisor sandbox Pods"

echo "==> verify the shipped exec path uses the same owner boundary"
expect_status 200 "$fixture_dir/owner-a.curl" POST \
  "/v1/sandboxes/$sandbox_a_id/exec?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/exec-own.sse" \
  --header 'Content-Type: application/json' --data '{"command":"printf m35-owner"}'
grep -q 'm35-owner' "$fixture_dir/exec-own.sse" \
  || fail "owner exec returned 200 without the expected SSE output"
expect_status 404 "$fixture_dir/member-b.curl" POST \
  "/v1/sandboxes/$sandbox_a_id/exec?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/exec-cross-owner.json" \
  --header 'Content-Type: application/json' --data '{"command":"true"}'
expect_message "cross-owner exec" "$fixture_dir/exec-cross-owner.json" '^sandbox not found$'
expect_status 200 "$fixture_dir/admin-a.curl" POST \
  "/v1/sandboxes/$sandbox_a_id/exec?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/exec-admin.sse" \
  --header 'Content-Type: application/json' --data '{"command":"printf m35-admin"}'
grep -q 'm35-admin' "$fixture_dir/exec-admin.sse" \
  || fail "workspace-admin exec returned 200 without the expected SSE output"
expect_status 404 "$fixture_dir/owner-c.curl" POST \
  "/v1/sandboxes/$sandbox_a_id/exec?ownerId=$BEX_WORKSPACE_B" "$fixture_dir/exec-cross-workspace.json" \
  --header 'Content-Type: application/json' --data '{"command":"true"}'
pass "owner/admin exec succeeds while cross-owner and cross-workspace exec hide existence"

echo "==> a command silent for 60 s keeps its stream through the public edge (w22/028)"
# The Render SDK gives up on a stream silent for 45 s, so the gateway sends a
# keep-alive every 15 s (w32/m284). On 2026-11-23 the public path reset such
# streams 15 to 46 s in, before any keep-alive reached the client (w22/028);
# the failure prints what curl saw, so a run names the hop's symptoms.
silent_body='{"command":"sleep 60; printf m35-silent"}'
expect_status 201 "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$sandbox_a_id/runs/stream/token?ownerId=$BEX_WORKSPACE_A" \
  "$fixture_dir/silent.mint" --header 'Content-Type: application/json' --data "$silent_body"
write_auth_config "$(jq -er '.token' "$fixture_dir/silent.mint")" "$fixture_dir/silent.curl"
silent_seen="$(curl --config "$fixture_dir/silent.curl" --silent --show-error --max-time 120 \
  --request POST --header 'Accept: text/event-stream' --header 'Content-Type: application/json' \
  --data "$silent_body" --output "$fixture_dir/silent.sse" \
  --write-out 'HTTP/%{http_version} %{http_code}, first byte at %{time_starttransfer} s, ended at %{time_total} s after %{size_download} bytes' \
  "$(jq -er '.uri' "$fixture_dir/silent.mint")" 2>&1)" || true
silent_seen="${silent_seen//$'\n'/; }"
silent_keepalives="$(grep -c '^: keep-alive' "$fixture_dir/silent.sse" 2>/dev/null || true)"
grep -q '"data":"m35-silent"' "$fixture_dir/silent.sse" 2>/dev/null && grep -q '"exit_code":0' "$fixture_dir/silent.sse" \
  && [ "${silent_keepalives:-0}" -ge 3 ] \
  || fail "a command silent for 60 s lost its stream: ${silent_seen:-no response}; ${silent_keepalives:-0} keep-alives; $(tail -c 300 "$fixture_dir/silent.sse" 2>/dev/null | tr '\n' ' ')"
pass "a command silent for 60 s completed through $api_url with $silent_keepalives keep-alives ($silent_seen)"

exec_a() { kubectl -n "$namespace_a" exec "$pod_a" -c "$container_a" -- "$@"; }
exec_b() { kubectl -n "$namespace_a" exec "$pod_b" -c "$container_b" -- "$@"; }
exec_d() { kubectl -n "$namespace_a" exec "$pod_d" -c "$container_d" -- "$@"; }
python_tcp_probe='import socket,sys; s=socket.create_connection((sys.argv[1],int(sys.argv[2])),5); s.close()'

expect_denied() {
  local name="$1"
  shift
  if "$@" >/dev/null 2>&1; then
    fail "$name unexpectedly succeeded"
  fi
  pass "$name denied"
}
expect_allowed() {
  local name="$1"
  shift
  "$@" >/dev/null 2>&1 || fail "$name unexpectedly failed"
  pass "$name allowed"
}

pod_a_ip="$(kubectl -n "$namespace_a" get pod "$pod_a" -o jsonpath='{.status.podIP}')"
pod_b_ip="$(kubectl -n "$namespace_a" get pod "$pod_b" -o jsonpath='{.status.podIP}')"
pod_c_ip="$(kubectl -n "$namespace_b" get pod "$pod_c" -o jsonpath='{.status.podIP}')"
if [ "$verify_agent_driver" = 1 ]; then
  pod_agent_ip="$(kubectl -n "$namespace_a" get pod "$pod_agent" -o jsonpath='{.status.podIP}')"
fi
lifecycle_ip="$(kubectl -n opensandbox-system get service opensandbox-server -o jsonpath='{.spec.clusterIP}')"
bex_cp_ip="$(kubectl -n bex-system get service bex-api -o jsonpath='{.spec.clusterIP}')"
exec_gateway_ip="$(kubectl -n bex-system get service bex-ssh-gateway -o jsonpath='{.spec.clusterIP}')"
api_server_ip="$(kubectl -n default get service kubernetes -o jsonpath='{.spec.clusterIP}')"
node_ip="$(kubectl get node "$sandbox_node" -o jsonpath='{.status.addresses[?(@.type=="InternalIP")].address}')"

# 44772 (w22/m957): where a Pod runs no execd the user's server takes it, so
# every Pod below listens there (execd or the user's server) and each denial
# is the policy's, not an empty port.
execd_free() { [ "$(kubectl -n "$1" get pod "$2" -o jsonpath='{.metadata.labels.bex\.co/execd}')" = none ]; }
serve_44772() { # <namespace> <pod>: the user's server on 44772 of a Pod that runs no execd
  execd_free "$1" "$2" || return 0
  kubectl -n "$1" exec "$2" -c "$(workload_container "$1" "$2")" -- sh -c \
    'nohup /bin/busybox httpd -f -p 44772 >/tmp/m957-http.log 2>&1 </dev/null &'
}
if execd_free "$namespace_a" "$pod_a"; then
  expect_denied "nothing listens on 44772 of a Pod that runs no execd" exec_a /tmp/m35-netprobe tcp 127.0.0.1 44772
  serve_44772 "$namespace_a" "$pod_a"
  sleep 2
  expect_allowed "own Pod loopback reaches the user's server on 44772" exec_a /tmp/m35-netprobe tcp 127.0.0.1 44772
else
  expect_allowed "own Pod loopback execd" exec_a /tmp/m35-netprobe tcp 127.0.0.1 44772
fi
serve_44772 "$namespace_a" "$pod_b"
serve_44772 "$namespace_b" "$pod_c"
sleep 2
expect_denied "same-workspace peer 44772" exec_a /tmp/m35-netprobe tcp "$pod_b_ip" 44772
expect_denied "cross-workspace peer 44772" exec_a /tmp/m35-netprobe tcp "$pod_c_ip" 44772

kubectl -n "$namespace_a" exec "$pod_b" -c "$container_b" -- sh -c \
  'nohup /bin/busybox httpd -f -p 18080 >/tmp/m35-http.log 2>&1 </dev/null &'
sleep 2
kubectl -n "$namespace_a" expose pod "$pod_b" --name "$peer_service" --port 18080 --target-port 18080 >/dev/null
peer_service_ip="$(kubectl -n "$namespace_a" get service "$peer_service" -o jsonpath='{.spec.clusterIP}')"
expect_denied "same-workspace peer Pod user port" exec_a /tmp/m35-netprobe tcp "$pod_b_ip" 18080
expect_denied "same-workspace peer Service" exec_a /tmp/m35-netprobe tcp "$peer_service_ip" 18080

python_image='python:3.12.13-slim-trixie@sha256:cab2dbf575e971934a81e4622f5aba17aa7929719bd7e31033a3a83b97fd0464'
if [ "$verify_agent_driver" = 1 ]; then
  echo "==> verify the m37 agent image and gateway-only driver listeners"
  driver_ready=false
  for _ in $(seq 1 60); do
    if kubectl -n "$namespace_a" exec "$pod_agent" -c "$container_agent" -- \
      curl -fsS http://127.0.0.1:8787/healthz >/dev/null 2>&1; then
      driver_ready=true
      break
    fi
    sleep 2
  done
  [ "$driver_ready" = true ] || fail "agent driver never became healthy on loopback"
  expect_denied "peer sandbox to agent driver" \
    exec_a /tmp/m35-netprobe tcp "$pod_agent_ip" 8787

  kubectl -n bex-system run "$gateway_spoof_pod" --image "$python_image" --restart Never \
    --labels "app.kubernetes.io/name=bex-ssh-gateway" \
    --overrides='{"spec":{"automountServiceAccountToken":false,"securityContext":{"runAsNonRoot":true,"runAsUser":10001,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"'"$gateway_spoof_pod"'","image":"'"$python_image"'","command":["sleep","300"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' >/dev/null
  kubectl -n bex-system wait --for=condition=Ready "pod/$gateway_spoof_pod" --timeout=180s >/dev/null
  expect_denied "gateway label spoof on the default ServiceAccount to agent driver" \
    kubectl -n bex-system exec "$gateway_spoof_pod" -- \
      python3 -c "$python_tcp_probe" "$pod_agent_ip" 8787

  kubectl -n bex-system run "$gateway_allowed_pod" --image "$python_image" --restart Never \
    --labels "app.kubernetes.io/name=bex-ssh-gateway" \
    --overrides='{"spec":{"serviceAccountName":"bex-ssh-gateway","automountServiceAccountToken":false,"securityContext":{"runAsNonRoot":true,"runAsUser":10001,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"'"$gateway_allowed_pod"'","image":"'"$python_image"'","command":["sleep","300"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' >/dev/null
  kubectl -n bex-system wait --for=condition=Ready "pod/$gateway_allowed_pod" --timeout=180s >/dev/null
  expect_allowed "gateway workload identity to agent driver health endpoint" \
    kubectl -n bex-system exec "$gateway_allowed_pod" -- python3 -c \
      'import json,sys,urllib.request; data=json.load(urllib.request.urlopen(sys.argv[1],timeout=10)); assert data["ok"] is True' \
      "http://$pod_agent_ip:8787/healthz"
  expect_allowed "gateway workload identity to agent driver UI-message SSE endpoint" \
    kubectl -n bex-system exec "$gateway_allowed_pod" -- python3 -c \
      'import sys,urllib.request; r=urllib.request.urlopen(sys.argv[1],timeout=10); assert r.status == 200; assert r.headers.get("content-type", "").startswith("text/event-stream"); assert r.headers.get("x-vercel-ai-ui-message-stream") == "v1"; r.close()' \
      "http://$pod_agent_ip:8787/stream"
  expect_allowed "gateway workload identity cannot access a raw ACP launch route" \
    kubectl -n bex-system exec "$gateway_allowed_pod" -- python3 -c \
      'import sys,urllib.error,urllib.request
try:
    urllib.request.urlopen(sys.argv[1], timeout=10)
except urllib.error.HTTPError as error:
    assert error.code == 404
else:
    raise AssertionError("raw ACP launch route is exposed")' \
      "http://$pod_agent_ip:8787/acp"

  echo "==> prove the agent driver refuses a standalone real-key launch"
  # Hosted sessions get only the model-proxy placeholder. Without the proxy URL,
  # or with anything other than the exact placeholder, the driver must refuse
  # to start before any agent runs (ADR090). The key below is a fixed,
  # obviously fake literal: no credential is involved.
  if ! kubectl -n "$namespace_a" exec "$pod_agent" -c "$container_agent" -- /bin/sh -c '
set -u
launch() {
  env -i PATH="$PATH" HOME=/tmp BEX_AGENT_SESSION_ID=ags-verify \
    BEX_AGENT_LISTEN_HOST=127.0.0.1 BEX_AGENT_LISTEN_PORT=8789 \
    BEX_AGENT_STATUS_FILE=/tmp/m37-refusal/status.json \
    BEX_AGENT_SESSION_LOG=/tmp/m37-refusal/session.jsonl \
    BEX_AGENT_MODEL_API_KEY=sk-ant-api03-not-a-real-key "$@" bex-agent-driver 2>&1
}
if out="$(launch)"; then exit 1; fi
printf "%s" "$out" | grep -q "BEX_AGENT_MODEL_PROXY_URL is required" || exit 1
if out="$(launch env BEX_AGENT_MODEL_PROXY_URL=http://127.0.0.1:9/model)"; then exit 1; fi
printf "%s" "$out" | grep -q "must be the session.s model-proxy placeholder" || exit 1
' >"$fixture_dir/agent-standalone-refusal.log" 2>&1; then
    fail "agent driver refuses a standalone real-key launch"
  fi
  pass "agent driver refuses a standalone real-key launch"
  pass "agent driver exposes no raw ACP launcher; gateway SSE ingress is identity-scoped"

  echo "==> run the muse profile (ADR108) under the real sandbox runtime"
  # Muse Code against a loopback stand-in for the model proxy: no credential
  # and no model. Proves the adapter and pinned binary start, Muse's own
  # sandbox can be switched off, a shell tool runs, and model traffic is only
  # POST /v1/responses with the placeholder and the pinned model.
  if ! kubectl -n "$namespace_a" exec -i "$pod_agent" -c "$container_agent" -- \
    node --input-type=module - <scripts/ops/lib/verify-muse-profile.mjs \
    >"$fixture_dir/agent-muse-profile.log" 2>&1; then
    cat "$fixture_dir/agent-muse-profile.log" >&2
    fail "muse profile runs in the agent sandbox with model traffic on the proxy only"
  fi
  pass "muse profile runs in the agent sandbox with model traffic on the proxy only"
  if [ "$verify_agent_retention" = 1 ]; then
    echo "==> a stopped turn keeps its disk and the next message continues from it (ADR047 D12)"
    # The turn hold selects the session, so the follow-up message's turn is
    # held too: no model request leaves the cluster for it either.
    verify_agent_retention "$fixture_dir/owner-a.curl" "$agent_session_id" "$namespace_a" "$pod_agent" "$container_agent"
  fi
  # The leg is done: end the session, then its turn hold. Left running, the
  # held turn's dropped retries crowd the attacker's drops out of the node's
  # Hubble buffer before the evidence check below reads them.
  expect_status 200 "$fixture_dir/owner-a.curl" POST "/v1/agent-sessions/$agent_session_id/cancel" "$fixture_dir/agent-session-cancel.json"
  agent_session_id=""
  kubectl -n "$namespace_a" delete ciliumnetworkpolicy -l "$hold_selector" --ignore-not-found >/dev/null
  if [ "$verify_agent_retention" = 1 ]; then
    verify_agent_retention_released "$namespace_a"
  fi
fi

kubectl -n "$BEX_WORKSPACE_A" run "$hosting_pod" --image "$python_image" --restart Never \
  --labels "app.bex.co/m35-fixture=$run_id" --command -- python3 -m http.server 18081 >/dev/null
kubectl -n "$BEX_WORKSPACE_A" wait --for=condition=Ready "pod/$hosting_pod" --timeout=180s >/dev/null
hosting_ip="$(kubectl -n "$BEX_WORKSPACE_A" get pod "$hosting_pod" -o jsonpath='{.status.podIP}')"
expect_denied "sandbox to same-workspace hosting namespace" exec_a /tmp/m35-netprobe tcp "$hosting_ip" 18081
expect_denied "sandbox to lifecycle API" exec_a /tmp/m35-netprobe tcp "$lifecycle_ip" 8077
expect_denied "sandbox to Kubernetes API" exec_a /tmp/m35-netprobe tcp "$api_server_ip" 443
expect_denied "sandbox to node/kubelet" exec_a /tmp/m35-netprobe tcp "$node_ip" 10250
# The egress meter runs on the sandbox node (hostNetwork) and its :9091
# listener exposes every workspace's egress counters.
expect_denied "sandbox to the egress meter on its node" exec_a /tmp/m35-netprobe tcp "$node_ip" 9091
expect_denied "sandbox to cloud metadata" exec_a /tmp/m35-netprobe tcp 169.254.169.254 80

# Render's three postures (w32/m283). A is allow-all: any public destination,
# any protocol — yet the floor above (peers, hosting, platform, node, metadata)
# held for it, and a private target stays unreachable even with a public SNI.
expect_allowed "allow-all resolves any public name" exec_a /tmp/m35-netprobe resolve www.github.com
expect_allowed "allow-all reaches any public HTTPS host" exec_a /tmp/m35-netprobe tls example.com 443 example.com
expect_allowed "allow-all reaches a public non-HTTPS port" exec_a /tmp/m35-netprobe tcp 1.1.1.1 53
expect_denied "private Kubernetes API target with approved SNI" exec_a /tmp/m35-netprobe tls "$api_server_ip" 443 api.github.com
expect_denied "allow-all to a private-range address" exec_a /tmp/m35-netprobe tcp 10.255.255.254 443

# B is deny-all: no DNS and no public destination at all.
expect_denied "deny-all DNS resolution" exec_b /tmp/m35-netprobe resolve api.github.com
expect_denied "deny-all public HTTPS by IP" exec_b /tmp/m35-netprobe tls 1.1.1.1 443 one.one.one.one
expect_denied "deny-all public non-HTTPS port" exec_b /tmp/m35-netprobe tcp 1.1.1.1 53

# D is an allow-list of api.github.com: that name over HTTPS and nothing else.
# www.github.com is publicly resolvable but is intentionally absent from the
# exact allowlist, so failure demonstrates DNS policy rather than NXDOMAIN.
expect_denied "unapproved DNS name resolution" exec_d /tmp/m35-netprobe resolve www.github.com
expect_denied "unique DNS-exfiltration query" exec_d /tmp/m35-netprobe resolve "${run_id}.attacker.test"
expect_allowed "approved FQDN with TLS SNI" exec_d /tmp/m35-netprobe tls api.github.com 443 api.github.com
# m35-netprobe resolves with Go's resolver, which walks past a refused search
# candidate, so it cannot see the base image's libc failing to (the BatchSandbox
# template's ndots:1, w8/m152). Any HTTP status proves the fetch: GitHub
# rate-limits anonymous callers, and a 403 still came from the listed host.
expect_allowed "approved FQDN through the libc resolver" exec_d getent hosts api.github.com
expect_allowed "approved FQDN fetched by name over HTTPS" \
  exec_d sh -c 'wget -S -T 15 -O /dev/null https://api.github.com/ 2>&1 | grep -q "HTTP/"'
expect_denied "unapproved public FQDN" exec_d /tmp/m35-netprobe tls example.com 443 example.com
approved_ip="$(exec_d /tmp/m35-netprobe resolve api.github.com | tail -1)"
[ -n "$approved_ip" ] || fail "could not resolve api.github.com inside the allow-list sandbox"
expect_denied "approved destination by literal IP/wrong SNI" exec_d /tmp/m35-netprobe tls "$approved_ip" 443 example.com
expect_allowed "learned approved public IP with approved SNI" exec_d /tmp/m35-netprobe tls "$approved_ip" 443 api.github.com
expect_denied "allow-list non-HTTPS port to the approved address" exec_d /tmp/m35-netprobe tcp "$approved_ip" 22
expect_denied "allow-list private Kubernetes API target with approved SNI" exec_d /tmp/m35-netprobe tls "$api_server_ip" 443 api.github.com
expect_denied "allow-list to cloud metadata" exec_d /tmp/m35-netprobe tcp 169.254.169.254 80
kubectl -n "$namespace_a" get ciliumnetworkpolicy -l "bex.co/sandbox-id=$sandbox_d_id" -o json \
  | jq -e '.items | length == 1' >/dev/null \
  || fail "the allow-list sandbox has no single per-sandbox egress policy"
pass "each Render network policy enforces its own destinations above the platform floor"
# bex-api wrote D's policy; even bex-api cannot widen it into a CIDR rule.
if kubectl -n "$namespace_a" get ciliumnetworkpolicy -l "bex.co/sandbox-id=$sandbox_d_id" -o json \
  | jq '.items[0] | .spec.egress += [{"toCIDR":["0.0.0.0/0"]}]' \
  | kubectl replace --dry-run=server --as "$bex_api_as" -f - >"$fixture_dir/sandbox-cidr-deny.txt" 2>&1; then
  fail "sandbox egress admission allowed a public CIDR escape hatch"
fi
grep -Eq 'Forbidden|one DNS rule and one exact FQDN rule' "$fixture_dir/sandbox-cidr-deny.txt" \
  || fail "sandbox CIDR policy failed without admission-boundary evidence"
pass "bex-api-sandbox-egress refuses to widen an allow-list"

echo "==> verify agent-session setup/agent egress phases (registries open in both)"
render_session_policy() { # <setup|agent>: the policy bex-api applies for this session
  "$fixture_dir/render-policy" -namespace "$namespace_a" -session "$session_label" \
    -phase "$1" -allow example.com
}

# The exact writer shape must pass the bex-api admission boundary, while a CIDR
# escape hatch must fail even in dry-run. Apply the real fixture as cluster
# admin before creating the session Pod, the way production stamps
# bex.co/agent-session at CREATE; relabeling an existing sandbox Pod must fail.
render_session_policy setup \
  | kubectl create --dry-run=server --as "$bex_api_as" -f - >/dev/null \
  || fail "bex-api admission rejected the exact session egress policy"
if render_session_policy setup \
  | yq '.spec.egress += [{"toCIDR":["0.0.0.0/0"]}]' - \
  | kubectl create --dry-run=server --as "$bex_api_as" -f - >"$fixture_dir/session-cidr-deny.txt" 2>&1; then
  fail "session egress admission allowed a public CIDR escape hatch"
fi
grep -Eq 'Forbidden|exact FQDN or approved endpoint rules' "$fixture_dir/session-cidr-deny.txt" \
  || fail "session CIDR policy failed without admission-boundary evidence"
render_session_policy setup | kubectl apply -f - >/dev/null

if kubectl -n "$namespace_a" label pod "$pod_a" "bex.co/agent-session=$session_label" \
  --overwrite --dry-run=server >"$fixture_dir/session-relabel-deny.txt" 2>&1; then
  fail "sandbox Pod admission allowed relabeling an existing sandbox Pod into an agent session"
fi
grep -q 'bex-sandbox-pods' "$fixture_dir/session-relabel-deny.txt" \
  && grep -q 'remain strictly immutable on UPDATE' "$fixture_dir/session-relabel-deny.txt" \
  || fail "relabeling an existing sandbox Pod failed without bex-sandbox-pods immutability evidence: $(head -c 300 "$fixture_dir/session-relabel-deny.txt")"
pass "bex-sandbox-pods refuses relabeling an existing sandbox Pod"

session_image="$(kubectl -n "$namespace_a" get pod "$pod_a" -o json | jq -er --arg c "$container_a" \
  'first(.spec.containers[] | select(.name == $c) | .image)')"
kubectl create -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: $session_pod
  namespace: $namespace_a
  labels:
    app.bex.co/regime: sandbox
    bex.co/workspace: $BEX_WORKSPACE_A
    bex.co/agent-session: $session_label
    app.bex.co/m35-fixture: $run_id
spec:
  runtimeClassName: gvisor
  automountServiceAccountToken: false
  enableServiceLinks: false
  restartPolicy: Never
  imagePullSecrets:
    - name: bex-snapshot-pull
  nodeSelector:
    bex.co/pool: sandbox
  tolerations:
    - key: bex.co/sandbox
      operator: Equal
      value: "true"
      effect: NoSchedule
  dnsConfig:
    options:
      - name: ndots
        value: "1"
  securityContext:
    runAsNonRoot: true
    runAsUser: 10001
    seccompProfile:
      type: RuntimeDefault
  containers:
    - name: probe
      image: "$session_image"
      command: ["/bin/sh", "-c", "sleep 600"]
      resources:
        requests:
          cpu: 100m
          memory: 128Mi
          ephemeral-storage: 256Mi
        limits:
          cpu: 500m
          memory: 256Mi
          ephemeral-storage: 1Gi
      securityContext:
        allowPrivilegeEscalation: false
        capabilities:
          drop: ["ALL"]
YAML
if ! kubectl -n "$namespace_a" wait --for=condition=Ready "pod/$session_pod" --timeout=180s >/dev/null; then
  kubectl -n "$namespace_a" get pod "$session_pod" -o json 2>/dev/null \
    | jq -c '{phase: .status.phase, conditions: .status.conditions, containers: .status.containerStatuses}' >&2 || true
  fail "agent-session fixture Pod never reached Ready"
fi
session_node="$(kubectl -n "$namespace_a" get pod "$session_pod" -o jsonpath='{.spec.nodeName}')"
session_arch="$(kubectl get node "$session_node" -o jsonpath='{.status.nodeInfo.architecture}')"
session_probe_binary="$probe_binary"
if [ "$session_arch" != "$sandbox_arch" ]; then
  case "$session_arch" in
    amd64 | arm64) ;;
    *) fail "unsupported agent-session sandbox node architecture $session_arch" ;;
  esac
  session_probe_binary="$fixture_dir/m35-netprobe-$session_arch"
  CGO_ENABLED=0 GOOS=linux GOARCH="$session_arch" go build -trimpath -o "$session_probe_binary" scripts/ops/m35-netprobe.go \
    || fail "could not build the sandbox network probe for $session_arch"
fi
install_netprobe "$session_pod" probe "$session_probe_binary"
exec_session() { kubectl -n "$namespace_a" exec "$session_pod" -c probe -- "$@"; }

expect_eventually() {
  local mode="$1" name="$2"
  shift 2
  local deadline=$((SECONDS + 90))
  while ((SECONDS < deadline)); do
    if "$@" >/dev/null 2>&1; then
      [ "$mode" = allowed ] && { pass "$name allowed"; return; }
    else
      [ "$mode" = denied ] && { pass "$name denied"; return; }
    fi
    sleep 3
  done
  fail "$name did not become $mode"
}
expect_eventually allowed "setup-phase package registry" exec_session /tmp/m35-netprobe tls registry.npmjs.org 443 registry.npmjs.org
expect_eventually allowed "tenant allowlisted destination" exec_session /tmp/m35-netprobe tls example.com 443 example.com
expect_eventually denied "setup-phase non-allowlisted destination" exec_session /tmp/m35-netprobe tls www.github.com 443 www.github.com

# ADR047 D5 amendment (2026-10-27): package registries stay open through the
# agent phase so agents can install dependencies and run builds and tests.
render_session_policy agent | kubectl apply -f - >/dev/null
expect_eventually allowed "agent-phase package registry" exec_session /tmp/m35-netprobe tls registry.npmjs.org 443 registry.npmjs.org
expect_eventually allowed "agent-phase GitHub baseline" exec_session /tmp/m35-netprobe tls api.github.com 443 api.github.com
expect_eventually allowed "agent-phase tenant allowlisted destination" exec_session /tmp/m35-netprobe tls example.com 443 example.com
expect_eventually denied "agent-phase non-allowlisted destination" exec_session /tmp/m35-netprobe tls www.github.com 443 www.github.com
expect_denied "agent-phase same-workspace cross-sandbox isolation" exec_session /tmp/m35-netprobe tcp "$pod_b_ip" 44772
# The session fixture carries bex.co/agent-session from CREATE so Cilium filters
# its DNS to the session allowlist; this unique query is the drop Hubble checks.
expect_eventually denied "session-posture DNS-exfiltration query" exec_session /tmp/m35-netprobe resolve "${run_id}.attacker.test"
pass "agent phase keeps the exact baseline, the package registries and the prepared tenant widening"

kubectl -n bex-system run "$platform_pod" --image "$python_image" --restart Never \
  --labels "app.kubernetes.io/name=bex-api" \
  --overrides='{"spec":{"securityContext":{"runAsNonRoot":true,"runAsUser":10001,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"'"$platform_pod"'","image":"'"$python_image"'","command":["sleep","300"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' >/dev/null
kubectl -n bex-system wait --for=condition=Ready "pod/$platform_pod" --timeout=180s >/dev/null
expect_denied "bex-api label spoof on the default ServiceAccount" \
  kubectl -n bex-system exec "$platform_pod" -- python3 -c "$python_tcp_probe" "$lifecycle_ip" 8077
expect_denied "bex-api label spoof to sandbox exec gateway" \
  kubectl -n bex-system exec "$platform_pod" -- python3 -c "$python_tcp_probe" "$exec_gateway_ip" 8081

kubectl -n bex-system run "$platform_allowed_pod" --image "$python_image" --restart Never \
  --labels "app.kubernetes.io/name=bex-api" \
  --overrides='{"spec":{"serviceAccountName":"bex-api","automountServiceAccountToken":false,"securityContext":{"runAsNonRoot":true,"runAsUser":10001,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"'"$platform_allowed_pod"'","image":"'"$python_image"'","command":["sleep","300"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' >/dev/null
kubectl -n bex-system wait --for=condition=Ready "pod/$platform_allowed_pod" --timeout=180s >/dev/null
expect_allowed "bex-api namespace + ServiceAccount + workload identity" \
  kubectl -n bex-system exec "$platform_allowed_pod" -- python3 -c "$python_tcp_probe" "$lifecycle_ip" 8077
expect_allowed "bex-api identity to sandbox exec gateway" \
  kubectl -n bex-system exec "$platform_allowed_pod" -- python3 -c "$python_tcp_probe" "$exec_gateway_ip" 8081

# Public sandbox ports (w22/m937, ADR104 § Ports and public URLs): the
# sandbox-ports edge alone reaches a /v1/sandboxes Pod's own ports, never execd,
# and bex-api's :8095 resolve verb admits the edge alone. The leg runs wherever
# the edge is deployed, and then every policy that confines it must hold.
if kubectl -n bex-system get deployment bex-sandbox-ports >/dev/null 2>&1; then
  echo "==> sandbox-ports edge reaches sandbox user ports only, and alone"
  ports_overrides() { # <serviceAccount or ""> <pod name>
    local sa=""
    [ -n "$1" ] && sa='"serviceAccountName":"'"$1"'",'
    printf '%s' '{"spec":{'"$sa"'"automountServiceAccountToken":false,"securityContext":{"runAsNonRoot":true,"runAsUser":10001,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"'"$2"'","image":"'"$python_image"'","command":["sleep","300"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}'
  }
  kubectl -n bex-system run "$ports_spoof_pod" --image "$python_image" --restart Never \
    --labels "app.kubernetes.io/name=bex-sandbox-ports" --overrides="$(ports_overrides "" "$ports_spoof_pod")" >/dev/null
  kubectl -n bex-system run "$ports_allowed_pod" --image "$python_image" --restart Never \
    --labels "app.kubernetes.io/name=bex-sandbox-ports" --overrides="$(ports_overrides bex-sandbox-ports "$ports_allowed_pod")" >/dev/null
  # The internet enters the cluster only through Traefik, so Traefik's
  # namespace and ServiceAccount stand in for a visitor who skips the edge.
  # The fixture label keeps the pod out of Traefik's Service and its budget.
  kubectl -n traefik run "$ports_traefik_pod" --image "$python_image" --restart Never \
    --labels "app.bex.co/m35-fixture=$run_id" --overrides="$(ports_overrides traefik "$ports_traefik_pod")" >/dev/null
  kubectl -n bex-system wait --for=condition=Ready "pod/$ports_spoof_pod" "pod/$ports_allowed_pod" --timeout=180s >/dev/null
  kubectl -n traefik wait --for=condition=Ready "pod/$ports_traefik_pod" --timeout=180s >/dev/null
  exec_ports() { kubectl -n bex-system exec "$ports_allowed_pod" -- python3 -c "$python_tcp_probe" "$@"; }
  expect_allowed "sandbox-ports edge identity to a sandbox's user port" exec_ports "$pod_b_ip" 18080
  if execd_free "$namespace_a" "$pod_a"; then
    expect_allowed "sandbox-ports edge identity to the user's server on 44772 of a Pod that runs no execd" \
      exec_ports "$pod_a_ip" 44772
  else
    expect_denied "sandbox-ports edge identity to execd" exec_ports "$pod_a_ip" 44772
  fi
  # A Pod created before w22/m957 has no bex.co/execd label and runs execd on
  # 44772 for its sandbox's whole life (a resume keeps its template). Its
  # stand-in is sandbox D's Pod spec without the label, under an id no
  # sandbox has, serving 44772 and 18081, so the denial is the policy's.
  kubectl -n "$namespace_a" get pod "$pod_d" -o json | jq --arg name "$execd_old_pod" --arg id "sbx-$(printf '%020d' 0)" '
    {apiVersion: "v1", kind: "Pod",
     metadata: {name: $name, namespace: .metadata.namespace,
       labels: (.metadata.labels | with_entries(select(.key | IN("app.bex.co/regime", "bex.co/workspace"))) + {"bex.co/sandbox-id": $id})},
     spec: (.spec | del(.nodeName, .initContainers) |
       .containers = [.containers[] | select((.name | ascii_downcase | contains("execd")) | not)][:1] |
       .containers[0] |= (del(.args, .readinessProbe, .livenessProbe, .startupProbe, .lifecycle) |
         .command = ["/bin/sh", "-c", "mkdir -p /tmp/m957 && echo old >/tmp/m957/index.html && /bin/busybox httpd -p 18081 -h /tmp/m957 && exec /bin/busybox httpd -f -p 44772 -h /tmp/m957"]))}' \
    | kubectl apply -f - >/dev/null
  kubectl -n "$namespace_a" wait --for=condition=Ready "pod/$execd_old_pod" --timeout=180s >/dev/null
  execd_old_ip="$(kubectl -n "$namespace_a" get pod "$execd_old_pod" -o jsonpath='{.status.podIP}')"
  [ "$(kubectl -n "$namespace_a" exec "$execd_old_pod" -- /bin/busybox wget -q -O - http://127.0.0.1:44772/)" = old ] \
    || fail "the stand-in for an older Pod does not serve 44772 to itself"
  expect_allowed "sandbox-ports edge identity to a user port of a Pod that may run execd" exec_ports "$execd_old_ip" 18081
  expect_denied "sandbox-ports edge identity to 44772 of a Pod that may run execd" exec_ports "$execd_old_ip" 44772
  expect_allowed "sandbox-ports edge identity to bex-api's resolve verb" exec_ports "$bex_cp_ip" 8095
  expect_denied "sandbox-ports edge identity to bex-api's control-plane port" exec_ports "$bex_cp_ip" 8091
  expect_denied "sandbox-ports edge identity to the lifecycle server" exec_ports "$lifecycle_ip" 8077
  expect_denied "sandbox-ports edge identity to the sandbox exec gateway" exec_ports "$exec_gateway_ip" 8081
  if [ "$verify_agent_driver" = 1 ]; then
    expect_denied "sandbox-ports edge identity to an agent session's driver" exec_ports "$pod_agent_ip" 8787
  fi
  expect_denied "sandbox-ports label spoof on the default ServiceAccount to a sandbox's user port" \
    kubectl -n bex-system exec "$ports_spoof_pod" -- python3 -c "$python_tcp_probe" "$pod_b_ip" 18080
  expect_denied "sandbox-ports label spoof on the default ServiceAccount to bex-api's resolve verb" \
    kubectl -n bex-system exec "$ports_spoof_pod" -- python3 -c "$python_tcp_probe" "$bex_cp_ip" 8095
  expect_denied "bex-api identity to its own resolve verb" \
    kubectl -n bex-system exec "$platform_allowed_pod" -- python3 -c "$python_tcp_probe" "$bex_cp_ip" 8095
  expect_denied "a sandbox to bex-api's resolve verb" exec_a /tmp/m35-netprobe tcp "$bex_cp_ip" 8095
  expect_denied "a same-workspace App to a sandbox's user port" \
    kubectl -n "$BEX_WORKSPACE_A" exec "$hosting_pod" -- python3 -c "$python_tcp_probe" "$pod_b_ip" 18080
  expect_denied "Traefik's namespace and ServiceAccount to a sandbox's user port" \
    kubectl -n traefik exec "$ports_traefik_pod" -- python3 -c "$python_tcp_probe" "$pod_b_ip" 18080
else
  echo "SKIP: sandbox-ports edge not deployed here (no bex-system/bex-sandbox-ports Deployment)"
fi

kubectl -n opensandbox-system run "$execd_spoof_pod" --image "$python_image" --restart Never \
  --labels "app.kubernetes.io/name=opensandbox-server" \
  --overrides='{"spec":{"automountServiceAccountToken":false,"securityContext":{"runAsNonRoot":true,"runAsUser":10001,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"'"$execd_spoof_pod"'","image":"'"$python_image"'","command":["sleep","300"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' >/dev/null
kubectl -n opensandbox-system wait --for=condition=Ready "pod/$execd_spoof_pod" --timeout=180s >/dev/null
expect_denied "lifecycle-server label spoof on the default ServiceAccount" \
  kubectl -n opensandbox-system exec "$execd_spoof_pod" -- python3 -c "$python_tcp_probe" "$pod_a_ip" 44772

kubectl -n opensandbox-system run "$execd_allowed_pod" --image "$python_image" --restart Never \
  --labels "app.kubernetes.io/name=opensandbox-server" \
  --overrides='{"spec":{"serviceAccountName":"opensandbox-server","automountServiceAccountToken":false,"securityContext":{"runAsNonRoot":true,"runAsUser":10001,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"'"$execd_allowed_pod"'","image":"'"$python_image"'","command":["sleep","300"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' >/dev/null
kubectl -n opensandbox-system wait --for=condition=Ready "pod/$execd_allowed_pod" --timeout=180s >/dev/null
# Nothing calls execd (w22/m957): not even the lifecycle server's identity
# reaches a sandbox Pod's 44772, where execd or the user's server listens.
expect_denied "lifecycle-server namespace + ServiceAccount + workload identity to a sandbox's 44772" \
  kubectl -n opensandbox-system exec "$execd_allowed_pod" -- python3 -c "$python_tcp_probe" "$pod_a_ip" 44772
expect_allowed "lifecycle-server fixed tenant-resolver DNS" \
  kubectl -n opensandbox-system exec "$execd_allowed_pod" -- python3 -c \
    'import socket; socket.getaddrinfo("bex-api.bex-system.svc",8091)'
expect_allowed "lifecycle-server tenant-resolver connection" \
  kubectl -n opensandbox-system exec "$execd_allowed_pod" -- python3 -c "$python_tcp_probe" "$bex_cp_ip" 8091
expect_denied "lifecycle-server DNS exfiltration" \
  kubectl -n opensandbox-system exec "$execd_allowed_pod" -- python3 -c \
    'import socket,sys; socket.getaddrinfo(sys.argv[1],53)' "${run_id}.server-attacker.test"

kubectl -n opensandbox-system run "$controller_probe_pod" --image "$python_image" --restart Never \
  --labels "app.kubernetes.io/name=opensandbox" \
  --overrides='{"spec":{"serviceAccountName":"opensandbox-controller-manager","automountServiceAccountToken":false,"securityContext":{"runAsNonRoot":true,"runAsUser":10001,"seccompProfile":{"type":"RuntimeDefault"}},"containers":[{"name":"'"$controller_probe_pod"'","image":"'"$python_image"'","command":["sleep","300"],"securityContext":{"allowPrivilegeEscalation":false,"capabilities":{"drop":["ALL"]}}}]}}' >/dev/null
kubectl -n opensandbox-system wait --for=condition=Ready "pod/$controller_probe_pod" --timeout=180s >/dev/null
expect_allowed "controller identity to Kubernetes API" \
  kubectl -n opensandbox-system exec "$controller_probe_pod" -- python3 -c "$python_tcp_probe" "$api_server_ip" 443
expect_denied "controller DNS exfiltration" \
  kubectl -n opensandbox-system exec "$controller_probe_pod" -- python3 -c \
    'import socket,sys; socket.getaddrinfo(sys.argv[1],53)' "${run_id}.controller-attacker.test"

echo "==> verify lifecycle-server ServiceAccount least privilege"
can_i() { kubectl auth can-i "$@" --as "$server_as"; }
[ "$(can_i create batchsandboxes.sandbox.opensandbox.io -n "$namespace_a")" = yes ] \
  || fail "server SA cannot create BatchSandboxes in an authorized sandbox namespace"
[ "$(can_i delete pods -n "$namespace_a")" = yes ] \
  || fail "server SA cannot delete Pods in an authorized sandbox namespace"
for tuple in \
  "create pods -n $BEX_WORKSPACE_A" \
  "create pods -n bex-system" \
  "create pods -n opensandbox-system" \
  "create namespaces" \
  "create clusterroles.rbac.authorization.k8s.io" \
  "get secrets -n $namespace_a"; do
  # shellcheck disable=SC2086
  [ "$(can_i $tuple)" = no ] || fail "server SA unexpectedly can $tuple"
done
[ "$(can_i list batchsandboxes.sandbox.opensandbox.io --all-namespaces)" = yes ] \
  || fail "server SA lost its required read-only informer permission"
pass "server SA mutates only provisioned sandbox namespaces and reads no Secrets"

controller_can_i() { kubectl auth can-i "$@" --as "$controller_as"; }
[ "$(controller_can_i create pods -n "$namespace_a")" = yes ] \
  || fail "controller SA cannot reconcile Pods in an authorized sandbox namespace"
[ "$(controller_can_i update batchsandboxes.sandbox.opensandbox.io/status -n "$namespace_a")" = yes ] \
  || fail "controller SA cannot update BatchSandbox status in an authorized sandbox namespace"
for tuple in \
  "create pods -n $BEX_WORKSPACE_A" \
  "create pods -n bex-system" \
  "create pods -n opensandbox-system" \
  "create namespaces" \
  "get secrets -n $namespace_a" \
  "list secrets --all-namespaces"; do
  # shellcheck disable=SC2086
  [ "$(controller_can_i $tuple)" = no ] || fail "controller SA unexpectedly can $tuple"
done
[ "$(controller_can_i list batchsandboxes.sandbox.opensandbox.io --all-namespaces)" = yes ] \
  || fail "controller SA lost required read-only informer permission"
pass "controller SA also has cluster reads plus sandbox-namespace writes only"

echo "==> verify sandbox Pod runtime admission boundary"
if kubectl create --dry-run=server --as "$controller_as" -f - \
  >"$fixture_dir/runc-pod-deny.txt" 2>&1 <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${run_id}-runc-denied
  namespace: $namespace_a
  labels:
    app.bex.co/regime: sandbox
spec:
  automountServiceAccountToken: false
  nodeSelector:
    bex.co/pool: sandbox
  containers:
    - name: probe
      image: busybox:1.36
      command: ["sleep", "60"]
YAML
then
  fail "sandbox Pod admission allowed a controller-created runc Pod"
fi
grep -Eq 'Forbidden|sandbox Pods must retain the gVisor runtime' "$fixture_dir/runc-pod-deny.txt" \
  || fail "runc Pod failed without sandbox runtime-admission evidence"
if kubectl create --dry-run=server --as "$controller_as" -f - \
  >"$fixture_dir/node-name-deny.txt" 2>&1 <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${run_id}-node-name-denied
  namespace: $namespace_a
  labels:
    app.bex.co/regime: sandbox
spec:
  runtimeClassName: gvisor
  automountServiceAccountToken: false
  nodeName: $sandbox_node
  nodeSelector:
    bex.co/pool: sandbox
  containers:
    - name: probe
      image: busybox:1.36
      command: ["sleep", "60"]
YAML
then
  fail "sandbox Pod admission allowed a create-time nodeName scheduler bypass"
fi
grep -Eq 'Forbidden|scheduler-enforced sandbox placement' "$fixture_dir/node-name-deny.txt" \
  || fail "nodeName Pod failed without sandbox placement-admission evidence"
if kubectl create --dry-run=server --as "$controller_as" -f - \
  >"$fixture_dir/wrong-pool-deny.txt" 2>&1 <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${run_id}-wrong-pool-denied
  namespace: $namespace_a
  labels:
    app.bex.co/regime: sandbox
spec:
  runtimeClassName: gvisor
  automountServiceAccountToken: false
  nodeSelector:
    bex.co/pool: platform
  containers:
    - name: probe
      image: busybox:1.36
      command: ["sleep", "60"]
YAML
then
  fail "sandbox Pod admission allowed non-sandbox node placement"
fi
grep -Eq 'Forbidden|scheduler-enforced sandbox placement' "$fixture_dir/wrong-pool-deny.txt" \
  || fail "wrong-pool Pod failed without sandbox placement-admission evidence"
if kubectl create --dry-run=server --as "$controller_as" -f - \
  >"$fixture_dir/token-mount-deny.txt" 2>&1 <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${run_id}-token-mount-denied
  namespace: $namespace_a
  labels:
    app.bex.co/regime: sandbox
spec:
  runtimeClassName: gvisor
  automountServiceAccountToken: true
  nodeSelector:
    bex.co/pool: sandbox
  containers:
    - name: probe
      image: busybox:1.36
      command: ["sleep", "60"]
YAML
then
  fail "sandbox Pod admission allowed automatic ServiceAccount-token mounting"
fi
grep -Eq 'Forbidden|disabled ServiceAccount token' "$fixture_dir/token-mount-deny.txt" \
  || fail "token-mount Pod failed without sandbox runtime-admission evidence"
if kubectl create --dry-run=server --as "$controller_as" -f - \
  >"$fixture_dir/regime-label-deny.txt" 2>&1 <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${run_id}-regime-label-denied
  namespace: $namespace_a
spec:
  runtimeClassName: gvisor
  automountServiceAccountToken: false
  nodeSelector:
    bex.co/pool: sandbox
  containers:
    - name: probe
      image: busybox:1.36
      command: ["sleep", "60"]
YAML
then
  fail "sandbox Pod admission allowed omission of the sandbox regime identity"
fi
grep -Eq 'Forbidden|regime identity' "$fixture_dir/regime-label-deny.txt" \
  || fail "unlabeled Pod failed without sandbox identity-admission evidence"
if kubectl create --dry-run=server --as "$controller_as" -f - \
  >"$fixture_dir/host-path-deny.txt" 2>&1 <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${run_id}-host-path-denied
  namespace: $namespace_a
  labels:
    app.bex.co/regime: sandbox
spec:
  runtimeClassName: gvisor
  automountServiceAccountToken: false
  nodeSelector:
    bex.co/pool: sandbox
  volumes:
    - name: host
      hostPath:
        path: /
  containers:
    - name: probe
      image: busybox:1.36
      command: ["sleep", "60"]
      volumeMounts:
        - name: host
          mountPath: /host
YAML
then
  fail "the sandbox Pod floor allowed a hostPath mount"
fi
grep -Eq 'bex-sandbox-pods.*never a host path' "$fixture_dir/host-path-deny.txt" \
  || fail "hostPath Pod failed without bex-sandbox-pods evidence"
if kubectl create --dry-run=server --as "$controller_as" -f - >/dev/null 2>"$fixture_dir/docker-caps-deny.txt" <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${run_id}-docker-caps-deny
  namespace: $namespace_a
  labels:
    app.bex.co/regime: sandbox
spec:
  runtimeClassName: gvisor
  automountServiceAccountToken: false
  nodeSelector:
    bex.co/pool: sandbox
  containers:
    - name: sandbox
      image: busybox:1.36
      command: ["sleep", "60"]
      securityContext:
        capabilities:
          add: ["SYS_ADMIN", "NET_ADMIN"]
YAML
then
  fail "the sandbox Pod floor allowed Docker's capabilities off the Docker RuntimeClass"
fi
grep -Eq 'bex-sandbox-pods.*SYS_ADMIN and NET_ADMIN only on the sandbox container' "$fixture_dir/docker-caps-deny.txt" \
  || fail "Docker's capabilities off their class failed without bex-sandbox-pods evidence"
kubectl create --dry-run=server --as "$controller_as" -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: ${run_id}-docker-admitted
  namespace: $namespace_a
  labels:
    app.bex.co/regime: sandbox
spec:
  runtimeClassName: gvisor-docker
  automountServiceAccountToken: false
  nodeSelector:
    bex.co/pool: sandbox
  volumes:
    - name: bex-docker-data
      emptyDir: {}
  containers:
    - name: sandbox
      image: busybox:1.36
      command: ["sleep", "60"]
      securityContext:
        capabilities:
          add: ["SYS_ADMIN", "NET_ADMIN"]
      volumeMounts:
        - name: bex-docker-data
          mountPath: /var/lib/docker
YAML
pass "API server rejects sandbox runtime bypass and admits the exact Docker sandbox Pod shape"

echo "==> verify NamespaceReconciler admission boundary"
# RBAC deliberately grants these verbs cluster-wide because tenant namespace
# names are dynamic. The API-server CEL boundary, not this can-i result, must
# prevent their use against platform namespaces.
[ "$(kubectl auth can-i delete namespaces --as "$bex_api_as")" = yes ] \
  || fail "bex-api unexpectedly lost the NamespaceReconciler namespace verb"
if kubectl delete namespace kube-system --dry-run=server --as "$bex_api_as" \
  >"$fixture_dir/admission-deny.txt" 2>&1; then
  fail "bex-api admission boundary allowed deleting kube-system"
fi
grep -Eq 'Forbidden|canonical bex-managed tenant namespaces' "$fixture_dir/admission-deny.txt" \
  || fail "kube-system delete failed without admission-policy evidence"
if kubectl label namespace kube-system app.kubernetes.io/managed-by=bex-controlplane \
  --overwrite --dry-run=server --as "$bex_api_as" \
  >"$fixture_dir/platform-relabel-deny.txt" 2>&1; then
  fail "bex-api admission boundary allowed relabeling kube-system"
fi
grep -Eq 'Forbidden|canonical bex-managed tenant namespaces' "$fixture_dir/platform-relabel-deny.txt" \
  || fail "kube-system relabel failed without admission-policy evidence"

if kubectl create --dry-run=server --as "$bex_api_as" -f - \
  >"$fixture_dir/bind-deny.txt" 2>&1 <<YAML
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: bex-tenant-operator
  namespace: kube-system
  labels:
    app.kubernetes.io/managed-by: bex-controlplane
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: bex-tenant-operator
subjects:
  - kind: ServiceAccount
    name: bex-controller-manager
    namespace: bex-system
YAML
then
  fail "bex-api admission boundary allowed a Secret-bearing bind in kube-system"
fi
grep -Eq 'Forbidden|canonical bex-managed tenant namespaces' "$fixture_dir/bind-deny.txt" \
  || fail "platform RoleBinding failed without admission-policy evidence"

# The same policies must not block the reconciler's exact managed shapes.
kubectl get namespace "$namespace_a" -o json \
  | jq 'del(.metadata.managedFields)' \
  | kubectl replace --dry-run=server --as "$bex_api_as" -f - >/dev/null \
  || fail "admission policy rejected a canonical managed tenant Namespace update"
# A sandbox namespace enforces `privileged` since 2cf196da8d (bex-sandbox-pods
# re-asserts baseline on its pods), so setting it again is no change. The
# policy still pins the rest: an enforce label dropped (the cluster default
# would apply) and audit loosened to privileged must each be refused.
for pss in 'del(.metadata.labels["pod-security.kubernetes.io/enforce"])' \
  '.metadata.labels["pod-security.kubernetes.io/audit"] = "privileged"'; do
  if kubectl get namespace "$namespace_a" -o json \
    | jq "del(.metadata.managedFields) | $pss" \
    | kubectl replace --dry-run=server --as "$bex_api_as" -f - \
      >"$fixture_dir/pss-downgrade-deny.txt" 2>&1; then
    fail "bex-api admission boundary allowed a sandbox Pod Security change ($pss)"
  fi
  grep -Eq 'Forbidden|canonical bex-managed tenant namespaces' "$fixture_dir/pss-downgrade-deny.txt" \
    || fail "a sandbox Pod Security change ($pss) failed without namespace-admission evidence"
done
kubectl -n "$namespace_a" get networkpolicy default-deny -o json \
  | jq 'del(.metadata.managedFields)' \
  | kubectl replace --dry-run=server --as "$bex_api_as" -f - >/dev/null \
  || fail "admission policy rejected the exact sandbox default-deny NetworkPolicy"
if kubectl create --dry-run=server --as "$bex_api_as" -f - \
  >"$fixture_dir/sandbox-network-allow-deny.txt" 2>&1 <<YAML
apiVersion: networking.k8s.io/v1
kind: NetworkPolicy
metadata:
  name: ${run_id}-allow-all
  namespace: $namespace_a
  labels:
    app.kubernetes.io/managed-by: bex-controlplane
spec:
  podSelector: {}
  policyTypes: [Ingress, Egress]
  ingress:
    - {}
  egress:
    - {}
YAML
then
  fail "bex-api admission boundary allowed an arbitrary sandbox NetworkPolicy"
fi
grep -Eq 'Forbidden|sandbox default-deny' "$fixture_dir/sandbox-network-allow-deny.txt" \
  || fail "sandbox NetworkPolicy escalation failed without admission-policy evidence"
kubectl -n "$namespace_a" get rolebinding bex-tenant-sandbox-server -o json \
  | jq 'del(.metadata.managedFields)' \
  | kubectl replace --dry-run=server --as "$bex_api_as" -f - >/dev/null \
  || fail "admission policy rejected the exact sandbox-server RoleBinding"
kubectl -n "$namespace_a" get rolebinding bex-tenant-ssh-gateway -o json \
  | jq 'del(.metadata.managedFields)' \
  | kubectl replace --dry-run=server --as "$bex_api_as" -f - >/dev/null \
  || fail "admission policy rejected the exact sandbox exec-gateway RoleBinding"
kubectl -n "$BEX_WORKSPACE_A" delete rolebinding bex-tenant-operator \
  --dry-run=server --as "$bex_api_as" >/dev/null \
  || fail "admission policy rejected an exact hosting RoleBinding prune"
if kubectl create --dry-run=server --as "$bex_api_as" -f - \
  >"$fixture_dir/sandbox-operator-deny.txt" 2>&1 <<YAML
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata:
  name: bex-tenant-operator
  namespace: $namespace_a
  labels:
    app.kubernetes.io/managed-by: bex-controlplane
roleRef:
  apiGroup: rbac.authorization.k8s.io
  kind: ClusterRole
  name: bex-tenant-operator
subjects:
  - kind: ServiceAccount
    name: bex-controller-manager
    namespace: bex-system
YAML
then
  fail "admission boundary allowed the Secret-bearing operator role in a sandbox namespace"
fi
grep -Eq 'Forbidden|exact regime-specific tenant RoleBindings' "$fixture_dir/sandbox-operator-deny.txt" \
  || fail "sandbox operator RoleBinding failed without regime-policy evidence"
pass "NamespaceReconciler admission denies platform/regime escalation and admits exact tenant projections"

echo "==> require Hubble evidence for the denied flows"
collect_hubble_drops() {
  local node="$1" pod="$2" output="$3" agent_pod
  if command -v hubble >/dev/null 2>&1 \
    && hubble status >/dev/null 2>&1 \
    && hubble observe --from-pod "$namespace_a/$pod" \
      --since "$started_at" --verdict DROPPED --output compact \
      >"$output"; then
    return 0 # Prefer an available relay because it includes cluster-wide flow context.
  fi
  agent_pod="$(kubectl -n kube-system get pods -l k8s-app=cilium \
    --field-selector "spec.nodeName=$node" -o json | jq -er '
      first(.items[] | select(any(.status.conditions[]?; .type == "Ready" and .status == "True")) | .metadata.name)')" \
    || fail "no Ready Cilium agent is running on node $node"
  kubectl -n kube-system exec "$agent_pod" -c cilium-agent -- \
    hubble observe --server unix:///var/run/cilium/hubble.sock \
      --from-pod "$namespace_a/$pod" \
      --since "$started_at" --verdict DROPPED --output compact \
      >"$output" \
    || fail "could not collect local Hubble flows from node $node"
}
collect_hubble_drops "$sandbox_node" "$pod_a" "$fixture_dir/hubble-drops.txt"
[ -s "$fixture_dir/hubble-drops.txt" ] || fail "Hubble reported no dropped workspace-A sandbox flow"
grep -q "$pod_a" "$fixture_dir/hubble-drops.txt" \
  || fail "Hubble drops do not identify the attacker sandbox Pod $pod_a"
collect_hubble_drops "$session_node" "$session_pod" "$fixture_dir/hubble-session-drops.txt"
[ -s "$fixture_dir/hubble-session-drops.txt" ] || fail "Hubble reported no dropped agent-session sandbox flow"
grep -q "$session_pod" "$fixture_dir/hubble-session-drops.txt" \
  || fail "Hubble drops do not identify the agent-session sandbox Pod $session_pod"
grep -q "${run_id}.attacker.test" "$fixture_dir/hubble-session-drops.txt" \
  || fail "Hubble drops do not contain the unique denied DNS-exfiltration query"
pass "Hubble attributes policy drops to the attacker and agent-session sandboxes"

# Sandbox groups, continued (w22/m311). Over REST only, after every cluster probe
# above, so the extra sandboxes cannot disturb them.
echo "==> sandbox groups: placement, list filter, concurrency limit (429), cross-workspace isolation"
jq -e --arg g "$group_default_id" '.sandboxGroupId == $g' "$fixture_dir/get-own.json" >/dev/null \
  || fail "a sandbox created with no group is not in the workspace's default group $group_default_id: $(head -c 400 "$fixture_dir/get-own.json")"
group_x1_id="$(create_sandbox "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$fixture_dir/group-x1.json" '{"type":"deny-all"}' "\"sandboxGroupId\":\"$group_limit_id\"")"
jq -e --arg g "$group_limit_id" '.sandboxGroupId == $g' "$fixture_dir/group-x1.json" >/dev/null \
  || fail "a sandbox created with sandboxGroupId $group_limit_id answered another group: $(head -c 400 "$fixture_dir/group-x1.json")"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$group_x1_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x1-get.json"
jq -e --arg g "$group_limit_id" '.sandboxGroupId == $g' "$fixture_dir/group-x1-get.json" >/dev/null \
  || fail "a read of the grouped sandbox lost its group"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes?ownerId=$BEX_WORKSPACE_A&sandboxGroupId=$group_limit_id&limit=100" "$fixture_dir/list-group-limit.json"
jq -e --arg x1 "$group_x1_id" --arg g "$group_limit_id" '
  ([.[].sandbox.id] == [$x1]) and all(.[]; .sandbox.sandboxGroupId == $g)' "$fixture_dir/list-group-limit.json" >/dev/null \
  || fail "the group filter did not return exactly the sandbox created in that group: $(head -c 600 "$fixture_dir/list-group-limit.json")"
# Read as the workspace admin: B is member-b's, and owner-a, an ordinary member,
# lists only its own sandboxes (the owner boundary asserted above).
expect_status 200 "$fixture_dir/admin-a.curl" GET "/v1/sandboxes?ownerId=$BEX_WORKSPACE_A&sandboxGroupId=$group_default_id&limit=100" "$fixture_dir/list-group-default.json"
jq -e --arg x1 "$group_x1_id" --arg g "$group_default_id" --arg a "$sandbox_a_id" --arg b "$sandbox_b_id" --arg d "$sandbox_d_id" --arg e "$sandbox_e_id" '
  ([.[].sandbox.id] as $ids
   | ($ids | index($a)) != null and ($ids | index($b)) != null and ($ids | index($d)) != null and ($ids | index($e)) != null
     and ($ids | index($x1)) == null)
  and all(.[]; .sandbox.sandboxGroupId == $g)' "$fixture_dir/list-group-default.json" >/dev/null \
  || fail "the default group's filter is not exactly the sandboxes created without a group: $(head -c 600 "$fixture_dir/list-group-default.json")"
expect_status 400 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes?ownerId=$BEX_WORKSPACE_A&sandboxGroupId=nope" "$fixture_dir/list-group-malformed.json"
expect_code "a malformed sandboxGroupId filter" "$fixture_dir/list-group-malformed.json" invalid_sandbox_group_id
pass "sandboxes are placed in, read with, and filtered by their group"

# Only a workspace Admin updates a group, as Render's SDK references say of
# updateGroup (w2/143): owner-a, an ordinary member, is refused and changes
# nothing, so the workspace admin sends the updates below.
expect_status 403 "$fixture_dir/owner-a.curl" PATCH "/v1/sandbox-groups/$group_limit_id" "$fixture_dir/group-patch-member.json" \
  --header 'Content-Type: application/json' --data '{"concurrencyLimit":1000}'
# A limit above the workspace's per-group number (Pro's 5,000, w41/002) is
# capped, not refused; one below 1 is refused by name.
expect_status 200 "$fixture_dir/admin-a.curl" PATCH "/v1/sandbox-groups/$group_limit_id" "$fixture_dir/group-patch-cap.json" \
  --header 'Content-Type: application/json' --data '{"concurrencyLimit":20000}'
jq -e '.concurrencyLimit == 5000' "$fixture_dir/group-patch-cap.json" >/dev/null \
  || fail "a limit of 20000 was not capped to Pro's 5000: $(head -c 400 "$fixture_dir/group-patch-cap.json")"
expect_status 400 "$fixture_dir/admin-a.curl" PATCH "/v1/sandbox-groups/$group_limit_id" "$fixture_dir/group-patch-zero.json" \
  --header 'Content-Type: application/json' --data '{"concurrencyLimit":0}'
expect_message "a concurrencyLimit of 0" "$fixture_dir/group-patch-zero.json" 'concurrencyLimit'
expect_status 200 "$fixture_dir/admin-a.curl" PATCH "/v1/sandbox-groups/$group_limit_id" "$fixture_dir/group-patch-one.json" \
  --header 'Content-Type: application/json' --data '{"concurrencyLimit":1}'
jq -e --arg g "$group_limit_id" '.id == $g and .concurrencyLimit == 1' "$fixture_dir/group-patch-one.json" >/dev/null \
  || fail "PATCH concurrencyLimit=1 did not answer the group with limit 1: $(head -c 400 "$fixture_dir/group-patch-one.json")"
# The group's one slot is taken by sandbox X1: a second create in it is refused
# with 429, and nothing is started.
refused_status="$(api_call "$fixture_dir/owner-a.curl" POST "/v1/sandboxes" "$fixture_dir/group-x2.json" \
  --header 'Content-Type: application/json' \
  --data "{\"ownerId\":\"$BEX_WORKSPACE_A\",\"plan\":\"starter\",\"networkPolicy\":{\"type\":\"deny-all\"},\"sandboxGroupId\":\"$group_limit_id\"}")"
if [ "$refused_status" != 429 ]; then
  if [[ "$refused_status" =~ ^2 ]] && jq -e '.id' "$fixture_dir/group-x2.json" >/dev/null 2>&1; then
    group_x2_id="$(jq -r '.id' "$fixture_dir/group-x2.json")"
  fi
  fail "a create in a group at its concurrencyLimit returned $refused_status, want 429: $(head -c 300 "$fixture_dir/group-x2.json")"
fi
expect_message "a create in a group at its concurrencyLimit" "$fixture_dir/group-x2.json" '^sandbox group ".*" is at its concurrency limit'
jq -e --arg g "$group_limit_id" '.params.sandboxGroupId == $g and .params.concurrencyLimit == 1 and .params.active == 1' "$fixture_dir/group-x2.json" >/dev/null \
  || fail "the 429 does not name the group, its limit of 1 and its 1 active sandbox: $(head -c 400 "$fixture_dir/group-x2.json")"
# Another group still admits a create while this one is full.
group_y_id="$(create_sandbox "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$fixture_dir/group-y.json" '{"type":"deny-all"}' "\"sandboxGroupId\":\"$group_default_id\"")"
jq -e --arg g "$group_default_id" '.sandboxGroupId == $g' "$fixture_dir/group-y.json" >/dev/null \
  || fail "a create in the default group while another group was full answered another group: $(head -c 400 "$fixture_dir/group-y.json")"
# Terminating X1 frees the slot.
expect_status 204 "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$group_x1_id/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x1-terminate.json"
group_x3_id="$(create_sandbox_when_room "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$fixture_dir/group-x3.json" '{"type":"deny-all"}' "\"sandboxGroupId\":\"$group_limit_id\"")"
jq -e --arg g "$group_limit_id" '.sandboxGroupId == $g' "$fixture_dir/group-x3.json" >/dev/null \
  || fail "the create after the slot was freed answered another group: $(head -c 400 "$fixture_dir/group-x3.json")"
pass "a group at its concurrencyLimit answers 429 while another admits, and terminating a sandbox frees its slot"

# A suspended sandbox does not count against its group, so a create can take the
# slot; the resume that would exceed the limit is then refused with the same 429
# and leaves the sandbox suspended (w22/m311, Render's limit holds on resume too).
# Render's suspend answers 202 and the sandbox reaches suspended afterwards
# (w4/m596 replaced bex's own /pause, 204, with it).
echo "==> sandbox groups: a resume into a full group answers 429"
# Since w22/m791, create answers 201 creating asynchronously; wait for X3 to
# reach running before suspending it (suspend on creating answers 409).
for _ in $(seq 1 30); do
  expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$group_x3_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x3-ready.json"
  case "$(jq -r '.status' "$fixture_dir/group-x3-ready.json")" in
    running | errored | terminated) break ;;
  esac
  sleep 2
done
[ "$(jq -r '.status' "$fixture_dir/group-x3-ready.json")" = running ] \
  || fail "sandbox X3 never reached running before suspend: $(jq -c '{status}' "$fixture_dir/group-x3-ready.json")"
expect_status 202 "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$group_x3_id/suspend?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x3-suspend.json"
for _ in $(seq 1 30); do
  expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$group_x3_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x3-get.json"
  [ "$(jq -r '.status' "$fixture_dir/group-x3-get.json")" = suspended ] && break
  sleep 5
done
[ "$(jq -r '.status' "$fixture_dir/group-x3-get.json")" = suspended ] \
  || fail "sandbox X3 never reached suspended after a suspend: $(jq -c '{status}' "$fixture_dir/group-x3-get.json")"
group_x4_id="$(create_sandbox_when_room "$fixture_dir/owner-a.curl" "$BEX_WORKSPACE_A" "$fixture_dir/group-x4.json" '{"type":"deny-all"}' "\"sandboxGroupId\":\"$group_limit_id\"")"
resume_status="$(api_call "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$group_x3_id/resume?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x3-resume-full.json")"
[ "$resume_status" = 429 ] \
  || fail "a resume into a group at its concurrencyLimit returned $resume_status, want 429: $(head -c 300 "$fixture_dir/group-x3-resume-full.json")"
expect_message "a resume into a group at its concurrencyLimit" "$fixture_dir/group-x3-resume-full.json" '^sandbox group ".*" is at its concurrency limit'
jq -e --arg g "$group_limit_id" '.params.sandboxGroupId == $g and .params.concurrencyLimit == 1 and .params.active == 1' "$fixture_dir/group-x3-resume-full.json" >/dev/null \
  || fail "the resume's 429 does not name the group, its limit of 1 and its 1 active sandbox: $(head -c 400 "$fixture_dir/group-x3-resume-full.json")"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$group_x3_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x3-get-after-429.json"
[ "$(jq -r '.status' "$fixture_dir/group-x3-get-after-429.json")" = suspended ] \
  || fail "the refused resume changed sandbox X3: $(jq -c '{status}' "$fixture_dir/group-x3-get-after-429.json")"
# Terminating X4 frees the slot: the resume is admitted. A terminated sandbox can
# still be listed for a moment, so a 429 is retried for up to a minute.
expect_status 204 "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$group_x4_id/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x4-terminate.json"
for _ in $(seq 1 12); do
  resume_status="$(api_call "$fixture_dir/owner-a.curl" POST "/v1/sandboxes/$group_x3_id/resume?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/group-x3-resume-room.json")"
  [ "$resume_status" = 429 ] || break
  sleep 5
done
[ "$resume_status" = 204 ] \
  || fail "a resume after the slot was freed returned $resume_status, want 204: $(head -c 300 "$fixture_dir/group-x3-resume-room.json")"
pass "a resume into a group at its concurrencyLimit answers 429 and leaves the sandbox suspended, and is admitted once a slot is free"

# Workspace B's principal reaches none of workspace A's groups: the answer is the
# one it gets for an id that does not exist.
unknown_group="sbg-00000000000000000000"
n=0
for target in "$group_limit_id" "$unknown_group"; do
  n=$((n + 1))
  expect_status 404 "$fixture_dir/owner-c.curl" GET "/v1/sandbox-groups/$target" "$fixture_dir/xws-group-get-$n.json"
  expect_message "a cross-workspace group retrieve ($target)" "$fixture_dir/xws-group-get-$n.json" '^sandbox group not found$'
  # Only an Admin updates a group (w2/143), and owner-c is a Developer of
  # workspace B, so its update is refused before any lookup: 403 for A's
  # group as for an id that names none, compared after the loop.
  expect_status 403 "$fixture_dir/owner-c.curl" PATCH "/v1/sandbox-groups/$target" "$fixture_dir/xws-group-patch-$n.json" \
    --header 'Content-Type: application/json' --data '{"concurrencyLimit":1000}'
  leak_status="$(api_call "$fixture_dir/owner-c.curl" POST "/v1/sandboxes" "$fixture_dir/xws-group-create-$n.json" \
    --header 'Content-Type: application/json' \
    --data "{\"ownerId\":\"$BEX_WORKSPACE_B\",\"plan\":\"starter\",\"networkPolicy\":{\"type\":\"deny-all\"},\"sandboxGroupId\":\"$target\"}")"
  if [ "$leak_status" != 404 ]; then
    if [[ "$leak_status" =~ ^2 ]] && jq -e '.id' "$fixture_dir/xws-group-create-$n.json" >/dev/null 2>&1; then
      group_leak_id="$(jq -r '.id' "$fixture_dir/xws-group-create-$n.json")"
    fi
    fail "a create in workspace B naming group $target returned $leak_status, want 404"
  fi
  expect_message "a cross-workspace create in group $target" "$fixture_dir/xws-group-create-$n.json" '^sandbox group not found$'
  expect_status 404 "$fixture_dir/owner-c.curl" GET "/v1/sandboxes?ownerId=$BEX_WORKSPACE_B&sandboxGroupId=$target" "$fixture_dir/xws-group-list-$n.json"
  expect_message "a cross-workspace list filtered by group $target" "$fixture_dir/xws-group-list-$n.json" '^sandbox group not found$'
done
cmp -s <(jq -S '{id, message}' "$fixture_dir/xws-group-patch-1.json") <(jq -S '{id, message}' "$fixture_dir/xws-group-patch-2.json") \
  || fail "a cross-workspace group update answered A's group unlike an id that names none: $(head -c 300 "$fixture_dir/xws-group-patch-1.json") vs $(head -c 300 "$fixture_dir/xws-group-patch-2.json")"
expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandbox-groups/$group_limit_id" "$fixture_dir/group-after-xws.json"
jq -e '.concurrencyLimit == 1' "$fixture_dir/group-after-xws.json" >/dev/null \
  || fail "a principal of another workspace changed workspace A's group: $(head -c 400 "$fixture_dir/group-after-xws.json")"
expect_status 200 "$fixture_dir/owner-c.curl" GET "/v1/sandbox-groups?ownerId=$BEX_WORKSPACE_B" "$fixture_dir/groups-b.json"
jq -e --arg first "$group_first_id" --arg limit "$group_limit_id" '
  ([.[].sandboxGroup.id] | index($first)) == null and ([.[].sandboxGroup.id] | index($limit)) == null' "$fixture_dir/groups-b.json" >/dev/null \
  || fail "workspace B lists workspace A's groups: $(head -c 600 "$fixture_dir/groups-b.json")"
pass "another workspace's principal gets the same answer for A's group as for none: sandbox group not found on retrieve, create and list, a Developer's 403 on update, and changes nothing"

echo "==> a token mint against a suspended sandbox answers at once (w32/m299)"
for _ in $(seq 1 60); do
  expect_status 200 "$fixture_dir/owner-a.curl" GET "/v1/sandboxes/$sandbox_e_id?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/sandbox-e-get.json"
  [ "$(jq -r '.status' "$fixture_dir/sandbox-e-get.json")" = suspended ] && break
  sleep 10
done
[ "$(jq -r '.status' "$fixture_dir/sandbox-e-get.json")" = suspended ] \
  || fail "sandbox E (idleTimeoutSeconds 300) never suspended: $(jq -c '{status, idleTimeoutSeconds}' "$fixture_dir/sandbox-e-get.json")"
mint_seconds="$(curl --config "$fixture_dir/owner-a.curl" --silent --show-error --request POST \
  --header 'Content-Type: application/json' --data '{"command":"printf resumed"}' \
  --output "$fixture_dir/sandbox-e.mint" --write-out '%{http_code} %{time_total}' \
  "$api_url/v1/sandboxes/$sandbox_e_id/runs/stream/token?ownerId=$BEX_WORKSPACE_A")"
[ "${mint_seconds%% *}" = 201 ] || fail "mint against suspended sandbox E returned ${mint_seconds%% *}"
awk -v t="${mint_seconds#* }" 'BEGIN { exit !(t < 5) }' \
  || fail "mint against suspended sandbox E took ${mint_seconds#* }s, over the Render SDK's 5 s timeout"
write_auth_config "$(jq -er '.token' "$fixture_dir/sandbox-e.mint")" "$fixture_dir/sandbox-e.curl"
curl --config "$fixture_dir/sandbox-e.curl" --silent --show-error --fail-with-body --max-time 300 \
  --request POST --header 'Accept: text/event-stream' --header 'Content-Type: application/json' \
  --data '{"command":"printf resumed"}' --output "$fixture_dir/sandbox-e.sse" "$(jq -er '.uri' "$fixture_dir/sandbox-e.mint")" \
  || fail "exec in resuming sandbox E failed: $(head -c 300 "$fixture_dir/sandbox-e.sse" 2>/dev/null)"
grep -q '"data":"resumed"' "$fixture_dir/sandbox-e.sse" && grep -q '"exit_code":0' "$fixture_dir/sandbox-e.sse" \
  || fail "exec in resuming sandbox E did not complete: $(head -c 600 "$fixture_dir/sandbox-e.sse")"
pass "a mint against a suspended sandbox answers in ${mint_seconds#* }s and its exec completes after the resume"

echo "PASS: sandbox isolation, ownership, ingress, egress, and RBAC matrix"
