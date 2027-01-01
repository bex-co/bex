#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/platform-accounts-hold-only-reviewed-rights.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# Every right production's renders give these accounts, compared whole. Who
# gives one of them another right adds it here, where a review sees it. kpack's
# controller and the two operator credentials have checks of their own.
echo "==> platform accounts hold only their reviewed rights"

# holds NAMESPACE NAME: the account holds exactly the rights on stdin.
holds() {
  local want got
  want="$(cat)"
  got="$(account_rights "$1" "$2")"
  same "$want" "$got" "ServiceAccount $1/$2 must hold exactly the rights this check lists"
}

# Cluster-wide the sandbox controller only reads, and no Secret. It writes a
# sandbox's objects through bex-tenant-sandbox-controller, in that workspace's
# sandbox namespace alone, and runs its snapshot Jobs in their own namespace.
holds opensandbox-system opensandbox-controller-manager <<'RIGHTS'
cluster-wide /configmaps: get,list,watch
cluster-wide /pods/status: get
cluster-wide /pods: get,list,watch
cluster-wide batch/jobs/status: get
cluster-wide batch/jobs: get,list,watch
cluster-wide sandbox.opensandbox.io/batchsandboxes/status: get
cluster-wide sandbox.opensandbox.io/batchsandboxes: get,list,watch
cluster-wide sandbox.opensandbox.io/pools/status: get
cluster-wide sandbox.opensandbox.io/pools: get,list,watch
cluster-wide sandbox.opensandbox.io/sandboxsnapshots/status: get
cluster-wide sandbox.opensandbox.io/sandboxsnapshots: get,list,watch
opensandbox-snapshot /events: create,patch
opensandbox-snapshot /pods: get,list,watch
opensandbox-snapshot batch/jobs/status: get
opensandbox-snapshot batch/jobs: create,delete,get,list,patch,update,watch
opensandbox-system /events: create,patch
opensandbox-system coordination.k8s.io/leases: create,delete,get,list,patch,update,watch
RIGHTS

# The lifecycle server likewise: no Secret and no Namespace, and its writes come
# from bex-tenant-sandbox-server.
holds opensandbox-system opensandbox-server <<'RIGHTS'
cluster-wide /configmaps: get,list,watch
cluster-wide /persistentvolumeclaims: get,list,watch
cluster-wide /pods: get,list,watch
cluster-wide /services: get,list,watch
cluster-wide node.k8s.io/runtimeclasses[gvisor,gvisor-docker]: get
cluster-wide sandbox.opensandbox.io/batchsandboxes: get,list,watch
cluster-wide sandbox.opensandbox.io/pools: get,list,watch
cluster-wide sandbox.opensandbox.io/sandboxsnapshots: get,list,watch
RIGHTS

# Barman's controller needs exactly get, list and watch on every Secret. With
# less, each new managed Postgres hangs in Provisioning while the old ones work
# (w7/m77); upstream's create and delete go unused. An upgrade can reorder the
# rules that deploy/gitops/charts/barman-cloud-plugin/kustomization.yaml patches
# by position, so read a new right here beside that patch.
holds cnpg-system plugin-barman-cloud <<'RIGHTS'
cluster-wide /secrets: get,list,watch
cluster-wide authentication.k8s.io/tokenreviews: create
cluster-wide authorization.k8s.io/subjectaccessreviews: create
cluster-wide barmancloud.cnpg.io/objectstores/finalizers: update
cluster-wide barmancloud.cnpg.io/objectstores/status: get,patch,update
cluster-wide barmancloud.cnpg.io/objectstores: create,delete,get,list,patch,update,watch
cluster-wide postgresql.cnpg.io/backups: get,list,watch
cluster-wide postgresql.cnpg.io/clusters/finalizers: update
cluster-wide rbac.authorization.k8s.io/rolebindings: create,get,list,patch,update,watch
cluster-wide rbac.authorization.k8s.io/roles: create,get,list,patch,update,watch
cnpg-system /configmaps: create,delete,get,list,patch,update,watch
cnpg-system /events: create,patch
cnpg-system coordination.k8s.io/leases: create,delete,get,list,patch,update,watch
RIGHTS

# The control-plane hand-off agent reads its own Node and writes nothing to the API.
holds kube-system bex-apiserver-handoff <<'RIGHTS'
cluster-wide /nodes: get
RIGHTS

# The bex-tenant-* ClusterRoles write Secrets and Pods. bex-api binds each one
# inside a workspace's own namespaces as it creates them (NamespaceReconciler,
# lego/backend/internal/store/namespaces.go), so Git binds none: cluster-wide it
# would reach every workspace, and in a platform namespace the platform.
bound="$(jq -r 'select((.kind | endswith("Binding")) and (.roleRef.name | startswith("bex-tenant-")))
  | "  \(.kind) \(.metadata.name) in \(.metadata.namespace // "every namespace") binds \(.roleRef.name)"' "$(rbac_objects)" | sort)"
if [ -n "$bound" ]; then
  echo "FAIL: only bex-api binds a bex-tenant-* ClusterRole, in a workspace's own namespace, but a render has:" >&2
  printf '%s\n' "$bound" >&2
  fail=1
fi
