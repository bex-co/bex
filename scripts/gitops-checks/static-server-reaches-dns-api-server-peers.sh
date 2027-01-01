# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The static server's egress policy selects its pods by label, and the local
# overlay has no Cilium. platform-network-policies-are-as-reviewed.sh holds what
# the policy allows.
echo "==> the static server's pods carry the label its egress policy selects (ADR103)"
if tool_missing PyYAML "the static server's egress policy"; then
  :
elif ! python3 - \
  "$tmp/bex-operator-prod.yaml" \
  "$tmp/bex-operator-default.yaml" \
  "$tmp/local-gitops.yaml" <<'PY'
import sys, yaml

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

prod, default, local_gitops = (load_all(p) for p in sys.argv[1:4])
NAME, NS = "static-server-egress", "bex-system"

def find(docs, kind, name, ns):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and d.get("metadata", {}).get("namespace") == ns]

for render, where in ((prod, "config/prod"), (default, "config/default")):
    deps = find(render, "Deployment", "bex-static-server", NS)
    assert len(deps) == 1, f"{where} must render Deployment {NS}/bex-static-server"
    labels = deps[0]["spec"]["template"]["metadata"].get("labels") or {}
    assert labels.get("app.bex.co/component") == "static-server", f"{where} static-server pods must carry app.bex.co/component=static-server, {NAME}'s selector"
assert not find(local_gitops, "CiliumNetworkPolicy", NAME, NS), f"local Calico overlay must strip {NAME}"
PY
then
  echo "FAIL: the static server's pods or its local overlay drifted from its egress policy (ADR103)" >&2
  fail=1
fi
