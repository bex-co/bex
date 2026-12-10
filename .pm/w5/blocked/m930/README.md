# w5 · m930 — A deploy is judged on, and records, the plan it runs: the Free rollback limit, the move-to-Free notice and OOM limits

**Worker:** worker5 **Goal:** a deploy's Free-plan limits, its "Updated to a free compute plan" notice and its OOM events all match the plan that release actually ran, whatever was saved before or after it. **Status:** blocked (t001–t006 done and shipped in `ab95ee6072`; t007 waits for production to carry it)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Free's two-deploy rollback limit applies while either plan is Free, and a save after a rollback opens cannot change its plan — **DONE** | 1h | — |
| [t002](done/t002.md) | The "Updated to a free compute plan" notice compares the running plan with the deploy's plan, on every path that opens a deploy — **DONE** | 1h15m | — |
| [t003](done/t003.md) | OOM events report the memory limit of the release that ran — **DONE** | 1h | — |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, about 4h30m**.

## Definition of done

1. On REST, GraphQL and MCP: a rollback past Free's two-deploy limit is refused while either the running or the saved plan is Free, and a save after a deep rollback opened on a paid service cannot make it run on Free.
2. A deploy that moves a paid-running service onto Free carries `isTransitionToFreeTier: true` on every path that opens a deploy (manual, Git push, deferred, Blueprint sync, Compute page), and a never-paid service never does.
3. A Free OOM event reads `512Mi` after a save-only plan change to Standard and after a deployed one.
4. Each case has a regression test that fails when its code is reverted; one production check in `bex-canary` with a disposable Free web service covers the rollback and OOM cases; ADR018 § Deploys: Rollback and § Services & lifecycle: Service events record it; w34-routine/391, 392 and 399 are closed by this milestone.

## Implementation (2026-12-10, t001–t006)

- **t001 (reshape confirmed):** a rollback stamps a release, and the operator's `projectRuntimeApp` copies the saved spec, plan included (`Tier` is release identity); a plan saved after the rollback opened waits for the next deploy, and the operator adopts the rollback on the spec it was requested with (w22/m787's `AnnotationRequestedRelease`). So a rollback runs the plan saved when it is requested, and `RunningTier()` alone (w34-routine/391's fix) would judge it on a plan it does not run. `freeRollbackLimited` (`lego/backend/internal/deploys/actioncaps.go`) applies the two-deploy limit while either the saved or the running plan is Free, so the verb, `List`/`Get` `buildAvailable` and `deployActions` agree; the refusal names the way further (deploy the saved paid plan, or upgrade). `rollbackFetched` judges the depth again inside the release selector, on the App re-read under the trigger lock, so a plan saved between the request and the release write cannot take a deep target onto Free. `CompareRollback` already compared the saved plan, the one the rollback runs; its doc says so and a test pins it against the `RunningTier()` swap.
- **t002:** `store.WithReleasePlan(ctx, a)` replaces `WithFreePlanTransition`: every path that opens a release passes the App its write leaves (`rollout.Tracker.Open`, `deploys.openRelease` for manual/API/hook/resume/restart/rollback/deferred/build-waiting deploys, the Git push redeploy, checked-commit deploys, Blueprint syncs), and the row records `plan` (migration 0399) and `free_plan_transition` = `PaidPlan(RunningTier) && !PaidPlan(saved)`; deferred and build-waiting rows take both when promoted, and a first deploy records the plan it was created on.
- **t003:** `deploy_ended` and `pre_deploy_ended` read `memoryLimit` from the deploy row's `plan` (attached by `attachDeployEnds`), and a `server_failed` memory kill records its plan's limit in `service_event_facts.memory_limit` when written (`instanceExitFacts`, from `RunningTier`); rows from before either fall back to `RunningTier`, never the saved plan. A deleted service's event still names the recorded limit by id.
- **t004:** REST, GraphQL and MCP share `deploys.Service`, `rollout` and `events.Service`; the dashboard reads `buildAvailable`, `deployActions`, `currentPlanLower`, `isTransitionToFreeTier` and the events' `memoryLimit` from the API, so it needed no change. ADR018 § Deploys: Rollback, its deploy-notice paragraph, and § Services & lifecycle: Service events record it; Render's answer under a pending plan change stays unverified (the `w10/blocked/002` gate).
- **Tests:** `TestTheFreeRollbackDepthHoldsWhileEitherPlanIsFree`, `TestDeployActionsOfferNoDeepRollbackWhileEitherPlanIsFree`, `TestAPlanSavedWhileARollbackOpensCannotTakeADeepTargetOntoFree`, `TestRollbackComparisonWarnsOnThePlanTheRollbackRuns`, `TestAFreePlanSavedBehindAnUnadoptedRollbackLeavesTheRollbackOnItsPlan` (REST and MCP), `TestOpenMarksAMoveToTheFreePlan`, `TestADeployRecordsThePlanItRunsAndAMoveOntoFree`, `TestARollbackOntoASavedFreePlanRecordsTheMove`, `TestAGitPushAppliesTheSavedPlanAndRecordsAMoveOntoFree`, `TestABlueprintSyncOntoFreeRecordsTheMove`, `TestPGEveryReleaseRowRecordsItsPlan`, `TestPGOutOfMemoryEventsCarryTheirRecordedLimit`, `TestAnOOMEventKeepsTheLimitOfTheReleaseThatRan`; each fails with its fix reverted (the requested-release test pins w22/m787's existing record for the rollback case).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-09, round 16: compute-plan changes), filed by `/pmx them to w5`; read at `origin/main@e4f90afd1d` and re-checked at `b4c45f341d`. Item 3. Absorbs [w34-routine/391](../../../w34-routine/done/391.md) (reshaped: a rollback runs the saved plan, and the note's reproduction is a race between the rollback and a later save), [w34-routine/392](../../../w34-routine/done/392.md) and [w34-routine/399](../../../w34-routine/done/399.md), moved to `w34-routine/done/` as source evidence; not fixed by the move.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). [render.com/docs/compute-plans](https://render.com/docs/compute-plans): "The Update service endpoint does _not_ trigger a new deploy" and "your service's compute plan does not change until the first successful deploy _after_ you update it". bex saves a plan change for the next deploy since w6/m609 and reads the running plan with `App.RunningTier()` (`lego/types/v1alpha1/app_types.go`); billing and Free hours (w6/m609), edge caching (w2/m770) and scaling (w6/m795) follow it, and disks are w35/m825 (parked). The operator is already right: its reconcile substitutes the running release's spec in memory (`withPendingReleaseView`, `lego/operator/internal/controller/app_controller.go`). [render.com/docs/free](https://render.com/docs/free): Free web services roll back "only to the two most recent previous deploys".
- **Expected outcome:** each deploy's limits, notice and event history match the plan that release ran.
- **Why now:** same root cause as m928 and m929, and 391's suggested fix would not close the race it reproduces.
- **Recommendation recorded in place of an open decision (not a user decision):** the rollback limit applies while either plan is Free, w6/m795's convention; Render's refusal under a pending plan change is not captured (the `w10/blocked/002` gate), so ADR018 records it as unverified.
- **Render parity:** included (t004): REST, GraphQL, MCP and the dashboard's Deploys tab, Confirm Rollback page and deploy notice.
