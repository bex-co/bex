"""Offline contract tests for scripts/stripe-billing-secret.sh."""

import base64
import json
import os
import subprocess
import tempfile
import unittest
from pathlib import Path


SCRIPT = Path(__file__).with_name("stripe-billing-secret.sh")

# Answers for the Deployment in $STUB_DEPLOYMENT and records each call, and the
# Secret that is applied.
KUBECTL = """#!/usr/bin/env bash
echo "$*" >>"$STUB_CALLS"
case "$*" in
  *" get deployment/bex-api -o json") cat "$STUB_DEPLOYMENT" ;;
  "apply -f -") cat >"$STUB_SECRET" ;;
  *" rollout "*) ;;
  *) echo "stub kubectl: unexpected call: $*" >&2; exit 99 ;;
esac
"""
LIVE = {
    "BEX_STRIPE_SECRET_KEY": "rk_live_offline_fixture",
    "BEX_STRIPE_PUBLISHABLE_KEY": "pk_live_offline_fixture",
    "BEX_STRIPE_ALLOW_LIVE": "1",
}
SETTINGS = {
    "BEX_STRIPE_EPOCH": "2026-09-01T00:00:00Z",
    "BEX_STRIPE_PORTAL_CONFIGURATION_ID": "bpc_offline_fixture",
}


class StripeBillingSecretTest(unittest.TestCase):
    def run_secret(self, extra=None, settings=None):
        """Run the installer against a bex-api with these env entries."""
        settings = self.literals(SETTINGS) if settings is None else settings
        env = {k: v for k, v in os.environ.items() if not k.startswith(("BEX_", "DRY_RUN"))}
        env.update(
            {
                "BEX_STRIPE_ENV_FILE": "/dev/null",
                "BEX_STRIPE_SECRET_KEY": "rk_test_offline_fixture",
                "BEX_STRIPE_PUBLISHABLE_KEY": "pk_test_offline_fixture",
                "BEX_STRIPE_WEBHOOK_SECRET": "whsec_offline_fixture",
            }
        )
        env.update(extra or {})
        with tempfile.TemporaryDirectory() as tmp:
            stubs = Path(tmp)
            calls, secret = stubs / "calls", stubs / "secret"
            calls.touch()
            secret.touch()
            (stubs / "kubectl").write_text(KUBECTL)
            (stubs / "kubectl").chmod(0o755)
            container = {"name": "api", "env": settings}
            (stubs / "deployment").write_text(
                json.dumps({"spec": {"template": {"spec": {"containers": [container]}}}})
            )
            env.update(
                PATH=f"{tmp}:{env['PATH']}",
                STUB_CALLS=str(calls),
                STUB_SECRET=str(secret),
                STUB_DEPLOYMENT=str(stubs / "deployment"),
            )
            result = subprocess.run(
                ["bash", str(SCRIPT)], capture_output=True, text=True, env=env, check=False
            )
            self.calls, self.secret = calls.read_text(), secret.read_text()
        for value in ("whsec_offline_fixture", env["BEX_STRIPE_SECRET_KEY"]):
            self.assertNotIn(value, result.stdout + result.stderr + self.calls)
        return result

    @staticmethod
    def literals(settings):
        return [{"name": name, "value": value} for name, value in settings.items()]

    def refused(self, result, message):
        self.assertNotEqual(0, result.returncode)
        self.assertIn(message, result.stderr)
        self.assertNotIn("apply", self.calls)

    def test_dry_run_names_the_credentials_and_the_epoch_and_changes_nothing(self):
        result = self.run_secret({"DRY_RUN": "1"})
        self.assertEqual(0, result.returncode, result.stderr)
        self.assertIn(
            "(keys: BEX_STRIPE_SECRET_KEY BEX_STRIPE_PUBLISHABLE_KEY BEX_STRIPE_WEBHOOK_SECRET)",
            result.stdout,
        )
        self.assertIn(f"mode=test epoch={SETTINGS['BEX_STRIPE_EPOCH']}", result.stdout)
        self.assertEqual("-n bex-system get deployment/bex-api -o json\n", self.calls)

    def test_publishable_key_is_required_and_matches_the_mode(self):
        self.refused(self.run_secret({"BEX_STRIPE_PUBLISHABLE_KEY": ""}), "BEX_STRIPE_PUBLISHABLE_KEY is missing")
        self.refused(
            self.run_secret({"BEX_STRIPE_PUBLISHABLE_KEY": "pk_live_offline_fixture"}), "test/live mode"
        )

    def test_live_key_is_refused_without_separate_opt_in(self):
        self.refused(
            self.run_secret({**LIVE, "BEX_STRIPE_ALLOW_LIVE": "0"}),
            "live restricted keys are refused by default",
        )

    def test_installs_the_credentials_alone_and_names_the_epoch_in_force(self):
        # A policy left in .env must not reach the Secret: the manifest has it.
        stale = {"BEX_REQUIRE_PAYMENT_METHOD": "0", "BEX_STRIPE_EPOCH": "2026-01-01T00:00:00Z"}
        result = self.run_secret({**LIVE, **stale})
        self.assertEqual(0, result.returncode, result.stderr)
        head, _, data = self.secret.partition("\ndata:\n")
        self.assertIn("  name: bex-stripe\n  namespace: bex-system\n", head)
        self.assertEqual(
            {
                "BEX_STRIPE_SECRET_KEY": LIVE["BEX_STRIPE_SECRET_KEY"],
                "BEX_STRIPE_PUBLISHABLE_KEY": LIVE["BEX_STRIPE_PUBLISHABLE_KEY"],
                "BEX_STRIPE_WEBHOOK_SECRET": "whsec_offline_fixture",
            },
            {
                name: base64.b64decode(value).decode()
                for name, value in (line.strip().split(": ") for line in data.splitlines())
            },
        )
        self.assertIn(f"from {SETTINGS['BEX_STRIPE_EPOCH']} on", result.stdout)
        self.assertIn("rollout restart deployment/bex-api", self.calls)

    def test_a_key_waits_for_the_export_floor_to_be_deployed(self):
        # A Deployment from before api-settings.yaml reads the floor from the
        # Secret this script would write without it.
        from_secret = [{"name": "BEX_STRIPE_EPOCH", "valueFrom": {"secretKeyRef": {"name": "bex-stripe"}}}]
        for settings in ([], from_secret):
            with self.subTest(settings=settings):
                self.refused(self.run_secret({}, settings), "no BEX_STRIPE_EPOCH of its own")

    def test_live_key_requires_the_scoped_portal_configuration(self):
        # w4/m81 t003: the account-default portal allows subscription
        # cancellation, so live without a bpc_* must fail closed.
        epoch = self.literals({"BEX_STRIPE_EPOCH": SETTINGS["BEX_STRIPE_EPOCH"]})
        self.refused(self.run_secret(LIVE, epoch), "BEX_STRIPE_PORTAL_CONFIGURATION_ID")
        test_mode = self.run_secret({}, epoch)
        self.assertEqual(0, test_mode.returncode, test_mode.stderr)


if __name__ == "__main__":
    unittest.main()
