# w5 · m930 — A deploy is judged on, and records, the plan it runs: the Free rollback limit, the move-to-Free notice and OOM limits

**Worker:** worker5 **Goal:** a deploy's Free-plan limits, its "Updated to a free compute plan" notice and its OOM events all match the plan that release actually ran, whatever was saved before or after it. **Status:** done (t001–t006 shipped in `ab95ee6072`; t007 checked it on production pin `6cd8f5d7e37c`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Free's two-deploy rollback limit applies while either plan is Free, and a save after a rollback opens cannot change its plan — **DONE** | 1h | — |
| [t002](done/t002.md) | The "Updated to a free compute plan" notice compares the running plan with the deploy's plan, on every path that opens a deploy — **DONE** | 1h15m | — |
| [t003](done/t003.md) | OOM events report the memory limit of the release that ran — **DONE** | 1h | — |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004, t005 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t006 |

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

## Production check (2026-12-11, t007, pin `6cd8f5d7e37c`)

Pin `6cd8f5d7e37c` (`643fd902c8`, carries `ab95ee6072`): both `bex-api` replicas ran `bex-operator@sha256:bfe2c98ae684…`. Walked 01:38–01:43 UTC as the QA user (`scripts/qa-login.sh`) in `bex-canary`, with a run-minted key (`scripts/qa-mcp.py`), on a Free web service created for it over REST (disposable): `qa-20261211-m930-web` (`srv-dcdl86lurgus73e3jj60`, image `python:3.12-alpine` running `python -m http.server 10000`).

- **Setup:** four REST deploys went live one after another on Free: D1, the create (`dep-dcdl86lurgus73e3jj6g`, 01:39:04), D2 (`dep-dcdl8h5urgus73e3jj7g`), D3 (`dep-dcdl8pma754s73a6lf10`) and D4 (`dep-dcdl8v5urgus73e3jjdg`, 01:40:35). With Free saved and running, GraphQL `deploys` read `buildAvailable` true for D3 and D2 and false for D1, the third previous deploy.

| Case | Call | Answer | Then |
| --- | --- | --- | --- |
| Startup out of memory (D5) | REST Update Service saved the Docker Command `python -c "a=bytearray(900*1024*1024)"` (no deploy opened), then REST `POST …/deploys`, 01:41:01 | `dep-dcdl9bdurgus73e3jjh0` `update_failed` at 01:41:57, "the instance ran out of memory during startup (512Mi limit on its compute plan; exit code 137) …" | D4 still live |
| The event, Free saved | REST `GET …/events`, GraphQL `serviceEvents`, MCP `list_events` | `deploy_ended` `evt-2cmoho7nj18ls9rpt1up`: `reason.failure.oomKilled.memoryLimit` `"512Mi"` on all three | — |
| Save Starter | REST `PATCH`, `serviceDetails.plan: starter`, 01:42:27 | 200, no deploy opened | App `spec.tier: starter`, `status.servedTier: free` |
| Roll back to D1 | REST `POST …/rollback` | 409 `conflict`, "a Free web service can roll back only to its two most recent previous deploys, and deploy \"dep-dcdl86lurgus73e3jj6g\" is older. Deploy the saved starter plan to roll back further, or deploy its image again" | — |
| Roll back to D1 | GraphQL `rollbackService` | `null` with the same conflict | — |
| Roll back to D1 | MCP `rollback_deploy` | `isError`, the same sentence | no deploy row from the three; D5 stays the newest |
| The reads | GraphQL `deploys`, `deploy(deployId: D1)`, `deployActions` | `buildAvailable` false for D1 on both, true for D2 and D3; `rollback` `allowed` (to the two recent) | — |
| Save Standard | REST `PATCH`, `plan: standard`, 01:43:06 | 200, no deploy opened | `spec.tier: standard`, `servedTier: free` |
| The event, Standard saved | REST list and `GET /v1/events/<id>`, GraphQL `serviceEvents`, MCP `list_events` and `get_service_event` | `"512Mi"` on each; Standard's limit, which the saved-plan read gave before `ab95ee6072`, is `2Gi` | — |

- **DoD 2's never-paid case (w34-routine/392's own check), 01:44–02:04 UTC:** on a second Free web service created for it (disposable), `qa-20261211-m930-tx` (`srv-dcdlb65urgus73e3jkag`, the same image and command, live 01:45:25), MCP `update_service` saved Starter and opened no deploy, and GraphQL `updateServicePlan(plan: "free")` opened `dep-dcdlbfma754s73a6lg1g` (`settings_change`) with `isTransitionToFreeTier: false`. That deploy then stayed `created` for 18 minutes and ended `canceled`, and a manual deploy requested at 01:51 waited behind it until 02:04: its release equals the one serving, so the operator adopts nothing ([w5/215](../../blocked/215.md), not caused by `ab95ee6072`, which changes only what the deploy row records).
- **What it does not show:** DoD 4 scopes the production check to the rollback and out-of-memory cases on a Free-running service. DoD 1's reverse case (a paid service with Free saved), DoD 2's notice on the paid-to-Free paths and the deployed-Standard half of DoD 3 rest on the regression tests under Implementation.
- **Cleanup:** both services were deleted (`DELETE` 204, by-id `GET` 404), the run-minted keys were revoked, the QA sessions logged out, and the state files and kubeconfig were deleted.

## Decisions

- **2026-12-11, `/loopx w5` (`/pm unblock`, verified evidence, no user decision):** the gate, pin must carry `ab95ee6072`, holds. The newest pin on `origin/main` is `643fd902c8` `chore(deploy): pin platform images to 6cd8f5d7e37c`, `git merge-base --is-ancestor ab95ee6072 6cd8f5d7e37c` exits 0, and both production `bex-api` replicas run that pin's `bex-operator@sha256:bfe2c98ae684…`. Affects t007. Next: DoD 4's check in `bex-canary` on a disposable Free web service, then close w34-routine/391, 392 and 399 and the milestone. No gate remains.
- **2026-12-11, `/loopx w5`, closed:** DoD 4's check held on pin `6cd8f5d7e37c` (§ Production check); ADR018 § Deploys: Rollback and § Services & lifecycle: Service events record it, and w34-routine/391, 392 and 399 record the close. t007 moved the milestone to `done/`.
