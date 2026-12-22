# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> datastore PriorityClass changes nothing but the compute quota (w2/m247)"
# bex-datastore exists only so tenant-compute-quota can exclude it. Any value
# but 0 changes scheduling between datastores and services (above 0 it would
# preempt tenant Pods); globalDefault would hand every classless service the
# exemption. The name is the Go contract both bex-api and the operator use.
datastore_pc="$(yq -N 'select(.kind == "PriorityClass") |
  [.metadata.name, .value, .globalDefault, .preemptionPolicy] | join("|")' \
  deploy/gitops/base/datastore-priority.yaml | tr -d '\n')"
if [ "$datastore_pc" != 'bex-datastore|0|false|PreemptLowerPriority' ]; then
  echo "FAIL: datastore PriorityClass is '$datastore_pc' (want bex-datastore|0|false|PreemptLowerPriority)" >&2
  fail=1
fi
grep -qF 'DatastorePriorityClassName = "bex-datastore"' lego/types/v1alpha1/datastore_priority.go || {
  echo "FAIL: appv1alpha1.DatastorePriorityClassName no longer names deploy/gitops/base/datastore-priority.yaml's class" >&2
  fail=1
}
grep -qF 'deploy/gitops/base/datastore-priority.yaml' scripts/mock-cluster.sh || {
  echo "FAIL: scripts/mock-cluster.sh must install the datastore PriorityClass, or every local datastore Pod is refused" >&2
  fail=1
}
