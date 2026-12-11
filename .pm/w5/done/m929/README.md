# w5 · m929 — A Free web service held for spent Free hours or high egress runs again only through a paid plan's deploy

**Worker:** worker5 **Goal:** no resume, restart or canceled deploy lets a Free web service run on Free while its workspace's Free hours are spent or its high-egress hold stands; the deploy that applies a saved paid plan is the way back, as on Render. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Resume checks the month's Free hours as the meter reads them — **DONE** | 45m | — |
| [t002](done/t002.md) | Restart of a held Free service is refused; only a deploy applying the saved paid plan lifts the hold — **DONE** | 45m | — |
| [t003](done/t003.md) | The sweepers find the open paid-plan deploy, not the newest deploy row — **DONE** | 45m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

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

## Production check (2026-12-11, t007, pin `6cd8f5d7e37c`)

Pin `6cd8f5d7e37c` (`643fd902c8`, carries `15fe3cbd20`): both `bex-api` replicas ran `bex-operator@sha256:bfe2c98ae684…`. Walked 01:23–01:32 UTC as the QA user (`scripts/qa-login.sh`) in `bex-canary`, with a run-minted key (`scripts/qa-mcp.py`), on a Free web service created for it over REST (disposable): `qa-20261211-m929-web` (`srv-dcdl15ma754s73a6le80`, image `busybox:1.37` serving `httpd` on `$PORT`), live at 01:24:07.

- **Setup:** REST Update Service (`PATCH`, `serviceDetails.plan: starter`, 200) saved Starter and opened no deploy: the App read `spec.tier: starter`, `status.servedTier: free`. As w5/m777 did, a REST suspend (202) set `spec.suspended` and the store row, the Free-hours mark `app.bex.co/free-hours-suspended: 2026-12` was set on the App with the production kubeconfig, and a REST resume (202) lifted the user's hold and left the mark: `suspenders: ["billing"]`, GraphQL `billingSuspension: "free_tier_usage_exceeded"`.

| Case | Call | Answer | Then |
| --- | --- | --- | --- |
| The actions | GraphQL `serverActions`, `deployActions` | `restart` precondition `suspended`, `resume` `free_hours_exhausted`, `deploy` none, `rollback` `suspended` | — |
| Restart | REST `POST …/restart` | 409 `conflict`, "service \"srv-dcdl15ma754s73a6le80\" is suspended; deploy it to apply its saved starter plan and run it again" | still suspended |
| Restart | GraphQL `restartServer` | `null` with the same conflict | still suspended |
| Restart | MCP `restart_service` | `isError`, the same sentence | still suspended; no restart deploy row and no event from the three |
| Resume | GraphQL `resumeService` | `FREE_INSTANCE_HOURS_EXHAUSTED`, `month: 2026-12`, "… or deploy \"qa-20261211-m929-web\" to apply its saved starter plan and run it now" | still suspended |
| Resume | MCP `resume_service` | `isError`, "… Suspended by billing: bex suspended it because the workspace has used its monthly Free instance hours …" | still suspended |
| Deploy (D1) | REST `POST …/deploys`, 01:25:28 | 201 `dep-dcdl22ea754s73a6leb0`, `created` | `suspender_removed` (`actor: billing`) at 01:25:30; the mark gone, `suspenders: []` |
| Queued behind it (D2) | REST `POST …/deploys`, 01:25:30 | 202, `dep-dcdl22lurgus73e3jijg` `queued` | — |
| Cancel D2 | REST `POST …/deploys/<D2>/cancel`, 01:25:37 | 200 `canceled`, `finishedAt` 01:25:37 | `?limit=1` returns D2 `canceled`; `?limit=1` with the five open statuses, the read `PaidPlanDeployLive` now makes, returns D1 `update_in_progress` |
| D1 settles | — | `live` at 01:25:55 | `servedTier: starter`, `service_resumed` at 01:25:54, the URL answered 200 |
| The next sweeps | each replica's five-minute Free-hours and high-egress sweeps, watched to 01:32 | — | not suspended, no mark, `suspenders: []`, `servedTier: starter` |

- **What the sweep part shows and what it does not:** the Free-hours sweep suspends only in a workspace whose month's meter reads the 750 h spent, and `bex-canary`'s read 341 h (GraphQL `usage.freeInstanceHours`); the high-egress sweep only past 10 GiB a day. So no sweep on production could have re-suspended this service whatever `PaidPlanDeployLive` answered, and D1 went live 27 s after it was triggered. Production shows the state the fix reads (an open deploy behind a newer canceled one) and that nothing re-suspended the service; the hold-off itself rests on `TestSweepHoldsOffWhileALiftingDeployIsLive`, whose fakes honor `Statuses` and `Limit`, as DoD 2 rests on the real-DB meter test.
- **DoD 2:** `TestAResumeOntoFreeIsRefusedOnceTheMeterReadsTheFreeHoursSpentPG` (t006). **DoD 3:** ADR018 § Services & lifecycle: Suspend / Resume records the change and now this check; w34-routine/366, 393 and 496 record the close.
- **Cleanup:** the service was deleted (`DELETE` 204, by-id `GET` 404), the run-minted key was revoked, the QA session logged out, and the state file and kubeconfig were deleted.

## Decisions

- **2026-12-11, `/loopx w5` (`/pm unblock`, verified evidence, no user decision):** the gate, pin must carry `15fe3cbd20`, holds. The newest pin on `origin/main` is `643fd902c8` `chore(deploy): pin platform images to 6cd8f5d7e37c`, `git merge-base --is-ancestor 15fe3cbd20 6cd8f5d7e37c` exits 0, and both production `bex-api` replicas run that pin's `bex-operator@sha256:bfe2c98ae684…`. Affects t007. Next: DoD 1 in `bex-canary` on a disposable Free web service, then close. No gate remains.
- **2026-12-11, `/loopx w5`, closed:** DoD 1 held on pin `6cd8f5d7e37c` (§ Production check), DoD 2 and 3 as recorded there. t007 moved the milestone to `done/`.
