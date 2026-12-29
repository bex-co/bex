#!/usr/bin/env bash
# What a script starts on the machine it runs on listens on 127.0.0.1: every
# published container port, bex-api listener and stub server in scripts/*.sh
# names its address. (scripts/dev-env.test.sh reads the addresses a dev-N's
# bex-api is started with.)
#
#   bash scripts/loopback-listeners.test.sh   # exits 0 on pass
set -euo pipefail
cd "$(dirname "$0")/.."

# Not listeners of this machine: a Docker inside a sandbox, a fixture's text, a
# Pod's server that its Service must reach.
ELSEWHERE="scripts/sandbox-docker-save-check.sh
scripts/sandbox-docker-spike.sh
scripts/image-pin-validate.test.sh
scripts/alerts-verify.sh
scripts/loopback-listeners.test.sh"

# open_listeners FILE... — each listener that names no address, as file:line:text.
open_listeners() {
  grep -HnoE -- "(-p|--publish)[ =][\"']?[\$0-9{][^[:space:]/]*:[0-9]+" "$@" |
    grep -vE -- "(-p|--publish)[ =][\"']?127\.0\.0\.1:" || true
  grep -HnoE "[A-Z_]+_ADDR=[\"']?(0\.0\.0\.0)?:[^[:space:]]*|Server\(\([\"'](0\.0\.0\.0)?[\"'],.*" "$@" || true
}

fails=0
check() { # desc  got  want
  if [ "$2" = "$3" ]; then echo "    ok: $1"; else
    printf 'FAIL: %s (want %s, got %s)\n' "$1" "${3:-nothing}" "$2" >&2
    fails=$((fails + 1))
  fi
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
cat >"$tmp/open.sh" <<'SH'
docker run -d -p 4444:4444 image
docker run -d -p 127.0.0.1:4444:4444 -p "$PORT:5432" image
BEX_API_ADDR=":$PORT" ./bex-api
http.server.HTTPServer(('0.0.0.0', port), Stub).serve_forever()
SH
cat >"$tmp/closed.sh" <<'SH'
docker run -d -p 127.0.0.1:4444:4444 -p "127.0.0.1:$PORT:5432" -p 127.0.0.1::9000 image
BEX_API_ADDR="127.0.0.1:$PORT" ./bex-api
http.server.HTTPServer((host, port), Stub).serve_forever()
SH
check "each kind of open listener is found" "$(open_listeners "$tmp/open.sh" | wc -l | tr -d ' ')" 4
check "one that names 127.0.0.1 is not" "$(open_listeners "$tmp/closed.sh")" ""

scripts=()
while IFS= read -r script; do scripts+=("$script"); done \
  < <(git ls-files 'scripts/*.sh' | grep -vxF "$ELSEWHERE")
check "no script starts a listener on every address" "$(open_listeners "${scripts[@]}")" ""

exit "$((fails > 0))"
