#!/usr/bin/env bash
# The upstream manifests a local cluster applies, pinned by version and sha256
# as deploy/helm-artifacts.lock pins the charts. To move one, change the version
# in its URL and the sha256 of the file that URL serves, together.
#
#   . scripts/lib/manifests-pinned.sh
#   manifest=$(fetch_pinned_manifest calico "$dir") && kubectl apply -f "$manifest"
#
# Callers run from the repo root.

# manifest_pin NAME prints "URL SHA256".
manifest_pin() {
  case $1 in
  calico)
    echo "https://raw.githubusercontent.com/projectcalico/calico/v3.28.2/manifests/calico.yaml be59408bf990e96276f631d2f9285c2a0f9802194c0ad1cecdb6d9c52623a1c8"
    ;;
  # Production's version, from the release's one manifest instead of its chart.
  cert-manager)
    echo "https://github.com/cert-manager/cert-manager/releases/download/v1.20.3/cert-manager.yaml 7ee74ba06845213e96d8ceaff3d20dd51e682765c1418eddda4e8780ba082261"
    ;;
  # v0.0.38 or later: v0.0.30 to v0.0.37 deadlock on their config lock. A provision
  # read-locks it and locks it again inside (getPathOnNode -> isSharedFilesystem);
  # when the 30-second config refresh asks for the write lock in between, every
  # provision and delete on the cluster waits forever, and the provisioner logs
  # `Provisioning` and makes no volume (dev-22's bex-db, w22/146).
  local-path-storage)
    echo "https://raw.githubusercontent.com/rancher/local-path-provisioner/v0.0.39/deploy/local-path-storage.yaml 6e588dc255fea9799e13e5d34336fbd84fe1d9a9700acf61c6dd6138cc754103"
    ;;
  *)
    echo "error: scripts/lib/manifests-pinned.sh pins no manifest $1" >&2
    return 1
    ;;
  esac
}

# fetch_pinned_manifest NAME DIR puts NAME's pinned manifest in DIR, refuses it
# unless its sha256 matches the pin, and prints the file's path. One already
# there that matches is used as it is.
fetch_pinned_manifest() {
  local pin url sha out
  pin=$(manifest_pin "$1") || return 1
  read -r url sha <<<"$pin"
  out="$2/$1-${sha:0:12}.yaml"
  mkdir -p "$2" || return 1
  bash scripts/ci-fetch-verified.sh "$url" "$sha" "$out" 3 >/dev/null || return 1
  printf '%s\n' "$out"
}
