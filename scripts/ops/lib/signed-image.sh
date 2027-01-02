# shellcheck shell=bash
# Whether an image or a layer cache in a registry is one that a given GitHub
# workflow signed. Sourced by the scripts that let a deploy reuse one:
# opensandbox-server-image.sh and build-cache.sh.
#
# A tag can move, so a caller resolves it once with registry_digest, asks
# signed_by about that digest and uses that digest. Both calls are bounded and
# fail on every doubt: nothing published, an unusable answer, a registry or
# Sigstore that is down. The caller then builds without what it asked about.

# timeout(1) is GNU's, and macOS has none: perl's alarm bounds the call there.
bounded() { # <seconds> <command...>
  if command -v timeout >/dev/null; then timeout "$@"; else perl -e 'alarm shift; exec @ARGV or die "$ARGV[0]: $!\n"' "$@"; fi
}

# The digest an image reference names now, on stdout.
registry_digest() { # <image>:<tag>
  local manifest digest
  manifest="$(bounded 60 docker buildx imagetools inspect "$1" --format '{{json .Manifest}}')" || return 1
  digest="$(python3 -c 'import json, sys; print(json.load(sys.stdin).get("digest", ""))' <<<"$manifest" 2>/dev/null)" || return 1
  [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] || return 1
  printf '%s\n' "$digest"
}

# True when <signer identity>, a workflow file at a ref, signed the digest
# keyless in a GitHub Actions run.
signed_by() { # <signer identity> <image>@<digest>
  bounded 120 cosign verify --certificate-identity "$1" \
    --certificate-oidc-issuer https://token.actions.githubusercontent.com "$2" >/dev/null 2>&1
}
