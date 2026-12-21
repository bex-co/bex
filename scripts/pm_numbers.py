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
"""pm_numbers.py — which board numbers are taken, for pm-next-free.py and pm-board-validate.py."""

from __future__ import annotations

import os
import re
import subprocess

_WS = r"w\d+(?:-[a-z0-9]+)*"
# .pm/wN/mN/..., also under done/ and blocked/.
_MILESTONE = re.compile(rf"^\.pm/({_WS})/(?:(?:done|blocked)/)?m(\d+)/")
# .pm/wN/NNN.md, also under done/ and blocked/.
_NOTE = re.compile(rf"^\.pm/({_WS})/(?:(?:done|blocked)/)?(\d{{3}})\.md$")


def milestone_numbers(paths: list[str], worker: str) -> set[int]:
    """The milestone numbers WORKER uses: numbering is per workstream, so w1/m5 and w2/m5 are two milestones."""
    return {int(m.group(2)) for p in paths if (m := _MILESTONE.match(p)) and m.group(1) == worker}


def note_numbers(paths: list[str], worker: str) -> set[int]:
    return {int(m.group(2)) for p in paths if (m := _NOTE.match(p)) and m.group(1) == worker}


def next_free(taken: set[int]) -> int:
    return max(taken, default=0) + 1


def local_paths(root: str) -> list[str]:
    """Every file under .pm in the working tree, untracked ones included."""
    found = []
    for dirpath, _, names in os.walk(os.path.join(root, ".pm")):
        for name in names:
            found.append(os.path.relpath(os.path.join(dirpath, name), root).replace(os.sep, "/"))
    return found


def tree_paths(root: str, rev: str) -> list[str]:
    done = subprocess.run(
        ["git", "-C", root, "ls-tree", "-r", "--name-only", rev, "--", ".pm"],
        capture_output=True,
        text=True,
    )
    if done.returncode != 0:
        raise RuntimeError(f"git ls-tree {rev}: {done.stderr.strip()}")
    return [line for line in done.stdout.split("\n") if line]
