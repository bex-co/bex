#!/usr/bin/env python3
import os
import pathlib
import re
import shutil
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import dashboard_image_env  # noqa: E402

ROOT = dashboard_image_env.ROOT
DEPLOY = (ROOT / dashboard_image_env.WORKFLOW).read_text()
SCRIPT = "scripts/dashboard_image_env.py"
STEP = """\
      - id: build_dashboard
        with:
          build-args: |
            VITE_A=a=b
            OTHER=${{ vars.OTHER }}

            VITE_B=
          tags: x
      - id: next
        with:
          build-args: |
            VITE_NOT_THE_DASHBOARDS=1
"""


class ImageEnvTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.root = pathlib.Path(tmp.name)
        for directory in ("scripts", ".github/workflows", "dashboard", "bin"):
            (self.root / directory).mkdir(parents=True)
        shutil.copy(ROOT / SCRIPT, self.root / SCRIPT)
        yarn = self.root / "bin/yarn"
        yarn.write_text('#!/bin/sh\necho "yarn $*"\nenv | grep ^VITE_\n[ "$1" != fails ] || exit 7\n')
        yarn.chmod(0o755)

    def run_in(self, directory, command, workflow, **env):
        (self.root / dashboard_image_env.WORKFLOW).write_text(workflow)
        env = os.environ | {"PATH": f"{self.root / 'bin'}:{os.environ['PATH']}"} | env
        return subprocess.run(command, cwd=self.root / directory, env=env, capture_output=True, text=True)

    def test_reads_the_dashboard_steps_vite_args_alone(self):
        self.assertEqual(dashboard_image_env.image_env(STEP), {"VITE_A": "a=b", "VITE_B": ""})

    def test_a_command_gets_those_settings_and_no_other(self):
        command = [sys.executable, "-B", f"../{SCRIPT}", "yarn", "build", "--flag"]
        ran = self.run_in("dashboard", command, STEP, VITE_A="mine", VITE_SHELL_WS_URL="ws://localhost")
        self.assertEqual((ran.returncode, ran.stderr), (0, ""))
        self.assertEqual(sorted(ran.stdout.splitlines()), ["VITE_A=a=b", "VITE_B=", "yarn build --flag"])

    def test_a_commands_failure_is_its_own(self):
        self.assertEqual(self.run_in(".", [sys.executable, "-B", SCRIPT, "yarn", "fails"], STEP).returncode, 7)

    def test_settings_it_cannot_read_run_nothing(self):
        for workflow, message in (
            ("jobs: {}\n", "has no build_dashboard step"),
            (STEP.replace("VITE_A=a=b", "VITE_A=${{ vars.A }}"), "must give the dashboard's VITE_A as a literal value"),
            (STEP.replace("VITE_A=a=b", "VITE_A"), "must give the dashboard's VITE_A as a literal value"),
            (re.sub(r" +VITE_[AB]=.*\n", "", STEP), "no VITE_* build arg"),
        ):
            with self.subTest(message=message):
                ran = self.run_in(".", [sys.executable, "-B", SCRIPT, "yarn", "build"], workflow)
                self.assertEqual((ran.returncode, ran.stdout), (2, ""))
                self.assertIn(message, ran.stderr)

    def test_the_image_builds_with_every_setting_deploy_yml_passes(self):
        # Docker only warns of a build arg the Dockerfile does not declare, and
        # one it declares and deploy.yml does not pass is set, and empty.
        dockerfile = (ROOT / "dashboard/Dockerfile").read_text()
        for form in (r"^ARG (VITE_\w+)$", r"^ENV (VITE_\w+)=\$\1$"):
            self.assertEqual(set(re.findall(form, dockerfile, re.M)), set(dashboard_image_env.image_env(DEPLOY)), form)

    def test_the_browser_calls_kratos_and_bex_api_on_the_dashboards_own_host(self):
        # The session cookie is host-only on dashboard.bex.co (docs/ADR012-auth.md
        # §5): a browser base on another host would get no session, and Kratos
        # answers no other origin.
        env = dashboard_image_env.image_env(DEPLOY)
        self.assertEqual(env["VITE_KRATOS_PUBLIC_URL"], "https://dashboard.bex.co/kratos")
        self.assertEqual(env["VITE_API_URL"], "https://dashboard.bex.co/graphql")

    def test_dashboard_test_yml_builds_with_what_deploy_yml_says(self):
        # A changed and an added setting reach the workflow's own build step.
        # ship-gates.apps.test.sh holds the ship gate's build to the same.
        steps = (ROOT / ".github/workflows/dashboard-test.yml").read_text()
        builds = re.findall(r"^ +working-directory: dashboard\n +run: (.*\byarn build\b.*)$", steps, re.M)
        self.assertEqual(len(builds), 1, "dashboard-test.yml's production build")
        moved = re.sub(r"^( +)VITE_API_URL=.*$", r"\1VITE_API_URL=https://changed.test\n\1VITE_ADDED=1", DEPLOY, count=1, flags=re.M)
        want = dashboard_image_env.image_env(DEPLOY) | {"VITE_API_URL": "https://changed.test", "VITE_ADDED": "1"}
        ran = self.run_in("dashboard", ["bash", "-c", builds[0]], moved, VITE_API_URL="http://localhost")
        self.assertEqual(ran.returncode, 0, ran.stderr)
        self.assertEqual(sorted(ran.stdout.splitlines()), sorted(["yarn build", *(f"{k}={v}" for k, v in want.items())]))


if __name__ == "__main__":
    unittest.main()
