#!/usr/bin/env bash
# verify-registry-auth.sh — proves the bootstrap registry-auth baseline
# (docs/ADR022-tenant-isolation.md § Registry access control).
#
# Runs from a build-labeled probe pod (so it clears the bex-registry NetworkPolicy
# the way a real tenant build does) and asserts the APPLICATION layer:
#   DENY  anonymous GET /v2/_catalog            (cross-tenant enumeration)  → 401
#   DENY  anonymous PUT /v2/.../manifests/...    (tag-overwrite poisoning)  → 401
#   ALLOW bex-builder  GET /v2/_catalog          (bootstrap cred works)    → 200
#
# This complements verify-tenant-isolation.sh (network policy) and
# verify-per-app-registry-isolation.sh / verify-build-isolation.sh (per-App
# repository scope and build-phase custody). A legacy shared bex-puller no
# longer exists.
#
# The credentialed probes need the plaintext passwords (to build the Basic auth
# header); they are read from .env (gitignored) — the same keys
# scripts/registry-secrets.sh mints the Secrets from. The header goes to the
# pod's curl on stdin, never in kubectl's arguments.
#
# Usage:  bash scripts/verify-registry-auth.sh
# Exit 0 on full compliance; non-zero with the failing probe on stdout.
# Requires: kubectl, .env with the BEX_REGISTRY_BUILDER_PASSWORD key. A
# PROBE_IMAGE override needs sh and curl, and a digest: the pod is handed that
# password.
set -euo pipefail
cd "$(dirname "$0")/.."

NS="${BUILD_NS:-bex-build}"
REGISTRY_NS="${REGISTRY_NS:-bex-registry}"
ZOT="zot.${REGISTRY_NS}.svc:5000"
PROBE_IMAGE="${PROBE_IMAGE:-curlimages/curl:8.11.1@sha256:c1fe1679c34d9784c1b0d1e5f62ac0a79fca01fb6377cdd33e90473c6f9f9a69}"
[[ "$PROBE_IMAGE" =~ ^[^[:space:]@]+@sha256:[0-9a-f]{64}$ ]] \
  || { echo "PROBE_IMAGE must be pinned by an @sha256 digest, got $PROBE_IMAGE" >&2; exit 2; }
PROBE="verify-regauth"
TIMEOUT="${TIMEOUT:-5}"

if [ -f .env ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
fi
: "${BEX_REGISTRY_BUILDER_PASSWORD:?BEX_REGISTRY_BUILDER_PASSWORD required in .env for the credentialed probes}"

b64() { printf '%s' "$1" | base64 | tr -d '\n'; }
BUILDER_AUTH="$(b64 "bex-builder:$BEX_REGISTRY_BUILDER_PASSWORD")"

ok()   { echo "  PASS  $1"; }
fail() { echo "  FAIL  $1" >&2; exit 1; }

# http_code <pod> <curl-args...> — prints just the HTTP status code. The pod's
# curl reads a config from stdin, where a credential goes: /dev/null for none.
http_code() {
  local pod="$1"; shift
  kubectl exec -i -n "$NS" "$pod" -- curl -s -o /dev/null -w '%{http_code}' --max-time "$TIMEOUT" --config - "$@"
}

cleanup() { kubectl delete pod "$PROBE" -n "$NS" --ignore-not-found &>/dev/null || true; }
trap cleanup EXIT

# A build-labeled pod is inside the bex-registry allow-list (network-policies.yaml)
# — exactly the position a tenant build pod is in. Auth must still refuse it
# without a credential. Admission holds it to a build pod's limits
# (deploy/gitops/base/build-pod-admission.yaml).
kubectl run "$PROBE" -n "$NS" --image="$PROBE_IMAGE" --restart=Never --override-type=strategic \
  --overrides='{"metadata":{"labels":{"app.bex.co/component":"build"}},"spec":{"automountServiceAccountToken":false,"hostUsers":false,
    "containers":[{"name":"'"$PROBE"'","securityContext":{"allowPrivilegeEscalation":false,
      "capabilities":{"drop":["ALL"]},"seccompProfile":{"type":"RuntimeDefault"}}}]}}' \
  --command -- sleep 600 >/dev/null
kubectl wait --for=condition=Ready pod/"$PROBE" -n "$NS" --timeout=120s >/dev/null \
  || fail "probe pod $PROBE never became Ready (image pull? netpol?)"

echo "registry-auth probes (from build-labeled pod $NS/$PROBE → $ZOT):"

# --- DENY: anonymous enumeration + poisoning ---
code="$(http_code "$PROBE" "http://$ZOT/v2/_catalog" </dev/null)"
[ "$code" = "401" ] && ok "anonymous GET /v2/_catalog → 401 (enumeration denied)" \
  || fail "anonymous GET /v2/_catalog → $code (expected 401 — auth is off or anonymous is allowed)"

code="$(http_code "$PROBE" -X PUT -H 'Content-Type: application/vnd.oci.image.manifest.v1+json' \
  -d '{}' "http://$ZOT/v2/authprobe/manifests/latest" </dev/null)"
case "$code" in 401|403) ok "anonymous PUT /v2/authprobe/manifests/latest → $code (push denied)" \
  ;; *) fail "anonymous push → $code (expected 401/403 — anyone can poison a tag)" ;; esac

# --- ALLOW: credentialed catalog access (proves the Secrets work) ---
code="$(http_code "$PROBE" "http://$ZOT/v2/_catalog" <<<"header = \"Authorization: Basic $BUILDER_AUTH\"")"
[ "$code" = "200" ] && ok "bex-builder GET /v2/_catalog → 200" \
  || fail "bex-builder GET /v2/_catalog → $code (expected 200 — bootstrap credential / htpasswd drift)"

echo "registry-auth: ALL PROBES PASS"
