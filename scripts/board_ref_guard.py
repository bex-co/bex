#!/usr/bin/env python3
"""Refuse a push that names a milestone or task without its workstream.

Milestone numbers are per workstream (.claude/skills/pm/SKILL.md, Numbering),
and m1-m199 were each already used by up to eleven workstreams, so a bare `m5`
or `t003` names no one item. A reference is written whole: `wN/mN`,
`wN/mN/tNNN`, `wN/NNN`. This refuses a push when a bare `mN` or `tNNN` is in
  - a commit message in <base>..<head>;
  - a line the push adds to a Markdown file under .pm/, docs/ or .claude/, or
    to an AGENTS.md or CLAUDE.md;
  - the comment on a line the push adds to code: `//`, `/* */` and JSDoc lines
    in Go, TypeScript, JavaScript and C-like files, `#` in Python, shell,
    YAML, TOML, Terraform, GraphQL, Dockerfiles and Makefiles, `--` in SQL.
    Strings and code outside the comment are not read, nor is a generated
    file (a `Code generated ... DO NOT EDIT` or `@generated` header) or a tree
    in NOT_OURS.
A bare note number is a plain number, so it is not checked.

Not a reference, so never refused:
  - a Markdown link target `](...)` or reference definition: a path, resolved
    from where its file sits;
  - a range's second end, `wN/mA-mB` or `wN/mN/tA-tB` (hyphen or en dash);
  - a milestone README's title, `# wN · mN — ...`;
  - the check a closeout names, `loopx-guard.py outcome wN mN`, which takes the
    two ids as separate words;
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

import posixpath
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
    rf"|loopx-guard\.py outcome {WS} {MILESTONE}(?!\w)"
)
BARE = re.compile(rf"(?<![\w./-])(?:({MILESTONE})(?!\w|\.[A-Za-z0-9])|({TASK})(?!\w))")
LINK_TARGET = re.compile(r"\]\([^)\n]*\)|^ {0,3}\[[^\]\n]+\]:\s*\S+")
INDEX_ENTRY = re.compile(rf"^\s*- \[[ xX]\] \*\*({MILESTONE})\*\*")
BOARD_PATH = re.compile(rf"^\.pm/({WS})/")
OWN_MILESTONE = re.compile(rf"^\.pm/{WS}/(?:(?:done|blocked)/)?{MILESTONE}/")
WORKSTREAM_README = re.compile(rf"^\.pm/{WS}/README\.md$")
CLOSED_ARCHIVE = re.compile(rf"^\.pm/{WS}/done/closed-\d+\.md$")
MARKDOWN = re.compile(r"^(?:\.pm|docs|\.claude)/.*\.md$|(?:^|/)(?:AGENTS|CLAUDE)\.md$")
HUNK = re.compile(r"^@@ -\d+(?:,\d+)? \+(\d+)(?:,\d+)? @@")

# Upstream content kept byte for byte, and output generated from it, as
# .prettierignore lists them: bex did not write their comments.
NOT_OURS = (
    ".agents/skills/security-audit/",
    ".claude/skills/security-audit/",
    "deploy/gitops/charts/opensandbox-controller/",
    "external/",
    "lego/cli/internal/skills/pack/",
    "lego/operator/internal/build/testdata/render-jekyll/",
    "node_modules/",
    "operator/dist/",
    "plugins/",
    "scripts/fixtures/render-",
)
SLASH = {".go", ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".c", ".h", ".proto", ".css", ".scss", ".swift", ".kt", ".java", ".rs"}
HASH = {".py", ".sh", ".bash", ".yaml", ".yml", ".toml", ".tf", ".graphql", ".rb", ".mk"}
HASH_NAMES = re.compile(r"^(?:Dockerfile(?:\..+)?|Makefile|.+\.Dockerfile)$")
# A line inside a block comment or a JSDoc block: `/*`, `{/*`, or `* text`.
# Go writes `//` comments, and its `*p = x` lines are code, so Go is left out.
BLOCK_LINE = re.compile(r"^\s*(?:/\*|\{/\*|\*(?:\s|/|$))")
QUOTES = {"//": "\"'`", "#": "\"'", "--": "'\""}
GENERATED = re.compile(r"^// Code generated .* DO NOT EDIT\.$|@generated", re.MULTILINE)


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


def comment_marker(path: str) -> str | None:
    """How PATH's comments start, or None for a file whose comments are not read."""
    name = posixpath.basename(path)
    ext = posixpath.splitext(name)[1]
    if ext in SLASH:
        return "//"
    if ext in HASH or HASH_NAMES.match(name):
        return "#"
    if ext == ".sql":
        return "--"
    return None


def comment(path: str, line: str) -> str | None:
    """The comment on LINE of PATH, read without the lines around it: a marker
    at the start or after whitespace, outside a quoted string."""
    marker = comment_marker(path)
    if marker is None:
        return None
    if marker == "//" and not path.endswith(".go") and BLOCK_LINE.match(line):
        return line
    quote, i = "", 0
    while i < len(line):
        ch = line[i]
        if quote:
            if ch == "\\":
                i += 1
            elif ch == quote:
                quote = ""
        elif ch in QUOTES[marker]:
            quote = ch
        elif line.startswith(marker, i) and (i == 0 or line[i - 1] in " \t"):
            return line[i:]
        elif marker == "//" and line.startswith("/*", i) and (i == 0 or line[i - 1] in " \t({"):
            return line[i:]
        i += 1
    return None


def message_refs(base: str, head: str) -> list[str]:
    out = git("log", "--format=%x1e%h%x1f%B", f"{base}..{head}")
    report = []
    for entry in out.split("\x1e")[1:]:
        sha, _, body = entry.partition("\x1f")
        for token in bare_ids(body):
            report.append(f"commit {sha}'s message names {token} {fix(token)}")
    return report


def generated(head: str, path: str) -> bool:
    shown = subprocess.run(["git", "show", f"{head}:{path}"], capture_output=True, text=True, errors="replace")
    return shown.returncode == 0 and bool(GENERATED.search(shown.stdout[:4096]))


def file_refs(base: str, head: str) -> list[str]:
    """Bare ids on the lines the push adds, from the merge base (w7/108)."""
    # -l0: past git's default limit, a renamed workstream would read as all new lines.
    diff = git("diff", "--no-color", "--no-ext-diff", "--no-textconv", "--find-renames", "-l0", "--unified=0",
               "--src-prefix=a/", "--dst-prefix=b/", f"{base}...{head}")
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
        if not path or path.startswith(NOT_OURS) or CLOSED_ARCHIVE.match(path):
            continue
        markdown = bool(MARKDOWN.search(path))
        if not markdown and comment_marker(path) is None:
            continue
        found = []
        board = BOARD_PATH.match(path)
        workstream = board.group(1) if board else ""
        for number, text in lines:
            entry = INDEX_ENTRY.match(text) if markdown and WORKSTREAM_README.match(path) else None
            if not markdown:
                text = comment(path, text) or ""
            elif entry:
                text = blank(INDEX_ENTRY, text)
            for token in bare_ids(text, tasks_are_local=bool(OWN_MILESTONE.match(path))):
                if token not in removed.get(path, set()):
                    found.append(f"{path}:{number} names {token} {fix(token, workstream, entry.group(1) if entry else '')}")
        if found and (markdown or not generated(head, path)):
            report.extend(found)
    return report


def fix(token: str, workstream: str = "", milestone: str = "") -> str:
    """The whole reference to write, filled in as far as where the line sits says.

    A line under .pm/wN/ is in wN's board, and a task on wN's README index line
    for mN is mN's, so those parts are written out; a milestone in wN's board may
    still be another workstream's, so it is offered, not asserted.
    """
    if token.startswith("t"):
        if workstream and milestone:
            return f"without its workstream and milestone: write {workstream}/{milestone}/{token}"
        return f"without its workstream and milestone: write {workstream or 'wN'}/mN/{token}"
    if workstream:
        return f"without its workstream: write {workstream}/{token} if it is {workstream}'s, else wN/{token}"
    return f"without its workstream: write wN/{token}"


def main(argv: list[str]) -> int:
    # --messages reads only the commit messages: loopx-guard.py's pushcheck runs
    # it on a tree the gate already passed, whose message may have been reworded.
    messages_only = argv[1:2] == ["--messages"]
    args = argv[2:] if messages_only else argv[1:]
    if len(args) not in (1, 2):
        print("usage: board_ref_guard.py [--messages] <base> [<head>]", file=sys.stderr)
        return 2
    base, head = args[0], args[1] if len(args) == 2 else "HEAD"
    try:
        report = message_refs(base, head) + ([] if messages_only else file_refs(base, head))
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
