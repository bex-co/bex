# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The edge's one target selects the bex-platform servers alone and changes
# without a moment with no target (w37/m1150): scripts/edge-target-validate.sh,
# whose self-test mutates main.tf and infra.yml.
echo "==> Terraform is the sole owner of all production edge listeners"
bash scripts/edge-target-validate.sh || fail=1
