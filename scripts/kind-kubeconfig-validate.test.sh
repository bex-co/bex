#!/usr/bin/env bash
# Self-test for kind-kubeconfig-validate.sh against throwaway repositories.
set -euo pipefail
cd "$(dirname "$0")/.."
validator="$PWD/scripts/kind-kubeconfig-validate.sh"
work=$(mktemp -d)
trap 'rm -rf -- "$work"' EXIT
fail() {
  echo "FAIL: $*"
  exit 1
}
# The fixtures spell the command through printf so this file never matches.
create=$(printf 'kind %s cluster' create)

repo() {
  rm -rf "$work/repo"
  mkdir -p "$work/repo/scripts"
  git -C "$work/repo" init -q
  printf '%s\n' "$@" > "$work/repo/scripts/matrix.sh"
  git -C "$work/repo" add scripts/matrix.sh
  git -C "$work/repo" -c user.name=t -c user.email=t@example.invalid commit -qm fixture
}
check() { KIND_KUBECONFIG_ROOT="$work/repo" bash "$validator" "$@" 2> "$work/err"; }

repo '#!/usr/bin/env bash' "$create --name x --config=- <<'YAML'"
if check; then fail "a create into the user's kubeconfig passed"; fi
grep -qF "scripts/matrix.sh:2:" "$work/err" || fail "the hit was not named as file:line"

repo '#!/usr/bin/env bash' "$create --name x --kubeconfig \"\$work/kubeconfig\""
check || fail "a create with --kubeconfig failed: $(cat "$work/err")"

repo '#!/usr/bin/env bash' 'export KUBECONFIG="$HOME/.cache/bex-kind/x.kubeconfig"' "$create --name x"
check || fail "a create after export KUBECONFIG failed: $(cat "$work/err")"

repo '#!/usr/bin/env bash' "$create --name x" 'export KUBECONFIG=late'
if check; then fail "an export after the create passed"; fi

repo '#!/usr/bin/env bash' "# $create --name x"
check || fail "a comment failed"

repo '#!/usr/bin/env bash' "echo \"PASS: no $create into the user's file\""
check || fail "a message that mentions the command failed: $(cat "$work/err")"

repo '#!/usr/bin/env bash' "if ! $create --name x; then exit 1; fi"
if check; then fail "a create after if ! passed"; fi

repo '#!/usr/bin/env python3' "$(printf 'run("kind", "%s", "cluster", "--name", name)' create)"
if check; then fail "a Python create into the user's kubeconfig passed"; fi

# A tree-ish reads that commit, not the working tree.
repo '#!/usr/bin/env bash' "$create --name x --kubeconfig k"
printf '%s\n' "$create --name x" > "$work/repo/scripts/matrix.sh"
check HEAD || fail "HEAD's clean file failed on a dirty working tree"
if check; then fail "the dirty working tree passed"; fi

# At a tree-ish the hit is named by its path alone, a clean tree passes, and a
# tree-ish git cannot read is a failure, never a pass.
git -C "$work/repo" -c user.name=t -c user.email=t@example.invalid commit -qam dirty
if check HEAD; then fail "a commit's create into the user's kubeconfig passed"; fi
grep -q '^scripts/matrix.sh:1:' "$work/err" || fail "HEAD's hit was not named by its path: $(cat "$work/err")"
repo '#!/usr/bin/env bash' 'echo no cluster'
check HEAD || fail "a commit that creates no cluster failed: $(cat "$work/err")"
if check no-such-tree; then fail "a tree-ish git cannot read passed"; fi

echo "PASS: kind-kubeconfig-validate refuses a kind cluster created into the user's kubeconfig"
