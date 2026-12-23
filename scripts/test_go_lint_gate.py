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
"""Tests for the Go lint selector ship-gates.sh runs (gate 26, w22/m1221), and
for lego/operator/hack/deadcode.sh's module arguments it passes on."""

import os
from pathlib import Path
import subprocess
import sys
import tempfile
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
