# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# App SSH gateway trust-boundary guard (w2/m39, docs/ADR035-ssh.md): only the
# namespace Role and the per-tenant ClusterRole may grant pods/exec, and they
# grant create (an SPDY exec) and get (a WebSocket exec, w22/036) only. The
# bex-api Role must stay read-only for pods and must never acquire exec: get on
# pods/exec alone is a WebSocket exec.
echo "==> SSH gateway pods/exec isolation"
SSH_RBAC="deploy/gitops/base/bex-ssh-apps-rbac.yaml"
exec_verbs="$(yq -N '. | select(.kind == "Role") | .rules[] | select(.resources[] == "pods/exec") | .verbs | sort | join(",")' "$SSH_RBAC")"
if [ "$exec_verbs" != "create,get" ]; then
  echo "FAIL: SSH gateway pods/exec verbs are '$exec_verbs', want exactly create,get" >&2
  fail=1
fi
tenant_exec_verbs="$(yq -N '. | select(.kind == "ClusterRole" and .metadata.name == "bex-tenant-ssh-gateway") | .rules[] | select(.resources[] == "pods/exec") | .verbs | sort | join(",")' deploy/gitops/base/tenant-namespace-clusterroles.yaml)"
if [ "$tenant_exec_verbs" != "create,get" ]; then
  echo "FAIL: bex-tenant-ssh-gateway pods/exec verbs are '$tenant_exec_verbs', want exactly create,get (get is a WebSocket exec, w22/036)" >&2
  fail=1
fi
api_rbac_resources="$(yq -N '. | select(.kind == "Role" or .kind == "ClusterRole") | .rules[]? | .resources[]?' \
  deploy/gitops/base/bex-api-apps-rbac.yaml lego/operator/config/api/rbac.yaml)"
# The three resources RBAC matches with pods/exec.
api_exec_resources="$(grep -xE 'pods/exec|\*/exec|\*' <<<"$api_rbac_resources" | sort -u | paste -sd' ' - || true)"
if [ -n "$api_exec_resources" ]; then
  echo "FAIL: bex-api RBAC gained pods/exec through '$api_exec_resources' — keep exec isolated to the SSH gateway" >&2
  fail=1
fi
ssh_metrics_port="$(yq -N '.spec.ports[] | select(.name == "metrics") | .port' lego/operator/config/ssh/service.yaml)"
# One target per pod, never the Service: the two replicas count apart, and a
# scrape of the ClusterIP stores one replica's series only (w36/043).
ssh_scrape="$(yq -N -o=json -I=0 '
  .spec.source.helm.values | from_yaml |
  .serverFiles."prometheus.yml".scrape_configs[] |
  select(.job_name == "bex-ssh-gateway")' deploy/gitops/base/prometheus.yaml | jq -r '
    [.static_configs[]?.targets[], (.kubernetes_sd_configs[]? | .role, .namespaces.names[]),
     (.relabel_configs[]? | "\(.source_labels | join(";"))=\(.regex // .replacement // "")>\(.target_label // .action)")]
    | join(" ")')"
want_ssh_scrape='pod bex-system __meta_kubernetes_pod_label_app_kubernetes_io_component=ssh-gateway>keep __meta_kubernetes_pod_ip=${1}:9090>__address__ __meta_kubernetes_pod_name=>pod'
if [ "$ssh_metrics_port" != "9090" ] || [ "$ssh_scrape" != "$want_ssh_scrape" ]; then
  echo "FAIL: SSH gateway metrics must remain internal on :9090 and be scraped from each pod, got port '$ssh_metrics_port' and job '$ssh_scrape'" >&2
  fail=1
fi
ssh_rbac_resources="$(yq -N '. | select(.kind == "Role" or .kind == "ClusterRole") | .rules[]? | .resources[]?' "$SSH_RBAC")"
if grep -qx 'secrets' <<<"$ssh_rbac_resources"; then
  echo "FAIL: SSH gateway RBAC must never grant Secret access" >&2
  fail=1
fi
# ADR043 spread tenant Apps into per-workspace <ws> namespaces, so the gateway
# resolves an incoming srv-<id> to its App + namespace with a CLUSTER-SCOPED App
# List (core.AuthorizeApp / appNamespaceByName) — the same pattern and
# justification as bex-api. The gateway's only other cluster-wide grant is
# list on Nodes: the sandbox credential broker refuses every node address on
# every port (w8-routine/449), as the agent egress proxy does on its ports,
# and list on CiliumNodes: the broker's transparent entry
# binds a connection to a Pod only from the Cilium internal address of the
# Pod's node (w4/m1208). Nothing else: no Secrets (checked above), no
# pods, no pods/exec — the sensitive verbs stay namespaced via the per-tenant
# bex-tenant-ssh-gateway binding and must never widen to cluster scope.
ssh_cluster_role_rules="$(yq -N '. | select(.kind == "ClusterRole") | .rules[] | [.apiGroups | join(","), .resources | join(","), .verbs | sort | join(",")] | join("|")' "$SSH_RBAC" | sed '/^$/d')"
if [ "$ssh_cluster_role_rules" != $'app.bex.co|apps|get,list,watch\n|nodes|list\ncilium.io|ciliumnodes|list' ]; then
  echo "FAIL: SSH gateway ClusterRoles may grant only read-only Apps (get,list,watch), list on Nodes and list on CiliumNodes; got '$ssh_cluster_role_rules'" >&2
  fail=1
fi
# bex-api reads the sandbox storage meter's Zot credentials (w22/m321): exactly
# one Secret, by name, and only `get`. Any widening would let a compromised bex-api
# pod read the registry namespace's other credentials (zot-htpasswd, zot-config).
sandbox_registry_rules="$(yq -N '. | select(.kind == "Role" and .metadata.name == "bex-api-sandbox-registry") | .rules[] | [.apiGroups | join(","), .resources | join(","), (.resourceNames // []) | join(","), .verbs | sort | join(",")] | join("|")' deploy/gitops/base/bex-api-sandbox-registry-rbac.yaml)"
if [ "$sandbox_registry_rules" != '|secrets|bex-sandbox-registry|get' ]; then
  echo "FAIL: bex-api's registry-namespace Role must grant exactly get on the Secret bex-sandbox-registry; got '$sandbox_registry_rules'" >&2
  fail=1
fi
bex_api_ingress_verbs="$(yq -N '. | select(.kind == "Role" and .metadata.name == "bex-api-apps") | .rules[] | select(.apiGroups[] == "networking.k8s.io" and .resources[] == "ingresses") | .verbs | sort | join(",")' deploy/gitops/base/bex-api-apps-rbac.yaml)"
if [ "$bex_api_ingress_verbs" != "get,list" ]; then
  echo "FAIL: bex-api tenant Role needs exactly get,list on Ingresses for exact-router egress accounting; got '$bex_api_ingress_verbs'" >&2
  fail=1
fi
# Guard recovery's exact read-only grants in both the bootstrap/default Role and
# the per-tenant ClusterRole bound into ADR043 workspace namespaces.
for recovery_role_spec in \
  'Role:bex-api-apps:deploy/gitops/base/bex-api-apps-rbac.yaml' \
  'ClusterRole:bex-tenant-api:deploy/gitops/base/tenant-namespace-clusterroles.yaml'; do
  IFS=: read -r recovery_kind recovery_name recovery_file <<<"$recovery_role_spec"
  cnpg_backup_shape="$(yq -N ". | select(.kind == \"$recovery_kind\" and .metadata.name == \"$recovery_name\") | .rules[] | select(.apiGroups[] == \"postgresql.cnpg.io\" and .resources[] == \"backups\") | [(.resources | sort | join(\",\")), (.verbs | sort | join(\",\"))] | join(\"|\")" "$recovery_file" | sed '/^$/d')"
  barman_window_shape="$(yq -N ". | select(.kind == \"$recovery_kind\" and .metadata.name == \"$recovery_name\") | .rules[] | select(.apiGroups[] == \"barmancloud.cnpg.io\" and .resources[] == \"objectstores\") | [(.resources | sort | join(\",\")), (.resourceNames | sort | join(\",\")), (.verbs | sort | join(\",\"))] | join(\"|\")" "$recovery_file" | sed '/^$/d')"
  if [ "$cnpg_backup_shape" != "backups|list" ]; then
    echo "FAIL: $recovery_name needs exactly list on CNPG backups for managed-Postgres recovery; got '$cnpg_backup_shape'" >&2
    fail=1
  fi
  if [ "$barman_window_shape" != "objectstores|bex-tenant-postgres|get" ]; then
    echo "FAIL: $recovery_name needs get on only Barman ObjectStore bex-tenant-postgres; got '$barman_window_shape'" >&2
    fail=1
  fi
done
ssh_cluster_binding="$(kubectl kustomize lego/operator/config/default | yq -N '. | select(.kind == "ClusterRoleBinding") | .subjects[]? | select(.kind == "ServiceAccount" and .name == "bex-ssh-gateway") | .name')"
if [ -n "$ssh_cluster_binding" ]; then
  echo "FAIL: SSH gateway must not have cluster-wide RBAC in its operator deployment overlay (cluster-scoped grants live only in bex-ssh-apps-rbac.yaml, policed above)" >&2
  fail=1
fi
ssh_namespace="$(yq -N '. | select(.kind == "Role") | .metadata.namespace' "$SSH_RBAC")"
ssh_namespaced_rules="$(yq -N '. | select(.kind == "Role") | .rules[] | [.apiGroups | join(","), .resources | join(","), .verbs | sort | join(",")] | join("|")' "$SSH_RBAC")"
if [ "$ssh_namespace" != 'default' ] || [ "$ssh_namespaced_rules" != $'app.bex.co|apps|get,list\n|pods|get,list\n|pods/exec|create,get' ]; then
  echo "FAIL: SSH gateway tenant Role must remain default-only App/pod get/list + pods/exec create,get" >&2
  fail=1
fi
ssh_rendered="$(kubectl kustomize lego/operator/config/default)"
ssh_service_name="$(yq -N 'select(.kind == "Service" and .metadata.name == "bex-ssh-gateway") | .metadata.name' <<<"$ssh_rendered")"
ssh_route_service="$(yq -N 'select(.kind == "IngressRouteTCP" and .metadata.name == "bex-ssh-gateway") | .spec.routes[0].services[0].name' <<<"$ssh_rendered")"
if [ -z "$ssh_service_name" ] || [ "$ssh_route_service" != "$ssh_service_name" ]; then
  echo "FAIL: rendered SSH TCP route targets '$ssh_route_service', want rendered Service '$ssh_service_name'" >&2
  fail=1
fi
ssh_prod_values="deploy/gitops/overlays/prod/values/traefik.values.yaml"
ssh_prod_port="$(yq -N '[.ports.ssh.port, .ports.ssh.exposedPort, .ports.ssh.expose.default, .ports.ssh.protocol] | join(":")' "$ssh_prod_values")"
if [ "$ssh_prod_port" != '2222:22:true:TCP' ]; then
  echo "FAIL: production Traefik SSH port must expose TCP/22 to container entrypoint 2222; got '$ssh_prod_port'" >&2
  fail=1
fi

# No platform NetworkPolicy, a new one included, may admit the tenant apps
# namespace ("default") (w6/m6/t004, docs/ADR022-tenant-isolation.md
# §platform-side). What each deny-tenant-ingress admits is
# platform-network-policies-are-as-reviewed.sh's and, for secrets,
# openbao-admits-its-callers.sh's. verify-tenant-isolation.sh proves it live.
POL="deploy/gitops/base/network-policies.yaml"
if [ -f "$POL" ]; then
  echo "==> $POL admits no tenant apps namespace"
  cnt="$(yq -N '. | select(.kind=="NetworkPolicy") | .spec.ingress[].from[]? | .namespaceSelector.matchLabels["kubernetes.io/metadata.name"]' "$POL" | grep -cx default || true)"
  [ "$cnt" -eq 0 ] || { echo "FAIL: a platform NetworkPolicy allow-lists the tenant apps namespace (default)" >&2; fail=1; }
fi

# RBAC least-privilege guard (w7/m7, docs/ADR028-security-review.md): the operator
# (bex-manager-role) and bex-api (bex-api-role) must NOT grant cluster-wide secrets
# read. Secrets access is scoped to the apps namespace via namespace-scoped Roles in
# deploy/gitops/base/*-apps-rbac.yaml. A regression that re-broadens either
# ClusterRole to include "secrets" get/list/watch/* fails CI before it can merge.
# Checks the source ClusterRole files directly (no kustomize needed — the prefixed
# names in the rendered output cannot add rules not present in the source).
for rbac_file in lego/operator/config/rbac/role.yaml lego/operator/config/api/rbac.yaml; do
  secret_verbs="$(yq -N '. | select(.kind=="ClusterRole") | .rules[]? | select(.resources[]? == "secrets") | .verbs[]?' "$rbac_file")"
  if grep -qE '^(get|list|watch|\*)$' <<<"$secret_verbs"; then
    echo "FAIL: $rbac_file ClusterRole grants cluster-wide secrets read — scope to a namespace Role in deploy/gitops/base/*-apps-rbac.yaml" >&2
    fail=1
  fi
done
