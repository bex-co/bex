#!/usr/bin/env bash
# env-example-validate.sh — `cp .env.example .env` must never fall out of date,
# and .env holds secrets alone.
#
#   1. Every `secrets.NAME` a workflow reads (GITHUB_TOKEN aside) is a `NAME=`
#      line in .env.example, or a `NAME_FILE=` line in infra/ops.conf (commented
#      out or not), since scripts/gh-secrets.sh pushes each one from .env or from
#      the file NAME_FILE names. Fails.
#   2. Every line of .env.example is a secret's name with no value: a name that
#      says what the secret is (SECRET, TOKEN, PASSWORD, KEY, SALT, _URI), or one
#      of the user names in paired_names. What is no secret has another place, and
#      infra/ops.conf has none of these names. Fails.
#   3. When a local .env exists, each name it sets is in .env.example: a name
#      only one checkout knows is lost to the next, and a setting there hides the
#      committed one. Names only, never values. Warns (exit 0): the local file is
#      not part of any push.
#
#   bash scripts/env-example-validate.sh [repo-root]
#       the files on disk
#   bash scripts/env-example-validate.sh --rev <rev> [repo-root]
#       .env.example, infra/ops.conf and the workflows at <rev>: /land's gate judges the
#       commit being pushed, never an uncommitted edit beside it
set -euo pipefail
# The user name of a password in the list. An access key id passes by its name.
paired_names='QA_EMAIL BEX_SMTP_USERNAME'
secret_name='SECRET|TOKEN|PASSWORD|KEY|SALT|_URI$'
other_name='PUBLIC_KEY|CLIENT_ID|KNOWN_HOSTS|_FILE$'
rev=""
if [ "${1:-}" = --rev ]; then
  rev=${2:?usage: $0 --rev <rev> [repo-root]}
  root=${3:-$(cd "$(dirname "$0")/.." && pwd)}
else
  root=${1:-$(cd "$(dirname "$0")/.." && pwd)}
fi
cd "$root"

names() { { grep -oE '^(export[[:space:]]+)?[A-Z][A-Z0-9_]*=' || true; } | sed -E 's/^export[[:space:]]+//; s/=$//' | LC_ALL=C sort -u; }
list() { sed '/^$/d; s/^/  /' <<<"$1" >&2; }

if [ -n "$rev" ]; then
  example_file=$(git show "$rev:.env.example")
  config=$(git show "$rev:infra/ops.conf" 2>/dev/null || true)
  workflows=$(git grep -h -o -E 'secrets\.[A-Z][A-Z0-9_]*' "$rev" -- '.github/workflows/*.yml' || true)
else
  example_file=$(<.env.example)
  config=$(cat infra/ops.conf 2>/dev/null || true)
  workflows=$(cat .github/workflows/*.yml | grep -oE 'secrets\.[A-Z][A-Z0-9_]*' || true)
fi
example=$(names <<<"$example_file")
settings=$(sed 's/^#//' <<<"$config" | names)
known=$({
  printf '%s\n' "$example"
  printf '%s\n' "$settings" | sed -n 's/_FILE$//p'
} | LC_ALL=C sort -u)
secrets=$(printf '%s\n' "$workflows" | sed 's/^secrets\.//' | { grep -vx -e GITHUB_TOKEN -e '' || true; } | LC_ALL=C sort -u)
missing=$(LC_ALL=C comm -23 <(printf '%s\n' "$secrets") <(printf '%s\n' "$known") | sed '/^$/d')
if [ -n "$missing" ]; then
  echo "env-example-validate: workflows read these secrets, but neither .env.example (NAME=) nor infra/ops.conf (NAME_FILE=) has them, where scripts/gh-secrets.sh finds what it pushes. What is no secret is no GitHub secret either: read it from infra/ops.conf." >&2
  list "$missing"
  exit 1
fi

elsewhere="What bex-api, the gateway or the operator reads belongs in a manifest (lego/operator/config/), what a script or a workflow reads in infra/ops.conf, and a path on one machine in its infra/ops.local.conf."
valued=$(sed -nE 's/^(export[[:space:]]+)?([A-Z][A-Z0-9_]*)=.+/\2/p' <<<"$example_file")
if [ -n "$valued" ]; then
  echo "env-example-validate: .env.example gives these a value. A secret's is never committed, and what has a value to commit is no secret. $elsewhere" >&2
  list "$valued"
  exit 1
fi
plain=$(printf '%s\n' "$example" | awk -v secret="$secret_name" -v other="$other_name" -v paired=" $paired_names " \
  '$0 != "" && !index(paired, " " $0 " ") && ($0 !~ secret || $0 ~ other)')
if [ -n "$plain" ]; then
  echo "env-example-validate: .env.example is for secrets, and these names are not a secret's. $elsewhere The user name of a password goes in paired_names in $0." >&2
  list "$plain"
  exit 1
fi
both=$(LC_ALL=C comm -12 <(printf '%s\n' "$example") <(printf '%s\n' "$settings") | sed '/^$/d')
if [ -n "$both" ]; then
  echo "env-example-validate: these are in both .env.example and infra/ops.conf; a secret belongs in the first alone, anything else in the second:" >&2
  list "$both"
  exit 1
fi

if [ -f .env ]; then
  local_only=$(LC_ALL=C comm -23 <(names <.env) <(printf '%s\n' "$example") | sed '/^$/d')
  if [ -n "$local_only" ]; then
    echo "env-example-validate: warning: .env sets names .env.example lacks. Drop from .env each that is stale or that a manifest or infra/ops.conf sets (this machine's own path goes in infra/ops.local.conf), and add a new secret to .env.example (no value):" >&2
    list "$local_only"
  fi
fi
echo "env-example-validate: OK"
