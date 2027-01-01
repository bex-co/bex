#!/usr/bin/env bash
# Self-test for edge-target-wait.sh (w37/m1150/t002), with curl stubbed on PATH.
# No network and no real credential: the token below is a dummy, and the server
# ids are made up.
#   * a replacement healthy on every listener, beside the old target, passes at
#     once, and one whose health is still unknown passes on a later poll;
#   * a replacement that is not on the load balancer (an add Hetzner refused or
#     the provider swallowed), one with a listener no server of it is healthy
#     on, and one that leaves out a server the old target has healthy all fail
#     at the timeout and say the old target stays;
#   * a target that is the load balancer's only one passes: nothing hands over;
#   * an API refusal is retried, then fails, and so does an answer that holds
#     no load balancer; bad arguments, settings and a missing token stop with
#     exit 2 before any request;
#   * the output counts servers: no server id and no address of an answer is in
#     it, whatever the outcome;
#   * the token is read from HCLOUD_TOKEN or TF_VAR_hcloud_token and reaches
#     curl on stdin, never its argv or the output.
set -euo pipefail
cd "$(dirname "$0")/../.."

work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
bin="$work/bin"
mkdir -p "$bin"
# The stub logs its argv and stdin and answers its Nth call with
# $FIXTURES/<N>.json, or the highest-numbered one past the last. With
# $CURL_FAIL set it fails as curl --fail does, after the answer it had so far.
cat > "$bin/curl" <<'STUB'
#!/usr/bin/env bash
printf '%s\n' "$*" >> "$CURL_LOG"
cat >> "$CURL_STDIN"
n=$(( $(wc -l < "$CURL_LOG") ))
last=$(ls "$FIXTURES" | sed 's/\.json$//' | sort -n | tail -1)
[ "$n" -le "$last" ] || n="$last"
cat "$FIXTURES/$n.json"
if [ -n "${CURL_FAIL:-}" ]; then
  echo "curl: (22) The requested URL returned error: $CURL_FAIL" >&2
  exit 22
fi
STUB
chmod +x "$bin/curl"

token="dummy-hcloud-token-for-the-self-test"
broad='caph-cluster-bex=owned,machine_type=worker'
narrow='caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true'
fails=0

# target <selector> <server>:<status>[:<port>,...] ...: a label-selector target
# whose servers report <status> on the listed ports (every listener when none
# is named) and the other status on the rest.
target() {
  local selector="$1" spec id status ports
  shift
  local servers='[]'
  for spec in "$@"; do
    IFS=: read -r id status ports <<<"$spec"
    servers=$(jq -c --argjson id "$id" --arg status "$status" --arg ports "${ports:-22,80,443,5432,6379}" '
      . + [{type: "server", server: {id: $id}, health_status: [
        22, 80, 443, 5432, 6379 | . as $port | {listen_port: $port, status:
          (if any($ports | split(",")[] | tonumber; . == $port) then $status
           elif $status == "healthy" then "unhealthy" else "healthy" end)}]}]' <<<"$servers")
  done
  jq -nc --arg selector "$selector" --argjson servers "$servers" \
    '{type: "label_selector", label_selector: {selector: $selector}, use_private_ip: true, targets: $servers}'
}
# poll <N> <target json>...: the load balancer the stub answers on call N.
poll() {
  local n="$1"
  shift
  mkdir -p "$work/fx"
  printf '%s\n' "$@" | jq -s '{load_balancer: {id: 7, services: [22, 80, 443, 5432, 6379 | {listen_port: .}], targets: .}}' \
    > "$work/fx/$n.json"
}

# check <label> <want exit> <output substring> <args or -> [VAR=value ...]
check() {
  local label="$1" want="$2" needle="$3" args="$4" got=0 out named
  shift 4
  : > "$work/curl.log"
  : > "$work/curl.stdin"
  [ "$args" != - ] || args="7 $narrow"
  # shellcheck disable=SC2086 # the arguments are split on purpose
  out=$(env -u HCLOUD_TOKEN -u TF_VAR_hcloud_token PATH="$bin:$PATH" FIXTURES="$work/fx" \
    CURL_LOG="$work/curl.log" CURL_STDIN="$work/curl.stdin" \
    BEX_EDGE_TARGET_WAIT_SECONDS=0 BEX_EDGE_TARGET_POLL_SECONDS=0 "$@" \
    bash scripts/ops/edge-target-wait.sh $args 2>&1) || got=$?
  # Every server id and address the answers hold, and which of them got out.
  named=$(grep -oF -f <(jq -r '.. | objects | .server?.id?, .ip? | scalars | values' "$work/fx"/*.json) <<<"$out" | sort -u) || true
  if [ "$got" -ne "$want" ]; then
    echo "FAIL [$label]: exit $got, want $want: $out" >&2
    fails=$((fails + 1))
  elif [[ "$out" != *"$needle"* ]]; then
    echo "FAIL [$label]: output lacks '$needle': $out" >&2
    fails=$((fails + 1))
  elif [[ "$out" == *"$token"* ]] || grep -qF "$token" "$work/curl.log"; then
    echo "FAIL [$label]: the token reached the output or curl's argv" >&2
    fails=$((fails + 1))
  elif [ -n "$named" ]; then
    echo "FAIL [$label]: the output names a server or an address: $named" >&2
    fails=$((fails + 1))
  else
    echo "ok [$label]"
  fi
}
fixtures() { rm -rf "$work/fx"; }
platform=(1001:healthy 1002:healthy 1003:healthy)
tenants=(2001:unhealthy 2002:unhealthy)

fixtures
poll 1 "$(target "$broad" "${platform[@]}" "${tenants[@]}")" "$(target "$narrow" "${platform[@]}")"
check "replacement healthy beside the old target" 0 "serves every listener with every healthy server: 3 servers, 1 other targets" - HCLOUD_TOKEN="$token"
grep -qF "Authorization: Bearer $token" "$work/curl.stdin" || {
  echo "FAIL [token on stdin]: curl's stdin lacks the bearer header" >&2
  fails=$((fails + 1))
}
grep -qF "https://api.hetzner.cloud/v1/load_balancers/7" "$work/curl.log" || {
  echo "FAIL [url]: curl did not ask for load balancer 7: $(cat "$work/curl.log")" >&2
  fails=$((fails + 1))
}
check "TF_VAR_hcloud_token as the token" 0 "serves every listener" - TF_VAR_hcloud_token="$token"

fixtures
poll 1 "$(target "$broad" "${platform[@]}" "${tenants[@]}")" "$(target "$narrow" 1001:unknown 1002:unknown 1003:unknown)"
poll 2 "$(target "$broad" "${platform[@]}" "${tenants[@]}")" "$(target "$narrow" 1001:healthy 1002:unknown 1003:healthy)"
poll 3 "$(target "$broad" "${platform[@]}" "${tenants[@]}")" "$(target "$narrow" "${platform[@]}")"
check "health still unknown, then healthy" 0 "serves every listener" - HCLOUD_TOKEN="$token" BEX_EDGE_TARGET_WAIT_SECONDS=30
[ "$(wc -l < "$work/curl.log")" -eq 3 ] || {
  echo "FAIL [polls]: want 3 polls, got $(wc -l < "$work/curl.log")" >&2
  fails=$((fails + 1))
}
fixtures
poll 1 "$(target "$broad" "${platform[@]}" "${tenants[@]}")" "$(target "$narrow" 1001:unknown 1002:unknown 1003:unknown)"
check "health never known" 1 "gaps 22:none,22:3-missing,80:none,80:3-missing," - HCLOUD_TOKEN="$token"
check "the old target stays" 1 "the old target stays" - HCLOUD_TOKEN="$token"

fixtures
poll 1 "$(target "$broad" "${platform[@]}" "${tenants[@]}")"
check "replacement not on the load balancer" 1 "target $narrow is not on load balancer 7; the old target stays" - HCLOUD_TOKEN="$token"

fixtures
poll 1 "$(target "$broad" "${platform[@]}" 2001:healthy:5432 2002:unhealthy)" "$(target "$narrow" "${platform[@]}")"
check "a server the old target has healthy is left out" 1 "gaps 5432:1-missing (3 servers)" - HCLOUD_TOKEN="$token"

fixtures
poll 1 "$(target "$broad" "${platform[@]}" "${tenants[@]}")" "$(target "$narrow" 1001:healthy:80,443 1002:healthy:80,443)"
check "a listener without a healthy server" 1 "gaps 22:none," - HCLOUD_TOKEN="$token"

fixtures
poll 1 "$(target "$narrow" 1001:unknown)"
check "the only target hands over from nothing" 0 "only target, so nothing hands over to it: 1 servers" - HCLOUD_TOKEN="$token"

fixtures
poll 1 "$(target "$broad" "${platform[@]}")" "$(target "$narrow" "${platform[@]}")"
# The script counts whole seconds, so a wait of 1 is over when the clock ticks
# during the first request, before any retry: 3 leaves a slow runner two.
check "an API refusal is retried, then fails" 1 "could not read load balancer 7: curl: (22) The requested URL returned error: 401" - HCLOUD_TOKEN="$token" CURL_FAIL=401 \
  BEX_EDGE_TARGET_WAIT_SECONDS=3 BEX_EDGE_TARGET_POLL_SECONDS=1
[ "$(wc -l < "$work/curl.log")" -ge 2 ] || {
  echo "FAIL [retry]: a refusal was not retried" >&2
  fails=$((fails + 1))
}

fixtures
mkdir -p "$work/fx"
echo '{"name": "bex-edge", "public_net": {"ipv4": {"ip": "203.0.113.7"}}}' > "$work/fx/1.json"
check "an answer with no load balancer in it" 1 "could not read load balancer 7: the answer describes no load balancer; the old target stays" - HCLOUD_TOKEN="$token"
echo '{"load_balancer": {"public_net": {"ipv4": {"ip": "203.0.113.7"}}, "targets": "none"}}' > "$work/fx/1.json"
check "a load balancer of another shape" 1 "could not read load balancer 7: the answer describes no load balancer" - HCLOUD_TOKEN="$token"

check "no token" 2 "HCLOUD_TOKEN (or TF_VAR_hcloud_token) is required" -
check "no selector" 2 "usage:" "7" HCLOUD_TOKEN="$token"
check "a load balancer id that is not one" 2 "usage:" "x7 $narrow" HCLOUD_TOKEN="$token"
check "a wait that is not whole seconds" 2 "whole seconds" - HCLOUD_TOKEN="$token" BEX_EDGE_TARGET_WAIT_SECONDS=1m
[ ! -s "$work/curl.log" ] || {
  echo "FAIL [no request]: a refused setting still called curl" >&2
  fails=$((fails + 1))
}

if [ "$fails" -ne 0 ]; then
  echo "$fails failure(s)" >&2
  exit 1
fi
echo "PASS: edge-target-wait.sh"
