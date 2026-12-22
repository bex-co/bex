# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Metrics retention (w7/m427): production Prometheus keeps the longest plan
# window, 30 days, under a size cap the fill alert stays ahead of.
echo "==> production Prometheus keeps Render's longest metrics window (w7/m427)"
METRICS_RETENTION_APPS="$tmp/prod-apps.yaml" bash scripts/metrics-retention-guard.sh || fail=1
