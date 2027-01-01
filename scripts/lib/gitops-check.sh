# shellcheck shell=bash
# What a scripts/gitops-checks/ file that runs as its own process starts from.
# Source it first, from the repository root:
#
#   cd "$(dirname "$0")/../.."
#   . scripts/lib/gitops-check.sh
#   render="$(gitops_render bex-operator-prod)"
#
# Such a check reads only the tree and the renders it names, sets nothing
# another check reads, and never writes to a render. It reports a failure on
# stderr and sets fail=1; the exit status follows by itself, so a check cannot
# forget to return it. A command that fails unexpectedly fails the check.
set -euo pipefail
# Sorted captures are compared with text spelled out in C order (w5/231).
export LC_ALL=C

fail=0
check_tmp="$(mktemp -d)"
gitops_check_exit() {
  local rc=$?
  rm -rf "$check_tmp"
  [ "$rc" -ne 0 ] || rc="$fail"
  exit "$rc"
}
trap gitops_check_exit EXIT

# same WANT GOT MESSAGE: fail with MESSAGE and the entries that differ unless
# the two sorted lists, one entry a line, are the same.
same() {
  [ "$1" != "$2" ] || return 0
  echo "FAIL: $3" >&2
  diff <(printf '%s\n' "$1") <(printf '%s\n' "$2") | sed -n 's/^</  missing:/p; s/^>/  extra:  /p' >&2 || true
  fail=1
}

# gitops_render NAME: print the path of a rendered manifest. gitops-validate.sh
# renders each once and names their directory in GITOPS_RENDERS; a check run
# alone renders what it needs. argo-sources is what production's Argo CD
# Applications deploy besides the other two (scripts/lib/gitops-argo-sources.sh);
# argocd-install is Argo CD itself (scripts/ops/argocd-manifest.sh).
gitops_render() {
  local source out
  case "$1" in
    bex-operator-prod) source=lego/operator/config/prod ;;
    prod-apps) source=deploy/gitops/overlays/prod ;;
    argo-sources | argocd-install) ;;
    *) echo "FAIL: gitops_render knows no render named $1" >&2; return 1 ;;
  esac
  if [ -n "${GITOPS_RENDERS:-}" ]; then
    out="$GITOPS_RENDERS/$1.yaml"
    [ -s "$out" ] || { echo "FAIL: $out is missing or empty" >&2; return 1; }
  elif [ "$1" = argo-sources ]; then
    out="$check_tmp/$1.yaml"
    bash scripts/lib/gitops-argo-sources.sh "$(gitops_render prod-apps)" >"$out" || return 1
  elif [ "$1" = argocd-install ]; then
    out="$check_tmp/$1.yaml"
    bash scripts/ops/argocd-manifest.sh >"$out" || return 1
  else
    out="$check_tmp/$1.yaml"
    kubectl kustomize "$source" >"$out" || return 1
  fi
  printf '%s\n' "$out"
}

# production_objects KINDS: the objects of the three renders production deploys
# whose kind matches the regular expression KINDS, one JSON object a line.
production_objects() {
  yq -o=json -I=0 "select(.kind | test(\"^($1)\$\"))" \
    "$(gitops_render argo-sources)" "$(gitops_render prod-apps)" "$(gitops_render bex-operator-prod)"
}

# rbac_objects: print the path of production's Roles, ClusterRoles and their
# bindings, read once a check.
rbac_objects() {
  local out="$check_tmp/rbac.json"
  [ -f "$out" ] || production_objects '(Cluster)?Role(Binding)?' >"$out" || return 1
  printf '%s\n' "$out"
}

# account_rights NAMESPACE NAME: every right production gives a ServiceAccount,
# by name or through a group it is in, one a line:
#
#   <namespace, or cluster-wide> <API group>/<resource>[<object names>]: <verbs>
account_rights() {
  local objects
  objects="$(rbac_objects)" || return 1
  jq -rs --arg namespace "$1" --arg name "$2" '
    map(select(.kind | endswith("Role"))) as $roles
    | def rules($kind; $namespace; $name):
        ([$roles[] | select(.kind == $kind and .metadata.name == $name and ($kind == "ClusterRole" or .metadata.namespace == $namespace))]
         | first // error("no render holds \($kind) \($name)"))
        | (.rules // [])[],
          ((.aggregationRule.clusterRoleSelectors // [])[].matchLabels as $labels
           | $roles[] | select(.kind == "ClusterRole" and ((.metadata.labels // {}) | contains($labels))) | (.rules // [])[]);
    [.[] | select(.kind | endswith("Binding"))
     | select(any(.subjects[]?; (.kind == "ServiceAccount" and .namespace == $namespace and .name == $name)
         or (.kind == "User" and .name == "system:serviceaccount:\($namespace):\($name)")
         or (.kind == "Group" and (.name | IN("system:serviceaccounts:\($namespace)", "system:serviceaccounts", "system:authenticated")))))
     | (if .kind == "ClusterRoleBinding" then "cluster-wide" else .metadata.namespace end) as $scope
     | rules(.roleRef.kind; .metadata.namespace; .roleRef.name)
     | (.resourceNames // [] | if . == [] then "" else "[\(join(","))]" end) as $names
     | .verbs as $verbs | (.apiGroups // [""])[] as $group
     | (.resources // .nonResourceURLs)[] | {right: "\($scope) \($group)/\(.)\($names)", verbs: $verbs}]
    | group_by(.right)[] | "\(.[0].right): \([.[].verbs[]] | unique | join(","))"' "$objects" | sort
}
