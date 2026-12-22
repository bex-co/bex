# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w2/m86: persistent-disk encryption at rest is a three-file contract — the
# LUKS StorageClass, the prod operator env that names it, and the operator's
# Secret derivation the class's ${pvc.name}-luks template resolves against.
# Each failure mode is silent at review time and fatal at mount time (a disk
# that never attaches, not a disk that quietly skips encryption), so pin all
# three sides here.
echo "==> persistent-disk LUKS class contract (ADR082 D3, w2/m86)"
DISK_SC="deploy/gitops/base/disk-storageclass.yaml"
disk_sc_name="$(yq '.metadata.name' "$DISK_SC")"
[ "$disk_sc_name" = "hcloud-volumes-luks" ] \
  || { echo "FAIL: $DISK_SC class name is '$disk_sc_name' (want hcloud-volumes-luks)" >&2; fail=1; }
# One tuple pins the rest of the class shape. The template halves MUST stay
# ${pvc.name}-luks / ${pvc.namespace}: the operator mints the Secret as
# DiskPVCName+"-luks" in the App's namespace (appv1alpha1.DiskLUKSSecretName),
# and the kubelet fetches whatever this template resolves to. Any drift
# strands every encrypted disk unmountable; a lost allowVolumeExpansion kills
# the grow-only resize story.
disk_sc_shape="$(yq -N '
  .provisioner + "|" +
  (.allowVolumeExpansion | tostring) + "|" +
  .parameters."csi.storage.k8s.io/node-publish-secret-name" + "|" +
  .parameters."csi.storage.k8s.io/node-publish-secret-namespace"' "$DISK_SC")"
expected_disk_sc_shape='csi.hetzner.cloud|true|${pvc.name}-luks|${pvc.namespace}'
[ "$disk_sc_shape" = "$expected_disk_sc_shape" ] \
  || { echo "FAIL: $DISK_SC LUKS class shape is '$disk_sc_shape' (want '$expected_disk_sc_shape' — provisioner|expansion|secret-name template|secret-namespace template)" >&2; fail=1; }
# Preserve the legacy class for existing claims and require exact bounded
# ext4 plus both LUKS Secret references for all new production claims.
BOUNDED_DISK_SC="deploy/gitops/base/disk-bounded-storageclass.yaml"
bounded_disk_sc_name="$(yq '.metadata.name' "$BOUNDED_DISK_SC")"
[ "$bounded_disk_sc_name" = "hcloud-volumes-luks-bounded" ] \
  || { echo "FAIL: bounded disk class name changed" >&2; fail=1; }
bounded_disk_sc_shape="$(yq -N '
  .provisioner + "|" +
  (.allowVolumeExpansion | tostring) + "|" +
  .volumeBindingMode + "|" +
  .reclaimPolicy + "|" +
  .parameters."csi.storage.k8s.io/fstype" + "|" +
  .parameters.boundedFilesystem + "|" +
  .parameters."csi.storage.k8s.io/node-publish-secret-name" + "|" +
  .parameters."csi.storage.k8s.io/node-publish-secret-namespace" + "|" +
  .parameters."csi.storage.k8s.io/node-expand-secret-name" + "|" +
  .parameters."csi.storage.k8s.io/node-expand-secret-namespace"' "$BOUNDED_DISK_SC")"
expected_bounded_disk_sc_shape='csi.hetzner.cloud|true|WaitForFirstConsumer|Delete|ext4|ext4-v1|${pvc.name}-luks|${pvc.namespace}|${pvc.name}-luks|${pvc.namespace}'
[ "$bounded_disk_sc_shape" = "$expected_bounded_disk_sc_shape" ] \
  || { echo "FAIL: bounded disk class geometry or Secret references changed" >&2; fail=1; }
bash scripts/ops/install-hcloud-csi.sh validate-pin >/dev/null || fail=1
# Production provisions disks on the encrypted class; the local/default render
# must NOT name it (the class cannot exist without the hcloud CSI driver, and a
# nonexistent class strands every mock disk PVC Pending).
prod_disk_class="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_DISK_STORAGE_CLASS") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
[ "$prod_disk_class" = "$bounded_disk_sc_name" ] \
  || { echo "FAIL: prod operator BEX_DISK_STORAGE_CLASS is '$prod_disk_class' (want '$bounded_disk_sc_name' — encryption and requested-size bounds must stay on)" >&2; fail=1; }
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_DISK_STORAGE_CLASS")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_DISK_STORAGE_CLASS (the CAPD mock has no hcloud class)" >&2
  fail=1
fi
