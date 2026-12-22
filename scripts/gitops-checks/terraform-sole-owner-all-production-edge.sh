# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> Terraform is the sole owner of all production edge listeners"
terraform_target_block="$(awk '
  /^resource "hcloud_load_balancer_target" "traefik_workers" \{/ { found=1 }
  found { print }
  found && /^}$/ { exit }
' infra/terraform/main.tf)"
for required in \
  'type             = "label_selector"' \
  'label_selector   = "caph-cluster-bex=owned,machine_type=worker"' \
  'use_private_ip   = true'; do
  grep -qF "$required" <<<"$terraform_target_block" || {
    echo "FAIL: Terraform Traefik worker target lost: $required" >&2
    fail=1
  }
done
