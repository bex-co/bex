# Runbook — Stripe Billing setup and activation

**Owner:** billing workstream · **Source:** [ADR040](../ADR040-billing-metronome.md) · **Status:** live

This runbook provisions and activates direct Stripe usage billing. Run every step in **test mode first**. Test and live objects are separate; a successful test setup does not configure live mode.

## 0. Preconditions

- Stripe CLI installed and authenticated to the intended account.
- Python 3.11+.
- The checked-in price sheet at [`lego/backend/internal/pricing/pricing.yaml`](../../lego/backend/internal/pricing/pricing.yaml).
- A public HTTPS bex-api origin for the webhook.
- `BEX_CP_DB_URI` enabled: the billing outbox lives in the control-plane database.
- A decided billing-start instant. Do not improvise the live epoch during deployment.

Confirm the Stripe account and mode before changing anything. Do not paste API keys into a command line, shell history, issue, or log.

## 1. Provision the test catalog

The script defaults to Stripe **test mode**:

```bash
python3 scripts/stripe-billing-setup.py \
  --dashboard-url https://dashboard.example.com
```

It reads `pricing.yaml` and creates or validates:

- one active usage meter and one monthly metered Price per paid dimension (20 with `custom_domain_hours`, Stripe's maximum per Subscription; Key Value as one cost meter since w5/m266);
- a Product for each newly created Price;
- the perpetual 100%-off coupon `bex-comp-100`;
- deactivation of superseded kind-level shadow meters;
- one metadata-tagged Customer Portal configuration with payment-method update, billing-information update (address, name and tax ID, never the email) and invoice history enabled, and Subscription cancellation/plan changes disabled.

The portal's name, address and tax ID are the same Customer fields the Billing page's **Billing info** writes (w6/m628, [billing-info.md](../render-artifacts/billing-info.md)), so either path changes what every later invoice prints. A name set in the portal is kept when the workspace is renamed, as a company name set in Billing info is.

The portal leaves out the email on purpose (w6/m627): a workspace's billing email is a plan-gated setting (Pro and higher; Hobby's is the owner's account email), changed only on the Billing page or over the API, where bex writes it to the Customer itself ([billing-email.md](../render-artifacts/billing-email.md)). After writing the configuration the script reads it back and stops if it still differs. `--check-portal` (add `--live` for production) is the read-only drift check: it reads only bex's tagged configuration, writes nothing, and exits 1 if, for example, the configuration still lets a customer change the email. `--portal-only --dashboard-url <origin>` updates that one configuration and runs no other setup step.

Run it a second time. Every active object and the coupon must report `exists`; the script must not create duplicates. If an active Price with a required lookup key has the wrong meter, currency, cadence, or amount, the script stops. Correct/deactivate the stale Stripe object deliberately, then rerun—never work around a catalog mismatch in bex code.

The lookup/event names are:

- `instance_seconds.service.{starter,standard,pro,pro-plus,pro-max,pro-ultra}`;
- `instance_seconds.postgres.{basic-256mb,basic-1gb,1c-2g,pro-4gb,basic-4gb}` (a high-availability database reports two instances' seconds against its plan's meter, so the standby bills like the primary, as on Render);
- `key_value_cost_microusd` — every paid Key Value tier, in micro-USD at $0.000001 per unit (w5/m266 D5; it replaced `instance_seconds.key_value.{starter,standard}`, whose Prices are retired);
- `egress_gib`, `build_seconds`, `storage_gb_hours`, `disk_gb_hours`, and `sandbox_compute_seconds` (one unit is one milli-vCPU-equivalent second; memory is folded into the quantity at ADR047's AgentCore reference ratio);
- `sandbox_snapshot_gb_hours` — a suspended sandbox's retained image (w22/m313, ADR023 § Sandbox snapshot storage): `sandbox_snapshot_gb_seconds` re-based to GB-hours at $0.056 per GB-month (Render's $0.08 × 0.70). Created on the live account 2026-11-10. bex-api does not hold it, so run this script on any other Stripe account before pointing bex-api at it. `sandbox_cpu_seconds` and `sandbox_memory_gb_seconds` have no Stripe meter of their own: from 2026-11-18T00:00:00Z a sandbox billed on use is exported on `sandbox_compute_seconds` as the weighted units that cost the same (w22/m314, ADR030 §17), so the script creates nothing for `pricing.yaml`'s `sandboxUsage` section and the catalog stays at 20.
- `custom_domain_hours` — the verified custom domains above the workspace plan's included count (w7/m429, [ADR030 §16](../ADR030-pricing.md)): `custom_domain_seconds` re-based to domain-hours at $0.175 per domain-month (Render's $0.25 × 0.70; `unit_amount_decimal` 0.02397260274 cents). Not created on any account yet. bex-api holds it (off every Subscription, its rows pending in the outbox) until `BEX_STRIPE_CUSTOM_DOMAIN_METER=1` in `lego/operator/config/api/deployment.yaml` (it is `"0"` there today). Run this script (`--live` for production), then set the flag in the next change; no card is charged for domains before that.
- `agent_model_cost_microusd` — the one platform model meter (ADR091 D1–D3): one unit is one micro-USD of customer price (upstream cost × `agentModel.markup`), priced at $0.000001 (`unit_amount_decimal` 0.0001 cents). Its rows export about 5 minutes after their hour closes rather than at the 48h ceiling, whatever `BEX_STRIPE_EXPORT_SETTLED` says. The per-model token meters are display only and have no Stripe meter. bex-api holds this meter (left off every Subscription, its rows kept pending in the outbox) until `BEX_STRIPE_AGENT_MODEL_METER=1` in `lego/operator/config/api/deployment.yaml`. Set it in the change that follows a run that created the Price on that account, test and live alike. Releasing the hold ships the held backlog within the 34-day backfill horizon.

  **Threshold billing is managed by bex on the item (ADR091 D10.2).** bex-api sets `billing_thresholds.usage_gte` on each Subscription's `agent_model_cost_microusd` item to the workspace's trust-tier charge threshold in micro-USD ($10 = `10000000` at T0, then $25 / $50 / $250, removed at T4): when it creates the item, when the emitter first syncs an existing Subscription in a process, on every tier-changing webhook, and in a sweep every `BEX_STRIPE_RECONCILE_INTERVAL` (default 5m, one replica at a time) for tier changes no webhook announces (a payment lock expiring) and failed updates (per-workspace backoff, 1 minute doubling to 1 hour). The sweep records the value it applied in `billing_trust` and calls Stripe only when the tier's value differs from it. Stripe then cuts a `subscription_threshold` invoice for that item alone (compute never triggers it); the cycle invoice bills only the remainder. Never set or edit these thresholds by hand or in the setup script: the emitter's first sync after a bex-api restart, or the workspace's next tier change, overwrites them. While the meter is held there is no item and no threshold. Stripe's threshold invoice is created as a draft that would auto-finalize an hour later; bex-api finalizes it on `invoice.created` so it is charged at once (probe 2026-11-05, recorded in w10/m14 t014).

Free tiers have no paid meter. Bytes are rebased to GiB and storage GB-seconds to GB-hours so the decimal Price fits Stripe's supported precision.

### Repricing a dimension (the 2026-10 Postgres catalog change, w2/m171)

A lookup key keeps its name when its rate changes, so the script refuses the stale active Price ("does not match pricing.yaml") instead of overwriting it. The w2/m171 change creates five Prices and retires two:

- **create** `instance_seconds.postgres.1c-2g` ($28.00/mo), `.pro-4gb` ($38.50/mo) and `.basic-4gb` ($52.50/mo) — new tiers, new meters;
- **replace** `instance_seconds.postgres.basic-256mb` ($4.90 → $4.20/mo) and `.basic-1gb` ($14.00 → $13.30/mo) — Render × 0.70 against Render's current $6 / $19.

With the Stripe admin, in test mode first and then live: retire the two stale Prices. Stripe refuses to archive a Price that is its Product's default, and an archived Price still holds its lookup key, so for each one clear the default (`stripe products update <product_id> -d default_price=""`) and then archive it and release its key in one call (`stripe prices update <price_id> -d active=false -d lookup_key=""`). The old Price stays attached to existing Subscription items by id and keeps billing them. Rerun the script so it creates the five Prices, and rerun it once more so every line reports `exists`. Existing Subscriptions move at their **next billing period** (user decision 2026-10-20). The billing emitter adds the three new tier items itself: before shipping a workspace's usage, `EnsureContract` gives an existing Subscription an item (no proration) for every catalog Price whose meter it does not yet rate, once per bex-api process. It never swaps a retired Price. A Subscription still on the old `basic-256mb` / `basic-1gb` Price already rates that meter, so it is left alone and reported (`billing: subscription … rates meter … with retired price …` in the bex-api log, operation metric `contract_retired_price`). After a Subscription's period boundary, swap those items in one update (delete the old item and add the catalog Price, `proration_behavior=none`) so the two never rate the meter together. Swap as soon after the boundary as you can: bex contract Subscriptions use `billing_mode=flexible`, where a mid-period swap with `proration_behavior=none` bills no usage from before the swap (Stripe, _Manage your usage-based billing setup_ § Update prices mid-cycle), and `create_prorations` would bill it at the old rate instead. Then confirm with a fresh `stripe subscriptions retrieve` that every live Subscription carries exactly one item per lookup key.

Run log (2026-10-31): live retired `price_1U50Y7…` (`basic-256mb`) and `price_1U50Y8…` (`basic-1gb`), created the five Prices, and a second `--live` run reported all 18 dimensions `exists`. Test mode has unrelated legacy precision drift on 11 non-Postgres Prices, so the full script refuses there; the Postgres rehearsal ran per-dimension. Nine live Subscriptions (18 items) still carry the retired Prices, all with period end 2026-11-16; their swap is tracked as `w2/058`.

Run log (2026-11-18, `w2/058`): the nine Subscriptions swapped to the catalog Prices in one update each, with `proration_behavior=none` and no invoice issued. A fresh live scan found no item on either retired Price and one item per lookup key on every Subscription. One Subscription had 18 h of small-tier usage before the swap (about $0.47 at the old rates), which went unbilled.

Run log (2026-11-19, `w5/180`): live only. Ten Subscriptions carried the retired `instance_seconds.key_value.{starter,standard}` items. Each one's 2026-11-16 cycle invoice was finalized, and neither meter had usage after the boundary. Each Subscription lost both items in one update with `proration_behavior=none`, and the update added `key_value_cost_microusd` where an item for it was missing. No invoice was issued. Both Prices are archived with their lookup keys released, and both meters are inactive. Test mode is still pending a test-mode Stripe CLI login.

Workspace plan fees (`pricing.yaml` `workspace.usdPerMonth`: Hobby $0, Pro $17.50, Scale $349.30) are monthly amounts, not usage meters. This script creates no Stripe Price for them, and none is needed: bex-api bills each calendar month's fee in arrears as an invoice item on the workspace's Subscription ([ADR030 §2](../ADR030-pricing.md#2-discount-policy)).

`BEX_STRIPE_PLAN_FEE_START` turns the fees on. It is an RFC 3339 instant in `lego/operator/config/api/deployment.yaml`, read only when Stripe is enabled, and it is not set today. From that instant bex-api emails every workspace already on Pro or Scale and charges it from 30 days later, and charges a new upgrade at once, so set it only as w4/m689/t012 says. An instant in the past counts as now: nothing before the notice or the upgrade is ever charged. Removing it stops the notices, the charges of months not closed yet and every mention of the fee; rows already written still go to Stripe.

### Optional Stripe Tax gate

Do not guess a Product tax code or create a registration as a software-deployment step. An accountable operator must first choose the canonical `txcd_*` classification, inclusive/exclusive behavior, and jurisdictions with tax counsel as needed, then create the collecting **test-mode** registration in Stripe. Only after those decisions run:

```bash
python3 scripts/stripe-billing-setup.py \
  --dashboard-url https://dashboard.example.com \
  --tax-code txcd_OPERATOR_CONFIRMED \
  --tax-behavior exclusive
```

The script refuses a partial choice, malformed code, missing active same-mode registration, incompatible existing Price behavior, or mismatched Product code. Omitting both Tax arguments is a safe supported state: catalog provisioning succeeds, the API/dashboard report `product_tax_not_configured`, and automatic tax stays off.

## 2. Create the restricted runtime key

Use a separate setup/admin credential for the script. For bex-api, create a Stripe **restricted API key** with only:

| Stripe resource | Runtime access | Why |
| --- | --- | --- |
| Customers | Write | search, create, and recover `bex_workspace=tea-…` Customers; name each after its workspace and rename it when the workspace is renamed; write the billing info a member sets on the Billing page (name, address, and the Customer's tax IDs: create and delete; w6/m628). If the key's permission UI lists Customer tax IDs apart from Customers, grant them Write too, or a billing info save with a tax ID answers 503 |
| Subscriptions | Write | list/create the complete metered contract, bind its default payment method, enable gated automatic tax, apply the comp coupon, and reset the billing cycle anchor to invoice usage before a workspace is deleted (ADR091 D10.4) |
| Prices | Read | validate/resolve all active lookup keys before subscription creation |
| Products | Read | verify the operator-confirmed Product tax code when the Tax gate is configured |
| Billing meters | Read | reconcile event names to meter ids and read bounded event summaries, including the per-Customer summaries settle before delete waits on (ADR091 D10.4) |
| Billing meter events | Write | export sealed usage |
| Invoices | Write | invoice preview and history; finalize threshold invoices (ADR091 D10.2); preview, finalize and pay (`off_session`) the settle-before-delete invoice and any unpaid one when a workspace or account is deleted (D10.4); list a written-off invoice's payments (D10.6) |
| Checkout Sessions | Write | create setup-mode hosted sessions and retrieve completed sessions |
| Payment Intents | Read | allow Checkout to resolve account-enabled dynamic payment methods for setup mode |
| Charges | Read | read the failed charge's card fingerprint when an invoice is written off (ADR091 D10.6, expanded from the invoice's payments) |
| Setup Intents | Read | verify the succeeded setup and owned payment method after the webhook |
| Payment Methods | Write | verify Customer ownership and read `card.funding`/`card.fingerprint` before binding defaults; detach a card refused at binding (prepaid, or linked to an unpaid write-off, D10.5–D10.6) and a deleted workspace's cards |
| Customer Portal | Write | create a short-lived session for the resolved Customer |
| Tax Settings, Registrations | Read | verify an active same-mode registration when the Tax gate is configured (`tax_settings_read` in Stripe's restricted-key error) |
| Billing credit grants / credit balance | Read | read the remaining credit balance + active grants for the usage surface's `credits` block (w5/m70), and before every agent-model threshold charge so credits pay first (ADR091 D10.2a, w6/m362 t017). Without it, the credits block is omitted and a threshold charge bills the card without counting credits; everything else is unaffected |

No runtime write access is needed for Products, Prices, meters, Coupons, Setup Intents, Tax settings/registrations, payouts, balances, disputes, account settings, or **credit grants** (a Stripe admin grants and voids credit by hand in the Dashboard, [ADR040](../ADR040-billing-metronome.md) § 5; the runtime key only reads balances). Portal **configuration** is setup/admin work; runtime only creates sessions against its `bpc_*` id. If Stripe's permission UI groups a read operation with a broader Billing category, choose the narrowest category that makes the documented calls succeed and record that exception in the credential inventory.

Verify the two operational reads by inspecting the returned JSON, not only the Stripe CLI process status: the CLI can exit zero while the body contains `error.code=more_permissions_required`. `/v1/billing/meters` must succeed with **Billing Meters Read** (`billing_meter_read`), and `/v1/tax/registrations` must succeed with **Tax Settings, Registrations Read** (`tax_settings_read`). Keep the complete error body out of evidence because it identifies the account and restricted key.

Store the value out of band as `BEX_STRIPE_SECRET_KEY` using the same custody pattern as [ADR019](../ADR019-infra-credentials.md). Never commit or log it. The installer accepts only `rk_*`; `rk_live_*` is additionally refused unless `BEX_STRIPE_ALLOW_LIVE=1` records a separate go-live decision. Rotate by adding a new restricted key, deploying it, verifying successful calls, then revoking the old key.

Run log (2026-12-22, `w5/232`): live. bex-api's key is `bex-api-runtime-r20261220` (`rk_live_…rG2S`), in `bex-system/bex-stripe` since 2026-12-20T06:39Z. At 2026-12-22T06:39:25Z it read Price `price_1U50Xz…` (`instance_seconds.service.starter`), its Product `prod_V5AtSs…` and its meter `mtr_61VEOVKW…` (`200` each), and an empty-body `POST` to each of the three was refused with `403 more_permissions_required`. From 2026-12-20T06:39Z to the check, bex-api logged no Stripe permission error, and its reject queue did not change. In the hour before the check it recorded 152 accepted meter events and 8 successful billing setups (Customer and contract items), with no failures. The key the 2026-11-19 `w5/180` run found writing all three is no longer in use.

### Radar rules for card binding (ADR091 D10.5)

bex refuses prepaid cards (`card.funding = prepaid`) and cards whose fingerprint is on an unpaid agent-model write-off in code, at Checkout completion, at workspace creation and when one becomes the default in the Customer Portal: the card is detached, never bound, and the workspace's billing readiness reports `paymentMethodRejection` (`prepaid_card` or `unpaid_balance`). Stripe Radar rules are configured in the Stripe Dashboard, not by the runtime or the setup script. **Optional, not a rollout gate (user decision 2026-11-12):** the bex checks above and Stripe's default risk blocking already apply, so apply the custom rules below only when abuse data calls for a second layer. Once per mode (test, then live), under **Radar → Rules**:

1. Keep Stripe's default rules on (block if CVC or postal-code verification fails, block highest-risk payments).
2. Enable **Request 3D Secure** for `:risk_level: = 'elevated'` and for SetupIntents when 3DS is recommended, so a card saved for off-session charges is authenticated at binding.
3. Add `Block if :card_funding: = 'prepaid'`. It duplicates the bex check earlier, so a prepaid card fails inside Checkout with Stripe's own message instead of after it. Rules on setup attempts need Radar for Fraud Teams; without it, the bex check alone applies.
4. Record the rule set (names and conditions, no account ids) in the credential inventory with the date and operator. Virtual cards stay allowed until abuse data says otherwise (D10.5).

### Invoice finalization grace rule

Stripe finalizes a cycle invoice one hour after its period ends. Until settled export is `on` ([§5](#settled-export-off-shadow-on)), bex exports an hour of usage only at its 48-hour ceiling ([ADR040 §3](../ADR040-billing-metronome.md#3-seal-emit-then-stamp)), so without a longer grace each cycle invoice leaves out its period's last ~47 hours. With settled export on, the rule is the backstop for an outage that holds an hour to the ceiling. Stripe adds usage that arrives after finalization to neither that invoice nor the next one. The Stripe admin sets this once on the **test** account and once on the **live** account, in the Dashboard (no API reads or writes the account setting):

1. Settings → Billing → Invoice → **Invoice finalization grace period** → **Add rule**.
2. Delay **72 hours** (Stripe's maximum). Conditions: **Has a metered price** and **Invoice is from a subscription cycle**.
3. Save. The rule applies to invoices created after it is saved, so set it before the next cycle boundary. It is reversible.

Activation check: after the next boundary creates the cycle drafts, `bex_billing_finalization_margin_seconds{billing_reason="subscription_cycle"}` on bex-api must be positive (72 h − 48 h seal − 1 h emitter interval is about 82,800 s) and `BillingCycleFinalizesBeforeExport` must be inactive. A negative value means the rule is missing, or does not match that invoice. Raising `BEX_STRIPE_SEAL_HOURS` above 71 hours also makes it negative.

## 3. Create and custody the webhook

The live endpoint's API version is `2026-06-24.dahlia`. It is in the `dahlia` release of the receiver's stripe-go, whose own `stripe.APIVersion` may be a later date in that release: events at the endpoint's version then count as skew, not drift (§5). `WEBHOOK_API_VERSION` in `scripts/stripe-billing-setup.py` records the same version, and `TestWebhookEndpointVersionSharesTheSDKRelease` fails when the two records disagree or stripe-go leaves their release. A registered endpoint belongs to exactly one deployment: the one that serves its URL publicly **and** runs a key of the same mode. Stripe issues a distinct signing secret per endpoint per mode, so an endpoint registered in one mode can never be verified by a deployment holding the other mode's secret — it fails at `webhook.ConstructEvent` with a 400 on every delivery until Stripe disables it. Register one only when such a deployment exists; a local test cluster does not need one (see the `stripe listen` form below). Create it with exactly the events consumed by payment onboarding and the m52 lifecycle:

```bash
stripe webhook_endpoints create \
  --url https://api.example.com/v1/webhooks/stripe \
  --api-version 2026-06-24.dahlia \
  -d 'enabled_events[0]=checkout.session.completed' \
  -d 'enabled_events[1]=invoice.payment_failed' \
  -d 'enabled_events[2]=invoice.payment_action_required' \
  -d 'enabled_events[3]=invoice.payment_succeeded' \
  -d 'enabled_events[4]=invoice.paid' \
  -d 'enabled_events[5]=customer.subscription.created' \
  -d 'enabled_events[6]=customer.subscription.updated' \
  -d 'enabled_events[7]=customer.subscription.deleted' \
  -d 'enabled_events[8]=customer.subscription.paused' \
  -d 'enabled_events[9]=customer.subscription.resumed' \
  -d 'enabled_events[10]=customer.updated' \
  -d 'enabled_events[11]=charge.dispute.created' \
  -d 'enabled_events[12]=charge.dispute.closed' \
  -d 'enabled_events[13]=invoice.voided' \
  -d 'enabled_events[14]=invoice.marked_uncollectible' \
  -d 'enabled_events[15]=invoice.created'
```

`charge.dispute.created`/`closed` (ADR091 D10.1) feed the agent-model trust tiers. ADR091 D10.2–D10.3 adds three invoice events. `invoice.voided` closes a failed invoice for the mint's `BILLING_BALANCE_DUE` refusal. `invoice.marked_uncollectible` records the agent-model share of a written-off invoice as bad debt (`billing_agent_model_writeoffs`). `invoice.created` lets bex-api finalize a draft `subscription_threshold` invoice at once, instead of after Stripe's one-hour draft window. With `invoice.paid`, it also records where a subscription invoice last billed the meter, which opens the workspace's agent-model charge window (ADR091 D10.2a). An endpoint provisioned before these lacks them; add them with `--add-missing-webhook-events` as below.

`customer.updated` (w2/070) runs the card check on a default card chosen in the Billing Portal (ADR091 D10.5–D10.6), audits the change as `UpdateWorkspacePaymentMethodEvent`, and records whether a payment method is left to charge (w10/080). An endpoint created before it lacks that event; `scripts/stripe-billing-setup.py --webhook-url <url> --add-missing-webhook-events` (add `--live` for production) appends the missing events to that one endpoint without removing any, refuses every other drift, and runs no other setup step.

Capture the returned signing `secret` once and store it out of band as `BEX_STRIPE_WEBHOOK_SECRET`. It is a distinct credential from the restricted API key. Do not paste it into git, `.env.example`, logs, or a ticket.

For local signature verification — the normal test-mode path, since a dev cluster has no public HTTPS origin — use Stripe CLI forwarding and its temporary signing secret. This registers no endpoint object: the secret it prints is ephemeral and belongs to that `listen` session, so put it in the gitignored `.env` for §4 and expect it to change on the next run. Never point a test-mode endpoint at the production URL to avoid running a local receiver; production holds only the live signing secret and will reject every test delivery.

```bash
stripe listen \
  --events checkout.session.completed,invoice.payment_failed,invoice.payment_action_required,invoice.payment_succeeded,invoice.paid,customer.subscription.created,customer.subscription.updated,customer.subscription.deleted,customer.subscription.paused,customer.subscription.resumed,customer.updated \
  --forward-to localhost:8090/v1/webhooks/stripe
```

An invalid or missing `Stripe-Signature`, or a mode mismatch, returns 400. Stripe retries every non-2xx answer, a 400 included: in live mode for up to three days, in a sandbox three times over a few hours. An API version other than stripe-go's is dispatched, never rejected: a different date in the same release counts `bex_billing_operations_total{operation="webhook_version",result="skew"}`, and another release counts `result="error"` and pages `BillingWebhookDrift`. A correctly signed event returns 204 only after its normalized ledger/state transaction commits. The account is shared with other products, so a `checkout.session.completed` for a session without bex's `bex_workspace` metadata is another product's: it is answered 204 and counted as `{operation="webhook_checkout",result="foreign"}`. With `BEX_STRIPE_WEBHOOK_SECRET` unset, the public route is not mounted. `checkout.session.completed` retrieves and verifies authoritative objects before binding defaults; lifecycle events require the immutable bex Subscription metadata.

## 4. Verify test-mode behavior

Create a dedicated test restricted key in Stripe Workbench, then put the test credentials in the gitignored `.env`:

```text
BEX_STRIPE_SECRET_KEY=<out-of-band restricted test key>
BEX_STRIPE_PUBLISHABLE_KEY=<the same account's pk_test_* key>
BEX_STRIPE_WEBHOOK_SECRET=<out-of-band test endpoint secret>
```

The rest is not secret. Production has it in `lego/operator/config/prod/api-settings.yaml`, which a test cluster does not use, so set it there on the Deployment, with an explicit recent epoch. Add `BEX_STRIPE_TAX_CODE` and `BEX_STRIPE_TAX_BEHAVIOR` only after the optional Tax gate above passes, and leave `BEX_STRIPE_API_URL` unset outside stub tests:

```bash
kubectl -n bex-system set env deployment/bex-api BEX_STRIPE_EPOCH=2026-07-26T00:00:00Z \
  BEX_STRIPE_PORTAL_CONFIGURATION_ID=<bpc_* id from setup> BEX_STRIPE_DUNNING_ENABLED=1
```

Then install the credentials into the cluster selected by `KUBECONFIG`/the current kubectl context. The installer rejects unrestricted `sk_*` keys, a publishable key of the other mode, malformed webhook secrets and a bex-api without an epoch of its own; it never prints secret bytes:

```bash
DRY_RUN=1 scripts/stripe-billing-secret.sh
scripts/stripe-billing-secret.sh
```

This creates or updates `bex-system/bex-stripe` and rolls bex-api. The Deployment references every Secret key as optional, so deleting/omitting the Secret preserves estimate-only behavior. Do not use the Stripe CLI login key as the durable runtime credential: create the dedicated restricted key from §2 even for a long-lived test environment. On macOS, the installer may read a missing test `BEX_STRIPE_WEBHOOK_SECRET` from the login keychain item `bex-stripe-test-webhook`; this fallback is never used with an `rk_live_*` runtime key.

Verify all of the following before live activation:

1. Startup logs say Stripe Billing is enabled without printing either secret.
2. A non-excluded workspace with sealed paid usage gains exactly one Customer with `bex_workspace=tea-…` and one live `bex_billing_contract=true` Subscription containing all 14 items.
3. Meter events use the expected per-tier/rebased event names and deterministic 64-character identifiers.
4. The usage REST, GraphQL, MCP, and dashboard surfaces retain the same fields and show a Stripe invoice preview; a simulated Stripe read failure falls back to `estimatedCost`.
5. A Mode-A excluded workspace creates no Customer or Subscription.
6. Applying Mode B produces a Subscription discount using `bex-comp-100` and a net-zero preview.
7. REST, GraphQL, and MCP return identical workspace-admin billing readiness. A non-admin is denied before any Stripe call, and every hosted return URL outside `BEX_DASHBOARD_URL` is rejected.
8. Setup-mode Checkout uses the existing Customer, USD currency, dynamic payment methods (no `payment_method_types`), no line items, and no Subscription creation. Completing it with a Stripe test payment method makes both Customer and existing Subscription defaults match; replaying the signed completion is harmless.
9. If the optional Tax gate is absent, readiness and invoice preview expose the explicit unconfigured reason and automatic tax stays off. If configured, the catalog and active test registration match and the resulting Subscription/invoice exposes Stripe's tax result.
10. The scoped Portal opens for the same Customer, permits payment/billing-information updates (no email change) and invoice history, returns only to the trusted dashboard origin, and cannot cancel or change the metered Subscription.
11. With dunning enabled in test mode, a failed/action-required invoice creates one visible grace deadline; duplicate and older events are retained without repeating the transition.
12. Grace expiry suspends only running App/Postgres/Key Value resources, never static content or tenant data; each changed resource has the exact billing ownership marker.
13. A newer successful payment enters recovery and resumes only resources whose exact marker remains. A pre-suspended, deleted, or independently re-marked resource remains untouched.
14. Polling repairs one deliberately missed webhook, owner notification failures retry independently, and the same lifecycle fields appear on REST, GraphQL, MCP, and the dashboard.
15. Removing `BEX_STRIPE_DUNNING_ENABLED` stops lifecycle processing without enabling live enforcement. Removing `BEX_STRIPE_SECRET_KEY` and restarting produces no Stripe network traffic and returns estimate-only usage.
16. `/metrics` reports `bex_billing_enabled=1`, bounded outbox/reject/ambiguity gauges, and only `operation`/`result` counter labels. No workspace, Stripe object, transaction, invoice, payment, request, or secret value is a label.
17. Every selected row reaches exactly one local terminal state: accepted rows become `emitted`, permanent 4xx rows become `rejected`, and an unstamped attempt older than 24 hours becomes `ambiguous` and cannot automatically replay.

For a disposable production-hosted test workspace, the cross-surface and hosted-session portion is reproducible without placing a Stripe credential in the verifier:

```bash
verify_dir="$(mktemp -d)"
BEX_VERIFY_SESSION_TOKEN=<out-of-band disposable admin session> \
BEX_VERIFY_WORKSPACE_ID=tea-... \
BEX_VERIFY_HOSTED_URL_FILE="$verify_dir/hosted.json" \
  scripts/stripe-billing-verify.sh
```

The script refuses a non-`tea-*` target, requires readiness `mode=test` with one Customer and one complete Subscription, compares normalized REST/GraphQL/MCP results, and validates only the returned Stripe HTTPS hosts. It never prints the Kratos session token or hosted-session URLs. When `BEX_VERIFY_HOSTED_URL_FILE` is set, the script exclusively creates that previously nonexistent file with mode `0600`; use its `checkoutUrl` in a private browser, complete Checkout with a documented Stripe test payment method, then `unlink "$verify_dir/hosted.json" && rmdir "$verify_dir"`. Re-run without the output-file variable and with `BEX_VERIFY_REQUIRE_PAYMENT_READY=1` to prove webhook completion bound the default payment method, then clean up the disposable workspace, Customer, and Subscription.

Steps 11–14 check each lifecycle state the same way. After advancing the workspace's Stripe test clock, assert the state it should now be in:

```bash
BEX_VERIFY_SESSION_TOKEN=<out-of-band disposable admin session> \
BEX_VERIFY_WORKSPACE_ID=tea-... \
BEX_VERIFY_EXPECT_STATUS=grace \
  scripts/stripe-billing-lifecycle-verify.sh
```

`BEX_VERIFY_EXPECT_STATUS` is one of `healthy`, `grace`, `enforcing`, `enforced`, `recovering`, `excluded` or `comped`; REST, GraphQL and MCP must all report it. With `BEX_VERIFY_KUBE_NAMESPACE`, it also checks the disposable App CRs: `BEX_VERIFY_RECOVERED_APP` must be billing-owned and then resumed, and `BEX_VERIFY_PRESERVED_APP`, suspended beforehand, must stay unowned and suspended. It never receives a Stripe key.

## 5. Operations: reconciliation and repair

All commands in this section run against the production deployment but permit only Stripe test-mode keys. Start a local port-forward to the authenticated control-plane API without printing its bearer token, then set `BEX_CP_URL`, `BEX_CP_TOKEN`, and the dedicated `rk_test_*` in a history-disabled shell.

Read-only reconciliation compares local quantities, normalized units, Stripe meter summaries, and the current rated invoice lines. Stripe summaries are eventually consistent, so rerun after a short bounded wait before declaring a mismatch:

```bash
scripts/stripe-billing-reconcile.sh report tea-... \
  2026-07-27T00:00:00Z 2026-07-28T00:00:00Z
scripts/stripe-billing-reconcile.sh issues
```

The report lists `instance_seconds.<resource_kind>.<tier>`, `key_value_cost_microusd`, `egress_gib`, `build_seconds`, `storage_gb_hours`, and `sandbox_compute_seconds` separately and exits non-zero for mismatches, rejected/ambiguous rows, duplicate local transaction ids, or duplicate rated lines. It refuses `rk_live_*`/`sk_live_*`, never passes a key on the process command line, and never prints a key or webhook secret.

A row whose window lies in a finalized cycle invoice's period but that was emitted after that invoice finalized is reported as `missed_invoice` (its `errorCode` field names the invoice) and the report exits non-zero. Stripe's meter summary includes such late events, so the summary comparison alone looks whole. Run the report over a period to confirm its cycle invoice carries the period's last hours; a draft cycle invoice is still open to usage and is never a miss.

Stripe refuses a meter-event value of more than 15 significant digits (`meter_event_value_too_many_digits`, since API version `2026-04-22.dahlia`), and bex also caps decimals at 12. bex therefore normalizes each scaled event independently (bytes→GiB, GB-seconds→GB-hours, sandbox CPU and memory→weighted units, cron seconds→tier compute units, Key Value seconds→micro-USD at the tier's `usdPerSecond` × 1,000,000) with exact rational arithmetic and half-up rounding to `min(12, 15 − integer digits)` decimal places (`pricing.StripeMeterDecimal`), or `min(6, 15 − integer digits)` for Key Value's micro-USD (`pricing.Sheet.KeyValueCostMicroUSD`, w2/146); reconciliation applies the identical per-event rule before summing, then compares with Stripe's double-precision sums within `settle.go`'s tolerance (`1e-6 + 1e-9 × sent`). Do not aggregate unrounded values first. A value whose integer part alone has more than 15 digits is never sent: it is held in the reject queue with the error code `meter_value_too_large` (w9-routine/m1191). Stripe invoice-line `quantity` is an integer presentation even when the underlying meter aggregate is decimal, so the harness separately proves the decimal meter summary and recomputes the rounded cent `amount` from `pricing.unit_amount_decimal`.

An invoice preview embeds only its first page of lines (10 in the current API). The harness follows the preview's `lines.url`, paginates every line, and expands each Price before comparing lookup key, quantity, rate, amount, and currency. Reading only `preview.lines.data` produces a false missing-line result for bex's 14-price contract.

Repair is explicitly dry-run-first:

```bash
scripts/stripe-billing-reconcile.sh repair TRANSACTION_ID acknowledge OPERATOR "reason"
scripts/stripe-billing-reconcile.sh repair TRANSACTION_ID retry OPERATOR "catalog corrected"
scripts/stripe-billing-reconcile.sh repair TRANSACTION_ID mark_repaired OPERATOR "summary proved receipt"
APPLY=1 BEX_STRIPE_SECRET_KEY=rk_test_... scripts/stripe-billing-reconcile.sh repair TRANSACTION_ID retry OPERATOR "catalog corrected"
APPLY=1 scripts/stripe-billing-reconcile.sh repair TRANSACTION_ID mark_repaired OPERATOR "summary proved receipt"
```

- `acknowledge` closes the issue while leaving the usage row held as evidence.
- `retry` is only for a definite permanent rejection after its cause is corrected and while its event remains inside the 34-day operational horizon. Applying it needs `BEX_STRIPE_SECRET_KEY`, as `repair-all … retry` does (below).
- `mark_repaired` stamps a rejected/ambiguous row only after reconciliation proves the provider-side outcome or an explicit provider adjustment was made.
- An ambiguous row can never use `retry`. Every applied resolution requires actor/reason and creates `billing.ResolveExportIssue` audit evidence.

`issues` and `repair` read the whole queue, page by page (`GET /v1/billing/export-issues?limit=1..500&after=<last transactionId>`). To work a whole class of rejects at once, use `repair-all` with the issue kind and the error code that `issues` shows, optionally limited to some usage kinds:

```bash
scripts/stripe-billing-reconcile.sh repair-all permanent_reject invalid_request_error retry OPERATOR "values fitted to 15 digits" sandbox_cpu_seconds,sandbox_memory_gb_seconds
APPLY=1 BEX_STRIPE_SECRET_KEY=rk_test_... scripts/stripe-billing-reconcile.sh repair-all permanent_reject invalid_request_error retry OPERATOR "values fitted to 15 digits"
APPLY=1 scripts/stripe-billing-reconcile.sh repair-all permanent_reject invalid_request_error acknowledge OPERATOR "past the 34-day horizon"
```

- It works oldest hour first, prints counts and the oldest and newest window (never a workspace id), and stops at the first answer it did not expect.
- `retry` skips every row whose hour is within an hour of the 34-day horizon, since an hourly emitter run could no longer pick it up. It lists those rows for `acknowledge`. Once the retry has run, the class's remaining open rows are exactly those, so `repair-all … acknowledge` closes them.
- It is a dry run unless `APPLY=1`. Applying a `retry` needs `BEX_STRIPE_SECRET_KEY`, the key of the account the target bex-api bills, so a live repair is told from a test one. A live key also needs `BEX_STRIPE_ALLOW_LIVE_REPAIR=1`, the go-ahead for that one repair: a misfired re-emission bills real money. Applying an `acknowledge` needs no Stripe key, because it only closes the issues in bex-api.

### Settled export: off, shadow, on

`BEX_STRIPE_EXPORT_SETTLED` in `lego/operator/config/api/deployment.yaml` decides when an hour of usage ships ([ADR040 §3](../ADR040-billing-metronome.md#3-seal-emit-then-stamp), w2/m1204). `off` ships every row but agent-model cost at the 48-hour ceiling. `shadow` still does, but stamps each pending row with when it settled and its quantity then. `on` ships each row once its kind's meters have finished with its hour, checked every 5 minutes; a row that never settles still ships at the ceiling.

- **Before `on`**, run `shadow` for seven days that include a bex-api rollout. `bex_billing_settled_export_mismatch_total` must not grow, and `BillingSettledExportMismatch` must stay inactive. The settle time after the hour, by kind, reads from `usage_hourly.settled_at` (read-only: `BEGIN READ ONLY` on `bex-db`).
- **After `on`**, `emitted_at − (window_start + 1 hour)` by kind shows the lag; expect minutes. `UsageSettledWatermarkStalled` names a kind that has not settled for 6 hours, usually because of an hour the rollup cannot meter (`UsageHourNearlyUnmeterable`). `BillingEarlyExportBehind` means rows that settled are not shipping.
- **To back out**, set `off` and deploy. Rows already exported stay exported, and the rest wait for the ceiling again.
- **To test a fixture's export** in test mode, there is no seal to shorten: `ClampSealHours` raises any `BEX_STRIPE_SEAL_HOURS` below the catch-up window to it. With `on`, a fixture's rows ship minutes after the rollup has metered their hour for every resource of their workspace. Seed through the meters (an App, a sandbox, a disk), not as bare `usage_hourly` rows, which have no coverage stream and wait for the ceiling.

### When `BillingPermanentRejectGrowing` pages

The reject queue is larger than 6 hours ago, so bex is still sending meter events Stripe refuses, and every new hour of that usage joins the queue. `BillingPermanentReject`, the warning for any open row, reaches only the daily digest. From 2026-11-21 it fired for three weeks while every sandbox CPU and memory hour was refused for having more than 15 digits, and nobody read it (w9-routine/m1191).

1. Run `scripts/stripe-billing-reconcile.sh issues` and read the error code and message the newest rows share.
2. Fix what produces them, and ship the fix. A retried row is sent again with the value computed from its stored quantity by the code then running, so retry only once production runs the fix. A retry before that is rejected again and reopens the issue.
3. Retry the class oldest first with `repair-all` before each row is 34 days old. Acknowledge, with the reason, every row past that horizon and every row Stripe refuses for falling outside the customer's subscription.
4. Usage replayed after the customer's invoice for that period is finalized reaches only Stripe's meter summary: Stripe adds a late event to no finalized invoice (its default grace is one hour after the period ends). Correcting a finalized invoice is a separate, manual decision.

### When `BillingPermanentRejectUnhandled` pages

The reject queue has not been empty for 72 hours, so its rows are waiting for a decision. `BillingPermanentRejectGrowing` pages only while the queue grows and `BillingPermanentReject` reaches only the daily digest, so a flat queue would otherwise wait there until its rows passed the 34-day horizon. Alertmanager mutes `BillingPermanentReject` while this fires (w2/137).

1. Run `scripts/stripe-billing-reconcile.sh issues` and group the open rows by issue kind and error code.
2. Retry, oldest first with `repair-all … retry`, each class whose cause is fixed and running on production, before its rows are 34 days old ([When `BillingPermanentRejectGrowing` pages](#when-billingpermanentrejectgrowing-pages), steps 2 and 3).
3. Acknowledge, with the reason, every row that will not be retried: past the horizon, outside the customer's subscription, or written off by decision (`repair-all … acknowledge`, which needs no Stripe key).

The alert reads stored history, so a Prometheus restart does not start the 72 hours over. It resolves at the first evaluation after the queue reads 0, and a reject after that starts the 72 hours over.

Prometheus scrapes each Ready bex-api pod's cluster-internal `:8091/metrics` (one target per replica, with a `pod` label; [ADR010](../ADR010-observability.md#bex-api-replicas-w21084)); the public product listener does not expose process metrics. The tested alerts are `BillingExportBacklog`, `BillingUsageBelowFloor` (non-zero usage older than `BEX_STRIPE_EPOCH` that Stripe would still accept — a warning; [settle it](control-plane-restore.md#6-billing-choose-the-export-floor-and-settle-the-gap)), `BillingPermanentReject`, `BillingPermanentRejectGrowing` (a queue larger than 6 hours ago — pages), `BillingPermanentRejectUnhandled` (a queue not empty for 72 hours — pages, and mutes `BillingPermanentReject`), `BillingExportAmbiguity`, `BillingLocalStampFailure`, `BillingProviderDuplicate`, `BillingInvoiceReadDegraded`, `BillingWebhookRejected` (a livemode mismatch or a handler failure — pages), `BillingWebhookDrift` (a signed event from another API release than stripe-go's — pages; another date in stripe-go's own release [alerts nobody](#rotate-the-live-webhook-endpoints-api-version)), `BillingWebhookSignatureRejects` (a burst of >5 signature failures in 15 minutes — a warning; a trickle is unsigned scanner/replay POSTs to the public endpoint and is ignored), and `BillingProvisioningFailure`. Each webhook fault pages through one alert only. The export backlog, reject queue and ambiguity alerts read gauges every pod sets from one database-wide query, so they take `max()` across the pods and carry no `pod` label: a rollout neither re-creates them nor restarts their start time (w2/137). Disabled billing (`bex_billing_enabled=0`) suppresses them all.

### Customer names: the invoices' Bill-to (w6/m628)

Stripe prints a Customer's name as its invoices' Bill-to. Before w6/m628 bex named every Customer by its workspace id; bex-api now names a new one after the workspace (its display name, else its slug) and renames it when the workspace is renamed, unless the name is a member's own (a company name set in Billing info, or a name typed into the portal). `scripts/stripe-customer-names.py` renames the Customers still named by their `tea-` id. It reads the workspaces' names from the control-plane database (`BEX_CP_DB_URI`, else `kubectl exec` into the CNPG primary of the cluster `KUBECONFIG` points at) and uses the `stripe` CLI's own key, test mode unless `--live`. It only ever considers a Customer tagged `bex_workspace`, since the account is shared, and prints Customer and workspace ids, never names, unless `--show-names`:

```bash
scripts/stripe-customer-names.py --live          # dry run: counts and the planned renames
scripts/stripe-customer-names.py --live --apply  # rename them; a re-run is safe
```

### Rotation and disable drill

Use add → deploy → verify → revoke, never in-place guessing:

1. Create a replacement test restricted key with the exact §2 permission inventory. Keep the old key active.
2. Put the replacement in the out-of-band/keychain custody source, run `DRY_RUN=1 scripts/stripe-billing-secret.sh`, apply it, and wait for both bex-api replicas plus `/healthz` and `/metrics`.
3. Run the read-only reconciliation, create/resolve one disposable Customer/Subscription, and verify no duplicate object or event quantity.
4. Revoke the old restricted key only after the replacement passes. Record key ids/fingerprints and timestamps, never values.
5. For webhook rotation, follow [Rotate the live webhook endpoint's API version](#rotate-the-live-webhook-endpoints-api-version) without `--live`, and prove a new test event reaches `pending_webhooks=0` before disabling the old endpoint. Do not revoke the only working secret first.

To disable, remove the out-of-band `bex-stripe` Secret and roll bex-api. Confirm `bex_billing_enabled=0`, estimate-only surfaces, continuing `usage_hourly` writes, zero provider traffic, and no alerts. Disabling emission does **not** pause or cancel existing Subscriptions. Restore the Secret, reconcile backlog before resuming, and confirm the unique Customer/Subscription counts and meter-summary quantities did not increase twice.

### Rotate the live webhook endpoint's API version

Rotate when stripe-go moves to another API release: `TestWebhookEndpointVersionSharesTheSDKRelease` fails that bump, and once it deploys `BillingWebhookDrift` pages for every event the old endpoint sends. Within one release there is one reason to rotate: a handler is about to read a payload field that Stripe added after the endpoint's version. Rotate before that handler ships, or it finds the field empty.

**Another date in the same release alerts nobody, on purpose.** Stripe's [webhook versioning guide](https://docs.stripe.com/webhooks/versioning) says an endpoint can move to any API version in the same major release without a change to the integration, so nothing is lost while the two dates differ, and they differ after every stripe-go bump that stays in the release. Until 2026-12-28 a warning, `BillingWebhookVersionSkew`, reported it. It fired every day from 2026-12-23, and only a rotation on the live, shared Stripe account could clear it, a change with its own risk and no other gain (w9-routine/184). The skew is still there to read: `bex_billing_operations_total{operation="webhook_version",result="skew"}`, drawn on the billing dashboard's "Billing operation errors" panel, a bex-api log line for each event, and the note `scripts/stripe-webhook-drift.sh` prints.

An endpoint's `api_version` cannot be changed in place: Stripe's update call accepts only `url`, `enabled_events`, `disabled`, `description` and `metadata`, and the Dashboard creates endpoints only at the latest version. The replacement is therefore a second endpoint, created through the API, on the same URL with a query parameter (`?version=<api version>`) that tells the two apart. bex-api ignores the query and verifies one signing secret. While both endpoints are enabled, one of them fails every delivery with a 400, and Stripe retries that delivery (live: for up to three days). Both endpoints receive the same event ids, so each event is processed through whichever endpoint bex-api holds the secret for, at most twice; every handler is idempotent on the event or object id. Nothing is lost as long as the old endpoint stays until the new one is proven. Stripe's own guide has the receiver hold both secrets and route by the query parameter. The order below reaches the same result with one secret.

Run it in a staffed window with a second operator present, test mode first (drop `--live`):

1. **Read the new release.** For a release change, compare its breaking changes in Stripe's changelog with the payload fields the lifecycle (`lifecycle.go`), trust (`trust.go`) and `customer.updated` (`portal_audit.go`) handlers decode. Checkout completion re-reads its session from Stripe.
2. **Record the version.** Set `WEBHOOK_API_VERSION` in `scripts/stripe-billing-setup.py` and both copies in §3 to stripe-go's `stripe.APIVersion` (`go run ./internal/billing/cmd/webhookcontract version` in `lego/backend`), in the change that bumps stripe-go or on its own, and ship it. Rotate right after it deploys.
3. **Create the replacement** beside the old endpoint:

   ```bash
   python3 scripts/stripe-billing-setup.py --live --rotate-webhook \
     --webhook-url https://api.bex.co/v1/webhooks/stripe
   ```

   It creates `https://api.bex.co/v1/webhooks/stripe?version=<WEBHOOK_API_VERSION>` at that version with exactly the sixteen §3 events, and writes its signing secret to `infra/local/stripe-webhook-secret-live.env` (mode 0600), never to the terminal. It refuses unless exactly one other enabled endpoint delivers to that URL and that one is at another version. Until step 4 the new endpoint's deliveries fail signature verification and wait for Stripe's retries, while the old endpoint still delivers every event.

4. **Deploy the new secret** as `BEX_STRIPE_WEBHOOK_SECRET` through `bash scripts/stripe-billing-secret.sh` (`DRY_RUN=1` first; it rolls bex-api), then delete the secret file. From here the old endpoint's deliveries fail and wait for retries, and the new one's succeed, Stripe's retries of its step-3 failures included.
5. **Confirm the new endpoint.** In Workbench → Webhooks, its Event deliveries since the roll succeed. On bex-api, `bex_billing_webhook_last_success_timestamp_seconds` advances, and `webhook_handler` and `webhook_version` errors do not increase. To back out, deploy the old secret again and disable the new endpoint: the old endpoint's retries then deliver what it failed.
6. **Disable, then delete the old endpoint** (`stripe webhook_endpoints update <old we_ id> -d disabled=true --live`, then `stripe webhook_endpoints delete <old we_ id> --live`). Stripe drops a disabled endpoint's pending retries; the new endpoint received the same events.
7. **Verify.** `BEX_STRIPE_SECRET_KEY=… bash scripts/stripe-webhook-drift.sh` exits 0 and names the `?version=` URL; it and `stripe-billing-setup.py --webhook-url` find an endpoint by its URL without the query, and both refuse two enabled endpoints on one URL. It prints no note about skew, and bex-api logs no version line for new events.

## 6. Activate live mode

Live catalog mutation is explicit and irreversible enough to require a second operator. This section is the executable go-live checklist (w4/m81): run it top to bottom in a staffed window; every prerequisite and decision is settled **before** the window opens.

### 6.0 Out-of-band prerequisites (days before)

1. **Stripe account live activation** — business verification complete and a payout bank account attached in the Stripe Dashboard. Without it, live charges fail regardless of anything below.
2. **Tax decision** — an accountable operator (with tax counsel as needed) confirms the canonical product tax code and behavior. Researched recommendation on record (2026-08-15): `txcd_10102000` (Platform as a Service — business use; bex is Render-class app hosting), alternative `txcd_10101000` (IaaS — business use) if positioned as raw metered compute; behavior `exclusive` (the USD/US/B2B convention). Both are effectively immutable once stamped on the catalog — the setup script refuses behavior changes after the fact. Then create the **live** Tax registration(s) per jurisdiction (Dashboard → Tax → Registrations; status must be Collecting). A test registration does not authorize live collection, and Stripe silently calculates **zero tax** in unregistered jurisdictions. Skipping tax entirely is a supported, explicitly-accepted-risk configuration: omit the pair and collection stays off.
3. **Epoch decision** — pick the exact cutover instant for `BEX_STRIPE_EPOCH` (RFC3339, with timezone). The emitter floor is `max(epoch, now − 34d)`: with epoch = cutover, every pre-cutover (test-period) `usage_hourly` row is permanently below the floor and is never billed to live customers. ⚠️ If the variable is omitted, the binary defaults the floor to `now − 34d` and would backfill up to 34 days of pre-cutover usage onto live cards — `scripts/stripe-billing-secret.sh` refuses to install a key until the deployed bex-api has the variable, so **never** deploy the live Secret by raw `kubectl` edit, only through the installer. Real usage below the epoch (the last test-period hours) raises `BillingUsageBelowFloor` for up to 34 days: write it off as [the restore runbook §6](control-plane-restore.md#6-billing-choose-the-export-floor-and-settle-the-gap) shows. After a database restore, choose the epoch by that section, not by this one.
4. **Dunning decision** — live enforcement is an operator choice (the w7/m52 test-only fence is lifted): `BEX_STRIPE_DUNNING_ENABLED=1` runs the grace → enforcement → recovery lifecycle against live non-payment; `0` means invoices are collected by Stripe's own retries only and nothing suspends a non-paying workspace. Record the choice.

Also note the cycle-anchor semantics: every subscription the client creates backdates its start to the **global epoch** (`BackdateStartDate`), so a workspace onboarded months after cutover still gets invoice periods aligned to the cutover anchor, not to its own signup. This bills only actual metered usage — it is a period-boundary alignment, not a retroactive charge.

### 6.1 Provision live Stripe objects (second operator present)

```bash
python3 scripts/stripe-billing-setup.py --live \
  --dashboard-url https://dashboard.bex.co \
  --webhook-url https://api.bex.co/v1/webhooks/stripe \
  # plus, if the tax decision is a go:
  --tax-code txcd_OPERATOR_CONFIRMED --tax-behavior exclusive
python3 scripts/stripe-billing-setup.py --live --dashboard-url ... --webhook-url ...   # identical second run
```

The second run must reuse every object (`exists` on all 14 meters/prices, the coupon, the portal configuration, and the webhook endpoint). The run emits two values: the scoped portal id for `lego/operator/config/prod/api-settings.yaml` (`BEX_STRIPE_PORTAL_CONFIGURATION_ID`, a `bpc_…` — **required** in live mode; the installer refuses a live key without it because the account-default portal allows subscription cancellation) and the webhook signing secret for `.env` (written to a mode-0600 file under `infra/local/`, never echoed — feed it to the installer as `BEX_STRIPE_WEBHOOK_SECRET`, then delete the file).

Before the first live cycle boundary, the Stripe admin also adds the 72-hour finalization grace rule on the live account ([§2, Invoice finalization grace rule](#invoice-finalization-grace-rule)).

Separately create the **live** restricted key with the §2 permission inventory and store it out of band, never alongside test secrets.

### 6.2 Pre-deploy checklist

1. Compare all 14 live lookup keys and rates with `pricing.yaml`.
2. Confirm `bex-comp-100` is valid, perpetual, and exactly 100% off.
3. Confirm the webhook endpoint URL, API version, and exact sixteen-event allowlist from §3 (the `--webhook-url` provisioning enforces these; this is the human double-check).
4. Confirm Stripe's account-level invoice, retry, and email settings, and that the recorded dunning decision matches `BEX_STRIPE_DUNNING_ENABLED`.
5. Confirm Checkout setup and the scoped Customer Portal round trip in test mode, including replay-safe completion and trusted returns.
6. Confirm `BEX_STRIPE_EPOCH` in `lego/operator/config/prod/api-settings.yaml` equals the decided cutover instant; understand that sealed rows after that instant and within the 34-day safety window can be backfilled and charged.

### 6.3 Cutover window (staffed)

1. **Reset the test-mode payment markers** so no workspace keeps paid access or usage export without a live card (the mode-flip upsert clears them lazily; this closes the window for workspaces not touched immediately):

   ```sql
   UPDATE billing_provider_mappings SET payment_method_bound_at = NULL WHERE livemode = false;
   ```

2. Ship the settings first, in `lego/operator/config/prod/api-settings.yaml`: the epoch (the cutover), the portal id, the payment gate, the dunning decision, and the tax pair if activated. Wait until Argo CD has deployed them. Then fill the live `.env`: `BEX_STRIPE_SECRET_KEY=rk_live_…`, `BEX_STRIPE_PUBLISHABLE_KEY=pk_live_…` and `BEX_STRIPE_WEBHOOK_SECRET=whsec_…`. Export `BEX_STRIPE_ALLOW_LIVE=1` — the single deliberate live gate.
3. `DRY_RUN=1 bash scripts/stripe-billing-secret.sh`, review the key list and the mode and epoch line, then run it for real (it writes `bex-system/bex-stripe` and rolls bex-api).
4. Verify startup: the log line reports Stripe Billing enabled with the decided epoch and webhook `true`; `bex_billing_enabled` is 1.

### 6.4 Post-cutover verification

1. Watch the eight `bex_billing_*` alerts through the window: provisioning errors, event rejects, outbox backlog/stamp failures, invoice-read degradation, duplicate Customer/Subscription alarms, and webhook signature/version/mode drift.
2. Confirm readiness self-healed: `workspaceBillingReadiness` reports `customerReady=false` for previously test-bound workspaces until they complete a live Checkout, and (if tax activated) `readiness.tax.configured=true` with `reason=payment_setup_required` until then.
3. Run the read-only drift report against live (allowed under the same flag; an applied `retry` needs `BEX_STRIPE_ALLOW_LIVE_REPAIR=1` of its own):

   ```bash
   BEX_STRIPE_ALLOW_LIVE=1 bash scripts/stripe-billing-reconcile.sh report <tea-workspace> <start> <end>
   ```

4. Drive one real workspace through live Checkout with a real card, confirm the portal round trip is scoped (no cancel/plan-change controls), and confirm the first invoice preview shows only post-epoch usage.

## 7. Rollback and incident response

To stop new Stripe activity without affecting operational metering:

1. Remove the `bex-system/bex-stripe` Secret. The payment-method gate goes off with it, and bex-api logs so; removing the secret key alone stops bex-api from starting while that gate is set.
2. Restart bex-api and verify estimate-only usage plus no Stripe calls.
3. Preserve `usage_hourly`, `billing_export_state`, first-attempt metadata, `billing_export_issues`, Customers, meters, Prices, coupon, and invoice evidence.
4. Decide separately whether live Subscriptions should remain active, pause, or cancel. Disabling emission does not cancel collection policy in Stripe.

Do not delete Stripe objects during an incident. A stamp failure after Stripe accepted an event is ambiguous; retrying within Stripe's documented 24-hour identifier window is deduplicated, while the application automatically quarantines an older attempt and forbids blind replay. A permanent 4xx dead letter remains durable until an audited acknowledgement, corrected retry, or reconciled repair.

For a suspected credential leak, disable billing, roll the affected key/endpoint secret, deploy the replacement, verify it, then revoke the old credential. Record the incident without recording secret values.
