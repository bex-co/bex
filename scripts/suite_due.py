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
"""Decide whether a push to main runs a whole test suite now, or batches it.

    python3 -B scripts/suite_due.py backend-test.yml [--minutes 30]

The `gate` job of the backend, operator and dashboard suites asks this on a
main push; pull requests and deploy.yml's call always run. Prints `run=true`
or `run=false` and `base=<the last commit the suite passed on main>`, the start
of the range a run answers for, for $GITHUB_OUTPUT, and why on stderr.

A push is batched (run=false) only while the suite's last verdict on main is a
pass that ended less than MINUTES ago: after a failure in the suite's own
workflow every push runs. The next push past the interval tests everything
before it, and deploy.yml runs every suite on the exact commit it ships.
Anything this cannot read runs the suite.

A batched run still concludes success, and that says nothing about its push. The
push may have broken the suite, which stays green until the next run in full;
and when deploy.yml's own call finds the failure, the suite's workflow does not
see it and goes on batching (deploy run 51329189798 failed on the backend, run
51331500571 of the backend suite is a batched success after it). So a reader of
these runs asks `tested` before it takes a success for a pass, as
loopx-guard.py and ci-red-streak.sh do.
"""

import argparse
import datetime as dt
import json
import subprocess
import sys

# The job that decides whether a run does anything: `changes` is deploy.yml's.
GATES = ("gate", "changes")
NO_VERDICT = {"cancelled", "skipped", "neutral", None}


def api(path):
    return json.loads(subprocess.run(["gh", "api", f"repos/{{owner}}/{{repo}}/actions/{path}"],
                                     check=True, capture_output=True, text=True, timeout=60).stdout)


def tested(jobs):
    """Whether a run got past its gate: a batched one skips every other job."""
    return any(job["name"] not in GATES and job["conclusion"] not in NO_VERDICT for job in jobs)


def due(runs, jobs_of, now, minutes):
    """(run the suite now, why, the last commit it passed on main or None)."""
    # Never the API's branch filter: it searches, and its search lags (ci-red-streak.sh).
    verdicts = sorted((r for r in runs if r["head_branch"] == "main" and r["event"] == "push"
                       and r["status"] == "completed" and r["conclusion"] not in NO_VERDICT),
                      key=lambda r: r["created_at"], reverse=True)
    passed = next((r for r in verdicts if r["conclusion"] == "success" and tested(jobs_of(r["id"]))), None)
    base = passed and passed["head_sha"]
    if verdicts and verdicts[0]["conclusion"] != "success":
        return True, f"the last verdict on main, {verdicts[0]['head_sha'][:10]}, is {verdicts[0]['conclusion']}", base
    if not passed:
        return True, "no pass on main in reach", None
    ended = dt.datetime.fromisoformat(passed["updated_at"].replace("Z", "+00:00"))
    age = (now - ended).total_seconds() / 60
    if age < minutes:
        return False, f"{base[:10]} passed {age:.0f} min ago, under {minutes}; a later push or the deploy tests this", base
    return True, f"the last pass on main, {base[:10]}, is {age:.0f} min old", base


def main(argv):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("workflow", help="the suite's file under .github/workflows/")
    parser.add_argument("--minutes", type=int, default=30)
    args = parser.parse_args(argv)
    try:
        runs = api(f"workflows/{args.workflow}/runs?per_page=100")["workflow_runs"]
        run, why, base = due(runs, lambda run_id: api(f"runs/{run_id}/jobs?per_page=100")["jobs"],
                             dt.datetime.now(dt.timezone.utc), args.minutes)
    except (OSError, ValueError, KeyError, subprocess.SubprocessError) as exc:
        run, why, base = True, f"cannot read the suite's runs ({exc})", None
    print(f"suite-due: {'running' if run else 'batched'}: {why}", file=sys.stderr)
    print(f"run={'true' if run else 'false'}\nbase={base or ''}")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
