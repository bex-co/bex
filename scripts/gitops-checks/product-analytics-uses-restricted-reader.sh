# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> Product analytics uses its restricted reader with encrypted, CA-unpinned TLS and bounded pooling"
if ! yq -e '
  (.datasources."datasources.yaml".datasources[] | select(.uid == "product-analytics")) as $ds |
  (($ds.user == "bex_product_analytics") and
   ($ds.jsonData.sslmode == "require") and
   ($ds.jsonData.sslRootCertFile == null) and
   ($ds.jsonData.maxOpenConns == 4) and ($ds.jsonData.maxIdleConns == 2) and
   ($ds.secureJsonData.password == "$BEX_PRODUCT_ANALYTICS_PASSWORD"))
' deploy/gitops/base/values/grafana.values.yaml >/dev/null; then
  echo "FAIL: Product analytics datasource lost its restricted-reader contract" >&2
  fail=1
fi
