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
"""Tests for the operator test selector ship-gates.sh runs (gate 22)."""

import contextlib
import io
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import operator_gate as gate

TYPES = "github.com/bex-co/bex/lego/types/"
WORKFLOW = """on:
  push:
    paths:
      - "lego/operator/**"
      - "lego/types/**"
      - "deploy/gitops/base/**"
      - "docs/operator-adr.md"
      - ".github/workflows/operator-test.yml"
"""


def git(*args):
    return subprocess.run(["git", "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false",
                           "-c", "core.hooksPath=/dev/null", *args],
                          check=True, capture_output=True, text=True).stdout


class OperatorGateTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        cwd = Path.cwd()
        os.chdir(Path(tmp.name).resolve())
        self.addCleanup(os.chdir, cwd)
        git("init", "-q", "-b", "main")
        self.write(gate.WORKFLOW, WORKFLOW)
        self.packages = {}
        # cmd/manager links the controller, which links leaf and a types
        # package; unit only tests against leaf; other stands alone.
        self.package("lego/types/tiers", TYPES + "tiers", embed=["tiers.yaml"])
        self.package("lego/operator/internal/leaf", gate.MODULE + "internal/leaf", embed=["table.json"],
                     Imports=[TYPES + "tiers"])
        self.package("lego/operator/internal/controller", gate.CONTROLLER, Imports=[gate.MODULE + "internal/leaf"],
                     tests={"suite_test.go": 'var _ = Describe("Apps", func() {\n\tos.ReadFile('
                                             '"../../../../deploy/gitops/base/admission.yaml")\n})\n',
                            "plain_test.go": 'func TestPlain(t *testing.T) {\n\tos.ReadFile('
                                             '"../../../../deploy/gitops/base/prometheus.yaml")\n}\n'})
        self.package("lego/operator/cmd/manager", gate.MODULE + "cmd/manager", Imports=[gate.CONTROLLER])
        self.package("lego/operator/internal/unit", gate.MODULE + "internal/unit",
                     XTestImports=[gate.MODULE + "internal/leaf"],
                     tests={"adr_test.go": 'func TestADR(t *testing.T) {\n\tos.ReadFile('
                                           '"../../../../docs/operator-adr.md")\n}\n'})
        self.package("lego/operator/internal/guard", gate.MODULE + "internal/guard",
                     tests={"guard_test.go": 'filepath.WalkDir(root, check) // ".go"\n'})
        self.package("lego/operator/internal/other", gate.MODULE + "internal/other")
        for path in ("lego/operator/internal/leaf/table.json", "lego/operator/internal/leaf/testdata/case.json",
                     "lego/operator/internal/leaf/testdata/page.md", "lego/types/tiers/tiers.yaml",
                     "lego/operator/config/crd/bases/apps.yaml", "lego/operator/config/rbac/role.yaml",
                     "lego/operator/config/manager/manager.yaml", "lego/operator/README.md",
                     "deploy/gitops/base/admission.yaml", "deploy/gitops/base/prometheus.yaml",
                     "deploy/gitops/base/loki.yaml", "docs/operator-adr.md", "docs/other.md"):
            self.write(path, "x\n")
        git("add", "-A")
        git("commit", "-qm", "base")
        self.base = git("rev-parse", "HEAD").strip()

    def write(self, path, text):
        Path(path).parent.mkdir(parents=True, exist_ok=True)
        Path(path).write_text(text)

    def package(self, directory, name, embed=(), tests=None, **imports):
        tests = tests or {"source_test.go": ""}
        self.write(f"{directory}/source.go", "package x\n")
        for filename, text in tests.items():
            self.write(f"{directory}/{filename}", text)
        self.packages[name] = dict(Dir=str(Path(directory).resolve()), GoFiles=["source.go"],
                                   TestGoFiles=sorted(tests), EmbedFiles=list(embed), **imports)

    @property
    def operator(self):
        return sorted(name for name in self.packages if name.startswith(gate.MODULE))

    def select(self, *paths):
        """What a commit changing paths selects, through the diff ship-gates.sh hands it."""
        for path in paths:
            self.write(path, Path(path).read_text() + "change\n" if Path(path).exists() else "new\n")
        git("add", "-A")
        git("commit", "-qm", "change")
        changes = gate.changed_inputs(self.base, "HEAD")
        controller, run = gate.select(self.packages, changes, "HEAD")
        return controller, [name.removeprefix(gate.MODULE) for name in run]

    def test_module_files_the_workflow_and_the_gate_itself_run_everything(self):
        for path in ("lego/operator/go.mod", "lego/operator/go.sum", "lego/types/go.mod", "lego/types/go.sum",
                     "lego/operator/hack/controller_shard.py", ".github/workflows/operator-test.yml",
                     "scripts/operator_gate.py"):
            with self.subTest(path=path):
                git("reset", "-q", "--hard", self.base)
                self.assertEqual(self.select(path), (True, [n.removeprefix(gate.MODULE) for n in self.operator]))

    def test_a_production_go_file_runs_its_importers_and_source_readers(self):
        self.assertEqual(self.select("lego/operator/internal/leaf/source.go"),
                         (True, ["cmd/manager", "internal/controller", "internal/guard", "internal/leaf",
                                 "internal/unit"]))

    def test_a_types_change_runs_the_operator_packages_that_link_it(self):
        self.assertEqual(self.select("lego/types/tiers/source.go"),
                         (True, ["cmd/manager", "internal/controller", "internal/guard", "internal/leaf",
                                 "internal/unit"]))

    def test_a_test_file_runs_its_own_package_alone(self):
        self.assertEqual(self.select("lego/operator/internal/leaf/source_test.go"), (False, ["internal/leaf"]))
        git("reset", "-q", "--hard", self.base)
        self.assertEqual(self.select("lego/operator/internal/controller/plain_test.go"),
                         (True, ["internal/controller"]))

    def test_a_go_change_that_reaches_no_controller_leaves_the_suite_out(self):
        self.assertEqual(self.select("lego/operator/internal/other/source.go"),
                         (False, ["internal/guard", "internal/other"]))

    def test_an_embedded_file_runs_importers_and_testdata_its_package(self):
        everything = [n.removeprefix(gate.MODULE) for n in self.operator]
        self.assertEqual(self.select("lego/operator/internal/leaf/table.json"), (True, everything))
        git("reset", "-q", "--hard", self.base)
        self.assertEqual(self.select("lego/types/tiers/tiers.yaml"), (True, everything))
        git("reset", "-q", "--hard", self.base)
        self.assertEqual(self.select("lego/operator/internal/leaf/testdata/case.json"), (False, everything))
        git("reset", "-q", "--hard", self.base)
        self.assertEqual(self.select("lego/operator/internal/leaf/testdata/page.md"), (False, ["internal/leaf"]))

    def test_a_manifest_a_ginkgo_spec_names_runs_the_suite(self):
        everything = [n.removeprefix(gate.MODULE) for n in self.operator]
        self.assertEqual(self.select("deploy/gitops/base/admission.yaml"), (True, everything))
        git("reset", "-q", "--hard", self.base)
        # A plain test names prometheus.yaml: no Ginkgo suite, as for one no test names.
        self.assertEqual(self.select("deploy/gitops/base/prometheus.yaml"), (False, everything))
        git("reset", "-q", "--hard", self.base)
        self.assertEqual(self.select("deploy/gitops/base/loki.yaml"), (False, everything))

    def test_config_runs_every_package_and_crd_and_rbac_the_suite_too(self):
        everything = [n.removeprefix(gate.MODULE) for n in self.operator]
        for path, controller in (("lego/operator/config/crd/bases/apps.yaml", True),
                                 ("lego/operator/config/rbac/role.yaml", True),
                                 ("lego/operator/config/manager/manager.yaml", False),
                                 # A Go file no listed package builds (an e2e build tag) is data too.
                                 ("lego/operator/test/e2e/e2e_test.go", False)):
            with self.subTest(path=path):
                git("reset", "-q", "--hard", self.base)
                self.assertEqual(self.select(path), (controller, everything))

    def test_markdown_counts_only_where_a_test_reads_it(self):
        self.assertEqual(self.select("docs/operator-adr.md"), (False, ["internal/unit"]))
        git("reset", "-q", "--hard", self.base)
        self.assertEqual(self.select("lego/operator/README.md"), (False, []))

    def test_a_push_outside_the_workflow_paths_selects_nothing(self):
        self.write("dashboard/src/x.ts", "x\n")
        self.assertEqual(self.select("docs/other.md", "dashboard/src/x.ts"), (False, []))
        self.assertEqual(gate.changed_inputs(self.base, "HEAD"), [])
        out = io.StringIO()
        with contextlib.redirect_stdout(out), mock.patch.object(gate, "list_packages") as listing:
            gate.main(self.base, "HEAD")
        self.assertEqual(out.getvalue(), "")
        listing.assert_not_called()

    def test_main_prints_the_plan(self):
        self.write("lego/operator/internal/leaf/source.go", "package x // edit\n")
        git("commit", "-qam", "leaf")
        out = io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(io.StringIO()), \
                mock.patch.object(gate, "list_packages", return_value=self.packages):
            gate.main(self.base, "HEAD")
        lines = out.getvalue().splitlines()
        self.assertEqual(lines[0], "controller")
        self.assertEqual(lines[1].split()[0], "packages")
        self.assertIn(gate.CONTROLLER, lines[1].split())
        self.assertNotIn(TYPES + "tiers", lines[1].split())


if __name__ == "__main__":
    unittest.main()
