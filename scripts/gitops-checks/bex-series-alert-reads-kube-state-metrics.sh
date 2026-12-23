# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# w6/122: every bex_* series an alert reads must survive its scrape job's
# metric_relabel keep-list, or the alert evaluates an absent series. So must
# every metric anything reads from kube-state-metrics, whose allowlist is its
# keep-list (w27/m1135), and from Traefik and cAdvisor (w27/009).
echo "==> every bex_* series an alert reads, and every kube-state-metrics, Traefik and cAdvisor metric anything reads, is kept (w6/122)"
bash scripts/obs-scrape-keep-check.sh || fail=1
