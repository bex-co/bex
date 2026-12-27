#!/usr/bin/env bash
# Runs on its own (scripts/lib/gitops-check.sh): bash scripts/gitops-checks/host-privileged-pods-stay-out-operator-sessions.sh
cd "$(dirname "$0")/../.."
. scripts/lib/gitops-check.sh

# The one-hour operator session credential (docs/ADR019-infra-credentials.md
# §7) opens no session in a Pod that holds its node's privileges: one that is
# privileged, shares the host's network, PID or IPC namespace, or mounts a host
# path. Its admission policy, bex-operator-exec-namespaces in
# deploy/gitops/base/operator-daytoday-rbac.yaml, opens the platform namespaces
# it lists (openNamespaces, and forwardNamespaces for a port-forward) and
# refuses, in those, the Pods whose names start with a listed prefix
# (refusedPods). Every such workload production runs sits in a namespace that
# is not listed or carries a listed prefix: those of the two kustomize renders,
# those of every other Argo CD source in this repository, and those an external
# chart's values ask for (the argo-sources render). So does every namespace
# whose Pods no render shows, because a ServiceAccount creates them where Pod
# Security admits privileged ones. The policy itself runs against a real API
# server in lego/operator/internal/controller/operator_credentials_envtest_test.go.
echo "==> no production workload with node privileges is open to an operator session"
apps="$(gitops_render prod-apps)"
operator="$(gitops_render bex-operator-prod)"
sources="$(gitops_render argo-sources)"
objects="$check_tmp/objects.json"
yq ea -o=json -I=0 '.' "$apps" "$operator" "$sources" | jq -s . >"$objects"

# literal NAME: the session policy's variable NAME, a CEL literal of quoted
# strings, as JSON. Anything else (a reference, a call) fails to parse and fails
# the check.
literal() {
  local expression
  expression="$(jq -r --arg name "$1" '[.[] | select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-operator-exec-namespaces")
    | .spec.variables[]? | select(.name == $name) | .expression][0] // ""' "$objects")"
  [ -n "$expression" ] || { echo "FAIL: production renders no bex-operator-exec-namespaces policy with a $1 variable" >&2; return 1; }
  tr "'" '"' <<<"$expression" | jq -ce . 2>/dev/null \
    || { echo "FAIL: the policy's $1 is not a literal of quoted strings: $expression" >&2; return 1; }
}
namespaces="$(literal openNamespaces)" || { fail=1; exit; }
forwards="$(literal forwardNamespaces)" || { fail=1; exit; }
pods="$(literal refusedPods)" || { fail=1; exit; }
# A workload that names no namespace could land in an open one.
open="$(jq -cn --argjson namespaces "$namespaces" --argjson forwards "$forwards" '$namespaces + $forwards + [""]')"

# refused: whether the Pods named $pod (a prefix) in $namespace carry a prefix
# the policy refuses.
refused='def refused($namespace; $pod): [$pods[$namespace][]? as $prefix | $pod | startswith($prefix)] | any;'

# A rendered Pod's name is its workload's name and a suffix, or a bare Pod's own.
jq -r --argjson open "$open" --argjson pods "$pods" "$refused"'
  .[] | select(.kind | IN("Pod", "Deployment", "StatefulSet", "DaemonSet", "ReplicaSet", "ReplicationController", "Job", "CronJob"))
  | (.spec.jobTemplate.spec.template.spec // .spec.template.spec // .spec) as $spec
  | (.metadata.namespace // "") as $namespace
  | [ (if $spec.hostNetwork then "the host network" else empty end),
      (if $spec.hostPID then "the host PID namespace" else empty end),
      (if $spec.hostIPC then "the host IPC namespace" else empty end),
      (if [($spec.containers, $spec.initContainers, $spec.ephemeralContainers)[]? | .securityContext.privileged // false] | any
       then "a privileged container" else empty end),
      (if [$spec.volumes[]? | has("hostPath")] | any then "a host path" else empty end) ] as $privileges
  | select(($privileges | length) > 0 and ($namespace | IN($open[]))
      and (refused($namespace; if .kind == "Pod" then .metadata.name else .metadata.name + "-" end) | not))
  | "\(.kind) \($namespace)/\(.metadata.name) has \($privileges | join(", "))"' "$objects" >"$check_tmp/open"

# A chart from a registry is known by the values its Application gives it. A
# privilege asked for under a key whose map has `enabled` (a subchart's switch)
# is that subchart's, whose Pods are named <release>-<key>-; any other, the
# chart's own, named <fullnameOverride or release>-.
jq -r --argjson open "$open" --argjson pods "$pods" "$refused"'
  .[] | select(.kind == "ArgoChartValues" and (.metadata.namespace | IN($open[])))
  | .metadata as $app | .spec.release as $release | .spec.values as $values
  | $values | paths as $path | select(($path[-1] | type) == "string")
  | getpath($path) as $value
  | if $path[-1] == "hostPath" then (if $value then "a host path" else empty end)
    elif $path[-1] == "hostRootFsMount" then (if ($value | type) == "object" and $value.enabled == true then "the host root filesystem" else empty end)
    elif $value == true then {hostNetwork: "the host network", hostPID: "the host PID namespace", hostIPC: "the host IPC namespace",
      privileged: "a privileged container", varlog: "a host path", dockercontainers: "a host path"}[$path[-1]] // empty
    else empty end
  | . as $privilege
  | $values[$path[0]] as $top
  | (if ($top | type) == "object" and ($top | has("enabled"))
     then ($top.fullnameOverride // "\($release)-\($path[0])") else ($values.fullnameOverride // $release) end) + "-"
  | select(refused($app.namespace; .) | not)
  | "Application \($app.namespace)/\($app.name)\u0027s chart gives \(.)… \($privilege) (\($path | map(tostring) | join(".")))"' \
  "$objects" | sort -u >>"$check_tmp/open"

while IFS= read -r workload; do
  [ -n "$workload" ] || continue
  echo "FAIL: $workload, so the operator session credential must not open a session in it: add its Pods' name prefix to refusedPods in deploy/gitops/base/operator-daytoday-rbac.yaml, with a case in the envtest that runs that policy" >&2
  fail=1
done <"$check_tmp/open"

# A namespace where a RoleBinding lets a ServiceAccount create Pods, or the
# workloads that make them, runs Pods no render shows. Where Pod Security admits
# privileged Pods (a namespace with no enforce label, as no cluster default sets
# one), any of them may hold its node's privileges. A RoleBinding to a
# ClusterRole no render defines is taken to grant it.
jq -r --argjson open "$open" '
  ([.[] | select(.kind == "Namespace") | {key: .metadata.name, value: (.metadata.labels["pod-security.kubernetes.io/enforce"] // "privileged")}]
    | from_entries) as $security
  | [.[] | select(.kind == "Role" or .kind == "ClusterRole")] as $roles
  | .[] | select(.kind == "RoleBinding" and (.metadata.namespace | IN($open[]))
      and ($security[.metadata.namespace] // "privileged") == "privileged")
  | . as $binding
  | ([.subjects[]? | select(.kind == "ServiceAccount") | "\(.namespace // $binding.metadata.namespace)/\(.name)"] | join(", ")) as $accounts
  | select($accounts != "")
  | [$roles[] | select(.kind == $binding.roleRef.kind and .metadata.name == $binding.roleRef.name
      and (.kind == "ClusterRole" or .metadata.namespace == $binding.metadata.namespace))] as $role
  | select(($role | length) == 0 or any($role[0].rules[]?; any(.verbs[]?; IN("create", "*")) and any(.resources[]?;
      IN("pods", "jobs", "cronjobs", "deployments", "replicasets", "statefulsets", "daemonsets", "replicationcontrollers", "*"))))
  | "RoleBinding \(.metadata.namespace)/\(.metadata.name) lets \($accounts) create Pods where Pod Security admits privileged Pods"' \
  "$objects" >"$check_tmp/runtime"
while IFS= read -r binding; do
  [ -n "$binding" ] || continue
  echo "FAIL: $binding, so the operator session credential must not open a session in its namespace: remove it from openNamespaces and forwardNamespaces in deploy/gitops/base/operator-daytoday-rbac.yaml" >&2
  fail=1
done <"$check_tmp/runtime"
