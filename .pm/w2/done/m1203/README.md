# w2 · m1203 — An exported usage hour never changes: one replica meters at a time, and every writer leaves a row Stripe has seen alone

**Worker:** worker2 **Goal:** once a `usage_hourly` row has been sent to Stripe, nothing in bex changes it. Today that holds only by timing (the 48-hour seal) and convention, not by construction. After this milestone the usage rollup runs on one replica at a time, on ticks aligned to the hour. Overwrite writers refuse a row that has been attempted or emitted. Additive writers move a late amount into the open hour, as agent-model usage already does, and a database trigger backs both up. Any write that reaches an exported row is counted and alerts. It is the prerequisite for exporting before 48 hours ([w2/m1204](../../blocked/m1204/README.md)), and it closes today's double-replica race on its own. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The usage rollup runs on one replica at a time, on a tick aligned to the hour](done/t001.md) — **DONE** | 1h30m | — |
| t002 | [Overwrite writers refuse a row Stripe has seen, and count it](done/t002.md) — **DONE** | 1h30m | — |
| t003 | [Additive writers move a late amount into the open hour instead of an exported row](done/t003.md) — **DONE** | 1h30m | — |
| t004 | [A database trigger keeps an exported row's quantity as a backstop](done/t004.md) — **DONE** | 1h | t002, t003 |
| t005 | [The seal clears the catch-up window by construction](done/t005.md) — **DONE** | 45m | — |
| t006 | [An alert fires when a write reaches an exported row](done/t006.md) — **DONE** | 30m | t002, t003 |
| t007 | [Production: one replica holds the rollup, and no write has changed an exported row](done/t007.md) — **DONE** | 30m | t001, t004, t005, t006 |
| t008 | [Simplify](done/t008.md) — **DONE** | 15m | t007 |
| t009 | [Test coverage](done/t009.md) — **DONE** | 45m | t007 |
| t010 | [Closeout](done/t010.md) — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~8h25m**.

## Definition of done

1. The usage rollup (startup catch-up and every tick) runs under one `RunExclusive` lock across replicas. Its ticks fire a few minutes after each hour boundary, not at the pod's start time plus whole hours. A test runs two passes concurrently and gets one row per (resource, kind, tier, hour).
2. Every writer of `usage_hourly` leaves a row whose `billing_export_attempted_at` is set, or whose state is not `pending`, unchanged:
   - `upsertUsageHourly`, the disk re-meter and the custom-domain meter refuse the write;
   - the sandbox, sandbox CPU, sandbox storage and object storage writers add the late amount to the open hour.
   - Each refusal increments `bex_usage_write_after_export_total{kind,outcome}`.
3. A database trigger keeps an exported row's `quantity`, `tier` and `unbilled` even when a write bypasses the Go guards, and records the attempt.
4. The export seal can no longer reach an hour the catch-up can still write; a test asserts the boundary for the App and disk meters.
5. On production, one replica holds the rollup lock at a time, and a day after the pin the late-write counter reads 0, or each count is explained in the README.

## Source + Goal linkage

- **Source:** the user's question on 2026-12-15 UTC why bex waits 48 hours before sending usage to Stripe, and the research that followed. Three independent agents (a design read, an adversarial hunt for late writes, and a production measurement) checked the code and 30 days of production data. `/pm to w2` filed the result with [w2/m1204](../../blocked/m1204/README.md).
- **The protection is conventional today.**
  - The emitter sends a row once `window_start < now − 48h` (`lego/backend/internal/billing/emitter.go:211`, `store/billing.go:168`).
  - Nothing stops a later write to it. Only agent-model usage guards on export state (`store/agent_model_usage.go:165`).
  - Unguarded writers: `upsertUsageHourly` overwrites (`store/usage.go:313`). `addSandboxUsage` (`store/sandbox_meter.go:345`), sandbox CPU (`store/sandbox_cpu.go:162`), sandbox storage (`store/sandbox_storage.go:447`) and object storage (`store/objectstorage_sweep.go:344`) add.
  - [ADR045](../../../../docs/ADR045-security-review-round3.md) finding 2 named this and was fixed only by coupling two constants (`ClampSealHours`).
- **Every replica runs the rollup.** `cmd/api/main.go:504` starts `go usageSvc.Run(ctx)` with no lock, though `RunExclusive` exists and guards other loops (`main.go:2201`, `:2740`).
  - Both replicas read a meter's cursor before either writes. If their `servedTier` differs, they write a second row in another tier for the same hour, which double-bills even with today's seal.
  - Production, 30 days: 149 rollouts and about 990 pods. 126 pods were killed about 6 s into their startup catch-up, and the next pod redid it.
- **Ticks are not aligned to the hour.** The ticker counts from process start (`usage/service.go:698`), so a closed hour is first metered a median 28 minutes after it ends (p90 52, worst about 60; Loki rollup lines over 697 hours). A pod started at 21:59:54 metered each window just before the next boundary.
- **The 48-hour seal overlaps the catch-up by one to two hours.**
  - At 10:30 the seal admits the hour starting 10:00 two days earlier (`now − 48h`).
  - The App catch-up can still write that hour (its floor is `last + 1h − 48h`, `usage/service.go:1247`), and the disk catch-up one hour more (`through − 48h`, `:2063`).
  - `ClampSealHours`'s comment says the two windows cannot overlap.
- **Real rewriters exist.** The disk meter re-meters every disk row from its oldest hole forward (`usage/service.go:2058–2080`). The custom-domain meter re-meters a window whose cursor failed to advance (`usage/custom_domains.go:104–138`).
- **Goal linkage:** [ADR040](../../../../docs/ADR040-billing-metronome.md) §3: an exported row is final, and the invoice bills what the usage page shows ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** "exported means final" is enforced by the code and the database. Any breach is visible, and the double-replica tier race is gone.
- **Why now:** [w2/m1204](../../blocked/m1204/README.md) cuts the export delay from 48 hours to minutes, which removes the timing margin that hides these writes today. The tier race can double-bill now.
- **Dedupe:** `pm-search` for watermark, seal horizon, export latency, `SEAL_HOURS` and late writes (2026-12-15) found only [w2/m1178](../../blocked/m1178/README.md), which this milestone serves. `w9-routine/m1191` is about meter-value digits, not export timing.
- **Render parity is omitted:** an internal metering and export mechanism. REST, GraphQL, MCP and the dashboard are unchanged.

## Implementation record (2026-12-15)

- t001: `Service.Exclusive` (`store.PGStore.RunExclusive`, wired in `cmd/api/main.go`) runs the startup catch-up and each tick under the `usage:rollup` advisory lock; the ticker is now a timer to each hour boundary plus `RollupOffset` (2 minutes).
- t002, t003: one guard, `usageRowOpenSQL` (`store/usage_export_guard.go`), on `upsertUsageHourly` (refuses and counts `refused` only when the rewrite would change the quantity, so a re-meter of the same value is not a breach) and on `addSandboxUsage` and `addObjectStorageUsageTx` (which add the amount to the open hour through `addToOpenUsageHour` and count `redirected`). The sandbox compute, memory, CPU and storage writers all go through `addSandboxUsage`, so there are two additive helpers, not five.
- t004: migration `0428` adds the `usage_hourly_keep_exported` trigger and `usage_late_writes`; `bex_usage_late_write_records` publishes its row count from the rollup's metric pass.
- t005: the emitter's seal is the earlier of `now − SealHours` and `store.UsageSettledBefore(now)` (the hour's start − 49 h), so no hour a catch-up can write is admitted.
- t006: alerts `UsageWriteReachedExportedRow` (any refusal, or growth of the trigger's record count) and `UsageLateAdditionsRedirected` (over 20 redirects in an hour), with promtool cases.
- t009: `TestNoWriterChangesAnExportedRow` runs every writer (upsert, sandbox compute, sandbox storage, object storage, a raw UPDATE) against an attempted and an emitted row. Mutation spot-checks, each caught by a failing test: no rollup lock (`TestRollupPassRunsOnOneReplicaAtATimePG`), no overwrite guard (`TestOverwriteRefusesAnExportedRowAndCountsIt`), no sandbox guard (`TestNoWriterChangesAnExportedRow/sandbox_compute`), no trigger (`.../bypassing_the_Go_guards`), the old `now − 48h` seal (`TestSealNeverAdmitsAnHourACatchUpCanWrite`).
- t008: the five writers share `usageRowOpenSQL` and `addToOpenUsageHour`; nothing further to merge.

## Unblock record (2026-12-25 UTC)

- **Affected:** w2/m1203 t007, t010. **Source:** verified evidence, no user decision needed.
- **Gate checked:** ``pin must carry `3830fab539` `` plus one day of production. Production's pin `46118435a76a` (`5f3c450fdf`, 2026-12-25T07:51Z) carries `3830fab539` (`git merge-base --is-ancestor`).
- **When the code actually went live:** the first pin carrying it, `f875333870` (2026-12-16T07:17Z), never ran on today's cluster. The cluster rebuilt after the 2026-12-15 incident (`24bac13c94`; its Prometheus starts 2026-12-18T07:54Z) ran older images until pin `c0dad54d74` (2026-12-20T00:37Z). The first single-replica, hour-aligned rollup line is window 2026-12-20T00:00Z at 01:02:03Z. The day of production counts from there, and 5 days 9 hours had passed.
- **Next:** t007 reads production, t010 closes the milestone.

## Production proof (t007, read 2026-12-25T10:10Z)

All reads were read-only: Loki and Prometheus in `monitoring`, and `BEGIN READ ONLY` on `bex-db-1`, the `bex-db` primary.

- **One replica per hour, hour-aligned.** The Loki query was `{namespace="bex-system", service="bex-api"} |= "usage: rolled up window"`. All 130 windows from 2026-12-20T00:00Z through 2026-12-25T09:00Z were logged, each by exactly one pod, 120–128 s after the hour ends (median 124 s).
  - That span covered 143 bex-api pods, 32 of them in the last 24 h. Loki holds no `usage: rollup lock` error since 2026-12-18.
  - On the older image (windows 2026-12-18T09:00Z–2026-12-19T23:00Z), both replicas logged every window 4–13 minutes after the hour. That is the race this milestone removed.
- **No late write.**
  - `bex_usage_write_after_export_total` has no series in Prometheus since its data starts (2026-12-18T07:54Z), so no pod counted a `refused` or `redirected` write.
  - `bex_usage_late_write_records` peaked at 0 over 30 d, and `SELECT count(*) FROM usage_late_writes` returns 0.
  - The trigger `usage_hourly_keep_exported` is enabled (`tgenabled = O`), with the schema at migration 456.
  - `UsageWriteReachedExportedRow` and `UsageLateAdditionsRedirected` are loaded with health `ok`, and neither appears in 30 d of `ALERTS`.
- **No two-tier hour.** `usage_hourly` holds 25,213 rows since 2026-12-20T00:00Z.
  - No (workspace, resource, kind, hour) has two tiers in any meter this milestone guards.
  - The 3 groups that do are one agent session's cost, input-token and output-token rows for the 2026-12-22T15:00Z hour, in which it used two models. For agent-model usage the tier is the model id by design (`store/agent_model_usage.go:28`, `:41`), so these are not the replica race.
  - Windows 2026-12-15 through 2026-12-19 also have no two-tier group.
- **Acceptance:** one replica per hour, every hour metered within 10 minutes of its end, no two-tier hour, and every late-write count is 0. Met.

## Closeout (t010, 2026-12-25)

1. One lock, hour-aligned ticks: `Service.exclusive` under `RollupLockName` and `nextRollupTick` (`usage/service.go:825–852`), tested by `TestRollupPassRunsOnOneReplicaAtATimePG` and `TestNextRollupTickIsTheNextHourBoundaryPlusOffset`. On production: one pod per window, 2 minutes after the hour.
2. Writers leave an exported row alone: `usageRowOpenSQL` and `addToOpenUsageHour` (`store/usage_export_guard.go`), tested by `TestOverwriteRefusesAnExportedRowAndCountsIt` and `TestNoWriterChangesAnExportedRow`.
3. Trigger backstop: migration `0428`, tested by `TestNoWriterChangesAnExportedRow/bypassing_the_Go_guards`. It is enabled on production.
4. Seal boundary: `emitter.go:222` takes the earlier of `now − SealHours` and `store.UsageSettledBefore(now)`, tested by `TestSealNeverAdmitsAnHourACatchUpCanWrite`, which passed again on 2026-12-25.
5. Production: the t007 reading above.
