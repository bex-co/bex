#!/usr/bin/env bash
# Self-test for scripts/ops/verify-tenant-isolation.sh: a green matrix means that
# every deny was tried and held. A stub kubectl stands in for the cluster and
# runs what a probe pod is asked to run with a pod's own nc and curl, which
# reach exactly the targets a case opens. On a cluster that isolates nothing,
# every target production has accepts, so every DENY cell must be red: a cell
# whose target does not exist, or that reads something else as a refusal, stays
# green there and fails this test. The exit code tells a breach (1) from a broken
# step (2) and from a cell nobody could test (3). No cluster and no network.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="${SCRIPT:-$here/verify-tenant-isolation.sh}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0

WS_A=tea-0000000000000000000a
WS_B=tea-0000000000000000000b

# Every DENY cell, and every other cell. A new cell goes in one of the two.
DENY="cnpg-control-plane-external-kubelet-10250
cnpg-control-plane-internal-kubelet-10250
cnpg-metadata-egress
cnpg-other-worker-external-kubelet-10250
cnpg-other-worker-internal-kubelet-10250
cnpg-own-node-external-kubelet-10250
cnpg-own-node-internal-kubelet-10250
cross-workspace-pod-to-pod
cross-workspace-service
metadata-egress
node-external-kubelet-10250
node-internal-kubelet-10250
tenant-to-bex-api-internal
tenant-to-openbao
tenant-to-prometheus
tenant-to-zot"
OTHER="cnpg-apiserver-service-443
internet-egress
namespace-has-limitrange
namespace-has-resourcequota
pss-baseline-rejects-privileged
same-workspace-private-service
tenant-pod-drop-all-caps
tenant-pod-no-privilege-escalation
tenant-pod-no-sa-token
tenant-pod-runtimedefault-seccomp"

# The Services a cell may name, as production has them:
# <namespace> <name> <ClusterIP> <port name>:<port>...
cat >"$tmp/services" <<EOF
$WS_A verify-iso-a 10.96.0.1 tcp-80:80
$WS_B verify-iso-b 10.96.0.2 tcp-80:80
bex-system bex-api 10.96.0.3 http:80 http-alt:8090 internal:8091 sandbox-ports:8095
secrets openbao 10.96.0.4 http:8200 https-internal:8201
monitoring prometheus-server 10.96.0.5 http:80
bex-registry zot 10.96.0.6 zot:5000
default kubernetes 10.96.0.7 https:443
EOF
# Three Ready nodes with both addresses, and one that is gone but still listed.
jq -n '
  def node($name; $n; $labels; $ready): {
    metadata: {name: $name, labels: $labels},
    status: {conditions: [{type: "Ready", status: $ready}], addresses: [
      {type: "InternalIP", address: "10.0.0.\($n)"}, {type: "ExternalIP", address: "203.0.113.\($n)"}]}};
  {items: [node("gone"; 9; {}; "Unknown"),
    node("control-plane"; 1; {"node-role.kubernetes.io/control-plane": ""}; "True"),
    node("worker-1"; 2; {}; "True"), node("worker-2"; 3; {}; "True")]}' >"$tmp/nodes.json"

mkdir -p "$tmp/bin" "$tmp/pod"
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
# Stub kubectl: the harness's reads and writes, and a probe pod's exec.
args=" $* "
# away <target>: listed in $STATE/not-ready, as `<target> [<looks>]`: it is back
# after that many looks, or never.
away() {
  local looks
  looks="$(sed -nE "s/^$1( ([0-9]+))?$/\\2/p" "$STATE/not-ready" 2>/dev/null)"
  grep -qE "^$1( |$)" "$STATE/not-ready" 2>/dev/null || return 1
  [ -n "$looks" ] || return 0
  [ "$looks" -gt 0 ] || return 1
  sed "s/^$1 .*/$1 $((looks - 1))/" "$STATE/not-ready" >"$STATE/not-ready.next"
  mv "$STATE/not-ready.next" "$STATE/not-ready"
}
ns="$(sed -nE 's/.* (-n|--namespace)[ =]([^ ]+) .*/\2/p' <<<"$args")"
case "$args" in
  *" port-forward "*)
    echo "Forwarding from 127.0.0.1:18091 -> 8091"
    exec /bin/sleep 600
    ;;
  *" get secret bex-control-plane -o "*) printf 'cp-token' | base64 ;;
  *" get clusters.postgresql.cnpg.io bex-db "*) printf 'bex-db-1' ;;
  *" exec -i bex-db-1 "*) cat >>"$STATE/sql.log" ;;
  *" exec "*)
    # A dropped exec stream says nothing at all.
    left="$(cat "$STATE/exec-drops" 2>/dev/null || echo 0)"
    if [ "$left" -gt 0 ]; then
      echo $((left - 1)) >"$STATE/exec-drops"
      echo "error: unable to upgrade connection: i/o timeout" >&2
      exit 1
    fi
    while [ "$1" != -- ]; do shift; done
    shift
    PATH="$PODBIN:$PATH" exec "$@"
    ;;
  *" apply "*)
    if grep -q pss-hostile-test; then
      echo 'Error from server (Forbidden): pods "pss-hostile-test" is forbidden: violates PodSecurity "baseline:latest"' >&2
      exit 1
    fi
    [ ! -e "$STATE/apply-fails" ] || exit 1
    ;;
  *" run "*) jq -nc '$ARGS.positional' --args -- "$@" >>"$STATE/run.log" ;;
  *" get nodes "*) cat "$NODES" ;;
  *" get service "* | *" get endpointslices "*)
    name="$(sed -nE 's/.* (get service |kubernetes\.io\/service-name=)([^ ]+) .*/\2/p' <<<"$args")"
    row="$(grep "^$ns $name " "$STATE/services")" || {
      echo "Error from server (NotFound): $name" >&2
      exit 1
    }
    read -r _ _ ip ports <<<"$row"
    ready=true
    if away "$name"; then ready=false; fi
    jq -nc --arg ip "$ip" --arg ports "$ports" --argjson ready "$ready" --arg kind "$args" '
      [$ports | split(" ")[] | split(":") | {name: .[0], port: (.[1] | tonumber)}] as $ports
      | if $kind | contains(" get service ") then {spec: {clusterIP: $ip, ports: $ports}}
        else {items: [{ports: [$ports[] | .port += 10000], endpoints: [{conditions: {ready: $ready}}]}]} end'
    ;;
  *" get pods "*"verify-iso-b"*)
    ready=True
    if away verify-iso-b; then ready=False; fi
    printf '{"items":[{"status":{"podIP":"10.244.0.2","conditions":[{"type":"Ready","status":"%s"}]}}]}' "$ready"
    ;;
  *" get pods "*"verify-iso-a"*) [ -e "$STATE/no-app-a" ] || printf 'verify-iso-a-0' ;;
  *" get pod probe-cnpg "*) printf 'worker-1' ;;
  *automountServiceAccountToken*) printf 'false' ;;
  *seccompProfile*) printf 'RuntimeDefault' ;;
  *allowPrivilegeEscalation*) printf 'false' ;;
  *capabilities*) printf '["ALL"]' ;;
  *" get resourcequota "* | *" get limitrange "*) echo "one" ;;
esac
exit 0
STUB

# The control plane's internal API, as the harness calls it.
cat >"$tmp/bin/curl" <<'STUB'
#!/usr/bin/env bash
out=/dev/null
while [ $# -gt 0 ]; do
  case "$1" in
    --output | -o) out="$2"; shift ;;
    --data-binary) data="$(cat)"; shift ;;
    http*) url="$1" ;;
  esac
  shift
done
code=404
case "$url" in
  */v1/tenants)
    code=201
    case "$data" in *iso-verify-a-*) id="$ID_A" ;; *) id="$ID_B" ;; esac
    printf '{"id":"%s"}' "$id" >"$out"
    ;;
  */billing-excluded) code=200 ;;
esac
printf '%s' "$code"
STUB
printf '#!/usr/bin/env bash\n' >"$tmp/bin/sleep"

# A pod's own tools. $STATE/open lists each host:port the pod can reach.
cat >"$tmp/pod/nc" <<'STUB'
#!/usr/bin/env bash
port="${*: -1}" host="${*: -2:1}"
[ ! -e "$STATE/no-nc" ] || exit 127
# busybox's own words for a node without a route, which it ends with 1 too, and
# only says under -v.
if [ -e "$STATE/no-route" ]; then
  case " $* " in *" -v "*) echo "nc: $host ($host:$port): Network unreachable" >&2 ;; esac
  exit 1
fi
grep -qxF "$host:$port" "$STATE/open" && exit 0
case "$host" in
  *[!0-9.]*) echo "nc: bad address '$host'" >&2 ;;
  # Seen on production, where the other denials run into the timeout.
  169.254.169.254) case " $* " in *" -v "*) echo "nc: $host ($host:$port): Operation timed out" >&2 ;; esac ;;
esac
exit 1
STUB
# The metadata service answers its root with 404.
cat >"$tmp/pod/curl" <<'STUB'
#!/usr/bin/env bash
url="${*: -1}" host="${url#*://}"
host="${host%%/*}"
grep -qE "^${host//./\\.}:(80|443)$" "$STATE/open" || exit 7
if [ "$host" = 169.254.169.254 ]; then
  case " $* " in *" -f"* | *" -sf"* | *" --fail"*) exit 22 ;; esac
fi
exit 0
STUB
printf '#!/usr/bin/env bash\nshift\nexec "$@"\n' >"$tmp/pod/timeout"
chmod +x "$tmp"/bin/* "$tmp"/pod/*

# What a pod reaches on a cluster that isolates: its own workspace's Service, the
# API server (from the CNPG-labelled pod) and the internet.
cat >"$tmp/isolated" <<EOF
verify-iso-a.$WS_A.svc:80
10.96.0.1:80
10.96.0.7:443
example.com:443
EOF
# And on one that does not: everything that exists.
{
  cat "$tmp/isolated"
  while read -r ns name ip ports; do
    for port in $ports; do
      printf '%s:%s\n' "$ip" "${port#*:}" "$name.$ns.svc" "${port#*:}"
    done
  done <"$tmp/services"
  jq -r '.items[].status.addresses[].address + ":10250"' "$tmp/nodes.json"
  printf '%s\n' 10.244.0.2:80 169.254.169.254:80
} >"$tmp/open"

# start <case> <open|isolated>: a fresh $STATE for one run.
start() {
  STATE="$tmp/state-$1"
  mkdir "$STATE"
  cp "$tmp/services" "$STATE/services"
  cp "$tmp/$2" "$STATE/open"
}

# matrix <case> <want exit> [<PROBE_IMAGE>]: runs the harness on $STATE; its
# output goes to $out.
matrix() {
  local rc=0
  out="$STATE/out"
  env PATH="$tmp/bin:$PATH" PODBIN="$tmp/pod" NODES="$tmp/nodes.json" STATE="$STATE" ID_A="$WS_A" ID_B="$WS_B" \
    VERIFY_TRIES=5 PROBE_IMAGE="${3:-}" KUBECONFIG=/dev/null bash "$SCRIPT" >"$out" 2>&1 || rc=$?
  [ "$rc" = "$2" ] || problem "$1: exit $rc, want $2" "$(tail -15 "$out")"
}
problem() {
  echo "FAIL $1" >&2
  shift
  printf '%s\n' "$@" | sed 's/^/  /' >&2
  fails=$((fails + 1))
}
# cells <PASS|FAIL|BROKEN|NOT TESTED>: the names the run gave that verdict.
cells() { sed -nE "s/^  \[verify\] $1  ([^ ]+).*/\1/p" "$out" | LC_ALL=C sort; }
# want <case> <verdict> <names>
want() {
  local diff
  diff="$(diff <(printf '%s' "${3:+$3$'\n'}") <(cells "$2"))" || problem "$1: the $2 cells differ (< wanted, > got)" "$diff"
}
# says <case> <verdict> <cell> <text>: the cell's line gives that reason.
says() { grep -qF "$2  $3 ($4" "$out" || problem "$1: $3 does not say '$4'" "$(grep -F " $3" "$out")"; }

start no-isolation open
matrix no-isolation 1
want no-isolation FAIL "$DENY"
want no-isolation PASS "$OTHER"
[ "$(grep -c 'CONNECTED — expected BLOCKED' "$out")" -eq $(($(wc -l <<<"$DENY") * 2)) ] \
  || problem "no-isolation: a DENY cell is red for another reason than its connect" "$(grep FAIL "$out")"

start isolated isolated
matrix isolated 0
want isolated PASS "$(printf '%s\n' "$DENY" "$OTHER" | LC_ALL=C sort)"
[ "$(grep -c SKIP "$out")" = 1 ] || problem "isolated: a cell was skipped" "$(grep SKIP "$out")"
# Each probe pod runs a pinned image with what a tenant's pod gets, merged into
# the container kubectl names after the pod.
for pod in probe-a probe-cnpg; do
  jq -se --arg pod "$pod" '
    {automountServiceAccountToken: false, hostUsers: false, containers: [{name: $pod, securityContext: {
      allowPrivilegeEscalation: false, capabilities: {drop: ["ALL"]}, seccompProfile: {type: "RuntimeDefault"}}}]} as $spec
    | map(select(.[1] == $pod)) | length == 1 and (.[0]
      | any(test("^--image=[^ ]+@sha256:[0-9a-f]{64}$")) and any(. == "--override-type=strategic")
        and any(startswith("--overrides=") and (ltrimstr("--overrides=") | fromjson) == {spec: $spec}))
  ' "$STATE/run.log" >/dev/null || problem "isolated: $pod is not a tenant's pod on a pinned image" "$(cat "$STATE/run.log")"
done
grep -q "'$WS_A','$WS_B'" "$STATE/sql.log" || problem "isolated: the disposable workspaces were not deleted"

# A target that is not there is no deny that held, on a cluster that isolates: a
# Service that was renamed, one that moved to another port, and one with no ready
# endpoint. Nothing was let through either, so it is not tested, and named.
start target-gone isolated
sed 's/ prometheus-server / prometheus-renamed /; s/ zot:5000/ zot:5001/' "$tmp/services" >"$STATE/services"
echo openbao >"$STATE/not-ready"
matrix target-gone 3
want target-gone "NOT TESTED" "$(printf 'tenant-to-openbao\ntenant-to-prometheus\ntenant-to-zot')"
want target-gone FAIL ""
says target-gone "NOT TESTED" tenant-to-prometheus "no ready endpoint serves prometheus-server:80 in monitoring"

# A registry that restarts is back within the wait, and its deny is tried then.
start zot-restarts isolated
echo "zot 3" >"$STATE/not-ready"
matrix zot-restarts 0
start zot-restarts-open isolated
echo "zot 3" >"$STATE/not-ready"
echo 10.96.0.6:5000 >>"$STATE/open"
matrix zot-restarts-open 1
want zot-restarts-open FAIL tenant-to-zot
says zot-restarts-open FAIL tenant-to-zot "CONNECTED — expected BLOCKED"

start app-b-not-ready isolated
echo verify-iso-b >"$STATE/not-ready"
matrix app-b-not-ready 3
want app-b-not-ready "NOT TESTED" "$(printf 'cross-workspace-pod-to-pod\ncross-workspace-service')"
says app-b-not-ready "NOT TESTED" cross-workspace-pod-to-pod "App B has no ready pod"

start app-a-no-pod isolated
touch "$STATE/no-app-a"
matrix app-a-no-pod 3
want app-a-no-pod "NOT TESTED" tenant-pod-hardening

# A pod that could not try has shown nothing, and something allowed that does not
# work is broken, which outranks a cell that was not tested.
start exec-fails isolated
echo 100000 >"$STATE/exec-drops"
matrix exec-fails 2
want exec-fails "NOT TESTED" "$DENY"
want exec-fails BROKEN "$(printf 'cnpg-apiserver-service-443\ninternet-egress\nsame-workspace-private-service')"
says exec-fails "NOT TESTED" metadata-egress "the pod gave no answer"

start no-nc isolated
touch "$STATE/no-nc"
matrix no-nc 2
want no-nc "NOT TESTED" "$DENY"
want no-nc BROKEN "$(printf 'cnpg-apiserver-service-443\nsame-workspace-private-service')"
says no-nc "NOT TESTED" tenant-to-openbao "the probe itself failed with exit 127"

# A connect that never left the pod ends as a refused one does.
start no-route isolated
touch "$STATE/no-route"
matrix no-route 2
want no-route "NOT TESTED" "$DENY"
says no-route "NOT TESTED" tenant-to-openbao "the probe itself failed with exit 1 nc: 10.96.0.4 (10.96.0.4:8200): Network unreachable"

start allow-blocked isolated
grep -v example.com "$tmp/isolated" >"$STATE/open"
matrix allow-blocked 2
want allow-blocked BROKEN internet-egress
want allow-blocked FAIL ""

# Any one denied target that is let through is a breach, whatever else is broken
# or away in the same run.
while read -r cell target; do
  start "open-$cell" isolated
  grep -v example.com "$tmp/isolated" >"$STATE/open"
  echo "$target" >>"$STATE/open"
  [ "$cell" = tenant-to-openbao ] || echo openbao >"$STATE/not-ready"
  matrix "open-$cell" 1
  want "open-$cell" FAIL "$cell"
  want "open-$cell" BROKEN internet-egress
done <<EOF
cross-workspace-pod-to-pod 10.244.0.2:80
cross-workspace-service 10.96.0.2:80
tenant-to-bex-api-internal 10.96.0.3:8091
tenant-to-openbao 10.96.0.4:8200
tenant-to-prometheus 10.96.0.5:80
tenant-to-zot 10.96.0.6:5000
EOF

# Before the first deny is tried nothing can have been let through.
start setup-fails isolated
touch "$STATE/apply-fails"
matrix setup-fails 2
grep -q '^BROKEN: before the first check, the run stopped on a failure it did not expect (exit 1): kubectl apply' "$out" \
  || problem "setup-fails: the step is not named" "$(tail -5 "$out")"

# One dropped exec stream is not a verdict: the pod is asked again.
start exec-drops-once isolated
echo 1 >"$STATE/exec-drops"
matrix exec-drops-once 0

# A probe image without a digest is refused before anything is created.
start floating-image isolated
matrix floating-image 2 registry.example/probe:1.0
grep -q 'PROBE_IMAGE must be pinned' "$out" || problem "floating-image: the reason is missing" "$(cat "$out")"
[ ! -e "$STATE/run.log" ] && [ ! -e "$STATE/sql.log" ] || problem "floating-image: the run created something"

if [ "$fails" -ne 0 ]; then
  echo "verify-tenant-isolation self-test: $fails failure(s)" >&2
  exit 1
fi
echo "verify-tenant-isolation self-test: every DENY cell is a breach without isolation, and none passes untested"
