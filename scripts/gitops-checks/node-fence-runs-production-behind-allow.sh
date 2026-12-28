# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> node fence runs in production only, behind its allow-only egress policy (w10/m779, ADR127 F8)"
if tool_missing PyYAML "the node fence and its egress policy"; then
  :
elif ! python3 - \
  "$tmp/bex-operator-prod.yaml" \
  "$tmp/bex-operator-default.yaml" \
  deploy/gitops/base/node-fence-egress.yaml \
  "$tmp/local-gitops.yaml" \
  .github/workflows/deploy.yml <<'PY'
import sys, yaml
from urllib.parse import urlparse

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

prod, default, egress, local_gitops = (load_all(p) for p in sys.argv[1:5])
deploy_yml = open(sys.argv[5]).read()

def find(docs, kind, name, ns):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and d.get("metadata", {}).get("namespace") == ns]

assert not find(default, "Deployment", "bex-node-fence", "bex-capi"), "bex-node-fence must stay prod-only (absent from config/default)"
deps = find(prod, "Deployment", "bex-node-fence", "bex-capi")
assert len(deps) == 1, "config/prod must include ../node-fence (Deployment bex-capi/bex-node-fence)"
pod = deps[0]["spec"]["template"]
assert pod["metadata"]["labels"].get("app.bex.co/component") == "node-fence", "fence pods must carry app.bex.co/component=node-fence, the egress policy's selector"
c = pod["spec"]["containers"][0]
assert c.get("command") == ["/node-fence"], "fence container command must be [/node-fence]"
env = {e["name"]: e.get("value") for e in c.get("env") or []}
assert env.get("BEX_NODE_FENCE_PROVIDER") == "hcloud", "production fence must use the hcloud provider"
assert env.get("BEX_NODE_FENCE_EDGE_POOL") == "bex-platform", "production fence must label the bex-platform servers bex.co/edge=true, the edge load balancer's targets (w37/m1150)"
endpoint = env.get("BEX_NODE_FENCE_HCLOUD_ENDPOINT") or "https://api.hetzner.cloud/v1"
hetzner = urlparse(endpoint).hostname
assert "kubectl -n bex-capi rollout status deploy/bex-node-fence" in deploy_yml, "deploy.yml must wait for the node fence's rollout"

pols = find(egress, "CiliumNetworkPolicy", "node-fence-egress", "bex-capi")
assert len(pols) == 1, "missing CiliumNetworkPolicy bex-capi/node-fence-egress"
spec = pols[0]["spec"]
assert spec.get("endpointSelector") == {"matchLabels": {"app.bex.co/component": "node-fence"}}, "node-fence-egress must select the fence's pods"
assert spec.get("enableDefaultDeny", {}).get("egress") is True, "node-fence-egress must default-deny egress"
assert "egressDeny" not in spec and "ingress" not in spec and "ingressDeny" not in spec, "node-fence-egress holds allow-only egress rules"
rules = spec.get("egress") or []
assert len(rules) == 3, f"node-fence-egress must hold exactly DNS, Hetzner and the API server, got {len(rules)} rules"
for r in rules:
    assert not ({"toCIDR", "toCIDRSet", "toServices", "toGroups", "toNodes"} & set(r)), f"node-fence-egress rule widens past its three destinations: {r}"

def ports(r):
    return sorted((p["port"], p["protocol"]) for tp in r.get("toPorts") or [] for p in tp.get("ports") or [])

dns = [r for r in rules if "toEndpoints" in r]
assert len(dns) == 1 and dns[0]["toEndpoints"] == [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}], "node-fence-egress DNS must go to kube-dns only"
assert ports(dns[0]) == [("53", "ANY")], "node-fence-egress DNS must be port 53"
names = [n.get("matchName") for tp in dns[0]["toPorts"] for n in (tp.get("rules") or {}).get("dns") or []]
assert names and all(isinstance(n, str) and (n == hetzner or (n.startswith(hetzner + ".") and n.endswith(".cluster.local"))) for n in names), f"node-fence-egress may resolve only {hetzner} and its search expansions, got {names}"
assert hetzner in names, f"node-fence-egress must let the fence resolve {hetzner}"

fqdn = [r for r in rules if "toFQDNs" in r]
assert len(fqdn) == 1 and fqdn[0]["toFQDNs"] == [{"matchName": hetzner}], f"node-fence-egress must reach exactly {hetzner}, the fence's endpoint"
assert ports(fqdn[0]) == [("443", "TCP")], "node-fence-egress must reach Hetzner on TCP 443 only"

api = [r for r in rules if "toEntities" in r]
assert len(api) == 1 and api[0]["toEntities"] == ["kube-apiserver"], "node-fence-egress's only entity is kube-apiserver"
assert ports(api[0]) == [("443", "TCP"), ("6443", "TCP")], "node-fence-egress must reach the API server on 443 and its 6443 backend"

assert not find(local_gitops, "CiliumNetworkPolicy", "node-fence-egress", "bex-capi"), "local Calico overlay must strip node-fence-egress"
PY
then
  echo "FAIL: node fence wiring or its egress policy drifted (w10/m779, ADR127 F8)" >&2
  fail=1
fi
