# w5 · m776 — Suspenders work as a set, and REST suspend and resume answer as Render's API does

**Worker:** worker5 **Goal:** a service's suspension is held by a set of suspenders that `suspenders` lists in full on REST, GraphQL and MCP; a user's hold survives the platform lifting its own; REST suspend answers 200 when `user` already holds it and 202 otherwise; REST resume answers 400 unless `user` is a suspender, and with `user` plus `billing` accepts the call while the service stays suspended, as Render's API does. **Status:** blocked (pin must carry `155de076c1`, then t007's production check and t011; t001–t006 and t008–t010 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Store a user's suspension apart from the platform's holds, migrating today's suspensions — **DONE** | 1h | — |
| [t002](done/t002.md) | `suspenders` lists every holder on REST, GraphQL and MCP — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Suspend adds `user` beside a platform hold and answers 200 when `user` already holds it — **DONE** | 1h | t002 |
| [t004](done/t004.md) | REST resume answers 400 unless `user` holds a suspension, and leaves `billing` in place — **DONE** | 1h | t003 |
| [t005](done/t005.md) | The dashboard's banner and bulk actions read the whole set — **DONE** | 45m | t004 |
| [t006](done/t006.md) | One `suspender_added` / `suspender_removed` event per holder that changes, none for a call that changes nothing — **DONE** | 30m | t004 |
| [t007](t007.md) | Production check | 30m | t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008, t009 |
| [t011](t011.md) | Closeout | 10m | t010 |

Total: **11 tasks, about 6h30m**.

## Definition of done

1. A user-suspended service that the platform also suspended stays suspended after the platform lifts its hold (month turn, upgrade, payment).
2. `suspenders` lists every holder on REST, GraphQL and MCP.
3. On production REST: suspend 202 then 200; resume of a running service 400; crash-loop-only 400; user 202; user + billing 202 and still suspended.
4. GraphQL and the dashboard still resume a crash-looped service; the banner and bulk actions read the whole set.
5. One event per holder change, none for a no-op.
6. `cd lego/backend && go test ./...`, `make lint` and `dashboard` `yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w5` (2026-12-04, item 4), verified the same day against `render-oss/render-mcp-server@e293e857` (#291, 2026-12-03): its commit message and `resumeBlocked` comment describe Render's REST suspend and resume, as read from Render's API source `f9b84d6ff5` (not observed live). bex: `core.SuspendersFor` (`lego/backend/internal/core/base.go:425`) returns one suspender; `apps/rest.go:1050-1051` always answer 202; `apps/service.go:6541` treats a no-op as 202; `apps/free_hours.go:146` `resumeFromBilling` clears the bool a user's suspension shares.
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a user who suspends a service keeps it suspended until they resume it, whatever the platform does; REST clients written against Render see Render's codes.
- **Why now:** #291 made Render's API semantics public on 2026-12-03; `w5/m774`'s MCP refusals read the same set; [w31/075](../../../w31/075.md) (duplicate events) is the same code path.
- **Recommendations recorded (not user decisions):** the user hold is stored as a marker beside the platform markers with `spec.suspended` as the effective flag; GraphQL and the dashboard keep resuming a crash-looped service because Render's dashboard does (its MCP explanation says the user resumes it there). Keeping REST's crash-loop resume, which bex allows today, would be a divergence needing the user's sign-off in ADR018; these tasks follow Render (ADR008 Render parity first).
- **Render parity:** included (t008): REST, GraphQL, MCP and the dashboard.

## Results

**2026-12-04, shipped in `155de076c1` (t001–t006, t008–t010).**

- **Holds (t001):** the user's hold is `app.bex.co/user-suspended` beside the platform's marks (`app.bex.co/free-hours-suspended`, `app.bex.co/bandwidth-suspended`, `app.bex.co/crashloop-suspended`, `billing.bex.co/enforcement`), and `spec.suspended` stays the one flag the operator reads. `App.HoldSuspension` adds a hold and `App.LiftSuspension` lifts the named ones, clearing `spec.suspended` and the store row only when none is left. No data migration: before this, a platform suspension skipped a suspended service and a user's suspend of a platform-held one changed nothing, so a suspension with no platform mark is the user's and one with a mark is the platform's alone, which is how `App.UserSuspended` reads them. A platform hold added on top of an unmarked user suspension writes the user's mark first. The Free-hours and bandwidth month turn, an upgrade (`SetPlan`), a card, the dunning recovery, a saved paid plan's deploy (`DeployLiftsFreeHoursSuspension` now needs Free hours to be the only hold) and a resume's live deploy (`settleResume`) each lift only their own hold.
- **`suspenders` (t002):** every holder, in Render's enum order (`billing`, `user`, `stuck_crashlooping`), on REST, GraphQL and MCP (`core.SuspendersFor`, `TestSuspendersPresentOnAllThreeSurfaces`).
- **Suspend (t003):** adds the user's hold beside a platform's. REST answers 202 when it adds it and 200 when a user already holds it (`restSuspend`, via a context flag so the audit verb stays `apps.Suspend`); GraphQL and MCP answer the service as before. Render's OpenAPI lists only 202, so the 200 is asserted outside the schema validator.
- **Resume (t004):** REST answers 400 `SERVICE_NOT_SUSPENDED` for a running service and `SERVICE_NOT_SUSPENDED_BY_USER` (with the suspenders) when no user holds it; with `user` plus `billing` it answers 202, lifts the user's hold and any crash loop's, and the service stays suspended with `suspenders: ["billing"]`. GraphQL and the dashboard still resume a crash-looped service and still refuse while spent Free hours or bandwidth hold it.
- **Dashboard (t005):** the bulk Resume offers only rows a user suspended (`targetsFor`, `userSuspended`), as Render's does; the banner already read the whole set in `Lr`'s order, now pinned for `["user","stuck_crashlooping"]` and all three holders.
- **Events (t006):** a platform hold added or lifted is one `suspender_added` / `suspender_removed` fact with the suspender kind as `actor` (`store.PlatformSuspenderFacts`, migration `0366`); the user's stays the `apps.Suspend` / `apps.Resume` audit row; a call that changes nothing, a second allowance on a billing hold included, records nothing. Webhooks keep `service_suspended` / `service_resumed` from the observed state.
- **Parity (t008):** [ADR018's Suspend / Resume row](../../../../docs/ADR018/services-lifecycle.md) and [ADR007](../../../../docs/ADR007-restart-suspend-and-resume.md) record it, citing #291 and this milestone. Its "bulk Resume offers every suspended row" divergence is gone. Left as a follow-up: the services list's row menu still offers Resume on a service only the platform holds, where Render's disables it ([206](../../206.md)).
- **Simplify (t009):** the three platform-fact writers share `store.RecordPlatformSuspenders`, and `AppView.Suspenders` reads `App.UserSuspended` without a second fallback.
- **Tests (t010):** `suspension_holds_test.go` (REST codes, GraphQL crash-loop resume, a user's hold surviving the month's turn, an upgrade and a card, one event per holder change), `TestRecoveryLeavesTheUsersSuspension` (billing), `TestAResumeDeployGoingLiveLiftsOnlyTheUsersHold` (store), `TestPlatformSuspenderFactsAreTheDiff`, `TestAppSuspendersAndTheDeploysLift` (core), `TestAppSuspensionHolds` (types), the deploy lift's fact and the bulk toolbar's platform-held rows. The apps and billing ones fail with `LiftSuspension` or the REST rules reverted.
- **bex's choices:** REST resume keeps the dunning gate (an overdue invoice refuses with `BILLING_ENFORCED`), and a resume past it lifts a stale enforcement mark. A user's suspend during a resume's rolling deploy ends that deploy. Spent Free hours now also hold a Free service its user had suspended, which narrows [w31/366](../../../w31/366.md) but leaves its live-meter check open.
