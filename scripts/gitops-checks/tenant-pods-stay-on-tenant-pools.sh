#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/tenant-pods-stay-on-tenant-pools.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Production judges every Pod of a workspace, of the build namespaces and of the
# legacy apps namespace (deploy/gitops/base/tenant-pod-admission.yaml), and those of
# bex-build once more (build-pod-admission.yaml). In workspace namespaces the
# first only records, until the patch in
# deploy/gitops/overlays/prod/kustomization.yaml goes; then the one "Audit" here
# becomes "Deny,Audit".
echo "==> production judges every tenant Pod as it is created"
want="bex-build-pods Deny,Audit {\"matchLabels\":{\"kubernetes.io/metadata.name\":\"bex-build\"}}
bex-tenant-pods Audit {\"matchLabels\":{\"app.bex.co/regime\":\"hosting\"}}
bex-tenant-pods-shared Deny,Audit {\"matchExpressions\":[{\"key\":\"kubernetes.io/metadata.name\",\"operator\":\"In\",\"values\":[\"default\",\"bex-build\",\"bex-build-kpack\"]}]}"
got="$(yq -o=json -I=0 'select(.kind == "ValidatingAdmissionPolicyBinding" and (.spec.policyName == "bex-tenant-pods" or .spec.policyName == "bex-build-pods"))' \
  "$(gitops_render prod-apps)" | jq -r '"\(.metadata.name) \(.spec.validationActions | join(",")) \(.spec.matchResources.namespaceSelector | tojson)"' | sort)"
if [ "$got" != "$want" ]; then
  echo "FAIL: production must bind bex-tenant-pods and bex-build-pods as on the left (<), and binds it as on the right (>):" >&2
  diff <(printf '%s\n' "$want") <(printf '%s\n' "$got") >&2 || true
  fail=1
fi
