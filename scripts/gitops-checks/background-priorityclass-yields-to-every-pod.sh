# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> background PriorityClass yields to every Pod (w8-routine/m1003)"
# bex-background is for work that must cost customers no room. At -10 or above,
# Cluster Autoscaler adds a node for such a Pod (its
# --expendable-pods-priority-cutoff default); at -1 or above, it holds a slot the
# rollout headroom placeholder waits for; and any preemptionPolicy but Never
# lets it take a placeholder's or a customer's.
background_pc="$(yq -N 'select(.kind == "PriorityClass") |
  [.metadata.name, .globalDefault, .preemptionPolicy] | join("|")' \
  deploy/gitops/base/background-priority.yaml | tr -d '\n')"
background_value="$(yq -N 'select(.kind == "PriorityClass") | .value' deploy/gitops/base/background-priority.yaml)"
if [ "$background_pc" != 'bex-background|false|Never' ]; then
  echo "FAIL: background PriorityClass is '$background_pc' (want bex-background|false|Never)" >&2
  fail=1
fi
if ! [ "$background_value" -lt -10 ] 2>/dev/null; then
  echo "FAIL: bex-background priority is '$background_value' (want below -10, Cluster Autoscaler's expendable cutoff)" >&2
  fail=1
fi
grep -qF 'BackgroundPriorityClass = "bex-background"' lego/operator/internal/publish/images.go || {
  echo "FAIL: publish.BackgroundPriorityClass no longer names deploy/gitops/base/background-priority.yaml's class" >&2
  fail=1
}
grep -qF 'deploy/gitops/base/background-priority.yaml' scripts/mock-cluster.sh || {
  echo "FAIL: scripts/mock-cluster.sh must install the background PriorityClass, or every local image pass is refused" >&2
  fail=1
}
