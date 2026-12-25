"""Tests for scripts/ci_fix_overlap.py against throwaway git repositories.

Run: python3 -m unittest scripts/test_ci_fix_overlap.py
"""

import contextlib
import io
import os
import subprocess
import sys
import tempfile
import unittest
from datetime import datetime, timedelta, timezone
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
import ci_fix_overlap as guard

PINS = "scripts/pins.sh"


class CiFixOverlapTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.addCleanup(os.chdir, os.getcwd())
        os.chdir(self.tmp.name)
        self.git("init", "-q", "-b", "main")
        for key, value in (("user.email", "test@example.invalid"), ("user.name", "test"), ("commit.gpgsign", "false")):
            self.git("config", key, value)
        self.commit("feat: start", PINS, "scripts/other.sh")

    def git(self, *args, **env):
        return subprocess.run(
            ["git", *args], check=True, capture_output=True, text=True, env={**os.environ, **env}
        ).stdout

    def commit(self, subject, *files, hours_ago=0):
        for name in files:
            Path(name).parent.mkdir(parents=True, exist_ok=True)
            with open(name, "a") as f:
                f.write(f"{subject}\n")
        self.git("add", "-A")
        when = (datetime.now(timezone.utc) - timedelta(hours=hours_ago)).isoformat(timespec="seconds")
        self.git("commit", "-q", "-m", subject, GIT_AUTHOR_DATE=when, GIT_COMMITTER_DATE=when)
        return self.git("rev-parse", "HEAD").strip()

    def check(self, base):
        err = io.StringIO()
        with contextlib.redirect_stderr(err):
            rc = guard.main(["ci_fix_overlap.py", base])
        return rc, err.getvalue()

    def test_names_the_fix_main_already_has(self):
        base = self.commit("fix(ci): the pin guard knows the new image", PINS)
        self.commit("fix(ci): script checks pass again", PINS)
        rc, err = self.check(base)
        self.assertEqual(rc, 1)
        self.assertIn(f"main already has a CI fix in {PINS}: {base[:7]}", err)
        self.assertIn("the pin guard knows the new image", err)
        self.assertIn("script checks pass again", err)

    def test_quiet_when_there_is_nothing_to_drop(self):
        for name, landed, pushed in (
            ("another file", ("fix(ci): one", "scripts/other.sh", 0), ("fix(ci): two", PINS)),
            ("an old fix", ("fix(ci): one", PINS, 13), ("fix(ci): two", PINS)),
            ("main's change is no CI fix", ("feat(ci): one", PINS, 0), ("fix(ci): two", PINS)),
            ("the push is no CI fix", ("fix(ci): one", PINS, 0), ("fix(pins): two", PINS)),
        ):
            with self.subTest(name):
                # Its own history, so that no case sees another's fixes.
                self.git("checkout", "-q", "--orphan", name.replace(" ", "-").replace("'", ""))
                self.git("rm", "-rfq", ".")
                subject, path, hours = landed
                base = self.commit(subject, path, hours_ago=hours)
                self.commit(*pushed)
                self.assertEqual(self.check(base), (0, ""))

    def test_an_unknown_base_is_an_error(self):
        rc, err = self.check("no-such-ref")
        self.assertEqual(rc, 2)
        self.assertIn("no-such-ref", err)


if __name__ == "__main__":
    unittest.main()
