#!/usr/bin/env python3
"""scripts/github-actions-validate.sh check 11: a production job's log is public.

This repository is public, so every Actions log is too (w5/m501, ADR019
§Decision 5). In a job that holds production credentials (a production-*
environment, or the admin.conf fetch), a kubectl read (get, describe, logs,
exec, top, events, wait) whose output reaches the log fails unless it
  - is captured ($(...), <(...), backticks) or redirected to a file,
  - ends its pipeline in scripts/ops/lib/public_log.py, or in grep -q, wc or a
    redirect,
  - reads one platform namespace by literal -n, with no -A, no -o wide, yaml or
    json, and neither nodes, Machines, `describe pod`, logs nor exec (they name
    nodes and addresses, or carry whatever tenants sent or stored), or
  - sits under a reviewed `# public-log: <reason>` comment.
A read of Secrets or of an API path (`get --raw`) gets neither the third pass
nor public_log.py's, which hashes names and leaves values as they are.
A script that offers --public-log is called with it. Scripts a job runs are
reviewed, not parsed: their output goes through public_log.py.

Usage: public_log_check.py <workflows dir>; prints one violation per line.
"""
from __future__ import annotations

import pathlib
import re
import sys

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1] / "ops" / "lib"))
from public_log import COMPONENT_NAMESPACES  # noqa: E402

READ_VERBS = {"get", "describe", "logs", "exec", "top", "events", "wait"}
# Options that take the next word as their value: every one that kubectl's source
# gives these verbs, because a value read as the verb or the resource hides it.
VALUE_OPTS = {
    "-n", "--namespace", "--context", "--kubeconfig", "--request-timeout", "--as",
    "-l", "--selector", "-o", "--output", "--field-selector", "-c", "--container",
    "--sort-by", "--tail", "--since", "-f", "--filename", "--timeout", "--for",
    "--template", "--raw", "-L", "--label-columns", "--chunk-size", "--subresource",
    "-k", "--kustomize", "--types", "--since-time", "--limit-bytes", "--max-log-requests",
    "--pod-running-timeout", "-v", "--v", "--vmodule", "--log-flush-frequency", "--profile",
    "--profile-output", "--kuberc", "--cache-dir", "--cluster", "--user", "-s", "--server",
    "--proxy-url", "--tls-server-name", "--certificate-authority", "--client-certificate",
    "--client-key", "--token", "--username", "--password", "--as-uid", "--as-group",
    "--as-user-extra",
}
NODE_RESOURCES = re.compile(r"^(nodes?|no|machines?(\.cluster\.x-k8s\.io)?|hcloudmachines?\S*)(/|$)")
POD_RESOURCES = re.compile(r"^(pods?|po)(/|$)")
SECRET_RESOURCES = re.compile(r"^secrets?([./]|$)", re.I)
# Output formats that print more than a platform namespace's names and states.
# Q is a quoted format, which pipeline() does not keep.
FULL_OUTPUTS = {"wide", "yaml", "json", "Q"}
REDACTOR = re.compile(r"^python3 scripts/ops/lib/public_log\.py")
SILENT_SINKS = re.compile(r"^(grep -[a-zA-Z]*[qc]|wc\b|read\b|true\b|:\s*$)")
# A redirect of stdout, except to a device that is the log itself.
REDIRECT = re.compile(
    r"(?:(?<![0-9&>])>{1,2}|&>{1,2})\s*(?!/dev/(?:stdout|stderr|tty|fd/)|/proc/self/fd/)[^&\s>]")
KUBECTL = re.compile(r"(?<![\w./-])kubectl(?![\w.-])")
SCRIPT = re.compile(r"scripts/((?:ops/)?[\w.-]+\.sh)\b")
# A job that runs an admin.conf fetcher (`bash|sh <script>`, or `run: <script>`)
# holds the cluster's credentials; one that only names it, as scripts.yml's
# shellcheck file list does, holds none. Same rule as check 4's inventory.
RUNS_FETCHER = re.compile(
    r"(?:(?:^|[\s;&|(])(?:bash|sh)\s+|run:\s+)(?:\./)?scripts/(?:ops/fetch-app-kubeconfig|verify-substrate)\.sh", re.M)
MARKER = "# public-log:"


def public_log_scripts() -> set[str]:
    root = pathlib.Path("scripts")
    return {p.relative_to(root).as_posix() for p in [*root.glob("*.sh"), *root.glob("ops/*.sh")]
            if "--public-log)" in p.read_text(errors="replace")}


def pipeline(line: str, start: int) -> list[str]:
    """Stages of the pipeline that starts at `start`, up to the first ;, &&,
    ||, a lone &, a closing ) or a backtick. A quoted word becomes the
    placeholder Q, so separators and redirects inside quotes do not count and a
    quoted namespace is never a literal platform one."""
    stages, cur, quote, i = [], [], None, start
    while i < len(line):
        c = line[i]
        if quote:
            if c == quote:
                quote = None
            i += 1
            continue
        if c in "'\"":
            quote = c
            if not cur or cur[-1] != "Q":
                cur.append("Q")
            i += 1
            continue
        two = line[i:i + 2]
        lone_amp = c == "&" and two != "&>" and line[i - 1:i] != ">"
        if two in ("&&", "||") or c in ";)`" or lone_amp:
            break
        if c == "|":
            stages.append("".join(cur).strip())
            cur = []
            i += 1
            continue
        cur.append(c)
        i += 1
    stages.append("".join(cur).strip())
    return stages


def captured(line: str, pos: int) -> bool:
    """Whether `pos` is inside $(...), <(...) or backticks, as the shell reads
    the line: after a backslash or in single quotes none of them opens, and in
    double quotes <( does not."""
    stack, i = [], 0
    while i < pos:
        c, top = line[i], stack[-1] if stack else ""
        if top == "'":
            if c == "'":
                stack.pop()
        elif c == "\\":
            i += 1
        elif line.startswith("$(", i) or (line.startswith("<(", i) and top != '"'):
            stack.append("$(")
            i += 1
        elif c == "`" and c in stack:
            del stack[stack.index(c):]
        elif (c == '"' and top == '"') or (c == ")" and top in ("(", "$(")):
            stack.pop()
        elif c in '`"' or (c in "'(" and top != '"'):
            stack.append(c)
        i += 1
    return "$(" in stack or "`" in stack


def redirected(stage: str) -> bool:
    return REDIRECT.search(stage) is not None


def parse(args: list[str]) -> dict:
    """The namespace, verb and resources of `kubectl <args>`, its output format,
    and whether it spans every namespace or reads an API path."""
    out = {"ns": None, "verb": None, "resources": [], "all": False, "output": None, "raw": False}
    i = 0
    while i < len(args):
        a = args[i]
        value = args[i + 1] if i + 1 < len(args) else None
        if a == "--":  # the rest is exec's own command
            break
        if re.fullmatch(r"-A.*|--all-namespaces(=.*)?", a):
            out["all"] = True
        if re.fullmatch(r"--raw(=.*)?", a):
            out["raw"] = True
        fmt = re.fullmatch(r"(?:-o=?|--output=)(.+)", a)
        if fmt or a in ("-o", "--output"):
            out["output"] = fmt.group(1) if fmt else value
        m = re.fullmatch(r"(?:-n|--namespace)=(.+)", a) or re.fullmatch(r"-n([^-=].*)", a)
        if m:
            out["ns"] = m.group(1)
        elif a in VALUE_OPTS:
            if a in ("-n", "--namespace"):
                out["ns"] = value
            i += 2
            continue
        elif not a.startswith("-"):
            if out["verb"] is None:
                out["verb"] = a
            elif not out["resources"]:
                out["resources"] = a.split(",")
            elif "/" in a:  # `get deploy/x secret/y`; without a slash, a name
                out["resources"].append(a)
        i += 1
    return out


def reads(cmd: dict, kind: re.Pattern) -> bool:
    return any(kind.match(r) for r in cmd["resources"])


def platform_scoped(cmd: dict) -> bool:
    if cmd["all"] or cmd["output"] in FULL_OUTPUTS or cmd["ns"] not in COMPONENT_NAMESPACES:
        return False
    if cmd["verb"] in ("logs", "exec") or reads(cmd, NODE_RESOURCES):
        return False
    return not (cmd["verb"] == "describe" and (not cmd["resources"] or reads(cmd, POD_RESOURCES)))


def production(block: list[tuple[int, str]]) -> bool:
    text = "\n".join(line for _, line in block)
    return bool(re.search(r"^    environment:\s*\S*production-|^      name:\s*\S*production-", text, re.M)) \
        or bool(RUNS_FETCHER.search(text))


def joined(block: list[tuple[int, str]]) -> list[tuple[int, str]]:
    """(first line number, text) with \\ and trailing-| continuations joined."""
    out, buf, first = [], "", None
    for n, raw in block:
        line = raw.rstrip()
        if first is None:
            first = n
        if line.endswith("\\"):
            buf += line[:-1] + " "
            continue
        # A trailing | continues the pipeline; `run: |` opens a YAML block.
        if line.endswith("|") and not line.endswith("||") and not re.search(r":\s*\|$", line):
            buf += line + " "
            continue
        out.append((first, buf + line))
        buf, first = "", None
    if buf:
        out.append((first, buf))
    return out


def jobs(path: pathlib.Path) -> list[tuple[str, list[tuple[int, str]]]]:
    found, in_jobs = [], False
    for n, line in enumerate(path.read_text().splitlines(), 1):
        if re.match(r"^jobs:\s*$", line):
            in_jobs = True
            continue
        if not in_jobs:
            continue
        head = re.match(r"^  ([A-Za-z0-9_-]+):\s*(#.*)?$", line)
        if head:
            found.append((head.group(1), []))
        elif found:
            found[-1][1].append((n, line))
    return found


def violations(path: pathlib.Path, scripts: set[str]) -> list[str]:
    out = []
    for name, block in jobs(path):
        if not production(block):
            continue
        marker = False  # a `# public-log:` line in the comment run just above
        for n, line in joined(block):
            stripped = line.strip()
            if stripped.startswith("#"):
                marker = marker or stripped.startswith(MARKER)
                continue
            if not stripped:
                continue
            reviewed, marker = marker or MARKER in line, False
            if reviewed:
                continue
            for m in SCRIPT.finditer(line):
                if m.group(1) in scripts and "--public-log" not in line:
                    out.append(f"{path}:{n}: job {name}: scripts/{m.group(1)} supports --public-log; a production job must pass it")
            for m in KUBECTL.finditer(line):
                stages = pipeline(line, m.start())
                cmd = parse(stages[0].split()[1:])
                if cmd["verb"] not in READ_VERBS:
                    continue
                sink = stages[-1]
                if captured(line, m.start()) or redirected(stages[0]) or redirected(sink) or SILENT_SINKS.match(sink):
                    continue
                if cmd["raw"] or reads(cmd, SECRET_RESOURCES):
                    prints = f"prints {'an API path' if cmd['raw'] else 'a Secret'} to this public log"
                    fix = "capture it or redirect it to a file (public_log.py hashes names, not values)"
                elif REDACTOR.match(sink) or platform_scoped(cmd):
                    continue
                else:
                    prints = "prints to this public log"
                    fix = "pipe it through scripts/ops/lib/public_log.py, capture it, or read one platform namespace"
                out.append(f"{path}:{n}: job {name}: `kubectl {cmd['verb']}` {prints}; {fix}")
    return out


def main(argv: list[str]) -> int:
    scripts = public_log_scripts()
    for wf in sorted(pathlib.Path(argv[0]).glob("*.yml")):
        for v in violations(wf, scripts):
            print(v)
    return 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
