# w4 · m715 — Price a cron minute at Render's per-minute rate × 0.70, not at the compute rate over 730 hours

**Worker:** worker4 **Goal:** every cron job tier bills and displays Render's per-minute cron price × 0.70 (within Render's display rounding) across the price sheet, New Cron Job form, Plan page, plan-change confirm, usage estimate, cron job minimum (§18), and Stripe export — without adding a new Stripe Price or retroactively re-pricing already-invoiced usage. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add cron per-tier rates and cutover to the price sheet, update `InstanceUSDPerMinute`, and hold `cronTier` directly to Render × 0.70 — **DONE** | 45m | — |
| [t002](done/t002.md) | Record cron run time on its own meter kind from the cutover, keep deleted cron jobs typed, and price cron minimums across the cutover — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Export cron seconds on the existing tier compute meter scaled to the cron rate, and keep settle targets in agreement — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Update dashboard charge labels, locales, and cron plan-picker tests — **DONE** | 45m | t001, t002 |
| [t005](done/t005.md) | Update ADR030, ADR023, and ADR040 to document cron per-minute pricing and drop the 720/730 note — **DONE** | 25m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 25m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, about 5h10m**.

## Decision (2026-11-29, `/loopx w4` worker, promoting w4/752)

Render parity (`ADR008 § Render parity first`) and `ADR030 §2` (Render's prices less 30%) settle the target rate:

- **Render (`render.com/pricing § Compute > Cron Jobs`, read 2026-11-26; `lego/backend/internal/pricing/testdata/render-cron-prices.tsv`):** each row is the plan's monthly compute price over a 30-day month (43,200 minutes), displayed to five decimals (`0.5c-512mb` $0.00016/min, `1c-2g` $0.00058/min, `2c-4g` $0.00197/min, `4c-8g` $0.00405/min, `4c-16g` $0.00521/min, `8c-32g` $0.01042/min). `render.com/docs/cronjobs`: "Billing is prorated by the second, based on active running time".
- **Why a dedicated meter kind + cutover instead of mutating `instance_seconds` in place:** cron jobs currently share `kind = 'instance_seconds'` and `resource_kind = 'service'` with web services, private services, and background workers in `usage_hourly` and `usage_monthly`; `usage_retired_resources` stores no `service_type`; and `ExportedUsageTotals` (`lego/backend/internal/store/billing.go:253`) groups by `(kind, tier, resource_kind)` without `service_id`. A dedicated cron usage kind (`cron_instance_seconds`) starting at a UTC hour/month cutover (`pricing.yaml` `cronJob.billedFrom`, after the deploy that carries it) keeps already-invoiced history untouched, prevents the 48-hour catch-up loop from double-counting hours across the deploy boundary, keeps deleted cron jobs self-describing after compaction, and lets `ExportedUsageTotals` and `settle.go` (`meterTargets`) scale only cron rows onto `instance_seconds.service.<tier>` without adding a 21st Stripe Subscription item.
- **Customer-visible price change:** cron per-minute pricing rises by ~1.4% (730/720) to match Render × 0.70 (`Standard` displays `$0.00041/min` instead of `$0.0004/min`; `Pro Ultra` displays `$0.0073/min` instead of `$0.0072/min`). The implementing worker must report this price rise in its result's `decisions:`.

## Definition of done

- **Price sheet & guard:** every paid cron tier's bex per-minute rate equals Render's `render-cron-prices.tsv` per-minute price × 0.70 within Render's display rounding, `cronTier` in `lego/backend/internal/pricing/price_table_test.go` checks that directly (dropping the 720/730 relation), and `TestEveryRenderPriceRowHasADisposition`, `TestEveryPricedTierAnswersARenderRow`, and `TestPriceTableGuardFailsOnACentAndNamesTheTier` pass.
- **Display agrees with billing:** `pricing.Sheet.InstanceUSDPerMinute`, GraphQL `InstanceType.usdPerMinute`, the New Cron Job form, a cron job's Plan page, and the plan-change confirm all display the cron per-minute rate.
- **Metering & cutover:** from `cronJob.billedFrom`, cron jobs meter run seconds into `cron_instance_seconds` (deleted cron jobs retain `service_type` in `usage_retired_resources`); hours before the cutover stay on `instance_seconds` and are never re-priced; compaction preserves both kinds without altering historical totals.
- **Usage estimate & cron minimum agree:** `pricing.Sheet.EstimateIncluding` prices `cron_instance_seconds` at the cron tier rate, and `chargeCronMinimumMonth` (`usage/cron_minimum.go`) prices pre-cutover `instance_seconds` and post-cutover `cron_instance_seconds` each at its own exact rational rate so the $0.70 monthly minimum top-up (§18) matches what is billed.
- **Stripe export & settle without a new Price:** `stripeMeterEvent` exports `cron_instance_seconds` on the existing `instance_seconds.service.<tier>` meter scaled by exact rational `cronRate / computeRate` (12 decimal places), `BillableMeterNames` stays at 20 items (`TestCatalogFitsOneSubscription` passes), and `ExportedUsageTotals` → `meterTargets` awaits the exact scaled units for cron rows while leaving web/private/worker `instance_seconds` unscaled.
- **Dashboard:** the Billing charge tree displays a localized label for `cron_instance_seconds` in all eight locales (never raw `cron_instance_seconds`), and `yarn lint` + `yarn test` pass.
- **Docs:** `docs/ADR030-pricing.md` (§7, §9, §18), `docs/ADR023-usage-metering.md`, and `docs/ADR040-billing-metronome.md` document the cron rate, cutover, and scaled export, and drop the 720/730 divergence note.

## Source + Goal linkage

- **Source:** promoted from [w4/752](../752.md) on 2026-11-29 by `/loopx w4`. That note was filed by `w4/m690` t002 on 2026-11-26.
- **Evidence (`origin/main` `e085030a9b`):**
  - `lego/backend/internal/pricing/testdata/render-cron-prices.tsv` lists Render's per-minute cron prices derived over a 30-day month (43,200 min).
  - `lego/backend/internal/pricing/pricing.yaml` has only 730-hour `compute` rates (`MonthSeconds = 2,628,000`), and `InstanceUSDPerMinute` (`lego/backend/internal/pricing/monthly.go:73`) multiplies `compute` by 60.
  - `cronTier` (`lego/backend/internal/pricing/price_table_test.go:240`) checks Render's cron minute against `compute * MonthSeconds / 0.70 / 43200`, 1.4% off ADR030's 30%-off promise.
  - `processAppMeterWindowResult` (`lego/backend/internal/usage/service.go:1315`) writes cron runs as `instance_seconds` with `resource_kind = 'service'`; `usage_retired_resources` (`0151_usage_retired_resources.up.sql`) has no `service_type`; `ExportedUsageTotals` (`lego/backend/internal/store/billing.go:253`) groups by `(kind, tier, resource_kind)`.
  - `docs/ADR030-pricing.md` §9 (line 234) and §18 (line 359) record the 720/730 gap under `w4/752`.
- **Goal linkage:** Render parity and pricing consistency ([ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR030 §2](../../../../docs/ADR030-pricing.md)).
- **Expected outcome:** every cron tier charges and displays Render's per-minute rate × 0.70, and `cronTier` catches any future Render cron price change directly without a 720/730 carve-out.
- **Why now:** `w4/m690` established the live weekly Render pricing guard; closing the 720/730 exception removes the last pricing-table carve-out in `price_table_test.go` and brings cron billing, estimates, minimums, and displayed rates into full agreement.
- **Render parity:** included (t006). The change touches GraphQL `instanceTypes.usdPerMinute`, REST/GraphQL/MCP `usage` estimates, and the dashboard create/plan/billing surfaces.
