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
# The store also holds the *.onbex.run sandbox URL wildcard (w22/059).
tlsstore_shape="$(yq -N '
  select(.kind == "TLSStore" and .metadata.namespace == "traefik" and .metadata.name == "default") |
  [.metadata.annotations."argocd.argoproj.io/sync-wave", .spec.defaultCertificate.secretName,
   ([.spec.certificates[]?.secretName] | join(","))] | join("|")
' - <<<"$onbex_tls_render" | tr -d '\n')"
if [ "$tlsstore_shape" != '0|onbex-default-wildcard-tls|onbex-run-wildcard-tls' ]; then
  echo "FAIL: Traefik default TLSStore contract is '$tlsstore_shape'" >&2
  fail=1
fi
if [ "$(yq -N '.kind' - <<<"$onbex_tls_render" | sort | paste -sd, -)" != 'Certificate,Certificate,Issuer,Issuer,TLSStore' ]; then
  echo "FAIL: onbex TLS GitOps must render exactly a DNS-01 Issuer and a wildcard Certificate for each of onbex.co and onbex.run, and the TLSStore (never a token Secret)" >&2
  fail=1
fi
# The contract fields of the chart's traefik Certificate or Issuer NAME, "|"-joined.
onbex_cert_shape() {
  NAME="$1" yq -N ea '
    [select(.kind == "Certificate" and .metadata.namespace == "traefik" and .metadata.name == strenv(NAME))] | .[0] |
    [.spec.secretName, (.spec.dnsNames | join(",")), .spec.issuerRef.kind, .spec.issuerRef.name,
     .spec.privateKey.rotationPolicy, (.spec.renewBefore // "default"),
     (.metadata.annotations."argocd.argoproj.io/sync-wave" // "none"),
     (.metadata.annotations."cert-manager.io/issue-temporary-certificate" // "none")] | join("|")
  ' - <<<"$onbex_tls_render"
}
onbex_issuer_shape() {
  NAME="$1" yq -N ea '
    [select(.kind == "Issuer" and .metadata.namespace == "traefik" and .metadata.name == strenv(NAME))] | .[0] |
    [.spec.acme.server, (.spec.acme.solvers | length), (.spec.acme.solvers[0].selector.dnsZones | join(",")),
     .spec.acme.solvers[0].dns01.cloudflare.apiTokenSecretRef.name,
     .spec.acme.solvers[0].dns01.cloudflare.apiTokenSecretRef.key,
     (.spec.acme.solvers[0].dns01.cloudflare.apiKeySecretRef // "none"), .spec.acme.privateKeySecretRef.name,
     (.metadata.annotations."argocd.argoproj.io/sync-wave" // "none")] | join("|")
  ' - <<<"$onbex_tls_render"
}
# ADR093 D1: the Certificate fills the very Secret the TLSStore serves, for
# exactly *.onbex.co, from the namespaced Issuer.
onbex_shape="$(onbex_cert_shape onbex-wildcard)"
scalar onbex_cert_shape "$onbex_shape" || fail=1
if [ "$onbex_shape" != 'onbex-default-wildcard-tls|*.onbex.co|Issuer|onbex-dns01|Always|default|none|none' ]; then
  echo "FAIL: onbex wildcard Certificate contract is '$onbex_shape'" >&2
  fail=1
fi
# ADR093 D1/D2: a namespaced Issuer (only traefik Certificates can spend the
# token), Let's Encrypt production, one Cloudflare DNS-01 solver limited to the
# onbex.co zone, reading the deploy-installed token Secret.
onbex_shape="$(onbex_issuer_shape onbex-dns01)"
scalar onbex_issuer_shape "$onbex_shape" || fail=1
if [ "$onbex_shape" != 'https://acme-v02.api.letsencrypt.org/directory|1|onbex.co|cloudflare-dns-token|api-token|none|onbex-dns01-account-key|none' ]; then
  echo "FAIL: onbex DNS-01 Issuer contract is '$onbex_shape'" >&2
  fail=1
fi
# ADR093 D6 (w22/059): *.onbex.run, the sandbox URL domain, from an Issuer and a
# token of its own. Traefik drops the whole default store while a Secret it
# lists is missing, so both sync a wave ahead of the store, and cert-manager
# writes a temporary certificate into the Secret at once.
onbex_shape="$(onbex_cert_shape onbex-run-wildcard)"
scalar onbex_run_cert_shape "$onbex_shape" || fail=1
if [ "$onbex_shape" != 'onbex-run-wildcard-tls|*.onbex.run|Issuer|onbex-run-dns01|Always|default|-1|true' ]; then
  echo "FAIL: onbex.run wildcard Certificate contract is '$onbex_shape'" >&2
  fail=1
fi
onbex_shape="$(onbex_issuer_shape onbex-run-dns01)"
scalar onbex_run_issuer_shape "$onbex_shape" || fail=1
if [ "$onbex_shape" != 'https://acme-v02.api.letsencrypt.org/directory|1|onbex.run|cloudflare-sandbox-dns-token|api-token|none|onbex-run-dns01-account-key|-1' ]; then
  echo "FAIL: onbex.run DNS-01 Issuer contract is '$onbex_shape'" >&2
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
# The deploy applies the store, which lists onbex.run's Secret, only once that
# Secret exists: before it, Traefik would drop every App host's certificate.
deploy_tls_apply_order="$(yq -N '
  .jobs."deploy".steps[] | select(.name == "apply and verify onbex.co fallback TLS store") | .run
' .github/workflows/deploy.yml | sed -nE \
  -e 's|^kubectl -n traefik apply -f deploy/gitops/charts/onbex-default-tls/issuer.yaml .*|certificates|p' \
  -e 's|^kubectl -n traefik wait secret/onbex-run-wildcard-tls --for=create .*|secret|p' \
  -e 's|^kubectl apply -k deploy/gitops/charts/onbex-default-tls$|store|p' | paste -sd, -)"
if [ "$deploy_tls_apply_order" != 'certificates,secret,store' ]; then
  echo "FAIL: deploy must apply the onbex TLS Issuers and Certificates, wait for traefik/onbex-run-wildcard-tls, then apply the TLSStore; got '$deploy_tls_apply_order'" >&2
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
# onbex.run's token likewise (w22/059).
require_onbex_literal .env.example 'BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN='
if [ "$(sed -e 's/#.*//' scripts/production-secrets.txt | awk '$1 == "BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN" { print $2 }')" != production-deploy ]; then
  echo "FAIL: onbex TLS inventory: BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN must be assigned to production-deploy alone in scripts/production-secrets.txt" >&2
  fail=1
fi
require_onbex_literal scripts/gh-secrets.sh " BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN "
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
deploy_run_tls_shape="$(yq -N '
  .jobs."deploy".steps[] |
  select(.name == "validate onbex.run DNS-01 token" or .name == "install onbex.run DNS-01 token") |
  [.env.BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN, .run] | join("|")
' .github/workflows/deploy.yml | paste -sd'#' -)"
if [ "$deploy_run_tls_shape" != '${{ secrets.BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN }}|bash scripts/ops/onbex-run-dns01-token-secret.sh --validate-only#${{ secrets.BEX_CLOUDFLARE_SANDBOX_DNS_TOKEN }}|bash scripts/ops/onbex-run-dns01-token-secret.sh' ]; then
  echo "FAIL: deploy workflow onbex.run DNS-01 token preflight or installation step drifted: '$deploy_run_tls_shape'" >&2
  fail=1
fi
# The public synthetic probes a first-level host of each zone, onbex.run's
# being every sandbox URL (w22/182), fails the run and opens the zone's own
# tracking issue when it is down.
onbex_liveness_shape() { # onbex_liveness_shape STEP_ID HOST_VAR: default|probe|label|fails
  HOST_VAR="$2" ID="$1" DOWN="steps.$1.outputs.down == 'true'" yq -N '
    .jobs."public-edge-liveness" as $job |
    [($job.env[strenv(HOST_VAR)] | capture("(?P<d>notfound\.onbex\.[a-z]+)").d),
     ($job.steps[] | select(.id == strenv(ID)) | .run | split("\n") | .[0] | sub("^\s+"; "")),
     ([$job.steps[] | select(.if == "always() && " + strenv(DOWN)) | .run | capture("--label (?P<l>[a-z-]+)").l] | join(",")),
     ([$job.steps[] | select(.name == "Fail the run when a public edge is unhealthy") | .if | contains(strenv(DOWN))] | join(","))
    ] | join("|")
  ' .github/workflows/ssh-edge-liveness.yml
}
liveness_shape="$(onbex_liveness_shape tls_probe ONBEX_PROBE_HOST)"
if [ "$liveness_shape" != 'notfound.onbex.co|if bash scripts/edge-probe.sh tls "$ONBEX_PROBE_HOST" tls-probe.txt; then|onbex-fallback-tls-down|true' ]; then
  echo "FAIL: production edge liveness lost the onbex.co fallback TLS probe, its issue or its failure: '$liveness_shape'" >&2
  fail=1
fi
liveness_shape="$(onbex_liveness_shape run_tls_probe ONBEX_RUN_PROBE_HOST)"
if [ "$liveness_shape" != 'notfound.onbex.run|if bash scripts/edge-probe.sh tls "$ONBEX_RUN_PROBE_HOST" run-tls-probe.txt; then|onbex-run-tls-down|true' ]; then
  echo "FAIL: production edge liveness lost the onbex.run sandbox URL probe, its issue or its failure: '$liveness_shape'" >&2
  fail=1
fi
if ! grep -qF 'tls) cmd=(bash "$here/ops/onbex-default-tls-verify.sh") ;;' scripts/edge-probe.sh; then
  echo "FAIL: scripts/edge-probe.sh tls no longer runs onbex-default-tls-verify.sh" >&2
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
    -e scripts/gitops-checks/production-onbex-co-wildcard-default-tls.sh -e scripts/edge-probe.sh || true)"
if [ -n "$stray_token_refs" ]; then
  echo "FAIL: traefik/cloudflare-dns-token is referenced outside the DNS-01 renewal path (docs/ADR093 D3): $stray_token_refs" >&2
  fail=1
fi
# onbex.run's token is spent by onbex-run-dns01 alone (w22/059).
stray_run_token_refs="$(git grep -lF 'cloudflare-sandbox-dns-token' -- deploy lego scripts .github \
  | grep -vxF -e deploy/gitops/charts/onbex-default-tls/issuer.yaml \
    -e scripts/ops/onbex-run-dns01-token-secret.sh -e scripts/ops/dns01-token-secret.test.sh \
    -e scripts/gitops-checks/production-onbex-co-wildcard-default-tls.sh -e scripts/edge-probe.sh || true)"
if [ -n "$stray_run_token_refs" ]; then
  echo "FAIL: traefik/cloudflare-sandbox-dns-token is referenced outside the DNS-01 renewal path (docs/ADR093 D3): $stray_run_token_refs" >&2
  fail=1
fi
