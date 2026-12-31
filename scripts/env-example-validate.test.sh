#!/usr/bin/env bash
# env-example-validate.test.sh — the .env.example name-parity guard against
# throwaway trees: a workflow secret with no example line fails, a NAME_FILE=
# line covers NAME, a local .env's extra name only warns (names, no values), and
# one environment variable over either limit fails.
# shellcheck disable=SC2016 # the workflow text is literal ${{ }} on purpose
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() {
  echo "FAIL: $*" >&2
  exit 1
}
tree() { # <example lines> <workflow body>
  rm -rf "$tmp/r" && mkdir -p "$tmp/r/.github/workflows"
  printf '%s\n' "$1" >"$tmp/r/.env.example"
  printf '%s\n' "$2" >"$tmp/r/.github/workflows/w.yml"
  git -C "$tmp/r" init -q
}
run() { bash "$here/env-example-validate.sh" "$tmp/r" 2>"$tmp/err"; }

tree 'BEX_TOKEN=' 'env: {A: "${{ secrets.BEX_TOKEN }}", B: "${{ secrets.GITHUB_TOKEN }}"}'
run || fail "a listed secret and GITHUB_TOKEN must pass: $(cat "$tmp/err")"

tree 'BEX_KEY_FILE=$HOME/.ssh/k' 'run: echo "${{ secrets.BEX_KEY }}"'
run || fail "NAME_FILE= must cover NAME: $(cat "$tmp/err")"

tree 'BEX_TOKEN=' 'run: echo "${{ secrets.BEX_TOKEN }} ${{ secrets.NEW_SECRET }}"'
if run; then fail "an unlisted workflow secret must fail"; fi
grep -q NEW_SECRET "$tmp/err" || fail "the missing name is not reported: $(cat "$tmp/err")"

tree 'BEX_TOKEN=' 'run: true'
printf 'BEX_TOKEN=s3cr3t-value\nexport LOCAL_ONLY=hunter2\n' >"$tmp/r/.env"
run || fail "a local-only name must warn, not fail: $(cat "$tmp/err")"
grep -q 'warning: .*LOCAL_ONLY\|LOCAL_ONLY' "$tmp/err" || fail "the local-only name is not reported: $(cat "$tmp/err")"
if grep -qE 's3cr3t-value|hunter2' "$tmp/err"; then fail "a value leaked into the output"; fi

# A secret that is itself named NAME_FILE is covered by its own line.
tree 'BEX_CA_FILE=' 'run: echo "${{ secrets.BEX_CA_FILE }}"'
run || fail "a NAME_FILE secret with a NAME_FILE= line must pass: $(cat "$tmp/err")"

# --rev judges the commit: an uncommitted fix cannot rescue it, and an
# uncommitted breakage cannot block it.
tree 'BEX_TOKEN=' 'run: echo "${{ secrets.BEX_TOKEN }}"'
git -C "$tmp/r" add -A
git -C "$tmp/r" -c user.name=t -c user.email=t@t commit -qm base
printf 'run: echo "${{ secrets.UNCOMMITTED }}"\n' >>"$tmp/r/.github/workflows/w.yml"
bash "$here/env-example-validate.sh" --rev HEAD "$tmp/r" 2>"$tmp/err" || fail "an uncommitted workflow edit blocked the commit: $(cat "$tmp/err")"
printf 'run: echo "${{ secrets.COMMITTED }}"\n' >>"$tmp/r/.github/workflows/w.yml"
git -C "$tmp/r" -c user.name=t -c user.email=t@t commit -qam broken
printf 'COMMITTED=\n' >>"$tmp/r/.env.example"
if bash "$here/env-example-validate.sh" --rev HEAD "$tmp/r" 2>"$tmp/err"; then fail "an uncommitted .env.example line rescued a broken commit"; fi
grep -q COMMITTED "$tmp/err" || fail "the committed gap is not named: $(cat "$tmp/err")"

# The limits: at one passes in silence, one over fails, one under warns.
max() { sed -n "s/^$1=//p" "$here/env-example-validate.sh"; }
go() { # <how many names>; the test file's one never counts
  mkdir -p "$tmp/r/lego/types"
  seq -f 'var _ = "BEX_N%g"' 1 "$1" >"$tmp/r/lego/types/a.go"
  echo 'var _ = "BEX_ONLY_A_TEST"' >"$tmp/r/lego/types/a_test.go"
  git -C "$tmp/r" add -A
}
example=$(max max_example) go=$(max max_go)
tree "$(seq -f 'N%g=' 1 "$example")" 'run: true'
go "$go"
run || fail "both at their limit must pass: $(cat "$tmp/err")"
[ ! -s "$tmp/err" ] || fail "at the limit there is nothing to say: $(cat "$tmp/err")"
echo 'ONE_MORE=' >>"$tmp/r/.env.example"
if run; then fail "a name over max_example must fail"; fi
grep -q 'raise max_example' "$tmp/err" || fail "the refusal does not name max_example: $(cat "$tmp/err")"
tree "$(seq -f 'N%g=' 1 "$((example - 1))")" 'run: true'
go "$((go + 1))"
if run; then fail "a name over max_go must fail"; fi
grep -q 'raise max_go' "$tmp/err" || fail "the refusal does not name max_go: $(cat "$tmp/err")"
grep -q 'lower max_example' "$tmp/err" || fail "a limit with room left must warn: $(cat "$tmp/err")"

echo "PASS: env-example-validate.sh"
