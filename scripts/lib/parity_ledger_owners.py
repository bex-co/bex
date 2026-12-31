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
"""parity_ledger_owners.py — does a parity ledger row still name live work?

Render's docs pages, changelog entries and dashboard operations each have a
ledger under docs/render-artifacts/, one row per item with a disposition and a
pointer. A `gap` or `partial` row stays true only while the work its pointer
names is still wanted: once that item closes, the row points at nothing.

`Board` reads which items exist in the .pm tree and where: open (`wN/mN/`,
`wN/NNN.md`), parked (`wN/blocked/…`) or closed (`wN/done/…`); anything else
is missing. A note promoted to a milestone sits in done/, and the milestone
carries its work. `owners` finds every board pointer in a pointer's text, in
each form the ledgers use (`w4/m551`, `w8-routine/282`, `w4/724–726`,
`` `w1/m682`–`m685` ``, `../../.pm/w4/done/740.md`), and resolves it on the
board, never from the path it was written with.

`judge` applies the ledgers' rules:

- `gap`: an open or parked owner.
- `partial`: an open or parked owner; or an `ADR018 § <section>: <row>`
  reference to a row that records the divergence (a ◐ or ✖ surface cell); or
  a `DO_NOT_DO.md` / `#AUTH-…` anchor that declines the rest. A `—` cell is
  no divergence: it also marks a surface Render lacks too. Whether that
  ADR018 row is signed off or owned is the ADR018 row's own rule, not the
  ledger's.

`names_rest` is the part of the `partial` rule that the pointer's text settles
without the board. The three drift checks (render-changelog-drift.sh,
render-docs-drift.sh and render-dashboard-ops.sh) ask it of their own ledger's
rows, and `judge` asks it too, so no row passes here that they refuse.

Only the repository is read: no network, no git.
"""

from __future__ import annotations

import dataclasses
import os
import re

OPEN, BLOCKED, DONE, MISSING = "open", "blocked", "done", "missing"
LIVE = (OPEN, BLOCKED)
JUDGED = ("gap", "partial")

WORKSTREAM = r"w\d+(?:-[a-z0-9]+)*"
# A board pointer: `wN/mN` or `wN/NNN`, bare or inside a path that may name
# done/ or blocked/, and optionally a range's end (`w4/724–726`,
# `` `w1/m682`–`m685` ``).
POINTER = re.compile(
    rf"(?<![A-Za-z0-9])({WORKSTREAM})/(?:(?:done|blocked)/)?(m\d+|\d{{3}})(?![0-9])"
    r"(?:`?[ \t]*[–-][ \t]*`?(m\d+|\d{3})(?![0-9]))?"
)
MAX_RANGE = 20
MARKDOWN_LINK = re.compile(r"\[([^\]]*)\]\([^)\s]*\)")
ANCHOR = re.compile(r"DO_NOT_DO|#AUTH-[A-Z]")
ADR018_REFERENCE = "ADR018 § "
NO_REST = (
    "partial row names no board item owning the rest, no ADR018 divergence "
    "and no DO_NOT_DO.md / #AUTH- anchor declining it"
)
# What may join two row names in one reference ("A, B and C").
ROW_JOINER = re.compile(r",\s*(?:and\s+)?|\s+and\s+")
DIVERGENT = ("◐", "✖")


def plain(text: str) -> str:
    """Markdown link text without its target, `**` dropped, whitespace collapsed."""
    text = MARKDOWN_LINK.sub(r"\1", text).replace("**", "")
    return " ".join(text.split())


def split_row(line: str) -> list[str]:
    return [cell.strip() for cell in re.split(r"(?<!\\)\|", line.strip().strip("|"))]


def is_separator(line: str) -> bool:
    return re.fullmatch(r"\|[\s:|-]+\|", line.strip()) is not None


class Board:
    """Where each item of a .pm tree is: open, blocked, done or missing."""

    def __init__(self, root: str):
        self.states: dict[tuple[str, str], str] = {}
        pm = os.path.join(root, ".pm")
        for workstream in sorted(os.listdir(pm)):
            if not re.fullmatch(WORKSTREAM, workstream):
                continue
            # Later wins, so an item left in two places reads as its livest.
            for sub, state in (("done", DONE), ("blocked", BLOCKED), ("", OPEN)):
                directory = os.path.join(pm, workstream, sub)
                if not os.path.isdir(directory):
                    continue
                for name in os.listdir(directory):
                    path = os.path.join(directory, name)
                    if re.fullmatch(r"m\d+", name) and os.path.isdir(path):
                        self.states[(workstream, name)] = state
                    elif re.fullmatch(r"\d{3}\.md", name) and os.path.isfile(path):
                        self.states[(workstream, name[:-3])] = state

    def state(self, item: str) -> str:
        workstream, _, number = item.partition("/")
        return self.states.get((workstream, number), MISSING)


def pointers(text: str) -> list[str]:
    """Every board item the text names, in order, each once; ranges expanded."""
    found: list[str] = []
    for match in POINTER.finditer(text):
        workstream, first, last = match.groups()
        items = [first]
        if last and first.startswith("m") == last.startswith("m"):
            start, end = int(first.lstrip("m")), int(last.lstrip("m"))
            if start < end <= start + MAX_RANGE:
                prefix = "m" if first.startswith("m") else ""
                width = 0 if prefix else 3
                items = [f"{prefix}{n:0{width}d}" for n in range(start, end + 1)]
        for number in items:
            item = f"{workstream}/{number}"
            if item not in found:
                found.append(item)
    return found


def owners(text: str, board: Board) -> list[tuple[str, str]]:
    """(item, state) for every board item the text names."""
    return [(item, board.state(item)) for item in pointers(text)]


def describe(named: list[tuple[str, str]]) -> str:
    """What `owners` found, for a failure message: `w4/m1 done, w4/002 open` or `no board item`."""
    return ", ".join(f"{item} {state}" for item, state in named) or "no board item"


@dataclasses.dataclass
class Adr018Row:
    name: str
    path: str
    line: int
    divergent: bool


class Adr018:
    """The rows of docs/ADR018/*.md, by section title and row name."""

    def __init__(self, root: str):
        self.sections: dict[str, dict[str, Adr018Row]] = {}
        directory = os.path.join(root, "docs", "ADR018")
        for name in sorted(os.listdir(directory)) if os.path.isdir(directory) else []:
            if name.endswith(".md"):
                self._read(os.path.join(directory, name), os.path.join("docs", "ADR018", name))

    def _read(self, path: str, relative: str) -> None:
        rows: dict[str, Adr018Row] = {}
        titles: list[str] = []
        header = False
        with open(path, encoding="utf-8") as handle:
            for number, line in enumerate(handle, 1):
                stripped = line.strip()
                if stripped.startswith("# ") and not titles:
                    title = plain(stripped[2:])
                    # "Account deletion (w2/m84, ADR086)" is cited as "Account deletion".
                    titles = list(dict.fromkeys([title, re.sub(r"\s*\([^)]*\)$", "", title)]))
                if not stripped.startswith("|"):
                    header = False
                    continue
                if is_separator(stripped):
                    continue
                if not header:
                    header = True
                    continue
                cells = split_row(stripped)
                if len(cells) < 3:
                    continue
                divergent = any(mark in cell for cell in cells[1:-1] for mark in DIVERGENT)
                row_name = plain(cells[0])
                if row_name and row_name not in rows:
                    rows[row_name] = Adr018Row(row_name, relative, number, divergent)
        for title in titles:
            self.sections[title.casefold()] = rows

    def references(self, text: str) -> list[tuple[str, list[Adr018Row]]]:
        """Each `ADR018 § <section>: <row>[, <row>…]` in the text: (what it says, the rows it names).

        A reference whose section or first row does not resolve names no row.
        """
        text = plain(text)
        found: list[tuple[str, list[Adr018Row]]] = []
        start = text.find(ADR018_REFERENCE)
        while start != -1:
            end = text.find(ADR018_REFERENCE, start + 1)
            span = text[start + len(ADR018_REFERENCE) : end if end != -1 else None]
            found.append((ADR018_REFERENCE + clip(span), self._rows(span)))
            start = end
        return found

    def _rows(self, span: str) -> list[Adr018Row]:
        folded = span.casefold()
        section = max(
            (title for title in self.sections if folded.startswith(title + ":")),
            key=len,
            default=None,
        )
        if section is None:
            return []
        rows = self.sections[section]
        rest, named = span[len(section) + 1 :].lstrip(), []
        while True:
            row = longest_prefix(rest, rows)
            if row is None:
                return named
            named.append(row)
            rest = rest[len(row.name) :]
            joiner = ROW_JOINER.match(rest)
            if not joiner:
                return named
            rest = rest[joiner.end() :]


def longest_prefix(text: str, rows: dict[str, Adr018Row]) -> Adr018Row | None:
    folded = text.casefold()
    best: Adr018Row | None = None
    for name, row in rows.items():
        key = name.casefold()
        if folded.startswith(key) and (len(folded) == len(key) or not folded[len(key)].isalnum()):
            if best is None or len(name) > len(best.name):
                best = row
    return best


def clip(text: str, limit: int = 80) -> str:
    text = text.strip()
    return text if len(text) <= limit else text[: limit - 1] + "…"


@dataclasses.dataclass
class Verdict:
    ok: bool
    reasons: list[str]


def names_rest(pointer: str) -> bool:
    """Whether a `partial` row's pointer names something that owns or declines the rest (else `NO_REST`).

    Only `judge` knows whether a named item is still open, or a named ADR018 row
    records a divergence.
    """
    return bool(POINTER.search(pointer) or "ADR018" in pointer or ANCHOR.search(pointer))


def judge(disposition: str, pointer: str, board: Board, adr018: Adr018) -> Verdict:
    """Whether a `gap` or `partial` row names what still owns it; other rows pass."""
    if disposition not in JUDGED:
        return Verdict(True, [])
    named = owners(pointer, board)
    if any(state in LIVE for _, state in named):
        return Verdict(True, [])
    reasons = [f"owners: {describe(named)}"]
    if disposition == "gap":
        reasons.append("a gap needs an open or blocked owner")
        return Verdict(False, reasons)
    if not names_rest(pointer):
        reasons.append(NO_REST)
        return Verdict(False, reasons)
    if ANCHOR.search(pointer):
        return Verdict(True, [])
    for said, rows in adr018.references(pointer):
        if any(row.divergent for row in rows):
            return Verdict(True, [])
        if not rows:
            reasons.append(f"{said!r} names no ADR018 row")
        else:
            names = "; ".join(f"{row.name} ({row.path}:{row.line})" for row in rows)
            reasons.append(f"{said!r} names rows that record no divergence (no ◐ or ✖): {names}")
    reasons.append(
        "a partial needs an open or blocked owner, an ADR018 row that records the divergence, "
        "or a DO_NOT_DO.md / #AUTH- anchor"
    )
    return Verdict(False, reasons)
