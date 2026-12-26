#!/usr/bin/env python3
"""scripts/qa-sign-up-code.sh against a stand-in kubectl.

The script is the one part of a sign-up walk that can reach another person's
data, so what it refuses and what it prints are pinned here.
"""

import os
from pathlib import Path
import subprocess
import tempfile
import unittest

SCRIPT = Path(__file__).with_name("qa-sign-up-code.sh")
ADDRESS = "qa-signup-20261225-0a1b2c3d@bex.co"

# Answers the pod lookup, and each query with the next reply file (the last one
# repeats). Logs every call and the SQL it was given.
KUBECTL = """#!/usr/bin/env bash
echo "$*" >>"$T/calls"
[ ! -e "$T/down" ] || { echo "Unable to connect to the server" >&2; exit 1; }
case "$*" in
  *" get pods "*) echo db-2 ;;
  *" exec -i db-2 "*)
    cat >>"$T/sql"
    n=$(($(cat "$T/n" 2>/dev/null || echo 0) + 1)); echo "$n" >"$T/n"
    while [ "$n" -gt 1 ] && [ ! -e "$T/reply$n" ]; do n=$((n - 1)); done
    cat "$T/reply$n" ;;
  *) echo "unexpected: $*" >&2; exit 1 ;;
esac
"""


class QASignUpCodeTest(unittest.TestCase):
    def setUp(self):
        directory = tempfile.TemporaryDirectory()
        self.addCleanup(directory.cleanup)
        self.tmp = Path(directory.name)
        kubectl = self.tmp / "kubectl"
        kubectl.write_text(KUBECTL)
        kubectl.chmod(0o755)

    def run_script(self, *args, replies=("",), wait=0):
        for n, reply in enumerate(replies, 1):
            (self.tmp / f"reply{n}").write_text(reply)
        env = {**os.environ, "PATH": f"{self.tmp}:{os.environ['PATH']}", "T": str(self.tmp),
               "KUBECONFIG": "/nonexistent", "QA_SIGN_UP_CODE_WAIT": str(wait)}
        return subprocess.run(["bash", str(SCRIPT), *args], env=env, capture_output=True, text=True, timeout=60)

    def calls(self):
        log = self.tmp / "calls"
        return log.read_text() if log.exists() else ""

    def assert_result(self, result, code, stdout):
        self.assertEqual((result.returncode, result.stdout), (code, stdout), result.stderr)

    def test_refuses_any_other_address_before_asking_the_cluster(self):
        for address in (
            "someone@example.com",
            "qa-signup-20261225-0a1b2c3d@example.com",
            "qa-signup-20261225-0a1b2c3d@bex.co.example.com",
            "qa-signup-20261225-0a1b2c3d@bexxco",
            "x" + ADDRESS,
            "x\n" + ADDRESS,
            ADDRESS + "\n",
            ADDRESS + "\nsomeone@example.com",
            ADDRESS + "' OR 'a'='a",
            ADDRESS.upper(),
            "qa-signup-20261225-0A1B2C3D@bex.co",
            "qa-signup-20261225-0a1b2c3@bex.co",
            "qa-signup-20261225-0a1b2c3dd@bex.co",
            "qa-signup-%-%@bex.co",
            "",
        ):
            with self.subTest(address=address):
                self.assert_result(self.run_script(address, replies=("sent sign-up 3 123456 123456\n",)), 2, "")
                self.assertEqual(self.calls(), "")

    def test_refuses_extra_arguments(self):
        for args in ((), (ADDRESS, "someone@example.com"), ("--accounts", ADDRESS)):
            with self.subTest(args=args):
                self.assert_result(self.run_script(*args), 2, "")
                self.assertEqual(self.calls(), "")

    def test_prints_only_the_code_of_a_sent_email(self):
        result = self.run_script(ADDRESS, replies=("sent sign-up 3 123456 123456\n",))
        self.assert_result(result, 0, "123456\n")
        self.assertEqual(result.stderr, "sign-up email: sent after 3 s\n")

    def test_reads_one_address_on_a_replica_that_cannot_write(self):
        self.run_script(ADDRESS, replies=("sent sign-up 3 123456 123456\n",))
        lookup, query = self.calls().splitlines()
        self.assertIn("cnpg.io/cluster=kratos-db,cnpg.io/instanceRole=replica", lookup)
        self.assertIn("default_transaction_read_only=on", query)
        self.assertIn(f"-v address={ADDRESS} ", query)
        self.assertIn("WHERE recipient = :'address'", (self.tmp / "sql").read_text())

    def test_no_email_yet(self):
        result = self.run_script(ADDRESS)
        self.assert_result(result, 3, "")
        self.assertIn("no sign-up or recovery email", result.stderr)

    def test_waits_for_the_courier_to_send(self):
        replies = ("", "queued recovery 0 654321 654321\n", "sent recovery 4 654321 654321\n")
        self.assert_result(self.run_script(ADDRESS, replies=replies, wait=30), 0, "654321\n")

    def test_an_email_with_a_problem_is_a_finding_and_still_gives_its_code(self):
        for reply, code, said in (
            ("queued sign-up 61 123456 123456\n", "123456\n", "it was not sent"),
            ("abandoned sign-up 61 123456 123456\n", "123456\n", "it was not sent"),
            ("sent sign-up 3 123456 -\n", "123456\n", "its subject does not show the text's code"),
            ("sent sign-up 3 123456 654321\n", "123456\n", "its subject does not show the text's code"),
            ("sent sign-up 3 - -\n", "", "its text shows no code"),
        ):
            with self.subTest(reply=reply):
                result = self.run_script(ADDRESS, replies=(reply,))
                self.assert_result(result, 5, code)
                self.assertIn(said, result.stderr)

    def test_no_access_is_not_no_email(self):
        (self.tmp / "down").touch()
        self.assert_result(self.run_script(ADDRESS), 4, "")
        self.assert_result(self.run_script("--accounts"), 4, "")

    def test_accounts_lists_identities_and_workspaces(self):
        account = f"account {ADDRESS} created 2026-12-25T10:00Z\n"
        workspace = "workspace tea-example qa-signup-20261225-0a1b2c3d created 2026-12-25T10:01Z\n"
        self.assert_result(self.run_script("--accounts", replies=(account, workspace)), 0, account + workspace)
        self.assertIn("cnpg.io/cluster=bex-db,cnpg.io/instanceRole=replica", self.calls())

    def test_accounts_says_none(self):
        self.assert_result(self.run_script("--accounts"), 0, "none\n")

    def test_a_workspace_without_an_account_is_still_listed(self):
        workspace = "workspace tea-example qa-signup-20261225-0a1b2c3d created 2026-12-25T10:01Z\n"
        self.assert_result(self.run_script("--accounts", replies=("", workspace)), 0, workspace)


if __name__ == "__main__":
    unittest.main()
