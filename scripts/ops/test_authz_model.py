"""Tests for scripts/ops/authz-model.sh's port-forward (w22/m1233).

The script forwarded the fixed local port 38080 and sent OpenFGA's preshared
key there in its first readiness probe, so a process already listening on
38080 got the key; under DRY_RUN=1 the run then exited 0. These tests run the
real script with a stub kubectl on PATH: one whose forward is up, as kubectl
reports it, in front of a fake OpenFGA, and one that fails while a decoy
listens on the old port.
"""

import json
import os
import shutil
import subprocess
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
SCRIPT = ROOT / "scripts" / "ops" / "authz-model.sh"
KEY = "test-only-preshared-key"
OLD_PORT = 38080

# kubectl: a forward that reports the fake's port as kubectl does and runs
# until stopped (its pid in $STUB_PIDS), or, with STUB_FAIL set, one that fails.
STUB_KUBECTL = """#!/usr/bin/env bash
printf '%s\\n' "$*" >> "$STUB_ARGV"
case " $* " in
  *" port-forward "*)
    if [ -n "${STUB_FAIL:-}" ]; then
      echo 'error: unable to forward port because pod is not running' >&2
      exit 1
    fi
    echo "$$" >> "$STUB_PIDS"
    echo "Forwarding from 127.0.0.1:$FAKE_PORT -> 8080"
    exec sleep 600
    ;;
esac
exit 1
"""

# curl: the real one, with its arguments recorded.
STUB_CURL = """#!/usr/bin/env bash
printf '%s\\n' "$@" >> "$STUB_CURL_ARGV"
exec "$REAL_CURL" "$@"
"""


class Recorder:
    """An HTTP listener that records each request's method, path and
    Authorization header. As OpenFGA it answers the calls the script makes;
    as a decoy it answers 200 to everything, as any listener would."""

    def __init__(self, port=0, openfga=False):
        self.requests = []
        rec = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *args):
                pass

            def handle_any(self):
                length = int(self.headers.get("Content-Length") or 0)
                if length:
                    self.rfile.read(length)
                rec.requests.append((self.command, self.path, self.headers.get("Authorization")))
                body = rec.answer(self.command, self.path) if openfga else {}
                data = json.dumps(body).encode()
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            do_GET = do_POST = do_PUT = do_DELETE = handle_any

        self.server = ThreadingHTTPServer(("127.0.0.1", port), Handler)
        self.port = self.server.server_address[1]
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    @staticmethod
    def answer(method, path):
        if path.startswith("/stores?"):
            return {"stores": [{"id": "store-1", "name": "bex"}]}
        if path.startswith("/stores/store-1/authorization-models?"):
            return {"authorization_models": []}
        if path == "/stores/store-1/authorization-models":
            return {"authorization_model_id": "model-1"}
        return {}

    def close(self):
        self.server.shutdown()
        self.server.server_close()


class AuthzModelPortForwardTest(unittest.TestCase):
    def setUp(self):
        self.tmp = Path(tempfile.mkdtemp())
        self.addCleanup(shutil.rmtree, self.tmp)
        (self.tmp / "bin").mkdir()
        for name, stub in (("kubectl", STUB_KUBECTL), ("curl", STUB_CURL)):
            (self.tmp / "bin" / name).write_text(stub)
            (self.tmp / "bin" / name).chmod(0o755)
        self.argv = self.tmp / "argv"
        self.curl_argv = self.tmp / "curl-argv"
        self.pids = self.tmp / "pids"
        self.argv.write_text("")
        self.pids.write_text("")
        self.addCleanup(self.stop_stubs)

    def stop_stubs(self):
        for pid in self.pids.read_text().split():
            try:
                os.kill(int(pid), 15)
            except ProcessLookupError:
                pass

    def stubs_running(self):
        running = []
        for pid in self.pids.read_text().split():
            try:
                os.kill(int(pid), 0)
                running.append(pid)
            except ProcessLookupError:
                pass
        return running

    def run_script(self, fake_port=0, **extra):
        env = {
            "PATH": f"{self.tmp / 'bin'}:{os.environ['PATH']}",
            "HOME": os.environ.get("HOME", "/tmp"),
            "TMPDIR": str(self.tmp),
            "STUB_ARGV": str(self.argv),
            "STUB_PIDS": str(self.pids),
            "STUB_CURL_ARGV": str(self.curl_argv),
            "REAL_CURL": shutil.which("curl"),
            "FAKE_PORT": str(fake_port),
            # A stub that breaks fails the run in seconds, not port-forward.sh's 90.
            "PF_TIMEOUT": "10",
            # Set, so the script never reads a checkout's .env.
            "OPENFGA_PRESHARED_KEY": KEY,
            **extra,
        }
        return subprocess.run(["bash", str(SCRIPT)], env=env, capture_output=True, text=True, timeout=120)

    def decoy(self):
        try:
            decoy = Recorder(port=OLD_PORT)
        except OSError as err:
            self.skipTest(f"127.0.0.1:{OLD_PORT} is taken on this host: {err}")
        self.addCleanup(decoy.close)
        return decoy

    def test_the_key_goes_to_the_forward_kubectl_reported(self):
        fake = Recorder(openfga=True)
        self.addCleanup(fake.close)
        result = self.run_script(fake.port)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("port-forward --address 127.0.0.1 service/openfga :8080", self.argv.read_text())
        self.assertIn("applied model model-1", result.stdout)
        keyed = [r for r in fake.requests if r[2] == f"Bearer {KEY}"]
        self.assertTrue(keyed, fake.requests)
        self.assertIn("/stores/store-1/authorization-models", self.curl_argv.read_text())
        self.assertNotIn(KEY, self.curl_argv.read_text())
        self.assertEqual(self.stubs_running(), [], "the forward outlived the script")

    def test_the_readiness_probe_carries_no_key(self):
        fake = Recorder(openfga=True)
        self.addCleanup(fake.close)
        self.assertEqual(self.run_script(fake.port, DRY_RUN="1").returncode, 0)
        self.assertTrue(fake.requests, "no readiness probe reached the forward")
        self.assertEqual([r for r in fake.requests if r[2]], [])

    def test_a_failed_forward_ends_the_run_and_sends_nothing_to_the_old_port(self):
        decoy = self.decoy()
        for extra in ({}, {"DRY_RUN": "1"}):
            with self.subTest(**extra):
                result = self.run_script(STUB_FAIL="1", **extra)
                self.assertNotEqual(result.returncode, 0, result.stdout)
                self.assertIn("unable to forward port", result.stderr)
                self.assertEqual(decoy.requests, [])


if __name__ == "__main__":
    unittest.main()
