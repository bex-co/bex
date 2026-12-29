# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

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
  "local letsencrypt-dns01-delegated|acme=false|selfSigned=true,letsencrypt-prod|acme=false|selfSigned=true,letsencrypt-staging|acme=false|selfSigned=true" \
  "prod letsencrypt-dns01-delegated|acme=true|selfSigned=false,letsencrypt-prod|acme=true|selfSigned=false,letsencrypt-staging|acme=true|selfSigned=false"; do
  overlay="${want%% *}"
  got="$(render_issuers "$overlay")" || got="the issuer chart did not render with the $overlay patches"
  if [ "$got" != "${want#* }" ]; then
    echo "FAIL: $overlay ClusterIssuers: got '$got', want '${want#* }' (local self-signs, prod uses ACME)" >&2
    fail=1
  fi
done
