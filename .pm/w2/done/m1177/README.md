# w2 · m1177 — Sandbox and cron usage reaches Stripe: a meter-event value keeps to Stripe's 15 significant digits

**Worker:** worker2 **Goal:** every usage value bex sends to Stripe keeps to Stripe's limit of 15 significant digits, as well as bex's own cap of 12 decimal places. Sandbox CPU and memory hours, which Stripe has refused since 2026-11-21, then bill. The reconciler checks them with the same rule, and the rows refused before the fix are resolved, so `BillingPermanentReject` clears. **Status:** done (2026-12-25)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [One meter-value rule: at most 15 significant digits and 12 decimals, on every scaled meter](done/t001.md) — **DONE** | 1h | — |
| t002 | [The reconciler applies the same rule and converts sandbox CPU and memory to weighted units](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [Production: after the pin, Stripe refuses no newly exported meter event and sandbox hours bill](done/t003.md) — **DONE** | 30m | t002 |
| t004 | [Resolve the rows Stripe refused before the fix](done/t004.md) — **DONE** | 45m | t001 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | t003, t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 45m | t003, t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 10m | t005, t006 |

Total: **7 tasks, ~4h25m**.

## Definition of done

1. Every scaled meter value bex formats (`scaleUnits` for sandbox, cron and Key Value; `scaleDown` for egress, storage, disk, snapshot and custom-domain) has at most 15 significant digits and at most 12 decimal places. A table test holds the values Stripe refused on production, and each meter's largest plausible hourly value.
2. `scripts/stripe_billing_reconcile.py` applies the same rule. It converts `sandbox_cpu_seconds` and `sandbox_memory_gb_seconds` to `sandbox_compute_seconds` units as bex-api does, and compares against Stripe's double-precision sums within `settle.go`'s tolerance. Its tests cover both, and runbook §5 states the rule.
3. On production, after the pin carries t001, no row exported after the deploy has been refused, and the first-party workspace's sandbox rows are `emitted`. `stripe-billing-reconcile.sh report` shows `match: true` for the `sandbox_compute_seconds` dimension over a day of windows exported after the deploy.
4. `bex_billing_export_rejected_rows` reads 0 and `BillingPermanentReject` has resolved. Every resolution carries an actor, a reason and `billing.ResolveExportIssue` audit evidence.

## Source + Goal linkage

- **Source:** item 1 of the `/pm-brainstorm` on the firing alerts (`BillingPermanentReject`, `ZotRegistryFillingUp`, `TenantNodeFilesystemSpaceLow`) on 2026-12-15 UTC. An agent verified it against the code, Stripe's documentation and production. `/pm w2` filed it, and a second agent re-verified the filed milestone before it landed.
  - The brainstorm's Zot item was dropped as a duplicate of [w9-routine/m1170](../../../w9-routine/done/m1170/README.md) and [w9-routine/m1171](../../../w9-routine/blocked/m1171/README.md).
  - Its tenant-disk item is the existing [w9-routine/159](../../../w9-routine/done/159.md), whose gate the verification found cleared.
- **Measured on production 2026-12-15 UTC** (read-only `SELECT`s, Prometheus and Loki; no workspace is named here):
  - 1311 open rejected rows at filing, 1317 at re-verification. Every one is a sandbox row (CPU and memory, tiers 2c-4g, 4c-8g and 8c-16g) carrying Stripe's `The value in the event payload can have at most 15 digits`, for example `Received "223374.301675977651"`. The stored error code is the generic `invalid_request_error`.
  - New refusals run at 68–88 a day.
  - 4c-8g sandbox hours since 2026-11-26: 1 emitted (an 87 s CPU row, sent as `81653.6312849162`, 15 significant digits), the rest refused.
  - 1303 rows belong to one first-party workspace and 14 to one customer workspace, all 14 in that workspace's first billed hour on 2026-11-28. Both are live mode. At the sheet's rates the rows are worth about $25.61 for the first-party workspace and under $1 for the customer.
  - The earliest refused window is 2026-11-21 05:00 UTC. It leaves the 34-day repair horizon (`billingRepairHorizon`, `lego/backend/internal/store/billing_operations.go:30`) on 2026-12-25 05:00 UTC.
- **Cause:** `pricing.scaleUnits` (`lego/backend/internal/pricing/pricing.go:220`) rounds to a fixed number of decimal places and never bounds the total.
  - `SandboxUsageWeightedUnits` (`:311`) passes 12. Its factors are about 938.5 per CPU-second and 148.6 per GB-second, so a CPU row of 2 s or more, or a memory row of 7 GB-s or more, has 4 or more integer digits and exceeds 15 significant digits. The three sample refusals reproduce exactly: CPU 9 s, CPU 238 s, memory 4178 GB-s.
  - `CronComputeUnits` (`:359`) has the same fault: a paid cron job running about 985 s in an hour would be refused (production's cron rows peak at 44 s).
  - `scaleDown` (`lego/backend/internal/billing/stripe.go:703`) has it too, for values of 1000 or more (production peaks: egress 6.7 GiB, storage 20 GB-hours).
  - Stripe's changelog (`/changelog/dahlia/2026-04-22/billing-meter-event-values-validation`, error code `meter_event_value_too_many_digits`) added the 15-significant-digit limit in `2026-04-22.dahlia`; stripe-go v86.4.2 sends `2026-08-26.dahlia`. Stripe documents no 12-decimal limit; that cap is bex's own. Runbook §5 (`docs/runbooks/stripe-billing-setup.md:240`) and comments in `pricing.go` and `stripe.go` still call 12 decimals Stripe's limit.
- **Not the 2026-09 class:** [w3-routine/036](../../../w3-routine/done/036.md) resolved 257 rows of a misclassified duplicate answer. Nothing on the board covered this class (`pm-search` on 2026-12-15).
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md) and [ADR040](../../../../docs/ADR040-billing-metronome.md): what a workspace's usage page shows is what its invoice bills. Render bills sandbox compute, and bex's sheet prices it.
- **Expected outcome:** sandbox and cron hours of any size reach Stripe. The reject queue empties and stays empty, and the alert stops firing.
- **Why now:**
  - Sandbox usage has gone unbilled since 2026-11-21, and every day adds about 75 rows to resolve.
  - The affected Subscriptions' period ends 2026-12-16 00:00 UTC. Usage that reaches Stripe after its cycle invoice finalizes is billed on no invoice; with [w2/m1178](../../blocked/m1178/README.md) t003's 72-hour grace, that is about 2026-12-19 00:00 UTC. t004 therefore depends only on the fix being live, not on t003's 48-hour check.
- **Render parity is omitted:** REST, GraphQL, MCP and the dashboard change nothing. The usage page already shows these hours; only the Stripe invoice changes, to match it.
- **Decision state:** t004's default needs no decision: it acknowledges, which sends nothing to Stripe. Retrying rows of a still-open period re-emits on the live key, which the runbook reserves for a guarded live repair (w4/m81 t005). t004 retries only if the user's approval is recorded in this README before it runs.

## Progress 2026-12-15

- `5ca833b4db` ships t001, t002 and t006. `pricing.StripeMeterDecimal` rounds half-up to `min(12, 15 − integer digits)` decimals and replaces `TrimDecimal` in `scaleUnits` (sandbox, cron) and `billing.scaleDown`; Key Value keeps its six micro-USD decimals inside the same 15-digit bound. The reconciler applies the rule, converts sandbox CPU and memory to weighted units and compares within `settle.go`'s tolerance. Runbook §5, ADR023 and ADR040 now state the 15-digit rule.
- t006's mutation check: putting the fixed 12-place rounding back fails `TestStripeMeterDecimalKeepsTo15SignificantDigits`, `TestScaledMeterValuesStayWithinStripeLimits`, `TestScaleDownKeepsTo15SignificantDigits`, `TestStripeMeterEventScaledKindsKeepTo15SignificantDigits` and `TestStripeMeterEventMapping`.
- Key Value's micro-USD conversion is still missing from the reconciler (t002's out-of-scope note); list it at closeout.
- Next: once production's pin carries `5ca833b4db`, t004 resolves the refused rows (acknowledge by default), then t003 reads the day of exports, then t005 and t007.

## Unblocked 2026-12-25 (`/pm unblock w2/m1177`)

- **Source:** verified evidence. The gate ``pin must carry `5ca833b4db` `` holds: `git merge-base --is-ancestor 5ca833b4db 46118435a76a` succeeds for production's pin of 2026-12-25 07:51Z. The first pin to carry it was `14b240d06635`, at 2026-12-16 00:13Z.
- **t004 is settled by another item:** [w9-routine/m1191](../../../w9-routine/done/m1191/README.md) t004 acknowledged the same 1,331 rows on 2026-12-25, by the user's decision of 2026-12-23 (acknowledge, replay none), which was this task's default. Nothing is left for t004 but to check the end state.
- **Next:** t003's live reading, then t005 and t007. No gate remains.

## Closeout 2026-12-25

Production, read-only: `SELECT`s in `BEGIN READ ONLY` on `bex-db`'s primary, Prometheus, and `report` with bex-api's live restricted runtime key read from `bex-system/bex-stripe` under `BEX_STRIPE_ALLOW_LIVE=1`, never printed (no other Stripe key is on this host; w5/180 ran its live reads the same way).

1. **Every scaled meter value keeps to 15 significant digits and 12 decimals.** `5ca833b4db` (t001, t006), with `TestStripeMeterDecimalKeepsTo15SignificantDigits`, `TestScaledMeterValuesStayWithinStripeLimits` and `TestScaleDownKeepsTo15SignificantDigits`. w9-routine/m1191 later routed every branch of `stripeMeterEvent` through the same `pricing.StripeMeterDecimal` and removed `TrimDecimal`.
2. **The reconciler applies the rule.** `5ca833b4db` (t002): `meter_value`, `sandbox_compute_ratios` and the `settle.go` tolerance in `scripts/stripe_billing_reconcile.py`, with their tests, and runbook §5 states the rule.
3. **No row exported after the deploy was refused, and sandbox hours bill** (query time 2026-12-25 09:59Z):
   - 18,731 `usage_hourly` rows have been exported since the fix's deploy, all `emitted`: 4,170 build, 5,241 instance, 5,241 egress, 1,071 storage, 714 storage capacity, 1,200 disk, 240 sandbox snapshot, 149 sandbox CPU, 154 sandbox memory and 551 agent-model rows. Exports were paused until 2026-12-20 08:06Z (the export floor in [w9-routine/165](../../../w9-routine/blocked/165.md)), so the first was at 2026-12-20 08:06Z.
   - The last refused row was last tried at 2026-12-15 09:18Z, on the code before the fix.
   - In `bex`, all 303 sandbox CPU and memory rows exported since the deploy are `emitted`, and 301 of them are 2 CPU-seconds or 7 GB-seconds or more, a size the old rounding made too long. Their windows run from 2026-12-20 07:00Z to 2026-12-23 07:00Z.
   - `report` for `bex` (`tea-d98210cbbpdc73dcrkvg`) shows `match: true` for `sandbox_compute_seconds` over the windows of 2026-12-22 (exported 2026-12-24 02:50Z to 2026-12-25 01:20Z): local `50836620.1117318566`, Stripe `50836620.11173185639`. Over 2026-12-21 it matches too: local `60387623.463687144840`, Stripe `60387623.4636871455`. All 1,857 and 1,908 rows of those days are `emitted`.
   - The other meter summaries match too, except `key_value_cost_microusd`, which the reconciler still compares as raw seconds (t002's out-of-scope note). That is filed as [w2/146](../../146.md). The invoice-line mismatches are the expected ones of a one-day window against the period-to-date preview.
4. **The reject queue is empty** (2026-12-25 10:02Z): `bex_billing_export_rejected_rows` reads 0 on both bex-api pods, and no `BillingPermanentReject` or `BillingPermanentRejectGrowing` alert is pending or firing. All 1,331 issues of this class are resolved as `acknowledge`, each with an actor and a reason, and 1,331 `billing.ResolveExportIssue` audit rows exist. None was retried (w9-routine/m1191 t004).

t005 applied one `/simplify` finding and declined three ([t005](done/t005.md)).
