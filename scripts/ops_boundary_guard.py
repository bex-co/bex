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
"""ops_boundary_guard.py — a workflow job that holds a credential runs scripts only from scripts/ops/.

On 2026-12-15 a stolen token pushed changes to scripts that production
workflows run (fetch-app-kubeconfig.sh, restore-keyvalue.sh,
cluster-diagnose.sh, restore-openbao.sh, lib/public_log.py), so that those
jobs would send their secrets away on their next run. The scripts sat among
some six hundred test and check scripts, and no review rule could single them
out. scripts/ops/ holds them, their tests and the restore scripts operators
run beside them, so one CODEOWNERS line can name who approves a change to them.
Nobody has to approve one until main requires an owner's review
(docs/runbooks/main-owner-review.md).

That review keeps the keys that only these jobs hold: SSH, the Terraform state,
the deploy keys of other repositories. It does not keep production as it is: a
change under deploy/gitops/ or lego/ still goes live without review, and an
administrator's token can remove the rule.

A job holds a credential when a `${{ }}` expression in it, or in the
workflow's top-level env, reads any secret but the automatic GITHUB_TOKEN
(`secrets.NAME`, `secrets['NAME']` or the whole `secrets` object, anywhere in
the expression), or when it may mint an OIDC token (`id-token: write` — block
or flow map, quoted or not — in the job's permissions, or the workflow's when
the job sets none). Every script such a job runs must sit under scripts/ops/,
.github/, infra/terraform/ or infra/packer/ (Terraform and Packer run their
configuration beside the key it is for), and so must every script those run or
import, transitively. Naming a script's path counts as running it, whatever
command takes the path, except in a comment or in what an `echo` or `printf`
prints. A path with an expansion in an environment variable, a Go file built or
run, and a Python import of a module beside the importer, in its lib/, or one
directory up count too. A path built at run time from other words is not
resolved.

Nor may such a job source (`.`, `source`) any other file, whatever its name:
read its values with scripts/ops/lib/release-values.sh. And it builds, runs or
tests no Go package: a job without credentials does that and hands over the
result, which the job checks before it uses it. EXEMPT names the files that may.

PINNED files keep a path outside scripts/ops/ that others depend on.

.github/CODEOWNERS lists those four directories and each PINNED file, and no
other path, because the last line that matches a file decides its owners. Each
line names a team or at least two people: GitHub waives the review of a change
whose author is its only owner.

Not covered: other code such a job runs (npm packages, what an image build
runs), data files it reads, and what the GITHUB_TOKEN's own write permissions
allow.

  python3 scripts/ops_boundary_guard.py [--repo DIR]          # check
  python3 scripts/ops_boundary_guard.py [--repo DIR] --list   # what credential jobs run

Exit 0 clean, 1 code from outside scripts/ops/ or a gap in CODEOWNERS (each
printed), 2 unusable.
"""

from __future__ import annotations

import argparse
import os
import pathlib
import re
import subprocess
import sys
from collections.abc import Iterator

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ci_test_inputs as cti  # noqa: E402

OPS = "scripts/ops/"
ALLOWED = (OPS, ".github/", "infra/terraform/", "infra/packer/")
# Path -> why it cannot move under scripts/ops/.
PINNED = {
    "scripts/install-bex.sh": "every released CLI and the install docs fetch it from "
                              "raw.githubusercontent.com/bex-co/bex/main/scripts/install-bex.sh",
}
# File -> why it may source a file, or build a Go package, outside scripts/ops/.
EXEMPT = {
    "scripts/ops/lib/env-file.sh": "loads an operator's .env, which no job has",
    "scripts/ops/bex-cli-build.sh": "builds the CLI that cli-release.yml signs, and never runs it",
    "scripts/ops/bex-cli-auth-e2e.sh": "no such job runs it: bex-cli-release-notes.sh names it",
}
CODEOWNERS = ".github/CODEOWNERS"
REVIEWED = (*ALLOWED, *PINNED)
WORKFLOWS = ".github/workflows/"
CODE = (".sh", ".bash", ".py", ".js", ".cjs", ".mjs")

# An expression ends at the first `}}` outside a quoted literal.
_EXPRESSION = re.compile(r"\$\{\{(?:[^}']|\}(?!\})|'[^']*')*")
# A quoted literal, or a read of the secrets context and the one secret it
# names, if any: toJSON(secrets) and secrets[matrix.name] name none.
_SECRET = re.compile(r"""'[^']*'|(?<![\w.-])(secrets)(?![\w-])(?:\s*\.\s*(\w+)|\s*\[\s*['"](\w+)['"]\s*\])?""", re.I)
_ID_TOKEN = re.compile(r"(?:^|[\s{,\[])['\"]?id-token['\"]?\s*:\s*['\"]?write\b", re.M)
_WRITE_ALL = re.compile(r"^\s*permissions:\s*write-all\b", re.M)
_JOB = re.compile(r"^  ([\w-]+):\s*(?:#.*)?$")
# A line that is a comment. JavaScript and Go have their own (cti._COMMENT),
# whose `*` and `/*` start a case arm in a shell script.
_COMMENT = re.compile(r"^\s*#")
# An echo or printf and what it prints, up to the next command or a `$(…)`.
_MESSAGE = re.compile(r"""(?:^|[\s;&|({])(?:echo|printf)\b(?:"(?:\\.|(?!\$\()[^"\\])*"|'[^']*'|\\.|(?!\$\()[^;&|"'\\])*""")
# A Go file the job builds or runs: verify-sandbox-isolation.sh builds
# m35-netprobe.go and runs the binary in production Pods.
_GO = re.compile(r"(?:^|[\s;&|(])go\s+(?:run|build)\b[^;&|]*?\s[\"']?(\0?/?[\w.@/-]+\.go)\b")
# Any Go command that compiles; without a file of _GO's it names a package.
_GO_PACKAGE = re.compile(r"(?:^|[\s;&|(])(go\s+(?:run|build|install|test|generate)\b[^;&|)]*)")
# What `.` or `source` reads, in command position. In a jq program `.` is
# followed by an operator or one of its words.
_SOURCED = re.compile(r"""(?:^|[;&|({!]|\b(?:then|do|else|run:))\s*(?:\.|source)\s+["']?"""
                      r"""(?!(?:as|and|or|end|then|else|elif)\b)(?=[^\s"';&|)]*\w)([\w.$\0~][^\s"';&|)]*)""")
_IMPORT = re.compile(r"^\s*(?:from\s+(\.*[\w.]*)\s+import\s+\(?([\w, ]+)|import\s+([\w., ]+))", re.M)
# `${VAR:-path}`: the default is what runs when VAR is unset.
_DEFAULT = re.compile(r"\$\{\w+:?[-=]([^}\s]*)\}")
# A path in an environment variable (`NAME=path` in shell, `NAME: path` in a
# step's env) is handed to something that runs it: isolation-matrix.yml's
# BEX_VERIFY_PROBE names the probe verify-sandbox-isolation-live.sh runs.
_ENV_PATH = re.compile(r"(?:^|[\s\"'])[A-Z][A-Z0-9_]*(?:=|:\s+)[\"']?([\w.@/${}*-]+\.(?:sh|bash|py|cjs|mjs|js))[\"']?(?=[\s\\;]|$)")
_EXPANSION = re.compile(r"\$\{[^}\n]*\}|\$\w+")


def split(text: str) -> tuple[str, dict[str, str]]:
    """A workflow's top level (without `on:`) and each job's body."""
    top, jobs, job, section = [], {}, None, ""
    for line in text.splitlines():
        if line and not line[0].isspace() and not line.startswith("#"):
            section, job = line.split(":", 1)[0], None
            if section not in ("jobs", "on"):
                top.append(line)
            continue
        if section == "jobs":
            if match := _JOB.match(line):
                job = match[1]
                jobs[job] = []
            elif job:
                jobs[job].append(line)
        elif section != "on":
            top.append(line)
    return "\n".join(top), {name: "\n".join(body) for name, body in jobs.items()}


def _permissions(text: str, indent: int) -> str | None:
    """The `permissions:` block at indent, or None when there is none."""
    lines, inside = [], False
    for line in text.splitlines():
        depth = len(line) - len(line.lstrip())
        if depth == indent and line.strip().startswith("permissions:"):
            inside = True
        elif inside and line.strip() and depth <= indent:
            break
        if inside:
            lines.append(line)
    return "\n".join(lines) if inside else None


def credentials(top: str, job: str) -> list[str]:
    """What the job holds beyond the automatic GITHUB_TOKEN."""
    reads = [read for expression in _EXPRESSION.findall(job + "\n" + top) for read in _SECRET.finditer(expression) if read[1]]
    names = {read[2] or read[3] or "" for read in reads}
    found = [f"secrets.{name}" if name else "secrets" for name in sorted(names) if name.upper() != "GITHUB_TOKEN"]
    permissions = _permissions(job, 4)
    if permissions is None:
        permissions = _permissions(top, 0) or ""
    # A commented-out grant is no grant; every other spelling (block, flow
    # map, quoted key or value) is the same YAML permission.
    permissions = "\n".join(line for line in permissions.splitlines() if not line.lstrip().startswith("#"))
    if _ID_TOKEN.search(permissions) or _WRITE_ALL.search(permissions):
        found.append("id-token: write")
    return found


def _imports(source: str, text: str, tracked: set[str]) -> set[str]:
    """The tracked modules a Python source imports from beside it, its lib/
    or one directory up."""
    here = os.path.dirname(source)
    bases = (here, f"{here}/lib", os.path.dirname(here), f"{os.path.dirname(here)}/lib")
    found = set()
    for match in _IMPORT.finditer(text):
        if match[1] is not None:
            module = match[1].lstrip(".").replace(".", "/")
            names = [f"{module}/{n.strip()}" if module else n.strip() for n in match[2].split(",") if n.strip()]
            if module:
                names.append(module)
        else:
            names = [n.strip().split(" as ")[0].replace(".", "/") for n in match[3].split(",") if n.strip()]
        for name in names:
            for base in bases:
                for candidate in (f"{base}/{name}.py", f"{base}/{name}/__init__.py"):
                    candidate = os.path.normpath(candidate)
                    if candidate in tracked:
                        found.add(candidate)
    return found


def _env_paths(value: str, source: str, tracked: set[str]) -> list[str]:
    """The code files an environment value names: a leading expansion is a
    root directory, an inner one (`measure-sandbox-${LEG}.sh`) any text."""
    lead = _EXPANSION.match(value)
    if lead and value[lead.end():lead.end() + 1] == "/":
        value = cti.HOLE + _EXPANSION.sub("*", value[lead.end():])
    else:
        value = _EXPANSION.sub("*", value)
    return [p for p in cti.shell_paths(value, source, tracked) if p.endswith(CODE)]


def _run_paths(value: str, source: str, tracked: set[str]) -> list[str]:
    """The code files a word names. After a hole the file may also be in
    the source's lib/: operator-pins.sh runs `"$lib/sni_proxy_diagnose_public.py"`."""
    paths = cti.shell_paths(value, source, tracked)
    if not paths and value.startswith(cti.HOLE) and "/" not in value[1:].lstrip("/"):
        candidate = os.path.join(os.path.dirname(source), "lib", value[1:].lstrip("/"))
        paths = [candidate] if candidate in tracked else []
    return [p for p in paths if p.endswith(CODE)]


def runs(source: str, text: str, tracked: set[str]) -> set[str]:
    """The tracked code files text, from source, runs (or names) or imports."""
    if source.endswith((".yml", ".yaml")):
        text = cti._jobs(text)
    text = _DEFAULT.sub(r"\1", text)
    comment = cti._COMMENT if source.endswith((".js", ".cjs", ".mjs", ".go")) else _COMMENT
    found = set()
    for line in text.replace("\\\n", " ").splitlines():
        if comment.match(line):
            continue
        line = cti._SHELL_COMMENT.sub("", line)
        for match in _ENV_PATH.finditer(line):
            found.update(_env_paths(match[1], source, tracked))
        holed = cti._SHELL_HOLE.sub(cti.HOLE, line)
        for match in _GO.finditer(holed):
            found.update(cti.shell_paths(match[1], source, tracked))
        for word in cti._SHELL_WORD.findall(_MESSAGE.sub(" ", holed)):
            found.update(_run_paths(word, source, tracked))
    if source.endswith(".py"):
        found |= _imports(source, text, tracked)
    return found


def loads(source: str, text: str, tracked: set[str]) -> set[str]:
    """What text, from source, does to code outside ALLOWED: the files it
    sources and the Go packages it builds or runs."""
    if source in EXEMPT or not source.endswith((".yml", ".yaml", ".sh", ".bash")):
        return set()
    found = set()
    for line in text.replace("\\\n", " ").splitlines():
        if _COMMENT.match(line):
            continue
        line = _MESSAGE.sub(" ", cti._SHELL_HOLE.sub(cti.HOLE, cti._SHELL_COMMENT.sub("", line)))
        for match in _SOURCED.finditer(line):
            name = re.sub(r"^(?:\.\./)+", "", match[1])
            paths = cti.shell_paths(name, source, tracked) or _run_paths(name, source, tracked)
            if not paths or not all(path.startswith(ALLOWED) for path in paths):
                found.add(f"sources {match[1].replace(cti.HOLE, '…')}")
        for match in _GO_PACKAGE.finditer(line):
            if not _GO.search(match[1]):
                found.add(f"runs `{' '.join(match[1].replace(cti.HOLE, '…').split())}`")
    return found


def credential_code(repo: pathlib.Path, tracked: set[str]) -> Iterator[tuple[str, str, list[str], str, str]]:
    """What each credential-holding job runs: its own steps and, transitively,
    every script, as (workflow, job, credentials, source, text)."""
    for workflow in sorted(p for p in tracked if p.startswith(WORKFLOWS) and p.endswith((".yml", ".yaml"))):
        top, jobs = split((repo / workflow).read_text(encoding="utf-8", errors="replace"))
        for job, body in jobs.items():
            held = credentials(top, body)
            if not held:
                continue
            seen: set[str] = set()
            queue = [(workflow, body)]
            while queue:
                source, text = queue.pop()
                yield workflow, job, held, source, text
                for path in sorted(runs(source, text, tracked) - seen):
                    seen.add(path)
                    queue.append((path, (repo / path).read_text(encoding="utf-8", errors="replace")))


def check(repo: pathlib.Path, tracked: set[str]) -> list[str]:
    found: dict[str, list[tuple[str, str, list[str]]]] = {}
    for workflow, job, held, source, text in credential_code(repo, tracked):
        bad = [f"{source} {command}" for command in loads(source, text, tracked)]
        if not source.startswith(ALLOWED) and source not in PINNED:
            bad.append(f"{source} runs")
        for what in bad:
            found.setdefault(what, []).append((workflow, job, held))
    problems = []
    for what, users in sorted(found.items()):
        workflow, job, held = users[0]
        more = f" (+{len(users) - 1} more)" if len(users) > 1 else ""
        problems.append(f"{what} in {os.path.basename(workflow)} job {job}{more}, "
                        f"which holds {', '.join(held[:3])}{' …' if len(held) > 3 else ''}")
    return problems


def owner_gaps(text: str) -> list[str]:
    """Where a CODEOWNERS text asks for less than an owner's review of REVIEWED."""
    owners = {}
    for line in text.splitlines():
        if words := line.split("#", 1)[0].split():
            owners[words[0]] = set(words[1:])
    wanted = [f"/{path}" for path in REVIEWED]
    gaps = [f"no line for {path}" for path in wanted if path not in owners]
    for path, named in owners.items():
        if path not in wanted:
            gaps.append(f"{path} is not one of the reviewed paths, and may take the owners of one")
        elif len(named) < 2 and not any("/" in name for name in named):
            gaps.append(f"{path} needs a team or two people, or its only owner lands a change unreviewed")
    return gaps


def check_owners(repo: pathlib.Path) -> list[str]:
    path = repo / CODEOWNERS
    return owner_gaps(path.read_text(encoding="utf-8")) if path.exists() else ["missing"]


def _tracked(repo: pathlib.Path) -> set[str]:
    return set(subprocess.run(["git", "-C", str(repo), "ls-files", "-z"], capture_output=True,
                              text=True, check=True).stdout.split("\0")) - {""}


def main(argv: list[str]) -> int:
    parser = argparse.ArgumentParser(description=__doc__.splitlines()[0])
    parser.add_argument("--repo", default=".")
    parser.add_argument("--list", action="store_true", help="print every script a credential-holding job runs")
    args = parser.parse_args(argv)
    repo = pathlib.Path(args.repo)
    try:
        tracked = _tracked(repo)
        if args.list:
            users: dict[str, set[str]] = {}
            for workflow, job, _, source, _ in credential_code(repo, tracked):
                if source != workflow:
                    users.setdefault(source, set()).add(f"{os.path.basename(workflow)}:{job}")
            for path, jobs in sorted(users.items()):
                print(f"{path}\t{' '.join(sorted(jobs))}")
            return 0
        problems = check(repo, tracked)
        gaps = check_owners(repo)
    except (OSError, ValueError, subprocess.CalledProcessError) as exc:
        print(f"ops-boundary: unusable: {exc}", file=sys.stderr)
        return 2
    for problem in problems:
        print(f"FAIL: {problem}", file=sys.stderr)
    if problems:
        print("ops-boundary: a job that holds a credential runs only scripts under scripts/ops/: move each "
              "script above there with its tests (git mv), and point its callers at the new path; a path that is "
              "only named belongs in a comment, an echo or a printf. It sources no other file: read values with "
              "scripts/ops/lib/release-values.sh. It builds no Go package: a job without credentials does, and "
              "hands over the result", file=sys.stderr)
    for gap in gaps:
        print(f"FAIL: {CODEOWNERS}: {gap} (docs/runbooks/main-owner-review.md)", file=sys.stderr)
    if problems or gaps:
        return 1
    print("ops-boundary: ok")
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
