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
"""Tests for scripts/envtest_procs.py: an operator test's control plane ends
with the test, however that ends, and only one a test left is ever ended
(w34-routine/594)."""

import contextlib
import fcntl
import io
import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time
import unittest
from unittest import mock

sys.path.insert(0, str(Path(__file__).resolve().parent))
import envtest_procs

SCRIPT = Path(__file__).resolve().parent / "envtest_procs.py"
# A control plane as envtest starts one, in a process group of its own; it logs its pid.
PLANE = 'import os, sys; os.setpgid(0, 0); print(os.getpid(), file=open(sys.argv[1], "a")); os.execvp("sleep", ["sleep", "60"])'


def running(pid):
    stat = subprocess.run(["ps", "-o", "stat=", "-p", str(pid)], capture_output=True, text=True).stdout
    return bool(stat) and not stat.startswith("Z")


class Case(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name).resolve()
        self.planes = self.tmp / "planes"

    def wait_for(self, predicate, seconds=20):
        deadline = time.monotonic() + seconds
        while not predicate():
            self.assertLess(time.monotonic(), deadline, "timed out")
            time.sleep(0.02)

    def started(self):
        """The pid of the control plane a test started, once it has."""
        self.wait_for(lambda: self.planes.exists() and self.planes.read_text().endswith("\n"))
        plane = int(self.planes.read_text())
        session = os.getsid(plane)
        self.addCleanup(lambda: [self.kill(pid) for pid in list(envtest_procs.in_session(session))])
        return plane

    @staticmethod
    def takes(lock):
        try:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
        except BlockingIOError:
            return False
        return True

    def stop(self, proc):
        if proc.poll() is None:
            proc.kill()
        proc.wait()

    def kill(self, pid):
        with contextlib.suppress(ProcessLookupError):
            os.kill(pid, signal.SIGKILL)


class RunTests(Case):
    def start(self, script, owner=None, grace=5, **kwargs):
        """run a shell test that starts a control plane first, then does script."""
        plane = f"{sys.executable} -c '{PLANE}' {self.planes} & while [ ! -s {self.planes} ]; do sleep 0.02; done; "
        code = (f"import sys; sys.path.insert(0, {str(SCRIPT.parent)!r}); import envtest_procs as e; e.GRACE = {grace}; "
                "sys.exit(e.main(sys.argv[1:]))")
        proc = subprocess.Popen([sys.executable, "-B", "-c", code, "run", str(owner or os.getpid()), "sh", "-c",
                                 plane + script], **kwargs)
        self.addCleanup(self.stop, proc)
        self.plane = self.started()
        return proc

    def test_a_test_that_ends_without_stopping_its_control_plane_leaves_none_and_keeps_its_exit_code(self):
        self.assertEqual(self.start("exit 3").wait(timeout=20), 3)
        self.assertFalse(running(self.plane))

    def test_a_passing_test_passes(self):
        self.assertEqual(self.start("exit 0").wait(timeout=20), 0)

    def test_a_test_ended_by_a_signal_fails(self):
        self.assertEqual(self.start("kill -KILL $$").wait(timeout=20), 137)
        self.assertFalse(running(self.plane))

    def test_term_reaches_the_test_and_its_control_plane(self):
        ended = self.tmp / "ended"
        proc = self.start(f"trap 'echo yes >{ended}; exit 0' TERM; while :; do sleep 0.05; done")
        self.assertTrue(running(self.plane))
        proc.terminate()
        self.assertEqual(proc.wait(timeout=20), 143, "a stopped test must not pass")
        self.assertEqual(ended.read_text(), "yes\n")
        self.assertFalse(running(self.plane))

    def test_a_process_that_ignores_term_is_killed_after_the_grace_period(self):
        deaf = self.tmp / "deaf"
        proc = self.start(f"trap '' TERM; echo $$ >{deaf}; while :; do sleep 0.05; done", grace=0.5)
        self.wait_for(lambda: deaf.exists() and deaf.read_text().endswith("\n"))
        proc.terminate()
        self.assertEqual(proc.wait(timeout=20), 143)
        self.assertFalse(running(int(deaf.read_text())))

    def test_a_killed_owner_ends_the_test(self):
        owner = subprocess.Popen(["sleep", "60"])
        self.addCleanup(self.stop, owner)
        proc = self.start("sleep 60", owner=owner.pid)
        time.sleep(0.3)
        self.assertIsNone(proc.poll(), "the test ended under a live owner")
        owner.kill()
        owner.wait()
        self.assertEqual(proc.wait(timeout=20), 143)
        self.assertFalse(running(self.plane))

    def test_a_stopped_or_killed_process_group_leaves_no_control_plane(self):
        for sig, code in ((signal.SIGINT, 143), (signal.SIGKILL, -signal.SIGKILL)):
            with self.subTest(sig.name):
                self.planes.unlink(missing_ok=True)
                proc = self.start("sleep 60", start_new_session=True)
                os.killpg(proc.pid, sig)
                self.assertEqual(proc.wait(timeout=20), code)
                self.wait_for(lambda: not running(self.plane))

    def test_stopping_one_test_leaves_the_control_plane_of_another(self):
        self.start("sleep 60")
        other = self.plane
        self.planes.unlink()
        proc = self.start("sleep 60")
        proc.terminate()
        self.assertEqual(proc.wait(timeout=20), 143)
        self.assertEqual((running(self.plane), running(other)), (False, True))

    def test_the_caller_s_lock_is_free_when_the_test_ends_and_held_until_then(self):
        lock = open(self.tmp / "lock", "w")
        self.addCleanup(lock.close)
        fcntl.flock(lock, fcntl.LOCK_EX)
        proc = self.start("sleep 60", pass_fds=[lock.fileno()])
        lock.close()
        with open(self.tmp / "lock") as other:
            self.assertFalse(self.takes(other))
            # Even a control plane that escaped does not keep the lock: only what supervises it has it.
            self.kill(os.getsid(self.plane))
            self.assertEqual(proc.wait(timeout=20), 137, "a test nobody supervised to its end must not pass")
            self.assertTrue(running(self.plane))
            self.assertTrue(self.takes(other))


class MakeTestTests(Case):
    """lego/operator's own `make test`, with a go that starts a control plane and never ends by itself."""

    GO = f"""#!/bin/sh
[ "$1" = test ] || exit 0
{sys.executable} -c '{PLANE}' "$PLANES" &
exec sleep 60
"""
    PREPARATION = ("test-tool-download", "manifests", "generate", "fmt", "vet", "setup-envtest")

    def make_test(self):
        go = self.tmp / "bin/go"
        go.parent.mkdir(exist_ok=True)
        go.write_text(self.GO)
        go.chmod(0o755)
        env = {**os.environ, "PATH": f"{go.parent}:{os.environ['PATH']}", "PLANES": str(self.planes),
               "BEX_HEAVY_LOCK_FILE": str(self.tmp / "heavy.lock")}
        for name in ("BEX_HEAVY_LOCK_HELD", "MAKEFLAGS", "MAKELEVEL"):
            env.pop(name, None)
        self.planes.unlink(missing_ok=True)
        make = subprocess.Popen(["make", "-C", str(SCRIPT.parent.parent / "lego/operator"), "ENVTEST=true",
                                 *(f"--old-file={target}" for target in self.PREPARATION), "test"],
                                env=env, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL, start_new_session=True)
        self.addCleanup(self.stop, make)
        return make, self.started()

    def test_however_it_is_stopped_it_leaves_no_control_plane_and_a_free_lock(self):
        for sig, send in ((signal.SIGINT, os.killpg), (signal.SIGTERM, os.kill), (signal.SIGKILL, os.kill),
                          (signal.SIGKILL, os.killpg)):
            with self.subTest(f"{sig.name} by {send.__name__}"):
                make, plane = self.make_test()
                send(make.pid, sig)
                self.assertNotEqual(make.wait(timeout=20), 0)
                self.wait_for(lambda: not running(plane))
                with open(self.tmp / "heavy.lock") as lock:
                    self.wait_for(lambda: self.takes(lock))


class ProcessTests(unittest.TestCase):
    def test_a_process_is_read_as_this_machine_reports_it(self):
        rows = {pid: (parent, args) for pid, parent, _, _, args in envtest_procs.processes()}
        self.assertEqual(rows[os.getpid()][0], os.getppid())
        self.assertIn(Path(__file__).name, rows[os.getpid()][1])
        self.assertEqual(envtest_procs.directory(os.getpid()), os.path.realpath(os.getcwd()))
        gone = subprocess.Popen(["true"])
        gone.wait()
        self.assertEqual(envtest_procs.directory(gone.pid), "")


class LeftoverTests(Case):
    """leftovers() over a process table of our own, so this machine's real ones are neither listed nor ended."""

    ENVTEST = "/k8s/1.37.0-linux-arm64/"

    def setUp(self):
        super().setUp()
        self.table = {}  # pid: (parent, args, working directory)
        rows = lambda: [(pid, parent, 2048, "1-02:03:04", args) for pid, (parent, args, _) in self.table.items()
                        if pid < 0 or running(pid)]
        for name, fake in (("processes", rows), ("directory", lambda pid: self.table[pid][2])):
            patch = mock.patch.object(envtest_procs, name, fake)
            patch.start()
            self.addCleanup(patch.stop)

    def add(self, binary, cwd, parent=1, data="--data-dir=/tmp/k8s_test_framework_123"):
        """A control plane in the table; its pid is that of a real process to end."""
        proc = subprocess.Popen(["sleep", "60"])
        self.addCleanup(self.stop, proc)
        self.table[proc.pid] = parent, f"{binary} --listen-client-urls=http://127.0.0.1:1 {data}", cwd
        return proc.pid

    def run_leftovers(self, *flags):
        out = io.StringIO()
        with contextlib.redirect_stdout(out):
            code = envtest_procs.main(["leftovers", *flags])
        return code, out.getvalue()

    def test_dry_run_names_and_keeps_and_apply_ends_what_a_test_left(self):
        tree, checkout = "/c/bex-ship-gates/0a", "/src/bex"
        left = [self.add(f"/c/bex-envtest{self.ENVTEST}etcd", f"{tree}/lego/operator/internal/controller"),
                self.add(f"/c/bex-envtest{self.ENVTEST}kube-apiserver", f"{tree}/lego/operator/cmd/manager",
                         data="--cert-dir=/var/folders/x y/k8s_test_framework_9 --secure-port=1"),
                self.add(f"../../bin{self.ENVTEST}etcd", f"{checkout}/lego/operator/internal/controller")]
        code, out = self.run_leftovers()
        self.assertEqual(code, 0)
        self.assertIn(f"[dry-run] would end etcd pid {left[2]} (2 MiB, up 1-02:03:04, from {checkout})", out)
        self.assertIn("would end 3, 0 kept", out)
        self.assertTrue(all(map(running, left)))
        code, out = self.run_leftovers("--apply")
        self.assertEqual(code, 0)
        self.assertIn("ended 3, 0 kept", out)
        self.assertFalse(any(map(running, left)))

    def test_no_other_control_plane_is_named_or_ended(self):
        inside = "/src/bex/lego/operator/internal/controller"
        others = [
            # A cluster's, as this machine sees one in a container and one beside it.
            self.add("etcd", "", parent=4569, data="--data-dir=/var/lib/etcd"),
            self.add("etcd", "/", data="--data-dir=/var/lib/etcd"),
            self.add(f"/usr/local/bin{self.ENVTEST}etcd", "/", data="--data-dir=/var/lib/etcd"),
            self.add(f"/usr/local/bin{self.ENVTEST}etcd", "/"),
            # A running test's, one with data of its own, and one whose directory is not ours to read.
            self.add(f"/c/bex-envtest{self.ENVTEST}etcd", inside, parent=77),
            self.add(f"/c/bex-envtest{self.ENVTEST}etcd", inside, data="--data-dir=/home/me/etcd"),
            self.add(f"/c/bex-envtest{self.ENVTEST}etcd", ""),
            # Another project's envtest.
            self.add(f"../../bin{self.ENVTEST}etcd", "/src/other/internal/controller"),
        ]
        code, out = self.run_leftovers("--apply")
        self.assertEqual((code, out), (0, "envtest control planes: ended 0, 0 kept\n"))
        self.assertTrue(all(map(running, others)))

    def test_one_from_a_checkout_a_ship_gate_works_in_is_kept(self):
        live = self.add(f"/c/bex-envtest{self.ENVTEST}etcd", "/c/bex-ship-gates/0a/lego/operator/internal/controller")
        dead = self.add(f"/c/bex-envtest{self.ENVTEST}etcd", "/c/bex-ship-gates/0b/lego/operator/internal/controller")
        self.table[-1] = 50, "bash /src/bex/scripts/ship-gates.sh origin/main", "/c/bex-ship-gates/0a"
        code, out = self.run_leftovers("--apply")
        self.assertEqual(code, 0)
        self.assertIn(f"keeping (a ship gate is running there) etcd pid {live} ", out)
        self.assertIn("ended 1, 1 kept", out)
        self.assertEqual((running(live), running(dead)), (True, False))


if __name__ == "__main__":
    unittest.main()
