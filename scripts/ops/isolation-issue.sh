#!/usr/bin/env bash
# isolation-issue.sh — opens or closes the tracking issue of one leg of the
# isolation matrix (.github/workflows/isolation-matrix.yml), by the code its
# verifier ended with (scripts/ops/lib/verify-outcome.sh):
#
#   isolation-issue.sh <tenant|sandbox|broker> <exit code> <output file>
#
#   0              closes the leg's issues
#   2  broken      <leg label>-broken: no boundary failed
#   3  not tested  <leg label>-untested: no boundary failed, some were not tried
#   anything else  <leg label>-down: a breach, 1 and any code nobody declared
#
# Only a run that passed closes an issue: one that stopped early has shown
# nothing about what an earlier run found. The issue is public, so <output file>
# is what scripts/ops/lib/public_log.py left of the verifier's output.
set -euo pipefail

usage() {
  echo "usage: $0 tenant|sandbox|broker <exit code> <output file>" >&2
  exit 2
}
[ $# = 3 ] || usage
leg=$1 code=$2 output=$3
issue() { bash "$(dirname "$0")/lib/tracking-issue.sh" "$@"; }

case "$leg" in
  tenant)
    label=tenant-isolation what="Tenant isolation matrix"
    ran="The weekly ADR043 tenant-isolation matrix failed on production (exit $code). The failing probe names are in the output below."
    breach="A failed DENY probe means one tenant can reach something it must not — treat as a live isolation breach, not a flaky test. First suspect is a policy whose selector no longer matches the pods it names (the CEL-vs-native-selector class found in w3/m35): compare the CiliumNetworkPolicy/NetworkPolicy selectors against the labels the operator actually stamps on tenant pods."
    down="A tenant-isolation DENY stopped denying (ADR043, w3/m83)"
    ;;
  sandbox)
    label=sandbox-isolation what="Sandbox isolation matrix"
    ran="The weekly sandbox isolation matrix failed on production (exit $code)."
    breach="These are adversarial checks across the owner/member/admin/cross-workspace matrix (docs/ADR042-sandbox-cluster-substrate.md, w3/m35). A failure means a principal reached a sandbox or credential outside its authorization."
    down="A sandbox boundary check failed on production (ADR042, w3/m83)"
    ;;
  broker)
    label=sandbox-broker-isolation what="Sandbox credential-brokering isolation leg"
    ran="The weekly sandbox credential-brokering isolation leg failed on production (exit $code)."
    breach="These checks verify cross-group non-injection, deny-all broker refusal, allow-list intersection, and split RBAC (docs/ADR122-sandbox-credential-brokering.md, docs/ADR123-security-review-sandbox-credentials.md). Treat a breach as P0."
    down="A sandbox credential-brokering isolation check failed on production (ADR122, w2/m536)"
    ;;
  *) usage ;;
esac

if [ "$code" = 0 ]; then
  for class in down broken untested; do
    issue close --label "$label-$class" --comment "$what: every check passed again on production."
  done
  exit 0
fi

# lines <verdict>: what the verifier said of it, its closing lists left out.
lines() { grep -E "^( *\[verify\] )?$1" "$output" | grep -v ' probes:$' || echo "(the output below does not name it)"; }
case "$code" in
  2)
    class=broken color=D93F0B title="$what broke on a step that is no boundary"
    description="A step that is no boundary failed; no denied thing was let through (ADR088)"
    body="$ran"$'\n\n'
    body+="**No boundary failed in this run.** What failed is a step that is none, such as something allowed that does not work:"$'\n\n```\n'"$(lines BROKEN)"$'\n```\n\n'
    body+="A step that later checks need ends the run, so a boundary with no PASS line below was not tried."
    ;;
  3)
    class=untested color=FBCA04 title="$what left boundaries untested on production"
    description="A boundary could not be tried; no denied thing was let through (ADR088)"
    body="$ran"$'\n\n'
    body+="**No boundary failed in this run, but these were not checked.** What each is tried against was not there, or its probe could not tell what it saw, and that was still so after three minutes:"$'\n\n```\n'"$(lines "NOT TESTED")"$'\n```'
    ;;
  *)
    class=down color=B60205 title="$what is red on production" description="$down"
    body="$ran"$'\n\n'"$breach A failure that does not say it is anything else counts as one."
    ;;
esac
if [ "$leg" != tenant ]; then
  body+=$'\n\n'"The wrapper removes its own fixtures on every exit path; if the run died mid-provision, confirm no \`m35-a-*\`/\`m35-b-*\` workspace or bootstrap client survives before closing."
fi
# GitHub refuses a body over 65,536 characters, and a refused issue is no alarm.
text="$(tail -c 50000 "$output" 2>/dev/null)" || text="(no output was kept: read the run's log)"
body+=$'\n\n'"Probe output:"$'\n\n```\n'"$text"$'\n```'

body_file="$(mktemp)"
trap 'rm -f "$body_file"' EXIT
printf '%s\n' "$body" >"$body_file"
echo "::error::$title (exit $code)"
issue open --label "$label-$class" --color "$color" --description "$description" --title "$title" --body-file "$body_file"
