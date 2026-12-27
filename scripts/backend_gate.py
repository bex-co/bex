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
"""Select backend test packages for ship-gates.sh, from the detached candidate.

backend-test.yml splits the suite the same way (`--ci`):

    python3 -B scripts/backend_gate.py --ci unit                 # packages that need no service
    python3 -B scripts/backend_gate.py --ci integration N TOTAL  # shard N (from 1) of the rest
    python3 -B scripts/backend_gate.py --record GO_TEST_LOG      # re-record per-package seconds

The packages that need Postgres, OpenFGA, OpenBao, Loki or promtool share one
set of services, four at a time, each test binary on a database of its own
(`go test -p 4 -exec testdb`, w22/m1209), and they are the slow part.
Each integration shard gets its own services and a share of those packages,
balanced longest-first by the seconds in backend_test_seconds.json; a package
with no recorded time counts as the median. Every shard computes the same
split, which covers each such package once.
"""

import json
import os
from pathlib import Path
import re
import statistics
import subprocess
import sys

import ci_test_inputs

BACKEND = Path("lego/backend")
WORKFLOW = Path(".github/workflows/backend-test.yml")
SHARED = ("lego/types/", "deploy/gitops/authz/", "lego/backend/internal/testenv/",
          "lego/backend/internal/rendertest/", "lego/backend/internal/validationcorpus/")
TIMES = Path(__file__).resolve().parent / "backend_test_seconds.json"
MODULE = "github.com/bex-co/bex/lego/backend/"
GATES = {"scripts/ship-gates.sh", "scripts/backend-test-deps.sh", "scripts/lib/docker-pull.sh",
         "scripts/backend_gate.py", "scripts/ci_test_inputs.py", str(WORKFLOW)}


def changed_inputs(previous, head):
    """Only ordinary backend Go files can be attributed to individual packages."""
    raw = subprocess.check_output(
        ["git", "diff", "--name-only", "--no-renames", "-z", previous, head, "--"])
    paths = [os.fsdecode(p) for p in raw.split(b"\0") if p]
    filters = ci_test_inputs.path_filters(WORKFLOW.read_text())
    if not filters.get("push"):
        return None
    changed = set()
    for path in paths:
        if path in GATES or path.startswith(SHARED):
            return None
        if path.startswith("lego/backend/"):
            if not path.endswith(".go") or "/testdata/" in path:
                return None
            changed.add(Path(path))
        elif ci_test_inputs.covered(path, filters["push"]):
            return None
    return changed


def list_packages(module=BACKEND, patterns=("./...",)):
    """go list of the packages patterns match, from module, by import path."""
    fields = "Dir,ImportPath,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,Imports,TestImports,XTestImports,EmbedFiles"
    raw = subprocess.check_output(["go", "list", "-json=" + fields, *patterns],
                                  cwd=module, text=True, env=dict(os.environ, GOWORK="off"))
    decoder = json.JSONDecoder()
    packages = {}
    pos = 0
    while pos < len(raw):
        if raw[pos].isspace():
            pos += 1
            continue
        pkg, pos = decoder.raw_decode(raw, pos)
        name = pkg["ImportPath"]
        if not name or name in packages or any(c.isspace() for c in name):
            raise ValueError(f"unexpected go list package: {name!r}")
        packages[name] = pkg
    if not packages:
        raise ValueError(f"go list returned no packages in {module}")
    return packages


def test_graph(packages):
    """Include the root's internal/external tests, never an imported package's tests."""
    for name, pkg in packages.items():
        pending = [name, *pkg.get("TestImports", []), *pkg.get("XTestImports", [])]
        deps = set()
        while pending:
            dep = pending.pop()
            if dep in packages and dep not in deps:
                deps.add(dep)
                pending.extend(packages[dep].get("Imports", []))
        yield name, deps


def reads_source(source, changed_names, production_changed):
    """Contract tests also walk and parse siblings without importing them."""
    if b"parser.ParseDir(" in source and b'".."' in source:
        # Unlike the other source scans, unfiltered ParseDir reads tests too.
        if production_changed or b", nil, 0)" in source:
            return True
    if b".go" not in source:
        return False
    if production_changed and b'.go"' in source:
        if b"WalkDir(" in source or (b"filepath.Glob(" in source and b'".."' in source):
            return True
    return b".." in source and not changed_names.isdisjoint(re.findall(rb'[\w.-]+\.go', source))


def partition(packages, changes):
    owners = {}
    needs_services = set()
    serial_tests = set()
    readers = set()
    changed_names = {os.fsencode(p.name) for p in changes or ()}
    production = {p for p in changes or () if not p.name.endswith("_test.go")}
    for name, pkg in packages.items():
        directory = Path(pkg["Dir"])
        relative = directory.resolve().relative_to(Path.cwd())
        owners[relative] = name
        if relative == BACKEND / "internal/testenv":
            needs_services.add(name)
        for field in ("GoFiles", "CgoFiles", "TestGoFiles", "XTestGoFiles"):
            for filename in pkg.get(field, []):
                source = (directory / filename).read_bytes()
                if b"BEX_TEST_" in source or b"promtool" in source:
                    if field.endswith("TestGoFiles"):
                        serial_tests.add(name)
                    else:
                        needs_services.add(name)
                if changed_names and name not in readers and reads_source(source, changed_names, bool(production)):
                    readers.add(name)

    if changes and not all(p.parent in owners for p in changes):
        changes = None  # e.g. a whole package disappeared
    changed = {owners[p.parent] for p in production} if changes else set()
    # A package's test files are never linked into its importers.
    readers.update(owners[p.parent] for p in changes or ())
    parallel, serial, reused = [], [], []
    for name, deps in test_graph(packages):
        if changes is not None and not (deps & changed or name in readers):
            reused.append(name)
        elif name in serial_tests or deps & needs_services:
            serial.append(name)
        else:
            parallel.append(name)
    if sorted(parallel + serial + reused) != sorted(packages):
        raise ValueError("incomplete or overlapping backend test plan")
    return parallel, serial, reused


def shard(names, seconds, total):
    """Longest first onto the least loaded shard; ties go to the lower shard."""
    recorded = [value for value in seconds.values() if value > 0]
    default = statistics.median(recorded) if recorded else 1.0
    weight = {name: seconds.get(name.removeprefix(MODULE), default) for name in names}
    shards, load = [[] for _ in range(total)], [0.0] * total
    for name in sorted(names, key=lambda name: (-weight[name], name)):
        i = load.index(min(load))
        shards[i].append(name)
        load[i] += weight[name]
    return shards


def record(log):
    """Per-package seconds from `go test` output (a CI log's lines will do)."""
    found = re.findall(r"(?m)\b(?:ok|FAIL)\s+" + re.escape(MODULE) + r"(\S+)\s+([0-9.]+)s\b", log)
    TIMES.write_text(json.dumps({name: float(value) for name, value in sorted(found)}, indent=1) + "\n")


def ci(argv):
    if argv == ["unit"]:
        group = 0
    elif argv[:1] == ["integration"] and len(argv) == 3 and 1 <= int(argv[1]) <= int(argv[2]):
        group = int(argv[1])
    else:
        print(__doc__, file=sys.stderr)
        return 2
    parallel, serial, _ = partition(list_packages(), None)
    chosen = parallel if group == 0 else shard(serial, json.loads(TIMES.read_text()), int(argv[2]))[group - 1]
    print("\n".join(sorted(chosen)))
    return 0


def main(previous, head):
    changes = None
    if previous:
        try:
            changes = changed_inputs(previous, head)
        except (OSError, ValueError, subprocess.CalledProcessError):
            # The pre-rebase commit may have been pruned.
            pass
    if changes == set():
        print(f"ship-gates: backend inputs unchanged since passing run ({previous[:10]})"
              " — reusing cached result", file=sys.stderr)
        print("reuse")
        return

    packages = list_packages()
    parallel, serial, reused = partition(packages, changes)
    if reused:
        print(f"ship-gates: reusing {len(reused)} backend packages from {previous[:10]}:",
              *reused, file=sys.stderr)
        print("reuse")
    else:
        print("full")
    for phase, group in (("parallel", parallel), ("serial", serial)):
        if group:
            print(f"ship-gates: {phase} backend tests ({len(group)}):", *group, file=sys.stderr)
            print(phase, *group)


if __name__ == "__main__":
    if sys.argv[1:2] == ["--ci"]:
        raise SystemExit(ci(sys.argv[2:]))
    if sys.argv[1:2] == ["--record"] and len(sys.argv) == 3:
        record(Path(sys.argv[2]).read_text())
        raise SystemExit(0)
    main(*sys.argv[1:])
