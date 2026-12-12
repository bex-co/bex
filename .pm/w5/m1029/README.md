# w5 · m1029 — Disabling a webhook stops sends still waiting for a worker

**Worker:** worker5 **Goal:** Requests in progress can finish. A disabled endpoint receives no new sends from the waiting batch. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Check the current endpoint when a send slot opens | 45m | — |
| [t002](t002.md) | Resume held deliveries without consuming a retry | 40m | t001 |
| [t003](t003.md) | Render parity | 25m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 35m | t003 |
| [t006](t006.md) | Closeout | 10m | t004, t005 |

## Definition of done

- Queue 50 distinct attempts, hold the first eight at a local receiver, then disable by REST and wait for the response before releasing those eight. Only those eight reach the receiver while disabled. The other 42 retain their pending reservations and consume no attempts.
- Re-enable the endpoint. The waiting attempts resume with their original event IDs, payloads and retry budgets. A changed URL takes effect before the next send. A deleted endpoint receives no waiting send.
- Exercise automatic disable, two workers and an already admitted manual resend. Preserve the existing eligibility intervals and workspace fairness.

## Source + Goal linkage

- **Source:** w5 brainstorm round 19, item 2, verified 2026-12-11 on webhook code matching `f299f25fa3`. In a PostgreSQL 17 test of `Worker.send`, all 42 waiting POSTs started after a successful disable and a confirmed disabled read. A fresh poll sent zero further requests. `ClaimDueWebhookAttempts` checks `enabled` when it leases 50 rows. `send` waits for one of eight slots before calling `attempt` with the old endpoint snapshot.
- **Goal linkage:** [ADR008](../../../docs/ADR008-vision.md#render-parity-first), pillars 1 and 3. [ADR018](../../../docs/ADR018/platform-events-integrations.md), Outbound event webhooks.
- **Expected outcome:** An administrator can stop a backlog from reaching a broken or retired integration.
- **Why now:** [w4/m212](../../w4/done/m212/README.md) fixed which events are eligible. Its promise to hold admitted attempts depends on checking the destination when a worker can actually send.
- **Render parity included.** [Render](https://render.com/docs/webhooks#delivery-failures-and-retries) disables a webhook after all attempts fail and lets an administrator re-enable it. [ADR052](../../../docs/ADR052-notifications.md) defines how bex holds an admitted backlog. Render does not specify a cutoff for claimed requests.
- **Scope boundary:** Do not cancel HTTP requests already in flight, replay events from disabled intervals or change the automatic retry schedule.
