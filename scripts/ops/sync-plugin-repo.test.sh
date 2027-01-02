#!/usr/bin/env bash
# Self-test for scripts/ops/sync-plugin-repo.sh: a local bare repository
# stands for the plugin's, so nothing here uses the network or a real key.
set -euo pipefail
cd "$(dirname "$0")/../.."
script="$PWD/scripts/ops/sync-plugin-repo.sh"

tmp="$(mktemp -d)"
trap 'rm -rf -- "$tmp"' EXIT
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null RUNNER_TEMP="$tmp/runner"
export SYNC_REMOTE="file://$tmp/remote.git" PUSH_KEY="not-a-key"
mkdir "$RUNNER_TEMP"
git init --quiet --bare --initial-branch=main "$tmp/remote.git"
fail() { echo "FAIL: $*" >&2; exit 1; }
remote() { git --git-dir="$tmp/remote.git" "$@"; }

# The source checkout: two commits, old then new.
git init --quiet --initial-branch=main "$tmp/source"
cd "$tmp/source"
for c in old new; do
  git -c user.name=t -c user.email=t@example.com commit --quiet --allow-empty -m "$c"
done
old="$(git rev-parse HEAD^)" new="$(git rev-parse HEAD)"

tree="$tmp/tree"
mkdir -p "$tree/src"
echo MIT > "$tree/LICENSE"
echo readme > "$tree/README.md"
echo one > "$tree/src/a"
echo hidden > "$tree/.dotfile"
sync() { SOURCE_SHA="$1" VERSION="${2:-}" bash "$script" bex-co/example "$tree"; }

# Every sync below clones with these hooks, and none may run.
export GIT_TEMPLATE_DIR="$tmp/template"
mkdir -p "$GIT_TEMPLATE_DIR/hooks"
for hook in post-checkout pre-commit prepare-commit-msg commit-msg post-commit pre-push; do
  printf '#!/bin/sh\necho %s >> "%s/hooks-run"\n' "$hook" "$tmp" > "$GIT_TEMPLATE_DIR/hooks/$hook"
  chmod +x "$GIT_TEMPLATE_DIR/hooks/$hook"
done

# The first sync fills an empty repository and tags the version.
sync "$old" 1.0.0 >/dev/null
[ "$(remote log -1 --format='%s|%an|%ae|%cn|%ce' main)" = "Sync from bex-co/bex@$old|bex-release-bot|noreply@bex.co|bex-release-bot|noreply@bex.co" ] \
  || fail "first sync's commit: $(remote log -1 --format='%s|%an|%ae|%cn|%ce' main)"
[ "$(remote ls-tree -r --name-only main | tr '\n' ' ')" = ".dotfile LICENSE README.md src/a " ] \
  || fail "first sync's files: $(remote ls-tree -r --name-only main)"
first="$(remote rev-parse main)"
[ "$(remote rev-parse v1.0.0)" = "$first" ] || fail "v1.0.0 does not tag the first sync"

# The same tree pushes nothing.
sync "$new" 1.0.0 >/dev/null
[ "$(remote rev-parse main)" = "$first" ] || fail "an unchanged tree made a commit"

# A changed tree replaces the whole one, on top of the last; a published
# version's tag stays, and a new version gets its own.
rm "$tree/src/a"
echo two > "$tree/src/b"
sync "$new" 1.0.0 >/dev/null
second="$(remote rev-parse main)"
[ "$(remote rev-parse main^)" = "$first" ] || fail "the second sync is not on top of the first"
[ "$(remote ls-tree -r --name-only main | tr '\n' ' ')" = ".dotfile LICENSE README.md src/b " ] \
  || fail "a removed file stayed: $(remote ls-tree -r --name-only main)"
[ "$(remote rev-parse v1.0.0)" = "$first" ] || fail "v1.0.0 moved"
sync "$new" 1.1.0 >/dev/null
[ "$(remote rev-parse v1.1.0)" = "$second" ] || fail "v1.1.0 does not tag the published tree"

# An older commit's tree never replaces a newer one's.
echo stale > "$tree/src/b"
sync "$old" >/dev/null
[ "$(remote rev-parse main)" = "$second" ] || fail "an older commit replaced a newer one"

# Refusals push nothing.
refuse() { local what="$1"; shift; if "$@" >/dev/null 2>&1; then fail "accepted $what"; fi; }
refuse "an empty key" env PUSH_KEY= SOURCE_SHA="$new" bash "$script" bex-co/example "$tree"
refuse "a short commit id" env SOURCE_SHA=abc1234 bash "$script" bex-co/example "$tree"
refuse "a version that is not X.Y.Z" env SOURCE_SHA="$new" VERSION=latest bash "$script" bex-co/example "$tree"
refuse "a repository that is a URL" env SOURCE_SHA="$new" bash "$script" https://example.com/x "$tree"
# plant <what> <command that puts it in a copy of the tree, as $odd>
plant() {
  odd="$tmp/odd"
  rm -rf -- "$odd"
  cp -R "$tree" "$odd"
  eval "$2"
  said="$(SOURCE_SHA="$new" bash "$script" bex-co/example "$odd" 2>&1 >/dev/null)" && fail "accepted a tree with $1"
  [[ "$said" == *"holds more than plain files and directories: $odd/"* ]] || fail "a tree with $1 was not refused for it: $said"
}
plant "a .git directory" 'cp -R "$tmp/source/.git" "$odd/.git"'
plant "a .git directory below its top" 'mkdir "$odd/src/.git"'
plant "a .git file" 'echo "gitdir: $tmp/source/.git" > "$odd/.git"'
plant "a .GIT directory" 'mkdir "$odd/.GIT"'
plant "a link to a file" 'ln -s "$tmp/source/.git/config" "$odd/src/link"'
plant "a link to a directory" 'ln -s "$tmp/source" "$odd/link"'
plant "a pipe" 'mkfifo "$odd/src/pipe"'
rm "$tree/LICENSE"
refuse "a tree with no LICENSE" env SOURCE_SHA="$new" bash "$script" bex-co/example "$tree"
[ "$(remote rev-parse main)" = "$second" ] || fail "a refused sync pushed"
[ ! -e "$tmp/hooks-run" ] || fail "a sync ran hooks: $(tr '\n' ' ' < "$tmp/hooks-run")"

# The key and the clone are gone.
[ -z "$(ls -A "$RUNNER_TEMP")" ] || fail "left behind: $(ls -A "$RUNNER_TEMP")"
echo "PASS: sync-plugin-repo.sh"
