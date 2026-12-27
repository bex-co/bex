# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> the limits of a save of Docker's data follow their sources"
# The program that saves Docker's data (w9-routine/m1196) is built on its own,
# so its copies of two numbers do not follow them: the disk a sandbox may have,
# and the free disk at which a sandbox node starts to evict Pods. Past the first
# a sandbox that fills its disk could never be suspended; under the second a
# save would have the node evict its neighbours.
docker_save_dir=deploy/opensandbox/image-committer
docker_save_gib="$(sed -nE 's/^[[:space:]]*dataBytes:[[:space:]]+([0-9]+) << 30,.*/\1/p' "$docker_save_dir/dockerarchive.go")"
sandbox_disk_gib="$(sed -nE 's/^const SandboxEphemeralMax = "([0-9]+)Gi"$/\1/p' lego/backend/internal/store/namespaces.go)"
if ! [ "$docker_save_gib" -ge "$sandbox_disk_gib" ] 2>/dev/null; then
  echo "FAIL: a save takes at most '$docker_save_gib' GiB of Docker's data (dockerarchive.go), and a sandbox may hold '$sandbox_disk_gib' (store.SandboxEphemeralMax)" >&2
  fail=1
fi
docker_save_free="$(sed -nE 's/^const minFreeDiskPercent = ([0-9]+)$/\1/p' "$docker_save_dir/dockerlayer.go")"
for sandbox_pool in sandbox-pool.yaml sandbox-metal.yaml; do
  pool_evicts="$(sed -nE 's/.*imagefs\.available<([0-9]+)%.*/\1/p' "infra/clusterapi/overlays/hetzner-caph/$sandbox_pool")"
  if ! [ "$docker_save_free" -gt "$pool_evicts" ] 2>/dev/null; then
    echo "FAIL: a save of Docker's data leaves '$docker_save_free'% of a node's disk free (dockerlayer.go), and $sandbox_pool evicts Pods below '$pool_evicts'%" >&2
    fail=1
  fi
done
