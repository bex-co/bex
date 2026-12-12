# w5 · m1029 — Disabling a webhook stops sends still waiting for a worker

**Worker:** worker5 **Goal:** Requests in progress can finish. A disabled endpoint receives no new sends from the waiting batch. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Check the current endpoint when a send slot opens — **DONE** | 45m | — |
| [t002](done/t002.md) | Resume held deliveries without consuming a retry — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 25m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 35m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t004, t005 |

## Definition of done

- Queue 50 distinct attempts, hold the first eight at a local receiver, then disable by REST and wait for the response before releasing those eight. Only those eight reach the receiver while disabled. The other 42 retain their pending reservations and consume no attempts.
- Re-enable the endpoint. The waiting attempts resume with their original event IDs, payloads and retry budgets. A changed URL takes effect before the next send. A deleted endpoint receives no waiting send.
- Exercise automatic disable, two workers and an already admitted manual resend. Preserve the existing eligibility intervals and workspace fairness.

## Source + Goal linkage

- **Source:** w5 brainstorm round 19, item 2, verified 2026-12-11 on webhook code matching `f299f25fa3`. In a PostgreSQL 17 test of `Worker.send`, all 42 waiting POSTs started after a successful disable and a confirmed disabled read. A fresh poll sent zero further requests. `ClaimDueWebhookAttempts` checks `enabled` when it leases 50 rows. `send` waits for one of eight slots before calling `attempt` with the old endpoint snapshot.
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md#render-parity-first), pillars 1 and 3. [ADR018](../../../../docs/ADR018/platform-events-integrations.md), Outbound event webhooks.
- **Expected outcome:** An administrator can stop a backlog from reaching a broken or retired integration.
- **Why now:** [w4/m212](../../../w4/done/m212/README.md) fixed which events are eligible. Its promise to hold admitted attempts depends on checking the destination when a worker can actually send.
- **Render parity included.** [Render](https://render.com/docs/webhooks#delivery-failures-and-retries) disables a webhook after all attempts fail and lets an administrator re-enable it. [ADR052](../../../../docs/ADR052-notifications.md) defines how bex holds an admitted backlog. Render does not specify a cutoff for claimed requests.
- **Scope boundary:** Do not cancel HTTP requests already in flight, replay events from disabled intervals or change the automatic retry schedule.

## Verification on 2026-12-12

- `TestWebhookChangesWhileWaitingForASendSlot` reproduced 42 late POSTs on the original sender after a successful REST disable. With PostgreSQL 17 and a local HTTPS receiver, REST, GraphQL and MCP each left eight completed sends in Activity and 42 pending, unleased attempts. Two workers then sent those 42 once each to the edited URL with the original event IDs and payloads. The same test covers an edit without a disable, deletion and automatic disable on the eighth failure.
- `TestWebhookAttemptLedgerAndResend` verifies that a manual reservation retains its parked retry and rejects stale claims and completions. `TestPGStore` covers lease expiry. The concurrent claim, workspace fairness and eligibility tests passed. The worker and store concurrency checks also passed under `-race`.
- `go test ./...` in the backend, `make lint` in the operator and 153 dashboard webhook tests passed. [Parity evidence and limits](../../../../docs/render-artifacts/webhooks-api.md#changes-during-delivery) distinguish the local receiver test from the dashboard component tests.
