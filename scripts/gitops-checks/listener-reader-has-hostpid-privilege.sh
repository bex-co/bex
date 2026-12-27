# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The listener reader (w6/m530) reads every node process's /proc entry, so its
# privilege set is pinned whole: the node's PID namespace and nothing more. No
# host network or IPC, no host path or any volume, no capability added, no
# privilege, no root, no service-account token (pod or ServiceAccount), the
# hardened baseline above, and egress-meter's node set (the nodes that run
# tenant App pods). It is checked on its own render as well as the prod one,
# so it holds before config/default includes it.
echo "==> listener-reader has hostPID as its only privilege"
reader_ds="lego/operator/config/listener-reader/daemonset.yaml"
reader_privileges="$(yq -N -o=json -I=0 '.spec.template.spec | [.hostPID, (.hostNetwork // false), (.hostIPC // false), ((.volumes // []) | length), .automountServiceAccountToken, .securityContext.runAsNonRoot, .securityContext.runAsUser, ([(.containers + (.initContainers // []))[] | [(.securityContext.privileged // false), ((.securityContext.capabilities.add // []) | length), ((.volumeMounts // []) | length), (.securityContext.runAsUser // 65532)]] | unique)]' "$reader_ds")"
if [ "$reader_privileges" != '[true,false,false,0,false,true,65532,[[false,0,0,65532]]]' ]; then
  echo "FAIL: $reader_ds must run with hostPID and no other privilege (want [hostPID true, no hostNetwork/hostIPC, no volume, no token, non-root 65532, no privileged container, no capability, no mount]); got $reader_privileges" >&2
  fail=1
fi
if [ "$(yq -N '.automountServiceAccountToken' lego/operator/config/listener-reader/serviceaccount.yaml)" != "false" ]; then
  echo "FAIL: the listener-reader ServiceAccount must not mount a token" >&2
  fail=1
fi
# Roles and bindings only: the operator session policy beside them names the
# reader's Pods to refuse them a session.
reader_rbac="$(yq ea 'select(.kind == "Role" or .kind == "ClusterRole" or .kind == "RoleBinding" or .kind == "ClusterRoleBinding")' \
  lego/operator/config/rbac/*.yaml deploy/gitops/base/*rbac*.yaml)"
if grep -qs "listener-reader" <<<"$reader_rbac"; then
  echo "FAIL: the listener reader calls no API; no Role or binding may name it" >&2
  fail=1
fi
reader_tolerations="$(yq -N -o=json -I=0 '.spec.template.spec.tolerations' "$reader_ds")"
meter_tolerations="$(yq -N -o=json -I=0 '.spec.template.spec.tolerations' lego/operator/config/egress-meter/daemonset.yaml)"
if [ "$reader_tolerations" != "$meter_tolerations" ]; then
  echo "FAIL: the listener reader must run on egress-meter's nodes (every node that runs tenant App pods): tolerations $reader_tolerations, egress-meter $meter_tolerations" >&2
  fail=1
fi
if [ "$(yq -N -o=json -I=0 '[.spec.template.spec.nodeSelector, .spec.template.spec.affinity]' "$reader_ds")" != '[null,null]' ]; then
  echo "FAIL: the listener reader must not narrow its nodes below egress-meter's with a nodeSelector or affinity" >&2
  fail=1
fi
unhardened_reader="$(kubectl kustomize lego/operator/config/listener-reader | yq ea "$platform_hardening_guard" - | sed '/^$/d' | tr '\n' ' ')"
if [ -n "$unhardened_reader" ]; then
  echo "FAIL: the listener reader is below the securityContext hardening baseline (w7/m58): $unhardened_reader" >&2
  fail=1
fi
