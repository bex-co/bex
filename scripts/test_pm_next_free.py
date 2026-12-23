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
"""Self-tests for scripts/pm-next-free.py (a real bare origin; no network).

    python3 -m unittest scripts/test_pm_next_free.py -v
"""

from __future__ import annotations

import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "pm-next-free.py"


def git(cwd: Path, *args: str) -> None:
    env = {
        **os.environ,
        "GIT_AUTHOR_NAME": "T",
        "GIT_AUTHOR_EMAIL": "t@example.com",
        "GIT_COMMITTER_NAME": "T",
        "GIT_COMMITTER_EMAIL": "t@example.com",
    }
    done = subprocess.run(["git", "-C", str(cwd), *args], capture_output=True, text=True, env=env)
    if done.returncode != 0:
        raise AssertionError(f"git {' '.join(args)}: {done.stderr}")


def touch(root: Path, rel: str) -> None:
    path = root / rel
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text("x\n", encoding="utf-8")


class NextFreeTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        base = Path(self.tmp.name)
        git(base, "init", "-q", "--bare", "-b", "main", "origin.git")
        self.mine = base / "mine"
        self.other = base / "other"
        for clone in (self.mine, self.other):
            git(base, "clone", "-q", str(base / "origin.git"), str(clone))
            git(clone, "checkout", "-q", "-b", "main")
        touch(self.mine, ".pm/w1/m10/README.md")
        touch(self.mine, ".pm/w1/002.md")
        git(self.mine, "add", ".")
        git(self.mine, "commit", "-q", "-m", "seed")
        git(self.mine, "push", "-q", "origin", "main")

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def run_cmd(self, *args: str) -> str:
        done = subprocess.run(
            [sys.executable, str(SCRIPT), "--root", str(self.mine), *args],
            capture_output=True,
            text=True,
        )
        self.assertEqual(done.returncode, 0, done.stderr)
        return done.stdout

    def test_counts_the_workstreams_done_blocked_untracked_and_origin_only_numbers(self) -> None:
        touch(self.mine, ".pm/w1/done/m11/README.md")  # tracked-or-not, in done/
        touch(self.mine, ".pm/w1/blocked/m12/t001.md")  # in blocked/
        touch(self.mine, ".pm/w1/m13/README.md")  # untracked, never committed
        # A teammate files w1/m20 and note 007 on origin after this clone's last fetch.
        git(self.other, "pull", "-q", "origin", "main")
        touch(self.other, ".pm/w1/m20/README.md")
        touch(self.other, ".pm/w1/done/007.md")
        git(self.other, "add", ".")
        git(self.other, "commit", "-q", "-m", "teammate")
        git(self.other, "push", "-q", "origin", "main")
        self.assertEqual(self.run_cmd("--worker", "w1"), "milestone: m21\nnote: 008\n")

    def test_other_workstreams_numbers_are_not_taken(self) -> None:
        touch(self.mine, ".pm/w5/m99/README.md")
        touch(self.mine, ".pm/w1-routine/done/m50/README.md")  # a named workstream is not w1
        touch(self.mine, ".pm/w2/007.md")
        self.assertEqual(self.run_cmd("--worker", "w1"), "milestone: m11\nnote: 003\n")
        self.assertEqual(self.run_cmd("--worker", "w1-routine"), "milestone: m51\nnote: 001\n")
        self.assertEqual(self.run_cmd("--worker", "w9"), "milestone: m1\nnote: 001\n")

    def test_no_fetch_uses_last_fetched_origin(self) -> None:
        git(self.other, "pull", "-q", "origin", "main")
        touch(self.other, ".pm/w1/m30/README.md")
        git(self.other, "add", ".")
        git(self.other, "commit", "-q", "-m", "teammate")
        git(self.other, "push", "-q", "origin", "main")
        self.assertEqual(self.run_cmd("--no-fetch", "--worker", "w1"), "milestone: m11\nnote: 003\n")
        self.assertEqual(self.run_cmd("--worker", "w1"), "milestone: m31\nnote: 003\n")

    def test_a_private_board_is_numbered_from_its_own_working_tree(self) -> None:
        # Private boards never reach git: their numbers come from their own
        # files, done/ and blocked/ included, and the public board's are not theirs.
        touch(self.mine, ".internal/w1/m3/README.md")
        touch(self.mine, ".internal/w1/done/m4/README.md")
        touch(self.mine, ".internal/w1/blocked/005.md")
        touch(self.mine, ".internal/w1/done/006.md")
        touch(self.mine, ".internal/w1/m3/t009.md")  # a task file is not a note
        touch(self.mine, ".internal/w2/m40/README.md")
        self.assertEqual(self.run_cmd("--worker", ".internal/w1"), "milestone: m5\nnote: 007\n")
        self.assertEqual(self.run_cmd("--worker", ".internal/w9"), "milestone: m1\nnote: 001\n")
        touch(self.mine, ".internal/team/w1/m7/README.md")
        self.assertEqual(self.run_cmd("--worker", ".internal/team/w1"), "milestone: m8\nnote: 001\n")
        # The public w1 keeps its own numbers.
        self.assertEqual(self.run_cmd("--worker", "w1"), "milestone: m11\nnote: 003\n")

    def test_a_private_board_name_must_be_a_board(self) -> None:
        for bad in (".internal/a/b/w1", ".internal/w1/m3", ".internal/../w1"):
            done = subprocess.run(
                [sys.executable, str(SCRIPT), "--root", str(self.mine), "--worker", bad],
                capture_output=True,
                text=True,
            )
            self.assertEqual(done.returncode, 2, bad)
            self.assertIn("not a private board", done.stderr)

    def test_a_workstream_is_required(self) -> None:
        done = subprocess.run([sys.executable, str(SCRIPT), "--root", str(self.mine)], capture_output=True, text=True)
        self.assertEqual(done.returncode, 2, done.stdout)
        self.assertIn("--worker", done.stderr)


if __name__ == "__main__":
    unittest.main()
