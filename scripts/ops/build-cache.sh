#!/usr/bin/env bash
# build-cache.sh: the layer caches of the images deploy.yml builds.
#
#   build-cache.sh import <signer identity> <name>=<image>:<tag>...
#   build-cache.sh sign <image> <build metadata> [<image> <build metadata>]...
#
# A cached layer goes into the image as it is, so a build starts only from a
# cache that this workflow's own run on main exported:
#
# - `import`, before the builds, resolves each cache tag to a digest and checks
#   that <signer identity> signed it. It prints one GitHub step output per
#   cache for the build's cache-from: `<name>=type=registry,ref=<image>@<digest>`,
#   or an empty `<name>=`, with which that build starts without a cache.
# - `sign`, after the builds, signs the cache each build exported, keyless as
#   the workflow that calls it. The digest is the one BuildKit reports in the
#   build's metadata (`cache.manifest`), never what the tag names by then.
#
# A cache only saves time, so nothing about one fails a deploy. A cache that is
# missing, that has no signature or another signer's, or that cannot be checked
# because the registry or Sigstore is down means a build without a cache. A
# cache that cannot be signed means the same for the next deploy. Each case is a
# warning in the step's log, and the exit status is 0 (2 for a wrong call).
#
# Needs docker (logged in to the registry), cosign and, to sign, the job's
# `id-token: write`. Messages go to stderr; stdout carries only the outputs.
set -euo pipefail
# shellcheck source=scripts/ops/lib/signed-image.sh
. "$(dirname "$0")/lib/signed-image.sh"

usage() {
  sed -n '4,5s/^#   /usage: /p' "$0" >&2
  exit 2
}

import_cache() { # <signer identity> <name>=<image>:<tag>
  local signer="$1" name="${2%%=*}" ref="${2#*=}" digest cache=""
  if ! digest="$(registry_digest "$ref")"; then
    echo "::warning::$name: no layer cache could be read at $ref; this build starts without one" >&2
  elif ! signed_by "$signer" "${ref%:*}@$digest"; then
    echo "::warning::$name: the layer cache $ref ($digest) could not be verified as signed by $signer; this build starts without one" >&2
  else
    cache="type=registry,ref=${ref%:*}@$digest"
    echo "$name: this build starts from the layer cache ${ref%:*}@$digest" >&2
  fi
  echo "$name=$cache"
}

sign_cache() { # <image> <build metadata>
  local image="$1" digest pause
  digest="$(python3 -c '
import json, sys
print(json.loads(json.load(sys.stdin)["cache.manifest"])["digest"])' <<<"$2" 2>/dev/null)" || digest=""
  if ! [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]; then
    echo "::warning::a build of $image exported no layer cache; the next one starts without it" >&2
    return 0
  fi
  # A second attempt outlasts a brief Rekor or registry error.
  for pause in 0 15; do
    sleep "$pause"
    if bounded 120 cosign sign --yes --oidc-provider=github-actions "$image@$digest" >&2; then
      echo "signed the layer cache $image@$digest" >&2
      return 0
    fi
  done
  echo "::warning::the layer cache $image@$digest could not be signed; the next build starts without it" >&2
}

mode="${1:-}"
case "$mode" in
  import)
    [ "$#" -ge 3 ] || usage
    signer="$2"
    shift 2
    for cache in "$@"; do
      [[ "$cache" =~ ^[a-z_]+=[^@[:space:]]+:[^:/@[:space:]]+$ ]] || usage
    done
    for cache in "$@"; do import_cache "$signer" "$cache" & done
    ;;
  sign)
    [ "$#" -ge 3 ] && [ "$(($# % 2))" -eq 1 ] || usage
    shift
    while [ "$#" -gt 0 ]; do
      sign_cache "$1" "$2" &
      shift 2
    done
    ;;
  *) usage ;;
esac
# Each network call is bounded, and a bare wait ignores a job's exit status.
wait
