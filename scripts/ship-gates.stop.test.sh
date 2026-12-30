#!/usr/bin/env bash
# ship-gates.stop.test.sh — a ship gate that is stopped (--stop, TERM, a closed
# terminal, Ctrl-C) ends every suite with all it started and records no pass,
# and no gate signals anything else (scripts/lib/suite-groups.sh).
#
# One wrong number given to kill(1) reaches every process of the user, so the
# cases never run on the machine this is started on: it copies what they need
# into a container with processes, a user and no network of its own, and runs
# itself there. Without Docker, or the image, it is skipped; CI has both and
# fails instead.
#
#   bash scripts/ship-gates.stop.test.sh   # needs Docker
set -euo pipefail
cd "$(dirname "$0")/.."
# shellcheck source=scripts/lib/helm-isolated.sh
. scripts/lib/helm-isolated.sh
# shellcheck source=scripts/lib/docker-pull.sh
. scripts/lib/docker-pull.sh
isolate_docker
if [ "${1:-}" != --in-container ]; then
  skipped() {
    echo "ship-gates.stop.test: SKIPPED, $1. It signals process groups, so it runs in a container or not at all." >&2
    [ "${GITHUB_ACTIONS:-}" != true ] || exit 1
    exit 0
  }
  docker version >/dev/null 2>&1 || skipped "Docker does not answer here"
  # Bash, git, Python, Perl and ps, by a digest that is kept up to date there.
  image=$(grep -m1 -oE 'golang:[0-9.]+-bookworm@sha256:[0-9a-f]{64}' deploy/traefik/Dockerfile)
  ensure_image "$image" || skipped "its image could not be pulled"
  box="bex-ship-gates-stop-test-$$"
  trap 'docker rm -f "$box" >/dev/null 2>&1 || true' EXIT
  trap 'exit 143' TERM
  trap 'exit 130' INT
  # 65123 is nobody's user here. The files go in as a stream: no part of this
  # machine is mounted.
  COPYFILE_DISABLE=1 tar -cf - scripts .github .env.example .prettierignore lego/operator/hack \
    | docker run -i --rm --init --name "$box" --network none --pids-limit 512 --memory 2g --user 65123:65123 \
      --cap-drop ALL --security-opt no-new-privileges -e HOME=/tmp/home --entrypoint bash "$image" -c '
        mkdir -p /tmp/home /tmp/src && cd /tmp/src && tar -xf - &&
          exec bash scripts/ship-gates.stop.test.sh --in-container'
  exit
fi
if [ "$(id -u)" != 65123 ] || ! { [ -e /.dockerenv ] || [ -e /run/.containerenv ]; } \
  || [ "$(ps -A -o pid= | wc -l)" -gt 12 ]; then
  echo "ship-gates.stop.test: not in the container it starts for its cases, so none was run" >&2
  exit 1
fi

# shellcheck source=scripts/lib/ship-gates-fixture.sh
. scripts/lib/ship-gates-fixture.sh
alive() { case "$(ps -o stat= -p "$1")" in "" | Z*) return 1 ;; esac; } # a zombie has ended

# Two processes of the same user that no gate started: one in this test's own
# group, which the gates started by & below are in too, and one that leads a
# group and a session of its own. Each writes down every signal it gets.
cat >"$tmp/bystander" <<'PY'
import os, signal, sys
out = open(sys.argv[1], "a", buffering=1)
if sys.argv[2] == "apart":
    os.setsid()
for sig in signal.valid_signals() - {signal.SIGKILL, signal.SIGSTOP}:
    signal.signal(sig, lambda number, _: out.write(f"signal {number}\n"))
out.write("ready\n")
while True:
    signal.pause()
PY
python3 "$tmp/bystander" "$tmp/beside.log" beside &
beside=$!
python3 "$tmp/bystander" "$tmp/apart.log" apart &
apart=$!
within 10 test -s "$tmp/beside.log" && within 10 test -s "$tmp/apart.log" || fail "the bystanders did not start"
untouched() { # <what may have signalled them>
  alive "$beside" && alive "$apart" || fail "$1 ended a process no gate had started"
  [ "$(cat "$tmp/beside.log" "$tmp/apart.log")" = "$(printf 'ready\nready')" ] \
    || fail "$1 signalled a process no gate had started: $(cat "$tmp/beside.log" "$tmp/apart.log")"
}

# signal_group refuses all but the group of a suite that start_suite recorded
# and that still runs. kill is a stand-in here that writes down what it is given.
# A shell of its own stands in for the gate, as the bystanders are not its own.
cat >"$tmp/gate" <<'SH'
  set -euo pipefail
  root=$1 tmp=$2 beside=$3 apart=$4
  fail() {
    echo "FAIL: $*" >&2
    exit 1
  }
  . "$root/scripts/lib/suite-groups.sh"
  kill() { if [ "$1" = -0 ]; then builtin kill "$@"; else echo "$*" >>"$tmp/kills"; fi; }
  : >"$tmp/kills"
  start_suite one sleep 300
  suite=$!
  start_suite ended true
  ended=$!
  wait "$ended" || fail "a suite that passed did not end with its status"
  start_suite failing sh -c 'exit 7'
  rc=0
  wait "$!" || rc=$?
  [ "$rc" = 7 ] || fail "a suite that failed with 7 ended with $rc"
  own=$(ps -o pgid= -p "$$" | tr -d ' ')
  recorded=$suite_groups
  # Refused as it is, and as if start_suite had recorded it.
  for group in "" 0 1 -1 +1 01 "0$suite" "-$suite" "$suite " "1 $suite" "$suite 1" '*' '.*' "$own" "$$" "$beside" "$apart" "$ended" 999999; do
    suite_groups=$recorded
    if signal_group TERM "$group"; then fail "signal_group took '$group' for a suite's group"; fi
    suite_groups="$recorded$group forged $(process_identity "${group:-0}")"$'\n'
    if signal_group TERM "$group"; then fail "signal_group took '$group' for a suite's group once recorded"; fi
  done
  # The number alone is enough to refuse one, whatever the process looks like.
  (
    process_identity() { echo "$gate_pid $1 a start time"; }
    for group in "" 0 1 -1 +1 01 "-$suite" "$own"; do
      suite_groups="$group forged $gate_pid $group a start time"
      if signal_group TERM "$group"; then fail "signal_group took '$group', which looked like a suite's group"; fi
    done
  )
  suite_groups=$recorded
  for sig in "" 0 9 HUP -1 "TERM -1"; do
    if signal_group "$sig" "$suite"; then fail "signal_group sent '$sig'"; fi
  done
  # The recorded number, but a process that got it later.
  suite_groups="$suite one $gate_pid $suite Thu Jan 1 00:00:00 1970"$'\n'
  if signal_group TERM "$suite"; then fail "signal_group took another process for the suite that had its number"; fi
  [ ! -s "$tmp/kills" ] || fail "a refused group was signalled: $(cat "$tmp/kills")"
  suite_groups=$recorded
  signal_group TERM "$suite" || fail "signal_group refused a suite that runs: $suite_groups"
  signal_suites KILL
  [ "$(cat "$tmp/kills")" = "-TERM -- -$suite
-KILL -- -$suite" ] || fail "a suite's group was not signalled as itself, or another was: $(cat "$tmp/kills")"
  unset -f kill
  {
    signal_suites KILL
    wait "$suite" || true
  } 2>/dev/null
  rm -r "$suite_marks"
SH
bash "$tmp/gate" "$root" "$tmp" "$beside" "$apart"
untouched "signal_group"

# Every suite at once, on stand-in tools. While $tmp/block exists each tool
# starts a child that a TERM to the tool alone would leave, and one that ignores
# TERM, and waits for them.
cat >"$tmp/tool" <<STUB
#!/bin/sh
[ -e "$tmp/block" ] || exit 0
/bin/sleep 300 &
echo "\$! \$1" >>"$tmp/children"
(trap '' TERM; exec /bin/sleep 300) &
echo "\$! \$1, ignoring TERM" >>"$tmp/children"
echo "\$1" >>"$tmp/tools"
wait
STUB
for tool in yarn clistub/go opstub/make stub-golangci-lint stub-deadcode; do mv "$tmp/$tool" "$tmp/$tool.real"; done
cat >"$tmp/yarn" <<STUB
#!/bin/sh
case "\$1" in lint | test) "$tmp/tool" "\${PWD##*/}" ;; esac
exec "$tmp/yarn.real" "\$@"
STUB
cat >"$tmp/clistub/go" <<STUB
#!/bin/sh
case "\$*" in
  *" -exec "*) "$tmp/tool" backend-services ;;
  "test "*) "$tmp/tool" "go-\${PWD##*/}" ;;
esac
exec "$tmp/clistub/go.real" "\$@"
STUB
for tool in golangci-lint deadcode; do
  printf '#!/bin/sh\n"%s" %s\nexec "%s" "$@"\n' "$tmp/tool" "$tool" "$tmp/stub-$tool.real" >"$tmp/stub-$tool"
done
# The operator tests and Go lint take turns with the heavy lock, and $tmp/first
# says who begins: each sets its tools up with make, where the other waits.
cat >"$tmp/opstub/make" <<STUB
#!/bin/sh
case "\$(cat "$tmp/first" 2>/dev/null) \$*" in
  "lint "*" setup-envtest") until grep -qsx golangci-lint "$tmp/tools"; do /bin/sleep 0.1; done ;;
  "operator "*" golangci-lint deadcode") until [ "\$(grep -cs '^control-plane' "$tmp/operator.log")" = 5 ]; do /bin/sleep 0.1; done ;;
esac
exec "$tmp/opstub/make.real" "\$@"
STUB
chmod +x "$tmp/tool" "$tmp/yarn" "$tmp/opstub/make" "$tmp/clistub/go" "$tmp/stub-golangci-lint" "$tmp/stub-deadcode"
cat >"$repo/.github/scripts/test_native_oci_stub.py" <<PY
import subprocess, unittest
class Native(unittest.TestCase):
    def test_native(self):
        subprocess.run(["$tmp/tool", "native"], check=True)
PY
for suite in cli product; do
  cat >"$repo/scripts/test_${suite}_analytics.py" <<PY
import subprocess, unittest
class Analytics(unittest.TestCase):
    def test_analytics(self):
        subprocess.run(["$tmp/tool", "analytics"], check=True)
PY
done
# The build cache's cleanup, which a stopped gate leaves to finish.
cat >"$repo/scripts/local-cache-gc.sh" <<STUB
#!/bin/sh
[ -e "$tmp/block" ] || exit 0
echo \$\$ >"$tmp/cleanup"
exec /bin/sleep 300
STUB
echo '2099-01-01 scripts/local-cache-gc.sh By hand' >"$repo/scripts/manual-scripts.txt"
mkdir -p "$repo/mobile/src/generated-graphql"
echo '// types' >"$repo/mobile/src/generated-graphql/index.ts"
commit "the suites' tools"
printf 'package main\n// Licensed under the Apache License\n' >"$repo/lego/cli/stop.go"
echo 'export {}' | tee "$repo/dashboard/stop.ts" >"$repo/mobile/stop.ts"
echo '// stop' >>"$repo/lego/backend/internal/leaf/leaf.go"
echo '# stop' >>"$repo/.github/scripts/native-common-qualify.py"
echo 'SELECT 1;' >"$repo/scripts/cli-analytics.sql"
echo stop >"$repo/lego/types/stop.txt"
echo '// stop' >>"$repo/lego/operator/internal/leaf/leaf.go"
commit "every suite"
# KEEP_DEPS_ON_FAIL keeps the test services of a failed run, never of a stopped one.
stop_gate() { BEX_SHIP_GATES_NO_CACHE=1 BEX_TEST_KEEP_DEPS_ON_FAIL=1 cli_gate "$@"; }
no_leftover_files() { # <what may have left them>
  local left
  left=$(find "${TMPDIR:-/tmp}" -mindepth 1 -maxdepth 1 -name 'tmp.*' ! -path "$tmp")
  [ -z "$left" ] || fail "$1 left $left: $(ls -lAR $left 2>&1 | head -20)"
}

# A gate that ends by itself, with every suite started, signals nothing at all.
stop_gate HEAD~1 || fail "a push that starts every suite failed the gate: $(cat "$tmp/err")"
for ran in "cli.log:lego/cli " "cli.log:lego/types " "cli.log:deps down" "yarn.log:dashboard test" "yarn.log:mobile test" "golint.log:lint lego/cli" "operator.log:shard "; do
  grep -q "^${ran#*:}" "$tmp/${ran%%:*}" || fail "a suite did not run, for want of '${ran#*:}': $(cat "$tmp/err")"
done
untouched "a gate that passed"
if YARN_FAIL="test" stop_gate HEAD~1; then fail "a failing test passed the gate"; fi
grep -q 'failed suites: dashboard (exit 1), mobile (exit 1)$' "$tmp/err" || fail "the failed suites are not named: $(cat "$tmp/err")"
untouched "a gate that failed"
no_leftover_files "a gate that ended by itself"

# A terminal for the gate, in which Ctrl-C is typed, or which is closed, once
# the file named first exists.
cat >"$tmp/terminal" <<'PY'
import os, pty, select, sys
press, how, command = sys.argv[1], sys.argv[2], sys.argv[3:]
pid, terminal = pty.fork()
if not pid:
    os.execvp(command[0], command)
while True:
    if how and os.path.exists(press):
        if how == "HUP":
            os.close(terminal)
            break
        os.write(terminal, b"\x03")
        how = ""
    if select.select([terminal], [], [], 0.05)[0]:
        try:
            os.write(2, os.read(terminal, 65536))
        except OSError:
            break
sys.exit(os.waitstatus_to_exitcode(os.waitpid(pid, 0)[1]))
PY
in_terminal() { # <INT|HUP>
  (cd "$repo" && KUBECONFIG=/live/cluster BEX_SHIP_GATES_NO_CACHE=1 BEX_TEST_KEEP_DEPS_ON_FAIL=1 BEX_SHIP_GATES_TREE="$tmp/tree" BEX_GITLEAKS_BIN="$tmp/gitleaks" \
    PATH="$tmp:$tmp/opstub:$tmp/clistub:$PATH" python3 "$tmp/terminal" "$tmp/press" "$1" bash scripts/ship-gates.sh HEAD~1) 2>"$tmp/err"
}
said() { grep -qs "$1" "$tmp/err" "$tmp/detach/gates.log"; }
# Who has the heavy lock, while the others wait for it.
operator_waits() { said "heavy-lock: the operator tests .* waits for"; }
lint_waits() { said "heavy-lock: .*go_lint_gate.* waits for"; }
operator_first() { [ "$(grep -cs '^control-plane' "$tmp/operator.log")" = 5 ] && lint_waits; }
lint_first() { grep -qsx golangci-lint "$tmp/tools" && operator_waits; }
neither_first() { operator_waits && lint_waits; }
others="analytics backend-services dashboard go-backend go-cli go-types mobile native"
all_run() { [ "$(sort -u "$tmp/tools" 2>/dev/null | grep -vx golangci-lint | xargs)" = "$others" ] && [ -s "$tmp/cleanup" ] && "$@"; }
left_running() { # <the cleanup's pid, or nothing>: every process here but the cleanup, the bystanders and this test
  local pid stat args
  ps -A -o pid= -o stat= -o args= | while read -r pid stat args; do
    case "$pid $stat $args" in
      "1 "* | "${1:-none} "* | "$beside "* | "$apart "* | "$holder "* | *" Z"* | *" ps -A -o "* | *"bash scripts/ship-gates.stop.test.sh --in-container") ;;
      *) echo "  $(sed -n "s/^$pid //p" "$tmp/children" 2>/dev/null) $args (pid $pid)" ;;
    esac
  done
}
stopped() { # <stop|TERM|HUP|INT> <exit status> <operator|lint|neither: which has the heavy lock>
  local how=$1 want=$2 rc=0 started wrapper="" gate_process cleanup left
  rm -f "$tmp/"{children,tools,cleanup,press,operator.log,cli.log,deps-detail.log,err,detach/gates.log,detach/gocache-gc.log}
  rm -rf "$tmp/go-lint-tools"
  echo "$3" >"$tmp/first"
  : >"$tmp/children"
  touch "$tmp/block" "$tmp/operator-blocks"
  case "$how" in
    stop) stop_gate --detach HEAD~1 >/dev/null || fail "--detach failed: $(cat "$tmp/err")" ;;
    TERM) stop_gate HEAD~1 & ;;
    *) in_terminal "$how" & ;;
  esac
  [ "$how" = stop ] || wrapper=$!
  within 60 all_run "$3_first" || fail "$how: the suites did not all start: $(cat "$tmp/tools" "$tmp/err" "$tmp/detach/gates.log" 2>/dev/null)"
  gate_process=$(cat "$tmp/tree.lock/pid")
  cleanup=$(cat "$tmp/cleanup")
  started=$SECONDS
  case "$how" in
    stop)
      stop_gate --stop >"$tmp/stopped" || rc=$?
      [ "$rc" = 0 ] && grep -qx "exit=$want" "$tmp/stopped" || fail "--stop exited $rc: $(cat "$tmp/stopped" "$tmp/detach/gates.log")"
      ;;
    TERM) kill -TERM "$gate_process" ;;
    *) touch "$tmp/press" ;;
  esac
  if [ -n "$wrapper" ]; then
    wait "$wrapper" || rc=$?
    [ "$rc" = "$want" ] || fail "a gate stopped by $how exited $rc, not $want: $(cat "$tmp/err")"
  fi
  [ $((SECONDS - started)) -lt 60 ] || fail "a gate stopped by $how took $((SECONDS - started))s to end"
  untouched "a gate stopped by $how"
  left=$(left_running "$cleanup")
  [ -z "$left" ] || fail "a gate stopped by $how left running:
$left"
  [ "$3" = neither ] || lock_free || fail "a gate stopped by $how left the machine-wide lock taken"
  alive "$cleanup" || fail "a gate stopped by $how ended the build cache's cleanup"
  kill "$cleanup"
  rm "$tmp/block" "$tmp/operator-blocks"
  if grep -rlxsF "$(git -C "$repo" rev-parse HEAD)" "$tmp/tree.suites"; then fail "a gate stopped by $how recorded a pass"; fi
  grep -qx state=failed "$BEX_SHIP_GATES_STATUS_FILE" && grep -qx "exit=$want" "$BEX_SHIP_GATES_STATUS_FILE" \
    || fail "a gate stopped by $how is not recorded as failed: $(cat "$BEX_SHIP_GATES_STATUS_FILE")"
  if said "failed suites" || said " Killed "; then fail "a gate stopped by $how blames a suite: $(cat "$tmp/err" "$tmp/detach/gates.log")"; fi
  [ ! -e "$tmp/tree.lock" ] || fail "a gate stopped by $how left the worktree locked"
  grep -q "^up .* owner=$gate_process$" "$tmp/deps-detail.log" && grep -qx "deps down" "$tmp/cli.log" \
    || fail "a gate stopped by $how did not remove its test services: $(cat "$tmp/deps-detail.log" "$tmp/cli.log")"
  no_leftover_files "a gate stopped by $how"
}
holder="none"
df_row $((100 * 1024 * 1024)) | df_says # little enough that the gate starts the cleanup
rm -r "$tmp/tree.suites"
stopped stop 143 operator
stopped TERM 143 lint
stopped INT 130 operator
# Another checkout has the lock, so the suites that wait for it get no turn.
python3 -c 'import fcntl, sys, time
lock = open(sys.argv[1], "r+")
fcntl.flock(lock, fcntl.LOCK_EX)
lock.write("another checkout")
lock.truncate()
lock.flush()
time.sleep(100)' "$BEX_HEAVY_LOCK_FILE" &
holder=$!
within 10 eval '! lock_free'
stopped HUP 129 neither
kill "$holder"
# A TERM that comes while the gate starts its first suite, which is sent here
# from the ps that records the suite, ends that suite too.
cat >"$tmp/ps" <<STUB
#!/bin/sh
case "\$*" in *lstart*) [ ! -e "$tmp/early" ] || { rm "$tmp/early"; kill -TERM "\$(cat "$tmp/tree.lock/pid")"; } ;; esac
exec "$(command -v ps)" "\$@"
STUB
chmod +x "$tmp/ps"
rm -f "$tmp/children" "$tmp/docker.log" "$tmp/yarn.log"
touch "$tmp/block" "$tmp/early"
rc=0
stop_gate HEAD~1 || rc=$?
rm "$tmp/ps"
[ "$rc" = 143 ] && [ ! -e "$tmp/early" ] || fail "a gate stopped as it started a suite exited $rc: $(cat "$tmp/err")"
[ ! -e "$tmp/yarn.log" ] || fail "a gate stopped as it started a suite went on to the others: $(cat "$tmp/yarn.log")"
kill "$(cat "$tmp/cleanup")" 2>/dev/null || true
left=$(left_running)
[ -z "$left" ] || fail "a gate stopped as it started a suite left running:
$left"
untouched "a gate stopped as it started a suite"
no_leftover_files "a gate stopped as it started a suite"
echo "ship-gates.stop.test: ok"
