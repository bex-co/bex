# shellcheck shell=bash
# How a liveness script asks a registry whether bex's domain stays registered,
# and how it reports. Sourced by wildcard-delegation-liveness.sh (bexdns.com)
# and domain-registration-liveness.sh (bex.co, onbex.co, onbex.run). Sourcing it
# makes a temporary file and takes the EXIT trap that removes it.
#
#   check_registration <domain> <the registry's RDAP base URL> <broken|unknown>
#   finish <what a pass means>
#
# The script's exit code is finish's: 1 = something is broken, 2 = nothing is
# known to be, but something could not be asked, 0 = all holds.
MIN_DAYS=30

answer="$(mktemp)" || exit 2
trap 'rm -f "$answer"' EXIT
broken=0 unknown=0
broken() { echo "FAIL: $1"; broken=1; }
unknown() { echo "UNKNOWN: $1"; unknown=1; }
finish() {
  if [ "$broken" = 1 ]; then exit 1; fi
  if [ "$unknown" = 1 ]; then exit 2; fi
  echo "PASS: $1"
}

# fetch <curl or a bex_curl_bearer call> <url>: the answer's body to $answer,
# its HTTP status to stdout. curl itself retries a timeout, a 429 and a 5xx.
fetch() {
  "$@" -sS --max-time 20 --retry 3 --retry-delay 10 --retry-connrefused -o "$answer" -w '%{http_code}'
}

# Broken: 30 days of registration or less, a hold, a lapse the registry reports,
# or name servers that are not Cloudflare's. The last argument is what a 404
# makes it: `broken` where it can only mean that nobody holds the domain,
# `unknown` where a wrong base URL is answered the same way.
check_registration() {
  local domain="$1" base="$2" on_404="$3" registry=".${1##*.} registry"
  local http fields days expires registrar states servers
  http="$(fetch curl "$base/domain/$domain")" \
    || { unknown "the $registry did not answer about $domain"; return; }
  if [ "$http" = 404 ]; then
    case "$on_404" in
      broken) broken "$domain is not registered any more" ;;
      *) unknown "the $registry answered 404 about $domain: its RDAP address has changed, or the domain is not registered any more" ;;
    esac
    return
  fi
  # Some registries write fractional seconds, which fromdateiso8601 refuses.
  fields="$([ "$http" = 200 ] && jq -er '
    (.events[] | select(.eventAction == "expiration") | .eventDate | sub("\\.[0-9]+"; "")) as $expires
    | [((($expires | fromdateiso8601) - now) / 86400 | floor),
       $expires,
       ([.entities[]? | select(.roles | index("registrar")) | .vcardArray[1][] | select(.[0] == "fn") | .[3]][0] // "its registrar"),
       # The registry renews a lapsed domain by itself and takes that back when
       # the registrar gives it up, so "auto renew period" is a lapse too, with
       # an expiry date a year away.
       ([.status[]? | select(IN("client hold", "server hold", "auto renew period", "redemption period", "pending delete"))] | join(", ") | if . == "" then "none" else . end),
       ([.nameservers[]?.ldhName | ascii_downcase] | sort | join(" ") | if . == "" then "none" else . end)]
    | @tsv' "$answer" 2>/dev/null)" \
    || { unknown "the $registry gave no usable answer about $domain (HTTP $http)"; return; }
  IFS=$'\t' read -r days expires registrar states servers <<<"$fields"

  echo "$domain: registered until $expires ($days days) at $registrar; name servers: $servers"
  [ "$days" -gt "$MIN_DAYS" ] || broken "$domain has $days days of registration left; renew it at $registrar"
  [ "$states" = none ] || broken "the registry reports $domain as: $states; renew it at $registrar"
  if [ "$servers" = none ] || grep -qvE '\.ns\.cloudflare\.com$' <<<"${servers// /$'\n'}"; then
    broken "$domain is not delegated to Cloudflare; set its name servers back at $registrar"
  fi
}
