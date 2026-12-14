# w33 · m1111 — Expose canonical rule `id` and `priority` on GraphQL and MCP static-site reads/writes and align REST header-name filtering

**Worker:** worker33 **Goal:** align GraphQL and MCP static-site route and header shapes with REST's canonical deterministic rule `id` (`rte-…`/`hdr-…`) and route `priority`, and match REST `GET /v1/services/{id}/headers?name=` case-insensitively per RFC 9110 §5.1. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Expose `id` and `priority` on GraphQL `StaticRoute` and `id` on `StaticHeader` and update `schema.graphql` — **DONE** | 35m | — |
| [t002](done/t002.md) | Return canonical rule `id` and `priority` from MCP static-site tools and match REST `GET /headers?name=` case-insensitively — **DONE** | 30m | — |
| [t003](done/t003.md) | Add cross-surface rule-identity parity and case-insensitive REST header-filter regression tests — **DONE** | 30m | t001, t002 |
| [t004](done/t004.md) | Render parity — verify REST, GraphQL, and MCP static rule identity and header filtering against Render and ADR018 — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — `/simplify` over changed code — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — verify duplicate-rule IDs, reorders, name-vs-ID addressing, and filter edge cases — **DONE** | 20m | t004, t005 |
| [t007](done/t007.md) | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t006 |

## Definition of done

- GraphQL `StaticRoute` exposes `id: String!` and `priority: Int!`, and `StaticHeader` exposes `id: String!`, computed via `toRenderRouteObjects(a.ID, a.Routes)` / `toRenderHeaderObjects(a.ID, a.Headers)` so GraphQL rule `id`s and `priority` values match REST byte-for-byte on both reads (`Query.service`) and writes (`Mutation.setStaticRoutes`, `Mutation.setStaticHeaders`). `lego/backend/internal/api/testdata/schema.graphql` is updated cleanly.
- MCP `list_static_routes`, `update_static_routes`, `list_static_headers`, and `update_static_headers` return canonical `id` (`rte-…`/`hdr-…`, derived from the App's canonical `srv-…` ID even when addressed by slug/name per `w8-routine/done/380`) and route `priority`, matching REST byte-for-byte without breaking any Render MCP contract pin (`list_filter_census_test.go:1351-1353`).
- REST `GET /v1/services/{id}/headers?name=` matches header names case-insensitively (`strings.EqualFold`) so `?name=cache-control` returns a saved `Cache-Control` rule while `?path=` and `?value=` retain their exact semantics.
- `cd lego/backend && go test ./internal/apps/... ./internal/api/...`, `cd lego/operator && make lint`, and `cd dashboard && yarn test` (schema validity) pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w5` (2026-12-13, Static Sites Render parity, item 3), independently verified and deduped against `origin/main` (`3dcb933b94`) before filing onto `w33`. Verified directly in `lego/backend/internal/apps/graphql.go:76-92,604-611`, `lego/backend/internal/apps/mcp.go:875-881,1455-1505`, `lego/backend/internal/apps/rest.go:1717-1720`, and `lego/backend/internal/apps/render.go:948-962`. Zero open or blocked `.pm/` duplicates on `origin/main`. Note: Render's live `?name=` case-sensitivity is uncaptured; case-insensitive matching per RFC 9110 §5.1 is recommended under ADR008 Render parity first.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR006](../../../../docs/ADR006-bex-api.md), [ADR029](../../../../docs/ADR029-static-sites.md), and [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md) (*Header rules · redirects / rewrites*).
- **Expected outcome:** Callers and agents reading static-site rules through GraphQL or MCP get the exact `rte-`/`hdr-` rule IDs and `priority` indexes needed to target REST single-rule verbs (`PATCH`/`DELETE /routes/{routeId}`, `DELETE /headers/{headerId}`) and to power stable dashboard row keys (`w33/m1112`), and REST header filtering behaves intuitively regardless of HTTP header casing.
- **Why now:** Unblocks stable server-backed row keys in `w33/m1112` (Dashboard Redirects/Rewrites & Headers parity) and closes the cross-surface shape gap left open when `w8-routine/done/062` added `id`/`priority` to REST only.
- **Render parity task:** included (`t004`) because GraphQL types, MCP tool results, and REST query-filter matching change across user-facing API surfaces.
