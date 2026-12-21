#!/usr/bin/env python3
"""Hold agent-facing prose to a context budget.

Agent instructions grow by accretion: each incident adds a paragraph, nothing
removes one, and every byte is paid on every session that loads it. The
2026-12-04 ablation (bex9 audit) measured what the text bought on real repo
tasks. Conventions belong in checks, not prose, so this guard caps what is
loaded automatically:

  * the root AGENTS.md (in every session's system prompt),
  * each nested AGENTS.md (attached once a session reads a file below it),
  * each skill's frontmatter description (listed in every session unless the
    skill sets `disable-model-invocation: true`), and their total.

Vendored skills (skills-lock.json) are upstream text: they count toward the
total but are exempt from the per-skill cap.

Raising a budget needs evidence, not a paragraph: rerun the ablation with the
new text and show it beats the smaller text by the pre-registered margin. In
that ablation (2 real tasks x 3 conditions x 3 fresh sessions) the full 12 KB
root plus 246 KB of nested guides and 9 KB of skill descriptions scored no
better than the 2 KB root alone, and a Bash-reading agent never loaded a
nested guide at all: only a Read tool call attaches one.

usage:
  agent-context-budget.py [--root DIR] [--rev REV]   # fail when over budget
  agent-context-budget.py [--root DIR] --report      # print the inventory
"""
import argparse
import json
import os
import re
import subprocess
import sys

ROOT_AGENTS_MAX = 2560
NESTED_AGENTS_MAX = 512
SKILL_DESCRIPTION_MAX = 250
LOADED_DESCRIPTIONS_MAX = 6144

INSTRUCTION_NAMES = ("AGENTS.md", "CLAUDE.md", "GEMINI.md")
SKILL_FILE = re.compile(r"^\.claude/skills/([^/]+)/")


def measured(path):
    """Whether the budget reads this file's size: an instruction file or a skill's file."""
    return os.path.basename(path) in INSTRUCTION_NAMES or SKILL_FILE.match(path) is not None


class Tree:
    """The files to measure: a checkout on disk, or a revision's git objects.

    Reading a revision is what /land's gate needs: it judges the commit being
    pushed, never an uncommitted edit beside it.
    """

    def __init__(self, root, rev=None):
        self.root, self.rev = root, rev
        self._paths = None
        self._sizes = {}
        if rev:
            # Names and types only. A size (ls-tree -l) needs the blob, and a
            # partial clone (scripts.yml checks out blob:none without .pm/)
            # fetches each missing blob in a request of its own: over the
            # whole tree that ran past the job's 35 minutes.
            out = subprocess.run(
                ["git", "-C", root, "ls-tree", "-r", "-z", "--format=%(objecttype) %(path)", rev],
                check=True, capture_output=True,
            ).stdout.decode()
            entries = (entry.split(" ", 1) for entry in out.split("\0") if entry)
            self._paths = sorted(path for kind, path in entries if kind == "blob")

    def _blob_sizes(self, paths):
        out = subprocess.run(
            ["git", "-C", self.root, "cat-file", "--batch-check=%(objectsize)"],
            input="".join(f"{self.rev}:{p}\n" for p in paths).encode(),
            check=True, capture_output=True,
        ).stdout.decode().splitlines()
        sizes = [int(size) for size in out]
        # zip(strict=True) needs Python 3.10; ship-gates runs on a host's python3 (3.9 on macOS).
        if len(sizes) != len(paths):
            raise RuntimeError(f"git cat-file returned {len(sizes)} sizes for {len(paths)} paths")
        return dict(zip(paths, sizes))

    def paths(self):
        if self._paths is not None:
            return self._paths
        out = subprocess.run(
            ["git", "-C", self.root, "ls-files", "-z"],
            check=True, capture_output=True,
        ).stdout.decode()
        # A sparse checkout lists paths it did not check out: skip them.
        return sorted(p for p in out.split("\0") if p and os.path.isfile(os.path.join(self.root, p)))

    def size(self, path):
        if self._paths is None:
            return os.path.getsize(os.path.join(self.root, path))
        if not self._sizes:
            # One batch for every file the budget measures, the first time
            # one is asked for; any other path is read on its own.
            self._sizes = self._blob_sizes([p for p in self._paths if measured(p)])
        if path not in self._sizes:
            self._sizes.update(self._blob_sizes([path]))
        return self._sizes[path]

    def read(self, path):
        if self._paths is not None:
            return subprocess.run(
                ["git", "-C", self.root, "show", f"{self.rev}:{path}"],
                check=True, capture_output=True,
            ).stdout.decode("utf-8")
        with open(os.path.join(self.root, path), encoding="utf-8") as f:
            return f.read()


def frontmatter(text):
    if not text.startswith("---"):
        return {}
    end = text.find("\n---", 3)
    if end < 0:
        return {}
    fields, key = {}, None
    for line in text[3:end].splitlines():
        m = re.match(r"^([A-Za-z][\w-]*):\s*(.*)$", line)
        if m:
            key = m.group(1)
            # A block scalar's indicator (>, >-, |, |+ ...) is syntax, not text.
            fields[key] = re.sub(r"^[>|][+-]?\d*$", "", m.group(2).strip())
        elif key and line.startswith((" ", "\t")):
            fields[key] = (fields[key] + " " + line.strip()).strip()
    for k, v in fields.items():
        if len(v) >= 2 and v[0] == v[-1] and v[0] in "\"'":
            fields[k] = v[1:-1]
    return fields


def inventory(tree):
    paths = tree.paths()
    agents = [p for p in paths if os.path.basename(p) in INSTRUCTION_NAMES]
    vendored = set(json.loads(tree.read("skills-lock.json"))["skills"]) if "skills-lock.json" in paths else set()
    skill_bytes = {}
    for p in paths:
        m = SKILL_FILE.match(p)
        if m:
            skill_bytes[m.group(1)] = skill_bytes.get(m.group(1), 0) + tree.size(p)
    skills = []
    for p in paths:
        m = re.match(r"^\.claude/skills/([^/]+)/SKILL\.md$", p)
        if not m:
            continue
        fm = frontmatter(tree.read(p))
        name = m.group(1)
        skills.append(
            {
                "name": name,
                "path": p,
                "description_bytes": len(fm.get("description", "").encode()),
                "model_invocable": fm.get("disable-model-invocation", "").lower() != "true",
                "vendored": name in vendored,
                "bytes": skill_bytes[name],
            }
        )
    return agents, skills


def check(tree):
    agents, skills = inventory(tree)
    problems = []
    for p in agents:
        size = tree.size(p)
        limit = ROOT_AGENTS_MAX if "/" not in p else NESTED_AGENTS_MAX
        if size > limit:
            problems.append(
                f"{p} is {size} bytes, over its {limit}-byte budget: move the rule into a "
                "check (lint, test, script) or delete what restates code"
            )
    for s in skills:
        if s["model_invocable"] and not s["vendored"] and s["description_bytes"] > SKILL_DESCRIPTION_MAX:
            problems.append(
                f"{s['path']} description is {s['description_bytes']} bytes, over "
                f"{SKILL_DESCRIPTION_MAX}: keep only the trigger (what it does, when to use it)"
            )
    loaded = sum(s["description_bytes"] for s in skills if s["model_invocable"])
    if loaded > LOADED_DESCRIPTIONS_MAX:
        problems.append(
            f"skill descriptions loaded into every session total {loaded} bytes, over "
            f"{LOADED_DESCRIPTIONS_MAX}: shorten descriptions, or set "
            "`disable-model-invocation: true` on a skill only a user starts and no skill invokes"
        )
    return problems


def report(tree):
    agents, skills = inventory(tree)
    print("| file | bytes | loaded |")
    print("| --- | ---: | --- |")
    for p in agents:
        when = "every session" if "/" not in p else f"after a Read under {os.path.dirname(p)}/"
        print(f"| {p} | {tree.size(p)} | {when} |")
    print()
    print("| skill | description bytes | all files bytes | listed every session | vendored |")
    print("| --- | ---: | ---: | --- | --- |")
    for s in skills:
        print(
            f"| {s['name']} | {s['description_bytes']} | {s['bytes']} | "
            f"{'yes' if s['model_invocable'] else 'no'} | {'yes' if s['vendored'] else ''} |"
        )
    root_bytes = tree.size("AGENTS.md") if "AGENTS.md" in agents else 0
    loaded = sum(s["description_bytes"] for s in skills if s["model_invocable"])
    print()
    print(f"always loaded: root AGENTS.md {root_bytes} B + skill descriptions {loaded} B")


def main():
    ap = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    ap.add_argument("--root", default=os.path.join(os.path.dirname(os.path.abspath(__file__)), ".."))
    ap.add_argument("--rev", help="measure this revision's git objects instead of the files on disk")
    ap.add_argument("--report", action="store_true")
    args = ap.parse_args()
    tree = Tree(os.path.abspath(args.root), args.rev)
    if args.report:
        report(tree)
        return 0
    problems = check(tree)
    for p in problems:
        print(f"agent-context-budget: {p}", file=sys.stderr)
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
