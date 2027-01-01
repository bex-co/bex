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
"""Tests for loopx-guard.py, the facts and the clock behind `/loopx`.

Every case runs the real script as a subprocess, the way Claude Code runs it:
`start`/`end` through a Bash tool call that carries CLAUDE_CODE_SESSION_ID, and
the Stop and SessionEnd hooks with a JSON payload on stdin. The cases that
read origin/main build a real bare remote in a temporary directory; `gh` is a
fake on PATH. Nothing here touches the network or this repository's board.

    python3 -B -m unittest scripts/test_loopx_guard.py -v
"""

from __future__ import annotations

import json
import os
import pathlib
import re
import shlex
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock

GUARD = pathlib.Path(__file__).resolve().parent / "loopx-guard.py"
sys.path.insert(0, str(GUARD.parent))
import pm_gates  # noqa: E402
A, B = "session-a", "session-b"


def reap(proc: subprocess.Popen) -> None:
    """Stop a background guard process (and any child git fetch) and close its pipes."""
    try:
        os.killpg(proc.pid, signal.SIGKILL)
    except ProcessLookupError:
        pass
    except PermissionError:
        proc.kill()
    proc.communicate()


class GuardFixture(unittest.TestCase):
    """A checkout with a w2 and a w5 board; no remote."""

    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        # Registered via addCleanup (LIFO) instead of tearDown so any background
        # wait process reaped via addCleanup stops before the temp dir is deleted.
        self.addCleanup(self._tmp.cleanup)
        self.repo = pathlib.Path(self._tmp.name)
        (self.repo / ".git").mkdir()
        self.board("w2", milestones=["m53"], notes=["089.md"])
        self.board("w5", notes=["779.md"])

    def board(self, workstream: str, milestones=(), notes=()) -> None:
        root = self.repo / ".pm" / workstream
        root.mkdir(parents=True, exist_ok=True)
        (root / "README.md").write_text(f"# {workstream}\n")
        for name in milestones:
            (root / name).mkdir()
            (root / name / "README.md").write_text("milestone\n")
        for name in notes:
            (root / name).write_text("note\n")

    def run_guard(self, *args: str, session: str | None = None, payload: dict | None = None):
        env = {
            k: v
            for k, v in os.environ.items()
            if k not in ("CLAUDE_CODE_SESSION_ID", "LOOPX_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID")
        }
        env["CLAUDE_PROJECT_DIR"] = str(self.repo)
        if session is not None:
            env["CLAUDE_CODE_SESSION_ID"] = session
        return subprocess.run(
            [sys.executable, str(GUARD), *args],
            input=json.dumps(payload) if payload is not None else "",
            capture_output=True,
            text=True,
            env=env,
            check=False,
        )

    def stop(self, session: str) -> dict:
        result = self.run_guard(payload={"session_id": session, "hook_event_name": "Stop"})
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def marks(self) -> list[str]:
        directory = self.repo / ".git" / "loopx"
        return sorted(p.stem for p in directory.glob("*.json")) if directory.is_dir() else []

    def mark(self, session: str) -> dict:
        return json.loads((self.repo / ".git" / "loopx" / f"{session}.json").read_text())

    def save_mark(self, session: str, state: dict) -> None:
        (self.repo / ".git" / "loopx" / f"{session}.json").write_text(json.dumps(state))

    def task(self, rel: str, status: str = "todo", depends_on=()) -> None:
        """Write a task file such as `w2/m60/t001.md` with real frontmatter."""
        path = self.repo / ".pm" / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(task_text(rel, status, depends_on))

    def write_listener(self, key: str, **state) -> pathlib.Path:
        path = self.repo / ".git" / "loopx" / f"wait-{key}.state"
        path.parent.mkdir(exist_ok=True)
        path.write_text(json.dumps(state))
        return path

    def fake_listener(self) -> int:
        """A live process whose command line reads like a running `wait`."""
        proc = subprocess.Popen(
            [sys.executable, "-c", "import time; time.sleep(120)", "loopx-guard.py", "wait", "w2"]
        )
        self.addCleanup(lambda: (proc.kill(), proc.wait()))
        return proc.pid


def task_text(rel: str, status: str = "todo", depends_on=()) -> str:
    task_id = rel.removesuffix(".md").replace("/done/", "/").replace("/blocked/", "/")
    return (
        f"---\nid: {task_id}\ntitle: \"a task\"\nworker: worker1\nstatus: {status}\n"
        f"estimate: 30m\ndepends_on: [{', '.join(depends_on)}]\n---\n\n## Objective\n\nstatus: not frontmatter\n"
    )


class GuardTest(GuardFixture):

    def test_start_binds_to_the_calling_session_and_blocks_its_stop(self) -> None:
        self.assertIn("armed for w2", self.run_guard("start", "w2", session=A).stdout)
        decision = self.stop(A)
        self.assertEqual(decision["decision"], "block")
        self.assertIn("the next pick is w2/m53", decision["reason"])

    def test_another_session_in_the_same_checkout_is_never_blocked(self) -> None:
        # The bug this fixes: B stopped first and was held to A's loop.
        self.run_guard("start", "w2", session=A)
        self.assertEqual(self.stop(B), {})
        self.assertEqual(self.marks(), [A])
        self.assertEqual(self.stop(A)["decision"], "block")

    def test_two_sessions_run_independent_loops(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("start", "w5", session=B)
        self.assertIn("w2/m53", self.stop(A)["reason"])
        self.assertIn("w5/779.md", self.stop(B)["reason"])

    def test_start_outside_claude_code_arms_nothing(self) -> None:
        result = self.run_guard("start", "w2")
        self.assertEqual(result.returncode, 0)
        self.assertIn("not armed", result.stdout)
        self.assertEqual(self.marks(), [])
        self.assertEqual(self.stop(A), {})

    def test_end_clears_only_the_calling_session(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("start", "w5", session=B)
        self.assertIn("cleared", self.run_guard("end", session=A).stdout)
        self.assertEqual(self.stop(A), {})
        self.assertEqual(self.marks(), [B])
        self.assertIn("was not armed", self.run_guard("end", session=A).stdout)

    def test_session_end_hook_forgets_that_session(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("start", "w5", session=B)
        result = self.run_guard("forget", payload={"session_id": A, "hook_event_name": "SessionEnd"})
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.marks(), [B])

    def drain_w2(self) -> None:
        (self.repo / ".pm" / "w2" / "m53" / "README.md").unlink()
        (self.repo / ".pm" / "w2" / "089.md").unlink()

    def test_drained_no_listen_workstream_lets_the_stop_through_and_clears_the_mark(self) -> None:
        self.assertIn("ends when drained", self.run_guard("start", "w2", "--no-listen", session=A).stdout)
        self.drain_w2()
        self.assertEqual(self.stop(A), {})
        self.assertEqual(self.marks(), [])

    def test_drained_listening_loop_is_held_until_a_wait_runs(self) -> None:
        self.assertIn("listens when drained", self.run_guard("start", "w2", session=A).stdout)
        self.drain_w2()
        decision = self.stop(A)
        self.assertEqual(decision["decision"], "block")
        self.assertIn("loopx-guard.py wait w2", decision["reason"])
        self.assertEqual(self.marks(), [A])

    def test_live_wait_lets_the_stop_through_and_keeps_the_mark(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.drain_w2()
        self.write_listener("w2", since=time.time(), pid=self.fake_listener())
        for _ in range(30):  # never counted toward the stand-down limit
            self.assertEqual(self.stop(A), {})
        self.assertEqual(self.marks(), [A])

    def test_a_live_pid_that_is_not_a_listener_does_not_count(self) -> None:
        # After a reboot the recorded pid belongs to some other process.
        self.run_guard("start", "w2", session=A)
        self.drain_w2()
        self.write_listener("w2", since=time.time(), pid=os.getpid())
        self.assertEqual(self.stop(A)["decision"], "block")

    def test_dead_wait_pid_does_not_count_as_listening(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.drain_w2()
        dead = subprocess.Popen([sys.executable, "-c", "pass"])
        dead.wait()
        self.write_listener("w2", since=time.time(), pid=dead.pid)
        self.assertEqual(self.stop(A)["decision"], "block")

    def test_expired_listen_window_ends_the_loop(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.drain_w2()
        self.write_listener("w2", since=0, gave_up=True)
        self.assertEqual(self.stop(A), {})
        self.assertEqual(self.marks(), [])
        self.assertFalse((self.repo / ".git" / "loopx" / "wait-w2.state").exists())

    def test_start_resets_the_idle_window(self) -> None:
        self.write_listener("w2", since=0, gave_up=True)
        self.run_guard("start", "w2", session=A)
        self.assertFalse((self.repo / ".git" / "loopx" / "wait-w2.state").exists())

    def test_start_warns_when_another_session_runs_the_same_workstream(self) -> None:
        self.run_guard("start", "w2", session=B)
        three_hours = time.time() - 3 * 3600
        os.utime(self.repo / ".git" / "loopx" / f"{B}.json", (three_hours, three_hours))
        result = self.run_guard("start", "w2", session=A)
        self.assertIn("warning", result.stdout)
        # The age lets the reader tell a live loop from a mark its session left behind.
        self.assertIn(f"{B}, last active 3.0 h ago", result.stdout)
        self.assertNotIn("warning", self.run_guard("start", "w5", session=A).stdout)

    def test_stands_down_after_repeated_stops_without_progress(self) -> None:
        self.run_guard("start", "w2", session=A)
        for _ in range(25):
            self.assertEqual(self.stop(A)["decision"], "block")
        final = self.stop(A)
        self.assertNotIn("decision", final)
        self.assertIn("stood down", final["systemMessage"])

    def test_progress_resets_the_spin_counter(self) -> None:
        self.run_guard("start", "w2", session=A)
        for _ in range(20):
            self.stop(A)
        (self.repo / ".pm" / "w2" / "m53" / "README.md").unlink()  # one item shipped
        for _ in range(20):
            self.assertEqual(self.stop(A)["decision"], "block")

    def test_unsafe_session_ids_never_touch_the_filesystem(self) -> None:
        self.assertIn("not armed", self.run_guard("start", "w2", session="../../escape").stdout)
        self.assertEqual(self.stop("../../escape"), {})
        self.assertFalse((self.repo / "escape.json").exists())
        self.assertEqual(self.marks(), [])

    def test_rejects_a_workstream_that_is_not_an_id(self) -> None:
        result = self.run_guard("start", "../w2", session=A)
        self.assertEqual(result.returncode, 2)
        self.assertEqual(self.marks(), [])

    def test_unreadable_mark_is_cleared_rather_than_blocking(self) -> None:
        directory = self.repo / ".git" / "loopx"
        directory.mkdir()
        (directory / f"{A}.json").write_text("{not json")
        self.assertEqual(self.stop(A), {})
        self.assertEqual(self.marks(), [])

    def test_working_documents_and_harness_directories_are_not_items(self) -> None:
        # The bex board keeps w7/builder-issues.md, wN/dev-N/ and wN/routine/ beside real items.
        root = self.repo / ".pm" / "w2"
        (root / "builder-issues.md").write_text("a working document, not a numbered note\n")
        (root / "RESEARCH-workspaces.md").write_text("research\n")
        for name in ("dev-2", "routine", "mobile"):  # `mobile` starts with m and is no milestone
            (root / name).mkdir()
        (root / "routine" / "README.md").write_text("# w2 routines\n")
        self.run_guard("start", "w2", "--no-listen", session=A)
        self.assertIn("2 item(s) are ready", self.stop(A)["reason"])
        self.drain_w2()
        self.assertEqual(self.stop(A), {})  # only the documents are left: drained
        self.assertEqual(self.marks(), [])

    def test_start_sweeps_marks_left_by_crashed_sessions(self) -> None:
        # Codex sessions have no SessionEnd hook: a day-old mark is no live loop.
        self.run_guard("start", "w2", session=B)
        self.run_guard("start", "w2", session="session-c")
        for session, hours in ((B, 27), ("session-c", 25)):
            then = time.time() - hours * 3600
            os.utime(self.repo / ".git" / "loopx" / f"{session}.json", (then, then))
        result = self.run_guard("start", "w2", session=A)
        self.assertEqual(self.marks(), [A, "session-c"])
        self.assertNotIn(B, result.stdout)
        self.assertIn("session-c, last active 25.0 h ago", result.stdout)

    def test_non_hook_marks_are_warned_with_age_and_recovery_until_swept(self) -> None:
        # Codex and Antigravity have no SessionEnd hook, so a mark outlives its session.
        directory = self.repo / ".git" / "loopx"
        for session, hours in (("codex-live", 0.0), ("codex-ended", 5.0), ("codex-dead", 72.0)):
            self.run_guard("--session", session, "start", "w2", session=None)
            then = time.time() - hours * 3600
            os.utime(directory / f"{session}.json", (then, then))
        result = self.run_guard("start", "w2", session=A)
        self.assertEqual(self.marks(), sorted([A, "codex-ended", "codex-live"]))  # three days dead: swept
        self.assertNotIn("codex-dead", result.stdout)
        self.assertIn("codex-live, last active 0 min ago", result.stdout)  # a live peer is still warned
        self.assertIn("codex-ended, last active 5.0 h ago", result.stdout)
        clear = "python3 scripts/loopx-guard.py --session codex-ended end"
        self.assertIn(f"`{clear}`", result.stdout)
        # The printed command clears that mark and no other.
        self.assertIn("cleared", self.run_guard(*clear.split()[2:], session=None).stdout)
        self.assertEqual(self.marks(), sorted([A, "codex-live"]))

    def test_named_workstream_suffix_is_accepted_and_invalid_rejected(self) -> None:
        self.board("w34-routine", notes=["015.md"])
        self.task("w34-routine/m10/t001.md", depends_on=["w34-routine/015"])
        start = self.run_guard("start", "w34-routine", "--no-listen", session=A)
        self.assertEqual(start.returncode, 0, start.stderr)
        stop = self.stop(A)
        self.assertIn("w34-routine/015.md", stop["reason"])
        self.assertEqual(self.run_guard("dispatch", "w34-routine/015.md", session=A).returncode, 0)
        self.assertEqual(self.run_guard("start", "w34-", session=B).returncode, 2)
        self.assertEqual(self.run_guard("start", "w34-Bad", session=B).returncode, 2)


class LimitsTest(GuardFixture):
    """`--from N` and `--no-routines` are kept in the session's mark, and its Stop hook and listener follow them."""

    def test_the_stop_hook_ignores_an_item_below_from_and_holds_for_one_at_or_above_it(self) -> None:
        self.assertIn("items numbered 54 and up", self.run_guard("start", "w2", "--no-listen", "--from", "54", session=A).stdout)
        held = self.stop(A)["reason"]
        self.assertIn("1 item(s) are ready", held)  # w2/m53 is below 54, w2/089 is not
        self.assertIn("the next pick is w2/089.md", held)
        # The bound itself is taken, and it applies to notes and milestones alike.
        self.run_guard("start", "w2", "--no-listen", "--from", "53", session=A)
        self.assertIn("the next pick is w2/m53", self.stop(A)["reason"])
        self.run_guard("start", "w2", "--no-listen", "--from", "90", session=A)
        self.assertEqual(self.stop(A), {})  # w2/m53 and w2/089 are both below 90: drained
        self.assertEqual(self.marks(), [])

    def test_limits_need_a_session_id_and_a_whole_number(self) -> None:
        listener = self.write_listener("w2", since=1)
        for flags in (["--from", "54"], ["--no-routines"]):
            refused = self.run_guard("start", "w2", *flags)
            self.assertEqual(refused.returncode, 2, refused.stdout)
            self.assertIn("no session id", refused.stderr)
        self.assertTrue(listener.exists())  # a refused start changes nothing
        for flags in (["--from"], ["--from", "m54"], ["--from", "-1"], ["--from", "--no-routines"], ["--until", "9"]):
            self.assertEqual(self.run_guard("start", "w2", *flags, session=A).returncode, 2, flags)
        self.assertEqual(self.marks(), [])
        # Any harness with a session id can set them, in any order.
        started = self.run_guard("start", "w2", "--no-routines", "--from", "054", "--session", "codex-1")
        self.assertEqual(started.returncode, 0, started.stderr)
        self.assertEqual((self.mark("codex-1")["from"], self.mark("codex-1")["routines"]), (54, False))

    def test_a_mark_an_older_guard_wrote_has_no_limits(self) -> None:
        for listen in (True, False):
            self.run_guard("start", "w2", session=A)
            self.save_mark(A, {"workstream": "w2", "started": "then", "listen": listen, "blocks": 0, "remaining": None})
            self.assertIn("2 item(s) are ready", self.stop(A)["reason"])

    def test_the_stop_hook_looks_for_the_listener_with_its_own_limits(self) -> None:
        self.run_guard("start", "w2", "--from", "90", session=A)
        self.write_listener("w2", since=time.time(), pid=self.fake_listener())
        self.assertIn("is not listening", self.stop(A)["reason"])  # that one waits for everything
        self.write_listener("w2.from-90", since=time.time(), pid=self.fake_listener())
        self.assertEqual(self.stop(A), {})
        self.write_listener("w2.from-90", since=0, gave_up=True)
        self.assertEqual(self.stop(A), {})
        self.assertEqual(self.marks(), [])  # its own listen window ran out: Done

    def test_start_and_end_leave_another_sessions_live_listener_alone(self) -> None:
        pid = self.fake_listener()
        for owner in ({"session": A}, {}):  # {}: started by an older guard, which names no session
            listener = self.write_listener("w2", since=1, pid=pid, **owner)
            self.run_guard("start", "w2", session=B)
            self.run_guard("end", session=B)
            self.assertEqual(json.loads(listener.read_text()), {"since": 1, "pid": pid, **owner})
        busy = self.run_guard("wait", "w2", session=B)
        self.assertEqual(busy.returncode, 11, busy.stdout + busy.stderr)
        self.write_listener("w2", since=1, pid=pid, session=A)
        self.assertIn(f"the loop of session {A}, not this one", self.run_guard("wait", "w2", session=B).stdout)
        # Its own session's next run starts a fresh window, and so does a run after a dead listener.
        self.run_guard("start", "w2", session=A)
        self.assertFalse(listener.exists())
        self.write_listener("w2", since=1, session=A)
        self.run_guard("start", "w2", session=B)
        self.assertFalse(listener.exists())


class DependencyTest(GuardFixture):
    """A milestone whose tasks all wait on unfinished work is not actionable."""

    def setUp(self) -> None:
        super().setUp()
        (self.repo / ".pm" / "w2" / "m53" / "README.md").unlink()
        (self.repo / ".pm" / "w2" / "089.md").unlink()
        self.task("w2/m60/t001.md", depends_on=["w5/m9/t003"])
        self.task("w2/m60/t002.md", depends_on=["w2/m60/t001"])
        self.task("w5/m9/t003.md")

    def test_a_waiting_milestone_does_not_hold_the_loop(self) -> None:
        self.run_guard("start", "w2", "--no-listen", session=A)
        self.assertEqual(self.stop(A), {})  # nothing ready: with --no-listen that is an exit
        self.assertEqual(self.marks(), [])

    def test_a_waiting_milestone_still_needs_a_listener(self) -> None:
        self.run_guard("start", "w2", session=A)
        reason = self.stop(A)["reason"]
        self.assertIn("nothing ready", reason)
        self.assertNotIn("next pick", reason)

    def test_it_becomes_actionable_when_the_work_it_names_is_done(self) -> None:
        self.run_guard("start", "w2", session=A)
        done = self.repo / ".pm" / "w5" / "m9" / "done"
        done.mkdir()
        (self.repo / ".pm" / "w5" / "m9" / "t003.md").rename(done / "t003.md")
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_a_dependency_under_blocked_is_unfinished(self) -> None:
        self.run_guard("start", "w2", "--no-listen", session=A)
        blocked = self.repo / ".pm" / "w5" / "blocked"
        blocked.mkdir()
        (self.repo / ".pm" / "w5" / "m9").rename(blocked / "m9")
        self.assertEqual(self.stop(A), {})

    def test_a_dependency_that_names_nothing_holds_nothing_back(self) -> None:
        self.run_guard("start", "w2", session=A)
        (self.repo / ".pm" / "w5" / "m9" / "t003.md").unlink()  # dropped
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_milestone_and_note_dependencies_count_too(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.task("w2/m60/t001.md", depends_on=["w5/779", '"w5/m9"'])
        self.task("w5/m9/done/t003.md", status="done")
        (self.repo / ".pm" / "w5" / "m9" / "t003.md").unlink()
        self.assertIn("nothing ready", self.stop(A)["reason"])  # note w5/779 and milestone w5/m9 are open
        (self.repo / ".pm" / "w5" / "779.md").unlink()
        self.assertIn("nothing ready", self.stop(A)["reason"])  # the milestone directory is still open
        done = self.repo / ".pm" / "w5" / "done"
        done.mkdir()
        (self.repo / ".pm" / "w5" / "m9").rename(done / "m9")
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_one_workable_task_makes_the_milestone_actionable(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.task("w2/m60/t003.md", status="blocked")
        self.assertIn("nothing ready", self.stop(A)["reason"])
        self.task("w2/m60/t004.md")  # no dependencies
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_a_milestone_with_only_finished_tasks_needs_its_closeout(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.task("w2/m60/t001.md", status="done", depends_on=["w5/m9/t003"])
        self.task("w2/m60/t002.md", status="done")
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_a_dependency_list_prettier_wrapped_over_lines_is_read(self) -> None:
        self.run_guard("start", "w2", session=A)
        (self.repo / ".pm" / "w2" / "m60" / "t001.md").write_text(
            "---\nid: w2/m60/t001\ntitle: a task\nworker: worker1\nstatus: todo\nestimate: 30m\n"
            "depends_on:\n  [\n    w5/m9/t003,\n    w5/779,\n  ]\n---\n\n## Objective\n"
        )
        self.assertIn("nothing ready", self.stop(A)["reason"])
        (self.repo / ".pm" / "w5" / "m9" / "t003.md").unlink()
        self.assertIn("nothing ready", self.stop(A)["reason"])  # w5/779 is still open
        (self.repo / ".pm" / "w5" / "779.md").unlink()
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_a_comment_on_one_dependency_row_does_not_hide_the_rows_after_it(self) -> None:
        self.run_guard("start", "w2", session=A)
        head = "---\nid: w2/m60/t001\ntitle: a task\nworker: worker1\nstatus: todo\nestimate: 30m\ndepends_on:\n"
        for rows in ("  - w5/m9/t003 # the schema\n  - w5/779\n", "  [\n    w5/m9/t003, # the schema\n    w5/779,\n  ]\n"):
            with self.subTest(rows=rows):
                (self.repo / ".pm" / "w5" / "m9" / "t003.md").unlink(missing_ok=True)
                (self.repo / ".pm" / "w2" / "m60" / "t001.md").write_text(f"{head}{rows}---\n\n## Objective\n")
                self.assertIn("nothing ready", self.stop(A)["reason"])  # w5/779 is still open

    def test_a_dependency_finished_where_it_stands_is_met(self) -> None:
        # A task closed in a parked milestone keeps its file: `status: done`, not moved to done/.
        self.run_guard("start", "w2", session=A)
        self.task("w2/m60/t001.md", depends_on=["w5/m9/t003"])
        self.assertIn("nothing ready", self.stop(A)["reason"])
        self.task("w5/m9/t003.md", status="done")
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_a_status_comment_is_not_part_of_the_status(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.task("w2/m60/t001.md", status="blocked # waits on the production deploy")
        self.assertIn("nothing ready", self.stop(A)["reason"])  # t002 waits on it
        self.task("w2/m60/t001.md", status="deferred")
        self.assertIn("nothing ready", self.stop(A)["reason"])
        self.task("w2/m60/t001.md", status="in_progress # the live re-run is next")
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_superseded_and_moved_tasks_are_finished(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.task("w2/m60/t001.md", status="superseded", depends_on=["w5/m9/t003"])
        self.task("w2/m60/t002.md", status="moved", depends_on=["w5/m9/t003"])
        # No live task is left, so the milestone needs a worker to close it out.
        self.assertIn("the next pick is w2/m60", self.stop(A)["reason"])

    def test_picks_follow_numeric_order(self) -> None:
        self.board("w2", milestones=["m100", "m9"], notes=["1014.md", "089.md"])
        self.run_guard("start", "w2", session=A)
        self.assertIn("the next pick is w2/m9", self.stop(A)["reason"])
        (self.repo / ".pm" / "w2" / "m9" / "README.md").unlink()
        (self.repo / ".pm" / "w2" / "m100" / "README.md").unlink()
        self.assertIn("the next pick is w2/089.md", self.stop(A)["reason"])


GIT_ENV = {
    "GIT_AUTHOR_NAME": "loopx test",
    "GIT_AUTHOR_EMAIL": "loopx@example.invalid",
    "GIT_COMMITTER_NAME": "loopx test",
    "GIT_COMMITTER_EMAIL": "loopx@example.invalid",
    "GIT_CONFIG_GLOBAL": os.devnull,
    "GIT_CONFIG_NOSYSTEM": "1",
}
# Fast timings: polls every few ms instead of minutes.
FAST = ["--min", "0.02", "--max", "0.05"]


class RemoteFixture(unittest.TestCase):
    """A checkout with a real origin, and a second clone that pushes board changes."""

    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        # Registered via addCleanup (LIFO) instead of tearDown so any background
        # wait process reaped via addCleanup stops before the temp dir is deleted
        # (tearDown runs before doCleanups, racing git fetch on .git/objects).
        self.addCleanup(self._tmp.cleanup)
        root = pathlib.Path(self._tmp.name)
        self.origin = root / "origin.git"
        self.repo = root / "work"  # the loop's checkout
        self.other = root / "other"  # another worker pushing board changes
        self.git(root, "init", "-q", "--bare", "-b", "main", str(self.origin))
        self.git(root, "clone", "-q", str(self.origin), str(self.other))
        self.write(".pm/w2/README.md", "# w2\n")
        self.write(".pm/w2/done/001.md", "done\n")
        self.push("seed")
        self.git(root, "clone", "-q", str(self.origin), str(self.repo))

    def git(self, cwd: pathlib.Path, *args: str) -> str:
        result = subprocess.run(
            ["git", *args], cwd=cwd, capture_output=True, text=True,
            env={**os.environ, **GIT_ENV}, check=False,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout

    def write(self, rel: str, text: str) -> None:
        path = self.other / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)

    def push(self, message: str) -> None:
        self.git(self.other, "add", "-A")
        self.git(self.other, "commit", "-q", "-m", message)
        self.git(self.other, "push", "-q", "origin", "HEAD:main")

    def guard_env(self, session: str | None = None) -> dict:
        env = {
            k: v
            for k, v in os.environ.items()
            if k not in ("CLAUDE_CODE_SESSION_ID", "LOOPX_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID")
        }
        env.update(GIT_ENV, CLAUDE_PROJECT_DIR=str(self.repo))
        env.update(getattr(self, "extra_env", {}))
        if session is not None:
            env["CLAUDE_CODE_SESSION_ID"] = session
        return env

    def run_guard(self, *args: str, timeout: float = 30, session: str | None = None, payload: dict | None = None):
        proc = subprocess.Popen(
            [sys.executable, str(GUARD), *args], text=True, env=self.guard_env(session), start_new_session=True,
            stdin=subprocess.PIPE, stdout=subprocess.PIPE, stderr=subprocess.PIPE,
        )
        try:
            out, err = proc.communicate(json.dumps(payload) if payload is not None else "", timeout=timeout)
        except subprocess.TimeoutExpired:
            # With the gh or git it was running, which would go on writing into
            # the temp dir while the cleanup deletes it.
            reap(proc)
            raise
        return subprocess.CompletedProcess(proc.args, proc.returncode, out, err)

    def stop(self, session: str, **payload: object) -> dict:
        result = self.run_guard(payload={"session_id": session, "hook_event_name": "Stop", **payload})
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def board(self, session: str | None = None) -> dict:
        result = self.run_guard("board", "w2", session=session)
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def mark(self, session: str) -> dict:
        return json.loads((self.repo / ".git" / "loopx" / f"{session}.json").read_text())

    def pull(self) -> None:
        self.git(self.repo, "pull", "-q", "--rebase", "origin", "main")

    def local_commit(self, rel: str, text: str, push: bool = True) -> str:
        """A commit made in the loop's own checkout, as a worker would."""
        path = self.repo / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
        self.git(self.repo, "add", "-A")
        self.git(self.repo, "commit", "-q", "-m", f"change {rel}")
        if push:
            self.git(self.repo, "push", "-q", "origin", "HEAD:main")
        return self.git(self.repo, "rev-parse", "HEAD").strip()

    def watch(self, silent: float, *options: str, label: str = "w2/007") -> str | None:
        """What `watch` says of LABEL's worker after SILENT minutes, or None while it keeps waiting."""
        transcript = self.repo / ".git" / "worker.jsonl"
        transcript.write_text("{}\n")
        since = time.time() - silent * 60
        os.utime(transcript, (since, since))
        try:
            woke = self.run_guard("watch", label, str(transcript), "--poll", "0.05", *options, session=A, timeout=2)
        except subprocess.TimeoutExpired:
            return None
        self.assertEqual(woke.returncode, 7, woke.stdout + woke.stderr)
        return woke.stdout

    def listener(self) -> dict:
        path = self.repo / ".git" / "loopx" / "wait-w2.state"
        return json.loads(path.read_text()) if path.exists() else {}

    def fake_gh(self, script: str) -> None:
        """Put SCRIPT first on the guard's PATH as `gh`; it logs each call under `self.gh_dir`."""
        self.gh_dir = pathlib.Path(self._tmp.name) / "fake-gh"
        self.gh_dir.mkdir()
        gh = self.gh_dir / "gh"
        gh.write_text(script)
        gh.chmod(0o755)
        self.extra_env = {"PATH": f"{self.gh_dir}{os.pathsep}{os.environ['PATH']}", "FAKE_GH_DIR": str(self.gh_dir)}

    def gh_calls(self, containing: str = "") -> int:
        calls = self.gh_dir / "calls"
        return sum(1 for line in calls.read_text().splitlines() if containing in line) if calls.exists() else 0


class RemoteTest(RemoteFixture):
    """`wait` and `outcome` read origin/main, so these run against a real remote."""

    def test_wait_wakes_when_a_note_lands_on_origin(self) -> None:
        self.write(".pm/w2/007.md", "new note\n")
        self.push("add note")
        result = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("next pick w2/007.md", result.stdout)
        self.assertNotIn("since", self.listener())
        self.assertNotIn("pid", self.listener())
        # It only reports; the checkout is not touched until the loop pulls.
        self.assertFalse((self.repo / ".pm" / "w2" / "007.md").exists())

    def test_the_pull_wait_names_never_stashes_a_teammates_uncommitted_file(self) -> None:
        self.write("shared.txt", "one\n")
        self.push("a shared file")
        self.pull()
        shared = self.repo / "shared.txt"
        shared.write_text("a teammate's edit in progress\n")

        def named_pull() -> subprocess.CompletedProcess:
            result = self.run_guard("wait", "w2", *FAST)
            self.assertEqual(result.returncode, 0, result.stderr)
            command = re.search(r"Run `(git pull [^`]+)`", result.stdout)
            self.assertIsNotNone(command, result.stdout)
            return subprocess.run(
                shlex.split(command.group(1)), cwd=self.repo, capture_output=True, text=True,
                env={**os.environ, **GIT_ENV}, check=False,
            )

        self.write(".pm/w2/007.md", "new note\n")
        self.push("add a note beside the edit")
        self.assertEqual(named_pull().returncode, 0)
        self.assertTrue((self.repo / ".pm" / "w2" / "007.md").exists())
        self.assertEqual(shared.read_text(), "a teammate's edit in progress\n")

        # Incoming work that would overwrite the edit is refused, not merged over a stash.
        self.write("shared.txt", "two\n")
        self.push("change the file the teammate is editing")
        before = self.git(self.repo, "rev-parse", "HEAD")
        self.assertNotEqual(named_pull().returncode, 0)
        self.assertEqual(self.git(self.repo, "rev-parse", "HEAD"), before)
        self.assertEqual(shared.read_text(), "a teammate's edit in progress\n")
        self.assertEqual(self.git(self.repo, "stash", "list"), "")

    def test_wait_wakes_while_running_and_prefers_milestones(self) -> None:
        proc = subprocess.Popen(
            [sys.executable, str(GUARD), "wait", "w2", *FAST, "--give-up", "20"],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True,
            env={**os.environ, **GIT_ENV, "CLAUDE_PROJECT_DIR": str(self.repo)},
        )
        # Until it says it listens, however long a busy machine takes to start it (w6/m1172/t005).
        deadline = time.monotonic() + 20
        while self.listener().get("pid") != proc.pid and proc.poll() is None and time.monotonic() < deadline:
            time.sleep(0.05)
        self.assertIsNone(proc.poll(), "wait exited before any work landed")
        self.assertEqual(self.listener().get("pid"), proc.pid)
        self.write(".pm/w2/009.md", "note\n")
        self.write(".pm/w2/m4/README.md", "milestone\n")
        self.push("add work")
        out, err = proc.communicate(timeout=20)
        self.assertEqual(proc.returncode, 0, err)
        self.assertIn("next pick w2/m4", out)

    def test_moves_into_done_or_blocked_do_not_wake(self) -> None:
        self.write(".pm/w2/done/002.md", "done\n")
        self.write(".pm/w2/blocked/m3/README.md", "blocked\n")
        self.write(".pm/w5/010.md", "other workstream\n")
        self.push("unrelated board moves")
        result = self.run_guard("wait", "w2", *FAST, "--chunk", "0.2")
        self.assertEqual(result.returncode, 10, result.stdout + result.stderr)

    def test_chunks_share_one_idle_window_until_it_expires(self) -> None:
        # The chunks use a window they cannot outlast, however slow the machine is.
        first = self.run_guard("wait", "w2", *FAST, "--chunk", "0.1", "--give-up", "600")
        self.assertEqual(first.returncode, 10, first.stderr)
        since = self.listener()["since"]
        self.assertNotIn("pid", self.listener())
        second = self.run_guard("wait", "w2", *FAST, "--chunk", "0.1", "--give-up", "600")
        self.assertEqual(second.returncode, 10, second.stderr)
        self.assertEqual(self.listener()["since"], since)
        time.sleep(0.3)
        final = self.run_guard("wait", "w2", *FAST, "--give-up", "0.2")  # measured from the first chunk
        self.assertEqual(final.returncode, 3, final.stderr)
        self.assertIn("listen window is over", final.stdout)
        self.assertTrue(self.listener()["gave_up"])

    def test_a_killed_listeners_idle_window_lasts_until_the_next_dispatch(self) -> None:
        self.run_guard("start", "w2", session=A)
        killed = self.listen(A)
        state = self.recorded("wait-w2.state", killed.pid)
        reap(killed)
        now = time.time()
        state.write_text(json.dumps(self.listener() | {"since": now - 86400}))
        chunk = ("wait", "w2", *FAST, "--chunk", "0.1", "--give-up")
        # Nothing was worked in between, as after a crash: the window goes on.
        resumed = self.run_guard(*chunk, "172800", session=A)
        self.assertEqual(resumed.returncode, 10, resumed.stdout + resumed.stderr)
        self.assertEqual(self.listener()["since"], now - 86400)
        self.run_guard("dispatch", "w2/007", session=A)
        self.run_guard("settle", session=A)
        fresh = self.run_guard(*chunk, "600", session=A)
        self.assertEqual(fresh.returncode, 10, fresh.stdout + fresh.stderr)  # 3 on the old window
        self.assertGreater(self.listener()["since"], now)

    def test_wait_stops_when_fetch_keeps_failing(self) -> None:
        self.git(self.repo, "remote", "set-url", "origin", str(self.origin) + "-missing")
        result = self.run_guard("wait", "w2", *FAST, "--fetch-give-up", "0.3")
        self.assertEqual(result.returncode, 4)
        self.assertIn("has failed for", result.stdout)

    def test_a_fetch_outage_shorter_than_the_limit_does_not_end_the_listener(self) -> None:
        self.git(self.repo, "remote", "set-url", "origin", str(self.origin) + "-missing")
        proc = subprocess.Popen(
            [sys.executable, str(GUARD), "wait", "w2", *FAST, "--fetch-give-up", "30"],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.guard_env(),
            start_new_session=True,
        )
        self.addCleanup(reap, proc)
        time.sleep(0.6)  # dozens of failed polls: the old count-based limit would have quit
        self.assertIsNone(proc.poll(), "the listener gave up during a short outage")
        self.git(self.repo, "remote", "set-url", "origin", str(self.origin))
        self.write(".pm/w2/012.md", "note\n")
        self.push("work lands after the outage")
        out, err = proc.communicate(timeout=20)
        self.assertEqual(proc.returncode, 0, err)
        self.assertIn("next pick w2/012.md", out)

    def test_only_one_listener_runs_per_workstream(self) -> None:
        first = subprocess.Popen(
            [sys.executable, str(GUARD), "wait", "w2", *FAST, "--give-up", "30"],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.guard_env(),
            start_new_session=True,
        )
        self.addCleanup(reap, first)
        time.sleep(0.4)
        second = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(second.returncode, 11, second.stdout + second.stderr)
        self.assertIn("already running", second.stdout)
        self.assertEqual(self.listener().get("pid"), first.pid)  # the first one's state is untouched
        self.assertIsNone(first.poll())

    def listen(self, session: str) -> subprocess.Popen:
        """A background `wait w2` of SESSION's."""
        proc = subprocess.Popen(
            [sys.executable, str(GUARD), "wait", "w2", *FAST, "--give-up", "60"],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.guard_env(session),
            start_new_session=True,
        )
        self.addCleanup(lambda: proc.poll() is None and reap(proc))
        return proc

    def recorded(self, name: str, pid: int) -> pathlib.Path:
        """The state file NAME, once the listener PID has written itself there."""
        path = self.repo / ".git" / "loopx" / name
        deadline = time.time() + 20
        while time.time() < deadline:
            try:
                if json.loads(path.read_text()).get("pid") == pid:
                    return path
            except (OSError, ValueError):
                pass
            time.sleep(0.02)
        self.fail(f"{name} never named pid {pid}")

    def test_two_loops_with_different_limits_both_listen_and_each_wakes_for_its_own(self) -> None:
        self.run_guard("start", "w2", session=A)
        everything = self.listen(A)
        self.recorded("wait-w2.state", everything.pid)
        self.run_guard("start", "w2", "--from", "500", "--no-routines", session=B)
        later = self.listen(B)
        self.recorded("wait-w2.from-500.no-routines.state", later.pid)
        self.recorded("wait-w2.state", everything.pid)  # B's start left A's listener on record
        self.assertEqual((self.stop(A), self.stop(B)), ({}, {}))
        self.write(".pm/w2/m499/README.md", "milestone\n")
        self.push("work below B's range")
        out, err = everything.communicate(timeout=20)
        self.assertEqual(everything.returncode, 0, err)
        self.assertIn("next pick w2/m499", out)
        time.sleep(0.3)
        self.assertIsNone(later.poll(), "B woke for an item below --from")
        self.write(".pm/w2/500.md", "note\n")
        self.push("work in B's range")
        out, err = later.communicate(timeout=20)
        self.assertEqual(later.returncode, 0, err)
        self.assertIn("has 1 actionable item(s)", out)
        self.assertIn("next pick w2/500.md", out)

    def test_from_filters_an_unpushed_filing_too(self) -> None:
        self.run_guard("start", "w2", "--from", "16", session=A)
        (self.repo / ".pm" / "w2" / "015.md").write_text("filed by a teammate, not committed\n")
        idle = self.run_guard("wait", "w2", *FAST, "--chunk", "0.2", session=A)
        self.assertEqual(idle.returncode, 10, idle.stdout + idle.stderr)
        # The limits are A's: a caller with no loop on w2 has none.
        self.assertEqual(self.run_guard("wait", "w2", *FAST, session=B).returncode, 0)

    def test_a_listener_whose_state_was_dropped_leaves_the_next_ones_alone(self) -> None:
        self.run_guard("start", "w2", session=A)
        first = self.listen(A)
        state = self.recorded("wait-w2.state", first.pid)
        self.run_guard("end", session=A)
        self.assertFalse(state.exists())
        theirs = json.dumps({"since": 1, "pid": os.getpid(), "session": B})
        state.write_text(theirs)
        self.write(".pm/w2/007.md", "note\n")
        self.push("work")
        first.communicate(timeout=20)
        self.assertEqual(first.returncode, 0)
        self.assertEqual(state.read_text(), theirs)

    def test_a_waiting_milestone_does_not_wake_the_listener_until_its_dependency_is_done(self) -> None:
        self.write(".pm/w2/m7/README.md", "milestone\n")
        self.write(".pm/w2/m7/t001.md", task_text("w2/m7/t001.md", depends_on=["w9/m1/t004"]))
        self.write(".pm/w9/m1/t004.md", task_text("w9/m1/t004.md"))
        self.push("a milestone that waits on another queue")
        idle = self.run_guard("wait", "w2", *FAST, "--chunk", "0.2")
        self.assertEqual(idle.returncode, 10, idle.stdout + idle.stderr)
        (self.other / ".pm/w9/m1/done").mkdir()
        self.git(self.other, "mv", ".pm/w9/m1/t004.md", ".pm/w9/m1/done/t004.md")
        self.push("the other queue finishes it")
        woke = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(woke.returncode, 0, woke.stdout + woke.stderr)
        self.assertIn("next pick w2/m7", woke.stdout)

    def test_wait_wakes_for_an_item_filed_in_this_checkout_and_not_pushed(self) -> None:
        # Sessions share the checkout: a teammate's uncommitted filing is board work.
        (self.repo / ".pm" / "w2" / "015.md").write_text("filed by a teammate, not committed\n")
        result = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("in this checkout", result.stdout)
        self.assertIn("next pick w2/015.md", result.stdout)

    def test_an_unpushed_filing_wakes_the_listener_even_offline(self) -> None:
        self.git(self.repo, "remote", "set-url", "origin", str(self.origin) + "-missing")
        (self.repo / ".pm" / "w2" / "015.md").write_text("filed by a teammate, not committed\n")
        result = self.run_guard("wait", "w2", *FAST, "--fetch-give-up", "30")
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("next pick w2/015.md", result.stdout)

    def test_wait_keeps_its_sessions_mark_past_the_sweep_and_an_untouched_one_ages_out(self) -> None:
        directory = self.repo / ".git" / "loopx"
        (self.repo / ".pm" / "w5").mkdir()
        self.assertEqual(self.run_guard("start", "w2", session=A).returncode, 0)
        self.assertEqual(self.run_guard("start", "w5", session=B).returncode, 0)
        before = self.mark(A)
        armed = time.time() - 27 * 3600  # both loops armed 27 h ago, past the 26 h sweep
        for session in (A, B):
            os.utime(directory / f"{session}.json", (armed, armed))
        for session in (A, "session-c"):  # session-c armed nothing
            listened = self.run_guard("wait", "w2", *FAST, "--chunk", "0.1", session=session)
            self.assertEqual(listened.returncode, 10, listened.stdout + listened.stderr)
        self.assertGreater((directory / f"{A}.json").stat().st_mtime, armed + 26 * 3600)
        self.assertEqual(self.mark(A), before)  # touched, not rewritten
        self.assertFalse((directory / "session-c.json").exists())  # a listener arms nothing
        result = self.run_guard("start", "w2", session="session-d")
        self.assertEqual(sorted(p.stem for p in directory.glob("*.json")), [A, "session-d"])
        self.assertIn(f"{A}, last active 0 min ago", result.stdout)

    def test_wait_rejects_bad_arguments(self) -> None:
        self.assertEqual(self.run_guard("wait", "../w2").returncode, 2)
        self.assertEqual(self.run_guard("wait", "w2", "--min").returncode, 2)
        self.assertEqual(self.run_guard("wait", "w2", "--bogus", "1").returncode, 2)

    def outcome(self, item: str) -> dict:
        result = self.run_guard("outcome", "w2", item)
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def test_outcome_reports_where_an_item_sits_on_origin(self) -> None:
        self.write(".pm/w2/m4/README.md", "open\n")
        self.write(".pm/w2/blocked/m3/README.md", "blocked\n")
        self.write(".pm/w2/008-slugged-note.md", "open note\n")
        self.push("board")
        self.assertEqual(self.outcome("m4")["where"], "open")
        self.assertEqual(self.outcome("m3")["where"], "blocked")
        self.assertEqual(self.outcome("001")["where"], "done")
        self.assertEqual(self.outcome("001.md")["where"], "done")
        self.assertEqual(self.outcome("008")["where"], "open")
        self.assertEqual(self.outcome("m9")["where"], "absent")

    def test_empty_milestone_directories_do_not_reopen_a_shipped_item(self) -> None:
        self.write(".pm/w2/done/m4/README.md", "closed\n")
        self.push("closed milestone")
        self.pull()
        for name in ("m4", "m4-slug"):
            with self.subTest(name=name):
                leftover = self.repo / ".pm" / "w2" / name / "done"
                leftover.mkdir(parents=True)
                result = self.outcome("m4")
                self.assertEqual((result["where"], result["open_here"], result["ok"]), ("done", False, True))
                self.assertEqual(result["open_paths"], [])
                self.assertEqual(json.loads(self.run_guard("board", "w2").stdout)["ready"], [])

                # A single file, even outside the task naming scheme, needs triage.
                evidence = leftover / "evidence.txt"
                evidence.touch()
                self.assertTrue(self.outcome("m4")["open_here"])
                self.assertEqual(self.outcome("m4")["open_paths"], [f".pm/w2/{name}"])
                self.assertEqual(json.loads(self.run_guard("board", "w2").stdout)["ready"], [name])
                evidence.unlink()

    def test_outcome_reports_unpushed_and_dirty_checkouts(self) -> None:
        self.write(".pm/w2/m4/README.md", "open\n")
        self.push("board")
        behind = self.outcome("m4")
        self.assertTrue(behind["fetched"])
        # Another loop pushed and origin/main moved ahead: nothing here is unpushed.
        self.assertTrue(behind["pushed"])
        sha = self.local_commit("notes.txt", "local work\n", push=False)
        unpushed = self.outcome("001")
        self.assertFalse(unpushed["pushed"])
        self.assertFalse(unpushed["ok"])
        self.git(self.repo, "pull", "-q", "--rebase", "origin", "main")
        self.git(self.repo, "push", "-q", "origin", "HEAD:main")
        self.assertTrue(self.outcome("001")["pushed"])
        self.assertTrue(self.outcome("001")["ok"])
        self.assertNotEqual(sha, "")
        (self.repo / "scratch.txt").write_text("partial work\n")
        dirty = self.outcome("001")
        self.assertFalse(dirty["clean"])
        self.assertFalse(dirty["ok"])

    def test_outcome_checks_the_commits_a_worker_lists(self) -> None:
        sha = self.local_commit("notes.txt", "shipped\n")
        ok = json.loads(self.run_guard("outcome", "w2", "001", sha[:9]).stdout)
        self.assertTrue(ok["ok"])
        self.assertEqual(ok["missing_commits"], [])
        pushes = json.loads((self.repo / ".git" / "loopx" / "ci-w2.state").read_text())["pushes"]
        self.assertEqual([p["sha"] for p in pushes], [sha])  # remembered for the CI check
        unknown = json.loads(self.run_guard("outcome", "w2", "001", "deadbeef1").stdout)
        self.assertEqual(unknown["missing_commits"], ["deadbeef1"])
        self.assertFalse(unknown["ok"])
        self.assertEqual(self.run_guard("outcome", "w2", "001", "not-a-sha").returncode, 2)
        # As a result block writes them: `commits: a, b`, or `-` for none.
        listed = json.loads(self.run_guard("outcome", "w2", "001", f"{sha[:9]},", "deadbeef1,deadbeef2").stdout)
        self.assertEqual(listed["missing_commits"], ["deadbeef1", "deadbeef2"])
        self.assertTrue(json.loads(self.run_guard("outcome", "w2", "001", "-").stdout)["ok"])

    def test_an_item_still_open_is_never_ok(self) -> None:
        self.write(".pm/w2/m4/README.md", "open\n")
        self.push("board")
        self.pull()
        self.assertFalse(self.outcome("m4")["ok"])

    def test_outcome_verifies_workers_that_have_no_board_item(self) -> None:
        sha = self.local_commit("notes.txt", "routine fix\n")
        result = json.loads(self.run_guard("outcome", "w2", "routine:cli-qa", sha).stdout)
        self.assertEqual((result["item"], result["where"], result["ok"]), ("routine:cli-qa", "n/a", True))
        self.assertTrue(json.loads(self.run_guard("outcome", "w2", "ci:test-backend").stdout)["ok"])
        self.assertEqual(self.run_guard("outcome", "w2", "routine:../x").returncode, 2)

    def test_a_verified_outcome_clears_the_matching_inflight_mark(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/001.md", session=A)
        other = json.loads(self.run_guard("outcome", "w2", "m9", session=A).stdout)
        self.assertFalse(other["mark_cleared"])  # a different item: the mark stays
        self.assertIn("inflight", self.mark(A))
        verified = json.loads(self.run_guard("outcome", "w2", "001", session=A).stdout)
        self.assertTrue(verified["ok"])
        self.assertTrue(verified["mark_cleared"])
        self.assertNotIn("inflight", self.mark(A))

    def test_outcome_rejects_unsafe_ids(self) -> None:
        self.assertEqual(self.run_guard("outcome", "w2", "../m4").returncode, 2)


class InflightTest(GuardFixture):
    """`dispatch` lets turns end while a background worker runs."""

    def test_inflight_worker_lets_stops_through_until_settled(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.assertIn("in flight", self.run_guard("dispatch", "w2/m53", session=A).stdout)
        for _ in range(30):  # never counted toward the stand-down limit
            self.assertEqual(self.stop(A), {})
        self.assertEqual(self.marks(), [A])
        self.assertIn("settled w2/m53", self.run_guard("settle", session=A).stdout)
        self.assertEqual(self.stop(A)["decision"], "block")

    def test_dispatch_warns_when_board_named_another_item(self) -> None:
        # A loop that dispatched from memory launched the wrong item three times.
        dispatch = lambda label: self.run_guard("dispatch", label, session=A).stdout  # noqa: E731
        self.run_guard("start", "w2", session=A)
        self.assertIn("no `board` since the last dispatch", dispatch("w2/m53"))
        self.assertNotIn("warning", dispatch("w2/m53"), "the same worker marked again")
        self.run_guard("settle", session=A)
        self.assertEqual(json.loads(self.run_guard("board", "w2", session=A).stdout)["next"], "w2/m53")
        other = dispatch("w2/089.md")
        self.assertIn("`board` named w2/m53 next, not w2/089.md", other)
        self.assertIn("w2/089.md in flight", other)
        self.run_guard("settle", session=A)
        self.run_guard("board", "w2", session=A)
        self.assertNotIn("warning", dispatch("w2/m53"))

    def test_dispatch_ends_its_own_loops_idle_window_and_keeps_a_live_listener_on_record(self) -> None:
        self.run_guard("start", "w2", "--from", "5", session=A)
        pid = self.fake_listener()
        own = self.write_listener("w2.from-5", since=1, gave_up=True, pid=pid, session=A)
        other = self.write_listener("w2", since=1)
        self.run_guard("dispatch", "w2/m53", session=A)
        self.assertEqual(json.loads(own.read_text()), {"pid": pid, "session": A})
        self.assertEqual(json.loads(other.read_text()), {"since": 1})

    def test_starting_the_same_loop_again_keeps_its_running_worker(self) -> None:
        # A resumed or compacted session runs the preconditions again. Without
        # the mark the hook asks for a second worker for the same item.
        self.run_guard("start", "w2", session=A)
        (self.repo / "teammate.txt").write_text("a foreign edit\n")
        self.run_guard("dispatch", "w2/m53", session=A)
        before = self.mark(A)
        again = self.run_guard("start", "w2", "--no-routines", session=A)
        self.assertIn("w2/m53 is still in flight", again.stdout)
        after = self.mark(A)
        self.assertEqual(after["inflight"]["label"], "w2/m53")
        self.assertEqual(after["inflight"]["since"], before["inflight"]["since"])
        self.assertEqual(after["baseline"], before["baseline"])
        self.assertFalse(after["routines"], "the new start's limits apply")
        self.assertEqual(self.stop(A), {})

    def test_starting_again_drops_a_worker_that_is_over_or_another_loops(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/m53", session=A)
        state = self.mark(A)
        state["inflight"]["since"] = time.time() - 13 * 3600
        self.save_mark(A, state)
        self.assertNotIn("still in flight", self.run_guard("start", "w2", session=A).stdout)
        self.assertNotIn("inflight", self.mark(A))
        self.run_guard("dispatch", "w2/m53", session=A)
        self.assertNotIn("still in flight", self.run_guard("start", "w5", session=A).stdout)
        self.assertNotIn("inflight", self.mark(A))

    def test_a_mark_that_ran_out_never_asks_for_a_second_worker(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "routine:sweep", session=A)
        state = self.mark(A)
        state["inflight"]["since"] = time.time() - 4 * 3600
        self.save_mark(A, state)
        reason = self.stop(A)["reason"]
        self.assertIn("If it is still running, only mark it again (`python3 scripts/loopx-guard.py dispatch routine:sweep`)", reason)
        self.assertNotIn("or dispatch again", reason)

    def test_watch_wakes_the_loop_when_its_worker_goes_quiet(self) -> None:
        # A worker that ended its turn with its gate still running was never
        # woken again, and its loop waited 41 h on an unpushed commit.
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/m53", session=A)
        transcript = self.repo / "worker.jsonl"
        transcript.write_text("{}\n")
        quiet_since = time.time() - 2 * 3600
        os.utime(transcript, (quiet_since, quiet_since))
        woke = self.run_guard("watch", "w2/m53", str(transcript), "--poll", "0.05", session=A)
        self.assertEqual(woke.returncode, 7, woke.stdout + woke.stderr)
        self.assertIn("has written nothing for 120 min", woke.stdout)
        self.assertIn("outcome", woke.stdout)
        self.assertEqual(self.mark(A)["inflight"]["label"], "w2/m53", "the watch only reports")

    def test_watch_waits_while_its_worker_writes_and_ends_when_it_is_settled(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/m53", session=A)
        transcript = self.repo / "worker.jsonl"
        transcript.write_text("{}\n")
        env = {k: v for k, v in os.environ.items() if k not in ("LOOPX_SESSION_ID", "ANTIGRAVITY_CONVERSATION_ID")}
        env.update(CLAUDE_PROJECT_DIR=str(self.repo), CLAUDE_CODE_SESSION_ID=A)
        proc = subprocess.Popen(
            [sys.executable, str(GUARD), "watch", "w2/m53", str(transcript), "--poll", "0.05"],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=env, start_new_session=True,
        )
        self.addCleanup(reap, proc)
        time.sleep(0.5)
        self.assertIsNone(proc.poll(), "a fresh transcript is a working worker")
        self.run_guard("settle", session=A)
        out, _ = proc.communicate(timeout=10)
        self.assertEqual(proc.returncode, 0)
        self.assertIn("no longer in flight", out)

    def test_watch_reports_a_mark_past_its_limit_and_ignores_another_item(self) -> None:
        self.run_guard("start", "w2", session=A)
        transcript = self.repo / "worker.jsonl"
        transcript.write_text("{}\n")
        self.assertEqual(self.run_guard("watch", "w2/m53", str(transcript), session=A).returncode, 0)
        self.run_guard("dispatch", "w5/779.md", session=A)
        unrelated = self.run_guard("watch", "w2/m53", str(transcript), session=A)
        self.assertEqual(unrelated.returncode, 0)
        self.assertIn("is not in flight", unrelated.stdout)
        state = self.mark(A)
        state["inflight"]["since"] = time.time() - 13 * 3600
        self.save_mark(A, state)
        lost = self.run_guard("watch", "w5/779", str(transcript), "--poll", "0.05", session=A)
        self.assertEqual(lost.returncode, 9, lost.stdout + lost.stderr)
        self.assertIn("past its limit", lost.stdout)

    def test_inflight_belongs_to_the_dispatching_session(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("start", "w5", session=B)
        self.run_guard("dispatch", "w2/m53", session=A)
        self.assertEqual(self.stop(A), {})
        self.assertEqual(self.stop(B)["decision"], "block")

    def test_a_lost_worker_expires_and_the_loop_is_held_again(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/m53", session=A)
        mark = self.repo / ".git" / "loopx" / f"{A}.json"
        state = json.loads(mark.read_text())
        state["inflight"]["since"] = time.time() - 13 * 3600
        mark.write_text(json.dumps(state))
        self.assertEqual(self.stop(A)["decision"], "block")
        self.assertNotIn("inflight", json.loads(mark.read_text()))

    def test_dispatch_without_a_loop_is_a_no_op(self) -> None:
        self.assertIn("no loop armed", self.run_guard("dispatch", "w2/m53", session=A).stdout)
        self.assertIn("no loop armed", self.run_guard("settle", session=A).stdout)
        self.assertEqual(self.marks(), [])

    def test_the_hook_never_asks_for_a_second_worker(self) -> None:
        # Forgetting `dispatch` used to be answered with "dispatch it to a worker".
        self.run_guard("start", "w2", session=A)
        reason = self.stop(A)["reason"]
        self.assertIn("If a worker for w2/m53 is already running", reason)
        self.assertIn("never launch a second worker", reason)

    def test_a_worker_without_a_board_item_is_released_by_a_timer(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "routine:cli-qa", session=A)
        self.assertEqual(self.stop(A), {})
        state = self.mark(A)
        self.assertFalse(state["inflight"]["was_open"])
        state["inflight"]["since"] = time.time() - 4 * 3600
        self.save_mark(A, state)
        reason = self.stop(A)["reason"]
        self.assertIn("routine:cli-qa ran out", reason)
        self.assertNotIn("inflight", self.mark(A))

    def test_an_item_that_was_not_open_at_dispatch_gives_no_board_signal(self) -> None:
        # Reviving a blocked item: its worker's first step moves it into the open tree.
        blocked = self.repo / ".pm" / "w2" / "blocked"
        blocked.mkdir()
        (blocked / "113.md").write_text("blocked note\n")
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/113", session=A)
        self.assertEqual(self.stop(A), {})  # not "left the open tree": it was never in it

    def test_an_item_gone_without_a_ship_is_lost_after_the_grace_period(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/089.md", session=A)
        (self.repo / ".pm" / "w2" / "089.md").unlink()  # the worker moved it, then went quiet
        self.assertEqual(self.stop(A), {})  # still inside the grace period
        state = self.mark(A)
        self.assertIn("gone_since", state["inflight"])
        state["inflight"]["gone_since"] = time.time() - 3600
        self.save_mark(A, state)
        self.assertIn("w2/089.md ran out", self.stop(A)["reason"])

    def _gone_past_grace(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/089.md", session=A)
        (self.repo / ".pm" / "w2" / "089.md").unlink()
        self.assertEqual(self.stop(A), {})
        state = self.mark(A)
        state["inflight"]["gone_since"] = time.time() - 3600
        self.save_mark(A, state)

    def _status(self, state: str, pid: int) -> None:
        path = self.repo / "gates.status"
        path.write_text(f"state={state}\nrun=1\npid={pid}\nexit=\n")
        patcher = mock.patch.dict(os.environ, {"BEX_SHIP_GATES_STATUS_FILE": str(path)})
        patcher.start()
        self.addCleanup(patcher.stop)

    def test_a_running_ship_gates_run_keeps_the_worker_in_flight_past_the_grace_period(self) -> None:
        self._status("running", os.getpid())
        self._gone_past_grace()
        self.assertEqual(self.stop(A), {})
        self.assertIn("inflight", self.mark(A))

    def test_a_finished_or_dead_ship_gates_run_does_not_extend_the_grace_period(self) -> None:
        proc = subprocess.Popen(["true"])
        proc.wait()
        for state, pid in (("passed", os.getpid()), ("failed", os.getpid()), ("running", proc.pid)):
            with self.subTest(state=state, pid=pid):
                self._status(state, pid)
                self._gone_past_grace()
                self.assertIn("w2/089.md ran out", self.stop(A)["reason"])
                self.run_guard("end", session=A)
                (self.repo / ".pm" / "w2" / "089.md").write_text("again\n")


class FinishedWorkerTest(RemoteFixture):
    """The Stop hook sees a worker finish from the board and git, not from `settle`."""

    # Claude Code's Stop payload lists what still runs in the session: the worker, and the watch on it.
    WORKER = {"id": "a1", "type": "subagent", "status": "running", "agent_type": "general-purpose"}
    WATCH = {"id": "b1", "type": "shell", "status": "running", "command": "python3 scripts/loopx-guard.py watch w2/007"}

    def setUp(self) -> None:
        super().setUp()
        self.write(".pm/w2/007.md", "a note\n")
        self.write(".pm/w2/008.md", "another note\n")
        self.push("two notes")
        self.pull()
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/007.md", session=A)

    def test_the_loop_is_held_again_once_the_item_is_shipped(self) -> None:
        self.assertEqual(self.stop(A), {})  # the item is still open: the worker is running
        (self.repo / ".pm/w2/done").mkdir(exist_ok=True)
        self.git(self.repo, "mv", ".pm/w2/007.md", ".pm/w2/done/007.md")
        self.assertEqual(self.stop(A), {})  # moved but not committed: still shipping
        self.git(self.repo, "commit", "-q", "-m", "close w2/007")
        self.assertEqual(self.stop(A), {})  # committed but not pushed
        self.git(self.repo, "push", "-q", "origin", "HEAD:main")
        decision = self.stop(A)  # nobody ran `settle`
        self.assertEqual(decision["decision"], "block")
        self.assertIn("The worker for w2/007.md is finished", decision["reason"])
        self.assertIn("the next pick is w2/008.md", decision["reason"])
        self.assertNotIn("inflight", self.mark(A))

    def test_another_loop_pushing_meanwhile_does_not_hide_the_finish(self) -> None:
        (self.repo / ".pm/w2/done").mkdir(exist_ok=True)
        self.git(self.repo, "mv", ".pm/w2/007.md", ".pm/w2/done/007.md")
        self.git(self.repo, "commit", "-q", "-m", "close w2/007")
        self.git(self.repo, "push", "-q", "origin", "HEAD:main")
        self.git(self.other, "pull", "-q", "--rebase", "origin", "main")
        self.write("elsewhere.txt", "another queue's push\n")
        self.push("unrelated push")
        self.git(self.repo, "fetch", "-q", "origin", "main")  # origin/main is now ahead of HEAD
        self.assertIn("is finished", self.stop(A)["reason"])

    def move(self, source: str, target: str, push: bool = True) -> None:
        """Move a w2 note as its worker lands it."""
        (self.repo / ".pm/w2" / target).parent.mkdir(exist_ok=True)
        self.git(self.repo, "mv", f".pm/w2/{source}", f".pm/w2/{target}")
        self.git(self.repo, "commit", "-q", "-m", f"move {source}")
        if push:
            self.git(self.repo, "push", "-q", "origin", "HEAD:main")

    def outcome(self, *args: str) -> dict:
        result = self.run_guard("outcome", "w2", "007", *args, session=A)
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def test_a_workers_own_checks_leave_the_loop_waiting_for_its_result(self) -> None:
        # A worker shares the loop's session id. Its passing check used to clear
        # the mark, so the watch ended and nobody noticed a worker that stalled after it.
        self.move("007.md", "done/007.md")
        sha = self.git(self.repo, "rev-parse", "HEAD").strip()
        state = self.repo / ".git" / "loopx"
        before = {path.name: path.read_text() for path in state.iterdir()}
        checked = self.outcome(sha, "--check")
        self.assertEqual((checked["ok"], checked["where"], checked["mark_cleared"]), (True, "done", False))
        self.assertEqual({path.name: path.read_text() for path in state.iterdir()}, before, "--check only reports")
        self.board(session=A)  # the orchestrator's, but a worker that runs it does not end the wait either
        self.assertEqual(self.mark(A), json.loads(before[f"{A}.json"]))
        self.assertIsNone(self.watch(0), "the watch waits for the worker's result")
        self.assertEqual(self.stop(A, background_tasks=[self.WATCH, self.WORKER]), {})
        self.assertEqual(self.mark(A)["inflight"]["label"], "w2/007.md")

        settled = self.outcome(sha)  # the orchestrator's, called as it always was
        self.assertTrue(settled["mark_cleared"])
        self.assertNotIn("inflight", self.mark(A))
        self.assertEqual([push["sha"] for push in json.loads((state / "ci-w2.state").read_text())["pushes"]], [sha])

    def test_the_loop_is_held_again_once_only_the_watch_still_runs(self) -> None:
        self.move("007.md", "done/007.md")
        self.assertEqual(self.stop(A, background_tasks=[self.WATCH, self.WORKER]), {})
        self.assertIn("The worker for w2/007.md is finished", self.stop(A, background_tasks=[self.WATCH])["reason"])

    def test_a_misspelled_check_is_refused_before_it_can_clear_the_mark(self) -> None:
        self.move("007.md", "done/007.md")
        self.assertEqual(self.run_guard("outcome", "w2", "007", "--chek", session=A).returncode, 2)
        self.assertIn("inflight", self.mark(A))

    def test_watch_wakes_early_only_for_a_silent_worker_whose_item_has_shipped(self) -> None:
        self.assertIsNone(self.watch(20), "an open item's worker may be silent for longer")
        stalled = self.watch(91)
        self.assertIn("ended or stalled without a result", stalled)
        self.assertNotIn("has shipped", stalled)
        self.move("007.md", "done/007.md", push=False)
        self.assertIsNone(self.watch(20), "closed here but not pushed")
        self.git(self.repo, "push", "-q", "origin", "HEAD:main")
        self.assertIsNone(self.watch(10), "a foreground command may take this long")
        shipped = self.watch(20)
        self.assertIn("w2/007 has shipped (it is in done/", shipped)
        self.assertIn("only its result block is missing", shipped)
        self.assertIsNone(self.watch(20, "--idle", "30"), "an --idle that was given holds for a shipped item too")
        self.assertIn("inflight", self.mark(A), "the watch only reports")

    def test_watch_counts_a_park_as_shipped_only_when_this_worker_made_it(self) -> None:
        self.move("007.md", "blocked/007.md")
        self.assertIn("it is in blocked/", self.watch(20))
        self.run_guard("settle", session=A)
        self.run_guard("dispatch", "w2/007", session=A)  # its gate cleared: dispatched from blocked/
        self.assertIsNone(self.watch(20))
        self.move("blocked/007.md", "done/007.md")
        self.assertIn("it is in done/", self.watch(20))


class SharedTreeTest(RemoteFixture):
    """Sessions share one checkout: what was dirty before a worker started is not its leftover."""

    def setUp(self) -> None:
        super().setUp()
        self.write(".pm/w2/007.md", "a note\n")
        self.push("a note")
        self.pull()
        (self.repo / "teammate.txt").write_text("someone else's edit in progress\n")
        (self.repo / ".pm" / "w2" / "020.md").write_text("a teammate's filing, not committed\n")
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/007.md", session=A)

    def ship_007(self) -> None:
        self.git(self.repo, "mv", ".pm/w2/007.md", ".pm/w2/done/007.md")
        self.git(self.repo, "commit", "-q", "-m", "close w2/007")
        self.git(self.repo, "push", "-q", "origin", "HEAD:main")

    def outcome(self, item: str, session: str | None = A) -> dict:
        result = self.run_guard("outcome", "w2", item, session=session)
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def test_what_was_dirty_at_dispatch_does_not_fail_the_outcome(self) -> None:
        self.ship_007()
        verified = self.outcome("007")
        self.assertEqual((verified["ok"], verified["clean"], verified["leftover"]), (True, True, []))
        self.assertTrue(verified["mark_cleared"])
        # Checked again after the mark is settled, the same baseline still applies.
        self.assertTrue(self.outcome("007")["ok"])

    def test_the_stop_hook_sees_the_finish_despite_a_teammates_changes(self) -> None:
        self.ship_007()
        decision = self.stop(A)
        self.assertIn("The worker for w2/007.md is finished", decision["reason"])
        self.assertIn("the next pick is w2/020.md", decision["reason"])  # the unpushed filing is next
        # The hook dropped the in-flight mark; the baseline outlives it.
        self.assertTrue(self.outcome("007")["ok"])

    def test_what_appeared_during_the_run_is_a_leftover(self) -> None:
        self.ship_007()
        (self.repo / "scratch.txt").write_text("half-done work\n")
        result = self.outcome("007")
        self.assertEqual((result["ok"], result["clean"], result["leftover"]), (False, False, ["scratch.txt"]))
        self.assertEqual(self.stop(A), {})  # not finished: still inside the ship grace period

    def test_marking_the_same_worker_again_keeps_its_baseline(self) -> None:
        (self.repo / "scratch.txt").write_text("the worker's change in progress\n")
        self.run_guard("dispatch", "w2/007.md", session=A)  # the Stop hook asks for this when unsure
        self.ship_007()
        self.assertEqual(self.outcome("007")["leftover"], ["scratch.txt"])

    def test_the_same_item_spelled_without_md_keeps_its_baseline_too(self) -> None:
        # `board` and the Stop hook name a note `w2/007.md`; `outcome` and the skill say `w2/007`.
        (self.repo / "scratch.txt").write_text("the worker's change in progress\n")
        self.run_guard("dispatch", "w2/007", session=A)
        self.ship_007()
        self.assertEqual(self.outcome("007")["leftover"], ["scratch.txt"])

    def test_a_file_added_to_a_directory_that_was_already_untracked_is_a_leftover(self) -> None:
        (self.repo / "drafts").mkdir()
        (self.repo / "drafts" / "teammate.md").write_text("untracked before the worker started\n")
        self.run_guard("dispatch", "w2/001", session=A)  # a new worker: a new baseline
        (self.repo / "drafts" / "worker.md").write_text("left behind\n")
        result = self.outcome("001")
        self.assertEqual((result["leftover"], result["leftover_count"]), (["drafts/worker.md"], 1))

    def test_a_renamed_or_oddly_named_path_is_reported_as_it_is_on_disk(self) -> None:
        self.ship_007()
        self.git(self.repo, "mv", ".pm/w2/done/007.md", ".pm/w2/done/007 renamed.md")
        (self.repo / "笔记.md").write_text("a name git would quote\n")
        result = self.outcome("007")
        self.assertEqual(result["leftover"], [".pm/w2/done/007 renamed.md", "笔记.md"])

    def test_without_a_dispatch_every_uncommitted_path_counts(self) -> None:
        self.ship_007()
        result = self.outcome("007", session=None)  # Codex: no session, no baseline
        self.assertFalse(result["clean"])
        self.assertEqual(result["leftover"], [".pm/w2/020.md", "teammate.txt"])
        self.assertFalse(self.outcome("001")["clean"])  # a baseline belongs to the item it was taken for

    def test_non_claude_harness_tracks_baseline_via_session_flag_and_env(self) -> None:
        # --session <id> lets non-Claude harnesses track pre-dispatch dirty files
        # without requiring CLAUDE_CODE_SESSION_ID or a Stop hook.
        started = self.run_guard("--session", "agy-run-1", "start", "w2", session=None)
        self.assertEqual(started.returncode, 0, started.stderr)
        self.assertIn("no Stop hook outside Claude Code", started.stdout)
        self.assertEqual(self.run_guard("--session", "agy-run-1", "dispatch", "w2/007.md", session=None).returncode, 0)
        self.ship_007()
        out = self.run_guard("--session", "agy-run-1", "outcome", "w2", "007", session=None)
        self.assertEqual(out.returncode, 0, out.stderr)
        verified = json.loads(out.stdout)
        self.assertEqual((verified["ok"], verified["clean"], verified["leftover"], verified["mark_cleared"]), (True, True, [], True))
        ended = self.run_guard("--session", "agy-run-1", "end", session=None)
        self.assertIn("cleared", ended.stdout)

        # LOOPX_SESSION_ID works the same way when set in the environment.
        self.extra_env = {"LOOPX_SESSION_ID": "agy-env-2"}
        self.addCleanup(lambda: delattr(self, "extra_env"))
        self.assertIn("no Stop hook outside Claude Code", self.run_guard("start", "w2", session=None).stdout)
        self.assertEqual(self.run_guard("dispatch", "w2/001", session=None).returncode, 0)
        self.assertEqual(self.outcome("001", session=None)["leftover"], [])
        self.assertIn("cleared", self.run_guard("end", session=None).stdout)

        # --session <id> works after the subcommand (and as --session=<id>) too.
        after_start = self.run_guard("start", "w2", "--session", "agy-after-3", session=None)
        self.assertEqual(after_start.returncode, 0, after_start.stderr)
        self.assertIn("no Stop hook outside Claude Code", after_start.stdout)
        self.assertEqual(self.run_guard("dispatch", "w2/001", "--session=agy-after-3", session=None).returncode, 0)
        after_out = self.run_guard("outcome", "w2", "001", "--session", "agy-after-3", session=None)
        self.assertEqual(after_out.returncode, 0, after_out.stderr)
        self.assertEqual(json.loads(after_out.stdout)["leftover"], [])
        self.assertIn("cleared", self.run_guard("end", "--session", "agy-after-3", session=None).stdout)

        # ANTIGRAVITY_CONVERSATION_ID is picked up automatically outside Claude Code,
        # while LOOPX_SESSION_ID and --session take precedence over it.
        self.extra_env = {"ANTIGRAVITY_CONVERSATION_ID": "agy-conv-4"}
        self.assertIn("no Stop hook outside Claude Code", self.run_guard("start", "w2", session=None).stdout)
        self.assertEqual(self.run_guard("dispatch", "w2/001", session=None).returncode, 0)
        self.assertEqual(self.outcome("001", session=None)["leftover"], [])
        self.assertIn("cleared", self.run_guard("end", session=None).stdout)

        # Unsafe --session values are rejected before touching state (in any position).
        bad = self.run_guard("--session", "../escape", "start", "w2", session=None)
        self.assertEqual(bad.returncode, 2)
        bad_after = self.run_guard("start", "w2", "--session", "../escape", session=None)
        self.assertEqual(bad_after.returncode, 2)
        bad_eq = self.run_guard("start", "w2", "--session=../escape", session=None)
        self.assertEqual(bad_eq.returncode, 2)

    def commit(self, message: str) -> str:
        """An empty commit made in the loop's checkout, not pushed."""
        self.git(self.repo, "commit", "-q", "--allow-empty", "-m", message)
        return self.git(self.repo, "rev-parse", "HEAD").strip()

    def test_a_worker_that_left_commits_and_no_result_block_still_returns_its_decisions(self) -> None:
        self.commit(
            "feat(cli): list buckets (w2/007)\n\nWhat it does.\n\n"
            "Decision: the listing shows system buckets. Instead of: only the user's\n"
            "own. Change it: the ListBuckets route\n"
            "- Decision: --json prints one object. Instead of: a list. Change it: list.go\n"
            "Co-Authored-By: Someone <someone@example.com>"
        )
        self.commit("docs(pm): close w2/020\n\nDecision: a teammate's, committed in this checkout")
        # Another loop's push, which this worker's rebase brings in.
        self.git(self.other, "commit", "-q", "--allow-empty", "-m", "feat: other\n\nDecision: another clone's")
        self.git(self.other, "push", "-q", "origin", "HEAD:main")
        self.pull()
        self.git(self.repo, "push", "-q", "origin", "HEAD:main")
        self.commit("fix(cli): a limit\n\nDecision: 50 a page. Instead of: 100. Change it: --limit")
        expected = [
            "the listing shows system buckets. Instead of: only the user's own. Change it: the ListBuckets route",
            "--json prints one object. Instead of: a list. Change it: list.go",
            "50 a page. Instead of: 100. Change it: --limit",
        ]
        result = self.outcome("007")
        self.assertEqual((result["ok"], result["pushed"], result["decisions"]), (False, False, expected))
        # The fresh worker that takes over is dispatched with no `settle`: the item's outcome is still the whole one.
        self.run_guard("dispatch", "w2/007", session=A)
        self.ship_007()
        result = self.outcome("007")
        self.assertEqual((result["ok"], result["decisions"]), (True, expected))
        self.assertEqual(self.outcome("001")["decisions"], [])  # they belong to the item that was dispatched

    def test_outcome_reads_the_decisions_of_listed_commits_without_a_dispatch(self) -> None:
        sha = self.commit("fix(ci): retry\n\nDecision: three tries. Instead of: one. Change it: retry.sh\n\nDecision: -")
        self.git(self.repo, "push", "-q", "origin", "HEAD:main")
        listed = json.loads(self.run_guard("outcome", "w2", "ci:test-backend", sha[:9]).stdout)
        self.assertEqual(listed["decisions"], ["three tries. Instead of: one. Change it: retry.sh"])
        self.assertEqual(self.outcome("007", session=None)["decisions"], [])

    def test_a_mark_and_commits_from_before_decision_lines_still_verify(self) -> None:
        path = self.repo / ".git" / "loopx" / f"{A}.json"
        mark = self.mark(A)
        del mark["baseline"]["head"]  # as an older guard wrote it
        path.write_text(json.dumps(mark))
        self.ship_007()
        result = self.outcome("007")
        self.assertEqual((result["ok"], result["mark_cleared"], result["decisions"]), (True, True, []))
        self.assertLessEqual(
            {"item", "ok", "where", "open_here", "open_paths", "fetched", "pushed", "clean", "leftover",
             "leftover_count", "missing_commits", "broken_links", "head", "mark_cleared"},
            set(result),
        )

    def test_an_item_that_exists_only_in_this_checkout_is_still_open(self) -> None:
        # Filed here by a teammate and never committed: origin/main has no trace of it.
        self.ship_007()
        self.run_guard("dispatch", "w2/020.md", session=A)
        result = self.outcome("020")
        self.assertEqual((result["where"], result["open_here"], result["ok"]), ("absent", True, False))
        (self.repo / ".pm" / "w2" / "020.md").unlink()  # dropped as invalid: nothing to ship
        self.assertTrue(self.outcome("020")["ok"])


ROUTINES = """# w2 routines

Budget: 2 runs/day

| name | command | every | when | paths |
| --- | --- | --- | --- | --- |
| cli-dead-code | `/rt-remove-dead-code go` | 24h | changed | cli |
| dashboard-flaky | `/rt-prune-useless-tests dashboard` | 3d | changed | dashboard |
"""


class RoutineTest(RemoteFixture):
    """Routine scheduling reads origin/main and keeps its state in .git/loopx/."""

    def setUp(self) -> None:
        super().setUp()
        self.write("cli/app.py", "print(1)\n")
        self.write("dashboard/app.ts", "1\n")
        self.write(".pm/w2/routine/README.md", ROUTINES)
        self.push("routines")

    def due(self) -> dict:
        result = self.run_guard("routine-due", "w2")
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def done(self, name: str, result: str):
        return self.run_guard("routine-done", "w2", name, result)

    def state(self) -> dict:
        return json.loads((self.repo / ".git" / "loopx" / "routine-w2.state").read_text())

    def save(self, state: dict) -> None:
        (self.repo / ".git" / "loopx" / "routine-w2.state").write_text(json.dumps(state))

    def fetch(self) -> None:
        self.git(self.repo, "fetch", "-q", "origin", "main")

    def schedule(self, table: str, budget: str = "") -> None:
        header = "| name | command | every | when | paths |\n| --- | --- | --- | --- | --- |\n"
        self.write(".pm/w2/routine/README.md", budget + header + table)
        self.push("schedule")
        self.fetch()

    def test_never_run_routines_are_due_in_list_order(self) -> None:
        self.fetch()
        self.assertEqual(self.due()["due"], {
            "name": "cli-dead-code", "command": "/rt-remove-dead-code go",
            "when": "changed", "paths": ["cli"], "interval_hours": 24.0,
        })
        self.done("cli-dead-code", "empty")
        self.assertEqual(self.due()["due"]["name"], "dashboard-flaky")

    def test_any_command_is_a_routine(self) -> None:
        self.schedule(
            "| links | bash scripts/docs-links-validate.sh | 1d | | |\n"
            "| triage | Read open CI failures and file each as an inbox note | 2d | always | |\n"
            "| simplify | `/simplify` | 1w | changed | |\n"
        )
        reply = self.due()
        self.assertEqual(reply["problems"], [])
        self.assertEqual(reply["due"]["command"], "bash scripts/docs-links-validate.sh")
        self.assertEqual(reply["due"]["when"], "always")
        self.done("links", "empty")
        self.assertEqual(self.due()["due"]["command"], "Read open CI failures and file each as an inbox note")

    def test_a_ran_routine_waits_for_its_interval_and_a_path_change(self) -> None:
        self.fetch()
        self.done("cli-dead-code", "found")
        self.done("dashboard-flaky", "found")
        self.assertIsNone(self.due()["due"])
        # Interval elapsed, but cli/ has not changed: still not due.
        state = self.state()
        for entry in state["routines"].values():
            entry["last_run"] -= 4 * 86400
        state["runs"] = []
        self.save(state)
        reply = self.due()
        self.assertIsNone(reply["due"])
        self.assertIn("no change since", reply["reason"])
        # A commit outside cli/ does not count; one inside does.
        self.write("mobile/app.ts", "1\n")
        self.push("mobile change")
        self.fetch()
        self.assertIsNone(self.due()["due"])
        self.write("cli/app.py", "print(2)\n")
        self.push("cli change")
        self.fetch()
        self.assertEqual(self.due()["due"]["name"], "cli-dead-code")

    def test_a_changed_row_without_paths_waits_for_any_commit(self) -> None:
        self.schedule("| any | /simplify | 1m | changed | |\n")
        self.done("any", "found")
        state = self.state()
        state["routines"]["any"]["last_run"] -= 120
        self.save(state)
        self.assertIsNone(self.due()["due"])
        self.write("mobile/app.ts", "2\n")
        self.push("any change")
        self.fetch()
        self.assertEqual(self.due()["due"]["name"], "any")

    def test_empty_runs_double_the_interval_and_a_find_resets_it(self) -> None:
        self.fetch()
        key = "cli-dead-code"
        self.done(key, "empty")
        self.assertEqual(self.state()["routines"][key]["interval"], 2 * 86400)
        self.done(key, "empty")
        self.assertEqual(self.state()["routines"][key]["interval"], 4 * 86400)
        self.assertEqual(self.state()["routines"][key]["empty_runs"], 2)
        for _ in range(6):
            self.done(key, "empty")
        self.assertEqual(self.state()["routines"][key]["interval"], 14 * 86400)  # capped
        self.done(key, "found")
        self.assertEqual(self.state()["routines"][key]["interval"], 86400)
        self.assertEqual(self.state()["routines"][key]["empty_runs"], 0)

    def test_the_daily_budget_stops_further_runs(self) -> None:
        self.fetch()
        self.done("cli-dead-code", "found")
        self.done("dashboard-flaky", "found")
        state = self.state()
        for entry in state["routines"].values():
            entry["last_run"] -= 4 * 86400
            entry["last_sha"] = ""
        self.save(state)
        reply = self.due()
        self.assertIsNone(reply["due"])
        self.assertIn("budget of 2", reply["reason"])

    def test_wait_exits_5_for_a_due_routine_and_board_work_comes_first(self) -> None:
        result = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(result.returncode, 5, result.stdout + result.stderr)
        self.assertIn("cli-dead-code (/rt-remove-dead-code go)", result.stdout)
        self.assertNotIn("since", self.listener())
        self.write(".pm/w2/011.md", "note\n")
        self.push("board work")
        result = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def test_wait_idles_once_every_routine_is_waiting(self) -> None:
        self.fetch()
        self.done("cli-dead-code", "found")
        self.done("dashboard-flaky", "found")
        result = self.run_guard("wait", "w2", *FAST, "--chunk", "0.2")
        self.assertEqual(result.returncode, 10, result.stdout + result.stderr)

    def test_bad_rows_are_reported_and_skipped(self) -> None:
        self.schedule(
            "| Bad_Name | /x | 24h | | |\n"
            "| often | /x | often | | |\n"
            "| nocmd |  | 1d | | |\n"
            "| gone | /x | 1d | changed | nowhere |\n"
            "| escape | /x | 1d | changed | ../etc |\n"
            "| short | /x |\n"
            "| twice | /x | 1d | | |\n"
            "| twice | /y | 1d | | |\n"
        )
        reply = self.due()
        problems = " ".join(reply["problems"])
        self.assertIn("'Bad_Name' is not a routine name", problems)
        self.assertIn("'often' is not an interval", problems)
        self.assertIn("nocmd: no command", problems)
        self.assertIn("gone: no nowhere on origin/main", problems)
        self.assertIn("escape: paths must be repository-relative", problems)
        self.assertIn("'short': a row needs name, command, and every", problems)
        self.assertIn("twice: listed twice", problems)
        self.assertEqual(reply["due"]["name"], "twice")  # the first copy still runs

    def test_no_routine_list_means_nothing_due(self) -> None:
        self.git(self.other, "rm", "-q", "-r", ".pm/w2/routine")
        self.git(self.other, "commit", "-q", "-m", "no routines")
        self.git(self.other, "push", "-q", "origin", "HEAD:main")
        self.fetch()
        self.assertEqual(self.due(), {"due": None, "reason": "no routine list", "problems": [], "next_in": None})

    def test_always_rows_run_on_a_fixed_cadence_without_a_change_gate(self) -> None:
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 30m | always | cli |\n", budget="Budget: 48 runs/day\n\n")
        self.assertEqual(self.due()["due"], {
            "name": "cli-qa", "command": "/qa-find-bugs-cli w2",
            "when": "always", "paths": ["cli"], "interval_hours": 0.5,
        })
        for _ in range(3):  # empty runs never back off
            self.done("cli-qa", "empty")
            self.assertEqual(self.state()["routines"]["cli-qa"]["interval"], 1800)
        self.assertIsNone(self.due()["due"])  # ran just now
        state = self.state()
        state["routines"]["cli-qa"]["last_run"] -= 1801
        self.save(state)
        # Nothing under cli/ changed since the last run, yet it is due again.
        self.assertEqual(self.due()["due"]["name"], "cli-qa")

    def test_a_row_without_when_runs_on_its_schedule(self) -> None:
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 30m |\n")
        self.assertEqual(self.due()["due"]["when"], "always")
        self.done("cli-qa", "empty")
        reply = self.due()
        self.assertIsNone(reply["due"])
        self.assertAlmostEqual(reply["next_in"], 1800, delta=60)
        self.assertEqual(self.state()["routines"]["cli-qa"]["interval"], 1800)  # no backoff

    def test_wait_wakes_on_the_routine_schedule_not_the_backed_off_poll(self) -> None:
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 0.03m | always |\n")  # due 1.8 s after a run
        self.done("cli-qa", "empty")
        started = time.time()
        # The board poll alone would not look again for 20 s.
        result = self.run_guard("wait", "w2", "--min", "20", "--max", "20", "--give-up", "60")
        self.assertEqual(result.returncode, 5, result.stdout + result.stderr)
        self.assertLess(time.time() - started, 10)

    def test_a_scheduled_routine_outlasts_the_idle_limit(self) -> None:
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 0.03m | always |\n")
        self.done("cli-qa", "empty")
        result = self.run_guard("wait", "w2", "--min", "20", "--max", "20", "--give-up", "0.1")
        self.assertEqual(result.returncode, 5, result.stdout + result.stderr)

    def test_no_routines_leaves_them_out_of_board_and_wait(self) -> None:
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 30m | always |\n")
        for flag in ("--no-routines", "--no-listen"):
            self.run_guard("start", "w2", flag, session=A)
            facts = self.board(A)
            self.assertIsNone(facts["next"], flag)
            self.assertEqual(facts["routine"], {"due": None, "next_in": None})
            self.assertEqual(facts["limits"], {"from": None, "routines": False, "left_out": {"open": 0, "blocked": 0}})
            # Neither a due routine nor one on schedule holds the idle limit off.
            for _ in range(2):
                idle = self.run_guard("wait", "w2", *FAST, "--give-up", "0.2", session=A)
                self.assertEqual(idle.returncode, 3, idle.stdout + idle.stderr)
                self.done("cli-qa", "empty")
            (self.repo / ".git" / "loopx" / "routine-w2.state").unlink()
        self.assertEqual(self.due()["due"]["name"], "cli-qa")  # /pm routine still sees the schedule
        self.run_guard("start", "w2", session=A)
        facts = self.board(A)
        self.assertEqual(facts["next"], "routine:cli-qa")
        self.assertNotIn("limits", facts)

    def test_from_alone_keeps_the_routines(self) -> None:
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 30m | always |\n")
        self.run_guard("start", "w2", "--from", "500", session=A)
        self.assertEqual(self.board(A)["next"], "routine:cli-qa")
        self.assertEqual(self.run_guard("wait", "w2", *FAST, session=A).returncode, 5)

    def test_board_work_wins_over_a_due_routine(self) -> None:
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 30m | always |\n")
        self.assertIsNotNone(self.due()["due"])
        self.write(".pm/w2/m9/README.md", "milestone\n")
        self.push("board work")
        result = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        self.assertIn("next pick w2/m9", result.stdout)

    def test_a_spent_budget_says_when_it_frees_up(self) -> None:
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 1m |\n", budget="Budget: 1 runs/day\n\n")
        self.done("cli-qa", "found")
        reply = self.due()
        self.assertIn("budget of 1", reply["reason"])
        self.assertAlmostEqual(reply["next_in"], 86400, delta=60)

    def test_a_zero_budget_spends_no_runs_and_never_frees_up(self) -> None:
        # Budget: 0 pauses every routine by configuration, with no run ever
        # recorded: the reply still answers, and nothing ages out to free it.
        self.schedule("| cli-qa | /qa-find-bugs-cli w2 | 1m |\n", budget="Budget: 0 runs/day\n\n")
        reply = self.due()
        self.assertIsNone(reply["due"])
        self.assertIn("budget of 0", reply["reason"])
        self.assertIsNone(reply["next_in"])

    def test_rejects_an_unknown_when(self) -> None:
        self.schedule("| cli-dead-code | /rt-remove-dead-code go | 1d | sometimes |\n")
        self.assertIn("when must be changed or always", " ".join(self.due()["problems"]))

    def test_three_failed_runs_drop_a_routine_to_one_try_a_day(self) -> None:
        self.schedule("| cli-qa | `/qa-find-bugs-cli w2` | 30m | always | cli |\n", budget="Budget: 48 runs/day\n\n")
        for count in (1, 2):
            out = self.done("cli-qa", "failed").stdout
            self.assertNotIn("/pm add", out)
            entry = self.state()["routines"]["cli-qa"]
            self.assertEqual((entry["failures"], entry["interval"]), (count, 1800))  # still on its cadence
        third = self.done("cli-qa", "failed").stdout
        self.assertIn("failed 3 runs in a row", third)
        self.assertIn("/pm add", third)  # one note, when the pause starts
        self.assertEqual(self.state()["routines"]["cli-qa"]["interval"], 86400)
        reply = self.due()
        self.assertIsNone(reply["due"])
        self.assertAlmostEqual(reply["next_in"], 86400, delta=60)
        self.assertNotIn("/pm add", self.done("cli-qa", "failed").stdout)  # not a note per failure
        # A day later it is tried again, and one good run restores the schedule.
        state = self.state()
        state["routines"]["cli-qa"]["last_run"] -= 86401
        self.save(state)
        self.assertEqual(self.due()["due"]["name"], "cli-qa")
        self.done("cli-qa", "empty")
        entry = self.state()["routines"]["cli-qa"]
        self.assertEqual((entry["failures"], entry["interval"]), (0, 1800))

    def test_a_failed_run_does_not_move_a_changed_rows_gate(self) -> None:
        self.fetch()
        self.done("cli-dead-code", "found")
        entry = self.state()["routines"]["cli-dead-code"]
        self.write("cli/app.py", "print(2)\n")
        self.push("cli change")
        self.fetch()
        self.done("cli-dead-code", "failed")  # it never looked at the new commit
        after = self.state()["routines"]["cli-dead-code"]
        self.assertEqual(after["last_sha"], entry["last_sha"])
        self.assertEqual(after["interval"], entry["interval"])  # no backoff either

    def test_recording_a_routine_run_clears_its_inflight_mark(self) -> None:
        self.fetch()
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "routine:cli-dead-code", session=A)
        self.run_guard("routine-done", "w2", "cli-dead-code", "empty", session=A)
        self.assertNotIn("inflight", self.mark(A))

    def test_routine_done_rejects_unlisted_or_malformed_runs(self) -> None:
        self.fetch()
        self.assertEqual(self.done("not-listed", "found").returncode, 2)
        self.assertEqual(self.done("cli-dead-code", "maybe").returncode, 2)
        self.assertEqual(self.done("../x", "found").returncode, 2)
        self.assertEqual(self.run_guard("routine-done", "w2", "rt-remove-dead-code", "go", "found").returncode, 2)


class BoardTest(RemoteFixture):
    """`board` hands the orchestrator the facts for a pick in one call."""

    def setUp(self) -> None:
        super().setUp()
        self.write(".pm/w2/m4/README.md", "milestone\n")
        self.write(".pm/w2/m7/README.md", "milestone\n")
        self.write(".pm/w2/m7/t001.md", task_text("w2/m7/t001.md", depends_on=["w2/m4"]))
        self.write(".pm/w2/010.md", "note\n")
        self.write(".pm/w2/blocked/113.md", "blocked: needs an upstream release\n")
        self.write(".pm/w2/blocked/m3/README.md", "blocked milestone\n")
        self.push("board")
        self.pull()

    def test_from_leaves_out_every_kind_of_item_below_it_and_counts_them(self) -> None:
        self.run_guard("start", "w2", "--from", "10", session=A)
        facts = self.board(A)
        self.assertEqual((facts["ready"], facts["waiting"], facts["next"]), (["010.md"], {}, "w2/010.md"))
        self.assertEqual(facts["blocked"], {"ready": [], "review": ["113.md"], "unchanged": 0})
        self.assertEqual(facts["limits"], {"from": 10, "routines": True, "left_out": {"open": 2, "blocked": 1}})
        # A parked item left out was not reviewed: a run that takes it still has it to review.
        self.assertEqual(self.board(A)["blocked"], {"ready": [], "review": [], "unchanged": 1})
        everything = self.board(B)
        self.assertEqual(everything["blocked"], {"ready": [], "review": ["m3"], "unchanged": 1})
        self.assertEqual(everything["next"], "w2/m4")
        self.assertNotIn("limits", everything)

    def test_limits_apply_to_their_own_workstream_only(self) -> None:
        (self.repo / ".pm" / "w5").mkdir()
        self.run_guard("start", "w5", "--from", "500", session=A)
        self.assertEqual(self.mark(A)["from"], 500)
        self.assertEqual(self.board(A)["ready"], ["m4", "010.md"])

    def test_lists_ready_and_waiting_items_and_the_default_next(self) -> None:
        facts = self.board()
        self.assertEqual(facts["ready"], ["m4", "010.md"])
        self.assertEqual(facts["waiting"], {"m7": ["w2/m4"]})
        self.assertEqual(facts["next"], "w2/m4")
        self.assertEqual(facts["ci"]["checked"], False)  # nothing pushed by this loop yet

    def test_blocked_items_are_listed_once_then_only_when_they_change(self) -> None:
        self.assertEqual(self.board()["blocked"], {"ready": [], "review": ["113.md", "m3"], "unchanged": 0})
        self.assertEqual(self.board()["blocked"], {"ready": [], "review": [], "unchanged": 2})
        self.write(".pm/w2/blocked/113.md", "blocked: the release shipped, unblock condition holds\n")
        self.push("the owner updates a blocker")
        self.pull()
        self.assertEqual(self.board()["blocked"], {"ready": [], "review": ["113.md"], "unchanged": 1})
        self.run_guard("start", "w2")  # a new run reviews every blocked item once
        self.assertEqual(self.board()["blocked"]["review"], ["113.md", "m3"])

    def test_blocked_items_are_listed_again_once_a_day(self) -> None:
        self.assertEqual(self.board()["blocked"]["review"], ["113.md", "m3"])
        state = self.repo / ".git" / "loopx" / "board-w2.state"
        for age, review in ((23 * 3600, []), (24 * 3600, ["113.md", "m3"]), (0, [])):
            facts = json.loads(state.read_text())
            facts["listed_at"] -= age
            state.write_text(json.dumps(facts))
            self.assertEqual(self.board()["blocked"]["review"], review, age)

    def test_a_due_routine_is_next_only_when_nothing_is_ready(self) -> None:
        self.write(".pm/w2/routine/README.md", "| name | command | every |\n| --- | --- | --- |\n| cli-qa | `/qa-find-bugs-cli w2` | 30m |\n")
        self.push("a routine")
        self.pull()
        facts = self.board()
        self.assertEqual(facts["next"], "w2/m4")  # board work first
        self.assertEqual(facts["routine"]["due"]["name"], "cli-qa")
        for path in (".pm/w2/m4", ".pm/w2/m7", ".pm/w2/010.md"):
            self.git(self.other, "rm", "-q", "-r", path)
        self.push("drain the board")
        self.pull()
        self.assertEqual(self.board()["next"], "routine:cli-qa")
        self.run_guard("routine-done", "w2", "cli-qa", "empty")
        self.assertIsNone(self.board()["next"])  # nothing to do: listen


FAKE_GH = """#!/usr/bin/env python3
import json, os, pathlib, sys
args = sys.argv[1:]
here = pathlib.Path(os.environ["FAKE_GH_DIR"])
here.joinpath("calls").open("a").write(" ".join(args).replace("\\n", " ") + "\\n")
if here.joinpath("token-refused").exists() and os.environ.get("GH_TOKEN"):
    sys.stderr.write("HTTP 401: Bad credentials (https://api.github.com/graphql)\\n")
    sys.exit(1)
runs = here / "runs.json"
if not runs.exists():
    sys.stderr.write("HTTP 502: Bad Gateway\\n")
    sys.exit(1)
listed = json.loads(runs.read_text())  # newest first
if args[0] == "run":
    sys.stdout.write(json.dumps(listed[: int(args[args.index("--limit") + 1])]))
    sys.exit(0)
# A workflow's own history, which may reach further back, a page at a time, each run with its jobs.
if (here / "no-history").exists():
    sys.exit(1)
fields = dict(a.split("=", 1) for a in args if "=" in a)
workflow = next(r["workflowName"] for r in listed if r["url"] == fields["url"])
history = here / "history.json"
known = [r for r in json.loads((history if history.exists() else runs).read_text()) if r["workflowName"] == workflow]
page, start = int(os.environ.get("FAKE_GH_PAGE", 100)), int(fields.get("after", 0))
def node(run):
    jobs = [{"name": name, "conclusion": verdict.upper() or None} for name, verdict in run["jobs"].items()]
    suite = {"status": run["status"].upper(), "conclusion": run["conclusion"].upper() or None, "commit": {"oid": run["headSha"]}}
    suite |= {"branch": {"name": run["headBranch"]}, "checkRuns": {"nodes": jobs}}
    return {k: run[k] for k in ("databaseId", "event", "createdAt", "url")} | {"checkSuite": suite}
found = {"nodes": [node(r) for r in known[start : start + page]]}
found["pageInfo"] = {"endCursor": str(start + page), "hasNextPage": start + page < len(known)}
sys.stdout.write(json.dumps({"data": {"resource": {"workflow": {"runs": found}}}}))
"""


# The guard as a subprocess, with the listener's five-minute CI poll cut to a moment.
CI_POLLED_OFTEN = """import importlib.util, pathlib, sys
path = sys.argv.pop(1)
sys.path.insert(0, str(pathlib.Path(path).parent))
spec = importlib.util.spec_from_file_location("guard", path)
guard = importlib.util.module_from_spec(spec)
sys.modules["guard"] = guard
spec.loader.exec_module(guard)
guard.CI_WATCH_PAUSE = 0.05
guard.main()
"""


class CITest(RemoteFixture):
    """The loop reads CI for its own pushes, through `gh`, and only reports red they may have caused."""

    def setUp(self) -> None:
        super().setUp()
        self.fake_gh(FAKE_GH)
        self.theirs = self.git(self.repo, "rev-parse", "HEAD").strip()  # someone else's commit
        self.ours = self.local_commit("cli/app.py", "print(1)\n")
        self.clock = 0

    def run_on(
        self, workflow: str, sha: str, conclusion: str | None, event: str = "push", branch: str = "main", **jobs: str
    ) -> dict:
        """A run of WORKFLOW. JOBS are its jobs' conclusions; `unit` alone, with the run's own, when none is given."""
        self.clock += 1
        if not jobs and conclusion != "cancelled":  # cancelled in the queue, it never started a job
            jobs = {"unit": conclusion or ""}
        return {
            "jobs": {"gate": "success", **jobs} if jobs else {},
            "databaseId": 1000 + self.clock, "workflowName": workflow, "headSha": sha, "headBranch": branch, "event": event,
            "status": "completed" if conclusion else "in_progress", "conclusion": conclusion or "",
            "createdAt": f"2026-11-14T10:{self.clock:02d}:00Z", "url": f"https://example.invalid/runs/{1000 + self.clock}",
        }

    def batched_on(self, workflow: str, sha: str) -> dict:
        """A run suite_due.py batched: it concludes success and skips every job but its gate."""
        return self.run_on(workflow, sha, "success", unit="skipped")

    def gh_says(self, *runs: dict) -> None:
        (self.gh_dir / "runs.json").write_text(json.dumps(list(reversed(runs))))  # gh lists newest first

    def gh_history(self, *runs: dict) -> None:
        """What the workflow's own history answers: runs older than the repository-wide listing reaches."""
        (self.gh_dir / "history.json").write_text(json.dumps(list(reversed(runs))))

    def pushed(self, *shas: str) -> None:
        result = json.loads(self.run_guard("outcome", "w2", "routine:cli-qa", *shas).stdout)
        self.assertTrue(result["ok"], result)

    def ci(self) -> dict:
        return json.loads(self.run_guard("board", "w2").stdout)["ci"]

    def test_gh_is_not_called_until_the_loop_has_pushed_something(self) -> None:
        self.gh_says(self.run_on("test (backend)", self.ours, "failure"))
        ci = self.ci()
        self.assertEqual((ci["checked"], ci["own_failures"]), (False, []))
        self.assertEqual(self.gh_calls(), 0)

    def test_a_workflow_our_push_turned_red_is_reported_once(self) -> None:
        self.pushed(self.ours)
        self.gh_says(self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", self.ours, "failure"))
        facts = json.loads(self.run_guard("board", "w2").stdout)
        failure = facts["ci"]["own_failures"][0]
        self.assertEqual((failure["workflow"], failure["label"], failure["attempt"]), ("test (backend)", "ci:test-backend", 1))
        self.assertEqual(failure["since"], self.ours[:9])
        self.assertEqual(failure["range"], f"{self.theirs[:9]}..{self.ours[:9]}")
        self.assertEqual((failure["pushes"], failure["ours"]), ([self.ours[:9]], [self.ours[:9]]))  # nobody else's
        self.assertEqual(facts["next"], "ci:test-backend")  # ahead of any board item
        again = self.ci()
        self.assertEqual(again["own_failures"], [])  # reported once
        self.assertEqual(again["still_red"], ["test (backend)"])  # but not forgotten

    def test_red_that_started_on_someone_elses_commit_is_not_ours(self) -> None:
        self.pushed(self.ours)
        self.gh_says(self.run_on("test (backend)", self.theirs, "failure"), self.run_on("test (backend)", self.ours, "failure"))
        ci = self.ci()
        self.assertTrue(ci["checked"])
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], []))

    def assert_ours_in_range(self, untested: dict) -> None:
        """P passes, X is ours and tests nothing, Z is another loop's and fails: ours is told, once, with the range."""
        self.pushed(self.ours)
        passed, red = "a" * 40, "f" * 40
        failed = self.run_on("test (backend)", red, "failure")
        self.gh_says(self.run_on("test (backend)", passed, "success") | {"createdAt": "2026-11-14T09:00:00Z"}, untested, failed)
        woke = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(woke.returncode, 6, woke.stdout + woke.stderr)
        self.assertIn(f"{passed[:9]}..{red[:9]}", woke.stdout)
        facts = json.loads(self.run_guard("board", "w2").stdout)
        self.assertEqual(facts["next"], "ci:test-backend")
        failure = facts["ci"]["own_failures"][0]
        self.assertEqual((failure["since"], failure["range"]), (red[:9], f"{passed[:9]}..{red[:9]}"))
        self.assertEqual((failure["pushes"], failure["ours"]), ([self.ours[:9], red[:9]], [self.ours[:9]]))
        self.assertEqual((failure["url"], failure["attempt"]), (failed["url"], 1))
        again = self.ci()
        self.assertEqual((again["own_failures"], again["still_red"]), ([], ["test (backend)"]))

    def test_a_push_whose_run_was_batched_is_told_of_the_next_failure(self) -> None:
        self.assert_ours_in_range(self.batched_on("test (backend)", self.ours))

    def test_a_push_whose_run_was_cancelled_is_told_of_the_next_failure(self) -> None:
        self.assert_ours_in_range(self.run_on("test (backend)", self.ours, "cancelled"))

    def test_the_push_that_failed_is_told_of_the_untested_ones_before_it(self) -> None:
        self.pushed(self.ours)
        batched = [self.run_on("test (backend)", self.theirs, "success"), self.batched_on("test (backend)", "a" * 40)]
        self.gh_says(*batched, self.run_on("test (backend)", "b" * 40, "cancelled"), self.run_on("test (backend)", self.ours, "failure"))
        failure = self.ci()["own_failures"][0]
        self.assertEqual(failure["range"], f"{self.theirs[:9]}..{self.ours[:9]}")
        self.assertEqual((failure["pushes"], failure["ours"]), (["a" * 9, "b" * 9, self.ours[:9]], [self.ours[:9]]))

    def test_a_push_that_was_tested_or_still_runs_is_not_told_of_a_later_failure(self) -> None:
        self.pushed(self.ours)
        for conclusion in ("success", None):
            ours = self.run_on("test (backend)", self.ours, conclusion)
            self.gh_says(self.run_on("test (backend)", self.theirs, "success") | {"createdAt": "2026-11-14T09:00:00Z"},
                         ours, self.batched_on("test (backend)", "a" * 40), self.run_on("test (backend)", "f" * 40, "failure"))
            ci = self.ci()
            self.assertEqual((ci["checked"], ci["own_failures"], ci["still_red"]), (True, [], []), conclusion)

    def test_a_failed_fix_for_a_range_is_a_second_attempt(self) -> None:
        self.pushed(self.ours)
        history = [self.run_on("test (backend)", self.theirs, "success"), self.batched_on("test (backend)", self.ours),
                   self.run_on("test (backend)", "f" * 40, "failure")]
        self.gh_says(*history)
        first = self.ci()["own_failures"][0]
        fix = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(fix)
        self.gh_says(*history, self.run_on("test (backend)", fix, "failure"))
        second = self.ci()["own_failures"][0]
        self.assertEqual((first["attempt"], second["attempt"]), (1, 2))
        self.assertEqual((second["range"], second["pushes"]), (first["range"], first["pushes"]))

    def test_a_batched_success_after_a_failure_does_not_start_the_range_again(self) -> None:
        # Red at f, batched at e, red at ours: the suite was red before our push.
        self.pushed(self.ours)
        def red_batched_red(first: str, then: str) -> list[dict]:
            return [self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", first, "failure"),
                    self.batched_on("test (backend)", "e" * 40), self.run_on("test (backend)", then, "failure")]

        self.gh_says(*red_batched_red("f" * 40, self.ours))
        ci = self.ci()
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], []))
        # And the loop that broke it hears of it once, not on every call.
        broke = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(broke)
        self.gh_says(*red_batched_red(broke, "d" * 40))
        self.assertEqual([(f["since"], f["attempt"]) for f in self.ci()["own_failures"]], [(broke[:9], 1)])
        self.assertEqual(self.ci()["own_failures"], [])

    def test_the_last_tested_pass_can_be_older_than_the_listing(self) -> None:
        self.pushed(self.ours)
        older = [self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", "a" * 40, "cancelled")]
        listed = [self.batched_on("test (backend)", self.ours), self.run_on("test (backend)", "f" * 40, "failure")]
        self.gh_history(*older, *listed)
        self.gh_says(*listed)
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["range"], failure["pushes"]), (f"{self.theirs[:9]}..{'f' * 9}", ["a" * 9, self.ours[:9], "f" * 9]))

    def test_a_range_gh_cannot_read_is_said_and_asked_for_again(self) -> None:
        self.pushed(self.ours)
        self.gh_says(self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", self.ours, "failure"))
        (self.gh_dir / "no-history").touch()
        ci = self.ci()
        self.assertEqual((ci["checked"], ci["own_failures"]), (True, []))
        self.assertIn("test (backend)", ci["reason"])
        (self.gh_dir / "no-history").unlink()
        ci = self.ci()
        self.assertEqual((len(ci["own_failures"]), "reason" in ci), (1, False))

    def test_an_entry_an_older_guard_verified_is_reported_without_a_range(self) -> None:
        self.pushed(self.ours)
        state = self.repo / ".git" / "loopx" / "ci-w2.state"
        recorded = json.loads(state.read_text())
        recorded["owned"] = {"pg operand": {"since": self.ours, "reported": [], "at": time.time(), "verified": True}}
        state.write_text(json.dumps(recorded))
        self.gh_says(self.run_on("pg operand", self.ours, "failure"))
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["since"], failure["range"], failure["pushes"]), (self.ours[:9], None, [self.ours[:9]]))

    def test_a_streak_that_began_before_the_listing_is_not_ours(self) -> None:
        # A rarely run workflow: its earlier red runs fall outside the newest-runs listing.
        self.pushed(self.ours)
        earlier = [self.run_on("pg operand", self.theirs, "failure"), self.run_on("pg operand", "f" * 40, "failure")]
        ours = self.run_on("pg operand", self.ours, "failure")
        self.gh_history(*earlier, ours)
        self.gh_says(ours)
        ci = self.ci()
        self.assertTrue(ci["checked"])
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], []))
        self.assertEqual(self.gh_calls("graphql"), 1)

    def test_the_history_stops_at_the_last_success(self) -> None:
        self.pushed(self.ours)
        ours = self.run_on("pg operand", self.ours, "failure")
        self.gh_history(self.run_on("pg operand", self.theirs, "failure"), self.run_on("pg operand", "f" * 40, "success"), ours)
        self.gh_says(ours)
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["workflow"], failure["since"]), ("pg operand", self.ours[:9]))

    def test_a_workflow_whose_only_runs_are_ours_and_red_is_ours(self) -> None:
        self.pushed(self.ours)
        self.gh_says(self.run_on("pg operand", self.ours, "failure"))
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["workflow"], failure["since"], failure["attempt"]), ("pg operand", self.ours[:9], 1))
        self.assertIsNone(failure["range"])  # no tested pass in reach to start one from
        self.assertEqual(self.ci()["still_red"], ["pg operand"])
        self.assertEqual(self.gh_calls("graphql"), 1)  # where it began is read once, not on every poll

    def test_an_entry_an_older_guard_owned_is_dropped_when_its_streak_began_earlier(self) -> None:
        # The state an older guard left: it took the listing's first red run for the streak's start.
        self.pushed(self.ours)
        state = self.repo / ".git" / "loopx" / "ci-w2.state"
        recorded = json.loads(state.read_text())
        recorded["owned"] = {"pg operand": {"since": self.ours, "reported": [1], "at": time.time()}}
        state.write_text(json.dumps(recorded))
        earlier = self.run_on("pg operand", self.theirs, "failure")
        ours = self.run_on("pg operand", self.ours, "failure")
        fix = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(fix)
        retry = self.run_on("pg operand", fix, "failure")
        self.gh_history(earlier, ours, retry)
        self.gh_says(ours, retry)
        ci = self.ci()
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], []))

    def test_cancelled_and_running_runs_are_not_verdicts(self) -> None:
        self.pushed(self.ours)
        self.gh_says(
            self.run_on("test (backend)", self.theirs, "success"),
            self.run_on("test (backend)", self.ours, "cancelled"),
            self.run_on("test (dashboard)", self.ours, None),
        )
        ci = self.ci()
        self.assertEqual(ci["own_failures"], [])
        self.assertEqual(ci["pending"], 1)

    def test_a_failed_fix_is_reported_again_and_a_passing_one_ends_it(self) -> None:
        self.pushed(self.ours)
        history = [self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", self.ours, "failure")]
        self.gh_says(*history)
        self.assertEqual(len(self.ci()["own_failures"]), 1)
        # Someone else pushes while it is red: still ours, but nothing new to report.
        history.append(self.run_on("test (backend)", "f" * 40, "failure"))
        self.gh_says(*history)
        self.assertEqual(self.ci()["own_failures"], [])
        fix = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(fix)
        history.append(self.run_on("test (backend)", fix, "failure"))
        self.gh_says(*history)
        second = self.ci()["own_failures"]
        self.assertEqual((len(second), second[0]["attempt"], second[0]["since"]), (1, 2, self.ours[:9]))
        history.append(self.run_on("test (backend)", "e" * 40, "success"))
        self.gh_says(*history)
        green = self.ci()
        self.assertEqual((green["own_failures"], green["still_red"]), ([], []))

    def owned_red(self) -> list[dict]:
        """A streak this loop began and `board` has reported; the runs so far."""
        self.pushed(self.ours)
        history = [self.run_on("references", self.theirs, "success"), self.run_on("references", self.ours, "failure")]
        self.gh_says(*history)
        self.assertEqual([f["attempt"] for f in self.ci()["own_failures"]], [1])
        return history

    def test_a_streak_someone_else_began_after_a_pass_is_not_ours(self) -> None:
        history = self.owned_red()
        ours_again = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(ours_again)
        # Green and red again between two calls: no call ever saw the pass as the newest verdict.
        history += [
            self.run_on("references", "e" * 40, "success"),
            self.run_on("references", "f" * 40, "failure"),
            self.run_on("references", ours_again, "failure"),
        ]
        self.gh_says(*history)
        ci = self.ci()
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], []))

    def test_a_new_streak_of_our_own_after_a_pass_is_a_first_attempt(self) -> None:
        history = self.owned_red()
        ours_again = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(ours_again)
        history += [self.run_on("references", "e" * 40, "success"), self.run_on("references", ours_again, "failure")]
        self.gh_says(*history)
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["attempt"], failure["since"]), (1, ours_again[:9]))
        self.assertEqual(self.ci()["own_failures"], [])  # reported once

    def test_a_pass_that_finishes_late_does_not_report_a_known_failure_again(self) -> None:
        history = self.owned_red()
        slow = self.run_on("references", "e" * 40, None)
        fix = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(fix)
        history += [slow, self.run_on("references", fix, "failure")]
        self.gh_says(*history)
        self.assertEqual([f["attempt"] for f in self.ci()["own_failures"]], [2])
        slow.update(status="completed", conclusion="success")  # the streak now begins at the reported fix
        self.gh_says(*history)
        ci = self.ci()
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], ["references"]))

    def test_a_streak_whose_start_has_scrolled_out_stays_ours(self) -> None:
        self.owned_red()
        fix = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(fix)
        # The listing reaches back to neither the pass nor the run that began the streak.
        self.gh_says(self.run_on("references", "f" * 40, "failure"), self.run_on("references", fix, "failure"))
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["attempt"], failure["since"]), (2, self.ours[:9]))

    def deploy(self, sha: str, conclusion: str | None = "failure", **jobs: str) -> dict:
        return self.run_on("deploy", sha, conclusion, **jobs)

    def test_a_second_break_in_a_red_deploy_is_told_to_the_loop_that_pushed_it(self) -> None:
        self.pushed(self.ours)
        self.gh_says(self.deploy(self.theirs, "success"), self.deploy("a" * 40, backend="failure", lint="success"),
                     self.deploy(self.ours, "cancelled"), self.deploy("b" * 40, backend="success", lint="failure"),
                     self.deploy("c" * 40, backend="success", lint="failure"))
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["since"], failure["range"], failure["jobs"]), ("b" * 9, f"{'a' * 9}..{'b' * 9}", ["lint"]))
        self.assertEqual((failure["pushes"], failure["ours"]), ([self.ours[:9], "b" * 9], [self.ours[:9]]))
        self.assertEqual((failure["run"], failure["attempt"]), (1004, 1))
        again = self.ci()
        self.assertEqual((again["own_failures"], again["still_red"]), ([], ["deploy"]))

    def test_the_loop_behind_the_first_break_is_not_told_of_the_second(self) -> None:
        self.pushed(self.ours)
        runs = [self.deploy(self.theirs, "success"), self.deploy(self.ours, backend="failure", lint="success")]
        self.gh_says(*runs)
        self.assertEqual([f["jobs"] for f in self.ci()["own_failures"]], [["backend"]])
        runs += [self.deploy("a" * 40, "cancelled"), self.deploy("b" * 40, backend="success", lint="failure")]
        self.gh_says(*runs)
        ci = self.ci()
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], []))
        # A run in which both fail leads back to the first break, which it has been told of.
        self.gh_says(*runs, self.deploy("c" * 40, backend="failure", lint="failure"))
        ci = self.ci()
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], ["deploy"]))

    def test_a_break_hidden_behind_another_is_told_when_that_one_is_fixed(self) -> None:
        self.pushed(self.ours)
        runs = [self.deploy(self.theirs, "success"), self.deploy("a" * 40, backend="failure", lint="success"),
                self.deploy(self.ours, backend="failure", lint="failure")]
        self.gh_says(*runs)
        self.assertEqual(self.ci()["own_failures"], [])  # judged as one failure while the first job goes on failing
        self.gh_says(*runs, self.deploy("b" * 40, backend="success", lint="failure"))
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["since"], failure["range"]), (self.ours[:9], f"{'a' * 9}..{self.ours[:9]}"))

    def test_the_range_goes_back_past_runs_that_skipped_the_failed_job(self) -> None:
        self.pushed(self.ours)
        self.gh_says(self.deploy(self.theirs, "success", backend="success", rollout="success"), self.deploy(self.ours, "cancelled"),
                     self.deploy("a" * 40, backend="failure", rollout="skipped"), self.deploy("b" * 40, backend="success", rollout="failure"))
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["range"], failure["pushes"]), (f"{self.theirs[:9]}..{'b' * 9}", [self.ours[:9], "a" * 9, "b" * 9]))

    def test_a_push_is_not_told_of_a_job_that_passed_after_it(self) -> None:
        self.pushed(self.ours)
        for tested in (self.run_on("deploy", self.ours, "success", event="schedule"),
                       self.deploy("a" * 40, "cancelled", unit="success", rollout="cancelled")):
            self.gh_says(self.deploy(self.theirs, "success") | {"createdAt": "2026-11-14T09:00:00Z"},
                         self.batched_on("deploy", self.ours) | {"createdAt": "2026-11-14T09:30:00Z"}, tested, self.deploy("b" * 40))
            ci = self.ci()
            self.assertEqual((ci["checked"], ci["own_failures"], ci["still_red"]), (True, [], []), tested)

    def test_a_red_workflow_is_read_once_for_each_red_run(self) -> None:
        self.pushed(self.ours)
        runs = [self.deploy(self.theirs, "success"), self.deploy("a" * 40), self.deploy(self.ours)]  # not ours, so nothing is owned
        self.gh_says(*runs)
        self.assertEqual([self.ci()["own_failures"] for _ in range(3)], [[]] * 3)
        self.assertEqual(self.gh_calls("graphql"), 1)
        self.gh_says(*runs, self.deploy("b" * 40, None))
        self.ci()
        self.assertEqual(self.gh_calls("graphql"), 1)
        self.gh_says(*runs, self.deploy("b" * 40))
        self.ci()
        self.assertEqual(self.gh_calls("graphql"), 2)

    def test_a_run_that_fails_after_a_newer_one_did_is_told(self) -> None:
        later = self.local_commit("cli/app.py", "print(2)\n")
        self.pushed(self.ours, later)
        slow = self.deploy(later, None)
        runs = [self.deploy(self.ours, "success") | {"createdAt": "2026-11-14T09:00:00Z"}, slow, self.deploy("b" * 40)]
        self.gh_says(*runs)
        self.assertEqual(self.ci()["own_failures"], [])  # it is still going, and will answer for itself
        slow.update(status="completed", conclusion="failure", jobs={"unit": "failure"})
        self.gh_says(*runs)
        self.assertEqual([f["since"] for f in self.ci()["own_failures"]], [later[:9]])

    def test_a_long_history_is_read_a_page_at_a_time_up_to_a_limit(self) -> None:
        self.pushed(self.ours)
        self.extra_env["FAKE_GH_PAGE"] = "2"
        runs = [self.deploy(self.theirs, "success"), self.deploy(self.ours, "cancelled"), self.deploy("a" * 40, "cancelled"), self.deploy("b" * 40)]
        self.gh_says(*runs)
        self.assertEqual(self.ci()["own_failures"][0]["range"], f"{self.theirs[:9]}..{'b' * 9}")
        self.assertEqual(self.gh_calls("graphql"), 2)
        runs[2:3] = [self.deploy(f"{n}" * 40, "cancelled") | {"createdAt": f"2026-11-14T10:03:{n}0Z"} for n in range(1, 5)]
        runs.append(self.deploy("c" * 40))
        self.gh_says(*runs)
        ci = self.ci()  # three pages stop at our push and not at the pass before it, so the entry stays
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], ["deploy"]))
        self.assertEqual(self.gh_calls("graphql"), 5)

    def test_a_push_five_hours_older_than_the_failed_deploy_is_told(self) -> None:
        # Its own run was batched, and has left the listing by the time a deploy tests it.
        self.crowded_out(450, first=self.batched_on("deploy", self.ours), last=self.deploy("f" * 40))
        state = self.repo / ".git" / "loopx" / "ci-w2.state"
        recorded = json.loads(state.read_text())
        recorded["pushes"][0]["at"] -= 6 * 3600  # the deploy ran for an hour
        state.write_text(json.dumps(recorded))
        self.assertEqual(self.run_guard("wait", "w2", *FAST).returncode, 6)
        failure = self.ci()["own_failures"][0]
        self.assertEqual((failure["workflow"], failure["range"]), ("deploy", f"{self.theirs[:9]}..{'f' * 9}"))
        self.assertEqual((self.gh_calls("graphql"), self.gh_calls("--limit 1600")), (1, 0))

    def test_a_push_is_watched_for_longer_than_a_deploy_waits_for_the_pin(self) -> None:
        deploy = (GUARD.parents[1] / ".github/workflows/deploy.yml").read_text()
        waits = int(re.search(r"push \| schedule\) min_age=(\d+)", deploy)[1])
        window = int(re.search(r"^CI_WINDOW = (\d+) \* 3600", GUARD.read_text(), re.MULTILINE)[1])
        self.assertGreaterEqual(window, waits + 2)  # the deploy itself runs for up to an hour

    def test_only_push_triggered_runs_on_main_are_read(self) -> None:
        # deploy.yml also runs hourly on a schedule; that run's head says nothing about who broke it.
        self.pushed(self.ours)
        self.gh_says(
            self.run_on("deploy", self.theirs, "success"),
            self.run_on("deploy", self.ours, "failure", event="schedule"),
            self.run_on("test (backend)", self.theirs, "success"),
            self.run_on("test (backend)", self.ours, "failure", event="pull_request", branch="some-branch"),
        )
        ci = self.ci()
        self.assertTrue(ci["checked"])
        self.assertEqual((ci["own_failures"], ci["still_red"]), ([], []))

    def test_the_run_listing_is_filtered_here_and_not_by_gh(self) -> None:
        # `--branch` makes GitHub search, which can answer with a page of only old runs.
        self.pushed(self.ours)
        self.gh_says(self.run_on("test (backend)", self.ours, "success"))
        self.ci()
        call = (self.gh_dir / "calls").read_text()
        self.assertIn("run list", call)
        self.assertNotIn("--branch", call)
        self.assertNotIn("--event", call)

    def crowded_out(self, others: int, first: dict | None = None, last: dict | None = None) -> None:
        """Our red run (or FIRST), OTHERS newer runs of another workflow, and LAST; every one is newer than our commit."""
        self.pushed(self.ours)
        first = first or self.run_on("test (backend)", self.ours, "failure")
        runs = [self.run_on(first["workflowName"], self.theirs, "success"), first]
        runs += [self.run_on("docs", self.theirs, "success") for _ in range(others)] + ([last] if last else [])
        for n, run in enumerate(runs):
            run["createdAt"] = time.strftime("%Y-%m-%dT%H:%M:%SZ", time.gmtime(time.time() + 60 + n))
        runs[0]["createdAt"] = "2026-11-14T10:00:00Z"
        self.gh_says(*runs)

    def test_our_red_run_is_found_after_the_first_listing_has_lost_it(self) -> None:
        # A worker outlasts the listing: 400 runs covered under 2 hours on 2026-12-23.
        self.crowded_out(450)
        ci = self.ci()
        self.assertEqual([f["workflow"] for f in ci["own_failures"]], ["test (backend)"])
        self.assertEqual(ci["own_failures"][0]["ours"], [self.ours[:9]])
        self.assertNotIn("reason", ci)
        self.assertEqual(self.gh_calls("run list"), 2)

    def test_a_listing_that_reaches_our_oldest_push_is_read_once(self) -> None:
        self.crowded_out(10)
        ci = self.ci()
        self.assertEqual([f["workflow"] for f in ci["own_failures"]], ["test (backend)"])
        self.assertEqual(self.gh_calls("run list"), 1)

    def test_a_push_out_of_even_the_deeper_listing_is_said(self) -> None:
        self.crowded_out(1650)
        ci = self.ci()
        self.assertEqual(ci["own_failures"], [])
        self.assertIn("does not reach our oldest push", ci["reason"])

    def test_the_listener_reads_only_the_short_listing(self) -> None:
        self.crowded_out(450)
        with self.assertRaises(subprocess.TimeoutExpired):  # it sees no red run, so it goes on listening
            self.run_guard("wait", "w2", *FAST, timeout=5)
        self.assertGreaterEqual(self.gh_calls("run list"), 1)
        self.assertEqual(self.gh_calls("--limit 1600"), 0)

    def test_a_run_that_timed_out_is_red_too(self) -> None:
        self.pushed(self.ours)
        self.gh_says(self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", self.ours, "timed_out"))
        self.assertEqual([f["workflow"] for f in self.ci()["own_failures"]], ["test (backend)"])

    def test_without_a_working_gh_the_check_is_skipped_and_says_so(self) -> None:
        self.pushed(self.ours)  # no runs.json: the fake gh fails
        ci = self.ci()
        self.assertFalse(ci["checked"])
        self.assertEqual(ci["reason"], "CI was not checked: HTTP 502: Bad Gateway")
        self.assertEqual(self.gh_calls(), 1)

    def test_a_refused_gh_token_falls_back_to_ghs_own_login(self) -> None:
        # A stale GH_TOKEN in the loop's shell hid the keyring login, and the
        # loop read no CI for its pushes until every call unset it by hand.
        self.extra_env["GH_TOKEN"] = "stale"
        (self.gh_dir / "token-refused").touch()
        self.pushed(self.ours)
        self.gh_says(self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", self.ours, "failure"))
        ci = self.ci()
        self.assertTrue(ci["checked"], ci)
        self.assertEqual([f["workflow"] for f in ci["own_failures"]], ["test (backend)"])

    def test_the_listener_wakes_for_an_own_failure_until_board_has_reported_it(self) -> None:
        self.pushed(self.ours)
        self.gh_says(self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", self.ours, "failure"))
        woke = self.run_guard("wait", "w2", *FAST)
        self.assertEqual(woke.returncode, 6, woke.stdout + woke.stderr)
        self.assertIn("test (backend)", woke.stdout)
        self.assertEqual(self.run_guard("wait", "w2", *FAST).returncode, 6)  # waiting does not consume it
        self.assertEqual(len(self.ci()["own_failures"]), 1)  # board reports it
        idle = self.run_guard("wait", "w2", *FAST, "--chunk", "0.2")
        self.assertEqual(idle.returncode, 10, idle.stdout + idle.stderr)

    def patient_listener(self) -> subprocess.Popen:
        """A listener whose board poll is an hour and whose CI poll is a moment."""
        proc = subprocess.Popen(
            [sys.executable, "-c", CI_POLLED_OFTEN, str(GUARD), "wait", "w2", "--min", "3600", "--max", "3600"],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.guard_env(), start_new_session=True,
        )
        self.addCleanup(reap, proc)
        return proc

    def test_a_listener_that_cannot_read_ci_says_so_and_keeps_its_ci_poll(self) -> None:
        # The hourly limit ran out on 2026-12-25, and a listener backed off to its 30-minute board poll in silence.
        red = [self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", self.ours, "failure")]
        state = self.repo / ".git" / "loopx" / "ci-w2.state"
        for unreadable, reason in (("runs.json", "HTTP 502: Bad Gateway"), ("no-history", "test (backend) went red")):
            with self.subTest(unreadable=unreadable):
                state.unlink(missing_ok=True)
                self.pushed(self.ours)
                recorded = json.loads(state.read_text())
                recorded["pushes"][0]["at"] -= 3600  # no longer a recent push, which keeps the poll by itself
                state.write_text(json.dumps(recorded))
                self.gh_says(*red)
                (self.gh_dir / "no-history").touch()
                if unreadable == "runs.json":
                    (self.gh_dir / "runs.json").unlink()
                (self.gh_dir / "calls").unlink(missing_ok=True)
                proc = self.patient_listener()
                deadline = time.time() + 60
                while self.gh_calls() < 6 and time.time() < deadline:
                    time.sleep(0.05)
                self.assertGreaterEqual(self.gh_calls(), 6, "the listener backed off while CI could not be read")
                self.gh_says(*red)
                (self.gh_dir / "no-history").unlink()
                out, err = proc.communicate(timeout=60)
                self.assertEqual(proc.returncode, 6, out + err)
                self.assertEqual(out.count(reason), 1, out)

    def test_a_listener_says_when_ci_can_be_read_again(self) -> None:
        self.pushed(self.ours)  # no runs.json: the fake gh fails
        proc = self.patient_listener()
        self.assertIn("CI was not checked: HTTP 502: Bad Gateway", proc.stdout.readline())
        self.gh_says(self.run_on("test (backend)", self.ours, "success"))
        self.assertEqual(proc.stdout.readline(), "loopx wait: CI can be read again.\n")

    def test_a_listener_with_nothing_to_watch_says_nothing_of_ci(self) -> None:
        idle = self.run_guard("wait", "w2", *FAST, "--chunk", "0.2")
        self.assertEqual((idle.returncode, "CI" in idle.stdout), (10, False), idle.stdout + idle.stderr)

    def test_limits_never_leave_out_an_own_failure(self) -> None:
        self.run_guard("start", "w2", "--from", "500", "--no-routines", session=A)
        self.local_commit(".pm/w2/500.md", "note\n")
        self.pushed(self.ours)
        self.gh_says(self.run_on("test (backend)", self.theirs, "success"), self.run_on("test (backend)", self.ours, "failure"))
        self.assertEqual(self.run_guard("wait", "w2", *FAST, session=A).returncode, 6)
        facts = self.board(A)
        self.assertEqual((facts["next"], facts["ready"]), ("ci:test-backend", ["500.md"]))


# What GitHub says of deploy.yml's `deploy` job on a pin's producer commit:
# `rolls.json` maps the 12-character producer to its job states, one per run.
FAKE_GH_ROLLS = """#!/usr/bin/env python3
import json, os, pathlib, sys
args = sys.argv[1:]
here = pathlib.Path(os.environ["FAKE_GH_DIR"])
fields = dict(a.split("=", 1) for a in args if "=" in a and not a.startswith("query="))
here.joinpath("calls").open("a").write(" ".join(f"{k}={v}" for k, v in fields.items()) + "\\n")
rolls = here / "rolls.json"
if not rolls.exists():
    sys.stderr.write("HTTP 502: Bad Gateway\\n")
    sys.exit(1)
def job(state):
    done = state not in ("in_progress", "queued")
    return {"status": "COMPLETED" if done else state.upper(), "conclusion": state.upper() if done else None}
def suite(path, states):
    return {"workflowRun": {"file": {"path": path}}, "checkRuns": {"nodes": [job(s) for s in states]}}
states = json.loads(rolls.read_text()).get(fields["rev"], [])
suites = [suite(".github/workflows/scripts.yml", []), *(suite(".github/workflows/deploy.yml", [s]) for s in states)]
sys.stdout.write(json.dumps({"data": {"repository": {"object": {"checkSuites": {"nodes": suites}}}}}))
"""


class GateTest(RemoteFixture):
    """A parked item whose checkable gate cleared is `blocked.ready`, with no board change (w5/m502)."""

    def setUp(self) -> None:
        super().setUp()
        self.fake_gh(FAKE_GH_ROLLS)
        self.rolls: dict[str, list[str]] = {}
        self.deploys()
        self.before = self.head()  # a commit every fixture pin below may name
        self.write("lego/fix.go", "package fix\n")
        self.push("fix: the change m3 waits for")
        self.fix = self.head()
        self.write("lego/other.go", "package other\n")
        self.push("fix: the change 115 also waits for")
        self.other_fix = self.head()
        self.write(".pm/w2/m4/README.md", "an open milestone\n")
        self.park("m3", f"clears by itself: production's pin must carry `{self.fix[:9]}`; then replay the check")
        self.park("m8", "user decision: which plan")
        self.push("park items")
        self.pull()

    def head(self) -> str:
        return self.git(self.other, "rev-parse", "HEAD").strip()

    def park(self, name: str, gate: str) -> None:
        """Park NAME under blocked/ with GATE on its workstream line."""
        readme = self.other / ".pm" / "w2" / "README.md"
        target = f"blocked/{name}/README.md" if name.startswith("m") else f"blocked/{name}"
        self.write(f".pm/w2/{target}", "parked\n")
        lines = [line for line in readme.read_text().splitlines() if f"](blocked/{name}" not in line]
        lines.append(f"- [ ] **{name}** — **BLOCKED ({gate})** — [{name}]({target})")
        readme.write_text("\n".join(lines) + "\n")

    def deploys(self, sha: str | None = None, *states: str) -> None:
        """What GitHub says of the `deploy` jobs on SHA, one state per run; with no SHA, only save."""
        if sha is not None:
            self.rolls[sha[:12]] = list(states)
        (self.gh_dir / "rolls.json").write_text(json.dumps(self.rolls))

    def pin(self, sha: str, *deploy: str) -> None:
        """Production deploys SHA: deploy.yml writes its pin back to main, and its `deploy` job ends with DEPLOY."""
        self.deploys(sha, *(deploy or ("success",)))
        self.git(self.other, "commit", "-q", "--allow-empty", "-m", f"chore(deploy): pin platform images to {sha[:12]} [skip ci]")
        self.git(self.other, "push", "-q", "origin", "HEAD:main")
        self.pull()

    def test_a_release_gate_is_ready_exactly_when_the_pin_carries_its_commit(self) -> None:
        self.assertEqual(self.board()["blocked"]["ready"], [])  # no pin at all yet
        self.pin(self.before)
        facts = self.board()
        self.assertEqual(facts["blocked"]["ready"], [], "a pin behind the commit cleared its gate")
        self.assertEqual(facts["blocked"]["pin"], self.before[:12])
        self.assertEqual(facts["next"], "w2/m4")
        self.pin(self.fix)
        facts = self.board()
        self.assertEqual(facts["blocked"]["ready"], ["m3"])
        # Taken before ready board items, and not repeated under review.
        self.assertEqual(facts["next"], "w2/m3")
        self.assertNotIn("m3", facts["blocked"]["review"])
        self.assertEqual(facts["ready"], ["m4"])

    def test_a_pin_is_productions_only_once_its_deploy_job_rolled_it(self) -> None:
        # deploy.yml writes the pin before its `deploy` job rolls it (w8-routine/518).
        self.pin(self.before)
        self.pin(self.fix, "failure")
        facts = self.board()["blocked"]
        self.assertEqual(facts["ready"], [], "a pin whose roll failed cleared a gate")
        self.assertEqual(facts["pin"], self.before[:12])
        self.assertEqual(
            facts["pin_note"],
            f"newer pin `{self.fix[:12]}` (deploy job failure) did not roll; production runs `{self.before[:12]}`",
        )
        self.assertNotIn("problems", facts)
        # A second run still rolling it: not production's yet either.
        self.deploys(self.fix, "failure", "in_progress")
        facts = self.board()["blocked"]
        self.assertEqual((facts["ready"], facts["pin"]), ([], self.before[:12]))
        self.assertIn(f"`{self.fix[:12]}` (deploy job in progress)", facts["pin_note"])
        # Once a run rolls it, the gate clears and nothing is left to note.
        self.deploys(self.fix, "failure", "success")
        facts = self.board()["blocked"]
        self.assertEqual((facts["ready"], facts["pin"]), (["m3"], self.fix[:12]))
        self.assertNotIn("pin_note", facts)

    def test_gh_is_asked_about_a_pin_until_it_rolls_and_then_never_again(self) -> None:
        self.pin(self.before)
        self.board()
        self.board()
        self.assertEqual(self.gh_calls(f"rev={self.before[:12]}"), 1)
        self.pin(self.fix, "in_progress")
        self.board()
        self.board()
        self.assertEqual(self.gh_calls(f"rev={self.fix[:12]}"), 2)
        self.assertEqual(self.gh_calls(f"rev={self.before[:12]}"), 1)
        # What it remembers is only ever a success: a stale file names no pin it skips.
        self.deploys(self.fix, "success")
        self.assertEqual(self.board()["blocked"]["ready"], ["m3"])
        self.assertEqual(self.gh_calls(f"rev={self.fix[:12]}"), 3)

    def test_when_gh_cannot_say_the_newest_pin_counts_as_written_and_board_says_so(self) -> None:
        self.pin(self.before)
        self.pin(self.fix, "failure")
        (self.gh_dir / "rolls.json").unlink()  # the fake gh now answers 502
        facts = self.board()["blocked"]
        self.assertEqual((facts["ready"], facts["pin"]), (["m3"], self.fix[:12]))
        self.assertEqual(
            facts["pin_note"],
            f"could not read whether pin `{self.fix[:12]}` rolled (HTTP 502: Bad Gateway), "
            "so it is taken as production's as written",
        )
        self.assertNotIn("problems", facts)

    def test_no_rolled_pin_clears_no_gate_and_is_no_gate_problem(self) -> None:
        self.pin(self.fix, "failure")
        facts = self.board()["blocked"]
        self.assertEqual(facts["ready"], [])
        self.assertNotIn("pin", facts)
        self.assertNotIn("problems", facts)
        self.assertEqual(facts["pin_note"], f"no pin on origin/main rolled, of the 1 read: `{self.fix[:12]}` (deploy job failure)")

    def test_the_job_the_guard_asks_about_is_the_one_that_writes_the_pin(self) -> None:
        repo = GUARD.parent.parent
        jobs = (repo / ".github" / "workflows" / "deploy.yml").read_text().split("\njobs:\n", 1)[1]
        deploy = next(job for job in re.split(r"(?m)^  (?=[\w-]+:\s*$)", jobs) if job.startswith("deploy:"))
        self.assertIn('git commit -m "chore(deploy): pin platform images to ${GITHUB_SHA::12}', deploy)
        self.assertNotRegex(deploy, r"(?m)^    name:", "a named job's check run is no longer called `deploy`")
        self.assertIn('checkName: "deploy"', GUARD.read_text())

    def test_a_cross_reference_before_an_items_own_link_does_not_steal_its_gate(self) -> None:
        self.write(".pm/w2/blocked/213.md", "parked 213\n")
        self.write(".pm/w2/blocked/215.md", "parked 215\n")
        self.write(".pm/w2/blocked/127.md", "parked 127\n")
        self.write(".pm/w2/blocked/m9/README.md", "parked m9\n")
        self.write(".pm/w2/blocked/m10/README.md", "parked m10\n")
        self.write(".pm/w2/blocked/m11/README.md", "parked m11\n")
        self.write(".pm/w2/236.md", "open 236\n")
        readme = self.other / ".pm" / "w2" / "README.md"
        extra = [
            f"- [ ] **213** — **BLOCKED (pin must carry `{self.fix[:9]}`)** (follow-up filed as [215](blocked/215.md)) [note 213](blocked/213.md)",
            f"- [ ] **215** — **BLOCKED (pin must carry `{self.other_fix[:9]}`)** [note 215](blocked/215.md)",
            f"- [ ] **m9** — **BLOCKED (pin must carry `{self.fix[:9]}`)** (split into [m10](blocked/m10/README.md)) [milestone m9](blocked/m9/README.md)",
            f"- [ ] **m10** — **BLOCKED (pin must carry `{self.other_fix[:9]}`)** [milestone m10](blocked/m10/README.md)",
            "- [ ] **236** — [open note](236.md) (cross-links [m11](blocked/m11/README.md))",
            f"- [ ] **m11** — **BLOCKED (pin must carry `{self.fix[:9]}`)** [milestone m11](blocked/m11/README.md)",
            f"- [ ] [127](blocked/127.md) — **BLOCKED (pin must carry `{self.fix[:9]}`)**",
        ]
        readme.write_text(readme.read_text() + "\n".join(extra) + "\n")
        self.push("park cross-linked items")
        self.pull()

        self.pin(self.before)
        self.assertEqual(self.board()["blocked"]["ready"], [])

        # Pin carries self.fix only: 213, m9, m11 and 127 are ready; 215 and m10 are not.
        self.pin(self.fix)
        ready = self.board()["blocked"]["ready"]
        self.assertEqual(ready, ["m3", "m9", "m11", "127.md", "213.md"])
        self.assertNotIn("215.md", ready)
        self.assertNotIn("m10", ready)

        # hand_over remembers 213's own line without touching 215.
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/213.md", session=A)
        self.assertEqual(self.board()["blocked"]["ready"], ["m3", "m9", "m11", "127.md"])

        # Pin carries self.other_fix too: 215 and m10 now clear on their own commits.
        self.pin(self.other_fix)
        self.assertEqual(self.board()["blocked"]["ready"], ["m3", "m9", "m10", "m11", "127.md", "215.md"])

    def test_parked_lines_prefers_leading_id_and_falls_back_to_first_link(self) -> None:
        line_154 = "- [ ] **154** — **BLOCKED (decision; moved to [m699](blocked/m699/README.md))** — [154](blocked/154.md)"
        line_m699 = "- [ ] **m699** — **BLOCKED (decision)** — [m699](blocked/m699/README.md) (from [154](blocked/154.md))"
        line_213 = "- [ ] **213** — **BLOCKED (pin must carry `8320065303`)** (filed [215](blocked/215.md)) [213](blocked/213.md)"
        line_215 = "- [ ] **215** — **BLOCKED (pin must carry `9e32ea39f9`)** (filed [216](blocked/216.md)) [215](blocked/215.md)"
        line_216 = "- [ ] **216** — **BLOCKED (pin must carry `fcfcffbf12`)** [216](blocked/216.md)"
        line_236 = "- [ ] **236** — [open](236.md) (see [m764](blocked/m764/README.md))"
        line_m764 = "- [ ] **m764** — **BLOCKED (pin must carry `96aa1cc6b8`)** — [m764](blocked/m764/README.md)"
        line_127 = "- [ ] [127](blocked/127.md) — **BLOCKED (pin must carry `a0242b149e`)**"
        readme = "\n".join([line_154, line_m699, line_213, line_215, line_216, line_236, line_m764, line_127])
        got = pm_gates.parked_lines(readme)
        self.assertEqual(got["154.md"], line_154)
        self.assertEqual(got["m699"], line_m699)
        self.assertEqual(got["213.md"], line_213)
        self.assertEqual(got["215.md"], line_215)
        self.assertEqual(got["216.md"], line_216)
        self.assertEqual(got["m764"], line_m764)
        self.assertEqual(got["127.md"], line_127)

    def test_every_named_commit_must_be_carried(self) -> None:
        self.park("115.md", f"pin must carry `{self.fix[:9]}`, `{self.other_fix[:9]}` and then a QA walk")
        self.push("park 115")
        self.pull()
        self.pin(self.fix)
        self.assertEqual(self.board()["blocked"]["ready"], ["m3"])
        self.pin(self.other_fix)
        self.assertEqual(self.board()["blocked"]["ready"], ["m3", "115.md"])

    def test_a_docs_commit_quoting_a_pin_subject_in_its_body_is_not_a_pin(self) -> None:
        self.pin(self.before)
        self.git(self.other, "commit", "-q", "--allow-empty", "-m", "docs(pm): park m3",
                 "-m", f"chore(deploy): pin platform images to {self.fix[:12]}")
        self.git(self.other, "push", "-q", "origin", "HEAD:main")
        self.pull()
        facts = self.board()
        self.assertEqual(facts["blocked"]["pin"], self.before[:12])
        self.assertEqual(facts["blocked"]["ready"], [])

    def test_an_unknown_commit_never_clears_and_is_reported(self) -> None:
        self.park("116.md", "pin must carry `deadbeef12345`")
        self.push("park 116 on a typo")
        self.pull()
        self.pin(self.fix)
        facts = self.board()
        self.assertEqual(facts["blocked"]["ready"], ["m3"])
        self.assertEqual(facts["blocked"]["problems"], ["w2/116.md: `deadbeef12345` is not a commit on origin/main"])

    def test_a_commit_only_this_clone_holds_never_clears_and_is_reported(self) -> None:
        # What a rebase before the push leaves behind: the object, on no branch.
        orphan = self.git(self.repo, "commit-tree", "HEAD^{tree}", "-p", "HEAD", "-m", "before the rebase").strip()
        for name in ("116.md", "121.md"):
            self.park(name, f"pin must carry `{orphan[:10]}`")
        self.push("park two items on it")
        self.pull()
        self.pin(self.before)  # w2/m3's commit is on main, only not deployed yet: no problem
        facts = self.board()
        self.assertEqual(facts["blocked"]["ready"], [])
        self.assertEqual(
            facts["blocked"]["problems"],
            [f"w2/{name}: `{orphan[:10]}` is not a commit on origin/main" for name in ("116.md", "121.md")],
        )

    def test_a_date_gate_is_ready_only_once_its_date_has_passed(self) -> None:
        self.park("117.md", "waits for a week of production, a date and nothing else: date gate: 2000-01-01")
        self.park("118.md", "date gate: 2999-01-01T00:00Z, then read the counters")
        self.push("park two items on dates")
        self.pull()
        self.assertEqual(self.board()["blocked"]["ready"], ["117.md"])

    def test_a_gate_with_a_pin_and_a_date_needs_both(self) -> None:
        self.park("119.md", f"pin must carry `{self.fix[:9]}`; date gate: 2999-01-01")
        self.park("120.md", f"pin must carry `{self.fix[:9]}`; date gate: 2000-01-01T12:00Z")
        self.push("park two items on a pin and a date")
        self.pull()
        self.assertEqual(self.board()["blocked"]["ready"], [])
        self.pin(self.fix)
        self.assertEqual(self.board()["blocked"]["ready"], ["m3", "120.md"])

    def test_a_dispatched_item_is_not_offered_again_until_its_gate_line_changes(self) -> None:
        self.pin(self.fix)
        self.run_guard("start", "w2", session=A)
        self.run_guard("dispatch", "w2/m3", session=A)
        # Its worker parked it again without rewriting the gate: not ready again.
        facts = self.board()
        self.assertEqual(facts["blocked"]["ready"], [])
        self.assertEqual(facts["next"], "w2/m4")
        # A rewritten gate is a new claim, offered once more.
        self.park("m3", f"pin must carry `{self.fix[:9]}`; the replay found the image still old, check again")
        self.push("the worker rewrites m3's gate")
        self.pull()
        self.assertEqual(self.board()["blocked"]["ready"], ["m3"])

    def test_wait_wakes_when_a_pin_clears_a_gate(self) -> None:
        self.git(self.other, "rm", "-q", "-r", ".pm/w2/m4")
        self.push("drain the board")
        self.pull()
        self.pin(self.before)
        proc = subprocess.Popen(
            [sys.executable, str(GUARD), "wait", "w2", *FAST, "--give-up", "20"],
            stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True, env=self.guard_env(),
            start_new_session=True,
        )
        self.addCleanup(lambda: proc.poll() is None and reap(proc))
        time.sleep(0.5)
        self.assertIsNone(proc.poll(), "wait exited before the pin landed")
        self.deploys(self.fix, "in_progress")
        self.git(self.other, "commit", "-q", "--allow-empty", "-m", f"chore(deploy): pin platform images to {self.fix[:12]}")
        self.git(self.other, "push", "-q", "origin", "HEAD:main")
        time.sleep(1)
        self.assertIsNone(proc.poll(), "wait woke for a pin its deploy job has not rolled yet")
        self.deploys(self.fix, "success")
        out, err = proc.communicate(timeout=20)
        self.assertEqual(proc.returncode, 0, err)
        self.assertIn(f"the gate of parked item w2/m3 cleared on origin/main (production pin {self.fix[:12]})", out)

    def test_a_cleared_gate_below_from_is_neither_next_nor_a_reason_to_wake(self) -> None:
        self.git(self.other, "rm", "-q", "-r", ".pm/w2/m4")
        self.push("drain the board")
        self.pin(self.fix)
        self.run_guard("start", "w2", "--from", "4", session=A)
        facts = self.board(A)
        self.assertEqual((facts["next"], facts["blocked"]["ready"], facts["blocked"]["review"]), (None, [], ["m8"]))
        idle = self.run_guard("wait", "w2", *FAST, "--chunk", "0.2", session=A)
        self.assertEqual(idle.returncode, 10, idle.stdout + idle.stderr)
        self.run_guard("start", "w2", "--from", "3", session=A)
        self.assertEqual(self.board(A)["next"], "w2/m3")
        woke = self.run_guard("wait", "w2", *FAST, session=A)
        self.assertEqual(woke.returncode, 0, woke.stdout + woke.stderr)
        self.assertIn("the gate of parked item w2/m3 cleared", woke.stdout)

    def test_wait_does_not_wake_for_a_gate_still_closed(self) -> None:
        self.git(self.other, "rm", "-q", "-r", ".pm/w2/m4")
        self.park("118.md", "date gate: 2999-01-01")
        self.push("drain the board, park one more on a date")
        self.pull()
        self.pin(self.before)
        result = self.run_guard("wait", "w2", *FAST, "--chunk", "0.3")
        self.assertEqual(result.returncode, 10, result.stdout + result.stderr)


class PushcheckTest(RemoteFixture):
    """`pushcheck` refuses a push to main unless ship-gates.sh recorded a pass for its tree (w2/134)."""

    def setUp(self) -> None:
        super().setUp()
        self.status = pathlib.Path(self._tmp.name) / "gates.status"
        self.extra_env = {"BEX_SHIP_GATES_STATUS_FILE": str(self.status)}
        self.local_commit("lego/code.go", "package code\n", push=False)

    def tree(self, rev: str = "HEAD") -> str:
        return self.git(self.repo, "rev-parse", f"{rev}^{{tree}}").strip()

    def record(self, state: str = "passed", tree: str | None = None, base: str = "origin/main", exit_code: str = "0") -> None:
        self.status.write_text(
            f"state={state}\nrun=1-1\npid=1\nhead=x\ntree={tree or self.tree()}\nbase={base}\n"
            f"started=1\nfinished=2\nexit={exit_code}\nlog=\n"
        )

    def check(self, *args: str, stdin: str = ""):
        return subprocess.run(
            [sys.executable, str(GUARD), "pushcheck", *args], cwd=self.repo, capture_output=True, text=True,
            input=stdin, env=self.guard_env(), timeout=60, check=False,
        )

    def refused(self, *args: str, stdin: str = "") -> str:
        result = self.check(*args, stdin=stdin)
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("ship-gates.sh", result.stderr)
        self.assertNotIn("no-verify", result.stderr)
        return result.stderr

    def hook_line(self, local: str = "HEAD") -> str:
        remote = self.git(self.repo, "rev-parse", "origin/main").strip()
        return f"refs/heads/main {self.git(self.repo, 'rev-parse', local).strip()} refs/heads/main {remote}\n"

    def test_refuses_with_no_status_file(self) -> None:
        refusal = self.refused()
        self.assertIn("no gate run is recorded", refusal)
        self.assertIn("ship-gates.sh --wait ", refusal)

    def test_refuses_a_failed_run(self) -> None:
        self.record("failed", exit_code="1")
        self.assertIn("failed", self.refused())

    def test_refuses_a_run_still_in_progress(self) -> None:
        self.record("running", exit_code="")
        # the dead pid=1 is not ours; a live one is what makes it `running`
        sleeper = subprocess.Popen(["sleep", "30"])
        self.addCleanup(lambda: (sleeper.kill(), sleeper.wait()))
        self.status.write_text(self.status.read_text().replace("pid=1\n", f"pid={sleeper.pid}\n"))
        refusal = self.refused()
        self.assertIn("in progress", refusal)
        self.assertIn("ship-gates.sh --wait ", refusal)

    def test_refuses_a_pass_for_another_tree(self) -> None:
        self.record(tree="0" * 40)
        self.assertIn("HEAD moved or was rebased", self.refused())

    def test_refuses_a_pass_against_another_base(self) -> None:
        self.record(base="HEAD")
        self.assertIn("proves nothing", self.refused())

    def test_accepts_a_pass_for_the_tree_of_head(self) -> None:
        self.record()
        result = self.check()
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_hook_mode_checks_the_pushed_commit_not_head(self) -> None:
        first = self.git(self.repo, "rev-parse", "HEAD").strip()
        self.record()
        self.local_commit("lego/more.go", "package more\n", push=False)
        self.refused("--hook", stdin=self.hook_line())  # HEAD moved past the passed tree
        result = self.check("--hook", stdin=self.hook_line(first))
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_hook_mode_ignores_other_branches_and_deletes(self) -> None:
        sha = self.git(self.repo, "rev-parse", "HEAD").strip()
        lines = f"refs/heads/topic {sha} refs/heads/topic {'0' * 40}\nrefs/heads/main {'0' * 40} refs/heads/main {sha}\n"
        self.assertEqual(self.check("--hook", stdin=lines).returncode, 0)

    def test_a_push_of_only_board_docs_or_markdown_needs_a_pass_too(self) -> None:
        for path in (".pm/w2/134.md", "docs/x.md", "README.md"):
            with self.subTest(path=path):
                self.git(self.repo, "reset", "-q", "--hard", "origin/main")
                self.status.unlink(missing_ok=True)
                self.local_commit(path, "text\n", push=False)
                self.assertIn("no gate run is recorded", self.refused())
                refusal = self.refused("--hook", stdin=self.hook_line())
                self.assertIn("`bash scripts/ship-gates.sh origin/main`", refusal)
                self.assertEqual(len(refusal.splitlines()), 1, refusal)
                self.record()
                self.assertEqual(self.check().returncode, 0)
                self.assertEqual(self.check("--hook", stdin=self.hook_line()).returncode, 0)

    def test_a_message_reworded_after_the_pass_is_checked_again(self) -> None:
        # Rewording only a message keeps the tree the pass was recorded for.
        for message, said in (("fix: the parked item (t003)", "board_ref_guard.py"), ("fix: x [skip ci]", "skip-CI")):
            with self.subTest(message=message):
                self.record()
                self.git(self.repo, "commit", "-q", "--amend", "-m", message)
                self.assertEqual(self.tree(), self.status.read_text().split("tree=")[1].split("\n")[0])
                result = self.check()
                self.assertEqual(result.returncode, 1, result.stderr)
                self.assertIn(said, result.stderr)
                self.assertIn("reword", result.stderr)
        self.git(self.repo, "commit", "-q", "--amend", "-m", "fix: the parked item (w2/m5/t003)")
        self.assertEqual(self.check().returncode, 0)

    def test_the_documented_waiver_line_lets_a_push_through(self) -> None:
        self.git(self.repo, "commit", "-q", "--amend", "-m", "x\n\nGate not re-run after rebase: the gate host is offline")
        result = self.check()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("say so in your notes", result.stderr)

    def install_hook(self) -> None:
        """Commit the push hook and what it runs to the checkout, and install it there."""
        install = self.repo / "scripts"
        install.mkdir(exist_ok=True)
        repo_scripts = GUARD.parent
        for name in ("install-git-hooks.sh", "loopx-guard.py", "pm_gates.py", "ship-gates.sh", "suite_due.py", "board_ref_guard.py"):
            (install / name).write_text((repo_scripts / name).read_text())
        (install / "githooks").mkdir(exist_ok=True)
        hook = install / "githooks" / "pre-push"
        hook.write_text((repo_scripts / "githooks" / "pre-push").read_text())
        hook.chmod(0o755)
        self.git(self.repo, "add", "-A")
        self.git(self.repo, "commit", "-q", "-m", "tooling")
        for _ in range(2):  # idempotent
            done = subprocess.run(["bash", str(install / "install-git-hooks.sh")], capture_output=True, text=True, env=self.guard_env())
            self.assertEqual(done.returncode, 0, done.stderr)
        self.assertEqual(self.git(self.repo, "config", "--local", "core.hooksPath").strip(), "scripts/githooks")

    def real_push(self) -> subprocess.CompletedProcess:
        return subprocess.run(
            ["git", "push", "-q", "origin", "HEAD:main"], cwd=self.repo, capture_output=True, text=True,
            env=self.guard_env(), check=False,
        )

    def test_the_installed_hook_stops_a_real_push_and_lets_a_gated_one_through(self) -> None:
        self.install_hook()
        refused = self.real_push()
        self.assertNotEqual(refused.returncode, 0)
        self.assertIn("no gate run is recorded", refused.stderr)
        self.record()
        pushed = self.real_push()
        self.assertEqual(pushed.returncode, 0, pushed.stderr)

    def test_a_push_that_lost_the_race_is_told_to_pull_not_to_reword(self) -> None:
        # Another loop pushed during the gate: git names the hook a remote commit this checkout has not fetched.
        self.install_hook()
        self.record()
        self.write("docs/other.md", "from another loop\n")
        self.push("docs: another loop's commit")
        refused = self.real_push()
        self.assertNotEqual(refused.returncode, 0)
        self.assertIn("pushcheck: refusing the push to main: ", refused.stderr)
        self.assertIn("`git pull --rebase origin main`", refused.stderr)
        self.assertIn("`bash scripts/ship-gates.sh origin/main`", refused.stderr)
        for wrong in ("message", "reword", "board_ref_guard", "no-verify"):
            self.assertNotIn(wrong, refused.stderr)
        self.pull()  # what the refusal asks for is enough
        self.record()
        pushed = self.real_push()
        self.assertEqual(pushed.returncode, 0, pushed.stderr)

    def test_an_unfetched_remote_commit_is_refused_whatever_the_commit_body_says(self) -> None:
        # Nothing can be compared with a commit that is not here, a private board's name included.
        self.write("docs/other.md", "from another loop\n")
        self.push("docs: another loop's commit")
        remote = self.git(self.other, "rev-parse", "HEAD").strip()
        self.record()
        for message in ("fix: x", "fix: see .internal/w2/x.md\n\nGate not re-run after rebase: the gate host is offline"):
            with self.subTest(message=message):
                self.git(self.repo, "commit", "-q", "--amend", "-m", message)
                local = self.git(self.repo, "rev-parse", "HEAD").strip()
                refusal = self.refused("--hook", stdin=f"refs/heads/main {local} refs/heads/main {remote}\n")
                self.assertIn("git pull --rebase origin main", refusal)
                self.assertEqual(len(refusal.splitlines()), 1, refusal)

    def leaked(self, *args: str, stdin: str = "") -> str:
        result = self.check(*args, stdin=stdin)
        self.assertEqual(result.returncode, 1, result.stdout + result.stderr)
        self.assertIn("names a private board", result.stderr)
        self.assertNotIn("no-verify", result.stderr)
        return result.stderr

    def amend(self, message: str) -> None:
        self.git(self.repo, "commit", "-q", "--amend", "-m", message)
        self.record()  # the gate passed: only the leak check can refuse

    def test_a_private_board_path_in_a_commit_message_is_refused(self) -> None:
        self.amend("fix(api): harden input handling\n\nSee .internal/w2/notes.md")
        self.assertIn("'.internal/'", self.leaked())
        self.assertIn("'.internal/'", self.leaked("--hook", stdin=self.hook_line()))

    def test_a_private_board_path_in_an_added_line_is_refused_even_with_a_pass(self) -> None:
        self.git(self.repo, "reset", "-q", "--hard", "origin/main")
        self.local_commit("docs/ADR9.md", "Source: `.internal/w2/plan.md`\n", push=False)
        self.record()
        self.assertIn("docs/ADR9.md adds '.internal/'", self.leaked())

    def test_a_host_name_ending_in_internal_is_not_a_board_path(self) -> None:
        self.local_commit("lego/meta.go", "// http://metadata.google.internal/computeMetadata/v1\n", push=False)
        self.record()
        self.assertEqual(self.check().returncode, 0, self.check().stderr)

    def test_the_files_that_describe_private_boards_may_name_them(self) -> None:
        self.local_commit("scripts/loopx-guard.py", "# a board under .internal/wN is private\n", push=False)
        self.local_commit(".gitignore", "/.internal/\n", push=False)
        self.local_commit("scripts/pm-next-free.py", "# --worker .internal/wN numbers a private board\n", push=False)
        self.local_commit(".claude/skills/pm/SKILL.md", "Write it under `.internal/wN`.\n", push=False)
        self.local_commit(".claude/skills/triage-security-findings/SKILL.md", "File it on `.internal/wN`.\n", push=False)
        self.record()
        self.assertEqual(self.check().returncode, 0, self.check().stderr)

    def test_an_item_only_on_a_private_board_is_refused_until_it_is_public(self) -> None:
        (self.repo / ".internal" / "w2" / "m9").mkdir(parents=True)
        (self.repo / ".internal" / "w2" / "README.md").write_text("# private\n")
        (self.repo / ".internal" / "w2" / "m9" / "t001.md").write_text("task\n")
        (self.repo / ".internal" / "w2" / "done").mkdir()
        (self.repo / ".internal" / "w2" / "done" / "150.md").write_text("note\n")
        for message, token in (("fix(x): y (w2/m9 t001)", "w2/m9"), ("fix(x): y (m9)", "m9"), ("fix(x): y (w2/150)", "w2/150")):
            with self.subTest(message=message):
                self.amend(message)
                self.assertIn(repr(token), self.leaked())
        self.amend("fix(x): y (w2/m90, w5/m9 is unrelated)")
        self.assertIn("'m9'", self.leaked())  # a milestone id names one milestone, whatever the workstream
        self.amend("fix(x): y (w2/m90, w2/1500)")
        self.assertEqual(self.check().returncode, 0, self.check().stderr)
        self.local_commit(".pm/w2/m9/README.md", "filed publicly under a neutral title\n", push=False)
        self.amend("docs(pm): file w2/m9")
        self.assertEqual(self.check().returncode, 0, self.check().stderr)


class PrivateBoardTest(RemoteFixture):
    """A board under the gitignored `.internal/` lives only in this checkout."""

    WS = ".internal/w2"

    def setUp(self) -> None:
        super().setUp()
        self.write(".gitignore", "/.internal/\n")
        self.write(".pm/w2/m4/README.md", "a public milestone\n")
        self.write(".pm/w5/m2/t001.md", task_text("w5/m2/t001.md"))
        self.push("public board")
        self.pull()
        self.private("README.md", "# w2 (private)\n")
        self.private("m9/t001.md", task_text("w2/m9/t001.md"))
        self.private("m10/t001.md", task_text("w2/m10/t001.md", depends_on=["w2/m9/t001"]))
        self.private("m11/t001.md", task_text("w2/m11/t001.md", depends_on=["w5/m2/t001"]))
        self.private("150.md", "a private note\n")

    def private(self, rel: str, text: str) -> pathlib.Path:
        path = self.repo / self.WS / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)
        return path

    def facts(self, *args: str) -> dict:
        result = self.run_guard(*args)
        self.assertEqual(result.returncode, 0, result.stdout + result.stderr)
        return json.loads(result.stdout)

    def test_board_reads_the_private_items_and_resolves_dependencies_on_both_boards(self) -> None:
        facts = self.facts("board", self.WS)
        self.assertEqual(facts["ready"], ["m9", "150.md"])  # never the public w2/m4
        self.assertEqual(facts["waiting"], {"m10": ["w2/m9/t001"], "m11": ["w5/m2/t001"]})
        self.assertEqual(facts["next"], ".internal/w2/m9")
        self.private("m9/t001.md", task_text("w2/m9/t001.md", status="done"))
        self.write(".pm/w5/m2/t001.md", task_text("w5/m2/t001.md", status="done"))
        self.push("the public dependency is done")
        self.pull()
        self.assertEqual(self.facts("board", self.WS)["ready"], ["m9", "m10", "m11", "150.md"])
        self.assertEqual(self.facts("board", "w2")["ready"], ["m4"])  # the public board never sees them

    def test_a_board_git_does_not_ignore_is_refused(self) -> None:
        (self.repo / ".gitignore").write_text("")
        for args in (("board", self.WS), ("start", self.WS), ("wait", self.WS, *FAST), ("outcome", self.WS, "150")):
            with self.subTest(args=args):
                result = self.run_guard(*args, session=A)
                self.assertEqual(result.returncode, 2, result.stdout + result.stderr)
                self.assertIn("not ignored by git", result.stderr)

    def test_watch_reads_the_move_from_disk_and_the_code_from_origin(self) -> None:
        self.run_guard("start", self.WS, session=A)
        self.run_guard("dispatch", f"{self.WS}/150", session=A)
        self.local_commit("lego/fix.go", "package fix\n", push=False)
        (self.repo / self.WS / "done").mkdir()
        (self.repo / self.WS / "150.md").rename(self.repo / self.WS / "done" / "150.md")
        self.assertIsNone(self.watch(20, label=f"{self.WS}/150"), "its code is not pushed")
        self.git(self.repo, "push", "-q", "origin", "HEAD:main")
        self.assertIn("has shipped", self.watch(20, label=f"{self.WS}/150"))

    def test_outcome_reads_the_move_from_disk_and_the_code_from_origin(self) -> None:
        self.assertEqual(self.facts("outcome", self.WS, "150")["where"], "open")
        sha = self.local_commit("lego/fix.go", "package fix\n")
        (self.repo / self.WS / "done").mkdir()
        (self.repo / self.WS / "150.md").rename(self.repo / self.WS / "done" / "150.md")
        facts = self.facts("outcome", self.WS, "150", sha[:12])
        self.assertEqual((facts["where"], facts["ok"], facts["clean"], facts["leftover"]), ("done", True, True, []))
        self.assertEqual(facts["item"], ".internal/w2/150")
        unpushed = self.local_commit("lego/more.go", "package more\n", push=False)
        self.assertEqual(self.facts("outcome", self.WS, "150", unpushed[:12])["missing_commits"], [unpushed[:12]])
        (self.repo / self.WS / "blocked" / "m9").mkdir(parents=True)
        (self.repo / self.WS / "m9" / "t001.md").rename(self.repo / self.WS / "blocked" / "m9" / "t001.md")
        self.assertEqual(self.facts("outcome", self.WS, "m9")["where"], "blocked")  # an empty m9/ is left behind

    def test_outcome_lists_the_links_a_move_broke_in_the_items_own_files(self) -> None:
        self.write("docs/a.md", "a\n")
        self.push("a doc")
        self.pull()
        note = "[a](../../docs/a.md) and [gone](../../docs/gone.md)\n"  # gone.md never existed
        self.private("150.md", "Why: x\n\n" + note)
        self.private("m9/README.md", "[a](../../../docs/a.md)\n")
        sha = self.local_commit("lego/fix.go", "package fix\n")
        (self.repo / self.WS / "done").mkdir()
        (self.repo / self.WS / "150.md").rename(self.repo / self.WS / "done" / "150.md")
        facts = self.facts("outcome", self.WS, "150", sha[:12])
        self.assertEqual(facts["broken_links"], [".internal/w2/done/150.md:3: ../../docs/a.md -> ../../../docs/a.md"])
        self.assertEqual((facts["where"], facts["clean"], facts["pushed"], facts["ok"]), ("done", True, True, False))
        self.private("done/150.md", "Why: x\n\n" + note.replace("../../docs/a.md", "../../../docs/a.md"))
        facts = self.facts("outcome", self.WS, "150", sha[:12])
        self.assertEqual((facts["broken_links"], facts["ok"]), ([], True))  # gone.md was broken before the move
        # A milestone's files, under blocked/ as well as done/.
        (self.repo / self.WS / "blocked").mkdir()
        (self.repo / self.WS / "m9").rename(self.repo / self.WS / "blocked" / "m9")
        self.assertEqual(
            self.facts("outcome", self.WS, "m9")["broken_links"],
            [".internal/w2/blocked/m9/README.md:1: ../../../docs/a.md -> ../../../../docs/a.md"],
        )

    def test_parked_items_are_reviewed_from_disk(self) -> None:
        self.private("blocked/m3/README.md", "parked\n")
        self.assertEqual(self.facts("board", self.WS)["blocked"]["review"], ["m3"])
        self.assertEqual(self.facts("board", self.WS)["blocked"]["review"], [])
        self.private("blocked/m3/README.md", "parked; the owner answered\n")
        self.assertEqual(self.facts("board", self.WS)["blocked"]["review"], ["m3"])
        self.assertEqual(self.facts("board", "w2")["blocked"]["review"], [])  # its own state file

    def test_a_private_routine_list_is_read_from_disk(self) -> None:
        self.private("routine/README.md", "| name | command | every |\n| --- | --- | --- |\n| sweep | `/simplify` | 1d |\n")
        for item in ("m9", "m10", "m11"):
            for path in sorted((self.repo / self.WS / item).iterdir()):
                path.unlink()
            (self.repo / self.WS / item).rmdir()
        (self.repo / self.WS / "150.md").unlink()
        self.assertEqual(self.facts("board", self.WS)["next"], "routine:sweep")
        done = self.run_guard("routine-done", self.WS, "sweep", "empty")
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertTrue((self.repo / ".git" / "loopx" / "routine-internal-w2.state").is_file())
        self.assertIsNone(self.facts("board", self.WS)["next"])

    def test_the_stop_hook_and_the_listener_follow_the_private_board(self) -> None:
        self.assertEqual(self.run_guard("start", self.WS, session=A).returncode, 0)
        self.assertIn("next pick is .internal/w2/m9", self.stop(A)["reason"])
        waited = self.run_guard("wait", self.WS, *FAST)
        self.assertEqual(waited.returncode, 0, waited.stdout + waited.stderr)
        self.assertIn("on the private board", waited.stdout)
        self.assertIn("next pick .internal/w2/m9", waited.stdout)
        self.assertTrue((self.repo / ".git" / "loopx" / "wait-internal-w2.state").is_file())
        dispatched = self.run_guard("dispatch", ".internal/w2/150.md", session=A)
        self.assertEqual(dispatched.returncode, 0, dispatched.stderr)
        self.assertEqual(self.stop(A), {})  # its worker is running

    def test_one_directory_deeper_is_a_private_board_too_and_nothing_else_is(self) -> None:
        (self.repo / ".internal" / ".pm" / "w7").mkdir(parents=True)
        (self.repo / ".internal" / ".pm" / "w7" / "020.md").write_text("note\n")
        self.assertEqual(self.facts("board", ".internal/.pm/w7")["next"], ".internal/.pm/w7/020.md")
        for bad in (".internal/../w2", ".internal/a/b/w2", ".internal/w2/", "internal/w2", ".pm/w2"):
            with self.subTest(bad=bad):
                self.assertEqual(self.run_guard("board", bad).returncode, 2)


class MissingBoardTest(RemoteFixture):
    """A mistyped workstream is refused: a board that does not exist reads like a drained one."""

    def setUp(self) -> None:
        super().setUp()
        self.write(".gitignore", "/.internal/\n")
        self.push("ignore private boards")
        self.pull()

    def reading_modes(self, workstream: str) -> list[tuple[str, ...]]:
        return [
            ("start", workstream),
            ("board", workstream),
            ("wait", workstream, *FAST, "--chunk", "0.1"),
            ("outcome", workstream, "001"),
            ("routine-due", workstream),
            ("routine-done", workstream, "sweep", "found"),
        ]

    def add_board(self, root: pathlib.Path) -> None:
        """A note and a routine, and no README."""
        (root / "routine").mkdir(parents=True)
        (root / "020.md").write_text("a note\n")
        (root / "routine" / "README.md").write_text(
            "| name | command | every |\n| --- | --- | --- |\n| sweep | `/simplify` | 1d |\n"
        )

    def assert_accepted(self, calls: list[tuple[str, ...]]) -> None:
        for args in calls:
            with self.subTest(args=args):
                result = self.run_guard(*args, session=A)
                self.assertEqual(result.returncode, 0, result.stdout + result.stderr)

    def assert_refused(self, workstream: str, message: str) -> None:
        for args in self.reading_modes(workstream):
            with self.subTest(args=args):
                result = self.run_guard(*args, session=A)
                self.assertEqual((result.returncode, result.stdout), (2, ""), result.stderr)
                self.assertIn(message, result.stderr)

    def test_every_mode_that_reads_a_board_refuses_one_that_does_not_exist(self) -> None:
        self.add_board(self.repo / ".internal" / ".pm" / "w6")
        self.assert_refused("w9", "no board .pm/w9 in")
        self.assert_refused("w2-routine", "no board .pm/w2-routine in")  # w2 exists
        self.assert_refused(".internal/w6", "no board .internal/w6 in")  # it is one directory deeper
        # A public board of the same name does not stand in for a private one.
        self.assert_refused(".internal/w2", "no board .internal/w2 in")
        self.assertFalse((self.repo / ".git" / "loopx").exists())  # no state left behind

    def test_a_private_board_is_accepted_without_a_readme(self) -> None:
        self.add_board(self.repo / ".internal" / "w6")
        self.assert_accepted(self.reading_modes(".internal/w6"))

    def test_a_public_board_only_on_origin_main_is_accepted_once_fetched(self) -> None:
        self.add_board(self.other / ".pm" / "w9")
        self.push("a new board")
        self.assertEqual(self.run_guard("board", "w9").returncode, 2)  # not fetched yet
        self.git(self.repo, "fetch", "-q", "origin", "main")
        self.assert_accepted(self.reading_modes("w9"))
        self.assertFalse((self.repo / ".pm" / "w9").exists())

    def test_a_public_board_not_pushed_yet_is_accepted(self) -> None:
        self.add_board(self.repo / ".pm" / "w9")
        self.assert_accepted(self.reading_modes("w9")[:-1])  # routine-done reads the list on origin/main

    def test_a_loop_whose_board_is_gone_can_still_stop_and_end(self) -> None:
        self.run_guard("start", "w2", session=A)
        self.git(self.other, "rm", "-q", "-r", ".pm/w2")
        self.push("the board is renamed away")
        self.pull()
        self.assertEqual(self.run_guard("board", "w2", session=A).returncode, 2)
        self.assertIn("is not listening", self.stop(A)["reason"])  # `stop` asserts exit 0
        self.assert_accepted([("dispatch", "w2/001"), ("settle",), ("end",)])
        self.assertFalse((self.repo / ".git" / "loopx" / f"{A}.json").exists())


if __name__ == "__main__":
    unittest.main()
