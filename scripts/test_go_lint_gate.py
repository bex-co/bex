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
"""Tests for the Go lint selector and lint run of ship-gates.sh's gate 26
(w22/m1221, w4/871), and for lego/operator/hack/deadcode.sh's module arguments it passes on."""

import os
from pathlib import Path
import re
import signal
import subprocess
import sys
import tempfile
import time
import unittest

ROOT = Path(__file__).resolve().parent.parent
sys.path.insert(0, str(ROOT / "scripts"))
import go_lint_gate as gate

HEAD = ["lego/cli/main.go", "lego/cli/internal/s3/s3.go", "lego/cli/internal/s3/s3_test.go",
        "lego/backend/internal/api/api.go", "lego/operator/internal/controller/app.go",
        "lego/types/tiers/tiers.go", "lego/types/go.mod"]


def plan(*changed, head=HEAD):
    lint, dead = gate.select(list(changed), head)
    return {m: sorted(p) for m, p in lint.items()}, dead


class SelectTests(unittest.TestCase):
    def test_a_cli_change_lints_its_package_and_dead_code_checks_cli_alone(self):
        self.assertEqual(plan("lego/cli/internal/s3/s3.go", "lego/cli/internal/s3/s3_test.go"),
                         ({"cli": ["./internal/s3"]}, {"cli"}))
        self.assertEqual(plan("lego/cli/main.go"), ({"cli": ["."]}, {"cli"}))

    def test_a_types_change_dead_code_checks_backend_and_operator(self):
        self.assertEqual(plan("lego/types/tiers/tiers.go"), ({"types": ["./tiers"]}, {"backend", "operator"}))

    def test_backend_and_operator_changes_select_each_module(self):
        self.assertEqual(plan("lego/backend/internal/api/api.go", "lego/operator/internal/controller/app.go"),
                         ({"backend": ["./internal/api"], "operator": ["./internal/controller"]},
                          {"backend", "operator"}))

    def test_the_workspace_selects_every_module_whole(self):
        everything = ({m: ["./..."] for m in gate.MODULES}, {"backend", "operator", "cli"})
        self.assertEqual(plan("lego/go.work"), everything)
        self.assertEqual(plan("lego/go.work.sum", "lego/cli/main.go"), everything)

    def test_a_module_file_selects_that_module_whole(self):
        self.assertEqual(plan("lego/cli/go.sum", "lego/cli/main.go"), ({"cli": ["./..."]}, {"cli"}))
        self.assertEqual(plan("lego/types/go.mod"), ({"types": ["./..."]}, {"backend", "operator"}))

    def test_a_lint_config_selects_lint_alone(self):
        self.assertEqual(plan("lego/backend/.golangci.yml"), ({"backend": ["./..."]}, set()))
        self.assertEqual(plan("lego/operator/.custom-gcl.yml"), ({m: ["./..."] for m in gate.MODULES}, set()))

    def test_the_reachability_check_or_its_exceptions_select_every_module_for_deadcode_alone(self):
        self.assertEqual(plan("lego/operator/hack/deadcode-test-only.txt"), ({}, {"backend", "operator", "cli"}))
        self.assertEqual(plan("lego/operator/hack/deadcode.sh", "lego/cli/main.go"),
                         ({"cli": ["."]}, {"backend", "operator", "cli"}))

    def test_markdown_testdata_and_non_module_files_select_nothing(self):
        self.assertEqual(plan("lego/cli/README.md", "docs/a.md", "lego/backend/internal/api/testdata/x.go",
                              "lego/operator/internal/build/testdata/native-common-gorust/main.go",
                              "lego/cli/_tools/gen.go", "lego/x.go", "lego/cli/hack/pin.sh"), ({}, set()))

    def test_a_removed_package_is_dead_code_checked_but_not_linted(self):
        self.assertEqual(plan("lego/cli/internal/gone/gone.go"), ({}, {"cli"}))


def git(cwd, *args):
    subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false",
                    "-c", "core.hooksPath=/dev/null", *args], cwd=cwd, check=True, capture_output=True)


class MainTests(unittest.TestCase):
    def run_gate(self, *edits):
        with tempfile.TemporaryDirectory() as tmp:
            git(tmp, "init", "-q", "-b", "main")
            for path in HEAD + ["docs/a.md"]:
                (Path(tmp) / path).parent.mkdir(parents=True, exist_ok=True)
                (Path(tmp) / path).write_text("package x\n")
            git(tmp, "add", "-A")
            git(tmp, "commit", "-qm", "base")
            for path, text in edits:
                if text is None:
                    os.remove(Path(tmp) / path)
                else:
                    (Path(tmp) / path).write_text(text)
            git(tmp, "add", "-A")
            git(tmp, "commit", "-qm", "push")
            done = subprocess.run([sys.executable, "-B", str(ROOT / "scripts/go_lint_gate.py"), "HEAD~1", "HEAD"],
                                  cwd=tmp, check=True, capture_output=True, text=True)
            return done.stdout

    def test_a_cli_push_prints_its_lint_and_deadcode_lines(self):
        self.assertEqual(self.run_gate(("lego/cli/internal/s3/s3.go", "package s3\n")),
                         "lint cli ./internal/s3\ndeadcode cli\n")

    def test_a_types_push_dead_code_checks_backend_then_operator(self):
        self.assertEqual(self.run_gate(("lego/types/tiers/tiers.go", "package tiers\n")),
                         "lint types ./tiers\ndeadcode backend operator\n")

    def test_a_deleted_file_counts_and_a_markdown_push_prints_nothing(self):
        self.assertEqual(self.run_gate(("lego/cli/internal/s3/s3_test.go", None)),
                         "lint cli ./internal/s3\ndeadcode cli\n")
        self.assertEqual(self.run_gate(("docs/a.md", "more\n")), "")


class RelintTests(unittest.TestCase):
    CONFIG, MAKEFILE = "lego/%s/.golangci.yml", "lego/operator/Makefile"
    PLUGINS = "lego/operator/.custom-gcl.yml"
    PLAN = "lint backend ./internal/api\nlint cli ./...\ndeadcode backend cli\n"

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.repo = Path(tmp.name)
        git(self.repo, "init", "-q", "-b", "main")
        self.commit({self.CONFIG % "backend": "min-complexity: 60\n", self.CONFIG % "cli": "min-complexity: 60\n",
                     self.MAKEFILE: "GOLANGCI_LINT_VERSION ?= v2.0.0\nDEADCODE_VERSION ?= v0.1.0\n",
                     self.PLUGINS: "version: v2.0.0\nplugins:\n  - module: a\n    version: v0.1.0\n"})

    def commit(self, files):
        for path, text in files.items():
            (self.repo / path).parent.mkdir(parents=True, exist_ok=True)
            (self.repo / path).write_text(text)
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-qm", "x")

    def relint(self, passed="HEAD~1", plan=PLAN):
        done = subprocess.run([sys.executable, "-B", str(ROOT / "scripts/go_lint_gate.py"), "--relint", passed, "HEAD"],
                              cwd=self.repo, input=plan, check=True, capture_output=True, text=True)
        return done.stdout.strip().splitlines()

    def test_only_the_module_whose_config_changed_is_linted_again(self):
        self.commit({self.CONFIG % "backend": "min-complexity: 50\n", "lego/backend/a.go": "package a\n"})
        self.assertEqual(self.relint(), ["lint backend ./internal/api"])
        self.commit({self.CONFIG % "types": "a config the module did not have\n"})
        self.assertEqual(self.relint(plan="lint types ./tiers\n" + self.PLAN), ["lint types ./tiers"])

    def test_a_new_golangci_lint_version_lints_every_planned_module_again(self):
        self.commit({self.MAKEFILE: "GOLANGCI_LINT_VERSION ?= v2.1.0\nDEADCODE_VERSION ?= v0.1.0\n"})
        self.assertEqual(self.relint(), ["lint backend ./internal/api", "lint cli ./..."])
        self.commit({self.PLUGINS: "version: v2.1.0\nplugins:\n  - module: a\n    version: v0.1.0\n"})
        self.assertEqual(self.relint(), ["lint backend ./internal/api", "lint cli ./..."])

    def test_any_other_change_lints_nothing_again(self):
        self.commit({"lego/backend/a.go": "package a\n", "lego/cli/go.mod": "module cli\n",
                     self.CONFIG % "operator": "min-complexity: 50\n",
                     self.MAKEFILE: "GOLANGCI_LINT_VERSION ?= v2.0.0\nDEADCODE_VERSION ?= v0.2.0\n"})
        self.assertEqual(self.relint(), [])

    def test_a_passing_commit_git_no_longer_has_lints_again(self):
        self.assertEqual(self.relint(passed="0" * 40), ["lint backend ./internal/api", "lint cli ./..."])


# Stands in for golangci-lint: a function with more than three `if`s is an issue
# on its `func` line, as gocyclo reports one. --new-from-merge-base would hide
# it, so the stub refuses the flag.
LINTER = """#!{python}
import json, os, re, sys, time
args = sys.argv[1:]
with open({log!r}, "a") as f:
    f.write(" ".join(a for a in args if not a.startswith("--output")) + "\\n")
if os.path.exists({log!r} + ".blocks"):
    open({log!r} + ".pid", "w").write(str(os.getpid()))
    time.sleep(60)
if os.path.exists({log!r} + ".crash"):
    sys.exit(3)
assert not any(a.startswith("--new") for a in args), args
found = []
for d in [a for a in args[1:] if not a.startswith("--")]:
    for name in sorted(os.listdir(d)):
        if name.endswith(".go"):
            path = os.path.relpath(os.path.join(d, name))
            for n, line in enumerate(open(path), 1):
                if line.startswith("func "):
                    found.append([path, n, line.split()[1], 1])
                elif found:
                    found[-1][3] += line.count("if ")
found = [dict(FromLinter="gocyclo", Text=f"cyclomatic complexity {{c}} of func `{{fn}}` is high (> 4)",
              Pos=dict(Filename=path, Line=n)) for path, n, fn, c in found if c > 4]
for i in found:
    print("{{Filename}}:{{Line}}: ".format(**i["Pos"]) + i["Text"])
report = [a.split("=", 1)[1] for a in args if a.startswith("--output.json.path=")][0]
json.dump(dict(Issues=found), open(report, "w"))
sys.exit(1 if found else 0)
"""


def func(name, ifs):
    return f"func {name} {{\n" + "\tif x {}\n" * ifs + "}\n"


class LintTests(unittest.TestCase):
    S3 = "lego/cli/internal/s3/s3.go"

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)
        self.repo = self.tmp / "repo"
        self.repo.mkdir()
        self.log = self.tmp / "lint.log"
        self.tool = self.tmp / "golangci-lint"
        self.tool.write_text(LINTER.format(python=sys.executable, log=str(self.log)))
        # `go list` of directories that all hold Go files.
        (self.tmp / "go").write_text('#!/bin/sh\nshift 4\nfor p; do echo "$PWD/$p"; done\n')
        for path in (self.tool, self.tmp / "go"):
            path.chmod(0o755)
        git(self.repo, "init", "-q", "-b", "main")

    def commit(self, text, path=S3):
        (self.repo / path).parent.mkdir(parents=True, exist_ok=True)
        (self.repo / path).write_text("package s3\n" + text)
        git(self.repo, "add", "-A")
        git(self.repo, "commit", "-qm", "x")

    def command(self, *patterns):
        return ([sys.executable, "-B", str(ROOT / "scripts/go_lint_gate.py"), "--lint", str(self.tool), "HEAD~1", "cli",
                 *(patterns or ["./internal/s3"])],
                {"cwd": self.repo, "env": {**os.environ, "PATH": f"{self.tmp}:{os.environ['PATH']}"}, "text": True})

    def lint(self, *patterns):
        args, kwargs = self.command(*patterns)
        return subprocess.run(args, capture_output=True, **kwargs)

    def runs(self):
        return len(self.log.read_text().splitlines())

    def test_a_function_that_outgrows_the_limit_on_an_unchanged_func_line_fails_and_is_named(self):
        self.commit(func("Grown", 3))
        self.commit(func("Grown", 5))
        done = self.lint()
        self.assertEqual(done.returncode, 1, done.stderr)
        self.assertIn("issues this push adds to lego/cli: fix them", done.stderr)
        self.assertIn("  lego/cli/internal/s3/s3.go:2: cyclomatic complexity 6 of func `Grown`", done.stderr)

    def test_a_function_main_already_has_over_the_limit_passes_wherever_it_moved(self):
        self.commit(func("Old", 5))
        self.commit("// a note\n" + func("Fine", 1) + func("Old", 5))
        done = self.lint()
        self.assertEqual(done.returncode, 0, done.stderr)
        self.assertIn("lego/cli already has the issues above at the merge base", done.stderr)

    def test_only_the_new_issue_is_named_beside_an_old_one(self):
        self.commit(func("Old", 5))
        self.commit(func("Old", 5) + func("New", 5))
        done = self.lint()
        self.assertEqual(done.returncode, 1)
        named = done.stderr.split("issues this push adds")[1]
        self.assertIn("`New`", named)
        self.assertNotIn("`Old`", named)

    def test_a_clean_push_lints_once_and_an_issue_lints_only_its_linter_and_package_at_the_base(self):
        self.commit(func("A", 1))
        self.commit(func("A", 2))
        self.assertEqual(self.lint().returncode, 0)
        self.assertEqual(self.runs(), 1)
        self.commit(func("A", 5))
        self.lint()
        self.assertEqual(self.runs(), 3)
        last = self.log.read_text().splitlines()[-1]
        self.assertIn("--enable-only=gocyclo", last)
        self.assertTrue(last.endswith("/lego/cli/./internal/s3"), last)

    def test_a_package_the_push_adds_has_nothing_at_the_base(self):
        self.commit(func("A", 1))
        self.commit(func("B", 5), "lego/cli/internal/fresh/f.go")
        done = self.lint("./internal/fresh")
        self.assertEqual((done.returncode, self.runs()), (1, 1), done.stderr)

    def test_a_linter_that_cannot_run_fails(self):
        self.commit(func("A", 1))
        self.commit(func("A", 2))
        (self.tmp / "lint.log.crash").touch()
        done = self.lint()
        self.assertEqual(done.returncode, 1)
        self.assertIn("golangci-lint could not run in lego/cli (exit 3)", done.stderr)

    def test_a_stopped_run_stops_its_linter(self):
        self.commit(func("A", 1))
        self.commit(func("A", 2))
        (self.tmp / "lint.log.blocks").touch()
        args, kwargs = self.command()
        pid_file = self.tmp / "lint.log.pid"
        with subprocess.Popen(args, stderr=subprocess.DEVNULL, **kwargs) as gate_run:
            for _ in range(200):
                if pid_file.exists() and pid_file.read_text():
                    break
                time.sleep(0.05)
            gate_run.send_signal(signal.SIGTERM)
            self.assertEqual(gate_run.wait(20), 143)
        with self.assertRaises(ProcessLookupError):
            os.kill(int(pid_file.read_text()), 0)

    def test_two_alike_are_two(self):
        def issue(line, text="string `a` has 5 occurrences"):
            return {"FromLinter": "goconst", "Text": text, "Pos": {"Filename": "a/b.go", "Line": line}}
        self.assertEqual(gate.added([issue(9, "string `a` has 6 occurrences")], [issue(1)]), [])
        self.assertEqual(len(gate.added([issue(1), issue(9)], [issue(1)])), 2)


# What the stub analyzer reports for each module's roots, counting tests as
# callers: backend and operator both reach types/shared.go's function, only
# backend reports types/one.go's.
FINDINGS = {
    "./backend/...": "backend/a.go:1:1: unreachable func: A\ntypes/shared.go:1:1: unreachable func: S\n"
                     "types/one.go:1:1: unreachable func: O\n",
    "./operator/...": "operator/o.go:1:1: unreachable func: O\ntypes/shared.go:1:1: unreachable func: S\n",
    "./cli/...": "cli/c.go:1:1: unreachable func: C\n",
}
# What it adds analysing the production build alone: functions only tests
# call, one in a test-support package, and the listed exceptions.
PRODUCTION = {
    "./backend/...": "backend/internal/x/x.go:2:6: unreachable func: Service.only\n"
                     "backend/internal/x/xtest/fake.go:1:6: unreachable func: Fake\n"
                     "backend/internal/kept/kept.go:3:6: unreachable func: Kept\n"
                     "types/v1/t.go:4:6: unreachable func: Both\ntypes/v1/t.go:5:6: unreachable func: BackendOnly\n",
    "./operator/...": "operator/internal/testenv/env.go:1:6: unreachable func: Env\n"
                      "types/v1/t.go:4:6: unreachable func: Both\n",
    "./cli/...": "cli/internal/fakes3/s3.go:1:6: unreachable func: Fake\n",
}
EXCEPTIONS = """# kept on purpose
backend/internal/kept.Kept   another package's tests need it
"""


class WorkflowTests(unittest.TestCase):
    """go-lint.yml runs `make lint` in halves, so a half left out of either is a check CI no longer makes."""

    def test_the_jobs_run_every_half_of_make_lint(self):
        makefile = (ROOT / "lego/operator/Makefile").read_text()
        recipe = re.search(r"^lint:.*\n((?:\t.*\n)+)", makefile, re.MULTILINE).group(1)
        halves = re.findall(r"\$\(MAKE\) --no-print-directory lint-(\w+)", recipe)
        workflow = (ROOT / ".github/workflows/go-lint.yml").read_text()
        matrix = re.search(r"^ +check: \[(.*)\]$", workflow, re.MULTILINE).group(1).split(", ")
        self.assertIn("run: make lint-${{ matrix.check }}\n", workflow)
        self.assertEqual(sorted(matrix), sorted(halves))

    def test_no_lint_plugin_floats(self):
        config = (ROOT / "lego/operator/.custom-gcl.yml").read_text()
        versions = re.findall(r"^ *version: (\S+)$", config, re.MULTILINE)
        self.assertEqual(len(versions), 1 + config.count("- module:"))
        for version in versions:
            self.assertRegex(version, r"^v\d+\.\d+\.\d+$")


class DeadcodeScriptTests(unittest.TestCase):
    """Runs a copy of hack/deadcode.sh, beside its own exception list, on a stub
    analyzer."""

    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)
        hack = self.tmp / "repo/lego/operator/hack"
        hack.mkdir(parents=True)
        self.script = hack / "deadcode.sh"
        self.script.write_text((ROOT / "lego/operator/hack/deadcode.sh").read_text())
        self.exceptions = hack / "deadcode-test-only.txt"
        self.exceptions.write_text(EXCEPTIONS)
        (self.tmp / "repo/scripts").mkdir()
        (self.tmp / "repo/scripts/heavy_lock.py").write_text((ROOT / "scripts/heavy_lock.py").read_text())
        self.stub = self.tmp / "deadcode"
        script = ["#!/bin/sh", "for last; do :; done",
                  'case " $* " in *" -test "*) pass=test ;; *) pass=production ;; esac',
                  f'echo "$pass ${{GOOS:-}} $last" >>"{self.tmp}/ran"', f'[ ! -e "{self.tmp}/broken" ] || exit 3',
                  f'[ ! -e "{self.tmp}/broken-$pass" ] || exit 4', f'[ ! -e "{self.tmp}/clean" ] || exit 0',
                  'case "$pass $last" in']
        script += [f"  'test {pkg}') printf '{out}' ;;".replace("\n", "\\n") for pkg, out in FINDINGS.items()]
        script += [f"  'production {pkg}') printf '{FINDINGS[pkg] + out}' ;;".replace("\n", "\\n")
                   for pkg, out in PRODUCTION.items()]
        self.stub.write_text("\n".join([*script, "esac", ""]))
        self.stub.chmod(0o755)

    def deadcode(self, *modules):
        env = {**os.environ, "BEX_HEAVY_LOCK_FILE": str(self.tmp / "heavy.lock")}
        env.pop("BEX_HEAVY_LOCK_HELD", None)
        env.pop("GOOS", None)
        return subprocess.run(["bash", str(self.script), str(self.stub), *modules], env=env,
                              capture_output=True, text=True)

    def ran(self):
        path = self.tmp / "ran"
        return path.read_text().splitlines() if path.exists() else []

    def unreachable(self, done):
        return [line for line in done.stdout.splitlines() if "unreachable func" in line]

    def test_no_module_analyses_all_three_and_keeps_types_findings_both_report(self):
        done = self.deadcode()
        self.assertEqual(done.returncode, 1)
        self.assertEqual(self.unreachable(done),
                         ["backend/a.go:1:1: unreachable func: A", "operator/o.go:1:1: unreachable func: O",
                          "cli/c.go:1:1: unreachable func: C", "types/shared.go:1:1: unreachable func: S"])
        self.assertEqual(self.ran(), ["test  ./backend/...", "production linux ./backend/...",
                                      "test  ./operator/...", "production linux ./operator/...",
                                      "test  ./cli/...", "production linux ./cli/..."])

    def test_a_named_module_is_the_only_analysis(self):
        done = self.deadcode("cli")
        self.assertEqual((done.returncode, done.stdout), (1, "cli/c.go:1:1: unreachable func: C\n"))
        self.assertEqual(self.ran(), ["test  ./cli/...", "production linux ./cli/..."])

    def test_one_of_backend_and_operator_drops_its_half_checked_types_findings(self):
        done = self.deadcode("backend")
        self.assertEqual(self.unreachable(done), ["backend/a.go:1:1: unreachable func: A"])
        done = self.deadcode("operator", "backend")
        self.assertEqual(self.unreachable(done), ["backend/a.go:1:1: unreachable func: A",
                                                  "operator/o.go:1:1: unreachable func: O",
                                                  "types/shared.go:1:1: unreachable func: S"])

    def test_a_function_only_tests_call_fails_outside_test_support_and_the_list(self):
        done = self.deadcode("operator", "backend")
        self.assertEqual(done.returncode, 1)
        self.assertEqual([line for line in done.stdout.splitlines() if "only tests call" in line],
                         ["backend/internal/x/x.go:2:6: only tests call func: Service.only",
                          "types/v1/t.go:4:6: only tests call func: Both"])
        self.assertIn("list it with its reason in operator/hack/deadcode-test-only.txt", done.stderr)

    def test_an_exception_with_no_reason_or_listed_twice_or_in_no_module_fails(self):
        self.exceptions.write_text("backend/internal/kept.Kept\nbackend/internal/kept.Kept twice\n"
                                   "lego/backend/internal/kept.Kept prefixed\n")
        done = self.deadcode("cli")
        self.assertEqual(done.returncode, 1)
        self.assertIn("deadcode-test-only.txt:1: backend/internal/kept.Kept: give the reason it stays", done.stdout)
        self.assertIn("deadcode-test-only.txt:2: backend/internal/kept.Kept is listed twice", done.stdout)
        self.assertIn("deadcode-test-only.txt:3: lego/backend/internal/kept.Kept is in no module this checks",
                      done.stdout)

    def test_a_stale_exception_fails_only_where_its_module_was_analysed(self):
        self.exceptions.write_text(EXCEPTIONS + "backend/internal/gone.Gone its caller was removed\n"
                                   "types/v1.BackendOnly operator reaches it\n")
        self.assertNotIn("stale", self.deadcode("cli").stdout)
        self.assertNotIn("types/v1.BackendOnly", self.deadcode("backend").stdout)
        done = self.deadcode("backend", "operator")
        self.assertEqual(done.returncode, 1)
        self.assertIn("deadcode-test-only.txt:3: backend/internal/gone.Gone: stale", done.stdout)
        self.assertIn("deadcode-test-only.txt:4: types/v1.BackendOnly: stale", done.stdout)
        self.assertNotIn("backend/internal/kept.Kept", done.stdout)

    def test_a_clean_run_passes_and_a_failed_analysis_fails(self):
        (self.tmp / "clean").touch()
        self.assertEqual(self.deadcode("cli").returncode, 0)
        (self.tmp / "broken").touch()
        done = self.deadcode("cli")
        self.assertEqual(done.returncode, 1)
        self.assertIn("the cli analysis failed (exit 3)", done.stderr)
        (self.tmp / "broken").unlink()
        (self.tmp / "broken-production").touch()
        done = self.deadcode("backend")
        self.assertEqual(done.returncode, 1)
        self.assertIn("the backend production analysis failed (exit 4)", done.stderr)
        self.assertNotIn("stale", done.stdout)

    def test_an_unknown_module_is_refused_before_any_analysis(self):
        done = self.deadcode("cli", "types")
        self.assertEqual(done.returncode, 2)
        self.assertIn("unknown module types", done.stderr)
        self.assertEqual(self.ran(), [])


if __name__ == "__main__":
    unittest.main()
