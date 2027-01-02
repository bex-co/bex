#!/usr/bin/env python3
"""Exercise scripts/qa-mcp.py against a loopback stand-in for bex-api."""

import contextlib
from datetime import datetime, timedelta, timezone
import email.message
import http.server
import importlib.util
import io
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import tempfile
import threading
import time
import unittest


SCRIPT = Path(__file__).with_name("qa-mcp.py")
KEY = "bex_7f3c1a52-0d1e-4c55-9b0e-2b7d3f1e9a10_s3cr3t.v4lue~x"
OTHER_KEY = "bex_11111111-2222-3333-4444-555555555555_another.secret"
ACCESS = "ory_at_made-up.example"
SESSION = "MTcwMDAwMDAwMHxzZXNzaW9uLWNvb2tpZS12YWx1ZQ=="
JAR = (
    "# Netscape HTTP Cookie File\n"
    "auth.example.test\tFALSE\t/\tTRUE\t0\tcsrf_token\tnot-the-session\n"
    f"#HttpOnly_.example.test\tTRUE\t/\tTRUE\t0\tory_kratos_session\t{SESSION}\n"
)


class Recorder(http.server.BaseHTTPRequestHandler):
    """Answers from the server's `routes`; records every request."""

    def log_message(self, *args):
        pass

    def handle_any(self):
        length = int(self.headers.get("Content-Length") or 0)
        body = self.rfile.read(length).decode() if length else ""
        self.server.requests.append(
            {"method": self.command, "path": self.path, "headers": {k.lower(): v for k, v in self.headers.items()}, "body": body}
        )
        route = self.server.routes.get((self.command, self.path.split("?")[0]))
        if route is None:
            status, headers, payload = 404, {"Content-Type": "text/plain"}, "no route"
        else:
            status, headers, payload = route(self, body)
        data = payload.encode()
        try:
            self.send_response(status)
            for name, value in headers.items():
                self.send_header(name, value)
            self.send_header("Content-Length", str(len(data)))
            self.end_headers()
            self.wfile.write(data)
        except (BrokenPipeError, ConnectionResetError):
            pass  # the client gave up first, as the hang test means it to

    do_GET = do_POST = do_DELETE = do_PUT = do_PATCH = handle_any


def sse(message):
    return 200, {"Content-Type": "text/event-stream"}, f"event: message\ndata: {json.dumps(message)}\n\n"


def as_json(status, message):
    return status, {"Content-Type": "application/json"}, json.dumps(message)


ISSUED = "mcp-session-0b1c2d3e-4f50-4a6b-8c7d-9e0f1a2b3c4d"


def in_session(route):
    """bex-api's /mcp since w37/m990: initialize answers a new Mcp-Session-Id,
    and any other request without that id answers 404 Invalid session ID."""

    def answer(handler, body):
        if json.loads(body).get("method") == "initialize":
            status, headers, payload = as_json(200, {"jsonrpc": "2.0", "id": json.loads(body)["id"], "result": {}})
            return status, {**headers, "Mcp-Session-Id": ISSUED}, payload
        if handler.headers.get("Mcp-Session-Id") != ISSUED:
            return 404, {"Content-Type": "text/plain; charset=utf-8"}, "Invalid session ID\n"
        return route(handler, body)

    return answer


class LoopbackTest(unittest.TestCase):
    """A loopback stand-in for bex-api, a key file and a session jar."""

    def setUp(self):
        self.server = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Recorder)
        self.server.requests, self.server.routes = [], {}
        self.thread = threading.Thread(target=self.server.serve_forever, daemon=True)
        self.thread.start()
        self.base = f"http://127.0.0.1:{self.server.server_address[1]}"
        self.dir = tempfile.TemporaryDirectory()
        self.tmp = Path(self.dir.name)
        os.chmod(self.tmp, 0o700)
        self.key_file = self.tmp / "key.json"
        self.key_file.write_text(json.dumps({"id": "7f3c1a52", "name": "qa", "ownerId": "tea-qa", "key": KEY}))
        os.chmod(self.key_file, 0o600)
        self.jar = self.tmp / "session.jar"
        self.jar.write_text(JAR)
        os.chmod(self.jar, 0o600)

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.dir.cleanup()

    def run_helper(self, *args, url=None, key=True):
        argv = [sys.executable, "-I", str(SCRIPT), "--url", url or self.base + "/mcp"]
        if key:
            argv += ["--key-file", str(self.key_file)]
        result = subprocess.run(argv + list(args), capture_output=True, text=True, timeout=30)
        for secret in (KEY, OTHER_KEY, ACCESS, SESSION, "s3cr3t.v4lue~x"):
            self.assertNotIn(secret, result.stdout + result.stderr, "a credential was printed")
        return result


class QAMCPTest(LoopbackTest):
    def test_initialize_sends_the_bearer_and_parses_sse_without_printing_the_key(self):
        def initialize(handler, body):
            request = json.loads(body)
            return sse({
                "jsonrpc": "2.0",
                "id": request["id"],
                "result": {"serverInfo": {"name": "bex", "version": "0.1.0"}, "echo": handler.headers["Authorization"]},
            })

        self.server.routes[("POST", "/mcp")] = initialize
        result = self.run_helper("initialize")
        self.assertEqual(result.returncode, 0, result.stderr)
        sent = self.server.requests[0]
        self.assertEqual(sent["headers"]["authorization"], "Bearer " + KEY)
        self.assertEqual(sent["headers"]["accept"], "application/json, text/event-stream")
        self.assertEqual(sent["headers"]["mcp-protocol-version"], "2025-06-18")
        self.assertEqual(json.loads(sent["body"])["method"], "initialize")
        self.assertIn('"name": "bex"', result.stdout)
        self.assertIn("Bearer [REDACTED]", result.stdout)
        self.assertIn("-> 200 in", result.stdout)

    def test_tools_list_follows_the_cursor_and_names_duplicates(self):
        def tools(handler, body):
            request = json.loads(body)
            cursor = (request.get("params") or {}).get("cursor")
            page = {"tools": [{"name": "list_services"}, {"name": "get_service"}], "nextCursor": "page-2"}
            if cursor == "page-2":
                page = {"tools": [{"name": "list_services"}]}
            return as_json(200, {"jsonrpc": "2.0", "id": request["id"], "result": page})

        self.server.routes[("POST", "/mcp")] = in_session(tools)
        result = self.run_helper("tools-list")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("tools/list: 3 tools over 2 page(s)", result.stdout)
        self.assertIn("duplicate names: list_services", result.stdout)
        # One initialize, then both pages in the session it opened.
        self.assertEqual([json.loads(r["body"])["method"] for r in self.server.requests], ["initialize", "tools/list", "tools/list"])
        self.assertEqual([r["headers"].get("mcp-session-id") for r in self.server.requests], [None, ISSUED, ISSUED])

    def test_anonymous_sends_no_credential_and_shows_the_challenge(self):
        self.server.routes[("POST", "/mcp")] = lambda h, b: (
            401,
            {"Content-Type": "application/json", "WWW-Authenticate": 'Bearer resource_metadata="https://x/.well-known/oauth-protected-resource"'},
            '{"error":"unauthorized"}',
        )
        result = self.run_helper("--anonymous", "tools-list", key=False)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn("authorization", self.server.requests[0]["headers"])
        self.assertIn("-> 401", result.stdout)
        self.assertIn("www-authenticate: Bearer resource_metadata=", result.stdout)
        self.assertIn("tools/list: no result", result.stdout)
        # The refused initialize opened no session, so nothing else was sent.
        self.assertEqual(len(self.server.requests), 1)
        self.assertIn("initialize answered no Mcp-Session-Id", result.stdout)

    def test_call_redacts_any_bex_key_in_the_answer(self):
        self.server.routes[("POST", "/mcp")] = in_session(lambda h, b: as_json(
            200, {"jsonrpc": "2.0", "id": json.loads(b)["id"], "result": {"content": [{"type": "text", "text": "leaked " + OTHER_KEY}]}}
        ))
        result = self.run_helper("call", "list_services", '{"limit": 1}')
        self.assertEqual(result.returncode, 0, result.stderr)
        params = json.loads(self.server.requests[1]["body"])["params"]
        self.assertEqual(params, {"name": "list_services", "arguments": {"limit": 1}})
        self.assertIn("leaked [REDACTED]", result.stdout)
        self.assertIn(f"session {ISSUED} (initialize -> 200", result.stdout)

    def test_a_name_that_holds_a_token_prefix_prints_whole(self):
        usage = {"sandbox_memory_gb_seconds": 12, "inventory_id_count": 3, "webex_room_name": "x"}
        self.server.routes[("POST", "/mcp")] = in_session(lambda h, b: as_json(
            200, {"jsonrpc": "2.0", "id": json.loads(b)["id"], "result": {"structuredContent": usage}}
        ))
        self.server.routes[("GET", "/v1/usage")] = lambda h, b: (200, {"Content-Type": "text/plain"}, " ".join(usage))
        for command in (["call", "get_usage"], ["rest", "GET", "/v1/usage"]):
            result = self.run_helper(*command)
            self.assertEqual(result.returncode, 0, result.stderr)
            for name in usage:
                self.assertIn(name, result.stdout)
            self.assertNotIn("[REDACTED]", result.stdout)

    def test_a_token_is_redacted_wherever_one_starts(self):
        # run_helper refuses output that holds either token; the counts show
        # that each was there to redact.
        for token in (ACCESS, OTHER_KEY):
            with self.subTest("header", token=token[:7]):
                self.server.routes[("GET", "/moved")] = lambda h, b: (
                    302, {"Location": f"https://x.test/cb?code={token}&next=%2F%3Ft%3D{token}&then=%253D{token}", "WWW-Authenticate": f"Bearer {token}"}, ""
                )
                result = self.run_helper("get-url", self.base + "/moved", key=False)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn("location: https://x.test/cb?code=[REDACTED]&next=%2F%3Ft%3D[REDACTED]&then=%253D[REDACTED]", result.stdout)
                self.assertIn("www-authenticate: Bearer [REDACTED]", result.stdout)
            with self.subTest("request URL", token=token[:7]):
                result = self.run_helper("get-url", f"{self.base}/none?t={token}", key=False)
                self.assertIn("/none?t=[REDACTED] -> 404", result.stdout)
            with self.subTest("JSON value", token=token[:7]):
                # A newline prints as an escape that ends in a letter. A tool's
                # text can itself be JSON, where Go writes & as \u0026.
                text = f'{token} a:{token}\n{token}\t{token} /{token} \x1b[32m{token} {{"url":"/?a=1\\u0026t={token}\\u0026{token}"}}'
                self.server.routes[("POST", "/mcp")] = in_session(lambda h, b: as_json(
                    200, {"jsonrpc": "2.0", "id": json.loads(b)["id"], "result": {"token": token, "text": text}}
                ))
                result = self.run_helper("call", "list_logs")
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertIn('"token": "[REDACTED]"', result.stdout)
                self.assertEqual(result.stdout.count("[REDACTED]"), 1 + text.count(token))

    def test_notification_has_no_id(self):
        self.server.routes[("POST", "/mcp")] = in_session(lambda h, b: (202, {}, ""))
        result = self.run_helper("notify", "notifications/initialized")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertNotIn("id", json.loads(self.server.requests[1]["body"]))
        self.assertEqual(self.server.requests[1]["headers"]["mcp-session-id"], ISSUED)
        self.assertIn("-> 202", result.stdout)

    def test_session_flag_shares_a_session_without_initializing(self):
        self.server.routes[("POST", "/mcp")] = in_session(lambda h, b: as_json(200, {"jsonrpc": "2.0", "id": json.loads(b).get("id"), "result": {}}))
        for command in (["call", "get_selected_workspace"], ["raw", "--body", "{}"]):
            result = self.run_helper("--session", ISSUED, *command)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn("-> 200", result.stdout)
        self.assertEqual([r["headers"].get("mcp-session-id") for r in self.server.requests], [ISSUED, ISSUED])
        self.assertEqual(json.loads(self.server.requests[0]["body"])["method"], "tools/call")

    def test_no_session_sends_none_and_shows_the_404(self):
        self.server.routes[("POST", "/mcp")] = in_session(lambda h, b: as_json(200, {}))
        for command in (["--no-session", "call", "list_workspaces"], ["raw", "--body", "{}"]):
            result = self.run_helper(*command)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertIn("-> 404", result.stdout)
            self.assertIn("Invalid session ID", result.stdout)
        self.assertEqual(len(self.server.requests), 2)
        self.assertTrue(all("mcp-session-id" not in r["headers"] for r in self.server.requests))

        both = self.run_helper("--session", ISSUED, "--no-session", "call", "list_workspaces")
        self.assertEqual(both.returncode, 2)
        self.assertEqual(len(self.server.requests), 2)

    def test_a_key_file_others_can_read_is_refused_before_any_request(self):
        os.chmod(self.key_file, 0o644)
        result = self.run_helper("tools-list")
        self.assertEqual(result.returncode, 2)
        self.assertIn("readable by others", result.stderr)
        self.assertEqual(self.server.requests, [])

    def test_plain_http_off_loopback_is_refused(self):
        result = self.run_helper("tools-list", url="http://api.example.test/mcp")
        self.assertEqual(result.returncode, 2)
        self.assertIn("only on loopback", result.stderr)

    def test_a_hang_is_a_network_failure(self):
        def slow(handler, body):
            time.sleep(3)
            return as_json(200, {})

        self.server.routes[("POST", "/mcp")] = slow
        result = self.run_helper("--timeout", "0.5", "tools-list")
        self.assertEqual(result.returncode, 3)
        self.assertIn("within 0.5s", result.stderr)

    def test_a_held_stream_reads_apart_from_no_answer(self):
        """The Transport row of qa-find-bugs-mcp passes the first message and
        fails the second (w34-routine/558)."""

        def held(handler, body):
            handler.send_response(200)
            handler.send_header("Content-Type", "text/event-stream")
            handler.end_headers()
            time.sleep(2)
            return 200, {}, ""

        def silent(handler, body):
            time.sleep(2)
            return 200, {}, ""

        row = next(line for line in (SKILLS / "qa-find-bugs-mcp" / "SKILL.md").read_text().splitlines() if line.startswith("| Transport |"))
        for route, message in ((held, "the answer did not finish within"), (silent, "no answer within")):
            self.server.routes[("GET", "/mcp")] = route
            result = self.run_helper("--timeout", "0.5", "raw", "--method", "GET", "--accept", "text/event-stream")
            self.assertEqual(result.returncode, 3)
            self.assertIn(f"{message} 0.5s", result.stderr)
            self.assertIn(f"`{message} 5.0s`", row)

    def test_rest_control_uses_the_same_bearer_on_the_api_origin(self):
        self.server.routes[("GET", "/v1/services")] = lambda h, b: as_json(200, [])
        result = self.run_helper("rest", "GET", "/v1/services?limit=5")
        self.assertEqual(result.returncode, 0, result.stderr)
        sent = self.server.requests[0]
        self.assertEqual(sent["path"], "/v1/services?limit=5")
        self.assertEqual(sent["headers"]["authorization"], "Bearer " + KEY)

    def test_mint_key_writes_a_private_file_and_prints_only_the_id(self):
        def create(handler, body):
            self.assertEqual(handler.headers["Cookie"], f"ory_kratos_session={SESSION}")
            request = json.loads(body)
            self.assertEqual(request["ownerId"], "tea-qa")
            self.assertTrue(request["name"].startswith("qa-"))
            return as_json(201, {"id": "9a9a", "name": request["name"], "secret": "s3cr3t.v4lue~x", "key": KEY})

        self.server.routes[("POST", "/v1/api-keys")] = create
        out = self.tmp / "minted.json"
        result = self.run_helper("mint-key", "--jar", str(self.jar), "--out", str(out), "--owner-id", "tea-qa", key=False)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("ok id=9a9a", result.stdout)
        self.assertEqual(out.stat().st_mode & 0o777, 0o600)
        self.assertEqual(json.loads(out.read_text())["key"], KEY)
        self.assertNotIn("authorization", self.server.requests[0]["headers"])

        again = self.run_helper("mint-key", "--jar", str(self.jar), "--out", str(out), key=False)
        self.assertEqual(again.returncode, 2)
        self.assertIn("never overwrites", again.stderr)
        self.assertEqual(len(self.server.requests), 1)

    def test_mint_key_failure_writes_nothing(self):
        # The refusal echoes the cookie, as a proxy's error page might: the
        # session value must still never be printed.
        self.server.routes[("POST", "/v1/api-keys")] = lambda h, b: as_json(403, {"message": "forbidden", "cookie": h.headers["Cookie"]})
        out = self.tmp / "minted.json"
        result = self.run_helper("mint-key", "--jar", str(self.jar), "--out", str(out), key=False)
        self.assertEqual(result.returncode, 2)
        self.assertFalse(out.exists())
        self.assertIn("ory_kratos_session=[REDACTED]", result.stdout)

    def test_revoke_key_deletes_the_file_only_after_the_revoke(self):
        self.server.routes[("DELETE", "/v1/api-keys/7f3c1a52")] = lambda h, b: (500, {"Content-Type": "text/plain"}, "boom")
        result = self.run_helper("revoke-key", "--jar", str(self.jar), "--key-file", str(self.key_file), key=False)
        self.assertEqual(result.returncode, 2)
        self.assertTrue(self.key_file.exists(), "a failed revoke must keep the only handle on the key")

        self.server.routes[("DELETE", "/v1/api-keys/7f3c1a52")] = lambda h, b: (204, {}, "")
        result = self.run_helper("revoke-key", "--jar", str(self.jar), "--key-file", str(self.key_file), key=False)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertFalse(self.key_file.exists())
        sent = self.server.requests[-1]
        self.assertEqual(sent["path"], "/v1/api-keys/7f3c1a52?ownerId=tea-qa")
        self.assertEqual(sent["headers"]["cookie"], f"ory_kratos_session={SESSION}")

    def test_the_host_only_session_is_sent_by_its_own_name(self):
        # Production's Kratos names it __Host-ory_kratos_session, host-only on
        # the dashboard's host; an old cookie for the parent domain is not it.
        self.jar.write_text(
            "# Netscape HTTP Cookie File\n"
            "#HttpOnly_.example.test\tTRUE\t/\tTRUE\t0\tory_kratos_session\told-session\n"
            f"#HttpOnly_dashboard.example.test\tFALSE\t/\tTRUE\t0\t__Host-ory_kratos_session\t{SESSION}\n")
        self.server.routes[("DELETE", "/v1/api-keys/7f3c1a52")] = lambda h, b: (204, {}, "")
        result = self.run_helper("revoke-key", "--jar", str(self.jar), "--key-file", str(self.key_file), key=False)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.server.requests[-1]["headers"]["cookie"], f"__Host-ory_kratos_session={SESSION}")

    def test_a_jar_without_a_session_is_refused(self):
        self.jar.write_text("# Netscape HTTP Cookie File\n")
        result = self.run_helper("mint-key", "--jar", str(self.jar), "--out", str(self.tmp / "k.json"), key=False)
        self.assertEqual(result.returncode, 2)
        self.assertIn("qa-login.sh", result.stderr)
        self.assertEqual(self.server.requests, [])


class StaleFixturesTest(LoopbackTest):
    def setUp(self):
        super().setUp()
        self.repo = self.tmp / "repo"
        self.repo.mkdir()

    def board(self, **files):
        """A checkout whose board holds `files`, by path under .pm with __ for /."""
        for name, text in files.items():
            path = self.repo / ".pm" / (name.replace("__", "/") + ".md")
            path.parent.mkdir(parents=True, exist_ok=True)
            path.write_text(text)
        subprocess.run(["git", "init", "-q", str(self.repo)], check=True)
        subprocess.run(["git", "-C", str(self.repo), "add", "-A"], check=True)

    def list_fixtures(self, answer):
        self.server.routes[("POST", "/graphql")] = lambda h, b: as_json(200, answer)
        return self.run_helper("stale-fixtures", "--jar", str(self.jar), "--repo", str(self.repo), key=False)

    @staticmethod
    def item(name, hours, plan="free"):
        created = datetime.now(timezone.utc) - timedelta(hours=hours)
        return {"id": f"id-{name}", "name": name, "plan": plan, "createdAt": created.isoformat().replace("+00:00", "Z")}

    def test_names_old_qa_fixtures_oldest_first(self):
        result = self.list_fixtures({"data": {
            "services": [self.item("qa-new", 1), self.item("canary", 900), self.item("qa-old", 3)],
            "databases": None,
            "keyValues": [self.item("qa-kv", 24 * 44 + 1, "starter")],
        }})
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.splitlines()[1:], [
            "  qa-kv (key value id-qa-kv, plan starter, 44 days old)",
            "  qa-old (service id-qa-old, plan free, 3 hours old)",
        ])
        (sent,) = self.server.requests
        self.assertEqual(sent["headers"]["cookie"], f"ory_kratos_session={SESSION}")
        body = json.loads(sent["body"])
        self.assertNotIn("mutation", body["query"])
        allowlist = SCRIPT.with_name("lib") / "first_party_workspaces.txt"
        self.assertIn(f"{body['variables']['owner']} # bex-canary ", allowlist.read_text())

    def test_says_which_board_items_name_one_and_which_keeps_it(self):
        # The Key Value w34-routine/207 keeps was once taken for a leftover.
        self.board(
            w1__done__207="# 207\n\n## Standing fixture\n\n`qa-kv` (`id-qa-kv`) stays, owned by this note.\n",
            w1__done__m5__done__t001="read `id-qa-kv`\n",
            w1__README="- [x] 207 names `qa-kv`\n",
            w2__blocked__m357__README="control: `qa-kv`\n",
            w3__012="needs `id-qa-kv`\n",
            w3__013="another standing fixture, `qa-kv-2`\n",
        )
        result = self.list_fixtures({"data": {
            "services": [self.item("qa-old", 3)], "databases": [], "keyValues": [self.item("qa-kv", 50, "starter")],
        }})
        self.assertEqual(result.stdout.splitlines()[1:], [
            "  qa-kv (key value id-qa-kv, plan starter, 2 days old)",
            "    kept as a standing fixture by w1/207 (done)",
            "    named by w3/012 (open), w2/m357 (blocked) and 2 done items",
            "  qa-old (service id-qa-old, plan free, 3 hours old)",
        ], result.stderr)

    def test_prints_nothing_when_none_are_left(self):
        result = self.list_fixtures({"data": {"services": [self.item("qa-new", 1)], "databases": [], "keyValues": []}})
        self.assertEqual((result.returncode, result.stdout), (0, ""), result.stderr)

    def test_a_refused_read_is_not_an_empty_workspace(self):
        result = self.list_fixtures({"errors": [{"message": "unauthorized"}], "data": None})
        self.assertEqual(result.returncode, 2)
        self.assertIn("were not read", result.stderr)


OWNER_PATH = "/v1/notification-settings/owners/tea-qa"
RENDER_DEFAULT = '{"emailEnabled":true,"notificationsToSend":"failure"}'


class OwnerNotificationsTest(LoopbackTest):
    """save-owner-notifications / restore-owner-notifications (w10/m1182):
    the QA workspace's setting is None, and a run that changes it puts back
    the value it read, never Render's default."""

    def setUp(self):
        super().setUp()
        self.owner = {"emailEnabled": True, "notificationsToSend": "none"}
        self.saved = self.tmp / "owner.json"

        def answer(handler, body):
            if handler.command == "PATCH":
                self.owner.update(json.loads(body))
            return as_json(200, {"ownerId": "tea-qa", "slackEnabled": False, "previewNotificationsEnabled": False, **self.owner})

        self.server.routes[("GET", OWNER_PATH)] = answer
        self.server.routes[("PATCH", OWNER_PATH)] = answer

    def patches(self):
        return [json.loads(r["body"]) for r in self.server.requests if r["method"] == "PATCH"]

    def test_restore_puts_back_the_value_read_not_renders_default(self):
        result = self.run_helper("save-owner-notifications", "--owner-id", "tea-qa", "--file", str(self.saved), "--set", RENDER_DEFAULT)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.owner["notificationsToSend"], "failure", "--set should apply after the read")
        self.assertEqual(json.loads(self.saved.read_text()), {"ownerId": "tea-qa", "emailEnabled": True, "notificationsToSend": "none"})

        result = self.run_helper("restore-owner-notifications", "--file", str(self.saved))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.patches()[-1], {"emailEnabled": True, "notificationsToSend": "none"})
        self.assertEqual(self.owner["notificationsToSend"], "none")
        self.assertFalse(self.saved.exists())
        self.assertIn('restored tea-qa emailEnabled=true notificationsToSend="none"', result.stdout)
        self.assertEqual(self.server.requests[0]["headers"]["authorization"], "Bearer " + KEY)

    def test_both_fields_are_put_back(self):
        self.owner = {"emailEnabled": False, "notificationsToSend": "all"}
        self.run_helper("save-owner-notifications", "--owner-id", "tea-qa", "--file", str(self.saved), "--set", RENDER_DEFAULT)
        self.run_helper("restore-owner-notifications", "--file", str(self.saved))
        self.assertEqual(self.owner, {"emailEnabled": False, "notificationsToSend": "all"})

    def test_a_second_save_keeps_the_first_value_read(self):
        # A run that stopped before restoring left the workspace on its own
        # change; saving again must not take that change for the value to keep.
        self.run_helper("save-owner-notifications", "--owner-id", "tea-qa", "--file", str(self.saved), "--set", RENDER_DEFAULT)
        result = self.run_helper("save-owner-notifications", "--owner-id", "tea-qa", "--file", str(self.saved), "--set", RENDER_DEFAULT)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("kept", result.stdout)
        self.run_helper("restore-owner-notifications", "--file", str(self.saved))
        self.assertEqual(self.owner["notificationsToSend"], "none")

        self.saved.write_text(json.dumps({"ownerId": "tea-other", "emailEnabled": True, "notificationsToSend": "none"}))
        result = self.run_helper("save-owner-notifications", "--owner-id", "tea-qa", "--file", str(self.saved))
        self.assertEqual(result.returncode, 2)
        self.assertIn("tea-other", result.stderr)

    def test_a_failed_restore_keeps_the_file(self):
        self.run_helper("save-owner-notifications", "--owner-id", "tea-qa", "--file", str(self.saved), "--set", RENDER_DEFAULT)
        self.server.routes[("PATCH", OWNER_PATH)] = lambda h, b: as_json(503, {"message": "unavailable"})
        result = self.run_helper("restore-owner-notifications", "--file", str(self.saved))
        self.assertEqual(result.returncode, 2)
        self.assertTrue(self.saved.exists(), "a failed restore must keep the only record of the value to put back")

        # A 200 that does not carry the value asked for is no restore either.
        self.server.routes[("PATCH", OWNER_PATH)] = lambda h, b: as_json(200, {"emailEnabled": True, "notificationsToSend": "failure"})
        result = self.run_helper("restore-owner-notifications", "--file", str(self.saved))
        self.assertEqual(result.returncode, 2)
        self.assertIn("is kept", result.stderr)
        self.assertTrue(self.saved.exists())

    def test_a_refused_read_saves_nothing_and_changes_nothing(self):
        self.server.routes[("GET", OWNER_PATH)] = lambda h, b: as_json(403, {"message": "forbidden"})
        result = self.run_helper("save-owner-notifications", "--owner-id", "tea-qa", "--file", str(self.saved), "--set", RENDER_DEFAULT)
        self.assertEqual(result.returncode, 2)
        self.assertFalse(self.saved.exists())
        self.assertEqual(self.patches(), [])

    def test_key_env_sends_the_bearer_from_the_environment(self):
        argv = [sys.executable, "-I", str(SCRIPT), "--url", self.base + "/mcp", "--key-env", "QA_TEST_KEY",
                "save-owner-notifications", "--owner-id", "tea-qa", "--file", str(self.saved)]
        result = subprocess.run(argv, capture_output=True, text=True, timeout=30, env={**os.environ, "QA_TEST_KEY": OTHER_KEY})
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(self.server.requests[0]["headers"]["authorization"], "Bearer " + OTHER_KEY)
        self.assertNotIn(OTHER_KEY, result.stdout + result.stderr)

        argv[-1] = str(self.tmp / "other.json")
        result = subprocess.run(argv, capture_output=True, text=True, timeout=30, env={**os.environ, "QA_TEST_KEY": ""})
        self.assertEqual(result.returncode, 2)
        self.assertIn("QA_TEST_KEY is empty", result.stderr)
        self.assertEqual(len(self.server.requests), 1)


class FakeProduction:
    """Stands in for the helper's urllib opener, so a request to the default
    URL is recorded here and never leaves the machine."""

    def __init__(self):
        self.requests = []

    def open(self, request, timeout):
        self.requests.append(request)
        self.status, self.headers = 200, email.message.Message()
        self.headers["Content-Type"] = "application/json"
        self.headers["Mcp-Session-Id"] = ISSUED
        return self

    def read(self):
        return b"{}"


def tool_call(name, arguments):
    return json.dumps({"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": {"name": name, "arguments": arguments}})


PRIVACY = json.dumps({"workspaceId": "tea-qa", "privacy": "public"})
WORKSPACE_WRITES = {
    "call": ["call", "set_workspace_privacy", PRIVACY],
    "rpc": ["rpc", "tools/call", json.dumps({"name": "invite_workspace_member", "arguments": {}})],
    "raw": ["raw", "--body", tool_call("update_billing_email", {})],
    "raw batch": ["raw", "--body", "[" + tool_call("list_services", {}) + "," + tool_call("leave_workspace", {}) + "]"],
    "graphql": ["graphql", 'mutation M($id: String!) { x: setWorkspacePrivacy(workspaceId: $id, privacy: "public") { id } }', '{"id": "tea-qa"}'],
    "graphql fragment": ["graphql", "mutation { ...F } fragment F on Mutation { renameOrganization(id: 1) { id } }"],
    "rest": ["rest", "patch", "/v1/workspaces/tea-qa/members/usr-1?x=1", '{"role": "admin"}'],
    "rest without a body": ["rest", "DELETE", "/v1/workspaces/tea-qa/billing/payment-method"],
}


class WorkspaceWriteGuardTest(LoopbackTest):
    """A call that writes a workspace, organization, member or billing setting
    goes to a local test server only (w34-routine/610): a probe sent to be
    refused made the QA workspace public to its organization."""

    def setUp(self):
        super().setUp()
        spec = importlib.util.spec_from_file_location("qa_mcp", SCRIPT)
        self.helper = importlib.util.module_from_spec(spec)
        spec.loader.exec_module(self.helper)
        self.production = self.helper.OPENER = FakeProduction()

    def run_on_production(self, *args):
        """Exit code and stderr of the helper with its default URL."""
        self.assertEqual(self.helper.DEFAULT_URL, "https://api.bex.co/mcp")
        err = io.StringIO()
        with contextlib.redirect_stdout(io.StringIO()), contextlib.redirect_stderr(err):
            code = self.helper.main(["--key-file", str(self.key_file), *args])
        return code, err.getvalue()

    def test_production_is_sent_no_workspace_write_by_any_command(self):
        for name, command in WORKSPACE_WRITES.items():
            with self.subTest(command=name):
                code, err = self.run_on_production(*command)
                self.assertEqual(code, 2)
                self.assertIn("refused, nothing was sent", err)
                self.assertEqual(self.production.requests, [], "not even an initialize")

    def test_a_local_test_server_is_sent_every_one(self):
        self.server.routes[("POST", "/mcp")] = lambda h, b: as_json(200, {})
        for name, command in WORKSPACE_WRITES.items():
            with self.subTest(command=name):
                before = len(self.server.requests)
                result = self.run_helper("--session", ISSUED, *command)
                self.assertEqual(result.returncode, 0, result.stderr)
                self.assertEqual(len(self.server.requests), before + 1)

    def test_the_flag_sends_one_to_production(self):
        code, err = self.run_on_production("--allow-workspace-writes", *WORKSPACE_WRITES["call"])
        self.assertEqual(code, 0, err)
        self.assertEqual([json.loads(r.data)["method"] for r in self.production.requests], ["initialize", "tools/call"])

    def test_production_is_sent_what_a_run_may_do(self):
        allowed = [
            ["tools-list"],
            ["call", "list_workspace_members", "{}"],
            ["call", "select_workspace", '{"workspaceId": "tea-qa"}'],
            ["call", "create_web_service", '{"name": "set_workspace_privacy"}'],
            ["call", "update_owner_notification_settings", '{"notificationsToSend": "none"}'],
            ["graphql", "query { workspaceMembers(workspaceId: 1) { id } }"],
            ["graphql", "mutation { updateOwnerNotificationSettings(ownerId: 1) { emailEnabled } }"],
            ["rest", "GET", "/v1/workspaces/tea-qa/members"],
            ["rest", "DELETE", "/v1/services/srv-1"],
            ["rest", "PATCH", OWNER_PATH, RENDER_DEFAULT],
            ["rest", "PUT", "/v1/logs/streams/resource/srv-1", "{}"],
            ["raw", "--body", "{not json"],
        ]
        for command in allowed:
            with self.subTest(command=command):
                self.production.requests.clear()
                code, err = self.run_on_production(*command)
                self.assertEqual(code, 0, err)
                self.assertTrue(self.production.requests)

    def test_the_guard_covers_every_such_operation_the_backend_lists(self):
        """Names judged apart from the permissions the guard reads. One missing
        here needs a row the guard's SETTING_KEY or MEMBERSHIP matches."""
        writes = self.helper.workspace_writes()
        listed = set(re.findall(r'"((?:REST|GQL|MCP) [^"]+)"', Path(self.helper.ACTIONS_FILE).read_text()))
        named = re.compile(
            r"MCP (?!get_|list_|preview_|select_)\w*(workspace|organization|member|billing|payment|invite)\w*"
            r"|GQL Mutation\.\w*(Workspace|Organization|Member|Billing|Payment|Invite)\w*"
            r"|REST (POST|PUT|PATCH|DELETE) /v1/(workspaces|owners)/.*"
        )
        expected = {op for op in listed if named.fullmatch(op)}
        self.assertGreater(len(expected), 60, "the table was not read")
        self.assertEqual(expected - writes, set())
        self.assertLessEqual({"MCP update_agent_environment", "GQL Mutation.setPipelineSpendLimit", "REST DELETE /v1/users"}, writes)

    def test_an_unreadable_table_refuses_calls_but_not_a_restore(self):
        self.helper.ACTIONS_FILE = str(self.tmp / "gone.go")
        code, err = self.run_on_production(*WORKSPACE_WRITES["call"])
        self.assertEqual((code, self.production.requests), (2, []))
        self.assertIn("cannot read which calls write a workspace setting", err)
        Path(self.helper.ACTIONS_FILE).write_text("package api\n")
        code, err = self.run_on_production(*WORKSPACE_WRITES["call"])
        self.assertEqual((code, self.production.requests), (2, []))
        self.assertIn("its format changed", err)

        saved = self.tmp / "owner.json"
        saved.write_text(json.dumps({"ownerId": "tea-qa", "emailEnabled": True, "notificationsToSend": "none"}))
        self.run_on_production("restore-owner-notifications", "--file", str(saved))
        self.assertEqual([r.method for r in self.production.requests], ["PATCH"])


SKILLS = SCRIPT.resolve().parent.parent / ".claude" / "skills"


class SkillRulesTest(unittest.TestCase):
    """The QA skills' rules for what a run shares with real users.

    The workspace notification setting (w10/m1182): a rule that drifts is a run
    that emails the QA workspace's member for its deliberate failures, or a
    journey that sees no email and calls it a bug.
    """

    def test_the_email_journey_opts_its_own_service_in(self):
        text = (SKILLS / "qa-find-bugs" / "SKILL.md").read_text()
        row = next(line for line in text.splitlines() if line.startswith("| 14 |"))
        self.assertIn("**Service Notifications** to **All notifications**", row,
                      "journey 14's service must leave the workspace default (None) to send an email")

    def test_the_mcp_hunt_saves_and_restores_with_commands_the_helper_has(self):
        text = (SKILLS / "qa-find-bugs-mcp" / "SKILL.md").read_text()
        named = {w for line in text.splitlines() if "scripts/qa-mcp.py" in line
                 for w in line.split() if w.endswith("-owner-notifications")}
        self.assertEqual(named, {"save-owner-notifications", "restore-owner-notifications"})
        helper = subprocess.run([sys.executable, "-I", str(SCRIPT), "--help"], capture_output=True, text=True, timeout=30).stdout
        for command in named:
            self.assertIn(command, helper)
        cleanup = next(line for line in text.splitlines() if line.startswith("| Cleanup |"))
        self.assertIn("restore the workspace notification setting", cleanup)

    def test_every_hunt_creates_datastores_with_external_access_off(self):
        """A public fixture orders one of the certificates all of bex shares, so
        a skill that loses the rule spends a customer's (w34-routine/570)."""
        for skill in ("qa-find-bugs", "qa-find-bugs-cli", "qa-find-bugs-mcp", "qa-find-bugs-mobile"):
            with self.subTest(skill=skill):
                self.assertIn("with external access off", (SKILLS / skill / "SKILL.md").read_text())
        writes = next(line for line in (SKILLS / "qa-find-bugs-mcp" / "SKILL.md").read_text().splitlines()
                      if line.startswith("| Writes |"))
        self.assertIn("`create_postgres` (`public: false`)", writes, "create_postgres is public by default")

    def test_every_hunt_keeps_workspace_settings_off_production(self):
        """A probe expected to be refused made the QA workspace public to its
        organization (w34-routine/610). The helper refuses the call; the
        dashboard, the CLI and the app have only the rule."""
        for skill in ("qa-find-bugs", "qa-find-bugs-cli", "qa-find-bugs-mcp", "qa-find-bugs-mobile"):
            with self.subTest(skill=skill):
                text = (SKILLS / skill / "SKILL.md").read_text()
                rule = [line for line in text.splitlines() if "workspace, organization, member or billing setting" in line]
                self.assertTrue(rule, "the rule is gone")
                self.assertIn("expect to be refused", " ".join(rule), "a probe is a write too")
                if skill == "qa-find-bugs-mcp":
                    self.assertIn("`set_workspace_privacy` succeeds", " ".join(rule))


if __name__ == "__main__":
    unittest.main()
