#!/usr/bin/env bash
# sign-image.sh IMAGE@sha256:DIGEST — sign a pushed platform image, write its
# SPDX SBOM and attest it, as the image workflows' signing step (w22/137).
#
# Keyless: cosign signs with the calling workflow's own GitHub Actions OIDC
# identity (the job needs `id-token: write`), recorded in Rekor. The script
# runs inside that job, so the certificate names the workflow that calls it;
# a reusable workflow would name itself instead. Only a digest is signed, so a
# tag can never be re-pointed under a signature.
#
# Each call has deploy.yml's limits: a hung call is a failed attempt, and
# Rekor answers some uploads with a server error that cosign gives up on after
# two tries (run 48775330806, Sigstore incident 2026-12-11). Re-signing a
# digest only adds a signature. A call that fails all its attempts fails the
# script and nothing after it runs: no SBOM or attestation of an unsigned image.
#
# scripts/github-actions-validate.sh check 3c keeps workflows on this script.
set -euo pipefail

if [ "$#" -ne 1 ] || ! [[ "$1" =~ ^[^@[:space:]]+@sha256:[0-9a-f]{64}$ ]]; then
  echo "usage: $0 IMAGE@sha256:DIGEST (a digest, never a tag)" >&2
  exit 2
fi
ref="$1"

# retry LIMIT ATTEMPTS CMD…: each attempt is killed after LIMIT seconds.
retry() {
  local limit="$1" attempts="$2" attempt
  shift 2
  for attempt in $(seq "$attempts"); do
    timeout "$limit" "$@" && return 0
    echo "::warning::attempt $attempt of $attempts failed: $*"
    [ "$attempt" -lt "$attempts" ] && sleep $((attempt * 15))
  done
  return 1
}

work="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/sign-image.XXXXXX")"
trap 'rm -rf "$work"' EXIT
sbom="$work/sbom.spdx.json"

retry 300 3 cosign sign --yes --oidc-provider=github-actions "$ref" \
  || { echo "::error::signing $ref failed"; exit 1; }
retry 1200 2 syft "$ref" -o "spdx-json=$sbom" \
  || { echo "::error::the SBOM for $ref failed"; exit 1; }
retry 300 3 cosign attest --yes --oidc-provider=github-actions --type spdxjson --predicate "$sbom" "$ref" \
  || { echo "::error::attesting the SBOM of $ref failed"; exit 1; }
