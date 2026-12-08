# w22 · m846 — Prevent Kubernetes `TooManyMissedTimes` from permanently wedging long-running cron jobs while preserving Render's single-delayed-run guarantee

**Worker:** worker22 **Goal:** a cron job whose scheduled or manual execution spans more than 100 schedule intervals (valid within Render's 12-hour limit) never triggers Kubernetes's `TooManyMissedTimes` permanent scheduling halt, and still executes the single delayed slot on completion as Render documents. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Add a deterministic cron-schedule missed-slot window helper that detects when missed ticks exceed a safe threshold and computes the timestamp just before the single most recent missed tick — **DONE** | 1h30m | — |
| [t002](done/t002.md) | Wire `boundMissedCronSlots` into `convergeCronRuntime` while preserving `skipSlotsMissedWhileSuspended` for owner suspension and single-delayed-run semantics for long scheduled and manual runs — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | Add operator unit/envtest tests for 100+ missed intervals (up to Render's 12-hour limit) on scheduled and manual runs and update `docs/ADR038-cron-jobs.md` — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 45m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

Total: **6 tasks, ~5h45m**.

## Definition of done

1. A `CronJob` with schedule `* * * * *` or `*/5 * * * *` whose active scheduled or manual Job runs for up to 12 hours has its `status.lastScheduleTime` bounded well below Kubernetes's 100-missed-slot `TooManyMissedTimes` cliff throughout and on completion, leaving exactly one delayed slot pending (never halting scheduling and never dropping Render's single delayed run).
2. Existing owner-suspension skip tests (`TestResumingACronJobSkipsTheSlotsItMissed`, `TestResumingACronJobDuringAManualRunSkipsTheSlotsItMissed`) stay green without relaxing assertions.
3. `make lint && make test` in `lego/operator/` passes and `docs/ADR038-cron-jobs.md` documents the missed-slot bounding mechanism.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22` (2026-12-07, item 2), filed by `/pmx them to w22`; code audit of `skipSlotsMissedWhileSuspended` and `convergeCronRuntime` (`lego/operator/internal/controller/app_controller.go:6197-6264`), `cron_resume_test.go:32-93`, and `render.com/docs/cronjobs#single-run-guarantee`.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`) and Pillar 1/2 (reliable Render-compatible cron execution without Kubernetes failure modes leaking to tenants).
- **Expected outcome:** Long-running cron jobs within Render's 12-hour budget never silently die forever after 100 intervals.
- **Why now:** Silent permanent scheduling death with zero tenant alert is a high-severity reliability defect on any frequent cron job whose run exceeds 100 intervals.
- **Render parity task:** omitted — pure operator scheduling mechanism with no REST, GraphQL, MCP, or dashboard surface change; preserves Render's documented 12-hour timeout and single-delayed-run guarantee.
