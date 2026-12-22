# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> Key Value regional multi-SAN TLS certificate is mounted read-only on kv-sni-proxy (w22/m822)"
kv_regional_sans="$(yq -N 'select(.kind == "Certificate" and .metadata.name == "bex-kv-regional-tls") | .spec.dnsNames[]' "$tmp/bex-operator-prod.yaml" | sort | paste -sd, -)"
if [ "$kv_regional_sans" != "frankfurt-keyvalue.kv.bex.co,ohio-keyvalue.kv.bex.co,oregon-keyvalue.kv.bex.co,singapore-keyvalue.kv.bex.co,virginia-keyvalue.kv.bex.co" ]; then
  echo "FAIL: bex-kv-regional-tls dnsNames = '$kv_regional_sans', want all five Render regions" >&2
  fail=1
fi
kv_regional_issuer="$(yq -N 'select(.kind == "Certificate" and .metadata.name == "bex-kv-regional-tls") | [.spec.issuerRef.kind, .spec.issuerRef.name, .spec.secretName] | join(",")' "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
if [ "$kv_regional_issuer" != "ClusterIssuer,letsencrypt-prod,bex-kv-regional-tls" ]; then
  echo "FAIL: bex-kv-regional-tls issuer/secret = '$kv_regional_issuer', want ClusterIssuer,letsencrypt-prod,bex-kv-regional-tls" >&2
  fail=1
fi
kv_regional_mount="$(yq -N 'select(.kind == "DaemonSet" and .metadata.name == "bex-kv-sni-proxy") | .spec.template.spec | [(.volumes[] | select(.name == "regional-tls") | .secret.secretName), (.volumes[] | select(.name == "regional-tls") | .secret.optional), (.containers[] | select(.name == "kv-sni-proxy") | .volumeMounts[] | select(.name == "regional-tls") | .readOnly)] | join(",")' "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
if [ "$kv_regional_mount" != "bex-kv-regional-tls,true,true" ]; then
  echo "FAIL: bex-kv-sni-proxy regional-tls mount = '$kv_regional_mount', want bex-kv-regional-tls,true,true" >&2
  fail=1
fi
