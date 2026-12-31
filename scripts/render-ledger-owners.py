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
"""render-ledger-owners.py — every gap or partial row in the Render ledgers names live work.

    python3 scripts/render-ledger-owners.py [--root DIR] [ledger ...]

Reads docs/render-artifacts/docs-pages.md, render-changelog.md and
dashboard-operations.md (or the ledgers given, relative to the root), and judges
each table row whose Disposition is `gap` or `partial` against the .pm board with
scripts/lib/parity_ledger_owners.py. It fails, naming the ledger, the row and
each pointer's state, when a gap has no open or blocked owner, or a partial has
neither one nor an ADR018 row that records the divergence (nor a DO_NOT_DO.md or
#AUTH- anchor). Offline: the weekly drift jobs re-read Render; this reads only
the repository, so it also fails the change that closes a row's last owner.
"""

from __future__ import annotations

import os
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "lib"))

from parity_ledger_owners import JUDGED, Adr018, Board, clip, is_separator, judge, plain, split_row  # noqa: E402

LEDGERS = (
    "docs/render-artifacts/docs-pages.md",
    "docs/render-artifacts/render-changelog.md",
    "docs/render-artifacts/dashboard-operations.md",
)


def rows(path: str):
    """(line, row label, disposition, pointer) for each row of a table with Disposition and Pointer columns."""
    header: list[str] | None = None
    with open(path, encoding="utf-8") as handle:
        for number, line in enumerate(handle, 1):
            stripped = line.strip()
            if not stripped.startswith("|"):
                header = None
                continue
            if is_separator(stripped):
                continue
            cells = split_row(stripped)
            if header is None:
                header = cells
                continue
            if "Disposition" not in header or "Pointer" not in header or len(cells) != len(header):
                continue
            label = plain(cells[0])
            if header[0] == "Date":
                label += " " + clip(plain(cells[1]), 70)
            yield number, label, cells[header.index("Disposition")], cells[header.index("Pointer")]


def main(argv: list[str]) -> int:
    root = "."
    if argv[:1] == ["--root"] and len(argv) >= 2:
        root, argv = argv[1], argv[2:]
    if any(arg.startswith("-") for arg in argv):
        print(__doc__.strip().split("\n\n")[1], file=sys.stderr)
        return 2
    ledgers = argv or list(LEDGERS)
    board, adr018 = Board(root), Adr018(root)
    judged = failures = 0
    for ledger in ledgers:
        for number, label, disposition, pointer in rows(os.path.join(root, ledger)):
            if disposition not in JUDGED:
                continue
            judged += 1
            verdict = judge(disposition, pointer, board, adr018)
            if not verdict.ok:
                failures += 1
                where = f"{ledger}:{number}"
                print(
                    f"::error file={ledger},line={number}::{where}: {label} ({disposition}): {'; '.join(verdict.reasons)}",
                    file=sys.stderr,
                )
    if failures:
        print(
            f"\n{failures} of {judged} gap/partial rows name no live owner. For each, read its owner's\n"
            "definition of done and closing evidence, then: mark the row `matched` citing that evidence,\n"
            "point it at the open or blocked item that owns the rest (file one with /pm add), or name the\n"
            "ADR018 row that records the divergence (`ADR018 § <section>: <row>`, a ◐ or ✖ cell) or the\n"
            "DO_NOT_DO.md line that declines the rest of a partial.",
            file=sys.stderr,
        )
        return 1
    print(f"Render ledgers: all {judged} gap/partial rows in {len(ledgers)} ledgers name live owners")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
