#!/usr/bin/env bash
# env-example-validate.test.sh — the .env.example guard against throwaway trees:
# a workflow secret that neither .env.example nor infra/ops.conf knows fails, as
# do a value, a name that is no secret's and a name in both files; a local .env's
# extra name only warns (names, no values).
# shellcheck disable=SC2016 # the workflow text is literal ${{ }} on purpose
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fail() {
  echo "FAIL: $*" >&2
  exit 1
}
tree() { # <example lines> <workflow body> [ops.conf lines]
  rm -rf "$tmp/r" && mkdir -p "$tmp/r/.github/workflows" "$tmp/r/infra"
  printf '%s\n' "${3:-}" >"$tmp/r/infra/ops.conf"
  printf '%s\n' "$1" >"$tmp/r/.env.example"
  printf '%s\n' "$2" >"$tmp/r/.github/workflows/w.yml"
  git -C "$tmp/r" init -q
}
run() { bash "$here/env-example-validate.sh" "$tmp/r" 2>"$tmp/err"; }
refused() { # <what> <text the refusal has>
  if run; then fail "$1 must fail"; fi
  grep -qF -- "$2" "$tmp/err" || fail "$1: the refusal does not say '$2': $(cat "$tmp/err")"
}

tree 'BEX_TOKEN=' 'env: {A: "${{ secrets.BEX_TOKEN }}", B: "${{ secrets.GITHUB_TOKEN }}"}'
run || fail "a listed secret and GITHUB_TOKEN must pass: $(cat "$tmp/err")"

for line in 'BEX_KEY_FILE=~/.ssh/k' '#BEX_KEY_FILE='; do
  tree 'BEX_TOKEN=' 'run: echo "${{ secrets.BEX_KEY }}"' "$line"
  run || fail "$line in ops.conf must cover the secret BEX_KEY: $(cat "$tmp/err")"
done
tree 'BEX_TOKEN=' 'run: echo "${{ secrets.BEX_REGION }}"' 'BEX_REGION=eu'
refused "a setting read as a GitHub secret" BEX_REGION

tree 'BEX_TOKEN=' 'run: echo "${{ secrets.BEX_TOKEN }} ${{ secrets.NEW_SECRET }}"'
if run; then fail "an unlisted workflow secret must fail"; fi
grep -q NEW_SECRET "$tmp/err" || fail "the missing name is not reported: $(cat "$tmp/err")"

tree 'BEX_TOKEN=' 'run: true'
printf 'BEX_TOKEN=s3cr3t-value\nexport LOCAL_ONLY=hunter2\n' >"$tmp/r/.env"
run || fail "a local-only name must warn, not fail: $(cat "$tmp/err")"
grep -q 'warning: .*LOCAL_ONLY\|LOCAL_ONLY' "$tmp/err" || fail "the local-only name is not reported: $(cat "$tmp/err")"
if grep -qE 's3cr3t-value|hunter2' "$tmp/err"; then fail "a value leaked into the output"; fi

# Secrets alone: no value, no setting, nothing that ops.conf has.
tree $'BEX_TOKEN=\nBEX_ACCESS_KEY_ID=\nQA_EMAIL=\nKRATOS_SMTP_URI=\n# BEX_REGION=eu' 'run: true'
run || fail "secrets and the other half of a pair must pass: $(cat "$tmp/err")"
[ ! -s "$tmp/err" ] || fail "there is nothing to say about them: $(cat "$tmp/err")"
tree $'BEX_TOKEN=\nBEX_OTHER_TOKEN=some-value' 'run: true'
refused "a value" BEX_OTHER_TOKEN
if grep -q some-value "$tmp/err"; then fail "a value leaked into the output"; fi
for name in BEX_REGION BEX_KEY_FILE BEX_AGE_PUBLIC_KEY BEX_SECRET_CLIENT_ID; do
  tree $'BEX_TOKEN=\n'"$name=" 'run: true'
  refused "$name" "$name"
done
tree 'BEX_TOKEN=' 'run: true' 'BEX_TOKEN=x'
refused "a name in both files" "in both"

# --rev judges the commit: an uncommitted fix cannot rescue it, and an
# uncommitted breakage cannot block it.
tree 'BEX_TOKEN=' 'run: echo "${{ secrets.BEX_TOKEN }}"'
git -C "$tmp/r" add -A
git -C "$tmp/r" -c user.name=t -c user.email=t@t commit -qm base
printf 'run: echo "${{ secrets.UNCOMMITTED }}"\n' >>"$tmp/r/.github/workflows/w.yml"
bash "$here/env-example-validate.sh" --rev HEAD "$tmp/r" 2>"$tmp/err" || fail "an uncommitted workflow edit blocked the commit: $(cat "$tmp/err")"
printf 'run: echo "${{ secrets.COMMITTED_KEY }}"\n' >>"$tmp/r/.github/workflows/w.yml"
git -C "$tmp/r" -c user.name=t -c user.email=t@t commit -qam broken
printf 'COMMITTED_KEY=\n' >>"$tmp/r/.env.example"
if bash "$here/env-example-validate.sh" --rev HEAD "$tmp/r" 2>"$tmp/err"; then fail "an uncommitted .env.example line rescued a broken commit"; fi
grep -q COMMITTED_KEY "$tmp/err" || fail "the committed gap is not named: $(cat "$tmp/err")"

echo "PASS: env-example-validate.sh"
