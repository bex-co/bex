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
"""pm-search.py — fast cross-workstream deduplication search over the .pm board.

Searches every workstream's open milestones, open inbox notes (including large
inboxes like w34-routine), blocked items, and done archives in one pass so
`/pm-brainstorm` and `/pm` spot existing ownership before proposing new work.

  python3 scripts/pm-search.py [--root DIR] [--rev REV] [--status open,blocked,done]
                               [--open-only] [--workstream wN] [--all]
                               [--limit N] [--json] <term>...

A term that holds a space is matched as an exact phrase. When a search finds
nothing, the text output also counts the items that hold all of its words.

--rev defaults to `origin/main` (falling back to the working tree when
origin/main is unavailable). Pass `--rev WORKTREE` to search local disk.

Exit 0 on success (including 0 matches), 2 on bad arguments or unreadable rev.
"""

from __future__ import annotations

import argparse
import json
import os
import re
import shlex
import subprocess
import sys
from collections import defaultdict
from dataclasses import dataclass

WORKSTREAM_RE = r"w\d+(?:-[a-z0-9]+)*"
STATUS_ORDER = ("open", "blocked", "done")
VALID_STATUSES = set(STATUS_ORDER)

# Canonical board item path patterns:
#   .pm/<ws>/<mN>/README.md, tNNN.md, done/tNNN.md          -> open milestone
#   .pm/<ws>/<NNN>.md                                       -> open inbox note
#   .pm/<ws>/blocked/<mN>/README.md, tNNN.md, done/tNNN.md  -> blocked milestone
#   .pm/<ws>/blocked/<NNN>.md                               -> blocked note
#   .pm/<ws>/done/<mN>/README.md, tNNN.md, done/tNNN.md     -> done milestone
#   .pm/<ws>/done/<NNN>.md                                  -> done note
MILESTONE_FILE_RE = re.compile(
    rf"^\.pm/({WORKSTREAM_RE})/(?:(blocked|done)/)?(m\d+)/(?:README\.md|(?:done/)?t\d+\.md)$"
)
NOTE_FILE_RE = re.compile(
    rf"^\.pm/({WORKSTREAM_RE})/(?:(blocked|done)/)?(\d[^/]*)\.md$"
)

# The line by which an item owns a firing alert (docs/ADR010-observability.md,
# "Ownership rule"), with nothing else on it:
#   **Owns alert:** `AlertName`[, `OtherAlert`...]
OWNS_ALERT_RE = re.compile(r"\s*(?:[-*]\s+)?\*\*Owns alert:\*\*\s+(`\w+`(?:,\s*`\w+`)*)\s*")
FENCE_RE = re.compile(r"\s*(?:```|~~~)")


@dataclass(frozen=True)
class ItemKey:
    status: str
    workstream: str
    item_id: str
    kind: str  # "milestone" or "note"
    canonical_path: str


def classify_path(rel_path: str) -> ItemKey | None:
    """Map a .pm path to its canonical board item, or None for non-item files."""
    m = MILESTONE_FILE_RE.match(rel_path)
    if m:
        ws, bucket, mid = m.groups()
        status = bucket or "open"
        prefix = f".pm/{ws}/{bucket}/" if bucket else f".pm/{ws}/"
        return ItemKey(
            status=status,
            workstream=ws,
            item_id=mid,
            kind="milestone",
            canonical_path=f"{prefix}{mid}/README.md",
        )
    m = NOTE_FILE_RE.match(rel_path)
    if m:
        ws, bucket, nid = m.groups()
        status = bucket or "open"
        return ItemKey(
            status=status,
            workstream=ws,
            item_id=nid,
            kind="note",
            canonical_path=rel_path,
        )
    return None


def extract_title(text: str) -> str:
    """Return the first Markdown heading (skipping YAML frontmatter), or first line."""
    lines = text.splitlines()
    idx = 0
    if lines and lines[0].strip() == "---":
        idx = 1
        while idx < len(lines) and lines[idx].strip() != "---":
            idx += 1
        if idx < len(lines):
            idx += 1
    first_nonempty = ""
    for line in lines[idx:]:
        stripped = line.strip()
        if not stripped:
            continue
        if not first_nonempty:
            first_nonempty = stripped
        if stripped.startswith("#"):
            title = stripped.lstrip("#").strip()
            if title:
                return title
    return first_nonempty[:120]


def owned_alerts(text: str) -> list[str]:
    """Return the alerts text says its item owns; a line in a code fence is an example."""
    names: list[str] = []
    fenced = False
    for line in text.splitlines():
        if FENCE_RE.match(line):
            fenced = not fenced
        elif not fenced and (owns := OWNS_ALERT_RE.fullmatch(line)):
            names += re.findall(r"\w+", owns.group(1))
    return names


def resolves(root: str, rev: str) -> bool:
    return (
        subprocess.run(
            ["git", "-C", root, "rev-parse", "--verify", "--quiet", f"{rev}^{{commit}}"],
            capture_output=True,
        ).returncode
        == 0
    )


def git_grep_files(root: str, rev: str, terms: list[str]) -> list[str]:
    """Return repo-relative .pm paths in rev containing any term (case-insensitive)."""
    cmd = ["git", "-C", root, "grep", "-i", "-I", "-l", "-F"]
    for term in terms:
        cmd.extend(["-e", term])
    cmd.extend([rev, "--", ".pm"])
    done = subprocess.run(cmd, capture_output=True, text=True)
    if done.returncode == 1:
        return []
    if done.returncode != 0:
        raise RuntimeError(f"git grep failed: {done.stderr.strip()}")
    prefix = f"{rev}:"
    paths: list[str] = []
    for line in done.stdout.splitlines():
        if line.startswith(prefix):
            paths.append(line[len(prefix) :])
    return paths


def git_read_blobs(root: str, rev: str, paths: list[str]) -> dict[str, str]:
    """Batch-read repo-relative paths at rev using a single `git cat-file --batch`."""
    if not paths:
        return {}
    unique_paths = sorted(set(paths))
    query = "".join(f"{rev}:{p}\n" for p in unique_paths).encode("utf-8")
    proc = subprocess.run(
        ["git", "-C", root, "cat-file", "--batch"],
        input=query,
        capture_output=True,
    )
    if proc.returncode != 0:
        raise RuntimeError(f"git cat-file --batch failed: {proc.stderr.decode('utf-8', 'replace').strip()}")
    data = proc.stdout
    pos = 0
    results: dict[str, str] = {}
    for path in unique_paths:
        nl = data.find(b"\n", pos)
        if nl == -1:
            break
        header = data[pos:nl].decode("utf-8", "replace")
        pos = nl + 1
        parts = header.split()
        if len(parts) >= 2 and parts[1] == "missing":
            continue
        if len(parts) < 3:
            continue
        size = int(parts[2])
        blob = data[pos : pos + size]
        pos += size + 1  # trailing LF
        results[path] = blob.decode("utf-8", "replace")
    return results


def worktree_read_matching(
    root: str,
    terms_lower: list[str],
    statuses: set[str],
    workstream: str | None,
) -> tuple[dict[ItemKey, list[str]], dict[str, str]]:
    """Walk .pm on disk and collect matching item files + their canonical files."""
    pm_dir = os.path.join(root, ".pm")
    if not os.path.isdir(pm_dir):
        raise RuntimeError(f"no .pm directory under {root}")

    item_matched_paths: dict[ItemKey, list[str]] = defaultdict(list)
    contents: dict[str, str] = {}
    for dirpath, dirnames, filenames in os.walk(pm_dir):
        # Skip per-dev sandboxes and routine metadata dirs.
        dirnames[:] = [
            d for d in dirnames if not d.startswith("dev-") and d != "routine"
        ]
        for name in filenames:
            if not name.endswith(".md"):
                continue
            abs_path = os.path.join(dirpath, name)
            rel_path = os.path.relpath(abs_path, root).replace(os.sep, "/")
            item = classify_path(rel_path)
            if item is None:
                continue
            if item.status not in statuses:
                continue
            if workstream and item.workstream != workstream:
                continue
            try:
                with open(abs_path, encoding="utf-8", errors="replace") as fh:
                    text = fh.read()
            except OSError:
                continue
            lower = text.lower()
            if any(t in lower for t in terms_lower):
                item_matched_paths[item].append(rel_path)
                contents[rel_path] = text

    for item in item_matched_paths:
        if item.canonical_path not in contents:
            abs_canon = os.path.join(root, item.canonical_path)
            if os.path.isfile(abs_canon):
                try:
                    with open(abs_canon, encoding="utf-8", errors="replace") as fh:
                        contents[item.canonical_path] = fh.read()
                except OSError:
                    pass
    return item_matched_paths, contents


def item_sort_id(item: ItemKey) -> tuple[str, int, str]:
    num = re.search(r"\d+", item.item_id)
    return (item.workstream, int(num.group(0)) if num else 0, item.item_id)


def search_board(
    root: str,
    terms: list[str],
    *,
    rev: str | None = "origin/main",
    statuses: set[str] | None = None,
    workstream: str | None = None,
    require_all: bool = False,
) -> tuple[str, list[dict[str, object]]]:
    """Search .pm board items matching terms and return (source_label, ranked_results)."""
    allowed_statuses = statuses or set(STATUS_ORDER)
    terms_clean = [t.strip() for t in terms if t.strip()]
    terms_lower = [t.lower() for t in terms_clean]

    use_worktree = rev is None or rev.upper() == "WORKTREE"
    resolved_rev = rev
    if not use_worktree:
        assert resolved_rev is not None
        if not resolves(root, resolved_rev):
            if resolved_rev == "origin/main":
                use_worktree = True
            else:
                raise RuntimeError(f"revision {resolved_rev!r} does not resolve")

    if use_worktree:
        source_label = "worktree"
        item_matched_paths, contents = worktree_read_matching(
            root, terms_lower, allowed_statuses, workstream
        )
    else:
        assert resolved_rev is not None
        source_label = resolved_rev
        matched_files = git_grep_files(root, resolved_rev, terms_clean)
        item_matched_paths = defaultdict(list)
        paths_to_read: list[str] = []
        for path in matched_files:
            item = classify_path(path)
            if item is None:
                continue
            if item.status not in allowed_statuses:
                continue
            if workstream and item.workstream != workstream:
                continue
            item_matched_paths[item].append(path)
            paths_to_read.append(path)
            paths_to_read.append(item.canonical_path)
        contents = git_read_blobs(root, resolved_rev, paths_to_read)

    results: list[dict[str, object]] = []
    for item, matched_paths in item_matched_paths.items():
        canon_text = contents.get(item.canonical_path, "")
        title = extract_title(canon_text) if canon_text else ""
        if not title and matched_paths:
            title = extract_title(contents.get(matched_paths[0], ""))
        title_lower = title.lower()

        combined_lower = "\n".join(
            contents.get(p, "").lower()
            for p in sorted(set([item.canonical_path, *matched_paths]))
        )
        matched_terms: list[str] = []
        title_hits = 0
        total_hits = 0
        for orig, low in zip(terms_clean, terms_lower):
            count = combined_lower.count(low)
            if count > 0:
                matched_terms.append(orig)
                total_hits += count
                if low in title_lower:
                    title_hits += 1

        if not matched_terms:
            continue
        if require_all and len(matched_terms) < len(terms_clean):
            continue

        results.append(
            {
                "status": item.status,
                "workstream": item.workstream,
                "id": f"{item.workstream}/{item.item_id}",
                "kind": item.kind,
                "title": title,
                "path": item.canonical_path,
                "matched_terms": matched_terms,
                "title_hits": title_hits,
                "total_hits": total_hits,
                "matched_files": sorted(set(matched_paths)),
                # Finished work owns nothing: neither a done item nor the done
                # task of an open milestone.
                "owns_alerts": sorted(
                    {
                        name
                        for p in matched_paths
                        if "/done/" not in p
                        for name in owned_alerts(contents.get(p, ""))
                    }
                ),
                "_sort_key": (
                    STATUS_ORDER.index(item.status),
                    -len(matched_terms),
                    -title_hits,
                    -total_hits,
                    item_sort_id(item),
                ),
            }
        )

    results.sort(key=lambda r: r["_sort_key"])
    for r in results:
        del r["_sort_key"]
    return source_label, results


def parse_statuses(raw: str, open_only: bool) -> set[str]:
    if open_only:
        return {"open", "blocked"}
    chosen = {part.strip().lower() for part in raw.split(",") if part.strip()}
    invalid = chosen - VALID_STATUSES
    if invalid:
        raise ValueError(
            f"unknown status {', '.join(sorted(invalid))}; expected subset of {', '.join(STATUS_ORDER)}"
        )
    if not chosen:
        raise ValueError("status filter must not be empty")
    return chosen


def count_statuses(results: list[dict[str, object]]) -> dict[str, int]:
    return {s: sum(1 for r in results if r["status"] == s) for s in STATUS_ORDER}


def format_counts(counts: dict[str, int]) -> str:
    return ", ".join(f"{s}: {counts[s]}" for s in STATUS_ORDER)


def phrase_word_groups(terms: list[str], require_all: bool) -> list[tuple[list[str], list[str]]]:
    """Return (quoted phrases, separate words to retry with --all) for each retry worth suggesting.

    Under --all every term must match, so one retry covers them all; otherwise
    each phrase could have matched alone and gets its own.
    """
    groups = [terms] if require_all else [[t] for t in terms]
    retries = []
    for group in groups:
        phrases = [t.strip() for t in group if len(t.split()) > 1]
        if phrases:
            words = list(dict.fromkeys(w for t in group for w in t.split()))
            retries.append((phrases, words))
    return retries


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description="Search .pm milestones and inbox notes across all workstreams."
    )
    parser.add_argument(
        "--root",
        default=os.path.dirname(os.path.dirname(os.path.abspath(__file__))),
        help="Repository root (default: parent of scripts/).",
    )
    parser.add_argument(
        "--rev",
        default="origin/main",
        help="Git revision to search (default: origin/main, fallback to worktree; pass WORKTREE for local disk).",
    )
    parser.add_argument(
        "--status",
        default="open,blocked,done",
        help="Comma-separated statuses to include: open,blocked,done.",
    )
    parser.add_argument(
        "--open-only",
        action="store_true",
        help="Shortcut for --status open,blocked.",
    )
    parser.add_argument(
        "--workstream",
        default=None,
        help="Limit results to a single workstream (e.g. w6, w34-routine).",
    )
    parser.add_argument(
        "--all",
        dest="require_all",
        action="store_true",
        help="Require every search term to match an item.",
    )
    parser.add_argument(
        "--limit",
        type=int,
        default=20,
        help="Max items shown per status group in text output (0 = unlimited, default: 20).",
    )
    parser.add_argument(
        "--json",
        dest="as_json",
        action="store_true",
        help="Emit machine-readable JSON.",
    )
    parser.add_argument(
        "terms",
        nargs="+",
        help="Search keywords or phrases; a quoted phrase (a term with a space) is matched exactly.",
    )

    args = parser.parse_args(argv)
    try:
        statuses = parse_statuses(args.status, args.open_only)
    except ValueError as err:
        print(f"pm-search: {err}", file=sys.stderr)
        return 2

    if not any(t.strip() for t in args.terms):
        print("pm-search: at least one non-empty search term is required", file=sys.stderr)
        return 2

    def search(terms: list[str], require_all: bool) -> tuple[str, list[dict[str, object]]]:
        return search_board(
            args.root,
            terms,
            rev=args.rev,
            statuses=statuses,
            workstream=args.workstream,
            require_all=require_all,
        )

    hints: list[str] = []
    try:
        source, results = search(args.terms, args.require_all)
        if not results and not args.as_json:
            for phrases, words in phrase_word_groups(args.terms, args.require_all):
                _, matches = search(words, True)
                quoted = ", ".join(f'"{p}"' for p in phrases)
                verb = "is matched as an exact phrase" if len(phrases) == 1 else "are matched as exact phrases"
                hints.append(
                    f"{quoted} {verb}; --all {shlex.join(words)} matches "
                    f"{len(matches)} ({format_counts(count_statuses(matches))})"
                )
    except RuntimeError as err:
        print(f"pm-search: {err}", file=sys.stderr)
        return 2

    counts = count_statuses(results)

    if args.as_json:
        payload = {
            "source": source,
            "terms": args.terms,
            "counts": counts,
            "results": results,
        }
        print(json.dumps(payload, indent=2))
        return 0

    print(
        f"pm-search ({source}): {len(results)} matching item(s) "
        f"({format_counts(counts)})"
    )
    for hint in hints:
        print(hint)
    for status in STATUS_ORDER:
        group = [r for r in results if r["status"] == status]
        if not group:
            continue
        print(f"\n## {status.upper()} ({len(group)})")
        shown = group if args.limit <= 0 else group[: args.limit]
        for r in shown:
            terms_str = ", ".join(r["matched_terms"])  # type: ignore[arg-type]
            title = r["title"] or "(untitled)"
            print(f"  [{status}] {r['id']} — {title} [matched: {terms_str}] ({r['path']})")
        remaining = len(group) - len(shown)
        if remaining > 0:
            print(f"  ... and {remaining} more {status} item(s) (pass --limit 0 to show all)")
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
