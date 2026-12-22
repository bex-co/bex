# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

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
