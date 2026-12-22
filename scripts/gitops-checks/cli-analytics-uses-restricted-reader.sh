# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> CLI analytics uses its restricted reader with encrypted, CA-unpinned TLS and bounded pooling"
if ! yq -e '."grafana.ini".plugins.preinstall_disabled == true' \
  deploy/gitops/base/values/grafana.values.yaml >/dev/null; then
  echo "FAIL: Grafana must keep its image-bundled plugins on the read-only root filesystem" >&2
  fail=1
fi
if ! yq -e '
  (.datasources."datasources.yaml".datasources[] |
    select(.uid == "cli-analytics")) as $ds |
  (($ds.user == "bex_cli_analytics") and
   ($ds.jsonData.sslmode == "require") and
   ($ds.jsonData.sslRootCertFile == null) and
   ($ds.jsonData.maxOpenConns == 4) and ($ds.jsonData.maxIdleConns == 2) and
   ($ds.secureJsonData.password == "$BEX_CLI_ANALYTICS_PASSWORD"))
' deploy/gitops/base/values/grafana.values.yaml >/dev/null; then
  echo "FAIL: CLI analytics datasource lost its restricted-reader contract" >&2
  fail=1
fi

# w5/m95: an alert rule that evaluates a series Prometheus never scrapes is worse
# than no rule -- it reports health it cannot observe (the w5/m86 death-layer
# lesson). Every bex_* family an alert reads must therefore survive the bex-api
# scrape job's keep-list. Checked by name because the keep-list is one regex:
# editing it to drop a family is a one-character change with no other signal.
scrape_keep_regex() { # scrape job
  JOB="$1" yq -N '
    .spec.source.helm.values | from_yaml |
    .serverFiles."prometheus.yml".scrape_configs[] |
    select(.job_name == strenv(JOB)) |
    .metric_relabel_configs[] | select(.action == "keep") | .regex' deploy/gitops/base/prometheus.yaml
}
