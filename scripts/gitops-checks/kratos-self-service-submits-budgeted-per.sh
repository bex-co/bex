# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> Kratos's self-service submits are budgeted per client at the edge (w7/m1091)"
bash scripts/kratos-submit-limits-validate.sh || fail=1
