# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w3-routine/252: production's BEX_SSH_HOST comes from Git, so a rebuild cannot
# lose it again. The 2026-12-18 rebuild dropped the hand-made bex-ssh ConfigMap
# and every paid service lost sshAddress and its Shell tab for days.
echo "==> bex-ssh host declared in config/prod and read by bex-api (w3-routine/252)"
prod_ssh_host="$(yq -N 'select(.kind == "ConfigMap" and .metadata.name == "bex-ssh" and .metadata.namespace == "bex-system") | .data.host' - <<<"$prod_operator_render" | tr -d '\n')"
prod_api_ssh_ref="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-api") |
  .spec.template.spec.containers[].env[]? | select(.name == "BEX_SSH_HOST") |
  .valueFrom.configMapKeyRef.name + "/" + .valueFrom.configMapKeyRef.key' - <<<"$prod_operator_render" | tr -d '\n')"
if [ "$prod_ssh_host" != "$shell_ingress_host" ]; then
  echo "FAIL: config/prod's ConfigMap bex-system/bex-ssh host is '$prod_ssh_host', want '$shell_ingress_host' (the gateway's public host); without it no paid service has sshAddress" >&2
  fail=1
fi
if [ "$prod_api_ssh_ref" != "bex-ssh/host" ]; then
  echo "FAIL: bex-api BEX_SSH_HOST reads '$prod_api_ssh_ref' in config/prod, want ConfigMap bex-ssh key host" >&2
  fail=1
fi
if yq -e 'select(.kind == "ConfigMap" and .metadata.name == "bex-ssh")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: config/default renders ConfigMap bex-ssh; local clusters have no public SSH gateway, so it stays prod-only" >&2
  fail=1
fi
