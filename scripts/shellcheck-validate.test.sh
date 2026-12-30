#!/usr/bin/env bash
# Self-test for shellcheck-validate.sh against a throwaway repository, with the
# pinned ShellCheck and this repository's .shellcheckrc.
set -euo pipefail
cd "$(dirname "$0")/.."
validator="$PWD/scripts/shellcheck-validate.sh"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
fail() {
  echo "FAIL: $*"
  exit 1
}

# The build it fetches is the one scripts.yml installs.
workflow=.github/workflows/scripts.yml
pin=$(sed -n 's/^  SHELLCHECK_VERSION: //p' "$workflow")
grep -qx "readonly version=$pin" "$validator" || fail "the validator does not pin scripts.yml's ShellCheck $pin"
grep -qF "platform=linux.aarch64 sha=$(sed -n 's/^  SHELLCHECK_LINUX_ARM64_SHA256: //p' "$workflow") " "$validator" \
  || fail "the validator's linux.aarch64 digest is not scripts.yml's"

repo="$work/repo"
mkdir -p "$repo/scripts/gitops-checks" "$repo/scripts/githooks" "$repo/scripts/lib" "$repo/.pm"
cp .shellcheckrc "$repo/"
git -C "$repo" init -q
put() { # <path> <line>...
  local path=$1
  shift
  printf '%s\n' "$@" >"$repo/$path"
  git -C "$repo" add "$path"
}
check() { SHELLCHECK_ROOT="$repo" bash "$validator" >"$work/out" 2>&1; }
passes() { check || fail "$1 failed: $(cat "$work/out")"; }
refuses() { # <what> <finding>
  if check; then fail "$1 passed"; fi
  grep -qF -- "$2" "$work/out" || fail "$1: no '$2' in: $(cat "$work/out")"
}

put scripts/githooks/pre-push '#!/bin/sh' 'echo ok'
# The caller reads what the library sets, whichever of them one run is given.
put scripts/lib/names.sh '# shellcheck shell=bash' 'greeting=hello' 'echo "$greeting"'
put scripts/reads.sh '#!/usr/bin/env bash' 'set -eu' '. "$(dirname "$0")/lib/names.sh"' 'echo "$greeting"'
# A shared check reads what an earlier one set, and one run alone does not.
put scripts/gitops-checks/one.sh '# shellcheck shell=bash' 'rendered=1'
put scripts/gitops-checks/two.sh '# shellcheck shell=bash' '[ "$rendered" = 1 ] || fail=1'
put scripts/gitops-validate.sh '#!/usr/bin/env bash' 'set -euo pipefail' 'fail=0' '. scripts/gitops-checks/one.sh' \
  '. scripts/gitops-checks/two.sh' 'exit "$fail"'
put .pm/evidence.sh '#!/usr/bin/env bash' 'unused=1'
passes "a clean tree"
grep -qx "shellcheck-validate: 6 shell scripts pass ShellCheck $pin and quiet_grep_guard.py" "$work/out" \
  || fail "the scripts were not counted: $(cat "$work/out")"

put scripts/new.sh '#!/usr/bin/env bash' 'unused=1'
refuses "a new script no list names" "scripts/new.sh:2:1: warning: unused appears unused"
put scripts/new.sh '#!/usr/bin/env bash' '# shellcheck disable=SC2034 # a caller reads it' 'unused=1'
passes "a finding with its reason"
put scripts/gitops-checks/two.sh '# shellcheck shell=bash' '[ "$renderd" = 1 ] || fail=1'
refuses "a misspelt variable in a shared check" "renderd is referenced but not assigned"
put scripts/gitops-checks/two.sh '# shellcheck shell=bash' '[ "$rendered" = 1 ] || fail=1'
# gitops-validate.sh is read once, through the run that reads its checks: its
# own findings still count.
put scripts/gitops-validate.sh '#!/usr/bin/env bash' 'set -euo pipefail' 'fail=0' '. scripts/gitops-checks/one.sh' \
  '. scripts/gitops-checks/two.sh' 'unused=1' 'exit "$fail"'
refuses "a finding in gitops-validate.sh itself" "scripts/gitops-validate.sh:6:1: warning: unused appears unused"
[ "$(grep -c 'gitops-validate.sh:6:1:' "$work/out")" = 1 ] || fail "gitops-validate.sh was read twice: $(cat "$work/out")"
put scripts/gitops-validate.sh '#!/usr/bin/env bash' 'set -euo pipefail' 'fail=0' '. scripts/gitops-checks/one.sh' \
  '. scripts/gitops-checks/two.sh' 'exit "$fail"'
# A check sourced by a script that sets pipefail runs under it: yq's next write
# can die of SIGPIPE once grep -q has matched, and the match reads as a miss.
put scripts/gitops-checks/two.sh '# shellcheck shell=bash' '[ "$rendered" = 1 ] || fail=1' \
  "if yq -N '.rules[].resources[]' rbac.yaml | grep -qx 'pods/exec'; then fail=1; fi"
refuses "a yq piped into grep -q in a shared check" \
  "scripts/gitops-checks/two.sh:3: yq piped into grep -q, under pipefail (scripts/gitops-validate.sh sources it under pipefail)"
put scripts/gitops-checks/two.sh '# shellcheck shell=bash' '[ "$rendered" = 1 ] || fail=1' \
  "resources=\"\$(yq -N '.rules[].resources[]' rbac.yaml)\"" "if grep -qx 'pods/exec' <<<\"\$resources\"; then fail=1; fi"
passes "a yq capture read from a here-string"
put scripts/githooks/pre-push '#!/bin/sh' 'unused=1'
refuses "a finding in the pre-push hook" "scripts/githooks/pre-push:2:1: warning:"

echo "PASS: shellcheck-validate refuses a finding in any tracked script, wherever it is sourced from, and a pipe into grep -q under pipefail"
