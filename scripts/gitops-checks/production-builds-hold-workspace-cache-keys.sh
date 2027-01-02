# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Production's builds hold their own workspace's build-cache key, never the
# bucket-wide one (docs/ADR060 D3, the credential boundary).
# tenant-backup-transport-is-production-only.sh keeps the setting out of
# default/local, which has no minter.
build_cache_env="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_BUILD_CACHE" or .name == "BEX_BUILD_CACHE_KEYS") |
    .name + "=" + .value] | sort | join("|")' \
  - <<<"$prod_operator_render" | tr -d '\n')"
if [ "$build_cache_env" != 'BEX_BUILD_CACHE=s3|BEX_BUILD_CACHE_KEYS=workspace' ]; then
  echo "FAIL: prod's build cache is '$build_cache_env' (want BEX_BUILD_CACHE=s3 and BEX_BUILD_CACHE_KEYS=workspace: a build holds its own workspace's key)" >&2
  fail=1
fi
