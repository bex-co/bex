# w5 · m929 — A Free web service held for spent Free hours or high egress runs again only through a paid plan's deploy

**Worker:** worker5 **Goal:** no resume, restart or canceled deploy lets a Free web service run on Free while its workspace's Free hours are spent or its high-egress hold stands; the deploy that applies a saved paid plan is the way back, as on Render. **Status:** blocked (t001–t006 done and shipped in `15fe3cbd20`; t007 waits for production to carry it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Resume checks the month's Free hours as the meter reads them — **DONE** | 45m | — |
| [t002](done/t002.md) | Restart of a held Free service is refused; only a deploy applying the saved paid plan lifts the hold — **DONE** | 45m | — |
| [t003](done/t003.md) | The sweepers find the open paid-plan deploy, not the newest deploy row — **DONE** | 45m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 3h30m**.

## Definition of done

1. On production in `bex-canary`, on a disposable Free web service with a saved Starter plan and the Free-hours hold placed by hand (as w5/m777 did): restart is refused with 409 on REST, GraphQL and MCP; a deploy applies Starter and lifts the hold; a deploy queued behind it and canceled does not make the next sweep re-suspend it.
2. A real-DB test shows resume of a user-suspended Free web service refused with `FREE_INSTANCE_HOURS_EXHAUSTED` when the month's meter reads 750 h (production cannot spend 750 h for a check).
3. ADR018 § Services & lifecycle: Suspend / Resume records it, and w34-routine/366, 393 and 496 are closed by this milestone.

## Implementation (2026-12-10, t001–t006)

- **t001:** `requireFreeHoursAvailable` (`lego/backend/internal/apps/free_hours.go`) also reads the month's meter (`spentFreeHoursMonth`, shared with `requireFreeHoursLeft`) for a suspended service whose saved and running plans are both Free, so Resume answers 400 `FREE_INSTANCE_HOURS_EXHAUSTED` on REST, GraphQL and MCP and `serverActions` reads `free_hours_exhausted` (`unavailable` when the meter cannot be read, which refuses too). REST leaves a billing hold in place only when one exists (`resumeLifts`), so the meter's refusal is 400 there as well. A saved paid plan resumes through the deploy that applies it.
- **t002:** `validateTrigger` (`lego/backend/internal/deploys/service.go`) refuses a restart of a suspended service even when the deploy would lift a Free plan's hold, with 409 "… is suspended; deploy it to apply its saved starter plan and run it again"; `ActionCapabilities` reads Restart `suspended`.
- **t003:** `PaidPlanDeployLive` asks for an open deploy (`store.OpenDeployStatuses()`), and the `freehours` and `highegress` test fakes honor `Statuses` and `Limit`.
- **t004:** ADR018 § Services & lifecycle: Suspend / Resume and Restart record it; the dashboard already renders both preconditions (`dashboard/src/features/capabilities/lib/resource-actions.ts`), so it needed no change.
- **Tests:** `TestAResumeOntoFreeIsRefusedOnceTheMeterReadsTheFreeHoursSpentPG` (DoD 2, real Postgres meter at 750 h), `TestARestartOfAServiceItsFreePlanHoldsIsRefusedOnEverySurface`, `TestAResumeOntoFreeReadsTheMonthsMeter`, `TestActionCapabilities_RestartAgreesWithTheVerb`, `TestSweepHoldsOffWhileALiftingDeployIsLive`, `TestSweepSuspendsFreeWebServicesOverTheThreshold`; each fails with its fix reverted.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-09, round 16: compute-plan changes), filed by `/pmx them to w5`; read at `origin/main@e4f90afd1d` and re-checked at `b4c45f341d`. Item 2. Absorbs [w34-routine/366](../../../w34-routine/done/366.md) (its live-meter residual after w5/m776), [w34-routine/393](../../../w34-routine/done/393.md) and [w34-routine/496](../../../w34-routine/done/496.md), moved to `w34-routine/done/` as source evidence; not fixed by the move.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). [render.com/docs/compute-plans](https://render.com/docs/compute-plans): "The Update service endpoint does _not_ trigger a new deploy" and "your service's compute plan does not change until the first successful deploy _after_ you update it". bex saves a plan change for the next deploy since w6/m609 and reads the running plan with `App.RunningTier()` (`lego/types/v1alpha1/app_types.go`); billing and Free hours (w6/m609), edge caching (w2/m770) and scaling (w6/m795) follow it, and disks are w35/m825 (parked). The operator is already right: its reconcile substitutes the running release's spec in memory (`withPendingReleaseView`, `lego/operator/internal/controller/app_controller.go`). [render.com/docs/free](https://render.com/docs/free): using up the month's Free hours "suspends all Free web services until next month", and a service suspended for high traffic is restored "by moving it to any paid compute plan".
- **Expected outcome:** the only way a held Free web service runs again before the month ends is the deploy that applies a paid plan, as on Render.
- **Why now:** w5/m776 and w5/m777 built these holds, and each of the three holes lets Free compute run past the cap or puts a paying upgrade back to sleep mid-rollout.
- **Render parity:** included (t004): REST, GraphQL, MCP and the dashboard's Resume and Restart actions.
