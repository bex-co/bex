#!/usr/bin/env bash
# Production liveness for what every wildcard custom domain's certificate rests
# on (w4/881, docs/ADR005 § Wildcard domains): one domain bex registers and one
# Cloudflare token.
#
# If the domain lapses, its zone leaves Cloudflare or the token is refused, no
# tenant wildcard certificate is issued or renewed, and nothing in the cluster
# says so: the ClusterIssuer stays Ready (that is its ACME account), and the
# certificate alerts leave tenants' custom domains out, since a failure there is
# almost always the tenant's own DNS. So this asks about bex's side alone and
# reads nothing of a tenant's: one broken _acme-challenge CNAME cannot fail it.
#
# It asks two questions:
#
#   1. The .com registry: is the domain registered for more than 30 days yet, on
#      no hold, and delegated to Cloudflare?
#   2. Cloudflare, with the token cert-manager itself holds: is the zone there
#      and active, and may the token edit its DNS records? That token is an
#      account token, so /user/tokens/verify refuses it even while it works.
#
# Usage:   scripts/ops/wildcard-delegation-liveness.sh   # KUBECONFIG set
# Exit:    0 = both hold
#          1 = one does not: wildcard certificates will stop, or have stopped
#          2 = neither is known to be broken, but one could not be asked
#
# No `set -e`: exit 1 is a claim about production, so nothing but the last lines
# may make it.
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 2
# shellcheck source=scripts/ops/lib/curl-auth.sh
. scripts/ops/lib/curl-auth.sh

# scripts/gitops-checks/wildcard-domains-use-their-own-dns01-zone.sh keeps this
# the domain of production's BEX_ACME_DELEGATION_ZONE.
ZONE=bexdns.com
MIN_DAYS=30

answer="$(mktemp)" || exit 2
trap 'rm -f "$answer"' EXIT
broken=0 unknown=0
broken() { echo "FAIL: $1"; broken=1; }
unknown() { echo "UNKNOWN: $1"; unknown=1; }

# fetch <curl or a bex_curl_bearer call> <url>: the answer's body to $answer,
# its HTTP status to stdout. curl itself retries a timeout, a 429 and a 5xx.
fetch() {
  "$@" -sS --max-time 20 --retry 3 --retry-delay 10 --retry-connrefused -o "$answer" -w '%{http_code}'
}

check_registration() {
  local http fields days expires registrar states servers
  http="$(fetch curl "https://rdap.verisign.com/com/v1/domain/$ZONE")" \
    || { unknown "the .com registry did not answer about $ZONE"; return; }
  if [ "$http" = 404 ]; then
    broken "$ZONE is not registered any more"
    return
  fi
  fields="$([ "$http" = 200 ] && jq -er '
    (.events[] | select(.eventAction == "expiration") | .eventDate) as $expires
    | [((($expires | fromdateiso8601) - now) / 86400 | floor),
       $expires,
       ([.entities[]? | select(.roles | index("registrar")) | .vcardArray[1][] | select(.[0] == "fn") | .[3]][0] // "its registrar"),
       # The registry renews a lapsed domain by itself and takes that back when
       # the registrar gives it up, so "auto renew period" is a lapse too, with
       # an expiry date a year away.
       ([.status[]? | select(IN("client hold", "server hold", "auto renew period", "redemption period", "pending delete"))] | join(", ") | if . == "" then "none" else . end),
       ([.nameservers[]?.ldhName | ascii_downcase] | sort | join(" ") | if . == "" then "none" else . end)]
    | @tsv' "$answer" 2>/dev/null)" \
    || { unknown "the .com registry gave no usable answer about $ZONE (HTTP $http)"; return; }
  IFS=$'\t' read -r days expires registrar states servers <<<"$fields"

  echo "$ZONE: registered until $expires ($days days) at $registrar; name servers: $servers"
  [ "$days" -gt "$MIN_DAYS" ] || broken "$ZONE has $days days of registration left; renew it at $registrar"
  [ "$states" = none ] || broken "the registry reports $ZONE as: $states; renew it at $registrar"
  if [ "$servers" = none ] || grep -qvE '\.ns\.cloudflare\.com$' <<<"${servers// /$'\n'}"; then
    broken "$ZONE is not delegated to Cloudflare; set its name servers back at $registrar"
  fi
}

check_token() {
  local encoded token http verdict
  encoded="$(kubectl -n cert-manager get secret acme-delegation-dns-token --ignore-not-found -o 'jsonpath={.data.api-token}')" \
    || { unknown "could not read cert-manager's token from the cluster"; return; }
  # shellcheck disable=SC2034 # bex_curl_bearer reads it by name
  token="$(base64 -d <<<"$encoded")" || { broken "cert-manager's token is not readable base64"; return; }
  [ -n "$token" ] || { broken "cert-manager has no token: Secret cert-manager/acme-delegation-dns-token is missing or empty"; return; }
  http="$(fetch bex_curl_bearer token "https://api.cloudflare.com/client/v4/zones?name=$ZONE")" \
    || { unknown "Cloudflare did not answer about $ZONE"; return; }
  # Only Cloudflare's own JSON counts as a refusal: an edge's error page is no
  # verdict on the token.
  verdict="$(jq -er --arg http "$http" --arg zone "$ZONE" '
    if .success == true then
      (.result | map(select(.name == $zone))[0]) as $found
      | if $found == null then "FAIL the token sees no zone \($zone): it left the Cloudflare account, or the token is for another zone"
        elif $found.status != "active" then "FAIL Cloudflare reports the zone \($zone) as \($found.status), so its records answer nobody"
        elif ($found.permissions | type) == "array" and ($found.permissions | index("#dns_records:edit")) == null then "FAIL the token may no longer edit DNS records in \($zone)"
        else "OK" end
    elif .success == false and ($http | IN("400", "401", "403")) then
      "FAIL Cloudflare refuses the token (HTTP \($http)): \([.errors[]? | "\(.code) \(.message)"] | join("; "))"
    else empty end' "$answer" 2>/dev/null)" \
    || { unknown "Cloudflare gave no usable answer about $ZONE (HTTP $http)"; return; }
  case "$verdict" in
    OK) echo "$ZONE: the zone is active, and cert-manager's token may edit its records" ;;
    *) broken "${verdict#FAIL }" ;;
  esac
}

check_registration
check_token
if [ "$broken" = 1 ]; then exit 1; fi
if [ "$unknown" = 1 ]; then exit 2; fi
echo "PASS: wildcard custom domains can issue and renew their certificates"
