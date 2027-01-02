# shellcheck shell=bash
# Wasabi's root key, for the scripts that make buckets, IAM users, policies and
# keys (w22/147, docs/ADR019-infra-credentials.md, Wasabi root key).
#
#   . scripts/ops/lib/wasabi-root.sh
#   bex_wasabi_root            # after .env is loaded: sets ROOT_ACCESS, ROOT_SECRET,
#                              # and puts a dev host's kubectl on PATH
#   bex_require_wasabi_root    # where the command needs them: exits naming the pair
#   bex_prove_wasabi_root      # where it administers IAM, before any change: also
#                              # exits when Wasabi IAM refuses the pair
#   bex_policy_form <doc.json  # a policy document in the one form to compare it in
#
# The key comes from WASABI_ROOT_ACCESS_KEY and WASABI_ROOT_SECRET_KEY (.env
# only, never a GitHub secret), or, when neither is set, from an exported
# AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY. Never from TF_STATE_ACCESS_KEY:
# that is an IAM user's key for Terraform state and bex-tfstate, and Wasabi
# answered it AccessDenied for iam:ListPolicies and iam:CreatePolicy
# (w22/m1174, 2026-12-28).
# shellcheck source=scripts/lib/toolchains-path.sh
. scripts/lib/toolchains-path.sh

bex_wasabi_root() {
  toolchains_path kubectl
  if [ -n "${WASABI_ROOT_ACCESS_KEY:-}" ] || [ -n "${WASABI_ROOT_SECRET_KEY:-}" ]; then
    ROOT_ACCESS="${WASABI_ROOT_ACCESS_KEY:-}"
    ROOT_SECRET="${WASABI_ROOT_SECRET_KEY:-}"
  else
    ROOT_ACCESS="${AWS_ACCESS_KEY_ID:-}"
    ROOT_SECRET="${AWS_SECRET_ACCESS_KEY:-}"
  fi
}

bex_require_wasabi_root() {
  [ -n "${ROOT_ACCESS:-}" ] && [ -n "${ROOT_SECRET:-}" ] && return 0
  echo "error: Wasabi's root key (WASABI_ROOT_ACCESS_KEY and WASABI_ROOT_SECRET_KEY) is missing or empty: set both in .env, or export AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY. TF_STATE_ACCESS_KEY is an IAM user's key, not the root key (docs/ADR019-infra-credentials.md)" >&2
  exit 1
}

# Wasabi stores a list of one item in a policy as the item itself, and IAM reads
# the two alike, and the strings of a list (actions, resources, a condition's
# values) in any order. So a policy it returns is compared with a reviewed file
# only once both are in this form: keys and lists of strings sorted, and a list
# of one item its item.
bex_policy_form() {
  jq -S 'walk(if type != "array" then . elif length == 1 then .[0]
    elif all(.[]; type == "string") then sort else . end)'
}

# A pair that is not the root key also gets a 403 for a bucket it may not see,
# which the scripts that start with a bucket read as "no such bucket" and try
# to create it. One read-only IAM call tells first. ListPolicies, since the
# minters' keys may list users. Uses the caller's AWS_CLI_IMAGE and IAM_ENDPOINT.
bex_prove_wasabi_root() {
  local answer pair="AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY"
  bex_require_wasabi_root
  [ -z "${WASABI_ROOT_ACCESS_KEY:-}" ] || pair="WASABI_ROOT_ACCESS_KEY and WASABI_ROOT_SECRET_KEY"
  if answer="$(
    export AWS_ACCESS_KEY_ID="$ROOT_ACCESS" AWS_SECRET_ACCESS_KEY="$ROOT_SECRET" AWS_DEFAULT_REGION=us-east-1
    docker run --rm -e AWS_ACCESS_KEY_ID -e AWS_SECRET_ACCESS_KEY -e AWS_DEFAULT_REGION \
      "$AWS_CLI_IMAGE" --endpoint-url "$IAM_ENDPOINT" iam list-policies --scope Local --max-items 1 \
      2>&1 >/dev/null </dev/null
  )"; then
    return 0
  fi
  printf '%s\n' "$answer" >&2
  if grep -Eq '\((AccessDenied|AccessDeniedException|Forbidden|403|InvalidClientTokenId|InvalidAccessKeyId|SignatureDoesNotMatch)\)' <<<"$answer"; then
    echo "error: Wasabi IAM refused the pair in $pair: it is not the account's root key. Nothing was changed." >&2
    echo "       Set the root key as WASABI_ROOT_ACCESS_KEY and WASABI_ROOT_SECRET_KEY in .env, or unset those two and export it as AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY." >&2
  else
    echo "error: could not ask Wasabi IAM at $IAM_ENDPOINT whether the pair in $pair is the root key. Nothing was changed." >&2
  fi
  exit 1
}
