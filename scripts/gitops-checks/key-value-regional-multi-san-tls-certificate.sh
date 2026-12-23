#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/key-value-regional-multi-san-tls-certificate.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh
render="$(gitops_render bex-operator-prod)"

echo "==> Key Value regional multi-SAN TLS certificate is mounted read-only on kv-sni-proxy (w22/m822)"
kv_regional_sans="$(yq -N 'select(.kind == "Certificate" and .metadata.name == "bex-kv-regional-tls") | .spec.dnsNames[]' "$render" | sort | paste -sd, -)"
if [ "$kv_regional_sans" != "frankfurt-keyvalue.kv.bex.co,ohio-keyvalue.kv.bex.co,oregon-keyvalue.kv.bex.co,singapore-keyvalue.kv.bex.co,virginia-keyvalue.kv.bex.co" ]; then
  echo "FAIL: bex-kv-regional-tls dnsNames = '$kv_regional_sans', want all five Render regions" >&2
  fail=1
fi
kv_regional_issuer="$(yq -N 'select(.kind == "Certificate" and .metadata.name == "bex-kv-regional-tls") | [.spec.issuerRef.kind, .spec.issuerRef.name, .spec.secretName] | join(",")' "$render" | tr -d '\n')"
if [ "$kv_regional_issuer" != "ClusterIssuer,letsencrypt-prod,bex-kv-regional-tls" ]; then
  echo "FAIL: bex-kv-regional-tls issuer/secret = '$kv_regional_issuer', want ClusterIssuer,letsencrypt-prod,bex-kv-regional-tls" >&2
  fail=1
fi
kv_regional_mount="$(yq -N 'select(.kind == "DaemonSet" and .metadata.name == "bex-kv-sni-proxy") | .spec.template.spec | [(.volumes[] | select(.name == "regional-tls") | .secret.secretName), (.volumes[] | select(.name == "regional-tls") | .secret.optional), (.containers[] | select(.name == "kv-sni-proxy") | .volumeMounts[] | select(.name == "regional-tls") | .readOnly)] | join(",")' "$render" | tr -d '\n')"
if [ "$kv_regional_mount" != "bex-kv-regional-tls,true,true" ]; then
  echo "FAIL: bex-kv-sni-proxy regional-tls mount = '$kv_regional_mount', want bex-kv-regional-tls,true,true" >&2
  fail=1
fi
