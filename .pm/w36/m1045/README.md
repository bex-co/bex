# w36 · m1045 — Honor explicit time bounds on sandbox and one-off job log streams

**Worker:** worker36 **Goal:** A bounded subscription returns only matching retained lines, including the part of its requested window older than a minute. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Keep the requested end through both store-backed followers | 35m | w36/009 |
| [t002](t002.md) | Read the retained backlog before switching to live polling | 45m | t001 |
| [t003](t003.md) | Render parity | 20m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 35m | t003 |
| [t006](t006.md) | Closeout | 10m | t004, t005 |

6 tasks, ~2h40m including 1h20m of implementation. The first task depends on w36/009.

## Definition of done

1. For a stream starting three minutes ago and ending ten seconds ago, the 120-second and 20-second lines each appear once. The 3-second line never appears. Cover both resource kinds and equality at each bound.
2. A retained interval spanning several pages is drained without gaps or duplicates. A reconnect respects both `Last-Event-ID` and an explicit start. The retention floor still applies.
3. A WebSocket with no bounds starts live. An idle poll stays bounded. The dashboard's existing SSE resume behavior still works.

## Source + Goal linkage

- **Source:** W36 sandbox logs brainstorm, item 3, filed by `/pm` on 2026-12-12. Reproduced on `origin/main` at `d535540db8` with temporary local tests. A local Go probe called `followLogs` for each resource with a scripted history source, a start three minutes ago and an end ten seconds ago. Both tails returned the lines aged 20 and 3 seconds, omitting the 120-second line. `followSandboxLogs` and `followJobLogs` clear `pq.End`, and `drainStoreTail` moves a lagging cursor to the last minute.
- **Render:** [Subscribe to new logs](https://api-docs.render.com/reference/subscribe-logs) defines `startTime` and `endTime` for jobs and sandbox groups. Use [List logs](https://api-docs.render.com/reference/list-logs) as the reference for explicit inclusive bounds. [w8-routine/288](../../w8-routine/done/288.md) covers unbounded WebSocket startup. [w21/016](../../w21/done/016.md) addressed the dashboard's custom range. Neither fixed the server's store-backed subscription.
- **Goal linkage:** [ADR008, Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [operational observability](../../GOAL.md). The affected ADR018 rows are [Application logs](../../../docs/ADR018/logs.md) and [Render sandbox groups and snapshots](../../../docs/ADR018/render-operation-omissions.md) plus [One-off jobs](../../../docs/ADR018/services-lifecycle.md).
- **Expected outcome:** The same explicit interval selects the same lines on history and on subscription, without replaying the full interval on every poll.
- **Why now:** [w6/m998](../../w6/done/m998/README.md) extended this shared polling code to one-off jobs. A short job can finish entirely before the minute that the tail reads.
- **Render parity:** Included because the change affects tenant log reads. Compare bounded WebSocket, NDJSON and dashboard SSE results with REST, GraphQL and MCP history for the same sandbox and job. Preserve the existing unbounded start semantics. The reference check used public documentation, without a signed-in Render workspace.
