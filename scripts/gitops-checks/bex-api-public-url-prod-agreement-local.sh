# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w6/m720: the operator injects RENDER_API_URL=<BEX_API_PUBLIC_URL>/v1 in
# production so Render's webhook templates call bex-api instead of
# api.render.com. Production's operator value must be non-empty and agree with
# bex-api's own BEX_API_PUBLIC_URL; the local/default render leaves it unset so
# dev-N stacks that do not configure it add no variable.
echo "==> BEX_API_PUBLIC_URL prod agreement + local/default unset (w6/m720)"
prod_operator_api_url="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[]? | select(.name == "BEX_API_PUBLIC_URL") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
prod_api_public_url="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-api") |
  [.spec.template.spec.containers[].env[]? | select(.name == "BEX_API_PUBLIC_URL") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
if [ -z "$prod_operator_api_url" ] || [ "$prod_operator_api_url" != "$prod_api_public_url" ]; then
  echo "FAIL: prod operator BEX_API_PUBLIC_URL is '$prod_operator_api_url' (want non-empty and equal to bex-api's '$prod_api_public_url')" >&2
  fail=1
fi
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[]? | select(.name == "BEX_API_PUBLIC_URL")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_API_PUBLIC_URL (local/dev-N stacks add no RENDER_API_URL unless configured)" >&2
  fail=1
fi
