#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/gitops-pods-are-hardened.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The platform-pod baseline (w7/m58) over the Deployments, DaemonSets and
# StatefulSets that deploy/gitops itself renders. Names carry their namespace
# here, so the bare names the guard exempts do not count: a pod below the
# baseline is listed here with its reason, and leaves the list once it meets
# the baseline.
echo "==> deploy/gitops' own pods meet the platform hardening baseline"
render="$(gitops_render prod-apps)"
pods="$(yq 'select(.kind == "Deployment" or .kind == "DaemonSet" or .kind == "StatefulSet")
  | .metadata.name = (.metadata.namespace + "/" + .metadata.name)' "$render")"
# names EXPRESSION: the pods it selects, sorted.
names() {
  yq ea -N "$1" - <<<"$pods" | sed '/^$/d' | sort
}

# The two CSI pods mount NFS shares, which takes a privileged container.
# coredns is a patch of kubeadm's Deployment (coredns-spread.yaml), whose
# containers are kubeadm's. seccomp-profiles writes the profiles into the
# kubelet's directory as root.
same "bex-sfs/bex-sfs-csi-controller
bex-sfs/bex-sfs-csi-node
kube-system/coredns
kube-system/seccomp-profiles" "$(names "$(cat scripts/lib/platform-pod-hardening-guard.yq)")" \
  "the pods below the hardening baseline (scripts/lib/platform-pod-hardening-guard.yq) are not the ones $0 exempts"

# Of these pods, only these two call the Kubernetes API with a default token.
same "bex-sfs/bex-sfs-csi-controller
kube-system/coredns" "$(names 'select(.spec.template.spec.automountServiceAccountToken != false) | .metadata.name')" \
  "the pods without automountServiceAccountToken: false are not the ones $0 exempts"
