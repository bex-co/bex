#!/usr/bin/env python3
"""Warn when main already has a recent CI fix for a file this push's CI fix changes.

A red main is seen by every session at once, so two of them can fix the same
failure. The second to push rebases onto the first's fix, git keeps both when
they do not conflict, and nothing says so: on 2026-12-24 main ended up with the
same row twice in scripts/image-pin-validate.sh.

For each `fix(ci)` commit in <base>..HEAD, this names every `fix(ci)` commit of
the last 12 hours on <base> that changes one of the same files. It cannot tell
a duplicate from a second fix in the same file, so it only warns: /land's gate
prints it, after a rebase too, and ships anyway.

    python3 -B scripts/ci_fix_overlap.py <base> [<head>]

Exits 0 when nothing overlaps, 1 naming each overlap, and 2 when a revision
cannot be read. It reads git objects only.
"""

from __future__ import annotations

import subprocess
import sys

SUBJECT = "fix(ci)"
WINDOW = "12 hours ago"


def ci_fixes(*revisions: str) -> list[tuple[str, str, set[str]]]:
    """(commit, subject, files) of each CI fix `git log` lists for revisions, newest first."""
    log = subprocess.run(
        ["git", "-c", "core.quotePath=false", "log", "--no-merges", "--name-only", "--format=%x00%h %s", *revisions],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    fixes = []
    for entry in log.split("\0")[1:]:
        title, *files = entry.splitlines()
        commit, _, subject = title.partition(" ")
        if subject.startswith(SUBJECT):
            fixes.append((commit, subject, {name for name in files if name}))
    return fixes


def main(argv: list[str]) -> int:
    if len(argv) not in (2, 3):
        print(f"usage: {argv[0]} <base> [<head>]", file=sys.stderr)
        return 2
    base, head = argv[1], argv[2] if len(argv) == 3 else "HEAD"
    try:
        pushed = ci_fixes(f"{base}..{head}")
        landed = ci_fixes(f"--since={WINDOW}", base) if pushed else []
    except subprocess.CalledProcessError as err:
        print(f"ci_fix_overlap: {err.stderr.strip()}", file=sys.stderr)
        return 2
    found = False
    for commit, subject, files in pushed:
        for other, other_subject, other_files in landed:
            if shared := sorted(files & other_files):
                found = True
                print(
                    f"ship-gates: warning: main already has a CI fix in {', '.join(shared)}: {other} {other_subject}\n"
                    f"  Yours is {commit} {subject}. If main's fixes the same failure, drop yours before you push.",
                    file=sys.stderr,
                )
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
