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
each from the repository root, in path order, and fails when one fails.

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

  python3 -B scripts/run_tests.py [--list] [FILTER ...]   # FILTER: part of a test's path
"""

from __future__ import annotations

import argparse
import os
import pathlib
import re
import subprocess
import sys
import time

ROOT = "scripts/"

# Tests another job runs: test -> the workflow or script that runs it.
ELSEWHERE = {
    # gitops.yml, through gitops-validate.sh: they need its helm, kustomize and yq.
    "scripts/analytics-bootstrap.test.sh": "scripts/gitops-validate.sh",
    "scripts/capi-sandbox-bootstrap.test.sh": "scripts/gitops-validate.sh",
    "scripts/capi-template-drift.test.sh": "scripts/gitops-validate.sh",
    "scripts/datastore-dns-cloudflare.test.sh": "scripts/gitops-validate.sh",
    "scripts/kratos-submit-limits-validate.test.sh": "scripts/gitops-validate.sh",
    "scripts/metrics-retention-guard.test.sh": "scripts/gitops-validate.sh",
    "scripts/obs-scrape-keep-check.test.sh": "scripts/gitops-validate.sh",
    "scripts/ops/helm-artifact.test.sh": "scripts/gitops-validate.sh",
    "scripts/ops/kratos-oidc-fragment.test.sh": "scripts/gitops-validate.sh",
    "scripts/ops/onbex-dns01-token-secret.test.sh": "scripts/gitops-validate.sh",
    "scripts/private-ingress-deny-check.test.sh": "scripts/gitops-validate.sh",
    "scripts/ssh-activate.test.sh": "scripts/gitops-validate.sh",
    "scripts/ssh-dns-cloudflare.test.sh": "scripts/gitops-validate.sh",
    "scripts/ssh-verify.test.sh": "scripts/gitops-validate.sh",
    "scripts/test_alert_digest.py": "scripts/gitops-validate.sh",
    # A Helm-rendered scrape check gitops-validate.sh runs with arguments, not a unittest file.
    "scripts/test_platform_metrics.py": "scripts/gitops-validate.sh",
    # gitops.yml's own steps: the render tools, and the analytics tests' pinned postgres:17.
    "scripts/argocd-daemonset-health.test.sh": ".github/workflows/gitops.yml",
    "scripts/etcd-backup-cert-guard.test.sh": ".github/workflows/gitops.yml",
    "scripts/gitops-hardening-guard.test.sh": ".github/workflows/gitops.yml",
    "scripts/gitops-validate-locale.test.sh": ".github/workflows/gitops.yml",
    "scripts/test_cli_analytics.py": ".github/workflows/gitops.yml",
    "scripts/test_edge_websocket.py": ".github/workflows/gitops.yml",
    "scripts/test_log_delivery.py": ".github/workflows/gitops.yml",
    "scripts/test_log_shipper.py": ".github/workflows/gitops.yml",
    "scripts/test_product_analytics.py": ".github/workflows/gitops.yml",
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


def _checker():
    """scripts/ci_test_inputs.py beside this file, whose shell scanner decides what a file runs."""
    if "ci_test_inputs" not in sys.modules:
        sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
        import ci_test_inputs  # noqa: F401
    return sys.modules["ci_test_inputs"]


def problems(repo: pathlib.Path, tracked) -> list[str]:
    tracked = set(tracked)
    tests = set(discover(tracked))
    cti = _checker()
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

    def live(runner: str, seen: tuple[str, ...] = ()) -> bool:
        """Whether CI runs runner: a workflow; a test this or a live runner runs; a script a workflow runs."""
        if runner.startswith(WORKFLOWS):
            return True
        if runner in seen or runner in MANUAL:
            return False
        if kind(runner):
            return runner not in ELSEWHERE or live(ELSEWHERE[runner], seen + (runner,))
        return any(runs(workflow, runner) for workflow in workflows)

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


def execute(repo: pathlib.Path, test: str, capture: bool) -> tuple[int, str]:
    """Exit code and, when captured, combined output; 127 when the interpreter is missing."""
    try:
        done = subprocess.run(command(test), cwd=repo, stdin=subprocess.DEVNULL, text=True, errors="replace",
                              stdout=subprocess.PIPE if capture else None,
                              stderr=subprocess.STDOUT if capture else None)
    except OSError as exc:
        print(f"run-tests: cannot run {test}: {exc}", flush=True)
        return 127, ""
    return done.returncode, done.stdout or ""


def run(repo: pathlib.Path, tests: list[str]) -> int:
    """Run each test; on GitHub Actions stream it in a log group, elsewhere show only a failure's output."""
    actions = os.environ.get("GITHUB_ACTIONS") == "true"
    failed = []
    for test in tests:
        start = time.monotonic()
        if actions:
            print(f"::group::{test}", flush=True)
        code, output = execute(repo, test, capture=not actions)
        if actions:
            # On a line of its own even when the test's last output has no newline.
            print("\n::endgroup::", flush=True)
        seconds = time.monotonic() - start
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
    parser.add_argument("filters", nargs="*", help="run only the tests whose path contains one of these")
    args = parser.parse_args(argv)
    repo = pathlib.Path(args.repo)
    try:
        tracked = subprocess.run(["git", "-C", str(repo), "ls-files", "-z"], capture_output=True, text=True,
                                 check=True).stdout.split("\0")
    except (OSError, subprocess.CalledProcessError) as exc:
        print(f"run-tests: unusable: {exc}", file=sys.stderr)
        return 2
    found = problems(repo, tracked)
    tests = [t for t in selected(tracked) if not args.filters or any(f in t for f in args.filters)]
    if args.filters and not tests:
        print(f"run-tests: no test path contains {' or '.join(args.filters)}", file=sys.stderr)
        return 2
    # A table problem fails the run, but every test still gives its verdict first.
    code = 0
    if args.list:
        print("\n".join(tests), flush=True)
    else:
        code = run(repo, tests)
    for problem in found:
        print(f"FAIL: {problem}", file=sys.stderr)
    return 1 if found else code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
