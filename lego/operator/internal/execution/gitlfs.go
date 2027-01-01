/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package execution

import (
	"strconv"
	"time"
)

// GitWithin defines bex_within, which both tenant clone phases run their
// Git LFS downloads under (w41/m12): the checkout of the fetched commit,
// whose LFS filter downloads the repository's LFS files as Render's clone
// does, and each submodule's update.
//
// `bex_within SECONDS COMMAND...` runs COMMAND with its errors on its output
// and returns its status. Once it has run SECONDS, it and every process under
// it get SIGTERM, a line saying it timed out joins the output, and the status
// is 124. git-lfs alone has no such end: one whose credential is always
// refused retried thousands of times in seconds until it was killed, and one
// whose download stalled was still retrying after 75 seconds. git waits for
// its LFS filter to finish before it exits on a signal, so the filter gets the
// signal too (pgrep -P, in the clone image's busybox and on any host).
//
// The whole tree is paused before any of it gets SIGTERM, each process before
// its children are listed, and goes on only once all of it has the signal. A
// process that saw its child end first took its next step: git starts a
// submodule's failed clone a second time, and that clone, on no list, ran on
// past the limit (w42-routine/053). From the limit on the timer ignores the
// stop a finished command sends it, so that it never leaves the tree paused.
//
// The timer's sleep writes nowhere. The stop a fast command sends it can land
// before the forked shell has become sleep, which then loses it and runs out
// the whole limit; holding the output's pipe, it kept the pipeline, and so
// the clone, waiting that long for a checkout that had already finished. A stop
// that lands before the timer has set its trap ends the timer itself, and the
// shell reports "Terminated" as it waits for it: that report goes nowhere too.
//
// The output leaves out each URL's credentials and query: a failed LFS
// download names the signed link it was given, and a repository URL can carry
// a token, so neither reaches a build log or a failure reason. The exit
// status travels through /tmp/bex-within-rc, private to the clone container.
//
// GitWithin also has every git command after it write its messages in English,
// whatever locale the clone image sets. Both phases read git's wording:
// GitLFSCheckout finds its progress meters and a failure's cause by it, and a
// build decides by it whether a failed fetch is worth a retry. Only the
// messages are pinned: under LC_ALL=C, GitSubmoduleUpdate would no longer
// refuse a path with a control character above ASCII.
const GitWithin = `unset LC_ALL
export LC_MESSAGES=C
bex_within_pause() {
  kill -STOP "$1" 2>/dev/null || :
  echo "$1"
  for bex_within_child in $(pgrep -P "$1" 2>/dev/null || :); do
    bex_within_pause "$bex_within_child"
  done
}
bex_within_kill() {
  bex_within_pids=$(bex_within_pause "$1")
  kill -TERM $bex_within_pids 2>/dev/null || :
  kill -CONT $bex_within_pids 2>/dev/null || :
}
bex_within() {
  bex_within_limit=$1
  shift
  rm -f /tmp/bex-within-rc
  {
    "$@" &
    bex_within_pid=$!
    (
      bex_within_sleep=
      trap 'kill "$bex_within_sleep" 2>/dev/null; exit 0' TERM
      sleep "$bex_within_limit" >/dev/null 2>&1 &
      bex_within_sleep=$!
      wait "$bex_within_sleep" || exit 0
      trap '' TERM
      echo 124 > /tmp/bex-within-rc
      echo "bex: git did not finish within its limit of $bex_within_limit seconds: operation timed out"
      bex_within_kill "$bex_within_pid"
    ) &
    bex_within_watch=$!
    bex_within_status=0
    wait "$bex_within_pid" || bex_within_status=$?
    kill -TERM "$bex_within_watch" 2>/dev/null || :
    wait "$bex_within_watch" 2>/dev/null || :
    [ -s /tmp/bex-within-rc ] || echo "$bex_within_status" > /tmp/bex-within-rc
  } 2>&1 | sed -e 's|//[^/@[:space:]]*@|//|g' -e 's|\(https\{0,1\}://[^?[:space:]"'"'"']*\)?[^[:space:]"'"'"']*|\1|g'
  return "$(cat /tmp/bex-within-rc)"
}
`

// LimitSeconds is limit as bex_within's SECONDS argument.
func LimitSeconds(limit time.Duration) string {
	return strconv.Itoa(int(limit / time.Second))
}

// GitLFSCheckout is the shell both tenant clone phases check the fetched
// commit out with, once GitWithin is defined and "$@" holds their git options
// (the transport and the credential helper, so the LFS filter downloads with
// the clone's credential over HTTPS, and a GitHub SSH URL's LFS files come
// over HTTPS too).
//
// The checkout prints git's own progress, as Render's clone does (w41/025).
// A repository's LFS files download behind git's `Filtering content` meter:
// Render's log showed `Filtering content:  66% (2/3)`, `Filtering content:
// 100% (3/3)` and `Filtering content: 100% (3/3), 75.05 MiB | 50.26 MiB/s,
// done.` under one timestamp (community.render.com thread 794, 2021-02), which
// is one line of git's, each update ending in a carriage return. git draws its
// `Updating files` meter under the same switch, and each meter only once its
// step has run for two seconds (GIT_PROGRESS_DELAY). -q keeps out git's
// detached-HEAD advice, which no Render log shows. The output reaches stderr
// once the checkout has ended, when the last meter's line is whole.
//
// A failure names its cause in bex's words, as "$bex_lfs_said", and runs the
// caller's statement for its class, which ends the script: tenant for what a
// retry cannot change (the repository over its LFS quota on GitHub, an LFS
// object missing there, access refused), transient for a network fault or the
// time limit, and other for a checkout that failed without an LFS download
// failing. Each statement reads "$bex_said", git's own output less its
// progress meters and blank lines, so a failure reason does not open with
// them, and "$bex_checkout_rc", its status. For tenant and transient git's
// whole output has already gone to stderr, so a build's log keeps git's own
// smudge error as Render's does (community.render.com thread 21668); a direct
// publish, whose stderr reaches no log, quotes "$bex_said" instead (w41/032).
// git-lfs 3.7.0's messages, against GitHub's batch API answers
// (w41/m12/t001).
func GitLFSCheckout(limit time.Duration, tenant, transient, other string) string {
	minutes := strconv.Itoa(int(limit / time.Minute))
	const head = `could not download the repository's Git LFS files: `
	return `bex_said="$(bex_within ` + LimitSeconds(limit) + ` git "$@" checkout -q --progress FETCH_HEAD)" || {
  bex_checkout_rc=$?
  bex_lfs_class=transient
  case "$bex_checkout_rc:$bex_said" in
    124:*) bex_lfs_said="` + head + `the download did not finish within ` + minutes + ` minutes" ;;
    *"over its data quota"*|*"Bandwidth limit exceeded"*)
      bex_lfs_class=tenant
      bex_lfs_said="` + head + `GitHub says the repository is over its Git LFS data quota" ;;
    *"Object does not exist on the server"*)
      bex_lfs_class=tenant
      bex_lfs_said="` + head + `a file this commit stores in Git LFS does not exist on GitHub"
      bex_lfs_file="$(printf '%s\n' "$bex_said" | sed -n 's/^Error downloading object: \(.*\) ([0-9a-f]*): Smudge error: .*/\1/p' | head -n 1)"
      [ -z "$bex_lfs_file" ] || bex_lfs_said="$bex_lfs_said: \"$bex_lfs_file\"" ;;
    *"Git credentials for "*" not found"*|*"too many authentication attempts"*|*"Authorization error"*|*"Bad credentials"*|*"login attempts exceeded"*|*"Repository not found"*|*"Repository or object not found"*)
      bex_lfs_class=tenant
      bex_lfs_said="` + head + `GitHub refused access to them — check that bex still has access to the repository" ;;
    *"smudge filter lfs failed"*) bex_lfs_said="` + head + `the connection to GitHub failed" ;;
    *) bex_lfs_class= ;;
  esac
  [ -z "$bex_lfs_class" ] || printf '%s\n' "$bex_said" >&2
  bex_said="$(printf '%s\n' "$bex_said" | tr '\r' '\n' | grep -Ev '^((Updating files|Filtering content): +[0-9]+% \(.*)?$' || :)"
  case "$bex_lfs_class" in
    tenant) ` + tenant + ` ;;
    transient) ` + transient + ` ;;
    *) ` + other + ` ;;
  esac
}
[ -z "$bex_said" ] || printf '%s\n' "$bex_said" >&2
`
}
