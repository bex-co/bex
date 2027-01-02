#!/usr/bin/env bash
# install-autoscaler.sh — the ONE installer for the cluster-autoscaler (w1/m3),
# used by prod CI (.github/workflows/app-cluster.yml, infra cluster) and the
# local mock (scripts/mock-cluster.sh, kind mgmt). Owns the release name and
# namespace, and installs the chart deploy/helm-artifacts.lock pins, so the two
# environments cannot drift.
# Why it installs on the MANAGEMENT cluster, not via Argo: see the header of
# infra/clusterapi/autoscaler-values.yaml (the decision record).
#
# Usage: [CA_TAG=v1.34.5] [CHARTS_DIR=dir] scripts/install-autoscaler.sh [kube-context]
#
# CHARTS_DIR keeps the chart's archive between runs; unset, it is fetched again.
#
# CA_TAG pins the autoscaler IMAGE to the workload cluster's k8s minor (the
# chart default tracks the latest minor). This matters below the chart level:
# a newer CA's DRA informers can watch APIs an older apiserver does not serve —
# the informer cache never syncs and the main
# loop silently never starts (learned on prod, 2026-07-10). Unset ⇒ chart
# default, fine when the workload tracks recent k8s (the CAPD mock).
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=lib/helm-pinned.sh
. scripts/lib/helm-pinned.sh

CTX="${1:-}"
CA_TAG="${CA_TAG:-}"

# This script is the BOOTSTRAP-phase installer (management cluster, pre-pivot):
# CAPI objects in-cluster, workload reached via the CAPI-generated
# bex-kubeconfig secret. Post-pivot the autoscaler is Argo-managed in-cluster
# with clusterAPIMode=incluster-incluster (deploy/gitops/base/autoscaler.yaml);
# uninstall this release at pivot time (w1/m19 t007) so two autoscalers never
# manage the same MachineDeployments.
if [ -z "${CHARTS_DIR:-}" ]; then
  CHARTS_DIR=$(mktemp -d)
  trap 'rm -rf "$CHARTS_DIR"' EXIT
fi
chart=$(fetch_pinned_chart cluster-autoscaler "$CHARTS_DIR")
# --wait replaces a rollout wait on the chart's derived deployment name.
helm upgrade --install cluster-autoscaler "$chart" \
  ${CTX:+--kube-context=$CTX} \
  ${CA_TAG:+--set image.tag=$CA_TAG} \
  --set clusterAPIMode=kubeconfig-incluster \
  --set clusterAPIKubeconfigSecret=bex-kubeconfig \
  --namespace default \
  -f infra/clusterapi/autoscaler-values.yaml \
  --wait --timeout 10m
