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
# (refusedPods). Every such workload in the two production renders sits in a
# namespace that is not listed or carries a listed prefix; the policy itself
# runs against a real API server in
# lego/operator/internal/controller/operator_credentials_envtest_test.go.
echo "==> no production workload with node privileges is open to an operator session"
apps="$(gitops_render prod-apps)"
operator="$(gitops_render bex-operator-prod)"
policy='select(.kind == "ValidatingAdmissionPolicy" and .metadata.name == "bex-operator-exec-namespaces")'

# literal NAME: the policy's variable NAME, a CEL literal of quoted strings, as
# JSON. Anything else (a reference, a call) fails to parse and fails the check.
literal() {
  local expression
  expression="$(yq ea -r "[$policy | .spec.variables[] | select(.name == \"$1\") | .expression] | .[0] // \"\"" "$apps")"
  [ -n "$expression" ] || { echo "FAIL: production renders no bex-operator-exec-namespaces policy with a $1 variable" >&2; return 1; }
  tr "'" '"' <<<"$expression" | jq -ce . 2>/dev/null \
    || { echo "FAIL: the policy's $1 is not a literal of quoted strings: $expression" >&2; return 1; }
}
namespaces="$(literal openNamespaces)" || { fail=1; exit; }
forwards="$(literal forwardNamespaces)" || { fail=1; exit; }
pods="$(literal refusedPods)" || { fail=1; exit; }

# A Pod's name is its workload's name and a suffix, or a bare Pod's own name. A
# workload that names no namespace could land in an open one.
open="$(yq ea -o=json -I=0 'select(.kind == "Pod" or .kind == "Deployment" or .kind == "StatefulSet" or
    .kind == "DaemonSet" or .kind == "ReplicaSet" or .kind == "ReplicationController" or .kind == "Job" or .kind == "CronJob")' \
  "$apps" "$operator" | jq -r --argjson namespaces "$namespaces" --argjson forwards "$forwards" --argjson pods "$pods" '
    (.spec.jobTemplate.spec.template.spec // .spec.template.spec // .spec) as $spec
    | (.metadata.namespace // "") as $namespace
    | (if .kind == "Pod" then .metadata.name else .metadata.name + "-" end) as $pod
    | [ (if $spec.hostNetwork then "the host network" else empty end),
        (if $spec.hostPID then "the host PID namespace" else empty end),
        (if $spec.hostIPC then "the host IPC namespace" else empty end),
        (if [($spec.containers, $spec.initContainers, $spec.ephemeralContainers)[]? | .securityContext.privileged // false] | any
         then "a privileged container" else empty end),
        (if [$spec.volumes[]? | has("hostPath")] | any then "a host path" else empty end) ] as $privileges
    | select(($privileges | length) > 0 and ($namespaces + $forwards + [""] | index($namespace))
        and ([$pods[$namespace][]? as $prefix | $pod | startswith($prefix)] | any | not))
    | "\(.kind) \($namespace)/\(.metadata.name) has \($privileges | join(", "))"')"
while IFS= read -r workload; do
  [ -n "$workload" ] || continue
  echo "FAIL: $workload, so the operator session credential must not open a session in it: add its Pods' name prefix to refusedPods in deploy/gitops/base/operator-daytoday-rbac.yaml, with a case in the envtest that runs that policy" >&2
  fail=1
done <<<"$open"
