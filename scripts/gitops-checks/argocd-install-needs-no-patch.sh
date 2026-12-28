#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/argocd-install-needs-no-patch.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# deploy.yml applies Argo CD's manifest (scripts/ops/argocd-manifest.sh) with
# its scheduling on the platform pool in it. Patched in after the apply, it
# rolled all seven workloads twice in every deploy and restarted the controller
# each time (w33/042).
echo "==> Argo CD's manifest carries its scheduling, and nothing patches it in later (w33/042)"
render="$(gitops_render argocd-install)"
# <kind>/<name> <yes|no>, one line per object with a Pod template.
workloads="$(yq -o=json -I=0 . "$render" | jq -r '
  (if .kind == "Pod" then .spec
   elif .kind == "CronJob" then .spec.jobTemplate.spec.template.spec
   else .spec.template.spec? end) as $pod
  | select($pod.containers?)
  | "\(.kind)/\(.metadata.name) " + (if $pod.nodeSelector["bex.co/pool"] == "platform"
      and any($pod.tolerations[]?; . == {key: "bex.co/platform", operator: "Equal", value: "true", effect: "NoSchedule"})
    then "yes" else "no" end)')"
[ -n "$workloads" ] || { echo "FAIL: argocd-install renders no workload, so this check looks at nothing" >&2; fail=1; }
while read -r workload scheduled; do
  [ "$scheduled" != no ] || {
    echo "FAIL: $workload renders without the platform pool's nodeSelector and toleration; cover it in deploy/argocd/kustomization.yaml" >&2
    fail=1
  }
done <<<"$workloads"

# The test points this at a broken copy.
workflow="${DEPLOY_WORKFLOW:-.github/workflows/deploy.yml}"
grep -qF 'bash scripts/ops/argocd-manifest.sh >"$argo_manifest"' "$workflow" || {
  echo "FAIL: deploy.yml no longer applies the render of scripts/ops/argocd-manifest.sh" >&2
  fail=1
}
if grep -nE '^[^#]*(nodeSelector|tolerations|-n argocd patch (deploy|statefulset|sts))' "$workflow"; then
  echo "FAIL: deploy.yml patches a workload's scheduling after the apply; put it in deploy/argocd/kustomization.yaml" >&2
  fail=1
fi
