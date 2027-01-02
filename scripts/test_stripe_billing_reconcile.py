"""Offline contract tests for Stripe billing reconciliation."""

import datetime as dt
import importlib.util
from pathlib import Path
from unittest import TestCase, main, mock


MODULE = Path(__file__).with_name("stripe_billing_reconcile.py")
SPEC = importlib.util.spec_from_file_location("stripe_billing_reconcile", MODULE)
RECONCILE = importlib.util.module_from_spec(SPEC)
assert SPEC.loader
SPEC.loader.exec_module(RECONCILE)


class LiveModeGateTest(TestCase):
    # w4/m81 t005: this tool is read-only, so a live key is permitted — but
    # only under the explicit BEX_STRIPE_ALLOW_LIVE=1 go-live decision, and
    # every Stripe/local object must match the key's mode.

    def test_test_key_resolves_test_mode(self):
        with mock.patch.dict(RECONCILE.os.environ, {"BEX_STRIPE_SECRET_KEY": "rk_test_x"}, clear=False):
            self.assertIs(False, RECONCILE.expected_livemode())

    def test_live_key_requires_explicit_opt_in(self):
        env = {"BEX_STRIPE_SECRET_KEY": "rk_live_x", "BEX_STRIPE_ALLOW_LIVE": ""}
        with mock.patch.dict(RECONCILE.os.environ, env, clear=False):
            with self.assertRaisesRegex(RuntimeError, "BEX_STRIPE_ALLOW_LIVE"):
                RECONCILE.expected_livemode()
        env["BEX_STRIPE_ALLOW_LIVE"] = "1"
        with mock.patch.dict(RECONCILE.os.environ, env, clear=False):
            self.assertIs(True, RECONCILE.expected_livemode())

    def test_non_stripe_key_is_refused(self):
        with mock.patch.dict(RECONCILE.os.environ, {"BEX_STRIPE_SECRET_KEY": "sk_something"}, clear=False):
            with self.assertRaisesRegex(RuntimeError, "rk_test_"):
                RECONCILE.expected_livemode()

    def test_stripe_json_refuses_cross_mode_objects(self):
        result = mock.Mock(returncode=0, stdout='{"livemode": true, "data": []}', stderr="")
        with mock.patch.dict(RECONCILE.os.environ, {"BEX_STRIPE_SECRET_KEY": "rk_test_x"}, clear=False):
            with mock.patch.object(RECONCILE.subprocess, "run", return_value=result):
                with self.assertRaisesRegex(RuntimeError, "refusing"):
                    RECONCILE.stripe_json(["get", "/v1/billing/meters"])


def row(kind, quantity, event, state="emitted", transaction="tx-1", tier=None):
    out = {
        "kind": kind,
        "quantity": quantity,
        "eventName": event,
        "state": state,
        "transactionId": transaction,
    }
    if tier is not None:
        out["tier"] = tier
    return out


class ReconcileTest(TestCase):
    def test_normalization_matches_stripe_twelve_decimal_payload(self):
        self.assertEqual(
            "1.423845122568",
            str(RECONCILE.normalized_value(row("egress_bytes", 1528842059, "egress_gib"))),
        )
        self.assertEqual(
            "0.000277777778",
            str(RECONCILE.normalized_value(row("storage_gb_seconds", 1, "storage_gb_hours"))),
        )

    def test_meter_values_keep_to_15_significant_digits(self):
        # w2/m1177: Stripe refuses more than 15 significant digits. These are
        # the exporter's own outputs (pricing.StripeMeterDecimal) for the same
        # quantities; pricing_test.go pins the same literals.
        for kind, quantity, want in [
            ("sandbox_cpu_seconds", 9, "8446.92737430168"),
            ("sandbox_cpu_seconds", 238, "223374.301675978"),
            ("sandbox_memory_gb_seconds", 4178, "620864.804469274"),
            ("sandbox_cpu_seconds", 87, "81653.6312849162"),
            ("sandbox_cpu_seconds", 28800, "27030167.5977654"),
            ("sandbox_memory_gb_seconds", 57600, "8559553.0726257"),
        ]:
            with self.subTest(kind=kind, quantity=quantity):
                got = RECONCILE.normalized_value(row(kind, quantity, "sandbox_compute_seconds"))
                self.assertEqual(RECONCILE.Decimal(want), got)
        self.assertEqual(
            RECONCILE.Decimal("1000"),
            RECONCILE.meter_value(RECONCILE.Decimal("999.9999999999995")),
        )
        self.assertEqual(
            RECONCILE.Decimal("10240.0000000009"),
            RECONCILE.meter_value(RECONCILE.Decimal("10240.00000000093132")),
        )
        self.assertEqual(
            RECONCILE.Decimal("0.333333333333"),
            RECONCILE.meter_value(RECONCILE.Decimal(1) / RECONCILE.Decimal(3)),
        )

    def test_sandbox_rows_match_stripe_double_precision_sums(self):
        # A CPU row and a memory row on the one weighted meter: Stripe sums in
        # double precision and may differ from the exact sum in the last digits.
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [
                row("sandbox_cpu_seconds", 238, "sandbox_compute_seconds", transaction="tx-1"),
                row("sandbox_memory_gb_seconds", 4178, "sandbox_compute_seconds", transaction="tx-2"),
            ],
        }
        exact = RECONCILE.Decimal("223374.301675978") + RECONCILE.Decimal("620864.804469274")
        result = RECONCILE.compare(local, {"sandbox_compute_seconds": str(exact + RECONCILE.Decimal("0.0004"))}, [])
        self.assertNotIn("quantity_mismatch", {p["type"] for p in result["problems"]})
        result = RECONCILE.compare(local, {"sandbox_compute_seconds": str(exact + RECONCILE.Decimal("5"))}, [])
        self.assertIn("quantity_mismatch", {p["type"] for p in result["problems"]})

    def test_meter_values_round_as_the_exporter_fits_them(self):
        # w9/m1191: the exporter fits every value to 15 digits
        # (fitMeterValue over pricing.StripeMeterDecimal), so a summary of
        # fitted values compares with fitted values. The expected strings are
        # the Go exporter's own (TestFitMeterValue).
        for value, want in [
            ("223374.301675977651", "223374.301675978"),
            ("1234.567890123456", "1234.56789012346"),
            ("0.000000000931", "0.000000000931"),
            ("999999.9999999999", "1000000"),
            ("99999999999999.95", "100000000000000"),
        ]:
            with self.subTest(value=value):
                got = RECONCILE.meter_value(RECONCILE.Decimal(value))
                self.assertEqual(RECONCILE.Decimal(want), got)
                self.assertEqual(want, format(got.normalize(), "f"))
        # 3 TiB in an hour: 3072 GiB is 4 digits, so 11 decimals are left.
        self.assertEqual(
            RECONCILE.Decimal("3072.00000093132"),
            RECONCILE.normalized_value(row("egress_bytes", 3 * 1024**4 + 1000, "egress_gib")),
        )

    def test_capacity_rows_rebase_like_used_bytes(self):
        # w4/m713: a Postgres's provisioned capacity exports on storage_gb_hours
        # rebased as GB-seconds/3600, exactly like the used bytes it replaces.
        # A full hour of 10 GB held is 36,000 GB-seconds and must reconcile as
        # the 10 GB-hours Stripe aggregates, not as 36,000 of them.
        self.assertEqual(
            RECONCILE.Decimal("10"),
            RECONCILE.normalized_value(row("storage_capacity_gb_seconds", 36000, "storage_gb_hours")),
        )
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [row("storage_capacity_gb_seconds", 36000, "storage_gb_hours")],
        }
        result = RECONCILE.compare(
            local,
            {"storage_gb_hours": "10"},
            [{"lookupKey": "storage_gb_hours", "quantity": 10, "amount": 21, "currency": "usd", "unitAmountDecimal": "2.1"}],
        )
        self.assertTrue(result["ok"], result)

    def test_disk_rows_rebase_like_storage(self):
        # A service disk's provisioned capacity exports on disk_gb_hours
        # rebased as GB-seconds/3600, exactly like the storage kinds (ADR082
        # D8/D9). A full hour of 10 GB held is 36,000 GB-seconds and must
        # reconcile as the 10 disk_gb_hours Stripe aggregates, not 36,000 of
        # them — otherwise every workspace with a disk fails `report` with a
        # quantity, invoice quantity and invoice amount mismatch.
        self.assertEqual(
            RECONCILE.Decimal("10"),
            RECONCILE.normalized_value(row("disk_gb_seconds", 36000, "disk_gb_hours")),
        )
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [row("disk_gb_seconds", 36000, "disk_gb_hours")],
        }
        result = RECONCILE.compare(
            local,
            {"disk_gb_hours": "10"},
            [{"lookupKey": "disk_gb_hours", "quantity": 10, "amount": 21, "currency": "usd", "unitAmountDecimal": "2.1"}],
        )
        self.assertTrue(result["ok"], result)

    def test_every_rebased_kind_matches_its_meter(self):
        # The exporter rebases every per-second kind onto its hourly meter
        # (stripeMeterEvent's scaleDown(..., secondsPerHour)); the script must
        # rebase the same set, or a clean hour reads 3,600x. Each row below is
        # one hour at one unit and must normalize to exactly one meter unit.
        for kind, event in [
            ("storage_gb_seconds", "storage_gb_hours"),
            ("storage_capacity_gb_seconds", "storage_gb_hours"),
            ("disk_gb_seconds", "disk_gb_hours"),
            ("custom_domain_seconds", "custom_domain_hours"),
            ("sandbox_snapshot_gb_seconds", "sandbox_snapshot_gb_hours"),
        ]:
            with self.subTest(kind=kind):
                self.assertEqual(
                    RECONCILE.Decimal("1"),
                    RECONCILE.normalized_value(row(kind, 3600, event)),
                )

    def test_cron_rows_scale_like_the_exporter(self):
        # w4/m715: cron run time exports onto instance_seconds.service.<tier>
        # scaled by the exact rational cronRate / computeRate
        # (pricing.Sheet.CronComputeUnits), not as raw seconds. The expected
        # strings below are the Go exporter's own output for one hour per tier
        # (CronComputeUnits(tier, "3600"), fitted to Stripe's 15 digits by
        # stripeMeterEvent, w9/m1191), so this pins the script to the
        # exporter, not to itself. If the sheet's cron rates change, refresh
        # these against the exporter and keep them in agreement.
        ratios = RECONCILE.cron_compute_ratios()
        self.assertEqual(
            {"starter", "standard", "pro", "pro-plus", "pro-max", "pro-ultra"},
            set(ratios),
        )
        for tier, want in [
            ("starter", "3604.11428571498"),
            ("standard", "3658.17599999976"),
            ("pro", "3654.46588235293"),
            ("pro-plus", "3649.16571428571"),
            ("pro-max", "3651.168"),
            ("pro-ultra", "3651.168"),
        ]:
            with self.subTest(tier=tier):
                got = RECONCILE.normalized_value(
                    row("cron_instance_seconds", 3600, f"instance_seconds.service.{tier}", tier=tier)
                )
                self.assertEqual(RECONCILE.Decimal(want), got)

    def test_cron_and_web_share_one_meter_line(self):
        # Settle combines a tier's web and cron seconds on the one
        # instance_seconds.service.<tier> meter; a clean hour of both must
        # reconcile as the scaled cron units plus the raw web seconds, with
        # the shared invoice line quantity floored and the amount exact.
        ratios = RECONCILE.cron_compute_ratios()
        cron_units = RECONCILE.normalized_value(
            row("cron_instance_seconds", 3600, "instance_seconds.service.standard", tier="standard"),
            ratios,
        )
        self.assertEqual(RECONCILE.Decimal("3658.17599999976"), cron_units)
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [
                row("cron_instance_seconds", 3600, "instance_seconds.service.standard",
                    transaction="tx-cron-1", tier="standard"),
                row("instance_seconds", 3600, "instance_seconds.service.standard",
                    transaction="tx-web-1", tier="standard"),
            ],
        }
        total = cron_units + RECONCILE.Decimal(3600)
        result = RECONCILE.compare(
            local,
            {"instance_seconds.service.standard": str(total)},
            [{"lookupKey": "instance_seconds.service.standard", "quantity": 7258,
              "amount": 73, "currency": "usd", "unitAmountDecimal": "0.01"}],
        )
        self.assertTrue(result["ok"], result)

    def test_cron_row_without_a_rated_tier_compares_raw(self):
        # Free and unknown tiers never reach a meter (the exporter skips them
        # to local_zero_rate before any event is sent), so there is no scaled
        # value to compare: the raw seconds flow through and flag the row as a
        # quantity mismatch for a human, instead of crashing the report.
        self.assertEqual(
            RECONCILE.Decimal("3600"),
            RECONCILE.normalized_value(
                row("cron_instance_seconds", 3600, "local_zero_rate", tier="mystery")
            ),
        )
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [row("cron_instance_seconds", 3600, "instance_seconds.service.mystery",
                          tier="mystery")],
        }
        result = RECONCILE.compare(local, {"instance_seconds.service.mystery": "3600"}, [])
        kinds = {problem["type"] for problem in result["problems"]}
        self.assertIn("missing_invoice_line", kinds)

    def test_key_value_rows_rate_like_the_exporter(self):
        # w2/146: a paid Key Value hour exports on key_value_cost_microusd as
        # its seconds x the tier's rate in micro-USD, rounded to 6 decimals
        # (pricing.Sheet.KeyValueCostMicroUSD), not as seconds. The expected
        # strings are the Go exporter's own (TestKeyValueCostMicroUSD,
        # TestKeyValueHoursExportAsCost); refresh them with the exporter if
        # the sheet's Key Value rates change.
        self.assertNotIn("free", RECONCILE.key_value_micro_usd_rates())
        for tier, seconds, want in [
            ("starter", 3600, "9589.041096"),
            ("standard", 3600, "19178.082192"),
            ("pro_plus", 3600, "191780.821918"),
            ("pro", 2628000, "69999999.999999"),
            ("50g", 1, "199.771689"),
        ]:
            with self.subTest(tier=tier, seconds=seconds):
                got = RECONCILE.normalized_value(
                    row("instance_seconds", seconds, "key_value_cost_microusd", tier=tier)
                )
                self.assertEqual(RECONCILE.Decimal(want), got)
        # Rows sent before w5/m266 on the retired per-tier meter were seconds.
        self.assertEqual(
            RECONCILE.Decimal("3600"),
            RECONCILE.normalized_value(
                row("instance_seconds", 3600, "instance_seconds.key_value.starter", tier="starter")
            ),
        )

    def test_a_clean_key_value_day_matches_its_meter(self):
        # Each hour is rounded before the sum: 48 starter instance-hours are
        # 48 x 9589.041096 = 460273.972608 micro-USD on Stripe's summary,
        # where the unrounded product would be 460273.97260270... Before
        # w2/146 the report compared 172800 seconds with it and failed.
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [
                row("instance_seconds", 3600, "key_value_cost_microusd",
                    transaction=f"tx-kv-{index}", tier="starter")
                for index in range(48)
            ],
        }
        result = RECONCILE.compare(
            local,
            {"key_value_cost_microusd": "460273.972608"},
            [{"lookupKey": "key_value_cost_microusd", "quantity": 460273,
              "amount": 46, "currency": "usd", "unitAmountDecimal": "0.0001"}],
        )
        self.assertTrue(result["ok"], result)
        self.assertEqual(
            [{"eventName": "key_value_cost_microusd", "local": "460273.972608",
              "stripe": "460273.972608", "match": True}],
            result["dimensions"],
        )

    def test_key_value_row_without_a_rated_tier_compares_raw(self):
        # A free or unknown tier is never sent on the cost meter (the exporter
        # skips it), so there is no rate to apply: the raw seconds flow
        # through and the mismatch flags the row for a human.
        for tier in ("free", "mystery"):
            with self.subTest(tier=tier):
                self.assertEqual(
                    RECONCILE.Decimal("3600"),
                    RECONCILE.normalized_value(
                        row("instance_seconds", 3600, "key_value_cost_microusd", tier=tier)
                    ),
                )
                local = {
                    "workspaceId": "tea-test",
                    "livemode": False,
                    "rows": [row("instance_seconds", 3600, "key_value_cost_microusd", tier=tier)],
                }
                result = RECONCILE.compare(local, {"key_value_cost_microusd": "0"}, [])
                self.assertIn("quantity_mismatch", {p["type"] for p in result["problems"]})

    def test_invoice_preview_fetches_every_paginated_line(self):
        first = [{"id": f"il_{index}"} for index in range(100)]
        second = [{"id": f"il_{index}"} for index in range(100, 113)]
        responses = [
            {
                "id": "upcoming_in_test",
                "lines": {
                    "data": first[:10],
                    "has_more": True,
                    "url": "/v1/invoices/upcoming_in_test/lines",
                },
            },
            {"data": first, "has_more": True},
            {"data": second, "has_more": False},
        ]
        with mock.patch.object(RECONCILE, "stripe_json", side_effect=responses) as stripe_json:
            lines = RECONCILE.invoice_preview_lines("cus_test", "sub_test")
        self.assertEqual(113, len(lines))
        self.assertEqual("il_112", lines[-1]["id"])
        self.assertIn("starting_after=il_99", stripe_json.call_args_list[-1].args[0])

    def test_invoice_preview_rejects_stalled_pagination(self):
        responses = [
            {"lines": {"url": "/v1/invoices/upcoming_in_test/lines"}},
            {"data": [], "has_more": True},
        ]
        with mock.patch.object(RECONCILE, "stripe_json", side_effect=responses):
            with self.assertRaisesRegex(RuntimeError, "did not advance"):
                RECONCILE.invoice_preview_lines("cus_test", "sub_test")

    def test_matches_every_normalized_dimension(self):
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [
                row("instance_seconds", 3600, "instance_seconds.service.starter", transaction="tx-1"),
                row("egress_bytes", 1073741824, "egress_gib", transaction="tx-2"),
                row("storage_gb_seconds", 1800, "storage_gb_hours", transaction="tx-3"),
                row("build_seconds", 30, "build_seconds", transaction="tx-4"),
            ],
        }
        result = RECONCILE.compare(
            local,
            {
                "instance_seconds.service.starter": "3600",
                "egress_gib": "1.0",
                "storage_gb_hours": "0.5",
                "build_seconds": "30",
            },
            [
                {"lookupKey": "instance_seconds.service.starter", "quantity": 3600, "amount": 36, "currency": "usd", "unitAmountDecimal": "0.01"},
                {"lookupKey": "egress_gib", "quantity": 1, "amount": 9, "currency": "usd", "unitAmountDecimal": "9"},
                {"lookupKey": "storage_gb_hours", "quantity": 0, "amount": 1, "currency": "usd", "unitAmountDecimal": "1.5"},
                {"lookupKey": "build_seconds", "quantity": 30, "amount": 3, "currency": "usd", "unitAmountDecimal": "0.1"},
            ],
        )
        self.assertTrue(result["ok"], result)

    def test_build_minutes_compare_the_billed_part(self):
        # w6/m308: only build minutes above the plan's included minutes reach
        # Stripe, and the export row records that part as billedQuantity.
        covered = row("build_seconds", 200, "local_zero_rate", transaction="tx-1")
        covered["billedQuantity"] = 0
        straddle = row("build_seconds", 200, "build_seconds", transaction="tx-2")
        straddle["billedQuantity"] = 100
        whole = row("build_seconds", 50, "build_seconds", transaction="tx-3")
        local = {"workspaceId": "tea-test", "livemode": False, "rows": [covered, straddle, whole]}
        line = {"lookupKey": "build_seconds", "quantity": 150, "amount": 15, "currency": "usd", "unitAmountDecimal": "0.1"}
        self.assertTrue(RECONCILE.compare(local, {"build_seconds": "150"}, [line])["ok"])
        self.assertFalse(RECONCILE.compare(local, {"build_seconds": "250"}, [line])["ok"],
                         "the used quantity must not be what Stripe is compared with")

    def test_missing_and_rounding_mismatch_fail(self):
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [row("egress_bytes", 1, "egress_gib")],
        }
        # 1 byte is 9.3e-10 GiB: a summary that far off is within Stripe's
        # double-precision slack, so mismatch at a visibly different value.
        result = RECONCILE.compare(local, {"egress_gib": "0.001"}, [])
        self.assertFalse(result["ok"])
        kinds = {problem["type"] for problem in result["problems"]}
        self.assertEqual({"quantity_mismatch", "missing_invoice_line"}, kinds)

    def test_rejected_ambiguous_and_duplicates_fail(self):
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [
                row("build_seconds", 1, "build_seconds", "rejected", "same"),
                row("build_seconds", 1, "build_seconds", "ambiguous", "same"),
            ],
        }
        result = RECONCILE.compare(
            local,
            {},
            [
                {"lookupKey": "build_seconds", "quantity": 1, "amount": 1, "currency": "usd"},
                {"lookupKey": "build_seconds", "quantity": 1, "amount": 1, "currency": "usd"},
            ],
        )
        kinds = {problem["type"] for problem in result["problems"]}
        self.assertEqual(
            {"rejected", "ambiguous", "duplicate_local_transaction", "duplicate_invoice_line"},
            kinds,
        )

    def test_invoice_quantity_and_amount_are_reconciled(self):
        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [row("build_seconds", 30, "build_seconds")],
        }
        result = RECONCILE.compare(
            local,
            {"build_seconds": "30"},
            [{"lookupKey": "build_seconds", "quantity": 29, "amount": None, "currency": "", "unitAmountDecimal": "0.1"}],
        )
        kinds = {problem["type"] for problem in result["problems"]}
        self.assertEqual({"invoice_quantity_mismatch", "invoice_amount_missing"}, kinds)

    def test_rows_emitted_after_their_cycle_invoice_finalized_are_missed(self):
        # w2/m1178: a period ends 2026-11-16 00:00 UTC and its invoice finalizes
        # an hour later. The summary counts every row (late events are
        # accepted), so only the finalization time tells the late ones apart.
        invoice = {
            "id": "in_cycle",
            "periodStart": "2026-10-16T00:00:00+00:00",
            "periodEnd": "2026-11-16T00:00:00+00:00",
            "finalizedAt": "2026-11-16T01:00:00+00:00",
        }

        def timed(window, emitted, transaction):
            out = row("build_seconds", 30, "build_seconds", transaction=transaction)
            out["windowStart"], out["emittedAt"] = window, emitted
            return out

        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [
                timed("2026-11-10T00:00:00Z", "2026-11-12T00:30:00Z", "tx-early"),
                timed("2026-11-14T01:00:00Z", "2026-11-16T01:33:00Z", "tx-late"),
                timed("2026-11-16T00:00:00Z", "2026-11-18T00:30:00Z", "tx-next-period"),
            ],
        }
        lines = [{"lookupKey": "build_seconds", "quantity": 90, "amount": 9, "currency": "usd", "unitAmountDecimal": "0.1"}]
        result = RECONCILE.compare(local, {"build_seconds": "90"}, lines, [invoice])
        missed = [problem for problem in result["problems"] if problem["type"] == "missed_invoice"]
        self.assertEqual(["tx-late"], [problem["transactionId"] for problem in missed])
        self.assertEqual("in_cycle", missed[0]["errorCode"])
        self.assertFalse(result["ok"])

    def test_a_whole_period_and_an_open_draft_report_nothing_missed(self):
        def timed(window, emitted):
            out = row("build_seconds", 30, "build_seconds")
            out["windowStart"], out["emittedAt"] = window, emitted
            return out

        local = {
            "workspaceId": "tea-test",
            "livemode": False,
            "rows": [timed("2026-11-15T23:00:00Z", "2026-11-16T00:55:00Z")],
        }
        lines = [{"lookupKey": "build_seconds", "quantity": 30, "amount": 3, "currency": "usd", "unitAmountDecimal": "0.1"}]
        finalized = {
            "id": "in_cycle",
            "periodStart": "2026-10-16T00:00:00+00:00",
            "periodEnd": "2026-11-16T00:00:00+00:00",
            "finalizedAt": "2026-11-19T00:00:00+00:00",
        }
        for invoices in ([finalized], [{**finalized, "finalizedAt": ""}], []):
            result = RECONCILE.compare(local, {"build_seconds": "30"}, lines, invoices)
            self.assertEqual([], result["problems"])
            self.assertTrue(result["ok"])

    def test_finalized_cycle_invoices_keeps_only_finalized_cycle_invoices(self):
        page = {
            "has_more": False,
            "data": [
                {"id": "in_cycle", "billing_reason": "subscription_cycle", "period_start": 100, "period_end": 200,
                 "status_transitions": {"finalized_at": 260}},
                {"id": "in_draft", "billing_reason": "subscription_cycle", "status_transitions": {}},
                {"id": "in_threshold", "billing_reason": "subscription_threshold", "status_transitions": {"finalized_at": 50}},
            ],
        }
        with mock.patch.object(RECONCILE, "stripe_json", return_value=page):
            invoices = RECONCILE.finalized_cycle_invoices("sub_test")
        self.assertEqual(["in_cycle"], [invoice["id"] for invoice in invoices])
        self.assertEqual("1970-01-01T00:04:20+00:00", invoices[0]["finalizedAt"])


class ProviderEvidenceTest(TestCase):
    """provider_evidence against a Stripe that answers a list page by page."""

    START = dt.datetime(2026, 12, 1, tzinfo=dt.timezone.utc)
    SECONDS = 60  # of build time, in every hour

    def setUp(self):
        env = mock.patch.dict(RECONCILE.os.environ, {"BEX_STRIPE_SECRET_KEY": "rk_test_x"}, clear=False)
        env.start()
        self.addCleanup(env.stop)

    def local(self, hours):
        return {
            "workspaceId": "tea-test",
            "livemode": False,
            "customerId": "cus_test",
            "subscriptionId": "sub_test",
            "rows": [
                {
                    "state": "emitted",
                    "transactionId": f"tx_{hour}",
                    "eventName": "build_seconds",
                    "kind": "build_seconds",
                    "quantity": self.SECONDS,
                    "windowStart": (self.START + dt.timedelta(hours=hour)).isoformat(),
                }
                for hour in range(hours)
            ],
        }

    def stripe(self, **overrides):
        """A stand-in for stripe_json. overrides replaces the whole answer of
        the list named by the last part of its path."""

        def answer(args):
            path = args[1]
            name = path.rsplit("/", 1)[-1]
            if name in overrides:
                return overrides[name]
            if name == "meters":
                return {"data": [{"id": "mtr_build", "event_name": "build_seconds"}], "has_more": False}
            if name == "event_summaries":
                params = dict(arg.split("=", 1) for arg in args if "=" in arg)
                hours = (int(params["end_time"]) - int(params["start_time"])) // 3600
                if "value_grouping_window" not in params:
                    return {"data": [{"aggregated_value": hours * self.SECONDS}], "has_more": False}
                limit = int(args[args.index("--limit") + 1])
                return {"data": [{"aggregated_value": self.SECONDS}] * min(hours, limit), "has_more": hours > limit}
            if name == "create_preview":
                return {"lines": {"data": []}}
            if name == "invoices":
                return {"data": [], "has_more": False}
            raise AssertionError(f"unexpected Stripe call {path}")

        return mock.patch.object(RECONCILE, "stripe_json", side_effect=answer)

    def evidence(self, hours):
        end = self.START + dt.timedelta(hours=hours)
        return RECONCILE.provider_evidence(self.local(hours), self.START.isoformat(), end.isoformat())

    def test_a_window_of_any_length_matches(self):
        for hours in (24, 100, 101, 168, 744):
            with self.subTest(hours=hours), self.stripe():
                summaries, _, _ = self.evidence(hours)
                result = RECONCILE.compare(self.local(hours), summaries, [])
                self.assertEqual(
                    [{"eventName": "build_seconds", "local": str(hours * self.SECONDS),
                      "stripe": str(hours * self.SECONDS), "match": True}],
                    result["dimensions"],
                )

    def test_an_incomplete_list_stops_the_report(self):
        incomplete = {
            "event_summaries": {"data": [{"aggregated_value": 60}], "has_more": True},
            "meters": {"data": [{"id": "mtr_build", "event_name": "build_seconds"}], "has_more": True},
        }
        for name, page in incomplete.items():
            with self.subTest(list=name), self.stripe(**{name: page}):
                with self.assertRaisesRegex(RuntimeError, f"only part of .*{name}"):
                    self.evidence(1)


if __name__ == "__main__":
    main()
