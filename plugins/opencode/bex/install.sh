#!/usr/bin/env bash
# Install or upgrade bex's OpenCode plugin from bex-co/bex, with git. The
# documented command runs the installer packgen generates from this file, which
# needs only curl or wget:
#   curl -fsSL https://raw.githubusercontent.com/bex-co/bex-opencode-plugin/main/install.sh | bash -s -- --enable-mcp
# This one keeps the command documented before it working (w4/797).
# Adapted from Render's install.sh (render-oss/render-opencode-plugin, MIT).
set -euo pipefail

REPOSITORY="${BEX_OPENCODE_PLUGIN_REPOSITORY:-https://github.com/bex-co/bex.git}"
PLUGIN_DIR="plugins/opencode/bex"
SOURCE_DIR=""
SETUP_ARGS=(setup --include-plugin)

usage() {
  cat <<'HELP'
Install or upgrade the bex OpenCode plugin from GitHub.
Requires Node.js 18+ or Bun, and git.

Usage: install.sh [options]

  --config-dir <path>  Target OpenCode config directory; defaults to OpenCode's XDG location.
  --source <path>      Use a local checkout of this plugin instead of downloading from GitHub.
  --enable-mcp        Add bex MCP config, preserving an existing entry unless forced.
  --force             Overwrite user-modified files and existing bex MCP config.
  --dry-run           Preview writes and removals without changing files.
  -h, --help          Show this help.

Unmodified bundled files update automatically. Modified files are preserved.
HELP
}

while [[ $# -gt 0 ]]; do
  case "$1" in
    --source|--config-dir)
      if [[ $# -lt 2 || -z "$2" || "$2" == --* ]]; then
        echo "$1 requires a path." >&2
        exit 1
      fi
      if [[ "$1" == "--source" ]]; then SOURCE_DIR="$2"; else SETUP_ARGS+=("$1" "$2"); fi
      shift 2
      ;;
    --force|--enable-mcp|--dry-run) SETUP_ARGS+=("$1"); shift ;;
    -h|--help) usage; exit 0 ;;
    *) echo "Unknown option: $1" >&2; usage >&2; exit 1 ;;
  esac
done

if command -v node >/dev/null 2>&1; then
  RUNTIME="node"
elif command -v bun >/dev/null 2>&1; then
  RUNTIME="bun"
else
  echo "Install requires Node.js 18+ or Bun for the shared asset installer." >&2
  exit 1
fi

if [[ -z "$SOURCE_DIR" ]]; then
  if ! command -v git >/dev/null 2>&1; then
    echo "Install requires git to fetch the plugin from $REPOSITORY." >&2
    exit 1
  fi
  INSTALL_TMP_DIR="$(mktemp -d)"
  trap 'rm -rf "$INSTALL_TMP_DIR"' EXIT
  git clone --quiet --depth 1 --filter=blob:none --sparse "$REPOSITORY" "$INSTALL_TMP_DIR/bex"
  git -C "$INSTALL_TMP_DIR/bex" sparse-checkout set "$PLUGIN_DIR"
  SOURCE_DIR="$INSTALL_TMP_DIR/bex/$PLUGIN_DIR"
fi

if [[ ! -f "$SOURCE_DIR/assets/setup.mjs" || ! -d "$SOURCE_DIR/assets/opencode" ]]; then
  echo "Could not find the bex installer and assets in $SOURCE_DIR." >&2
  exit 1
fi

"$RUNTIME" "$SOURCE_DIR/assets/setup.mjs" "${SETUP_ARGS[@]}"
echo "Restart OpenCode to load installed plugin, skills, commands, and agents."
