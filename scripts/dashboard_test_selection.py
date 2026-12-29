#!/usr/bin/env python3
"""Choose the dashboard tests ship gate 3 runs for a push.

Reads the push's changed paths under dashboard/ on stdin, one per line, as the
gate lists them, and prints either `full` or the paths, relative to dashboard/,
whose related tests the gate runs. dashboard-test.yml runs the full suite after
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

The gate lists those tests with `vitest list`, leaving out the setup files,
which vitest 5 follows too (w22/163): they start the language loaders, whose
catalogs import every locale, so through them a locale reaches every test. A
changed locale file therefore stands for the files that name one of its
namespaces (`"keyvalue.`), read from its keys, for the files other than the
loaders that import it or a language's catalog, and for itself when a
namespace has no such file.

    git diff --name-only <base>...HEAD -- dashboard | python3 -B scripts/dashboard_test_selection.py
"""

from __future__ import annotations

import os
import pathlib
import re
import sys

DASHBOARD = pathlib.Path("dashboard")
TEST_FILE = re.compile(r"\.(test|spec)\.[cm]?[jt]sx?$")
SOURCE = re.compile(r"\.[cm]?[jt]sx?$")
DISK_READ = re.compile(r"readFileSync|readdirSync|readFile\(|import\.meta\.glob|\?raw\b")
GRAPHQL_NAME = re.compile(r"\b(?:query|mutation|subscription|fragment)\s+(\w+)")
GENERATED = "src/graphql/documents"
LOCALE = re.compile(r"^src/(?:features/[^/]+/|common/)locales/[^/]+\.ts$")
CATALOG = re.compile(r"^src/i18n/resources-[^/]+\.ts$")
# The language loaders, in the browser and on the server, and the setup that
# starts them: every page reaches a catalog through them.
LOADERS = ("src/i18n/", "src/test/setup.ts")
NAMESPACE = re.compile(r"""(?:^|[{,])\s*["']([A-Za-z]\w*)\.[^"'\s]+["']\s*:""", re.M)
# A static import or re-export of a value: `import type` and `import()` are
# no edge of the graph vitest walks from a changed file.
VALUE_IMPORT = re.compile(r"""^\s*(?:import|export)\s+(?!type\b)(?:[^"';]*?\bfrom\s*)?["']([^"']+)["']""", re.M)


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


def imported(root: pathlib.Path, path: pathlib.Path, text: str) -> set[str]:
    """The files under root that this file imports a value from, without extensions."""
    found = set()
    for spec in VALUE_IMPORT.findall(text):
        if spec.startswith("@/"):
            target = root / "src" / spec[2:]
        elif spec.startswith("."):
            target = path.parent / spec
        else:
            continue
        found.add(SOURCE.sub("", os.path.relpath(target, root)))
    return found


def locale_users(root: pathlib.Path, sources: dict[pathlib.Path, str], locales: list[str]) -> list[str]:
    """The files a changed locale file stands for in `vitest related`.

    The files that name one of its namespaces and those that import it or a
    language's catalog (src/i18n/resources-*.ts), never another locale file, a
    catalog or a loader, and the locale file itself when a namespace of it has
    no file naming it.
    """
    rel = {path: path.relative_to(root).as_posix() for path in sources}
    readers = {path: text for path, text in sources.items() if not LOCALE.match(rel[path]) and not CATALOG.match(rel[path])}
    targets = {SOURCE.sub("", p) for p in [*locales, *filter(CATALOG.match, rel.values())]}
    chosen = {
        rel[path] for path, text in readers.items()
        if (TEST_FILE.search(path.name) or not rel[path].startswith(LOADERS)) and imported(root, path, text) & targets
    }
    for locale in locales:
        for namespace in sorted(set(NAMESPACE.findall((root / locale).read_text()))):
            named = re.compile(r"[\"'`]%s\." % re.escape(namespace))
            chosen |= {rel[path] for path, text in readers.items() if named.search(text)} or {locale}
    return sorted(chosen)


def select(changed: list[str], root: pathlib.Path = DASHBOARD) -> list[str] | None:
    """None for the full suite, else the files to pass to `vitest related`."""
    rel = [p[len("dashboard/"):] for p in changed if p.startswith("dashboard/")]
    if any(not p.startswith("src/") or p.startswith("src/test/") for p in rel):
        return None
    present = [p for p in rel if (root / p).is_file()]
    sources = read_sources(root)
    locales = [p for p in present if LOCALE.match(p)]
    chosen = {p for p in present if not p.endswith(".graphql") and p not in locales} | set(disk_readers(root, sources))
    if locales:
        chosen.update(locale_users(root, sources, locales))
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
