"""Tests for scripts/ops/auth-bootstrap-client.sh's agent clients (w4/m743).

Render's MCP server has no registration: Claude Code, Codex, Cursor and Pi sign
in with the fixed public client ids `claude`, `codex`, `cursor` and `pi`. The
script seeds the same ids into Hydra with the redirect URIs Render accepts, so
each Render command works with bex's URL, and bex's own ids `vscode` and `zed`
with the redirect URIs those clients send (w4/m629). These tests run the real script
against an in-process fake of Hydra's admin client API and pin what it stores:
a changed redirect URI, audience, consent flag or Codex callback id would break
a client's sign-in on production, and each one fails a test here.

SecretsStayOffArgvTest runs it with a stub kubectl and a curl that records its
argv, on the default path (a port-forward) and with HYDRA_ADMIN_URL: each
client secret reaches Hydra in a request body on stdin, never in any argv.

PortForwardTest holds the default path to the forward kubectl reported
(w22/m1233): the script used to forward the fixed port 34445, so a process
already listening there was sent every client secret.
"""

import base64
import hashlib
import json
import os
import re
import shutil
import subprocess
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "ops" / "auth-bootstrap-client.sh"
PRODUCTION_RESOURCE = "https://api.bex.co/mcp"
AGENT_IDS = ("claude", "codex", "cursor", "pi", "vscode", "zed")
AGENT_SCOPE = {"openid", "offline_access", "offline", "bex.read", "bex.write", "bex.sensitive", "bex.cloud_agents"}


def codex_callback_id(url):
    """Codex's callback path id: base64url(sha256(MCP URL)[:9]) (rmcp-client/src/oauth_callback.rs)."""
    return base64.urlsafe_b64encode(hashlib.sha256(url.encode()).digest()[:9]).decode().rstrip("=")


def expected_redirects(resource):
    mcp, cloud = codex_callback_id(resource), codex_callback_id(resource + "/cloud-agents")
    return {
        "claude": ["http://localhost/callback", "http://127.0.0.1/callback", "https://claude.ai/api/mcp/auth_callback"],
        "codex": [
            f"http://127.0.0.1/callback/{mcp}",
            f"http://localhost/callback/{mcp}",
            f"http://127.0.0.1/callback/{cloud}",
            f"http://localhost/callback/{cloud}",
            "https://chatgpt.com/connector_platform_oauth_redirect",
        ],
        "cursor": [
            "http://localhost:8787/callback",
            "https://www.cursor.com/agents/mcp/oauth/callback",
            "cursor://anysphere.cursor-mcp/oauth/callback",
        ],
        "pi": ["http://127.0.0.1/callback", "http://localhost/callback"],
        "vscode": ["http://127.0.0.1/", "https://vscode.dev/redirect"],
        "zed": ["http://127.0.0.1/callback"],
    }


class FakeHydraAdmin:
    """Hydra's admin client API as the script uses it: PUT replaces (404 when
    unknown), POST creates, GET reads back compact JSON with `audience` always
    present and no secret, which it keeps in `secrets`. `drop_audience_for`
    stores those clients without their audience, as Hydra would an ignored,
    misspelled key."""

    def __init__(self, drop_audience_for=(), port=0):
        self.clients = {}
        self.secrets = {}
        self.writes = []
        self.requests = []
        self.drop_audience_for = set(drop_audience_for)
        fake = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def parse_request(self):
                ok = super().parse_request()
                if ok:
                    fake.requests.append((self.command, self.path))
                return ok

            def reply(self, code, obj=None):
                data = json.dumps(obj, separators=(",", ":")).encode() if obj is not None else b""
                self.send_response(code)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def body(self):
                return json.loads(self.rfile.read(int(self.headers.get("Content-Length") or 0)))

            def store(self, client):
                if client["client_id"] in fake.drop_audience_for:
                    client.pop("audience", None)
                client.setdefault("audience", [])
                if "client_secret" in client:
                    fake.secrets[client["client_id"]] = client.pop("client_secret")
                fake.clients[client["client_id"]] = client

            def do_PUT(self):
                cid = self.path.rsplit("/", 1)[-1]
                client = self.body()
                if cid not in fake.clients:
                    return self.reply(404, {"error": "Unable to locate the resource"})
                fake.writes.append(("PUT", cid))
                self.store(client)
                self.reply(200, fake.clients[cid])

            def do_POST(self):
                client = self.body()
                fake.writes.append(("POST", client["client_id"]))
                self.store(client)
                self.reply(201, fake.clients[client["client_id"]])

            def do_GET(self):
                if self.path == "/health/ready":
                    return self.reply(200, {"status": "ok"})
                cid = self.path.rsplit("/", 1)[-1]
                if cid in fake.clients:
                    return self.reply(200, fake.clients[cid])
                self.reply(404, {"error": "Unable to locate the resource"})

        self.server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class AuthBootstrapAgentClientsTest(unittest.TestCase):
    def fake(self, **kwargs):
        fake = FakeHydraAdmin(**kwargs)
        self.addCleanup(fake.close)
        return fake

    def run_script(self, fake, resource=None):
        env = {
            "PATH": os.environ["PATH"],
            "HOME": os.environ.get("HOME", "/tmp"),
            "HYDRA_ADMIN_URL": fake.url,
            # Every secret is set, so the script never reads a checkout's .env.
            "BEX_BOOTSTRAP_CLIENT_SECRET": "test-only-bootstrap-secret",
            "BEX_OBS_OAUTH_CLIENT_SECRET": "test-only-obs-secret",
            "BEX_OPENSTATUS_OAUTH_CLIENT_SECRET": "test-only-openstatus-secret",
        }
        if resource is not None:
            env["BEX_OAUTH_RESOURCE"] = resource
        return subprocess.run(["bash", str(SCRIPT)], env=env, capture_output=True, text=True, timeout=120)

    def test_each_agent_client_is_a_consented_public_client_with_its_redirects(self):
        fake = self.fake()
        result = self.run_script(fake, PRODUCTION_RESOURCE)
        self.assertEqual(result.returncode, 0, result.stderr)
        redirects = expected_redirects(PRODUCTION_RESOURCE)
        for cid in AGENT_IDS:
            with self.subTest(client=cid):
                c = fake.clients[cid]
                self.assertEqual(c["redirect_uris"], redirects[cid])
                # Hydra re-checks the granted audience at refresh: without it
                # the first refresh fails.
                self.assertEqual(c["audience"], [PRODUCTION_RESOURCE])
                self.assertEqual(c["token_endpoint_auth_method"], "none")
                self.assertNotIn("client_secret", c)
                # Render shows its approval page, so bex shows the consent page.
                self.assertIs(c["skip_consent"], False)
                self.assertEqual(c["grant_types"], ["authorization_code", "refresh_token"])
                self.assertEqual(c["response_types"], ["code"])
                self.assertEqual(set(c["scope"].split()), AGENT_SCOPE)

    def test_codex_callback_ids_are_codexs_for_production(self):
        # The ids Codex 0.163.0 sends for https://api.bex.co/mcp and its
        # /cloud-agents path (measured 2026-12-01, and stored on production).
        self.assertEqual(codex_callback_id(PRODUCTION_RESOURCE), "zJSSW76bI-Vn")
        self.assertEqual(codex_callback_id(PRODUCTION_RESOURCE + "/cloud-agents"), "FsmOuZVSGErV")
        fake = self.fake()
        self.assertEqual(self.run_script(fake).returncode, 0)  # no BEX_OAUTH_RESOURCE: production's
        self.assertIn("http://127.0.0.1/callback/zJSSW76bI-Vn", fake.clients["codex"]["redirect_uris"])
        self.assertIn("http://localhost/callback/FsmOuZVSGErV", fake.clients["codex"]["redirect_uris"])
        self.assertEqual(fake.clients["claude"]["audience"], [PRODUCTION_RESOURCE])

    def test_another_environment_gets_its_own_audience_and_codex_ids(self):
        resource = "https://api.dev-3.bex.test/mcp"
        fake = self.fake()
        result = self.run_script(fake, resource)
        self.assertEqual(result.returncode, 0, result.stderr)
        for cid in AGENT_IDS:
            with self.subTest(client=cid):
                self.assertEqual(fake.clients[cid]["audience"], [resource])
                self.assertEqual(fake.clients[cid]["redirect_uris"], expected_redirects(resource)[cid])
        self.assertNotIn("http://127.0.0.1/callback/zJSSW76bI-Vn", fake.clients["codex"]["redirect_uris"])

    def test_a_second_run_updates_in_place_and_changes_nothing(self):
        fake = self.fake()
        self.assertEqual(self.run_script(fake, PRODUCTION_RESOURCE).returncode, 0)
        first = json.loads(json.dumps(fake.clients))
        fake.writes.clear()
        result = self.run_script(fake, PRODUCTION_RESOURCE)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(fake.clients, first)
        for cid in AGENT_IDS:
            self.assertIn(("PUT", cid), fake.writes)
            self.assertNotIn(("POST", cid), fake.writes)
            self.assertIn(f"updated OAuth2 client {cid}", result.stdout)

    def test_an_audience_hydra_did_not_store_fails_the_run(self):
        fake = self.fake(drop_audience_for={"cursor"})
        result = self.run_script(fake, PRODUCTION_RESOURCE)
        self.assertNotEqual(result.returncode, 0)
        self.assertIn("cursor audience is not exactly", result.stderr)

    def registry(self, path, name):
        """The client ids the env `name` lists in the Deployment at `path`."""
        m = re.search(r"- name: " + name + r"\s*\n\s*value:\s*\"?([^\"\n]*)\"?", path.read_text())
        self.assertIsNotNone(m, f"{name} not found in {path}")
        return {v.strip() for v in m.group(1).split(",") if v.strip()}

    def test_the_consent_page_knows_bexs_own_apps(self):
        # The page shows the registered name, and says that an app the
        # dashboard's registry does not list is not bex's.
        fake = self.fake()
        self.assertEqual(self.run_script(fake).returncode, 0)
        names = {cid: fake.clients[cid]["client_name"] for cid in ("bex-mobile", "bex-desktop")}
        self.assertEqual(names, {"bex-mobile": "bex mobile", "bex-desktop": "bex Desktop"})
        listed = self.registry(ROOT / "dashboard/deploy/deployment.yaml", "OAUTH_PLATFORM_CLIENTS")
        self.assertLessEqual(set(names), listed)

    def test_no_agent_client_is_a_platform_or_trusted_client(self):
        # The w1/m67 F1 empty-audience exemption and the consent skip reach
        # only the operator's registries; the agents' ids are in neither.
        sources = {
            ROOT / "lego/operator/config/api/deployment.yaml": ("BEX_OAUTH_PLATFORM_CLIENTS",),
            ROOT / "dashboard/deploy/deployment.yaml": ("OAUTH_PLATFORM_CLIENTS", "OAUTH_TRUSTED_CLIENTS"),
        }
        for path, names in sources.items():
            for name in names:
                with self.subTest(env=name, file=path.name):
                    listed = self.registry(path, name)
                    self.assertFalse(listed & set(AGENT_IDS), f"{name} lists {listed & set(AGENT_IDS)}")


# kubectl: a Running Hydra pod to find, and a port-forward that is up at once,
# in front of the fake, as kubectl reports one; it runs until stopped, its pid
# in $STUB_PIDS. With STUB_PF_FAIL set, the forward fails instead.
STUB_KUBECTL = """#!/usr/bin/env bash
printf 'kubectl %s\\n' "$*" >> "$STUB_ARGV"
case " $* " in
  *" get pod "*) echo hydra-0 ;;
  *" port-forward "*)
    if [ -n "${STUB_PF_FAIL:-}" ]; then
      echo 'error: unable to forward port because pod is not running' >&2
      exit 1
    fi
    echo "$$" >> "$STUB_PIDS"
    echo "Forwarding from 127.0.0.1:${FAKE_HYDRA_URL##*:} -> 4445"
    exec sleep 600
    ;;
esac
exit 0
"""
# curl: record the argv, then run the real curl.
STUB_CURL = """#!/usr/bin/env bash
printf 'curl %s\\n' "$*" >> "$STUB_ARGV"
exec "$REAL_CURL" "$@"
"""


def stub_bin(test):
    """A temp dir with the stub kubectl and curl in bin/, its argv log and its
    forwards' pid file, every forward stopped at the test's end."""
    tmp = Path(tempfile.mkdtemp())
    test.addCleanup(shutil.rmtree, tmp)
    (tmp / "bin").mkdir()
    for name, text in (("kubectl", STUB_KUBECTL), ("curl", STUB_CURL)):
        (tmp / "bin" / name).write_text(text)
        (tmp / "bin" / name).chmod(0o755)
    (tmp / "argv").write_text("")
    (tmp / "pids").write_text("")

    test.addCleanup(stop_stubs, tmp)
    return tmp


def stop_stubs(tmp):
    for pid in running_stubs(tmp):
        try:
            os.kill(int(pid), 15)
        except ProcessLookupError:
            pass


def running_stubs(tmp):
    """The stub forwards still running."""
    running = []
    for pid in (tmp / "pids").read_text().split():
        try:
            os.kill(int(pid), 0)
            running.append(pid)
        except ProcessLookupError:
            pass
    return running


def stub_env(tmp, fake_url, secrets):
    return {
        "PATH": f"{tmp / 'bin'}:{os.environ['PATH']}",
        "HOME": os.environ.get("HOME", "/tmp"),
        "TMPDIR": str(tmp),
        "STUB_ARGV": str(tmp / "argv"),
        "STUB_PIDS": str(tmp / "pids"),
        "FAKE_HYDRA_URL": fake_url,
        "REAL_CURL": shutil.which("curl"),
        # A stub that breaks fails the run in seconds, not port-forward.sh's 90.
        "PF_TIMEOUT": "10",
        # Every secret is set, so the script never reads a checkout's .env.
        "BEX_BOOTSTRAP_CLIENT_SECRET": secrets["bex-bootstrap"],
        "BEX_OBS_OAUTH_CLIENT_SECRET": secrets["bex-obs"],
        "BEX_OPENSTATUS_OAUTH_CLIENT_SECRET": secrets["bex-openstatus"],
    }


class SecretsStayOffArgvTest(unittest.TestCase):
    SECRETS = {
        # A quote and a backslash must survive the JSON body.
        "bex-bootstrap": 'test-only-bootstrap-"secret\\-0123456789',
        "bex-obs": "test-only-obs-secret",
        "bex-openstatus": "test-only-openstatus-secret",
    }

    def run_stubbed(self, with_admin_url=False):
        fake = FakeHydraAdmin()
        self.addCleanup(fake.close)
        tmp = stub_bin(self)
        env = stub_env(tmp, fake.url, self.SECRETS)
        if with_admin_url:
            env["HYDRA_ADMIN_URL"] = fake.url
        result = subprocess.run(["bash", str(SCRIPT)], env=env, capture_output=True, text=True, timeout=120)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(running_stubs(tmp), [], "a port-forward outlived the script")
        return fake, (tmp / "argv").read_text(), result.stdout + result.stderr

    def assert_secrets_only_in_bodies(self, fake, argv, output):
        for cid, secret in self.SECRETS.items():
            with self.subTest(client=cid):
                self.assertNotIn(secret, argv)
                self.assertNotIn(secret, output)
        self.assertEqual(fake.secrets, self.SECRETS)

    def test_the_default_path_reaches_hydra_through_a_port_forward(self):
        fake, argv, output = self.run_stubbed()
        self.assert_secrets_only_in_bodies(fake, argv, output)
        self.assertIn(" port-forward --address 127.0.0.1 service/hydra-admin :4445\n", argv)
        self.assertNotIn(" exec ", argv)

    def test_hydra_admin_url_needs_no_kubectl(self):
        fake, argv, output = self.run_stubbed(with_admin_url=True)
        self.assert_secrets_only_in_bodies(fake, argv, output)
        self.assertNotIn("kubectl ", argv)


class PortForwardTest(unittest.TestCase):
    """A forward that fails ends the run before any client secret is sent."""

    SECRETS = SecretsStayOffArgvTest.SECRETS
    OLD_PORT = 34445

    def test_a_failed_forward_ends_the_run_and_sends_nothing_to_the_old_port(self):
        try:
            decoy = FakeHydraAdmin(port=self.OLD_PORT)
        except OSError as err:
            self.skipTest(f"127.0.0.1:{self.OLD_PORT} is taken on this host: {err}")
        self.addCleanup(decoy.close)
        tmp = stub_bin(self)
        env = {**stub_env(tmp, decoy.url, self.SECRETS), "STUB_PF_FAIL": "1"}
        result = subprocess.run(["bash", str(SCRIPT)], env=env, capture_output=True, text=True, timeout=300)
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("unable to forward port", result.stderr)
        self.assertEqual(decoy.requests, [])
        self.assertEqual(decoy.secrets, {})


if __name__ == "__main__":
    unittest.main()
