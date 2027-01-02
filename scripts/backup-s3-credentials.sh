#!/usr/bin/env bash
# Provision, verify, and retire the per-store backup S3 credentials (w5/m63,
# docs/ADR050-encrypted-platform-backups.md §3).
#
# Every off-cluster backup destination once wrote with the SAME shared
# Terraform-state key (TF_STATE_ACCESS_KEY/SECRET_KEY), which could read, write,
# and delete every backup in bex-tfstate. This script replaced that
# with two Wasabi IAM identities PER STORE, each scoped to that store's own
# bucket prefix:
#
#   <store>-backup-writer : PutObject/DeleteObject/ListBucket, NO GetObject,
#                           but for the three Postgres stores: Barman reads its
#                           own backup.info files to apply retention
#                           -> installed in-cluster as the backup Job's Secret
#   <store>-backup-reader : GetObject/ListBucket only
#                           -> NOT installed in-cluster; captured to a mode-0600
#                              file for the operator to record in .env, where the
#                              restore scripts source it (ADR050 §Recovery flow)
#
# A leaked writer Secret can then overwrite/delete backups (an integrity concern
# tracked separately) but, outside Postgres, can no longer READ their contents.
# Combined with Tier A age encryption (etcd/OpenBao/KeyValue) and Tier B SSE
# (Barman Postgres), backup confidentiality no longer rides on the shared state
# key staying secret.
#
# Store registry (prefix under bex-tfstate | writer Secret ns/name | secret shape):
#   etcd            etcd-snapshots     kube-system/etcd-backup-s3     endpoint+aws
#   openbao         openbao-snapshots  secrets/openbao-backup-s3      endpoint+aws
#   keyvalue        keyvalue           <apps-ns>/bex-kv-backup-s3     aws-only
#   bex-db          bex-db             bex-system/bex-db-backup-s3    aws-only
#   tenant-postgres postgres           <apps-ns>/bex-db-backup-s3     aws-only
#   auth-dbs        auth-dbs           auth/auth-dbs-backup-s3        aws-only
#   prometheus      prometheus-blocks  monitoring/prometheus-backup-s3 endpoint+aws
#   loki            loki-logs          monitoring/loki-backup-s3      endpoint+aws
#
# keyvalue and tenant-postgres are the two tenant stores. Where the operator
# gives each workspace its own backup key (BEX_TENANT_BACKUP_KEYS=workspace), only
# a datastore in the apps namespace itself still uses their shared Secrets. With
# none there, `provision` installs neither, `verify` takes a missing one as
# retired, and `retire-shared` deletes those an earlier run installed.
#
# Decision (per-store, not shared): bex-db and tenant-postgres get DISTINCT writer
# identities even though their in-cluster Secrets share the name bex-db-backup-s3
# (they live in different namespaces — bex-system vs the apps namespace — and back
# different prefixes: bex-db vs postgres). Sharing one credential across both would
# re-widen the very blast radius this script exists to shrink.
#
# Secret values stay out of argv, stdout, Git, and generated manifests. The AWS
# CLI runs in a pinned container (Wasabi IAM is AWS-compatible).
#
# Usage:
#   scripts/backup-s3-credentials.sh provision      [store...]   # default: all
#   scripts/backup-s3-credentials.sh provision-reader [store...] # a reader alone; default: all that have one
#   scripts/backup-s3-credentials.sh provision      tenant-minter  # the key the operator mints workspace keys with
#   scripts/backup-s3-credentials.sh provision      tenant-policy  # what a workspace's own keys may do
#   scripts/backup-s3-credentials.sh verify         [store...]
#   scripts/backup-s3-credentials.sh verify         tenant-policy
#   scripts/backup-s3-credentials.sh revoke-legacy               # all stores
#   DRY_RUN=1 scripts/backup-s3-credentials.sh retire-shared     # the two tenant stores' shared Secrets
#
# Tenant Postgres needs read/write for archiving, recovery, and logical exports,
# so its restores use the key the cluster holds and it has no reader.
# Every other store's reader goes to ./.backup-reader-creds.env (mode 0600), where
# a later run replaces only its own stores' lines.
# `provision` mints a writer and a reader, but for Key Value the writer alone.
# `provision-reader` mints a reader and leaves the writer and the cluster as they
# are: for Key Value, and for a checkout whose .env lacks a store's reader.
# `verify` proves the positive/negative access matrix per store with a random
# probe. `verify tenant-policy` does the same for a workspace's own two keys, with
# IAM users it makes and deletes: one reaches its Postgres archives, the other
# its Key Value backups, disk snapshots and logical exports, and neither the
# other's or another workspace's. A user with any other name gets nothing from
# either policy. `revoke-legacy` refuses until
# every backup Secret carries a per-store writer credential rather than the
# shared TF_STATE_* key. `retire-shared` refuses until nothing on the cluster
# uses the two tenant stores' shared keys, and leaves Wasabi alone: revoking the
# keys is the step after it (ADR050 §3).
#
# provision, provision-reader and verify tenant-policy make IAM users, policies
# and keys with Wasabi's root key (scripts/ops/lib/wasabi-root.sh), never the
# TF_STATE_* key.
#
# A tenant policy's text is proven the same way, under a policy of its own, before
# a workspace's key follows it: a text that fails is not published.
#
# A changed tenant policy is published only from the cluster whose operator mints
# the workspace keys that follow it. CONFIRM_CONTEXT=<its kubectl context>
# publishes from one that has no minter yet, such as a rebuilt cluster.
# tenant-minter comes first: it makes the policies that are missing and leaves
# the installed Postgres one as it is, which tenant-policy replaces once the
# operator has given each workspace its second key.
set -euo pipefail
cd "$(dirname "$0")/.."
. scripts/ops/lib/require-bash.sh
require_bash 4

COMMAND="${1:-}"
case "$COMMAND" in
  provision|provision-reader|verify|revoke-legacy|retire-shared) ;;
  *) echo "usage: $0 {provision|provision-reader|verify|revoke-legacy|retire-shared} [store...]" >&2; exit 2 ;;
esac
shift || true

. scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
. scripts/ops/lib/wasabi-root.sh
bex_wasabi_root

command -v docker >/dev/null || { echo "error: docker not found" >&2; exit 1; }
command -v jq >/dev/null || { echo "error: jq not found" >&2; exit 1; }
command -v kubectl >/dev/null || { echo "error: kubectl not found" >&2; exit 1; }

AWS_CLI_IMAGE="${AWS_CLI_IMAGE:-amazon/aws-cli:2.22.35@sha256:6977c83ae3dc99f28fcf8276b9ea5eec33833cd5be40574b34112e98113ec7a2}"
[[ "$AWS_CLI_IMAGE" =~ ^[^[:space:]@]+@sha256:[0-9a-f]{64}$ ]] || {
  echo "error: AWS_CLI_IMAGE must be pinned by sha256 digest" >&2
  exit 1
}
IAM_ENDPOINT="${WASABI_IAM_ENDPOINT:-https://iam.wasabisys.com}"
S3_ENDPOINT="${TF_STATE_ENDPOINT:-}"
S3_REGION="${TF_STATE_REGION:-}"
BUCKET="${TF_STATE_BUCKET:-bex-tfstate}"
APPS_NAMESPACE="${BEX_APPS_NAMESPACE:-default}"
READER_FILE="${BACKUP_READER_CREDS_FILE:-.backup-reader-creds.env}"

# The shared key the backup Secrets held before this script, which
# revoke-legacy looks for.
STATE_ACCESS="${TF_STATE_ACCESS_KEY:-}"

# Store registry. Each entry: prefix | writer-secret-namespace | writer-secret-name | shape
# shape=endpoint => the writer Secret also carries S3_ENDPOINT/S3_BUCKET/AWS_DEFAULT_REGION
#                    (the etcd, OpenBao, Prometheus and Loki CronJobs read those via envFrom);
#                    aws => AWS keys only.
declare -A STORE_PREFIX=(
  [etcd]=etcd-snapshots
  [openbao]=openbao-snapshots
  [keyvalue]=keyvalue
  [bex-db]=bex-db
  [tenant-postgres]=postgres
  [auth-dbs]=auth-dbs
  [prometheus]=prometheus-blocks
  [loki]=loki-logs
)
declare -A STORE_SECRET_NS=(
  [etcd]=kube-system
  [openbao]=secrets
  [keyvalue]="$APPS_NAMESPACE"
  [bex-db]=bex-system
  [tenant-postgres]="$APPS_NAMESPACE"
  [auth-dbs]=auth
  [prometheus]=monitoring
  [loki]=monitoring
)
declare -A STORE_SECRET_NAME=(
  [etcd]=etcd-backup-s3
  [openbao]=openbao-backup-s3
  [keyvalue]=bex-kv-backup-s3
  [bex-db]=bex-db-backup-s3
  [tenant-postgres]=bex-db-backup-s3
  [auth-dbs]=auth-dbs-backup-s3
  [prometheus]=prometheus-backup-s3
  [loki]=loki-backup-s3
)
declare -A STORE_SHAPE=(
  [etcd]=endpoint
  [openbao]=endpoint
  [keyvalue]=aws
  [bex-db]=aws
  [tenant-postgres]=aws
  [auth-dbs]=aws
  [prometheus]=endpoint
  [loki]=endpoint
)
ALL_STORES=(etcd openbao keyvalue bex-db tenant-postgres auth-dbs prometheus loki)
# The datastores each tenant store backs up.
declare -A TENANT_KIND=(
  [keyvalue]=keyvalues.app.bex.co
  [tenant-postgres]=databases.app.bex.co
)

require_nonempty() {
  local name="$1" value="$2"
  [ -n "$value" ] || { echo "error: $name is missing or empty" >&2; exit 1; }
}

selected_stores() {
  if [ "$#" -eq 0 ]; then
    printf '%s\n' "${ALL_STORES[@]}"
    return
  fi
  local store
  for store in "$@"; do
    [ -n "${STORE_PREFIX[$store]:-}" ] || { echo "error: unknown store: $store" >&2; exit 1; }
    printf '%s\n' "$store"
  done
}

# root_iam / root_s3 run as the out-of-band bootstrap credential, used ONLY to
# create/rotate the scoped identities — never mounted into any workload.
root_iam() {
  (
    export AWS_ACCESS_KEY_ID="$ROOT_ACCESS"
    export AWS_SECRET_ACCESS_KEY="$ROOT_SECRET"
    export AWS_DEFAULT_REGION=us-east-1
    docker run --rm -i \
      -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      -v "$1:/policy.json:ro" \
      "$AWS_CLI_IMAGE" --endpoint-url "$IAM_ENDPOINT" iam "${@:2}"
  )
}

root_iam_nofile() {
  (
    export AWS_ACCESS_KEY_ID="$ROOT_ACCESS"
    export AWS_SECRET_ACCESS_KEY="$ROOT_SECRET"
    export AWS_DEFAULT_REGION=us-east-1
    docker run --rm -i \
      -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      "$AWS_CLI_IMAGE" --endpoint-url "$IAM_ENDPOINT" iam "$@"
  )
}

credential_aws() {
  local access="$1" secret="$2" endpoint="$3" region="$4"
  shift 4
  (
    export AWS_ACCESS_KEY_ID="$access"
    export AWS_SECRET_ACCESS_KEY="$secret"
    export AWS_DEFAULT_REGION="$region"
    docker run --rm -i \
      -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      "$AWS_CLI_IMAGE" --endpoint-url "$endpoint" "$@"
  )
}

credential_s3() {
  credential_aws "$1" "$2" "$S3_ENDPOINT" "$S3_REGION" "${@:3}"
}

render_policy() {
  # $1 template file, $2 prefix -> stdout rendered JSON
  sed -e "s|__BUCKET__|$BUCKET|g" -e "s|__PREFIX__|$2|g" "$1"
}

put_scoped_policy() {
  local user="$1" policy_name="$2" template="$3" prefix="$4" tmp
  tmp="$(mktemp "${TMPDIR:-/tmp}/bex-backup-policy.XXXXXX")"
  render_policy "$template" "$prefix" >"$tmp"
  root_iam "$tmp" put-user-policy --user-name "$user" \
    --policy-name "$policy_name" --policy-document file:///policy.json >/dev/null
  rm -f "$tmp"
}

ensure_user() {
  local user="$1" policy_name="$2" template="$3" prefix="$4" extra_inline attached groups
  if ! root_iam_nofile get-user --user-name "$user" >/dev/null 2>&1; then
    root_iam_nofile create-user --user-name "$user" >/dev/null
    echo "created IAM user: $user"
  fi
  # Check authority before changing the policy of an existing user.
  extra_inline="$(root_iam_nofile list-user-policies --user-name "$user" \
    | jq -r --arg expected "$policy_name" '[.PolicyNames[] | select(. != $expected)] | length')"
  attached="$(root_iam_nofile list-attached-user-policies --user-name "$user" | jq '.AttachedPolicies | length')"
  groups="$(root_iam_nofile list-groups-for-user --user-name "$user" | jq '.Groups | length')"
  [ "$extra_inline" -eq 0 ] && [ "$attached" -eq 0 ] && [ "$groups" -eq 0 ] || {
    echo "error: $user has an unexpected inline/attached/group policy; refusing ambiguous authority" >&2
    exit 1
  }
  put_scoped_policy "$user" "$policy_name" "$template" "$prefix"
  echo "applied prefix-scoped policy: $user/$policy_name ($prefix)"
}

# mint_access_key prints "ACCESS SECRET" on stdout for the caller to consume in a
# subshell capture; the secret never enters argv.
mint_access_key() {
  local user="$1" key_json access secret key_count
  key_count="$(root_iam_nofile list-access-keys --user-name "$user" | jq '.AccessKeyMetadata | length')"
  [ "$key_count" -lt 2 ] || {
    echo "error: $user already has two access keys; rotate/delete one before re-provisioning" >&2
    exit 1
  }
  key_json="$(root_iam_nofile create-access-key --user-name "$user")"
  access="$(jq -r '.AccessKey.AccessKeyId' <<<"$key_json")"
  secret="$(jq -r '.AccessKey.SecretAccessKey' <<<"$key_json")"
  [ -n "$access" ] && [ -n "$secret" ] || { echo "error: Wasabi returned an incomplete key for $user" >&2; exit 1; }
  printf '%s %s' "$access" "$secret"
}

# The operator refuses a service or job that names a Secret with this label
# (LabelProtectedFromTenantMount in lego/types).
PROTECTED_LABEL=app.bex.co/protected-from-tenant-mount

install_writer_secret() {
  local namespace="$1" name="$2" shape="$3" access="$4" secret="$5" existing doc
  existing="$(kubectl -n "$namespace" get secret "$name" --ignore-not-found -o name)"
  doc="$(printf '%s\n%s\n' "$access" "$secret" | jq -cRn \
    --arg ns "$namespace" --arg name "$name" --arg shape "$shape" \
    --arg endpoint "$S3_ENDPOINT" --arg bucket "$BUCKET" --arg region "$S3_REGION" \
    --arg iamEndpoint "$IAM_ENDPOINT" --arg policyArn "${6:-}" --arg jobsPolicyArn "${7:-}" --arg protected "$PROTECTED_LABEL" \
    '[inputs] as [$access, $secret] |
    {apiVersion:"v1",kind:"Secret",type:"Opaque",
      metadata:{namespace:$ns,name:$name,labels:{"app.kubernetes.io/managed-by":"backup-s3-credentials",($protected):"true"}},
      stringData:({AWS_ACCESS_KEY_ID:$access,AWS_SECRET_ACCESS_KEY:$secret}
        + if $shape == "endpoint" then
            {S3_ENDPOINT:$endpoint,S3_BUCKET:$bucket,AWS_DEFAULT_REGION:$region}
          elif $shape == "minter" then
            {IAM_ENDPOINT:$iamEndpoint,POLICY_ARN:$policyArn,JOBS_POLICY_ARN:$jobsPolicyArn}
          else {} end)}')"
  if [ -n "$existing" ]; then
    printf '%s' "$doc" | jq -c '{stringData, metadata: {labels: .metadata.labels,
      annotations: {"kubectl.kubernetes.io/last-applied-configuration": null}}}' \
      | kubectl -n "$namespace" patch secret "$name" --type=merge --patch-file=/dev/stdin >/dev/null
  else
    printf '%s' "$doc" | kubectl create -f - >/dev/null
  fi
}

writer_secret_uses_state_key() {
  # True when the in-cluster writer Secret still carries the shared state key.
  local namespace="$1" name="$2" access
  access="$(kubectl -n "$namespace" get secret "$name" -o json 2>/dev/null \
    | jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d')"
  [ -n "$access" ] && [ "$access" = "$STATE_ACCESS" ]
}

record_reader() {
  local store="$1" access="$2" secret="$3" up
  up="$(printf '%s' "$store" | tr '[:lower:]-' '[:upper:]_')"
  bex_set_env "$READER_FILE" "BEX_BACKUP_READER_${up}_ACCESS_KEY_ID=$access" \
    "BEX_BACKUP_READER_${up}_SECRET_ACCESS_KEY=$secret"
}

tenant_store() { [ -n "${TENANT_KIND[$1]:-}" ]; }

# operator_deployment prints the operator's Deployment, or nothing on a cluster
# without one.
operator_deployment() {
  kubectl -n bex-system get deployment bex-controller-manager --ignore-not-found -o json
}

# jq: this Deployment's operator gives each workspace its own backup key.
WORKSPACE_KEYS='any(.spec.template.spec.containers[].env[]?; .name == "BEX_TENANT_BACKUP_KEYS" and .value == "workspace")'

# shared_key_retired reports that this cluster has no use for the tenant store's
# shared key: the operator is set to give each workspace its own, and no
# datastore is in the apps namespace, where one would use the shared key. It
# ends the script when the cluster does not answer.
shared_key_retired() {
  local operator datastores
  operator="$(operator_deployment)" || {
    echo "error: could not read bex-system/bex-controller-manager, so whether $1 needs its shared key is unknown" >&2
    exit 1
  }
  jq -e "$WORKSPACE_KEYS" <<<"$operator" >/dev/null || return 1
  datastores="$(kubectl -n "$APPS_NAMESPACE" get "${TENANT_KIND[$1]}" -o name)" || {
    echo "error: could not list ${TENANT_KIND[$1]} in $APPS_NAMESPACE, so whether $1 needs its shared key is unknown" >&2
    exit 1
  }
  [ -z "$datastores" ]
}

has_reader() { [ "$1" != tenant-postgres ]; }

# Barman runs with the writer key of these stores. It reads the archive's
# backup.info files whenever it applies retention.
barman_store() {
  [ "$1" = bex-db ] || [ "$1" = tenant-postgres ] || [ "$1" = auth-dbs ]
}

# ensure_writer makes the store's writer identity with the policy it needs.
ensure_writer() {
  if barman_store "$1"; then
    ensure_user "bex-backup-writer-$1" BexBackupReadWrite infra/wasabi/backup-readwrite-policy.json "${STORE_PREFIX[$1]}"
  else
    ensure_user "bex-backup-writer-$1" BexBackupWrite infra/wasabi/backup-writer-policy.json "${STORE_PREFIX[$1]}"
  fi
}

# Each workspace has two keys: one Barman archives its Postgres databases with,
# and one its Key Value backups, disk snapshots and logical exports sign with.
# A policy's file is infra/wasabi/<its name without bex->-policy.json.
TENANT_POLICY=bex-tenant-backup
TENANT_JOBS_POLICY=bex-tenant-backup-jobs
TENANT_MINTER=bex-tenant-backup-minter # the IAM user, and its Secret in bex-system
# tenant-backup-jobs-policy.json names this bucket and prefix literally.
DISK_BUCKET=bex-disk-snapshots
DISK_PREFIX=disks

# policy_document prints one version of a managed policy, to compare.
policy_document() {
  root_iam_nofile get-policy-version --policy-arn "$1" --version-id "$2" |
    python3 -c '
import json
import sys
from urllib.parse import unquote

document = json.load(sys.stdin)["PolicyVersion"]["Document"]
if isinstance(document, str):
    document = json.loads(unquote(document))
print(json.dumps(document))
' | bex_policy_form
}

# require_archives_tested refuses while a tenant Postgres Cluster that archives
# still has Barman test that its archive is empty. Barman asks for the whole
# bucket first (HeadBucket), which the reviewed policy does not allow, so that
# Cluster would never archive its first WAL and a restore would fail at its end.
# The operator makes the test itself and marks each Cluster it writes.
require_archives_tested() {
  local clusters untested context
  context="$(kubectl config current-context)" || return
  clusters="$(kubectl get clusters.postgresql.cnpg.io -A -o json | jq -c '[.items[]
    | select(any(.spec.plugins[]?; .name == "barman-cloud.cloudnative-pg.io" and .isWALArchiver == true
        and .parameters.barmanObjectName == "bex-tenant-postgres"))
    | {name: "\(.metadata.namespace)/\(.metadata.name)",
       tested: (.metadata.annotations["cnpg.io/skipEmptyWalArchiveCheck"] == "enabled")}]')" || {
    echo "error: could not list the Postgres Clusters of $context, so $TENANT_POLICY stays as it is" >&2
    return 1
  }
  untested="$(jq -r '.[] | select(.tested | not) | "  " + .name' <<<"$clusters")" || return
  if [ -n "$untested" ]; then
    echo "error: refusing to publish $TENANT_POLICY: these Clusters of $context archive without cnpg.io/skipEmptyWalArchiveCheck, so Barman still needs the whole bucket for them:" >&2
    printf '%s\n' "$untested" >&2
    echo "Roll out the operator that sets it first. A Cluster that has never archived gets it once it does." >&2
    return 1
  fi
  echo "the $(jq length <<<"$clusters") archiving Postgres Clusters of $context need no whole-bucket listing" >&2
}

# jobs_user is the IAM user of workspace $1's second key. Wasabi puts only the
# user's name in a policy, so the name leaves out the workspace id's first
# letter and tenant-backup-jobs-policy.json spells its prefixes t${aws:username}.
# The operator's backupJobsUser makes the same name.
jobs_user() { printf '%s' "${1#t}"; }

# policy_user is the IAM user of workspace $2 that holds the policy $1.
policy_user() { if [ "$1" = "$TENANT_JOBS_POLICY" ]; then jobs_user "$2"; else printf '%s' "$2"; fi; }

# tenant_policy prints what Wasabi lists of the managed policy $1, or nothing,
# and tenant_policy_arn its ARN.
tenant_policy() {
  root_iam_nofile list-policies --scope Local | jq -c --arg name "$1" '.Policies[] | select(.PolicyName == $name)'
}
tenant_policy_arn() { tenant_policy "$1" | jq -r .Arn; }

# require_minting_context refuses a kubectl context whose operator does not mint
# keys with the policy $1, whose ARN is $2. That policy is the Wasabi account's,
# and the other checks read this one cluster: in another they find nothing to
# refuse for, whatever the keys' own cluster holds.
require_minting_context() {
  local context minted field=POLICY_ARN
  [ "$1" != "$TENANT_JOBS_POLICY" ] || field=JOBS_POLICY_ARN
  context="$(kubectl config current-context)" || return
  [ "${CONFIRM_CONTEXT:-}" != "$context" ] || return 0
  minted="$(kubectl -n bex-system get secret "$TENANT_MINTER" --ignore-not-found -o json |
    jq -r --arg field "$field" '.data[$field] // "" | @base64d')" || {
    echo "error: could not read bex-system/$TENANT_MINTER of $context, so the policies stay as they are" >&2
    return 1
  }
  [ "$minted" = "$2" ] || {
    echo "error: refusing to publish: the keys of $1 are not minted in $context, whose bex-system/$TENANT_MINTER is missing or names another policy" >&2
    echo "Select the cluster that mints them. If this is it, and its minter is not there or names no such policy yet, set CONFIRM_CONTEXT=$context." >&2
    return 1
  }
}

# require_workspace_keys refuses an operator that gives exports no Secret of
# their own: they would sign with the key that follows $TENANT_POLICY.
require_workspace_keys() {
  local context operator
  context="$(kubectl config current-context)" || return
  operator="$(operator_deployment)" || {
    echo "error: could not read the operator of $context, so $TENANT_POLICY stays as it is" >&2
    return 1
  }
  if [ -n "$operator" ] && ! jq -e "$WORKSPACE_KEYS" <<<"$operator" >/dev/null; then
    echo "error: refusing to publish $TENANT_POLICY: the operator of $context does not have BEX_TENANT_BACKUP_KEYS=workspace, so logical exports would sign with the Postgres key" >&2
    return 1
  fi
}

# require_split_keys refuses while anything of a workspace but Barman may still
# sign with the key that follows $TENANT_POLICY, which reaches its Postgres
# archives alone. Once the minter Secret names $TENANT_JOBS_POLICY, the operator
# moves the rest to the second key, and marks each Secret with the IAM user whose
# key it holds. A running Job may hold the key it started with.
require_split_keys() {
  local context minted left jobs_arn postgres="${STORE_SECRET_NAME[tenant-postgres]}"
  jobs_arn="$(tenant_policy_arn "$TENANT_JOBS_POLICY")" || return
  [ -n "$jobs_arn" ] || {
    echo "error: refusing to publish $TENANT_POLICY: there is no $TENANT_JOBS_POLICY yet; run provision tenant-minter first" >&2
    return 1
  }
  context="$(kubectl config current-context)" || return
  # A rebuilt cluster has no minter and no workspace's key yet.
  minted="$(kubectl -n bex-system get secret "$TENANT_MINTER" --ignore-not-found -o json |
    jq -r 'if .data.JOBS_POLICY_ARN then .data.JOBS_POLICY_ARN | @base64d else "none" end')" || {
    echo "error: could not read bex-system/$TENANT_MINTER of $context, so $TENANT_POLICY stays as it is" >&2
    return 1
  }
  [ -z "$minted" ] || [ "$minted" = "$jobs_arn" ] || {
    echo "error: refusing to publish $TENANT_POLICY: bex-system/$TENANT_MINTER of $context does not name $TENANT_JOBS_POLICY; run provision tenant-minter first" >&2
    return 1
  }
  # Only names leave jq: no key reaches a variable.
  left="$(
    kubectl get secrets -A -l "$PROTECTED_LABEL=true" -o json | jq -r --arg postgres "$postgres" '.items[] | .metadata as $m
      | select(($m.namespace | startswith("tea-")) and (.data.AWS_ACCESS_KEY_ID // "") != ""
          and $m.annotations["app.bex.co/backup-credential-workspace"] == $m.namespace
          and $m.annotations["app.bex.co/backup-credential-user"] !=
            ((if $m.name == $postgres then $m.namespace else $m.namespace[1:] end) + "/" + (.data.AWS_ACCESS_KEY_ID | @base64d)))
      | "  \($m.namespace)/Secret/\($m.name)"' &&
    kubectl get databases.app.bex.co -A -o json | jq -r --arg postgres "$postgres" '.items[]
      | select((.metadata.namespace | startswith("tea-")) and .status.backupS3SecretName == $postgres
          and any(.status.exports[]?; .phase != "failed" and .phase != "expired"))
      | "  \(.metadata.namespace)/Database/\(.metadata.name)"' &&
    kubectl get jobs.batch -A -o json | jq -r '.items[]
      | select((.metadata.namespace | startswith("tea-"))
          and all(.status.conditions[]?; (.type != "Complete" and .type != "Failed") or .status != "True")
          and any(.spec.template.spec.containers[].envFrom[]?.secretRef.name // ""; test("^bex-(db|kv|disk)-")))
      | "  \(.metadata.namespace)/Job/\(.metadata.name)"'
  )" || {
    echo "error: could not read which keys the workspaces of $context hold, so $TENANT_POLICY stays as it is" >&2
    return 1
  }
  [ -z "$left" ] || {
    echo "error: refusing to publish $TENANT_POLICY: these of $context may still sign with the Postgres key:" >&2
    printf '%s\n' "$left" >&2
    echo "The operator gives each its own key within a minute or two of provision tenant-minter, and a running Job ends by itself. Run this again then." >&2
    return 1
  }
}

# create_policy makes the managed policy $1 from the file $2 and prints its ARN.
create_policy() {
  root_iam "$2" create-policy --policy-name "$1" --policy-document file:///policy.json | jq -er '.Policy.Arn'
}

# ensure_tenant_policy makes the managed policy $1 the reviewed one and prints
# its ARN. A changed policy is published as a new default version, which every
# key already minted follows, one in use after about 12 minutes (ADR050 §3); the
# difference goes to stderr. The checks above have to pass first, and then the
# text itself, tried where no workspace's key follows it. IAM keeps five
# versions, so the oldest one makes room. Every step checks itself: errexit is
# off in the command substitution it runs in.
ensure_tenant_policy() (
  local name="$1" file="infra/wasabi/${1#bex-}-policy.json" tmp policy arn version versions oldest
  tmp="$(mktemp -d)" || return
  trap 'rm -rf -- "$tmp"' EXIT
  render_policy "$file" "" >"$tmp/policy.json" || return
  policy="$(tenant_policy "$name")" || return
  if [ -n "$policy" ]; then
    arn="$(jq -er '.Arn' <<<"$policy")" || return
    version="$(jq -er '.DefaultVersionId' <<<"$policy")" || return
    policy_document "$arn" "$version" >"$tmp/installed" || return
    bex_policy_form <"$tmp/policy.json" >"$tmp/reviewed" || return
    if cmp -s "$tmp/installed" "$tmp/reviewed"; then
      printf '%s\n' "$arn"
      return
    fi
    echo "publishing a new version of $name in place of $version:" >&2
    diff -u -L "installed ($version)" -L "$file" "$tmp/installed" "$tmp/reviewed" >&2 || true
    require_minting_context "$name" "$arn" || return
  fi
  if [ "$name" = "$TENANT_POLICY" ]; then
    require_archives_tested || return
    require_workspace_keys || return
    [ -z "$policy" ] || require_split_keys || return
  fi
  if [ "${DRY_RUN:-}" = "1" ]; then
    echo "DRY_RUN: would prove this text with IAM users of its own, then publish it as $name" >&2
    return
  fi
  prove_tenant_policy "$name" "$tmp/policy.json" >&2 || {
    echo "error: $file does not do at Wasabi what the checks above ask of it, so $name stays as it is" >&2
    return 1
  }
  if [ -z "$policy" ]; then
    create_policy "$name" "$tmp/policy.json"
    return
  fi
  versions="$(root_iam_nofile list-policy-versions --policy-arn "$arn")" || return
  if [ "$(jq '.Versions | length' <<<"$versions")" -ge 5 ]; then
    oldest="$(jq -er '[.Versions[] | select(.IsDefaultVersion | not)]
      | min_by(.VersionId | ltrimstr("v") | tonumber) | .VersionId' <<<"$versions")" || return
    root_iam_nofile delete-policy-version --policy-arn "$arn" --version-id "$oldest" >/dev/null || return
    echo "deleted its oldest version, $oldest" >&2
  fi
  version="$(root_iam "$tmp/policy.json" create-policy-version --policy-arn "$arn" \
    --policy-document file:///policy.json --set-as-default | jq -er '.PolicyVersion.VersionId')" || return
  policy_document "$arn" "$version" | cmp -s - "$tmp/reviewed" || {
    echo "error: $version of $name is not the reviewed policy" >&2
    return 1
  }
  echo "$version is the default version of $name" >&2
  echo "a key already in use follows it after about 12 minutes, so what one can reach before then proves nothing" >&2
  printf '%s\n' "$arn"
)

# tenant_prefix prints the bucket and the prefix that hold workspace $2's
# backups of kind $1.
tenant_prefix() {
  case "$1" in
    "Postgres backup") echo "$BUCKET postgres/$2-probe/" ;;
    "logical export") echo "$BUCKET postgres/logical-exports/$2-probe/" ;;
    "Key Value backup") echo "$BUCKET keyvalue/$2-probe/" ;;
    "disk snapshot") echo "$DISK_BUCKET $DISK_PREFIX/$2/probe/" ;;
  esac
}
TENANT_KINDS=("Postgres backup" "logical export" "Key Value backup" "disk snapshot")

# expect_out_of_reach proves that the key $2 $3, called $1, does nothing with
# the backup of kind $6 in workspace $4's prefix, called $5. The object exists:
# the root key writes it.
expect_out_of_reach() {
  local key="$1" access="$2" secret="$3" whose="$5" kind="$6" bucket prefix
  read -r bucket prefix <<<"$(tenant_prefix "$kind" "$4")"
  put_probe "$ROOT_ACCESS" "$ROOT_SECRET" "$bucket" "${prefix}x" >/dev/null || {
    echo "error: could not write $whose $kind with the root key" >&2
    return 1
  }
  expect_denied "$key reads $whose $kind" credential_s3 "$access" "$secret" s3api head-object --bucket "$bucket" --key "${prefix}x" || return
  expect_denied "$key overwrites $whose $kind" put_probe "$access" "$secret" "$bucket" "${prefix}x" || return
  expect_denied "$key deletes $whose $kind" credential_s3 "$access" "$secret" s3api delete-object --bucket "$bucket" --key "${prefix}x" || return
  expect_denied "$key lists $whose ${kind}s" credential_s3 "$access" "$secret" \
    s3api list-objects-v2 --bucket "$bucket" --prefix "$prefix" --max-keys 1
}

# prove_tenant_key proves what a workspace's key that follows the policy $1 can
# do: it is the key $2 $3 of workspace $4, and $5 is another workspace.
prove_tenant_key() {
  local key="jobs key" access="$2" secret="$3" mine="$4" other="$5" kind bucket prefix
  local reach=("${TENANT_KINDS[@]:1}") beyond=("${TENANT_KINDS[0]}")
  if [ "$1" = "$TENANT_POLICY" ]; then
    key="Postgres key" reach=("${TENANT_KINDS[0]}") beyond=("${TENANT_KINDS[@]:1}")
  fi
  printf '%s matrix (%s)\n' "$key" "$1"
  for kind in "${reach[@]}"; do
    read -r bucket prefix <<<"$(tenant_prefix "$kind" "$mine")"
    expect_allowed_eventually "$key writes its workspace's $kind" put_probe "$access" "$secret" "$bucket" "${prefix}x" || return
    expect_allowed "$key reads its workspace's $kind" credential_s3 "$access" "$secret" s3 cp "s3://$bucket/${prefix}x" - || return
    expect_allowed "$key lists its workspace's ${kind}s" credential_s3 "$access" "$secret" \
      s3api list-objects-v2 --bucket "$bucket" --prefix "$prefix" --max-keys 1 || return
  done
  for kind in "${beyond[@]}"; do
    expect_out_of_reach "$key" "$access" "$secret" "$mine" "its workspace's" "$kind" || return
  done
  for kind in "${TENANT_KINDS[@]}"; do
    expect_out_of_reach "$key" "$access" "$secret" "$other" "another workspace's" "$kind" || return
  done
  for kind in "${TENANT_KINDS[@]}"; do
    read -r bucket prefix <<<"$(tenant_prefix "$kind" "$mine")"
    expect_denied "$key lists every workspace's ${kind}s" credential_s3 "$access" "$secret" \
      s3api list-objects-v2 --bucket "$bucket" --prefix "${prefix%"$mine"*}" --max-keys 1 || return
  done
  for bucket in "$BUCKET" "$DISK_BUCKET"; do
    expect_denied "$key lists the bucket $bucket" credential_s3 "$access" "$secret" \
      s3api list-objects-v2 --bucket "$bucket" --max-keys 1 || return
    expect_denied "$key asks for the bucket $bucket (HeadBucket)" credential_s3 "$access" "$secret" \
      s3api head-bucket --bucket "$bucket" || return
  done
  expect_denied "$key administers IAM" credential_aws "$access" "$secret" "$IAM_ENDPOINT" us-east-1 \
    iam list-users --max-items 1 || return
  for kind in "${reach[@]}"; do
    read -r bucket prefix <<<"$(tenant_prefix "$kind" "$mine")"
    expect_allowed "$key deletes its workspace's $kind" credential_s3 "$access" "$secret" s3 rm "s3://$bucket/${prefix}x" || return
  done
}

# prove_tenant_policy proves the policy $1: the installed one, or the text in the
# file $2, which then gets a managed policy of its own that no workspace's key
# follows. Two IAM users try it. One is named as a workspace's is, and one's name
# only begins that way, so the policy must give it nothing. What this makes it
# deletes. The users are tea-zprobe* and ea-zprobe*, outside the operator's
# ^t?ea-[0-9a-v]{20}$, so a running operator neither adopts nor sweeps them.
prove_tenant_policy() (
  local name="$1" text="${2:-}" tmp policy version arn mine other odd kind bucket prefix credentials
  local users=() policies=()
  mine="tea-zprobe$(openssl rand -hex 7)" # as long as a workspace's id
  other="tea-zprobe$(openssl rand -hex 7)"
  odd="$mine-x"
  tmp="$(mktemp -d)" || return
  # shellcheck disable=SC2329 # the EXIT trap below runs it
  cleanup() {
    local workspace kind bucket prefix user id attached
    for workspace in "$mine" "$other" "$odd"; do
      for kind in "${TENANT_KINDS[@]}"; do
        read -r bucket prefix <<<"$(tenant_prefix "$kind" "$workspace")"
        credential_s3 "$ROOT_ACCESS" "$ROOT_SECRET" s3 rm "s3://$bucket/$prefix" --recursive >/dev/null 2>&1 || true
      done
    done
    for user in ${users[@]+"${users[@]}"}; do
      for id in $(root_iam_nofile list-access-keys --user-name "$user" 2>/dev/null | jq -r '.AccessKeyMetadata[].AccessKeyId'); do
        root_iam_nofile delete-access-key --user-name "$user" --access-key-id "$id" >/dev/null 2>&1 || true
      done
      for attached in $(root_iam_nofile list-attached-user-policies --user-name "$user" 2>/dev/null | jq -r '.AttachedPolicies[].PolicyArn'); do
        root_iam_nofile detach-user-policy --user-name "$user" --policy-arn "$attached" >/dev/null 2>&1 || true
      done
      root_iam_nofile delete-user --user-name "$user" >/dev/null 2>&1 || echo "warning: the IAM user $user is left; delete it by hand" >&2
    done
    for policy in ${policies[@]+"${policies[@]}"}; do
      root_iam_nofile delete-policy --policy-arn "$policy" >/dev/null 2>&1 || echo "warning: the IAM policy $policy is left; delete it by hand" >&2
    done
    rm -rf -- "$tmp"
  }
  trap cleanup EXIT
  # probe_policy makes a policy of the text in $1 and sets arn.
  probe_policy() {
    arn="$(create_policy "bex-probe-$(openssl rand -hex 7)" "$1")" || return
    policies+=("$arn")
  }
  # probe_user makes the user $1, which holds the policy $arn, and sets credentials.
  probe_user() {
    root_iam_nofile create-user --user-name "$1" >/dev/null || return
    users+=("$1")
    root_iam_nofile attach-user-policy --user-name "$1" --policy-arn "$arn" >/dev/null || return
    credentials="$(mint_access_key "$1")"
  }

  if [ -n "$text" ]; then
    probe_policy "$text" || return
  else
    policy="$(tenant_policy "$name")" || return
    [ -n "$policy" ] || {
      echo "error: there is no $name policy; run provision tenant-minter" >&2
      return 1
    }
    read -r arn version <<<"$(jq -r '"\(.Arn) \(.DefaultVersionId)"' <<<"$policy")"
    text="$tmp/installed"
    policy_document "$arn" "$version" >"$text" || return
  fi
  probe_user "$(policy_user "$name" "$mine")" || return
  prove_tenant_key "$name" "${credentials%% *}" "${credentials#* }" "$mine" "$other" || return

  # A new key is refused everything until Wasabi knows it, which would pass for
  # the policy's refusal. So the second user's copy of the text also allows one
  # object, outside what its name could reach: once the key writes that, the
  # text is in force for it.
  read -r bucket prefix <<<"$(tenant_prefix "${TENANT_KINDS[0]}" "$mine")"
  jq --arg object "arn:aws:s3:::$bucket/${prefix}known" \
    '.Statement += [{Sid: "KeyIsKnown", Effect: "Allow", Action: "s3:PutObject", Resource: $object}]' "$text" >"$tmp/odd" || return
  probe_policy "$tmp/odd" || return
  probe_user "$(policy_user "$name" "$odd")" || return
  expect_allowed_eventually "a user with another name has a key that works" \
    put_probe "${credentials%% *}" "${credentials#* }" "$bucket" "${prefix}known" || return
  for kind in "${TENANT_KINDS[@]}"; do
    expect_out_of_reach "a user with another name" "${credentials%% *}" "${credentials#* }" "$odd" "its own name's" "$kind" || return
  done
)

put_probe() { printf 'probe\n' | credential_s3 "$1" "$2" s3 cp - "s3://$3/$4" --only-show-errors; }

provision_tenant_minter() (
  local user="$TENANT_MINTER" ns=bex-system arn jobs_arn account tmp current prior credentials access secret
  # The installed Postgres policy stays until every other Secret holds a jobs
  # key (require_split_keys), which the operator mints once this is done.
  arn="$(tenant_policy_arn "$TENANT_POLICY")"
  [ -n "$arn" ] || arn="$(ensure_tenant_policy "$TENANT_POLICY")"
  jobs_arn="$(ensure_tenant_policy "$TENANT_JOBS_POLICY")"
  [ "${DRY_RUN:-}" != "1" ] || { echo "DRY_RUN: minted nothing"; return 0; }
  if [[ ! "$arn $jobs_arn" =~ ^arn:aws:iam::([0-9]{12}):policy/$TENANT_POLICY\ arn:aws:iam::[0-9]{12}:policy/$TENANT_JOBS_POLICY$ ]]; then
    echo "error: unexpected Wasabi tenant backup policy ARN" >&2
    return 1
  fi
  account="${BASH_REMATCH[1]}"
  # Before the operator hands out keys that follow it.
  prove_tenant_policy "$TENANT_JOBS_POLICY"
  tmp="$(mktemp "${TMPDIR:-/tmp}/bex-backup-minter.XXXXXX")"
  trap 'rm -f -- "$tmp"' EXIT
  sed -e "s|__USER_ARN__|arn:aws:iam::$account:user/tea-*|g" \
    -e "s|__POLICY_ARN__|$arn|g" \
    -e "s|__JOBS_USER_ARN__|arn:aws:iam::$account:user/$(jobs_user tea-)*|g" \
    -e "s|__JOBS_POLICY_ARN__|$jobs_arn|g" infra/wasabi/tenant-backup-minter-policy.json >"$tmp"

  if ! root_iam_nofile get-user --user-name "$user" >/dev/null 2>&1; then
    root_iam_nofile create-user --user-name "$user" >/dev/null
  fi
  if ! root_iam_nofile list-user-policies --user-name "$user" |
       jq -e 'all(.PolicyNames[]; . == "BexTenantBackupMinter")' >/dev/null ||
     ! root_iam_nofile list-attached-user-policies --user-name "$user" |
       jq -e '.AttachedPolicies | length == 0' >/dev/null ||
     ! root_iam_nofile list-groups-for-user --user-name "$user" |
       jq -e '.Groups | length == 0' >/dev/null; then
    echo "error: the tenant backup minter has unexpected IAM authority" >&2
    return 1
  fi
  root_iam "$tmp" put-user-policy --user-name "$user" \
    --policy-name BexTenantBackupMinter --policy-document file:///policy.json >/dev/null

  current="$(kubectl -n "$ns" get secret "$user" --ignore-not-found -o json)"
  prior="$(jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d' <<<"$current")"
  credentials="$(mint_access_key "$user")"
  access="${credentials%% *}"
  secret="${credentials#* }"
  if ! expect_allowed "minter can enumerate workspace users" \
      credential_aws "$access" "$secret" "$IAM_ENDPOINT" us-east-1 iam list-users --max-items 1 ||
     ! expect_denied "minter has no S3 access" \
      credential_s3 "$access" "$secret" s3api head-bucket --bucket "$BUCKET"; then
    root_iam_nofile delete-access-key --user-name "$user" --access-key-id "$access" >/dev/null
    return 1
  fi
  install_writer_secret "$ns" "$user" minter "$access" "$secret" "$arn" "$jobs_arn"
  if [ -n "$prior" ] && [ "$prior" != "$access" ]; then
    root_iam_nofile delete-access-key --user-name "$user" --access-key-id "$prior" >/dev/null
  fi
  echo "installed and verified the tenant backup minter"
  echo "next: once the operator has given each workspace its jobs key, provision tenant-policy, then verify tenant-policy"
)

read_writer_secret() {
  kubectl -n "${STORE_SECRET_NS[$1]}" get secret "${STORE_SECRET_NAME[$1]}" "${@:2}" -o json
}

provision_tenant_store() {
  local store="$1" writer="bex-backup-writer-$1" status installed keys access secret credentials
  ensure_writer "$store"

  installed="$(read_writer_secret "$store" --ignore-not-found)"
  access="$(jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d' <<<"$installed")"
  secret="$(jq -r '.data.AWS_SECRET_ACCESS_KEY // "" | @base64d' <<<"$installed")"
  keys="$(root_iam_nofile list-access-keys --user-name "$writer")"
  if [ -n "$access" ] && [ -n "$secret" ] &&
     BEX_BACKUP_INSTALLED_ACCESS="$access" jq -e \
       'any(.AccessKeyMetadata[]; .AccessKeyId == env.BEX_BACKUP_INSTALLED_ACCESS and .Status == "Active")' \
       <<<"$keys" >/dev/null; then
    # The key stays, so a Secret from before the label gets it here.
    kubectl -n "${STORE_SECRET_NS[$store]}" label secret "${STORE_SECRET_NAME[$store]}" \
      --overwrite "$PROTECTED_LABEL=true" >/dev/null
    verify_writer "$store" "$access" "$secret"
    return
  fi

  credentials="$(mint_access_key "$writer")"
  access="${credentials%% *}"
  secret="${credentials#* }"
  if verify_writer "$store" "$access" "$secret"; then
    install_writer_secret "${STORE_SECRET_NS[$store]}" "${STORE_SECRET_NAME[$store]}" \
      "${STORE_SHAPE[$store]}" "$access" "$secret"
    echo "installed scoped writer Secret for $store"
  else
    status=$?
    root_iam_nofile delete-access-key --user-name "$writer" --access-key-id "$access" >/dev/null
    return "$status"
  fi
}

provision_reader() {
  local store="$1" reader="bex-backup-reader-$1" credentials
  ensure_user "$reader" BexBackupRead infra/wasabi/backup-reader-policy.json "${STORE_PREFIX[$store]}"
  credentials="$(mint_access_key "$reader")"
  record_reader "$store" "${credentials%% *}" "${credentials#* }"
  echo "recorded reader credential for $store -> $READER_FILE (move into .env, then delete)"
}

provision_store() {
  local store="$1"
  local ns="${STORE_SECRET_NS[$store]}" name="${STORE_SECRET_NAME[$store]}" shape="${STORE_SHAPE[$store]}"
  local wcred waccess wsecret
  if tenant_store "$store"; then
    provision_tenant_store "$store"
    return
  fi

  ensure_writer "$store"

  wcred="$(mint_access_key "bex-backup-writer-$store")"
  waccess="${wcred%% *}"; wsecret="${wcred#* }"
  install_writer_secret "$ns" "$name" "$shape" "$waccess" "$wsecret"
  echo "installed writer Secret: $ns/$name ($store)"
  unset wcred waccess wsecret

  provision_reader "$store"
}

expect_allowed() {
  local label="$1"; shift
  if "$@" >/dev/null 2>&1; then printf 'PASS  allow  %s\n' "$label"
  else printf 'FAIL  allow  %s\n' "$label" >&2; return 1; fi
}

# expect_allowed_eventually waits out the seconds a new key takes to work.
expect_allowed_eventually() {
  local label="$1"; shift
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    if "$@" >/dev/null 2>&1; then printf 'PASS  allow  %s\n' "$label"; return 0; fi
    sleep "${BEX_RETRY_SECONDS:-3}"
  done
  printf 'FAIL  allow  %s\n' "$label" >&2
  return 1
}

expect_denied() {
  local label="$1" output status; shift
  set +e; output="$("$@" 2>&1)"; status=$?; set -e
  if [ "$status" -eq 0 ]; then
    printf 'FAIL  deny   %s (request unexpectedly succeeded)\n' "$label" >&2; return 1
  elif grep -Eqi 'AccessDenied|Forbidden|AllAccessDisabled|NoSuchBucket|status code:[[:space:]]*403' <<<"$output"; then
    printf 'PASS  deny   %s\n' "$label"
  else
    printf 'FAIL  deny   %s (no access-denied response)\n' "$label" >&2; return 1
  fi
}

# verify_writer proves what a store's writer key can and cannot do.
verify_writer() (
  local store="$1" access="$2" secret="$3" prefix="${STORE_PREFIX[$1]}"
  local probe outside
  probe="$prefix/.bex-security-probe/$(openssl rand -hex 16)" || return
  trap 'credential_s3 "$access" "$secret" s3 rm "s3://$BUCKET/$probe" >/dev/null 2>&1 || true' EXIT
  printf 'backup credential probe\n' |
    expect_allowed "$store put" credential_s3 "$access" "$secret" s3 cp - "s3://$BUCKET/$probe" || return
  expect_allowed "$store list" credential_s3 "$access" "$secret" s3api list-objects-v2 \
    --bucket "$BUCKET" --prefix "$probe" --max-keys 1 || return
  if barman_store "$store"; then
    expect_allowed "$store HeadBucket" credential_s3 "$access" "$secret" s3api head-bucket \
      --bucket "$BUCKET" || return
    expect_allowed "$store get" credential_s3 "$access" "$secret" s3 cp "s3://$BUCKET/$probe" - || return
  else
    expect_denied "$store get" credential_s3 "$access" "$secret" s3api head-object \
      --bucket "$BUCKET" --key "$probe" || return
    expect_denied "$store listing the bucket root" credential_s3 "$access" "$secret" s3api list-objects-v2 \
      --bucket "$BUCKET" --max-keys 1 || return
  fi
  for outside in bex-db auth-dbs etcd-snapshots openbao-snapshots postgres keyvalue prometheus-blocks loki-logs; do
    [ "$prefix" != "$outside" ] || continue
    expect_denied "$store reading $outside" credential_s3 "$access" "$secret" s3api head-object \
      --bucket "$BUCKET" --key "$outside/${probe#*/}" || return
  done
  expect_denied "$store reading Terraform state" credential_s3 "$access" "$secret" s3api head-object \
    --bucket "$BUCKET" --key infra/terraform.tfstate || return
  expect_denied "$store IAM administration" credential_aws "$access" "$secret" "$IAM_ENDPOINT" us-east-1 \
    iam list-users --max-items 1 || return
  expect_allowed "$store delete" credential_s3 "$access" "$secret" s3 rm "s3://$BUCKET/$probe" || return
  trap - EXIT
)

# verify_reader proves a store's reader, on a probe the writer puts and removes.
verify_reader() (
  local store="$1" writer_access="$2" writer_secret="$3" access="$4" secret="$5"
  local prefix="${STORE_PREFIX[$1]}" probe
  probe="s3://$BUCKET/$prefix/.bex-security-probe/$(openssl rand -hex 16)" || return
  trap 'credential_s3 "$writer_access" "$writer_secret" s3 rm "$probe" >/dev/null 2>&1 || true' EXIT
  printf 'backup credential probe\n' |
    credential_s3 "$writer_access" "$writer_secret" s3 cp - "$probe" >/dev/null || return
  expect_allowed "$store reader get" credential_s3 "$access" "$secret" s3 cp "$probe" - || return
  expect_allowed "$store reader list" credential_s3 "$access" "$secret" s3 ls "s3://$BUCKET/$prefix/" || return
  expect_denied "$store reader put" credential_s3 "$access" "$secret" s3 cp - "$probe-reader" || return
  expect_denied "$store reader delete" credential_s3 "$access" "$secret" s3 rm "$probe" || return
  expect_denied "$store reader listing the bucket root" credential_s3 "$access" "$secret" s3 ls "s3://$BUCKET/" || return
)

verify_store() {
  local store="$1" installed waccess wsecret raccess rsecret up
  installed="$(read_writer_secret "$store" --ignore-not-found)"
  if [ -z "$installed" ] && tenant_store "$store" && shared_key_retired "$store"; then
    echo "RETIRED  $store writer: each workspace has its own key (verify tenant-policy)"
    has_reader "$store" || return 0
    # With no writer left, the root key puts the reader's probe.
    bex_require_wasabi_root
    waccess="$ROOT_ACCESS" wsecret="$ROOT_SECRET"
  else
    waccess="$(jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d' <<<"$installed")"
    wsecret="$(jq -r '.data.AWS_SECRET_ACCESS_KEY // "" | @base64d' <<<"$installed")"
    [ -n "$waccess" ] && [ -n "$wsecret" ] || {
      echo "error: ${STORE_SECRET_NS[$store]}/${STORE_SECRET_NAME[$store]} is missing or lacks writer credentials" >&2; exit 1; }
    verify_writer "$store" "$waccess" "$wsecret"
    has_reader "$store" || return 0
  fi
  up="$(printf '%s' "$store" | tr '[:lower:]-' '[:upper:]_')"
  raccess="$(eval "printf '%s' \"\${BEX_BACKUP_READER_${up}_ACCESS_KEY_ID:-}\"")"
  rsecret="$(eval "printf '%s' \"\${BEX_BACKUP_READER_${up}_SECRET_ACCESS_KEY:-}\"")"
  [ -n "$raccess" ] && [ -n "$rsecret" ] || {
    echo "error: reader credential for $store not in env; load $READER_FILE (or .env) with bex_load_env (scripts/ops/lib/env-file.sh) first" >&2; exit 1; }
  verify_reader "$store" "$waccess" "$wsecret" "$raccess" "$rsecret"
}

# retire_shared deletes the tenant stores' shared Secrets from the apps
# namespace. It deletes neither unless all of these hold:
#   - every running operator gives each workspace its own key, and serves this
#     apps namespace;
#   - the apps namespace holds no datastore, nor a Postgres Cluster or Key Value
#     backup CronJob one left behind;
#   - every workspace's copy holds that workspace's own key, and no Secret of
#     these names anywhere else holds a shared one.
# The ObjectStore in the apps namespace stays: it holds no key, and the operator
# copies its spec into each workspace's namespace.
retire_shared() {
  local context operator left store name uid version answers="" held shared kept=0
  context="$(kubectl config current-context)"
  operator="$(operator_deployment)"
  jq -e "$WORKSPACE_KEYS"' and .status.observedGeneration == .metadata.generation and
      .status.updatedReplicas == .spec.replicas and .status.replicas == .spec.replicas' <<<"$operator" >/dev/null || {
    echo "error: not every running operator of $context has BEX_TENANT_BACKUP_KEYS=workspace, so backups may still use the shared keys" >&2
    exit 1
  }
  jq -e --arg apps "$APPS_NAMESPACE" '([.spec.template.spec.containers[].env[]?
      | select(.name == "BEX_APPS_NAMESPACE") | .value][0] // "default") == $apps' <<<"$operator" >/dev/null || {
    echo "error: $APPS_NAMESPACE is not the apps namespace of the operator of $context; set BEX_APPS_NAMESPACE to its value" >&2
    exit 1
  }
  left="$(kubectl -n "$APPS_NAMESPACE" get \
      databases.app.bex.co,keyvalues.app.bex.co,clusters.postgresql.cnpg.io,cronjobs.batch -o json |
    jq -r '.items[] | select(.kind != "CronJob" or (.metadata.name | startswith("kvbak-")))
      | "  \(.kind)/\(.metadata.name)"')" || {
    echo "error: could not list the datastores in $APPS_NAMESPACE of $context, so nothing was deleted" >&2
    exit 1
  }
  [ -z "$left" ] || {
    echo "error: these back up with the shared keys in $APPS_NAMESPACE of $context:" >&2
    printf '%s\n' "$left" >&2
    exit 1
  }
  for store in "${!TENANT_KIND[@]}"; do
    name="${STORE_SECRET_NAME[$store]}"
    # Only what decides leaves jq: no key reaches a variable.
    answers+="$(kubectl get secrets -A --field-selector "metadata.name=$name" -o json | jq -r --arg apps "$APPS_NAMESPACE" '
      def id: .data.AWS_ACCESS_KEY_ID // "" | @base64d;
      def own: .metadata.annotations["app.bex.co/backup-credential-workspace"] == .metadata.namespace and id != "";
      (first(.items[] | select(.metadata.namespace == $apps)) // null) as $shared
      | (.items[] | select(.metadata.namespace != $apps)
          | select(((.metadata.namespace | startswith("tea-")) and (own | not)) or ($shared != null and id == ($shared | id)))
          | "held \(.metadata.namespace)/\(.metadata.name)"),
        ($shared | select(. != null) | "shared \(.metadata | "\(.name) \(.uid) \(.resourceVersion)")")')"$'\n' || {
      echo "error: could not read the copies of $name on $context, so nothing was deleted" >&2
      exit 1
    }
  done
  held="$(sed -n 's/^held /  /p' <<<"$answers")"
  [ -z "$held" ] || {
    echo "error: these Secrets of $context hold a shared key, or no key of their workspace's own:" >&2
    printf '%s\n' "$held" >&2
    echo "The operator gives a workspace its own within a minute or two while it has such a datastore. Delete any other once nothing uses it, such as a finished restore's namespace." >&2
    exit 1
  }
  shared="$(sed -n 's/^shared //p' <<<"$answers")"
  [ -n "$shared" ] || echo "$APPS_NAMESPACE of $context holds neither shared Secret"
  while read -r name uid version; do
    [ -n "$name" ] || continue
    if [ "${DRY_RUN:-}" = "1" ]; then
      echo "DRY_RUN: would delete $APPS_NAMESPACE/$name of $context"
      continue
    fi
    # Only as it was read.
    if jq -cn --arg uid "$uid" --arg version "$version" \
        '{apiVersion: "v1", kind: "DeleteOptions", preconditions: {uid: $uid, resourceVersion: $version}}' |
        kubectl delete --raw "/api/v1/namespaces/$APPS_NAMESPACE/secrets/$name" -f - >/dev/null; then
      echo "deleted $APPS_NAMESPACE/$name of $context"
    else
      echo "kept $APPS_NAMESPACE/$name: it changed meanwhile, or could not be deleted" >&2
      kept=1
    fi
  done <<<"$shared"
  [ "$kept" = 0 ] || { echo "error: a shared Secret is left; run retire-shared again" >&2; exit 1; }
  [ "${DRY_RUN:-}" = "1" ] ||
    echo "next: revoke the keys of bex-backup-writer-tenant-postgres and bex-backup-writer-keyvalue in Wasabi IAM (docs/ADR050-encrypted-platform-backups.md §3)"
}

case "$COMMAND" in
  provision)
    bex_prove_wasabi_root
    require_nonempty TF_STATE_ENDPOINT "$S3_ENDPOINT"
    require_nonempty TF_STATE_REGION "$S3_REGION"
    umask 077
    if [ "$#" = 1 ] && [ "$1" = tenant-policy ]; then
      jobs_arn="$(ensure_tenant_policy "$TENANT_JOBS_POLICY")"
      arn="$(ensure_tenant_policy "$TENANT_POLICY")"
      [ "${DRY_RUN:-}" = "1" ] || printf 'workspace keys hold the reviewed policies: %s %s\n' "$arn" "$jobs_arn"
      exit
    fi
    if [ "$#" = 1 ] && [ "$1" = tenant-minter ]; then
      provision_tenant_minter
      exit
    fi
    stores="$(selected_stores "$@")"
    # Asked before the first key is minted, so that no answer changes nothing.
    wanted=()
    while IFS= read -r store; do
      if tenant_store "$store" && shared_key_retired "$store"; then
        echo "skipped $store: the operator gives each workspace its own key, and nothing uses ${STORE_SECRET_NS[$store]}/${STORE_SECRET_NAME[$store]} (retire-shared deletes it)"
      else
        wanted+=("$store")
      fi
    done <<<"$stores"
    readers=false
    for store in ${wanted[@]+"${wanted[@]}"}; do
      if ! tenant_store "$store" && [ "$readers" = false ]; then
        bex_set_env "$READER_FILE" # it can be written, before a key is minted
        readers=true
      fi
      provision_store "$store" </dev/null
    done
    if [ "$readers" = true ]; then
      echo "reader credentials written to $READER_FILE (mode 0600); merge into .env and delete the file"
    fi
    ;;
  provision-reader)
    bex_prove_wasabi_root
    umask 077
    if [ "$#" -eq 0 ]; then
      for store in "${ALL_STORES[@]}"; do ! has_reader "$store" || set -- "$@" "$store"; done
    fi
    stores="$(selected_stores "$@")"
    while IFS= read -r store; do
      has_reader "$store" || { echo "error: $store has no reader: its restores use the key the cluster holds" >&2; exit 1; }
    done <<<"$stores"
    bex_set_env "$READER_FILE" # it can be written, before a key is minted
    while IFS= read -r store; do provision_reader "$store" </dev/null; done <<<"$stores"
    ;;
  verify)
    require_nonempty TF_STATE_ENDPOINT "$S3_ENDPOINT"
    require_nonempty TF_STATE_REGION "$S3_REGION"
    if [ "$#" = 1 ] && [ "$1" = tenant-policy ]; then
      bex_prove_wasabi_root
      prove_tenant_policy "$TENANT_POLICY"
      prove_tenant_policy "$TENANT_JOBS_POLICY"
      exit
    fi
    stores="$(selected_stores "$@")"
    while IFS= read -r store; do verify_store "$store" </dev/null; done <<<"$stores"
    ;;
  revoke-legacy)
    require_nonempty TF_STATE_ACCESS_KEY "$STATE_ACCESS"
    remaining=()
    for store in "${ALL_STORES[@]}"; do
      if writer_secret_uses_state_key "${STORE_SECRET_NS[$store]}" "${STORE_SECRET_NAME[$store]}"; then
        remaining+=("$store (${STORE_SECRET_NS[$store]}/${STORE_SECRET_NAME[$store]})")
      fi
    done
    # The stores' own Secrets, checked above, carry the label too.
    projected="$(kubectl get secrets -A -o json \
      -l "$PROTECTED_LABEL=true,app.kubernetes.io/managed-by!=backup-s3-credentials")"
    projected_count="$(BEX_BACKUP_STATE_ACCESS="$STATE_ACCESS" jq '
      [.items[]
       | select(.metadata.name == "bex-db-backup-s3" or .metadata.name == "bex-kv-backup-s3")
       | select((.data.AWS_ACCESS_KEY_ID // "" | @base64d) == env.BEX_BACKUP_STATE_ACCESS)]
      | length' <<<"$projected")"
    if [ "$projected_count" -gt 0 ]; then
      remaining+=("$projected_count projected datastore Secrets")
    fi
    if [ "${#remaining[@]}" -gt 0 ]; then
      echo "error: refusing to declare migration complete; these Secrets still carry the shared TF_STATE_* key:" >&2
      printf '  %s\n' "${remaining[@]}" >&2
      exit 1
    fi
    echo "all backup Secrets carry per-store writer credentials; the shared TF_STATE_* key no longer writes backups"
    echo "(it remains in out-of-band custody for Terraform state)"
    ;;
  retire-shared)
    retire_shared
    ;;
esac
