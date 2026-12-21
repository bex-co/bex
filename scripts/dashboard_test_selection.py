#!/usr/bin/env python3
"""Choose the dashboard tests ship gate 3 runs for a push.

Reads the push's changed paths under dashboard/ on stdin, one per line, as the
gate lists them, and prints either `full` or the paths, relative to dashboard/,
to hand to `vitest related --run`. dashboard-test.yml runs the full suite after
every push, so the gate only has to catch what this push can break, fast: the
full suite takes about five minutes on a laptop, a related run seconds.

`vitest related` follows the import graph from the changed files. It cannot see
a test that reads a file from disk (readFileSync, a `?raw` import, a glob, or
through a helper such as src/test/go-source.ts that reads ../lego), so every
such test is always selected. A change outside src/, or to the shared test setup under
src/test/, can reach any test, so it selects the full suite.

    git diff --name-only <base>...HEAD -- dashboard | python3 -B scripts/dashboard_test_selection.py
"""

from __future__ import annotations

import pathlib
import re
import sys

DASHBOARD = pathlib.Path("dashboard")
TEST_FILE = re.compile(r"\.(test|spec)\.[cm]?[jt]sx?$")
SOURCE = re.compile(r"\.[cm]?[jt]sx?$")
DISK_READ = re.compile(r"readFileSync|readdirSync|readFile\(|import\.meta\.glob|\?raw\b")


def disk_readers(root: pathlib.Path) -> list[str]:
    """Test files under src/ that read a file from disk, themselves or through a helper."""
    sources = {path: path.read_text(errors="replace") for path in sorted((root / "src").rglob("*")) if SOURCE.search(path.name)}
    helpers = {path.name.split(".")[0] for path, text in sources.items() if not TEST_FILE.search(path.name) and DISK_READ.search(text)}
    via_helper = re.compile(r"[\"'][^\"']*/(?:%s)(?:\.[cm]?[jt]sx?)?[\"']" % "|".join(map(re.escape, helpers))) if helpers else None
    return [
        path.relative_to(root).as_posix()
        for path, text in sources.items()
        if TEST_FILE.search(path.name) and (DISK_READ.search(text) or (via_helper and via_helper.search(text)))
    ]


def select(changed: list[str], root: pathlib.Path = DASHBOARD) -> list[str] | None:
    """None for the full suite, else the files to pass to `vitest related`."""
    rel = [p[len("dashboard/"):] for p in changed if p.startswith("dashboard/")]
    if any(not p.startswith("src/") or p.startswith("src/test/") for p in rel):
        return None
    present = [p for p in rel if (root / p).is_file()]
    return sorted(set(present) | set(disk_readers(root)))


def main() -> int:
    changed = [line.strip() for line in sys.stdin if line.strip()]
    chosen = select(changed)
    print("full" if chosen is None else "\n".join(chosen))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
