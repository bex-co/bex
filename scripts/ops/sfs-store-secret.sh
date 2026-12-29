#!/usr/bin/env bash
set -euo pipefail
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/volume-key.sh
. "$script_dir/lib/volume-key.sh"

# Mint the LUKS passphrase of the shared-filesystems store's volume (w6/m888,
# docs/ADR104-sandbox-render-parity.md § Shared filesystems).
#
# The sfs-store StatefulSet's one claim, data-sfs-store-0, is on the
# bex-sfs-store class (deploy/gitops/base/sfs-store-storageclass.yaml), whose
# node-publish secret is "<pvc>-luks" in the claim's namespace. hcloud-csi
# formats the volume with it the first time the volume is published, so this
# Secret must exist before the store's pod first starts.
#
# mint_volume_key creates it once and never rewrites it: a new passphrase would
# lock every workspace's shared filesystems away.

namespace="${BEX_SFS_NAMESPACE:-bex-sfs}"
secret_name="data-sfs-store-0-luks"

mint_volume_key "$namespace" "$secret_name" "the store"
