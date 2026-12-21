#!/usr/bin/env python3
"""Refuse a push that names a milestone or task without its workstream.

Milestone numbers are per workstream (.claude/skills/pm/SKILL.md, Numbering),
and m1-m199 were each already used by up to eleven workstreams, so a bare `m5`
or `t003` names no one item. A reference is written whole: `wN/mN`,
`wN/mN/tNNN`, `wN/NNN`. This refuses a push when a commit message in
<base>..<head>, or a line the push adds to a Markdown file under .pm/, docs/ or
.claude/ or to an AGENTS.md or CLAUDE.md, names a bare `mN` or `tNNN`. A bare
note number is a plain number, so it is not checked.

Not a reference, so never refused:
  - a Markdown link target `](...)` or reference definition: a path, resolved
    from where its file sits;
  - a range's second end, `wN/mA-mB` or `wN/mN/tA-tB` (hyphen or en dash);
  - a milestone README's title, `# wN · mN — ...`;
  - in a milestone's own files (.pm/wN/[done/|blocked/]mN/...), a bare
    `tNNN`: that milestone's task;
  - in .pm/wN/README.md, the `**mN**` opening a checkbox line: the index entry
    the board tooling reads;
  - .pm/wN/done/closed-K.md, whose lines scripts/pm-roll-closed.py moved there;
  - a bare id on an added line when a line the push removes from the same file
    names it too: an edited line adds nothing new, and history stays as it is.

    python3 -B scripts/board_ref_guard.py <base> [<head>]

Exits 0 when every reference is whole, 1 listing each bare one, and 2 when a
revision cannot be read. It reads git objects only, never the working tree.
"""

from __future__ import annotations

import re
import subprocess
import sys

WS = r"w\d+(?:-[a-z0-9]+)*"
MILESTONE = r"m[1-9]\d*"
TASK = r"t\d{3}"
DASH = r"\s*[–-]\s*"
WHOLE = re.compile(
    rf"(?<![A-Za-z0-9]){WS}(?:/(?:done|blocked))?/{MILESTONE}"
    rf"(?:/(?:done/)?{TASK}(?:{DASH}{TASK})?|{DASH}{MILESTONE})?"
    rf"|(?<![A-Za-z0-9]){WS} · {MILESTONE}"
)
BARE = re.compile(rf"(?<![\w./-])(?:({MILESTONE})(?!\w|\.[A-Za-z0-9])|({TASK})(?!\w))")
LINK_TARGET = re.compile(r"\]\([^)\n]*\)|^ {0,3}\[[^\]\n]+\]:\s*\S+")
INDEX_ENTRY = re.compile(rf"^\s*- \[[ xX]\] \*\*{MILESTONE}\*\*")
OWN_MILESTONE = re.compile(rf"^\.pm/{WS}/(?:(?:done|blocked)/)?{MILESTONE}/")
WORKSTREAM_README = re.compile(rf"^\.pm/{WS}/README\.md$")
CLOSED_ARCHIVE = re.compile(rf"^\.pm/{WS}/done/closed-\d+\.md$")
PATHS = (
    ":(glob).pm/**/*.md",
    ":(glob)docs/**/*.md",
    ":(glob).claude/**/*.md",
    ":(glob)**/AGENTS.md",
    ":(glob)**/CLAUDE.md",
)
HUNK = re.compile(r"^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@")


def git(*args: str) -> str:
    return subprocess.run(
        ["git", "-c", "core.quotePath=false", *args], check=True, capture_output=True, text=True
    ).stdout


def blank(pattern: re.Pattern[str], text: str) -> str:
    return pattern.sub(lambda m: " " * len(m.group()), text)


def bare_ids(text: str, tasks_are_local: bool = False) -> list[str]:
    """The bare `mN` and `tNNN` in TEXT, in order, each once."""
    text = blank(WHOLE, blank(LINK_TARGET, text))
    found: list[str] = []
    for match in BARE.finditer(text):
        if match.group(2) and tasks_are_local:
            continue
        token = match.group(1) or match.group(2)
        if token not in found:
            found.append(token)
    return found


def message_refs(base: str, head: str) -> list[str]:
    out = git("log", "--format=%x1e%h%x1f%B", f"{base}..{head}")
    report = []
    for entry in out.split("\x1e")[1:]:
        sha, _, body = entry.partition("\x1f")
        for token in bare_ids(body):
            report.append(f"commit {sha}'s message names {token} {fix(token)}")
    return report


def file_refs(base: str, head: str) -> list[str]:
    """Bare ids on the lines the push adds, from the merge base (w7/108)."""
    diff = git("diff", "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", "--unified=0",
               "--src-prefix=a/", "--dst-prefix=b/", f"{base}...{head}", "--", *PATHS)
    added: dict[str, list[tuple[int, str]]] = {}
    removed: dict[str, set[str]] = {}
    path, number, header = "", 0, False
    for line in diff.splitlines():
        if line.startswith("diff --git "):
            header = True
            continue
        hunk = HUNK.match(line)
        if hunk:
            header, number = False, int(hunk.group(1))
            continue
        if header:
            if line.startswith("+++ "):
                target = line[4:]
                path = target[2:] if target.startswith("b/") else ""
            continue
        if line.startswith("+"):
            added.setdefault(path, []).append((number, line[1:]))
            number += 1
        elif line.startswith("-"):
            removed.setdefault(path, set()).update(t for m in BARE.finditer(line[1:]) for t in m.groups() if t)
    report = []
    for path, lines in added.items():
        if not path or CLOSED_ARCHIVE.match(path):
            continue
        for number, text in lines:
            if WORKSTREAM_README.match(path):
                text = blank(INDEX_ENTRY, text)
            for token in bare_ids(text, tasks_are_local=bool(OWN_MILESTONE.match(path))):
                if token not in removed.get(path, set()):
                    report.append(f"{path}:{number} names {token} {fix(token)}")
    return report


def fix(token: str) -> str:
    if token.startswith("t"):
        return f"without its workstream and milestone: write wN/mN/{token}"
    return f"without its workstream: write wN/{token}"


def main(argv: list[str]) -> int:
    if len(argv) not in (2, 3):
        print("usage: board_ref_guard.py <base> [<head>]", file=sys.stderr)
        return 2
    base, head = argv[1], argv[2] if len(argv) == 3 else "HEAD"
    try:
        report = message_refs(base, head) + file_refs(base, head)
    except subprocess.CalledProcessError as err:
        print(f"board_ref_guard: cannot read {base} or {head}: {err.stderr.strip()}", file=sys.stderr)
        return 2
    if not report:
        return 0
    for line in report:
        print(f"board_ref_guard: {line}", file=sys.stderr)
    print(
        "board_ref_guard: milestone numbers are per workstream, so w1/m5 and w2/m5 are two milestones and a bare "
        "m5 names neither; write every reference whole (.claude/skills/pm/SKILL.md, Numbering), and reword a "
        "commit message with `git commit --amend` (the last commit) or `git reset --soft <base>` and one new commit",
        file=sys.stderr,
    )
    return 1


if __name__ == "__main__":
    sys.exit(main(sys.argv))
