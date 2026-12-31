#!/usr/bin/env bash
# Self-test for scripts/ops/domain-registration-liveness.sh: a lapsing domain
# must fail it, each domain is judged by itself, and an answer it could not get
# must never read as a lapse. wildcard-delegation-liveness.test.sh covers the
# rest of the check they share. A stub stands in for the registries, with the
# dates as they write them.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

# The answer about a domain is $FIXTURE/<domain>.{json,http}; no .http file is
# a connection that never answered.
mkdir "$tmp/bin"
cat >"$tmp/bin/curl" <<'C'
#!/usr/bin/env bash
for arg in "$@"; do
  case "$arg" in https://*) url="$arg" ;; esac
  [ "${prev:-}" != -o ] || out="$arg"
  prev="$arg"
done
echo "$url" >>"$FIXTURE/calls"
from="$FIXTURE/${url##*/}"
[ -e "$from.http" ] || { echo "curl: (28) Operation timed out" >&2; exit 28; }
cat "$from.json" >"$out"
cat "$from.http"
C
chmod +x "$tmp/bin/curl"

# registered <domain> <days left> <fraction of a second> <status> [name server]
registered() {
  jq -n --argjson days "$2" --arg fraction "$3" --arg status "$4" --arg server "${5:-ajay.ns.cloudflare.com}" '
    {status: ["client transfer prohibited", $status], nameservers: [{ldhName: $server}],
     events: [{eventAction: "expiration",
               eventDate: (now + $days * 86400 + 3600 | floor | todateiso8601 | sub("Z$"; $fraction + "Z"))}],
     entities: [{roles: ["registrar"], vcardArray: ["vcard", [["fn", {}, "text", "Example Registrar"]]]}]}' \
    >"$FIXTURE/$1.json"
  printf 200 >"$FIXTURE/$1.http"
}
not_found() {
  echo '{"errorCode":404,"title":"Object not found"}' >"$FIXTURE/$1.json"
  printf 404 >"$FIXTURE/$1.http"
}
healthy() {
  FIXTURE="$(mktemp -d "$tmp/fixture.XXXXXX")"
  export FIXTURE
  registered bex.co 260 .0 active
  registered onbex.co 911 .0 active
  registered onbex.run 362 .904 "add period"
}
# check <label> <want exit code> <its FAIL and UNKNOWN lines, or the PASS line>
check() {
  local out got rc=0
  out="$(PATH="$tmp/bin:$PATH" bash "$here/domain-registration-liveness.sh" 2>/dev/null)" || rc=$?
  got="$(grep -E '^(FAIL|UNKNOWN|PASS): ' <<<"$out" || true)"
  if [ "$rc" = "$2" ] && [ "$got" = "$3" ]; then
    echo "ok: $1"
  else
    printf 'FAIL: %s: exit %s, want %s and:\n%s\nin:\n%s\n' "$1" "$rc" "$2" "$3" "$out" >&2
    fails=$((fails + 1))
  fi
}
pass="PASS: bex.co, onbex.co and onbex.run stay registered and on Cloudflare"

healthy; check "all three hold, with fractional seconds" 0 "$pass"
# The registries learn the domains' names and nothing else.
want="https://rdap.registry.co/co/domain/bex.co
https://rdap.registry.co/co/domain/onbex.co
https://rdap.identitydigital.services/rdap/domain/onbex.run"
[ "$(cat "$FIXTURE/calls")" = "$want" ] || { echo "FAIL: it asks something else: $(cat "$FIXTURE/calls")" >&2; fails=$((fails + 1)); }

for domain in bex.co onbex.co onbex.run; do
  healthy; registered "$domain" 31 .0 active; check "$domain: 31 days left is enough" 0 "$pass"
  healthy; registered "$domain" 30 .904 active
  check "$domain: 30 days left is not" 1 "FAIL: $domain has 30 days of registration left; renew it at Example Registrar"
done
healthy; registered bex.co 30 .0 active; registered onbex.run 3 .0 active
check "two at once are both named" 1 "FAIL: bex.co has 30 days of registration left; renew it at Example Registrar
FAIL: onbex.run has 3 days of registration left; renew it at Example Registrar"
healthy; registered onbex.co 911 .0 "server hold"
check "a hold, however long is left" 1 "FAIL: the registry reports onbex.co as: server hold; renew it at Example Registrar"
healthy; registered onbex.run 364 .0 "auto renew period"
check "a lapse the .run registry renewed for the registrar" 1 "FAIL: the registry reports onbex.run as: auto renew period; renew it at Example Registrar"
healthy; registered bex.co 364 .0 active dns1.parking.example
check "a name parked by its registrar" 1 "FAIL: bex.co is not delegated to Cloudflare; set its name servers back at Example Registrar"

for domain in bex.co onbex.run; do
  healthy; not_found "$domain"
  check "$domain: a 404 is no lapse" 2 "UNKNOWN: the .${domain##*.} registry answered 404 about $domain: its RDAP address has changed, or the domain is not registered any more"
done
healthy; rm "$FIXTURE/bex.co.http" "$FIXTURE/onbex.co.http"
check "a registry that is down" 2 "UNKNOWN: the .co registry did not answer about bex.co
UNKNOWN: the .co registry did not answer about onbex.co"
healthy; echo '{"events":[{"eventAction":"expiration","eventDate":"17 September 2027"}]}' >"$FIXTURE/bex.co.json"
check "a date it cannot read" 2 "UNKNOWN: the .co registry gave no usable answer about bex.co (HTTP 200)"
healthy; rm "$FIXTURE/bex.co.http"; registered onbex.run 30 .904 active
check "a lapsing domain counts though another registry is down" 1 "UNKNOWN: the .co registry did not answer about bex.co
FAIL: onbex.run has 30 days of registration left; renew it at Example Registrar"

[ "$fails" = 0 ] || { echo "domain-registration-liveness.test.sh: $fails failed" >&2; exit 1; }
echo "PASS: domain-registration-liveness.sh"
