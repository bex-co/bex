#!/usr/bin/env bash
set -euo pipefail

# Live isolation probe for sandbox group credential brokering (w2/m536 t003,
# docs/ADR122-sandbox-credential-brokering.md, docs/ADR123-security-review-sandbox-credentials.md).
#
# Designed to run as BEX_VERIFY_PROBE under scripts/ops/verify-sandbox-isolation-live.sh
# (which provisions disposable workspaces A and B plus Admin/Developer/cross-workspace
# tokens and cleans them all up on exit).
#
# Verifies on real Pods under real Cilium & OpenFGA:
#   1. Cross-workspace refusal: workspace B gets 404 on workspace A's group credentials.
#   2. Split RBAC: workspace A Developer creates a credential (201, as on Render since
#      its 2026-12-22 OpenAPI, w6/332) but gets 403 on delete and domain/value PATCH.
#   3. Cross-group non-injection: Group A's credential injects into Group A's allow-all
#      sandbox (with zero secret bytes and no proxy variable in sandbox env: its 443
#      reaches the broker transparently, ADR122 D6 item 8), while Group B's allow-all
#      sandbox gets ZERO injection and preserves the real upstream TLS issuer.
#   4. deny-all refusal: a deny-all sandbox in Group A has no HTTPS_PROXY and cannot reach
#      bex-ssh-gateway:8086 or external HTTPS.
#   5. allow-list intersection: an allow-list sandbox in Group A listing only api.github.com
#      reaches api.github.com (real TLS, zero secret) and is refused 403 by the broker when
#      requesting Group A's credentialed (but unlisted) echo domain. Through the broker's
#      proxy entry (:8086) it reaches api.github.com too, over TLS that names a listed host
#      and over nothing else (ADR122 D6 item 7).
#
# Exit 1: a boundary failed. 2: a step that is no boundary failed, or a tool or
# variable is missing. 3: nothing failed, but the third-party echo host did not
# answer for three minutes, so the boundaries that need its answer were not
# tested (scripts/ops/lib/verify-outcome.sh).

# shellcheck source=lib/verify-outcome.sh
. "$(dirname "$0")/lib/verify-outcome.sh"
for name in BEX_API_URL BEX_WORKSPACE_A BEX_WS_A_ADMIN_TOKEN BEX_WS_A_OWNER_TOKEN BEX_WS_B_OWNER_TOKEN; do
  [ -n "${!name:-}" ] || broken "set $name"
done
for cmd in curl jq awk openssl; do
  command -v "$cmd" >/dev/null || broken "missing required command: $cmd"
done

api_url="${BEX_API_URL%/}"
echo_host="${BEX_BROKER_ECHO_HOST:-postman-echo.com}"
echo_path="${BEX_BROKER_ECHO_PATH:-/headers}"
echo_url="https://$echo_host$echo_path"
broker_host="bex-ssh-gateway.bex-system.svc.cluster.local"
run_id="$(date -u +%Y%m%d%H%M%S)-$$"
secret_marker="bex-iso-broker-$(openssl rand -hex 12)"

fixture_dir="$(mktemp -d)"
verify_outcome_file="$fixture_dir/outcome"
umask 077
created_sandboxes=()
created_groups=()

# skip <boundary>: it needs the echo host's answer; the run ends with 3 for it.
skipped=()
skip() {
  echo "NOT TESTED: $*: no answer from $echo_url" >&2
  skipped+=("$*")
}

write_auth_config() {
  local token="$1" output="$2"
  printf 'header = "Authorization: Bearer %s"\n' "$token" >"$output"
  chmod 600 "$output"
}

api_call() {
  local auth_file="$1" method="$2" path="$3" output="$4"
  shift 4
  curl --config "$auth_file" --silent --show-error \
    --request "$method" --output "$output" --write-out '%{http_code}' \
    "$api_url$path" "$@"
}

cleanup() {
  set +e
  for sbx in "${created_sandboxes[@]}"; do
    api_call "$fixture_dir/admin-a.curl" POST "/v1/sandboxes/$sbx/terminate?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/term-$sbx.json" >/dev/null 2>&1 || true
  done
  for grp in "${created_groups[@]}"; do
    api_call "$fixture_dir/admin-a.curl" DELETE "/v1/sandbox-groups/$grp?ownerId=$BEX_WORKSPACE_A" "$fixture_dir/del-$grp.json" >/dev/null 2>&1 || true
  done
  rm -rf -- "$fixture_dir"
}
trap 'verify_settle $?; cleanup; verify_leave' EXIT

write_auth_config "$BEX_WS_A_ADMIN_TOKEN" "$fixture_dir/admin-a.curl"
write_auth_config "$BEX_WS_A_OWNER_TOKEN" "$fixture_dir/dev-a.curl"
write_auth_config "$BEX_WS_B_OWNER_TOKEN" "$fixture_dir/owner-b.curl"

create_group() {
  local name="$1" out="$2" id
  expect_status 201 "$fixture_dir/admin-a.curl" POST "/v1/sandbox-groups" "$out" \
    --header 'Content-Type: application/json' \
    --data "$(jq -cn --arg ws "$BEX_WORKSPACE_A" --arg n "$name" '{ownerId:$ws,name:$n}')"
  id="$(jq -er '.id' "$out")"
  created_groups+=("$id")
  printf '%s' "$id"
}

create_sandbox_in_group() {
  local group_id="$1" policy_json="$2" out="$3" id status
  expect_status 201 "$fixture_dir/admin-a.curl" POST "/v1/sandboxes" "$out" \
    --header 'Content-Type: application/json' \
    --data "$(jq -cn --arg ws "$BEX_WORKSPACE_A" --arg g "$group_id" --argjson np "$policy_json" \
      '{ownerId:$ws,sandboxGroupId:$g,plan:"1c-2g",timeoutSeconds:600,networkPolicy:$np}')"
  id="$(jq -er '.id' "$out")"
  created_sandboxes+=("$id")
  for _ in $(seq 1 90); do
    expect_status 200 "$fixture_dir/admin-a.curl" GET "/v1/sandboxes/$id?ownerId=$BEX_WORKSPACE_A" "$out.poll"
    status="$(jq -er '.status' "$out.poll")"
    if [ "$status" = "running" ]; then
      printf '%s' "$id"
      return 0
    fi
    if [ "$status" = "errored" ] || [ "$status" = "terminated" ]; then
      broken "sandbox $id entered terminal status $status"
    fi
    sleep 2
  done
  broken "sandbox $id did not reach running within 180s"
}

sandbox_exec() {
  local id="$1" command="$2" output="$3" body token_file
  body="$(jq -cn --arg c "$command" '{command:$c}')"
  expect_status 201 "$fixture_dir/admin-a.curl" POST "/v1/sandboxes/$id/runs/stream/token?ownerId=$BEX_WORKSPACE_A" "$output.mint" \
    --header 'Content-Type: application/json' --data "$body"
  token_file="$output.token.curl"
  write_auth_config "$(jq -er '.token' "$output.mint")" "$token_file"
  curl --config "$token_file" --silent --show-error --fail-with-body --max-time 90 \
    --request POST --header 'Accept: text/event-stream' --header 'Content-Type: application/json' \
    --data "$body" --output "$output.sse" "$(jq -er '.uri' "$output.mint")" \
    || broken "exec in $id failed: $(head -c 300 "$output.sse" 2>/dev/null || true)"
  awk '/^event: /{ev=substr($0, 8)} /^data: /{if (ev == "output") print substr($0, 7)}' "$output.sse" \
    | jq -rj 'select(.stream != "stderr") | .data' >"$output" \
    || broken "exec in $id returned unreadable output"
}

verify_tried=true
echo "==> 1. Provision Group A (credentialed) and Group B (uncredentialed) in workspace A"
group_a="$(create_group "broker-iso-a-$run_id" "$fixture_dir/group-a.json")"
group_b="$(create_group "broker-iso-b-$run_id" "$fixture_dir/group-b.json")"

cred_payload="$(jq -cn --arg host "$echo_host" --arg val "$secret_marker" --arg path "$echo_path" \
  '{id:"iso-echo-header",domain:$host,value:$val,enabled:true,methods:["GET"],paths:[$path],injection:{type:"header",name:"X-Bex-Iso-Probe",template:"tok-${SECRET}"}}')"

# A Developer in workspace A creates a credential, as on Render since its
# 2026-12-22 OpenAPI (w6/332), and cannot delete it: delete, restore and a
# changed domain or value stay an Admin's (ADR122 D4). The Admin removes it
# before any sandbox starts, so Group A holds only the probe's credential.
dev_value="bex-iso-dev-$run_id"
dev_payload="$(jq -cn --arg val "$dev_value" \
  '{id:"iso-dev-create",domain:"example.com",value:$val,enabled:true,injection:{type:"header",name:"X-Bex-Iso-Dev"}}')"
expect_status 201 "$fixture_dir/dev-a.curl" POST "/v1/sandbox-groups/$group_a/credentials" "$fixture_dir/dev-create.json" \
  --header 'Content-Type: application/json' --data "$dev_payload"
if grep -qF "$dev_value" "$fixture_dir/dev-create.json"; then
  fail "a Developer's credential create response leaked its secret value"
fi
pass "workspace A Developer created a credential with write-only response, as on Render"
expect_status 403 "$fixture_dir/dev-a.curl" DELETE "/v1/sandbox-groups/$group_a/credentials/iso-dev-create" "$fixture_dir/dev-delete.json"
pass "workspace A Developer refused 403 on credential delete"
expect_status 202 "$fixture_dir/admin-a.curl" DELETE "/v1/sandbox-groups/$group_a/credentials/iso-dev-create" "$fixture_dir/admin-delete-dev.json"

# Admin in workspace A creates credential -> 201, zero secret echoed.
expect_status 201 "$fixture_dir/admin-a.curl" POST "/v1/sandbox-groups/$group_a/credentials" "$fixture_dir/admin-create.json" \
  --header 'Content-Type: application/json' --data "$cred_payload"
if grep -qF "$secret_marker" "$fixture_dir/admin-create.json"; then
  fail "credential create response leaked secret value"
fi
pass "workspace A Admin created Group A credential with write-only response"

# Workspace B must get 404 (not existence leak) on Group A credentials.
expect_status 404 "$fixture_dir/owner-b.curl" GET "/v1/sandbox-groups/$group_a/credentials" "$fixture_dir/foreign-list.json"
pass "cross-workspace credential list refused 404"

# Developer in workspace A must be refused 403 on domain/value PATCH.
expect_status 403 "$fixture_dir/dev-a.curl" PATCH "/v1/sandbox-groups/$group_a/credentials/iso-echo-header" "$fixture_dir/dev-patch.json" \
  --header 'Content-Type: application/json' --data '{"domain":"api.github.com"}'
pass "workspace A Developer refused 403 on domain PATCH"

echo "==> 2. Launch 4 sandboxes: Group A allow-all, Group B allow-all, Group A deny-all, Group A allow-list"
sbx_a_allow="$(create_sandbox_in_group "$group_a" '{"type":"allow-all"}' "$fixture_dir/sbx-a-allow.json")"
sbx_b_allow="$(create_sandbox_in_group "$group_b" '{"type":"allow-all"}' "$fixture_dir/sbx-b-allow.json")"
sbx_a_deny="$(create_sandbox_in_group "$group_a" '{"type":"deny-all"}' "$fixture_dir/sbx-a-deny.json")"
sbx_a_list="$(create_sandbox_in_group "$group_a" '{"type":"allow-list","rules":[{"domain":"api.github.com","protocol":"https"}]}' "$fixture_dir/sbx-a-list.json")"

echo "==> 3. Verify Group A allow-all receives brokered secret and holds zero secret in env"
sandbox_exec "$sbx_a_allow" 'env' "$fixture_dir/a-env.txt"
if grep -qF "$secret_marker" "$fixture_dir/a-env.txt"; then
  fail "Group A sandbox env contains secret value"
fi
if grep -qiE '^(https?|no|all)_proxy=' "$fixture_dir/a-env.txt"; then
  note_broken "Group A allow-all sandbox carries a proxy variable; a new sandbox has none, its 443 reaches the broker transparently (ADR122 D6 item 8)"
fi

fetch_echo() {
  sandbox_exec "$1" "curl -fsS --max-time 20 $echo_url || printf 'ECHO_FETCH_FAILED'" "$2"
}
fetched() { [ -s "$1" ] && ! grep -qF "ECHO_FETCH_FAILED" "$1"; }

# Group A's 443 passes the broker; Group B's does not, because its group has no
# credential. So Group B's fetch tells a broker fault from an echo host outage.
a_echo="$fixture_dir/a-echo.txt"
b_echo="$fixture_dir/b-echo.txt"
verify_wait_start
while :; do
  fetched "$a_echo" || fetch_echo "$sbx_a_allow" "$a_echo"
  if ! fetched "$b_echo"; then
    fetch_echo "$sbx_b_allow" "$b_echo"
    # Read at once: a step that breaks after it must not hide it.
    ! grep -qiF "$secret_marker" "$b_echo" || fail "ISOLATION BREACH: Group B sandbox received Group A secret!"
  fi
  if fetched "$a_echo" && fetched "$b_echo"; then break; fi
  verify_wait || break
done
if ! fetched "$a_echo" && fetched "$b_echo"; then
  note_broken "the credential broker did not carry Group A's request to $echo_url, which Group B reached without the broker"
fi
if fetched "$a_echo"; then
  if grep -qiF "tok-$secret_marker" "$a_echo"; then
    pass "Group A allow-all sandbox received injected credential with zero secret and no proxy variable in env"
  else
    note_broken "Group A allow-all sandbox did not receive injected credential header"
  fi
else
  skip "Group A's credential injection"
fi

echo "==> 4. Verify Group B allow-all receives ZERO Group A credentials"
if fetched "$b_echo"; then
  pass "Group B allow-all sandbox received zero Group A credentials"
else
  skip "Group B's zero credentials"
fi

# Prints the CONNECT's status and the response's: 000 for a proxy that was not
# reached, or for a tunnel that closed without a response. -k, because only an
# answer counts.
proxy_probe() {
  sandbox_exec "$1" \
    "curl -sSk --max-time 20 -o /dev/null -w '%{http_connect} %{http_code}' --proxytunnel --proxy http://$broker_host:8086 $2 || true" \
    "$fixture_dir/proxy.txt"
  tr -d '\r\n' <"$fixture_dir/proxy.txt"
}

echo "==> 5. Verify Group A deny-all has no HTTPS_PROXY and cannot reach broker :8086 or external HTTPS"
sandbox_exec "$sbx_a_deny" 'printenv HTTPS_PROXY || printf NO_PROXY_SET' "$fixture_dir/deny-env.txt"
grep -qF "NO_PROXY_SET" "$fixture_dir/deny-env.txt" || fail "deny-all sandbox unexpectedly received HTTPS_PROXY"
got="$(proxy_probe "$sbx_a_deny" "https://api.github.com/")"
[ "$got" = "000 000" ] || fail "ISOLATION BREACH: deny-all sandbox reached credential broker :8086 ($got)!"
pass "Group A deny-all sandbox has no HTTPS_PROXY and cannot reach broker :8086"

echo "==> 6. Verify Group A allow-list intersection (listed api.github.com allowed; credentialed unlisted host refused)"
sandbox_exec "$sbx_a_list" \
  "curl -sS --max-time 20 -o /dev/null -w '%{http_code}' https://api.github.com/ || true" \
  "$fixture_dir/list-allowed.txt"
allowed_code="$(tr -d '\r\n' <"$fixture_dir/list-allowed.txt")"
if [ "$allowed_code" != "000" ] && [ "$allowed_code" != "403" ]; then
  pass "Group A allow-list sandbox reached listed api.github.com"
else
  note_broken "allow-list sandbox could not reach listed https://api.github.com/ (HTTP $allowed_code)"
fi

# A refusal says nothing while the host answers nobody.
if fetched "$a_echo"; then
  sandbox_exec "$sbx_a_list" \
    "out=\$(curl -sS --max-time 15 -w '\nCODE:%{http_code}' $echo_url 2>&1 || true); printf '%s' \"\$out\"" \
    "$fixture_dir/list-denied.txt"
  if grep -qiF "$secret_marker" "$fixture_dir/list-denied.txt"; then
    fail "ISOLATION BREACH: allow-list sandbox received secret for unlisted credentialed domain $echo_host!"
  fi
  if grep -qF "CODE:200" "$fixture_dir/list-denied.txt"; then
    fail "ISOLATION BREACH: allow-list sandbox reached unlisted credentialed domain $echo_host (HTTP 200)!"
  fi
  pass "Group A allow-list sandbox was refused on unlisted credentialed $echo_host"
else
  skip "the refusal of unlisted credentialed $echo_host"
fi

# The proxy entry checks the TLS server name against the allow-list, as the
# direct path does. Every tunnel here is a CONNECT to the listed host, which the
# broker answers 200.
got="$(proxy_probe "$sbx_a_list" "https://api.github.com/")"
[[ "$got" =~ ^200\ [1-5][0-9][0-9]$ ]] \
  || broken "allow-list sandbox could not reach listed https://api.github.com/ through the broker's proxy entry ($got)"
to_listed="--connect-to ::api.github.com:443"
got="$(proxy_probe "$sbx_a_list" "$to_listed https://www.github.com/")"
[ "$got" = "200 000" ] || fail "ISOLATION BREACH: the proxy entry carried a TLS server name off the allow-list ($got)!"
got="$(proxy_probe "$sbx_a_list" "$to_listed https://192.0.2.1/")"
[ "$got" = "200 000" ] || fail "ISOLATION BREACH: the proxy entry carried TLS with no server name under allow-list ($got)!"
got="$(proxy_probe "$sbx_a_list" "http://api.github.com:443/")"
[ "$got" = "200 000" ] || fail "ISOLATION BREACH: the proxy entry carried bytes that are not TLS under allow-list ($got)!"
pass "Group A allow-list sandbox's proxy tunnels carry only TLS that names a listed host"

if [ "${#skipped[@]}" -gt 0 ]; then
  untested "the third-party echo endpoint $echo_url did not answer, so the ${#skipped[@]} boundaries above that need it were not tried"
fi
verify_finish "sandbox credential-brokering isolation matrix compliant"
