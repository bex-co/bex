#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/admission-refusals-count-every-policy.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The log shipper counts a controller's refusals for AdmissionPolicyRefusals by
# the policies it names, and a policy it does not name is refused in silence.
echo "==> the log shipper counts the refusals of every bex admission policy"
deployed="$(yq -N 'select(.kind == "ValidatingAdmissionPolicy" and (.metadata.name | test("^bex-"))) | .metadata.name' "$(gitops_render prod-apps)" | sort)"
counted="$(yq 'select(.kind == "Application" and .metadata.name == "log-shipper") | .spec.source.helm.values' "$(gitops_render prod-apps)" |
  sed -n '/loki\.process "admission_refusal_metrics" {/,/forward_to/p' | sed -n '/string\.join(\[/,/\], "|")/s/^ *"\(.*\)",$/\1/p' | sort)"
same "$deployed" "$counted" \
  "admission_refusal_metrics in deploy/gitops/base/log-shipper.yaml must name exactly the bex-* ValidatingAdmissionPolicies that production deploys"
