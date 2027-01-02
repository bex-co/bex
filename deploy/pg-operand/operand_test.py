"""Exercise the actual export scripts and their failure protocol without a server."""
import json
import importlib.util
import os
from pathlib import Path
import re
import subprocess
import tarfile
import tempfile
import unittest

ROOT = Path(__file__).resolve().parent


class ArtifactNamespaceTests(unittest.TestCase):
    def test_operand_tags_do_not_become_native_supplier_inputs(self):
        spec = importlib.util.spec_from_file_location("native_matrix", ROOT.parent / "native-base/matrix.py")
        native = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(native)

        def source(image):
            return 'var nativeToolchains = {\n{line: "18", image: "' + image + '"},\n}\n// nativeBun'

        official = "node:18.20.8@sha256:" + "a" * 64
        self.assertEqual(native.matrix(source(official))["include"][0]["base"], official)
        for major, recipe in json.loads((ROOT / "matrix.json").read_text()).items():
            version = recipe["base"].split(":", 1)[1].split("-", 1)[0]
            image = "ghcr.io/bex-co/bex-operator:" + version + "-postgres-" + "b" * 40 + "@sha256:" + "c" * 64
            with self.subTest(major=major):
                self.assertNotIn(":native-", image)
                self.assertNotIn(":latest", image)
                with self.assertRaises(ValueError):
                    native.matrix(source(image))


# Simulate the database protocol only. The actual export and snapshot-dump
# scripts execute unchanged; real pg_dump errors must prevent a final archive.
# Runtime SQL/snapshot semantics remain the separate per-image PostgreSQL gate.
PSQL = r'''#!/usr/bin/env python3
import os,pathlib,subprocess,sys
root=pathlib.Path(os.environ['TEST_ROOT'])
sql=sys.stdin.read()
assert sql.index('BEGIN ISOLATION LEVEL REPEATABLE READ') < sql.index('pg_export_snapshot()') < sql.index('pgivm.get_restore_immv_commands()') < sql.index('\\! bex-postgres-dump-snapshot') < sql.index('COMMIT;')
assert 'SELECT 1 / 0;' in sql
work=pathlib.Path(os.environ['BEX_EXPORT_WORK'])
(work/'snapshot').write_text('00000001-00000005-1\n')
metadata=pathlib.Path(next(x.split('=',1)[1] for x in sys.argv if x.startswith('metadata_file=')))
if os.environ.get('METADATA_FAIL')=='1': sys.exit(3)
if os.environ.get('HAS_IVM')=='1':metadata.write_text("SELECT pgivm.restore_immv('public.owned_view');\n")
(root/'transaction-open').touch()
result=subprocess.run(['bex-postgres-dump-snapshot']).returncode
(root/'transaction-open').unlink()
sys.exit(0 if result==0 and (work/'dump.complete').exists() else 3)
'''

DUMP = r'''#!/usr/bin/env python3
import json,os,pathlib,sys
root=pathlib.Path(os.environ['TEST_ROOT'])
(root/'dump-argv.json').write_text(json.dumps({'argv':sys.argv[1:],'transaction_open':(root/'transaction-open').exists()}))
destination=pathlib.Path(next(x.split('=',1)[1] for x in sys.argv if x.startswith('--file=')))
destination.mkdir()
(destination/'toc.dat').write_text('partial' if os.environ.get('DUMP_FAIL') else 'complete')
sys.exit(31 if os.environ.get('DUMP_FAIL') else 0)
'''


class ExportProtocolTests(unittest.TestCase):
    def export(self, root, **controls):
        binaries = root / "bin"
        binaries.mkdir()
        for name, body in (("psql", PSQL), ("pg_dump", DUMP)):
            path = binaries / name
            path.write_text(body)
            path.chmod(0o700)
        # The script is installed executable in the image. Use an executable
        # wrapper here so tests don't depend on checkout executable modes.
        wrapper = binaries / "bex-postgres-dump-snapshot"
        wrapper.write_text('#!/bin/sh\nexec sh "$OPERAND_DUMP_SCRIPT"\n')
        wrapper.chmod(0o700)
        environment = dict(os.environ, PATH=str(binaries) + os.pathsep + os.environ["PATH"],
                           TEST_ROOT=str(root), BEX_POSTGRES_EXPORT_ROOT=str(root / "work"),
                           OPERAND_DUMP_SCRIPT=str(ROOT / "dump-snapshot.sh"), PGDATABASE="orders_prod",
                           EXPORT_DIRECTORY="2026-10-31T00:00Z", EXPORT_FILENAME="owned.dir.tar.gz", **controls)
        return subprocess.run(["sh", str(ROOT / "export.sh")], env=environment, capture_output=True, timeout=10)

    def test_complete_export_carries_same_snapshot_metadata_and_cleans_transaction_files(self):
        for has_ivm in ("0", "1"):
            with self.subTest(has_ivm=has_ivm), tempfile.TemporaryDirectory() as folder:
                root = Path(folder)
                result = self.export(root, HAS_IVM=has_ivm)
                self.assertEqual(result.returncode, 0, result.stderr.decode())
                observed = json.loads((root / "dump-argv.json").read_text())
                self.assertTrue(observed["transaction_open"])
                self.assertIn("--snapshot=00000001-00000005-1", observed["argv"])
                with tarfile.open(root / "work/owned.dir.tar.gz") as archive:
                    self.assertIn("2026-10-31T00:00Z/orders_prod/toc.dat", archive.getnames())
                    metadata = archive.extractfile("2026-10-31T00:00Z/pg_ivm_restore.sql").read()
                    self.assertEqual(bool(metadata), has_ivm == "1")
                self.assertEqual(list((root / "work").glob(".bex-postgres-export.*")), [])

    def test_dump_or_metadata_failure_never_produces_a_success_archive(self):
        for control in ("DUMP_FAIL", "METADATA_FAIL"):
            with self.subTest(control=control), tempfile.TemporaryDirectory() as folder:
                root = Path(folder)
                result = self.export(root, **{control: "1"})
                self.assertNotEqual(result.returncode, 0)
                self.assertFalse((root / "work/owned.dir.tar.gz").exists())
                self.assertEqual((root / "dump-argv.json").exists(), control == "DUMP_FAIL")
                self.assertEqual(list((root / "work").glob(".bex-postgres-export.*")), [])


# The publish gate runs check.sh on every platform of the built index. A fake
# registry client and container runtime stand in; the actual gate.sh runs.
ORAS = r'''#!/usr/bin/env python3
import json
print(json.dumps({"manifests": [
    {"digest": "sha256:" + "a" * 64, "platform": {"os": "linux", "architecture": "arm64"}},
    {"digest": "sha256:" + "b" * 64, "platform": {"os": "linux", "architecture": "amd64"}},
    {"digest": "sha256:" + "c" * 64, "platform": {"os": "unknown", "architecture": "unknown"}},
]}))
'''

DOCKER = r'''#!/usr/bin/env python3
import json, os, pathlib, sys
argv = sys.argv[1:]
arch = argv[argv.index("--platform") + 1].split("/")[1]
with open(pathlib.Path(os.environ["TEST_ROOT"]) / "runs.jsonl", "a") as runs:
    runs.write(json.dumps(argv) + "\n")
sys.exit(1 if arch in os.environ.get("FAIL_ARCHES", "").split(",") else 0)
'''


class GateTests(unittest.TestCase):
    def gate(self, root, fail_arches="", arches=()):
        binaries = root / "bin"
        binaries.mkdir()
        for name, body in (("oras", ORAS), ("docker", DOCKER)):
            path = binaries / name
            path.write_text(body)
            path.chmod(0o700)
        environment = dict(os.environ, PATH=str(binaries) + os.pathsep + os.environ["PATH"],
                           TEST_ROOT=str(root), FAIL_ARCHES=fail_arches)
        result = subprocess.run(["bash", str(ROOT / "gate.sh"), "127.0.0.1:5000/operand", "sha256:" + "f" * 64,
                                 "16", "postgis,timescaledb", "postgis", "16.16", *arches],
                                env=environment, capture_output=True, timeout=10)
        runs = [json.loads(line) for line in (root / "runs.jsonl").read_text().splitlines()]
        return result, runs

    def test_every_platform_runs_from_its_own_manifest_even_after_a_failure(self):
        for fail_arches in ("", "arm64", "amd64", "arm64,amd64"):
            with self.subTest(fail_arches=fail_arches), tempfile.TemporaryDirectory() as folder:
                result, runs = self.gate(Path(folder), fail_arches)
                self.assertEqual([run[run.index("--platform") + 1] for run in runs], ["linux/arm64", "linux/amd64"])
                for run, digest in zip(runs, ("a", "b")):
                    self.assertIn("127.0.0.1:5000/operand@sha256:" + digest * 64, run)
                    self.assertEqual(run[-5:], ["/check/check.sh", "16", "postgis,timescaledb", "postgis", "16.16"])
                    for flag in (["--network", "none"], ["--memory", "256m"], ["--memory-swap", "256m"]):
                        self.assertIn(flag, [run[i:i + 2] for i in range(len(run) - 1)])
                stdout = result.stdout.decode()
                for arch in ("arm64", "amd64"):
                    want = "FAIL" if arch in fail_arches else "PASS"
                    self.assertIn("gate_%s=%s" % (arch, want), stdout)
                if fail_arches:
                    self.assertNotEqual(result.returncode, 0)
                    self.assertIn("failed on " + fail_arches.replace(",", " "), result.stderr.decode())
                else:
                    self.assertEqual(result.returncode, 0, result.stderr.decode())

    def test_a_named_platform_runs_alone_on_its_own_runner(self):
        for fail_arches, code in (("", 0), ("amd64", 1)):
            with self.subTest(fail_arches=fail_arches), tempfile.TemporaryDirectory() as folder:
                result, runs = self.gate(Path(folder), fail_arches, ("amd64",))
                self.assertEqual([run[run.index("--platform") + 1] for run in runs], ["linux/amd64"])
                self.assertIn("127.0.0.1:5000/operand@sha256:" + "b" * 64, runs[0])
                self.assertEqual(result.returncode, code, result.stderr.decode())


def workflow_jobs():
    """The publish workflow's jobs as raw text blocks, keyed by job id."""
    text = (ROOT.parent.parent / ".github/workflows/pg-operand-image.yml").read_text()
    jobs, name = {}, None
    for line in text.split("\njobs:\n", 1)[1].splitlines():
        if line[:2] == "  " and line[2:3] not in (" ", "#") and line.rstrip().endswith(":"):
            name = line.strip()[:-1]
            jobs[name] = ""
        elif name:
            jobs[name] += line + "\n"
    return jobs


class WorkflowTests(unittest.TestCase):
    """Every published digest was gated on both architectures, each natively."""

    def test_each_architecture_is_gated_on_its_own_hardware_before_publish(self):
        jobs = workflow_jobs()
        for job, runner, arch in (("build", "ubuntu-24.04-arm", "arm64"), ("gate-amd64", "ubuntu-latest", "amd64")):
            with self.subTest(job=job):
                self.assertIn("    runs-on: %s\n" % runner, jobs[job])
                gate = [line for line in jobs[job].splitlines() if "deploy/pg-operand/gate.sh" in line]
                self.assertEqual(len(gate), 1, gate)
                self.assertTrue(gate[0].rstrip().endswith(" " + arch), gate[0])
        # The arm64 gate runs before the layout leaves the build job.
        build = jobs["build"]
        self.assertLess(build.index("gate.sh"), build.index("actions/upload-artifact"))
        # amd64's marker is written only after its gate, and publish needs it.
        amd64 = jobs["gate-amd64"]
        self.assertLess(amd64.index("gate.sh"), amd64.index("-amd64-gated"))
        publish = jobs["publish"]
        self.assertIn("    needs: [matrix, gate-amd64]\n", publish)
        self.assertIn("name: pg-operand-${{ matrix.major }}-amd64-gated", publish)
        self.assertLess(publish.index("-amd64-gated"), publish.index("oras cp"))
        # Only publish holds a registry write token.
        for job, body in jobs.items():
            self.assertEqual("packages: write" in body, job == "publish", job)


class DuckDBSQLPatchTests(unittest.TestCase):
    """The operand Dockerfile patches pg_duckdb--1.0.0.sql to SET LOCAL and guards regressions."""

    def extract_patch_and_guard(self):
        dockerfile = (ROOT / "Dockerfile").read_text()
        sed_exprs = re.findall(r"-e '([^']+)'", dockerfile)
        self.assertEqual(len(sed_exprs), 3, sed_exprs)
        guard_match = re.search(r"grep -niE '([^']+)' \"/out\$share\"/pg_duckdb\*\.sql", dockerfile)
        self.assertIsNotNone(guard_match, "Dockerfile missing pg_duckdb search_path guard")
        return sed_exprs, guard_match.group(1)

    def test_dockerfile_rewrites_pg_duckdb_search_path_to_set_local_and_guards_sql(self):
        sed_exprs, guard_re = self.extract_patch_and_guard()
        upstream_sql = "\n".join([
            "-- pg_duckdb--1.0.0.sql excerpt",
            "SET search_path = pg_catalog, pg_temp;",
            "CREATE FUNCTION duckdb.helper() RETURNS void LANGUAGE sql",
            "    SET search_path = pg_catalog, pg_temp",
            "    AS $$ SELECT 1; $$;",
            "SET search_path TO duckdb, pg_catalog, pg_temp;",
            "RESET search_path;",
            "DO $$ BEGIN",
            "    SET LOCAL search_path = pg_catalog, pg_temp;",
            "END $$;",
            "",
        ])
        with tempfile.TemporaryDirectory() as folder:
            extdir = Path(folder)
            sql = extdir / "pg_duckdb--1.0.0.sql"
            sql.write_text(upstream_sql)
            # Guard rejects the unpatched upstream script before sed runs.
            pre = subprocess.run(["grep", "-niE", guard_re, str(sql)], capture_output=True, text=True)
            self.assertEqual(pre.returncode, 0, "guard failed to flag unpatched pg_duckdb--1.0.0.sql")
            # Apply the exact Dockerfile sed expressions (portable across GNU/BSD sed).
            cmd = ["sed"]
            for expr in sed_exprs:
                cmd += ["-e", expr]
            cmd.append(str(sql))
            patched = subprocess.run(cmd, check=True, capture_output=True, text=True).stdout
            sql.write_text(patched)
            for want in (
                "SET LOCAL search_path = pg_catalog, pg_temp;",
                "SET LOCAL search_path TO duckdb, pg_catalog, pg_temp;",
                "SET LOCAL search_path = @extschema@, pg_temp;",
                "    SET search_path = pg_catalog, pg_temp\n",
            ):
                self.assertIn(want, patched)
            # Guard passes after rewrite (function-header SET search_path has no ';').
            post = subprocess.run(["grep", "-niE", guard_re, str(sql)], capture_output=True, text=True)
            self.assertEqual(post.returncode, 1, f"guard unexpectedly matched patched SQL:\n{post.stdout}")
            # Guard fails if a future upgrade script reintroduces any non-LOCAL statement.
            for bad in (
                "SET search_path = pg_catalog, pg_temp;\n",
                "  set session search_path to duckdb, public;\n",
                "RESET search_path;\n",
            ):
                with self.subTest(bad=bad.strip()):
                    upgrade = extdir / "pg_duckdb--1.0.0--1.1.0.sql"
                    upgrade.write_text(bad)
                    check = subprocess.run(
                        ["grep", "-niE", guard_re, str(sql), str(upgrade)],
                        capture_output=True, text=True,
                    )
                    self.assertEqual(check.returncode, 0, f"guard missed regression: {bad!r}")


class PostgisSpatialRefSysChunkTests(unittest.TestCase):
    """postgis-srs-chunks.awk splits PostGIS's one spatial_ref_sys INSERT and changes nothing else (w6/331)."""

    HEADER = 'INSERT INTO "spatial_ref_sys" ("srid", "auth_name", "auth_srid", "srtext", "proj4text") VALUES'
    CLAUSE = "ON CONFLICT (srid) DO NOTHING;"
    BEFORE = ["CREATE TABLE spatial_ref_sys (srid integer PRIMARY KEY);", "-- SPATIAL_REF_SYS"]
    AFTER = ["", "SELECT pg_catalog.pg_extension_config_dump('spatial_ref_sys', 'WHERE NOT (srid = 900913)');"]

    @staticmethod
    def row(srid):
        # Upstream's rows carry commas and parentheses inside their strings.
        return "(%d, 'EPSG', %d, 'PROJCS[\"Grid (%d), x\",UNIT[\"m\",1]]', '+proj=tmerc +units=m')" % (srid, srid, srid)

    def script(self, count):
        lines = self.BEFORE + [self.HEADER]
        for srid in range(1, count + 1):
            lines += ["--", "-- EPSG %d : Grid %d " % (srid, srid), "--", self.row(srid) + ("," if srid < count else "")]
        return "\n".join(lines + [self.CLAUSE] + self.AFTER) + "\n"

    def rewrite(self, text, rows=None):
        command = ["awk"] + ([] if rows is None else ["-v", "rows=%s" % rows]) + ["-f", str(ROOT / "postgis-srs-chunks.awk")]
        return subprocess.run(command, input=text, capture_output=True, text=True)

    def statements(self, text):
        """Each spatial_ref_sys INSERT's rows, and the lines outside every INSERT."""
        statements, outside, rows = [], [], None
        for line in text.splitlines():
            if line == self.HEADER:
                self.assertIsNone(rows, "an INSERT began inside another")
                rows = []
            elif rows is None:
                outside.append(line)
            elif line == self.CLAUSE:
                self.assertTrue(rows, "an INSERT with no rows")
                self.assertFalse(rows[-1].endswith(","), rows[-1])
                self.assertTrue(all(r.endswith(",") for r in rows[:-1]), rows)
                statements.append([r.rstrip(",") for r in rows])
                rows = None
            elif line.startswith("("):
                rows.append(line)
        self.assertIsNone(rows, "an INSERT does not end")
        return statements, outside

    def test_the_rows_go_into_statements_of_at_most_the_chunk_size_in_their_order(self):
        for count, rows, sizes in ((7, 3, [3, 3, 1]), (6, 3, [3, 3]), (1, 3, [1]), (1001, None, [500, 500, 1])):
            with self.subTest(count=count, rows=rows):
                original = self.script(count)
                result = self.rewrite(original, rows)
                self.assertEqual(result.returncode, 0, result.stderr)
                got, outside = self.statements(result.stdout)
                self.assertEqual([len(s) for s in got], sizes)
                self.assertEqual([r for s in got for r in s], [self.row(srid) for srid in range(1, count + 1)])
                # Every other line is as it was, the comments between rows included.
                self.assertEqual(outside, self.BEFORE + self.AFTER)
                self.assertEqual(result.stdout.count("\n-- EPSG "), count)

    def test_a_script_without_the_insert_is_unchanged(self):
        text = "CREATE FUNCTION f() RETURNS int LANGUAGE sql AS 'SELECT 1';\nINSERT INTO other VALUES\n(1),\n(2);\n"
        result = self.rewrite(text)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout, text)

    def test_a_layout_it_does_not_know_fails(self):
        good = self.script(4)
        for name, text, rows in (
            ("a row over two lines", good.replace(self.row(2) + ",", self.row(2)[:20] + "\n" + self.row(2)[20:] + ","), 2),
            ("another column list", good.replace('"proj4text") VALUES', '"proj4text", "extra") VALUES'), 2),
            ("another clause", good.replace(self.CLAUSE, ";"), 2),
            ("no clause", good.replace(self.CLAUSE + "\n", ""), 2),
            ("a row after the last", good.replace(self.row(4) + "\n", self.row(4) + "\n" + self.row(5) + "\n"), 2),
            ("a second INSERT", good + self.HEADER + "\n" + self.row(9) + "\n" + self.CLAUSE + "\n", 2),
            ("a chunk size that is not a number", good, "x"),
            ("a chunk size of zero", good, 0),
        ):
            with self.subTest(name):
                result = self.rewrite(text, rows)
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertTrue(result.stderr.strip(), "a refusal says why")

    def test_the_image_rewrites_every_postgis_script_that_carries_it(self):
        dockerfile = (ROOT / "Dockerfile").read_text()
        self.assertIn("--mount=type=bind,source=postgis-srs-chunks.awk,target=/mnt/postgis-srs-chunks.awk", dockerfile)
        self.assertIn('awk -f /mnt/postgis-srs-chunks.awk "$script"', dockerfile)
        # A PostGIS that stops carrying the INSERT, or renames it, fails the build.
        self.assertIn('test "$rewritten" -gt 0', dockerfile)


class PostgisQualifyTests(unittest.TestCase):
    """postgis-qualify.pl names pg_catalog in the superuser-run PostGIS scripts, in code only."""

    def qualify(self, sql):
        result = subprocess.run(
            ["perl", str(ROOT / "postgis-qualify.pl"), "--qualify-stdin"],
            input=sql, capture_output=True, text=True,
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        return result.stdout

    def test_it_qualifies_catalog_operators_against_catalog_typed_columns(self):
        got = self.qualify("SELECT 1 WHERE proname = 'x' AND oid = 5 AND relkind = 'r'::char;\n")
        self.assertIn("proname OPERATOR(pg_catalog.=) 'x'", got)
        self.assertIn("oid OPERATOR(pg_catalog.=) 5", got)
        self.assertIn("relkind OPERATOR(pg_catalog.=) 'r'::char", got)

    def test_it_qualifies_membership_tests_that_carry_no_operator_token(self):
        self.assertIn(
            "name OPERATOR(pg_catalog.<>) ALL (SELECT name FROM lk)",
            self.qualify("DELETE FROM t WHERE name NOT IN(SELECT name FROM lk);\n"))
        self.assertIn(
            "x OPERATOR(pg_catalog.=) ANY (SELECT a FROM t)",
            self.qualify("SELECT 1 WHERE x IN (SELECT a FROM t);\n"))
        self.assertIn(
            "os OPERATOR(pg_catalog.=) ANY (ARRAY['sh', 'windows'])",
            self.qualify("DELETE FROM p WHERE os IN ('sh', 'windows');\n"))
        self.assertIn(
            "state OPERATOR(pg_catalog.<>) ALL (ARRAY['AK','HI'])",
            self.qualify("SELECT 1 WHERE state NOT IN ('AK','HI');\n"))

    def test_it_qualifies_catalog_functions(self):
        self.assertIn(
            "pg_catalog.lower(name)",
            self.qualify("CREATE INDEX i ON t (lower(name));\n"))

    def test_it_sets_a_dynamic_search_path_as_a_value(self):
        # A dynamic SET parses its right-hand side as SQL; set_config takes it as
        # a value. Both the per-install form and the helpers' session form.
        got = self.qualify(
            "EXECUTE 'SET search_path = ' || pg_catalog.quote_ident(a_schema_name) || ', ' || var_cur_search_path;\n")
        self.assertIn(
            "PERFORM pg_catalog.set_config('search_path', "
            "pg_catalog.quote_ident(a_schema_name) || ', ' || var_cur_search_path, false);", got)
        self.assertNotIn("EXECUTE 'SET search_path", got)
        self.assertIn(
            "PERFORM pg_catalog.set_config('search_path', var_cur_search_path, false);",
            self.qualify("EXECUTE 'SET search_path = ' || var_cur_search_path;\n"))

    def test_it_persists_a_database_search_path_from_current(self):
        got = self.qualify(
            "\t\tEXECUTE 'ALTER DATABASE ' || quote_ident(current_database())\n"
            "\t\t\t\t || ' SET search_path = ' || var_cur_search_path;\n")
        self.assertIn("PERFORM pg_catalog.set_config('search_path', var_cur_search_path, false);", got)
        self.assertIn("' SET search_path FROM CURRENT'", got)
        self.assertNotIn("' SET search_path = ' || var_cur_search_path", got)

    def test_it_reads_postgis_schema_from_the_extension_record(self):
        got = self.qualify(
            "  SELECT n.nspname\n"
            "\tINTO nsp FROM pg_catalog.pg_proc p, pg_catalog.pg_namespace n\n"
            "  WHERE p.proname = 'postgis_lib_version'\n"
            "  AND p.pronamespace = n.oid;\n"
            "\tIF nsp != pg_catalog.current_schema() THEN\n")
        self.assertIn("FROM pg_catalog.pg_extension e, pg_catalog.pg_namespace n", got)
        self.assertIn("WHERE e.extname OPERATOR(pg_catalog.=) 'postgis'", got)
        self.assertIn("IF nsp OPERATOR(pg_catalog.<>) pg_catalog.current_schema() THEN", got)
        self.assertNotIn("FROM pg_catalog.pg_proc p", got)

    def test_it_names_fuzzystrmatch_for_the_soundex_indexes(self):
        got = self.qualify("CREATE INDEX place_lookup_name_idx ON place_lookup (  soundex(name) );\n")
        self.assertIn(
            "EXECUTE pg_catalog.format('CREATE INDEX place_lookup_name_idx "
            "ON place_lookup ( %I.soundex(name) )'", got)
        self.assertIn("e.extname OPERATOR(pg_catalog.=) 'fuzzystrmatch'", got)
        self.assertNotRegex(got, r"(?m)^CREATE INDEX place_lookup_name_idx")

    def test_it_names_postgis_for_the_census_geometry_checks(self):
        got = self.qualify(
            "CREATE FUNCTION create_census_base_tables()\n"
            "\tRETURNS text AS\n$$\nDECLARE var_temp text;\nBEGIN\n"
            "var_temp := tiger.SetSearchPathForInstall('tiger');\n"
            "\tCREATE TABLE tiger.tract\n\t(\n\t  the_geom geometry(MULTIPOLYGON),\n"
            "\t  CONSTRAINT enforce_dims_geom CHECK (st_ndims(the_geom) = 2),\n"
            "\t  CONSTRAINT enforce_geotype_geom CHECK (geometrytype(the_geom) = 'MULTIPOLYGON'::text OR the_geom IS NULL),\n"
            "\t  CONSTRAINT enforce_srid_geom CHECK (st_srid(the_geom) = 4269)\n\t);\n"
            "END\n$$ language 'plpgsql';\n")
        self.assertIn("DECLARE var_temp text; var_pgis text;", got)
        self.assertIn("var_pgis := (SELECT n.nspname FROM pg_catalog.pg_extension e", got)
        self.assertIn("EXECUTE pg_catalog.format($bexddl$CREATE TABLE tiger.tract", got)
        self.assertIn("CHECK (%1$I.st_ndims(the_geom) = 2)", got)
        self.assertIn("%1$I.geometrytype(the_geom)", got)
        self.assertIn("CHECK (%1$I.st_srid(the_geom) = 4269)", got)
        self.assertIn("$bexddl$, var_pgis);", got)
        self.assertNotIn("CHECK (st_ndims(the_geom)", got)

    def test_it_leaves_string_literals_and_comments_alone(self):
        # Shell text the loader emits, dynamic SQL a function runs later as the
        # caller, and comments are data: a rewrite there would corrupt them or
        # reach code that never runs as the superuser.
        for line in (
            "SELECT 'for /r %%z in (*.zip) do echo lower(x)' AS shell;\n",
            "SELECT 'run ''SELECT k IN (''''a'''',''''b'''')'' later' AS dyn;\n",
            "DELETE FROM t WHERE x = 1; -- oid = 5 and lower(y) in a comment\n",
        ):
            self.assertEqual(self.qualify(line), line)

    def test_it_qualifies_a_body_the_script_calls_but_not_its_strings(self):
        # A function the script defines and then calls runs as the superuser, so
        # its code is qualified; the dynamic SQL it builds as a string is not.
        body = (
            "CREATE FUNCTION f() RETURNS void LANGUAGE plpgsql AS $$ BEGIN\n"
            "  PERFORM 1 WHERE relkind = 'r'::char;\n"
            "  EXECUTE 'SELECT proname = current_user';\n"
            "END $$;\n")
        got = self.qualify(body)
        self.assertIn("relkind OPERATOR(pg_catalog.=) 'r'::char", got)
        self.assertIn("EXECUTE 'SELECT proname = current_user'", got)

    def test_the_rewrite_is_idempotent(self):
        sql = ("SELECT 1 WHERE proname = 'x' AND oid = 5;\n"
               "DELETE FROM p WHERE os IN ('sh', 'windows');\n"
               "CREATE INDEX i ON t (lower(name));\n")
        once = self.qualify(sql)
        self.assertEqual(self.qualify(once), once)

    def test_the_pin_covers_every_major_and_matches_the_matrix_versions(self):
        pin = (ROOT / "postgis-qualify.pin").read_text()
        packages, shas = {}, {}
        for line in pin.splitlines():
            line = line.split("#", 1)[0].split()
            if len(line) == 4 and line[1] == "package":
                packages[(line[0], line[2])] = line[3]
            elif len(line) == 4 and line[1] == "sha256":
                shas.setdefault(line[0], 0)
                shas[line[0]] += 1
        for major, recipe in json.loads((ROOT / "matrix.json").read_text()).items():
            with self.subTest(major=major):
                pinned = 0
                for token in recipe["packages"].split():
                    if token.startswith("postgis") and "=" in token:
                        name, version = token.split("=", 1)
                        key = (major, "postgresql-%s-%s" % (major, name))
                        self.assertEqual(packages.get(key), version, key)
                        pinned += 1
                self.assertGreater(pinned, 0, "a major with no pinned PostGIS package")
                # Every pinned major rewrites at least one script.
                self.assertGreater(shas.get(major, 0), 0, major)

    def test_the_image_runs_the_rewrite_before_the_chunking_on_the_pinned_scripts(self):
        dockerfile = (ROOT / "Dockerfile").read_text()
        self.assertIn("--mount=type=bind,source=postgis-qualify.pl,target=/mnt/postgis-qualify.pl", dockerfile)
        self.assertIn("--mount=type=bind,source=postgis-qualify.pin,target=/mnt/postgis-qualify.pin", dockerfile)
        qualify = dockerfile.index('perl /mnt/postgis-qualify.pl /mnt/postgis-qualify.pin')
        chunk = dockerfile.index('awk -f /mnt/postgis-srs-chunks.awk "$script"')
        # The rewrite must see the scripts exactly as the pin hashes them, which
        # the chunking below would change.
        self.assertLess(qualify, chunk)


if __name__ == "__main__":
    unittest.main()
