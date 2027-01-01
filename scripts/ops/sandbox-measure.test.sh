#!/usr/bin/env bash
# Self-test for scripts/ops/lib/sandbox-measure.sh's pod CPU read (w22/024).
# sandbox-measure run 45146685744 (leg `usage`) stopped before its first check:
# it read the busy pod's counter from the node's cAdvisor half a second after
# the sandbox reported `running`, the node had no row for the pod yet, and the
# empty pipeline ended the leg. A stub kubectl stands in for the node and
# serves the pod's row only from a chosen read on.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

mkdir -p "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
# Stub kubectl: `get --raw …/metrics/cadvisor` answers another pod's rows, and
# this pod's from read number $ROW_FROM on. Reads are counted in $STATE/reads.
case " $* " in
  *"/proxy/metrics/cadvisor "*)
    n=$(($(cat "$STATE/reads" 2>/dev/null || echo 0) + 1))
    echo "$n" >"$STATE/reads"
    echo 'container_cpu_usage_seconds_total{container="",id="/kubepods.slice/other",name="",namespace="ws-sandbox",pod="other-0"} 7.5 1'
    echo 'container_spec_cpu_quota{container="",id="/kubepods.slice/new",name="",namespace="ws-sandbox",pod="new-0"} 100000 1'
    if [ "$n" -ge "$ROW_FROM" ]; then
      echo 'container_cpu_usage_seconds_total{container="",id="/kubepods.slice/new/pause",name="k8s_POD_new-0",namespace="ws-sandbox",pod="new-0"} 0.01 1'
      echo 'container_cpu_usage_seconds_total{container="",id="/kubepods.slice/new",name="",namespace="ws-sandbox",pod="new-0"} 0.947664 1'
    fi
    ;;
  *" port-forward pod/gone "*) echo 'error: pods "gone" not found' >&2; exit 1 ;;
  *" port-forward "*)
    # A bex-api pod's :8091: listens first, then says so, as kubectl does.
    echo "$$" >"$STATE/forward.pid"
    exec python3 -I -c '
import http.server, os
body = open(os.environ["METRICS"], "rb").read()
class Metrics(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.send_response(200 if self.path == "/metrics" else 404)
        self.end_headers()
        self.wfile.write(body if self.path == "/metrics" else b"")
    def log_message(self, *args):
        pass
server = http.server.HTTPServer(("127.0.0.1", 0), Metrics)
print(f"Forwarding from 127.0.0.1:{server.server_address[1]} -> 8091", flush=True)
server.serve_forever()
'
    ;;
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 1 ;;
esac
STUB
chmod +x "$tmp/bin/kubectl"

# run <row from> <snippet>: the snippet's output and exit status, with the
# library sourced as a leg sources it. Each run gets a state directory of its
# own: one named by $RANDOM was shared when two runs drew the same number, and
# the later run read the earlier one's reads (run 48797613049).
run() {
  local state
  state="$(mktemp -d "$tmp/state-$1-XXXXXX")"
  STATE="$state" ROW_FROM="$1" PATH="$tmp/bin:$PATH" KUBECONFIG=/dev/null \
    BEX_API_URL=http://127.0.0.1:9 BEX_WORKSPACE_A=ws BEX_WS_A_OWNER_TOKEN=t BEX_MEASURE_CADVISOR_PAUSE=0 \
    bash -c ". '$here/lib/sandbox-measure.sh'; $2" 2>"$state/stderr"
  echo "status=$? reads=$(cat "$state/reads" 2>/dev/null || echo 0)"
}
expect() {
  if [ "$2" = "$3" ]; then echo "ok: $1"; else
    echo "FAIL: $1"
    echo "  want: $3"
    echo "  got:  $2"
    fails=$((fails + 1))
  fi
}

expect "a pod whose row is there is read once" \
  "$(run 1 'echo "c0=$(pod_cpu_new new-0 node-a)"' | tr '\n' ' ')" "c0=0.947664 status=0 reads=1 "
expect "a new pod's row that appears on the third read is waited for (run 45146685744 stopped on the first)" \
  "$(run 3 'echo "c0=$(pod_cpu_new new-0 node-a)"' | tr '\n' ' ')" "c0=0.947664 status=0 reads=3 "
expect "a row that never appears reads empty after twelve tries, and the leg goes on to fail by name" \
  "$(run 99 'c0="$(pod_cpu_new new-0 node-a)"; [ -n "$c0" ] || fail "no pod-level CPU row"' 2>&1 | tr '\n' ' ')" "status=1 reads=12 "
expect "pod_cpu reads the pod cgroup's row, not the pause container's or another pod's" \
  "$(run 1 'echo "c=$(pod_cpu new-0 node-a) other=$(pod_cpu other-0 node-a)"' | tr '\n' ' ')" "c=0.947664 other=7.5 status=0 reads=2 "

# A 401 refreshes the owner's token from its client credentials, which curl reads
# on stdin.
expect "refresh_owner_token stores the new token and passes the client secret on stdin" \
  "$(run 1 'export BEX_HYDRA_PUBLIC_URL=http://hydra BEX_WS_A_OWNER_CLIENT_ID=owner BEX_WS_A_OWNER_CLIENT_SECRET=synthetic-secret
    curl() {
      echo "$*" >"$STATE/args"; cat >"$STATE/body"
      while [ "$1" != --output ]; do shift; done
      echo "{\"access_token\":\"new-token\"}" >"$2"; printf 200
    }
    refresh_owner_token </dev/null && cat "$fixture_dir/owner.curl" "$STATE/body"
    grep -q synthetic-secret "$STATE/args" && echo "secret in the arguments"
    grep -o "http://hydra.*token" "$STATE/args"' | tr '\n' ' ')" \
  'header = "Authorization: Bearer new-token" grant_type=client_credentials&client_id=owner&client_secret=synthetic-secret http://hydra/oauth2/token status=0 reads=0 '

# The cpu leg's runc reference pod (w22/019). Run 43696023922's pod named no
# securityContext and PodSecurity `restricted` refused it in opensandbox-system.
expect "the runc reference pod carries what PodSecurity restricted requires, the node's default runtime and the sandbox's CPU limit" \
  "$(run 1 'runc_reference_pod ref-1 node-a img:1 500m | jq -c "{
    restricted: (.spec.securityContext.runAsNonRoot == true and .spec.securityContext.runAsUser > 0
      and .spec.securityContext.seccompProfile.type == \"RuntimeDefault\"
      and all(.spec.containers[]; .securityContext.allowPrivilegeEscalation == false
        and .securityContext.capabilities.drop == [\"ALL\"] and (.securityContext.privileged // false) == false)),
    runtimeClass: (.spec.runtimeClassName // null), node: .spec.nodeName, image: .spec.containers[0].image,
    cpu: [.spec.containers[0].resources.requests.cpu, .spec.containers[0].resources.limits.cpu],
    token: .spec.automountServiceAccountToken}"' | tr '\n' ' ')" \
  '{"restricted":true,"runtimeClass":null,"node":"node-a","image":"img:1","cpu":["500m","500m"],"token":false} status=0 reads=0 '

# The loads' own reports, as a 6 s busy loop and a 4 s dd printed them in
# bash:5.3 (BusyBox dd) and debian:12-slim (GNU dd), 2026-11-24.
cat >"$tmp/busy.out" <<'OUT'
beat
beat
beat
loops 1636068
0m5.705s 0m0.014s
0m0.000s 0m0.000s
OUT
cat >"$tmp/dd-busybox.out" <<'OUT'
beat
beat
12059252+0 records in
12059251+0 records out
12059251 bytes (11.5MB) copied, 4.002210 seconds, 2.9MB/s
0m0.009s 0m0.005s
0m1.124s 0m3.376s
OUT
cat >"$tmp/dd-gnu.out" <<'OUT'
beat
beat
12082652+0 records in
12082652+0 records out
12082652 bytes (12 MB, 12 MiB) copied, 4.00194 s, 3.0 MB/s
0m0.006s 0m0.007s
0m1.139s 0m3.362s
OUT
printf 'beat\nbeat\n0m0.009s 0m0.005s\n0m1.1s 0m3.3s\n' >"$tmp/dd-silent.out"
expect "the busy loop's work is its loop count, and its CPU the shell's own times line" \
  "$(run 1 "echo \$(load_work busy <'$tmp/busy.out') \$(load_own_cpu busy <'$tmp/busy.out')" | tr '\n' ' ')" "1636068 5.719 status=0 reads=0 "
expect "dd's work is the byte count BusyBox prints on SIGUSR1, and its CPU the children's times line" \
  "$(run 1 "echo \$(load_work syscall <'$tmp/dd-busybox.out') \$(load_own_cpu syscall <'$tmp/dd-busybox.out')" | tr '\n' ' ')" "12059251 4.5 status=0 reads=0 "
expect "dd's work is the byte count GNU dd prints on SIGUSR1" \
  "$(run 1 "echo \$(load_work syscall <'$tmp/dd-gnu.out') \$(load_own_cpu syscall <'$tmp/dd-gnu.out')" | tr '\n' ' ')" "12082652 4.501 status=0 reads=0 "
expect "a dd that printed no count reports no work, so the leg fails by name instead of pricing zero bytes" \
  "$(run 1 "echo \"[\$(load_work syscall <'$tmp/dd-silent.out')]\"" | tr '\n' ' ')" "[] status=0 reads=0 "

# The rate leg's creates meet one bucket whichever bex-api replica serves them
# (w8/m579, w22/021), which the leg shows only when every replica admitted some:
# it reads each pod's own count of POST /v1/sandboxes before and after.
cat >"$tmp/metrics.txt" <<'METRICS'
# TYPE bex_api_http_requests_total counter
bex_api_http_requests_total{method="POST",route="POST /v1/sandboxes",status="201",surface="rest"} 13
bex_api_http_requests_total{method="POST",route="POST /v1/sandboxes",status="429",surface="rest"} 50
bex_api_http_requests_total{method="POST",route="POST /v1/sandboxes",status="404",surface="rest"} 2
bex_api_http_requests_total{method="POST",route="POST /v1/sandboxes/{id}/resume",status="429",surface="rest"} 1
bex_api_http_requests_total{method="POST",route="POST /v1/sandbox-groups",status="201",surface="rest"} 4
bex_api_http_requests_total{method="POST",route="POST /v1/sandboxes",status="201",surface="internal"} 9
bex_api_http_request_duration_seconds_count{method="POST",route="POST /v1/sandboxes",status="201",surface="rest"} 13
METRICS
expect "route_requests sums every status of the one route on the REST surface" \
  "$(run 1 "route_requests 'POST /v1/sandboxes' <'$tmp/metrics.txt'" | tr '\n' ' ')" "65 status=0 reads=0 "
expect "a pod that serves no such route has served 0" \
  "$(run 1 "route_requests 'POST /v1/sandboxes/{id}/exec' <'$tmp/metrics.txt'" | tr '\n' ' ')" "0 status=0 reads=0 "
expect "a pod that could not be read is unknown, not 0" \
  "$(run 1 "echo \"[\$(route_requests 'POST /v1/sandboxes' </dev/null)]\"" | tr '\n' ' ')" "[] status=0 reads=0 "
expect "api_pod_requests reads the pod's counter through a forward it ends before returning" \
  "$(run 1 "export METRICS='$tmp/metrics.txt'; n=\$(api_pod_requests api-0 'POST /v1/sandboxes'); pid=\$(cat \"\$STATE/forward.pid\"); sleep 0.2
    echo \"n=\$n forward=\$(kill -0 \"\$pid\" 2>/dev/null && echo running || echo ended)\"" | tr '\n' ' ')" "n=65 forward=ended status=0 reads=0 "
expect "a pod whose forward fails is unknown at once, not after the forward's 20 s" \
  "$(run 1 "s=\$SECONDS; n=\$(api_pod_requests gone 'POST /v1/sandboxes'); echo \"n=[\$n] waited=\$(((SECONDS - s) > 3 ? 1 : 0))\"" | tr '\n' ' ')" "n=[] waited=0 status=0 reads=0 "

# The rate leg's execs (w22/m623 t005). Waves of 20 that each waited for their
# slowest exec sent 600 in 88 s, every one answered (run 45408380111). Call 1
# here ends only once call 5 has started, which waves of 2 never allow.
cat >"$tmp/flight.sh" <<'FLIGHT'
flight_call() {
  mkdir "$FLIGHT/run-$1"
  [ "$(find "$FLIGHT" -maxdepth 1 -name 'run-*' | wc -l)" -le 2 ] || touch "$FLIGHT/over"
  touch "$FLIGHT/started-$1"
  if [ "$1" = 1 ]; then
    for _ in $(seq 1 50); do [ -e "$FLIGHT/started-5" ] && break; sleep 0.1; done
    if [ -e "$FLIGHT/started-5" ]; then touch "$FLIGHT/one-saw-five"; fi
  fi
  rmdir "$FLIGHT/run-$1"
}
flight_report() {
  echo "calls=$(find "$FLIGHT" -name 'started-*' | wc -l | tr -d ' ')" \
    "one-saw-five=$([ -e "$FLIGHT/one-saw-five" ] && echo yes || echo no)" \
    "over-two=$([ -e "$FLIGHT/over" ] && echo yes || echo no)"
}
FLIGHT
expect "in_flight starts the next call when one of the running ends, never more than its limit at once" \
  "$(run 1 "export FLIGHT='$tmp/flight'; mkdir -p \"\$FLIGHT\"; . '$tmp/flight.sh'; in_flight 5 2 flight_call; flight_report" | tr '\n' ' ')" \
  "calls=5 one-saw-five=yes over-two=no status=0 reads=0 "

# Every sandbox route the live legs and the isolation matrix call is one
# bex-api mounts (w22/m447). w4/m596 replaced bex's /pause with Render's
# /suspend, and the matrix went on calling /pause: two scheduled runs
# (45411453439, 46753963534) failed on its 404, not on any boundary.
unmounted="$(python3 -I - "$here/../../lego/backend/internal/sandbox" "$here"/verify-sandbox-isolation.sh \
  "$here"/../verify-sandbox-pause-resume-live.sh "$here"/measure-sandbox-*.sh "$here"/lib/sandbox-measure.sh <<'PY'
import pathlib, re, sys
verbs = r"(GET|POST|PUT|PATCH|DELETE)"
mounted = set()
for go in pathlib.Path(sys.argv[1]).glob("*.go"):
    if not go.name.endswith("_test.go"):
        for verb, path in re.findall(r'"' + verbs + r' (/v1/sandbox[^"]*)"', go.read_text()):
            mounted.add((verb, tuple(re.sub(r"\{[^}]*\}", "*", path).split("/"))))
def is_mounted(verb, segments):
    return any(v == verb and len(m) == len(segments) and all(a in ("*", b) for a, b in zip(m, segments)) for v, m in mounted)
for script in sys.argv[2:]:
    text = re.sub(r"\$\((?:[^()]|\([^()]*\))*\)", "*", pathlib.Path(script).read_text())
    text = re.sub(r"\$\{?\w+\}?", "*", text)
    for verb, path in re.findall(r"\b" + verbs + r' "(/v1/sandbox[^"?]*)', text):
        if not is_mounted(verb, tuple(path.split("/"))):
            print(f"{pathlib.Path(script).name}: {verb} {path}")
PY
)"
expect "every sandbox route the live scripts call is one bex-api mounts" "$unmounted" ""

# Every leg sandbox-measure.yml offers names a script that exists. The move to
# scripts/ops/ left it composing the old path, and a leg finds out only after it
# has created its production fixtures.
missing="$(python3 -I - "$here/../.." <<'PY'
import pathlib, re, sys
root = pathlib.Path(sys.argv[1])
text = (root / ".github/workflows/sandbox-measure.yml").read_text()
legs = re.search(r"^      leg:\n.*?^        options:\n((?:          - \S+\n)+)", text, re.M | re.S)
probe = re.search(r'BEX_VERIFY_PROBE="([^"]*\$\{BEX_MEASURE_LEG\}[^"]*)"', text)
if not legs or not probe:
    sys.exit("sandbox-measure.yml no longer lists its legs or composes BEX_VERIFY_PROBE as this test reads them")
for leg in re.findall(r"- (\S+)", legs[1]):
    path = probe[1].replace("${BEX_MEASURE_LEG}", leg)
    if not (root / path).is_file():
        print(path)
PY
)"
expect "every leg sandbox-measure.yml offers has its script" "$missing" ""

[ "$fails" = 0 ] || { echo "$fails case(s) failed"; exit 1; }
echo "all cases passed"
