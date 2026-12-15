# w2 · m1178 — A billing period's last two days reach its invoice: the cycle invoice finalizes after bex's 48-hour seal has exported them

**Worker:** worker2 **Goal:** every usage hour of a billing period is on that period's cycle invoice. Today bex exports an hour only after its 48-hour seal, but Stripe finalizes a cycle invoice one hour after the period ends, so the last ~47 hours of every period are billed on no invoice. After this milestone, each cycle invoice finalizes only after the period's last hour has been exported. bex-api reads each cycle draft's scheduled finalization, alerts when the margin is gone, and still settles a workspace deleted while its invoice is a draft. The reconciler reports usage that missed its invoice. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Measure what each cycle invoice leaves out](t001.md) | 1h | — |
| t002 | [Choose the mechanism and record it in ADR040 §3 and the runbook](t002.md) | 1h | t001 |
| t003 | [The Stripe admin sets a 72-hour finalization grace rule on the test and live accounts now](t003.md) | 15m | — |
| t004 | [bex-api reads each cycle draft's finalization time and alerts when the seal can miss it](t004.md) | 1h30m | t002 |
| t005 | [A workspace deleted while its cycle invoice is a draft is still charged for it](t005.md) | 1h | t002 |
| t006 | [The reconciler reports emitted usage that missed its period's invoice](t006.md) | 1h | t001 |
| t007 | [Record what past cycles left unbilled, and its disposition](t007.md) | 30m | t001 |
| t008 | [Test mode: a test clock proves usage sent 47 hours late reaches the cycle invoice](t008.md) | 45m | t003, t004 |
| t009 | [Production: the next cycle invoice carries its period's last 48 hours](t009.md) | 30m | t005, t006, t008 |
| t010 | [Render parity](t010.md) | 30m | t007, t009 |
| t011 | [Simplify](t011.md) | 15m | t010 |
| t012 | [Test coverage](t012.md) | 45m | t010 |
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

- **Source:** found on 2026-12-15 UTC by the agent that verified [w2/m1177](../blocked/m1177/README.md)'s repair plan against Stripe's documentation and production. `/pm w2` filed it with m1177, and a second agent re-verified it before it landed.
- **Mechanism, checked in the code and in Stripe's documentation:**
  - Meter events are timestamped at their hour's start (`lego/backend/internal/billing/emitter.go:516`). `DefaultSealHours = 48h` (`:40`) holds a `usage_hourly` row until its quantity is final, and never drops below the usage rollup's catch-up window (`ClampSealHours`, `:84`; `usage.CatchupWindow`). That is ADR040 §3's integrity invariant; the emitter then drains hourly (`DefaultInterval`).
  - Nothing exports a period's last hours early. The `invoice.created` handler finalizes only `subscription_threshold` drafts (`Trust.finalizeThresholdInvoice`, `lego/backend/internal/billing/trust.go:358`), and `settle.go` exports early only when a workspace is deleted.
  - Only two kinds escape: `agent_model_cost_microusd`, a fast kind exported about 5 minutes after its hour, and `cron_minimum_microusd`, a pending invoice item that lands on the next invoice (`lego/backend/internal/billing/cron_minimum.go:28-35`).
  - Stripe gives every invoice a default finalization grace of 1 hour. It accepts later usage into meter summaries but adds it "to neither the finalized invoice nor the next invoice". An account rule can lengthen the grace to at most 72 hours, and a draft's `automatically_finalizes_at` can be set by API (`stripe docs /billing/subscriptions/usage-based/configure-grace-period`, `/invoicing/scheduled-finalization`).
- **Measured on production 2026-12-15 UTC (read-only; re-measured by t001):**
  - Rows normally emit 48.1–48.9 h after their hour; the fast kind emits after 1.1–1.2 h.
  - Around the 2026-11-16 00:00 UTC boundary, live `invoice.paid` events ran 01:02–01:07 UTC, so the cycle invoices had finalized by about 01:00. The 2026-11-14 00:00 hour emitted at 2026-11-16 00:52, and the 01:00 hour at 01:33, after the cutoff.
  - 4,504 rows of 4 workspaces were emitted after their period's invoice finalized in November, and 3,393 in October. The first verification counted 2,365 events for the November boundary from Stripe; t001 reconciles rows with events.
- **Goal linkage:** [ADR008](../../../docs/ADR008-vision.md) Render parity and [ADR040](../../../docs/ADR040-billing-metronome.md): a workspace pays for the usage its page shows, as Render bills a calendar month's usage ([render-artifacts/pricing.md](../../../docs/render-artifacts/pricing.md)). A shortfall of about 2 days in 30 is roughly 6% of usage-metered revenue, in every paying workspace, every cycle.
- **Expected outcome:** each cycle invoice bills its whole period. A shrinking margin becomes an alert rather than silent loss, and reconciliation names any usage that still misses.
- **Why now:** every cycle loses its last two days. The anchored Subscriptions' next boundary is 2026-12-16 00:00 UTC. t003 has no dependency so that the user can act before it, and that invoice is then already whole. It also gives [w2/m1177](../blocked/m1177/README.md)'s refused sandbox rows until about 2026-12-19 00:00 UTC to be retried onto that invoice.
- **Dedupe:** `pm-search` for seal, grace, finalization, late-usage and period-end terms (2026-12-15) found no item. [w2/137](../137.md) and [w9/m1171](../../w9/blocked/m1171/README.md) do not overlap.
- **Render parity is included (t010):** a longer delay keeps the previous period's invoice a draft for up to 72 hours. `listInvoices` skips drafts (`lego/backend/internal/billing/read.go:445`), so during that window the invoice is missing from REST `GET /v1/usage`, GraphQL `BillingInvoice`, MCP `get_usage` and the Billing page, and the card is charged later.
- **Decision state:** t003 is the user's action in the Stripe Dashboard. `DO_NOT_DO.md` already trusts the Stripe admin with billing-account settings, and the rule is reversible. t002 may still choose bex-side scheduling (option D) and keep or remove the rule. t007's disposition defaults to "no retroactive charge", because Stripe cannot add the usage to finalized invoices. Charging it with hand-made invoice items is the user's call.
- **Update 2026-12-15 UTC: the root cause is the fixed 48-hour delay itself.** A rollup-written hour is final a median 28 minutes after it ends (30 days of production data). The 48 hours were chosen for Metronome ("a ≤48h export latency is immaterial") and kept through the Stripe pivot. [w2/m1203](../m1203/README.md) makes an exported row unchangeable, and [w2/m1204](../m1204/README.md) exports each row once its meters have settled, with 48 hours only as the ceiling. On the 2026-11-16 boundary that would have put every row on the cycle invoice. t002 should take that as the mechanism (option E) and keep t003's 72-hour grace as the outage backstop. Once settled export is on, an early finalization of a settled cycle draft would also shrink t010's hidden-draft window from 72 hours to minutes.
