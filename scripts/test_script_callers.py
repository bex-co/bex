"""script_callers.py refuses a script nothing runs unless it is registered, against a temp repo."""
import datetime
import importlib.util
import os
import pathlib
import subprocess
import tempfile
import unittest
from unittest import mock

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("script_callers", HERE / "script_callers.py")
callers = importlib.util.module_from_spec(spec)
spec.loader.exec_module(callers)
TODAY = datetime.date(2027, 1, 1)


class ScriptCallers(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.addCleanup(os.chdir, os.getcwd())
        os.chdir(tmp.name)
        self.git("init", "-q", "-b", "main")
        self.write(callers.REGISTRY, "# none\n")

    def git(self, *args):
        env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@t",
               "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@t"}
        subprocess.run(["git", *args], check=True, capture_output=True, env=env)

    def write(self, path, text="true\n"):
        file = pathlib.Path(path)
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(text)
        self.git("add", path)

    def commit(self):
        self.git("commit", "-q", "-m", "c")

    def found(self, base=None):
        return callers.problems(base, TODAY)

    def test_a_script_nothing_runs_is_refused_with_what_to_do(self):
        self.write("scripts/a.sh")
        [problem] = self.found()
        self.assertTrue(problem.startswith("scripts/a.sh: nothing runs it."), problem)
        self.assertIn("not committed", problem)

    def test_its_test_a_comment_and_a_runbook_are_no_callers(self):
        self.write("scripts/a.sh")
        self.write("scripts/a.test.sh", "bash scripts/a.sh\n")
        self.write("scripts/test_a.py", "run('scripts/a.sh')\n")
        self.write("Makefile", "# bash scripts/a.sh\n")
        self.write("docs/runbooks/a.md", "`bash scripts/a.sh`\n")
        self.assertEqual(len(self.found()), 1)

    def test_every_way_a_script_is_run_counts(self):
        self.write(".github/workflows/w.yml", "run: bash scripts/a.sh\nenv: scripts/leg-${LEG}.sh\n")
        self.write("scripts/a.sh", ". scripts/lib/b.sh\npython3 scripts/c.py\n")
        self.write("scripts/lib/b.sh")
        self.write("scripts/c.py", "import d_e\n")
        self.write("scripts/d_e.py", "")
        self.write("scripts/leg-one.sh")
        self.write(".claude/skills/s/SKILL.md", "Run `scripts/f.mjs`.\n")
        self.write("scripts/f.mjs")
        self.assertEqual(self.found(), [])

    def test_scripts_that_only_run_each_other_are_refused(self):
        self.write("scripts/a.sh", "bash scripts/b.sh\n")
        self.write("scripts/b.sh", "bash scripts/a.sh\n")
        self.assertEqual(len(self.found()), 2)

    def test_a_registered_script_and_what_it_calls_pass(self):
        self.write("scripts/a.sh", "bash scripts/b.sh\n")
        self.write("scripts/b.sh")
        self.write(callers.REGISTRY, "2027-06-30 scripts/a.sh After a change\n")
        self.assertEqual(self.found(), [])

    def test_registry_lines_that_no_longer_hold_are_refused(self):
        for name in ("late", "far", "run"):
            self.write(f"scripts/{name}.sh")
        self.write("Makefile", "\tbash scripts/run.sh\n")
        self.write(callers.REGISTRY, "2026-12-31 scripts/late.sh x\n2029-01-01 scripts/far.sh x\n"
                                     "2027-06-30 scripts/run.sh x\n2027-06-30 scripts/gone.sh x\nsoon scripts/bad.sh x\n"
                                     "2027-06-30 scripts/nouse.sh\n")
        problems = "\n".join(self.found())
        for text in ("late.sh was due", "far.sh is reviewed", "runs scripts/run.sh now", "gone.sh is no script",
                     ".txt:5: want", ".txt:6: want"):
            self.assertIn(text, problems)
        self.assertEqual(len(self.found()), 6)

    def test_a_push_answers_only_for_the_scripts_it_adds(self):
        self.write("scripts/old.sh")
        self.write(callers.REGISTRY, "2026-01-01 scripts/late.sh x\n")
        self.commit()
        self.git("tag", "base")
        self.write("scripts/old.sh", "echo changed\n")
        self.commit()
        self.assertEqual(self.found("base"), [])
        self.write("scripts/new.sh")
        self.commit()
        [problem] = self.found("base")
        self.assertIn("scripts/new.sh", problem)

    def test_a_push_that_adds_no_script_reads_no_callers(self):
        self.write("scripts/orphan.sh")
        self.commit()
        self.git("tag", "base")
        self.write("scripts/orphan.test.sh")
        self.write("docs/a.md", "a\n")
        self.commit()
        with mock.patch.object(callers, "names_by_file", side_effect=AssertionError("read every caller")):
            self.assertEqual(self.found("base"), [])


if __name__ == "__main__":
    unittest.main()
