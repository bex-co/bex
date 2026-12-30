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
"""gitops_gate.py — ship-gates.sh's gate 34: what gitops.yml checks, before the push (w7/m1099).

gitops (render) failed 9 of 100 runs on main by 2026-12-27, each time on a manifest, dashboard or alert rule
that no local gate had read. For a push that changes the GitOps trees (TREES), or a file that
gitops-validate.sh or a script it runs names (scripts/ci_test_inputs.py), this runs at once, from
ship-gates.sh's tree at HEAD:

  - scripts/gitops-validate.sh, as gitops.yml's render job runs it, less its Docker case;
  - scripts/gitops-alert-rules.sh --changed: the alert-rule tests the push can break.

What fails runs at the merge base too, by the base's own copy: a failure the base has only warns. So does
what this machine cannot check: a missing tool, a network or a run that ends in no time. CI runs it all after
the push, and the rest of gitops.yml: the plugins' tests, the Docker cases and the checks' self-tests. A check
that greps a whole tree for a word (platform-deprecations-validate.sh) does not widen the trigger to it.

  python3 -B scripts/gitops_gate.py [--timeout SECONDS] [--yq-dir DIR] BASE < changed-paths

Exit 0 pass (warnings on stderr), 1 refused, 2 unusable.
"""

from __future__ import annotations

import argparse
import collections
import concurrent.futures
import os
import pathlib
import re
import shutil
import signal
import subprocess
import sys
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ci_test_inputs  # noqa: E402
from scripts_gate import Base, Runner, clean_env, git, lines, say  # noqa: E402

VALIDATE, RULES = "scripts/gitops-validate.sh", "scripts/gitops-alert-rules.sh"
TREES = ("deploy/gitops/", "dashboard/deploy/", "lego/operator/config/")
# What neither script can start without; gitops-validate.sh itself warns of a missing fga, promtool, amtool
# or PyYAML.
TOOLS = ("kubectl", "helm", "yq", "jq", "ssh-keygen", "sha256sum")
NETWORK_FAILED, TIMED_OUT = 75, 124


def read_by_checks(paths: list[str], repo: pathlib.Path, tracked: set[str]) -> list[str]:
    """The changed paths the checks read, a deleted one included."""
    ignored = ci_test_inputs.SUITES[".github/workflows/gitops.yml"].ignored
    named, scripts = ci_test_inputs.run_references(
        repo, VALIDATE, ci_test_inputs.Suite((), (), ignored, runs=True), tracked)
    read = (set(named) | scripts) - set(ignored)
    return [p for p in paths if p in read or (p.startswith(TREES) and not p.endswith(".md"))]


def missing_tools() -> list[str]:
    missing = [tool for tool in TOOLS if shutil.which(tool) is None]
    if subprocess.run(["bash", "-c", "[ ${BASH_VERSINFO[0]} -ge 5 ]"]).returncode:
        missing.append("bash 5")
    return missing


def findings(output: str) -> list[int]:
    """The lines of a failed run that say what failed: each FAIL line with the indented lines below it, each
    Python error, and the last line, which is all a check that crashed leaves."""
    text, found, below = output.rstrip().splitlines(), [], False
    for i, line in enumerate(text):
        failed = re.match(r"(FAIL|ERROR|[\w.]*(Error|Exception))\b", line) is not None and line != "FAIL: see errors above"
        below = failed or (below and line.startswith(" "))
        if below:
            found.append(i)
    if text and text[-1] != "FAIL: see errors above" and len(text) - 1 not in found:
        found.append(len(text) - 1)
    return found


def new_findings(output: str, repo: pathlib.Path, base_output: str, tree: pathlib.Path | None) -> list[int]:
    """The findings of a failed run that the merge base's run does not have."""
    base_text = base_output.rstrip().splitlines()
    left = collections.Counter()
    for i in findings(base_output):
        left += lines(base_text[i], tree)
    text, new = output.rstrip().splitlines(), []
    for i in findings(output):
        for line in lines(text[i], repo):
            if left[line]:
                left[line] -= 1
            else:
                new.append(i)
    return new


def show(output: str, chosen: list[int]) -> None:
    """Those lines, each with what its check printed just before it, where a diff or a traceback stands."""
    text, shown = output.rstrip().splitlines(), set()
    for i in chosen:
        start = i
        while start > 0 and i - start < 12 and not text[start].startswith("==> ") and start - 1 not in shown:
            start -= 1
        shown.update(range(start, i + 1))
    kept = [text[i] for i in sorted(shown) if not re.match(r"(PASS\b|\s*(covered|waived) )", text[i])]
    for line in kept[:60]:
        print(f"  {line[:300]}", file=sys.stderr)
    if len(kept) > 60:
        print(f"  ... {len(kept) - 60} more lines; the command prints them all", file=sys.stderr)
    sys.stderr.flush()


def refused(argv: list[str], output: str, repo: pathlib.Path, base: Base, runner: Runner, yq_dir: str) -> bool:
    """Whether a failure is the push's own, judged at the merge base; says why."""
    by_hand = " ".join(["GITOPS_RULES_JOB=1", *argv] if argv[1] == VALIDATE else argv)
    if yq_dir:  # with the caller's own yq the same command may pass
        by_hand = f'PATH="{yq_dir}:$PATH" {by_hand}'
    base_output, tree = "", None
    try:
        if base.has(argv[1]):
            tree = base.get()
            if argv[1] == RULES:  # the tests that failed, those of them the base has
                failed = re.findall(r"^FAIL (\S+_test\.yml) ", output, re.M)
                known = [t for t in failed if base.has(f"deploy/gitops/base/rules/{t}")]
                argv = [*argv[:2], *(known or ["--changed", "HEAD"])]  # none: the rules' own check alone
            code, base_output = runner.run(argv, tree)
            if code == 0:
                base_output = ""
            elif code in (NETWORK_FAILED, TIMED_OUT):
                say("warning: that run did not finish, so whether main already fails is unknown")
    except (OSError, subprocess.CalledProcessError) as exc:
        say(f"warning: the merge base could not be read ({getattr(exc, 'stderr', '') or exc})")
    new = new_findings(output, repo, base_output, tree)
    if new:
        say(f"this push breaks a GitOps check, which gitops.yml would fail on: fix it and amend (run it with: {by_hand}):")
        show(output, new)
        return True
    say(f"warning: {argv[1]} fails at the merge base too (gitops (render) is red on it, or it fails only on this "
        "machine); this push adds no failure to it:")
    show(output, findings(output))
    return False


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--timeout", type=float, default=900, help="the longest one run may take")
    parser.add_argument("--yq-dir", default="", help="the directory of CI's yq, which ship-gates.sh put first on PATH")
    parser.add_argument("base")
    args = parser.parse_args(argv)
    repo, paths = pathlib.Path.cwd(), sys.stdin.read().split()
    try:
        tracked = set(git("ls-files", "-z").split("\0")) - {""}
        if VALIDATE not in tracked or not read_by_checks(paths, repo, tracked | set(paths)):
            return 0
        base = Base(args.base)
        since = base.merge_base()
    except (OSError, subprocess.CalledProcessError) as exc:
        say(f"the GitOps checks could not start: {getattr(exc, 'stderr', '') or exc}")
        return 2
    if missing := missing_tools():
        say(f"warning: {', '.join(missing)} not installed here, so no GitOps check ran; gitops.yml runs them after the push")
        return 0
    runner = Runner(args.timeout, {**clean_env(), "LC_ALL": "C", "GITOPS_RULES_JOB": "1"})

    def stop(signum, _frame):
        runner.stop()
        base.close()
        os._exit(128 + signum)

    for sig in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
        signal.signal(sig, stop)
    say("running the GitOps checks and the alert-rule tests this push can break")
    started = time.monotonic()
    commands = [["bash", VALIDATE]]
    if shutil.which("promtool"):  # gitops-validate.sh warns when it is missing
        commands.append(["bash", RULES, "--changed", since])
    failed = False
    try:
        with concurrent.futures.ThreadPoolExecutor(len(commands)) as pool:
            results = list(pool.map(lambda command: runner.run(command, repo), commands))
        for command, (code, output) in zip(commands, results):
            for line in output.splitlines():
                if line.startswith("WARN: "):
                    say(f"warning: {line.removeprefix('WARN: ')}")
            if code == TIMED_OUT:
                say(f"warning: {command[1]} did not end in {args.timeout:g}s, so it checked nothing; gitops.yml runs it "
                    "after the push")
            elif code not in (0, NETWORK_FAILED):
                failed |= refused(command, output, repo, base, runner, args.yq_dir)
    finally:
        base.close()
    if not failed:
        say(f"the GitOps checks ran in {time.monotonic() - started:.0f}s")
    return int(failed)


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
