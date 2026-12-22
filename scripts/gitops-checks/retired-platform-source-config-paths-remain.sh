# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> retired platform source/config paths remain absent"
bash scripts/platform-deprecations-validate.sh || fail=1
