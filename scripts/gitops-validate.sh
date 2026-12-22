#!/usr/bin/env bash
# Validate the GitOps tree renders — pure client-side, no cluster:
#   1. kustomize build of base and every kustomize dir under overlays/ and
#      charts/ (globbed, so new components are covered automatically).
#   2. helm template of checksum-locked charts against the vendored values files
#      (catches values that drift from the chart's schema), for both the base
#      values and the base+local layering the local overlay declares.
#   3. promtool check + unit-test of the platform alerting rules embedded in
#      prometheus.yaml (w3/m6), against deploy/gitops/base/rules/alerts_test.yml.
# Run locally before pushing gitops changes; CI runs it via .github/workflows/gitops.yml.
# Requires: kubectl (built-in kustomize), helm, yq v4, ssh-keygen. Optional: fga, promtool
# (steps skipped with a WARN when absent; CI installs both).
set -euo pipefail
cd "$(dirname "$0")/.."
# Checks below compare sort, comm and join output with text spelled out here,
# so they collate as C, as CI's C.UTF-8 does, in every caller's locale and in
# every script this one runs. Under zh_CN.UTF-8 or en_US.UTF-8, `aliases:`
# sorts before `aliases-default:` (w5/231).
export LC_ALL=C

fail=0

# Feed captured text to early-exiting checks with here-strings. Under pipefail,
# piping a large value through grep -q or awk ... exit can fail with SIGPIPE.

# scalar NAME VALUE — a yq capture compared as a scalar must BE one, or the
# comparison it feeds is meaningless.
#
# This file reads multi-document manifests, and several yq operators
# re-materialize for the documents `select` already filtered out — the
# alternative operator `//` and bracket collectors used outside `ea` both do.
# The capture then holds one line PER DOCUMENT ("0\n0"), which compares equal to
# nothing, so the invariant it guards fails permanently regardless of the
# manifest. That is not hypothetical: the tenant-headroom build-only check
# shipped that way in d82cc98cd and failed on every single push from 2026-09-12
# onward without ever having passed once. A permanently-red check is worse than
# no check — it guards nothing and it trains people to ignore the workflow.
#
# Wrap any capture whose value is compared with = or -lt. The failure names the
# variable and shows what came back, so the next person debugs the expression
# instead of the manifest.
scalar() {
  local name="$1" value="$2"
  if [ "$(printf '%s' "$value" | wc -l | tr -d ' ')" != 0 ]; then
    printf 'FAIL: %s captured %s lines, not a scalar — the yq expression re-materializes across documents (use `ea` with the collector outside `select`); got: %s\n' \
      "$name" "$(printf '%s\n' "$value" | wc -l | tr -d ' ')" "$(printf '%s' "$value" | tr '\n' '|')" >&2
    return 1
  fi
  return 0
}

echo "==> Helm artifact download recovery, checksum enforcement and mirror reuse"
bash scripts/ops/helm-artifact.test.sh

echo "==> privileged manifests and charts have immutable source identities"
if grep -En 'repoURL: https://|chart:' deploy/gitops/base/*.yaml; then
  echo "FAIL: base Applications must not resolve live external Helm repositories" >&2
  fail=1
fi
if grep -En 'raw\.githubusercontent\.com/.+/v[0-9].+/(manifests/)?install\.yaml|helm repo add' \
  .github/workflows/deploy.yml .github/workflows/app-cluster.yml; then
  echo "FAIL: production workflows retain a mutable privileged artifact resolver" >&2
  fail=1
fi
for required in \
  'ARGO_INSTALL_COMMIT: e1becb74c728a992804d39c3ceb2e9e6ae58f0ae' \
  'ARGO_INSTALL_SHA256: 752b5a2681f2522fc78ea12ba2d23be44a4523cfa5d9a55cf1907909cc23fc5d' \
  'bash scripts/ops/helm-artifact.sh mirror'; do
  grep -qF "$required" .github/workflows/deploy.yml || {
    echo "FAIL: deploy workflow lost immutable artifact gate: $required" >&2
    fail=1
  }
done
for required in \
  'HELM_REGISTRY_CONFIG="$anonymous_config" helm pull' \
  'del(.annotations["org.opencontainers.image.created"])' \
  'oras manifest push' \
  'public OCI digest' \
  'is not anonymously pullable'; do
  grep -qF "$required" scripts/ops/helm-artifact.sh || {
    echo "FAIL: Helm mirror no longer proves Argo can anonymously pull reviewed packages: $required" >&2
    fail=1
  }
done
for app in deploy/gitops/base/*.yaml; do
  [ "$(yq -r '.kind // ""' "$app")" = Application ] || continue
  if [ "$(yq -r '.spec.project // ""' "$app")" != bex-platform ]; then
    echo "FAIL: $app is outside the restricted bex-platform AppProject" >&2
    fail=1
  fi
  while IFS=$'\t' read -r repo digest path; do
    [ -n "$repo" ] || continue
    chart=${repo##*/}
    locked_digest=$(awk -F '|' -v chart="$chart" '$1 == chart { print $5 }' deploy/helm-artifacts.lock)
    if [ "$repo" != "oci://ghcr.io/bex-co/bex-charts/$chart" ] \
      || [ "$path" != . ] \
      || ! [[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]] \
      || [ "$digest" != "$locked_digest" ]; then
      echo "FAIL: $app OCI source does not match the reviewed lock for $chart" >&2
      fail=1
    fi
  done < <(yq -r '
    [(.spec.source // {}), (.spec.sources[]?)][] |
    select(.repoURL | test("^oci://")) |
    [.repoURL, .targetRevision, .path] | @tsv' "$app")
done
for required in \
  'git@github.com:bex-co/bex.git' \
  'oci://ghcr.io/bex-co/bex-charts/*'; do
  grep -qF "$required" deploy/gitops/base/appproject.yaml || {
    echo "FAIL: bex-platform AppProject lost source restriction: $required" >&2
    fail=1
  }
done
for required_namespace in default local opensandbox-snapshot opensandbox-system; do
  if ! REQUIRED_NAMESPACE="$required_namespace" yq -e '
    .spec.destinations[] |
    select(.server == "https://kubernetes.default.svc" and .namespace == strenv(REQUIRED_NAMESPACE))' \
    deploy/gitops/base/appproject.yaml >/dev/null; then
    echo "FAIL: bex-platform AppProject blocks required namespace: $required_namespace" >&2
    fail=1
  fi
done

echo "==> retired platform source/config paths remain absent"
bash scripts/platform-deprecations-validate.sh || fail=1

# Stable-edge ownership guard (w1/m41): the API-level protection keeps hcloud
# CCM's Service finalizer from deleting the adopted object, while prevent_destroy
# independently blocks Terraform from planning its destruction. Keep both.
echo "==> Terraform-owned Traefik load balancer has both deletion guards"
terraform_lb_block="$(awk '
  /^resource "hcloud_load_balancer" "traefik" \{/ { found=1 }
  found { print }
  found && /^  }$/ { exit }
' infra/terraform/main.tf)"
if [ -z "$terraform_lb_block" ]; then
  echo "FAIL: infra/terraform/main.tf has no hcloud_load_balancer.traefik resource" >&2
  fail=1
fi
if ! grep -Eq '^[[:space:]]*name[[:space:]]*=[[:space:]]*"bex-traefik"[[:space:]]*$' <<<"$terraform_lb_block"; then
  echo "FAIL: Terraform Traefik load balancer must keep the stable bex-traefik name" >&2
  fail=1
fi
if ! grep -Eq '^[[:space:]]*delete_protection[[:space:]]*=[[:space:]]*true[[:space:]]*$' <<<"$terraform_lb_block"; then
  echo "FAIL: Terraform Traefik load balancer must enable Hetzner delete_protection" >&2
  fail=1
fi
if ! grep -Eq '^[[:space:]]*prevent_destroy[[:space:]]*=[[:space:]]*true[[:space:]]*$' <<<"$terraform_lb_block"; then
  echo "FAIL: Terraform Traefik load balancer must keep lifecycle.prevent_destroy" >&2
  fail=1
fi

echo "==> Terraform is the sole owner of all production edge listeners"
terraform_target_block="$(awk '
  /^resource "hcloud_load_balancer_target" "traefik_workers" \{/ { found=1 }
  found { print }
  found && /^}$/ { exit }
' infra/terraform/main.tf)"
for required in \
  'type             = "label_selector"' \
  'label_selector   = "caph-cluster-bex=owned,machine_type=worker"' \
  'use_private_ip   = true'; do
  grep -qF "$required" <<<"$terraform_target_block" || {
    echo "FAIL: Terraform Traefik worker target lost: $required" >&2
    fail=1
  }
done

echo "==> production edge workflow is validation-only after target migration"
if grep -qF '/actions/remove_target' .github/workflows/infra.yml ||
  grep -qF 'remove legacy per-server edge targets' .github/workflows/infra.yml; then
  echo "FAIL: infra workflow must not retain the completed per-server target deletion loop" >&2
  fail=1
fi
for required in \
  'name: verify canonical edge target shape' \
  'select(.type == "server")' \
  '.label_selector.selector == $selector' \
  '.use_private_ip == true' \
  "'22,80,443,5432,6379'" \
  'missing_healthy'; do
  grep -qF "$required" .github/workflows/infra.yml || {
    echo "FAIL: infra workflow lost canonical edge validation: $required" >&2
    fail=1
  }
done

echo "==> edge listeners and Traefik entrypoints agree on PROXY protocol (w1/m150)"
bash scripts/edge-proxyprotocol-validate.sh || fail=1

echo "==> Kratos's self-service submits are budgeted per client at the edge (w7/m1091)"
bash scripts/kratos-submit-limits-validate.sh || fail=1
bash scripts/kratos-submit-limits-validate.test.sh >/dev/null || fail=1

# Enabling PROXY protocol before header-capable proxy pods are Ready breaks both
# datastore front doors. Terraform must apply a saved plan only after the same
# commit's deploy workflow succeeds, and that workflow must wait for the exact
# digest its write-back pinned on each proxy DaemonSet: the freshly built one,
# or a held one whose binary is byte-identical (w6/m470).
echo "==> datastore PROXY protocol rollout ordering"
for required in \
  'terraform plan -no-color -out=tfplan' \
  'terraform show -json tfplan' \
  'actions/workflows/deploy.yml/runs?head_sha=${GITHUB_SHA}' \
  'terraform apply -auto-approve -no-color tfplan'; do
  grep -qF "$required" .github/workflows/infra.yml || {
    echo "FAIL: infra workflow lost datastore PROXY rollout gate: $required" >&2
    fail=1
  }
done
for required in \
  'bash scripts/ops/operator-pins.sh write deploy/gitops/base/bex.yaml "$IMAGE" "$OP_DIGEST"' \
  'run: bash scripts/ops/operator-pins.sh wait'; do
  grep -qF "$required" .github/workflows/deploy.yml || {
    echo "FAIL: deploy workflow lost datastore proxy digest gate: $required" >&2
    fail=1
  }
done
# w6/m518: Argo CD reads the SNI proxy DaemonSets through the bex health check,
# so an old pod that still drains does not hold bex-operator Progressing.
for required in \
  '--rawfile lua deploy/argocd/daemonset-health.lua' \
  '{data: {"resource.customizations.health.apps_DaemonSet": $lua}}'; do
  grep -qF -- "$required" .github/workflows/deploy.yml || {
    echo "FAIL: deploy workflow no longer installs the Argo CD DaemonSet health check: $required" >&2
    fail=1
  }
done
# Argo rolls the operator onto its digest pin; the deploy waits for that and
# restarts it only when the rollout stalls or a start-time input changed. An
# unconditional restart is a second leader handover and fleet sweep (w5/196).
grep -qF 'bash scripts/ops/operator-pins.sh operator' .github/workflows/deploy.yml || {
  echo "FAIL: deploy workflow no longer waits for the operator's digest pin (scripts/ops/operator-pins.sh operator)" >&2
  fail=1
}
if grep -nE 'rollout restart .*(deploy|deployment)/bex-controller-manager' .github/workflows/deploy.yml; then
  echo "FAIL: deploy workflow restarts the operator after Argo rolled its pin; use scripts/ops/operator-pins.sh operator (w5/196)" >&2
  fail=1
fi
# w37/m1136: the write-back holds the static server's pin with the SNI
# proxies', reading the file lego/Dockerfile names /staticserver, and the
# deploy waits for its rollout whenever the pin moved.
grep -qF 'bash scripts/ops/operator-pins.sh static-server' .github/workflows/deploy.yml || {
  echo "FAIL: deploy workflow no longer waits for the static server's pin (scripts/ops/operator-pins.sh static-server, w37/m1136)" >&2
  fail=1
}
for required in \
  'held=(kv-sni-proxy pg-sni-proxy static-server)' \
  'static-server) echo /staticserver ;;'; do
  grep -qF -- "$required" scripts/ops/operator-pins.sh || {
    echo "FAIL: scripts/ops/operator-pins.sh no longer holds the static server's pin by its binary: $required (w37/m1136)" >&2
    fail=1
  }
done
for required in \
  'for proxy in pg-sni-proxy kv-sni-proxy; do' \
  '>>"$GITHUB_ENV"' \
  '[ "${actual}" = "${expected}" ] && break' \
  'wait_for_new_pods "${daemonset}"' \
  '.metadata.deletionTimestamp == null'; do
  grep -qF -- "$required" scripts/ops/operator-pins.sh || {
    echo "FAIL: scripts/ops/operator-pins.sh lost datastore proxy digest gate: $required" >&2
    fail=1
  }
done

echo "==> SSH activation safety gates"
bash scripts/ssh-activate.test.sh || { echo "FAIL: SSH activation safety gates" >&2; fail=1; }

echo "==> SSH Cloudflare DNS reconciliation safety gates"
bash scripts/ssh-dns-cloudflare.test.sh || { echo "FAIL: SSH Cloudflare DNS reconciliation safety gates" >&2; fail=1; }

echo "==> datastore Cloudflare DNS reconciliation safety gates"
bash scripts/datastore-dns-cloudflare.test.sh || { echo "FAIL: datastore Cloudflare DNS reconciliation safety gates" >&2; fail=1; }

bash scripts/capi-sandbox-bootstrap.test.sh || { echo "FAIL: sandbox pool gVisor bootstrap gate" >&2; fail=1; }

bash scripts/capi-template-drift.test.sh || { echo "FAIL: CAPI template drift guard" >&2; fail=1; }

echo "==> SSH verifier CLI safety gates"
bash scripts/ssh-verify.test.sh || { echo "FAIL: SSH verifier CLI safety gates" >&2; fail=1; }

echo "==> analytics reader SealedSecret custody contract"
bash scripts/analytics-bootstrap.test.sh || { echo "FAIL: analytics reader SealedSecret custody contract" >&2; fail=1; }

echo "==> onbex DNS-01 token installation safety gates"
bash scripts/ops/onbex-dns01-token-secret.test.sh || { echo "FAIL: onbex DNS-01 token installation safety gates" >&2; fail=1; }

echo "==> Kratos oidc.yaml fragment: social providers and the Google-login settings guard (w7/m465, w7/m468)"
bash scripts/ops/kratos-oidc-fragment.test.sh || { echo "FAIL: Kratos oidc.yaml fragment" >&2; fail=1; }

# Dex, Bitbucket's OIDC bridge (w7/m468, docs/ADR012-auth.md §10): committed
# off (auth-secrets.sh scales it only while a Bitbucket pair is set, so Argo
# must ignore the count), one memory-backed replica replaced whole, pinned,
# hardened, on the platform pool, its config only from the out-of-band Secret,
# and published at the issuer the Kratos fragment defaults to.
echo "==> Dex: Bitbucket's OIDC bridge is off in git, pinned, hardened and at the fragment's issuer"
dex_render="$(kubectl kustomize deploy/gitops/charts/dex)"
dex_shape="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "dex") | [
    .metadata.namespace, .spec.replicas, .spec.strategy.type,
    .spec.template.spec.nodeSelector."bex.co/pool",
    (.spec.template.spec.tolerations[] | select(.key == "bex.co/platform") | .effect),
    .spec.template.spec.automountServiceAccountToken,
    .spec.template.spec.containers[0].image,
    (.spec.template.spec.containers[0].command | join(" ")),
    .spec.template.spec.volumes[0].secret.secretName] | join("|")' <<<"$dex_render" | sed '/^$/d')"
want_dex_shape='auth|0|Recreate|platform|NoSchedule|false|ghcr.io/dexidp/dex:v2.46.1@sha256:65b72ca0f4b0bf6d4ada84ec21da8851782563404ac7b8f926923d27ceced9ab|dex serve /etc/dex/config.yaml|dex'
[ "$dex_shape" = "$want_dex_shape" ] \
  || { echo "FAIL: Dex Deployment shape is '$dex_shape' (want '$want_dex_shape')" >&2; fail=1; }
dex_unhardened="$(yq ea "$(cat scripts/lib/platform-pod-hardening-guard.yq)" - <<<"$dex_render" | sed '/^$/d')"
[ -z "$dex_unhardened" ] || { echo "FAIL: Dex is below the platform securityContext baseline (w7/m58)" >&2; fail=1; }
dex_app="$(kubectl kustomize deploy/gitops/overlays/prod | yq -N 'select(.kind == "Application" and .metadata.name == "dex") | [
    .metadata.annotations."argocd.argoproj.io/sync-wave", .spec.project, .spec.destination.namespace, .spec.source.path,
    (.spec.ignoreDifferences[] | select(.kind == "Deployment" and .name == "dex") | .jsonPointers | join(",")),
    (.spec.syncPolicy.syncOptions | contains(["RespectIgnoreDifferences=true"]))] | join("|")' | sed '/^$/d')"
[ "$dex_app" = '3|bex-platform|auth|deploy/gitops/charts/dex|/spec/replicas|true' ] \
  || { echo "FAIL: the dex Application is '$dex_app' (want wave 3 in auth, ignoring and respecting Deployment/dex /spec/replicas)" >&2; fail=1; }
dex_route="$(yq -N 'select(.kind == "Ingress" and .metadata.name == "dex") | .spec.rules[0] as $r | [
    "https://" + $r.host + $r.http.paths[0].path, $r.http.paths[0].pathType,
    $r.http.paths[0].backend.service.name, $r.http.paths[0].backend.service.port.name,
    .spec.tls[0].secretName, (.metadata.annotations."cert-manager.io/cluster-issuer" // "none")] | join("|")' <<<"$dex_render" | sed '/^$/d')"
dex_issuer="$(env -i PATH="$PATH" bash -c '. scripts/ops/lib/kratos-oidc-fragment.sh; dex_issuer_url')"
[ "$dex_route" = "$dex_issuer|Prefix|dex|http|kratos-public-tls|none" ] \
  || { echo "FAIL: the dex Ingress is '$dex_route' (want the fragment's issuer $dex_issuer on Kratos's certificate, no issuer of its own)" >&2; fail=1; }
dex_edge="$(yq -N 'select(.kind == "NetworkPolicy" and .metadata.name == "allow-dex-public-edge") | [
    .metadata.namespace, .spec.podSelector.matchLabels."app.kubernetes.io/name",
    (.spec.ingress[] | (.from[].namespaceSelector.matchLabels."kubernetes.io/metadata.name") + ":" + ([.ports[].port] | join(",")))] | join("|")' \
  deploy/gitops/base/network-policies.yaml | sed '/^$/d')"
[ "$dex_edge" = 'auth|dex|traefik:5556' ] \
  || { echo "FAIL: allow-dex-public-edge is '$dex_edge' (want Traefik to Dex's web port 5556 only)" >&2; fail=1; }

for dir in deploy/opensandbox deploy/gitops/base deploy/gitops/overlays/*/ deploy/gitops/charts/*/; do
  [ -f "$dir/kustomization.yaml" ] || continue # e.g. charts/opensandbox-controller is a Helm chart
  echo "==> kustomize build $dir"
  kubectl kustomize "$dir" >/dev/null || { echo "FAIL: $dir does not render" >&2; fail=1; }
done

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
# ADR093 D3: bex may call Cloudflare only to renew, never to serve. The token
# is consumed by the onbex-dns01 Issuer alone; nothing else may reference it.
stray_token_refs="$(git grep -lF 'cloudflare-dns-token' -- deploy lego scripts .github \
  | grep -vxF -e deploy/gitops/charts/onbex-default-tls/issuer.yaml \
    -e scripts/ops/onbex-dns01-token-secret.sh -e scripts/ops/onbex-dns01-token-secret.test.sh \
    -e scripts/gitops-validate.sh -e .github/workflows/ssh-edge-liveness.yml || true)"
if [ -n "$stray_token_refs" ]; then
  echo "FAIL: traefik/cloudflare-dns-token is referenced outside the onbex DNS-01 renewal path (docs/ADR093 D3): $stray_token_refs" >&2
  fail=1
fi

# w2/m81 (docs/ADR072-security-review-round7.md #5 / ADR061 #11 / ADR063 #9):
# the insecure kubelet-TLS bypass must never reach a production-reachable
# render again, the CA-verification flag must stay present, and the approving
# CSR watcher must stay deployed. Assert against the rendered prod overlay
# (kustomize preserves the Helm `values:` block as literal text in the
# Application CR), not just the base file, so a future overlay patch that
# reintroduces the bypass also fails this check. Local is exempt by design —
# it is the CAPD-only environment the milestone's plan allows to differ.
echo "==> metrics-server verifies kubelet TLS in every production-reachable render"
for prod_render_dir in deploy/gitops/base deploy/gitops/overlays/prod; do
  prod_render="$(kubectl kustomize "$prod_render_dir")"
  if grep -q -- '--kubelet-insecure-tls' <<<"$prod_render"; then
    echo "FAIL: $prod_render_dir renders --kubelet-insecure-tls — kubelet TLS verification must not be bypassed outside the local overlay (w2/m81)" >&2
    fail=1
  fi
  if ! grep -q -- '--kubelet-certificate-authority=' <<<"$prod_render"; then
    echo "FAIL: $prod_render_dir metrics-server is missing --kubelet-certificate-authority (w2/m81)" >&2
    fail=1
  fi
done
if ! yq -e 'select(.kind == "Application" and .metadata.name == "kubelet-csr-approver")' \
  deploy/gitops/base/kubelet-csr-approver.yaml >/dev/null 2>&1; then
  echo "FAIL: deploy/gitops/base/kubelet-csr-approver.yaml no longer defines the kubelet-csr-approver Application" >&2
  fail=1
fi
if ! grep -qF 'kubelet-csr-approver.yaml' deploy/gitops/base/kustomization.yaml; then
  echo "FAIL: kubelet-csr-approver.yaml is no longer registered in deploy/gitops/base/kustomization.yaml" >&2
  fail=1
fi
if ! grep -q 'kind: Application' <(kubectl kustomize deploy/gitops/base) \
  || [ "$(kubectl kustomize deploy/gitops/base | yq -N 'select(.kind == "Application" and .metadata.name == "kubelet-csr-approver") | .metadata.name')" != kubelet-csr-approver ]; then
  echo "FAIL: the rendered base no longer includes the kubelet-csr-approver Application" >&2
  fail=1
fi

# w1/127: the local overlay replaces the approver's values to carry its CAPD
# deviations (no DNS forward lookup, control-plane placement, its own deny
# step). Everything else must match prod, including any key base gains later.
# Prod keeps the DNS check and leaves denial to CAPH (w1/129); local, with no
# CAPH, must deny itself. Collected with ea outside select (see scalar()).
approver_values() {
  kubectl kustomize "deploy/gitops/overlays/$1" \
    | yq -N ea '[select(.kind == "Application" and .metadata.name == "kubelet-csr-approver") | .spec.source.helm.values] | .[0]' - \
    | yq -N -o=json -I=0 "$2"
}
echo "==> local kubelet-csr-approver differs from prod only by its CAPD deviations"
deviations='del(.nodeSelector, .tolerations, .bypassDnsResolution, .skipDenyStep) | sort_keys(.)'
local_rest="$(approver_values local "$deviations")"
prod_rest="$(approver_values prod "$deviations")"
local_switches="$(approver_values local '[.bypassDnsResolution, .skipDenyStep]')"
prod_switches="$(approver_values prod '[.bypassDnsResolution, .skipDenyStep]')"
for captured in local_rest prod_rest local_switches prod_switches; do
  scalar "$captured" "${!captured}" || fail=1
done
if [ "$local_rest" != "$prod_rest" ] || [ "$local_rest" = null ] || [ "$local_switches" != '[true,false]' ] || [ "$prod_switches" != '[false,true]' ]; then
  echo "FAIL: kubelet-csr-approver: local $local_rest ([bypassDnsResolution, skipDenyStep] $local_switches) vs prod $prod_rest ($prod_switches); want equal checks, [true,false] locally and [false,true] in prod" >&2
  fail=1
fi

# kpack is vendored rather than fetched during reconciliation. Pin both the
# official asset bytes and the rendered compatibility contract: the v1.34 fleet
# must never regain the old KUBERNETES_MIN_VERSION=1.31 workaround, while the
# controller/webhook placement patches must survive an upstream manifest swap.
echo "==> vendored kpack v0.18.0 integrity + compatibility shape"
KPACK_ASSET="deploy/gitops/charts/kpack/upstream/release-0.18.0.yaml"
KPACK_SHA="cde8b7df8d31d6a5758ec4880eec45009f17811baf3df5a29b76a144fe200e69"
actual_kpack_sha="$(sha256sum "$KPACK_ASSET" | awk '{print $1}')"
if [ "$actual_kpack_sha" != "$KPACK_SHA" ]; then
  echo "FAIL: $KPACK_ASSET SHA-256 is $actual_kpack_sha (want $KPACK_SHA)" >&2
  fail=1
fi
kpack_render="$(kubectl kustomize deploy/gitops/charts/kpack)"
if grep -q 'KUBERNETES_MIN_VERSION' <<<"$kpack_render"; then
  echo "FAIL: rendered kpack still carries the retired KUBERNETES_MIN_VERSION override" >&2
  fail=1
fi
for kpack_input in \
  paketobuildpacks/builder-jammy-base \
  paketobuildpacks/build-jammy-base \
  ghcr.io/bex-co/bex-cnb-run; do
  if ! grep -qE "${kpack_input//\//\\/}(@sha256:)[a-f0-9]{64}" <<<"$kpack_render"; then
    echo "FAIL: rendered kpack input is not digest-pinned: $kpack_input" >&2
    fail=1
  fi
done
# The ClusterStack must run apps on the bex run image (w1/m169): no Paketo Jammy
# run image ships libatomic.so.1, so Node 25+ (what Render resolves an open
# `engines.node` range to) builds green and then crash-loops on a Paketo one.
kpack_run_image="$(yq -N \
  'select(.kind == "ClusterStack" and .metadata.name == "bex-jammy-base") | .spec.runImage.image' \
  - <<<"$kpack_render" | tr -d '\n')"
if ! [[ "$kpack_run_image" =~ ^ghcr\.io/bex-co/bex-cnb-run@sha256:[a-f0-9]{64}$ ]]; then
  echo "FAIL: ClusterStack bex-jammy-base run image is '$kpack_run_image' (want ghcr.io/bex-co/bex-cnb-run@sha256:<digest>; Paketo run images lack libatomic.so.1, w1/m169)" >&2
  fail=1
fi
for component in kpack-controller kpack-webhook; do
  placement="$(yq -N \
    "select(.kind == \"Deployment\" and .metadata.name == \"$component\") |
      [.spec.template.spec.nodeSelector.\"bex.co/pool\",
       (.spec.template.spec.tolerations | length | tostring),
       .spec.template.spec.tolerations[0].key,
       .spec.template.spec.tolerations[0].value,
       .spec.template.spec.tolerations[0].effect] | join(\":\")" \
    - <<<"$kpack_render" | tr -d '\n')"
  if [ "$placement" != "platform:1:bex.co/platform:true:NoSchedule" ]; then
    echo "FAIL: $component placement is '$placement' (want platform:1:bex.co/platform:true:NoSchedule)" >&2
    fail=1
  fi
done
# kpack trusts unknown SSH host keys by default and passes the setting to every
# build pod. The patch in kustomization.yaml turns it off; an upstream manifest
# swap or a second env entry must not silently turn it back on.
kpack_ssh_trust="$(yq ea -N \
  '[select(.kind == "Deployment" and .metadata.name == "kpack-controller") |
    .spec.template.spec.containers[] | select(.name == "controller") |
    .env[] | select(.name == "INSECURE_SSH_TRUST_UNKNOWN_HOSTS") | .value] |
    (length | tostring) + ":" + join(",")' \
  - <<<"$kpack_render")"
scalar kpack_ssh_trust "$kpack_ssh_trust" || fail=1
if [ "$kpack_ssh_trust" != "1:false" ]; then
  echo "FAIL: kpack-controller INSECURE_SSH_TRUST_UNKNOWN_HOSTS entries:values are '$kpack_ssh_trust' (want exactly one, \"false\": 1:false)" >&2
  fail=1
fi
kpack_sa_namespace="$(yq -N \
  'select(.kind == "ServiceAccount" and .metadata.name == "bex-kpack-builder") | .metadata.namespace' \
  deploy/gitops/charts/kpack/platform.yaml | tr -d '\n')"
if [ "$kpack_sa_namespace" != "bex-system" ] \
  || ! grep -Fq 'KPACK_NS="${BEX_KPACK_NAMESPACE:-bex-system}"' scripts/registry-secrets.sh \
  || ! grep -Fq 'apply_secret "$KPACK_NS" bex-registry-push-kpack' scripts/registry-secrets.sh \
  || ! grep -Fq '$1 ~ /^app-/ && NF == 2' scripts/registry-secrets.sh; then
  echo "FAIL: kpack builder credential must share bex-system with its ServiceAccount and registry rotation must preserve app-* identities" >&2
  fail=1
fi

# Barman Cloud is vendored for the same reproducibility reason as kpack. Pin
# the upstream bytes, controller placement/image, CRD + TLS resources, and the
# three credential-reference-only ObjectStores. These checks deliberately inspect
# only Secret names/key names; no credential data is present or decoded.
echo "==> vendored Barman Cloud Plugin v0.13.0 + ObjectStore contracts"
BARMAN_ASSET="deploy/gitops/charts/barman-cloud-plugin/upstream/manifest-0.13.0.yaml"
BARMAN_SHA="d2e71e7b06822448f1a421f05781846cfdb9cc621e7ef32eef5e20c5133213b0"
actual_barman_sha="$(sha256sum "$BARMAN_ASSET" | awk '{print $1}')"
if [ "$actual_barman_sha" != "$BARMAN_SHA" ]; then
  echo "FAIL: $BARMAN_ASSET SHA-256 is $actual_barman_sha (want $BARMAN_SHA)" >&2
  fail=1
fi
barman_render="$(kubectl kustomize deploy/gitops/charts/barman-cloud-plugin)"
barman_deployment="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "barman-cloud") |
  [.metadata.namespace,
   .spec.template.spec.containers[0].image,
   .spec.template.spec.nodeSelector."bex.co/pool",
   .spec.template.spec.tolerations[0].key,
   .spec.template.spec.tolerations[0].value,
   .spec.template.spec.tolerations[0].effect] | join("|")' \
  - <<<"$barman_render" | tr -d '\n')"
if [ "$barman_deployment" != "cnpg-system|ghcr.io/cloudnative-pg/plugin-barman-cloud:v0.13.0@sha256:71589dbac582333442812b07b31f7ea4d00324a8358aac7ca507dabf9f4b6c96|platform|bex.co/platform|true|NoSchedule" ]; then
  echo "FAIL: Barman plugin deployment contract is '$barman_deployment'" >&2
  fail=1
fi
barman_sidecar_image="$(yq -N '
  select(.kind == "Secret" and .metadata.namespace == "cnpg-system" and
    .metadata.name == "plugin-barman-cloud-m5m67kfh8f") |
  .data.SIDECAR_IMAGE | @base64d' - <<<"$barman_render" | tr -d '\n')"
if [ "$barman_sidecar_image" != "ghcr.io/cloudnative-pg/plugin-barman-cloud-sidecar:v0.13.0@sha256:990361af3319f9e23aafa0f6d7981f99bf1f69b4e6a85cf1bc7d71d6f09bb288" ]; then
  echo "FAIL: Barman sidecar image is not digest-pinned: '$barman_sidecar_image'" >&2
  fail=1
fi
# The Barman controller's Secret grant is load-bearing in a non-obvious way, and
# both directions are wrong (w7/m77, .pm/w7/036.md):
#
#   too much - upstream also grants create/delete on every Secret cluster-wide,
#              which the ObjectStore reconciler never uses.
#   too little - removing the rule outright broke EVERY new managed Postgres on
#              the platform. The controller creates a per-cluster Role granting
#              get/watch/list on that cluster's backup credential, and Kubernetes
#              privilege-escalation prevention requires it to HOLD those verbs to
#              delegate them. It fails silently: Roles created earlier keep
#              working, so only new databases hang in Provisioning.
#
# Pin the exact verb set. NOTE the previous version of this check used jq's
# `index(...)`, which this yq does not implement; the error was swallowed by
# `2>&1` and the non-zero exit read as "no match", so the guard silently passed
# for its whole life. Keep stderr visible and compare a rendered string.
barman_secret_verbs="$(yq ea -N '
  [.. | select(has("kind")) |
   select(.kind == "ClusterRole" and .metadata.name == "plugin-barman-cloud") |
   .rules[] | select(.apiGroups[0] == "" and .resources[0] == "secrets") |
   .verbs | join(",")] | join(";")' - <<<"$barman_render")"
if [ "$barman_secret_verbs" != "get,list,watch" ]; then
  echo "FAIL: Barman controller Secret verbs are '$barman_secret_verbs', want exactly 'get,list,watch'" >&2
  echo "      (empty => new managed Postgres cannot provision anywhere; adding create/delete => over-granted)" >&2
  fail=1
fi
for resource in \
  'CustomResourceDefinition:objectstores.barmancloud.cnpg.io' \
  'Certificate:barman-cloud-client' \
  'Certificate:barman-cloud-server'; do
  kind="${resource%%:*}"
  name="${resource#*:}"
  if ! yq -e "select(.kind == \"$kind\" and .metadata.name == \"$name\")" \
    - <<<"$barman_render" >/dev/null; then
    echo "FAIL: rendered Barman plugin is missing $kind/$name" >&2
    fail=1
  fi
done

objectstores_render="$(kubectl kustomize deploy/gitops/charts/barman-cloud-objectstores)"
for expected in \
  'auth|auth-dbs|s3://bex-tfstate/auth-dbs|https://s3.eu-central-2.wasabisys.com|7d|auth-dbs-backup-s3|AWS_ACCESS_KEY_ID|AWS_SECRET_ACCESS_KEY' \
  'bex-system|bex-db|s3://bex-tfstate/bex-db|https://s3.eu-central-2.wasabisys.com|7d|bex-db-backup-s3|AWS_ACCESS_KEY_ID|AWS_SECRET_ACCESS_KEY' \
  'default|bex-tenant-postgres|s3://bex-tfstate/postgres|https://s3.eu-central-2.wasabisys.com|30d|bex-db-backup-s3|AWS_ACCESS_KEY_ID|AWS_SECRET_ACCESS_KEY'; do
  namespace="${expected%%|*}"
  rest="${expected#*|}"
  name="${rest%%|*}"
  actual="$(yq -N \
    "select(.kind == \"ObjectStore\" and .metadata.namespace == \"$namespace\" and .metadata.name == \"$name\") |
      [.metadata.namespace,
       .metadata.name,
       .spec.configuration.destinationPath,
       .spec.configuration.endpointURL,
       .spec.retentionPolicy,
       .spec.configuration.s3Credentials.accessKeyId.name,
       .spec.configuration.s3Credentials.accessKeyId.key,
       .spec.configuration.s3Credentials.secretAccessKey.key] | join(\"|\")" \
    - <<<"$objectstores_render" | tr -d '\n')"
  if [ "$actual" != "$expected" ]; then
    echo "FAIL: ObjectStore $namespace/$name contract is '$actual' (want '$expected')" >&2
    fail=1
  fi
done
# The tenant sidecar's resources are explicit (w2/m247): unset, the workspace
# LimitRange's tierless defaults (2 CPU/4Gi limits) inflated every instance Pod.
tenant_sidecar="$(yq -N \
  'select(.kind == "ObjectStore" and .metadata.name == "bex-tenant-postgres") |
    .spec.instanceSidecarConfiguration.resources |
    [.requests.cpu, .requests.memory, .limits.cpu, .limits.memory] | join("|")' \
  - <<<"$objectstores_render" | tr -d '\n')"
if [ "$tenant_sidecar" != '100m|128Mi|1|1Gi' ]; then
  echo "FAIL: bex-tenant-postgres sidecar resources are '$tenant_sidecar' (want 100m|128Mi|1|1Gi, documented in tenant-postgres.yaml)" >&2
  fail=1
fi
if yq -e 'select(.kind == "Secret")' - <<<"$objectstores_render" >/dev/null 2>&1; then
  echo "FAIL: ObjectStore manifests must reference out-of-band Secrets, never render a Secret" >&2
  fail=1
fi
plugin_wave="$(yq -N '.metadata.annotations."argocd.argoproj.io/sync-wave" + "|" + .spec.source.path' deploy/gitops/base/barman-cloud-plugin.yaml)"
stores_wave="$(yq -N '.metadata.annotations."argocd.argoproj.io/sync-wave" + "|" + .spec.source.path' deploy/gitops/base/barman-cloud-objectstores.yaml)"
postgres_wave="$(yq -N '.metadata.annotations."argocd.argoproj.io/sync-wave" + "|" + .spec.source.path' deploy/gitops/base/bex-postgres.yaml)"
if [ "$plugin_wave" != "2|deploy/gitops/charts/barman-cloud-plugin" ] \
  || [ "$stores_wave" != "3|deploy/gitops/charts/barman-cloud-objectstores" ] \
  || [ "$postgres_wave" != "4|deploy/gitops/charts/bex-postgres" ]; then
  echo "FAIL: Barman plugin/ObjectStore/bex-postgres Applications lost their ordered GitOps paths" >&2
  fail=1
fi
if kubectl kustomize deploy/gitops/overlays/local | yq -e \
  'select(.kind == "Application" and .metadata.name == "barman-cloud-objectstores")' - >/dev/null 2>&1; then
  echo "FAIL: local overlay must omit credential-backed ObjectStores" >&2
  fail=1
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# w1/m173: every host a local cluster serves is a production name whose DNS
# points at production, so a local ACME issuer turns cert-manager's HTTP-01
# self-check into requests against production every ~10s for as long as the
# cluster runs. Render the issuer chart with each overlay's Application
# patches applied, as Argo does: local must sign its own certificates and prod
# must stay on Let's Encrypt. The patches are collected with `ea` outside the
# select (see scalar() above for why).
echo "==> local ClusterIssuers sign their own certificates; prod keeps ACME"
render_issuers() {
  local dir="$tmp/issuers-$1"
  cp -R deploy/gitops/charts/cert-manager-issuers "$dir"
  kubectl kustomize "deploy/gitops/overlays/$1" \
    | yq -N ea '[select(.kind == "Application" and .metadata.name == "cert-manager-issuers") | .spec.source.kustomize.patches[]?]' - \
    >"$dir/patches.yaml"
  yq -i ".patches += load(\"$dir/patches.yaml\")" "$dir/kustomization.yaml"
  kubectl kustomize "$dir" \
    | yq -N '.metadata.name + "|acme=" + ((.spec.acme != null) | tostring) + "|selfSigned=" + ((.spec.selfSigned != null) | tostring)' \
    | sort | paste -sd, -
}
for want in \
  "local letsencrypt-prod|acme=false|selfSigned=true,letsencrypt-staging|acme=false|selfSigned=true" \
  "prod letsencrypt-prod|acme=true|selfSigned=false,letsencrypt-staging|acme=true|selfSigned=false"; do
  overlay="${want%% *}"
  got="$(render_issuers "$overlay")" || got="the issuer chart did not render with the $overlay patches"
  if [ "$got" != "${want#* }" ]; then
    echo "FAIL: $overlay ClusterIssuers: got '$got', want '${want#* }' (local self-signs, prod uses ACME)" >&2
    fail=1
  fi
done

# Every checked-in CNPG Cluster must continuously archive through the supported
# plugin. The guard resolves each namespaced ObjectStore reference and rejects a
# duplicate destination/serverName pair; its synthetic fixtures prove both the
# red and green paths so a future refactor cannot turn the scan into a no-op.
echo "==> every GitOps CNPG Cluster has a unique Barman Cloud archive identity"
bash scripts/cnpg-backup-guard.sh || fail=1
bash scripts/cnpg-backup-guard.sh --self-test || fail=1

# Physical tenant backups and the operator's logical-export/purge jobs must
# address the same transport. The values are non-secret; credential bytes remain
# exclusively in the referenced out-of-band Secret. Local must stay disabled
# because its overlay deliberately omits the credential-backed ObjectStores.
prod_operator_render="$(kubectl kustomize lego/operator/config/prod)"
default_operator_render="$(kubectl kustomize lego/operator/config/default)"
tenant_backup_env="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] |
    select(.name == "BEX_DB_BACKUP_DESTINATION" or
           .name == "BEX_DB_BACKUP_ENDPOINT" or
           .name == "BEX_DB_BACKUP_S3_SECRET" or
           .name == "BEX_KV_BACKUP_DESTINATION" or
           .name == "BEX_KV_BACKUP_ENDPOINT" or
           .name == "BEX_KV_BACKUP_S3_SECRET" or
           .name == "BEX_TENANT_BACKUP_KEYS") |
    .name + "=" + .value] | sort | join("|")' \
  - <<<"$prod_operator_render" | tr -d '\n')"
# BEX_TENANT_BACKUP_KEYS=workspace: production's paid datastores wait for
# their workspace's own backup key and never receive the shared one. Only
# production has the minter, so the check below keeps it out of default/local.
expected_tenant_backup_env='BEX_DB_BACKUP_DESTINATION=s3://bex-tfstate/postgres|BEX_DB_BACKUP_ENDPOINT=https://s3.eu-central-2.wasabisys.com|BEX_DB_BACKUP_S3_SECRET=bex-db-backup-s3|BEX_KV_BACKUP_DESTINATION=s3://bex-tfstate/keyvalue|BEX_KV_BACKUP_ENDPOINT=https://s3.eu-central-2.wasabisys.com|BEX_KV_BACKUP_S3_SECRET=bex-kv-backup-s3|BEX_TENANT_BACKUP_KEYS=workspace'
if [ "$tenant_backup_env" != "$expected_tenant_backup_env" ]; then
  echo "FAIL: prod tenant backup env contract is '$tenant_backup_env' (want '$expected_tenant_backup_env')" >&2
  fail=1
fi
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_DB_BACKUP_DESTINATION" or
                  .name == "BEX_DB_BACKUP_ENDPOINT" or
                  .name == "BEX_DB_BACKUP_S3_SECRET" or
                  .name == "BEX_KV_BACKUP_DESTINATION" or
                  .name == "BEX_KV_BACKUP_ENDPOINT" or
                  .name == "BEX_KV_BACKUP_S3_SECRET" or
                  .name == "BEX_TENANT_BACKUP_KEYS")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must leave tenant datastore backups and workspace backup keys disabled" >&2
  fail=1
fi

# w2/m86: persistent-disk encryption at rest is a three-file contract — the
# LUKS StorageClass, the prod operator env that names it, and the operator's
# Secret derivation the class's ${pvc.name}-luks template resolves against.
# Each failure mode is silent at review time and fatal at mount time (a disk
# that never attaches, not a disk that quietly skips encryption), so pin all
# three sides here.
echo "==> persistent-disk LUKS class contract (ADR082 D3, w2/m86)"
DISK_SC="deploy/gitops/base/disk-storageclass.yaml"
disk_sc_name="$(yq '.metadata.name' "$DISK_SC")"
[ "$disk_sc_name" = "hcloud-volumes-luks" ] \
  || { echo "FAIL: $DISK_SC class name is '$disk_sc_name' (want hcloud-volumes-luks)" >&2; fail=1; }
# One tuple pins the rest of the class shape. The template halves MUST stay
# ${pvc.name}-luks / ${pvc.namespace}: the operator mints the Secret as
# DiskPVCName+"-luks" in the App's namespace (appv1alpha1.DiskLUKSSecretName),
# and the kubelet fetches whatever this template resolves to. Any drift
# strands every encrypted disk unmountable; a lost allowVolumeExpansion kills
# the grow-only resize story.
disk_sc_shape="$(yq -N '
  .provisioner + "|" +
  (.allowVolumeExpansion | tostring) + "|" +
  .parameters."csi.storage.k8s.io/node-publish-secret-name" + "|" +
  .parameters."csi.storage.k8s.io/node-publish-secret-namespace"' "$DISK_SC")"
expected_disk_sc_shape='csi.hetzner.cloud|true|${pvc.name}-luks|${pvc.namespace}'
[ "$disk_sc_shape" = "$expected_disk_sc_shape" ] \
  || { echo "FAIL: $DISK_SC LUKS class shape is '$disk_sc_shape' (want '$expected_disk_sc_shape' — provisioner|expansion|secret-name template|secret-namespace template)" >&2; fail=1; }
# Preserve the legacy class for existing claims and require exact bounded
# ext4 plus both LUKS Secret references for all new production claims.
BOUNDED_DISK_SC="deploy/gitops/base/disk-bounded-storageclass.yaml"
bounded_disk_sc_name="$(yq '.metadata.name' "$BOUNDED_DISK_SC")"
[ "$bounded_disk_sc_name" = "hcloud-volumes-luks-bounded" ] \
  || { echo "FAIL: bounded disk class name changed" >&2; fail=1; }
bounded_disk_sc_shape="$(yq -N '
  .provisioner + "|" +
  (.allowVolumeExpansion | tostring) + "|" +
  .volumeBindingMode + "|" +
  .reclaimPolicy + "|" +
  .parameters."csi.storage.k8s.io/fstype" + "|" +
  .parameters.boundedFilesystem + "|" +
  .parameters."csi.storage.k8s.io/node-publish-secret-name" + "|" +
  .parameters."csi.storage.k8s.io/node-publish-secret-namespace" + "|" +
  .parameters."csi.storage.k8s.io/node-expand-secret-name" + "|" +
  .parameters."csi.storage.k8s.io/node-expand-secret-namespace"' "$BOUNDED_DISK_SC")"
expected_bounded_disk_sc_shape='csi.hetzner.cloud|true|WaitForFirstConsumer|Delete|ext4|ext4-v1|${pvc.name}-luks|${pvc.namespace}|${pvc.name}-luks|${pvc.namespace}'
[ "$bounded_disk_sc_shape" = "$expected_bounded_disk_sc_shape" ] \
  || { echo "FAIL: bounded disk class geometry or Secret references changed" >&2; fail=1; }
bash scripts/ops/install-hcloud-csi.sh validate-pin >/dev/null || fail=1
# Production provisions disks on the encrypted class; the local/default render
# must NOT name it (the class cannot exist without the hcloud CSI driver, and a
# nonexistent class strands every mock disk PVC Pending).
prod_disk_class="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_DISK_STORAGE_CLASS") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
[ "$prod_disk_class" = "$bounded_disk_sc_name" ] \
  || { echo "FAIL: prod operator BEX_DISK_STORAGE_CLASS is '$prod_disk_class' (want '$bounded_disk_sc_name' — encryption and requested-size bounds must stay on)" >&2; fail=1; }
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_DISK_STORAGE_CLASS")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_DISK_STORAGE_CLASS (the CAPD mock has no hcloud class)" >&2
  fail=1
fi
# w4/m714: Postgres and Key Value volumes are encrypted at rest on production.
# The operator names BEX_DATASTORE_STORAGE_CLASS on every Cluster and Key Value
# claim and mints "<pvc>-luks" for each (volumeLUKSSecretName); the class must
# be the whole-volume LUKS class whose shape is pinned above, so its
# ${pvc.name}-luks template resolves to exactly that Secret.
echo "==> datastore LUKS class contract (w4/m714)"
prod_datastore_class="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_DATASTORE_STORAGE_CLASS") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
[ "$prod_datastore_class" = "$disk_sc_name" ] \
  || { echo "FAIL: prod operator BEX_DATASTORE_STORAGE_CLASS is '$prod_datastore_class' (want '$disk_sc_name' — Postgres and Key Value volumes must stay encrypted at rest)" >&2; fail=1; }
grep -q '^const DiskLUKSSecretSuffix = "-luks"$' lego/types/v1alpha1/disknames.go \
  && grep -q '^	return claim + appv1alpha1.DiskLUKSSecretSuffix$' lego/operator/internal/controller/volume_key.go \
  || { echo "FAIL: the operator's datastore passphrase Secret is no longer <pvc>-luks (volumeLUKSSecretName), which $DISK_SC's \${pvc.name}-luks template fetches" >&2; fail=1; }
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_DATASTORE_STORAGE_CLASS")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_DATASTORE_STORAGE_CLASS (the CAPD mock and dev-N have no hcloud LUKS class)" >&2
  fail=1
fi
# w6/m729: a new Postgres's filesystem is its storage size, as on Render. The
# operator names BEX_POSTGRES_STORAGE_CLASS on every new Cluster and writes
# each claim's bound into "<pvc>-luks"; the class must be the bounded LUKS
# class whose shape is pinned above.
prod_postgres_class="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_POSTGRES_STORAGE_CLASS") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
[ "$prod_postgres_class" = "$bounded_disk_sc_name" ] \
  || { echo "FAIL: prod operator BEX_POSTGRES_STORAGE_CLASS is '$prod_postgres_class' (want '$bounded_disk_sc_name' — a Postgres filesystem must stay its storage size, and encrypted)" >&2; fail=1; }
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_POSTGRES_STORAGE_CLASS")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_POSTGRES_STORAGE_CLASS (the CAPD mock and dev-N have no hcloud bounded class)" >&2
  fail=1
fi
# w2/m245: public Postgres serves Let's Encrypt certificates in production
# only. Prod must name the HTTP-01 ClusterIssuer the chart installs; the
# local/default render must not, or a mock cluster orders certificates for
# production *.db.bex.co names it cannot validate.
prod_db_issuer="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[] | select(.name == "BEX_DB_CLUSTER_ISSUER") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
[ "$prod_db_issuer" = "letsencrypt-prod" ] && grep -q '^  name: letsencrypt-prod$' deploy/gitops/charts/cert-manager-issuers/clusterissuers.yaml \
  || { echo "FAIL: prod operator BEX_DB_CLUSTER_ISSUER is '$prod_db_issuer' (want the installed letsencrypt-prod ClusterIssuer)" >&2; fail=1; }
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[] | select(.name == "BEX_DB_CLUSTER_ISSUER")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_DB_CLUSTER_ISSUER (a mock cluster cannot answer HTTP-01 for production names)" >&2
  fail=1
fi

# w7/026: BEX_BASE_DOMAIN is one conceptual setting read by three separately
# configured Deployments — the operator decides whether a platform-host Ingress
# exists at all, bex-api decides whether the API advertises/pre-reports the URL,
# the static-server resolves host → site, and the activator names a new
# service's host before its first release (w4/m235). Nothing else ties them together,
# and divergence fails silently in both directions (an advertised URL nothing
# serves, or a served host the API reports as null). Assert each render keeps
# the three effective values identical; an absent env entry and an explicit ""
# are equivalent (both disable platform hosts — the w7/m54 security posture).
echo "==> BEX_BASE_DOMAIN agrees across operator + bex-api + static-server + activator"
check_base_domain_agreement() {
  local render_name="$1" render="$2" triples
  triples="$(yq -N '
    select(.kind == "Deployment" and
           (.metadata.name == "bex-controller-manager" or
            .metadata.name == "bex-api" or
            .metadata.name == "bex-static-server" or
            .metadata.name == "bex-activator")) |
    .metadata.name + "=" +
    ([.spec.template.spec.containers[].env[]? | select(.name == "BEX_BASE_DOMAIN") | .value] | .[0] // "")' \
    - <<<"$render")"
  if [ "$(wc -l <<<"$triples" | tr -d ' ')" != 4 ]; then
    echo "FAIL: $render_name render must contain the four BEX_BASE_DOMAIN consumers, got: $(tr '\n' ' ' <<<"$triples")" >&2
    fail=1
    return
  fi
  if [ "$(cut -d= -f2- <<<"$triples" | sort -u | wc -l | tr -d ' ')" != 1 ]; then
    echo "FAIL: BEX_BASE_DOMAIN diverges across the $render_name render: $(tr '\n' ' ' <<<"$triples")" >&2
    fail=1
  fi
}
check_base_domain_agreement "config/prod" "$prod_operator_render"
check_base_domain_agreement "config/default" "$default_operator_render"

# Agreement alone is not enough: three EMPTY values agree perfectly, and that is
# exactly how platform hosting has been deleted twice (e0468cf2 2026-08-08,
# 815e003b 2026-08-16 — the second took production down for hours, since every
# App that reconciled afterwards silently lost its "<slug>.<domain>" Ingress
# while the already-created ones lingered, so nothing looked broken at first).
# Both removals were security passes acting on the onbex.co Public Suffix List
# finding. That gap is an ACCEPTED risk (`.pm/DO_NOT_DO.md` #PSL) — unsetting the
# domain does not narrow it, it just removes the hosting product. So prod must
# additionally carry a NON-EMPTY value.
#
# Deliberately domain-agnostic: this asserts the property "this installation
# declares a platform suffix", never the literal onbex.co. A downstream operator
# renders their own overlay with their own domain and this still holds. Local
# (config/default) may stay empty — no wildcard DNS, no platform hosts.
echo "==> prod render declares a non-empty BEX_BASE_DOMAIN"
prod_base_domain="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  [.spec.template.spec.containers[].env[]? | select(.name == "BEX_BASE_DOMAIN") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render")"
if [ -z "$prod_base_domain" ]; then
  echo "FAIL: prod BEX_BASE_DOMAIN is empty/absent — platform hosting is off, every App loses its <slug>.<domain> address" >&2
  echo "      This is almost certainly an attempt to remediate the onbex.co PSL finding. Don't: it is an accepted" >&2
  echo "      risk (.pm/DO_NOT_DO.md #PSL), and removing the suffix deletes the hosting product instead of securing it." >&2
  fail=1
fi

# w6/m720: the operator injects RENDER_API_URL=<BEX_API_PUBLIC_URL>/v1 in
# production so Render's webhook templates call bex-api instead of
# api.render.com. Production's operator value must be non-empty and agree with
# bex-api's own BEX_API_PUBLIC_URL; the local/default render leaves it unset so
# dev-N stacks that do not configure it add no variable.
echo "==> BEX_API_PUBLIC_URL prod agreement + local/default unset (w6/m720)"
prod_operator_api_url="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  [.env[]? | select(.name == "BEX_API_PUBLIC_URL") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
prod_api_public_url="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-api") |
  [.spec.template.spec.containers[].env[]? | select(.name == "BEX_API_PUBLIC_URL") | .value] | .[0] // ""' \
  - <<<"$prod_operator_render" | tr -d '\n')"
if [ -z "$prod_operator_api_url" ] || [ "$prod_operator_api_url" != "$prod_api_public_url" ]; then
  echo "FAIL: prod operator BEX_API_PUBLIC_URL is '$prod_operator_api_url' (want non-empty and equal to bex-api's '$prod_api_public_url')" >&2
  fail=1
fi
if yq -e '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[] | select(.name == "manager") |
  .env[]? | select(.name == "BEX_API_PUBLIC_URL")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: default/local operator config must not set BEX_API_PUBLIC_URL (local/dev-N stacks add no RENDER_API_URL unless configured)" >&2
  fail=1
fi

# w4/740: an apex custom domain's A-record fallback is the one committed edge
# address, BEX_EDGE_IPV4, as Render's is 216.24.57.1. Production must declare it
# on bex-api as a single dotted IPv4 (bex-api refuses startup on anything else,
# so a typo here is a crash loop, not a quiet wrong record), and a local render
# must not, since a mock cluster would hand tenants production's address.
# infra.yml compares the prod value with the load balancer's Terraform output.
echo "==> prod bex-api declares the committed edge address BEX_EDGE_IPV4"
edge_ipv4_of() {
  yq -N '
    select(.kind == "Deployment" and .metadata.name == "bex-api") |
    [.spec.template.spec.containers[].env[]? | select(.name == "BEX_EDGE_IPV4") | .value] | join(" ")' \
    - <<<"$1" | sed '/^$/d'
}
prod_edge_ipv4="$(edge_ipv4_of "$prod_operator_render")"
# Octet-aware: [0-9]{1,3} would also pass 999.999.999.999, which bex-api
# refuses at startup (a crash loop, not a quiet wrong record) — fail here.
octet='(25[0-5]|2[0-4][0-9]|1[0-9]{2}|[1-9]?[0-9])'
if ! grep -Eqx "(${octet}\\.){3}${octet}" <<<"$prod_edge_ipv4"; then
  echo "FAIL: prod bex-api must declare BEX_EDGE_IPV4 once as one IPv4 address (the bex-traefik load balancer's), got: '$prod_edge_ipv4'" >&2
  fail=1
fi
if [ -n "$(edge_ipv4_of "$default_operator_render")" ]; then
  echo "FAIL: config/default must not set BEX_EDGE_IPV4: a local cluster would show tenants production's edge address" >&2
  fail=1
fi

# w7/m58: universal platform-pod hardening. bex-system is deliberately
# privileged-PSS (egress-meter needs BPF/NET_ADMIN caps + hostNetwork), so there
# is NO namespace PodSecurity backstop — the per-pod securityContext is the only
# control. Assert EVERY platform Deployment/DaemonSet carries the hardened
# baseline: pod-level runAsNonRoot:true + seccompProfile RuntimeDefault, and each
# container allowPrivilegeEscalation:false + readOnlyRootFilesystem:true +
# capabilities.drop [ALL]. Enumerated over the rendered tree (not hand-picked), so
# a newly added component is covered automatically, and fail-closed on a MISSING
# field — exactly the static-server gap this milestone closed. Sole exemption:
# bex-egress-meter (deliberately privileged for post-policy L3 metering, checked
# separately below).
platform_hardening_guard="$(cat "$(dirname "${BASH_SOURCE[0]}")/lib/platform-pod-hardening-guard.yq")"
unhardened_pods="$(yq ea "$platform_hardening_guard" - <<<"$prod_operator_render" | sed '/^$/d' | sort -u | tr '\n' ' ')"
if [ -n "$unhardened_pods" ]; then
  echo "FAIL: platform workload(s) below the securityContext hardening baseline (w7/m58): ${unhardened_pods}" >&2
  echo "      each non-exempt Deployment/DaemonSet needs pod runAsNonRoot:true + seccompProfile RuntimeDefault and" >&2
  echo "      per-container allowPrivilegeEscalation:false + readOnlyRootFilesystem:true + capabilities.drop:[ALL]" >&2
  fail=1
fi

# The production kernel requires CAP_SYS_ADMIN to create the meter's private
# pin directory on Cilium's bpffs mount. Keep the complete set explicit: the
# container drops ALL first and remains non-privileged, but omitting any one of
# these capabilities leaves outbound accounting unready after rollout.
echo "==> egress-meter has the production bpffs/BPF capability set"
egress_caps="$(yq -N '.spec.template.spec.containers[] | select(.name == "egress-meter") | .securityContext.capabilities.add | sort | join(",")' lego/operator/config/egress-meter/daemonset.yaml)"
if [ "$egress_caps" != "BPF,NET_ADMIN,PERFMON,SYS_ADMIN,SYS_RESOURCE" ]; then
  echo "FAIL: egress-meter capabilities are '$egress_caps', want BPF,NET_ADMIN,PERFMON,SYS_ADMIN,SYS_RESOURCE" >&2
  fail=1
fi
egress_apparmor="$(yq -N '.spec.template.spec.securityContext.appArmorProfile.type' lego/operator/config/egress-meter/daemonset.yaml)"
egress_seccomp="$(yq -N '.spec.template.spec.containers[] | select(.name == "egress-meter") | .securityContext.seccompProfile.type' lego/operator/config/egress-meter/daemonset.yaml)"
if [ "$egress_apparmor" != "Unconfined" ] || [ "$egress_seccomp" != "RuntimeDefault" ]; then
  echo "FAIL: egress-meter needs AppArmor Unconfined + seccomp RuntimeDefault for production BPF pinning; got $egress_apparmor + $egress_seccomp" >&2
  fail=1
fi

# The apiserver-handoff agent (w9/m1192) moves a leaving control-plane node's
# kube-apiserver static pod manifest aside when drain-guard asks. kubeadm owns
# that directory as root, so the agent runs as root, the one way it falls below
# the baseline above. Its privilege set is pinned whole: the static pod
# directory as its only volume, on control-plane nodes only, no host network,
# PID or IPC, no privileged container, no capability (ALL dropped), no
# escalation and a read-only root filesystem, under RuntimeDefault seccomp.
echo "==> apiserver-handoff has the static pod directory as its only privilege"
handoff_ds="lego/operator/config/apiserver-handoff/daemonset.yaml"
handoff_privileges="$(yq -N -o=json -I=0 '.spec.template.spec | [(.hostNetwork // false), (.hostPID // false), (.hostIPC // false), .volumes, .nodeSelector, .securityContext.seccompProfile.type, ([(.containers + (.initContainers // []))[] | [(.securityContext.privileged // false), .securityContext.allowPrivilegeEscalation, .securityContext.readOnlyRootFilesystem, ((.securityContext.capabilities.add // []) | length), .securityContext.capabilities.drop, .securityContext.runAsUser, [.volumeMounts[]? | [.mountPath, (.readOnly // false)]]]])]' "$handoff_ds")"
if [ "$handoff_privileges" != '[false,false,false,[{"name":"static-pods","hostPath":{"path":"/etc/kubernetes/manifests","type":"Directory"}}],{"node-role.kubernetes.io/control-plane":""},"RuntimeDefault",[[false,false,true,0,["ALL"],0,[["/etc/kubernetes/manifests",false]]]]]' ]; then
  echo "FAIL: $handoff_ds must keep the static pod directory as its only privilege (want the hostPath /etc/kubernetes/manifests alone, control-plane nodes, no host namespaces, root with ALL capabilities dropped, no escalation, read-only root filesystem, RuntimeDefault); got $handoff_privileges" >&2
  fail=1
fi
if [ "$(yq -N '[.rules[] | select(.resources | contains(["nodes"]) | not)] | length' <(yq -N 'select(.kind == "ClusterRole")' lego/operator/config/apiserver-handoff/rbac.yaml))" != 0 ] ||
  [ "$(yq -N 'select(.kind == "ClusterRole") | .rules | map(.verbs) | flatten | unique | join(",")' lego/operator/config/apiserver-handoff/rbac.yaml)" != get ]; then
  echo "FAIL: the apiserver-handoff agent may only get Nodes; it writes nothing to the API" >&2
  fail=1
fi
# Production runs both halves. drain-guard without the agent holds every
# control-plane Machine for --handoff-max-hold and changes nothing; the agent
# without the flag is never asked. Either way the next roll cuts the worker
# kubelets off again.
handoff_selector="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-drain-guard") | .spec.template.spec.containers[].args[] | select(test("^--control-plane-selector="))' <<<"$prod_operator_render")"
handoff_agents="$(yq -N 'select(.kind == "DaemonSet" and .metadata.name == "bex-apiserver-handoff") | .metadata.namespace' <<<"$prod_operator_render")"
if [ "$handoff_selector" != "--control-plane-selector=cluster.x-k8s.io/control-plane" ] || [ "$handoff_agents" != kube-system ]; then
  echo "FAIL: config/prod must run both halves of the control-plane hand-off: drain-guard's --control-plane-selector=cluster.x-k8s.io/control-plane (got '$handoff_selector') and DaemonSet kube-system/bex-apiserver-handoff (got namespace '$handoff_agents')" >&2
  fail=1
fi

# The listener reader (w6/m530) reads every node process's /proc entry, so its
# privilege set is pinned whole: the node's PID namespace and nothing more. No
# host network or IPC, no host path or any volume, no capability added, no
# privilege, no root, no service-account token (pod or ServiceAccount), the
# hardened baseline above, and egress-meter's node set (the nodes that run
# tenant App pods). It is checked on its own render as well as the prod one,
# so it holds before config/default includes it.
echo "==> listener-reader has hostPID as its only privilege"
reader_ds="lego/operator/config/listener-reader/daemonset.yaml"
reader_privileges="$(yq -N -o=json -I=0 '.spec.template.spec | [.hostPID, (.hostNetwork // false), (.hostIPC // false), ((.volumes // []) | length), .automountServiceAccountToken, .securityContext.runAsNonRoot, .securityContext.runAsUser, ([(.containers + (.initContainers // []))[] | [(.securityContext.privileged // false), ((.securityContext.capabilities.add // []) | length), ((.volumeMounts // []) | length), (.securityContext.runAsUser // 65532)]] | unique)]' "$reader_ds")"
if [ "$reader_privileges" != '[true,false,false,0,false,true,65532,[[false,0,0,65532]]]' ]; then
  echo "FAIL: $reader_ds must run with hostPID and no other privilege (want [hostPID true, no hostNetwork/hostIPC, no volume, no token, non-root 65532, no privileged container, no capability, no mount]); got $reader_privileges" >&2
  fail=1
fi
if [ "$(yq -N '.automountServiceAccountToken' lego/operator/config/listener-reader/serviceaccount.yaml)" != "false" ]; then
  echo "FAIL: the listener-reader ServiceAccount must not mount a token" >&2
  fail=1
fi
if grep -rqs "listener-reader" lego/operator/config/rbac deploy/gitops/base/*rbac*.yaml; then
  echo "FAIL: the listener reader calls no API; no Role or binding may name it" >&2
  fail=1
fi
reader_tolerations="$(yq -N -o=json -I=0 '.spec.template.spec.tolerations' "$reader_ds")"
meter_tolerations="$(yq -N -o=json -I=0 '.spec.template.spec.tolerations' lego/operator/config/egress-meter/daemonset.yaml)"
if [ "$reader_tolerations" != "$meter_tolerations" ]; then
  echo "FAIL: the listener reader must run on egress-meter's nodes (every node that runs tenant App pods): tolerations $reader_tolerations, egress-meter $meter_tolerations" >&2
  fail=1
fi
if [ "$(yq -N -o=json -I=0 '[.spec.template.spec.nodeSelector, .spec.template.spec.affinity]' "$reader_ds")" != '[null,null]' ]; then
  echo "FAIL: the listener reader must not narrow its nodes below egress-meter's with a nodeSelector or affinity" >&2
  fail=1
fi
unhardened_reader="$(kubectl kustomize lego/operator/config/listener-reader | yq ea "$platform_hardening_guard" - | sed '/^$/d' | tr '\n' ' ')"
if [ -n "$unhardened_reader" ]; then
  echo "FAIL: the listener reader is below the securityContext hardening baseline (w7/m58): $unhardened_reader" >&2
  fail=1
fi

# Platform CNPG drain-safety guard (w1/m38): the auth/control-plane databases
# must have a standby on another platform node. CNPG performs a planned
# switchover before a drain evicts a primary, but only when a replica exists;
# required anti-affinity makes that replica a real node-failure boundary rather
# than a second pod on the same node. Explicit `primaryUpdateMethod: switchover`
# also keeps later pod-template changes from restarting the primary in place.
echo "==> platform CNPG clusters have HA + required pod anti-affinity"
for db in \
  "deploy/gitops/charts/auth-dbs/kratos-db.yaml:auth:kratos-db" \
  "deploy/gitops/charts/auth-dbs/hydra-db.yaml:auth:hydra-db" \
  "deploy/gitops/charts/auth-dbs/openfga-db.yaml:auth:openfga-db" \
  "deploy/gitops/charts/bex-postgres/cluster.yaml:bex-system:bex-db"; do
  manifest="${db%%:*}"
  identity="${db#*:}"
  namespace="${identity%%:*}"
  name="${identity##*:}"
  actual_identity="$(yq -N '.metadata.namespace + ":" + .metadata.name' "$manifest")"
  instances="$(yq -N '.spec.instances' "$manifest")"
  anti_affinity="$(yq -N '.spec.affinity.podAntiAffinityType' "$manifest")"
  update_method="$(yq -N '.spec.primaryUpdateMethod' "$manifest")"

  if [ "$actual_identity" != "$namespace:$name" ]; then
    echo "FAIL: $manifest declares '$actual_identity', want '$namespace:$name'" >&2
    fail=1
  fi
  if ! [[ "$instances" =~ ^[0-9]+$ ]] || [ "$instances" -lt 2 ]; then
    echo "FAIL: $namespace/$name has spec.instances '$instances', want >=2 for drain-safe failover" >&2
    fail=1
  fi
  if [ "$anti_affinity" != "required" ]; then
    echo "FAIL: $namespace/$name has affinity.podAntiAffinityType '$anti_affinity', want required" >&2
    fail=1
  fi
  if [ "$update_method" != "switchover" ]; then
    echo "FAIL: $namespace/$name has primaryUpdateMethod '$update_method', want switchover" >&2
    fail=1
  fi
done

# The bex-db instance manager lives behind bex-system's default-deny ingress
# policy. Without an explicit cnpg-system peer, the operator cannot extract
# status, create a standby, or coordinate a switchover even when the Cluster
# manifest itself is HA-shaped.
cnpg_bex_ingress="$(yq -N '. | select(.kind == "NetworkPolicy" and .metadata.namespace == "bex-system" and .metadata.name == "allow-cnpg-bex-db-management") | [.spec.podSelector.matchLabels["cnpg.io/cluster"], .spec.ingress[0].from[0].namespaceSelector.matchLabels["kubernetes.io/metadata.name"], .spec.ingress[0].ports[0].protocol, .spec.ingress[0].ports[0].port] | join(":")' deploy/gitops/base/network-policies.yaml | tr -d '\n')"
if [ "$cnpg_bex_ingress" != "bex-db:cnpg-system:TCP:8000" ]; then
  echo "FAIL: bex-db must allow cnpg-system instance management on TCP 8000 only" >&2
  fail=1
fi

# App SSH gateway trust-boundary guard (w2/m39, docs/ADR035-ssh.md): only the
# namespace Role and the per-tenant ClusterRole may grant pods/exec, and they
# grant create (an SPDY exec) and get (a WebSocket exec, w22/036) only. The
# bex-api Role must stay read-only for pods and must never acquire exec: get on
# pods/exec alone is a WebSocket exec.
echo "==> SSH gateway pods/exec isolation"
SSH_RBAC="deploy/gitops/base/bex-ssh-apps-rbac.yaml"
exec_verbs="$(yq -N '. | select(.kind == "Role") | .rules[] | select(.resources[] == "pods/exec") | .verbs | sort | join(",")' "$SSH_RBAC")"
if [ "$exec_verbs" != "create,get" ]; then
  echo "FAIL: SSH gateway pods/exec verbs are '$exec_verbs', want exactly create,get" >&2
  fail=1
fi
tenant_exec_verbs="$(yq -N '. | select(.kind == "ClusterRole" and .metadata.name == "bex-tenant-ssh-gateway") | .rules[] | select(.resources[] == "pods/exec") | .verbs | sort | join(",")' deploy/gitops/base/tenant-namespace-clusterroles.yaml)"
if [ "$tenant_exec_verbs" != "create,get" ]; then
  echo "FAIL: bex-tenant-ssh-gateway pods/exec verbs are '$tenant_exec_verbs', want exactly create,get (get is a WebSocket exec, w22/036)" >&2
  fail=1
fi
if yq -N '. | select(.kind == "Role" or .kind == "ClusterRole") | .rules[]? | .resources[]?' \
    deploy/gitops/base/bex-api-apps-rbac.yaml lego/operator/config/api/rbac.yaml \
    | grep -qx 'pods/exec'; then
  echo "FAIL: bex-api RBAC gained pods/exec — keep exec isolated to the SSH gateway" >&2
  fail=1
fi
ssh_metrics_port="$(yq -N '.spec.ports[] | select(.name == "metrics") | .port' lego/operator/config/ssh/service.yaml)"
if [ "$ssh_metrics_port" != "9090" ] || ! grep -q 'bex-ssh-gateway.bex-system.svc:9090' deploy/gitops/base/prometheus.yaml; then
  echo "FAIL: SSH gateway metrics must remain internal on :9090 and Prometheus-scraped" >&2
  fail=1
fi
if yq -N '. | select(.kind == "Role" or .kind == "ClusterRole") | .rules[]? | .resources[]?' \
    "$SSH_RBAC" | grep -qx 'secrets'; then
  echo "FAIL: SSH gateway RBAC must never grant Secret access" >&2
  fail=1
fi
# ADR043 spread tenant Apps into per-workspace <ws> namespaces, so the gateway
# resolves an incoming srv-<id> to its App + namespace with a CLUSTER-SCOPED App
# List (core.AuthorizeApp / appNamespaceByName) — the same pattern and
# justification as bex-api. The gateway's only other cluster-wide grant is
# list on Nodes: the sandbox credential broker refuses every node address on
# every port (w8-routine/449), as the agent egress proxy does on its ports,
# and list on CiliumNodes: the broker's transparent entry
# binds a connection to a Pod only from the Cilium internal address of the
# Pod's node (w4/m1208). Nothing else: no Secrets (checked above), no
# pods, no pods/exec — the sensitive verbs stay namespaced via the per-tenant
# bex-tenant-ssh-gateway binding and must never widen to cluster scope.
ssh_cluster_role_rules="$(yq -N '. | select(.kind == "ClusterRole") | .rules[] | [.apiGroups | join(","), .resources | join(","), .verbs | sort | join(",")] | join("|")' "$SSH_RBAC" | sed '/^$/d')"
if [ "$ssh_cluster_role_rules" != $'app.bex.co|apps|get,list,watch\n|nodes|list\ncilium.io|ciliumnodes|list' ]; then
  echo "FAIL: SSH gateway ClusterRoles may grant only read-only Apps (get,list,watch), list on Nodes and list on CiliumNodes; got '$ssh_cluster_role_rules'" >&2
  fail=1
fi
# bex-api reads the sandbox storage meter's Zot credentials (w22/m321): exactly
# one Secret, by name, and only `get`. Any widening would let a compromised bex-api
# pod read the registry namespace's other credentials (zot-htpasswd, zot-config).
sandbox_registry_rules="$(yq -N '. | select(.kind == "Role" and .metadata.name == "bex-api-sandbox-registry") | .rules[] | [.apiGroups | join(","), .resources | join(","), (.resourceNames // []) | join(","), .verbs | sort | join(",")] | join("|")' deploy/gitops/base/bex-api-sandbox-registry-rbac.yaml)"
if [ "$sandbox_registry_rules" != '|secrets|bex-sandbox-registry|get' ]; then
  echo "FAIL: bex-api's registry-namespace Role must grant exactly get on the Secret bex-sandbox-registry; got '$sandbox_registry_rules'" >&2
  fail=1
fi
bex_api_ingress_verbs="$(yq -N '. | select(.kind == "Role" and .metadata.name == "bex-api-apps") | .rules[] | select(.apiGroups[] == "networking.k8s.io" and .resources[] == "ingresses") | .verbs | sort | join(",")' deploy/gitops/base/bex-api-apps-rbac.yaml)"
if [ "$bex_api_ingress_verbs" != "get,list" ]; then
  echo "FAIL: bex-api tenant Role needs exactly get,list on Ingresses for exact-router egress accounting; got '$bex_api_ingress_verbs'" >&2
  fail=1
fi
# Guard recovery's exact read-only grants in both the bootstrap/default Role and
# the per-tenant ClusterRole bound into ADR043 workspace namespaces.
for recovery_role_spec in \
  'Role:bex-api-apps:deploy/gitops/base/bex-api-apps-rbac.yaml' \
  'ClusterRole:bex-tenant-api:deploy/gitops/base/tenant-namespace-clusterroles.yaml'; do
  IFS=: read -r recovery_kind recovery_name recovery_file <<<"$recovery_role_spec"
  cnpg_backup_shape="$(yq -N ". | select(.kind == \"$recovery_kind\" and .metadata.name == \"$recovery_name\") | .rules[] | select(.apiGroups[] == \"postgresql.cnpg.io\" and .resources[] == \"backups\") | [(.resources | sort | join(\",\")), (.verbs | sort | join(\",\"))] | join(\"|\")" "$recovery_file" | sed '/^$/d')"
  barman_window_shape="$(yq -N ". | select(.kind == \"$recovery_kind\" and .metadata.name == \"$recovery_name\") | .rules[] | select(.apiGroups[] == \"barmancloud.cnpg.io\" and .resources[] == \"objectstores\") | [(.resources | sort | join(\",\")), (.resourceNames | sort | join(\",\")), (.verbs | sort | join(\",\"))] | join(\"|\")" "$recovery_file" | sed '/^$/d')"
  if [ "$cnpg_backup_shape" != "backups|list" ]; then
    echo "FAIL: $recovery_name needs exactly list on CNPG backups for managed-Postgres recovery; got '$cnpg_backup_shape'" >&2
    fail=1
  fi
  if [ "$barman_window_shape" != "objectstores|bex-tenant-postgres|get" ]; then
    echo "FAIL: $recovery_name needs get on only Barman ObjectStore bex-tenant-postgres; got '$barman_window_shape'" >&2
    fail=1
  fi
done
ssh_cluster_binding="$(kubectl kustomize lego/operator/config/default | yq -N '. | select(.kind == "ClusterRoleBinding") | .subjects[]? | select(.kind == "ServiceAccount" and .name == "bex-ssh-gateway") | .name')"
if [ -n "$ssh_cluster_binding" ]; then
  echo "FAIL: SSH gateway must not have cluster-wide RBAC in its operator deployment overlay (cluster-scoped grants live only in bex-ssh-apps-rbac.yaml, policed above)" >&2
  fail=1
fi
ssh_namespace="$(yq -N '. | select(.kind == "Role") | .metadata.namespace' "$SSH_RBAC")"
ssh_namespaced_rules="$(yq -N '. | select(.kind == "Role") | .rules[] | [.apiGroups | join(","), .resources | join(","), .verbs | sort | join(",")] | join("|")' "$SSH_RBAC")"
if [ "$ssh_namespace" != 'default' ] || [ "$ssh_namespaced_rules" != $'app.bex.co|apps|get,list\n|pods|get,list\n|pods/exec|create,get' ]; then
  echo "FAIL: SSH gateway tenant Role must remain default-only App/pod get/list + pods/exec create,get" >&2
  fail=1
fi
# Traefik reaches 2222 (native SSH) + 8080 (Browser Web Shell); monitoring
# scrapes 9090; sandbox-regime namespaces reach only ADR047/ADR062's source-Pod-
# bound Git/model credential listeners on 8082/8084, the full-tier egress proxy
# on 8085 (w10/m19), and the sandbox credential broker on 8086 (w2/m535) and
# its transparent entry on 8087, which Cilium's Envoy reaches with a group
# sandbox's own identity (w4/m1208).
# Enumerate every port per rule so a stray added port can't slip past a
# ports[0]-only check.
ssh_ingress="$(yq -N '.spec.ingress[] | [(.from[0].namespaceSelector.matchLabels."kubernetes.io/metadata.name" // .from[0].namespaceSelector.matchLabels."app.bex.co/regime"), (.ports | map(.port | tostring) | join(","))] | join(":")' lego/operator/config/ssh/networkpolicy.yaml)"
if [ "$ssh_ingress" != $'traefik:2222,8080\nmonitoring:9090\nsandbox:8082,8084,8085,8086,8087' ]; then
  echo "FAIL: SSH gateway ingress must remain Traefik SSH+shell + monitoring metrics + sandbox Git/model credential + egress-proxy + sandbox-broker hops only" >&2
  fail=1
fi
ssh_rendered="$(kubectl kustomize lego/operator/config/default)"
ssh_service_name="$(yq -N 'select(.kind == "Service" and .metadata.name == "bex-ssh-gateway") | .metadata.name' <<<"$ssh_rendered")"
ssh_route_service="$(yq -N 'select(.kind == "IngressRouteTCP" and .metadata.name == "bex-ssh-gateway") | .spec.routes[0].services[0].name' <<<"$ssh_rendered")"
if [ -z "$ssh_service_name" ] || [ "$ssh_route_service" != "$ssh_service_name" ]; then
  echo "FAIL: rendered SSH TCP route targets '$ssh_route_service', want rendered Service '$ssh_service_name'" >&2
  fail=1
fi
ssh_prod_values="deploy/gitops/overlays/prod/values/traefik.values.yaml"
ssh_prod_port="$(yq -N '[.ports.ssh.port, .ports.ssh.exposedPort, .ports.ssh.expose.default, .ports.ssh.protocol] | join(":")' "$ssh_prod_values")"
if [ "$ssh_prod_port" != '2222:22:true:TCP' ]; then
  echo "FAIL: production Traefik SSH port must expose TCP/22 to container entrypoint 2222; got '$ssh_prod_port'" >&2
  fail=1
fi

# Platform-side tenant-isolation lockdown shape (w6/m6 t004, docs/ADR022-tenant-isolation.md
# §platform-side). Each platform namespace must carry a default-deny-ingress
# NetworkPolicy (empty podSelector + policyTypes [Ingress]) and none may name the
# tenant apps namespace ("default") in an allow-list. This is the cluster-less,
# CI-runnable twin of the live reachability matrix in verify-tenant-isolation.sh —
# a regression here fails CI, not at a live penetration.
# Caveat: the namespace set below is hardcoded, so a NEW platform namespace added
# without a deny-tenant-ingress policy is not caught — extend the list when one is added.
POL="deploy/gitops/base/network-policies.yaml"
if [ -f "$POL" ]; then
  echo "==> $POL lockdown shape"
  # One row per deny-tenant-ingress policy: "<ns>:<podSelectorLen>:<policyTypes>".
  # Four invariants checked over this single pass, then the allow-list peer check
  # (a different query shape) as a second pass.
  rows="$(yq -N '. | select(.kind=="NetworkPolicy" and .metadata.name=="deny-tenant-ingress") | .metadata.namespace + ":" + ((.spec.podSelector | length) | tostring) + ":" + (.spec.policyTypes | join(","))' "$POL")"
  for ns in bex-system bex-registry secrets monitoring; do
    echo "$rows" | grep -q "^${ns}:" || { echo "FAIL: $ns has no deny-tenant-ingress NetworkPolicy" >&2; fail=1; }
  done
  # Two exclusions, in bex-system only:
  # 1. listener-reader (w6/m530) answers the operator alone under its own Ingress
  #    NetworkPolicy;
  # 2. image-pull-proxy (w4/m717) answers only nodes, the operator, and bex-api
  #    on TCP 3128 under CiliumNetworkPolicy image-pull-proxy-ingress.
  # Policies add up, so deny-tenant-ingress must not select either, and any
  # other selector — or either component's own isolation policy drifting — is a
  # regression.
  reader_policy="lego/operator/config/listener-reader/networkpolicy.yaml"
  proxy_cnp_file="deploy/gitops/base/tenant-node-egress.yaml"
  bex_system_exclusions='{"matchExpressions":[{"key":"app.bex.co/component","operator":"NotIn","values":["listener-reader","image-pull-proxy"]}]}'
  bex_system_selector="$(yq -N -o=json -I=0 '. | select(.kind=="NetworkPolicy" and .metadata.name=="deny-tenant-ingress" and .metadata.namespace=="bex-system") | .spec.podSelector' "$POL")"
  reader_isolation="$(yq -N -o=json -I=0 '[.spec.podSelector, .spec.policyTypes, .spec.ingress]' "$reader_policy")"
  proxy_ingress_isolation="$(yq -N -o=json -I=0 '. | select(.kind=="CiliumNetworkPolicy" and .metadata.name=="image-pull-proxy-ingress" and .metadata.namespace=="bex-system") | .spec.endpointSelector.matchLabels["app.bex.co/component"]' "$proxy_cnp_file")"
  if [ "$bex_system_selector" = "$bex_system_exclusions" ]; then
    if [ "$reader_isolation" != '[{"matchLabels":{"app.bex.co/component":"listener-reader"}},["Ingress"],[{"from":[{"podSelector":{"matchLabels":{"control-plane":"controller-manager"}}}],"ports":[{"protocol":"TCP","port":9097}]}]]' ]; then
      echo "FAIL: bex-system's deny-tenant-ingress leaves the listener reader out, but $reader_policy does not isolate it to the operator on TCP 9097: $reader_isolation" >&2
      fail=1
    fi
    if [ "$proxy_ingress_isolation" != '"image-pull-proxy"' ]; then
      echo "FAIL: bex-system's deny-tenant-ingress leaves image-pull-proxy out, but $proxy_cnp_file has no image-pull-proxy-ingress CiliumNetworkPolicy selecting it" >&2
      fail=1
    fi
    rows="$(echo "$rows" | sed 's/^bex-system:1:/bex-system:0:/')"
  fi
  # empty podSelector (default-deny all pods) — non-zero lengths are a regression.
  # awk (not grep) for field-2 comparison: BSD grep -E mishandles the [^:]+ form.
  bad="$(echo "$rows" | awk -F: '$2 != 0' || true)"
  [ -z "$bad" ] || { echo "FAIL: non-empty podSelector (must default-deny ALL pods): $bad" >&2; fail=1; }
  # policyTypes must include Ingress
  bad="$(echo "$rows" | grep -v Ingress || true)"
  [ -z "$bad" ] || { echo "FAIL: missing Ingress in policyTypes: $bad" >&2; fail=1; }
  # no allow-list peer may name the tenant apps namespace (bex-registry's build-pod
  # exception uses a podSelector gate, not a bare namespace allow, so it stays clean)
  cnt="$(yq -N '. | select(.kind=="NetworkPolicy") | .spec.ingress[].from[]? | .namespaceSelector.matchLabels["kubernetes.io/metadata.name"]' "$POL" | grep -cx default || true)"
  [ "$cnt" -eq 0 ] || { echo "FAIL: a platform NetworkPolicy allow-lists the tenant apps namespace (default)" >&2; fail=1; }
fi

# RBAC least-privilege guard (w7/m7, docs/ADR028-security-review.md): the operator
# (bex-manager-role) and bex-api (bex-api-role) must NOT grant cluster-wide secrets
# read. Secrets access is scoped to the apps namespace via namespace-scoped Roles in
# deploy/gitops/base/*-apps-rbac.yaml. A regression that re-broadens either
# ClusterRole to include "secrets" get/list/watch/* fails CI before it can merge.
# Checks the source ClusterRole files directly (no kustomize needed — the prefixed
# names in the rendered output cannot add rules not present in the source).
for rbac_file in lego/operator/config/rbac/role.yaml lego/operator/config/api/rbac.yaml; do
  if yq -N '. | select(.kind=="ClusterRole") | .rules[]? | select(.resources[]? == "secrets") | .verbs[]?' "$rbac_file" 2>/dev/null \
      | grep -qE '^(get|list|watch|\*)$'; then
    echo "FAIL: $rbac_file ClusterRole grants cluster-wide secrets read — scope to a namespace Role in deploy/gitops/base/*-apps-rbac.yaml" >&2
    fail=1
  fi
done

# Render the operator chart: its upgrade policy protects single-instance tenant
# databases, and bex's build must reach the actual Deployment image.
echo "==> CNPG operator image (bex's build) and in-place instance-manager upgrades"
cnpg_archive=$(bash scripts/ops/helm-artifact.sh pull cloudnative-pg "$tmp/cnpg")
yq -r '.spec.source.helm.values' deploy/gitops/base/cnpg-operator.yaml >"$tmp/cnpg-values.yaml"
helm template cnpg-operator "$cnpg_archive" -n cnpg-system -f "$tmp/cnpg-values.yaml" >"$tmp/cnpg-render.yaml"
cnpg_image=$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[0].image' "$tmp/cnpg-render.yaml")
scalar cnpg_image "$cnpg_image"
# bex's build of 1.30.1 (deploy/cnpg-operator, w21/m606, w3/m724, w8/m110,
# w22/m1199, w1/m1202): patch 0001 keeps an owner's pgaudit across restarts, patch 0002
# updates installed extensions with ALTER EXTENSION ... UPDATE after major
# upgrades, patch 0003 restores pg_ivm's views after them, patch 0004 reads
# each Cluster's RoleBinding and primary Lease before creating them, and patch
# 0006 ends a standby's WAL receiver whose primary's node is gone. The operator
# image also runs in every Postgres pod, so the env var that names it must match.
cnpg_bex_image='ghcr.io/bex-co/bex-operator:cnpg-1.30.1-bex.8-c0f4d90f8a688210a1825f27fb12257c98315ffa@sha256:599b4d71c430c4a43f31f35e11ef6d123e4ff9b8d93ef3c47b16ac6e3894525f'
[ "$cnpg_image" = "$cnpg_bex_image" ] \
  || { echo "FAIL: the rendered CNPG Deployment runs $cnpg_image, not bex's build $cnpg_bex_image (w21/m606)" >&2; fail=1; }
cnpg_operator_image_name=$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[0].env[] | select(.name == "OPERATOR_IMAGE_NAME") | .value' "$tmp/cnpg-render.yaml")
[ "$cnpg_operator_image_name" = "$cnpg_bex_image" ] \
  || { echo "FAIL: CNPG's OPERATOR_IMAGE_NAME is $cnpg_operator_image_name, not bex's build $cnpg_bex_image (w21/m606)" >&2; fail=1; }
yq -e 'select(.kind == "ConfigMap" and .metadata.name == "cnpg-controller-manager-config") | .data.ENABLE_INSTANCE_MANAGER_INPLACE_UPDATES == "true"' "$tmp/cnpg-render.yaml" >/dev/null \
  || { echo "FAIL: CNPG operator upgrades must enable in-place instance-manager updates" >&2; fail=1; }

# Zot registry auth guard (w7/m8, docs/ADR022-tenant-isolation.md § Registry access
# control): the in-cluster registry must deny anonymous access — unauthenticated
# catalog/pull/push from a tenant build pod is a cross-tenant hole. Asserts the
# committed Application values carry the auth machinery (a pinned chart, a mounted
# custom config with htpasswd auth + accessControl whose defaultPolicy is empty —
# anonymous denied). Auth checks use zot.yaml's source values; the rendered
# StatefulSet also pins the GC fix. A regression that drops
# auth, widens the anonymous policy, or unpins the chart fails CI.
ZOT="deploy/gitops/base/zot.yaml"
if [ -f "$ZOT" ]; then
  echo "==> $ZOT registry-auth shape"
  # Chart pinned to the repository-reviewed OCI manifest digest.
  rev="$(yq '.spec.source.targetRevision' "$ZOT")"
  [ "$rev" = "$(awk -F '|' '$1 == "zot" { print $5 }' deploy/helm-artifacts.lock)" ] \
    || { echo "FAIL: zot targetRevision is '$rev' — require the reviewed OCI digest" >&2; fail=1; }
  vals="$(yq '.spec.source.helm.values' "$ZOT")"
  zot_archive=$(bash scripts/ops/helm-artifact.sh pull zot "$tmp/zot")
  printf '%s\n' "$vals" >"$tmp/zot-values.yaml"
  helm template zot "$zot_archive" -n bex-registry -f "$tmp/zot-values.yaml" >"$tmp/zot-render.yaml"
  zot_image=$(yq -N 'select(.kind == "StatefulSet") | .spec.template.spec.containers[0].image' "$tmp/zot-render.yaml")
  scalar zot_image "$zot_image"
  [ "$zot_image" = 'ghcr.io/project-zot/zot:v2.1.22@sha256:96cda11459ce6f8c60da3b03f03e9f67fd11b3ae2d82c4c04c92b3c608996080' ] \
    || { echo "FAIL: Zot missing-metadata GC fix is not pinned in the rendered StatefulSet: $zot_image" >&2; fail=1; }
  # Per-App pull credentials (w7/m36): the operator manages the full Zot config via
  # the zot-config Secret, so mountConfig must be false (chart must not override it).
  echo "$vals" | yq -e '.mountConfig == false' >/dev/null \
    || { echo "FAIL: zot mountConfig must be false (operator manages config via zot-config Secret, w7/m36)" >&2; fail=1; }
  # Both externalSecrets (zot-config and zot-htpasswd) must be present.
  grep -q 'zot-config' <<<"$vals" \
    || { echo "FAIL: zot externalSecrets must reference zot-config Secret (operator-managed config, w7/m36)" >&2; fail=1; }
  grep -q 'zot-htpasswd' <<<"$vals" \
    || { echo "FAIL: zot externalSecrets must reference zot-htpasswd Secret" >&2; fail=1; }
  # Production sizing contract: enough disk for concurrent large uploads and
  # explicit compute requests so the registry is not admitted as BestEffort.
  echo "$vals" | yq -e '.pvc.storage == "200Gi"' >/dev/null \
    || { echo "FAIL: zot PVC must be 200Gi (ADR130 D4)" >&2; fail=1; }
  echo "$vals" | yq -e '.resources.requests.cpu == "500m" and .resources.requests.memory == "1Gi"' >/dev/null \
    || { echo "FAIL: zot resource requests must be cpu=500m memory=1Gi" >&2; fail=1; }
  echo "$vals" | yq -e '.resources.limits.cpu == "2" and .resources.limits.memory == "4Gi"' >/dev/null \
    || { echo "FAIL: zot resource limits must be cpu=2 memory=4Gi" >&2; fail=1; }
  # The bex-puller shared credential must NOT appear in the Zot chart values —
  # it is absent from the operator-managed per-App scheme (ADR022:204 closed).
  if grep -q 'bex-puller' <<<"$vals"; then
    echo "FAIL: zot values must not reference bex-puller (shared credential removed in w7/m36)" >&2; fail=1
  fi
  # Kubernetes defaults apiVersion/kind on StatefulSet PVC templates. Once Argo
  # removes the ignored immutable storage request, it also has to ignore the
  # whole requests map or the resulting empty-map shape self-heals forever.
  zot_ignores="$(yq -r '.spec.ignoreDifferences[] | select(.group == "apps" and .kind == "StatefulSet" and .name == "zot") | .jsonPointers[]' "$ZOT")"
  for pointer in \
    /spec/volumeClaimTemplates/0/apiVersion \
    /spec/volumeClaimTemplates/0/kind \
    /spec/volumeClaimTemplates/0/spec/resources/requests; do
    grep -qxF "$pointer" <<<"$zot_ignores" \
      || { echo "FAIL: zot ignoreDifferences is missing $pointer (prevents StatefulSet PVC normalization drift)" >&2; fail=1; }
  done
fi

# For each multi-source base Application with vendored values (kratos, hydra,
# openfga, openbao, traefik, ...): authenticate the locked chart once, then
# render it with the base values alone and with each overlay's values layered on
# top (the same order Argo's valueFiles use — later wins). Globs every overlay
# dir, so a prod-only layer (e.g. openbao's server.ha.replicas: 3 or traefik's
# LoadBalancer) is rendered here, not first in prod. Namespace comes from the
# Application itself so this generalizes across components in different namespaces
# (auth vs secrets vs traefik).
declare -A chart_archives
for chart in kratos hydra openfga openbao traefik; do
  app="deploy/gitops/base/$chart.yaml"
  ns="$(yq '.spec.destination.namespace' "$app")"
  chart_archives[$chart]=$(bash scripts/ops/helm-artifact.sh pull "$chart" "$tmp/$chart") \
    || { echo "FAIL: cannot authenticate locked $chart chart" >&2; fail=1; continue; }
  layerings=("deploy/gitops/base/values/$chart.values.yaml")
  for ov in deploy/gitops/overlays/*/values/$chart.values.yaml; do
    [ -f "$ov" ] && layerings+=("deploy/gitops/base/values/$chart.values.yaml -f $ov")
  done
  for values in "${layerings[@]}"; do
    echo "==> helm template locked $chart -n $ns -f $values"
    # shellcheck disable=SC2086 — $values intentionally splits into -f args
    helm template "$chart" "${chart_archives[$chart]}" -n "$ns" -f $values >/dev/null \
      || { echo "FAIL: $chart values do not render against its locked chart" >&2; fail=1; }
  done
done

# The platform databases can fail over only if the services above them remain
# reachable. Render the production layers and pin every synchronous request-path
# Deployment to two node-separated replicas plus a one-available PDB. This also
# proves the production-only bex-api overlay renders without making the one-node
# local CAPD cluster permanently Progressing.
echo "==> production auth/control-plane request path is drain-safe"
helm template hydra "${chart_archives[hydra]}" -n auth \
  -f deploy/gitops/base/values/hydra.values.yaml \
  -f deploy/gitops/overlays/prod/values/hydra.values.yaml >"$tmp/hydra-prod.yaml"
helm template kratos "${chart_archives[kratos]}" -n auth \
  -f deploy/gitops/base/values/kratos.values.yaml \
  -f deploy/gitops/overlays/prod/values/kratos.values.yaml >"$tmp/kratos-prod.yaml"
helm template openfga "${chart_archives[openfga]}" -n auth \
  -f deploy/gitops/base/values/openfga.values.yaml \
  -f deploy/gitops/overlays/prod/values/openfga.values.yaml >"$tmp/openfga-prod.yaml"
helm template traefik "${chart_archives[traefik]}" -n traefik \
  -f deploy/gitops/base/values/traefik.values.yaml >"$tmp/traefik-base.yaml"
helm template traefik "${chart_archives[traefik]}" -n traefik \
  -f deploy/gitops/base/values/traefik.values.yaml \
  -f deploy/gitops/overlays/prod/values/traefik.values.yaml >"$tmp/traefik-prod.yaml"
kubectl kustomize deploy/gitops/overlays/prod >"$tmp/prod-apps.yaml"
kubectl kustomize lego/operator/config/prod >"$tmp/bex-operator-prod.yaml"
kubectl kustomize dashboard/deploy >"$tmp/dashboard.yaml"

# bex's Hydra build (deploy/hydra, w4/m743): stock v26.2.0 never matches
# Claude Code's http://localhost:<random>/callback, so production's Hydra and
# its migration Job must both run the patched image, by digest.
echo "==> Hydra runs bex's build (localhost loopback redirects on any port)"
hydra_bex_image='ghcr.io/bex-co/bex-operator:hydra-26.2.0-bex.1-3acf471395cfadc0467932fbef47e9b326800fe5@sha256:1192c4716e185266d23065615cb0ffb65b347b00516bcf3746c0b93c1695bcee'
hydra_images="$(yq -N 'select(.kind == "Deployment" or .kind == "Job") | .spec.template.spec | [(.containers // [])[], (.initContainers // [])[]] | .[] | .image' "$tmp/hydra-prod.yaml" | sort -u)"
if [ "$hydra_images" != "$hydra_bex_image" ]; then
  echo "FAIL: production Hydra runs '$hydra_images', not bex's build $hydra_bex_image (w4/m743)" >&2
  fail=1
fi

# A Render-CLI login saves oauth.bex.co, the device grant's verification
# origin, as its dashboard origin. Hydra's Ingress sends every link built on it
# to the dashboard with the path and query kept, and keeps every OAuth/OIDC
# route (w8/089, w32/054). Bash's ERE reads this expression as Go's RE2 does
# (bracket literals, alternation, both anchors), so a match here expands
# exactly as Traefik's ReplaceAllString does.
echo "==> oauth.bex.co sends CLI dashboard links to the dashboard, and OAuth routes to Hydra"
hydra_middlewares="$(yq -N 'select(.kind == "Ingress") | .metadata.annotations."traefik.ingress.kubernetes.io/router.middlewares"' "$tmp/hydra-prod.yaml")"
if [ "$hydra_middlewares" != auth-cli-dashboard-redirect@kubernetescrd ]; then
  echo "FAIL: Hydra's public Ingress must run auth-cli-dashboard-redirect@kubernetescrd (got '$hydra_middlewares')" >&2
  fail=1
fi
cli_links=deploy/gitops/charts/cli-dashboard-links/middleware.yaml
cli_link_regex="$(yq -N '.spec.redirectRegex.regex' "$cli_links")"
cli_link_replacement="$(yq -N '.spec.redirectRegex.replacement' "$cli_links")"
scalar cli_link_regex "$cli_link_regex" || fail=1
scalar cli_link_replacement "$cli_link_replacement" || fail=1
# <request URL> <redirect target, or - for Hydra>
while read -r from want; do
  got=-
  if [[ "$from" =~ $cli_link_regex ]]; then
    got="$cli_link_replacement"
    for i in 1 2 3 4 5 6 7 8 9; do
      got="${got//"\${$i}"/"${BASH_REMATCH[$i]:-}"}"
    done
  fi
  if [ "$got" != "$want" ]; then
    echo "FAIL: cli-dashboard-redirect sends $from to '$got', want '$want'" >&2
    fail=1
  fi
done <<'EOF'
https://oauth.bex.co/web/srv-dbkq3hdhhjfs73eiahe0 https://dashboard.bex.co/web/srv-dbkq3hdhhjfs73eiahe0
https://oauth.bex.co/worker/srv-a https://dashboard.bex.co/worker/srv-a
https://oauth.bex.co/pserv/srv-a https://dashboard.bex.co/pserv/srv-a
https://oauth.bex.co/static/srv-a https://dashboard.bex.co/static/srv-a
https://oauth.bex.co/cron/srv-a/deploys/dep-b https://dashboard.bex.co/cron/srv-a/deploys/dep-b
https://oauth.bex.co/d/dpg-a https://dashboard.bex.co/d/dpg-a
https://oauth.bex.co/r/red-a?x=1&y=2 https://dashboard.bex.co/r/red-a?x=1&y=2
https://oauth.bex.co/agents/ags-dbvt0b1bgjqs73fpzzzz https://dashboard.bex.co/agents/ags-dbvt0b1bgjqs73fpzzzz
https://oauth.bex.co/agents/ags-a?x=1 https://dashboard.bex.co/agents/ags-a?x=1
https://oauth.bex.co/settings https://dashboard.bex.co/settings
https://oauth.bex.co/settings?x=1 https://dashboard.bex.co/settings?x=1
https://oauth.bex.co/.well-known/openid-configuration -
https://oauth.bex.co/.well-known/jwks.json -
https://oauth.bex.co/oauth2/auth?client_id=a&redirect_uri=https://dashboard.bex.co/settings -
https://oauth.bex.co/oauth2/device/auth -
https://oauth.bex.co/oauth2/device/verify?user_code=a -
https://oauth.bex.co/oauth2/token -
https://oauth.bex.co/oauth2/revoke -
https://oauth.bex.co/oauth2/sessions/logout -
https://oauth.bex.co/userinfo -
https://oauth.bex.co/health/ready -
https://oauth.bex.co/web/ -
https://oauth.bex.co/agents -
https://oauth.bex.co/settingsx -
https://oauth.bex.co.example/settings -
EOF

# Traefik loads its local plugin only at startup, so plugin code reaches the
# edge only when the pods roll. The plugin ConfigMap's name carries a hash of
# its files and Traefik mounts it by that exact name, so a code change rolls
# the pods — unless the mounted name is stale, which would keep serving the
# superseded (unpruned) ConfigMap's code forever (w4/m164).
echo "==> Traefik mounts the current ConfigMap of every local plugin"
# Each generated ConfigMap is "<volume>-<hash>"; Traefik mounts it under the
# volume of the same base name (WebSocket/arrival meter, client-identity
# sanitizer w8/m123, the S3 route's metadata-name case w21/113).
plugin_cms="$(kubectl kustomize deploy/gitops/charts/traefik-plugins | yq -N 'select(.kind == "ConfigMap") | .metadata.name')"
for want in bex-websocket-egress-plugin bex-client-ip-headers-plugin bex-s3-metadata-case-plugin; do
  if ! grep -qE "^$want-[a-z0-9]+$" <<<"$plugin_cms"; then
    echo "FAIL: charts/traefik-plugins generates no $want ConfigMap" >&2
    fail=1
  fi
done
for plugin_cm in $plugin_cms; do
  volume="${plugin_cm%-*}"
  for render in base prod; do
    mounted="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.volumes[] | select(.name == "'"$volume"'") | .configMap.name' "$tmp/traefik-$render.yaml")"
    scalar mounted "$mounted" || fail=1
    if [ "$mounted" != "$plugin_cm" ]; then
      echo "FAIL: $render Traefik mounts ConfigMap '$mounted' for $volume but charts/traefik-plugins generates '$plugin_cm' — set that name in deploy/gitops/base/values/traefik.values.yaml so the edge loads the new plugin code" >&2
      fail=1
    fi
  done
done

# The client-identity sanitizer must front every request on the tenant HTTP
# entrypoints, its Middleware must ship in the Traefik release (whose CRDs it
# needs), and its Cloudflare ranges must equal core's proxied-host detector's
# (w8/m123). Ahead of it, bex-edge-headers names the edge "cloudflare" in every
# answer's Server header, as Render's edge does (w4/m687).
echo "==> Traefik entrypoints sanitize client-identity headers"
for render in base prod; do
  # Captured first: grep -q closing the pipe early would fail yq under pipefail.
  traefik_args="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "traefik") | .args[]' "$tmp/traefik-$render.yaml")"
  for ep in web websecure; do
    # Check the rendered chart, including prod deep-merges: an ignored/moved
    # values key must not restore Traefik's 60-second whole-body read deadline.
    if ! grep -qxF -- "--entryPoints.$ep.transport.respondingTimeouts.readTimeout=6000s" <<<"$traefik_args"; then
      echo "FAIL: $render Traefik entrypoint $ep must allow 6000s to read request headers/body (w8/207)" >&2
      fail=1
    fi
    if ! grep -qxF -- "--entryPoints.$ep.http.middlewares=traefik-bex-edge-headers@kubernetescrd,traefik-bex-client-ip-headers@kubernetescrd" <<<"$traefik_args"; then
      echo "FAIL: $render Traefik entrypoint $ep does not run traefik-bex-edge-headers@kubernetescrd then traefik-bex-client-ip-headers@kubernetescrd first" >&2
      fail=1
    fi
    # w8/402: a caller's X-Forwarded-For reaches the app with the client
    # appended, as on Render; the sanitizer rewrites every other forwarded header.
    if ! grep -qxF -- "--entryPoints.$ep.forwardedHeaders.insecure" <<<"$traefik_args"; then
      echo "FAIL: $render Traefik entrypoint $ep must keep a caller's X-Forwarded-For (forwardedHeaders.insecure, w8/402)" >&2
      fail=1
    fi
  done
  sanitizer="$(yq -N 'select(.kind == "Middleware" and .metadata.name == "bex-client-ip-headers" and .metadata.namespace == "traefik") | .spec.plugin | keys | .[]' "$tmp/traefik-$render.yaml")"
  if [ "$sanitizer" != bexClientIPHeaders ]; then
    echo "FAIL: $render Traefik release lacks the traefik/bex-client-ip-headers Middleware using plugin bexClientIPHeaders (got '$sanitizer')" >&2
    fail=1
  fi
  colo="$(yq -N 'select(.kind == "Middleware" and .metadata.name == "bex-client-ip-headers" and .metadata.namespace == "traefik") | .spec.plugin.bexClientIPHeaders.colo' "$tmp/traefik-$render.yaml")"
  if ! grep -qxE '[A-Z]{3}' <<<"$colo"; then
    echo "FAIL: $render Traefik's bex-client-ip-headers Middleware must name the three-letter colo every CF-Ray ends with (got '$colo')" >&2
    fail=1
  fi
  edge_headers="$(yq -N -o=json -I=0 'select(.kind == "Middleware" and .metadata.name == "bex-edge-headers" and .metadata.namespace == "traefik") | .spec' "$tmp/traefik-$render.yaml")"
  if [ "$edge_headers" != '{"headers":{"customResponseHeaders":{"Server":"cloudflare"}}}' ]; then
    echo "FAIL: $render Traefik release lacks the traefik/bex-edge-headers Middleware that sets Server: cloudflare and nothing else (got '$edge_headers')" >&2
    fail=1
  fi
done
cidrs() { grep -oE '"[0-9a-f.:]+/[0-9]+"' "$1" | tr -d '"' | sort; }
if ! diff <(cidrs lego/backend/internal/core/proxiedhosts.go) <(cidrs deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go) >/dev/null; then
  echo "FAIL: the client-identity plugin's Cloudflare ranges differ from lego/backend/internal/core/proxiedhosts.go's cloudflareRanges — update both together" >&2
  fail=1
fi
# The plugin's staticSite instance marks a request with no Accept-Encoding for
# the static server (w8/363); a renamed marker on one side alone would leave
# every icon's header-less GET on the decoded gzip body.
marker() { grep -oE '^const noAcceptEncodingHeader = "[^"]+"' "$1"; }
if [ -z "$(marker lego/operator/internal/staticserver/encoding.go)" ] ||
  [ "$(marker lego/operator/internal/staticserver/encoding.go)" != "$(marker deploy/gitops/charts/traefik-plugins/clientipheaders/clientipheaders.go)" ]; then
  echo "FAIL: the client-identity plugin's noAcceptEncodingHeader differs from lego/operator/internal/staticserver/encoding.go's — update both together" >&2
  fail=1
fi

# The single hostNetwork edge (base) owns its node's :80/:443, so a surge pod
# could never bind them and a rolling update would stall with the old pod
# still serving; it must Recreate. Behind the prod LB the edge rolls one pod at
# a time. The chart reads only the top-level updateStrategy (w4/338).
echo "==> Traefik update strategy: Recreate on the hostNetwork edge, rolling behind the LB"
for render in base=Recreate:: prod=RollingUpdate:0:1; do
  strategy="$(yq -N 'select(.kind == "Deployment") | [.spec.strategy.type, .spec.strategy.rollingUpdate.maxUnavailable, .spec.strategy.rollingUpdate.maxSurge] | join(":")' "$tmp/traefik-${render%%=*}.yaml" | tr -d '\n')"
  if [ "$strategy" != "${render#*=}" ]; then
    echo "FAIL: ${render%%=*} Traefik Deployment strategy is '$strategy', want '${render#*=}' (set updateStrategy, not deployment.strategy)" >&2
    fail=1
  fi
done

# w6/164: a Traefik roll gives open native SSH sessions Render's hour, its
# second new pod does not wait that hour behind a draining one, and Prometheus
# does not scrape the draining pod (scripts/edge-ssh-drain-validate.sh).
echo "==> a Traefik roll drains native SSH for an hour without stalling or failing egress windows (w6/164)"
TRAEFIK_BASE_RENDER="$tmp/traefik-base.yaml" TRAEFIK_PROD_RENDER="$tmp/traefik-prod.yaml" \
  bash scripts/edge-ssh-drain-validate.sh || fail=1

check_fixed_edge_nodeport() {
  local label="$1" manifest="$2" service="$3" port_name="$4" expected="$5"
  local service_type traffic_policy node_port lb_name
  service_type="$(yq -N "select(.kind == \"Service\" and .metadata.name == \"$service\") | .spec.type" "$manifest" | tr -d '\n')"
  traffic_policy="$(yq -N "select(.kind == \"Service\" and .metadata.name == \"$service\") | .spec.externalTrafficPolicy" "$manifest" | tr -d '\n')"
  node_port="$(yq -N "select(.kind == \"Service\" and .metadata.name == \"$service\") | .spec.ports[] | select(.name == \"$port_name\") | .nodePort" "$manifest" | tr -d '\n')"
  lb_name="$(yq -N "select(.kind == \"Service\" and .metadata.name == \"$service\") | .metadata.annotations.\"load-balancer.hetzner.cloud/name\"" "$manifest" | tr -d '\n')"
  if [ "$service_type" != NodePort ] || [ "$traffic_policy" != Local ] || [ "$node_port" != "$expected" ] || { [ -n "$lb_name" ] && [ "$lb_name" != null ]; }; then
    echo "FAIL: $label must render NodePort $expected with externalTrafficPolicy=Local and no hcloud LB adoption annotation (got type=$service_type policy=$traffic_policy nodePort=$node_port annotation=$lb_name)" >&2
    fail=1
  fi
}

echo "==> production edge Services expose fixed local-policy NodePorts"
check_fixed_edge_nodeport Traefik-SSH "$tmp/traefik-prod.yaml" traefik ssh 32207
check_fixed_edge_nodeport Traefik-HTTP "$tmp/traefik-prod.yaml" traefik web 31218
check_fixed_edge_nodeport Traefik-HTTPS "$tmp/traefik-prod.yaml" traefik websecure 31976
check_fixed_edge_nodeport PostgreSQL-proxy "$tmp/bex-operator-prod.yaml" bex-pg-sni-proxy-public postgres 31056
check_fixed_edge_nodeport Valkey-proxy "$tmp/bex-operator-prod.yaml" bex-kv-sni-proxy-public valkey 31892

echo "==> production raw-TCP edge proxies are admitted through default-deny"
for proxy in pg-sni-proxy kv-sni-proxy; do
  selected="$(yq -N "select(.kind == \"NetworkPolicy\" and .metadata.name == \"allow-production-edge-proxies\") | .spec.podSelector.matchExpressions[] | select(.key == \"app.bex.co/component\" and .operator == \"In\") | .values[] | select(. == \"$proxy\")" "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
  if [ "$selected" != "$proxy" ]; then
    echo "FAIL: production edge NetworkPolicy does not select $proxy" >&2
    fail=1
  fi
done
echo "==> datastore proxies trust only the fixed Terraform load balancer address"
for proxy in pg-sni-proxy kv-sni-proxy; do
  trusted_proxy_cidrs="$(yq -N "select(.kind == \"DaemonSet\" and .metadata.name == \"bex-$proxy\") | .spec.template.spec.containers[] | select(.name == \"$proxy\") | .env[] | select(.name == \"BEX_PROXY_PROTOCOL_TRUSTED_CIDRS\") | .value" "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
  if [ "$trusted_proxy_cidrs" != 10.10.0.7/32 ]; then
    echo "FAIL: $proxy trusts '$trusted_proxy_cidrs' for PROXY protocol, want only 10.10.0.7/32" >&2
    fail=1
  fi
done
# w6/m515: each node's new SNI pod is Ready before the old one gets SIGTERM,
# the old one keeps accepting for a preStop pause while its endpoint leaves the
# nodes' service rules, and then drains within its grace period. A hostPort
# would keep the new pod off the node until the old one had gone, and a grace
# period at or below the pause plus the drain would SIGKILL the streams it is
# meant to finish. After the drain the process waits up to 35 s for a scrape of
# its last streams' bytes (sniproxy.FinalScrapeWait, w6/151), so the grace
# period covers that too.
echo "==> SNI proxy DaemonSets surge and drain within their grace period (w6/m515)"
for proxy_drain in pg-sni-proxy:BEX_PROXY_DRAIN_SECONDS kv-sni-proxy:BEX_KV_PROXY_DRAIN_SECONDS; do
  proxy="${proxy_drain%%:*}" drain_var="${proxy_drain#*:}"
  daemonset="select(.kind == \"DaemonSet\" and .metadata.name == \"bex-$proxy\")"
  surge="$(yq -N "$daemonset | .spec.updateStrategy | [.type, .rollingUpdate.maxSurge, .rollingUpdate.maxUnavailable] | join(\",\")" "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
  host_ports="$(yq -N "$daemonset | .spec.template.spec.containers[].ports[] | select(.hostPort != null) | .hostPort" "$tmp/bex-operator-prod.yaml" | paste -sd, -)"
  drain="$(yq -N "$daemonset | .spec.template.spec.containers[] | select(.name == \"$proxy\") | .env[] | select(.name == \"$drain_var\") | .value" "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
  grace="$(yq -N "$daemonset | .spec.template.spec.terminationGracePeriodSeconds" "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
  pause="$(yq -N "$daemonset | .spec.template.spec.containers[] | select(.name == \"$proxy\") | .lifecycle.preStop.sleep.seconds" "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
  if [ "$surge" != RollingUpdate,1,0 ] || [ -n "$host_ports" ]; then
    echo "FAIL: bex-$proxy must roll with maxSurge 1, maxUnavailable 0 and no hostPort (got strategy=$surge hostPort=$host_ports)" >&2
    fail=1
  fi
  if ! [[ "$drain" =~ ^[1-9][0-9]*$ && "$pause" =~ ^[1-9][0-9]*$ && "$grace" =~ ^[0-9]+$ ]] ||
    [ "$grace" -le $((pause + drain + 35)) ]; then
    echo "FAIL: bex-$proxy must pause in preStop and set $drain_var, both positive and with the 35 s final-scrape wait together below terminationGracePeriodSeconds (got pause=$pause $drain_var=$drain grace=$grace)" >&2
    fail=1
  fi
done
for port in 5432 6379; do
  admitted="$(yq -N "select(.kind == \"NetworkPolicy\" and .metadata.name == \"allow-production-edge-proxies\") | .spec.ingress[] | select(.from == null) | .ports[] | select(.protocol == \"TCP\" and .port == $port) | .port" "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
  if [ "$admitted" != "$port" ]; then
    echo "FAIL: production edge NetworkPolicy does not publicly admit TCP/$port" >&2
    fail=1
  fi
done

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

# w6/m470: each SNI proxy DaemonSet takes its own operator pin, which
# deploy.yml holds while the proxy's binary is unchanged, and so does the
# static server's Deployment (w37/m1136). Render config/prod under four
# distinct digests, applied above it as Argo applies bex.yaml's
# `kustomize.images`, and check each lands on its own workloads. A placeholder
# reverted to controller:latest, or a config/default entry that renames one
# before the outer edit can match it, would make the workload follow
# controller= again: every operator deploy would roll it, and the deploy's
# wait for a held proxy digest would time out.
echo "==> each SNI proxy DaemonSet and the static server take their own operator pin (w6/m470, w37/m1136)"
operator_pins="$(yq -N 'select(.kind == "Application" and .metadata.name == "bex-operator") | .spec.source.kustomize.images[] | sub("=.*"; "")' deploy/gitops/base/bex.yaml | paste -sd, -)"
if [ "$operator_pins" != controller,kv-sni-proxy,pg-sni-proxy,static-server ]; then
  echo "FAIL: deploy/gitops/base/bex.yaml pins '$operator_pins', want controller,kv-sni-proxy,pg-sni-proxy,static-server" >&2
  fail=1
fi
mkdir -p "$tmp/sni-pins/overlay"
cp -R lego/operator/config "$tmp/sni-pins/config"
cat >"$tmp/sni-pins/overlay/kustomization.yaml" <<EOF
apiVersion: kustomize.config.k8s.io/v1beta1
kind: Kustomization
resources:
  - ../config/prod
images:
  - name: controller
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'a%.0s' {1..64})
  - name: kv-sni-proxy
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'b%.0s' {1..64})
  - name: pg-sni-proxy
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'c%.0s' {1..64})
  - name: static-server
    newName: ghcr.io/bex-co/bex-operator
    digest: sha256:$(printf 'd%.0s' {1..64})
EOF
sni_pin_images="$(kubectl kustomize "$tmp/sni-pins/overlay" | yq -N '
  select(.kind == "Deployment" or .kind == "DaemonSet" or .kind == "StatefulSet") |
  .metadata.name + "=" + ([(.spec.template.spec.initContainers // [])[], .spec.template.spec.containers[] |
    .image | select(test("^ghcr.io/bex-co/bex-operator@sha256:")) |
    sub("^ghcr.io/bex-co/bex-operator@sha256:(....).*$"; "${1}")] | join(";"))' |
  grep -E 'bbbb|cccc|dddd' | sort | paste -sd, -)"
if [ "$sni_pin_images" != bex-kv-sni-proxy=bbbb,bex-pg-sni-proxy=cccc,bex-static-server=dddd ]; then
  echo "FAIL: the held pins reach '$sni_pin_images', want exactly bex-kv-sni-proxy=bbbb,bex-pg-sni-proxy=cccc,bex-static-server=dddd (w6/m470, w37/m1136)" >&2
  fail=1
fi

# w22/m1173: bex-agent-image-prewarm pulls bex-api's agent image onto every
# sandbox node before a session needs it. A kustomize replacement copies the
# image from bex-api's BEX_AGENT_SESSION_IMAGE, the one value deploy.yml's
# write-back pins; a pre-pull of any other image warms nothing and leaves the
# first session after a deploy pulling for about 85 s.
echo "==> the agent image pre-pull takes bex-api's agent image (w22/m1173)"
# agent_prewarm_drift <render>: why the render's pre-pull is not bex-api's
# digest-pinned agent image on the sandbox pool, or nothing.
agent_prewarm_drift() {
  local api prewarm pool
  api="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-api") | .spec.template.spec.containers[] | select(.name == "api") | .env[] | select(.name == "BEX_AGENT_SESSION_IMAGE") | .value' <<<"$1")"
  prewarm="$(yq -N 'select(.kind == "DaemonSet" and .metadata.name == "bex-agent-image-prewarm") | .spec.template.spec.initContainers[] | select(.name == "agent-image") | .image' <<<"$1")"
  pool="$(yq -N 'select(.kind == "DaemonSet" and .metadata.name == "bex-agent-image-prewarm") | .spec.template.spec.nodeSelector."bex.co/pool"' <<<"$1")"
  if ! [[ "$api" =~ ^ghcr\.io/bex-co/bex-agent-sandbox@sha256:[0-9a-f]{64}$ ]]; then
    echo "bex-api's BEX_AGENT_SESSION_IMAGE is '$api', not the agent image by digest"
  elif [ "$prewarm" != "$api" ]; then
    echo "bex-agent-image-prewarm pulls '$prewarm' but bex-api starts sessions from '$api'"
  elif [ "$pool" != sandbox ]; then
    echo "bex-agent-image-prewarm runs on pool '$pool', not the sandbox pool"
  fi
}
for render in prod_operator_render default_operator_render; do
  drift="$(agent_prewarm_drift "${!render}")"
  if [ -n "$drift" ]; then
    echo "FAIL: ${render%_render}: $drift" >&2
    fail=1
  fi
done
# The guard bites, and a pin moves both: rewrite bex-api's digest as the
# write-back does, then pin the pre-pull's own image instead of taking it.
cp -R lego/operator/config "$tmp/agent-prewarm"
moved="sha256:$(printf 'd%.0s' {1..64})"
sed -E "s#(value: ghcr.io/bex-co/bex-agent-sandbox)@sha256:[a-f0-9]+#\1@${moved}#" lego/operator/config/api/deployment.yaml >"$tmp/agent-prewarm/api/deployment.yaml"
moved_render="$(kubectl kustomize "$tmp/agent-prewarm/prod")"
if [ -n "$(agent_prewarm_drift "$moved_render")" ] || ! grep -qF "image: ghcr.io/bex-co/bex-agent-sandbox@${moved}" <<<"$moved_render"; then
  echo "FAIL: rewriting bex-api's agent image pin does not move bex-agent-image-prewarm with it: $(agent_prewarm_drift "$moved_render")" >&2
  fail=1
fi
yq -i 'del(.replacements)' "$tmp/agent-prewarm/api/kustomization.yaml"
yq -i '.spec.template.spec.initContainers[0].image = "ghcr.io/bex-co/bex-agent-sandbox@sha256:'"$(printf 'e%.0s' {1..64})"'"' "$tmp/agent-prewarm/api/agent-image-prewarm.yaml"
if [ -z "$(agent_prewarm_drift "$(kubectl kustomize "$tmp/agent-prewarm/prod")")" ]; then
  echo "FAIL: the agent image pre-pull guard passes a pre-pull pinned to another digest" >&2
  fail=1
fi

check_request_path_ha() {
  local label="$1" manifest="$2" deployment="$3" pdb_manifest="$4" pdb="$5"
  local replicas required preferred spread min_available
  replicas="$(yq -N "select(.kind == \"Deployment\" and .metadata.name == \"$deployment\") | .spec.replicas" "$manifest" | tr -d '\n')"
  # w2/029: node-spread may be required OR preferred (weight >= 1, hostname
  # topologyKey). Required left rollout surge pods Pending (FailedScheduling)
  # on the 3-node platform pool; hydra/kratos/bex-api moved to preferred,
  # openfga keeps required. A hostname topology spread that refuses to
  # schedule (DoNotSchedule) counts too: traefik uses one, because the
  # scheduler counts its pods draining SSH for anti-affinity (w6/164).
  required="$(yq -N "select(.kind == \"Deployment\" and .metadata.name == \"$deployment\") | .spec.template.spec.affinity.podAntiAffinity.requiredDuringSchedulingIgnoredDuringExecution | length" "$manifest" | tr -d '\n')"
  spread="$(yq -N "select(.kind == \"Deployment\" and .metadata.name == \"$deployment\") | .spec.template.spec.topologySpreadConstraints[]? | select(.topologyKey == \"kubernetes.io/hostname\" and .whenUnsatisfiable == \"DoNotSchedule\") | .maxSkew" "$manifest" | { grep -c . || true; })"
  # Count the matching terms line by line: the array-length form printed a
  # value per document, and the joined digits were then read as one octal
  # number that overflowed, so the verdict depended on how many documents
  # followed the Deployment (w4/m235).
  preferred="$(yq -N "select(.kind == \"Deployment\" and .metadata.name == \"$deployment\") | .spec.template.spec.affinity.podAntiAffinity.preferredDuringSchedulingIgnoredDuringExecution[]? | select(.weight >= 1 and .podAffinityTerm.topologyKey == \"kubernetes.io/hostname\") | .weight" "$manifest" | { grep -c . || true; })"
  min_available="$(yq -N "select(.kind == \"PodDisruptionBudget\" and .metadata.name == \"$pdb\") | .spec.minAvailable" "$pdb_manifest" | tr -d '\n')"
  if ! [[ "$replicas" =~ ^[0-9]+$ ]] || (( replicas < 2 )); then
    echo "FAIL: $label renders replicas '$replicas', want >=2" >&2
    fail=1
  fi
  if { ! [[ "$required" =~ ^[0-9]+$ ]] || (( required < 1 )); } && { ! [[ "$preferred" =~ ^[0-9]+$ ]] || (( preferred < 1 )); } \
    && { ! [[ "$spread" =~ ^[0-9]+$ ]] || (( spread < 1 )); }; then
    echo "FAIL: $label has no hostname pod anti-affinity (required or preferred) or DoNotSchedule hostname topology spread" >&2
    fail=1
  fi
  if [ "$min_available" != "1" ]; then
    echo "FAIL: $label PDB minAvailable is '$min_available', want 1" >&2
    fail=1
  fi
}

check_request_path_ha hydra "$tmp/hydra-prod.yaml" hydra "$tmp/hydra-prod.yaml" hydra
check_request_path_ha kratos "$tmp/kratos-prod.yaml" kratos "$tmp/kratos-prod.yaml" kratos
check_request_path_ha openfga "$tmp/openfga-prod.yaml" openfga "$tmp/prod-apps.yaml" openfga
check_request_path_ha traefik "$tmp/traefik-prod.yaml" traefik "$tmp/traefik-prod.yaml" traefik
check_request_path_ha bex-api "$tmp/bex-operator-prod.yaml" bex-api "$tmp/bex-operator-prod.yaml" bex-api
check_request_path_ha dashboard "$tmp/dashboard.yaml" dashboard "$tmp/dashboard.yaml" dashboard

# w1/290: the function above also takes a preferred anti-affinity, which does
# not guarantee two nodes, so pin the dashboard's spread exactly
# (dashboard/deploy/deployment.yaml says why each field is there) and the
# PodDisruptionBudget's selector to the pods' own labels.
dashboard_labels="$(yq -N -o=json -I=0 'select(.kind == "Deployment") | .spec.template.metadata.labels | sort_keys(..)' "$tmp/dashboard.yaml")"
dashboard_pdb_labels="$(yq -N -o=json -I=0 'select(.kind == "PodDisruptionBudget") | .spec.selector.matchLabels | sort_keys(..)' "$tmp/dashboard.yaml")"
dashboard_spread="$(yq -N -o=json -I=0 'select(.kind == "Deployment") | .spec.template.spec.topologySpreadConstraints | sort_keys(..)' "$tmp/dashboard.yaml")"
want_spread="[{\"labelSelector\":{\"matchLabels\":$dashboard_labels},\"matchLabelKeys\":[\"pod-template-hash\"],\"maxSkew\":1,\"nodeTaintsPolicy\":\"Honor\",\"topologyKey\":\"kubernetes.io/hostname\",\"whenUnsatisfiable\":\"DoNotSchedule\"}]"
if [ "$dashboard_spread" != "$want_spread" ]; then
  echo "FAIL: dashboard topology spread is '$dashboard_spread', want '$want_spread'" >&2
  fail=1
fi
if [ "$dashboard_pdb_labels" != "$dashboard_labels" ]; then
  echo "FAIL: dashboard PDB selects '$dashboard_pdb_labels', want the pods' labels '$dashboard_labels'" >&2
  fail=1
fi

# w9-routine/164: kubeadm only prefers two nodes for CoreDNS, and both replicas
# ran on one. Argo owns the spread alone (coredns-spread.yaml says why), so the
# spec is compared whole: an image, a replica count or a container here would be
# taken from kubeadm and Cluster API. Losing Prune=false or Delete=false would
# let Argo delete the cluster's DNS. The mock has one control-plane node, so its
# render carries neither object.
echo "==> CoreDNS runs on two nodes and keeps a replica through a drain (w9-routine/164)"
coredns_objects() {
  yq -N -o=json -I=0 'select((.kind == "Deployment" or .kind == "PodDisruptionBudget") and .metadata.namespace == "kube-system" and .metadata.name == "coredns")' "$1" \
    | jq -cS '[.kind, .metadata.annotations["argocd.argoproj.io/sync-options"], .spec]'
}
want_coredns="$(jq -cS . <<'JSON'
["Deployment", "ServerSideApply=true,Prune=false,Delete=false", {"template": {"spec": {"affinity": {
  "nodeAffinity": {"preferredDuringSchedulingIgnoredDuringExecution": [
    {"weight": 100, "preference": {"matchExpressions": [{"key": "node-role.kubernetes.io/control-plane", "operator": "Exists"}]}}]},
  "podAntiAffinity": {"requiredDuringSchedulingIgnoredDuringExecution": [
    {"topologyKey": "kubernetes.io/hostname", "labelSelector": {"matchLabels": {"k8s-app": "kube-dns"}}}]}}}}}]
["PodDisruptionBudget", null, {"minAvailable": 1, "unhealthyPodEvictionPolicy": "AlwaysAllow", "selector": {"matchLabels": {"k8s-app": "kube-dns"}}}]
JSON
)"
got_coredns="$(coredns_objects "$tmp/prod-apps.yaml" | sort)"
if [ "$got_coredns" != "$want_coredns" ]; then
  printf 'FAIL: the prod overlay renders CoreDNS as\n%s\nwant\n%s\n' "$got_coredns" "$want_coredns" >&2
  fail=1
fi
kubectl kustomize deploy/gitops/overlays/local >"$tmp/local-gitops.yaml"
if [ -n "$(coredns_objects "$tmp/local-gitops.yaml")" ]; then
  echo "FAIL: the local overlay renders the CoreDNS spread; on the mock's one control-plane node it leaves a replica Pending and blocks a drain" >&2
  fail=1
fi

# The authz model ships as DSL (model.fga, human-edited) + JSON (model.json,
# applied) — guard the pair against drift when the fga CLI is available.
if command -v fga >/dev/null 2>&1; then
  echo "==> fga model transform (model.fga vs model.json)"
  if ! diff <(fga model transform --file deploy/gitops/authz/model.fga | yq -o=json 'sort_keys(..)' -)             <(yq -o=json 'sort_keys(..)' deploy/gitops/authz/model.json) >/dev/null; then
    echo "FAIL: deploy/gitops/authz/model.fga and model.json have drifted — regenerate: fga model transform --file model.fga > model.json" >&2
    fail=1
  fi
else
  echo "WARN: fga CLI not installed — skipping model.fga <-> model.json drift check" >&2
fi

# Platform alerting rules (w3/m6): the rule pack is the single source of truth
# in deploy/gitops/base/rules/alerting_rules.yml, mounted into Prometheus from
# ConfigMap prometheus-alerting-rules (w3/m177).
# Extract it and run promtool check + unit tests (deploy/gitops/base/rules/) so a
# broken expression or regressed age-math/ratio fails CI, not prod.
echo "==> platform CNPG WAL scrape stamps namespace + cluster on primaries"
platform_cnpg_scrape="$(yq -N '
  .spec.source.helm.values | from_yaml |
  .serverFiles."prometheus.yml".scrape_configs[] |
  select(.job_name == "cnpg-platform-db") |
  [(.kubernetes_sd_configs[0].namespaces.names | sort | join(",")),
   (.relabel_configs[] | select(.target_label == "namespace") | .source_labels | join(",")),
   (.relabel_configs[] | select(.target_label == "cnpg_io_cluster") | .source_labels | join(",")),
   (.relabel_configs[] | select(.action == "keep" and .regex == "primary") | .source_labels | join(","))] |
  join("|")
' deploy/gitops/base/prometheus.yaml)"
expected_platform_cnpg_scrape='auth,bex-system|__meta_kubernetes_namespace|__meta_kubernetes_pod_label_cnpg_io_cluster|__meta_kubernetes_pod_label_role'
if [ "$platform_cnpg_scrape" != "$expected_platform_cnpg_scrape" ]; then
  echo "FAIL: cnpg-platform-db scrape label contract is '$platform_cnpg_scrape' (want '$expected_platform_cnpg_scrape')" >&2
  fail=1
fi

# w5/m503 t007: Prometheus 3 stores a scraped classic-histogram bucket le="5"
# as le="5.0", so a rule or panel matching le="5" reads nothing, and
# BexApiLogsReadSlow sat silent on production while promtool's unit test
# (whose input keeps le="5") passed. Match a bucket as le=~"5|5\\.0".
echo "==> no rule or panel matches a histogram bucket by an integer le"
integer_le="$(grep -rnE 'le[[:space:]]*!?=[[:space:]]*\\?"[0-9]+\\?"' deploy/gitops \
  --include='*.yml' --include='*.yaml' --include='*.json' |
  grep -vE '^[^:]+_test\.yml:|^[^:]+:[0-9]+:[[:space:]]*#' || true)"
if [ -n "$integer_le" ]; then
  printf '%s\n' "$integer_le" >&2
  echo "FAIL: Prometheus 3 stores le=\"N\" as le=\"N.0\"; match the bucket as le=~\"N|N\\\\.0\"" >&2
  fail=1
fi

if command -v promtool >/dev/null 2>&1; then
  # CI exercises the pinned filesystem exporter while reusing the same render;
  # ordinary local validation remains Docker-free unless explicitly requested.
  platform_metrics_args=()
  if [ "${GITOPS_TEST_FILESYSTEM_COLLECTOR:-0}" = "1" ]; then
    platform_metrics_args+=(--collector)
  fi
  python3 scripts/test_platform_metrics.py "${platform_metrics_args[@]}" || fail=1
  echo "==> promtool check + test rules (extracted from prometheus.yaml)"
  # helm `values:` is a block-scalar string — from_yaml re-parses it in-process so
  # we can pull the rule groups out in a single yq (no second pipe stage).
  cp deploy/gitops/base/rules/alerting_rules.yml "$tmp/alerting_rules.yml"
  yq '.spec.source.helm.values | from_yaml | .serverFiles."platform_gitops_expected.yml"' \
    deploy/gitops/base/prometheus.yaml >"$tmp/platform_gitops_expected.yml"
  cp deploy/gitops/base/rules/*_test.yml "$tmp/"
  # Run inside $tmp so the test file's `rule_files: [alerting_rules.yml]` resolves
  # to the freshly-extracted pack (promtool resolves rule_files from the CWD).
  ( cd "$tmp" && promtool check rules alerting_rules.yml platform_gitops_expected.yml && promtool test rules *_test.yml ) \
    || { echo "FAIL: alerting rules do not check/test clean — see deploy/gitops/base/prometheus.yaml + rules/alerts_test.yml" >&2; fail=1; }
else
  echo "WARN: promtool not installed — skipping alerting-rule check/test (docs/ADR010-observability.md)" >&2
fi

# The Alertmanager config (w10/m1181): nothing loaded it before production
# did. amtool is the version production runs (the prometheus chart's
# alertmanager appVersion, v0.27.0; CI installs it beside promtool). Each tier
# must reach its receiver, and the warning digest's schedule is replayed over a
# year of Pacific time (one email a day at 08:00, both clock changes).
echo "==> the warning digest sends at most once a Pacific day, at 08:00"
python3 -B -m unittest scripts/test_alert_digest.py || fail=1
if command -v amtool >/dev/null 2>&1; then
  echo "==> amtool check-config + routes test (Alertmanager config from prometheus.yaml)"
  yq '.spec.source.helm.values | from_yaml | .alertmanager.config' \
    deploy/gitops/base/prometheus.yaml >"$tmp/alertmanager.yml"
  amtool check-config "$tmp/alertmanager.yml" >/dev/null \
    || { echo "FAIL: amtool check-config rejects the Alertmanager config in deploy/gitops/base/prometheus.yaml" >&2; fail=1; }
  # receiver, then the labels of an alert that must reach it.
  while read -r -a route; do
    amtool config routes test --config.file="$tmp/alertmanager.yml" \
      --verify.receivers="${route[0]}" "${route[@]:1}" >/dev/null \
      || { echo "FAIL: an alert labelled ${route[*]:1} does not reach receiver ${route[0]}" >&2; fail=1; }
  done <<'ROUTES'
platform-digest alertname=ZotRegistryFillingUp severity=warning namespace=bex-registry
platform alertname=ZotRegistryAlmostFull severity=critical namespace=bex-registry
null alertname=TenantCustomDomainCertNotReady severity=info
null alertname=Watchdog severity=none
ROUTES
else
  echo "WARN: amtool not installed — skipping the Alertmanager config check (docs/ADR010-observability.md)" >&2
fi

# ADR088 §6 "every alert gets a panel" (w5, .pm/w5/054.md): every alert rule's
# backing series must appear in at least one committed Grafana dashboard expr,
# so the alert→panel audit is generated each run instead of hand-maintained
# and a panel-less alert fails CI, not review. Waivers (with reasons) live at
# the top of the script; it fails closed on any parse gap.
echo "==> every platform alert's backing series has a Grafana panel (ADR088 §6)"
bash scripts/obs-coverage-check.sh || fail=1
# w6/122: every bex_* series an alert reads must survive its scrape job's
# metric_relabel keep-list, or the alert evaluates an absent series. So must
# every metric anything reads from kube-state-metrics, whose allowlist is its
# keep-list (w27/m1135).
echo "==> every bex_* series an alert reads, and every kube-state-metrics metric, is kept (w6/122)"
bash scripts/obs-scrape-keep-check.sh || fail=1
bash scripts/obs-scrape-keep-check.test.sh || fail=1

# w5/m384 (ADR088 §3): obs.bex.co signs in through bex's OAuth only; the
# break-glass admin signs in through a port-forward, which skips Traefik.
echo "==> obs.bex.co signs in through OAuth only: no basic auth, the edge refuses the local login form"
if ! yq -e '."grafana.ini"."auth.basic".enabled == false' \
  deploy/gitops/overlays/prod/values/grafana.values.yaml >/dev/null; then
  echo "FAIL: production Grafana must keep HTTP basic auth off (grafana.ini auth.basic.enabled: false)" >&2
  fail=1
fi
obs_edge="$(kubectl kustomize deploy/gitops/charts/obs-sign-in-edge)"
obs_refused="$(yq -N 'select(.kind == "Middleware" and .metadata.name == "grafana-local-login-refused") |
  [.metadata.namespace, (.spec | keys | join(",")), (.spec.ipAllowList | keys | join(",")),
   (.spec.ipAllowList.sourceRange | join(","))] | join("|")' <<<"$obs_edge" | sed '/^$/d')"
[ "$obs_refused" = 'monitoring|ipAllowList|sourceRange|127.0.0.1/32' ] \
  || { echo "FAIL: grafana-local-login-refused is '$obs_refused' (want an ipAllowList of 127.0.0.1/32 alone in monitoring, which no edge client matches)" >&2; fail=1; }
obs_routes="$(yq -N 'select(.kind == "IngressRoute") |
  [.metadata.namespace, (.spec.entryPoints | join(",")), (.spec.tls.secretName // "-"),
   (.spec.routes | length), .spec.routes[0].match,
   (.spec.routes[0].middlewares | map(.name) | join(","))] | join("|")' <<<"$obs_edge" | sed '/^$/d' | sort)"
obs_form='Host(`obs.bex.co`) && Method(`POST`) && PathRegexp(`^/login/*$`)|grafana-local-login-refused'
want_obs_routes="monitoring|websecure|grafana-public-tls|1|$obs_form
monitoring|web|-|1|$obs_form"
[ "$obs_routes" = "$want_obs_routes" ] \
  || { echo "FAIL: the obs.bex.co login-form routes are '$obs_routes' (want one refusing route on web and on websecure: '$want_obs_routes')" >&2; fail=1; }
obs_source="$(yq -N 'select(.kind == "Application" and .metadata.name == "grafana") |
  .spec.sources[] | select(.path == "deploy/gitops/charts/obs-sign-in-edge") | .targetRevision' "$tmp/prod-apps.yaml")"
[ "$obs_source" = main ] \
  || { echo "FAIL: the production grafana Application must deliver deploy/gitops/charts/obs-sign-in-edge from main (got '$obs_source')" >&2; fail=1; }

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
# than no rule -- it reports health it cannot observe (the m86 death-layer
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

# ADR091 D5 global backstop (user decision 2026-11-12): the platform key has
# no limit, so the OpenRouter account balance is the cap. The alerts, the
# Grafana panel and bex-api's poller must agree on the balance gauge, or the
# backstop silently evaluates a series nobody exports.
echo "==> platform model credit alerts read the balance bex-api exports"
for metric in credit_balance_usd credit_last_success_timestamp_seconds credit_monitor_configured; do
  if ! grep -q "\"bex_agent_platform_model_${metric}\"" lego/backend/internal/agentsession/platformcredit.go; then
    echo "FAIL: lego/backend/internal/agentsession/platformcredit.go no longer exports bex_agent_platform_model_${metric}" >&2
    fail=1
  fi
done
if ! yq -e '.groups[].rules[] | select(.alert == "PlatformModelCreditStale") | .expr | (test("bex_agent_platform_model_credit_last_success_timestamp_seconds") and test("bex_agent_platform_model_credit_monitor_configured"))' deploy/gitops/base/rules/alerting_rules.yml >/dev/null 2>&1; then
  echo "FAIL: alert PlatformModelCreditStale is missing or no longer reads the last-success timestamp and the configured gauge" >&2
  fail=1
fi
for rule in PlatformModelCreditLow PlatformModelCreditCritical; do
  if ! yq -e ".groups[].rules[] | select(.alert == \"$rule\") | .expr | test(\"bex_agent_platform_model_credit_balance_usd\")" deploy/gitops/base/rules/alerting_rules.yml >/dev/null 2>&1; then
    echo "FAIL: alert $rule is missing or does not read bex_agent_platform_model_credit_balance_usd" >&2
    fail=1
  fi
done
if ! grep -q 'bex_agent_platform_model_credit_balance_usd' deploy/gitops/base/values/grafana.values.yaml; then
  echo "FAIL: the Grafana platform model credit panel no longer reads bex_agent_platform_model_credit_balance_usd" >&2
  fail=1
fi
if grep -qE 'credit_(limit|usage)_usd' deploy/gitops/base/rules/alerting_rules.yml deploy/gitops/base/values/grafana.values.yaml; then
  echo "FAIL: bex_agent_platform_model_credit_{limit,usage}_usd are no longer exported (the key has no limit; ADR091 D5) but are still read" >&2
  fail=1
fi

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
# w2/m170: the analytics readers encrypt but do not pin bex-db's CNPG CA, which
# renews about every 90 days; a pinned copy silently broke both dashboards once.
echo "==> analytics reader Secrets carry no pinned bex-db CA"
for profile in product cli; do
  sealed=deploy/gitops/overlays/prod/grafana-$profile-analytics.sealedsecret.yaml
  if [ "$(yq -N '.spec.encryptedData | keys | join(",")' "$sealed")" != password ]; then
    echo "FAIL: $sealed must seal only 'password' — a pinned bex-db ca.crt breaks at the next CNPG CA renewal (w2/m170)" >&2
    fail=1
  fi
done

# etcd snapshot image guard (w7/m29 drill): the CronJob's snapshot image must be ≥3.6.x.
# etcdutl (required for 'snapshot restore' in the runbook) ships only in 3.6.x+ images.
# A 3.5.x pin breaks the restore path even though the backup itself succeeds.
echo "==> etcd-backup CronJob image version ≥3.6 (deploy/gitops/charts/etcd-backup/cronjob.yaml)"
etcd_img="$(yq '.spec.jobTemplate.spec.template.spec.initContainers[] | select(.name == "snapshot") | .image' \
  deploy/gitops/charts/etcd-backup/cronjob.yaml)"
etcd_minor="$(echo "$etcd_img" | grep -oE '3\.[0-9]+' | head -1)"
if [ -z "$etcd_minor" ]; then
  echo "FAIL: could not parse etcd version from image '$etcd_img'" >&2; fail=1
else
  etcd_m="$(echo "$etcd_minor" | cut -d. -f2)"
  if [ "$etcd_m" -lt 6 ]; then
    echo "FAIL: etcd-backup CronJob uses '$etcd_img' (3.$etcd_m.x < 3.6.x) — restore requires etcdutl, which only ships in ≥3.6.x images (docs/ADR011-etcd-backup-restore.md)" >&2; fail=1
  fi
fi

# etcd-backup host certificates: the snapshot step gets kubeadm's health-check
# client certificate and key plus the CA certificate as three read-only files,
# never the pki/etcd directory with the etcd CA's signing key and the server and
# peer keys. Single-sourced with its self-test (scripts/etcd-backup-cert-guard.test.sh).
echo "==> etcd-backup CronJob mounts only the health-check client cert, its key and the CA cert"
etcd_cert_violations="$(yq ea "$(cat scripts/lib/etcd-backup-cert-guard.yq)" \
  deploy/gitops/charts/etcd-backup/cronjob.yaml | sed '/^$/d')"
if [ "$(yq ea '[select(.kind == "CronJob" and .metadata.name == "etcd-backup")] | length' \
  deploy/gitops/charts/etcd-backup/cronjob.yaml)" != 1 ]; then
  echo "FAIL: deploy/gitops/charts/etcd-backup/cronjob.yaml no longer holds exactly one etcd-backup CronJob; the certificate guard would check nothing" >&2
  fail=1
elif [ -n "$etcd_cert_violations" ]; then
  while IFS= read -r v; do
    echo "FAIL: etcd-backup CronJob: $v (mount ca.crt, healthcheck-client.crt and healthcheck-client.key as type: File only)" >&2
  done <<< "$etcd_cert_violations"
  fail=1
fi

# Platform backup supply chain (w1/m66 F16, from the 2026-08-10 security scan).
# These Pods hold the raw etcd/OpenBao snapshot and the S3 upload credentials on
# one shared volume, so every stage that runs before the upload is as sensitive
# as the data itself. Two invariants:
#   1. every image is content-addressed (a moved tag must not change what runs);
#   2. no stage resolves code from a package repository at run time.
echo "==> platform backup CronJobs are digest-pinned and install nothing at runtime"
for backup_chart in deploy/gitops/charts/etcd-backup/cronjob.yaml \
  deploy/gitops/charts/openbao-backup/cronjob.yaml; do
  backup_imgs="$(yq -N '.spec.jobTemplate.spec.template.spec | [(.initContainers // [])[], (.containers // [])[]] | .[] | .image' \
    "$backup_chart")"
  while IFS= read -r img; do
    [ -n "$img" ] || continue
    case "$img" in
      *@sha256:*) ;;
      *)
        echo "FAIL: $backup_chart runs '$img' by tag — pin it by @sha256 digest (w1/m66 F16)" >&2
        fail=1
        ;;
    esac
  done <<< "$backup_imgs"
  # Inspect the executed args only: the charts mention `apk add` in a comment
  # explaining why it was removed, and that must not trip the guard.
  backup_args="$(yq -N '.spec.jobTemplate.spec.template.spec | [(.initContainers // [])[], (.containers // [])[]] | .[] | (.args // [])[]' \
    "$backup_chart")"
  if grep -qE '(apk[[:space:]]+add|apt-get[[:space:]]+install|yum[[:space:]]+install|pip[[:space:]]+install)' <<<"$backup_args"; then
    echo "FAIL: $backup_chart installs packages at run time next to snapshot data + upload credentials (w1/m66 F16)" >&2
    fail=1
  fi
  # The pinned age artifact must be checksum-verified before it executes.
  if grep -q 'FiloSottile/age/releases' <<<"$backup_args" \
    && ! grep -q 'sha256sum -c' <<<"$backup_args"; then
    echo "FAIL: $backup_chart downloads the age binary without verifying it against the pinned SHA-256 (w1/m66 F16)" >&2
    fail=1
  fi
done

# bex-db plugin backup contract (w1/m56 t006/t008): Cluster WAL archiving and
# ScheduledBackup use the one declared ObjectStore and preserve the 04:00 UTC
# schedule. The exact plugin-only object shape is asserted below.
echo "==> bex-db Barman plugin backup contract"
bex_db_render="$(kubectl kustomize deploy/gitops/charts/bex-postgres)"
bex_db_plugin="$(yq -N '
  select(.kind == "Cluster" and .metadata.name == "bex-db") |
  [.metadata.namespace,
   (.spec.plugins | length | tostring),
   .spec.plugins[0].name,
   (.spec.plugins[0].isWALArchiver | tostring),
   .spec.plugins[0].parameters.barmanObjectName,
   .spec.plugins[0].parameters.serverName,
   ((.spec.backup // {}) | length | tostring)] | join("|")' \
  - <<<"$bex_db_render" | tr -d '\n')"
# incident rebuild 2026-12-18: the recovered bex-db archives under a new serverName.
if [ "$bex_db_plugin" != "bex-system|1|barman-cloud.cloudnative-pg.io|true|bex-db|bex-db-r20261218|0" ]; then
  echo "FAIL: bex-db Cluster plugin contract is '$bex_db_plugin'" >&2
  fail=1
fi
bex_db_schedule="$(yq -N '
  select(.kind == "ScheduledBackup" and .metadata.name == "bex-db-nightly") |
  [.metadata.namespace,
   .spec.schedule,
   .spec.backupOwnerReference,
   .spec.cluster.name,
   .spec.method,
   .spec.pluginConfiguration.name] | join("|")' \
  - <<<"$bex_db_render" | tr -d '\n')"
if [ "$bex_db_schedule" != "bex-system|0 0 4 * * *|self|bex-db|plugin|barman-cloud.cloudnative-pg.io" ]; then
  echo "FAIL: bex-db ScheduledBackup plugin contract is '$bex_db_schedule'" >&2
  fail=1
fi
# w10/m778: Argo CD must never delete the bex-db Cluster. Re-synced after a
# delete it bootstraps through initdb, empty, and every workspace's
# control-plane state is gone (docs/ADR003-control-plane.md § Deleting only
# what the database deleted).
bex_db_sync_options="$(yq -N '
  select(.kind == "Cluster" and .metadata.name == "bex-db") |
  .metadata.annotations["argocd.argoproj.io/sync-options"]' \
  - <<<"$bex_db_render" | tr -d '\n')"
case ",$bex_db_sync_options," in
*,Delete=false,*) ;;
*)
  echo "FAIL: bex-db Cluster must carry argocd.argoproj.io/sync-options Delete=false (w10/m778); got '$bex_db_sync_options'" >&2
  fail=1
  ;;
esac
local_bex_db_render="$(kubectl kustomize deploy/gitops/charts/bex-postgres-local)"
local_bex_db_shape="$(yq -N '
  select(.kind == "Cluster" and .metadata.name == "bex-db") |
  [((.spec.plugins // []) | length | tostring),
   ((.spec.backup // {}) | length | tostring)] | join("|")' \
  - <<<"$local_bex_db_render" | tr -d '\n')"
local_bex_db_schedules="$(yq -N '
  select(.kind == "ScheduledBackup" and .metadata.name == "bex-db-nightly") |
  .metadata.name' - <<<"$local_bex_db_render" | tr -d '\n')"
local_bex_db_path="$(kubectl kustomize deploy/gitops/overlays/local | yq -N '
  select(.kind == "Application" and .metadata.name == "bex-postgres") |
  .spec.source.path' - | tr -d '\n')"
if [ "$local_bex_db_shape" != "0|0" ] || [ -n "$local_bex_db_schedules" ] \
  || [ "$local_bex_db_path" != "deploy/gitops/charts/bex-postgres-local" ]; then
  echo "FAIL: local bex-db must use the backup-disabled chart overlay; shape='$local_bex_db_shape' schedules='$local_bex_db_schedules' path='$local_bex_db_path'" >&2
  fail=1
fi

# log-shipper node-scope guard (w3/m13): every Alloy replica runs as a DaemonSet
# pod, one per node. Without a node-scoped field selector on the shared
# `discovery.kubernetes "pods"` block, every replica discovers and tails EVERY
# pod cluster-wide, so each log line ships once per node (N×) instead of once —
# the duplication bug this milestone fixed. Guard against it silently coming
# back: the committed Alloy River config must carry the field-selector
# expression, keyed off K8S_NODE_NAME — a downward-API env var the alloy chart
# itself injects into every replica unconditionally (containers/_agent.yaml),
# so there's no extraEnv of our own to check for. Checks the source values
# string directly (same shape as the zot auth guard above) — no chart render
# needed to catch a regression at the source.
LOGSHIP="deploy/gitops/base/log-shipper.yaml"
if [ -f "$LOGSHIP" ]; then
  echo "==> $LOGSHIP node-scoped pod discovery"
  vals="$(yq '.spec.source.helm.values' "$LOGSHIP")"
  grep -qF 'field = "spec.nodeName=" + sys.env("K8S_NODE_NAME")' <<<"$vals" \
    || { echo "FAIL: log-shipper.yaml's discovery.kubernetes \"pods\" block lost its node-scope field selector — every replica would discover every pod cluster-wide again (N× log duplication)" >&2; fail=1; }

  # Tenant pipelines tail CRI files (w4/m174 apps, w5/m122 Postgres and Key
  # Value, agent sandboxes and w1/m757 Render sandboxes; rationale in the
  # log-shipper header). Behavior test: scripts/test_log_shipper.py.
  echo "==> $LOGSHIP tenant pods tail CRI files (w4/m174, w5/m122, w1/m757)"
  for pods in app_pods database_pods keyvalue_pods sandbox_pods render_sandbox_pods; do
    grep -q "loki.source.kubernetes \"$pods\"" <<<"$vals" \
      && { echo "FAIL: log-shipper.yaml tails $pods through loki.source.kubernetes again — it drops out-of-order CRI lines and ships the kubelet's own answers as tenant lines" >&2; fail=1; }
    grep -qF "loki.source.file \"$pods\"" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml lost loki.source.file \"$pods\"" >&2; fail=1; }
  done
  for logs in app_logs database_logs keyvalue_logs sandbox_logs render_sandbox_logs; do
    block="$(awk -v name="$logs" '$0 ~ "loki.process \"" name "\" \\{" {on=1; match($0, /^ */); end=substr($0, 1, RLENGTH) "}"} on{print} on&&$0==end{exit}' <<<"$vals")"
    required_stages=('stage.cri {' 'max_partial_line_size_truncate = true' 'values = ["filename", "stream"]')
    # Agent sandboxes run untrusted code: a per-pod rate limit and the
    # credential-line drop too.
    [ "$logs" = sandbox_logs ] && required_stages+=('stage.limit {' 'by_label_name = "pod"' 'drop_counter_reason = "credential_like"')
    # A Render sandbox's logs are only its commands' marked lines (the exec
    # wrapper's copies), each sandbox capped at Render's per-instance rate
    # (w1/m757). An unmarked line must be dropped before it spends the cap.
    if [ "$logs" = render_sandbox_logs ]; then
      required_stages+=('stage.limit {' 'by_label_name       = "sandbox"' 'drop_counter_reason = "not_command_output"')
      awk '/drop_counter_reason = "not_command_output"/ {drop=NR} /stage\.limit \{/ {limit=NR} END {exit !(drop && limit && drop < limit)}' <<<"$block" \
        || { echo "FAIL: log-shipper.yaml render_sandbox_logs must drop lines the exec wrapper did not mark before its per-sandbox stage.limit (w1/m757)" >&2; fail=1; }
    fi
    # Only Render's per-instance cap counts by the line's own timestamp
    # (w8/m525, w3/m758): the agent sandbox cap keeps upstream's wall-clock
    # limiter.
    [ "$logs" = sandbox_logs ] && grep -qF 'entry_window' <<<"$block" \
      && { echo "FAIL: log-shipper.yaml sandbox_logs must keep upstream's stage.limit (no entry_window); only Render's per-instance cap is a window of the lines' own timestamps" >&2; fail=1; }
    for required in "${required_stages[@]}"; do
      grep -qF "$required" <<<"$block" \
        || { echo "FAIL: log-shipper.yaml $logs lost required stage: $required" >&2; fail=1; }
    done
    # Render's per-instance cap (w3/m506, w3/m758): 6,000 application lines
    # in any rolling 60 seconds per pod, dropped and counted before the
    # severity parse. bex-api's live tail keeps the same window (appLineLimit,
    # appLineWindow and appLineReseed, checked below), and both count each
    # line at its own timestamp (w8/m525). A Render sandbox's command output
    # gets the same cap per sandbox (w1/m757).
    [ "$logs" = app_logs ] || [ "$logs" = render_sandbox_logs ] || continue
    by=pod
    [ "$logs" = render_sandbox_logs ] && by=sandbox
    limit="$(awk '/stage\.limit \{/{on=1} on{gsub(/^[ \t]+|[ \t]+$/, ""); gsub(/[ \t]+/, " "); print} on&&/^\}$/{exit}' <<<"$block" | tr '\n' ';')"
    if [ "$limit" != 'stage.limit {;rate = 100;burst = 6000;by_label_name = "'"$by"'";max_distinct_labels = 10000;drop = true;entry_window = "60s";entry_window_reseed = "5m";};' ]; then
      echo "FAIL: log-shipper.yaml $logs must cap each $by at Render's 6,000 lines in any rolling 60 seconds (stage.limit rate 100, burst 6000, by $by, drop, entry_window 60s re-seeded every 5m) (w3/m758); got '$limit'" >&2
      fail=1
    fi
    [ "$logs" = app_logs ] || continue
    if ! awk '/stage\.limit \{/ {limit=NR} /stage\.json \{/ && !json {json=NR} END {exit !(limit && json && limit < json)}' <<<"$block"; then
      echo "FAIL: log-shipper.yaml app_logs must cap each pod before the severity parse (w3/m506)" >&2
      fail=1
    fi
  done
  for tail_cap in 'appLineLimit  = 6000 ' 'appLineWindow = time.Minute' 'appLineReseed = 5 * time.Minute'; do
    grep -qF "$tail_cap" lego/backend/internal/logs/linecap.go \
      || { echo "FAIL: bex-api's live tail must keep the shipper's per-instance window ($tail_cap in lego/backend/internal/logs/linecap.go), or a tail shows lines history never stored (w3/m506, w3/m758)" >&2; fail=1; }
  done
  [ "$(echo "$vals" | yq '.alloy.storagePath')" = "/var/lib/alloy" ] \
    && [ "$(echo "$vals" | yq '.controller.volumes.extra[] | select(.name == "alloy-storage") | .hostPath.path')" = "/var/lib/bex-log-shipper" ] \
    && [ "$(echo "$vals" | yq '.alloy.mounts.extra[] | select(.name == "alloy-storage") | .mountPath')" = "/var/lib/alloy" ] \
    || { echo "FAIL: log-shipper.yaml file positions must live on the node hostPath /var/lib/bex-log-shipper (w4/m174)" >&2; fail=1; }

  # Managed-Postgres attribution guard (w3/m28): only operator-marked tenant
  # Database pods may enter the pipeline, only PostgreSQL's own container and
  # the major-version upgrade Job's `major-upgrade` container (pg_upgrade's
  # output, w3/m676) are public, and CNPG's immutable cluster id must become
  # the `database` label.
  # Losing any one of these either ingests platform DBs or mixes/unscopes tenant
  # reads, so pin the four River source invariants alongside node scoping.
  echo "==> $LOGSHIP managed-Postgres attribution"
  for required in \
    '__meta_kubernetes_pod_label_app_bex_co_component' \
    'regex         = "database"' \
    '__meta_kubernetes_pod_label_cnpg_io_cluster' \
    'target_label  = "database"' \
    'regex         = "postgres|major-upgrade"' \
    'values = { type = "postgres" }'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml managed-Postgres pipeline lost required attribution rule: $required" >&2; fail=1; }
  done

  # Platform dashboard observability (w4/m88): namespace `dashboard` must ship
  # as type=platform (not a fake App), and Traefik must retain dashboard.bex.co
  # under bounded service=dashboard — never promoting RequestHost to a label.
  echo "==> $LOGSHIP platform dashboard retention (w4/m88)"
  for required in \
    'discovery.relabel "platform_pods"' \
    'regex         = "dashboard"' \
    'type  = "platform"' \
    'eq .host \"dashboard.bex.co\"' \
    'platform_service' \
    'drop_counter_reason = "not_a_tenant_app"'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml platform dashboard retention lost required rule: $required" >&2; fail=1; }
  done

  # Migration clean-window evidence (w2/m93): Zot + static-server must ship as
  # type=platform with closed service=zot|static-server labels so
  # scripts/registry-migration-readiness.sh can prove zero legacy reads. Path
  # and prefix stay line-only (cardinality tripwire below). Unified into the
  # platform_pods keep (namespace;component) rather than separate sources.
  echo "==> $LOGSHIP registry/static migration evidence (w2/m93)"
  for required in \
    'dashboard;.*|bex-registry;.*|bex-system;static-server' \
    'regex         = "bex-registry"' \
    'replacement   = "zot"' \
    'regex         = "bex-system;static-server"' \
    'replacement   = "static-server"' \
    'type  = "platform"'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml migration evidence pipeline lost required rule: $required" >&2; fail=1; }
  done

  # Core-service incident evidence (w7/m157): bex-api, the operator manager,
  # the SSH gateway and OpenSandbox ship as type=platform under closed
  # service=bex-api|operator|ssh-gateway|opensandbox labels.
  echo "==> $LOGSHIP core-service platform retention (w7/m157)"
  for required in \
    'bex-system;;bex-api;.*|bex-system;;[^;]*;controller-manager' \
    'regex         = "bex-system;bex-api"' \
    'replacement   = "bex-api"' \
    'regex         = "bex-system;controller-manager"' \
    'replacement   = "operator"' \
    'bex-system;;bex-ssh-gateway;.*|opensandbox-system;.*' \
    'replacement   = "ssh-gateway"' \
    'replacement   = "opensandbox"'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml core-service platform retention lost required rule: $required" >&2; fail=1; }
  done

  # Node capacity evidence (w10/m1183): the cluster autoscaler, the node fence
  # and CAPH ship as type=platform, so a failed scale-up and Hetzner's refusal
  # can be read days later. Behavior test: scripts/test_log_shipper.py.
  echo "==> $LOGSHIP node capacity platform retention (w10/m1183)"
  for required in \
    '|bex-capi;;clusterapi-cluster-autoscaler;.*|bex-capi;node-fence;.*|caph-system;.*|bex-system;drain-guard;.*"' \
    'replacement   = "cluster-autoscaler"' \
    'replacement   = "node-fence"' \
    'replacement   = "drain-guard"' \
    'replacement   = "caph"' \
    '(?P<klog_level>[IWEF])'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml node capacity platform retention lost required rule: $required" >&2; fail=1; }
  done

  # Platform edge-host retention (w5/053, ADR088 §6): the w4/m88 RequestHost
  # allowlist must also keep api/oauth/auth/obs.bex.co, each under its FIXED
  # bounded namespace/service pair (the '}}<value>{{' literals are the Helm-
  # escaped template branches that stamp those labels), so the obs availability
  # dashboard's 5xx log panel can explain a platform-API outage. The final
  # else→yes branch plus the drop stage above keep every UNLISTED host on the
  # drop-not-guess default. (should_drop / evaluated-template semantics are
  # unit-asserted in lego/backend/internal/logs/shipper_attribution_test.go.)
  echo "==> $LOGSHIP platform edge-host retention (w5/053)"
  for required in \
    'eq .host \"api.bex.co\"' \
    'eq .host \"oauth.bex.co\"' \
    'eq .host \"auth.bex.co\"' \
    'eq .host \"obs.bex.co\"' \
    '}}bex-system{{' \
    '}}bex-api{{' \
    '}}hydra{{' \
    '}}kratos{{' \
    '}}monitoring{{' \
    '}}grafana{{' \
    '}}yes{{' \
    'expression          = "^yes$"'; do
    grep -qF "$required" <<<"$vals" \
      || { echo "FAIL: log-shipper.yaml platform edge-host retention lost required rule: $required" >&2; fail=1; }
  done
  # Cardinality tripwire: RequestHost may be extracted for the allowlist
  # decision, but must never appear as a stage.labels value (Loki stream key).
  if grep -A30 'stage.labels {' <<<"$vals" | grep -E '^[[:space:]]*host[[:space:]]*=' >/dev/null; then
    echo "FAIL: log-shipper.yaml must not promote request host to a Loki label (cardinality budget, docs/ADR010)" >&2
    fail=1
  fi
fi

# Loki keeps Render's longest log window (w9/m389) on the claim production has
# (w7/067). A StatefulSet's claim template never resizes a claim that already
# exists, so the size production renders must be the live claim's,
# monitoring/storage-loki-0: grow that claim first, then change this value,
# loki.yaml and ADR010 § Durability & retention together.
LOKI_APP="deploy/gitops/base/loki.yaml"
LOKI_LIVE_CLAIM="20Gi"
if [ -f "$LOKI_APP" ]; then
  echo "==> $LOKI_APP keeps Render's longest log window on production's live claim (w9/m389, w7/067)"
  loki_prod="$(yq -N 'select(.kind == "Application" and .metadata.name == "loki")' "$tmp/prod-apps.yaml")"
  loki_vals="$(yq '.spec.source.helm.values' <<<"$loki_prod")"
  grep -qF 'retention_period: 720h' <<<"$loki_vals" \
    || { echo "FAIL: loki.yaml must retain 30d (720h), Render's Scale/Enterprise log window; bex-api floors reads per plan (ADR010)" >&2; fail=1; }
  loki_size="$(yq '.spec.source.helm.parameters[] | select(.name == "singleBinary.persistence.size") | .value' <<<"$loki_prod")"
  [ -n "$loki_size" ] || loki_size="$(yq '.singleBinary.persistence.size' <<<"$loki_vals")"
  [ "$loki_size" = "$LOKI_LIVE_CLAIM" ] \
    || { echo "FAIL: production renders a $loki_size Loki claim, but the live claim monitoring/storage-loki-0 is $LOKI_LIVE_CLAIM; a StatefulSet's claim template never resizes an existing claim, so grow the live claim first and change loki.yaml, this guard and ADR010 § Durability & retention together (w7/067)" >&2; fail=1; }
  # Explicit ingestion limits sized over the measured peak and the shipper's
  # per-instance cap (w3/m506); a chart default must not set them silently.
  loki_limits="$(yq -o=json -I=0 '.loki.limits_config | pick(["ingestion_rate_mb", "ingestion_burst_size_mb", "per_stream_rate_limit", "per_stream_rate_limit_burst", "max_global_streams_per_user", "max_line_size"])' <<<"$loki_vals")"
  [ "$loki_limits" = '{"ingestion_rate_mb":8,"ingestion_burst_size_mb":16,"per_stream_rate_limit":"3MB","per_stream_rate_limit_burst":"15MB","max_global_streams_per_user":5000,"max_line_size":"256KB"}' ] \
    || { echo "FAIL: loki.yaml's explicit ingestion limits changed ($loki_limits); re-measure and update loki.yaml, this guard and ADR010 § Per-instance line cap together (w3/m506)" >&2; fail=1; }
  # Metric reads answer from the in-process results cache, bounded in memory
  # (w22/m1176): bex-api's whole-bucket request reads repeat on every poll.
  loki_cache="$(yq -o=json -I=0 '.loki.query_range | {"cache_results": .cache_results, "embedded": .results_cache.cache.embedded_cache.enabled, "max_size_mb": .results_cache.cache.embedded_cache.max_size_mb}' <<<"$loki_vals")"
  [ "$loki_cache" = '{"cache_results":true,"embedded":true,"max_size_mb":100}' ] \
    || { echo "FAIL: loki.yaml must answer metric reads from its in-process results cache, bounded at 100 MB ($loki_cache); change loki.yaml, its memory limit, this guard and ADR010 § Durability & retention together (w22/m1176)" >&2; fail=1; }
fi

# Metrics retention (w7/m427): production Prometheus keeps the longest plan
# window, 30 days, under a size cap the fill alert stays ahead of.
echo "==> production Prometheus keeps Render's longest metrics window (w7/m427)"
METRICS_RETENTION_APPS="$tmp/prod-apps.yaml" bash scripts/metrics-retention-guard.sh || fail=1

# Recorded request-log series (w22/m1206): bex-api's recorder remote-writes
# each minute's request-line counts and latency buckets to production
# Prometheus, so its receiver stays on; and the receiver writes whatever
# reaches it, so monitoring admits only itself and bex-system.
echo "==> production Prometheus receives the recorded request-log series, from bex-system and monitoring only (w22/m1206)"
prom_flags="$(yq -N 'select(.kind == "Application" and .metadata.name == "prometheus") | .spec.source.helm.values' "$tmp/prod-apps.yaml" | yq -o=json -I=0 '.server.extraFlags')"
[ "$prom_flags" = '["web.enable-lifecycle","web.enable-remote-write-receiver"]' ] \
  || { echo "FAIL: production Prometheus's server.extraFlags are $prom_flags; bex-api's request-log recorder needs web.enable-remote-write-receiver (and the chart's own web.enable-lifecycle); change prometheus.yaml, this guard and ADR010 § Recorded request-log series together (w22/m1206)" >&2; fail=1; }
monitoring_peers="$(yq ea -o=json -I=0 '[select(.kind == "NetworkPolicy" and .metadata.name == "deny-tenant-ingress" and .metadata.namespace == "monitoring")] | map([.spec.podSelector, .spec.ingress[].from[].namespaceSelector.matchLabels["kubernetes.io/metadata.name"]])' deploy/gitops/base/network-policies.yaml)"
[ "$monitoring_peers" = '[[{},"monitoring","bex-system"]]' ] \
  || { echo "FAIL: monitoring's deny-tenant-ingress must admit only monitoring and bex-system to every pod ($monitoring_peers): Prometheus's remote-write receiver keeps whatever any peer writes (w22/m1206)" >&2; fail=1; }
bash scripts/metrics-retention-guard.test.sh || fail=1

# Operator day-to-day RBAC guard (w7/m37, docs/ADR019-infra-credentials.md): the
# scoped ClusterRole must NOT grant write verbs on cluster-administrative resources
# (namespaces, ClusterRoles, ClusterRoleBindings, nodes, or CRDs). Day-to-day ops
# need read + exec + one-shot-job; admin writes are break-glass territory.
DAYTODAY_RBAC="deploy/gitops/base/operator-daytoday-rbac.yaml"
if [ -f "$DAYTODAY_RBAC" ]; then
  echo "==> $DAYTODAY_RBAC does not grant admin writes"
  dangerous_write="$(yq -N \
    '. | select(.kind == "ClusterRole" and .metadata.name == "bex-operator-day-to-day") |
      .rules[] | select(.verbs[] | test("^(create|update|patch|delete|deletecollection)$")) |
      .resources[]?' \
    "$DAYTODAY_RBAC" \
    | grep -E '^(namespaces|clusterroles|clusterrolebindings|nodes|customresourcedefinitions)$' \
    || true)"
  if [ -n "$dangerous_write" ]; then
    echo "FAIL: bex-operator-day-to-day ClusterRole grants write access to admin resources: $dangerous_write" >&2
    fail=1
  fi
fi

# Tenant-node egress policy guards. The deny policy must
# carve out CNPG-managed pods (cnpg.io/cluster label) so CNPG init/instance
# pods can reach the Kubernetes API (10.96.0.1:443). The workspace label stays
# on CNPG pods (same-workspace isolation needs it), so the fix is a
# DoesNotExist clause in the deny's matchExpressions, not a label removal.
# Deny-overrides-allow means silently removing this exclusion breaks managed
# Postgres on any fresh tenant node — this guard catches that regression in CI.
#
# The label-independent metadata deny selects every apps-namespace endpoint.
# It must explicitly disable default-deny so non-App platform workloads (CNPG,
# backup-purge Jobs, and the autoscaler) retain their ordinary egress. App Pods
# remain default-denied by their operator-managed Kubernetes NetworkPolicy.
EGRESS="deploy/gitops/base/tenant-node-egress.yaml"
if [ -f "$EGRESS" ]; then
  echo "==> $EGRESS CNPG exclusion from node/metadata deny"
  cnpg_excl="$(yq -N \
    'select(.kind == "CiliumNetworkPolicy" and .metadata.name == "deny-tenant-node-and-metadata-egress") |
      .spec.endpointSelector.matchExpressions[] | select(.key == "cnpg.io/cluster") | .operator' \
    "$EGRESS")"
  [ "$cnpg_excl" = "DoesNotExist" ] \
    || { echo "FAIL: deny-tenant-node-and-metadata-egress must exclude cnpg.io/cluster pods (DoesNotExist matchExpression) — CNPG init pods need k8s API reachability (w7/m33)" >&2; fail=1; }

  echo "==> $EGRESS metadata deny does not enable namespace-wide default-deny"
  metadata_deny_shape="$(yq -N \
    'select(.kind == "CiliumNetworkPolicy" and .metadata.name == "deny-metadata-egress-all-pods") |
      [.metadata.namespace,
       (.spec.enableDefaultDeny.egress | tostring),
       (.spec.egressDeny | length | tostring),
       (.spec.egressDeny[0].toCIDR | join(",")),
       ((.spec.egress // []) | length | tostring)] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$metadata_deny_shape" = "default:false:1:169.254.0.0/16:0" ] \
    || { echo "FAIL: deny-metadata-egress-all-pods must deny only metadata without enabling default-deny; got '$metadata_deny_shape'" >&2; fail=1; }

  obsolete_platform_allows="$(yq -N \
    'select(.kind == "CiliumNetworkPolicy" and
      (.metadata.name == "allow-cluster-autoscaler-kube-apiserver" or .metadata.name == "allow-cnpg-kube-apiserver")) |
      .metadata.name' "$EGRESS" | tr '\n' ' ')"
  [ -z "$obsolete_platform_allows" ] \
    || { echo "FAIL: obsolete egress allows remain after disabling metadata-policy default-deny: $obsolete_platform_allows" >&2; fail=1; }

  echo "==> $EGRESS free-plan SMTP deny refuses exactly TCP 25/465/587 (w8/m127)"
  smtp_deny_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "deny-free-plan-smtp-egress") |
      [.spec.endpointSelector.matchLabels."app.bex.co/free-plan",
       (.spec.enableDefaultDeny.egress | tostring),
       (.spec.egressDeny | length | tostring),
       (.spec.egressDeny[0].toEntities | join(",")),
       ([.spec.egressDeny[0].toPorts[].ports[] | .protocol + "/" + .port] | join(",")),
       ((.spec.egress // []) | length | tostring)] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$smtp_deny_shape" = "true:false:1:world:TCP/25,TCP/465,TCP/587:0" ] \
    || { echo "FAIL: deny-free-plan-smtp-egress must select app.bex.co/free-plan=true, keep enableDefaultDeny.egress=false and deny only TCP 25/465/587 to world; got '$smtp_deny_shape'" >&2; fail=1; }

  echo "==> $EGRESS send-only private-ingress deny refuses only workspace-labeled tenant sources (w6/m640, free web services w8/m130)"
  bash scripts/private-ingress-deny-check.sh "$EGRESS" || fail=1
  bash scripts/private-ingress-deny-check.test.sh || fail=1

  # The allow is additive (enableDefaultDeny.egress=false strands no CNPG pod in
  # a namespace without default-deny), it reaches the API server only on 443
  # and the 6443 backend (the control-plane nodes carry the kube-apiserver
  # identity), and no host/remote-node egressDeny ever selects CNPG pods: the
  # control-plane nodes are those entities too (w7/004). The check also runs
  # against the shapes it must refuse, so a weakened check fails here too.
  echo "==> CNPG apiserver allow is additive and reaches the API server on its ports only"
  DSCTL="deploy/gitops/base/datastore-control-egress.yaml"
  cnpg_allow_want="false:Exists:0:1:toEntities,toPorts:kube-apiserver:TCP/443-443,TCP/6443-6443"
  cnpg_allow_shape() {
    yq -N \
      'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "allow-cnpg-apiserver-egress") |
        [(.spec.enableDefaultDeny.egress | tostring),
         (.spec.endpointSelector.matchExpressions[] | select(.key == "cnpg.io/cluster") | .operator),
         ((.spec.egressDeny // []) | length | tostring),
         ((.spec.egress // []) | length | tostring),
         (.spec.egress[0] | keys | sort | join(",")),
         (.spec.egress[0].toEntities | join(",")),
         ([.spec.egress[0].toPorts[].ports[] | .protocol + "/" + .port + "-" + ((.endPort // .port) | tostring)] | join(","))] | join(":")' \
      "$1" | tr -d '\n'
  }
  cnpg_allow_shape_now="$(cnpg_allow_shape "$DSCTL")"
  [ "$cnpg_allow_shape_now" = "$cnpg_allow_want" ] \
    || { echo "FAIL: allow-cnpg-apiserver-egress must select cnpg.io/cluster Exists with enableDefaultDeny.egress=false and no egressDeny, in one rule allowing ONLY kube-apiserver on TCP 443 and 6443 (want '$cnpg_allow_want', got '$cnpg_allow_shape_now'). A rule that enables default-deny strands every CNPG cluster in a namespace without one (ADR043 D8.3); a host/remote-node deny cuts managed Postgres off the API server (w7/004)" >&2; fail=1; }
  for cnpg_allow_mutation in \
    'del(.spec.egress[0].toPorts)' \
    '.spec.egress[0].toPorts[0].ports += [{"port": "10250", "protocol": "TCP"}]' \
    '.spec.egress[0].toPorts[0].ports[1].endPort = 65535' \
    '.spec.egress[0].toPorts[0].ports[0].protocol = "ANY"' \
    '.spec.egress[0].toEntities += ["remote-node"]' \
    '.spec.egress += [{"toEntities": ["host"]}]' \
    '.spec.egressDeny = [{"toEntities": ["host", "remote-node"]}]' \
    '.spec.enableDefaultDeny.egress = true' \
    '.spec.endpointSelector.matchExpressions[0].operator = "DoesNotExist"'; do
    yq "$cnpg_allow_mutation" "$DSCTL" >"$tmp/cnpg-allow-mutated.yaml"
    [ "$(cnpg_allow_shape "$tmp/cnpg-allow-mutated.yaml")" != "$cnpg_allow_want" ] \
      || { echo "FAIL: the allow-cnpg-apiserver-egress check accepts the mutation: $cnpg_allow_mutation" >&2; fail=1; }
  done

  # Cilium's policyCIDRMatchMode=nodes lets CIDR rules select node addresses.
  # Every tenant namespace's allow-internet-egress is 0.0.0.0/0 minus private
  # ranges, so with it a pod the node deny leaves out (CNPG pods, above) would
  # reach every node's public address on every port. The option's only value is
  # `nodes`, so no Cilium install or config this repository holds may name it.
  echo "==> no Cilium install lets CIDR rules select nodes (policyCIDRMatchMode)"
  # cidr_match_mode_hits reads NUL-separated paths and prints those naming it.
  cidr_match_mode_hits() {
    xargs -0 grep -lIE 'policyCIDRMatchMode|policy-cidr-match-mode' || true
  }
  cidr_match_mode_set="$(git ls-files -z -- '*.yml' '*.yaml' '*.sh' '*.json' '*.tf' '*.tpl' '*.py' \
    ':!scripts/gitops-validate.sh' | cidr_match_mode_hits | tr '\n' ' ')"
  [ -z "$cidr_match_mode_set" ] \
    || { echo "FAIL: Cilium's policyCIDRMatchMode lets the tenant namespaces' 0.0.0.0/0 egress allow select node addresses; remove it from: $cidr_match_mode_set" >&2; fail=1; }
  printf '%s\n' "helm upgrade --install cilium \"\$chart\" --set 'policyCIDRMatchMode={nodes}'" >"$tmp/cidr-match-helm.sh"
  printf 'data:\n  policy-cidr-match-mode: nodes\n' >"$tmp/cidr-match-config.yaml"
  for cidr_match_sample in "$tmp/cidr-match-helm.sh" "$tmp/cidr-match-config.yaml"; do
    [ -n "$(printf '%s\0' "$cidr_match_sample" | cidr_match_mode_hits)" ] \
      || { echo "FAIL: the policyCIDRMatchMode check misses $(cat "$cidr_match_sample")" >&2; fail=1; }
  done

  echo "==> sandbox Cilium DNS/FQDN/SNI and lifecycle-server egress boundaries"
  grep -qF -- '--set l7Proxy=true' .github/workflows/app-cluster.yml \
    || { echo "FAIL: sandbox TLS SNI policy requires Cilium l7Proxy=true at cluster bootstrap" >&2; fail=1; }
  # The credential broker's transparent entry (w4/m1208, ADR122 D6) is a
  # CiliumClusterwideEnvoyConfig listener a policy redirects a group sandbox's
  # TCP 443 to; Cilium reads such configs only with envoyConfig.enabled, in
  # production and in the kind matrices that mirror its flags.
  for cilium_install in .github/workflows/app-cluster.yml scripts/verify-egress-gateway.sh scripts/verify-egress-meter.sh scripts/verify-sandbox-transparent-broker.sh; do
    grep -qF -- '--set envoyConfig.enabled=true' "$cilium_install" \
      || { echo "FAIL: $cilium_install must install Cilium with envoyConfig.enabled=true (the sandbox credential broker's transparent listener, w4/m1208)" >&2; fail=1; }
  done
  # helm upgrade returns before the agents roll, and rolls them at all only when
  # cilium-config's checksum is on their templates: production's install
  # stamps it, watches the operator, cilium and cilium-envoy to Ready and
  # checks that the agents read Envoy configs (w4/m1208/t003).
  for roll_check in '--set rollOutCiliumPods=true' '--set operator.rollOutPods=true' 'rollout status "$r"' 'deploy/cilium-operator ds/cilium ds/cilium-envoy' '{.data.enable-envoy-config}' 'test "$envoy_config" = true'; do
    grep -qF -- "$roll_check" .github/workflows/app-cluster.yml \
      || { echo "FAIL: .github/workflows/app-cluster.yml must watch the Cilium roll (cilium, cilium-envoy) and check enable-envoy-config after the install; missing: $roll_check (w4/m1208)" >&2; fail=1; }
  done
  sandbox_selector="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-default-deny") |
      .spec.endpointSelector.matchLabels."app.bex.co/regime"' "$EGRESS" | tr -d '\n')"
  [ "$sandbox_selector" = "sandbox" ] \
    || { echo "FAIL: sandbox egress policy must select app.bex.co/regime=sandbox" >&2; fail=1; }

  structural_positive_rules="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-default-deny") |
      (.spec.egress | length)' "$EGRESS" | tr -d '\n')"
  [ "$structural_positive_rules" = "0" ] \
    || { echo "FAIL: structural sandbox default-deny regained positive egress rules" >&2; fail=1; }

  legacy_selector="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-legacy-allowlist") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/agent-session") | .operator),
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/egress") | .operator)] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$legacy_selector" = "sandbox:DoesNotExist:DoesNotExist" ] \
    || { echo "FAIL: legacy sandbox egress policy must exclude agent sessions and Render-policy sandboxes (bex.co/egress): '$legacy_selector'" >&2; fail=1; }

  # Render's allow-all sandbox posture (w32/m283): any public destination, but
  # only for Pods bex stamped allow-all, never agent sessions, never a private,
  # loopback, link-local or reserved range, and never an entity rule (which
  # would admit nodes or the cluster). The structural deny above still wins.
  allow_all_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-allow-all") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       .spec.endpointSelector.matchLabels."bex.co/egress",
       (.spec.endpointSelector.matchLabels | length | tostring),
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/agent-session") | .operator),
       (.spec.egress | length | tostring),
       (.spec.egress[0].toEndpoints[0].matchLabels."k8s:k8s-app"),
       .spec.egress[0].toPorts[0].ports[0].port,
       (.spec.egress[1].toCIDRSet | map(.cidr) | join(",")),
       ((.spec.egressDeny // []) | length | tostring)] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$allow_all_shape" = "sandbox:allow-all:2:DoesNotExist:2:kube-dns:53:0.0.0.0/0,::/0:0" ] \
    || { echo "FAIL: sandbox-egress-allow-all shape is '$allow_all_shape'" >&2; fail=1; }
  allow_all_excepts="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-allow-all") |
      .spec.egress[1].toCIDRSet[].except[]' "$EGRESS" | sort | paste -sd, -)"
  [ "$allow_all_excepts" = "0.0.0.0/8,10.0.0.0/8,100.64.0.0/10,127.0.0.0/8,169.254.0.0/16,172.16.0.0/12,192.0.0.0/24,192.168.0.0/16,198.18.0.0/15,224.0.0.0/4,240.0.0.0/4,::1/128,fc00::/7,fe80::/10,ff00::/8" ] \
    || { echo "FAIL: sandbox-egress-allow-all except list drifted: '$allow_all_excepts'" >&2; fail=1; }
  if yq -e \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-allow-all") |
      .spec.egress[] | select(has("toEntities") or has("toServices") or has("toCIDR") or has("toFQDNs"))' \
    "$EGRESS" >/dev/null 2>&1; then
    echo "FAIL: sandbox-egress-allow-all carries an entity/service/CIDR/FQDN rule beyond its excepted CIDR set" >&2
    fail=1
  fi

  expected_sandbox_names=$'api.anthropic.com\napi.github.com\napi.openai.com\nfiles.pythonhosted.org\ngithub.com\nobjects.githubusercontent.com\npypi.org\nraw.githubusercontent.com\nregistry.npmjs.org'
  expected_sandbox_dns_names=$'api.anthropic.com\napi.github.com\napi.openai.com\nbex-ssh-gateway.bex-system.svc.cluster.local\nfiles.pythonhosted.org\ngithub.com\nobjects.githubusercontent.com\npypi.org\nraw.githubusercontent.com\nregistry.npmjs.org'
  dns_names="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-legacy-allowlist") |
      .spec.egress[].toPorts[]?.rules.dns[]?.matchName' "$EGRESS" | sort)"
  fqdn_names="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-legacy-allowlist") |
      .spec.egress[].toFQDNs[]?.matchName' "$EGRESS" | sort)"
  sni_names="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-legacy-allowlist") |
      .spec.egress[].toPorts[]?.serverNames[]?' "$EGRESS" | sort)"
  [ "$dns_names" = "$expected_sandbox_dns_names" ] \
    || { echo "FAIL: sandbox dns_names allowlist drifted: $dns_names" >&2; fail=1; }
  for surface in fqdn_names sni_names; do
    actual="${!surface}"
    [ "$actual" = "$expected_sandbox_names" ] \
      || { echo "FAIL: sandbox $surface allowlist drifted: $actual" >&2; fail=1; }
  done
  if yq -e \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and
      (.metadata.name == "sandbox-egress-default-deny" or .metadata.name == "sandbox-egress-legacy-allowlist")) |
      .. | select(tag == "!!str" and (test("\\*") or . == "world" or . == "0.0.0.0/0"))' \
    "$EGRESS" >/dev/null 2>&1; then
    echo "FAIL: sandbox egress policy contains a wildcard/world/public-CIDR allow" >&2
    fail=1
  fi
  sandbox_deny="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-default-deny") |
      [(.spec.egressDeny[0].toEntities | sort | join(",")),
       (.spec.egressDeny[1].toCIDR | sort | join(",")),
       (.spec.egressDeny[2].toCIDR | sort | join(",")),
       .spec.egressDeny[2].toPorts[0].ports[0].port,
       .spec.egressDeny[2].toPorts[0].ports[0].protocol] | join(":")' "$EGRESS" | tr -d '\n')"
  [ "$sandbox_deny" = "host,kube-apiserver,remote-node:169.254.0.0/16,fe80::/10:10.0.0.0/8,100.64.0.0/10,172.16.0.0/12,192.168.0.0/16,fc00::/7:443:TCP" ] \
    || { echo "FAIL: sandbox host/node/metadata/private-rebinding deny is '$sandbox_deny'" >&2; fail=1; }

  # Nothing calls OpenSandbox's execd (w22/m957): no policy admits any identity
  # to a sandbox Pod's 44772 but the edge, and only on a Pod that runs none
  # (sandbox-ports-execd-free-ingress, checked below).
  execd_admitted="$(yq -N -o=json -I=0 'select(.kind == "CiliumClusterwideNetworkPolicy")' "$EGRESS" | jq -r '
    select(.metadata.name != "sandbox-ports-execd-free-ingress" and .metadata.name != "sandbox-ports-edge-egress") |
    select([.spec.ingress[]?, .spec.egress[]? | .toPorts[]?.ports[]? |
      (.port | tonumber) as $p | $p == 44772 or ($p <= 44772 and (.endPort // 0) >= 44772)] | any) |
    .metadata.name' | sort -u | tr '\n' ' ')"
  [ -z "$execd_admitted" ] \
    || { echo "FAIL: these Cilium policies admit a sandbox Pod's 44772, where an old Pod runs execd: $execd_admitted" >&2; fail=1; }

  agent_driver_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-agent-driver-ingress") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       .spec.ingress[0].toPorts[0].ports[0].protocol,
       .spec.ingress[0].toPorts[0].ports[0].port] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$agent_driver_ingress" = "sandbox:bex-system:bex-ssh-gateway:bex-ssh-gateway:TCP:8787" ] \
    || { echo "FAIL: agent-driver ingress identity is '$agent_driver_ingress'" >&2; fail=1; }

  server_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingress | length | tostring),
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingress[0].toPorts | length | tostring),
       .spec.ingress[0].toPorts[0].ports[0].protocol,
       .spec.ingress[0].toPorts[0].ports[0].port] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$server_ingress" = "opensandbox-system:opensandbox-server:1:bex-system:bex-api:bex-api:1:TCP:8077" ] \
    || { echo "FAIL: lifecycle-server ingress identity is '$server_ingress'" >&2; fail=1; }

  exec_gateway_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-exec-gateway-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingressDeny | length | tostring),
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       .spec.ingress[0].toPorts[0].ports[0].protocol,
       .spec.ingress[0].toPorts[0].ports[0].port] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$exec_gateway_ingress" = "bex-system:bex-ssh-gateway:bex-ssh-gateway:4:bex-system:bex-api:bex-api:TCP:8081" ] \
    || { echo "FAIL: sandbox exec-gateway ingress identity is '$exec_gateway_ingress'" >&2; fail=1; }
  exec_gateway_deny_keys="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-exec-gateway-ingress") |
      .spec.ingressDeny[].fromEndpoints[]?.matchExpressions[]?.key' "$EGRESS" | sort)"
  [ "$exec_gateway_deny_keys" = $'k8s:app.kubernetes.io/name\nk8s:io.cilium.k8s.policy.serviceaccount\nk8s:io.kubernetes.pod.namespace' ] \
    || { echo "FAIL: sandbox exec-gateway deny complement drifted: '$exec_gateway_deny_keys'" >&2; fail=1; }

  # Public sandbox ports (w22/m937): the edge reaches /v1/sandboxes Pods on every
  # TCP port but 44772 and no agent-session Pod, and 44772 only on a Pod that
  # runs no execd (bex.co/execd=none, w22/m957), and bex-api's :8095 resolve
  # verb admits the edge alone. Each side is pinned by exact identity.
  sandbox_ports_ingress="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-ingress")' "$EGRESS" | jq -cS '
      {"selector": .spec.endpointSelector, "rules": (.spec.ingress | length), "denies": (.spec.ingressDeny | length),
       "from": .spec.ingress[0].fromEndpoints, "ports": .spec.ingress[0].toPorts}')"
  [ "$sandbox_ports_ingress" = '{"denies":0,"from":[{"matchLabels":{"k8s:app.kubernetes.io/name":"bex-sandbox-ports","k8s:io.cilium.k8s.policy.serviceaccount":"bex-sandbox-ports","k8s:io.kubernetes.pod.namespace":"bex-system"}}],"ports":[{"ports":[{"endPort":44771,"port":"1","protocol":"TCP"},{"endPort":65535,"port":"44773","protocol":"TCP"}]}],"rules":1,"selector":{"matchExpressions":[{"key":"bex.co/sandbox-id","operator":"Exists"},{"key":"bex.co/agent-session","operator":"DoesNotExist"}],"matchLabels":{"app.bex.co/regime":"sandbox"}}}' ] \
    || { echo "FAIL: sandbox-ports ingress is '$sandbox_ports_ingress': only the edge, only /v1/sandboxes Pods, every TCP port but 44772" >&2; fail=1; }
  sandbox_ports_execd_free="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-execd-free-ingress")' "$EGRESS" | jq -cS '
      {"selector": .spec.endpointSelector, "rules": (.spec.ingress | length), "denies": (.spec.ingressDeny | length),
       "from": .spec.ingress[0].fromEndpoints, "ports": .spec.ingress[0].toPorts}')"
  [ "$sandbox_ports_execd_free" = '{"denies":0,"from":[{"matchLabels":{"k8s:app.kubernetes.io/name":"bex-sandbox-ports","k8s:io.cilium.k8s.policy.serviceaccount":"bex-sandbox-ports","k8s:io.kubernetes.pod.namespace":"bex-system"}}],"ports":[{"ports":[{"port":"44772","protocol":"TCP"}]}],"rules":1,"selector":{"matchExpressions":[{"key":"bex.co/sandbox-id","operator":"Exists"},{"key":"bex.co/agent-session","operator":"DoesNotExist"}],"matchLabels":{"app.bex.co/regime":"sandbox","bex.co/execd":"none"}}}' ] \
    || { echo "FAIL: sandbox-ports-execd-free-ingress is '$sandbox_ports_execd_free': only the edge, only 44772, only /v1/sandboxes Pods labelled bex.co/execd=none" >&2; fail=1; }
  sandbox_ports_egress="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-edge-egress")' "$EGRESS" | jq -cS '
      {"selector": .spec.endpointSelector.matchLabels, "rules": (.spec.egress | length),
       "sandbox": .spec.egress[2], "execdFree": .spec.egress[3], "api": .spec.egress[1]}')"
  [ "$sandbox_ports_egress" = '{"api":{"toEndpoints":[{"matchLabels":{"k8s:app.kubernetes.io/name":"bex-api","k8s:io.cilium.k8s.policy.serviceaccount":"bex-api","k8s:io.kubernetes.pod.namespace":"bex-system"}}],"toPorts":[{"ports":[{"port":"8095","protocol":"TCP"}]}]},"execdFree":{"toEndpoints":[{"matchExpressions":[{"key":"k8s:bex.co/sandbox-id","operator":"Exists"},{"key":"k8s:bex.co/agent-session","operator":"DoesNotExist"}],"matchLabels":{"k8s:app.bex.co/regime":"sandbox","k8s:bex.co/execd":"none"}}],"toPorts":[{"ports":[{"port":"44772","protocol":"TCP"}]}]},"rules":4,"sandbox":{"toEndpoints":[{"matchExpressions":[{"key":"k8s:bex.co/sandbox-id","operator":"Exists"},{"key":"k8s:bex.co/agent-session","operator":"DoesNotExist"}],"matchLabels":{"k8s:app.bex.co/regime":"sandbox"}}],"toPorts":[{"ports":[{"endPort":44771,"port":"1","protocol":"TCP"},{"endPort":65535,"port":"44773","protocol":"TCP"}]}]},"selector":{"k8s:app.kubernetes.io/name":"bex-sandbox-ports","k8s:io.cilium.k8s.policy.serviceaccount":"bex-sandbox-ports","k8s:io.kubernetes.pod.namespace":"bex-system"}}' ] \
    || { echo "FAIL: sandbox-ports edge egress is '$sandbox_ports_egress': DNS, bex-api :8095, /v1/sandboxes Pods but 44772, and 44772 of Pods labelled bex.co/execd=none, nothing else" >&2; fail=1; }
  resolver_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-resolver-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingressDeny | length | tostring),
       ([.spec.ingressDeny[].toPorts[0].ports[0].port] | unique | join(",")),
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.ingress[0].fromEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       .spec.ingress[0].toPorts[0].ports[0].protocol,
       .spec.ingress[0].toPorts[0].ports[0].port] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$resolver_ingress" = "bex-system:bex-api:bex-api:4:8095:bex-system:bex-sandbox-ports:bex-sandbox-ports:TCP:8095" ] \
    || { echo "FAIL: sandbox-ports resolver ingress identity is '$resolver_ingress'" >&2; fail=1; }
  resolver_deny_values="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-ports-resolver-ingress") |
      .spec.ingressDeny[].fromEndpoints[]?.matchExpressions[]? | .key + "=" + (.values | join(","))' "$EGRESS" | sort | paste -sd' ' -)"
  [ "$resolver_deny_values" = "k8s:app.kubernetes.io/name=bex-sandbox-ports k8s:io.cilium.k8s.policy.serviceaccount=bex-sandbox-ports k8s:io.kubernetes.pod.namespace=bex-system" ] \
    || { echo "FAIL: sandbox-ports resolver deny complement drifted: '$resolver_deny_values'" >&2; fail=1; }

  credential_gateway_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "agent-credential-gateway-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingressDeny | length | tostring),
       .spec.ingress[0].fromEndpoints[0].matchLabels."app.bex.co/regime",
       (.spec.ingress[0].toPorts[0].ports | map(.protocol + ":" + .port) | join(","))] | join(":")' \
    "$EGRESS" | tr -d '\n')"
  [ "$credential_gateway_ingress" = "bex-system:bex-ssh-gateway:bex-ssh-gateway:2:sandbox:TCP:8082,TCP:8084,TCP:8085" ] \
    || { echo "FAIL: agent credential-gateway ingress identity is '$credential_gateway_ingress'" >&2; fail=1; }
  credential_gateway_deny_key="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "agent-credential-gateway-ingress") |
      .spec.ingressDeny[].fromEndpoints[]?.matchExpressions[]?.key' "$EGRESS" | tr -d '\n')"
  [ "$credential_gateway_deny_key" = "app.bex.co/regime" ] \
    || { echo "FAIL: agent credential-gateway deny complement drifted: '$credential_gateway_deny_key'" >&2; fail=1; }
  credential_gateway_deny_ports="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "agent-credential-gateway-ingress") |
      .spec.ingressDeny[].toPorts[].ports[].port' "$EGRESS" | sort -u | paste -sd, -)"
  [ "$credential_gateway_deny_ports" = "8082,8084,8085" ] \
    || { echo "FAIL: agent credential-gateway deny ports drifted: '$credential_gateway_deny_ports'" >&2; fail=1; }

  # Sandbox credential broker egress & gateway ingress (w2/m535, ADR122 D6):
  # ONLY allow-all and allow-list /v1/sandboxes Pods carrying bex.co/sandbox-group
  # (never deny-all, never agent-session Pods) reach bex-ssh-gateway:8086 and
  # CoreDNS for bex-ssh-gateway.bex-system.svc.cluster.local.
  broker_egress_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-egress") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/egress") | .operator + ":" + ((.values // []) | sort | join(","))),
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/agent-session") | .operator),
       (.spec.endpointSelector.matchExpressions[] | select(.key == "bex.co/sandbox-group") | .operator),
       (.spec.egress | length | tostring),
       .spec.egress[0].toEndpoints[0].matchLabels."k8s:k8s-app",
       .spec.egress[0].toPorts[0].ports[0].port,
       (.spec.egress[0].toPorts[0].rules.dns | map(.matchName) | join(",")),
       .spec.egress[1].toEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.egress[1].toEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.egress[1].toEndpoints[0].matchLabels."k8s:app.kubernetes.io/name",
       .spec.egress[1].toPorts[0].ports[0].protocol,
       .spec.egress[1].toPorts[0].ports[0].port] | join("|")' \
    "$EGRESS" | tr -d '\n')"
  [ "$broker_egress_shape" = "sandbox|In:allow-all,allow-list|DoesNotExist|Exists|2|kube-dns|53|bex-ssh-gateway.bex-system.svc.cluster.local|bex-system|bex-ssh-gateway|bex-ssh-gateway|TCP|8086" ] \
    || { echo "FAIL: sandbox-credential-broker-egress shape drifted: '$broker_egress_shape'" >&2; fail=1; }
  if yq -e \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-egress") |
      .spec.egress[] | select(has("toEntities") or has("toServices") or has("toCIDR") or has("toCIDRSet") or has("toFQDNs"))' \
    "$EGRESS" >/dev/null 2>&1; then
    echo "FAIL: sandbox-credential-broker-egress carries a non-endpoint egress rule" >&2
    fail=1
  fi

  broker_gateway_ingress="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-gateway-ingress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
       (.spec.ingressDeny | length | tostring),
       .spec.ingress[0].fromEndpoints[0].matchLabels."app.bex.co/regime",
       (.spec.ingress[0].fromEndpoints[0].matchExpressions[] | select(.key == "bex.co/egress") | .operator + ":" + ((.values // []) | sort | join(","))),
       (.spec.ingress[0].fromEndpoints[0].matchExpressions[] | select(.key == "bex.co/agent-session") | .operator),
       (.spec.ingress[0].fromEndpoints[0].matchExpressions[] | select(.key == "bex.co/sandbox-group") | .operator),
       (.spec.ingress[0].toPorts[0].ports | map(.protocol + ":" + .port) | join(","))] | join("|")' \
    "$EGRESS" | tr -d '\n')"
  [ "$broker_gateway_ingress" = "bex-system|bex-ssh-gateway|bex-ssh-gateway|5|sandbox|In:allow-all,allow-list|DoesNotExist|Exists|TCP:8086,TCP:8087" ] \
    || { echo "FAIL: sandbox-credential-broker-gateway-ingress drifted: '$broker_gateway_ingress'" >&2; fail=1; }
  broker_gateway_deny_keys="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-gateway-ingress") |
      .spec.ingressDeny[].fromEndpoints[]?.matchExpressions[]?.key' "$EGRESS" | sort | paste -sd, -)"
  [ "$broker_gateway_deny_keys" = "app.bex.co/regime,bex.co/agent-session,bex.co/egress,bex.co/sandbox-group" ] \
    || { echo "FAIL: sandbox-credential-broker-gateway-ingress deny keys drifted: '$broker_gateway_deny_keys'" >&2; fail=1; }
  broker_gateway_deny_ports="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-gateway-ingress") |
      .spec.ingressDeny[].toPorts[].ports[].port' "$EGRESS" | sort -u | paste -sd, -)"
  [ "$broker_gateway_deny_ports" = "8086,8087" ] \
    || { echo "FAIL: sandbox-credential-broker-gateway-ingress deny ports drifted: '$broker_gateway_deny_ports'" >&2; fail=1; }
  # The transparent entry (8087, w4/m1208) is reached only by Cilium's Envoy on
  # a group sandbox's behalf. No egress rule admits it, so a sandbox cannot
  # open it from its own address (the broker refuses that peer too, ADR122 D6).
  if yq -N '.spec.egress[]?.toPorts[]?.ports[]?.port' "$EGRESS" | grep -qx '8087'; then
    echo "FAIL: an egress rule in $EGRESS admits the broker's transparent entry 8087; only Cilium's Envoy may reach it" >&2
    fail=1
  fi

  # The transparent entry's redirect (w4/m1208, ADR122 D6 item 8): only an
  # allow-all group sandbox, never deny-all or an agent session, has exactly
  # its world TCP 443 handed to the broker's listener, over allow-all's own
  # CIDR set; the listener tunnels to :8087 from the node's Cilium address with
  # the Pod's address and original destination, which the broker requires.
  BROKER="deploy/gitops/base/sandbox-credential-broker.yaml"
  echo "==> $BROKER redirects only an allow-all group sandbox's TCP 443 to the broker (w4/m1208)"
  grep -qE '^  - sandbox-credential-broker\.yaml( |$)' deploy/gitops/base/kustomization.yaml \
    || { echo "FAIL: deploy/gitops/base/kustomization.yaml must list sandbox-credential-broker.yaml" >&2; fail=1; }
  redirect_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-redirect") |
      [.spec.endpointSelector.matchLabels."app.bex.co/regime",
       .spec.endpointSelector.matchLabels."bex.co/egress",
       (.spec.endpointSelector.matchLabels | length | tostring),
       ((.spec.endpointSelector.matchExpressions // []) | map(.key + ":" + .operator) | sort | join(",")),
       (.spec.egress | length | tostring),
       (.spec.egress[0] | keys | sort | join(",")),
       (.spec.egress[0].toPorts | length | tostring),
       (.spec.egress[0].toPorts[0] | keys | sort | join(",")),
       (.spec.egress[0].toPorts[0].ports | map(.protocol + "/" + .port) | join(",")),
       .spec.egress[0].toPorts[0].listener.envoyConfig.kind,
       .spec.egress[0].toPorts[0].listener.envoyConfig.name,
       .spec.egress[0].toPorts[0].listener.name,
       (.spec | keys | sort | join(","))] | join("|")' \
    "$BROKER" | tr -d '\n')"
  [ "$redirect_shape" = "sandbox|allow-all|2|bex.co/agent-session:DoesNotExist,bex.co/sandbox-group:Exists|1|toCIDRSet,toPorts|1|listener,ports|TCP/443|CiliumClusterwideEnvoyConfig|sandbox-credential-broker|sandbox-https|egress,endpointSelector" ] \
    || { echo "FAIL: sandbox-credential-broker-redirect shape drifted: '$redirect_shape'" >&2; fail=1; }
  redirect_cidrs="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-credential-broker-redirect") |
      .spec.egress[0].toCIDRSet' "$BROKER")"
  allow_all_cidrs="$(yq -N -o=json -I=0 \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "sandbox-egress-allow-all") |
      .spec.egress[1].toCIDRSet' "$EGRESS")"
  [ -n "$redirect_cidrs" ] && [ "$redirect_cidrs" = "$allow_all_cidrs" ] \
    || { echo "FAIL: sandbox-credential-broker-redirect's toCIDRSet must equal sandbox-egress-allow-all's" >&2; fail=1; }
  envoy_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideEnvoyConfig" and .metadata.name == "sandbox-credential-broker") |
      [.metadata.annotations."cec.cilium.io/use-original-source-address",
       (.spec.backendServices | map(.namespace + "/" + .name + ":" + (.number | join(","))) | join(",")),
       (.spec.resources | map(.name) | join(","))] | join("|")' \
    "$BROKER" | tr -d '\n')"
  [ "$envoy_shape" = "false|bex-system/bex-ssh-gateway:8087|sandbox-https,sandbox-tcp-443,bex-system/bex-ssh-gateway:8087" ] \
    || { echo "FAIL: the sandbox-credential-broker Envoy config drifted (original source off, :8087, its two listeners and the gateway cluster): '$envoy_shape'" >&2; fail=1; }
  # Each listener tunnels to :8087 with both headers, hashed by the sandbox's
  # address so one replica holds all of a sandbox's connections and its cap
  # is the sandbox's (w8-routine/m987). sandbox-https reads the SNI, which an
  # allow-list policy's serverNames needs, and closes a connection that sends
  # none rather than pass it on: Cilium's cilium.bpf_metadata runs after the
  # inspector, and a passed-on connection hangs without it. sandbox-tcp-443
  # reads nothing and names the address, which the broker reads the host of.
  listener_shapes="$(yq -N \
    'select(.kind == "CiliumClusterwideEnvoyConfig" and .metadata.name == "sandbox-credential-broker") |
      .spec.resources[] | select(."@type" == "type.googleapis.com/envoy.config.listener.v3.Listener") |
      [.name,
       ((.listener_filters // []) | map(.name) | join(",")),
       ((.continue_on_listener_filters_timeout // false) | tostring),
       (.filter_chains | length | tostring),
       (.filter_chains[0].filters | map(.name) | join(",")),
       .filter_chains[0].filters[0].typed_config.cluster,
       ((.filter_chains[0].filters[0].typed_config.hash_policy // []) | map(keys | join(",")) | join(",")),
       .filter_chains[0].filters[0].typed_config.tunneling_config.hostname,
       (.filter_chains[0].filters[0].typed_config.tunneling_config.headers_to_add | map(.header.key + "=" + .header.value) | join(","))] | join("|")' \
    "$BROKER")"
  broker_headers="X-Bex-Sandbox-Addr=%DOWNSTREAM_REMOTE_ADDRESS%,X-Bex-Original-Dst=%DOWNSTREAM_LOCAL_ADDRESS%"
  want_listeners="sandbox-https|envoy.filters.listener.tls_inspector|false|1|envoy.filters.network.tcp_proxy|bex-system/bex-ssh-gateway:8087|source_ip|%REQUESTED_SERVER_NAME%:443|$broker_headers
sandbox-tcp-443||false|1|envoy.filters.network.tcp_proxy|bex-system/bex-ssh-gateway:8087|source_ip|%DOWNSTREAM_LOCAL_ADDRESS%|$broker_headers"
  [ "$listener_shapes" = "$want_listeners" ] \
    || { printf 'FAIL: the sandbox-credential-broker listeners drifted:\n%s\nwant:\n%s\n' "$listener_shapes" "$want_listeners" >&2; fail=1; }
  # The cluster hashes as the listeners ask (MAGLEV) and lets a node open as
  # many connections as the gateway holds, so the gateway's caps bind.
  cluster_shape="$(yq -N \
    'select(.kind == "CiliumClusterwideEnvoyConfig" and .metadata.name == "sandbox-credential-broker") |
      .spec.resources[] | select(."@type" == "type.googleapis.com/envoy.config.cluster.v3.Cluster") |
      [.name, .lb_policy,
       (.circuit_breakers.thresholds[0] | [.max_connections, .max_pending_requests, .max_requests] | map(tostring) | join(","))] | join("|")' \
    "$BROKER")"
  [ "$cluster_shape" = "bex-system/bex-ssh-gateway:8087|MAGLEV|16384,16384,16384" ] \
    || { echo "FAIL: the sandbox-credential-broker cluster drifted (MAGLEV, 16384 connections a node): '$cluster_shape'" >&2; fail=1; }
  # A sandbox holds Render's per-sandbox connections on its 443 (4,096 under
  # allow-all, 1,024 under allow-list, render.com/docs/outbound-connections),
  # a replica two allow-all sandboxes at theirs, and its memory limit carries
  # them at 90 KiB a passthrough tunnel beside the 768Mi the rest of the
  # gateway is sized to (ADR122 D6 item 8 Caps, w8-routine/m987).
  GATEWAY="lego/operator/config/ssh/deployment.yaml"
  transparent_sizing="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "ssh-gateway")' "$GATEWAY" | jq -r '
    .spec.template.spec.containers[0] as $c |
    def env($n): [$c.env[]? | select(.name == $n) | .value] | first;
    [env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS"), env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_ALLOW_ALL"),
     env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_ALLOW_LIST"), (env("BEX_SANDBOX_BROKER_TRANSPARENT_MAX_CONNS_PER_POD") // "unset")] as $caps |
    ($c.resources.limits.memory // "") as $mem |
    if ($mem | test("^[0-9]+Mi$")) | not then "limits.memory=\($mem) must be set in Mi"
    elif ($caps | join(",")) != "8192,4096,1024,unset" then "transparent caps \($caps | join(",")), want 8192,4096,1024 and no _PER_POD"
    elif ($mem | rtrimstr("Mi") | tonumber) < 768 + (8192 * 90 / 1024 | ceil) then "8192 transparent connections need \(768 + (8192 * 90 / 1024 | ceil))Mi, the limit is \($mem)"
    else "ok" end')"
  [ "$transparent_sizing" = "ok" ] \
    || { echo "FAIL: $GATEWAY: $transparent_sizing" >&2; fail=1; }
  # An allow-list sandbox's own policy names the same listener (sessionegress).
  for listener_ref in 'brokerEnvoyConfig   = "sandbox-credential-broker"' 'brokerHTTPSListener = "sandbox-https"'; do
    grep -qF -- "$listener_ref" lego/backend/internal/sessionegress/sandbox.go \
      || { echo "FAIL: lego/backend/internal/sessionegress/sandbox.go must name the broker listener of $BROKER: $listener_ref" >&2; fail=1; }
  done

  # Sandbox Broker CA private key custody (w2/m535 t001): cert-manager issues
  # bex-sandbox-broker-ca in bex-system and ONLY bex-ssh-gateway mounts it;
  # bex-api, operator, and sandbox templates must never reference that Secret,
  # and port 8086 must never be exposed on any external Ingress/IngressRoute.
  echo "==> Sandbox Broker CA custody and cluster-internal broker port (w2/m535)"
  for cfg_dir in lego/operator/config/default lego/operator/config/prod; do
    broker_render="$(kubectl kustomize "$cfg_dir")"
    broker_ca_cert="$(yq -N \
      'select(.kind == "Certificate" and .metadata.name == "bex-sandbox-broker-ca") |
        [.metadata.namespace, (.spec.isCA | tostring), .spec.secretName, .spec.issuerRef.name, .spec.privateKey.algorithm] | join(":")' \
      - <<<"$broker_render" | tr -d '\n')"
    [ "$broker_ca_cert" = "bex-system:true:bex-sandbox-broker-ca:bex-selfsigned-issuer:ECDSA" ] \
      || { echo "FAIL: $cfg_dir bex-sandbox-broker-ca Certificate drifted: '$broker_ca_cert'" >&2; fail=1; }
    broker_ca_mounters="$(yq -N \
      'select((.kind == "Deployment" or .kind == "DaemonSet" or .kind == "StatefulSet") and
        ((.spec.template.spec.volumes[]?.secret.secretName == "bex-sandbox-broker-ca") or
         (.spec.template.spec.containers[]?.env[]?.valueFrom.secretKeyRef.name == "bex-sandbox-broker-ca"))) |
        .metadata.name' - <<<"$broker_render" | sed '/^$/d' | sort | paste -sd, -)"
    [ "$broker_ca_mounters" = "bex-ssh-gateway" ] \
      || { echo "FAIL: $cfg_dir bex-sandbox-broker-ca Secret must be mounted ONLY in bex-ssh-gateway, found: '$broker_ca_mounters'" >&2; fail=1; }
    broker_svc_port="$(yq -N \
      'select(.kind == "Service" and .metadata.name == "bex-ssh-gateway") |
        .spec.ports[] | select(.name == "sandbox-broker") | (.port | tostring) + ":" + .targetPort + ":" + .protocol' \
      - <<<"$broker_render" | tr -d '\n')"
    [ "$broker_svc_port" = "8086:sandbox-broker:TCP" ] \
      || { echo "FAIL: $cfg_dir bex-ssh-gateway Service sandbox-broker port drifted: '$broker_svc_port'" >&2; fail=1; }
    broker_transparent_port="$(yq -N \
      'select(.kind == "Service" and .metadata.name == "bex-ssh-gateway") |
        .spec.ports[] | select(.name == "sbx-transparent") | (.port | tostring) + ":" + .targetPort + ":" + .protocol' \
      - <<<"$broker_render" | tr -d '\n')"
    [ "$broker_transparent_port" = "8087:sbx-transparent:TCP" ] \
      || { echo "FAIL: $cfg_dir bex-ssh-gateway Service sbx-transparent port drifted: '$broker_transparent_port' (w4/m1208)" >&2; fail=1; }
    if yq -e \
      'select(.kind == "Ingress" or .kind == "IngressRoute" or .kind == "IngressRouteTCP") |
        .. | select(. == 8086 or . == "8086" or . == "sandbox-broker" or . == 8087 or . == "8087" or . == "sbx-transparent")' \
      - <<<"$broker_render" >/dev/null 2>&1; then
      echo "FAIL: $cfg_dir exposes sandbox-broker port 8086 or its transparent entry 8087 on an external Ingress/IngressRoute" >&2
      fail=1
    fi
  done
  if grep -qF 'bex-sandbox-broker-ca' deploy/opensandbox/batchsandbox-template.yaml lego/operator/config/api/rbac.yaml deploy/gitops/base/tenant-namespace-clusterroles.yaml; then
    echo "FAIL: bex-sandbox-broker-ca private key Secret must never appear in sandbox templates or tenant/API RBAC" >&2
    fail=1
  fi

  server_selector="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
      [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
       .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name"] | join(":")' "$EGRESS" | tr -d '\n')"
  server_ports="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
      .spec.egress[].toPorts[]?.ports[]?.port' "$EGRESS" | sort -nu | paste -sd, -)"
  server_entities="$(yq -N \
    'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
      .spec.egress[].toEntities[]?' "$EGRESS" | sort | paste -sd, -)"
  if [ "$server_selector" != "opensandbox-system:opensandbox-server" ] \
    || [ "$server_ports" != "53,443,6443,8091" ] \
    || [ "$server_entities" != "kube-apiserver" ]; then
    echo "FAIL: lifecycle-server egress is selector=$server_selector ports=$server_ports entities=$server_entities" >&2
    fail=1
  fi

  local_cilium="$(kubectl kustomize deploy/gitops/overlays/local | yq -N \
    'select(.kind == "CiliumClusterwideEnvoyConfig" or .kind == "CiliumClusterwideNetworkPolicy" and
      (.metadata.name == "sandbox-egress-default-deny" or
       .metadata.name == "sandbox-egress-legacy-allowlist" or
       .metadata.name == "sandbox-egress-allow-all" or
       .metadata.name == "sandbox-credential-broker-egress" or
       .metadata.name == "sandbox-credential-broker-gateway-ingress" or
       .metadata.name == "sandbox-credential-broker-redirect" or
       .metadata.name == "opensandbox-server-ingress" or
       .metadata.name == "sandbox-exec-gateway-ingress" or
       .metadata.name == "agent-credential-gateway-ingress" or
       .metadata.name == "sandbox-ports-ingress" or
       .metadata.name == "sandbox-ports-execd-free-ingress" or
       .metadata.name == "sandbox-ports-resolver-ingress" or
       .metadata.name == "sandbox-ports-edge-egress" or
       .metadata.name == "opensandbox-server-egress" or
       .metadata.name == "opensandbox-controller-egress")) |
      .metadata.name' - | tr '\n' ' ')"
  [ -z "$local_cilium" ] \
    || { echo "FAIL: non-Cilium local overlay retained sandbox policy resources: $local_cilium" >&2; fail=1; }
fi

# OpenSandbox lifecycle-server GitOps shape (w3/m35): gVisor + immutable
# dependencies, no shared API key, least-privilege cluster reads, exact ingress,
# and an out-of-band control-plane bearer rendered into the TOML at pod start.
echo "==> hardened OpenSandbox lifecycle server GitOps shape"
opensandbox_render="$(kubectl kustomize deploy/opensandbox)"
opensandbox_runtime="$(yq -N \
  'select(.kind == "RuntimeClass" and .metadata.name == "gvisor") |
    [.handler, .scheduling.nodeSelector."bex.co/pool",
     .scheduling.tolerations[0].key, .scheduling.tolerations[0].value,
     .scheduling.tolerations[0].effect] | join(":")' - <<<"$opensandbox_render" | tr -d '\n')"
[ "$opensandbox_runtime" = "runsc:sandbox:bex.co/sandbox:true:NoSchedule" ] \
  || { echo "FAIL: gVisor RuntimeClass shape is '$opensandbox_runtime'" >&2; fail=1; }

opensandbox_pod="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    [.spec.template.spec.serviceAccountName,
     .spec.template.spec.nodeSelector."bex.co/pool",
     .spec.template.spec.securityContext.runAsNonRoot,
     .spec.template.spec.securityContext.runAsUser,
     .spec.template.spec.securityContext.seccompProfile.type,
     .spec.template.spec.initContainers[0].env[0].valueFrom.secretKeyRef.name,
     .spec.template.spec.initContainers[0].env[0].valueFrom.secretKeyRef.key] | join(":")' \
  - <<<"$opensandbox_render" | tr -d '\n')"
[ "$opensandbox_pod" = "opensandbox-server:platform:true:10001:RuntimeDefault:opensandbox-server-auth:cp_token" ] \
  || { echo "FAIL: lifecycle-server pod hardening is '$opensandbox_pod'" >&2; fail=1; }
opensandbox_config_ref="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    .spec.template.spec.volumes[] | select(.name == "config-template") | .configMap.name' \
  - <<<"$opensandbox_render" | tr -d '\n')"
case "$opensandbox_config_ref" in
  opensandbox-config-*) ;;
  *) echo "FAIL: OpenSandbox config has no content hash to trigger rollout: '$opensandbox_config_ref'" >&2; fail=1 ;;
esac
opensandbox_config_mounts="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    .spec.template.spec.containers[] | select(.name == "server") |
    .volumeMounts[] | select(.name == "rendered-config" or .name == "config-template") |
    [.name, .mountPath, .subPath, .readOnly] | join(":")' \
  - <<<"$opensandbox_render" | sed '/^[[:space:]]*$/d' | sort)"
expected_opensandbox_config_mounts=$'config-template:/etc/opensandbox/batchsandbox-template.yaml:batchsandbox-template.yaml:true\nrendered-config:/etc/opensandbox/sandbox-cluster.toml:sandbox-cluster.toml:true'
[ "$opensandbox_config_mounts" = "$expected_opensandbox_config_mounts" ] \
  || { echo "FAIL: OpenSandbox server config/template mounts can mask packaged files: '$opensandbox_config_mounts'" >&2; fail=1; }

opensandbox_images="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-server") |
    .spec.template.spec | [.initContainers[].image, .containers[].image] | .[]' \
  - <<<"$opensandbox_render")"
if [ "$(wc -l <<<"$opensandbox_images" | tr -d ' ')" -ne 2 ] \
  || grep -q ':latest' <<<"$opensandbox_images" \
  || grep -Evq '^ghcr.io/bex-co/opensandbox-server@sha256:[a-f0-9]{64}$' <<<"$opensandbox_images"; then
  echo "FAIL: lifecycle-server images must use a CI-written digest or fail-closed bootstrap digest: $opensandbox_images" >&2
  fail=1
fi
if ! grep -qE '^    digest: sha256:[a-f0-9]{64}$' deploy/opensandbox/kustomization.yaml \
  || grep -qE '^    newTag:' deploy/opensandbox/kustomization.yaml; then
  echo "FAIL: OpenSandbox GitOps must never expose a mutable bootstrap tag" >&2
  fail=1
fi

opensandbox_cluster_verbs="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "opensandbox-server") |
    .rules[].verbs[]' - <<<"$opensandbox_render" | sort -u | paste -sd, -)"
[ "$opensandbox_cluster_verbs" = "get,list,watch" ] \
  || { echo "FAIL: lifecycle server cluster verbs are '$opensandbox_cluster_verbs', want read-only" >&2; fail=1; }
opensandbox_runtimeclass_rbac="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "opensandbox-server") |
    .rules[] | select(.apiGroups[]? == "node.k8s.io") |
    [(.resources | join(",")), (.resourceNames | join(",")), (.verbs | join(","))] | join(":")' \
  - <<<"$opensandbox_render" | tr -d '\n')"
[ "$opensandbox_runtimeclass_rbac" = "runtimeclasses:gvisor:get" ] \
  || { echo "FAIL: lifecycle server RuntimeClass read is '$opensandbox_runtimeclass_rbac'" >&2; fail=1; }
if yq -e \
  'select(.kind == "ClusterRole" and .metadata.name == "opensandbox-server") |
    .rules[] | select(.resources[]? == "namespaces")' \
  - <<<"$opensandbox_render" >/dev/null 2>&1; then
  echo "FAIL: lifecycle server does not need cluster-wide Namespace reads" >&2
  fail=1
fi
if yq -e \
  'select(.kind == "ClusterRoleBinding" and .roleRef.name == "bex-tenant-sandbox-server")' \
  - <<<"$opensandbox_render" >/dev/null 2>&1; then
  echo "FAIL: mutation-capable tenant sandbox role must never receive a ClusterRoleBinding" >&2
  fail=1
fi

opensandbox_ingress="$(yq -N \
  'select(.kind == "NetworkPolicy" and .metadata.name == "admit-only-bex-api") |
    [.metadata.namespace,
     .spec.podSelector.matchLabels."app.kubernetes.io/name",
     (.spec | has("ingress") | tostring),
     (.spec.ingress | length | tostring)] | join(":")' - <<<"$opensandbox_render" | tr -d '\n')"
[ "$opensandbox_ingress" = "opensandbox-system:opensandbox-server:true:0" ] \
  || { echo "FAIL: lifecycle-server ingress is '$opensandbox_ingress'" >&2; fail=1; }

batchsandbox_shape="$(yq -N \
  '[.metadata.labels."app.bex.co/regime",
    .spec.template.metadata.labels."app.bex.co/regime",
    .spec.template.spec.runtimeClassName,
    .spec.template.spec.automountServiceAccountToken,
    .spec.template.spec.nodeSelector."bex.co/pool",
    .spec.template.spec.tolerations[0].key,
    .spec.template.spec.tolerations[0].value,
    .spec.template.spec.tolerations[0].effect] | join(":")' \
  deploy/opensandbox/batchsandbox-template.yaml | tr -d '\n')"
[ "$batchsandbox_shape" = "sandbox:sandbox:gvisor:false:sandbox:bex.co/sandbox:true:NoSchedule" ] \
  || { echo "FAIL: BatchSandbox security shape is '$batchsandbox_shape'" >&2; fail=1; }
# A sandbox rides out a 300 s node stall instead of the cluster's 45 s, under
# the sandbox MachineHealthCheck's 600 s (w9/m349 t006).
batchsandbox_stall="$(yq -N \
  '[.spec.template.spec.tolerations[] | select(.effect == "NoExecute") | .key + "=" + (.tolerationSeconds | tostring)] | sort | join(",")' \
  deploy/opensandbox/batchsandbox-template.yaml | tr -d '\n')"
[ "$batchsandbox_stall" = "node.kubernetes.io/not-ready=300,node.kubernetes.io/unreachable=300" ] \
  || { echo "FAIL: BatchSandbox node-stall tolerations are '$batchsandbox_stall'" >&2; fail=1; }
# A sandbox from an imported image pulls with its namespace's snapshot pull
# Secret, the same one the controller resumes with (w2/m358).
batchsandbox_pull="$(yq -N '[.spec.template.spec.imagePullSecrets[].name] | join(",")' \
  deploy/opensandbox/batchsandbox-template.yaml | tr -d '\n')"
resume_pull="$(yq -N '.controller.snapshot.resumePullSecret' \
  deploy/gitops/overlays/prod/values/opensandbox-controller.values.yaml | tr -d '\n')"
[ -n "$resume_pull" ] && [ "$batchsandbox_pull" = "$resume_pull" ] \
  || { echo "FAIL: BatchSandbox imagePullSecrets '$batchsandbox_pull' must be the controller's resumePullSecret '$resume_pull'" >&2; fail=1; }
# Both templates keep ndots:1; the hosted one says why (w8/m152).
for batchsandbox_template in \
  deploy/opensandbox/batchsandbox-template.yaml \
  scripts/dev-env/agent/batchsandbox-template.local.yaml; do
  batchsandbox_ndots="$(yq -N \
    '[.spec.template.spec.dnsConfig.options[] | select(.name == "ndots") | .value] | join(",")' \
    "$batchsandbox_template" | tr -d '\n')"
  [ "$batchsandbox_ndots" = "1" ] \
    || { echo "FAIL: $batchsandbox_template must set dnsConfig ndots to \"1\" (got '$batchsandbox_ndots')" >&2; fail=1; }
  # The Pod runs no execd (w22/m957): the label that lets bex-api and Cilium
  # serve 44772 ships with the execd image whose execd exits at once.
  [ "$(yq -N '.spec.template.metadata.labels."bex.co/execd"' "$batchsandbox_template")" = none ] \
    || { echo "FAIL: $batchsandbox_template must label its Pods bex.co/execd: none, as its execd image runs none" >&2; fail=1; }
  # Both keep /tmp on the root filesystem a snapshot and a suspension commit:
  # the sandbox container's one mount under /tmp, read-only, from an emptyDir,
  # keeps gVisor's own tmpfs off /tmp (w4/m819; sandbox-runsc-tmp.yml proves
  # it under the pool's runsc).
  batchsandbox_tmp="$(yq -N '
    .spec.template.spec as $s
    | [$s.containers[] | select(.name == "sandbox") | .volumeMounts[] | select(.mountPath == "/tmp/*")
       | . as $m
       | $m.mountPath + ":" + ($m.readOnly | tostring) + ":"
         + ([$s.volumes[] | select(.name == $m.name) | keys | .[] | select(. != "name")] | join("+"))]
    | join(",")' "$batchsandbox_template" | tr -d '\n')"
  [ "$batchsandbox_tmp" = "/tmp/.bex-keep:true:emptyDir" ] \
    || { echo "FAIL: $batchsandbox_template must mount one read-only emptyDir at /tmp/.bex-keep in its sandbox container (got '$batchsandbox_tmp')" >&2; fail=1; }
done

for required in \
  '[secure_runtime]' \
  'type = "gvisor"' \
  'k8s_runtime_class = "gvisor"' \
  'execd_image = "ghcr.io/bex-co/bex-operator:sandbox-execd-6a40f7aa4f80b7e67a317418d3d8f67facfdf749@sha256:90120e4198e5bd78e076f92fa4dd9d75015f3a4aa5caf298ac8f7d22ced4745e"' \
  '[kubernetes.execd_init_resources]' \
  'limits = { cpu = "500m" }' \
  'requests = { cpu = "100m" }' \
  'auth_token = "Bearer __BEX_CP_TOKEN__"'; do
  # The execd-installer init container's CPU limit is the smallest plan's, so
  # a sandbox pod's CPU quota, which the used-CPU meter bills up to, is its
  # plan's (w22/020).
  grep -qF "$required" deploy/opensandbox/sandbox-cluster.toml \
    || { echo "FAIL: sandbox-cluster.toml lost: $required" >&2; fail=1; }
done
if grep -Eq '^[[:space:]]*(\[egress\]|OPENSANDBOX_(INSECURE_SERVER|SERVER_API_KEY)|api_key[[:space:]]*=)' \
  deploy/opensandbox/sandbox-cluster.toml deploy/opensandbox/server-in-cluster.yaml; then
  echo "FAIL: OpenSandbox config restored the gVisor-incompatible sidecar or a shared/insecure server credential" >&2
  fail=1
fi
if ! grep -qF 'ARG OPENSANDBOX_SERVER_VERSION=0.2.2' deploy/opensandbox/server.Dockerfile \
  || ! grep -qF 'COPY requirements.lock' deploy/opensandbox/server.Dockerfile \
  || ! grep -qF 'opensandbox-server==${OPENSANDBOX_SERVER_VERSION}' deploy/opensandbox/server.Dockerfile \
  || ! grep -qxF 'opensandbox-server==0.2.2' deploy/opensandbox/requirements.lock \
  || grep -qE '^FROM .*:latest' deploy/opensandbox/server.Dockerfile; then
  echo "FAIL: OpenSandbox server package/base image must stay deliberately pinned" >&2
  fail=1
fi
if grep -Ev '^[[:space:]]*(#.*|$|[A-Za-z0-9_.-]+==[^[:space:]]+)$' deploy/opensandbox/requirements.lock >/dev/null; then
  echo "FAIL: OpenSandbox requirements.lock contains an unpinned dependency" >&2
  fail=1
fi
# The Docker runtime keeps execd, which its provider may call; the Kubernetes
# one stamps the hosted template, labelled as running none (w22/m957).
for legacy_config in deploy/opensandbox/sandbox.toml deploy/opensandbox/sandbox-k8s.toml; do
  legacy_execd='ghcr.io/bex-co/bex-operator:sandbox-execd-f5d392cb0355ab80f64039c2747c944dda50d258@sha256:fd36ca3618430c682788ffa902b2d061940b3b07912fad58a01d179af667eeea'
  [ "$legacy_config" = deploy/opensandbox/sandbox.toml ] \
    || legacy_execd='ghcr.io/bex-co/bex-operator:sandbox-execd-6a40f7aa4f80b7e67a317418d3d8f67facfdf749@sha256:90120e4198e5bd78e076f92fa4dd9d75015f3a4aa5caf298ac8f7d22ced4745e'
  for required in \
    'LEGACY LOCAL-DEV ONLY' \
    "execd_image = \"$legacy_execd\"" \
    'image = "opensandbox/egress:v1.0.12@sha256:ddf92e8f303c5715c8bbe8f346af80d7f14efaef6d760add92bf50e558b06c2a"'; do
    grep -qF "$required" "$legacy_config" \
      || { echo "FAIL: $legacy_config lost legacy-path pin/guard: $required" >&2; fail=1; }
  done
done
for legacy_start in scripts/start-opensandbox.sh scripts/start-opensandbox-k8s.sh; do
  grep -qF 'uvx --from opensandbox-server==0.2.2' "$legacy_start" \
    || { echo "FAIL: $legacy_start must pin opensandbox-server" >&2; fail=1; }
done

opensandbox_app="$(yq -N \
  'select(.kind == "Application" and .metadata.name == "opensandbox-server") |
    [.metadata.annotations."argocd.argoproj.io/sync-wave", .spec.source.path] | join(":")' \
  deploy/gitops/base/opensandbox-server.yaml | tr -d '\n')"
[ "$opensandbox_app" = "2:deploy/opensandbox" ] \
  || { echo "FAIL: OpenSandbox GitOps Application is '$opensandbox_app'" >&2; fail=1; }

opensandbox_controller_render="$(helm template opensandbox-controller \
  deploy/gitops/charts/opensandbox-controller -n opensandbox-system \
  -f deploy/gitops/base/values/opensandbox-controller.values.yaml \
  -f deploy/gitops/overlays/prod/values/opensandbox-controller.values.yaml)"
controller_image="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-controller-manager") |
    .spec.template.spec.containers[0].image' - <<<"$opensandbox_controller_render" | tr -d '\n')"
# The deploy workflow rebuilds and pins this patched controller by digest on
# every rollout, so validate the trusted repository/tag and immutable shape.
if ! grep -Eq '^ghcr\.io/bex-co/opensandbox-controller:v0\.2\.0-bex-snapjobns-terminalpod@sha256:[0-9a-f]{64}$' \
    <<<"$controller_image"; then
  echo "FAIL: OpenSandbox patched controller image is '$controller_image'" >&2
  fail=1
fi
controller_args="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-controller-manager") |
    .spec.template.spec.containers[0].args[]' - <<<"$opensandbox_controller_render")"
# w3/m405 t004: a platform-node drain never leaves the controller with no
# replica: two of them, one leader, and a budget that evicts one at a time.
controller_ha="$(for kind in Deployment PodDisruptionBudget; do
  yq -N "select(.kind == \"$kind\" and .metadata.name == \"opensandbox-controller-manager\") |
    (.spec.replicas // .spec.maxUnavailable)" - <<<"$opensandbox_controller_render"
done | paste -sd, -)"
[ "$controller_ha" = "2,1" ] && grep -qFx -- '--leader-elect' <<<"$controller_args" \
  || { echo "FAIL: production OpenSandbox controller is not 2 leader-elected replicas with a maxUnavailable 1 budget (replicas,maxUnavailable = '$controller_ha')" >&2; fail=1; }
# w3/m807: deploy.yml rebuilds and digest-pins bex's freeze-first
# image-committer on every rollout alongside the patched controller, so validate
# the trusted repository/tag and immutable digest shape.
if ! grep -Eq '^--image-committer-image=ghcr\.io/bex-co/opensandbox-controller:image-committer-v0\.1\.0-bex-freezefirst@sha256:[0-9a-f]{64}$' \
    <<<"$controller_args"; then
  echo "FAIL: production OpenSandbox controller image-committer arg is missing or untrusted" >&2
  fail=1
fi
for required in \
  '--snapshot-job-namespace=opensandbox-snapshot' \
  '--snapshot-registry=zot.bex-registry.svc:5000/snapshots' \
  '--snapshot-registry-insecure=true' \
  '--snapshot-push-secret=bex-snapshot-push' \
  '--resume-pull-secret=bex-snapshot-pull' \
  '--containerd-socket-path=/run/containerd/containerd.sock'; do
  grep -qFx -- "$required" <<<"$controller_args" \
    || { echo "FAIL: production OpenSandbox controller lost: $required" >&2; fail=1; }
done
# w3/m42 t002: snapshot transport is ENABLED with per-workspace scoping — the
# push credential lives only in the privileged job namespace and each tenant's
# resume-pull Secret is minted per `<ws>-sandbox` by the operator
# (SandboxNamespaceRegistryReconciler). The resume secret name must stay in
# lockstep with registry.SnapshotPullSecretName.
controller_cluster_verbs="$(yq -N \
  'select(.kind == "ClusterRole") | .rules[].verbs[]' - <<<"$opensandbox_controller_render" | sort -u | paste -sd, -)"
[ "$controller_cluster_verbs" = "get,list,watch" ] \
  || { echo "FAIL: OpenSandbox controller cluster verbs are '$controller_cluster_verbs', want informer-only" >&2; fail=1; }
controller_system_mutations="$(yq -N \
  'select(.kind == "Role" and .metadata.namespace == "opensandbox-system") |
    .rules[].resources[]' - <<<"$opensandbox_controller_render" | sort -u | paste -sd, -)"
[ "$controller_system_mutations" = "events,leases" ] \
  || { echo "FAIL: controller system-namespace mutation resources are '$controller_system_mutations'" >&2; fail=1; }
if yq -e \
  'select(.kind == "ClusterRole" and
    (.metadata.name == "opensandbox-manager-role" or .metadata.name == "bex-tenant-sandbox-controller")) |
    .rules[] | select(.resources[]? == "secrets")' \
  - <<<"$(printf '%s\n%s' "$opensandbox_controller_render" "$(kubectl kustomize deploy/gitops/base)")" >/dev/null 2>&1; then
  echo "FAIL: OpenSandbox controller has Secret access while snapshot credential flags are disabled" >&2
  fail=1
fi
if yq -e \
  'select(.kind == "ClusterRoleBinding" and
    (.roleRef.name == "bex-tenant-sandbox-controller" or .roleRef.name == "bex-tenant-sandbox-server"))' \
  - <<<"$(printf '%s\n%s' "$opensandbox_controller_render" "$opensandbox_render")" >/dev/null 2>&1; then
  echo "FAIL: an OpenSandbox mutation role received a ClusterRoleBinding" >&2
  fail=1
fi
if yq -e \
  'select(.kind == "RoleBinding" and .metadata.namespace == "opensandbox-system" and
    (.roleRef.name == "bex-tenant-sandbox-controller" or .roleRef.name == "bex-tenant-sandbox-server"))' \
  - <<<"$opensandbox_render" >/dev/null 2>&1; then
  echo "FAIL: OpenSandbox mutation roles must not create Pods in the credential-bearing system namespace" >&2
  fail=1
fi
sandbox_bind_roles="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "bex-api-namespaces") |
    .rules[] | select(.verbs[]? == "bind") | .resourceNames[]' \
  deploy/gitops/base/bex-api-namespace-rbac.yaml | sort)"
expected_sandbox_bind_roles=$'bex-operator-snapshot-pull\nbex-tenant-api\nbex-tenant-operator\nbex-tenant-sandbox-api\nbex-tenant-sandbox-controller\nbex-tenant-sandbox-server\nbex-tenant-ssh-gateway'
[ "$sandbox_bind_roles" = "$expected_sandbox_bind_roles" ] \
  || { echo "FAIL: namespace reconciler bind allowlist is '$sandbox_bind_roles'" >&2; fail=1; }
# bex-api's sandbox-namespace read (w10/m497) stays pods get/list and is bound
# only per namespace: never a ClusterRoleBinding.
sandbox_api_rules="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "bex-tenant-sandbox-api") |
    .rules[] | [(.apiGroups | join(",")), (.resources | sort | join(",")), (.verbs | sort | join(","))] | join(":")' \
  deploy/gitops/base/tenant-namespace-clusterroles.yaml | sed '/^$/d')"
[ "$sandbox_api_rules" = ":pods:get,list" ] \
  || { echo "FAIL: bex-tenant-sandbox-api grants '$sandbox_api_rules', want pods get,list only" >&2; fail=1; }
if yq -e 'select(.kind == "ClusterRoleBinding" and .roleRef.name == "bex-tenant-sandbox-api")' \
  - <<<"$(kubectl kustomize deploy/gitops/base)" >/dev/null 2>&1; then
  echo "FAIL: bex-tenant-sandbox-api received a ClusterRoleBinding" >&2
  fail=1
fi
namespace_rolebinding_verbs="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "bex-api-namespaces") |
    .rules[] | select(.resources[]? == "rolebindings") | .verbs[]' \
  deploy/gitops/base/bex-api-namespace-rbac.yaml | sort | paste -sd, -)"
[ "$namespace_rolebinding_verbs" = "create,delete,get,list,update" ] \
  || { echo "FAIL: namespace reconciler RoleBinding verbs are '$namespace_rolebinding_verbs'" >&2; fail=1; }
namespace_object_verbs="$(yq -N \
  'select(.kind == "ClusterRole" and .metadata.name == "bex-api-namespaces") |
    .rules[] | select(.verbs[]? != "bind") |
    [(.resources | sort | join("+")), (.verbs | sort | join(","))] | join(":")' \
  deploy/gitops/base/bex-api-namespace-rbac.yaml | sed '/^$/d' | sort)"
expected_namespace_object_verbs=$'ciliumnetworkpolicies:create,delete,get,update\nlimitranges+resourcequotas:create,get,list,update\nnamespaces:create,delete,get,list,update\nnetworkpolicies:create,delete,get,list,update\nrolebindings:create,delete,get,list,update'
[ "$namespace_object_verbs" = "$expected_namespace_object_verbs" ] \
  || { echo "FAIL: namespace reconciler object verbs drifted: '$namespace_object_verbs'" >&2; fail=1; }
namespace_admission_render="$(kubectl kustomize deploy/gitops/base | yq \
  'select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    (.metadata.name == "bex-api-tenant-namespaces" or .metadata.name == "bex-api-tenant-namespace-objects" or
     .metadata.name == "bex-api-session-egress" or .metadata.name == "bex-api-sandbox-egress"))')"
namespace_admission_objects="$(yq -N \
  '[.kind, .metadata.name,
    (.metadata.annotations."argocd.argoproj.io/sync-wave" // ""),
    (.spec.failurePolicy // ""),
    ((.spec.validationActions // []) | join(","))] | join(":")' \
  - <<<"$namespace_admission_render" | sort)"
expected_namespace_admission_objects=$'ValidatingAdmissionPolicy:bex-api-sandbox-egress:-3:Fail:\nValidatingAdmissionPolicy:bex-api-session-egress:-3:Fail:\nValidatingAdmissionPolicy:bex-api-tenant-namespace-objects:-3:Fail:\nValidatingAdmissionPolicy:bex-api-tenant-namespaces:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-api-sandbox-egress:-2::Deny,Audit\nValidatingAdmissionPolicyBinding:bex-api-session-egress:-2::Deny,Audit\nValidatingAdmissionPolicyBinding:bex-api-tenant-namespace-objects:-2::Deny,Audit\nValidatingAdmissionPolicyBinding:bex-api-tenant-namespaces:-2::Deny,Audit'
[ "$namespace_admission_objects" = "$expected_namespace_admission_objects" ] \
  || { echo "FAIL: namespace admission policy/binding shape drifted" >&2; fail=1; }
namespace_rbac_waves="$(yq -N \
  'select((.kind == "ClusterRole" or .kind == "ClusterRoleBinding") and .metadata.name == "bex-api-namespaces") |
    [.kind, .metadata.annotations."argocd.argoproj.io/sync-wave"] | join(":")' \
  deploy/gitops/base/bex-api-namespace-rbac.yaml | sort)"
expected_namespace_rbac_waves=$'ClusterRole:-1\nClusterRoleBinding:-1'
[ "$namespace_rbac_waves" = "$expected_namespace_rbac_waves" ] \
  || { echo "FAIL: NamespaceReconciler RBAC must sync only after its admission boundary" >&2; fail=1; }
for required_guard in \
  "request.userInfo.username == 'system:serviceaccount:bex-system:bex-api'" \
  "matches('^tea-[0-9a-v]{20}$')" \
  "variables.target.metadata.name == variables.workspace + '-sandbox'" \
  "metadata.?labels['pod-security.kubernetes.io/enforce'].orValue('') == 'baseline'" \
  "(variables.regime == 'sandbox' &&" \
  "metadata.?labels['pod-security.kubernetes.io/enforce'].orValue('') == 'privileged'))" \
  "request.resource.resource != 'networkpolicies'" \
  "variables.target.metadata.name == 'default-deny'" \
  "variables.target.metadata.name in ['allow-same-namespace', 'allow-dns-egress', 'allow-opensandbox-server-execd']" \
  "variables.target.metadata.name.matches('^agent-session-egress-[a-f0-9]{16}$')" \
  "annotations['bex.co/model-endpoint']" \
  "!has(rule.toCIDR) && !has(rule.toCIDRSet) && !has(rule.toEntities)" \
  "rule.toPorts[0].ports[0].port == '443'" \
  "(!has(rule.toPorts[0].listener) ||" \
  "rule.toPorts[0].listener.?envoyConfig.?name.orValue('') == 'sandbox-credential-broker' &&" \
  "!has(rule.toPorts[0].listener.priority)))" \
  "rule.toPorts[0].ports[0].port == '8082'" \
  "rule.toPorts[0].ports[0].port == '8084'" \
  "annotations['bex.co/egress-posture'].orValue('') == 'full'" \
  "annotations['bex.co/egress-posture'].orValue('') in ['', 'full']" \
  "filter(rule, has(rule.toFQDNs)).size() == (variables.full ? 0 : 1)" \
  "filter(rule, has(rule.toEndpoints)).size() == (variables.full ? 4 : 3)" \
  "(variables.full && rule.toPorts[0].ports[0].port == '8085')" \
  "rule.toPorts[0].ports[0].port == '8085').size() == (variables.full ? 1 : 0)" \
  "variables.build ? variables.model == ''" \
  "rule.toPorts[0].ports[0].port == '8084').size() == (variables.build ? 0 : 1)" \
  "variables.model in ['" \
  "request.resource.resource != 'rolebindings'" \
  "request.operation == 'DELETE'" \
  "variables.target.metadata.name == variables.target.roleRef.name" \
  "variables.target.roleRef.name == 'bex-tenant-operator'" \
  "variables.target.roleRef.name == 'bex-tenant-sandbox-server'" \
  "variables.target.roleRef.name in ['bex-tenant-sandbox-server', 'bex-tenant-sandbox-controller', 'bex-tenant-ssh-gateway', 'bex-operator-snapshot-pull', 'bex-tenant-sandbox-api']" \
  "variables.target.roleRef.name == 'bex-tenant-sandbox-api' &&" \
  "variables.target.subjects[0].name == 'opensandbox-controller-manager'"; do
  grep -qF "$required_guard" deploy/gitops/base/bex-api-namespace-admission.yaml \
    || { echo "FAIL: NamespaceReconciler admission guard lost: $required_guard" >&2; fail=1; }
done
# bex-api-session-egress admits a session's model endpoint, and refuses a
# direct FQDN/SNI rule, from one provider list (three copies); each must equal
# sessionegress's modelProviderDomains, or a profile whose host is missing fails
# every create with "sandbox create failed".
providers() { grep -oE "[\"'][a-z0-9.-]+[\"']" | tr -d "\"'" | sort | paste -sd, -; }
go_providers="$(grep -E '^[[:space:]]*modelProviderDomains = \[\]string\{' lego/backend/internal/sessionegress/policy.go | providers)"
admitted_lists="$(grep -oE "\['api\.anthropic\.com'[^]]*\]" deploy/gitops/base/bex-api-namespace-admission.yaml || true)"
[ -n "$go_providers" ] && [ "$(grep -c . <<<"$admitted_lists")" = 3 ] \
  || { echo "FAIL: expected modelProviderDomains in sessionegress/policy.go and 3 provider lists in bex-api-session-egress" >&2; fail=1; }
while IFS= read -r admitted; do
  [ "$(providers <<<"$admitted")" = "$go_providers" ] \
    || { echo "FAIL: bex-api-session-egress provider list $admitted != sessionegress modelProviderDomains [$go_providers]" >&2; fail=1; }
done <<<"$admitted_lists"
sandbox_pod_admission_render="$(kubectl kustomize deploy/gitops/base | yq \
  'select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    .metadata.name == "bex-sandbox-pods")')"
sandbox_pod_admission_objects="$(yq -N \
  '[.kind, .metadata.name,
    (.metadata.annotations."argocd.argoproj.io/sync-wave" // ""),
    (.spec.failurePolicy // ""),
    ((.spec.validationActions // []) | join(","))] | join(":")' \
  - <<<"$sandbox_pod_admission_render" | sort)"
expected_sandbox_pod_admission_objects=$'ValidatingAdmissionPolicy:bex-sandbox-pods:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-sandbox-pods:-2::Deny,Audit'
[ "$sandbox_pod_admission_objects" = "$expected_sandbox_pod_admission_objects" ] \
  || { echo "FAIL: sandbox Pod admission policy/binding shape drifted" >&2; fail=1; }
sandbox_pod_admission_rule="$(yq -N \
  'select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-pods") |
    [.spec.matchConstraints.resourceRules[0].resources[0],
     (.spec.matchConstraints.resourceRules[0].operations | sort | join(",")),
     .spec.matchConstraints.namespaceSelector.matchLabels."app.bex.co/regime"] | join(":")' \
  - <<<"$sandbox_pod_admission_render" | tr -d '\n')"
[ "$sandbox_pod_admission_rule" = "pods:CREATE,UPDATE:sandbox" ] \
  || { echo "FAIL: sandbox Pod admission match is '$sandbox_pod_admission_rule'" >&2; fail=1; }
# w9/m1116: bex-sandbox-pods is a sandbox namespace's Pod Security floor, so it
# also checks the containers an ephemeral-containers update adds.
sandbox_pod_admission_resources="$(yq -N \
  'select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-pods") |
    .spec.matchConstraints.resourceRules[0].resources | join(",")' \
  - <<<"$sandbox_pod_admission_render" | tr -d '\n')"
[ "$sandbox_pod_admission_resources" = "pods,pods/ephemeralcontainers" ] \
  || { echo "FAIL: sandbox Pod admission must match pods and pods/ephemeralcontainers (got '$sandbox_pod_admission_resources')" >&2; fail=1; }
for required_guard in \
  "object.metadata.?labels['app.bex.co/regime'].orValue('') == 'sandbox'" \
  "object.spec.runtimeClassName in ['gvisor', variables.dockerRuntimeClass]" \
  "(variables.docker && c.name == 'sandbox' && cap in variables.dockerCapabilities)" \
  "variables.securityContexts.all(s," \
  "!object.spec.?hostNetwork.orValue(false)" \
  "object.spec.?securityContext.?sysctls.orValue([]).all(s, s.name in variables.safeSysctls)" \
  "c.?ports.orValue([]).all(p, p.?hostPort.orValue(0) == 0)" \
  "object.spec.automountServiceAccountToken == false" \
  "object.spec.nodeSelector['bex.co/pool'] == 'sandbox'" \
  "request.operation != 'CREATE' || !has(object.spec.nodeName)" \
  "object.metadata.?labels['bex.co/sandbox-group'].orValue('').matches('^sbg-[0-9a-v]{20}\$')" \
  "object.metadata.?labels['bex.co/agent-session'].orValue('') == ''" \
  "object.metadata.?labels['bex.co/sandbox-group'].orValue('') == oldObject.metadata.?labels['bex.co/sandbox-group'].orValue('')" \
  "object.metadata.?labels['bex.co/sandbox-id'].orValue('') == oldObject.metadata.?labels['bex.co/sandbox-id'].orValue('')" \
  "object.metadata.?labels['bex.co/workspace'].orValue('') == oldObject.metadata.?labels['bex.co/workspace'].orValue('')" \
  "object.metadata.?labels['bex.co/agent-session'].orValue('') == oldObject.metadata.?labels['bex.co/agent-session'].orValue('')" \
  "object.metadata.?labels['bex.co/egress'].orValue('') == oldObject.metadata.?labels['bex.co/egress'].orValue('')" \
  "object.metadata.?labels['bex.co/execd'].orValue('') == oldObject.metadata.?labels['bex.co/execd'].orValue('')" \
  "(has(v.persistentVolumeClaim) && v.persistentVolumeClaim.claimName == 'shared-filesystems'))" \
  "m.?subPath.orValue('').matches('^sfs-[0-9a-v]{20}\$')"; do
  grep -qF "$required_guard" deploy/gitops/base/sandbox-pod-admission.yaml \
    || { echo "FAIL: sandbox Pod admission guard lost: $required_guard" >&2; fail=1; }
done
if grep -qF "oldObject.metadata.?labels['bex.co/sandbox-group'].orValue('') == ''" deploy/gitops/base/sandbox-pod-admission.yaml; then
  echo "FAIL: sandbox-pod-admission allows adding bex.co/sandbox-group on UPDATE (ADR123 F4)" >&2
  fail=1
fi

# w6/m888 (ADR104 § Shared filesystems): bex-sandbox-claims decides what the
# shared-filesystems claim a sandbox Pod may mount can be. A sandbox namespace
# holds only shared-filesystems on bex-sfs (ReadWriteMany, no volume, data
# source or selector at creation), only the PV controller binds it, and
# bex-sfs serves no other namespace. Its envtest is
# lego/operator/internal/controller/sandbox_claim_admission_test.go.
echo "==> sandbox claim admission (bex-sandbox-claims) and the shared-filesystems store"
sandbox_claim_admission_render="$(kubectl kustomize deploy/gitops/base | yq \
  'select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    .metadata.name == "bex-sandbox-claims")')"
sandbox_claim_admission_objects="$(yq -N \
  '[.kind, .metadata.name,
    (.metadata.annotations."argocd.argoproj.io/sync-wave" // ""),
    (.spec.failurePolicy // ""),
    ((.spec.validationActions // []) | join(","))] | join(":")' \
  - <<<"$sandbox_claim_admission_render" | sort)"
expected_sandbox_claim_admission_objects=$'ValidatingAdmissionPolicy:bex-sandbox-claims:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-sandbox-claims:-2::Deny,Audit'
[ "$sandbox_claim_admission_objects" = "$expected_sandbox_claim_admission_objects" ] \
  || { echo "FAIL: sandbox claim admission policy/binding shape drifted" >&2; fail=1; }
# Every namespace, not a namespaceSelector: bex-sfs must be refused outside
# sandbox namespaces too.
sandbox_claim_admission_rule="$(yq -N \
  'select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-sandbox-claims") |
    [.spec.matchConstraints.resourceRules[0].resources[0],
     (.spec.matchConstraints.resourceRules[0].operations | sort | join(",")),
     ((.spec.matchConstraints.namespaceSelector // {}) | length)] | join(":")' \
  - <<<"$sandbox_claim_admission_render" | tr -d '\n')"
[ "$sandbox_claim_admission_rule" = "persistentvolumeclaims:CREATE,UPDATE:0" ] \
  || { echo "FAIL: sandbox claim admission match is '$sandbox_claim_admission_rule'" >&2; fail=1; }
for required_guard in \
  "namespaceObject.metadata.?labels['app.bex.co/regime'].orValue('') == 'sandbox'" \
  "object.spec.?storageClassName.orValue('') == 'bex-sfs'" \
  "variables.sandbox || !variables.sfsClass" \
  "object.metadata.name == 'shared-filesystems' && variables.sfsClass" \
  "object.spec.accessModes == ['ReadWriteMany']" \
  "!has(object.spec.dataSource) && !has(object.spec.dataSourceRef) && !has(object.spec.selector)" \
  "request.operation == 'CREATE' ? object.spec.?volumeName.orValue('') == ''" \
  "object.spec.?volumeName.orValue('') == variables.oldVolumeName" \
  "request.userInfo.username == 'system:serviceaccount:kube-system:persistent-volume-binder'"; do
  grep -qF "$required_guard" deploy/gitops/base/sandbox-claim-admission.yaml \
    || { echo "FAIL: sandbox claim admission guard lost: $required_guard" >&2; fail=1; }
done
# The bex-sfs class provisions a claim as its own namespace's directory and
# never deletes or chmods one; only sandbox nodes run the node plugin.
sfs_render="$(kubectl kustomize deploy/gitops/base)"
sfs_class="$(yq -N 'select(.kind == "StorageClass" and .metadata.name == "bex-sfs") |
  [.provisioner, .parameters.server, .parameters.share, .parameters.subDir, .parameters.onDelete,
   .parameters.mountPermissions, ((.parameters | keys) | length), .reclaimPolicy, .volumeBindingMode,
   (.mountOptions | join(","))] | join("|")' - <<<"$sfs_render" | tr -d '\n')"
[ "$sfs_class" = 'nfs.csi.k8s.io|sfs-store.bex-sfs.svc.cluster.local|/|${pvc.metadata.namespace}|retain|0|5|Delete|Immediate|nfsvers=4.2,hard' ] \
  || { echo "FAIL: the bex-sfs StorageClass is '$sfs_class'" >&2; fail=1; }
sfs_csi="$(yq -N '
  (select(.kind == "Deployment" and .metadata.name == "bex-sfs-csi-controller") |
    [.spec.template.spec.hostNetwork, .spec.template.spec.nodeSelector."bex.co/pool",
     (.spec.template.spec.containers[] | select(.name == "csi-provisioner") | .args | contains(["--extra-create-metadata=true"]))] | join(",")),
  (select(.kind == "DaemonSet" and .metadata.name == "bex-sfs-csi-node") |
    [.spec.template.spec.hostNetwork, .spec.template.spec.nodeSelector."bex.co/pool"] | join(",")),
  (select(.kind == "CSIDriver" and .metadata.name == "nfs.csi.k8s.io") | [.spec.attachRequired, .spec.fsGroupPolicy] | join(","))
' - <<<"$sfs_render" | sed '/^$/d' | tr '\n' '|')"
[ "$sfs_csi" = 'true,platform,true|true,sandbox|false,None|' ] \
  || { echo "FAIL: the shared-filesystems CSI driver is '$sfs_csi' (want hostNetwork controller on platform with --extra-create-metadata, hostNetwork node plugin on sandbox only, no attach, no fsGroup changes)" >&2; fail=1; }
# The store's volume: LUKS like the disk classes, XFS with project quotas,
# kept if its claim goes. Its passphrase Secret is the claim's name plus
# -luks: volumeClaimTemplate "data" of StatefulSet sfs-store, replica 0.
sfs_store_class="$(yq -N 'select(.kind == "StorageClass" and .metadata.name == "bex-sfs-store") |
  [.provisioner, .parameters."csi.storage.k8s.io/fstype", (.mountOptions | join(",")), .reclaimPolicy,
   .allowVolumeExpansion, .volumeBindingMode,
   .parameters."csi.storage.k8s.io/node-publish-secret-name", .parameters."csi.storage.k8s.io/node-publish-secret-namespace"] | join("|")' \
  - <<<"$sfs_render" | tr -d '\n')"
[ "$sfs_store_class" = 'csi.hetzner.cloud|xfs|prjquota|Retain|true|WaitForFirstConsumer|${pvc.name}-luks|${pvc.namespace}' ] \
  || { echo "FAIL: the bex-sfs-store StorageClass is '$sfs_store_class'" >&2; fail=1; }
sfs_store_render="$(kubectl kustomize lego/operator/config/sfs-store)"
sfs_store_claim="$(yq -N 'select(.kind == "StatefulSet" and .metadata.name == "sfs-store") |
  .metadata.namespace + "/" + .spec.volumeClaimTemplates[0].metadata.name + "-" + .metadata.name + "-0-luks:" +
  .spec.volumeClaimTemplates[0].spec.storageClassName' - <<<"$sfs_store_render" | tr -d '\n')"
sfs_store_secret="$(sed -n 's/^namespace="${BEX_SFS_NAMESPACE:-\(.*\)}"$/\1/p' scripts/ops/sfs-store-secret.sh)/$(sed -n 's/^secret_name="\(.*\)"$/\1/p' scripts/ops/sfs-store-secret.sh)"
[ "$sfs_store_claim" = "$sfs_store_secret:bex-sfs-store" ] \
  || { echo "FAIL: the store's claim needs Secret '$sfs_store_claim' on bex-sfs-store, but scripts/ops/sfs-store-secret.sh mints '$sfs_store_secret'" >&2; fail=1; }
grep -qx 'key="encryption-passphrase"' scripts/ops/sfs-store-secret.sh \
  || { echo "FAIL: scripts/ops/sfs-store-secret.sh must mint hcloud-csi's key encryption-passphrase" >&2; fail=1; }
# NFS only from the nodes; the agent only from bex-api and Prometheus.
sfs_store_ingress="$(yq -N '
  (select(.kind == "CiliumNetworkPolicy" and .metadata.name == "sfs-store-nfs-ingress") |
    .spec.ingress[] | [(.fromEntities | sort | join(",")), (.toPorts[].ports[] | .port + "/" + .protocol)] | join(":")),
  (select(.kind == "NetworkPolicy" and .metadata.name == "sfs-store-ingress") |
    .spec.ingress[] | [(.from[0].namespaceSelector.matchLabels."kubernetes.io/metadata.name"),
      (.from[0].podSelector.matchLabels."app.kubernetes.io/name" // "*"), (.ports[] | .port)] | join(":"))
' - <<<"$sfs_store_render" | sed '/^$/d' | tr '\n' '|')"
[ "$sfs_store_ingress" = 'host,remote-node:2049/TCP|bex-system:bex-api:8080|monitoring:*:9100|' ] \
  || { echo "FAIL: the store's ingress is '$sfs_store_ingress'" >&2; fail=1; }
controller_egress_selector="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-controller-egress") |
    [.spec.endpointSelector.matchLabels."k8s:io.kubernetes.pod.namespace",
     .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount",
     .spec.endpointSelector.matchLabels."k8s:app.kubernetes.io/name",
     .spec.egress[0].toEntities[0],
     (.spec.egress[0].toPorts[0].ports | map(.port) | sort | join(","))] | join(":")' \
  "$EGRESS" | tr -d '\n')"
[ "$controller_egress_selector" = "opensandbox-system:opensandbox-controller-manager:opensandbox:kube-apiserver:443,6443" ] \
  || { echo "FAIL: OpenSandbox controller egress is '$controller_egress_selector'" >&2; fail=1; }
server_policy_identities="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and
    (.metadata.name == "opensandbox-server-ingress" or .metadata.name == "opensandbox-server-egress")) |
    [.metadata.name,
     .spec.endpointSelector.matchLabels."k8s:io.cilium.k8s.policy.serviceaccount"] | join(":")' \
  "$EGRESS" | sed '/^$/d' | sort)"
expected_server_policy_identities=$'opensandbox-server-egress:opensandbox-server\nopensandbox-server-ingress:opensandbox-server'
[ "$server_policy_identities" = "$expected_server_policy_identities" ] \
  || { echo "FAIL: lifecycle-server Cilium policy identities drifted: '$server_policy_identities'" >&2; fail=1; }
server_callback_identity="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
    .spec.egress[] | select(.toEndpoints[0].matchLabels."k8s:io.kubernetes.pod.namespace" == "bex-system") |
    .toEndpoints[0].matchLabels."k8s:io.cilium.k8s.policy.serviceaccount"' \
  "$EGRESS" | tr -d '\n')"
[ "$server_callback_identity" = "bex-api" ] \
  || { echo "FAIL: lifecycle-server callback lost bex-api ServiceAccount identity" >&2; fail=1; }
server_dns_names="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-server-egress") |
    .spec.egress[].toPorts[]?.rules.dns[]?.matchName' \
  "$EGRESS" | sed '/^$/d' | sort | paste -sd, -)"
expected_server_dns_names='bex-api.bex-system.svc.cluster.local,bex-api.bex-system.svc.opensandbox-system.svc.cluster.local,bex-api.bex-system.svc.svc.cluster.local'
[ "$server_dns_names" = "$expected_server_dns_names" ] \
  || { echo "FAIL: lifecycle-server DNS allowlist drifted: '$server_dns_names'" >&2; fail=1; }
controller_dns_rules="$(yq -N \
  'select(.kind == "CiliumClusterwideNetworkPolicy" and .metadata.name == "opensandbox-controller-egress") |
    .spec.egress[].toPorts[]? | select(has("rules")) | .rules.dns[]?.matchName' \
  "$EGRESS" | sed '/^$/d' | wc -l | tr -d ' ')"
[ "$controller_dns_rules" = "0" ] \
  || { echo "FAIL: OpenSandbox controller regained a raw DNS egress rule" >&2; fail=1; }
controller_pod_identity="$(yq -N \
  'select(.kind == "Deployment" and .metadata.name == "opensandbox-controller-manager") |
    [.metadata.namespace, .spec.template.spec.serviceAccountName,
     .spec.template.metadata.labels."app.kubernetes.io/name"] | join(":")' \
  - <<<"$opensandbox_controller_render" | tr -d '\n')"
[ "$controller_pod_identity" = "opensandbox-system:opensandbox-controller-manager:opensandbox" ] \
  || { echo "FAIL: rendered OpenSandbox controller identity drifted: '$controller_pod_identity'" >&2; fail=1; }
if kubectl kustomize deploy/gitops/overlays/local | yq -e \
  'select(.kind == "Application" and .metadata.name == "opensandbox-server")' - >/dev/null 2>&1; then
  echo "FAIL: local overlay must omit the gVisor/Cilium-only OpenSandbox server" >&2
  fail=1
fi
for required in \
  'build-args: OPENSANDBOX_SERVER_VERSION=0.2.2' \
  '${{ env.OPENSANDBOX_IMAGE }}@${{ steps.build_opensandbox.outputs.digest }}' \
  '${{ env.OPENSANDBOX_CONTROLLER_IMAGE }}@${{ steps.build_opensandbox_controller.outputs.digest }}' \
  'file: lego/agent-image/Dockerfile' \
  '${{ env.AGENT_SANDBOX_IMAGE }}@${{ steps.build_agent_sandbox.outputs.digest }}' \
  'AGENT_DIGEST: ${{ needs.build.outputs.agent_sandbox_digest }}' \
  'grep -qF "value: ${AGENT_SANDBOX_IMAGE}@${AGENT_DIGEST}"' \
  'group: bex-production-deploy' \
  'bash scripts/ops/deploy-superseded.sh "$GITHUB_SHA"' \
  'refusing stale digest write-back' \
  '[[ "$digest" =~ ^sha256:[0-9a-f]{64}$ ]]' \
  'grep -qF "digest: ${OPENSANDBOX_DIGEST}"' \
  'grep -qF "tag: ${OPENSANDBOX_CONTROLLER_TAG}@${CONTROLLER_DIGEST}"' \
  'deploy/opensandbox/kustomization.yaml' \
  'git push origin HEAD:main' \
  'bash scripts/ops/opensandbox-server-secret.sh' \
  'wait for OpenSandbox control plane' \
  'BEX_EXPECTED_OPENSANDBOX_IMAGE' \
  'OPENSANDBOX_CONTROLLER_TAG: v0.2.0-bex-snapjobns-terminalpod' \
  'BEX_EXPECTED_OPENSANDBOX_CONTROLLER_IMAGE: ${{ env.OPENSANDBOX_CONTROLLER_IMAGE }}:${{ env.OPENSANDBOX_CONTROLLER_TAG }}@${{ needs.build.outputs.opensandbox_controller_digest }}' \
  'rollout restart' \
  'for deployment in opensandbox-controller-manager opensandbox-server' \
  '.status.availableReplicas'; do
  grep -qF "$required" .github/workflows/deploy.yml \
    || { echo "FAIL: deploy workflow lost OpenSandbox supply-chain/secret step: $required" >&2; fail=1; }
done
controller_digest_pattern='r"(?m)^(\s+tag: [^@\s]+@sha256:)[0-9a-f]{64}$"'
for path in .github/workflows/deploy.yml scripts/ops/deploy-superseded.sh; do
  grep -qF "$controller_digest_pattern" "$path" \
    || { echo "FAIL: $path hard-codes or omits the generated controller digest matcher" >&2; fail=1; }
  # w6/m470: both generated-field checks know bex.yaml's two SNI proxy pins.
  for proxy in kv-sni-proxy pg-sni-proxy; do
    grep -qF "r\"(?m)^(\\s+- ${proxy}=[^@\\n]+@sha256:)[0-9a-f]{64}\$\"" "$path" \
      || { echo "FAIL: $path omits the generated ${proxy} digest matcher (w6/m470)" >&2; fail=1; }
  done
done
if grep -qF 'git reset --soft HEAD~1' .github/workflows/deploy.yml; then
  echo "FAIL: deploy workflow restored the broken digest write-back retry" >&2
  fail=1
fi
bash -n scripts/ops/opensandbox-server-secret.sh \
  || { echo "FAIL: opensandbox-server-secret.sh is not valid shell" >&2; fail=1; }
grep -qF '"path":"/data/api_key"' scripts/ops/opensandbox-server-secret.sh \
  || { echo "FAIL: OpenSandbox Secret convergence no longer removes the legacy shared api_key" >&2; fail=1; }
# w8/248: the lifecycle server is one Recreate replica, so a restart is a window
# with no sandbox API. A deploy made three: the Secret mirror, Argo's digest
# roll and the wait step. The two scripted ones now happen only when needed.
grep -qF 'bex.co/cp-token-secret-version' scripts/ops/opensandbox-server-secret.sh \
  || { echo "FAIL: the OpenSandbox Secret mirror no longer stamps the Secret version on the server's pod template" >&2; fail=1; }
if grep -q 'rollout restart' scripts/ops/opensandbox-server-secret.sh; then
  echo "FAIL: the OpenSandbox Secret mirror restarts the lifecycle server on every deploy again (w8/248)" >&2
  fail=1
fi
grep -qF 'opensandbox_converged "$deployment" 180 && continue' .github/workflows/deploy.yml \
  || { echo "FAIL: deploy workflow restarts the OpenSandbox control plane without first checking that it converged (w8/248)" >&2; fail=1; }
bash -n scripts/ops/verify-sandbox-isolation.sh \
  || { echo "FAIL: verify-sandbox-isolation.sh is not valid shell" >&2; fail=1; }
for required_probe in \
  'api.github.com' \
  '169.254.169.254' \
  'learned approved public IP with approved SNI' \
  'private Kubernetes API target with approved SNI' \
  'sandbox to Kubernetes API' \
  'same-workspace peer 44772' \
  'cross-workspace peer 44772' \
  'nothing listens on 44772 of a Pod that runs no execd' \
  'lifecycle-server namespace + ServiceAccount + workload identity to a sandbox'"'"'s 44772' \
  'digest-pinned execd or unexpectedly gained an egress sidecar' \
  'bex-api label spoof on the default ServiceAccount' \
  'bex-api namespace + ServiceAccount + workload identity' \
  'sandbox-ports edge identity to a sandbox'"'"'s user port' \
  'sandbox-ports edge identity to execd' \
  'sandbox-ports edge identity to the user'"'"'s server on 44772 of a Pod that runs no execd' \
  'sandbox-ports edge identity to 44772 of a Pod that may run execd' \
  'sandbox-ports label spoof on the default ServiceAccount to a sandbox'"'"'s user port' \
  'a same-workspace App to a sandbox'"'"'s user port' \
  'Traefik'"'"'s namespace and ServiceAccount to a sandbox'"'"'s user port' \
  'lifecycle-server DNS exfiltration' \
  'controller DNS exfiltration' \
  'NamespaceReconciler admission boundary' \
  'sandbox PSS downgrade' \
  'arbitrary sandbox NetworkPolicy' \
  'sandbox Pod admission allowed non-sandbox node placement' \
  'sandbox Pod admission allowed automatic ServiceAccount-token mounting' \
  'sandbox Pod admission allowed omission of the sandbox regime identity' \
  'sandbox baseline Pod Security allowed a hostPath mount' \
  'admission boundary allowed relabeling kube-system' \
  'needs at least one rule' \
  'preflight_cluster' \
  'BEX_PREFLIGHT_ONLY' \
  'pods --subresource=exec' \
  'preflight-only mode made no fixture or API mutation' \
  'hardening resource' \
  'enable-l7-proxy' \
  'unique DNS-exfiltration query' \
  'setup-phase package registry' \
  'agent-phase package registry' \
  'agent-phase tenant allowlisted destination' \
  'agent-phase non-allowlisted destination' \
  'agent-phase same-workspace cross-sandbox isolation' \
  'session egress admission allowed a public CIDR escape hatch' \
  'sandbox egress admission allowed a public CIDR escape hatch' \
  'allow-all reaches a public non-HTTPS port' \
  'deny-all public HTTPS by IP' \
  'allow-list non-HTTPS port to the approved address' \
  'approved FQDN through the libc resolver' \
  'approved FQDN fetched by name over HTTPS' \
  'bex-api-session-egress' \
  'Hubble drops do not contain the unique denied DNS-exfiltration query' \
  'unix:///var/run/cilium/hubble.sock' \
  'hubble observe'; do
  grep -qF "$required_probe" scripts/ops/verify-sandbox-isolation.sh \
    || { echo "FAIL: sandbox isolation verifier lost probe: $required_probe" >&2; fail=1; }
done
for required_agent_probe in \
  'BEX_VERIFY_AGENT_DRIVER' \
  'POST "/v1/agent-sessions?ownerId=$BEX_WORKSPACE_A"' \
  'batchsandbox_by_label "$namespace" "bex.co/agent-session=$session"' \
  'peer sandbox to agent driver' \
  'gateway label spoof on the default ServiceAccount to agent driver' \
  'gateway workload identity to agent driver health endpoint' \
  'gateway workload identity to agent driver UI-message SSE endpoint' \
  'gateway workload identity cannot access a raw ACP launch route' \
  'agent driver refuses a standalone real-key launch' \
  'agent driver exposes no raw ACP launcher'; do
  grep -qF "$required_agent_probe" scripts/ops/verify-sandbox-isolation.sh \
    || { echo "FAIL: sandbox isolation verifier lost m37 probe: $required_agent_probe" >&2; fail=1; }
done

# The retention probe (ADR047 D12, w22/m413) rides the agent leg and is opt-in.
for required_retention_probe in \
  'BEX_VERIFY_AGENT_RETENTION' \
  'verify_agent_retention "$fixture_dir/owner-a.curl" "$agent_session_id"' \
  'verify_agent_retention_released "$namespace_a"'; do
  grep -qF "$required_retention_probe" scripts/ops/verify-sandbox-isolation.sh \
    || { echo "FAIL: sandbox isolation verifier lost the retention probe: $required_retention_probe" >&2; fail=1; }
done
for required_retention_check in \
  '/v1/agent-sessions/$session/interrupt' \
  'the stopped turn'"'"'s disk was not kept' \
  'did not start from the retained image' \
  'the canceled session left images in the registry'; do
  grep -qF "$required_retention_check" scripts/ops/lib/verify-agent-retention.sh \
    || { echo "FAIL: the retention probe lost a check: $required_retention_check" >&2; fail=1; }
done
grep -qF 'BEX_VERIFY_AGENT_RETENTION="${BEX_VERIFY_AGENT_RETENTION:-0}"' scripts/ops/verify-sandbox-isolation-live.sh \
  || { echo "FAIL: the live wrapper does not pass BEX_VERIFY_AGENT_RETENTION on" >&2; fail=1; }
grep -qF "BEX_VERIFY_AGENT_RETENTION: \${{ inputs.verify_agent_retention && '1' || '0' }}" .github/workflows/isolation-matrix.yml \
  || { echo "FAIL: isolation-matrix.yml lost the verify_agent_retention input" >&2; fail=1; }

# Untrusted-execution boundary (w2/m59, ADR039 O-01/O-02). These assertions are
# intentionally source-level as well as covered by kustomize rendering above:
# they fail if an environment value, selector, or deny rule silently drifts.
echo "==> m59 dedicated untrusted-execution boundary"
BUILD_BOUNDARY="deploy/gitops/base/build-boundary.yaml"
build_ns_shape="$(yq -N 'select(.kind == "Namespace" and .metadata.name == "bex-build") | [.metadata.labels."app.bex.co/execution-boundary", .metadata.labels."pod-security.kubernetes.io/enforce", .metadata.labels."pod-security.kubernetes.io/audit", .metadata.labels."pod-security.kubernetes.io/warn"] | join(":")' "$BUILD_BOUNDARY")"
if [ "$build_ns_shape" != "untrusted:privileged:restricted:restricted" ]; then
  echo "FAIL: bex-build namespace boundary/PSS labels drifted: '$build_ns_shape'" >&2
  fail=1
fi

# Cross-namespace finalization inventories every operator-owned build artifact
# before releasing the App finalizer. Keep the extra list/delete authority
# namespaced to bex-build and pin the exact resource/verb set so it cannot drift
# into a broader Secret, ServiceAccount, or Pod grant.
build_credential_rbac="$(yq -N 'select(.kind == "Role" and .metadata.name == "bex-build-credentials" and .metadata.namespace == "bex-build") | .rules[] | [(.resources | sort | join(",")), (.verbs | sort | join(","))] | join(":")' "$BUILD_BOUNDARY" | sed '/^[[:space:]]*$/d' | sort)"
if [ "$build_credential_rbac" != $'pods:delete,get,list\nsecrets,serviceaccounts:create,delete,get,list,patch,update' ]; then
  echo "FAIL: bex-build-credentials must remain exactly scoped to Pod inventory/delete and Secret/ServiceAccount lifecycle; got '$build_credential_rbac'" >&2
  fail=1
fi

for manifest in lego/operator/config/manager/manager.yaml lego/operator/config/api/deployment.yaml; do
  build_ns_env="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_BUILD_NAMESPACE") | .value' "$manifest")"
  if [ "$build_ns_env" != "bex-build" ]; then
    echo "FAIL: $manifest has BEX_BUILD_NAMESPACE='$build_ns_env', want bex-build" >&2
    fail=1
  fi
done

# w1/m68 F3: bex-api is deployed behind Traefik, so it MUST know which peers may
# assert a client IP. Unset, every IP-keyed budget (above all the m67 pre-auth
# failure limiter) keys on the Traefik pod IP, giving the whole internet one
# shared bucket — an anonymous flood then 429s every uncached login. The value
# must equal the cluster's pod CIDR; an empty or drifted value is the bug.
cluster_pod_cidr="$(yq -N 'select(.kind == "Cluster") | .spec.clusterNetwork.pods.cidrBlocks[]' infra/clusterapi/overlays/hetzner-caph/cluster.yaml | head -1)"
api_proxy_cidrs="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_TRUSTED_PROXY_CIDRS") | .value' lego/operator/config/api/deployment.yaml)"
if [ -z "$api_proxy_cidrs" ]; then
  echo "FAIL: bex-api deployment must set BEX_TRUSTED_PROXY_CIDRS — behind Traefik an empty set collapses every client onto one shared rate-limit bucket (w1/m68 F3)" >&2
  fail=1
elif [ "$api_proxy_cidrs" != "$cluster_pod_cidr" ]; then
  echo "FAIL: bex-api BEX_TRUSTED_PROXY_CIDRS='$api_proxy_cidrs' but the cluster pod CIDR is '$cluster_pod_cidr' — a wrong trust set is worse than none (it lets the named range spoof X-Forwarded-For)" >&2
  fail=1
fi

# w6/m132: the ssh IngressRouteTCP and the gateway Deployment are two halves of
# one contract. If Traefik wraps the connection in a PROXY header (proxyProtocol
# set on the route) but the gateway is not told to strip it
# (BEX_SSH_PROXY_PROTOCOL_TRUSTED_CIDRS unset), the binary header is fed into the
# SSH version exchange and the handshake never sends KEXINIT — a silent, total
# loss of `ssh <svc>@ssh.bex.co`. w4/m82 shipped exactly that half-done change
# (sender on, receiver off), unnoticed for weeks. Assert the two stay in lockstep.
ssh_proxy_version="$(yq -N 'select(.kind == "IngressRouteTCP" and .metadata.name == "ssh-gateway") | .spec.routes[].services[].proxyProtocol.version' lego/operator/config/ssh/ingressroutetcp.yaml | head -1)"
ssh_proxy_cidrs="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SSH_PROXY_PROTOCOL_TRUSTED_CIDRS") | .value' lego/operator/config/ssh/deployment.yaml)"
if [ -n "$ssh_proxy_version" ] && [ "$ssh_proxy_version" != "null" ]; then
  if [ -z "$ssh_proxy_cidrs" ]; then
    echo "FAIL: ssh-gateway IngressRouteTCP sends PROXY protocol v$ssh_proxy_version but the gateway Deployment does not set BEX_SSH_PROXY_PROTOCOL_TRUSTED_CIDRS — the un-stripped header breaks the SSH handshake before KEXINIT (w6/m132)" >&2
    fail=1
  elif [ "$ssh_proxy_cidrs" != "$cluster_pod_cidr" ]; then
    echo "FAIL: ssh-gateway BEX_SSH_PROXY_PROTOCOL_TRUSTED_CIDRS='$ssh_proxy_cidrs' but Traefik forwards from the cluster pod CIDR '$cluster_pod_cidr' — a wrong trust set means the real client PROXY header is refused as untrusted (w6/m132)" >&2
    fail=1
  fi
fi

# w6/m482, w6/152: a terminating gateway keeps accepting for
# BEX_SSH_ACCEPT_WINDOW while Traefik still routes new connections to it, then
# keeps its open sessions for BEX_SSH_SHUTDOWN_TIMEOUT (Render's one hour) and
# gives the ended ones 10 s to say why. The window must be set, and the pod's
# grace period must cover all three, or the kubelet SIGKILLs a draining pod and
# cuts every session it holds; the roll must start each new pod before it
# stops an old one; and readiness must be the probe that fails at SIGTERM.
ssh_deploy=lego/operator/config/ssh/deployment.yaml
ssh_env() { yq -N ".spec.template.spec.containers[] | select(.name == \"ssh-gateway\") | .env[]? | select(.name == \"$1\") | .value" "$ssh_deploy"; }
# A whole number of s, m or h in seconds; nothing for any other spelling.
ssh_seconds() {
  [[ "$1" =~ ^([0-9]+)([smh])$ ]] || return 0
  case "${BASH_REMATCH[2]}" in
    s) echo $(( 10#${BASH_REMATCH[1]} )) ;;
    m) echo $(( 10#${BASH_REMATCH[1]} * 60 )) ;;
    h) echo $(( 10#${BASH_REMATCH[1]} * 3600 )) ;;
  esac
}
ssh_shutdown="$(ssh_env BEX_SSH_SHUTDOWN_TIMEOUT)"
ssh_window="$(ssh_env BEX_SSH_ACCEPT_WINDOW)"
ssh_grace="$(yq -N '.spec.template.spec.terminationGracePeriodSeconds' "$ssh_deploy")"
ssh_unavailable="$(yq -N '.spec.strategy.rollingUpdate.maxUnavailable' "$ssh_deploy")"
ssh_ready_path="$(yq -N '.spec.template.spec.containers[] | select(.name == "ssh-gateway") | .readinessProbe.httpGet.path' "$ssh_deploy")"
ssh_shutdown_s="$(ssh_seconds "$ssh_shutdown")"
ssh_window_s="$(ssh_seconds "$ssh_window")"
if ! [[ "$ssh_window_s" =~ ^[0-9]+$ ]] || [ "$ssh_window_s" -lt 1 ]; then
  echo "FAIL: ssh-gateway BEX_SSH_ACCEPT_WINDOW='$ssh_window' must be a positive duration in whole s, m or h, or a new connection Traefik routes to a terminating gateway is closed before the SSH banner (w6/152)" >&2
  fail=1
elif ! [[ "$ssh_shutdown_s" =~ ^[0-9]+$ ]] || ! [[ "$ssh_grace" =~ ^[0-9]+$ ]] || [ "$ssh_grace" -lt $(( ssh_window_s + ssh_shutdown_s + 30 )) ]; then
  echo "FAIL: ssh-gateway terminationGracePeriodSeconds='$ssh_grace' must be at least BEX_SSH_ACCEPT_WINDOW='$ssh_window' plus BEX_SSH_SHUTDOWN_TIMEOUT='$ssh_shutdown' plus 30 s, or the kubelet kills a draining gateway mid-session (w6/m482, w6/152)" >&2
  fail=1
fi
if [ "$ssh_unavailable" != "0" ] || [ "$ssh_ready_path" != "/readyz" ]; then
  echo "FAIL: ssh-gateway rollingUpdate.maxUnavailable='$ssh_unavailable' and readinessProbe path='$ssh_ready_path', want 0 and /readyz so a release starts new pods first and a draining pod leaves the Service (w6/m482)" >&2
  fail=1
fi

# w2/m90: the Web Shell Ingress and the shared bex-shell-ticket Secret wiring are
# one activation contract. The route alone is not enough (m55 shipped it; the
# edge stayed dark until the Secret existed). Keep the public host/path, the
# gateway listener addr, and both Deployments' optional Secret refs in lockstep
# so a future manifest edit cannot silently strand wss://ssh.bex.co/shell again.
shell_ingress_host="$(yq -N 'select(.kind == "Ingress" and .metadata.name == "ssh-shell") | .spec.rules[0].host' lego/operator/config/ssh/ingress-shell.yaml)"
shell_ingress_path="$(yq -N 'select(.kind == "Ingress" and .metadata.name == "ssh-shell") | .spec.rules[0].http.paths[0].path' lego/operator/config/ssh/ingress-shell.yaml)"
shell_ingress_port="$(yq -N 'select(.kind == "Ingress" and .metadata.name == "ssh-shell") | .spec.rules[0].http.paths[0].backend.service.port.number' lego/operator/config/ssh/ingress-shell.yaml)"
shell_ws_addr="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SHELL_WS_ADDR") | .value' lego/operator/config/ssh/deployment.yaml)"
shell_gw_secret="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SHELL_TICKET_SECRET") | .valueFrom.secretKeyRef.name' lego/operator/config/ssh/deployment.yaml)"
shell_api_secret="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SHELL_TICKET_SECRET") | .valueFrom.secretKeyRef.name' lego/operator/config/api/deployment.yaml)"
shell_api_ws_url="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[].env[]? | select(.name == "BEX_SHELL_WS_URL") | .value' lego/operator/config/api/deployment.yaml)"
if [ "$shell_ingress_host" != "ssh.bex.co" ] || [ "$shell_ingress_path" != "/shell" ] || [ "$shell_ingress_port" != "8080" ]; then
  echo "FAIL: ssh-shell Ingress is host='$shell_ingress_host' path='$shell_ingress_path' port='$shell_ingress_port', want ssh.bex.co /shell → 8080 (w2/m90)" >&2
  fail=1
fi
if [ "$shell_ws_addr" != ":8080" ]; then
  echo "FAIL: gateway BEX_SHELL_WS_ADDR='$shell_ws_addr', want :8080 to match the ssh-shell Ingress backend (w2/m90)" >&2
  fail=1
fi
if [ "$shell_gw_secret" != "bex-shell-ticket" ] || [ "$shell_api_secret" != "bex-shell-ticket" ]; then
  echo "FAIL: Web Shell ticket Secret refs are gateway='$shell_gw_secret' api='$shell_api_secret', want both bex-shell-ticket (w2/m90)" >&2
  fail=1
fi
if [ "$shell_api_ws_url" != "wss://ssh.bex.co/shell" ]; then
  echo "FAIL: bex-api BEX_SHELL_WS_URL='$shell_api_ws_url', want wss://ssh.bex.co/shell (w2/m90)" >&2
  fail=1
fi

# w3-routine/252: production's BEX_SSH_HOST comes from Git, so a rebuild cannot
# lose it again. The 2026-12-18 rebuild dropped the hand-made bex-ssh ConfigMap
# and every paid service lost sshAddress and its Shell tab for days.
echo "==> bex-ssh host declared in config/prod and read by bex-api (w3-routine/252)"
prod_ssh_host="$(yq -N 'select(.kind == "ConfigMap" and .metadata.name == "bex-ssh" and .metadata.namespace == "bex-system") | .data.host' - <<<"$prod_operator_render" | tr -d '\n')"
prod_api_ssh_ref="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-api") |
  .spec.template.spec.containers[].env[]? | select(.name == "BEX_SSH_HOST") |
  .valueFrom.configMapKeyRef.name + "/" + .valueFrom.configMapKeyRef.key' - <<<"$prod_operator_render" | tr -d '\n')"
if [ "$prod_ssh_host" != "$shell_ingress_host" ]; then
  echo "FAIL: config/prod's ConfigMap bex-system/bex-ssh host is '$prod_ssh_host', want '$shell_ingress_host' (the gateway's public host); without it no paid service has sshAddress" >&2
  fail=1
fi
if [ "$prod_api_ssh_ref" != "bex-ssh/host" ]; then
  echo "FAIL: bex-api BEX_SSH_HOST reads '$prod_api_ssh_ref' in config/prod, want ConfigMap bex-ssh key host" >&2
  fail=1
fi
if yq -e 'select(.kind == "ConfigMap" and .metadata.name == "bex-ssh")' - <<<"$default_operator_render" >/dev/null 2>&1; then
  echo "FAIL: config/default renders ConfigMap bex-ssh; local clusters have no public SSH gateway, so it stays prod-only" >&2
  fail=1
fi

deny_types="$(yq -N 'select(.kind == "NetworkPolicy" and .metadata.name == "default-deny" and .metadata.namespace == "bex-build") | .spec.policyTypes | sort | join(",")' "$BUILD_BOUNDARY")"
if [ "$deny_types" != "Egress,Ingress" ]; then
  echo "FAIL: bex-build default-deny must select both ingress and egress" >&2
  fail=1
fi
required_ports="$(yq -N 'select(.kind == "NetworkPolicy" and .metadata.name == "allow-required-egress") | [.spec.egress[].ports[]? | .port] | sort | join(",")' "$BUILD_BOUNDARY" | tr -d '\n')"
if [ "$required_ports" != "22,53,53,80,443,5000" ]; then
  echo "FAIL: bex-build required egress ports are '$required_ports', want 22,53,53,80,443,5000" >&2
  fail=1
fi
for blocked_cidr in 10.0.0.0/8 100.64.0.0/10 169.254.0.0/16 172.16.0.0/12 192.168.0.0/16; do
  yq -e 'select(.kind == "NetworkPolicy" and .metadata.name == "allow-required-egress") | .spec.egress[].to[].ipBlock.except[]? == "'"$blocked_cidr"'"' "$BUILD_BOUNDARY" >/dev/null || {
    echo "FAIL: bex-build public egress no longer excludes $blocked_cidr" >&2
    fail=1
  }
done
cilium_denies="$(yq -N 'select(.kind == "CiliumNetworkPolicy" and .metadata.name == "deny-build-node-and-metadata-egress") | [(.spec.egressDeny[].toEntities[]? // ""), (.spec.egressDeny[].toCIDR[]? // "")] | sort | join(",")' "$BUILD_BOUNDARY")"
for required in host remote-node 169.254.0.0/16; do
  grep -q "\(^\|,\)$required\(,\|$\)" <<<"$cilium_denies" || {
    echo "FAIL: bex-build Cilium deny lost '$required': $cilium_denies" >&2
    fail=1
  }
done

echo "==> m59 webhook selects tenant images and fails closed"
WEBHOOK="lego/operator/config/webhook/manifests.yaml"
webhook_shape="$(yq -N 'select(.kind == "ValidatingWebhookConfiguration") | .webhooks[] | select(.name == "vpod.kb.io") | [.failurePolicy, .objectSelector.matchLabels."app.bex.co/verify-image", (.namespaceSelector // "none")] | join(":")' "$WEBHOOK" | tr -d '\n')"
if [ "$webhook_shape" != "Fail:enabled:none" ]; then
  echo "FAIL: tenant-image webhook shape is '$webhook_shape', want Fail:enabled:none" >&2
  fail=1
fi
manager_rollout="$(yq -N 'select(.kind == "Deployment") | [.spec.strategy.type, .spec.strategy.rollingUpdate.maxUnavailable, .spec.strategy.rollingUpdate.maxSurge] | join(":")' lego/operator/config/manager/manager.yaml | tr -d '\n')"
if [ "$manager_rollout" != "RollingUpdate:0:1" ]; then
  echo "FAIL: webhook manager rollout must preserve one Ready endpoint; got '$manager_rollout'" >&2
  fail=1
fi

echo "==> m59 execution placement and production user namespaces"
# Placement only. The prewarm image is checked by scripts/clusterapi-validate.sh
# against build.go's defaultBuildkitImage, which is a stronger check than the
# literal that used to sit here — that literal was a third copy of the digest and
# had to be bumped by hand on every BuildKit upgrade.
prewarm_pool="$(yq -N '.spec.template.spec.nodeSelector."bex.co/pool"' deploy/gitops/base/build-image-prewarm.yaml)"
if [ "$prewarm_pool" != "tenant" ]; then
  echo "FAIL: BuildKit prewarm must target tenant nodes; got pool '$prewarm_pool'" >&2
  fail=1
fi
userns_gates="$(grep -c 'UserNamespacesSupport=true' infra/clusterapi/overlays/hetzner-caph/cluster.yaml || true)"
if [ "$userns_gates" -lt 5 ]; then
  echo "FAIL: production control-plane/worker templates expose only $userns_gates UserNamespacesSupport gates, want at least 5" >&2
  fail=1
fi
if ! grep -q 'export CONTAINERD=2.3.3' infra/clusterapi/overlays/hetzner-caph/cluster.yaml ||
  ! grep -q 'export RUNC=1.5.1' infra/clusterapi/overlays/hetzner-caph/cluster.yaml; then
  echo "FAIL: production worker bootstrap must pin containerd 2.3.3 + runc 1.5.1 for Pod user namespaces" >&2
  fail=1
fi

# Static-site trust boundaries (w7/m54): Traefik must keep ExternalName support
# for two platform features, so API-server admission — not convention — pins
# every tenant alias to one of those exact operator-owned shapes. The object
# store credentials are deliberately two different names and provider policies.
echo "==> static-site alias admission and split S3 credential contracts"
BASE_RENDER="$(kubectl kustomize deploy/gitops/base)"
# The operator's cluster-wide controller verbs are safe only while admission
# confines its exact ServiceAccount to tenant/build namespace classes and a
# no-token/no-host/no-privileged Pod grammar.
operator_workload_admission_objects="$(yq -N '
  select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    (.metadata.name == "bex-operator-workloads" or
     .metadata.name == "bex-operator-service-namespaces" or
     .metadata.name == "bex-operator-object-namespaces" or
     .metadata.name == "bex-operator-daemonsets" or
     .metadata.name == "bex-operator-daytoday-workloads" or
     .metadata.name == "bex-build-job-shape")) |
  [.kind, .metadata.name,
   .metadata.annotations."argocd.argoproj.io/sync-wave",
   (.spec.failurePolicy // ""),
   ((.spec.validationActions // []) | sort | join(","))] | join(":")' \
  - <<<"$BASE_RENDER" | sed '/^[[:space:]]*$/d' | sort)"
expected_operator_workload_admission_objects=$'ValidatingAdmissionPolicy:bex-build-job-shape:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-daemonsets:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-daytoday-workloads:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-object-namespaces:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-service-namespaces:-3:Fail:\nValidatingAdmissionPolicy:bex-operator-workloads:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-build-job-shape:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-daemonsets:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-daytoday-workloads:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-object-namespaces:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-service-namespaces:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-operator-workloads:-2::Audit,Deny'
[ "$operator_workload_admission_objects" = "$expected_operator_workload_admission_objects" ] || {
  echo "FAIL: operator workload admission policy/binding shape drifted" >&2
  fail=1
}
for required_operator_workload_guard in \
  "system:serviceaccount:bex-system:bex-controller-manager" \
  "system:serviceaccount:kube-system:bex-operator" \
  "kubernetes.io/metadata.name: bex-build" \
  "app.bex.co/execution-boundary" \
  "app.bex.co/regime'].orValue('') == 'hosting'" \
  "automountServiceAccountToken == false" \
  "request.operation == 'DELETE' ? oldObject : object" \
  'resources: ["persistentvolumeclaims"]' \
  'resources: ["images", "builds"]' \
  "!has(v.hostPath)" \
  "!c.?securityContext.?privileged.orValue(false)" \
  "bex-kubeconfig" \
  "bex-ca" \
  "variables.target.metadata.name.startsWith('dskbak-')" \
  "variables.containerPolicy in variables.containerPolicyCaps" \
  "cap in variables.containerPolicyCaps[variables.containerPolicy]" \
  "o.uid == variables.podMetadata.?labels['app.bex.co/app-uid'].orValue('')" \
  "o.apiVersion == 'app.bex.co/v1alpha1' && o.kind == 'App'" \
  "variables.pod.containers.size() == 1" \
  "(request.resource.resource == 'deployments' && variables.pod.containers.size() == 2 &&" \
  "variables.pod.containers[1].name == 'edge-cache' &&" \
  "!variables.pod.?shareProcessNamespace.orValue(false)))" \
  "(c.name in ['app', 'predeploy'] ?" \
  "(variables.imageCompatibilityWorkload && c.name in ['app', 'predeploy'] &&" \
  "c.?securityContext.?capabilities.?drop.orValue([]) == ['ALL']" \
  "['CHOWN', 'DAC_OVERRIDE', 'SETUID', 'SETGID']" \
  "['CHOWN', 'DAC_OVERRIDE', 'FOWNER', 'SETGID', 'SETUID', 'SYS_CHROOT']" \
  "['DAC_OVERRIDE', 'CHOWN', 'FOWNER']" \
  "variables.pod.priorityClassName == 'bex-datastore'" \
  "o.apiVersion == 'app.bex.co/v1alpha1' && o.kind in ['KeyValue', 'Database'] && o.?controller.orValue(false)" \
  "variables.target.metadata.name.startsWith('purge-db-')" \
  "variables.target.metadata.?labels['app.bex.co/database-uid'].orValue('') != ''" \
  "variables.target.metadata.name.startsWith('purge-kv-')" \
  "variables.target.metadata.?labels['app.bex.co/keyvalue-uid'].orValue('') != ''" \
  "t.?key.orValue('') != 'bex.co/serving-pool' ||" \
  "t.?value.orValue('') in variables.servingPools" \
  "(variables.appOwnedWorkload || variables.keyValueStatefulSet) &&" \
  "o.apiVersion == 'app.bex.co/v1alpha1' && o.kind == 'KeyValue' &&" \
  "o.name == variables.podMetadata.?labels['app.bex.co/keyvalue'].orValue('')" \
  "t.?key.orValue('') != 'bex.co/build-only' ||" \
  "variables.podMetadata.?labels['app.bex.co/component'].orValue('') == 'build'"; do
  grep -qF "$required_operator_workload_guard" deploy/gitops/base/operator-workload-admission.yaml || {
    echo "FAIL: operator workload admission lost '$required_operator_workload_guard'" >&2
    fail=1
  }
done
# w21/m409: three privilege paths the round-25 audit found are refused by every
# policy that can author them, so each clause must appear once per policy, not
# just somewhere in the file: a projected volume may not source a crown Secret
# (the workload and day-to-day policies; the build Job policy admits a
# projection of non-crown Secrets alone, the packed secret files a build reads,
# w32/027), no policy admits the platform taint, and a host port is refused in
# containers, init containers and ephemeral containers of all three.
for required_privilege_clause in \
  "2|v.projected.?sources.orValue([]).all(s, !has(s.secret) || !(s.secret.name in variables.crownSecrets))" \
  "1|v.projected.?sources.orValue([]).all(s, has(s.secret) && !(s.secret.name in variables.crownSecrets))" \
  "3|t.key != 'bex.co/platform'" \
  "9|p.?hostPort.orValue(0) == 0"; do
  clause_count="${required_privilege_clause%%|*}"
  clause_text="${required_privilege_clause#*|}"
  clause_found="$(grep -Fc "$clause_text" deploy/gitops/base/operator-workload-admission.yaml || true)"
  if [ "$clause_found" -lt "$clause_count" ]; then
    echo "FAIL: operator workload admission has '$clause_text' on $clause_found lines, want $clause_count" >&2
    fail=1
  fi
done
# DELETE is namespace-confined above, but must not re-validate the old Pod
# against today's CREATE/UPDATE grammar: doing so could make a legacy workload
# impossible for the operator to clean up. Each of the nine shape validations
# (the seventh is the w2/m247 priority grammar, the eighth the w2/m250 pool
# grammar, the ninth the w21/m409 host-port rule) explicitly short-circuits on
# DELETE.
operator_delete_shape_bypasses="$(grep -Fc "request.operation == 'DELETE' ||" deploy/gitops/base/operator-workload-admission.yaml || true)"
if [ "$operator_delete_shape_bypasses" -ne 9 ]; then
  echo "FAIL: operator workload admission has $operator_delete_shape_bypasses DELETE shape bypasses, want 9" >&2
  fail=1
fi
# w21/m409: the activator, drain-guard and node-fence (w10/m779) identities hold
# cluster-wide patch rights that RBAC cannot narrow, so each is confined by its
# own policy; the envtests (cmd/activator/admission_test.go,
# internal/drainguard/admission_test.go, internal/nodefence/admission_test.go)
# prove what they deny, and this pins that the policies stay deployed and keep
# their clauses.
confined_write_objects="$(yq -N '
  select((.kind == "ValidatingAdmissionPolicy" or .kind == "ValidatingAdmissionPolicyBinding") and
    (.metadata.name == "bex-activator-writes" or .metadata.name == "bex-drain-guard-writes" or
     .metadata.name == "bex-node-fence-writes")) |
  [.kind, .metadata.name,
   .metadata.annotations."argocd.argoproj.io/sync-wave",
   (.spec.failurePolicy // ""),
   ((.spec.validationActions // []) | sort | join(","))] | join(":")' \
  - <<<"$BASE_RENDER" | sed '/^[[:space:]]*$/d' | sort)"
expected_confined_write_objects=$'ValidatingAdmissionPolicy:bex-activator-writes:-3:Fail:\nValidatingAdmissionPolicy:bex-drain-guard-writes:-3:Fail:\nValidatingAdmissionPolicy:bex-node-fence-writes:-3:Fail:\nValidatingAdmissionPolicyBinding:bex-activator-writes:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-drain-guard-writes:-2::Audit,Deny\nValidatingAdmissionPolicyBinding:bex-node-fence-writes:-2::Audit,Deny'
[ "$confined_write_objects" = "$expected_confined_write_objects" ] || {
  echo "FAIL: activator/drain-guard/node-fence write admission policy/binding shape drifted" >&2
  fail=1
}
for required_activator_guard in \
  "request.userInfo.username == 'system:serviceaccount:bex-system:bex-activator'" \
  "object.spec == oldObject.spec" \
  "object.spec.?replicas.orValue(1) == 1" \
  "oldObject.spec.?replicas.orValue(0) < 1" \
  "object.spec.template == oldObject.spec.template" \
  "T[0-9]{2}:[0-9]{2}:[0-9]{2}Z\$')"; do
  grep -qF "$required_activator_guard" deploy/gitops/base/activator-admission.yaml || {
    echo "FAIL: activator admission lost '$required_activator_guard'" >&2
    fail=1
  }
done
for required_drain_guard_clause in \
  "request.userInfo.username == 'system:serviceaccount:bex-system:bex-drain-guard'" \
  "object.spec.selector.?matchLabels['app.bex.co/app'].orValue('') == object.metadata.name" \
  "object.spec.template.metadata.?finalizers.orValue([])" \
  "object.spec.template.metadata.?ownerReferences.orValue([])" \
  "object.spec.template.metadata.?generateName.orValue('')" \
  "object.spec.template.metadata.?name.orValue('')" \
  "object.spec.template.metadata.?namespace.orValue('')" \
  "t.effect == 'NoSchedule' && t.?value.orValue('') == '' &&" \
  "oldObject.spec.?taints.orValue([]).exists(o, o.key == 'node.cluster.x-k8s.io/outdated-revision')" \
  "variables.annotations.all(k, k == variables.movingFrom ||"; do
  grep -qF "$required_drain_guard_clause" deploy/gitops/base/drain-guard-admission.yaml || {
    echo "FAIL: drain-guard admission lost '$required_drain_guard_clause'" >&2
    fail=1
  }
done
# The fence may taint only a node the node lifecycle controller reports
# unreachable, and only with the taint and the mark together (w10/m779).
for required_node_fence_clause in \
  "request.userInfo.username == 'system:serviceaccount:bex-capi:bex-node-fence'" \
  "variables.taints.filter(t, t.key != variables.oos) == variables.oldTaints.filter(t, t.key != variables.oos)" \
  "request.operation == 'UPDATE' && request.?subResource.orValue('') == ''" \
  "(!variables.wasFenced && !variables.wasMarked && variables.fenced && variables.marked &&" \
  "variables.readyStatus == 'Unknown' &&" \
  "(variables.wasFenced && variables.wasMarked && !variables.fenced && !variables.marked &&" \
  "variables.oldLabels.all(k, k in variables.labels)"; do
  grep -qF "$required_node_fence_clause" deploy/gitops/base/node-fence-admission.yaml || {
    echo "FAIL: node-fence admission lost '$required_node_fence_clause'" >&2
    fail=1
  }
done
# w7/m57: the bex-tenant-api / bex-tenant-operator ClusterRoles grant cluster-wide
# `secrets` write — safe ONLY because they are bound per-tenant-namespace by
# RoleBinding (never a ClusterRoleBinding). A ClusterRoleBinding to either would
# make every workspace's Secrets readable/writable cluster-wide. Guard it the same
# way the sandbox mutation roles are guarded above.
if yq -e \
  'select(.kind == "ClusterRoleBinding" and
    (.roleRef.name == "bex-tenant-api" or .roleRef.name == "bex-tenant-operator"))' \
  - <<<"$BASE_RENDER" >/dev/null 2>&1; then
  echo "FAIL: a secret-bearing tenant role (bex-tenant-api/bex-tenant-operator) received a ClusterRoleBinding — bind it per-namespace only" >&2
  fail=1
fi
alias_admission_shape="$(yq -N '
  select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-operator-platform-aliases") |
  [.metadata.annotations."argocd.argoproj.io/sync-wave",
   .spec.failurePolicy,
   (.spec.matchConstraints.resourceRules[0].operations | sort | join(",")),
   (.spec.matchConstraints.resourceRules[0].resources | join(",")),
   (.spec.validations | length | tostring)] | join(":")' \
  - <<<"$BASE_RENDER" | tr -d '\n')"
[ "$alias_admission_shape" = "-3:Fail:CREATE,UPDATE:services:4" ] || {
  echo "FAIL: static-site alias admission shape is '$alias_admission_shape'" >&2
  fail=1
}
alias_binding_shape="$(yq -N '
  select(.kind == "ValidatingAdmissionPolicyBinding" and
         (.metadata.name == "bex-operator-platform-aliases" or
          .metadata.name == "bex-operator-platform-aliases-default")) |
  [.metadata.name,
   .metadata.annotations."argocd.argoproj.io/sync-wave",
   .spec.policyName,
   (.spec.validationActions | sort | join(",")),
   (.spec.matchResources.namespaceSelector.matchLabels."app.kubernetes.io/managed-by" // ""),
   (.spec.matchResources.namespaceSelector.matchLabels."app.kubernetes.io/part-of" // ""),
   (.spec.matchResources.namespaceSelector.matchLabels."app.bex.co/regime" // ""),
   ([.spec.matchResources.namespaceSelector.matchExpressions[]? |
      select(.key == "app.bex.co/workspace" and .operator == "Exists")] | length | tostring),
  (.spec.matchResources.namespaceSelector.matchLabels."kubernetes.io/metadata.name" // "")] |
  join(":")' - <<<"$BASE_RENDER" | sed '/^$/d' | sort)"
expected_alias_binding_shape=$'bex-operator-platform-aliases-default:-2:bex-operator-platform-aliases:Audit,Deny::::0:default\nbex-operator-platform-aliases:-2:bex-operator-platform-aliases:Audit,Deny:bex-controlplane:bex:hosting:1:'
[ "$alias_binding_shape" = "$expected_alias_binding_shape" ] || {
  echo "FAIL: static-site alias binding shape is '$alias_binding_shape'" >&2
  fail=1
}
for required_alias_invariant in \
  "system:serviceaccount:bex-system:bex-controller-manager" \
  "bex-static-server.bex-system.svc.cluster.local" \
  "bex-activator.bex-system.svc.cluster.local" \
  "app.bex.co/platform-alias" \
  "app.kubernetes.io/managed-by" \
  "ownerReferences"; do
  grep -qF "$required_alias_invariant" deploy/gitops/base/operator-alias-admission.yaml || {
    echo "FAIL: operator alias admission lost '$required_alias_invariant'" >&2
    fail=1
  }
done

traefik_external_names="$(yq -N '.providers.kubernetesIngress.allowExternalNameServices' \
  deploy/gitops/base/values/traefik.values.yaml | tr -d '\n')"
[ "$traefik_external_names" = "true" ] || {
  echo "FAIL: ExternalName support changed; static and maintenance aliases require it" >&2
  fail=1
}

tenant_alias_writes="$(yq -N '
  select((.kind == "ClusterRole" or .kind == "Role") and
    (.metadata.name == "bex-tenant-api" or .metadata.name == "bex-tenant-ssh-gateway" or
     .metadata.name == "bex-api-apps" or .metadata.name == "bex-ssh-apps")) |
  .rules[] | select(.resources[]? == "services" or .resources[]? == "ingresses") |
  .verbs[] | select(test("^(create|update|patch|delete|deletecollection)$"))' \
  - <<<"$BASE_RENDER" | tr '\n' ' ')"
[ -z "$tenant_alias_writes" ] || {
  echo "FAIL: a tenant-facing ClusterRole gained Service/Ingress mutation: $tenant_alias_writes" >&2
  fail=1
}

publish_secret="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "controller-manager") |
  .spec.template.spec.containers[].env[] |
  select(.name == "BEX_STATIC_PUBLISH_S3_SECRET") | .value' \
  lego/operator/config/manager/manager.yaml | tr -d '\n')"
[ "$publish_secret" = "bex-static-publish-s3" ] || {
  echo "FAIL: manager static publish Secret is '$publish_secret'" >&2
  fail=1
}
publish_compat_secret="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "controller-manager") |
  .spec.template.spec.containers[].env[] |
  select(.name == "BEX_STATIC_S3_SECRET") | .value' \
  lego/operator/config/manager/manager.yaml | tr -d '\n')"
[ "$publish_compat_secret" = "bex-static-publish-s3" ] || {
  echo "FAIL: manager rollout-compatible static publish Secret is '$publish_compat_secret'" >&2
  fail=1
}
read_secret="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "static-server") |
  .spec.template.spec.containers[].envFrom[] | select(has("secretRef")) | .secretRef |
  [.name, ((.optional // false) | tostring)] | join(":")' \
  lego/operator/config/staticserver/deployment.yaml | tr -d '\n')"
[ "$read_secret" = "bex-static-read-s3:false" ] || {
  echo "FAIL: static-server read Secret contract is '$read_secret'" >&2
  fail=1
}
metadata_fallback="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "static-server") |
  .spec.template.spec.containers[].env[] |
  select(.name == "AWS_EC2_METADATA_DISABLED") | .value' \
  lego/operator/config/staticserver/deployment.yaml | tr -d '\n')"
[ "$metadata_fallback" = "true" ] || {
  echo "FAIL: static-server must disable AWS metadata credential fallback" >&2
  fail=1
}
if grep -R -nE 'BEX_STATIC_S3_SECRET|name: static-s3$' \
    lego/operator/cmd lego/operator/internal/publish >/dev/null || \
   grep -R -nE 'name: static-s3$' lego/operator/config >/dev/null; then
  echo "FAIL: legacy shared static S3 Secret contract remains in runtime code/config" >&2
  fail=1
fi

# Static-server GitOps codification (w1/m57, docs/ADR029-static-sites.md): the
# three hand-applied prod fixes are now git-owned, and these render-level
# invariants are the CI twin of the drift that motivated the milestone —
# a singular Argo-managed static-server, config-complete via bex-static-config,
# whose serve origin equals the manager's publish origin, with the origin config
# kept OUT of the local base (else the credential-less CAPD static-server
# CrashLoops instead of serving the intentional degraded-503).
echo "==> static-server is singular + config-complete (prod) and origin-free (local)"
# $tmp/bex-operator-prod.yaml was rendered above (config/prod).
prod_static_count="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-static-server") | .metadata.name' "$tmp/bex-operator-prod.yaml" | grep -c . || true)"
if [ "$prod_static_count" != "1" ]; then
  echo "FAIL: prod render has $prod_static_count bex-static-server Deployments, want exactly 1" >&2
  fail=1
fi
static_envfrom="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-static-server") | .spec.template.spec.containers[].envFrom[] | select(has("configMapRef")) | .configMapRef.name + ":" + ((.configMapRef.optional // false) | tostring)' "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
if [ "$static_envfrom" != "bex-static-config:true" ]; then
  echo "FAIL: static-server envFrom ConfigMap is '$static_envfrom', want bex-static-config:true (optional so local renders without it)" >&2
  fail=1
fi
# Peer routing (w37/m1135): each replica looks up the headless peers Service
# it is told about, beside the edge's ClusterIP Service, which the operator's
# ExternalName aliases name and which stays as it was.
static_peers_svc="$(yq -N 'select(.kind == "Service" and .metadata.name == "bex-static-server-peers") | .spec.clusterIP + " " + (.spec.publishNotReadyAddresses | tostring) + " " + .spec.selector["app.bex.co/component"] + " " + (.spec.ports[0].port | tostring)' "$tmp/bex-operator-prod.yaml")"
static_peers_env="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-static-server") | .spec.template.spec.containers[0].env[] | select(.name == "BEX_STATIC_PEERS") | .value' "$tmp/bex-operator-prod.yaml")"
static_edge_ip="$(yq -N 'select(.kind == "Service" and .metadata.name == "bex-static-server") | .spec.clusterIP' "$tmp/bex-operator-prod.yaml")"
scalar static_peers_svc "$static_peers_svc" || fail=1
scalar static_peers_env "$static_peers_env" || fail=1
scalar static_edge_ip "$static_edge_ip" || fail=1
if [ "$static_peers_svc" != "None false static-server 8080" ] ||
  [ "$static_peers_env" != "bex-static-server-peers.bex-system.svc.cluster.local:8080" ] ||
  [ "$static_edge_ip" != "null" ]; then
  echo "FAIL: static-server peers: headless Service $static_peers_svc, BEX_STATIC_PEERS '$static_peers_env', edge Service clusterIP '$static_edge_ip'; want a headless bex-static-server-peers on 8080 the Deployment names, and the edge Service untouched" >&2
  fail=1
fi
# Env completeness + serve-origin==publish-origin: the ConfigMap the server reads
# must carry exactly the three origin keys AND match the manager env that
# dispatches the publish Job. BEX_BASE_DOMAIN is intentionally absent until a
# dedicated tenant-hosting suffix is registered in the Public Suffix List.
static_cfg_kv="$(yq -N 'select(.kind == "ConfigMap" and .metadata.name == "bex-static-config") | .data | to_entries | map(.key + "=" + .value) | sort | join(",")' "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
mgr_origin_kv="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") | .spec.template.spec.containers[] | select(.name == "manager") | [.env[] | select(.name == "BEX_STATIC_S3_ENDPOINT" or .name == "BEX_STATIC_S3_BUCKET" or .name == "BEX_STATIC_S3_REGION") | .name + "=" + .value] | sort | join(",")' "$tmp/bex-operator-prod.yaml" | tr -d '\n')"
expected_origin_kv='BEX_STATIC_S3_BUCKET=bex-static,BEX_STATIC_S3_ENDPOINT=https://s3.eu-central-2.wasabisys.com,BEX_STATIC_S3_REGION=eu-central-2'
if [ "$static_cfg_kv" != "$expected_origin_kv" ]; then
  echo "FAIL: bex-static-config keys/values are '$static_cfg_kv', want '$expected_origin_kv'" >&2
  fail=1
fi
if [ "$static_cfg_kv" != "$mgr_origin_kv" ]; then
  echo "FAIL: static serve origin (bex-static-config) != publish origin (manager env): '$static_cfg_kv' vs '$mgr_origin_kv'" >&2
  fail=1
fi
# NOTE: this used to assert the OPPOSITE — that prod carries NO BEX_BASE_DOMAIN
# "until a dedicated suffix is in the PSL PRIVATE section" (815e003b). That
# inverted guard is gone: the PSL gap is an accepted risk (.pm/DO_NOT_DO.md
# #PSL), and pinning the absence made an outage the only CI-passing state —
# every App silently lost its platform host. The live assertion is now the
# non-empty check earlier in this script; do not reintroduce an absence gate.
kubectl kustomize lego/operator/config/default >"$tmp/bex-operator-default.yaml"
if yq -e 'select(.kind == "ConfigMap" and .metadata.name == "bex-static-config")' - <"$tmp/bex-operator-default.yaml" >/dev/null 2>&1; then
  echo "FAIL: config/default (local) renders bex-static-config — the CAPD static-server would CrashLoop on a missing Wasabi read credential" >&2
  fail=1
fi

# Tenant-frontend readiness (w4/m162): every HTTP path on the activator and
# static-server listeners belongs to a tenant host, so their readiness must be a
# TCP check on the serving port — an HTTP probe path would need a platform
# reserved path that shadows the tenant's own /healthz.
echo "==> tenant frontends probe readiness over TCP, not a tenant HTTP path"
for render in "$tmp/bex-operator-prod.yaml" "$tmp/bex-operator-default.yaml"; do
  for want in bex-activator:8888 bex-static-server:8080; do
    probe="$(yq -N -o=json -I=0 "select(.kind == \"Deployment\" and .metadata.name == \"${want%%:*}\") | .spec.template.spec.containers[0].readinessProbe" "$render" | jq -cS .)"
    [ "$probe" = "$(jq -cnS --argjson p "${want##*:}" '{tcpSocket:{port:$p},initialDelaySeconds:2,periodSeconds:5}')" ] || {
      echo "FAIL: ${want%%:*} readinessProbe in $(basename "$render") is $probe, want tcpSocket on ${want##*:}" >&2
      fail=1
    }
  done
done

# objectgw, the public object-storage gateway (w21/m417, docs/ADR112-object-storage.md
# D4/D9). It fronts tenant bytes from the internet with a read-only object-store
# identity, so its contract is pinned in both renders: credentials only (no
# BEX_BASE_DOMAIN, no endpoint or bucket variables) from the OPTIONAL read Secret
# (absent = degraded 503 but Ready, so local never crash-loops), no Kubernetes API
# access, a /healthz readiness probe on the internal listener, and a replica count
# that is a plain number in prod (the kill switch, docs/runbooks/objectgw-kill-switch.md:
# the value may be 0 during an incident, so it is not asserted nonzero). The two
# pub-<xid> routes must name the prod suffix, derived from BEX_BASE_DOMAIN here
# rather than written as a literal, and must outrank every other route.
echo "==> objectgw: credentials-only contract, no API access, pub- routes match the base domain"
objectgw_domain="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-controller-manager") |
  .spec.template.spec.containers[].env[]? | select(.name == "BEX_BASE_DOMAIN") | .value' \
  "$tmp/bex-operator-prod.yaml")"
scalar objectgw_domain "$objectgw_domain" || fail=1
for render in "$tmp/bex-operator-prod.yaml" "$tmp/bex-operator-default.yaml"; do
  render_name="$(basename "$render")"
  # yq only selects the document; jq shapes it. A `select(..) | {.. | tag ..}`
  # object re-materializes for every filtered-out document under CI's yq 4.44.6
  # (one {"replicasIsInt":false} line per document, see scalar() above), which
  # failed this check on every push from a378042b9 while passing on a newer yq.
  objectgw_shape="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-objectgw")' "$render" | jq -cS '
    .spec.template.spec.containers[0] as $c |
    {"count": 1,
     "command": $c.command,
     "envNames": ([$c.env[].name] | sort),
     "envFrom": $c.envFrom,
     "metadataFallback": ([$c.env[] | select(.name == "AWS_EC2_METADATA_DISABLED") | .value] | .[0]),
     "readiness": $c.readinessProbe.httpGet,
     "automount": .spec.template.spec.automountServiceAccountToken,
     "replicasIsInt": ((.spec.replicas | type) == "number" and .spec.replicas == (.spec.replicas | floor))}')"
  want_shape='{"automount":false,"command":["/objectgw"],"count":1,"envFrom":[{"secretRef":{"name":"bex-object-storage-read","optional":true}}],"envNames":["AWS_EC2_METADATA_DISABLED","GOMEMLIMIT"],"metadataFallback":"true","readiness":{"path":"/healthz","port":"metrics"},"replicasIsInt":true}'
  [ "$objectgw_shape" = "$want_shape" ] || {
    echo "FAIL: bex-objectgw Deployment in $render_name is $objectgw_shape, want $want_shape" >&2
    fail=1
  }
  objectgw_count="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-objectgw") | .metadata.name' "$render" | grep -c . || true)"
  [ "$objectgw_count" = "1" ] || {
    echo "FAIL: $render_name has $objectgw_count bex-objectgw Deployments, want exactly 1" >&2
    fail=1
  }
  objectgw_bindings="$(yq -N 'select(.kind == "RoleBinding" or .kind == "ClusterRoleBinding") | .subjects[]? | select(.kind == "ServiceAccount" and .name == "bex-objectgw") | .name' "$render" | grep -c . || true)"
  [ "$objectgw_bindings" = "0" ] || {
    echo "FAIL: bex-objectgw ServiceAccount is bound to a Role in $render_name; it needs no Kubernetes API access" >&2
    fail=1
  }
  # Each public route: the exact host pattern (prod suffix when the render has one),
  # the 20-character xid label, a priority above anything an App route reaches,
  # and bex-objectgw:8080 behind it.
  objectgw_routes="$(yq -N -o=json -I=0 '
    select(.kind == "IngressRoute" and (.metadata.name | test("^bex-objectgw-public"))) |
    {"name": .metadata.name, "entryPoints": .spec.entryPoints,
     "match": .spec.routes[0].match, "highPriority": (.spec.routes[0].priority >= 1000),
     "services": [.spec.routes[0].services[] | .name + ":" + (.port | tostring)],
     "middlewares": [.spec.routes[0].middlewares[]?.name], "tls": .spec.tls}' "$render" | jq -cS . | sort | tr '\n' ' ')"
  want_match="HostRegexp(\`^pub-[0-9a-v]{20}\\.${objectgw_domain//./\\.}\$\`)"
  want_routes="$(jq -cnS --arg m "$want_match" '{"name":"bex-objectgw-public","entryPoints":["websecure"],"match":$m,"highPriority":true,"services":["bex-objectgw:8080"],"middlewares":[],"tls":{}}')"
  want_routes_http="$(jq -cnS --arg m "$want_match" '{"name":"bex-objectgw-public-http","entryPoints":["web"],"match":$m,"highPriority":true,"services":["bex-objectgw:8080"],"middlewares":["bex-platform-host-fallback-https"],"tls":null}')"
  [ "$objectgw_routes" = "$(printf '%s\n%s\n' "$want_routes" "$want_routes_http" | sort | tr '\n' ' ')" ] || {
    echo "FAIL: pub- IngressRoutes in $render_name are $objectgw_routes, want match '$want_match' on websecure (tls: {}, default wildcard certificate) and web (redirect middleware), priority >= 1000, service bex-objectgw:8080" >&2
    echo "      the host suffix is BEX_BASE_DOMAIN ('$objectgw_domain'); keep lego/operator/config/objectgw/ingressroute.yaml in sync with it" >&2
    fail=1
  }
  yq -e 'select(.kind == "Middleware" and .metadata.name == "bex-platform-host-fallback-https")' - <"$render" >/dev/null 2>&1 || {
    echo "FAIL: $render_name lost the bex-platform-host-fallback-https Middleware the pub- HTTP route redirects through" >&2
    fail=1
  }
  # The direct host of the object storage API (ADR112 D3): api.<base domain> is
  # Cloudflare-proxied and the proxy refuses a body over 100 MiB, so S3 objects of up
  # to 5 GiB need this DNS-only host. The Cloudflare-shaped route that once shared it
  # (bex-api-objects) is gone (w21/m500), so the host is S3 alone and no render may
  # carry that route again.
  api_objects_count="$(yq -N -o=json -I=0 '.' "$render" | jq -c '
    select(.kind == "IngressRoute" and (.metadata.name | test("^bex-api-objects"))) | .metadata.name' | grep -c . || true)"
  [ "$api_objects_count" = "0" ] || {
    echo "FAIL: $render_name has $api_objects_count bex-api-objects IngressRoutes, want 0: objects.<BEX_BASE_DOMAIN> serves S3 only, from bex-s3 (ADR112 D3)" >&2
    fail=1
  }
  # The S3-compatible API's route on that host: exactly one, for the whole host, above
  # every App route, the default wildcard certificate, no plain-HTTP twin (an access key's
  # id travels in every request) and bex-s3gw:8080 behind it, never bex-api and never
  # :8091. yq only converts the stream; jq selects and shapes (see objectgw_shape above).
  s3_objects="$(yq -N -o=json -I=0 '.' "$render" | jq -cS '
    select(.kind == "IngressRoute" and (.metadata.name | test("^bex-s3gw-objects"))) |
    {"name": .metadata.name, "entryPoints": .spec.entryPoints, "routes": (.spec.routes | length),
     "match": .spec.routes[0].match, "priorityAboveApps": (.spec.routes[0].priority >= 1000),
     "services": [.spec.routes[0].services[] | .name + ":" + (.port | tostring)],
     "middlewares": [.spec.routes[0].middlewares[]?.name], "tls": .spec.tls}' | sort | tr '\n' ' ')"
  want_s3_match="Host(\`objects.${objectgw_domain}\`)"
  want_s3="$(jq -cnS --arg m "$want_s3_match" '{"name":"bex-s3gw-objects","entryPoints":["websecure"],"routes":1,"match":$m,"priorityAboveApps":true,"services":["bex-s3gw:8080"],"middlewares":["bex-s3gw-metadata-case"],"tls":{}}')"
  [ "$s3_objects" = "$want_s3 " ] || {
    echo "FAIL: the S3 API route in $render_name is $s3_objects, want exactly $want_s3" >&2
    echo "      objects.<BEX_BASE_DOMAIN> is DNS-only so an object of up to 5 GiB is not stopped by Cloudflare's 100 MiB proxy limit on api.<BEX_BASE_DOMAIN>; keep lego/operator/config/s3gw/ingressroute.yaml in sync" >&2
    fail=1
  }
  # Its one middleware writes x-amz-meta-* names in lowercase (w21/113) with Traefik's
  # local plugin bexS3MetadataCase, which the Traefik release must load (the plugin
  # check above). Traefik disables a router whose middleware is missing, which would
  # take the whole S3 host down, so the Middleware must exist and name that plugin.
  s3_case_plugin="$(yq -N 'select(.kind == "Middleware" and .metadata.name == "bex-s3gw-metadata-case" and .metadata.namespace == "bex-system") | .spec.plugin | keys | .[]' "$render")"
  [ "$s3_case_plugin" = bexS3MetadataCase ] || {
    echo "FAIL: $render_name lacks the bex-system/bex-s3gw-metadata-case Middleware using plugin bexS3MetadataCase (got '$s3_case_plugin'); the S3 route names it (w21/113)" >&2
    fail=1
  }
  for traefik_render in base prod; do
    # Captured first: grep -q closing the pipe early would fail yq under pipefail.
    traefik_plugin_args="$(yq -N 'select(.kind == "Deployment") | .spec.template.spec.containers[] | select(.name == "traefik") | .args[]' "$tmp/traefik-$traefik_render.yaml")"
    grep -qxF -- "--experimental.localPlugins.bexS3MetadataCase.moduleName=github.com/bex-co/bex-s3-metadata-case" <<<"$traefik_plugin_args" || {
      echo "FAIL: the $traefik_render Traefik release does not load the bexS3MetadataCase plugin the S3 route's middleware uses" >&2
      fail=1
    }
  done
  s3_count="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-s3gw") | .metadata.name' "$render" | grep -c . || true)"
  [ "$s3_count" = "1" ] || {
    echo "FAIL: $render_name has $s3_count bex-s3gw Deployments, want exactly 1" >&2
    fail=1
  }
  s3_bindings="$(yq -N 'select(.kind == "RoleBinding" or .kind == "ClusterRoleBinding") | .subjects[]? | select(.kind == "ServiceAccount" and .name == "bex-s3gw") | .name' "$render" | grep -c . || true)"
  [ "$s3_bindings" = "0" ] || {
    echo "FAIL: bex-s3gw ServiceAccount is bound to a Role in $render_name; it needs no Kubernetes API access" >&2
    fail=1
  }
done
# The sandbox ports edge (w22/m937, docs/ADR104-sandbox-render-parity.md § Ports
# and public URLs) fronts tenant sandbox processes from the internet. Pinned in
# both renders: no secret and no Kubernetes API access, a /readyz readiness probe
# on the internal listener, the identity the Cilium policies name, and the two
# sbx-<xid>--<port> routes on the prod suffix above every App route. bex-api's
# resolve listener (:8095) must be on, on the port those policies confine.
echo "==> sandbox-ports: secretless edge, no API access, sbx- routes match the base domain, bex-api :8095 resolve"
for render in "$tmp/bex-operator-prod.yaml" "$tmp/bex-operator-default.yaml"; do
  render_name="$(basename "$render")"
  sp_shape="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-sandbox-ports")' "$render" | jq -cS '
    .spec.template.spec.containers[0] as $c |
    {"command": $c.command,
     "envNames": ([$c.env[]?.name] | sort),
     "envFrom": $c.envFrom,
     "readiness": $c.readinessProbe.httpGet,
     "automount": .spec.template.spec.automountServiceAccountToken,
     "serviceAccount": .spec.template.spec.serviceAccountName,
     "identity": .spec.template.metadata.labels["app.kubernetes.io/name"]}')"
  want_sp='{"automount":false,"command":["/sandbox-ports"],"envFrom":null,"envNames":["BEX_SANDBOX_PORTS_MAX_OPEN","GOMEMLIMIT"],"identity":"bex-sandbox-ports","readiness":{"path":"/readyz","port":"metrics"},"serviceAccount":"bex-sandbox-ports"}'
  [ "$sp_shape" = "$want_sp" ] || {
    echo "FAIL: bex-sandbox-ports Deployment in $render_name is '$sp_shape', want exactly one $want_sp" >&2
    echo "      the identity (namespace + ServiceAccount + app.kubernetes.io/name) is what deploy/gitops/base/tenant-node-egress.yaml sandbox-ports-* admit" >&2
    fail=1
  }
  # A full ceiling must fit the memory limit (ADR104 D11, w22/m938): a held
  # WebSocket measured about 110 KiB on dev-10, and an OOM-killed replica ends
  # every visitor on it, so each slot gets 160 KiB of the limit.
  sp_sizing="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-sandbox-ports")' "$render" | jq -r '
    .spec.template.spec.containers[0] as $c |
    ([$c.env[]? | select(.name == "BEX_SANDBOX_PORTS_MAX_OPEN") | .value | tonumber] | first) as $open |
    ($c.resources.limits.memory // "") as $mem |
    if ($mem | test("^[0-9]+Mi$")) and $open != null then
      (($mem | rtrimstr("Mi") | tonumber) * 1024) as $kib |
      if $kib >= $open * 160 then "ok" else "\($open) slots need \($open * 160 / 1024 | ceil)Mi, the limit is \($mem)" end
    else "BEX_SANDBOX_PORTS_MAX_OPEN=\($open) and limits.memory=\($mem) must both be set, the limit in Mi" end')"
  [ "$sp_sizing" = "ok" ] || {
    echo "FAIL: bex-sandbox-ports in $render_name: $sp_sizing (160 KiB a slot; ADR104 D11)" >&2
    fail=1
  }
  sp_bindings="$(yq -N 'select(.kind == "RoleBinding" or .kind == "ClusterRoleBinding") | .subjects[]? | select(.kind == "ServiceAccount" and .name == "bex-sandbox-ports") | .name' "$render" | grep -c . || true)"
  [ "$sp_bindings" = "0" ] || {
    echo "FAIL: bex-sandbox-ports ServiceAccount is bound to a Role in $render_name; it needs no Kubernetes API access" >&2
    fail=1
  }
  sp_routes="$(yq -N -o=json -I=0 '
    select(.kind == "IngressRoute" and (.metadata.name | test("^bex-sandbox-ports-public"))) |
    {"name": .metadata.name, "entryPoints": .spec.entryPoints,
     "match": .spec.routes[0].match, "highPriority": (.spec.routes[0].priority >= 1000),
     "services": [.spec.routes[0].services[] | .name + ":" + (.port | tostring)],
     "middlewares": [.spec.routes[0].middlewares[]?.name], "tls": .spec.tls}' "$render" | jq -cS . | sort | tr '\n' ' ')"
  want_sp_match="HostRegexp(\`^sbx-[0-9a-v]{20}--[1-9][0-9]{0,4}\\.${objectgw_domain//./\\.}\$\`)"
  want_sp_routes="$(jq -cnS --arg m "$want_sp_match" '{"name":"bex-sandbox-ports-public","entryPoints":["websecure"],"match":$m,"highPriority":true,"services":["bex-sandbox-ports:8080"],"middlewares":["bex-sandbox-ports-rndr-id"],"tls":{}}')"
  want_sp_routes_http="$(jq -cnS --arg m "$want_sp_match" '{"name":"bex-sandbox-ports-public-http","entryPoints":["web"],"match":$m,"highPriority":true,"services":["bex-sandbox-ports:8080"],"middlewares":["bex-platform-host-fallback-https"],"tls":null}')"
  [ "$sp_routes" = "$(printf '%s\n%s\n' "$want_sp_routes" "$want_sp_routes_http" | sort | tr '\n' ' ')" ] || {
    echo "FAIL: sbx- IngressRoutes in $render_name are $sp_routes, want match '$want_sp_match' on websecure (tls: {}, rndr-id middleware) and web (redirect middleware), priority >= 1000, service bex-sandbox-ports:8080" >&2
    echo "      the host suffix is BEX_BASE_DOMAIN ('$objectgw_domain'); keep lego/operator/config/sandbox-ports/ingressroute.yaml in sync with it" >&2
    fail=1
  }
  # The edge answers with the request's Rndr-Id itself, on all but its 404
  # (w9/163), so the route must drop the entrypoint's and exist before it.
  sp_rndr="$(yq -N -o=json -I=0 'select(.kind == "Middleware" and .metadata.name == "bex-sandbox-ports-rndr-id") | {"plugin": .spec.plugin, "wave": .metadata.annotations["argocd.argoproj.io/sync-wave"]}' "$render" | jq -cS .)"
  [ "$sp_rndr" = '{"plugin":{"bexClientIPHeaders":{"dropRndrID":true,"httpsRedirect":true}},"wave":"-1"}' ] || {
    echo "FAIL: bex-sandbox-ports-rndr-id Middleware in $render_name is '$sp_rndr', want httpsRedirect with dropRndrID at sync wave -1" >&2
    fail=1
  }
  sp_resolve="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-api")' "$render" | jq -cS '
    .spec.template.spec.containers[0] as $c |
    {"addr": ([$c.env[]? | select(.name == "BEX_SANDBOX_PORTS_RESOLVE_ADDR") | .value] | .[0]),
     "port": ([$c.ports[]? | select(.name == "sandbox-ports") | .containerPort] | .[0])}')"
  sp_service="$(yq -N -o=json -I=0 'select(.kind == "Service" and .metadata.name == "bex-api")' "$render" | jq -c '[.spec.ports[] | select(.name == "sandbox-ports") | [.port, .targetPort]] | .[0]')"
  [ "$sp_resolve" = '{"addr":":8095","port":8095}' ] && [ "$sp_service" = '[8095,"sandbox-ports"]' ] || {
    echo "FAIL: bex-api in $render_name must listen for the sandbox ports edge on :8095 (BEX_SANDBOX_PORTS_RESOLVE_ADDR, container port sandbox-ports, Service port 8095); got $sp_resolve and $sp_service" >&2
    echo "      sandbox-ports-resolver-ingress confines exactly TCP 8095 to the edge, and the edge dials bex-api:8095" >&2
    fail=1
  }
done
# The bex-s3 kill switch (w21/m498 t014, docs/runbooks/objectgw-kill-switch.md "The S3 API
# switch"): a plain replica count in the prod overlay's own patch, which Argo CD's selfHeal
# makes the only switch that holds, and the runbook shows exactly that patch. The value may be
# 0 during an incident, so only its shape is asserted. A switch the runbook describes and the
# overlay lacks (or the other way) would send an operator into an incident with nothing to edit.
echo "==> bex-s3 kill switch: the prod overlay patches bex-s3gw's replicas as a plain number and the runbook shows that patch"
s3_replicas="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-s3gw") | .spec.replicas' "$tmp/bex-operator-prod.yaml")"
case "$s3_replicas" in
  ''|*[!0-9]*)
    echo "FAIL: bex-s3gw replicas in the prod render is '$s3_replicas', want a plain number (the kill switch, docs/runbooks/objectgw-kill-switch.md)" >&2
    fail=1
    ;;
esac
s3_switch="$(yq -N -o=json -I=0 '.patches[]? | select(.target.name == "bex-s3gw") | [.target.kind, .patch]' lego/operator/config/prod/kustomization.yaml | jq -r '.[0] + "|" + (.[1] | gsub("\n"; " "))')"
case "$s3_switch" in
  Deployment\|*"path: /spec/replicas"*"value: "[0-9]*) ;;
  *)
    echo "FAIL: lego/operator/config/prod/kustomization.yaml has no replicas patch targeting the bex-s3gw Deployment (got '$s3_switch'); the runbook's S3 step edits it" >&2
    fail=1
    ;;
esac
for needle in 'name: bex-s3gw' 'path: /spec/replicas' 'kubectl -n bex-system get deploy bex-s3gw' '#d3--the-s3-compatible-api-sigv4-verified-by-bex'; do
  grep -qF -- "$needle" docs/runbooks/objectgw-kill-switch.md || {
    echo "FAIL: docs/runbooks/objectgw-kill-switch.md no longer shows '$needle' in its S3 API step" >&2
    fail=1
  }
done
grep -qF -- '### D3 — The S3-compatible API: SigV4 verified by bex' docs/ADR112-object-storage.md || {
  echo "FAIL: ADR112's D3 heading changed, so the runbook's anchor into it (#d3--the-s3-compatible-api-...) points nowhere" >&2
  fail=1
}
# The scrape is one target per pod (pod discovery in bex-system, the objectgw
# component's pod IP on :9090, a pod label), never the Service: the counters
# are per replica and a scrape of the ClusterIP reads one pod's series only, so
# the "Public gateway" panels showed about half of the traffic (the w21/m417
# t008 walk on production).
objectgw_scrape="$(yq -N -o=json -I=0 '
  .spec.source.helm.values | from_yaml |
  .serverFiles."prometheus.yml".scrape_configs[] |
  select(.job_name == "bex-objectgw")' deploy/gitops/base/prometheus.yaml | jq -cS '{
    static: (.static_configs // null),
    sd: [(.kubernetes_sd_configs // [])[] | {role, namespaces: .namespaces.names}],
    relabel: [(.relabel_configs // [])[] | {src: .source_labels, action, regex, target: .target_label, replacement}],
    keep: [(.metric_relabel_configs // [])[] | {regex, action}]}
  | walk(if type == "object" then with_entries(select(.value != null)) else . end)')"
want_scrape='{"keep":[{"action":"keep","regex":"bex_objectgw_.*"}],"relabel":[{"action":"keep","regex":"objectgw","src":["__meta_kubernetes_pod_label_app_bex_co_component"]},{"replacement":"${1}:9090","src":["__meta_kubernetes_pod_ip"],"target":"__address__"},{"src":["__meta_kubernetes_pod_name"],"target":"pod"}],"sd":[{"namespaces":["bex-system"],"role":"pod"}]}'
[ "$objectgw_scrape" = "$want_scrape" ] || {
  echo "FAIL: bex-objectgw scrape job is $objectgw_scrape, want $want_scrape" >&2
  echo "      a static target on the Service reads one replica's counters only; discover the pods (see the job's comment in prometheus.yaml)" >&2
  fail=1
}

# bex-api is scraped the same way (w21/084): production runs two replicas, so a
# static target on the Service reads one pod's counters and the request panels
# showed about half of the traffic. The job keeps each Ready pod's `internal`
# container port (:8091, where /metrics is served) and labels it with the pod
# name. Aggregating rules and panels depend on the replicas being separate
# series, and the keep depends on the Deployment's pod label and port name, so
# both are pinned: renaming the port would otherwise drop every target and the
# alerts would read absent series. The keep-list of metric families is not
# pinned here: scripts/obs-scrape-keep-check.sh guards it against the rules.
bexapi_scrape="$(yq -N -o=json -I=0 '
  .spec.source.helm.values | from_yaml |
  .serverFiles."prometheus.yml".scrape_configs[] |
  select(.job_name == "bex-api")' deploy/gitops/base/prometheus.yaml | jq -cS '{
    static: (.static_configs // null),
    path: .metrics_path,
    sd: [(.kubernetes_sd_configs // [])[] | {role, namespaces: .namespaces.names}],
    relabel: [(.relabel_configs // [])[] | {src: .source_labels, action, regex, target: .target_label, replacement}]}
  | walk(if type == "object" then with_entries(select(.value != null)) else . end)')"
want_bexapi_scrape='{"path":"/metrics","relabel":[{"action":"keep","regex":"bex-api;internal;true","src":["__meta_kubernetes_pod_label_app_kubernetes_io_name","__meta_kubernetes_pod_container_port_name","__meta_kubernetes_pod_ready"]},{"src":["__meta_kubernetes_pod_name"],"target":"pod"}],"sd":[{"namespaces":["bex-system"],"role":"pod"}]}'
[ "$bexapi_scrape" = "$want_bexapi_scrape" ] || {
  echo "FAIL: bex-api scrape job is $bexapi_scrape, want $want_bexapi_scrape" >&2
  echo "      a static target on the Service reads one replica's counters only; discover the Ready pods (see the job's comment in prometheus.yaml)" >&2
  fail=1
}
for render in "$tmp/bex-operator-prod.yaml" "$tmp/bex-operator-default.yaml"; do
  bexapi_target="$(yq -N -o=json -I=0 'select(.kind == "Deployment" and .metadata.name == "bex-api")' "$render" | jq -cS '{
    label: .spec.template.metadata.labels["app.kubernetes.io/name"],
    ports: [.spec.template.spec.containers[].ports[]? | select(.name == "internal") | .containerPort]}')"
  [ "$bexapi_target" = '{"label":"bex-api","ports":[8091]}' ] || {
    echo "FAIL: bex-api Deployment in $(basename "$render") is $bexapi_target, want pod label app.kubernetes.io/name=bex-api and one container port named internal on 8091" >&2
    echo "      the bex-api scrape job in prometheus.yaml keeps exactly that label and port name; change them together" >&2
    fail=1
  }
done

# Static publish pull-secret custody (w1/m57, w9/012 chain #3): the publish Job's
# extract initContainer pulls the built tenant image with bex-registry-pull in
# the BUILD namespace, minted out-of-band by registry-secrets.sh as the
# bex-builder identity — the per-App reg-pull-<name> scheme dropped the shared
# bex-puller from the Zot ACLs, so a bex-puller-authed pull 403s. Pin the
# script's mint target/identity and the operator's default.
echo "==> static publish pull-secret custody (bex-registry-pull minted as bex-builder)"
grep -q 'apply_secret "$BUILD_NS" bex-registry-pull' scripts/registry-secrets.sh \
  && grep -q 'registry_config bex-builder "$BEX_REGISTRY_BUILDER_PASSWORD"' scripts/registry-secrets.sh \
  || { echo "FAIL: registry-secrets.sh must mint bex-registry-pull in the build ns as bex-builder" >&2; fail=1; }
if grep -q 'registry_config bex-puller' scripts/registry-secrets.sh; then
  echo "FAIL: registry-secrets.sh must never mint a credential as the retired bex-puller identity" >&2
  fail=1
fi
grep -q 'RegistryBuildPullSecret = "bex-registry-pull"' lego/operator/cmd/manager/main.go \
  || { echo "FAIL: operator must default BEX_REGISTRY_BUILD_PULL_SECRET to bex-registry-pull" >&2; fail=1; }

read_policy_shape="$(jq -r '
  [.Statement[] | .Action[]? // .Action] | flatten | sort | join(",")' \
  infra/wasabi/static-s3-read-policy.json)"
[ "$read_policy_shape" = "s3:GetBucketLocation,s3:GetObject,s3:ListBucket" ] || {
  echo "FAIL: static reader IAM actions drifted: $read_policy_shape" >&2
  fail=1
}
publish_policy_shape="$(jq -r '
  [.Statement[] | .Action[]? // .Action] | flatten | sort | join(",")' \
  infra/wasabi/static-s3-publish-policy.json)"
expected_publish_actions='s3:AbortMultipartUpload,s3:DeleteObject,s3:GetBucketLocation,s3:GetObject,s3:ListBucket,s3:ListBucketMultipartUploads,s3:ListMultipartUploadParts,s3:PutObject'
[ "$publish_policy_shape" = "$expected_publish_actions" ] || {
  echo "FAIL: static publisher IAM actions drifted: $publish_policy_shape" >&2
  fail=1
}
for policy in infra/wasabi/static-s3-read-policy.json infra/wasabi/static-s3-publish-policy.json; do
  resources="$(jq -r '[.Statement[].Resource] | flatten | sort | join(",")' "$policy")"
  [ "$resources" = "arn:aws:s3:::bex-static,arn:aws:s3:::bex-static/*" ] || {
    echo "FAIL: $policy is not confined to the static bucket: $resources" >&2
    fail=1
  }
done
for required_probe in \
  'reader write static object' \
  'reader list tfstate bucket' \
  'publisher list tfstate bucket' \
  'reader list account buckets' \
  'publisher list account buckets' \
  'reader list unrelated bucket' \
  'publisher list unrelated bucket'; do
  grep -qF "$required_probe" scripts/static-s3-credentials.sh || {
    echo "FAIL: static S3 verifier lost '$required_probe'" >&2
    fail=1
  }
done
# Round-18: the static credential Secrets must carry the operator's
# protected-from-tenant-mount label so a tenant App naming one in a mount
# field is refused even in a co-located (BEX_BUILD_NAMESPACE unset) install.
grep -qF '"app.bex.co/protected-from-tenant-mount":"true"' scripts/static-s3-credentials.sh || {
  echo "FAIL: static-s3-credentials.sh no longer stamps the protected-from-tenant-mount label" >&2
  fail=1
}
for required_live_scope_guard in \
  'expected default plus at least one tenant hosting namespace' \
  'App namespaces outside the admission-protected hosting set' \
  'get serviceaccounts -o json' \
  'get rolebindings -o json' \
  'kubectl auth can-i'; do
  grep -qF "$required_live_scope_guard" scripts/verify-static-site-security.sh || {
    echo "FAIL: static live verifier lost exhaustive scope guard '$required_live_scope_guard'" >&2
    fail=1
  }
done

echo "==> agent-session hibernation stays retired (ADR059 superseded 2026-10-25)"
retired_agent_env="$(yq -N '
  select(.kind == "Deployment" and .metadata.name == "bex-api") |
  .spec.template.spec.containers[] | select(.name == "api") |
  .env[] | select(.name | test("^BEX_AGENT_(SNAPSHOT_|MAX_PINNED_)")) | .name
' "$tmp/bex-operator-prod.yaml" | paste -sd, -)"
if [ -n "$retired_agent_env" ]; then
  echo "FAIL: bex-api still sets retired agent-snapshot env: $retired_agent_env" >&2
  fail=1
fi

echo "==> prod OpenBao raft config carries base's telemetry lines (w3/m6 sync trap)"
# The prod overlay REPLACES server.ha.raft.config wholesale (Helm does not merge
# HCL strings), so base's telemetry lines must be hand-duplicated there. w3/m6
# added unauthenticated_metrics_access to base only; production ran without it
# and the OpenBao scrape answered 403 — found live 2026-09-08 as OpenBaoSealed's
# third independent death layer (ADR088 §6 diagnosis). Enforce the sync note.
for openbao_marker in 'unauthenticated_metrics_access = true' 'prometheus_retention_time'; do
  grep -qF "$openbao_marker" deploy/gitops/overlays/prod/values/openbao.values.yaml || {
    echo "FAIL: prod openbao values lost '$openbao_marker' — its ha.raft.config replaces base wholesale and must carry base's telemetry lines" >&2
    fail=1
  }
done

echo "==> bex-api reads OpenBao through the active node (w4/m130)"
# OpenBao 2.5 standbys answer reads locally and may lag. The revision-checked
# env save reads its compare-and-set write straight back, so through the
# all-nodes Service it saw the previous version and failed after landing.
grep -A1 -F 'name: BEX_OPENBAO_URL' lego/operator/config/api/deployment.yaml \
  | grep -qF 'value: http://openbao-active.secrets.svc:8200' || {
  echo "FAIL: bex-api BEX_OPENBAO_URL must target openbao-active.secrets.svc (standby reads are eventually consistent)" >&2
  fail=1
}

echo "==> tenant rollout headroom stays preemptible, pool-scoped, and tier-sized"
# Every invariant below fails SILENTLY: the placeholder keeps running, the
# render stays green, and the only symptom is the original outage coming back
# (a rollout mints a node, the autoscaler reclaims it, the single replica is
# evicted mid-flight). See deploy/gitops/base/tenant-headroom.yaml for the
# 2026-09-12 production timeline this reconstructs.
headroom_yaml=deploy/gitops/base/tenant-headroom.yaml
headroom_priority="$(yq -N 'select(.kind=="PriorityClass" and .metadata.name=="bex-tenant-headroom") | .value' "$headroom_yaml")"
headroom_preemption="$(yq -N 'select(.kind=="PriorityClass" and .metadata.name=="bex-tenant-headroom") | .preemptionPolicy' "$headroom_yaml")"
# Two-sided bound. Non-negative => the placeholder stops being preemptible and
# starts EVICTING tenant workloads to seat itself. At or below -10 => it falls
# under Cluster Autoscaler's --expendable-pods-priority-cutoff default, so CA
# ignores it for scale-up and treats it as free to delete during scale-down
# simulation — the reservation silently stops reserving anything.
if ! [ "$headroom_priority" -lt 0 ] 2>/dev/null || [ "$headroom_priority" -le -10 ]; then
  echo "FAIL: bex-tenant-headroom priority is '$headroom_priority' (want -9..-1: below every real Pod, above CA's -10 expendable cutoff)" >&2
  fail=1
fi
if [ "$headroom_preemption" != Never ]; then
  echo "FAIL: bex-tenant-headroom preemptionPolicy is '$headroom_preemption' (want Never — the placeholder yields capacity, never takes it)" >&2
  fail=1
fi
headroom_deploy="select(.kind==\"Deployment\" and .metadata.name==\"tenant-headroom\")"
headroom_pod="$headroom_deploy | .spec.template.spec"
headroom_class="$(yq -N "$headroom_pod | .priorityClassName" "$headroom_yaml")"
headroom_grace="$(yq -N "$headroom_pod | .terminationGracePeriodSeconds" "$headroom_yaml")"
headroom_pool="$(yq -N "$headroom_pod | .nodeSelector.\"bex.co/pool\"" "$headroom_yaml")"
# Counted with `ea` (eval-all) and the collector OUTSIDE the select, which is the
# only form that yields exactly one number on both yq 4.44.6 (what CI pins) and
# 4.5x (what a developer is likely to have locally). Two shapes that look right
# and are not, both verified broken on the pinned version:
#   `select(...) | (.tolerations // []) | map(...) | length`  -> "0\n0"
#   `select(...) | [.tolerations[]? | ...] | length`          -> "0\n0"
# In each, the operator re-materializes for the document `select` filtered out, so
# the result is one line PER DOCUMENT and never compares equal to "0". The first
# shape shipped in d82cc98cd and made this check fail on every push from
# 2026-09-12 onward -- it never passed once. Keep the `ea` form, and if you change
# it, test against BOTH yq versions before trusting a local green.
headroom_build_tol="$(yq -N ea "[$headroom_pod | .tolerations[]? | select(.key==\"bex.co/build-only\" or .key==\"bex.co/serving-pool\")] | length" "$headroom_yaml")"
# The Pending-by-design placeholder must be the prod root app's LAST sync wave,
# or a full tenant pool stalls every sync behind it (see tenant-headroom.yaml).
headroom_wave="$(yq -N "$headroom_deploy | .metadata.annotations.\"argocd.argoproj.io/sync-wave\"" "$tmp/prod-apps.yaml")"
other_max_wave="$(yq -N ea '[select((.kind == "Deployment" and .metadata.name == "tenant-headroom") | not) | (.metadata.annotations."argocd.argoproj.io/sync-wave" // "0") | to_number] | max' "$tmp/prod-apps.yaml")"
for captured in headroom_priority headroom_preemption headroom_class headroom_grace headroom_pool headroom_build_tol headroom_wave other_max_wave; do
  scalar "$captured" "${!captured}" || fail=1
done
if [ "$headroom_class" != bex-tenant-headroom ]; then
  echo "FAIL: tenant-headroom Pods run at priorityClassName '$headroom_class' (want bex-tenant-headroom, or they are unpreemptible priority-0 Pods squatting on the serving pool)" >&2
  fail=1
fi
if [ "$headroom_grace" != 0 ]; then
  echo "FAIL: tenant-headroom terminationGracePeriodSeconds is '$headroom_grace' (want 0 — a preempting surge Pod waits out this grace before it gets the slot)" >&2
  fail=1
fi
if [ "$headroom_pool" != tenant ]; then
  echo "FAIL: tenant-headroom nodeSelector bex.co/pool is '$headroom_pool' (want tenant — headroom on the platform pool reserves capacity no rollout can use)" >&2
  fail=1
fi
if [ "$headroom_build_tol" != 0 ]; then
  echo "FAIL: tenant-headroom tolerates bex.co/build-only or bex.co/serving-pool — that holds an elastic BUILD node (ADR060 D8) or a dedicated serving-pool node (w2/m250) warm for rollouts that may not schedule there" >&2
  fail=1
fi
if ! [ "$headroom_wave" -gt "$other_max_wave" ] 2>/dev/null; then
  echo "FAIL: tenant-headroom sync-wave is '$headroom_wave' but the prod root app has a resource at wave $other_max_wave — the Pending-by-design placeholder must be the LAST wave, or a full tenant pool stalls every sync (w2/048)" >&2
  fail=1
fi
# Drift guard against the tier catalog: the reservation must be the shape of the
# Pod it stands in for. If `standard` grows and this does not, the placeholder
# under-reserves and the surge Pod is unschedulable again — with the added
# insult of paying for headroom that no longer fits anything.
for dim in cpu memory ephemeral-storage; do
  catalog_key=$dim
  case "$dim" in ephemeral-storage) catalog_key=ephemeralStorage ;; esac
  want="$(yq -N "(.compute.tiers[] | select(.id==\"standard\") | .$catalog_key) | tostring" lego/types/tiers/tiers.yaml)"
  for side in requests limits; do
    got="$(yq -N "$headroom_pod | (.containers[0].resources.$side.\"$dim\") | tostring" "$headroom_yaml")"
    if [ "$got" != "$want" ]; then
      echo "FAIL: tenant-headroom $side.$dim is '$got' but the standard compute tier is '$want' (lego/types/tiers/tiers.yaml) — the reservation must match the Pod it reserves for, requests == limits (Guaranteed)" >&2
      fail=1
    fi
  done
done
# The whole mechanism rests on CA's default expendable cutoff. Raising it above
# the placeholder's priority would make every reservation invisible in one line.
if grep -q 'expendable-pods-priority-cutoff' infra/clusterapi/autoscaler-values.yaml; then
  echo "FAIL: autoscaler-values.yaml sets expendable-pods-priority-cutoff — bex-tenant-headroom's priority is chosen against the -10 default; re-derive both together before pinning it" >&2
  fail=1
fi

echo "==> datastore PriorityClass changes nothing but the compute quota (w2/m247)"
# bex-datastore exists only so tenant-compute-quota can exclude it. Any value
# but 0 changes scheduling between datastores and services (above 0 it would
# preempt tenant Pods); globalDefault would hand every classless service the
# exemption. The name is the Go contract both bex-api and the operator use.
datastore_pc="$(yq -N 'select(.kind == "PriorityClass") |
  [.metadata.name, .value, .globalDefault, .preemptionPolicy] | join("|")' \
  deploy/gitops/base/datastore-priority.yaml | tr -d '\n')"
if [ "$datastore_pc" != 'bex-datastore|0|false|PreemptLowerPriority' ]; then
  echo "FAIL: datastore PriorityClass is '$datastore_pc' (want bex-datastore|0|false|PreemptLowerPriority)" >&2
  fail=1
fi
grep -qF 'DatastorePriorityClassName = "bex-datastore"' lego/types/v1alpha1/datastore_priority.go || {
  echo "FAIL: appv1alpha1.DatastorePriorityClassName no longer names deploy/gitops/base/datastore-priority.yaml's class" >&2
  fail=1
}
grep -qF 'deploy/gitops/base/datastore-priority.yaml' scripts/mock-cluster.sh || {
  echo "FAIL: scripts/mock-cluster.sh must install the datastore PriorityClass, or every local datastore Pod is refused" >&2
  fail=1
}

echo "==> render-v1 seccomp profile keeps its exact delta from RuntimeDefault (w6/m150)"
# The profile is generated (scripts/seccomp-render-v1/generate.sh); this pins
# what review accepted, so a regeneration or hand edit that widens it fails
# here: io_uring and user-namespace creation allowed, the kernel-attack-surface
# syscalls RuntimeDefault blocks still blocked, clone3 still ENOSYS.
if ! python3 - deploy/gitops/base/seccomp/bex-render-v1.json <<'PY'
import json, sys
p = json.load(open(sys.argv[1]))
assert p["defaultAction"] == "SCMP_ACT_ERRNO", "default action must deny"
allow = {n for r in p["syscalls"] if r["action"] == "SCMP_ACT_ALLOW" and not r.get("args") for n in r["names"]}
must_allow = {"io_uring_setup", "io_uring_enter", "io_uring_register", "clone", "unshare", "setns", "mount", "umount2", "pivot_root"}
must_block = {"bpf", "perf_event_open", "keyctl", "add_key", "request_key", "userfaultfd", "kexec_load", "kexec_file_load",
              "init_module", "finit_module", "delete_module", "fanotify_init", "lookup_dcookie", "quotactl", "syslog",
              "open_by_handle_at", "reboot", "swapon", "swapoff", "acct"}
missing = sorted(must_allow - allow)
widened = sorted(must_block & allow)
clone3 = [r for r in p["syscalls"] if "clone3" in r["names"]]
assert not missing, f"must allow: {missing}"
assert not widened, f"must stay blocked: {widened}"
assert clone3 and clone3[0]["action"] == "SCMP_ACT_ERRNO" and clone3[0].get("errnoRet") == 38, "clone3 must stay ENOSYS"
PY
then
  echo "FAIL: deploy/gitops/base/seccomp/bex-render-v1.json drifted from its reviewed delta (ADR089, w6/m150)" >&2
  fail=1
fi

# Argo refuses a whole sync when one object targets a namespace its project
# does not list, so one such object stalls every operator and bex-api roll
# (w10/m779: the node fence's kube-node-lease Role).
echo "==> every namespace config/prod renders into is a bex-platform AppProject destination"
missing_destinations="$(yq -N 'select(.metadata.namespace != null) | .metadata.namespace' "$tmp/bex-operator-prod.yaml" | sort -u \
  | while read -r ns; do
      NS="$ns" yq -e '.spec.destinations[] | select(.server == "https://kubernetes.default.svc" and .namespace == strenv(NS))' \
        deploy/gitops/base/appproject.yaml >/dev/null 2>&1 || printf '%s ' "$ns"
    done)"
if [ -n "$missing_destinations" ]; then
  echo "FAIL: config/prod renders into namespaces the bex-platform AppProject does not permit: $missing_destinations" >&2
  fail=1
fi

echo "==> egress-routed image-pull proxy hardening, service ports, and Cilium policies (w4/m717)"
if ! python3 - \
  "$tmp/bex-operator-prod.yaml" \
  "$tmp/bex-operator-default.yaml" \
  deploy/gitops/base/network-policies.yaml \
  deploy/gitops/base/tenant-node-egress.yaml \
  "$tmp/local-gitops.yaml" <<'PY'
import sys, yaml

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

prod = load_all(sys.argv[1])
default = load_all(sys.argv[2])
netpols = load_all(sys.argv[3])
cilium = load_all(sys.argv[4])
local_gitops = load_all(sys.argv[5])

def find(docs, kind, name, ns=None):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and (ns is None or d.get("metadata", {}).get("namespace") == ns)]

# Prod-only: absent from default/local operator render.
assert not find(default, "Deployment", "bex-image-pull-proxy", "bex-system"), "bex-image-pull-proxy must stay prod-only (absent from config/default)"

deps = find(prod, "Deployment", "bex-image-pull-proxy", "bex-system")
assert len(deps) == 1, "missing Deployment bex-system/bex-image-pull-proxy in config/prod"
dep = deps[0]
assert (dep["spec"].get("replicas") or 0) >= 2, "bex-image-pull-proxy must run >=2 replicas"
tmpl = dep["spec"]["template"]
labels = tmpl["metadata"]["labels"]
assert labels.get("app.bex.co/component") == "image-pull-proxy", "pod must carry app.bex.co/component=image-pull-proxy for CiliumEgressGatewayPolicy"
assert "app.bex.co/workspace" not in labels, "platform image-pull-proxy must not carry app.bex.co/workspace"
pspec = tmpl["spec"]
assert pspec.get("automountServiceAccountToken") is False, "automountServiceAccountToken must be false"
assert pspec.get("nodeSelector", {}).get("bex.co/pool") == "platform", "must schedule on bex.co/pool=platform"
assert pspec.get("securityContext", {}).get("runAsNonRoot") is True, "pod securityContext.runAsNonRoot must be true"
assert pspec.get("securityContext", {}).get("seccompProfile", {}).get("type") == "RuntimeDefault", "pod seccompProfile must be RuntimeDefault"
c = pspec["containers"][0]
assert c.get("command") == ["/image-pull-proxy"], "container command must be [/image-pull-proxy]"
sc = c.get("securityContext", {})
assert sc.get("allowPrivilegeEscalation") is False, "allowPrivilegeEscalation must be false"
assert sc.get("readOnlyRootFilesystem") is True, "readOnlyRootFilesystem must be true"
assert sc.get("capabilities", {}).get("drop") == ["ALL"], "must drop ALL capabilities"

pdbs = find(prod, "PodDisruptionBudget", "bex-image-pull-proxy", "bex-system")
assert len(pdbs) == 1 and pdbs[0]["spec"].get("minAvailable") == 1, "missing PDB minAvailable: 1 for bex-image-pull-proxy"

svcs = find(prod, "Service", "bex-image-pull-proxy", "bex-system")
assert len(svcs) == 1, "missing Service bex-system/bex-image-pull-proxy"
svc = svcs[0]
assert svc["spec"].get("type") == "NodePort", "bex-image-pull-proxy Service must be NodePort"
ports = svc["spec"].get("ports") or []
assert len(ports) == 1 and ports[0].get("port") == 3128 and ports[0].get("nodePort") == 30501, f"unexpected Service ports: {ports}"

# Excluded from bex-system's broad deny-tenant-ingress allow.
deny = find(netpols, "NetworkPolicy", "deny-tenant-ingress", "bex-system")
assert len(deny) == 1, "missing bex-system deny-tenant-ingress"
exprs = deny[0]["spec"]["podSelector"].get("matchExpressions") or []
excluded = {v for e in exprs if e.get("key") == "app.bex.co/component" and e.get("operator") == "NotIn" for v in (e.get("values") or [])}
assert "image-pull-proxy" in excluded, "deny-tenant-ingress must exclude image-pull-proxy"

# Tight CiliumNetworkPolicy ingress + egress guards.
ing = find(cilium, "CiliumNetworkPolicy", "image-pull-proxy-ingress", "bex-system")
assert len(ing) == 1, "missing CiliumNetworkPolicy image-pull-proxy-ingress"
ing_rules = ing[0]["spec"].get("ingress") or []
entities = {e for r in ing_rules for e in (r.get("fromEntities") or [])}
assert {"host", "remote-node"}.issubset(entities), "image-pull-proxy-ingress must admit host and remote-node"
assert "world" not in entities, "image-pull-proxy-ingress must never admit world"
sas = {ep["matchLabels"].get("k8s:io.cilium.k8s.policy.serviceaccount") for r in ing_rules for ep in (r.get("fromEndpoints") or [])}
assert sas == {"bex-controller-manager", "bex-api"}, f"unexpected ingress ServiceAccounts: {sas}"

eg = find(cilium, "CiliumNetworkPolicy", "image-pull-proxy-egress", "bex-system")
assert len(eg) == 1, "missing CiliumNetworkPolicy image-pull-proxy-egress"
eg_spec = eg[0]["spec"]
assert eg_spec.get("enableDefaultDeny", {}).get("egress") is True, "image-pull-proxy-egress must default-deny egress"
deny_entities = {e for r in (eg_spec.get("egressDeny") or []) for e in (r.get("toEntities") or [])}
assert {"host", "remote-node", "kube-apiserver"}.issubset(deny_entities), "image-pull-proxy-egress must deny host, remote-node, kube-apiserver"
deny_cidrs = {c for r in (eg_spec.get("egressDeny") or []) for c in (r.get("toCIDR") or [])}
for must_deny in ("169.254.0.0/16", "10.0.0.0/8", "100.64.0.0/10", "172.16.0.0/12", "192.168.0.0/16"):
    assert must_deny in deny_cidrs, f"image-pull-proxy-egress missing egressDeny {must_deny}"

# Local Calico overlay strips both CiliumNetworkPolicies.
assert not find(local_gitops, "CiliumNetworkPolicy", "image-pull-proxy-ingress", "bex-system"), "local overlay must strip image-pull-proxy-ingress"
assert not find(local_gitops, "CiliumNetworkPolicy", "image-pull-proxy-egress", "bex-system"), "local overlay must strip image-pull-proxy-egress"

# Production wires BEX_IMAGE_REGISTRY_PROXY_URL on both controller-manager and
# bex-api; default/local leaves both unset so local clusters dial directly.
want_proxy_url = "http://bex-image-pull-proxy.bex-system.svc.cluster.local:3128"
def env_val(docs, dep_name, env_name):
    ds = find(docs, "Deployment", dep_name, "bex-system")
    assert len(ds) == 1, f"missing Deployment bex-system/{dep_name}"
    for e in ds[0]["spec"]["template"]["spec"]["containers"][0].get("env") or []:
        if e.get("name") == env_name:
            return e.get("value")
    return None

for dep_name in ("bex-controller-manager", "bex-api"):
    assert env_val(prod, dep_name, "BEX_IMAGE_REGISTRY_PROXY_URL") == want_proxy_url, f"prod {dep_name} must set BEX_IMAGE_REGISTRY_PROXY_URL={want_proxy_url}"
    assert env_val(default, dep_name, "BEX_IMAGE_REGISTRY_PROXY_URL") is None, f"default {dep_name} must leave BEX_IMAGE_REGISTRY_PROXY_URL unset"
PY
then
  echo "FAIL: image-pull-proxy manifests or Cilium policies drifted (ADR125 D12, w4/m717)" >&2
  fail=1
fi

echo "==> node fence runs in production only, behind its allow-only egress policy (w10/m779, ADR127 F8)"
if ! python3 - \
  "$tmp/bex-operator-prod.yaml" \
  "$tmp/bex-operator-default.yaml" \
  deploy/gitops/base/node-fence-egress.yaml \
  "$tmp/local-gitops.yaml" \
  .github/workflows/deploy.yml <<'PY'
import sys, yaml
from urllib.parse import urlparse

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

prod, default, egress, local_gitops = (load_all(p) for p in sys.argv[1:5])
deploy_yml = open(sys.argv[5]).read()

def find(docs, kind, name, ns):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and d.get("metadata", {}).get("namespace") == ns]

assert not find(default, "Deployment", "bex-node-fence", "bex-capi"), "bex-node-fence must stay prod-only (absent from config/default)"
deps = find(prod, "Deployment", "bex-node-fence", "bex-capi")
assert len(deps) == 1, "config/prod must include ../node-fence (Deployment bex-capi/bex-node-fence)"
pod = deps[0]["spec"]["template"]
assert pod["metadata"]["labels"].get("app.bex.co/component") == "node-fence", "fence pods must carry app.bex.co/component=node-fence, the egress policy's selector"
c = pod["spec"]["containers"][0]
assert c.get("command") == ["/node-fence"], "fence container command must be [/node-fence]"
env = {e["name"]: e.get("value") for e in c.get("env") or []}
assert env.get("BEX_NODE_FENCE_PROVIDER") == "hcloud", "production fence must use the hcloud provider"
endpoint = env.get("BEX_NODE_FENCE_HCLOUD_ENDPOINT") or "https://api.hetzner.cloud/v1"
hetzner = urlparse(endpoint).hostname
assert "kubectl -n bex-capi rollout status deploy/bex-node-fence" in deploy_yml, "deploy.yml must wait for the node fence's rollout"

pols = find(egress, "CiliumNetworkPolicy", "node-fence-egress", "bex-capi")
assert len(pols) == 1, "missing CiliumNetworkPolicy bex-capi/node-fence-egress"
spec = pols[0]["spec"]
assert spec.get("endpointSelector") == {"matchLabels": {"app.bex.co/component": "node-fence"}}, "node-fence-egress must select the fence's pods"
assert spec.get("enableDefaultDeny", {}).get("egress") is True, "node-fence-egress must default-deny egress"
assert "egressDeny" not in spec and "ingress" not in spec and "ingressDeny" not in spec, "node-fence-egress holds allow-only egress rules"
rules = spec.get("egress") or []
assert len(rules) == 3, f"node-fence-egress must hold exactly DNS, Hetzner and the API server, got {len(rules)} rules"
for r in rules:
    assert not ({"toCIDR", "toCIDRSet", "toServices", "toGroups", "toNodes"} & set(r)), f"node-fence-egress rule widens past its three destinations: {r}"

def ports(r):
    return sorted((p["port"], p["protocol"]) for tp in r.get("toPorts") or [] for p in tp.get("ports") or [])

dns = [r for r in rules if "toEndpoints" in r]
assert len(dns) == 1 and dns[0]["toEndpoints"] == [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}], "node-fence-egress DNS must go to kube-dns only"
assert ports(dns[0]) == [("53", "ANY")], "node-fence-egress DNS must be port 53"
names = [n.get("matchName") for tp in dns[0]["toPorts"] for n in (tp.get("rules") or {}).get("dns") or []]
assert names and all(isinstance(n, str) and (n == hetzner or (n.startswith(hetzner + ".") and n.endswith(".cluster.local"))) for n in names), f"node-fence-egress may resolve only {hetzner} and its search expansions, got {names}"
assert hetzner in names, f"node-fence-egress must let the fence resolve {hetzner}"

fqdn = [r for r in rules if "toFQDNs" in r]
assert len(fqdn) == 1 and fqdn[0]["toFQDNs"] == [{"matchName": hetzner}], f"node-fence-egress must reach exactly {hetzner}, the fence's endpoint"
assert ports(fqdn[0]) == [("443", "TCP")], "node-fence-egress must reach Hetzner on TCP 443 only"

api = [r for r in rules if "toEntities" in r]
assert len(api) == 1 and api[0]["toEntities"] == ["kube-apiserver"], "node-fence-egress's only entity is kube-apiserver"
assert ports(api[0]) == [("443", "TCP"), ("6443", "TCP")], "node-fence-egress must reach the API server on 443 and its 6443 backend"

assert not find(local_gitops, "CiliumNetworkPolicy", "node-fence-egress", "bex-capi"), "local Calico overlay must strip node-fence-egress"
PY
then
  echo "FAIL: node fence wiring or its egress policy drifted (w10/m779, ADR127 F8)" >&2
  fail=1
fi

echo "==> log forwarder reaches only its four sources and the public internet (w6/m1002, ADR129 D3)"
if ! python3 - \
  "$tmp/bex-operator-default.yaml" \
  deploy/gitops/base/log-forwarder-egress.yaml \
  "$tmp/local-gitops.yaml" <<'PY'
import sys, yaml, ipaddress

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

default, egress, local_gitops = (load_all(p) for p in sys.argv[1:4])

def find(docs, kind, name, ns):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and d.get("metadata", {}).get("namespace") == ns]

deps = find(default, "Deployment", "bex-log-forwarder", "bex-system")
assert len(deps) == 1, "config/default must include ../logforwarder (Deployment bex-system/bex-log-forwarder)"
pod = deps[0]["spec"]["template"]
assert pod["metadata"]["labels"].get("app.bex.co/component") == "log-forwarder", "forwarder pods must carry app.bex.co/component=log-forwarder, the egress policy's selector"
assert deps[0]["spec"].get("replicas") == 1, "two forwarders would each send every line"
assert pod["spec"]["containers"][0].get("command") == ["/log-forwarder"], "forwarder command must be [/log-forwarder]"
assert pod["spec"]["serviceAccountName"] == "bex-log-forwarder", "the RBAC and the OpenBao role bind bex-log-forwarder"
# Render: "Log streaming traffic does not count against your workspace's outbound
# bandwidth usage". The egress meter runs on tenant and sandbox pool nodes only
# (config/egress-meter), so a pod pinned to the platform pool is never metered.
assert pod["spec"].get("nodeSelector") == {"bex.co/pool": "platform"}, "the forwarder must stay on the platform pool, where the egress meter does not run"

pols = find(egress, "CiliumNetworkPolicy", "log-forwarder-egress", "bex-system")
assert len(pols) == 1, "missing CiliumNetworkPolicy bex-system/log-forwarder-egress"
spec = pols[0]["spec"]
assert spec.get("endpointSelector") == {"matchLabels": {"app.bex.co/component": "log-forwarder"}}, "log-forwarder-egress must select the forwarder's pods"
assert spec.get("enableDefaultDeny", {}).get("egress") is True, "log-forwarder-egress must default-deny egress"
assert "ingress" not in spec and "egressDeny" not in spec, "log-forwarder-egress holds allow-only egress rules"
cidrs = []
for r in spec.get("egress") or []:
    assert not ({"toServices", "toGroups", "toNodes", "toFQDNs"} & set(r)), f"log-forwarder-egress rule widens past its destinations: {r}"
    assert set(r.get("toEntities") or []) <= {"kube-apiserver"}, f"log-forwarder-egress may reach only the API server by entity (never world, host, cluster or remote-node): {r}"
    for c in r.get("toCIDRSet") or []:
        cidrs.append(c)
public = [c for c in cidrs if c["cidr"] == "0.0.0.0/0"]
assert len(public) == 1, "log-forwarder-egress must hold one public-internet CIDR rule"
excepted = [ipaddress.ip_network(n) for n in public[0].get("except") or []]
for private in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "127.0.0.0/8", "100.64.0.0/10"):
    net = ipaddress.ip_network(private)
    assert any(net.subnet_of(e) for e in excepted), f"log-forwarder-egress's public rule must leave out {private}"
v6 = [c for c in cidrs if c["cidr"] == "::/0"]
assert len(v6) == 1, "log-forwarder-egress must hold one public IPv6 CIDR rule"
ex6 = [ipaddress.ip_network(n) for n in v6[0].get("except") or []]
for private in ("fc00::/7", "fe80::/10", "::1/128"):
    assert any(ipaddress.ip_network(private).subnet_of(e) for e in ex6), f"the IPv6 public rule must leave out {private}"
assert not find(local_gitops, "CiliumNetworkPolicy", "log-forwarder-egress", "bex-system"), "local Calico overlay must strip log-forwarder-egress"
PY
then
  echo "FAIL: log forwarder wiring or its egress policy drifted (w6/m1002, ADR129 D3)" >&2
  fail=1
fi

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

# The static server watches Apps through the API server, which Cilium also
# labels host/remote-node on the control-plane nodes, so its policy is
# allow-only: an egressDeny there, or an ingress rule that default-denies
# Traefik, would stop every static site. Its only pod destinations are
# kube-dns and the other static-server replicas' serving port, where it
# forwards a path to the replica that caches it (w37/m1135). The checker is
# run against the shapes it must refuse as well, so a weakened check fails
# here too.
echo "==> static server reaches only DNS, the API server, its peers' :8080 and the public internet (ADR103)"
if ! python3 - \
  "$tmp/prod-apps.yaml" \
  "$tmp/bex-operator-prod.yaml" \
  "$tmp/bex-operator-default.yaml" \
  "$tmp/local-gitops.yaml" <<'PY'
import copy, ipaddress, sys, yaml

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

prod_gitops, prod, default, local_gitops = (load_all(p) for p in sys.argv[1:5])
NAME, NS = "static-server-egress", "bex-system"
SELECTOR = {"matchLabels": {"app.bex.co/component": "static-server"}}
KUBE_DNS = [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}]
PEERS = [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": NS, "app.bex.co/component": "static-server"}}]
PRIVATE = {
    "0.0.0.0/0": ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "127.0.0.0/8", "100.64.0.0/10", "0.0.0.0/8"),
    "::/0": ("fc00::/7", "fe80::/10", "::1/128"),
}

def find(docs, kind, name, ns):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and d.get("metadata", {}).get("namespace") == ns]

def ports(r):
    return sorted((p.get("port"), p.get("endPort"), p.get("protocol")) for tp in r.get("toPorts") or [] for p in tp.get("ports") or [])

def problems(docs):
    pols = find(docs, "CiliumNetworkPolicy", NAME, NS)
    if len(pols) != 1:
        return [f"want one CiliumNetworkPolicy {NS}/{NAME}, got {len(pols)}"]
    spec = pols[0].get("spec") or {}
    errs = []
    def want(ok, msg):
        if not ok:
            errs.append(msg)
    want(spec.get("endpointSelector") == SELECTOR, "must select the static-server pods")
    want((spec.get("enableDefaultDeny") or {}).get("egress") is True, "must default-deny egress")
    want(not ({"egressDeny", "ingress", "ingressDeny"} & set(spec)), "holds allow-only egress rules: no egressDeny (it would override the API-server allow) and no ingress rule (it would default-deny Traefik)")
    rules = spec.get("egress") or []
    for r in rules:
        want(set(r) <= {"toEndpoints", "toEntities", "toCIDRSet", "toPorts"}, f"rule reaches past DNS, the API server and the public internet: {r}")
        want(set(r.get("toEntities") or []) <= {"kube-apiserver"}, f"its only entity is kube-apiserver, never world, host, remote-node or cluster: {r}")
        want(r.get("toEndpoints") in (None, KUBE_DNS, PEERS), f"its only endpoints are kube-dns and the static-server replicas: {r}")
    dns = [r for r in rules if r.get("toEndpoints") == KUBE_DNS]
    want(len(dns) == 1 and ports(dns[0]) == [("53", None, "ANY")], "must resolve through kube-dns on port 53")
    peers = [r for r in rules if r.get("toEndpoints") == PEERS]
    want(len(peers) == 1 and ports(peers[0]) == [("8080", None, "TCP")], "must reach the other replicas on their serving port 8080 alone")
    api = [r for r in rules if "toEntities" in r]
    want(len(api) == 1 and ports(api[0]) == [("443", None, "TCP"), ("6443", None, "TCP")], "must reach the API server on 443 and its 6443 backend")
    public = [r for r in rules if "toCIDRSet" in r]
    want(len(public) == 1 and ports(public[0]) == [("1", 65535, "TCP")], "must reach the public internet on every TCP port, in one rule")
    sets = [(c.get("cidr"), c.get("except") or []) for r in public for c in r["toCIDRSet"]]
    want(sorted(c for c, _ in sets) == sorted(PRIVATE), f"its CIDRs are exactly {sorted(PRIVATE)}, got {sets}")
    for cidr, excepts in sets:
        excepted = [ipaddress.ip_network(e) for e in excepts]
        for p in map(ipaddress.ip_network, PRIVATE.get(cidr, ())):
            want(any(p.version == e.version and p.subnet_of(e) for e in excepted), f"its {cidr} rule must leave out {p}")
    return errs

errs = problems(prod_gitops)
assert not errs, f"{NAME}: " + "; ".join(errs)
for render, where in ((prod, "config/prod"), (default, "config/default")):
    deps = find(render, "Deployment", "bex-static-server", NS)
    assert len(deps) == 1, f"{where} must render Deployment {NS}/bex-static-server"
    labels = deps[0]["spec"]["template"]["metadata"].get("labels") or {}
    assert labels.get("app.bex.co/component") == "static-server", f"{where} static-server pods must carry app.bex.co/component=static-server, {NAME}'s selector"
assert not find(local_gitops, "CiliumNetworkPolicy", NAME, NS), f"local Calico overlay must strip {NAME}"

def mutated(change):
    docs = copy.deepcopy(prod_gitops)
    change(find(docs, "CiliumNetworkPolicy", NAME, NS)[0]["spec"])
    return docs

def drop_except(cidr, private):
    def change(spec):
        for r in spec["egress"]:
            for c in r.get("toCIDRSet") or []:
                if c.get("cidr") == cidr:
                    c["except"] = [e for e in c.get("except") or [] if not ipaddress.ip_network(private).subnet_of(ipaddress.ip_network(e))]
    return change

bad = {
    "no policy": [d for d in prod_gitops if not find([d], "CiliumNetworkPolicy", NAME, NS)],
    "an egressDeny": mutated(lambda s: s.setdefault("egressDeny", []).append({"toEntities": ["remote-node"]})),
    "an ingress rule": mutated(lambda s: s.setdefault("ingress", []).append({"fromEntities": ["world"]})),
    "no default deny": mutated(lambda s: s.update(enableDefaultDeny={"egress": False})),
    "another selector": mutated(lambda s: s.update(endpointSelector={"matchLabels": {"app.bex.co/component": "static"}})),
    "a toNodes rule": mutated(lambda s: s["egress"].append({"toNodes": [{}]})),
    "a private toCIDR": mutated(lambda s: s["egress"].append({"toCIDR": ["10.0.0.0/8"]})),
    "a second 0.0.0.0/0 with no exceptions": mutated(lambda s: next(r for r in s["egress"] if "toCIDRSet" in r)["toCIDRSet"].insert(0, {"cidr": "0.0.0.0/0"})),
    "a wider DNS rule": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == KUBE_DNS)["toEndpoints"].append({"matchLabels": {"k8s:io.kubernetes.pod.namespace": NS}})),
    "peers on every port": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == PEERS).pop("toPorts")),
    "peers on the metrics port": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == PEERS)["toPorts"][0]["ports"].append({"port": "9090", "protocol": "TCP"})),
    "every bex-system pod as a peer": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == PEERS).update(toEndpoints=[{"matchLabels": {"k8s:io.kubernetes.pod.namespace": NS}}])),
    "another component as a peer": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == PEERS).update(toEndpoints=[{"matchLabels": {"k8s:io.kubernetes.pod.namespace": NS, "app.bex.co/component": "bex-api"}}])),
}
for entity in ("host", "remote-node", "world", "cluster", "all"):
    bad[f"the {entity} entity"] = mutated(lambda s, e=entity: next(r for r in s["egress"] if "toEntities" in r)["toEntities"].append(e))
for cidr, private in PRIVATE.items():
    for p in private:
        bad[f"{p} not excepted"] = mutated(drop_except(cidr, p))
accepted = [name for name, docs in bad.items() if not problems(docs)]
assert not accepted, f"the {NAME} check accepts: {accepted}"
PY
then
  echo "FAIL: the static server's egress policy drifted (ADR103)" >&2
  fail=1
fi

[ "$fail" -eq 0 ] && echo "PASS: gitops tree renders" || { echo "FAIL: see errors above" >&2; exit 1; }
