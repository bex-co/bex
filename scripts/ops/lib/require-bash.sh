# shellcheck shell=bash
# require_bash MAJOR: stop, saying why, when the running bash is older.
#
#   . scripts/ops/lib/require-bash.sh
#   require_bash 4
#
# macOS ships bash 3.2 as /bin/bash. `declare -A` fails there with "invalid
# option", `wait -n` returns without waiting and $EPOCHREALTIME is unset, and
# none of them names the cause. scripts/test_require_bash.py fails for a script
# that uses such a feature and does not call this.
require_bash() {
  [ "${BASH_VERSINFO[0]}" -lt "$1" ] || return 0
  echo "$0: needs bash $1 or newer; this is bash $BASH_VERSION. On macOS: brew install bash, then PATH=\"\$(brew --prefix)/bin:\$PATH\" bash $0" >&2
  exit 1
}
