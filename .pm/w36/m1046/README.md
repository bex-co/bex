# w36 · m1046 — Keep the first lines of a sandbox that joins a busy log stream

**Worker:** worker36 **Goal:** An open group tail includes a newly discovered sandbox's eligible output even when another sandbox has already logged a later line. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Identify newly visible sandboxes and their eligible interval | 45m | w36/008, w36/m1045 |
| [t002](t002.md) | Catch up new members without moving existing streams backward | 45m | t001 |
| [t003](t003.md) | Render parity | 20m | t002 |
| [t004](t004.md) | Simplify | 15m | t003 |
| [t005](t005.md) | Test coverage | 35m | t003 |
| [t006](t006.md) | Closeout | 10m | t004, t005 |

6 tasks, ~2h50m including 1h30m of implementation. The first task depends on w36/008 and w36/m1045.

## Definition of done

1. In the A/B case, the client receives A, B's first line and B's later line once each, even if B has ended by discovery. Successive checks never replay A.
2. A sandbox created and ended between checks contributes its retained output. No read reaches before the subscription, resume or plan floor, or beyond an explicit end.
3. A named subscription never expands. Hidden or removed members cannot contribute catch-up output. Polls remain bounded by the group and page limits.

## Source + Goal linkage

- **Source:** W36 sandbox logs brainstorm, item 4, filed by `/pm` on 2026-12-12. Reproduced on `origin/main` at `d535540db8` with temporary local tests. A local Go probe exercised `followSandboxLogs` with a scripted resolver that added B on the first fresh check. The stream started before all three records. B wrote at −4 s, A at −3 s and B at −1 s. Only A and B's second line arrived. `pq.sandboxes` changes but `requestCursor.at` still holds A's later time.
- **Render:** [Render subscriptions](https://api-docs.render.com/reference/subscribe-logs) stream matching output. [Render Sandboxes](https://render.com/docs/sandboxes) supports many concurrent sandboxes per group. [ADR104 § Sandbox logs](../../../docs/ADR104-sandbox-render-parity.md#sandbox-logs-w1m757) describes group reads and periodic refresh. Render does not prescribe a cursor or refresh interval.
- **Goal linkage:** [ADR008, Render parity first](../../../docs/ADR008-vision.md#render-parity-first) and [operational observability](../../GOAL.md). The affected ADR018 rows are [Application logs](../../../docs/ADR018/logs.md) and [Render sandbox groups and snapshots](../../../docs/ADR018/render-operation-omissions.md).
- **Expected outcome:** A short-lived sandbox's first command output is readable on the existing tail without reopening history or replaying other members.
- **Why now:** w36/008 restores discovery. A refreshed list alone still loses the only output of short commands when another sandbox writes more recently.
- **Render parity:** Included because the change affects tenant log reads. Compare a group tail with per-sandbox history on REST, GraphQL and MCP for the same interval. Check that the dashboard's named sandbox tail stays narrow. Treat the refresh cadence as bex behavior. The reference check used public documentation, without a signed-in Render workspace.
