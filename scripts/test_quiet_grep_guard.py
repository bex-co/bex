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
"""Self-test for scripts/quiet_grep_guard.py, against throwaway trees."""

import importlib.util
import pathlib
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("quiet_grep_guard", HERE / "quiet_grep_guard.py")
guard = importlib.util.module_from_spec(spec)
spec.loader.exec_module(guard)


class Tree(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = pathlib.Path(self.tmp.name)
        self.paths = []

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, path, text):
        (self.root / path).parent.mkdir(parents=True, exist_ok=True)
        (self.root / path).write_text(text)
        if path not in self.paths:
            self.paths.append(path)

    def named(self):
        """Each finding's path:line."""
        return [problem.split(": ")[0] for problem in guard.problems(str(self.root), self.paths)]


class Pipes(Tree):
    def test_a_writer_piped_into_a_quiet_grep_under_pipefail_is_named(self):
        piped = [
            "echo \"$out\" | grep -q x", "if ! printf '%s\\n' \"$out\" | grep -qF -- x; then exit 1; fi",
            "printf \"%s\" \"${out#v}\" | grep -F -q x", "printf '%s|%s' \"$a\" \"$b\" | grep --quiet x",
            "echo $out | egrep -iq x", "[ $# = 1 ] && echo \"$1\" | grep -q x",
            "printf '%s' \"$out\" \\\n  | grep -q x", "echo \"$out\" |\n  grep -q x",
            # yq writes once per result, so a match on the first leaves more to write.
            "yq -N '.rules[].resources[]' rbac.yaml | grep -qx 'pods/exec'",
            "if yq -N '. | select(.kind == \"Role\") | .rules[]? | .resources[]?' \\\n    a.yaml b.yaml \\\n"
            "    | grep -qx 'pods/exec'; then fail=1; fi",
            "! yq \".ports.$name.port | tostring\" values.yaml | grep -qx 8087",
            "found=\"$(yq '.a' f.yaml | grep -q b && echo yes)\"",
        ]
        for text in piped:
            self.write("scripts/check.sh", f"set -euo pipefail\n{text}\n")
            self.assertEqual(self.named(), ["scripts/check.sh:2"], text)

    def test_what_cannot_lose_a_match_or_runs_in_no_shell_passes(self):
        harmless = [
            "# printf '%s' \"$out\" | grep -q x", "true # echo \"$out\" | grep -q x",
            "grep -q x <<<\"$out\"", "printf '%s' \"$out\" | grep -c x", "echo \"$out\" | grep x >/dev/null",
            "echo \"$out\" || grep -q x file", "echo \"$out\"\ngrep -q x file", "echo \"$out\" | sed s/q/-q/",
            "echo ready | grep -q ready",  # one short write: nothing left to die
            "resources=\"$(yq -N '.rules[].resources[]' rbac.yaml)\"\ngrep -qx 'pods/exec' <<<\"$resources\"",
            "yq -N '.a' f.yaml | grep -c b", "command -v yq | grep -q yq", "toolchains_path kubectl helm yq",
            # A string another shell evaluates, as dev-env.test.sh's assert does with pipefail off.
            "check \"printf '%s' \\\"\\$out\\\" | grep -q x\"",
            "assert 'gateway env' \"yq -N '.env[].name' '$tmp/g.yaml' | grep -qx BEX_SHELL_WS_ADDR\"",
            "bash -c 'echo \"$1\" | grep -q x' _ \"$out\"",
            # A quote that closes a $(...) opens no string through the lines below.
            "img=\"$(yq -N \"select(.kind==\\\"Template\\\") | .spec\" \"$F\")\"\n[ -n \"$img\" ]\n"
            "kubectl get nodes | grep -q Ready",
        ]
        self.write("scripts/check.sh", "\n".join(["set -euo pipefail", *harmless, ""]))
        self.assertEqual(self.named(), [])

    def test_without_pipefail_the_pipe_takes_greps_status(self):
        for header in ("set -eu", "# set -euo pipefail", "set -eu # not pipefail: -o pipefail would lose matches"):
            self.write("scripts/check.sh", f"{header}\necho \"$out\" | grep -q x\nyq '.a' f | grep -q b\n")
            self.assertEqual(self.named(), [], header)


class Sourced(Tree):
    def test_a_script_sourced_under_pipefail_runs_under_it(self):
        self.write("scripts/gitops-validate.sh", "set -euo pipefail\n. scripts/gitops-checks/rbac.sh\n"
                   ". \"$(dirname \"$0\")/lib/helpers.sh\"\n")
        self.write("scripts/gitops-checks/rbac.sh", "# shellcheck shell=bash\n"
                   "if yq -N '.rules[].resources[]' rbac.yaml | grep -qx secrets; then fail=1; fi\n")
        self.write("scripts/lib/helpers.sh", "source \"$here/more.sh\" && ready=1\n")
        self.write("scripts/lib/more.sh", "has() { printf '%s' \"$1\" | grep -qF \"$2\"; }\n")
        # Sourced only where pipefail is off, a library keeps grep's status.
        self.write("scripts/plain.sh", "set -eu\n. scripts/lib/alone.sh\n")
        self.write("scripts/lib/alone.sh", "has() { printf '%s' \"$1\" | grep -qF \"$2\"; }\n")
        # Named in a comment or a string, a script is not sourced.
        self.write("scripts/notes.sh", "set -euo pipefail\n# . scripts/lib/commented.sh\n"
                   "ssh host '. scripts/lib/commented.sh'\n")
        self.write("scripts/lib/commented.sh", "has() { printf '%s' \"$1\" | grep -qF \"$2\"; }\n")
        problems = guard.problems(str(self.root), self.paths)
        self.assertEqual([p.split(": ")[0] for p in problems],
                         ["scripts/gitops-checks/rbac.sh:2", "scripts/lib/more.sh:1"])
        self.assertIn("yq piped into grep -q, under pipefail (scripts/gitops-validate.sh sources it under pipefail)",
                      problems[0])
        self.assertIn("printf piped into grep -q, under pipefail (scripts/lib/helpers.sh sources it under pipefail)",
                      problems[1])
        self.assertIn('Capture the text, then grep -q PATTERN <<<"$text"', problems[1])


class Exempt(Tree):
    def test_an_exempt_pipe_passes_and_an_entry_that_excuses_nothing_fails(self):
        exempt = {"scripts/remote.sh": ('printf "%s" "$out" | grep -q', "the probe runs in the pod's sh -c")}
        with mock.patch.dict(guard.EXEMPT, exempt, clear=True):
            self.write("scripts/remote.sh", "set -euo pipefail\nkubectl exec p -- sh -c '\n"
                       "printf \"%s\" \"$out\" | grep -q refused || exit 1\n'\necho \"$out\" | grep -q x\n")
            self.assertEqual(self.named(), ["scripts/remote.sh:5"])
            self.write("scripts/remote.sh", "set -euo pipefail\ngrep -q x <<<\"$out\"\n")
            self.assertEqual(guard.problems(str(self.root), self.paths), [
                "quiet_grep_guard.py EXEMPT lists scripts/remote.sh, where no pipe starts with "
                "'printf \"%s\" \"$out\" | grep -q'; remove the entry"])

    def test_each_entry_excuses_a_pipe_in_this_repository(self):
        repo = HERE.parent
        for path in guard.EXEMPT:
            self.assertEqual(guard.problems(str(repo), [path]), [], path)
            with mock.patch.dict(guard.EXEMPT, {}, clear=True):
                self.assertNotEqual(guard.problems(str(repo), [path]), [], f"{path} needs no entry")


class Main(Tree):
    def test_reads_the_paths_on_stdin_and_fails_with_each_finding(self):
        self.write("scripts/check.sh", "set -euo pipefail\necho \"$out\" | grep -q x\n")
        self.write("scripts/clean.sh", "set -euo pipefail\ngrep -q x <<<\"$out\"\n")
        run = subprocess.run([sys.executable, "-B", str(HERE / "quiet_grep_guard.py")], cwd=self.root,
                             input="scripts/check.sh\nscripts/clean.sh\nscripts/gone.sh\n", capture_output=True,
                             text=True)
        self.assertEqual(run.returncode, 1, run.stderr)
        self.assertEqual([line.split(": ")[0] for line in run.stderr.splitlines()], ["scripts/check.sh:2"])
        run = subprocess.run([sys.executable, "-B", str(HERE / "quiet_grep_guard.py")], cwd=self.root,
                             input="scripts/clean.sh\n", capture_output=True, text=True)
        self.assertEqual((run.returncode, run.stderr), (0, ""))


if __name__ == "__main__":
    unittest.main()
