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
"""Self-test for scripts/run_tests.py, against throwaway repositories."""

import contextlib
import importlib.util
import io
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("run_tests", HERE / "run_tests.py")
rt = importlib.util.module_from_spec(spec)
sys.modules["run_tests"] = rt
spec.loader.exec_module(rt)


class Kind(unittest.TestCase):
    def test_the_three_patterns_under_scripts(self):
        self.assertEqual(rt.kind("scripts/a.test.sh"), "bash")
        self.assertEqual(rt.kind("scripts/ops/test_a.py"), "python")
        self.assertEqual(rt.kind("scripts/a.test.mjs"), "node")
        for path in ("scripts/a.sh", "scripts/a_test.py", "scripts/a-test.sh", "scripts/lib/a.py",
                     "lego/x/a.test.sh", "deploy/test_a.py", "scripts/test_a.json"):
            self.assertIsNone(rt.kind(path), path)


class Repo(unittest.TestCase):
    """A throwaway repository with a few tests and the tables cleared."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = pathlib.Path(self.tmp.name)
        subprocess.run(["git", "init", "-q"], cwd=self.repo, check=True)
        self.write("scripts/pass.test.sh", "echo passed-output\n")
        self.write("scripts/fail.test.sh", "echo failed-output; exit 3\n")
        self.write("scripts/test_unit.py", "import unittest\n\nclass T(unittest.TestCase):\n"
                   "    def test_ok(self):\n        pass\n")
        self.write("scripts/gitops.sh", "bash scripts/elsewhere.test.sh\n")
        self.write(".github/workflows/gitops.yml", "on:\n  push:\n    paths: [scripts/gitops.sh]\n"
                   "jobs:\n  render:\n    steps:\n      - run: bash scripts/gitops.sh\n")
        self.write("scripts/elsewhere.test.sh", "exit 1\n")
        self.write("scripts/manual.test.sh", "exit 1\n")
        for table in ("ELSEWHERE", "MANUAL"):
            patcher = mock.patch.dict(getattr(rt, table), {}, clear=True)
            patcher.start()
            self.addCleanup(patcher.stop)
        patcher = mock.patch.object(rt, "BY_READS", ())
        patcher.start()
        self.addCleanup(patcher.stop)
        rt.ELSEWHERE["scripts/elsewhere.test.sh"] = "scripts/gitops.sh"
        rt.MANUAL["scripts/manual.test.sh"] = "needs a person"

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, path, text):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def tracked(self):
        subprocess.run(["git", "add", "-A"], cwd=self.repo, check=True)
        return subprocess.run(["git", "ls-files"], cwd=self.repo, capture_output=True, text=True,
                              check=True).stdout.split()

    def main(self, *argv):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err), \
                mock.patch.dict(os.environ, {"GITHUB_ACTIONS": ""}):
            self.tracked()
            rc = rt.main(["--repo", str(self.repo), *argv])
        return rc, out.getvalue(), err.getvalue()


class Select(Repo):
    def test_other_jobs_and_people_run_the_listed_tests(self):
        self.assertEqual(rt.selected(self.tracked()),
                         ["scripts/fail.test.sh", "scripts/pass.test.sh", "scripts/test_unit.py"])
        self.assertEqual(rt.problems(self.repo, self.tracked()), [])

    def test_list_and_filters(self):
        self.assertEqual(self.main("--list"),
                         (0, "scripts/fail.test.sh\nscripts/pass.test.sh\nscripts/test_unit.py\n", ""))
        self.assertEqual(self.main("--list", "pass", "unit")[:2],
                         (0, "scripts/pass.test.sh\nscripts/test_unit.py\n"))
        rc, _, err = self.main("--list", "nothing-matches")
        self.assertEqual(rc, 2)
        self.assertIn("no test path contains nothing-matches", err)


class Changed(Repo):
    """--changed: the tests a push can break, by name and by what they run (ship-gates.sh's gate 32)."""

    def changed(self, *paths):
        return rt.changed(self.repo, self.tracked(), paths)

    def test_a_test_runs_for_its_own_change_or_its_same_named_script_beside_it(self):
        self.write("scripts/unit.py", "")
        self.write("scripts/dash-name.sh", "")
        self.write("scripts/test_dash_name.py", "")
        self.assertEqual(self.changed("scripts/pass.test.sh"), (["scripts/pass.test.sh"], []))
        self.assertEqual(self.changed("scripts/unit.py"), (["scripts/test_unit.py"], []))
        self.assertEqual(self.changed("scripts/dash-name.sh"), (["scripts/test_dash_name.py"], []))
        # A test split into parts answers for its script in each of them.
        self.write("scripts/dash-name.test.sh", "")
        self.write("scripts/dash-name.more.test.sh", "")
        self.assertEqual(self.changed("scripts/dash-name.sh"),
                         (["scripts/dash-name.more.test.sh", "scripts/dash-name.test.sh", "scripts/test_dash_name.py"], []))
        # Nothing under scripts/ and nothing a test runs: no test.
        self.assertEqual(self.changed("docs/a.md", "lego/x.go"), ([], []))

    def test_a_test_with_no_same_named_script_beside_it_runs_for_a_script_it_runs(self):
        self.write("scripts/helper.sh", "")
        self.write("scripts/other.sh", "")
        self.write("scripts/drives.test.sh", 'bash "$root/scripts/helper.sh"\ngrep -q x scripts/other.sh\n')
        self.assertEqual(self.changed("scripts/helper.sh")[0], ["scripts/drives.test.sh"])
        self.assertEqual(self.changed("scripts/other.sh")[0], [], "a file a test only reads selects nothing")
        # A library elsewhere is no script beside the test: what the test sources and runs selects it.
        self.write("scripts/ops/lib/drives.sh", "")
        self.write("scripts/ops/fetch.sh", "")
        self.write("scripts/ops/drives.test.sh", '. "$here/lib/drives.sh"\nbash scripts/ops/fetch.sh\n')
        self.assertEqual(self.changed("scripts/ops/lib/drives.sh")[0], ["scripts/ops/drives.test.sh"])
        self.assertEqual(self.changed("scripts/ops/fetch.sh")[0], ["scripts/ops/drives.test.sh"])
        # A test with a script of its own answers for that script, not for every one it runs.
        self.write("scripts/pass.sh", "")
        self.write("scripts/pass.test.sh", "bash scripts/helper.sh\n")
        self.assertNotIn("scripts/pass.test.sh", self.changed("scripts/helper.sh")[0])

    def test_any_change_under_scripts_runs_the_whole_tree_tests_and_the_slowest_never_run(self):
        for test in rt.WHOLE_TREE + ("scripts/ship-gates.test.sh",):
            self.write(test, "")
        self.write("scripts/ship-gates.sh", "")
        self.assertEqual(self.changed("scripts/ship-gates.sh"), (sorted(rt.WHOLE_TREE), ["scripts/ship-gates.test.sh"]))
        self.assertEqual(self.changed("docs/a.md"), ([], []))
        # A test another job or a person runs is never this one's.
        self.assertEqual(self.changed("scripts/elsewhere.test.sh", "scripts/manual.test.sh")[0], sorted(rt.WHOLE_TREE))

    def test_a_by_reads_test_runs_for_a_file_it_or_its_script_names_and_no_other_test_does(self):
        slow = "scripts/clusterapi-validate.test.sh"
        for path in ("infra/x.yaml", "lego/y.go", "docs/a.md"):
            self.write(path, "")
        self.write(slow, 'cp "$root/infra/x.yaml" "$tmp/x.yaml"\n')
        self.write("scripts/clusterapi-validate.sh", "grep -q x lego/y.go\n")
        self.write("scripts/ship-gates.test.sh", 'cp "$root/infra/x.yaml" "$tmp/x.yaml"\n')
        with mock.patch.object(rt, "BY_READS", (slow,)):
            for path in ("infra/x.yaml", "lego/y.go", "scripts/clusterapi-validate.sh", slow):
                self.assertEqual(self.changed(path), ([slow], []), path)
            self.assertEqual(self.changed("docs/a.md"), ([], []))
            # A slow test outside BY_READS still runs only by name, and is left to CI even then.
            self.assertNotIn("scripts/ship-gates.test.sh", sum(self.changed("infra/x.yaml"), []))
            self.assertEqual(self.changed("scripts/ship-gates.test.sh"), ([], ["scripts/ship-gates.test.sh"]))
        self.assertEqual(self.changed("infra/x.yaml"), ([], []), "outside BY_READS, a file it reads selects nothing")
        # A fast one too, and a test beside it that names the same file does not come along.
        self.write("scripts/pass.test.sh", 'cp "$root/infra/x.yaml" "$tmp/x.yaml"\n')
        self.write("scripts/fail.test.sh", 'cp "$root/infra/x.yaml" "$tmp/x.yaml"\n')
        with mock.patch.object(rt, "BY_READS", ("scripts/pass.test.sh",)):
            self.assertEqual(self.changed("infra/x.yaml"), (["scripts/pass.test.sh"], []))
            self.assertEqual(self.changed("docs/a.md"), ([], []))

    def test_the_cli_reads_paths_on_stdin_and_names_each_slow_test_with_its_command(self):
        self.write("scripts/ship-gates.test.sh", "exit 1\n")
        self.write("scripts/ship-gates.sh", "")
        with mock.patch("sys.stdin", io.StringIO("scripts/ship-gates.sh\nscripts/pass.test.sh\n")):
            rc, out, err = self.main("--changed")
        self.assertEqual(rc, 0, err)
        self.assertIn("PASS scripts/pass.test.sh", out)
        self.assertNotIn("fail.test.sh", out)
        self.assertIn("run-tests: skipped scripts/ship-gates.test.sh, one of the slowest tests", err)
        self.assertIn("run it by hand: bash scripts/ship-gates.test.sh", err)


class Shard(Repo):
    """scripts.yml runs the tests as three jobs: each test in exactly one, and the slow ones apart."""

    def test_every_test_runs_in_exactly_one_shard_and_the_slowest_are_dealt_apart(self):
        tests = [f"scripts/t{i:02d}.test.sh" for i in range(30)] + ["scripts/big.test.sh", "scripts/huge.test.sh"]
        with mock.patch.dict(rt.SLOWEST, {"scripts/huge.test.sh": 100, "scripts/big.test.sh": 90}, clear=True), \
                mock.patch.object(rt, "CHECKS", 0):
            one, two = rt.shard(tests, 1, 2), rt.shard(tests, 2, 2)
            self.assertEqual(sorted(one + two), sorted(tests))
            self.assertFalse(set(one) & set(two))
            self.assertIn("scripts/huge.test.sh", one)
            self.assertIn("scripts/big.test.sh", two)
            seconds = [sum(rt.SLOWEST.get(t, rt.SECONDS) for t in s) for s in (one, two)]
            self.assertLessEqual(abs(seconds[0] - seconds[1]), 100)
        self.assertEqual(rt.shard(tests, 1, 1), sorted(tests))
        # A slow test --changed still runs counts at its own time too.
        with mock.patch.dict(rt.SLOWEST, {}, clear=True), mock.patch.dict(rt.SLOW, {tests[0]: 1000}, clear=True), \
                mock.patch.object(rt, "CHECKS", 0):
            self.assertEqual(rt.shard(tests, 1, 2), [tests[0]])

    def test_the_last_shard_holds_less_by_the_checks_its_job_runs_first(self):
        """scripts.yml's test job runs its checks before its tests, for about CHECKS seconds more than the other
        jobs take to start theirs: the shares then end together (w37/094)."""
        tests = [f"scripts/t{i:03d}.test.sh" for i in range(200)] + ["scripts/big.test.sh", "scripts/huge.test.sh"]
        with mock.patch.dict(rt.SLOWEST, {"scripts/huge.test.sh": 100, "scripts/big.test.sh": 90}, clear=True), \
                mock.patch.dict(rt.SLOW, {}, clear=True), mock.patch.object(rt, "CHECKS", 60):
            shards = [rt.shard(tests, k, 3) for k in (1, 2, 3)]
            self.assertEqual(sorted(sum(shards, [])), sorted(tests))
            # Four tests at a time, so CHECKS seconds of the job are four times that many of the tests'.
            seconds = [sum(rt.expected(t) for t in s) for s in shards]
            ends = [seconds[0], seconds[1], seconds[2] + 60 * 4]
            self.assertLessEqual(max(ends) - min(ends), rt.SECONDS, ends)
            self.assertNotIn("scripts/huge.test.sh", shards[2])
            self.assertNotIn("scripts/big.test.sh", shards[2])
        # One shard has no other to share with.
        self.assertEqual(rt.shard(tests, 1, 1), sorted(tests))

    def test_scripts_yml_runs_every_shard_once_and_the_last_where_the_checks_run(self):
        """A job added, dropped or given another count would leave tests unrun or run twice, unseen."""
        workflow = (HERE.parent / ".github/workflows/scripts.yml").read_text()
        jobs = {}
        for name, body in re.findall(r"(?m)^  ([\w-]+):\n((?:    .*\n|\n)+)", workflow):
            for index, count in re.findall(r"run_tests\.py --shard (\d+)/(\d+)", body):
                jobs[name] = (int(index), int(count), "name: Production script shellcheck" in body)
        counts = {count for _, count, _ in jobs.values()}
        self.assertEqual(len(counts), 1, jobs)
        count = counts.pop()
        self.assertEqual(sorted(index for index, _, _ in jobs.values()), list(range(1, count + 1)), jobs)
        self.assertEqual([index for index, _, checks in jobs.values() if checks], [count], jobs)

    def test_every_weighted_test_is_one_this_runs(self):
        """A test renamed or split would else count as a quick one, and the shards drift apart unseen."""
        tracked = subprocess.run(["git", "ls-files", "scripts"], cwd=HERE.parent, capture_output=True, text=True,
                                 check=True).stdout.split()
        self.assertEqual(set(rt.SLOWEST) & set(rt.SLOW), set())
        self.assertEqual((set(rt.SLOWEST) | set(rt.SLOW)) - set(rt.selected(tracked)), set())

    def test_a_shard_runs_and_fails_on_its_own_tests_alone(self):
        shards = [self.main("--list", "--shard", f"{k}/2")[1].split() for k in (1, 2)]
        self.assertEqual(sorted(shards[0] + shards[1]), rt.selected(self.tracked()))
        failing = 1 if "scripts/fail.test.sh" in shards[0] else 2
        rc, out, _ = self.main("--shard", f"{failing}/2")
        self.assertEqual(rc, 1)
        self.assertIn("FAIL scripts/fail.test.sh", out)
        self.assertEqual(self.main("--shard", f"{3 - failing}/2")[0], 0)

    def test_a_shard_outside_its_count_is_refused(self):
        for bad in ("0/2", "3/2", "2", "a/b"):
            rc, _, err = self.main("--list", "--shard", bad)
            self.assertEqual(rc, 2, bad)
            self.assertIn("--shard takes K/N", err)


class Run(Repo):
    def test_every_test_runs_and_a_failure_shows_its_output(self):
        rc, out, err = self.main()
        self.assertEqual(rc, 1)
        self.assertIn("FAIL scripts/fail.test.sh (exit 3", out)
        self.assertIn("failed-output", out)
        self.assertIn("PASS scripts/pass.test.sh", out)
        self.assertIn("PASS scripts/test_unit.py", out)
        self.assertNotIn("passed-output", out, "a passing test's output stays quiet")
        self.assertIn("2 passed, 1 failed; 1 run by other jobs, 1 by hand", out)
        self.assertEqual(err, "FAIL scripts/fail.test.sh\n")

    def test_all_pass(self):
        self.assertEqual(self.main("pass")[0], 0)

    def test_a_missing_interpreter_fails_that_test_and_the_rest_still_run(self):
        real = rt.command
        with mock.patch.object(rt, "command", lambda t: ["no-such-interpreter", t] if "fail" in t else real(t)):
            rc, out, _ = self.main()
        self.assertEqual(rc, 1)
        self.assertIn("run-tests: cannot run scripts/fail.test.sh", out)
        self.assertIn("FAIL scripts/fail.test.sh (exit 127", out)
        self.assertIn("2 passed, 1 failed", out)

    def test_on_actions_each_test_streams_in_a_group(self):
        # The test's own output goes to the inherited stdout, so this one prints none.
        self.write("scripts/quiet.test.sh", "exit 3\n")
        out = io.StringIO()
        self.tracked()
        with mock.patch.dict(os.environ, {"GITHUB_ACTIONS": "true"}), contextlib.redirect_stdout(out), \
                contextlib.redirect_stderr(io.StringIO()):
            rc = rt.run(self.repo, ["scripts/quiet.test.sh"])
        self.assertEqual(rc, 1)
        self.assertIn("::group::scripts/quiet.test.sh\n\n::endgroup::\n", out.getvalue())
        self.assertIn("::error file=scripts/quiet.test.sh::scripts/quiet.test.sh failed (exit 3)", out.getvalue())


class Problems(Repo):
    def problems(self):
        return rt.problems(self.repo, self.tracked())

    def test_a_runner_that_only_mentions_its_test_fails(self):
        no_run = ("ELSEWHERE says scripts/gitops.sh runs scripts/elsewhere.test.sh, but no command there runs it "
                  "(a mention is no run): remove the entry so this runs it, or name the file that does")
        for text in ("true\n", "# bash scripts/elsewhere.test.sh\n", "grep -q x scripts/elsewhere.test.sh\n",
                     "echo 'bash scripts/elsewhere.test.sh'\n"):
            self.write("scripts/gitops.sh", text)
            self.assertEqual(self.problems(), [no_run], text)

    def test_a_workflow_trigger_path_is_no_run(self):
        rt.ELSEWHERE["scripts/elsewhere.test.sh"] = ".github/workflows/gitops.yml"
        self.write(".github/workflows/gitops.yml", "on:\n  push:\n    paths: [scripts/elsewhere.test.sh]\n"
                   "jobs:\n  render:\n    steps:\n      - run: true\n")
        self.assertEqual(len(self.problems()), 1)
        self.write(".github/workflows/gitops.yml", "on:\n  push:\n    paths: [scripts/elsewhere.test.sh]\n"
                   "jobs:\n  render:\n    steps:\n      - run: >-\n          bash\n"
                   "          scripts/elsewhere.test.sh\n")
        self.assertEqual(self.problems(), [])

    def test_the_runner_must_itself_run_in_ci(self):
        # A script no workflow runs, a test parked in MANUAL, or a loop runs nothing.
        self.write(".github/workflows/gitops.yml", "jobs:\n  render:\n    steps:\n      - run: true\n")
        self.assertEqual(self.problems(), ["ELSEWHERE says scripts/gitops.sh runs scripts/elsewhere.test.sh, "
                                           "but no CI job runs scripts/gitops.sh"])
        # A script a live script sources is live: gitops-validate.sh and its checks.
        self.write("scripts/driver.sh", ". scripts/gitops.sh\n")
        self.write(".github/workflows/gitops.yml", "jobs:\n  render:\n    steps:\n      - run: bash scripts/driver.sh\n")
        self.assertEqual(self.problems(), [], "a script sourced by a script a workflow runs is live")
        self.write("scripts/driver.sh", "# . scripts/gitops.sh\n")
        self.assertEqual(len(self.problems()), 1, "a commented-out source is no run")
        self.write(".github/workflows/gitops.yml", "jobs:\n  render:\n    steps:\n      - run: true\n")
        self.write("scripts/outer.test.sh", "bash scripts/elsewhere.test.sh\n")
        rt.ELSEWHERE["scripts/elsewhere.test.sh"] = "scripts/outer.test.sh"
        self.assertEqual(self.problems(), [], "a test this runs is a live runner")
        rt.MANUAL["scripts/outer.test.sh"] = "needs a person"
        self.assertEqual(self.problems(), ["ELSEWHERE says scripts/outer.test.sh runs scripts/elsewhere.test.sh, "
                                           "but no CI job runs scripts/outer.test.sh"])
        del rt.MANUAL["scripts/outer.test.sh"]
        self.write("scripts/outer.test.sh", "bash scripts/elsewhere.test.sh\n")
        rt.ELSEWHERE["scripts/outer.test.sh"] = "scripts/elsewhere.test.sh"
        self.write("scripts/elsewhere.test.sh", "bash scripts/outer.test.sh\n")
        self.assertIn("ELSEWHERE says scripts/outer.test.sh runs scripts/elsewhere.test.sh, but no CI job runs "
                      "scripts/outer.test.sh", self.problems())

    def test_a_unittest_discover_start_directory_names_its_tests(self):
        self.write("scripts/sdk/test_a.py", "")
        self.write(".github/workflows/sdk.yml", "jobs:\n  t:\n    steps:\n      - run: python -m unittest "
                   "discover -s scripts/sdk -p 'test_*.py'\n")
        rt.ELSEWHERE["scripts/sdk/test_a.py"] = ".github/workflows/sdk.yml"
        self.assertEqual(self.problems(), [])
        self.write(".github/workflows/sdk.yml", "jobs:\n  t:\n    steps:\n      - run: python -m unittest "
                   "discover -s scripts/sdk-other\n")
        self.assertEqual(len(self.problems()), 1)

    def test_stale_entries_fail(self):
        rt.ELSEWHERE["scripts/gone.test.sh"] = "scripts/gitops.sh"
        rt.ELSEWHERE["scripts/pass.test.sh"] = "scripts/missing.sh"
        rt.MANUAL["scripts/gone-too.test.sh"] = "why"
        rt.MANUAL["scripts/elsewhere.test.sh"] = "twice"
        self.assertEqual(self.problems(), [
            "scripts/elsewhere.test.sh is in both ELSEWHERE and MANUAL; keep one",
            "ELSEWHERE lists scripts/gone.test.sh, which is no tracked test; remove it",
            "ELSEWHERE says scripts/missing.sh runs scripts/pass.test.sh, but scripts/missing.sh is not tracked",
            "MANUAL lists scripts/gone-too.test.sh, which is no tracked test; remove it",
        ])

    def test_a_stale_by_reads_entry_fails(self):
        self.write("scripts/clusterapi-validate.test.sh", "")
        with mock.patch.object(rt, "BY_READS", ("scripts/clusterapi-validate.test.sh", "scripts/gone.test.sh",
                                                 "scripts/pass.test.sh", "scripts/manual.test.sh")):
            self.assertEqual(self.problems(), [
                "BY_READS lists scripts/gone.test.sh, which is no test this runs; remove it",
                "BY_READS lists scripts/manual.test.sh, which is no test this runs; remove it",
            ])

    def test_a_file_named_like_a_test_that_no_pattern_runs_fails(self):
        named = ["scripts/a-test.sh", "scripts/b-self-test.sh", "scripts/c_test.py", "scripts/d.test.js",
                 "scripts/test-e.sh", "scripts/test_f.sh"]
        for path in named:
            self.write(path, "")
        self.write("scripts/stripe-prod-test-fixtures.sh", "")  # "test" mid-name is no test
        self.write("scripts/latest.sh", "")
        self.assertEqual([p.split(" is named")[0] for p in self.problems()], sorted(named))

    def test_a_problem_fails_the_run_after_every_test_gives_its_verdict(self):
        self.write("scripts/gitops.sh", "true\n")
        rc, out, err = self.main("pass")
        self.assertEqual(rc, 1)
        self.assertIn("PASS scripts/pass.test.sh", out)
        self.assertIn("FAIL: ELSEWHERE says scripts/gitops.sh runs scripts/elsewhere.test.sh", err)
        rc, out, err = self.main("--list", "pass")
        self.assertEqual((rc, out), (1, "scripts/pass.test.sh\n"))
        self.assertIn("FAIL: ELSEWHERE says scripts/gitops.sh runs scripts/elsewhere.test.sh", err)


class RealTree(unittest.TestCase):
    def test_every_test_runs_somewhere(self):
        tracked = subprocess.run(["git", "-C", str(HERE.parent), "ls-files"], capture_output=True, text=True,
                                 check=True).stdout.split()
        self.assertEqual(rt.problems(HERE.parent, tracked), [])
        self.assertIn("scripts/test_run_tests.py", rt.selected(tracked))

    def test_an_overlay_change_runs_clusterapi_validate_before_the_push(self):
        # 2bc552ffcd (w22/m1229) changed the overlay alone, and the test it broke was left to CI.
        tracked = subprocess.run(["git", "-C", str(HERE.parent), "ls-files"], capture_output=True, text=True,
                                 check=True).stdout.split()
        for path in ("infra/clusterapi/overlays/hetzner-caph/cluster.yaml", "lego/types/tiers/tiers.yaml"):
            run, slow = rt.changed(HERE.parent, tracked, [path])
            self.assertIn("scripts/clusterapi-validate.test.sh", run, path)
            self.assertNotIn("scripts/clusterapi-validate.test.sh", slow, path)

    def test_a_render_ledger_change_runs_its_own_check_before_the_push(self):
        # e2753878f (w37/098) changed render-changelog.md alone, and the test it broke was left to CI.
        tracked = subprocess.run(["git", "-C", str(HERE.parent), "ls-files"], capture_output=True, text=True,
                                 check=True).stdout.split()
        for ledger, test in (("render-changelog", "render-changelog-drift"), ("docs-pages", "render-docs-drift"),
                             ("dashboard-operations", "render-dashboard-ops.ledgers"),
                             ("dashboard-routes", "render-dashboard-ops.ledgers")):
            self.assertEqual(rt.changed(HERE.parent, tracked, [f"docs/render-artifacts/{ledger}.md"]),
                             ([f"scripts/{test}.test.sh"], []), ledger)


if __name__ == "__main__":
    unittest.main()
