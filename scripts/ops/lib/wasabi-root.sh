# shellcheck shell=bash
# Wasabi's root key, for the scripts that make buckets, IAM users, policies and
# keys (w22/147, docs/ADR019-infra-credentials.md, Wasabi root key).
#
#   . scripts/ops/lib/wasabi-root.sh
#   bex_wasabi_root            # after .env is loaded: sets ROOT_ACCESS, ROOT_SECRET
#   bex_require_wasabi_root    # where the command needs them: exits naming the pair
#
# The key comes from WASABI_ROOT_ACCESS_KEY and WASABI_ROOT_SECRET_KEY (.env
# only, never a GitHub secret), or, when neither is set, from an exported
# AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY. Never from TF_STATE_ACCESS_KEY:
# that is an IAM user's key for Terraform state and bex-tfstate, and Wasabi
# answered it AccessDenied for iam:ListPolicies and iam:CreatePolicy
# (w22/m1174, 2026-12-28).
bex_wasabi_root() {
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
