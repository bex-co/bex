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
"""pm-board-validate.py — the .pm board's forward-looking invariants.

Milestone numbers are per workstream: w1/m5 and w2/m5 are two milestones, and
every reference names its workstream (scripts/board_ref_guard.py). Every worker
has its own checkout, so two of them can still file the same number for one
workstream. Old tasks also carry an `id:` that no longer matches their path
after re-homings. Repairing that history is churn; this gate only stops the
board getting worse.

  1. A milestone directory a change ADDS (a new `mN/`, or one moved into `done/`
     or `blocked/`) must not carry a number its own workstream already uses:
     on the base branch's tip when the merge base did not hold it there (a
     teammate filed it since), or in a second directory of the working tree.
     Another workstream's use of the number is no conflict. Moving a milestone
     within its own workstream is not a duplicate; having it in two places at
     once is.
  2. An open or blocked task (outside `done/`) carries `id: wN/mN/tNNN`, the
     same as its path.
  3. A BLOCKED summary on a workstream line (`- [ ] … **BLOCKED (…)**`) that
     waits for a production pin, deploy or roll names its commits as
     ``pin must carry `<sha>`[, `<sha>`…]``, each an ancestor of the head
     checked (an id a rebase replaced still exists in the clone that made it,
     but never reaches main; w1/308), and one that names a date gate says
     `date gate: YYYY-MM-DD[THH:MMZ]`
     (scripts/pm_gates.py; `loopx-guard.py board` reads both forms).
  4. An open milestone's `README.md` (`.pm/wN/mN/README.md`, outside `done/`
     and `blocked/`) has no broken relative Markdown links, catching off-by-one
     `../` paths when milestones are filed.
  5. Each line of a list in OWNED_LISTS names, as its last ` | ` field, an
     open or blocked milestone or inbox note: a closed owner leaves its known
     failure excused by nobody (w22/m987).

  6. A change to a workstream README `.pm/wN/README.md` deletes at most
     MAX_README_DELETIONS lines of the base's copy, unless it also adds a
     `wN/done/closed-K.md`, which is how scripts/pm-roll-closed.py leaves its
     roll. The README is shared by every session: a script that rewrote it
     whole once emptied a teammate's uncommitted lines (w6/274). A workstream
     renamed from `wN` to `wN-<name>` is compared under its old name.
  7. Each one-time startup pass of bex-api (`deletedBy` in STARTUP_PASSES)
     names an open or blocked milestone or inbox note, the one that deletes it:
     eight finished ones stayed because nothing said when each could go
     (w27/m1140).

  python3 scripts/pm-board-validate.py [--root DIR] [--base REV] [--head REV]

--base is the branch the change is measured against (default origin/main; CI
passes the PR's base branch, or the commit before a push). Without --head, a
change is the working tree against the merge base of --base and HEAD, so
staged, unstaged and untracked board files count before they are committed.
With --head REV (used by scripts/ship-gates.sh with HEAD), the board is read
directly from that commit's tree so uncommitted or gitignored files in a
shared working tree cannot break or rescue a push. When --base or the merge
base is missing (a shallow clone, a new branch) the duplicate check is skipped
and the output says so; the id check needs no history.

Exit 0 clean, 1 a violation (each printed), 2 unusable.
"""

from __future__ import annotations

import argparse
import difflib
import os
import posixpath
import re
import subprocess
import sys
import urllib.parse

import pm_gates
import pm_numbers

WORKSTREAM_RE = r"w\d+(?:-[a-z0-9]+)*"
MILESTONE_DIR = re.compile(rf"^\.pm/({WORKSTREAM_RE})/(?:(?:done|blocked)/)?(m\d+)/")
# An open or blocked task: directly under wN/mN/ or wN/blocked/mN/, never under done/.
OPEN_TASK = re.compile(rf"^\.pm/({WORKSTREAM_RE})/(?:blocked/)?(m\d+)/(t\d+)\.md$")
OPEN_MILESTONE_README = re.compile(rf"^\.pm/{WORKSTREAM_RE}/m\d+/README\.md$")
ID_LINE = re.compile(r"""^id:\s*["']?([^\s"'#]+)["']?\s*(?:#.*)?$""")
WORKSTREAM_README = re.compile(rf"^\.pm/{WORKSTREAM_RE}/README\.md$")
FENCE_OPEN = re.compile(r"^ {0,3}(?:(`{3,})[^`]*|(~{3,}).*)$")
FENCE_CLOSE = re.compile(r"^ {0,3}(`{3,}|~{3,}) *$")
INLINE_CODE = re.compile(r"(`+)(?:(?!\1).)*?\1")
INLINE_LINK = re.compile(r"\]\(\s*(<[^>\n]*>|(?:[^()\s]|\([^()\s]*\))*)")
REF_DEF = re.compile(r"^ {0,3}\[(?!\^)[^\]\n]+\]:\s*(<[^>\n]*>|\S+)")
SCHEME = re.compile(r"^[a-zA-Z][a-zA-Z0-9+.-]*:")
# An open or blocked milestone (its README) or inbox note, as wN/mN or wN/NNN.
OPEN_ITEM = re.compile(rf"^\.pm/({WORKSTREAM_RE})/(?:blocked/)?(?:(m\d+)/README|(\d{{3}}))\.md$")
# Known-failure lists whose every `<…> | <…> | <owner>` line an open item owns.
OWNED_LISTS = ["scripts/render-sdk-compat/models_known.txt"]
# bex-api's startup passes, and how a one-time one names the item that deletes it.
STARTUP_PASSES = "lego/backend/cmd/api/startup_passes.go"
DELETED_BY = re.compile(r'\bdeletedBy:\s*"([^"]+)"')

# A hand edit (a checkbox, a status line, a few lines dropped) stays under this.
MAX_README_DELETIONS = 10
CLOSED_ARCHIVE = re.compile(rf"^\.pm/({WORKSTREAM_RE})/done/closed-\d+\.md$")

Milestone = tuple[str, str, str]  # (number, workstream, directory)


def git(root: str, *args: str) -> str:
    done = subprocess.run(["git", "-C", root, *args], capture_output=True, text=True)
    if done.returncode != 0:
        raise RuntimeError(f"git {' '.join(args)}: {done.stderr.strip()}")
    return done.stdout


def resolves(root: str, rev: str) -> bool:
    return subprocess.run(
        ["git", "-C", root, "rev-parse", "--verify", "--quiet", f"{rev}^{{commit}}"],
        capture_output=True,
    ).returncode == 0


def working_tree_files(root: str) -> list[str]:
    found = []
    for dirpath, _, filenames in os.walk(os.path.join(root, ".pm")):
        for name in filenames:
            found.append(os.path.relpath(os.path.join(dirpath, name), root).replace(os.sep, "/"))
    return sorted(found)


def milestone_dirs(paths: list[str]) -> set[Milestone]:
    found = set()
    for path in paths:
        match = MILESTONE_DIR.match(path)
        if match:
            ws, number = match.groups()
            found.add((number, ws, path[: match.end() - 1]))
    return found


def tree_files(root: str, rev: str) -> list[str]:
    out = git(root, "ls-tree", "-r", "--name-only", rev, "--", ".pm")
    return [line for line in out.split("\n") if line]


def check_duplicates(
    root: str, base: str, tree: list[str], head: str | None = None
) -> tuple[list[str], list[str]]:
    """Problems, and a note when the check could not run."""
    if not resolves(root, base):
        return [], [f"base {base!r} does not resolve; the duplicate check is skipped"]
    head_ref = head or "HEAD"
    try:
        merge_base = git(root, "merge-base", base, head_ref).strip()
    except RuntimeError:
        return [], [f"{base!r} shares no history with {head_ref}; the duplicate check is skipped"]
    before = milestone_dirs(tree_files(root, merge_base))
    current = milestone_dirs(tree)
    added, deleted = current - before, before - current
    # A milestone the base already held under this workstream keeps its number when
    # it moves between live, blocked/ and done/: that is not an addition.
    held = {(number, ws) for number, ws, _ in before}
    # What the base branch holds now, less what this change moves or removes.
    upstream = milestone_dirs(tree_files(root, base)) - deleted
    problems = []
    for number, ws, directory in sorted(added):
        theirs = sorted(d for n, w, d in upstream if n == number and w == ws)
        if theirs and (number, ws) not in held:
            free = pm_numbers.next_free({int(n[1:]) for n, w, _ in current | upstream if w == ws})
            problems.append(
                f"{directory} adds milestone {ws}/{number}, which {base} already has at {', '.join(theirs)}; "
                f"take {ws}'s next free number: run `python3 scripts/pm-next-free.py --worker {ws}` "
                f"(it fetches origin/main; m{free} was free for {ws} in this check)"
            )
        here = sorted(d for n, w, d in current if n == number and w == ws)
        if len(here) > 1:
            problems.append(f"milestone {ws}/{number} exists in {len(here)} places at once: {', '.join(here)}")
    return sorted(set(problems)), []


def parse_frontmatter_id(text: str) -> str | None:
    lines = text.splitlines()
    if not lines or lines[0].strip() != "---":
        return None
    for line in lines[1:]:
        if line.strip() == "---":
            return None
        match = ID_LINE.match(line)
        if match:
            return match.group(1)
    return None


def frontmatter_id(path: str) -> str | None:
    with open(path, encoding="utf-8-sig") as handle:
        return parse_frontmatter_id(handle.read())


def git_read_blobs(root: str, rev: str, paths: list[str]) -> dict[str, str]:
    """Read paths from a git tree in one cat-file --batch call."""
    if not paths:
        return {}
    specs = "".join(f"{rev}:{path}\n" for path in paths).encode("utf-8")
    done = subprocess.run(
        ["git", "-C", root, "cat-file", "--batch"],
        input=specs,
        capture_output=True,
    )
    if done.returncode != 0:
        raise RuntimeError(f"git cat-file --batch: {done.stderr.decode('utf-8', 'replace').strip()}")
    out = done.stdout
    pos = 0
    contents: dict[str, str] = {}
    for path in paths:
        nl = out.find(b"\n", pos)
        if nl == -1:
            raise RuntimeError(f"git cat-file --batch: truncated header for {rev}:{path}")
        header = out[pos:nl].decode("utf-8", "replace")
        pos = nl + 1
        parts = header.split(" ")
        if len(parts) < 3 or parts[1] == "missing":
            raise RuntimeError(f"git cat-file --batch: missing object {rev}:{path}")
        size = int(parts[2])
        blob = out[pos : pos + size]
        pos += size + 1  # trailing newline
        contents[path] = blob.decode("utf-8-sig", "replace")
    return contents


def check_task_ids(root: str, tree: list[str], head: str | None = None) -> list[str]:
    tasks: list[tuple[str, str]] = []
    for path in tree:
        match = OPEN_TASK.match(path)
        if match:
            tasks.append((path, "/".join(match.groups())))
    blobs = git_read_blobs(root, head, [path for path, _ in tasks]) if head else None
    problems = []
    for path, want in tasks:
        got = parse_frontmatter_id(blobs[path]) if blobs is not None else frontmatter_id(os.path.join(root, path))
        if got != want:
            problems.append(f"{path} has id: {got if got else '(none)'}, want {want}")
    return problems


def unusable_commits(root: str, shas: set[str], head: str) -> dict[str, str]:
    """Why each of SHAS that HEAD does not carry cannot be a gate; none in a shallow clone."""
    if not shas or git(root, "rev-parse", "--is-shallow-repository").strip() == "true":
        return {}
    ordered = sorted(shas)
    done = subprocess.run(
        ["git", "-C", root, "cat-file", "--batch-check"],
        input="".join(f"{sha}^{{commit}}\n" for sha in ordered),
        capture_output=True,
        text=True,
    )
    if done.returncode != 0:
        raise RuntimeError(f"git cat-file --batch-check: {done.stderr.strip()}")
    found = {}
    why = {}
    for sha, answer in zip(ordered, done.stdout.splitlines()):
        fields = answer.split()
        if fields[1:2] == ["commit"]:
            found[sha] = fields[0]
        else:
            why[sha] = "is not a commit in this repository"
    if found:
        # A commit HEAD does not carry is in its own history less HEAD's.
        outside = set(git(root, "rev-list", *sorted(set(found.values())), "--not", head, "--").split())
        for sha, full in found.items():
            if full in outside:
                why[sha] = "is not an ancestor of the pushed head; name the commit's id after the rebase"
    return why


def check_gates(root: str, tree: list[str], head: str | None = None) -> list[str]:
    readmes = [path for path in tree if WORKSTREAM_README.match(path)]
    if head:
        texts = git_read_blobs(root, head, readmes)
    else:
        texts = {}
        for path in readmes:
            with open(os.path.join(root, path), encoding="utf-8-sig") as handle:
                texts[path] = handle.read()
    problems = []
    named: dict[str, list[str]] = {}
    for path in readmes:
        for number, line in enumerate(texts[path].splitlines(), 1):
            if not line.lstrip().startswith("- [ ]"):
                continue
            gate = pm_gates.gate_text(line)
            if gate is None:
                continue
            where = f"{path}:{number}"
            problems += [f"{where}: the BLOCKED summary {problem}" for problem in pm_gates.problems(gate)]
            for sha in pm_gates.parse(gate).commits:
                named.setdefault(sha, []).append(where)
    for sha, why in sorted(unusable_commits(root, set(named), head or "HEAD").items()):
        problems += [f"{where}: `{sha}` in its pin gate {why}" for where in named[sha]]
    return problems


def iter_relative_links(text: str) -> list[tuple[int, str]]:
    """Return (1-based line, raw target) for relative Markdown links outside code."""
    found: list[tuple[int, str]] = []
    fence_char = ""
    fence_len = 0
    for lineno, line in enumerate(text.splitlines(), 1):
        if fence_char:
            close = FENCE_CLOSE.match(line)
            if close and close.group(1)[0] == fence_char and len(close.group(1)) >= fence_len:
                fence_char, fence_len = "", 0
            continue
        opened = FENCE_OPEN.match(line)
        if opened:
            marker = opened.group(1) or opened.group(2)
            fence_char, fence_len = marker[0], len(marker)
            continue
        cleaned = INLINE_CODE.sub("", line)
        targets = [m.group(1) for m in INLINE_LINK.finditer(cleaned)]
        ref = REF_DEF.match(cleaned)
        if ref:
            targets.append(ref.group(1))
        for raw in targets:
            target = raw[1:-1] if raw.startswith("<") and raw.endswith(">") else raw
            target = target.strip()
            if not target or target.startswith(("#", "/")) or SCHEME.match(target):
                continue
            found.append((lineno, target))
    return found


def missing_tree_paths(root: str, head: str, paths: set[str]) -> set[str]:
    """Paths in PATHS that exist as neither a file nor a directory in HEAD."""
    if not paths:
        return set()
    ordered = sorted(paths)
    done = subprocess.run(
        ["git", "-C", root, "cat-file", "--batch-check"],
        input="".join(f"{head}:{p}\n" for p in ordered),
        capture_output=True,
        text=True,
    )
    if done.returncode != 0:
        raise RuntimeError(f"git cat-file --batch-check: {done.stderr.strip()}")
    answers = done.stdout.splitlines()
    return {p for p, ans in zip(ordered, answers) if ans.split()[1:2] not in (["blob"], ["tree"])}


def check_open_milestone_links(root: str, tree: list[str], head: str | None = None) -> list[str]:
    readmes = [path for path in tree if OPEN_MILESTONE_README.match(path)]
    if not readmes:
        return []
    if head:
        texts = git_read_blobs(root, head, readmes)
    else:
        texts = {}
        for path in readmes:
            with open(os.path.join(root, path), encoding="utf-8-sig") as handle:
                texts[path] = handle.read()

    problems: list[str] = []
    pending: list[tuple[str, int, str, str]] = []
    for path in readmes:
        base_dir = posixpath.dirname(path)
        for lineno, raw in iter_relative_links(texts[path]):
            without_frag = raw.split("#", 1)[0].split("?", 1)[0]
            decoded = urllib.parse.unquote(without_frag).rstrip("/")
            if not decoded:
                continue
            resolved = posixpath.normpath(posixpath.join(base_dir, decoded))
            if resolved == ".." or resolved.startswith("../"):
                problems.append(f"{path}:{lineno} -> {raw} (escapes repository root)")
                continue
            if resolved == ".":
                continue
            pending.append((path, lineno, raw, resolved))

    if head:
        missing = missing_tree_paths(root, head, {resolved for _, _, _, resolved in pending})
        for path, lineno, raw, resolved in pending:
            if resolved in missing:
                problems.append(f"{path}:{lineno} -> {raw} (missing target {resolved})")
    else:
        for path, lineno, raw, resolved in pending:
            if not os.path.exists(os.path.join(root, resolved)):
                problems.append(f"{path}:{lineno} -> {raw} (missing target {resolved})")
    return problems


def check_owners(root: str, tree: list[str], head: str | None = None) -> list[str]:
    """The items OWNED_LISTS and STARTUP_PASSES name that are not open."""
    open_items = set()
    for path in tree:
        match = OPEN_ITEM.match(path)
        if match:
            ws, milestone, note = match.groups()
            open_items.add(f"{ws}/{milestone or note}")
    paths = [*OWNED_LISTS, STARTUP_PASSES]
    if head:
        missing = missing_tree_paths(root, head, set(paths))
        texts = git_read_blobs(root, head, [path for path in paths if path not in missing])
    else:
        texts = {}
        for path in paths:
            try:
                with open(os.path.join(root, path), encoding="utf-8") as handle:
                    texts[path] = handle.read()
            except FileNotFoundError:
                pass
    problems = []
    for path, text in sorted(texts.items()):
        for number, line in enumerate(text.splitlines(), 1):
            line = line.strip()
            if path == STARTUP_PASSES:
                match = DELETED_BY.search(line)
                if match and match.group(1) not in open_items:
                    problems.append(
                        f"{path}:{number}: deletedBy names {match.group(1)}, which is not an open or blocked milestone "
                        "or inbox note; delete the pass once its doneWhen holds, or name the open item that deletes it "
                        "(file one with /pm add)"
                    )
                continue
            if not line or line.startswith("#"):
                continue
            owner = line.rsplit(" | ", 1)[-1].strip()
            if owner not in open_items:
                problems.append(
                    f"{path}:{number}: its owner {owner} is not an open or blocked milestone or inbox note; "
                    "fix the failure and drop the line, or name the open item that now owns it"
                )
    return problems


def renamed_workstreams(before: set[str], tree: list[str]) -> dict[str, str]:
    """Old name -> new name of each workstream renamed from wN to wN-<name>."""
    old, new = ({path.split("/")[1] for path in paths if WORKSTREAM_README.match(path)} for paths in (before, tree))
    return {base: name for name in new - old if (base := name.split("-")[0]) in old - new}


def lines_lost_beyond_rename(
    root: str, merge_base: str, head: str | None, path: str, renamed: dict[str, str]
) -> int:
    """How many of the base's lines path loses once the renames are undone."""
    workstream = path.split("/")[1]
    now_path = f".pm/{renamed.get(workstream, workstream)}/README.md"
    if head:
        now = git(root, "show", f"{head}:{now_path}")
    else:
        with open(os.path.join(root, now_path), encoding="utf-8") as handle:
            now = handle.read()
    was = git(root, "show", f"{merge_base}:{path}")
    # Undone on both sides: the base may already hold the new name in prose.
    for old, new in renamed.items():
        was, now = was.replace(new, old), now.replace(new, old)
    lines = was.splitlines()
    kept = difflib.SequenceMatcher(None, lines, now.splitlines(), autojunk=False).get_matching_blocks()
    return len(lines) - sum(block.size for block in kept)


def check_readme_rewrites(
    root: str, base: str, tree: list[str], head: str | None = None
) -> tuple[list[str], list[str]]:
    """Problems, and a note when the check could not run."""
    if not resolves(root, base):
        return [], [f"base {base!r} does not resolve; the README rewrite check is skipped"]
    head_ref = head or "HEAD"
    try:
        merge_base = git(root, "merge-base", base, head_ref).strip()
    except RuntimeError:
        return [], [f"{base!r} shares no history with {head_ref}; the README rewrite check is skipped"]
    before = set(tree_files(root, merge_base))
    rolled = {m.group(1) for path in tree if (m := CLOSED_ARCHIVE.match(path)) and path not in before}
    renamed = renamed_workstreams(before, tree)
    # With --head the committed change; without it the working tree against the merge base.
    diff_args = ["diff", "--numstat", merge_base] + ([head] if head else [])
    out = git(root, *diff_args, "--", ".pm")
    problems = []
    for line in out.splitlines():
        parts = line.split("\t", 2)
        if len(parts) != 3 or not WORKSTREAM_README.match(parts[2]) or not parts[1].isdigit():
            continue
        workstream = parts[2].split("/")[1]
        deleted = int(parts[1])
        if renamed and deleted > MAX_README_DELETIONS and parts[2] in before:
            deleted = lines_lost_beyond_rename(root, merge_base, head, parts[2], renamed)
        if deleted > MAX_README_DELETIONS and workstream not in rolled:
            problems.append(
                f"{parts[2]} loses {deleted} lines of origin's copy (limit {MAX_README_DELETIONS}) without "
                f"a new {workstream}/done/closed-K.md from scripts/pm-roll-closed.py: it looks rewritten as a whole file; "
                f"restore it from `git show {base}:{parts[2]}` and redo the edit with the Edit tool, line by line"
            )
    return problems, []


def main() -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--root", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
    parser.add_argument("--base", default="origin/main")
    parser.add_argument("--head", default=None, help="validate a committed tree (e.g. HEAD) instead of the working tree")
    args = parser.parse_args()
    root = os.path.abspath(args.root)
    if args.head is not None:
        if not resolves(root, args.head):
            print(f"pm-board-validate: head {args.head!r} does not resolve", file=sys.stderr)
            return 2
        try:
            tree = tree_files(root, args.head)
        except RuntimeError as err:
            print(f"pm-board-validate: {err}", file=sys.stderr)
            return 2
        if not tree:
            print(f"pm-board-validate: no .pm directory in {args.head}", file=sys.stderr)
            return 2
    else:
        if not os.path.isdir(os.path.join(root, ".pm")):
            print(f"pm-board-validate: no .pm directory under {root}", file=sys.stderr)
            return 2
        tree = working_tree_files(root)
    try:
        duplicates, notes = check_duplicates(root, args.base, tree, head=args.head)
        task_problems = check_task_ids(root, tree, head=args.head)
        gate_problems = check_gates(root, tree, head=args.head)
        link_problems = check_open_milestone_links(root, tree, head=args.head)
        owner_problems = check_owners(root, tree, head=args.head)
        rewrite_problems, rewrite_notes = check_readme_rewrites(root, args.base, tree, head=args.head)
    except RuntimeError as err:
        print(f"pm-board-validate: {err}", file=sys.stderr)
        return 2
    problems = duplicates + task_problems + gate_problems + link_problems + owner_problems + rewrite_problems
    for note in notes + rewrite_notes:
        print(f"note: {note}", file=sys.stderr)
    for problem in problems:
        print(f"FAIL: {problem}", file=sys.stderr)
    if problems:
        print(f"pm-board-validate: {len(problems)} violation(s)", file=sys.stderr)
        return 1
    print("pm-board-validate: ok")
    return 0


if __name__ == "__main__":
    sys.exit(main())
