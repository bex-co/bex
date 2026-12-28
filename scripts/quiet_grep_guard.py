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
"""quiet_grep_guard.py — no shell script under pipefail pipes a writer into grep -q (w22/148).

grep -q exits at its first match, the writer's next write dies of SIGPIPE, and pipefail gives the pipe that
status: the match reads as a miss. Where the miss means "safe", the check passes what it exists to refuse. A
bex-api pods/exec grant placed first in its manifest got past the SSH gateway's RBAC check in 104 of 200 runs on
Linux and 146 on macOS, and an egress rule admitting 8087 past its check in 172 and 184. ShellCheck does not
see it. Capture the text, then read it from a here-string: grep -q PATTERN <<<"$text".

This refuses an echo or printf that expands a variable, or a yq (which writes once per result), piped into a
quiet grep (-q, --quiet, --silent), in code: not in a comment, nor in a string another shell runs. It reads the
shell scripts named on stdin that run under pipefail: those that set it (-o pipefail), and those one of them
sources (. or source, followed through), as gitops-validate.sh sources gitops-checks/*.sh. EXEMPT holds the pipes
that run in a shell without pipefail all the same. shellcheck-validate.sh runs it on the scripts ShellCheck reads:

  git ls-files -- '*.sh' | python3 -B scripts/quiet_grep_guard.py

Exit 0 clean, 1 with each finding on stderr.
"""

from __future__ import annotations

import os
import re
import sys

# Pipes the guard would name that run in another shell, which sets no pipefail: path -> (the pipe's start, why).
EXEMPT = {
    "scripts/ops/verify-sandbox-isolation.sh": (
        'printf "%s" "$out" | grep -q',
        "the agent-standalone-refusal probe is a script for the agent container's /bin/sh -c, which runs it "
        "under set -u alone"),
}

# What one simple command holds: quoted strings, continued lines and any text up to a pipe, a ; or an &.
_WORDS = r"""(?:'[^'\n]*'|"(?:[^"\\\n]|\\[\s\S])*"|\\\n|[^'"|;&\n])*"""
_PIPE = re.compile(rf"(?P<writer>echo|printf|yq)(?P<words>[ \t]{_WORDS})"
                   r"\|\s*[ef]?grep\s+(?:-\S+\s+)*-(?:[A-Za-z]*q|-quiet|-silent)")
_WRITER = re.compile(r"(?<![\w$./-])(?:echo|printf|yq)(?=[ \t])")
# Where a command starts: what may come before its name on the line.
_COMMAND = re.compile(r"(?:^|[;&|({!`]|\b(?:if|then|do|else|elif|while|until|time))\s*$")
_PIPEFAIL = re.compile(r"-[A-Za-z]*o\s+pipefail\b")
_SOURCE = re.compile(r"(?:^|[;&|({!]|\b(?:then|do|else))\s*(?:\.|source)\s+(?P<arg>[^\n]*)", re.MULTILINE)
# The script a source line names: a literal path, or the part after a variable or $(...) ($here/lib/x.sh).
_SOURCED = re.compile(r"(?:(?P<after>[)}\w])/|(?<![\w./${-]))(?P<path>[\w.-][\w./-]*\.sh)\b")


def context(prefix: str) -> str:
    """What text after PREFIX, which starts at the start of a line, is: code, a string or a comment.
    A $(...) inside a double-quoted string is code."""
    stack = ["code"]
    i = 0
    while i < len(prefix):
        c = prefix[i]
        if c == "\\":
            i += 2
            continue
        if stack[-1] == "code":
            if c == "'":
                end = prefix.find("'", i + 1)
                if end < 0:
                    return "string"
                i = end
            elif c == "#" and (i == 0 or prefix[i - 1] in " \t;&|("):
                return "comment"
            elif c == '"':
                stack.append('"')
            elif c == "(":
                stack.append("code")
            elif c == ")" and len(stack) > 1:
                stack.pop()
        elif c == '"':
            stack.pop()
        elif prefix.startswith("$(", i):
            stack.append("code")
            i += 1
        i += 1
    return "code" if stack[-1] == "code" else "string"


def _line_prefix(text: str, at: int) -> str:
    return text[text.rfind("\n", 0, at) + 1:at]


def expands(words: str) -> bool:
    """Whether WORDS expand a variable: an unescaped $ outside single quotes."""
    quote = ""
    i = 0
    while i < len(words):
        c = words[i]
        if quote == "'":
            quote = "" if c == "'" else quote
        elif c == "\\":
            i += 1
        elif c == "'" and not quote:
            quote = "'"
        elif c == '"':
            quote = "" if quote else '"'
        elif c == "$":
            return True
        i += 1
    return False


def pipes(text: str) -> list[tuple[int, str, str]]:
    """Each (line, writer, the pipe's text) in TEXT that pipes a writer into a quiet grep."""
    found = []
    for writer in _WRITER.finditer(text):
        prefix = _line_prefix(text, writer.start())
        if not _COMMAND.search(prefix) or context(prefix) != "code":
            continue
        pipe = _PIPE.match(text, writer.start())
        if pipe and (pipe["writer"] == "yq" or expands(pipe["words"])):
            found.append((text.count("\n", 0, writer.start()) + 1, pipe["writer"], pipe[0]))
    return found


def sets_pipefail(text: str) -> bool:
    return any(context(_line_prefix(text, m.start())) != "comment" for m in _PIPEFAIL.finditer(text))


def sourced(path: str, text: str, scripts: set[str]) -> set[str]:
    """The scripts of SCRIPTS that PATH's TEXT sources, as written from the repository root or from PATH's
    directory."""
    found = set()
    for line in _SOURCE.finditer(text):
        if context(_line_prefix(text, line.start("arg"))) != "code":
            continue
        named = _SOURCED.search(line["arg"])
        if not named:
            continue
        relative = named["path"]
        here = os.path.normpath(os.path.join(os.path.dirname(path), relative))
        candidates = [here, os.path.normpath(relative)]
        if named["after"]:  # $dir/x.sh: wherever $dir is, a script whose path ends so
            candidates += sorted(s for s in scripts if s.endswith("/" + os.path.normpath(relative).lstrip("./")))
        match = next((c for c in candidates if c in scripts), None)
        if match:
            found.add(match)
    return found


def under_pipefail(texts: dict[str, str]) -> dict[str, str]:
    """Each script that runs under pipefail -> itself when it sets it, else a script under it that sources it."""
    scripts = set(texts)
    sources = {path: sourced(path, text, scripts) for path, text in texts.items()}
    found = {path: path for path, text in texts.items() if sets_pipefail(text)}
    todo = sorted(found)
    while todo:
        path = todo.pop()
        for child in sorted(sources[path]):
            if child not in found:
                found[child] = path
                todo.append(child)
    return found


def problems(root: str, paths: list[str]) -> list[str]:
    texts = {}
    for path in paths:
        try:
            with open(os.path.join(root, path), encoding="utf-8", errors="replace") as file:
                texts[path] = file.read()
        except (FileNotFoundError, IsADirectoryError):
            continue
    found, excused = [], set()
    for path, parent in sorted(under_pipefail(texts).items()):
        why = "" if parent == path else f" ({parent} sources it under pipefail)"
        for line, writer, pipe in pipes(texts[path]):
            if path in EXEMPT and pipe.startswith(EXEMPT[path][0]):
                excused.add(path)
                continue
            found.append(f"{path}:{line}: {writer} piped into grep -q, under pipefail{why}: grep exits at its first "
                         f"match, {writer}'s next write dies of SIGPIPE and the match reads as a miss. Capture the "
                         "text, then grep -q PATTERN <<<\"$text\"")
    for path in sorted(EXEMPT.keys() & texts.keys() - excused):
        found.append(f"quiet_grep_guard.py EXEMPT lists {path}, where no pipe starts with {EXEMPT[path][0]!r}; "
                     "remove the entry")
    return found


def main() -> int:
    paths = [line for line in sys.stdin.read().splitlines() if line]
    found = problems(".", paths)
    for problem in found:
        print(problem, file=sys.stderr)
    return 1 if found else 0


if __name__ == "__main__":
    sys.exit(main())
