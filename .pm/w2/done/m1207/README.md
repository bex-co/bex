# w2 · m1207 — A push payload up to GitHub's 25 MB deploys

**Worker:** worker2 **Goal:** every push GitHub can send reaches bex's deploy decision, without letting an unauthenticated caller exhaust bex-api's memory. **Status:** done (2026-12-26: the production walk passed on pin `86912a58e32f`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Large webhook bodies share one memory budget, before and after the signature](done/t001.md) — **DONE** | 20m | — |
| t002 | [The git webhook takes 25 MiB and answers 413 past it](done/t002.md) — **DONE** | 10m | t001 |
| t003 | [A failed push of any size GitHub sends can be redelivered](done/t003.md) — **DONE** | 10m | — |
| t004 | [The redelivery pass counts App deliveries bex answered 4xx, and an alert names them](done/t004.md) — **DONE** | 15m | — |
| t005 | [The security and webhook records state the new cap](done/t005.md) — **DONE** | 5m | t002, t003, t004 |
| t006 | [Render parity](done/t006.md) — **DONE** | 10m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 10m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 15m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~1h45m**. `est` is a `/loopx` worker's own execution time, with focused test runs. It leaves out CI, the production pin and the waits for them.

## Definition of done

1. Correctly signed pushes of 1 MiB + 1 byte, 2 MiB + 1 byte and about 25 MB each deploy once, through the server's own wrappers (tests).
2. A body over the cap is answered 413, never a false 401 (test).
3. Eight concurrent unsigned 25 MB bodies stay inside the budget, those refused for want of room are answered 503, and small signed pushes sent meanwhile are still answered 202 (test).
4. The inbox worker holds no more large bodies at once than the same budget allows (test).
5. A push over 4 MiB that was answered 503 is redelivered. One whose payload cannot be read is given up on and counted, not retried without end (tests).
6. An App delivery answered 4xx raises the new counter and its alert (rule test), and the runbook says what to do.
7. On production, a push over 2 MiB of payload to a bex-owned fixture repository deploys.
8. ADR028 and ADR026 § 7c state the new cap; `go test ./...` in `lego/backend` and `bash scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w2` (2026-12-24), item 3. Verified against Render and bex by an independent agent on 2026-12-25 and filed by `/pm to w2`.
- **Render, documented:** [deploys](https://render.com/docs/deploys): "Whenever you push or merge a change to that branch, by default Render automatically rebuilds and redeploys your service"; [GitHub](https://render.com/docs/github): "every push to its linked branch". Neither names a size limit; that is the whole basis.
- **GitHub, documented:** "[Payloads are capped at 25 MB](https://docs.github.com/en/webhooks/webhook-events-and-payloads)"; larger ones are not delivered. An answer that takes over 10 seconds [counts as a failure](https://docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); the Git connections row of [ADR018 deployment sources](../../../../docs/ADR018/deployment-sources-iac.md).
- **Expected outcome:** merging a long-lived branch or syncing a fork deploys, as any other push does.
- **Why now:** the loss is permanent. bex cuts the body at 1 MiB, the signature no longer matches, and an answer of 4xx is never redelivered (w37/m1141's definition of done), so the push is lost until the next one.
- **How often:** rarely. A commit is about 0.8 to 2 KB of payload, so 1 MiB takes roughly 510 to 1,300 commits, or about five commits of 3,000 files.
- **Reproduced on 2026-12-25** at `d0e1caa77c`: 1 MiB + 1 byte to 2 MiB answers `401 invalid or missing signature`; over 2 MiB the outer limit already answers 413.
- **Render parity task included** (t006): tenant-facing behaviour, with no new field.
- **Not here:** storing less than the whole body in the delivery inbox. A processed row is deleted, a failed one is kept for 7 days, and the worker needs the exact bytes for its replay digest.

## Progress (2026-12-25)

- **Shipped:** w2/m1207/t001 to w2/m1207/t008. `POST /v1/webhooks/git` reads a body whole up to 25 MiB (`apps.MaxWebhookBody`) and answers 413 past it, before the signature check, with no route-level 2 MiB cap. Bodies over 1 MiB take their bytes from one 64 MiB budget per bex-api before their buffer is allocated and are answered 503 when it has no room; the inbox worker loads a stored body over 1 MiB only once the same budget has room. The redelivery pass reads a failed push's fields from GitHub's answer as a stream, gives up on an unreadable payload after three passes, and counts each App delivery bex answered 4xx once (`bex_api_git_webhook_rejected_deliveries_total{status}`, alert `GitWebhookDeliveryRejected`, runbook `docs/runbooks/git-webhook-rejected-deliveries.md`).
- **Tests per definition-of-done line:**
  1. `TestGitWebhookTakesEveryPayloadGitHubSends` (`internal/api`, through the route's limiter): 1 MiB + 1, 2 MiB + 1 and 25,000,000 bytes each redeploy the service once with the pushed commit.
  2. `TestWebhookBodyOverTheCapIs413` (declared and undeclared) and the 25 MiB + 1 case of `TestGitWebhookTakesEveryPayloadGitHubSends`.
  3. `TestWebhookLargeBodiesShareTheBudget`: of eight unsigned 25 MB bodies, two are read and six answered 503 at once, three small signed pushes are answered 202 meanwhile, and the budget is whole afterwards; `TestWebhookBodyBudgetIsGivenBack` and `TestWebhookSlowSenderReleasesTheBudgetAtTheReadDeadline` for success, refusals, a dropped sender and a stalled one.
  4. `TestInboxHoldsLargeBodiesToTheBudget` (four stored 3 MiB bodies under a 7 MiB budget: two at a time, each deploys), `TestInboxRetriesALargeBodyWithNoRoom` and `TestPGGitWebhookDeliveryLeavesALargeBodyInTheStore`.
  5. `TestRedeliveryRedeliversALargePush` (5 MiB and 25 MB answered 503, redelivered and deployed), `TestHookDeliveryPushReadsALargePayload` and `TestRedeliveryGivesUpOnAPayloadItCannotRead`.
  6. `TestRedeliveryCountsEachRejectedDeliveryOnce`, `TestRedeliveryTracksARejectedDeliveryThatLaterFailed`, the rule tests in `deploy/gitops/base/rules/git_webhook_redelivery_alerts_test.yml` (fires on one refused delivery, quiet on none) and the runbook.
  7. Met on 2026-12-26 by the production walk in [w2/m1207/t009](done/t009.md).
  8. ADR028 § 3 and ADR026 § 7c state the cap, the budget and the counter; `bash scripts/gitops-validate.sh` passes; the ship gate runs the backend packages the change reaches.
- **Render parity (w2/m1207/t006):** Render's [deploys](https://render.com/docs/deploys) ("Whenever you push or merge a change to that branch, by default Render automatically rebuilds and redeploys your service") and [GitHub](https://render.com/docs/github) ("Render automatically redeploys your service with every push to its linked branch") pages, re-read on 2026-12-25, name no limit on a push's size, commits or files. The one surface is the webhook: a large push opens the same `new_commit` deploy row, with the same commit id and message, as any other, so it reads the same on REST, GraphQL, MCP and the dashboard; no field changed. Inferred, not probed: that Render deploys a push of 1 MiB to 25 MB (a live probe writes to the reference account).

## Parked (2026-12-25, `/loopx w2`): implemented, not landed

- **Where the work is:** stash `loopx/w2/m1207` in `/Volumes/nvme4tbfish/projects/bex2`, rebased on the park commit, one commit's worth: the code, tests, migration 0459, the alert with its rule test and Grafana panel, the runbook, ADR028 § 3, ADR026 § 7c, ADR018 and the filters artifact, and this milestone with w2/m1207/t001 to w2/m1207/t008 moved to `done/` with their records. What it does: `POST /v1/webhooks/git` reads a body up to 25 MiB and answers 413 past it; bodies over 1 MiB share a 64 MiB budget (503 when full), the inbox worker included; the redelivery pass reads a failed push's fields from GitHub's answer as a stream and counts each delivery bex answered 4xx once (`GitWebhookDeliveryRejected`).
- **Checked here:** the `apps`, `github`, `store` and `api` tests it reaches pass; ten fixes, each reverted alone, fail a test; `bash scripts/gitops-validate.sh` and `bash scripts/docs-links-validate.sh` pass. In the ship gate the backend suite, golangci-lint, deadcode, the CLI and the operator tests passed.
- **Why it could not land:** the change reaches the mobile suite (`mobile-test.yml` runs on `lego/backend/internal/store/*.go`), and on this host's Node v22.17.1 `a suspended database's insights say so, and recover once it answers` fails with `executing a cancelled action` on `main`'s mobile code too, three runs of three, while CI's newest Node 22 passes it: [w6/428](../../../w6/done/428.md). The pre-push hook refuses a tree without a passing gate. Earlier the same run found Docker Desktop read-only (`/Volumes/nvme4tbfish` full); that has cleared.
- **Next:** once w6/428 lands or the host runs a newer Node 22, `git stash pop` the stash, commit it as `fix(api): a push payload up to GitHub's 25 MB deploys, under one memory budget for large bodies (w2/m1207)`, run the gate and land it; then park the milestone again on the commit it gets, for w2/m1207/t009's walk on production.

## Unblocked (2026-12-25, `/loopx w2`)

- **Finding (verified evidence):** the gate cleared. w6/428 is done in `0d2611d1c4` ([w6/428](../../../w6/done/428.md)): `mobile/scripts/mock-timers.js` makes the mobile suite hold on this host's Node v22.17.1, the version that failed `a suspended database's insights say so, and recover once it answers` here. `0d2611d1c4` is an ancestor of `main`.
- **Applied:** the stash `loopx/w2/m1207` was popped onto `main` at `c538d26c33`. One conflict, the Git connections row of [ADR018 deployment sources](../../../../docs/ADR018/deployment-sources-iac.md), kept both sides: this milestone's sentence on the 25 MB cap and w41/m14's newer buildpack sentence. Migration 0459 was still free. The `apps`, `github` and `api` webhook tests pass on the merged tree.
- **Landed:** `7686e965f7`, after the ship gate passed on this host: the backend suite, golangci-lint, deadcode, the CLI, operator and mobile suites. A second ADR018 conflict on the rebase, w41/025's git checkout progress in the same row, also kept both sides.
- **Remaining gate:** w2/m1207/t009's walk needs production to carry `7686e965f7`. Then push over 2 MiB of payload to a bex-owned fixture repository, check that it deploys once, and close the milestone.

## Unblock record (2026-12-26, `/pm unblock w2/m1207`, verified evidence)

- **Affected:** t009. **Source:** verified evidence, not a user decision.
- **Gate cleared:** the newest production pin on `origin/main` is `50ad679e85` (`chore(deploy): pin platform images to 86912a58e32f`, 2026-12-26 02:58Z), and `git merge-base --is-ancestor 7686e965f7 86912a58e32f` succeeds. Production serves it: Argo's `bex-platform-prod` reads `Synced`, `Healthy`, its last sync `Succeeded` at 03:00Z, and both `bex-api` pods run `ghcr.io/bex-co/bex-operator@sha256:241f9a95…`, the digest that pin wrote.
- **Fixture:** `bex-canary` still has no Git connection (`GET /v1/git/connections` answered `[]` at 03:40Z), so no push reaches a service there. The walk runs in workspace `bex` (`tea-d98210cbbpdc73dcrkvg`), which holds the bex-co installation `90623475`, on Free services, as w2/m1205/t008 and w2/m1206/t008 did. It costs nothing, so the `bex-canary` limit for paid fixtures does not apply.
- **Next:** t009's walk, then close.

## Closeout (2026-12-26)

Every definition-of-done line holds. Lines 1–6 and 8 were met at ship (tests above, ADR028 § 3 and ADR026 § 7c, `bash scripts/gitops-validate.sh`, and the backend suite in the ship gate). Line 7 is the production walk in [w2/m1207/t009](done/t009.md), on pin `86912a58e32f`: on a Free service in workspace `bex`, a push of 1,000 commits whose payload GitHub sent at 3,583,257 bytes (3.42 MiB, read by a receiver on the same repository) deployed exactly once, `dep-dcnjir007rvc73b53ebg` on the pushed commit `dde4447`, opened at 03:50:04.8, the second GitHub delivered it, and three pushes of 1,711,387 bytes did the same. bex-api answered the git webhook only 202 and 200 since the pin rolled, with no rejected delivery counted. The walk also found that GitHub lists only the newest 1,000 commits of a push, not 2,048, filed as [w2/150](../../150.md). The repository and both services (disposable) were deleted and answer 404.
