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
        shutil.copy(ROOT / "scripts/ops/isolation-issue.sh", self.path / "scripts/ops")
        self.script(self.bin / "kubectl", "#!/usr/bin/env bash\nexit 1\n")
        self.script(self.path / "scripts/ops/lib/tracking-issue.sh",
                    '#!/usr/bin/env bash\nprintf "%s\\n" "$@" >issue-args\necho "$1 $3" >>issue-calls\n'
                    'while [ $# -gt 0 ]; do [ "$1" != --body-file ] || cp "$2" issue; shift; done\n')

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
                      and re.search(r"tracking-issue\.sh open|isolation-issue\.sh", s.get("run", ""))]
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

    def matrix_leg(self, step_id, probe, code, output=None):
        """The leg's issue calls, issue, title and log when its verifier ends with code, through the workflow's own steps."""
        every = steps("isolation-matrix", "isolation-matrix")
        self.work.script(self.work.path / "scripts/ops" / probe,
                         PROBE if output is None else f"#!/usr/bin/env bash\ncat <<'OUT'\n{output}\nOUT\nexit {code}\n")
        for name in ("issue", "issue-args", "issue-calls"):
            (self.work.path / name).unlink(missing_ok=True)
        _, log = self.work.run(next(s for s in every if s.get("id") == step_id), STUB_CODE=str(code))
        outputs = self.work.outputs()
        issue_step, = (s for s in every if f"isolation-issue.sh {step_id} " in s.get("run", ""))
        self.assertEqual(issue_step["if"], f"always() && steps.{step_id}.outputs.code != ''")
        returned, issue_log = self.work.run(issue_step, outputs)
        self.assertEqual(returned, 0, issue_log)
        last, = (s for s in every if s.get("name") == "Fail the run when a leg did not pass")
        self.assertEqual(last["if"], "always()")
        self.assertEqual(self.work.run(last, outputs)[0], 0 if code == 0 else 1)
        args = (self.work.path / "issue-args").read_text().splitlines()
        if "--description" in args:
            # GitHub refuses a longer one, and the issue with it.
            self.assertLessEqual(len(args[args.index("--description") + 1]), 100)
        issue = self.work.path / "issue"
        return ((self.work.path / "issue-calls").read_text().splitlines(), issue.read_text() if issue.exists() else "",
                args[args.index("--title") + 1] if "--title" in args else "", log + issue_log)

    LEGS = (("tenant", "verify-tenant-isolation.sh", "tenant-isolation"),
            ("sandbox", "verify-sandbox-isolation-live.sh", "sandbox-isolation"),
            ("broker", "verify-sandbox-isolation-live.sh", "sandbox-broker-isolation"))

    def test_a_matrix_leg_calls_a_breach_only_what_its_verifier_did_not_call_something_else(self):
        titles = {
            "tenant": "Tenant isolation matrix is red on production",
            "sandbox": "Sandbox isolation matrix is red on production",
            "broker": "Sandbox credential-brokering isolation leg is red on production",
        }
        for step_id, probe, label in self.LEGS:
            # A code nobody declared, 0 excepted, is a breach: a crash, a signal, a new verdict.
            for code in (1, 4, 5, 22, 126, 127, 137, 143, 255):
                with self.subTest(step=step_id, code=code):
                    calls, issue, title, _ = self.matrix_leg(step_id, probe, code)
                    self.assertEqual((calls, title), ([f"open {label}-down"], titles[step_id]))
                    self.assertRegex(issue, "live isolation breach|outside its authorization|Treat a breach as P0")
                    self.assertNotIn("No boundary failed", issue)
            for code, suffix, said in ((2, "broken", "BROKEN: Argo application x is not Synced and Healthy"),
                                       (3, "untested", "  [verify] NOT TESTED  tenant-to-zot (no ready endpoint)")):
                with self.subTest(step=step_id, code=code):
                    calls, issue, title, _ = self.matrix_leg(
                        step_id, probe, code, f"PASS: one\n{said}\nBROKEN probes:\nNOT TESTED probes:")
                    self.assertEqual(calls, [f"open {label}-{suffix}"])
                    self.assertNotIn("is red on production", title)
                    self.assertIn("No boundary failed in this run", issue)
                    self.assertNotRegex(issue, "live isolation breach|outside its authorization|Treat a breach")
                    self.assertIn(f"```\n{said}\n```", issue)
            with self.subTest(step=step_id, code=0):
                calls, _, _, _ = self.matrix_leg(step_id, probe, 0)
                self.assertEqual(calls, [f"close {label}-{suffix}" for suffix in ("down", "broken", "untested")])

    def test_a_breach_opens_its_issue_though_its_output_is_huge_or_cannot_be_redacted(self):
        for step_id, probe, label in self.LEGS:
            with self.subTest(step=step_id):
                calls, issue, _, _ = self.matrix_leg(step_id, probe, 1, "PASS: a line of it\n" * 9000 + "FAIL: the last line")
                self.assertEqual(calls, [f"open {label}-down"])
                self.assertLess(len(issue), 65536)
                self.assertIn("FAIL: the last line", issue)
        (self.work.path / "scripts/ops/lib/public_log.py").write_text("raise SystemExit(1)\n")
        for step_id, probe, label in self.LEGS:
            with self.subTest(step=step_id, redacted=False):
                calls, issue, _, log = self.matrix_leg(step_id, probe, 1)
                self.assertEqual(calls, [f"open {label}-down"])
                self.assertNotIn(ADDRESS, issue + log)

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
