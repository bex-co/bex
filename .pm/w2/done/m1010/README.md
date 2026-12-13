# w2 · m1010 — Log and metric reads refuse an empty or malformed time bound and a bad `level` pattern on every surface, as Render's MCP server does

**Worker:** worker2 **Goal:** An explicit `""` or malformed `startTime`/`endTime` on MCP `list_logs`, `list_log_label_values`, `get_metrics` and bex's sibling log and metric tools, and on GraphQL `logs`, `logLabelValues` and `metrics`, is refused instead of read as omitted. A malformed `/regex/` or over-long `level` is a 400, not a 500. Sandbox-only log filters are refused wherever no sandbox group is read. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-check w34-routine/527, 173 and 458 against current code — **DONE** | 20m | — |
| [t002](done/t002.md) | An explicit empty or malformed time bound is refused on the MCP and GraphQL log and metric reads — **DONE** | 45m | t001, w2/m1008/t002 |
| [t003](done/t003.md) | `level` patterns are checked like the other log filters — **DONE** | 25m | t001 |
| [t004](done/t004.md) | Sandbox-only log filters are refused wherever no sandbox group is read — **DONE** | 30m | t001 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~3h40m**.

## Definition of done

1. On dev-2, MCP `list_logs`, `list_log_label_values` and `get_metrics` with `startTime: ""` and with `startTime: "yesterday"` answer a tool error in Render's handler wording, and GraphQL `logs`, `logLabelValues` and `metrics` with the same bounds answer REST's error. Omitting the bound still reads the default window; `startTime: null` still answers `parameter startTime is not of expected type: string`.
2. `level=/[/` and a 1,025-byte `level` answer 400 on `GET /v1/logs`, `/v1/logs/values` and `/v1/logs/subscribe` (before the stream opens), and the same refusal on GraphQL `logs` and MCP `list_logs`; none answers 500.
3. `type=sandbox` or `sandbox=…` on a project, environment or region read that resolves to no sandbox group answers 400 on REST, GraphQL and MCP, as a service read does.
4. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-10), item 3, filed by `/pm them to w2`. Absorbs [w34-routine/527](../../../w34-routine/527.md), [173](../../../w34-routine/173.md) and [458](../../../w34-routine/458.md); each carries a 2026-12-10 scope note.
- **Verified in code:** `logs/mcp.go:63` declares `startTime` an `omitempty` string and `core.ParseTimeWindow` treats `""` as absent; `validateFilterPatterns` (`logs/filterpattern.go:51-58`) skips `level`; `checkSandboxResources` (`logs/sandbox_logs.go:118`) refuses only the `sandbox` filter, and only when a resource was read.
- **Render:** `render-oss/render-mcp-server@cec23e4` `pkg/logs/tools.go:209-228`: a present `startTime` or `endTime` goes to `time.Parse(time.RFC3339, …)` and its error is the tool's answer, so `""` is refused.
- **ADR018 rows:** [Application logs and Request / HTTP logs](../../../../docs/ADR018/logs.md), [Core metrics](../../../../docs/ADR018/metrics.md).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md), one Core and three adapters.
- **Expected outcome:** a log or metric read with a blank or garbled bound says so instead of quietly reading the last hour, and a bad `level` pattern is the caller's 400, not bex's 500.
- **Why now:** `list_logs` and `get_metrics` are the Render MCP tools agents use most; the three notes have waited since 2026-11-26; t002 reuses w2/m1008 t002's parser.
- **Decision state:** Render's `list_logs` answers Go's `time.Parse` error, which quotes the value (`parsing time "yesterday" as …`). ADR006 § MCP argument refusals (w5/208, w5/209) has a tool that shares Render's name answer Render's handler sentence, so this milestone does. A value-free sentence (as w34-routine/429 and 436 ask for other refusals) would diverge from Render and needs the user's sign-off in ADR018; t005 records the comparison.
- **Render parity task:** included (t005). REST, GraphQL and MCP change.
