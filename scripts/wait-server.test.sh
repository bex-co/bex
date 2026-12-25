#!/usr/bin/env bash
# Self-test for scripts/lib/wait-server.sh, with a real local server and
# processes that stand in for ones that die or hang:
#   - a server that answers passes, with nothing on stderr;
#   - one that exits fails at once, with the end of its log;
#   - one that never answers fails after its attempts, with the end of its log.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
# shellcheck source=scripts/lib/wait-server.sh
. "$root/scripts/lib/wait-server.sh"
tmp=$(mktemp -d)
pids=()
cleanup() {
  for pid in "${pids[@]}"; do kill "$pid" 2>/dev/null || true; done
  rm -rf "$tmp"
}
trap cleanup EXIT
fails=0
check() { # what got want
  if [ "$2" = "$3" ]; then echo "  ok    $1"; else echo "  FAIL  $1: got '$2', want '$3'" >&2; fails=$((fails + 1)); fi
}
seq -f 'line %g' 60 >"$tmp/log"
echo "the reason" >>"$tmp/log"

# The kernel picks the port, so nothing here can clash with a running server.
python3 -u - >"$tmp/port" 2>/dev/null <<'PY' &
import http.server
server = http.server.HTTPServer(("127.0.0.1", 0), http.server.SimpleHTTPRequestHandler)
print(server.server_port)
server.serve_forever()
PY
server=$!
pids+=("$server")
for _ in $(seq 1 50); do [ -s "$tmp/port" ] && break; sleep 0.1; done
up="http://127.0.0.1:$(cat "$tmp/port")/"
check "a server that answers" "$(wait_server "$up" 5 "$server" "$tmp/log" 2>&1 && echo ready)" "ready"

# Port 9 (discard) refuses the connection.
down=http://127.0.0.1:9/
true &
dead=$!
wait "$dead"
SECONDS=0
rc=0; out=$(wait_server "$down" 60 "$dead" "$tmp/log" 2>&1) || rc=$?
check "a server that exited fails" "$rc" 1
check "without waiting out its attempts" "$([ "$SECONDS" -lt 10 ] && echo fast)" "fast"
check "and says so" "$(grep -c 'never became ready: its server exited' <<<"$out")" 1
check "with the end of its log" "$(tail -n 1 <<<"$out")" "  | the reason"
check "and only the end" "$(grep -cx '  | line 1' <<<"$out")" 0

sleep 60 &
hung=$!
pids+=("$hung")
rc=0; out=$(wait_server "$down" 2 "$hung" "$tmp/log" 2>&1) || rc=$?
check "a server that never answers fails" "$rc:$(grep -c 'no answer after 2 tries' <<<"$out")" "1:1"

[ "$fails" = 0 ] || exit 1
echo "wait-server.test: ok"
