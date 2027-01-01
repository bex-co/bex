#!/usr/bin/env bash
# Provision the ADR082 D5 persistent-disk snapshot bucket, TWO bucket-scoped
# Wasabi IAM users, a disk-dedicated age keypair, and the out-of-band Secrets
# that arm the operator and bex-api (w1/m87).
#
# Usage:
#   scripts/disk-snapshot-secret.sh provision
#   scripts/disk-snapshot-secret.sh verify
#   BEX_KUBE_CONTEXT=hetzner-prod scripts/disk-snapshot-secret.sh install
#   DRY_RUN=1 scripts/disk-snapshot-secret.sh install
#   scripts/disk-snapshot-secret.sh rotate          a new age key pair, the old private key kept beside it
#   scripts/disk-snapshot-secret.sh rotate-finish   drops the old private key once no snapshot needs it
#   scripts/disk-snapshot-secret.sh rotate-s3       a new shared S3 key, the old one revoked
#   DRY_RUN=1 scripts/disk-snapshot-secret.sh retire-copies   deletes the shared Secrets' copies
#
# The last two need the operator on workspace snapshot keys
# (BEX_DISK_SNAPSHOT_KEYS=workspace), so that no disk Job holds the shared key.
# docs/runbooks/disk-snapshot-setup.md has the order to run them in.
#
# Modeled on the retired agent-snapshot secret script (ADR059, removed
# 2026-10-25), with two differences that matter:
#
#   1. TWO identities, not one. The operator reads, writes and deletes (restore,
#      backup, retention, purge-on-detach); bex-api only LISTS, so it gets a
#      separate credential that can do nothing else. What bex-api's Kubernetes
#      token can read is another matter: docs/runbooks/disk-snapshot-setup.md.
#
#   2. An age keypair DEDICATED to disks — deliberately not ADR050's platform
#      key (AGE_BACKUP_*). A disk restore has to decrypt inside the cluster, and
#      ADR050's whole point is that the platform key never goes there. The
#      public half is safe in clear; the private half stays in bex-system, where
#      the operator opens the one snapshot a restore asks for and gives the
#      restore Job that snapshot's own key.
#
# Secret material stays out of argv, stdout, Git, and generated manifests.
set -euo pipefail
cd "$(dirname "$0")/.."

COMMAND="${1:-}"
case "$COMMAND" in
  provision|verify|install|rotate|rotate-finish|rotate-s3|retire-copies) ;;
  *) echo "usage: $0 {provision|verify|install|rotate|rotate-finish|rotate-s3|retire-copies}" >&2; exit 2 ;;
esac

# BEX_ENV_FILE lets the offline guard tests (disk-snapshot-secret.test.sh)
# point this at /dev/null: after a real provision has upserted values into the
# operator's .env, sourcing it here would satisfy every refusal the tests
# assert. Operators never set it.
ENV_FILE="${BEX_ENV_FILE:-.env}"
if [ -f "$ENV_FILE" ]; then
  . scripts/ops/lib/env-file.sh && bex_load_env "$ENV_FILE" || exit 1
fi

KUBE=(kubectl)
if [ -n "${BEX_KUBE_CONTEXT:-}" ]; then
  KUBE=(kubectl --context "$BEX_KUBE_CONTEXT")
fi
namespace="${BEX_SYSTEM_NAMESPACE:-bex-system}"
# The apps namespace is the operator's projection SOURCE (w2/033): while disk
# Jobs hold the shared S3 credential, the manager copies it from here into each
# disk-bearing App's own namespace at reconcile time
# (DiskSnapshotStore.SourceNamespace, mirroring the datastore
# BackupSourceNamespace), so workspace namespaces created after this script ran
# still get it. Must match the operator's BEX_APPS_NAMESPACE.
apps_namespace="${BEX_APPS_NAMESPACE:-default}"
write_secret_name="${BEX_DISK_SNAPSHOT_SECRET_NAME:-bex-disk-snapshot}"
read_secret_name="${BEX_DISK_SNAPSHOT_READ_SECRET_NAME:-bex-disk-snapshot-read}"
age_secret_name="${BEX_DISK_SNAPSHOT_AGE_SECRET:-bex-disk-snapshot-age}"
OPERATOR_DEPLOYMENT="${BEX_OPERATOR_DEPLOYMENT:-bex-controller-manager}"

WRITE_IAM_USER="${BEX_DISK_SNAPSHOT_IAM_USER:-bex-disk-snapshot}"
READ_IAM_USER="${BEX_DISK_SNAPSHOT_READ_IAM_USER:-bex-disk-snapshot-read}"
WRITE_POLICY_NAME="${BEX_DISK_SNAPSHOT_IAM_POLICY:-BexDiskSnapshot}"
READ_POLICY_NAME="${BEX_DISK_SNAPSHOT_READ_IAM_POLICY:-BexDiskSnapshotRead}"

SNAPSHOT_BUCKET="${BEX_DISK_SNAPSHOT_BUCKET:-bex-disk-snapshots}"
SNAPSHOT_PREFIX="${BEX_DISK_SNAPSHOT_PREFIX:-disks}"
TFSTATE_BUCKET="${TF_STATE_BUCKET:-bex-tfstate}"
IAM_ENDPOINT="${WASABI_IAM_ENDPOINT:-https://iam.wasabisys.com}"
S3_ENDPOINT="${BEX_DISK_SNAPSHOT_ENDPOINT:-${TF_STATE_ENDPOINT:-${BEX_STATIC_S3_ENDPOINT:-}}}"
S3_REGION="${BEX_DISK_SNAPSHOT_REGION:-${TF_STATE_REGION:-${BEX_STATIC_S3_REGION:-}}}"
AWS_CLI_IMAGE="${AWS_CLI_IMAGE:-amazon/aws-cli:2.22.35@sha256:6977c83ae3dc99f28fcf8276b9ea5eec33833cd5be40574b34112e98113ec7a2}"
AGE_IMAGE="${AGE_IMAGE:-}"

. scripts/ops/lib/wasabi-root.sh
bex_wasabi_root

require_nonempty() {
  local name="$1" value="$2"
  [ -n "$value" ] || { echo "error: $name is missing or empty" >&2; exit 1; }
}

[[ "$AWS_CLI_IMAGE" =~ ^[^[:space:]@]+@sha256:[0-9a-f]{64}$ ]] || {
  echo "error: AWS_CLI_IMAGE must be pinned by sha256 digest" >&2
  exit 1
}

# The bucket is dedicated. Sharing it with Terraform state would put a full copy
# of every tenant filesystem next to the credentials that rebuild the platform.
[ "$SNAPSHOT_BUCKET" != "$TFSTATE_BUCKET" ] || {
  echo "error: snapshot bucket must not be $TFSTATE_BUCKET" >&2
  exit 1
}
# The committed policies name the bucket literally, so a different bucket would
# silently get no policy rather than the wrong one.
[ "$SNAPSHOT_BUCKET" = "bex-disk-snapshots" ] || {
  echo "error: committed IAM policies are pinned to bex-disk-snapshots; refusing bucket $SNAPSHOT_BUCKET" >&2
  exit 1
}

root_aws() {
  (
    export AWS_ACCESS_KEY_ID="$ROOT_ACCESS"
    export AWS_SECRET_ACCESS_KEY="$ROOT_SECRET"
    export AWS_DEFAULT_REGION=us-east-1
    docker run --rm -i \
      -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      -v "$PWD/infra/wasabi:/policies:ro" \
      "$AWS_CLI_IMAGE" "$@"
  )
}

iam() { root_aws --endpoint-url "$IAM_ENDPOINT" iam "$@"; }

root_s3() {
  (
    export AWS_ACCESS_KEY_ID="$ROOT_ACCESS"
    export AWS_SECRET_ACCESS_KEY="$ROOT_SECRET"
    export AWS_DEFAULT_REGION="$S3_REGION"
    docker run --rm -i \
      -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      "$AWS_CLI_IMAGE" --endpoint-url "$S3_ENDPOINT" "$@"
  )
}

credential_s3() {
  local access="$1" secret="$2"
  shift 2
  (
    export AWS_ACCESS_KEY_ID="$access"
    export AWS_SECRET_ACCESS_KEY="$secret"
    export AWS_DEFAULT_REGION="$S3_REGION"
    docker run --rm -i \
      -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      "$AWS_CLI_IMAGE" --endpoint-url "$S3_ENDPOINT" "$@"
  )
}

# The operator refuses a service or job that names a Secret with this label
# (LabelProtectedFromTenantMount in lego/types).
PROTECTED_LABEL=app.bex.co/protected-from-tenant-mount
# The operator names each disk Job's kind with this label (LabelComponent).
COMPONENT_LABEL=app.bex.co/component

# install_protected <namespace> <name> <kubectl create flags...> installs one
# labeled Secret. Its values pass through the pipe only.
install_protected() {
  local ns="$1" name="$2"
  shift 2
  "${KUBE[@]}" -n "$ns" create secret generic "$name" "$@" --dry-run=client -o json \
    | jq -c --arg label "$PROTECTED_LABEL" '.metadata.labels[$label] = "true"' \
    | "${KUBE[@]}" apply -f - >/dev/null
}

# operator_uses_workspace_keys reports that every running operator gives disk
# Jobs their workspace's own S3 key. A Deployment still rolling does not count.
operator_uses_workspace_keys() {
  "${KUBE[@]}" -n "$namespace" get deployment "$OPERATOR_DEPLOYMENT" -o json 2>/dev/null | jq -e '
    .status.observedGeneration == .metadata.generation and
    .status.updatedReplicas == .spec.replicas and .status.replicas == .spec.replicas and
    any(.spec.template.spec.containers[].env[]?; .name == "BEX_DISK_SNAPSHOT_KEYS" and .value == "workspace")' >/dev/null
}

# apps_namespace_has_disk reports an App in the apps namespace whose disk has
# snapshots to take or to delete. Its Jobs sign with the credential there.
apps_namespace_has_disk() {
  local apps
  apps="$("${KUBE[@]}" -n "$apps_namespace" get apps.app.bex.co -o json)" || return 2
  jq -e 'any(.items[]; .spec.disk != null or .metadata.annotations["app.bex.co/disk-snapshots"] != null)' <<<"$apps" >/dev/null
}

# shared_namespaces lists where the shared S3 credential goes: bex-system, whose
# copy arms the operator, and the apps namespace for as long as the operator
# copies it from there or an App there signs with it.
shared_namespaces() {
  local has_disk=0
  echo "$namespace"
  if operator_uses_workspace_keys; then
    apps_namespace_has_disk || has_disk=$?
    [ "$has_disk" != 1 ] || return 0
  fi
  echo "$apps_namespace"
}

# report_sandbox_copies prints how many sandbox namespaces hold either Secret,
# and changes nothing. kubectl's own table asks the API server for names only.
report_sandbox_copies() {
  local name secrets namespaces=""
  for name in "$write_secret_name" "$age_secret_name"; do
    secrets="$("${KUBE[@]}" get secrets -A --no-headers --field-selector "metadata.name=$name" 2>/dev/null)" || {
      echo "note: could not list $name across namespaces, so sandbox copies are not counted" >&2
      return 0
    }
    namespaces+="$(awk '$1 ~ /^tea-.*-sandbox$/ {print $1}' <<<"$secrets")"$'\n'
  done
  echo "sandbox namespaces holding a copy, which none needs: $(sort -u <<<"$namespaces" | grep -c . || true)"
}

ensure_bucket() {
  if root_s3 s3api head-bucket --bucket "$SNAPSHOT_BUCKET" >/dev/null 2>&1; then
    echo "kept snapshot bucket: $SNAPSHOT_BUCKET"
  else
    root_s3 s3api create-bucket \
      --bucket "$SNAPSHOT_BUCKET" \
      --create-bucket-configuration LocationConstraint="$S3_REGION" >/dev/null
    echo "created snapshot bucket: $SNAPSHOT_BUCKET"
  fi
  # Wasabi encrypts every object at rest with AES-256 and does not implement
  # Put/GetBucketEncryption. Same handling as the agent-snapshot script: prove
  # the bucket exists and accept the documented unsupported-API answer.
  #
  # Note this is at-rest encryption BY THE PROVIDER. It is not what protects a
  # tenant's filesystem — the age layer does that, before the bytes ever leave
  # the cluster.
  local enc enc_err algo
  if enc_err="$(root_s3 s3api put-bucket-encryption --bucket "$SNAPSHOT_BUCKET" --server-side-encryption-configuration \
      '{"Rules":[{"ApplyServerSideEncryptionByDefault":{"SSEAlgorithm":"AES256"},"BucketKeyEnabled":true}]}' 2>&1)"; then
    enc="$(root_s3 s3api get-bucket-encryption --bucket "$SNAPSHOT_BUCKET")"
    algo="$(jq -r '.ServerSideEncryptionConfiguration.Rules[0].ApplyServerSideEncryptionByDefault.SSEAlgorithm // empty' <<<"$enc")"
    [ "$algo" = "AES256" ] || {
      echo "error: $SNAPSHOT_BUCKET default SSE is '$algo', want AES256" >&2
      exit 1
    }
    echo "confirmed default SSE AES256 on $SNAPSHOT_BUCKET"
  elif grep -Eqi 'MethodNotAllowed|NotImplemented|InvalidRequest' <<<"$enc_err"; then
    echo "confirmed Wasabi automatic AES-256 at rest on $SNAPSHOT_BUCKET (bucket encryption API unsupported)"
  else
    printf '%s\n' "$enc_err" >&2
    echo "error: put-bucket-encryption failed for $SNAPSHOT_BUCKET" >&2
    exit 1
  fi
}

# ensure_user_and_keys <user> <policy-name> <policy-file> <access-out-var> <secret-out-var>
#
# Idempotent on the user and the policy; mints a key pair only when the user has
# none, because Wasabi returns the secret exactly once at creation.
ensure_user_and_keys() {
  local user="$1" policy_name="$2" policy_file="$3" access_var="$4" secret_var="$5"
  local keys key_json extra_inline attached groups

  if ! iam get-user --user-name "$user" >/dev/null 2>&1; then
    iam create-user --user-name "$user" >/dev/null
    echo "created IAM user: $user"
  fi
  iam put-user-policy --user-name "$user" --policy-name "$policy_name" \
    --policy-document "file:///policies/$policy_file" >/dev/null
  echo "applied least-privilege policy: $user/$policy_name"

  # A second policy, an attached managed policy, or a group membership would
  # widen this identity beyond the committed file — which is the whole point of
  # a dedicated user.
  extra_inline="$(iam list-user-policies --user-name "$user" \
    | jq -r --arg expected "$policy_name" '[.PolicyNames[] | select(. != $expected)] | length')"
  attached="$(iam list-attached-user-policies --user-name "$user" | jq '.AttachedPolicies | length')"
  groups="$(iam list-groups-for-user --user-name "$user" | jq '.Groups | length')"
  if [ "$extra_inline" != "0" ] || [ "$attached" != "0" ] || [ "$groups" != "0" ]; then
    echo "error: $user carries extra policies or group membership; refusing to widen its authority" >&2
    exit 1
  fi

  keys="$(iam list-access-keys --user-name "$user" | jq -r '.AccessKeyMetadata[].AccessKeyId')"
  if [ -z "$keys" ]; then
    key_json="$(iam create-access-key --user-name "$user")"
    printf -v "$access_var" '%s' "$(jq -r '.AccessKey.AccessKeyId' <<<"$key_json")"
    printf -v "$secret_var" '%s' "$(jq -r '.AccessKey.SecretAccessKey' <<<"$key_json")"
    # Recorded at once: Wasabi never shows it again.
    upsert_env "$access_var" "${!access_var}"
    upsert_env "$secret_var" "${!secret_var}"
    echo "minted access key for $user"
  else
    # Wasabi shows a secret once. If .env already carries a matching pair, keep
    # it; otherwise say so rather than silently installing a broken Secret.
    local existing_access="${!access_var:-}"
    [ -n "$existing_access" ] || {
      echo "error: $user already has an access key but no secret is available locally." >&2
      echo "       Delete the key in Wasabi IAM and re-run provision, or set the pair in .env." >&2
      exit 1
    }
    grep -qxF -- "$existing_access" <<<"$keys" || {
      echo "error: $access_var in .env is not a key of $user: it was replaced since. Set the current pair in .env." >&2
      exit 1
    }
    echo "kept existing access key for $user"
  fi
}

# KEYDIR is a 0700 directory for key files, deleted on exit. A key goes to
# kubectl as a file in it, never as a --from-literal argument, which every local
# user could read with ps.
KEYDIR=""
make_keydir() {
  KEYDIR="$(mktemp -d)"
  chmod 700 "$KEYDIR"
  trap 'rm -rf -- "$KEYDIR"' EXIT
}

# age_keygen is `age-keygen` if present, else the operator's own compiled age
# (the repo already depends on filippo.io/age) via `go run`: nothing is fetched
# at provisioning time.
age_keygen() {
  if command -v age-keygen >/dev/null 2>&1; then
    age-keygen "$@" 2>/dev/null
  else
    (cd lego/operator && go run filippo.io/age/cmd/age-keygen "$@") 2>/dev/null
  fi
}

# generate_age_key writes a new private key to $KEYDIR/private and sets
# BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY to its recipient.
generate_age_key() {
  # A path that does NOT yet exist: age-keygen refuses to overwrite its -o
  # target, so a mktemp file would make it fail.
  age_keygen -o "$KEYDIR/key.age" >/dev/null || true
  [ -s "$KEYDIR/key.age" ] || { echo "error: could not generate an age keypair" >&2; exit 1; }
  BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY="$(grep -o 'age1[0-9a-z]*' "$KEYDIR/key.age" | head -1)"
  require_nonempty BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY "$BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY"
  # The BARE key, not the file: age-keygen writes two comment lines above it,
  # and reading the whole file as a key fails with "malformed secret key: mixed
  # case" — the comments are the mixed case. Found by the w1/m87/t004 drill,
  # after a snapshot had already been taken.
  grep -o 'AGE-SECRET-KEY-[A-Z0-9]*' "$KEYDIR/key.age" | head -1 >"$KEYDIR/private"
  [ -s "$KEYDIR/private" ] || { echo "error: could not read the generated private key" >&2; exit 1; }
}

# read_age_secret writes the installed private keys to $KEYDIR/installed, one a
# line, newest first. It fails when there is no such Secret. One that cannot be
# read ends the script: taken for absent, its keys would be written over.
read_age_secret() {
  if ! "${KUBE[@]}" -n "$namespace" get secret "$age_secret_name" --ignore-not-found -o json >"$KEYDIR/age.json"; then
    echo "error: could not read $namespace/$age_secret_name" >&2
    exit 1
  fi
  [ -s "$KEYDIR/age.json" ] || return 1
  jq -er '.data.private // empty | @base64d' "$KEYDIR/age.json" | grep -o 'AGE-SECRET-KEY-[A-Z0-9]*' >"$KEYDIR/installed" || {
    echo "error: $namespace/$age_secret_name holds no age private key" >&2
    exit 1
  }
}

# current_recipient prints the recipient of the newest installed private key,
# which it leaves in $KEYDIR/current. read_age_secret has to come first.
current_recipient() {
  head -1 "$KEYDIR/installed" >"$KEYDIR/current"
  age_keygen -y "$KEYDIR/current" | grep -o 'age1[0-9a-z]*' | head -1
}

# ensure_age_keypair mints the disk-dedicated recipient pair when absent. The
# private half is written ONLY into bex-system's Secret; it never reaches
# stdout or .env.
ensure_age_keypair() {
  if read_age_secret; then
    # Its own recipient, whatever .env says: that may be from before a rotation.
    BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY="$(current_recipient)"
    require_nonempty "the recipient of $namespace/$age_secret_name" "$BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY"
    echo "kept existing disk age keypair: $namespace/$age_secret_name"
    return
  fi
  generate_age_key
  "${KUBE[@]}" get namespace "$namespace" >/dev/null 2>&1 || "${KUBE[@]}" create namespace "$namespace" >/dev/null
  install_protected "$namespace" "$age_secret_name" --from-file=private="$KEYDIR/private"
  echo "installed $namespace/$age_secret_name (private half never printed)"
  echo "recipient (safe to record): $BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY"
}

# require_current_recipient refuses any recipient but the newest installed
# private key's: an older key goes with the next rotate-finish, and with it
# every snapshot encrypted to it.
require_current_recipient() {
  read_age_secret || return 0
  [ "$(current_recipient)" = "$BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY" ] || {
    echo "error: BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY is not the recipient of the current key in $namespace/$age_secret_name" >&2
    exit 1
  }
}

# When the current age key took over, on its Secret while an older one is kept
# beside it. Every snapshot started a day later is the current key's: by then
# the operator has given each nightly schedule the new recipient, and a Job that
# started with the old one has ended.
ROTATED_AT=app.bex.co/disk-snapshot-age-rotated-at
ROTATION_SETTLES=86400

# age_rotated_at prints when the Secret read_age_secret read was rotated, or
# nothing when no rotation got that far.
age_rotated_at() { jq -r --arg key "$ROTATED_AT" '.metadata.annotations[$key] // ""' "$KEYDIR/age.json"; }

rotate_age_key() {
  local ns held resume=""
  read_age_secret || { echo "error: $namespace/$age_secret_name holds no key to rotate; run provision" >&2; exit 1; }
  if [ "$(wc -l <"$KEYDIR/installed")" -ne 1 ]; then
    [ -z "$(age_rotated_at)" ] || {
      echo "error: an earlier rotation is not finished; run rotate-finish first" >&2
      exit 1
    }
    resume=1
  fi
  if [ "${DRY_RUN:-}" = "1" ]; then
    if [ -n "$resume" ]; then
      echo "DRY_RUN: would finish the interrupted rotation: install the newest key's recipient and restart $OPERATOR_DEPLOYMENT"
    else
      echo "DRY_RUN: would put a new private key before the current one in $namespace/$age_secret_name, install its recipient and restart $OPERATOR_DEPLOYMENT"
    fi
    return
  fi
  if [ -n "$resume" ]; then
    echo "an earlier rotate stopped after it installed the new private key; going on from there"
    BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY="$(current_recipient)"
    require_nonempty "the current key's recipient" "$BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY"
  else
    generate_age_key
    cat "$KEYDIR/installed" >>"$KEYDIR/private"
    # Both private keys are in place before anything is encrypted to the new one.
    install_protected "$namespace" "$age_secret_name" --from-file=private="$KEYDIR/private"
  fi
  upsert_env BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY "$BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY"
  for ns in "$namespace" "$apps_namespace"; do
    held="$("${KUBE[@]}" -n "$ns" get secret "$write_secret_name" --ignore-not-found -o name)"
    [ -n "$held" ] || continue
    jq -cn --arg recipient "$BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY" '{stringData: {BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY: $recipient}}' \
      | "${KUBE[@]}" -n "$ns" patch secret "$write_secret_name" --type=merge --patch-file=/dev/stdin >/dev/null
  done
  # The operator reads the recipient when it starts.
  "${KUBE[@]}" -n "$namespace" rollout restart "deployment/$OPERATOR_DEPLOYMENT" >/dev/null
  "${KUBE[@]}" -n "$namespace" rollout status "deployment/$OPERATOR_DEPLOYMENT" --timeout=10m >/dev/null
  "${KUBE[@]}" -n "$namespace" annotate secret "$age_secret_name" --overwrite "$ROTATED_AT=$(date -u +%Y-%m-%dT%H:%M:%SZ)" >/dev/null
  echo "rotated $namespace/$age_secret_name; the old private key stays beside the new one"
  echo "recipient (safe to record): $BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY"
  echo "next: scripts/disk-snapshot-secret.sh rotate-finish, once every disk's snapshots are from after the rotation (8 days)"
}

finish_age_rotation() {
  local rotated recipient schedules stale listing old keys
  read_age_secret || { echo "error: $namespace/$age_secret_name holds no key" >&2; exit 1; }
  if [ "$(wc -l <"$KEYDIR/installed")" -eq 1 ]; then
    echo "$namespace/$age_secret_name holds one private key; nothing to finish"
    return
  fi
  rotated="$(age_rotated_at)"
  [ -n "$rotated" ] || {
    echo "error: $namespace/$age_secret_name does not say when it was rotated, so its rotation did not end; run rotate again, which goes on where it stopped" >&2
    exit 1
  }
  recipient="$(current_recipient)"
  require_nonempty "the current key's recipient" "$recipient"
  schedules="$("${KUBE[@]}" get cronjobs -A -l "$COMPONENT_LABEL=disk-backup" -o json)"
  stale="$(jq --arg recipient "$recipient" '[.items[] | select(any(.spec.jobTemplate.spec.template.spec.containers[].env[]?;
    .name == "AGE_PUBLIC_KEY" and .value != $recipient))] | length' <<<"$schedules")"
  [ "$stale" = 0 ] || { echo "error: $stale disk(s) still encrypt their snapshots to an older key" >&2; exit 1; }
  listing="$(credential_s3 "$BEX_DISK_SNAPSHOT_READ_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_READ_SECRET_KEY" \
    s3api list-objects-v2 --bucket "$SNAPSHOT_BUCKET" --prefix "$SNAPSHOT_PREFIX/" --output json)"
  [ -n "$listing" ] || listing='{}'
  old="$(jq -r --arg rotated "$rotated" --argjson settles "$ROTATION_SETTLES" '
    ($rotated | fromdateiso8601 + $settles) as $cutoff
    | [.Contents[]? | select(.Key | endswith(".tar.gz.age"))
        | select((.LastModified[0:19] + "Z" | fromdateiso8601) < $cutoff) | .LastModified[0:10]]
    | if length == 0 then "" else "\(length), the oldest from \(min)" end' <<<"$listing")"
  [ -z "$old" ] || {
    echo "error: snapshots that may need the old private key are left: $old" >&2
    exit 1
  }
  if [ "${DRY_RUN:-}" = "1" ]; then
    echo "DRY_RUN: would drop the old private key from $namespace/$age_secret_name"
    return
  fi
  keys="$(jq -cRs --arg key "$ROTATED_AT" '{stringData: {private: .}, metadata: {annotations: {
    ($key): null, "kubectl.kubernetes.io/last-applied-configuration": null}}}' <"$KEYDIR/current")"
  "${KUBE[@]}" -n "$namespace" patch secret "$age_secret_name" --type=merge --patch-file=/dev/stdin >/dev/null <<<"$keys"
  echo "dropped the old private key; $namespace/$age_secret_name holds the current one alone"
}

require_workspace_keys() {
  operator_uses_workspace_keys || {
    echo "error: the operator does not run with BEX_DISK_SNAPSHOT_KEYS=workspace, so disk Jobs still sign with the shared key" >&2
    exit 1
  }
}

# shared_key_id prints the id of the shared S3 key.
shared_key_id() {
  "${KUBE[@]}" -n "$namespace" get secret "$write_secret_name" -o json | jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d'
}

# rotate_s3_key replaces the shared write key wherever it is installed, then
# revokes the one it replaces.
rotate_s3_key() {
  local installed current keys key_json probe holders
  installed="$(shared_key_id)"
  require_nonempty "the key in $namespace/$write_secret_name" "$installed"
  keys="$(iam list-access-keys --user-name "$WRITE_IAM_USER")"
  current="$(jq -r '[.AccessKeyMetadata[].AccessKeyId] | join(" ")' <<<"$keys")"
  [ "$current" = "$installed" ] || {
    echo "error: $WRITE_IAM_USER must hold exactly the installed key; it holds $(jq '.AccessKeyMetadata | length' <<<"$keys"). Delete any other in Wasabi IAM first" >&2
    exit 1
  }
  # Only the namespaces' names leave jq.
  holders="$("${KUBE[@]}" get secrets -A --field-selector "metadata.name=$write_secret_name" -o json | jq -r --arg id "$installed" '
    .items[] | select((.data.AWS_ACCESS_KEY_ID // "" | @base64d) == $id) | .metadata.namespace | select(startswith("tea-"))')"
  [ -z "$holders" ] || {
    echo "error: $(wc -l <<<"$holders" | tr -d ' ') workspace(s) still hold the key this would revoke; run retire-copies first" >&2
    exit 1
  }
  if [ "${DRY_RUN:-}" = "1" ]; then
    echo "DRY_RUN: would replace the S3 key in: $(shared_namespaces | paste -sd ' ' -), then revoke the old one"
    return
  fi
  key_json="$(iam create-access-key --user-name "$WRITE_IAM_USER")"
  BEX_DISK_SNAPSHOT_ACCESS_KEY="$(jq -r '.AccessKey.AccessKeyId // ""' <<<"$key_json")"
  BEX_DISK_SNAPSHOT_SECRET_KEY="$(jq -r '.AccessKey.SecretAccessKey // ""' <<<"$key_json")"
  unset key_json
  require_nonempty "the new access key" "$BEX_DISK_SNAPSHOT_ACCESS_KEY"
  require_nonempty "the new secret key" "$BEX_DISK_SNAPSHOT_SECRET_KEY"
  # A new key takes a few seconds to work.
  probe="s3://$SNAPSHOT_BUCKET/$SNAPSHOT_PREFIX/.verify-$$"
  local worked=""
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    if printf 'probe' | credential_s3 "$BEX_DISK_SNAPSHOT_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_SECRET_KEY" s3 cp - "$probe" >/dev/null 2>&1; then
      worked=1
      break
    fi
    sleep "${BEX_RETRY_SECONDS:-3}"
  done
  [ -n "$worked" ] || {
    iam delete-access-key --user-name "$WRITE_IAM_USER" --access-key-id "$BEX_DISK_SNAPSHOT_ACCESS_KEY" >/dev/null
    echo "error: the new key could not write, so it was deleted; the old one is still installed" >&2
    exit 1
  }
  upsert_env BEX_DISK_SNAPSHOT_ACCESS_KEY "$BEX_DISK_SNAPSHOT_ACCESS_KEY"
  upsert_env BEX_DISK_SNAPSHOT_SECRET_KEY "$BEX_DISK_SNAPSHOT_SECRET_KEY"
  credential_s3 "$BEX_DISK_SNAPSHOT_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_SECRET_KEY" s3 rm "$probe" >/dev/null 2>&1 || true
  install_write_secret
  iam delete-access-key --user-name "$WRITE_IAM_USER" --access-key-id "$installed" >/dev/null
  echo "replaced the shared S3 key and revoked the old one"
}

# retire_copies deletes the shared Secrets' copies outside bex-system: the age
# private key everywhere, and the S3 credential wherever it is the shared one.
# A workspace's own key, which the operator minted into the same Secret name and
# marked with its owner, stays. So does everything in a namespace where a disk
# Job is running, and the S3 credential of the apps namespace while an App with
# a disk lives there. It exits 1 while copies are left.
retire_copies() {
  local shared busy secrets deleted=0 kept=0 name ns uid version owner id
  shared="$(shared_key_id)"
  require_nonempty "the key in $namespace/$write_secret_name" "$shared"
  busy="$("${KUBE[@]}" get jobs -A -l "$COMPONENT_LABEL in (disk-backup, disk-snapshot-purge)" -o json | jq -r '
    .items[] | select(any(.status.conditions[]?; (.type == "Complete" or .type == "Failed") and .status == "True") | not)
    | .metadata.namespace' | sort -u)"
  for name in "$age_secret_name" "$write_secret_name"; do
    # Only what decides leaves jq: no secret key reaches a variable.
    secrets="$("${KUBE[@]}" get secrets -A --field-selector "metadata.name=$name" -o json | jq -r --arg own "$namespace" '
      .items[] | select(.metadata.namespace != $own)
      | [.metadata.namespace, .metadata.uid, .metadata.resourceVersion,
         (.metadata.annotations["app.bex.co/backup-credential-workspace"] // "-"),
         ((.data.AWS_ACCESS_KEY_ID // "" | @base64d) as $id | if $id == "" then "-" else $id end)] | @tsv')"
    while IFS=$'\t' read -r ns uid version owner id; do
      [ -n "$ns" ] || continue
      if [ "$ns" != "$apps_namespace" ] && [[ "$ns" != tea-* ]]; then
        echo "left  $ns/$name: not the apps namespace or a workspace's"
        continue
      fi
      if [ "$name" = "$write_secret_name" ] && [ "$id" != "$shared" ]; then
        # A key marked as the workspace's own, or none yet: the operator's.
        if [ "$owner" = "$ns" ] || [ "$id" = - ]; then continue; fi
      fi
      if grep -qxF -- "$ns" <<<"$busy"; then
        echo "kept  $ns/$name: a disk Job is running there"
        kept=$((kept + 1))
        continue
      fi
      if [ "$name" = "$write_secret_name" ] && [ "$ns" = "$apps_namespace" ]; then
        local has_disk=0
        apps_namespace_has_disk || has_disk=$?
        if [ "$has_disk" != 1 ]; then
          echo "kept  $ns/$name: an App with a disk there signs with it, or its Apps could not be read"
          kept=$((kept + 1))
          continue
        fi
      fi
      if [ "${DRY_RUN:-}" = "1" ]; then
        echo "DRY_RUN: would delete $ns/$name"
        continue
      fi
      # Only as it was read: the operator may be minting into it.
      if jq -cn --arg uid "$uid" --arg version "$version" \
          '{apiVersion: "v1", kind: "DeleteOptions", preconditions: {uid: $uid, resourceVersion: $version}}' \
          | "${KUBE[@]}" delete --raw "/api/v1/namespaces/$ns/secrets/$name" -f - >/dev/null; then
        echo "deleted $ns/$name"
        deleted=$((deleted + 1))
      else
        echo "kept  $ns/$name: it changed meanwhile, or could not be deleted"
        kept=$((kept + 1))
      fi
    done <<<"$secrets"
  done
  echo "deleted $deleted, kept $kept"
  [ "$kept" = 0 ] || { echo "error: $kept shared copies are left; run retire-copies again" >&2; exit 1; }
}

# install_write_secret installs the operator's write/delete credential, consumed
# by the disk Jobs via `envFrom`. The key names are AWS_ACCESS_KEY_ID /
# AWS_SECRET_ACCESS_KEY because the Job hands the whole Secret to the AWS SDK as
# environment — see DiskSnapshotStore.S3Secret. Naming them BEX_DISK_SNAPSHOT_*
# instead makes the Job fail at upload with "no EC2 IMDS role found", which is
# what the w1/m87/t004 drill caught.
#
# The age RECIPIENT (public) key rides in this Secret too: the manager manifest
# arms BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY through a secretKeyRef on
# bex-system/$write_secret_name (lego/operator/config/manager/manager.yaml), so
# without this entry the operator's DiskSnapshots never reports configured and
# NO backup CronJob is ever created — found by the w2/m86 prod arming, where
# this Secret existed nowhere in bex-system at all.
install_write_secret() {
  local ns namespaces
  {
    printf 'AWS_ACCESS_KEY_ID=%s\n' "${BEX_DISK_SNAPSHOT_ACCESS_KEY:-}"
    printf 'AWS_SECRET_ACCESS_KEY=%s\n' "${BEX_DISK_SNAPSHOT_SECRET_KEY:-}"
    printf 'BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY=%s\n' "${BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY:-}"
  } >"$KEYDIR/write.env"
  namespaces="$(shared_namespaces)"
  for ns in $namespaces; do
    install_protected "$ns" "$write_secret_name" --from-env-file="$KEYDIR/write.env"
  done
  echo "installed $write_secret_name (operator: write + purge + age recipient) into: $(paste -sd ' ' - <<<"$namespaces")"
}

install_secrets() {
  local ns env_file="$KEYDIR/read.env"
  "${KUBE[@]}" get namespace "$namespace" >/dev/null 2>&1 || "${KUBE[@]}" create namespace "$namespace" >/dev/null
  install_write_secret
  # install never rewrites an age Secret, so one from before the label gets it
  # here. kubectl's own table asks the API server for names only.
  for ns in $("${KUBE[@]}" get secrets -A --no-headers --field-selector "metadata.name=$age_secret_name" \
      -l "!$PROTECTED_LABEL" | awk '$1 !~ /-sandbox$/ {print $1}'); do
    "${KUBE[@]}" -n "$ns" label secret "$age_secret_name" --overwrite "$PROTECTED_LABEL=true" >/dev/null
  done

  # bex-api: LIST only. No age key, no write authority.
  {
    printf 'BEX_DISK_SNAPSHOT_ENDPOINT=%s\n' "$S3_ENDPOINT"
    printf 'BEX_DISK_SNAPSHOT_BUCKET=%s\n' "$SNAPSHOT_BUCKET"
    printf 'BEX_DISK_SNAPSHOT_REGION=%s\n' "$S3_REGION"
    printf 'BEX_DISK_SNAPSHOT_PREFIX=%s\n' "$SNAPSHOT_PREFIX"
    printf 'BEX_DISK_SNAPSHOT_ACCESS_KEY=%s\n' "${BEX_DISK_SNAPSHOT_READ_ACCESS_KEY:-}"
    printf 'BEX_DISK_SNAPSHOT_SECRET_KEY=%s\n' "${BEX_DISK_SNAPSHOT_READ_SECRET_KEY:-}"
  } >"$env_file"
  "${KUBE[@]}" -n "$namespace" create secret generic "$read_secret_name" \
    --from-env-file="$env_file" \
    --dry-run=client -o yaml | "${KUBE[@]}" apply -f - >/dev/null
  echo "installed $namespace/$read_secret_name (bex-api: list only)"
  report_sandbox_copies
}

upsert_env() {
  local key="$1" value="$2"
  [ -f .env ] || touch .env
  chmod 600 .env
  if grep -q "^${key}=" .env; then
    # In-place without a temp file that could outlive a failure, and the value
    # in the environment, not in an argument ps shows.
    KEY="$key" VALUE="$value" python3 - <<'PY'
import os
key, value = os.environ["KEY"], os.environ["VALUE"]
lines = open(".env").read().splitlines(True)
out = [f"{key}={value}\n" if l.startswith(f"{key}=") else l for l in lines]
open(".env", "w").write("".join(out))
PY
  else
    printf '%s=%s\n' "$key" "$value" >>.env
  fi
}

case "$COMMAND" in
  provision)
    bex_prove_wasabi_root
    require_nonempty BEX_DISK_SNAPSHOT_ENDPOINT "$S3_ENDPOINT"
    require_nonempty BEX_DISK_SNAPSHOT_REGION "$S3_REGION"

    make_keydir
    ensure_bucket
    ensure_age_keypair
    ensure_user_and_keys "$WRITE_IAM_USER" "$WRITE_POLICY_NAME" disk-snapshot-s3-policy.json \
      BEX_DISK_SNAPSHOT_ACCESS_KEY BEX_DISK_SNAPSHOT_SECRET_KEY
    ensure_user_and_keys "$READ_IAM_USER" "$READ_POLICY_NAME" disk-snapshot-read-s3-policy.json \
      BEX_DISK_SNAPSHOT_READ_ACCESS_KEY BEX_DISK_SNAPSHOT_READ_SECRET_KEY

    upsert_env BEX_DISK_SNAPSHOT_ENDPOINT "$S3_ENDPOINT"
    upsert_env BEX_DISK_SNAPSHOT_BUCKET "$SNAPSHOT_BUCKET"
    upsert_env BEX_DISK_SNAPSHOT_REGION "$S3_REGION"
    upsert_env BEX_DISK_SNAPSHOT_PREFIX "$SNAPSHOT_PREFIX"
    upsert_env BEX_DISK_SNAPSHOT_ACCESS_KEY "${BEX_DISK_SNAPSHOT_ACCESS_KEY:-}"
    upsert_env BEX_DISK_SNAPSHOT_SECRET_KEY "${BEX_DISK_SNAPSHOT_SECRET_KEY:-}"
    upsert_env BEX_DISK_SNAPSHOT_READ_ACCESS_KEY "${BEX_DISK_SNAPSHOT_READ_ACCESS_KEY:-}"
    upsert_env BEX_DISK_SNAPSHOT_READ_SECRET_KEY "${BEX_DISK_SNAPSHOT_READ_SECRET_KEY:-}"
    upsert_env BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY "${BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY:-}"

    install_secrets
    echo
    echo "next: scripts/disk-snapshot-secret.sh verify"
    ;;

  install)
    require_nonempty BEX_DISK_SNAPSHOT_ACCESS_KEY "${BEX_DISK_SNAPSHOT_ACCESS_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_SECRET_KEY "${BEX_DISK_SNAPSHOT_SECRET_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_READ_ACCESS_KEY "${BEX_DISK_SNAPSHOT_READ_ACCESS_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_READ_SECRET_KEY "${BEX_DISK_SNAPSHOT_READ_SECRET_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY "${BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY:-}"
    if [ "${DRY_RUN:-}" = "1" ]; then
      echo "DRY_RUN: would install $namespace/{$write_secret_name,$read_secret_name}"
      exit 0
    fi
    make_keydir
    require_current_recipient
    install_secrets
    ;;

  rotate)
    make_keydir
    rotate_age_key
    ;;

  rotate-finish)
    require_nonempty BEX_DISK_SNAPSHOT_READ_ACCESS_KEY "${BEX_DISK_SNAPSHOT_READ_ACCESS_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_READ_SECRET_KEY "${BEX_DISK_SNAPSHOT_READ_SECRET_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_ENDPOINT "$S3_ENDPOINT"
    require_nonempty BEX_DISK_SNAPSHOT_REGION "$S3_REGION"
    make_keydir
    finish_age_rotation
    ;;

  rotate-s3)
    bex_prove_wasabi_root
    require_nonempty BEX_DISK_SNAPSHOT_ENDPOINT "$S3_ENDPOINT"
    require_nonempty BEX_DISK_SNAPSHOT_REGION "$S3_REGION"
    require_nonempty BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY "${BEX_DISK_SNAPSHOT_AGE_PUBLIC_KEY:-}"
    require_workspace_keys
    make_keydir
    require_current_recipient
    rotate_s3_key
    ;;

  retire-copies)
    require_workspace_keys
    retire_copies
    ;;

  verify)
    require_nonempty BEX_DISK_SNAPSHOT_ACCESS_KEY "${BEX_DISK_SNAPSHOT_ACCESS_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_SECRET_KEY "${BEX_DISK_SNAPSHOT_SECRET_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_READ_ACCESS_KEY "${BEX_DISK_SNAPSHOT_READ_ACCESS_KEY:-}"
    require_nonempty BEX_DISK_SNAPSHOT_READ_SECRET_KEY "${BEX_DISK_SNAPSHOT_READ_SECRET_KEY:-}"

    probe="s3://$SNAPSHOT_BUCKET/$SNAPSHOT_PREFIX/.verify-$$"
    failures=0
    pass() { echo "PASS  $1"; }
    fail() { echo "FAIL  $1" >&2; failures=$((failures + 1)); }
    # expect_denied <label> <S3's refusals> <command...> passes only on one of
    # those refusals: a call that never reached S3, or failed there for another
    # reason, proves nothing.
    denied='AccessDenied|Forbidden|AllAccessDisabled|status code:[[:space:]]*403'
    expect_denied() {
      local label="$1" refusals="$2" output
      shift 2
      if output="$("$@" 2>&1)"; then
        fail "deny   $label, but S3 allowed it"
      elif grep -Eqi "$refusals" <<<"$output"; then
        pass "deny   $label"
      else
        fail "deny   $label: not proven, the call failed without an access-denied answer"
      fi
    }

    # The operator's identity must be able to complete a full backup lifecycle.
    if printf 'probe' | credential_s3 "$BEX_DISK_SNAPSHOT_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_SECRET_KEY" \
        s3 cp - "$probe" >/dev/null 2>&1; then
      pass "write  operator can PUT under $SNAPSHOT_PREFIX/"
    else
      fail "write  operator cannot PUT under $SNAPSHOT_PREFIX/"
    fi

    # bex-api must be able to LIST, and to do nothing else.
    if credential_s3 "$BEX_DISK_SNAPSHOT_READ_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_READ_SECRET_KEY" \
        s3 ls "s3://$SNAPSHOT_BUCKET/$SNAPSHOT_PREFIX/" >/dev/null 2>&1; then
      pass "read   bex-api can LIST"
    else
      fail "read   bex-api cannot LIST"
    fi
    expect_denied "bex-api cannot READ" "$denied" \
      credential_s3 "$BEX_DISK_SNAPSHOT_READ_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_READ_SECRET_KEY" \
      s3 cp "$probe" -
    expect_denied "bex-api cannot WRITE" "$denied" \
      credential_s3 "$BEX_DISK_SNAPSHOT_READ_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_READ_SECRET_KEY" \
      s3 cp - "$probe-denied" <<<nope
    expect_denied "bex-api cannot DELETE" "$denied" \
      credential_s3 "$BEX_DISK_SNAPSHOT_READ_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_READ_SECRET_KEY" \
      s3 rm "$probe"

    # Neither identity may reach Terraform state, which is asked for where it is
    # kept: another region's endpoint answers 400 to any key. Wasabi may answer
    # NoSuchBucket for a bucket the caller cannot see.
    for who in "$BEX_DISK_SNAPSHOT_ACCESS_KEY:$BEX_DISK_SNAPSHOT_SECRET_KEY:operator" \
               "$BEX_DISK_SNAPSHOT_READ_ACCESS_KEY:$BEX_DISK_SNAPSHOT_READ_SECRET_KEY:bex-api"; do
      IFS=: read -r a s label <<<"$who"
      S3_ENDPOINT="${TF_STATE_ENDPOINT:-$S3_ENDPOINT}" S3_REGION="${TF_STATE_REGION:-$S3_REGION}" \
        expect_denied "$label cannot reach $TFSTATE_BUCKET" "$denied|NoSuchBucket" \
        credential_s3 "$a" "$s" s3 ls "s3://$TFSTATE_BUCKET/"
    done

    for object in "$probe" "$probe-denied"; do
      credential_s3 "$BEX_DISK_SNAPSHOT_ACCESS_KEY" "$BEX_DISK_SNAPSHOT_SECRET_KEY" \
        s3 rm "$object" >/dev/null 2>&1 || true
    done

    if [ "$failures" -ne 0 ]; then
      echo "error: $failures check(s) failed" >&2
      exit 1
    fi
    echo "all checks passed"
    ;;
esac
