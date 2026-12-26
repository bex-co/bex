#!/usr/bin/env bash
# Self-test for scripts/npx.sh and the .mcp.json launch that runs it, with stub
# npx binaries that log where they ran and with what, then answer stdin on
# stdout as an MCP server does, so no network or Node is needed:
#   - with npx off PATH it runs the ~/.local/toolchains one;
#   - stdout is npx's alone, stdin reaches it, and its exit status is the
#     script's;
#   - an npx already on PATH wins, and .mcp.json's launch then needs neither
#     the script nor a git checkout;
#   - no npx anywhere is exit 127, with nothing on stdout;
#   - .mcp.json's launch works from the root and from a subdirectory, stays in
#     the caller's directory and passes the server's arguments as written, then
#     the init script by a path that exists: the server does not start without it;
#   - the QA skill installs the browser build of the server .mcp.json pins.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
script="$root/scripts/npx.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fails=0
fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

# A PATH holding only what the launch itself needs, so no host npx is on it.
mkdir -p "$tmp/sys" "$tmp/explicit" "$tmp/caller"
for tool in bash python3 dirname git; do
  ln -s "$(command -v "$tool")" "$tmp/sys/$tool"
done
stub() { # <path> <label> [exit status]
  mkdir -p "$(dirname "$1")"
  cat >"$1" <<STUB
#!/bin/sh
{ printf '%s|%s|' "$2" "\$PWD"; printf '<%s>' "\$@"; } >"$tmp/npx.log"
IFS= read -r line
printf 'reply to %s\n' "\$line"
exit ${3:-0}
STUB
  chmod +x "$1"
}
stub "$tmp/home/.local/toolchains/node-v22.10.0/bin/npx" toolchain
stub "$tmp/explicit/npx" explicit 3

run() { # <PATH> <HOME> <directory> <command...>; sets rc, out and log
  local path=$1 home=$2 dir=$3
  shift 3
  rm -f "$tmp/npx.log"
  rc=0
  (cd "$dir" && printf 'ping\n' | PATH="$path" HOME="$home" "$@") >"$tmp/out" 2>"$tmp/err" || rc=$?
  out=$(cat "$tmp/out")
  log=$(cat "$tmp/npx.log" 2>/dev/null || true)
}
expect() { # <case> <exit status> <stdout> <npx log>
  [ "$rc" = "$2" ] || fail "$1: want exit $2, got $rc: $(cat "$tmp/err")"
  [ "$out" = "$3" ] || fail "$1: want stdout '$3', got '$out'"
  [ "$log" = "$4" ] || fail "$1: want npx to log '$4', got '$log'"
}

run "$tmp/sys" "$tmp/home" "$tmp/caller" bash "$script" pkg@1.2.3 "b c"
expect "toolchain npx" 0 "reply to ping" "toolchain|$tmp/caller|<pkg@1.2.3><b c>"

run "$tmp/explicit:$tmp/sys" "$tmp/home" "$tmp/caller" bash "$script" pkg
expect "an npx on PATH must win, with its exit status" 3 "reply to ping" "explicit|$tmp/caller|<pkg>"

run "$tmp/sys" "$tmp/nohome" "$tmp/caller" bash "$script" pkg
expect "no npx anywhere" 127 "" ""
grep -q 'install Node' "$tmp/err" || fail "no npx anywhere: unhelpful message: $(cat "$tmp/err")"

# The launch as an agent runs it: the command and arguments .mcp.json names.
launch=()
while IFS= read -r -d '' word; do launch+=("$word"); done < <(
  python3 -c 'import json, sys
s = json.load(open(sys.argv[1]))["mcpServers"]["playwright"]
sys.stdout.write("".join(w + "\0" for w in [s["command"], *s["args"]]))' "$root/.mcp.json"
)
server="" pinned=""
for word in "${launch[@]}"; do
  case "$word" in @playwright/mcp@*) pinned=$word ;; esac
  [ -z "$pinned" ] || server="$server<$word>"
done
[ -n "$pinned" ] || fail ".mcp.json names no @playwright/mcp@<version>"

init="$root/scripts/mcp-browser-init.js"
[ -f "$init" ] || fail "$init is missing"
for dir in "$root" "$root/scripts/lib"; do
  run "$tmp/sys" "$tmp/home" "$dir" "${launch[@]}"
  expect ".mcp.json from $dir" 0 "reply to ping" "toolchain|$dir|$server<--init-script><$init>"
done

run "$tmp/explicit:$tmp/sys" "$tmp/home" "$tmp/caller" "${launch[@]}"
expect ".mcp.json with npx on PATH, outside a checkout" 3 "reply to ping" "explicit|$tmp/caller|$server"

skill=.claude/skills/qa-find-bugs/SKILL.md
installs=$(grep -o '@playwright/mcp@[0-9][0-9.]* install-browser' "$root/$skill" | sort -u || true)
[ "$installs" = "$pinned install-browser" ] || fail "$skill installs the browser of '$installs', but .mcp.json starts '$pinned'"

if [ "$fails" -gt 0 ]; then
  echo "npx.test.sh: $fails failure(s)" >&2
  exit 1
fi
echo "npx.test.sh: ok"
