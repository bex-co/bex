#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/no-service-takes-external-ips.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Production refuses a Service an external IP it did not already have, whoever
# writes it and in every namespace (deploy/gitops/base/service-external-ips-admission.yaml).
echo "==> no Service on production takes an external IP"
same "binding bex-service-external-ips Deny,Audit in every namespace
policy bex-service-external-ips Fail services CREATE,UPDATE for every writer" \
  "$(yq -o=json -I=0 '
    select((.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-service-external-ips") or
      (.kind == "ValidatingAdmissionPolicyBinding" and .spec.policyName == "bex-service-external-ips"))' "$(gitops_render prod-apps)" | jq -r '
    def everywhere(selected): if selected then "in every namespace" else "in some namespaces" end;
    if .kind == "ValidatingAdmissionPolicyBinding" then
      "binding \(.metadata.name) \(.spec.validationActions | join(",")) \(everywhere((.spec.matchResources // {}) == {}))"
    else
      "policy \(.metadata.name) \(.spec.failurePolicy) \([.spec.matchConstraints.resourceRules[].resources[]] | join(",")) \([.spec.matchConstraints.resourceRules[].operations[]] | sort | join(",")) " +
      (if (.spec.matchConditions // []) == [] and (.spec.matchConstraints | (.namespaceSelector // {}) == {} and (.objectSelector // {}) == {})
       then "for every writer" else "for some writers" end)
    end' | sort)" \
  "production must refuse, for every writer in every namespace, a Service that takes an external IP"
