#!/usr/bin/env bash
# Tests for scripts/oidc-issuer-verify.sh with kubectl, curl and the verifier
# stubbed: a healthy issuer passes, and each failure the script exists to catch
# (a token another workspace's issuer accepts, a claim off Render's template, a
# token without Render's groups, structured claims or jti, or with a preview's,
# discovery drifting from Render's, a malformed id answering, an edge refusing
# Python's urllib or Perl's LWP, the API's wrappers answering OPTIONS and adding
# their headers) fails it.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/oidc-issuer-verify.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

ws="tea-d98210cbbpdc73dcrkvg"
srv="srv-c0000000000000000000"
base=https://oidc.bex.test
export OIDC_ISSUER_BASE=$base RENDER_OIDC_BASE=https://oidc.render.test
export TEST_DIR=$tmp

mkdir -p "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'EOF'
#!/usr/bin/env bash
case "$*" in
  "-n bex-system exec deploy/bex-api -c api -- /api oidc-test-token "*) echo "minted-test-token" ;;
  *) echo "unexpected kubectl $*" >&2; exit 1 ;;
esac
EOF
cat >"$tmp/bin/verify" <<'EOF'
#!/usr/bin/env bash
issuer=$2
read -r token
[ "$token" = "minted-test-token" ] || { echo "wrong token" >&2; exit 1; }
if [ "$issuer" != "$OIDC_ISSUER_BASE/tea-d98210cbbpdc73dcrkvg" ] && [ "$TEST_MODE" != cross ]; then
  echo "oidc: id token issued by a different provider" >&2
  exit 1
fi
ws=tea-d98210cbbpdc73dcrkvg srv=srv-c0000000000000000000
sub="workspace:$ws:environment:default:service:$srv"
[ "$TEST_MODE" != sub ] || sub="$srv"
report=$(jq -cn --arg iss "$OIDC_ISSUER_BASE/$ws" --arg sub "$sub" --arg ws "$ws" --arg srv "$srv" \
  '{iss: $iss, sub: $sub, aud: ["bex-oidc-verify"], iat: 1000, exp: 4600,
    groups: ["workspace:\($ws)", "workspace:\($ws):environment:default", "workspace:\($ws):service:\($srv)"],
    workspace_id: $ws, environment_id: "default", service_id: $srv, is_preview: false, parent_service_id: null,
    jti: "8b7696d4-40d4-4bb6-a26a-36ad32f47a21",
    claims: ["aud", "environment_id", "exp", "groups", "iat", "is_preview", "iss", "jti", "service_id", "sub", "workspace_id"],
    kid: "k1", jwksKids: ["k1"]}')
case "$TEST_MODE" in
  # A token signed before Render's groups and structured claims (w41/m7).
  five) report=$(jq -c '.groups = null | .workspace_id = null | .environment_id = null | .service_id = null | .is_preview = null | .jti = null
    | .claims = ["aud", "exp", "iat", "iss", "sub"]' <<<"$report") ;;
  # A token signed before w41/m9: Render's ten claims less jti.
  nojti) report=$(jq -c '.jti = null | .claims -= ["jti"]' <<<"$report") ;;
  # A preview's claims, and is_preview as a string a CEL == false refuses.
  preview) report=$(jq -c '.is_preview = "false" | .parent_service_id = "srv-c00000000000000000g0" | .claims += ["parent_service_id"]
    | .groups[2] = "workspace:tea-d98210cbbpdc73dcrkvg:previews"' <<<"$report") ;;
esac
echo "$report"
EOF
cat >"$tmp/bin/curl" <<'EOF'
#!/usr/bin/env bash
out="" url="" agent=curl/8.5.0 method=GET
while [ "$#" -gt 0 ]; do
  case "$1" in
    -o) out=$2; shift 2 ;;
    -A) agent=$2; shift 2 ;;
    -X) method=$2; shift 2 ;;
    -sS | -D) shift ;;
    -) shift ;;
    *) url=$1; shift ;;
  esac
done
# Every answer carries the edge's own headers, which the comparison leaves out.
edge='date: Thu, 10 Dec 2026 16:00:00 GMT\r\nserver: cloudflare\r\ncf-ray: 0-SJC\r\n'
api=""
case "$TEST_MODE:$url" in
  *:"$RENDER_OIDC_BASE"*) edge="${edge}x-render-origin-server: Render\r\n" ;;
  # The API's wrappers around the issuer host (w8-routine/436).
  wrapped:*) api='content-security-policy: default-src none\r\nvary: Origin\r\n' ;;
esac
reply() { # reply <status> <headers> <body>
  printf "HTTP/2 %s\r\n${api}${2}${edge}\r\n" "$1"
  printf '%s' "$3" >"$out"
}
json() { reply 200 'content-type: application/json\r\ncache-control: public, max-age=300\r\nvary: Accept-Encoding\r\n' "$1"; }
not_found() { reply 404 'content-type: text/plain; charset=utf-8\r\nvary: Accept-Encoding\r\nx-content-type-options: nosniff\r\n' $'404 page not found\n'; }
discovery() {
  local iss=$1
  printf '{"issuer":"%s","jwks_uri":"%s/.well-known/jwks.json","response_types_supported":["id_token"],"subject_types_supported":["public"],"id_token_signing_alg_values_supported":["ES256"]}\n' "$iss" "$iss"
}
jwks='{"keys":[{"use":"sig","kty":"EC","kid":"k1","crv":"P-256","alg":"ES256","x":"x","y":"y"}]}'
# Cloudflare's Browser Integrity Check on the issuer's edge (w8-routine/435).
case "$TEST_MODE:$url:$agent" in
  "bic:$OIDC_ISSUER_BASE/"*:Python-urllib/* | "bic:$OIDC_ISSUER_BASE/"*:libwww-perl/*)
    printf 'HTTP/2 403\r\ncontent-type: text/plain; charset=UTF-8\r\ncache-control: private, max-age=0, no-store, no-cache, must-revalidate\r\nserver: cloudflare\r\n\r\n'
    printf 'error code: 1010' >"$out"
    exit 0 ;;
esac
path=${url#"$RENDER_OIDC_BASE"}
path=${path#"$OIDC_ISSUER_BASE"}
if [ "$method" != GET ]; then
  if [ "$method" = OPTIONS ] && [ -n "$api" ]; then
    reply 204 'vary: Access-Control-Request-Method\r\n' ""
    exit 0
  fi
  case "$path" in
    /tea-*/.well-known/openid-configuration | /tea-*/.well-known/jwks.json | /healthz) reply 405 'allow: GET\r\ncontent-length: 0\r\n' "" ;;
    *) not_found ;;
  esac
  exit 0
fi
case "$url" in
  */healthz) reply 200 'content-length: 0\r\n' "" ;;
  "$RENDER_OIDC_BASE/tea-c0000000000000000000/.well-known/openid-configuration") json "$(discovery "$RENDER_OIDC_BASE/tea-c0000000000000000000")" ;;
  "$RENDER_OIDC_BASE/tea-c0000000000000000000/.well-known/jwks.json") json "$jwks" ;;
  "$OIDC_ISSUER_BASE/tea-d98210cbbpdc73dcrkvg/.well-known/openid-configuration")
    if [ "$TEST_MODE" = drift ]; then
      json "$(discovery "$OIDC_ISSUER_BASE/tea-d98210cbbpdc73dcrkvg" | jq -c 'del(.subject_types_supported)')"
    else
      json "$(discovery "$OIDC_ISSUER_BASE/tea-d98210cbbpdc73dcrkvg")"
    fi ;;
  "$OIDC_ISSUER_BASE/tea-d98210cbbpdc73dcrkvg/.well-known/jwks.json") json "$jwks" ;;
  "$OIDC_ISSUER_BASE/tea-abc/.well-known/openid-configuration")
    if [ "$TEST_MODE" = malformed ]; then json "$(discovery "$OIDC_ISSUER_BASE/tea-abc")"; exit 0; fi
    not_found ;;
  *) not_found ;;
esac
EOF
chmod +x "$tmp/bin/"*
export PATH="$tmp/bin:$PATH" OIDC_VERIFY_BIN="$tmp/bin/verify"

run() { # run <mode> → exit code, output in $tmp/out
  set +e
  TEST_MODE=$1 bash "$script" "$ws" "$srv" >"$tmp/out" 2>&1
  local code=$?
  set -e
  return "$code"
}

if ! run good; then
  cat "$tmp/out" >&2
  echo "FAIL: a healthy issuer did not pass" >&2
  exit 1
fi
grep -q "every check passed for $base/$ws" "$tmp/out" || {
  cat "$tmp/out" >&2
  echo "FAIL: missing the success line" >&2
  exit 1
}
for agent in Python-urllib/3.12 libwww-perl/6.77; do
  grep -qF "PASS: User-Agent $agent gets Render's answers" "$tmp/out" || {
    cat "$tmp/out" >&2
    echo "FAIL: a healthy issuer was not checked as $agent" >&2
    exit 1
  }
done

grep -qF "PASS: OPTIONS /TEA/.well-known/jwks.json answers as Render's (405 [allow,content-length] allow=GET vary=)" "$tmp/out" || {
  cat "$tmp/out" >&2
  echo "FAIL: a healthy issuer's OPTIONS was not compared with Render's, edge headers left out" >&2
  exit 1
}

expect_failure() { # expect_failure <mode> <message fragment>
  if run "$1"; then
    cat "$tmp/out" >&2
    echo "FAIL: mode $1 passed, want a failure" >&2
    exit 1
  fi
  grep -qF "$2" "$tmp/out" || {
    cat "$tmp/out" >&2
    echo "FAIL: mode $1 failed without naming: $2" >&2
    exit 1
  }
}
expect_failure cross "accepted a token issued for $ws"
expect_failure sub "the verified claims are not Render's (differing: sub)"
expect_failure five "the verified claims are not Render's (differing: groups, workspace_id, environment_id, service_id, is_preview, missing environment_id, missing groups, missing is_preview, missing jti, missing service_id, missing workspace_id)"
expect_failure nojti "the verified claims are not Render's (differing: missing jti)"
expect_failure preview "the verified claims are not Render's (differing: groups, is_preview, unexpected parent_service_id)"
expect_failure drift "discovery differs from Render's"
expect_failure malformed "/tea-abc/.well-known/openid-configuration answers 200"
expect_failure bic "User-Agent Python-urllib/3.12: discovery|jwks 403"
grep -qF "User-Agent libwww-perl/6.77: discovery|jwks 403" "$tmp/out" || {
  cat "$tmp/out" >&2
  echo "FAIL: mode bic did not name libwww-perl's refusal" >&2
  exit 1
}
expect_failure wrapped "FAIL: OPTIONS /TEA/.well-known/jwks.json answers 204"
for fragment in "GET /TEA/.well-known/jwks.json answers 200 [cache-control,content-security-policy,content-type,vary] allow= vary=origin,accept-encoding, Render's 200 [cache-control,content-type,vary] allow= vary=accept-encoding" \
  "FAIL: OPTIONS / answers 204" "FAIL: POST /TEA/.well-known/openid-configuration answers 405 [allow,content-length,content-security-policy,vary]"; do
  grep -qF "$fragment" "$tmp/out" || {
    cat "$tmp/out" >&2
    echo "FAIL: mode wrapped did not name: $fragment" >&2
    exit 1
  }
done

if bash "$script" tea-abc "$srv" >/dev/null 2>&1; then
  echo "FAIL: a malformed workspace argument was accepted" >&2
  exit 1
fi
echo "oidc-issuer-verify.test.sh: ok"
