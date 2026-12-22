#!/usr/bin/env bash
# gitops-validate.sh compares sorted captures with text it spells out, so its
# sorts must collate as C in every caller's locale (w5/231). Under zh_CN.UTF-8
# or en_US.UTF-8, `aliases:` sorts before `aliases-default:`, and the
# static-site alias binding check failed on a correct tree.
#
# This runs that check's sort after the script's own preamble (everything
# before it sources its first check, scripts/gitops-checks/) under a locale that collates differently from C:
# an installed one, or en_US.UTF-8 compiled into a temporary LOCPATH. It skips
# only when neither exists.
set -euo pipefail
cd "$(dirname "$0")/.."

script=scripts/gitops-validate.sh
preamble="$(sed '/^\. scripts\/gitops-checks\//,$d' "$script")"
# grep reads the files itself: behind `cat … | grep -m1`, pipefail failed the
# capture whenever cat was still writing when grep stopped at its match.
expected_line="$(grep -h '^expected_alias_binding_shape=' "$script" scripts/gitops-checks/*.sh)" || {
  echo "FAIL: $script and its checks no longer spell out expected_alias_binding_shape; point this test at another sorted comparison" >&2
  exit 1
}
expected_line="${expected_line%%$'\n'*}"
expected_alias_binding_shape=""
eval "$expected_line"
c_order="$(printf '%s\n' "$expected_alias_binding_shape" | LC_ALL=C sort)"
[ "$c_order" = "$expected_alias_binding_shape" ] || {
  echo "FAIL: $script's expected alias binding shape is not in C order" >&2
  exit 1
}

# collates_apart LOCALE: LOCALE orders the expected lines unlike C.
collates_apart() {
  [ "$(printf '%s\n' "$expected_alias_binding_shape" | LC_ALL="$1" sort 2>/dev/null)" != "$c_order" ]
}

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
loc=""
while IFS= read -r candidate; do
  case "$candidate" in C | C.* | POSIX) continue ;; esac
  if collates_apart "$candidate"; then
    loc="$candidate"
    break
  fi
done < <(locale -a 2>/dev/null || true)
if [ -z "$loc" ] && command -v localedef >/dev/null \
  && localedef -i en_US -f UTF-8 "$tmp/en_US.UTF-8" >/dev/null 2>&1; then
  export LOCPATH="$tmp"
  collates_apart en_US.UTF-8 && loc=en_US.UTF-8
fi
if [ -z "$loc" ]; then
  echo "SKIP: no locale here collates differently from C (locale -a, localedef)"
  exit 0
fi

# The check's own capture: the two binding lines, fed in reverse, then sorted.
# shellcheck disable=SC2016 # expanded by the bash -c below, not here
check='got="$(printf "%s\n" "$expected_alias_binding_shape" | tac | sort)"
[ "$got" = "$expected_alias_binding_shape" ] || {
  printf "FAIL: under %s, %s sorts the alias bindings as\n%s\n" "$TEST_LOCALE" "$0" "$got" >&2
  exit 1
}'
LANG="$loc" LC_ALL="$loc" TEST_LOCALE="$loc" \
  bash -c "$preamble"$'\n'"$expected_line"$'\n'"$check" "$script"
echo "PASS: $script sorts as C under $loc"
