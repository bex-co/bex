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

    def test_skips_done_blocked_untracked_and_origin_only_numbers(self) -> None:
        touch(self.mine, ".pm/w2/done/m11/README.md")  # tracked-or-not, in done/
        touch(self.mine, ".pm/w3/blocked/m12/t001.md")  # in blocked/
        touch(self.mine, ".pm/w4/m13/README.md")  # untracked, never committed
        # A teammate files m20 and note 007 on origin after this clone's last fetch.
        git(self.other, "pull", "-q", "origin", "main")
        touch(self.other, ".pm/w5/m20/README.md")
        touch(self.other, ".pm/w1/done/007.md")
        git(self.other, "add", ".")
        git(self.other, "commit", "-q", "-m", "teammate")
        git(self.other, "push", "-q", "origin", "main")
        out = self.run_cmd("--worker", "w1")
        self.assertEqual(out.split("\n")[:2], ["milestone: m21", "note: 008"])

    def test_untracked_milestone_alone_is_taken(self) -> None:
        for number in ("11", "12", "13"):
            touch(self.mine, f".pm/w2/m{number}/README.md")
        self.assertEqual(self.run_cmd("--worker", "w9"), "milestone: m14\nnote: 001\n")

    def test_no_fetch_uses_last_fetched_origin(self) -> None:
        git(self.other, "pull", "-q", "origin", "main")
        touch(self.other, ".pm/w5/m30/README.md")
        git(self.other, "add", ".")
        git(self.other, "commit", "-q", "-m", "teammate")
        git(self.other, "push", "-q", "origin", "main")
        self.assertEqual(self.run_cmd("--no-fetch"), "milestone: m11\n")
        self.assertEqual(self.run_cmd(), "milestone: m31\n")


if __name__ == "__main__":
    unittest.main()
