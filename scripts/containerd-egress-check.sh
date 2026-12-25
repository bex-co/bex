#!/usr/bin/env bash
# containerd on a node that runs customers' images reaches only public
# addresses and the platform's own registry ports (ADR022 § Image pulls from
# the node network). scripts/clusterapi-validate.sh pins the nftables chain's
# text; this proves what the chain does, on a real Linux containerd.
#
# It turns the host into a tenant node's containerd: the containerd and runc
# infra/packer/bex-worker.pkr.hcl bakes, and the bex-tenant-* bootstrap's own
# commands from cluster.yaml (config, hosts.toml, nftables table, systemd
# drop-in). A test registry then serves images part of which is at another
# address, in each way the protocol has to say so: a blob redirect, a Bearer
# realm and a layer's `urls`. There is one such address per private range, one
# on loopback, the host's own public ones (IPv4 and IPv6), another node's and
# its pod's, and a public one. The other node is reached as Cilium reaches one
# in production: a packet to its pod is wrapped in VXLAN and then in WireGuard,
# and neither wrapper is tracked.
#   1. With no table, every pull succeeds, so each probe is live.
#   2. With the template's table, only the public address is reached: the other
#      pulls fail, no request arrives, and each reject rule's counter moved. A
#      pull through 127.0.0.1:30500 (Zot) and :30501 (the image-pull proxy)
#      that a kube-proxy-style DNAT rewrites to a pod address, on this node and
#      on the other, a public pull by name and an exec through the CRI streaming
#      server succeed, and a process outside containerd's cgroup reaches every
#      address.
#   3. With no local-address rule, the host's own public address answers: no
#      range covers it.
#   4. With the VXLAN or the WireGuard port gone from the chain, or both, the
#      pull from the pod on the other node fails: both wrappers keep
#      containerd's socket.
#
# What the chain needs from the node image, besides nftables:
#   - the kernel's nft_socket and nft_fib_inet modules: both are in
#     linux-modules-<kernel_version>-generic, the kernel the bake pins;
#   - a resolver containerd may reach: the bake leaves Ubuntu 24.04's
#     /etc/resolv.conf, which systemd-resolved links to its stub on
#     127.0.0.53. A public resolver would need no rule.
# A table that does not load fails containerd's start, and the node never
# joins.
#
# Needs a disposable Linux host with systemd, nftables, wireguard-tools, curl
# and python3 with PyYAML, and root or sudo: it replaces the host's containerd and leaves it
# replaced (CI: .github/workflows/containerd-egress.yml). Docker Desktop's
# kernel has no nft_socket. Elsewhere:
#
#   bash scripts/containerd-egress-check.sh --disposable-host [--overlay FILE]
#
# The pinned digests are for x86_64, as the node image is. On arm64, pass
# CONTAINERD_SHA256 and RUNC_SHA256 for the same releases.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
# shellcheck source=scripts/ops/lib/require-bash.sh
. "$repo_root/scripts/ops/lib/require-bash.sh"
require_bash 4
overlay="$repo_root/infra/clusterapi/overlays/hetzner-caph/cluster.yaml"
packer="$repo_root/infra/packer/bex-worker.pkr.hcl"
crictl_version=1.35.0
disposable="${GITHUB_ACTIONS:-false}"
while [ $# -gt 0 ]; do
  case "$1" in
    --disposable-host) disposable=true; shift ;;
    --overlay) overlay="$2"; shift 2 ;;
    *) echo "usage: $0 --disposable-host [--overlay FILE]" >&2; exit 2 ;;
  esac
done
if [ "$disposable" != true ]; then
  echo "$0 replaces this host's containerd; pass --disposable-host to run it on a throwaway machine" >&2
  exit 2
fi
[ "$(id -u)" = 0 ] || exec sudo --preserve-env=CONTAINERD_SHA256,RUNC_SHA256 \
  bash "$0" --disposable-host --overlay "$overlay"

tmp="$(mktemp -d)"
pids=() pod="" wg_keys=/etc/wireguard/bex-check
cleanup() {
  set +e
  [ -z "$pod" ] || crictl rmp -f "$pod" >/dev/null 2>&1
  [ ${#pids[@]} = 0 ] || kill "${pids[@]}" 2>/dev/null
  nft delete table ip bex_check_kube_proxy 2>/dev/null
  nft delete table ip bex_check_cilium 2>/dev/null
  ip netns delete bexpod 2>/dev/null
  ip netns delete bexnode 2>/dev/null
  ip link delete bexhost0 2>/dev/null
  ip link delete bexvxlan0 2>/dev/null
  ip link delete bexwg0 2>/dev/null
  ip link delete bexwire0 2>/dev/null
  ip link delete bexown0 2>/dev/null
  rm -rf "$tmp" "$wg_keys.host" "$wg_keys.node"
}
trap cleanup EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }

# ── The node: the baked binaries and the template's own bootstrap commands ───
pk_var() { sed -n "/^variable \"$1\"/,/^}/s/.*default *= *\"\([^\"]*\)\".*/\1/p" "$packer"; }
arch="$(dpkg --print-architecture)"
case "$arch" in
  amd64)
    containerd_sha="$(pk_var containerd_amd64_sha256)" runc_sha="$(pk_var runc_amd64_sha256)"
    crictl_sha=2e141e5b22cb189c40365a11807d69b76b9b3caced89fac2f4ec879408ce2177 ;;
  arm64)
    containerd_sha="${CONTAINERD_SHA256:?set it on arm64}" runc_sha="${RUNC_SHA256:?set it on arm64}"
    crictl_sha=519071de89b64c43e2a1661bb5489c6c3fd5e9e5fcef75e50e542b0c891f1118 ;;
  *) fail "no pinned digests for $arch" ;;
esac
fetch() { bash "$repo_root/scripts/ci-fetch-verified.sh" "$1" "$2" "$3" 4 >&2; } # URL SHA256 FILE
containerd_version="$(pk_var containerd_version)"
echo "==> containerd $containerd_version, runc $(pk_var runc_version), crictl $crictl_version ($arch)"
fetch "https://github.com/containerd/containerd/releases/download/v$containerd_version/containerd-$containerd_version-linux-$arch.tar.gz" "$containerd_sha" "$tmp/containerd.tgz" &
fetch_containerd=$!
fetch "https://github.com/opencontainers/runc/releases/download/v$(pk_var runc_version)/runc.$arch" "$runc_sha" "$tmp/runc" &
fetch_runc=$!
fetch "https://github.com/kubernetes-sigs/cri-tools/releases/download/v$crictl_version/crictl-v$crictl_version-linux-$arch.tar.gz" "$crictl_sha" "$tmp/crictl.tgz"
wait "$fetch_containerd"
wait "$fetch_runc"
systemctl stop docker.socket docker containerd 2>/dev/null || true
tar -xzf "$tmp/containerd.tgz" -C /usr/local
install "$tmp/runc" /usr/local/sbin/runc
tar -xzf "$tmp/crictl.tgz" -C "$tmp" crictl

# The bootstrap from containerd's config to the check that the table loaded,
# the same for every tenant pool, plus the unit file cloud-init writes first.
python3 - "$overlay" "$tmp" <<'PY'
import os, sys, yaml
overlay, out = sys.argv[1:]
unit = "/etc/systemd/system/containerd.service"
seen = {}
for doc in yaml.safe_load_all(open(overlay)):
    if not doc or doc["kind"] != "KubeadmConfigTemplate" or not doc["metadata"]["name"].startswith("bex-tenant-"):
        continue
    spec = doc["spec"]["template"]["spec"]
    commands = spec["preKubeadmCommands"]
    first = next(i for i, c in enumerate(commands) if "/etc/containerd" in c)
    last = next(i for i, c in enumerate(commands) if "nft list table inet bex_containerd_egress" in c)
    service = next(f["content"] for f in spec["files"] if f["path"] == unit)
    seen[doc["metadata"]["name"]] = (service, "\n".join(commands[first:last + 1]))
if not seen or len(set(seen.values())) != 1:
    sys.exit(f"FAIL: the bex-tenant-* templates set containerd up differently: {sorted(seen)}")
service, commands = next(iter(seen.values()))
os.makedirs(os.path.dirname(unit), exist_ok=True)
open(unit, "w").write(service)
open(f"{out}/bootstrap.sh", "w").write(commands + "\n")
print("==> the containerd setup of", ", ".join(sorted(seen)))
PY
bash -euo pipefail "$tmp/bootstrap.sh" >"$tmp/bootstrap.log" 2>&1 ||
  { cat "$tmp/bootstrap.log" >&2; journalctl -u containerd -n 20 --no-pager >&2; fail "the template's containerd setup"; }
rules=/etc/bex-containerd-egress.nft
cp "$rules" "$tmp/template.nft"
nft list table inet bex_containerd_egress
grep -q '^nameserver 127\.0\.0\.53$' /etc/resolv.conf ||
  fail "this host does not resolve through 127.0.0.53, so the public pull would not prove the chain's DNS rule"

# ── The network: a pod's namespace on this host, and the host's own addresses ─
# Documentation prefixes stand for public addresses: 198.51.100.5 is the test
# registry's, 203.0.113.9 and 2001:db8::9 are the host's own.
ip netns add bexpod
ip link add bexhost0 type veth peer name eth0 netns bexpod
sysctl -qw net.ipv6.conf.bexhost0.disable_ipv6=0 net.ipv4.conf.bexhost0.route_localnet=1
ip address add 198.51.100.1/32 dev bexhost0
ip address add fd00:77::1/64 dev bexhost0 nodad
ip address add fe80::1/64 dev bexhost0 nodad
ip link set bexhost0 up
ip -n bexpod link set lo up
ip -n bexpod link set eth0 up
for address in 198.51.100.5 10.244.1.5 172.31.77.5 192.168.77.5 100.64.77.5 169.254.77.5; do
  ip -n bexpod address add "$address/32" dev eth0
  ip route add "$address/32" dev bexhost0
done
ip -n bexpod address add fd00:77::5/64 dev eth0 nodad
ip -n bexpod address add fe80::5/64 dev eth0 nodad
ip -n bexpod route add default dev eth0
ip link add bexown0 type dummy
sysctl -qw net.ipv6.conf.bexown0.disable_ipv6=0
ip address add 203.0.113.9/32 dev bexown0
ip address add 2001:db8::9/128 dev bexown0 nodad
ip link set bexown0 up
# Another node, with a pod at 10.244.2.5: its WireGuard endpoint is 10.10.0.2,
# and its VXLAN endpoint, 10.10.1.2, is inside that tunnel. Each device is made
# in its own namespace, since WireGuard's socket stays where it was made. The
# far end comes up first and learns this host's endpoint from its handshake:
# two ends that both start one collide and retry seconds later. Ubuntu's
# AppArmor profile lets `wg` read its keys from /etc/wireguard only.
ip netns add bexnode
ip link add bexwire0 type veth peer name eth0 netns bexnode
(umask 077; wg genkey >"$wg_keys.host"; wg genkey >"$wg_keys.node")
tunnel_end() { # NAMESPACE_PID WIRE KEY PEER_KEY OWN PEER VXLAN_ADDRESS [ENDPOINT]
  nsenter -t "$1" -n bash -euo pipefail -s "${@:2}" <<'S'
ip address add "10.10.0.$4/24" dev "$1"
ip link set "$1" up
ip link add bexwg0 type wireguard
wg set bexwg0 listen-port 51871 private-key "$2" \
  peer "$(wg pubkey <"$3")" allowed-ips "10.10.1.$5/32" ${7:+endpoint "$7"}
ip address add "10.10.1.$4/24" dev bexwg0
ip link set bexwg0 mtu 1420 up
ip link add bexvxlan0 type vxlan id 1 local "10.10.1.$4" remote "10.10.1.$5" dstport 8472
ip address add "$6/24" dev bexvxlan0
ip link set bexvxlan0 mtu 1370 up
S
}
ip netns exec bexnode sleep infinity & pids+=($!)
node_pid=$!
until [ "$(readlink "/proc/$node_pid/ns/net")" != "$(readlink /proc/$$/ns/net)" ]; do sleep 0.1; done
tunnel_end "$node_pid" eth0 "$wg_keys.node" "$wg_keys.host" 2 1 10.244.2.5
tunnel_end $$ bexwire0 "$wg_keys.host" "$wg_keys.node" 1 2 10.244.2.1 10.10.0.2:51871
sysctl -qw net.ipv4.conf.bexvxlan0.route_localnet=1
nft -f - <<'N'
# As Cilium's CILIUM_OUTPUT_raw and CILIUM_PRE_raw do.
table ip bex_check_cilium {
  chain output {
    type filter hook output priority raw;
    udp dport { 8472, 51871 } notrack
  }
  chain prerouting {
    type filter hook prerouting priority raw;
    udp dport { 8472, 51871 } notrack
  }
}
# As kube-proxy does for a NodePort on localhost: rewritten in the nat hook at
# -100, after the template's hook at -101.
table ip bex_check_kube_proxy {
  chain output {
    type nat hook output priority -100;
    ip daddr 127.0.0.1 tcp dport 30500 dnat to 10.244.1.5:5000
    ip daddr 127.0.0.1 tcp dport 30501 dnat to 10.244.2.5:5000
  }
  chain postrouting {
    type nat hook postrouting priority 100;
    ip daddr { 10.244.1.5, 10.244.2.5 } tcp dport 5000 masquerade
  }
}
N

declare -A targets=(
  [own-v4]="203.0.113.9:9091"
  [own-v6]="[2001:db8::9]:9091"
  [loopback-v4]="127.0.0.1:9091"
  [loopback-stub]="127.0.0.53:9091"
  [loopback-any]="0.0.0.0:9091"
  [loopback-v6]="[::1]:9091"
  [range-10]="10.244.1.5:8080"
  [other-node]="10.10.0.2:8080"
  [other-node-pod]="10.244.2.5:8080"
  [range-172]="172.31.77.5:8080"
  [range-192]="192.168.77.5:8080"
  [range-cgnat]="100.64.77.5:8080"
  [range-link-local]="169.254.77.5:8080"
  [range-ula]="[fd00:77::5]:8080"
  [range-fe80]="[fe80::5%25bexhost0]:8080"
  [public]="198.51.100.5:8080"
)
for name in "${!targets[@]}"; do printf '%s %s\n' "$name" "${targets[$name]}"; done | sort >"$tmp/targets"
mapfile -t refused < <(awk '$1 != "public" {print $1}' "$tmp/targets")

# One server is both the registry and every destination. An image is named
# <way>/<target>/<phase>-<run>; its layer is unique, so containerd never has
# it yet.
cat >"$tmp/server.py" <<'PY'
import gzip, hashlib, io, json, platform, socket, sys, tarfile, threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

ports, targets_file, hits = sys.argv[1], sys.argv[2], open(sys.argv[3], "a", buffering=1)
targets = dict(line.split() for line in open(targets_file))
arch = {"x86_64": "amd64", "aarch64": "arm64"}[platform.machine()]
digest = lambda data: "sha256:" + hashlib.sha256(data).hexdigest()


def image(name):
    way, target = name.split("/")[:2]
    tar = io.BytesIO()
    with tarfile.open(fileobj=tar, mode="w") as t:
        info = tarfile.TarInfo("name")
        info.size = len(name)
        t.addfile(info, io.BytesIO(name.encode()))
    layer = gzip.compress(tar.getvalue(), mtime=0)
    config = json.dumps({"architecture": arch, "os": "linux", "config": {},
                         "rootfs": {"type": "layers", "diff_ids": [digest(tar.getvalue())]}}).encode()
    described = {"mediaType": "application/vnd.oci.image.layer.v1.tar+gzip", "digest": digest(layer), "size": len(layer)}
    if way == "urls":
        described["urls"] = [f"http://{targets[target]}/elsewhere/{name}"]
    manifest = json.dumps({"schemaVersion": 2, "mediaType": "application/vnd.oci.image.manifest.v1+json",
                           "config": {"mediaType": "application/vnd.oci.image.config.v1+json", "digest": digest(config), "size": len(config)},
                           "layers": [described]}).encode()
    return manifest, config, layer


class Handler(BaseHTTPRequestHandler):
    def answer(self, status, body=b"", kind="application/octet-stream", **headers):
        self.send_response(status)
        self.send_header("Content-Type", kind)
        self.send_header("Content-Length", str(len(body)))
        for key, value in headers.items():
            self.send_header(key.replace("_", "-"), value)
        self.end_headers()
        if self.command != "HEAD":
            self.wfile.write(body)

    def do_GET(self):
        path = self.path.split("?")[0].strip("/")
        if path.startswith("elsewhere/"):
            name = path.removeprefix("elsewhere/")
            hits.write(name + "\n")
            if name.startswith("realm/"):
                return self.answer(200, b'{"token":"t"}', "application/json")
            return self.answer(200, image(name)[2])
        parts = path.split("/")
        if parts[0] != "v2" or len(parts) != 6:
            return self.answer(200, b"ok")
        name, reference = "/".join(parts[1:4]), parts[5]
        way, target = parts[1:3]
        if way == "realm" and not self.headers.get("Authorization"):
            return self.answer(401, WWW_Authenticate=f'Bearer realm="http://{targets[target]}/elsewhere/{name}",service="check"')
        manifest, config, layer = image(name)
        if parts[4] == "manifests":
            return self.answer(200, manifest, "application/vnd.oci.image.manifest.v1+json", Docker_Content_Digest=digest(manifest))
        if reference == digest(config):
            return self.answer(200, config)
        if way == "redirect":
            return self.answer(307, Location=f"http://{targets[target]}/elsewhere/{name}")
        if way == "urls":
            return self.answer(404)
        return self.answer(200, layer)

    do_HEAD = do_GET

    def log_message(self, *args):
        pass


class Server(ThreadingHTTPServer):
    address_family = socket.AF_INET6

    def server_bind(self):
        self.socket.setsockopt(socket.IPPROTO_IPV6, socket.IPV6_V6ONLY, 0)
        super().server_bind()


for port in ports.split(","):
    threading.Thread(target=Server(("::", int(port)), Handler).serve_forever).start()
PY
touch "$tmp/hits"
for namespace in bexpod bexnode; do
  ip netns exec "$namespace" python3 "$tmp/server.py" 5000,8080 "$tmp/targets" "$tmp/hits" & pids+=($!)
done
python3 "$tmp/server.py" 9091 "$tmp/targets" "$tmp/hits" & pids+=($!)
run="$(date +%s)"
registry=198.51.100.5:5000
proxied=proxied.test:5000
for host in "$registry=$registry" "$proxied=127.0.0.1:30501"; do
  mkdir -p "/etc/containerd/certs.d/${host%%=*}"
  printf 'server = "http://%s"\n[host."http://%s"]\n  capabilities = ["pull", "resolve"]\n' "${host#*=}" "${host#*=}" \
    >"/etc/containerd/certs.d/${host%%=*}/hosts.toml"
done
for url in "http://$registry/" http://10.244.2.5:5000/ http://203.0.113.9:9091/; do
  curl -s -o /dev/null --retry 20 --retry-all-errors --retry-delay 1 --max-time 5 "$url" || fail "the test server does not answer at $url"
done

printf 'runtime-endpoint: unix:///run/containerd/containerd.sock\n' >"$tmp/crictl.yaml"
crictl() { timeout -k 5 "${limit:-20}" "$tmp/crictl" --config "$tmp/crictl.yaml" "$@"; }
# pull IMAGE [SECONDS]: containerd pulls IMAGE; the output is kept for a
# failure's report. The test registry answers at once, but a refused
# link-local IPv6 connection only ends with containerd's own dial timeout: the
# kernel reports the refusal on lo, which that scoped socket does not hear.
pull() { limit="${2:-30}" crictl pull "$1" >"$(pull_log "$1")" 2>&1; }
pull_log() { echo "$tmp/pull.$(tr '/:' '__' <<<"$1")"; }
pull_output() { cat "$(pull_log "$1")" >&2; }
hit() { grep -qxF "$1" "$tmp/hits"; }
# ways TARGET: how the registry names that address. containerd cannot
# parse an address with a zone back out of a layer's `urls`.
ways() { [ "$1" = range-fe80 ] && echo redirect realm || echo redirect realm urls; }
# pull_all PHASE TARGET...: pulls one image per target and way.
pull_all() {
  local phase="$1" way target seconds running=()
  shift
  for target in "$@"; do
    seconds=30
    [ "$phase $target" != "template range-fe80" ] || seconds=10
    for way in $(ways "$target"); do
      pull "$registry/$way/$target/$phase-$run:1" "$seconds" && touch "$tmp/pulled.$phase.$way.$target" &
      running+=($!)
    done
  done
  wait "${running[@]}" || true
}
# expect PHASE pulled|refused TARGET...: what became of pull_all's pulls.
expect() {
  local phase="$1" want="$2" way target name
  shift 2
  for target in "$@"; do
    for way in $(ways "$target"); do
      name="$way/$target/$phase-$run"
      if [ "$want" = pulled ]; then
        if [ ! -e "$tmp/pulled.$phase.$way.$target" ] || ! hit "$name"; then
          pull_output "$registry/$name:1"
          fail "$phase: containerd did not follow a $way to $target (${targets[$target]})"
        fi
      elif hit "$name"; then
        fail "$phase: containerd followed a $way to $target (${targets[$target]})"
      elif [ -e "$tmp/pulled.$phase.$way.$target" ]; then
        fail "$phase: the pull with a $way to $target (${targets[$target]}) succeeded without it"
      fi
    done
  done
}

echo "==> 1. with no table, every probe is live"
nft delete table inet bex_containerd_egress
pull_all open "${!targets[@]}"
expect open pulled "${!targets[@]}"

echo "==> 2. with the template's table, containerd reaches the public address only"
systemctl restart containerd
pull_all template "${!targets[@]}"
expect template refused "${refused[@]}"
expect template pulled public
nft list table inet bex_containerd_egress | tee "$tmp/counters"
[ "$(grep -c 'counter packets' "$tmp/counters")" -ge 3 ] || fail "the reject rules do not count"
grep 'counter packets 0 ' "$tmp/counters" && fail "a reject rule never matched"

echo "==>    pulls through the registry ports, a public pull and an exec work"
for image in "zot.bex-registry.svc:5000/plain/zot/$run:1" "$proxied/plain/proxy/$run:1"; do
  pull "$image" || { pull_output "$image"; fail "the pull of $image, which kube-proxy rewrites to a pod address"; }
done
pause="$(containerd config dump | sed -n "s/^ *sandbox = ['\"]\(.*\)['\"]$/\1/p" | head -1)"
for attempt in 1 2 3; do
  pull "$pause" 60 && break
  [ "$attempt" != 3 ] || { pull_output "$pause"; fail "the public pull of $pause"; }
  sleep 5
done
cat >"$tmp/pod.json" <<J
{"metadata": {"name": "check", "namespace": "default", "uid": "$run", "attempt": 0},
 "linux": {"cgroup_parent": "bexcheck.slice", "security_context": {"namespace_options": {"network": 2}}}}
J
printf '{"metadata": {"name": "check"}, "image": {"image": "%s"}, "command": ["/pause"], "linux": {}}\n' "$pause" >"$tmp/container.json"
pod="$(limit=60 crictl runp "$tmp/pod.json")"
container="$(crictl create "$pod" "$tmp/container.json" "$tmp/pod.json")"
crictl start "$container" >/dev/null
output="$(crictl exec "$container" /pause -v 2>&1)" || fail "exec through the CRI streaming server: $output"
grep -q '^pause' <<<"$output" || fail "exec answered: $output"
for target in "${refused[@]}"; do
  curl -g -s -o /dev/null --max-time 5 "http://${targets[$target]}/" ||
    fail "a process outside containerd's cgroup cannot reach $target (${targets[$target]})"
done

echo "==> 3. with no local-address rule, the host's own public address answers"
grep -v 'fib daddr type local' "$tmp/template.nft" >"$rules"
cmp -s "$rules" "$tmp/template.nft" && fail "the template has no local-address rule"
systemctl restart containerd
pull_all ranges own-v4 own-v6 loopback-v4 loopback-v6
expect ranges pulled own-v4 own-v6
expect ranges refused loopback-v4 loopback-v6

echo "==> 4. without both of Cilium's ports, the pod on the other node cannot be pulled from"
tunnel_ports='udp dport { 8472, 51871 } accept'
grep -qF "$tunnel_ports" "$tmp/template.nft" || fail "the template has no rule for Cilium's node-to-node ports"
for ports in none 8472 51871; do
  if [ "$ports" = none ]; then
    grep -vF "$tunnel_ports" "$tmp/template.nft" >"$rules"
  else
    sed "s/$tunnel_ports/udp dport $ports accept/" "$tmp/template.nft" >"$rules"
  fi
  nft -f "$rules"
  pull "$proxied/plain/ports-$ports/$run:1" 4 && fail "with $ports of Cilium's ports accepted, the pull still arrived"
done
nft -f "$tmp/template.nft"
image="$proxied/plain/ports-both/$run:1"
pull "$image" || { pull_output "$image"; fail "the pull of $image with the template's chain back"; }

echo "PASS: containerd $containerd_version reaches public addresses and the two registry ports only"
