#!/usr/bin/env bash
# rebase-keep.sh — rebase the unpushed commits onto origin/main and leave every
# uncommitted edit in the working tree where it is.
#
# Sessions share a checkout. `git pull --rebase` refuses to run beside a
# teammate's uncommitted edit. `--autostash` takes the edit out of the tree
# while it runs, and when another git process holds the index lock at the end it
# leaves the edit in the stash and says so in one line: on 2026-12-24 nine files
# of two sessions went missing that way until someone looked.
#
# This one picks the commits in the object database, so nothing in the tree
# moves until all of them apply. `git reset --keep` then brings in main's
# files, and changes nothing at all when main changed a file that has an edit.
#
#   bash scripts/rebase-keep.sh
#
# Exit 0: HEAD is on the newest origin/main. Exit 1: refused, nothing changed,
# and stderr says why.
set -euo pipefail
cd "$(git rev-parse --show-toplevel)"

refuse() {
  echo "rebase-keep: $*; nothing changed" >&2
  exit 1
}

[ "$(git branch --show-current)" = main ] || refuse "not on main"
git fetch -q origin main
head=$(git rev-parse HEAD)
onto=$(git rev-parse origin/main)
commits=$(git rev-list --reverse "$onto..$head")
[ -z "$(git rev-list --merges "$onto..$head")" ] || refuse "an unpushed commit is a merge: rebase it with git pull --rebase"

if [ "$(git merge-base "$onto" "$head")" != "$onto" ]; then
  tip=$onto
  for commit in $commits; do
    # The first line is the tree; a conflict exits 1 and names its files.
    if ! merged=$(git merge-tree --write-tree --name-only --no-messages --merge-base="$commit^" "$tip" "$commit"); then
      refuse "$(git log -1 --format='%h (%s)' "$commit") conflicts with main in $(tail -n +2 <<<"$merged" | paste -sd, - | sed 's/,/, /g')"
    fi
    # Main already has this change.
    [ "$merged" != "$(git rev-parse "$tip^{tree}")" ] || continue
    tip=$(
      GIT_AUTHOR_NAME=$(git log -1 --format=%an "$commit")
      GIT_AUTHOR_EMAIL=$(git log -1 --format=%ae "$commit")
      GIT_AUTHOR_DATE=$(git log -1 --format=%ad --date=raw "$commit")
      export GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_AUTHOR_DATE
      git cat-file commit "$commit" | sed '1,/^$/d' | git commit-tree "$merged" -p "$tip"
    )
  done
  git reset -q --keep "$tip" || refuse "main changed a file that has an uncommitted edit, or another git process is running"
fi
git log -1 --format='rebase-keep: HEAD is %h (%s)'
