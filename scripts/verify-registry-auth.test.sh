#!/usr/bin/env bash
# verify-registry-auth.sh against a stub kubectl that stands for a registry with
# auth on: every probe passes, and the builder's credential reaches the pod's
# curl on stdin, never in kubectl's arguments.
set -euo pipefail
cd "$(dirname "$0")/.."

work="$(mktemp -d)"
trap 'rm -rf -- "$work"' EXIT
# A scratch copy, so the script never reads this checkout's .env.
mkdir -p "$work/repo/scripts" "$work/bin"
cp scripts/verify-registry-auth.sh "$work/repo/scripts/"
cat > "$work/bin/kubectl" << 'EOF_KUBECTL'
#!/usr/bin/env bash
printf '%s\n' "$@" >> "$WORK/argv"
[ "$1" = exec ] || exit 0
sent="$(cat)"
[ "$sent" = "header = \"Authorization: Basic $WANT\"" ] && printf 200 || printf 401
EOF_KUBECTL
chmod +x "$work/bin/kubectl"

want="$(printf 'bex-builder:fixture-password' | base64 | tr -d '\n')"
if ! PATH="$work/bin:$PATH" WORK="$work" WANT="$want" BEX_REGISTRY_BUILDER_PASSWORD=fixture-password \
  bash "$work/repo/scripts/verify-registry-auth.sh" > "$work/out" 2>&1; then
  echo "FAIL  the probes did not pass:" >&2
  cat "$work/out" >&2
  exit 1
fi
if grep -qF -e "$want" -e fixture-password "$work/argv"; then
  echo "FAIL  the builder's credential is in kubectl's arguments" >&2
  exit 1
fi
echo "PASS  the builder's credential reaches the pod's curl on stdin only"
