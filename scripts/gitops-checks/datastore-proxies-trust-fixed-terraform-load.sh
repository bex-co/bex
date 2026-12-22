# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> datastore proxies trust only the fixed Terraform load balancer address"
for proxy in pg-sni-proxy kv-sni-proxy; do
  trusted_proxy_cidrs="$(yq -N "select(.kind == \"DaemonSet\" and .metadata.name == \"bex-$proxy\") | .spec.template.spec.containers[] | select(.name == \"$proxy\") | .env[] | select(.name == \"BEX_PROXY_PROTOCOL_TRUSTED_CIDRS\") | .value" "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
  if [ "$trusted_proxy_cidrs" != 10.10.0.7/32 ]; then
    echo "FAIL: $proxy trusts '$trusted_proxy_cidrs' for PROXY protocol, want only 10.10.0.7/32" >&2
    fail=1
  fi
done
