# shellcheck shell=bash
# Reach a cluster service through `kubectl port-forward` on a local port only
# that forward holds (w22/m1233).
#
# A script that forwards a fixed local port and then sends a key to it hands
# the key to whatever already listens there: with another process on 38080,
# scripts/ops/authz-model.sh sent OpenFGA's preshared key to it in its first
# readiness probe. Here the kernel picks a free local port, and the caller
# learns it only from this kubectl's own `Forwarding from 127.0.0.1:<port> ->
# <pod port>` line. A kubectl that is still running proves nothing: client-go
# keeps running when only [::1] binds. scripts/ops/lib/test_port_forward_callers.py
# refuses a background `kubectl port-forward` written anywhere else.
#
# <pod port> is not compared with the port asked for: for a Service, kubectl
# names the Pod's port (`svc/prometheus-server :80` prints `-> 9090`). kubectl
# binds the ports, and prints their lines, in the order they were asked for, and
# prints none for a port it could not bind. So the nth line is the nth port's,
# once there is a line for every port.
#
# Usage (sourced; bash 3.2 or newer, `set -euo pipefail` welcome):
#   . scripts/ops/lib/port-forward.sh
#   trap pf_stop_all EXIT             # or call pf_stop_all from the script's own trap
#   pf_start kubectl -n auth -- service/openfga 8080 || exit 1
#   url="http://$pf_addr"
#
# pf_start <kubectl command...> -- <resource> <remote port>...
#   Runs `<kubectl command...> port-forward --address 127.0.0.1 <resource>
#   :<remote port>...` in the background. The command is a program and its
#   flags (`kubectl --context c --kubeconfig f -n ns`), never a shell function,
#   whose kubectl pf_stop could not reach. Once kubectl has reported a local
#   port for every remote port, it sets
#     pf_pid    the forward's pid
#     pf_ports  one local port per remote port, in their order
#     pf_port   the first of them, and pf_addr=127.0.0.1:<pf_port>
#     pf_log    the file kubectl writes to, which pf_stop deletes
#   and returns 0. When kubectl exits first, or reports no port within
#   PF_TIMEOUT seconds (default 90: kubectl itself waits up to a minute for a
#   running pod), it prints kubectl's output to stderr, sets pf_error to one
#   line saying why (kubectl's first, when it said anything), stops the
#   forward and returns 1.
#   Call it in the shell that uses the forward: in $(...) the variables stay
#   in the subshell, and so must the forward, stopped there with pf_stop.
# pf_stop <pid>   stop that forward and delete its log.
# pf_stop_all     stop every forward pf_start started. The helper sets no EXIT
#                 trap: the caller's own calls this.
#
# Ctrl-C, a harness timeout and a closed terminal signal a script's whole process
# group. Its EXIT trap may still need the forward, to delete what the script made
# through it, so the forward has a process group of its own and runs until
# pf_stop. Two consequences:
#   - A forward started in $(...) or ( ) stays in the script's group, and ends
#     with it: the script's trap does not know its pid.
#   - After a hangup during a $(...), bash 5 often skips the EXIT trap, and the
#     forward would outlive the script. pf_start gives a script that has no HUP
#     trap one that exits.

# Sourced again (by two libraries one script uses), it keeps track of the
# forwards already started.
if [ -z "${_pf_loaded:-}" ]; then
  _pf_loaded=1
  _pf_pids=()
  _pf_logs=()
  pf_pid="" pf_port="" pf_addr="" pf_log="" pf_error=""
  pf_ports=()
fi

# shellcheck disable=SC2034 # pf_pid, pf_addr and pf_log are the caller's results
pf_start() {
  local cmd=() locals=() resource remote log pid port deadline reason own_group=false timeout="${PF_TIMEOUT:-90}"
  pf_pid="" pf_port="" pf_addr="" pf_log="" pf_error=""
  pf_ports=()
  while [ $# -gt 0 ] && [ "$1" != -- ]; do
    cmd+=("$1")
    shift
  done
  [ $# -gt 0 ] && shift
  if [ "${#cmd[@]}" -eq 0 ] || [ $# -lt 2 ]; then
    pf_error="usage: pf_start <kubectl command...> -- <resource> <remote port>..."
    echo "pf_start: $pf_error" >&2
    return 2
  fi
  if [ "$(type -t "${cmd[0]}" || true)" != file ]; then
    pf_error="${cmd[0]} is not a program: pass kubectl and its flags, never a shell function"
    echo "pf_start: $pf_error" >&2
    return 2
  fi
  resource="$1"
  shift
  for remote in "$@"; do
    case "$remote" in
      '' | *[!0-9]*)
        pf_error="remote port '$remote' is not a number"
        echo "pf_start: $pf_error" >&2
        return 2
        ;;
    esac
    locals+=(":$remote")
  done

  # The background job opens the log itself, possibly after the first read
  # below: create it first, so that read never fails on a missing file.
  log="$(mktemp "${TMPDIR:-/tmp}/port-forward.XXXXXX")" || return 1
  # Under `set -m` a background job gets its own process group, and the script's
  # stdin unless told otherwise. An interactive shell has it on, and keeps it.
  case "$-" in *m*) ;; *) [ "$BASH_SUBSHELL" -gt 0 ] || own_group=true ;; esac
  if [ "$own_group" = true ]; then
    # A closed terminal can send a second hangup, which must not end the cleanup.
    [ -n "$(trap -p HUP)" ] || trap 'trap "" HUP; exit 129' HUP
    set -m
  fi
  "${cmd[@]}" port-forward --address 127.0.0.1 "$resource" "${locals[@]}" </dev/null >"$log" 2>&1 &
  pid=$!
  _pf_pids+=("$pid")
  _pf_logs+=("$log")
  [ "$own_group" = false ] || set +m

  deadline=$((SECONDS + timeout))
  while :; do
    pf_ports=()
    while [ "${#pf_ports[@]}" -lt "${#locals[@]}" ]; do
      port="$(awk -v nth="$((${#pf_ports[@]} + 1))" '
        $1 == "Forwarding" && $2 == "from" && $4 == "->" && $5 ~ /^[0-9]+$/ && NF == 5 &&
          index($3, "127.0.0.1:") == 1 && substr($3, 11) ~ /^[0-9]+$/ && ++n == nth { print substr($3, 11); exit }' "$log")"
      [ -n "$port" ] || break
      pf_ports+=("$port")
    done
    # Alive after its lines were read: a forward that said so and then died
    # holds no port any more.
    if ! kill -0 "$pid" 2>/dev/null; then
      reason="kubectl exited before it reported a local port for every remote port"
      break
    fi
    if [ "${#pf_ports[@]}" -eq "${#locals[@]}" ]; then
      pf_pid="$pid"
      pf_port="${pf_ports[0]}"
      pf_addr="127.0.0.1:$pf_port"
      pf_log="$log"
      return 0
    fi
    if [ "$SECONDS" -ge "$deadline" ]; then
      reason="kubectl reported no local port within ${timeout}s"
      break
    fi
    sleep 0.2
  done

  pf_ports=()
  pf_error="$(awk '!/^Forwarding from / && NF { print; exit }' "$log")"
  pf_error="${pf_error:-$reason}"
  {
    echo "error: port-forward to $resource ${locals[*]}: $reason. kubectl said:"
    sed 's/^/  /' "$log"
  } >&2
  pf_stop "$pid"
  return 1
}

pf_stop() {
  local i=0 pids=() logs=()
  while [ "$i" -lt "${#_pf_pids[@]}" ]; do
    if [ "${_pf_pids[$i]}" = "$1" ]; then
      kill "$1" 2>/dev/null || true
      wait "$1" 2>/dev/null || true
      rm -f "${_pf_logs[$i]}"
    else
      pids+=("${_pf_pids[$i]}")
      logs+=("${_pf_logs[$i]}")
    fi
    i=$((i + 1))
  done
  _pf_pids=(${pids[@]+"${pids[@]}"})
  _pf_logs=(${logs[@]+"${logs[@]}"})
  return 0
}

pf_stop_all() {
  while [ "${#_pf_pids[@]}" -gt 0 ]; do
    pf_stop "${_pf_pids[0]}"
  done
  return 0
}
