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
"""Tests for image_context_guard.py, on this repository's own programs and .dockerignore, and on small ones."""

import contextlib
import io
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import ci_test_inputs  # noqa: E402
import image_context_guard as guard  # noqa: E402


class RealTree(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.packages = guard.list_packages(guard.CONTEXT)
        cls.dockerignore = (guard.CONTEXT / ".dockerignore").read_text()

    def without(self, line):
        """The errors once the .dockerignore has lost the line."""
        kept = self.dockerignore.splitlines()
        kept.remove(line)
        return guard.left_out(self.packages, "\n".join(kept), guard.CONTEXT)

    def test_every_embedded_file_reaches_the_image_build(self):
        self.assertEqual(guard.left_out(self.packages, self.dockerignore, guard.CONTEXT), [])

    def test_each_module_without_its_line_names_the_file_its_go_embed_and_the_line(self):
        for path, source in (("backend/internal/notifications/alert_texts.json", "alert_texts.go"),
                             ("operator/internal/controller/postgres-monitoring.yaml", "database_monitoring.go"),
                             ("types/tiers/tiers.yaml", "tiers.go")):
            with self.subTest(path):
                errors = self.without(f"!{path}")
                self.assertEqual(len(errors), 1, errors)
                self.assertRegex(errors[0], rf"^lego/{path.rpartition('/')[0]}/{source}:\d+ embeds lego/{path}, which "
                                            rf"lego/.dockerignore leaves out of the image build; add the line !{path}$")

    def test_a_glob_that_brings_files_back_names_each_go_embed_it_served(self):
        errors = "\n".join(self.without("!**/*.sql"))
        self.assertRegex(errors, r"(?m)^lego/backend/internal/store/\w+\.go:\d+ embeds lego/backend/internal/store/"
                                 r"migrations/\S+\.sql and \d+ more, .* add the line !backend/internal/store/"
                                 r"migrations/\*\.sql$")
        self.assertIn("embeds lego/backend/internal/dbrole/ssh-gateway.sql, which", errors)

    def test_every_program_of_the_image_is_read(self):
        dockerfile = (guard.CONTEXT / "Dockerfile").read_text()
        built = guard.programs(dockerfile)
        self.assertEqual(sum(map(len, built.values())), dockerfile.count(" go build -"))
        self.assertIn("./cmd/manager", built["operator", ""])
        self.assertIn("./cmd/api", built["backend", ""])
        # It decodes customers' images, in codecs whose assembly this tag leaves out.
        self.assertEqual(built["operator", "noasm"], ["./cmd/static-variants"])


class Rules(unittest.TestCase):
    def left_out(self, dockerignore, path):
        return ci_test_inputs.covered(path, guard.ignore_patterns(dockerignore))

    def test_an_ignore_file_is_read_as_docker_reads_it(self):
        # Each verdict is github.com/moby/patternmatcher v0.6.1's, which BuildKit uses.
        for dockerignore, path, out in (
                ("**\n!**/*.sql", "a/b/x.sql", False),
                ("**\n!**/*.sql", "x.sql", False),
                ("**\n!**/*.sql\na/", "a/b/x.sql", True),  # the last match wins, and a directory holds its files
                ("**\n!a", "a/b/x.sql", False),
                ("**\n!a/*.sql", "a/b/x.sql", True),  # * stays in its directory
                ("**\n!a/*", "a/b/x.sql", False),  # but matches a directory
                ("**\n!/a/./x.sql  ", "a/x.sql", False),
                ("**\n#!a", "a/x.sql", True),
                ("*.sql", "a/x.sql", False),
                ("a/**", "a/b/x.sql", True),
                ("[ab]/x.*", "b/x.sql", True)):
            with self.subTest(dockerignore=dockerignore, path=path):
                self.assertEqual(self.left_out(dockerignore, path), out)

    def test_what_it_cannot_judge_stops_it(self):
        for line in ("a?b", "a+b", "a\\*b", "**.sql", "a/b**"):
            with self.subTest(line), self.assertRaisesRegex(ValueError, "cannot judge"):
                guard.ignore_patterns(line)
        for command in ("go build ./...", "cd backend && go build -o /a -tags x ./cmd/api", "cd backend && go build ."):
            with self.subTest(command), self.assertRaisesRegex(ValueError, "cannot tell what"):
                guard.programs(f"FROM scratch\nRUN {command}\n")

    def test_a_dockerfile_command_over_several_lines_is_one(self):
        self.assertEqual(guard.programs("# go build ./x\nRUN cd backend  && GOOS=linux \\\n  go build -o /a ./cmd/a\n"
                                        "RUN until xargs go build < deps.txt; do sleep 1; done\n"),
                         {("backend", ""): ["./cmd/a"]})


class Main(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.context = pathlib.Path(self.tmp.name).resolve()
        for path, text in {
                "Dockerfile": "RUN cd app && go build -o /a ./cmd/a\n", "agent-image/Dockerfile": "FROM scratch\n",
                ".dockerignore": "**\n!**/*.go\n!**/go.mod\n!app/cmd/a/docs/*.md\n",
                "app/go.mod": "module example.com/app\n\ngo 1.24\n",
                "app/cmd/a/main.go": 'package main\n\nimport "embed"\n\n//go:embed one.txt all:docs\nvar _ embed.FS\n\n'
                                     "func main() {}\n",
                # Compiled only for the image's platform, which neither a Mac nor CI's arm64 runner is.
                "app/cmd/a/on_linux_amd64.go": 'package main\n\nimport _ "embed"\n\n//go:embed three.txt\n'
                                               "var _ string\n", "app/cmd/a/three.txt": "",
                "app/cmd/a/one.txt": "", "app/cmd/a/docs/kept.md": "", "app/cmd/a/docs/in/two.txt": ""}.items():
            (self.context / path).parent.mkdir(parents=True, exist_ok=True)
            (self.context / path).write_text(text)

    def run_main(self):
        with mock.patch.object(guard, "CONTEXT", self.context), \
                contextlib.redirect_stderr(io.StringIO()) as err:
            return guard.main(), err.getvalue()

    def test_the_lines_it_names_are_the_ones_to_add(self):
        code, err = self.run_main()
        self.assertEqual(code, 1, err)
        self.assertIn("lego/app/cmd/a/main.go:5 embeds lego/app/cmd/a/docs/in/two.txt, which", err)
        self.assertEqual([line.rpartition("add the line ")[2] for line in err.splitlines()],
                         ["!app/cmd/a/docs/in/two.txt", "!app/cmd/a/one.txt", "!app/cmd/a/three.txt"])
        with (self.context / ".dockerignore").open("a") as f:
            f.writelines(line.rpartition("add the line ")[2] + "\n" for line in err.splitlines())
        self.assertEqual(self.run_main(), (0, ""))

    def test_a_program_is_read_with_its_build_tags(self):
        (self.context / "Dockerfile").write_text("RUN cd app && go build -o /a ./cmd/a\n"
                                                 "RUN cd app && go build -tags extra,more -o /b ./cmd/a\n")
        (self.context / "app/cmd/a/tagged.go").write_text("//go:build extra && more\n\npackage main\n\n"
                                                          'import _ "embed"\n\n//go:embed four.txt\nvar _ string\n')
        (self.context / "app/cmd/a/four.txt").write_text("")
        code, err = self.run_main()
        self.assertEqual(code, 1, err)
        # A file both builds embed is named once.
        self.assertEqual([line.rpartition("add the line ")[2] for line in err.splitlines()],
                         ["!app/cmd/a/docs/in/two.txt", "!app/cmd/a/one.txt", "!app/cmd/a/three.txt",
                          "!app/cmd/a/four.txt"])

    def test_a_dockerfile_it_cannot_read_is_no_pass(self):
        (self.context / "Dockerfile").write_text("RUN go build ./...\n")
        code, err = self.run_main()
        self.assertEqual(code, 2, err)
        self.assertIn("unusable: cannot tell what this Dockerfile line builds", err)


if __name__ == "__main__":
    unittest.main()
