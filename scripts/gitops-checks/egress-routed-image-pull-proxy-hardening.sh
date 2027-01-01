# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# What its two Cilium policies admit is platform-network-policies-are-as-reviewed.sh's.
echo "==> egress-routed image-pull proxy hardening and service ports (w4/m717)"
if tool_missing PyYAML "the image-pull proxy"; then
  :
elif ! python3 - \
  "$tmp/bex-operator-prod.yaml" \
  "$tmp/bex-operator-default.yaml" \
  deploy/gitops/base/network-policies.yaml \
  "$tmp/local-gitops.yaml" <<'PY'
import sys, yaml

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

prod = load_all(sys.argv[1])
default = load_all(sys.argv[2])
netpols = load_all(sys.argv[3])
local_gitops = load_all(sys.argv[4])

def find(docs, kind, name, ns=None):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and (ns is None or d.get("metadata", {}).get("namespace") == ns)]

# Prod-only: absent from default/local operator render.
assert not find(default, "Deployment", "bex-image-pull-proxy", "bex-system"), "bex-image-pull-proxy must stay prod-only (absent from config/default)"

deps = find(prod, "Deployment", "bex-image-pull-proxy", "bex-system")
assert len(deps) == 1, "missing Deployment bex-system/bex-image-pull-proxy in config/prod"
dep = deps[0]
assert (dep["spec"].get("replicas") or 0) >= 2, "bex-image-pull-proxy must run >=2 replicas"
tmpl = dep["spec"]["template"]
labels = tmpl["metadata"]["labels"]
assert labels.get("app.bex.co/component") == "image-pull-proxy", "pod must carry app.bex.co/component=image-pull-proxy for CiliumEgressGatewayPolicy"
assert "app.bex.co/workspace" not in labels, "platform image-pull-proxy must not carry app.bex.co/workspace"
pspec = tmpl["spec"]
assert pspec.get("automountServiceAccountToken") is False, "automountServiceAccountToken must be false"
assert pspec.get("nodeSelector", {}).get("bex.co/pool") == "platform", "must schedule on bex.co/pool=platform"
assert pspec.get("securityContext", {}).get("runAsNonRoot") is True, "pod securityContext.runAsNonRoot must be true"
assert pspec.get("securityContext", {}).get("seccompProfile", {}).get("type") == "RuntimeDefault", "pod seccompProfile must be RuntimeDefault"
c = pspec["containers"][0]
assert c.get("command") == ["/image-pull-proxy"], "container command must be [/image-pull-proxy]"
sc = c.get("securityContext", {})
assert sc.get("allowPrivilegeEscalation") is False, "allowPrivilegeEscalation must be false"
assert sc.get("readOnlyRootFilesystem") is True, "readOnlyRootFilesystem must be true"
assert sc.get("capabilities", {}).get("drop") == ["ALL"], "must drop ALL capabilities"

pdbs = find(prod, "PodDisruptionBudget", "bex-image-pull-proxy", "bex-system")
assert len(pdbs) == 1 and pdbs[0]["spec"].get("minAvailable") == 1, "missing PDB minAvailable: 1 for bex-image-pull-proxy"

svcs = find(prod, "Service", "bex-image-pull-proxy", "bex-system")
assert len(svcs) == 1, "missing Service bex-system/bex-image-pull-proxy"
svc = svcs[0]
assert svc["spec"].get("type") == "NodePort", "bex-image-pull-proxy Service must be NodePort"
ports = svc["spec"].get("ports") or []
assert len(ports) == 1 and ports[0].get("port") == 3128 and ports[0].get("nodePort") == 30501, f"unexpected Service ports: {ports}"

# Excluded from bex-system's broad deny-tenant-ingress allow.
deny = find(netpols, "NetworkPolicy", "deny-tenant-ingress", "bex-system")
assert len(deny) == 1, "missing bex-system deny-tenant-ingress"
exprs = deny[0]["spec"]["podSelector"].get("matchExpressions") or []
excluded = {v for e in exprs if e.get("key") == "app.bex.co/component" and e.get("operator") == "NotIn" for v in (e.get("values") or [])}
assert "image-pull-proxy" in excluded, "deny-tenant-ingress must exclude image-pull-proxy"

# Local Calico overlay strips both CiliumNetworkPolicies.
assert not find(local_gitops, "CiliumNetworkPolicy", "image-pull-proxy-ingress", "bex-system"), "local overlay must strip image-pull-proxy-ingress"
assert not find(local_gitops, "CiliumNetworkPolicy", "image-pull-proxy-egress", "bex-system"), "local overlay must strip image-pull-proxy-egress"

# Production wires BEX_IMAGE_REGISTRY_PROXY_URL on both controller-manager and
# bex-api; default/local leaves both unset so local clusters dial directly.
want_proxy_url = "http://bex-image-pull-proxy.bex-system.svc.cluster.local:3128"
def env_val(docs, dep_name, env_name):
    ds = find(docs, "Deployment", dep_name, "bex-system")
    assert len(ds) == 1, f"missing Deployment bex-system/{dep_name}"
    for e in ds[0]["spec"]["template"]["spec"]["containers"][0].get("env") or []:
        if e.get("name") == env_name:
            return e.get("value")
    return None

for dep_name in ("bex-controller-manager", "bex-api"):
    assert env_val(prod, dep_name, "BEX_IMAGE_REGISTRY_PROXY_URL") == want_proxy_url, f"prod {dep_name} must set BEX_IMAGE_REGISTRY_PROXY_URL={want_proxy_url}"
    assert env_val(default, dep_name, "BEX_IMAGE_REGISTRY_PROXY_URL") is None, f"default {dep_name} must leave BEX_IMAGE_REGISTRY_PROXY_URL unset"
PY
then
  echo "FAIL: image-pull-proxy manifests drifted (ADR125 D12, w4/m717)" >&2
  fail=1
fi
