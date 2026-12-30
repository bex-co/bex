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
"""Self-test for scripts/gitops_gate.py (ship-gates.sh's gate 34), against a throwaway repository whose two
scripts are stubs: each logs its run, prints its findings file and exits with the status that file starts with,
so a push and its base can disagree."""

import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
GATE = HERE / "gitops_gate.py"
sys.path.insert(0, str(HERE))
import gitops_gate  # noqa: E402

STUB = """name=${0##*/}
echo "$name $* LC_ALL=$LC_ALL RULES=$GITOPS_RULES_JOB $PWD" >>"$GATE_LOG"
[ ! -e "sleeps-$name" ] || sleep 30
[ -e "findings-$name" ] || exit 0
sed 1d "findings-$name"
exit "$(sed -n 1p "findings-$name")"
"""
MANIFEST = "deploy/gitops/base/app.yaml"


class Gate(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        root = pathlib.Path(os.path.realpath(self.tmp.name))
        self.repo, self.log, self.bin = root / "repo", root / "gate.log", root / "bin"
        self.bin.mkdir()
        for tool in (*gitops_gate.TOOLS, "promtool"):
            (self.bin / tool).write_text("#!/bin/sh\nexit 0\n")
            (self.bin / tool).chmod(0o755)
        self.git("init", "-q", "-b", "main", str(self.repo), cwd=root)
        self.write(gitops_gate.VALIDATE, ": scripts/ops/read.sh\n" + STUB)
        self.write(gitops_gate.RULES, STUB)
        self.write("scripts/ops/read.sh", "echo read\n")
        self.write("docs/other.txt", "one\n")
        self.write("deploy/gitops/base/rules/known_test.yml", "tests: []\n")
        self.write(MANIFEST, "kind: A\n")
        self.commit()

    def git(self, *args, cwd=None):
        return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false",
                               "-c", "core.hooksPath=/dev/null", *args], cwd=cwd or self.repo, check=True,
                              capture_output=True, text=True).stdout

    def write(self, path, text):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def commit(self):
        self.git("add", "-A")
        self.git("commit", "-qm", "c")

    def finds(self, script, status, *output):
        self.write(f"findings-{os.path.basename(script)}", "\n".join([str(status), *output, ""]))

    def push(self, *args, **env):
        """The gate on a push of one more change to a manifest: its exit status and stderr."""
        self.write(MANIFEST, (self.repo / MANIFEST).read_text() + "x: y\n")
        self.commit()
        return self.gate(*args, **env)

    def gate(self, *args, **env):
        self.log.write_text("")
        done = subprocess.run([sys.executable, "-B", str(GATE), *args, "HEAD~1"], cwd=self.repo,
                              input=self.git("diff", "--name-only", "HEAD~1", "HEAD"), capture_output=True, text=True,
                              env={**os.environ, "PATH": f"{self.bin}:{os.environ['PATH']}", "GATE_LOG": str(self.log),
                                   **env})
        return done.returncode, done.stderr

    def ran(self):
        return self.log.read_text()

    def test_a_clean_push_runs_the_checks_and_the_rule_tests_it_can_break(self):
        code, err = self.push()
        self.assertEqual(code, 0, err)
        since = self.git("rev-parse", "HEAD~1").strip()
        self.assertIn(f"gitops-validate.sh  LC_ALL=C RULES=1 {self.repo}\n", self.ran())
        self.assertIn(f"gitops-alert-rules.sh --changed {since} LC_ALL=C RULES=1 {self.repo}\n", self.ran())
        self.assertEqual(self.ran().count("\n"), 2, "a passing push ran the merge base")

    def test_only_what_the_checks_read_starts_them(self):
        for path, starts in (("docs/other.txt", False), ("deploy/gitops/README.md", False), ("scripts/ops/read.sh", True),
                             ("lego/operator/config/a.yaml", True)):
            with self.subTest(path):
                old = (self.repo / path).read_text() if (self.repo / path).exists() else ""
                self.write(path, old + "# more\n")
                self.commit()
                code, err = self.gate()
                self.assertEqual(code, 0, err)
                self.assertEqual("gitops-validate.sh" in self.ran(), starts)

    def test_deleting_a_file_the_checks_read_starts_them(self):
        (self.repo / "scripts/ops/read.sh").unlink()
        self.commit()
        self.gate()
        self.assertIn("gitops-validate.sh", self.ran())

    def test_a_check_the_push_breaks_refuses_it_with_its_message(self):
        self.finds(gitops_gate.VALIDATE, 1, "==> earlier", "PASS: earlier", "==> volumes", "got 3, want 4",
                   "FAIL: the volume is wrong", "==> later", "FAIL: see errors above")
        code, err = self.push()
        self.assertEqual(code, 1, err)
        self.assertIn(f"run it with: GITOPS_RULES_JOB=1 bash {gitops_gate.VALIDATE}", err)
        self.assertIn("  ==> volumes\n  got 3, want 4\n  FAIL: the volume is wrong\n", err)
        self.assertNotIn("earlier", err)
        code, err = self.gate("--yq-dir", "/pinned yq")
        self.assertEqual(code, 1, err)
        self.assertIn(f'run it with: PATH="/pinned yq:$PATH" GITOPS_RULES_JOB=1 bash {gitops_gate.VALIDATE}', err)
        self.assertEqual(self.git("worktree", "list").count("\n"), 1, "the base's worktree was left")

    def test_a_check_that_crashes_without_a_message_refuses_the_push(self):
        self.finds(gitops_gate.VALIDATE, 5, "==> volumes", "yq: bad file")
        code, err = self.push()
        self.assertEqual(code, 1, err)
        self.assertIn("yq: bad file", err)

    def test_a_failure_main_has_warns_and_hides_no_new_one(self):
        old = ("Traceback:", "AssertionError: 3 volumes", "FAIL: the volume is wrong")
        self.finds(gitops_gate.VALIDATE, 1, *old, "FAIL: see errors above")
        self.commit()
        code, err = self.push()
        self.assertEqual(code, 0, err)
        self.assertIn("warning: scripts/gitops-validate.sh fails at the merge base too", err)
        self.finds(gitops_gate.VALIDATE, 1, *old, "FAIL: the port is wrong", "FAIL: see errors above")
        code, err = self.push()
        self.assertEqual(code, 1, err)
        self.assertIn("FAIL: the port is wrong", err)
        # Nor behind the same last line: another assertion is another failure.
        self.finds(gitops_gate.VALIDATE, 1, "Traceback:", "AssertionError: 4 volumes", *old[2:], "FAIL: see errors above")
        self.assertEqual(self.push()[0], 1)

    def test_a_failing_rule_test_runs_alone_at_the_merge_base(self):
        failing = ("FAIL known_test.yml 1.5s", "    alertname: A, time: 5m,", "        exp:[1] got:[2]",
                   "==> 1 rule-test files in 2s, 8 at a time", "FAIL: alerting rules do not test clean in known_test.yml")
        self.finds(gitops_gate.RULES, 1, *failing)
        code, err = self.push()
        self.assertEqual(code, 1, err)
        self.assertIn("exp:[1] got:[2]", err)
        self.assertIn("gitops-alert-rules.sh known_test.yml ", self.ran())
        # Main's own failure warns however long the test took; another result of the same test does not.
        self.finds(gitops_gate.RULES, 1, "FAIL known_test.yml 9.1s", *failing[1:])
        code, err = self.push()
        self.assertEqual(code, 0, err)
        self.finds(gitops_gate.RULES, 1, *failing[:2], "        exp:[1] got:[3]", *failing[3:])
        self.assertEqual(self.push()[0], 1)

    def test_a_test_the_base_lacks_does_not_run_every_test_there(self):
        self.write("deploy/gitops/base/rules/new_test.yml", "tests: []\n")
        self.finds(gitops_gate.RULES, 1, "FAIL new_test.yml 1.5s")
        code, err = self.push()
        self.assertEqual(code, 1, err)
        self.assertIn("gitops-alert-rules.sh --changed HEAD ", self.ran())

    def test_what_this_machine_cannot_check_warns(self):
        self.finds(gitops_gate.VALIDATE, 0, "WARN: PyYAML is not installed, so not checked: the node fence")
        code, err = self.push()
        self.assertEqual(code, 0, err)
        self.assertIn("ship-gates: warning: PyYAML is not installed, so not checked: the node fence", err)
        self.finds(gitops_gate.VALIDATE, 75, "WARN: the network failed for the zot chart, so not checked: zot.sh")
        code, err = self.push()
        self.assertEqual(code, 0, err)
        self.assertIn("warning: the network failed for the zot chart", err)
        self.assertEqual(self.ran().count("gitops-validate.sh"), 1, "a network failure ran the merge base")
        self.write("sleeps-gitops-validate.sh", "")
        code, err = self.push("--timeout", "1")
        self.assertEqual(code, 0, err)
        self.assertIn("warning: scripts/gitops-validate.sh did not end in 1s", err)

    def test_a_machine_without_the_tools_warns_and_runs_nothing(self):
        tools = self.bin.parent / "few"
        tools.mkdir()
        for tool in ("git", "bash", "sh"):
            (tools / tool).symlink_to(subprocess.run(["which", tool], capture_output=True, text=True).stdout.strip())
        self.finds(gitops_gate.VALIDATE, 1, "FAIL: x")
        code, err = self.push(PATH=str(tools))
        self.assertEqual(code, 0, err)
        self.assertRegex(err, r"warning: kubectl, helm, .* not installed here, so no GitOps check ran")
        self.assertEqual(self.ran(), "")


if __name__ == "__main__":
    unittest.main()
