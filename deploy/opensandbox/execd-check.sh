#!/bin/sh
# Checks a built execd image (execd.Dockerfile, w22/m790) from the inside:
# OpenSandbox's execd and bootstrap.sh are where the installer copies them
# from, and bex-exec beside them runs a command as the exec wrapper does.
# sandbox-execd-image.yml runs it in the pushed digest on each platform:
#
#   docker run --rm -i --entrypoint /bin/sh <ref> -s < deploy/opensandbox/execd-check.sh
set -eu

fail() {
  echo "execd image check: $*" >&2
  exit 1
}

cd /
[ -x ./execd ] && [ -f ./bootstrap.sh ] || fail "execd or bootstrap.sh is not in the working directory"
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

echo "execd image OK: execd, bootstrap.sh and bex-exec ($size bytes)"
