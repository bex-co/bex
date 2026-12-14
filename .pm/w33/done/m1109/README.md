# w33 · m1109 — Make static edge-rule mutations atomic under optimistic locking and close GraphQL/REST null-wipe and validation-order bugs

**Worker:** worker33 **Goal:** eliminate lost updates, concurrent-slice panics, accidental `null`/omitted bulk rule wipes, and non-static validation-before-type errors across REST, GraphQL, and MCP static-site rule mutations. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Move single-rule static edits (`editStaticRules`, `MoveRoute`) onto `rollouts().PatchLocked` with in-retry validation and exact returned-rule capture — **DONE** | 45m | — |
| [t002](done/t002.md) | Enforce `requireStaticSite` before payload validation on writes and reject `null`/omitted bulk rule lists on GraphQL and REST — **DONE** | 40m | — |
| [t003](done/t003.md) | Add deterministic conflict-retry, panic, validation-order, and `null`-wipe regression tests — **DONE** | 35m | t001, t002 |
| [t004](done/t004.md) | Render parity — verify static edge-rule mutations, validation order, and error shapes across REST, GraphQL, and MCP — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Simplify — `/simplify` over changed code — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — verify failure-mode and contention coverage across `apps` and `dashboard` — **DONE** | 25m | t004, t005 |
| [t007](done/t007.md) | Closeout — verify DoD, move tasks and milestone to `done/`, rewrite inbound links — **DONE** | 15m | t006 |

## Definition of done

- Concurrent `AddRoute`, `MoveRoute`, `DeleteRoute`, `AddHeader`, and `DeleteHeader` mutations execute through `rollouts().PatchLocked` (optimistic-lock conflict retry) with rule lookup, bounds/100-rule-cap checks, `MoveRoute`'s no-op check, and returned-rule capture inside the retryable `mutate` callback: concurrent single-rule writes never overwrite each other, never bypass `maxStaticRoutes`/`maxStaticHeaders`, never panic on out-of-range slice indexing in `rest.go`, and return `404` (without mutating `updatedAt` or writing an allowed audit row) when a concurrent delete removes the target rule.
- `SetRoutes`, `SetHeaders`, and `checkPublishPath` run `requireStaticSite` before payload validation, so non-static services always receive `400` static-site-only errors even with invalid rule payloads or publish paths (leaving read verbs `ListRoutes`/`ListHeaders` untouched for `w22/blocked/075`).
- GraphQL `setStaticRoutes` and `setStaticHeaders` require `[StaticRouteInput!]!` and `[StaticHeaderInput!]!` (with updated `lego/backend/internal/api/testdata/schema.graphql`, `dashboard/src/features/services/api/static-site.graphql` + generated definitions, and callers/tests) and never silently wipe rules on omitted, `null`, or `[null]` inputs; REST `putRoutes`/`putHeaders` also guard `body == nil` at the handler boundary.
- `cd lego/backend && go test -race ./internal/apps/... ./internal/api/...`, `cd lego/operator && make lint`, and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w5` (2026-12-13, Static Sites Render parity, item 1), independently verified and deduped against `origin/main` (`3dcb933b94`) before filing onto `w33`. Dropped already-shipped items found on `origin/main`: no-op static rule checks (`w34-routine/done/129`, commit `d8348573c8`), MCP `update_static_routes`/`update_static_headers` JSON-schema `null`/omitted rejection (`mcp_input_schema_behavior_test.go:414-446`), and create-time route priority pre-authz (`5f9cf907b5` / `#467`, which already added `authorizeCreate` before `toCreateRequest`/`createRequest` on REST and MCP). Targets the verified root cause (`rollouts().Patch` unconditional `MergeFrom` vs `PatchLocked` in `rollout.go:366-458`) with clean boundaries against adjacent blocked items (`w22/blocked/075`, `w21/blocked/056`, `w2/blocked/126`).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), [ADR029](../../../../docs/ADR029-static-sites.md), and [ADR018 § Deployment sources & IaC](../../../../docs/ADR018/deployment-sources-iac.md) (*Header rules · redirects / rewrites*).
- **Expected outcome:** Static-site edge-rule mutations behave atomically under concurrent API/automation edits, never crash `bex-api` or silently wipe live site rules on `null`/omitted payloads, and enforce service-type gates before input validation across REST, GraphQL, and MCP.
- **Why now:** Single-rule REST endpoints (`w8-routine/137`) and bulk GraphQL/REST mutations are live on production; silent lost updates, runtime panics in `rest.go:1770,1785`, and GraphQL `null` wipes are active production correctness bugs.
- **Render parity task:** included (`t004`) because REST, GraphQL, and MCP static-site mutation contracts, GraphQL schema nullability, and error ordering change.
