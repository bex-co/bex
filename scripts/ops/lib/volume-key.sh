#!/usr/bin/env bash

# Shared helper for minting the LUKS passphrase of a platform volume out of
# band, without rendering its bytes to stdout, a command line or Git. Tenant
# volumes get theirs from the operator (ensureLUKSPassphrase,
# lego/operator/internal/controller/volume_key.go).

# shellcheck source=secret-install.sh
. "$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/secret-install.sh"

# The Secret field hcloud-csi reads (internal/driver/node.go,
# encryptionPassphraseKey). Without it the driver formats a volume unencrypted.
volume_key_field="encryption-passphrase"

# mint_volume_key NAMESPACE SECRET_NAME OWNER — make sure SECRET_NAME holds a
# passphrase. OWNER names the volume in messages ("the store").
#
# Created once and NEVER rewritten: a volume opens only with the passphrase it
# was formatted with, so a new one would lock its data away. There is no
# rotation. An existing Secret is kept as it is; one that lacks the key fails
# the run rather than being replaced. A fresh one is 32 random bytes, hex, and
# is created with `kubectl create`, so a concurrent run fails on AlreadyExists
# instead of overwriting it. The namespace is created if Argo has not made it
# yet.
mint_volume_key() {
  local namespace="$1" secret_name="$2" owner="$3" secret_value manifest

  command -v kubectl >/dev/null || { echo "missing required command: kubectl" >&2; return 1; }

  if volume_key_exists "$namespace" "$secret_name" "$owner"; then
    echo "kept $namespace/$secret_name: $owner's volume key is never rotated"
    return 0
  elif [ $? -ne 1 ]; then
    return 1
  fi

  kubectl get namespace "$namespace" >/dev/null 2>&1 || kubectl create namespace "$namespace" >/dev/null || return 1

  command -v openssl >/dev/null || { echo "missing required command: openssl (needed to generate the key)" >&2; return 1; }
  secret_value="$(openssl rand -hex 32)" && [ "${#secret_value}" -eq 64 ] \
    || { echo "error: could not generate a key for $namespace/$secret_name" >&2; return 1; }
  manifest="$(secret_manifest "$namespace" "$secret_name" Opaque "$volume_key_field" "$secret_value")" || return 1
  if ! printf '%s\n' "$manifest" | kubectl create -f - >/dev/null; then
    # Another run created it first: keep that one.
    volume_key_exists "$namespace" "$secret_name" "$owner" \
      || { echo "error: could not create $namespace/$secret_name" >&2; return 1; }
    echo "kept $namespace/$secret_name: created concurrently by another run"
    return 0
  fi
  echo "created $namespace/$secret_name: $owner's volume key (never rotated)"
}

# volume_key_exists NAMESPACE SECRET_NAME OWNER — 0 when the Secret holds a
# passphrase, 1 when it does not exist, 2 (with a message) when it exists
# without one.
volume_key_exists() {
  local encoded
  kubectl -n "$1" get secret "$2" >/dev/null 2>&1 || return 1
  encoded="$(kubectl -n "$1" get secret "$2" -o "jsonpath={.data.$volume_key_field}")" || return 2
  [ -n "$encoded" ] || {
    echo "error: $1/$2 exists without $volume_key_field; refusing to replace it ($3's volume may already be formatted)" >&2
    return 2
  }
}
