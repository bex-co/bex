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
#
# One heavy Go analysis at a time on this machine (w22/m1221). deadcode,
# golangci-lint over a module and the operator envtest suite each take GBs, and
# four deadcode runs from parallel agents ran a 32 GB machine out of memory.
# Each takes this lock, so the next one waits and says for what:
#
#     heavy_lock.py COMMAND [ARG...]   run COMMAND holding the lock
#     heavy_lock.py --path             print the lock file
#     heavy_lock.py --fd N LABEL       lock the lock file the caller opened on
#                                      fd N; the caller holds it until N closes
#
# The lock is flock(2) on $BEX_HEAVY_LOCK_FILE, by default
# ${XDG_CACHE_HOME:-~/.cache}/bex-heavy.lock (macOS has no flock(1)). The
# kernel drops it when the last process holding it ends, however it ends, so a
# dead holder never wedges it. COMMAND inherits BEX_HEAVY_LOCK_HELD, and a
# nested call under it runs unlocked rather than waiting for itself. CI runs
# one job per machine, where the lock is always free.

import fcntl
import os
import signal
import sys
import time


def lock_path():
    cache = os.environ.get("XDG_CACHE_HOME") or os.path.expanduser("~/.cache")
    path = os.environ.get("BEX_HEAVY_LOCK_FILE") or os.path.join(cache, "bex-heavy.lock")
    os.makedirs(os.path.dirname(path), exist_ok=True)
    return path


def take(fd, pid, what):
    try:
        fcntl.flock(fd, fcntl.LOCK_EX | fcntl.LOCK_NB)
    except BlockingIOError:
        with open(lock_path()) as f:
            holder = f.read().strip() or "another heavy analysis"
        print(f"heavy-lock: {what} waits for {holder} to finish (one heavy analysis at a time)", file=sys.stderr)
        started = time.monotonic()
        fcntl.flock(fd, fcntl.LOCK_EX)
        print(f"heavy-lock: {what} starts after {time.monotonic() - started:.0f}s", file=sys.stderr)
    os.ftruncate(fd, 0)
    os.write(fd, f"pid {pid} ({what}, since {time.strftime('%H:%M:%S')})\n".encode())


def main(args):
    signal.signal(signal.SIGINT, signal.SIG_DFL)  # Ctrl-C while waiting: no traceback
    if args == ["--path"]:
        print(lock_path())
    elif len(args) == 3 and args[0] == "--fd":
        take(int(args[1]), os.getppid(), args[2])
    elif args and not args[0].startswith("-"):
        if not os.environ.get("BEX_HEAVY_LOCK_HELD"):
            fd = os.open(lock_path(), os.O_RDWR | os.O_CREAT, 0o644)
            take(fd, os.getpid(), " ".join([os.path.basename(args[0]), *args[1:], "in", os.getcwd()]))
            os.set_inheritable(fd, True)
            os.environ["BEX_HEAVY_LOCK_HELD"] = "1"
        try:
            os.execvp(args[0], args)
        except OSError as err:
            sys.exit(f"heavy-lock: cannot run {args[0]}: {err}")
    else:
        sys.exit("usage: heavy_lock.py COMMAND [ARG...] | --path | --fd N LABEL")


if __name__ == "__main__":
    main(sys.argv[1:])
