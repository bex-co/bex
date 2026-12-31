#!/usr/bin/env bash
# Self-test for scripts/backup-key-docs-validate.sh, against throwaway repos.
set -euo pipefail
SCRIPT="$(cd "$(dirname "$0")" && pwd)/backup-key-docs-validate.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0 n=0

# assert <label> <want-rc> <path> <line> [expected-stderr-substring] — one line in one file of a fresh repo.
assert() {
  local dir="$tmp/$((n += 1))" got=0 err
  mkdir -p "$dir/$(dirname "$3")"
  git -C "$dir" init -q
  printf 'intro\n%s\n' "$4" >"$dir/$3"
  err="$(BACKUP_KEY_DOCS_ROOT="$dir" "$SCRIPT" 2>&1 >/dev/null)" || got=$?
  if [ "$got" = "$2" ] && [[ "$err" == *"${5:-}"* ]]; then
    echo "ok: $1"
  else
    echo "FAIL: $1 (exit $got, want $2): $err" >&2
    fails=$((fails + 1))
  fi
}

# shellcheck disable=SC2016 # the documents' own text, never expanded
{
  assert "a Secret made from the state key fails and names file:line" 1 docs/a.md \
    '    AWS_ACCESS_KEY_ID "$TF_STATE_ACCESS_KEY" AWS_SECRET_ACCESS_KEY "$TF_STATE_SECRET_KEY" |' docs/a.md:2
  assert "so does the secret half alone, as a literal" 1 docs/a.md '--from-literal=AWS_SECRET_ACCESS_KEY="${TF_STATE_SECRET_KEY}"'
  assert "and a command run with it" 1 .pm/w1/001.md 'AWS_ACCESS_KEY_ID=$TF_STATE_ACCESS_KEY aws s3 ls' .pm/w1/001.md:2
  assert "a store's own reader passes" 0 docs/a.md 'AWS_ACCESS_KEY_ID="$BEX_BACKUP_READER_ETCD_ACCESS_KEY_ID" aws s3 ls'
  assert "prose that names both keys passes" 0 docs/a.md '`AWS_ACCESS_KEY_ID` stands in; `TF_STATE_ACCESS_KEY` never does.'
  assert "a script's fallback passes: only documents are read" 0 scripts/a.sh 'export AWS_ACCESS_KEY_ID="$TF_STATE_ACCESS_KEY"'
  assert "closed history passes" 0 .pm/w1/done/001.md 'AWS_ACCESS_KEY_ID "$TF_STATE_ACCESS_KEY"'
}
[ "$fails" -eq 0 ] || exit 1
echo "all cases passed"
