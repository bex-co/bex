#!/usr/bin/env python3
import pathlib
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))
import dashboard_test_selection as selection  # noqa: E402


class SelectionTest(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.root = pathlib.Path(self.tmp.name) / "dashboard"
        self.write("src/lib/format.ts", "export const f = 1\n")
        self.write("src/lib/format.test.ts", "import { f } from './format'\n")
        self.write("src/routes/vectors.test.ts", "import { readFileSync } from 'node:fs'\nreadFileSync('../lego/x.json')\n")
        self.write("src/styles/tokens.test.ts", "import css from '../index.css?raw'\n")
        self.write("src/api/schema.test.ts", "import { goSource } from '../test/go-source'\n")
        self.write("src/test/go-source.ts", "import { readFileSync } from 'node:fs'\nexport const goSource = () => readFileSync('../lego/a.go', 'utf8')\n")
        self.write("src/test/render.ts", "export const render = () => null\n")
        self.write("src/lib/render.test.ts", "import { render } from '../test/render'\n")

    def write(self, rel, text):
        path = self.root / rel
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text)

    def select(self, *changed):
        return selection.select(list(changed), self.root)

    def test_a_source_change_selects_it_and_every_disk_reader(self):
        self.assertEqual(
            self.select("dashboard/src/lib/format.ts"),
            ["src/api/schema.test.ts", "src/lib/format.ts", "src/routes/vectors.test.ts", "src/styles/tokens.test.ts"],
        )

    def test_a_test_using_a_helper_that_reads_no_file_is_left_to_vitest(self):
        self.assertNotIn("src/lib/render.test.ts", self.select("dashboard/src/lib/format.ts"))

    def test_a_deleted_file_is_not_passed_to_vitest(self):
        self.assertNotIn("src/lib/gone.ts", self.select("dashboard/src/lib/gone.ts"))

    def test_shared_test_setup_runs_the_full_suite(self):
        self.assertIsNone(self.select("dashboard/src/lib/format.ts", "dashboard/src/test/setup.ts"))

    def test_config_and_dependencies_run_the_full_suite(self):
        for path in ("dashboard/package.json", "dashboard/yarn.lock", "dashboard/vitest.config.ts", "dashboard/tsconfig.test.json"):
            with self.subTest(path=path):
                self.assertIsNone(self.select(path))

    def test_a_document_change_selects_the_files_that_name_what_it_generates(self):
        self.write("src/api/deploys.graphql", "query Deploys { deploys { ...DeployRow } }\n")
        self.write("src/api/row.graphql", "fragment DeployRow on Deploy { id }\n")
        self.write("src/api/other.graphql", "query Other { a }\n")
        self.write("src/graphql/definitions.ts", 'export { DeploysDocument } from "./documents/DeploysDocument"\n')
        self.write("src/graphql/documents/DeploysDocument.ts",
                   'export const DeploysDocument = [{"value":"Deploys"}, {"value":"DeployRow"}]\n')
        self.write("src/graphql/documents/OtherDocument.ts", 'export const OtherDocument = [{"value":"Other"}]\n')
        self.write("src/hooks/use-deploys.ts", "import { DeploysDocument } from '@/graphql/definitions'\n")
        self.write("src/hooks/use-other.ts", "import { OtherDocument } from '@/graphql/definitions'\n")
        for document in ("deploys", "row"):
            with self.subTest(document=document):
                chosen = self.select(f"dashboard/src/api/{document}.graphql")
                self.assertEqual([p for p in chosen if not p.endswith(".test.ts")], ["src/hooks/use-deploys.ts"])

    def test_a_document_change_with_nothing_generated_runs_the_full_suite(self):
        self.write("src/api/deploys.graphql", "query Deploys { a }\n")
        self.assertIsNone(self.select("dashboard/src/api/deploys.graphql"))

    def test_the_backend_schema_selects_only_the_disk_readers(self):
        chosen = self.select("lego/backend/internal/api/testdata/schema.graphql")
        self.assertEqual(chosen, ["src/api/schema.test.ts", "src/routes/vectors.test.ts", "src/styles/tokens.test.ts"])

    def test_a_change_outside_src_runs_the_full_suite(self):
        self.assertIsNone(self.select("dashboard/x.ts"))


if __name__ == "__main__":
    unittest.main()
