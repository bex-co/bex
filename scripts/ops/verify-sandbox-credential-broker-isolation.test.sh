#!/usr/bin/env bash
# Self-test for scripts/ops/verify-sandbox-credential-broker-isolation.sh: a
# broker fault fails it (exit 1), an outage of the third-party echo host does not
# (exit 2), and the checks that do not need that host run either way. A stub curl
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
      if broken host-down-at-first && [ ! -e "$STATE/fetched-once" ]; then
        touch "$STATE/fetched-once"
        answer 22 000 502
      fi
      if broken host-down || broken broker-down; then answer 22 000 502; fi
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
  "dev POST /v1/sandbox-groups/grp-a/credentials") code=201 ;;
  "dev DELETE /v1/sandbox-groups/grp-a/credentials/"*) code=403 ;;
  "dev PATCH /v1/sandbox-groups/grp-a/credentials/"*) code=403 ;;
  "owner-b GET /v1/sandbox-groups/grp-a/credentials") code=404 ;;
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
chmod +x "$tmp/bin/curl"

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

expect healthy 0 "" "$INJECTED" "$B_CLEAN" "$DENY_ALL" "$UNLISTED" "$TUNNELS" "$COMPLIANT" "!SKIP"
expect broker-down 1 "broker-down" "FAIL: the credential broker did not carry Group A's request"
expect host-down 2 "host-down" "$DENY_ALL" "$TUNNELS" "NOTICE: third-party echo endpoint" \
  "!$INJECTED" "!$B_CLEAN" "!$UNLISTED" "!$COMPLIANT"
expect host-down-deny-all-open 1 "host-down deny-all-reaches-broker" \
  "FAIL: ISOLATION BREACH: deny-all sandbox reached credential broker :8086"
expect only-b-cannot-fetch 2 "b-cannot-fetch" "$INJECTED" "$DENY_ALL" "$UNLISTED" "$TUNNELS" \
  "!$B_CLEAN" "!$COMPLIANT"
# An outage that ended between the two groups' fetches is not a broker fault.
expect host-back-after-first-fetch 0 "host-down-at-first" "$INJECTED" "$COMPLIANT"
# The checks that need the host still see what they look for.
expect b-gets-the-secret 1 "b-gets-secret" "FAIL: ISOLATION BREACH: Group B sandbox received Group A secret"
expect unlisted-host-open 1 "unlisted-host-open" \
  "FAIL: ISOLATION BREACH: allow-list sandbox reached unlisted credentialed domain echo.test"

[ "$fails" = 0 ] || { echo "$fails case(s) failed"; exit 1; }
echo "PASS: verify-sandbox-credential-broker-isolation"
