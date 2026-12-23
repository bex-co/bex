#!/usr/bin/env python3
"""Tests for scripts/suite_due.py: after a failure every push runs, and a batched run is no pass."""

import contextlib
import datetime as dt
import io
from pathlib import Path
import subprocess
import sys
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import suite_due

NOW = dt.datetime(2026, 12, 23, 12, 0, tzinfo=dt.timezone.utc)
RAN = [{"name": "gate", "conclusion": "success"}, {"name": "unit", "conclusion": "success"}]
BATCHED = [{"name": "gate", "conclusion": "success"}, {"name": "unit", "conclusion": "skipped"}]


def run(run_id, minutes_ago, conclusion="success", **over):
    at = (NOW - dt.timedelta(minutes=minutes_ago)).strftime("%Y-%m-%dT%H:%M:%SZ")
    return {"id": run_id, "head_branch": "main", "event": "push", "status": "completed",
            "conclusion": conclusion, "head_sha": f"{run_id:040x}", "created_at": at, "updated_at": at, **over}


class Due(unittest.TestCase):
    def due(self, *runs, batched=()):
        return suite_due.due(list(runs), lambda i: BATCHED if i in batched else RAN, NOW, 30)[0]

    def test_a_recent_pass_batches_and_an_old_one_runs(self):
        self.assertFalse(self.due(run(1, 29)))
        self.assertTrue(self.due(run(1, 31)))
        self.assertTrue(self.due())

    def test_after_a_failure_every_push_runs(self):
        for red in ("failure", "timed_out", "startup_failure"):
            self.assertTrue(self.due(run(2, 1, red), run(1, 5)))
        self.assertFalse(self.due(run(1, 5, "failure"), run(2, 1)), "the fix passed since")

    def test_a_batched_run_is_no_pass(self):
        self.assertTrue(self.due(run(3, 1), run(2, 10), run(1, 40), batched=(2, 3)), "batches must not chain")
        self.assertFalse(self.due(run(3, 1), run(1, 20), batched=(3,)))

    def test_a_deploy_that_deployed_nothing_tested_nothing(self):
        batched = [{"name": "changes", "conclusion": "success"}, {"name": "test-backend", "conclusion": "skipped"}]
        self.assertFalse(suite_due.tested(batched))
        self.assertTrue(suite_due.tested([*batched, {"name": "test-backend / unit", "conclusion": "failure"}]))

    def test_the_base_is_the_last_real_pass(self):
        runs = [run(4, 1, "failure"), run(3, 5), run(2, 10)]
        self.assertEqual(suite_due.due(runs, lambda i: BATCHED if i == 3 else RAN, NOW, 30)[2], f"{2:040x}")
        self.assertIsNone(suite_due.due([run(4, 1, "failure")], lambda i: RAN, NOW, 30)[2])

    def test_only_mains_settled_pushes_count(self):
        others = [run(5, 1, head_branch="fix"), run(6, 1, event="pull_request"),
                  run(7, 1, None, status="in_progress"), run(8, 1, "cancelled")]
        self.assertTrue(self.due(*others, run(1, 40)))
        self.assertTrue(self.due(*others, run(1, 2, "failure")))


class Main(unittest.TestCase):
    def test_an_unreadable_history_runs_the_suite(self):
        for broken in (subprocess.CalledProcessError(1, "gh"), OSError("no gh"), KeyError("workflow_runs")):
            out = io.StringIO()
            with mock.patch.object(suite_due, "api", side_effect=broken), contextlib.redirect_stdout(out), \
                    contextlib.redirect_stderr(io.StringIO()):
                self.assertEqual(suite_due.main(["backend-test.yml"]), 0)
            self.assertEqual(out.getvalue(), "run=true\nbase=\n")


if __name__ == "__main__":
    unittest.main()
