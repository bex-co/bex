# ADR040 — Direct Stripe usage billing

**Status:** Accepted · **Owner:** backend/control plane · **Originally accepted:** 2026-07-17 · **Revised:** 2026-07-28 (w7/m53)

> The filename is retained for stable links. The original decision used Metronome as an intermediate rating service. w7/m50 replaces that sink with Stripe Billing; Metronome is no longer a runtime dependency.

## Context

[ADR023](ADR023-usage-metering.md) makes `usage_hourly` the durable operational usage record. [ADR030](ADR030-pricing.md) adds an advisory estimate from [`internal/pricing/pricing.yaml`](../lego/backend/internal/pricing/pricing.yaml). m47/m48 then introduced a sealed-row outbox and a real billing object on the REST, GraphQL, MCP, and dashboard usage surfaces.

The intermediate Metronome path duplicated customer, catalog, contract, credential, and collection concerns. Stripe Billing provides usage meters, metered Prices, Subscriptions, invoice previews/history, collection, discounts, and dunning in the same system. The control plane therefore sends sealed usage directly to Stripe.

The architecture keeps three responsibilities separate:

1. **Metering:** bex owns quantities in `usage_hourly`/`usage_monthly` whether billing is enabled or not.
2. **Advisory estimate:** `pricing.yaml` produces the fast `estimatedCost` shown to every workspace.
3. **Authoritative money:** Stripe rates metered Subscription items, produces invoices, and collects payment. The operator never imports billing code.

## Decision

### 1. One catalog, provisioned into Stripe

`pricing.yaml` remains the checked-in rate source. [`scripts/stripe-billing-setup.py`](../scripts/stripe-billing-setup.py) reads it and idempotently provisions the active Stripe catalog:

- ten paid `instance_seconds.<resource_kind>.<tier>` dimensions;
- `egress_gib`, rebased from bytes;
- `build_seconds`;
- `storage_gb_hours`, rebased from GB-seconds;
- `sandbox_compute_seconds`, measured in milli-vCPU-equivalent seconds with memory already folded into the quantity at ADR047's AgentCore reference ratio. Since w22/m314 the same meter also carries a sandbox billed on use: its `sandbox_cpu_seconds` and `sandbox_memory_gb_seconds` are exported as the number of weighted units that costs the same (quantity × the kind's rate ÷ the weighted rate), because the catalog has no room for two more items ([ADR023 § Sandbox CPU billed on use](ADR023-usage-metering.md#sandbox-cpu-billed-on-use-w22m314-adr104-d8));
- a stable perpetual 100%-off coupon, `bex-comp-100`.

Free and unknown tiers produce no paid meter event. The tier is the plan a service's instances run, not one saved for its next deploy ([ADR023 § Which plan an hour bills at](ADR023-usage-metering.md#which-plan-an-hour-bills-at-w6m609-2026-11-23), w6/m609). The setup script validates existing meter mappings and Price currency, cadence, meter, and amount before reusing them; catalog drift fails closed. Runtime subscription provisioning independently resolves the complete set of active Price lookup keys and refuses to create a partial contract.

Stripe owns authoritative rating. `pricing.yaml` remains visible because it also powers the low-latency estimate; an invoice may legitimately differ because of billing periods, discounts, taxes, credits, or provider rounding.

**Agent model SKU (2026-10-30, [ADR091](ADR091-agent-model-pricing.md)).** Platform-route agent model usage is one model-agnostic metered Price on the `agent_model_cost_microusd` meter at $0.000001 per unit (customer price = provider cost × 1.30), created by `scripts/stripe-billing-setup.py`. ADR091 D10 adds threshold billing for it ($10 Hobby / $50 Pro and Scale unbilled → immediate charge) and settle-before-delete.

**Key Value cost meter (2026-11-05, w5/m266 D5, user decision).** Stripe caps a Subscription at 20 items, one per billable dimension, and the catalog had 19 when Render's larger Key Value plans arrived (six more tiers). Key Value is therefore one cost-denominated dimension, `key_value_cost_microusd`, at $0.000001 per unit like the agent model SKU. bex-api rates each paid Key Value tier's sealed `instance_seconds` at that tier's `pricing.yaml` rate and sends micro-USD (`pricing.Sheet.KeyValueCostMicroUSD`, exact rational arithmetic from the rate literal). The catalog now has 18 dimensions. The invoice shows one Key Value line instead of one per plan; per-store detail stays on bex's Billing page. The retired `instance_seconds.key_value.{starter,standard}` Prices leave the catalog. Existing Subscriptions drop those items and gain the cost-meter item at their next period, with D2's `standard` repricing ($21 → $14), following the w2/058 pattern.

**Cron job per-minute rate (2026-11-29, w4/m715, [ADR030 §9](ADR030-pricing.md#9-workspace-plans-gate-renders-plan-features-w8-routinem137-w8-routinem138)).** From `pricing.yaml` `cronJob.billedFrom` (`2026-12-01T00:00:00Z`), cron job runs meter into `cron_instance_seconds` at Render's per-minute cron price × 0.70 rather than the 730-hour compute rate. Because the catalog is already at Stripe's 20 items per Subscription, `cron_instance_seconds` has no Stripe meter or Price of its own: `stripeMeterEvent` exports each paid cron row onto the existing `instance_seconds.service.<tier>` meter scaled by exact rational `cronRate / computeRate` (`pricing.Sheet.CronComputeUnits`, at most 15 significant digits and 12 decimal places). `ExportedUsageTotals` groups by `(kind, tier, resource_kind)` so `meterTargets` during settle-before-delete combines unscaled web/private/worker `instance_seconds` and scaled `cron_instance_seconds` onto the shared tier Stripe meter. Pre-cutover cron hours remain on `instance_seconds` and are never re-priced.

**Cron job minimum (2026-11-16, w9-routine/m448, [ADR030 §18](ADR030-pricing.md#18-each-cron-job-has-a-monthly-minimum-as-on-render-w9-routinem448-2026-11-16)).** It is the one usage kind that is not a meter, because the catalog is at Stripe's 20 items per Subscription. A `cron_minimum_microusd` row goes through the same outbox, with the same seal, floor, exclusions and attempt stamping. The Stripe sink sends it as a pending invoice item on the workspace's live Subscription ("Cron job minimum: <cron job>, <Month YYYY>"), with the row's identifier as its idempotency key. Settle before delete awaits no meter summary for it.

### 2. Workspace identity and Subscriptions

Each billable workspace maps to one Stripe Customer carrying metadata `bex_workspace=tea-…`. The client searches that metadata after a restart, caches the result, and creates with a deterministic idempotency key only when absent. Multiple matching Customers are an error rather than an arbitrary choice.

**The Customer is named after its workspace (w6/m628).** Stripe prints a Customer's name as its invoices' Bill-to, so every Customer bex creates (usage export, workspace creation, and one Checkout created, once its card binds) takes the workspace's display name, else its slug, and a workspace rename renames it, unless the name is a member's own: a company name set in the Billing page's Billing info (marked `bex_company_name`) or a name typed into the Stripe portal. Billing info keeps a company name, an address and one VAT or tax ID on the Customer, the fields the portal edits, so Stripe prints them on every invoice it finalizes afterwards; showing a tax ID collects no tax (§6). Customers named by their `tea-` id before then were renamed by `scripts/stripe-customer-names.py` ([billing-info.md](render-artifacts/billing-info.md)).

Each Customer gets one bex Subscription containing every active catalog Price. Subscription metadata carries both `bex_workspace` and `bex_billing_contract=true`; list-before-create plus a deterministic idempotency key makes reconciliation restart-safe. Multiple live bex Subscriptions are rejected to prevent double rating. The Subscription uses `charge_automatically`, so invoicing, payment attempts, and Stripe's configured retry policy are native Stripe behavior.

The billing epoch is also the optional Subscription backdate start. This aligns accepted backfill with the first billed service period.

**Workspace deletion cancels the Subscription, keeps the Customer (w1/m61).** When a workspace is deleted, the local billing rows (`billing_provider_mappings`, `billing_lifecycles`, and the rest of §51's cascade) drop with the tenant row, but that says nothing to Stripe — left alone, the metered Subscription would stay active against a Customer whose workspace no longer exists. So workspace delete runs a pre-cascade purger that calls `CancelContract`: it resolves the one live bex Subscription (skipping already-cancelled ones, so a retry is a no-op) and cancels it immediately with `invoice_now=true`, billing already-exported metered usage one last time. The Customer is deliberately **not** deleted — its invoice history must stay readable after the workspace is gone (the same cancel-not-delete stance as rollback, above). The purger runs before the tenant-row cascade specifically so the provider-mapping row still resolves the ids; it is gated on `BEX_STRIPE_SECRET_KEY`, so with Stripe disabled workspace delete is byte-identical. **Accepted loss:** usage still inside the seal window (`BEX_STRIPE_SEAL_HOURS`, §3) at delete time was never exported as a meter event and is therefore never billed — a deliberate small forfeit consistent with the seal-then-emit outbox, not a flush. A Mode-A (`billing_excluded`) workspace never had a Customer or Subscription, so its delete cancels nothing.

Payment onboarding never creates a second Subscription. A billing-role member or workspace admin (`can_manage_billing`, w1/m60) asks the shared billing core for a setup-mode Checkout Session. **Opening Checkout mints nothing in Stripe (w3-routine/m172).** A workspace that already owns a Customer gets a session scoped to it; one that does not gets `customer_creation=always`, so Stripe creates the Customer only when the user actually submits the form. Before w3-routine/m172 the session was preceded by `EnsureContract`, which minted a Customer plus a cardless Subscription for every click on "Add payment method" — and nothing reclaimed them when the user walked away, which is why Stripe accumulated empty `tea-*` Customers. Setup mode creates a SetupIntent and saves a future-use payment method without an initial charge. The server supplies `currency=usd` but deliberately omits `payment_method_types`, leaving Stripe's dynamic payment-method selection active. Success/cancel URLs must use the configured dashboard origin, and each request gets a bounded idempotency key plus a randomized eight-letter `integration_identifier` suffix.

The signed `checkout.session.completed` webhook is the source of truth, not the browser redirect. Its handler re-reads the Checkout Session from Stripe (only bex creates sessions, so its metadata is authoritative) and verifies test/live mode and the workspace relationship. A Customer the session itself created and no workspace has claimed is **adopted** — tagged `bex_workspace`, mapped, and seeded with the card's billing address — and only then is the one metered Subscription ensured, so a Subscription never exists before a card does. If the workspace acquired a different Customer meanwhile (two tabs, both completed), the losing Checkout-created Customer is deleted and the event acknowledged. The handler then re-reads the SetupIntent and PaymentMethod and idempotently sets the Customer and Subscription default payment method. Replayed delivery converges on the same defaults. Sessions opened before w3-routine/m172 still carry the pre-minted Subscription id in metadata, and that claim must still match.

**Who may own a Stripe Customer (w3-routine/m172).** A bex Customer exists only for a workspace that (a) bound a payment method, (b) is comped, (c) was provisioned by the operator (`provision`/`comp`) or by the usage emitter while the payment gate is off, (d) is mid-way through a still-live setup flow, or (e) was deleted and retired (anonymized tombstone kept for invoice history). Customer lookups read the persisted mapping before Customer Search, because Search's index lags writes and an adopted Customer must not be re-minted by another replica. While the payment gate is on, a leased reclaimer revisits each unbound, non-comped mapping at most daily and — once the Customer is older than 24h, its workspace has not opened Checkout in 24h, and Stripe shows no attached or default payment method, no invoice that ever carried money, no accrued charges in the open period, and no open Checkout session — cancels its bex Subscriptions, deletes the Customer, and drops the mapping. The same pass deletes Customers that an expired `customer_creation=always` session created on a failed submit and nobody adopted. With the gate off it does not run, because the emitter provisions cardless Customers on purpose. A Customer Portal session is likewise created only after `can_manage_billing` authorization (billing role or admin) and unique Customer/Subscription resolution, using an operator-owned configuration that enables payment-method and invoice management but not Subscription cancellation or plan changes.

**Workspace creation uses a pre-tenant SetupIntent (w4/m90).** An authenticated subject first reserves an opaque creation attempt and `tea-*` outside the tenant table. When policy requires or the user requests collection, the server creates exactly one Customer with the submitted billing email and attempt/workspace metadata, then one dynamically configured SetupIntent. Stripe.js receives only the publishable key and SetupIntent client secret. Finalization re-reads a succeeded Intent, verifies its Customer-bound PaymentMethod and mode, prepares the one metered contract, and atomically inserts the tenant, owner membership, billing mapping, lifecycle marker, and billing email. Until that transaction commits the workspace cannot appear in ordinary workspace reads. Attempts are subject-bound, expiring, idempotent, and reclaimed by a leased cleanup worker that cancels any provisional Subscription and deletes the provisional Customer — located by its attempt metadata when the id never reached the database (a failed SetupIntent create or local write, w3-routine/m172). This flow does not borrow an existing workspace's Customer or payment marker and does not rely on a browser redirect as proof.

### 3. Seal, emit, then stamp

The m47 outbox remains:

1. roll usage into `usage_hourly`;
2. wait until the row is settled (below) or reaches the 48-hour ceiling (`BEX_STRIPE_SEAL_HOURS`);
3. select non-excluded `pending` rows at or after `max(BEX_STRIPE_EPOCH, now − 34 days)`; when ADR046's gate is enabled, also require a webhook-stamped payment method or Mode-B comp;
4. ensure the Customer and Subscription;
5. persist the deterministic identifier, meter name, and immutable first-attempt timestamp before any provider call;
6. send one Stripe meter event per paid row; and
7. atomically stamp accepted rows `emitted`, hold permanent rejects, and leave retryable outcomes `pending`.

**Settled export (w2/m1204, amended 2026-12-25).** A row is final once every meter that can still write its hour has finished with it, not after a fixed delay. `BEX_STRIPE_EXPORT_SETTLED` chooses the rule. With `on`, a row is exported when its kind's settled predicate holds for its hour and its hour started at least 1 h 5 min ago. The emitter checks every 5 minutes, on the pass that already ships the fast kinds. Any other row waits for the ceiling, as every row does with `off`. The predicates (`store.settledUsage`):

- **The rollup's kinds** (`instance_seconds`, `cron_instance_seconds`, `build_seconds`, `egress_bytes`, `storage_gb_seconds`, `storage_capacity_gb_seconds`) read the workspace's watermark for the kind (`usage_settled_watermarks`). The rollup writes it after each complete pass, from the coverage walk the unmetered-hour gauge reads. It is the start of the workspace's oldest fillable hole of that kind, capped at the end of the pass's window. A resource with an unmetered hour therefore holds every row of its kind in its workspace, and a resource the walk cannot see yet holds them too: a pass that meets a failure with no coverage trace (a list it could not read, a health record it could not write) writes no rollup watermark. The rule is workspace-wide on purpose. `build_seconds` and `egress_bytes` freeze their billed quantity against the month's earlier rows (`UsageBefore`), so a later row exported before an earlier one of another resource would make both spend the same allowance.
- **Disk and custom domains** each have one fleet watermark, from the meter's own cursor. Disk takes the hour after its newest window, or its oldest fillable hole if earlier, because the disk meter re-meters every disk from that hole. Custom domains take the hour after `usage_meter_cursors`.
- **The sandbox kinds** read their meters' own state. Compute and memory wait while a running sandbox was last observed inside the hour. CPU waits while a running interval overlapping the hour is not read through it, including a window deferred on a read error. Snapshot storage waits while a sized object retained in the hour has not accrued through it, or a retained object is still unsized.
- **The cron minimum** is written once and is always settled. Agent-model cost stays a fast kind. Every other kind (the `object_storage_*` kinds, which are never billed) waits for the ceiling, and so does every `egress_bytes` row of a workspace that has object storage: its downloads are read from logs that arrive hours late ([ADR112 D2](ADR112-object-storage.md)), and a service's later row exported before them would spend the same allowance.

The ceiling stays: the earlier of `now − BEX_STRIPE_SEAL_HOURS` and the hour no catch-up can write (`store.UsageSettledBefore`, w2/m1203), so an outage that stops a meter only delays its rows. [w2/m1203](../.pm/w2/done/m1203/README.md) makes an exported row unchangeable by construction, which settled export relies on: a write that reaches one is refused or moved to the open hour, and counted.

The switch goes `off` → `shadow` → `on`. In `shadow` the ceiling still exports every row, but each pass stamps a pending row with when it settled and its quantity then (`usage_hourly.settled_at`, `settled_quantity`). The export counts `bex_billing_settled_export_mismatch_total{kind, reason}`: `quantity` when the row changed after it settled, and `order` when an allowance meter's row settled after a later row of its workspace's month had. `on` follows a week of `shadow` with no mismatch and at least one bex-api rollout. Its alerts are `BillingSettledExportMismatch`, `UsageSettledWatermarkStalled` (a kind's oldest watermark more than 6 hours behind) and `BillingEarlyExportBehind` (a row that ships before the ceiling pending for more than 6 hours).

Why the delay was 48 hours: the first version of this section (w7/m47, `e4f8308592`) sealed rows at the rollup's catch-up horizon, `store.UsageCatchupWindow`, sized for Prometheus retention and a weekend outage, because Metronome invoiced monthly and the export's latency was immaterial. The Stripe pivot (w7/m50) kept it, but Stripe finalizes a cycle invoice an hour after the period, so each period's last ~47 hours reached no invoice (below). A production read of 30 days in December 2026 found a row final a median 28 minutes after its hour (p90 52, worst about 60). A settled export checked every 5 minutes would have sent every row of the 2026-11-16 boundary before its cycle invoice finalized.

The 34-day cap stays inside Stripe's 35-calendar-day past-timestamp limit and prevents first enable from billing unbounded history. A future timestamp is never manufactured.

Rows below `BEX_STRIPE_EPOCH` are never sent, and the outbox gauges leave them out. `bex_billing_outbox_below_floor_rows` counts the non-zero ones Stripe would still accept, and `BillingUsageBelowFloor` warns while there are any, because a floor moved past real usage otherwise loses it without a sign (w9-routine/165). After a database restore the floor is chosen by [the restore runbook §6](runbooks/control-plane-restore.md#6-billing-choose-the-export-floor-and-settle-the-gap): the recovered database no longer knows what the old cluster sent.

Under [ADR046](ADR046-payment-onboarding-and-paid-gating.md), cardless rows remain pending rather than being stamped or treated as errors. That prevents `ensureBillingSetup` from creating a Customer/Subscription for drive-by free workspaces; once the marker binds, still-in-horizon rows enter the ordinary idempotent path on the next pass. Mode-A exclusion and Mode-B rated-but-free comp behavior are unchanged.

The meter-event `identifier` is the SHA-256 hash of normalized resource kind, service id, meter kind, tier, and UTC hour. Stripe enforces identifier uniqueness within a rolling 24-hour period. Because the emitter retries hourly, an ordinary crash between event acceptance and the local stamp is deduplicated. This is a bounded provider guarantee, not mathematically strict exactly-once delivery. `billing_export_attempted_at` therefore never moves: once an unstamped attempt exceeds 24 hours, the row becomes `ambiguous`, a durable `stamp_ambiguity` issue is created, and automatic replay stops. An operator must compare the local row with Stripe meter summaries and invoice lines, then explicitly `mark_repaired` or `acknowledge`; ambiguity can never use the automatic `retry` action.

A retryable network/5xx/429 failure leaves its row pending for the next cycle while accepted siblings are stamped independently. A permanent non-429 4xx becomes a durable `permanent_reject` issue and the row becomes `rejected`; it is never falsely stamped emitted and cannot hot-loop the outbox. Repair is dry-run-first and audited. `retry` is allowed only for a definite permanent reject whose event timestamp remains inside the 34-day operational backfill horizon; `mark_repaired` records an externally reconciled outcome without manufacturing another provider event.

**`instance_seconds` correction (w4/m173).** Before the w4/m173 meter correction, `instance_seconds` rows over-counted short-lived, sidecar-bearing and rolled-over instances (ADR023 §Instance running time). Meter events already exported from those rows carry the old quantities. They are not repaired (user decision 2026-12-23): only bex's own workspace had such events, at no more than about $104–108 over list price, so they stay as internal history. A repair, had one been wanted, would have gone through the dry-run, audited `mark_repaired` path above, never a fresh provider event for an hour that was already emitted.

**Unmetered cron runs (w4/580).** Until 2026-11-16 the meter missed every manual cron run, and every run of a cron job whose name has 28–30 characters (w4/m322). Those hours stay as recorded. A read-only production query on 2026-12-23, over records that begin on 2026-09-25, found such cron jobs only in bex's own workspaces, and the one billed among them, `bex`, is short by at most $0.14 at Starter's list price. The run times were deleted with the cron jobs, so no exact repair is possible.

The internal control-plane operations API exposes bounded local rows and issue context, never secret values or payment payloads. [`scripts/stripe-billing-reconcile.sh`](../scripts/stripe-billing-reconcile.sh) compares each normalized paid dimension with Stripe's eventually consistent meter-event summaries and invoice-preview lines, fails on mismatch/reject/ambiguity/duplicate evidence, and refuses every live key.

**A cycle invoice waits for the period's last exported hour (w2/m1178, amended 2026-12-15).** Meter events are timestamped at their hour's start. While a row is exported only at the ceiling (`BEX_STRIPE_EXPORT_SETTLED` off or shadow), the last hours of a billing period reach Stripe about 48 hours after the period ends. Stripe finalizes a cycle invoice one hour after the period ends by default and adds later usage to neither that invoice nor the next one. Without a longer delay every cycle invoice leaves out its period's last ~47 hours (measured on production for the 2026-10-16 and 2026-11-16 boundaries; see the milestone README). The invariant is:

> seal + export interval + margin ≤ the draft's scheduled finalization delay

The mechanism is layered, and the first two are what the invariant rests on:

1. **A Stripe finalization grace rule of 72 hours** (Stripe's maximum) on invoices that have a metered price and come from a subscription cycle, set by the Stripe admin on the test and live accounts ([runbook §2](runbooks/stripe-billing-setup.md#invoice-finalization-grace-rule)). With a 48-hour seal and an hourly emitter it leaves about 23 hours of margin. It is the outage backstop and stays after the settled export below.
2. **Settled export** ([w2/m1204](../.pm/w2/blocked/m1204/README.md), after [w2/m1203](../.pm/w2/done/m1203/README.md); see above): a row is exported once every meter that can still write its hour has finished, with the 48-hour seal only as the ceiling. Production rows are final a median 28 minutes after their hour, so with `on` the whole period reaches the invoice within minutes of the boundary and the 72-hour rule only matters in an outage.
3. **The margin is measured, not assumed.** bex-api reads `automatically_finalizes_at` and `period_end` from each `invoice.created` cycle draft and publishes `bex_billing_finalization_margin_seconds` (finalization − period end − seal − emitter interval, smallest for the newest period). `BillingCycleFinalizesBeforeExport` fires below one hour of margin and `BillingExportBehindSeal` fires when the oldest sealed row is more than 50 hours old. Billing is never refused on a configured grace, because a config value cannot prove what the Dashboard holds and refusing would stop every export, which is worse than the loss.
4. **A workspace deleted while its cycle invoice is a draft** has that invoice finalized and charged by the settle-before-delete path (`ChargeBalance`), after Stripe's summaries cover the export.
5. **`stripe-billing-reconcile.sh report` flags `missed_invoice`**: an emitted row whose window lies in a finalized cycle invoice's period but that was emitted after the invoice finalized.

Not chosen: bex scheduling `automatically_finalizes_at` on every draft (a second finalization mechanism beside Stripe's, with no gain once the grace rule and the settled export exist; revisit only if the 72-hour cap is outgrown), sealing a period's last hours early (breaks the invariant above that an exported hour is final), and billing missed hours as invoice items on the next invoice (a second rating path beside Stripe's). Usage that earlier cycles left off their invoices has no retroactive charge by default, because Stripe cannot add it to a finalized invoice; charging it with hand-made invoice items is the account owner's decision.

### 4. Invoice reads preserve the m48 public contract

The existing public `billing` shape does not change:

- `currentCost` comes from Stripe's current Subscription invoice preview;
- `invoices` comes from non-draft invoices for that Customer and Subscription;
- Stripe minor-unit USD totals are normalized to the existing major-unit strings;
- each amount is reported as three figures rather than one net number (w6/m98): `amountUsd` is the **gross** rated charge (Stripe's invoice `subtotal` — before invoice-level discounts, before billing credit, before tax), `creditsAppliedUsd` is the [ADR071](ADR071-tenant-billing-credits.md) credit-grant consumption Stripe applied to that invoice, and `amountDueUsd` is Stripe's own `amount_due`. Reading the invoice `total` as the current cost made a period whose usage a credit grant fully covered render as `$0.00` beside a nonzero charge tree; credit consumption is reported beside the charge, never folded into it. Mode B comps stay netted out of `amountDueUsd` and are **not** counted as credit — Stripe lists both in `total_pretax_credit_amounts`, and only `credit_balance_transaction` entries are grant consumption;
- each invoice carries Stripe's own `hosted_invoice_url` as `hostedInvoiceUrl` and `invoice_pdf` as `invoicePdfUrl` (w6/m625): the Billing page's Pay Now on an open invoice and Download PDF on each, as Render's Billing page offers ([capture](render-artifacts/billing-invoices.md)). A link Stripe does not give is omitted (null on GraphQL), and both ride the same `can_view_billing` gate as the rest of the object;
- failures degrade to estimate-only rather than turning the usage endpoint into a 500.

REST `GET /v1/usage`, GraphQL `usage`, MCP `get_usage`, and the dashboard continue to share the same service result. The requested calendar usage period still controls the quantities and estimate; Stripe's own invoice period is returned inside each billing amount.

### 5. Exclusions and comps

- **Mode A — structural exclusion:** `tenants.billing_excluded=true` removes a workspace from the outbox selection. Usage reads never create a Customer, so the workspace has no Stripe Customer, Subscription, events, or collection risk. It still sees `estimatedCost`.
- **Mode B — rated but free:** `CompCustomer` ensures the Customer/Subscription and applies `bex-comp-100` with no proration. Stripe still produces rated line items and invoice history, while the perpetual discount makes the net charge zero.

Both controls are admin-only and audited. Tenants cannot edit their own billing status.

### 6. Stripe Tax is an explicit activation gate

Tax collection stays off unless all of these are true in the same Stripe mode:

1. an operator supplies a canonical Stripe Product tax code (`txcd_*`) and explicitly chooses inclusive or exclusive Price behavior;
2. every catalog Product and Price matches those choices;
3. Stripe reports at least one active Tax registration; and
4. payment setup completes for the Subscription.

No code path guesses the legal/product classification or creates a registration. Before the gate passes, REST, GraphQL, MCP, and the dashboard return an explicit unconfigured reason and never claim tax is collected. Once it passes, Checkout collects billing address and tax-ID inputs on Stripe's hosted page, and the completion handler enables `automatic_tax` on the existing Subscription. This is configuration enforcement, not legal advice, registration, filing, or remittance.

### 7. Durable dunning and reversible enforcement

When both Stripe runtime and webhook secrets are configured, `POST /v1/webhooks/stripe` is mounted outside OAuth because `Stripe-Signature` is its credential. The handler reads a bounded body, verifies the signature, stripe-go v86 API version `2026-06-24.dahlia`, and test/live mode before dispatch. It accepts Checkout completion plus invoice payment failed/action-required/succeeded/paid and Subscription created/updated/deleted/paused/resumed. Checkout completion performs the ownership-checked default-payment-method binding above.

Every accepted collection event is reduced to identifiers, mode, provider time, normalized outcome, and bounded reason in one Postgres transaction; the signed body and payment details are never stored. Event id is the idempotency key. A provider timestamp makes stale/reordered events ledger-only facts, while a bounded Stripe Subscription poll feeds the same transition engine when a webhook is missed. Events for objects without immutable `bex_workspace` and `bex_billing_contract=true` Subscription metadata are acknowledged and ignored rather than poisoning retries.

The state ladder is `healthy → grace → enforcing → enforced → recovering → healthy`. A failed/action-required invoice or non-collectible Subscription opens one durable grace deadline. Payment recovery before the deadline cancels enforcement; recovery after enforcement reverses it. Workers claim due rows with a database lease, so replicas and restarts cannot create parallel ownership. `excluded` and `comped` are terminal collection exceptions until an audited operator changes them.

The enforcement matrix is deliberately conservative and reversible:

| Resource | At grace expiry | Billing ownership | Recovery |
| --- | --- | --- | --- |
| web/private/worker/cron App | set `spec.suspended=true` | marker row plus `billing.bex.co/enforcement` annotation, only when previously running | resume only while the same annotation remains |
| managed Postgres | hibernate (`spec.suspended=true`) | same marker/annotation rule | unhibernate only billing-owned changes |
| managed Key Value | scale to zero (`spec.suspended=true`) | same marker/annotation rule | resume only billing-owned changes |
| static site | no serving mutation | none | none |
| PVC/object data, credentials, OpenBao secrets, usage, invoices, audit evidence | no touch and never delete | none | none required |

Paying is how a workspace leaves dunning, as on Render, which suspends "until all outstanding amounts are paid in full" and pays an invoice at once from its Pay Now (w6/m626). While the lifecycle is `grace`, `enforcing` or `enforced`, the readiness read names the oldest unpaid cycle invoice of the live Subscription as `lifecycle.overdueInvoice` (`id` and Stripe's `hostedInvoiceUrl`), and the dashboard's lifecycle alert offers Pay now on that page and Update payment method; a failed Stripe read omits the field, never the readiness. A card bound in those states, through Checkout or (once the endpoint sends `customer.updated`, w2/070) the Billing Portal, pays each unpaid cycle invoice off-session with that card, oldest first. Each invoice gets one attempt per card, keyed by the card's fingerprint in `billing_overdue_payments`, so a declined card is not charged again for it however often it is bound; the run stops at the first decline, which leaves the lifecycle as it was and records the issuer's reason. Once every one is paid, the payment is recorded through the lifecycle transition the `invoice.paid` webhook drives (`billing.invoice.paid_at_binding`), so recovery starts without waiting for the webhook or the reconcile poll. A portal card change also moves a Subscription default that differs to the new card, so Stripe's own retries stop charging the card that failed. The attempt is best-effort and never fails the event that bound the card.

An already suspended resource gets no billing marker and therefore stays suspended after payment. A deleted or independently unmarked resource is treated as operator/user-owned and is never recreated or resumed. Billable creates, upgrades, deploys, and tenant resume attempts are gated while enforcement/recovery is active. Eventual deletion and debt collection are explicitly outside this milestone.

**No path starts work around the gate (w22/m1211, 2026-12-21).** The gate is `RequireBillingMutation` (409 `BILLING_ENFORCED`, "workspace billing enforcement is active"), or `RequireBillingFor` where paid work also needs a payment method (`RequireResumeBilling` for a paid resume, w10/m1209), and it runs once the request is judged, so an invalid request is still a 400. Turning something off, deleting, unlinking and an unchanged value pass. A save that would roll a release follows the suspended-service rule (w4/m234): where the answer has a field to say the change waits, the save stands for the next deploy and the field says so. That is the environment save's `rolloutError`, an env-group save's `failedServiceIds` and `rolloutError`, a link or unlink's GraphQL `rolloutError` and a create's `pendingServiceIds`; REST and MCP answer a link or unlink with 409 beside the standing change, as they answer a refused rebuild. A save with no such field, a dashboard Settings save or one variable written over GraphQL or MCP, is refused with 409 and saves nothing. Render's save-only writes (Update Service and the REST env-var verbs) deploy nothing and still save, and so does an image build source's new image, whose release builds and runs nothing (w34-routine/616). A deploy that waits behind another ends canceled with the refusal as its reason when it would run, and the deferred-deploy worker does not ask again. An environment save or an env-group change under enforcement opens no such deploy: the gate is asked before it is queued (`rollout.Tracker.DeferServedBuild`), and the change is held or refused as above. An agent environment build or attachment upload, turning edge caching on or changing what it caches, a presigned object upload, publishing a bucket and every S3 write that adds what a workspace stores are refused ([ADR112 D3](ADR112-object-storage.md#d3--the-s3-compatible-api-sigv4-verified-by-bex-the-bytes-streamed-through-bex-s3-and-bex-s3-as-the-command)); reads, downloads, deletes and aborts are not. Deleting a disk whose detach would roll a release asks `RequireBillingMutation` before its row is deleted, so a refused detach writes nothing instead of leaving the row gone and the spec stale; the disk action rows name the plan and billing gates their verbs enforce. `lego/backend/internal/api/billing_gate_census_test.go` lists every function that takes a billing gate and every deploy or storage writer that takes none, with the reason it may; a change to either fails it until the census changes too.

Each visible transition creates one durable owner notification, labeled "Stripe Live Mode" or "Stripe Test Mode" by the platform's configured Stripe mode, never by the workspace's mapping, and a recovery that restored nothing says so rather than claiming a payment ([ADR046 §7](ADR046-payment-onboarding-and-paid-gating.md#7-card-lifecycle-drift-is-dunnings-job), w21/104). SMTP/provider failure retries independently and never rolls back billing state. A notice records each owner it reached, so a retry mails only the owners still waiting for it. Delivery is at least once: an owner whose send succeeded but whose record failed is mailed again. An owner with no address, or one the mail server refuses as a recipient (SMTP 550, 551 or 553), is logged and skipped. Other refusals, a relay login failure among them, retry. An owner whose address the identity provider could not read is retried. A notice stops being claimed after `store.MaxBillingNotificationAttempts` attempts, about 36 hours of backoff, and keeps its `last_error`; the worker logs it as abandoned. Without an identity provider (`BEX_KRATOS_ADMIN_URL` unset) notices are logged and completed rather than retried (w5/m136). Operator overrides require an actor and reason, are audit-recorded, and use the same marker-based recovery path; tenant credentials cannot invoke them.

### 8. Customer-billing API contract

One service owns readiness and hosted-session authorization — every verb funnels through the same `billing.authorize()` guard, so REST/GraphQL/MCP grant identically: the hosted sessions on `can_manage_billing` (billing role or admin, w1/m60), the readiness read on `can_view_billing` (Admin, Developer and Billing, Render's "View billing details", w9-routine/m620), as is the usage read with its Stripe projection ([ADR012 § Authorization](ADR012-auth.md#authorization-openfga)). REST exposes `GET /v1/workspaces/{workspaceId}/billing` plus Checkout/Portal session POSTs; GraphQL exposes `workspaceBillingReadiness`, `createBillingCheckoutSession`, and `createBillingPortalSession`; MCP exposes the equivalent `get_billing_readiness` and `create_billing_*_session` tools. All return the same provider-neutral readiness fields or a short-lived hosted URL. An app a person connected over OAuth opens neither session and cannot remove the card, on any surface ([ADR012 § 7](ADR012-auth.md), 2026-12-27), as on Render, whose OAuth reaches only an MCP server with no billing tool; the dashboard, the bex CLI, the mobile app and attributed API keys keep all three. Stripe object IDs, server credentials, SetupIntent secrets, and payment details never enter the public result, except an invoice's own id: the usage read's invoice history already lists it, and the lifecycle's `overdueInvoice` names it beside its hosted page (w6/m626).

The dashboard consumes the GraphQL contract with its existing Kratos HttpOnly session, labels Stripe Test Mode explicitly, and re-reads authoritative readiness after hosted-page returns. A query parameter is presentation state only and cannot mark setup complete.

### 9. Runtime configuration

| Variable | Meaning |
| --- | --- |
| `BEX_STRIPE_SECRET_KEY` | Restricted runtime API key. Unset disables all Stripe behavior and network access. Requires `BEX_CP_DB_URI`. |
| `BEX_STRIPE_PUBLISHABLE_KEY` | Browser-safe `pk_test_*` or `pk_live_*` key for the workspace-create Payment Element. Required whenever workspace creation requires Stripe; mode must match the secret key. |
| `BEX_STRIPE_API_URL` | Test/stub endpoint override; production leaves it unset. |
| `BEX_STRIPE_SEAL_HOURS` | Export ceiling in hours: a row not settled sooner ships at this age. Default 48, and never below the usage catch-up window (`ClampSealHours` raises a smaller value). Parsed only when Stripe is enabled. |
| `BEX_STRIPE_EXPORT_SETTLED` | Settled export (§3): `on` ships a row once settled, `shadow` stamps when it would have and counts mismatches, `off` (default, blank) uses the ceiling only. Any other value fails startup. |
| `BEX_STRIPE_EPOCH` | RFC3339 billing-start floor/backdate; unset while enabled defaults to `now − 34d`. Malformed while enabled fails startup. |
| `BEX_STRIPE_WEBHOOK_SECRET` | Endpoint signing secret. Unset means no public Stripe webhook route. |
| `BEX_STRIPE_COMP_COUPON_ID` | Optional coupon override; default `bex-comp-100`. |
| `BEX_STRIPE_PORTAL_CONFIGURATION_ID` | Optional operator-owned `bpc_*` configuration used for every Portal session. |
| `BEX_STRIPE_TAX_CODE` | Operator-confirmed canonical Product tax code. Requires `BEX_STRIPE_TAX_BEHAVIOR` and an active same-mode registration; otherwise Tax stays unconfigured. |
| `BEX_STRIPE_TAX_BEHAVIOR` | Explicit `exclusive` or `inclusive` Price behavior. Requires `BEX_STRIPE_TAX_CODE`. |
| `BEX_STRIPE_DUNNING_ENABLED` | `1` enables the durable grace/enforcement workers. Test mode only at m52; live-mode enable is refused. |
| `BEX_STRIPE_GRACE_PERIOD` | Go duration for the grace deadline; default `168h`, minimum `1m`, parsed only when dunning is enabled. |
| `BEX_STRIPE_RECONCILE_INTERVAL` | Stripe polling backstop cadence; default `5m`, minimum `1m`. |
| `BEX_DASHBOARD_URL` | Trusted first-party dashboard origin for Checkout success/cancel and Portal return URLs. Missing/invalid configuration makes hosted-session creation fail closed. |

`BEX_METRONOME_*` variables are retired and ignored. The Metronome SDK, client, setup runbook, and reconciliation script are removed.

## Activation and rollback

Follow [`docs/runbooks/stripe-billing-setup.md`](runbooks/stripe-billing-setup.md). Test mode is mandatory before live mode. Provision and validate the complete catalog and coupon, create a restricted runtime key, create the version-pinned webhook endpoint, choose an explicit epoch, then deploy the secrets.

Rollback is non-destructive: remove `BEX_STRIPE_SECRET_KEY` and `BEX_STRIPE_WEBHOOK_SECRET` and restart bex-api. Metering and advisory estimates continue; Stripe calls stop. Do not delete Customers, Subscriptions, Prices, meters, or the coupon during rollback. Decide separately whether to pause/cancel live Subscriptions, because disabling emission alone leaves collection policy in Stripe.

## Security and operations

- Setup and runtime credentials are separate. Runtime uses a restricted key with only the Customer/Subscription/session writes and catalog, SetupIntent, PaymentMethod, Tax-registration, and Invoice reads listed in the runbook.
- API keys and webhook secrets stay out of git, logs, command history, audit payloads, and tenant-visible state.
- Test and live Stripe objects are independent. The setup script defaults to test mode and requires explicit `--live` for catalog mutation; the runtime Secret installer additionally refuses `rk_live_*` unless a separate `BEX_STRIPE_ALLOW_LIVE=1` go-live decision is present.
- Customer/subscription ambiguity and catalog mismatch fail closed.
- `/metrics` exposes only account-wide gauges and bounded `operation`/`result` labels. Workspace ids, provider objects, transaction ids, invoices, payment data, request ids, and secrets never become labels.
- Tested alerts cover export backlog, permanent rejects, old ambiguity, local-stamp failure, Customer/Subscription duplicates, invoice-read degradation, webhook signature/version/mode drift, and provisioning failure. Every expression gates on `bex_billing_enabled == 1`, so disabled and retained idle state do not page.

## Consequences

- `internal/billing` has one Stripe client for customer/subscription reconciliation, hosted payment setup, Portal sessions, tax gating, event emission, invoice reads, comps, and verified webhook intake.
- `usage_hourly` remains the operational quantity source, while `billing_export_state`, first-attempt metadata, and `billing_export_issues` make the external commit boundary explicit and repairable.
- `pricing.yaml` now has two deliberate consumers: advisory estimates and Stripe catalog setup. Stripe invoices remain authoritative.
- The operator and CRD contract remain unchanged.
- Payment-method onboarding and Customer Portal access are Stripe-hosted and API-operable across all bex surfaces. Tax remains deliberately unconfigured until the operator supplies the legal/business inputs and same-mode registration. Test-mode non-payment now converges through a durable, reversible lifecycle; live enforcement and eventual termination remain product decisions.
- With ADR046 enforcement enabled, Customer/Subscription provisioning and meter export wait for a bound payment method (or Mode-B comp), while up to 34 days of sealed pending usage remains eligible for later backfill.

## Render parity

Render exposes payment-method updates, accrued charges, and invoice history in its dashboard but no public REST/GraphQL/MCP billing API. bex's raw usage quantities, normalized `billing` object, readiness state, and hosted-session verbs remain deliberate bex-ahead extensions. Since w1/m60 bex gates these financial actions on `can_manage_billing` (`billing or admin`), so — like Render — a dedicated **billing** role reaches billing management without full workspace-admin; the earlier admin-only limitation is closed (before w1/m60 the relation was modelled but had no Go consumer, so billing gated on admin-only `can_manage`). See [the dated comparison](render-artifacts/billing-onboarding.md) and [ADR018 § Billing & invoicing](ADR018/billing-invoicing.md), which records each billing row's owner and the choices still waiting for the user's sign-off.

## Alternatives considered

**Keep Metronome between bex and Stripe.** Rejected: it duplicates catalog, customers, contracts, credentials, and operational failure modes while Stripe already performs rating and collection.

**Send usage directly from the rollup loop.** Rejected: provider availability must not affect usage correctness. The outbox isolates operational metering from external billing.

**Build invoices and payments in bex.** Rejected: rating periods, collection, discounts, retries, tax, and payment reconciliation belong to a billing provider, not the Kubernetes operator or control plane.

**Claim strict exactly-once delivery.** Rejected as an unverifiable promise across the Postgres/Stripe commit boundary. Deterministic identifiers provide bounded deduplication; backlog monitoring and reconciliation cover ambiguity outside Stripe's documented uniqueness window.
