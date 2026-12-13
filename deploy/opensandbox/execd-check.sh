#!/bin/sh
# Checks a built execd image (execd.Dockerfile, w22/m790) from the inside:
# execd and bootstrap.sh are where the installer copies them from, bex-exec
# beside them runs a command as the exec wrapper does, execd exits at once
# without listening on any port (w22/m957), and bootstrap.sh starts the
# entrypoint whatever the caller's env holds and forwards TERM (w22/m1088).
# sandbox-execd-image.yml runs it in the pushed digest on each platform:
#
#   docker run --rm -i --entrypoint /bin/sh <ref> -s < deploy/opensandbox/execd-check.sh
set -eu

fail() {
  echo "execd image check: $*" >&2
  exit 1
}

cd /
[ -x ./execd ] && [ -x ./bootstrap.sh ] || fail "execd or bootstrap.sh is not in the working directory, executable"
[ -x ./bex-exec ] || fail "bex-exec is not in the working directory, executable"
size=$(wc -c <./bex-exec)
[ "$size" -lt 3145728 ] || fail "bex-exec is $size bytes, want under 3 MiB"

# The v1 contract: the command runs under /bin/sh here (no bash), in $HOME
# for want of a starting-directory record, with its own exit code.
rc=0
out=$(HOME=/tmp ./bex-exec v1 'echo fallback' '' '' /dev/null /nonexistent 'echo "$0 in $PWD"; exit 3') || rc=$?
[ "$rc" = 3 ] && [ "$out" = "/bin/sh in /tmp" ] || fail "v1 without a registry: exit $rc, output '$out'"

# A registered command: the registry entry goes, the exit is logged, the
# output reaches the stream and, marked, the log.
reg=/tmp/bex-exec-check/exe-check
log=/tmp/bex-exec-check.log
rc=0
out=$(./bex-exec v1 'echo fallback' "$reg" '' "$log" /nonexistent 'echo out; echo err >&2; exit 4' 2>/dev/null) || rc=$?
[ "$rc" = 4 ] && [ "$out" = out ] || fail "v1 with a registry: exit $rc, output '$out'"
[ ! -e "$reg.run" ] || fail "the registry entry was left behind"
grep -q '^exe-check 4 [0-9][0-9]*$' /tmp/bex-exec-check/exits || fail "the exit was not logged"
[ "$(sort "$log" | tr '\036' '|')" = "$(printf '|eerr\n|oout')" ] || fail "the log holds '$(tr '\036' '|' <"$log")'"

# A contract it does not know hands back to the fallback script.
out=$(./bex-exec v0 'echo "fallback $1"' arg)
[ "$out" = "fallback arg" ] || fail "an unknown contract ran '$out', want the fallback"

# No command runner (w22/m957): execd exits at once and never listens, so
# every port of a sandbox is the user's, 44772 included. bootstrap.sh starts
# it as `$EXECD &`, so it is started here the same way.
listeners() { # each listening TCP socket of this network namespace, as hex address:port
  cat /proc/net/tcp /proc/net/tcp6 2>/dev/null | while read -r _ local _ state _; do
    [ "$state" != 0A ] || printf '%s ' "$local"
  done
}
[ -z "$(listeners)" ] || fail "something listens before execd starts: $(listeners)"
./execd >/dev/null 2>&1 &
pid=$!
for _ in 1 2 3; do
  sleep 1
  [ -z "$(listeners)" ] || fail "execd listens on $(listeners)(hex address:port)"
done
if kill -0 "$pid" 2>/dev/null; then
  kill "$pid"
  fail "execd is still running after 3 s"
fi
rc=0
wait "$pid" || rc=$?
[ "$rc" = 0 ] || fail "execd exited $rc"

# bex's bootstrap.sh (w22/m1088) acts on none of the names OpenSandbox's
# read, as Render reserves none: with each set, the entrypoint starts at once
# with every value unchanged and its exit status is the script's, and nothing
# else runs or is created (OpenSandbox's ran BOOTSTRAP_CMD in the
# entrypoint's place, started $EXECD, touched $EXECD_ENVS and waited 30 s for
# a CA file).
work=/tmp/bex-bootstrap-check
mkdir -p "$work"
start=$(date +%s)
rc=0
env BOOTSTRAP_CMD="touch $work/bootstrap-cmd-ran" BOOTSTRAP_SHELL=/bin/false EXECD="touch $work/execd-ran" \
  EXECD_ENVS="$work/execd-envs" OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT=1 \
  ./bootstrap.sh /bin/sh -c 'env >"$1"; exit 3' entrypoint "$work/env" || rc=$?
elapsed=$(($(date +%s) - start))
[ "$rc" = 3 ] || fail "bootstrap.sh exited $rc, want the entrypoint's 3"
[ "$elapsed" -lt 5 ] || fail "the entrypoint ended $elapsed s after the start, want at once"
for made in bootstrap-cmd-ran execd-ran execd-envs; do
  [ ! -e "$work/$made" ] || fail "bootstrap.sh acted on the caller's env: $work/$made exists"
done
for want in "BOOTSTRAP_CMD=touch $work/bootstrap-cmd-ran" BOOTSTRAP_SHELL=/bin/false "EXECD=touch $work/execd-ran" \
  "EXECD_ENVS=$work/execd-envs" OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT=1; do
  [ "$(grep -c -x -F "$want" "$work/env")" = 1 ] || fail "the entrypoint's env does not hold $want once"
done
# Nothing is added to the env either: the entrypoint sees what it sees when
# any shell starts it (a shell keeps SHLVL and PWD itself; OpenSandbox's
# script also exported EXECD_ENVS).
want=$(env -i A=1 /bin/sh -c '"$@"' sh env | sort)
got=$(env -i A=1 ./bootstrap.sh env | sort)
[ "$got" = "$want" ] || fail "bootstrap.sh changed the entrypoint's env to '$(echo $got)', want '$(echo $want)'"

# A TERM reaches the entrypoint, which a sleep as PID 1 would ignore, and the
# script then exits 0 at once.
./bootstrap.sh /bin/sh -c 'echo $$ >"$1"; exec sleep 30' entrypoint "$work/pid" &
boot=$!
for _ in 1 2 3 4 5 6 7 8 9 10; do
  [ -s "$work/pid" ] && break
  sleep 1
done
[ -s "$work/pid" ] || fail "the entrypoint did not start"
start=$(date +%s)
kill -TERM "$boot"
rc=0
wait "$boot" || rc=$?
elapsed=$(($(date +%s) - start))
[ "$rc" = 0 ] || fail "bootstrap.sh exited $rc after TERM, want 0"
[ "$elapsed" -lt 5 ] || fail "bootstrap.sh took $elapsed s to end after TERM"
! kill -0 "$(cat "$work/pid")" 2>/dev/null || fail "the entrypoint outlived TERM"

rc=0
./bootstrap.sh 2>/dev/null || rc=$?
[ "$rc" = 64 ] || fail "bootstrap.sh without an entrypoint exited $rc, want 64"
rm -rf "$work"

echo "execd image OK: execd listens on nothing, bootstrap.sh reads no env and forwards TERM, bex-exec ($size bytes)"
