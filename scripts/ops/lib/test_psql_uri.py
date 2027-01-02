"""Tests for scripts/ops/lib/psql_uri.py and the two scripts that run psql
through it. A stub psql records its arguments and PGPASSWORD; nothing here opens
a database."""

import importlib.util
import json
import os
import shutil
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
SCRIPT = ROOT / "scripts" / "ops" / "lib" / "psql_uri.py"
SPEC = importlib.util.spec_from_file_location("psql_uri", SCRIPT)
PSQL_URI = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(PSQL_URI)

STUB_PSQL = """#!/usr/bin/env python3
import json, os, sys
with open(os.environ["RECORD"], "a") as record:
    record.write(json.dumps([sys.argv[1:], os.environ.get("PGPASSWORD"), sys.stdin.read()]) + "\\n")
print(0)
sys.exit(int(os.environ.get("STUB_EXIT", "0")))
"""
URI = "postgres://admin:p%40x@db.example.invalid:5433/bex?sslmode=require"
URI_WITHOUT_PASSWORD = "postgres://admin@db.example.invalid:5433/bex?sslmode=require"


class SplitPasswordTest(unittest.TestCase):
    def test_the_password_leaves_the_uri_and_is_decoded(self):
        for uri, want in {
            URI: (URI_WITHOUT_PASSWORD, "p@x"),
            "postgresql://u:p+q%2F@h/d": ("postgresql://u@h/d", "p+q/"),
            "postgres://u:a:b@h/d": ("postgres://u@h/d", "a:b"),
            "postgres://:p@h/d": ("postgres://@h/d", "p"),
            "postgres://u:p@h1:1,h2:2/d": ("postgres://u@h1:1,h2:2/d", "p"),
            # libpq takes a password parameter too, and lets it win.
            "postgres://u@h/d?sslmode=require&password=p%40x&a=b": ("postgres://u@h/d?sslmode=require&a=b", "p@x"),
            "postgres://u:first@h/d?password=second": ("postgres://u@h/d", "second"),
        }.items():
            with self.subTest(uri):
                self.assertEqual(PSQL_URI.split_password(uri), want)

    def test_a_uri_without_a_password_is_unchanged(self):
        for uri in ("postgres://u@h/d", "postgres://h/d?sslmode=require", "postgres:///d?host=/tmp",
                    "postgres://h/d@e", "postgres://", "bex"):
            with self.subTest(uri):
                self.assertEqual(PSQL_URI.split_password(uri), (uri, ""))


class RunPsqlTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        self.stub("psql", STUB_PSQL)
        self.record = self.tmp / "record"

    def stub(self, name, text):
        path = self.tmp / "bin" / name
        path.parent.mkdir(exist_ok=True)
        path.write_text(text)
        path.chmod(0o755)

    def run_with_stubs(self, *command, sql=None, **extra):
        env = {
            "PATH": f"{self.tmp / 'bin'}:{os.environ['PATH']}",
            "HOME": os.environ.get("HOME", "/tmp"),
            "RECORD": str(self.record),
            **extra,
        }
        return subprocess.run(command, env=env, input=sql, capture_output=True, text=True, timeout=60)

    def psql_runs(self):
        return [json.loads(line) for line in self.record.read_text().splitlines()]

    def test_psql_gets_the_password_in_its_environment(self):
        result = self.run_with_stubs(sys.executable, str(SCRIPT), "DB_URI", "-qAt", sql="select 1", DB_URI=URI, STUB_EXIT="3")
        self.assertEqual((result.returncode, result.stdout), (3, "0\n"), result.stderr)
        self.assertEqual(self.psql_runs(), [[[URI_WITHOUT_PASSWORD, "-qAt"], "p@x", "select 1"]])

    def test_a_uri_without_a_password_keeps_the_callers_pgpassword(self):
        self.run_with_stubs(sys.executable, str(SCRIPT), "DB_URI", sql="", DB_URI="postgres://u@h/d", PGPASSWORD="mine")
        self.assertEqual(self.psql_runs(), [[["postgres://u@h/d"], "mine", ""]])

    def test_an_unset_variable_is_refused(self):
        result = self.run_with_stubs(sys.executable, str(SCRIPT), "DB_URI", "-qAt", sql="")
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("DB_URI is empty or not exported", result.stderr)
        self.assertFalse(self.record.exists())

    def test_a_password_outside_a_uri_is_refused(self):
        for value in ("host=x password=y", "password = 'y' host=x", "host=x password=postgres://y",
                      "host=x sslpassword=y"):
            with self.subTest(value):
                result = self.run_with_stubs(sys.executable, str(SCRIPT), "DB_URI", sql="", DB_URI=value)
                self.assertNotEqual(result.returncode, 0)
                self.assertIn("DB_URI holds a password but is no postgres:// URI", result.stderr)
                self.assertNotIn(value, result.stderr)
                self.assertFalse(self.record.exists())

    def test_a_connection_string_without_a_password_reaches_psql(self):
        self.run_with_stubs(sys.executable, str(SCRIPT), "DB_URI", sql="", DB_URI="host=x dbname=bex", PGPASSWORD="mine")
        self.assertEqual(self.psql_runs(), [[["host=x dbname=bex"], "mine", ""]])

    def assert_no_password_in_the_arguments(self):
        runs = self.psql_runs()
        self.assertTrue(runs)
        for arguments, password, _ in runs:
            self.assertEqual((arguments[0], password), (URI_WITHOUT_PASSWORD, "p@x"))

    def test_the_gateway_role_script_connects_through_it(self):
        result = self.run_with_stubs("bash", str(ROOT / "scripts/ops/control-plane-db-role.sh"), "ssh-gateway", GRANTS_ONLY="1", BEX_CP_ADMIN_URI=URI)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assert_no_password_in_the_arguments()
        self.assertIn("GRANT SELECT ON agent_session_turns TO bex_ssh_gateway", self.psql_runs()[0][2])

    def test_the_funnel_counters_connect_through_it(self):
        self.stub("kubectl", """#!/usr/bin/env bash\necho '{"items":[]}'\n""")
        self.stub("curl", "#!/usr/bin/env bash\necho '[]'\n")
        result = self.run_with_stubs("bash", str(ROOT / "scripts/funnel-counters.sh"), BEX_CP_DB_URI=URI,
                                     KRATOS_ADMIN_URL="http://kratos.example.invalid")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assert_no_password_in_the_arguments()


if __name__ == "__main__":
    unittest.main()
