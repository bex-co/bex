#!/usr/bin/env bash
# Publish a generated plugin tree to the public repository that holds only it
# (.github/workflows/sync-plugins.yml, w4/785):
#   PUSH_KEY=<private deploy key> SOURCE_SHA=<bex-co/bex commit> [VERSION=X.Y.Z] \
#     bash scripts/ops/sync-plugin-repo.sh <owner>/<repo> <tree>
# Run it from a bex-co/bex checkout that has SOURCE_SHA's history. It replaces
# the repository's whole tree on main with one commit, `Sync from
# bex-co/bex@<sha>`, and pushes nothing when the tree is unchanged or the
# repository already holds a later commit's. VERSION also tags v<VERSION>, for
# pinned installs, the first time that version is published; a tag never moves.
# The tree holds plain files and directories only, and none is named .git.
set -euo pipefail

repo="${1:?usage: sync-plugin-repo.sh <owner>/<repo> <tree>}"
tree="${2:?usage: sync-plugin-repo.sh <owner>/<repo> <tree>}"
fail() { echo "sync-plugin-repo: $*" >&2; exit 1; }

[[ "$repo" =~ ^[A-Za-z0-9-]+/[A-Za-z0-9._-]+$ ]] || fail "'$repo' is not <owner>/<repo>"
[[ "${SOURCE_SHA:-}" =~ ^[0-9a-f]{40}$ ]] || fail "SOURCE_SHA must be a full commit id"
[ -n "${PUSH_KEY:-}" ] || fail "PUSH_KEY is empty: $repo's write deploy key is missing from the environment"
version="${VERSION:-}"
[[ -z "$version" || "$version" =~ ^[0-9]+\.[0-9]+\.[0-9]+$ ]] || fail "VERSION '$version' is not X.Y.Z"
# A tree without these is not a finished package, and would replace one.
for f in LICENSE README.md; do
  [ -s "$tree/$f" ] || fail "$tree has no $f"
done
tree="$(cd "$tree" && pwd)"
odd="$(find "$tree" -iname .git -o ! -type d ! -type f)"
[ -z "$odd" ] || fail "$tree holds more than plain files and directories: ${odd%%$'\n'*}"

# The commit holds the tree and runs no hook.
export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=core.hooksPath GIT_CONFIG_VALUE_0=/dev/null
umask 077
work="$(mktemp -d "${RUNNER_TEMP:-${TMPDIR:-/tmp}}/sync-plugin-repo.XXXXXX")"
trap 'rm -rf -- "$work"' EXIT
printf '%s\n' "$PUSH_KEY" > "$work/key"
unset PUSH_KEY
# GitHub's published ed25519 host key, as cli-release.yml pins it.
printf '%s\n' "github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl" > "$work/known-hosts"
export GIT_SSH_COMMAND="ssh -F /dev/null -i '$work/key' -o UserKnownHostsFile='$work/known-hosts' -o IdentitiesOnly=yes -o IdentityAgent=none"
umask 022

# SYNC_REMOTE lets the self-test push to a local repository.
out="$work/repo"
git clone --quiet --depth 1 "${SYNC_REMOTE:-git@github.com:$repo.git}" "$out"

published=""
if git -C "$out" rev-parse --quiet --verify HEAD >/dev/null; then
  published="$(git -C "$out" log -1 --format=%s | sed -nE 's|^Sync from bex-co/bex@([0-9a-f]{40})$|\1|p')"
else
  git -C "$out" symbolic-ref HEAD refs/heads/main
fi
# A rerun of an old test run must not put an older tree back.
if [ -n "$published" ] && [ "$published" != "$SOURCE_SHA" ] \
  && git merge-base --is-ancestor "$SOURCE_SHA" "$published" 2>/dev/null; then
  echo "$repo already holds bex-co/bex@$published, which is newer than $SOURCE_SHA"
  exit 0
fi

git -C "$out" rm -rq --ignore-unmatch .
cp -R "$tree/." "$out/"
git -C "$out" add --all --force
refs=()
if git -C "$out" diff --cached --quiet; then
  echo "$repo is up to date with bex-co/bex@$SOURCE_SHA"
else
  git -C "$out" -c user.name=bex-release-bot -c user.email=noreply@bex.co \
    commit --quiet -m "Sync from bex-co/bex@$SOURCE_SHA"
  refs+=(HEAD:refs/heads/main)
fi
if [ -n "$version" ] && [ -z "$(git -C "$out" ls-remote origin "refs/tags/v$version")" ]; then
  refs+=("HEAD:refs/tags/v$version")
fi
[ "${#refs[@]}" -gt 0 ] || exit 0
git -C "$out" push --quiet --atomic origin "${refs[@]}"
echo "$repo: pushed ${refs[*]} from bex-co/bex@$SOURCE_SHA"
