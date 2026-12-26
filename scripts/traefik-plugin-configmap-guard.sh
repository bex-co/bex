#!/usr/bin/env bash
# traefik-plugin-configmap-guard.sh — ship gate 30 (scripts/ship-gates.sh).
#
# Traefik loads its local edge plugins only at startup, from ConfigMaps whose
# names kustomize derives from the plugins' files
# (deploy/gitops/charts/traefik-plugins), and mounts each by the exact name
# deploy/gitops/base/values/traefik.values.yaml gives it. A plugin change that
# leaves that name as it was keeps the edge on the old code, and gitops
# (render)'s check of the same names (scripts/gitops-checks/
# traefik-mounts-current-configmap-local.sh) fails only after the push:
# 684d63573b and 1767826bed did (w8-routine/527). This compares kustomize's
# names with the mounted ones and names the one to set.
#
#   bash scripts/traefik-plugin-configmap-guard.sh   # checks the tree it is in
#
# Needs kubectl (its built-in kustomize) and yq v4, as gitops-validate.sh does.
set -euo pipefail
cd "$(dirname "$0")/.."
plugins=deploy/gitops/charts/traefik-plugins
values=deploy/gitops/base/values/traefik.values.yaml
for tool in kubectl yq; do
  command -v "$tool" >/dev/null 2>&1 || {
    echo "ship-gates: $tool is not on PATH, so the Traefik plugin ConfigMap names cannot be checked; install it (gitops-validate.sh needs it too)" >&2
    exit 1
  }
done
generated=$(kubectl kustomize "$plugins" | yq -N 'select(.kind == "ConfigMap") | .metadata.name')
[ -n "$generated" ] || {
  echo "ship-gates: $plugins generates no ConfigMap, so no plugin name was checked" >&2
  exit 1
}
fail=0
for name in $generated; do
  # Each generated name is "<volume>-<hash>", mounted under the volume of the base name.
  volume=${name%-*}
  mounted=$(yq -N ".deployment.additionalVolumes[] | select(.name == \"$volume\") | .configMap.name" "$values")
  if [ "$mounted" != "$name" ]; then
    echo "ship-gates: $values mounts ConfigMap '${mounted:-none}' for volume $volume, but $plugins now generates '$name': set that volume's configMap name to $name and amend, or the edge keeps the old plugin code" >&2
    fail=1
  fi
done
exit "$fail"
