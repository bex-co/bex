"""Scripts that need a newer bash than macOS's 3.2 say so (scripts/ops/lib/require-bash.sh)."""

import pathlib
import re
import subprocess
import unittest

ROOT = pathlib.Path(__file__).resolve().parent.parent

# What bash 3.2 lacks, by the major version that has it.
FEATURES = {
    4: r"\b(?:declare|local|typeset) -[a-zA-Z]*A|\b(?:mapfile|readarray|coproc)\b|(?<!unset )\bBASHPID\b"
    r"|\$\{\w+(?:\[[^]]*\])?(?:,,?|\^\^?)\}|&>>|\bwait -n\b|\[\[ -v |\bshopt -s (?:globstar|lastpipe|inherit_errexit)",
    5: r"\bEPOCH(?:REALTIME|SECONDS)\b",
}
# require_bash, or a script's own check.
GUARD = re.compile(r"\brequire_bash ([0-9]+)|BASH_VERSINFO|\$\{EPOCHREALTIME:-\}")


def needs(text: str) -> int:
    """The bash major version a script's code (not its comments) needs, 0 when 3.2 will do."""
    code = "\n".join(line for line in text.splitlines() if not line.lstrip().startswith("#"))
    return max((major for major, pattern in FEATURES.items() if re.search(pattern, code)), default=0)


def allows(text: str) -> int:
    """The oldest bash a script lets run, 0 when it does not check."""
    guards = [int(m[1]) if m[1] else 99 for m in GUARD.finditer(text)]
    return max(guards, default=0)


class RequireBashTest(unittest.TestCase):
    def test_every_script_that_needs_a_newer_bash_checks_for_it(self) -> None:
        listed = subprocess.run(["git", "ls-files", "scripts/*.sh"], cwd=ROOT, capture_output=True, text=True, check=True)
        unguarded = []
        for name in listed.stdout.split():
            text = (ROOT / name).read_text()
            if allows(text) < needs(text):
                unguarded.append(f"{name}: add `. scripts/ops/lib/require-bash.sh` and `require_bash {needs(text)}` before the code that needs it")
        self.assertEqual(unguarded, [])

    def test_the_features_are_seen(self) -> None:
        for major, code in [
            (4, "declare -A seen=()"), (4, "  mapfile -t rows < <(ls)"), (4, "kill $BASHPID"), (4, "n=$((BASHPID % 10))"),
            (4, 'echo "${ref,,}"'), (4, "wait -n || true"), (5, 'start="$EPOCHREALTIME"'),
            (0, "declare -a rows=()"), (0, "# mapfile is bash 4"), (0, "unset BASHPID"), (0, "x=${a:-b}"),
        ]:
            self.assertEqual(needs(code), major, code)

    def test_an_older_bash_is_refused_with_the_reason(self) -> None:
        def run(major: int) -> subprocess.CompletedProcess:
            script = f". scripts/ops/lib/require-bash.sh; require_bash {major}; echo ran"
            return subprocess.run(["bash", "-c", script, "scripts/x.sh"], cwd=ROOT, capture_output=True, text=True, check=False)

        self.assertEqual(run(3).stdout, "ran\n")
        refused = run(99)
        self.assertEqual((refused.returncode, refused.stdout), (1, ""))
        self.assertIn("scripts/x.sh: needs bash 99 or newer", refused.stderr)


if __name__ == "__main__":
    unittest.main()
