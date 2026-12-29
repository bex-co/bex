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
"""scripts_gate.py — ship-gates.sh's gate 32: what scripts.yml checks, before the push (w6/m1171).

scripts (test) was the workflow most often red on main: 37 of the newest 200 failed runs on 2026-12-26,
mostly a script left in or missing from scripts/manual-scripts.txt, an unpinned image or a broken test of
a changed script. ship-gates.sh runs this for a push that runs scripts.yml, from its tree at HEAD:

  - scripts.yml's static checks (CHECKS) that the tree's scripts.yml runs, at once:
    github-actions-validate.sh only when the push changes .github/ or scripts/, the image build context
    guard when it changes lego/ or the guard, the image digest-pin guard on the changed files alone, the
    CSI pin when its file exists;
  - the fast tests the push can break (run_tests.py --changed), with no GOFLAGS, KUBECONFIG or
    BEX_SHIP_GATES_* of the gate's. The slowest are left to CI, each named with its command, but for
    run_tests.py's BY_READS: clusterapi-validate.test.sh runs here too when the push changes it, its
    script or a file either names (w22/m1229, amending w6/m1171's "never run the five slowest").

What fails runs once more, alone, and what still fails runs at the merge base, in a worktree checked
out as scripts.yml checks out, each check and test by the base's own copy. Only what the base does not
fail refuses the push: a check's output line that the base's run does not print (line numbers, paths
of the tree and temporary files aside), a test that passes there or that the base does not have. A
failure that does not repeat, or that the base has too, which covers one only macOS has, warns.
scripts.yml still runs everything after the push.

  python3 -B scripts/scripts_gate.py [--no-tests] [--timeout SECONDS] BASE < changed-paths

Exit 0 pass (warnings on stderr), 1 refused, 2 unusable.
"""

from __future__ import annotations

import argparse
import collections
import concurrent.futures
import dataclasses
import os
import pathlib
import re
import shutil
import signal
import subprocess
import sys
import tempfile
import threading
import time

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import run_tests  # noqa: E402

WORKFLOW = ".github/workflows/scripts.yml"
# scripts.yml's static checks by its step names, each with the file it runs and its command, run from the
# tree's root as the steps run them; plan() adds the CSI pin, the Actions guard, the image build
# context guard, ShellCheck and the image pin guard.
CHECKS = [
    ("Every script has a caller or a review date", "scripts/script_callers.py",
     ["python3", "-B", "scripts/script_callers.py"]),
    # Its tables of where each test runs; its tests are those the push can break (run_tests.py --changed).
    ("Script tests", "scripts/run_tests.py", ["python3", "-B", "scripts/run_tests.py", "--list"]),
    ("Skill layout consistency", "scripts/skill-layout-validate.sh", ["bash", "scripts/skill-layout-validate.sh"]),
    ("Vendored skills match skills-lock.json", "scripts/skills-lock-validate.mjs",
     ["node", "scripts/skills-lock-validate.mjs"]),
    ("Retired platform paths remain absent", "scripts/platform-deprecations-validate.sh",
     ["bash", "scripts/platform-deprecations-validate.sh"]),
    ("CI schedule-drift windows", "scripts/ci-schedule-drift.sh", ["bash", "scripts/ci-schedule-drift.sh", "validate"]),
    ("Build-toolchain freshness inventory", "scripts/build-toolchain-freshness.sh",
     ["bash", "scripts/build-toolchain-freshness.sh", "validate"]),
]
CSI_PIN = "deploy/hcloud-csi/reviewed.values.json"  # the step runs only when it exists
# scripts.yml's other steps, and what runs them instead. test_scripts_gate.py holds both lists to the workflow,
# so a step added there is placed here.
NOT_HERE = {
    "trigger paths cover the files the steps read": "ship-gates.sh's gate 6, for a push that can open a gap",
    "Agent context budget": "ship-gates.sh's gate 18, on every push",
    ".env.example covers workflow secrets": "ship-gates.sh's gate 18, on every push",
    "Credential-holding jobs run scripts only from scripts/ops/": "ship-gates.sh's gate 20, on every push",
    "Production credential argv guard": "ship-gates.sh's gate 11, on every push",
    "kind kubeconfig guard": "ship-gates.sh, on every push",
    "Render SDK hosting leg, objects walks and models check self-test": "CI alone: it installs the pinned SDKs",
    "Install ShellCheck": "scripts/shellcheck-validate.sh, which fetches the same build where PATH has none",
}
# scripts.yml's checkout: the board left out but the dev-N slices and its AGENTS.md (w6/m157).
SPARSE = ("/*", "!/.pm/", "/.pm/w*/dev-*/", "/.pm/AGENTS.md")
JOBS = 6  # checks and tests at once: the gates of other checkouts share this machine


@dataclasses.dataclass
class Job:
    name: str
    file: str  # the script or test it runs; a base without it fails nothing
    argv: list[str]
    stdin: str = ""
    base_argv: list[str] | None = None  # at a merge base whose copy predates argv's last word, a flag
    needs: str = ""  # a file without which the step runs nothing
    test: bool = False
    # What it prints on stdout is no finding: the tests run_tests.py --list names.
    quiet: bool = False


def plan(paths: list[str], tracked: set[str], repo: pathlib.Path, tests: bool) -> tuple[list[Job], list[str]]:
    """What this push runs, and the tests too slow to run before it."""
    found = [Job(*check, quiet=check[1] == "scripts/run_tests.py") for check in CHECKS]
    found.append(Job("CSI reviewed pin", "scripts/ops/install-hcloud-csi.sh",
                     ["bash", "scripts/ops/install-hcloud-csi.sh", "validate-pin"], needs=CSI_PIN))
    if any(path.startswith((".github/", "scripts/")) for path in paths):
        found.append(Job("GitHub Actions SHA-pin + inventory guard", "scripts/github-actions-validate.sh",
                         ["bash", "scripts/github-actions-validate.sh"]))
    if any(path.startswith(("lego/", "scripts/image_context_guard.py")) for path in paths):
        found.append(Job("Image build context holds every embedded file", "scripts/image_context_guard.py",
                         ["python3", "-B", "scripts/image_context_guard.py"]))
    # The one check that takes half a minute, on what it alone reads.
    if any(path.endswith(".sh") or path in (".shellcheckrc", "scripts/githooks/pre-push") for path in paths):
        found.append(Job("Production script shellcheck", "scripts/shellcheck-validate.sh",
                         ["bash", "scripts/shellcheck-validate.sh"]))
    # At a base older than --changed, the whole tree, whose findings hold the push's.
    found.append(Job("Image digest-pin guard", "scripts/image-pin-validate.sh",
                     ["bash", "scripts/image-pin-validate.sh", "--changed"], stdin="".join(f"{p}\n" for p in paths),
                     base_argv=["bash", "scripts/image-pin-validate.sh"]))
    # A check older than the step, or than its script, is no step of this tree's scripts.yml.
    workflow = (repo / WORKFLOW).read_text(encoding="utf-8", errors="replace") if (repo / WORKFLOW).exists() else ""
    found = [job for job in found if job.file in workflow and (not job.needs or os.path.lexists(repo / job.needs))]
    slow: list[str] = []
    if tests:
        selected, slow = run_tests.changed(repo, tracked, paths)
        found += [Job(test, test, run_tests.command(test), test=True) for test in selected]
    return found, slow


def clean_env() -> dict[str, str]:
    """The gate's environment as CI's runner would have it: no -trimpath (w36/055), no gate setting, no
    cluster of the caller's."""
    return {k: v for k, v in os.environ.items()
            if k not in ("GOFLAGS", "KUBECONFIG") and not k.startswith("BEX_SHIP_GATES_")}


class Runner:
    """Runs commands each in a process group of its own, so a timeout or a stopped gate ends all they start."""

    def __init__(self, timeout: float, env: dict[str, str]):
        self.timeout, self.env = timeout, env
        self.live: set[subprocess.Popen] = set()
        self.lock = threading.Lock()
        self.stopped = False

    def run(self, argv: list[str], cwd: pathlib.Path, stdin: str = "", quiet: bool = False) -> tuple[int, str]:
        with self.lock:
            if self.stopped:
                return 143, "stopped"
            try:
                proc = subprocess.Popen(argv, cwd=cwd, env=self.env, text=True, errors="replace",
                                        stdin=subprocess.PIPE if stdin else subprocess.DEVNULL,
                                        stdout=subprocess.DEVNULL if quiet else subprocess.PIPE,
                                        stderr=subprocess.PIPE if quiet else subprocess.STDOUT,
                                        start_new_session=True)
            except OSError as exc:
                return 127, f"cannot run {argv[0]}: {exc}"
            self.live.add(proc)
        try:
            out, err = proc.communicate(stdin or None, timeout=self.timeout)
            return proc.returncode, out if out is not None else err
        except subprocess.TimeoutExpired:
            end(proc)
            try:
                out, err = proc.communicate(timeout=10)
                out = out if out is not None else err
            except subprocess.TimeoutExpired:  # a process that left the group still holds the output
                out = ""
            return 124, f"{out}\nstill running after {self.timeout:g}s; killed"
        finally:
            with self.lock:
                self.live.discard(proc)

    def stop(self) -> None:
        with self.lock:
            self.stopped = True
            for proc in self.live:
                end(proc)


def end(proc: subprocess.Popen) -> None:
    for sig in (signal.SIGTERM, signal.SIGKILL):
        try:
            os.killpg(proc.pid, sig)
        except OSError:
            return
        try:
            proc.wait(5)
            return
        except subprocess.TimeoutExpired:
            pass


def lines(output: str, tree: pathlib.Path) -> collections.Counter:
    """A check's output as findings: without the tree's path, temporary paths, line numbers or durations."""
    found, real = collections.Counter(), os.path.realpath(tree)
    for line in output.splitlines():
        for path in dict.fromkeys((real, str(tree))):
            line = line.replace(f"{path}/", "").replace(path, ".")
        line = re.sub(r"(?:/private)?/(?:var/folders|tmp)/\S*", "<tmp>", line)
        line = re.sub(r":\d+\b", "", line)
        line = re.sub(r"\b\d+(?:\.\d+)?\s?m?s\b", "<time>", line).strip()
        if line:
            found[line] += 1
    return found


class Base:
    """The merge base: its files read from git, and checked out on first use as scripts.yml checks out,
    until close()."""

    def __init__(self, ref: str):
        self.ref, self.commit, self.tmp, self.tree = ref, "", "", None

    def merge_base(self) -> str:
        if not self.commit:
            self.commit = git("merge-base", self.ref, "HEAD")
        return self.commit

    def has(self, path: str) -> bool:
        return subprocess.run(["git", "cat-file", "-e", f"{self.merge_base()}:{path}"],
                              capture_output=True).returncode == 0

    def text(self, path: str) -> str:
        return git("show", f"{self.merge_base()}:{path}") if self.has(path) else ""

    def runs(self, job: Job) -> bool:
        """Whether the base's scripts.yml runs the job's check, or the base has its test."""
        return self.has(job.file) and (job.test or job.file in self.text(WORKFLOW))

    def get(self) -> pathlib.Path:
        if self.tree is None:
            commit = self.merge_base()
            self.tmp = tempfile.mkdtemp(prefix="scripts-gate-")
            tree = pathlib.Path(self.tmp, "base")
            say(f"checking those at the merge base {commit[:10]}")
            git("worktree", "add", "-q", "--detach", "--no-checkout", str(tree), commit)
            self.tree = tree
            # Its own patterns, on for this one command: git sparse-checkout would switch on
            # extensions.worktreeConfig in the repository's shared config.
            sparse = pathlib.Path(git("-C", str(tree), "rev-parse", "--path-format=absolute", "--git-path",
                                      "info/sparse-checkout"))
            sparse.parent.mkdir(parents=True, exist_ok=True)
            sparse.write_text("".join(f"{pattern}\n" for pattern in SPARSE))
            git("-C", str(tree), "-c", "core.sparseCheckout=true", "-c", "core.sparseCheckoutCone=false",
                "read-tree", "-mu", "HEAD")
        return self.tree

    def close(self) -> None:
        if self.tree is not None:
            subprocess.run(["git", "worktree", "remove", "--force", str(self.tree)], capture_output=True)
            self.tree = None
        if self.tmp:
            shutil.rmtree(self.tmp, ignore_errors=True)
            self.tmp = ""


def git(*args: str) -> str:
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout.strip()


def say(message: str) -> None:
    print(f"ship-gates: {message}", file=sys.stderr, flush=True)


def show(output: str, limit: int = 40) -> None:
    kept = output.rstrip().splitlines()
    if len(kept) > limit:
        print(f"  ... {len(kept) - limit} lines above left out", file=sys.stderr)
    for line in kept[-limit:]:
        print(f"  {line}", file=sys.stderr)
    sys.stderr.flush()


def by_hand(job: Job) -> str:
    """How a person runs it again, from the repository root."""
    if job.test:
        return run_tests.by_hand(job.file)
    return " ".join(job.base_argv or job.argv)


def verdict(job: Job, output: str, repo: pathlib.Path, base: Base, runner: Runner) -> bool:
    """Whether a failure that repeated is the push's own, judged at the merge base; says why."""
    fix = f"fix it and amend (run it with: {by_hand(job)})"
    try:
        if not base.runs(job):
            say(f"{job.name} fails, and the merge base does not run {job.file}, so it is this push's own; {fix}:")
            show(output)
            return True
        tree = None if job.needs and not base.has(job.needs) else base.get()
    except (OSError, subprocess.CalledProcessError) as exc:
        say(f"{job.name} fails, and the merge base could not be read to tell whether it is this push's "
            f"({getattr(exc, 'stderr', '') or exc}); {fix}, or run the gate again:")
        show(output)
        return True
    argv, stdin = job.argv, job.stdin
    if job.base_argv and job.argv[-1] not in base.text(job.file):
        argv, stdin = job.base_argv, ""
    code, base_output = (0, "") if tree is None else runner.run(argv, tree, stdin, job.quiet)
    if code == 0:
        say(f"{job.name} fails, and passes at the merge base: {fix}:")
        show(output)
        return True
    if not job.test:
        new = lines(output, repo) - lines(base_output, tree)
        if new:
            say(f"{job.name} fails on what its run at the merge base does not print: {fix}:")
            show("\n".join(new.elements()))
            return True
    say(f"warning: {job.name} fails at the merge base too (scripts (test) is red on it, or it fails only on "
        "this machine); this push adds no failure to it:")
    show(output, 10)
    return False


def timed(runner: Runner, job: Job, repo: pathlib.Path) -> tuple[int, str, float]:
    started = time.monotonic()
    return (*runner.run(job.argv, repo, job.stdin, job.quiet), time.monotonic() - started)


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--no-tests", action="store_true", help="the static checks only")
    parser.add_argument("--timeout", type=float, default=900, help="the longest one command may run")
    parser.add_argument("--jobs", type=int, default=JOBS)
    parser.add_argument("base")
    args = parser.parse_args(argv)
    repo = pathlib.Path.cwd()
    paths = sys.stdin.read().split()
    try:
        tracked = set(git("ls-files", "-z").split("\0")) - {""}
        todo, slow = plan(paths, tracked, repo, not args.no_tests)
    except (OSError, subprocess.CalledProcessError) as exc:
        say(f"scripts.yml's checks could not start: {exc}")
        return 2
    for test in slow:
        say(f"skipped {test}, one of the slowest script tests (about {run_tests.SLOWEST[test]} s in CI, which runs "
            f"it after the push); run it by hand: {run_tests.by_hand(test)}")
    tests = sum(job.test for job in todo)
    say(f"running {len(todo) - tests} of scripts.yml's static checks and {tests} script tests this push can break")

    runner, base = Runner(args.timeout, clean_env()), Base(args.base)

    def stop(signum, _frame):
        runner.stop()
        base.close()
        os._exit(128 + signum)

    for sig in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP):
        signal.signal(sig, stop)
    started = time.monotonic()
    try:
        with concurrent.futures.ThreadPoolExecutor(max(1, args.jobs)) as pool:
            ran = {job.name: pool.submit(timed, runner, job, repo) for job in todo}
            results = {name: future.result() for name, future in ran.items()}
        refused = False
        for job in todo:
            code, output, _ = results[job.name]
            if code == 0:
                continue
            again, again_output = runner.run(job.argv, repo, job.stdin, job.quiet)
            if again == 0:
                say(f"warning: {job.name} failed, then passed when run again alone: not this push's failure, "
                    "but look at it:")
                show(output, 10)
                continue
            refused |= verdict(job, again_output, repo, base, runner)
    finally:
        base.close()
    if refused:
        return 1
    slowest = sorted(results.items(), key=lambda item: -item[1][2])[:3]
    say(f"scripts.yml's checks and script tests passed in {time.monotonic() - started:.0f}s"
        + "".join(f"; {name} took {seconds:.0f}s" for name, (_, _, seconds) in slowest if seconds >= 10))
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
