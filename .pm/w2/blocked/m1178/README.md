# w2 · m1178 — A billing period's last two days reach its invoice: the cycle invoice finalizes after bex's 48-hour seal has exported them

**Worker:** worker2 **Goal:** every usage hour of a billing period is on that period's cycle invoice. Today bex exports an hour only after its 48-hour seal, but Stripe finalizes a cycle invoice one hour after the period ends, so the last ~47 hours of every period are billed on no invoice. After this milestone, each cycle invoice finalizes only after the period's last hour has been exported. bex-api reads each cycle draft's scheduled finalization, alerts when the margin is gone, and still settles a workspace deleted while its invoice is a draft. The reconciler reports usage that missed its invoice. **Status:** blocked (t001, t002, t004, t005, t006, t007, t010, t011, t012 done; t003 needs the Stripe admin, t008 and t009 follow it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Measure what each cycle invoice leaves out](done/t001.md) | 1h | — — **DONE** |
| t002 | [Choose the mechanism and record it in ADR040 §3 and the runbook](done/t002.md) | 1h | t001 — **DONE** |
| t003 | [The Stripe admin sets a 72-hour finalization grace rule on the test and live accounts now](t003.md) | 15m | — |
| t004 | [bex-api reads each cycle draft's finalization time and alerts when the seal can miss it](done/t004.md) | 1h30m | t002 — **DONE** |
| t005 | [A workspace deleted while its cycle invoice is a draft is still charged for it](done/t005.md) | 1h | t002 — **DONE** |
| t006 | [The reconciler reports emitted usage that missed its period's invoice](done/t006.md) | 1h | t001 — **DONE** |
| t007 | [Record what past cycles left unbilled, and its disposition](done/t007.md) | 30m | t001 — **DONE** |
| t008 | [Test mode: a test clock proves usage sent 47 hours late reaches the cycle invoice](t008.md) | 45m | t003, t004 |
| t009 | [Production: the next cycle invoice carries its period's last 48 hours](t009.md) | 30m | t005, t006, t008 |
| t010 | [Render parity](done/t010.md) | 30m | t007, t009 — **DONE** |
| t011 | [Simplify](done/t011.md) | 15m | t010 — **DONE** |
| t012 | [Test coverage](done/t012.md) | 45m | t010 — **DONE** |
| t013 | [Closeout](t013.md) | 10m | t011, t012 |

Total: **13 tasks, ~9h10m**.

## Definition of done

1. Each cycle invoice finalizes after its period's last usage hour has been exported: either by a Stripe grace rule or by bex-api scheduling the draft's finalization (t002 chooses). ADR040 §3 and the runbook name the mechanism and the inequality seal + export interval + margin ≤ finalization delay.
2. bex-api exposes the margin it measures from each cycle draft's `automatically_finalizes_at`. An alert fires when a draft's margin falls below the threshold, with promtool cases.
3. A workspace deleted while its cycle invoice is a draft has that invoice finalized and charged by the settle-before-delete path, with a test.
4. `stripe-billing-reconcile.sh report` flags an emitted row whose window lies in a period whose finalized cycle invoice does not include it.
5. In Stripe test mode, a test clock shows usage sent 47 hours after the boundary on the cycle invoice. On production, the first cycle invoice finalized after the change includes usage from its period's last 48 hours, and `report` over that period shows none missed.
6. The usage past cycles left unbilled is recorded in aggregate (no workspace named), with its disposition.
7. The Render parity task has decided how the previous period's invoice appears on every surface during the longer delay, and ADR018's billing row records it.

## Source + Goal linkage

- **Source:** found on 2026-12-15 UTC by the agent that verified [w2/m1177](../m1177/README.md)'s repair plan against Stripe's documentation and production. `/pm w2` filed it with m1177, and a second agent re-verified it before it landed.
- **Mechanism, checked in the code and in Stripe's documentation:**
  - Meter events are timestamped at their hour's start (`lego/backend/internal/billing/emitter.go:516`). `DefaultSealHours = 48h` (`:40`) holds a `usage_hourly` row until its quantity is final, and never drops below the usage rollup's catch-up window (`ClampSealHours`, `:84`; `usage.CatchupWindow`). That is ADR040 §3's integrity invariant; the emitter then drains hourly (`DefaultInterval`).
  - Nothing exports a period's last hours early. The `invoice.created` handler finalizes only `subscription_threshold` drafts (`Trust.finalizeThresholdInvoice`, `lego/backend/internal/billing/trust.go:358`), and `settle.go` exports early only when a workspace is deleted.
  - Only two kinds escape: `agent_model_cost_microusd`, a fast kind exported about 5 minutes after its hour, and `cron_minimum_microusd`, a pending invoice item that lands on the next invoice (`lego/backend/internal/billing/cron_minimum.go:28-35`).
  - Stripe gives every invoice a default finalization grace of 1 hour. It accepts later usage into meter summaries but adds it "to neither the finalized invoice nor the next invoice". An account rule can lengthen the grace to at most 72 hours, and a draft's `automatically_finalizes_at` can be set by API (`stripe docs /billing/subscriptions/usage-based/configure-grace-period`, `/invoicing/scheduled-finalization`).
- **Measured on production 2026-12-15 UTC (read-only; re-measured by t001):**
  - Rows normally emit 48.1–48.9 h after their hour; the fast kind emits after 1.1–1.2 h.
  - Around the 2026-11-16 00:00 UTC boundary, live `invoice.paid` events ran 01:02–01:07 UTC, so the cycle invoices had finalized by about 01:00. The 2026-11-14 00:00 hour emitted at 2026-11-16 00:52, and the 01:00 hour at 01:33, after the cutoff.
  - 4,504 rows of 4 workspaces were emitted after their period's invoice finalized in November, and 3,393 in October. The first verification counted 2,365 events for the November boundary from Stripe; t001 reconciles rows with events.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md) Render parity and [ADR040](../../../../docs/ADR040-billing-metronome.md): a workspace pays for the usage its page shows, as Render bills a calendar month's usage ([render-artifacts/pricing.md](../../../../docs/render-artifacts/pricing.md)). A shortfall of about 2 days in 30 is roughly 6% of usage-metered revenue, in every paying workspace, every cycle.
- **Expected outcome:** each cycle invoice bills its whole period. A shrinking margin becomes an alert rather than silent loss, and reconciliation names any usage that still misses.
- **Why now:** every cycle loses its last two days. The anchored Subscriptions' next boundary is 2026-12-16 00:00 UTC. t003 has no dependency so that the user can act before it, and that invoice is then already whole. It also gives [w2/m1177](../m1177/README.md)'s refused sandbox rows until about 2026-12-19 00:00 UTC to be retried onto that invoice.
- **Dedupe:** `pm-search` for seal, grace, finalization, late-usage and period-end terms (2026-12-15) found no item. [w2/137](../../137.md) and [w9-routine/m1171](../../../w9-routine/blocked/m1171/README.md) do not overlap.
- **Render parity is included (t010):** a longer delay keeps the previous period's invoice a draft for up to 72 hours. `listInvoices` skips drafts (`lego/backend/internal/billing/read.go:445`), so during that window the invoice is missing from REST `GET /v1/usage`, GraphQL `BillingInvoice`, MCP `get_usage` and the Billing page, and the card is charged later.
- **Decision state:** t003 is the user's action in the Stripe Dashboard. `DO_NOT_DO.md` already trusts the Stripe admin with billing-account settings, and the rule is reversible. t002 may still choose bex-side scheduling (option D) and keep or remove the rule. t007's disposition defaults to "no retroactive charge", because Stripe cannot add the usage to finalized invoices. Charging it with hand-made invoice items is the user's call.
- **Update 2026-12-15 UTC: the root cause is the fixed 48-hour delay itself.** A rollup-written hour is final a median 28 minutes after it ends (30 days of production data). The 48 hours were chosen for Metronome ("a ≤48h export latency is immaterial") and kept through the Stripe pivot. [w2/m1203](../../done/m1203/README.md) makes an exported row unchangeable, and [w2/m1204](../../m1204/README.md) exports each row once its meters have settled, with 48 hours only as the ceiling. On the 2026-11-16 boundary that would have put every row on the cycle invoice. t002 should take that as the mechanism (option E) and keep t003's 72-hour grace as the outage backstop. Once settled export is on, an early finalization of a settled cycle draft would also shrink t010's hidden-draft window from 72 hours to minutes.

## Results (2026-12-15 UTC, w2 worker)

### t001: what each cycle invoice left out (production, read-only; aggregate)

Live cycle invoices exist for two boundaries since billing went live on 2026-09-17: 2026-10-16 (7 Subscriptions) and 2026-11-16 (11). Live `invoice.paid` events show finalization: 2026-10-16 01:00:48–01:08:29 UTC and 2026-11-16 01:02:16–01:07:08 UTC, so each cycle invoice finalized about 1 hour after the boundary. Stripe's finalization time is read from those events (the `invoice.created` payload's `automatically_finalizes_at` reaches bex-api, which now publishes it, t004). No 2026-09-16 boundary exists, and the 2026-12-16 one is still ahead.

Every row of the period's last 48 hours was exported 48.0–49.6 h after its hour, so every row of the last 47 hours missed the invoice. Rows of the period's last 48 hours emitted after boundary + 1 h:

| boundary | rows | by kind (rows) | list-price value, before included allowances |
| --- | --- | --- | --- |
| 2026-10-16 | 3,393 of 4 workspaces' 1,329 hours | instance 1,131, egress 1,131, storage 798, build 333 | about $10.63 (instance $6.78, egress $2.54, build $1.31) |
| 2026-11-16 | 4,504 priced rows (4,537 with the three token kinds, which bill at $0) | instance 1,321, egress 1,321, storage 284, build 1,037, disk 282, sandbox compute 80, sandbox memory 80 | about $35.44 (sandbox $18.24, instance $15.96, egress $0.53, disk $0.52, build $0.20) |

The row counts match the earlier 3,393 and 4,504 exactly; the earlier "2,365 events" for November counts Stripe events, which are one per meter and tier rather than one per row. Prices use `pricing.yaml` list rates on the exported quantities, so plan allowances (included bandwidth and build minutes) make the real charge lower; storage rows of the two Postgres and Key Value tiers are priced as zero.

### t002: mechanism

ADR040 §3 now records the choice and the inequality seal + export interval + margin ≤ finalization delay: a 72-hour Stripe grace rule (backstop, the user's t003 action), settled export ([w2/m1204](../../m1204/README.md), the cause), a measured margin with two alerts, settle-before-delete finalizing a draft cycle invoice, and the reconciler's `missed_invoice`. bex-side scheduling of each draft (option D) was not built: it would be a second finalization mechanism beside Stripe's. The runbook has the setup step and activation check (§2 "Invoice finalization grace rule", §5, §6.1).

### t004, t005, t006

- t004: `bex_billing_finalization_margin_seconds` and its period-end gauge, from `invoice.created` cycle drafts (`lego/backend/internal/billing/trust.go`, `metrics.go`); alerts `BillingCycleFinalizesBeforeExport` and `BillingExportBehindSeal` with promtool cases (`deploy/gitops/base/rules/`). Option D's scheduling is not part of it.
- t005: `ChargeBalance` finalizes each draft `subscription_cycle` invoice of the contract after the usage wait, then charges it (`settle.go`); tests in `settle_test.go`.
- t006: `scripts/stripe_billing_reconcile.py` reports `missed_invoice` per row against each finalized cycle invoice; tests in `scripts/test_stripe_billing_reconcile.py`.

### t007: past cycles, disposition

The table in t001 is the per-cycle total of usage that earlier cycles left off their invoices (about $10.63 for 2026-10-16 and $35.44 for 2026-11-16 at list price before allowances; one workspace bought most of the November sandbox value). Disposition: **no retroactive charge**, because Stripe cannot add the usage to a finalized invoice. Charging it with hand-made invoice items is the user's decision; none is recorded, so none is filed.

### t010: Render parity

All four surfaces (REST `GET /v1/usage`, GraphQL `BillingInvoice`, MCP `get_usage`, the Billing page) read one `listInvoices`, which skips drafts, so during the delay they answer alike: the previous period's invoice appears once finalized. Render's timing for a month's invoice is unrecorded, so hiding a draft is the parity-sufficient choice, recorded in ADR018's "Invoices for past months" row. A pending row is a follow-up only if Render is found to show one.

### t012: mutation checks

Dropping the draft finalization in `ChargeBalance` fails both settle tests; dropping the export delay from `FinalizationMargin` fails the margin tests (5 failures).

### Left for others

- t003: the Stripe admin saves the 72-hour grace rule on the test and live accounts (runbook §2). Not yet recorded: the 2026-12-16 00:00 UTC boundary will lose its last two days unless it is set before then, and `BillingCycleFinalizesBeforeExport` will fire on that boundary's drafts until it is.
- t008: needs t003 and the test-mode key.
- t009: needs the next finalized cycle invoice after t003, about 2026-12-19 00:00 UTC.
