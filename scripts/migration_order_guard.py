#!/usr/bin/env python3
"""Refuse a push that adds a backend migration numbered below its base's highest,
or that carries a down migration.

golang-migrate records one schema version per database and `Migrate()`'s
`m.Up()` applies only the migrations numbered above it. A migration that
reaches main with a number at or below one main already carries is applied by
every fresh database (CI, each dev-N), so every suite stays green, and skipped
for good by every database already past that number, production included.
0283_audit_source_ip_user_agent reached main after 0284_cron_minimum had been
pinned, production never ran it, and the workspace audit log answered 500
while every audit row was dropped (w4/701). A branch that rebases over a newer
migration keeps its old number, so nothing else catches this.

Every `NNNN_*.up.sql` under lego/backend/internal/store/migrations that <head>
has and <base> does not must number above the highest migration on <base>.

A migration is that one file: the schema only moves forward, and a bad
migration is repaired by a newer one (w22/m1224). Production never ran a
`.down.sql`, so <head> holds none.

    python3 -B scripts/migration_order_guard.py <base> [<head>]

Exits 0 when every added migration numbers above the base's highest and <head>
holds no down migration, 1 naming each one that breaks either, and 2 when a
revision cannot be read. It reads git objects only, so it never depends on the
working tree.
"""

from __future__ import annotations

import re
import subprocess
import sys

MIGRATIONS = "lego/backend/internal/store/migrations/"
UP = re.compile(r"^(\d+)_.*\.up\.sql$")


def files(rev: str) -> list[str]:
    """The file names in the migrations directory at rev."""
    out = subprocess.run(
        ["git", "ls-tree", "--name-only", rev, "--", MIGRATIONS],
        check=True, capture_output=True, text=True,
    ).stdout
    return [path.rsplit("/", 1)[-1] for path in out.splitlines()]


def migrations(names: list[str]) -> dict[str, int]:
    """The up migrations among names, file name -> version."""
    return {name: int(match.group(1)) for name in names if (match := UP.match(name))}


def check(base: str, head: str = "HEAD") -> tuple[str | None, list[str], list[str]]:
    """(the base's highest migration, the added migrations numbered at or below
    it, the down migrations at head, which must not exist)."""
    names = files(head)
    down = sorted(name for name in names if name.endswith(".down.sql"))
    before = migrations(files(base))
    if not before:
        return None, [], down
    highest = max(before, key=lambda name: (before[name], name))
    low = sorted(name for name, version in migrations(names).items() if name not in before and version <= before[highest])
    return highest, low, down


def main(argv: list[str]) -> int:
    if len(argv) not in (2, 3):
        print("usage: migration_order_guard.py <base> [<head>]", file=sys.stderr)
        return 2
    base, head = argv[1], argv[2] if len(argv) == 3 else "HEAD"
    try:
        highest, low, down = check(base, head)
    except subprocess.CalledProcessError as err:
        print(f"migration_order_guard: cannot read {base} or {head}: {err.stderr.strip()}", file=sys.stderr)
        return 2
    for name in down:
        print(
            f"migration_order_guard: {MIGRATIONS}{name} is a down migration; delete it and keep the .up.sql alone. "
            "The schema only moves forward: production never runs a down, and a bad migration is repaired by a newer one (w22/m1224)",
            file=sys.stderr,
        )
    if low:
        number = UP.match(highest).group(1)
        for name in low:
            print(f"migration_order_guard: {MIGRATIONS}{name} numbers at or below {highest}, the highest migration on {base}", file=sys.stderr)
        print(
            f"migration_order_guard: renumber above {number}; a lower number is skipped on any database already past it "
            "(golang-migrate applies only versions above the one it recorded, w4/701)",
            file=sys.stderr,
        )
    return 1 if low or down else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv))
