#!/usr/bin/env bash
# Load and change an operator `.env`: refuse one that other local users or
# processes could read, and never leave one half written (w3/m173 t006;
# docs/ADR079-security-review-round18.md finding 1). `.env` holds the OpenBao root
# token and unseal keys, the Hetzner token and the Terraform state credentials;
# bex_set_env writes it 0600, but a copy made any other way inherits the umask
# (0644) and stays world-readable.
#
# This file is sourced, by bash or zsh. Load sites run from the repository root:
#   . scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
#
# bex_load_env is the only sanctioned way to load .env (scripts/ops/env-file.test.sh
# fails on a direct `source`); it exports every assignment, as the `set -a`
# blocks it replaced did. Then it loads what is no secret (bex_load_config,
# infra/ops.conf), which is all it does where there is no .env, as in CI.
# bex_set_env is the only sanctioned way to change .env (the same test).
# The guard alone passes a missing file and fails a file with any group or other
# permission bit, naming the exact fix.
bex_env_file_guard() {
  local file="$1" mode
  [ -e "$file" ] || return 0
  # GNU stat first (Linux runners); BSD stat (macOS) when -c is unsupported.
  # -L: the mode of the file that is loaded, also when .env is a link to it.
  mode="$(stat -L -c '%a' "$file" 2>/dev/null || stat -L -f '%Lp' "$file" 2>/dev/null)" || {
    echo "ERROR: cannot read the permissions of $file" >&2
    return 1
  }
  if (( 8#$mode & 8#077 )); then
    echo "ERROR: $file is readable by other users (mode $mode); it holds production credentials." >&2
    echo "       Fix: chmod 600 $file   (docs/ADR079-security-review-round18.md finding 1)" >&2
    return 1
  fi
}

bex_load_env() {
  local file="$1" rc
  if [ -f "$file" ]; then
    bex_env_file_guard "$file" || return 1
    set -a
    # shellcheck disable=SC1090
    . "$file"
    rc=$?
    set +a
    [ "$rc" -eq 0 ] || return "$rc"
  fi
  bex_load_config
}

# bex_set_env FILE [NAME=VALUE ...] sets each NAME in FILE: in place of the lines
# that assign it, or at the end. It writes the whole new text to a copy beside
# FILE, which only its owner can read, and renames that over FILE. If any step
# fails, FILE stays as it was, so names set in one call, such as a key's two
# halves, are recorded together or not at all. Without a NAME it only proves that
# this works, for a caller about to mint a key that is shown once. A link stays a
# link: the file it points to is replaced. No value is printed, or is an argument
# of a command, which ps would show.
bex_set_env() {
  local file="$1"
  shift
  BEX_SET_ENV_FILE="$file" BEX_SET_ENV_LINES="$(printf '%s\n' "$@")" python3 -c '
import os, stat, sys, tempfile

def name(line):
    return line.partition(b"=")[0]

shown = os.environ["BEX_SET_ENV_FILE"]
path = os.path.realpath(os.environb[b"BEX_SET_ENV_FILE"])
given = {name(line): line + b"\n" for line in os.environb[b"BEX_SET_ENV_LINES"].split(b"\n") if line}
copy = None
try:
    old = []
    if os.path.lexists(path):
        if not stat.S_ISREG(os.stat(path).st_mode):
            sys.exit(f"ERROR: {shown} is not a regular file")
        with open(path, "rb") as f:
            old = f.read().splitlines(True)
    new = [given.get(name(line), line) for line in old]
    added = [line for key, line in given.items() if key not in map(name, old)]
    if added and new and not new[-1].endswith(b"\n"):
        new[-1] += b"\n"
    # Named *.env, which .gitignore covers, should a kill leave it behind.
    fd, copy = tempfile.mkstemp(b".env", b".", os.path.dirname(path))
    with os.fdopen(fd, "wb") as f:
        f.writelines(new + added)
        f.flush()
        os.fsync(f.fileno())
    os.replace(copy, path)
    copy = None
except OSError as e:
    sys.exit(f"ERROR: cannot write {shown}, which stays as it was: {e.strerror}")
finally:
    if copy:
        os.unlink(copy)
'
}

bex_config_dir="$(CDPATH='' cd "$(dirname "${BASH_SOURCE[0]:-$0}")/../../../infra" 2>/dev/null && pwd)" || bex_config_dir=""

# bex_load_config exports each setting of infra/ops.local.conf and infra/ops.conf
# that has no value yet, the local file first. The lines are read as data, never
# run: jobs that hold credentials read them too.
bex_load_config() {
  local file line name value n
  [ -n "$bex_config_dir" ] || return 0
  for file in "$bex_config_dir/ops.local.conf" "$bex_config_dir/ops.conf"; do
    [ -f "$file" ] || continue
    n=0
    while IFS= read -r line || [ -n "$line" ]; do
      n=$((n + 1))
      case "$line" in '' | '#'*) continue ;; esac
      name="${line%%=*}"
      value="${line#*=}"
      case "$name" in
        [!A-Z]* | *[!A-Z0-9_]* | "$line")
          echo "ERROR: $file line $n is not NAME=value" >&2
          return 1
          ;;
      esac
      # shellcheck disable=SC2088 # the two characters as written, expanded here
      case "$value" in '~/'*) value="$HOME/${value#??}" ;; esac
      eval "[ -n \"\${$name:-}\" ]" || export "$name=$value"
    done <"$file"
  done
}
