#!/usr/bin/env bash
# env-example-validate.sh — `cp .env.example .env` must never fall out of date,
# and it only becomes shorter.
#
#   1. Every `secrets.NAME` a workflow reads (GITHUB_TOKEN aside) is a
#      `NAME=` or `NAME_FILE=` line in .env.example, since scripts/gh-secrets.sh
#      pushes each one from .env (as NAME, or from the file NAME_FILE names).
#      Fails.
#   2. When a local .env exists, each name it sets is in .env.example: a name
#      only one checkout knows is lost to the next. Names only, never values.
#      Warns (exit 0): the local file is not part of any push.
#   3. .env.example has at most max_example names. It is for secrets: a setting
#      that is none has its default in code and its value in a manifest
#      (lego/operator/config/), and how many of those there are is not counted.
#      Fails above; warns below, where the number is to be lowered.
#
#   bash scripts/env-example-validate.sh [repo-root]
#       the files on disk
#   bash scripts/env-example-validate.sh --rev <rev> [repo-root]
#       .env.example and the workflows at <rev>: /land's gate judges the
#       commit being pushed, never an uncommitted edit beside it
set -euo pipefail
max_example=132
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

count=$(grep -c . <<<"$example" || true)
if [ "$count" -gt "$max_example" ]; then
  echo "env-example-validate: .env.example has $count names, over the limit of $max_example. It is for secrets: give a setting that is none its default in code and, where an installation changes it, its value in a manifest (lego/operator/config/). For a new secret, remove a name that is none, or raise max_example in $0 and say why in the commit message." >&2
  exit 1
elif [ "$count" -lt "$max_example" ]; then
  echo "env-example-validate: warning: .env.example is down to $count names; lower max_example in $0 to match" >&2
fi

if [ -f .env ]; then
  local_only=$(LC_ALL=C comm -23 <(names <.env) <(printf '%s\n' "$example") | sed '/^$/d')
  if [ -n "$local_only" ]; then
    echo "env-example-validate: warning: .env sets names .env.example lacks; add them there (no values) or drop stale ones from .env:" >&2
    # shellcheck disable=SC2086 # one name per word
    printf '  %s\n' $local_only >&2
  fi
fi
echo "env-example-validate: OK"
