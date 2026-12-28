#!/usr/bin/env bash
# Copyright 2026.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.

# The sandbox credential broker's transparent entry on kind with production's
# Cilium (ADR122 D6 item 8, w4/m1208/t004). A sandbox client that ignores
# HTTPS_PROXY gets its group's credential, as Render's egress gateway
# "automatically injects the credential into any matching request":
#
#   1. the cluster: three nodes with kube-proxy, Cilium 1.20.5 with
#      .github/workflows/app-cluster.yml's flags (cluster-pool IPAM, WireGuard
#      with node encryption, legacy host routing, the L7 proxy, Envoy configs);
#      the repository's own sandbox policies, Envoy config and redirect; the
#      broker's two entries (lego/backend/cmd/sandbox-broker-matrix) with a
#      stand-in for bex-api's lookup; bex-api's own allow-list policy for one
#      sandbox, created as bex-api through its admission policy;
#   2. an allow-all group sandbox: `curl --noproxy '*'` and Python's
#      http.client get the group's header and query credentials on the
#      credentialed host, over the Broker CA; a host with no credential and a
#      connection with no SNI pass through with the destination's own
#      certificate; the sandbox cannot open the transparent entry itself;
#   3. an allow-list sandbox naming only the credentialed host gets the
#      credential and reaches neither another host nor an address without SNI;
#      a deny-all sandbox reaches nothing;
#   4. the broker counted the requests on its transparent entry;
#   5. on port 443 as on any other (w8-routine/m987): an allow-all sandbox
#      that sends nothing hears a server that speaks first within 2 s, and TLS
#      started 16 s after the connection passes through, or 7 s after gets
#      the credential; an allow-list sandbox's TLS started 7 s after gets it
#      too, and it hears nothing from an unlisted address;
#   6. an allow-all sandbox holds 4,096 connections and an allow-list sandbox
#      1,024, Render's per-sandbox numbers, and each is refused the next;
#   7. one budget across a group sandbox's brokered 443 and its other ports
#      (w41/m10, ADR022 § Outbound connection caps), with the egress meter
#      built from the tree on the sandbox node: an allow-all sandbox holding
#      2,048 brokered connections holds 2,048 on another port, a burst past
#      them passes by at most JOINT_SLACK, the next on either port fails while
#      the 4,096 still echo and cluster DNS still answers, another source
#      reaches the same server meanwhile, and closing 10 lets 10 open; the
#      same with the other port first; and with BEX_EGRESS_JOINT_BUDGET=off
#      the other port opens 4,096 beside the 2,048 brokered;
#   8. with the redirect removed, step 2's request reaches the destination
#      directly with no credential: the check fails without the redirect;
#   9. run before step 8, which removes the redirect: an allow-all sandbox
#      bex-api stamped bex.co/sandbox-https: direct, because its group had
#      no credential as it started (w8-routine/m989), meets 443 as any
#      other port: a connect to an address that never
#      answers fails, so `curl --resolve <host>:443:<dead>,<live>` answers
#      from the live one; a keep-alive connection quiet past the broker's
#      idle bound answers a second request; and the credentialed host gets no
#      header and serves its own certificate, as Render's sandbox started
#      before its group's first credential does. Step 2's sandbox, unstamped
#      in the same group, keeps its credential and meets the broker's bounds
#      on the same probes, so they are real; the egress meter leaves the
#      stamped sandbox out of the group's joint budget (step 7).
#
# The control-plane node plays the internet on 8.8.8.8 (the credentialed host)
# and 8.8.4.4 (a host with no credential) with an HTTPS echo, and on 9.9.9.9
# with a server that speaks first, as SSH does, on 443 and OTHER_PORT; CoreDNS
# answers both names, and 192.0.2.1 is routed nowhere. No third-party service
# is used. WITHOUT_REDIRECT=1 leaves the 443 listener rule out (the redirect
# policy, and the allow-list policy's listener), so step 2 fails.
# REDIRECT_IGNORES_STAMP=1 applies the redirect without its
# bex.co/sandbox-https expression, so step 9's checks of the stamped sandbox
# fail. KEEP_CLUSTER=1 keeps the cluster, REUSE_CLUSTER=1 reuses it.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
CLUSTER_NAME=${CLUSTER_NAME:-bex-sbx-broker}
CONTEXT="kind-${CLUSTER_NAME}"
# The cluster's kubeconfig stays out of the user's ~/.kube/config (why:
# scripts/kind-kubeconfig-validate.sh); KEEP_CLUSTER and REUSE_CLUSTER find it here.
export KUBECONFIG="${BEX_KIND_KUBECONFIG:-${XDG_CACHE_HOME:-$HOME/.cache}/bex-kind/${CLUSTER_NAME}.kubeconfig}"
mkdir -p "$(dirname "$KUBECONFIG")"
KEEP_CLUSTER=${KEEP_CLUSTER:-0}
REUSE_CLUSTER=${REUSE_CLUSTER:-0}
WITHOUT_REDIRECT=${WITHOUT_REDIRECT:-0}
REDIRECT_IGNORES_STAMP=${REDIRECT_IGNORES_STAMP:-0}
BROKER_IMAGE="bex/sandbox-broker-matrix:m1208"
FIXTURE_IMAGE="bex/sandbox-broker-fixture:m1208"
CLIENT_IMAGE="bex/sandbox-broker-client:m1208"
METER_IMAGE="bex/egress-meter:m10"
CP="${CLUSTER_NAME}-control-plane"
SANDBOX_NODE="${CLUSTER_NAME}-worker"
BROKER_NODE="${CLUSTER_NAME}-worker2"
# Ids in bex's grammar: the Pod resolver requires <workspace>-sandbox, and
# bex-api-sandbox-egress requires canonical workspace and sandbox ids.
WORKSPACE=tea-0123456789abcdefghij
NS="${WORKSPACE}-sandbox"
GROUP=sbg-0123456789abcdefghij
SBX_ALL=sbx-0123456789abcdefgh01
SBX_LIST=sbx-0123456789abcdefgh02
SBX_DENY=sbx-0123456789abcdefgh03
SBX_FOREIGN=sbx-0123456789abcdefgh04
# Step 9's sandbox: allow-all in GROUP, stamped direct as bex-api stamps a
# sandbox that started before its group's first credential (w8-routine/m989).
SBX_DIRECT=sbx-0123456789abcdefgh05
CRED_HOST=credentialed.example.com
CRED_IP=8.8.8.8
PLAIN_HOST=plain.example.com
PLAIN_IP=8.8.4.4
BANNER_IP=9.9.9.9
# An address no route answers: a SYN to it is dropped on both nodes.
DEAD_IP=192.0.2.1
# Step 9 runs the broker with this idle bound, so a quiet connection through
# it is cut in seconds; until then it keeps its default of 5 minutes.
BROKER_IDLE=10s
IDLE_WAIT=15
OTHER_PORT=2222
# A burst may pass the joint budget by what it opens in one of the meter's
# ticks (ADR022 § Outbound connection caps); w41/m8's matrix allows 5% past a
# cap, and so does this one, printing how many passed.
JOINT_SLACK=205
HEADER_NAME=X-Matrix-Token
HEADER_SECRET=matrix-header-secret
QUERY_NAME=matrix_token
QUERY_SECRET=matrix-query-secret
BROKER_CA_NAME="sandbox-broker-matrix Broker CA"
ECHO_CA_NAME="sandbox-broker-matrix echo CA"
BEX_API="system:serviceaccount:bex-system:bex-api"
WORK=$(mktemp -d)
CREATED_CLUSTER=0
FORWARD_PID=""

cleanup() {
  [[ -z "$FORWARD_PID" ]] || kill "$FORWARD_PID" >/dev/null 2>&1 || true
  rm -rf -- "$WORK"
  if [[ "$CREATED_CLUSTER" == 1 && "$KEEP_CLUSTER" != 1 ]]; then
    kind delete cluster --name "$CLUSTER_NAME" >/dev/null 2>&1 || true
  fi
}
trap cleanup EXIT

for command in docker kind kubectl helm python3 go curl; do
  command -v "$command" >/dev/null || {
    printf 'required command not found: %s\n' "$command" >&2
    exit 1
  }
done

k() { kubectl --context "$CONTEXT" "$@"; }
node_ip() { docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' "$1"; }
fail() {
  printf 'FAIL: %s\n' "$*" >&2
  exit 1
}

# manifest_doc <file> <kind> <name>: one document of a multi-document
# manifest, so the matrix applies the repository's own objects, not copies.
manifest_doc() {
  python3 -I - "$@" <<'PY'
import re, sys
path, kind, name = sys.argv[1:]
for doc in re.split(r"(?m)^---\s*$", open(path).read()):
    if re.search(r"(?m)^kind: " + re.escape(kind) + r"\s*$", doc) and \
       re.search(r"(?m)^  name: " + re.escape(name) + r"\s*$", doc):
        print("---\n" + doc.strip())
        sys.exit(0)
sys.exit(f"{kind}/{name} not found in {path}")
PY
}

# in_sandbox <pod> <command...>: run a client command in a sandbox Pod.
in_sandbox() {
  local pod=$1
  shift
  k -n "$NS" exec "$pod" -- "$@"
}

# fetch <pod> <curl|python> <url>: one request from a sandbox, printed as the
# client's JSON view (status, the certificate's issuer, the echo's body).
fetch() {
  in_sandbox "$1" python3 /matrix/client.py "$2" "$3"
}

# field <json> <python expression over r>: evaluate one check on a result.
field() {
  python3 -I -c 'import json, sys; r = json.loads(sys.argv[1]); print(eval(sys.argv[2]))' "$1" "$2"
}

# expect_until <seconds> <description> <pod> <client> <url> <python check>:
# Cilium applies a policy within seconds, so the first request retries.
expect_until() {
  local seconds=$1 description=$2 pod=$3 client=$4 url=$5 check=$6 got=""
  for _ in $(seq 1 "$seconds"); do
    got=$(fetch "$pod" "$client" "$url" 2>&1 || true)
    if [[ "$(field "$got" "$check" 2>/dev/null)" == True ]]; then
      printf 'ok: %s\n' "$description"
      return 0
    fi
    sleep 1
  done
  fail "${description}: got ${got}"
}

# expect_probe <description> <pod> <python check> <probe args...>: one run of
# probe.py in a sandbox, whose JSON the check reads.
expect_probe() {
  local description=$1 pod=$2 check=$3 got
  shift 3
  got=$(in_sandbox "$pod" python3 /matrix/probe.py "$@" 2>&1 || true)
  [[ "$(field "$got" "$check" 2>/dev/null)" == True ]] || fail "${description}: got ${got}"
  printf 'ok: %s\n' "$description"
}

# expect_refused <description> <pod> <curl args...>: the connection must fail.
expect_refused() {
  local description=$1 pod=$2
  shift 2
  if in_sandbox "$pod" curl -sS --noproxy '*' --max-time 8 -o /dev/null "$@" 2>/dev/null; then
    fail "${description}: the request succeeded"
  fi
  printf 'ok: %s\n' "$description"
}

if ! kubectl config get-contexts "$CONTEXT" >/dev/null 2>&1; then
  [[ "$REUSE_CLUSTER" != 1 ]] || fail "REUSE_CLUSTER=1 but context ${CONTEXT} does not exist"
  # kube-proxy stays on, as on production (app-cluster.yml sets no
  # kubeProxyReplacement).
  kind create cluster --name "$CLUSTER_NAME" --image kindest/node:v1.36.1 --config=- <<'YAML'
kind: Cluster
apiVersion: kind.x-k8s.io/v1alpha4
networking:
  disableDefaultCNI: true
nodes:
  - role: control-plane
  - role: worker
  - role: worker
YAML
  CREATED_CLUSTER=1
fi

API_IP=$(node_ip "$CP")
helm repo add cilium https://helm.cilium.io/ --force-update >/dev/null
helm repo update cilium >/dev/null
# Production's flags (.github/workflows/app-cluster.yml). kind nodes have one
# NIC, so devices is left to detection.
helm --kube-context "$CONTEXT" upgrade --install cilium cilium/cilium \
  --namespace kube-system --version 1.20.5 \
  --set "k8sServiceHost=${API_IP}" --set k8sServicePort=6443 \
  --set ipam.mode=cluster-pool \
  --set 'ipam.operator.clusterPoolIPv4PodCIDRList={10.244.0.0/16}' \
  --set encryption.enabled=true --set encryption.type=wireguard \
  --set encryption.nodeEncryption=true \
  --set bpf.hostLegacyRouting=true --set l7Proxy=true \
  --set envoyConfig.enabled=true \
  --set operator.replicas=1 --wait --timeout 10m
k wait node --all --for=condition=Ready --timeout=5m >/dev/null
for ds in cilium cilium-envoy; do
  k -n kube-system rollout status "daemonset/${ds}" --timeout=5m >/dev/null
done
k get crd ciliumclusterwideenvoyconfigs.cilium.io >/dev/null

CP_IP=$(node_ip "$CP")
for ip in "$CRED_IP" "$PLAIN_IP" "$BANNER_IP"; do
  docker exec "$CP" ip address replace "${ip}/32" dev eth0
  for node in "$SANDBOX_NODE" "$BROKER_NODE"; do
    docker exec "$node" ip route replace "${ip}/32" via "$CP_IP" dev eth0
  done
done
for node in "$SANDBOX_NODE" "$BROKER_NODE"; do
  docker exec "$node" ip route replace blackhole "${DEAD_IP}/32"
done

# CoreDNS answers the two "internet" names, as a public resolver would.
k -n kube-system get configmap coredns -o jsonpath='{.data.Corefile}' >"$WORK/Corefile"
python3 -I - "$WORK/Corefile" "$CRED_IP $CRED_HOST" "$PLAIN_IP $PLAIN_HOST" <<'PY'
import sys
path, *entries = sys.argv[1:]
text = open(path).read()
if "sandbox-broker-matrix" not in text:
    block = "    hosts {  # sandbox-broker-matrix\n" + "".join(f"       {e}\n" for e in entries) + "       fallthrough\n    }\n"
    text = text.replace(".:53 {\n", ".:53 {\n" + block, 1)
    open(path, "w").write(text)
PY
k -n kube-system create configmap coredns --from-file=Corefile="$WORK/Corefile" --dry-run=client -o yaml | k apply -f - >/dev/null
k -n kube-system rollout restart deployment/coredns >/dev/null
k -n kube-system rollout status deployment/coredns --timeout=3m >/dev/null

# The broker and the fixture as scratch images, built on the host; the client
# is Python with curl.
case $(docker info -f '{{.Architecture}}') in
  aarch64 | arm64) GOARCH=arm64 ;;
  x86_64 | amd64) GOARCH=amd64 ;;
  *) fail "unsupported Docker architecture" ;;
esac
scratch_image() {
  local tag=$1 dir=$2 package=$3 binary=$4 build
  build=$(mktemp -d)
  (cd "$dir" && GOOS=linux GOARCH=$GOARCH CGO_ENABLED=0 GOWORK=off go build -trimpath -o "$build/$binary" "$package")
  printf 'FROM scratch\nCOPY %s /%s\nENTRYPOINT ["/%s"]\n' "$binary" "$binary" "$binary" >"$build/Dockerfile"
  docker build -q -t "$tag" "$build" >/dev/null
  rm -rf -- "$build"
}
scratch_image "$BROKER_IMAGE" "$ROOT/lego/backend" ./cmd/sandbox-broker-matrix sandbox-broker-matrix
scratch_image "$FIXTURE_IMAGE" "$ROOT/scripts/fixtures/sandbox-broker-matrix" ./main.go sandbox-broker-fixture
scratch_image "$METER_IMAGE" "$ROOT/lego/operator" ./cmd/egress-meter egress-meter
mkdir -p "$WORK/client"
printf 'FROM python:3.13-alpine\nRUN apk add --no-cache curl\n' >"$WORK/client/Dockerfile"
docker build -q -t "$CLIENT_IMAGE" "$WORK/client" >/dev/null
kind load docker-image --name "$CLUSTER_NAME" "$BROKER_IMAGE" "$FIXTURE_IMAGE" "$CLIENT_IMAGE" "$METER_IMAGE" >/dev/null

(cd "$ROOT/scripts/fixtures/sandbox-broker-matrix" && GOWORK=off go build -o "$WORK/fixture" ./main.go)
mkdir -p "$WORK/echo" "$WORK/broker"
"$WORK/fixture" gen-cert "$WORK/echo" "$ECHO_CA_NAME" "$CRED_HOST" "$PLAIN_HOST" "$CRED_IP" "$PLAIN_IP"
"$WORK/fixture" gen-cert "$WORK/broker" "$BROKER_CA_NAME" broker.invalid
cat "$WORK/broker/ca.crt" "$WORK/echo/ca.crt" >"$WORK/bundle.pem"

# bex-api's lookup answer for each sandbox: its networkPolicy and the group's
# two credentials, earliest-created first (ADR122 D5). Each request matches
# one of them by its path.
python3 -I - "$WORK/lookup.json" <<PY
import json, sys
credentials = [
    {"id": "crd-header", "domain": "${CRED_HOST}", "methods": [], "paths": ["/anything/h/**"],
     "injection": {"type": "header", "name": "${HEADER_NAME}"}, "value": "${HEADER_SECRET}",
     "versionId": 1, "createdAt": "2026-12-01T00:00:00Z"},
    {"id": "crd-query", "domain": "${CRED_HOST}", "methods": [], "paths": ["/anything/q/**"],
     "injection": {"type": "query", "name": "${QUERY_NAME}"}, "value": "${QUERY_SECRET}",
     "versionId": 1, "createdAt": "2026-12-02T00:00:00Z"},
]
def answer(sandbox, policy):
    return {"workspaceId": "${WORKSPACE}", "sandboxId": sandbox, "sandboxGroupId": "${GROUP}",
            "networkPolicy": policy, "credentials": credentials, "versionStamp": "matrix"}
json.dump({
    "${SBX_ALL}": answer("${SBX_ALL}", {"default": "allow-all"}),
    "${SBX_DIRECT}": answer("${SBX_DIRECT}", {"default": "allow-all"}),
    "${SBX_LIST}": answer("${SBX_LIST}", {"default": "allow-list", "rules": [{"domain": "${CRED_HOST}", "protocol": "https"}]}),
    "${SBX_DENY}": answer("${SBX_DENY}", {"default": "deny-all"}),
}, open(sys.argv[1], "w"))
PY

# The client a sandbox runs: one HTTPS request by curl --noproxy '*' or by
# Python's http.client (which reads no proxy variables), printed as JSON with
# the certificate's issuer and the echo's view of the request.
cat >"$WORK/client.py" <<'PY'
import http.client, json, ssl, subprocess, sys, urllib.parse
client, url = sys.argv[1], sys.argv[2]
parts = urllib.parse.urlsplit(url)
path = parts.path + ("?" + parts.query if parts.query else "")
out = {"status": None, "issuer": None, "body": None}
if client == "curl":
    run = subprocess.run(["curl", "-sS", "--noproxy", "*", "--cacert", "/ca/bundle.pem", "--max-time", "8",
                          "-w", "\n%{http_code}", url], capture_output=True, text=True)
    if run.returncode == 0:
        body, _, code = run.stdout.rpartition("\n")
        out["status"], out["body"] = int(code), json.loads(body)
    else:
        out["error"] = run.stderr.strip()
else:
    context = ssl.create_default_context(cafile="/ca/bundle.pem")
    conn = http.client.HTTPSConnection(parts.hostname, parts.port or 443, timeout=8, context=context)
    try:
        conn.connect()
        cert = conn.sock.getpeercert()
        out["issuer"] = dict(item[0] for item in cert["issuer"]).get("commonName")
        conn.request("GET", path)
        response = conn.getresponse()
        out["status"], out["body"] = response.status, json.loads(response.read())
    except Exception as err:  # the check reads the failure
        out["error"] = repr(err)
print(json.dumps(out))
PY

# The probes of steps 5 to 7 (w8-routine/m987, w41/m10), run in a sandbox:
#   banner <host> <seconds>           connect and send nothing; read a greeting
#   late-tls <host> <seconds> <path>  stay silent that long, then TLS and GET
#   hold <host> <count> <tls|banner>  hold count connections, then try one more
#   joint <host> <port1> <n1> <port2> <n2> <burst> <free> <hold> <slack>
#                                     one budget across two ports (step 7)
#   idle <host> <seconds> <path>      a request, that long quiet, then a second
#                                     request on the same connection (step 9)
cat >"$WORK/probe.py" <<'PY'
import asyncio, http.client, json, resource, socket, ssl, sys, time
mode, args = sys.argv[1], sys.argv[2:]
CA = "/ca/bundle.pem"


def address(host):
    # A name is resolved once, through the DNS filter an allow-list needs.
    return socket.getaddrinfo(host, 443, socket.AF_INET, socket.SOCK_STREAM)[0][4][0]


def context():
    return ssl.create_default_context(cafile=CA)


def banner(host, seconds):
    # Connect and send nothing: a server that speaks first is heard.
    start = time.monotonic()
    out = {"banner": None}
    try:
        sock = socket.create_connection((address(host), 443), timeout=float(seconds))
        out["banner"] = sock.makefile("rb").readline().decode()
    except Exception as err:
        out["error"] = repr(err)
    out["seconds"] = round(time.monotonic() - start, 2)
    return out


def late_tls(host, wait, path):
    # Open TCP, stay silent for wait seconds, then start TLS and send a request.
    out = {"status": None, "issuer": None, "body": None}
    try:
        sock = socket.create_connection((address(host), 443), timeout=float(wait) + 10)
        time.sleep(float(wait))
        tls = context().wrap_socket(sock, server_hostname=host)
        out["issuer"] = dict(item[0] for item in tls.getpeercert()["issuer"]).get("commonName")
        tls.sendall(f"GET {path} HTTP/1.1\r\nHost: {host}\r\nConnection: close\r\n\r\n".encode())
        raw = b""
        while chunk := tls.recv(65536):
            raw += chunk
        head, _, body = raw.partition(b"\r\n\r\n")
        out["status"] = int(head.split(b" ")[1])
        out["body"] = json.loads(body)
    except Exception as err:
        out["error"] = repr(err)
    return out


async def hold(host, count, kind):
    # Hold count connections at once, then try one more. A connection is held
    # once its TLS handshake completes, or once a server that speaks first
    # (kind banner) has greeted it.
    soft, hard = resource.getrlimit(resource.RLIMIT_NOFILE)
    resource.setrlimit(resource.RLIMIT_NOFILE, (hard, hard))
    ip, ctx, gate = address(host), context(), asyncio.Semaphore(256)
    errors = []

    async def open_one():
        if kind == "tls":
            return (await asyncio.open_connection(ip, 443, ssl=ctx, server_hostname=host))[1]
        reader, writer = await asyncio.open_connection(ip, 443)
        if not (await reader.readline()).startswith(b"SSH-2.0-"):
            raise ConnectionError("no greeting")
        return writer

    async def one():
        async with gate:
            try:
                return await asyncio.wait_for(open_one(), 60)
            except Exception as err:
                errors.append(repr(err))
                return None

    start = time.monotonic()
    held = [w for w in await asyncio.gather(*(one() for _ in range(int(count)))) if w]
    extra = await one()
    out = {"held": len(held), "extra": extra is not None, "errors": errors[:3], "seconds": round(time.monotonic() - start, 1)}
    for w in held + ([extra] if extra else []):
        w.close()
    return out


async def joint(host, port1, n1, port2, n2, burst, free, hold_seconds, slack):
    # Hold n1 greeted connections to host:port1, then open n2 + burst to
    # port2 at once and count how many it held: a burst passes the budget by
    # what it opens before the meter's next tick. If the sandbox is short of
    # n1, or of n1 + n2, top it up after a pause: a sandbox stays in the
    # joint set until the meter's next read of a member (a second) after an
    # earlier run closed its connections, and the bound can refuse a little
    # early. Close what passed, so exactly n1 + n2 are held; try past them
    # on each port, holding each one that opens until one is refused, at
    # most slack; echo on every held one; resolve cluster DNS; touch
    # /tmp/joint-holding and stay at the budget hold_seconds for another
    # source to show the server was not the bound; then close free of the
    # port1 leg, open free again after the meter's member read, and try past
    # them again.
    port1, n1, port2, n2, burst, free, slack = int(port1), int(n1), int(port2), int(n2), int(burst), int(free), int(slack)
    soft, hard = resource.getrlimit(resource.RLIMIT_NOFILE)
    resource.setrlimit(resource.RLIMIT_NOFILE, (hard, hard))
    ip, gate = address(host), asyncio.Semaphore(256)

    async def open_one(port, timeout=20):
        async def go():
            reader, writer = await asyncio.open_connection(ip, port)
            if not (await reader.readline()).startswith(b"SSH-2.0-"):
                raise ConnectionError("no greeting")
            return reader, writer
        return await asyncio.wait_for(go(), timeout)

    async def many(port, count, timeout=20):
        async def one():
            async with gate:
                try:
                    return await open_one(port, timeout)
                except Exception:
                    return None
        return [c for c in await asyncio.gather(*(one() for _ in range(count))) if c]

    async def past(port):
        # How many open before one is refused, or None if slack open. A
        # refused tracked connection is reset at once; a refused brokered SYN
        # is dropped, so its connect times out.
        extra = []
        try:
            for _ in range(slack):
                try:
                    extra.append(await open_one(port, 5))
                except Exception:
                    return len(extra)
            return None
        finally:
            for reader, writer in extra:
                writer.close()

    async def echo(conn, i):
        reader, writer = conn
        try:
            line = f"held {i}\n".encode()
            writer.write(line)
            await writer.drain()
            return (await asyncio.wait_for(reader.readline(), 15)) == line
        except Exception:
            return False

    first = await many(port1, n1)
    topped = 0
    if len(first) < n1:
        await asyncio.sleep(1.5)
        more = await many(port1, n1 - len(first))
        topped += len(more)
        first += more
    second = await many(port2, n2 + burst, 10)
    total = len(first) + len(second)
    passed = max(0, total - n1 - n2)
    if len(first) == n1 and total < n1 + n2:
        await asyncio.sleep(1.5)
        more = await many(port2, n1 + n2 - total)
        topped += len(more)
        second += more
    for reader, writer in second[n2:]:
        writer.close()
    second = second[:n2]
    held = first + second
    out = {"first": len(first), "second": len(second), "passed": passed, "topped_up": topped}
    out["next_first"] = await past(port1)
    out["next_second"] = await past(port2)
    out["echo"] = sum(await asyncio.gather(*(echo(c, i) for i, c in enumerate(held))))
    try:
        socket.getaddrinfo("kube-dns.kube-system.svc.cluster.local", 53)
        out["dns"] = True
    except Exception:
        out["dns"] = False
    open("/tmp/joint-holding", "w").close()
    await asyncio.sleep(float(hold_seconds))
    for reader, writer in first[:free]:
        writer.close()
    await asyncio.sleep(1.5)
    again = await many(port1, free)
    out["reopened"] = len(again)
    out["after_first"] = await past(port1)
    out["after_second"] = await past(port2)
    for reader, writer in held[free:] + again:
        writer.close()
    return out


def idle(host, seconds, path):
    # One keep-alive HTTPS connection: a request, then nothing sent either
    # way for seconds, then a second request on the same socket.
    out = {"first": None, "second": None, "same_socket": False}
    conn = http.client.HTTPSConnection(host, 443, timeout=10, context=context())
    try:
        conn.request("GET", path)
        response = conn.getresponse()
        response.read()
        out["first"] = response.status
        port = conn.sock.getsockname()[1]
        time.sleep(float(seconds))
        conn.request("GET", path)
        response = conn.getresponse()
        response.read()
        out["second"] = response.status
        out["same_socket"] = conn.sock is not None and conn.sock.getsockname()[1] == port
    except Exception as err:
        out["error"] = repr(err)
    finally:
        conn.close()
    return out


if mode == "banner":
    print(json.dumps(banner(*args)))
elif mode == "late-tls":
    print(json.dumps(late_tls(*args)))
elif mode == "hold":
    print(json.dumps(asyncio.run(hold(*args))))
elif mode == "joint":
    print(json.dumps(asyncio.run(joint(*args))))
elif mode == "idle":
    print(json.dumps(idle(*args)))
else:
    sys.exit(f"unknown mode {mode}")
PY

# WITHOUT_REDIRECT=1 on a reused cluster: no redirect left from an earlier run.
if [[ "$WITHOUT_REDIRECT" == 1 ]]; then
  k delete ciliumclusterwidenetworkpolicy sandbox-credential-broker-redirect --ignore-not-found >/dev/null
fi

# The repository's Envoy config and, unless WITHOUT_REDIRECT=1, its allow-all
# redirect to sandbox-tcp-443, the listener that reads nothing first
# (w8-routine/m987).
# REDIRECT_IGNORES_STAMP=1 drops the redirect's bex.co/sandbox-https
# expression, so it takes the stamped sandbox too (step 9 fails).
redirect_docs() {
  manifest_doc "$ROOT/deploy/gitops/base/sandbox-credential-broker.yaml" CiliumClusterwideEnvoyConfig sandbox-credential-broker
  if [[ "$WITHOUT_REDIRECT" == 1 ]]; then
    return
  fi
  if [[ "$REDIRECT_IGNORES_STAMP" == 1 ]]; then
    manifest_doc "$ROOT/deploy/gitops/base/sandbox-credential-broker.yaml" CiliumClusterwideNetworkPolicy sandbox-credential-broker-redirect \
      | python3 -I -c '
import re, sys
doc, n = re.subn(r"(?m)^      - key: bex\.co/sandbox-https\n(?:        .*\n)+", "", sys.stdin.read())
sys.exit("the redirect has no bex.co/sandbox-https expression to drop") if n != 1 else print(doc, end="")'
  else
    manifest_doc "$ROOT/deploy/gitops/base/sandbox-credential-broker.yaml" CiliumClusterwideNetworkPolicy sandbox-credential-broker-redirect
  fi
}

k delete namespace "$NS" --ignore-not-found --wait=true >/dev/null
{
  for name in sandbox-egress-default-deny sandbox-egress-allow-all sandbox-credential-broker-egress sandbox-credential-broker-gateway-ingress; do
    manifest_doc "$ROOT/deploy/gitops/base/tenant-node-egress.yaml" CiliumClusterwideNetworkPolicy "$name"
  done
  redirect_docs
  manifest_doc "$ROOT/deploy/gitops/base/bex-api-namespace-admission.yaml" ValidatingAdmissionPolicy bex-api-sandbox-egress
  manifest_doc "$ROOT/deploy/gitops/base/bex-api-namespace-admission.yaml" ValidatingAdmissionPolicyBinding bex-api-sandbox-egress
  cat <<YAML
---
apiVersion: v1
kind: Namespace
metadata: {name: bex-system}
---
apiVersion: v1
kind: Namespace
metadata:
  name: ${NS}
  labels:
    app.kubernetes.io/managed-by: bex-controlplane
    app.kubernetes.io/part-of: bex
    app.bex.co/regime: sandbox
    app.bex.co/workspace: ${WORKSPACE}
---
apiVersion: v1
kind: ServiceAccount
metadata: {name: bex-ssh-gateway, namespace: bex-system}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata: {name: sandbox-broker-matrix}
rules:
  - {apiGroups: [""], resources: [pods], verbs: [get, list]}
  - {apiGroups: [""], resources: [nodes], verbs: [list]}
  - {apiGroups: [cilium.io], resources: [ciliumnodes], verbs: [list]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRoleBinding
metadata: {name: sandbox-broker-matrix}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: ClusterRole, name: sandbox-broker-matrix}
subjects: [{kind: ServiceAccount, name: bex-ssh-gateway, namespace: bex-system}]
---
apiVersion: rbac.authorization.k8s.io/v1
kind: Role
metadata: {name: sandbox-broker-matrix-bex-api, namespace: ${NS}}
rules:
  - {apiGroups: [cilium.io], resources: [ciliumnetworkpolicies], verbs: [create, get, delete]}
---
apiVersion: rbac.authorization.k8s.io/v1
kind: RoleBinding
metadata: {name: sandbox-broker-matrix-bex-api, namespace: ${NS}}
roleRef: {apiGroup: rbac.authorization.k8s.io, kind: Role, name: sandbox-broker-matrix-bex-api}
subjects: [{kind: ServiceAccount, name: bex-api, namespace: bex-system}]
YAML
} | k apply -f - >/dev/null

k -n bex-system delete pod -l sandbox-broker-matrix --ignore-not-found --wait=true >/dev/null
k -n default delete pod -l sandbox-broker-matrix --ignore-not-found --wait=true >/dev/null
k -n bex-system delete secret broker-ca --ignore-not-found >/dev/null
k -n bex-system create secret generic broker-ca --from-file=ca.crt="$WORK/broker/ca.crt" --from-file=ca.key="$WORK/broker/ca.key" >/dev/null
k -n bex-system create configmap echo-ca --from-file=ca.crt="$WORK/echo/ca.crt" --dry-run=client -o yaml | k apply -f - >/dev/null
k -n bex-system create configmap broker-lookup --from-file=lookup.json="$WORK/lookup.json" --dry-run=client -o yaml | k apply -f - >/dev/null
k -n default delete secret echo-tls --ignore-not-found >/dev/null
k -n default create secret tls echo-tls --cert="$WORK/echo/tls.crt" --key="$WORK/echo/tls.key" >/dev/null
k -n "$NS" create configmap matrix-ca --from-file=bundle.pem="$WORK/bundle.pem" >/dev/null
k -n "$NS" create configmap matrix-client --from-file=client.py="$WORK/client.py" --from-file=probe.py="$WORK/probe.py" >/dev/null

# sandbox_pod <name> <sandbox id> <egress> [<bex.co/sandbox-https>]: a sandbox
# Pod in GROUP, labelled as bex-api's create labels it.
sandbox_pod() {
  cat <<YAML
---
apiVersion: v1
kind: Pod
metadata:
  name: $1
  namespace: ${NS}
  labels:
    sandbox-broker-matrix: client
    app.bex.co/regime: sandbox
    bex.co/egress: $3
    bex.co/sandbox-group: ${GROUP}
    bex.co/sandbox-id: $2
    bex.co/workspace: ${WORKSPACE}
YAML
  [[ -z "${4:-}" ]] || printf '    bex.co/sandbox-https: %s\n' "$4"
  cat <<YAML
spec:
  nodeName: ${SANDBOX_NODE}
  terminationGracePeriodSeconds: 0
  # As the BatchSandbox template sets it: musl takes the DNS filter's refusal
  # of a search-list candidate as the answer (ADR042, w8-routine/m152).
  dnsConfig:
    options: [{name: ndots, value: "1"}]
  containers:
    - name: client
      image: ${CLIENT_IMAGE}
      imagePullPolicy: IfNotPresent
      command: [sleep, infinity]
      volumeMounts:
        - {name: ca, mountPath: /ca}
        - {name: client, mountPath: /matrix}
  volumes:
    - {name: ca, configMap: {name: matrix-ca}}
    - {name: client, configMap: {name: matrix-client}}
YAML
}

# broker_pod <idle timeout>: the broker, its idle bound 0 for its default.
broker_pod() {
  cat <<YAML
---
apiVersion: v1
kind: Pod
metadata:
  name: broker
  namespace: bex-system
  labels: {sandbox-broker-matrix: broker, app.kubernetes.io/name: bex-ssh-gateway}
spec:
  serviceAccountName: bex-ssh-gateway
  nodeName: ${BROKER_NODE}
  containers:
    - name: broker
      image: ${BROKER_IMAGE}
      imagePullPolicy: IfNotPresent
      args:
        - -ca-cert=/broker-ca/ca.crt
        - -ca-key=/broker-ca/ca.key
        - -lookup-url=http://sandbox-broker-lookup.bex-system.svc:8091/internal/sandbox-broker/lookup
        - -namespaces=${NS}
        - -idle-timeout=$1
      env:
        - {name: MATRIX_LOOKUP_SECRET, value: matrix}
        # The broker's own connection to the credentialed host trusts the echo.
        - {name: SSL_CERT_FILE, value: /echo-ca/ca.crt}
      volumeMounts:
        - {name: broker-ca, mountPath: /broker-ca}
        - {name: echo-ca, mountPath: /echo-ca}
  volumes:
    - {name: broker-ca, secret: {secretName: broker-ca}}
    - {name: echo-ca, configMap: {name: echo-ca}}
YAML
}

broker_pod 0 | k apply -f - >/dev/null
k apply -f - >/dev/null <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: echo
  namespace: default
  labels: {sandbox-broker-matrix: echo}
spec:
  hostNetwork: true
  nodeName: ${CP}
  tolerations: [{operator: Exists}]
  containers:
    - name: echo
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: [https-echo, "${CRED_IP}:443,${PLAIN_IP}:443", /tls/tls.crt, /tls/tls.key]
      volumeMounts: [{name: tls, mountPath: /tls}]
    - name: banner
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: [banner, "${BANNER_IP}:443"]
    - name: banner-other
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: [banner, "${BANNER_IP}:${OTHER_PORT}"]
  volumes: [{name: tls, secret: {secretName: echo-tls}}]
---
apiVersion: v1
kind: Pod
metadata:
  name: lookup
  namespace: bex-system
  labels: {sandbox-broker-matrix: lookup}
spec:
  containers:
    - name: lookup
      image: ${FIXTURE_IMAGE}
      imagePullPolicy: IfNotPresent
      args: [lookup, ":8091", /lookup/lookup.json]
      volumeMounts: [{name: lookup, mountPath: /lookup}]
  volumes: [{name: lookup, configMap: {name: broker-lookup}}]
---
apiVersion: v1
kind: Service
metadata: {name: sandbox-broker-lookup, namespace: bex-system}
spec:
  selector: {sandbox-broker-matrix: lookup}
  ports: [{name: lookup, port: 8091}]
---
apiVersion: v1
kind: Service
metadata: {name: bex-ssh-gateway, namespace: bex-system}
spec:
  selector: {app.kubernetes.io/name: bex-ssh-gateway}
  ports:
    - {name: sbx-proxy, port: 8086}
    - {name: sbx-transparent, port: 8087}
    - {name: metrics, port: 9090}
YAML

# bex-api's own allow-list policy (sessionegress.RenderSandboxPolicy), created
# as bex-api so bex-api-sandbox-egress admits exactly its shape. A listener
# other than the broker's is refused; the admission policy may take a few
# seconds to load, so that refusal is awaited first. GOWORK=off as for the
# builds above: CI's Go is lego/backend/go.mod's, older than the workspace's.
render_allow_list() {
  (cd "$ROOT/lego/backend" && GOWORK=off go run ./cmd/sandbox-broker-matrix allow-list-policy "$NS" "$1" "$2" "$CRED_HOST")
}
render_allow_list "$SBX_FOREIGN" "$GROUP" \
  | python3 -I -c 'import json, sys; p = json.load(sys.stdin); p["spec"]["egress"][1]["toPorts"][0]["listener"]["name"] = "other"; print(json.dumps(p))' \
    >"$WORK/foreign.json"
refused=""
for _ in $(seq 1 30); do
  if ! out=$(k --as="$BEX_API" create -f "$WORK/foreign.json" 2>&1); then
    if grep -q "handed to no listener but the credential broker's" <<<"$out"; then
      refused=1
      break
    fi
  else
    k -n "$NS" delete -f "$WORK/foreign.json" --ignore-not-found >/dev/null
  fi
  sleep 1
done
[[ -n "$refused" ]] || fail "bex-api-sandbox-egress admitted an allow-list policy with another listener: ${out}"
printf 'ok: bex-api-sandbox-egress refuses a listener other than the broker'"'"'s\n'
list_group=$GROUP
[[ "$WITHOUT_REDIRECT" != 1 ]] || list_group=""
render_allow_list "$SBX_LIST" "$list_group" >"$WORK/allow-list.json"
k --as="$BEX_API" create -f "$WORK/allow-list.json" >/dev/null \
  || fail "bex-api-sandbox-egress refused bex-api's own allow-list policy"
printf 'ok: bex-api-sandbox-egress admits bex-api'"'"'s allow-list policy for a group sandbox\n'

{
  sandbox_pod sbx-all "$SBX_ALL" allow-all
  sandbox_pod sbx-list "$SBX_LIST" allow-list
  sandbox_pod sbx-deny "$SBX_DENY" deny-all
  sandbox_pod sbx-direct "$SBX_DIRECT" allow-all direct
} | k apply -f - >/dev/null
k -n "$NS" wait pod -l sandbox-broker-matrix=client --for=condition=Ready --timeout=3m >/dev/null
k -n bex-system wait pod -l sandbox-broker-matrix --for=condition=Ready --timeout=3m >/dev/null
k -n default wait pod/echo --for=condition=Ready --timeout=3m >/dev/null

INJECTED_HEADER="r['body']['headers'].get('${HEADER_NAME}') == ['${HEADER_SECRET}']"
NO_HEADER="r['status'] == 200 and '${HEADER_NAME}' not in r['body']['headers']"
BROKER_ISSUER="r['issuer'] == '${BROKER_CA_NAME}'"
ECHO_ISSUER="r['issuer'] == '${ECHO_CA_NAME}'"

# Step 2: an allow-all group sandbox, no proxy variables anywhere.
expect_until 60 "step 2: curl --noproxy '*' gets the header credential" \
  sbx-all curl "https://${CRED_HOST}/anything/h/1?x=1" "$INJECTED_HEADER"
expect_until 10 "step 2: curl --noproxy '*' gets the query credential beside its own query" \
  sbx-all curl "https://${CRED_HOST}/anything/q/1?x=1" \
  "'x=1' in r['body']['uri'] and '${QUERY_NAME}=${QUERY_SECRET}' in r['body']['uri']"
expect_until 10 "step 2: Python http.client gets the header credential over the Broker CA" \
  sbx-all python "https://${CRED_HOST}/anything/h/1?x=1" "$INJECTED_HEADER and $BROKER_ISSUER"
expect_until 10 "step 2: a host with no credential passes through with its own certificate" \
  sbx-all python "https://${PLAIN_HOST}/anything/h/1" "$NO_HEADER and $ECHO_ISSUER"
in_sandbox sbx-all curl -sS --noproxy '*' -k --max-time 8 -o /dev/null "https://${PLAIN_IP}/" \
  || fail "step 2: a connection with no SNI did not pass through"
printf 'ok: step 2: a connection with no SNI passes through\n'
GATEWAY_IP=$(k -n bex-system get service bex-ssh-gateway -o jsonpath='{.spec.clusterIP}')
expect_refused "step 2: the sandbox cannot open the transparent entry itself" sbx-all "http://${GATEWAY_IP}:8087/"

# Step 3: allow-list and deny-all keep their bounds.
expect_until 30 "step 3: an allow-list sandbox gets the credential on its listed host" \
  sbx-list python "https://${CRED_HOST}/anything/h/1" "$INJECTED_HEADER and $BROKER_ISSUER"
expect_refused "step 3: an allow-list sandbox cannot reach an unlisted host" sbx-list --cacert /ca/bundle.pem "https://${PLAIN_HOST}/"
expect_refused "step 3: an allow-list sandbox cannot connect without SNI" sbx-list -k "https://${CRED_IP}/"
expect_refused "step 3: a deny-all sandbox reaches nothing" sbx-deny --cacert /ca/bundle.pem "https://${CRED_HOST}/anything/h/1"

# Step 4: the requests came through the transparent entry. The gateway's
# ingress policy admits no scrape from the API server, so the metrics are read
# through a port-forward.
k -n bex-system port-forward pod/broker 19090:9090 >"$WORK/forward.log" 2>&1 &
FORWARD_PID=$!
metrics=""
for _ in $(seq 1 30); do
  metrics=$(curl -fsS --max-time 5 http://127.0.0.1:19090/metrics 2>/dev/null) && break
  sleep 1
done
kill "$FORWARD_PID" >/dev/null 2>&1 || true
FORWARD_PID=""
transparent=$(awk '/^bex_ssh_gateway_sandbox_broker_requests_total\{/ && /entry="transparent"/ { sum += $NF } END { print sum + 0 }' <<<"$metrics")
[[ "$transparent" -ge 5 ]] || fail "step 4: the broker counted ${transparent} transparent requests, want at least 5"
printf 'ok: step 4: the broker counted %s requests on its transparent entry\n' "$transparent"

# Step 5 (w8-routine/m987): port 443 passes a client that waits before it
# speaks, as any other port does. The old listener passed nothing once its
# 5-s wait for a ClientHello ran out.
expect_probe "step 5: a silent allow-all client hears a server that speaks first within 2 s" \
  sbx-all "r['banner'] == 'SSH-2.0-fixture\\r\\n' and r['seconds'] < 2" banner "$BANNER_IP" 5
expect_probe "step 5: TLS started 16 s after the connection passes through with the host's own certificate" \
  sbx-all "r['status'] == 200 and $ECHO_ISSUER" late-tls "$PLAIN_HOST" 16 /anything/h/1
expect_probe "step 5: TLS started 7 s after the connection gets the header credential" \
  sbx-all "$INJECTED_HEADER and $BROKER_ISSUER" late-tls "$CRED_HOST" 7 /anything/h/1
expect_probe "step 5: an allow-list sandbox's TLS started 7 s after the connection gets the credential" \
  sbx-list "$INJECTED_HEADER and $BROKER_ISSUER" late-tls "$CRED_HOST" 7 /anything/h/1
expect_probe "step 5: a silent allow-list client hears nothing from an unlisted address" \
  sbx-list "r['banner'] is None" banner "$BANNER_IP" 4

# Step 6 (w8-routine/m987): a sandbox holds Render's concurrent connections
# (render.com/docs/outbound-connections) on its port 443, and the next is
# refused. The old caps reset an allow-all sandbox's 129th on one replica.
expect_probe "step 6: an allow-all sandbox holds 4,096 connections and is refused the next" \
  sbx-all "r['held'] == 4096 and not r['extra']" hold "$BANNER_IP" 4096 banner
expect_probe "step 6: an allow-list sandbox holds 1,024 connections to its listed host and is refused the next" \
  sbx-list "r['held'] == 1024 and not r['extra']" hold "$CRED_HOST" 1024 tls

# Step 7 (w41/m10): one budget across a group sandbox's brokered 443 and its
# other ports, Render's 4,096 under allow-all (ADR022 § Outbound connection
# caps). The egress meter, built from the tree, runs on the sandbox node only
# from here on, so the broker's own caps of step 6 were shown without it. A
# reused cluster's meter and table from an earlier run go first.
k create namespace system --dry-run=client -o yaml | k apply -f - >/dev/null
k -n system delete daemonset egress-meter --ignore-not-found --wait=true >/dev/null
k -n system wait --for=delete pod -l app.bex.co/component=egress-meter --timeout=2m >/dev/null 2>&1 || true
docker exec "$SANDBOX_NODE" nft delete table inet bex_egress_conn_cap >/dev/null 2>&1 || true
k apply -k "$ROOT/lego/operator/config/egress-meter" >/dev/null
k -n system set image daemonset/egress-meter "egress-meter=${METER_IMAGE}" >/dev/null
k -n system patch daemonset egress-meter --type=strategic -p \
  "{\"spec\":{\"template\":{\"spec\":{\"nodeSelector\":{\"kubernetes.io/hostname\":\"${SANDBOX_NODE}\"}}}}}" >/dev/null
k -n system rollout status daemonset/egress-meter --timeout=3m >/dev/null
# groups4 is read whole, then grepped as a here-string: piped, grep -q exits at
# its match while docker exec still writes nft's closing braces, docker dies of
# SIGPIPE, and pipefail reads the listed sandbox as missing.
ALL_IP=$(k -n "$NS" get pod sbx-all -o jsonpath='{.status.podIP}')
groups=""
for _ in $(seq 1 60); do
  groups=$(docker exec "$SANDBOX_NODE" nft list set inet bex_egress_conn_cap groups4 2>/dev/null || true)
  grep -qwF "$ALL_IP" <<<"$groups" && break
  sleep 1
done
grep -qwF "$ALL_IP" <<<"$groups" \
  || fail "step 7: the egress meter never listed the group sandboxes: ${groups:-no groups4 set}"
# A sandbox stamped direct is not redirected, so Envoy holds none of its
# connections and its own cap counts them all (w8-routine/m989).
DIRECT_IP=$(k -n "$NS" get pod sbx-direct -o jsonpath='{.status.podIP}')
if grep -qwF "$DIRECT_IP" <<<"$groups"; then
  fail "step 7: the egress meter put the sandbox stamped direct (${DIRECT_IP}) in the joint budget"
fi
printf 'ok: step 7: the egress meter leaves the sandbox stamped direct out of the joint budget\n'

# joint_check <description> <check> <joint args...>: run the joint probe in
# sbx-all; while it holds the budget, another source on the sandbox node
# reaches the same server on both ports, so the server was not the bound.
joint_check() {
  local description=$1 check=$2 got pid
  shift 2
  in_sandbox sbx-all rm -f /tmp/joint-holding
  in_sandbox sbx-all python3 /matrix/probe.py joint "$BANNER_IP" "$@" >"$WORK/joint.json" 2>&1 &
  pid=$!
  for _ in $(seq 1 240); do
    in_sandbox sbx-all test -f /tmp/joint-holding 2>/dev/null && break
    sleep 1
  done
  for port in 443 "$OTHER_PORT"; do
    docker exec "$SANDBOX_NODE" timeout 5 bash -c "exec 3<>/dev/tcp/${BANNER_IP}/${port}; head -c 8 <&3" | grep -q '^SSH-2.0' \
      || fail "${description}: another source could not reach ${BANNER_IP}:${port} while the sandbox was at its budget"
  done
  wait "$pid" || true
  got=$(cat "$WORK/joint.json")
  if [[ "$(field "$got" "$check" 2>/dev/null)" != True ]]; then
    for set in groups4 joint4 opens4; do
      docker exec "$SANDBOX_NODE" nft list set inet bex_egress_conn_cap "$set" >&2 || true
    done
    k -n system logs daemonset/egress-meter --tail=20 >&2 || true
    fail "${description}: got ${got}"
  fi
  printf 'ok: %s (past 4,096: the burst %s, then %s and %s before a refusal, after reopening %s and %s; topped up %s)\n' "$description" \
    "$(field "$got" "r['passed']")" "$(field "$got" "r.get('next_first')")" "$(field "$got" "r.get('next_second')")" \
    "$(field "$got" "r.get('after_first')")" "$(field "$got" "r.get('after_second')")" "$(field "$got" "r['topped_up']")"
}
# Every count of connections past 4,096 is at most JOINT_SLACK; None means
# JOINT_SLACK opened and none was refused.
PAST="all(r[k] is not None for k in ('next_first', 'next_second', 'after_first', 'after_second'))"
AT_BUDGET="r['first'] == 2048 and r['second'] == 2048 and r['passed'] <= ${JOINT_SLACK} and ${PAST} and r['echo'] == 4096 and r['dns'] and r['reopened'] == 10"
joint_check "step 7: an allow-all group sandbox holding 2,048 brokered connections holds 2,048 on ${OTHER_PORT}, and is refused the next on either" \
  "$AT_BUDGET" 443 2048 "$OTHER_PORT" 2048 256 10 8 "$JOINT_SLACK"
joint_check "step 7: with ${OTHER_PORT} first, it holds 2,048 brokered beside them and is refused the next on either" \
  "$AT_BUDGET" "$OTHER_PORT" 2048 443 2048 256 10 8 "$JOINT_SLACK"
refused_joint=$(docker exec "$SANDBOX_NODE" nft list counter inet bex_egress_conn_cap refused_joint | awk '/packets/ { print $2 }')
[[ "${refused_joint:-0}" -gt 0 ]] || fail "step 7: the joint budget's counter refused nothing"
printf 'ok: step 7: the joint budget refused %s new-connection packets\n' "$refused_joint"

# Without the joint budget each leg keeps only its own cap: the other port
# opens 4,096 beside the 2,048 brokered, so the checks above fail without it.
k -n system set env daemonset/egress-meter BEX_EGRESS_JOINT_BUDGET=off >/dev/null
k -n system rollout status daemonset/egress-meter --timeout=3m >/dev/null
sleep 5
joint_check "step 7: with BEX_EGRESS_JOINT_BUDGET=off the same sandbox opens 4,096 on ${OTHER_PORT} beside its 2,048 brokered" \
  "r['first'] == 2048 and r['second'] == 4096 and r['passed'] == 0 and r['echo'] == 6144" 443 2048 "$OTHER_PORT" 4096 0 0 0 1

# Step 9 (w8-routine/m989): the sandbox stamped direct, started before its
# group's first credential, meets 443 as every other port, while step 2's
# sandbox in the same group meets the broker on the same probes. The broker
# restarts with a short idle bound first, so a quiet connection through it is
# cut within the probe's wait. Every check runs, and each failure is named:
# with REDIRECT_IGNORES_STAMP=1 the three of the stamped sandbox fail.
k -n bex-system delete pod broker --wait=true >/dev/null
broker_pod "$BROKER_IDLE" | k apply -f - >/dev/null
k -n bex-system wait pod/broker --for=condition=Ready --timeout=3m >/dev/null
expect_until 60 "step 9: step 2's sandbox still gets its credential from the restarted broker" \
  sbx-all python "https://${CRED_HOST}/anything/h/1" "$INJECTED_HEADER and $BROKER_ISSUER"
step9_failed=()
# step9 <description> <pod> <python check> <command...>: one check whose JSON
# or curl output the check reads (as r), recorded instead of ending the run.
step9() {
  local description=$1 pod=$2 check=$3 got
  shift 3
  got=$(in_sandbox "$pod" "$@" 2>"$WORK/step9.err" || true)
  if [[ "$(field "$got" "$check" 2>/dev/null)" == True ]]; then
    printf 'ok: step 9: %s\n' "$description"
  else
    printf 'not ok: step 9: %s: got %s %s\n' "$description" "$got" "$(cat "$WORK/step9.err")" >&2
    step9_failed+=("$description")
  fi
}
# The client tries each --resolve address in turn, the first with half of
# the connect timeout; curl prints its JSON write-out.
FALLBACK=(curl -sS --noproxy '*' --cacert /ca/bundle.pem --connect-timeout 4 --max-time 12 -o /dev/null
  -w '{"code": "%{http_code}", "ip": "%{remote_ip}"}' --resolve "${PLAIN_HOST}:443:${DEAD_IP},${PLAIN_IP}"
  "https://${PLAIN_HOST}/anything/h/1")
step9 "the stamped sandbox's connect to an address that never answers fails, and curl answers from the next" \
  sbx-direct "r['code'] == '200' and r['ip'] == '${PLAIN_IP}'" "${FALLBACK[@]}"
step9 "step 2's sandbox has the dead address's connect accepted by the redirect, so curl tries no other" \
  sbx-all "r['code'] != '200'" "${FALLBACK[@]}"
step9 "the stamped sandbox's connection quiet for ${IDLE_WAIT} s answers a second request" \
  sbx-direct "r['first'] == 200 and r['second'] == 200 and r['same_socket']" python3 /matrix/probe.py idle "$PLAIN_HOST" "$IDLE_WAIT" /anything/h/1
step9 "step 2's sandbox's connection quiet for ${IDLE_WAIT} s is cut at the broker's ${BROKER_IDLE} idle bound" \
  sbx-all "r['first'] == 200 and r['second'] is None" python3 /matrix/probe.py idle "$PLAIN_HOST" "$IDLE_WAIT" /anything/h/1
step9 "the stamped sandbox's request to the credentialed host gets no header and the host's own certificate" \
  sbx-direct "$NO_HEADER and $ECHO_ISSUER" python3 /matrix/client.py python "https://${CRED_HOST}/anything/h/1"
((${#step9_failed[@]} == 0)) || fail "step 9: ${#step9_failed[@]} check(s) failed: $(printf '%s; ' "${step9_failed[@]}")"

# Step 8: without the redirect, step 2's request goes straight to the host and
# gets no credential, so step 2 fails without it.
k delete ciliumclusterwidenetworkpolicy sandbox-credential-broker-redirect >/dev/null
expect_until 60 "step 8: without the redirect the same request gets no credential" \
  sbx-all python "https://${CRED_HOST}/anything/h/1?x=1" "$NO_HEADER and $ECHO_ISSUER"
printf 'PASS: a group sandbox'"'"'s client that ignores HTTPS_PROXY gets its credential through the transparent entry\n'
