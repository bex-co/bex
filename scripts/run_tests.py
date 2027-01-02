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
"""run_tests.py — run the tests under scripts/, so none is left out of CI.

A test is a tracked file under scripts/ named `*.test.sh` (run with bash),
`test_*.py` (python3 -B -m unittest) or `*.test.mjs` (node --test). This runs
each from the repository root, a few at once (each keeps to files of its own),
and fails when one fails.

Every test runs somewhere. One that another workflow or script runs, because
that job has what it needs or triggers on what it reads, is in ELSEWHERE with
the file that runs it; one no CI job runs is in MANUAL with why. Both lists are
checked on every run, and a problem fails it after the tests: an entry for a
file that is gone, whose runner no longer runs it (a command line naming it, as
scripts/ci_test_inputs.py reads one: a mention is no run) or whose runner CI
does not run, and a file named like a test that no pattern matches
(`-test.sh`, `_test.py`, `test-x.sh`), which this would otherwise skip.

scripts/ci_test_inputs.py follows `selected`, so scripts.yml's trigger paths
still cover every file the tests this runs read.

  python3 -B scripts/run_tests.py [--list] [--jobs N] [--shard K/N] [FILTER ...]   # FILTER: part of a test's path
  git diff --name-only origin/main... | python3 -B scripts/run_tests.py --changed [--list]

--changed runs only the tests the changed paths on stdin can break, as ship-gates.sh does (gate 32): a
changed test; a test whose same-named script beside it changed (x-y.sh or x_y.py for x-y.test.sh or
test_x_y.py); a test with no such script that runs a changed one (scripts/lib/x.sh, which x.test.sh
sources); on any change under scripts/ the tests in WHOLE_TREE; and a test in BY_READS when the push
changes a file it or its same-named script names. It leaves out the SLOWEST, and names each with the command
to run it by hand, but for one in BY_READS.

scripts.yml runs it as three jobs, --shard 1/3 to 3/3: four at a time on a
hosted runner's four cores, the tests took 5 to 8 minutes of CPU-bound wall time
in one job, and 6 to 7 in each of two once there were 176 (w37/094). The last
shard goes to the job with the checks, and holds CHECKS seconds less.
"""

from __future__ import annotations

import argparse
import concurrent.futures
import importlib
import os
import pathlib
import re
import subprocess
import sys
import time

ROOT = "scripts/"

# Tests another job runs: test -> the workflow or script that runs it.
ELSEWHERE = {
    # A Helm-rendered scrape check one of gitops-validate.sh's checks runs with arguments, not a unittest.
    "scripts/test_platform_metrics.py": "scripts/gitops-checks/rule-panel-matches-histogram-bucket-integer.sh",
    # gitops.yml's own steps: the pinned render tools (yq, kustomize, promtool), and
    # the analytics tests' pinned postgres:17.
    "scripts/kratos-submit-limits-validate.test.sh": ".github/workflows/gitops.yml",
    "scripts/metrics-retention-guard.test.sh": ".github/workflows/gitops.yml",
    "scripts/obs-scrape-keep-check.test.sh": ".github/workflows/gitops.yml",
    "scripts/ops/kratos-oidc-fragment.test.sh": ".github/workflows/gitops.yml",
    "scripts/private-ingress-deny-check.test.sh": ".github/workflows/gitops.yml",
    "scripts/test_alert_digest.py": ".github/workflows/gitops.yml",
    "scripts/test_prometheus_backup.py": ".github/workflows/gitops.yml",
    "scripts/test_loki_backup.py": ".github/workflows/gitops.yml",
    "scripts/test_cx_return.py": ".github/workflows/gitops.yml",
    "scripts/argocd-daemonset-health.test.sh": ".github/workflows/gitops.yml",
    "scripts/etcd-backup-cert-guard.test.sh": ".github/workflows/gitops.yml",
    "scripts/gitops-checks.test.sh": ".github/workflows/gitops.yml",
    "scripts/gitops-hardening-guard.test.sh": ".github/workflows/gitops.yml",
    "scripts/gitops-validate-locale.test.sh": ".github/workflows/gitops.yml",
    "scripts/test_cli_analytics.py": ".github/workflows/gitops.yml",
    "scripts/test_log_delivery.py": ".github/workflows/gitops.yml",
    "scripts/test_log_shipper.py": ".github/workflows/gitops.yml",
    "scripts/test_product_analytics.py": ".github/workflows/gitops.yml",
    "scripts/test_rule_test_inventory.py": ".github/workflows/gitops.yml",
    "scripts/traefik-plugin-configmap-guard.test.sh": ".github/workflows/gitops.yml",
    # The pinned Traefik image's tests, with the operator's (edge-test.yml, ship gate 35).
    "scripts/test_edge_drain.py": "scripts/edge-tests.sh",
    "scripts/test_edge_sign_in_submits.py": "scripts/edge-tests.sh",
    "scripts/test_edge_upload.py": "scripts/edge-tests.sh",
    "scripts/test_edge_web_service.py": "scripts/edge-tests.sh",
    "scripts/test_edge_websocket.py": "scripts/edge-tests.sh",
    # references.yml runs on every push, with the board checked out.
    "scripts/adr018-owners.test.sh": ".github/workflows/references.yml",
    "scripts/docs-links-validate.test.sh": ".github/workflows/references.yml",
    "scripts/render-ledger-owners.test.sh": ".github/workflows/references.yml",
    "scripts/stale-key-name-validate.test.sh": ".github/workflows/references.yml",
    "scripts/test_parity_ledger_owners.py": ".github/workflows/references.yml",
    "scripts/test_pm_board_validate.py": ".github/workflows/references.yml",
    "scripts/test_pm_next_free.py": ".github/workflows/references.yml",
    "scripts/test_pm_roll_closed.py": ".github/workflows/references.yml",
    "scripts/test_pm_search.py": ".github/workflows/references.yml",
    "scripts/adr-registry-validate.test.sh": ".github/workflows/docs.yml",
    # backend-test.yml's Stripe step, beside the billing code they guard.
    "scripts/test_stripe_billing_operations.py": ".github/workflows/backend-test.yml",
    "scripts/test_stripe_billing_reconcile.py": ".github/workflows/backend-test.yml",
    "scripts/test_stripe_billing_secret.py": ".github/workflows/backend-test.yml",
    "scripts/test_stripe_billing_setup.py": ".github/workflows/backend-test.yml",
    "scripts/test_stripe_billing_verify.py": ".github/workflows/backend-test.yml",
    "scripts/test_stripe_customer_names.py": ".github/workflows/backend-test.yml",
    "scripts/test_stripe_orphan_audit.py": ".github/workflows/backend-test.yml",
    # Run inside a test this runs.
    "scripts/dev-env-images.test.sh": "scripts/dev-env.test.sh",
    "scripts/dev-env/agent/test_model_stub.py": "scripts/dev-env.test.sh",
    "scripts/test_backend_gate.py": "scripts/ship-gates.test.sh",
    "scripts/test_operator_gate.py": "scripts/ship-gates.test.sh",
    # cli-test.yml builds the official Render CLI at lego/cli's pin for them.
    "scripts/pgcli-compat-verify.test.sh": ".github/workflows/cli-test.yml",
    "scripts/psql-compat-verify.test.sh": ".github/workflows/cli-test.yml",
    "scripts/render-cli-pty.test.sh": ".github/workflows/cli-test.yml",
    # scripts.yml's own step: they import the pinned Render SDKs it installs.
    "scripts/render-sdk-compat/test_hosting.py": ".github/workflows/scripts.yml",
    "scripts/render-sdk-compat/test_models_check.py": ".github/workflows/scripts.yml",
    "scripts/render-sdk-compat/test_objects.py": ".github/workflows/scripts.yml",
}

# Tests no CI job runs: test -> why, and what it takes to run it by hand.
MANUAL: dict[str, str] = {}

# The tests that take over a minute on a hosted runner, with about their seconds there four at a time
# (the middle of ten runs on main, 2026-12-30; ship-gates.checks.test.sh and ship-gates.apps.test.sh were one
# test then, and take its 369 s in the shares their cases took of it here): they start first, so none is left
# running alone at the end, and --shard deals them out first. Every other test counts as SECONDS.
SLOWEST = {"scripts/clusterapi-validate.test.sh": 306, "scripts/ship-gates.test.sh": 295,
           "scripts/ship-gates.suites.test.sh": 229, "scripts/ship-gates.apps.test.sh": 201,
           "scripts/ship-gates.checks.test.sh": 168, "scripts/test_loopx_guard.py": 167,
           "scripts/render-schema-drift.test.sh": 145, "scripts/ops/render-examples-live.test.sh": 145}
# Half a minute or more, but --changed still runs them: only their share counts here.
SLOW = {"scripts/render-version-drift.test.sh": 67, "scripts/ops/wait-capi-rollout.test.sh": 52,
        "scripts/render-pricing-drift.test.sh": 49, "scripts/ops/operator-pins.test.sh": 45,
        "scripts/ops/tenant-view-liveness.test.sh": 43, "scripts/ops/test_bao_init.py": 40,
        "scripts/ship-gates.bash32.test.sh": 60, "scripts/ship-gates.stop.test.sh": 45,
        "scripts/test_ci_test_inputs.py": 38, "scripts/github-actions-validate.test.sh": 38}
SECONDS = 4
# scripts.yml's test job runs its checks, ShellCheck among them, for about this many seconds more than its other
# jobs take to start their tests: the last shard, which that job runs, holds that much less (w37/094).
CHECKS = 180

# Tests that also run, however slow, when a push changes a file the test or its same-named script names. Every
# test picked so would run ship-gates.test.sh, whose files are mostly fixtures, on 73 of 262 pushes (w6/m1171),
# so each is named here once a push broke it unseen, or could the same way:
BY_READS = (
    # A change to the hetzner-caph overlay (2bc552ffcd, w22/m1229), as b71988f189 and bd437245f1 before it.
    "scripts/clusterapi-validate.test.sh",
    # A row of its committed Render ledger (e2753878f, w37/098), and the other two checks of one. Seconds each.
    "scripts/render-changelog-drift.test.sh",
    "scripts/render-docs-drift.test.sh",
    "scripts/render-dashboard-ops.ledgers.test.sh",
    # The push step of go-line-bump.yml and rust-line-bump.yml (4bbc6898c). Seconds.
    "scripts/build-toolchain-freshness.test.sh",
)

# Tests that read the whole of scripts/ rather than one script, which --changed runs on any change there.
WHOLE_TREE = ("scripts/test_require_bash.py", "scripts/verify-bootstrap-secret.test.sh", "scripts/test_run_tests.py",
              "scripts/ops/lib/test_port_forward_callers.py", "scripts/ops/env-file.test.sh")

WORKFLOWS = ".github/workflows/"
_NEAR_MISS = re.compile(r"[-_.](self-)?test\.(sh|py|mjs|js|cjs)$|\.test\.(js|cjs)$|/test[-_][^/]*\.(sh|mjs|js|cjs)$")


def kind(path: str) -> str | None:
    """How a test file runs, or None when the path is no test."""
    if not path.startswith(ROOT):
        return None
    name = os.path.basename(path)
    if name.endswith(".test.sh"):
        return "bash"
    if name.startswith("test_") and name.endswith(".py"):
        return "python"
    if name.endswith(".test.mjs"):
        return "node"
    return None


def discover(tracked) -> list[str]:
    """Every test under scripts/."""
    return sorted(p for p in tracked if kind(p))


def selected(tracked) -> list[str]:
    """The tests this runs: every one no other job runs and no person runs by hand."""
    return [p for p in discover(tracked) if p not in ELSEWHERE and p not in MANUAL]


def stem(path: str) -> str:
    """The name a test shares with the script it tests: x_y for x-y.test.sh, x-y.part.test.sh, test_x_y.py and
    x-y.sh alike."""
    name = os.path.basename(path).partition(".")[0]
    return (name[len("test_"):] if kind(path) == "python" else name).replace("-", "_")


def changed(repo: pathlib.Path, tracked, paths) -> tuple[list[str], list[str]]:
    """The tests the changed paths can break, and those of them too slow to run before a push (SLOWEST).
    By name and by what a test runs, not by everything it reads: a test of the inputs a suite reads came up
    for ship-gates.test.sh on 73 of 262 pushes that were not docs (w6/m1171). scripts/ops/ssh-hostkey.test.sh,
    whose library is ops/lib/ssh-hostkey.sh, runs ops/fetch-app-kubeconfig.sh, and broke with it (5a4154e67e).
    A test in BY_READS is the exception: it also runs for a file it or its same-named script names, and runs
    though it is slow (w22/m1229, w37/098).
    """
    tracked, paths = set(tracked), set(paths)
    cti = _sibling("ci_test_inputs")
    scripts: dict[tuple[str, str], set[str]] = {}  # (directory, stem) -> the scripts there
    for path in tracked:
        if path.startswith(ROOT) and not kind(path) and path.endswith((".sh", ".py", ".mjs")):
            scripts.setdefault((os.path.dirname(path), stem(path)), set()).add(path)
    tests, picked = selected(tracked), set()
    for test in tests:
        own = scripts.get((os.path.dirname(test), stem(test)), set())
        if test in paths or own & paths:
            picked.add(test)
        elif not own:
            text = (repo / test).read_text(encoding="utf-8", errors="replace")
            if any(path in paths for value, run in cti.shell_words(text) if run
                   for path in cti.shell_paths(value, test, tracked)):
                picked.add(test)
    if any(path.startswith(ROOT) for path in paths):
        picked.update(set(WHOLE_TREE) & set(tests))
    forced = set()
    for test in set(BY_READS) & set(tests):
        sources = [test, *sorted(scripts.get((os.path.dirname(test), stem(test)), ()))]
        names = {path for source in sources
                 for value, _ in cti.shell_words((repo / source).read_text(encoding="utf-8", errors="replace"))
                 for path in cti.shell_paths(value, source, tracked)}
        if test in picked or names & paths:
            forced.add(test)
    picked |= forced
    slow = SLOWEST.keys() - forced
    return sorted(picked - slow), sorted(picked & slow)


def expected(test: str) -> int:
    """About how many seconds the test takes on a hosted runner."""
    return SLOWEST.get(test) or SLOW.get(test, SECONDS)


def shard(tests: list[str], index: int, count: int) -> list[str]:
    """Shard index (from 1) of count, split as the backend suite's shards are (slowest first onto the shard
    with the fewest seconds so far), but for the last, which starts CHECKS seconds in, four tests' worth each:
    every test runs in exactly one, and the jobs take about as long."""
    load, shards = [0] * count, [[] for _ in range(count)]
    if count > 1:
        load[-1] = CHECKS * 4
    for test in sorted(tests, key=lambda test: (-expected(test), test)):
        least = load.index(min(load))
        shards[least].append(test)
        load[least] += expected(test)
    return sorted(shards[index - 1])


def _sibling(name: str):
    """A module beside this file: ci_test_inputs, whose shell scanner decides what a file runs."""
    if name not in sys.modules:
        here = os.path.dirname(os.path.abspath(__file__))
        if here not in sys.path:
            sys.path.insert(0, here)
        importlib.import_module(name)
    return sys.modules[name]


def problems(repo: pathlib.Path, tracked) -> list[str]:
    tracked = set(tracked)
    tests = set(discover(tracked))
    cti = _sibling("ci_test_inputs")
    scanned: dict[str, tuple[set[str], str]] = {}

    def runs(runner: str, path: str) -> bool:
        """Whether a command in runner (a workflow's steps, a script) runs path, or a
        unittest discover there starts in its directory."""
        if runner not in scanned:
            text = (repo / runner).read_text(encoding="utf-8", errors="replace")
            text = cti._jobs(text) if runner.startswith(WORKFLOWS) else text
            scanned[runner] = ({p for value, run in cti.shell_words(text) if run
                                for p in cti.shell_paths(value, runner, tracked)}, text)
        paths, text = scanned[runner]
        start = re.compile(rf"\bdiscover\s+-s\s+{re.escape(os.path.dirname(path))}(?![\w/-])")
        return path in paths or bool(start.search(text))

    workflows = sorted(p for p in tracked if p.startswith(WORKFLOWS) and p.endswith((".yml", ".yaml")))
    scripts = sorted(p for p in tracked if p.startswith(ROOT) and p.endswith((".sh", ".py")))

    def live(runner: str, seen: tuple[str, ...] = ()) -> bool:
        """Whether CI runs runner: a workflow; a test this or a live runner runs; a script a workflow or a
        live script runs (gitops-validate.sh sources each of its checks)."""
        if runner.startswith(WORKFLOWS):
            return True
        if runner in seen or runner in MANUAL:
            return False
        if kind(runner):
            return runner not in ELSEWHERE or live(ELSEWHERE[runner], seen + (runner,))
        if any(runs(workflow, runner) for workflow in workflows):
            return True
        callers = (s for s in scripts if s != runner
                   and runner in (repo / s).read_text(encoding="utf-8", errors="replace"))
        return any(runs(s, runner) and live(s, seen + (runner,)) for s in callers)

    found = []
    for test, runner in sorted(ELSEWHERE.items()):
        if test not in tests:
            found.append(f"ELSEWHERE lists {test}, which is no tracked test; remove it")
        elif runner not in tracked:
            found.append(f"ELSEWHERE says {runner} runs {test}, but {runner} is not tracked")
        elif not runs(runner, test):
            found.append(f"ELSEWHERE says {runner} runs {test}, but no command there runs it (a mention is no "
                         "run): remove the entry so this runs it, or name the file that does")
        elif not live(runner):
            found.append(f"ELSEWHERE says {runner} runs {test}, but no CI job runs {runner}")
        if test in MANUAL:
            found.append(f"{test} is in both ELSEWHERE and MANUAL; keep one")
    for test in sorted(MANUAL):
        if test not in tests:
            found.append(f"MANUAL lists {test}, which is no tracked test; remove it")
    runnable = set(selected(tracked))
    for test in BY_READS:
        if test not in runnable:
            found.append(f"BY_READS lists {test}, which is no test this runs; remove it")
    for path in sorted(tracked):
        if path.startswith(ROOT) and not kind(path) and _NEAR_MISS.search(path):
            found.append(f"{path} is named like a test, but no pattern runs it: rename a test *.test.sh, "
                         "test_*.py or *.test.mjs, and anything else to a name without test")
    return found


def command(path: str) -> list[str]:
    return {
        "bash": ["bash", path],
        "python": [sys.executable, "-B", "-m", "unittest", path, "-v"],
        "node": ["node", "--test", path],
    }[kind(path)]


def by_hand(test: str) -> str:
    """The command a person runs the test with, from the repository root."""
    return " ".join(["python3", *command(test)[1:]] if kind(test) == "python" else command(test))


def execute(repo: pathlib.Path, test: str) -> tuple[int, str, float]:
    """Exit code, combined output and seconds; 127 when the interpreter is missing."""
    start = time.monotonic()
    try:
        done = subprocess.run(command(test), cwd=repo, stdin=subprocess.DEVNULL, text=True, errors="replace",
                              stdout=subprocess.PIPE, stderr=subprocess.STDOUT)
    except OSError as exc:
        return 127, f"run-tests: cannot run {test}: {exc}", time.monotonic() - start
    return done.returncode, done.stdout, time.monotonic() - start


def run(repo: pathlib.Path, tests: list[str], jobs: int = 1) -> int:
    """Run the tests, jobs at once, and report them in path order: on GitHub Actions each in a log
    group, elsewhere only a failure's output."""
    actions = os.environ.get("GITHUB_ACTIONS") == "true"
    failed = []
    with concurrent.futures.ThreadPoolExecutor(jobs) as pool:
        # The slowest start first, so none of them is left running alone at the end.
        started = {test: pool.submit(execute, repo, test) for test in sorted(tests, key=lambda t: -expected(t))}
        for test in tests:
            code, output, seconds = started[test].result()
            if actions:
                print(f"::group::{test}\n{output.rstrip()}\n::endgroup::", flush=True)
            if code == 0:
                print(f"PASS {test} ({seconds:.1f}s)", flush=True)
                continue
            failed.append(test)
            if actions:
                print(f"::error file={test}::{test} failed (exit {code})", flush=True)
            else:
                print(f"FAIL {test} (exit {code}, {seconds:.1f}s)\n{output.rstrip()}\n", flush=True)
    print(f"run-tests: {len(tests) - len(failed)} passed, {len(failed)} failed; "
          f"{len(ELSEWHERE)} run by other jobs, {len(MANUAL)} by hand", flush=True)
    for test in failed:
        print(f"FAIL {test}", file=sys.stderr)
    return 1 if failed else 0


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--repo", default=str(pathlib.Path(__file__).resolve().parent.parent))
    parser.add_argument("--list", action="store_true", help="print the tests this would run, and run none")
    parser.add_argument("--jobs", type=int, default=min(4, os.cpu_count() or 1), help="tests to run at once")
    parser.add_argument("--shard", default="1/1", metavar="K/N", help="run only the Kth of N shares of the tests")
    parser.add_argument("--changed", action="store_true",
                        help="run only the tests the changed paths on stdin can break, but the slowest")
    parser.add_argument("filters", nargs="*", help="run only the tests whose path contains one of these")
    args = parser.parse_args(argv)
    repo = pathlib.Path(args.repo)
    try:
        tracked = subprocess.run(["git", "-C", str(repo), "ls-files", "-z"], capture_output=True, text=True,
                                 check=True).stdout.split("\0")
    except (OSError, subprocess.CalledProcessError) as exc:
        print(f"run-tests: unusable: {exc}", file=sys.stderr)
        return 2
    index, _, count = args.shard.partition("/")
    if not (index.isdigit() and count.isdigit() and 1 <= int(index) <= int(count)):
        print(f"run-tests: --shard takes K/N with 1 <= K <= N, not {args.shard}", file=sys.stderr)
        return 2
    found = problems(repo, tracked)
    tests = selected(tracked)
    if args.changed:
        tests, slow = changed(repo, tracked, sys.stdin.read().split())
        for test in slow:
            print(f"run-tests: skipped {test}, one of the slowest tests (about {SLOWEST[test]} s in CI, which runs "
                  f"it after the push); run it by hand: {by_hand(test)}", file=sys.stderr, flush=True)
    tests = [t for t in tests if not args.filters or any(f in t for f in args.filters)]
    if args.filters and not tests:
        print(f"run-tests: no test path contains {' or '.join(args.filters)}", file=sys.stderr)
        return 2
    tests = shard(tests, int(index), int(count))
    # A table problem fails the run, but every test still gives its verdict first.
    code = 0
    if args.list:
        print("\n".join(tests), flush=True)
    else:
        code = run(repo, tests, args.jobs)
    for problem in found:
        print(f"FAIL: {problem}", file=sys.stderr)
    return 1 if found else code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
