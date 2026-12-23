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
# Select the Go lint ship-gates.sh runs for a push (w22/m1221):
#
#     python3 -B scripts/go_lint_gate.py BASE HEAD
#
# prints, from the change BASE...HEAD, nothing or
#
#     lint MODULE PATTERN ...     golangci-lint on these packages, from lego/MODULE
#     deadcode MODULE ...         hack/deadcode.sh on these modules
#
# - A Go file selects its package directory, if Go files remain there at HEAD,
#   and its module for deadcode. testdata and _ or . directories hold none.
# - A module's go.mod or go.sum selects all of it (./...) for both; its
#   .golangci.yml, all of it for golangci-lint.
# - lego/go.work or lego/go.work.sum selects every module for both, and the
#   operator's .custom-gcl.yml (the plugins built into the one binary every
#   module is linted with) every module for golangci-lint; hack/deadcode.sh
#   and the exception list beside it (w22/m1219), every module for deadcode.
# - types has no deadcode run of its own: a types function is dead only when
#   neither backend nor operator reaches it, so types selects both.
# deadcode is whole-program, so a whole module is the narrowest correct scope:
# a push can leave a function dead in a file it did not change.

import os
import subprocess
import sys

MODULES = ("operator", "backend", "types", "cli")
DEADCODE = {"operator": {"operator"}, "backend": {"backend"}, "types": {"backend", "operator"}, "cli": {"cli"}}
# path -> whether deadcode runs too
EVERY_MODULE = {"lego/go.work": True, "lego/go.work.sum": True, "lego/operator/.custom-gcl.yml": False}
EVERY_DEADCODE = {"lego/operator/hack/deadcode.sh", "lego/operator/hack/deadcode-test-only.txt"}
WHOLE_MODULE = {"go.mod": True, "go.sum": True, ".golangci.yml": False}  # in lego/MODULE/


def git(*args):
    out = subprocess.run(["git", *args], check=True, capture_output=True).stdout
    return [os.fsdecode(p) for p in out.split(b"\0") if p]


def select(changed, head_files):
    """({module: package patterns}, deadcode modules) for the changed paths."""
    go_dirs = {os.path.dirname(p) for p in head_files if p.endswith(".go")}
    lint, dead = {}, set()

    def whole(module, deadcode):
        lint[module] = {"./..."}
        if deadcode:
            dead.update(DEADCODE[module])

    for path in changed:
        parts = path.split("/")
        if path in EVERY_MODULE:
            for module in MODULES:
                whole(module, EVERY_MODULE[path])
        elif path in EVERY_DEADCODE:
            for module in MODULES:
                dead.update(DEADCODE[module])
        elif len(parts) < 3 or parts[0] != "lego" or parts[1] not in MODULES:
            continue
        elif len(parts) == 3 and parts[2] in WHOLE_MODULE:
            whole(parts[1], WHOLE_MODULE[parts[2]])
        elif path.endswith(".go") and not any(p == "testdata" or p[0] in "_." for p in parts[2:-1]):
            dead.update(DEADCODE[parts[1]])
            if os.path.dirname(path) in go_dirs and "./..." not in lint.get(parts[1], ()):
                lint.setdefault(parts[1], set()).add("/".join([".", *parts[2:-1]]))
    return lint, dead


def main(base, head):
    changed = git("diff", "--name-only", "--no-renames", "-z", f"{base}...{head}", "--")
    if not changed:
        return
    lint, dead = select(changed, git("ls-tree", "-r", "-z", "--name-only", head, "--", "lego"))
    for module in MODULES:
        if module in lint:
            patterns = sorted(lint[module])
            print(f"ship-gates: go lint — golangci-lint on lego/{module}:", *patterns, file=sys.stderr)
            print("lint", module, *patterns)
    if dead:
        modules = [m for m in ("backend", "operator", "cli") if m in dead]
        print("ship-gates: go lint — deadcode on", *modules, file=sys.stderr)
        print("deadcode", *modules)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit("usage: go_lint_gate.py BASE HEAD")
    main(*sys.argv[1:])
