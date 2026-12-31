#!/usr/bin/env bash
# Self-test for scripts/ops/lib/port-forward.sh (w22/m1233). A fake kubectl on
# PATH plays each way a real one starts: it says so at once, says so late,
# exits first, binds only [::1], never says anything, forwards two ports, or
# names the Pod's port where the Service's was asked for. The helper hands out
# an address only after kubectl's own 127.0.0.1 line for every remote port,
# under every bash this host has (macOS's 3.2 and a newer one), in a caller with
# `set -euo pipefail`.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
LIB="$here/port-forward.sh"
tmp="$(mktemp -d)"
fails=0

stop_fakes() {
  local pid
  for pid in $(cat "$tmp"/state-*/pids 2>/dev/null); do
    kill "$pid" 2>/dev/null || true
  done
}
trap 'stop_fakes; rm -rf "$tmp"' EXIT

mkdir -p "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'STUB'
#!/usr/bin/env bash
# Fake kubectl: records its arguments and pid, then starts as $FAKE says.
printf '%s\n' "$*" >>"$STATE/args"
echo "$$" >>"$STATE/pids"
case "$FAKE" in
  exits)
    echo 'error: unable to forward port because pod is not running. Current status=Pending' >&2
    exit 1
    ;;
  ipv6-only)
    echo 'Forwarding from [::1]:41234 -> 8080'
    exec sleep 600
    ;;
  silent) exec sleep 600 ;;
  late)
    sleep 1
    echo 'Forwarding from 127.0.0.1:41234 -> 8080'
    exec sleep 600
    ;;
  two-ports)
    # In the order asked, as kubectl binds them, with the [::1] lines it prints
    # beside them when it listens there too.
    echo 'Forwarding from 127.0.0.1:41001 -> 4444'
    echo 'Forwarding from [::1]:41001 -> 4444'
    echo 'Forwarding from 127.0.0.1:41000 -> 4445'
    echo 'Forwarding from [::1]:41000 -> 4445'
    exec sleep 600
    ;;
  one-of-two)
    echo 'Forwarding from 127.0.0.1:41000 -> 4444'
    exec sleep 600
    ;;
  second-of-two)
    # kubectl goes on when it cannot bind one of the ports.
    echo 'Unable to listen on port 0: Listeners failed to create with the following errors: [stub]' >&2
    echo 'Forwarding from 127.0.0.1:41000 -> 4445'
    exec sleep 600
    ;;
  target-port)
    # For a Service, kubectl names the Pod's port: prometheus-server's 80 is 9090.
    echo 'Forwarding from 127.0.0.1:41234 -> 9090'
    exec sleep 600
    ;;
  two-target-ports)
    # The Pod's port of the second is the Service's port of the first.
    echo 'Forwarding from 127.0.0.1:41001 -> 8000'
    echo 'Forwarding from 127.0.0.1:41000 -> 80'
    exec sleep 600
    ;;
  reads-stdin)
    cat >/dev/null
    echo 'Forwarding from 127.0.0.1:41234 -> 8080'
    exec sleep 600
    ;;
  interruptible)
    # bash starts a background job with SIGINT ignored, and kubectl takes it back.
    exec python3 -c 'import signal, time
signal.signal(signal.SIGINT, signal.SIG_DFL)
print("Forwarding from 127.0.0.1:41234 -> 8080", flush=True)
time.sleep(600)'
    ;;
  *)
    for a in "$@"; do last="$a"; done
    echo "Forwarding from 127.0.0.1:4${last#:} -> ${last#:}"
    exec sleep 600
    ;;
esac
STUB
chmod +x "$tmp/bin/kubectl"

# The bash binaries to run under, once each by version: /bin/bash (3.2 on
# macOS), the one on PATH and Homebrew's.
bashes=()
seen=" "
for b in /bin/bash "$(command -v bash)" "$BASH" /opt/homebrew/bin/bash /usr/local/bin/bash; do
  [ -x "$b" ] || continue
  v="$("$b" -c 'echo "${BASH_VERSINFO[0]}.${BASH_VERSINFO[1]}"')"
  case "$seen" in *" $v "*) continue ;; esac
  seen="$seen$v "
  bashes+=("$b=$v")
done

# run <bash> <fake> <snippet> [env...]: the snippet's output (stdout and stderr)
# and its exit status as a last line "rc=N", sourced the way a caller does.
# $STATE is the case's own directory, and $TMPDIR inside it holds the logs.
# PF_TIMEOUT is short, so a broken case fails in seconds, not 90.
run() {
  local bash_bin="$1" fake="$2" snippet="$3"
  shift 3
  STATE="$(mktemp -d "$tmp/state-XXXXXX")"
  mkdir "$STATE/tmp"
  : >"$STATE/args"
  : >"$STATE/pids"
  set +e
  env PF_TIMEOUT=5 "$@" STATE="$STATE" FAKE="$fake" TMPDIR="$STATE/tmp" PATH="$tmp/bin:$PATH" \
    "$bash_bin" -c 'set -euo pipefail; . "$1"; eval "$2"' _ "$LIB" "$snippet" >"$STATE/out" 2>&1
  echo "rc=$?" >>"$STATE/out"
  set -e
}

# run_signalled <bash> <signal> <snippet>: run's interruptible case in a process
# group of its own, which gets <signal> once the snippet has made $STATE/ready.
# HUP comes again 0.2 s later: a closed terminal can hang up twice.
run_signalled() {
  local bash_bin="$1" signal="$2" snippet="$3" pid i=0
  STATE="$(mktemp -d "$tmp/state-XXXXXX")"
  mkdir "$STATE/tmp"
  : >"$STATE/pids"
  set -m
  env PF_TIMEOUT=5 STATE="$STATE" FAKE=interruptible TMPDIR="$STATE/tmp" PATH="$tmp/bin:$PATH" \
    "$bash_bin" -c 'set -euo pipefail; . "$1"; eval "$2"' _ "$LIB" "$snippet" </dev/null >"$STATE/out" 2>&1 &
  pid=$!
  set +m
  while [ ! -e "$STATE/ready" ] && [ "$i" -lt 100 ]; do
    sleep 0.1
    i=$((i + 1))
  done
  sleep 0.2
  { # The braces hide bash's own "Hangup" notice too.
    kill -s "$signal" -- "-$pid" || true
    [ "$signal" != HUP ] || { sleep 0.2; kill -s HUP -- "-$pid" || true; }
    wait "$pid" || true
  } 2>/dev/null
}

check() { # <label> <command...>
  local label="$1"
  shift
  if "$@"; then
    echo "ok: $label"
  else
    echo "FAIL: $label" >&2
    sed 's/^/    /' "$STATE/out" >&2
    fails=$((fails + 1))
  fi
}
has() { grep -qF -- "$1" "$STATE/out"; }
lacks() { ! grep -qF -- "$1" "$STATE/out"; }
fakes_gone() {
  local pid
  for pid in $(cat "$STATE/pids"); do
    ! kill -0 "$pid" 2>/dev/null || return 1
  done
}
soon() { # <command...>: succeeds within 2 s
  local i
  for i in 1 2 3 4 5 6 7 8 9 10; do
    "$@" && return 0
    sleep 0.2
  done
  return 1
}
no_logs_left() { [ -z "$(ls -A "$STATE/tmp")" ]; }

for entry in "${bashes[@]}"; do
  b="${entry%=*}"
  v="bash ${entry##*=}"

  run "$b" ok 'pf_start kubectl --kubeconfig /k -n auth -- service/openfga 8080
    echo "addr=$pf_addr port=$pf_port ports=${pf_ports[*]}"
    kill -0 "$pf_pid" && echo alive
    pf_stop_all
    echo after'
  check "$v: a forward hands out the port kubectl reported" has "addr=127.0.0.1:48080 port=48080 ports=48080"
  check "$v: the forward runs until stopped" has alive
  check "$v: kubectl is asked for a kernel-picked port on 127.0.0.1 only" \
    grep -qxF -- "--kubeconfig /k -n auth port-forward --address 127.0.0.1 service/openfga :8080" "$STATE/args"
  check "$v: pf_stop_all stops it and deletes its log" fakes_gone
  check "$v: no log is left" no_logs_left
  check "$v: the caller goes on" has "rc=0"

  run "$b" exits 's=$SECONDS
    if pf_start kubectl -- service/hydra-admin 4445; then echo started; else echo "failed rc=$? quick=$(((SECONDS - s) < 3))"; fi
    echo "error=$pf_error addr=[$pf_addr]"'
  check "$v: kubectl that exits fails the start at once" has "failed rc=1 quick=1"
  check "$v: and prints kubectl's own words" has "  error: unable to forward port because pod is not running"
  check "$v: and names them in pf_error, with no address" \
    has "error=error: unable to forward port because pod is not running. Current status=Pending addr=[]"
  check "$v: no log is left after a failed start" no_logs_left

  run "$b" exits 'pf_start kubectl -- service/openfga 8080
    echo "sent the key"'
  check "$v: under set -e a failed start ends the caller" lacks "sent the key"
  check "$v: with a non-zero status" has "rc=1"

  run "$b" ipv6-only 'pf_start kubectl -- service/openfga 8080 || echo "failed rc=$?"' PF_TIMEOUT=1
  check "$v: a forward that binds only [::1] is no forward" has "failed rc=1"
  check "$v: it says no port was reported in time" has "kubectl reported no local port within 1s"
  check "$v: and prints what kubectl said" has "  Forwarding from [::1]:41234 -> 8080"
  check "$v: and stops it" fakes_gone

  run "$b" silent 'pf_start kubectl -- service/openfga 8080 || echo "failed rc=$? error=$pf_error"' PF_TIMEOUT=1
  check "$v: a kubectl that never reports a port fails the start" \
    has "failed rc=1 error=kubectl reported no local port within 1s"
  check "$v: and is stopped" fakes_gone
  check "$v: and leaves no log" no_logs_left

  run "$b" late 's=$SECONDS
    pf_start kubectl -- service/openfga 8080
    echo "addr=$pf_addr waited=$(((SECONDS - s) >= 1 ? 1 : 0))"' PF_TIMEOUT=10
  check "$v: a port reported late is waited for" has "addr=127.0.0.1:41234 waited=1"

  run "$b" two-ports 'pf_start kubectl -- pod/hydra-0 4444 4445
    echo "ports=${pf_ports[*]} addr=$pf_addr"'
  check "$v: two ports map to their own local ports, in the caller's order" has "ports=41001 41000 addr=127.0.0.1:41001"
  check "$v: both are asked for" grep -qxF -- "port-forward --address 127.0.0.1 pod/hydra-0 :4444 :4445" "$STATE/args"

  run "$b" one-of-two 'pf_start kubectl -- pod/hydra-0 4444 4445 || echo "failed rc=$?"' PF_TIMEOUT=1
  check "$v: a port kubectl never reported fails the start, though another was" has "failed rc=1"

  run "$b" second-of-two 'pf_start kubectl -- pod/hydra-0 4444 4445 || echo "failed rc=$? ports=[${pf_ports[*]-}]"' PF_TIMEOUT=1
  check "$v: the second port's line is never handed out as the first's" has "failed rc=1 ports=[]"

  run "$b" target-port 'pf_start kubectl -- svc/prometheus-server 80
    echo "ports=${pf_ports[*]} addr=$pf_addr"' PF_TIMEOUT=1
  check "$v: a Service whose Pod listens on another port starts" has "ports=41234 addr=127.0.0.1:41234"

  run "$b" two-target-ports 'pf_start kubectl -- svc/web 80 443
    echo "ports=${pf_ports[*]} addr=$pf_addr"' PF_TIMEOUT=1
  check "$v: and two such ports map to their own local ports" has "ports=41001 41000 addr=127.0.0.1:41001"

  run "$b" ok 'pf_start kubectl -- service/a 8080; a=$pf_pid
    pf_start kubectl -- service/b 9090; b=$pf_pid
    pf_stop "$a"
    kill -0 "$a" 2>/dev/null && echo "a alive" || echo "a stopped"
    kill -0 "$b" 2>/dev/null && echo "b alive" || echo "b stopped"
    echo "logs=$(ls "$TMPDIR" | wc -l | tr -d " ")"
    pf_stop_all
    kill -0 "$b" 2>/dev/null && echo "b still alive" || echo "b stopped"'
  check "$v: stopping one forward of two stops it" has "a stopped"
  check "$v: and leaves the other running" has "b alive"
  check "$v: with only the other's log left" has "logs=1"
  check "$v: pf_stop_all stops the rest" fakes_gone
  check "$v: and leaves no log" no_logs_left

  # scripts/ops/lib/sandbox-measure.sh runs under set -E with an ERR trap.
  for fake in exits silent ok; do
    run "$b" "$fake" 'set -E; trap "echo ERR-TRAP: \$BASH_COMMAND" ERR
      pf_start kubectl -- service/openfga 8080 || echo "failed"
      pf_stop_all
      echo done' PF_TIMEOUT=1
    check "$v: under set -E, the helper sets off no ERR trap of the caller's ($fake)" lacks "ERR-TRAP"
    check "$v: and the caller goes on ($fake)" has "done"
  done

  run "$b" ok 'pf_start kubectl -- service/a 8080; a=$pf_pid
    . "$1"
    pf_stop_all
    kill -0 "$a" 2>/dev/null && echo "a alive" || echo "a stopped"'
  check "$v: sourcing the helper again keeps track of the forwards already started" has "a stopped"

  # What a script made through a forward is deleted through it too, by the EXIT
  # trap, so the signal that ends the script must leave the forward to the trap.
  for signal in INT TERM HUP; do
    run_signalled "$b" "$signal" 'cleanup() {
        sleep 0.5
        kill -0 "$pf_pid" 2>/dev/null && echo "forward up in cleanup"
        pf_stop_all
        echo "cleaned up"
      }
      trap cleanup EXIT
      pf_start kubectl -- service/openfga 8080
      : >"$STATE/ready"
      x="$(sleep 600)"
      echo "went on"'
    check "$v: SIG$signal to the script's group leaves the forward to its EXIT trap" has "forward up in cleanup"
    check "$v: which runs to its end (SIG$signal)" has "cleaned up"
    check "$v: and stops the forward (SIG$signal)" fakes_gone
    check "$v: and the script ends (SIG$signal)" lacks "went on"

    run_signalled "$b" "$signal" 'trap pf_stop_all EXIT
      x="$(pf_start kubectl -- service/openfga 8080; : >"$STATE/ready"; sleep 600)"'
    check "$v: a forward started in \$(...) ends with the script's group (SIG$signal)" soon fakes_gone
  done

  run "$b" ok 'trap "echo mine" HUP
    pf_start kubectl -- service/a 8080
    case "$-" in *m*) echo "monitor on" ;; *) echo "monitor off" ;; esac
    trap -p HUP
    set -m
    pf_start kubectl -- service/b 9090
    case "$-" in *m*) echo "monitor kept" ;; esac
    pf_stop_all'
  check "$v: a script's own HUP trap stays" has "trap -- 'echo mine' "
  check "$v: job control stays off in a script" has "monitor off"
  check "$v: and on in a shell that has it on" has "monitor kept"

  run "$b" reads-stdin '{ pf_start kubectl -- service/a 8080; read -r line; echo "read $line"; } <<<"input"
    pf_stop_all'
  check "$v: the forward leaves the script's stdin alone" has "read input"

  run "$b" ok 'pf_stop_all; pf_stop 12345; echo "nothing to stop"'
  check "$v: stopping with nothing started is a no-op under set -u" has "nothing to stop"

  run "$b" ok 'k() { kubectl "$@"; }
    pf_start k -n auth -- service/openfga 8080 || echo "refused rc=$?"'
  check "$v: a shell function as the command is refused" has "refused rc=2"
  check "$v: before anything runs" [ ! -s "$STATE/args" ]

  run "$b" ok 'pf_start kubectl -- service/openfga || echo "refused rc=$?"
    pf_start kubectl -- service/openfga http || echo "refused rc=$?"'
  check "$v: a missing or named remote port is refused" [ "$(grep -c 'refused rc=2' "$STATE/out")" = 2 ]
done

if [ "$fails" -gt 0 ]; then
  echo "$fails check(s) failed"
  exit 1
fi
echo "all checks passed"
