#!/usr/bin/env bash

# Shared certificate policy for the leaves the public edge serves: the onbex.co
# fallback and the onbex.run sandbox URL wildcard (w22/059). cert-manager issues
# and renews both (docs/ADR093); this library only checks what is observed at
# the edge.
#
# 14 days matches CertificateExpiringSoon. cert-manager starts renewing at one
# third of the lifetime (about 30 days on a 90-day certificate, 15 on a 45-day
# one), so a healthy edge never drops below this; a 30-day floor would fire
# during every normal renewal.
readonly ONBEX_TLS_MIN_VALIDITY_DAYS=14
readonly ONBEX_TLS_MIN_VALIDITY_SECONDS=$((ONBEX_TLS_MIN_VALIDITY_DAYS * 86400))

onbex_tls_certificate_details() {
  printf '%s' "$1" | openssl x509 -noout -subject -issuer -dates 2>/dev/null
  # Not -ext subjectAltName, which LibreSSL's x509 (macOS's /usr/bin/openssl)
  # lacks: the SAN's header and value lines as -text prints them under both.
  printf '%s' "$1" | openssl x509 -noout -text 2>/dev/null \
    | sed -n 's/^ *//; /^X509v3 Subject Alternative Name:/{p;n;s/^ *//;p;}'
}

# onbex_tls_has_wildcard_san DETAILS [ZONE]: the leaf names exactly *.ZONE
# (onbex.co by default; onbex.run for sandbox URLs, w22/059).
onbex_tls_has_wildcard_san() {
  local zone="${2:-onbex.co}"
  grep -Eq "DNS:\\*\\.${zone//./\\.}([,[:space:]]|\$)" <<<"$1"
}

onbex_tls_valid_for_minimum_window() {
  printf '%s' "$1" | openssl x509 \
    -checkend "$ONBEX_TLS_MIN_VALIDITY_SECONDS" -noout >/dev/null 2>&1
}
