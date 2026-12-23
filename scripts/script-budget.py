#!/usr/bin/env python3
"""Hold the code under scripts/ to a line budget that only goes down.

Scripts grow by accretion: each incident adds a check, nothing removes one
(scripts/ went from 205 files to 562 between 2026-10-01 and 2026-12-22). A
push that adds code while scripts/ is over LIMIT is refused: delete or merge
a script, or put the check where it needs no script (a Go test, an admission
policy, one source for two values).

Counted: lines of tracked .sh, .py and .mjs files under scripts/ that are
neither blank nor a whole-line comment. Tests (*.test.*, test_*.py) are free,
so a check never competes with the test that proves it can fail.

A push is judged by its own change, from the merge base. One that adds no
code passes even over LIMIT: two pushes that each fit can exceed it together,
and that must not stop everyone else.

usage: script-budget.py BASE [HEAD]
"""
import re
import subprocess
import sys

# Lower it when scripts/ shrinks. This check refuses a push that raises it.
LIMIT = 67_600

SELF = "scripts/script-budget.py"
COUNTED = ["scripts/*.sh", "scripts/*.py", "scripts/*.mjs",
           ":(exclude,glob)scripts/**/*.test.*", ":(exclude,glob)scripts/**/test_*.py"]


def git(*args, ok=(0,)):
    done = subprocess.run(["git", *args], capture_output=True, text=True)
    if done.returncode not in ok:
        sys.exit(f"script-budget: git {args[0]} failed: {done.stderr.strip()}")
    return done.stdout


def lines(rev):
    # git grep exits 1 when nothing matches.
    out = git("grep", "-cvE", r"^[[:space:]]*(#|//|$)", rev, "--", *COUNTED, ok=(0, 1))
    return sum(int(line.rsplit(":", 1)[1]) for line in out.splitlines())


def limit(rev):
    """LIMIT as rev has it, or None before this file existed."""
    if not git("ls-tree", "--name-only", rev, "--", SELF):
        return None
    found = re.search(r"^LIMIT = ([\d_]+)$", git("show", f"{rev}:{SELF}"), re.M)
    if not found:
        sys.exit(f"script-budget: {SELF} at {rev} has no `LIMIT = N` line")
    return int(found.group(1))


def problem(base, head):
    base = git("merge-base", base, head).strip()
    before, after = limit(base), limit(head)
    if after is None:
        return f"{SELF} is gone; the budget stays" if before is not None else None
    if before is not None and after > before:
        return f"LIMIT rises from {before} to {after}; it only goes down"
    old, new = lines(base), lines(head)
    if new > after and new > old:
        return (f"scripts/ holds {new} lines of code, over its {after}-line budget, and this push adds "
                f"{new - old}: delete or merge a script, or put the check in a Go test, an admission "
                "policy or a single source of truth (tests are not counted)")
    return None


if __name__ == "__main__":
    if len(sys.argv) not in (2, 3):
        sys.exit(__doc__.rsplit("\n\n", 1)[1].strip())
    found = problem(sys.argv[1], sys.argv[2] if len(sys.argv) == 3 else "HEAD")
    if found:
        sys.exit(f"script-budget: {found}")
