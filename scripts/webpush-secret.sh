#!/usr/bin/env bash
# Mint or install the browser Web Push VAPID keypair as bex-system/bex-webpush.
# BEX_WEBPUSH_VAPID_PRIVATE_KEY, from .env or the environment, is the keypair:
# its public half is computed from it. Without one a new pair is minted, so
# re-running rotates the keypair and rolls bex-api; browsers must re-subscribe
# after a public-key change. Secret bytes are never printed or passed as process
# arguments. Who push services may contact (BEX_WEBPUSH_SUBSCRIBER) is in
# lego/operator/config/prod/api-settings.yaml.
set -euo pipefail
cd "$(dirname "$0")/.."

namespace="${BEX_SYSTEM_NAMESPACE:-bex-system}"
secret_name="${BEX_WEBPUSH_SECRET_NAME:-bex-webpush}"
env_file="${BEX_WEBPUSH_ENV_FILE:-.env}"

if [ -f "$env_file" ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env "$env_file" || exit 1
fi

command -v openssl >/dev/null || { echo "error: openssl is required" >&2; exit 1; }
command -v python3 >/dev/null || { echo "error: python3 is required" >&2; exit 1; }

# The two halves, public first. The private one arrives in the environment and
# goes to openssl on stdin.
keypair="$(BEX_WEBPUSH_VAPID_PRIVATE_KEY="${BEX_WEBPUSH_VAPID_PRIVATE_KEY:-}" python3 - <<'PY'
import base64, os, subprocess, sys


def openssl(*args, stdin=None):
    done = subprocess.run(["openssl", *args], input=stdin, stdout=subprocess.PIPE, stderr=subprocess.DEVNULL)
    if done.returncode != 0:
        sys.exit("error: openssl refused the P-256 key")
    return done.stdout


# A SEC1 private key (RFC 5915): version 1, then the 32-byte scalar.
HEAD = bytes.fromhex("0201010420")
given = os.environ["BEX_WEBPUSH_VAPID_PRIVATE_KEY"]
if given:
    try:
        private = base64.b64decode(given + "=" * (-len(given) % 4), altchars=b"-_", validate=True)
    except ValueError:
        private = b""
    if len(private) != 32:
        sys.exit("error: BEX_WEBPUSH_VAPID_PRIVATE_KEY must be a 32-byte key in base64url")
else:
    minted = openssl("ecparam", "-name", "prime256v1", "-genkey", "-noout", "-outform", "DER")
    at = minted.find(HEAD)
    if at < 0:
        sys.exit("error: openssl did not emit a P-256 key")
    private = minted[at + len(HEAD):][:32]
p256 = bytes.fromhex("a00a06082a8648ce3d030107")
body = HEAD + private + p256
public = openssl("ec", "-inform", "DER", "-pubout", "-outform", "DER", stdin=bytes([0x30, len(body)]) + body)[-65:]
if len(public) != 65 or public[0] != 4:
    sys.exit("error: unexpected VAPID public key")
for half in (public, private):
    print(base64.urlsafe_b64encode(half).decode().rstrip("="))
PY
)"
BEX_WEBPUSH_VAPID_PUBLIC_KEY="${keypair%%$'\n'*}"
BEX_WEBPUSH_VAPID_PRIVATE_KEY="${keypair##*$'\n'}"

if [ "${DRY_RUN:-0}" = "1" ]; then
  echo "would apply Secret $namespace/$secret_name (keys: BEX_WEBPUSH_VAPID_PUBLIC_KEY BEX_WEBPUSH_VAPID_PRIVATE_KEY) and roll bex-api"
  echo "VAPID public key: $BEX_WEBPUSH_VAPID_PUBLIC_KEY"
  exit 0
fi

command -v kubectl >/dev/null || { echo "error: kubectl is required" >&2; exit 1; }
. scripts/ops/lib/secret-install.sh

kubectl get namespace "$namespace" >/dev/null 2>&1 || kubectl create namespace "$namespace" >/dev/null
apply_secret "$namespace" "$secret_name" Opaque \
  BEX_WEBPUSH_VAPID_PUBLIC_KEY "$BEX_WEBPUSH_VAPID_PUBLIC_KEY" \
  BEX_WEBPUSH_VAPID_PRIVATE_KEY "$BEX_WEBPUSH_VAPID_PRIVATE_KEY"

if kubectl -n "$namespace" get deployment/bex-api >/dev/null 2>&1; then
  kubectl -n "$namespace" rollout restart deployment/bex-api >/dev/null
  kubectl -n "$namespace" rollout status deployment/bex-api --timeout=300s >/dev/null
fi

echo "installed $namespace/$secret_name; bex-api rollout is ready"
echo "VAPID public key: $BEX_WEBPUSH_VAPID_PUBLIC_KEY"
