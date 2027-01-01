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
"""test-under-load.py — run tests on a starved CPU, and name each one that fails.

A test that waits 50 ms for something the server does in 1 ms passes on an idle
machine and fails on one that leaves its process no CPU for 300 ms, as a ship
gate's host at load 80 does. This runs each test process in a cgroup of its own,
capped at 30% of one CPU (cpu.max, the method of w5/226): the process runs for a
moment and then stalls for most of each period. Each process draws its own
period, 200 to 400 ms. A test starts while its process runs, so with one period
for all, whatever it times to a multiple of that period also ends while the
process runs, and never meets a stall (w6/441). Only the test binary is starved:
go test compiles, links and vets each package once, at full speed, and this runs
the binaries as go test would; the services the tests use keep their speed too.

One run proves little (a test failing 13% of the time passes two runs three
times in four), so each package runs again and again, until each has its 20 runs
or a time budget ends. No pass waits for its slowest package: a free slot takes
the package with the fewest runs, --parts splits a long one, and a slot with
nothing else left runs one beside itself (w6/442). Each test's runs and failures
are counted, and each failure's output is kept.

  test-under-load.py exec [--quota PCT] [--period-ms MS|LOW-HIGH] [--] CMD...
      CMD in a cgroup of its own; exits as CMD did. As go test's -exec it
      chains another -exec program by naming it first (-exec "... -- testdb").
  test-under-load.py run --suite NAME --out DIR [--minutes M] [--max-passes N] [--jobs N]
                         [--parts "PKG=N ..."] -- go test ARGS...
      the packages' test binaries, --jobs at once (go test's -p), each under exec
      (an -exec in ARGS, such as testdb, runs inside it), counted per top-level test
  test-under-load.py run --suite NAME --out DIR [...] -- node --test ARGS... FILES...
      the same for Node's tests, a file at a time; FILES may be a pattern (test/**/*.test.ts)
  test-under-load.py run --suite NAME --out DIR [...] -- CMD...
      any other command, all of it under exec, counted as one test; --plain runs
      either with no cgroup, counted the same (scripts/run-at-date.sh)
  test-under-load.py scripts --out DIR [--minutes M] [--max-passes N] [--jobs N] [--shard K/N] [FILTER...]
      the tests scripts/run_tests.py runs (its --shard), each file under exec. One
      that runs beside itself has a copy of the checkout for each run
  test-under-load.py plan [--suites LIST] [--packages P] [--dates JSON] [--clock-suites JSON] [--schedule]
      the jobs test-under-load.yml runs, as GITHUB_OUTPUT lines: every suite at
      every date on the weekly schedule, else the ones dispatched
  test-under-load.py revert COMMIT[:PATH]...
      undo each commit's change outside .pm/ (or to PATH alone) in the working
      tree, newest first, so a run shows whether a test fails without its fix
  test-under-load.py report [--min-runs 20] [--summary FILE] [--issue FILE] [--warn TEXT] RESULT.json|DIR...
      what failed, how often and its output, and what ran fewer than 20 times;
      exit 1 when a test failed; --issue also writes the weekly issue's body

A run writes DIR/SUITE.json and keeps each failure's output under DIR/SUITE/.
The tests test-under-load.skip lists for the suite are left out, each with why.
It needs Linux with cgroup v2 and its cpu controller, as root or with
passwordless sudo, as a hosted runner has: cgroup files belong to root, and
moving a process between cgroups takes write access to their common ancestor.
.github/workflows/test-under-load.yml runs it (w6/m1172).
"""

from __future__ import annotations

import argparse
import collections
import concurrent.futures
import contextlib
import ctypes
import datetime
import glob
import json
import os
import pathlib
import random
import re
import shlex
import shutil
import signal
import subprocess
import sys
import tempfile
import threading
import time

HERE = pathlib.Path(__file__).resolve().parent
SELF = pathlib.Path(__file__).resolve()
SKIP_FILE = HERE / "test-under-load.skip"
NODE_REPORTER = HERE / "lib" / "node-test-events.mjs"  # node --test's results as go test -json's events
# Every run's cgroup goes under this one. TEST_UNDER_LOAD_CGROUP moves it, and `off` runs the
# command with no cgroup at all: the self-test's seams, never set in CI.
CGROUP_ENV = "TEST_UNDER_LOAD_CGROUP"
CGROUP = pathlib.Path(os.environ.get(CGROUP_ENV, "/sys/fs/cgroup/test-under-load"))
SUDO = [] if os.geteuid() == 0 else ["sudo", "-n"]  # -n: fail rather than ask for a password
# exec appends one JSON line per process here: how long it ran and how often the cgroup held it back.
STATS_ENV = "TEST_UNDER_LOAD_STATS"
FORWARDED = (signal.SIGINT, signal.SIGTERM, signal.SIGQUIT, signal.SIGHUP)
OUTPUT_LINES = 2000  # a failure keeps its last lines
SUMMARY_LINES = 60  # of which the report shows these
SUMMARY_FAILURES = 40  # failures shown with their output; the rest are counted
LONGEST = 100  # Go tests whose longest run the results name
SUMMARY_FEW = 50  # tests below the runs wanted listed one by one; more, by package

# Make the run's cgroup and move the stopped process into it. The parent gets the cpu
# controller first: a cgroup enables for its children only what its own parent enabled.
SETUP = r"""
base=$1 dir=$2 max=$3
shift 3
mkdir -p "$base"
parent=$(dirname "$base")
grep -qsw cpu "$parent/cgroup.subtree_control" || echo +cpu >"$parent/cgroup.subtree_control"
grep -qsw cpu "$base/cgroup.subtree_control" || echo +cpu >"$base/cgroup.subtree_control"
mkdir "$dir"
echo "$max" >"$dir/cpu.max"
for pid; do echo "$pid"; done >"$dir/cgroup.procs"
"""

# Remove it once the command has ended, ending what it left running first.
TEARDOWN = r"""
dir=$1
[ -d "$dir" ] || exit 0
if [ -n "$(cat "$dir/cgroup.procs")" ] && [ -e "$dir/cgroup.kill" ]; then echo 1 >"$dir/cgroup.kill"; fi
for _ in 1 2 3 4 5 6 7 8 9 10 11 12 13 14 15 16 17 18 19 20; do
  rmdir "$dir" 2>/dev/null && exit 0
  sleep 0.1
done
echo "test-under-load: $dir still holds a process" >&2
exit 1
"""


def as_root(script: str, *args) -> None:
    """Run a sh script as root: directly when this is root, else through sudo."""
    subprocess.run([*SUDO, "sh", "-ec", script, "sh", *map(str, args)], check=True,
                   stdin=subprocess.DEVNULL, stdout=subprocess.DEVNULL)


def cgroup_problem() -> str | None:
    """Why this machine cannot starve a process, or None."""
    controllers = pathlib.Path("/sys/fs/cgroup/cgroup.controllers")
    if not controllers.exists():
        return "needs Linux with cgroup v2 mounted at /sys/fs/cgroup"
    if "cpu" not in controllers.read_text().split():
        return "the cgroup v2 cpu controller is not available"
    return None


def cpu_stat(directory: pathlib.Path) -> dict[str, int]:
    try:
        text = (directory / "cpu.stat").read_text()
    except OSError:
        return {}
    return {name: int(value) for name, value in (line.split() for line in text.splitlines() if line.strip())}


def stopped_fork() -> int:
    """fork, with the child stopped before it does anything; returns 0 in the child once continued."""
    pid = os.fork()
    if pid == 0:
        os.kill(os.getpid(), signal.SIGSTOP)
        return 0
    os.waitpid(pid, os.WUNTRACED)
    return pid


def burn() -> None:
    """A busy loop that holds none of the command's files (go test reads its output to EOF) and dies with
    its parent."""
    for sig in FORWARDED:
        signal.signal(sig, signal.SIG_DFL)
    null = os.open(os.devnull, os.O_RDWR)
    for fd in (0, 1, 2):
        os.dup2(null, fd)
    os.closerange(3, os.sysconf("SC_OPEN_MAX"))
    try:
        ctypes.CDLL(None).prctl(1, signal.SIGKILL)  # PR_SET_PDEATHSIG
    except (OSError, AttributeError):
        pass
    if os.getppid() == 1:
        os._exit(0)
    while True:
        pass


def share_cpus(pid: int, busy: list[int], slot: int | None = None) -> None:
    """Give the stopped process pid one CPU per busy loop, and each loop a CPU of its own among them.

    Slots take the CPUs by turns. Drawn at random, five of twelve met on one CPU, where none of them
    could use its quota up: no process stalled in 6 of its periods in 10, it only ran slowly (w6/442)."""
    if not busy or not hasattr(os, "sched_setaffinity"):  # macOS, where the self-test runs this
        return
    allowed = sorted(os.sched_getaffinity(0))
    first = random.randrange(len(allowed)) if slot is None else slot
    cpus = [allowed[(first + i) % len(allowed)] for i in range(min(len(busy), len(allowed)))]
    os.sched_setaffinity(pid, cpus)
    for i, burner in enumerate(busy):
        os.sched_setaffinity(burner, {cpus[i % len(cpus)]})
        os.sched_setscheduler(burner, os.SCHED_IDLE, os.sched_param(0))


def execute(quota: float, periods: tuple[int, int], command: list[str], burners: int = 1,
            slot: int | None = None) -> int:
    """Run command in a cgroup of its own at quota percent of one CPU, beside burners busy loops,
    and return its exit status. Its period is drawn from periods, in milliseconds.

    The busy loops keep the cgroup out of quota, so every thread of the command waits most of each
    period as on a loaded host, however little CPU it wants: alone, a test that sleeps and answers
    is rarely throttled (w5/226 ran two beside each test). The command gets as many CPUs as there
    are loops, one loop on each: the kernel throttles a cgroup CPU by CPU, and a thread that woke on
    a CPU without a loop ran on through up to half of the stalled time (w6/441). The loops are
    SCHED_IDLE, so they take only the quota the command leaves."""
    if os.environ.get(CGROUP_ENV) == "off":
        return exit_status(subprocess.run(command).returncode)
    limit = cpu_max(quota, random.randint(*periods))
    child: list[int] = []

    def forward(number, _frame):
        if child:
            try:
                os.kill(child[0], number)
            except ProcessLookupError:
                pass

    # Installed before the fork, so a signal never leaves the child stopped and alone.
    for sig in FORWARDED:
        signal.signal(sig, forward)
    # Each child stops itself first, so not one instruction of the command runs outside the cgroup.
    pid = stopped_fork()
    if pid == 0:
        if burners:
            # Go counts the CPUs the process may use, and on one runs goroutines one after another, as on no
            # host: five requests sent at once never met (w6/442).
            os.environ.setdefault("GOMAXPROCS", str(os.cpu_count() or 1))
        try:
            os.execvp(command[0], command)
        except OSError as exc:
            print(f"test-under-load: cannot run {command[0]}: {exc}", file=sys.stderr)
        os._exit(127)
    child.append(pid)
    busy = []
    for _ in range(burners):
        burner = stopped_fork()
        if burner == 0:
            burn()
        busy.append(burner)
    directory = CGROUP / f"run-{pid}-{time.time_ns()}"
    started = time.monotonic()
    try:
        share_cpus(pid, busy, slot)
        as_root(SETUP, CGROUP, directory, limit, pid, *busy)
    except (OSError, subprocess.CalledProcessError) as exc:
        for stray in (pid, *busy):
            os.kill(stray, signal.SIGKILL)
            os.waitpid(stray, 0)
        print(f"test-under-load: cannot put {command[0]} in {directory}: {exc}", file=sys.stderr)
        return 125
    for each in (*busy, pid):
        os.kill(each, signal.SIGCONT)
    _, status = os.waitpid(pid, 0)
    wall = time.monotonic() - started
    stat = cpu_stat(directory)
    for burner in busy:
        os.kill(burner, signal.SIGKILL)
        os.waitpid(burner, 0)
    try:
        as_root(TEARDOWN, directory)
    except (OSError, subprocess.CalledProcessError) as exc:
        print(f"test-under-load: could not remove {directory}: {exc}", file=sys.stderr)
    if os.environ.get(STATS_ENV) and stat:
        line = {"command": command[0], "wall_s": round(wall, 3), "usage_us": stat.get("usage_usec", 0),
                "periods": stat.get("nr_periods", 0), "throttled": stat.get("nr_throttled", 0),
                "throttled_us": stat.get("throttled_usec", 0), "cpu_max": limit, "burners": burners,
                "cgroup": str(directory)}
        with open(os.environ[STATS_ENV], "a", encoding="utf-8") as out:
            out.write(json.dumps(line) + "\n")
    return exit_status(os.waitstatus_to_exitcode(status))


def exit_status(code: int) -> int:
    """A process's exit code as a shell reports it: 128+N for one killed by signal N."""
    return 128 - code if code < 0 else code


def skip_list(path: pathlib.Path, suite: str) -> list[str]:
    """The test names path leaves out of suite: lines `SUITE TEST REASON`, # comments."""
    names = []
    for number, line in enumerate(path.read_text().splitlines(), 1):
        if not line.strip() or line.lstrip().startswith("#"):
            continue
        fields = line.split(None, 2)
        if len(fields) < 3:
            raise ValueError(f"{path}:{number}: want SUITE TEST REASON, the reason why the test is left out")
        if "/" in fields[1] and not fields[1].startswith("scripts/"):
            raise ValueError(f"{path}:{number}: {fields[1]} is a subtest: name the top-level test")
        if fields[0] == suite:
            names.append(fields[1])
    return names


def flag(args: list[str], name: str) -> tuple[int, str | None]:
    """Where go test flag -name is in args and its value: (-1, None) when absent."""
    for i, arg in enumerate(args):
        for spelling in (f"-{name}", f"--{name}"):
            if arg == spelling and i + 1 < len(args):
                return i, args[i + 1]
            if arg.startswith(spelling + "="):
                return i, arg.split("=", 1)[1]
    return -1, None


def without(args: list[str], name: str) -> list[str]:
    i, _ = flag(args, name)
    if i < 0:
        return args
    width = 1 if "=" in args[i] else 2
    return args[:i] + args[i + width:]


def go_command(command: list[str], capture: list[str], skipped: list[str]) -> list[str]:
    """command (`go test ...`) with -json, each test binary handed to capture instead of run.

    An -exec already in command is left out: it goes before the binary when it runs."""
    args = command[2:]
    _, skip = flag(args, "skip")
    for name in ("exec", "skip", "json"):
        args = without(args, name)
    patterns = [skip] if skip else []
    if skipped:
        patterns.append("^(" + "|".join(re.escape(name) for name in skipped) + ")$")
    extra = ["-json", "-exec", " ".join(shlex.quote(part) for part in capture)]
    if flag(args, "count")[0] < 0:
        extra.append("-count=1")
    if flag(args, "timeout")[0] < 0:
        extra.append("-timeout=60m")  # a starved package runs three times as long
    if patterns:
        extra += ["-skip", "|".join(patterns)]
    return command[:2] + extra + args


def capture(directory: str, command: list[str]) -> int:
    """go test's -exec: keep the test binary, and how go test runs it, instead of running it."""
    kept = pathlib.Path(tempfile.mkdtemp(dir=directory))
    binary = kept / pathlib.Path(command[0]).name
    try:
        os.link(command[0], binary)
    except OSError:  # go test's work directory is on another file system
        shutil.copy2(command[0], binary)
    package = subprocess.run(["go", "list", "."], capture_output=True, text=True, check=True).stdout.strip()
    (kept / "run.json").write_text(json.dumps({"package": package, "command": [str(binary), *command[1:]],
                                               "cwd": os.getcwd(), "env": dict(os.environ)}))
    return 0


def package_parts(text: str) -> dict[str, int]:
    """--parts: "PKG=N ...", PKG the end of an import path."""
    parts = {}
    for field in text.split():
        name, _, count = field.rpartition("=")
        if not name or not count.isdigit() or int(count) < 1:
            raise argparse.ArgumentTypeError(f"{field} is not PKG=N")
        parts[name] = int(count)
    return parts


def split(binary: dict, count: int) -> list[list[str]]:
    """The command line of each of count parts of a kept test binary, by turns over the tests it lists."""
    command = binary["command"]
    if count == 1 or flag(command, "test.run")[0] > 0:
        return [command]
    listed = subprocess.run([command[0], "-test.list=."], cwd=binary["cwd"], env=binary["env"], capture_output=True,
                            text=True, check=True).stdout
    tests = re.findall(r"(?m)^(?:Test|Example|Fuzz)\w*$", listed)
    return [[*command, f"-test.run=^({'|'.join(tests[i::count])})$"] for i in range(min(count, len(tests)))] or [command]


class Unit:
    """What a slot runs: a package's test binary, a part of a long one, a script test, or a command."""

    def __init__(self, name: str, run, expected: float = 0.0):
        self.name = name
        self.run = run  # run(number, copy, slot, deadline) says whether it ran to its end
        self.expected = expected  # seconds, until a run has shown them
        self.seconds: list[float] = []  # of each run that ended
        self.copies: set[int] = set()  # the ones running now

    def started(self) -> int:
        return len(self.seconds) + len(self.copies)

    def takes(self) -> float:
        return max(self.seconds, default=self.expected)


class Tally:
    """Runs and failures per test across passes, each failure's output in a file of its own."""

    def __init__(self, suite: str, out: pathlib.Path, command: list[str], limit: str | None):
        self.suite, self.out = suite, out
        self.dir = out / suite
        self.dir.mkdir(parents=True, exist_ok=True)
        self.tests: dict[str, dict[str, int]] = {}
        self.failures: list[dict] = []
        self.longest: dict[str, float] = {}  # seconds of each Go test's longest run
        self.lock = threading.Lock()  # script tests finish on several threads
        self.meta = {"suite": suite, "command": command, "cpu_max": limit,
                     "started": datetime.datetime.now(datetime.timezone.utc).isoformat(timespec="seconds"),
                     "passes": 0, "seconds": 0.0, "units": {}}

    def count(self, test: str, outcome: str, output: list[str], pass_number: int) -> None:
        with self.lock:
            entry = self.tests.setdefault(test, {"runs": 0, "fails": 0, "skips": 0})
            if outcome == "skip":
                entry["skips"] += 1
                return
            entry["runs"] += 1
            if outcome != "fail":
                return
            entry["fails"] += 1
            name = re.sub(r"[^\w.-]+", "_", test)[-120:]
            path = self.dir / f"{len(self.failures) + 1:04d}-pass{pass_number}-{name}.txt"
            path.write_text("".join(output[-OUTPUT_LINES:]), encoding="utf-8", errors="replace")
            self.failures.append({"test": test, "pass": pass_number, "output": str(path.relative_to(self.out))})

    def env(self) -> dict:
        """The environment a run's processes get: exec records each one's throttling for this tally."""
        return dict(os.environ, **{STATS_ENV: str(self.dir / "throttle.jsonl")})

    def save(self) -> pathlib.Path:
        path = self.out / f"{self.suite}.json"
        with self.lock:
            # What a long part holds: a test alone longer than its share cannot be split.
            longest = dict(sorted(self.longest.items(), key=lambda item: -item[1])[:LONGEST])
            data = dict(self.meta, longest=longest, tests=dict(sorted(self.tests.items())), failures=list(self.failures))
        stats = self.dir / "throttle.jsonl"
        if stats.exists():
            lines = [json.loads(line) for line in stats.read_text().splitlines() if line.strip()]
            periods = sum(line["periods"] for line in lines)
            data["throttle"] = {"processes": len(lines), "periods": periods,
                                "throttled": sum(line["throttled"] for line in lines),
                                "usage_s": round(sum(line["usage_us"] for line in lines) / 1e6, 1),
                                "wall_s": round(sum(line["wall_s"] for line in lines), 1)}
        tmp = path.with_suffix(".json.tmp")
        tmp.write_text(json.dumps(data, indent=1) + "\n")
        tmp.replace(path)
        return path


def read_go_events(stream, tally: Tally, pass_number: int, log, cut: threading.Event, subtests: bool = True) -> None:
    """Count go test -json events: each top-level test's pass, fail or skip, with its output.

    Go names a subtest PARENT/NAME. Without subtests a / is part of a top-level test's own name.
    Once the budget has cut the pass, a failure is the cut's doing and gets no verdict."""
    buffers: dict[tuple[str, str], collections.deque] = {}
    package_output: dict[str, collections.deque] = {}
    failed_packages: set[str] = set()

    def lines(name: str) -> collections.deque:
        return package_output.setdefault(name, collections.deque(maxlen=OUTPUT_LINES))

    for raw in stream:
        try:
            event = json.loads(raw)
        except ValueError:
            log.write(raw)
            continue
        if not isinstance(event, dict):
            continue
        action = event.get("Action", "")
        package = event.get("Package") or event.get("ImportPath") or ""
        test = event.get("Test") or ""
        output = event.get("Output") or ""
        if not test:  # the package's own lines, a build's included
            lines(package).append(output)
            if action == "fail" and package not in failed_packages and not cut.is_set():
                # A build failure, a panic outside any test, a TestMain's own failure or a timeout.
                build = event.get("FailedBuild")
                text = (list(lines(build)) if build and build != package else []) + list(lines(package))
                tally.count(f"{package} (package)", "fail", text, pass_number)
            continue
        top = test.split("/", 1)[0] if subtests else test
        key = (package, top)
        if action == "run" and test == top:
            buffers[key] = collections.deque(maxlen=OUTPUT_LINES)
        if output:
            buffers.setdefault(key, collections.deque(maxlen=OUTPUT_LINES)).append(output)
        if test == top and action in ("pass", "fail", "skip"):
            text = list(buffers.pop(key, ()))
            if action == "fail":
                failed_packages.add(package)
                if cut.is_set():
                    continue
            name = f"{package} {top}"
            tally.count(name, action, text, pass_number)
            with tally.lock:
                tally.longest[name] = max(tally.longest.get(name, 0), event.get("Elapsed") or 0)


@contextlib.contextmanager
def bounded(command: list[str], deadline: float, **popen):
    """Run command in a session of its own, ended at the deadline: SIGINT first, which go test and exec
    hand on to the test processes, then SIGKILL. Yields the process and an event set before the first
    signal: what ends after it has no verdict."""
    proc = subprocess.Popen(command, stdin=subprocess.DEVNULL, text=True, errors="replace",
                            start_new_session=True, **popen)
    cut = threading.Event()

    def stop() -> None:
        cut.set()
        for sig, grace in ((signal.SIGINT, 60), (signal.SIGKILL, 10)):
            try:
                os.killpg(proc.pid, sig)
            except ProcessLookupError:
                return
            try:
                proc.wait(grace)
                return
            except subprocess.TimeoutExpired:
                continue

    timer = threading.Timer(max(0.0, deadline - time.monotonic()), stop)
    timer.daemon = True
    timer.start()
    try:
        yield proc, cut
    finally:
        timer.cancel()


def run_counted(command: list[str], name: str, tally: Tally, number: int, deadline: float, **popen) -> bool:
    """One run of command as one test, its exit status the verdict; whether it ended before the deadline."""
    with bounded(command, deadline, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, **popen) as (proc, cut):
        output = list(collections.deque(proc.stdout, maxlen=OUTPUT_LINES))
        code = proc.wait()
    if cut.is_set():
        return False
    tally.count(name, "pass" if code == 0 else "fail", output, number)
    return True


def run_go(command: list[str], tally: Tally, number: int, deadline: float, **popen) -> bool:
    """One run of a command that prints go test -json events; whether it ended before the deadline."""
    with open(tally.dir / "go.log", "a", encoding="utf-8", errors="replace") as log:
        with bounded(command, deadline, stdout=subprocess.PIPE, stderr=log, **popen) as (proc, cut):
            read_go_events(proc.stdout, tally, number, log, cut)
            proc.wait()
    return not cut.is_set()


def run_node(command: list[str], file: str, tally: Tally, number: int, deadline: float) -> bool:
    """One run of a Node test file with NODE_REPORTER; whether it ended before the deadline."""
    def events(proc):
        for line in proc.stdout:
            yield line if line.startswith('{"Action":') else json.dumps(
                {"Action": "output", "Package": file, "Output": line})
        if proc.wait():  # counted when no test of the file failed: it died between tests, or never started
            yield json.dumps({"Action": "fail", "Package": file})

    with bounded(command, deadline, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, env=tally.env()) as (proc, cut):
        read_go_events(events(proc), tally, number, sys.stderr, cut, subtests=False)
    return not cut.is_set()


def run_units(tally: Tally, units: list[Unit], jobs: int, minutes: float, max_runs: int) -> None:
    """Keep jobs slots busy until every unit has max_runs runs or the budget ends.

    A free slot takes the unit with the fewest runs, the longest of those first, and one running already
    only when nothing else is left to start. One whose longest run would not fit in the time left is not
    started again."""
    start = time.monotonic()
    deadline = start + minutes * 60
    changed = threading.Condition()
    saved = [start]

    def record(now: float) -> None:
        tally.meta["passes"] = min(len(unit.seconds) for unit in units)
        tally.meta["seconds"] = round(now - start, 1)
        tally.meta["units"] = {unit.name: [round(s, 1) for s in unit.seconds] for unit in units}

    def keep_busy(slot: int) -> None:
        while True:
            with changed:
                while True:
                    left = deadline - time.monotonic()
                    ready = [unit for unit in units if unit.started() < max_runs and unit.takes() < left]
                    if ready:
                        break
                    if not any(unit.copies for unit in units):
                        return
                    changed.wait()
                unit = min(ready, key=lambda unit: (bool(unit.copies), unit.started(), -unit.takes()))
                number = unit.started() + 1
                copy = min(set(range(len(unit.copies) + 1)) - unit.copies)
                unit.copies.add(copy)
            began, whole = time.monotonic(), False
            try:
                whole = unit.run(number, copy, slot, deadline)
            finally:
                with changed:
                    now = time.monotonic()
                    unit.copies.remove(copy)
                    if whole:
                        unit.seconds.append(now - began)
                    record(now)
                    if now - saved[0] > 30:  # what a job that is ended early leaves
                        saved[0] = now
                        tally.save()
                    changed.notify_all()

    with concurrent.futures.ThreadPoolExecutor(jobs) as pool:
        for future in [pool.submit(keep_busy, slot) for slot in range(jobs)]:
            future.result()
    tally.save()


def exec_prefix(args, slot: int) -> list[str]:
    if getattr(args, "plain", False):
        return []
    return [sys.executable, "-B", str(SELF), "exec", "--quota", str(args.quota),
            "--period-ms", "%d-%d" % args.period_ms, "--burners", str(args.burners), "--slot", str(slot), "--"]


def cpu_max(quota: float, period_ms: int) -> str:
    """cgroup v2 cpu.max for quota percent of one CPU: microseconds per period, and the period."""
    period = period_ms * 1000
    return f"{max(1000, round(period * quota / 100))} {period}"


def cpu_max_range(quota: float, periods: tuple[int, int]) -> str:
    """The cpu.max of the shortest and the longest period, for the results."""
    return " to ".join(dict.fromkeys(cpu_max(quota, period) for period in periods))


def period_range(text: str) -> tuple[int, int]:
    """--period-ms: one period, or LOW-HIGH for one drawn for each process."""
    match = re.fullmatch(r"(\d+)(?:-(\d+))?", text)
    low, high = (int(match[1]), int(match[2] or match[1])) if match else (0, 0)
    if not 1 <= low <= high <= 1000:  # the kernel's own bounds
        raise argparse.ArgumentTypeError(f"{text} is no period of 1 to 1000 ms, nor a range LOW-HIGH of them")
    return low, high


def share(text: str) -> tuple[int, int]:
    """--shard K/N."""
    match = re.fullmatch(r"([1-9]\d*)/([1-9]\d*)", text)
    if not match or int(match[1]) > int(match[2]):
        raise argparse.ArgumentTypeError(f"{text} is not K/N with 1 <= K <= N")
    return int(match[1]), int(match[2])


def after_dashes(command: list[str]) -> list[str]:
    return command[1:] if command[:1] == ["--"] else command


def go_units(args, command: list[str], skipped: list[str], tally: Tally, scratch: pathlib.Path) -> list[Unit]:
    """A unit for each package go test ARGS tests, or for each part of one."""
    kept = scratch / "binaries"
    kept.mkdir()
    build = go_command(command, [sys.executable, "-B", str(SELF), "capture", str(kept), "--"], skipped)
    print(f"test-under-load: {shlex.join(build)}", flush=True)
    # A package that does not build is a failure like any other; its events say so.
    run_go(build, tally, 1, time.monotonic() + 3600, env=tally.env())
    subprocess.run(["go", "build", "-o", str(scratch / "test2json"), "cmd/test2json"], check=True)
    test2json = [str(scratch / "test2json"), "-t", "-p"]
    chained = shlex.split(flag(command, "exec")[1] or "")
    units = []
    binaries = [json.loads(path.read_text()) for path in kept.glob("*/run.json")]
    for binary in sorted(binaries, key=lambda binary: binary["package"]):
        package = binary["package"]
        count = next((n for name, n in args.parts.items() if f"/{package}".endswith(f"/{name}")), 1)
        parts = split(binary, count)
        for i, part in enumerate(parts, 1):
            def run(number, _copy, slot, deadline, part=part, binary=binary):
                return run_go([*test2json, binary["package"], *exec_prefix(args, slot), *chained, *part],
                              tally, number, deadline, cwd=binary["cwd"], env=binary["env"])

            units.append(Unit(package + (f" part {i} of {len(parts)}" if len(parts) > 1 else ""), run))
    return units


def node_units(args, command: list[str], tally: Tally) -> list[Unit]:
    """A unit for each file node --test ARGS tests: what in ARGS names a file, or is a pattern of some."""
    files = sorted({file for arg in command[2:] for file in glob.glob(arg, recursive=True)})
    flags = [arg for arg in command[2:] if not glob.glob(arg, recursive=True)]
    if not files:
        raise ValueError(f"no file here to test in {shlex.join(command)}")
    # A file that never ends would only use the budget up, and no one would read its name. A timeout in ARGS wins.
    node = [*command[:2], "--test-timeout=1800000", f"--test-reporter={NODE_REPORTER}", *flags]
    return [Unit(file, lambda number, _copy, slot, deadline, file=file: run_node(
        [*exec_prefix(args, slot), *node, file], file, tally, number, deadline)) for file in files]


def run_command(args) -> int:
    command = after_dashes(args.command)
    if not command:
        print("test-under-load: run needs a command after --", file=sys.stderr)
        return 2
    go, node = command[:2] == ["go", "test"], command[:2] == ["node", "--test"]
    # backend-integration-2's entries are backend-integration's: one list for every shard.
    skipped = skip_list(pathlib.Path(args.skip_file), re.sub(r"-[0-9]+$", "", args.suite))
    if skipped and not go:
        print(f"test-under-load: {args.skip_file} names tests of {args.suite}, which is not go test", file=sys.stderr)
        return 2
    tally = Tally(args.suite, pathlib.Path(args.out), command,
                  None if args.plain else cpu_max_range(args.quota, args.period_ms))
    with tempfile.TemporaryDirectory(prefix="test-under-load-") as scratch:
        if go:
            units = go_units(args, command, skipped, tally, pathlib.Path(scratch))
        elif node:
            units = node_units(args, command, tally)
        else:
            name = shlex.join(command)
            units = [Unit(name, lambda number, _copy, slot, deadline: run_counted(
                exec_prefix(args, slot) + command, name, tally, number, deadline, env=tally.env()))]
        jobs = args.jobs or (int(flag(command, "p")[1] or os.cpu_count() or 1) if go or node else 1)
        if units:
            run_units(tally, units, jobs, args.minutes, args.max_passes)
    print(f"test-under-load: {tally.meta['passes']} to {max((len(u.seconds) for u in units), default=0)} runs of "
          f"{len(units)} units in {tally.meta['seconds']}s; wrote {tally.save()}", flush=True)
    return 0


def run_scripts(args) -> int:
    import run_tests  # scripts/ is this file's directory, first on sys.path; the self-test loads it by path
    repo = HERE.parent
    tracked = subprocess.run(["git", "-C", str(repo), "ls-files", "-z"], capture_output=True, text=True,
                             check=True).stdout.split("\0")
    skipped = set(skip_list(pathlib.Path(args.skip_file), "scripts"))
    index, count = args.shard
    tests = [t for t in run_tests.shard(run_tests.selected(tracked), index, count)
             if t not in skipped and (not args.filters or any(f in t for f in args.filters))]
    if not tests:
        print("test-under-load: no script test to run", file=sys.stderr)
        return 2
    tally = Tally("scripts" if count == 1 else f"scripts-{index}", pathlib.Path(args.out),
                  ["scripts/run_tests.py", *args.filters],
                  cpu_max_range(args.quota, args.period_ms))
    env = tally.env()
    env.pop("GITHUB_ACTIONS", None)  # each test's own output, not an Actions log group
    copying = threading.Lock()

    with tempfile.TemporaryDirectory(prefix="test-under-load-") as scratch:
        def checkout(copy: int) -> pathlib.Path:
            """Where a test's copy'th run at once runs: tests keep to files of their own, but not from themselves."""
            if copy == 0:
                return repo
            path = pathlib.Path(scratch) / f"checkout-{copy}"
            with copying:
                if not path.exists():
                    subprocess.run(["cp", "-a", str(repo), str(path)], check=True)
            return path

        # A script test is mostly one busy process, so its known seconds stretch by the quota.
        units = [Unit(test, lambda number, copy, slot, deadline, test=test: run_counted(
                          exec_prefix(args, slot) + run_tests.command(test), test, tally, number, deadline,
                          cwd=checkout(copy), env=env),
                      run_tests.SLOWEST.get(test, run_tests.SECONDS) * 100 / args.quota) for test in tests]
        run_units(tally, units, args.jobs, args.minutes, args.max_passes)
    print(f"test-under-load: {len(tests)} script tests, {tally.meta['passes']} to "
          f"{max(len(unit.seconds) for unit in units)} runs each; wrote {tally.save()}", flush=True)
    return 0


LOAD_SUITES = {"backend-unit": ["backend-unit"],
               "backend-integration": [f"backend-integration-{n}" for n in (1, 2, 3)],
               "operator": ["operator"], "driver": ["driver"], "scripts": ["scripts-1", "scripts-2"]}
CLOCK_DATES = ["+60d", "2027-01-31T23:50:00Z", "2028-02-29T12:00:00Z"]
CLOCK_SUITES = ["backend-unit", "backend-integration-1", "backend-integration-2", "backend-integration-3",
                "operator", "cli"]


def plan(args) -> int:
    """The load suites, the clock dates and suites, and whether one flake's packages run alone."""
    names = [] if args.packages else [n.strip() for n in (args.suites or "").split(",") if n.strip()]
    if args.schedule:
        names = [*LOAD_SUITES, "clock"]
    jobs = [job for suite in LOAD_SUITES.values() for job in suite]
    unknown = [n for n in names if n not in [*LOAD_SUITES, *jobs, "clock"]]
    if unknown:
        print(f"test-under-load: no suite {', '.join(unknown)}: {', '.join([*LOAD_SUITES, 'clock'])}", file=sys.stderr)
        return 2
    dates = json.loads(args.dates) if args.dates and not args.schedule else CLOCK_DATES
    clock_suites = json.loads(args.clock_suites) if args.clock_suites and not args.schedule else CLOCK_SUITES
    if not (isinstance(dates, list) and all(isinstance(d, str) for d in dates)
            and isinstance(clock_suites, list) and set(clock_suites) <= set(CLOCK_SUITES)):
        print(f"test-under-load: dates is a JSON list of +Nd or UTC times, clock suites one of {CLOCK_SUITES}",
              file=sys.stderr)
        return 2
    load = [job for name in names if name != "clock" for job in LOAD_SUITES.get(name, [name])]
    clock = "clock" in names and dates and clock_suites
    print(f"load={json.dumps(load)}")
    print(f"dates={json.dumps(dates if clock else [])}")
    print(f"clock_suites={json.dumps(clock_suites if clock else [])}")
    print(f"focus={'true' if args.packages and not args.schedule else 'false'}")
    return 0


def revert(commits: list[str]) -> int:
    """Undo each commit's change outside .pm/ in the working tree, in the order given; COMMIT:PATH
    undoes only its change to PATH, as when the fix is one file of a larger commit."""
    for entry in commits:
        commit, _, path = entry.partition(":")
        if not re.fullmatch(r"[0-9a-f]{7,40}", commit) or path.startswith(("-", "/")) or ".." in path.split("/"):
            print(f"test-under-load: {entry} is no commit id, or COMMIT:PATH", file=sys.stderr)
            return 2
        patch = subprocess.run(["git", "show", "--format=", "--binary", commit, "--", path or ".", ":(exclude).pm"],
                               capture_output=True, check=True).stdout
        if not patch.strip():
            print(f"test-under-load: {entry} changes nothing outside .pm/", file=sys.stderr)
            return 2
        done = subprocess.run(["git", "apply", "-R"], input=patch, capture_output=True)
        if done.returncode:
            print(f"test-under-load: {entry} does not undo cleanly here; name the later commits that touch its"
                  f" files first:\n{done.stderr.decode(errors='replace')}", file=sys.stderr)
            return 1
        print(f"test-under-load: undid {entry}", flush=True)
    return 0


def short(test: str) -> str:
    return test.replace("github.com/bex-co/bex/lego/", "")


def result_files(paths: list[str]) -> list[pathlib.Path]:
    """The result files named, a directory standing for every SUITE.json in it or one level down."""
    files = []
    for name in paths:
        path = pathlib.Path(name)
        files += sorted([*path.glob("*.json"), *path.glob("*/*.json")]) if path.is_dir() else [path]
    return files


def report(args) -> int:
    loaded = [(path, json.loads(path.read_text())) for path in result_files(args.results)]
    if not loaded:
        print(f"test-under-load: no result in {' '.join(args.results)}", file=sys.stderr)
        return 0 if args.warn else 2
    results = [result for _, result in loaded]
    limits = sorted({r["cpu_max"] for r in results if r.get("cpu_max")})
    lines = ["## Tests on a starved CPU or at a later date" if len(limits) < len(results) else "## Tests on a starved CPU", ""]
    if limits:
        lines += [f"A starved suite ran each test process in a cgroup of its own at cpu.max `{', '.join(limits)}` "
                  "(microseconds of CPU per period) beside a busy loop on each CPU it may use, by "
                  "`scripts/test-under-load.py`.", ""]
    lines += ["| suite | runs of each | minutes | tests | failed | fewer than %d runs | only skipped | throttled periods |"
              % args.min_runs, "| --- | --- | --- | --- | --- | --- | --- | --- |"]
    failed, few = [], []
    for path, result in loaded:
        tests = result["tests"]
        bad = sorted((t for t, n in tests.items() if n["fails"]), key=lambda t: (-tests[t]["fails"] / tests[t]["runs"], t))
        # A test that always skips wants a service no suite has: it has no runs to count.
        low = sorted(t for t, n in tests.items() if 0 < n["runs"] < args.min_runs and not n["fails"])
        failed += [(path, result, t) for t in bad]
        few.append((result["suite"], [(t, tests[t]["runs"], tests[t]["skips"]) for t in low]))
        ran = [n["runs"] for n in tests.values() if n["runs"]]
        runs = " to ".join(str(n) for n in sorted({min(ran, default=0), max(ran, default=0)}))
        throttle = result.get("throttle") or {}
        held = f"{throttle['throttled']} of {throttle['periods']}" if throttle.get("periods") else "none recorded"
        lines.append(f"| {result['suite']} | {runs} | {result['seconds'] / 60:.0f} | {len(tests)} | "
                     f"{len(bad)} | {len(low)} | {len(tests) - len(ran)} | {held} |")
    lines.append("")
    table = ["| suite | test | failed | runs | rate |", "| --- | --- | --- | --- | --- |"]
    for _, result, test in failed:
        n = result["tests"][test]
        table.append(f"| {result['suite']} | `{short(test)}` | {n['fails']} | {n['runs']} | "
                     f"{100 * n['fails'] / n['runs']:.0f}% |")
    if failed:
        lines += ["### Failed", "", *table, ""]
        # The first failure of each test; the artifact holds them all.
        for path, result, test in failed[:SUMMARY_FAILURES]:
            failure = next(f for f in result["failures"] if f["test"] == test)
            try:
                tail = (path.parent / failure["output"]).read_text(errors="replace").splitlines()[-SUMMARY_LINES:]
            except OSError:
                tail = ["(output not found)"]
            body = "\n".join(tail).replace("```", "'''")
            lines += [f"<details><summary>{result['suite']} <code>{short(test)}</code>, pass {failure['pass']}"
                      f" ({failure['output']})</summary>", "", "```", body, "```", "", "</details>", ""]
    else:
        lines += ["No test failed.", ""]
    for suite, tests in few:
        if tests:
            lines += [f"<details><summary>{suite}: {len(tests)} tests ran fewer than {args.min_runs} times"
                      "</summary>", ""]
            if len(tests) <= SUMMARY_FEW:
                lines += [f"- `{short(t)}`: {runs} runs" + (f", {skips} skips" if skips else "") for t, runs, skips in tests]
            else:  # by package: thousands of lines tell no one anything
                packages: dict[str, list[int]] = {}
                for t, runs, _ in tests:
                    packages.setdefault(t.split(" ", 1)[0], []).append(runs)  # a Node test's name has spaces
                lines += [f"- `{short(name)}`: {len(runs)} tests, {min(runs)} to {max(runs)} runs"
                          for name, runs in sorted(packages.items())]
            lines += ["", "</details>", ""]
    if args.issue:
        repository = "/".join(os.environ.get(k, "") for k in ("GITHUB_SERVER_URL", "GITHUB_REPOSITORY"))
        link = f"{repository}/actions/runs/{os.environ['GITHUB_RUN_ID']}" if os.environ.get("GITHUB_RUN_ID") else "this run"
        body = ["Tests failed on a starved CPU or at a later date in the weekly run of "
                f"`.github/workflows/test-under-load.yml` ({link}, w6/m1172). Each is a flake or an expired "
                "date waiting for a push to meet it: fix it or file it. Each failure's output is in the run's "
                "job summary and artifacts.", "", *table, "", "This issue closes itself after a run in which no test fails."]
        pathlib.Path(args.issue).write_text("\n".join(body) + "\n")
    text = "\n".join(lines) + "\n"
    if args.summary:
        with open(args.summary, "a", encoding="utf-8") as out:
            out.write(text)
    else:
        sys.stdout.write(text)
    if failed and args.warn:
        print(f"::warning title=test-under-load::{args.warn}", flush=True)
        return 0
    return 1 if failed else 0


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    sub = parser.add_subparsers(dest="mode", required=True)

    def starve(p):
        p.add_argument("--quota", type=float, default=30.0, help="percent of one CPU per period (30)")
        p.add_argument("--period-ms", type=period_range, default="200-400", metavar="MS|LOW-HIGH",
                       help="the cgroup's CPU period, or the range each process draws its own from (200-400)")
        # A second loop, on a CPU of its own, takes half the quota from a test that keeps one CPU busy: every run
        # took twice as long, and no more of the old flakes failed (w6/442).
        p.add_argument("--burners", type=int, default=1,
                       help="busy loops beside each test process, in its cgroup, that keep it out of quota, and the CPUs"
                            " it gets, one each (1; 0 leaves it every CPU)")

    p_exec = sub.add_parser("exec", help="run a command in a starved cgroup of its own")
    starve(p_exec)
    p_exec.add_argument("--slot", type=int, help="which of the commands run at once this is: they share the CPUs evenly")
    p_exec.add_argument("command", nargs=argparse.REMAINDER)
    for name in ("run", "scripts"):
        p = sub.add_parser(name)
        starve(p)
        p.add_argument("--out", required=True, help="directory for SUITE.json and the failures' output")
        p.add_argument("--minutes", type=float, default=45.0, help="time budget (45)")
        p.add_argument("--max-passes", type=int, default=20, help="stop once each package or file ran this often (20)")
        p.add_argument("--skip-file", default=str(SKIP_FILE))
        if name == "run":
            p.add_argument("--suite", required=True, help="the suite's name in reports and the skip list")
            p.add_argument("--plain", action="store_true",
                           help="count and report as usual, with no cgroup (a run at another date)")
            p.add_argument("--jobs", type=int, default=0, help="test binaries at once (go test's -p, or one per CPU)")
            p.add_argument("--parts", type=package_parts, default={}, metavar='"PKG=N ..."',
                           help="run these packages in N parts, each some of the tests, side by side")
            p.add_argument("command", nargs=argparse.REMAINDER)
        else:
            p.add_argument("--jobs", type=int, default=2 * (os.cpu_count() or 1),
                           help="test files at once (2 per CPU: a third would leave them waiting for each other, not"
                                " stalled)")
            p.add_argument("--shard", type=share, default="1/1", metavar="K/N",
                           help="only the Kth of the N shares scripts/run_tests.py makes of the tests")
            p.add_argument("filters", nargs="*", help="only the tests whose path contains one of these")
    p_capture = sub.add_parser("capture", help="go test's -exec while run builds: keep the test binary in DIR")
    p_capture.add_argument("directory")
    p_capture.add_argument("command", nargs=argparse.REMAINDER)
    p_plan = sub.add_parser("plan", help="the jobs a run of test-under-load.yml runs")
    p_plan.add_argument("--suites", default="")
    p_plan.add_argument("--packages", default="")
    p_plan.add_argument("--dates", default="")
    p_plan.add_argument("--clock-suites", default="")
    p_plan.add_argument("--schedule", action="store_true", help="the weekly run: everything")
    p_revert = sub.add_parser("revert", help="undo commits in the working tree")
    p_revert.add_argument("commits", nargs="+")
    p_report = sub.add_parser("report")
    p_report.add_argument("--min-runs", type=int, default=20)
    p_report.add_argument("--summary", help="append the Markdown here (the job summary) instead of printing it")
    p_report.add_argument("--issue", help="write the tracking issue's body here: the failed tests and the run")
    p_report.add_argument("--warn", metavar="TEXT",
                          help="a failure is this Actions warning and exit 0, and no result at all is no error")
    p_report.add_argument("results", nargs="+", help="SUITE.json files, or directories of them")
    args = parser.parse_args(argv)

    if args.mode == "report":
        return report(args)
    if args.mode == "revert":
        return revert(args.commits)
    if args.mode == "capture":
        return capture(args.directory, after_dashes(args.command))
    if args.mode == "plan":
        try:
            return plan(args)
        except ValueError as exc:  # json's errors too
            print(f"test-under-load: {exc}", file=sys.stderr)
            return 2
    if not 0 < args.quota <= 100 or args.burners < 0:
        print("test-under-load: --quota takes 0 < PCT <= 100 and --burners 0 or more", file=sys.stderr)
        return 2
    if not getattr(args, "plain", False) and CGROUP_ENV not in os.environ and (problem := cgroup_problem()):
        print(f"test-under-load: {problem}", file=sys.stderr)
        return 2
    try:
        if args.mode == "exec":
            command = after_dashes(args.command)
            if not command:
                print("test-under-load: exec needs a command", file=sys.stderr)
                return 2
            return execute(args.quota, args.period_ms, command, args.burners, args.slot)
        if args.mode == "run":
            return run_command(args)
        return run_scripts(args)
    except ValueError as exc:
        print(f"test-under-load: {exc}", file=sys.stderr)
        return 2


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
