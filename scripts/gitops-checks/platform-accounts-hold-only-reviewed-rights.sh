#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/platform-accounts-hold-only-reviewed-rights.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# What production's renders let its accounts do, those of its registry charts
# included. Argo CD, clusterctl's providers and the charts
# .github/workflows/app-cluster.yml installs are in none of these renders.
echo "==> platform accounts hold only their reviewed rights"

# Every account that may read Secrets in all namespaces, reach a node through the
# API server's proxy, open a session in a Pod or write a Node, each with why. A
# chart whose new version or values give another account one of these rights adds
# its line here, where a review sees it. A role that no render holds, as
# Kubernetes' own, is listed too, because nothing here can read it.
reviewed="$(sed 's/ *#.*//' <<'ACCOUNTS'
bex-capi/bex-node-fence writes Nodes # marks an unreachable node out of service, all node-fence-admission.yaml lets it write
bex-capi/cluster-autoscaler-clusterapi-cluster-autoscaler writes Nodes # taints a node before it removes it
bex-system/bex-drain-guard writes Nodes # cordons a node before its roll, all drain-guard-admission.yaml lets it write
bex-system/bex-ssh-gateway opens pods/exec in default # a customer's SSH session into an instance
cert-manager/cert-manager reads Secrets cluster-wide # keeps each Certificate's key beside it
cert-manager/cert-manager-cainjector reads Secrets cluster-wide # copies a Certificate's CA into the webhooks that name it
cnpg-system/cnpg-operator-cloudnative-pg opens pods/exec cluster-wide # starts a backup inside its Postgres Pod
cnpg-system/cnpg-operator-cloudnative-pg reads Secrets cluster-wide # keeps each Cluster's credentials beside it
cnpg-system/plugin-barman-cloud reads Secrets cluster-wide # each ObjectStore's credentials (see its list below)
kube-system/bex-operator-exec opens pods/exec cluster-wide # the operator's session credential (operator-credentials-keep-sessions-apart.sh)
kube-system/metrics-server is bound to ClusterRole system:auth-delegator # asks the API server who calls it
kube-system/metrics-server is bound to Role extension-apiserver-authentication-reader # as above
kube-system/sealed-secrets reads Secrets cluster-wide # keeps each SealedSecret's Secret beside it
monitoring/prometheus-kube-state-metrics reads Secrets cluster-wide # kube_secret_created, for the alert on the kubeconfig's age
monitoring/prometheus-server reaches nodes/proxy cluster-wide # scrapes cAdvisor and the kubelet through it
secrets/openbao is bound to ClusterRole system:auth-delegator # asks the API server who logs in
traefik/traefik reads Secrets cluster-wide # the TLS certificate each Ingress names
ACCOUNTS
)"
held="$(jq -r '
  # may(RESOURCE; VERBS): the rule gives one of VERBS on a core resource.
  def may($resource; $verbs):
    (.group | IN("", "*")) and (.resource | IN("*", $resource, "*/" + ($resource | split("/")[1] // "")))
    and any(.verbs[]; IN("*", $verbs[]));
  ["create", "update", "patch", "delete", "deletecollection"] as $writes
  | (.scope == "cluster-wide") as $everywhere
  | (if .role then "is bound to \(.role)" else
      (select($everywhere and may("secrets"; ["get", "list", "watch"])) | "reads Secrets cluster-wide"),
      (select($everywhere and may("nodes/proxy"; ["get"] + $writes)) | "reaches nodes/proxy cluster-wide"),
      (select($everywhere and (may("nodes"; $writes) or may("nodes/status"; $writes))) | "writes Nodes"),
      (select(may("pods/exec"; ["get"] + $writes)) | "opens pods/exec " + if $everywhere then .scope else "in \(.scope)" end)
    end) as $right
  | "\(.subject) \($right)"' "$(bound_rights)" | sort -u)"
same "$reviewed" "$held" "every account that holds one of these rights must be on this check's list, with its reason"

# None of them runs beside customers' code: a Pod without the platform pool's or
# the control plane's nodeSelector may be put on a tenant, build or sandbox node.
production_objects 'DaemonSet|Deployment|StatefulSet|Job|CronJob' registry-charts | jq -r '
  "\(.kind) \(.metadata.namespace)/\(.metadata.name)" as $workload | .metadata.namespace as $namespace
  | (.spec.jobTemplate.spec // .spec).template.spec
  | select((.nodeSelector // {}) | (."bex.co/pool" == "platform" or has("node-role.kubernetes.io/control-plane")) | not)
  | "\($namespace)/\(.serviceAccountName // "default") \($workload)"' >"$check_tmp/beside"
[ -s "$check_tmp/beside" ] || { echo "FAIL: no render has a workload for tenant, build or sandbox nodes, so this check looks at nothing" >&2; fail=1; }
while read -r account workload; do
  while read -r right; do
    echo "FAIL: $workload may run on a tenant, build or sandbox node, so its account must hold none of these rights, but $right" >&2
    fail=1
  done < <(awk -v account="$account" '$1 == account' <<<"$held")
done <"$check_tmp/beside"

# Every right the renders give these accounts, compared whole. Who gives one of
# them another right adds it here. kpack's controller and the two operator
# credentials have checks of their own.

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

# The lifecycle server reads two RuntimeClasses cluster-wide and nothing else.
# The rest of its rights come from bex-tenant-sandbox-server.
holds opensandbox-system opensandbox-server <<'RIGHTS'
cluster-wide node.k8s.io/runtimeclasses[gvisor,gvisor-docker]: get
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

# The log shipper lists pods and reads the logs of some, and a scrape finds its
# targets, reads each node's metrics and is let in to etcd's: deploy/gitops/base/log-shipper-rbac.yaml
# and prometheus-rbac.yaml, in place of the charts' own roles. Loki calls nothing.
holds monitoring log-shipper <<'RIGHTS'
cluster-wide /pods/log: get
cluster-wide /pods: get,list,watch
RIGHTS
holds monitoring prometheus-server <<'RIGHTS'
cluster-wide //metrics: get
cluster-wide /nodes/proxy: get
cluster-wide /nodes: get,list,watch
cluster-wide /pods: get,list,watch
RIGHTS
holds monitoring loki </dev/null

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
