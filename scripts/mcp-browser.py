#!/usr/bin/env python3
"""Show or restart the browser this agent session's Playwright MCP server started.

    python3 scripts/mcp-browser.py status
    python3 scripts/mcp-browser.py restart

A hung Chrome holds every Playwright MCP call until the client gives up: the
playwright entry's "timeout" in .mcp.json, and before that existed Claude Code's
1800 s idle limit per call (w3-routine/242). Killing that server's own Chrome
ends the hung call with an error, and the server, which keeps running, launches
a fresh browser on the next call. /qa-find-bugs runs this from its preflight.

"This session" is the nearest ancestor of this script with a Playwright MCP
server as a direct child: an agent CLI spawns its stdio MCP servers itself and
runs this script under a shell of its own, so a teammate session's server is
never an ancestor's child. The walk stops at the first agent CLI it meets, so a
session without a Playwright MCP server never climbs into a terminal
multiplexer and finds another session's.

The browser is every process below that server that is not part of the server
itself (npx runs the server as a node child): Chrome and its helpers. restart
sends exactly those SIGKILL, which also ends a stopped (SIGSTOP) process.

status   prints the session root, each server, and its browser's pid, state and
         helper count. Exit 0.
restart  kills those browsers and waits until they are gone. Exit 0 when every
         one is gone or there was none, 1 when one survived.
Exit 2: this session runs no Playwright MCP server, or a usage error.

--root PID  use PID as the session root instead of walking up (tests).
"""

import argparse
import os
import re
import signal
import subprocess
import sys
import time

# npx runs `npm exec @playwright/mcp@<v> ...`, which runs
# `node .../.bin/playwright-mcp ...`; a direct install runs
# `node .../@playwright/mcp/cli.js` or `mcp-server-playwright`. Chrome's own
# arguments name none of these: a profile such as `playwright-mcp-profile` is
# not a path that ends in the binary's name.
MCP_RE = re.compile(r"@playwright/mcp|(^|/)(playwright-mcp|mcp-server-playwright)(\s|$)")
AGENT_RE = re.compile(r"^(\S*/)?(claude|codex)([-.]\S*)?(\s|$)|@anthropic-ai/claude-code/|@openai/codex/")
WAIT_SECONDS = 10


class NoSession(Exception):
    pass


def processes():
    out = subprocess.run(
        ["ps", "-A", "-ww", "-o", "pid=,ppid=,stat=,args="],
        capture_output=True,
        text=True,
        check=True,
    ).stdout
    procs = {}
    for line in out.splitlines():
        parts = line.split(None, 3)
        if len(parts) < 3 or not parts[0].isdigit() or not parts[1].isdigit():
            continue
        procs[int(parts[0])] = {
            "ppid": int(parts[1]),
            "stat": parts[2],
            "args": parts[3].strip() if len(parts) > 3 else "",
        }
    return procs


def children(procs, pid):
    return [p for p, info in procs.items() if info["ppid"] == pid and p != pid]


def is_mcp(procs, pid):
    return bool(MCP_RE.search(procs[pid]["args"]))


def session_root(procs, start):
    pid, seen = start, set()
    while pid > 1 and pid in procs and pid not in seen:
        seen.add(pid)
        if any(is_mcp(procs, c) for c in children(procs, pid)):
            return pid
        if AGENT_RE.search(procs[pid]["args"]):
            raise NoSession(f"this session's agent (pid {pid}) runs no Playwright MCP server")
        pid = procs[pid]["ppid"]
    raise NoSession("no ancestor of this script runs a Playwright MCP server")


def subtree(procs, pid):
    out, stack = [], [pid]
    while stack:
        p = stack.pop()
        out.append(p)
        stack.extend(children(procs, p))
    return out


def servers(procs, root):
    """Each Playwright MCP server under root, with the browsers it started."""
    found = []
    for server in sorted(c for c in children(procs, root) if is_mcp(procs, c)):
        part = [p for p in subtree(procs, server) if is_mcp(procs, p)]
        browsers = []
        for p in sorted(part):
            for c in sorted(children(procs, p)):
                if not is_mcp(procs, c):
                    browsers.append((c, subtree(procs, c)))
        found.append((server, browsers))
    return found


def state(stat):
    if stat.startswith("T"):
        return "STOPPED"
    if stat.startswith("Z"):
        return "exited"
    return "running"


def alive(procs, pid):
    return pid in procs and not procs[pid]["stat"].startswith("Z")


def short(args, width=100):
    return args if len(args) <= width else args[: width - 1] + "…"


def main(argv=None):
    parser = argparse.ArgumentParser(description=__doc__.split("\n\n")[0])
    parser.add_argument("command", choices=["status", "restart"])
    parser.add_argument("--root", type=int, help="session root pid (skips the walk)")
    opts = parser.parse_args(argv)

    procs = processes()
    try:
        if opts.root is not None:
            if opts.root not in procs:
                raise NoSession(f"no process {opts.root}")
            root = opts.root
        else:
            root = session_root(procs, os.getpid())
    except NoSession as e:
        print(f"error: {e}", file=sys.stderr)
        return 2
    found = servers(procs, root)
    if not found:
        print(f"error: session {root} runs no Playwright MCP server", file=sys.stderr)
        return 2

    print(f"session {root}")
    targets = []
    for server, browsers in found:
        print(f"mcp {server} {short(procs[server]['args'])}")
        if not browsers:
            print("browser none: the next browser call starts one")
        for pid, tree in browsers:
            print(f"browser {pid} {state(procs[pid]['stat'])}, {len(tree) - 1} helper process(es)")
            targets.extend(tree)
    if opts.command == "status":
        return 0

    if not targets:
        print("nothing to restart")
        return 0
    for pid in targets:
        try:
            os.kill(pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        except PermissionError as e:
            print(f"error: cannot kill {pid}: {e}", file=sys.stderr)
    deadline = time.monotonic() + WAIT_SECONDS
    while True:
        procs = processes()
        left = [p for p in targets if alive(procs, p)]
        if not left or time.monotonic() >= deadline:
            break
        time.sleep(0.2)
    if left:
        print(f"error: still running after SIGKILL: {' '.join(map(str, left))}", file=sys.stderr)
        return 1
    print(f"restarted: killed {len(targets)} browser process(es); the MCP server keeps running and its next call starts a fresh browser")
    return 0


if __name__ == "__main__":
    sys.exit(main())
