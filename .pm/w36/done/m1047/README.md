# w36 · m1047 — Filter logs by sandbox ID across multiple sandbox groups

**Worker:** worker36 **Goal:** A caller can select sandboxes from two groups in the same workspace and region in one request. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Resolve each selected sandbox against the authorized groups — **DONE** | 40m | w36/009 |
| [t002](done/t002.md) | Use the per-group selection for pages, values and subscriptions — **DONE** | 35m | t001 |
| [t003](done/t003.md) | Keep pagination and resource limits consistent across groups — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 35m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 10m | t005, t006 |

7 tasks, ~3h05m including 1h45m of implementation. The first task depends on w36/009.

## Definition of done

1. For two same-workspace, same-region groups with selected and unselected members, the combined read returns the union of the two authorized selections. Label values cover exactly those lines. WebSocket, SSE and NDJSON stream the selected members.
2. Repeated IDs contribute once. A group with no selected IDs contributes nothing. Both paging directions and `hasMore` agree with the merged history, including the next-page probe.
3. An unknown, hidden or out-of-scope sandbox fails the complete named selection before streaming with the single-group missing-ID response. No unrelated lines are read. The existing group-only and no-group rules are preserved.

## Source + Goal linkage

- **Source:** W36 sandbox logs brainstorm, item 5, filed by `/pm` on 2026-12-12. Reproduced on `origin/main` at `d535540db8` with temporary local tests. With two scripted groups and one visible sandbox in each, local REST handler checks returned 200 for each individual history and label read and 404 for both together. The combined WebSocket upgraded with 101, sent a not-found refusal and closed with 4000. `LogQuery.forResource` copies the full sandbox list to each group. `sandbox.Service.LogScope` then requires every ID to belong to that one group.
- **Render:** [List logs](https://api-docs.render.com/reference/list-logs), [List log label values](https://api-docs.render.com/reference/list-logs-values) and [Subscribe to new logs](https://api-docs.render.com/reference/subscribe-logs) accept arrays of resources and sandbox IDs. The documented multiple-resource query includes sandbox groups. Apply the ID filter to the combined authorized set. This follows the public contract, with no authenticated Render capture of the two-group combination.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) and [operational observability](../../../GOAL.md). The affected ADR018 rows are [Application logs](../../../../docs/ADR018/logs.md) and [Render sandbox groups and snapshots](../../../../docs/ADR018/render-operation-omissions.md).
- **Expected outcome:** History, label discovery and streaming include only the selected sandboxes and identify the correct source group on every line.
- **Why now:** Bex already accepts several group resources. A caller can read each selected sandbox separately but receives a missing-resource error when combining the same valid selections.
- **Render parity:** Included because the change affects tenant log reads. Check the three REST operations and the existing MCP resource arrays. GraphQL and the drawer use a single group. Confirm their behavior remains intact. Update the scope wording in ADR010 and ADR104 and record what is inferred from Render's published contract. The reference check used public documentation, without a signed-in Render workspace.

## Closed 2026-12-13

- Added `sandbox.Service.LogScopes` (`lego/backend/internal/sandbox/logs.go`, wired via `sandboxLogSource.SandboxLogScopes` in `lego/backend/internal/api/sandbox_logs.go`, verb sweep count updated to 576 in `lego/backend/internal/api/server_test.go`), authorizing every requested group before listing each distinct workspace once and partitioning deduplicated named sandbox IDs across the combined visible set while returning the single-group `SANDBOX_NOT_FOUND` for any unknown, hidden or out-of-scope ID.
- Added `logs.Service.resolveSandboxSelection` (`lego/backend/internal/logs/sandbox_logs.go`) and per-group scope projection in `LogQuery.forResource` (`lego/backend/internal/logs/project.go`), applied once across `queryLogPage` (`readEach` and `lineBeyond`), unified `queryLogLabelValues` (REST `/v1/logs/values` and MCP `list_log_label_values`), and `logsSubscribe` (NDJSON, SSE, WebSocket) before reads, slot admission, headers or WebSocket upgrade. Groups with zero selected IDs stay authorized, are skipped without widening to unfiltered reads, and hold no tail slots; watchdog revocation on one followed group now returns `context.Cause(ctx)` so `followAll` closes sibling followers cleanly.
- Updated Render parity records in `docs/ADR010-observability.md`, `docs/ADR104-sandbox-render-parity.md`, `docs/ADR018/logs.md` and `docs/ADR018/render-operation-omissions.md`, recording what is inferred from Render's published OpenAPI without a signed-in two-group capture.
- Verified with `make lint` (0 issues across all 4 modules), `BEX_TEST_REQUIRE_DEPS=1 go test -p 1 ./internal/logs/... ./internal/sandbox/... ./internal/api/...` (real Postgres, OpenFGA, OpenBao and Loki), `-race` runs of the new tests, and revert-and-fail proof on `TestMultiGroupSandboxLogsHistoryValuesPaginationAndLiveStream`, `TestMultiGroupSandboxLogsWithLoki`, and `TestMultiGroupSandboxRepeatedSelectorsAndLimits`.
