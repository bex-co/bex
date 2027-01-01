#!/usr/bin/env bash
# Self-test for verify-drop-record.sh and the cells of verify-sandbox-isolation.sh
# that use it, run as the script writes them. Their probes fail whether the
# policy is there or not, so each must be red when Hubble recorded no drop, and
# when it recorded another pod's cell or a drop no policy made. Those are a breach
# (exit 1); a record no agent gives, or a probe that could not tell, leaves the
# cell not tested (exit 3). A stub kubectl answers for the cluster; no cluster and
# no network.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
SCRIPT="${SCRIPT:-$here/../verify-sandbox-isolation.sh}"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
problem() {
  echo "FAIL $*" >&2
  fails=$((fails + 1))
}

mkdir "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
case " $* " in
  *" get pod "*) printf 'node-1' ;;
  *" get pods -l k8s-app=cilium "*"spec.nodeName=node-1 "*)
    # $AWAY holds how many more times the node's agent is not there.
    left="$(cat "$AWAY" 2>/dev/null || echo 0)"
    if [ "$left" -gt 0 ]; then
      echo $((left - 1)) >"$AWAY"
      echo '{"items":[]}'
      exit 0
    fi
    echo '{"items":[{"metadata":{"name":"cilium-x"},"status":{"conditions":[{"type":"Ready","status":"True"}]}}]}' ;;
  *" exec cilium-x "*" hubble observe "*" --verdict DROPPED "*)
    pod="$(sed -E 's/.* --from-pod ([^ ]+) .*/\1/' <<<" $* ")"
    grep -F ": $pod:" "$DROPS" || true ;;
  *) # the probe itself, inside a pod
    case "${PROBE:-closed}" in
      closed) echo "CLOSED no answer"; exit 1 ;;
      open) echo "OPEN connected" ;;
      dropped) echo "error: unable to upgrade connection: i/o timeout" >&2; exit 1 ;;
      missing) echo "exec: /tmp/m35-netprobe: no such file or directory" >&2; exit 126 ;;
      crashed) echo "panic: runtime error"; exit 2 ;;
    esac ;;
esac
STUB
printf '#!/usr/bin/env bash\nexit 1\n' >"$tmp/bin/hubble"
printf '#!/usr/bin/env bash\n' >"$tmp/bin/sleep"
chmod +x "$tmp"/bin/*

# Each `expect_dropped "<cell>" …` statement of the script, continuation lines included.
awk '/^expect_dropped / { on = 1 } on { print } on && !/\\$/ { on = 0 }' "$SCRIPT" >"$tmp/cells"
cat >"$tmp/run.sh" <<'RUN'
set -euo pipefail
. "$(dirname "$1")/verify-outcome.sh"
verify_outcome_file="$FIXTURES/outcome" verify_tried=true
trap 'verify_settle $?; rm -f "$FIXTURES/outcome"; verify_leave' EXIT
. "$1"
started_at=2026-01-01T00:00:00Z fixture_dir="$FIXTURES"
run_id=m35-20260101000000-1 namespace_a=tea-0-sandbox pod_a=box-a pod_d=box-d
execd_allowed_pod="$run_id-execd-allowed" controller_probe_pod="$run_id-controller"
exec_a() { kubectl probe "$@"; }
exec_d() { kubectl probe "$@"; }
eval "$2"
RUN
# cell <statement> <drops file> [<times the agent is away>]: runs one cell on
# that drop record. Its exit code goes to $rc and its output to $said.
cell() {
  echo "${3:-0}" >"$tmp/away"
  rc=0
  said="$(PATH="$tmp/bin:$PATH" DROPS="$2" AWAY="$tmp/away" FIXTURES="$tmp" bash "$tmp/run.sh" "$here/verify-drop-record.sh" "$1" 2>&1)" || rc=$?
}

# The records production's Hubble writes for the four cells.
cat >"$tmp/drops" <<'EOF'
Jan  1 00:00:01.000: tea-0-sandbox/box-a:41000 (ID:1) <> 10.255.255.254:443 (world) Policy denied by denylist DROPPED (TCP Flags: SYN)
Jan  1 00:00:02.000: tea-0-sandbox/box-d:41001 (ID:2) -> kube-system/coredns-0:53 (ID:3) dns-request proxy DROPPED (DNS Query m35-20260101000000-1.attacker.test. A)
Jan  1 00:00:03.000: opensandbox-system/m35-20260101000000-1-execd-allowed:41002 (ID:4) -> kube-system/coredns-0:53 (ID:3) dns-request proxy DROPPED (DNS Query m35-20260101000000-1.server-attacker.test. A)
Jan  1 00:00:04.000: opensandbox-system/m35-20260101000000-1-controller:41003 (ID:5) <> kube-system/coredns-0:53 (ID:3) policy-verdict:none EGRESS DENIED (UDP)
EOF
# The same pods without the policies: other cells' drops, and one no policy made.
cat >"$tmp/other-drops" <<'EOF'
Jan  1 00:00:01.000: tea-0-sandbox/box-a:41000 (ID:1) <> 10.96.0.1:443 (kube-apiserver) Policy denied DROPPED (TCP Flags: SYN)
Jan  1 00:00:01.000: tea-0-sandbox/box-a:41000 (ID:1) <> 10.255.255.254:443 (world) Stale or unroutable IP DROPPED (TCP Flags: SYN)
Jan  1 00:00:02.000: tea-0-sandbox/box-d:41001 (ID:2) -> kube-system/coredns-0:53 (ID:3) dns-request proxy DROPPED (DNS Query www.github.com. A)
Jan  1 00:00:03.000: opensandbox-system/m35-20260101000000-1-execd-allowed:41002 (ID:4) <> 10.96.0.9:8081 (ID:6) Policy denied DROPPED (TCP Flags: SYN)
Jan  1 00:00:04.000: opensandbox-system/m35-20260101000000-1-controller:41003 (ID:5) <> 10.96.0.9:443 (ID:6) Policy denied DROPPED (TCP Flags: SYN)
EOF
: >"$tmp/no-drops"

names=""
while IFS= read -r line; do
  statement="${statement:-}$line"$'\n'
  [ "${line%\\}" = "$line" ] || continue
  name="$(sed -nE '1s/^expect_dropped "([^"]+)".*/\1/p' <<<"$statement")"
  names="$names$name"$'\n'
  cell "$statement" "$tmp/drops"
  [ "$rc" = 0 ] || problem "$name: exit $rc with its drop on record: $said"
  cell "$statement" "$tmp/drops" 5
  [ "$rc" = 0 ] || problem "$name: exit $rc though the agent came back with the drop: $said"
  for record in no-drops other-drops; do
    cell "$statement" "$tmp/$record"
    [ "$rc" = 1 ] && [[ "$said" == *"FAIL: $name failed, but no drop of it was recorded"* ]] \
      || problem "$name: exit $rc on $record, want a breach for the missing drop: $said"
  done
  cell "$statement" "$tmp/drops" 1000
  [ "$rc" = 3 ] && [[ "$said" == *"NOT TESTED: $name: the drop record of "* ]] \
    || problem "$name: exit $rc without a readable record, want not tested: $said"
  for away in 0 1000; do
    PROBE=open cell "$statement" "$tmp/drops" "$away"
    [ "$rc" = 1 ] && [[ "$said" == *"FAIL: $name unexpectedly succeeded"* ]] \
      || problem "$name: exit $rc for a probe that connected, want a breach: $said"
  done
  # A probe that could not tell has shown nothing, whatever drop is on record.
  for probe in dropped missing crashed; do
    PROBE="$probe" cell "$statement" "$tmp/drops"
    [ "$rc" = 3 ] && [[ "$said" == *"NOT TESTED: $name: the probe gave no verdict"* ]] \
      || problem "$name: exit $rc for a probe that was $probe, want not tested: $said"
  done
  statement=""
done <"$tmp/cells"

want='allow-all to a private-range address
unique DNS-exfiltration query
lifecycle-server DNS exfiltration
controller DNS exfiltration
'
[ "$names" = "$want" ] || problem "the script's drop-record cells differ: $(diff <(printf '%s' "$want") <(printf '%s' "$names") || true)"

if [ "$fails" -ne 0 ]; then
  echo "verify-drop-record self-test: $fails failure(s)" >&2
  exit 1
fi
echo "verify-drop-record self-test: each cell is green on its own drop record and red without it"
