#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/snapshot-push-secret-belongs-to-the-operator.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The operator writes the snapshot commit Jobs' registry credential
# (lego/operator/internal/registry/snapshot_push_creds.go), so it needs Secrets
# in the Jobs' namespace, nobody else does, and the namespace and Secret it
# writes must be the ones the OpenSandbox controller's Jobs use.
echo "==> the operator, and nobody else, keeps the snapshot Jobs' push Secret"
sources="$(gitops_render argo-sources)"
code=lego/operator/internal/registry/snapshot_push_creds.go
constant() { sed -nE "s/^[[:space:]]*$1[[:space:]]*= \"([^\"]+)\"\$/\1/p" "$code"; }
namespace="$(constant SnapshotJobNamespace)"

args="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "opensandbox-controller-manager") |
  .spec.template.spec.containers[].args[]' "$sources")"
for want in "--snapshot-job-namespace=$namespace" "--snapshot-push-secret=$(constant SnapshotPushSecretName)"; do
  grep -xF -- "$want" <<<"$args" >/dev/null \
    || { echo "FAIL: the OpenSandbox controller does not run with $want, which $code writes" >&2; fail=1; }
done

bindings="$(namespace="$namespace" yq -N 'select(.kind == "RoleBinding" and .metadata.namespace == strenv(namespace)) |
  .roleRef.kind + "/" + .roleRef.name + " -> " + ([.subjects[] | .kind + " " + .namespace + "/" + .name] | join(", "))' "$sources" | sort)"
expected='ClusterRole/bex-operator-snapshot-pull -> ServiceAccount bex-system/bex-controller-manager
Role/opensandbox-snapshot-jobs -> ServiceAccount opensandbox-system/opensandbox-controller-manager'
if [ "$bindings" != "$expected" ]; then
  echo "FAIL: the RoleBindings in $namespace are not the operator's on Secrets and the controller's on Jobs:" >&2
  diff <(echo "$expected") <(echo "$bindings") >&2 || :
  fail=1
fi
jobs="$(namespace="$namespace" yq -N 'select(.kind == "Role" and .metadata.namespace == strenv(namespace)) | .rules[].resources[]' "$sources" | sort -u | paste -sd, -)"
[ "$jobs" = "events,jobs,jobs/status,pods" ] \
  || { echo "FAIL: the controller's Role in $namespace covers '$jobs', want its Jobs, their Pods and Events" >&2; fail=1; }
