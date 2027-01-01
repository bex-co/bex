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
"""Tests for isolation_matrix_due.py, on throwaway repositories."""

import importlib.util
import pathlib
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("isolation_matrix_due", HERE / "isolation_matrix_due.py")
imd = importlib.util.module_from_spec(spec)
sys.modules["isolation_matrix_due"] = imd
spec.loader.exec_module(imd)

ROOT = HERE.parents[1]


class Verdict(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = pathlib.Path(self.tmp.name)
        self.sh("git", "init", "-q", "-b", "main")
        self.sh("git", "config", "user.email", "t@example.com")
        self.sh("git", "config", "user.name", "t")
        (self.repo / ".github").mkdir()
        (self.repo / imd.PATHS).write_text("# fixture\nlego/backend/internal/sandbox/**\n!**/*_test.go\n")
        self.commit("lego/backend/internal/sandbox/groups.go", "feat: first")
        self.first = self.pin()

    def tearDown(self):
        self.tmp.cleanup()

    def sh(self, *args):
        return subprocess.run(args, cwd=self.repo, check=True, capture_output=True, text=True).stdout.strip()

    def commit(self, path, subject):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(subject)
        self.sh("git", "add", "-A")
        self.sh("git", "commit", "-q", "-m", subject)
        self.sh("git", "update-ref", "refs/remotes/origin/main", "HEAD")
        return self.sh("git", "rev-parse", "HEAD")

    def pin(self):
        """deploy.yml's write-back: pin HEAD, and return the producer."""
        producer = self.sh("git", "rev-parse", "HEAD")
        self.commit("deploy/gitops/pin", f"chore(deploy): pin platform images to {producer[:12]} [skip ci]")
        return producer

    def test_a_range_that_changes_a_listed_path_is_due(self):
        self.commit("lego/backend/internal/sandbox/credentials.go", "feat: a Developer creates a credential")
        self.commit("dashboard/x.tsx", "feat: a page")
        deployed = self.pin()
        due, why = imd.verdict(self.repo, deployed)
        self.assertTrue(due, why)
        self.assertIn("lego/backend/internal/sandbox/credentials.go", why)
        self.assertNotIn("dashboard", why)

    def test_a_range_that_changes_only_other_paths_is_not_due(self):
        self.commit("dashboard/x.tsx", "feat: a page")
        self.commit("lego/backend/internal/sandbox/groups_test.go", "test: an excluded test file")
        due, why = imd.verdict(self.repo, self.pin())
        self.assertFalse(due, why)
        self.assertIn("changes nothing", why)

    def test_the_range_starts_at_the_previous_pin_not_at_an_older_one(self):
        self.commit("lego/backend/internal/sandbox/groups.go", "feat: changed before the middle pin")
        self.pin()
        self.commit("dashboard/x.tsx", "feat: a page")
        due, why = imd.verdict(self.repo, self.pin())
        self.assertFalse(due, why)

    def test_a_deploy_run_that_pinned_nothing_is_not_due(self):
        unpinned = self.commit("lego/backend/internal/sandbox/groups.go", "feat: not deployed yet")
        due, why = imd.verdict(self.repo, unpinned)
        self.assertFalse(due, why)
        self.assertIn("put nothing live", why)

    def test_a_range_that_edits_a_manifest_the_matrix_proves_is_due(self):
        (self.repo / imd.PATHS).write_text((ROOT / imd.PATHS).read_text())
        self.commit("dashboard/x.tsx", "chore: the committed list")
        self.pin()
        for path in ("deploy/gitops/base/network-policies.yaml", "deploy/gitops/base/tenant-node-egress.yaml",
                     "deploy/gitops/base/datastore-control-egress.yaml", "deploy/opensandbox/server-in-cluster.yaml",
                     "deploy/gitops/charts/opensandbox-controller/templates/clusterrole.yaml"):
            with self.subTest(path=path):
                self.commit(path, f"fix: {path}")
                due, why = imd.verdict(self.repo, self.pin())
                self.assertTrue(due, why)

    def test_the_first_pin_in_reach_is_due(self):
        due, why = imd.verdict(self.repo, self.first)
        self.assertTrue(due, why)

    def test_a_sha_the_history_lacks_is_unusable(self):
        with self.assertRaises(subprocess.CalledProcessError):
            imd.verdict(self.repo, "0" * 40)


class PathsFile(unittest.TestCase):
    def test_the_committed_list_reads(self):
        spec = imd.pathspec((ROOT / imd.PATHS).read_text())
        self.assertIn(":(glob)lego/backend/internal/sandbox/**", spec)
        self.assertIn(":(exclude,glob)**/*_test.go", spec)

    def test_every_listed_path_exists(self):
        # A path renamed away would silently stop triggering the matrix.
        for line in (ROOT / imd.PATHS).read_text().splitlines():
            glob = line.strip()
            if not glob or glob.startswith(("#", "!")):
                continue
            found = subprocess.run(["git", "-C", str(ROOT), "ls-files", "--", f":(glob){glob}"],
                                   check=True, capture_output=True, text=True).stdout
            self.assertTrue(found.strip(), f"{imd.PATHS}: {glob} matches no tracked file")

    def test_a_list_with_no_path_is_refused(self):
        with self.assertRaises(ValueError):
            imd.pathspec("# only a comment\n!**/*.md\n")


if __name__ == "__main__":
    unittest.main()
