"""Self-tests for scripts/pm-search.py."""

from __future__ import annotations

import json
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

SCRIPT = Path(__file__).resolve().parent / "pm-search.py"


def git(cwd: Path, *args: str) -> str:
    env = {
        **os.environ,
        "GIT_AUTHOR_NAME": "Test",
        "GIT_AUTHOR_EMAIL": "test@example.com",
        "GIT_COMMITTER_NAME": "Test",
        "GIT_COMMITTER_EMAIL": "test@example.com",
    }
    done = subprocess.run(
        ["git", "-C", str(cwd), *args],
        capture_output=True,
        text=True,
        env=env,
    )
    if done.returncode != 0:
        raise AssertionError(f"git {' '.join(args)} failed: {done.stderr}")
    return done.stdout


def write(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text, encoding="utf-8")


def run_search(root: Path, *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, str(SCRIPT), "--root", str(root), *args],
        capture_output=True,
        text=True,
    )


class PMSearchTest(unittest.TestCase):
    def setUp(self) -> None:
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        git(self.root, "init", "-b", "main")
        # Open milestone (title matches)
        write(
            self.root / ".pm/w6/m793/README.md",
            "# m793 — Pod sampling and rollout-safe autoscaling\n\nScale pods safely.\n",
        )
        write(
            self.root / ".pm/w6/m793/t001.md",
            "---\nid: w6/m793/t001\n---\n# Sample pod CPU with deadband\n",
        )
        # Open inbox note in large routine workstream
        write(
            self.root / ".pm/w34-routine/379.md",
            "# Free-plan autoscaling loophole\n\nReject autoscaling on free plans.\n",
        )
        # Blocked milestone
        write(
            self.root / ".pm/w10/blocked/m810/README.md",
            "# m810 — Autoscaling live drill\n\nWaiting for pin.\n",
        )
        # Done milestone and done note
        write(
            self.root / ".pm/w10/done/m802/README.md",
            "# m802 — Surface live autoscaled instance count\n\nDone.\n",
        )
        write(
            self.root / ".pm/w10/done/062.md",
            "# 10% deadband in autoscaleDesired\n\nPrevent target flapping.\n",
        )
        # Non-item files that must be ignored
        write(
            self.root / ".pm/w6/README.md",
            "# w6\n\nMentions autoscaling in workstream index.\n",
        )
        write(
            self.root / ".pm/w6/routine/README.md",
            "# Routine\n\nMentions autoscaling.\n",
        )
        write(
            self.root / ".pm/w6/dev-1/notes.md",
            "# Dev scratch\n\nMentions autoscaling.\n",
        )
        write(
            self.root / ".pm/w6/done/closed-1.md",
            "# Closed\n\nMentions autoscaling.\n",
        )
        git(self.root, "add", ".pm")
        git(self.root, "commit", "-m", "seed board")

    def tearDown(self) -> None:
        self.tmp.cleanup()

    def test_searches_git_rev_groups_and_ignores_non_items(self) -> None:
        proc = run_search(self.root, "--rev", "HEAD", "--json", "autoscal", "deadband")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        data = json.loads(proc.stdout)
        self.assertEqual(data["source"], "HEAD")
        self.assertEqual(data["counts"], {"open": 2, "blocked": 1, "done": 2})

        ids = [r["id"] for r in data["results"]]
        # Open items come first, with m793 ranked ahead of 379 because it matched both terms.
        self.assertEqual(ids[:2], ["w6/m793", "w34-routine/379"])
        self.assertEqual(ids[2], "w10/m810")
        self.assertEqual(set(ids[3:]), {"w10/m802", "w10/062"})

        # Task hits roll up to milestone README canonical path.
        m793 = data["results"][0]
        self.assertEqual(m793["path"], ".pm/w6/m793/README.md")
        self.assertEqual(m793["matched_terms"], ["autoscal", "deadband"])
        self.assertEqual(m793["title"], "m793 — Pod sampling and rollout-safe autoscaling")

    def test_open_only_and_all_filters(self) -> None:
        proc = run_search(
            self.root, "--rev", "HEAD", "--open-only", "--all", "--json", "autoscal", "deadband"
        )
        self.assertEqual(proc.returncode, 0, proc.stderr)
        data = json.loads(proc.stdout)
        self.assertEqual([r["id"] for r in data["results"]], ["w6/m793"])

    def test_worktree_sees_uncommitted_note_and_fallback_when_no_origin(self) -> None:
        write(
            self.root / ".pm/w12/001.md",
            "---\nowner: w12\n---\n# New canary webhook retries\n\nUncommitted note.\n",
        )
        # Default --rev origin/main falls back to worktree when origin/main is absent.
        proc = run_search(self.root, "--json", "canary")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        data = json.loads(proc.stdout)
        self.assertEqual(data["source"], "worktree")
        self.assertEqual([r["id"] for r in data["results"]], ["w12/001"])
        self.assertEqual(data["results"][0]["title"], "New canary webhook retries")

    def test_workstream_filter_and_text_limit(self) -> None:
        proc = run_search(
            self.root, "--rev", "HEAD", "--workstream", "w34-routine", "--limit", "1", "autoscal"
        )
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertIn("w34-routine/379", proc.stdout)
        self.assertNotIn("w6/m793", proc.stdout)

    def test_explicit_missing_rev_exits_2(self) -> None:
        proc = run_search(self.root, "--rev", "no-such-ref", "autoscal")
        self.assertEqual(proc.returncode, 2)


if __name__ == "__main__":
    unittest.main()
