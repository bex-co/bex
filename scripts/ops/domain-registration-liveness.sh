#!/usr/bin/env bash
# Production liveness for the registration of the domains bex serves on. When
# one lapses, every address under it stops answering, and nothing else says so
# beforehand: the edge probes fail only once it has happened.
#
# It asks each domain's registry what scripts/ops/lib/domain-registration.sh
# checks. wildcard-delegation-liveness.sh asks the same about bexdns.com.
#
# The .co registry was not seen to report a lapse it has renewed by itself for
# the registrar (.run does). A lapsed .co name can then show a year more, so
# only the warning before the date is certain there.
#
# Usage:   scripts/ops/domain-registration-liveness.sh
# Exit:    0 = every domain holds
#          1 = one does not: renew it, or set its name servers back
#          2 = none is known to be broken, but a registry could not be asked
#
# No `set -e`: exit 1 is a claim about production, so nothing but the last line
# may make it.
set -uo pipefail
cd "$(dirname "$0")/../.." || exit 2
# shellcheck source=scripts/ops/lib/domain-registration.sh
. scripts/ops/lib/domain-registration.sh

# IANA lists each registry's address in https://data.iana.org/rdap/dns.json, but
# not .co's. Both answer 404 at a wrong address too, so a 404 is `unknown`.
CO=https://rdap.registry.co/co
RUN=https://rdap.identitydigital.services/rdap

check_registration bex.co "$CO" unknown     # the dashboard and the API
check_registration onbex.co "$CO" unknown   # every App's own address
check_registration onbex.run "$RUN" unknown # every sandbox URL
finish "bex.co, onbex.co and onbex.run stay registered and on Cloudflare"
