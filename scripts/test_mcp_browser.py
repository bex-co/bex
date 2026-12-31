#!/usr/bin/env python3
"""Exercise scripts/mcp-browser.py against stand-in agent sessions.

Each session is a real process tree whose ps arguments read like the real one
(an agent, `npm exec @playwright/mcp@…`, its `node …/.bin/playwright-mcp`
child, a Chrome and its helpers), so the script reads the same process table it
reads in a QA run. A stopped (SIGSTOP) Chrome stands in for a hung one.
"""

import os
from pathlib import Path
import signal
import subprocess
import sys
import tempfile
import time
import unittest


SCRIPT = Path(__file__).with_name("mcp-browser.py")

# One stand-in process: for each line of the spec file $1, start a child.
#   node <label> <spec>  another stand-in, whose ps arguments start with <label>
#   leaf <label>         a process that only sleeps, its arguments start with <label>
#   run <out> <go>       once <go> exists, run the script under test with the
#                        arguments in <out>.args, in the foreground, so this
#                        stand-in is its parent; write its output and exit code
STANDIN = r"""
spec="$1"
while IFS=$'\t' read -r kind label arg; do
  case "$kind" in
    node) (exec -a "$label" bash "$0" "$arg") & ;;
    leaf) (exec -a "$label" sleep 600) & ;;
    run)
      out="$label" go="$arg"
      while [ ! -e "$go" ]; do sleep 0.05; done
      python3 "$SCRIPT" $(cat "$out.args") >"$out" 2>&1
      echo "$?" >"$out.exit"
      ;;
  esac
done <"$spec"
# Stay up, with no child of its own, until the test kills the tree.
mkfifo "$spec.fifo"
exec 3<>"$spec.fifo"
read -r -u 3 _
"""

NPX = "npm exec @playwright/mcp@0.0.79 --browser chromium --output-dir .playwright-mcp"
NODE = "node /cache/_npx/x/node_modules/.bin/playwright-mcp --browser chromium --output-dir .playwright-mcp"
# The profile name holds "playwright-mcp": Chrome must still not read as the server.
CHROME = "/cache/chrome-mac/Chrome --remote-debugging-pipe --user-data-dir=/home/qa/.cache/playwright-mcp-profile"
HELPER = "/cache/chrome-mac/Chrome Helper --type=renderer"


def ps():
    out = subprocess.run(["ps", "-A", "-ww", "-o", "pid=,ppid=,stat=,args="], capture_output=True, text=True, check=True).stdout
    procs = {}
    for line in out.splitlines():
        parts = line.split(None, 3)
        if len(parts) == 4 and parts[0].isdigit():
            procs[int(parts[0])] = (int(parts[1]), parts[2], parts[3])
    return procs


def alive(pid):
    p = ps().get(pid)
    return p is not None and not p[1].startswith("Z")


class Session:
    """A stand-in process tree described as nested (label, children) tuples."""

    def __init__(self, tmp, name, tree, run_args=None):
        self.tmp, self.name = Path(tmp), name
        self.out = self.tmp / f"{name}.out"
        self.go = self.tmp / f"{name}.go"
        # Each session executes its own copy: rewriting a script another
        # session's processes are running can end them mid-flight.
        self.standin = self.tmp / f"standin-{name}.sh"
        self.standin.write_text(STANDIN)
        self.labels = []
        root_spec = self._spec(tree, [name])
        if run_args is not None:
            (self.tmp / f"{name}.out.args").write_text(" ".join(run_args))
        env = dict(os.environ, SCRIPT=str(SCRIPT))
        self.proc = subprocess.Popen(
            ["bash", "-c", 'exec -a "$0" bash "$1" "$2"', f"stand-in-{name}", str(self.standin), str(root_spec)],
            env=env,
            start_new_session=True,
        )
        self._wait_for_tree()

    def _spec(self, children, path):
        spec = self.tmp / ("-".join(path) + ".spec")
        lines = []
        for i, child in enumerate(children):
            if child == "RUN":
                lines.append(f"run\t{self.out}\t{self.go}")
                continue
            label, grandchildren = child
            self.labels.append(label)
            if grandchildren is None:
                lines.append(f"leaf\t{label}\t-")
            else:
                lines.append(f"node\t{label}\t{self._spec(grandchildren, path + [str(i)])}")
        # Background children first, the foreground run last.
        lines.sort(key=lambda line: line.startswith("run"))
        spec.write_text("".join(line + "\n" for line in lines))
        return spec

    def tree(self):
        procs, out, stack = ps(), {}, [self.proc.pid]
        while stack:
            pid = stack.pop()
            if pid in procs:
                out[pid] = procs[pid]
                stack.extend(p for p, (ppid, _, _) in procs.items() if ppid == pid)
        return out

    def _wait_for_tree(self):
        deadline = time.monotonic() + 10
        while time.monotonic() < deadline:
            args = [a for _, _, a in self.tree().values()]
            if all(any(a.startswith(label) for a in args) for label in self.labels):
                return
            time.sleep(0.05)
        raise AssertionError(f"stand-in {self.name} never started: {self.tree()}")

    def pid(self, label):
        # One ps snapshot can miss a live process; poll like _wait_for_tree
        # until exactly one match is stable, then fail with the last reading.
        deadline = time.monotonic() + 10
        found = self.pids(label)
        while len(found) != 1 and time.monotonic() < deadline:
            time.sleep(0.05)
            found = self.pids(label)
        if len(found) != 1:
            raise AssertionError(f"{label!r}: {found}")
        return found[0]

    def pids(self, label):
        return [pid for pid, (_, _, a) in self.tree().items() if a.startswith(label)]

    def run(self):
        """Let the stand-in's own `run` line call the script, and return (exit, output)."""
        self.go.touch()
        exit_file = Path(str(self.out) + ".exit")
        deadline = time.monotonic() + 30
        while not exit_file.exists() and time.monotonic() < deadline:
            time.sleep(0.05)
        return int(exit_file.read_text()), self.out.read_text()

    def close(self):
        try:
            os.killpg(self.proc.pid, signal.SIGKILL)
        except ProcessLookupError:
            pass
        self.proc.wait(10)


def mcp_with_browser(helpers=2):
    return (NPX, [(NODE, [(CHROME, [(HELPER, None)] * helpers)])])


def run_script(*args):
    out = subprocess.run([sys.executable, str(SCRIPT), *args], capture_output=True, text=True, timeout=60)
    return out.returncode, out.stdout + out.stderr


class McpBrowserTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.sessions = []

    def tearDown(self):
        for s in self.sessions:
            s.close()
        self.tmp.cleanup()

    def session(self, name, tree, run_args=None):
        s = Session(self.tmp.name, name, tree, run_args)
        self.sessions.append(s)
        return s

    def test_restart_kills_only_this_sessions_stopped_browser(self):
        mine = self.session("mine", [mcp_with_browser()])
        theirs = self.session("theirs", [mcp_with_browser()])
        chrome = mine.pid(CHROME)
        helpers = mine.pids(HELPER)
        os.kill(chrome, signal.SIGSTOP)

        code, out = run_script("status", "--root", str(mine.proc.pid))
        self.assertEqual(code, 0, out)
        self.assertIn(f"mcp {mine.pid(NPX)} {NPX}", out)
        self.assertIn(f"browser {chrome} STOPPED, 2 helper process(es)", out)

        code, out = run_script("restart", "--root", str(mine.proc.pid))
        self.assertEqual(code, 0, out)
        self.assertIn("restarted: killed 3 browser process(es)", out)
        for pid in [chrome, *helpers]:
            self.assertFalse(alive(pid), f"{pid} survived restart")
        # The server itself keeps running: it starts the next browser.
        self.assertTrue(alive(mine.pid(NPX)))
        self.assertTrue(alive(mine.pid(NODE)))
        # Another session's browser is never touched.
        self.assertTrue(alive(theirs.pid(CHROME)))
        self.assertEqual(len([p for p in theirs.pids(HELPER) if alive(p)]), 2)

        code, out = run_script("status", "--root", str(mine.proc.pid))
        self.assertEqual(code, 0, out)
        self.assertIn("browser none: the next browser call starts one", out)

    def test_the_walk_finds_the_session_that_runs_the_script(self):
        theirs = self.session("theirs", [mcp_with_browser()])
        mine = self.session("mine", [mcp_with_browser(helpers=1), "RUN"], run_args=["restart"])
        chrome = mine.pid(CHROME)
        code, out = mine.run()
        self.assertEqual(code, 0, out)
        self.assertIn(f"session {mine.proc.pid}\n", out)
        self.assertIn(f"browser {chrome} running, 1 helper process(es)", out)
        self.assertFalse(alive(chrome))
        self.assertTrue(alive(theirs.pid(CHROME)))

    def test_the_walk_stops_at_an_agent_without_playwright_mcp(self):
        # The agent that runs the script has no Playwright MCP server, but its
        # parent (a terminal multiplexer, say) has another session's.
        outer = self.session(
            "outer",
            [mcp_with_browser(), ("claude --resume test", ["RUN"])],
            run_args=["restart"],
        )
        code, out = outer.run()
        self.assertEqual(code, 2, out)
        self.assertIn("runs no Playwright MCP server", out)
        self.assertTrue(alive(outer.pid(CHROME)))

    def test_a_server_without_a_browser_has_nothing_to_restart(self):
        mine = self.session("mine", [(NPX, [(NODE, [])])])
        code, out = run_script("restart", "--root", str(mine.proc.pid))
        self.assertEqual(code, 0, out)
        self.assertIn("browser none", out)
        self.assertIn("nothing to restart", out)

    def test_a_root_without_a_server_is_an_error(self):
        mine = self.session("mine", [(HELPER, None)])
        code, out = run_script("status", "--root", str(mine.proc.pid))
        self.assertEqual(code, 2, out)
        self.assertIn("runs no Playwright MCP server", out)


if __name__ == "__main__":
    unittest.main()
