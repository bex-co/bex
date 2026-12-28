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
#
#     python3 -B scripts/go_lint_gate.py --lint GOLANGCI_LINT BASE MODULE PATTERN ...
#
# runs one lint line at HEAD, the checked-out tree, and exits 1 on an issue the
# push adds. It reads every issue in the packages, not golangci-lint's own
# --new-from-merge-base, which keeps only those on changed lines: gocyclo
# reports a function on its `func` line, so one that outgrew the limit in its
# body passed here and turned main red (3c2df6e48d, w4/871). Reading them all
# costs nothing, as golangci-lint finds them all either way. Only when there
# are some are the packages they are in linted at the merge base too, with the
# linters that reported them, and an issue already there is a warning.
#
#     python3 -B scripts/go_lint_gate.py --relint PASSED HEAD <PLAN
#
# prints, of the plan on stdin (the lines of the first form), the lint lines of
# each module whose .golangci.yml, or the pinned golangci-lint version, is not
# at HEAD what it was at PASSED. PASSED is the commit where the push's own change
# passed before a clean rebase, so what differs came with the rebase (w6/458).

import collections
import json
import os
import re
import signal
import subprocess
import sys
import tempfile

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


# Where the golangci-lint version is pinned: `make golangci-lint` installs the
# Makefile's, which builds the .custom-gcl.yml one that lints.
VERSION_PINS = {"lego/operator/Makefile": r"^GOLANGCI_LINT_VERSION\b.*", "lego/operator/.custom-gcl.yml": r"^version:.*"}


def relint(plan, passed, head):
    """The plan's lint lines for the modules judged by other rules at head than at passed."""
    def show(commit, path):  # "" for a missing file or commit, so a commit git no longer has lints again
        return subprocess.run(["git", "show", f"{commit}:{path}"], capture_output=True, text=True).stdout

    def version(commit):
        return [re.findall(pin, show(commit, path), re.MULTILINE) for path, pin in VERSION_PINS.items()]

    every = version(passed) != version(head)
    kept = []
    for line in plan:
        if line.startswith("lint "):
            module = line.split()[1]
            config = f"lego/{module}/.golangci.yml"
            if every or show(passed, config) != show(head, config):
                kept.append(line)
                print(f"ship-gates: go lint — golangci-lint runs again on lego/{module}: its",
                      "pinned version" if every else ".golangci.yml", f"changed since {passed[:10]}", file=sys.stderr)
    return kept


# Reported beside the linters, but --enable-only refuses their names.
NOT_LINTERS = {"typecheck", "gci", "gofmt", "gofumpt", "goimports", "golines", "swaggo"}
LISTED = "{{if or .GoFiles .CgoFiles .TestGoFiles .XTestGoFiles}}{{.Dir}}{{end}}"


def run(*args, **kwargs):
    """Run a command to its end, and stop it when this process is told to stop."""
    with subprocess.Popen(args, **kwargs) as child:
        try:
            return child.communicate()[0], child.returncode
        except BaseException:
            child.terminate()
            raise


def issues(tool, module_dir, patterns, *flags, show):
    """golangci-lint's issues in the packages, uncapped. show: print its report too."""
    # A package whose every file a build tag excludes (test/e2e) has nothing to
    # lint, and golangci-lint refuses one named outright. It takes directories,
    # not import paths.
    listed, code = run("go", "list", "-e", "-f", LISTED, *patterns, cwd=module_dir, stdout=subprocess.PIPE, text=True)
    if code:
        sys.exit(f"ship-gates: go list failed in {module_dir} (exit {code})")
    dirs = [d for d in listed.splitlines() if d]
    if not dirs:
        return []
    with tempfile.TemporaryDirectory() as tmp:
        report = os.path.join(tmp, "issues.json")
        text = ["--output.text.path=stdout"] if show else []
        out = sys.stderr if show else subprocess.DEVNULL
        _, code = run(tool, "run", "--max-issues-per-linter=0", "--max-same-issues=0", f"--output.json.path={report}",
                      *text, *flags, *dirs, cwd=module_dir, stdout=out)
        if code not in (0, 1):
            sys.exit(f"ship-gates: golangci-lint could not run in {module_dir} (exit {code})")
        try:
            with open(report) as f:
                found = json.load(f)["Issues"] or []
        except (OSError, ValueError):
            found = None
    if found is None or (code and not found):
        sys.exit(f"ship-gates: golangci-lint exited {code} in {module_dir} without a report of its issues")
    return found


def package(issue):
    return "./" + os.path.dirname(issue["Pos"]["Filename"])


def added(head, base):
    """The issues in head that base does not have. An issue is known by its
    package, linter and message without the numbers (a line, a count, a
    complexity), so one that only moved, or a function already over the limit,
    is not new; of two alike, the second is."""
    def key(issue):
        return package(issue), issue["FromLinter"], re.sub(r"\d+", "#", issue["Text"])

    more = collections.Counter(map(key, head)) - collections.Counter(map(key, base))
    return [issue for issue in head if key(issue) in more]


def lint(tool, base, module, *patterns):
    head = issues(tool, f"lego/{module}", patterns, show=True)
    if not head:
        return 0
    merge_base = subprocess.run(["git", "merge-base", base, "HEAD"], check=True, capture_output=True,
                                text=True).stdout.strip()
    print(f"ship-gates: checking which of these lego/{module} has at the merge base {merge_base[:10]}", file=sys.stderr)
    with tempfile.TemporaryDirectory() as tmp:
        archive = os.path.join(tmp, "lego.tar")
        subprocess.run(["git", "archive", "-o", archive, merge_base, "lego"], check=True)
        subprocess.run(["tar", "-xf", archive, "-C", tmp], check=True)
        module_dir = os.path.join(tmp, "lego", module)
        packages = [p for p in sorted(set(map(package, head))) if os.path.isdir(os.path.join(module_dir, p))]
        linters = {issue["FromLinter"] for issue in head}
        only = [] if linters & NOT_LINTERS else ["--enable-only=" + ",".join(sorted(linters))]
        new = added(head, issues(tool, module_dir, packages, *only, show=False) if packages else [])
    if not new:
        print(f"ship-gates: warning: lego/{module} already has the issues above at the merge base; "
              "this push adds none", file=sys.stderr)
        return 0
    print(f"ship-gates: golangci-lint found issues this push adds to lego/{module}: fix them and amend",
          file=sys.stderr)
    for issue in new:
        print(f"  lego/{module}/{issue['Pos']['Filename']}:{issue['Pos']['Line']}: {issue['Text']} "
              f"({issue['FromLinter']})", file=sys.stderr)
    return 1


if __name__ == "__main__":
    if len(sys.argv) > 5 and sys.argv[1] == "--lint":
        signal.signal(signal.SIGTERM, lambda *_: sys.exit(143))
        sys.exit(lint(*sys.argv[2:]))
    if len(sys.argv) == 4 and sys.argv[1] == "--relint":
        print(*relint(sys.stdin.read().splitlines(), *sys.argv[2:]), sep="\n")
        sys.exit()
    if len(sys.argv) != 3 or sys.argv[1].startswith("-"):
        sys.exit("usage: go_lint_gate.py BASE HEAD | --lint GOLANGCI_LINT BASE MODULE PATTERN ... | --relint PASSED HEAD <PLAN")
    main(*sys.argv[1:])
