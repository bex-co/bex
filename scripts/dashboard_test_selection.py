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
such test is always selected. Nor can it see who uses a .graphql file: the code
generated from it is ignored by git, and its index re-exports every document, so
the files that name one of its documents stand in for it. A change outside src/,
or to the shared test setup under src/test/, can reach any test, so it selects
the full suite. The gate also lists the backend's GraphQL schema, which only
changes types: `yarn lint` checks those.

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
GRAPHQL_NAME = re.compile(r"\b(?:query|mutation|subscription|fragment)\s+(\w+)")
GENERATED = "src/graphql/documents"


def read_sources(root: pathlib.Path) -> dict[pathlib.Path, str]:
    """The text of every script file under src/."""
    return {path: path.read_text(errors="replace") for path in sorted((root / "src").rglob("*")) if SOURCE.search(path.name)}


def disk_readers(root: pathlib.Path, sources: dict[pathlib.Path, str]) -> list[str]:
    """Test files under src/ that read a file from disk, themselves or through a helper."""
    helpers = {path.name.split(".")[0] for path, text in sources.items() if not TEST_FILE.search(path.name) and DISK_READ.search(text)}
    via_helper = re.compile(r"[\"'][^\"']*/(?:%s)(?:\.[cm]?[jt]sx?)?[\"']" % "|".join(map(re.escape, helpers))) if helpers else None
    return [
        path.relative_to(root).as_posix()
        for path, text in sources.items()
        if TEST_FILE.search(path.name) and (DISK_READ.search(text) or (via_helper and via_helper.search(text)))
    ]


def document_users(root: pathlib.Path, sources: dict[pathlib.Path, str], files: list[str]) -> list[str] | None:
    """Files that name a document generated from these .graphql files; None when none was generated.

    A generated document carries the fragments it spreads, so a fragment's
    change reaches the operations of other files.
    """
    names = {name for file in files for name in GRAPHQL_NAME.findall((root / file).read_text())}
    generated = {path: text for path, text in sources.items() if path.parent == root / GENERATED}
    documents = [path.stem for path, text in generated.items() if names.intersection(re.findall(r'"value":"(\w+)"', text))]
    if not documents:
        return None
    named = re.compile(r"\b(?:%s)\b" % "|".join(documents))
    return [
        path.relative_to(root).as_posix()
        for path, text in sources.items()
        if (root / "src/graphql") not in path.parents and named.search(text)
    ]


def select(changed: list[str], root: pathlib.Path = DASHBOARD) -> list[str] | None:
    """None for the full suite, else the files to pass to `vitest related`."""
    rel = [p[len("dashboard/"):] for p in changed if p.startswith("dashboard/")]
    if any(not p.startswith("src/") or p.startswith("src/test/") for p in rel):
        return None
    present = [p for p in rel if (root / p).is_file()]
    sources = read_sources(root)
    chosen = {p for p in present if not p.endswith(".graphql")} | set(disk_readers(root, sources))
    documents = [p for p in present if p.endswith(".graphql")]
    if documents:
        users = document_users(root, sources, documents)
        if users is None:
            return None
        chosen.update(users)
    return sorted(chosen)


def main() -> int:
    changed = [line.strip() for line in sys.stdin if line.strip()]
    chosen = select(changed)
    print("full" if chosen is None else "\n".join(chosen))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
