#!/usr/bin/env bash
# rebase-keep.test.sh — scripts/rebase-keep.sh in throwaway repositories.
set -euo pipefail
script=$(cd "$(dirname "$0")" && pwd)/rebase-keep.sh
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_NOSYSTEM=1
export GIT_COMMITTER_NAME=Lander GIT_COMMITTER_EMAIL=lander@example.com
export GIT_AUTHOR_NAME=Ada GIT_AUTHOR_EMAIL=ada@example.com

fail() {
  echo "FAIL: $*" >&2
  exit 1
}
save() { # <repo> <message>
  git -C "$1" add -A
  git -C "$1" commit -q -m "$2"
}

git init -q --bare -b main "$tmp/origin"
git clone -q "$tmp/origin" "$tmp/mate" 2>/dev/null
git -C "$tmp/mate" checkout -q -b main 2>/dev/null || true
seq 1 9 >"$tmp/mate/mine"
seq 1 9 >"$tmp/mate/shared"
echo a >"$tmp/mate/theirs"
save "$tmp/mate" base
git -C "$tmp/mate" push -q origin main
git clone -q "$tmp/origin" "$tmp/here"

land() { (cd "$tmp/here" && bash "$script" >"$tmp/out" 2>"$tmp/err"); }
main_gains() { # <file> <text>
  echo "$2" >>"$tmp/mate/$1"
  save "$tmp/mate" "main changes $1"
  git -C "$tmp/mate" push -q origin main
}
# What must not move when a run is refused.
state() { git -C "$tmp/here" rev-parse HEAD && git -C "$tmp/here" status --porcelain && git -C "$tmp/here" diff | cksum; }

# Two commits go on top of main with their authors and messages, beside an
# uncommitted edit and an untracked file of a teammate's, which stay in place.
sed -i.bak 's/^1$/one/' "$tmp/here/mine" && rm "$tmp/here/mine.bak"
save "$tmp/here" "first

with a body"
echo new >"$tmp/here/new"
save "$tmp/here" second
main_gains mine ten
echo edited >"$tmp/here/theirs"
echo note >"$tmp/here/untracked"
land || fail "refused beside an unrelated edit: $(cat "$tmp/err")"
git -C "$tmp/here" merge-base --is-ancestor origin/main HEAD || fail "HEAD is not on origin/main"
[ "$(git -C "$tmp/here" log --format='%an|%s' origin/main..HEAD | paste -sd' ' -)" = "Ada|second Ada|first" ] || fail "the commits changed: $(git -C "$tmp/here" log --format='%an|%s' -3)"
git -C "$tmp/here" log --format=%b -1 HEAD^ | grep -qx 'with a body' || fail "the message lost its body"
[ "$(sed -n '1p;$p' "$tmp/here/mine" | paste -sd' ' -)" = "one ten" ] || fail "the tree lacks one side of the merge"
[ "$(cat "$tmp/here/theirs") $(cat "$tmp/here/untracked")" = "edited note" ] || fail "the teammate's edit moved"
[ "$(git -C "$tmp/here" status --porcelain | paste -sd' ' -)" = " M theirs ?? untracked" ] || fail "status: $(git -C "$tmp/here" status --porcelain)"
[ -z "$(git -C "$tmp/here" stash list)" ] || fail "something was stashed"

# Up to date already: nothing to do.
before=$(state)
land || fail "refused with nothing to do"
[ "$(state)" = "$before" ] || fail "a run with nothing to do changed something"

# Main changed the file with the edit: refused, and everything stays.
main_gains theirs more
if land; then fail "overwrote a file with an uncommitted edit"; fi
grep -q 'uncommitted edit' "$tmp/err" || fail "the refusal does not say why: $(cat "$tmp/err")"
[ "$(state)" = "$before" ] || fail "a refused run changed something"
git -C "$tmp/here" checkout -q -- theirs

# A conflict: refused with the commit and the file, and everything stays.
echo ours >>"$tmp/here/shared"
save "$tmp/here" clash
echo local >"$tmp/here/new"
main_gains shared theirs
before=$(state)
if land; then fail "a conflict passed"; fi
grep -q 'clash) conflicts with main in shared; nothing changed' "$tmp/err" || fail "the conflict is not named: $(cat "$tmp/err")"
[ "$(state)" = "$before" ] || fail "a conflict changed something"

# A commit main already has is dropped, as a rebase drops it.
git -C "$tmp/here" reset -q --hard origin/main
echo same >>"$tmp/here/mine"
save "$tmp/here" twin
main_gains mine same
main_gains theirs last
land || fail "refused a commit main has: $(cat "$tmp/err")"
[ "$(git -C "$tmp/here" rev-parse HEAD)" = "$(git -C "$tmp/here" rev-parse origin/main)" ] || fail "a commit main has was kept"

git -C "$tmp/here" checkout -q -b topic
if land; then fail "ran on another branch"; fi
echo "rebase-keep: ok"
