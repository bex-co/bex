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
"""Tests for scripts/ci-runner-load.py on a fixture Actions API (w37/m1143)."""

import contextlib
import importlib.util
import io
import pathlib
import re
import sys
import tempfile
import unittest

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("ci_runner_load", HERE / "ci-runner-load.py")
load = importlib.util.module_from_spec(spec)
spec.loader.exec_module(load)


def run(run_id, name, at, event="push", branch="main", path=None, ended=None, conclusion="success"):
    return {"id": run_id, "name": name, "path": path or f".github/workflows/{name}.yml", "event": event,
            "head_branch": branch, "head_sha": f"{run_id:040x}", "status": "completed", "conclusion": conclusion,
            "created_at": at, "run_started_at": at, "updated_at": ended or at, "run_attempt": 1}


def job(name, created, started, completed, conclusion="success"):
    return {"name": name, "created_at": created, "started_at": started, "completed_at": completed,
            "conclusion": conclusion}


T = "2026-12-22T{}Z".format
RUNS = [
    # Two pushes to main at 10:00: the backend job waits 40 minutes, scripts 2.
    run(100, "backend", T("10:00:00")),
    run(102, "scripts", T("10:01:00")),
    # A pull request's job waits long too, but only pushes to main count for waits.
    run(104, "backend", T("10:02:00"), event="pull_request", branch="agent/x"),
    # deploy.yml: one run deployed and took 70 minutes, one skipped its deploy job.
    run(106, "deploy (bex via Argo)", T("11:00:00"), path=load.DEPLOY, ended=T("12:10:00")),
    run(107, "deploy (bex via Argo)", T("11:05:00"), path=load.DEPLOY, ended=T("11:08:00")),
    # Code Quality names a run after its pull request: one line for them all.
    run(108, "Code Quality: PR #559", T("11:10:00"), event="dynamic", branch="agent/y", path="dynamic/codeql"),
    run(110, "Code Quality: PR #560", T("11:20:00"), event="dynamic", branch="agent/z", path="dynamic/codeql"),
]
JOBS = {
    100: [job("unit", T("10:00:00"), T("10:40:00"), T("11:00:00")),
          job("gate", T("10:00:00"), T("10:00:00"), T("10:00:00"), conclusion="skipped")],
    102: [job("test", T("10:01:00"), T("10:03:00"), T("10:13:00")),
          # Its re-run's copy of the passed job: created after it ran, so it held no runner a second time.
          job("test", T("10:30:00"), T("10:03:00"), T("10:13:00")),
          # Queued in the hour after the window: load, but no wait of the window's hours.
          job("late", T("13:10:00"), T("13:40:00"), T("13:45:00"))],
    104: [job("unit", T("10:02:00"), T("10:52:00"), T("11:02:00"))],
    106: [job("deploy", T("11:00:00"), T("11:01:00"), T("12:10:00"))],
    107: [job("changes", T("11:05:00"), T("11:05:30"), T("11:06:30")),
          job("deploy", T("11:06:30"), T("11:06:30"), T("11:06:30"), conclusion="skipped")],
    108: [job("Analyze (go)", T("11:10:00"), T("11:11:00"), T("11:21:00"))],
    110: [job("Analyze (go)", T("11:20:00"), T("11:20:00"), T("11:30:00"))],
}


class FakeAPI:
    def __init__(self, runs=RUNS, jobs=JOBS, remaining=5000):
        self.runs, self.jobs, self.remaining, self.calls = runs, jobs, remaining, []

    def __call__(self, path):
        self.calls.append(path)
        if path == "rate_limit":
            return {"resources": {"core": {"remaining": self.remaining}}}
        if "/jobs?" in path:
            jobs = self.jobs[int(re.search(r"/runs/(\d+)/jobs", path)[1])]
            return {"total_count": len(jobs), "jobs": jobs}
        start, end = re.search(r"created=(\S+)\.\.(\S+)", path).groups()
        page = int(re.search(r"&page=(\d+)", path)[1])
        hit = [r for r in self.runs if start <= r["created_at"] <= end]
        return {"workflow_runs": hit[(page - 1) * 100:page * 100]}


class Summarize(unittest.TestCase):
    def test_minutes_waits_and_deploys(self):
        figures = load.summarize(RUNS, JOBS)
        self.assertEqual(figures["load"]["backend"], [30.0, 2])  # 20 on main + 10 on the PR; the skip holds nothing
        self.assertEqual(figures["load"]["scripts"], [15.0, 2])
        self.assertEqual(figures["load"]["Code Quality: PR #N"], [20.0, 2])
        # Waits of pushes to main only: the PR's 50-minute wait is load, not a main push's wait.
        self.assertEqual(figures["hours"]["2026-12-22T10"], (2.0, 40.0, 40.0, 2))
        self.assertEqual(figures["deploys"], [(70.0, 106, "success")])  # 107 never deployed
        self.assertEqual(figures["pushes"], 4)
        self.assertEqual(figures["hours"]["2026-12-22T13"], (30.0, 30.0, 30.0, 1))
        self.assertNotIn("2026-12-22T13", load.summarize(RUNS, JOBS, hours=("2026-12-22T10", "2026-12-22T13"))["hours"])

    def test_a_sample_scales_minutes_but_not_deploy_runs(self):
        figures = load.summarize(RUNS, {k: v for k, v in JOBS.items() if k in (100, 106)}, scale=2)
        self.assertEqual(figures["load"]["backend"], [40.0, 2])  # run 100 alone, twice
        self.assertEqual(figures["load"]["deploy (bex via Argo)"], [69.0, 1])

    def test_quantile_is_nearest_rank(self):
        self.assertEqual(load.quantile(list(range(1, 101)), .95), 95)
        self.assertEqual(load.quantile([3, 1, 2], .5), 2)
        self.assertEqual(load.quantile([7], .95), 7)


class Main(unittest.TestCase):
    def setUp(self):
        self.cache = tempfile.TemporaryDirectory()
        self.addCleanup(self.cache.cleanup)

    def main(self, api, *extra):
        out, err = io.StringIO(), io.StringIO()
        with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
            code = load.main(["--since", "2026-12-22T10:00", "--until", "2026-12-22T13:00",
                              "--cache", self.cache.name, *extra], api=api)
        return code, out.getvalue(), err.getvalue()

    def test_report(self):
        code, out, _ = self.main(FakeAPI())
        self.assertEqual(code, 0)
        self.assertIn("7 runs, jobs read for 7; 4 pushes to main", out)
        self.assertRegex(out, r"\n\s+30\s+.*\s2\s+backend\n")
        self.assertRegex(out, r"\n\s+15\s+.*\s2\s+scripts\n")
        self.assertNotIn("2026-12-22T13 ", out)
        self.assertIn("2026-12-22T10    2.0   40.0   40.0      2  > 15", out)
        self.assertIn("1 of 2 hours over 15 min at p95; worst 2026-12-22T10:00 p95 40, max 40", out)
        self.assertIn("2026-12-22T11    0.5    1.0    1.0      2\n", out)
        self.assertIn("took p50 70, p95 70, max 70 min; 1 over 60", out)

    def test_a_second_read_takes_completed_runs_from_the_cache(self):
        self.main(FakeAPI())
        again = FakeAPI()
        code, out, _ = self.main(again)
        self.assertEqual(code, 0)
        self.assertFalse([c for c in again.calls if "/jobs?" in c])
        self.assertIn("2026-12-22T10    2.0   40.0", out)

    def test_a_run_that_held_no_runner_costs_no_call_and_a_torn_cache_file_is_read_again(self):
        skipped = run(112, "go lint", T("12:00:00"), conclusion="skipped")
        api = FakeAPI(runs=[*RUNS, skipped], jobs={**JOBS, 112: []})
        pathlib.Path(self.cache.name, "100-1.json").write_text('[{"name": "unit", "crea')
        code, out, _ = self.main(api)
        self.assertEqual(code, 0)
        read = [int(re.search(r"/runs/(\d+)/", c)[1]) for c in api.calls if "/jobs?" in c]
        self.assertNotIn(112, read)
        self.assertIn(100, read)
        self.assertIn("8 runs, jobs read for 7", out)
        self.assertRegex(out, r"\n\s+30\s+.*\s2\s+backend\n")
        cached = load.json.loads(pathlib.Path(self.cache.name, "100-1.json").read_text())
        self.assertEqual(set(cached[0]), set(load.JOB_FIELDS))

    def test_a_read_that_would_spend_the_reserve_stops_first(self):
        api = FakeAPI(remaining=1504)
        code, out, err = self.main(api)
        self.assertEqual(code, 2)
        self.assertIn("7 runs' jobs to read, 1504 calls left and 1500 kept for others", err)
        self.assertFalse([c for c in api.calls if "/jobs?" in c])
        self.assertEqual(out, "")

    def test_sample_reads_one_run_in_n_and_every_deploy_run(self):
        api = FakeAPI()
        code, out, _ = self.main(api, "--sample", "2")
        self.assertEqual(code, 0)
        read = sorted(int(re.search(r"/runs/(\d+)/", c)[1]) for c in api.calls if "/jobs?" in c)
        self.assertEqual(read, [100, 102, 104, 106, 107, 108, 110])  # even ids, and both deploy runs
        api = FakeAPI(runs=[*RUNS, run(103, "scripts", T("10:30:00"))], jobs={**JOBS, 103: []})
        self.cache = tempfile.TemporaryDirectory()
        self.addCleanup(self.cache.cleanup)
        self.main(api, "--sample", "2")
        self.assertNotIn(103, [int(re.search(r"/runs/(\d+)/", c)[1]) for c in api.calls if "/jobs?" in c])

    def test_the_first_failed_read_stops_the_rest(self):
        class Limited(FakeAPI):
            def __call__(self, path):
                if "/jobs?" in path:
                    self.calls.append(path)
                    raise RuntimeError("gh api: API rate limit exceeded (HTTP 403)")
                return super().__call__(path)
        many = [run(200 + 2 * i, "scripts", T("10:%02d:00" % i)) for i in range(40)]
        api = Limited(runs=many, jobs={})
        code, _, err = self.main(api)
        self.assertEqual(code, 2)
        self.assertIn("rate limit exceeded", err)
        self.assertLessEqual(len([c for c in api.calls if "/jobs?" in c]), 4, "only the reads already in flight")

    def test_an_unreadable_api_is_an_error_not_a_report(self):
        def broken(path):
            raise RuntimeError("gh api rate_limit: HTTP 502")
        code, out, err = self.main(broken)
        self.assertEqual(code, 2)
        self.assertIn("cannot read the Actions API", err)
        self.assertEqual(out, "")


if __name__ == "__main__":
    unittest.main()
