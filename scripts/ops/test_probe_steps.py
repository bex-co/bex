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
"""The production jobs' steps that print what a script read, run as GitHub runs them, on a stub script.

A probe's output goes to a public log and, when it fails, to a public issue
(docs/ADR019-infra-credentials.md §Decision 5). Each step below keeps the
probe's exit code and passes on only what scripts/ops/lib/public_log.py leaves.
"""
import os
import pathlib
import re
import shutil
import subprocess
import tempfile
import unittest

import yaml

ROOT = pathlib.Path(__file__).resolve().parents[2]
ADDRESS = "203.0.113.10"
WORKSPACE = "tea-c0ffee00000000000001"
# What a probe prints when kubectl cannot reach the API server.
PROBE = f"""#!/usr/bin/env bash
echo "RESULT type=request status=dark"
echo "FAIL: {WORKSPACE}: dial tcp {ADDRESS}:443: connect: connection refused" >&2
exit "$STUB_CODE"
"""
PYTHON_PROBE = f"""import os, sys
print("RESULT type=request status=dark", flush=True)
sys.exit(print("FAIL: {WORKSPACE}: dial tcp {ADDRESS}:443: connect: connection refused", file=sys.stderr)
         or int(os.environ["STUB_CODE"]))
"""
# (workflow, job, probe step id, the script it runs)
PROBES = (
    ("alerting-heartbeat", "heartbeat", "check", "alerting-heartbeat.sh"),
    ("isolation-matrix", "isolation-matrix", "tenant", "verify-tenant-isolation.sh"),
    ("isolation-matrix", "isolation-matrix", "sandbox", "verify-sandbox-isolation-live.sh"),
    ("isolation-matrix", "isolation-matrix", "broker", "verify-sandbox-isolation-live.sh"),
    ("ssh-edge-liveness", "request-logs-liveness", "probe", "request-logs-liveness.sh"),
    ("ssh-edge-liveness", "request-logs-liveness", "wildcard", "wildcard-delegation-liveness.sh"),
    ("ssh-edge-liveness", "request-logs-liveness", "volumes", "hcloud_volumes.py"),
)


def steps(workflow, job):
    document = yaml.safe_load((ROOT / f".github/workflows/{workflow}.yml").read_text())
    return document["jobs"][job]["steps"]


def expand(text, outputs):
    """`${{ steps.<id>.outputs.<name> }}` pasted in as text, as GitHub does; any other expression is empty."""
    def value(match):
        found = re.fullmatch(r"steps\.\w+\.outputs\.(\w+)", match.group(1).strip())
        return outputs.get(found.group(1), "") if found else ""
    return re.sub(r"\$\{\{(.*?)\}\}", value, str(text))


class Workspace:
    """A checkout holding the real redactor and stubs for everything a step would reach."""

    def __init__(self, directory):
        self.path = pathlib.Path(directory, "work")
        self.temp = pathlib.Path(directory, "runner-temp")
        self.output = pathlib.Path(directory, "output")
        self.bin = pathlib.Path(directory, "bin")
        (self.path / "scripts/ops/lib").mkdir(parents=True)
        self.temp.mkdir()
        self.bin.mkdir()
        shutil.copy(ROOT / "scripts/ops/lib/public_log.py", self.path / "scripts/ops/lib")
        self.script(self.bin / "kubectl", "#!/usr/bin/env bash\nexit 1\n")
        self.script(self.path / "scripts/ops/lib/tracking-issue.sh",
                    '#!/usr/bin/env bash\nprintf "%s\\n" "$@" >issue-args\ncp issue-body.md issue\n')

    @staticmethod
    def script(path, text):
        path.write_text(text)
        path.chmod(0o755)

    def run(self, step, outputs=None, **env):
        """The step's exit code and log. Its own outputs are read back with outputs()."""
        self.output.write_text("")
        environ = {
            "PATH": f"{self.bin}:{os.environ['PATH']}", "RUNNER_TEMP": str(self.temp),
            "GITHUB_OUTPUT": str(self.output), "PUBLIC_LOG_KEY": "k",
            **{k: expand(v, outputs or {}) for k, v in step.get("env", {}).items()}, **env,
        }
        script = self.path.parent / "step.sh"
        script.write_text(expand(step["run"], outputs or {}))
        done = subprocess.run(["bash", "-e", str(script)], cwd=self.path, env=environ, text=True,
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=60)
        return done.returncode, done.stdout

    def outputs(self):
        return dict(line.split("=", 1) for line in self.output.read_text().splitlines())


class ProbeSteps(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.work = Workspace(directory.name)

    def assert_public(self, text, where):
        self.assertNotIn(ADDRESS, text, where)
        self.assertNotIn(WORKSPACE, text, where)
        self.assertRegex(text, r"FAIL: ws#\w{6}: dial tcp ip#\w{6}:443: connect: connection refused", where)

    def test_a_probe_error_reaches_the_log_and_the_issue_redacted_with_its_exit_code(self):
        for workflow, job, step_id, probe in PROBES:
            self.work.script(self.work.path / "scripts/ops" / probe, PYTHON_PROBE if probe.endswith(".py") else PROBE)
            every = steps(workflow, job)
            step = next(s for s in every if s.get("id") == step_id)
            for code in (0, 1, 2):
                with self.subTest(workflow=workflow, step=step_id, code=code):
                    returned, log = self.work.run(step, STUB_CODE=str(code))
                    outputs = self.work.outputs()
                    self.assert_public(log, "the log")
                    if step_id == "check":
                        # The heartbeat's own contract: 2 is an unusable runner, which fails the step.
                        self.assertEqual(returned, 2 if code == 2 else 0)
                        self.assertEqual(outputs.get("down"), {0: "false", 1: "true", 2: None}[code])
                    else:
                        self.assertEqual(returned, 0, log)
                        self.assertEqual(outputs.get("code", outputs.get("rc")), str(code))
                    if step_id == "probe":
                        self.assertEqual(outputs["request"], "dark")
            opened = [s for s in every if f"steps.{step_id}.outputs" in str(s.get("if"))
                      and "tracking-issue.sh open" in s.get("run", "")]
            self.assertTrue(opened, f"{workflow}/{step_id} opens no issue")
            for issue_step in opened:
                with self.subTest(workflow=workflow, issue=issue_step["name"]):
                    returned, log = self.work.run(issue_step, {"code": "1", "down": "true"})
                    self.assertEqual(returned, 0, log)
                    self.assert_public((self.work.path / "issue").read_text(), "the issue")

    def test_only_a_probe_that_found_the_fault_opens_its_issue_and_only_a_healthy_one_closes_it(self):
        for job, step_id, script, stub, fault, label in (
                ("public-edge-liveness", "domains", "domain-registration-liveness.sh", PROBE, "broken",
                 "domain-registration-expiring"),
                ("request-logs-liveness", "wildcard", "wildcard-delegation-liveness.sh", PROBE, "broken",
                 "wildcard-certificates-down"),
                ("request-logs-liveness", "volumes", "hcloud_volumes.py", PYTHON_PROBE, "missing", "volume-missing")):
            with self.subTest(step=step_id):
                every = steps("ssh-edge-liveness", job)
                probe = next(s for s in every if s.get("id") == step_id)
                self.work.script(self.work.path / "scripts/ops" / script, stub)
                for code, status in (("0", "ok"), ("1", fault), ("2", "unknown"), ("127", "unknown")):
                    self.work.run(probe, STUB_CODE=code)
                    self.assertEqual(self.work.outputs()["status"], status, code)
                for action, status in (("open", fault), ("close", "ok")):
                    step, = (s for s in every if f"tracking-issue.sh {action} --label {label}" in s.get("run", ""))
                    self.assertEqual(step["if"], f"always() && steps.{step_id}.outputs.status == '{status}'")
                    _, log = self.work.run(step)
                    self.assertIn(label, (self.work.path / "issue-args").read_text(), log)
                fails, = (s for s in every if s.get("if") == f"always() && steps.{step_id}.outputs.status != 'ok'")
                self.assertEqual(self.work.run(fails)[0], 1)

    def test_only_a_matrix_leg_that_ran_opens_or_closes_its_issue(self):
        for workflow, job, step_id, probe in PROBES:
            if workflow != "isolation-matrix":
                continue
            self.work.script(self.work.path / "scripts/ops" / probe, PROBE)
            every = steps(workflow, job)
            step = next(s for s in every if s.get("id") == step_id)
            for code, want in ((0, ["close"]), (1, ["open"]), (2, [])):
                with self.subTest(step=step_id, code=code):
                    _, log = self.work.run(step, STUB_CODE=str(code))
                    down = self.work.outputs()["down"]
                    ran = [action for s in every for action in ("open", "close")
                           if f"tracking-issue.sh {action}" in s.get("run", "")
                           and s["if"] == f"always() && steps.{step_id}.outputs.down == '{down}'"]
                    self.assertEqual(ran, want)
                    self.assertEqual("::notice::" in log, code == 2, log)

    def test_the_disk_inventorys_own_error_is_redacted_and_fails_the_step(self):
        self.work.script(self.work.path / "scripts/ops/service-disk-inventory.sh", PROBE)
        step = next(s for s in steps("hcloud-csi-rollout", "cluster") if "service-disk-inventory.sh" in s.get("run", ""))
        returned, log = self.work.run(step, STUB_CODE="1")
        self.assertEqual(returned, 1, log)
        self.assert_public(log, "the log")

    def test_the_fixture_audit_lists_a_workspace_by_the_sweeps_own_predicate(self):
        sweep = (ROOT / "scripts/ops/verify-sandbox-isolation-live.sh").read_text()
        where, = re.findall(r"^SELECT t\.id.*?\nWHERE (.*?)\nORDER BY", sweep, re.M | re.S)
        # The audit follows a run, so it takes the sweep's predicate without its age limit.
        aged = "  AND t.created_at < now() - make_interval(secs => :stale)\n"
        audit = next(s for s in steps("isolation-matrix", "isolation-matrix")
                     if s.get("name") == "Audit for leftover fixtures")["run"]
        arms = [" ".join(arm.split()) for arm in re.findall(r"FROM tenants\b(.*?)UNION ALL", audit, re.S)]
        self.assertEqual(arms, ["t WHERE " + " ".join(where.replace(aged, "").split())])

    def test_the_canarys_outputs_reach_later_steps_as_text(self):
        every = steps("ssh-edge-liveness", "tenant-view-liveness")
        later = [s for s in every if s.get("if") == "steps.probe.outputs.down == 'true'"]
        self.assertEqual(len(later), 2)
        planted = 'stage $(touch ran) "; touch ran; "'
        (self.work.path / "tenant-view.txt").write_text("HELD(4/4 events)\n")
        logs = [self.work.run(s, {"title": planted, "stage": planted, "code": "7"})[1] for s in later]
        self.assertFalse((self.work.path / "ran").exists(), logs)
        self.assertIn(planted, (self.work.path / "issue").read_text())
        self.assertIn(planted, (self.work.path / "issue-args").read_text())
        self.assertIn(planted, logs[1])


if __name__ == "__main__":
    unittest.main()
