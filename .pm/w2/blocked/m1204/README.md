# w2 · m1204 — Usage reaches Stripe minutes after its meters settle, with 48 hours only as the outage ceiling

**Worker:** worker2 **Goal:** a `usage_hourly` row goes to Stripe once every meter that can still write its hour has finished with it, instead of after a fixed 48 hours. 48 hours stays as the ceiling for an outage. A settled watermark per workspace and kind decides it:

- the rollup meters through the coverage streams;
- the disk and custom-domain meters through their cursors;
- the sandbox meters through their own observation and accrual state.

The emitter checks every 5 minutes. The switch is first run in shadow mode against today's export until a week shows no mismatch. Then a period's last hour reaches Stripe within minutes of the boundary, and its cycle invoice is whole without relying on Stripe's finalization grace. **Status:** blocked (t001–t007, t010 and t011 done in `546a35d062`; t008 waits for seven days of shadow on production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A settled watermark per workspace and kind, written by each rollup pass](done/t001.md) — **DONE** | 3h | w2/m1203/t001 |
| t002 | [The sandbox kinds' settled predicates](done/t002.md) — **DONE** | 2h | — |
| t003 | [The emitter exports a settled row within 5 minutes, behind `off`, `shadow` and `on`](done/t003.md) — **DONE** | 2h | t001, t002, w2/m1203/t002, w2/m1203/t003, w2/m1203/t004 |
| t004 | [Monthly allowances stay exact: build seconds and egress wait for their whole workspace](done/t004.md) — **DONE** | 2h | t001 |
| t005 | [An egress attack window declared, narrowed or withdrawn after export bills correctly](done/t005.md) — **DONE** | 1h30m | — |
| t006 | [Alerts: the backlog counts exportable rows, and a stalled watermark warns](done/t006.md) — **DONE** | 1h | t001, t003 |
| t007 | [ADR040, ADR023, ADR045 and the runbook describe the settled export](done/t007.md) — **DONE** | 1h30m | t003, t004, t005 |
| t008 | [Production shadow: seven days with a rollout and no mismatch](t008.md) | 30m | t003, t004, t006 |
| t009 | [Switch to `on`, and prove the next cycle invoice carries its period's last hour](t009.md) | 45m | t005, t007, t008 |
| t010 | [Simplify](done/t010.md) — **DONE** | 15m | t009 |
| t011 | [Test coverage](done/t011.md) — **DONE** | 1h | t009 |
| t012 | [Closeout](t012.md) | 10m | t010, t011 |

Total: **12 tasks, ~15h40m**.

## Definition of done

1. A row is exported when its kind's settled predicate holds for its hour, or when it reaches the 48-hour ceiling; any kind without a predicate waits for the ceiling. The predicates:
   - rollup kinds: the workspace's watermark for that kind;
   - disk: the disk cursor and no fillable disk hole at or before the hour;
   - custom domains: `usage_meter_cursors`;
   - sandbox kinds: their observation and accrual state.
2. `build_seconds` and `egress_bytes` export only when their whole workspace is settled for that kind through the hour. A property test shows a late earlier row of another resource never changes an exported row's billed quantity.
3. An egress attack window declared, extended, narrowed or withdrawn after its hours were exported is credited or debited on the next invoice.
4. `BEX_STRIPE_EXPORT_SETTLED` (`off`, `shadow`, `on`) controls the switch. In `shadow`, each row records when it settled and its quantity then, and the export counts any mismatch. `on` exports settled rows every 5 minutes.
5. On production, seven days of `shadow` including at least one bex-api rollout show zero mismatches. After `on`, the next cycle boundary's last hour reaches Stripe within 15 minutes of its end, and `stripe-billing-reconcile.sh report` over that period shows no `missed_invoice` row ([w2/m1178](../m1178/README.md) t006).
6. ADR040 §3, ADR023, ADR045 finding 2 and the runbook describe the settled export and its ceiling. The runbook's staffed test no longer depends on `BEX_STRIPE_SEAL_HOURS=1`, which `ClampSealHours` silently raises to 48.

## Source + Goal linkage

- **Source:** the user's question on 2026-12-15 UTC whether the 48-hour delay is a bug, and the research that followed. A design read, an adversarial hunt for late writes and a production measurement checked the code and 30 days of data. `/pm to w2` filed it with its prerequisite [w2/m1203](../../done/m1203/README.md).
- **Why the delay is 48 hours.** ADR040 §3 chose it in July 2026 for Metronome, on the ground that "Metronome invoices monthly, a ≤48h export latency is immaterial". The pivot to Stripe (`w7/m50`) kept it.
  - Stripe finalizes a cycle invoice one hour after the period and adds later usage to no invoice. So the last ~47 hours of every period go unbilled ([w2/m1178](../m1178/README.md)).
  - The number itself is the rollup's catch-up horizon, `store.UsageCatchupWindow`, sized for "Prometheus's typical retention + a weekend outage".
- **What the code shows.**
  - The App and datastore meters never rewrite a window they wrote: they resume at their newest row + 1 h and stop at the first failure (`lego/backend/internal/usage/service.go:1252`, `:1300`; "no window already written is re-keyed", `:938`). A row's first write is therefore normally its last.
  - The real exceptions: the disk re-meter, the custom-domain re-meter, the additive sandbox writers, two replicas metering concurrently (all fixed or guarded by [w2/m1203](../../done/m1203/README.md)), and the allowance order.
- **What production shows (30 days, read-only).**
  - Rows are final when first metered, a median 28 minutes after their hour ends (p90 52, worst about 60), set by the unaligned tick.
  - Sandbox compute and memory trail by seconds. Sandbox CPU is read 1–1.5 minutes after its window, with no window deferred or abandoned in 30 days. Sandbox snapshot storage accrues every 15 minutes.
  - Every other kind is exported 48.0–49.0 hours after its window starts.
  - The only long lag was the disk meter on 2026-11-17: two disk-hours were never metered. Under a single fleet-wide watermark it would have held every export for 48 hours, so the watermark is per kind.
- **Simulation of the 2026-11-16 boundary** (the cycle invoice finalized about 01:00 UTC):
  - Today's seal delivered 4,405 of 53,615 Stripe-bound rows (2,365 non-zero) after finalization.
  - A settled export checked every 5 minutes would have sent every row in time; the last hour went at about 00:53.
  - Checked hourly instead, it would have made it only by 8 seconds of luck, and across 720 simulated hours only 79% go out within 60 minutes (100% at 5 minutes).
- **Riskiest path:** the monthly allowance (`UsageBefore`, `lego/backend/internal/store/billing.go:360`). It freezes an exported row's billed quantity using the workspace's earlier rows in `(window_start, resource_kind, service_id)` order. A late earlier row of another service, a datastore, a retired resource or a build-source carrier would make both rows spend the same allowance, always under-billing. Hence t004's workspace-wide condition.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md) and [ADR040](../../../../docs/ADR040-billing-metronome.md): each invoice bills the whole period the usage page shows, as Render's monthly bill does.
- **Expected outcome:** usage reaches Stripe minutes after its hour instead of two days. The cycle invoice is whole at Stripe's default grace, and the 72-hour grace rule ([w2/m1178](../m1178/README.md) t003) becomes an outage backstop rather than the mechanism.
- **Why now:** every cycle loses its last ~47 hours until this or [w2/m1178](../m1178/README.md) lands. The grace rule alone delays every customer's charge by up to 3 days and hides the previous invoice for that long ([w2/m1178](../m1178/README.md) t010).
- **Dedupe:** `pm-search` for watermark, seal horizon, export latency and `SEAL_HOURS` (2026-12-15) found only [w2/m1178](../m1178/README.md), whose t002 this resolves.
- **Render parity is omitted:** the export mechanism is internal, and REST, GraphQL, MCP and the dashboard keep their shapes. The invoice comes to match the usage page, which is the Render behavior.
- **Decision state:**
  - Switching to `on` (t009) changes when every customer's usage reaches Stripe, not what it costs. It is gated on the shadow week's evidence, recorded in this README, rather than on a user decision.
  - t005's debit for a withdrawn attack window bills hours a customer was told were free. It follows the window's own rule ([w4/m709](../../../w4/done/m709/README.md)): a withdrawn window bills as if it never existed.

## Implementation record (2026-12-25)

- **t001.** `usage_settled_watermarks` (migration `0458`) holds, per workspace and rollup kind, the hour before which the workspace's rows of the kind are settled, and one fleet row (`workspace_id ''`) each for disk and custom domains. `usage.Service.meterPass` (now the one body of the startup catch-up and each hourly rollup) ends with `writeSettledWatermarks`. It runs the fleet coverage walk at the end of the pass's window (`store.UsageCoverageFrontiers`) and drops the holes no meter will fill (`coverageFrontiers`). The unmetered-hour gauge and the disk meter's re-meter read the same function. Each workspace and kind takes the start of its oldest fillable hole, or the end of the window. Disk takes the hour after its cursor or its oldest fillable hole if earlier, and custom domains the hour after `usage_meter_cursors`. A pass whose Prometheus meters did not run to the end, or that met a failure leaving no coverage trace (`untraced`: a list it could not read, a health record or row it could not write), writes no rollup watermark, so a resource with no stream yet cannot go unseen.
- **t002.** `store.settledUsage` holds the predicates as SQL. Compute and memory wait while a running sandbox was last observed inside the hour (`sandbox_meter_states_active_idx`). CPU waits while an unsettled interval overlapping the hour is not read through it, a deferred window included (new `sandbox_running_intervals_unsettled_idx`). Snapshot storage waits while a sized object retained in the hour has not accrued through it, or an open object is unsized. The cron minimum is always settled. Any other kind, and a watermarked kind with no watermark, waits for the ceiling.
- **t003.** `BEX_STRIPE_EXPORT_SETTLED` (`off` default, `shadow`, `on`; `billing.ParseSettledMode`, startup fails on anything else). With `on`, `UsageSeal.SettledBefore` (now − 1 h 5 min) adds the settled branch to the outbox predicate on both passes, and the 5-minute pass runs even with no fast kind. It reads only rows above the ceiling, which the hourly pass ships. With `shadow`, each pass stamps `settled_at` and `settled_quantity` (`MarkSettledUsage`), and an export at the ceiling counts `bex_billing_settled_export_mismatch_total{kind, reason="quantity"}` for a row that moved since. `lego/operator/config/api/deployment.yaml` sets `shadow`.
- **t004.** The rollup kinds already read a workspace-wide watermark, so `build_seconds` and `egress_bytes` export only once every resource of the workspace is settled through the hour. The shadow also counts `reason="order"` when an allowance meter's row settles after a later row of its workspace's month had. `TestSettledExportKeepsAllowancesExactAgainstPostgres` writes rows across resources in random order, with resources starting at different hours, and runs the emitter between arrivals. Billed quantities equal one in-order pass, and the test fails when the allowance kinds settle on the row's own existence.
- **t005.** A credit record is signed (migration `0458` relaxes the checks). `attackCreditBytes` rates the month's exported hours twice at the current allowance: as the windows stood when each hour shipped (`usage_hourly.billing_export_attack`, recorded at the first attempt and backfilled by the migration) and as they stand now. A plan change moves nothing; a declared window credits; a withdrawn or narrowed one debits what was credited or sent as 0. The debit is a positive invoice item, "Outbound bandwidth no longer treated as a DDoS attack, billed (_Month YYYY_)", keyed like a credit. `EgressAttackCreditMonths` reads withdrawn windows too. `TestAttackWindowsAfterSettledExportAgainstPostgres` runs the four cases; in each the month's billed egress net of credits and debits equals the in-order computation.
- **t006.** `bex_billing_outbox_pending_rows` and `bex_billing_outbox_oldest_pending_age_seconds` leave out withheld (card-less) workspaces. New: `bex_billing_outbox_oldest_early_pending_age_seconds` (rows that ship before the ceiling) with `BillingEarlyExportBehind` past 6 h, `bex_usage_settled_watermark_oldest_timestamp_seconds{kind}` (every replica reads the shared table) with `UsageSettledWatermarkStalled` past 7 h (6 h behind the last closed hour), and `BillingSettledExportMismatch` on any mismatch. They have promtool cases in `settled_export_alerts_test.yml` and panels on the billing and usage dashboards. `BillingExportBacklog` (72 h) and `BillingExportBehindSeal` (50 h) stay as the ceiling's alerts. `bash scripts/gitops-validate.sh` passes.
- **t007.** ADR040 §3 (settled export, its predicates, the ceiling, shadow then on, why 48 hours, the config table), ADR023 (the CPU give-up, the outbox row of the attack table, withdrawals and credits), ADR045 finding 2, ADR091's three seal mentions, the runbook (grace rule, a new "Settled export: off, shadow, on" section in §5) and the comments of `cpuGiveUpAfter`, `cronMinimumDelay`, `ClampSealHours` and `CatchupWindow`. The runbook never held a `BEX_STRIPE_SEAL_HOURS=1` step (`git log -S` finds none); the new section says how to test a fixture under settled export instead. [w2/m1178](../m1178/README.md) t002 records the choice.
- **t010 (Simplify, run before t008/t009 because neither changes code).** `/simplify`'s three lenses applied: `catchUp` and `rollup` share `meterPass`; the watermarked and allowance kinds are one list each (`store.WatermarkedKinds`, `store.AllowanceKinds`); `MarkSettledUsage` takes its bounds rather than a `UsageSeal`; `cursorWatermark` replaces a local min helper; the dead `EgressMonthRow.Billed` and the test-only `UnmeteredUsageHoles` are gone; the fast pass reads only rows above the ceiling. Declined: making a failed stream reconcile untraced (it only ends streams, so a failure leaves them open, which holds more), a change guard on the watermark replace (every watermark moves each hour), and sharing the disk restart arithmetic with the meter (both read the same frontiers).
- **t011 (Test coverage, likewise).** Beyond the tests above: `TestSettledPredicatesPG` (each predicate held, then released), `TestMarkSettledUsageFlagsALateEarlierRowPG`, `TestSettledWatermarksFollowTheCoverageWalkPG` (a new App's unmetered creation hour and a deleted App's last hour hold their workspace and kind; a disk hole holds only disk), `TestRollupWritesTheWatermarksItCanVouchFor`, `TestAnUntracedFailureHoldsTheRollupWatermarks`, `TestSettledModesSealAndStamp`, and `TestSettledExportNeverShipsAGrowingSandboxHourAgainstPostgres`. The last observes sandboxes at random times with the emitter running between samples and checks that no addition is ever moved to the open hour. Mutation spot-checks, each caught by a failing test:
  - allowance kinds settled per row: `TestSettledExportKeepsAllowancesExactAgainstPostgres`;
  - the sandbox compute and memory predicate dropped: `TestSettledExportNeverShipsAGrowingSandboxHourAgainstPostgres` and `TestSettledPredicatesPG`;
  - the ceiling dropped: `TestSettledExportAgainstPostgres/shadow` and `TestSettledModesSealAndStamp`;
  - no debit recorded: `TestAttackWindowsAfterSettledExportAgainstPostgres`;
  - the credit clamped at 0 (today's rule): `TestAttackCreditBytes`.
- **Cost of the settled branch.** It sits in an OR after the ceiling's test, so only pending rows above the ceiling (about two days) read its subqueries. EXPLAIN ANALYZE over 20,000 rows across 700 hours ran the watermark probe 1,363 times, for the rows of the last 48 hours, at about 2 µs each. `TestPGHotStatementsReadThroughTheirIndexes` covers the settled stats statement and allows its bounded subplans by name.

## Park record (2026-12-25)

- **Shipped:** `546a35d062` carries t001–t007, t010 and t011, with `BEX_STRIPE_EXPORT_SETTLED=shadow` in `lego/operator/config/api/deployment.yaml`. Nothing exports early until t009 sets `on`.
- **Gate:** production's pin must carry `546a35d062`, then seven days of shadow (t008). The date gate, 2027-01-02, assumes a pin within a day. The worker that resumes it checks when the first pin carrying the commit went live, and parks again on the date that is left if seven days have not passed.
- **Then:** t008 reads `bex_billing_settled_export_mismatch_total` over the week (expect it flat), confirms a bex-api rollout inside it, and records the settle time after the hour by kind from `usage_hourly.settled_at`, read-only. t009 switches to `on` and parks on the next cycle boundary plus 2 hours. t012 closes.

