# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> privileged manifests and charts have immutable source identities"
if grep -En 'repoURL: https://|chart:' deploy/gitops/base/*.yaml; then
  echo "FAIL: base Applications must not resolve live external Helm repositories" >&2
  fail=1
fi
if grep -En 'raw\.githubusercontent\.com/.+/v[0-9].+/(manifests/)?install\.yaml|helm repo add' \
  .github/workflows/deploy.yml .github/workflows/app-cluster.yml scripts/ops/argocd-manifest.sh; then
  echo "FAIL: production workflows retain a mutable privileged artifact resolver" >&2
  fail=1
fi
grep -qF 'bash scripts/ops/helm-artifact.sh mirror' .github/workflows/deploy.yml || {
  echo "FAIL: deploy workflow lost immutable artifact gate: bash scripts/ops/helm-artifact.sh mirror" >&2
  fail=1
}
for required in \
  'ARGO_INSTALL_COMMIT=e1becb74c728a992804d39c3ceb2e9e6ae58f0ae' \
  'ARGO_INSTALL_SHA256=752b5a2681f2522fc78ea12ba2d23be44a4523cfa5d9a55cf1907909cc23fc5d'; do
  grep -qxF "$required" scripts/ops/argocd-manifest.sh || {
    echo "FAIL: scripts/ops/argocd-manifest.sh lost immutable artifact gate: $required" >&2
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
