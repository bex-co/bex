# Whether bex-api may read the Secret $secret in the namespace $ns. The input is
# the array of the committed Role, ClusterRole and binding objects:
# scripts/backup-s3-credentials.test.sh and scripts/disk-snapshot-secret.test.sh
# ask it where a credential may be installed.
#
# Its ServiceAccount's grants are those manifests', and in a workspace's
# namespaces those its NamespaceReconciler binds
# (lego/backend/internal/store/namespaces.go).
def has($wanted): any(.[]?; . == "*" or IN($wanted[]));
def bound:
  if test("^tea-.*-sandbox$") then "bex-tenant-sandbox-api" elif startswith("tea-") then "bex-tenant-api" else "" end;
. as $objects
| ([{kind: "ClusterRole", name: ($ns | bound)}] + [.[]
    | select(.kind == "ClusterRoleBinding" or (.kind == "RoleBinding" and .metadata.namespace == $ns))
    | select(any(.subjects[]?; .kind == "ServiceAccount" and
        ((.name == "bex-api" and .namespace == "bex-system") or (.name == "api" and .namespace == "system"))))
    | .roleRef | {kind, name}]) as $roles
| any($objects[]
    | select({kind, name: .metadata.name} | IN($roles[]))
    | select(.kind == "ClusterRole" or .metadata.namespace == $ns)
    | .rules[]?;
    (.apiGroups | has([""])) and (.resources | has(["secrets"])) and (.verbs | has(["get", "list", "watch"]))
    and (.resourceNames == null or (.resourceNames | index($secret) != null)))
