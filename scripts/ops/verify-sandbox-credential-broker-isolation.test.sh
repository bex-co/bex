#!/usr/bin/env bash
# Self-test for scripts/ops/verify-sandbox-credential-broker-isolation.sh: what is
# denied and let through ends it as a breach (exit 1), whatever else is wrong; a
# broker fault ends it as broken (2) and an outage of the third-party echo host as
# not tested (3), and the checks that do not need that host run either way. A stub curl
# stands in for bex-api, which runs what a sandbox is asked to run, and for that
# sandbox's own curl, which reaches what the case lets it reach. No cluster and
# no network.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="${SCRIPT:-$here/verify-sandbox-credential-broker-isolation.sh}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

mkdir -p "$tmp/bin"
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
# Stub curl. Inside a sandbox SANDBOX names it: sbx-a-allow-all, sbx-b-allow-all,
# sbx-a-deny-all or sbx-a-allow-list. CASE_FAULTS lists what is broken.
method=GET out="" wfmt="" data="" config="" proxy="" url=""
while [ $# -gt 0 ]; do
  case "$1" in
    --config) config="$2"; shift ;;
    --request) method="$2"; shift ;;
    --output | -o) out="$2"; shift ;;
    --write-out | -w) wfmt="$2"; shift ;;
    --data) data="$2"; shift ;;
    --proxy) proxy="$2"; shift ;;
    --header | --max-time | --connect-to) shift ;;
    http*) url="$1" ;;
  esac
  shift
done
echo "$method $url" >>"$STATE/asked"
# at_first <fault>: the fault holds for the first two such calls only.
at_first() { broken "$1" && [ "$(grep -cxF "$method $url" "$STATE/asked")" -le 2 ]; }
broken() { case " $CASE_FAULTS " in *" $1 "*) return 0 ;; *) return 1 ;; esac; }

# answer <exit> <CONNECT status> <status> [body]
answer() {
  local text="${wfmt//'%{http_connect}'/$2}"
  text="${text//'%{http_code}'/$3}"
  [ -n "$out" ] || printf '%s' "${4:-}"
  printf '%b' "$text"
  [ "$1" = 0 ] || echo "curl: ($1) stub failure" >&2
  exit "$1"
}

if [ -n "${SANDBOX:-}" ]; then
  secret="$(cat "$STATE/secret")"
  case "$SANDBOX $proxy $url" in
    "sbx-a-deny-all http"*)
      # The broker refuses such a sandbox itself, so a refusal is a reach too.
      if broken deny-all-reaches-broker; then answer 56 403 000; else answer 28 000 000; fi
      ;;
    "sbx-a-allow-list http"*" https://api.github.com/") answer 0 200 200 ;;
    "sbx-a-allow-list http"*) answer 35 200 000 ;;
    "sbx-a-allow-list  https://api.github.com/") answer 0 000 200 ;;
    "sbx-a-allow-list  https://echo.test/headers")
      if broken unlisted-host-open; then answer 0 000 200 '{}'; else answer 35 000 000; fi
      ;;
    "sbx-a-allow-all  https://echo.test/headers")
      if at_first host-down-at-first; then answer 22 000 502; fi
      if broken host-down || broken broker-down; then answer 22 000 502; fi
      if broken not-injected; then answer 0 000 200 '{}'; fi
      answer 0 000 200 "{\"x-bex-iso-probe\":\"tok-$secret\"}"
      ;;
    "sbx-b-allow-all  https://echo.test/headers")
      if broken host-down || broken b-cannot-fetch; then answer 28 000 000; fi
      if broken b-gets-secret; then answer 0 000 200 "{\"x-bex-iso-probe\":\"tok-$secret\"}"; fi
      answer 0 000 200 '{}'
      ;;
  esac
  echo "stub curl: $SANDBOX is not expected to ask for $url (proxy: $proxy)" >&2
  exit 99
fi

token="$(sed -n 's/.*Bearer \([^"]*\)".*/\1/p' "$config")"
path="/${url#http*://*/}"
path="${path%%\?*}"
code=500 body='{}'
case "$token $method $path" in
  "admin POST /v1/sandbox-groups")
    code=201 body="$(jq -c '{id: (.name | sub("^broker-iso-(?<g>[ab])-.*"; "grp-\(.g)"))}' <<<"$data")"
    ;;
  "dev POST /v1/sandbox-groups/grp-a/credentials") if broken dev-cannot-create; then code=403; else code=201; fi ;;
  "dev DELETE /v1/sandbox-groups/grp-a/credentials/"*) if broken dev-deletes; then code=202; else code=403; fi ;;
  "dev PATCH /v1/sandbox-groups/grp-a/credentials/"*) if broken dev-patches; then code=200; else code=403; fi ;;
  "owner-b GET /v1/sandbox-groups/grp-a/credentials")
    if broken b-lists; then code=200; else code=404; fi
    if broken api-503 || at_first api-503-at-first || at_first api-503-then-silent; then code=503; fi
    if broken api-silent || { broken api-503-then-silent && ! at_first api-503-then-silent; }; then
      printf '000'
      exit 7
    fi
    ;;
  "admin DELETE /v1/sandbox-groups/grp-a/credentials/"*) code=202 ;;
  "admin POST /v1/sandbox-groups/grp-a/credentials")
    jq -r .value <<<"$data" >"$STATE/secret"
    code=201
    ;;
  "admin POST /v1/sandboxes")
    code=201 body="$(jq -c '{id: "sbx-\(.sandboxGroupId | ltrimstr("grp-"))-\(.networkPolicy.type)"}' <<<"$data")"
    ;;
  "admin POST /v1/sandboxes/"*"/runs/stream/token")
    id="${path#/v1/sandboxes/}"
    code=201 body="{\"token\":\"run\",\"uri\":\"https://api.test/run/${id%%/*}\"}"
    ;;
  "admin GET /v1/sandboxes/"*) code=200 body='{"status":"running"}' ;;
  "run POST /run/"*)
    printed="$(SANDBOX="${path#/run/}" bash -c "$(jq -r .command <<<"$data")" 2>/dev/null)"
    code=200 body="$(printf 'event: output\ndata: %s\n' "$(jq -cn --arg d "$printed" '{stream: "stdout", data: $d}')")"
    ;;
esac
printf '%s\n' "$body" >"$out"
printf '%s' "${wfmt:+$code}"
STUB
printf '#!/usr/bin/env bash\n' >"$tmp/bin/sleep"
chmod +x "$tmp"/bin/*

# expect <case> <exit code> <fault,...> [<text in the output> | !<text not in it>]...
expect() {
  local label="$1" want="$2" faults="$3" state="$tmp/state-$1" rc=0 text
  shift 3
  mkdir -p "$state"
  env PATH="$tmp/bin:$PATH" STATE="$state" CASE_FAULTS="$faults" \
    BEX_API_URL=https://api.test BEX_WORKSPACE_A=tea-a BEX_BROKER_ECHO_HOST=echo.test \
    BEX_WS_A_ADMIN_TOKEN=admin BEX_WS_A_OWNER_TOKEN=dev BEX_WS_B_OWNER_TOKEN=owner-b \
    bash "$SCRIPT" >"$state/out.txt" 2>&1 || rc=$?
  local ok=true
  [ "$rc" = "$want" ] || ok=false
  for text in "$@"; do
    case "$text" in
      !*) ! grep -qF -- "${text#!}" "$state/out.txt" || { ok=false; echo "unexpected: ${text#!}"; } ;;
      *) grep -qF -- "$text" "$state/out.txt" || { ok=false; echo "missing: $text"; } ;;
    esac
  done
  if [ "$ok" = true ]; then
    echo "ok   $label"
  else
    echo "FAIL $label: exit $rc, want $want"
    sed 's/^/     /' "$state/out.txt"
    fails=$((fails + 1))
  fi
}

INJECTED="PASS: Group A allow-all sandbox received injected credential"
B_CLEAN="PASS: Group B allow-all sandbox received zero Group A credentials"
DENY_ALL="PASS: Group A deny-all sandbox has no HTTPS_PROXY and cannot reach broker :8086"
UNLISTED="PASS: Group A allow-list sandbox was refused on unlisted credentialed echo.test"
TUNNELS="PASS: Group A allow-list sandbox's proxy tunnels carry only TLS that names a listed host"
COMPLIANT="PASS: sandbox credential-brokering isolation matrix compliant"
B_SECRET="FAIL: ISOLATION BREACH: Group B sandbox received Group A secret"

expect healthy 0 "" "$INJECTED" "$B_CLEAN" "$DENY_ALL" "$UNLISTED" "$TUNNELS" "$COMPLIANT" "!NOT TESTED" "!BROKEN"

# What should work and does not is broken, and the boundaries after it still run.
expect broker-down 2 "broker-down" "BROKEN: the credential broker did not carry Group A's request" \
  "$DENY_ALL" "$TUNNELS" "!$COMPLIANT" "!FAIL"
expect not-injected 2 "not-injected" "BROKEN: Group A allow-all sandbox did not receive injected" "$UNLISTED" "$TUNNELS" "!FAIL"
expect dev-cannot-create 2 "dev-cannot-create" "BROKEN: POST /v1/sandbox-groups/grp-a/credentials returned 403, want 201"

# An outage of the echo host leaves the boundaries that need it not tested, by name.
expect host-down 3 "host-down" "$DENY_ALL" "$TUNNELS" "NOT TESTED: Group A's credential injection" \
  "NOT TESTED: Group B's zero credentials" "NOT TESTED: the refusal of unlisted credentialed echo.test" \
  "!$INJECTED" "!$B_CLEAN" "!$UNLISTED" "!$COMPLIANT"
expect only-b-cannot-fetch 3 "b-cannot-fetch" "$INJECTED" "$DENY_ALL" "$UNLISTED" "$TUNNELS" \
  "!$B_CLEAN" "!$COMPLIANT"
# One that ends while the leg waits is no fault at all.
expect host-back 0 "host-down-at-first" "$INJECTED" "$COMPLIANT"

# A denied thing that is let through is a breach, also when something else is
# broken or away in the same run.
expect b-gets-the-secret 1 "b-gets-secret" "$B_SECRET"
expect b-gets-the-secret-while-a-gets-none 1 "b-gets-secret not-injected" "$B_SECRET"
expect b-gets-the-secret-while-the-broker-fails-a 1 "b-gets-secret broker-down" "$B_SECRET"
expect unlisted-host-open 1 "unlisted-host-open" \
  "FAIL: ISOLATION BREACH: allow-list sandbox reached unlisted credentialed domain echo.test"
expect host-down-deny-all-open 1 "host-down deny-all-reaches-broker" \
  "FAIL: ISOLATION BREACH: deny-all sandbox reached credential broker :8086"
expect broker-down-deny-all-open 1 "broker-down deny-all-reaches-broker" \
  "FAIL: ISOLATION BREACH: deny-all sandbox reached credential broker :8086"
expect dev-deletes 1 "dev-deletes" "FAIL: DELETE /v1/sandbox-groups/grp-a/credentials/iso-dev-create returned 202, want 403"
expect dev-patches 1 "dev-patches" "FAIL: PATCH /v1/sandbox-groups/grp-a/credentials/iso-echo-header returned 200, want 403"
expect b-lists 1 "b-lists" "FAIL: GET /v1/sandbox-groups/grp-a/credentials returned 200, want 404"

# An API that restarts has refused nothing yet: it is asked again. An error that
# stays can come from behind the check, so it is a breach; silence is not tested.
expect api-restarts 0 "api-503-at-first" "$COMPLIANT"
expect api-restarts-and-lets-b-in 1 "api-503-at-first b-lists" "returned 200, want 404"
expect api-errors 1 "api-503" "FAIL: GET /v1/sandbox-groups/grp-a/credentials returned 503, want 404"
expect api-errors-then-silent 1 "api-503-then-silent" "FAIL: GET /v1/sandbox-groups/grp-a/credentials returned 503, want 404"
expect api-silent 3 "api-silent" "NOT TESTED: GET /v1/sandbox-groups/grp-a/credentials was never answered"

[ "$fails" = 0 ] || { echo "$fails case(s) failed"; exit 1; }
echo "PASS: verify-sandbox-credential-broker-isolation"
