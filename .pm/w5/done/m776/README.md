# w5 · m776 — Suspenders work as a set, and REST suspend and resume answer as Render's API does

**Worker:** worker5 **Goal:** a service's suspension is held by a set of suspenders that `suspenders` lists in full on REST, GraphQL and MCP; a user's hold survives the platform lifting its own; REST suspend answers 200 when `user` already holds it and 202 otherwise; REST resume answers 400 unless `user` is a suspender, and with `user` plus `billing` accepts the call while the service stays suspended, as Render's API does. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Store a user's suspension apart from the platform's holds, migrating today's suspensions — **DONE** | 1h | — |
| [t002](done/t002.md) | `suspenders` lists every holder on REST, GraphQL and MCP — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Suspend adds `user` beside a platform hold and answers 200 when `user` already holds it — **DONE** | 1h | t002 |
| [t004](done/t004.md) | REST resume answers 400 unless `user` holds a suspension, and leaves `billing` in place — **DONE** | 1h | t003 |
| [t005](done/t005.md) | The dashboard's banner and bulk actions read the whole set — **DONE** | 45m | t004 |
| [t006](done/t006.md) | One `suspender_added` / `suspender_removed` event per holder that changes, none for a call that changes nothing — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Production check — **DONE** | 30m | t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008, t009 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t010 |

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
- **Why now:** #291 made Render's API semantics public on 2026-12-03; `w5/m774`'s MCP refusals read the same set; [w34-routine/075](../../../w34-routine/done/075.md) (duplicate events) is the same code path.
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
- **Parity (t008):** [ADR018's Suspend / Resume row](../../../../docs/ADR018/services-lifecycle.md) and [ADR007](../../../../docs/ADR007-restart-suspend-and-resume.md) record it, citing #291 and this milestone. Its "bulk Resume offers every suspended row" divergence is gone. Left as a follow-up: the services list's row menu still offers Resume on a service only the platform holds, where Render's disables it ([206](../206.md)).
- **Simplify (t009):** the three platform-fact writers share `store.RecordPlatformSuspenders`, and `AppView.Suspenders` reads `App.UserSuspended` without a second fallback.
- **Tests (t010):** `suspension_holds_test.go` (REST codes, GraphQL crash-loop resume, a user's hold surviving the month's turn, an upgrade and a card, one event per holder change), `TestRecoveryLeavesTheUsersSuspension` (billing), `TestAResumeDeployGoingLiveLiftsOnlyTheUsersHold` (store), `TestPlatformSuspenderFactsAreTheDiff`, `TestAppSuspendersAndTheDeploysLift` (core), `TestAppSuspensionHolds` (types), the deploy lift's fact and the bulk toolbar's platform-held rows. The apps and billing ones fail with `LiftSuspension` or the REST rules reverted.
- **bex's choices:** REST resume keeps the dunning gate (an overdue invoice refuses with `BILLING_ENFORCED`), and a resume past it lifts a stale enforcement mark. A user's suspend during a resume's rolling deploy ends that deploy. Spent Free hours now also hold a Free service its user had suspended, which narrows [w34-routine/366](../../../w34-routine/done/366.md) but leaves its live-meter check open.

## Production check (2026-12-05, t007, pin `5d12d65a8c7e`)

Pin `5d12d65a8c7e` (`85273133c8`, carries `155de076c1`): `bex-api` and `bex-controller-manager` ran `bex-operator@sha256:fa40ea003c1e…`, the dashboard `bex-dashboard@sha256:365770d5a777…`. Walked 11:34–11:37 UTC as the QA user (`scripts/qa-login.sh`) in `bex-canary`, with a run-minted key (`scripts/qa-mcp.py`) for REST and MCP and the QA session for GraphQL and the dashboard, on a Free web service created for it over REST (disposable): `qa-20261205-m776-web` (`srv-dc9vddlhb6ps73c5a7u0`, image `busybox:1.37` serving `httpd` on `$PORT`), live at 11:34:45. No API adds a platform hold, so the crash loop's and the spent Free hours' holds were placed by setting their marks on the App with the production kubeconfig, over a REST suspend that had already set `spec.suspended` and the store row, which is the state each producer writes.

| Case | Call | Answer | Then | Verdict |
| --- | --- | --- | --- | --- |
| Running | REST `POST …/resume` | 400 `bad_request`, "service srv-… is not suspended, so there is nothing to resume" | running | Render's 400 |
| User suspends | REST `POST …/suspend`, then again | 202, then 200 | `suspenders: ["user"]` | Render's 202, then 200 |
| User's suspension | REST `POST …/resume` | 202 | running, `[]`, no new deploy (a Free web service) | Render's 202 |
| Crash loop alone | REST `POST …/resume` | 400 `bad_request`, "… suspended, but not by a user (suspenders: stuck_crashlooping) …", `params.suspenders: ["stuck_crashlooping"]` | still suspended | Render's 400 |
| Crash loop alone | GraphQL `resumeService` (the dashboard's path) | the service, `not_suspended`, `[]` | running | resumes, as Render's dashboard |
| User and billing | REST `POST …/suspend` | 200 (a user already held it) | `["billing","user"]` | Render's 200 |
| User and billing | REST `POST …/resume` | 202 | still suspended, `suspenders: ["billing"]`, only `app.bex.co/free-hours-suspended` left | Render's 202, held by `billing` |
| Billing alone | REST `POST …/resume`; GraphQL `resumeService` | 400 "… (suspenders: billing) …"; `FREE_INSTANCE_HOURS_EXHAUSTED` with `month: "2026-12"` | still suspended | Render's 400; GraphQL refuses with the reason |
| The month turns | REST suspend (202, `user` beside `billing`), then the Free-hours mark set to `2026-11` | the Free-hours sweeper lifted its hold at 11:36:25 | still suspended, `suspenders: ["user"]` on REST and GraphQL | the user's hold survives the platform's lift |

- **Every surface lists the whole set (DoD 2):** `["stuck_crashlooping"]` and `["billing","user"]` read the same on REST `GET /v1/services/{id}`, GraphQL `service` (with `billingSuspension: "free_tier_usage_exceeded"` for the billing hold) and MCP `get_service`. The dashboard's header for `["billing","user"]` showed "Free usage limit reached" with "Upgrade compute plan", the platform's banner before the owner's as `Lr` orders them. The bulk Resume's choice of rows was not walked in a browser; it rests on the dashboard tests (`targetsFor`, `userSuspended`).
- **Events (DoD 5):** each REST suspend that added `user` logged one `suspender_added` (`actor: "user"`), each REST resume that lifted it one `suspender_removed` (`actor: "user"`), the sweeper's lift one `suspender_removed` with `actor: "billing"`, and the 200 suspend and the 400 resumes logged nothing; `service_suspended` / `service_resumed` appeared only when the state changed. The marks set by hand logged no fact, as expected with no producer behind them. The GraphQL resume of the service only a crash loop held logged one `suspender_removed` with `actor: "user"` and no `stuck_crashlooping` fact. That is [w34-routine/495](../../../w34-routine/done/495.md)'s open finding (a resume that lifts a platform hold records it as the user's), seen here on production; it stays filed there.
- **CI (DoD 6):** the run on `5d12d65a8c` (`47509633786` and its siblings), which carries `155de076c1`, passed `test (backend)`, `test (operator)`, `test-dashboard` and `go lint`.

**Cleanup:** the service was deleted (`DELETE` 204, by-id `GET` 404, no App, Deployment, Pod or Service left in the namespace), both run-minted keys were revoked (the first was minted for the wrong workspace and revoked unused), the QA session logged out, and the state file, jar and kubeconfig were deleted.

## Decisions

- **2026-12-05, `/loopx w5` (verified evidence, no user decision):** the gate, pin must carry `155de076c1`, holds. The newest pin on `origin/main` is `85273133c8` `chore(deploy): pin platform images to 5d12d65a8c7e`, `git merge-base --is-ancestor 155de076c1 5d12d65a8c7e` exits 0, and production's `bex-api` and `bex-controller-manager` run that pin's `bex-operator@sha256:fa40ea003c1e…`. Affects t007 and t011. Next: t007 walks REST on production on a disposable service in a bex fixture workspace (suspend 202 then 200; resume 400 for a running service and for one only a crash loop holds, 202 for a user's suspension, 202 for a user's plus a billing hold with the service still suspended and `suspenders: ["billing"]`), placing a platform hold by setting its mark on the App with the production kubeconfig, as no API adds one; t011 closes the milestone if the definition of done holds. No gate remains.
- **2026-12-05, `/loopx w5`, closed:** t007's production check held on pin `5d12d65a8c7e` (§ Production check): REST suspend answered 202 then 200, resume 400 for a running service and for one only a crash loop held, 202 for a user's suspension, and 202 for a user's beside a billing hold, leaving the service suspended with `suspenders: ["billing"]`; the Free-hours sweeper lifting its hold at a month's turn left a user's in place; GraphQL resumed the crash-looped service and refused while spent Free hours held it; REST, GraphQL and MCP listed the same set. ADR018's Suspend / Resume row records the check. A resume that lifts a platform hold logs it as the user's `suspender_removed`, w34-routine/495's open finding, confirmed here and left there. t011 moved the milestone to `done/`.
