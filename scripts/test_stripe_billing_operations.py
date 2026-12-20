"""Offline mode guards for m53 billing operations scripts."""

import os
import datetime as dt
import json
import stat
import subprocess
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlparse


ROOT = Path(__file__).resolve().parents[1]
FIXTURES = ROOT / "scripts" / "stripe-billing-prod-test-fixtures.sh"
RECONCILE = ROOT / "scripts" / "stripe-billing-reconcile.sh"


class BillingOperationsGuardTest(unittest.TestCase):
    def fixture_plan(self, key):
        env = os.environ.copy()
        env.update(
            {
                "BEX_STRIPE_SECRET_KEY": key,
                "BEX_CP_TOKEN": "offline",
                "BEX_BILLING_FIXTURE_DB_URI": "postgres://offline:offline@localhost/offline",
            }
        )
        return subprocess.run(
            ["bash", str(FIXTURES), "plan"],
            cwd=ROOT,
            env=env,
            text=True,
            capture_output=True,
            check=False,
        )

    def test_fixture_plan_accepts_test_and_refuses_live(self):
        test = self.fixture_plan("rk_test_offline")
        self.assertEqual(0, test.returncode, test.stderr)
        self.assertIn("DRY RUN", test.stdout)
        live = self.fixture_plan("rk_live_offline")
        self.assertNotEqual(0, live.returncode)
        self.assertIn("live Stripe keys are refused", live.stderr)

    def reconcile_report(self, extra_env):
        env = os.environ.copy()
        env.update({"BEX_CP_TOKEN": "offline"})
        env.update(extra_env)
        return subprocess.run(
            [
                "bash",
                str(RECONCILE),
                "report",
                "tea-offline",
                "2026-07-01T00:00:00Z",
                "2026-07-02T00:00:00Z",
            ],
            cwd=ROOT,
            env=env,
            text=True,
            capture_output=True,
            check=False,
        )

    def test_reconcile_refuses_live_before_provider_call(self):
        # w4/m81 t005: the read-only report admits a live key only under the
        # explicit BEX_STRIPE_ALLOW_LIVE=1 go-live decision; without it the
        # key gate still fails before any provider call.
        result = self.reconcile_report({"BEX_STRIPE_SECRET_KEY": "sk_live_offline"})
        self.assertNotEqual(0, result.returncode)
        self.assertIn("BEX_STRIPE_ALLOW_LIVE=1", result.stderr)

    def test_reconcile_repair_refuses_live_key_even_with_opt_in(self):
        # repair is the mutating path: BEX_STRIPE_ALLOW_LIVE never admits it.
        env = os.environ.copy()
        env.update(
            {
                "BEX_STRIPE_SECRET_KEY": "sk_live_offline",
                "BEX_STRIPE_ALLOW_LIVE": "1",
                "BEX_CP_TOKEN": "offline",
            }
        )
        result = subprocess.run(
            [
                "bash",
                str(RECONCILE),
                "repair",
                "tx-offline",
                "acknowledge",
                "ops",
                "offline test",
            ],
            cwd=ROOT,
            env=env,
            text=True,
            capture_output=True,
            check=False,
        )
        self.assertNotEqual(0, result.returncode)
        self.assertIn("live Stripe keys are refused for mutating", result.stderr)

    def test_reconcile_report_admits_live_key_under_explicit_opt_in(self):
        # With the flag, the key gate passes and the script proceeds to the
        # next requirement (the stripe CLI / control-plane fetch) — proving
        # the refusal above was the gate, not an environment accident.
        env = {
            "BEX_STRIPE_SECRET_KEY": "sk_live_offline",
            "BEX_STRIPE_ALLOW_LIVE": "1",
            # Point curl at a dead local port so the run still fails offline,
            # but past the key gate.
            "BEX_CP_URL": "http://127.0.0.1:9",
        }
        result = self.reconcile_report(env)
        self.assertNotEqual(0, result.returncode)
        self.assertNotIn("BEX_STRIPE_ALLOW_LIVE", result.stderr)
        self.assertNotIn("live Stripe keys", result.stderr)

    def test_partial_fixture_state_can_be_cleaned_without_provider_mutation(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            bin_dir = root / "bin"
            bin_dir.mkdir()
            for name in ("psql", "stripe"):
                command = bin_dir / name
                command.write_text("#!/usr/bin/env bash\nexit 99\n", encoding="utf-8")
                command.chmod(command.stat().st_mode | stat.S_IXUSR)
            state = root / "partial.json"
            state.write_text(
                json.dumps(
                    {
                        "windowStart": "2026-07-27T00:00:00Z",
                        "workspaces": {},
                    }
                ),
                encoding="utf-8",
            )
            state.chmod(0o600)
            env = os.environ.copy()
            env.update(
                {
                    "PATH": f"{bin_dir}:{env['PATH']}",
                    "BEX_STRIPE_SECRET_KEY": "rk_test_offline",
                    "BEX_CP_TOKEN": "offline",
                    "BEX_BILLING_FIXTURE_DB_URI": "postgres://offline:offline@localhost/offline",
                    "BEX_BILLING_FIXTURE_STATE": str(state),
                }
            )
            result = subprocess.run(
                ["bash", str(FIXTURES), "cleanup"],
                cwd=ROOT,
                env=env,
                text=True,
                capture_output=True,
                check=False,
            )
            self.assertEqual(0, result.returncode, result.stderr)
            self.assertFalse(state.exists())
            self.assertIn("deleted exact", result.stdout)


class FakeControlPlane:
    """bex-api's export-issues routes over a list of seeded open issues.

    GET pages with limit/after in first-seen order, as the store does; POST
    .../resolve records the call and closes the issue, or answers the status
    set in fail_with for that transaction id.
    """

    def __init__(self, issues):
        self.issues = list(issues)
        self.resolved = []
        self.fail_with = {}
        plane = self

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_):
                pass

            def reply(self, status, body):
                data = json.dumps(body).encode()
                self.send_response(status)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(data)))
                self.end_headers()
                self.wfile.write(data)

            def do_GET(self):
                url = urlparse(self.path)
                if url.path != "/v1/billing/export-issues":
                    return self.reply(404, {"error": "not found"})
                query = parse_qs(url.query)
                limit = int(query.get("limit", ["100"])[0])
                after = query.get("after", [""])[0]
                open_ids = [i for i in plane.issues if i["transactionId"] not in {r[0] for r in plane.resolved}]
                start = 0
                if after:
                    start = next(n for n, i in enumerate(open_ids) if i["transactionId"] == after) + 1
                self.reply(200, {"issues": open_ids[start : start + limit]})

            def do_POST(self):
                parts = urlparse(self.path).path.split("/")
                transaction_id = parts[4]
                body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
                if transaction_id in plane.fail_with:
                    return self.reply(plane.fail_with[transaction_id], {"error": "conflict: event timestamp is outside the safe Stripe backfill horizon"})
                plane.resolved.append((transaction_id, body))
                self.reply(200, {"transactionId": transaction_id, "resolution": body["action"]})

        self.server = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = f"http://127.0.0.1:{self.server.server_address[1]}"
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self):
        self.server.shutdown()
        self.server.server_close()


def seeded_issue(n, window, kind="sandbox_cpu_seconds", code="invalid_request_error"):
    # bex-api writes times in its own zone: Z on production, an offset on a
    # laptop. Every fifth issue carries one, so the order and the horizon must
    # be read from the instant, not the string.
    stamp = window.strftime("%Y-%m-%dT%H:%M:%SZ")
    if n % 5 == 0:
        stamp = window.astimezone(dt.timezone(dt.timedelta(hours=-8))).isoformat()
    return {
        "transactionId": f"tx{n:05d}",
        "workspaceId": f"tea-private{n:05d}",
        "resourceKind": "sandbox",
        "serviceId": f"sbx-private{n:05d}",
        "kind": kind,
        "windowStart": stamp,
        "eventName": "sandbox_compute_seconds",
        "issueKind": "permanent_reject",
        "errorCode": code,
        "errorMessage": "The value in the event payload can have at most 15 digits",
    }


class RepairAllTest(unittest.TestCase):
    """w9/m1191 t003: repair-all works a whole reject class, oldest first."""

    def setUp(self):
        now = dt.datetime.now(dt.timezone.utc).replace(minute=0, second=0, microsecond=0)
        horizon = now - dt.timedelta(days=34)
        issues = []
        # 250 sandbox rejects, seeded newest first so the script must sort:
        # 240 inside the horizon, 6 past it, and 4 within the hour before it,
        # which an hourly emitter run could no longer pick up.
        for n in range(240):
            kind = "sandbox_cpu_seconds" if n % 2 else "sandbox_memory_gb_seconds"
            issues.append(seeded_issue(n, now - dt.timedelta(days=2, hours=n), kind))
        for n in range(240, 246):
            issues.append(seeded_issue(n, horizon - dt.timedelta(hours=n - 239)))
        for n in range(246, 250):
            issues.append(seeded_issue(n, horizon + dt.timedelta(minutes=30)))
        # Another class: never touched by a sandbox repair.
        issues.append(seeded_issue(250, now - dt.timedelta(days=3), "egress_bytes", "parameter_invalid"))
        self.plane = FakeControlPlane(issues)
        self.addCleanup(self.plane.close)
        self.retryable = sorted(
            issues[:240],
            key=lambda i: (dt.datetime.fromisoformat(i["windowStart"].replace("Z", "+00:00")), i["transactionId"]),
        )

    def run_reconcile(self, *args, **env_extra):
        env = os.environ.copy()
        for name in ("APPLY", "BEX_STRIPE_SECRET_KEY", "BEX_STRIPE_ALLOW_LIVE_REPAIR", "BEX_STRIPE_ALLOW_LIVE"):
            env.pop(name, None)
        env.update({"BEX_CP_URL": self.plane.url, "BEX_CP_TOKEN": "offline"})
        env.update(env_extra)
        return subprocess.run(
            ["bash", str(RECONCILE), *args],
            cwd=ROOT,
            env=env,
            text=True,
            capture_output=True,
            check=False,
        )

    def repair_all(self, action="retry", **env_extra):
        return self.run_reconcile(
            "repair-all", "permanent_reject", "invalid_request_error", action, "ops", "values fitted to 15 digits", **env_extra
        )

    def test_dry_run_lists_the_class_oldest_first_without_workspace_ids(self):
        result = self.repair_all()
        self.assertEqual(0, result.returncode, result.stderr)
        out = result.stdout
        self.assertIn("open issues: 251; class permanent_reject/invalid_request_error: 250 ", out)
        self.assertIn(
            f"to retry, oldest first: 240 (windows {self.retryable[0]['windowStart']} to {self.retryable[-1]['windowStart']}; "
            "sandbox_cpu_seconds 120, sandbox_memory_gb_seconds 120)",
            out,
        )
        self.assertIn("past the retry horizon, listed for acknowledge and never retried: 10 ", out)
        for n in range(240, 250):
            self.assertIn(f"past horizon: tx{n:05d} ", out)
        self.assertIn("DRY RUN: would retry 240 issues", out)
        self.assertNotIn("tea-private", out + result.stderr)
        self.assertNotIn("sbx-private", out + result.stderr)
        self.assertEqual([], self.plane.resolved)

    def test_apply_retries_every_row_inside_the_horizon_oldest_first(self):
        result = self.repair_all(APPLY="1", BEX_STRIPE_SECRET_KEY="rk_test_offline")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn("applied: retry 240 issues", result.stdout)
        self.assertEqual([i["transactionId"] for i in self.retryable], [r[0] for r in self.plane.resolved])
        self.assertEqual(
            {"action": "retry", "actor": "ops", "reason": "values fitted to 15 digits"},
            self.plane.resolved[0][1],
        )
        # What is left of the class is exactly the rows to acknowledge.
        result = self.repair_all("acknowledge", APPLY="1", BEX_STRIPE_SECRET_KEY="rk_test_offline")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn("applied: acknowledge 10 issues", result.stdout)
        self.assertEqual({f"tx{n:05d}" for n in range(240, 250)}, {r[0] for r in self.plane.resolved[240:]})
        self.assertNotIn("tx00250", {r[0] for r in self.plane.resolved})

    def test_a_kind_filter_limits_the_class(self):
        result = self.run_reconcile(
            "repair-all", "permanent_reject", "invalid_request_error", "retry", "ops", "fitted", "sandbox_memory_gb_seconds"
        )
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn("DRY RUN: would retry 120 issues", result.stdout)

    def test_live_repair_needs_its_own_switch(self):
        refused = self.repair_all(APPLY="1", BEX_STRIPE_SECRET_KEY="rk_live_offline", BEX_STRIPE_ALLOW_LIVE="1")
        self.assertEqual(2, refused.returncode)
        self.assertIn("BEX_STRIPE_ALLOW_LIVE_REPAIR=1", refused.stderr)
        # The dry-run count is printed before the refusal.
        self.assertIn("to retry, oldest first: 240 ", refused.stdout)
        self.assertEqual([], self.plane.resolved)
        blind = self.repair_all(APPLY="1")
        self.assertEqual(2, blind.returncode)
        self.assertIn("needs BEX_STRIPE_SECRET_KEY", blind.stderr)
        self.assertEqual([], self.plane.resolved)
        allowed = self.repair_all(APPLY="1", BEX_STRIPE_SECRET_KEY="rk_live_offline", BEX_STRIPE_ALLOW_LIVE_REPAIR="1")
        self.assertEqual(0, allowed.returncode, allowed.stderr)
        self.assertEqual(240, len(self.plane.resolved))

    def test_stops_at_the_first_unexpected_answer(self):
        self.plane.fail_with[self.retryable[2]["transactionId"]] = 409
        result = self.repair_all(APPLY="1", BEX_STRIPE_SECRET_KEY="rk_test_offline")
        self.assertEqual(1, result.returncode)
        self.assertIn("answered 409", result.stderr)
        self.assertIn("stopped after 2", result.stderr)
        self.assertEqual([i["transactionId"] for i in self.retryable[:2]], [r[0] for r in self.plane.resolved])

    def test_an_ambiguous_row_is_never_retried(self):
        result = self.run_reconcile("repair-all", "stamp_ambiguity", "dedupe_window_elapsed", "retry", "ops", "no")
        self.assertEqual(2, result.returncode)
        self.assertIn("only a permanent_reject can be retried", result.stderr)

    def test_issues_and_repair_page_past_the_first_page(self):
        now = dt.datetime.now(dt.timezone.utc).replace(minute=0, second=0, microsecond=0)
        self.plane.issues = [seeded_issue(n, now - dt.timedelta(days=2, minutes=n)) for n in range(1100)]
        result = self.run_reconcile("issues")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertEqual(1100, len(json.loads(result.stdout)["issues"]))
        result = self.run_reconcile("repair", "tx01099", "acknowledge", "ops", "found past 500")
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn("DRY RUN: would action=acknowledge transaction=tx01099", result.stdout)


if __name__ == "__main__":
    unittest.main()
