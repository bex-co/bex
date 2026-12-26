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
"""No operator test leaves its etcd and kube-apiserver running (w34-routine/594).

    envtest_procs.py run OWNER COMMAND [ARG...]

runs a test COMMAND and ends every process it left when it ends, when this
process gets TERM or Ctrl-C, or when it or process OWNER (the ship gate, or
make) dies, even by KILL. envtest starts each control-plane process in a
process group of its own, which no signal to the test's group reaches, but none
leaves the session, so COMMAND gets a session of its own. The child that leads
it does the ending, out of reach of what kills the caller's process group. The
descriptors above 2 stay with these two: a lock the caller holds on one is held
until the last process has ended, and no control plane can keep it longer.

    envtest_procs.py leftovers [--apply]

lists, and with --apply ends, the control planes tests left before that: the
parent is pid 1, the binary is envtest's (a bex-envtest cache's, or
lego/operator/bin/k8s of a checkout), the data is envtest's own temporary
directory, and no ship gate works in the checkout the test ran in. A real
cluster's etcd matches none of the first three.
"""

import os
import re
import signal
import subprocess
import sys
import time

GRACE = 5  # seconds between TERM and KILL; a kube-apiserver whose etcd ended first needs the KILL
GIVE_UP = 10  # seconds after the first KILL
CONTROL_PLANE = re.compile(r"(.*?/k8s/[^/ ]+/(etcd|kube-apiserver)) .*/k8s_test_framework_\d")
ENVTEST_BINARY = re.compile(r"/(bex-envtest|lego/operator/bin)/k8s/[^/]+/[^/]+$")


def processes():
    """(pid, parent pid, resident KiB, age, command line) of each process that has not ended."""
    listed = subprocess.run(["ps", "-A", "-ww", "-o", "pid=,ppid=,stat=,rss=,etime=,args="], check=True,
                            stdout=subprocess.PIPE, text=True, errors="replace").stdout
    for line in listed.splitlines():
        fields = line.split(None, 5)
        if len(fields) == 6 and fields[0].isdigit() and not fields[2].startswith("Z"):
            yield int(fields[0]), int(fields[1]), int(fields[3]), fields[4], fields[5]


def end(find):
    """TERM each process find() names, KILL those left after GRACE seconds; the ones that outlived both."""
    told, late = set(), time.monotonic() + GRACE
    while left := set(find()):
        now = time.monotonic()
        if now > late + GIVE_UP:
            break
        for pid in left if now > late else left - told:
            try:
                os.kill(pid, signal.SIGKILL if now > late else signal.SIGTERM)
            except ProcessLookupError:
                pass
        told |= left
        time.sleep(0.1)
    return left


def in_session(session):
    for pid, *_ in processes():
        try:
            if pid != session and os.getsid(pid) == session:
                yield pid
        except (ProcessLookupError, PermissionError):
            pass


def alive(pid):
    try:
        os.kill(pid, 0)
    except ProcessLookupError:
        return False
    except PermissionError:
        pass
    return True


def run(owner, command):
    told_to_stop = []
    for sig in (signal.SIGINT, signal.SIGTERM):
        signal.signal(sig, lambda *_: told_to_stop.append(True))
    caller = os.getpid()
    supervisor = os.fork()
    if not supervisor:
        return supervise(owner, caller, command, told_to_stop)
    # Ctrl-C goes to the terminal's process group, which the supervisor has left.
    ended = 0
    while not ended:
        if told_to_stop:
            os.kill(supervisor, signal.SIGTERM)
        time.sleep(0.1)
        ended, status = os.waitpid(supervisor, os.WNOHANG)
    code = os.waitstatus_to_exitcode(status)
    return code if code >= 0 else 128 - code


def supervise(owner, parent, command, told_to_stop):
    os.setsid()
    try:
        child = subprocess.Popen(command)
        while child.poll() is None and not told_to_stop and alive(owner) and os.getppid() == parent:
            time.sleep(0.1)
        code = 143 if child.returncode is None else child.returncode
        return code if code >= 0 else 128 - code
    finally:
        left = end(lambda: in_session(os.getpid()))
        if left:
            print(f"envtest-procs: could not end {sorted(left)}, started by {command[0]}", file=sys.stderr)


def directory(pid):
    """The working directory of a process, or "" when it is not ours to read."""
    try:
        return os.readlink(f"/proc/{pid}/cwd").removesuffix(" (deleted)")
    except OSError:
        if os.path.isdir("/proc/self"):
            return ""
    listed = subprocess.run(["lsof", "-a", "-p", str(pid), "-d", "cwd", "-Fn"], stdout=subprocess.PIPE,
                            stderr=subprocess.DEVNULL, text=True, errors="replace").stdout
    return next((line[1:] for line in listed.splitlines() if line.startswith("n")), "")


def leftovers():
    """{pid: (what it is, whether a ship gate works in its checkout)} of each control plane a test left."""
    found, gates = {}, set()
    for pid, parent, kib, age, args in processes():
        if "ship-gates.sh" in args:
            gates.add(directory(pid))
        match = CONTROL_PLANE.match(args) if parent == 1 else None
        cwd = directory(pid) if match else ""
        if cwd and ENVTEST_BINARY.search(os.path.normpath(os.path.join(cwd, match[1]))):
            checkout = cwd.partition("/lego/operator")[0]
            found[pid] = checkout, f"{match[2]} pid {pid} ({kib // 1024} MiB, up {age}, from {checkout})"
    return {pid: (what, checkout in gates) for pid, (checkout, what) in found.items()}


def end_leftovers(apply):
    found = leftovers()
    ended = {pid for pid, (_, live) in found.items() if not live}
    for pid, (what, live) in sorted(found.items()):
        print("  keeping (a ship gate is running there)" if live else
              "  ending" if apply else "  [dry-run] would end", what)
    # Asked again before every signal, so a pid another process took since is left alone.
    left = end(lambda: ended & leftovers().keys()) if apply else set()
    print(f"envtest control planes{'' if apply else ' (dry-run)'}: {'ended' if apply else 'would end'} "
          f"{len(ended - left)}, {len(found) - len(ended - left)} kept")
    return 1 if left else 0


def main(args):
    if len(args) > 2 and args[0] == "run" and args[1].isdigit():
        return run(int(args[1]), args[2:])
    if args in (["leftovers"], ["leftovers", "--apply"]):
        return end_leftovers(len(args) == 2)
    sys.exit("usage: envtest_procs.py run OWNER COMMAND [ARG...] | leftovers [--apply]")


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
