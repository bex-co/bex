#!/usr/bin/env python3
# stripe-billing-setup.py — create/refresh the bex Stripe Billing config
# (meters + products + prices + the Mode-B comp coupon) from
# lego/backend/internal/pricing/pricing.yaml, so pricing.yaml stays the single
# source of truth (m50, docs/ADR040-billing-metronome.md).
#
# Workspace plan usdPerMonth entries in that YAML are licensed SKUs, not
# usage meters; this script skips them.
#
# Idempotent: skips a meter whose event_name already exists (reactivates a
# deactivated one), validates and skips a price whose lookup_key already
# exists, validates/creates the stable comp coupon, and deactivates the
# superseded kind-level meters. Uses the `stripe` CLI's configured key — TEST
# MODE unless --live is passed explicitly to the CLI configuration/run.
#
# Model (why these event_names / units):
#   instance_seconds → per-(resource_kind, tier) meter  event=instance_seconds.<rk>.<tier>
#                      (Key Value: one key_value_cost_microusd meter, w5/m266)
#                      value = seconds, price = usdPerSecond×100 cents/sec (paid tiers only)
#   cron_instance_seconds → NO Stripe meter of its own (w4/m715). From
#                      pricing.yaml cronJob.billedFrom, cron run seconds export
#                      on the existing instance_seconds.service.<tier> meter
#                      scaled by cronRate / computeRate, keeping the catalog at
#                      Stripe's 20 items per Subscription.
#   egress_bytes     → re-based to per-GiB               event=egress_gib
#                      value = bytes/2^30, price = 1.5 cents/GiB  (Stripe's 12-decimal
#                      unit_amount_decimal can't express $1.4e-11/byte)
#   build_seconds    → per-second                        event=build_seconds
#   storage_capacity_gb_seconds, storage_gb_seconds → re-based to per-GB-hour
#                      event=storage_gb_hours, value = gb_seconds/3600,
#                      price = usdPerGBSecond×3600×100. One meter, never both
#                      for the same hour: from pricing.yaml
#                      storageCapacity.billedFrom a Postgres's PROVISIONED
#                      capacity bills on it, as Render bills Postgres storage,
#                      and used bytes (Postgres and Key Value) are never sent;
#                      before it, used bytes were (w4/m713). No new meter.
#   disk_gb_seconds  → re-based to per-GB-hour           event=disk_gb_hours
#                      value = gb_seconds/3600, price = usdPerGBSecond×3600×100.
#                      Distinct from storage_gb_hours: a service disk's
#                      provisioned capacity at a different rate (docs/ADR082 D8/D9)
#   sandbox_compute_seconds → milli-vCPU-equivalent sec  event=sandbox_compute_seconds
#                      value = weighted seconds, price = usdPerWeightedSecond×100
#   sandbox_snapshot_gb_seconds → re-based to per-GB-hour  event=sandbox_snapshot_gb_hours
#                      value = gb_seconds/3600, price = usdPerGBSecond×3600×100. A
#                      suspended sandbox's retained image (w22/m313, docs/ADR023).
#   sandbox_cpu_seconds, sandbox_memory_gb_seconds → NO Stripe meter of their own.
#                      A sandbox billed on use (w22/m314, pricing.yaml sandboxUsage)
#                      is exported on the sandbox_compute_seconds meter above:
#                      value = quantity × its rate ÷ usdPerWeightedSecond, the
#                      weighted units that cost the same. The catalog is at
#                      Stripe's 20 items per Subscription, so this script creates
#                      nothing for the sandboxUsage section.
#   custom_domain_seconds → re-based to per-domain-hour  event=custom_domain_hours
#                      value = domain_seconds/3600, price = usdPerDomainSecond×3600×100.
#                      Only the verified custom domains above the plan's included count
#                      (docs/ADR030 §16). bex-api holds it until
#                      BEX_STRIPE_CUSTOM_DOMAIN_METER=1.
#   agent_model_cost_microusd → one model-agnostic meter  event=agent_model_cost_microusd
#                      value = customer price in micro-USD (upstream cost × agentModel.markup,
#                      half-up per request), price = 0.0001 cents/unit ($0.000001);
#                      created while agentModel.markup > 0 (ADR091 D1–D3). The four
#                      agent_model_*_tokens meters are display only: no Stripe meter.
#
# The billing client (internal/billing/stripe.go) composes the identical
# event_names + re-bases the same way — the two must agree.
import argparse
import json
import os
import subprocess
import sys
from decimal import Decimal
from pathlib import Path
from urllib.parse import urlsplit

PRICING = Path(__file__).resolve().parents[1] / "lego/backend/internal/pricing/pricing.yaml"
BYTES_PER_GIB = Decimal(1073741824)
SECONDS_PER_HOUR = Decimal(3600)
# Kind-level meters from the shadow phase that per-tier / re-based meters replace.
SUPERSEDED = ["instance_seconds", "egress_bytes", "storage_gb_seconds"]
COMP_COUPON_ID = "bex-comp-100"
STRIPE_GLOBAL_ARGS = []
PORTAL_METADATA_KEY = "bex_billing_portal"
# What a customer may change in bex's portal (w6/m627). `email` is left out on
# purpose: the billing email is a plan-gated workspace setting (Pro and
# higher, Hobby's is the owner's account email), changed only through bex so
# its plan gate holds, and bex writes it to the Customer itself.
PORTAL_CUSTOMER_UPDATES = ("address", "name", "tax_id")
# The live endpoint's API version, which the receiver consumes with exactly
# these events (docs/runbooks/stripe-billing-setup.md §3); a drifted endpoint
# silently breaks intake, so provisioning refuses drift instead of patching.
# It must be in stripe-go's API release (stripe.APIVersion), which
# TestWebhookEndpointVersionSharesTheSDKRelease checks along with the
# runbook's copy; moving it to another version is a rotation (§5).
WEBHOOK_API_VERSION = "2026-06-24.dahlia"
# Where a newly created endpoint's one-time signing secret lands (mode-0600,
# *.env so gitignored); module-level so tests can point it at a temp dir.
WEBHOOK_SECRET_DIR = Path(__file__).resolve().parents[1] / "infra/local"
WEBHOOK_EVENTS = [
    "checkout.session.completed",
    "invoice.payment_failed",
    "invoice.payment_action_required",
    "invoice.payment_succeeded",
    "invoice.paid",
    "customer.subscription.created",
    "customer.subscription.updated",
    "customer.subscription.deleted",
    "customer.subscription.paused",
    "customer.subscription.resumed",
    # w2/070: a default-card change made in the Billing Portal, audited.
    "customer.updated",
    # ADR091 D10.1: a dispute holds the workspace's agent-model trust tier at
    # T0 until it closes as won.
    "charge.dispute.created",
    "charge.dispute.closed",
    # ADR091 D10.2–D10.3: a voided invoice closes its balance-due refusal, a
    # written-off one records agent-model bad debt, and a draft threshold
    # invoice is finalized at once.
    "invoice.voided",
    "invoice.marked_uncollectible",
    "invoice.created",
]


def dec(s):
    return Decimal(str(s).split("#")[0].strip())


def q12(d):
    """Quantize to Stripe's max 12-decimal unit_amount_decimal precision."""
    return Decimal(d).quantize(Decimal("1e-12"))


def plain(d):
    """Decimal → plain decimal string (no exponent, no trailing zeros)."""
    d = Decimal(d).normalize()
    s = format(d, "f")
    return s


# ADR091 D3: the one agent-model meter; a unit is one micro-USD of customer
# price, so it rates at $0.000001 = 0.0001 cents.
AGENT_MODEL_COST_METER = "agent_model_cost_microusd"
MICRO_USD_CENTS = Decimal("0.0001")

# w5/m266 D5: every paid Key Value tier bills on one meter in micro-USD
# (bex-api rates each tier's seconds at its pricing.yaml rate), so the catalog
# stays under Stripe's 20 items per Subscription.
KEY_VALUE_COST_METER = "key_value_cost_microusd"


def parse_pricing(text=None):
    """Minimal parser for pricing.yaml → list of (event_name, display, cents_per_unit)."""
    section = None
    tier = None
    dims = []
    for raw in (PRICING.read_text() if text is None else text).splitlines():
        line = raw.split("#", 1)[0].rstrip()
        if not line.strip():
            continue
        if not line.startswith(" ") and line.endswith(":"):
            section = line[:-1].strip()
            tier = None
            continue
        stripped = line.strip()
        if stripped.startswith("- tier:"):
            tier = stripped.split(":", 1)[1].strip()
        elif section == "agentModel" and stripped.startswith("markup:"):
            if dec(stripped.split(":", 1)[1]) > 0:
                dims.append((AGENT_MODEL_COST_METER, "bex agent model usage (micro-USD)",
                             q12(MICRO_USD_CENTS)))
        elif ":" in stripped:
            key, val = (x.strip() for x in stripped.split(":", 1))
            if key == "tier":
                tier = val
                continue
            if key not in ("usdPerSecond", "usdPerByte", "usdPerGBSecond", "usdPerWeightedSecond",
                           "usdPerDomainSecond"):
                continue  # skip version:, workspace usdPerMonth (licensed SKU, not a meter), etc.
            rate = dec(val)
            if section == "keyvalue":  # one cost meter for every paid tier
                if rate > 0 and tier and tier != "free" and KEY_VALUE_COST_METER not in [d[0] for d in dims]:
                    dims.append((KEY_VALUE_COST_METER, "bex Key Value (micro-USD)", q12(MICRO_USD_CENTS)))
                continue
            rk = {"compute": "service", "postgres": "postgres"}.get(section)
            if rk is not None:  # instance_seconds, per tier
                if rate > 0 and tier and tier != "free":
                    dims.append((f"instance_seconds.{rk}.{tier}",
                                 f"bex instance_seconds {rk} {tier}",
                                 q12(rate * 100)))
            elif section == "bandwidth":
                dims.append(("egress_gib", "bex egress (per GiB)", q12(rate * BYTES_PER_GIB * 100)))
            elif section == "build":
                dims.append(("build_seconds", "bex build_seconds", q12(rate * 100)))
            elif section == "storage":
                dims.append(("storage_gb_hours", "bex storage (per GB-hour)", q12(rate * SECONDS_PER_HOUR * 100)))
            elif section == "disk":
                dims.append(("disk_gb_hours", "bex service disk (per provisioned GB-hour)",
                             q12(rate * SECONDS_PER_HOUR * 100)))
            elif section == "sandboxSnapshot":
                dims.append(("sandbox_snapshot_gb_hours", "bex sandbox snapshot storage (per GB-hour)",
                             q12(rate * SECONDS_PER_HOUR * 100)))
            elif section == "sandbox":
                dims.append(("sandbox_compute_seconds", "bex sandbox compute (weighted second)", q12(rate * 100)))
            elif section == "customDomains":
                dims.append(("custom_domain_hours", "bex custom domains beyond the plan (per domain-hour)",
                             q12(rate * SECONDS_PER_HOUR * 100)))
    return dims


def stripe(*args):
    out = subprocess.run(["stripe", *args, *STRIPE_GLOBAL_ARGS], capture_output=True, text=True)
    if out.returncode != 0 or (out.stdout.strip().startswith("{") is False and out.stdout.strip().startswith("[") is False):
        # stripe CLI prints errors to stdout as text; surface them
        raise RuntimeError(f"stripe {' '.join(args)}\n{out.stdout}{out.stderr}")
    payload = json.loads(out.stdout)
    if isinstance(payload, dict) and payload.get("error"):
        error = payload["error"]
        message = error.get("message", "Stripe returned an error") if isinstance(error, dict) else str(error)
        raise RuntimeError(f"stripe {' '.join(args)}\n{message}")
    return payload


def list_all(*resource):
    """List every object for a Stripe CLI resource, following id cursors."""
    items = []
    starting_after = None
    while True:
        args = [*resource, "list", "--limit", "100"]
        if starting_after:
            args.extend(["-d", f"starting_after={starting_after}"])
        page = stripe(*args)
        data = page["data"]
        items.extend(data)
        if not page.get("has_more"):
            return items
        if not data:
            raise RuntimeError(f"Stripe {' '.join(resource)} list returned has_more with no data")
        starting_after = data[-1]["id"]


def existing_meters():
    m = {}
    for it in list_all("billing", "meters"):
        m[it["event_name"]] = it
    return m


def ensure_meter(event_name, display, meters):
    if event_name in meters:
        it = meters[event_name]
        aggregation = it.get("default_aggregation", {}).get("formula")
        customer_mapping = it.get("customer_mapping", {})
        value_settings = it.get("value_settings", {})
        if (aggregation not in (None, "sum")
                or customer_mapping.get("type") not in (None, "by_id")
                or customer_mapping.get("event_payload_key") not in (None, "stripe_customer_id")
                or value_settings.get("event_payload_key") not in (None, "value")):
            raise RuntimeError(
                f"meter {event_name} exists with incompatible aggregation/mapping; "
                "repair it in Stripe before enabling billing")
        if it["status"] != "active":
            stripe("billing", "meters", "reactivate", it["id"])
            it["status"] = "active"
        return it["id"], "exists"
    it = stripe("billing", "meters", "create",
                "-d", f"display_name={display}",
                "-d", f"event_name={event_name}",
                "-d", "default_aggregation[formula]=sum",
                "-d", "value_settings[event_payload_key]=value",
                "-d", "customer_mapping[type]=by_id",
                "-d", "customer_mapping[event_payload_key]=stripe_customer_id")
    meters[event_name] = it
    return it["id"], "created"


def existing_price(lookup_key):
    data = stripe("prices", "list",
                  "-d", f"lookup_keys[0]={lookup_key}",
                  "-d", "active=true", "--limit", "2")["data"]
    if len(data) > 1:
        raise RuntimeError(f"multiple active Stripe prices use lookup_key {lookup_key}")
    return data[0] if data else None


def ensure_product_tax(product_id, tax_code):
    product = stripe("products", "retrieve", product_id)
    current = product.get("tax_code")
    current_id = current.get("id") if isinstance(current, dict) else current
    if current_id != tax_code:
        stripe("products", "update", product_id, "-d", f"tax_code={tax_code}")


def ensure_price(event_name, display, cents, meter_id, tax_code=None, tax_behavior=None):
    existing = existing_price(event_name)
    if existing:
        recurring = existing.get("recurring") or {}
        actual_cents = Decimal(str(existing.get("unit_amount_decimal")))
        if (existing.get("currency") != "usd"
                or existing.get("type") != "recurring"
                or recurring.get("interval") != "month"
                or recurring.get("usage_type") != "metered"
                or recurring.get("meter") != meter_id
                or actual_cents != cents):
            raise RuntimeError(
                f"active price {existing.get('id')} for {event_name} does not match "
                f"pricing.yaml/meter {meter_id}; deactivate or repair it before enabling billing")
        if tax_behavior:
            current_behavior = existing.get("tax_behavior", "unspecified")
            if current_behavior == "unspecified":
                stripe("prices", "update", existing["id"],
                       "-d", f"tax_behavior={tax_behavior}")
            elif current_behavior != tax_behavior:
                raise RuntimeError(
                    f"active price {existing.get('id')} for {event_name} has "
                    f"tax_behavior={current_behavior}, want {tax_behavior}; tax behavior "
                    "cannot be changed after it is fixed")
            product = existing.get("product")
            product_id = product.get("id") if isinstance(product, dict) else product
            if not product_id:
                raise RuntimeError(f"price {existing.get('id')} has no Product")
            ensure_product_tax(product_id, tax_code)
        return "exists"
    args = [
        "prices", "create",
        "-d", "currency=usd",
        "-d", f"unit_amount_decimal={plain(cents)}",
        "-d", "recurring[interval]=month",
        "-d", "recurring[usage_type]=metered",
        "-d", f"recurring[meter]={meter_id}",
        "-d", f"lookup_key={event_name}",
        "-d", f"product_data[name]={display}",
    ]
    if tax_behavior:
        args.extend(["-d", f"tax_behavior={tax_behavior}",
                     "-d", f"product_data[tax_code]={tax_code}"])
    stripe(*args)
    return "created"


def existing_coupons():
    return {it["id"]: it for it in list_all("coupons")}


def ensure_comp_coupon(coupons):
    existing = coupons.get(COMP_COUPON_ID)
    if existing:
        percent_off = existing.get("percent_off")
        if (not existing.get("valid", True)
                or percent_off is None
                or Decimal(str(percent_off)) != Decimal(100)
                or existing.get("duration") != "forever"):
            raise RuntimeError(
                f"coupon {COMP_COUPON_ID} exists but is not a valid perpetual 100%-off coupon")
        return "exists"
    coupon = stripe("coupons", "create",
                    "-d", f"id={COMP_COUPON_ID}",
                    "-d", "percent_off=100",
                    "-d", "duration=forever",
                    "-d", "name=bex comp — 100% off")
    coupons[COMP_COUPON_ID] = coupon
    return "created"


def validate_tax_gate(tax_code, tax_behavior, live):
    if bool(tax_code) != bool(tax_behavior):
        raise RuntimeError("--tax-code and --tax-behavior must be supplied together")
    if not tax_code:
        return 0
    if not tax_code.startswith("txcd_"):
        raise RuntimeError("--tax-code must be an operator-confirmed canonical Stripe txcd_* value")
    registrations = stripe("tax", "registrations", "list",
                           "-d", "status=active", "--limit", "100")["data"]
    matching_mode = [r for r in registrations if bool(r.get("livemode")) == live]
    if not matching_mode:
        mode = "live" if live else "test"
        raise RuntimeError(
            f"no active {mode}-mode Stripe Tax registration; refusing to mark the catalog tax-ready")
    return len(matching_mode)


def ensure_portal_configuration(dashboard_url):
    if not dashboard_url:
        return None, "skipped"
    parsed = urlsplit(dashboard_url)
    if (parsed.scheme != "https" or not parsed.hostname or parsed.username
            or parsed.password or parsed.path not in ("", "/")
            or parsed.query or parsed.fragment):
        raise RuntimeError("--dashboard-url must be an absolute HTTPS origin")
    origin = f"{parsed.scheme}://{parsed.netloc}"
    return_url = origin + "/usage"
    tagged = tagged_portal_configurations()
    if len(tagged) > 1:
        raise RuntimeError(f"multiple portal configurations carry {PORTAL_METADATA_KEY}=true")
    common = [
        "-d", f"default_return_url={return_url}",
        "-d", "features[payment_method_update][enabled]=true",
        "-d", "features[invoice_history][enabled]=true",
        "-d", "features[customer_update][enabled]=true",
    ]
    for i, field in enumerate(PORTAL_CUSTOMER_UPDATES):
        common += ["-d", f"features[customer_update][allowed_updates][{i}]={field}"]
    common += [
        "-d", "features[subscription_cancel][enabled]=false",
        "-d", "features[subscription_update][enabled]=false",
        "-d", f"metadata[{PORTAL_METADATA_KEY}]=true",
    ]
    if tagged:
        config = stripe("billing_portal", "configurations", "update", tagged[0]["id"], *common)
        status = "exists"
    else:
        config = stripe("billing_portal", "configurations", "create",
                        "-d", "name=bex billing portal", *common)
        status = "created"
    drift = portal_drift(config)
    if drift:
        raise RuntimeError(f"portal configuration {config['id']} still drifts after the write: " + "; ".join(drift))
    return config["id"], status


def tagged_portal_configurations():
    """bex's portal configurations: those tagged PORTAL_METADATA_KEY. Other
    products' configurations on the shared account are listed, never kept."""
    return [c for c in list_all("billing_portal", "configurations")
            if (c.get("metadata") or {}).get(PORTAL_METADATA_KEY) == "true"]


def portal_drift(config):
    """What in a portal configuration differs from bex's (w6/m627).

    A customer may update the payment method, see invoice history and change
    exactly PORTAL_CUSTOMER_UPDATES; never the email, the plan or the
    Subscription's existence. An empty list means no drift.
    """
    features = config.get("features") or {}

    def enabled(name):
        return bool((features.get(name) or {}).get("enabled"))

    drift = []
    for name, want in (("payment_method_update", True), ("invoice_history", True),
                       ("customer_update", True), ("subscription_cancel", False),
                       ("subscription_update", False)):
        if enabled(name) != want:
            drift.append(f"features.{name}.enabled={enabled(name)} want {want}")
    have = sorted((features.get("customer_update") or {}).get("allowed_updates") or [])
    if have != sorted(PORTAL_CUSTOMER_UPDATES):
        drift.append(f"features.customer_update.allowed_updates={have} want {sorted(PORTAL_CUSTOMER_UPDATES)}")
    return drift


def check_portal_configuration():
    """The read-only drift check of bex's portal configuration: the one tagged
    PORTAL_METADATA_KEY, other products' configurations unread. Returns the
    configuration id and its drift; raises when bex has no tagged configuration."""
    tagged = tagged_portal_configurations()
    if len(tagged) != 1:
        raise RuntimeError(f"want exactly one portal configuration with {PORTAL_METADATA_KEY}=true, found {len(tagged)}")
    return tagged[0]["id"], portal_drift(tagged[0])


def enabled_event_args():
    """The `-d enabled_events[i]=…` arguments for the full handled event set."""
    args = []
    for i, event in enumerate(WEBHOOK_EVENTS):
        args.extend(["-d", f"enabled_events[{i}]={event}"])
    return args


def webhook_receiver(webhook_url):
    """The receiving URL without its query: every endpoint that delivers to
    one bex-api route, whatever query parameter tells it apart (§5 rotation)."""
    return urlsplit(webhook_url)._replace(query="", fragment="").geturl()


def receiver_endpoints(webhook_url):
    """The enabled endpoints that deliver to webhook_url's receiver."""
    parsed = urlsplit(webhook_url)
    if parsed.scheme != "https" or not parsed.hostname or parsed.username or parsed.password:
        raise RuntimeError("--webhook-url must be an absolute HTTPS URL")
    receiver = webhook_receiver(webhook_url)
    return [e for e in list_all("webhook_endpoints")
            if webhook_receiver(e.get("url") or "") == receiver and e.get("status") != "disabled"]


def create_webhook_endpoint(webhook_url, live):
    """Create the endpoint at WEBHOOK_API_VERSION with exactly WEBHOOK_EVENTS
    and write its one-time signing secret to a mode-0600 file for
    stripe-billing-secret.sh — never echoed or passed on argv."""
    args = ["webhook_endpoints", "create",
            "-d", f"url={webhook_url}",
            "-d", f"api_version={WEBHOOK_API_VERSION}",
            "-d", "description=bex billing webhook (stripe-billing-setup.py)"]
    endpoint = stripe(*args, *enabled_event_args())
    secret = endpoint.get("secret")
    if not secret:
        raise RuntimeError(
            f"webhook endpoint {endpoint.get('id')} created but Stripe returned no "
            "signing secret; retrieve it from the Stripe Dashboard")
    mode = "live" if live else "test"
    secret_path = WEBHOOK_SECRET_DIR / f"stripe-webhook-secret-{mode}.env"
    secret_path.parent.mkdir(parents=True, exist_ok=True)
    fd = os.open(secret_path, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
    with os.fdopen(fd, "w") as f:
        f.write(f"BEX_STRIPE_WEBHOOK_SECRET={secret}\n")
    secret_path.chmod(0o600)
    return endpoint["id"], f"created (signing secret written to {secret_path}, mode 0600)"


def ensure_webhook_endpoint(webhook_url, live, add_missing_events=False):
    """Create or verify the billing webhook endpoint (w4/m81 t004).

    Idempotent by receiver within the run's mode: an enabled endpoint that
    delivers to the same URL, whatever its query parameter (a rotated one
    carries ?version=), must match the pinned API version and the exact event
    set or the run fails, and two of them (a rotation left half done) fail it
    too. add_missing_events (w2/070) is the one repair: when the endpoint's
    events are a strict subset of WEBHOOK_EVENTS at the pinned version, it
    appends the missing ones to that endpoint only, never removing an event.
    """
    if not webhook_url:
        return None, "skipped"
    matching = receiver_endpoints(webhook_url)
    if len(matching) > 1:
        raise RuntimeError(
            f"{len(matching)} enabled webhook endpoints deliver to {webhook_receiver(webhook_url)} "
            f"({', '.join(e['id'] for e in matching)}); bex-api holds one signing secret, so "
            "finish the rotation in docs/runbooks/stripe-billing-setup.md §5 first")
    if matching:
        endpoint = matching[0]
        drift = []
        if endpoint.get("api_version") != WEBHOOK_API_VERSION:
            drift.append(f"api_version={endpoint.get('api_version')!r} want {WEBHOOK_API_VERSION!r}")
        have_events = sorted(endpoint.get("enabled_events") or [])
        missing = sorted(set(WEBHOOK_EVENTS) - set(have_events))
        if add_missing_events and not drift and set(have_events) < set(WEBHOOK_EVENTS):
            stripe("webhook_endpoints", "update", endpoint["id"], *enabled_event_args())
            return endpoint["id"], f"updated (added {', '.join(missing)})"
        if have_events != sorted(WEBHOOK_EVENTS):
            drift.append(f"enabled_events={have_events} want {sorted(WEBHOOK_EVENTS)}")
        if drift:
            raise RuntimeError(
                f"webhook endpoint {endpoint['id']} for {webhook_url} drifted: "
                + "; ".join(drift)
                + "; repair or delete it in Stripe before enabling billing")
        return endpoint["id"], "exists"
    return create_webhook_endpoint(webhook_url, live)


def rotate_webhook_endpoint(webhook_url, live):
    """Create the replacement endpoint of a rotation (runbook §5).

    An endpoint's api_version cannot be changed in place, so the replacement
    is a second endpoint at WEBHOOK_API_VERSION delivering to the same
    receiver, told apart by ?version=<WEBHOOK_API_VERSION>, beside exactly one
    enabled endpoint at another version. Its signing secret goes to the same
    mode-0600 file as a creation's. Disabling and deleting the old endpoint is
    left to the operator, after the new one is proven.
    """
    if not webhook_url:
        raise RuntimeError("--rotate-webhook needs --webhook-url")
    current = receiver_endpoints(webhook_url)
    receiver = webhook_receiver(webhook_url)
    if len(current) != 1:
        raise RuntimeError(
            f"a rotation starts from exactly one enabled endpoint delivering to {receiver}; "
            f"found {len(current)} ({', '.join(e['id'] for e in current) or 'none'})")
    old = current[0]
    if old.get("api_version") == WEBHOOK_API_VERSION:
        raise RuntimeError(
            f"webhook endpoint {old['id']} is already at {WEBHOOK_API_VERSION}; nothing to rotate")
    new_url = f"{receiver}?version={WEBHOOK_API_VERSION}"
    endpoint_id, status = create_webhook_endpoint(new_url, live)
    return endpoint_id, f"{status} at {new_url}, beside {old['id']} ({old.get('api_version')})"


def main(live=False, tax_code=None, tax_behavior=None, dashboard_url=None, webhook_url=None,
         add_missing_webhook_events=False, portal_only=False, check_portal=False,
         rotate_webhook=False):
    global STRIPE_GLOBAL_ARGS
    STRIPE_GLOBAL_ARGS = ["--live"] if live else []
    if check_portal:
        # Reads bex's portal configuration and writes nothing.
        portal_id, drift = check_portal_configuration()
        if drift:
            raise RuntimeError(f"portal configuration {portal_id} drifted: " + "; ".join(drift))
        print(f"portal configuration: matches ({portal_id})")
        return
    if portal_only:
        # The portal step alone: no catalog, webhook or tax work runs, so the
        # one change this mode can make is to bex's own portal configuration.
        if not dashboard_url:
            raise RuntimeError("--portal-only needs --dashboard-url")
        portal_id, portal_status = ensure_portal_configuration(dashboard_url)
        print(f"portal configuration: {portal_status} ({portal_id})")
        return
    if rotate_webhook:
        # The rotation's first step alone: one new endpoint, nothing else.
        webhook_id, webhook_status = rotate_webhook_endpoint(webhook_url, live)
        print(f"webhook endpoint: {webhook_status} ({webhook_id})")
        return
    if add_missing_webhook_events:
        # The endpoint repair alone: no catalog, portal or tax work runs, so the
        # one change this mode can make is appending events to bex's endpoint.
        if not webhook_url:
            raise RuntimeError("--add-missing-webhook-events needs --webhook-url")
        webhook_id, webhook_status = ensure_webhook_endpoint(webhook_url, live, True)
        print(f"webhook endpoint: {webhook_status} ({webhook_id})")
        return
    dims = parse_pricing()
    meters = existing_meters()
    coupons = existing_coupons()
    registration_count = validate_tax_gate(tax_code, tax_behavior, live)
    print(f"== bex Stripe Billing setup — {len(dims)} priced dimensions from pricing.yaml ==\n")
    print(f"{'event_name':<38} {'unit_amount_decimal (¢)':<24} meter        price")
    for event_name, display, cents in dims:
        mid, mstat = ensure_meter(event_name, display, meters)
        pstat = ensure_price(event_name, display, cents, mid, tax_code, tax_behavior)
        print(f"{event_name:<38} {plain(cents):<24} {mstat:<12} {pstat}")

    print("\n== deactivating superseded kind-level meters ==")
    for name in SUPERSEDED:
        it = meters.get(name)
        if it and it["status"] == "active":
            stripe("billing", "meters", "deactivate", it["id"])
            print(f"  deactivated {name} ({it['id']})")
        else:
            print(f"  {name}: already gone/inactive")

    print("\n== Mode-B comp coupon ==")
    print(f"  {COMP_COUPON_ID}: {ensure_comp_coupon(coupons)}")

    where = (
        "lego/operator/config/prod/api-settings.yaml"
        if live
        else "the test cluster's bex-api (docs/runbooks/stripe-billing-setup.md §4), never in production's settings"
    )

    print("\n== Customer Portal ==")
    portal_id, portal_status = ensure_portal_configuration(dashboard_url)
    if portal_id:
        print(f"  configuration: {portal_status} ({portal_id})")
        print(f"  set BEX_STRIPE_PORTAL_CONFIGURATION_ID={portal_id} in {where}")
    else:
        print("  skipped (pass --dashboard-url to provision the scoped portal)")

    print("\n== Billing webhook endpoint ==")
    webhook_id, webhook_status = ensure_webhook_endpoint(webhook_url, live)
    if webhook_id:
        print(f"  endpoint: {webhook_status} ({webhook_id})")
        print("  feed the signing secret to stripe-billing-secret.sh as BEX_STRIPE_WEBHOOK_SECRET")
    else:
        print("  skipped (pass --webhook-url to provision the pinned endpoint)")

    print("\n== Stripe Tax gate ==")
    if tax_code:
        print(f"  ready: code={tax_code} behavior={tax_behavior} active_registrations={registration_count}")
        print(f"  set BEX_STRIPE_TAX_CODE and BEX_STRIPE_TAX_BEHAVIOR in {where}")
    else:
        print("  unconfigured (safe): no tax code was guessed and automatic tax stays off")
    print("\nDone.")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(
        description="Provision the bex Stripe Billing catalog (test mode by default)."
    )
    parser.add_argument(
        "--live",
        action="store_true",
        help="modify live-mode Stripe objects (default: test mode)",
    )
    parser.add_argument(
        "--tax-code",
        help="operator-confirmed canonical Stripe product tax code (txcd_*); requires --tax-behavior and an active registration",
    )
    parser.add_argument(
        "--tax-behavior",
        choices=("exclusive", "inclusive"),
        help="whether catalog prices exclude or include tax; requires --tax-code",
    )
    parser.add_argument(
        "--dashboard-url",
        help="trusted HTTPS dashboard origin; provisions a scoped Customer Portal configuration",
    )
    parser.add_argument(
        "--webhook-url",
        help="absolute HTTPS billing webhook URL (e.g. https://api.bex.co/v1/webhooks/stripe); "
             "provisions the pinned-version endpoint idempotently",
    )
    parser.add_argument(
        "--add-missing-webhook-events",
        action="store_true",
        help="with --webhook-url: ONLY append handled events the existing endpoint lacks "
             "(never removes one; refuses any other drift); skips every other setup step",
    )
    parser.add_argument(
        "--rotate-webhook",
        action="store_true",
        help="with --webhook-url: ONLY create a second endpoint at WEBHOOK_API_VERSION "
             "beside the one enabled endpoint at another version, its URL told apart by "
             "?version=; skips every other setup step (runbook §5)",
    )
    parser.add_argument(
        "--portal-only",
        action="store_true",
        help="with --dashboard-url: ONLY create or update bex's tagged Customer Portal "
             "configuration and verify it; skips every other setup step",
    )
    parser.add_argument(
        "--check-portal",
        action="store_true",
        help="read-only: exit 1 when bex's tagged Customer Portal configuration drifts "
             "(e.g. it still lets a customer change the billing email); writes nothing",
    )
    args = parser.parse_args()
    try:
        main(live=args.live, tax_code=args.tax_code, tax_behavior=args.tax_behavior,
             dashboard_url=args.dashboard_url, webhook_url=args.webhook_url,
             add_missing_webhook_events=args.add_missing_webhook_events,
             portal_only=args.portal_only, check_portal=args.check_portal,
             rotate_webhook=args.rotate_webhook)
    except RuntimeError as e:
        print(f"ERROR: {e}", file=sys.stderr)
        sys.exit(1)
