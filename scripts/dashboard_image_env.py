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
"""dashboard_image_env.py — build the dashboard with the settings its image is built with.

deploy.yml gives the image's build VITE_* build args, and Vite writes them into the JavaScript. A build
without them is about 0.3 KiB smaller, so on 2026-12-28 `yarn test:built-server` passed in
dashboard-test.yml and failed in the image build, which stopped every deploy. ship-gates.sh and
dashboard-test.yml build through this, which reads the settings from deploy.yml's own step: one added or
changed there needs no second copy.

  python3 -B scripts/dashboard_image_env.py COMMAND [ARG ...]  # run COMMAND with them, and no other VITE_*
  python3 -B scripts/dashboard_image_env.py [--rev REV]        # print them, one NAME=value per line

Without --rev it reads this checkout's deploy.yml. Exit 2 when the step's settings cannot be read; else
COMMAND's own status.
"""

from __future__ import annotations

import argparse
import os
import pathlib
import re
import subprocess
import sys

ROOT = pathlib.Path(__file__).resolve().parent.parent
WORKFLOW = ".github/workflows/deploy.yml"
STEP = re.compile(r"^( *)- id: build_dashboard\n((?:\1 .*\n|[ \t]*\n)*)", re.M)
BUILD_ARGS = re.compile(r"^( *)build-args: \|\n((?:\1 .*\n|[ \t]*\n)*)", re.M)


def image_env(workflow: str) -> dict[str, str]:
    """The VITE_* build args of deploy.yml's build_dashboard step."""
    step = STEP.search(workflow)
    args = step and BUILD_ARGS.search(step[2])
    if not args:
        raise ValueError("has no build_dashboard step with a `build-args: |` block")
    found = {}
    for line in filter(None, map(str.strip, args[2].splitlines())):
        name, equals, value = line.partition("=")
        if not name.startswith("VITE_"):
            continue
        if not equals or "${{" in value:
            raise ValueError(f"must give the dashboard's {name} as a literal value, which the checks before a push can read")
        found[name] = value
    if not found:
        raise ValueError("gives the dashboard's image no VITE_* build arg")
    return found


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--rev", help="read deploy.yml at this commit")
    parser.add_argument("command", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    try:
        if args.rev:
            shown = subprocess.run(["git", "-C", str(ROOT), "show", f"{args.rev}:{WORKFLOW}"], capture_output=True, text=True)
            if shown.returncode:
                raise ValueError(f"cannot be read at {args.rev}: {shown.stderr.strip()}")
            settings = image_env(shown.stdout)
        else:
            settings = image_env((ROOT / WORKFLOW).read_text())
    except (OSError, ValueError) as error:
        print(f"dashboard-image-env: {WORKFLOW} {error}", file=sys.stderr)
        return 2
    if not args.command:
        print("\n".join(f"{name}={value}" for name, value in settings.items()))
        return 0
    inherited = {name: value for name, value in os.environ.items() if not name.startswith("VITE_")}
    os.execvpe(args.command[0], args.command, inherited | settings)


if __name__ == "__main__":
    raise SystemExit(main())
