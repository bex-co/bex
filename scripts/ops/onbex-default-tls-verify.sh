#!/usr/bin/env bash
# Public synthetic for Traefik's unknown-host fallback certificate and 404:
# a first-level host of onbex.co, the Apps' domain, or of onbex.run, the
# sandbox URLs' (w22/059). An optional address is where to connect instead of
# the host's own DNS (the edge, before a DNS record leads there).
#   onbex-default-tls-verify.sh [HOST] [ADDRESS]
set -euo pipefail

script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/onbex-default-tls.sh
. "$script_dir/lib/onbex-default-tls.sh"

host="${1:-notfound.onbex.co}"
address="${2:-$host}"
[[ "$host" =~ ^[a-z0-9]([a-z0-9-]*[a-z0-9])?\.onbex\.(co|run)$ ]] || {
  echo "error: expected a first-level *.onbex.co or *.onbex.run hostname, got: $host" >&2
  exit 2
}
zone="${host#*.}"

for command in curl openssl; do
  command -v "$command" >/dev/null || {
    echo "error: missing required command: $command" >&2
    exit 1
  }
done

tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
# Written to pass under LibreSSL too, macOS's /usr/bin/openssl. Stdin is an
# empty pipe, not </dev/null: macOS's poll() answers /dev/null with POLLNVAL,
# and LibreSSL's s_client then prints "poll error" and exits 1 after a good
# handshake. -verify 10 is there because LibreSSL's -verify_return_error aborts
# on an untrusted chain only beside -verify.
if ! printf '' | openssl s_client -connect "$address:443" -servername "$host" \
  -verify 10 -verify_return_error -showcerts >"$tmp/handshake" 2>"$tmp/handshake.err"; then
  # OpenSSL names its failed lookup BIO_lookup_ex, LibreSSL getaddrinfo: no
  # record answered, as for *.onbex.run on 2026-12-30 (w22/182), so no
  # certificate was ever offered.
  if grep -qE 'BIO_lookup_ex|getaddrinfo' "$tmp/handshake.err"; then
    echo "error: $address does not resolve" >&2
  else
    echo "error: $host did not complete a publicly trusted TLS handshake" >&2
  fi
  sed -n '1,20p' "$tmp/handshake.err" >&2
  exit 1
fi
awk '/BEGIN CERTIFICATE/{show=1} show{print} /END CERTIFICATE/{exit}' \
  "$tmp/handshake" >"$tmp/leaf.crt"
openssl x509 -in "$tmp/leaf.crt" -noout >/dev/null 2>&1 || {
  echo "error: $host returned no parseable leaf certificate" >&2
  exit 1
}
leaf_certificate="$(<"$tmp/leaf.crt")"
certificate_details="$(onbex_tls_certificate_details "$leaf_certificate")"
# Not x509 -checkhost: LibreSSL has none, and OpenSSL 3.0's prints "does NOT
# match" but exits 0. Matching the SAN by hand is sound only because the
# hostname check at the top limits $host to one label under $zone, so a leaf
# covers it with a SAN of exactly $host or *.$zone and nothing else.
grep -Eiq "DNS:(${host//./\\.}|\\*\\.${zone//./\\.})([,[:space:]]|\$)" <<<"$certificate_details" || {
  echo "error: the fallback certificate does not cover $host" >&2
  exit 1
}
onbex_tls_has_wildcard_san "$certificate_details" "$zone" || {
  echo "error: $host is trusted but the fallback leaf lacks the exact *.$zone SAN" >&2
  exit 1
}
onbex_tls_valid_for_minimum_window "$leaf_certificate" || {
  echo "error: the fallback certificate expires inside $ONBEX_TLS_MIN_VALIDITY_DAYS days" >&2
  exit 1
}

status="$(curl --silent --show-error --output "$tmp/body" --write-out '%{http_code}' \
  --max-time 20 --connect-to "$host:443:$address:443" "https://$host/")"
[ "$status" = 404 ] || {
  echo "error: https://$host/ returned HTTP $status, expected the intentional 404" >&2
  exit 1
}

printf '%s\n' "$certificate_details"
echo "HTTP 404: https://$host/"
