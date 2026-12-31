#!/usr/bin/env bash
# push-main.sh — push HEAD to main, through a pull request when main requires one.
#
#   bash scripts/ops/push-main.sh
#
# /land and the workflow jobs that commit to main push with this. It runs
# `git push origin HEAD:main`, and that is all it does while main takes direct
# pushes. When GitHub answers that main takes changes through a pull request
# (docs/runbooks/main-owner-review.md), it pushes HEAD to a branch of its own,
# opens a pull request from it and pushes HEAD to main again. GitHub takes that
# push because HEAD now heads an open pull request: the commits keep their ids,
# and the pull request closes as merged.
#
# The push to main always comes first, so the pre-push hook has judged the
# commits before any branch shows them.
#
# In a workflow job, `gh` needs GH_TOKEN and the job `pull-requests: write`.
#
# Stdout is git's --porcelain answer to the last push to main, which deploy.yml
# reads to tell a lost race from a refusal. Everything else goes to stderr.
#
# Exit: 0 landed · 3 an owner has to approve the change first; its pull request
#       stays open and is named on stderr · 1 refused for any other reason, with
#       nothing left behind · 2 usage.
set -euo pipefail
[ $# -eq 0 ] || { echo "usage: bash scripts/ops/push-main.sh" >&2; exit 2; }
say() { echo "push-main: $*" >&2; }

answer="$(mktemp)" refusal="$(mktemp)"
trap 'rm -f "$answer" "$refusal"' EXIT

# push — HEAD to main. git's answer goes to $answer, what GitHub says about a
# refusal to $refusal and to stderr.
push() {
  local rc=0
  LC_ALL=C git push origin HEAD:main --porcelain >"$answer" 2>"$refusal" || rc=$?
  cat "$refusal" >&2
  return "$rc"
}
needs_pull_request() { grep -q 'Changes must be made through a pull request' "$refusal"; }

branch="land/$(git rev-parse --short=12 HEAD)"
repo="${GITHUB_REPOSITORY:-$(git remote get-url origin | sed -E 's#^.*github\.com[:/]##; s#\.git$##')}"
opened=""
# Deleting the branch closes its pull request.
withdraw() { [ -z "$opened" ] || git push -q origin --delete "refs/heads/$branch" >/dev/null 2>&1 || true; }

landed=1
push || landed=0
if [ "$landed" = 0 ] && needs_pull_request; then
  say "main takes changes through a pull request; opening one from $branch"
  git push -q origin "HEAD:refs/heads/$branch" >&2
  opened=1
  if ! url="$(gh pr create -R "$repo" --head "$branch" --base main --title "$(git log -1 --format=%s)" \
    --body "Opened by \`scripts/ops/push-main.sh\`, because \`main\` takes changes through a pull request.")"; then
    withdraw
    cat "$answer"
    say "could not open the pull request"
    exit 1
  fi
  # GitHub may need a moment to see the new pull request.
  for wait in 2 5 0; do
    if push; then landed=1; break; fi
    needs_pull_request || break
    sleep "$((wait * ${PUSH_MAIN_DELAY:-1}))"
  done
fi

cat "$answer"
if [ "$landed" = 1 ]; then
  withdraw # GitHub keeps the branch when a workflow's token landed it
  [ -z "$opened" ] || say "landed through $url"
  exit 0
fi
waits_for="$(sed -nE 's/^remote: - Waiting on code owner review from (.*)\.[[:space:]]*$/\1/p' "$refusal" | paste -sd';' -)"
if [ -n "$waits_for" ]; then
  # Without $opened, an earlier run opened the pull request.
  [ -n "$opened" ] || url="$(gh pr view "$branch" -R "$repo" --json url -q .url)" || url="the pull request of $branch"
  say "WAITS FOR REVIEW: $url needs an approval from $waits_for"
  exit 3
fi
withdraw
exit 1
