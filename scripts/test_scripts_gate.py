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
"""Self-test for scripts/scripts_gate.py (ship-gates.sh's gate 32), against a throwaway repository whose
checks are stubs: each logs its run and fails with the lines of its findings file, so a push and its base
can disagree."""

import os
import pathlib
import signal
import subprocess
import sys
import tempfile
import time
import unittest

HERE = pathlib.Path(__file__).resolve().parent
GATE = HERE / "scripts_gate.py"
sys.path.insert(0, str(HERE))
import scripts_gate  # noqa: E402

STUBS = {
    "bash": 'f="findings/${0##*/}"; echo "${0##*/} $* $PWD" >>"$GATE_LOG"\n'
            '[ -z "${1:-}" ] || cat >>"$GATE_LOG"\n[ ! -s "$f" ] || { cat "$f"; exit 1; }\n',
    "python3": 'import os, sys\nname = os.path.basename(sys.argv[0])\nprint("scripts/listed.test.sh")\n'
               'open(os.environ["GATE_LOG"], "a").write(f"{name} {os.getcwd()}\\n")\n'
               'lines = open(f"findings/{name}").read() if os.path.exists(f"findings/{name}") else ""\n'
               'sys.stderr.write(lines)\nsys.exit(1 if lines else 0)\n',
    "node": 'import fs from "fs";\nimport path from "path";\nconst name = path.basename(process.argv[1]);\n'
            'fs.appendFileSync(process.env.GATE_LOG, `${name} ${process.cwd()}\\n`);\n'
            'const f = `findings/${name}`, lines = fs.existsSync(f) ? fs.readFileSync(f, "utf8") : "";\n'
            'process.stdout.write(lines); process.exit(lines ? 1 : 0);\n',
}
CHECK_FILES = {"scripts/script_callers.py": "python3", "scripts/run_tests.py": "python3",
               "scripts/skill-layout-validate.sh": "bash", "scripts/skills-lock-validate.mjs": "node",
               "scripts/platform-deprecations-validate.sh": "bash", "scripts/ci-schedule-drift.sh": "bash",
               "scripts/build-toolchain-freshness.sh": "bash", "scripts/github-actions-validate.sh": "bash",
               "scripts/image-pin-validate.sh": "bash", "scripts/shellcheck-validate.sh": "bash",
               "scripts/ops/install-hcloud-csi.sh": "bash", "scripts/image_context_guard.py": "python3"}


class Gate(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = pathlib.Path(os.path.realpath(self.tmp.name), "repo")
        self.log = pathlib.Path(self.tmp.name, "gate.log")
        self.git("init", "-q", "-b", "main", str(self.repo), cwd=self.tmp.name)
        for path, lang in CHECK_FILES.items():
            self.write(path, STUBS[lang])
        self.workflow(*CHECK_FILES)
        self.write("findings/.keep", "")
        self.write("scripts/tool.sh", "echo tool\n")
        self.commit("base")

    def tearDown(self):
        self.tmp.cleanup()

    def git(self, *args, cwd=None):
        return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false",
                               "-c", "core.hooksPath=/dev/null", *args], cwd=cwd or self.repo, check=True,
                              capture_output=True, text=True).stdout

    def write(self, path, text):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def workflow(self, *files):
        """A scripts.yml whose steps run these checks."""
        self.write(scripts_gate.WORKFLOW, "jobs:\n  test:\n    steps:\n"
                   + "".join(f"      - run: {lang} {path}\n" for path, lang in CHECK_FILES.items() if path in files))

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-qm", message)

    def gate(self, *args, env=None, timeout=120):
        """The gate on the push base..HEAD: its exit status and stderr."""
        changed = self.git("diff", "--name-only", "HEAD~1...HEAD")
        done = subprocess.run([sys.executable, "-B", str(GATE), *args, "HEAD~1"], cwd=self.repo, input=changed,
                              capture_output=True, text=True, timeout=timeout,
                              env={**os.environ, "GATE_LOG": str(self.log), **(env or {})})
        return done.returncode, done.stderr

    def ran(self):
        return self.log.read_text() if self.log.exists() else ""

    def test_a_clean_push_runs_every_check_once_in_its_tree(self):
        self.write("scripts/tool.sh", "echo changed\n")
        self.commit("change a script")
        code, err = self.gate()
        self.assertEqual(code, 0, err)
        log = self.ran()
        for path in CHECK_FILES:
            if path not in ("scripts/ops/install-hcloud-csi.sh", "scripts/image_context_guard.py"):
                self.assertIn(f"{os.path.basename(path)} ", log)
        self.assertIn(f"skill-layout-validate.sh  {self.repo}", log)
        # The pin guard reads only the changed files, given on stdin.
        self.assertIn("image-pin-validate.sh --changed", log)
        self.assertIn("scripts/tool.sh\n", log)
        # The CSI pin step runs only when its file exists, as in scripts.yml.
        self.assertNotIn("install-hcloud-csi.sh", log)
        self.assertIn("passed", err)

    def test_the_actions_guard_and_shellcheck_run_only_for_what_they_read_and_the_csi_pin_with_its_file(self):
        self.write("deploy/hcloud-csi/reviewed.values.json", "{}\n")
        self.commit("a values file")
        code, err = self.gate()
        self.assertEqual(code, 0, err)
        self.assertNotIn("github-actions-validate.sh", self.ran())
        self.assertNotIn("shellcheck-validate.sh", self.ran())
        self.assertIn("install-hcloud-csi.sh validate-pin", self.ran())

    def test_the_image_context_guard_runs_for_a_push_that_changes_what_the_images_build_from(self):
        self.write("deploy/x.yaml", "a: b\n")
        self.commit("no Go module")
        code, err = self.gate()
        self.assertEqual(code, 0, err)
        self.assertNotIn("image_context_guard.py", self.ran())
        self.write("lego/backend/internal/x/texts.json", "{}\n")
        self.write("findings/image_context_guard.py", "lego/backend/internal/x/x.go:37 embeds texts.json\n")
        self.commit("an embedded file .dockerignore leaves out")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        self.assertIn("Image build context holds every embedded file fails, and passes at the merge base: fix it and "
                      "amend (run it with: python3 -B scripts/image_context_guard.py)", err)
        self.assertIn("lego/backend/internal/x/x.go:37 embeds texts.json", err)

    def test_a_check_the_push_breaks_refuses_it_naming_the_new_line(self):
        self.write("findings/skill-layout-validate.sh", "FAIL: skill x has no description\n")
        self.commit("break the layout")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        self.assertIn("Skill layout consistency fails, and passes at the merge base: fix it and amend (run it with: "
                      "bash scripts/skill-layout-validate.sh)", err)
        self.assertIn("FAIL: skill x has no description", err)
        self.assertEqual(subprocess.run(["git", "worktree", "list"], cwd=self.repo, capture_output=True,
                                        text=True).stdout.count("\n"), 1, "the base's worktree was left")
        # Its sparse checkout leaves the repository's shared config as it was.
        self.assertEqual(subprocess.run(["git", "config", "--get-regexp", "^extensions\\.|^core\\.sparse"],
                                        cwd=self.repo, capture_output=True, text=True).stdout, "")

    def test_a_failure_the_base_has_warns_even_moved_and_hides_no_new_one(self):
        self.write("findings/platform-deprecations-validate.sh", "lego/a.go:3:barmanObjectStore\n")
        self.commit("main is red")
        self.write("findings/platform-deprecations-validate.sh", "lego/a.go:9:barmanObjectStore\n")
        self.commit("an unrelated push moves the line")
        code, err = self.gate()
        self.assertEqual(code, 0, err)
        self.assertIn("warning: Retired platform paths remain absent fails at the merge base too", err)
        self.write("findings/platform-deprecations-validate.sh",
                   "lego/a.go:9:barmanObjectStore\nlego/b.go:1:barmanObjectStore\n")
        self.commit("a new finding beside it")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        self.assertIn("fails on what its run at the merge base does not print", err)
        self.assertIn("lego/b.go:barmanObjectStore", err)
        self.assertNotIn("lego/a.go:barmanObjectStore", err.split("does not print")[1])
        # The tests run_tests.py --list names on stdout are no finding, unlike its tables' on stderr.
        self.write("findings/run_tests.py", "FAIL: ELSEWHERE lists scripts/gone.test.sh\n")
        self.commit("break the test tables")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        self.assertIn("Script tests fails, and passes at the merge base: fix it and amend (run it with: "
                      "python3 -B scripts/run_tests.py --list)", err)
        self.assertNotIn("listed.test.sh", err)

    def test_the_pin_guard_at_the_base_reads_the_changed_files_or_all_of_a_copy_older_than_that(self):
        self.write("findings/image-pin-validate.sh", "  x.yaml\tnginx:1\tmanifest\n")
        self.commit("unpin")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        runs = [line for line in self.ran().splitlines() if line.startswith("image-pin-validate.sh")]
        self.assertEqual(len(runs), 3, runs)  # the push's run, its run alone, the base's
        self.assertIn("--changed", runs[0])
        self.assertIn("--changed", runs[1])
        self.assertNotIn("--changed", runs[2], "a base copy without --changed scans the whole tree")
        self.assertIn("scripts-gate-", runs[2])
        self.git("reset", "-q", "--hard", "HEAD~1")
        self.write("scripts/image-pin-validate.sh", STUBS["bash"] + "# knows --changed\n")
        self.commit("a guard that knows --changed")
        self.write("findings/image-pin-validate.sh", "  x.yaml\tnginx:1\tmanifest\n")
        self.commit("unpin")
        self.log.unlink()
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        runs = [line for line in self.ran().splitlines() if line.startswith("image-pin-validate.sh")]
        self.assertIn("--changed", runs[2])

    def test_a_check_the_base_does_not_run_is_the_pushs_and_one_scripts_yml_does_not_run_is_none(self):
        others = [path for path in CHECK_FILES if path != "scripts/ci-schedule-drift.sh"]
        self.workflow(*others)
        self.write("findings/ci-schedule-drift.sh", "FAIL: no window\n")
        self.commit("a failing check scripts.yml does not run yet")
        code, err = self.gate()
        self.assertEqual(code, 0, err)
        self.assertNotIn("ci-schedule-drift.sh validate", self.ran())
        self.workflow(*CHECK_FILES)
        self.commit("scripts.yml runs it")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        self.assertIn("CI schedule-drift windows fails, and the merge base does not run scripts/ci-schedule-drift.sh, so it is this push's own",
                      err)

    def test_a_test_the_push_breaks_refuses_it_and_one_the_base_fails_too_warns(self):
        self.write("scripts/tool.test.sh", "[ ! -e scripts/broken ]\n")
        self.commit("a test")
        self.write("scripts/broken", "")
        self.write("scripts/tool.sh", "echo broken\n")
        self.commit("break the tool")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        self.assertIn("scripts/tool.test.sh fails, and passes at the merge base: fix it and amend (run it with: "
                      "bash scripts/tool.test.sh)", err)
        self.write("scripts/tool.sh", "echo broken again\n")
        self.commit("touch the broken tool")
        code, err = self.gate()
        self.assertEqual(code, 0, err)
        self.assertIn("warning: scripts/tool.test.sh fails at the merge base too", err)

    def test_a_new_failing_test_is_the_pushs_and_a_flaky_one_warns(self):
        self.write("scripts/tool.test.sh", "exit 1\n")
        self.commit("a failing test")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        self.assertIn("scripts/tool.test.sh fails, and the merge base does not run scripts/tool.test.sh", err)
        self.assertNotIn("checking those at the merge base", err, "a test the base lacks needs no checkout of it")
        counter = pathlib.Path(self.tmp.name, "runs")
        self.write("scripts/tool.test.sh", f'echo run >>"{counter}"\n[ "$(wc -l <"{counter}")" -gt 1 ]\n')
        self.commit("a flaky test")
        code, err = self.gate()
        self.assertEqual(code, 0, err)
        self.assertIn("warning: scripts/tool.test.sh failed, then passed when run again alone", err)

    def test_tests_get_no_gate_environment_and_no_tests_runs_none(self):
        seen = pathlib.Path(self.tmp.name, "env")
        self.write("scripts/tool.test.sh", f'echo "${{GOFLAGS:-}}|${{KUBECONFIG:-}}|${{BEX_SHIP_GATES_TREE:-}}|'
                                           f'${{BEX_OTHER:-}}" >"{seen}"\n')
        self.commit("a test that reads its environment")
        code, err = self.gate(env={"GOFLAGS": "-trimpath", "KUBECONFIG": "/live", "BEX_SHIP_GATES_TREE": "/t",
                                   "BEX_OTHER": "kept"})
        self.assertEqual(code, 0, err)
        self.assertEqual(seen.read_text(), "|||kept\n")
        seen.unlink()
        code, err = self.gate("--no-tests")
        self.assertEqual(code, 0, err)
        self.assertFalse(seen.exists(), "--no-tests ran a test")
        self.assertIn("and 0 script tests", err)

    def test_the_slowest_tests_are_named_with_their_command_and_not_run(self):
        self.write("scripts/ship-gates.test.sh", "exit 1\n")
        self.commit("the slowest test")
        self.write("scripts/ship-gates.sh", "echo gate\n")
        self.commit("change the gate")
        code, err = self.gate()
        self.assertEqual(code, 0, err)
        self.assertIn("skipped scripts/ship-gates.test.sh, one of the slowest script tests", err)
        self.assertIn("run it by hand: bash scripts/ship-gates.test.sh", err)

    def test_a_slow_test_in_by_reads_runs_for_a_file_it_names_and_refuses_the_push_it_fails(self):
        # 2bc552ffcd changed the hetzner-caph overlay alone and turned clusterapi-validate.test.sh red in CI.
        self.write("infra/overlay.yaml", "ok\n")
        self.write("scripts/clusterapi-validate.test.sh",
                   'root="$(cd "$(dirname "$0")/.." && pwd)"\ngrep -qx ok "$root/infra/overlay.yaml"\n')
        self.commit("the overlay's test")
        self.write("infra/overlay.yaml", "broken\n")
        self.commit("break the overlay")
        code, err = self.gate()
        self.assertEqual(code, 1, err)
        self.assertNotIn("skipped scripts/clusterapi-validate.test.sh", err)
        self.assertIn("scripts/clusterapi-validate.test.sh fails, and passes at the merge base: fix it and amend "
                      "(run it with: bash scripts/clusterapi-validate.test.sh)", err)

    def test_a_hung_test_is_killed_with_what_it_started(self):
        pids = pathlib.Path(self.tmp.name, "pids")
        self.write("scripts/tool.test.sh", f'sleep 60 & echo $! >>"{pids}"\nwait\n')
        self.commit("a test that hangs")
        started = time.monotonic()
        code, err = self.gate("--timeout", "5")
        self.assertEqual(code, 1, err)
        self.assertLess(time.monotonic() - started, 45)
        self.assertIn("still running after 5s; killed", err)
        for pid in pids.read_text().split():
            with self.assertRaises(ProcessLookupError, msg=f"sleep {pid} outlived its test"):
                os.kill(int(pid), 0)

    def test_a_stopped_gate_ends_its_tests(self):
        pids = pathlib.Path(self.tmp.name, "pids")
        self.write("scripts/tool.test.sh", f'sleep 60 & echo $! >>"{pids}"\nwait\n')
        self.commit("a test that hangs")
        changed = self.git("diff", "--name-only", "HEAD~1...HEAD")
        proc = subprocess.Popen([sys.executable, "-B", str(GATE), "HEAD~1"], cwd=self.repo, stdin=subprocess.PIPE,
                                stderr=subprocess.DEVNULL, text=True, env={**os.environ, "GATE_LOG": str(self.log)})
        proc.stdin.write(changed)
        proc.stdin.close()
        deadline = time.monotonic() + 30
        while not pids.exists() and time.monotonic() < deadline:
            time.sleep(0.1)
        proc.send_signal(signal.SIGTERM)
        self.assertEqual(proc.wait(30), 128 + signal.SIGTERM)
        for pid in pids.read_text().split():
            with self.assertRaises(ProcessLookupError, msg=f"sleep {pid} outlived the gate"):
                os.kill(int(pid), 0)


class RealTree(unittest.TestCase):
    def test_every_step_of_scripts_yml_runs_here_or_is_placed(self):
        workflow = (HERE.parent / scripts_gate.WORKFLOW).read_text()
        steps = {line.split("- name:", 1)[1].strip().strip("\"'") for line in workflow.splitlines()
                 if line.strip().startswith("- name:")}
        jobs, _ = scripts_gate.plan(["scripts/x.sh", "lego/x.go"], set(), HERE.parent, tests=False)
        here = {job.name for job in jobs}
        self.assertEqual(len(here), len(scripts_gate.CHECKS) + 5, "a check scripts.yml no longer runs")
        self.assertEqual(steps - here - scripts_gate.NOT_HERE.keys(), set(), "a step neither runs here nor is placed")
        self.assertEqual((here | scripts_gate.NOT_HERE.keys()) - steps, set(), "a check or placement names no step")


class Lines(unittest.TestCase):
    def test_line_numbers_tree_and_temporary_paths_and_durations_do_not_count(self):
        tree = pathlib.Path("/w/tree")
        one = scripts_gate.lines("/w/tree/a.sh:3: bad\n/tmp/x.1/f gone\nok (1.5s)\n", tree)
        other = scripts_gate.lines("/w/tree/a.sh:12: bad\n/var/folders/q/T/y/f gone\nok (20s)\n", tree)
        self.assertEqual(one, other)
        self.assertNotEqual(scripts_gate.lines("a.sh: bad\n", tree), scripts_gate.lines("b.sh: bad\n", tree))


if __name__ == "__main__":
    unittest.main()
