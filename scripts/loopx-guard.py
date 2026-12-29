#!/usr/bin/env python3
# Copyright 2026.
#
# Licensed under the Apache License, Version 2.0 (the "License");
# you may not use this file except in compliance with the License.
# You may obtain a copy of the License at
#
#     http://www.apache.org/licenses/LICENSE-2.0
#
# Unless required by applicable law or agreed to in writing, software
# distributed under the License is distributed on an "AS IS" BASIS,
# WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
# See the License for the specific language governing permissions and
# limitations under the License.
"""Keep `/loopx` running while its workstream still has actionable work.

The rule — never stop while a next pick exists — is prose in
`.claude/skills/loopx/SKILL.md`, and prose cannot enforce itself: a loop that
writes an end-of-run summary treats writing it as a turn boundary, naming the
next pick in the same breath. This can enforce it.

This script answers questions of fact and keeps time; it never judges. What
"actionable" means, in every mode:

- An open inbox note (`.pm/<wN>/NNN.md`, a name that starts with a digit) is
  actionable. A working document beside it (`builder-issues.md`,
  `RESEARCH-*.md`) is not an item, and neither is `dev-N/` or `routine/`.
- An open milestone (`.pm/<wN>/mN/`) is actionable when at least one of its
  open tasks has every written `depends_on` done. A milestone whose tasks all
  wait on unfinished work elsewhere is *waiting*: it neither holds the loop
  nor wakes the listener, and becomes actionable by itself once the work it
  names is done. Anything under `done/` or `blocked/` never counts.

Each mark belongs to the Claude Code session that armed it: `start` reads the
caller's `CLAUDE_CODE_SESSION_ID`, and the Stop hook consults only the mark of
the session that is stopping. Several sessions can therefore share one
checkout, each running its own loop or none, without blocking each other.
A mark no command has touched for 26 hours is swept as a crashed session's
(Codex has no SessionEnd hook); `wait` touches the caller's mark on every
poll, so a loop that listens for days keeps it.

A parked item whose gate is checkable is *ready* once that gate clears, with
no board change: its workstream line says ``pin must carry `<sha>` `` and the
newest `chore(deploy): pin platform images to <sha>` commit on origin/main
that production rolled onto (its `deploy` job succeeded, by `gh`) pins a
commit that contains every named one, or it says `date gate: <date>` and that
instant has passed, or both (`scripts/pm_gates.py`). `board` lists
such items under `blocked.ready` and makes the first one `next`, after an own
CI failure and before ready board items. Once one is dispatched, the gate it
was dispatched with is remembered: an item its worker parks again with the
same line is not offered again until the line changes.

A drained loop listens by default: `wait` polls `origin/main` with `git fetch`
and exponential backoff, costs no model tokens, and exits when the workstream
gains actionable work or a ready parked item, a routine falls due, one of the
loop's own pushes turned CI red, the idle limit passes, or fetch has failed
for two hours straight. Sessions share this checkout, so it also wakes for an
item a teammate filed here and has not pushed yet. One listener runs per workstream
and set of limits; a second `wait` exits at once. While a listener is alive the
Stop hook lets the turn end and keeps the mark; a drained loop that is *not*
listening is held until it starts one. With `--no-listen`, drained means done,
and no routine runs.

`start --from N` limits a run to the items numbered N and up, and
`--no-routines` to board work. The limits live in the session's mark, so
`board`, `wait` and the Stop hook read them there, and `start` refuses them
without a session id. An item below N, ready, waiting or parked, is as good as
absent for that run: `board` only counts it, under `limits`. Notes and
milestones are numbered apart, and N applies to both. A CI failure of the
loop's own always counts, whatever the limits.

While the orchestrator waits for a background worker, `dispatch <label>` marks
the loop in flight and the Stop hook lets turns end. For a board item the hook
checks the facts itself: once the item has left the open tree, everything is
pushed and Claude Code lists no running subagent, the worker is finished and
the loop is held again, whether or not anyone ran `settle`. Marks without a
board signal (routines, CI fixes) expire on a timer.

A worker shares the orchestrator's session id, and nothing in its environment
tells the two apart. So a worker checks its own ship with `outcome --check`,
which clears nothing: the mark is what `watch` and the Stop hook follow until
the worker's result is in, and only the orchestrator's `outcome` ends it.

`dispatch` also records which paths are already uncommitted. A teammate's
board filing or a foreign edit that was in the tree before the worker started
is not that worker's leftover: `outcome` and the Stop hook count only what
appeared since. It records the commit the worker started from too, so `outcome`
can print the choices the worker's commits carry as `Decision:` lines even when
the worker ended without a result block. And it warns, without refusing, when
LABEL is not the `next` the session's last `board` named, or when no `board`
ran since the last dispatch. Last, it ends the loop's idle window, so that the
next `wait` starts a new one: only a `--chunk` run, or a listener started again
with nothing dispatched in between, continues the last one's.

A drained workstream may also run routines listed in
`.pm/<wN>/routine/README.md` on origin/main. A routine is a named row holding
any command: a slash command with its arguments, a shell command, or a task in
plain words; the guard schedules it and never interprets it. `wait` exits 5
when one is due: its interval has passed, and the day's routine budget is not
spent. A row runs on its own schedule: `when: always` (the default) means
every interval, whatever changed; `when: changed` also requires one of the
row's `paths` (any path when it lists none) to have changed since the last
run, and `routine-done` doubles such a row's interval after an empty run
(capped at 14 days), resetting it after a run that shipped something. A row
that fails three runs in a row drops to one try a day until a run succeeds.
`wait` never sleeps past the next routine's due time, so a schedule holds even
while the board poll is backed off; board work still wins whenever both are
ready. Run state stays in `.git/loopx/`, never on the public board.

`/land` ends at the push and nobody reads CI for that commit afterwards, so
the guard does: `outcome` records the commits a worker pushed, and `board` and
`wait` ask `gh` whether one of those commits may have turned a workflow on main
red. A failure is followed by the jobs that fail in the workflow's newest red
run. Any push since one of them last passed may have broken them, up to the one
they first failed on: a run between the two that was cancelled, or that
`scripts/suite_due.py` batched (it concludes success and tests nothing), leaves
its push untested, so the failure is as likely to be its. So a deploy that was
already red for another reason still tells the loop that broke it a second time.
The report names the range and the jobs. Only a push-triggered run turns a
workflow red here: a scheduled run's head is whatever main was at the time,
which says nothing about who broke it. A scheduled run that passed does count,
because it tested every push before it. Red none of the loop's pushes can have
caused is not reported here; a worker meets it at ship time
(`scripts/ship-gates.sh` names it). Without `gh` the check is skipped and says
so.

A workstream can also be a private board: `<wN>` spelled `.internal/wN` (or
one directory deeper, `.internal/<dir>/wN`) names a board under the gitignored
`.internal/`, which exists only in this checkout. Its items, moves, parked
gates and routine list are read from the working tree, never from origin/main,
and its board moves are never committed; only the code a worker ships reaches
origin/main, and `outcome` still checks that. A `depends_on` such as `w2/m3`
on a private board `.internal/w2` resolves on that board as well as on
`.pm/w2`. Every mode refuses a private board that git does not ignore.
`pushcheck` refuses a push to main whose commit messages or added lines name
a `.internal/` path or an item that exists only on a private board in this
checkout: the repository is public, and the board is private for a reason.

A mistyped workstream would read as a drained one, so `start`, `board`, `wait`,
`outcome`, `routine-due` and `routine-done` exit 2, before they write any
state, when the workstream has no board: no directory in this checkout nor, for
a public board, on origin/main as last fetched. The Stop hook and the other
modes never ask, so a loop whose board is gone can still stop and end.

Modes:

    loopx-guard.py start <wN> [--no-listen] [--from N] [--no-routines]
                                arm a loop for the calling Claude Code session,
                                limited to items numbered N and up, or to board
                                work (--no-listen implies --no-routines).
                                Started again while its worker runs, it keeps
                                that worker's mark
    loopx-guard.py end          disarm the calling session's loop (a genuine Exit)
    loopx-guard.py board <wN>   the facts for the next pick (JSON): own CI
                                failures, ready and waiting items, parked
                                items whose gate cleared, blocked items
                                changed since they were last listed, the due
                                routine, the run's limits if it has any, and
                                the default next step
    loopx-guard.py dispatch <label>
                                mark the calling session's loop as waiting on
                                a background worker (Stop hook lets turns end)
    loopx-guard.py outcome <wN> <id> [<sha>...] [--check]
                                verify a worker's result (JSON): where <id>
                                sits on origin/main, whether the listed
                                commits are there, nothing unpushed, nothing
                                left in the tree that was not there at
                                dispatch, no relative link the item's move
                                into done/ or blocked/ broke in its own files
                                (`broken_links`, each with its rewrite), and
                                the `Decision:` lines of the worker's commits,
                                listed or made here since dispatch; clears the
                                in-flight mark when it holds.
                                With --check, which is how a worker asks, it
                                only reports: the mark and the commits
                                remembered for the CI check stay as they are.
                                <id> is an item, `routine:<name>`, or `ci:<slug>`
    loopx-guard.py pushcheck [--hook]
                                exit 1 unless ship-gates.sh recorded a pass
                                (state=passed, base=origin/main) for the tree
                                of HEAD; with --hook, for each ref the git
                                pre-push hook pipes in on stdin that updates
                                main. A push of only board, docs or markdown
                                needs that pass too: the gate checks its links
                                and owners in seconds (w36/053). A push that
                                names a private board's path or one of its
                                items is refused even with a pass, and so is
                                one over a main this checkout has not fetched
    loopx-guard.py settle       clear the in-flight mark by hand
    loopx-guard.py watch <label> <transcript> [--idle MIN] [--poll SEC]
                                wake the orchestrator when the worker for
                                <label> stops without a result: run in the
                                background right after `dispatch`, with the
                                worker's output file. Exits 0 once <label> is
                                no longer in flight (verified or settled), 7
                                when <transcript> has not changed for --idle
                                minutes while no ship gate runs (without
                                --idle: 90, or 15 once the item has shipped to
                                done/ or blocked/), 9 when the mark is past
                                its limit
    loopx-guard.py routine-due <wN>
                                the next due routine on origin/main (JSON)
    loopx-guard.py routine-done <wN> <name> found|empty|failed
                                record a routine run and reschedule it
    loopx-guard.py wait <wN> [--min S] [--max S] [--give-up S] [--chunk S]
                     [--fetch-give-up S]
                                block until origin/main (or an unpushed filing
                                in this checkout) gives <wN> something to
                                do, or a parked item's gate clears; exit 0
                                board work, 5 routine due, 6 own CI
                                failure, 3 idle limit, 4 fetch failing,
                                10 chunk elapsed (call again), 11 another
                                listener is already running, 2 no such board
                                or a bad argument
    loopx-guard.py              Stop hook: reads the hook payload on stdin and
                                blocks the stop while this session's loop has work
    loopx-guard.py forget       SessionEnd hook: drop the ending session's mark

Outside Claude Code there is no Stop hook, so without a session id `start` arms
nothing and says so; `board`, `outcome`, `wait` and the routine modes work the
same everywhere, and the skill's exit rules still apply. Non-Claude harnesses
(such as Antigravity or Codex) can pass `--session <id>` (before or after the
subcommand) or set `LOOPX_SESSION_ID` (Antigravity's `ANTIGRAVITY_CONVERSATION_ID`
is picked up automatically) so `start`, `dispatch`, `outcome`, `settle` and `end`
track pre-dispatch dirty baselines, hand-overs and multi-session collisions in
`.git/loopx/`, and `wait` keeps that mark fresh.
"""

from __future__ import annotations

import hashlib
import importlib.util
import json
import os
import pathlib
import posixpath
import random
import re
import shutil
import subprocess
import sys
import time
import urllib.parse
from types import ModuleType
from typing import NamedTuple

import pm_gates
import suite_due

# The limits below marked (w36/044) were compared on 2026-12-24 with the loops
# run since 2026-11-16 on Claude Opus 5.5 and 5.6, and kept. A worker's time
# leaves out pauses of over 30 minutes, such as a machine that slept.

# A stop attempt that makes no progress may repeat; bound it rather than spin.
# No session was refused more than 5 stops (w36/044).
MAX_BLOCKS_WITHOUT_PROGRESS = 25
# A mark untouched this long belongs to a session that ended without SessionEnd
# (a crash, or a harness such as Codex that has no SessionEnd hook). A live loop
# rewrites its mark on start, dispatch, settle, outcome and each Stop, and `wait`
# touches it on every poll, so this only has to outlast INFLIGHT_MAX (12 h).
STALE_SECONDS = 26 * 3600.0

# `wait` defaults: 2 min first poll, doubling, capped at 30 min, 24 h idle limit.
# Of 29 listens that board work ended, 2 had run for over 12 h, the longest
# 20.5 h, and listening makes no model request (w36/044).
WAIT_MIN = 120.0
WAIT_MAX = 1800.0
WAIT_GIVE_UP = 24 * 3600.0
# How often `board` lists every parked item again. A gate only production or an
# upstream project clears, such as a node replacement, changes no file. No
# longer than WAIT_GIVE_UP, so the `board` call after an idle exit lists them.
REVIEW_AGAIN = 24 * 3600.0
# Fetch may fail this long in a row (a sleeping laptop, a flaky network) before
# the listener gives up; it keeps backing off normally meanwhile.
WAIT_FETCH_GIVE_UP = 2 * 3600.0
EXIT_WORK, EXIT_GAVE_UP, EXIT_FETCH, EXIT_ROUTINE, EXIT_CI, EXIT_CHUNK, EXIT_BUSY = 0, 3, 4, 5, 6, 10, 11
# `watch` exits. A worker that ends its turn while its own background work
# (a gate, a Monitor) is still running is never woken again, and its completion
# notification reads like an interim one: one loop waited 41 h on an item whose
# commit sat unpushed (2026-12-21). A worker's transcript changes at least
# every 10 minutes while it runs (Bash caps a foreground command there).
EXIT_SETTLED, EXIT_IDLE, EXIT_LOST = 0, 7, 9
WATCH_IDLE = 90 * 60.0
# Once its item has shipped, a worker has only its cleanup and its result block
# left. Silence then is most likely a command that waits for a person's approval,
# which nobody sees in the background. Confirmed for one wait of 1.5 h, inferred for
# four of up to 22 h (w42-routine/032).
WATCH_IDLE_SHIPPED = 15 * 60.0
WATCH_POLL = 60.0

# A board item's worker marked in flight longer than this is presumed lost.
# The longest of 866 worked for 8.9 h (w36/044).
INFLIGHT_MAX = 12 * 3600.0
# A routine or CI-fix worker has no board signal, so only this timer ends its mark.
# The longest of 155 worked for 1.4 h (w36/044).
INFLIGHT_UNTRACKED_MAX = 3 * 3600.0
# Once an item has left the open tree, its worker has this long to finish shipping.
# A detached `ship-gates.sh` run that is still alive extends it (w2/133), since a
# gate alone can take 30 minutes; INFLIGHT_MAX still ends the mark.
INFLIGHT_SHIP_GRACE = 30 * 60.0
# A routine that failed this many runs in a row retries once per paused interval.
ROUTINE_FAILURES_BEFORE_PAUSE = 3
ROUTINE_PAUSED_INTERVAL = 24 * 3600.0
# CI: how long a pushed commit is watched. A push deploys only once the
# production pin is 6 hours old (deploy.yml's `min_age`), and then the deploy
# runs for up to an hour and the loop may be busy with an item.
CI_WINDOW = 10 * 3600.0
# How many runs one `gh` listing reads. It is unfiltered, so what it covers
# shrinks as the repository gets busier: 400 runs were 5 to 8 hours on
# 2026-11-15 and 1.8 to 2.9 on 2026-12-23. When it does not reach the oldest
# commit recorded in the last CI_DEEP_WINDOW, `board` reads CI_RUNS_DEEP. By
# then a push's own suites have answered, and a red deploy is always recent.
CI_RUNS = 400
CI_RUNS_DEEP = 1600
CI_DEEP_WINDOW = 4 * 3600.0
# Where a red workflow's failure began is read from its own history, every run
# with its jobs: a page of 100 runs is one request, and one point of the 5,000
# an hour GitHub allows. A busy day has about 25 deploy runs an hour.
CI_HISTORY_PAGES = 3
CI_HISTORY = """query($url: URI!, $after: String) {
  resource(url: $url) { ... on WorkflowRun { workflow {
    runs(first: 100, after: $after, orderBy: {field: CREATED_AT, direction: DESC}) {
      pageInfo { endCursor hasNextPage }
      nodes { databaseId event createdAt url checkSuite {
        status conclusion branch { name } commit { oid }
        checkRuns(first: 100, filterBy: {checkType: LATEST}) { nodes { name conclusion } }
      } }
    }
  } } }
}"""
# The production pin: how many pin commits `board` reads back, and the job that
# rolls production onto one. deploy.yml's `deploy` job writes the pin to main
# first and rolls after (w8-routine/518); 15368 is the GitHub Actions app.
PINS_READ = 20
DEPLOY_WORKFLOW = ".github/workflows/deploy.yml"
ROLLED_QUERY = """query($owner: String!, $name: String!, $rev: String!) {
  repository(owner: $owner, name: $name) { object(expression: $rev) { ... on Commit {
    checkSuites(first: 100, filterBy: {appId: 15368}) { nodes {
      workflowRun { file { path } }
      checkRuns(first: 5, filterBy: {checkName: "deploy", checkType: LATEST}) { nodes { status conclusion } }
    } }
  } } }
}"""
# A completed run with one of these conclusions is no verdict; any other
# conclusion but `success` is red (the same reading as scripts/ci-red-streak.sh).
CI_NO_VERDICT = ("cancelled", "skipped", "neutral")
# While a pushed commit's CI is still running or cannot be read, poll at least this often.
CI_WATCH_PAUSE = 300.0
# A red workflow that has not run again for this long is no longer tracked.
CI_OWNED_MAX = 7 * 24 * 3600.0
# Routines: runs allowed per rolling 24 h, and the cap for a backed-off interval.
# On 2026-12-24 nothing used either, so neither could be measured (w36/044):
# each busy list sets a budget of its own, and no row is `when: changed`.
ROUTINE_BUDGET = 4
ROUTINE_MAX_INTERVAL = 14 * 24 * 3600.0
# A routine row's name: its identity in run state and in `routine-done`.
ROUTINE_NAME = re.compile(r"[a-z0-9][a-z0-9-]{0,63}")
WHEN = ("changed", "always")
DURATION = re.compile(r"(\d+(?:\.\d+)?)\s*(m|h|d|w)")
DURATION_UNITS = {"m": 60, "h": 3600, "d": 86400, "w": 7 * 86400}

SESSION_ID = re.compile(r"[A-Za-z0-9_-]{1,128}")
# `w2` is the public board `.pm/w2`; `.internal/w2` and `.internal/<dir>/w2`
# are private boards (module docstring). No group here may capture: the
# patterns below that embed this one count their groups.
PRIVATE_PREFIX = ".internal/"
WORKSTREAM = re.compile(r"(?:\.internal/(?:\.?[A-Za-z0-9_-][A-Za-z0-9_.-]*/)?)?w\d+(?:-[a-z0-9]+)*")
ITEM_ID = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.-]{0,127}")
# A worker with no board item: `routine:<name>` or `ci:<workflow slug>`.
PSEUDO_ID = re.compile(r"(?:routine|ci):[a-z0-9][a-z0-9-]{0,63}")
ITEM_LABEL = re.compile(rf"({WORKSTREAM.pattern})/([A-Za-z0-9][A-Za-z0-9_.-]{{0,127}})")
COMMIT = re.compile(r"[0-9a-fA-F]{7,40}")
# The three names on a board. Directly under `.pm/<wN>/` only a milestone
# directory and a numbered note are items; a working document is not.
MILESTONE, TASK, NOTE = r"m\d[\w.-]*", r"t\d+[\w.-]*", r"\d[\w.-]*"
MILESTONE_NAME = re.compile(MILESTONE)
NOTE_NAME = re.compile(rf"{NOTE}\.md")
TASK_FILE = re.compile(rf"{TASK}\.md")
# A task in one of these states is finished, or is not this loop's to start.
TASK_FINISHED = ("done", "abandoned", "superseded", "moved")
TASK_HELD = ("blocked", "deferred")
DEP_TASK = re.compile(rf"({WORKSTREAM.pattern})/({MILESTONE})/({TASK})")
DEP_MILESTONE = re.compile(rf"({WORKSTREAM.pattern})/({MILESTONE})")
DEP_NOTE = re.compile(rf"({WORKSTREAM.pattern})/({NOTE})")
REMOTE_REF = "origin/main"
# The loop has nothing unpushed when it pulls. A fast-forward never stashes a
# teammate's uncommitted files: it refuses when it would overwrite one.
PULL = "git pull --ff-only origin main"
# `outcome` prints at most this many leftover paths, and always their count.
LEFTOVER_SHOWN = 50
# An item named in a commit's subject, such as `close w36/051` or `(w22/m1224)`.
NAMED_ITEM = re.compile(rf"(?<![\w./-])({WORKSTREAM.pattern}/m?\d[\w-]*)")
# HEAD's reflog entry for a commit made in this checkout, not one pulled into it.
MADE_HERE = re.compile(
    r"(?:commit|cherry-pick|revert|am)\b|(?:pull|rebase)\b.*?\((?:pick|continue|reword|edit|squash|fixup)\):"
)
DECISION = re.compile(r"(?:[-*] )?Decision:(.*)")
# Where a decision that was wrapped over several lines ends: a blank line, a list item, a trailer.
DECISION_END = re.compile(r"\s*$|[-*] |[A-Z][a-z]+(?:-[A-Za-z]+)+: ")


class Limits(NamedTuple):
    """What a run takes from its workstream; the default is everything."""

    first: int | None = None  # items numbered this and up, notes and milestones alike
    routines: bool = True

    def take(self, name: str) -> bool:
        """Whether the item NAME (`m53`, `089.md`) is this run's; a name without a number always is."""
        number = re.match(r"m?(\d+)", name)
        return self.first is None or number is None or int(number.group(1)) >= self.first

    def __str__(self) -> str:
        """For people: empty without limits."""
        parts = [] if self.first is None else [f"items numbered {self.first} and up"]
        if not self.routines:
            parts.append("no routines")
        return " and ".join(parts)


EVERYTHING = Limits()


def project_dir() -> pathlib.Path:
    return pathlib.Path(os.environ.get("CLAUDE_PROJECT_DIR") or os.getcwd())


def is_private(workstream: str) -> bool:
    return workstream.startswith(PRIVATE_PREFIX)


def board_root(workstream: str) -> str:
    """The directory holding a workstream's items, relative to the repository root."""
    return workstream if is_private(workstream) else f".pm/{workstream}"


def private_root(workstream: str) -> str | None:
    return workstream if is_private(workstream) else None


def state_key(workstream: str) -> str:
    """A workstream as a file-name part: `w2` stays `w2`, `.internal/w2` is `internal-w2`."""
    return re.sub(r"[^A-Za-z0-9-]+", "-", workstream).strip("-")


def state_dir() -> pathlib.Path:
    """Runtime state, never project content: `.git/` is inherently untracked."""
    git = project_dir() / ".git"
    if git.is_dir():
        return git / "loopx"
    # Worktrees and odd checkouts: fall back to a per-repo temp directory.
    import tempfile

    key = hashlib.sha256(str(project_dir()).encode()).hexdigest()[:16]
    return pathlib.Path(tempfile.gettempdir()) / f"loopx-{key}"


def mark_path(session: object) -> pathlib.Path | None:
    """The session's mark, or None for a missing or unsafe session id."""
    if not isinstance(session, str) or not SESSION_ID.fullmatch(session):
        return None
    return state_dir() / f"{session}.json"


def wait_path(workstream: str, limits: Limits) -> pathlib.Path:
    """The state of the listener for a workstream under LIMITS: idle start, pid, session, gave_up.

    Loops with different limits wait for different things, so each has its own.
    `state_key` never yields a dot, so no workstream's name can read as a limit.
    """
    first = "" if limits.first is None else f".from-{limits.first}"
    return state_dir() / f"wait-{state_key(workstream)}{first}{'' if limits.routines else '.no-routines'}.state"


def board_state_path(workstream: str) -> pathlib.Path:
    """Which blocked items `board` has already listed, by content hash."""
    return state_dir() / f"board-{state_key(workstream)}.state"


def handed_path(workstream: str) -> pathlib.Path:
    """The gate line each parked item had when a worker was last dispatched for it."""
    return state_dir() / f"handed-{state_key(workstream)}.state"


def ci_state_path(workstream: str) -> pathlib.Path:
    """The loop's recent pushes, and the workflows one of them turned red."""
    return state_dir() / f"ci-{state_key(workstream)}.state"


def pins_state_path() -> pathlib.Path:
    """The production pins `gh` said rolled: one fact for every workstream."""
    return state_dir() / "pins.state"


_SESSION_OVERRIDE: str | None = None


def calling_session_info() -> tuple[pathlib.Path | None, bool]:
    """The calling session's mark path and whether it is a Claude Code Stop-hook session."""
    if _SESSION_OVERRIDE is not None:
        return mark_path(_SESSION_OVERRIDE), False
    if claude := os.environ.get("CLAUDE_CODE_SESSION_ID"):
        return mark_path(claude), True
    if explicit := os.environ.get("LOOPX_SESSION_ID") or os.environ.get("ANTIGRAVITY_CONVERSATION_ID"):
        return mark_path(explicit), False
    return None, False


def calling_session() -> pathlib.Path | None:
    return calling_session_info()[0]


def read_json(path: pathlib.Path) -> dict:
    try:
        data = json.loads(path.read_text())
    except Exception:
        return {}
    return data if isinstance(data, dict) else {}


def mark_limits(state: dict) -> Limits:
    """The limits in a mark. One an older guard wrote holds only `listen`: no listening, no routines."""
    first = state.get("from")
    routines = state.get("routines", state.get("listen", True))
    return Limits(first if isinstance(first, int) else None, routines is not False)


def calling_limits(workstream: str) -> Limits:
    """The limits of the calling session's loop on WORKSTREAM; none when it runs no such loop."""
    mark = calling_session()
    state = read_json(mark) if mark else {}
    return mark_limits(state) if state.get("workstream") == workstream else EVERYTHING


def write_json(path: pathlib.Path, data: dict) -> None:
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(json.dumps(data))
    except OSError:
        pass


def sweep() -> None:
    """Drop marks no live loop has touched for STALE_SECONDS."""
    cutoff = time.time() - STALE_SECONDS
    for path in state_dir().glob("*.json"):
        try:  # another session may remove its own mark meanwhile
            if path.stat().st_mtime < cutoff:
                path.unlink()
        except OSError:
            pass


def natural(name: str) -> list:
    """Sort key that orders m9 before m10 and 089.md before 1014.md."""
    return [int(part) if part.isdigit() else part for part in re.split(r"(\d+)", name)]


def classify(entries: list[tuple[str, bool]], limits: Limits = EVERYTHING) -> tuple[list[str], list[str]]:
    """Open milestones and inbox notes among (name, is_dir) top-level entries that LIMITS take.

    `done/` and `blocked/` are directories that are not `mN`, so work that
    moved there never counts.
    """
    entries = [(name, is_dir) for name, is_dir in entries if limits.take(name)]
    milestones = sorted((name for name, is_dir in entries if is_dir and MILESTONE_NAME.fullmatch(name)), key=natural)
    notes = sorted((name for name, is_dir in entries if not is_dir and NOTE_NAME.fullmatch(name)), key=natural)
    return milestones, notes


def git(*args: str) -> subprocess.CompletedProcess:
    return subprocess.run(
        ["git", *args],
        cwd=project_dir(),
        capture_output=True,
        text=True,
        check=False,
    )


class Tree:
    """Everything under `.pm/`, in the working tree or at a git ref.

    PRIVATE, a private board's root, is added from the working tree whatever
    REF is: it exists nowhere else.
    """

    def __init__(self, ref: str | None = None, private: str | None = None) -> None:
        self.ref = ref
        self.ok = True
        self.private = private
        self.files: set[str] = set()
        self.local: set[str] = set()  # read from disk even when REF is set
        self.kids: dict[str, dict[str, bool]] = {}
        if private:
            self._walk(private, workstream_depth=0, local=True)
        if ref is None:
            self._walk(".pm", workstream_depth=1)
            return
        listed = git("ls-tree", "-r", "-z", "--name-only", ref, "--", ".pm/")
        if listed.returncode != 0:
            self.ok = False
            return
        for path in listed.stdout.split("\0"):
            if path:
                self._add(path)

    def _walk(self, top: str, workstream_depth: int, local: bool = False) -> None:
        """Add the files under TOP; a workstream directory sits WORKSTREAM_DEPTH below it."""
        base = project_dir()
        for dirpath, dirnames, filenames in os.walk(base / top):
            rel = pathlib.Path(dirpath).relative_to(base).as_posix()
            # Infer directories from files just as ls-tree does. A move
            # can leave empty milestone directories in the checkout.
            for name in filenames:
                self._add(f"{rel}/{name}")
                if local:
                    self.local.add(f"{rel}/{name}")
            # Skip each workstream's archive. An open milestone's own
            # done/ may hold its only remaining file before closeout.
            if rel.count("/") - top.count("/") == workstream_depth and "done" in dirnames:
                dirnames.remove("done")

    def _add(self, path: str) -> None:
        self.files.add(path)
        is_dir = False
        parent, _, name = path.rpartition("/")
        while parent:
            siblings = self.kids.setdefault(parent, {})
            siblings[name] = siblings.get(name, False) or is_dir
            is_dir = True
            parent, _, name = parent.rpartition("/")

    def children(self, directory: str) -> list[tuple[str, bool]]:
        """(name, is_dir) for each entry directly inside DIRECTORY."""
        return sorted(self.kids.get(directory, {}).items())

    def has_dir(self, path: str) -> bool:
        parent, _, name = path.rpartition("/")
        return self.kids.get(parent, {}).get(name) is True

    def read_many(self, paths: list[str]) -> dict[str, str]:
        """The text of each of PATHS that exists."""
        texts: dict[str, str] = {}
        on_disk = set(paths) if self.ref is None else self.local
        for path in paths:
            if path in on_disk:
                try:
                    texts[path] = (project_dir() / path).read_text(encoding="utf-8", errors="replace")
                except OSError:
                    pass
        paths = [path for path in paths if path not in on_disk]
        if not paths:
            return texts
        batch = subprocess.run(
            ["git", "cat-file", "--batch"],
            cwd=project_dir(),
            input="".join(f"{self.ref}:{path}\n" for path in paths).encode(),
            capture_output=True,
            check=False,
        )
        data, at = batch.stdout, 0
        for path in paths:
            newline = data.find(b"\n", at)
            if newline < 0:
                break
            header = data[at:newline].split()
            at = newline + 1
            if len(header) != 3:  # "<name> missing"
                continue
            size = int(header[2])
            texts[path] = data[at : at + size].decode("utf-8", "replace")
            at += size + 1
        return texts


def frontmatter(text: str) -> dict[str, str]:
    """The leading `---` block's keys.

    A list becomes comma-separated, however it is written: inline, as `- item`
    rows, or as a `[...]` that prettier wrapped over several indented lines.
    """
    lines = text.splitlines()
    if not lines or lines[0].strip() != "---":
        return {}
    meta: dict[str, str] = {}
    key = None
    for line in lines[1:80]:
        if line.strip() == "---":
            break
        # A comment ends with its line: drop it before the rows are joined.
        line = re.sub(r"\s+#.*$", "", line)
        found = re.match(r"([A-Za-z_]+):\s*(.*)$", line)
        if found:
            key = found.group(1)
            meta[key] = found.group(2).strip()
        elif key and line[:1].isspace() and line.strip():
            meta[key] += "," + line.strip().removeprefix("- ")
    return meta


def unquoted(value: str) -> str:
    return value.strip().strip("\"'")


def task_status(text: str) -> str:
    return unquoted(frontmatter(text).get("status", "todo")).lower()


def dep_ids(value: str) -> list[str]:
    return [dep for dep in map(unquoted, re.split(r"[\[\],]", value)) if dep]


def dep_unmet(tree: Tree, dep: str) -> bool:
    """True while the task, milestone, or note DEP names is still open or blocked.

    A name that resolves to nothing (dropped, renamed, mistyped) never holds
    work back: the worker's triage deals with it. On a private board `w2/...`
    also names that board's own items, which is how its items cite each other.
    """

    def places(queue: str) -> list[str]:
        roots = [board_root(queue)]
        if tree.private and queue == tree.private.rsplit("/", 1)[-1]:
            roots.append(tree.private)
        return [f"{root}/{place}" for root in roots for place in ("", "blocked/")]

    found = DEP_TASK.fullmatch(dep)
    if found:
        queue, milestone, task = found.groups()
        paths = [f"{place}{milestone}/{task}.md" for place in places(queue)]
        # A task marked finished where it stands is met, as `board` reads it.
        texts = tree.read_many([path for path in paths if path in tree.files])
        return any(task_status(text) not in TASK_FINISHED for text in texts.values())
    found = DEP_MILESTONE.fullmatch(dep)
    if found:
        queue, milestone = found.groups()
        return any(tree.has_dir(f"{place}{milestone}") for place in places(queue))
    found = DEP_NOTE.fullmatch(dep)
    if found:
        queue, note = found.groups()
        note = note.removesuffix(".md")
        return any(f"{place}{note}.md" in tree.files for place in places(queue))
    return False


def board(tree: Tree, workstream: str, limits: Limits) -> dict:
    """Ready milestones and notes in pick order, and what each waiting milestone waits on."""
    root = board_root(workstream)
    names, notes = classify(tree.children(root), limits)
    milestones = {
        name: [task for task, nested in tree.children(f"{root}/{name}") if not nested and TASK_FILE.fullmatch(task)]
        for name in names
    }
    texts = tree.read_many([f"{root}/{name}/{task}" for name, tasks in milestones.items() for task in tasks])

    ready: list[str] = []
    waiting: dict[str, list[str]] = {}
    for name, tasks in milestones.items():
        held: list[str] = []
        live = 0
        workable = False
        for task in tasks:
            meta = frontmatter(texts.get(f"{root}/{name}/{task}", ""))
            status = unquoted(meta.get("status", "todo")).lower()
            if status in TASK_FINISHED:
                continue
            live += 1
            if status in TASK_HELD:
                held.append(f"{workstream}/{name}/{task.removesuffix('.md')} ({status})")
                continue
            unmet = [dep for dep in dep_ids(meta.get("depends_on", "")) if dep_unmet(tree, dep)]
            if not unmet:
                workable = True
                break
            held += unmet
        # No live task at all (no task files, or every one finished) still needs
        # a worker: to triage it, or to close it out.
        if workable or not live:
            ready.append(name)
        else:
            waiting[name] = sorted(set(held))
    return {"milestones": ready, "notes": notes, "waiting": waiting}


def contains_file(directory: pathlib.Path) -> bool:
    return directory.is_dir() and any(path.is_file() for path in directory.rglob("*"))


def live_entries(directory: pathlib.Path) -> list[tuple[str, bool]]:
    """(name, is_dir) for each entry of DIRECTORY on disk; a directory a move left empty is not one."""
    if not directory.is_dir():
        return []
    return [(p.name, p.is_dir()) for p in directory.iterdir() if p.is_file() or contains_file(p)]


def actionable(workstream: str, limits: Limits) -> tuple[list[str], list[str]]:
    """Ready milestones and open inbox notes in the working tree, in pick order."""
    try:
        facts = board(Tree(private=private_root(workstream)), workstream, limits)
        return facts["milestones"], facts["notes"]
    except Exception:
        # Never let a parsing surprise release the loop: fall back to "it exists".
        return classify(live_entries(project_dir() / board_root(workstream)), limits)


def digest(line: str) -> str:
    return hashlib.sha256(line.encode()).hexdigest()[:16]


def parked_gates(tree: Tree, workstream: str, limits: Limits) -> dict[str, tuple[pm_gates.Gate, str]]:
    """Each parked item with a checkable gate, in pick order: the gate and a digest of its line."""
    root = board_root(workstream)
    milestones, notes = classify(tree.children(f"{root}/blocked"), limits)
    if not milestones and not notes:
        return {}
    lines = pm_gates.parked_lines(tree.read_many([f"{root}/README.md"]).get(f"{root}/README.md", ""))
    gates = {}
    for name in [*milestones, *notes]:
        text = pm_gates.gate_text(lines[name]) if name in lines else None
        gate = pm_gates.parse(text) if text else None
        if gate and (gate.commits or gate.after is not None):
            gates[name] = (gate, digest(lines[name]))
    return gates


def deploy_verdict(producer: str, why: list[str]) -> str | None:
    """How deploy.yml's `deploy` job ended on the commit PRODUCER, its latest attempt in any run.

    `success` once one rolled production; otherwise `in progress`, the last
    conclusion (`failure`, `cancelled`, …) or `not run`. None when `gh` cannot
    say, its reason then added to WHY.
    """
    fields = ("-F", "owner={owner}", "-F", "name={repo}", "-f", f"rev={producer}", "-f", f"query={ROLLED_QUERY}")
    answer = gh_json("api", "graphql", *fields, why=why)
    try:
        commit = answer["data"]["repository"]["object"]
        if commit is None:
            why.append(f"GitHub has no commit {producer}")
            return None
        suites = commit["checkSuites"]["nodes"]
        jobs = [
            job
            for suite in suites
            if ((suite.get("workflowRun") or {}).get("file") or {}).get("path") == DEPLOY_WORKFLOW
            for job in suite["checkRuns"]["nodes"]
        ]
    except (AttributeError, KeyError, TypeError):
        if answer is not None:
            why.append("gh answered without the commit's check suites")
        return None
    verdicts = [
        (job.get("conclusion") or "").lower() if job.get("status") == "COMPLETED" else "in progress" for job in jobs
    ]
    if "success" in verdicts:
        return "success"
    return "in progress" if "in progress" in verdicts else verdicts[-1] if verdicts else "not run"


def production_pin(ref: str = REMOTE_REF) -> tuple[str | None, str | None]:
    """What production runs: the producer of the newest pin on REF that rolled, and a note on that reading.

    deploy.yml writes `chore(deploy): pin platform images to <sha>` to main
    before its `deploy` job rolls production onto it, and that roll can fail
    or still be running, so a pin is production's only once a `deploy` job on
    <sha> succeeded (w8-routine/518). Newer pins that did not roll are passed
    over, and the note names them. A `deploy` job that failed after Argo had
    synced counts as not rolled too, until the next pin rolls. A success is
    kept in `pins.state`, so `gh` is asked about a pin until it rolls and
    then never again. When `gh` cannot say, the pin it was asked about (the
    newest not known to be unrolled) is taken as written, and the note says so.
    The pin is None, with a note, when none of the PINS_READ newest rolled.
    """
    listed = git("log", "-n", str(PINS_READ), "-E", f"--grep={pm_gates.PIN_GREP}", "--format=%s", ref, "--")
    pins = []
    for subject in listed.stdout.splitlines() if listed.returncode == 0 else ():
        found = pm_gates.PIN_SUBJECT.match(subject)  # the grep also matches body lines
        if found:
            pins.append(found.group(1))
    if not pins:
        return None, None
    path = pins_state_path()
    kept = read_json(path).get("rolled")
    rolled = {p for p in kept if isinstance(p, str)} if isinstance(kept, list) else set()
    passed: list[str] = []  # newer pins that did not roll, with their deploy job's state
    for producer in pins:
        newer = f"newer pin{'s' if len(passed) > 1 else ''} {', '.join(passed)} did not roll; " if passed else ""
        why: list[str] = []
        verdict = "success" if producer in rolled else deploy_verdict(producer, why)
        if verdict is None:
            return producer, (
                f"{newer}could not read whether pin `{producer}` rolled ({'; '.join(why) or 'no answer'}), "
                "so it is taken as production's as written"
            )
        if verdict == "success":
            if producer not in rolled:
                write_json(path, {"rolled": [p for p in pins if p in rolled or p == producer]})
            return producer, f"{newer}production runs `{producer}`" if newer else None
        passed.append(f"`{producer}` (deploy job {verdict})")
    return None, f"no pin on {ref} rolled, of the {len(pins)} read: {', '.join(passed)}"


def is_ancestor(sha: str, of: str) -> bool:
    return git("merge-base", "--is-ancestor", sha, of).returncode == 0


def gate_facts(tree: Tree, workstream: str, limits: Limits, ref: str = REMOTE_REF) -> dict:
    """Parked items whose checkable gate holds now, in pick order.

    `ready`: every commit the gate names is an ancestor of the production pin
    on REF (`production_pin`: the newest that rolled) and its date gate (if
    any) has passed, and no worker was already dispatched with this exact
    line. `next_in`: seconds until the soonest date gate still ahead.
    `problems`: commits that are not on REF, such as an id a rebase replaced,
    so no pin will ever carry them. `pin_note`: newer pins that did not roll,
    or that `gh` could not say.
    """
    gates = parked_gates(tree, workstream, limits)
    named = any(gate.commits for gate, _ in gates.values())
    pin, pin_note = production_pin(ref) if named else (None, None)
    handed = read_json(handed_path(workstream)).get("handed")
    handed = handed if isinstance(handed, dict) else {}
    carried: dict[str, bool] = {}
    on_ref: dict[str, bool] = {}
    ready, problems, next_in = [], [], None
    now = time.time()
    if named and pin is None and pin_note is None:
        problems.append(f"no `chore(deploy): pin platform images to <sha>` commit on {ref}")
    for name, (gate, line) in gates.items():
        holds = True
        if gate.after is not None and now < gate.after:
            next_in = gate.after - now if next_in is None else min(next_in, gate.after - now)
            holds = False
        for sha in gate.commits if pin else ():
            if sha not in carried:
                carried[sha] = is_ancestor(sha, pin)
                on_ref[sha] = carried[sha] or is_ancestor(sha, ref)
            if not on_ref[sha]:
                problems.append(f"{workstream}/{name}: `{sha}` is not a commit on {ref}")
        if gate.commits and (pin is None or not all(carried[sha] for sha in gate.commits)):
            holds = False
        if holds and handed.get(name) != line:
            ready.append(name)
    facts: dict = {"ready": ready, "next_in": next_in}
    if pin:
        facts["pin"] = pin
    if pin_note:
        facts["pin_note"] = pin_note
    if problems:
        facts["problems"] = problems
    return facts


def hand_over(workstream: str, item: str) -> None:
    """Remember the gate line of a parked ITEM a worker is dispatched for.

    `board` does not offer it again while its line is unchanged: a worker that
    parks it again must write the gate that is left, and one that forgot to
    would otherwise be dispatched for the same gate on every pick.
    """
    blocked = project_dir() / board_root(workstream) / "blocked"
    stem = item.removesuffix(".md")
    name = stem if (blocked / stem).is_dir() else f"{stem}.md"
    if not (blocked / name).exists():
        return  # an open item: nothing parked to remember
    try:
        readme = (project_dir() / board_root(workstream) / "README.md").read_text(encoding="utf-8", errors="replace")
    except OSError:
        return
    line = pm_gates.parked_lines(readme).get(name)
    if line is None:
        return
    path = handed_path(workstream)
    handed = read_json(path).get("handed")
    handed = {k: v for k, v in (handed if isinstance(handed, dict) else {}).items() if (blocked / k).exists()}
    handed[name] = digest(line)
    write_json(path, {"handed": handed})


def next_pick(workstream: str, milestones: list[str], notes: list[str]) -> str:
    return f"{workstream}/{milestones[0]}" if milestones else f"{workstream}/{notes[0]}"


def pid_alive(pid: object) -> bool:
    if not isinstance(pid, int) or pid <= 0:
        return False
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        return True
    except OSError:
        return False
    return True


def listener_alive(state: dict) -> bool:
    """True when the pid in a listener's state is a running `wait`.

    A bare pid check is not enough: after a reboot or a long uptime the number
    belongs to some other process, and the loop would wait on it forever.
    """
    pid = state.get("pid")
    if not pid_alive(pid):
        return False
    try:
        shown = subprocess.run(
            ["ps", "-o", "command=", "-p", str(pid)], capture_output=True, text=True, timeout=5, check=False
        )
    except Exception:
        return True  # no `ps` here: the pid check is all there is
    return shown.returncode == 0 and "loopx-guard" in shown.stdout and " wait" in shown.stdout


def forget_listener(path: pathlib.Path, session: str | None) -> None:
    """Drop the listener state at PATH, unless a `wait` that is not SESSION's still runs on it.

    Without its state that loop would be told to start the listener it has.
    A listener with no session recorded (an older guard's) counts as another's.
    """
    state = read_json(path)
    if listener_alive(state) and (session is None or state.get("session") != session):
        return
    try:
        path.unlink()
    except OSError:
        pass


def open_paths_locally(workstream: str, item: str) -> list[str]:
    """The paths at the board's root that keep ITEM open in this checkout, repository-relative.

    `<stem>.md`, a `<stem>` directory with a file in it, and anything named
    `<stem>-*`: a scratch file a worker left beside the board as
    `m53-notes.md` keeps its milestone open as surely as the milestone does.
    """
    root = project_dir() / board_root(workstream)
    stem = item.removesuffix(".md")
    found = [root / f"{stem}.md"] if (root / f"{stem}.md").is_file() else []
    found += [path for path in [root / stem, *sorted(root.glob(f"{stem}-*"))] if path.is_file() or contains_file(path)]
    return [path.relative_to(project_dir()).as_posix() for path in found]


def item_open_locally(workstream: str, item: str) -> bool:
    return bool(open_paths_locally(workstream, item))


def belongs_to(name: str, item: str) -> bool:
    """Whether the board entry NAME is ITEM's: `m53/`, `089.md`, or a scratch `m53-notes.md`."""
    stem = item.removesuffix(".md")
    return name == stem or name.removesuffix(".md") == stem or name.startswith(f"{stem}-")


def sibling_script(name: str) -> ModuleType:
    """The script NAME beside this one, loaded as a module: a hyphenated name cannot be imported."""
    path = pathlib.Path(__file__).resolve().with_name(name)
    spec = importlib.util.spec_from_file_location(name.removesuffix(".py").replace("-", "_"), path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


def broken_links(workstream: str, item: str) -> list[str]:
    """`<path>:<line>: <link> -> <fix>` for each relative link in ITEM's Markdown files under
    done/ or blocked/ that resolves from the folder the item came from and not from where it sits.

    Those folders are one level deeper than the open tree, so a move breaks
    every such link unless the mover rewrites it, and no gate reads them
    (scripts/docs-links-validate.sh skips done/ and blocked/, and a private
    board reaches no gate). A link that resolves from neither folder was
    broken before the move, so it is not listed. The files are read from the
    working tree: a private board's move lives only there, and a public one's
    matches origin/main once `pushed` and `clean` hold. The fix is the link
    rebased for its new folder, as scripts/pm-roll-closed.py rebases a rolled line.
    """
    base = project_dir()
    root = board_root(workstream)
    moved: list[tuple[str, str]] = []  # (path, the folder it sat in before the move)
    for place in ("done", "blocked"):
        folder = base / root / place
        for entry in sorted(folder.iterdir()) if folder.is_dir() else ():
            if belongs_to(entry.name, item):
                for path in [entry] if entry.is_file() else sorted(entry.rglob("*")):
                    inner = path.relative_to(folder).as_posix()
                    if path.suffix == ".md" and path.is_file():
                        moved.append((f"{root}/{place}/{inner}", posixpath.dirname(f"{root}/{inner}")))
    if not moved:
        return []
    links, rebase = sibling_script("pm-board-validate.py"), sibling_script("pm-roll-closed.py")

    def resolves(folder: str, link: str) -> bool:
        path = urllib.parse.unquote(link.split("#", 1)[0].split("?", 1)[0]).rstrip("/")
        target = posixpath.normpath(posixpath.join(folder, path))
        return target != ".." and not target.startswith("../") and (base / target).exists()

    found = []
    for path, before in moved:
        try:
            text = (base / path).read_text(encoding="utf-8-sig", errors="replace")
        except OSError:
            continue
        here = posixpath.dirname(path)
        for line, link in links.iter_relative_links(text):
            if not resolves(here, link) and resolves(before, link):
                found.append(f"{path}:{line}: {link} -> {rebase.rebase_target(link, before, here)}")
    return found


def place_of(workstream: str, item: str) -> str:
    """Where ITEM sits on origin/main as last fetched: `open`, `done`, `blocked` or `absent`.

    A private board's item is read from the working tree: its moves are never pushed.
    """
    if is_private(workstream):

        def children(directory: str) -> list[tuple[str, bool]]:
            return live_entries(project_dir() / directory)

    else:
        children = Tree(REMOTE_REF).children
    root = board_root(workstream)
    for place, directory in (("open", root), ("done", f"{root}/done"), ("blocked", f"{root}/blocked")):
        if any(belongs_to(name, item) for name, _ in children(directory)):
            return place
    return "absent"


def nothing_unpushed() -> bool:
    """True when every local commit is already on origin/main (as last fetched)."""
    return git("merge-base", "--is-ancestor", "HEAD", REMOTE_REF).returncode == 0


def dirty_paths() -> set[str] | None:
    """Every file with uncommitted changes, or None when git cannot say.

    Each untracked file is listed by itself: a file a worker adds to a
    directory that was already untracked must still show up as new.
    """
    # No optional locks: a status that refreshes the index would hold
    # `index.lock` against a teammate's `git add` in this shared checkout.
    status = git("--no-optional-locks", "status", "--porcelain", "-z", "--untracked-files=all")
    if status.returncode != 0:
        return None
    paths = set()
    fields = iter(status.stdout.split("\0"))
    for entry in fields:
        if len(entry) > 3:
            paths.add(entry[3:])
            if entry[0] in "RC":
                next(fields, None)  # a rename or copy is followed by its old path
    return paths


def leftovers(baseline: set[str]) -> list[str] | None:
    """Uncommitted paths that are not in BASELINE; None when git cannot say.

    Sessions share this checkout. What was in the tree before a worker started
    (a teammate's board filing, a foreign edit) is not that worker's leftover.
    """
    now = dirty_paths()
    return None if now is None else sorted(now - baseline)


def same_item(a: object, b: object) -> bool:
    """True when two labels name one item: `w2/089` and `w2/089.md` do."""
    return isinstance(a, str) and isinstance(b, str) and a.removesuffix(".md") == b.removesuffix(".md")


def dirty_at_dispatch(state: dict, label: object) -> set[str]:
    """What was already uncommitted when the session of STATE dispatched LABEL.

    It stays until the next dispatch, so it outlives the in-flight mark: the
    Stop hook drops that mark when it sees the worker finish, and `outcome`
    still measures against the same baseline afterwards. Empty for any other
    label: then everything uncommitted counts.
    """
    baseline = state.get("baseline")
    if not isinstance(baseline, dict) or not same_item(baseline.get("label"), label):
        return set()
    dirty = baseline.get("dirty")
    return set(dirty) if isinstance(dirty, list) else set()


def full_shas(shas: list[str]) -> list[str]:
    """SHAS in full, without those this checkout does not have."""
    found = (git("rev-parse", "--verify", "-q", f"{sha}^{{commit}}") for sha in shas)
    return [sha.stdout.strip() for sha in found if sha.returncode == 0 and sha.stdout.strip()]


def decision_lines(message: str) -> list[str]:
    """Each `Decision:` of a commit message on one line, also where the message was wrapped."""
    found: list[str] = []
    inside = False
    for line in message.splitlines():
        if start := DECISION.match(line):
            found.append(start[1].strip())
            inside = True
        elif inside and not DECISION_END.match(line) and not line.startswith(GATE_WAIVER):
            found[-1] = f"{found[-1]} {line.strip()}".strip()
        else:
            inside = False
    return [text for text in found if text not in ("", "-")]


def item_decisions(state: dict, label: str, shas: list[str]) -> list[str]:
    """The user-visible choices the commits of LABEL's worker record, oldest first.

    Its commits are the ones it listed (SHAS) and those made in this checkout
    since STATE dispatched LABEL, so a worker that ended with no result block
    still tells them. A teammate commits here too: a commit whose subject names
    only other items is not this worker's, unless it listed it.
    """
    listed = full_shas(shas)
    baseline = state.get("baseline") or {}
    start = baseline.get("head") if same_item(baseline.get("label"), label) else None
    made: list[str] = []
    if start:  # absent from a mark that an older guard wrote
        entries = git("reflog", "show", "--format=%H %gs", "HEAD").stdout.splitlines()
        here = {sha for sha, _, action in (entry.partition(" ") for entry in entries) if MADE_HERE.match(action)}
        since = git("rev-list", "--reverse", "HEAD", REMOTE_REF, f"^{start}").stdout.split()
        made = [sha for sha in since if sha in here]
    commits = list(dict.fromkeys([*made, *listed]))
    if not commits:
        return []
    found: list[str] = []
    log = git("log", "-z", "--no-walk=unsorted", "--format=%H%n%B", *commits).stdout
    for entry in filter(None, log.split("\0")):
        sha, _, message = entry.partition("\n")
        named = NAMED_ITEM.findall(message.split("\n", 1)[0])
        others = ITEM_LABEL.fullmatch(label) and named and label.removesuffix(".md") not in named
        if sha in listed or not others:
            found += decision_lines(message)
    return list(dict.fromkeys(found))


def ship_gates_running() -> bool:
    """True when a detached `ship-gates.sh --detach` run of this repository is alive.

    Reads the status file documented in scripts/ship-gates.sh: `state=running`
    and a `pid=` that is still a process.
    """
    path = os.environ.get("BEX_SHIP_GATES_STATUS_FILE")
    if not path:
        common = git("rev-parse", "--git-common-dir")
        if common.returncode != 0:
            return False
        common_dir = os.path.realpath(os.path.join(project_dir(), common.stdout.strip()))
        digest = hashlib.sha1(common_dir.encode()).hexdigest()[:8]
        cache = os.environ.get("BEX_SHIP_GATES_STATUS_DIR") or os.path.join(
            os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache"), "bex-ship-gates"
        )
        path = os.path.join(cache, f"{digest}.status")
    try:
        fields = dict(line.split("=", 1) for line in pathlib.Path(path).read_text().splitlines() if "=" in line)
        pid = int(fields.get("pid", ""))
        if fields.get("state") != "running" or pid <= 0:
            return False
        os.kill(pid, 0)
    except PermissionError:
        return True
    except (OSError, ValueError):
        return False
    return True


def inflight_verdict(inflight: dict, baseline: set[str]) -> str:
    """`running`, `finished`, or `lost` for a dispatched worker.

    BASELINE is what was already uncommitted at dispatch. Mutates INFLIGHT to
    remember when its item was first seen gone.
    """
    now = time.time()
    since = inflight.get("since")
    if not isinstance(since, (int, float)):
        return "lost"
    age = now - since
    found = ITEM_LABEL.fullmatch(str(inflight.get("label", "")))
    if not found or not inflight.get("was_open"):
        # A routine, a CI fix, or an item that was not open when dispatched
        # (a blocked one being revived): no board signal, only the timer.
        limit = INFLIGHT_MAX if found else INFLIGHT_UNTRACKED_MAX
        return "running" if age < limit else "lost"
    if age >= INFLIGHT_MAX:
        return "lost"
    if item_open_locally(*found.groups()):
        return "running"
    gone = inflight.get("gone_since")
    if not isinstance(gone, (int, float)):
        gone = inflight["gone_since"] = now
    if nothing_unpushed() and leftovers(baseline) == []:
        return "finished"
    return "running" if now - gone < INFLIGHT_SHIP_GRACE or ship_gates_running() else "lost"


def subagent_running(payload: dict) -> bool:
    """Whether the Stop hook's PAYLOAD lists a subagent of the session that still runs.

    A worker whose item has shipped still has its cleanup and its result block
    to do. An older Claude Code lists no background tasks.
    """
    tasks = payload.get("background_tasks")
    return isinstance(tasks, list) and any(isinstance(task, dict) and task.get("type") == "subagent" for task in tasks)


def settle_label(label: str) -> bool:
    """Clear the calling session's in-flight mark if it is for LABEL."""
    path = calling_session()
    if path is None or not path.is_file():
        return False
    state = read_json(path)
    if not same_item((state.get("inflight") or {}).get("label"), label):
        return False
    state.pop("inflight", None)
    write_json(path, state)
    return True


def parse_duration(text: str) -> float | None:
    match = DURATION.fullmatch(text.strip().lower())
    if not match:
        return None
    seconds = float(match.group(1)) * DURATION_UNITS[match.group(2)]
    return seconds if seconds > 0 else None


def parse_routines(text: str) -> tuple[list[dict], int, list[str]]:
    """Routines, the daily budget, and problems from a routine README.

    Rows look like `| cli-qa | /qa-find-bugs-cli w4 | 30m | always | |`:
    a name, any command, an interval, an optional `when` (`always`, the
    default, or `changed`), and optional comma-separated `paths` that gate a
    `changed` row. A line like `Budget: 4 runs/day` overrides the default
    budget. The command is opaque here: the routine worker runs it.
    """
    routines, problems, seen = [], [], set()
    budget = ROUTINE_BUDGET
    for line in text.splitlines():
        found = re.match(r"\s*\**budget:?\**:?\s*(\d+)", line, re.IGNORECASE)
        if found:
            budget = int(found.group(1))
            continue
        if not line.strip().startswith("|"):
            continue
        cells = [c.strip() for c in line.strip().strip("|").split("|")]
        name = cells[0].strip("`")
        if name.lower() == "name" or not name or set(name) <= set("-: "):
            continue  # the header or its separator
        if len(cells) < 3:
            problems.append(f"{name!r}: a row needs name, command, and every")
            continue
        command = cells[1].strip("`").strip()
        every = cells[2].strip("`")
        when = (cells[3].strip("`") if len(cells) > 3 and cells[3] else "always").lower()
        paths = [p.strip().strip("`").rstrip("/") for p in (cells[4] if len(cells) > 4 else "").split(",")]
        paths = [p for p in paths if p]
        interval = parse_duration(every)
        if not ROUTINE_NAME.fullmatch(name):
            problems.append(f"{name!r} is not a routine name like cli-qa (lowercase, digits, dashes)")
        elif not command:
            problems.append(f"{name}: no command")
        elif interval is None:
            problems.append(f"{name}: {every!r} is not an interval like 24h or 3d")
        elif when not in WHEN:
            problems.append(f"{name}: when must be changed or always, not {when!r}")
        elif any(p.startswith(("/", "-")) or ".." in p.split("/") for p in paths):
            problems.append(f"{name}: paths must be repository-relative, not {', '.join(paths)!r}")
        elif name in seen:
            problems.append(f"{name}: listed twice")
        else:
            seen.add(name)
            routines.append({"name": name, "command": command, "every": interval, "when": when, "paths": paths})
    return routines, budget, problems


def routine_state_path(workstream: str) -> pathlib.Path:
    return state_dir() / f"routine-{state_key(workstream)}.state"


def routine_list(workstream: str, ref: str = REMOTE_REF) -> str | None:
    """The workstream's routine list at REF; a private board's from the working tree."""
    if is_private(workstream):
        try:
            return (project_dir() / board_root(workstream) / "routine" / "README.md").read_text(encoding="utf-8")
        except OSError:
            return None
    shown = git("show", f"{ref}:.pm/{workstream}/routine/README.md")
    return shown.stdout if shown.returncode == 0 else None


def due_routine(workstream: str, limits: Limits = EVERYTHING, ref: str = REMOTE_REF) -> dict:
    """The first due routine at REF, or why none is: {"due": {...} | None, ...}."""
    if not limits.routines:
        return {"due": None, "reason": "this run takes no routines", "problems": [], "next_in": None}
    listed = routine_list(workstream, ref)
    if listed is None:
        return {"due": None, "reason": "no routine list", "problems": [], "next_in": None}
    routines, budget, problems = parse_routines(listed)
    if not routines:
        return {"due": None, "reason": "routine list is empty", "problems": problems, "next_in": None}

    state = read_json(routine_state_path(workstream))
    now = time.time()
    runs = [t for t in state.get("runs", []) if isinstance(t, (int, float)) and now - t < 86400]
    if len(runs) >= budget:
        return {
            "due": None,
            "reason": f"daily budget of {budget} routine runs is spent",
            "problems": problems,
            # The budget frees up as the oldest run in the window ages out;
            # a zero budget has no run to age out, so it never frees up.
            "next_in": max(min(runs) + 86400 - now, 0.0) if runs else None,
        }

    entries = state.get("routines", {}) if isinstance(state.get("routines"), dict) else {}
    waiting = []
    next_in = None  # seconds until the soonest routine's interval passes
    for routine in routines:
        name, paths = routine["name"], routine["paths"]
        missing = [p for p in paths if git("cat-file", "-e", f"{ref}:{p}").returncode != 0]
        if missing:
            problems.append(f"{name}: no {', '.join(missing)} on {ref}")
            continue
        entry = entries.get(name, {})
        interval = entry.get("interval") if isinstance(entry.get("interval"), (int, float)) else routine["every"]
        if routine["when"] == "always":
            interval = routine["every"]  # fixed cadence: no backoff
        if int(entry.get("failures", 0)) >= ROUTINE_FAILURES_BEFORE_PAUSE:
            interval = max(interval, ROUTINE_PAUSED_INTERVAL)  # it keeps failing: one try a day
        last_run, last_sha = entry.get("last_run"), entry.get("last_sha")
        if isinstance(last_run, (int, float)) and now - last_run < interval:
            remaining = interval - (now - last_run)
            next_in = remaining if next_in is None else min(next_in, remaining)
            waiting.append(f"{name}: next in {remaining / 3600:.1f} h")
            continue
        if routine["when"] == "changed" and isinstance(last_sha, str) and last_sha:
            changed = git("log", "-1", "--format=%H", f"{last_sha}..{ref}", "--", *paths)
            # An unknown SHA (history rewritten, shallow clone) counts as changed.
            if changed.returncode == 0 and not changed.stdout.strip():
                waiting.append(f"{name}: no change since {last_sha[:9]}")
                continue
        return {
            "due": {
                "name": name,
                "command": routine["command"],
                "when": routine["when"],
                "paths": paths,
                "interval_hours": round(interval / 3600, 2),
            },
            "problems": problems,
        }
    # A `changed` row waiting only for a commit has no time to wake for: the
    # board poll notices the commit.
    return {"due": None, "reason": "; ".join(waiting) or "nothing due", "problems": problems, "next_in": next_in}


def record_pushes(workstream: str, shas: list[str]) -> None:
    """Remember commits this loop pushed, so their CI results get read."""
    full = full_shas(shas)
    if not full:
        return
    path = ci_state_path(workstream)
    state = read_json(path)
    now = time.time()
    pushes = [p for p in state.get("pushes", []) if isinstance(p, dict) and now - p.get("at", 0) < CI_WINDOW]
    known = {p.get("sha") for p in pushes}
    pushes += [{"sha": sha, "at": now} for sha in full if sha not in known]
    state["pushes"] = pushes
    write_json(path, state)


def ci_slug(workflow: str) -> str:
    return re.sub(r"[^a-z0-9]+", "-", workflow.lower()).strip("-")[:60] or "workflow"


# The environment `gh` runs with: this process's, until a token variable in it
# is refused. An invalid GH_TOKEN hides gh's own keyring login, and a loop whose
# shell exported a stale one read no CI at all (ship-gates.sh warns the same).
_GH_ENV: dict[str, str] | None = None
GH_TOKEN_VARS = ("GH_TOKEN", "GITHUB_TOKEN")


def gh_json(*args: str, why: list[str] | None = None):
    """What `gh ARGS` prints, parsed; None when `gh` is missing or fails, its reason then added to WHY."""
    global _GH_ENV
    why = [] if why is None else why
    if not shutil.which("gh"):
        why.append("gh is not installed")
        return None

    def run(env: dict[str, str] | None) -> subprocess.CompletedProcess:
        return subprocess.run(
            ["gh", *args], cwd=project_dir(), env=env, capture_output=True, text=True, timeout=45, check=False
        )

    try:
        done = run(_GH_ENV)
        refused = done.returncode != 0 and "HTTP 401" in done.stderr
        if refused and _GH_ENV is None and any(map(os.environ.get, GH_TOKEN_VARS)):
            env = {k: v for k, v in os.environ.items() if k not in GH_TOKEN_VARS}
            retry = run(env)
            if retry.returncode == 0:
                _GH_ENV, done = env, retry
        if done.returncode == 0:
            return json.loads(done.stdout)
        why.extend(done.stderr.strip().splitlines()[:1] or [f"gh exited {done.returncode}"])
    except Exception as err:
        why.append(str(err))
    return None


def gh_runs(limit: int = CI_RUNS, why: list[str] | None = None) -> list | None:
    """Recent push-triggered workflow runs on main, oldest first; None when `gh` cannot say.

    The branch and the event are filtered here, not by `gh`: `--branch` turns
    GitHub's listing into a search that can answer with a page of only old
    runs (scripts/ship-gates.sh records the incident).
    """
    fields = "databaseId,attempt,workflowName,headSha,headBranch,event,status,conclusion,createdAt,url"
    runs = gh_json("run", "list", "--limit", str(limit), "--json", fields, why=why)
    if not isinstance(runs, list):
        return None
    pushed = (r for r in runs if isinstance(r, dict) and r.get("headBranch") == "main" and r.get("event") == "push")
    return sorted(pushed, key=lambda r: str(r.get("createdAt", "")))


def reaches(runs: list[dict], since: str) -> bool:
    """Whether RUNS, oldest first, go back to SINCE (`createdAt`'s format)."""
    return bool(runs) and str(runs[0].get("createdAt", "")) <= since


def oldest_push(pushes: list[dict]) -> str:
    """When the oldest of PUSHES was committed, in `createdAt`'s format: no run of theirs is older.

    `at` is when the loop recorded the push, which can be hours after a long
    worker made it, so it only stands in for a commit git cannot read.
    """
    times = []
    for push in pushes:
        shown = git("show", "-s", "--format=%ct", str(push.get("sha")))
        times.append(int(shown.stdout) if shown.returncode == 0 and shown.stdout.strip().isdigit() else push["at"])
    return time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(min(times)))


def has_verdict(run: dict) -> bool:
    return run.get("status") == "completed" and run.get("conclusion") not in CI_NO_VERDICT


def is_red(run: dict) -> bool:
    return has_verdict(run) and run.get("conclusion") != "success"


def workflow_history(url: str, after: str | None) -> tuple[list[dict], str | None] | None:
    """A page of the runs on main of the workflow that the run at URL belongs to, and the next page's cursor.

    Newest first, in `gh run list`'s words, each run with its `jobs`; AFTER is
    the page's cursor. None when `gh` cannot say.
    """
    page = ["-f", f"after={after}"] if after else []
    answer = gh_json("api", "graphql", "-f", f"query={CI_HISTORY}", "-f", f"url={url}", *page)
    try:
        listed = answer["data"]["resource"]["workflow"]["runs"]
        runs = [
            {
                "databaseId": node["databaseId"],
                "headSha": suite["commit"]["oid"],
                "event": node["event"],
                "status": suite["status"].lower(),
                "conclusion": (suite["conclusion"] or "").lower(),
                "createdAt": node["createdAt"],
                "url": node["url"],
                "jobs": [
                    {"name": job["name"], "conclusion": job["conclusion"] and job["conclusion"].lower()}
                    for job in suite["checkRuns"]["nodes"]
                ],
            }
            for node in listed["nodes"]
            if ((suite := node["checkSuite"])["branch"] or {}).get("name") == "main"
        ]
        return runs, listed["pageInfo"]["endCursor"] if listed["pageInfo"]["hasNextPage"] else None
    except (AttributeError, KeyError, TypeError):
        return None


def red_since(red: dict) -> dict | None:
    """Where the failure in RED, a workflow's newest red run, began; None when `gh` cannot say.

    The failure is followed by RED's failed jobs. Going back from RED, it began
    in the oldest run in which one of them failed before the last in which one
    passed. A run whose failed jobs are all others neither began it nor ends it:
    the jobs may have been skipped there. The pushes that may have caused it
    are those of the runs after that pass, up to the one it began in, without
    any still going, which will answer for itself. A push run that passed with
    its tests run ends the search whatever its jobs, and a RED that names no
    failed job (its workflow file does not parse) is followed as a whole.
    `range` is None when the last CI_HISTORY_PAGES pages show no such pass.
    """
    jobs: set[str] | None = None
    after: list[dict] = []
    began, passed, cursor = 0, None, None
    for _ in range(CI_HISTORY_PAGES):
        page = workflow_history(str(red.get("url", "")), cursor)
        if page is None:
            return None
        runs, cursor = page
        for run in runs:
            failed = {j["name"] for j in run["jobs"] if j["conclusion"] not in ("success", *suite_due.NO_VERDICT)}
            if jobs is None:
                if run["databaseId"] != red.get("databaseId"):
                    continue  # newer than RED
                if not is_red(run):
                    return None  # it is running again
                jobs = failed
            if run["status"] != "completed":
                continue
            pushed = run["event"] == "push"
            if pushed and run["conclusion"] == "success" and suite_due.tested(run["jobs"]):
                passed = run
                break
            broken = bool(jobs & failed) if jobs else is_red(run)
            if not broken and any(j["name"] in jobs and j["conclusion"] == "success" for j in run["jobs"]):
                passed = run
                break
            if pushed:
                after.append(run)
                began = len(after) if broken else began
        if passed or not cursor:
            break
    if jobs is None:
        return None
    suspects = after[began - 1 :][::-1]
    first = suspects[-1]
    since = first["headSha"]
    return {
        "since": since,
        "at": first["createdAt"],
        "first": {"databaseId": first["databaseId"], "url": first["url"]},
        "range": f"{passed['headSha'][:9]}..{since[:9]}" if passed else None,
        "pushes": [r["headSha"][:9] for r in suspects],
        "jobs": sorted(jobs),
    }


def streak_of(runs: list[dict], kept: object) -> dict | None:
    """`red_since` the last of a workflow's RUNS, which is red; KEPT, its last answer, while that still holds.

    It holds until there is a newer red run, or a run it covers ends or is run again.
    """
    newest = runs[-1].get("databaseId")
    covers = {str(r.get("databaseId")): f"{r.get('attempt', 1)} {r.get('conclusion') or 'open'}" for r in runs}
    if isinstance(kept, dict) and kept.get("newest") == newest:
        if all(kept["covers"].get(run, verdict) == verdict for run, verdict in covers.items()):
            return kept
    found = red_since(runs[-1])
    return found and found | {"newest": newest, "covers": covers}


def own_ci(workstream: str, mark: bool = False) -> dict:
    """Workflows on main that one of this loop's pushes turned red, or may have.

    A workflow is *ours* when this loop pushed one of the commits `red_since`
    names. Every loop with a push in that range is told, and each report names
    the whole range. It stays ours until a run passes or its newest red run
    fails for another reason, and is reported again only when another of our
    commits (a fix attempt) fails too. Red that none of our pushes can have
    caused is never reported here.
    `streaks` in the state file keeps where each red workflow's failure began, so
    a poll does not read it again (`streak_of`). `told` keeps the runs already
    reported while the workflow stays red, so a failure that comes back is not
    told twice. An older guard passes over both.
    When the workflow's history does not reach the start of an owned failure,
    the entry is kept as it is.
    With MARK the reported runs are remembered, so the next call is quiet, and
    a listing that stops short of our recent pushes is read again further back:
    a worker can outlast it. The listener does without, as it polls every few
    minutes and `gh`'s hourly limit is shared by every loop.
    `watch` asks the listener for its CI poll: a push of ours may still be
    tested, or `gh` could not say what CI holds, for the reason in `reason`.
    """
    path = ci_state_path(workstream)
    state = read_json(path)
    now = time.time()
    pushes = [p for p in state.get("pushes", []) if isinstance(p, dict) and now - p.get("at", 0) < CI_WINDOW]
    owned, told, streaks = (state.get(k) if isinstance(state.get(k), dict) else {} for k in ("owned", "told", "streaks"))
    owned = {
        workflow: entry
        for workflow, entry in owned.items()
        if isinstance(entry, dict) and isinstance(entry.get("reported"), list) and now - entry.get("at", now) < CI_OWNED_MAX
    }
    quiet = {"own_failures": [], "still_red": sorted(owned), "pending": 0, "watch": False}
    if not pushes and not owned:
        return {"checked": False, "reason": "no pushes to watch", **quiet}
    why: list[str] = []
    runs = gh_runs(why=why)
    if runs is None:
        reason = f"CI was not checked: {(why or ['gh listed no runs'])[0]}"
        return {"checked": False, "reason": reason, **quiet, "watch": True}
    short = False
    recent = [p for p in pushes if now - p.get("at", 0) < CI_DEEP_WINDOW]
    if mark and recent and not reaches(runs, since_push := oldest_push(recent)):
        deeper = gh_runs(limit=CI_RUNS_DEEP)
        runs = deeper or runs
        short = deeper is None or not reaches(runs, since_push)

    ours = {p.get("sha") for p in pushes}
    by_workflow: dict[str, list[dict]] = {}
    for run in runs:
        by_workflow.setdefault(str(run.get("workflowName", "")), []).append(run)
    failures, unread = [], []
    pending = 0
    for workflow, sequence in by_workflow.items():
        pending += sum(1 for r in sequence if r.get("status") != "completed" and r.get("headSha") in ours)
        settled = [r for r in sequence if has_verdict(r)]
        if not settled:
            continue
        newest = settled[-1]
        if not is_red(newest):  # green again
            for kept in (owned, told, streaks):
                kept.pop(workflow, None)
            continue
        entry = owned.get(workflow)
        until = sequence[: sequence.index(newest) + 1]
        if not entry and not any(r.get("headSha") in ours and r.get("status") == "completed" for r in until):
            if not pushes or reaches(runs, oldest_push(pushes)):
                continue  # it went red before any push of ours had a result
        streak = streak_of(until, streaks.get(workflow))
        if streak is None:
            unread.append(workflow)  # ask again next time
            continue
        streaks[workflow] = streak
        known = {*told.get(workflow, []), *(entry["reported"] if entry else [])}
        if known:
            told[workflow] = sorted(known)
        red = [r for r in settled if is_red(r) and str(r.get("createdAt", "")) >= streak["at"]]
        verified = bool(entry and entry.get("verified"))
        if not verified or (streak["range"] and entry.get("since") != streak["since"]):
            # New to us, or the workflow went green in between or now fails for another reason.
            mine = {str(sha)[:9] for sha in ours}
            if entry and not verified:
                mine.add(str(entry.get("since"))[:9])  # what an older guard took for the start
            held = [sha for sha in streak["pushes"] if sha in mine]
            if not held:
                owned.pop(workflow, None)
                continue  # our pushes were tested and passed, or it was red before them
            entry = owned[workflow] = {
                "since": streak["since"],
                "reported": sorted(known & {streak["first"]["databaseId"], *(r.get("databaseId") for r in red)}),
                "at": now,
                "verified": True,
                "range": streak["range"],
                "pushes": streak["pushes"],
                "ours": held,
            }
        fresh = [r for r in red if r.get("headSha") in ours and r.get("databaseId") not in known]
        if not fresh and not entry["reported"]:
            fresh = [streak["first"]]  # the red run is another loop's, and ours is before it in the range
        if fresh:
            since = str(entry.get("since", ""))[:9]
            failures.append(
                {
                    "workflow": workflow,
                    "label": f"ci:{ci_slug(workflow)}",
                    "jobs": streak["jobs"],
                    "since": since,
                    # An entry an older guard recorded names no range.
                    "range": entry.get("range"),
                    "pushes": entry.get("pushes", [since]),
                    "ours": entry.get("ours", [since]),
                    "run": fresh[-1].get("databaseId"),
                    "url": fresh[-1].get("url", ""),
                    "attempt": len(entry["reported"]) + 1,
                }
            )
            if mark:
                entry["reported"] += [r.get("databaseId") for r in fresh]
                told[workflow] = sorted({*known, *entry["reported"]})
    state |= {"pushes": pushes, "owned": owned, "told": told, "streaks": streaks}
    write_json(path, state)
    recent_push = any(now - p.get("at", 0) < 1200 for p in pushes)
    reasons = [f"gh could not read where {', '.join(unread)} went red; the next call asks again"] if unread else []
    if short:
        reasons.append("the run listing does not reach our oldest push: a failure on it may be missing here")
    return {
        "checked": True,
        "own_failures": failures,
        "still_red": sorted(owned),
        "pending": pending,
        "watch": bool(pending or recent_push or unread),
        **({"reason": "; ".join(reasons)} if reasons else {}),
    }


def committed_blocked(workstream: str) -> dict[str, str]:
    """Each entry of the workstream's `blocked/` at HEAD, by object id."""
    listed = git("ls-tree", "HEAD", "--", f".pm/{workstream}/blocked/")
    current: dict[str, str] = {}
    if listed.returncode == 0:
        for line in listed.stdout.splitlines():
            meta, _, path = line.partition("\t")
            parts = meta.split()
            if len(parts) >= 3 and path:
                current[path.rsplit("/", 1)[-1]] = parts[2]
    return current


def local_blocked(workstream: str) -> dict[str, str]:
    """Each entry of a private board's `blocked/`, by a digest of its files: it has no object id."""
    blocked = project_dir() / board_root(workstream) / "blocked"
    current: dict[str, str] = {}
    for entry in sorted(blocked.iterdir()) if blocked.is_dir() else ():
        files = [entry] if entry.is_file() else sorted(p for p in entry.rglob("*") if p.is_file())
        content = hashlib.sha256()
        for file in files:
            try:
                content.update(file.relative_to(blocked).as_posix().encode() + b"\0" + file.read_bytes() + b"\0")
            except OSError:
                pass
        current[entry.name] = content.hexdigest()[:40]
    return current


def blocked_review(workstream: str, limits: Limits, ready: list[str]) -> tuple[list[str], int, int]:
    """Blocked items whose content changed since `board` last listed them, the count of the rest,
    and the count of those LIMITS leave out. Every REVIEW_AGAIN, all of them count as changed.

    An item in READY is listed there instead, and counted in neither of the
    first two. One left out stays unlisted, for a run that takes it.
    """
    parked = local_blocked(workstream) if is_private(workstream) else committed_blocked(workstream)
    current = {name: sha for name, sha in parked.items() if limits.take(name)}
    path = board_state_path(workstream)
    state = read_json(path)
    seen, listed_at = state.get("blocked"), state.get("listed_at")
    if not isinstance(seen, dict) or not isinstance(listed_at, (int, float)) or time.time() - listed_at >= REVIEW_AGAIN:
        seen, listed_at = {}, time.time()
    review = sorted((name for name, sha in current.items() if seen.get(name) != sha and name not in ready), key=natural)
    blocked = {name: sha for name, sha in seen.items() if name in parked} | current
    write_json(path, {"blocked": blocked, "listed_at": listed_at})
    unchanged = sum(1 for name in current if name not in ready) - len(review)
    return review, unchanged, len(parked) - len(current)


def allow(path: pathlib.Path | None = None) -> None:
    """Let the stop through, removing PATH (the session's mark) when given."""
    if path is not None:
        try:
            path.unlink()
        except OSError:
            pass
    print("{}")
    sys.exit(0)


def read_payload() -> dict:
    try:
        payload = json.load(sys.stdin)
    except Exception:
        return {}
    return payload if isinstance(payload, dict) else {}


def board_exists(workstream: str) -> bool:
    """Whether the workstream has a directory in this checkout or, for a public board, on origin/main."""
    root = board_root(workstream)
    if (project_dir() / root).is_dir():
        return True
    return not is_private(workstream) and bool(git("ls-tree", "-d", REMOTE_REF, "--", root).stdout)


def check_workstream(workstream: str) -> None:
    """Exit 2 unless WORKSTREAM names a board: one that is not there reads like a drained one.

    For the modes a loop calls with a name, before they write any state. The
    Stop hook never calls it, because exit 2 there would block the stop.
    """
    if not WORKSTREAM.fullmatch(workstream):
        print(f"loopx guard: {workstream!r} is not a workstream id like w2 or .internal/w2", file=sys.stderr)
        sys.exit(2)
    if is_private(workstream) and git("check-ignore", "-q", workstream).returncode != 0:
        print(
            f"loopx guard: {workstream} is not ignored by git, so it is not private: "
            "a private board's moves would be committed to a public repository",
            file=sys.stderr,
        )
        sys.exit(2)
    if not board_exists(workstream):
        where = "" if is_private(workstream) else f" or on {REMOTE_REF} as last fetched"
        print(
            f"loopx guard: there is no board {board_root(workstream)} in {project_dir()}{where}; "
            "check the workstream's name, and run this from the repository root",
            file=sys.stderr,
        )
        sys.exit(2)


def cmd_start(workstream: str, listen: bool, limits: Limits) -> None:
    check_workstream(workstream)
    path, has_stop_hook = calling_session_info()
    if path is None and limits != EVERYTHING:
        print(
            "loopx guard: --from and --no-routines are kept with the session, and there is no "
            "session id here to keep them under. Pass --session <id> to this and every later "
            "guard command, or set LOOPX_SESSION_ID.",
            file=sys.stderr,
        )
        sys.exit(2)
    if not listen:
        limits = limits._replace(routines=False)
    sweep()
    # A new run starts a fresh idle window and reviews every blocked item once.
    forget_listener(wait_path(workstream, limits), path.stem if path else None)
    try:
        board_state_path(workstream).unlink()
    except OSError:
        pass
    if path is None:
        print(
            "loopx guard not armed: no Claude Code session id here (set LOOPX_SESSION_ID "
            "or pass --session <id> to track dispatch baselines without a Stop hook). "
            "Follow the skill's exit rules."
        )
        return
    now = time.time()
    others, clears = [], []
    for other in sorted(state_dir().glob("*.json")):
        if other == path or read_json(other).get("workstream") != workstream:
            continue
        try:
            idle = max(now - other.stat().st_mtime, 0.0)
        except OSError:
            continue  # its session removed it meanwhile
        ago = f"{idle / 60:.0f} min" if idle < 3600 else f"{idle / 3600:.1f} h"
        others.append(f"{other.stem}, last active {ago} ago")
        clears.append(f"`python3 scripts/loopx-guard.py --session {other.stem} end`")
    if others:
        print(
            f"loopx guard warning: another session ({'; '.join(others)}) has a "
            f"loop armed on {workstream}; two loops on one queue will race for the "
            "same items. A listening loop refreshes its mark on every poll, and a "
            f"mark idle for {STALE_SECONDS / 3600:.0f} h is dropped as stale. A session "
            "without a SessionEnd hook (Codex, Antigravity) leaves its mark behind when "
            f"it ends; once you know one has ended, clear its mark with {' or '.join(clears)}."
        )
    worker = running_worker(read_json(path), workstream)
    write_json(
        path,
        {
            "workstream": workstream,
            "started": time.strftime("%Y-%m-%dT%H:%M:%S%z"),
            "listen": listen,
            "from": limits.first,
            "routines": limits.routines,
            "blocks": 0,
            "remaining": None,
            **worker,
        },
    )
    if worker:
        print(
            f"loopx guard: the worker for {worker['inflight']['label']} is still in flight from before this "
            "start. End the turn and wait for it; run `settle` first if you know it has ended."
        )
    mode = "listens when drained" if listen else "ends when drained (--no-listen)"
    if str(limits):
        mode += f"; it takes {limits}"
    if has_stop_hook:
        print(f"loopx guard armed for {workstream} in this session only; it {mode}")
    else:
        print(
            f"loopx guard armed for {workstream} (session {path.stem}; {mode}; "
            "no Stop hook outside Claude Code — follow the skill's exit rules)"
        )


def running_worker(state: dict, workstream: str) -> dict:
    """The in-flight mark and baseline in STATE while the worker they are for still runs.

    A loop can be started again in the session that already runs it (a resumed
    or compacted conversation, a repeated `/loopx`). Dropping the mark then
    would have the Stop hook ask for a second worker beside the first.
    """
    inflight = state.get("inflight")
    if state.get("workstream") != workstream or not isinstance(inflight, dict) or not inflight.get("label"):
        return {}
    if inflight_verdict(inflight, dirty_at_dispatch(state, inflight["label"])) != "running":
        return {}
    return {key: state[key] for key in ("inflight", "baseline") if key in state}


def cmd_end() -> None:
    sweep()
    path = calling_session()
    if path is not None and path.is_file():
        state = read_json(path)
        workstream = state.get("workstream")
        path.unlink()
        if isinstance(workstream, str) and WORKSTREAM.fullmatch(workstream):
            forget_listener(wait_path(workstream, mark_limits(state)), path.stem)
        print("loopx guard cleared for this session")
    else:
        print("loopx guard was not armed in this session")


def cmd_forget() -> None:
    path = mark_path(read_payload().get("session_id"))
    allow(path)


def cmd_dispatch(label: str) -> None:
    path = calling_session()
    if path is None or not path.is_file():
        print("loopx guard: no loop armed in this session; nothing marked in flight")
        return
    state = read_json(path)
    found = ITEM_LABEL.fullmatch(label)
    # Marking the same worker again mid-run keeps its baseline: by now the tree
    # holds that worker's own changes, and they must still count as leftovers.
    again = same_item((state.get("inflight") or {}).get("label"), label)
    state["inflight"] = {
        "label": label,
        "since": time.time(),
        # Only an item that is open now can later be seen leaving the open tree.
        "was_open": bool(found) and item_open_locally(*found.groups()),
    }
    if not again:
        state["baseline"] = {
            "label": label,
            "dirty": sorted(dirty_paths() or []),
            "place": place_of(*found.groups()) if found else None,
            "head": git("rev-parse", "HEAD").stdout.strip(),
        }
    if found:
        hand_over(*found.groups())
    # A killed listener leaves its idle window behind, and the next one would
    # count this work as idle time. One that still runs stays on record.
    window = wait_path(str(state.get("workstream")), mark_limits(state))
    waited = read_json(window)
    if "since" in waited:
        write_json(window, {k: v for k, v in waited.items() if k not in ("since", "gave_up")})
    state["blocks"] = 0
    # A pick `board` did not make may have a reason, so this only says so.
    nxt = state.pop("next", None)
    write_json(path, state)
    if not again and nxt is None:
        print(f"loopx guard: warning: no `board` since the last dispatch, so {label} may not be next: run it before you launch the worker")
    elif not again and not same_item(nxt, label):
        print(f"loopx guard: warning: `board` named {nxt or 'nothing'} next, not {label}: launch it only for a reason you can name in one line")
    print(f"loopx guard: {label} in flight; launch its worker, then end the turn")


def cmd_settle() -> None:
    path = calling_session()
    if path is None or not path.is_file():
        print("loopx guard: no loop armed in this session")
        return
    state = read_json(path)
    label = (state.pop("inflight", None) or {}).get("label")
    write_json(path, state)
    print(f"loopx guard: settled {label}" if label else "loopx guard: nothing was in flight")


def shipped_to(state: dict, label: str) -> str | None:
    """`done` or `blocked` once the item LABEL was moved there and pushed, else None.

    Only a move since the dispatch in STATE counts: a parked item is dispatched
    from `blocked`, and one unblocked in this checkout may still be there on
    origin/main.
    """
    found = ITEM_LABEL.fullmatch(label)
    baseline = state.get("baseline") or {}
    if not found or "place" not in baseline or item_open_locally(*found.groups()) or not nothing_unpushed():
        return None
    place = place_of(*found.groups())
    return place if place in ("done", "blocked") and place != baseline["place"] else None


def cmd_watch(label: str, transcript: str, options: dict[str, float]) -> None:
    path = calling_session()

    def inflight_now() -> tuple[dict, dict | None]:
        state = read_json(path) if path is not None and path.is_file() else {}
        inflight = state.get("inflight")
        return state, inflight if isinstance(inflight, dict) and same_item(inflight.get("label"), label) else None

    if inflight_now()[1] is None:
        print(f"loopx watch: {label} is not in flight in this session; run `dispatch {label}` first")
        sys.exit(EXIT_SETTLED)
    check = (
        f" Run `python3 scripts/loopx-guard.py outcome` for it: if it does not hold, send that worker one "
        "follow-up naming what is left (SendMessage), or launch a fresh worker when it cannot be resumed."
    )
    while True:
        state, inflight = inflight_now()
        if inflight is None:
            print(f"loopx watch: {label} is no longer in flight (verified or settled); nothing to do.")
            sys.exit(EXIT_SETTLED)
        if inflight_verdict(dict(inflight), dirty_at_dispatch(state, label)) == "lost":
            age = time.time() - float(inflight.get("since") or 0)
            print(f"loopx watch: {label} has been in flight for {age / 3600:.1f} h, past its limit." + check)
            sys.exit(EXIT_LOST)
        try:
            changed = os.stat(transcript).st_mtime
        except OSError:
            changed = float(inflight.get("since") or 0)
        quiet = time.time() - changed
        idle = options["idle"] * 60  # 0: not given
        if quiet >= (idle or WATCH_IDLE_SHIPPED) and not ship_gates_running():
            if place := shipped_to(state, label):
                print(
                    f"loopx watch: {label} has shipped (it is in {place}/ and everything is pushed), but its "
                    f"worker has written nothing for {quiet / 60:.0f} min: only its result block is missing. Run "
                    "`python3 scripts/loopx-guard.py outcome` for it, then stop that worker and ask it for the "
                    "result block alone (SendMessage), with its cleanup left undone."
                )
                sys.exit(EXIT_IDLE)
            if quiet >= (idle or WATCH_IDLE):
                print(
                    f"loopx watch: the worker for {label} has written nothing for {quiet / 60:.0f} min and no "
                    "ship gate is running: it ended or stalled without a result." + check
                )
                sys.exit(EXIT_IDLE)
        time.sleep(options["poll"])


def cmd_routine_due(workstream: str) -> None:
    check_workstream(workstream)
    print(json.dumps(due_routine(workstream)))


def cmd_routine_done(workstream: str, name: str, result: str) -> None:
    check_workstream(workstream)
    if not ROUTINE_NAME.fullmatch(name) or result not in ("found", "empty", "failed"):
        print("loopx guard: usage: routine-done <wN> <name> found|empty|failed", file=sys.stderr)
        sys.exit(2)
    listed = routine_list(workstream)
    routines, _, _ = parse_routines(listed) if listed is not None else ([], 0, [])
    row = next((r for r in routines if r["name"] == name), None)
    if row is None:
        print(f"loopx guard: {name} is not in {board_root(workstream)}/routine/README.md", file=sys.stderr)
        sys.exit(2)

    base = row["every"]
    path = routine_state_path(workstream)
    state = read_json(path)
    now = time.time()
    entries = state.get("routines") if isinstance(state.get("routines"), dict) else {}
    entry = entries.get(name, {})
    previous = entry.get("interval") if isinstance(entry.get("interval"), (int, float)) else base
    failures = int(entry.get("failures", 0)) + 1 if result == "failed" else 0
    if result == "failed":
        # The run never really happened: keep the cadence, and the last SHA a
        # `changed` row is gated on. Three in a row drops it to one try a day.
        interval = base if row["when"] == "always" else max(previous, base)
        if failures >= ROUTINE_FAILURES_BEFORE_PAUSE:
            interval = max(interval, ROUTINE_PAUSED_INTERVAL)
        sha = entry.get("last_sha", "")
        empty_runs = int(entry.get("empty_runs", 0))
    else:
        if row["when"] == "always" or result == "found":
            interval = base
        else:
            interval = min(max(previous, base) * 2, ROUTINE_MAX_INTERVAL)
        sha = git("rev-parse", REMOTE_REF).stdout.strip()
        empty_runs = 0 if result == "found" else int(entry.get("empty_runs", 0)) + 1
    entries[name] = {
        "last_run": now,
        "last_sha": sha,
        "interval": interval,
        "empty_runs": empty_runs,
        "failures": failures,
    }
    runs = [t for t in state.get("runs", []) if isinstance(t, (int, float)) and now - t < 86400]
    write_json(path, {"routines": entries, "runs": [*runs, now]})
    settle_label(f"routine:{name}")
    if result == "failed" and failures >= ROUTINE_FAILURES_BEFORE_PAUSE:
        print(
            f"loopx guard: {name} failed {failures} runs in a row; it now retries once every "
            f"{interval / 3600:.0f} h until a run succeeds. "
            + ("File one inbox note for it with /pm add." if failures == ROUTINE_FAILURES_BEFORE_PAUSE else "")
        )
        return
    if row["when"] == "always" or result == "failed":
        gate = ""
    else:
        gate = f" and only after {', '.join(row['paths']) or 'the repository'} changes"
    print(f"loopx guard: {name} recorded as {result}; next eligible in {interval / 3600:.1f} h{gate}")


def cmd_wait(workstream: str, options: dict[str, float]) -> None:
    check_workstream(workstream)
    floor, cap = options["min"], max(options["max"], options["min"])
    give_up, chunk = options["give-up"], options["chunk"]
    fetch_give_up = options["fetch-give-up"]

    mark = calling_session()
    session = mark.stem if mark else None
    limits = calling_limits(workstream)
    state_file = wait_path(workstream, limits)
    state = read_json(state_file)
    if state.get("pid") != os.getpid() and listener_alive(state):
        owner = state.get("session")
        wakes = "the loop" if owner in (None, session) else f"the loop of session {owner}, not this one"
        print(
            f"loopx wait: a listener (pid {state.get('pid')}) is already running for "
            f"{workstream} and will wake {wakes}. Do not start another; end the turn."
        )
        sys.exit(EXIT_BUSY)
    now = time.time()  # wall clock: a sleeping laptop still ages the idle window
    since = state.get("since") if isinstance(state.get("since"), (int, float)) else now
    state = {"since": since, "pid": os.getpid(), "session": session}
    write_json(state_file, state)

    def finish(code: int, message: str, **extra: object) -> None:
        latest = read_json(state_file)
        # Once `start` or `end` dropped this listener's state, the file is the next one's.
        if latest.get("pid") == os.getpid():
            for key in ("pid", "session"):
                latest.pop(key, None)
            latest.update(extra)
            if code in (EXIT_WORK, EXIT_ROUTINE, EXIT_CI):
                latest.pop("since", None)
            write_json(state_file, latest)
        print(message)
        sys.exit(code)

    def wake_for_items(where: str, milestones: list[str], notes: list[str]) -> None:
        if milestones or notes:
            finish(
                EXIT_WORK,
                f"loopx wait: {workstream} has {len(milestones) + len(notes)} actionable item(s) {where}; "
                f"next pick {next_pick(workstream, milestones, notes)}. Run `{PULL}`, then pick it.",
            )

    started = time.time()
    delay = floor
    failing_since = None
    ci_unread = False
    while True:
        if mark is not None:
            # A long listen must not age this loop's mark into a sweep. Only an
            # existing mark is touched: `end` or SessionEnd may have removed it.
            try:
                os.utime(mark)
            except OSError:
                pass
        routine_in = None
        watch_ci = False
        gate_in = None
        fetched = git("fetch", "-q", "origin", "main").returncode == 0
        tree = Tree(REMOTE_REF, private=private_root(workstream)) if fetched else None
        facts = board(tree, workstream, limits) if tree is not None and tree.ok else None
        if facts is None:
            # Offline: keep backing off, and do not pace on a stale routine schedule.
            failing_since = failing_since or time.time()
            down = time.time() - failing_since
            if down >= fetch_give_up:
                finish(
                    EXIT_FETCH,
                    f"loopx wait: git fetch origin main has failed for {down / 60:.0f} min "
                    "straight; check network and push credentials.",
                )
        else:
            failing_since = None
            ci = own_ci(workstream)
            if ci["own_failures"]:
                first = ci["own_failures"][0]
                finish(
                    EXIT_CI,
                    f"loopx wait: one of this loop's pushes turned CI red, or may have: {first['workflow']} "
                    f"since {first['since']}, range {first['range']} ({first['url']}). Run `{PULL}`, then "
                    f"`board {workstream}`, and fix it before anything else.",
                )
            watch_ci = ci["watch"]
            unread = watch_ci and "reason" in ci
            if unread and not ci_unread:  # once: a refusal names a new request id every time
                print(
                    f"loopx wait: {ci['reason']}. A failure of this loop's own may go unheard until CI can be read; "
                    f"asking again at least every {CI_WATCH_PAUSE / 60:.0f} min.",
                    flush=True,
                )
            elif ci_unread and not unread and ci["checked"]:
                print("loopx wait: CI can be read again.", flush=True)
            ci_unread = unread
            wake_for_items(
                "on the private board" if is_private(workstream) else f"on {REMOTE_REF}",
                facts["milestones"],
                facts["notes"],
            )
            gates = gate_facts(tree, workstream, limits)
            if gates["ready"]:
                first = f"{workstream}/{gates['ready'][0]}"
                finish(
                    EXIT_WORK,
                    f"loopx wait: the gate of parked item {first} cleared on {REMOTE_REF}"
                    + (f" (production pin {gates['pin']})" if gates.get("pin") else "")
                    + f". Run `{PULL}`, then `board {workstream}` and dispatch it.",
                )
            gate_in = gates["next_in"]
        # Sessions share this checkout: an item a teammate filed here and has
        # not pushed is board work too, online or not.
        wake_for_items(f"in this checkout that {REMOTE_REF} does not list", *actionable(workstream, limits))
        if facts is not None:
            # Board work was checked first and always wins; only then a routine.
            schedule = due_routine(workstream, limits)
            due = schedule["due"]
            routine_in = schedule.get("next_in")
            if due:
                finish(
                    EXIT_ROUTINE,
                    f"loopx wait: routine due for {workstream}: {due['name']} ({due['command']}). "
                    f"Run `{PULL}`, recheck the board, then dispatch it.",
                )

        now = time.time()
        idle = now - since
        if idle >= give_up and routine_in is None and failing_since is None:
            finish(
                EXIT_GAVE_UP,
                f"loopx wait: {workstream} stayed idle for {idle / 3600:.1f} h; "
                "the listen window is over.",
                gave_up=True,
            )
        spent = now - started
        if chunk > 0 and spent >= chunk:
            finish(
                EXIT_CHUNK,
                f"loopx wait: no work for {workstream} after this {chunk:.0f} s chunk "
                f"(idle {idle / 60:.0f} min); run wait again.",
            )

        pause = delay * random.uniform(0.8, 1.2)
        if routine_in is not None:
            # Never sleep past a routine's due time; the backoff only paces the board poll.
            pause = min(pause, routine_in + 1.0)
        elif failing_since is None:
            pause = min(pause, give_up - idle)
        else:
            pause = min(pause, fetch_give_up - (now - failing_since))
        if gate_in is not None:
            pause = min(pause, gate_in + 1.0)  # a date gate clears then
        if watch_ci:
            pause = min(pause, CI_WATCH_PAUSE)  # a pushed commit's CI is still running, or could not be read
        if chunk > 0:
            pause = min(pause, chunk - spent)
        time.sleep(max(pause, 0.0))
        delay = min(delay * 2, cap)


def cmd_outcome(workstream: str, item: str, shas: list[str], settle: bool = True) -> None:
    """Print whether ITEM's outcome holds. Without SETTLE (`--check`) the loop's state stays as it is."""
    check_workstream(workstream)
    pseudo = bool(PSEUDO_ID.fullmatch(item))
    if not pseudo and not ITEM_ID.fullmatch(item):
        print(f"loopx guard: {item!r} is not an item id like m12 or 089, or routine:<name>, or ci:<slug>", file=sys.stderr)
        sys.exit(2)
    if any(not COMMIT.fullmatch(sha) for sha in shas):
        print("loopx guard: commits must be 7-40 hex digits", file=sys.stderr)
        sys.exit(2)
    fetched = git("fetch", "-q", "origin", "main").returncode == 0

    where = "n/a" if pseudo else place_of(workstream, item)
    missing = [sha for sha in shas if git("merge-base", "--is-ancestor", sha, REMOTE_REF).returncode != 0]
    head = git("rev-parse", "HEAD").stdout.strip()
    # "Pushed" means nothing local is missing from origin/main. Another loop
    # pushing in the meantime moves origin/main ahead, and that is fine.
    pushed = bool(head) and nothing_unpushed()
    label = item if pseudo else f"{workstream}/{item}"
    mark = calling_session()
    state = read_json(mark) if mark else {}
    left = leftovers(dirty_at_dispatch(state, label))
    clean = left == []
    # An item a teammate filed here and nobody committed is absent on
    # origin/main while still open in this checkout: that is not an outcome.
    open_paths = [] if pseudo else open_paths_locally(workstream, item)
    open_here = bool(open_paths)
    broken = [] if pseudo else broken_links(workstream, item)
    ok = fetched and pushed and clean and not missing and where != "open" and not open_here and not broken
    if settle and shas and not missing:
        record_pushes(workstream, shas)
    print(
        json.dumps(
            {
                "item": label,
                "ok": ok,
                "where": where,
                "open_here": open_here,
                "open_paths": open_paths,
                "fetched": fetched,
                "pushed": pushed,
                "clean": clean,
                "leftover": (left or [])[:LEFTOVER_SHOWN],
                "leftover_count": len(left or []),
                "missing_commits": missing,
                "broken_links": broken,
                "head": head[:12],
                "mark_cleared": settle_label(label) if settle and ok else False,
                "decisions": item_decisions(state, label, shas),
            }
        )
    )


def cmd_board(workstream: str) -> None:
    check_workstream(workstream)
    limits = calling_limits(workstream)
    tree = Tree(private=private_root(workstream))
    facts = board(tree, workstream, limits)
    ci = own_ci(workstream, mark=True)
    gates = gate_facts(tree, workstream, limits)
    review, unchanged, parked_out = blocked_review(workstream, limits, gates["ready"])
    schedule = due_routine(workstream, limits)
    due = schedule["due"]

    if ci["own_failures"]:
        nxt = ci["own_failures"][0]["label"]
    elif gates["ready"]:
        nxt = f"{workstream}/{gates['ready'][0]}"
    elif facts["milestones"] or facts["notes"]:
        nxt = next_pick(workstream, facts["milestones"], facts["notes"])
    elif due:
        nxt = f"routine:{due['name']}"
    else:
        nxt = None
    mark = calling_session()
    if mark is not None and mark.is_file():
        state = read_json(mark)
        if state.get("workstream") == workstream and not state.get("inflight"):  # else a worker's own look
            write_json(mark, state | {"next": nxt or ""})  # for `dispatch` to compare
    routine = {"due": due, "next_in": schedule.get("next_in")}
    if schedule.get("problems"):
        routine["problems"] = schedule["problems"]
    limited = {}
    if limits != EVERYTHING:
        milestones, notes = classify(tree.children(board_root(workstream)))
        open_out = sum(1 for name in [*milestones, *notes] if not limits.take(name))
        left_out = {"open": open_out, "blocked": parked_out}
        limited = {"limits": {"from": limits.first, "routines": limits.routines, "left_out": left_out}}
    print(
        json.dumps(
            {
                "workstream": workstream,
                **limited,
                "next": nxt,
                "ci": {k: ci[k] for k in ("checked", "own_failures", "still_red", "pending") if k in ci}
                | ({"reason": ci["reason"]} if "reason" in ci else {}),
                "ready": [*facts["milestones"], *facts["notes"]],
                "waiting": facts["waiting"],
                "blocked": {"ready": gates["ready"]}
                | {k: gates[k] for k in ("pin", "pin_note", "problems") if k in gates}
                | {"review": review, "unchanged": unchanged},
                "routine": routine,
            }
        )
    )


def cmd_hook() -> None:
    payload = read_payload()
    path = mark_path(payload.get("session_id"))
    if path is None or not path.is_file():
        allow()  # this session runs no loop

    try:
        state = json.loads(path.read_text())
        workstream = state["workstream"]
        if not WORKSTREAM.fullmatch(workstream):
            raise ValueError(workstream)
    except Exception:
        allow(path)

    note = ""
    inflight = state.get("inflight")
    if isinstance(inflight, dict):
        verdict = inflight_verdict(inflight, dirty_at_dispatch(state, inflight.get("label")))
        if verdict == "running" or (verdict == "finished" and subagent_running(payload)):
            state["blocks"] = 0
            write_json(path, state)
            print("{}")  # a background worker is running; its notification wakes the loop
            sys.exit(0)
        label = inflight.get("label", "the worker")
        state.pop("inflight", None)
        if verdict == "finished":
            note = (
                f"The worker for {label} is finished: its item left the open tree and "
                "everything is pushed. Verify it with `outcome` if you have not, then continue. "
            )
        else:
            note = (
                f"The in-flight mark for {label} ran out without a finished outcome. Check "
                "on that worker before anything else. If it is still running, only mark it again "
                f"(`python3 scripts/loopx-guard.py dispatch {label}`) and end the turn; if it has "
                "ended, verify it with `outcome`. "
            )

    listen = state.get("listen", True) is not False
    limits = mark_limits(state)
    milestones, notes = actionable(workstream, limits)
    remaining = len(milestones) + len(notes)

    if remaining == 0:
        if not listen:
            allow(path)  # genuinely Done, or only waiting and blocked work is left
        listener_file = wait_path(workstream, limits)
        listener = read_json(listener_file)
        if listener.get("gave_up"):
            try:
                listener_file.unlink()
            except OSError:
                pass
            allow(path)  # the listen window ran out: Done
        if listener_alive(listener):
            state["blocks"] = 0
            state["remaining"] = 0
            write_json(path, state)
            print("{}")  # listening: the background wait wakes this session
            sys.exit(0)

    # Reset the spin counter whenever the queue actually got shorter.
    previous = state.get("remaining")
    blocks = 0 if previous is None or remaining < previous else int(state.get("blocks", 0))
    blocks += 1
    if blocks > MAX_BLOCKS_WITHOUT_PROGRESS:
        # Something is wrong beyond a missed pick; let the turn end and say so.
        print(
            json.dumps(
                {
                    "systemMessage": (
                        f"loopx guard stood down after {blocks} stop attempts with no "
                        f"progress on {workstream}. Clear it with "
                        "`python3 scripts/loopx-guard.py end`."
                    )
                }
            )
        )
        sys.exit(0)

    state["blocks"] = blocks
    state["remaining"] = remaining
    write_json(path, state)

    if remaining == 0:
        reason = (
            f"/loopx {workstream} has nothing ready on the board and is not listening. "
            f"Run `python3 scripts/loopx-guard.py board {workstream}` and follow its `next`: "
            "an own CI failure or a due routine comes first. If it names nothing, write the "
            f"drained report, start `python3 scripts/loopx-guard.py wait {workstream}` as a "
            "background command, and end the turn; it wakes this session when work lands. "
            "If the loop genuinely ends, run `python3 scripts/loopx-guard.py end`."
        )
    else:
        nxt = next_pick(workstream, milestones, notes)
        reason = (
            f"/loopx {workstream} is still running: {remaining} item(s) are ready "
            f"and the next pick is {nxt}. This is not one of the three exits, and a "
            f"progress summary is not an exit. If a worker for {nxt} is already running, "
            f"run `python3 scripts/loopx-guard.py dispatch {nxt}` and end the turn; never "
            "launch a second worker for the same item. Otherwise mark it with `dispatch`, "
            "launch its worker, and end the turn. An item that cannot proceed is parked "
            "in blocked/ by its worker with its gate written down; when the loop "
            "genuinely ends, run `python3 scripts/loopx-guard.py end`."
        )
    print(json.dumps({"decision": "block", "reason": note + reason}))


# --- pushcheck (w2/134): no push to main without a recorded gate pass ---------

SHIP_GATES = pathlib.Path(__file__).resolve().parent / "ship-gates.sh"
GATE_WAIVER = "Gate not re-run after rebase:"  # the documented worker.md escape
ZERO_SHA = "0" * 40
GATE_BASES = ("origin/main", "refs/remotes/origin/main")


def push_git(*args: str) -> subprocess.CompletedProcess:
    """git in the directory the hook or the caller runs from (the hook's cwd is the work tree)."""
    return subprocess.run(["git", *args], capture_output=True, text=True, check=False)


def gate_status() -> dict[str, str]:
    """ship-gates.sh --status as a dict; its own exit status carries running/none."""
    proc = subprocess.run(["bash", str(SHIP_GATES), "--status"], capture_output=True, text=True, check=False)
    facts = {}
    for line in proc.stdout.splitlines():
        key, sep, value = line.partition("=")
        if sep:
            facts.setdefault(key, value)
    facts["_exit"] = str(proc.returncode)
    return facts


# A private board's path. A host name such as `metadata.google.internal/` is
# not one: the path starts where no word or host name continues.
PRIVATE_PATH = re.compile(r"(?<![\w.-])\.internal/")
# The files that describe private boards themselves may name the directory:
# the guard, the board tools that read one, and the skills that say how one is
# filed and drained.
PRIVATE_DOCS = (
    ".gitignore",
    "scripts/loopx-guard.py",
    "scripts/test_loopx_guard.py",
    "scripts/pm_numbers.py",
    "scripts/pm-next-free.py",
    "scripts/test_pm_next_free.py",
    "scripts/prettier-md.sh",
    ".claude/skills/loopx",
    ".claude/skills/pm/SKILL.md",
    ".claude/skills/pmx/SKILL.md",
    ".claude/skills/triage-security-findings/SKILL.md",
)


def private_items(top: pathlib.Path) -> dict[str, set[str]]:
    """Every item ever on each private board under TOP, by workstream name: {"w2": {"m3", "140"}}."""
    boards: dict[str, set[str]] = {}
    internal = top / ".internal"
    for board_dir in sorted({*internal.glob("w*"), *internal.glob("*/w*")}):
        rel = board_dir.relative_to(top).as_posix()
        if not WORKSTREAM.fullmatch(rel) or not (board_dir / "README.md").is_file():
            continue
        names = boards.setdefault(board_dir.name, set())
        for directory in (board_dir, board_dir / "done", board_dir / "blocked"):
            if directory.is_dir():
                milestones, notes = classify([(p.name, p.is_dir()) for p in directory.iterdir()])
                names.update(milestones, (note.removesuffix(".md") for note in notes))
    return boards


def public_items(commit: str) -> set[tuple[str, str]]:
    """(workstream, item) for every item on the public board at COMMIT, wherever it sits."""
    listed = push_git("ls-tree", "-r", "-z", "--name-only", commit, "--", ".pm/")
    found = set()
    for path in listed.stdout.split("\0") if listed.returncode == 0 else ():
        parts = path.split("/")[1:]
        if len(parts) >= 3 and parts[1] in ("done", "blocked"):
            parts = [parts[0], *parts[2:]]
        if len(parts) >= 2:
            found.add((parts[0], parts[1].removesuffix(".md") if len(parts) == 2 else parts[1]))
    return found


def private_leaks(local: str, remote: str) -> list[str]:
    """Where the commits LOCAL adds over REMOTE name a private board: a `.internal/` path,
    or an item that is on a private board in this checkout and not on the public one."""
    top = push_git("rev-parse", "--show-toplevel").stdout.strip()
    patterns = [PRIVATE_PATH.pattern]
    boards = private_items(pathlib.Path(top)) if top else {}
    if any(boards.values()):
        public = public_items(local)
        public_ids = {item for _, item in public}
        labels = [f"{ws}/{item}" for ws, items in boards.items() for item in items if (ws, item) not in public]
        # Milestones are numbered per workstream, so one alone names a private
        # item only while no public workstream has that number.
        bare = [item for items in boards.values() for item in items if MILESTONE_NAME.fullmatch(item) and item not in public_ids]
        patterns += [rf"\b{re.escape(name)}\b" for name in sorted({*labels, *bare})]
    leak = re.compile("|".join(patterns))
    base = remote if remote != ZERO_SHA else "origin/main"
    found = []
    log = push_git("log", "-z", "--format=%h%n%B", f"{base}..{local}")
    for entry in log.stdout.split("\0") if log.returncode == 0 else ():
        sha, _, message = entry.strip("\n").partition("\n")
        found += [f"the message of {sha} says {hit.group(0)!r}" for hit in leak.finditer(message)]
    excluded = [f":(exclude){path}" for path in PRIVATE_DOCS]
    diff = push_git("diff", "--no-color", "--no-ext-diff", "--unified=0", f"{base}...{local}", "--", ".", *excluded)
    path, header = "?", False
    for line in diff.stdout.splitlines() if diff.returncode == 0 else ():
        if line.startswith("diff --git "):
            header = True
        elif header and line.startswith("+++ "):
            path = line.removeprefix("+++ ").removeprefix("b/")
        elif line.startswith("@@"):
            header = False
        elif not header and line.startswith("+"):
            found += [f"{path} adds {hit.group(0)!r}" for hit in leak.finditer(line)]
    return found


BOARD_REF_GUARD = pathlib.Path(__file__).resolve().parent / "board_ref_guard.py"
SKIP_CI_MARKER = re.compile(r"\[(skip ci|ci skip|no ci|skip actions|actions skip)\]", re.IGNORECASE)


def message_refusal(local: str, remote: str) -> str | None:
    """Why the commit messages LOCAL adds over REMOTE are refused, or None.

    A recorded pass is for a tree, and `git commit --amend` that rewrites only a
    message keeps the tree, so ship-gates.sh's message checks are run again
    here: its skip-CI refusal and board_ref_guard.py's message half. Both take
    milliseconds.
    """
    base = remote if remote != ZERO_SHA else "origin/main"
    messages = push_git("log", "--format=%B", f"{base}..{local}").stdout
    if SKIP_CI_MARKER.search(messages):
        return "a commit message carries a skip-CI marker, so GitHub would run no workflow for the push: reword it, then push again"
    guard = subprocess.run(
        [sys.executable, "-B", str(BOARD_REF_GUARD), "--messages", base, local],
        capture_output=True, text=True, check=False,
    )
    if guard.returncode != 0:
        said = (guard.stderr or guard.stdout).strip().splitlines()
        return (
            f"board_ref_guard.py refuses a commit message ({said[0] if said else f'exit {guard.returncode}'}); "
            "the gate passed this tree before the message changed: reword the message, then push again"
        )
    return None


def pushcheck_refusal(local: str, remote: str) -> str | None:
    """Why pushing LOCAL over REMOTE is refused, or None when it may go."""
    tree = push_git("rev-parse", f"{local}^{{tree}}").stdout.strip()
    if not tree:
        return f"cannot read the tree of {local}"
    # git names the hook the commit main has on the server now. Until it is
    # fetched, no check below can tell what the push adds to it.
    if remote != ZERO_SHA and push_git("cat-file", "-e", f"{remote}^{{commit}}").returncode != 0:
        return (
            f"main has moved to {remote[:12]}, which this checkout has not fetched: run "
            "`git pull --rebase origin main`, then `bash scripts/ship-gates.sh origin/main` "
            "(it remembers what passed, so it takes seconds when the rebase left your change as it was), then push again"
        )
    leaks = private_leaks(local, remote)
    if leaks:
        shown = "; ".join(leaks[:5]) + (f"; and {len(leaks) - 5} more" if len(leaks) > 5 else "")
        return (
            f"it names a private board, and this repository is public: {shown}. Rewrite those "
            "unpushed commits and lines so they describe the change itself, with no private "
            "path, item id, finding or scan, then push again"
        )
    body = push_git("log", "-1", "--format=%B", local).stdout
    if any(line.startswith(GATE_WAIVER) for line in body.splitlines()):
        print(f"pushcheck: allowed on the commit body's {GATE_WAIVER!r} line; say so in your notes", file=sys.stderr)
        return None
    facts = gate_status()
    state = facts.get("state", "none")
    how = (
        "run `bash scripts/ship-gates.sh --detach origin/main`, then `bash scripts/ship-gates.sh --wait 270` "
        "(exit 2 is still running: wait again) until it exits 0, then push again (a foreground "
        "`bash scripts/ship-gates.sh origin/main` records the same verdict, in seconds when only board, docs or markdown changed)"
    )
    if state == "passed" and facts.get("base") not in GATE_BASES:
        return f"the recorded pass was for base {facts.get('base')!r}, not origin/main, so it proves nothing about a push to main: {how}"
    if state == "passed" and facts.get("tree") == tree:
        return message_refusal(local, remote)
    if state == "passed":
        return f"the recorded pass is for tree {facts.get('tree')}, but the push is tree {tree} (HEAD moved or was rebased since): {how}"
    if state == "running":
        return "a gate run is still in progress: run `bash scripts/ship-gates.sh --wait 270`, again while it exits 2, then push again"
    if state == "failed":
        return f"the last gate run failed (exit={facts.get('exit', '?')}; log {facts.get('log') or 'on the terminal'}): fix what it names, then {how}"
    return f"no gate run is recorded for this repository: {how}"


def cmd_pushcheck(args: list[str]) -> None:
    if args not in ([], ["--hook"]):
        usage()
    if args:
        pairs = []
        for line in sys.stdin.read().splitlines():
            fields = line.split()
            if len(fields) == 4 and fields[2] == "refs/heads/main" and fields[1] != ZERO_SHA:
                pairs.append((fields[1], fields[3]))
    else:
        head = push_git("rev-parse", "HEAD").stdout.strip()
        remote = push_git("rev-parse", "--verify", "-q", "origin/main").stdout.strip() or ZERO_SHA
        pairs = [(head, remote)] if head else []
    for local, remote in pairs:
        reason = pushcheck_refusal(local, remote)
        if reason:
            print(f"pushcheck: refusing the push to main: {reason}", file=sys.stderr)
            sys.exit(1)
    sys.exit(0)


def parse_number_options(args: list[str], options: dict[str, float], positive: bool = False) -> dict[str, float]:
    """OPTIONS with each `--<key> <number>` of ARGS applied; ValueError on an unknown flag or a bad number."""
    it = iter(args)
    for flag in it:
        key = flag.removeprefix("--")
        if not flag.startswith("--") or key not in options:
            raise ValueError(flag)
        value = float(next(it))
        if value < 0 or (positive and value == 0):
            raise ValueError(flag)
        options[key] = value
    return options


def parse_wait_options(args: list[str]) -> dict[str, float]:
    return parse_number_options(
        args,
        {"min": WAIT_MIN, "max": WAIT_MAX, "give-up": WAIT_GIVE_UP, "chunk": 0.0, "fetch-give-up": WAIT_FETCH_GIVE_UP},
    )


def parse_watch_options(args: list[str]) -> dict[str, float]:
    return parse_number_options(args, {"idle": 0.0, "poll": WATCH_POLL}, positive=True)


def parse_start_options(args: list[str]) -> tuple[bool, Limits]:
    listen, limits = True, EVERYTHING
    it = iter(args)
    for flag in it:
        if flag == "--no-listen":
            listen = False
        elif flag == "--no-routines":
            limits = limits._replace(routines=False)
        elif flag == "--from" and re.fullmatch(r"[0-9]{1,9}", value := next(it)):
            limits = limits._replace(first=int(value))
        else:
            raise ValueError(flag)
    return listen, limits


def usage() -> None:
    print(__doc__, file=sys.stderr)
    sys.exit(2)


def extract_session_override(raw_args: list[str]) -> tuple[str | None, list[str]]:
    """Extract `--session <id>` or `--session=<id>` from any position in raw_args."""
    override: str | None = None
    rest: list[str] = []
    i = 0
    while i < len(raw_args):
        arg = raw_args[i]
        if arg == "--session":
            if i + 1 >= len(raw_args) or not SESSION_ID.fullmatch(raw_args[i + 1]):
                print("loopx guard: --session requires a safe session id ([A-Za-z0-9_-]+)", file=sys.stderr)
                sys.exit(2)
            override = raw_args[i + 1]
            i += 2
        elif arg.startswith("--session="):
            val = arg.removeprefix("--session=")
            if not SESSION_ID.fullmatch(val):
                print("loopx guard: --session requires a safe session id ([A-Za-z0-9_-]+)", file=sys.stderr)
                sys.exit(2)
            override = val
            i += 1
        else:
            rest.append(arg)
            i += 1
    return override, rest


def main() -> None:
    global _SESSION_OVERRIDE
    _SESSION_OVERRIDE, args = extract_session_override(sys.argv[1:])
    if not args:
        cmd_hook()
    elif args[0] == "start" and len(args) >= 2:
        try:
            listen, limits = parse_start_options(args[2:])
        except (ValueError, StopIteration):
            usage()
        cmd_start(args[1], listen, limits)
    elif args == ["end"]:
        cmd_end()
    elif args == ["forget"]:
        cmd_forget()
    elif args[0] == "wait" and len(args) >= 2:
        try:
            options = parse_wait_options(args[2:])
        except (ValueError, StopIteration):
            usage()
        cmd_wait(args[1], options)
    elif args[0] == "outcome" and len(args) >= 3:
        rest = args[3:]
        # A result block writes its commits `a, b`, and `-` for none.
        shas = [sha for arg in rest if arg != "--check" for sha in re.split(r"[,\s]+", arg) if sha not in ("", "-")]
        cmd_outcome(args[1], args[2], shas, settle="--check" not in rest)
    elif args[0] == "pushcheck":
        cmd_pushcheck(args[1:])
    elif args[0] == "board" and len(args) == 2:
        cmd_board(args[1])
    elif args[0] == "dispatch" and len(args) == 2:
        cmd_dispatch(args[1])
    elif args == ["settle"]:
        cmd_settle()
    elif args[0] == "watch" and len(args) >= 3:
        try:
            options = parse_watch_options(args[3:])
        except (ValueError, StopIteration):
            usage()
        cmd_watch(args[1], args[2], options)
    elif args[0] == "routine-due" and len(args) == 2:
        cmd_routine_due(args[1])
    elif args[0] == "routine-done" and len(args) == 4:
        cmd_routine_done(*args[1:])
    else:
        usage()


if __name__ == "__main__":
    main()
