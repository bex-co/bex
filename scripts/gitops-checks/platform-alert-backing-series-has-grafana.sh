# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# ADR088 §6 "every alert gets a panel" (w5, .pm/w5/054.md): every alert rule's
# backing series must appear in at least one committed Grafana dashboard expr,
# so the alert→panel audit is generated each run instead of hand-maintained
# and a panel-less alert fails CI, not review. Waivers (with reasons) live at
# the top of the script; it fails closed on any parse gap.
echo "==> every platform alert's backing series has a Grafana panel (ADR088 §6)"
bash scripts/obs-coverage-check.sh || fail=1
