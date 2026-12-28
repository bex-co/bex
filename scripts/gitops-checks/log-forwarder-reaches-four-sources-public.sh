# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

echo "==> log forwarder reaches only its four sources and the public internet (w6/m1002, ADR129 D3)"
if tool_missing PyYAML "the log forwarder and its egress policy"; then
  :
elif ! python3 - \
  "$tmp/bex-operator-default.yaml" \
  deploy/gitops/base/log-forwarder-egress.yaml \
  "$tmp/local-gitops.yaml" <<'PY'
import sys, yaml, ipaddress

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

default, egress, local_gitops = (load_all(p) for p in sys.argv[1:4])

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

pols = find(egress, "CiliumNetworkPolicy", "log-forwarder-egress", "bex-system")
assert len(pols) == 1, "missing CiliumNetworkPolicy bex-system/log-forwarder-egress"
spec = pols[0]["spec"]
assert spec.get("endpointSelector") == {"matchLabels": {"app.bex.co/component": "log-forwarder"}}, "log-forwarder-egress must select the forwarder's pods"
assert spec.get("enableDefaultDeny", {}).get("egress") is True, "log-forwarder-egress must default-deny egress"
assert "ingress" not in spec and "egressDeny" not in spec, "log-forwarder-egress holds allow-only egress rules"
cidrs = []
for r in spec.get("egress") or []:
    assert not ({"toServices", "toGroups", "toNodes", "toFQDNs"} & set(r)), f"log-forwarder-egress rule widens past its destinations: {r}"
    assert set(r.get("toEntities") or []) <= {"kube-apiserver"}, f"log-forwarder-egress may reach only the API server by entity (never world, host, cluster or remote-node): {r}"
    for c in r.get("toCIDRSet") or []:
        cidrs.append(c)
public = [c for c in cidrs if c["cidr"] == "0.0.0.0/0"]
assert len(public) == 1, "log-forwarder-egress must hold one public-internet CIDR rule"
excepted = [ipaddress.ip_network(n) for n in public[0].get("except") or []]
for private in ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "127.0.0.0/8", "100.64.0.0/10"):
    net = ipaddress.ip_network(private)
    assert any(net.subnet_of(e) for e in excepted), f"log-forwarder-egress's public rule must leave out {private}"
v6 = [c for c in cidrs if c["cidr"] == "::/0"]
assert len(v6) == 1, "log-forwarder-egress must hold one public IPv6 CIDR rule"
ex6 = [ipaddress.ip_network(n) for n in v6[0].get("except") or []]
for private in ("fc00::/7", "fe80::/10", "::1/128"):
    assert any(ipaddress.ip_network(private).subnet_of(e) for e in ex6), f"the IPv6 public rule must leave out {private}"
assert not find(local_gitops, "CiliumNetworkPolicy", "log-forwarder-egress", "bex-system"), "local Calico overlay must strip log-forwarder-egress"
PY
then
  echo "FAIL: log forwarder wiring or its egress policy drifted (w6/m1002, ADR129 D3)" >&2
  fail=1
fi
