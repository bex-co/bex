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
"""isolation_matrix_due.py — does a deploy call for the isolation matrix?

  python3 -B scripts/ops/isolation_matrix_due.py <deployed-sha>

isolation-matrix.yml runs this when "deploy (bex via Argo)" completes on main.
A deploy pins its own commit (`chore(deploy): pin platform images to <sha12>`),
so its range runs from the previous pin's producer to that commit. The matrix
is due when the range changes a path .github/isolation-matrix-paths lists.

Prints the verdict and why, and `due=true` or `due=false` to $GITHUB_OUTPUT
when that is set. Exits 0 with a verdict and 2 when the history cannot answer,
on which the workflow runs the matrix anyway.
"""

import os
import pathlib
import re
import subprocess
import sys

PIN_SUBJECT = re.compile(r"^chore\(deploy\): pin platform images to ([0-9a-f]{7,40})")
PATHS = ".github/isolation-matrix-paths"
HEAD = "origin/main"


def git(repo: pathlib.Path, *args: str) -> str:
    return subprocess.run(["git", "-C", str(repo), *args], check=True, capture_output=True, text=True).stdout.strip()


def pathspec(text: str) -> list[str]:
    """The paths file as git pathspecs: globs, and `!` lines as exclusions."""
    include, exclude = [], []
    for line in text.splitlines():
        glob = line.strip()
        if not glob or glob.startswith("#"):
            continue
        (exclude if glob.startswith("!") else include).append(glob.lstrip("!"))
    if not include:
        raise ValueError(f"{PATHS} lists no path")
    return [f":(glob){g}" for g in include] + [f":(exclude,glob){g}" for g in exclude]


def producers(repo: pathlib.Path) -> list[str]:
    """Each pin's producer on origin/main, newest pin first, as written."""
    log = git(repo, "log", "--format=%s", "--grep=^chore(deploy): pin platform images to ", HEAD)
    return [m.group(1) for m in map(PIN_SUBJECT.match, log.splitlines()) if m]


def verdict(repo: pathlib.Path, deployed: str) -> tuple[bool, str]:
    spec = pathspec((repo / PATHS).read_text())
    deployed = git(repo, "rev-parse", "--verify", f"{deployed}^{{commit}}")
    pins = producers(repo)
    mine = next((i for i, p in enumerate(pins) if deployed.startswith(p)), None)
    if mine is None:
        return False, f"no pin on {HEAD} names {deployed[:12]}: that deploy run put nothing live"
    if mine + 1 == len(pins):
        return True, f"{deployed[:12]} is the first pin in reach, so there is no range to read"
    previous = git(repo, "rev-parse", "--verify", f"{pins[mine + 1]}^{{commit}}")
    changed = git(repo, "diff", "--name-only", previous, deployed, "--", *spec).splitlines()
    if not changed:
        return False, f"{previous[:12]}..{deployed[:12]} changes nothing {PATHS} lists"
    shown = ", ".join(changed[:5]) + (f" and {len(changed) - 5} more" if len(changed) > 5 else "")
    return True, f"{previous[:12]}..{deployed[:12]} changes {shown}"


def main(argv: list[str]) -> int:
    if len(argv) != 2:
        print(__doc__.strip().splitlines()[2].strip(), file=sys.stderr)
        return 2
    repo = pathlib.Path(__file__).resolve().parents[2]
    try:
        due, why = verdict(repo, argv[1])
    except (subprocess.CalledProcessError, OSError, ValueError) as exc:
        detail = exc.stderr.strip() if isinstance(exc, subprocess.CalledProcessError) and exc.stderr else exc
        print(f"isolation-matrix-due: unusable: {detail}", file=sys.stderr)
        return 2
    print(f"isolation-matrix-due: {'due' if due else 'not due'}: {why}")
    out = os.environ.get("GITHUB_OUTPUT")
    if out:
        with open(out, "a") as fh:
            fh.write(f"due={'true' if due else 'false'}\n")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
