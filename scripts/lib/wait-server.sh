#!/usr/bin/env bash
# wait-server.sh — wait for a server this script started, and say why it is not
# there. Source it:
#
#   . scripts/lib/wait-server.sh
#   wait_server URL ATTEMPTS PID LOG
#
# Returns 0 once URL answers with a status below 400. A server that exits, or
# has not answered after ATTEMPTS tries a second apart, fails with the end of
# its LOG: the callers delete that log as they exit, and a dead server would
# otherwise only show as a URL that "never became ready".
wait_server() {
  local url=$1 attempts=$2 pid=$3 log=$4 why
  for _ in $(seq 1 "$attempts"); do
    curl -sf -m 30 -o /dev/null "$url" && return 0
    kill -0 "$pid" 2>/dev/null || { why="its server exited"; break; }
    sleep 1
  done
  {
    echo "error: $url never became ready: ${why:-no answer after $attempts tries}. The end of the server's log:"
    tail -n 40 "$log" | sed 's/^/  | /'
  } >&2
  return 1
}
