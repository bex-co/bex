# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The apiserver-handoff agent (w9/m1192) moves a leaving control-plane node's
# kube-apiserver static pod manifest aside when drain-guard asks. kubeadm owns
# that directory as root, so the agent runs as root, the one way it falls below
# the baseline above. Its privilege set is pinned whole: the static pod
# directory as its only volume, on control-plane nodes only, no host network,
# PID or IPC, no privileged container, no capability (ALL dropped), no
# escalation and a read-only root filesystem, under RuntimeDefault seccomp.
echo "==> apiserver-handoff has the static pod directory as its only privilege"
handoff_ds="lego/operator/config/apiserver-handoff/daemonset.yaml"
handoff_privileges="$(yq -N -o=json -I=0 '.spec.template.spec | [(.hostNetwork // false), (.hostPID // false), (.hostIPC // false), .volumes, .nodeSelector, .securityContext.seccompProfile.type, ([(.containers + (.initContainers // []))[] | [(.securityContext.privileged // false), .securityContext.allowPrivilegeEscalation, .securityContext.readOnlyRootFilesystem, ((.securityContext.capabilities.add // []) | length), .securityContext.capabilities.drop, .securityContext.runAsUser, [.volumeMounts[]? | [.mountPath, (.readOnly // false)]]]])]' "$handoff_ds")"
if [ "$handoff_privileges" != '[false,false,false,[{"name":"static-pods","hostPath":{"path":"/etc/kubernetes/manifests","type":"Directory"}}],{"node-role.kubernetes.io/control-plane":""},"RuntimeDefault",[[false,false,true,0,["ALL"],0,[["/etc/kubernetes/manifests",false]]]]]' ]; then
  echo "FAIL: $handoff_ds must keep the static pod directory as its only privilege (want the hostPath /etc/kubernetes/manifests alone, control-plane nodes, no host namespaces, root with ALL capabilities dropped, no escalation, read-only root filesystem, RuntimeDefault); got $handoff_privileges" >&2
  fail=1
fi
if [ "$(yq -N '[.rules[] | select(.resources | contains(["nodes"]) | not)] | length' <(yq -N 'select(.kind == "ClusterRole")' lego/operator/config/apiserver-handoff/rbac.yaml))" != 0 ] ||
  [ "$(yq -N 'select(.kind == "ClusterRole") | .rules | map(.verbs) | flatten | unique | join(",")' lego/operator/config/apiserver-handoff/rbac.yaml)" != get ]; then
  echo "FAIL: the apiserver-handoff agent may only get Nodes; it writes nothing to the API" >&2
  fail=1
fi
# Production runs both halves. drain-guard without the agent holds every
# control-plane Machine for --handoff-max-hold and changes nothing; the agent
# without the flag is never asked. Either way the next roll cuts the worker
# kubelets off again.
handoff_selector="$(yq -N 'select(.kind == "Deployment" and .metadata.name == "bex-drain-guard") | .spec.template.spec.containers[].args[] | select(test("^--control-plane-selector="))' <<<"$prod_operator_render")"
handoff_agents="$(yq -N 'select(.kind == "DaemonSet" and .metadata.name == "bex-apiserver-handoff") | .metadata.namespace' <<<"$prod_operator_render")"
if [ "$handoff_selector" != "--control-plane-selector=cluster.x-k8s.io/control-plane" ] || [ "$handoff_agents" != kube-system ]; then
  echo "FAIL: config/prod must run both halves of the control-plane hand-off: drain-guard's --control-plane-selector=cluster.x-k8s.io/control-plane (got '$handoff_selector') and DaemonSet kube-system/bex-apiserver-handoff (got namespace '$handoff_agents')" >&2
  fail=1
fi
