#!/usr/bin/env bash
set -euo pipefail
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
# shellcheck source=lib/secret-install.sh
. "$script_dir/lib/secret-install.sh"

# Mint the LUKS passphrase of the shared-filesystems store's volume (w6/m888,
# docs/ADR104-sandbox-render-parity.md § Shared filesystems) without ever
# rendering its bytes to stdout or checking them into Git.
#
# The sfs-store StatefulSet's one claim, data-sfs-store-0, is on the
# bex-sfs-store class (deploy/gitops/base/sfs-store-storageclass.yaml), whose
# node-publish secret is "<pvc>-luks" in the claim's namespace. hcloud-csi
# reads the key encryption-passphrase (internal/driver/node.go,
# encryptionPassphraseKey) and formats the volume LUKS with it the first time
# the volume is published, so this Secret must exist before the store's pod
# first starts. Without the key the driver would format the volume
# unencrypted.
#
# Created once and NEVER rewritten: the volume opens only with the passphrase
# it was formatted with, so a new one would lock every workspace's shared
# filesystems away. There is no ROTATE. An existing Secret is kept as it is;
# one that lacks the key fails the run rather than being replaced. A fresh one
# is 32 random bytes, hex, and is created with `kubectl create`, so a
# concurrent run fails on AlreadyExists instead of overwriting it. The
# namespace is created if Argo has not made it yet.

namespace="${BEX_SFS_NAMESPACE:-bex-sfs}"
secret_name="data-sfs-store-0-luks"
key="encryption-passphrase"

command -v kubectl >/dev/null || { echo "missing required command: kubectl" >&2; exit 1; }

# existing_key: 0 when the Secret exists with a non-empty key, 1 when it does
# not exist, and the run fails when it exists without one.
existing_key() {
  local encoded
  kubectl -n "$namespace" get secret "$secret_name" >/dev/null 2>&1 || return 1
  encoded="$(kubectl -n "$namespace" get secret "$secret_name" -o "jsonpath={.data.$key}")"
  if [[ -z "$encoded" ]]; then
    echo "error: $namespace/$secret_name exists without $key; refusing to replace it (the store's volume may already be formatted)" >&2
    exit 1
  fi
}

if existing_key; then
  echo "kept $namespace/$secret_name: the store's volume key is never rotated"
  exit 0
fi

kubectl get namespace "$namespace" >/dev/null 2>&1 || kubectl create namespace "$namespace" >/dev/null

command -v openssl >/dev/null || { echo "missing required command: openssl (needed to generate the key)" >&2; exit 1; }
secret_value="$(openssl rand -hex 32)"
manifest="$(secret_manifest "$namespace" "$secret_name" Opaque "$key" "$secret_value")"
unset secret_value
if ! printf '%s\n' "$manifest" | kubectl create -f - >/dev/null; then
  unset manifest
  # Another run created it first: keep that one.
  existing_key || { echo "error: could not create $namespace/$secret_name" >&2; exit 1; }
  echo "kept $namespace/$secret_name: created concurrently by another run"
  exit 0
fi
unset manifest
echo "created $namespace/$secret_name: the store's volume key (never rotated)"
