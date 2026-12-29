#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/acme-challenge-alert-follows-the-limit.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# cert-manager works on at most maxConcurrentChallenges ACME challenges at once
# and reports neither the limit nor reaching it, so the alert repeats the number.
echo "==> AcmeChallengeSlotsNearlyFull fires at 75% of cert-manager's challenge limit"
limit="$(yq 'select(.kind == "Application" and .metadata.name == "cert-manager") | .spec.source.helm.values | from_yaml | .maxConcurrentChallenges' "$(gitops_render prod-apps)")"
if [[ ! "$limit" =~ ^[1-9][0-9]*$ ]]; then
  echo "FAIL: production's cert-manager Application sets no maxConcurrentChallenges (read '$limit')" >&2
  exit 1
fi
want="bex:acme_challenges_in_progress > $((limit * 3 / 4))"
got="$(yq '.groups[].rules[] | select(.alert == "AcmeChallengeSlotsNearlyFull") | .expr' deploy/gitops/base/rules/alerting_rules.yml)"
if [ "$got" != "$want" ]; then
  echo "FAIL: AcmeChallengeSlotsNearlyFull is '$got'; 75% of the limit of $limit is '$want'" >&2
  fail=1
fi
