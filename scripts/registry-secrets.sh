#!/usr/bin/env bash
# Create the Zot registry credentials OUT-OF-BAND of GitOps (w7/m8,
# docs/ADR022-tenant-isolation.md § Registry access control) — no secret material
# in git or Argo-managed manifests (repo rule; same posture as auth-secrets.sh).
#
# Per-App pull credentials (w7/m36): the bex-puller shared credential is no longer
# used. Each App gets its own htpasswd user and a per-repo Zot ACL
# entry, managed dynamically by the operator (legacy "app-<name>"; labeled
# Apps "app-<tea-id>-<name>" per docs/ADR073). This script:
#   - refreshes bex-builder while preserving the operator-managed users
#     already present in zot-htpasswd: app-* (Apps), snap-* (sandbox
#     namespaces) and bex-sandbox-* (the platform's users on sandbox
#     snapshots); bex-puller remains removed;
#   - does NOT create bex-registry-pull (deprecated; superseded by per-App
#     "reg-pull-<name>" / "reg-pull-<tea-id>-<name>" Secrets in the apps
#     namespace created by the operator).
#   - creates bex-registry-pull in the BUILD namespace only (for the static-site
#     publish Job's extract initContainer which uses the push credential path).
#
# Zot denies anonymous catalog/pull/push (accessControl defaultPolicy []). The
# htpasswd holds only bcrypt HASHES (safe); the matching plaintext rides:
#   bex-builder  bootstrap Secret — registry seeding, webhook reads, and the
#                                   legacy shared-auth fallback only
#   app-<name> / app-<tea-id>-<name>
#                per-App Secret   — post-build push/sign plus kubelet pulls,
#                                   scoped by Zot to that App's repository
#
# Reads the repo-local .env (gitignored — never commit or print it). Required keys
# (names only; values are never echoed):
#   BEX_REGISTRY_BUILDER_PASSWORD  push credential         (>= 12 chars; hex/alnum is safest)
# Optional (defaults match deploy/gitops/base + lego/operator/config/manager):
#   BEX_REGISTRY             registry host the docker-config `auths` key targets
#                             (default zot.bex-registry.svc:5000)
#   BEX_KPACK_REGISTRY       kpack alias of the same registry; *.local selects
#                             plain HTTP in upstream kpack (default zot.local:5000)
#   BEX_BUILD_NAMESPACE      ns the build Job runs in → where the push Secret lives
#                             (default bex-build; manager.yaml BEX_BUILD_NAMESPACE)
#   BEX_KPACK_NAMESPACE      ns of the cluster-scoped builder ServiceAccount
#                             (default bex-system; charts/kpack/platform.yaml)
#
# Secrets created (idempotent — re-run to rotate):
#   bex-registry/zot-htpasswd        key htpasswd   (bcrypt, bex-builder + preserved operator users)
#   <build-ns>/bex-registry-push     key config.json  (docker-config, bex-builder)
#   <build-ns>/bex-registry-push-kpack type dockerconfigjson (same credential + alias)
#   <build-ns>/bex-registry-pull     type dockerconfigjson (bex-builder cred for publish Job)
#   <kpack-ns>/bex-registry-push-kpack type dockerconfigjson (ClusterBuilder push credential)
#
# The registry volume's LUKS passphrase is not made here: the deploy mints it once
# with scripts/ops/registry-volume-secret.sh, which never rewrites it.
#
# Usage: scripts/registry-secrets.sh             # create/update the Secrets
#        DRY_RUN=1 scripts/registry-secrets.sh   # print what would be applied (names only)
# Requires: kubectl (respects $KUBECONFIG), htpasswd (apache2-utils; /usr/sbin/htpasswd on macOS).
# Generate passwords: openssl rand -hex 16
set -euo pipefail
script_dir="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
cd "$(dirname "$0")/.."
# shellcheck source=ops/lib/secret-install.sh
. "$script_dir/ops/lib/secret-install.sh"

REGISTRY_NS="${REGISTRY_NS:-bex-registry}"

# Load .env when present (local use); in CI the keys arrive as environment vars.
# BEX_REGISTRY_SECRETS_NO_ENV_FILE=1 skips it: scripts/mock-cluster.sh passes a
# freshly generated dev password and must never pick up an operator's real one.
if [ -f .env ] && [ "${BEX_REGISTRY_SECRETS_NO_ENV_FILE:-}" != 1 ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
fi

# require NAME LEN — assert the .env key exists and is at least LEN characters.
# Never prints the value.
require() {
  local name="$1" len="$2" val="${!1:-}"
  [ -n "$val" ] || { echo "error: $name is missing or empty (.env or environment)" >&2; exit 1; }
  [ "${#val}" -ge "$len" ] || { echo "error: $name must be at least $len characters (got ${#val})" >&2; exit 1; }
}

require BEX_REGISTRY_BUILDER_PASSWORD 12

REGISTRY="${BEX_REGISTRY:-zot.bex-registry.svc:5000}"
KPACK_REGISTRY="${BEX_KPACK_REGISTRY:-zot.local:5000}"
BUILD_NS="${BEX_BUILD_NAMESPACE:-bex-build}"
KPACK_NS="${BEX_KPACK_NAMESPACE:-bex-system}"

command -v kubectl >/dev/null || { echo "error: kubectl not found" >&2; exit 1; }
command -v jq >/dev/null || { echo "error: jq not found" >&2; exit 1; }
# htpasswd ships at /usr/sbin/htpasswd on macOS; apache2-utils on Linux.
HTPASSWD_BIN="$(command -v htpasswd || echo /usr/sbin/htpasswd)"
command -v "$HTPASSWD_BIN" >/dev/null || {
  echo "error: htpasswd not found — install apache2-utils (Linux) or it ships at /usr/sbin/htpasswd on macOS" >&2
  exit 1
}

# bcrypt is the only hash algorithm Zot's htpasswd accepts (-B). Read the
# password from stdin so it never appears in htpasswd's argv; -n prints the
# `user:$2y$…` record to stdout (no file written).
htpasswd_line() {
	local user="$1" pass="$2"
	printf '%s\n' "$pass" | "$HTPASSWD_BIN" -nB -i "$user"
}

# Docker config with both names of the same Zot endpoint. BuildKit uses the
# canonical Service name; kpack uses the *.local alias so its upstream registry
# client selects HTTP. jq handles arbitrary password characters safely.
registry_config() {
	local username="$1" password="$2"
	printf '%s' "$password" | jq -Rsn \
	  --arg registry "$REGISTRY" \
	  --arg kpackRegistry "$KPACK_REGISTRY" \
	  --arg username "$username" \
	  'input as $password | {auths: {($registry): {username: $username, password: $password,
                            auth: (($username + ":" + $password) | @base64)}}}
     | if $kpackRegistry == $registry then .
       else .auths[$kpackRegistry] = {username: $username, password: $password,
                                      auth: (($username + ":" + $password) | @base64)}
       end'
}

if [ "${DRY_RUN:-}" = "1" ]; then
  echo "would ensure namespace $REGISTRY_NS"
  echo "would apply secret $REGISTRY_NS/zot-htpasswd (key htpasswd, refresh bex-builder + preserve the operator's app-*, snap-* and bex-sandbox-* users)"
  echo "would apply secret $BUILD_NS/bex-registry-push (key config.json, user bex-builder → $REGISTRY)"
  echo "would apply secret $BUILD_NS/bex-registry-push-kpack (dockerconfigjson, user bex-builder → $KPACK_REGISTRY)"
  echo "would apply secret $BUILD_NS/bex-registry-pull (dockerconfigjson, bex-builder for publish Job)"
  if [ "$KPACK_NS" != "$BUILD_NS" ]; then
    echo "would apply secret $KPACK_NS/bex-registry-push-kpack (dockerconfigjson, ClusterBuilder user bex-builder → $KPACK_REGISTRY)"
  fi
  echo "NOTE: bex-registry-pull in apps namespace is no longer created — operator mints reg-pull-<name> per App"
  exit 0
fi

# bex-registry + the build namespace must exist (the zot Application creates
# bex-registry with CreateNamespace=true, but the build namespace — where the
# push Secret lands — may not yet; this script may run first locally).
kubectl get namespace "$REGISTRY_NS" >/dev/null 2>&1 || kubectl create namespace "$REGISTRY_NS" >/dev/null
kubectl get namespace "$BUILD_NS" >/dev/null 2>&1 || kubectl create namespace "$BUILD_NS" >/dev/null
kubectl get namespace "$KPACK_NS" >/dev/null 2>&1 || kubectl create namespace "$KPACK_NS" >/dev/null

# 1. htpasswd (bcrypt) Zot mounts via externalSecrets (deploy/gitops/base/zot.yaml).
# Refresh the out-of-band builder hash but retain every repository-scoped
# identity the operator minted. Re-running this rotation script must not
# invalidate a live App, or a sandbox's save or resume, until the operator's
# next pass. Unknown and deprecated users (including bex-puller) are
# deliberately not carried forward. Without the existing users or the builder's
# new hash there is no complete file to write, so either failure stops here.
EXISTING_HTPASSWD="$(read_secret_key "$REGISTRY_NS" zot-htpasswd htpasswd)"
BUILDER_LINE="$(htpasswd_line bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD")" || BUILDER_LINE=""
[[ "$BUILDER_LINE" == bex-builder:?* ]] \
  || { echo "error: $HTPASSWD_BIN made no entry for bex-builder; no credential was changed" >&2; exit 1; }
HTPASSWD="$({
  printf '%s\n' "$BUILDER_LINE"
  printf '%s\n' "$EXISTING_HTPASSWD" | awk -F: '$1 ~ /^(app|snap|bex-sandbox)-/ && NF == 2 { print }'
} | awk -F: 'NF == 2 && !seen[$1]++ { print }')"
apply_secret "$REGISTRY_NS" zot-htpasswd Opaque htpasswd "$HTPASSWD"

# 2. Push credential (build namespace) — docker-config at key config.json.
apply_secret "$BUILD_NS" bex-registry-push Opaque config.json "$(registry_config bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD")"

# kpack reads only the standard dockerconfigjson Secret type/key. The operator
# also refreshes this derived copy at dispatch time; creating it here unblocks
# the cluster-scoped builder before any App exists.
apply_secret "$BUILD_NS" bex-registry-push-kpack kubernetes.io/dockerconfigjson \
  .dockerconfigjson "$(registry_config bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD")"

# The cluster-scoped `bex` ClusterBuilder uses a ServiceAccount in bex-system,
# independently of tenant Image/Build objects in the build namespace. Kubernetes
# Secret references are namespace-local, so it needs the same out-of-band
# credential in its own namespace. Without this copy the controller reaches Zot
# anonymously and the builder remains NoLatestImage with a 401.
if [ "$KPACK_NS" != "$BUILD_NS" ]; then
  apply_secret "$KPACK_NS" bex-registry-push-kpack kubernetes.io/dockerconfigjson \
    .dockerconfigjson "$(registry_config bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD")"
fi

# 3. Pull credential for the build namespace only — used by the static-site publish
# Job's extract initContainer to pull the built image. The builder password is used
# here because bex-builder has read access in the ** wildcard ACL.
# NOTE: the apps-namespace bex-registry-pull is no longer created; the operator
# mints per-App "reg-pull-<name>" Secrets (w7/m36, docs/ADR022-tenant-isolation.md).
kubectl get namespace "$BUILD_NS" >/dev/null 2>&1 || kubectl create namespace "$BUILD_NS" >/dev/null
apply_secret "$BUILD_NS" bex-registry-pull kubernetes.io/dockerconfigjson \
  .dockerconfigjson "$(registry_config bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD")"

echo "applied: $REGISTRY_NS/zot-htpasswd (bex-builder + the preserved operator users), $BUILD_NS/bex-registry-push{,-kpack,-pull}, $KPACK_NS/bex-registry-push-kpack"
echo "operator will mint per-App reg-pull-<name> / reg-pull-<tea-id>-<name> Secrets and add app-* htpasswd entries as Apps are reconciled"
echo "after first reconcile, restart Zot to load initial zot-config:  kubectl rollout restart statefulset zot -n $REGISTRY_NS"
