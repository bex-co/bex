# w37 · m1141 — A push GitHub delivered while bex refused it still deploys: bex redelivers its failed deliveries

**Worker:** worker37 **Goal:** a GitHub delivery bex answered with a server error, or not within 10 s, is sent again once bex can take it, so the push it carried deploys, as every push to an auto-deploy branch does on Render. **Status:** blocked (t001–t004, t006 and t007 done in `f370339b67`, and the retry gap t005's partial read found missing in `ef785d5d71`; t005 waits for the rest of its 24 hours and a pin carrying `ef785d5d71`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A GitHub App deliveries client: list failed deliveries and request a redelivery — **DONE** | 1h | — |
| [t002](done/t002.md) | A redelivery pass every 5 minutes on one replica, bounded and counted — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A redelivered delivery is handled exactly once, including one stored before its 503 — **DONE** | 45m | t002 |
| [t004](done/t004.md) | An alert names a delivery still failed after the pass's attempts — **DONE** | 30m | t002 |
| [t005](t005.md) | Production check: the pass lists and redelivers on the pin that carries it | 30m | t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t003, t004 |
| [t007](done/t007.md) | Test coverage — **DONE** | 30m | t003, t004 |
| [t008](t008.md) | Closeout | 10m | t005, t006, t007 |

Total: **8 tasks, about 5h15m**.

## Definition of done

1. An integration test against a fake GitHub API: a push delivery bex refused with 503 is listed as failed, redelivered by the pass, stored once and opens one deploy for an auto-deploy service. A second pass redelivers nothing.
2. A delivery stored and then answered 503 (`apps/webhook.go:705`, `:732`) is redelivered and deploys exactly once.
3. Only one replica runs the pass, a pass requests at most 50 redeliveries, a delivery is retried at most three times, and `bex_api_git_webhook_redeliveries_total{outcome}` counts each. A `4xx` delivery is never redelivered.
4. An alert fires for a delivery still failed after the pass gave up, with a passing `promtool` test.
5. On production, for the 24 hours after the pin carries the milestone, the pass lists the App's deliveries every 5 minutes without error, and every delivery that failed in that window reads 2xx after its redelivery or is counted `exhausted` (recorded in `## Evidence`).

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality and performance improvement for w37`, 2026-12-23, item 1, filed with `/pm them to w37`.
- **Evidence** (production pin `ef22e67e8d9f`, `origin/main` `547016e9c6`):
  - bex-api answered 187 deliveries to `POST /v1/webhooks/git` with 503 between 2026-12-18 22:00Z and 2026-12-20 04:00Z, while the rebuilt cluster came up, and 10,031 with 202 since.
  - bex asks for a redelivery that never comes: "redeliver this webhook" at `apps/webhook_inbox.go:122` and `apps/webhook.go:509`, `:705`, `:732`, `:942`. GitHub: "GitHub does not automatically redeliver failed deliveries" (docs.github.com/en/webhooks/using-webhooks/handling-failed-webhook-deliveries).
  - Nothing in `lego/backend` calls `GET /app/hook/deliveries` or `POST /app/hook/deliveries/{id}/attempts`. So every push those deliveries carried to an auto-deploy branch never deployed.
  - What is already there: deliveries are keyed on `X-GitHub-Delivery` (`store/gitwebhook_deliveries.go:53`), bex signs App JWTs (`github/client.go:243`), and `RunExclusive` (`store/advisory.go:121`) holds a pass to one replica.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): a push to an auto-deploy branch deploys, as on Render. [w3-routine/m248](../../../w3-routine/done/m248/README.md) made the webhook answer within GitHub's 10 s; this makes the answers it cannot give recoverable.
- **Expected outcome:** a bex-api outage, an inbox write that fails or a 10-second timeout no longer drops a push without a trace. The push deploys a few minutes later, and one that cannot is paged.
- **Why now:** bringing up the rebuilt cluster dropped 187 deliveries in about 30 hours and nothing noticed. The next outage of bex-api or its database drops pushes the same way, and the fix is the pattern GitHub itself recommends.
- **Render parity omitted:** no REST, GraphQL, MCP or dashboard field, error or shape changes. The parity is the behavior: every push deploys.

## Findings

- **GitHub's redelivery window (t001).** "You can redeliver webhook deliveries from the past 3 days" ([redelivering webhooks](https://docs.github.com/en/webhooks/testing-and-troubleshooting-webhooks/redelivering-webhooks)), held as `github.HookRedeliveryWindow`. A redelivery keeps the guid, which GitHub's own guide calls "constant across redeliveries of the same delivery" ([automatically redelivering](https://docs.github.com/en/webhooks/using-webhooks/automatically-redelivering-failed-deliveries-for-a-github-app-webhook)). The list's `status=failure` filter covers codes 400 to 599, so it could miss a timeout, which has no code: the pass reads the unfiltered list back to a cursor it stores (`git_webhook_redelivery_cursor`), one page a pass in steady state.
- **Repository webhooks (t001, out of scope).** No follow-up: multitenant bex-api refuses `BEX_WEBHOOK_SECRET` with a 403 (`apps/webhook.go` `ServeHTTP`), so production receives only the App's deliveries.
- **Exactly once (t003).** No code change was needed; the tests pin each order. A redelivery is the same signed bytes. One bex never stored is a first delivery. One still waiting in the inbox folds into its row (`ON CONFLICT (digest)`). One already processed meets its replay claim and deploys nothing. The 503s at `:705` (checked intake) and `:732` (a redeploy write) release the claims, so the retry or the redelivery finishes the work once, and services already on the pushed commit are skipped.
- **Older over newer (beyond the tasks).** Redelivering a push after a later push to its branch deployed would deploy the older commit over it. Before a push is redelivered, the pass reads its ref and `after` from the delivery's payload and the branch head through the installation. A push the branch has moved past is `superseded`, since the later push carries it.
- **Every replica passes (t005).** `RunExclusive` holds a pass, not a turn: each bex-api replica passes on its own tick, and production's two list 10 s apart. A delivery's next redelivery is therefore due only `redeliveryRetryGap` (4 minutes) after GitHub recorded the last one's failure, so its three redeliveries span two intervals whichever replica asks (`ef785d5d71`).

## Evidence

- **Partial read, 2026-12-24T02:30Z (t005), about 12 h 15 min of the 24 h.** Pin `a55a8a10e691` (pin commit `7e820ba141`, 2026-12-23T14:09:38Z) was the first to carry `f370339b67`; pins `e3d8daead8cf` and `c021b2d71208` (live at the read) carry it too. Read from Prometheus, Loki, both bex-api pods' logs and bex-db's `git_webhook_redeliveries`:
  - **Listing.** `bex_api_git_webhook_redelivery_last_listed_timestamp_seconds` starts at the first pass, 14:16Z, and advanced every 5 minutes to 02:40Z. The fleet's listing age passed 5.5 minutes once, from 14:40Z to 14:44Z, peaking at 574 s; neither GitWebhookRedeliveryListingStale nor GitWebhookDeliveryNotRecovered fired. The window holds no `list deliveries since` error and one pass error: `git webhook redelivery: load: context deadline exceeded` at 14:44:13Z, on a bex-api replica (since replaced) whose database calls timed out from about 14:25Z. Every periodic worker on it logged `context deadline exceeded`, its webhook store step waited 2m3s, and it restarted twice; its pass held the lock to its 10-minute deadline. The cursor read 2026-12-24T02:30:34Z.
  - **Failures.** GitHub's window held 10 failed App deliveries, each answered 500. Nine were `check_suite`: two from 2026-12-22 (14:33Z and 14:41Z), one at 2026-12-23T14:09Z, and six from 14:35Z to 14:39Z, while that replica was failing. The tenth was one `push` at 14:35Z. The pass redelivered three at 14:16Z and six at 14:44Z, once each, and all nine read `answered`. In the window, bex-api answered `POST /v1/webhooks/git` only 202 (about 2,440), 200 (about 11) and 503 (about 6, all from 14:05Z to 14:50Z), and never a 4xx, so each redelivery was answered 2xx. The push was `superseded` at 14:44:29Z: its branch had moved on to a later push, which bex answered. 0 `exhausted`, 0 `refused`, `bex_api_git_webhook_failed_deliveries` 0 in every state at the read, and no storm: 9 redelivery requests in 12 hours.
  - **Fixed in `ef785d5d71`: two passes an interval.** Both replicas list 12 times an hour, 10 s apart, so a redelivery that failed again was due at the other replica's pass 10 s later. No delivery in the window needed a second redelivery, so none was spent early. Since `ef785d5d71`, the next one waits 4 minutes (`TestRedeliveryAnotherReplicasPassSecondsLaterWaits`).
  - **Left:** the hours to 2026-12-24T14:20Z (24 hours from the first pass at 14:16Z), on a pin carrying `ef785d5d71`.
