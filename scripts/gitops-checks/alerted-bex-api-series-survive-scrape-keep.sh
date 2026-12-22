# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> alerted bex-api series survive the scrape keep-list"
keep_regex="$(scrape_keep_regex bex-api || true)"
if [[ -z "$keep_regex" ]]; then
  echo "FAIL: could not read the bex-api scrape keep-list regex from deploy/gitops/base/prometheus.yaml" >&2
  fail=1
fi
for family in sandbox agent_session agent_platform_model api billing webhooks push; do
  if [[ "$keep_regex" != *"$family"* ]]; then
    echo "FAIL: bex_${family}_* is alerted but absent from the bex-api scrape keep-list ($keep_regex) — the rule would evaluate a series that is never scraped" >&2
    fail=1
  fi
done
