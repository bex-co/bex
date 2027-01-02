#!/usr/bin/env bash
# ship-gates.test.sh — ship-gates.sh in this checkout: its red-main report
# against a stubbed `gh` that prints raw run JSON, so the gate's own selection of
# the newest completed, non-cancelled run is what is tested (no network), then
# --detach, --status, --wait and --stop. A red main is a warning, never a stop
# (user decision 2026-10-21). The base ref is HEAD, so the backend-suite gate has
# no changes to test and does not run.
#
# Every case that runs the gate in this checkout is here: they take turns with
# one worktree. ship-gates.checks.test.sh, ship-gates.apps.test.sh and
# ship-gates.suites.test.sh test the gates themselves in a throwaway repository;
# in a container, ship-gates.stop.test.sh tests a gate stopped while its suites
# run and ship-gates.bash32.test.sh one whose steps fail under macOS's bash.
set -euo pipefail
# shellcheck source=scripts/lib/ship-gates-fixture.sh
. "$(dirname "$0")/lib/ship-gates-fixture.sh"
python3 -B "$root/scripts/test_backend_gate.py"
python3 -B "$root/scripts/test_operator_gate.py"
run() { PATH="$tmp:$PATH" bash "$root/scripts/ship-gates.sh" "$@" 2>"$tmp/err"; }
run_ok() { run "$@" || fail "$1: expected the ship to proceed: $(cat "$tmp/err")"; }
# The ship proceeds and the red run is named, so the caller can fix CI first.
run_warned() {
  run "$@" || fail "$1: a red main must never stop the ship: $(cat "$tmp/err")"
  grep -q "warning: main is red" "$tmp/err" || fail "red-main warning missing: $(cat "$tmp/err")"
}
run_quiet() {
  run_ok "$@"
  if grep -q "main is red" "$tmp/err"; then fail "$1: a green main reported red: $(cat "$tmp/err")"; fi
}

stub "[$(r failure completed 10)]"
run_warned HEAD
stub "[$(r timed_out completed 10)]"
run_warned HEAD
stub "[$(r startup_failure completed 10)]"
run_warned HEAD
stub "[$(r failure completed 10)]"
run_warned HEAD --fixes-red-main
grep -q "marked as the fix" "$tmp/err" || fail "--fixes-red-main not acknowledged: $(cat "$tmp/err")"
run_warned --fixes-red-main HEAD

# Every workflow is read in one request: the hourly limit of REST calls is one
# GitHub user's, shared by every session (w36/051).
: >"$tmp/gh.calls"
run_warned HEAD
[ "$(grep -vc '^api repos/' "$tmp/gh.calls")" = 1 ] || fail "CI must be read in one request: $(cat "$tmp/gh.calls")"
for workflow in deploy.yml $(python3 -B "$root/scripts/ci_test_inputs.py" --suites); do
  grep -q "^api graphql .*/actions/workflows/$workflow " "$tmp/gh.calls" || fail "the request leaves out $workflow: $(cat "$tmp/gh.calls")"
  grep -q "warning: main is red — $workflow run for 10abc123d (created 2026-10-05T10:00:00Z) ended failure: https://example.test/runs/10\$" "$tmp/err" \
    || fail "the red $workflow is not named: $(cat "$tmp/err")"
done

# A workflow GitHub does not answer for is named with gh's own error, if it
# gave one, and the others are still judged.
echo null >"$tmp/ci/deploy.yml.json"
run_warned HEAD
grep -q "could not read main's CI status for deploy.yml: GitHub knows no such workflow" "$tmp/err" \
  || fail "the unknown workflow is not named: $(cat "$tmp/err")"
gh_stub <<STUB
[ "\$1 \$2" = "api graphql" ] && python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
echo "gh: Something went wrong while executing your query" >&2
exit 1
STUB
run_warned HEAD
grep -q "could not read main's CI status for deploy.yml: gh: Something went wrong" "$tmp/err" \
  || fail "the unreadable workflow or gh's error is not named: $(cat "$tmp/err")"

# A refusal is a warning that names every workflow, and the ship proceeds. A gh
# that fails without a word is reported too.
gh_stub <<'STUB'
echo '{"errors":[{"type":"RATE_LIMITED","message":"API rate limit exceeded for user ID 1."}]}'
echo "gh: API rate limit exceeded for user ID 1." >&2
exit 1
STUB
run_quiet HEAD
grep -q "could not read main's CI status for deploy.yml .*backend-test.yml.*: gh: API rate limit exceeded" "$tmp/err" \
  || fail "a refusal gave no warning: $(cat "$tmp/err")"
printf '#!/bin/sh\nexit 1\n' >"$tmp/gh"
run_quiet HEAD
grep -q "could not read main's CI status for deploy.yml .*: gh printed nothing" "$tmp/err" \
  || fail "a gh that fails without a word is not reported: $(cat "$tmp/err")"

# An exported GH_TOKEN that GitHub refuses hides gh's own login: the gate reads
# CI again without it, still sees a red main, and says which login it used.
stub "[$(r failure completed 10)]"
gh_stub <<STUB
if [ -n "\${GH_TOKEN:-}\${GITHUB_TOKEN:-}" ]; then
  echo "HTTP 401: Bad credentials (https://api.github.com/graphql)" >&2
  exit 1
fi
[ "\$1 \$2" = "api graphql" ] && exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
exit 1
STUB
GH_TOKEN=refused run_warned HEAD
grep -q "GitHub refused the exported GH_TOKEN/GITHUB_TOKEN, so this run uses gh's own login" "$tmp/err" \
  || fail "a refused GH_TOKEN was not named: $(cat "$tmp/err")"
if grep -q "could not read main's CI status" "$tmp/err"; then
  fail "a refused GH_TOKEN hid main's CI though gh's own login reads it: $(cat "$tmp/err")"
fi
# With no login behind it, the 401 stays a warning that names the token.
printf '#!/bin/sh\necho "HTTP 401: Bad credentials (https://api.github.com/graphql)" >&2\nexit 1\n' >"$tmp/gh"
GH_TOKEN=refused run_quiet HEAD
grep -q "could not read main's CI status for deploy.yml .*: HTTP 401: Bad credentials .*an invalid GH_TOKEN hides a keyring one" "$tmp/err" \
  || fail "a 401 with no login behind it is not reported: $(cat "$tmp/err")"

# A run still in progress or a cancelled one is not evidence of health: look
# past it to the newest real verdict.
stub "[$(r "" in_progress 12),$(r failure completed 11),$(r success completed 10)]"
run_warned HEAD
stub "[$(r cancelled completed 12),$(r failure completed 11)]"
run_warned HEAD
stub "[$(r skipped completed 13),$(r neutral completed 12),$(r failure completed 11)]"
run_warned HEAD
stub "[$(r "" in_progress 13),$(r cancelled completed 12),$(r success completed 11),$(r failure completed 10)]"
run_quiet HEAD

# Whatever the listing order, the newest run decides.
stub "[$(r failure completed 10),$(r success completed 11)]"
run_quiet HEAD
stub "[$(r success completed 10),$(r failure completed 11)]"
run_warned HEAD

# Only main's runs judge main: a manual dispatch elsewhere does not.
stub "[$(r failure completed 12 feature),$(r success completed 11)]"
run_quiet HEAD
stub "[$(r success completed 12 feature),$(r failure completed 11)]"
run_warned HEAD
grep -q "(created 2026-10-05T11:00:00Z)" "$tmp/err" || fail "the warning names no run date: $(cat "$tmp/err")"

stub "[]"
run_ok HEAD
grep -q "warning: no completed deploy run" "$tmp/err" || fail "no completed run gave no warning: $(cat "$tmp/err")"

# The suites run on every main push in their own workflows: a red suite is a
# red main even while the batched deploy runs conclude success, and a suite's
# pull-request run is not main's verdict.
stub "[$(r success completed 10)]"
echo "[$(r failure completed 11)]" >"$tmp/ci/backend-test.yml.json"
run_warned HEAD
grep -q "backend-test.yml run for 11abc123d" "$tmp/err" || fail "the warning does not name the red suite: $(cat "$tmp/err")"
if grep -q "deploy.yml run" "$tmp/err"; then fail "a green deploy is named red: $(cat "$tmp/err")"; fi
echo "[$(r failure completed 12 main pull_request),$(r success completed 10)]" >"$tmp/ci/backend-test.yml.json"
run_quiet HEAD

# Repository security drift (w3/m365) is a warning, never a stop: a gh that
# answers as an admin, with push protection set by $PP. GITHUB_REPOSITORY is
# pinned because CI always sets it to the real repository.
stub "[$(r success completed 10)]"
gh_stub <<STUB
case "\$*" in
  "api graphql"*) exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@" ;;
  "api repos/o/r") printf '{"security_and_analysis":{"secret_scanning":{"status":"enabled"},"secret_scanning_push_protection":{"status":"%s"}}}\n' "\$PP" ;;
  "api repos/o/r/rules/branches/main") echo '[{"type":"deletion","ruleset_id":7},{"type":"non_fast_forward","ruleset_id":7}]' ;;
  "api repos/o/r/rulesets/7") echo '{"id":7,"bypass_actors":[]}' ;;
  "api repos/o/r/rulesets?targets=tag&per_page=100") echo '[{"id":20,"target":"tag","enforcement":"active"}]' ;;
  "api repos/o/r/rulesets/20") cat "$root/.github/release-tags.json" ;;
  *) exit 1 ;;
esac
STUB
GITHUB_REPOSITORY=o/r PP=disabled run_quiet HEAD
grep -q "secret scanning or a ruleset drifted" "$tmp/err" || fail "push protection off gave no warning: $(cat "$tmp/err")"
grep -q "DRIFT: secret_scanning_push_protection is disabled" "$tmp/err" || fail "the warning does not name the setting: $(cat "$tmp/err")"
GITHUB_REPOSITORY=o/r PP=enabled run_quiet HEAD
if grep -q "drifted" "$tmp/err"; then fail "matching settings warned: $(cat "$tmp/err")"; fi

if bash "$root/scripts/ship-gates.sh" 2>/dev/null; then fail "a missing base ref must be refused"; fi

# --detach, --status (w2/133) and --wait (w36/044): the run's state and exit
# status come from a status file, never from a pipeline.
sg() { PATH="$tmp:$PATH" bash "$root/scripts/ship-gates.sh" "$@" >"$tmp/out" 2>"$tmp/err"; }
status_is() { # <want exit> <want state>
  local rc=0
  sg --status || rc=$?
  [ "$rc" = "$1" ] || fail "--status exited $rc, want $1: $(cat "$tmp/out" "$tmp/err")"
  grep -qx "state=$2" "$tmp/out" || fail "--status: want state=$2: $(cat "$tmp/out")"
}
wait_is() { # <seconds> <want exit> <want state>: --wait answers as --status does
  local rc=0
  sg --wait "$1" || rc=$?
  [ "$rc" = "$2" ] || fail "--wait $1 exited $rc, want $2: $(cat "$tmp/out" "$tmp/err")"
  grep -q "^state=$3" "$tmp/out" || fail "--wait $1: want state=$3: $(cat "$tmp/out")"
  cp "$tmp/out" "$tmp/waited"
  sg --status || true
  cmp -s "$tmp/out" "$tmp/waited" || fail "--wait $1 and --status print different things: $(cat "$tmp/waited" "$tmp/out")"
}
rm -f "$BEX_SHIP_GATES_STATUS_FILE" # earlier foreground runs recorded theirs
rc=0
sg --status || rc=$?
[ "$rc" = 3 ] || fail "--status with no run recorded: want exit 3, got $rc"
sg --status HEAD && fail "--status with a base ref must be a usage error"
sg --detach && fail "--detach without a base ref must be a usage error"
wait_is 60 3 none
for bad in "--wait" "--wait soon" "--wait -5" "--wait 5 HEAD" "--detach --wait 5 HEAD"; do
  rc=0
  # shellcheck disable=SC2086 # one argument per word
  sg $bad || rc=$?
  [ "$rc" = 2 ] && grep -q '^usage:' "$tmp/err" && [ ! -s "$tmp/out" ] \
    || fail "$bad must be a usage error with no state on stdout, got exit $rc: $(cat "$tmp/out" "$tmp/err")"
done

# running: a gh that takes several seconds holds the run open.
stub "[$(r success completed 10)]"
gh_stub <<STUB
# The status writer ignores hangups. The commands it starts must not inherit
# that disposition (internal/sandbox's exec tests inspect shell traps).
python3 -B -c 'import signal
if signal.getsignal(signal.SIGHUP) == signal.SIG_IGN:
    open("$tmp/ignored-hup", "w").close()'
sleep 8
exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
STUB
# As on macOS, whose bash 3.2 has no BASHPID: the detached run died on it before
# it recorded anything.
echo 'unset BASHPID' >"$tmp/no-bashpid"
BASH_ENV="$tmp/no-bashpid" sg --detach HEAD || fail "--detach failed: $(cat "$tmp/out" "$tmp/err")"
grep -qx "state=running" "$tmp/out" || fail "--detach must print state=running: $(cat "$tmp/out")"
grep -q "warning: HEAD has no commit that HEAD lacks" "$tmp/err" || fail "--detach did not say at once that there is nothing to test: $(cat "$tmp/err")"
head_sha=$(git -C "$root" rev-parse HEAD)
tree_sha=$(git -C "$root" rev-parse 'HEAD^{tree}')
grep -qx "head=$head_sha" "$tmp/out" && grep -qx "tree=$tree_sha" "$tmp/out" || fail "status lacks head/tree: $(cat "$tmp/out")"
grep -qx "log=$tmp/detach/gates.log" "$tmp/out" || fail "status lacks the log path: $(cat "$tmp/out")"
status_is 2 running
wait_is 0 2 running
wait_is 1 2 running
rc=0
sg --detach HEAD || rc=$?
[ "$rc" = 3 ] || fail "a second --detach while running: want exit 3, got $rc"
# The detached gate survives a hangup without changing what the tests see.
kill -HUP "$(sed -n 's/^pid=//p' "$BEX_SHIP_GATES_STATUS_FILE")"
wait_is 120 0 passed # it returns when the run ends, not after the two minutes
[ "$(($(date +%s) - $(sed -n 's/^finished=//p' "$tmp/waited")))" -lt 60 ] || fail "--wait slept on after the run had ended"
[ ! -f "$tmp/ignored-hup" ] || fail "detached commands inherited ignored SIGHUP"
status_is 0 passed
grep -qx "exit=0" "$tmp/out" || fail "passed status lacks exit=0: $(cat "$tmp/out")"
# passed for another tree is stale, not a pass.
sed -i.bak "s/^tree=.*/tree=0000000000000000000000000000000000000000/" "$BEX_SHIP_GATES_STATUS_FILE"
status_is 1 passed
grep -q "^stale:" "$tmp/out" || fail "a stale pass must say so: $(cat "$tmp/out")"
wait_is 60 1 passed
# failed: a base ref that does not exist fails the gate; the exit status is kept.
stub "[$(r success completed 10)]"
sg --detach no-such-ref || fail "--detach itself must succeed even when the gate fails: $(cat "$tmp/out" "$tmp/err")"
wait_is 120 1 failed
status_is 1 failed
grep -qx "exit=[1-9][0-9]*" "$tmp/out" || fail "failed status lacks the exit status: $(cat "$tmp/out")"
# The suites the log names last are the run's; a script test in it may name some.
printf 'ship-gates: failed suites: nested (exit 2)\nok\nship-gates: failed suites: mobile (exit 1)\n' >>"$(sed -n 's/^log=//p' "$tmp/out")"
status_is 1 failed
[ "$(tail -n 1 "$tmp/out")" = "ship-gates: failed suites: mobile (exit 1)" ] || fail "--status does not name the failed suite: $(cat "$tmp/out")"
# a run killed before it could record its end is reported failed, exit 255.
sed -i.bak -e "s/^state=.*/state=running/" -e "s/^pid=.*/pid=999999/" "$BEX_SHIP_GATES_STATUS_FILE"
status_is 1 failed
grep -qx "exit=255" "$tmp/out" || fail "a dead run must report exit=255: $(cat "$tmp/out")"
if grep -q "failed suites" "$tmp/out"; then fail "a dead run blames a suite: $(cat "$tmp/out")"; fi
sed -i.bak -e "s/^state=.*/state=running/" -e "s/^pid=.*/pid=999999/" "$BEX_SHIP_GATES_STATUS_FILE"
wait_is 60 1 failed
grep -qx "exit=255" "$tmp/out" || fail "--wait on a dead run must report exit=255: $(cat "$tmp/out")"
# --stop ends the gate itself, which runs in a session of its own, and what it
# started; so does a TERM to the recorded pid. The run is then a failure, and
# with none running --stop has nothing to do.
gh_stub <<STUB
exec python3 -B "$tmp/answer.py" "$tmp/ci" "\$@"
STUB
real_git=$(command -v git)
mkdir -p "$tmp/held"
cat >"$tmp/held/git" <<STUB
#!/bin/sh
case "\$*" in "worktree add"* | *"checkout -q --force"*) echo "\$PPID" >"$tmp/held.pid"; sleep 3 ;; esac
exec "$real_git" "\$@"
STUB
chmod +x "$tmp/held/git"
for how in stop term; do
  rm -f "$tmp/held.pid"
  PATH="$tmp/held:$PATH" sg --detach HEAD || fail "--detach failed: $(cat "$tmp/out" "$tmp/err")"
  # As long as the gate runs: on a starved CPU it took over 30 s to get there (w6/442).
  until [ -s "$tmp/held.pid" ]; do
    rc=0
    sg --status || rc=$?
    [ "$rc" = 2 ] || break
    sleep 0.1
  done
  gate_process=$(cat "$tmp/held.pid") || fail "the detached gate never reached its worktree: $(cat "$tmp/detach/gates.log")"
  if [ "$how" = term ]; then kill -TERM "$(sed -n 's/^pid=//p' "$BEX_SHIP_GATES_STATUS_FILE")"; else
    sg --stop || fail "--stop exited $?: $(cat "$tmp/out" "$tmp/err")"
    grep -qx "state=failed" "$tmp/out" || fail "--stop did not print the ended run: $(cat "$tmp/out")"
  fi
  wait_is 60 1 failed
  grep -qx "exit=143" "$tmp/out" || fail "$how: a stopped run must report exit=143: $(cat "$tmp/out")"
  if kill -0 "$gate_process" 2>/dev/null; then fail "$how: the gate outlived its status: $(ps -p "$gate_process" -o pid=,args=)"; fi
done
cp "$BEX_SHIP_GATES_STATUS_FILE" "$tmp/stopped"
sg --stop || fail "--stop with nothing running exited $?: $(cat "$tmp/out" "$tmp/err")"
cmp -s "$BEX_SHIP_GATES_STATUS_FILE" "$tmp/stopped" || fail "--stop with nothing running changed the verdict: $(cat "$BEX_SHIP_GATES_STATUS_FILE")"
sg --stop HEAD && fail "--stop with a base ref must be a usage error"
# a run that records its pass and ends between the two reads has passed: this
# sed records it when the pid is asked for.
real_sed=$(command -v sed)
mkdir -p "$tmp/late-pass"
cat >"$tmp/late-pass/sed" <<STUB
#!/bin/sh
case "\$*" in *'^pid='*) "$real_sed" -i.bak -e 's/^state=running/state=passed/' "$BEX_SHIP_GATES_STATUS_FILE" ;; esac
exec "$real_sed" "\$@"
STUB
chmod +x "$tmp/late-pass/sed"
for late in "--status" "--wait 60"; do
  sed -i.bak -e "s/^state=.*/state=running/" -e "s/^pid=.*/pid=999999/" -e "s/^tree=.*/tree=$tree_sha/" "$BEX_SHIP_GATES_STATUS_FILE"
  # shellcheck disable=SC2086 # one argument per word
  PATH="$tmp/late-pass:$PATH" bash "$root/scripts/ship-gates.sh" $late >"$tmp/out" 2>"$tmp/err" \
    || fail "$late called a pass recorded between its reads a failure: $(cat "$tmp/out" "$tmp/err")"
done
# a foreground run records its verdict too, for the pre-push hook (w2/134).
rm -f "$BEX_SHIP_GATES_STATUS_FILE"
stub "[$(r success completed 10)]"
bash "$root/scripts/ship-gates.sh" HEAD >/dev/null 2>&1 || fail "foreground gate against HEAD failed"
status_is 0 passed
grep -qx "base=HEAD" "$tmp/out" || fail "foreground status lacks base=: $(cat "$tmp/out")"
bash "$root/scripts/ship-gates.sh" no-such-ref >/dev/null 2>&1 && fail "a bad base ref passed"
status_is 1 failed

# In the middle of a rebase, merge or cherry-pick HEAD is not yet the change to
# push: a stopped rebase sits on the base, and a gate started there passed the
# base. Such a start is refused, detached or not, and leaves the recorded
# verdict alone, which --status and --wait still print. The checkout here is a
# linked worktree, whose .git is a file.
half="$tmp/half"
git -C "$repo" worktree add -q -b half "$half"
half_git() { git -C "$half" -c core.hooksPath=/dev/null -c commit.gpgsign=false "$@"; }
half_gate() { (cd "$half" && PATH="$tmp:$PATH" bash scripts/ship-gates.sh "$@") >"$tmp/out" 2>"$tmp/err"; }
for who in theirs mine; do
  half_git checkout -q -b "$who" half
  mkdir -p "$half/docs"
  echo "$who" >"$half/docs/half.txt"
  half_git add docs/half.txt
  half_git commit -qm "$who"
done
half_git format-patch -q -1 theirs -o "$tmp/half-patch"
cp "$BEX_SHIP_GATES_STATUS_FILE" "$tmp/verdict"
start_refused() { # <operation in progress>
  local start rc
  for start in "--detach theirs" "theirs"; do
    rc=0
    # shellcheck disable=SC2086 # one argument per word
    half_gate $start || rc=$?
    [ "$rc" = 1 ] && [ ! -s "$tmp/out" ] && grep -q "git $1 is in progress in $half.*git $1 --continue.*git $1 --abort" "$tmp/err" \
      || fail "ship-gates $start during a $1 exited $rc: $(cat "$tmp/out" "$tmp/err")"
    cmp -s "$BEX_SHIP_GATES_STATUS_FILE" "$tmp/verdict" || fail "ship-gates $start during a $1 changed the recorded verdict: $(cat "$BEX_SHIP_GATES_STATUS_FILE")"
  done
  for start in "--status" "--wait 60"; do
    rc=0
    # shellcheck disable=SC2086 # one argument per word
    half_gate $start || rc=$?
    [ "$rc" = 1 ] && cmp -s "$tmp/out" "$tmp/verdict" || fail "$start during a $1 exited $rc: $(cat "$tmp/out" "$tmp/err")"
  done
}
stops() { half_git "$@" >"$tmp/out" 2>&1 && fail "git $* met no conflict: $(cat "$tmp/out")"; return 0; }
for command in "rebase theirs" "rebase --apply theirs" "merge theirs" "cherry-pick theirs" "revert theirs" "am $tmp/half-patch/0001-theirs.patch"; do
  # shellcheck disable=SC2086 # one argument per word
  stops $command
  start_refused "${command%% *}"
  half_git "${command%% *}" --abort
done
# The first of two picks resolved with a plain commit: only the second is left.
stops cherry-pick theirs "$(git -C "$repo" rev-parse HEAD~1)"
half_git commit -qam "theirs, resolved"
start_refused cherry-pick
half_git cherry-pick --quit
half_git reset -q --hard HEAD~1
# Another checkout of the repository is not held up, and a run with nothing to
# push says so.
stops rebase theirs
cli_gate HEAD || fail "a rebase in another checkout stopped the gate: $(cat "$tmp/err")"
grep -q "warning: HEAD has no commit that HEAD lacks" "$tmp/err" || fail "a gate with nothing to push gave no warning: $(cat "$tmp/err")"
half_git rebase --abort
repo=$half cli_gate half || fail "the gate failed after the rebase had ended: $(cat "$tmp/err")"
if grep -q "HEAD has no commit" "$tmp/err"; then fail "a push with a commit was called empty: $(cat "$tmp/err")"; fi

echo "ship-gates.test: ok"
