# w2 · m1008 — Service event and deploy lists refuse on every surface what REST refuses, and a long event window clamps as a log window does

**Worker:** worker2 **Goal:** MCP `list_events` and `list_service_events`, GraphQL `serviceEvents`, MCP `list_deploys` and GraphQL `deploys` refuse an unknown event type or deploy status, a malformed time bound, an inverted window and an out-of-range `limit` where REST `GET /v1/services/{id}/events` and `/deploys` refuse them, instead of answering an empty list. An event window wider than `BEX_MAX_QUERY_HOURS` reads its latest hours, as logs and metrics do, instead of a 400. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-check w34-routine/549, 551, 155, 526 and 477 against current code and Render's MCP server — **DONE** | 30m | — |
| [t002](done/t002.md) | `events.FilterOf` refuses an unknown event type and a malformed bound; GraphQL `serviceEvents` and MCP `list_service_events` answer as REST — **DONE** | 45m | t001 |
| [t003](done/t003.md) | An inverted event window is refused and an over-long one clamps, as logs' and metrics' do — **DONE** | 40m | t002 |
| [t004](done/t004.md) | `deploys.FilterOf` checks `status`; MCP `list_deploys` and GraphQL `deploys` take REST's `limit` bounds — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Close w34-routine/477 with Render's source, and correct the events sentences in ADR018 and ADR010 — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 40m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~4h40m**.

## Definition of done

1. On dev-2, against one service, `type=not_a_type`, `startTime=yesterday` and a `startTime` after `endTime` are refused by REST `GET /v1/services/{id}/events` (400), GraphQL `serviceEvents` (an error with REST's message), and MCP `list_events` and `list_service_events` (a tool error; `list_events` in Render's handler sentence, as ADR006 § MCP argument refusals requires of a tool sharing Render's name). None answers an empty list.
2. A `startTime` 60 days back with no `endTime` answers 200 on all four, reading the latest `BEX_MAX_QUERY_HOURS`, as `GET /v1/logs` does; no surface answers `query range exceeds`.
3. `status=bogus` is refused by MCP `list_deploys` and GraphQL `deploys` as REST refuses it. `limit` 0, -1 and 101 are accepted or refused the same way on REST, GraphQL and MCP for both lists, matching Render's `limitParam` (1–100); an omitted `limit` keeps each surface's default.
4. w34-routine/477 is closed as matching Render (the default lookback stays anchored at now). ADR018 and ADR010 no longer say events refuse a long window. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-10), item 1, filed by `/pm them to w2`. Aspect: list-query filters, limits, cursors and time windows answer the same on REST, GraphQL and MCP, as on Render. Verified against `origin/main@2e21afd198` and re-checked at filing. Absorbs [w34-routine/549](../../../w34-routine/done/549.md), [551](../../../w34-routine/done/551.md), [155](../../../w34-routine/done/155.md) and [526](../../../w34-routine/done/526.md); t005 closes [477](../../../w34-routine/done/477.md) as matching Render. Each carries a 2026-12-10 scope note.
- **Verified in code:** `events.FilterOf` (`lego/backend/internal/events/service.go:1182`) returns no error, so a malformed time stays zero and a type is never checked. `checkWindow` (`:1580`) has no ordering check and refuses a range wider than `MaxQueryHours` with `query range exceeds N hours`, while logs and metrics clamp (`core.CapQueryStart`, `core/pagination.go:220`). `deploys.FilterOf` (`deploys/service.go:555`) never checks `statuses`. `list_deploys` floors `limit < 1` to 10 (`deploys/mcp.go:128`) under a comment saying Render clamps.
- **Render:** `render-oss/render-mcp-server@cec23e4` (HEAD, 2026-12-10): `pkg/deploy/tools.go:61-64` passes `limit` to REST unchanged, so Render's `limitParam` (min 1, max 100) answers; `pkg/event/tools.go` refuses a malformed bound ("invalid %s, expected RFC3339 (e.g. 2024-01-01T12:00:00Z): %w"), joins `eventTypes` into REST's `type`, and defaults `startTime` to now minus 7 days whatever `endTime` is. The pinned OpenAPI's `startTimeParam` "Defaults to `now() - 1 hour`" and states no maximum range.
- **ADR018 rows:** [Service events / activity feed](../../../../docs/ADR018/services-lifecycle.md) (REST ◐), [List / get deploy objects](../../../../docs/ADR018/deploys.md), and [logs.md](../../../../docs/ADR018/logs.md)'s "Metrics and events keep their 400", stale since w6/m869.
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first); [ADR006](../../../../docs/ADR006-bex-api.md), one Core and three adapters.
- **Expected outcome:** an agent that misspells an event type or deploy status, or swaps its bounds, is told so on MCP and GraphQL instead of reading an empty list as "nothing happened"; a long event window reads like a long log window.
- **Why now:** `list_events` and `list_deploys` are Render MCP tools agents call on every incident; the five notes have waited unscheduled in w34-routine since 2026-11-25; w2/m1010 t002 reuses t002's parsing.
- **Decision state:** 477 asks to anchor the default lookback at `endTime`; Render anchors it at now, so t005 closes it rather than diverging. The clamp removes a 400 Render does not have. No sign-off is needed.
- **Render parity task:** included (t006). REST, GraphQL and MCP change; the dashboard reads `serviceEvents` and `deploys`.
