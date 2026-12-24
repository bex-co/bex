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
"""What CI's runners spent and how long jobs waited for one, from the Actions API (w37/m1143).

    python3 -B scripts/ci-runner-load.py --since 2026-12-21 [--until 2026-12-24] [--sample 4]

For every workflow run created in the window (UTC) it reads the run's jobs and
prints the job-minutes each workflow used (completed_at - started_at) and,
for the jobs of pushes to main, the wait for a runner (started_at -
created_at) by hour: p50, p95 and max. A job that never got a runner (a
skipped one) counts in neither. Then deploy.yml's runs on main that deployed
(their `deploy` job ran), with how long each took, and the window's pushes
to main.

A run's jobs are one API call, and three busy weekdays held about 10,000
runs: the token's 5,000 calls an hour are shared with every loop on it.
`--sample N` reads the jobs of one run in N (by run id; deploy.yml's always)
and scales the job-minutes by N. A completed run's jobs are kept in --cache,
so a second read of the same window costs only the run listing. The read
stops before it starts when it would leave fewer than --reserve calls, and at
the first rate-limit answer: the limit is the user's, and the rate_limit
endpoint showed 4,994 calls left when a read on 2026-12-23 hit it.
"""

import argparse
import collections
import concurrent.futures
import datetime as dt
import json
import math
import os
import pathlib
import re
import subprocess
import sys
import threading
import time

DEPLOY = ".github/workflows/deploy.yml"
LONG_WAIT = 15  # minutes: the p95 wait w37/m1143 holds every hour to
LONG_DEPLOY = 60  # minutes: what every deploy run that deploys finishes within
# What the report reads of a run and of a job; the API's objects are kilobytes each, and 10,000 a read.
RUN_FIELDS = ("id", "name", "path", "event", "head_branch", "head_sha", "status", "conclusion", "created_at",
              "run_started_at", "updated_at", "run_attempt")
JOB_FIELDS = ("name", "created_at", "started_at", "completed_at", "conclusion")
NO_RUNNER = {"skipped", "startup_failure"}  # a run that ended so held no runner: no call for its jobs


def stamp(value):
    return dt.datetime.fromisoformat(value.replace("Z", "+00:00"))


def minutes(start, end):
    return (stamp(end) - stamp(start)).total_seconds() / 60


def quantile(values, q):
    """The nearest-rank quantile of a non-empty list."""
    ordered = sorted(values)
    return ordered[max(0, math.ceil(len(ordered) * q) - 1)]


def ran(job):
    """Whether a job held a runner: it started, finished, and was not skipped. A re-run of failed jobs copies
    the passed ones into the new attempt with their old times, starting before they were created: no runner."""
    return (job.get("conclusion") != "skipped" and bool(job.get("started_at")) and bool(job.get("completed_at"))
            and job["started_at"] >= job["created_at"])


def main_push(run):
    return run["event"] == "push" and run["head_branch"] == "main"


def summarize(runs, jobs_of, scale=1, hours=None):
    """The report's figures. jobs_of maps a run id to its jobs, for the runs that were read; a wait counts in
    the hour its job was queued ("YYYY-MM-DDTHH"), when hours is None or that hour is in [hours[0], hours[1])."""
    load = collections.defaultdict(lambda: [0.0, 0])  # workflow -> [job-minutes, jobs]
    waits = collections.defaultdict(list)  # "YYYY-MM-DDTHH" -> minutes, jobs of pushes to main
    deploys = []
    for run in runs:
        jobs = jobs_of.get(run["id"])
        if jobs is None:
            continue
        weight = 1 if run["path"] == DEPLOY else scale
        name = re.sub(r"#\d+$", "#N", run["name"])  # one line for Code Quality's runs of every pull request
        for job in filter(ran, jobs):
            load[name][0] += minutes(job["started_at"], job["completed_at"]) * weight
            load[name][1] += weight
            if main_push(run) and (hours is None or hours[0] <= job["created_at"][:13] < hours[1]):
                waits[job["created_at"][:13]].append(minutes(job["created_at"], job["started_at"]))
        if run["path"] == DEPLOY and run["head_branch"] == "main" and run["status"] == "completed" \
                and any(j["name"] == "deploy" and ran(j) for j in jobs):
            deploys.append((minutes(run["run_started_at"], run["updated_at"]), run["id"], run["conclusion"]))
    by_hour = {h: (quantile(w, .5), quantile(w, .95), max(w), len(w)) for h, w in sorted(waits.items())}
    return {"load": dict(load), "hours": by_hour, "deploys": sorted(deploys, reverse=True),
            "pushes": len({r["head_sha"] for r in runs if main_push(r)}), "runs": len(runs),
            "read": len(jobs_of), "scale": scale}


def report(figures):
    total, scale = sum(m for m, _ in figures["load"].values()), figures["scale"]
    print(f"{figures['runs']} runs, jobs read for {figures['read']}"
          + (f" (1 in {scale}, deploy.yml's all; job-minutes scaled by {scale})" if scale > 1 else "")
          + f"; {figures['pushes']} pushes to main")
    print("\njob-minutes  share   jobs  workflow")
    for name, (spent, jobs) in sorted(figures["load"].items(), key=lambda kv: -kv[1][0]):
        print(f"{spent:11.0f} {spent / total:6.1%} {jobs:6d}  {name}")
    print(f"{total:11.0f}         total, {total / 60:.0f} runner-hours")
    print("\nwait for a runner, jobs of pushes to main (minutes, by hour UTC)")
    print("hour            p50    p95    max   jobs")
    for hour, (p50, p95, top, count) in figures["hours"].items():
        flag = f"  > {LONG_WAIT}" if p95 > LONG_WAIT else ""
        print(f"{hour}  {p50:5.1f}  {p95:5.1f}  {top:5.1f}  {count:5d}{flag}")
    over = [h for h, f in figures["hours"].items() if f[1] > LONG_WAIT]
    worst = max(figures["hours"].items(), key=lambda kv: kv[1][1], default=None)
    if worst:
        print(f"{len(over)} of {len(figures['hours'])} hours over {LONG_WAIT} min at p95; "
              f"worst {worst[0]}:00 p95 {worst[1][1]:.0f}, max {worst[1][2]:.0f}")
    deploys = figures["deploys"]
    print(f"\n{len(deploys)} deploy runs on main that deployed")
    if deploys:
        took = [d[0] for d in deploys]
        print(f"took p50 {quantile(took, .5):.0f}, p95 {quantile(took, .95):.0f}, max {max(took):.0f} min; "
              f"{sum(t > LONG_DEPLOY for t in took)} over {LONG_DEPLOY}")
        for spent, run_id, conclusion in deploys[:5]:
            print(f"  {spent:4.0f} min  run {run_id} ({conclusion})")


def gh(path, tries=3):
    """One API answer. A failure is tried again twice (a TLS handshake timeout ended a 3,000-call read), but
    not a rate limit: the token's user shares it with every other loop, and another call only spends more."""
    for attempt in range(tries):
        done = subprocess.run(["gh", "api", path], capture_output=True, text=True, timeout=120)
        if not done.returncode:
            return json.loads(done.stdout)
        if "rate limit" in done.stderr or attempt + 1 == tries:
            break
        time.sleep(2 ** attempt)
    raise RuntimeError(f"gh api {path}: {done.stderr.strip()}")


def list_runs(api, repo, since, until):
    """Every run created in [since, until), an hour per query: a search returns at most 1,000."""
    runs, hour = {}, since
    while hour < until:
        end = min(hour + dt.timedelta(hours=1), until) - dt.timedelta(seconds=1)
        window = f"{hour:%Y-%m-%dT%H:%M:%SZ}..{end:%Y-%m-%dT%H:%M:%SZ}"
        for page in range(1, 11):
            got = api(f"repos/{repo}/actions/runs?per_page=100&page={page}&created={window}"
                      "&exclude_pull_requests=true")["workflow_runs"]
            runs.update((r["id"], {k: r.get(k) for k in RUN_FIELDS}) for r in got)
            if len(got) < 100:
                break
        else:
            print(f"ci-runner-load: {window} holds 1,000 runs or more, the most a search returns: some are left out",
                  file=sys.stderr)
        hour += dt.timedelta(hours=1)
    return sorted(runs.values(), key=lambda r: r["id"])


def cached(run, cache):
    return cache / f"{run['id']}-{run.get('run_attempt') or 1}.json"


def read_jobs(api, repo, run, cache):
    """A run's jobs, every attempt's, from the cache when it holds them; a file that does not parse is read
    again, and one is written whole or not at all."""
    path = cached(run, cache)
    try:
        return json.loads(path.read_text())
    except (FileNotFoundError, ValueError):
        pass
    jobs = []
    for page in range(1, 11):
        got = api(f"repos/{repo}/actions/runs/{run['id']}/jobs?filter=all&per_page=100&page={page}")
        jobs += [{k: job.get(k) for k in JOB_FIELDS} for job in got["jobs"]]
        if len(jobs) >= got["total_count"] or not got["jobs"]:
            break
    if run["status"] == "completed":
        part = path.with_suffix(f".{os.getpid()}.{threading.get_ident()}")
        part.write_text(json.dumps(jobs))
        os.replace(part, path)
    return jobs


def positive(value):
    if not value.isdigit() or int(value) < 1:
        raise argparse.ArgumentTypeError(f"want a whole number from 1, not {value}")
    return int(value)


def utc(value):
    return dt.datetime.fromisoformat(value).replace(tzinfo=dt.timezone.utc)


def main(argv, api=gh):
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--since", required=True, type=utc, help="UTC, e.g. 2026-12-21 or 2026-12-21T08:00")
    parser.add_argument("--until", type=utc, help="UTC; default now")
    parser.add_argument("--repo", default="{owner}/{repo}", help="default: the checkout's GitHub repository")
    parser.add_argument("--sample", type=positive, default=1, help="read the jobs of one run in N")
    parser.add_argument("--reserve", type=int, default=1500, help="API calls to leave the token's other users")
    parser.add_argument("--cache", type=pathlib.Path,
                        default=pathlib.Path(os.environ.get("XDG_CACHE_HOME", pathlib.Path.home() / ".cache"))
                        / "bex" / "ci-runner-load")
    args = parser.parse_args(argv)
    until = args.until or dt.datetime.now(dt.timezone.utc).replace(microsecond=0)
    args.cache.mkdir(parents=True, exist_ok=True)
    try:
        runs = list_runs(api, args.repo, args.since, until)
        chosen = [r for r in runs if r["conclusion"] not in NO_RUNNER
                  and (r["path"] == DEPLOY or r["id"] % args.sample == 0)]
        have = {p.name for p in args.cache.iterdir()}
        missing = sum(cached(r, args.cache).name not in have for r in chosen)
        left = api("rate_limit")["resources"]["core"]["remaining"]
        if missing > left - args.reserve:
            print(f"ci-runner-load: {missing} runs' jobs to read, {left} calls left and {args.reserve} kept for "
                  f"others: raise --sample, or run again after the hour's reset", file=sys.stderr)
            return 2
        # The first failure (a rate limit, say) leaves every read not yet sent unsent.
        failed = threading.Event()

        def read(run):
            if failed.is_set():
                raise RuntimeError("stopped after an earlier read failed")
            try:
                return read_jobs(api, args.repo, run, args.cache)
            except Exception:
                failed.set()
                raise

        with concurrent.futures.ThreadPoolExecutor(4) as pool:
            jobs = dict(zip((r["id"] for r in chosen), pool.map(read, chosen)))
    except (OSError, RuntimeError, KeyError, ValueError, subprocess.SubprocessError) as exc:
        print(f"ci-runner-load: cannot read the Actions API: {exc}", file=sys.stderr)
        return 2
    print(f"window {args.since:%Y-%m-%dT%H:%MZ} .. {until:%Y-%m-%dT%H:%MZ}")
    report(summarize(runs, jobs, args.sample, (f"{args.since:%Y-%m-%dT%H}", f"{until:%Y-%m-%dT%H}")))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
