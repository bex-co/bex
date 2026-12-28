#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/sandbox-snapshot-jobs-admission-knows-its-nodes.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# bex-sandbox-snapshot-jobs (deploy/gitops/overlays/prod) knows the OpenSandbox
# controller by its account, the registry it saves to, and a sandbox node by its
# name. With another account it would check no Job; with another registry, or a
# sandbox pool whose nodes it does not know, no sandbox could be saved. The
# policy itself runs against a real API server in
# lego/operator/internal/controller/sandbox_snapshot_job_admission_test.go.
echo "==> bex-sandbox-snapshot-jobs knows the OpenSandbox controller, its registry and every sandbox pool"
apps="$(gitops_render prod-apps)"
policy='select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-snapshot-jobs")'

controller="$(helm template opensandbox-controller deploy/gitops/charts/opensandbox-controller -n opensandbox-system \
  -f deploy/gitops/base/values/opensandbox-controller.values.yaml \
  -f deploy/gitops/overlays/prod/values/opensandbox-controller.values.yaml | yq 'select(.kind == "Deployment")')"
account="$(yq '.metadata.namespace + ":" + .spec.template.spec.serviceAccountName' <<<"$controller")"
matched="$(yq -N "$policy | .spec.matchConditions[].expression" "$apps")"
if [ "$matched" != "request.userInfo.username == 'system:serviceaccount:$account'" ]; then
  echo "FAIL: the policy matches '$matched', and the controller runs as system:serviceaccount:$account" >&2
  fail=1
fi

# The stricter policy, recorded only so far, is the one that names the registry.
registry="$(yq '.spec.template.spec.containers[].args[] | select(test("^--snapshot-registry=")) | sub("^[^=]*="; "")' <<<"$controller")"
if [ -z "$registry" ] || ! yq -N 'select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-snapshot-jobs-next") | .spec.validations[].expression' "$apps" \
  | grep -F -- ":${registry//./[.]}/' + c.args[1] + '/" >/dev/null; then
  echo "FAIL: the controller saves to '$registry', which is not the registry the policy lets a Job save to" >&2
  fail=1
fi

binding='select(.kind == "ValidatingAdmissionPolicyBinding" and .metadata.name == "bex-sandbox-snapshot-jobs")'
actions="$(yq -N "$binding | .spec.policyName + \" \" + (.spec.validationActions | join(\",\"))" "$apps")"
if [ "$actions" != "bex-sandbox-snapshot-jobs Deny,Audit" ]; then
  echo "FAIL: production must bind bex-sandbox-snapshot-jobs with Deny,Audit, not '$actions'" >&2
  fail=1
fi

nodes="$(yq -N "$policy | .spec.validations[].expression" "$apps" | sed -nE "s/^variables\.pod\.\?nodeName\.orValue\(''\)\.matches\('([^']+)'\)$/\1/p")"
[ -n "$nodes" ] || { echo "FAIL: the policy has no rule on the node's name" >&2; fail=1; exit; }
manifests=(infra/clusterapi/overlays/hetzner-caph/*.yaml)
sandbox="$(yq -N 'select(.kind == "KubeadmConfigTemplate") |
  select(.spec.template.spec.joinConfiguration | @json | test("bex\\.co/pool=sandbox")) | .metadata.name' "${manifests[@]}")"
[ -n "$sandbox" ] || { echo "FAIL: no bootstrap template labels its nodes bex.co/pool=sandbox" >&2; fail=1; }
while read -r pool machine bootstrap; do
  # Cluster API names a Cloud node after its pool, and CAPH a Robot server's
  # bm-bex-<server number>.
  node="$pool-abcde-fghij"
  [ "$machine" != HetznerBareMetalMachineTemplate ] || node=bm-bex-1234567
  is=no takes=no
  ! grep -qxF -- "$bootstrap" <<<"$sandbox" || is=yes
  ! [[ $node =~ $nodes ]] || takes=yes
  if [ "$is" != "$takes" ]; then
    echo "FAIL: MachineDeployment $pool (nodes like $node): sandbox pool $is, but a sandbox node to the policy $takes" >&2
    fail=1
  fi
done < <(yq -N 'select(.kind == "MachineDeployment") | [.metadata.name, .spec.template.spec.infrastructureRef.kind,
  .spec.template.spec.bootstrap.configRef.name] | join(" ")' "${manifests[@]}")
