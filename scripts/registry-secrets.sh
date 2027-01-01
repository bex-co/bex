#!/usr/bin/env bash
# Create the Zot registry credentials OUT-OF-BAND of GitOps (w7/m8,
# docs/ADR022-tenant-isolation.md § Registry access control) — no secret material
# in git or Argo-managed manifests (repo rule; same posture as auth-secrets.sh).
#
# This script owns two Zot users and keeps every other one the operator minted
# in zot-htpasswd: app-* (Apps), snap-* (sandbox namespaces) and bex-sandbox-*
# (the platform's users on sandbox snapshots). The operator also writes what
# each user may do (zot-config, lego/operator/internal/registry/zotconfig.go).
#   bex-builder        every repository. Only the operator reads it, from
#                      bex-registry; no Secret in the build namespace holds it.
#                      Builds, publishes and kubelet pulls use their App's own
#                      user, scoped by Zot to that App's repositories.
#   bex-kpack-builder  pushes bex-cnb-builder, the shared kpack builder image,
#                      and nothing else. kpack's controller publishes the
#                      ClusterBuilder with it.
# Zot denies anonymous catalog/pull/push (accessControl defaultPolicy []). The
# htpasswd holds only bcrypt HASHES (safe).
#
# Reads the repo-local .env (gitignored — never commit or print it). Required keys
# (names only; values are never echoed):
#   BEX_REGISTRY_BUILDER_PASSWORD  bex-builder's password  (>= 12 chars; hex/alnum is safest)
# Optional (defaults match deploy/gitops/base + lego/operator/config/manager):
#   BEX_REGISTRY             registry host the docker-config `auths` key targets
#                             (default zot.bex-registry.svc:5000)
#   BEX_KPACK_REGISTRY       kpack alias of the same registry; *.local selects
#                             plain HTTP in upstream kpack (default zot.local:5000)
#   BEX_BUILD_NAMESPACE      ns of the builds, where an install from before
#                             bex-kpack-builder kept its copies of bex-builder
#                             (default bex-build; manager.yaml BEX_BUILD_NAMESPACE)
#   BEX_KPACK_NAMESPACE      ns of the cluster-scoped builder ServiceAccount
#                             (default bex-system; charts/kpack/platform.yaml)
#
# Secrets created (idempotent — re-run with a new password in .env to rotate
# bex-builder; bex-kpack-builder's is generated here and kept, and deleting its
# Secret before a re-run rotates it):
#   bex-registry/zot-htpasswd          key htpasswd (bcrypt, the two users + the preserved ones)
#   bex-registry/bex-registry-push     key config.json (docker-config, bex-builder)
#   <kpack-ns>/bex-registry-push-kpack type dockerconfigjson (bex-kpack-builder)
#
# An operator from before bex-kpack-builder reads <build-ns>/bex-registry-push
# and grants the new user nothing. To upgrade such an install:
#   1. copy <build-ns>/bex-registry-push to bex-registry, where the new operator
#      reads it;
#   2. roll the new operator, which grants bex-kpack-builder in zot-config on its
#      first pass over an App (this script stops until it has);
#   3. run this script, then delete the copies it names in <build-ns>.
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

KPACK_USER=bex-kpack-builder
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

# own_entry USER PASSWORD — USER's htpasswd record on stdout. bcrypt is the only
# hash algorithm Zot's htpasswd accepts (-B). The password is read from stdin so
# it never appears in htpasswd's argv; -n prints the `user:$2y$…` record (no file
# written). Without a record there is no complete file to write: an error.
own_entry() {
	local line
	line="$(printf '%s\n' "$2" | "$HTPASSWD_BIN" -nB -i "$1")" || line=""
	[[ "$line" == "$1":?* ]] \
	  || { echo "error: $HTPASSWD_BIN made no entry for $1; no credential was changed" >&2; return 1; }
	printf '%s\n' "$line"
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
  echo "would ensure namespaces $REGISTRY_NS and $KPACK_NS"
  echo "would apply secret $REGISTRY_NS/zot-htpasswd (key htpasswd, refresh bex-builder and $KPACK_USER + preserve the operator's app-*, snap-* and bex-sandbox-* users)"
  echo "would apply secret $REGISTRY_NS/bex-registry-push (key config.json, user bex-builder → $REGISTRY)"
  echo "would apply secret $KPACK_NS/bex-registry-push-kpack (dockerconfigjson, ClusterBuilder user $KPACK_USER → $KPACK_REGISTRY)"
  exit 0
fi

# The zot Application creates bex-registry with CreateNamespace=true, but this
# script may run first.
kubectl get namespace "$REGISTRY_NS" >/dev/null 2>&1 || kubectl create namespace "$REGISTRY_NS" >/dev/null
kubectl get namespace "$KPACK_NS" >/dev/null 2>&1 || kubectl create namespace "$KPACK_NS" >/dev/null

# Everything is read and made before the first write, so a failure leaves every
# credential as it was.

# A running registry must let KPACK_USER push before kpack gets its credential,
# or the ClusterBuilder stops being Ready and buildpack builds wait for it. With
# no zot-config yet, the operator's first one grants it.
ZOT_CONFIG="$(read_secret_key "$REGISTRY_NS" zot-config config.json)"
if [ -n "$ZOT_CONFIG" ] && ! jq -e --arg user "$KPACK_USER" \
  'any(.http.accessControl.repositories["bex-cnb-builder"].policies[]?; .users | index($user))' <<<"$ZOT_CONFIG" >/dev/null; then
  echo "error: $REGISTRY_NS/zot-config does not grant $KPACK_USER yet: roll the operator that does first (the upgrade steps are at the top of this script); no credential was changed" >&2
  exit 1
fi

# kpack's user keeps the password its Secret holds; a Secret of another user, or
# none, gets a new one.
KPACK_CONFIG="$(read_secret_key "$KPACK_NS" bex-registry-push-kpack .dockerconfigjson)"
KPACK_PASSWORD="$(jq -r --arg registry "$REGISTRY" --arg user "$KPACK_USER" \
  '.auths[$registry] // {} | select(.username == $user) | .password // empty' <<<"$KPACK_CONFIG")"
[ -n "$KPACK_PASSWORD" ] || KPACK_PASSWORD="$(openssl rand -hex 16)"

# 1. htpasswd (bcrypt) Zot mounts via externalSecrets (deploy/gitops/base/zot.yaml).
# Refresh this script's own hashes but retain every repository-scoped identity
# the operator minted. Re-running this rotation script must not invalidate a live
# App, or a sandbox's save or resume, until the operator's next pass. Unknown
# and deprecated users (including bex-puller) are deliberately not carried
# forward.
EXISTING_HTPASSWD="$(read_secret_key "$REGISTRY_NS" zot-htpasswd htpasswd)"
BUILDER_LINE="$(own_entry bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD")"
KPACK_LINE="$(own_entry "$KPACK_USER" "$KPACK_PASSWORD")"
HTPASSWD="$({
  printf '%s\n' "$BUILDER_LINE" "$KPACK_LINE"
  printf '%s\n' "$EXISTING_HTPASSWD" | awk -F: '$1 ~ /^(app|snap|bex-sandbox)-/ && NF == 2 { print }'
} | awk -F: 'NF == 2 && !seen[$1]++ { print }')"
apply_secret "$REGISTRY_NS" zot-htpasswd Opaque htpasswd "$HTPASSWD"

# 2. The operator's credential, beside Zot's own Secrets — docker-config at key
# config.json.
apply_secret "$REGISTRY_NS" bex-registry-push Opaque config.json "$(registry_config bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD")"

# 3. The cluster-scoped `bex` ClusterBuilder's credential, in the namespace of its
# ServiceAccount, since Secret references are namespace-local. kpack reads only
# the standard dockerconfigjson type and key. Without it the controller reaches
# Zot anonymously and the builder remains NoLatestImage with a 401.
apply_secret "$KPACK_NS" bex-registry-push-kpack kubernetes.io/dockerconfigjson \
  .dockerconfigjson "$(registry_config "$KPACK_USER" "$KPACK_PASSWORD")"

echo "applied: $REGISTRY_NS/zot-htpasswd (bex-builder, $KPACK_USER + the preserved operator users), $REGISTRY_NS/bex-registry-push, $KPACK_NS/bex-registry-push-kpack"
echo "operator will mint per-App reg-pull-<name> / reg-pull-<tea-id>-<name> Secrets and add app-* htpasswd entries as Apps are reconciled"
echo "after first reconcile, restart Zot to load initial zot-config:  kubectl rollout restart statefulset zot -n $REGISTRY_NS"
OLD_COPIES="$(kubectl -n "$BUILD_NS" get secret bex-registry-push bex-registry-push-kpack bex-registry-pull --ignore-not-found -o name)"
if [ -n "$OLD_COPIES" ]; then
  echo "the operator no longer reads these copies of bex-builder; delete them:  kubectl -n $BUILD_NS delete ${OLD_COPIES//$'\n'/ }"
fi
