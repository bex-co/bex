# w2 · m1011 — Every list refuses an inverted time window, as logs, metrics and events do

**Worker:** worker2 **Goal:** `createdAfter` later than `createdBefore`, and every other `*After`/`*Before` pair, is a 400 naming both parameters on every bex list that takes such a pair, on REST, GraphQL and MCP, through one Core check with one wording, instead of `200 []`. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Re-check w34-routine/170, 159 and 167's sandbox half against current code — **DONE** | 20m | — |
| [t002](done/t002.md) | `core.QueryTimeWindow` and the env-group list filter refuse `After > Before` — **DONE** | 35m | t001 |
| [t003](done/t003.md) | Audit logs, webhook deliveries, deploys, jobs, agent sessions and sandbox group pages use the same check — **DONE** | 50m | t002, w2/m1008/t004 |
| [t004](done/t004.md) | ADR006 and ADR018 state the rule, and that Render's side is unverified — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t007 |

Total: **8 tasks, ~3h40m**.

## Definition of done

1. On dev-2, `createdAfter` an hour after `createdBefore` answers 400 naming both parameters on `GET /v1/services`, `/v1/postgres`, `/v1/key-value`, `/v1/env-groups`, `/v1/projects`, `/v1/disks`, `/v1/registrycredentials` and a cron job's runs, and on the deploy, job, webhook delivery, audit log, agent session and sandbox group page lists on each surface that serves them. An equal pair answers 200.
2. Every refusal comes from one Core check with one wording.
3. ADR006 states the rule once and labels Render's side as unverified. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-10), item 4, filed by `/pm them to w2`. Absorbs [w34-routine/170](../../w34-routine/170.md), [159](../../w34-routine/159.md) and the sandbox half of [167](../../w34-routine/167.md) (its build-source half is w36/m836's); each carries a 2026-12-10 scope note.
- **Verified in code:** `core.QueryTimeWindow` (`lego/backend/internal/core/pagination.go:250`) never compares its bounds; no inverted check exists in `audit`, `agentsessions`, `webhooks`, `jobs`, `deploys`, `envgroups` or the sandbox group pages (checked at filing).
- **Render:** unverified. The pinned OpenAPI's `createdBefore`/`createdAfter` state no ordering, Render's MCP forwards the pair, and no Render account is available to ask (w34-routine/001).
- **bex's documented rule:** logs and metrics refuse only an inverted window ([ADR006](../../../docs/ADR006-bex-api.md)); build sources refuse `After > Before` ([ADR097](../../../docs/ADR097-build-sources.md)).
- **Goal linkage:** [ADR006](../../../docs/ADR006-bex-api.md), one Core and three adapters; [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a caller who swaps a list's bounds is told so instead of reading `[]` as "nothing matched", the same way on every list.
- **Why now:** three notes cover one rule across fourteen lists and have waited since 2026-11-27; w2/m1012's census asserts it.
- **Decision state:** with Render's answer unverified, this applies bex's documented rule to every list, as AGENTS.md asks (ship the parity-sufficient choice, file variants). If a Render account later shows `200 []`, flipping the one check is the follow-up; t004 labels the rule unverified rather than calling it parity.
- **Render parity task:** included (t005). REST, GraphQL and MCP change.
