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
"""Tests for scripts/heavy_lock.py: heavy analyses on one machine run one at a
time, and the one that waits names what it waits for (w22/m1221)."""

import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time
import unittest

LOCK = Path(__file__).resolve().parent / "heavy_lock.py"


class HeavyLockTests(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)
        self.log = self.tmp / "log"
        self.env = {**os.environ, "BEX_HEAVY_LOCK_FILE": str(self.tmp / "cache/heavy.lock")}
        self.env.pop("BEX_HEAVY_LOCK_HELD", None)

    def start(self, *command):
        proc = subprocess.Popen([sys.executable, "-B", str(LOCK), *command], env=self.env,
                                stdout=subprocess.PIPE, stderr=subprocess.PIPE, text=True)
        self.addCleanup(self.stop, proc)
        return proc

    @staticmethod
    def stop(proc):
        if proc.poll() is None:
            proc.kill()
        proc.wait()
        for pipe in (proc.stdout, proc.stderr):
            if pipe:
                pipe.close()

    def analysis(self, name, seconds=0.5):
        """A stand-in analysis that logs when it starts and ends."""
        return self.start("sh", "-c", f'echo "start $0" >>{self.log}; sleep {seconds}; echo "end $0" >>{self.log}', name)

    def wait_for(self, predicate):
        deadline = time.monotonic() + 20
        while not predicate():
            self.assertLess(time.monotonic(), deadline, "timed out")
            time.sleep(0.02)

    def logged(self):
        return self.log.read_text().splitlines() if self.log.exists() else []

    def test_two_runs_at_once_run_one_after_the_other_and_the_second_says_what_it_waits_for(self):
        first = self.analysis("first")
        self.wait_for(lambda: self.logged() == ["start first"])
        second = self.analysis("second")
        _, err = second.communicate(timeout=20)
        self.assertEqual(first.wait(timeout=20), 0)
        self.assertEqual(second.returncode, 0)
        self.assertEqual(self.logged(), ["start first", "end first", "start second", "end second"])
        self.assertIn(f"waits for pid {first.pid} (sh -c ", err)
        self.assertIn(f"first in {os.getcwd()}", err)
        self.assertEqual(first.stderr.read(), "", "an uncontended run printed something")

    def test_a_killed_holder_frees_the_lock(self):
        holder = self.start("sleep", "60")
        self.wait_for(lambda: (self.tmp / "cache/heavy.lock").exists()
                      and f"pid {holder.pid} " in (self.tmp / "cache/heavy.lock").read_text())
        waiter = self.analysis("after", 0)
        time.sleep(0.3)
        self.assertIsNone(waiter.poll(), "the waiter ran beside a live holder")
        holder.send_signal(signal.SIGKILL)
        self.assertEqual(waiter.wait(timeout=20), 0)
        self.assertEqual(self.logged(), ["start after", "end after"])

    def test_a_nested_call_runs_under_the_held_lock(self):
        done = self.start(sys.executable, "-B", str(LOCK), "sh", "-c", "echo nested")
        out, _ = done.communicate(timeout=20)
        self.assertEqual((done.returncode, out), (0, "nested\n"))

    def test_a_shell_holds_the_lock_on_its_fd_until_it_exits(self):
        path = subprocess.run([sys.executable, "-B", str(LOCK), "--path"], env=self.env, check=True,
                              capture_output=True, text=True).stdout.strip()
        self.assertEqual(path, self.env["BEX_HEAVY_LOCK_FILE"])
        script = (f'exec 9>>"{path}"; "{sys.executable}" -B "{LOCK}" --fd 9 "the operator tests"; '
                  f'echo "start shell" >>{self.log}; sleep 0.5; echo "end shell" >>{self.log}')
        shell = subprocess.Popen(["bash", "-c", script], env=self.env)
        self.addCleanup(self.stop, shell)
        self.wait_for(lambda: self.logged() == ["start shell"])
        waiter = self.analysis("after", 0)
        _, err = waiter.communicate(timeout=20)
        self.assertEqual(shell.wait(timeout=20), 0)
        self.assertEqual(self.logged(), ["start shell", "end shell", "start after", "end after"])
        self.assertIn(f"waits for pid {shell.pid} (the operator tests, since ", err)

    def test_a_command_that_cannot_run_fails_and_names_it(self):
        done = self.start("/nonexistent/analyzer")
        _, err = done.communicate(timeout=20)
        self.assertNotEqual(done.returncode, 0)
        self.assertIn("cannot run /nonexistent/analyzer", err)


if __name__ == "__main__":
    unittest.main()
