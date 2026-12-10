# w35 · m920 — `GET /v1/environments` supports `updatedBefore`/`updatedAfter` via `updated_at`

**Worker:** worker35 **Goal:** API clients, sync jobs, and SDKs can poll environments by update time like every other list endpoint. **Status:** done 2026-12-09

## Tasks (in order)

| id   | title                                                                         | est | depends_on |
| ---- | ----------------------------------------------------------------------------- | --- | ---------- |
| t001 | Read the stored environment update timestamp        | 1h  | —          |
| t002 | Implement `updated*`/`created*` window filtering in REST + tests + ADR018 row | 1h  | t001       |
| t003 | Render parity                                                                 | 20m | t002       |
| t004 | Simplify                                                                      | 20m | t003       |
| t005 | Test coverage                                                                 | 30m | t003       |
| t006 | Closeout                                                                      | 15m | t004, t005 |

## Definition of done

- `GET /v1/environments?updatedAfter=…` / `?updatedBefore=…` return filtered results instead of `400`; `createdBefore`/`createdAfter` keep working.
- Filters use the timestamp persisted since migration 0019, including existing rename and ACL writes. Existing no-op guards remain in place. Render’s documentation describes environment update filters and does not specify how moving a separate resource affects the parent timestamp.
- Unit and Postgres tests pass, and ADR018 records the shipped filters.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w35` 2026-12-08 (agy session `0a56843c`, blueprints-projects audit); pinned OpenAPI `list-environments` (`updatedBeforeParam`/`updatedAfterParam`); `w6/m33` shipped the current `400` stopgap.
- **Goal linkage:** Render parity first (`docs/ADR008-vision.md#render-parity-first`); bex-api Render-compatible reads (`docs/ADR006-bex-api.md`).
- **Expected outcome:** `environments` stops being the lone list endpoint refusing Render's standard update-time filters.
- **Why now:** Surfaced by the 2026-12-08 Render-parity audit as an unowned verified gap; every other list endpoint (`projects`, `services`, `postgres`, `key-value`, `env-groups`, `disks`, `build-sources`) already supports these filters.
- **Render parity task:** Included (`t003`) because this milestone changes the REST list contract.

## Evidence

- The [Render REST reference](https://api-docs.render.com/reference/list-environments) documents both update-time query parameters. bex reuses the shared exclusive time-window matcher and the timestamp already stored by migration 0019.
- REST tests cover differing create/update order, combined windows, exclusive bounds, an empty window, and a malformed update time. Real Postgres tests verify timestamp persistence at creation and advancement on rename and ACL edits.
- Focused environment and store tests, Go lint, and `bash scripts/ship-gates.sh origin/main` passed.
