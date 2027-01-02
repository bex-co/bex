#!/usr/bin/env bash
# Refuse an operator `.env` that other local users or processes could read
# (w3/m173 t006; docs/ADR079-security-review-round18.md finding 1). `.env`
# holds the OpenBao root token and unseal keys, the Hetzner token and the
# Terraform state credentials; scripts/ops/bao-init.sh writes it 0600, but a copy
# made any other way inherits the umask (0644) and stays world-readable. Every
# script that sources `.env` calls this guard first.
#
# This file is sourced, by bash or zsh. Load sites run from the repository root:
#   . scripts/ops/lib/env-file.sh && bex_load_env ./.env || exit 1
#
# bex_load_env is the only sanctioned way to load .env (scripts/ops/env-file.test.sh
# fails on a direct `source`); it exports every assignment, as the `set -a`
# blocks it replaced did. Then it loads what is no secret (bex_load_config,
# infra/ops.conf), which is all it does where there is no .env, as in CI.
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
