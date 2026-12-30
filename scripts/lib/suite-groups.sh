# shellcheck shell=bash
# suite-groups.sh — the suites scripts/ship-gates.sh starts, each in a process
# group of its own, so that a gate that is stopped ends each suite with all it
# started. A TERM to the suite's shell alone leaves the tool it runs and that
# tool's children, which keep the machine-wide lock (scripts/heavy_lock.py).
#
#   start_apart COMMAND [ARG...]        run COMMAND in the background, as $!, in
#                                       a group of its own, and no more: for one
#                                       that ends what it started on one TERM
#   start_suite NAME COMMAND [ARG...]   the same, and record the group to signal
#   signal_suites TERM                  tell the suites still running to stop
#   end_suites                          wait until they have, and KILL the rest
#
# kill(1) takes a group as a negative number, and there 1 is every process of
# the user and 0 the caller's own group. So signal_group alone signals a group,
# and only one it can prove is a suite's. Never run a draft of this file outside
# a container: scripts/ship-gates.stop.test.sh starts one for its test.

gate_pid=$$
suite_groups=""   # a line for each suite: its group, its name, its leader's identity
suite_marks=""    # a directory with a file for each suite that ended when told to
suite_starting="" # set while start_suite runs; ship-gates.sh's on_signal waits for it

# A process's parent, group and start time; nothing once it has ended. The three
# name one process for good, where its number alone is given out again.
process_identity() { # <pid>
  LC_ALL=C ps -o ppid= -o pgid= -o lstart= -p "$1" 2>/dev/null | awk '{ $1 = $1; print }' || true
}

# The first process of a suite's group. It runs the suite in the same group and
# ends with the suite's status. Told to stop, it outlives the suite until the
# gate's KILL: while it lives, no other process can get the group's number. With
# no KILL it goes when the gate has, or after two minutes.
lead_suite() { # <name> <command> [argument]...
  local mark="$suite_marks/$1" suite rc=0 told=0
  shift
  trap 'told=1' TERM
  "$@" &
  suite=$!
  wait "$suite" || rc=$?
  while [ "$told" = 1 ] && kill -0 "$suite" 2>/dev/null; do # the trap ended that wait early
    wait "$suite" || true
  done
  [ "$told" = 1 ] || exit "$rc"
  : >"$mark"
  for _ in $(seq 1 600); do
    kill -0 "$gate_pid" 2>/dev/null || break
    sleep 0.2
  done
  exit 143
}

# Job control gives a background job its own group, in bash 3.2 as in 5, and what
# the job starts stays in it. A Ctrl-C then reaches the gate alone, which tells
# each job once. Give the job a stdin: bash leaves it the gate's here, and
# reading a terminal would stop it.
start_apart() { # <command> [argument]...
  set -m
  "$@" &
  set +m
}

start_suite() { # <name> <command> [argument]...
  local leader identity code
  suite_starting=1
  [ -n "$suite_marks" ] || suite_marks=$(mktemp -d)
  start_apart lead_suite "$@" </dev/null
  leader=$!
  for _ in 1 2 3 4 5; do # a Ctrl-C ends a ps it meets
    identity=$(process_identity "$leader")
    [ -z "$identity" ] && kill -0 "$leader" 2>/dev/null || break
  done
  case "$identity" in
    "$gate_pid $leader "?*) suite_groups="$suite_groups$leader $1 $identity"$'\n' ;;
    *) ! kill -0 "$leader" 2>/dev/null \
      || echo "ship-gates: warning: the $1 suite has no process group of its own, so stopping this gate would leave it running" >&2 ;;
  esac
  code=$suite_starting
  suite_starting=""
  [ "$code" = 1 ] || on_signal "$code"
}

# Signals the group of a suite this gate started, and nothing else: the number
# is above 1, start_suite recorded it, it is not the gate's own group, and its
# leader is still the process recorded, a child of this gate that leads that
# group. Anything else is refused, a suite that has ended included.
signal_group() { # <TERM|KILL> <group>
  local own recorded
  case "$1" in TERM | KILL) ;; *) return 1 ;; esac
  case "$2" in "" | *[!0-9]* | 0* | 1) return 1 ;; esac
  own=$(ps -o pgid= -p "$gate_pid" | tr -d ' ') || return 1
  [ -n "$own" ] && [ "$2" != "$own" ] || return 1
  recorded=$(sed -n "s/^$2 [^ ]* //p" <<<"$suite_groups")
  case "$recorded" in "$gate_pid $2 "?*) ;; *) return 1 ;; esac
  [ "$(process_identity "$2")" = "$recorded" ] || return 1
  kill "-$1" -- "-$2"
}

signal_suites() { # <TERM|KILL>
  local group rest
  while read -r group rest; do
    [ -z "$group" ] || signal_group "$1" "$group" || true
  done <<<"$suite_groups"
}

# After signal_suites TERM: up to 90 seconds for the suites to end, as one may
# have test containers to remove, then two more for what else got the TERM.
end_suites() {
  local group name identity running="" limit=$((SECONDS + 90))
  while read -r group name identity; do
    [ -n "$group" ] || continue
    while [ "$(process_identity "$group")" = "$identity" ]; do
      running=1
      [ ! -e "$suite_marks/$name" ] && [ "$SECONDS" -lt "$limit" ] || break
      sleep 0.1
    done
  done <<<"$suite_groups"
  [ -n "$running" ] || return 0
  sleep 2
  { # reaped here, where bash's note that each was killed is not shown
    signal_suites KILL
    while read -r group _; do
      [ -z "$group" ] || wait "$group" || true
    done <<<"$suite_groups"
  } 2>/dev/null
}
