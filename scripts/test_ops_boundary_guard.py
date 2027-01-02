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
"""Tests for ops_boundary_guard.py: a credential-holding job runs scripts only from scripts/ops/."""

import importlib.util
import pathlib
import subprocess
import sys
import tempfile
import textwrap
import unittest

HERE = pathlib.Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location("ops_boundary_guard", HERE / "ops_boundary_guard.py")
guard = importlib.util.module_from_spec(spec)
sys.modules["ops_boundary_guard"] = guard
spec.loader.exec_module(guard)

SECRET_JOB = """\
name: drill
on:
  workflow_dispatch:
jobs:
  drill:
    runs-on: ubuntu-24.04-arm
    steps:
      - name: run
        env:
          HCLOUD_TOKEN: ${{{{ secrets.HCLOUD_TOKEN }}}}
        run: |
{run}
"""


def secret_job(*lines):
    return SECRET_JOB.format(run="\n".join(f"          {line}" for line in lines))


class Repo(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.repo = pathlib.Path(self.tmp.name)
        subprocess.run(["git", "init", "-q"], cwd=self.repo, check=True)

    def tearDown(self):
        self.tmp.cleanup()

    def write(self, path, text):
        target = self.repo / path
        target.parent.mkdir(parents=True, exist_ok=True)
        target.write_text(textwrap.dedent(text))

    def problems(self):
        subprocess.run(["git", "add", "-A"], cwd=self.repo, check=True)
        return guard.check(self.repo, guard._tracked(self.repo))

    def assert_flags(self, path):
        problems = self.problems()
        self.assertTrue(any(p.startswith(path + " ") for p in problems), problems)

    def assert_clean(self):
        self.assertEqual(self.problems(), [])


class Credentials(Repo):
    def test_a_secret_job_may_run_only_ops_scripts(self):
        self.write("scripts/ops/a.sh", "echo a\n")
        self.write("scripts/b.sh", "echo b\n")
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/a.sh"))
        self.assert_clean()
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/a.sh", "bash scripts/b.sh"))
        problems = self.problems()
        self.assertEqual(len(problems), 1, problems)
        self.assertIn("scripts/b.sh runs in w.yml job drill, which holds secrets.HCLOUD_TOKEN", problems[0])

    def test_the_automatic_token_is_no_credential(self):
        self.write("scripts/b.sh", "echo b\n")
        self.write(".github/workflows/w.yml", secret_job("bash scripts/b.sh").replace("secrets.HCLOUD_TOKEN", "secrets.GITHUB_TOKEN"))
        self.assert_clean()

    def test_a_workflow_env_secret_reaches_every_job(self):
        self.write("scripts/b.sh", "echo b\n")
        self.write(".github/workflows/w.yml", """\
            name: w
            on: push
            env:
              TOKEN: ${{ secrets.DEPLOY_TOKEN }}
            jobs:
              plain:
                runs-on: ubuntu-latest
                steps:
                  - run: bash scripts/b.sh
            """)
        self.assert_flags("scripts/b.sh")

    def test_bracket_secrets_syntax_is_a_credential(self):
        # GitHub's index syntax for the secrets context reads the same secret
        # as the dot form; a job using it holds the credential all the same.
        self.write("scripts/b.sh", "echo b\n")
        for token in ("${{ secrets['HCLOUD_TOKEN'] }}", '${{ secrets["HCLOUD_TOKEN"] }}'):
            self.write(".github/workflows/w.yml", secret_job("bash scripts/b.sh").replace("${{ secrets.HCLOUD_TOKEN }}", token))
            self.assert_flags("scripts/b.sh")
        # The automatic token stays no credential in bracket form either.
        self.write(".github/workflows/w.yml", secret_job("bash scripts/b.sh").replace(
            "${{ secrets.HCLOUD_TOKEN }}", "${{ secrets['GITHUB_TOKEN'] }}"))
        self.assert_clean()

    def test_a_secret_anywhere_in_an_expression_is_a_credential(self):
        self.write("scripts/b.sh", "echo b\n")
        workflow = secret_job("bash scripts/b.sh")
        for expression, held in (("inputs.a && secrets.HCLOUD_TOKEN", "secrets.HCLOUD_TOKEN"),
                                 ("format('{0}', secrets.HCLOUD_TOKEN)", "secrets.HCLOUD_TOKEN"),
                                 ("format('}}{0}', secrets.HCLOUD_TOKEN)", "secrets.HCLOUD_TOKEN"),
                                 ("secrets.GITHUB_TOKEN || secrets['HCLOUD_TOKEN']", "secrets.HCLOUD_TOKEN"),
                                 ("SECRETS.HCLOUD_TOKEN", "secrets.HCLOUD_TOKEN"),
                                 ("toJSON(secrets)", "secrets"),
                                 ("secrets[inputs.name]", "secrets")):
            with self.subTest(expression=expression):
                self.write(".github/workflows/w.yml", workflow.replace("secrets.HCLOUD_TOKEN", expression))
                problems = self.problems()
                self.assertEqual(len(problems), 1, problems)
                self.assertTrue(problems[0].endswith(f"which holds {held}"), problems)
        for expression in ("inputs.a && secrets.GITHUB_TOKEN", "github.token || secrets['github_token']",
                           "needs.secrets.outputs.ok", "steps.list-secrets.outcome", "format('secrets.{0}', inputs.a)"):
            with self.subTest(expression=expression):
                self.write(".github/workflows/w.yml", workflow.replace("secrets.HCLOUD_TOKEN", expression))
                self.assert_clean()

    def test_id_token_write_inline_or_quoted_is_a_credential(self):
        # YAML flow maps and quoted scalars grant the same id-token: write as
        # the block form; the job holds an OIDC credential either way.
        self.write("scripts/b.sh", "echo b\n")
        workflow = """\
            name: w
            on: push
            jobs:
              build:
                runs-on: ubuntu-latest
                {perms}
                steps:
                  - run: bash scripts/b.sh
            """
        for perms in ("permissions: {contents: read, id-token: write}\n",
                      "permissions:\n                  contents: read\n                  id-token: 'write'\n",
                      'permissions:\n                  contents: read\n                  "id-token": "write"\n'):
            self.write(".github/workflows/w.yml", workflow.format(perms=perms))
            self.assert_flags("scripts/b.sh")

    def test_oidc_from_the_workflow_unless_the_job_sets_its_own_permissions(self):
        self.write("scripts/b.sh", "echo b\n")
        workflow = """\
            name: w
            on: push
            permissions:
              contents: read
              id-token: write
            jobs:
              build:
                runs-on: ubuntu-latest
            {own}
                steps:
                  - run: bash scripts/b.sh
            """
        self.write(".github/workflows/w.yml", workflow.format(own=""))
        self.assert_flags("scripts/b.sh")
        self.write(".github/workflows/w.yml", workflow.format(own="    permissions:\n      contents: read"))
        self.assert_clean()


class Runs(Repo):
    def test_what_an_ops_script_sources_is_checked_too(self):
        self.write("scripts/lib/x.sh", "x() { :; }\n")
        self.write("scripts/ops/a.sh", 'here="$(cd "$(dirname "$0")" && pwd)"\n. "$here/../lib/x.sh"\n')
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/a.sh"))
        self.assert_flags("scripts/lib/x.sh")

    def test_a_lib_variable_resolves_beside_the_script(self):
        self.write("scripts/ops/lib/p.py", "print()\n")
        self.write("scripts/ops/a.sh", 'lib="$(cd "$(dirname "$0")" && pwd)/lib"\npython3 "$lib/p.py"\n')
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/a.sh"))
        self.assert_clean()
        self.write("scripts/b.sh", 'lib="$(cd "$(dirname "$0")" && pwd)/lib"\npython3 "$lib/q.py"\n')
        self.write("scripts/lib/q.py", "print()\n")
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/a.sh", "bash scripts/b.sh"))
        self.assert_flags("scripts/lib/q.py")

    def test_a_one_line_run_step(self):
        self.write("scripts/b.sh", "echo b\n")
        self.write(".github/workflows/w.yml", secret_job("true").replace("run: |\n          true", "run: scripts/b.sh"))
        self.assert_flags("scripts/b.sh")

    def test_a_script_given_to_any_command_is_a_run(self):
        self.write("scripts/b.sh", "echo b\n")
        for line in ("bash -o pipefail scripts/b.sh", "timeout 60 scripts/b.sh", "bash -c 'scripts/b.sh'",
                     "TOKEN=x nohup ./scripts/b.sh &", "cat scripts/b.sh | bash", "for s in scripts/*.sh; do",
                     "echo start; timeout 60 scripts/b.sh", 'echo "out=$(timeout 60 scripts/b.sh)" >>"$GITHUB_OUTPUT"'):
            with self.subTest(line=line):
                self.write(".github/workflows/w.yml", secret_job(line))
                self.assert_flags("scripts/b.sh")
        self.write(".github/workflows/w.yml", secret_job("python3 scripts/ops/a.py"))
        for line in ("subprocess.run(['bash', 'scripts/b.sh'])", 'subprocess.run(["timeout", "60", ROOT + "/x", "scripts/b.sh"])'):
            with self.subTest(line=line):
                self.write("scripts/ops/a.py", f"import subprocess\n{line}\n")
                self.assert_flags("scripts/b.sh")

    def test_a_default_and_a_path_in_the_environment_are_runs(self):
        self.write("scripts/ops/live.sh", 'bash "${PROBE:-scripts/probe.sh}"\n')
        self.write("scripts/probe.sh", "echo\n")
        self.write("scripts/leg-cpu.sh", "echo\n")
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/live.sh"))
        self.assert_flags("scripts/probe.sh")
        self.write("scripts/ops/live.sh", 'bash "${PROBE:-scripts/ops/probe.sh}"\n')
        self.write("scripts/ops/probe.sh", "echo\n")
        self.write(".github/workflows/w.yml", secret_job('PROBE="scripts/leg-${LEG}.sh" \\', "  bash scripts/ops/live.sh"))
        self.assert_flags("scripts/leg-cpu.sh")

    def test_node_stdin_and_go_builds_are_runs(self):
        self.write("scripts/x.cjs", "1\n")
        self.write("scripts/lib/y.mjs", "1\n")
        self.write("scripts/z.go", "package main\n")
        self.write("scripts/ops/a.sh", "node scripts/x.cjs\nnode --input-type=module - <scripts/lib/y.mjs\n"
                                       "GOOS=linux go build -trimpath -o probe scripts/z.go\n")
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/a.sh"))
        problems = self.problems()
        for path in ("scripts/x.cjs", "scripts/lib/y.mjs", "scripts/z.go"):
            self.assertTrue(any(p.startswith(path + " ") for p in problems), (path, problems))

    def test_a_python_import_from_one_directory_up(self):
        self.write("scripts/helper.py", "X = 1\n")
        self.write("scripts/ops/a.py", "import sys\nfrom helper import X\n")
        self.write(".github/workflows/w.yml", secret_job("python3 scripts/ops/a.py"))
        self.assert_flags("scripts/helper.py")

    def test_a_name_in_a_message_or_comment_is_no_run(self):
        self.write("scripts/b.sh", "echo b\n")
        self.write("scripts/ops/a.sh", '# see scripts/b.sh\n#bash scripts/b.sh\necho "push the keys with scripts/b.sh" >&2\n'
                                       'true || { printf "%s\\n" "no \\"key\\"; run scripts/b.sh"; exit 1; }\n')
        self.write("scripts/ops/a.cjs", "/*\n * Called by scripts/b.sh.\n */\n// see scripts/b.sh\n")
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/a.sh", "node scripts/ops/a.cjs",
                                                         "echo 'then run scripts/b.sh'"))
        self.assert_clean()

    def test_a_pinned_path_stays_put(self):
        self.write("scripts/install-bex.sh", "echo\n")
        self.write(".github/workflows/w.yml", secret_job("bash scripts/install-bex.sh"))
        self.assert_clean()


class Loads(Repo):
    def assert_flagged(self, *lines, says):
        self.write(".github/workflows/w.yml", secret_job(*lines))
        problems = self.problems()
        self.assertEqual([p.split(" in w.yml ")[0] for p in problems], [says], problems)

    def test_a_credential_job_sources_only_ops_scripts(self):
        self.write("deploy/x/UPSTREAM", "X_VERSION=1\n")
        self.write("scripts/ops/lib/x.sh", "x() { :; }\n")
        for line, name in ((". deploy/x/UPSTREAM", "deploy/x/UPSTREAM"), ("source deploy/x/UPSTREAM", "deploy/x/UPSTREAM"),
                           ('. "$RUNNER_TEMP/recipe.env"', "…/recipe.env"), ("set -a; . ./values", "./values"),
                           ("if true; then . ../x.env; fi", "../x.env"), ('. "$file"', "$file")):
            with self.subTest(line=line):
                self.assert_flagged(line, says=f".github/workflows/w.yml sources {name}")
        self.write(".github/workflows/w.yml", secret_job("true").replace("run: |\n          true", "run: . deploy/x/UPSTREAM"))
        self.assertEqual(len(self.problems()), 1)
        for line in (". scripts/ops/lib/x.sh", '. "$GITHUB_WORKSPACE/scripts/ops/lib/x.sh"', ". ../../scripts/ops/lib/x.sh",
                     "# . deploy/x/UPSTREAM", "echo 'then . deploy/x/UPSTREAM'", "jq 'if . == null then empty else . end' x.json",
                     "jq -r '.a | . + 1' x.json", "cat deploy/x/UPSTREAM"):
            with self.subTest(line=line):
                self.write(".github/workflows/w.yml", secret_job(line))
                self.assert_clean()
        self.write(".github/workflows/w.yml", secret_job(". deploy/x/UPSTREAM").replace("secrets.HCLOUD_TOKEN", "secrets.GITHUB_TOKEN"))
        self.assert_clean()

    def test_what_an_ops_script_sources_is_judged_too(self):
        self.write("deploy/x/UPSTREAM", "X_VERSION=1\n")
        self.write("scripts/ops/lib/x.sh", "x() { :; }\n")
        self.write("scripts/ops/a.sh", 'lib="$(cd "$(dirname "$0")" && pwd)/lib"\n. "$lib/x.sh"\n')
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/a.sh"))
        self.assert_clean()
        self.write("scripts/ops/lib/x.sh", ". deploy/x/UPSTREAM\n")
        self.assert_flagged("bash scripts/ops/a.sh", says="scripts/ops/lib/x.sh sources deploy/x/UPSTREAM")

    def test_a_credential_job_builds_no_go_package(self):
        self.write("scripts/ops/probe.go", "package main\n")
        for line, command in (("go build -o x ./cmd/x", "go build -o x ./cmd/x"),
                              ("(cd lego/cli && go run ./hack/x -out y)", "go run ./hack/x -out y"),
                              ("GOWORK=off go install ./...", "go install ./..."), ("go test ./...", "go test ./..."),
                              ("go generate ./...", "go generate ./...")):
            with self.subTest(line=line):
                self.assert_flagged(line, says=f".github/workflows/w.yml runs `{command}`")
        self.write("scripts/ops/a.sh", "(cd lego/cli && go build \\\n  -o x .)\n")
        self.assert_flagged("bash scripts/ops/a.sh", says="scripts/ops/a.sh runs `go build -o x .`")
        for line in ("go build -trimpath -o x scripts/ops/probe.go", "go version", "echo 'run go build ./cmd/x'",
                     "# go build ./cmd/x"):
            with self.subTest(line=line):
                self.write(".github/workflows/w.yml", secret_job(line))
                self.assert_clean()

    def test_an_exempt_file_may(self):
        self.write("scripts/ops/bex-cli-build.sh", "(cd lego/cli && go build -o x .)\n")
        self.write(".github/workflows/w.yml", secret_job("bash scripts/ops/bex-cli-build.sh"))
        self.assert_clean()


class Owners(Repo):
    def owners(self, *lines):
        self.write(".github/CODEOWNERS", "\n".join(lines) + "\n")
        return guard.check_owners(self.repo)

    def test_codeowners_covers_every_reviewed_path(self):
        lines = [f"/{path} @one @two" for path in guard.REVIEWED]
        self.assertEqual(self.owners("# who approves", *lines), [])
        for i, path in enumerate(guard.REVIEWED):
            with self.subTest(path=path):
                self.assertEqual(self.owners(*lines[:i], *lines[i + 1:]), [f"no line for /{path}"])

    def test_the_directories_whose_code_runs_beside_a_key_by_design_are_reviewed(self):
        lines = [f"/{path} @one @two" for path in guard.REVIEWED]
        for path in ("infra/terraform/", "infra/packer/"):
            with self.subTest(path=path):
                self.assertEqual(self.owners(*(line for line in lines if path not in line)), [f"no line for /{path}"])
                self.write(f"{path}build.sh", "echo\n")
                self.write(".github/workflows/w.yml", secret_job(f"bash {path}build.sh"))
                self.assert_clean()

    def test_a_codeowners_line_names_two_people_or_a_team(self):
        rest = [f"/{path} @one @two" for path in guard.REVIEWED[1:]]
        self.assertEqual(self.owners("/scripts/ops/ @org/team", *rest), [])
        for line in ("/scripts/ops/ @one", "/scripts/ops/ @one @one", "/scripts/ops/", "/scripts/ops/ @one # @two"):
            with self.subTest(line=line):
                self.assertRegex(" ".join(self.owners(line, *rest)), "needs a team or two people")

    def test_a_later_codeowners_line_cannot_take_a_path_over(self):
        lines = [f"/{path} @one @two" for path in guard.REVIEWED]
        self.assertRegex(" ".join(self.owners(*lines, "/scripts/ops/ @one")), "needs a team or two people")
        for pattern in ("*", "/scripts/ops/lib/", "*.sh"):
            with self.subTest(pattern=pattern):
                self.assertRegex(" ".join(self.owners(*lines, f"{pattern} @one @two")), "not one of the reviewed paths")

    def test_codeowners_is_never_missing(self):
        self.assertEqual(guard.check_owners(self.repo), ["missing"])

    def test_a_gap_in_codeowners_fails_the_command(self):
        lines = [f"/{path} @one @two" for path in guard.REVIEWED]
        self.owners(*lines)
        self.assertEqual(guard.main(["--repo", str(self.repo)]), 0)
        self.owners(*lines[1:])
        self.assertEqual(guard.main(["--repo", str(self.repo)]), 1)


class RealTree(unittest.TestCase):
    def test_the_repository_keeps_its_boundary(self):
        root = HERE.parent
        self.assertEqual(guard.check(root, guard._tracked(root)), [])
        self.assertEqual(guard.check_owners(root), [])

    def test_every_exemption_is_needed(self):
        root = HERE.parent
        tracked = guard._tracked(root)
        exempt, guard.EXEMPT = guard.EXEMPT, {}
        self.addCleanup(setattr, guard, "EXEMPT", exempt)
        flagged = {source for _, _, _, source, text in guard.credential_code(root, tracked) if guard.loads(source, text, tracked)}
        self.assertEqual(flagged, set(exempt))


if __name__ == "__main__":
    unittest.main()
