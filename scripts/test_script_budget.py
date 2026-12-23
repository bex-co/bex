"""script-budget.py refuses a push that grows scripts/ past its limit, against a temp repo."""
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import unittest

SCRIPT = pathlib.Path(__file__).resolve().parent / "script-budget.py"


class ScriptBudget(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)
        self.git("init", "-q", "-b", "main")
        # The budget file counts too: hold the rest of the repo to LIMIT lines above it.
        self.own = len([l for l in SCRIPT.read_text().splitlines() if l.strip() and not l.strip().startswith("#")])
        self.limit(self.own + 10)
        self.base = self.commit()

    def git(self, *args):
        env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t",
               "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"}
        return subprocess.run(["git", "-C", self.root, *args], check=True, capture_output=True, text=True,
                              env=env).stdout.strip()

    def write(self, path, text):
        file = self.root / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(text)

    def limit(self, n):
        self.write("scripts/script-budget.py", re.sub(r"(?m)^LIMIT = .*$", f"LIMIT = {n}", SCRIPT.read_text()))

    def commit(self):
        self.git("add", "-A")
        self.git("commit", "-q", "--allow-empty", "-m", "c")
        return self.git("rev-parse", "HEAD")

    def run_it(self, base):
        done = subprocess.run([sys.executable, "-B", SCRIPT, base, "HEAD"], cwd=self.root, capture_output=True,
                              text=True)
        return done.returncode, done.stderr

    def test_growth_up_to_the_limit_passes_and_past_it_fails(self):
        self.write("scripts/ops/a.sh", "x\n" * 10)
        self.commit()
        self.assertEqual(self.run_it(self.base), (0, ""))
        self.write("scripts/b.mjs", "x\n")
        self.commit()
        code, err = self.run_it(self.base)
        self.assertEqual(code, 1)
        self.assertIn("this push adds 11", err)

    def test_comments_blanks_tests_and_other_trees_are_free(self):
        self.write("scripts/a.sh", "# c\n\n  // c\n" * 50)
        for path in ("scripts/a.test.sh", "scripts/ops/b.test.mjs", "scripts/ops/test_c.py", "lego/d.sh"):
            self.write(path, "x\n" * 50)
        self.commit()
        self.assertEqual(self.run_it(self.base), (0, ""))

    def test_a_push_that_adds_nothing_passes_while_over(self):
        self.write("scripts/a.sh", "x\n" * 50)
        over = self.commit()
        self.write("scripts/a.sh", "y\n" * 50)
        self.commit()
        self.assertEqual(self.run_it(over), (0, ""))

    def test_growth_on_the_base_is_not_this_pushs(self):
        self.git("checkout", "-q", "-b", "push")
        self.write("docs/a.md", "x\n")
        self.commit()
        self.git("checkout", "-q", "main")
        self.write("scripts/a.sh", "x\n" * 50)
        self.commit()
        self.git("checkout", "-q", "push")
        self.assertEqual(self.run_it("main"), (0, ""))

    def test_the_limit_only_goes_down(self):
        self.limit(self.own + 9)
        lower = self.commit()
        self.assertEqual(self.run_it(self.base), (0, ""))
        self.limit(self.own + 10)
        self.commit()
        code, err = self.run_it(lower)
        self.assertEqual(code, 1)
        self.assertIn("only goes down", err)

    def test_the_budget_cannot_be_deleted(self):
        (self.root / "scripts/script-budget.py").unlink()
        self.commit()
        self.assertEqual(self.run_it(self.base)[0], 1)

    def test_a_history_older_than_the_budget_passes(self):
        self.git("checkout", "-q", "--orphan", "old")
        self.git("rm", "-q", "-rf", ".")
        self.write("scripts/a.sh", "x\n")
        self.commit()
        self.assertEqual(self.run_it("HEAD"), (0, ""))

    def test_an_unreadable_base_fails(self):
        self.assertEqual(self.run_it("no-such-ref")[0], 1)


if __name__ == "__main__":
    unittest.main()
