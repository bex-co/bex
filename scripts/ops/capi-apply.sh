#!/usr/bin/env bash
# Apply a Cluster API overlay, keeping each pool the cluster moved onto its cpx
# fallback on that fallback (w22/m1235, docs/ADR053 § Fallback).
#
#   bash scripts/ops/capi-apply.sh infra/clusterapi/overlays/hetzner-caph/cluster.yaml
#
# app-cluster.yml runs it. sandbox-pool.yaml is applied by hand, one template
# at a time and never its MachineDeployment (the overlay's README.md).
#
# Git names each pool's cx template; during a cx stock-out the pool runs the
# fallback whose bex.co/returns-to names it, chosen in the cluster, and the
# cx-return CronJob moves it back once Hetzner creates the type again. A plain
# `kubectl apply -f` of the overlay would point that pool at cx while Hetzner
# still refuses it; scripts/ops/lib/capi_keep_live.py keeps the fallback. With
# every pool on the template git names, this is `kubectl apply -f OVERLAY`.
set -euo pipefail

overlay="${1:?usage: capi-apply.sh OVERLAY.yaml}"
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

kubectl create --dry-run=client -o json -f "$overlay" >"$work/desired.json"
kubectl -n "${CAPI_NAMESPACE:-bex-capi}" get \
  machinedeployments.cluster.x-k8s.io,kubeadmcontrolplanes.controlplane.cluster.x-k8s.io \
  -o json >"$work/live.json"
python3 "$here/lib/capi_keep_live.py" "$work/desired.json" "$work/live.json" >"$work/keep.json"
if [ -s "$work/keep.json" ]; then
  kubectl apply -f "$work/keep.json"
else
  kubectl apply -f "$overlay"
fi
