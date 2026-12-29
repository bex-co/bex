#!/usr/bin/env bash
# Install the Cloudflare API token that cert-manager's onbex-dns01 Issuer uses
# to renew the *.onbex.co fallback wildcard over DNS-01 (docs/ADR093). The
# token is scoped to the onbex.co zone (DNS Edit + Zone Read).
set -euo pipefail

# shellcheck source=lib/dns01-token.sh
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/lib/dns01-token.sh"

install_dns01_token BEX_CLOUDFLARE_DNS_TOKEN traefik cloudflare-dns-token onbex-dns01 "$@"
