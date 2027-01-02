#!/usr/bin/env bash
# delete-audit.sh — w7/m12 + w2/m61 acceptance audit: zero leftovers after deletion.
#
# Verifies that deleting a service (APP), a static site (STATIC), a managed
# Postgres (DB), and/or a managed Key Value (KV) leaves no tenant artifacts
# on the platform. All four are optional — pass the ones you deleted.
#
# Checks per resource type:
#   APP / STATIC:
#     - App CR is absent
#     - no UID-owned Jobs, Pods, Secrets, ServiceAccounts, or NetworkPolicies
#       labeled app.bex.co/app=<name> in BEX_BUILD_NAMESPACE or
#       BEX_KPACK_BUILD_NAMESPACE
#     - no kpack Images or Builds labeled app.bex.co/app=<name>
#     - no static purge Job/Pod and no historical TLS Certificate/Secret
#     - no OpenBao env-var path services/<name>/env
#     - no OpenBao secret-file path services/<name>/files
#     - no <name>-env Secret in the apps namespace
#   STATIC only:
#     - no S3 objects under s3://<BEX_STATIC_S3_BUCKET>/<workspace>/<name>/
#   APP only (custom hosts):
#     - no TLS Secrets for <name>'s listed hosts in the apps namespace
#   Not checked: the registry, which answers no request without a login. The
#   operator's tests cover that purge (internal/controller/registry_cleanup_test.go).
#   DB:
#     - no CNPG Cluster CR named <name> in the apps namespace
#     - no backup-purge Job/Pod remains after its durable terminal result
#   KV:
#     - KeyValue CR, StatefulSet, PVC, both immutable Secrets, backup CronJob,
#       backup/purge Jobs and Pods, exact <name>-kv-tls Certificate and issued
#       TLS Secret, related CertificateRequests, and S3 prefix are absent
#
# Usage:
#   bash scripts/delete-audit.sh [--app NAME] [--static NAME] [--db NAME] [--kv NAME]
#   APPS_NS=<workspace> bash scripts/delete-audit.sh --kv <KeyValue-CR-name>
#   bash scripts/delete-audit.test.sh  # isolated TLS-residue/access-error regression
#
# Environment (reads from .env if present):
#   APPS_NS           — apps namespace (default: default)
#   BEX_BUILD_NAMESPACE — build Job namespace (default: APPS_NS)
#   BEX_KPACK_BUILD_NAMESPACE — where kpack builds (default: BEX_BUILD_NAMESPACE)
#   BEX_OPENBAO_URL   — OpenBao base URL (e.g. http://bao.bex-system.svc:8200)
#   BAO_TENANT        — workspace id the OpenBao paths and a static site's objects
#                       are keyed under (default: APPS_NS)
#   BAO_TOKEN         — OpenBao root/admin token
#   BEX_STATIC_S3_BUCKET / BEX_STATIC_S3_ENDPOINT — for S3 audit
#   BEX_KV_BACKUP_DESTINATION / BEX_KV_BACKUP_ENDPOINT — for KeyValue S3 audit
#                       (default: what the cluster's operator runs with)
#   BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID / _SECRET_ACCESS_KEY — for KeyValue
#                       S3 audit (default: the AWS_ pair)
#   AWS_ACCESS_KEY_ID / AWS_SECRET_ACCESS_KEY — for S3 audit
#
# Exit 0: all checks pass. Non-zero: which check failed is printed to stderr.
set -euo pipefail
cd "$(dirname "$0")/.."

if [ -f .env ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
fi
# shellcheck source=scripts/ops/lib/curl-auth.sh
. scripts/ops/lib/curl-auth.sh

APPS_NS="${APPS_NS:-default}"
BUILD_NS="${BEX_BUILD_NAMESPACE:-$APPS_NS}"
KPACK_BUILD_NS="${BEX_KPACK_BUILD_NAMESPACE:-$BUILD_NS}"
BAO_URL="${BEX_OPENBAO_URL:-}"
BAO_TENANT="${BAO_TENANT:-$APPS_NS}"
STATIC_BUCKET="${BEX_STATIC_S3_BUCKET:-}"
STATIC_ENDPOINT="${BEX_STATIC_S3_ENDPOINT:-}"
KV_BACKUP_DESTINATION="${BEX_KV_BACKUP_DESTINATION:-}"
KV_BACKUP_ENDPOINT="${BEX_KV_BACKUP_ENDPOINT:-}"

APP=""
STATIC=""
DB=""
KV=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    --app)    APP="$2";    shift 2 ;;
    --static) STATIC="$2"; shift 2 ;;
    --db)     DB="$2";     shift 2 ;;
    --kv)     KV="$2";     shift 2 ;;
    *) echo "Unknown flag: $1" >&2; exit 1 ;;
  esac
done

if [ -z "$APP$STATIC$DB$KV" ]; then
  echo "Usage: $0 [--app NAME] [--static NAME] [--db NAME] [--kv NAME]" >&2
  exit 1
fi

PASS=0
FAIL=0

ok()   { echo "  PASS  $1"; PASS=$((PASS+1)); }
fail() { echo "  FAIL  $1" >&2; FAIL=$((FAIL+1)); }
skip() { echo "  SKIP  $1 (prerequisite not configured)"; }

# s3_count: number of objects under a prefix. `aws s3 ls` exits 1 for a prefix
# that holds none, and 25x when it could not look.
s3_count() {
  local prefix="$1" endpoint="$2" listing status=0
  listing=$(aws s3 ls "$prefix" --recursive --endpoint-url "$endpoint" 2>/dev/null) || status=$?
  [ "$status" -le 1 ] || return 1
  printf '%s' "$listing" | grep -c '' || true
}

# operator_env: the value the cluster's operator runs with, empty when unset.
operator_env() {
  kubectl get deployment bex-controller-manager -n "${BEX_SYSTEM_NAMESPACE:-bex-system}" --ignore-not-found \
    -o "jsonpath={.spec.template.spec.containers[*].env[?(@.name==\"$1\")].value}" 2>/dev/null
}

# k8s_count: number of k8s resources matching a label selector in a namespace.
k8s_count() {
  local ns="$1" kind="$2" selector="$3" count
  if ! count=$(kubectl get "$kind" -n "$ns" -l "$selector" \
    --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' '); then
    echo "Cannot inspect $kind in $ns" >&2
    return 1
  fi
  printf '%s\n' "$count"
}

# Request names include a revision. Match exact issuance metadata instead of a
# prefix, without requesting CSR or Secret data in output.
kv_certificate_request_count() {
  local ns="$1" certificate="$2"
  kubectl get certificaterequests.cert-manager.io -n "$ns" \
    -o jsonpath='{range .items[*]}{.metadata}{"\n"}{end}' 2>/dev/null |
    python3 -c '
import json, sys
certificate = sys.argv[1]
count = 0
for line in sys.stdin:
    metadata = json.loads(line)
    annotations = metadata.get("annotations") or {}
    owners = metadata.get("ownerReferences") or []
    if annotations.get("cert-manager.io/certificate-name") == certificate or any(
        owner.get("apiVersion", "").startswith("cert-manager.io/")
        and owner.get("kind") == "Certificate" and owner.get("name") == certificate
        for owner in owners
    ):
        count += 1
print(count)
' "$certificate" 2>/dev/null
}

# bao_holds: whether the workspace's OpenBao path holds any value, "yes" or
# "no", or else why that could not be read.
# Paths live under the tenants/ mount, prefixed by the workspace id (ADR013 §4).
# A deleted service's paths are retired, not removed (w5/156): they answer 200
# with an empty map, which counts as gone, as 404 does.
bao_holds() {
  local path="$1" answer
  answer=$(bex_curl_bao BAO_TOKEN -s -w '\n%{http_code}' --connect-timeout 2 --max-time 5 \
    "$BAO_URL/v1/tenants/data/$BAO_TENANT/$path") || { echo "no answer"; return; }
  case "${answer##*$'\n'}" in
    404) echo no ;;
    200)
      printf '%s' "${answer%$'\n'*}" | python3 -c '
import json, sys
print("yes" if (json.load(sys.stdin).get("data") or {}).get("data") else "no")' 2>/dev/null || echo "not JSON"
      ;;
    *) echo "HTTP ${answer##*$'\n'}" ;;
  esac
}

# ---- per-app checks (applies to both APP and STATIC) ----
audit_app() {
  local name="$1"
  echo ""
  echo "── App: $name ──"

  local cnt
  cnt=$(kubectl get apps.app.bex.co -n "$APPS_NS" "$name" \
    --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
  if [ "$cnt" = "0" ]; then
    ok "App $name is absent from $APPS_NS"
  else
    fail "App $name still exists in $APPS_NS (finalization incomplete)"
  fi

  local ns kind
  for ns in $(printf '%s\n' "$BUILD_NS" "$KPACK_BUILD_NS" | sort -u); do
    for kind in jobs pods secrets serviceaccounts networkpolicies; do
      cnt=$(k8s_count "$ns" "$kind" "app.bex.co/app=$name")
      if [ "$cnt" = "0" ]; then
        ok "no App-owned $kind for $name in $ns"
      else
        fail "$cnt App-owned $kind still exist for $name in $ns"
      fi
    done

    for kind in images.kpack.io builds.kpack.io; do
      cnt=$(kubectl get "$kind" -n "$ns" -l "app.bex.co/app=$name" \
        --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
      if [ "$cnt" = "0" ]; then
        ok "no $kind for $name in $ns"
      else
        fail "$cnt $kind object(s) still exist for $name in $ns"
      fi
    done
  done

  cnt=$(kubectl get certificate -n "$APPS_NS" -o name 2>/dev/null | \
    awk -v prefix="certificate.cert-manager.io/$name-tls" 'index($0, prefix) == 1 {n++} END {print n+0}')
  if [ "$cnt" = "0" ]; then
    ok "no TLS Certificates reserved for $name in $APPS_NS"
  else
    fail "$cnt TLS Certificate(s) still exist for $name in $APPS_NS"
  fi
  cnt=$(kubectl get secret -n "$APPS_NS" -o name 2>/dev/null | \
    awk -v prefix="secret/$name-tls" 'index($0, prefix) == 1 {n++} END {print n+0}')
  if [ "$cnt" = "0" ]; then
    ok "no TLS Secrets/private keys reserved for $name in $APPS_NS"
  else
    fail "$cnt TLS Secret(s) still exist for $name in $APPS_NS"
  fi

  # OpenBao env vars and secret files
  if [ -n "$BAO_URL" ] && [ -n "${BAO_TOKEN:-}" ]; then
    local path held
    for path in "services/$name/env" "services/$name/files"; do
      held=$(bao_holds "$path")
      case "$held" in
        no) ok "no OpenBao values at $path" ;;
        yes) fail "OpenBao path $path still holds values" ;;
        *) fail "could not read OpenBao path $path ($held)" ;;
      esac
    done
  else
    skip "OpenBao check ($name) — BEX_OPENBAO_URL or BAO_TOKEN not set"
  fi

  # <name>-env Secret in apps namespace
  cnt=$(kubectl get secret -n "$APPS_NS" "${name}-env" \
    --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
  if [ "$cnt" = "0" ]; then
    ok "no ${name}-env Secret in $APPS_NS"
  else
    fail "${name}-env Secret still exists in $APPS_NS"
  fi
}

# ---- static-site S3 check ----
audit_static_s3() {
  local name="$1"
  echo ""
  echo "── Static site S3: $name ──"
  if [ -n "$STATIC_BUCKET" ] && [ -n "$STATIC_ENDPOINT" ]; then
    # Where the operator publishes (StaticAppPrefix and OwnStatic in
    # lego/operator/internal/identity), with the shared key or the workspace's
    # own: an App in the default namespace has no workspace in its path.
    local cnt prefix prefixes=("s3://$STATIC_BUCKET/$BAO_TENANT/$name/" "s3://$STATIC_BUCKET/st-$BAO_TENANT/$name/")
    [ "$BAO_TENANT" != default ] || prefixes=("s3://$STATIC_BUCKET/$name/")
    for prefix in "${prefixes[@]}"; do
      if ! cnt=$(s3_count "$prefix" "$STATIC_ENDPOINT"); then
        fail "could not list $prefix"
      elif [ "$cnt" = "0" ]; then
        ok "no S3 objects under $prefix"
      else
        fail "$cnt S3 object(s) still under $prefix"
      fi
    done
  else
    skip "S3 check ($name) — BEX_STATIC_S3_BUCKET or BEX_STATIC_S3_ENDPOINT not set"
  fi
}

# ---- Postgres (DB) checks ----
audit_db() {
  local name="$1"
  echo ""
  echo "── Postgres: $name ──"

  local cnt
  cnt=$(kubectl get databases.app.bex.co -n "$APPS_NS" "$name" \
    --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
  if [ "$cnt" = "0" ]; then
    ok "Database $name is absent from $APPS_NS"
  else
    fail "Database $name still exists in $APPS_NS (finalization incomplete)"
  fi

  # CNPG Cluster should be gone (cascaded by ownerRef)
  cnt=$(kubectl get cluster.postgresql.cnpg.io -n "$APPS_NS" "$name" \
    --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
  if [ "$cnt" = "0" ]; then
    ok "CNPG Cluster $name gone from $APPS_NS"
  else
    fail "CNPG Cluster $name still exists in $APPS_NS (deletion in progress?)"
  fi

  for kind in jobs pods; do
    cnt=$(k8s_count "$APPS_NS" "$kind" "app.bex.co/database=$name,app.bex.co/component=database-backup-purge")
    if [ "$cnt" = "0" ]; then
      ok "no durable backup-purge $kind remains for $name"
    else
      fail "$cnt backup-purge $kind remain for $name"
    fi
  done
}

# ---- Key Value (KV) checks ----
audit_kv() {
  local name="$1"
  echo ""
  echo "── Key Value: $name ──"

  local cnt
  cnt=$(kubectl get keyvalues.app.bex.co -n "$APPS_NS" "$name" \
    --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
  if [ "$cnt" = "0" ]; then
    ok "KeyValue $name is absent from $APPS_NS"
  else
    fail "KeyValue $name still exists in $APPS_NS"
  fi

  # PVCs — the StatefulSetPersistentVolumeClaimRetentionPolicy (WhenDeleted=Delete)
  # should have removed them with the StatefulSet.
  cnt=$(kubectl get pvc -n "$APPS_NS" -l "app.bex.co/keyvalue=$name" \
    --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
  if [ "$cnt" = "0" ]; then
    ok "no PVCs for KeyValue $name in $APPS_NS"
  else
    fail "$cnt PVC(s) still exist for KeyValue $name in $APPS_NS"
  fi

  # StatefulSet itself should be gone (ownerRef on KeyValue CR)
  cnt=$(kubectl get statefulset -n "$APPS_NS" "$name" \
    --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
  if [ "$cnt" = "0" ]; then
    ok "StatefulSet $name gone from $APPS_NS"
  else
    fail "StatefulSet $name still exists in $APPS_NS (deletion in progress?)"
  fi

  local secret_name
  for secret_name in "$name" "${name}-auth"; do
    cnt=$(kubectl get secret -n "$APPS_NS" "$secret_name" \
      --ignore-not-found -o name 2>/dev/null | wc -l | tr -d ' ')
    if [ "$cnt" = "0" ]; then
      ok "KeyValue Secret $secret_name is absent"
    else
      fail "KeyValue Secret $secret_name still exists in $APPS_NS"
    fi
  done
  # A password replacement writes the new authority under a new name
  # (w22/m1113), and the operator labels every authority with its store.
  # Names only; a refused list is a failure, never evidence of absence.
  local authorities
  if ! authorities=$(kubectl get secret -n "$APPS_NS" \
    -l "app.bex.co/keyvalue-authority=$name" -o name 2>/dev/null); then
    fail "could not list KeyValue password authorities for $name in $APPS_NS"
  elif [ -n "$authorities" ]; then
    fail "$(printf '%s\n' "$authorities" | wc -l | tr -d ' ') KeyValue password authority Secret(s) still exist for $name in $APPS_NS"
  else
    ok "no KeyValue password authority Secrets for $name"
  fi

  # Certificate and issued Secret share the operator's exact reserved name.
  # --ignore-not-found suppresses absence only; authorization/transport errors
  # are failures, never evidence that TLS material was removed. Read names only.
  local tls_kind tls_resource
  for tls_kind in certificates.cert-manager.io secret; do
    if ! tls_resource=$(kubectl get "$tls_kind" -n "$APPS_NS" "${name}-kv-tls" \
      --ignore-not-found -o name 2>/dev/null); then
      fail "could not verify KeyValue TLS $tls_kind ${name}-kv-tls in $APPS_NS"
    elif [ -n "$tls_resource" ]; then
      fail "KeyValue TLS $tls_kind ${name}-kv-tls still exists in $APPS_NS"
    else
      ok "KeyValue TLS $tls_kind ${name}-kv-tls is absent from $APPS_NS"
    fi
  done
  if ! cnt=$(kv_certificate_request_count "$APPS_NS" "${name}-kv-tls"); then
    fail "cannot inspect CertificateRequests for ${name}-kv-tls in $APPS_NS"
  elif [ "$cnt" = "0" ]; then
    ok "no CertificateRequests for KeyValue $name in $APPS_NS"
  else
    fail "$cnt CertificateRequest(s) still exist for KeyValue $name in $APPS_NS"
  fi

  local component kind
  for component in keyvalue-backup keyvalue-backup-purge; do
    for kind in cronjobs jobs pods; do
      cnt=$(k8s_count "$APPS_NS" "$kind" "app.bex.co/keyvalue-job=$name,app.bex.co/component=$component")
      if [ "$cnt" = "0" ]; then
        ok "no $component $kind remain for $name"
      else
        fail "$cnt $component $kind remain for $name"
      fi
    done
  done

  if { [ -z "$KV_BACKUP_DESTINATION" ] && ! KV_BACKUP_DESTINATION=$(operator_env BEX_KV_BACKUP_DESTINATION); } ||
    { [ -z "$KV_BACKUP_ENDPOINT" ] && ! KV_BACKUP_ENDPOINT=$(operator_env BEX_KV_BACKUP_ENDPOINT); }; then
    fail "could not read where the operator writes KeyValue backups"
  elif [ -n "$KV_BACKUP_DESTINATION" ] && [ -n "$KV_BACKUP_ENDPOINT" ] && command -v aws >/dev/null 2>&1; then
    local prefix="${KV_BACKUP_DESTINATION%/}/$name/"
    if [ -n "${BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID:-}" ]; then
      export AWS_ACCESS_KEY_ID="$BEX_BACKUP_READER_KEYVALUE_ACCESS_KEY_ID"
      export AWS_SECRET_ACCESS_KEY="${BEX_BACKUP_READER_KEYVALUE_SECRET_ACCESS_KEY:-}"
    fi
    if ! cnt=$(s3_count "$prefix" "$KV_BACKUP_ENDPOINT"); then
      fail "could not list $prefix"
    elif [ "$cnt" = "0" ]; then
      ok "no KeyValue backup objects under $prefix"
    else
      fail "$cnt KeyValue backup object(s) remain under $prefix"
    fi
  else
    skip "KeyValue S3 check ($name) — backup endpoint/destination or aws CLI not configured"
  fi
}

# ---- main ----
echo "=== delete-audit: checking for zero leftovers after deletion ==="

# Not `[ … ] && audit_app … && …`: bash ignores set -e in every command of an &&
# list but the last, and a refused read has to end the audit.
if [ -n "$APP" ]; then audit_app "$APP"; fi
if [ -n "$STATIC" ]; then
  audit_app "$STATIC"
  audit_static_s3 "$STATIC"
fi
if [ -n "$DB" ]; then audit_db "$DB"; fi
if [ -n "$KV" ]; then audit_kv "$KV"; fi

echo ""
echo "=== result: ${PASS} passed, ${FAIL} failed ==="
[ "$FAIL" -eq 0 ]
