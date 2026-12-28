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
"""pm-next-free.py — print a workstream's next free milestone and note numbers.

Milestone and note numbers are per workstream: w1/m5 and w2/m5 are two
milestones, so every reference names its workstream (scripts/board_ref_guard.py).
Every worker has its own checkout, so the highest number in the local tree is
not free: a teammate may have filed the next one for the same workstream on
origin/main. This fetches origin/main, then takes the workstream's highest
number over origin/main's .pm tree (done/ and blocked/ included) and the local
working tree (uncommitted and untracked files too), and prints one more.

  python3 scripts/pm-next-free.py --worker wN [--base REV] [--no-fetch] [--root DIR]

Prints "milestone: mN" (the next `.pm/wN/mN/`) and "note: NNN" (the next inbox
note `.pm/wN/NNN.md`). Exit 0, or 2 when the base cannot be read.

A private board (`--worker .internal/wN` or `.internal/<dir>/wN`, see
`.claude/skills/loopx/SKILL.md` § Private boards) never reaches git, so its own
items are read from its working tree, done/ and blocked/ included. Its numbers
continue above those of the public workstream of the same name (`.pm/wN`,
counted as above): the two boards layer, and `pushcheck` in
scripts/loopx-guard.py tells a private item from a public one only by an id
the public board lacks.
"""

from __future__ import annotations

import argparse
import os
import subprocess
import sys

import pm_numbers


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.split("\n")[0])
    parser.add_argument("--worker", required=True, help="workstream whose next numbers to print, e.g. w2")
    parser.add_argument("--base", default="origin/main")
    parser.add_argument("--no-fetch", action="store_true")
    parser.add_argument("--root", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
    args = parser.parse_args()
    root = os.path.abspath(args.root)
    milestones: set[int] = set()
    notes: set[int] = set()
    workstream = args.worker
    if args.worker.startswith(".internal/"):
        if not pm_numbers.PRIVATE_BOARD.fullmatch(args.worker):
            print(f"{args.worker!r} is not a private board like .internal/w2 or .internal/<dir>/w2", file=sys.stderr)
            return 2
        milestones, notes = pm_numbers.private_board_numbers(root, args.worker)
        workstream = args.worker.rsplit("/", 1)[1]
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
    milestones |= pm_numbers.milestone_numbers(paths, workstream)
    notes |= pm_numbers.note_numbers(paths, workstream)
    print(f"milestone: m{pm_numbers.next_free(milestones)}")
    print(f"note: {pm_numbers.next_free(notes):03d}")
    return 0


if __name__ == "__main__":
    sys.exit(main())
