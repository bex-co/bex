#!/usr/bin/env python3
"""Secret-safe Stripe test-mode usage reconciliation for m53."""

from __future__ import annotations

import argparse
import datetime as dt
import functools
import json
import os
import subprocess
import sys
from collections import Counter, defaultdict
from decimal import ROUND_DOWN, ROUND_HALF_UP, Decimal, InvalidOperation, localcontext
from pathlib import Path


BYTES_PER_GIB = Decimal(1073741824)
SECONDS_PER_HOUR = Decimal(3600)
# A meter-event value keeps to bex's 12 decimals and to Stripe's 15 significant
# digits (meter_event_value_too_many_digits); pricing.StripeMeterDecimal.
STRIPE_METER_DECIMALS = 12
STRIPE_METER_DIGITS = 15
# key_value_cost_microusd: every paid Key Value tier exports its seconds as
# micro-USD at the tier's rate, rounded to 6 decimals (pricing.KeyValueCostMeter,
# Sheet.KeyValueCostMicroUSD).
KEY_VALUE_COST_METER = "key_value_cost_microusd"
KEY_VALUE_COST_DECIMALS = 6
MICRO_USD_PER_USD = Decimal(1000000)
# Stripe sums meter values in double precision; settle.go accepts a summary
# short of the sent total by 1e-6 + 1e-9 x sent. Compare with the same slack.
SUMMARY_ABS_TOLERANCE = Decimal("1e-6")
SUMMARY_REL_TOLERANCE = Decimal("1e-9")


def meter_value(value: Decimal, max_places: int = STRIPE_METER_DECIMALS) -> Decimal:
    """Round value as bex-api renders a meter event: half-up to
    min(max_places, 15 - integer digits) decimal places (pricing.meterDecimal);
    max_places is 12 for every kind but Key Value's micro-USD, which keeps 6."""
    whole = int(abs(value))
    digits = len(str(whole)) if whole else 0
    places = max(0, min(max_places, STRIPE_METER_DIGITS - digits))
    with localcontext() as ctx:
        ctx.prec = 60
        return value.quantize(Decimal(1).scaleb(-places), rounding=ROUND_HALF_UP)


def pricing_sheet_path() -> Path:
    # The price sheet lives beside the exporter; resolving it from this file
    # (not the working directory) keeps `report` correct however it is invoked.
    return Path(__file__).resolve().parent.parent / "lego" / "backend" / "internal" / "pricing" / "pricing.yaml"


def sheet_tier_rates(text: str) -> dict[str, dict[str, Decimal]]:
    """Read the per-tier per-second rates out of pricing.yaml.

    Returns section → tier → USD/second for compute, cronJob and keyvalue. Each
    literal goes through the float64 shortest-round-trip spelling first (float
    → repr), exactly mirroring the exporter's Go derivation
    (strconv.FormatFloat(rate, 'f', -1, 64) into big.Rat): a sheet literal with
    more digits than the double holds must not contribute phantom precision.
    """
    rates: dict[str, dict[str, Decimal]] = {name: {} for name in ("compute", "cronJob", "keyvalue")}
    section: str | None = None
    pending_tier: str | None = None
    for raw in text.splitlines():
        line = raw.split("#", 1)[0].rstrip()
        if not line.strip():
            continue
        if not raw[:1].isspace() and line.endswith(":"):
            section = line.strip()[:-1]
            pending_tier = None
            continue
        if section not in rates:
            continue
        if line.strip().startswith("- tier:"):
            pending_tier = line.strip()[len("- tier:"):].strip()
            continue
        if line.strip().startswith("usdPerSecond:") and pending_tier is not None:
            token = line.strip()[len("usdPerSecond:"):].strip().split()[0]
            try:
                rates[section][pending_tier] = Decimal(repr(float(token)))
            except ValueError as exc:
                raise ValueError(f"invalid usdPerSecond {token!r} for tier {pending_tier!r}") from exc
            pending_tier = None
    return rates


def read_sheet(sheet: Path | None, purpose: str) -> str:
    try:
        return (sheet if sheet is not None else pricing_sheet_path()).read_text()
    except OSError as exc:
        raise ValueError(f"cannot read the pricing sheet for {purpose}: {exc}") from exc


_cached_cron_ratios: dict[str, Decimal] | None = None


def cron_compute_ratios(sheet: Path | None = None) -> dict[str, Decimal]:
    """Per-tier cronRate / computeRate, the exact factor the exporter scales
    cron_instance_seconds by onto instance_seconds.service.<tier>
    (pricing.Sheet.CronComputeUnits, w4/m715). Parsed from the live sheet so a
    rate change flows through without a script edit; cached for the run."""
    global _cached_cron_ratios
    if sheet is None and _cached_cron_ratios is not None:
        return _cached_cron_ratios
    rates = sheet_tier_rates(read_sheet(sheet, "cron ratios"))
    compute, cron = rates["compute"], rates["cronJob"]
    ratios: dict[str, Decimal] = {}
    for tier, rate in cron.items():
        base = compute.get(tier)
        if base is None or base == 0:
            continue  # no paid compute tier to export on; the exporter skips it
        with localcontext() as ctx:
            ctx.prec = 60
            ratios[tier] = rate / base
    if sheet is None:
        _cached_cron_ratios = ratios
    return ratios


_cached_sandbox_ratios: dict[str, Decimal] | None = None


def sandbox_compute_ratios(sheet: Path | None = None) -> dict[str, Decimal]:
    """Per-kind rate / sandbox.usdPerWeightedSecond: the number of weighted
    sandbox_compute_seconds units one sandbox_cpu_seconds or
    sandbox_memory_gb_seconds unit exports as (pricing.Sheet.
    SandboxUsageWeightedUnits). Each literal goes through the float64 shortest
    spelling first, like the exporter."""
    global _cached_sandbox_ratios
    if sheet is None and _cached_sandbox_ratios is not None:
        return _cached_sandbox_ratios
    text = read_sheet(sheet, "sandbox ratios")
    keys = {
        ("sandbox", "usdPerWeightedSecond"): "weighted",
        ("sandboxUsage", "usdPerCPUSecond"): "sandbox_cpu_seconds",
        ("sandboxUsage", "usdPerMemoryGBSecond"): "sandbox_memory_gb_seconds",
    }
    rates: dict[str, Decimal] = {}
    section: str | None = None
    for raw in text.splitlines():
        line = raw.split("#", 1)[0].rstrip()
        if not line.strip():
            continue
        if not raw[:1].isspace() and line.endswith(":"):
            section = line.strip()[:-1]
            continue
        key, _, rest = line.strip().partition(":")
        name = keys.get((section, key))
        if name is not None and rest.strip():
            rates[name] = Decimal(repr(float(rest.strip().split()[0])))
    ratios: dict[str, Decimal] = {}
    base = rates.get("weighted")
    if base:
        with localcontext() as ctx:
            ctx.prec = 60
            for kind in ("sandbox_cpu_seconds", "sandbox_memory_gb_seconds"):
                if kind in rates:
                    ratios[kind] = rates[kind] / base
    if sheet is None:
        _cached_sandbox_ratios = ratios
    return ratios


@functools.cache
def key_value_micro_usd_rates() -> dict[str, Decimal]:
    """Each paid Key Value tier's rate in micro-USD per second, the exact factor
    the exporter rates a Key Value hour's seconds by onto key_value_cost_microusd
    (pricing.Sheet.KeyValueCostMicroUSD). A free tier has no rate."""
    return {
        tier: rate * MICRO_USD_PER_USD
        for tier, rate in sheet_tier_rates(read_sheet(None, "Key Value rates"))["keyvalue"].items()
        if rate > 0
    }


def decimal(value: object) -> Decimal:
    try:
        return Decimal(str(value))
    except InvalidOperation as exc:
        raise ValueError(f"invalid decimal quantity {value!r}") from exc


def normalized_value(row: dict, ratios: dict[str, Decimal] | None = None) -> Decimal:
    # Scale at 60 digits, as bex-api scales with exact rationals, so only
    # meter_value's own rounding is applied.
    with localcontext() as ctx:
        ctx.prec = 60
        return _normalized_value(row, ratios)


def _normalized_value(row: dict, ratios: dict[str, Decimal] | None) -> Decimal:
    # billedQuantity is what was sent when it was not the whole row: build
    # minutes above the plan's included minutes (w6/m308).
    billed = row.get("billedQuantity")
    value = decimal(row["quantity"] if billed is None else billed)
    if row.get("eventName") == KEY_VALUE_COST_METER:
        # A Key Value hour exports as its seconds rated at the tier's rate in
        # micro-USD, rounded to 6 decimals, not as seconds. Rows sent before
        # w5/m266 on instance_seconds.key_value.<tier> stay seconds, so the
        # branch keys on the meter, not the resource kind. A free or unknown
        # tier is never sent on this meter: compare it raw and let the
        # mismatch flag the row, as for cron.
        rate = key_value_micro_usd_rates().get(row.get("tier", ""))
        return value if rate is None else meter_value(value * rate, KEY_VALUE_COST_DECIMALS)
    if row["kind"] == "cron_instance_seconds":
        # Cron run time exports onto instance_seconds.service.<tier> scaled by
        # the exact rational cronRate / computeRate (stripeMeterEvent via
        # pricing.Sheet.CronComputeUnits, w4/m715), not as raw seconds: a clean
        # hour compares as scaled, or every workspace with post-cutover cron
        # usage fails `report` with quantity, invoice quantity and invoice
        # amount mismatches. Free and unknown tiers never reach a meter (the
        # exporter skips them), so without a rated tier there is nothing to
        # scale: return the raw value and let the mismatch flag the row.
        ratio = (ratios if ratios is not None else cron_compute_ratios()).get(row.get("tier", ""))
        return value if ratio is None else meter_value(value * ratio)
    if row["kind"] in ("sandbox_cpu_seconds", "sandbox_memory_gb_seconds"):
        # Both export on sandbox_compute_seconds as weighted units
        # (SandboxUsageWeightedUnits), not as raw CPU-seconds or GB-seconds.
        ratio = sandbox_compute_ratios().get(row["kind"])
        return value if ratio is None else meter_value(value * ratio)
    if row["kind"] == "egress_bytes":
        return meter_value(value / BYTES_PER_GIB)
    if row["kind"] in (
        "storage_gb_seconds",
        "storage_capacity_gb_seconds",
        "disk_gb_seconds",
        "custom_domain_seconds",
        "sandbox_snapshot_gb_seconds",
    ):
        # Every per-second kind exports on its hourly meter rebased as
        # quantity/3600, exactly as stripeMeterEvent scales it: the storage
        # kinds on storage_gb_hours (used bytes billed before
        # storageCapacity.billedFrom, provisioned capacity from it, w4/m713),
        # a disk's provisioned capacity on disk_gb_hours (ADR082 D8/D9), the
        # extra custom domains on custom_domain_hours (docs/ADR030 §16), and
        # a suspended sandbox's image on sandbox_snapshot_gb_hours. Without
        # the rebase a clean hour compares as 3,600x the Stripe summary.
        return meter_value(value / SECONDS_PER_HOUR)
    return value


def parse_time(value: object) -> dt.datetime | None:
    if not isinstance(value, str) or not value:
        return None
    parsed = dt.datetime.fromisoformat(value.replace("Z", "+00:00"))
    if parsed.tzinfo is None:
        raise ValueError(f"timestamp {value!r} must include a timezone")
    return parsed


def missed_invoice_problems(rows: list[dict], cycle_invoices: list[dict]) -> list[dict[str, str]]:
    """Emitted rows whose window lies in a finalized cycle invoice's period but
    that reached Stripe after that invoice finalized. Stripe adds such usage to
    its meter summary but to neither that invoice nor the next one (ADR040 §3),
    so a summary comparison alone looks whole. A draft invoice (no finalizedAt)
    is still open to usage and is never a miss."""
    periods = []
    for invoice in cycle_invoices:
        start, end, finalized = (parse_time(invoice.get(key)) for key in ("periodStart", "periodEnd", "finalizedAt"))
        if start and end and finalized:
            periods.append((start, end, finalized, invoice.get("id", "")))
    problems: list[dict[str, str]] = []
    for row in rows:
        if row.get("state") != "emitted":
            continue
        window, emitted = parse_time(row.get("windowStart")), parse_time(row.get("emittedAt"))
        if window is None or emitted is None:
            continue
        for start, end, finalized, invoice_id in periods:
            if start <= window < end and emitted > finalized:
                problems.append(
                    {
                        "type": "missed_invoice",
                        "transactionId": row.get("transactionId", ""),
                        "eventName": row.get("eventName", ""),
                        "errorCode": invoice_id,
                    }
                )
    return problems


def compare(
    local: dict,
    summaries: dict[str, object],
    invoice_lines: list[dict],
    cycle_invoices: list[dict] | None = None,
) -> dict:
    """Compare local rows with provider aggregates; never mutate either side."""
    expected: dict[str, Decimal] = defaultdict(Decimal)
    states = Counter()
    transaction_ids = Counter()
    problems: list[dict[str, str]] = []

    for row in local.get("rows", []):
        state = row.get("state", "")
        states[state] += 1
        transaction_id = row.get("transactionId", "")
        if transaction_id:
            transaction_ids[transaction_id] += 1
        if state in {"rejected", "ambiguous"}:
            problems.append(
                {
                    "type": state,
                    "transactionId": transaction_id,
                    "eventName": row.get("eventName", ""),
                    "errorCode": row.get("errorCode", ""),
                }
            )
            continue
        event_name = row.get("eventName", "")
        if state == "emitted" and event_name and event_name != "local_zero_rate":
            expected[event_name] += normalized_value(row)

    for transaction_id, count in transaction_ids.items():
        if count > 1:
            problems.append(
                {
                    "type": "duplicate_local_transaction",
                    "transactionId": transaction_id,
                    "eventName": "",
                    "errorCode": "",
                }
            )

    dimensions = []
    for event_name in sorted(set(expected) | set(summaries)):
        provider = decimal(summaries.get(event_name, 0))
        local_value = expected.get(event_name, Decimal(0))
        matched = abs(provider - local_value) <= SUMMARY_ABS_TOLERANCE + SUMMARY_REL_TOLERANCE * local_value
        dimensions.append(
            {
                "eventName": event_name,
                "local": format(local_value, "f"),
                "stripe": format(provider, "f"),
                "match": matched,
            }
        )
        if not matched:
            problems.append(
                {
                    "type": "quantity_mismatch",
                    "transactionId": "",
                    "eventName": event_name,
                    "errorCode": "",
                }
            )

    line_counts = Counter(line.get("lookupKey", "") for line in invoice_lines if line.get("lookupKey"))
    duplicate_lines = sorted(key for key, count in line_counts.items() if count > 1)
    for key in duplicate_lines:
        problems.append(
            {
                "type": "duplicate_invoice_line",
                "transactionId": "",
                "eventName": key,
                "errorCode": "",
            }
        )

    invoice_by_key = {line.get("lookupKey", ""): line for line in invoice_lines if line.get("lookupKey")}
    for event_name, local_value in sorted(expected.items()):
        line = invoice_by_key.get(event_name)
        if line is None:
            problems.append(
                {
                    "type": "missing_invoice_line",
                    "transactionId": "",
                    "eventName": event_name,
                    "errorCode": "",
                }
            )
            continue
        quantity = line.get("quantity")
        expected_quantity = local_value.to_integral_value(rounding=ROUND_DOWN)
        if quantity is None or decimal(quantity) != expected_quantity:
            problems.append(
                {
                    "type": "invoice_quantity_mismatch",
                    "transactionId": "",
                    "eventName": event_name,
                    "errorCode": "",
                }
            )
        amount = line.get("amount")
        unit_amount = line.get("unitAmountDecimal")
        if amount is None or unit_amount is None or not line.get("currency"):
            problems.append(
                {
                    "type": "invoice_amount_missing",
                    "transactionId": "",
                    "eventName": event_name,
                    "errorCode": "",
                }
            )
        elif decimal(amount) != (local_value * decimal(unit_amount)).quantize(
            Decimal("1"), rounding=ROUND_HALF_UP
        ):
            problems.append(
                {
                    "type": "invoice_amount_mismatch",
                    "transactionId": "",
                    "eventName": event_name,
                    "errorCode": "",
                }
            )

    problems.extend(missed_invoice_problems(local.get("rows", []), cycle_invoices or []))

    return {
        "workspaceId": local.get("workspaceId", ""),
        "livemode": local.get("livemode"),
        "states": dict(sorted(states.items())),
        "dimensions": dimensions,
        "invoiceLines": invoice_lines,
        "problems": problems,
        "ok": not problems and all(item["match"] for item in dimensions),
    }


def expected_livemode() -> bool:
    """Resolve the configured key's mode. This tool is read-only, so a live
    key is permitted — but only under the explicit BEX_STRIPE_ALLOW_LIVE=1
    go-live decision (w4/m81 t005); mutating tooling stays test-only."""
    key = os.environ.get("BEX_STRIPE_SECRET_KEY", "")
    if key.startswith(("rk_test_", "sk_test_")):
        return False
    if key.startswith(("rk_live_", "sk_live_")):
        if os.environ.get("BEX_STRIPE_ALLOW_LIVE") == "1":
            return True
        raise RuntimeError(
            "live Stripe keys require BEX_STRIPE_ALLOW_LIVE=1 even for read-only reconciliation")
    raise RuntimeError("BEX_STRIPE_SECRET_KEY must be a Stripe rk_test_*/rk_live_* key")


def stripe_json(args: list[str]) -> dict:
    env = os.environ.copy()
    live = expected_livemode()
    env["STRIPE_API_KEY"] = env.get("BEX_STRIPE_SECRET_KEY", "")
    completed = subprocess.run(
        ["stripe", *args, "--color", "off"],
        check=False,
        capture_output=True,
        text=True,
        env=env,
    )
    try:
        body = json.loads(completed.stdout)
    except json.JSONDecodeError as exc:
        raise RuntimeError(f"Stripe CLI returned non-JSON output (exit {completed.returncode})") from exc
    if completed.returncode != 0 or body.get("error"):
        error = body.get("error", {})
        code = error.get("code") or error.get("type") or "provider_error"
        raise RuntimeError(f"Stripe API request failed: {code}")
    mismatched = [body] if body.get("livemode") not in (None, live) else []
    mismatched.extend(item for item in body.get("data", [])
                      if item.get("livemode") not in (None, live))
    if mismatched:
        raise RuntimeError(
            f"Stripe response contained a {'test' if live else 'live'}-mode object "
            f"under a {'live' if live else 'test'}-mode key; refusing")
    return body


def complete_list(args: list[str]) -> list[dict]:
    """The rows of a list that one page holds. An answer that says more rows
    follow is refused, because a total over part of a list is a wrong total."""
    page = stripe_json([*args, "--limit", "100"])
    if page.get("has_more"):
        raise RuntimeError(f"Stripe returned only part of {args[1]}; refusing to compare incomplete totals")
    return page.get("data", [])


def unix_seconds(value: str) -> int:
    parsed = dt.datetime.fromisoformat(value.replace("Z", "+00:00"))
    if parsed.tzinfo is None:
        raise ValueError("timestamp must include a timezone")
    return int(parsed.timestamp())


def invoice_preview_lines(customer: str, subscription: str) -> list[dict]:
    preview = stripe_json(
        [
            "post",
            "/v1/invoices/create_preview",
            "-d",
            f"customer={customer}",
            "-d",
            f"subscription={subscription}",
            "-e",
            "lines.data.pricing.price_details.price",
        ]
    )
    embedded = preview.get("lines") or {}
    line_url = embedded.get("url", "")
    if not line_url:
        return embedded.get("data", [])
    if not line_url.startswith("/v1/invoices/") or not line_url.endswith("/lines"):
        raise RuntimeError("Stripe invoice preview returned an unexpected lines URL")

    lines: list[dict] = []
    cursor = ""
    seen_cursors: set[str] = set()
    while True:
        request = [
            "get",
            line_url,
            "--limit",
            "100",
            "-e",
            "data.pricing.price_details.price",
        ]
        if cursor:
            request.extend(["-d", f"starting_after={cursor}"])
        page = stripe_json(request)
        data = page.get("data", [])
        lines.extend(data)
        if not page.get("has_more"):
            return lines
        next_cursor = str((data[-1] if data else {}).get("id", ""))
        if not next_cursor or next_cursor in seen_cursors:
            raise RuntimeError("Stripe invoice-line pagination did not advance")
        seen_cursors.add(next_cursor)
        cursor = next_cursor


def finalized_cycle_invoices(subscription: str) -> list[dict]:
    """The Subscription's subscription_cycle invoices that have finalized, with
    the period each bills and when it finalized."""
    out: list[dict] = []
    cursor = ""
    while True:
        request = ["get", "/v1/invoices", "-d", f"subscription={subscription}", "--limit", "100"]
        if cursor:
            request.extend(["-d", f"starting_after={cursor}"])
        page = stripe_json(request)
        data = page.get("data", [])
        for invoice in data:
            finalized = (invoice.get("status_transitions") or {}).get("finalized_at")
            if invoice.get("billing_reason") != "subscription_cycle" or not finalized:
                continue
            out.append(
                {
                    "id": invoice.get("id", ""),
                    "periodStart": unix_iso(invoice.get("period_start")),
                    "periodEnd": unix_iso(invoice.get("period_end")),
                    "finalizedAt": unix_iso(finalized),
                }
            )
        next_cursor = str((data[-1] if data else {}).get("id", ""))
        if not page.get("has_more"):
            return out
        if not next_cursor or next_cursor == cursor:
            raise RuntimeError("Stripe invoice pagination did not advance")
        cursor = next_cursor


def unix_iso(value: object) -> str:
    return dt.datetime.fromtimestamp(int(value), dt.timezone.utc).isoformat() if value else ""


def provider_evidence(local: dict, start: str, end: str) -> tuple[dict[str, Decimal], list[dict], list[dict]]:
    if bool(local.get("livemode")) != expected_livemode():
        raise RuntimeError("local provider mapping's mode does not match the configured Stripe key; refusing")
    customer = local.get("customerId", "")
    subscription = local.get("subscriptionId", "")
    names = sorted(
        {
            row.get("eventName", "")
            for row in local.get("rows", [])
            if row.get("state") == "emitted" and row.get("eventName") not in {"", "local_zero_rate"}
        }
    )
    if names and not customer:
        raise RuntimeError("emitted rows have no Stripe Customer mapping")
    if names and not subscription:
        raise RuntimeError("emitted rows have no Stripe Subscription mapping")

    by_name = {item.get("event_name"): item for item in complete_list(["get", "/v1/billing/meters"])}
    summaries: dict[str, Decimal] = {}
    for name in names:
        meter = by_name.get(name)
        if not meter:
            raise RuntimeError(f"Stripe meter is missing for event {name}")
        # No value_grouping_window: Stripe then answers one summary for the
        # whole range, whatever its length (meterSummary in settle.go).
        rows = complete_list(
            [
                "get",
                f"/v1/billing/meters/{meter['id']}/event_summaries",
                "-d",
                f"customer={customer}",
                "-d",
                f"start_time={unix_seconds(start)}",
                "-d",
                f"end_time={unix_seconds(end)}",
            ]
        )
        summaries[name] = sum((decimal(row.get("aggregated_value", 0)) for row in rows), Decimal(0))

    invoice_lines: list[dict] = []
    if subscription:
        for line in invoice_preview_lines(customer, subscription):
            pricing = ((line.get("pricing") or {}).get("price_details") or {}).get("price") or {}
            invoice_lines.append(
                {
                    "id": line.get("id", ""),
                    "lookupKey": pricing.get("lookup_key", ""),
                    "quantity": line.get("quantity"),
                    "amount": line.get("amount"),
                    "currency": line.get("currency", ""),
                    "unitAmountDecimal": (line.get("pricing") or {}).get("unit_amount_decimal"),
                }
            )
    cycle_invoices = finalized_cycle_invoices(subscription) if subscription else []
    return summaries, invoice_lines, cycle_invoices


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--local", type=Path, required=True)
    parser.add_argument("--start", required=True)
    parser.add_argument("--end", required=True)
    parser.add_argument("--provider-fixture", type=Path)
    args = parser.parse_args()
    local = json.loads(args.local.read_text())
    if args.provider_fixture:
        fixture = json.loads(args.provider_fixture.read_text())
        summaries = fixture.get("summaries", {})
        lines = fixture.get("invoiceLines", [])
        cycle_invoices = fixture.get("cycleInvoices", [])
    else:
        summaries, lines, cycle_invoices = provider_evidence(local, args.start, args.end)
    result = compare(local, summaries, lines, cycle_invoices)
    print(json.dumps(result, sort_keys=True, indent=2))
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except (OSError, RuntimeError, ValueError) as exc:
        print(f"FAIL: {exc}", file=sys.stderr)
        raise SystemExit(2)
