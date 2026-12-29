#!/usr/bin/env bash
# Install the Cloudflare API token that cert-manager's letsencrypt-dns01-delegated
# ClusterIssuer uses to answer DNS-01 for wildcard custom domains (docs/ADR005
# § Wildcard domains). The token is scoped to the ACME delegation zone alone
# (DNS Edit + Zone Read), and cert-manager reads a ClusterIssuer's Secrets from
# its own namespace.
set -euo pipefail

# shellcheck source=lib/dns01-token.sh
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/lib/dns01-token.sh"

install_dns01_token BEX_ACME_DELEGATION_DNS_TOKEN cert-manager acme-delegation-dns-token letsencrypt-dns01-delegated "$@"
