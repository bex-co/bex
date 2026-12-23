#!/usr/bin/env bash
# Whole-program reachability checks over the lego/ workspace, run by `make
# lint`. Prints every lego/ function nothing calls and every one only tests
# call, and exits 1 when there is one, when an exception is wrong, or when an
# analysis fails.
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
#
# Each module is analysed twice. The first analysis counts tests as callers
# (-test) and finds what nothing calls. The second analyses the production
# build alone (GOOS=linux, no tests) and finds what only tests call: a passing
# test of such a function says nothing about the code that runs (w22/m1219).
# It leaves out the test-support packages (a name ending in test, testenv,
# fakes3, fakekeys, validationcorpus), which exist for tests, and the
# functions hack/deadcode-test-only.txt lists with the reason each stays. An
# entry without a reason, or one the analysis no longer reports, fails too.
# It adds about half again: 46 s beside the first analyses' 87 s on an M-series
# Mac (w22/m1219).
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

exceptions=operator/hack/deadcode-test-only.txt
support='^([^:]*/)?([a-z0-9]*test|testenv|fakes3|fakekeys|validationcorpus)/'

# analyse <module> <reported packages regex> <analysis> <command ...>: the
# module's findings on stdout.
analyse() {
  local module="$1" packages="$2" analysis="$3" out status
  shift 3
  out="$("$@" -filter="$prefix/($packages)(_test)?(/|$)" "./$module/..." 2>&1)"
  status=$?
  if [ "$status" -ne 0 ]; then
    echo "deadcode: the $module ${analysis:+$analysis }analysis failed (exit $status)" >&2
    if [ "$status" -gt 128 ]; then
      echo "deadcode: killed by signal $((status - 128)); 9 is usually the out-of-memory killer" >&2
    fi
    printf '%s\n' "$out" >&2
    return 1
  fi
  printf '%s' "$out"
}

# merge <backend> <operator> <cli>: the findings of one kind of analysis, a
# types one only when backend and operator both report it.
merge() {
  {
    grep -v '^types/' <<<"$1"
    grep -v '^types/' <<<"$2"
    printf '%s\n' "$3"
    comm -12 <(grep '^types/' <<<"$1" | sort) <(grep '^types/' <<<"$2" | sort)
  } | sed '/^$/d'
}

selected() { [[ " ${modules[*]} " == *" $1 "* ]]; }
rc=0 judged=" "
backend="" operator="" cli="" backend_prod="" operator_prod="" cli_prod=""
if selected backend; then
  backend="$(analyse backend 'backend|types' "" "$deadcode" -tags=e2e -test)" || rc=1
  backend_prod="$(analyse backend 'backend|types' production env GOOS=linux "$deadcode")" && judged+="backend " || rc=1
fi
if selected operator; then
  operator="$(analyse operator 'operator|types' "" "$deadcode" -tags=e2e -test)" || rc=1
  operator_prod="$(analyse operator 'operator|types' production env GOOS=linux "$deadcode")" && judged+="operator " || rc=1
fi
if selected cli; then
  cli="$(analyse cli cli "" "$deadcode" -tags=e2e -test)" || rc=1
  cli_prod="$(analyse cli cli production env GOOS=linux "$deadcode")" && judged+="cli " || rc=1
fi
if [[ "$judged" == *" backend "* && "$judged" == *" operator "* ]]; then judged+="types "; fi

findings="$(merge "$backend" "$operator" "$cli")"
if [ -n "$findings" ]; then
  printf '%s\n' "$findings"
  rc=1
fi

# What only tests call: the production build's findings that the test-counting
# analysis does not also report, outside the test-support packages, checked
# against the exception list. A module whose analysis failed judges none of
# its entries stale.
merge "$backend_prod" "$operator_prod" "$cli_prod" |
  { grep -vxF -f <(printf '%s\n' "$findings") || true; } | { grep -Ev "$support" || true; } |
  awk -v list="$exceptions" -v judged="$judged" '
    FILENAME == list {
      if ($0 ~ /^[ \t]*(#|$)/) next
      reason = $0
      sub(/^[ \t]*[^ \t]+[ \t]*/, "", reason)
      if (reason == "") { printf "%s:%d: %s: give the reason it stays\n", list, FNR, $1; bad = 1 }
      if ($1 in line) { printf "%s:%d: %s is listed twice\n", list, FNR, $1; bad = 1 }
      if ($1 !~ /^(backend|operator|cli|types)\//) { printf "%s:%d: %s is in no module this checks\n", list, FNR, $1; bad = 1 }
      line[$1] = FNR
      keys[++n] = $1
      next
    }
    {
      # backend/internal/x/x.go:1:6: unreachable func: T.f -> backend/internal/x.T.f
      key = $1
      sub(/\/[^\/]*$/, "", key)
      key = key "." $NF
      reported[key] = 1
      if (key in line) next
      sub(/ unreachable func: /, " only tests call func: ")
      print
      only = 1
    }
    END {
      for (i = 1; i <= n; i++) {
        module = keys[i]
        sub(/\/.*/, "", module)
        if (!(keys[i] in reported) && index(judged, " " module " ")) {
          printf "%s:%d: %s: stale, nothing reports it only tests call: remove the line\n", list, line[keys[i]], keys[i]
          bad = 1
        }
      }
      if (only) {
        print "deadcode: move a function only tests call into a _test.go file, point its tests at what production calls, or list it with its reason in " list > "/dev/stderr"
      }
      exit (bad || only)
    }
  ' "$exceptions" - || rc=1
exit "$rc"
