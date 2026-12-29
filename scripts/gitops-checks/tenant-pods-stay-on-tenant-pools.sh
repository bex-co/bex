#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/tenant-pods-stay-on-tenant-pools.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Production judges every Pod of a workspace, of bex-build and of the legacy
# apps namespace (deploy/gitops/base/tenant-pod-admission.yaml). It records only,
# until the patch in deploy/gitops/overlays/prod/kustomization.yaml goes; then
# "Audit" becomes "Deny,Audit" here.
echo "==> production judges every tenant Pod as it is created"
want="bex-tenant-pods Audit {\"matchLabels\":{\"app.bex.co/regime\":\"hosting\"}}
bex-tenant-pods-shared Audit {\"matchExpressions\":[{\"key\":\"kubernetes.io/metadata.name\",\"operator\":\"In\",\"values\":[\"default\",\"bex-build\"]}]}"
got="$(yq -o=json -I=0 'select(.kind == "ValidatingAdmissionPolicyBinding" and .spec.policyName == "bex-tenant-pods")' \
  "$(gitops_render prod-apps)" | jq -r '"\(.metadata.name) \(.spec.validationActions | join(",")) \(.spec.matchResources.namespaceSelector | tojson)"' | sort)"
if [ "$got" != "$want" ]; then
  echo "FAIL: production must bind bex-tenant-pods as on the left (<), and binds it as on the right (>):" >&2
  diff <(printf '%s\n' "$want") <(printf '%s\n' "$got") >&2 || true
  fail=1
fi
