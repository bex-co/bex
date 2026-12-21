#!/usr/bin/env bash
# Provision and verify the BEX_BUILD_CACHE=s3 layer-cache store (w9/m492,
# docs/ADR060 D3 S3 amendment, docs/ADR019).
#
#   bex-build-cache bucket, 30-day expiry  (infra/wasabi/build-cache-lifecycle.json)
#   bex-build-cache IAM user               (infra/wasabi/build-cache-s3-policy.json)
#   -> bex-build/bex-build-cache-s3 Secret (read by build Jobs' cache phases only)
#
# and the minter that replaces that shared key with one key per workspace
# (docs/ADR060 D3, the credential boundary):
#
#   bex-build-cache-workspace managed policy  (infra/wasabi/build-cache-workspace-policy.json)
#     each workspace's bc-<workspace> user reaches only bc-<workspace>/ in the bucket
#   bex-build-cache-minter IAM user           (infra/wasabi/build-cache-minter-policy.json)
#     may only create, key, attach that one policy to, and delete bc-tea-* users
#   -> bex-system/bex-build-cache-minter Secret (read by the operator's minter only)
#
# Usage (KUBECONFIG selects the cluster the Secret is installed into):
#   scripts/build-cache-s3-credentials.sh provision
#   scripts/build-cache-s3-credentials.sh verify
#   scripts/build-cache-s3-credentials.sh provision minter [--dry-run]
#   scripts/build-cache-s3-credentials.sh verify minter
#
# `provision` is idempotent: it creates the bucket and IAM user when missing,
# replaces the lifecycle rule and the inline policy from infra/wasabi, and
# installs the Secret only when it does not already hold an active key.
# `verify` proves the credential reads, writes, lists and deletes inside the
# cache bucket and is refused everywhere else on the account, and that the
# expiry rule is in force.
#
# `provision minter` creates the managed workspace policy (or refuses one that
# differs from the reviewed file), the minter user and its inline policy, mints
# the minter a fresh key, proves it with `verify minter`'s probes and only then
# installs it, deleting the key it replaces. `verify minter` proves, with the
# installed key: the minter lists users, holds no S3 access and cannot create a
# user outside bc-tea-*; a user it mints writes, lists, syncs, reads and purges
# its own prefix exactly as a build does, and is refused another workspace's
# prefix, the bucket root, IAM and the expiry rule. Its probe users are named
# bc-tea-zprobe*, which the operator's minter never adopts or sweeps.
# `--dry-run` prints the policies and the Secret it would install and makes no
# request at all, so it needs no credential.
#
# The BuildKit container (tenant code) never sees these Secrets: only the
# cache-restore / cache-purge / cache-save phases of a build Job and the App
# finalizer's cache-purge Job read a cache key. Secret values stay out of argv,
# stdout, Git and generated manifests.
set -euo pipefail
cd "$(dirname "$0")/.."

COMMAND="${1:-}"
TARGET="${2:-store}"
DRY_RUN=false
case "$COMMAND:$TARGET:${3:-}" in
  provision:store:|verify:store:|verify:minter:|provision:minter:) ;;
  provision:minter:--dry-run) DRY_RUN=true ;;
  *) echo "usage: $0 {provision|verify} [minter]   |   $0 provision minter --dry-run" >&2; exit 2 ;;
esac

MINTER_USER=bex-build-cache-minter
MINTER_POLICY_NAME=BexBuildCacheMinter
MINTER_NAMESPACE=bex-system
WORKSPACE_POLICY=bex-build-cache-workspace
WORKSPACE_USER_PREFIX=bc-tea-

# render_minter_policy prints the minter's inline policy for an account and the
# workspace policy's ARN.
render_minter_policy() {
  sed -e "s|__USER_ARN__|arn:aws:iam::$1:user/${WORKSPACE_USER_PREFIX}*|g" \
    -e "s|__POLICY_ARN__|$2|g" infra/wasabi/build-cache-minter-policy.json
}

if [ "$DRY_RUN" = true ]; then
  echo "dry run: provision minter makes no Wasabi or cluster request"
  echo
  echo "managed policy $WORKSPACE_POLICY (the minter attaches it to each bc-<workspace> user):"
  jq . infra/wasabi/build-cache-workspace-policy.json
  echo
  echo "IAM user $MINTER_USER, inline policy $MINTER_POLICY_NAME (<account> is the Wasabi account the root key names):"
  render_minter_policy '<account>' "arn:aws:iam::<account>:policy/$WORKSPACE_POLICY" | jq .
  echo
  echo "Secret $MINTER_NAMESPACE/$MINTER_USER: AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY (the minter's own key, never printed), IAM_ENDPOINT, POLICY_ARN"
  echo "installed only after verify minter's probes pass with the new key; the key it replaces is then deleted"
  exit 0
fi

ENV_FILE="${BEX_ENV_FILE:-.env}"
if [ -f "$ENV_FILE" ]; then
  # shellcheck source=scripts/ops/lib/env-file.sh
  . scripts/ops/lib/env-file.sh && bex_load_env "$ENV_FILE" || exit 1
fi

AWS_CLI_IMAGE="${AWS_CLI_IMAGE:-amazon/aws-cli:2.22.35@sha256:6977c83ae3dc99f28fcf8276b9ea5eec33833cd5be40574b34112e98113ec7a2}"
[[ "$AWS_CLI_IMAGE" =~ ^[^[:space:]@]+@sha256:[0-9a-f]{64}$ ]] || {
  echo "error: AWS_CLI_IMAGE must be pinned by sha256 digest" >&2
  exit 1
}
IAM_ENDPOINT="${WASABI_IAM_ENDPOINT:-https://iam.wasabisys.com}"
S3_ENDPOINT="${BEX_BUILD_CACHE_S3_ENDPOINT:-${TF_STATE_ENDPOINT:-}}"
S3_REGION="${BEX_BUILD_CACHE_S3_REGION:-${TF_STATE_REGION:-}}"
BUCKET="${BEX_BUILD_CACHE_S3_BUCKET:-bex-build-cache}"
TFSTATE_BUCKET="${TF_STATE_BUCKET:-bex-tfstate}"
STATIC_BUCKET="${BEX_STATIC_S3_BUCKET:-bex-static}"
IAM_USER="${BEX_BUILD_CACHE_IAM_USER:-bex-build-cache}"
POLICY_NAME="BexBuildCache"
NAMESPACE="${BEX_BUILD_NAMESPACE:-bex-build}"
SECRET_NAME="${BEX_BUILD_CACHE_S3_SECRET:-bex-build-cache-s3}"
EXPIRY_DAYS=30

if [ -n "${AWS_ACCESS_KEY_ID:-}" ] || [ -n "${AWS_SECRET_ACCESS_KEY:-}" ]; then
  ROOT_ACCESS="${AWS_ACCESS_KEY_ID:-}"
  ROOT_SECRET="${AWS_SECRET_ACCESS_KEY:-}"
else
  ROOT_ACCESS="${TF_STATE_ACCESS_KEY:-}"
  ROOT_SECRET="${TF_STATE_SECRET_KEY:-}"
fi

require_nonempty() {
  local name="$1" value="$2"
  [ -n "$value" ] || { echo "error: $name is missing or empty" >&2; exit 1; }
}

# The committed policy and lifecycle name this bucket literally, and a cache
# of tenant build layers never shares a bucket with platform state or the
# public static-site origin.
[ "$BUCKET" = "bex-build-cache" ] || {
  echo "error: the committed IAM policy is pinned to bex-build-cache; refusing bucket $BUCKET" >&2
  exit 1
}
for other in "$TFSTATE_BUCKET" "$STATIC_BUCKET"; do
  [ "$BUCKET" != "$other" ] || { echo "error: the build cache bucket must not be $other" >&2; exit 1; }
done
[ "$(jq -r '.Rules[0].Expiration.Days' infra/wasabi/build-cache-lifecycle.json)" = "$EXPIRY_DAYS" ] || {
  echo "error: infra/wasabi/build-cache-lifecycle.json no longer expires objects after $EXPIRY_DAYS days" >&2
  exit 1
}
require_nonempty "root Wasabi access key (TF_STATE_ACCESS_KEY)" "$ROOT_ACCESS"
require_nonempty "root Wasabi secret key (TF_STATE_SECRET_KEY)" "$ROOT_SECRET"
require_nonempty "S3 endpoint (BEX_BUILD_CACHE_S3_ENDPOINT or TF_STATE_ENDPOINT)" "$S3_ENDPOINT"
require_nonempty "S3 region (BEX_BUILD_CACHE_S3_REGION or TF_STATE_REGION)" "$S3_REGION"
for tool in docker jq kubectl openssl; do
  command -v "$tool" >/dev/null || { echo "error: $tool is required" >&2; exit 1; }
done

with_credential() {
  local access="$1" secret="$2" region="$3"
  shift 3
  (
    export AWS_ACCESS_KEY_ID="$access"
    export AWS_SECRET_ACCESS_KEY="$secret"
    export AWS_DEFAULT_REGION="$region"
    docker run --rm -i \
      -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      -v "$PWD/infra/wasabi:/policies:ro" \
      "$AWS_CLI_IMAGE" "$@"
  )
}
iam() { with_credential "$ROOT_ACCESS" "$ROOT_SECRET" us-east-1 --endpoint-url "$IAM_ENDPOINT" iam "$@"; }
root_s3() { with_credential "$ROOT_ACCESS" "$ROOT_SECRET" "$S3_REGION" --endpoint-url "$S3_ENDPOINT" "$@"; }
cache_s3() { with_credential "$CACHE_ACCESS" "$CACHE_SECRET" "$S3_REGION" --endpoint-url "$S3_ENDPOINT" "$@"; }
cache_s3_at() {
  local endpoint="$1" region="$2"
  shift 2
  with_credential "$CACHE_ACCESS" "$CACHE_SECRET" "$region" --endpoint-url "$endpoint" "$@"
}

apply_secret() {
  local access="$1" secret="$2"
  # app.bex.co/protected-from-tenant-mount matches the operator's label-based
  # rejection (LabelProtectedFromTenantMount in lego/types), so a tenant App
  # that names this Secret in a mount field is refused.
  jq -cn \
    --arg namespace "$NAMESPACE" --arg name "$SECRET_NAME" \
    --arg access "$access" --arg secret "$secret" --arg region "$S3_REGION" \
    '{apiVersion:"v1", kind:"Secret", type:"Opaque",
      metadata:{namespace:$namespace,name:$name,
        labels:{"app.kubernetes.io/managed-by":"build-cache-s3-credentials",
          "app.bex.co/protected-from-tenant-mount":"true"}},
      stringData:{AWS_ACCESS_KEY_ID:$access,AWS_SECRET_ACCESS_KEY:$secret,AWS_DEFAULT_REGION:$region}}' \
    | kubectl apply -f - >/dev/null
}

secret_access_id() {
  kubectl -n "$NAMESPACE" get secret "$SECRET_NAME" -o json 2>/dev/null \
    | jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d'
}

provision() {
  if root_s3 s3api head-bucket --bucket "$BUCKET" >/dev/null 2>&1; then
    echo "kept build cache bucket: $BUCKET"
  else
    root_s3 s3api create-bucket --bucket "$BUCKET" \
      --create-bucket-configuration LocationConstraint="$S3_REGION" >/dev/null
    echo "created build cache bucket: $BUCKET"
  fi
  root_s3 s3api put-bucket-lifecycle-configuration --bucket "$BUCKET" \
    --lifecycle-configuration "file:///policies/build-cache-lifecycle.json" >/dev/null
  echo "applied ${EXPIRY_DAYS}-day expiry: $BUCKET"

  if ! iam get-user --user-name "$IAM_USER" >/dev/null 2>&1; then
    iam create-user --user-name "$IAM_USER" >/dev/null
    echo "created IAM user: $IAM_USER"
  fi
  iam put-user-policy --user-name "$IAM_USER" --policy-name "$POLICY_NAME" \
    --policy-document "file:///policies/build-cache-s3-policy.json" >/dev/null
  echo "applied least-privilege policy: $IAM_USER/$POLICY_NAME"
  local extra attached groups
  extra="$(iam list-user-policies --user-name "$IAM_USER" | jq -r --arg p "$POLICY_NAME" '[.PolicyNames[] | select(. != $p)] | length')"
  attached="$(iam list-attached-user-policies --user-name "$IAM_USER" | jq '.AttachedPolicies | length')"
  groups="$(iam list-groups-for-user --user-name "$IAM_USER" | jq '.Groups | length')"
  if [ "$extra" != "0" ] || [ "$attached" != "0" ] || [ "$groups" != "0" ]; then
    echo "error: $IAM_USER carries extra policies or group membership; refusing to widen its authority" >&2
    exit 1
  fi

  local access_id key_count key_json secret_key
  access_id="$(secret_access_id || true)"
  if [ -n "$access_id" ] && iam list-access-keys --user-name "$IAM_USER" \
      | jq -e --arg id "$access_id" '.AccessKeyMetadata[] | select(.AccessKeyId == $id and .Status == "Active")' \
      >/dev/null; then
    echo "kept active credential Secret: $NAMESPACE/$SECRET_NAME"
    return
  fi
  key_count="$(iam list-access-keys --user-name "$IAM_USER" | jq '.AccessKeyMetadata | length')"
  [ "$key_count" -lt 2 ] || {
    echo "error: $IAM_USER already has two access keys and $NAMESPACE/$SECRET_NAME holds neither" >&2
    exit 1
  }
  key_json="$(iam create-access-key --user-name "$IAM_USER")"
  access_id="$(jq -r '.AccessKey.AccessKeyId' <<<"$key_json")"
  secret_key="$(jq -r '.AccessKey.SecretAccessKey' <<<"$key_json")"
  [ -n "$access_id" ] && [ -n "$secret_key" ] || {
    echo "error: Wasabi returned an incomplete access key for $IAM_USER" >&2
    exit 1
  }
  if ! apply_secret "$access_id" "$secret_key"; then
    iam delete-access-key --user-name "$IAM_USER" --access-key-id "$access_id" >/dev/null || true
    echo "error: failed to install $NAMESPACE/$SECRET_NAME; deleted the unused provider key" >&2
    exit 1
  fi
  unset key_json secret_key access_id
  echo "created and installed credential: $NAMESPACE/$SECRET_NAME ($IAM_USER)"
}

expect_allowed() {
  local label="$1"
  shift
  if "$@" >/dev/null 2>&1; then
    printf 'PASS  allow  %s\n' "$label"
  else
    printf 'FAIL  allow  %s\n' "$label" >&2
    return 1
  fi
}

# Only an explicit denial proves the boundary; a transport or configuration
# failure proves nothing, so it fails the check. Wasabi may conceal a bucket
# the caller cannot see as NoSuchBucket, which is a non-disclosing deny.
expect_denied() {
  local label="$1" output status
  shift
  set +e
  output="$("$@" 2>&1)"
  status=$?
  set -e
  if [ "$status" -eq 0 ]; then
    printf 'FAIL  deny   %s (request unexpectedly succeeded)\n' "$label" >&2
    return 1
  elif grep -Eqi 'AccessDenied|Forbidden|AllAccessDisabled|NoSuchBucket|status code:[[:space:]]*403' <<<"$output"; then
    printf 'PASS  deny   %s\n' "$label"
  else
    printf 'FAIL  deny   %s (request failed without an access-denied response)\n' "$label" >&2
    return 1
  fi
}

PROBE_URI=""
cleanup_probe() {
  [ -z "$PROBE_URI" ] || cache_s3 s3 rm "$PROBE_URI" --recursive >/dev/null 2>&1 || true
}

verify() {
  local json unrelated unrelated_region unrelated_endpoint expiry
  json="$(kubectl -n "$NAMESPACE" get secret "$SECRET_NAME" -o json)"
  CACHE_ACCESS="$(jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d' <<<"$json")"
  CACHE_SECRET="$(jq -r '.data.AWS_SECRET_ACCESS_KEY // "" | @base64d' <<<"$json")"
  unset json
  [ -n "$CACHE_ACCESS" ] && [ -n "$CACHE_SECRET" ] || {
    echo "error: $NAMESPACE/$SECRET_NAME lacks the AWS credential keys" >&2
    exit 1
  }

  expiry="$(root_s3 s3api get-bucket-lifecycle-configuration --bucket "$BUCKET" \
    | jq -r '[.Rules[] | select(.Status == "Enabled" and (.Filter.Prefix // .Prefix // "") == "") | .Expiration.Days] | min // empty')"
  if [ "$expiry" = "$EXPIRY_DAYS" ]; then
    printf 'PASS  expiry %s-day rule on %s\n' "$EXPIRY_DAYS" "$BUCKET"
  else
    printf 'FAIL  expiry %s carries no %s-day rule (got %s)\n' "$BUCKET" "$EXPIRY_DAYS" "${expiry:-none}" >&2
    exit 1
  fi

  unrelated="$(root_s3 s3api list-buckets \
    | jq -r --arg cache "$BUCKET" --arg state "$TFSTATE_BUCKET" --arg static "$STATIC_BUCKET" \
      '[.Buckets[].Name | select(. != $cache and . != $state and . != $static)] | first // empty')"
  require_nonempty "an unrelated bucket for the isolation proof" "$unrelated"
  unrelated_region="$(with_credential "$ROOT_ACCESS" "$ROOT_SECRET" us-east-1 --endpoint-url https://s3.wasabisys.com \
    s3api get-bucket-location --bucket "$unrelated" | jq -r '.LocationConstraint // "us-east-1"')"
  if [ "$unrelated_region" = "us-east-1" ]; then
    unrelated_endpoint="https://s3.wasabisys.com"
  else
    unrelated_endpoint="https://s3.$unrelated_region.wasabisys.com"
  fi

  PROBE_URI="s3://$BUCKET/.bex-security-probe/$(date -u +%Y%m%dT%H%M%SZ)-$$/"
  trap cleanup_probe EXIT
  printf 'build cache S3 credential matrix (%s)\n' "$BUCKET"
  printf 'w9/m492 probe\n' | expect_allowed "cache put object" cache_s3 s3 cp - "${PROBE_URI}blobs/sha256/probe"
  expect_allowed "cache read object" cache_s3 s3 cp "${PROBE_URI}blobs/sha256/probe" -
  expect_allowed "cache list prefix" cache_s3 s3 ls "$PROBE_URI" --recursive
  expect_allowed "cache delete prefix" cache_s3 s3 rm "$PROBE_URI" --recursive
  expect_denied "cache list account buckets" cache_s3 s3api list-buckets
  expect_denied "cache list tfstate bucket" \
    cache_s3 s3api list-objects-v2 --bucket "$TFSTATE_BUCKET" --max-keys 1
  printf 'denied\n' | expect_denied "cache write tfstate bucket" \
    cache_s3 s3 cp - "s3://$TFSTATE_BUCKET/.bex-build-cache-probe-$$"
  expect_denied "cache list static bucket" \
    cache_s3 s3api list-objects-v2 --bucket "$STATIC_BUCKET" --max-keys 1
  printf 'denied\n' | expect_denied "cache write static bucket" \
    cache_s3 s3 cp - "s3://$STATIC_BUCKET/.bex-build-cache-probe-$$"
  expect_denied "cache list unrelated bucket" \
    cache_s3_at "$unrelated_endpoint" "$unrelated_region" s3api list-objects-v2 --bucket "$unrelated" --max-keys 1
  expect_denied "cache change the expiry rule" \
    cache_s3 s3api delete-bucket-lifecycle --bucket "$BUCKET"
  PROBE_URI=""
  trap - EXIT
  unset CACHE_ACCESS CACHE_SECRET
}

# A key IAM has just created can take a few seconds to be honoured.
expect_allowed_eventually() {
  local label="$1"
  shift
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    if "$@" >/dev/null 2>&1; then
      printf 'PASS  allow  %s\n' "$label"
      return 0
    fi
    sleep 3
  done
  printf 'FAIL  allow  %s\n' "$label" >&2
  return 1
}

minter_iam() { with_credential "$MINTER_ACCESS" "$MINTER_SECRET" us-east-1 --endpoint-url "$IAM_ENDPOINT" iam "$@"; }
minter_s3() { with_credential "$MINTER_ACCESS" "$MINTER_SECRET" "$S3_REGION" --endpoint-url "$S3_ENDPOINT" "$@"; }
probe_iam() { with_credential "$PROBE_ACCESS" "$PROBE_SECRET" us-east-1 --endpoint-url "$IAM_ENDPOINT" iam "$@"; }
probe_s3() { with_credential "$PROBE_ACCESS" "$PROBE_SECRET" "$S3_REGION" --endpoint-url "$S3_ENDPOINT" "$@"; }
# The cache layout's index, as cache-save writes it.
put_index() { printf '{}\n' | "$1" s3 cp - "$2" --only-show-errors; }

# ensure_workspace_policy prints the managed workspace policy's ARN, creating
# it from the reviewed file when missing and refusing one that differs: every
# workspace user carries it, so it changes only deliberately.
ensure_workspace_policy() {
  local policy arn version installed
  policy="$(iam list-policies --scope Local |
    jq -c --arg name "$WORKSPACE_POLICY" '.Policies[] | select(.PolicyName == $name)')"
  if [ -z "$policy" ]; then
    iam create-policy --policy-name "$WORKSPACE_POLICY" \
      --policy-document file:///policies/build-cache-workspace-policy.json | jq -er '.Policy.Arn'
    return
  fi
  arn="$(jq -er '.Arn' <<<"$policy")"
  version="$(jq -er '.DefaultVersionId' <<<"$policy")"
  installed="$(iam get-policy-version --policy-arn "$arn" --version-id "$version" |
    python3 -c '
import json
import sys
from urllib.parse import unquote

document = json.load(sys.stdin)["PolicyVersion"]["Document"]
if isinstance(document, str):
    document = json.loads(unquote(document))
print(json.dumps(document, sort_keys=True, separators=(",", ":")))
')"
  if [ "$installed" != "$(jq -cS . infra/wasabi/build-cache-workspace-policy.json)" ]; then
    echo "error: the managed $WORKSPACE_POLICY policy differs from infra/wasabi/build-cache-workspace-policy.json" >&2
    return 1
  fi
  printf '%s\n' "$arn"
}

minter_secret_json() {
  kubectl -n "$MINTER_NAMESPACE" get secret "$MINTER_USER" --ignore-not-found -o json
}

# install_minter_secret creates or patches the minter Secret from stdin-fed
# values, so neither half of the key reaches argv or a last-applied annotation.
install_minter_secret() {
  local arn="$1" doc existing
  existing="$(kubectl -n "$MINTER_NAMESPACE" get secret "$MINTER_USER" --ignore-not-found -o name)"
  doc="$(printf '%s\n%s\n' "$MINTER_ACCESS" "$MINTER_SECRET" | jq -cRn \
    --arg ns "$MINTER_NAMESPACE" --arg name "$MINTER_USER" \
    --arg iamEndpoint "$IAM_ENDPOINT" --arg policyArn "$arn" \
    '[inputs] as [$access, $secret] |
    {apiVersion:"v1",kind:"Secret",type:"Opaque",
      metadata:{namespace:$ns,name:$name,labels:{"app.kubernetes.io/managed-by":"build-cache-s3-credentials"}},
      stringData:{AWS_ACCESS_KEY_ID:$access,AWS_SECRET_ACCESS_KEY:$secret,IAM_ENDPOINT:$iamEndpoint,POLICY_ARN:$policyArn}}')"
  if [ -n "$existing" ]; then
    printf '%s' "$doc" | jq -c '{stringData, metadata: {labels: .metadata.labels,
      annotations: {"kubectl.kubernetes.io/last-applied-configuration": null}}}' |
      kubectl -n "$MINTER_NAMESPACE" patch secret "$MINTER_USER" --type=merge --patch-file=/dev/stdin >/dev/null
  else
    printf '%s' "$doc" | kubectl create -f - >/dev/null
  fi
}

# probe_minter proves the minter key in MINTER_ACCESS/MINTER_SECRET does what
# the operator asks of it and nothing more, then removes everything it made.
# Its users are bc-tea-zprobe*, outside the operator's ^bc-tea-[0-9a-v]{20}$,
# so a running operator neither adopts nor sweeps them mid-probe.
probe_minter() (
  local arn="$1" mine other stray uid key_json key own theirs
  mine="${WORKSPACE_USER_PREFIX}zprobe$(openssl rand -hex 6)"
  other="${WORKSPACE_USER_PREFIX}zprobe$(openssl rand -hex 6)"
  stray="tea-zprobe$(openssl rand -hex 6)"
  uid="$(openssl rand -hex 8)"
  own="s3://$BUCKET/$mine/$uid/layer-cache/"
  theirs="s3://$BUCKET/$other/$uid/layer-cache/"
  # shellcheck disable=SC2329 # the EXIT trap below runs it
  cleanup() {
    root_s3 s3 rm "s3://$BUCKET/$mine/" --recursive >/dev/null 2>&1 || true
    root_s3 s3 rm "s3://$BUCKET/$other/" --recursive >/dev/null 2>&1 || true
    local user id
    for user in "$mine" "$stray"; do
      iam get-user --user-name "$user" >/dev/null 2>&1 || continue
      for id in $(iam list-access-keys --user-name "$user" | jq -r '.AccessKeyMetadata[].AccessKeyId'); do
        iam delete-access-key --user-name "$user" --access-key-id "$id" >/dev/null 2>&1 || true
      done
      iam detach-user-policy --user-name "$user" --policy-arn "$arn" >/dev/null 2>&1 || true
      iam delete-user --user-name "$user" >/dev/null 2>&1 || true
    done
  }
  trap cleanup EXIT

  printf 'build cache minter matrix (%s)\n' "$MINTER_USER"
  expect_allowed_eventually "minter lists users" minter_iam list-users --max-items 1 || return 1
  expect_denied "minter S3 access" minter_s3 s3api head-bucket --bucket "$BUCKET" || return 1
  expect_denied "minter creates a user outside ${WORKSPACE_USER_PREFIX}*" \
    minter_iam create-user --user-name "$stray" || return 1
  expect_allowed "minter creates a workspace user" minter_iam create-user --user-name "$mine" || return 1
  expect_allowed "minter attaches $WORKSPACE_POLICY" \
    minter_iam attach-user-policy --user-name "$mine" --policy-arn "$arn" || return 1
  key_json="$(minter_iam create-access-key --user-name "$mine")" || {
    printf 'FAIL  allow  minter keys a workspace user\n' >&2
    return 1
  }
  printf 'PASS  allow  minter keys a workspace user\n'
  PROBE_ACCESS="$(jq -r '.AccessKey.AccessKeyId // ""' <<<"$key_json")"
  PROBE_SECRET="$(jq -r '.AccessKey.SecretAccessKey // ""' <<<"$key_json")"
  unset key_json
  [ -n "$PROBE_ACCESS" ] && [ -n "$PROBE_SECRET" ] || {
    echo "error: Wasabi returned an incomplete access key for $mine" >&2
    return 1
  }

  # Another workspace's cache, written with the root key, for the denials.
  put_index root_s3 "${theirs}index.json" >/dev/null || {
    echo "error: could not write the other workspace's probe object with the root key" >&2
    return 1
  }
  # The workspace key does exactly what a build's cache phases and the App
  # finalizer's purge Job do, with the same aws-cli calls.
  expect_allowed_eventually "workspace key writes its own cache (cache-save)" put_index probe_s3 "${own}index.json" || return 1
  expect_allowed "workspace key lists its own cache (cache-check)" probe_s3 s3 ls "${own}index.json" || return 1
  expect_allowed "workspace key syncs its own cache (cache-restore)" \
    probe_s3 s3 sync "$own" /tmp/bex-probe --no-progress || return 1
  expect_allowed "workspace key reads its own object" probe_s3 s3 cp "${own}index.json" - || return 1
  expect_denied "workspace key reads another workspace's cache" probe_s3 s3 cp "${theirs}index.json" - || return 1
  expect_denied "workspace key lists another workspace's cache" \
    probe_s3 s3api list-objects-v2 --bucket "$BUCKET" --prefix "$other/" --max-keys 1 || return 1
  expect_denied "workspace key overwrites another workspace's cache" put_index probe_s3 "${theirs}index.json" || return 1
  expect_denied "workspace key deletes another workspace's cache" \
    probe_s3 s3api delete-object --bucket "$BUCKET" --key "$other/$uid/layer-cache/index.json" || return 1
  expect_denied "workspace key lists the bucket root" \
    probe_s3 s3api list-objects-v2 --bucket "$BUCKET" --max-keys 1 || return 1
  expect_denied "workspace key lists account buckets" probe_s3 s3api list-buckets || return 1
  expect_denied "workspace key changes the expiry rule" \
    probe_s3 s3api delete-bucket-lifecycle --bucket "$BUCKET" || return 1
  expect_denied "workspace key administers IAM" probe_iam list-users --max-items 1 || return 1
  expect_allowed "workspace key purges its own cache (App deletion)" \
    probe_s3 s3 rm "s3://$BUCKET/$mine/$uid/" --recursive || return 1
  unset PROBE_ACCESS PROBE_SECRET

  # The minter retires a workspace user the way the operator's sweep does.
  for key in $(minter_iam list-access-keys --user-name "$mine" | jq -r '.AccessKeyMetadata[].AccessKeyId'); do
    minter_iam delete-access-key --user-name "$mine" --access-key-id "$key" >/dev/null || return 1
  done
  expect_allowed "minter detaches $WORKSPACE_POLICY" \
    minter_iam detach-user-policy --user-name "$mine" --policy-arn "$arn" || return 1
  expect_allowed "minter deletes a workspace user" minter_iam delete-user --user-name "$mine" || return 1
)

provision_minter() {
  local arn account doc prior key_count key_json
  arn="$(ensure_workspace_policy)"
  if [[ ! "$arn" =~ ^arn:aws:iam::([0-9]{12}):policy/bex-build-cache-workspace$ ]]; then
    echo "error: unexpected Wasabi build-cache workspace policy ARN" >&2
    exit 1
  fi
  account="${BASH_REMATCH[1]}"
  echo "workspace policy: $arn"
  doc="$(render_minter_policy "$account" "$arn" | jq -c .)"

  if ! iam get-user --user-name "$MINTER_USER" >/dev/null 2>&1; then
    iam create-user --user-name "$MINTER_USER" >/dev/null
    echo "created IAM user: $MINTER_USER"
  fi
  if ! iam list-user-policies --user-name "$MINTER_USER" |
       jq -e --arg p "$MINTER_POLICY_NAME" 'all(.PolicyNames[]; . == $p)' >/dev/null ||
     ! iam list-attached-user-policies --user-name "$MINTER_USER" | jq -e '.AttachedPolicies | length == 0' >/dev/null ||
     ! iam list-groups-for-user --user-name "$MINTER_USER" | jq -e '.Groups | length == 0' >/dev/null; then
    echo "error: $MINTER_USER carries other policies or group membership; refusing to widen its authority" >&2
    exit 1
  fi
  iam put-user-policy --user-name "$MINTER_USER" --policy-name "$MINTER_POLICY_NAME" --policy-document "$doc" >/dev/null
  echo "applied minter policy: $MINTER_USER/$MINTER_POLICY_NAME (${WORKSPACE_USER_PREFIX}* users, $WORKSPACE_POLICY only)"

  prior="$(minter_secret_json | jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d')"
  key_count="$(iam list-access-keys --user-name "$MINTER_USER" | jq '.AccessKeyMetadata | length')"
  [ "$key_count" -lt 2 ] || {
    echo "error: $MINTER_USER already has two access keys; delete the one $MINTER_NAMESPACE/$MINTER_USER does not hold" >&2
    exit 1
  }
  key_json="$(iam create-access-key --user-name "$MINTER_USER")"
  MINTER_ACCESS="$(jq -r '.AccessKey.AccessKeyId // ""' <<<"$key_json")"
  MINTER_SECRET="$(jq -r '.AccessKey.SecretAccessKey // ""' <<<"$key_json")"
  unset key_json
  [ -n "$MINTER_ACCESS" ] && [ -n "$MINTER_SECRET" ] || {
    echo "error: Wasabi returned an incomplete access key for $MINTER_USER" >&2
    exit 1
  }
  if ! probe_minter "$arn"; then
    iam delete-access-key --user-name "$MINTER_USER" --access-key-id "$MINTER_ACCESS" >/dev/null || true
    echo "error: the new minter key failed its probes; deleted it and left $MINTER_NAMESPACE/$MINTER_USER as it was" >&2
    exit 1
  fi
  if ! install_minter_secret "$arn"; then
    iam delete-access-key --user-name "$MINTER_USER" --access-key-id "$MINTER_ACCESS" >/dev/null || true
    echo "error: failed to install $MINTER_NAMESPACE/$MINTER_USER; deleted the unused key" >&2
    exit 1
  fi
  if [ -n "$prior" ] && [ "$prior" != "$MINTER_ACCESS" ]; then
    iam delete-access-key --user-name "$MINTER_USER" --access-key-id "$prior" >/dev/null 2>&1 || true
  fi
  unset MINTER_ACCESS MINTER_SECRET
  echo "installed and verified the build-cache minter: $MINTER_NAMESPACE/$MINTER_USER"
}

verify_minter() {
  local json arn endpoint
  json="$(minter_secret_json)"
  [ -n "$json" ] || { echo "error: $MINTER_NAMESPACE/$MINTER_USER does not exist" >&2; exit 1; }
  MINTER_ACCESS="$(jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d' <<<"$json")"
  MINTER_SECRET="$(jq -r '.data.AWS_SECRET_ACCESS_KEY // "" | @base64d' <<<"$json")"
  arn="$(jq -r '.data.POLICY_ARN // "" | @base64d' <<<"$json")"
  endpoint="$(jq -r '.data.IAM_ENDPOINT // "" | @base64d' <<<"$json")"
  unset json
  [ -n "$MINTER_ACCESS" ] && [ -n "$MINTER_SECRET" ] && [ "$endpoint" = "$IAM_ENDPOINT" ] &&
    [[ "$arn" =~ ^arn:aws:iam::[0-9]{12}:policy/bex-build-cache-workspace$ ]] || {
    echo "error: $MINTER_NAMESPACE/$MINTER_USER is incomplete or names an unexpected IAM endpoint or policy" >&2
    exit 1
  }
  probe_minter "$arn" || exit 1
  unset MINTER_ACCESS MINTER_SECRET
}

case "$COMMAND:$TARGET" in
  provision:store) provision ;;
  verify:store) verify ;;
  provision:minter) provision_minter ;;
  verify:minter) verify_minter ;;
esac
