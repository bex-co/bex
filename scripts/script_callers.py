#!/usr/bin/env python3
"""Every script under scripts/ is run by something, or registered as a manual tool.

A script nobody runs rots unseen: of 26 found on 2026-12-22, three checked
work long finished and at least five no longer matched the code. So each .sh,
.py and .mjs file under scripts/ but the tests is one of:

  - reached from outside scripts/ (a workflow, a skill, code), directly or
    through other scripts that are;
  - in scripts/manual-scripts.txt, with the date to review it by and when a
    person runs it. What a registered script calls needs no entry.

Its own test is no caller, and a runbook is none either: neither says that
anyone still needs it. A one-off belongs in neither place: do not commit it.

A caller is a file whose code names the script (comment lines aside), by file
name, by Python import, or by a name composed from a variable
(`measure-sandbox-${LEG}.sh`). Naming is weaker than running: a script only
printed in a message passes.

usage:
  script_callers.py                # the whole registry (scripts.yml)
  script_callers.py --base BASE    # only scripts added since BASE (ship-gates.sh)
"""
import argparse
import collections
import datetime
import fnmatch
import os
import re
import subprocess
import sys

SELF = "scripts/script_callers.py"  # its examples are no callers
REGISTRY = "scripts/manual-scripts.txt"
MAX_DAYS = 366
ADVICE = (
    "A one-off is not committed: keep it in a temp dir. A check of behavior is a test. A tool a person "
    f"will run again goes in {REGISTRY}, with a review date and when to run it."
)
SCRIPT = re.compile(r"^scripts/.*\.(sh|py|mjs)$")
TEST = re.compile(r"(^|/)(test_[^/]*\.py|[^/]*\.test\.(sh|mjs))$")
NAME = re.compile(r"[\w.*${}-]+\.(?:sh|py|mjs)\b")
IMPORT = re.compile(r"^\s*(?:from\s+([\w.]+)\s+import|import\s+([\w., ]+))")
VARIABLE = re.compile(r"\$\{[^}]*\}|\$\w+")


def git(*args, ok=(0,)):
    done = subprocess.run(["git", *args], capture_output=True, text=True, errors="replace")
    if done.returncode not in ok:
        sys.exit(f"script-callers: git {args[0]} failed: {done.stderr.strip()}")
    return done.stdout


def names_by_file():
    """File name patterns each tracked file's code names, prose files but the skills' left out."""
    # No \b: git grep -E has none on macOS, where every new script then read as uncalled.
    pattern = r"\.(sh|py|mjs)([^[:alnum:]_]|$)|^[[:space:]]*(import|from) "
    lines = git("grep", "-IzE", pattern, "--", ".", ":!.pm", ":!docs", ":!*.md", f":!{REGISTRY}",
                f":!{SELF}", ok=(0, 1))
    lines += git("grep", "-IzE", pattern, "--", ":(glob).claude/skills/**/*.md", ok=(0, 1))
    found = collections.defaultdict(set)
    for line in lines.splitlines():
        path, _, text = line.partition("\0")
        if not path.endswith(".md") and re.match(r"\s*(#|//|\*)", text):
            continue
        for name in NAME.findall(text):
            name = VARIABLE.sub("*", name)
            if not name.startswith("*."):  # a variable alone names nothing
                found[path].add(name)
        imported = IMPORT.match(text) if path.endswith(".py") else None
        if imported:
            for module in (imported[1] or imported[2]).split(","):
                if module.strip():
                    found[path].add(module.split()[0].split(".")[-1] + ".py")
    return found


def reach(names, targets, start):
    """The targets reached from the files in start, by file name alone: same-named scripts are reached together."""
    by_name = collections.defaultdict(set)
    for path in targets:
        by_name[os.path.basename(path)].add(path)
    live, queue = set(), list(start)
    while queue:
        path = queue.pop()
        for name in names.get(path, ()):
            matches = fnmatch.filter(by_name, name) if "*" in name else [name]
            for script in set().union(*(by_name.get(m, set()) for m in matches)) - live - {path}:
                live.add(script)
                queue.append(script)
    return live


def registry():
    """path -> (review date, use), and the lines that are no entry."""
    entries, bad = {}, []
    with open(REGISTRY, encoding="utf-8") as f:
        for number, line in enumerate(f, 1):
            if not line.strip() or line.startswith("#"):
                continue
            try:
                date, path, use = line.split(None, 2)
                if path in entries:
                    raise ValueError
                entries[path] = (datetime.date.fromisoformat(date), use.strip())
            except ValueError:
                bad.append(f"{REGISTRY}:{number}: want one `YYYY-MM-DD scripts/<path> <when to run it>` per script")
    return entries, bad


def is_script(path):
    return bool(SCRIPT.match(path)) and not TEST.search(path)


def problems(base=None, today=None):
    today = today or datetime.date.today()
    if base:
        added = set(filter(is_script, git("diff", "--name-only", "--diff-filter=A", "--no-renames",
                                          f"{base}...HEAD", "--", "scripts").splitlines()))
        if not added:
            return []  # no script added: skip the whole tree's grep, 1.4 s of every gate run (w37/m1143)
    targets = set(filter(is_script, git("ls-files", "-z").split("\0")))
    names = names_by_file()
    entries, bad = registry()
    live = reach(names, targets, [p for p in names if not p.startswith("scripts/")])
    manual = reach(names, targets, entries)
    orphans = targets - live - manual - set(entries)
    if base:
        orphans &= added
    found = [f"{path}: nothing runs it. {ADVICE}" for path in sorted(orphans)]
    if base:
        return found
    found += bad
    for path, (date, _) in entries.items():
        if path not in targets:
            found.append(f"{REGISTRY}: {path} is no script here; remove its entry")
        elif path in live:
            found.append(f"{REGISTRY}: something runs {path} now; remove its entry")
        elif date < today:
            found.append(f"{REGISTRY}: {path} was due for review on {date}: delete the script if nobody needs it, "
                         "or check that it still works and set a new date")
        elif (date - today).days > MAX_DAYS:
            found.append(f"{REGISTRY}: {path} is reviewed at least once a year; {date} is too far")
    return found


def main():
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("--base", help="judge only the scripts added since this ref")
    os.chdir(git("rev-parse", "--show-toplevel").strip())
    found = problems(parser.parse_args().base)
    for problem in found:
        print(f"script-callers: {problem}", file=sys.stderr)
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
