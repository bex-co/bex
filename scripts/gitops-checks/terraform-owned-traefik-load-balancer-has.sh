# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Stable-edge ownership guard (w1/m41): the API-level protection keeps hcloud
# CCM's Service finalizer from deleting the adopted object, while prevent_destroy
# independently blocks Terraform from planning its destruction. Keep both.
echo "==> Terraform-owned Traefik load balancer has both deletion guards"
terraform_lb_block="$(awk '
  /^resource "hcloud_load_balancer" "traefik" \{/ { found=1 }
  found { print }
  found && /^  }$/ { exit }
' infra/terraform/main.tf)"
if [ -z "$terraform_lb_block" ]; then
  echo "FAIL: infra/terraform/main.tf has no hcloud_load_balancer.traefik resource" >&2
  fail=1
fi
if ! grep -Eq '^[[:space:]]*name[[:space:]]*=[[:space:]]*"bex-traefik"[[:space:]]*$' <<<"$terraform_lb_block"; then
  echo "FAIL: Terraform Traefik load balancer must keep the stable bex-traefik name" >&2
  fail=1
fi
if ! grep -Eq '^[[:space:]]*delete_protection[[:space:]]*=[[:space:]]*true[[:space:]]*$' <<<"$terraform_lb_block"; then
  echo "FAIL: Terraform Traefik load balancer must enable Hetzner delete_protection" >&2
  fail=1
fi
if ! grep -Eq '^[[:space:]]*prevent_destroy[[:space:]]*=[[:space:]]*true[[:space:]]*$' <<<"$terraform_lb_block"; then
  echo "FAIL: Terraform Traefik load balancer must keep lifecycle.prevent_destroy" >&2
  fail=1
fi
