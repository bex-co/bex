"""Offline contract tests for scripts/stripe-billing-setup.py."""

import importlib.util
from decimal import Decimal
from pathlib import Path
from unittest import TestCase, main, mock


SCRIPT = Path(__file__).with_name("stripe-billing-setup.py")
SPEC = importlib.util.spec_from_file_location("stripe_billing_setup", SCRIPT)
SETUP = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(SETUP)


def portal_config(updates=("address", "name", "tax_id")):
    """A portal configuration as Stripe returns it, bex's by default."""
    return {
        "id": "bpc_test",
        "features": {
            "payment_method_update": {"enabled": True},
            "invoice_history": {"enabled": True},
            "customer_update": {"enabled": True, "allowed_updates": list(updates)},
            "subscription_cancel": {"enabled": False},
            "subscription_update": {"enabled": False},
        },
    }


class StripeBillingSetupTest(TestCase):
    def test_stripe_rejects_api_error_json_even_when_cli_exits_zero(self):
        result = mock.Mock(returncode=0, stdout='{"error":{"message":"denied"}}', stderr="")
        with mock.patch.object(SETUP.subprocess, "run", return_value=result):
            with self.assertRaisesRegex(RuntimeError, "denied"):
                SETUP.stripe("post", "/anything")

    def test_list_all_follows_cursor(self):
        with mock.patch.object(
            SETUP,
            "stripe",
            side_effect=[
                {"data": [{"id": "one"}], "has_more": True},
                {"data": [{"id": "two"}], "has_more": False},
            ],
        ) as stripe:
            self.assertEqual([{"id": "one"}, {"id": "two"}], SETUP.list_all("coupons"))
            self.assertEqual(
                mock.call("coupons", "list", "--limit", "100", "-d", "starting_after=one"),
                stripe.call_args_list[1],
            )

    def test_pricing_catalog_has_expected_paid_dimensions(self):
        dimensions = SETUP.parse_pricing()
        names = {name for name, _, _ in dimensions}
        self.assertEqual(20, len(dimensions))
        self.assertIn("instance_seconds.service.starter", names)
        self.assertIn("instance_seconds.postgres.basic-1gb", names)
        for tier in ("1c-2g", "pro-4gb", "basic-4gb"):  # w2/m171 HA-eligible plans
            self.assertIn(f"instance_seconds.postgres.{tier}", names)
        self.assertIn("key_value_cost_microusd", names)  # every KV tier (w5/m266 D5)
        self.assertFalse(any(name.startswith("instance_seconds.key_value.") for name in names))
        self.assertIn("egress_gib", names)
        self.assertIn("build_seconds", names)
        self.assertIn("storage_gb_hours", names)
        self.assertIn("disk_gb_hours", names)
        self.assertIn("sandbox_compute_seconds", names)
        self.assertIn("sandbox_snapshot_gb_hours", names)  # w22/m313
        self.assertIn("custom_domain_hours", names)  # w7/m429: domains beyond the plan
        self.assertNotIn("custom_domain_seconds", names)
        # w22/m314: a sandbox billed on use rides the sandbox_compute_seconds
        # meter; the catalog is at 20 items, so sandboxUsage adds none.
        self.assertNotIn("sandbox_memory_gb_hours", names)
        self.assertNotIn("sandbox_memory_gb_seconds", names)
        self.assertNotIn("sandbox_cpu_seconds", names)
        self.assertFalse(any(name.endswith(".free") for name in names))

    def test_agent_model_bills_through_one_cost_meter(self):
        dims = {name: cents for name, _, cents in SETUP.parse_pricing()
                if name.startswith("agent_model_")}
        self.assertEqual({"agent_model_cost_microusd": Decimal("0.000100000000")}, dims)
        sheet = SETUP.PRICING.read_text()
        self.assertIn("  markup: 1.30\n", sheet)
        unpriced = sheet.replace("  markup: 1.30\n", "  markup: 0\n")
        self.assertFalse(any(name.startswith("agent_model_") for name, _, _ in SETUP.parse_pricing(unpriced)))

    def test_custom_domains_bill_per_domain_hour(self):
        # w7/m429: the dimension exists only while pricing.yaml prices it, and
        # rebases seconds to hours exactly as billing/stripe.go does.
        dims = {name: cents for name, _, cents in SETUP.parse_pricing()}
        rate = SETUP.dec("0.000000066590563165905631659056")
        self.assertEqual(SETUP.q12(rate * SETUP.SECONDS_PER_HOUR * 100), dims["custom_domain_hours"])
        sheet = SETUP.PRICING.read_text()
        self.assertIn("customDomains:\n  usdPerDomainSecond: 0.000000066590563165905631659056", sheet)
        without = sheet.replace("customDomains:\n  usdPerDomainSecond:", "customDomains:\n  unknownKey:")
        self.assertNotIn("custom_domain_hours", {name for name, _, _ in SETUP.parse_pricing(without)})

    def test_key_value_bills_through_one_cost_meter(self):
        dims = {name: cents for name, _, cents in SETUP.parse_pricing() if "key_value" in name}
        self.assertEqual({"key_value_cost_microusd": Decimal("0.000100000000")}, dims)

    def test_workspace_plan_fees_are_not_usage_meters(self):
        names = {name for name, _, _ in SETUP.parse_pricing()}
        self.assertEqual(20, len(names))
        self.assertTrue(all("workspace" not in name for name in names))
        sheet = SETUP.PRICING.read_text()
        self.assertIn("usdPerMonth: 17.50", sheet)
        self.assertIn("usdPerMonth: 349.30", sheet)

    def test_pricing_catalog_rates_match_published_units(self):
        dimensions = {name: cents for name, _, cents in SETUP.parse_pricing()}
        month_seconds = Decimal(730 * 60 * 60)
        monthly = {
            "instance_seconds.service.starter": "4.90",
            "instance_seconds.service.standard": "17.50",
            "instance_seconds.service.pro": "59.50",
            "instance_seconds.service.pro-plus": "122.50",
            "instance_seconds.service.pro-max": "157.50",
            "instance_seconds.service.pro-ultra": "315.00",
            "instance_seconds.postgres.basic-256mb": "4.20",
            "instance_seconds.postgres.basic-1gb": "13.30",
            "instance_seconds.postgres.1c-2g": "28.00",
            "instance_seconds.postgres.pro-4gb": "38.50",
            "instance_seconds.postgres.basic-4gb": "52.50",
        }
        for name, want in monthly.items():
            with self.subTest(name=name):
                dollars = dimensions[name] * month_seconds / Decimal(100)
                self.assertEqual(Decimal(want), dollars.quantize(Decimal("0.01")))

        self.assertEqual(Decimal("1.5"), dimensions["egress_gib"])
        build_dollars_per_minute = dimensions["build_seconds"] * Decimal(60) / Decimal(100)
        self.assertEqual(
            Decimal("0.0035"),
            build_dollars_per_minute.quantize(Decimal("0.0001")),
        )
        storage_dollars_per_month = dimensions["storage_gb_hours"] * Decimal(730) / Decimal(100)
        self.assertEqual(
            Decimal("0.21"),
            storage_dollars_per_month.quantize(Decimal("0.01")),
        )
        # w7/m429: a custom domain beyond the plan's included count is $0.175 a
        # domain-month (Render's $0.25 × 0.70), billed per domain-hour.
        domain_dollars_per_month = dimensions["custom_domain_hours"] * Decimal(730) / Decimal(100)
        self.assertEqual(
            Decimal("0.175"),
            domain_dollars_per_month.quantize(Decimal("0.001")),
        )
        sandbox_dollars_per_vcpu_hour = (
            dimensions["sandbox_compute_seconds"] * Decimal(1000 * 3600) / Decimal(100)
        )
        self.assertEqual(
            Decimal("0.0895"),
            sandbox_dollars_per_vcpu_hour.quantize(Decimal("0.0001")),
        )

    def test_existing_matching_price_is_reused(self):
        price = {
            "id": "price_1",
            "currency": "usd",
            "type": "recurring",
            "unit_amount_decimal": "1.5",
            "recurring": {
                "interval": "month",
                "usage_type": "metered",
                "meter": "mtr_1",
            },
        }
        with mock.patch.object(SETUP, "existing_price", return_value=price), \
                mock.patch.object(SETUP, "stripe") as stripe:
            self.assertEqual(
                "exists",
                SETUP.ensure_price("egress_gib", "egress", Decimal("1.5"), "mtr_1"),
            )
            stripe.assert_not_called()

    def test_existing_mismatched_price_fails_closed(self):
        price = {
            "id": "price_stale",
            "currency": "usd",
            "type": "recurring",
            "unit_amount_decimal": "2",
            "recurring": {
                "interval": "month",
                "usage_type": "metered",
                "meter": "mtr_1",
            },
        }
        with mock.patch.object(SETUP, "existing_price", return_value=price):
            with self.assertRaisesRegex(RuntimeError, "does not match"):
                SETUP.ensure_price("egress_gib", "egress", Decimal("1.5"), "mtr_1")

    def test_comp_coupon_is_idempotent_and_validated(self):
        coupon = {
            "id": SETUP.COMP_COUPON_ID,
            "valid": True,
            "percent_off": 100.0,
            "duration": "forever",
        }
        with mock.patch.object(SETUP, "stripe") as stripe:
            self.assertEqual(
                "exists", SETUP.ensure_comp_coupon({SETUP.COMP_COUPON_ID: coupon})
            )
            stripe.assert_not_called()

        coupon["percent_off"] = 50
        with self.assertRaisesRegex(RuntimeError, "not a valid"):
            SETUP.ensure_comp_coupon({SETUP.COMP_COUPON_ID: coupon})

    def test_comp_coupon_is_created_once(self):
        coupons = {}
        with mock.patch.object(
            SETUP,
            "stripe",
            return_value={
                "id": SETUP.COMP_COUPON_ID,
                "valid": True,
                "percent_off": 100.0,
                "duration": "forever",
            },
        ) as stripe:
            self.assertEqual("created", SETUP.ensure_comp_coupon(coupons))
            self.assertIn(SETUP.COMP_COUPON_ID, coupons)
            stripe.assert_called_once()

    def test_tax_gate_requires_both_inputs_and_a_matching_test_registration(self):
        with self.assertRaisesRegex(RuntimeError, "supplied together"):
            SETUP.validate_tax_gate("txcd_10000000", None, False)

        with mock.patch.object(
            SETUP,
            "stripe",
            return_value={"data": [{"id": "taxreg_live", "livemode": True}]},
        ):
            with self.assertRaisesRegex(RuntimeError, "no active test-mode"):
                SETUP.validate_tax_gate("txcd_10000000", "exclusive", False)

        with mock.patch.object(
            SETUP,
            "stripe",
            return_value={"data": [{"id": "taxreg_test", "livemode": False}]},
        ):
            self.assertEqual(
                1,
                SETUP.validate_tax_gate("txcd_10000000", "exclusive", False),
            )

    def test_portal_configuration_is_scoped_and_idempotent(self):
        with mock.patch.object(SETUP, "list_all", return_value=[]), mock.patch.object(
            SETUP,
            "stripe",
            return_value=portal_config(),
        ) as stripe:
            self.assertEqual(
                ("bpc_test", "created"),
                SETUP.ensure_portal_configuration("https://dashboard.bex.co/"),
            )
            args = stripe.call_args.args
            self.assertEqual(("billing_portal", "configurations", "create"), args[:3])
            self.assertIn("default_return_url=https://dashboard.bex.co/usage", args)
            self.assertIn("features[payment_method_update][enabled]=true", args)
            self.assertIn("features[subscription_cancel][enabled]=false", args)
            # w6/m627: the billing email is changed only through bex.
            updates = [a for a in args if a.startswith("features[customer_update][allowed_updates]")]
            self.assertEqual(
                [
                    "features[customer_update][allowed_updates][0]=address",
                    "features[customer_update][allowed_updates][1]=name",
                    "features[customer_update][allowed_updates][2]=tax_id",
                ],
                updates,
            )

        existing = {"id": "bpc_test", "metadata": {SETUP.PORTAL_METADATA_KEY: "true"}}
        with mock.patch.object(SETUP, "list_all", return_value=[existing]), mock.patch.object(
            SETUP,
            "stripe",
            return_value=portal_config(),
        ) as stripe:
            self.assertEqual(
                ("bpc_test", "exists"),
                SETUP.ensure_portal_configuration("https://dashboard.bex.co"),
            )
            self.assertEqual(
                ("billing_portal", "configurations", "update", "bpc_test"),
                stripe.call_args.args[:4],
            )

    def test_webhook_endpoint_created_with_pinned_version_and_secret_file(self):
        # w4/m81 t004: creation pins the API version + the exact handled events and
        # writes the one-time signing secret to a mode-0600 file, never stdout.
        import os
        import tempfile

        with tempfile.TemporaryDirectory() as tmp:
            with mock.patch.object(SETUP, "WEBHOOK_SECRET_DIR", Path(tmp)), mock.patch.object(
                SETUP, "list_all", return_value=[]
            ), mock.patch.object(
                SETUP,
                "stripe",
                return_value={"id": "we_new", "secret": "whsec_fixture"},
            ) as stripe:
                endpoint_id, status = SETUP.ensure_webhook_endpoint(
                    "https://api.bex.co/v1/webhooks/stripe", live=False
                )
                self.assertEqual("we_new", endpoint_id)
                self.assertIn("created", status)
                self.assertNotIn("whsec_fixture", status)
                args = stripe.call_args.args
                self.assertEqual(("webhook_endpoints", "create"), args[:2])
                self.assertIn(f"api_version={SETUP.WEBHOOK_API_VERSION}", args)
                for i, event in enumerate(SETUP.WEBHOOK_EVENTS):
                    self.assertIn(f"enabled_events[{i}]={event}", args)
            secret_file = Path(tmp) / "stripe-webhook-secret-test.env"
            self.assertEqual(
                "BEX_STRIPE_WEBHOOK_SECRET=whsec_fixture\n", secret_file.read_text()
            )
            self.assertEqual(0o600, os.stat(secret_file).st_mode & 0o777)

    def test_webhook_events_include_dispute(self):
        # ADR091 D10.1: a dispute holds the agent-model trust tier at T0 until
        # it is won, so the endpoint must deliver its creation and closure.
        self.assertIn("charge.dispute.created", SETUP.WEBHOOK_EVENTS)
        self.assertIn("charge.dispute.closed", SETUP.WEBHOOK_EVENTS)
        # ADR091 D10.2–D10.3: voided, written-off and threshold invoices.
        for event in ("invoice.voided", "invoice.marked_uncollectible", "invoice.created"):
            self.assertIn(event, SETUP.WEBHOOK_EVENTS)
        self.assertEqual(len(SETUP.WEBHOOK_EVENTS), len(set(SETUP.WEBHOOK_EVENTS)))

    def test_webhook_endpoint_is_idempotent_and_refuses_drift(self):
        matching = {
            "id": "we_ok",
            "url": "https://api.bex.co/v1/webhooks/stripe",
            "status": "enabled",
            "api_version": SETUP.WEBHOOK_API_VERSION,
            "enabled_events": list(reversed(SETUP.WEBHOOK_EVENTS)),
        }
        with mock.patch.object(SETUP, "list_all", return_value=[matching]), mock.patch.object(
            SETUP, "stripe"
        ) as stripe:
            self.assertEqual(
                ("we_ok", "exists"),
                SETUP.ensure_webhook_endpoint("https://api.bex.co/v1/webhooks/stripe", live=False),
            )
            stripe.assert_not_called()

        for drifted in (
            {**matching, "api_version": "2020-08-27"},
            {**matching, "enabled_events": SETUP.WEBHOOK_EVENTS[:-1]},
        ):
            with mock.patch.object(SETUP, "list_all", return_value=[drifted]):
                with self.assertRaisesRegex(RuntimeError, "drifted"):
                    SETUP.ensure_webhook_endpoint(
                        "https://api.bex.co/v1/webhooks/stripe", live=False
                    )

    def test_webhook_endpoint_matches_its_receiver_whatever_the_query(self):
        # w9/m1193: a rotated endpoint carries ?version=; the plain URL finds
        # it, and two enabled endpoints on one receiver (a rotation left half
        # done) fail the run, since bex-api verifies one signing secret.
        rotated = {
            "id": "we_rotated",
            "url": f"https://api.bex.co/v1/webhooks/stripe?version={SETUP.WEBHOOK_API_VERSION}",
            "status": "enabled",
            "api_version": SETUP.WEBHOOK_API_VERSION,
            "enabled_events": list(SETUP.WEBHOOK_EVENTS),
        }
        other_receiver = {**rotated, "id": "we_other", "url": "https://shop.example.com/v1/webhooks/stripe"}
        disabled_old = {**rotated, "id": "we_old", "url": "https://api.bex.co/v1/webhooks/stripe",
                        "status": "disabled", "api_version": "2020-08-27"}
        with mock.patch.object(SETUP, "list_all", return_value=[other_receiver, disabled_old, rotated]), \
                mock.patch.object(SETUP, "stripe") as stripe:
            self.assertEqual(
                ("we_rotated", "exists"),
                SETUP.ensure_webhook_endpoint("https://api.bex.co/v1/webhooks/stripe", live=True),
            )
            stripe.assert_not_called()
        old = {**disabled_old, "status": "enabled"}
        with mock.patch.object(SETUP, "list_all", return_value=[old, rotated]), \
                mock.patch.object(SETUP, "stripe") as stripe:
            with self.assertRaisesRegex(RuntimeError, "2 enabled webhook endpoints deliver to .*rotation"):
                SETUP.ensure_webhook_endpoint("https://api.bex.co/v1/webhooks/stripe", live=True)
            stripe.assert_not_called()

    def test_rotate_webhook_creates_the_replacement_beside_the_old_endpoint(self):
        # w9/m1193: an endpoint's api_version cannot be changed in place, so a
        # rotation adds a second endpoint at WEBHOOK_API_VERSION on the same
        # receiver, told apart by ?version=, and leaves the old one alone.
        import tempfile

        url = "https://api.bex.co/v1/webhooks/stripe"
        old = {
            "id": "we_old",
            "url": url,
            "status": "enabled",
            "api_version": "2026-01-28.dahlia",
            "enabled_events": list(SETUP.WEBHOOK_EVENTS),
        }
        with tempfile.TemporaryDirectory() as tmp:
            with mock.patch.object(SETUP, "WEBHOOK_SECRET_DIR", Path(tmp)), \
                    mock.patch.object(SETUP, "list_all", return_value=[old]), \
                    mock.patch.object(SETUP, "stripe", return_value={"id": "we_new", "secret": "whsec_fixture"}) as stripe:
                endpoint_id, status = SETUP.rotate_webhook_endpoint(url, live=True)
            self.assertEqual("we_new", endpoint_id)
            self.assertIn("beside we_old", status)
            self.assertNotIn("whsec_fixture", status)
            stripe.assert_called_once()
            args = stripe.call_args.args
            self.assertEqual(("webhook_endpoints", "create"), args[:2])
            self.assertIn(f"url={url}?version={SETUP.WEBHOOK_API_VERSION}", args)
            self.assertIn(f"api_version={SETUP.WEBHOOK_API_VERSION}", args)
            self.assertEqual(
                "BEX_STRIPE_WEBHOOK_SECRET=whsec_fixture\n",
                (Path(tmp) / "stripe-webhook-secret-live.env").read_text(),
            )

        # Nothing to rotate, nothing to rotate from, or a rotation already
        # under way: each refuses before any write.
        for endpoints, reason in (
            ([{**old, "api_version": SETUP.WEBHOOK_API_VERSION}], "nothing to rotate"),
            ([], "found 0"),
            ([old, {**old, "id": "we_new", "url": f"{url}?version={SETUP.WEBHOOK_API_VERSION}"}], "found 2"),
        ):
            with mock.patch.object(SETUP, "list_all", return_value=endpoints), \
                    mock.patch.object(SETUP, "stripe") as stripe:
                with self.assertRaisesRegex(RuntimeError, reason):
                    SETUP.rotate_webhook_endpoint(url, live=True)
                stripe.assert_not_called()

    def test_rotate_webhook_mode_touches_only_the_endpoint(self):
        with mock.patch.object(SETUP, "rotate_webhook_endpoint", return_value=("we_new", "created")) as rotate, \
                mock.patch.object(SETUP, "ensure_webhook_endpoint") as ensure, \
                mock.patch.object(SETUP, "parse_pricing") as pricing, \
                mock.patch.object(SETUP, "stripe") as stripe:
            SETUP.main(live=True, webhook_url="https://api.bex.co/v1/webhooks/stripe", rotate_webhook=True)
            rotate.assert_called_once_with("https://api.bex.co/v1/webhooks/stripe", True)
            ensure.assert_not_called()
            pricing.assert_not_called()
            stripe.assert_not_called()
        with self.assertRaisesRegex(RuntimeError, "needs --webhook-url"):
            SETUP.main(rotate_webhook=True)

    def test_webhook_endpoint_add_missing_events_only_appends(self):
        # w2/070: the repair appends what the endpoint lacks and keeps the rest.
        url = "https://api.bex.co/v1/webhooks/stripe"
        lacking = {
            "id": "we_ok",
            "url": url,
            "status": "enabled",
            "api_version": SETUP.WEBHOOK_API_VERSION,
            "enabled_events": [e for e in SETUP.WEBHOOK_EVENTS if e != "customer.updated"],
        }
        with mock.patch.object(SETUP, "list_all", return_value=[lacking]), mock.patch.object(
            SETUP, "stripe"
        ) as stripe:
            endpoint_id, status = SETUP.ensure_webhook_endpoint(url, live=True, add_missing_events=True)
            self.assertEqual("we_ok", endpoint_id)
            self.assertIn("customer.updated", status)
            args = stripe.call_args.args
            self.assertEqual(("webhook_endpoints", "update", "we_ok"), args[:3])
            sent = sorted(a.split("=", 1)[1] for a in args if a.startswith("enabled_events["))
            self.assertEqual(sorted(SETUP.WEBHOOK_EVENTS), sent)

        # Without the flag the same endpoint is drift, and the flag never
        # repairs an extra event or a version mismatch.
        for endpoint, flag in (
            (lacking, False),
            ({**lacking, "enabled_events": lacking["enabled_events"] + ["charge.refunded"]}, True),
            ({**lacking, "api_version": "2020-08-27"}, True),
        ):
            with mock.patch.object(SETUP, "list_all", return_value=[endpoint]), mock.patch.object(
                SETUP, "stripe"
            ) as stripe:
                with self.assertRaisesRegex(RuntimeError, "drifted"):
                    SETUP.ensure_webhook_endpoint(url, live=True, add_missing_events=flag)
                stripe.assert_not_called()

    def test_add_missing_webhook_events_mode_touches_only_the_endpoint(self):
        # w2/070: the repair mode runs no catalog, portal or tax step.
        with mock.patch.object(SETUP, "ensure_webhook_endpoint", return_value=("we_ok", "updated")) as ensure, \
                mock.patch.object(SETUP, "parse_pricing") as pricing, \
                mock.patch.object(SETUP, "stripe") as stripe:
            SETUP.main(live=True, webhook_url="https://api.bex.co/v1/webhooks/stripe",
                       add_missing_webhook_events=True)
            ensure.assert_called_once_with("https://api.bex.co/v1/webhooks/stripe", True, True)
            pricing.assert_not_called()
            stripe.assert_not_called()
        with self.assertRaisesRegex(RuntimeError, "needs --webhook-url"):
            SETUP.main(add_missing_webhook_events=True)

    def test_portal_drift_names_an_email_change_and_every_other_difference(self):
        # w6/m627: a configuration that still lets a customer change the email
        # drifts, and so does one that lets them cancel the Subscription.
        self.assertEqual([], SETUP.portal_drift(portal_config()))
        drift = SETUP.portal_drift(portal_config(updates=["address", "email", "name", "tax_id"]))
        self.assertEqual(1, len(drift))
        self.assertIn("allowed_updates=['address', 'email', 'name', 'tax_id']", drift[0])
        cancel = portal_config()
        cancel["features"]["subscription_cancel"]["enabled"] = True
        self.assertEqual(["features.subscription_cancel.enabled=True want False"], SETUP.portal_drift(cancel))
        # A bare configuration lacks the three features bex turns on and the
        # allowed updates; the two it turns off are already off.
        self.assertEqual(4, len(SETUP.portal_drift({"id": "bpc_bare"})))

    def test_portal_write_that_still_drifts_fails_the_run(self):
        # Stripe answering with the old allowed updates (a write it ignored)
        # must not read as success.
        existing = {"id": "bpc_test", "metadata": {SETUP.PORTAL_METADATA_KEY: "true"}}
        with mock.patch.object(SETUP, "list_all", return_value=[existing]), mock.patch.object(
            SETUP, "stripe", return_value=portal_config(updates=["address", "email", "name", "tax_id"])
        ):
            with self.assertRaisesRegex(RuntimeError, "still drifts"):
                SETUP.ensure_portal_configuration("https://dashboard.bex.co")

    def test_check_portal_reads_only_bex_tagged_configuration(self):
        other = portal_config(updates=["email"])
        other["id"], other["metadata"] = "bpc_other_product", {}
        ours = portal_config(updates=["address", "email", "name", "tax_id"])
        ours["metadata"] = {SETUP.PORTAL_METADATA_KEY: "true"}
        with mock.patch.object(SETUP, "list_all", return_value=[other, ours]), \
                mock.patch.object(SETUP, "stripe") as stripe:
            with self.assertRaisesRegex(RuntimeError, "bpc_test drifted: .*email"):
                SETUP.main(check_portal=True)
            stripe.assert_not_called()
        ours["features"]["customer_update"]["allowed_updates"] = ["address", "name", "tax_id"]
        with mock.patch.object(SETUP, "list_all", return_value=[other, ours]), \
                mock.patch.object(SETUP, "stripe") as stripe:
            SETUP.main(check_portal=True)
            stripe.assert_not_called()
        with mock.patch.object(SETUP, "list_all", return_value=[other]):
            with self.assertRaisesRegex(RuntimeError, "found 0"):
                SETUP.main(check_portal=True)

    def test_portal_only_mode_touches_only_the_portal(self):
        with mock.patch.object(SETUP, "ensure_portal_configuration", return_value=("bpc_test", "exists")) as ensure, \
                mock.patch.object(SETUP, "ensure_webhook_endpoint") as webhook, \
                mock.patch.object(SETUP, "parse_pricing") as pricing:
            SETUP.main(live=True, dashboard_url="https://dashboard.bex.co", portal_only=True)
            ensure.assert_called_once_with("https://dashboard.bex.co")
            webhook.assert_not_called()
            pricing.assert_not_called()
            self.assertEqual(["--live"], SETUP.STRIPE_GLOBAL_ARGS)
        with self.assertRaisesRegex(RuntimeError, "needs --dashboard-url"):
            SETUP.main(portal_only=True)

    def test_portal_configuration_rejects_non_origin_urls(self):
        for url in (
            "http://dashboard.bex.co",
            "https://dashboard.bex.co/usage",
            "https://user@dashboard.bex.co",
            "https://dashboard.bex.co?next=elsewhere",
        ):
            with self.subTest(url=url), self.assertRaisesRegex(RuntimeError, "HTTPS origin"):
                SETUP.ensure_portal_configuration(url)


if __name__ == "__main__":
    main()
