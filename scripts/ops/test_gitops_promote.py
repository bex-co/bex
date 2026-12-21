#!/usr/bin/env python3
"""Unit tests for scripts/ops/gitops_promote.py: which commit production may move to."""

import ast
import contextlib
import io
import os
import pathlib
import re
import subprocess
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import gitops_promote as promote  # noqa: E402

PIN = "deploy/gitops/base/dashboard.yaml"
APP = """apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  source:
    repoURL: git@github.com:bex-co/bex.git
    targetRevision: main
    path: dashboard/deploy
    kustomize:
      images:
        - dashboard=ghcr.io/bex-co/bex-dashboard@sha256:{digest}
"""
HELM_APP = """apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - repoURL: oci://ghcr.io/bex-co/bex-charts/grafana
      path: .
      helm:
        valueFiles:
          - $values/deploy/gitops/base/values/grafana.values.yaml
    - repoURL: git@github.com:bex-co/bex.git
      targetRevision: main
      ref: values
    - repoURL: git@github.com:bex-co/bex.git
      targetRevision: main
      path: {path}
"""


def digest(n):
    return f"{n:064x}"


class GitopsPromoteTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        base = pathlib.Path(self.tmp.name)
        self.origin = base / "origin.git"
        self.clone = base / "clone"
        subprocess.run(["git", "init", "-q", "--bare", "-b", "main", str(self.origin)], check=True)
        subprocess.run(["git", "clone", "-q", str(self.origin), str(self.clone)], check=True, capture_output=True)
        cwd = os.getcwd()
        os.chdir(self.clone)
        self.addCleanup(os.chdir, cwd)
        for args in (("config", "user.email", "test@example.invalid"), ("config", "user.name", "test"),
                     ("config", "commit.gpgsign", "false")):
            self.git(*args)
        self.write(PIN, APP.format(digest=digest(1)))
        self.write("dashboard/deploy/deployment.yaml", "replicas: 2\n")
        self.validated = self.commit("manifests")

    def git(self, *args):
        return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout.strip()

    def write(self, path, text):
        target = self.clone / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(text)

    def commit(self, message):
        self.git("add", "-A")
        self.git("commit", "-q", "-m", message)
        self.git("push", "-q", "origin", "HEAD:main")
        return self.git("rev-parse", "HEAD")

    def production(self):
        result = subprocess.run(["git", "--git-dir", str(self.origin), "rev-parse", "-q", "--verify", "refs/heads/production"],
                                capture_output=True, text=True)
        return result.stdout.strip() or None

    def promote(self, *args):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            rc = promote.main(list(args))
        return rc, out.getvalue() + err.getvalue()

    def test_a_validated_commit_creates_production(self):
        self.assertEqual(self.promote("--validated", self.validated)[0], 0)
        self.assertEqual(self.production(), self.validated)

    def test_a_pin_write_back_after_the_validated_commit_goes_with_it(self):
        self.write(PIN, APP.format(digest=digest(2)))
        pinned = self.commit("chore(deploy): pin")
        self.assertEqual(self.promote("--validated", self.validated)[0], 0)
        self.assertEqual(self.production(), pinned)

    def test_an_unvalidated_manifest_change_stops_at_the_validated_commit(self):
        self.write("dashboard/deploy/deployment.yaml", "replicas: 3\n")
        self.commit("an unrendered manifest change")
        self.assertEqual(self.promote("--validated", self.validated)[0], 0)
        self.assertEqual(self.production(), self.validated)
        rc, out = self.promote("--validated", self.validated)
        self.assertEqual(rc, 0)
        self.assertIn("nothing to promote", out)

    def test_a_change_outside_the_manifests_goes_with_them(self):
        self.write("docs/note.md", "prose\n")
        tip = self.commit("docs")
        self.assertEqual(self.promote("--validated", self.validated)[0], 0)
        self.assertEqual(self.production(), tip)

    def test_a_reshaped_pin_is_a_manifest_change(self):
        self.write(PIN, APP.format(digest=digest(2)).replace("bex-dashboard@", "bex-dashboard-v2@"))
        self.commit("a renamed image")
        self.promote("--validated", self.validated)
        self.assertEqual(self.production(), self.validated)

    def test_deploy_moves_production_over_its_own_pin(self):
        self.promote("--validated", self.validated)
        self.write(PIN, APP.format(digest=digest(3)))
        pinned = self.commit("chore(deploy): pin")
        self.assertEqual(self.promote()[0], 0)
        self.assertEqual(self.production(), pinned)

    def test_deploy_never_carries_an_unvalidated_manifest_change(self):
        self.promote("--validated", self.validated)
        self.write("dashboard/deploy/deployment.yaml", "replicas: 3\n")
        self.commit("an unrendered manifest change")
        self.write(PIN, APP.format(digest=digest(3)))
        self.commit("chore(deploy): pin")
        self.assertEqual(self.promote()[0], 0)
        self.assertEqual(self.production(), self.validated)

    def test_without_production_deploy_creates_nothing(self):
        rc, out = self.promote()
        self.assertEqual(rc, 0)
        self.assertIsNone(self.production())

    def test_an_application_with_path_before_repoURL_refuses(self):
        self.write("deploy/gitops/base/path-first.yaml", PATH_FIRST_APP)
        tip = self.commit("an application whose path precedes its repoURL")
        rc, out = self.promote("--validated", tip)
        self.assertEqual(rc, 1)
        self.assertIn("infra/elsewhere", out)
        self.assertIsNone(self.production())

    def test_an_application_reading_outside_the_watched_paths_refuses(self):
        self.write("deploy/gitops/base/grafana.yaml", HELM_APP.format(path="infra/elsewhere"))
        tip = self.commit("an application on an unwatched path")
        rc, out = self.promote("--validated", tip)
        self.assertEqual(rc, 1)
        self.assertIn("infra/elsewhere", out)
        self.assertIsNone(self.production())


PATH_FIRST_APP = """apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  source:
    path: infra/elsewhere
    repoURL: git@github.com:bex-co/bex.git
"""
LIST_PATH_FIRST_APP = """apiVersion: argoproj.io/v1alpha1
kind: Application
spec:
  sources:
    - repoURL: oci://ghcr.io/bex-co/bex-charts/x
      path: charts/x
    - path: infra/elsewhere
      repoURL: git@github.com:bex-co/bex.git
"""


class SourcePathsTest(unittest.TestCase):
    def test_path_before_repoURL_in_a_single_source(self):
        self.assertEqual(promote.source_paths(PATH_FIRST_APP), ["infra/elsewhere"])

    def test_path_as_first_key_of_a_list_source_not_the_previous_sources(self):
        self.assertEqual(promote.source_paths(LIST_PATH_FIRST_APP), ["infra/elsewhere"])

    def test_quoted_repoURL_and_path(self):
        text = PATH_FIRST_APP.replace("path: infra/elsewhere", 'path: "infra/elsewhere"').replace(
            "repoURL: git@github.com:bex-co/bex.git", 'repoURL: "git@github.com:bex-co/bex.git"')
        self.assertEqual(promote.source_paths(text), ["infra/elsewhere"])

    def test_only_this_repository_s_sources_and_values_files_count(self):
        self.assertEqual(
            promote.source_paths(HELM_APP.format(path="deploy/gitops/charts/x")),
            ["deploy/gitops/base/values/grafana.values.yaml", "deploy/gitops/charts/x"],
        )

    def test_a_single_source(self):
        self.assertEqual(promote.source_paths(APP.format(digest=digest(1))), ["dashboard/deploy"])

    def test_the_real_tree_reads_only_watched_paths(self):
        root = HERE.parent.parent
        paths = []
        for path in sorted((root / "deploy").rglob("*.yaml")):
            paths += promote.source_paths(path.read_text())
        self.assertIn("lego/operator/config/default", paths)
        self.assertIn("infra/clusterapi/autoscaler-values.yaml", paths)
        for path in paths:
            self.assertTrue((path.rstrip("/") + "/").startswith(promote.WATCHED) or path in promote.WATCHED, path)


class PinsTest(unittest.TestCase):
    def test_pins_match_deploy_superseded(self):
        script = (HERE / "deploy-superseded.sh").read_text()
        python = re.search(r"<<'PY'\n(.*?)\nPY\n", script, re.S).group(1)
        for node in ast.walk(ast.parse(python)):
            if isinstance(node, ast.Assign) and getattr(node.targets[0], "id", "") == "generated":
                self.assertEqual(ast.literal_eval(node.value), promote.PINS)
                return
        self.fail("deploy-superseded.sh has no `generated` table")


if __name__ == "__main__":
    unittest.main()
