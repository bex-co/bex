# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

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
