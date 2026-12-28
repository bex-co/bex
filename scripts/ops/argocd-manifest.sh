#!/usr/bin/env bash
# Print the Argo CD manifest production runs: the pinned upstream install.yaml
# with deploy/argocd/kustomization.yaml over it. deploy.yml applies the output
# as it is, and scripts/gitops-checks/argocd-install-needs-no-patch.sh reads it.
# Needs kubectl and the network, no cluster. Exit 75 when the download fails.
set -euo pipefail
cd "$(dirname "$0")/../.."

# A reviewed commit of argoproj/argo-cd, v3.4.6. Moving it moves the image in
# scripts/argocd-daemonset-health.test.sh too.
ARGO_INSTALL_COMMIT=e1becb74c728a992804d39c3ceb2e9e6ae58f0ae
ARGO_INSTALL_SHA256=752b5a2681f2522fc78ea12ba2d23be44a4523cfa5d9a55cf1907909cc23fc5d

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cp deploy/argocd/kustomization.yaml "$tmp/"
curl -fsSL --retry 5 --retry-all-errors --retry-delay 5 -o "$tmp/install.yaml" \
  "https://raw.githubusercontent.com/argoproj/argo-cd/$ARGO_INSTALL_COMMIT/manifests/install.yaml" || exit 75
printf '%s  %s\n' "$ARGO_INSTALL_SHA256" "$tmp/install.yaml" | sha256sum -c - >&2
kubectl kustomize "$tmp"
