#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/operator-credentials-keep-sessions-apart.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The operator's two scoped credentials (docs/ADR019-infra-credentials.md):
# bex-operator, held all day, reads, and deletes Pods and Jobs;
# bex-operator-exec, minted for an hour, opens exec, attach and port-forward
# sessions outside the namespaces its admission policy names. That policy and
# scripts/operator-kubeconfig.sh run against a real API server in
# lego/operator/internal/controller/operator_credentials_envtest_test.go.
echo "==> the day-to-day operator credential opens no session, and the session one only sessions"
manifest=deploy/gitops/base/operator-daytoday-rbac.yaml
render="$(gitops_render prod-apps)"

# expect_grants ROLE GRANTS: what ROLE grants beyond reading whole resources,
# one "<group>/<resource>: <verb>" a line. A write, a subresource (pods/exec,
# nodes/proxy, serviceaccounts/token), a wildcard and any Secret count.
expect_grants() {
  local got
  got="$(yq -o=json -I=0 "select(.kind == \"ClusterRole\" and .metadata.name == \"$1\")" "$render" \
    | jq -r '.rules[] | .verbs[] as $verb | .apiGroups[] as $group | .resources[] | "\($group)/\(.): \($verb)"' \
    | awk '!/^[^\/*]*\/[^\/*]+: (get|list|watch)$/ || /^\/secrets:/' | sort)"
  [ "$got" = "$2" ] || {
    printf 'FAIL: beyond reads, ClusterRole %s must grant exactly:\n%s\nand grants:\n%s\n' "$1" "$2" "$got" >&2
    fail=1
  }
}
expect_grants bex-operator-day-to-day "/pods/log: get
/pods: delete
batch/jobs: delete"
expect_grants bex-operator-exec "/pods/attach: create
/pods/attach: get
/pods/exec: create
/pods/exec: get
/pods/portforward: create
/pods/portforward: get"

# Each identity holds its own role and no other.
bindings="$(yq -o=json -I=0 'select(.kind == "ClusterRoleBinding" or .kind == "RoleBinding")' "$render" "$(gitops_render bex-operator-prod)" \
  | jq -r '.roleRef.name as $role | .subjects[]? | select(.namespace == "kube-system" and (.name | test("^bex-operator(-exec)?$"))) | "\(.name) \($role)"' | sort)"
[ "$bindings" = "bex-operator bex-operator-day-to-day
bex-operator-exec bex-operator-exec" ] || {
  printf 'FAIL: the operator credentials must each hold their own role alone, and hold:\n%s\n' "$bindings" >&2
  fail=1
}

# Production runs the session policy as the test ran it.
session_policy='[select(.metadata.name == "bex-operator-exec-namespaces")] | sort_by(.kind) | sort_keys(..)'
if [ "$(yq ea "$session_policy | length" "$manifest")" != 2 ] \
  || ! diff <(yq ea -o=json "$session_policy" "$manifest") <(yq ea -o=json "$session_policy" "$render") >&2; then
  echo "FAIL: production must render the bex-operator-exec-namespaces policy and its binding as $manifest has them" >&2
  fail=1
fi
