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

    def test_owns_alerts_only_from_a_line_that_says_so_and_nothing_else(self) -> None:
        owns = "**Owns alert:**"
        write(self.root / ".pm/w12/001.md", f"# Owner\n\n{owns} `FakeA`, `FakeB`\n- {owns} `FakeC`\n")
        write(
            self.root / ".pm/w12/002.md",
            "# Mentions only\n\n"
            f"The line is {owns} `FakeProse`\n"
            f"{owns} `FakeQualified`, not `FakeOther`\n"
            f"{owns} FakeUnquoted\n"
            f"> {owns} `FakeQuoted`\n"
            f"```markdown\n{owns} `FakeExample`\n```\n",
        )
        write(self.root / ".pm/w12/m1/README.md", "# m1 — Milestone\n")
        write(self.root / ".pm/w12/m1/t002.md", f"# Open task\n\n{owns} `FakeOpenTask`\n")
        write(self.root / ".pm/w12/m1/done/t001.md", f"# Done task\n\n{owns} `FakeDoneTask`\n")
        write(self.root / ".pm/w12/done/003.md", f"# Done note\n\n{owns} `FakeDoneNote`\n")
        git(self.root, "add", ".pm")
        git(self.root, "commit", "-m", "owners")
        for rev in ("HEAD", "WORKTREE"):
            with self.subTest(rev=rev):
                proc = run_search(self.root, "--rev", rev, "--json", "Owns alert:")
                self.assertEqual(proc.returncode, 0, proc.stderr)
                self.assertEqual(
                    {r["id"]: r["owns_alerts"] for r in json.loads(proc.stdout)["results"]},
                    {
                        "w12/001": ["FakeA", "FakeB", "FakeC"],
                        "w12/002": [],
                        "w12/m1": ["FakeOpenTask"],
                        "w12/003": [],
                    },
                )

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

    def test_phrase_without_matches_counts_items_holding_all_its_words(self) -> None:
        # Several items hold "autoscaling"; only w6/m793 also holds "pod".
        proc = run_search(self.root, "--rev", "HEAD", "autoscaling pod")
        self.assertEqual(proc.returncode, 0, proc.stderr)
        self.assertEqual(
            proc.stdout.splitlines(),
            [
                "pm-search (HEAD): 0 matching item(s) (open: 0, blocked: 0, done: 0)",
                '"autoscaling pod" is matched as an exact phrase; '
                "--all autoscaling pod matches 1 (open: 1, blocked: 0, done: 0)",
            ],
        )

    def test_phrase_hint_keeps_the_filters_and_the_revision(self) -> None:
        phrase = "drill autoscaling"  # both words only in the blocked w10/m810
        for filters, expected in (
            ([], "matches 1 (open: 0, blocked: 1, done: 0)"),
            (["--status", "open,done"], "matches 0 "),
            (["--workstream", "w6"], "matches 0 "),
        ):
            with self.subTest(filters=filters):
                proc = run_search(self.root, "--rev", "HEAD", *filters, phrase)
                self.assertIn(f"--all drill autoscaling {expected}", proc.stdout)

        write(self.root / ".pm/w12/001.md", "# Autoscaling drill two\n")
        self.assertIn("matches 1 ", run_search(self.root, "--rev", "HEAD", phrase).stdout)
        self.assertIn("matches 2 ", run_search(self.root, "--rev", "WORKTREE", phrase).stdout)

    def test_phrase_hint_with_several_terms(self) -> None:
        # Any-term search: each phrase gets its own count, single words get none.
        proc = run_search(
            self.root, "--rev", "HEAD", "autoscaling pod", "absentword", "drill autoscaling"
        )
        self.assertEqual(
            [line.split(" matches ")[0] for line in proc.stdout.splitlines()[1:]],
            [
                '"autoscaling pod" is matched as an exact phrase; --all autoscaling pod',
                '"drill autoscaling" is matched as an exact phrase; --all drill autoscaling',
            ],
        )
        # --all: every term stays required, so one count covers them all.
        proc = run_search(self.root, "--rev", "HEAD", "--all", "autoscaling pod", "deadband")
        self.assertEqual(
            proc.stdout.splitlines()[1:],
            [
                '"autoscaling pod" is matched as an exact phrase; '
                "--all autoscaling pod deadband matches 1 (open: 1, blocked: 0, done: 0)"
            ],
        )

    def test_all_with_several_phrases_names_each(self) -> None:
        proc = run_search(self.root, "--rev", "HEAD", "--all", "autoscaling pod", "deadband cpu")
        self.assertIn(
            '"autoscaling pod", "deadband cpu" are matched as exact phrases; '
            "--all autoscaling pod deadband cpu matches 1 ",
            proc.stdout,
        )

    def test_no_phrase_hint_for_a_single_word_a_match_or_json(self) -> None:
        for terms in (["absentword"], [" absentword "], ["autoscaling live"]):
            with self.subTest(terms=terms):
                proc = run_search(self.root, "--rev", "HEAD", *terms)
                self.assertEqual(proc.returncode, 0, proc.stderr)
                self.assertNotIn("exact phrase", proc.stdout)

        proc = run_search(self.root, "--rev", "HEAD", "--json", "autoscaling pod")
        self.assertEqual(
            json.loads(proc.stdout),
            {
                "source": "HEAD",
                "terms": ["autoscaling pod"],
                "counts": {"open": 0, "blocked": 0, "done": 0},
                "results": [],
            },
        )
        self.assertEqual(proc.stderr, "")

    def test_explicit_missing_rev_exits_2(self) -> None:
        proc = run_search(self.root, "--rev", "no-such-ref", "autoscal")
        self.assertEqual(proc.returncode, 2)


if __name__ == "__main__":
    unittest.main()
