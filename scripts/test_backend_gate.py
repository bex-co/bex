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
"""Tests for the detached backend package selector."""

import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import backend_gate as gate


class BackendGateTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = Path(tmp.name).resolve()
        cwd = Path.cwd()
        os.chdir(self.root)
        self.addCleanup(os.chdir, cwd)
        self.packages = {}

    def package(self, name, source="", test="", **imports):
        directory = gate.BACKEND / name
        directory.mkdir(parents=True)
        (directory / "source.go").write_text(source)
        (directory / "source_test.go").write_text(test)
        self.packages[name] = dict(Dir=str(directory.resolve()), GoFiles=["source.go"],
                                   TestGoFiles=["source_test.go"], **imports)
        return directory / "source.go"

    def test_test_binary_includes_helpers_but_not_their_tests(self):
        self.package("internal/testenv")
        self.package("helper", Imports=["internal/testenv"])
        self.package("cmd/server", XTestImports=["helper"])
        self.package("fixture", source='os.Getenv("BEX_TEST_DB_URI")')
        self.package("db", TestImports=["fixture"])
        self.package("rules", test='exec.Command("promtool")')
        self.package("library", test='os.Getenv("BEX_TEST_LOKI_URL")')
        self.package("pure", Imports=["library"])
        parallel, serial, reused = gate.partition(self.packages, None)
        self.assertEqual(parallel, ["pure"])
        self.assertCountEqual(serial, self.packages.keys() - {"pure"})
        self.assertEqual(reused, [])

    def test_incremental_closure_includes_external_tests_and_source_guards(self):
        changed = self.package("leaf")
        self.package("middle", Imports=["leaf"])
        self.package("top", XTestImports=["middle"], test="BEX_TEST_DB_URI")
        self.package("guard", test='filepath.WalkDir(root, check) // ".go"')
        self.package("glob", test='filepath.Glob(filepath.Join("..", pkg, "*.go"))')
        self.package("other")
        parallel, serial, reused = gate.partition(self.packages, {changed})
        self.assertEqual(parallel, ["leaf", "middle", "guard", "glob"])
        self.assertEqual(serial, ["top"])
        self.assertEqual(reused, ["other"])
        unit, db, _ = gate.partition(self.packages, {changed.with_name("source_test.go")})
        self.assertEqual((unit, db), (["leaf"], []))
        self.assertEqual(gate.partition(self.packages, {changed.parent / "removed.go"})[2], ["other"])
        self.assertEqual(gate.partition(self.packages, {gate.BACKEND / "gone/pkg.go"})[2], [])

    def test_shared_changes_always_run_everything(self):
        gate.WORKFLOW.parent.mkdir(parents=True)
        gate.WORKFLOW.write_text('on:\n  push:\n    paths:\n      - "dashboard/**/*.graphql"\n')
        for path in ("lego/backend/internal/store/migrations/1.up.sql",
                     "lego/backend/internal/testenv/env.go", "lego/backend/go.mod",
                     "lego/backend/go.sum", "lego/backend/internal/api/openapi/spec.json",
                     "lego/backend/testdata/helper.go", "lego/types/types.go",
                     "deploy/gitops/authz/model.json", "dashboard/src/list.graphql", *gate.GATES):
            with self.subTest(path=path), mock.patch.object(
                    subprocess, "check_output", return_value=b"lego/backend/pkg/x.go\0" + os.fsencode(path)):
                self.assertIsNone(gate.changed_inputs("old", "new"))
        with mock.patch.object(subprocess, "check_output", return_value=b"docs/note.md\0lego/backend/pkg/x.go\0"):
            self.assertEqual(gate.changed_inputs("old", "new"), {gate.BACKEND / "pkg/x.go"})

if __name__ == "__main__":
    unittest.main()
