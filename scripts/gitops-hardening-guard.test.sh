#!/usr/bin/env bash
set -euo pipefail

# w7/m58/t005 — self-test for the platform-pod hardening guard. Runs the SAME
# single-sourced yq expression the CI guard uses (scripts/gitops-validate.sh reads
# lib/platform-pod-hardening-guard.yq) against inline fixtures, proving it:
#   (a) flags a workload with NO securityContext at all (the static-server bug),
#   (b) flags a workload missing exactly ONE baseline field, or with one container
#       field that undoes the baseline (each in turn, init containers included),
#   (c) does NOT flag the exemptions,
#   (d) passes a fully-hardened workload, a StatefulSet as much as a Deployment.
# So a regression that weakens the guard — or a future unhardened platform pod —
# turns this red, not just the one-time manual revert in t003. Run directly or via
# CI alongside gitops-validate.sh.

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
guard="$(cat "$here/lib/platform-pod-hardening-guard.yq")"
command -v yq >/dev/null || { echo "missing required command: yq" >&2; exit 1; }

# flagged prints the names the guard reports non-compliant for the manifest on stdin.
flagged() { yq ea "$guard" - | sed '/^$/d' | sort -u | tr '\n' ' ' | sed 's/ $//'; }

# hardened emits a fully-compliant Deployment named $1.
hardened() {
  cat <<YAML
kind: Deployment
metadata: { name: $1 }
spec:
  template:
    spec:
      securityContext: { runAsNonRoot: true, seccompProfile: { type: RuntimeDefault } }
      containers:
        - name: c
          securityContext:
            allowPrivilegeEscalation: false
            readOnlyRootFilesystem: true
            capabilities: { drop: [ALL] }
YAML
}

fail=0
expect() { # $1 = case, $2 = expected flagged, $3 = actual flagged
  if [ "$2" != "$3" ]; then
    echo "FAIL [$1]: guard flagged '$3', expected '$2'" >&2
    fail=1
  else
    echo "ok   [$1]: flagged '$3'"
  fi
}

# (d) fully hardened -> not flagged.
expect "hardened passes" "" "$(hardened good | flagged)"

# (a) no securityContext at all -> flagged.
expect "no securityContext" "bad" "$(cat <<'YAML' | flagged
kind: Deployment
metadata: { name: bad }
spec: { template: { spec: { containers: [ { name: c } ] } } }
YAML
)"

# (b) each single missing/wrong baseline field in turn -> flagged.
expect "missing pod runAsNonRoot" "bad" "$(hardened bad | yq ea 'del(.spec.template.spec.securityContext.runAsNonRoot)' - | flagged)"
expect "wrong seccompProfile"     "bad" "$(hardened bad | yq ea '.spec.template.spec.securityContext.seccompProfile.type = "Unconfined"' - | flagged)"
expect "allowPrivEsc true"        "bad" "$(hardened bad | yq ea '.spec.template.spec.containers[0].securityContext.allowPrivilegeEscalation = true' - | flagged)"
expect "readOnlyRootFilesystem missing" "bad" "$(hardened bad | yq ea 'del(.spec.template.spec.containers[0].securityContext.readOnlyRootFilesystem)' - | flagged)"
expect "drop ALL missing"         "bad" "$(hardened bad | yq ea '.spec.template.spec.containers[0].securityContext.capabilities.drop = ["NET_RAW"]' - | flagged)"

# (b) one container field that undoes the baseline -> flagged, in a container and
# in an init container that is otherwise hardened (and passes without it).
with_init="$(hardened bad | yq ea '.spec.template.spec.initContainers = .spec.template.spec.containers' -)"
expect "hardened init container passes" "" "$(flagged <<<"$with_init")"
for containers in containers initContainers; do
  context=".spec.template.spec.${containers}[0].securityContext"
  expect "$containers: adds a capability" "bad" "$(yq ea "$context.capabilities.add = [\"SYS_ADMIN\"]" - <<<"$with_init" | flagged)"
  expect "$containers: runAsNonRoot false" "bad" "$(yq ea "$context.runAsNonRoot = false" - <<<"$with_init" | flagged)"
  expect "$containers: seccomp Unconfined" "bad" "$(yq ea "$context.seccompProfile.type = \"Unconfined\"" - <<<"$with_init" | flagged)"
  expect "$containers: no securityContext" "bad" "$(yq ea "del($context)" - <<<"$with_init" | flagged)"
done
expect "container repeats the pod's fields" "" \
  "$(yq ea '.spec.template.spec.containers[0].securityContext += {"runAsNonRoot": true, "seccompProfile": {"type": "RuntimeDefault"}}' - <<<"$with_init" | flagged)"

# A StatefulSet is held to the same rule.
expect "hardened StatefulSet passes" "" "$(hardened good | yq ea '.kind = "StatefulSet"' - | flagged)"
expect "StatefulSet, no securityContext" "bad" "$(cat <<'YAML' | flagged
kind: StatefulSet
metadata: { name: bad }
spec: { template: { spec: { containers: [ { name: c } ] } } }
YAML
)"

# (c) egress-meter is exempt even when totally unhardened; a hardened sibling in
# the same stream is still checked (the exemption is scoped to one name).
expect "egress-meter exempt, sibling checked" "" "$( { cat <<'YAML'
kind: DaemonSet
metadata: { name: bex-egress-meter }
spec: { template: { spec: { hostNetwork: true, containers: [ { name: c } ] } } }
YAML
hardened good; } | flagged)"

# (d) w9/m1192: apiserver-handoff is exempt too (gitops-validate.sh pins its
# whole privilege set instead); a name merely like it is not.
expect "apiserver-handoff exempt" "" "$( { cat <<'YAML'
kind: DaemonSet
metadata: { name: bex-apiserver-handoff }
spec: { template: { spec: { containers: [ { name: c, securityContext: { runAsUser: 0 } } ] } } }
YAML
} | flagged)"
expect "a look-alike name is not exempt" "bex-apiserver-handoff-2" "$( { cat <<'YAML'
kind: DaemonSet
metadata: { name: bex-apiserver-handoff-2 }
spec: { template: { spec: { containers: [ { name: c } ] } } }
YAML
} | flagged)"

# (e) w41/m9: Managed OIDC's node driver is exempt too (its privileged mount
# into the kubelet's pod directory; internal/oidccsi/manifests_test.go pins
# the whole set).
expect "oidc-csi exempt" "" "$( { cat <<'YAML'
kind: DaemonSet
metadata: { name: bex-oidc-csi }
spec: { template: { spec: { containers: [ { name: c, securityContext: { privileged: true, runAsUser: 0 } } ] } } }
YAML
} | flagged)"

# (f) w6/m888: the shared filesystems' NFS server is exempt in its own namespace,
# where Pod Security admits privileged pods, and nowhere else.
sfs_store() {
  cat <<YAML
kind: StatefulSet
metadata: { name: sfs-store, namespace: $1 }
spec: { template: { spec: { containers: [ { name: c, securityContext: { privileged: true } } ] } } }
YAML
}
expect "sfs-store exempt" "" "$(sfs_store bex-sfs | flagged)"
expect "sfs-store in another namespace is not" "sfs-store" "$(sfs_store bex-system | flagged)"

if [ "$fail" -ne 0 ]; then
  echo "platform-pod hardening guard self-test FAILED" >&2
  exit 1
fi
echo "PASS: platform-pod hardening guard self-test"
