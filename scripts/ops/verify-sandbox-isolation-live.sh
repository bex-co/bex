#!/usr/bin/env bash
set -euo pipefail

# Provision disposable production-equivalent principals/workspaces for the
# w3/m35 adversarial sandbox verifier, run the verifier, then remove every
# credential, authorization tuple, workspace, and local secret file.
#
# The core verifier intentionally accepts pre-provisioned bearer tokens. This
# wrapper creates four distinct machine principals through the real Hydra,
# tenant store, and OpenFGA paths so the owner/member/admin/cross-workspace
# matrix can be repeated without keeping long-lived test users or credentials.
#
# Required:
#   BEX_LIVE_VERIFY=1
#   BEX_API_URL=https://api.example.com
#   KUBECONFIG=/path/to/app-cluster-admin.kubeconfig
#   BEX_SESSION_POLICIES="$(bash scripts/session-egress-policies.sh)"
#                                  (not with BEX_VERIFY_PROBE)
#
# Optional after deploying w3/m37:
#   BEX_VERIFY_AGENT_DRIVER=1
#   BEX_VERIFY_AGENT_RETENTION=1   (with the line above: a stopped turn keeps
#                                   its disk, ADR047 D12, w22/m413)
#
# Optional: run another probe against the same disposable fixtures instead of the
# adversarial matrix (sandbox-measure.yml runs the measurement legs this way,
# w22/m313, w22/m314, w22/m321, w22/002, w22/008):
#   BEX_VERIFY_PROBE=scripts/ops/measure-sandbox-kubelet.sh
#
# Optional: BEX_VERIFY_SHARED_USER_KEYS=1 makes workspace A's owner one user
# with two API keys (both stamped with the same creator, as POST /v1/api-keys
# stamps a key with the user who made it) and passes the second key's token as
# BEX_WS_A_OWNER_SECOND_TOKEN. The rate leg needs it: Render's sandbox rate
# limits are per user, shared across that user's API keys (w22/m443).
#
# Cluster defaults can be overridden for non-production installations:
#   BEX_AUTH_NAMESPACE=auth
#   BEX_API_NAMESPACE=bex-system
#   BEX_OPENFGA_TOKEN_SECRET=bex-openfga
#   BEX_OPENFGA_TOKEN_KEY=token
#
# Before it provisions, the wrapper removes what an earlier run left behind:
# m35-* Hydra clients and m35-a-/m35-b- workspaces older than
#   BEX_VERIFY_STALE_FIXTURE_SECONDS=21600
# (six hours, longer than any GitHub-hosted job can run), w9/119, and the probe
# pods that are past their own deadline.
#
# Workspaces are created and deleted through bex-api's control-plane listener
# (:8091, behind the bex-control-plane bearer): POST /v1/tenants and the
# operators' POST /internal/workspace-delete, which runs deleteWorkspace's
# teardown. The public deleteWorkspace refuses this wrapper's client_credentials
# bootstrap since w33/m975 (w22/089).

# Exit: the probe's own code (scripts/ops/lib/verify-outcome.sh for the isolation
# legs). Before the probe starts no boundary is tried, so every failure here is 2,
# broken.

cd "$(dirname "$0")/../.."
# shellcheck source=scripts/ops/lib/verify-outcome.sh
. scripts/ops/lib/verify-outcome.sh
. scripts/ops/lib/require-bash.sh
require_bash 4
# shellcheck source=scripts/ops/lib/port-forward.sh
. scripts/ops/lib/port-forward.sh

[ "${BEX_LIVE_VERIFY:-0}" = 1 ] || {
  echo "error: set BEX_LIVE_VERIFY=1 to authorize disposable live verification fixtures" >&2
  exit 2
}
[ -n "${BEX_API_URL:-}" ] || broken "set BEX_API_URL to the bex-api origin"
[ -n "${KUBECONFIG:-}" ] || broken "set KUBECONFIG to the target app-cluster kubeconfig"
[ -n "${BEX_VERIFY_PROBE:-}${BEX_SESSION_POLICIES:-}" ] || {
  echo "error: set BEX_SESSION_POLICIES to what scripts/session-egress-policies.sh prints" >&2
  exit 2
}

for command in bash base64 curl jq kubectl openssl python3; do
  command -v "$command" >/dev/null || {
    echo "error: missing required command: $command" >&2
    exit 2
  }
done

auth_namespace="${BEX_AUTH_NAMESPACE:-auth}"
api_namespace="${BEX_API_NAMESPACE:-bex-system}"
fga_secret="${BEX_OPENFGA_TOKEN_SECRET:-bex-openfga}"
fga_secret_key="${BEX_OPENFGA_TOKEN_KEY:-token}"
api_url="${BEX_API_URL%/}"
stale_after="${BEX_VERIFY_STALE_FIXTURE_SECONDS:-21600}"
[[ "$stale_after" =~ ^[0-9]+$ ]] || {
  echo "error: BEX_VERIFY_STALE_FIXTURE_SECONDS must be a whole number of seconds" >&2
  exit 2
}
run_id="$(date -u +%Y%m%d%H%M%S)-$$"
workspace_name_a="m35-a-$(date -u +%m%d%H%M%S)-$((BASHPID % 10000))"
workspace_name_b="m35-b-$(date -u +%m%d%H%M%S)-$((BASHPID % 10000))"
bootstrap_client="m35-bootstrap-$run_id"
bootstrap_secret="$(openssl rand -hex 32)"
fixture_dir="$(mktemp -d)"
verify_outcome_file="$fixture_dir/outcome"
umask 077

cp_port=""
cp_log=""
bootstrap_created=false
workspace_a=""
workspace_b=""
key_owner_a=""
key_owner_a2=""
shared_user=""
key_member_b=""
key_admin_a=""
key_owner_b=""

# The private auth services, through this run's own port-forwards, set once up.
hydra_public=""
hydra_admin=""
openfga=""

fga_call() {
  local method="$1" path="$2" output="$3"
  shift 3
  curl --config "$fixture_dir/openfga.curl" --silent --show-error \
    --request "$method" --output "$output" --write-out '%{http_code}' \
    "$openfga$path" "$@"
}

token_for() {
  local client_id="$1" client_secret="$2" label="$3"
  local form="$fixture_dir/token-$label.form" output="$fixture_dir/token-$label.json" code
  printf 'grant_type=client_credentials&client_id=%s&client_secret=%s' \
    "$client_id" "$client_secret" >"$form"
  code="$(curl --silent --show-error --output "$output" --write-out '%{http_code}' \
    --header 'Content-Type: application/x-www-form-urlencoded' \
    --data-binary "@$form" "$hydra_public/oauth2/token")"
  [ "$code" = 200 ] || broken "Hydra token exchange for $label returned HTTP $code"
  jq -er '.access_token' "$output"
}

# Mint a disposable workspace principal the same way CreateAPIKey does
# (Hydra client + tenant_members row + OpenFGA membership), without calling
# POST /v1/api-keys — AuthorizeMintClass refuses client_credentials callers
# (codex round-7 F3), and this wrapper's bootstrap is exactly that class.
# relation is the OpenFGA workspace relation / tenant_members.role
# (developer for ordinary members, admin for the elevated principal).
# creator, when given, is stamped as the key's bex.co/created-by: since w9/m481
# an API key is never allowed what its creator is not, and a key with no creator
# never acts above a Developer, so the elevated principal names the bootstrap
# client, an admin of every disposable workspace, as the person behind it.
# The rate leg's two owner keys name one shared user (w22/m443).
create_bound_principal() {
  local workspace="$1" name="$2" relation="$3" output="$4" creator="${5:-}"
  local client_id client_secret client_body code
  case "$relation" in developer | admin) ;; *)
    broken "create_bound_principal: relation must be developer or admin, got $relation"
    ;;
  esac
  client_id="m35-$(openssl rand -hex 10)"
  client_secret="$(openssl rand -hex 32)"
  client_body="$fixture_dir/hydra-$client_id.json"
  jq -Rnc --arg id "$client_id" --arg name "$name" --arg creator "$creator" \
    '{client_id:$id,client_name:$name,client_secret:input,
      grant_types:["client_credentials"],token_endpoint_auth_method:"client_secret_post",
      metadata:({"bex.co/api-key":true} + (if $creator == "" then {} else {"bex.co/created-by":$creator} end))}' >"$client_body" <<<"$client_secret"
  code="$(curl --silent --show-error --output "$fixture_dir/hydra-create-$client_id.json" \
    --write-out '%{http_code}' --request POST --header 'Content-Type: application/json' \
    --data-binary "@$client_body" "$hydra_admin/admin/clients")"
  [ "$code" = 201 ] || broken "creating Hydra client for $name returned HTTP $code"

  bind_subject "$workspace" "$client_id" "$relation" "$name"
  jq -Rnc --arg id "$client_id" '{id:$id,secret:input}' >"$output" <<<"$client_secret"
}

db_primary() {
  kubectl -n "$api_namespace" get clusters.postgresql.cnpg.io bex-db \
    -o jsonpath='{.status.currentPrimary}' 2>/dev/null
}

# bind_subject gives one subject a role in one workspace in BindClient's shape:
# its only tenant_members row, then the matching OpenFGA tuple.
bind_subject() {
  local workspace="$1" subject="$2" relation="$3" name="$4" primary grant_body code
  primary="$(db_primary)"
  [ -n "$primary" ] || broken "bex-db has no primary for binding $name"
  kubectl -n "$api_namespace" exec -i "$primary" -c postgres -- \
    psql -X -q -v ON_ERROR_STOP=1 -U postgres -d bex \
    -v client="$subject" -v tenant="$workspace" -v role="$relation" <<'SQL' >/dev/null \
    || broken "binding $name into tenant_members failed"
DELETE FROM tenant_members WHERE subject = :'client';
INSERT INTO tenant_members (tenant_id, subject, role)
VALUES (:'tenant', :'client', :'role');
SQL

  grant_body="$(jq -nc --arg user "user:$subject" --arg rel "$relation" --arg ws "workspace:$workspace" \
    '{writes:{tuple_keys:[{user:$user,relation:$rel,object:$ws}]}}')"
  code="$(fga_call POST "/stores/$store_id/write" "$fixture_dir/fga-bind-$subject.json" \
    --header 'Content-Type: application/json' --data-binary "$grant_body")"
  [ "$code" = 200 ] || broken "granting $relation on $workspace for $name returned HTTP $code"
}

# delete_workspace tears one fixture workspace down through the operators'
# workspace delete, deleteWorkspace's own teardown: it revokes the people's
# tuples, runs the sandbox, billing and secret purgers, and cascades the rows.
# A 404 is a workspace already gone. It runs from the cleanup trap and the stale
# sweep, so it reports a failure and returns (w9/119).
delete_workspace() {
  local id="$1" name="$2" code
  [ -n "$id" ] || return 0
  code="$(jq -nc --arg id "$id" --arg confirmation "sudo delete workspace $name" \
    '{workspace:$id,confirmation:$confirmation}' \
    | curl --silent --config "$fixture_dir/cp.curl" --output "$fixture_dir/delete-workspace-$id.json" \
      --write-out '%{http_code}' --request POST --header 'Content-Type: application/json' \
      --data-binary @- "http://127.0.0.1:${cp_port:-0}/internal/workspace-delete" 2>/dev/null)"
  case "$code" in 204 | 404) return 0 ;; esac
  echo "WARNING: deleting fixture workspace $id ($name) returned HTTP ${code:-none}; the next run's stale sweep retries it" >&2
  return 1
}

# remove_subjects deletes each fixture principal's Hydra client and every
# OpenFGA tuple that names it. deleteWorkspace revokes only the people in a
# workspace (ListTenantMembers reads kind='user'), never its API keys, and an
# older run's bootstrap also holds a grant on workspace:default, outside every
# fixture workspace.
# Its callers, the cleanup trap and the sweep, run it with errexit off.
remove_subjects() {
  local subject code object_type read_body continuation tuple delete_body
  for subject in "$@"; do
    [ -n "$subject" ] || continue
    code="$(curl --silent --output /dev/null --write-out '%{http_code}' \
      --request DELETE "$hydra_admin/admin/clients/$subject" 2>/dev/null)"
    case "$code" in 204 | 404) ;; *)
      echo "WARNING: deleting Hydra client $subject returned HTTP ${code:-none}; the next run's stale sweep retries it" >&2
      ;;
    esac
    [ -n "${store_id:-}" ] || continue
    for object_type in workspace org; do
      continuation=""
      while :; do
        read_body="$(jq -nc --arg user "user:$subject" --arg object "$object_type:" --arg token "$continuation" \
          '{tuple_key:{user:$user,object:$object},page_size:100}
            + (if $token == "" then {} else {continuation_token:$token} end)')"
        code="$(fga_call POST "/stores/$store_id/read" "$fixture_dir/fga-read.json" \
          --header 'Content-Type: application/json' --data-binary "$read_body" 2>/dev/null)"
        if [ "$code" != 200 ]; then
          echo "WARNING: reading the $object_type tuples of $subject returned HTTP ${code:-none}" >&2
          break
        fi
        while IFS= read -r tuple; do
          [ -n "$tuple" ] || continue
          delete_body="$(jq -nc --argjson key "$tuple" '{deletes:{tuple_keys:[$key]}}')"
          code="$(fga_call POST "/stores/$store_id/write" "$fixture_dir/fga-delete.json" \
            --header 'Content-Type: application/json' --data-binary "$delete_body" 2>/dev/null)"
          [ "$code" = 200 ] \
            || echo "WARNING: deleting tuple $tuple returned HTTP ${code:-none}" >&2
        done < <(jq -c '.tuples[]?.key | {user,relation,object}' "$fixture_dir/fga-read.json")
        continuation="$(jq -r '.continuation_token // ""' "$fixture_dir/fga-read.json")"
        [ -n "$continuation" ] || break
      done
    done
  done
}

# sweep_stale_fixtures removes what an earlier run left behind (w9/119): a
# killed runner, or a cleanup that failed, leaves live credentials nothing else
# ever deletes. Only what this script mints qualifies: Hydra clients m35-* named m35*, and workspaces
# m35-a-/m35-b-<10 digits>-<n> with a tea- id and no member but m35-* principals.
# Each must be older than stale_after, longer than any run lives, so a
# concurrent run's fixtures are never touched. Each stale workspace goes through
# delete_workspace, like this run's own.
# The body is a subshell with errexit off: a failure warns and the sweep goes
# on, because a leftover is a hygiene problem, not an isolation failure, and the
# next run retries it.
sweep_stale_fixtures() (
  set +e
  local cutoff url headers next pages=0 primary rows workspace name clients=() workspaces=()
  cutoff=$(($(date -u +%s) - stale_after))

  url="$hydra_admin/admin/clients?page_size=500"
  headers="$fixture_dir/hydra-clients.headers"
  : >"$fixture_dir/hydra-clients.jsonl"
  while [ -n "$url" ] && [ "$pages" -lt 100 ]; do
    pages=$((pages + 1))
    if ! curl --silent --show-error --fail --dump-header "$headers" --output "$fixture_dir/hydra-page.json" "$url" \
      || ! jq -c '.[]' "$fixture_dir/hydra-page.json" >>"$fixture_dir/hydra-clients.jsonl"; then
      echo "WARNING: listing Hydra clients failed; skipping the stale-fixture sweep" >&2
      return 0
    fi
    next="$(tr -d '\r' <"$headers" | grep -i '^link:' | tr ',' '\n' | grep 'rel="next"' \
      | sed -n 's/.*<\([^>]*\)>.*/\1/p' | head -1)"
    case "$next" in
      "") url="" ;;
      http://* | https://*) url="$hydra_admin/${next#*://*/}" ;;
      *) url="$hydra_admin/${next#/}" ;;
    esac
  done
  mapfile -t clients < <(jq -r --arg self "$bootstrap_client" --argjson cutoff "$cutoff" '
    select((.client_id // "") | test("^m35-[0-9a-z-]+$"))
    | select(.client_id != $self and ((.client_name // "") | startswith("m35")))
    | select((try ((.created_at // "") | sub("\\.[0-9]+"; "") | sub("\\+00:00$"; "Z") | fromdateiso8601)
              catch null) as $at | $at != null and $at < $cutoff)
    | .client_id' "$fixture_dir/hydra-clients.jsonl")

  primary="$(db_primary)"
  if [ -z "$primary" ]; then
    echo "WARNING: bex-db has no primary; stale fixture workspaces are not swept this run" >&2
  elif rows="$(kubectl -n "$api_namespace" exec -i "$primary" -c postgres -- \
    psql -X -q -At -F ' ' -v ON_ERROR_STOP=1 -U postgres -d bex -v stale="$stale_after" <<'SQL'
SELECT t.id, COALESCE(NULLIF(t.display_name, ''), t.name)
FROM tenants t
WHERE t.name ~ '^m35-[ab]-[0-9]{10}-[0-9]+$'
  AND t.id ~ '^tea-[0-9a-v]{20}$'
  AND t.created_at < now() - make_interval(secs => :stale)
  AND NOT EXISTS (SELECT 1 FROM tenant_members m
                  WHERE m.tenant_id = t.id AND m.subject NOT LIKE 'm35-%')
ORDER BY t.created_at;
SQL
  )"; then
    [ -z "$rows" ] || mapfile -t workspaces <<<"$rows"
  else
    echo "WARNING: listing stale fixture workspaces failed" >&2
  fi

  if [ "${#clients[@]}" -eq 0 ] && [ "${#workspaces[@]}" -eq 0 ]; then
    echo "    none older than ${stale_after}s"
    return 0
  fi
  for workspace in "${workspaces[@]}"; do
    name="${workspace#* }"
    workspace="${workspace%% *}"
    echo "    workspace $workspace ($name)"
    delete_workspace "$workspace" "$name"
  done
  for name in "${clients[@]}"; do
    echo "    Hydra client $name"
  done
  remove_subjects "${clients[@]}"
  return 0
)

# sweep_stale_probe_pods deletes the probe pods a killed run left in the platform
# namespaces. verify-sandbox-isolation.sh gives each a deadline longer than any run,
# so one that is past it belongs to no run. Like the sweep above it only warns.
sweep_stale_probe_pods() {
  local namespace pods pod
  for namespace in bex-system traefik opensandbox-system; do
    if ! pods="$(kubectl -n "$namespace" get pods -o json | jq -r '
      .items[] | select(.metadata.name | test("^m35-[0-9]{14}-[0-9]+-"))
      | select(now - (.metadata.creationTimestamp | fromdateiso8601) > (.spec.activeDeadlineSeconds // 3600))
      | .metadata.name')"; then
      echo "WARNING: listing the probe pods in $namespace failed" >&2
      continue
    fi
    for pod in $pods; do
      echo "    probe pod $namespace/$pod"
      kubectl -n "$namespace" delete pod "$pod" --ignore-not-found --wait=false >/dev/null \
        || echo "WARNING: deleting the probe pod $namespace/$pod failed; the next run's sweep retries it" >&2
    done
  done
}

cleanup() {
  trap '' HUP INT TERM # a second signal would end this, or what it runs
  set +e
  # The workspaces go through the control-plane bearer, which no leg outlives.
  delete_workspace "$workspace_a" "$workspace_name_a"
  delete_workspace "$workspace_b" "$workspace_name_b"

  remove_subjects "$key_owner_a" "$key_owner_a2" "$shared_user" "$key_member_b" "$key_admin_a" "$key_owner_b"
  if [ "$bootstrap_created" = true ]; then
    remove_subjects "$bootstrap_client"
  fi

  pf_stop_all

  # fixture_dir is an exact mktemp-created directory and contains credentials.
  find "$fixture_dir" -type f -delete 2>/dev/null || true
  find "$fixture_dir" -depth -type d -empty -delete 2>/dev/null || true
}
trap 'verify_settle $?; cleanup; verify_leave' EXIT

echo "==> validate live target and open private control-plane forwards"
kubectl get --raw=/readyz >/dev/null || broken "target Kubernetes API is not ready"
kubectl -n "$auth_namespace" get service hydra-public hydra-admin openfga >/dev/null \
  || broken "required auth services are absent"
kubectl -n "$api_namespace" get secret "$fga_secret" >/dev/null \
  || broken "OpenFGA credential Secret is absent"

pf_start kubectl -n "$auth_namespace" -- service/hydra-public 4444 || broken "no port-forward to Hydra's public API"
hydra_public="http://$pf_addr"
pf_start kubectl -n "$auth_namespace" -- service/hydra-admin 4445 || broken "no port-forward to Hydra's admin API"
hydra_admin="http://$pf_addr"
pf_start kubectl -n "$auth_namespace" -- service/openfga 8080 || broken "no port-forward to OpenFGA"
openfga="http://$pf_addr"

fga_token="$(kubectl -n "$api_namespace" get secret "$fga_secret" \
  -o "jsonpath={.data.$fga_secret_key}" | base64 -d)"
[ -n "$fga_token" ] || broken "OpenFGA credential Secret key is empty"
printf 'header = "Authorization: Bearer %s"\n' "$fga_token" >"$fixture_dir/openfga.curl"
chmod 600 "$fixture_dir/openfga.curl"

ready=false
for _ in $(seq 1 60); do
  if curl -fsS "$hydra_public/.well-known/openid-configuration" >/dev/null 2>&1 \
    && curl -fsS "$hydra_admin/health/ready" >/dev/null 2>&1 \
    && [ "$(fga_call GET '/stores?page_size=100' "$fixture_dir/fga-ready.json" 2>/dev/null)" = 200 ]; then
    ready=true
    break
  fi
  sleep 1
done
[ "$ready" = true ] || broken "private auth service forwards did not become ready"

echo "==> create a short-lived bootstrap principal"
client_body="$fixture_dir/bootstrap-client.json"
jq -Rnc --arg id "$bootstrap_client" \
  '{client_id:$id,client_name:"m35 disposable verifier",client_secret:input,
    grant_types:["client_credentials"],token_endpoint_auth_method:"client_secret_post"}' \
  >"$client_body" <<<"$bootstrap_secret"
code="$(curl --silent --show-error --output "$fixture_dir/bootstrap-create.json" \
  --write-out '%{http_code}' --request POST --header 'Content-Type: application/json' \
  --data-binary "@$client_body" "$hydra_admin/admin/clients")"
[ "$code" = 201 ] || broken "creating the disposable Hydra bootstrap client returned HTTP $code"
bootstrap_created=true

code="$(fga_call GET '/stores?page_size=100' "$fixture_dir/fga-stores.json")"
[ "$code" = 200 ] || broken "listing OpenFGA stores returned HTTP $code"
store_id="$(jq -er 'first(.stores[] | select(.name == "bex")) | .id' "$fixture_dir/fga-stores.json")"

echo "==> open the control-plane forward (tenant create and the operators' workspace delete)"
pf_start kubectl -n "$api_namespace" -- deploy/bex-api 8091 \
  || broken "control-plane port-forward never reported a local port"
cp_port="$pf_port"
cp_log="$pf_log"
cp_token="$(kubectl -n "$api_namespace" get secret bex-control-plane -o 'jsonpath={.data.token}' | base64 -d)"
[ -n "$cp_token" ] || broken "control-plane internal API token is empty"
printf 'header = "Authorization: Bearer %s"\n' "$cp_token" >"$fixture_dir/cp.curl"
chmod 600 "$fixture_dir/cp.curl"
cp_ready=false
for _ in $(seq 1 30); do
  if [ "$(curl -sS --connect-timeout 2 --max-time 3 -o /dev/null -w '%{http_code}' \
    "http://127.0.0.1:$cp_port/" 2>/dev/null)" != 000 ]; then
    cp_ready=true
    break
  fi
  sleep 1
done
[ "$cp_ready" = true ] || {
  echo "---- cp-forward.log ----" >&2
  cat "$cp_log" >&2 || true
  broken "control-plane internal API forward did not become ready"
}

echo "==> remove fixtures an earlier run left behind"
sweep_stale_fixtures
sweep_stale_probe_pods

# Workspaces must exist before sandbox create is payment-gated (ADR046 +
# BEX_REQUIRE_PAYMENT_METHOD=all). createWorkspace on the public GraphQL surface
# refuses a Hydra bootstrap principal with no Stripe customer; the control-plane
# POST /v1/tenants path is the operator exemption for disposable fixtures and
# grants the bootstrap client admin, so the elevated key that names it as its
# creator acts as an admin (w9/m481).
# Workspace A stays on the paid "pro" tier: the matrix holds three concurrent
# sandboxes there when the agent-driver leg runs, and the hobby sandbox-namespace
# ResourceQuota (limits 4 CPU / 8 Gi = two sandboxes) cannot admit a third.
# Workspace B stays hobby (one sandbox). Billing-exclude both immediately so
# sandbox create itself is not payment-gated either.
echo "==> create two disposable workspaces through the control-plane tenant API"
create_cp_tenant() {
  local name="$1" plan="$2" output="$3" code
  code="$(jq -nc --arg name "$name" --arg plan "$plan" --arg admin "$bootstrap_client" \
    '{name:$name,plan:$plan,admin:$admin}' \
    | curl -sS --config "$fixture_dir/cp.curl" --output "$output" \
        --write-out '%{http_code}' -X POST -H 'Content-Type: application/json' \
        --data-binary @- "http://127.0.0.1:$cp_port/v1/tenants")"
  [ "$code" = 201 ] || broken "control-plane createTenant $name returned HTTP $code"
  jq -er '.id' "$output"
}

workspace_a="$(create_cp_tenant "$workspace_name_a" pro "$fixture_dir/workspace-a.json")"
workspace_b="$(create_cp_tenant "$workspace_name_b" hobby "$fixture_dir/workspace-b.json")"
[ "$workspace_a" != "$workspace_b" ] || broken "workspace creation returned duplicate ids"

echo "==> billing-exclude the disposable workspaces (ADR046 paid-intent gate)"
for workspace in "$workspace_a" "$workspace_b"; do
  code="$(jq -nc '{excluded:true,actor:"sandbox-isolation-live-verify"}' \
    | curl -sS --config "$fixture_dir/cp.curl" --output "$fixture_dir/exclude-$workspace.json" \
        --write-out '%{http_code}' -X PATCH -H 'Content-Type: application/json' \
        --data-binary @- "http://127.0.0.1:$cp_port/v1/tenants/$workspace/billing-excluded")"
  [ "$code" = 200 ] || broken "billing-excluding disposable workspace $workspace returned HTTP $code"
done

echo "==> create four independent owner/member/admin principals"
# Direct Hydra+DB+FGA mint (not POST /v1/api-keys): AuthorizeMintClass forbids
# the bootstrap's client_credentials token from self-replicating.
if [ "${BEX_VERIFY_SHARED_USER_KEYS:-0}" = 1 ]; then
  # A key is never allowed what its creator is not (w9/m481), so the user
  # behind both keys is a developer of workspace A too.
  shared_user="m35-user-$run_id"
  bind_subject "$workspace_a" "$shared_user" developer "the shared user"
fi
create_bound_principal "$workspace_a" "m35-owner-a-$run_id" developer "$fixture_dir/key-owner-a.json" "$shared_user"
key_owner_a="$(jq -er '.id' "$fixture_dir/key-owner-a.json")"
secret_owner_a="$(jq -er '.secret' "$fixture_dir/key-owner-a.json")"
token_owner_a2=""
if [ -n "$shared_user" ]; then
  # The same user's second API key (w22/m443).
  create_bound_principal "$workspace_a" "m35-owner-a2-$run_id" developer "$fixture_dir/key-owner-a2.json" "$shared_user"
  key_owner_a2="$(jq -er '.id' "$fixture_dir/key-owner-a2.json")"
  token_owner_a2="$(token_for "$key_owner_a2" "$(jq -er '.secret' "$fixture_dir/key-owner-a2.json")" owner-a2)"
fi
create_bound_principal "$workspace_a" "m35-member-b-$run_id" developer "$fixture_dir/key-member-b.json"
key_member_b="$(jq -er '.id' "$fixture_dir/key-member-b.json")"
secret_member_b="$(jq -er '.secret' "$fixture_dir/key-member-b.json")"
create_bound_principal "$workspace_a" "m35-admin-a-$run_id" admin "$fixture_dir/key-admin-a.json" "$bootstrap_client"
key_admin_a="$(jq -er '.id' "$fixture_dir/key-admin-a.json")"
secret_admin_a="$(jq -er '.secret' "$fixture_dir/key-admin-a.json")"
create_bound_principal "$workspace_b" "m35-owner-b-$run_id" developer "$fixture_dir/key-owner-b.json"
key_owner_b="$(jq -er '.id' "$fixture_dir/key-owner-b.json")"
secret_owner_b="$(jq -er '.secret' "$fixture_dir/key-owner-b.json")"

token_owner_a="$(token_for "$key_owner_a" "$secret_owner_a" owner-a)"
token_member_b="$(token_for "$key_member_b" "$secret_member_b" member-b)"
token_admin_a="$(token_for "$key_admin_a" "$secret_admin_a" admin-a)"
token_owner_b="$(token_for "$key_owner_b" "$secret_owner_b" owner-b)"

echo "==> wait for NamespaceReconciler sandbox regimes"
namespaces_ready=false
for _ in $(seq 1 120); do
  if kubectl get namespace "$workspace_a-sandbox" "$workspace_b-sandbox" >/dev/null 2>&1 \
    && kubectl -n "$workspace_a-sandbox" get rolebinding bex-tenant-sandbox-server >/dev/null 2>&1 \
    && kubectl -n "$workspace_b-sandbox" get rolebinding bex-tenant-sandbox-server >/dev/null 2>&1 \
    && kubectl -n "$workspace_a-sandbox" get networkpolicy default-deny >/dev/null 2>&1 \
    && kubectl -n "$workspace_b-sandbox" get networkpolicy default-deny >/dev/null 2>&1; then
    namespaces_ready=true
    break
  fi
  sleep 2
done
[ "$namespaces_ready" = true ] || broken "disposable sandbox namespaces did not reconcile"

# A GitOps rollout may legitimately overlap fixture provisioning. Wait for both
# shared OpenSandbox components before the verifier takes its fail-closed
# availability snapshot; the verifier still rechecks every generation/replica.
kubectl -n opensandbox-system rollout status deployment/opensandbox-server --timeout=180s \
  || broken "opensandbox-server did not finish rolling out"
kubectl -n opensandbox-system rollout status deployment/opensandbox-controller-manager --timeout=180s \
  || broken "opensandbox-controller-manager did not finish rolling out"

echo "==> run ${BEX_VERIFY_PROBE:-the complete gVisor/Cilium/OpenFGA adversarial matrix}"
BEX_API_URL="$api_url" \
BEX_WORKSPACE_A="$workspace_a" \
BEX_WORKSPACE_B="$workspace_b" \
BEX_WS_A_OWNER_TOKEN="$token_owner_a" \
BEX_HYDRA_PUBLIC_URL="$hydra_public" \
BEX_WS_A_OWNER_CLIENT_ID="$key_owner_a" \
BEX_WS_A_OWNER_CLIENT_SECRET="$secret_owner_a" \
BEX_WS_A_OWNER_SECOND_TOKEN="$token_owner_a2" \
BEX_WS_A_MEMBER_TOKEN="$token_member_b" \
BEX_WS_A_ADMIN_TOKEN="$token_admin_a" \
BEX_WS_B_OWNER_TOKEN="$token_owner_b" \
BEX_VERIFY_AGENT_DRIVER="${BEX_VERIFY_AGENT_DRIVER:-0}" \
BEX_VERIFY_AGENT_RETENTION="${BEX_VERIFY_AGENT_RETENTION:-0}" \
  bash "${BEX_VERIFY_PROBE:-scripts/ops/verify-sandbox-isolation.sh}" || verify_end "$?"

echo "PASS: disposable principals/workspaces provisioned, matrix passed, cleanup armed"
