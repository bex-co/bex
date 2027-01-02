#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/disk-snapshot-location-agrees-across-operator-bex-api.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The operator writes disk snapshots and bex-api lists them, each at the place its
# own manifest names. Apart, customers see no snapshots and can restore none,
# while new ones are still taken.
echo "==> bex-api lists disk snapshots where the operator writes them"
render="$(gitops_render bex-operator-prod)"
location() { # DEPLOYMENT: NAME=value lines
  NAME="$1" yq -N 'select(.kind == "Deployment" and .metadata.name == strenv(NAME)) | .spec.template.spec.containers[].env[]? |
    select(.name | test("^BEX_DISK_SNAPSHOT_(ENDPOINT|BUCKET|REGION|PREFIX)$")) | .name + "=" + (.value // "(no value)")' "$render" | sort
}
operator="$(location bex-controller-manager)"
[ "$(grep -c '=.' <<<"$operator")" = 4 ] || {
  echo "FAIL: the operator must name its snapshots' endpoint, bucket, region and prefix, got: '$operator'" >&2
  fail=1
}
same "$operator" "$(location bex-api)" "bex-api must list disk snapshots where the operator writes them (lego/operator/config/api/deployment.yaml, lego/operator/config/manager/manager.yaml)"
