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
"""Select the operator tests ship-gates.sh runs for a push, from the detached candidate.

    python3 -B scripts/operator_gate.py BASE HEAD

prints the tests the change BASE..HEAD can reach, or nothing:

    controller          internal/controller's Ginkgo suite (TestControllers)
    packages PKG ...    every other test of these operator packages

Only the paths operator-test.yml runs on count, and the selector itself:

- go.mod or go.sum of lego/operator or lego/types, the workflow, the shard
  split or this file: everything.
- A Go file of package P: P's tests; a non-test file, also the tests of every
  package whose test binary links P and of those that read it as source
  (backend_gate.py's importer walk and source scan).
- Any other file in P's directory (testdata, an embedded file): P's tests; an
  embedded one, also its importers'.
- A file a test names by a literal path (ci_test_inputs.py's scan): that
  test's package. Named in a file that declares Ginkgo specs, as the admission
  and RBAC manifests under deploy/gitops/base are, it selects the Ginkgo suite.
- lego/operator/config/crd/ and config/rbac/: the Ginkgo suite, which loads
  those directories whole.
- Any other input but markdown: also every package's other tests, since
  directory reads and paths built at run time escape the scan.

A Go change that reaches internal/controller selects its Ginkgo suite too.
"""

import os
from pathlib import Path
import re
import subprocess
import sys

import backend_gate
import ci_test_inputs

OPERATOR = Path("lego/operator")
WORKFLOW = Path(".github/workflows/operator-test.yml")
MODULE = "github.com/bex-co/bex/lego/operator/"
CONTROLLER = MODULE + "internal/controller"
EVERYTHING = {"lego/operator/go.mod", "lego/operator/go.sum", "lego/types/go.mod", "lego/types/go.sum",
              "lego/operator/hack/controller_shard.py", str(WORKFLOW), "scripts/operator_gate.py"}
LOADED_WHOLE = ("lego/operator/config/crd/", "lego/operator/config/rbac/")
# A test file that declares Ginkgo specs, which only TestControllers runs.
SPECS = re.compile(r"^\s*(?:var _ = )?(?:Describe|DescribeTable|Context|When|It)\(", re.M)


def changed_inputs(previous, head):
    raw = subprocess.check_output(
        ["git", "diff", "--name-only", "--no-renames", "-z", previous, head, "--"])
    patterns = ci_test_inputs.path_filters(WORKFLOW.read_text()).get("push")
    if not patterns:
        raise ValueError(f"{WORKFLOW} lists no push paths")
    return sorted(path for path in (os.fsdecode(p) for p in raw.split(b"\0") if p)
                  if path in EVERYTHING or ci_test_inputs.covered(path, patterns))


def list_packages():
    return backend_gate.list_packages(OPERATOR, ("./...", "github.com/bex-co/bex/lego/types/..."))


def namers(sources, paths, head):
    """{path: {(package, whether the naming file declares Ginkgo specs)}}, from
    the test sources [(package, repository path)] that name paths."""
    tracked = set(subprocess.check_output(["git", "ls-tree", "-r", "-z", "--name-only", head],
                                          text=True).split("\0")) - {""}
    found = {}
    for name, source in sources:
        text = source.read_text(encoding="utf-8", errors="replace")
        specs = bool(SPECS.search(text))
        for value in ci_test_inputs.literals(text):
            named = ci_test_inputs.resolve(value, str(source), str(source.parent), tracked)
            if not named:
                continue
            # resolve() answers a tracked file, or a relative glob some tracked file matches.
            glob = any(ch in named for ch in "*[")
            for path in paths:
                if path == named or (glob and ci_test_inputs.covered(path, [named])):
                    found.setdefault(path, set()).add((name, specs))
    return found


def select(packages, changes, head):
    """(whether the Ginkgo suite runs, the operator packages whose other tests run)."""
    dirs = {name: Path(pkg["Dir"]).resolve().relative_to(Path.cwd()) for name, pkg in packages.items()}
    owners = {directory: name for name, directory in dirs.items()}
    operator = sorted(name for name, directory in dirs.items() if directory.is_relative_to(OPERATOR))
    if EVERYTHING.intersection(changes):
        return True, operator

    production, tested, go_changes, data = set(), set(), [], []
    for path in changes:
        p = Path(path)
        if p.suffix == ".go" and p.parent in owners and "testdata" not in p.parts:
            (tested if p.name.endswith("_test.go") else production).add(owners[p.parent])
            go_changes.append(p)
            continue
        data.append(path)
        owner = next((d for d in p.parents if d in owners), None)
        if owner is not None:
            name = owners[owner]
            embedded = str(p.relative_to(owner)) in packages[name].get("EmbedFiles", [])
            (production if embedded else tested).add(name)

    reached = production | tested
    for name, deps in backend_gate.test_graph(packages):
        if deps & production:
            reached.add(name)
    if go_changes:
        changed_names = {os.fsencode(p.name) for p in go_changes}
        production_changed = any(not p.name.endswith("_test.go") for p in go_changes)
        for name in operator:
            files = [f for field in ("GoFiles", "CgoFiles", "TestGoFiles", "XTestGoFiles")
                     for f in packages[name].get(field, [])]
            if any(backend_gate.reads_source((dirs[name] / f).read_bytes(), changed_names, production_changed)
                   for f in files):
                reached.add(name)
    controller = CONTROLLER in reached or any(p.startswith(LOADED_WHOLE) for p in data)
    sources = [(name, dirs[name] / f) for name in operator
               for f in (*packages[name].get("TestGoFiles", []), *packages[name].get("XTestGoFiles", []))]
    for named in namers(sources, data, head).values() if data else ():
        for name, specs in named:
            reached.add(name)
            controller |= specs and name == CONTROLLER
    if any(not p.endswith(".md") for p in data):
        return controller, operator
    return controller, sorted(reached.intersection(operator))


def main(previous, head):
    changes = changed_inputs(previous, head)
    if not changes:
        return
    controller, run = select(list_packages(), changes, head)
    if controller:
        print("ship-gates: operator — internal/controller's Ginkgo suite", file=sys.stderr)
        print("controller")
    if run:
        short = [name.removeprefix(MODULE) for name in run]
        print(f"ship-gates: operator — the other tests of {len(run)} package{'s' * (len(run) != 1)}:", *short,
              file=sys.stderr)
        print("packages", *run)


if __name__ == "__main__":
    if len(sys.argv) != 3:
        print(__doc__, file=sys.stderr)
        raise SystemExit(2)
    main(*sys.argv[1:])
