# w37 · m977 — Suspend and resume keep Render's set-of-holds contract when calls interleave

**Worker:** worker37 **Goal:** However suspend, resume, deploys and billing holds interleave, a paid service serves again only once its resume deploy is live; each hold lifts only then and is recorded once with its own actor; and a billing hold stops a resume's rollout. **Status:** blocked (t001–t004 and t006–t008 done; t005 waits for production)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [A resume while another deploy is open waits for a deploy to go live](done/t001.md) — **DONE** | 45m | — |
| t002 | [A resume lifts crash-loop and billing holds when its deploy goes live, not when it opens](done/t002.md) — **DONE** | 45m | — |
| t003 | [A crash loop's lift is recorded as the platform's, and a running service's resume is a no-op on every surface](done/t003.md) — **DONE** | 40m | — |
| t004 | [A billing hold stacked on a resuming service stops the resume's rollout](done/t004.md) — **DONE** | 35m | — |
| t005 | [Live check on dev-37](t005.md) | 30m | t001, t002, t003, t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 30m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 20m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](t009.md) | 15m | t008 |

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

- **2026-12-11, `3bef556013`:** a Resume past a deploy in flight that is not its own opens its own `service_resumed` deploy, so the service stays suspended until a resume deploy is live after a Suspend during a deploy and after Resume, Suspend, Resume (`deploys.Service.ResumeDeploy`). The platform's holds a resume lifts stay on the App, recorded in `app.bex.co/resume-lifts`, and the live settle lifts them with the user's and logs each as the platform's `suspender_removed`; a failed, canceled or replaced resume leaves them (`store.Reconciler.settleResume`). A resume that lifts them at once logs them too, and resuming a running service is a no-op on every surface before the billing gate (`apps.Service.resumeService`). Any hold placed while a resume rolls ends it (`App.HoldSuspension`), and the dunning enforcer and the allowance sweepers log the user's hold back. Tests: `TestAResumeOpensAServiceResumedDeployE2E` (REST, GraphQL and MCP over real Postgres), `TestResumeOpensItsOwnDeployBesideAnotherInFlight`, `TestTwoResumesRacingLeaveOneRolling`, `TestAResumeLiftsThePlatformsHoldsOnlyOnceLive`, `TestAResumeRecordsTheCrashLoopsLiftAsThePlatforms`, `TestAResumeOfARunningServiceIsANoOpBeforeTheBillingGate`, `TestABillingHoldEndsAResumeInFlight`, `TestEnforceEndsAResumeInFlight`, `TestAHoldEndsAResumeInFlight`. Definition of done item 5 holds: `go test ./...` passes in `lego/backend`, and the ADR018 Suspend / Resume row records the four cases. Follow-ups: [w37/027](../../027.md), [w37/028](../../028.md).
- **Left:** t005's live check (definition of done items 1–4). `dev-37` cannot exist: `scripts/dev-env.sh` takes 1 to 10, and this host has no kind, kubectl or helm. The check runs on production as the QA user once its pin carries `3bef556013` (t005), then t009 closes out and closes w34-routine/486, 487, 495 and 503.
