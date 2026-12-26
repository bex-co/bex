"""What scripts/ops/bao-k8s-auth.sh writes to OpenBao, and that a refused write fails it."""

import http.server
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import threading
import unittest

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts/ops/bao-k8s-auth.sh"
ROLE, POLICY = "auth/kubernetes/role/", "sys/policies/acl/"


class FakeOpenBao(http.server.ThreadingHTTPServer):
    """Records every write, and answers 403 to a write of `refuse`."""

    def __init__(self, refuse=""):
        super().__init__(("127.0.0.1", 0), Handler)
        self.refuse, self.writes = refuse, {}
        threading.Thread(target=self.serve_forever, daemon=True).start()


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.answer(200, {"sealed": False, "kubernetes/": {}})

    def do_POST(self):
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        path = self.path.removeprefix("/v1/")
        if path == self.server.refuse:
            return self.answer(403, {"errors": ["permission denied"]})
        self.server.writes[path] = body
        return self.answer(200, {})

    do_PUT = do_POST

    def answer(self, status, body):
        data = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *_):
        pass


def run_script(refuse=""):
    """Runs the script against a fake OpenBao; returns the process and the writes."""
    with tempfile.TemporaryDirectory() as tools, FakeOpenBao(refuse) as bao:
        yq = Path(tools) / "yq"  # the two filters the script uses read the same in jq
        yq.write_text('#!/bin/sh\nexec jq "$1"\n')
        yq.chmod(0o755)
        proc = subprocess.run(
            ["bash", str(SCRIPT)],
            env={"PATH": f"{tools}:{os.environ['PATH']}", "BAO_ROOT_TOKEN": "test",
                 "BAO_ADDR": f"http://127.0.0.1:{bao.server_address[1]}"},
            capture_output=True, text=True, timeout=60, check=False,
        )
        bao.shutdown()
        return proc, bao.writes


def words(text):
    """A policy's text on one line, so the two ways of writing it compare equal."""
    return " ".join(text.replace(",", ", ").split())


def production():
    """Production's roles, {name: (ServiceAccounts, namespace, policies)}, and policies, {name: text}."""
    proc, writes = run_script()
    assert proc.returncode == 0, proc.stderr
    roles = {
        path.removeprefix(ROLE): (body["bound_service_account_names"], body["bound_service_account_namespaces"], body["token_policies"])
        for path, body in writes.items() if path.startswith(ROLE)
    }
    return roles, {path.removeprefix(POLICY): words(body["policy"]) for path, body in writes.items() if path.startswith(POLICY)}


def dev_env():
    """The same two maps, as scripts/dev-env.sh seeds a dev OpenBao."""
    seed = re.search(r"(?ms)^agent_seed_openbao\(\) \{\n.*?^\}\n\n", (ROOT / "scripts/dev-env.sh").read_text()).group()
    with tempfile.TemporaryDirectory() as tmp:
        calls = Path(tmp) / "calls"
        subprocess.run(
            ["bash", "-euc", f'agent_bao() {{ jq -cn \'$ARGS.positional\' --args -- "$@" >>"$CALLS"; }}\n{seed}agent_seed_openbao'],
            env={**os.environ, "CALLS": str(calls)}, check=True, timeout=60,
        )
        argvs = [json.loads(line) for line in calls.read_text().splitlines()]
    roles, policies = {}, {}
    for argv in argvs:
        if argv[:2] == ["bao", "write"] and argv[2].startswith(ROLE):
            field = dict(arg.split("=", 1) for arg in argv[3:])
            roles[argv[2].removeprefix(ROLE)] = (field["bound_service_account_names"], field["bound_service_account_namespaces"], field["policies"])
        elif policy := re.fullmatch(r"(?s)bao policy write (\S+) - <<EOF\n(.*)\nEOF", argv[-1]):
            policies[policy[1]] = words(policy[2])
    return roles, policies


class BaoK8sAuthTest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.roles, cls.policies = production()

    def test_only_bex_api_reads_and_writes_every_secret(self):
        holders = {name: role for name, role in self.roles.items() if "tenants-rw" in role[2]}
        self.assertEqual(holders, {"bex-api": ("bex-api", "bex-system", "tenants-rw")})

    def test_the_s3_gateway_role_reads_access_key_secrets_only(self):
        self.assertEqual(self.roles["bex-s3gw"], ("bex-s3gw", "bex-system", "object-storage-keys-read"))
        self.assertEqual(self.policies["object-storage-keys-read"], 'path "tenants/data/+/object-storage/keys/+" { capabilities = ["read"] }')

    def test_a_dev_env_binds_the_components_as_production_does(self):
        # A dev OpenBao is in memory: nothing backs it up, so it has no snapshot role.
        roles = {name: role for name, role in self.roles.items() if name != "bao-snapshot"}
        policies = {name: policy for name, policy in self.policies.items() if name != "snapshot"}
        self.assertEqual(dev_env(), (roles, policies))

    def test_a_write_openbao_refuses_fails_the_run(self):
        for path in (POLICY + "object-storage-keys-read", ROLE + "bex-s3gw"):
            with self.subTest(path):
                proc, writes = run_script(refuse=path)
                self.assertNotEqual(proc.returncode, 0, proc.stdout)
                self.assertNotIn(path, writes)
                self.assertNotRegex(proc.stdout, rf"wrote \w+ {path.rsplit('/', 1)[1]}\b")


if __name__ == "__main__":
    unittest.main()
