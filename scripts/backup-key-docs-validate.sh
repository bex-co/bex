#!/usr/bin/env bash
# No document installs the Terraform state key as a backup key. Four setup steps
# told the operator of a new cluster to put TF_STATE_ACCESS_KEY in the backup
# Secrets for months after each store had a key of its own (ADR050 §3). Wasabi
# refuses the state key every backup, so those stores would have had none.
#
# Fails when a Markdown file gives TF_STATE_ACCESS_KEY or TF_STATE_SECRET_KEY to
# an AWS_* name, and names each hit as file:line. Exempt: .pm/**/done/**, the
# dated history of closed work.
#
# BACKUP_KEY_DOCS_ROOT is overridable so the self-test
# (scripts/backup-key-docs-validate.test.sh) can run against throwaway repos.
set -euo pipefail
cd "${BACKUP_KEY_DOCS_ROOT:-$(dirname "$0")/..}"

status=0
hits="$(git grep -nIE --untracked -e 'AWS_(ACCESS_KEY_ID|SECRET_ACCESS_KEY)[ =:]+"?\$\{?TF_STATE_(ACCESS|SECRET)_KEY' \
  -- '*.md' ':(exclude,glob).pm/**/done/**')" || status=$?
case "$status" in
  1) exit 0 ;;
  0) ;;
  *) echo "error: git grep failed (exit $status); is $PWD a git checkout?" >&2; exit 2 ;;
esac

echo "FAIL: a document installs the Terraform state key (TF_STATE_*) as a store's key:" >&2
printf '%s\n' "$hits" | cut -c1-200 | sed 's/^/  /' >&2
echo "Wasabi refuses that key every backup. Name the store's own: scripts/backup-s3-credentials.sh provision <store> makes it, and BEX_BACKUP_READER_<STORE>_* reads (docs/ADR031-platform-data-backup.md, One-time setup per cluster)." >&2
exit 1
