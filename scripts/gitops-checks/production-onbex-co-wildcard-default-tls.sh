# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# Unknown *.onbex.co SNI must get a public wildcard instead of
# Traefik's generated self-signed certificate, without adding a catch-all route.
# cert-manager issues and renews that wildcard over DNS-01 through Cloudflare
# (docs/ADR093). These checks prove the Git-owned contract only; the scheduled
# synthetic and closeout probes prove live trust, expiry, and the intentional 404.
echo "==> production onbex.co wildcard/default TLS contract"
onbex_tls_render="$(kubectl kustomize deploy/gitops/charts/onbex-default-tls)"
tlsstore_shape="$(yq -N '
  select(.kind == "TLSStore" and .metadata.namespace == "traefik" and .metadata.name == "default") |
  [.metadata.annotations."argocd.argoproj.io/sync-wave", .spec.defaultCertificate.secretName] | join("|")
' - <<<"$onbex_tls_render" | tr -d '\n')"
if [ "$tlsstore_shape" != '0|onbex-default-wildcard-tls' ]; then
  echo "FAIL: Traefik default TLSStore contract is '$tlsstore_shape'" >&2
  fail=1
fi
if [ "$(yq -N '.kind' - <<<"$onbex_tls_render" | sort | paste -sd, -)" != 'Certificate,Issuer,TLSStore' ]; then
  echo "FAIL: onbex TLS GitOps must render exactly the DNS-01 Issuer, the wildcard Certificate and the TLSStore (never the token Secret)" >&2
  fail=1
fi
# ADR093 D1: the Certificate fills the very Secret the TLSStore serves, for
# exactly *.onbex.co, from the namespaced Issuer.
onbex_cert_shape="$(yq -N ea '
  [select(.kind == "Certificate" and .metadata.namespace == "traefik" and .metadata.name == "onbex-wildcard")] | .[0] |
  [.spec.secretName, (.spec.dnsNames | join(",")), .spec.issuerRef.kind, .spec.issuerRef.name,
   .spec.privateKey.rotationPolicy, (.spec.renewBefore // "default")] | join("|")
' - <<<"$onbex_tls_render")"
scalar onbex_cert_shape "$onbex_cert_shape" || fail=1
if [ "$onbex_cert_shape" != 'onbex-default-wildcard-tls|*.onbex.co|Issuer|onbex-dns01|Always|default' ]; then
  echo "FAIL: onbex wildcard Certificate contract is '$onbex_cert_shape'" >&2
  fail=1
fi
# ADR093 D1/D2: a namespaced Issuer (only traefik Certificates can spend the
# token), Let's Encrypt production, one Cloudflare DNS-01 solver limited to the
# onbex.co zone, reading the deploy-installed token Secret.
onbex_issuer_shape="$(yq -N ea '
  [select(.kind == "Issuer" and .metadata.namespace == "traefik" and .metadata.name == "onbex-dns01")] | .[0] |
  [.spec.acme.server, (.spec.acme.solvers | length), (.spec.acme.solvers[0].selector.dnsZones | join(",")),
   .spec.acme.solvers[0].dns01.cloudflare.apiTokenSecretRef.name,
   .spec.acme.solvers[0].dns01.cloudflare.apiTokenSecretRef.key,
   (.spec.acme.solvers[0].dns01.cloudflare.apiKeySecretRef // "none")] | join("|")
' - <<<"$onbex_tls_render")"
scalar onbex_issuer_shape "$onbex_issuer_shape" || fail=1
if [ "$onbex_issuer_shape" != 'https://acme-v02.api.letsencrypt.org/directory|1|onbex.co|cloudflare-dns-token|api-token|none' ]; then
  echo "FAIL: onbex DNS-01 Issuer contract is '$onbex_issuer_shape'" >&2
  fail=1
fi
if grep -qiF -- '--providers.kubernetescrd.defaulttlsresourcesnamespace=' \
  deploy/gitops/base/values/traefik.values.yaml; then
  echo "FAIL: defaultTLSResourcesNamespace moves TLSStore lookup out of the trusted traefik namespace; it needs its own review (w8/m145)" >&2
  fail=1
fi
prod_tls_app="$(yq -N '
  select(.kind == "Application" and .metadata.name == "onbex-default-tls") |
  [.metadata.annotations."argocd.argoproj.io/sync-wave", .spec.project,
   .spec.destination.namespace, .spec.source.path] | join("|")
' deploy/gitops/overlays/prod/onbex-default-tls.yaml | tr -d '\n')"
if [ "$prod_tls_app" != '3|bex-platform|traefik|deploy/gitops/charts/onbex-default-tls' ]; then
  echo "FAIL: production onbex-default-tls Application wiring is '$prod_tls_app'" >&2
  fail=1
fi
if ! grep -qF -- '- onbex-default-tls.yaml' deploy/gitops/overlays/prod/kustomization.yaml; then
  echo "FAIL: production overlay no longer includes onbex-default-tls.yaml" >&2
  fail=1
fi
if ! grep -qF -- 'kubectl apply -k deploy/gitops/charts/onbex-default-tls' .github/workflows/deploy.yml \
  || ! grep -qF -- 'bash scripts/ops/onbex-default-tls-verify.sh notfound.onbex.co' .github/workflows/deploy.yml; then
  echo "FAIL: deploy must bootstrap and publicly verify the Git-owned fallback TLSStore" >&2
  fail=1
fi
if grep -qF 'onbex-default-tls' deploy/gitops/base/kustomization.yaml deploy/gitops/overlays/local/kustomization.yaml; then
  echo "FAIL: local overlay must not require production onbex certificate material" >&2
  fail=1
fi
require_onbex_literal() {
  local contract_file="$1" required="$2"
  grep -qF -- "$required" "$contract_file" || {
    echo "FAIL: onbex TLS inventory lost '$required' in $contract_file" >&2
    fail=1
  }
}
require_onbex_literal .env.example 'BEX_CLOUDFLARE_DNS_TOKEN='
# gh-secrets.sh pushes from scripts/production-secrets.txt (w3/m173): the
# DNS-01 token is required and lands in production-deploy alone.
if [ "$(sed -e 's/#.*//' scripts/production-secrets.txt | awk '$1 == "BEX_CLOUDFLARE_DNS_TOKEN" { print $2 }')" != production-deploy ]; then
  echo "FAIL: onbex TLS inventory: BEX_CLOUDFLARE_DNS_TOKEN must be assigned to production-deploy alone in scripts/production-secrets.txt" >&2
  fail=1
fi
require_onbex_literal scripts/gh-secrets.sh " BEX_CLOUDFLARE_DNS_TOKEN "
# ADR093 D4: no certificate material travels through the deploy any more.
if grep -rqF 'BEX_ONBEX_TLS_' .env.example scripts/production-secrets.txt scripts/gh-secrets.sh .github/workflows; then
  echo "FAIL: the hand-issued BEX_ONBEX_TLS_* certificate material returned (docs/ADR093 D4)" >&2
  fail=1
fi
deploy_tls_shape="$(yq -N '
  .jobs."deploy".steps[] |
  select(.name == "install onbex.co DNS-01 token") |
  [.env.BEX_CLOUDFLARE_DNS_TOKEN, .run] | join("|")
' .github/workflows/deploy.yml | tr -d '\n')"
if [ "$deploy_tls_shape" != '${{ secrets.BEX_CLOUDFLARE_DNS_TOKEN }}|bash scripts/ops/onbex-dns01-token-secret.sh' ]; then
  echo "FAIL: deploy workflow onbex DNS-01 token installation step drifted" >&2
  fail=1
fi
deploy_tls_preflight_shape="$(yq -N '
  .jobs."deploy".steps[] |
  select(.name == "validate onbex.co DNS-01 token") |
  [.env.BEX_CLOUDFLARE_DNS_TOKEN, .run] | join("|")
' .github/workflows/deploy.yml | tr -d '\n')"
if [ "$deploy_tls_preflight_shape" != '${{ secrets.BEX_CLOUDFLARE_DNS_TOKEN }}|bash scripts/ops/onbex-dns01-token-secret.sh --validate-only' ]; then
  echo "FAIL: deploy workflow onbex DNS-01 token preflight step drifted" >&2
  fail=1
fi
liveness_probe="$(yq -N '
  .jobs."public-edge-liveness".steps[] |
  select(.id == "tls_probe") | .run
' .github/workflows/ssh-edge-liveness.yml)"
if ! grep -qF 'bash scripts/edge-probe.sh tls "$ONBEX_PROBE_HOST" tls-probe.txt' <<<"$liveness_probe" \
  || ! grep -qF 'tls) cmd=(bash "$here/ops/onbex-default-tls-verify.sh") ;;' scripts/edge-probe.sh; then
  echo "FAIL: production edge liveness lost the onbex fallback TLS probe" >&2
  fail=1
fi
if [ "$(yq -N 'select(.kind == "ClusterIssuer") | .spec.acme.solvers[0].http01.ingress.ingressClassName' \
  deploy/gitops/charts/cert-manager-issuers/clusterissuers.yaml | grep -c '^traefik$')" != 2 ]; then
  echo "FAIL: existing staging/prod HTTP-01 ClusterIssuers drifted while adding fallback TLS" >&2
  fail=1
fi
# ADR093 D3: bex may call Cloudflare only to renew, never to serve. Two Issuers
# spend the token, onbex-dns01 and datastore-dns01 (w4/m357, whose shape
# datastore-wildcards-stay-in-traefik.sh holds); nothing else may reference it.
stray_token_refs="$(git grep -lF 'cloudflare-dns-token' -- deploy lego scripts .github \
  | grep -vxF -e deploy/gitops/charts/onbex-default-tls/issuer.yaml \
    -e deploy/gitops/charts/datastore-wildcard-tls/issuer.yaml \
    -e scripts/gitops-checks/datastore-wildcards-stay-in-traefik.sh \
    -e scripts/ops/onbex-dns01-token-secret.sh -e scripts/ops/dns01-token-secret.test.sh \
    -e scripts/gitops-checks/production-onbex-co-wildcard-default-tls.sh -e .github/workflows/ssh-edge-liveness.yml || true)"
if [ -n "$stray_token_refs" ]; then
  echo "FAIL: traefik/cloudflare-dns-token is referenced outside the DNS-01 renewal path (docs/ADR093 D3): $stray_token_refs" >&2
  fail=1
fi
