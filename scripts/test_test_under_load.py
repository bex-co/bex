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
"""Self-test for scripts/test-under-load.py.

The cgroup itself is checked where it can be: on Linux with cgroup v2, as root
or with passwordless sudo, as on a hosted runner. Elsewhere the same code runs
against a directory standing in for the cgroup tree, and the passes against a
real go test with TEST_UNDER_LOAD_CGROUP=off.
"""

import contextlib
import importlib.util
import io
import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import threading
import unittest
from unittest import mock

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("test_under_load", HERE / "test-under-load.py")
tul = importlib.util.module_from_spec(spec)
spec.loader.exec_module(tul)


def event(action, package="example/p", test="", output=""):
    line = {"Action": action, "Package": package}
    if test:
        line["Test"] = test
    if output:
        line["Output"] = output
    return json.dumps(line) + "\n"


def can_starve() -> bool:
    if tul.cgroup_problem():
        return False
    if os.geteuid() == 0:
        return True
    return subprocess.run(["sudo", "-n", "true"], capture_output=True).returncode == 0


class GoCommandTest(unittest.TestCase):
    CAPTURE = ["python3", "/x/test-under-load.py", "capture", "/kept", "--"]

    def test_hands_each_binary_to_capture(self):
        full = tul.go_command(["go", "test", "-p", "4", "./..."], self.CAPTURE, [])
        self.assertEqual(full[:2], ["go", "test"])
        self.assertIn("-json", full)
        self.assertEqual(full[full.index("-exec") + 1], "python3 /x/test-under-load.py capture /kept --")
        self.assertIn("-count=1", full)
        self.assertIn("-timeout=60m", full)
        self.assertEqual(full[-3:], ["-p", "4", "./..."])

    def test_capture_takes_the_place_of_an_exec_given(self):
        for spelling in (["-exec", "/bin/testdb"], ["-exec=/bin/testdb"]):
            full = tul.go_command(["go", "test", *spelling, "./..."], self.CAPTURE, [])
            self.assertEqual(full.count("-exec"), 1)
            self.assertNotIn("testdb", " ".join(full))

    def test_keeps_a_count_and_timeout_given(self):
        full = tul.go_command(["go", "test", "-count=3", "-timeout", "5m", "./..."], self.CAPTURE, [])
        self.assertNotIn("-count=1", full)
        self.assertNotIn("-timeout=60m", full)
        self.assertIn("-count=3", full)

    def test_adds_the_skip_list_to_a_skip_given(self):
        full = tul.go_command(["go", "test", "-skip", "^TestControllers$", "./..."], self.CAPTURE, ["TestA", "TestB"])
        self.assertEqual(full[full.index("-skip") + 1], "^TestControllers$|^(TestA|TestB)$")
        self.assertEqual(full.count("-skip"), 1)
        alone = tul.go_command(["go", "test", "./..."], self.CAPTURE, ["TestA"])
        self.assertEqual(alone[alone.index("-skip") + 1], "^(TestA)$")
        self.assertNotIn("-skip", tul.go_command(["go", "test", "./..."], self.CAPTURE, []))

    def test_parts_name_a_package_and_a_count(self):
        self.assertEqual(tul.package_parts("internal/api=12 store=4"), {"internal/api": 12, "store": 4})
        for text in ("api", "api=0", "api=x", "=3"):
            with self.assertRaises(tul.argparse.ArgumentTypeError, msg=text):
                tul.package_parts(text)

    def test_the_parts_of_a_binary_run_each_test_once(self):
        lister = pathlib.Path(tempfile.mkdtemp()) / "api.test"
        self.addCleanup(shutil.rmtree, lister.parent)
        lister.write_text("#!/bin/sh\nprintf 'TestA\\nTestB\\nExampleC\\nFuzzD\\nTestE\\nok  \\tx\\n'\n")
        lister.chmod(0o755)
        binary = {"command": [str(lister), "-test.v=test2json"], "cwd": str(lister.parent), "env": dict(os.environ)}
        self.assertEqual([part[2:] for part in tul.split(binary, 2)],
                         [["-test.run=^(TestA|ExampleC|TestE)$"], ["-test.run=^(TestB|FuzzD)$"]])
        self.assertEqual(len(tul.split(binary, 9)), 5)  # never an empty part, which would run nothing
        self.assertEqual(tul.split(binary, 1), [binary["command"]])
        chosen = dict(binary, command=[str(lister), "-test.run=^TestA$"])
        self.assertEqual(tul.split(chosen, 2), [chosen["command"]])


class SkipListTest(unittest.TestCase):
    def write(self, text):
        handle = tempfile.NamedTemporaryFile("w", suffix=".skip", delete=False)
        handle.write(text)
        handle.close()
        self.addCleanup(os.unlink, handle.name)
        return pathlib.Path(handle.name)

    def test_names_the_suite_s_tests(self):
        path = self.write("# comment\n\nbackend-unit TestA measures the 50 ms bound ADR012 promises\n"
                          "operator TestB its own reason\nscripts scripts/x.test.sh why\n")
        self.assertEqual(tul.skip_list(path, "backend-unit"), ["TestA"])
        self.assertEqual(tul.skip_list(path, "scripts"), ["scripts/x.test.sh"])
        self.assertEqual(tul.skip_list(path, "cli"), [])

    def test_refuses_a_line_without_a_reason_or_naming_a_subtest(self):
        with self.assertRaisesRegex(ValueError, "REASON"):
            tul.skip_list(self.write("backend-unit TestA\n"), "backend-unit")
        with self.assertRaisesRegex(ValueError, "subtest"):
            tul.skip_list(self.write("backend-unit TestA/sub why\n"), "backend-unit")

    def test_the_committed_list_parses(self):
        tul.skip_list(tul.SKIP_FILE, "backend-unit")  # every line is checked, whatever its suite


class ReadEventsTest(unittest.TestCase):
    def setUp(self):
        self.out = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.out)
        self.tally = tul.Tally("unit", self.out, ["go", "test"], "90000 300000")

    def read(self, lines, cut=None):
        tul.read_go_events(iter(lines), self.tally, 1, io.StringIO(), cut or threading.Event())

    def test_counts_each_top_level_test_and_keeps_a_failure_s_output(self):
        self.read([
            event("run", test="TestPass"), event("output", test="TestPass", output="=== RUN TestPass\n"),
            json.dumps({"Action": "pass", "Package": "example/p", "Test": "TestPass", "Elapsed": 2.5}) + "\n",
            event("run", test="TestFail"), event("run", test="TestFail/sub"),
            event("output", test="TestFail/sub", output="x_test.go:9: no answer within 30ms\n"),
            event("fail", test="TestFail/sub"), event("fail", test="TestFail"),
            event("run", test="TestSkip"), event("skip", test="TestSkip"),
            event("fail"),  # the package fails because a test did: no second failure
        ])
        self.assertEqual(self.tally.longest["example/p TestPass"], 2.5)
        self.assertEqual(self.tally.tests, {
            "example/p TestPass": {"runs": 1, "fails": 0, "skips": 0},
            "example/p TestFail": {"runs": 1, "fails": 1, "skips": 0},
            "example/p TestSkip": {"runs": 0, "fails": 0, "skips": 1},
        })
        (failure,) = self.tally.failures
        self.assertEqual(failure["test"], "example/p TestFail")
        self.assertIn("no answer within 30ms", (self.out / failure["output"]).read_text())

    def test_a_package_that_fails_outside_any_test_is_named(self):
        build = "example/p [example/p.test]"
        self.read([json.dumps(e) + "\n" for e in (
            {"ImportPath": build, "Action": "build-output", "Output": "p.go:3: undefined: x\n"},
            {"ImportPath": build, "Action": "build-fail"},
            {"Package": "example/p", "Action": "output", "Output": "FAIL\texample/p [build failed]\n"},
            {"Package": "example/p", "Action": "fail", "FailedBuild": build})])
        (failure,) = self.tally.failures
        self.assertEqual(failure["test"], "example/p (package)")
        text = (self.out / failure["output"]).read_text()
        self.assertIn("undefined: x", text)
        self.assertIn("[build failed]", text)

    def test_a_failure_after_the_budget_cut_the_pass_has_no_verdict(self):
        cut = threading.Event()
        cut.set()
        self.read([event("run", test="TestA"), event("pass", test="TestA"),
                   event("run", test="TestB"), event("fail", test="TestB"), event("fail")], cut)
        self.assertEqual(self.tally.tests, {"example/p TestA": {"runs": 1, "fails": 0, "skips": 0}})
        self.assertEqual(self.tally.failures, [])

    def test_lines_that_are_not_events_go_to_the_log(self):
        log = io.StringIO()
        tul.read_go_events(iter(["go: downloading x\n", event("run", test="TestA"), event("pass", test="TestA")]),
                           self.tally, 1, log, threading.Event())
        self.assertEqual(log.getvalue(), "go: downloading x\n")


class RunUnitsTest(unittest.TestCase):
    def setUp(self):
        self.out = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.out)
        self.tally = tul.Tally("unit", self.out, [], "90000 300000")

    def saved(self):
        return json.loads((self.out / "unit.json").read_text())

    def clocked(self, minutes, max_runs, **seconds):
        """The units one slot starts, in order, when each takes the seconds given."""
        clock, started = [0.0], []

        def unit(name, takes):
            def run(number, copy, slot, deadline):
                self.assertEqual((copy, deadline), (0, minutes * 60))
                started.append(f"{name}{number}")
                clock[0] += takes
                return clock[0] <= deadline
            return tul.Unit(name, run)

        with mock.patch.object(tul.time, "monotonic", lambda: clock[0]):
            tul.run_units(self.tally, [unit(*each) for each in seconds.items()], 1, minutes, max_runs)
        return started

    def test_the_fewest_runs_go_first_and_of_those_the_longest(self):
        self.assertEqual(self.clocked(60, 3, a=10, b=300, c=20),
                         ["a1", "b1", "c1", "b2", "c2", "a2", "b3", "c3", "a3"])
        self.assertEqual(self.saved()["passes"], 3)
        self.assertEqual(self.saved()["units"], {"a": [10.0] * 3, "b": [300.0] * 3, "c": [20.0] * 3})

    def test_what_would_not_fit_is_not_started_and_leaves_its_time_to_the_rest(self):
        # b's third run would end at 760 of 600 seconds; a still gets its own.
        self.assertEqual(self.clocked(10, 4, a=10, b=250), ["a1", "b1", "b2", "a2", "a3", "a4"])
        self.assertEqual(self.saved()["passes"], 2)

    def test_a_run_the_budget_cut_is_no_run(self):
        self.assertEqual(self.clocked(1, 20, a=61), ["a1"])
        self.assertEqual(self.saved()["units"], {"a": []})

    def test_no_slot_waits_for_another_s_long_unit(self):
        others = threading.Semaphore(0)

        def long(number, copy, slot, deadline):
            for _ in range(5 if number == 1 else 0):  # its first run ends once the short one has had all of its own
                self.assertTrue(others.acquire(timeout=30), "the short unit waited for the long one")
            return True

        short = tul.Unit("short", lambda *_: others.release() or True)
        tul.run_units(self.tally, [tul.Unit("long", long), short], 2, 1, 5)
        self.assertEqual(len(short.seconds), 5)

    def test_a_unit_runs_beside_itself_only_when_nothing_else_is_left(self):
        started, meet = [], threading.Barrier(2)

        def long(number, copy, slot, deadline):
            started.append(("long", copy))
            meet.wait(30)  # breaks unless both of its runs are at once
            return True

        def short(number, copy, slot, deadline):
            started.append(("short", copy))
            return True

        tul.run_units(self.tally, [tul.Unit("long", long, 5), tul.Unit("short", short)], 2, 1, 2)
        self.assertEqual(started, [("long", 0), ("short", 0), ("short", 0), ("long", 1)])

    def test_a_failure_of_the_harness_itself_ends_the_run(self):
        def broken(number, copy, slot, deadline):
            raise OSError("no cp")

        with self.assertRaisesRegex(OSError, "no cp"):
            tul.run_units(self.tally, [tul.Unit("u", broken)], 2, 1, 2)


@unittest.skipUnless(shutil.which("go"), "needs go")
class GoRunTest(unittest.TestCase):
    """Passes of a real go test, each binary run through exec (without a cgroup here)."""

    def test_counts_runs_and_failures_across_passes(self):
        work = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, work)
        module = work / "m"
        module.mkdir()
        (module / "go.mod").write_text("module m\n\ngo 1.21\n")
        (module / "m_test.go").write_text(
            'package m\n\nimport (\n\t"os"\n\t"testing"\n)\n\n'
            'func TestPass(t *testing.T) {}\n\n'
            'func TestFail(t *testing.T) { t.Fatal("the answer came late") }\n\n'
            'func TestSkip(t *testing.T) { t.Skip("needs a service") }\n\n'
            'func TestExec(t *testing.T) {\n\tif os.Getenv("FROM_EXEC") != "1" {\n\t\tt.Fatal("not under -exec")\n\t}\n}\n\n'
            'func TestListed(t *testing.T) { t.Fatal("skipped by the list") }\n')
        (module / "broken").mkdir()
        (module / "broken" / "b_test.go").write_text("package broken\n\nvar x = undefined\n")
        wrap = work / "wrap"
        wrap.write_text('#!/bin/sh\nFROM_EXEC=1 exec "$@"\n')
        wrap.chmod(0o755)
        skip = work / "skip"
        skip.write_text("demo TestListed measures nothing here\n")
        out = work / "out"
        env = dict(os.environ, TEST_UNDER_LOAD_CGROUP="off", GOFLAGS="", GOWORK="off")
        done = subprocess.run([sys.executable, "-B", str(HERE / "test-under-load.py"), "run", "--suite", "demo",
                               "--out", str(out), "--max-passes", "2", "--skip-file", str(skip), "--parts", "m=2", "--",
                               "go", "test", "-exec", str(wrap), "./..."], cwd=module, env=env, capture_output=True,
                              text=True)
        self.assertEqual(done.returncode, 0, done.stderr + done.stdout)
        result = json.loads((out / "demo.json").read_text())
        self.assertEqual(result["passes"], 2)
        self.assertEqual(sorted(result["units"]), ["m part 1 of 2", "m part 2 of 2"])
        self.assertEqual(result["tests"], {
            "m TestExec": {"runs": 2, "fails": 0, "skips": 0},
            "m TestFail": {"runs": 2, "fails": 2, "skips": 0},
            "m TestPass": {"runs": 2, "fails": 0, "skips": 0},
            "m TestSkip": {"runs": 0, "fails": 0, "skips": 2},
            "m/broken (package)": {"runs": 1, "fails": 1, "skips": 0},  # built once, so counted once
        })
        broken, *failures = result["failures"]
        self.assertIn("undefined: undefined", (out / broken["output"]).read_text())
        self.assertEqual(sorted(f["pass"] for f in failures), [1, 2])  # its two runs may be at once
        self.assertIn("the answer came late", (out / failures[0]["output"]).read_text())

        summary, issue = work / "summary.md", work / "issue.md"
        with mock.patch.dict(os.environ, {"GITHUB_SERVER_URL": "https://github.com", "GITHUB_REPOSITORY": "o/r",
                                          "GITHUB_RUN_ID": "42"}):
            code = tul.main(["report", "--summary", str(summary), "--issue", str(issue), str(out / "demo.json")])
        self.assertEqual(code, 1)
        body = issue.read_text()
        self.assertIn("https://github.com/o/r/actions/runs/42", body)
        self.assertIn("| demo | `m TestFail` | 2 | 2 | 100% |", body)
        self.assertNotIn("the answer came late", body)  # outputs stay in the run
        text = summary.read_text()
        self.assertIn("| demo | `m TestFail` | 2 | 2 | 100% |", text)
        self.assertIn("the answer came late", text)
        self.assertIn("`m TestPass`: 2 runs", text)
        self.assertIn("| demo | 1 to 2 |", text)
        self.assertIn("demo: 2 tests ran fewer than 20 times", text)  # not TestSkip, which has no run to count


@unittest.skipUnless(shutil.which("node"), "needs node")
class NodeRunTest(unittest.TestCase):
    """Passes of a real node --test, each file run through exec (without a cgroup here)."""

    FILES = {
        "a.test.mjs": """
            test("passes: a name with spaces", () => {});
            test("session/load passes", () => {});
            test("needs a service", { skip: "none here" }, () => {});
            test("needs a fast machine", { timeout: 50 }, () => new Promise((done) => setTimeout(done, 300)));
            test("a parent", (t) => t.test("a child", () => { throw new Error("the child's reason"); }));
        """,
        "dies.test.mjs": """
            test("before it", () => {});
            test("takes its process down", () => { setImmediate(() => process.exit(7)); return new Promise(() => setTimeout(() => {}, 9999)); });
        """,
        "hangs.test.mjs": 'test("never ends", () => new Promise(() => setInterval(() => {}, 1000)));',
        "loads/not.test.mjs": 'import "./missing.mjs"; test("never runs", () => {});',
    }

    def run_node(self, pattern, **env):
        work = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, work)
        for name, text in self.FILES.items():
            path = work / "test" / name
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(f'import test from "node:test";\n{text}')
        done = subprocess.run([sys.executable, "-B", str(HERE / "test-under-load.py"), "run", "--suite", "demo",
                               "--out", str(work / "out"), "--max-passes", "2", "--jobs", "4", "--",
                               "node", "--test", "--test-timeout=3000", pattern], cwd=work,
                              env=dict(os.environ, TEST_UNDER_LOAD_CGROUP="off", **env), capture_output=True, text=True)
        return work / "out", done

    def test_counts_each_test_by_name_and_keeps_what_it_failed_on(self):
        out, done = self.run_node("test/**/*.test.mjs")
        self.assertEqual(done.returncode, 0, done.stderr + done.stdout)
        result = json.loads((out / "demo.json").read_text())
        self.assertEqual(sorted(result["units"]), [f"test/{name}" for name in self.FILES])
        passed, failed, skipped = ({"runs": r, "fails": f, "skips": s} for r, f, s in ((2, 0, 0), (2, 2, 0), (0, 0, 2)))
        self.assertEqual(result["tests"], {
            "test/a.test.mjs passes: a name with spaces": passed,
            "test/a.test.mjs session/load passes": passed,
            "test/a.test.mjs needs a service": skipped,
            "test/a.test.mjs needs a fast machine": failed,
            "test/a.test.mjs a parent": failed,
            "test/dies.test.mjs before it": passed,
            "test/dies.test.mjs takes its process down": failed,
            "test/hangs.test.mjs never ends": failed,
            "test/loads/not.test.mjs (package)": failed,
        })
        output = {f["test"].split(" ", 1)[1]: (out / f["output"]).read_text() for f in result["failures"]}
        self.assertIn("timed out after 50ms", output["needs a fast machine"])
        self.assertIn("the child's reason", output["a parent"])
        self.assertIn("ended with 7", output["takes its process down"])
        self.assertIn("timed out after 3000ms", output["never ends"])
        self.assertIn("missing.mjs", output["(package)"])

    def test_a_node_that_cannot_start_is_a_failure(self):
        out, done = self.run_node("test/a.test.mjs", NODE_OPTIONS="--no-such-flag")
        self.assertEqual(done.returncode, 0, done.stderr + done.stdout)
        result = json.loads((out / "demo.json").read_text())
        self.assertEqual(result["tests"], {"test/a.test.mjs (package)": {"runs": 2, "fails": 2, "skips": 0}})
        self.assertIn("--no-such-flag", (out / result["failures"][0]["output"]).read_text())

    def test_a_pattern_of_no_file_is_refused(self):
        _, done = self.run_node("test/*.test.ts")
        self.assertEqual(done.returncode, 2, done.stdout)
        self.assertIn("no file here to test", done.stderr)

    def test_the_workflow_runs_the_driver_s_own_test_command(self):
        root = HERE.parent
        own = json.loads((root / "lego/agent-image/driver/package.json").read_text())["scripts"]["test"]
        workflow = (root / ".github/workflows/test-under-load.yml").read_text()
        # One file at a time is what a unit is.
        self.assertIn(f"-- {own.replace(' --test-concurrency=1', '')}\n", workflow)


class ScriptsTest(unittest.TestCase):
    def test_the_jobs_share_the_script_tests(self):
        out = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, out)
        shares = {}

        def units(tally, units, *_):
            shares[tally.suite] = [unit.name for unit in units]

        # scripts/ on the path, as when test-under-load.py runs by itself: it imports run_tests.
        with mock.patch.object(tul, "run_units", units), mock.patch.dict(os.environ, {tul.CGROUP_ENV: "off"}), \
                mock.patch.object(sys, "path", [str(HERE), *sys.path]), contextlib.redirect_stdout(io.StringIO()):
            for shard in ("1/1", "1/2", "2/2"):
                self.assertEqual(tul.main(["scripts", "--out", str(out), "--shard", shard]), 0)
        self.assertEqual(list(shares), ["scripts", *tul.LOAD_SUITES["scripts"]])
        self.assertEqual(sorted(shares["scripts-1"] + shares["scripts-2"]), sorted(shares["scripts"]))
        for shard in ("0/2", "3/2", "2"):
            with self.assertRaises(SystemExit), contextlib.redirect_stderr(io.StringIO()):
                tul.main(["scripts", "--out", str(out), "--shard", shard])


class ReportTest(unittest.TestCase):
    def test_a_clean_run_says_so_and_exits_0(self):
        work = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, work)
        result = {"suite": "cli", "cpu_max": "90000 300000", "passes": 25, "seconds": 2700.0,
                  "tests": {"x TestA": {"runs": 25, "fails": 0, "skips": 0}}, "failures": [],
                  "throttle": {"periods": 900, "throttled": 800}}
        (work / "cli.json").write_text(json.dumps(result))
        stdout = io.StringIO()
        with contextlib.redirect_stdout(stdout):
            code = tul.main(["report", str(work / "cli.json")])
        self.assertEqual(code, 0)
        self.assertIn("No test failed.", stdout.getvalue())
        self.assertIn("| cli | 25 | 45 | 1 | 0 | 0 | 0 | 800 of 900 |", stdout.getvalue())
        self.assertNotIn("fewer than 20 times", stdout.getvalue())

    def test_reads_a_directory_of_results_as_an_artifact_download_lays_them_out(self):
        work = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, work)
        failing = {"suite": "a", "cpu_max": None, "passes": 1, "seconds": 60.0,
                   "tests": {"x TestA": {"runs": 1, "fails": 1, "skips": 0}},
                   "failures": [{"test": "x TestA", "pass": 1, "output": "a/0001.txt"}]}
        (work / "a").mkdir()
        (work / "a" / "0001.txt").write_text("the answer came late\n")
        (work / "a.json").write_text(json.dumps(failing))  # one artifact: straight into the path
        (work / "load-b").mkdir()  # several: a directory each
        (work / "load-b" / "b.json").write_text(json.dumps(dict(failing, suite="b", failures=[], tests={})))
        stdout = io.StringIO()
        with contextlib.redirect_stdout(stdout):
            code = tul.main(["report", "--warn", "a test failed", str(work)])
        self.assertEqual(code, 0)
        self.assertIn("| b | 0 |", stdout.getvalue())
        self.assertIn("the answer came late", stdout.getvalue())
        self.assertIn("::warning title=test-under-load::a test failed", stdout.getvalue())
        self.assertIn("## Tests on a starved CPU or at a later date", stdout.getvalue())  # no cpu.max: a clock run
        empty = work / "empty"
        empty.mkdir()
        with contextlib.redirect_stderr(io.StringIO()):
            self.assertEqual(tul.main(["report", "--warn", "x", str(empty)]), 0)  # the job before failed first
            self.assertEqual(tul.main(["report", str(empty)]), 2)

    def test_many_tests_with_few_runs_are_counted_by_package(self):
        work = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, work)
        tests = {f"x/p{i % 2} Test{i}": {"runs": 2 + i % 3, "fails": 0, "skips": 0} for i in range(60)}
        (work / "s.json").write_text(json.dumps({"suite": "s", "cpu_max": "90000 300000", "passes": 2,
                                                 "seconds": 60.0, "tests": tests, "failures": []}))
        stdout = io.StringIO()
        with contextlib.redirect_stdout(stdout):
            tul.main(["report", str(work / "s.json")])
        self.assertIn("- `x/p0`: 30 tests, 2 to 4 runs", stdout.getvalue())
        self.assertNotIn("Test7", stdout.getvalue())


class PlanTest(unittest.TestCase):
    def plan(self, *args):
        out = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(io.StringIO()):
            code = tul.main(["plan", *args])
        return code, dict(line.split("=", 1) for line in out.getvalue().splitlines())

    def test_the_weekly_run_runs_every_suite_at_every_date(self):
        code, out = self.plan("--schedule")
        self.assertEqual(code, 0)
        self.assertEqual(json.loads(out["load"]), ["backend-unit", "backend-integration-1", "backend-integration-2",
                                                   "backend-integration-3", "operator", "driver", "scripts-1",
                                                   "scripts-2"])
        self.assertEqual(json.loads(out["dates"]), tul.CLOCK_DATES)
        self.assertEqual(json.loads(out["clock_suites"]), tul.CLOCK_SUITES)
        self.assertEqual(out["focus"], "false")

    def test_a_dispatch_runs_what_it_names(self):
        _, out = self.plan("--suites", "scripts,clock", "--dates", '["+60d"]', "--clock-suites", '["cli"]')
        self.assertEqual((out["load"], out["dates"], out["clock_suites"]), ('["scripts-1", "scripts-2"]', '["+60d"]', '["cli"]'))
        _, out = self.plan("--suites", "backend-integration")
        self.assertEqual((json.loads(out["load"]), out["dates"]), (tul.LOAD_SUITES["backend-integration"], "[]"))
        _, out = self.plan("--suites", "backend-integration-2,scripts-1")  # one of its jobs
        self.assertEqual(json.loads(out["load"]), ["backend-integration-2", "scripts-1"])
        _, out = self.plan("--suites", "driver")
        self.assertEqual((out["load"], out["dates"]), ('["driver"]', "[]"))
        _, out = self.plan("--suites", "operator,scripts", "--packages", "./internal/api")
        self.assertEqual((out["load"], out["dates"], out["focus"]), ("[]", "[]", "true"))

    def test_refuses_a_suite_or_date_it_does_not_know(self):
        self.assertEqual(self.plan("--suites", "backend")[0], 2)
        self.assertEqual(self.plan("--suites", "clock", "--clock-suites", '["dashboard"]')[0], 2)
        self.assertEqual(self.plan("--suites", "clock", "--dates", '"+60d"')[0], 2)


class RevertTest(unittest.TestCase):
    def test_undoes_the_commits_named_outside_the_board(self):
        repo = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, repo)

        def git(*args):
            return subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True,
                                  text=True).stdout.strip()

        git("init", "-q")
        git("config", "user.email", "t@example.com")
        git("config", "user.name", "t")
        (repo / "wait.go").write_text("const wait = 50\n")
        git("add", ".")
        git("commit", "-qm", "base")
        (repo / "wait.go").write_text("const wait = 5000\n")
        (repo / "other.go").write_text("const other = 1\n")
        (repo / ".pm").mkdir()
        (repo / ".pm" / "note.md").write_text("done\n")
        git("add", ".")
        git("commit", "-qm", "fix")
        fix = git("rev-parse", "--short", "HEAD")
        cwd = os.getcwd()
        os.chdir(repo)
        self.addCleanup(os.chdir, cwd)
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(tul.main(["revert", f"{fix}:other.go"]), 0)
        self.assertEqual((repo / "wait.go").read_text(), "const wait = 5000\n")  # one file of the fix alone
        self.assertFalse((repo / "other.go").exists())
        git("checkout", "--", ".")
        with contextlib.redirect_stdout(io.StringIO()):
            self.assertEqual(tul.main(["revert", fix]), 0)
        self.assertEqual((repo / "wait.go").read_text(), "const wait = 50\n")
        self.assertEqual((repo / ".pm" / "note.md").read_text(), "done\n")  # the board is not checked out in CI
        with contextlib.redirect_stderr(io.StringIO()) as err:
            self.assertEqual(tul.main(["revert", fix]), 1)  # already undone
            self.assertEqual(tul.main(["revert", "HEAD~1"]), 2)
            self.assertEqual(tul.main(["revert", f"{fix}:../x"]), 2)
        self.assertIn("is no commit id", err.getvalue())


class ExecTest(unittest.TestCase):
    """exec against a directory standing in for the cgroup tree: what it writes, and the exit status."""

    def setUp(self):
        self.root = pathlib.Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.root)
        self.base = self.root / "test-under-load"
        keep = 'cat "$1/cpu.max" "$1/cgroup.procs" >"$1.seen"; rm -rf "$1"'
        for patch in (mock.patch.object(tul, "CGROUP", self.base), mock.patch.object(tul, "SUDO", []),
                      mock.patch.object(tul, "TEARDOWN", keep)):
            patch.start()
            self.addCleanup(patch.stop)

    def test_puts_the_command_in_its_own_capped_cgroup_and_exits_as_it_did(self):
        self.assertEqual(tul.execute(30, (300, 300), ["sh", "-c", "exit 3"]), 3)
        (seen,) = self.base.glob("run-*.seen")
        limit, pid, *burners = seen.read_text().splitlines()
        self.assertEqual(limit, "90000 300000")
        self.assertTrue(seen.name.startswith(f"run-{pid}-"))
        self.assertEqual(len(burners), 1)  # beside it in its cgroup, and gone once it ended
        for burner in burners:
            with self.assertRaises(ProcessLookupError):
                os.kill(int(burner), 0)
        self.assertEqual((self.base / "cgroup.subtree_control").read_text().strip(), "+cpu")
        self.assertEqual(list(self.base.glob("run-*[0-9]")), [])  # removed

    def test_a_command_killed_by_a_signal_exits_128_plus_it(self):
        self.assertEqual(tul.execute(30, (300, 300), ["sh", "-c", "kill -TERM $$"]), 143)

    def test_a_go_program_on_one_cpu_still_runs_goroutines_side_by_side(self):
        look = 'test "$GOMAXPROCS" = "$1"'
        with mock.patch.dict(os.environ):
            os.environ.pop("GOMAXPROCS", None)
            self.assertEqual(tul.execute(30, (300, 300), ["sh", "-c", look, "sh", str(os.cpu_count())]), 0)
            os.environ["GOMAXPROCS"] = "3"
            self.assertEqual(tul.execute(30, (300, 300), ["sh", "-c", look, "sh", "3"]), 0)

    def test_a_cgroup_it_cannot_make_fails_the_run_and_kills_the_command(self):
        with mock.patch.object(tul, "SETUP", "exit 1"), contextlib.redirect_stderr(io.StringIO()) as err:
            self.assertEqual(tul.execute(30, (300, 300), ["sh", "-c", "touch ran"]), 125)
        self.assertIn("cannot put sh in", err.getvalue())

    def test_the_limit_is_the_quota_of_one_cpu_per_period(self):
        self.assertEqual(tul.cpu_max(30, 300), "90000 300000")
        self.assertEqual(tul.cpu_max(50, 100), "50000 100000")
        self.assertEqual(tul.cpu_max_range(30, (200, 400)), "60000 200000 to 120000 400000")
        self.assertEqual(tul.cpu_max_range(30, (300, 300)), "90000 300000")

    def test_each_process_draws_its_own_period(self):
        # One period for all lets a test whose deadline is a multiple of it pass every time (w6/441).
        with mock.patch.dict(os.environ, {tul.CGROUP_ENV: str(self.base)}):
            for _ in range(8):
                self.assertEqual(tul.main(["exec", "--burners", "0", "--", "true"]), 0)
        drawn = [seen.read_text().split()[:2] for seen in self.base.glob("run-*.seen")]
        self.assertGreater(len({period for _, period in drawn}), 1, drawn)
        for quota, period in drawn:
            self.assertTrue(200_000 <= int(period) <= 400_000, drawn)
            self.assertEqual(int(quota), int(period) * 3 // 10)

    def test_refuses_a_period_the_kernel_would(self):
        self.assertEqual(tul.period_range("300"), (300, 300))
        for text in ("0", "0-5", "400-200", "200-2000", "-5", "300ms", ""):
            with self.assertRaises(tul.argparse.ArgumentTypeError, msg=text):
                tul.period_range(text)

    @unittest.skipUnless(hasattr(os, "sched_getaffinity") and len(os.sched_getaffinity(0)) > 1, "needs Linux, 2 CPUs")
    def test_every_cpu_the_command_may_use_has_a_busy_loop(self):
        # On a CPU without one, a thread that wants little runs on through the stall (w6/441).
        out = self.root / "cpus.json"
        look = ("import glob, json, os, sys\n"
                "pids = [int(p) for p in open(glob.glob(sys.argv[1] + '/run-*/cgroup.procs')[0]).read().split()]\n"
                "json.dump([[sorted(os.sched_getaffinity(p)), os.sched_getscheduler(p)] for p in pids],"
                " open(sys.argv[2], 'w'))\n")
        self.assertEqual(tul.execute(30, (300, 300), [sys.executable, "-c", look, str(self.base), str(out)], 2), 0)
        (cpus, policy), *loops = json.loads(out.read_text())
        self.assertEqual((len(cpus), policy), (2, os.SCHED_OTHER))
        self.assertEqual(sorted(cpu for (cpu,), _ in loops), cpus)
        self.assertEqual([policy for _, policy in loops], [os.SCHED_IDLE] * 2)

    def test_slots_share_the_cpus_evenly(self):
        # Several on one CPU use no quota up there, so none of them stalls (w6/442).
        pinned = {}
        with mock.patch.multiple(tul.os, create=True, sched_getaffinity=lambda _: {4, 5, 6, 7}, SCHED_IDLE=5,
                                 sched_setaffinity=lambda pid, cpus: pinned.__setitem__(pid, sorted(cpus)),
                                 sched_param=lambda n: n, sched_setscheduler=lambda *_: None):
            for loops in (1, 2):
                for slot in range(8):
                    tul.share_cpus(slot, list(range(100, 100 + loops)), slot)
                held = [cpu for slot in range(8) for cpu in pinned[slot]]
                self.assertEqual({cpu: held.count(cpu) for cpu in held}, dict.fromkeys((4, 5, 6, 7), 2 * loops))


@unittest.skipUnless(sys.platform.startswith("linux") and can_starve(), "needs cgroup v2 and root or sudo -n")
class RealCgroupTest(unittest.TestCase):
    def test_a_busy_process_gets_a_third_of_a_cpu(self):
        stats = pathlib.Path(tempfile.mkdtemp()) / "stats.jsonl"
        self.addCleanup(shutil.rmtree, stats.parent)
        busy = "import time\nend = time.monotonic() + 1.5\nwhile time.monotonic() < end: pass\n"
        done = subprocess.run([sys.executable, "-B", str(HERE / "test-under-load.py"), "exec", "--",
                               sys.executable, "-c", busy], env=dict(os.environ, **{tul.STATS_ENV: str(stats)}))
        self.assertEqual(done.returncode, 0)
        (line,) = [json.loads(text) for text in stats.read_text().splitlines()]
        share = line["usage_us"] / 1e6 / line["wall_s"]
        self.assertLess(share, 0.4, line)
        # The kernel counts periods only under a limit. How many of them stalled the process depends on what else
        # its CPUs run: beside eleven others, a busy one never used its quota up (w6/442).
        self.assertGreater(line["periods"], 0, line)
        # Its own cgroup is gone; other tests' may stand beside it (w6/m1172/t005).
        self.assertFalse(pathlib.Path(line["cgroup"]).exists(), line)


if __name__ == "__main__":
    unittest.main()
