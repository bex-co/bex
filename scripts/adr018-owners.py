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
"""adr018-owners.py — every open divergence and every ◐/✖ row in ADR018 names live work.

    python3 scripts/adr018-owners.py [--root DIR] [section file ...]

Reads the section files under docs/ADR018/ (or the files given, relative to the
root) and the .pm board, offline, and fails naming the file, the line and the
reason for each of:

1. An `**Unsigned divergence:**` paragraph, from the marker to the next bold
   lead-in (`**…:**` or `**….**`) or the end of the line, that names neither an
   open or blocked board item nor a `DO_NOT_DO.md` / `#AUTH-…` anchor.
2. A phrase that spells an open divergence another way ("not signed off",
   "none signed off", "awaiting … sign-off", "pending … sign-off", "unsigned",
   "until the user decides", "without the user's sign-off"), anywhere but in
   the marker itself. A past one reads as past ("had no sign-off").
3. A table row with a ◐ or ✖ cell that names no open or blocked board item, no
   anchor and no dated sign-off ("signed off … YYYY-MM-DD", "signed-off
   divergence (user decision YYYY-MM-DD)", "user sign-off YYYY-MM-DD").

It reads the board, so a .pm-only change that closes a paragraph's or a row's
last owner fails here. Board pointers resolve with
scripts/lib/parity_ledger_owners.py, as scripts/render-ledger-owners.py's do.
"""

from __future__ import annotations

import glob
import os
import re
import sys

sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), "lib"))

from parity_ledger_owners import (  # noqa: E402
    ANCHOR,
    DIVERGENT,
    LIVE,
    Board,
    clip,
    describe,
    is_separator,
    owners,
    plain,
    split_row,
)

MARKER = "**Unsigned divergence:**"
# A bold lead-in ends a paragraph: bold text that ends in `:` or `.`, so a bold
# word inside a sentence (`**Edit**`) does not.
LEAD_IN = re.compile(r"\*\*[^*]+?[.:]\*\*")
STRAY = re.compile(
    r"not signed off|none signed off|until the user decides"
    r"|\b(?:awaiting|pending)\s+(?:the\s+)?(?:user(?:'s|’s)?\s+)?sign-?off"
    r"|without the user(?:'s|’s) sign-?off"
    # `unsigned-deny` names an image-signing test case, not a divergence.
    r"|\bunsigned\b(?!-)",
    re.IGNORECASE,
)
SIGNED_OFF = re.compile(
    r"(?<!not )(?<!not a )(?<!never )(?<!none )\bsigned[- ]off\b[^|]{0,80}?\b20\d\d-\d\d-\d\d"
    r"|\buser(?:'s|’s)? sign-off,? (?:on )?20\d\d-\d\d-\d\d",
    re.IGNORECASE,
)
SECTION_FILES = os.path.join("docs", "ADR018", "*.md")


def paragraph(line: str, start: int) -> str:
    """The text a marker at `start` leads: up to the next bold lead-in or the end of the line."""
    after = start + len(MARKER)
    end = LEAD_IN.search(line, after)
    return line[after : end.start() if end else len(line)]


def unowned(text: str, board: Board) -> str | None:
    """None when the text names an open or blocked item or an anchor; else the owners it names."""
    named = owners(text, board)
    if ANCHOR.search(text) or any(state in LIVE for _, state in named):
        return None
    return describe(named)


def check_line(line: str, board: Board) -> list[str]:
    """Each rule this line breaks, as one message."""
    problems: list[str] = []
    start = line.find(MARKER)
    while start != -1:
        text = paragraph(line, start)
        named = unowned(text, board)
        if named is not None:
            problems.append(
                f"{MARKER} names no open or blocked owner and no DO_NOT_DO.md / #AUTH- anchor "
                f"(owners: {named}): {clip(plain(text))!r}"
            )
        start = line.find(MARKER, start + len(MARKER))
    unmarked = line.replace(MARKER, "")
    for match in STRAY.finditer(unmarked):
        context = clip(plain(unmarked[max(0, match.start() - 60) : match.end() + 60]), 140)
        problems.append(f"{match.group(0)!r} outside an {MARKER} marker: …{context}…")
    stripped = line.strip()
    if stripped.startswith("|") and not is_separator(stripped):
        cells = split_row(stripped)
        marks = sorted({mark for cell in cells[1:-1] for mark in DIVERGENT if mark in cell})
        if len(cells) >= 3 and marks and not SIGNED_OFF.search(line):
            named = unowned(line, board)
            if named is not None:
                problems.append(
                    f"row {clip(plain(cells[0]), 70)!r} ({'/'.join(marks)}) names no open or blocked owner, "
                    f"no DO_NOT_DO.md / #AUTH- anchor and no dated sign-off (owners: {named})"
                )
    return problems


def main(argv: list[str]) -> int:
    root = "."
    if argv[:1] == ["--root"] and len(argv) >= 2:
        root, argv = argv[1], argv[2:]
    if any(arg.startswith("-") for arg in argv):
        print(__doc__.strip().split("\n\n")[1], file=sys.stderr)
        return 2
    files = argv or sorted(os.path.relpath(path, root) for path in glob.glob(os.path.join(root, SECTION_FILES)))
    board = Board(root)
    failures = 0
    for relative in files:
        with open(os.path.join(root, relative), encoding="utf-8") as handle:
            for number, line in enumerate(handle, 1):
                for problem in check_line(line.rstrip("\n"), board):
                    failures += 1
                    print(f"::error file={relative},line={number}::{relative}:{number}: {problem}", file=sys.stderr)
    if failures:
        print(
            f"\n{failures} problem(s) in {len(files)} ADR018 section files. An open divergence reads\n"
            f"`{MARKER}` and names, in that paragraph, the open or blocked item that builds\n"
            "Render's behavior or asks for the sign-off (file one with /pm add), or a DO_NOT_DO.md /\n"
            "#AUTH- anchor. A past one reads as past (\"had no sign-off\"). A ◐ or ✖ row names its\n"
            "owner, an anchor or the user's dated sign-off.",
            file=sys.stderr,
        )
        return 1
    print(f"ADR018: every unsigned divergence and every ◐/✖ row in {len(files)} section files names a live owner")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
