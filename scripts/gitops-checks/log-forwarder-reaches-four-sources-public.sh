# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# What its egress policy admits is platform-network-policies-are-as-reviewed.sh's.
echo "==> the log forwarder runs as its egress policy, its logins and the egress meter expect (w6/m1002, ADR129 D3)"
if tool_missing PyYAML "the log forwarder's Deployment"; then
  :
elif ! python3 - \
  "$tmp/bex-operator-default.yaml" \
  "$tmp/local-gitops.yaml" <<'PY'
import sys, yaml

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

default, local_gitops = (load_all(p) for p in sys.argv[1:3])

def find(docs, kind, name, ns):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and d.get("metadata", {}).get("namespace") == ns]

deps = find(default, "Deployment", "bex-log-forwarder", "bex-system")
assert len(deps) == 1, "config/default must include ../logforwarder (Deployment bex-system/bex-log-forwarder)"
pod = deps[0]["spec"]["template"]
assert pod["metadata"]["labels"].get("app.bex.co/component") == "log-forwarder", "forwarder pods must carry app.bex.co/component=log-forwarder, the egress policy's selector"
assert deps[0]["spec"].get("replicas") == 1, "two forwarders would each send every line"
assert pod["spec"]["containers"][0].get("command") == ["/log-forwarder"], "forwarder command must be [/log-forwarder]"
assert pod["spec"]["serviceAccountName"] == "bex-log-forwarder", "the RBAC and the OpenBao role bind bex-log-forwarder"
# Render: "Log streaming traffic does not count against your workspace's outbound
# bandwidth usage". The egress meter runs on tenant and sandbox pool nodes only
# (config/egress-meter), so a pod pinned to the platform pool is never metered.
assert pod["spec"].get("nodeSelector") == {"bex.co/pool": "platform"}, "the forwarder must stay on the platform pool, where the egress meter does not run"

assert not find(local_gitops, "CiliumNetworkPolicy", "log-forwarder-egress", "bex-system"), "local Calico overlay must strip log-forwarder-egress"
PY
then
  echo "FAIL: log forwarder wiring drifted (w6/m1002, ADR129 D3)" >&2
  fail=1
fi
