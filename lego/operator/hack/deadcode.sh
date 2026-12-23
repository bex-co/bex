#!/usr/bin/env bash
# Whole-program unreachable-code check over the lego/ workspace, run by
# `make lint`. Prints every unreachable lego/ function and exits 1 when there
# is one, or when an analysis fails.
#
#   bash hack/deadcode.sh <deadcode-binary> [backend|operator|cli ...]
#
# With no module it analyses all three. scripts/ship-gates.sh names only the
# modules a push touches (scripts/go_lint_gate.py, w22/m1221).
#
# One analysis of backend + operator + cli together peaked at 8 GB and was
# OOM-killed on about half the CI runs (w1/m174), which silently turned the
# check off. The workspace import graph keeps a split from missing anything the
# single run caught: cli imports no other lego module and none imports it, and
# backend and operator never import each other, so each is analysed from its
# own roots and reports only its own packages (and their external _test
# packages). types is the one shared module: a types function is unreachable
# only if neither backend nor operator reaches it, so only the types findings
# both runs report are kept, and a run without both reports none rather than
# half-checked ones. Runs are sequential and GOMEMLIMIT makes each collect
# early, yet the backend one alone peaked at 5.7 GB RSS on a Mac (w22/m1221).
# One heavy analysis runs at a time on the machine (scripts/heavy_lock.py):
# another waits here.
set -uo pipefail

usage="usage: hack/deadcode.sh <deadcode-binary> [backend|operator|cli ...]"
deadcode="${1:?$usage}"
shift
modules=("$@")
[ "${#modules[@]}" -gt 0 ] || modules=(backend operator cli)
for module in "${modules[@]}"; do
  case "$module" in
    backend | operator | cli) ;;
    *) echo "deadcode: unknown module $module; $usage" >&2 && exit 2 ;;
  esac
done
cd "$(dirname "$0")/../.." || exit 1 # lego/, where the go.work lives
[ -n "${BEX_HEAVY_LOCK_HELD:-}" ] || exec python3 -B ../scripts/heavy_lock.py bash operator/hack/deadcode.sh "$deadcode" "${modules[@]}"
export GOMEMLIMIT="${GOMEMLIMIT:-3GiB}"
prefix='^github.com/bex-co/bex/lego'

# analyse <module> <reported packages regex>: the module's findings on stdout.
analyse() {
  local out status
  out="$("$deadcode" -tags=e2e -test -filter="$prefix/($2)(_test)?(/|$)" "./$1/..." 2>&1)"
  status=$?
  if [ "$status" -ne 0 ]; then
    echo "deadcode: the $1 analysis failed (exit $status)" >&2
    if [ "$status" -gt 128 ]; then
      echo "deadcode: killed by signal $((status - 128)); 9 is usually the out-of-memory killer" >&2
    fi
    printf '%s\n' "$out" >&2
    return 1
  fi
  printf '%s' "$out"
}

selected() { [[ " ${modules[*]} " == *" $1 "* ]]; }
rc=0 backend="" operator="" cli=""
if selected backend; then backend="$(analyse backend 'backend|types')" || rc=1; fi
if selected operator; then operator="$(analyse operator 'operator|types')" || rc=1; fi
if selected cli; then cli="$(analyse cli cli)" || rc=1; fi

findings="$(
  {
    grep -v '^types/' <<<"$backend"
    grep -v '^types/' <<<"$operator"
    printf '%s\n' "$cli"
    comm -12 <(grep '^types/' <<<"$backend" | sort) <(grep '^types/' <<<"$operator" | sort)
  } | sed '/^$/d'
)"
if [ -n "$findings" ]; then
  printf '%s\n' "$findings"
  rc=1
fi
exit "$rc"
