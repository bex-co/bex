#!/usr/bin/env bash
set -euo pipefail
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/volume-key.sh
. "$script_dir/lib/volume-key.sh"

# Mint the LUKS passphrase of the registry's volume (w4/m714,
# docs/ADR130-registry-storage-ownership-and-capacity.md § D6): every service's
# OCI images rest encrypted, as Render's do.
#
# Zot's one claim, zot-pvc-zot-0, is on hcloud-volumes-luks
# (deploy/gitops/base/zot.yaml), whose node-publish secret is "<pvc>-luks" in
# the claim's namespace. hcloud-csi formats the volume with it the first time
# the volume is published, so this Secret must exist before Zot first starts on
# a new cluster. Without it the pod waits in ContainerCreating; it never falls
# back to a plain volume.
#
# mint_volume_key creates it once and never rewrites it: a new passphrase would
# lock every image away.

namespace="${REGISTRY_NS:-bex-registry}"
secret_name="zot-pvc-zot-0-luks"

mint_volume_key "$namespace" "$secret_name" "the registry"
