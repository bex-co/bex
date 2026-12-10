# w36 · m893 — Make HTTP request log validation and eligibility consistent

**Worker:** worker36 **Goal:** Use consistent query validation and request-log eligibility for list and follow **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Normalize validation and resource scoping before request-log plan checks — **DONE** | 60m | — |
| [t002](done/t002.md) | Apply consistent request-log eligibility at each entry point — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 20m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

## Definition of done

Malformed static-site requests produce validation errors. Well-formed queries agree on request-log eligibility and gating across list, follow, and label discovery.

## Source + Goal linkage

- **Source:** w36 Render parity brainstorm, [w34-routine/343](../../../w34-routine/done/343.md), [ADR018](../../../../docs/ADR018/logs.md), and [Render documentation](https://render.com/docs/logging).
- **Goal linkage:** ADR008 Render parity and observability.
- **Expected outcome:** Use consistent query validation and request-log eligibility for list and follow.
- **Why now:** Static sites and build sources can currently show an irrelevant plan upsell, and malformed queries can silently return an empty success.
- **Render parity:** Included for the customer-facing surfaces.

## Verification

Static sites and Build Sources answer valid request-only history and label lookups with no entries, and their direct request-only subscriptions stream keepalives. Invalid query filters fail validation before empty results or a plan refusal can mask the error. Public web services keep the existing Pro gate. The [Render logging docs](https://render.com/docs/logging#http-request-logs) establish request-log eligibility. Render's exact error for Hobby direct subscriptions to those inapplicable resource types remains unverified.

REST, GraphQL, and MCP history and label discovery use the common query methods. REST applies the resource check at admission before SSE headers or a WebSocket upgrade. The dashboard's existing `servesRequests` handling hides request controls for ineligible resources. The regression exercises list, label discovery, follow, and WebSocket admission. It failed against the original service and REST code and passed with the fix. The 105 dashboard log viewer and filter bar tests passed.
