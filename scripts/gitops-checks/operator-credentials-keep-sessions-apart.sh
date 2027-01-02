#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/operator-credentials-keep-sessions-apart.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The operator's two scoped credentials (docs/ADR019-infra-credentials.md):
# bex-operator, held all day, reads, deletes Pods and Jobs, and fetches the
# certificate scripts/seal-secret.sh seals with;
# bex-operator-exec, minted for an hour, opens exec, attach and port-forward
# sessions where its admission policy opens them. That policy and
# scripts/operator-kubeconfig.sh run against a real API server in
# lego/operator/internal/controller/operator_credentials_envtest_test.go.
echo "==> the day-to-day operator credential opens no session, and the session one only sessions"
manifest=deploy/gitops/base/operator-daytoday-rbac.yaml
render="$(gitops_render prod-apps)"

# beyond_reads NAME RIGHTS: what kube-system's ServiceAccount NAME may do beyond
# reading whole resources. A write, a subresource (pods/exec, nodes/proxy,
# serviceaccounts/token), a wildcard and any Secret count.
beyond_reads() {
  local got
  got="$(account_rights kube-system "$1" | awk '!/^[^ ]+ [^\/*]*\/[^\/*]+: (get|list|watch)(,(get|list|watch))*$/ || / \/secrets[:[]/')"
  same "$2" "$got" "beyond reads, $1 must hold exactly the rights this check lists"
}
beyond_reads bex-operator "cluster-wide /pods/log: get
cluster-wide /pods: delete,get,list,watch
cluster-wide batch/jobs: delete,get,list,watch
kube-system /services/proxy[http:sealed-secrets:,http:sealed-secrets:http,sealed-secrets]: create,get"
beyond_reads bex-operator-exec "cluster-wide /pods/attach: create,get
cluster-wide /pods/exec: create,get
cluster-wide /pods/portforward: create,get"

# Production runs the session policy as the test ran it.
session_policy='[select(.metadata.name == "bex-operator-exec-namespaces")] | sort_by(.kind) | sort_keys(..)'
if [ "$(yq ea "$session_policy | length" "$manifest")" != 2 ] \
  || ! diff <(yq ea -o=json "$session_policy" "$manifest") <(yq ea -o=json "$session_policy" "$render") >&2; then
  echo "FAIL: production must render the bex-operator-exec-namespaces policy and its binding as $manifest has them" >&2
  fail=1
fi
