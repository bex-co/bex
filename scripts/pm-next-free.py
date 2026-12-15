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
"""pm-next-free.py — print the next free milestone and note numbers.

Milestone numbers are global across workstreams and every worker has its own
checkout, so the highest number in the local tree is not free: a teammate may
have filed it on origin/main. This fetches origin/main, then takes the highest
number over origin/main's .pm tree (every workstream, done/ and blocked/
included) and the local working tree (uncommitted and untracked files too), and
prints one more.

  python3 scripts/pm-next-free.py [--worker wN] [--base REV] [--no-fetch] [--root DIR]

Prints "milestone: mNNN", and with --worker "note: NNN" (the next inbox note
`.pm/wN/NNN.md`). Exit 0, or 2 when the base cannot be read.
"""

from __future__ import annotations

import argparse
import os
import subprocess
import sys

import pm_numbers


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    parser.add_argument("--worker", help="workstream whose next note number to print, e.g. w2")
    parser.add_argument("--base", default="origin/main")
    parser.add_argument("--no-fetch", action="store_true")
    parser.add_argument("--root", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
    args = parser.parse_args()
    root = os.path.abspath(args.root)
    remote, _, branch = args.base.partition("/")
    if not args.no_fetch and branch:
        fetched = subprocess.run(["git", "-C", root, "fetch", "-q", remote, branch], capture_output=True, text=True)
        if fetched.returncode != 0:
            print(f"warning: git fetch {remote} {branch} failed, using the last fetched {args.base}: {fetched.stderr.strip()}", file=sys.stderr)
    try:
        remote_paths = pm_numbers.tree_paths(root, args.base)
    except RuntimeError as err:
        print(err, file=sys.stderr)
        return 2
    paths = remote_paths + pm_numbers.local_paths(root)
    print(f"milestone: m{pm_numbers.next_free(pm_numbers.milestone_numbers(paths))}")
    if args.worker:
        print(f"note: {pm_numbers.next_free(pm_numbers.note_numbers(paths, args.worker)):03d}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
