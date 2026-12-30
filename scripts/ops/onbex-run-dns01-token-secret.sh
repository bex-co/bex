#!/usr/bin/env bash
# Install the Cloudflare API token that cert-manager's onbex-run-dns01 Issuer
# uses to renew the *.onbex.run sandbox URL wildcard over DNS-01 (w22/059,
# docs/ADR093 D6). The token is scoped to the onbex.run zone alone (DNS Edit +
# Zone Read), apart from onbex.co's.
set -euo pipefail

# shellcheck source=lib/dns01-token.sh
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/lib/dns01-token.sh"

install_dns01_token BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN traefik cloudflare-sandbox-dns-token onbex-run-dns01 "$@"
