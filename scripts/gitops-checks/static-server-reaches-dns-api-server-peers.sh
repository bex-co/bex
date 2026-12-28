# shellcheck shell=bash
# Sourced by scripts/gitops-validate.sh, in its shell: its helpers, $tmp and the
# variables earlier checks set are in scope, and a failure sets fail=1.

# The static server watches Apps through the API server, which Cilium also
# labels host/remote-node on the control-plane nodes, so its policy is
# allow-only: an egressDeny there, or an ingress rule that default-denies
# Traefik, would stop every static site. Its only pod destinations are
# kube-dns and the other static-server replicas' serving port, where it
# forwards a path to the replica that caches it (w37/m1135). The checker is
# run against the shapes it must refuse as well, so a weakened check fails
# here too.
echo "==> static server reaches only DNS, the API server, its peers' :8080 and the public internet (ADR103)"
if tool_missing PyYAML "the static server's egress policy"; then
  :
elif ! python3 - \
  "$tmp/prod-apps.yaml" \
  "$tmp/bex-operator-prod.yaml" \
  "$tmp/bex-operator-default.yaml" \
  "$tmp/local-gitops.yaml" <<'PY'
import copy, ipaddress, sys, yaml

def load_all(path):
    with open(path) as f:
        return [d for d in yaml.safe_load_all(f) if d]

prod_gitops, prod, default, local_gitops = (load_all(p) for p in sys.argv[1:5])
NAME, NS = "static-server-egress", "bex-system"
SELECTOR = {"matchLabels": {"app.bex.co/component": "static-server"}}
KUBE_DNS = [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": "kube-system", "k8s:k8s-app": "kube-dns"}}]
PEERS = [{"matchLabels": {"k8s:io.kubernetes.pod.namespace": NS, "app.bex.co/component": "static-server"}}]
PRIVATE = {
    "0.0.0.0/0": ("10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "169.254.0.0/16", "127.0.0.0/8", "100.64.0.0/10", "0.0.0.0/8"),
    "::/0": ("fc00::/7", "fe80::/10", "::1/128"),
}

def find(docs, kind, name, ns):
    return [d for d in docs if d.get("kind") == kind and d.get("metadata", {}).get("name") == name and d.get("metadata", {}).get("namespace") == ns]

def ports(r):
    return sorted((p.get("port"), p.get("endPort"), p.get("protocol")) for tp in r.get("toPorts") or [] for p in tp.get("ports") or [])

def problems(docs):
    pols = find(docs, "CiliumNetworkPolicy", NAME, NS)
    if len(pols) != 1:
        return [f"want one CiliumNetworkPolicy {NS}/{NAME}, got {len(pols)}"]
    spec = pols[0].get("spec") or {}
    errs = []
    def want(ok, msg):
        if not ok:
            errs.append(msg)
    want(spec.get("endpointSelector") == SELECTOR, "must select the static-server pods")
    want((spec.get("enableDefaultDeny") or {}).get("egress") is True, "must default-deny egress")
    want(not ({"egressDeny", "ingress", "ingressDeny"} & set(spec)), "holds allow-only egress rules: no egressDeny (it would override the API-server allow) and no ingress rule (it would default-deny Traefik)")
    rules = spec.get("egress") or []
    for r in rules:
        want(set(r) <= {"toEndpoints", "toEntities", "toCIDRSet", "toPorts"}, f"rule reaches past DNS, the API server and the public internet: {r}")
        want(set(r.get("toEntities") or []) <= {"kube-apiserver"}, f"its only entity is kube-apiserver, never world, host, remote-node or cluster: {r}")
        want(r.get("toEndpoints") in (None, KUBE_DNS, PEERS), f"its only endpoints are kube-dns and the static-server replicas: {r}")
    dns = [r for r in rules if r.get("toEndpoints") == KUBE_DNS]
    want(len(dns) == 1 and ports(dns[0]) == [("53", None, "ANY")], "must resolve through kube-dns on port 53")
    peers = [r for r in rules if r.get("toEndpoints") == PEERS]
    want(len(peers) == 1 and ports(peers[0]) == [("8080", None, "TCP")], "must reach the other replicas on their serving port 8080 alone")
    api = [r for r in rules if "toEntities" in r]
    want(len(api) == 1 and ports(api[0]) == [("443", None, "TCP"), ("6443", None, "TCP")], "must reach the API server on 443 and its 6443 backend")
    public = [r for r in rules if "toCIDRSet" in r]
    want(len(public) == 1 and ports(public[0]) == [("1", 65535, "TCP")], "must reach the public internet on every TCP port, in one rule")
    sets = [(c.get("cidr"), c.get("except") or []) for r in public for c in r["toCIDRSet"]]
    want(sorted(c for c, _ in sets) == sorted(PRIVATE), f"its CIDRs are exactly {sorted(PRIVATE)}, got {sets}")
    for cidr, excepts in sets:
        excepted = [ipaddress.ip_network(e) for e in excepts]
        for p in map(ipaddress.ip_network, PRIVATE.get(cidr, ())):
            want(any(p.version == e.version and p.subnet_of(e) for e in excepted), f"its {cidr} rule must leave out {p}")
    return errs

errs = problems(prod_gitops)
assert not errs, f"{NAME}: " + "; ".join(errs)
for render, where in ((prod, "config/prod"), (default, "config/default")):
    deps = find(render, "Deployment", "bex-static-server", NS)
    assert len(deps) == 1, f"{where} must render Deployment {NS}/bex-static-server"
    labels = deps[0]["spec"]["template"]["metadata"].get("labels") or {}
    assert labels.get("app.bex.co/component") == "static-server", f"{where} static-server pods must carry app.bex.co/component=static-server, {NAME}'s selector"
assert not find(local_gitops, "CiliumNetworkPolicy", NAME, NS), f"local Calico overlay must strip {NAME}"

def mutated(change):
    docs = copy.deepcopy(prod_gitops)
    change(find(docs, "CiliumNetworkPolicy", NAME, NS)[0]["spec"])
    return docs

def drop_except(cidr, private):
    def change(spec):
        for r in spec["egress"]:
            for c in r.get("toCIDRSet") or []:
                if c.get("cidr") == cidr:
                    c["except"] = [e for e in c.get("except") or [] if not ipaddress.ip_network(private).subnet_of(ipaddress.ip_network(e))]
    return change

bad = {
    "no policy": [d for d in prod_gitops if not find([d], "CiliumNetworkPolicy", NAME, NS)],
    "an egressDeny": mutated(lambda s: s.setdefault("egressDeny", []).append({"toEntities": ["remote-node"]})),
    "an ingress rule": mutated(lambda s: s.setdefault("ingress", []).append({"fromEntities": ["world"]})),
    "no default deny": mutated(lambda s: s.update(enableDefaultDeny={"egress": False})),
    "another selector": mutated(lambda s: s.update(endpointSelector={"matchLabels": {"app.bex.co/component": "static"}})),
    "a toNodes rule": mutated(lambda s: s["egress"].append({"toNodes": [{}]})),
    "a private toCIDR": mutated(lambda s: s["egress"].append({"toCIDR": ["10.0.0.0/8"]})),
    "a second 0.0.0.0/0 with no exceptions": mutated(lambda s: next(r for r in s["egress"] if "toCIDRSet" in r)["toCIDRSet"].insert(0, {"cidr": "0.0.0.0/0"})),
    "a wider DNS rule": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == KUBE_DNS)["toEndpoints"].append({"matchLabels": {"k8s:io.kubernetes.pod.namespace": NS}})),
    "peers on every port": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == PEERS).pop("toPorts")),
    "peers on the metrics port": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == PEERS)["toPorts"][0]["ports"].append({"port": "9090", "protocol": "TCP"})),
    "every bex-system pod as a peer": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == PEERS).update(toEndpoints=[{"matchLabels": {"k8s:io.kubernetes.pod.namespace": NS}}])),
    "another component as a peer": mutated(lambda s: next(r for r in s["egress"] if r.get("toEndpoints") == PEERS).update(toEndpoints=[{"matchLabels": {"k8s:io.kubernetes.pod.namespace": NS, "app.bex.co/component": "bex-api"}}])),
}
for entity in ("host", "remote-node", "world", "cluster", "all"):
    bad[f"the {entity} entity"] = mutated(lambda s, e=entity: next(r for r in s["egress"] if "toEntities" in r)["toEntities"].append(e))
for cidr, private in PRIVATE.items():
    for p in private:
        bad[f"{p} not excepted"] = mutated(drop_except(cidr, p))
accepted = [name for name, docs in bad.items() if not problems(docs)]
assert not accepted, f"the {NAME} check accepts: {accepted}"
PY
then
  echo "FAIL: the static server's egress policy drifted (ADR103)" >&2
  fail=1
fi
