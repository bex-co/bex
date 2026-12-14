# w37 · m977 — Suspend and resume keep Render's set-of-holds contract when calls interleave

**Worker:** worker37 **Goal:** However suspend, resume, deploys and billing holds interleave, a paid service serves again only once its resume deploy is live; each hold lifts only then and is recorded once with its own actor; and a billing hold stops a resume's rollout. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A resume while another deploy is open waits for a deploy to go live](done/t001.md) — **DONE** | 45m | — |
| t002 | [A resume lifts crash-loop and billing holds when its deploy goes live, not when it opens](done/t002.md) — **DONE** | 45m | — |
| t003 | [A crash loop's lift is recorded as the platform's, and a running service's resume is a no-op on every surface](done/t003.md) — **DONE** | 40m | — |
| t004 | [A billing hold stacked on a resuming service stops the resume's rollout](done/t004.md) — **DONE** | 35m | — |
| t005 | [Live check on dev-37](done/t005.md) — **DONE** | 30m | t001, t002, t003, t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 15m | t008 |

## Definition of done

1. On `dev-37`, for a paid web service, (a) Suspend while a deploy is in flight, then Resume, and (b) Resume, Suspend, Resume: in both, the service stays suspended until a resume deploy is live, through REST, GraphQL and MCP.
2. A crash-looped service whose user resumes it keeps `stuck_crashlooping` in `suspenders` if the resume deploy fails or is canceled. When the deploy goes live, the feed shows one `suspender_removed` with actor `stuck_crashlooping` and one with actor `user`.
3. A billing hold that lands while a resume deploy rolls ends that rollout: no resume build or instance runs while the workspace is held, the user's hold remains, and the feed says so.
4. Resuming a running service is a no-op on REST, GraphQL, MCP and the dashboard, before any billing refusal.
5. `go test ./...` passes in `lego/backend`, and the Suspend / Resume row of `docs/ADR018/services-lifecycle.md` records the four cases.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w37` (round 2: the deploy lifecycle), 2026-12-10, item 1, verified against `origin/main@06b29c92cb` the same day. Absorbs w34-routine/486, 487, 495 and 503, each carrying a 2026-12-10 scope note. Note 503 is narrowed to the rollout half: the live settle already keeps a service down when a billing hold arrived while it rolled (`lego/backend/internal/store/reconciler.go:756-759`, w5/m776), so its "silently lifting the user's hold" half is not a defect. [w5/203](../../../w5/done/203.md) and [w5/206](../../../w5/done/206.md) checked this area and left 487 and 495 filed.
- **Verified in code:** `deploys.Service.ResumeDeploy` returns no deploy when any other deploy is open (`lego/backend/internal/deploys/service.go:838-842`). `apps.Service.resume` then unsuspends at once (`apps/service.go:7395-7421`). `dropPlatformMarks` (`:7365`) runs in the callback that opens the resume deploy (`:7400-7403`), so a resume deploy that fails has already erased crash-loop and billing holds. `resumeService` (`:7211`) never calls `recordPlatformSuspenders` (`apps/free_hours.go:194`), which only `crash_loop.go:180` and `free_hours.go:167,187` call. GraphQL and dashboard resumes reach `resumeLifts` before the not-suspended check (`apps/service.go:7243-7251`). The billing enforcer stacks its hold (`billing/enforcement.go:194`, and `apps/free_hours.go:155`) without dropping `AnnotationResumeReleaseGeneration`, which the user's suspend drops (`apps/service.go:7167`).
- **Render:** The Suspend / Resume row of [ADR018](../../../../docs/ADR018/services-lifecycle.md), from [w5/m773](../../../w5/done/m773/README.md) and [w5/m776](../../../w5/done/m776/README.md), read from Render's API source (`render-oss/render-mcp-server@e293e857`, #291): a suspension is a set of holds (`billing`, `user`, `stuck_crashlooping`). A resume comes back through a new deploy, and the service serves only once that deploy is live. The platform lifting its own hold leaves the user's in place, and the reverse. Platform lifts are recorded as facts whose actor is the platform's.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the ADR018 Suspend / Resume row; [ADR096](../../../../docs/ADR096-crashloop-suspension.md) (crash-loop suspension); billing enforcement ([ADR030](../../../../docs/ADR030-pricing.md)).
- **Expected outcome:** A paid service never comes back without a deploy. A failed resume never erases a crash-loop or billing hold. A held workspace runs no resume builds. The feed names the platform for the platform's lifts.
- **Why now:** These four regressions come from w5/m773–m777, shipped 2026-12-04 and 05, and sit in w34-routine unowned. A paid service can serve its last release without the deploy Render requires, and holds can vanish for good, so an overdue workspace runs instances.
- **Render parity:** Included: REST, GraphQL and MCP suspend and resume, the events feed and webhooks, and the dashboard's row menus.

## Outcome

- **2026-12-11, `3bef556013`:** a Resume past a deploy in flight that is not its own opens its own `service_resumed` deploy, so the service stays suspended until a resume deploy is live after a Suspend during a deploy and after Resume, Suspend, Resume (`deploys.Service.ResumeDeploy`). The platform's holds a resume lifts stay on the App, recorded in `app.bex.co/resume-lifts`, and the live settle lifts them with the user's and logs each as the platform's `suspender_removed`; a failed, canceled or replaced resume leaves them (`store.Reconciler.settleResume`). A resume that lifts them at once logs them too, and resuming a running service is a no-op on every surface before the billing gate (`apps.Service.resumeService`). Any hold placed while a resume rolls ends it (`App.HoldSuspension`), and the dunning enforcer and the allowance sweepers log the user's hold back. Tests: `TestAResumeOpensAServiceResumedDeployE2E` (REST, GraphQL and MCP over real Postgres), `TestResumeOpensItsOwnDeployBesideAnotherInFlight`, `TestTwoResumesRacingLeaveOneRolling`, `TestAResumeLiftsThePlatformsHoldsOnlyOnceLive`, `TestAResumeRecordsTheCrashLoopsLiftAsThePlatforms`, `TestAResumeOfARunningServiceIsANoOpBeforeTheBillingGate`, `TestABillingHoldEndsAResumeInFlight`, `TestEnforceEndsAResumeInFlight`, `TestAHoldEndsAResumeInFlight`. Definition of done item 5 holds: `go test ./...` passes in `lego/backend`, and the ADR018 Suspend / Resume row records the four cases. Follow-ups: [w37/027](../027.md), [w37/028](../../blocked/028.md).
- **Left:** t005's live check (definition of done items 1–4). `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and this host has no kind, kubectl or helm. The check runs on production as the QA user once its pin carries `3bef556013` (t005), then t009 closes out and closes w34-routine/486, 487, 495 and 503.

## Unblock (2026-12-11, verified finding)

- **Affected:** t005, t009. **Source:** verified evidence, `/loopx w37` worker.
- **Finding:** the gate cleared by itself. The newest pin on `origin/main`, `d78ccf58f0d6` (`f9e7562b1b`), carries `3bef556013` (`git merge-base --is-ancestor 3bef556013 d78ccf58f0d6` succeeds), and both of production's `bex-api` pods run that pin's image digest (`bex-operator@sha256:adc568b5a07e…`).
- **Next:** t005's live check on production as the QA user in `bex-canary`, then t009 closes out and closes w34-routine/486, 487, 495 and 503. Nothing is needed from the user.

## Production check (2026-12-11, t005, pin `d78ccf58f0d6`)

Both `bex-api` replicas ran `bex-operator@sha256:adc568b5a07e…`, the pin's image. Walked 15:11–15:23 UTC as the QA user (`scripts/qa-login.sh`) in `bex-canary`, with a run-minted key (`scripts/qa-mcp.py`) for REST, GraphQL and MCP and the QA session for the dashboard's GraphQL call, on a web service created for it over REST (disposable): `qa-20261211-m977-web` (`srv-dce15df5dvns739btrcg`, Starter, image `busybox:1.37`, whose Docker command sleeps 30 s before `httpd` serves `m977` on `$PORT`, so each deploy rolls for about 40 s). The service and its deploys were read every 3 s with its URL.

| Case (DoD) | Surface | What happened | Verdict |
| --- | --- | --- | --- |
| Suspend during a deploy, then Resume (1a) | REST | A deploy (`…c6gnn0`, `api`) was `update_in_progress` at 15:12:52. Suspend (202) then Resume (202) at 15:12:55 opened `dep-dce15tv5dvns739btrg0` (`service_resumed`) and canceled the one in flight. The service read `suspended`, `["user"]`, and the URL answered the suspended page until the resume deploy was live at 15:13:37, then `not_suspended` and `200 m977` | holds |
| Resume, Suspend, Resume (1b) | REST | Resume at 15:13:56 opened `…c6gnpg`; Suspend while it rolled canceled it; Resume at 15:14:06 opened `dep-dce16fibuk7s73c6gnqg` (`service_resumed`). Suspended with `["user"]` until it was live at 15:14:48 | holds |
| 1a | GraphQL | `suspendService` during `…c6gnrg`, then `resumeService` answered `suspended`, `["user"]`, `latestDeployId` `dep-dce170ibuk7s73c6gnt0` (`service_resumed`); the one in flight canceled; suspended until live at 15:15:56 | holds |
| 1b | GraphQL | `resumeService` opened `…c6gnug`; `suspendService` canceled it; `resumeService` answered `suspended` with `dep-dce17h2buk7s73c6go00`, live at 15:17:03, and only then `not_suspended` | holds |
| 1a | MCP | `suspend_service` during `…9btrn0` answered `suspended` and canceled it; `resume_service` answered `resume_started` and opened `dep-dce180f5dvns739btrog`; suspended until live at 15:18:09 | holds |
| 1b | MCP | `resume_service` opened `…9btrq0`; `suspend_service` canceled it; `resume_service` opened `dep-dce18hv5dvns739btrr0`, live at 15:19:13, suspended until then | holds |
| Running service (4) | REST, GraphQL (key), GraphQL (the dashboard's session), MCP | REST 400 `bad_request` "service srv-… is not suspended, so there is nothing to resume"; GraphQL `resumeService` answered the service `not_suspended`, `[]`, `latestDeployId: null` on both credentials; MCP `not_suspended`, "nothing was changed". The deploy list stayed at 13, and the feed and the audit log gained nothing | holds |
| Crash loop, canceled resume (2) | REST | After a REST Suspend, `app.bex.co/crashloop-suspended` was set on the App with the production kubeconfig (no API places it), so the service read `["user", "stuck_crashlooping"]` on REST, GraphQL and MCP. REST Resume at 15:20:37 opened `dep-dce19hn5dvns739btrsg` with `app.bex.co/resume-lifts: app.bex.co/crashloop-suspended` on the App and the crash loop's mark still in place; REST cancel at 15:20:48. The App kept both holds, the service still read `["user", "stuck_crashlooping"]`, and the feed logged the user's `suspender_added` back at 15:20:49 and no `stuck_crashlooping` fact | holds |
| Crash loop, resume live (2) | GraphQL | `resumeService` at 15:21:28 opened `dep-dce19uabuk7s73c6go2g`; the service read `["user", "stuck_crashlooping"]` until it was live at 15:22:12, then `not_suspended`, `[]`, with no suspension mark left on the App. The feed: `suspender_removed` actor `user` (with `resumedByUser`) at 15:21:29, `service_resumed` at 15:22:10, `suspender_removed` actor `stuck_crashlooping` at 15:22:12 | holds |

- **Definition of done item 3** needs a real billing hold landing while a resume rolls. Production places one only through dunning on an overdue invoice or a spent allowance's sweeper, and `bex-canary` is neither overdue nor past an allowance. A mark set by hand would not run `App.HoldSuspension`, the code under test, so the item rests on `TestABillingHoldEndsAResumeInFlight`, `TestEnforceEndsAResumeInFlight` and `TestAHoldEndsAResumeInFlight`, which pass on `main` at `54d136b86f`, as do the item 1, 2 and 4 tests the Outcome names. Item 4's "before any billing refusal" rests the same way on `TestAResumeOfARunningServiceIsANoOpBeforeTheBillingGate`.
- **Seen in passing:** a Suspend while a resume deploy rolls answers REST 202 and MCP `suspended`, not the already-suspended answer, since it ends that rollout. GraphQL `suspendService` answers `latestDeployId: null`. Right after a Suspend, the URL answered Traefik's `503 no available server` for a second or two before the suspended page, the no-endpoint answer w8-routine/282 covers. None of these is in this milestone's definition of done.

**Cleanup:** the service was deleted (`DELETE` 204, by-id `GET` 404), and by 15:24:24 the cluster held no App, Deployment, Pod or Service of it. The run's key was revoked, the QA session logged out (its cookie then answered 401), and the jar, the state file and the kubeconfig were deleted.
