#!/usr/bin/env bash
# Runs bex-image-proxy-activate.sh, as the tenant KubeadmConfigTemplates in
# infra/clusterapi/overlays/hetzner-caph/cluster.yaml carry it, against stub
# curl, systemctl, ctr and kubectl (w41/m15).
#
# Once containerd restarts with the proxy, the script has containerd pull
# through it and writes the Node condition BexImagePullReady with the
# kubelet's credentials. The tenant pools' joined MachineHealthChecks count
# five minutes from the condition's lastTransitionTime, so a False written
# again, by a retry or by the run after the remediation's reboot, must keep the
# time it first went False, or the node would be rebooted forever and never
# replaced. scripts/clusterapi-validate.sh pins the script's pieces; this runs
# them.
set -euo pipefail

here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/.." && pwd)"
OVERLAY="${OVERLAY_FILE:-$root/infra/clusterapi/overlays/hetzner-caph/cluster.yaml}"
command -v yq >/dev/null || { echo "image-proxy-activate.test: yq v4 is required" >&2; exit 2; }

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

# The script, with its /run drop-in directory moved into the fixture.
yq -N 'select(.kind == "KubeadmConfigTemplate" and .metadata.name == "bex-tenant-0") | .spec.template.spec.files[]
  | select(.path == "/usr/local/sbin/bex-image-proxy-activate.sh") | .content' "$OVERLAY" \
  | sed "s#/run/systemd/system/containerd.service.d#$tmp/run#g" >"$tmp/activate.sh"
grep -q 'BexImagePullReady' "$tmp/activate.sh" || { echo "FAIL: no activator with BexImagePullReady in $OVERLAY" >&2; exit 1; }

mkdir -p "$tmp/bin"
# Every stub appends its argv to calls.log, so the order and the flags show.
cat >"$tmp/bin/countdown" <<'SH'
#!/usr/bin/env bash
# countdown <file>: succeeds, and counts down, while $STATE/<file> is above 0.
n="$(cat "$STATE/$1" 2>/dev/null || echo 0)"
[ "$n" -gt 0 ] || exit 1
echo $((n - 1)) >"$STATE/$1"
SH
cat >"$tmp/bin/sleep" <<'SH'
#!/usr/bin/env bash
echo "sleep $*" >>"$STATE/calls.log"
SH
cat >"$tmp/bin/timeout" <<'SH'
#!/usr/bin/env bash
echo "timeout $1" >>"$STATE/calls.log"
shift
exec "$@"
SH
cat >"$tmp/bin/systemctl" <<'SH'
#!/usr/bin/env bash
echo "systemctl $*" >>"$STATE/calls.log"
if [ "$1" = show ]; then
  echo 'Environment=HTTPS_PROXY=http://127.0.0.1:30501 NO_PROXY=127.0.0.1'
fi
SH
# ctr: `images pull` fails while $STATE/pull-fails counts down, with an error
# that carries quotes, a backslash and a newline, as containerd's do.
cat >"$tmp/bin/ctr" <<'SH'
#!/usr/bin/env bash
echo "ctr $*" >>"$STATE/calls.log"
case " $* " in
  *" version "*) exit 0 ;;
  *" images pull "*)
    if countdown pull-fails; then
      printf 'registry.k8s.io/pause:3.10.2: resolving\nctr: failed to resolve "registry.k8s.io/pause:3.10.2": \\ proxyconnect tcp: dial tcp 127.0.0.1:30501: i/o timeout\n' >&2
      exit 1
    fi
    echo "Completed pull from OCI Registry (registry.k8s.io/pause:3.10.2)"
    ;;
  *) exit 64 ;;
esac
SH
# kubectl: whoami fails while $STATE/whoami-fails counts down; the Node's
# BexImagePullReady status is $STATE/status.
cat >"$tmp/bin/kubectl" <<'SH'
#!/usr/bin/env bash
echo "kubectl $*" >>"$STATE/calls.log"
args=" $* "
case "$args" in
  *" --kubeconfig /etc/kubernetes/kubelet.conf "*) ;;
  *) echo "not the kubelet's credentials" >&2; exit 65 ;;
esac
case "$args" in
  *" auth whoami "*)
    if countdown whoami-fails; then echo "Unable to connect to the server" >&2; exit 1; fi
    printf 'system:node:node-a'
    ;;
  *" config view --raw -o jsonpath={.clusters[0].cluster.server} "*) printf 'https://api.test:443' ;;
  *" config view --raw -o jsonpath={.users[0].user.client-certificate} "* | *" config view --raw -o jsonpath={.users[0].user.client-key} "*)
    printf '/var/lib/kubelet/pki/kubelet-client-current.pem' ;;
  *" get node node-a "*) cat "$STATE/status" 2>/dev/null || true ;;
  *) exit 64 ;;
esac
SH
# curl: the readyz poll answers; a PATCH of the Node's status with the
# kubelet's client certificate is the condition write. It fails while
# $STATE/patch-fails counts down, and refuses a body that is not JSON, as the
# API server does; each accepted body is appended to $STATE/patches and sets
# $STATE/status and, with a transition time, $STATE/since.
cat >"$tmp/bin/curl" <<'SH'
#!/usr/bin/env bash
echo "curl $*" >>"$STATE/calls.log"
args=" $* "
case "$args" in *" -X PATCH "*) ;; *) exit 0 ;; esac
case "$args" in
  *" --cacert /etc/kubernetes/pki/ca.crt --cert /var/lib/kubelet/pki/kubelet-client-current.pem --key /var/lib/kubelet/pki/kubelet-client-current.pem "*) ;;
  *) echo "curl: not the kubelet's client certificate" >&2; exit 65 ;;
esac
case "$args" in
  *" -H Content-Type: application/strategic-merge-patch+json "*" https://api.test:443/api/v1/nodes/node-a/status ") ;;
  *) echo "curl: not a strategic merge patch of node-a's status" >&2; exit 66 ;;
esac
if countdown patch-fails; then echo "curl: (7) Failed to connect" >&2; exit 7; fi
body=""
while [ $# -gt 0 ]; do
  if [ "$1" = --data ]; then body="$2"; fi
  shift
done
python3 -c '
import json, sys
c = json.loads(sys.argv[1])["status"]["conditions"][0]
assert c["type"] == "BexImagePullReady", c
open(sys.argv[2] + "/status", "w").write(c["status"])
if "lastTransitionTime" in c:
    open(sys.argv[2] + "/since", "w").write(c["lastTransitionTime"])
' "$body" "$STATE" 2>/dev/null || { echo "curl: (22) 400 Bad Request" >&2; exit 22; }
printf '%s\n' "$body" >>"$STATE/patches"
SH
chmod +x "$tmp/bin/"*

# state <case> — a fresh state dir; the case sets its counters before it runs.
state() {
  STATE="$tmp/$1"
  rm -rf "$STATE"
  mkdir -p "$STATE"
  export STATE
}
# run — the script in the background, ended after 60 s should it never stop.
run() {
  local pid i
  PATH="$tmp/bin:$PATH" bash "$tmp/activate.sh" >"$STATE/out.log" 2>&1 &
  pid=$!
  for ((i = 0; i < 600; i++)); do
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.1
  done
  if kill -0 "$pid" 2>/dev/null; then
    kill "$pid"
    wait "$pid" 2>/dev/null || true
    echo "still running after 60 s" >>"$STATE/out.log"
    return 124
  fi
  wait "$pid"
}
check() { # desc got want
  if [ "$2" = "$3" ]; then
    echo "ok: $1"
  else
    printf 'FAIL: %s\n  got:  %s\n  want: %s\n' "$1" "$2" "$3" >&2
    fails=$((fails + 1))
  fi
}
# patches — one line per patch: status reason, and "since" when it set
# lastTransitionTime.
patches() {
  [ -s "$STATE/patches" ] || return 0
  python3 -c '
import json, sys
for line in open(sys.argv[1]):
    c = json.loads(line)["status"]["conditions"][0]
    print(c["status"], c["reason"], "since" if "lastTransitionTime" in c else "kept")
' "$STATE/patches" | paste -sd ';' -
}

# 1. A node that pulls: containerd pulls once, after its restart, and the
# condition goes True with a transition time.
state healthy
if run; then check "healthy: the script ends" 0 0; else check "healthy: the script ends ($(tail -3 "$STATE/out.log"))" 1 0; fi
check "healthy: one patch, True" "$(patches)" "True PulledThroughProxy since"
check "healthy: containerd's daemon pulls, bounded" \
  "$(grep -A1 '^timeout' "$STATE/calls.log" | paste -sd ' ' -)" \
  "timeout 90 ctr --address /run/containerd/containerd.sock --namespace k8s.io images pull registry.k8s.io/pause:3.10.2"
restarted="$(grep -n '^systemctl restart containerd$' "$STATE/calls.log" | cut -d: -f1)"
pulled="$(grep -n ' images pull registry' "$STATE/calls.log" | cut -d: -f1)"
check "healthy: containerd restarts with the proxy before the pull" \
  "$([ -n "$restarted" ] && [ -n "$pulled" ] && [ "$restarted" -lt "$pulled" ] && echo yes)" yes

# 2. A node whose pulls fail twice: False once with a transition time, False
# again keeping it, then True.
state refused
echo 2 >"$STATE/pull-fails"
run || true
check "refused: False, False kept, then True" "$(patches)" \
  "False ProxyPullFailed since;False ProxyPullFailed kept;True PulledThroughProxy since"
msg="$(head -1 "$STATE/patches" | python3 -c 'import json,sys; print(json.load(sys.stdin)["status"]["conditions"][0]["message"])')"
case "$msg" in
  "containerd could not pull registry.k8s.io/pause:3.10.2 through http://127.0.0.1:30501: "*"proxyconnect tcp: dial tcp 127.0.0.1:30501: i/o timeout")
    check "refused: the message ends with containerd's error" ok ok ;;
  *) check "refused: the message ends with containerd's error" "$msg" "…proxyconnect tcp: dial tcp 127.0.0.1:30501: i/o timeout" ;;
esac
case "$msg" in
  *'"'* | *'\'*) check "refused: the message has no quote or backslash" "$msg" "no quote or backslash" ;;
  *) check "refused: the message has no quote or backslash" ok ok ;;
esac

# 3. The run after the remediation's reboot finds the node False already: a
# failure keeps the old transition time, so the check's five minutes still
# count from the first failure.
state rebooted
printf False >"$STATE/status"
printf 2026-12-25T08:16:00Z >"$STATE/since"
echo 4 >"$STATE/pull-fails"
echo 1 >"$STATE/patch-fails"
run || true
check "rebooted: a failed write, three Falses that keep the time, then True" "$(patches)" \
  "False ProxyPullFailed kept;False ProxyPullFailed kept;False ProxyPullFailed kept;True PulledThroughProxy since"

# 4. The API server is unreachable at first: whoami and the True patch are
# retried until they answer.
state api-down
echo 2 >"$STATE/whoami-fails"
echo 1 >"$STATE/patch-fails"
if run; then check "api-down: the script ends" 0 0; else check "api-down: the script ends" 1 0; fi
check "api-down: True once the patch goes through" "$(patches)" "True PulledThroughProxy since"
check "api-down: whoami asked three times" "$(grep -c 'auth whoami' "$STATE/calls.log")" 3

if [ "$fails" -ne 0 ]; then
  echo "image-proxy-activate.test: $fails failure(s)" >&2
  exit 1
fi
echo "image-proxy-activate.test: ok"
