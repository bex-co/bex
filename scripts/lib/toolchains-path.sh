#!/usr/bin/env bash
# Local Node and Go toolchains on PATH (w36/001, w5/227).
#
# Dev hosts install Node under ~/.local/toolchains/node-<version>/bin, Go under
# ~/.local/toolchains/go/bin and corepack shims such as yarn under
# ~/.local/toolchains/bin, and a non-interactive shell may leave them off PATH:
# a bare `npx` there exits 127.
#
#   . scripts/lib/toolchains-path.sh
#   toolchains_path npx yarn go
#
# toolchains_path TOOL... appends to PATH, and exports it, the newest
# node-*/bin holding npx or yarn (natural version order, so v22.10.0 beats
# v22.9.0; node/bin when there is none), the shared bin/ when it holds npx,
# yarn, go or a TOOL (kubectl, helm, yq and promtool live there, w37/040),
# go/bin and ~/go/bin (kind), each that exists and is not on PATH yet. It does
# so only when one of TOOL is missing from PATH, and only after what PATH
# holds, so a caller's own tool still wins.
toolchains_path() {
  local tool missing=0 toolchain_bin
  [ -n "${HOME:-}" ] && [ -d "$HOME/.local/toolchains" ] || return 0
  for tool in "$@"; do
    command -v "$tool" >/dev/null 2>&1 || missing=1
  done
  [ "$missing" = 1 ] || return 0
  while IFS= read -r toolchain_bin; do
    [ -n "$toolchain_bin" ] || continue
    case ":${PATH:-}:" in
      *":$toolchain_bin:"*) ;;
      *) PATH="${PATH:+${PATH}:}$toolchain_bin" ;;
    esac
  done < <(
    python3 -B - "$HOME/.local/toolchains" "$HOME/go/bin" "$@" <<'PY'
import os, re, sys

root, user_gobin, wanted = sys.argv[1], sys.argv[2], tuple(sys.argv[3:])

def has_tool(bindir, tools=("npx", "yarn")):
    return any(
        os.path.isfile(os.path.join(bindir, tool)) and os.access(os.path.join(bindir, tool), os.X_OK)
        for tool in tools
    )

def version_key(name):
    return [(1, int(tok)) if tok.isdigit() else (0, tok) for tok in re.split(r"(\d+)", name)]

node_dirs = []
try:
    entries = os.listdir(root)
except OSError:
    entries = []
for name in entries:
    if name.startswith("node-"):
        bindir = os.path.join(root, name, "bin")
        if os.path.isdir(bindir) and has_tool(bindir):
            node_dirs.append((version_key(name), bindir))
node_dirs.sort(key=lambda item: item[0], reverse=True)
if node_dirs:
    print(node_dirs[0][1])
else:
    fallback = os.path.join(root, "node", "bin")
    if os.path.isdir(fallback) and has_tool(fallback):
        print(fallback)

shared_bin = os.path.join(root, "bin")
if os.path.isdir(shared_bin) and has_tool(shared_bin, ("npx", "yarn", "go") + wanted):
    print(shared_bin)

go_bin = os.path.join(root, "go", "bin")
if os.path.isdir(go_bin) and has_tool(go_bin, ("go",)):
    print(go_bin)

if os.path.isdir(user_gobin):
    print(user_gobin)
PY
  )
  export PATH
}
