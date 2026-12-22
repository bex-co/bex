# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> m59 execution placement and production user namespaces"
# Placement only. The prewarm image is checked by scripts/clusterapi-validate.sh
# against build.go's defaultBuildkitImage, which is a stronger check than the
# literal that used to sit here — that literal was a third copy of the digest and
# had to be bumped by hand on every BuildKit upgrade.
prewarm_pool="$(yq -N '.spec.template.spec.nodeSelector."bex.co/pool"' deploy/gitops/base/build-image-prewarm.yaml)"
if [ "$prewarm_pool" != "tenant" ]; then
  echo "FAIL: BuildKit prewarm must target tenant nodes; got pool '$prewarm_pool'" >&2
  fail=1
fi
userns_gates="$(grep -c 'UserNamespacesSupport=true' infra/clusterapi/overlays/hetzner-caph/cluster.yaml || true)"
if [ "$userns_gates" -lt 5 ]; then
  echo "FAIL: production control-plane/worker templates expose only $userns_gates UserNamespacesSupport gates, want at least 5" >&2
  fail=1
fi
if ! grep -q 'export CONTAINERD=2.3.3' infra/clusterapi/overlays/hetzner-caph/cluster.yaml ||
  ! grep -q 'export RUNC=1.5.1' infra/clusterapi/overlays/hetzner-caph/cluster.yaml; then
  echo "FAIL: production worker bootstrap must pin containerd 2.3.3 + runc 1.5.1 for Pod user namespaces" >&2
  fail=1
fi
