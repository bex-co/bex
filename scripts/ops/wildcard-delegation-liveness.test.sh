#!/usr/bin/env bash
# Self-test for scripts/ops/wildcard-delegation-liveness.sh (w4/881): a lapsed
# or soon-lapsing domain and a refused token must each fail it, an answer it
# could not get must not, and it may neither ask about a tenant nor let the
# token out. Stubs stand in for the cluster, the registry and Cloudflare.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
token="cfat_fixture-$$-not-a-credential"

mkdir "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'K'
#!/usr/bin/env bash
echo "kubectl $*" >>"$FIXTURE/calls"
[ ! -e "$FIXTURE/kubectl.error" ] || { cat "$FIXTURE/kubectl.error" >&2; exit 1; }
printf '%s' "$(cat "$FIXTURE/token")" | base64 | tr -d '\n'
K
# The answer to a URL is $FIXTURE/{registry,cloudflare}.{json,http}; no .http
# file is a connection that never answered.
cat >"$tmp/bin/curl" <<'C'
#!/usr/bin/env bash
for arg in "$@"; do
  case "$arg" in https://*) url="$arg" ;; esac
  [ "${prev:-}" != -o ] || out="$arg"
  prev="$arg"
done
echo "curl $url" >>"$FIXTURE/calls"
printf '%s\n' "$@" >>"$FIXTURE/argv"
case "$url" in
  https://rdap.verisign.com/*) from=registry ;;
  https://api.cloudflare.com/*) from=cloudflare; cat >"$FIXTURE/stdin" ;;
esac
[ -e "$FIXTURE/$from.http" ] || { echo "curl: (28) Operation timed out" >&2; exit 28; }
cat "$FIXTURE/$from.json" >"$out"
cat "$FIXTURE/$from.http"
C
chmod +x "$tmp/bin/kubectl" "$tmp/bin/curl"

# registry <days left> <status, comma-separated> <name server...>
registry() {
  local days="$1" states="$2"
  shift 2
  jq -n --argjson days "$days" --arg states "$states" '
    {status: ($states | split(",")), nameservers: ($ARGS.positional | map({ldhName: .})),
     events: [{eventAction: "registration", eventDate: "2026-12-28T22:19:18Z"},
              {eventAction: "expiration", eventDate: (now + $days * 86400 + 3600 | floor | todateiso8601)}],
     entities: [{roles: ["registrar"], vcardArray: ["vcard", [["version", {}, "text", "4.0"], ["fn", {}, "text", "Example Registrar"]]]}]}' \
    --args "$@" >"$FIXTURE/registry.json"
  printf 200 >"$FIXTURE/registry.http"
}
# cloudflare <http> <body>
cloudflare() {
  printf '%s' "$1" >"$FIXTURE/cloudflare.http"
  printf '%s' "$2" >"$FIXTURE/cloudflare.json"
}
zone() { # <status> <permission>
  printf '{"success":true,"errors":[],"result":[{"name":"bexdns.com","status":"%s","permissions":["#zone:read","%s"]}]}' "$1" "$2"
}
healthy() {
  FIXTURE="$(mktemp -d "$tmp/fixture.XXXXXX")"
  export FIXTURE
  printf '%s' "$token" >"$FIXTURE/token"
  registry 364 "client transfer prohibited" AJAY.NS.CLOUDFLARE.COM RITA.NS.CLOUDFLARE.COM
  cloudflare 200 "$(zone active '#dns_records:edit')"
}
# check <label> <want exit code> <line the output must hold>
check() {
  local out rc=0
  out="$(PATH="$tmp/bin:$PATH" bash "$here/wildcard-delegation-liveness.sh" 2>&1)" || rc=$?
  if [ "$rc" != "$2" ] || ! grep -qF -- "$3" <<<"$out"; then
    echo "FAIL: $1: exit $rc, want $2 and '$3' in: $out" >&2
    fails=$((fails + 1))
  elif grep -qF -- "$token" - "$FIXTURE/argv" <<<"$out"; then
    echo "FAIL: $1: the token is in the output or in curl's argv" >&2
    fails=$((fails + 1))
  else
    echo "ok: $1"
  fi
}

healthy; check "both hold" 0 "PASS: wildcard custom domains can issue"
grep -qF "Bearer $token" "$FIXTURE/stdin" || { echo "FAIL: Cloudflare was not asked with cert-manager's token" >&2; fails=$((fails + 1)); }
# One tenant's broken _acme-challenge CNAME fails nothing: these are all the
# questions there are, and none is about a tenant.
want="curl https://rdap.verisign.com/com/v1/domain/bexdns.com
kubectl -n cert-manager get secret acme-delegation-dns-token --ignore-not-found -o jsonpath={.data.api-token}
curl https://api.cloudflare.com/client/v4/zones?name=bexdns.com"
[ "$(cat "$FIXTURE/calls")" = "$want" ] || { echo "FAIL: it asks something else: $(cat "$FIXTURE/calls")" >&2; fails=$((fails + 1)); }

echo "the domain"
healthy; registry 31 active a.ns.cloudflare.com; check "31 days left is enough" 0 "(31 days)"
healthy; registry 30 active a.ns.cloudflare.com; check "a soon-lapsing domain" 1 "FAIL: bexdns.com has 30 days of registration left; renew it at Example Registrar"
healthy; registry -3 active a.ns.cloudflare.com; check "a lapsed domain" 1 "FAIL: bexdns.com has -3 days"
healthy; registry 362 "client transfer prohibited,auto renew period" a.ns.cloudflare.com; check "a lapsed domain the registry renewed for its registrar" 1 "as: auto renew period"
healthy; registry 335 "client hold,redemption period" a.ns.cloudflare.com; check "a lapsed domain on hold" 1 "as: client hold, redemption period"
healthy; printf 404 >"$FIXTURE/registry.http"; check "a domain nobody holds" 1 "FAIL: bexdns.com is not registered any more"
healthy; registry 364 active a.ns.cloudflare.com dns1.parking.example; check "name servers moved off Cloudflare" 1 "FAIL: bexdns.com is not delegated to Cloudflare"
healthy; registry 364 active a.ns.cloudflare.com.example; check "a name server that only looks like Cloudflare's" 1 "FAIL: bexdns.com is not delegated to Cloudflare"
healthy; registry 364 inactive; check "no name servers" 1 "FAIL: bexdns.com is not delegated to Cloudflare"

echo "the token"
healthy; cloudflare 403 '{"success":false,"errors":[{"code":9109,"message":"Invalid access token"}],"result":null}'
check "a refused token" 1 "FAIL: Cloudflare refuses the token (HTTP 403): 9109 Invalid access token"
healthy; cloudflare 200 '{"success":true,"errors":[],"result":[]}'; check "a zone gone from the account" 1 "FAIL: the token sees no zone bexdns.com"
healthy; cloudflare 200 "$(zone moved '#dns_records:edit')"; check "a zone Cloudflare no longer serves" 1 "as moved"
healthy; cloudflare 200 "$(zone active '#dns_records:read')"; check "a token that may only read" 1 "FAIL: the token may no longer edit DNS records"
healthy; : >"$FIXTURE/token"; check "no token in the cluster" 1 "FAIL: cert-manager has no token"

echo "an answer it could not get"
healthy; rm "$FIXTURE/registry.http"; check "a registry that is down" 2 "UNKNOWN: the .com registry did not answer"
healthy; printf 503 >"$FIXTURE/registry.http"; check "a registry error" 2 "(HTTP 503)"
healthy; echo '<html>' >"$FIXTURE/registry.json"; check "a registry answer it cannot read" 2 "UNKNOWN: the .com registry gave no usable answer"
healthy; rm "$FIXTURE/cloudflare.http"; check "Cloudflare down" 2 "UNKNOWN: Cloudflare did not answer"
healthy; cloudflare 403 '<html>error code: 1010</html>'; check "an edge's error page is no refusal" 2 "UNKNOWN: Cloudflare gave no usable answer about bexdns.com (HTTP 403)"
healthy; cloudflare 500 '{"success":false,"errors":[{"code":10001,"message":"internal"}]}'; check "a Cloudflare error is no refusal" 2 "(HTTP 500)"
healthy; echo "connection refused" >"$FIXTURE/kubectl.error"; check "an unreachable cluster" 2 "UNKNOWN: could not read cert-manager's token"
healthy; rm "$FIXTURE/registry.http"; cloudflare 403 '{"success":false,"errors":[{"code":1000,"message":"Invalid API Token"}]}'
check "a refused token counts though the registry is down" 1 "FAIL: Cloudflare refuses the token"

[ "$fails" = 0 ] || { echo "wildcard-delegation-liveness.test.sh: $fails failed" >&2; exit 1; }
echo "PASS: wildcard-delegation-liveness.sh"
