"""Every `kubectl port-forward` in scripts/ and .github/workflows/ goes through
scripts/ops/lib/port-forward.sh (w22/m1233).

A script that forwarded a fixed local port and then sent a key to it gave the
key to whatever already listened there: with another process on 38080,
scripts/ops/authz-model.sh sent OpenFGA's preshared key to it. The helper's
pf_start forwards a port the kernel picks and hands out the address only once
kubectl has reported it, and holds the log-read races scripts used to fix one
at a time. This test finds a `kubectl ... port-forward` run as a command (a
continued line joined first, since most of them span two) in every shell
script under scripts/ and every workflow, and fails for one outside the
exceptions below. An exception that matches nothing fails too.
"""

import functools
import pathlib
import re
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parents[3]
HELPER = "scripts/ops/lib/port-forward.sh"

# path: why it forwards by hand.
EXCEPTIONS = {
    "scripts/dev-env.sh": "a supervised forward that restarts itself, on the fixed ports a dev-N's issuer and browser URLs name",
    "scripts/verify-egress-meter.sh": "a throwaway kind cluster on the runner, no credential of a live cluster",
    "scripts/verify-egress-gateway.sh": "a throwaway kind cluster on the runner, no credential of a live cluster",
    "scripts/verify-sandbox-transparent-broker.sh": "a throwaway kind cluster on the runner, no credential of a live cluster",
    "scripts/verify-ingress-tls.sh": "a throwaway kind cluster on the runner, no credential of a live cluster",
}

# Words a command may start with before the program it runs.
_PREFIXES = {"exec", "command", "env", "nohup", "setsid", "sudo", "time", "!"}
_ASSIGNMENT = re.compile(r"^[A-Za-z_][A-Za-z0-9_]*=")
_KUBECTL = re.compile(r'^"?(?:k|kubectl|\S*/kubectl|\$KUBECTL)"?$')
# A workflow step written on one line: `- run: kubectl ...`.
_RUN_KEY = re.compile(r"^(?:-\s+)?run:\s*")
_EXPANSION = re.compile(r"\$\{[^{}]*\}")
# What ends one simple command and starts the next.
_SEPARATORS = re.compile(r"\|\||&&|;;|[;&|(){}`]|\$\(|\bthen\b|\bdo\b|\belse\b|\bif\b|\bwhile\b|\buntil\b")


def _logical_lines(text: str):
    """(first line number, text) for each line, continued lines joined and
    comments dropped."""
    start, parts = None, []
    for number, line in enumerate(text.splitlines(), 1):
        stripped = line.strip()
        if stripped.startswith("#") or stripped.startswith("- #"):
            if not parts:
                continue
            stripped = ""
        stripped = _RUN_KEY.sub("", re.sub(r"(^|\s)#.*$", "", stripped))
        if start is None:
            start = number
        if stripped.endswith("\\"):
            parts.append(stripped[:-1])
            continue
        parts.append(stripped)
        yield start, " ".join(parts)
        start, parts = None, []
    if parts:
        yield start, " ".join(parts)


def _runs_port_forward(command: str) -> bool:
    words = command.split()
    while words and (words[0] in _PREFIXES or _ASSIGNMENT.match(words[0])):
        words.pop(0)
    if words[:1] == ["timeout"]:
        words = words[2:]
    return bool(words) and bool(_KUBECTL.match(words[0])) and "port-forward" in words[1:]


def raw_forwards(text: str) -> list[int]:
    """The line numbers where `text` runs `kubectl port-forward` itself."""
    if "port-forward" not in text:
        return []
    found = []
    for number, line in _logical_lines(text):
        # A ${...} expansion is one word, never a { } group.
        line = _EXPANSION.sub("$V", line)
        if "port-forward" in line and any(_runs_port_forward(c) for c in _SEPARATORS.split(line)):
            found.append(number)
    return found


def _is_shell(path: pathlib.Path) -> bool:
    if path.suffix == ".sh":
        return True
    try:
        with path.open("rb") as f:
            first = f.readline(200)
    except OSError:
        return False
    return first.startswith(b"#!") and (b"bash" in first or b"/sh" in first)


@functools.cache
def tracked_sources() -> dict[str, str]:
    """Every tracked shell script under scripts/ and every workflow, by path."""
    listed = subprocess.run(
        ["git", "ls-files", "scripts", ".github/workflows"], cwd=ROOT, capture_output=True, text=True, check=True
    ).stdout.split()
    out = {}
    for name in listed:
        path = ROOT / name
        if not path.is_file():
            continue
        workflow = name.startswith(".github/workflows/") and name.endswith((".yml", ".yaml"))
        if workflow or (name.startswith("scripts/") and _is_shell(path)):
            out[name] = path.read_text(errors="replace")
    return out


def check(sources: dict[str, str]) -> tuple[list[str], list[str]]:
    """The raw forwards outside EXCEPTIONS as path:lines, and the exceptions
    that match no forward."""
    found = {name: lines for name, text in sources.items() if (lines := raw_forwards(text))}
    unexplained = [f"{name}:{','.join(map(str, lines))}" for name, lines in sorted(found.items()) if name not in EXCEPTIONS]
    return unexplained, sorted(set(EXCEPTIONS) - set(found))


class RawForwardTest(unittest.TestCase):
    def test_every_forward_goes_through_the_helper(self):
        unexplained, stale = check(tracked_sources())
        self.assertEqual(
            unexplained,
            [],
            f"start these forwards with pf_start from {HELPER} (`pf_start kubectl -n <ns> -- <resource> <remote port>`, "
            "then use $pf_addr): it forwards a port the kernel picks and hands it out only once kubectl has reported it, "
            "so no key goes to another process on a fixed port. A forward that must stay as it is goes in EXCEPTIONS "
            f"in {pathlib.Path(__file__).relative_to(ROOT)}, with its reason.",
        )
        self.assertEqual(stale, [], "these exceptions start no forward any more: remove them")

    def test_a_planted_forward_fails_the_tree_check(self):
        planted = {
            "scripts/ops/planted.sh": "set -e\nkubectl -n auth port-forward service/openfga 38080:8080 >/dev/null 2>&1 &\n",
            ".github/workflows/planted.yml": "jobs:\n  x:\n    steps:\n      - run: |\n"
            "          kubectl -n secrets port-forward pod/openbao-0 38260:8200 &\n",
            "scripts/planted-split.sh": 'echo start\nkubectl -n "$NS" \\\n  port-forward service/hydra-admin 34445:4445 >"$log" 2>&1 &\n',
        }
        unexplained, _ = check(planted)
        self.assertEqual(
            unexplained, [".github/workflows/planted.yml:5", "scripts/ops/planted.sh:2", "scripts/planted-split.sh:2"]
        )

    def test_an_exception_that_matches_nothing_fails(self):
        sources = {name: "kubectl -n x port-forward svc/y :80 &\n" for name in EXCEPTIONS}
        sources["scripts/dev-env.sh"] = "echo no forward here\n"
        self.assertEqual(check(sources), ([], ["scripts/dev-env.sh"]))

    def test_a_planted_forward_is_found(self):
        cases = {
            "a forward over two lines": 'kubectl -n "$NS" port-forward service/hydra-admin \\\n  34445:4445 >"$log" 2>&1 &\n',
            "flags on the second line": 'kubectl --kubeconfig "$k" \\\n  -n auth port-forward svc/x :80 &\n',
            "after other commands": "sleep 1; KUBECONFIG=x kubectl port-forward svc/y 1:2 & pid=$!\n",
            "a kubectl path": '"$bin/kubectl" -n x port-forward svc/y :80 &\n',
            "a k wrapper": "k -n system port-forward pod/x 9091 &\n",
            "an expansion in its flags": 'kubectl -n "${NS:-bex-system}" port-forward "pod/$1" :8091 >"$log" 2>&1 &\n',
            "in a group": "{ kubectl -n x port-forward svc/y :80 & } 2>/dev/null\n",
            "inside a condition": "if kubectl -n x port-forward svc/y :80; then :; fi\n",
            "under exec": "exec kubectl -n x port-forward svc/y :80\n",
            "a one-line workflow step": "      - run: kubectl -n x port-forward svc/y :80 &\n",
        }
        for label, text in cases.items():
            with self.subTest(label):
                self.assertEqual(len(raw_forwards(text)), 1, text)

    def test_what_runs_no_forward_is_not_found(self):
        cases = {
            "the helper's call": "pf_start kubectl -n auth -- service/openfga 8080 || exit 1\n",
            "a comment": "# kubectl -n auth port-forward service/openfga 38080:8080 &\n",
            "a trailing comment": "x=1 # then kubectl port-forward svc/y :80 &\n",
            "a YAML comment": "      # steps fail (e.g. kubelet TLS cert expiry blocking exec/port-forward).\n",
            "a message": 'echo "Session: kubectl --kubeconfig $OUT -n <namespace> exec|attach|port-forward ..."\n',
            "a stub's case": '  *" port-forward "*) echo "Forwarding from 127.0.0.1:1 -> 80" ;;\n',
            "a check of what ran": 'grep -qF "kubectl -n monitoring port-forward svc/am :9093" "$log"\n',
            "another kubectl verb": "kubectl -n auth get pods\n",
        }
        for label, text in cases.items():
            with self.subTest(label):
                self.assertEqual(raw_forwards(text), [], text)


if __name__ == "__main__":
    unittest.main()
