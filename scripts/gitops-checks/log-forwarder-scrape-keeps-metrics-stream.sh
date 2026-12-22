# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The metrics stream exporter runs in the forwarder's pod. No alert reads its
# counters, so scripts/obs-scrape-keep-check.sh cannot see them dropped.
echo "==> the log forwarder's scrape keeps the metrics stream exporter's counters (w27/001, ADR129 D11)"
forwarder_keep="$(scrape_keep_regex bex-log-forwarder || true)"
for metric in bex_log_forwarder_destinations bex_metrics_exporter_points_sent_total bex_metrics_exporter_sends_total bex_metrics_exporter_failures_total; do
  [[ "$metric" =~ ^(${forwarder_keep})$ ]] || {
    echo "FAIL: the bex-log-forwarder scrape job drops $metric: its keep-list is '$forwarder_keep'" >&2
    fail=1
  }
done
