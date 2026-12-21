#!/usr/bin/env bash
# Self-test for scripts/prettier-md.sh (w5/227), with stub npx binaries that
# log where they ran and with what, so no network or Node is needed:
#   - with npx off PATH it runs the newest ~/.local/toolchains/node-*/bin npx,
#     in natural version order (v22.10.0 beats v22.9.0);
#   - an npx already on PATH wins over the toolchains;
#   - paths are passed as given, from the caller's directory, and no paths
#     means "**/*.md" from the repository root;
#   - prettier's exit status is the script's, and no npx anywhere is exit 127;
#   - it pins the prettier version docs.yml and ship-gates.sh check with.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
script="$root/scripts/prettier-md.sh"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fails=0
fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

# A PATH holding only what the script itself needs, so no host npx is on it.
mkdir -p "$tmp/sys" "$tmp/explicit" "$tmp/caller"
for tool in python3 dirname; do
  ln -s "$(command -v "$tool")" "$tmp/sys/$tool"
done
stub() { # <path> <label> [exit status]
  mkdir -p "$(dirname "$1")"
  printf '#!/bin/sh\necho "%s|$PWD|$*" >>"%s"\nexit %s\n' "$2" "$tmp/npx.log" "${3:-0}" >"$1"
  chmod +x "$1"
}
toolchains="$tmp/home/.local/toolchains"
for v in v20.9.0 v22.9.0 v22.10.0; do stub "$toolchains/node-$v/bin/npx" "node-$v"; done
mkdir -p "$toolchains/node-v23.0.0/bin" # a newer Node without npx is skipped
stub "$tmp/explicit/npx" explicit

run() { # <PATH> <HOME> [args...]; runs from $tmp/caller, logs to $tmp/npx.log
  local path=$1 home=$2
  shift 2
  rm -f "$tmp/npx.log"
  rc=0
  (cd "$tmp/caller" && PATH="$path" HOME="$home" "$BASH" "$script" "$@") 2>"$tmp/err" || rc=$?
}
logged() { cat "$tmp/npx.log" 2>/dev/null || true; }

run "$tmp/sys" "$tmp/home" docs/a.md "b c.md"
[ "$rc" = 0 ] || fail "toolchain npx: exit $rc: $(cat "$tmp/err")"
want="node-v22.10.0|$tmp/caller|--yes prettier@3.4.2 --write docs/a.md b c.md"
[ "$(logged)" = "$want" ] || fail "toolchain npx: want '$want', got '$(logged)'"

run "$tmp/sys" "$tmp/home"
want="node-v22.10.0|$root|--yes prettier@3.4.2 --write **/*.md"
[ "$(logged)" = "$want" ] || fail "no paths: want '$want', got '$(logged)'"

run "$tmp/explicit:$tmp/sys" "$tmp/home" x.md
want="explicit|$tmp/caller|--yes prettier@3.4.2 --write x.md"
[ "$(logged)" = "$want" ] || fail "an npx on PATH must win: want '$want', got '$(logged)'"

stub "$tmp/failing/npx" failing 2
run "$tmp/failing:$tmp/sys" "$tmp/home" x.md
[ "$rc" = 2 ] || fail "prettier's exit status 2 must be the script's, got $rc"

run "$tmp/sys" "$tmp/nohome" x.md
[ "$rc" = 127 ] || fail "no npx anywhere: want exit 127, got $rc"
grep -q 'install Node' "$tmp/err" || fail "no npx anywhere: unhelpful message: $(cat "$tmp/err")"
[ -z "$(logged)" ] || fail "no npx anywhere: something ran: $(logged)"

pinned=$(grep -o 'prettier@[0-9][0-9.]*' "$script" | sort -u)
for f in .github/workflows/docs.yml scripts/ship-gates.sh; do
  theirs=$(grep -o 'prettier@[0-9][0-9.]*' "$root/$f" | sort -u)
  [ "$pinned" = "$theirs" ] || fail "prettier-md.sh pins '$pinned' but $f checks with '$theirs'"
done

if [ "$fails" -gt 0 ]; then
  echo "prettier-md.test.sh: $fails failure(s)" >&2
  exit 1
fi
echo "prettier-md.test.sh: ok"
