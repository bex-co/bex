#!/usr/bin/env bash
# Enable OpenBao's Kubernetes auth method and scope the bex-api ServiceAccount
# to tenants/* (docs/ADR013-secrets.md#5), idempotently — the same out-of-band deploy
# step pattern as authz-model.sh:
#   1. ensure the `kubernetes` auth method is enabled and configured
#      (kubernetes_host is the only field OpenBao requires explicitly; the
#      reviewer JWT/CA cert default to OpenBao's own mounted ServiceAccount
#      token via server.authDelegator when left unset),
#   2. write the `tenants-rw` policy: create/read/update/delete/list on
#      tenants/*, nothing else — no sys/*, no other mount,
#   3. write the `bex-api` role, binding ServiceAccount bex-api (ns
#      bex-system) to that policy,
#   4. write the `snapshot` policy (read on sys/storage/raft/snapshot only) and
#      the `bao-snapshot` role, binding ServiceAccount bao-snapshot (ns secrets)
#      — the identity the nightly openbao-backup CronJob uses (w1/m7 t006,
#      docs/ADR015-openbao-backup-restore.md),
#   5. write the `log-streams-read` policy and the `bex-log-forwarder` role: the
#      stream tokens, read-only,
#   6. write the `object-storage-keys-read` policy and the `bex-s3gw` role: the S3
#      access keys' secrets, read-only.
#
# A write OpenBao refuses stops the script, so a "wrote ..." line in a deploy's
# log means the write is in.
#
# These are cluster-wide raft-replicated writes, so they need only one
# unsealed endpoint — the leader, resolved by bao-endpoints.sh (shared with
# bao-init.sh). Reaching the leader directly (not the round-robin `openbao`
# Service) keeps this reliable in HA, and means a standalone run doesn't depend
# on bao-init.sh having run first in the same shell.
#
# Requires BAO_ROOT_TOKEN (from .env, written by scripts/ops/bao-init.sh) — never
# printed.
#
# Usage: scripts/ops/bao-k8s-auth.sh          # port-forwards each OpenBao pod, uses the leader
#        BAO_ADDR=http://... ...         # use an already-reachable OpenBao endpoint
#        DRY_RUN=1 ...                   # print intent, change nothing
# Requires: curl, yq v4; kubectl unless BAO_ADDR is set.
set -euo pipefail
# Resolve the script dir to an absolute path BEFORE cd so the source works from
# any cwd (a relative dirname would be stale after the cd).
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$here/../.."
# shellcheck disable=SC1091 — defines bao_resolve_endpoints / bao_cleanup_forwards
source "$here/bao-endpoints.sh"

# The role the code logs in with is bex-api (internal/secrets/store.go). It is bound
# to bex-api's ServiceAccount and to bex-s3's (config/s3gw, kustomize-prefixed
# bex-s3gw), which reads the S3 access keys' secrets at object-storage/keys/<id>
# (ADR112 D3); each pod authenticates with its own token. bex-s3 is bound here only
# until every gateway pod logs in with the role of its own that step 6 writes.
SA_NAME=bex-api,bex-s3gw
SA_NAMESPACE=bex-system
POLICY_NAME=tenants-rw
ROLE_NAME=bex-api

if [ -z "${BAO_ROOT_TOKEN:-}" ] && [ -f .env ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
fi
token="${BAO_ROOT_TOKEN:-}"
[ -n "$token" ] || { echo "error: BAO_ROOT_TOKEN is missing or empty (.env or environment) — run scripts/ops/bao-init.sh first" >&2; exit 1; }

if [ "${DRY_RUN:-}" = "1" ]; then
  echo "would ensure kubernetes auth method, policy $POLICY_NAME, role $ROLE_NAME ($SA_NAME.$SA_NAMESPACE)"
  exit 0
fi

# Install the cleanup trap BEFORE resolving so a partway failure in
# bao_resolve_endpoints (which has already launched port-forwards) can't orphan
# them.
trap bao_cleanup_forwards EXIT
bao_resolve_endpoints secrets
url="$bao_leader"

# Refuse to run against a sealed (or unreachable) leader: every write below
# would 503. Name the cause here instead of failing on the first of them.
if [ "$(curl -sf "$url/v1/sys/seal-status" | yq '.sealed' -)" != "false" ]; then
  echo "error: OpenBao at $url is sealed or unreachable — run scripts/ops/bao-init.sh first" >&2
  exit 1
fi

bao() { # METHOD PATH [JSON_BODY]
  # Root token via a curl --config file on stdin, never argv (ps/proc leak).
  # -f: a refused write is an exit status, not a body nobody reads.
  local args=(-sSf -X "$1" "$url/v1/$2")
  [ "${3:-}" != "" ] && args+=(-d "$3")
  printf 'header = "X-Vault-Token: %s"' "$token" | curl "${args[@]}" --config -
}

# --- 1. kubernetes auth method --------------------------------------------------
if [ "$(bao GET sys/auth | yq 'has("kubernetes/")' -)" = "true" ]; then
  echo "kubernetes auth method already enabled"
else
  bao POST sys/auth/kubernetes '{"type":"kubernetes"}' >/dev/null
  echo "enabled kubernetes auth method"
fi
bao POST auth/kubernetes/config '{"kubernetes_host":"https://kubernetes.default.svc"}' >/dev/null
echo "configured kubernetes auth method (in-cluster auto-detected reviewer JWT/CA cert)"

# --- 2. policy: tenants/* only, nothing else -------------------------------------
bao PUT "sys/policies/acl/$POLICY_NAME" \
  '{"policy":"path \"tenants/*\" { capabilities = [\"create\",\"read\",\"update\",\"delete\",\"list\"] }"}' >/dev/null
echo "wrote policy $POLICY_NAME"

# --- 3. role: bind the bex-api ServiceAccount to that policy ---------------------
bao POST "auth/kubernetes/role/$ROLE_NAME" \
  "$(printf '{"bound_service_account_names":"%s","bound_service_account_namespaces":"%s","token_policies":"%s","token_ttl":"1h"}' \
    "$SA_NAME" "$SA_NAMESPACE" "$POLICY_NAME")" >/dev/null
echo "wrote role $ROLE_NAME ($SA_NAME.$SA_NAMESPACE -> $POLICY_NAME)"

# --- 4. snapshot policy + role: the nightly openbao-backup CronJob (w1/m7 t006) --
# Least privilege: read on sys/storage/raft/snapshot only — enough to pull a Raft
# snapshot, nothing else (no tenants/*, no sys/* writes).
bao PUT "sys/policies/acl/snapshot" \
  '{"policy":"path \"sys/storage/raft/snapshot\" { capabilities = [\"read\"] }"}' >/dev/null
echo "wrote policy snapshot"

bao POST "auth/kubernetes/role/bao-snapshot" \
  '{"bound_service_account_names":"bao-snapshot","bound_service_account_namespaces":"secrets","token_policies":"snapshot","token_ttl":"15m"}' >/dev/null
echo "wrote role bao-snapshot (bao-snapshot.secrets -> snapshot)"

# --- 5. log stream tokens: read-only, nothing else (w6/m1002, ADR129 D4) ------------
# The log forwarder dials endpoints tenants choose, so it does not get bex-api's
# read-write tenants/* policy. It reads the tokens the log stream settings store
# at log-streams/<workspace>/<resource> (internal/logstreams.SecretPath) and the
# metrics stream tokens at metrics-streams/<workspace> (internal/metricsstream.
# SecretPath, w6/m1003), under the default tenant prefix, and nothing else.
bao PUT "sys/policies/acl/log-streams-read" \
  '{"policy":"path \"tenants/data/default/log-streams/*\" { capabilities = [\"read\"] }\npath \"tenants/data/default/metrics-streams/*\" { capabilities = [\"read\"] }"}' >/dev/null
echo "wrote policy log-streams-read"

bao POST "auth/kubernetes/role/bex-log-forwarder" \
  '{"bound_service_account_names":"bex-log-forwarder","bound_service_account_namespaces":"bex-system","token_policies":"log-streams-read","token_ttl":"1h"}' >/dev/null
echo "wrote role bex-log-forwarder (bex-log-forwarder.bex-system -> log-streams-read)"

# --- 6. S3 access key secrets: read-only, nothing else (ADR112 D3) ------------------
# The S3 gateway checks a request's signature with the secret bex-api stores at
# object-storage/keys/<key id> (internal/objectstorage.secretPath) under the key's
# workspace. Each + is one path segment: any workspace, any key, and nothing deeper.
bao PUT "sys/policies/acl/object-storage-keys-read" \
  '{"policy":"path \"tenants/data/+/object-storage/keys/+\" { capabilities = [\"read\"] }"}' >/dev/null
echo "wrote policy object-storage-keys-read"

bao POST "auth/kubernetes/role/bex-s3gw" \
  '{"bound_service_account_names":"bex-s3gw","bound_service_account_namespaces":"bex-system","token_policies":"object-storage-keys-read","token_ttl":"1h"}' >/dev/null
echo "wrote role bex-s3gw (bex-s3gw.bex-system -> object-storage-keys-read)"
