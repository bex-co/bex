#!/usr/bin/env bash
# env-example-validate.sh — `cp .env.example .env` must never fall out of date,
# and bex's environment variables only become fewer.
#
#   1. Every `secrets.NAME` a workflow reads (GITHUB_TOKEN aside) is a
#      `NAME=` or `NAME_FILE=` line in .env.example, since scripts/gh-secrets.sh
#      pushes each one from .env (as NAME, or from the file NAME_FILE names).
#      Fails.
#   2. When a local .env exists, each name it sets is in .env.example: a name
#      only one checkout knows is lost to the next. Names only, never values.
#      Warns (exit 0): the local file is not part of any push.
#   3. .env.example has at most max_example names, and the servers' Go code
#      (tests aside) at most max_go "BEX_…" strings. Fails above; warns below,
#      where the number is to be lowered.
#
#   bash scripts/env-example-validate.sh [repo-root]
#       the files on disk
#   bash scripts/env-example-validate.sh --rev <rev> [repo-root]
#       .env.example and the workflows at <rev>: /land's gate judges the
#       commit being pushed, never an uncommitted edit beside it
set -euo pipefail
max_example=285
max_go=513
rev=""
if [ "${1:-}" = --rev ]; then
  rev=${2:?usage: $0 --rev <rev> [repo-root]}
  root=${3:-$(cd "$(dirname "$0")/.." && pwd)}
else
  root=${1:-$(cd "$(dirname "$0")/.." && pwd)}
fi
cd "$root"

names() { { grep -oE '^(export[[:space:]]+)?[A-Z][A-Z0-9_]*=' || true; } | sed -E 's/^export[[:space:]]+//; s/=$//' | LC_ALL=C sort -u; }

if [ -n "$rev" ]; then
  example=$(git show "$rev:.env.example" | names)
  workflows=$(git grep -h -o -E 'secrets\.[A-Z][A-Z0-9_]*' "$rev" -- '.github/workflows/*.yml' || true)
else
  example=$(names <.env.example)
  workflows=$(cat .github/workflows/*.yml | grep -oE 'secrets\.[A-Z][A-Z0-9_]*' || true)
fi
# A NAME_FILE= line covers a secret named NAME and one named NAME_FILE.
known=$({
  printf '%s\n' "$example"
  printf '%s\n' "$example" | sed -E 's/_FILE$//'
} | LC_ALL=C sort -u)
secrets=$(printf '%s\n' "$workflows" | sed 's/^secrets\.//' | { grep -vx -e GITHUB_TOKEN -e '' || true; } | LC_ALL=C sort -u)
missing=$(LC_ALL=C comm -23 <(printf '%s\n' "$secrets") <(printf '%s\n' "$known") | sed '/^$/d')
if [ -n "$missing" ]; then
  echo "env-example-validate: workflows read these secrets, but .env.example has no NAME= or NAME_FILE= line for them (scripts/gh-secrets.sh pushes them from .env):" >&2
  # shellcheck disable=SC2086 # one name per word
  printf '  %s\n' $missing >&2
  exit 1
fi

limit() { # <what> <count> <its limit> <the limit's name here>
  if [ "$2" -gt "$3" ]; then
    echo "env-example-validate: $1 has $2 environment variables, over the limit of $3. Make the new one a constant, or, where it differs per environment and is no secret, set it in a manifest instead of .env. If it must be added, remove one that nothing sets, or raise $4 in $0 and say why in the commit message." >&2
    exit 1
  elif [ "$2" -lt "$3" ]; then
    echo "env-example-validate: warning: $1 is down to $2 environment variables; lower $4 in $0 to match" >&2
  fi
}
# git grep exits 1 when nothing matches, and higher on an error.
go=$(git grep -h -o -E '"BEX_[A-Z0-9_]+"' ${rev:+"$rev"} -- 'lego/backend/*.go' 'lego/operator/*.go' 'lego/types/*.go' ':(exclude)*_test.go' || [ $? -eq 1 ])
limit .env.example "$(grep -c . <<<"$example" || true)" "$max_example" max_example
limit "the servers' Go code" "$(sort -u <<<"$go" | grep -c . || true)" "$max_go" max_go

if [ -f .env ]; then
  local_only=$(LC_ALL=C comm -23 <(names <.env) <(printf '%s\n' "$example") | sed '/^$/d')
  if [ -n "$local_only" ]; then
    echo "env-example-validate: warning: .env sets names .env.example lacks; add them there (no values) or drop stale ones from .env:" >&2
    # shellcheck disable=SC2086 # one name per word
    printf '  %s\n' $local_only >&2
  fi
fi
echo "env-example-validate: OK"
