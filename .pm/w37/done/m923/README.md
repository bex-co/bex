# w37 · m923 — A resource named twice is read once

**Worker:** worker37 **Goal:** Logs and metrics read each resource once however the caller names it (its id, its name, or either with stray spaces), so `limit` holds and no series is counted twice. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Deduplicate resources by canonical id](done/t001.md) — **DONE** | 60m | — |
| t002 | [Open one live tail per canonical resource](done/t002.md) — **DONE** | 30m | t001 |
| t003 | [Trim scope strings before resolving them](done/t003.md) — **DONE** | 30m | — |
| t004 | [Render parity](done/t004.md) — **DONE** | 30m | t001, t002, t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 20m | t004 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 30m | t004 |
| t007 | [Closeout](done/t007.md) — **DONE** | 15m | t006 |

## Definition of done

- A service named by id and name, on MCP `list_logs`, REST `/v1/logs`, `/v1/logs/subscribe`, `/v1/metrics/*` and `/v1/metrics/bandwidth-sources`, is read once: `limit` holds, series are not doubled, and every label carries the canonical id.
- Padded and blank-mixed scope values resolve as w34-routine/541's acceptance says.

## Source + Goal linkage

- **Source:** /pm-brainstorm for w37 (one aspect of Render parity: Metrics), 2026-12-09, item 3. Absorbs [w34-routine/414](../../../w34-routine/done/414.md) and [w34-routine/541](../../../w34-routine/done/541.md), re-checked against the code at `76ace742ea`.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md) (one Core, three adapters) and the [ADR018 Metrics rows](../../../../docs/ADR018/metrics.md#metrics).
- **Expected outcome:** Agents get one copy of each log line and series, and `limit` means what Render's contract says.
- **Why now:** Both findings are about one shared scope path (`savedsearch` and the logs/metrics adapters); fixing it once covers logs and metrics, next to w37/m897's metrics work.
- **Render parity:** Included (REST and MCP logs and metrics reads; GraphQL shares the scope path).

## Outcome

Closed 2026-12-10 on top of `origin/main` `21e722f7e5`:

- **One read per resource (t001, t002):** a read that names resources with no project or environment resolves each one to its id while it authorizes it, and reads each id once (`savedsearch.ResolveNamed`). The pass already ran for Render's `multiple_regions` check, so it adds no authorization for two or more resources. Logs use it through `resolveLogScope`, which covers REST `/v1/logs`, `/v1/logs/values` and `/v1/logs/subscribe`, and MCP `list_logs` and `list_log_label_values`. Metrics use it through `namedResources` and `namedDatastoreResources`, which cover REST `/v1/metrics/*`, `disk-usage` with `kind=service`, `bandwidth-sources`, GraphQL `metrics` and MCP `get_metrics`. A metrics read that names a single service by its name resolves it too, so bandwidth-sources labels and MCP `resourceId` carry the srv- id. A tail of a service named both ways takes one slot.
- **Trimmed scope values (t003):** `ScopeRequest.Trimmed` and `NonBlank`, which replaces `metrics.nonBlankStrings` and now trims what it keeps, normalize the scope where REST logs and metrics, MCP `list_logs`, `list_log_label_values` and `get_metrics`, and GraphQL build it. MCP's checks for a call that names nothing read the same values.
- **Tests (t006):** `lego/backend/internal/logs/named_twice_test.go` and `lego/backend/internal/metrics/named_twice_test.go` replay w34-routine/414's and 541's repros on REST, GraphQL and MCP. `TestResolveNamed` and `TestScopeRequestTrimmed` cover `savedsearch`. Each new test fails with its fix reverted.
- **Render parity (t004):** recorded in [ADR018 Logs](../../../../docs/ADR018/logs.md#a-resource-named-twice) and [ADR018 Metrics](../../../../docs/ADR018/metrics.md#a-resource-named-twice). Render takes ids only, and several `resource` values are ORed, so a service named both ways now gets the answer its id alone gets. No drift is left to file.
