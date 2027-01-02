"""scripts/ops/bao-init.sh against a stub OpenBao: an init never replaces a key
that .env or the environment already has, an initialized store is unsealed as
deploy.yml relies on, and a port-forward that dies is started again.

Each run uses a scratch copy of the scripts, whose .env holds made-up values.
"""

import http.server
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import threading
import time
import unittest

ROOT = Path(__file__).resolve().parents[2]
FILES = ("bao-init.sh", "bao-endpoints.sh", "lib/env-file.sh", "lib/port-forward.sh", "lib/require-bash.sh")
NAMES = ("BAO_UNSEAL_KEY_1", "BAO_UNSEAL_KEY_2", "BAO_UNSEAL_KEY_3", "BAO_ROOT_TOKEN")
MINTED = dict(zip(NAMES, ("new-key-1=", "new-key-2=", "new-key-3=", "new-root")))
OTHER = dict(zip(NAMES, ("other-key-1=", "other-key-2=", "other-key-3=", "other-root")))
BLANK = "".join(f"{name}=\n" for name in NAMES)
INIT = ("PUT", "/v1/sys/init")

# The filters the scripts use read the same in jq.
YQ = """#!/bin/sh
flags=-r
[ "$1" != -e ] || { flags=-re; shift; }
exec jq "$flags" "$1"
"""

# Plays $FAKE's words in turn, one per port-forward, then repeats the last:
# `dies` reports a port nothing listens on and exits at the first try through it,
# `silent` a port that accepts and never answers, `up` the stub's own, and
# `portless` none at all.
KUBECTL = """#!/usr/bin/env bash
case " $* " in *" get pods "*) echo "openbao-1 openbao-0"; exit 0 ;; esac
echo start >>"$STATE/starts"
n="$(wc -l <"$STATE/starts")"
read -ra plays <<<"$FAKE"
play="${plays[$((n - 1))]:-${plays[${#plays[@]} - 1]}}"
case "$play" in
  dies) echo "Forwarding from 127.0.0.1:1 -> 8200"; sleep 1; echo "error: lost connection to pod" >&2; exit 1 ;;
  silent) echo "Forwarding from 127.0.0.1:$SILENT_PORT -> 8200" ;;
  up) echo "Forwarding from 127.0.0.1:$BAO_PORT -> 8200" ;;
esac
exec sleep 600
"""


class FakeOpenBao(http.server.ThreadingHTTPServer):
    """One member: records each request, and keeps its seal state and mounts."""

    def __init__(self, keys=None):
        super().__init__(("127.0.0.1", 0), Handler)
        self.keys, self.shares, self.mounts, self.requests = keys, [], {}, []
        self.sealed = True
        threading.Thread(target=self.serve_forever, args=(0.02,), daemon=True).start()


class Handler(http.server.BaseHTTPRequestHandler):
    def handle_request(self):
        bao = self.server
        body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))) or "{}")
        bao.requests.append((self.command, self.path))
        match self.command, self.path:
            case "GET", "/v1/sys/seal-status":
                return self.answer(200, {"initialized": bao.keys is not None, "sealed": bao.sealed})
            case "PUT", "/v1/sys/init" if bao.keys is None:
                bao.keys = MINTED
                shares = [MINTED[name] for name in NAMES[:3]] + ["new-key-4=", "new-key-5="]
                return self.answer(200, {"keys_base64": shares, "root_token": MINTED["BAO_ROOT_TOKEN"]})
            case "PUT", "/v1/sys/unseal":
                bao.shares.append(body["key"])
                bao.sealed = bao.shares[-3:] != [bao.keys[name] for name in NAMES[:3]]
                return self.answer(200, {"sealed": bao.sealed})
        if bao.sealed or self.headers.get("X-Vault-Token") != bao.keys["BAO_ROOT_TOKEN"]:
            return self.answer(403, {"errors": ["permission denied"]})
        if self.command == "POST":
            bao.mounts[self.path.removeprefix("/v1/sys/mounts/") + "/"] = body
        return self.answer(200, bao.mounts)

    do_GET = do_PUT = do_POST = handle_request

    def answer(self, status, body):
        data = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def log_message(self, *_):
        pass


def assigned(values):
    return "".join(f"{name}={value}\n" for name, value in values.items())


class BaoInitTest(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        self.tmp = Path(tmp.name)
        self.repo, self.tools = self.tmp / "repo", self.tmp / "tools"
        for name in FILES:
            (self.repo / "scripts/ops" / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copy(ROOT / "scripts/ops" / name, self.repo / "scripts/ops" / name)
        self.tools.mkdir()
        for name, text in (("yq", YQ), ("kubectl", KUBECTL)):
            (self.tools / name).write_text(text)
            (self.tools / name).chmod(0o755)
        self.dotenv = self.repo / ".env"

    def store(self, keys=None):
        bao = FakeOpenBao(keys)
        self.addCleanup(bao.server_close)
        self.addCleanup(bao.shutdown)
        return bao

    def write_env(self, text):
        self.dotenv.write_text(text)
        self.dotenv.chmod(0o600)

    def run_init(self, bao, limit=None, **env):
        """Runs the script, which can write no file above limit bytes; no run may print a key."""
        env = {"BAO_ADDR": f"http://127.0.0.1:{bao.server_address[1]}", **env}
        script = ["bash", str(self.repo / "scripts/ops/bao-init.sh")]
        proc = subprocess.run(
            ["bash", "-c", f'ulimit -f {limit // 1024}; exec "$@"', "_", *script] if limit else script,
            env={"PATH": f"{self.tools}:{os.environ['PATH']}", "HOME": str(self.tmp), "TMPDIR": str(self.tmp),
                 **{name: value for name, value in env.items() if value is not None}},
            capture_output=True, text=True, timeout=120, check=False,
        )
        for value in (*MINTED.values(), *OTHER.values()):
            self.assertNotIn(value, proc.stdout + proc.stderr)
        return proc

    def assert_refused(self, bao, proc, names):
        self.assertNotEqual(proc.returncode, 0, proc.stdout)
        self.assertNotIn(INIT, bao.requests)
        self.assertIn(f"already has {', '.join(names)} — refusing to init", proc.stderr)
        self.assertIn("BAO_KEYS_FILE=", proc.stderr)
        self.assertIn("copy of the checkout", proc.stderr)

    def test_a_key_in_dotenv_stops_the_init_before_the_request(self):
        lines = {name: f"{name}={value}\n" for name, value in OTHER.items()}
        cases = {f"only {name}": (BLANK.replace(f"{name}=\n", line), (name,)) for name, line in lines.items()}
        cases["all four"] = ("HCLOUD_TOKEN=x\n" + "".join(lines.values()), NAMES)
        cases["quoted"] = (BLANK.replace("BAO_ROOT_TOKEN=\n", 'BAO_ROOT_TOKEN="other-root"\n'), ("BAO_ROOT_TOKEN",))
        cases["exported"] = (f"export {lines['BAO_ROOT_TOKEN']}", ("BAO_ROOT_TOKEN",))
        # The shell keeps the last line, and a write would replace both.
        cases["before a blank line"] = (lines["BAO_ROOT_TOKEN"] + BLANK, ("BAO_ROOT_TOKEN",))
        for label, (text, names) in cases.items():
            with self.subTest(label):
                bao = self.store()
                self.write_env(text)
                self.assert_refused(bao, self.run_init(bao, BAO_ALLOW_INIT="1"), names)
                self.assertEqual(self.dotenv.read_bytes(), text.encode())

    def test_a_key_in_the_environment_stops_the_init_too(self):
        for name, value in OTHER.items():
            with self.subTest(name):
                bao = self.store()
                self.write_env(BLANK)
                self.assert_refused(bao, self.run_init(bao, BAO_ALLOW_INIT="1", **{name: value}), (name,))
                self.assertEqual(self.dotenv.read_text(), BLANK)

    def test_an_empty_template_initializes(self):
        template = (ROOT / ".env.example").read_text()
        for label, before in (("template", template), ("quoted blanks", BLANK.replace("=", '=""')), ("no .env", None)):
            with self.subTest(label):
                bao = self.store()
                self.dotenv.unlink(missing_ok=True)
                if before is not None:
                    self.write_env(before)
                proc = self.run_init(bao, BAO_ALLOW_INIT="1")
                self.assertEqual(proc.returncode, 0, proc.stderr)
                self.assertFalse(bao.sealed)
                self.assertEqual(list(bao.mounts), ["tenants/"])
                after = self.dotenv.read_text().splitlines()
                ours = tuple(f"{name}=" for name in NAMES)
                self.assertEqual([line for line in after if line.startswith(ours)], assigned(MINTED).splitlines())
                self.assertEqual([line for line in after if not line.startswith(ours)],
                                 [line for line in (before or "").splitlines() if not line.startswith(ours)])

    def test_a_named_keys_file_is_the_only_one_read_or_written(self):
        bao, keys = self.store(), self.tmp / "keys"
        self.write_env(assigned(OTHER))
        for said in ("==> initializing", "already initialized"):
            proc = self.run_init(bao, BAO_ALLOW_INIT="1", BAO_KEYS_FILE=str(keys), **OTHER)
            self.assertEqual(proc.returncode, 0, proc.stderr)
            self.assertIn(said, proc.stdout)
        self.assertEqual(keys.read_text(), assigned(MINTED))
        self.assertEqual(keys.stat().st_mode & 0o777, 0o600)
        self.assertEqual(self.dotenv.read_text(), assigned(OTHER))
        other = self.store()
        self.assert_refused(other, self.run_init(other, BAO_ALLOW_INIT="1", BAO_KEYS_FILE=str(keys)), NAMES)
        self.assertEqual(keys.read_text(), assigned(MINTED))

    def test_no_init_without_a_place_for_the_keys(self):
        for path, said in ((str(self.tmp / "missing/keys"), "cannot write"), ("keys", "absolute path")):
            with self.subTest(path):
                bao = self.store()
                proc = self.run_init(bao, BAO_ALLOW_INIT="1", BAO_KEYS_FILE=path)
                self.assertNotEqual(proc.returncode, 0)
                self.assertIn(said, proc.stderr)
                self.assertNotIn(INIT, bao.requests)

    def test_no_init_when_the_disk_has_no_room_for_the_keys(self):
        # A limit on the size of a file stands in for a full disk.
        bao, text = self.store(), BLANK + "# a line of a long file\n" * 400
        self.write_env(text)
        proc = self.run_init(bao, limit=1024, BAO_ALLOW_INIT="1")
        self.assertNotEqual(proc.returncode, 0)
        self.assertIn("refusing to init", proc.stderr)
        self.assertNotIn(INIT, bao.requests)
        self.assertEqual(self.dotenv.read_text(), text)

    def test_an_initialized_store_is_unsealed_with_the_keys_it_is_given(self):
        # deploy.yml passes the four in the environment and has no .env; an
        # operator has them in .env.
        status, unseal = ("GET", "/v1/sys/seal-status"), ("PUT", "/v1/sys/unseal")
        for label, dotenv, env in (("deploy.yml", None, OTHER), (".env", assigned(OTHER), {}), ("both", BLANK, OTHER)):
            with self.subTest(label):
                bao = self.store(OTHER)
                self.dotenv.unlink(missing_ok=True)
                if dotenv is not None:
                    self.write_env(dotenv)
                proc = self.run_init(bao, **env)
                self.assertEqual(proc.returncode, 0, proc.stderr)
                self.assertEqual(bao.requests, [status, status, unseal, unseal, unseal,
                                                ("GET", "/v1/sys/mounts"), ("POST", "/v1/sys/mounts/tenants")])
                self.assertEqual(self.dotenv.read_text() if dotenv is not None else None, dotenv)
                self.assertEqual(self.dotenv.exists(), dotenv is not None)
                bao.requests.clear()
                self.assertEqual(self.run_init(bao, **env).returncode, 0)
                self.assertEqual(bao.requests, [status, status, ("GET", "/v1/sys/mounts")])

    def test_no_init_unless_it_is_asked_for(self):
        bao = self.store()
        proc = self.run_init(bao)
        self.assertEqual(proc.returncode, 1)
        self.assertIn("BAO_ALLOW_INIT != 1", proc.stderr)
        self.assertEqual(bao.requests, [("GET", "/v1/sys/seal-status")])

    def forwarded(self, plays, **env):
        """Runs the script through the fake kubectl; returns the process, its seconds and the forwards it started."""
        bao = self.store(OTHER)
        with http.server.socketserver.TCPServer(("127.0.0.1", 0), None, bind_and_activate=False) as silent:
            silent.server_bind()
            silent.server_activate()  # accepts a connection and never answers
            began = time.monotonic()
            proc = self.run_init(bao, BAO_ADDR=None, FAKE=plays, STATE=str(self.tmp), BAO_PORT=str(bao.server_address[1]),
                                 SILENT_PORT=str(silent.server_address[1]), **OTHER, **env)
        starts = self.tmp / "starts"
        count = len(starts.read_text().splitlines())
        starts.unlink()
        return proc, time.monotonic() - began, count

    def test_a_forward_that_dies_or_stays_silent_is_started_again(self):
        for plays, count in (("up", 2), ("dies up", 3), ("up silent up", 3)):
            with self.subTest(plays):
                proc, _, started = self.forwarded(plays)
                self.assertEqual(proc.returncode, 0, proc.stderr)
                # Both forwards reach the stub, which the first unseals.
                self.assertRegex(proc.stdout, r"(?s)\nunsealed http://.*\nalready unsealed: http://")
                self.assertEqual(started, count)

    def test_a_forward_that_never_answers_fails_within_the_limit(self):
        # Bash counts whole seconds, so a limit can end up to one early. A failed
        # try takes 2 seconds (`dies`) or 7 (`silent`), and the second one must
        # still start on a busy machine: 4 seconds more than that.
        for play, limit in (("dies", 6), ("silent", 11), ("dies portless", 6)):
            with self.subTest(play):
                proc, seconds, started = self.forwarded(play, BAO_ANSWER_TIMEOUT=str(limit))
                self.assertEqual(proc.returncode, 1)
                self.assertIn("never answered a valid OpenBao seal-status", proc.stderr)
                self.assertGreater(started, 1)
                # The last try may start just inside the limit: 5 seconds, a pause of 2, and slack.
                self.assertLess(seconds, limit + 5 + 2 + 3)


if __name__ == "__main__":
    unittest.main()
