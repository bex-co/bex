#!/usr/bin/env bash
# Provision, install, verify, and retire the static-site S3 credentials (w7/m54).
#
# Two Wasabi IAM users replace the legacy copy of the Terraform-state key:
#   bex-static-reader     -> bex-system/bex-static-read-s3
#   bex-static-publisher  -> bex-build/bex-static-publish-s3
#
# and a minter, with which the operator gives each workspace a publishing key of
# its own (docs/ADR029-static-sites.md, Workspace publishing keys):
#   bex-static-publish-workspace, a managed policy
#     (infra/wasabi/static-publish-workspace-policy.json): a workspace's
#     st-<workspace> user reaches only st-<workspace>/ in the bucket
#   bex-static-publish-minter (infra/wasabi/static-publish-minter-policy.json):
#     may only create, key, attach that one policy to, and delete st-tea-* users
#     -> bex-system/bex-static-publish-minter
#
# Secret values remain out of argv, stdout, Git, and generated manifests. The
# AWS CLI runs in a pinned container because Wasabi IAM is AWS-compatible and a
# local aws binary is not otherwise required.
#
# Usage (KUBECONFIG selects the cluster):
#   scripts/static-s3-credentials.sh provision
#   scripts/static-s3-credentials.sh verify
#   scripts/static-s3-credentials.sh revoke-legacy
#   scripts/static-s3-credentials.sh provision minter [--dry-run]
#   scripts/static-s3-credentials.sh verify minter
#
# `provision` is idempotent: it creates missing users/keys, replaces the inline
# policies from infra/wasabi, and applies the two unused-by-legacy Secrets.
# `verify` proves the positive and negative access matrix with a random probe.
# `revoke-legacy` refuses to proceed until verification passes and no live or
# declarative workload references the old `static-s3` Secret.
#
# `provision minter` creates the workspace policy (or refuses one that differs
# from the reviewed file), the minter and its inline policy, mints the minter a
# fresh key, proves it as `verify minter` does and only then installs it,
# deleting the key it replaces. `--dry-run` prints the policies and the Secret it
# would install; it makes no request and needs no key.
# `verify minter` proves the installed minter both ways, with two users it makes
# and deletes: what the operator and a workspace's Jobs ask for works, and
# another workspace's files, the bucket root, other buckets, IAM, and a user made
# under a path are refused. Those users are st-tea-zprobe*, which a running
# operator neither adopts nor sweeps. It needs the cluster and no Wasabi
# administrator.
#
# Every other command runs as Wasabi's root key (scripts/ops/lib/wasabi-root.sh),
# never the TF_STATE_* key. For `provision minter` a temporary administrator
# (docs/ADR019-infra-credentials.md) is enough. It makes these IAM calls with that
# key, and none to S3:
#   ListPolicies                         on *
#   CreatePolicy, GetPolicyVersion       on policy/bex-static-publish-workspace
#   GetUser, CreateUser, PutUserPolicy, ListUserPolicies,
#   ListAttachedUserPolicies, ListGroupsForUser, ListAccessKeys,
#   CreateAccessKey, DeleteAccessKey     on user/bex-static-publish-minter
set -euo pipefail
cd "$(dirname "$0")/.."

COMMAND="${1:-}"
TARGET="${2:-shared}"
DRY_RUN=false
case "$COMMAND:$TARGET:${3:-}" in
  provision:shared: | verify:shared: | revoke-legacy:shared: | provision:minter: | verify:minter:) ;;
  provision:minter:--dry-run) DRY_RUN=true ;;
  *) echo "usage: $0 {provision|verify|revoke-legacy}   |   $0 {provision|verify} minter   |   $0 provision minter --dry-run" >&2; exit 2 ;;
esac

MINTER_USER=bex-static-publish-minter
MINTER_POLICY_NAME=BexStaticPublishMinter
MINTER_NAMESPACE=bex-system
WORKSPACE_POLICY=bex-static-publish-workspace
WORKSPACE_USER_PREFIX=st-tea-

# render_minter_policy prints the minter's inline policy for an account.
render_minter_policy() {
  sed -e "s|__USER_ARN__|arn:aws:iam::$1:user/${WORKSPACE_USER_PREFIX}*|g" \
    -e "s|__PATH_USER_ARN__|arn:aws:iam::$1:user/*/*|g" \
    -e "s|__POLICY_ARN__|arn:aws:iam::$1:policy/$WORKSPACE_POLICY|g" infra/wasabi/static-publish-minter-policy.json
}

if [ "$DRY_RUN" = true ]; then
  echo "dry run: no request is made to Wasabi or to a cluster"
  echo
  echo "managed policy $WORKSPACE_POLICY (the minter attaches it to each st-<workspace> user):"
  cat infra/wasabi/static-publish-workspace-policy.json
  echo
  echo "IAM user $MINTER_USER, inline policy $MINTER_POLICY_NAME (<account> is the Wasabi account the administrator's key belongs to):"
  render_minter_policy '<account>'
  echo
  echo "Secret $MINTER_NAMESPACE/$MINTER_USER: AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY (the minter's own key, never printed), IAM_ENDPOINT, POLICY_ARN"
  echo "It is installed once the new key has passed what verify minter checks; the key it replaces is then deleted."
  exit 0
fi

. scripts/ops/lib/env-file.sh && bex_load_env "${BEX_ENV_FILE:-./.env}" || exit 1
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
STATIC_BUCKET="${BEX_STATIC_S3_BUCKET:-bex-static}"
TFSTATE_BUCKET="${TF_STATE_BUCKET:-bex-tfstate}"
READ_USER="${BEX_STATIC_READ_IAM_USER:-bex-static-reader}"
PUBLISH_USER="${BEX_STATIC_PUBLISH_IAM_USER:-bex-static-publisher}"
READ_NAMESPACE="${BEX_STATIC_READ_NAMESPACE:-bex-system}"
PUBLISH_NAMESPACE="${BEX_BUILD_NAMESPACE:-bex-build}"
READ_SECRET="${BEX_STATIC_READ_S3_SECRET:-bex-static-read-s3}"
PUBLISH_SECRET="${BEX_STATIC_PUBLISH_S3_SECRET:-bex-static-publish-s3}"
LEGACY_SECRET="${BEX_STATIC_LEGACY_S3_SECRET:-static-s3}"

require_nonempty() {
  local name="$1" value="$2"
  [ -n "$value" ] || { echo "error: $name is missing or empty" >&2; exit 1; }
}

require_nonempty S3_ENDPOINT "$S3_ENDPOINT"
require_nonempty S3_REGION "$S3_REGION"
[ "$STATIC_BUCKET" = "bex-static" ] || {
  echo "error: committed IAM policies are pinned to bex-static; refusing bucket $STATIC_BUCKET" >&2
  exit 1
}
[ "$TFSTATE_BUCKET" != "$STATIC_BUCKET" ] || {
  echo "error: static and Terraform-state buckets must be different" >&2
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

iam() {
  root_aws --endpoint-url "$IAM_ENDPOINT" iam "$@"
}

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
  credential_s3_at "$access" "$secret" "$S3_ENDPOINT" "$S3_REGION" "$@"
}

credential_s3_at() {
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

declare -a CLEANUP_PROBE_URIS=()
CLEANUP_PROBE_ACCESS=""
CLEANUP_PROBE_SECRET=""
cleanup_probe() {
  local uri
  for uri in "${CLEANUP_PROBE_URIS[@]}"; do
    credential_s3 "$CLEANUP_PROBE_ACCESS" "$CLEANUP_PROBE_SECRET" \
      s3 rm "$uri" >/dev/null 2>&1 || true
  done
}

apply_secret() {
  local namespace="$1" name="$2" access="$3" secret="$4"
  # app.bex.co/protected-from-tenant-mount matches the operator's label-based
  # rejection (LabelProtectedFromTenantMount in lego/types) byte-for-byte, so a
  # tenant App that names this Secret in a mount field is refused even where
  # the operator's name denylist cannot see it.
  printf '%s\n%s\n' "$access" "$secret" | jq -cRn \
    --arg namespace "$namespace" --arg name "$name" --arg region "$S3_REGION" \
    '[inputs] as [$access, $secret] |
    {apiVersion:"v1", kind:"Secret", type:"Opaque",
      metadata:{namespace:$namespace,name:$name,
        labels:{"app.kubernetes.io/managed-by":"static-s3-credentials",
          "app.bex.co/protected-from-tenant-mount":"true"}},
      stringData:{AWS_ACCESS_KEY_ID:$access,AWS_SECRET_ACCESS_KEY:$secret,AWS_DEFAULT_REGION:$region}}' \
    | kubectl apply -f - >/dev/null
}

secret_access_id() {
  local namespace="$1" name="$2"
  kubectl -n "$namespace" get secret "$name" -o json 2>/dev/null \
    | jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d'
}

ensure_user_and_secret() {
  local user="$1" policy_name="$2" policy_file="$3" namespace="$4" secret_name="$5"
  local access_id key_count key_json secret_key extra_inline attached groups

  if ! iam get-user --user-name "$user" >/dev/null 2>&1; then
    iam create-user --user-name "$user" >/dev/null
    echo "created IAM user: $user"
  fi
  iam put-user-policy --user-name "$user" --policy-name "$policy_name" \
    --policy-document "file:///policies/$policy_file" >/dev/null
  echo "applied least-privilege policy: $user/$policy_name"

  extra_inline="$(iam list-user-policies --user-name "$user" \
    | jq -r --arg expected "$policy_name" '[.PolicyNames[] | select(. != $expected)] | length')"
  attached="$(iam list-attached-user-policies --user-name "$user" | jq '.AttachedPolicies | length')"
  groups="$(iam list-groups-for-user --user-name "$user" | jq '.Groups | length')"
  [ "$extra_inline" -eq 0 ] && [ "$attached" -eq 0 ] && [ "$groups" -eq 0 ] || {
    echo "error: $user has an unexpected inline, attached, or group policy; refusing ambiguous authority" >&2
    exit 1
  }

  access_id="$(secret_access_id "$namespace" "$secret_name" || true)"
  if [ -n "$access_id" ] && iam list-access-keys --user-name "$user" \
      | jq -e --arg id "$access_id" '.AccessKeyMetadata[] | select(.AccessKeyId == $id and .Status == "Active")' \
      >/dev/null; then
    echo "kept active credential Secret: $namespace/$secret_name"
    return
  fi

  key_count="$(iam list-access-keys --user-name "$user" | jq '.AccessKeyMetadata | length')"
  [ "$key_count" -lt 2 ] || {
    echo "error: $user already has two access keys and $namespace/$secret_name does not contain an active one" >&2
    exit 1
  }

  key_json="$(iam create-access-key --user-name "$user")"
  access_id="$(jq -r '.AccessKey.AccessKeyId' <<<"$key_json")"
  secret_key="$(jq -r '.AccessKey.SecretAccessKey' <<<"$key_json")"
  [ -n "$access_id" ] && [ -n "$secret_key" ] || {
    echo "error: Wasabi returned an incomplete access key for $user" >&2
    exit 1
  }
  if ! apply_secret "$namespace" "$secret_name" "$access_id" "$secret_key"; then
    iam delete-access-key --user-name "$user" --access-key-id "$access_id" >/dev/null || true
    echo "error: failed to install $namespace/$secret_name; deleted the unused provider key" >&2
    exit 1
  fi
  unset key_json secret_key access_id
  echo "created and installed credential: $namespace/$secret_name ($user)"
}

load_secret() {
  local namespace="$1" name="$2" json
  json="$(kubectl -n "$namespace" get secret "$name" -o json)"
  CRED_ACCESS="$(jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d' <<<"$json")"
  CRED_SECRET="$(jq -r '.data.AWS_SECRET_ACCESS_KEY // "" | @base64d' <<<"$json")"
  CRED_REGION="$(jq -r '.data.AWS_DEFAULT_REGION // "" | @base64d' <<<"$json")"
  [ -n "$CRED_ACCESS" ] && [ -n "$CRED_SECRET" ] || {
    echo "error: $namespace/$name lacks the required AWS credential keys" >&2
    exit 1
  }
  [ -z "$CRED_REGION" ] || [ "$CRED_REGION" = "$S3_REGION" ] || {
    echo "error: $namespace/$name has a region different from configured S3_REGION" >&2
    exit 1
  }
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
  # Wasabi may conceal an existing but unauthorized bucket as NoSuchBucket.
  # The control-plane root listing above proves the selected bucket exists, so
  # this is a non-disclosing deny. Generic transport/config failures do not pass.
  elif grep -Eqi 'AccessDenied|Forbidden|AllAccessDisabled|NoSuchBucket|status code:[[:space:]]*403' <<<"$output"; then
    printf 'PASS  deny   %s\n' "$label"
  else
    printf 'FAIL  deny   %s (request failed without an access-denied response)\n' "$label" >&2
    return 1
  fi
}

verify_matrix() {
  local read_access read_secret publish_access publish_secret unrelated unrelated_region unrelated_endpoint probe_uri
  load_secret "$READ_NAMESPACE" "$READ_SECRET"
  read_access="$CRED_ACCESS"
  read_secret="$CRED_SECRET"
  load_secret "$PUBLISH_NAMESPACE" "$PUBLISH_SECRET"
  publish_access="$CRED_ACCESS"
  publish_secret="$CRED_SECRET"
  unset CRED_ACCESS CRED_SECRET CRED_REGION

  unrelated="$(root_s3 s3api list-buckets \
    | jq -r --arg static "$STATIC_BUCKET" --arg state "$TFSTATE_BUCKET" \
      '[.Buckets[].Name | select(. != $static and . != $state)] | first // empty')"
  [ -n "$unrelated" ] || {
    echo "error: no unrelated bucket is available for the isolation proof" >&2
    exit 1
  }
  unrelated_region="$(root_aws --endpoint-url https://s3.wasabisys.com s3api get-bucket-location \
    --bucket "$unrelated" | jq -r '.LocationConstraint // "us-east-1"')"
  [ -n "$unrelated_region" ] || {
    echo "error: could not discover the unrelated bucket region" >&2
    exit 1
  }
  if [ "$unrelated_region" = "us-east-1" ]; then
    unrelated_endpoint="https://s3.wasabisys.com"
  else
    unrelated_endpoint="https://s3.$unrelated_region.wasabisys.com"
  fi

  probe_uri="s3://$STATIC_BUCKET/.bex-security-probe/$(date -u +%Y%m%dT%H%M%SZ)-$$"
  # The publisher cleans both paths if any assertion aborts. This also removes
  # the reader-write object if that negative probe ever succeeds unexpectedly.
  CLEANUP_PROBE_URIS=("$probe_uri" "${probe_uri}-reader")
  CLEANUP_PROBE_ACCESS="$publish_access"
  CLEANUP_PROBE_SECRET="$publish_secret"
  trap cleanup_probe EXIT

  printf 'static S3 credential matrix (%s)\n' "$STATIC_BUCKET"
  printf 'w7/m54 probe\n' | expect_allowed "publisher put static object" \
    credential_s3 "$publish_access" "$publish_secret" s3 cp - "$probe_uri"
  expect_allowed "publisher read static object" \
    credential_s3 "$publish_access" "$publish_secret" s3 cp "$probe_uri" -
  expect_allowed "reader list static bucket" \
    credential_s3 "$read_access" "$read_secret" s3api list-objects-v2 --bucket "$STATIC_BUCKET" --max-keys 1
  expect_allowed "reader read static object" \
    credential_s3 "$read_access" "$read_secret" s3 cp "$probe_uri" -
  printf 'denied\n' | expect_denied "reader write static object" \
    credential_s3 "$read_access" "$read_secret" s3 cp - "${probe_uri}-reader"
  expect_denied "reader delete static object" \
    credential_s3 "$read_access" "$read_secret" s3 rm "$probe_uri"
  expect_denied "reader list tfstate bucket" \
    credential_s3 "$read_access" "$read_secret" s3api list-objects-v2 --bucket "$TFSTATE_BUCKET" --max-keys 1
  expect_denied "publisher list tfstate bucket" \
    credential_s3 "$publish_access" "$publish_secret" s3api list-objects-v2 --bucket "$TFSTATE_BUCKET" --max-keys 1
  expect_denied "reader list account buckets" \
    credential_s3 "$read_access" "$read_secret" s3api list-buckets
  expect_denied "publisher list account buckets" \
    credential_s3 "$publish_access" "$publish_secret" s3api list-buckets
  expect_denied "reader list unrelated bucket" \
    credential_s3_at "$read_access" "$read_secret" "$unrelated_endpoint" "$unrelated_region" \
      s3api list-objects-v2 --bucket "$unrelated" --max-keys 1
  expect_denied "publisher list unrelated bucket" \
    credential_s3_at "$publish_access" "$publish_secret" "$unrelated_endpoint" "$unrelated_region" \
      s3api list-objects-v2 --bucket "$unrelated" --max-keys 1
  expect_allowed "publisher delete static object" \
    credential_s3 "$publish_access" "$publish_secret" s3 rm "$probe_uri"

  CLEANUP_PROBE_URIS=()
  CLEANUP_PROBE_ACCESS=""
  CLEANUP_PROBE_SECRET=""
  trap - EXIT
  unset read_access read_secret publish_access publish_secret
}

# A key IAM has just created takes a few seconds to be honored.
expect_allowed_eventually() {
  local label="$1"
  shift
  for _ in 1 2 3 4 5 6 7 8 9 10; do
    if "$@" >/dev/null 2>&1; then
      printf 'PASS  allow  %s\n' "$label"
      return 0
    fi
    sleep "${BEX_RETRY_SECONDS:-3}"
  done
  printf 'FAIL  allow  %s\n' "$label" >&2
  return 1
}

# expect_refused is expect_denied for a request Wasabi may refuse for another
# reason than the policy, such as a path it does not support: any answer from the
# service but success passes, and it is printed.
expect_refused() {
  local label="$1" output
  shift
  if output="$("$@" 2>&1)"; then
    printf 'FAIL  deny   %s (request unexpectedly succeeded)\n' "$label" >&2
    return 1
  elif [[ "$output" =~ 'An error occurred ('([A-Za-z0-9]+)')' ]]; then
    printf 'PASS  deny   %s (%s)\n' "$label" "${BASH_REMATCH[1]}"
  else
    printf 'FAIL  deny   %s (no answer from Wasabi)\n' "$label" >&2
    return 1
  fi
}

# iam_as <access> <secret> <arguments ...>
iam_as() {
  local access="$1" secret="$2"
  shift 2
  credential_s3_at "$access" "$secret" "$IAM_ENDPOINT" us-east-1 iam "$@"
}
minter_iam() { iam_as "$MINTER_ACCESS" "$MINTER_SECRET" "$@"; }
put_page() { printf 'probe\n' | "$1" s3 cp - "$2" --only-show-errors; }

# ensure_workspace_policy prints the workspace policy's ARN. It creates the
# policy from the reviewed file when it is missing and refuses one that differs:
# every workspace's user carries it, so it changes only deliberately.
ensure_workspace_policy() {
  local policy arn version installed
  policy="$(iam list-policies --scope Local \
    | jq -c --arg name "$WORKSPACE_POLICY" '.Policies[] | select(.PolicyName == $name)')"
  if [ -z "$policy" ]; then
    iam create-policy --policy-name "$WORKSPACE_POLICY" \
      --policy-document file:///policies/static-publish-workspace-policy.json | jq -er '.Policy.Arn'
    return
  fi
  arn="$(jq -er '.Arn' <<<"$policy")"
  version="$(jq -er '.DefaultVersionId' <<<"$policy")"
  installed="$(iam get-policy-version --policy-arn "$arn" --version-id "$version" | python3 -c '
import json, sys
from urllib.parse import unquote

document = json.load(sys.stdin)["PolicyVersion"]["Document"]
print(json.dumps(json.loads(unquote(document)) if isinstance(document, str) else document))' | bex_policy_form)"
  if [ "$installed" != "$(bex_policy_form <infra/wasabi/static-publish-workspace-policy.json)" ]; then
    echo "error: the managed $WORKSPACE_POLICY policy differs from infra/wasabi/static-publish-workspace-policy.json" >&2
    return 1
  fi
  printf '%s\n' "$arn"
}

minter_secret_json() {
  kubectl -n "$MINTER_NAMESPACE" get secret "$MINTER_USER" --ignore-not-found -o json
}

# install_minter_secret creates or patches the minter's Secret with the new key,
# which reaches neither argv nor a last-applied annotation.
install_minter_secret() {
  local arn="$1" doc existing
  existing="$(kubectl -n "$MINTER_NAMESPACE" get secret "$MINTER_USER" --ignore-not-found -o name)"
  doc="$(printf '%s\n%s\n' "$MINTER_ACCESS" "$MINTER_SECRET" | jq -cRn \
    --arg namespace "$MINTER_NAMESPACE" --arg name "$MINTER_USER" --arg endpoint "$IAM_ENDPOINT" --arg arn "$arn" \
    '[inputs] as [$access, $secret] |
    {apiVersion:"v1", kind:"Secret", type:"Opaque",
      metadata:{namespace:$namespace,name:$name,
        labels:{"app.kubernetes.io/managed-by":"static-s3-credentials",
          "app.bex.co/protected-from-tenant-mount":"true"}},
      stringData:{AWS_ACCESS_KEY_ID:$access,AWS_SECRET_ACCESS_KEY:$secret,IAM_ENDPOINT:$endpoint,POLICY_ARN:$arn}}')"
  if [ -n "$existing" ]; then
    jq -c '{stringData, metadata: {labels: .metadata.labels}}' <<<"$doc" \
      | kubectl -n "$MINTER_NAMESPACE" patch secret "$MINTER_USER" --type=merge --patch-file=/dev/stdin >/dev/null
  else
    kubectl create -f - <<<"$doc" >/dev/null
  fi
}

# retire_workspace_user removes a user as the operator's sweep does.
retire_workspace_user() {
  local user="$1" arn="$2" key keys
  keys="$(minter_iam list-access-keys --user-name "$user" | jq -r '.AccessKeyMetadata[].AccessKeyId')" || return 1
  for key in $keys; do
    minter_iam delete-access-key --user-name "$user" --access-key-id "$key" >/dev/null || return 1
  done
  minter_iam detach-user-policy --user-name "$user" --policy-arn "$arn" >/dev/null || return 1
  minter_iam delete-user --user-name "$user" >/dev/null
}

# probe_minter proves that the key in MINTER_ACCESS and MINTER_SECRET does what
# the operator asks of it and nothing more, and that the keys it mints reach
# their own workspace's files alone. It uses no other key, and removes what it
# makes with the same ones.
probe_minter() (
  arn="$1"
  one="${WORKSPACE_USER_PREFIX}zprobe$(openssl rand -hex 6)"
  two="${WORKSPACE_USER_PREFIX}zprobe$(openssl rand -hex 6)"
  stray="tea-zprobe$(openssl rand -hex 6)"
  another=arn:aws:iam::aws:policy/AmazonS3FullAccess
  ACCESS_one="" SECRET_one="" ACCESS_two="" SECRET_two=""
  cleanup() {
    [ -z "$ACCESS_one" ] || as_one s3 rm "s3://$STATIC_BUCKET/$one/" --recursive >/dev/null 2>&1 || true
    [ -z "$ACCESS_two" ] || as_two s3 rm "s3://$STATIC_BUCKET/$two/" --recursive >/dev/null 2>&1 || true
    local user
    for user in "$one" "$two"; do
      minter_iam get-user --user-name "$user" >/dev/null 2>&1 || continue
      minter_iam detach-user-policy --user-name "$user" --policy-arn "$another" >/dev/null 2>&1 || true
      retire_workspace_user "$user" "$arn" >/dev/null 2>&1 \
        || echo "left behind: IAM user $user; delete its keys, its policy and the user" >&2
    done
  }
  trap cleanup EXIT
  as_one() { credential_s3 "$ACCESS_one" "$SECRET_one" "$@"; }
  as_two() { credential_s3 "$ACCESS_two" "$SECRET_two" "$@"; }
  # mint <user>: prints the key pair of a new workspace user, as the operator
  # makes one.
  mint() {
    minter_iam create-user --user-name "$1" >/dev/null &&
      minter_iam attach-user-policy --user-name "$1" --policy-arn "$arn" >/dev/null &&
      minter_iam create-access-key --user-name "$1" | jq -er '.AccessKey | .AccessKeyId, .SecretAccessKey'
  }

  printf 'static publishing minter matrix (%s)\n' "$MINTER_USER"
  expect_allowed_eventually "minter lists users" minter_iam list-users --max-items 1 || return 1
  expect_denied "minter reads the static bucket" \
    credential_s3 "$MINTER_ACCESS" "$MINTER_SECRET" s3api list-objects-v2 --bucket "$STATIC_BUCKET" --max-keys 1 || return 1
  expect_denied "minter creates a user outside ${WORKSPACE_USER_PREFIX}*" \
    minter_iam create-user --user-name "$stray" || { echo "left behind: IAM user $stray" >&2; return 1; }
  expect_refused "minter creates a user under a path" \
    minter_iam create-user --path "/$one/" --user-name "$stray" || { echo "left behind: IAM user $stray" >&2; return 1; }
  { read -r ACCESS_one && read -r SECRET_one; } < <(mint "$one") && { read -r ACCESS_two && read -r SECRET_two; } < <(mint "$two") || {
    printf 'FAIL  allow  minter makes a workspace user with its policy and a key\n' >&2
    return 1
  }
  printf 'PASS  allow  minter makes a workspace user with its policy and a key\n'
  expect_refused "minter attaches another policy to a workspace user" \
    minter_iam attach-user-policy --user-name "$one" --policy-arn "$another" || return 1

  # What a workspace's Jobs ask for: a publish, a rollback's copy, and below the
  # purge of a deleted site.
  expect_allowed_eventually "workspace key stores its own file" put_page as_one "s3://$STATIC_BUCKET/$one/web/rev-1/index.html" || return 1
  expect_allowed_eventually "another workspace's key stores its own file" put_page as_two "s3://$STATIC_BUCKET/$two/web/rev-1/index.html" || return 1
  expect_allowed "workspace key lists its own files" \
    as_one s3api list-objects-v2 --bucket "$STATIC_BUCKET" --prefix "$one/web/rev-1/" || return 1
  expect_allowed "workspace key reads its own file" as_one s3 cp "s3://$STATIC_BUCKET/$one/web/rev-1/index.html" - || return 1
  expect_allowed "workspace key copies its own file (rollback)" as_one s3api copy-object --bucket "$STATIC_BUCKET" \
    --copy-source "$STATIC_BUCKET/$one/web/rev-1/index.html" --key "$one/web/rev-2/index.html" || return 1
  expect_denied "workspace key reads another workspace's file" \
    as_one s3 cp "s3://$STATIC_BUCKET/$two/web/rev-1/index.html" - || return 1
  expect_denied "workspace key copies another workspace's file" as_one s3api copy-object --bucket "$STATIC_BUCKET" \
    --copy-source "$STATIC_BUCKET/$two/web/rev-1/index.html" --key "$one/web/rev-3/index.html" || return 1
  expect_denied "workspace key overwrites another workspace's file" \
    put_page as_one "s3://$STATIC_BUCKET/$two/web/rev-1/index.html" || return 1
  expect_denied "workspace key deletes another workspace's file" \
    as_one s3api delete-object --bucket "$STATIC_BUCKET" --key "$two/web/rev-1/index.html" || return 1
  expect_denied "workspace key lists another workspace's files" \
    as_one s3api list-objects-v2 --bucket "$STATIC_BUCKET" --prefix "$two/" --max-keys 1 || return 1
  expect_denied "workspace key stores a file outside every workspace" \
    put_page as_one "s3://$STATIC_BUCKET/$stray/web/rev-1/index.html" || return 1
  expect_denied "workspace key lists the bucket root" \
    as_one s3api list-objects-v2 --bucket "$STATIC_BUCKET" --max-keys 1 || return 1
  expect_denied "workspace key lists the tfstate bucket" \
    as_one s3api list-objects-v2 --bucket "$TFSTATE_BUCKET" --prefix "$one/" --max-keys 1 || return 1
  expect_denied "workspace key lists account buckets" as_one s3api list-buckets || return 1
  expect_denied "workspace key administers IAM" iam_as "$ACCESS_one" "$SECRET_one" list-users --max-items 1 || return 1
  expect_allowed "workspace key deletes its own files (purge)" as_one s3 rm "s3://$STATIC_BUCKET/$one/" --recursive || return 1
  expect_allowed "another workspace's key deletes its own files" as_two s3 rm "s3://$STATIC_BUCKET/$two/" --recursive || return 1
  expect_allowed "minter removes a workspace user" retire_workspace_user "$one" "$arn" || return 1
  expect_allowed "minter removes another workspace user" retire_workspace_user "$two" "$arn" || return 1
)

provision_minter() {
  local arn account policy prior key_count
  arn="$(ensure_workspace_policy)"
  [[ "$arn" =~ ^arn:aws:iam::([0-9]{12}):policy/bex-static-publish-workspace$ ]] || {
    echo "error: unexpected ARN for the $WORKSPACE_POLICY policy" >&2
    exit 1
  }
  account="${BASH_REMATCH[1]}"
  echo "workspace policy: $arn"
  policy="$(render_minter_policy "$account" | jq -c .)"

  if ! iam get-user --user-name "$MINTER_USER" >/dev/null 2>&1; then
    iam create-user --user-name "$MINTER_USER" >/dev/null
    echo "created IAM user: $MINTER_USER"
  fi
  if ! iam list-user-policies --user-name "$MINTER_USER" \
      | jq -e --arg name "$MINTER_POLICY_NAME" 'all(.PolicyNames[]; . == $name)' >/dev/null ||
    ! iam list-attached-user-policies --user-name "$MINTER_USER" | jq -e '.AttachedPolicies | length == 0' >/dev/null ||
    ! iam list-groups-for-user --user-name "$MINTER_USER" | jq -e '.Groups | length == 0' >/dev/null; then
    echo "error: $MINTER_USER has another policy or a group; refusing ambiguous authority" >&2
    exit 1
  fi
  iam put-user-policy --user-name "$MINTER_USER" --policy-name "$MINTER_POLICY_NAME" --policy-document "$policy" >/dev/null
  echo "applied minter policy: $MINTER_USER/$MINTER_POLICY_NAME (${WORKSPACE_USER_PREFIX}* users, $WORKSPACE_POLICY only)"

  prior="$(minter_secret_json | jq -r '.data.AWS_ACCESS_KEY_ID // "" | @base64d')"
  key_count="$(iam list-access-keys --user-name "$MINTER_USER" | jq '.AccessKeyMetadata | length')"
  [ "$key_count" -lt 2 ] || {
    echo "error: $MINTER_USER already has two access keys; delete the one $MINTER_NAMESPACE/$MINTER_USER does not hold" >&2
    exit 1
  }
  { read -r MINTER_ACCESS && read -r MINTER_SECRET; } \
    < <(iam create-access-key --user-name "$MINTER_USER" | jq -er '.AccessKey | .AccessKeyId, .SecretAccessKey') || {
    echo "error: Wasabi returned no complete access key for $MINTER_USER" >&2
    exit 1
  }
  if ! probe_minter "$arn"; then
    iam delete-access-key --user-name "$MINTER_USER" --access-key-id "$MINTER_ACCESS" >/dev/null || true
    echo "error: the new minter key failed a check; deleted it and left $MINTER_NAMESPACE/$MINTER_USER as it was" >&2
    exit 1
  fi
  if ! install_minter_secret "$arn"; then
    iam delete-access-key --user-name "$MINTER_USER" --access-key-id "$MINTER_ACCESS" >/dev/null || true
    echo "error: failed to install $MINTER_NAMESPACE/$MINTER_USER; deleted the unused key" >&2
    exit 1
  fi
  if [ -n "$prior" ] && [ "$prior" != "$MINTER_ACCESS" ]; then
    iam delete-access-key --user-name "$MINTER_USER" --access-key-id "$prior" >/dev/null 2>&1 \
      || echo "the key it replaces could not be deleted; remove it from $MINTER_USER in Wasabi" >&2
  fi
  unset MINTER_ACCESS MINTER_SECRET
  echo "installed and verified: $MINTER_NAMESPACE/$MINTER_USER"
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
    [[ "$arn" =~ ^arn:aws:iam::[0-9]{12}:policy/bex-static-publish-workspace$ ]] || {
    echo "error: $MINTER_NAMESPACE/$MINTER_USER is incomplete, or names another IAM endpoint or policy" >&2
    exit 1
  }
  probe_minter "$arn" || exit 1
  unset MINTER_ACCESS MINTER_SECRET
}

legacy_references() {
  kubectl get pods,deployments,statefulsets,daemonsets,jobs,cronjobs -A -o json \
    | jq -r --arg secret "$LEGACY_SECRET" '
      .items[]
      | select((.spec.template.spec // .spec.jobTemplate.spec.template.spec
          // (if .kind == "Pod" then .spec else {} end)) as $pod
          | (($pod.volumes // []) | any(.secret.secretName == $secret))
            or (($pod.imagePullSecrets // []) | any(.name == $secret))
            or (($pod.containers // []) + ($pod.initContainers // [])
                | any(((.envFrom // []) | any(.secretRef.name == $secret))
                    or ((.env // []) | any(.valueFrom.secretKeyRef.name == $secret)))))
      | [.kind, .metadata.namespace, .metadata.name] | @tsv'
}

case "$COMMAND:$TARGET" in
  provision:minter)
    bex_prove_wasabi_root
    provision_minter
    ;;
  verify:minter)
    verify_minter
    ;;
  provision:shared)
    bex_prove_wasabi_root
    ensure_user_and_secret "$READ_USER" BexStaticRead static-s3-read-policy.json "$READ_NAMESPACE" "$READ_SECRET"
    ensure_user_and_secret "$PUBLISH_USER" BexStaticPublish static-s3-publish-policy.json "$PUBLISH_NAMESPACE" "$PUBLISH_SECRET"
    ;;
  verify:shared)
    bex_require_wasabi_root
    verify_matrix
    ;;
  revoke-legacy:shared)
    bex_require_wasabi_root
    verify_matrix
    refs="$(legacy_references)"
    if [ -n "$refs" ]; then
      echo "error: refusing to delete $LEGACY_SECRET; workload references remain:" >&2
      printf '%s\n' "$refs" >&2
      exit 1
    fi
    legacy_namespaces="$(kubectl get secrets -A --field-selector "metadata.name=$LEGACY_SECRET" -o json \
      | jq -r '.items[].metadata.namespace' | sort -u)"
    while IFS= read -r namespace; do
      [ -n "$namespace" ] || continue
      kubectl -n "$namespace" delete secret "$LEGACY_SECRET" --ignore-not-found >/dev/null
      echo "removed legacy Secret: $namespace/$LEGACY_SECRET"
    done <<<"$legacy_namespaces"
    if kubectl get secrets -A --field-selector "metadata.name=$LEGACY_SECRET" -o json \
        | jq -e '.items | length > 0' >/dev/null; then
      echo "error: a legacy $LEGACY_SECRET Secret remains after revocation" >&2
      exit 1
    fi
    echo "legacy static-plane access is revoked; the Terraform-state key remains in out-of-band custody"
    ;;
esac
